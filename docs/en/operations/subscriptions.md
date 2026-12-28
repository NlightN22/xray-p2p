# User subscriptions

Each user can have a secret HTTPS address on the server:

- a client application (v2rayN and others) reads it as a subscription that
  follows the current server profile;
- a browser opens it as a page with the connection string and the subscription
  URL, each with a QR code, in Russian or English.

Issue a user's address:

```console
xp2p server subscription rotate <user>
```

Allow the subscription TCP port in the server firewall. The port is
`server.subscription_port` in `xp2p-server.toml`; it is independent of the
tunnel and communication ports.

```console
xp2p server subscription show <user>
xp2p server subscription revoke <user>
```

`rotate` replaces the previous address. A revoked address, a disabled or removed
user and an unknown address all answer `404`. Revocation, disabling and removal
take effect when the running server applies the change, which takes a few
seconds; until then the previous address still answers. Enabling a disabled user
again restores the same address: use `rotate` or `revoke` to end it for good.
Treat the address as a password:
whoever has it can connect as that user.

## Certificate

Use a real certificate for a domain name. With a self-signed certificate the
address is still served, but browsers warn, and v2rayN, v2rayNG and Hiddify
refuse the subscription URL unless the certificate is trusted on the device. The
connection string and its QR code still work: they carry the certificate pin.

With a certificate from a private or corporate certificate authority,
third-party applications import the node, but the tunnel fails: Xray-core trusts
only its built-in roots unless the application enables the system certificate
store. Links carry the certificate pin (`pcs`, `vcn`) only for a self-signed
certificate, so use a publicly trusted certificate for third-party applications.

A certificate replaced by `xp2p server cert set` is served at once by both the
subscription port and the tunnel. Current tunnel connections drop and reconnect;
see [Server Certificates](server-certificates.md#apply-timing).

## Ports

New installations draw a free random port in 20000-49999 and listen on it: this
is a second public port besides the tunnel. Installations upgraded
from earlier releases open no new port until you enable it:

```console
xp2p server subscription enable
```

`xp2p server subscription disable` closes the port and keeps the issued
addresses.

## Advanced

`--subscription-port` chooses the port for `server install`, `server deploy` and
`server subscription enable`, for example when the firewall allows only certain
ports.

With the `vless-xhttp-tls` profile, links carry the XMUX settings, including
`maxConnections`, in the `extra` parameter. Releases before this feature reject
that parameter, so `xp2p server user list` and the other xp2p commands keep
printing links without it. Use those links for xp2p clients. xp2p clients that
read the subscription address receive the links without `extra`.

On every profile, the links for the page and for other applications repeat the
certificate pin of a self-signed certificate as `pcs` and `vcn`. xp2p 0.3.2 and
earlier reject these names, so give such clients the link that xp2p commands
print.

## Advanced: readable profile names

By default client applications show the user label. To show a person's name and
a short server name instead, set in `xp2p-server.toml`:

```toml
[server]
subscription_name = "Office"
```

The profile and node are then named `Anna Petrova · Office`, cut to 25
characters. The name comes from the identity directory, or else from the part of
the email or label before `@`. This puts names into the subscription, so it is
off by default. Tokens, credentials and the links xp2p clients receive do not
change.
