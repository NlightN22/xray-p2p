from __future__ import annotations

import json
import os
from pathlib import Path

import pytest

from . import _helpers as helpers
from . import _server_xhttp_third_party as third_party
from . import env as linux_env
from tests.host import _credential_migration as credentials
from .flows import tunnel_b_to_a as flow
from .flows import tunnel_b_to_a_fixture as fixture


pytestmark = [pytest.mark.host, pytest.mark.linux, pytest.mark.serial]


@pytest.fixture
def tunnel_environment(linux_host_factory, xp2p_full_cleanup, monkeypatch):
    original = linux_env.run_xp2p

    def run(host, *args):
        if args[:2] == ("server", "install"):
            args = (*args, "--profile", "vless-xhttp-tls")
        return original(host, *args)

    monkeypatch.setattr(linux_env, "run_xp2p", run)
    yield from fixture.tunnel_environment.__wrapped__(linux_host_factory, xp2p_full_cleanup)


def _capture(env, case):
    root = Path(os.environ.get("XP2P_SERVER_XHTTP_REPORT_ROOT", ".logs/tests/server-xhttp"))
    root.mkdir(parents=True, exist_ok=True)
    for role in ("server", "client"):
        host = env[role + "_host"]
        path = helpers.SERVER_LIVE_DIR if role == "server" else helpers.CLIENT_LIVE_DIR
        live = helpers.read_json(host, path / "xray.json")
        (root / (case + "-" + role + "-live.json")).write_text(json.dumps(live, indent=2), newline="\n")
        parsed = host.run(f"sudo -n /etc/xp2p/bin/xray run -test -config {path}/xray.json")
        assert parsed.rc == 0, parsed.stderr
        if role == "server":
            inbound = next(i for i in live["inbounds"] if i.get("streamSettings", {}).get("network") == "xhttp")
            assert inbound["protocol"] == "vless"
            assert all(not user.get("flow") for user in inbound["settings"]["clients"])
            meta = helpers.read_json(host, path / "runtime.json")
            sub = meta["control"]["subscription"]
            assert sub["profile"] == "vless-xhttp-tls" and sub["transport"] == "xhttp"
            assert sub["parameters"]["xhttp_path"] == "/xp2p"
        else:
            outbound = next(o for o in live["outbounds"] if o["tag"] == env["endpoint_tag"])
            assert outbound["streamSettings"]["network"] == "xhttp"
            assert outbound["streamSettings"]["xhttpSettings"]["xmux"]["maxConnections"] == 1


def _live_text(env):
    return json.dumps(helpers.read_json(env["server_host"], helpers.SERVER_LIVE_DIR / "xray.json"))


def test_xhttp_forward_and_regeneration(tunnel_environment):
    env = tunnel_environment
    flow.assert_forward_tunnel_operational(env)
    # Drop Live artifacts so that the next start has to regenerate them from Desired.
    for role, live in (("server", helpers.SERVER_LIVE_DIR), ("client", helpers.CLIENT_LIVE_DIR)):
        helpers.remove_path(env[role + "_host"], live)
        assert not linux_env.path_exists(env[role + "_host"], live / "xray.json")
    flow.assert_forward_tunnel_operational(env)
    _capture(env, "forward-regeneration")


def test_xhttp_reverse_redirect(tunnel_environment):
    flow.assert_reverse_redirect_via_server_portal(tunnel_environment)
    _capture(tunnel_environment, "reverse-redirect")


def test_xhttp_redirect_nat(tunnel_environment):
    flow.assert_client_and_server_redirect_with_nat(tunnel_environment)
    _capture(tunnel_environment, "redirect-nat")


def test_xhttp_user_removal_cleanup(tunnel_environment):
    env = tunnel_environment
    run = env["server_runner"]
    common = ("--path", env["server_install_path"], "--config-dir", helpers.SERVER_CONFIG_DIR_NAME)
    user = "xhttp-cleanup-user"
    tag = helpers.expected_reverse_tag(user, fixture.SERVER_IP)
    cidr = f"{fixture.CLIENT_REVERSE_TEST_IP}/32"
    with fixture.active_tunnel_sessions(env):
        run("server", "user", "add", *common, "--id", user,
            "--password", "550e8400-e29b-41d4-a716-446655440001",
            "--host", fixture.SERVER_IP, "--force", check=True)
        run("server", "redirect", "add", *common, "--cidr", cidr, "--tag", tag, check=True)
        try:
            assert user in _live_text(env) and tag in _live_text(env)
            assert tag in (helpers.read_pending_server_config(env["server_host"]).get("reverse_channels") or {})
            run("server", "user", "remove", *common, "--id", user, check=True)
            state = helpers.read_pending_server_config(env["server_host"])
            assert tag not in (state.get("reverse_channels") or {})
            live = _live_text(env)
            assert user not in live and tag not in live and cidr not in live
            assert user not in json.dumps(state) and cidr not in json.dumps(state)
            _capture(env, "user-removal")
        finally:
            run("server", "redirect", "remove", *common, "--cidr", cidr, "--tag", tag, check=False)


def test_xhttp_rotation_uses_control_subscription(tunnel_environment):
    env = tunnel_environment
    client = env["client_runner"]
    server = env["server_runner"]
    with fixture.active_tunnel_sessions(env):
        live = helpers.read_json(env["client_host"], helpers.CLIENT_LIVE_DIR / "runtime.json")
        endpoint = next(ep for ep in live["desired"]["endpoints"] if ep["tag"] == env["endpoint_tag"])
        before = endpoint["credential"]
        server("server", "user", "rotate", env["client_user"], check=True)

        def current():
            meta = helpers.read_json(env["client_host"], helpers.CLIENT_LIVE_DIR / "runtime.json")
            return next(ep for ep in meta["desired"]["endpoints"] if ep["tag"] == env["endpoint_tag"])

        credentials.wait_until(current, lambda ep: ep["credential"] != before,
                               timeout=90, description="XHTTP control subscription rotation")
        ping = client("ping", fixture.SERVER_IP, "--tunnel", "--count", "3", check=True)
        assert "0% loss" in ping.stdout and "100% loss" not in ping.stdout
        _capture(env, "rotation")


def test_xhttp_managed_user_with_third_party_client(tunnel_environment):
    env = tunnel_environment
    server = env["server_runner"]
    common = ("--path", env["server_install_path"], "--config-dir", helpers.SERVER_CONFIG_DIR_NAME)
    user = "xhttp-third-party"
    third_party.stop(env["client_host"])
    third_party.stop(env["server_host"])
    with fixture.active_tunnel_sessions(env):
        try:
            third_party.start_http(env["server_host"], fixture.SERVER_IP)
            added = server("server", "user", "add", "--json", *common, "--id", user,
                           "--host", fixture.SERVER_IP, check=True)
            third_party.start_client(env["client_host"], credentials.connection_link(added.stdout))
            third_party.wait_for_access(env["client_host"], fixture.SERVER_IP, allowed=True)
            _capture(env, "third-party")
            server("server", "user", "remove", *common, "--id", user, check=True)
            third_party.wait_for_access(env["client_host"], fixture.SERVER_IP, allowed=False)
        finally:
            third_party.stop(env["client_host"])
            third_party.stop(env["server_host"])
            server("server", "user", "remove", *common, "--id", user, check=False)


def test_xhttp_live_profile_switch(tunnel_environment):
    env = tunnel_environment
    host, run = env["server_host"], env["server_runner"]
    common = ("--path", env["server_install_path"], "--config-dir", helpers.SERVER_CONFIG_DIR_NAME)
    files = f"{helpers.SERVER_CONFIG_FILE} {helpers.SERVER_LIVE_DIR / 'xray.json'}"
    user = "xhttp-legacy-password"

    def networks():
        live = helpers.read_json(host, helpers.SERVER_LIVE_DIR / "xray.json")
        return [i.get("streamSettings", {}).get("network") for i in live["inbounds"]]

    with linux_env.xp2p_run_session(
        host, "server", env["server_install_path"], helpers.SERVER_CONFIG_DIR_NAME
    ):
        fixture.wait_for_port(host, 51080, timeout_seconds=45)
        run("server", "profile", "trojan-tls", check=True)
        assert "xhttp" not in networks()
        run("server", "user", "add", *common, "--id", user, "--password", "plain-password-123",
            "--host", fixture.SERVER_IP, check=True)
        try:
            before = host.run(f"sudo -n sha256sum {files}")
            rejected = run("server", "profile", "vless-xhttp-tls")
            assert rejected.rc != 0, "non-UUID credential must block the XHTTP profile"
            after = host.run(f"sudo -n sha256sum {files}")
            assert before.rc == 0 and before.stdout == after.stdout
        finally:
            run("server", "user", "remove", *common, "--id", user, check=True)
        run("server", "profile", "vless-xhttp-tls", check=True)
        assert "xhttp" in networks()

