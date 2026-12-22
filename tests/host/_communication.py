"""Communication port settings of host tests."""

from __future__ import annotations

from urllib.parse import parse_qs, urlparse

_SETUP_COMMANDS = (["server", "install"], ["server", "deploy"], ["client", "deploy"])


DEFAULT_COMMUNICATION_ARGS = ["--communication-port", "62022", "--communication-path", "/"]


def default_communication_args(args: list[str]) -> list[str]:
    """Flags pinning the previous defaults, unless the test passes its own."""
    explicit = {"--communication-port", "-Q", "--communication-path", "-Y"}
    return [] if explicit.intersection(args) else list(DEFAULT_COMMUNICATION_ARGS)


def pin_default_communication(cmd: list[str]) -> list[str]:
    """Keep tests written for port 62022 on it; new installations draw random values."""
    if cmd[:2] in _SETUP_COMMANDS:
        return [*cmd, *default_communication_args(cmd)]
    return cmd


def assert_random_communication(server: dict, link: str) -> tuple[str, str]:
    """A new installation draws its own values and publishes them in the link."""
    port, path = server["port"], server["communication_path"]
    assert port != "62022" and 20000 <= int(port) <= 49999, port
    assert len(path) > 1 and path.startswith("/"), path
    query = parse_qs(urlparse(link).query)
    assert query["x-optional-xp2p-port"] == [port]
    assert query["x-optional-xp2p-path"] == [path]
    return port, path
