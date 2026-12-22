from __future__ import annotations

import json
import time

import pytest

from tests.host._server_user_runtime import check_running_server_users
from tests.host.win import env as _env
from tests.host.win.flows import apply as apply_flow
from tests.host.win.test_client_install import _add_hosts_entry, _remove_hosts_entry
from tests.host.win.test_server_install import (
    SERVER_CONFIG_DIR_NAME,
    SERVER_INSTALL_DIR,
    SERVER_LIVE_XRAY_JSON,
    _cleanup_server_install,
)

pytestmark = [pytest.mark.host, pytest.mark.win]


HOST = "xp2p.test.local"
PORT = "62351"


def test_windows_users_change_on_the_running_server(server_host, xp2p_server_runner, xp2p_msi_path):
    run = xp2p_server_runner
    location = ["--path", str(SERVER_INSTALL_DIR), "--config-dir", SERVER_CONFIG_DIR_NAME]

    def read_pid() -> str:
        result = _env.run_powershell(server_host, "(Get-Process -Name xray -ErrorAction SilentlyContinue).Id")
        return result.stdout.strip()

    def has_apply_marker() -> bool:
        request = apply_flow.apply_request_path()
        return any(_env.path_exists(server_host, path) for path in (request, request.with_name("apply.error")))

    _cleanup_server_install(server_host, run, xp2p_msi_path)
    try:
        _add_hosts_entry(server_host, "127.0.0.1", HOST)
        run("server", "install", *location, "--host", HOST, "--port", PORT, "--force", check=True)
        run("server", "service", "start", check=True)
        deadline = time.monotonic() + 90
        while not _env.path_exists(server_host, SERVER_LIVE_XRAY_JSON) or has_apply_marker():
            assert time.monotonic() < deadline, "server did not publish its Live config"
            time.sleep(2)
        check_running_server_users(
            run,
            lambda: json.loads(_env.read_text(server_host, SERVER_LIVE_XRAY_JSON)),
            read_pid,
            has_apply_marker,
            location,
            HOST,
        )
    finally:
        _remove_hosts_entry(server_host, HOST)
        run("server", "service", "stop")
        _cleanup_server_install(server_host, run, xp2p_msi_path)
