from __future__ import annotations

import pytest

from tests.host._subscription import check_subscription, curl_command, split_status
from tests.host.linux import _helpers as helpers

pytestmark = [pytest.mark.host, pytest.mark.linux, pytest.mark.serial]


HOST = "subscription.example.com"
PORT = "62341"


def test_subscription_url_follows_the_server(server_host, xp2p_server_runner):
    run = xp2p_server_runner
    location = ["--path", helpers.INSTALL_ROOT.as_posix(), "--config-dir", helpers.SERVER_CONFIG_DIR_NAME]

    def fetch(url, headers):
        return split_status(server_host.run(curl_command(url, headers)).stdout)

    def read_server():
        return helpers.read_toml(server_host, helpers.SERVER_CONFIG_FILE).get("server") or {}

    try:
        run("server", "service", "stop")
        run("server", "remove", "--quiet", "--ignore-missing")
        run(
            "server", "install", *location, "--host", HOST, "--port", PORT,
            "--profile", "vless-xhttp-tls", "--force", check=True,
        )
        run("server", "service", "start", check=True)
        check_subscription(run, fetch, read_server, location)
    finally:
        run("server", "service", "stop")
        run("server", "remove", "--quiet", "--ignore-missing")
