#!/usr/bin/env python3
"""Provision a 3x-ui 3.x hub for XP2P through the panel API.

`forward` creates the public Trojan inbound. `reverse` adds the loopback VLESS
registration inbound, its Trojan fallback and a loopback SOCKS probe that sends
hub traffic into the reverse portal.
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
PROBE_PORT = 18088


class Panel:
    def __init__(self):
        self.opener = urllib.request.build_opener(
            urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar())
        )
        deadline = time.monotonic() + 60
        while True:
            try:
                self.token = self.open("/csrf-token")["obj"]
                break
            except OSError:
                if time.monotonic() >= deadline:
                    raise
                time.sleep(0.5)
        self.post("/login", {"username": "admin", "password": "admin"})

    def open(self, path, data=None, headers=None):
        request = urllib.request.Request(BASE + path, data=data, headers=headers or {})
        try:
            with self.opener.open(request, timeout=20) as response:
                return json.load(response)
        except urllib.error.HTTPError as error:
            body = error.read().decode(errors="replace")
            raise RuntimeError(f"3x-ui API {path}: HTTP {error.code}: {body[:800]}") from error

    def post(self, path, value=None, form=False):
        if form:
            data, kind = urllib.parse.urlencode(value).encode(), "application/x-www-form-urlencoded"
        else:
            data, kind = json.dumps(value or {}).encode(), "application/json"
        result = self.open(path, data, {"Content-Type": kind, "X-CSRF-Token": self.token})
        if not result.get("success"):
            raise RuntimeError(f"3x-ui API {path} failed: {result.get('msg')}")
        return result.get("obj")


def add_inbound(panel, remark, listen, port, protocol, settings, stream):
    return panel.post("/panel/api/inbounds/add", {
        "remark": remark, "enable": "true", "listen": listen, "port": port,
        "protocol": protocol, "settings": json.dumps(settings),
        "streamSettings": json.dumps(stream),
        "sniffing": json.dumps({"enabled": False, "destOverride": []}),
    }, form=True)["id"]


def forward(args):
    panel = Panel()
    stream = {
        "network": "tcp", "security": "tls", "tcpSettings": {"header": {"type": "none"}},
        "tlsSettings": {
            "serverName": "xp2p-integration.local",
            "certificates": [{"certificateFile": CERT, "keyFile": KEY}],
        },
    }
    inbound = add_inbound(panel, "xp2p-public", "0.0.0.0", PUBLIC_PORT, "trojan",
                          {"clients": [], "fallbacks": []}, stream)
    panel.post("/panel/api/clients/add", {"inboundIds": [inbound], "client": {
        "email": args.email, "password": args.password, "subId": "xp2preverse", "enable": True,
    }})
    panel.post("/panel/api/server/restartXrayService", {})
    print(json.dumps({"inbound": inbound, "port": PUBLIC_PORT}))


def reverse(args):
    panel = Panel()
    inbounds = panel.open("/panel/api/inbounds/list")["obj"]
    public = next(item["id"] for item in inbounds if item["port"] == PUBLIC_PORT)
    child = add_inbound(panel, "xp2p-registration", "127.0.0.1", REGISTRATION_PORT, "vless",
                        {"clients": [], "decryption": "none", "fallbacks": []},
                        {"network": "tcp", "security": "none"})
    panel.post("/panel/api/clients/add", {"inboundIds": [child], "client": {
        "email": "reverse-" + args.email, "id": args.uuid, "enable": True,
        "subId": "xp2pregistration", "reverse": {"tag": args.tag},
    }})
    panel.post(f"/panel/api/inbounds/{public}/fallbacks", {"fallbacks": [{"childId": child}]})

    current = panel.post("/panel/xray/", {}, form=True)
    current = json.loads(current) if isinstance(current, str) else current
    template = current["xraySetting"]
    template.setdefault("inbounds", []).append({
        "tag": "reverse-probe", "listen": "127.0.0.1", "port": PROBE_PORT,
        "protocol": "socks", "settings": {"auth": "noauth", "udp": False},
    })
    template.setdefault("routing", {}).setdefault("rules", []).insert(
        0, {"type": "field", "inboundTag": ["reverse-probe"], "outboundTag": args.tag})
    panel.post("/panel/xray/update", {"xraySetting": json.dumps(template),
                                      "outboundTestUrl": current["outboundTestUrl"]}, form=True)
    panel.post("/panel/api/server/restartXrayService", {})
    print(json.dumps({"registration_inbound": child, "probe_port": PROBE_PORT}))


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("action", choices=["forward", "reverse"])
    parser.add_argument("--email", required=True)
    parser.add_argument("--password")
    parser.add_argument("--uuid")
    parser.add_argument("--tag")
    arguments = parser.parse_args()
    {"forward": forward, "reverse": reverse}[arguments.action](arguments)
