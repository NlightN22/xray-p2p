from __future__ import annotations

import time

import pytest

from tests.host.openwrt import _helpers as helpers
from tests.host.openwrt import env as openwrt_env

CIDR = "10.11.11.1/32"
CONFIG = (helpers.CONFIG_ROOT / "xp2p-client.toml").as_posix()

pytestmark = [pytest.mark.host, pytest.mark.linux]


def _sh(host, script: str) -> str:
    result = host.run(script)
    assert result.rc == 0, f"{script}\nSTDOUT:\n{result.stdout}\nSTDERR:\n{result.stderr}"
    return result.stdout.strip()


def _wait_for_rule(host, present: bool) -> None:
    deadline = time.time() + 45.0
    while True:
        rules = _sh(host, "ip -4 rule show")
        if ("to 10.11.11.1 lookup main" in rules) == present:
            return
        assert time.time() < deadline, f"rule present={not present}:\n{rules}"
        time.sleep(1.5)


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
        run("client", "service", "start")
        _wait_for_rule(openwrt_host, True)

        run("client", "service", "stop")
        _wait_for_rule(openwrt_host, False)

        # A foreign staged edit and an unchanged restart leave UCI untouched.
        _sh(openwrt_host, "uci set network.lan.xp2p_probe=1")
        before = _sh(openwrt_host, "md5sum /etc/config/network; ls -l --full-time /etc/config/network")
        run("client", "service", "start")
        _wait_for_rule(openwrt_host, True)
        after = _sh(openwrt_host, "md5sum /etc/config/network; ls -l --full-time /etc/config/network")
        assert after == before
        assert "xp2p_probe" in _sh(openwrt_host, "uci changes network")
        _sh(openwrt_host, "ubus call network.interface.xp2pc status")
    finally:
        openwrt_host.run("uci revert network.lan.xp2p_probe")
        openwrt_env.run_xp2p(openwrt_host, "client", "service", "stop")
        helpers.cleanup_client_install(openwrt_host, runner)
    _wait_for_rule(openwrt_host, False)
