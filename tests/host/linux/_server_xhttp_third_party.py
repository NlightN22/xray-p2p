"""Stock xray-core client configured only from standard share-link fields."""
from __future__ import annotations

import base64
import json
import shlex
from urllib.parse import parse_qs, unquote, urlsplit

from tests.host.host_common.polling import wait_until

ROOT = "/tmp/xp2p-third-party"
XRAY = "/etc/xp2p/bin/xray"
SOCKS_PORT = 51299
HTTP_PORT = 18081


def client_config(link: str) -> dict:
    parsed = urlsplit(link)
    query = {key: values[0] for key, values in parse_qs(parsed.query).items()}
    assert parsed.scheme == "vless" and query["type"] == "xhttp" and query["security"] == "tls"
    assert not query.get("flow")
    xhttp = {key: query[key] for key in ("path", "mode", "host") if query.get(key)}
    tls = {"serverName": query["sni"], "alpn": query["alpn"].split(",")}
    if query.get("pcs"):
        tls["pinnedPeerCertSha256"] = query["pcs"]
        tls["verifyPeerCertByName"] = query["vcn"]
    user = {"id": unquote(parsed.username), "encryption": query["encryption"]}
    return {
        "inbounds": [{"listen": "127.0.0.1", "port": SOCKS_PORT, "protocol": "socks", "settings": {"udp": False}}],
        "outbounds": [{
            "protocol": "vless",
            "settings": {"vnext": [{"address": parsed.hostname, "port": parsed.port, "users": [user]}]},
            "streamSettings": {"network": "xhttp", "security": "tls", "tlsSettings": tls, "xhttpSettings": xhttp},
        }],
    }


def _sh(host, script: str):
    return host.run(f"sudo -n /bin/sh -c {shlex.quote(script)}")


def start_http(host, address: str) -> None:
    result = _sh(host, (
        f"mkdir -p {ROOT} && echo third-party-ok > {ROOT}/marker && "
        f"(nohup python3 -m http.server {HTTP_PORT} --bind {address} --directory {ROOT} "
        f">{ROOT}/http.log 2>&1 & echo $! > {ROOT}/http.pid)"
    ))
    assert result.rc == 0, result.stderr


def start_client(host, link: str) -> None:
    encoded = base64.b64encode(json.dumps(client_config(link)).encode()).decode()
    result = _sh(host, (
        f"mkdir -p {ROOT} && echo {encoded} | base64 -d > {ROOT}/config.json && "
        f"(nohup {XRAY} run -config {ROOT}/config.json >{ROOT}/xray.log 2>&1 & echo $! > {ROOT}/xray.pid)"
    ))
    assert result.rc == 0, result.stderr


def wait_for_access(host, address: str, *, allowed: bool) -> None:
    def _poll():
        if host.run(f"ss -ltn | grep -q ':{SOCKS_PORT} '").rc != 0:
            return None
        result = host.run(
            f"curl --silent --max-time 8 --socks5-hostname 127.0.0.1:{SOCKS_PORT} "
            f"http://{address}:{HTTP_PORT}/marker"
        )
        return True if (result.stdout.strip() == "third-party-ok") == allowed else None

    wait_until(f"third-party access allowed={allowed}", _poll, timeout_seconds=30, poll_interval=1)


def stop(host) -> None:
    _sh(host, f"for f in {ROOT}/*.pid; do [ -f \"$f\" ] && kill $(cat \"$f\") 2>/dev/null; done; rm -rf {ROOT}")
