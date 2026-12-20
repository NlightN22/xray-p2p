# CLI workflows

This page is a command-oriented cheat sheet. For conceptual details, see [Deploy flow](../flows/deploy-flow.md) and [Apply flow](../flows/apply-flow.md).

On Linux run commands that change system state as root (use `sudo`).

## Server lifecycle

Server commands manage xray inbound listeners, TLS assets, and user state. A common flow looks like:

```bash
xp2p server install --host edge.example.com
xp2p server service start

# Manage users and reverse bridges
xp2p server user add --id branch@example.com --password S3cret
xp2p server user list
xp2p server user remove --id branch@example.com
xp2p server reverse list

# Networking helpers
xp2p server redirect add --cidr 10.20.0.0/16
xp2p server redirect list
xp2p server redirect remove --cidr 10.20.0.0/16
xp2p server forward add --target 192.0.2.10:22
xp2p server forward list
xp2p server forward remove --target 192.0.2.10:22

# Linux/OpenWrt only (dnsmasq integration)
xp2p server dns-forward add --domain corp.example --target 10.10.10.53:53
xp2p server dns-forward list
xp2p server dns-forward remove --domain corp.example

# TLS upkeep
xp2p server cert set --cert /path/to/fullchain.pem --key /path/to/privkey.pem
xp2p server cert state
```

### Reaching a host behind a client

A `<user><host>.rev` name selects a reverse portal. It is also a diagnostic
marker for `xp2p ping`; it is not an address that applications can open. To reach
a service behind the client, such as SSH on `10.11.11.1:22`, add a server redirect
for that network through the portal:

```bash
xp2p server redirect add --cidr 10.11.11.1/32 --user branch@example.com
```

### Advanced: install without a bootstrap user

`xp2p server install` creates a random user and its reverse portal. When users
are managed declaratively, skip it to avoid an unused entry:

```bash
xp2p server install --host edge.example.com --no-user
```

For certificate lifecycle details, including replacement, removal scope, copy behavior, and renewal hooks, see [Server Certificates](../operations/server-certificates.md).

`dns-forward remove` removes the managed dnsmasq domain entry. It removes an xray forward only when that forward was created and is still owned by dns-forward, and no other dns-forward domain uses the same listen port.

Server defaults to proxy mode (`server.tun_enabled = false`). Enable TUN explicitly via config or `XP2P_SERVER_TUN_ENABLED=true` when needed.

## Client lifecycle

Client commands configure OpenWrt routers, Linux hosts, or Windows workstations. Release archives already place `xray` next to `xp2p`, so keep both binaries together when copying the installation directory between hosts.

```bash
# Install from trojan:// link (auto-populates user, host, password, TLS settings)
xp2p client install --link "trojan://PASSWORD@edge.example.com:62022?security=tls#office@example.com"

xp2p client list
xp2p client service start

# LAN policy helpers
xp2p client redirect add --cidr 192.168.10.0/24
xp2p client redirect add --domain "*.corp.example"
xp2p client redirect remove --cidr 192.168.10.0/24
xp2p client redirect list

# Forwards and reverse tunnels
xp2p client forward add --target 192.0.2.10:22
xp2p client forward list
xp2p client forward remove --target 192.0.2.10:22
xp2p client reverse list

# DNS/DHCP helpers

# Linux/OpenWrt only (dnsmasq integration)
xp2p client dns-forward add --domain dev.example --target 10.10.10.53:53
xp2p client dns-forward list
xp2p client dns-forward remove --domain dev.example
```

`dns-forward remove` follows the same ownership rule for client and server roles: pre-existing forwards are preserved, and shared dns-forward-owned forwards remain until the last domain using that listen port is removed.

## External subscriptions

An external subscription is a server-authoritative set of connection offers. Each published Trojan or VLESS URI keeps its own protocol, transport, security settings, and credential. Refresh replaces only endpoints owned by that subscription; manually configured endpoints and other subscriptions are unchanged.

```bash
xp2p client subscription add provider-main "https://panel.example/sub/SECRET"
xp2p client subscription status
xp2p client subscription offers
xp2p client subscription refresh provider-main
xp2p client subscription remove provider-main
```

The subscription URL is a bearer secret. Keep it out of logs and shared shell history. A failed or malformed refresh preserves the last known good snapshot and the current live runtime.

Advanced options:

- Manual client fields (no link): `xp2p client install --host <host> --user <user> --password <password>`.
- Self-signed TLS: add `--allow-insecure` to `xp2p client install`.
- Select mode during install: `xp2p client install --mode proxy|tun` (and `--tun-mode full|split` when using TUN).
- Full removal: `xp2p client remove --all` removes client configuration and binaries.
