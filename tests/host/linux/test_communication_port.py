from __future__ import annotations

import time

import pytest

from tests.host import _credential_migration as credentials
from tests.host._communication import assert_random_communication
from tests.host.linux import _credential_migration_upgrade as upgrade
from tests.host.linux import _helpers as helpers
from tests.host.linux import env as linux_env

pytestmark = [pytest.mark.host, pytest.mark.linux, pytest.mark.serial]


HOST = "communication.example.com"
PORT = "62331"
FIRST = ("31331", "/first")


def _server(host) -> dict:
    return helpers.read_toml(host, helpers.SERVER_CONFIG_FILE).get("server") or {}


def _served(run, port: str, path: str) -> bool:
    args = ["ping", "127.0.0.1", "--port", port, "--count", "1"]
    if path:
        args += ["--communication-path", path]
    return run(*args).rc == 0


def _wait(condition, timeout: float = 90.0) -> None:
    deadline = time.monotonic() + timeout
    while not condition():
        assert time.monotonic() < deadline, "communication port state not reached"
        time.sleep(2)


def _check_move(host, run) -> None:
    run(
        "server", "install",
        "--path", helpers.INSTALL_ROOT.as_posix(),
        "--config-dir", helpers.SERVER_CONFIG_DIR_NAME,
        "--host", HOST, "--port", PORT, "--force",
        "--communication-port", FIRST[0], "--communication-path", FIRST[1],
        check=True,
    )
    run("server", "service", "start", check=True)
    _wait(lambda: _served(run, *FIRST))
    assert not _served(run, FIRST[0], "")

    run("server", "communication", "set", check=True)
    values = _server(host)
    second = (values["port"], values["communication_path"])
    assert 20000 <= int(second[0]) <= 49999 and second[1].startswith("/")
    assert values["previous_communication_port"] == FIRST[0]
    _wait(lambda: _served(run, *second) and _served(run, *FIRST))

    run("server", "communication", "retire", check=True)
    _wait(lambda: not _served(run, *FIRST))
    assert _served(run, *second)


def test_communication_values_move_on_the_running_server(server_host, xp2p_server_runner):
    run = xp2p_server_runner
    try:
        run("server", "service", "stop")
        run("server", "remove", "--quiet", "--ignore-missing")
        _check_move(server_host, run)
    finally:
        run("server", "service", "stop")
        run("server", "remove", "--quiet", "--ignore-missing")


def test_fresh_install_random_values_reach_the_client(
    client_host, server_host, xp2p_client_runner, xp2p_server_runner
):
    server = xp2p_server_runner
    client = xp2p_client_runner
    server_ip = upgrade.detect_host_ipv4(server_host)
    user = "communication@example.test"
    try:
        server("server", "service", "stop")
        server("server", "remove", "--quiet", "--ignore-missing")
        # Unpinned: the new installation has to choose the values itself.
        installed = linux_env.run_xp2p_with_env(
            server_host, {"LANG": "C"},
            "server", "install", "--path", helpers.INSTALL_ROOT.as_posix(),
            "--config-dir", helpers.SERVER_CONFIG_DIR_NAME,
            "--host", server_ip, "--port", PORT, "--force",
        )
        assert installed.rc == 0, installed.stderr
        added = server(
            "server", "user", "add", "--json", "--path", helpers.INSTALL_ROOT.as_posix(),
            "--config-dir", helpers.SERVER_CONFIG_DIR_NAME, "--id", user,
            "--password", "550e8400-e29b-41d4-a716-446655440031", "--host", server_ip,
            check=True,
        )
        link = credentials.connection_link(added.stdout or "")
        port, path = assert_random_communication(_server(server_host), link)
        client(
            "client", "install", "--path", helpers.INSTALL_ROOT.as_posix(),
            "--config-dir", helpers.CLIENT_CONFIG_DIR_NAME, "--link", link,
            "--mode", "proxy", check=True,
        )
        endpoint = credentials.client_endpoint(helpers.read_pending_client_config(client_host), user)
        assert (str(endpoint["communication_port"]), endpoint["communication_path"]) == (port, path)

        server("server", "service", "start", check=True)
        client("client", "service", "start", check=True)
        _wait(lambda: client(
            "ping", server_ip, "--port", port, "--communication-path", path, "--count", "1"
        ).rc == 0)
        state = helpers.wait_for_heartbeat_state(
            client_host, path=helpers.CLIENT_HEARTBEAT_STATE_FILE, timeout_seconds=90.0
        )
        helpers.assert_heartbeat_entry(
            state, helpers.expected_proxy_tag(server_ip), host=server_ip, user=user
        )
    finally:
        client("client", "service", "stop")
        server("server", "service", "stop")
        client("client", "remove", "--all", "--quiet", "--ignore-missing")
        server("server", "remove", "--quiet", "--ignore-missing")
