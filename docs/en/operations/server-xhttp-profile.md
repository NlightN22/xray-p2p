# Managed VLESS XHTTP TLS server profile

The `vless-xhttp-tls` profile adds a public XHTTP inbound managed by XP2P. The
existing Trojan TLS default and VLESS Vision profile remain available. XP2P
compiles the public inbound, client link and control subscription from Desired
inputs; no manually maintained Xray inbound or Nginx proxy is required.

## Desired configuration

After installing a server with the normal defaults, select the profile in the
server Desired TOML:

```toml
[server]
profile = "vless-xhttp-tls"
certificate = "/path/to/server.crt"
key = "/path/to/server.key"

[server.xhttp]
path = "/xp2p"
mode = "stream-one"
```

The optional `server.xhttp.host` sets the XHTTP HTTP Host value. The default
path is `/xp2p`, and the default mode is `stream-one`. The profile requires a
certificate and key and valid UUID credentials for VLESS users. Its VLESS flow
is empty. Generated links and control subscriptions carry the selected path,
mode and host to clients. Client XHTTP XMUX defaults to one maximum connection;
it is a client setting and is not copied into the server inbound.

`xp2p server profile vless-xhttp-tls` is also available for a running server.
The profile command validates the candidate and uses the existing runtime apply
transaction. A failure must leave Desired and Live unchanged. Manual Desired
edits follow the watcher/service apply flow.

## Migration and verification

Changing the public listener profile changes its wire protocol. Stage matching
client endpoints and switch peers in a controlled maintenance window. Keep a
restorable Desired/Live snapshot and the previous package until client egress,
reverse channels and management access have been checked. Existing Trojan
passwords must be migrated to UUID credentials before selecting the VLESS
profile. Keep the same certificate trust policy and verify each generated link.

Before publishing a release, run the focused Debian integration module in
`tests/host/linux/test_server_xhttp.py` using
`scripts/tests/run_server_xhttp.ps1`. It covers generated configuration and
parser acceptance, forward traffic, regeneration, reverse redirect, NAT,
user removal and control subscription rotation. Its artifacts are written under
`.logs/tests/server-xhttp-artifacts-*`. Check package and Xray core versions in
the test log; a local diagnostic package is not a published release.

XHTTP/XMUX can reduce concurrent TCP connections but does not guarantee one
connection. In a prior 128-stream Debian comparison against 3x-ui, XHTTP used
one connection and substantially more Xray memory than Mux128; see
[`3xui-xhttp-verification.md`](3xui-xhttp-verification.md). That observation
does not establish router memory capacity or production performance.
