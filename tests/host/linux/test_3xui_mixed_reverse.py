"""Legacy 0.2.9 and current XP2P reverse tunnels on one 3x-ui 2.8.11 hub."""

from __future__ import annotations

import json
import shlex

import pytest

from . import _helpers as helpers
from . import _runtime_disable as runtime
from . import _three_x_ui_reverse as reverse
from . import _three_x_ui_xhttp as lab
from ._external_subscription_3xui import CONTAINER
from ._reverse_assertions import reverse_credential


pytestmark = [pytest.mark.host, pytest.mark.linux, pytest.mark.serial]

COMPOSE = "compose.yaml"
FIXTURE = f"sudo -n python3 {lab.GUEST}/three_x_ui_mixed_fixture.py"
PACKAGES = "/srv/xray-p2p/.tmp"
LEGACY_PACKAGE = f"{PACKAGES}/published-v029/xp2p_0.2.9_amd64.deb"
CURRENT_PACKAGE = f"{PACKAGES}/published-v038/xp2p_0.3.8_amd64.deb"
LEGACY_EMAIL = "legacy@example.test"
LEGACY_PASSWORD = "fixture-legacy-password"
NATIVE = ("10.99.0.1", "xp2p-native-reverse", "127.0.0.1:18088")
LEGACY = ("10.99.0.2", "xp2p-legacy-reverse", "127.0.0.1:18089")
PRIVATE_PORT = 18082
SOCKS = "127.0.0.1:51180"


def _url(client) -> str:
    return f"http://{client[0]}:{PRIVATE_PORT}/index.html"


@pytest.fixture()
def hub(aux_host):
    reverse.reset_hub(aux_host, COMPOSE)
    reverse.compose(aux_host, COMPOSE, "up -d")
    try:
        yield aux_host
    finally:
        reverse.reset_hub(aux_host, COMPOSE)


@pytest.fixture()
def legacy_host(server_host):
    """The second client runs the published 0.2.9 package."""
    lab.checked(server_host, f"sudo -n dpkg -i --force-downgrade {LEGACY_PACKAGE}")
    try:
        assert lab.checked(server_host, "xp2p --version").stdout.strip().endswith("0.2.9")
        yield server_host
    finally:
        server_host.run("sudo -n xp2p client service stop")
        server_host.run("sudo -n xp2p client remove --all --ignore-missing --quiet")
        lab.checked(server_host, f"sudo -n dpkg -i {CURRENT_PACKAGE}")


@pytest.fixture()
def private_services(client_host, legacy_host):
    pids = [None, None]
    targets = ((client_host, NATIVE), (legacy_host, LEGACY))
    try:
        for index, (host, client) in enumerate(targets):
            pids[index] = reverse.start_private_service(host, client[0], PRIVATE_PORT, client[1])
        yield
    finally:
        for pid, (host, client) in zip(pids, targets):
            reverse.stop_private_service(host, client[0], pid)


def _install(host, password: str, email: str) -> str:
    link = shlex.quote(reverse.trojan_link(password, email))
    host.run("sudo -n xp2p client remove --all --ignore-missing --quiet")
    lab.checked(host, f"sudo -n xp2p client install --mode proxy --link {link} --force")
    channels = helpers.read_pending_client_config(host)["reverse"]
    assert len(channels) == 1, channels
    return next(iter(channels))


def _assert_both(hub, client_host, legacy_host) -> None:
    for host in (client_host, legacy_host):
        reverse.assert_fetch(host, SOCKS, "https://example.com/", "Example Domain")
    for client in (NATIVE, LEGACY):
        reverse.assert_fetch(hub, client[2], _url(client), client[1])


def test_mixed_reverse_through_3xui(client_host, legacy_host, hub, private_services, xp2p_client_runner):
    run = xp2p_client_runner
    try:
        users = f"--user {reverse.EMAIL}={reverse.PASSWORD} --user {LEGACY_EMAIL}={LEGACY_PASSWORD}"
        lab.checked(hub, f"{FIXTURE} forward {users}")
        reverse.wait_for_public_port(hub)
        native_tag = _install(client_host, reverse.PASSWORD, reverse.EMAIL)
        legacy_tag = _install(legacy_host, LEGACY_PASSWORD, LEGACY_EMAIL)
        lab.checked(hub, f"{FIXTURE} reverse --native-tag {shlex.quote(native_tag)} "
                         f"--uuid {reverse_credential(reverse.PASSWORD, native_tag)} "
                         f"--legacy-tag {shlex.quote(legacy_tag)} --legacy-user {LEGACY_EMAIL}")
        version = lab.checked(hub, f"sudo -n docker exec {CONTAINER} /app/bin/xray-linux-amd64 version").stdout
        assert "26.2.6" in version

        runtime.start_service(client_host, run, "client")
        lab.checked(legacy_host, "sudo -n xp2p client service start")
        live = runtime.wait_for_live_xray(legacy_host, "client")
        assert live.get("reverse", {}).get("bridges"), "legacy client has no reverse bridge"
        live = runtime.wait_for_live_xray(client_host, "client")
        assert "reverse" not in live, "current client still uses legacy reverse"

        for _, client in (("native", NATIVE), ("legacy", LEGACY)):
            assert hub.run(f"curl --silent --max-time 3 {_url(client)}").rc != 0
        _assert_both(hub, client_host, legacy_host)

        # Both registrations must come back after client restarts.
        runtime.stop_service(run, "client")
        lab.checked(legacy_host, "sudo -n xp2p client service stop")
        for client in (NATIVE, LEGACY):
            assert hub.run(f"curl --silent --max-time 5 --socks5-hostname {client[2]} {_url(client)}").rc != 0
        runtime.start_service(client_host, run, "client")
        lab.checked(legacy_host, "sudo -n xp2p client service start")
        _assert_both(hub, client_host, legacy_host)

        # And after the hub restarts its core.
        lab.checked(hub, f"{FIXTURE} restart")
        _assert_both(hub, client_host, legacy_host)
    except BaseException:
        helpers.dump_failure_state(client_host, "3xui-mixed-native")
        helpers.dump_failure_state(legacy_host, "3xui-mixed-legacy")
        log = hub.run(f"sudo -n docker logs --tail 80 {CONTAINER}")
        print("3x-ui log:\n" + (log.stdout or "") + (log.stderr or ""))
        config = hub.run(f"sudo -n docker exec {CONTAINER} cat /app/bin/config.json")
        try:
            print("3x-ui config:", json.dumps({k: json.loads(config.stdout).get(k) for k in ("reverse", "routing")}))
        except ValueError:
            print("3x-ui config is unavailable")
        raise
    finally:
        runtime.stop_service(run, "client")
        run("client", "remove", "--all", "--ignore-missing")
