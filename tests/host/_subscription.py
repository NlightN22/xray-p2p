"""Subscription URL scenario shared by the platform host tests.

``run`` executes xp2p on the server guest; ``fetch`` requests a URL on that
guest without verifying the certificate and returns the status and body.
"""

from __future__ import annotations

import base64
import json
import time
from collections.abc import Callable
from urllib.parse import urlsplit, urlunsplit

USER = "subscriber@example.test"
CLIENT_APP = {"User-Agent": "v2rayN/7.0"}
XP2P_APP = {"User-Agent": "Go-http-client/1.1"}
BROWSER = {"User-Agent": "Mozilla/5.0", "Accept": "text/html", "Accept-Language": "en"}

Fetch = Callable[[str, dict[str, str]], tuple[int, str]]


def _local(url: str) -> str:
    parts = urlsplit(url)
    return urlunsplit(parts._replace(netloc=f"127.0.0.1:{parts.port}"))


def _json_url(stdout: str) -> str:
    def find(value):
        if isinstance(value, dict):
            if "url" in value:
                return value["url"]
            value = list(value.values())
        if isinstance(value, list):
            return next((found for found in map(find, value) if found), None)
        return None

    for line in (stdout.strip(), *stdout.splitlines()):
        try:
            found = find(json.loads(line))
        except ValueError:
            continue
        if found:
            return found
    raise AssertionError("subscription URL missing from command output")


def _links(fetch: Fetch, url: str, agent: dict[str, str]) -> str:
    status, body = fetch(url, agent)
    assert status == 200, f"subscription returned {status}"
    return base64.b64decode(body.strip()).decode("utf-8")


def _wait(fetch: Fetch, url: str, accept, timeout: float = 90.0) -> None:
    deadline = time.monotonic() + timeout
    while True:
        status, body = fetch(url, CLIENT_APP)
        if accept(status, body):
            return
        assert time.monotonic() < deadline, f"subscription state not reached, status {status}"
        time.sleep(2)


def _ok(status: int, _body: str) -> bool:
    return status == 200


def _gone(status: int, _body: str) -> bool:
    return status == 404


def _scheme(prefix: str):
    def accept(status: int, body: str) -> bool:
        return status == 200 and base64.b64decode(body.strip()).decode().startswith(prefix)

    return accept


def check_subscription(run, fetch: Fetch, read_server: Callable[[], dict], location: list[str]) -> None:
    """The server is installed with vless-xhttp-tls and its service is running."""
    run(
        "server", "user", "add", *location, "--id", USER,
        "--password", "550e8400-e29b-41d4-a716-446655440041", check=True,
    )
    port = read_server()["subscription_port"]
    assert 20000 <= int(port) <= 49999, port

    def rotate() -> str:
        return _local(_json_url(run("server", "subscription", "rotate", USER, "--json", check=True).stdout))

    url = rotate()
    assert urlsplit(url).port == int(port)
    _wait(fetch, url, _ok)
    link = _links(fetch, url, CLIENT_APP)
    assert link.startswith("vless://") and "type=xhttp" in link and "maxConnections" in link
    assert "extra=" not in _links(fetch, url, XP2P_APP)

    status, page = fetch(url, BROWSER)
    assert status == 200 and "<svg" in page and "Connection" in page and "Subscription" in page
    status, page = fetch(url, {**BROWSER, "Accept-Language": "ru"})
    assert status == 200 and "Подписка" in page
    assert fetch(url + "x", CLIENT_APP)[0] == 404

    run("server", "user", "disable", USER, check=True)
    _wait(fetch, url, _gone)
    run("server", "user", "enable", USER, check=True)
    _wait(fetch, url, _ok)

    run("server", "profile", "trojan-tls", check=True)
    _wait(fetch, url, _scheme("trojan://"))

    previous, url = url, rotate()
    _wait(fetch, url, _ok)
    assert fetch(previous, CLIENT_APP)[0] == 404
    run("server", "subscription", "revoke", USER, check=True)
    _wait(fetch, url, _gone)

    url = rotate()
    _wait(fetch, url, _ok)
    run("server", "user", "remove", "--id", USER, check=True)
    _wait(fetch, url, _gone)

    run("server", "subscription", "disable", check=True)


def curl_command(url: str, headers: dict[str, str]) -> str:
    arguments = " ".join(f"-H '{name}: {value}'" for name, value in headers.items())
    return f"curl -sk --max-time 10 {arguments} -w '\\n%{{http_code}}' '{url}'"


def split_status(output: str) -> tuple[int, str]:
    body, _, status = output.rstrip().rpartition("\n")
    return int(status or 0), body
