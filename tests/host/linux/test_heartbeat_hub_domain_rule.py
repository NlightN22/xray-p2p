"""A hub domain rule for the hub's own name must not capture heartbeat probes."""

from __future__ import annotations

import json
import time

import pytest

from tests.host import _credential_migration as credentials

from . import _credential_migration_upgrade as upgrade
from . import _helpers as helpers
from . import env as linux_env

pytestmark = [pytest.mark.host, pytest.mark.linux, pytest.mark.serial]

USER = "heartbeat-rule@example.test"
NAME = "hub.heartbeat.test"
MARKER = "# xp2p-heartbeat-rule"
SERVER_DIR = helpers.CONFIG_ROOT / helpers.SERVER_CONFIG_DIR_NAME
LIVE = helpers.SERVER_LIVE_DIR / "xray.json"


def _status(host, tag: str) -> str:
    if not linux_env.path_exists(host, helpers.CLIENT_HEARTBEAT_STATE_FILE):
        return ""
    state = helpers.read_json(host, helpers.CLIENT_HEARTBEAT_STATE_FILE)
    for entry in (state.get("entries") or {}).values():
        if entry.get("tag") == tag:
            return f"{entry.get('status')} {entry.get('failure') or ''}".strip()
    return ""


def test_heartbeat_survives_hub_domain_rule(client_host, server_host, xp2p_client_runner, xp2p_server_runner):
    client, server = xp2p_client_runner, xp2p_server_runner
    server_args = ("--path", helpers.INSTALL_ROOT.as_posix(), "--config-dir", helpers.SERVER_CONFIG_DIR_NAME)
    client_args = ("--path", helpers.INSTALL_ROOT.as_posix(), "--config-dir", helpers.CLIENT_CONFIG_DIR_NAME)
    helpers.cleanup_client_install(client_host, client)
    helpers.cleanup_server_install(server_host, server)
    try:
        upgrade.add_hosts_entry(client_host, upgrade.detect_host_ipv4(server_host), NAME, MARKER)
        server("server", "install", *server_args, "--host", NAME, "--profile", "vless-xhttp-tls",
               "--force", check=True)
        helpers.write_text(server_host, SERVER_DIR / "outbounds.append.json", json.dumps(
            {"outbounds": [{"tag": "away", "protocol": "blackhole"}]}) + "\n")
        helpers.write_text(server_host, SERVER_DIR / "routing.rules.after-xp2p-system.json", json.dumps(
            {"rules": [{"type": "field", "ruleTag": "own-name-away", "domain": [f"full:{NAME}"],
                        "outboundTag": "away"}]}) + "\n")
        added = server("server", "user", "add", "--json", *server_args, "--id", USER, "--password",
                       "550e8400-e29b-41d4-a716-446655440062", "--host", NAME, check=True)
        client("client", "install", *client_args, "--link", credentials.connection_link(added.stdout or ""),
               "--mode", "proxy", check=True)
        server("server", "service", "start", check=True)
        client("client", "service", "start", check=True)

        tag = helpers.expected_proxy_tag(NAME)
        deadline = time.monotonic() + 90
        while not (status := _status(client_host, tag)).startswith("healthy"):
            assert time.monotonic() < deadline, f"heartbeat through {tag}: {status or 'no entry'}"
            time.sleep(2)
        rules = helpers.read_json(server_host, LIVE)["routing"]["rules"]
        assert any(rule.get("ruleTag") == "own-name-away" for rule in rules)
    except Exception:
        helpers.dump_failure_state(server_host, "heartbeat-rule-server")
        helpers.dump_failure_state(client_host, "heartbeat-rule-client")
        raise
    finally:
        client("client", "service", "stop")
        server("server", "service", "stop")
        upgrade.remove_hosts_entry(client_host, MARKER)
        helpers.cleanup_client_install(client_host, client)
        helpers.cleanup_server_install(server_host, server)
