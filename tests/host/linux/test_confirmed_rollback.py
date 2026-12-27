from __future__ import annotations

import json
import time

import pytest

from tests.host.linux import _helpers as helpers
from tests.host.linux import env as linux_env
from tests.host.linux import test_manual_edit_rollback as manual

pytestmark = manual.pytestmark

LKG_CLIENT_XRAY = helpers.CONFIG_LKG_ROOT / helpers.CLIENT_CONFIG_DIR_NAME / "xray.json"
BAD_TAG = "user-broken"
# The service confirms a configuration after it ran unchanged for five minutes.
CONFIRM_TIMEOUT = 420.0


def _wait_for_live(host, digest: str, *, differ: bool = False) -> None:
    deadline = time.time() + manual.TIMEOUT * 2
    while time.time() < deadline:
        # Live is replaced by a rename, so it can be briefly absent.
        if linux_env.path_exists(host, manual.LIVE_CLIENT_XRAY):
            if (linux_env.file_sha256(host, manual.LIVE_CLIENT_XRAY) != digest) == differ:
                return
        time.sleep(manual.POLL_INTERVAL)
    raise AssertionError(f"Live xray.json did not {'leave' if differ else 'return to'} the confirmed one")


@pytest.mark.host
@pytest.mark.linux
def test_unconfirmed_configuration_rolls_back_to_confirmed(client_host, xp2p_client_runner):
    try:
        manual._install_client(xp2p_client_runner)
        manual._start_client_service(xp2p_client_runner)
        manual._wait_for_path(client_host, LKG_CLIENT_XRAY, exists=True, timeout=CONFIRM_TIMEOUT)
        confirmed = linux_env.file_sha256(client_host, LKG_CLIENT_XRAY)

        # Xray rejects the unknown protocol at start; the MTU change makes the
        # service restart it instead of applying through the API.
        linux_env.write_text(
            client_host,
            manual.DESIRED_CLIENT_OUTBOUNDS_APPEND,
            json.dumps({"outbounds": [{"protocol": "no-such-protocol", "settings": {}, "tag": BAD_TAG}]}) + "\n",
        )
        original = linux_env.read_text(client_host, manual.DESIRED_CLIENT_CONFIG)
        linux_env.write_text(
            client_host, manual.DESIRED_CLIENT_CONFIG, manual._set_int_setting(original, "tun_mtu", 1400)
        )

        # apply.error appears at the first failure; the rollback follows the third.
        manual._wait_for_path(client_host, manual.APPLY_ERROR, exists=True, timeout=manual.TIMEOUT * 2)
        _wait_for_live(client_host, confirmed)
        assert linux_env.file_sha256(client_host, LKG_CLIENT_XRAY) == confirmed
        assert BAD_TAG in linux_env.read_text(client_host, manual.DESIRED_CLIENT_OUTBOUNDS_APPEND)

        # A service start tries Desired again and rejects it again.
        manual._start_client_service(xp2p_client_runner)
        _wait_for_live(client_host, confirmed, differ=True)
        _wait_for_live(client_host, confirmed)
    except Exception:
        helpers.dump_failure_state(client_host, "confirmed-rollback")
        raise
    finally:
        manual._stop_client_service(xp2p_client_runner)
        helpers.cleanup_client_install(client_host, xp2p_client_runner)
