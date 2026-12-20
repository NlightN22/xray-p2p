from __future__ import annotations

import json
import time

import pytest

from tests.host.openwrt import _helpers as helpers
from tests.host.openwrt import env as openwrt_env

CIDR = "10.11.11.1/32"
CONFIG = (helpers.CONFIG_ROOT / "xp2p-client.toml").as_posix()
# xp2p logs this only when it actually changes the UCI interface.
CONFIGURED_COUNT = "cat /var/log/xp2p/client/*.log 2>/dev/null | grep -c 'OpenWrt TUN interface configured' || true"

pytestmark = [pytest.mark.host, pytest.mark.linux]


def _sh(host, script: str) -> str:
    result = host.run(script)
    assert result.rc == 0, f"{script}\nSTDOUT:\n{result.stdout}\nSTDERR:\n{result.stderr}"
    return result.stdout.strip()


def _wait_for_rule(host, present: bool) -> None:
    deadline = time.time() + 45.0
    while True:
        rules = _sh(host, "ip -4 rule show")
        owned = any(
            line.startswith("99:") and "to 10.11.11.1 lookup main" in line for line in rules.splitlines()
        )
        if owned == present:
            return
        assert time.time() < deadline, f"rule present={not present}:\n{rules}"
        time.sleep(1.5)


def _interface(host, name: str) -> dict:
    return json.loads(_sh(host, f"ubus call network.interface.{name} status"))


def test_openwrt_unchanged_tun_and_owned_policy_rule(openwrt_host, xp2p_openwrt_ipk):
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
            "client", "install", *common, "--host", "10.55.80.10", "--user",
            "tun-policy@example.com", "--password", "tun-policy-pass", "--force",
        )
        run("client", "redirect", "add", *common, "--cidr", CIDR, "--host", "10.55.80.10")
        _sh(openwrt_host, f"sed -i '/^\\[client\\]/a policy_priority = 99' {CONFIG}")
        # Let the service create the interface itself.
        _sh(openwrt_host, "uci delete network.xp2pc && uci commit network && ubus call network reload")
        run("client", "service", "start")
        _wait_for_rule(openwrt_host, True)

        # An earlier-looking table from another tool must lose to priority 99.
        _sh(openwrt_host, f"ip route add blackhole {CIDR} table 200")
        _sh(openwrt_host, f"ip rule add to {CIDR} lookup 200 priority 100")
        assert "dev xp2pc" in _sh(openwrt_host, "ip route get 10.11.11.1")

        run("client", "service", "stop")
        _wait_for_rule(openwrt_host, False)

        # A foreign staged edit and an unchanged restart leave UCI untouched.
        _sh(openwrt_host, "uci set network.lan.xp2p_probe=1")
        before = _sh(openwrt_host, "md5sum /etc/config/network; ls -l --full-time /etc/config/network")
        configured = int(_sh(openwrt_host, CONFIGURED_COUNT))
        assert configured >= 1
        lan_uptime = _interface(openwrt_host, "lan")["uptime"]
        _sh(openwrt_host, "logger xp2p-policy-marker")
        run("client", "service", "start")
        _wait_for_rule(openwrt_host, True)
        assert _interface(openwrt_host, "lan")["uptime"] >= lan_uptime
        events = _sh(openwrt_host, "logread | sed -n '/xp2p-policy-marker/,$p'")
        assert "Interface 'lan'" not in events, events
        assert int(_sh(openwrt_host, CONFIGURED_COUNT)) == configured
        after = _sh(openwrt_host, "md5sum /etc/config/network; ls -l --full-time /etc/config/network")
        assert after == before
        assert "xp2p_probe" in _sh(openwrt_host, "uci changes network")
        assert _interface(openwrt_host, "xp2pc")["autostart"] is True
        assert "dev xp2pc" in _sh(openwrt_host, "ip route get 10.11.11.1")
    finally:
        openwrt_host.run(f"ip rule del to {CIDR} lookup 200 priority 100")
        openwrt_host.run(f"ip route del blackhole {CIDR} table 200")
        openwrt_host.run("uci revert network.lan.xp2p_probe")
        openwrt_env.run_xp2p(openwrt_host, "client", "service", "stop")
        helpers.cleanup_client_install(openwrt_host, runner)
    _wait_for_rule(openwrt_host, False)
