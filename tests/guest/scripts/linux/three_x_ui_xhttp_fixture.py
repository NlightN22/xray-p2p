#!/usr/bin/env python3
"""Create synthetic comparison inbounds through the real 3x-ui API."""

import argparse
import asyncio
import base64
import http.cookiejar
import json
import signal
import time
import urllib.error
import urllib.parse
import urllib.request


BASE = "http://127.0.0.1:2053"
CERT = "/etc/x-ui/fixture-cert.pem"
KEY = "/etc/x-ui/fixture-key.pem"
ECHO_PORT = 18081


def configure():
    opener = urllib.request.build_opener(
        urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar())
    )

    def post(path, fields):
        data = urllib.parse.urlencode(fields).encode()
        try:
            with opener.open(BASE + path, data=data, timeout=15) as response:
                result = json.load(response)
        except urllib.error.HTTPError as error:
            body = error.read().decode(errors="replace")
            raise RuntimeError(f"3x-ui API {path}: HTTP {error.code}: {body[:800]}") from error
        if not result.get("success"):
            raise RuntimeError("3x-ui API operation failed: " + path)
        return result

    deadline = time.monotonic() + 60
    while True:
        try:
            post("/login", {"username": "admin", "password": "admin"})
            break
        except (OSError, RuntimeError):
            if time.monotonic() >= deadline:
                raise
            time.sleep(0.5)
    settings_response = post("/panel/xray/", {})["obj"]
    settings_response = json.loads(settings_response) if isinstance(settings_response, str) else settings_response
    template = settings_response["xraySetting"]
    echo_rule = {"type": "field", "ip": ["10.62.10.12/32"], "port": str(ECHO_PORT),
                 "network": "tcp", "outboundTag": "direct"}
    template.setdefault("routing", {}).setdefault("rules", []).insert(0, echo_rule)
    post("/panel/xray/update", {"xraySetting": json.dumps(template),
                               "outboundTestUrl": settings_response["outboundTestUrl"]})
    records = []
    for protocol, port, source in (
        ("trojan", 16446, "xp2pcomparetrojan"),
        ("vless", 16445, "xp2pcomparexhttp"),
    ):
        user = {"email": source + "@example.test", "subId": source, "enable": True}
        if protocol == "trojan":
            user["password"] = "fixture-comparison-password"
            settings = {"clients": [user], "fallbacks": []}
        else:
            user.update(id="550e8400-e29b-41d4-a716-446655440002", flow="")
            settings = {"clients": [user], "decryption": "none", "fallbacks": []}
        stream = {
            "network": "xhttp" if protocol == "vless" else "tcp",
            "security": "tls",
            "tlsSettings": {
                "serverName": "xp2p-integration.local",
                "alpn": ["h2"] if protocol == "vless" else ["http/1.1"],
                "certificates": [{"certificateFile": CERT, "keyFile": KEY}],
            },
        }
        if protocol == "vless":
            stream["xhttpSettings"] = {"path": "/xp2p-comparison", "mode": "stream-one"}
        else:
            stream["tcpSettings"] = {"header": {"type": "none"}}
        fields = {
            "remark": source, "enable": "true", "listen": "0.0.0.0", "port": port,
            "protocol": protocol, "settings": json.dumps(settings),
            "streamSettings": json.dumps(stream),
            "sniffing": json.dumps({"enabled": False, "destOverride": []}),
        }
        post("/panel/api/inbounds/add", fields)
        records.append({"port": port, "source": source, "protocol": protocol,
                        "streamSettings": stream, "settings": settings})
    post("/panel/api/server/restartXrayService", {})
    for record in records:
        deadline = time.monotonic() + 30
        while True:
            try:
                url = "http://127.0.0.1:2096/sub/" + record["source"]
                with urllib.request.urlopen(url, timeout=3) as response:
                    body = base64.b64decode(response.read()).decode()
                if len(body.splitlines()) == 1 and body.startswith(record["protocol"] + "://"):
                    break
            except (OSError, ValueError):
                pass
            if time.monotonic() >= deadline:
                raise RuntimeError("3x-ui did not publish the comparison subscription")
            time.sleep(0.5)
    print(json.dumps({"inbounds": records, "echo_port": ECHO_PORT,
                      "echo_routing_exception": echo_rule}), flush=True)


async def echo():
    stop = asyncio.Event()
    loop = asyncio.get_running_loop()
    for sig in (signal.SIGTERM, signal.SIGINT):
        loop.add_signal_handler(sig, stop.set)
    tasks = set()
    writers = set()

    async def connection(reader, writer):
        task = asyncio.current_task()
        tasks.add(task)
        writers.add(writer)
        try:
            while data := await reader.read(65536):
                writer.write(data)
                await writer.drain()
        except (ConnectionError, asyncio.CancelledError):
            pass
        finally:
            writer.close()
            await writer.wait_closed()
            writers.discard(writer)
            tasks.discard(task)

    server = await asyncio.start_server(connection, "0.0.0.0", ECHO_PORT)
    async with server:
        await stop.wait()
    for writer in list(writers):
        writer.close()
    if tasks:
        await asyncio.gather(*list(tasks), return_exceptions=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("action", choices=["configure", "echo"])
    args = parser.parse_args()
    configure() if args.action == "configure" else asyncio.run(echo())
