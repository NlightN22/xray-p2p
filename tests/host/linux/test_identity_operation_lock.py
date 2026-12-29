"""A dead owner of the identity operation lock must not block later operations."""
from __future__ import annotations

import shlex
import time

import pytest

from tests.host import cli_json
from tests.host.linux import _helpers as helpers
from tests.host.linux import _identity_ldap
from tests.host.linux import _server_user_helpers as user_helpers
from tests.host.linux.test_identity_sync_e2e import (
    SERVER_HOST,
    _append_server_config,
    _identity_state,
    _ldap_provider_config,
    _replace_server_config,
)

IDENTITY_DIR = helpers.STATE_ROOT / "identity"
# Nothing answers here, so a sync stays inside the lock until it is killed.
SILENT_LDAP = "ldap://10.255.255.1:389"


def _run(host, script: str):
    return host.run(f"sudo -n sh -c {shlex.quote(script)}")


@pytest.mark.host
@pytest.mark.linux
def test_identity_operations_survive_a_killed_owner(server_host, xp2p_server_runner, ldap_directory):
    user_helpers.install_server(server_host, xp2p_server_runner, "62053", SERVER_HOST)
    _append_server_config(server_host, _ldap_provider_config())
    directory = f"ldap://{_identity_ldap.LDAP_HOST}:389"

    # What releases up to 0.3.12 left behind after a killed command.
    legacy = (IDENTITY_DIR / "operation.lock").as_posix()
    assert _run(server_host, f"mkdir -p {IDENTITY_DIR.as_posix()} && date > {legacy}").rc == 0
    xp2p_server_runner("server", "identity", "sync", check=True)

    _replace_server_config(server_host, directory, SILENT_LDAP)
    try:
        started = _run(server_host, "nohup xp2p server identity sync >/tmp/xp2p-lock-owner.log 2>&1 </dev/null &")
        assert started.rc == 0, started.stderr
        time.sleep(3)
        owner = "[x]p2p server identity sync"
        assert _run(server_host, f"pgrep -f {shlex.quote(owner)}").rc == 0, _run(server_host, "cat /tmp/xp2p-lock-owner.log").stdout
        waiting = _run(server_host, "timeout 5 xp2p server identity sync")
        assert waiting.rc == 124, f"a live owner must block: rc={waiting.rc} {waiting.stdout} {waiting.stderr}"
        assert _run(server_host, f"pkill -KILL -f {shlex.quote(owner)}").rc == 0
    finally:
        _run(server_host, "pkill -KILL -f '[x]p2p server identity sync'")
    _replace_server_config(server_host, SILENT_LDAP, directory)

    xp2p_server_runner("server", "identity", "sync", check=True)
    state = _identity_state(server_host)
    assert state["status"]["state"] == "success"
    label = state["current"]["subjects"]["usr-10001"]["user_label"]
    provision = xp2p_server_runner("--json", "server", "identity", "provision", label, "--host", SERVER_HOST, check=True)
    assert cli_json.link(provision.stdout or "").startswith("trojan://")
