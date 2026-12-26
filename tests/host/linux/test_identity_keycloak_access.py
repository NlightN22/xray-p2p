from __future__ import annotations

import pytest

from tests.host.linux import _helpers as helpers
from tests.host.linux import _identity_access as access
from tests.host.linux import _identity_keycloak
from tests.host.linux import _server_user_helpers as user_helpers
from tests.host.linux.test_identity_sync_e2e import (
    _append_server_config,
    _identity_state,
    _keycloak_provider_config,
    _replace_server_config,
)
from tests.host.linux.test_tunnel_BC_to_A import _runner

GROUPS = '["engineering"]'


@pytest.mark.host
@pytest.mark.linux
def test_identity_keycloak_account_state_controls_tunnel(
    server_host, client_host, aux_host, xp2p_server_runner, keycloak_directory
):
    """Every change arrives through the service's scheduled synchronization."""
    client = _runner(client_host)

    def keycloak(*args: str) -> None:
        _identity_keycloak.run_keycloak(aux_host, *args)

    try:
        user_helpers.install_server(server_host, xp2p_server_runner, "62070", access.SERVER_HOST)
        _append_server_config(server_host, _keycloak_provider_config(groups=GROUPS, interval="5s"))
        xp2p_server_runner("server", "service", "start", check=True)
        access.wait_for("first scheduled sync", lambda: _identity_state(server_host)["status"]["state"] == "success")

        link = access.provision_link(xp2p_server_runner, "alice@example.test")
        label = access.subject(server_host)["user_label"]
        credential = access.server_users(server_host)[label]["active_credential"]
        client(
            "client", "install", "--path", helpers.INSTALL_ROOT.as_posix(),
            "--config-dir", helpers.CLIENT_CONFIG_DIR_NAME, "--link", link, "--force", check=True,
        )
        client("client", "service", "start", check=True)
        access.wait_for_tunnel(client, True)

        def expect_blocked(reason: str) -> None:
            access.wait_for_reason(server_host, reason)
            access.wait_for("user disabled", lambda: access.server_users(server_host)[label].get("disabled"))
            access.wait_for_tunnel(client, False)

        def expect_restored() -> None:
            access.wait_for_reason(server_host, "")
            access.wait_for("user enabled", lambda: not access.server_users(server_host)[label].get("disabled"))
            assert access.server_users(server_host)[label]["active_credential"] == credential
            access.wait_for_tunnel(client, True)

        keycloak("set-enabled", "alice", "false")
        expect_blocked("disabled")
        keycloak("set-enabled", "alice", "true")
        expect_restored()

        keycloak("set-email", "alice", "alice.new@example.test")
        expect_blocked("email_unverified")
        keycloak("set-email-verified", "alice", "true")
        expect_restored()
        assert access.subject(server_host)["email"] == "alice.new@example.test"
        assert access.subject(server_host)["user_label"] == label

        keycloak("set-membership", "alice", "engineering", "absent")
        expect_blocked("out_of_scope")
        keycloak("set-membership", "alice", "engineering", "present")
        expect_restored()

        keycloak("remove-group", "engineering")
        expect_blocked("out_of_scope")
        keycloak("add-group", "engineering")
        keycloak("set-membership", "alice", "engineering", "present")
        expect_restored()

        keycloak("stop")
        access.wait_for("sync error", lambda: _identity_state(server_host)["status"]["state"] == "error")
        assert access.tunnel_works(client), "an unreachable provider must not remove access"
        keycloak("start")
        access.wait_for("sync recovery", lambda: _identity_state(server_host)["status"]["state"] == "success")

        xp2p_server_runner("server", "user", "disable", label, check=True)
        access.wait_for_tunnel(client, False)
        keycloak("add-group", "marker")
        keycloak("set-membership", "alice", "marker", "present")
        previous = _identity_state(server_host)["status"]["last_success"]
        access.wait_for("another sync", lambda: _identity_state(server_host)["status"]["last_success"] != previous)
        assert access.server_users(server_host)[label].get("disabled"), "sync enabled a user the operator disabled"
        xp2p_server_runner("server", "user", "enable", label, check=True)
        access.wait_for_tunnel(client, True)

        keycloak("remove-user", "alice")
        access.wait_for("user removal", lambda: label not in access.server_users(server_host))
        access.wait_for_tunnel(client, False)
    finally:
        client("client", "service", "stop", check=False)
        xp2p_server_runner("server", "service", "stop", check=False)


@pytest.mark.host
@pytest.mark.linux
def test_identity_keycloak_without_groups_loads_every_page_and_follows_scope(
    server_host, aux_host, xp2p_server_runner, keycloak_directory
):
    def sync() -> dict:
        xp2p_server_runner("server", "identity", "sync", check=True)
        return _identity_state(server_host)["current"]

    user_helpers.install_server(server_host, xp2p_server_runner, "62071", access.SERVER_HOST)
    _identity_keycloak.run_keycloak(aux_host, "bulk-add", "230")
    _append_server_config(server_host, _keycloak_provider_config(groups=None))
    everyone = sync()
    # Four realm users, including one without groups, and every bulk user.
    assert len(everyone["subjects"]) == 234
    assert all(item["active"] for item in everyone["subjects"].values())

    _identity_keycloak.run_keycloak(aux_host, "add-subgroup", "engineering", "backend")
    _replace_server_config(
        server_host, 'interval = "15m"', 'interval = "15m"\ngroup_ids = ["engineering/backend"]'
    )
    assert sync()["subjects"] == {}

    _replace_server_config(server_host, 'group_ids = ["engineering/backend"]', 'group_ids = ["engineering"]')
    scoped = sync()
    assert set(scoped["groups"]) == {"engineering", "engineering/backend"}
    assert len(scoped["subjects"]) == 2


@pytest.mark.host
@pytest.mark.linux
def test_identity_keycloak_rejects_wrong_client_secret(server_host, xp2p_server_runner, keycloak_directory):
    user_helpers.install_server(server_host, xp2p_server_runner, "62072", access.SERVER_HOST)
    _append_server_config(server_host, _keycloak_provider_config())
    _replace_server_config(server_host, "integration-directory-secret", "wrong-client-secret")
    result = xp2p_server_runner("server", "identity", "sync", check=False)
    assert result.rc != 0
    assert "wrong-client-secret" not in f"{result.stdout}\n{result.stderr}"
    state = _identity_state(server_host)
    assert state["status"]["state"] == "error" and state.get("current") is None
