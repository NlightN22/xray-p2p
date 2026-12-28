# Split DNS on the server

The server can answer the DNS traffic (port 53) of tunnel users itself: names of
chosen domains are resolved by their own DNS server, for example an office one
behind a reverse tunnel, and every other name by public resolvers.

Add to `xp2p-server.toml`:

```toml
[server.dns]
servers = ["1.1.1.1", "8.8.8.8"]

[[server.dns.zones]]
domains = ["corp.example"]
server = "10.20.0.53"
via = "user-example.test-hub.example.rev"
```

`via` is the outbound that reaches the zone server, usually a reverse tunnel tag
from `xp2p server reverse list`. Changes of `users` and `via` apply to the
running server; other DNS settings restart the service.

Interception covers every tunnel user and takes precedence over redirects, so
access rules of redirects do not limit who can resolve zone names. Use `users`
to restrict it.

Clients must send their DNS queries through the tunnel: the address they use as
a DNS server has to be covered by a client redirect or full tunnel mode.

## Advanced

- `users = ["anna@example.test"]` limits interception to these user labels.
  Other users' DNS traffic is routed as usual.
- `servers` and a zone `server` are IP addresses with an optional port.
- A domain also matches its subdomains. It may carry an Xray prefix such as
  `full:`.
- Only A and AAAA queries are resolved by zone. Other record types of a zone get
  an empty answer, so names of the zone never reach public resolvers. Other
  record types of other names go to the first of `servers`.
- When the zone server is unreachable, its names fail; they are not retried on
  the public resolvers. The same happens when the `via` outbound is mistyped or no longer
  exists, for example after its user is removed.
- Rules in `routing.rules.after-xp2p-system.json` take precedence over the DNS
  rules.
- With a routing `domainStrategy` other than `AsIs`, Xray also uses these
  resolvers to match IP rules for all traffic.
