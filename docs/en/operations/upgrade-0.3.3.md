# Upgrade to 0.3.3

Version 0.3.3 adds the opt-in `vless-xhttp-tls` server profile. Existing
installations keep their profile, Desired inputs and share links, and need no
action.

## Compatibility

- The only schema change is additive: the optional `[server.xhttp]` section.
- Legacy flat tunnel fields, including `server.trojan_users`, are still read.
- Trojan and Vision share links are unchanged.

## Changes

- The server can manage users and issue links for `vless-xhttp-tls`. For a
  self-signed certificate, links carry the pin as `pcs` and the verification
  name as `vcn`.
- Clients install, deploy and add endpoints from XHTTP links, and follow the
  server control subscription.
- `server user add --link` accepts VLESS links.
- `client deploy` accepts a VLESS link returned by the server.

## Before switching a server to XHTTP

Upgrade every client to 0.3.3 first: older clients cannot install the new links.
All users need UUID credentials. See
[Managed VLESS XHTTP TLS server profile](server-xhttp-profile.md).

## Known issue

Xray-core 26.11.9 can occasionally hang during start-up. xp2p then reports
`xray-core health check failed`. A reproduced hang was inside Xray's IP matcher
construction, waiting for a forced garbage collection that never returned; the
failures seen in tests are assumed, not proven, to have the same cause. Restart
the service if this happens. A possibly related intermittent failure is tracked
in [issue #1](https://github.com/NlightN22/xray-p2p/issues/1).

## Verification

The complete Linux host suite with all opt-in scenarios ran once: 165 passed
and 1 failed with a start-up timeout, assumed to be the known issue above. The failed test passed when
rerun without changes. Changes made after that run were verified by Go tests and
the focused XHTTP host module.
