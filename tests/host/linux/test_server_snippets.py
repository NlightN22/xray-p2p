from __future__ import annotations

import json
import shlex
import time

import pytest

from . import _credential_migration_upgrade as upgrade
from . import _helpers as helpers
from . import env as linux_env

pytestmark = [pytest.mark.host, pytest.mark.linux, pytest.mark.serial]

SERVER_DIR = helpers.CONFIG_ROOT / helpers.SERVER_CONFIG_DIR_NAME
LIVE = helpers.SERVER_LIVE_DIR / "xray.json"


def _xray_pid(host) -> str:
    result = host.run(f"sudo -n sh -c {shlex.quote('pidof xray')}")
    return result.stdout.strip() if result.rc == 0 else ""


def _wait(check, what: str) -> None:
    deadline = time.monotonic() + 60
    while not check():
        assert time.monotonic() < deadline, what
        time.sleep(1)


def _live_has(host, outbound: str, rule: str) -> bool:
    if not linux_env.path_exists(host, LIVE):
        return False
    live = helpers.read_json(host, LIVE)
    return (any(item.get("tag") == outbound for item in live["outbounds"])
            and any(item.get("ruleTag") == rule for item in live["routing"]["rules"]))


def test_socks_outbound_snippet_is_applied_to_running_server(server_host, xp2p_server_runner):
    server = xp2p_server_runner
    common = ("--path", helpers.INSTALL_ROOT.as_posix(), "--config-dir", helpers.SERVER_CONFIG_DIR_NAME)
    helpers.cleanup_server_install(server_host, server)
    try:
        server("server", "install", *common, "--host", upgrade.detect_host_ipv4(server_host),
               "--profile", "vless-xhttp-tls", "--force", check=True)
        server("server", "service", "start", check=True)
        _wait(lambda: _xray_pid(server_host), "xray did not start")
        before = _xray_pid(server_host)

        # Only snippets change: the main config is left alone.
        helpers.write_text(server_host, SERVER_DIR / "outbounds.append.json", json.dumps(
            {"outbounds": [{"tag": "chain", "protocol": "socks",
                            "settings": {"servers": [{"address": "127.0.0.1", "port": 51180}]}}]}) + "\n")
        helpers.write_text(server_host, SERVER_DIR / "routing.rules.after-xp2p-managed.json", json.dumps(
            {"rules": [{"type": "field", "ruleTag": "to-chain", "ip": ["198.51.100.0/24"],
                        "outboundTag": "chain"}]}) + "\n")

        _wait(lambda: _live_has(server_host, "chain", "to-chain"), "Live did not get the snippets")
        _wait(lambda: _xray_pid(server_host) not in ("", before), "xray was not restarted")
        assert not linux_env.path_exists(server_host, helpers.STATE_ROOT / "apply.error")
    except Exception:
        helpers.dump_failure_state(server_host, "server-snippets")
        raise
    finally:
        server("server", "service", "stop")
        helpers.cleanup_server_install(server_host, server)
