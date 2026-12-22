from __future__ import annotations

import time

import pytest

from tests.host._server_user_runtime import check_running_server_users
from tests.host.openwrt import _helpers as helpers
from tests.host.openwrt import env as openwrt_env

pytestmark = [pytest.mark.host, pytest.mark.linux]


HOST = "users.example.com"
PORT = "62351"


def _set_hosts_entry(host, present: bool) -> None:
    host.run("sed -i '/# xp2p-users$/d' /etc/hosts")
    if present:
        result = host.run(f"echo '127.0.0.1 {HOST} # xp2p-users' >> /etc/hosts")
        assert result.rc == 0, result.stderr


def test_openwrt_users_change_on_the_running_server(openwrt_host, xp2p_openwrt_ipk):
    openwrt_env.install_ipk_on_host(openwrt_host, xp2p_openwrt_ipk, force=True)
    location = ["--path", helpers.INSTALL_ROOT.as_posix(), "--config-dir", helpers.SERVER_CONFIG_DIR_NAME]
    live = helpers.SERVER_LIVE_DIR / "xray.json"

    def run(*args: str, check: bool = False):
        result = openwrt_env.run_xp2p(openwrt_host, *args)
        assert not check or result.rc == 0, f"STDOUT:\n{result.stdout}\nSTDERR:\n{result.stderr}"
        return result

    def read_pid() -> str:
        return openwrt_host.run("pidof xray").stdout.strip()

    def has_apply_marker() -> bool:
        return any(
            helpers.path_exists_exact(openwrt_host, path)
            for path in (helpers.APPLY_REQUEST, helpers.APPLY_ERROR)
        )

    def cleanup() -> None:
        run("server", "service", "stop")
        run("server", "remove", "--quiet", "--ignore-missing")

    try:
        cleanup()
        _set_hosts_entry(openwrt_host, present=True)
        run("server", "install", *location, "--host", HOST, "--port", PORT, "--force", check=True)
        run("server", "service", "start", check=True)
        deadline = time.monotonic() + 90
        while not helpers.path_exists_exact(openwrt_host, live) or has_apply_marker():
            assert time.monotonic() < deadline, "server did not publish its Live config"
            time.sleep(2)
        check_running_server_users(
            run, lambda: helpers.read_json(openwrt_host, live), read_pid, has_apply_marker, location, HOST
        )
    finally:
        cleanup()
        _set_hosts_entry(openwrt_host, present=False)
