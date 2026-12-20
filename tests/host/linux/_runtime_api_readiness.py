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
        f"STDOUT:\n{last.stdout if last else ''}\nSTDERR:\n{last.stderr if last else ''}\n"
        f"{_startup_diagnostics(host)}"
    )


def _startup_diagnostics(host) -> str:
    script = (
        "uptime; ps -eo pid,etimes,pcpu,args | grep -E '[x]ray|[x]p2p'; ss -ltnp | grep -E ':(5[0-9]{4}|6[0-9]{4})'; "
        "systemctl is-active xp2p-server.service xp2p-client.service; "
        "for f in /var/log/xp2p/*/service.log /var/log/xp2p/*.log; do [ -f \"$f\" ] && { echo \"== $f\"; tail -n 40 \"$f\"; }; done; "
        "journalctl -u 'xp2p-*' --no-pager -n 40"
    )
    result = host.run(f"sudo -n sh -c {shlex.quote(script)} 2>&1")
    return f"Startup diagnostics:\n{result.stdout}"
