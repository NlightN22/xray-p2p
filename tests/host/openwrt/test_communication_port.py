from __future__ import annotations

import time

import pytest

from tests.host import _credential_migration as credentials
from tests.host._communication import assert_random_communication
from tests.host.openwrt import _helpers as helpers
from tests.host.openwrt import env as openwrt_env

pytestmark = [pytest.mark.host, pytest.mark.linux]


HOST = "communication.example.com"
PORT = "62331"
FIRST = ("31331", "/first")


def _server(host) -> dict:
    return helpers.read_toml(host, helpers.SERVER_CONFIG_FILE).get("server") or {}


def _set_hosts_entry(host, present: bool) -> None:
    host.run("sed -i '/# xp2p-communication$/d' /etc/hosts")
    if present:
        result = host.run(f"echo '127.0.0.1 {HOST} # xp2p-communication' >> /etc/hosts")
        assert result.rc == 0, result.stderr


def _served(run,port: str, path: str) -> bool:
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


def test_openwrt_communication_values_move_on_the_running_server(openwrt_host, xp2p_openwrt_ipk):
    openwrt_env.install_ipk_on_host(openwrt_host, xp2p_openwrt_ipk, force=True)

    def run(*args: str, check: bool = False):
        result = openwrt_env.run_xp2p(openwrt_host, *args)
        assert not check or result.rc == 0, f"STDOUT:\n{result.stdout}\nSTDERR:\n{result.stderr}"
        return result

    try:
        run("server", "service", "stop")
        run("server", "remove", "--quiet", "--ignore-missing")
        _check_move(openwrt_host, run)
    finally:
        run("server", "service", "stop")
        run("server", "remove", "--quiet", "--ignore-missing")


def _check_fresh(host, run) -> None:
    user = "communication@example.test"
    # Unpinned: the new installation has to choose the values itself.
    args = (
        "server", "install", "--path", helpers.INSTALL_ROOT.as_posix(),
        "--config-dir", helpers.SERVER_CONFIG_DIR_NAME,
        "--host", HOST, "--port", PORT, "--force",
    )
    installed = openwrt_env.run_xp2p_live(host, *args)
    assert installed.rc == 0, installed.stderr
    added = run(
        "server", "user", "add", "--json", "--path", helpers.INSTALL_ROOT.as_posix(),
        "--config-dir", helpers.SERVER_CONFIG_DIR_NAME, "--id", user,
        "--password", "550e8400-e29b-41d4-a716-446655440031", "--host", HOST,
        check=True,
    )
    link = credentials.connection_link(added.stdout or "")
    port, path = assert_random_communication(_server(host), link)
    run("server", "service", "start", check=True)
    _wait(lambda: _served(run, port, path))
    assert not _served(run, port, "")
    run(
        "client", "install", "--path", helpers.INSTALL_ROOT.as_posix(),
        "--config-dir", helpers.CLIENT_CONFIG_DIR_NAME, "--link", link, "--mode", "proxy",
        check=True,
    )
    values = helpers.read_toml(host, helpers.CLIENT_CONFIG_FILE).get("client") or {}
    endpoint = credentials.client_endpoint(values, user)
    assert (str(endpoint["communication_port"]), endpoint["communication_path"]) == (port, path)


def test_openwrt_fresh_install_draws_random_values(openwrt_host, xp2p_openwrt_ipk):
    openwrt_env.install_ipk_on_host(openwrt_host, xp2p_openwrt_ipk, force=True)

    def run(*args: str, check: bool = False):
        result = openwrt_env.run_xp2p(openwrt_host, *args)
        assert not check or result.rc == 0, f"STDOUT:\n{result.stdout}\nSTDERR:\n{result.stderr}"
        return result

    def cleanup() -> None:
        run("server", "service", "stop")
        run("client", "remove", "--all", "--quiet", "--ignore-missing")
        run("server", "remove", "--quiet", "--ignore-missing")

    try:
        cleanup()
        _set_hosts_entry(openwrt_host, present=True)
        _check_fresh(openwrt_host, run)
    finally:
        cleanup()
        _set_hosts_entry(openwrt_host, present=False)
