"""
Host-level pytest configuration.

Shared fixtures are defined inside suite-specific subpackages
(`tests.host.win`, `tests.host.linux`, etc.). This file is intentionally
minimal so that platform-specific logic lives alongside the respective tests.
"""

from datetime import datetime, timezone
import os
from pathlib import Path


def _utc_timestamp() -> str:
    return datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def pytest_runtest_logstart(nodeid: str, location) -> None:
    print(f"TEST START {_utc_timestamp()} {nodeid}", flush=True)


def pytest_runtest_logfinish(nodeid: str, location) -> None:
    print(f"TEST END {_utc_timestamp()} {nodeid}", flush=True)


def pytest_runtest_logreport(report) -> None:
    journal = os.environ.get("XP2P_TEST_FAILURE_JOURNAL")
    if not report.failed or not journal:
        return
    path = Path(journal)
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open("a", encoding="utf-8", newline="\n") as output:
        output.write(f"\n{_utc_timestamp()} {report.nodeid} [{report.when}]\n")
        output.write(report.longreprtext + "\n")
