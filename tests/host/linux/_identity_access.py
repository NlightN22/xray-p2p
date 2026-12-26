"""Helpers for Keycloak account state tests."""

from __future__ import annotations

import re
import time

from tests.host import cli_json
from tests.host.linux import _helpers as helpers
from tests.host.linux.test_identity_sync_e2e import _identity_state

SERVER_HOST = "10.62.10.12"
ALICE = "11111111-1111-4111-8111-111111111111"


def wait_for(description: str, check, timeout: float = 90.0):
    deadline = time.time() + timeout
    last = None
    while time.time() < deadline:
        try:
            value = check()
            if value:
                return value
            last = value
        except (AssertionError, KeyError, TypeError, RuntimeError) as error:
            last = error
        time.sleep(2.0)
    raise AssertionError(f"timed out waiting for {description}; last: {last!r}")


def subject(server_host, subject_id: str = ALICE) -> dict:
    return _identity_state(server_host)["current"]["subjects"][subject_id]


def wait_for_reason(server_host, reason: str) -> None:
    wait_for(f"inactive reason {reason!r}", lambda: subject(server_host).get("inactive_reason", "") == reason)


def server_users(server_host) -> dict[str, dict]:
    server = helpers.read_toml(server_host, helpers.SERVER_CONFIG_FILE).get("server") or {}
    return {user["user_label"]: user for user in server.get("users") or []}


def provision_link(server_runner, requested: str) -> str:
    result = server_runner("server", "identity", "provision", requested, "--host", SERVER_HOST, "--json", check=True)
    return cli_json.link(result.stdout or "")


def tunnel_works(client_runner) -> bool:
    result = client_runner("ping", SERVER_HOST, "--tunnel", "--count", "3")
    return result.rc == 0 and re.search(r"(?<![\d.])0(\.0)?% loss", result.stdout or "") is not None


def wait_for_tunnel(client_runner, works: bool) -> None:
    try:
        wait_for(f"tunnel works={works}", lambda: tunnel_works(client_runner) is works)
    except AssertionError as error:
        last = client_runner("ping", SERVER_HOST, "--tunnel", "--count", "3")
        raise AssertionError(f"{error}\nSTDOUT:\n{last.stdout}\nSTDERR:\n{last.stderr}") from error
