from __future__ import annotations

import pytest

from tests.host._server_cert_runtime import POSIX_CERT, check_certificate_replacement, posix_served_command
from tests.host.linux import _helpers as helpers
from tests.host.linux import _runtime_disable as rt

pytestmark = [pytest.mark.host, pytest.mark.linux]


HOST = "cert-runtime.example.com"
PORT = "62351"


def test_debian_certificate_replaced_on_the_running_server(server_host):
    run = rt.xp2p_runner(server_host)
    location = ["--path", helpers.INSTALL_ROOT.as_posix(), "--config-dir", helpers.SERVER_CONFIG_DIR_NAME]
    try:
        run("server", "install", *location, "--host", HOST, "--port", PORT, "--force", check=True)
        rt.start_service(server_host, run, "server")
        check_certificate_replacement(
            run,
            lambda: rt.wait_for_live_xray(server_host, "server"),
            lambda: rt.xray_pid(server_host),
            lambda: any(
                rt.linux_env.path_exists(server_host, path) for path in (rt.APPLY_REQUEST, rt.APPLY_ERROR)
            ),
            lambda: server_host.run(posix_served_command(HOST, PORT)).rc == 0,
            lambda: server_host.run(f"sha256sum {POSIX_CERT}").stdout.split()[0],
            location,
            HOST,
        )
    finally:
        rt.stop_service(run, "server")
        run("server", "remove", "--quiet", "--ignore-missing")
