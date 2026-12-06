from __future__ import annotations

import shlex
import time


def wait_for_runtime_api(host, live: dict) -> None:
    listen = (live.get("api") or {}).get("listen")
    if not listen:
        raise AssertionError("Live Xray configuration has no API listener")
    deadline = time.monotonic() + 30
    last = None
    while time.monotonic() < deadline:
        last = host.run(
            "sudo -n /etc/xp2p/bin/xray api lso "
            f"--server={shlex.quote(listen)} --timeout=2"
        )
        if last.rc == 0:
            return
        time.sleep(0.5)
    raise AssertionError(
        f"Running Xray API did not become ready at {listen}.\n"
        f"STDOUT:\n{last.stdout if last else ''}\nSTDERR:\n{last.stderr if last else ''}"
    )
