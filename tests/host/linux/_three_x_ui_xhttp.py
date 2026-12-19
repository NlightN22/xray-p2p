from __future__ import annotations

import json
import os
from pathlib import Path
import re
import shlex
import time

from . import _helpers as helpers


GUEST = "/srv/xray-p2p/tests/guest/scripts/linux"
HUB = "10.62.10.13"


def report_root() -> Path:
    path = Path(os.environ.get("XP2P_3XUI_REPORT_ROOT", ".logs/tests/3xui-xhttp"))
    path.mkdir(parents=True, exist_ok=True)
    return path


def save_json(name: str, value) -> None:
    (report_root() / name).write_text(json.dumps(value, indent=2) + "\n", encoding="utf-8", newline="\n")


def checked(host, command: str):
    result = host.run(command)
    assert result.rc == 0, f"Command failed: {command}\n{result.stderr}"
    return result


def set_mux_input(host, enabled: bool) -> None:
    text = helpers.read_text(host, helpers.CLIENT_CONFIG_FILE)
    value = "true" if enabled else "false"
    if re.search(r"(?m)^mux_enabled\s*=", text):
        text = re.sub(r"(?m)^mux_enabled\s*=.*$", "mux_enabled = " + value, text)
    elif "[client.xray]" in text:
        text = text.replace("[client.xray]", "[client.xray]\nmux_enabled = " + value, 1)
    else:
        text += "\n[client.xray]\nmux_enabled = " + value + "\n"
    helpers.write_text(host, helpers.CLIENT_CONFIG_FILE, text)


def process_ids(host) -> tuple[int, int]:
    xp2p = checked(host, "sudo -n systemctl show xp2p-client.service -p MainPID --value")
    xray = checked(host, "pgrep -f '^/etc/xp2p/bin/xray '")
    return int(xray.stdout.strip()), int(xp2p.stdout.strip())


def save_client_artifacts(host, case: str) -> None:
    directory = report_root() / case
    directory.mkdir(exist_ok=True)
    paths = {
        "desired.toml": helpers.CLIENT_CONFIG_FILE,
        "live-xray.json": helpers.CLIENT_LIVE_DIR / "xray.json",
        "live-runtime.json": helpers.CLIENT_LIVE_DIR / "runtime.json",
    }
    for name, path in paths.items():
        (directory / name).write_text(helpers.read_text(host, path), encoding="utf-8", newline="\n")
    log = host.run("sudo -n tail -n 120 /var/log/xp2p/client/service.log")
    (directory / "service.log").write_text(log.stdout or "", encoding="utf-8", newline="\n")
    tree = host.run("sudo -n find /etc/xp2p/.state -maxdepth 4 -type f | sort")
    (directory / "state-tree.txt").write_text(tree.stdout or "", encoding="utf-8", newline="\n")


def load(host, port: int, streams: int):
    xray, xp2p = process_ids(host)
    seconds = 30 if streams == 128 else 8
    command = (
        f"sudo -n python3 {GUEST}/three_x_ui_transport_load.py --hub {HUB} "
        f"--hub-port {port} --streams {streams} --seconds {seconds} "
        f"--xray-pid {xray} --xp2p-pid {xp2p}"
    )
    return json.loads(checked(host, command).stdout)


def start_echo(host) -> int:
    command = (
        f"nohup python3 {GUEST}/three_x_ui_xhttp_fixture.py echo "
        ">/tmp/three-x-ui-comparison-echo.log 2>&1 </dev/null & echo $!"
    )
    result = checked(host, "sudo -n sh -c " + shlex.quote(command))
    pid = int(result.stdout.strip())
    deadline = time.monotonic() + 10
    while time.monotonic() < deadline:
        if host.run("ss -lntH 'sport = :18081'").stdout.strip():
            return pid
        time.sleep(0.2)
    raise AssertionError("Comparison echo listener did not start")
