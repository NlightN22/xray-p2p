from __future__ import annotations

import base64
import tomllib

import pytest

from tests.host._subscription import check_subscription
from tests.host.win import env as _env
from tests.host.win.test_client_install import _add_hosts_entry, _remove_hosts_entry
from tests.host.win.test_server_install import (
    SERVER_CONFIG_DIR_NAME,
    SERVER_INSTALL_DIR,
    _cleanup_server_install,
)

pytestmark = [pytest.mark.host, pytest.mark.win]


HOST = "xp2p.test.local"
PORT = "62341"


def _fetch(host, url: str, headers: dict[str, str]) -> tuple[int, str]:
    arguments = " ".join(f"-H {_env.ps_quote(f'{name}: {value}')}" for name, value in headers.items())
    # The body travels as base64 so the console code page cannot alter it.
    script = f"""
$out = Join-Path $env:TEMP 'xp2p-subscription.body'
Remove-Item $out -ErrorAction SilentlyContinue
$status = & curl.exe -sk --max-time 10 {arguments} -o $out -w '%{{http_code}}' {_env.ps_quote(url)}
Write-Output "status=$status"
if (Test-Path $out) {{ Write-Output ('body=' + [Convert]::ToBase64String([IO.File]::ReadAllBytes($out))) }}
"""
    result = _env.run_powershell(host, script)
    values = dict(line.split("=", 1) for line in result.stdout.splitlines() if "=" in line)
    body = base64.b64decode(values.get("body", "")).decode("utf-8")
    return int(values.get("status", "0")), body


def test_windows_subscription_url_follows_the_server(server_host, xp2p_server_runner, xp2p_msi_path):
    run = xp2p_server_runner
    location = ["--path", str(SERVER_INSTALL_DIR), "--config-dir", SERVER_CONFIG_DIR_NAME]

    def read_server():
        content = _env.read_text(server_host, _env.CONFIG_ROOT / "xp2p-server.toml")
        return tomllib.loads(content).get("server") or {}

    _cleanup_server_install(server_host, run, xp2p_msi_path)
    try:
        _add_hosts_entry(server_host, "127.0.0.1", HOST)
        run(
            "server", "install", *location, "--host", HOST, "--port", PORT,
            "--profile", "vless-xhttp-tls", "--force", check=True,
        )
        run("server", "service", "start", check=True)
        check_subscription(run, lambda url, headers: _fetch(server_host, url, headers), read_server, location)
    finally:
        _remove_hosts_entry(server_host, HOST)
        run("server", "service", "stop")
        _cleanup_server_install(server_host, run, xp2p_msi_path)
