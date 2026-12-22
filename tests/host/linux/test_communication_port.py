from __future__ import annotations

import time

import pytest

from tests.host.linux import _helpers as helpers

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
