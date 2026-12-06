from __future__ import annotations

import re
from urllib.parse import quote, urlsplit, urlunsplit

import pytest

from tests.host import _credential_migration as credentials
from tests.host.linux import _credential_migration_upgrade as upgrade
from tests.host.linux import _helpers as helpers
from tests.host.linux import _runtime_disable as runtime
from tests.host.linux._runtime_api_readiness import wait_for_runtime_api


pytestmark = [pytest.mark.host, pytest.mark.linux, pytest.mark.serial]
SERVER_HOST = "replacement.example.test"
OTHER_HOST = "unrelated.example.test"
USER = "replacement@example.test"
OTHER_USER = "unrelated@example.test"
OLD = "550e8400-e29b-41d4-a716-446655440071"
NEW = "550e8400-e29b-41d4-a716-446655440072"
OTHER = "550e8400-e29b-41d4-a716-446655440073"
MARKER = "# xp2p-endpoint-replacement"


def _link(run, user: str, password: str) -> str:
    added = run(
        "server", "user", "add", "--json", "--id", user,
        "--password", password, "--host", SERVER_HOST, check=True,
    )
    return credentials.connection_link(added.stdout or "")


def _assert_converged(host, tag: str, other_before: dict, *, service_snapshot: bool) -> None:
    desired = helpers.read_pending_client_config(host)
    endpoints = desired.get("endpoints") or []
    matching = [endpoint for endpoint in endpoints if endpoint.get("tag") == tag]
    assert len(matching) == 1
    assert matching[0]["hostname"] == SERVER_HOST
    assert matching[0]["password"] == NEW
    assert credentials.client_endpoint(desired, OTHER_USER) == other_before
    credentials.assert_client_persisted_credential_converged(
        desired, helpers.read_json(host, helpers.CLIENT_LIVE_DIR / "runtime.json"),
        runtime.wait_for_live_xray(host, "client"), USER, NEW,
    )
    if service_snapshot:
        applied = helpers.read_json(host, helpers.CLIENT_APPLIED_STATE_FILE)
        assert credentials.client_endpoint(applied["config"], USER)["password"] == NEW


def _assert_endpoint_traffic(run, tag: str) -> None:
    def probe():
        result = run("ping", SERVER_HOST, "-T", "-e", tag, "-N", "1", "-t", "3")
        return result.rc, result.stdout or "", result.stderr or ""

    credentials.wait_until(
        probe, lambda result: result[0] == 0 and re.search(r"(?<!\d)0% loss\b", result[1].lower()),
        timeout=45, description="replacement endpoint traffic readiness",
    )
    measured = run("ping", SERVER_HOST, "-T", "-e", tag, "-N", "3", "-t", "3", check=True)
    assert re.search(r"(?<!\d)0% loss\b", (measured.stdout or "").lower()), measured.stdout


@pytest.mark.parametrize("service_running", [False, True], ids=["staged", "running"])
def test_endpoint_replacement_ignores_stale_generated_state(
    client_host, server_host, service_running,
):
    server = runtime.xp2p_runner(server_host)
    client = runtime.xp2p_runner(client_host)
    server_ip = upgrade.detect_host_ipv4(server_host)
    upgrade.add_hosts_entry(client_host, server_ip, SERVER_HOST, MARKER)
    upgrade.add_hosts_entry(server_host, server_ip, SERVER_HOST, MARKER)
    other_marker = MARKER + "-other"
    upgrade.add_hosts_entry(client_host, "127.0.0.2", OTHER_HOST, other_marker)
    try:
        server(
            "server", "install", "--host", SERVER_HOST,
            "--port", "62311", "--force", check=True,
        )
        old_link = _link(server, USER, OLD)
        other_link = urlsplit(_link(server, OTHER_USER, OTHER))
        other_link = urlunsplit(other_link._replace(
            netloc=other_link.netloc.rsplit("@", 1)[0] + "@" + OTHER_HOST + ":62311",
        ))
        client("client", "install", "--link", old_link, "--mode", "proxy", check=True)
        client("client", "install", "--link", other_link, "--mode", "proxy", check=True)
        runtime.start_service(server_host, server, "server")
        runtime.start_service(client_host, client, "client")
        wait_for_runtime_api(server_host, runtime.wait_for_live_xray(server_host, "server"))
        wait_for_runtime_api(client_host, runtime.wait_for_live_xray(client_host, "client"))
        before = helpers.read_pending_client_config(client_host)
        tag = credentials.client_endpoint(before, USER)["tag"]
        assert tag == helpers.expected_proxy_tag(SERVER_HOST)
        other_before = credentials.client_endpoint(before, OTHER_USER)
        other_reverse = {
            name: channel for name, channel in (before.get("reverse") or {}).items()
            if channel.get("endpoint_tag") == other_before["tag"]
        }
        stale_applied = helpers.read_text(client_host, helpers.CLIENT_APPLIED_STATE_FILE)
        stale_live = {
            name: helpers.read_text(client_host, helpers.CLIENT_LIVE_DIR / name)
            for name in ("xray.json", "runtime.json")
        }
        if not service_running:
            runtime.stop_service(client, "client")
        client("client", "remove", tag, "--quiet", check=True)
        after_remove = helpers.read_pending_client_config(client_host)
        assert all(endpoint.get("tag") != tag for endpoint in after_remove["endpoints"])
        if service_running:
            credentials.wait_until(
                lambda: runtime.wait_for_live_xray(client_host, "client"),
                lambda live: all(outbound.get("tag") != tag for outbound in live["outbounds"]),
                timeout=45, description="removed endpoint absent from running Live artifacts",
            )

        # Old generated caches are recovery artifacts, never installation inputs.
        helpers.write_text(client_host, helpers.CLIENT_APPLIED_STATE_FILE, stale_applied)
        lkg = helpers.CONFIG_LKG_ROOT / helpers.CLIENT_CONFIG_DIR_NAME
        made = client_host.run(f"sudo -n mkdir -p {lkg}")
        assert made.rc == 0, made.stderr
        for name, text in stale_live.items():
            helpers.write_text(client_host, lkg / name, text)
        server("server", "user", "update", USER, "--password", NEW, check=True)
        parsed = urlsplit(old_link)
        new_link = urlunsplit(parsed._replace(
            netloc=quote(NEW, safe="") + "@" + parsed.netloc.rsplit("@", 1)[1],
        ))
        client("client", "install", "--link", new_link, "--mode", "proxy", check=True)
        assert credentials.client_endpoint(
            helpers.read_pending_client_config(client_host), USER,
        )["password"] == NEW
        if not service_running:
            runtime.start_service(client_host, client, "client")
        _assert_endpoint_traffic(client, tag)
        _assert_converged(client_host, tag, other_before, service_snapshot=not service_running)
        after = helpers.read_pending_client_config(client_host)
        for name, channel in other_reverse.items():
            assert after["reverse"][name] == channel
        runtime.restart_service(client_host, client, "client")
        _assert_endpoint_traffic(client, tag)
        _assert_converged(client_host, tag, other_before, service_snapshot=True)
    except BaseException:
        helpers.dump_failure_state(client_host, "endpoint-replacement-client")
        helpers.dump_failure_state(server_host, "endpoint-replacement-server")
        raise
    finally:
        runtime.stop_service(client, "client")
        runtime.stop_service(server, "server")
        upgrade.remove_hosts_entry(client_host, MARKER)
        upgrade.remove_hosts_entry(server_host, MARKER)
        upgrade.remove_hosts_entry(client_host, other_marker)
