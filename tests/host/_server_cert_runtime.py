"""Certificate replacement on a running server, shared by the platform host tests."""

from __future__ import annotations

from collections.abc import Callable

from tests.host._server_user_runtime import live_users, stable_pid

USER = ("cert-runtime@example.test", "550e8400-e29b-41d4-a716-446655440061")
LATER_USER = ("cert-later@example.test", "550e8400-e29b-41d4-a716-446655440062")

POSIX_CERT = "/etc/xp2p/tls/server/cert.pem"


def posix_served_command(host: str, port: str) -> str:
    """Succeeds only if the tunnel presents the installed self-signed certificate."""
    return (
        f"curl -s -o /dev/null --http1.1 --max-time 5 --cacert {POSIX_CERT} "
        f"--resolve {host}:{port}:127.0.0.1 https://{host}:{port}/; "
        'rc=$?; case "$rc" in 7|35|51|60|77) exit "$rc";; esac'
    )


def check_certificate_replacement(
    run,
    read_live: Callable[[], dict],
    read_pid: Callable[[], str],
    has_apply_marker: Callable[[], bool],
    served_is_installed: Callable[[], bool],
    certificate_digest: Callable[[], str],
    location: list[str],
    host: str,
) -> None:
    """The server is installed and its service is running with a Live config."""
    pid = stable_pid(read_pid)

    def add_user(user: tuple[str, str]) -> None:
        run("server", "user", "add", *location, "--id", user[0], "--password", user[1], "--host", host, check=True)

    add_user(USER)
    assert served_is_installed(), "the tunnel does not serve the installed certificate"
    before = certificate_digest()
    live = read_live()

    run("server", "cert", "set", *location, "--host", host, "--quiet", check=True)

    assert certificate_digest() != before, "the certificate file was not replaced"
    assert served_is_installed(), "the tunnel still serves the previous certificate"
    assert not has_apply_marker(), "the certificate change was deferred instead of applied"
    assert read_pid() == pid, "cert set restarted xray"
    assert read_live() == live, "replacing the inbound changed the Live config"

    add_user(LATER_USER)
    assert {USER[0], LATER_USER[0]} <= live_users(read_live())
    assert not has_apply_marker()
    assert read_pid() == pid
