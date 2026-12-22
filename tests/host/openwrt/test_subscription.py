from __future__ import annotations

import pytest

from tests.host._subscription import check_subscription, curl_command, split_status
from tests.host.openwrt import _helpers as helpers
from tests.host.openwrt import env as openwrt_env

pytestmark = [pytest.mark.host, pytest.mark.linux]


HOST = "subscription.example.com"
PORT = "62341"


def _set_hosts_entry(host, present: bool) -> None:
    host.run("sed -i '/# xp2p-subscription$/d' /etc/hosts")
    if present:
        result = host.run(f"echo '127.0.0.1 {HOST} # xp2p-subscription' >> /etc/hosts")
        assert result.rc == 0, result.stderr


def _ensure_curl(host) -> None:
    result = host.run(
        "command -v curl || "
        "if command -v apk >/dev/null; then apk update && apk add curl; "
        "else opkg update && opkg install curl; fi"
    )
    assert result.rc == 0, f"curl is required: {result.stderr}"


def test_openwrt_subscription_url_follows_the_server(openwrt_host, xp2p_openwrt_ipk):
    openwrt_env.install_ipk_on_host(openwrt_host, xp2p_openwrt_ipk, force=True)
    _ensure_curl(openwrt_host)
    location = ["--path", helpers.INSTALL_ROOT.as_posix(), "--config-dir", helpers.SERVER_CONFIG_DIR_NAME]

    def run(*args: str, check: bool = False):
        result = openwrt_env.run_xp2p(openwrt_host, *args)
        assert not check or result.rc == 0, f"STDOUT:\n{result.stdout}\nSTDERR:\n{result.stderr}"
        return result

    def fetch(url, headers):
        return split_status(openwrt_host.run(curl_command(url, headers)).stdout_bytes.decode("utf-8"))

    def read_server():
        return helpers.read_toml(openwrt_host, helpers.SERVER_CONFIG_FILE).get("server") or {}

    def cleanup() -> None:
        run("server", "service", "stop")
        run("server", "remove", "--quiet", "--ignore-missing")

    try:
        cleanup()
        _set_hosts_entry(openwrt_host, present=True)
        run(
            "server", "install", *location, "--host", HOST, "--port", PORT,
            "--profile", "vless-xhttp-tls", "--force", check=True,
        )
        run("server", "service", "start", check=True)
        check_subscription(run, fetch, read_server, location)
    finally:
        cleanup()
        _set_hosts_entry(openwrt_host, present=False)
