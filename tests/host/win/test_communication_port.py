from __future__ import annotations

import time
import tomllib

import pytest

from tests.host import _credential_migration as credentials
from tests.host._communication import assert_random_communication
from tests.host.win import env as _env
from tests.host.win.test_client_install import _add_hosts_entry, _remove_hosts_entry
from tests.host.win.test_server_install import (
    SERVER_CONFIG_DIR_NAME,
    SERVER_INSTALL_DIR,
    _cleanup_server_install,
)

pytestmark = [pytest.mark.host, pytest.mark.win]


HOST = "xp2p.test.local"
PORT = "62331"
FIRST = ("31331", "/first")


def _server(host) -> dict:
    content = _env.read_text(host, _env.CONFIG_ROOT / "xp2p-server.toml")
    return tomllib.loads(content).get("server") or {}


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
        "--path", str(SERVER_INSTALL_DIR),
        "--config-dir", SERVER_CONFIG_DIR_NAME,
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


def test_windows_communication_values_move_on_the_running_server(
    server_host, xp2p_server_runner, xp2p_msi_path
):
    _cleanup_server_install(server_host, xp2p_server_runner, xp2p_msi_path)
    try:
        _check_move(server_host, xp2p_server_runner)
    finally:
        xp2p_server_runner("server", "service", "stop")
        _cleanup_server_install(server_host, xp2p_server_runner, xp2p_msi_path)


def _check_fresh(host, run) -> None:
    user = "communication@example.test"
    # Unpinned: the new installation has to choose the values itself.
    args = (
        "server", "install", "--path", str(SERVER_INSTALL_DIR),
        "--config-dir", SERVER_CONFIG_DIR_NAME,
        "--host", HOST, "--port", PORT, "--force",
    )
    installed = _env.run_xp2p(host, list(args))
    assert installed.rc == 0, installed.stderr
    added = run(
        "server", "user", "add", "--json", "--path", str(SERVER_INSTALL_DIR),
        "--config-dir", SERVER_CONFIG_DIR_NAME, "--id", user,
        "--password", "550e8400-e29b-41d4-a716-446655440031", "--host", HOST,
        check=True,
    )
    link = credentials.connection_link(added.stdout or "")
    port, path = assert_random_communication(_server(host), link)
    run("server", "service", "start", check=True)
    _wait(lambda: _served(run, port, path))
    assert not _served(run, port, "")
    run(
        "client", "install", "--path", str(SERVER_INSTALL_DIR),
        "--config-dir", _env.CLIENT_CONFIG_DIR_NAME, "--link", link, "--mode", "proxy",
        check=True,
    )
    values = tomllib.loads(_env.read_text(host, _env.CONFIG_ROOT / "xp2p-client.toml")).get("client") or {}
    endpoint = credentials.client_endpoint(values, user)
    assert (str(endpoint["communication_port"]), endpoint["communication_path"]) == (port, path)


def test_windows_fresh_install_draws_random_values(
    server_host, xp2p_server_runner, xp2p_msi_path
):
    _cleanup_server_install(server_host, xp2p_server_runner, xp2p_msi_path)
    try:
        _add_hosts_entry(server_host, "127.0.0.1", HOST)
        _check_fresh(server_host, xp2p_server_runner)
    finally:
        _remove_hosts_entry(server_host, HOST)
        xp2p_server_runner("server", "service", "stop")
        xp2p_server_runner("client", "remove", "--all", "--quiet", "--ignore-missing")
        _cleanup_server_install(server_host, xp2p_server_runner, xp2p_msi_path)
