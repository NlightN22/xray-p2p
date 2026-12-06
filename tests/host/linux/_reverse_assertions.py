from __future__ import annotations

import hashlib
import hmac
import uuid


def reverse_credential(secret: str, tag: str) -> str:
    value = bytearray(hmac.new(secret.strip().encode(), ("xp2p:reverse:v1\0" + tag).encode(), hashlib.sha256).digest()[:16])
    value[6] = value[6] & 15 | 80
    value[8] = value[8] & 63 | 128
    return str(uuid.UUID(bytes=bytes(value)))


def assert_server_reverse_routing(routing: dict, reverse_tag: str, *, user: str | None = None) -> None:
    assert "reverse" not in routing, "Unsupported legacy reverse section survived compilation"
    accepted = []
    expected = set()
    for inbound in routing.get("inbounds", []):
        for account in inbound.get("settings", {}).get("clients", []):
            if account.get("reverse", {}).get("tag") == reverse_tag:
                accepted.append(account["id"])
            elif user and account.get("email") in (user, user + ".previous"):
                secret = account.get("password") or account.get("id")
                expected.add(reverse_credential(secret, reverse_tag))
    assert accepted, f"Native reverse portal {reverse_tag} has no authenticated account"
    if user:
        assert expected and set(accepted) == expected, "Reverse accounts lost their user/rotation binding"
    for rule in routing.get("routing", {}).get("rules", []):
        assert not (rule.get("outboundTag") == reverse_tag and f"full:{reverse_tag}" in rule.get("domain", [])), "Obsolete registration rule survived migration"


def assert_client_reverse_artifacts(routing: dict, reverse_tag: str, endpoint_tag: str) -> None:
    assert "reverse" not in routing, "Unsupported legacy reverse section survived compilation"
    outbounds = routing.get("outbounds", [])
    registrations = [entry for entry in outbounds if entry.get("settings", {}).get("reverse", {}).get("tag") == reverse_tag]
    assert len(registrations) == 1, f"Expected one native reverse registration for {reverse_tag}"
    registration = registrations[0]
    endpoint = next(entry for entry in outbounds if entry.get("tag") == endpoint_tag)
    server = (endpoint["settings"].get("servers") or endpoint["settings"].get("vnext"))[0]
    account = (server.get("users") or [server])[0]
    settings = registration["settings"]
    assert registration["protocol"] == "vless"
    assert settings["address"] == server["address"] and settings["port"] == server["port"]
    assert settings["id"] == reverse_credential(account.get("password") or account.get("id"), reverse_tag)
    for field in ("serverName", "pinnedPeerCertSha256", "verifyPeerCertByName"):
        assert registration["streamSettings"]["tlsSettings"].get(field) == endpoint["streamSettings"]["tlsSettings"].get(field), f"Reverse registration changed TLS {field}"
    rules = routing.get("routing", {}).get("rules", [])
    assert any(reverse_tag in rule.get("inboundTag", []) and rule.get("outboundTag") == "direct" for rule in rules), "Reverse data egress rule is missing"
    assert not any(reverse_tag in rule.get("inboundTag", []) and f"full:{reverse_tag}" in rule.get("domain", []) for rule in rules), "Obsolete registration rule survived migration"
