from __future__ import annotations

import hashlib
import json

import pytest

from . import _helpers as helpers
from .flows import tunnel_b_to_a_fixture as fixture


pytestmark = [pytest.mark.host, pytest.mark.linux, pytest.mark.serial]


@pytest.fixture
def tunnel_environment(linux_host_factory, xp2p_full_cleanup):
    yield from fixture.tunnel_environment.__wrapped__(linux_host_factory, xp2p_full_cleanup)


def _result(runner, *args):
    return json.loads(runner(*args, "--json", check=True).stdout)["result"]


def _assert_replies(runner, *args):
    output = runner("ping", *args, "--count", "3", check=True).stdout
    assert "proto=udp" in output and "(0% loss)" in output, output


def test_udp_ping_and_connections(tunnel_environment):
    env = tunnel_environment
    client = env["client_runner"]
    with fixture.active_tunnel_sessions(env):
        fixture.wait_for_port(env["server_host"], 51080, timeout_seconds=45)
        _assert_replies(client, fixture.SERVER_IP, "--proto", "udp")
        _assert_replies(client, fixture.SERVER_IP, "--tunnel", "--proto", "udp")
        _assert_replies(env["server_runner"], env["reverse_tag"], "--tunnel", "--proto", "udp")
        client("ping", fixture.SERVER_IP, "--tunnel", "--count", "3", check=True)
        endpoints = _result(client, "client", "connections")["endpoints"]
        assert len(endpoints) == 1 and endpoints[0]["established_tcp"] >= 1, endpoints


def test_automation_results_and_install_without_user(tunnel_environment):
    env = tunnel_environment
    server = env["server_runner"]
    common = ("--path", env["server_install_path"], "--config-dir", helpers.SERVER_CONFIG_DIR_NAME)
    with fixture.active_tunnel_sessions(env):
        fixture.wait_for_port(env["server_host"], 51080, timeout_seconds=45)
        users = _result(server, "server", "user", "list", *common)["users"]
        entry = next(u for u in users if u["user_id"] == env["client_user"])
        expected = hashlib.sha256(env["client_password"].encode()).hexdigest()[:16]
        assert entry["fingerprint"] == "sha256:" + expected
        disable = ("server", "user", "disable", env["client_user"])
        assert _result(server, *disable)["changed"] is True
        assert _result(server, *disable)["changed"] is False

    assert _result(server, "server", "remove", *common, "--quiet")["changed"] is True
    installed = _result(
        server, "server", "install", *common, "--host", fixture.SERVER_IP, "--force", "--no-user"
    )
    assert installed["changed"] is True and installed["credential"] is None
    assert _result(server, "server", "user", "list", *common)["users"] == []
