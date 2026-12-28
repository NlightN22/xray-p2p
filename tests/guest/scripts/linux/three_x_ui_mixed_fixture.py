#!/usr/bin/env python3
"""Run legacy and native VLESS reverse together on a 3x-ui 2.8.11 hub.

`forward` creates one public Trojan inbound for both clients, with a fallback to
the loopback registration port. `reverse` adds to the Xray template everything
the panel cannot express: the VLESS registration inbound, the legacy portal,
both registration rules and one loopback SOCKS probe per client.
"""

import argparse
import http.cookiejar
import json
import time
import urllib.error
import urllib.parse
import urllib.request


BASE = "http://127.0.0.1:2053"
CERT = "/etc/x-ui/fixture-cert.pem"
KEY = "/etc/x-ui/fixture-key.pem"
PUBLIC_PORT = 16446
REGISTRATION_PORT = 16460
NATIVE_PROBE_PORT = 18088
LEGACY_PROBE_PORT = 18089


def login():
    opener = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))

    def post(path, fields):
        data = urllib.parse.urlencode(fields).encode()
        try:
            with opener.open(BASE + path, data=data, timeout=20) as response:
                result = json.load(response)
        except urllib.error.HTTPError as error:
            body = error.read().decode(errors="replace")
            raise RuntimeError(f"3x-ui API {path}: HTTP {error.code}: {body[:800]}") from error
        if not result.get("success"):
            raise RuntimeError(f"3x-ui API {path} failed: {result.get('msg')}")
        return result.get("obj")

    deadline = time.monotonic() + 60
    while True:
        try:
            post("/login", {"username": "admin", "password": "admin"})
            return post
        except (OSError, RuntimeError):
            if time.monotonic() >= deadline:
                raise
            time.sleep(0.5)


def forward(args):
    post = login()
    users = [{"email": email, "password": password, "enable": True, "subId": email.split("@")[0]}
             for email, password in (user.split("=", 1) for user in args.user)]
    stream = {
        "network": "tcp", "security": "tls", "tcpSettings": {"header": {"type": "none"}},
        "tlsSettings": {
            "serverName": "xp2p-integration.local",
            "certificates": [{"certificateFile": CERT, "keyFile": KEY}],
        },
    }
    post("/panel/api/inbounds/add", {
        "remark": "xp2p-public", "enable": "true", "listen": "0.0.0.0", "port": PUBLIC_PORT,
        "protocol": "trojan", "streamSettings": json.dumps(stream),
        "settings": json.dumps({"clients": users, "fallbacks": [{"dest": f"127.0.0.1:{REGISTRATION_PORT}"}]}),
        "sniffing": json.dumps({"enabled": False, "destOverride": []}),
    })
    post("/panel/api/server/restartXrayService", {})


def reverse(args):
    post = login()
    current = post("/panel/xray/", {})
    current = json.loads(current) if isinstance(current, str) else current
    template = current["xraySetting"]
    inbounds = template.setdefault("inbounds", [])
    inbounds.append({
        "tag": "reverse-registration", "listen": "127.0.0.1", "port": REGISTRATION_PORT,
        "protocol": "vless",
        "settings": {"decryption": "none", "clients": [
            {"id": args.uuid, "email": "reverse-native", "reverse": {"tag": args.native_tag}}]},
        "streamSettings": {"network": "tcp", "security": "none"},
    })
    for tag, port in (("probe-native", NATIVE_PROBE_PORT), ("probe-legacy", LEGACY_PROBE_PORT)):
        inbounds.append({"tag": tag, "listen": "127.0.0.1", "port": port,
                         "protocol": "socks", "settings": {"auth": "noauth", "udp": False}})
    template.setdefault("reverse", {}).setdefault("portals", []).append(
        {"tag": args.legacy_tag, "domain": args.legacy_tag})
    template.setdefault("routing", {}).setdefault("rules", [])[:0] = [
        {"type": "field", "inboundTag": ["probe-native"], "outboundTag": args.native_tag},
        {"type": "field", "inboundTag": ["probe-legacy"], "outboundTag": args.legacy_tag},
        {"type": "field", "domain": ["full:" + args.legacy_tag], "user": [args.legacy_user],
         "outboundTag": args.legacy_tag},
    ]
    post("/panel/xray/update", {"xraySetting": json.dumps(template),
                                "outboundTestUrl": current["outboundTestUrl"]})
    post("/panel/api/server/restartXrayService", {})


def restart(args):
    login()("/panel/api/server/restartXrayService", {})


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("action", choices=["forward", "reverse", "restart"])
    parser.add_argument("--user", action="append", default=[], help="email=password")
    parser.add_argument("--uuid")
    parser.add_argument("--native-tag")
    parser.add_argument("--legacy-tag")
    parser.add_argument("--legacy-user")
    arguments = parser.parse_args()
    {"forward": forward, "reverse": reverse, "restart": restart}[arguments.action](arguments)
