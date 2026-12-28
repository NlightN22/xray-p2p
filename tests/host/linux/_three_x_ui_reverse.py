from __future__ import annotations

import shlex
import time

from . import _three_x_ui_xhttp as lab
from ._external_subscription_3xui import FIXTURE_DIR


EMAIL = "branch@example.test"
PASSWORD = "fixture-reverse-password"


def compose(aux_host, file: str, action: str) -> None:
    lab.checked(aux_host, f"cd {FIXTURE_DIR} && sudo -n docker-compose -f {file} {action}")


def reset_hub(aux_host, file: str) -> None:
    aux_host.run(f"cd {FIXTURE_DIR} && sudo -n docker-compose -f {file} down --volumes")
    aux_host.run(f"sudo -n sh {FIXTURE_DIR}/reset.sh")


def trojan_link(password: str, email: str) -> str:
    return f"trojan://{password}@{lab.HUB}:16446?security=tls&sni=xp2p-integration.local#{email}"


def wait_for_public_port(hub) -> None:
    lab.checked(hub, "sh -c " + shlex.quote(
        "for i in $(seq 30); do ss -lnt | grep -q ':16446 ' && exit 0; sleep 1; done; exit 1"))


def start_private_service(host, ip: str, port: int, marker: str) -> int:
    """Serve a marker on a loopback alias that only this client can reach."""
    lab.checked(host, f"sudo -n ip addr replace {ip}/32 dev lo")
    script = (
        f"mkdir -p /tmp/xp2p-private && echo {marker} >/tmp/xp2p-private/index.html && "
        f"cd /tmp/xp2p-private && nohup python3 -m http.server {port} --bind {ip} "
        ">/tmp/xp2p-private.log 2>&1 </dev/null & echo $!"
    )
    return int(lab.checked(host, "sh -c " + shlex.quote(script)).stdout.strip())


def stop_private_service(host, ip: str, pid: int | None) -> None:
    if pid is not None:
        host.run(f"kill {pid}")
    host.run(f"sudo -n ip addr del {ip}/32 dev lo")


def assert_fetch(host, proxy: str, url: str, expected: str | None) -> None:
    deadline = time.monotonic() + 60
    result = None
    while time.monotonic() < deadline:
        result = host.run(f"curl --silent --fail --max-time 5 --socks5-hostname {proxy} {url}")
        if result.rc == 0 and (expected is None or expected in result.stdout):
            return
        time.sleep(1)
    raise AssertionError(f"{url} via {proxy} failed with exit {result.rc}: {result.stdout}")
