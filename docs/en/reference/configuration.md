# Configuration

This page describes configuration inputs and where xp2p looks for them. For the strict Desired -> Live apply rules, see [Apply flow](../flows/apply-flow.md) and [Config compilation](../flows/config-compilation.md).

## Config root

By default, xp2p uses `XP2P_CONFIG_ROOT` when set, otherwise platform defaults (for example `/etc/xp2p` on Linux/OpenWrt).

## Load order (CLI)

When a command loads configuration, it merges settings in this order:

1. Built-in defaults
2. Optional config file(s)
3. Environment variables
4. CLI overrides

By default, it loads `xp2p-client.toml` and `xp2p-server.toml` from the config root; override with `--config path/to/file`. TOML and YAML are supported.

Settings map 1:1 to environment variables via the `XP2P_` prefix (`XP2P_SERVER_INSTALL_DIR`, `XP2P_CLIENT_SERVER_ADDRESS`, etc.). A sample file lives at `config_templates/xp2p.example.yaml`.

## Editor schema

The repository includes Taplo-compatible JSON schemas for TOML Desired inputs:

- `schemas/xp2p-client.schema.json`
- `schemas/xp2p-server.schema.json`

VS Code with the Taplo extension reads `taplo.toml` from the repository root and applies these schemas to `xp2p-client.toml` and `xp2p-server.toml`. The schemas cover xp2p TOML inputs only; they do not validate generated Xray JSON artifacts.

The schema files are generated from the persisted Go configuration models. Run `make schema` after changing those models, `make schema-check` to detect drift without changing files, `make schema-test` to validate schemas and fixtures, and `make schema-compat` to prove that versioned legacy Desired fixtures remain valid in both the schema and runtime decoders. Do not edit files under `schemas/` manually.

During development, editors may use a schema from `main`, such as `https://raw.githubusercontent.com/NlightN22/xray-p2p/main/schemas/xp2p-client.schema.json`. Released configurations must use an immutable tag URL such as `https://raw.githubusercontent.com/NlightN22/xray-p2p/vX.Y.Z/schemas/xp2p-client.schema.json`; never bind a released version to a mutable branch URL.

## Global flags

Every command shares global flags such as `--config`, `--log-level` (`debug|info|warn|error`), `--log-json`, and `--version`.

Advanced / troubleshooting:

- Override the config file path with `--config path/to/file` for one-off runs.
- On Windows, `xp2p client|server service start --log-level <level>` can persist `XP2P_LOG_LEVEL` into the service environment for worker processes. Packages and services still run with default parameters.

## Xray version check

Runtime checks validate the pinned xray version before launch. Override with:

- `XP2P_XRAY_SKIP_VERSION_CHECK=1` (skip the check)
- `XP2P_XRAY_ALLOW_MISMATCH=1` (warn and continue on mismatches)

## Client TCP multiplexing

XP2P enables Xray TCP Mux on managed Trojan and VLESS proxy outbounds, including
the selected outbound of each endpoint group. VLESS Vision profiles are excluded
because Vision accounts reject multiplexed TCP traffic under this policy. The
default per-connection concurrency is 128 streams. XP2P preserves the normal
UDP path, including UDP/443, by leaving XUDP disabled and using the UDP/443
`skip` policy. Managed diagnostic probes use a separate outbound with the same
endpoint and TLS settings, so they can test new hub connections after an outage.

To preserve the previous per-stream TCP behavior, set this in the client Desired
file `xp2p-client.toml`:

```toml
[client.xray]
mux_enabled = false
```

Existing client files inherit the default with no file migration. A running
client uses the normal Desired watcher for manual edits. Outbound changes use
Xray HandlerService RemoveOutbound and AddOutbound, then read back
SenderSettings through ListOutbounds before publishing Live. When the client
is stopped, the next start compiles the saved setting. With a rollback to a
previous package, restore the saved Desired and Live state through the normal
package rollback procedure.

## VLESS over XHTTP with TLS

For a hub with a VLESS XHTTP TLS inbound, use the `vless-xhttp-tls` profile
in a client Desired endpoint or import a compatible VLESS URI through a
URI-list subscription. Configure the same path on both ends and use an empty
VLESS flow on the hub. The hub certificate must be valid for `server_name`
or satisfy the configured certificate pin. XP2P defaults XHTTP ALPN to
`h2` and uses the transport's XMUX pool.

```toml
[[client.endpoints]]
profile = "vless-xhttp-tls"
hostname = "hub.example.com"
address = "hub.example.com"
tag = "hub-xhttp"
port = 443
user = "router"
password = "550e8400-e29b-41d4-a716-446655440000"
server_name = "hub.example.com"

[client.endpoints.xhttp]
path = "/tunnel"
```

Keep the existing endpoint during migration. Add the new tag to the intended
endpoint group after validating reachability. Use `heartbeat_mode = "auto"`
for a third-party hub whose readiness capabilities must be discovered. Test
SOCKS egress and failover in both directions before removing the existing
endpoint. Groups containing XHTTP keep the physical hub outbounds stable.
XP2P updates the group routing rules when selection changes so existing XMUX
pools can be reused. If no member is available, group routes fail closed.

Advanced:

- `client.endpoints.xhttp.mode` accepts `stream-one`, `stream-up`, `packet-up`
  and `auto`. Desired endpoints use `stream-one` by default. URI imports
  preserve the advertised mode or use `auto` when it is absent.
- `client.endpoints.xhttp.host` overrides the HTTP Host value separately from
  the TLS server name. Normally the server name supplies the default Host.
- `client.endpoints.xhttp.max_connections` sets the XMUX pool size and defaults
  to one. The pool stops assigning new work to a connection after 900 requests or 1800 seconds of reuse.
  HTTP/2 limits and renewal can affect the number of actual TCP sockets.
  It limits the Xray XMUX pool and does not promise exactly one TCP socket:
  Xray opens a new connection when a limit expires, and control requests use
  their own connections. Run `xp2p client connections` to see the live count.
- `[client.xray].mux_enabled` controls Mux.Cool on compatible RAW profiles.
  XHTTP always uses its own XMUX pool.
- For third-party URI subscriptions, supported XHTTP URI parameters include
  `type=xhttp`, `security=tls`, `sni`, `host`, `path` and `mode`. Arbitrary
  XHTTP `extra` settings require a separate client capability.

### Upgrade and rollback

Existing Trojan and Vision Desired files remain valid without edits. The
upgrade recompiles Live from the saved Desired files. Trojan receives the
TCP Mux default described above, and the existing Vision profile keeps its
previous transport behavior. XHTTP is selected by adding an endpoint or
importing an offer. Keep a backup of Desired, Live and LKG before changing a
running node. If the new endpoint fails validation or egress, revert the
endpoint-group selection and restore the previous Desired or package as
appropriate.

The package bundles Xray 26.11.9. See the
[upgrade and automatic reverse migration guide](../operations/xray-26.11.9-upgrade-preparation.md)
for coordinated peer upgrades, TLS trust, loopback forwarding and rollback.

## Xray asset files

Use `xray_assets` when routing rules reference xray-core `.dat` assets such as `geoip.dat`, `geosite.dat`, or `ext:<file>:...` files.

```toml
[[xray_assets.files]]
name = "geoip.dat"
url = "https://example.com/geoip.dat"

[[xray_assets.files]]
name = "geosite.dat"
url = "https://example.com/geosite.dat"
```

During service/run startup, xp2p checks the Live `xray.json` and the configured asset list before starting xray-core. Missing configured files are downloaded into the xray asset directory. Missing files found in routing rules but not configured fail startup with a clear preflight error.

Advanced:

- `xray_assets.stale_after` sets a shared refresh interval for all configured files.
- `xray_assets.files[].stale_after` overrides the shared refresh interval for one file.
- Empty or `0` `stale_after` disables periodic refresh while still requiring the file to exist.
- xp2p uses `XRAY_LOCATION_ASSET` when it is set; otherwise it uses the directory that contains the resolved `xray` binary.
