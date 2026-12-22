"""User changes on a running server, shared by the platform host tests."""

from __future__ import annotations

import time
from collections.abc import Callable

USERS = (
    ("runtime-alpha@example.test", "550e8400-e29b-41d4-a716-446655440051"),
    ("runtime-bravo@example.test", "550e8400-e29b-41d4-a716-446655440052"),
)


def live_users(xray: dict) -> set[str]:
    return {
        client.get("email")
        for inbound in xray.get("inbounds") or []
        for client in (inbound.get("settings") or {}).get("clients") or []
        if client.get("email")
    }


def stable_pid(read_pid: Callable[[], str], timeout: float = 90.0) -> str:
    deadline = time.monotonic() + timeout
    previous = ""
    while True:
        current = read_pid()
        if current and current == previous:
            return current
        assert time.monotonic() < deadline, "xray process did not become stable"
        previous = current
        time.sleep(2)


def check_running_server_users(
    run,
    read_live: Callable[[], dict],
    read_pid: Callable[[], str],
    has_apply_marker: Callable[[], bool],
    location: list[str],
    host: str,
) -> None:
    """The server is installed and its service is running with a Live config."""
    pid = stable_pid(read_pid)
    alpha, bravo = USERS[0][0], USERS[1][0]

    def step(present: set[str], absent: set[str], *command: str) -> None:
        run("server", "user", *command, check=True)
        # Runtime changes are applied by the command itself, not by a restart.
        assert not has_apply_marker(), f"{command[0]} was deferred instead of applied"
        users = live_users(read_live())
        assert present <= users, f"{command[0]}: Live misses {present - users}"
        assert not absent & users, f"{command[0]}: Live keeps {absent & users}"
        assert read_pid() == pid, f"{command[0]} restarted xray"

    step({alpha}, set(), "add", *location, "--id", alpha, "--password", USERS[0][1], "--host", host)
    step({alpha, bravo}, set(), "add", *location, "--id", bravo, "--password", USERS[1][1], "--host", host)
    step({bravo}, {alpha}, "disable", alpha)
    step({alpha, bravo}, set(), "enable", alpha)
    step({bravo}, {alpha}, "remove", "--id", alpha)
