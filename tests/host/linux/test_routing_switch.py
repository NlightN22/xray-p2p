from __future__ import annotations

import json
import shlex
import time

import pytest

from tests.host import _credential_migration as credentials

from . import _credential_migration_upgrade as upgrade
from . import _helpers as helpers
from . import env as linux_env

SNIPPET = helpers.CONFIG_ROOT / helpers.CLIENT_CONFIG_DIR_NAME / "routing.rules.after-xp2p-managed.json"
LIVE = helpers.CLIENT_LIVE_DIR / "xray.json"
APPLY_ERROR = helpers.STATE_ROOT / "apply.error"
STREAM = "/srv/xray-p2p/tests/guest/scripts/linux/routing_switch_stream.py"
USER = "switch@example.test"
PRIVATE_IP = "10.99.0.2"
HTTP_PORT, STREAM_PORT = 18083, 18084
RECEIVED = "/tmp/xp2p-switch-stream.bin"

pytestmark = [pytest.mark.host, pytest.mark.linux, pytest.mark.serial]


def _checked(host, script: str) -> str:
    result = host.run(f"sudo -n sh -c {shlex.quote(script)}")
    assert result.rc == 0, f"{script}\nSTDOUT:\n{result.stdout}\nSTDERR:\n{result.stderr}"
    return result.stdout.strip()


def _rules(outbound: str) -> list[dict]:
    return [
        {"type": "field", "ruleTag": "policy-probe", "source": ["127.0.0.0/8"], "port": HTTP_PORT,
         "ip": [PRIVATE_IP], "outboundTag": outbound},
        {"type": "field", "ruleTag": "policy-stream", "port": str(STREAM_PORT), "ip": [PRIVATE_IP],
         "outboundTag": outbound},
    ]


def _live_rules(host) -> list[dict]:
    return helpers.read_json(host, LIVE)["routing"]["rules"]


def _publish(host, rules: list[dict]) -> None:
    helpers.write_text(host, SNIPPET, json.dumps({"rules": rules}) + "\n")
    wanted = [(rule["ruleTag"], rule["outboundTag"]) for rule in rules]
    deadline = time.monotonic() + 45
    while True:
        # Live is replaced by a rename, so it can be briefly absent.
        if linux_env.path_exists(host, LIVE):
            live = [(rule.get("ruleTag"), rule.get("outboundTag")) for rule in _live_rules(host)]
            if any(live[start:start + len(wanted)] == wanted for start in range(len(live))):
                return
        assert time.monotonic() < deadline, f"Live did not get {wanted}"
        time.sleep(0.5)


def _reaches(host, socks: int) -> bool:
    result = host.run(
        f"curl --silent --fail --max-time 5 --socks5 127.0.0.1:{socks} http://{PRIVATE_IP}:{HTTP_PORT}/probe"
    )
    return result.rc == 0 and result.stdout.strip() == "reached"


def _wait_reaches(host, socks: int) -> None:
    deadline = time.monotonic() + 60
    while not _reaches(host, socks):
        assert time.monotonic() < deadline, "the private service is not reachable through the tunnel"
        time.sleep(1)


def _identity(host) -> dict[str, str]:
    return {
        "service": _checked(host, "systemctl show -p MainPID --value xp2p-client"),
        "xray": _checked(host, "pidof xray"),
        "tun": _checked(host, "cat /sys/class/net/xp2pc/ifindex 2>/dev/null || echo none"),
        "routes": _checked(host, "ip -4 route show table all | grep xp2pc | sort || true"),
        "rules": _checked(host, "ip -4 rule show"),
    }


def _received(host) -> int:
    return int(_checked(host, f"stat -c %s {RECEIVED}"))


def test_routing_switch_applies_without_restart(client_host, server_host, xp2p_client_runner, xp2p_server_runner):
    client, server = xp2p_client_runner, xp2p_server_runner
    server_ip = upgrade.detect_host_ipv4(server_host)
    common = ("--path", helpers.INSTALL_ROOT.as_posix(), "--config-dir")
    helpers.cleanup_client_install(client_host, client)
    helpers.cleanup_server_install(server_host, server)
    try:
        server("server", "install", *common, helpers.SERVER_CONFIG_DIR_NAME, "--host", server_ip, "--force", check=True)
        added = server(
            "server", "user", "add", "--json", *common, helpers.SERVER_CONFIG_DIR_NAME, "--id", USER,
            "--password", "550e8400-e29b-41d4-a716-446655440041", "--host", server_ip, check=True,
        )
        link = credentials.connection_link(added.stdout or "")
        client("client", "install", *common, helpers.CLIENT_CONFIG_DIR_NAME, "--link", link, check=True)

        _checked(server_host, f"ip addr replace {PRIVATE_IP}/32 dev lo && mkdir -p /tmp/xp2p-switch && "
                              "echo reached > /tmp/xp2p-switch/probe")
        _checked(server_host, f"cd /tmp/xp2p-switch && nohup python3 -m http.server {HTTP_PORT} --bind {PRIVATE_IP} "
                              ">/dev/null 2>&1 </dev/null &")
        _checked(server_host, f"nohup python3 {STREAM} serve {PRIVATE_IP} {STREAM_PORT} >/dev/null 2>&1 </dev/null &")
        server("server", "service", "start", check=True)
        client("client", "service", "start", check=True)
        helpers.wait_for_heartbeat_state(client_host, path=helpers.CLIENT_HEARTBEAT_STATE_FILE, timeout_seconds=90.0)

        config = helpers.read_json(client_host, LIVE)
        socks = next(item["port"] for item in config["inbounds"] if item["protocol"] == "socks")
        proxy = next(item["tag"] for item in config["outbounds"] if item["tag"].startswith("proxy-"))

        _publish(client_host, _rules(proxy))
        _wait_reaches(client_host, socks)
        _checked(client_host, f"rm -f {RECEIVED}; nohup python3 {STREAM} read {socks} {PRIVATE_IP} {STREAM_PORT} "
                              f"{RECEIVED} >/dev/null 2>&1 </dev/null &")
        time.sleep(3)
        assert _received(client_host) > 0
        before = _identity(client_host)

        _publish(client_host, _rules("direct"))
        assert not _reaches(client_host, socks), "new connections still use the tunnel"
        streamed = _received(client_host)
        time.sleep(3)
        assert _received(client_host) > streamed, "the open connection did not survive the switch"

        _publish(client_host, _rules(proxy))
        assert _reaches(client_host, socks)
        extra = {"type": "field", "ruleTag": "policy-extra", "ip": ["198.51.100.0/24"], "outboundTag": "direct"}
        _publish(client_host, [extra, *reversed(_rules(proxy))])
        assert _reaches(client_host, socks)

        time.sleep(3)
        assert _identity(client_host) == before
        assert not linux_env.path_exists(client_host, APPLY_ERROR)
        _checked(client_host, "grep -rq 'runtime routing apply completed' /var/log/xp2p")

        # A restart compiles Desired again and must give the same rules.
        switched = _live_rules(client_host)
        client("client", "service", "stop")
        client("client", "service", "start", check=True)
        _wait_reaches(client_host, socks)
        assert _live_rules(client_host) == switched
    except Exception:
        helpers.dump_failure_state(client_host, "routing-switch")
        raise
    finally:
        client("client", "service", "stop")
        server("server", "service", "stop")
        client_host.run("sudo -n pkill -f 'routing_switch_stream.py read'")
        server_host.run("sudo -n pkill -f 'routing_switch_stream.py serve'")
        server_host.run(f"sudo -n pkill -f 'http.server {HTTP_PORT}'")
        server_host.run(f"sudo -n ip addr del {PRIVATE_IP}/32 dev lo")
        server_host.run("sudo -n rm -rf /tmp/xp2p-switch")
        client_host.run(f"sudo -n rm -f {RECEIVED} {SNIPPET}")
        helpers.cleanup_client_install(client_host, client)
        helpers.cleanup_server_install(server_host, server)
