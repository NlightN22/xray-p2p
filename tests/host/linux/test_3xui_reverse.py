"""XP2P client reverse tunnel through a 3x-ui hub."""

from __future__ import annotations

import json
import shlex

import pytest

from . import _helpers as helpers
from . import _runtime_disable as runtime
from . import _three_x_ui_reverse as reverse
from . import _three_x_ui_xhttp as lab
from ._reverse_assertions import reverse_credential


pytestmark = [pytest.mark.host, pytest.mark.linux, pytest.mark.serial]

COMPOSE = "compose.v3.yaml"
CONTAINER = "xp2p-3x-ui-v3-2-0"
FIXTURE = f"sudo -n python3 {lab.GUEST}/three_x_ui_reverse_fixture.py"
# Reachable only on the client: the hub has no route to it.
PRIVATE_IP = "10.99.0.1"
PRIVATE_PORT = 18082
MARKER = "xp2p-reverse-through-3x-ui"


@pytest.fixture()
def hub(aux_host):
    reverse.reset_hub(aux_host, COMPOSE)
    reverse.compose(aux_host, COMPOSE, "up -d")
    try:
        yield aux_host
    finally:
        reverse.reset_hub(aux_host, COMPOSE)


@pytest.fixture()
def private_service(client_host):
    pid = None
    try:
        pid = reverse.start_private_service(client_host, PRIVATE_IP, PRIVATE_PORT, MARKER)
        yield
    finally:
        reverse.stop_private_service(client_host, PRIVATE_IP, pid)


def test_reverse_tunnel_through_3xui(client_host, hub, private_service, xp2p_client_runner):
    run = xp2p_client_runner
    try:
        lab.checked(hub, f"{FIXTURE} forward --email {reverse.EMAIL} --password {reverse.PASSWORD}")
        reverse.wait_for_public_port(hub)
        link = reverse.trojan_link(reverse.PASSWORD, reverse.EMAIL)
        run("client", "remove", "--all", "--ignore-missing")
        run("client", "install", "--mode", "proxy", "--link", link, "--force", check=True)
        channels = helpers.read_pending_client_config(client_host)["reverse"]
        assert len(channels) == 1, channels
        tag = next(iter(channels))
        lab.checked(hub, f"{FIXTURE} reverse --email {reverse.EMAIL} --tag {shlex.quote(tag)} "
                         f"--uuid {reverse_credential(reverse.PASSWORD, tag)}")

        runtime.start_service(client_host, run, "client")
        live = runtime.wait_for_live_xray(client_host, "client")
        registrations = [o for o in live["outbounds"]
                         if (o.get("settings") or {}).get("reverse", {}).get("tag") == tag]
        assert len(registrations) == 1, "client Live has no native reverse registration"

        # Forward direction: client SOCKS out through the hub. 3x-ui blocks private targets by default.
        reverse.assert_fetch(client_host, "127.0.0.1:51180", "https://example.com/", "Example Domain")
        # Reverse direction: hub probe to the address that exists only on the client.
        url = f"http://{PRIVATE_IP}:{PRIVATE_PORT}/index.html"
        assert hub.run(f"curl --silent --max-time 3 {url}").rc != 0, "hub reaches the target directly"
        reverse.assert_fetch(hub, "127.0.0.1:18088", url, MARKER)

        # The registration must come back after a client restart.
        runtime.stop_service(run, "client")
        assert hub.run(f"curl --silent --max-time 5 --socks5-hostname 127.0.0.1:18088 {url}").rc != 0
        runtime.start_service(client_host, run, "client")
        reverse.assert_fetch(hub, "127.0.0.1:18088", url, MARKER)
    except BaseException:
        helpers.dump_failure_state(client_host, "3xui-reverse-client")
        log = hub.run(f"sudo -n docker logs --tail 80 {CONTAINER}")
        config = hub.run(f"sudo -n docker exec {CONTAINER} cat /app/bin/config.json")
        print("3x-ui log:\n" + (log.stdout or "") + (log.stderr or ""))
        try:
            print("3x-ui routing:", json.dumps(json.loads(config.stdout)["routing"]))
        except (ValueError, KeyError):
            print("3x-ui config is unavailable")
        raise
    finally:
        runtime.stop_service(run, "client")
        run("client", "remove", "--all", "--ignore-missing")
