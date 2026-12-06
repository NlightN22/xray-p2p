from __future__ import annotations

import time


def wait_for_reverse_socks(runner, target: str, port: int, socks: str) -> None:
    deadline = time.monotonic() + 45
    last = None
    while time.monotonic() < deadline:
        last = runner(
            "ping", target, f"--tunnel={socks}", "--port", str(port),
            "--count", "1", "--proto", "tcp", check=False,
        )
        if last.rc == 0 and "0% loss" in (last.stdout or "").lower():
            return
        time.sleep(1)
    raise AssertionError(
        "Reverse SOCKS registration did not become ready before traffic measurement.\n"
        f"STDOUT:\n{last.stdout if last else ''}\nSTDERR:\n{last.stderr if last else ''}"
    )
