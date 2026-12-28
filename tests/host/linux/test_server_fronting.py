from __future__ import annotations

import base64
import json
import re
import shlex

import pytest

from tests.host import _credential_migration as credentials

from . import _credential_migration_upgrade as upgrade
from . import _helpers as helpers
from ._three_x_ui_reverse import assert_fetch, start_private_service, stop_private_service

pytestmark = [pytest.mark.host, pytest.mark.linux, pytest.mark.serial]

USER = "front@example.test"
FORWARD_IP, REVERSE_IP = "10.98.0.2", "10.98.1.2"
PORT = 18085
BLOCKED = "blocked.sniff.test"
TOML = helpers.CONFIG_ROOT / "xp2p-server.toml"
SERVER_DIR = helpers.CONFIG_ROOT / helpers.SERVER_CONFIG_DIR_NAME
SITE = "/etc/nginx/conf.d/xp2p-front.conf"
NGINX = """server {
    listen 443 ssl http2;
    ssl_certificate /etc/xp2p/tls/server/cert.pem;
    ssl_certificate_key /etc/xp2p/tls/server/key.pem;
    location /xp2p {
        client_max_body_size 0;
        client_body_timeout 1h;
        grpc_read_timeout 1h;
        grpc_send_timeout 1h;
        grpc_set_header Host $host;
        grpc_pass grpcs://127.0.0.1:58443;
    }
    location / { return 200 "stub-page"; }
}
"""


def _checked(host, script: str) -> str:
    result = host.run(f"sudo -n sh -c {shlex.quote(script)}")
    assert result.rc == 0, f"{script}\nSTDOUT:\n{result.stdout}\nSTDERR:\n{result.stderr}"
    return result.stdout


def test_xhttp_behind_nginx_with_sniffing_and_reverse(
    client_host, server_host, xp2p_client_runner, xp2p_server_runner
):
    client, server = xp2p_client_runner, xp2p_server_runner
    server_ip = upgrade.detect_host_ipv4(server_host)
    common = ("--path", helpers.INSTALL_ROOT.as_posix(), "--config-dir")
    helpers.cleanup_client_install(client_host, client)
    helpers.cleanup_server_install(server_host, server)
    forward_pid = reverse_pid = None
    try:
        _checked(server_host, "command -v nginx || (apt-get update && DEBIAN_FRONTEND=noninteractive "
                              "apt-get install -y nginx)")
        server("server", "install", *common, helpers.SERVER_CONFIG_DIR_NAME, "--host", server_ip,
               "--profile", "vless-xhttp-tls", "--force", check=True)
        toml = helpers.read_text(server_host, TOML)
        toml, count = re.subn(r"(?m)^\[server\]\n", '[server]\nlisten = "127.0.0.1"\npublic_port = "443"\nsubscription_name = "Hub"\n', toml)
        assert count == 1, toml
        helpers.write_text(server_host, TOML, toml)
        added = server(
            "server", "user", "add", "--json", *common, helpers.SERVER_CONFIG_DIR_NAME, "--id", USER,
            "--password", "550e8400-e29b-41d4-a716-446655440051", "--host", server_ip, check=True,
        )
        link = credentials.connection_link(added.stdout or "")
        assert f"@{server_ip}:443?" in link, link
        issued = server("server", "subscription", "rotate", USER, check=True)
        subscription = re.search(r"https://\S+", issued.stdout or "").group(0)
        # A domain rule can only match a by-address request through sniffing.
        helpers.write_text(server_host, SERVER_DIR / "outbounds.append.json",
                           json.dumps({"outbounds": [{"tag": "sink", "protocol": "blackhole"}]}) + "\n")
        helpers.write_text(server_host, SERVER_DIR / "routing.rules.after-xp2p-managed.json", json.dumps(
            {"rules": [{"type": "field", "ruleTag": "sniffed", "domain": [f"full:{BLOCKED}"],
                        "outboundTag": "sink"}]}) + "\n")
        client("client", "install", *common, helpers.CLIENT_CONFIG_DIR_NAME, "--link", link,
               "--mode", "proxy", check=True)
        client("client", "redirect", "add", *common, helpers.CLIENT_CONFIG_DIR_NAME, "--cidr",
               f"{FORWARD_IP}/32", "--tag", helpers.expected_proxy_tag(server_ip), check=True)
        server("server", "redirect", "add", *common, helpers.SERVER_CONFIG_DIR_NAME, "--cidr",
               f"{REVERSE_IP}/32", "--tag", helpers.expected_reverse_tag(USER, server_ip), check=True)
        helpers.write_text(server_host, SITE, NGINX)
        _checked(server_host, "nginx -t && systemctl restart nginx")
        forward_pid = start_private_service(server_host, FORWARD_IP, PORT, "forward-ok")
        reverse_pid = start_private_service(client_host, REVERSE_IP, PORT, "reverse-ok")

        server("server", "service", "start", check=True)
        client("client", "service", "start", check=True)

        assert "stub-page" in _checked(client_host, f"curl -sk https://{server_ip}/")
        url = f"http://{FORWARD_IP}:{PORT}/"
        assert_fetch(client_host, "127.0.0.1:51180", url, "forward-ok")
        listening = _checked(server_host, "ss -lnt")
        assert "127.0.0.1:58443" in listening and "0.0.0.0:58443" not in listening
        # The subscription listener follows the Live runtime shortly after start.
        body = _checked(client_host, "curl -sk --fail --retry 15 --retry-delay 2 --retry-connrefused "
                        f"-A v2rayN {shlex.quote(subscription)}").strip()
        published = base64.b64decode(body + "=" * (-len(body) % 4)).decode()
        assert f"@{server_ip}:443?" in published and "path=%2Fxp2p" in published, published
        assert "#front%20%C2%B7%20Hub" in published, published
        headers = _checked(client_host, f"curl -sk --fail -D - -o /dev/null -A v2rayN {shlex.quote(subscription)}")
        title = re.search(r"(?im)^profile-title: base64:(\S+)", headers).group(1)
        assert base64.b64decode(title).decode() == "front · Hub", headers
        blocked = client_host.run(
            f"curl -s --fail --max-time 5 --socks5 127.0.0.1:51180 -H 'Host: {BLOCKED}' {url}")
        assert blocked.rc != 0, "the sniffed domain did not reach the domain rule"
        assert_fetch(server_host, "127.0.0.1:51080", f"http://{REVERSE_IP}:{PORT}/", "reverse-ok")

        # User changes must reach the running inbound without dropping reverse tunnels.
        reverse_url = f"http://{REVERSE_IP}:{PORT}/"
        server("server", "user", "add", *common, helpers.SERVER_CONFIG_DIR_NAME, "--id", "second@example.test",
               "--password", "550e8400-e29b-41d4-a716-446655440052", "--host", server_ip, check=True)
        assert_fetch(server_host, "127.0.0.1:51080", reverse_url, "reverse-ok")
        assert_fetch(client_host, "127.0.0.1:51180", url, "forward-ok")
        blocked = client_host.run(
            f"curl -s --fail --max-time 5 --socks5 127.0.0.1:51180 -H 'Host: {BLOCKED}' {url}")
        assert blocked.rc != 0, "sniffing was lost after the runtime user change"
        server("server", "user", "remove", *common, helpers.SERVER_CONFIG_DIR_NAME, "--id",
               "second@example.test", "--host", server_ip, check=True)
        assert_fetch(server_host, "127.0.0.1:51080", reverse_url, "reverse-ok")
    except Exception:
        helpers.dump_failure_state(server_host, "fronting-server")
        helpers.dump_failure_state(client_host, "fronting-client")
        raise
    finally:
        client("client", "service", "stop")
        server("server", "service", "stop")
        server_host.run(f"sudo -n rm -f {SITE}; sudo -n systemctl stop nginx")
        if forward_pid is not None:
            stop_private_service(server_host, FORWARD_IP, forward_pid)
        if reverse_pid is not None:
            stop_private_service(client_host, REVERSE_IP, reverse_pid)
        helpers.cleanup_client_install(client_host, client)
        helpers.cleanup_server_install(server_host, server)
