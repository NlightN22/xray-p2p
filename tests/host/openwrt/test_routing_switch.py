from __future__ import annotations

import json
import shlex
import time

import pytest

from tests.host.openwrt import _helpers as helpers
from tests.host.openwrt import env as openwrt_env

SNIPPET = (helpers.CONFIG_ROOT / helpers.CLIENT_CONFIG_DIR_NAME / "routing.rules.after-xp2p-managed.json").as_posix()
LIVE = (helpers.CLIENT_LIVE_DIR / "xray.json").as_posix()
ENDPOINT = "10.55.80.10"
TARGET, PORT = "127.0.0.2", 18099
CONFIGURED_COUNT = "cat /var/log/xp2p/client/*.log 2>/dev/null | grep -c 'OpenWrt TUN interface configured' || true"

pytestmark = [pytest.mark.host, pytest.mark.linux]


def _sh(host, script: str) -> str:
    result = host.run(script)
    assert result.rc == 0, f"{script}\nSTDOUT:\n{result.stdout}\nSTDERR:\n{result.stderr}"
    return result.stdout.strip()


def _live(host) -> dict:
    return json.loads(_sh(host, f"cat {LIVE}"))


def _rules(outbound: str) -> list[dict]:
    return [
        {"type": "field", "ruleTag": "policy-probe", "source": ["127.0.0.0/8"], "port": PORT,
         "ip": [TARGET], "outboundTag": outbound},
        {"type": "field", "ruleTag": "policy-rest", "ip": ["203.0.113.0/24"], "port": "1-65535",
         "outboundTag": "direct"},
    ]


def _switch(host, outbound: str, rules: list[dict] | None = None) -> None:
    rules = rules if rules is not None else _rules(outbound)
    document = json.dumps({"rules": rules})
    _sh(host, f"printf '%s\\n' {shlex.quote(document)} > {SNIPPET}")
    deadline = time.time() + 45.0
    wanted = [(rule["ruleTag"], rule["outboundTag"]) for rule in rules]
    while True:
        live = [(rule.get("ruleTag"), rule.get("outboundTag")) for rule in _live(host)["routing"]["rules"]]
        if any(live[start:start + len(wanted)] == wanted for start in range(len(live))):
            return
        assert time.time() < deadline, f"Live did not switch to {outbound}:\n{_sh(host, 'logread | tail -n 80')}"
        time.sleep(1)


def _reaches_target(host, socks_port: int) -> bool:
    result = host.run(f"curl -sf --max-time 5 --socks5 127.0.0.1:{socks_port} http://{TARGET}:{PORT}/probe")
    return result.rc == 0 and result.stdout.strip() == "reached"


def _state(host) -> dict:
    interface = json.loads(_sh(host, "ubus call network.interface.xp2pc status"))
    return {
        "xray": _sh(host, "pidof xray"),
        "service": _sh(host, "pidof xp2p"),
        "configured": _sh(host, CONFIGURED_COUNT),
        "device": _sh(host, "cat /sys/class/net/xp2pc/ifindex"),
        "uptime": interface["uptime"],
        "routes": _sh(host, "ip -4 route show table all | grep xp2pc | sort"),
        "policy": _sh(host, "ip -4 rule show"),
    }


def _enable_full_tunnel(host, run, common: tuple[str, ...]) -> None:
    run("client", "mode", "tun", "full", *common, "--host", ENDPOINT, "--quiet")
    state = (helpers.CONFIG_ROOT / "xp2p-client.tun-full.json").as_posix()
    deadline = time.time() + 90.0
    while True:
        current = host.run(f"cat {state}")
        if current.rc == 0 and json.loads(current.stdout).get("phase") == "full_applied":
            break
        assert time.time() < deadline, f"full tunnel was not applied: {current.stdout}"
        time.sleep(2)
    while "dev xp2pc" not in _sh(host, "ip -4 route show default"):
        assert time.time() < deadline, "no default route via xp2pc"
        time.sleep(2)


@pytest.mark.parametrize("mode", ["split", "full"])
def test_openwrt_routing_switch_keeps_tun_and_xray(openwrt_host, xp2p_openwrt_ipk, mode):
    openwrt_env.install_ipk_on_host(openwrt_host, xp2p_openwrt_ipk, force=True)

    def run(*args: str) -> None:
        result = openwrt_env.run_xp2p(openwrt_host, *args)
        assert result.rc == 0, f"{args}\nSTDOUT:\n{result.stdout}\nSTDERR:\n{result.stderr}"

    runner = lambda *cmd, check=False: openwrt_env.run_xp2p(openwrt_host, *cmd)
    helpers.cleanup_client_install(openwrt_host, runner)
    openwrt_env._stop_xp2p_services(openwrt_host)
    common = ("--path", helpers.INSTALL_ROOT.as_posix(), "--config-dir", helpers.CLIENT_CONFIG_DIR_NAME)
    try:
        run(
            "client", "install", *common, "--host", ENDPOINT, "--user",
            "switch@example.com", "--password", "switch-pass", "--force",
        )
        _sh(openwrt_host, f"mkdir -p /tmp/switch && echo reached > /tmp/switch/probe && "
                          f"uhttpd -p {TARGET}:{PORT} -h /tmp/switch")
        run("client", "service", "start")
        deadline = time.time() + 60.0
        while openwrt_host.run(f"test -f {LIVE} && pidof xray && ip link show xp2pc").rc != 0:
            assert time.time() < deadline, _sh(openwrt_host, "logread | tail -n 80")
            time.sleep(1)
        if mode == "full":
            _enable_full_tunnel(openwrt_host, run, common)
            time.sleep(10)
        config = _live(openwrt_host)
        socks = next(item["port"] for item in config["inbounds"] if item["protocol"] == "socks")
        proxy = next(item["tag"] for item in config["outbounds"] if item["tag"].startswith("proxy-"))

        _switch(openwrt_host, "direct")
        time.sleep(3)
        assert _reaches_target(openwrt_host, socks)
        before = _state(openwrt_host)
        # The router log outlives a test run, so every run needs its own marker.
        marker = f"xp2p-switch-{mode}-{time.time_ns()}"
        _sh(openwrt_host, f"logger {marker}")

        _switch(openwrt_host, proxy)
        assert not _reaches_target(openwrt_host, socks), "traffic still leaves through the previous outbound"
        _switch(openwrt_host, "direct")
        assert _reaches_target(openwrt_host, socks)

        # A re-applied policy model also adds rules and changes their order.
        extra = {"type": "field", "ruleTag": "policy-extra", "ip": ["198.51.100.0/24"], "outboundTag": "direct"}
        _switch(openwrt_host, "direct", [extra, *reversed(_rules("direct"))])
        assert _reaches_target(openwrt_host, socks)

        time.sleep(5)
        after = _state(openwrt_host)
        for key in ("xray", "service", "configured", "device", "routes", "policy"):
            assert after[key] == before[key], f"{key} changed: {before} -> {after}"
        assert after["uptime"] > before["uptime"], f"xp2pc was restarted: {before} -> {after}"
        journal = _sh(openwrt_host, f"logread | sed -n '/{marker}/,$p'")
        assert marker in journal, "the router log no longer holds the marker"
        assert "Reloading firewall" not in journal and "xp2pc' is now down" not in journal, journal
        assert openwrt_host.run(f"test -e {(helpers.STATE_ROOT / 'apply.error').as_posix()}").rc != 0

        # A restart compiles Desired again and must give the same rules.
        switched = _live(openwrt_host)["routing"]["rules"]
        run("client", "service", "restart")
        time.sleep(10)
        assert _live(openwrt_host)["routing"]["rules"] == switched
        assert _reaches_target(openwrt_host, socks)
    finally:
        openwrt_host.run(f"kill $(ps w | grep '[u]httpd -p {TARGET}:{PORT}' | awk '{{print $1}}')")
        openwrt_host.run(f"rm -rf /tmp/switch {SNIPPET}")
        openwrt_env.run_xp2p(openwrt_host, "client", "service", "stop")
        helpers.cleanup_client_install(openwrt_host, runner)
