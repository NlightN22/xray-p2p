"""apk package lifecycle on OpenWrt 25.12.

Prepare once per package change, on the IPK build VM:
    bash /srv/xray-p2p/tests/guest/scripts/openwrt/build_apk_test_repo.sh
Build the box once with infra/vagrant/openwrt25/build-box.sh.
"""

import functools
import http.server
import os
import shutil
import subprocess
import threading
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[3]
REPO = ROOT / "build" / "apk" / "test-repo"
VAGRANT = ROOT / "infra" / "vagrant" / "openwrt"
SCRIPT = ROOT / "tests" / "guest" / "scripts" / "openwrt" / "apk_package_lifecycle.sh"
MACHINE = "openwrt-apk"
PORT = 8766


def _vagrant(*args, timeout=900):
    env = dict(os.environ, MSYS_NO_PATHCONV="1")
    return subprocess.run(["vagrant", *args], cwd=VAGRANT, env=env, timeout=timeout,
                          capture_output=True, text=True, errors="replace")


@pytest.fixture
def served_repo():
    if not (REPO / "r2" / "apk" / "x86_64" / "packages.adb").is_file():
        pytest.skip("build the test repository first (see the module docstring)")
    shutil.copy(ROOT / "openwrt" / "repo" / "install-xp2p.sh", REPO / "install-xp2p.sh")
    handler = functools.partial(http.server.SimpleHTTPRequestHandler, directory=str(REPO))
    server = http.server.ThreadingHTTPServer(("127.0.0.1", PORT), handler)
    threading.Thread(target=server.serve_forever, daemon=True).start()
    yield f"http://10.0.2.2:{PORT}"
    server.shutdown()


@pytest.fixture
def router():
    up = _vagrant("up", MACHINE)
    assert up.returncode == 0, up.stdout + up.stderr
    yield MACHINE
    _vagrant("halt", MACHINE, timeout=300)


def test_apk_package_lifecycle(served_repo, router):
    upload = _vagrant("upload", str(SCRIPT), "/tmp/apk_lifecycle.sh", router, timeout=300)
    assert upload.returncode == 0, upload.stdout + upload.stderr
    run = _vagrant("ssh", router, "-c", f"sh /tmp/apk_lifecycle.sh {served_repo}")
    print(run.stdout, run.stderr)
    assert run.returncode == 0 and "apk package lifecycle passed" in run.stdout
