from __future__ import annotations

import pytest

from tests.host import _credential_migration as credentials
from tests.host.linux import _helpers as helpers
from tests.host.linux import _credential_migration_upgrade as upgrade
from tests.host.linux import _runtime_disable as runtime

pytestmark = [pytest.mark.host, pytest.mark.linux, pytest.mark.serial]

PREVIOUS_RELEASE = "0.2.7"
SERVER_HOST = "communication-compat.example.test"
TROJAN_PORT = "62311"
USER = "compat-client@example.test"
HOSTS_MARKER = "# xp2p-communication-compat"


def _assert_tunnel(client_runner, server_ip: str) -> None:
    result = client_runner("ping", server_ip, "-T", "--count", "3", check=True)
    assert "0% loss" in (result.stdout or "").lower(), result.stdout


def test_previous_release_client_survives_a_server_move(client_host, server_host):
    """A released client ignores the new values and keeps the old ones until retire."""
    server = runtime.xp2p_runner(server_host)
    client = runtime.xp2p_runner(client_host)
    server_ip = upgrade.detect_host_ipv4(server_host)
    upgrade.install_deb(client_host, upgrade.ensure_previous_release_deb(PREVIOUS_RELEASE))
    try:
        upgrade.add_hosts_entry(client_host, server_ip, SERVER_HOST, HOSTS_MARKER)
        server(
            "server", "install", "--path", helpers.INSTALL_ROOT.as_posix(),
            "--config-dir", helpers.SERVER_CONFIG_DIR_NAME, "--host", SERVER_HOST,
            "--port", TROJAN_PORT, "--force", check=True,
        )
        added = server(
            "server", "user", "add", "--json", "--path", helpers.INSTALL_ROOT.as_posix(),
            "--config-dir", helpers.SERVER_CONFIG_DIR_NAME, "--id", USER,
            "--password", "550e8400-e29b-41d4-a716-446655440033", "--host", SERVER_HOST,
            check=True,
        )
        client(
            "client", "install", "--path", helpers.INSTALL_ROOT.as_posix(),
            "--config-dir", helpers.CLIENT_CONFIG_DIR_NAME,
            "--link", credentials.connection_link(added.stdout or ""),
            "--mode", "proxy", check=True,
        )
        runtime.start_service(server_host, server, "server")
        runtime.start_service(client_host, client, "client")
        _assert_tunnel(client, server_ip)

        server(
            "server", "communication", "set", "--communication-port", "31333",
            "--communication-path", "/moved", check=True,
        )
        # A restart makes the old client fetch from the server that has moved.
        runtime.restart_service(client_host, client, "client")
        _assert_tunnel(client, server_ip)
        state = helpers.wait_for_heartbeat_state(
            client_host, path=helpers.CLIENT_HEARTBEAT_STATE_FILE, timeout_seconds=90.0
        )
        assert state.get("entries"), "previous release client lost the heartbeat"
        config = helpers.read_pending_client_config(client_host)
        assert "communication_port" not in credentials.client_endpoint(config, USER)
    finally:
        runtime.stop_service(client, "client")
        runtime.stop_service(server, "server")
        upgrade.remove_hosts_entry(client_host, HOSTS_MARKER)
        upgrade.install_deb(client_host, upgrade.current_candidate_deb())
