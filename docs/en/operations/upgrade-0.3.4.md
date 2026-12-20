# Upgrade to 0.3.4

Version 0.3.4 collects deployment feedback: UDP diagnostics, connection
visibility, non-secret user fingerprints, explicit change reporting, and a
quieter OpenWrt TUN setup. Existing installations keep their Desired inputs and
share links and need no action.

## Compatibility

- The only schema change is additive: optional `client.route_table` (default
  `main`) and `client.policy_priority` (default `0`, disabled).
- JSON results gain fields only: `changed` on configuration commands and
  `fingerprint` in `server user list --json`. Existing fields are unchanged.
- `xp2p ping` over UDP needs a 0.3.4 server. TCP/HTTPS ping works with older
  servers.

## Changes

- `xp2p ping --proto udp` probes the control port over UDP, directly or through
  the tunnel. See [Diagnostics](diagnostics.md).
- `xp2p client connections` shows the tunnel connections that the client
  currently holds, which helps to verify `max_connections`.
- `server user list --json` returns a non-secret `fingerprint` per user.
- Configuration commands report `changed`, so scripts can tell an applied change
  from a no-op.
- `xp2p server install --no-user` installs a server without a bootstrap user.
- Help and [CLI workflows](../reference/cli-workflows.md) describe `*.rev` reverse tags and
  how to reach a host behind a client.

## OpenWrt TUN

Applying an unchanged TUN configuration no longer touches the network
configuration. A real change is applied to the xp2p interface only, without a
global `network reload`, so other interfaces (PPPoE, WWAN, other TUN devices)
are not restarted. Removing the interface still reloads the network.

For routers that run another policy router next to xp2p, the optional
`client.policy_priority` installs owned `to <cidr> lookup <table>` rules that
are removed when the service stops. See [TUN setup](tun-setup.md).

## Known issue

Xray-core 26.11.9 can occasionally hang during start-up; see the
[0.3.3 notes](upgrade-0.3.3.md#known-issue) and
[issue #1](https://github.com/NlightN22/xray-p2p/issues/1). Restart the service
if xp2p reports `xray-core health check failed`.

## Verification

- Debian host suite with all opt-in scenarios, run once: 165 passed, 4 failed.
  Each of the four passed when rerun in isolation. They are intermittent and
  their cause is not established; the tests now attach service state when the
  Xray API does not become ready.
- OpenWrt host suite: the TUN reconciliation, policy-rule and procd tests pass.
- Windows host suite: 48 passed. `test_windows_server_redirect_routes_os` fails
  intermittently on this host on a runtime apply deadline; it fails the same
  way on 0.3.3.
