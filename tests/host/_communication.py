"""Communication port settings of host tests."""

from __future__ import annotations

_SETUP_COMMANDS = (["server", "install"], ["server", "deploy"], ["client", "deploy"])


def pin_default_communication(cmd: list[str]) -> list[str]:
    """Keep tests written for port 62022 on it; new installations draw random values."""
    explicit = {"--communication-port", "-Q", "--communication-path", "-Y"}
    if cmd[:2] in _SETUP_COMMANDS and not explicit.intersection(cmd):
        return [*cmd, "--communication-port", "62022", "--communication-path", "/"]
    return cmd
