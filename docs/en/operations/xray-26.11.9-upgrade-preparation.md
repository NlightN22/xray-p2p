# Xray 26.11.9 upgrade

The bundled core is Xray 26.11.9. The compiler converts XP2P-managed reverse
channels to native VLESS reverse registration. Desired channel definitions,
endpoint passwords, forward protocols, TLS identities, routing tags and
access policies remain the source of truth. Generated Live files must not
be edited manually.

## Automatic reverse registration

Each active channel receives a dedicated UUID derived with HMAC-SHA256 from
its existing tunnel credential and shared legacy registration domain, using a versioned domain
separator. The forward account is never reused as a VLESS reverse account.
Both XP2P peers derive the same value even when their local channel tags differ without rewriting Desired or storing
additional secrets. An active previous credential remains accepted during
its existing rotation grace period. Disabled users and channels cannot
register. A channel with no authorized active user remains unavailable.

On a Trojan TLS server, the existing public TLS listener forwards VLESS
registration to a loopback-only listener. Its port is the server Xray API
port plus one; compilation rejects a conflicting managed inbound port.
The public Trojan port, certificate and ordinary Trojan accounts stay intact.
On a VLESS TLS server, dedicated reverse accounts share the existing listener.
Client registration retains the endpoint TLS verification settings and uses
the existing public port. No extra public firewall port is needed.

The compiler removes only legacy registration rules and the unsupported
legacy top-level reverse object. Reverse data routes and their order remain.
Managed Freedom outbounds explicitly retain the old direct forwarding
behavior with IPv4 and IPv6 allow rules (0.0.0.0/0 and ::/0). This also
preserves reverse access to LAN and public destinations: the new core
otherwise blocks all Freedom egress from VLESS reverse. Inbound restrictions,
authentication and routing access policies still apply.
Custom appended Freedom outbounds remain user-owned.

## External hub integration

For a hub managed outside XP2P, provision the dedicated reverse account
before upgrading the client. Match the old registration domain shared by
the client bridge and server portal; their local tags may differ. The
client's generated registration outbound exposes the exact account ID for
explicit configuration export. Treat it as a tunnel credential.

For implementations that derive it independently, the algorithm is:

1. Trim the existing tunnel credential and use its UTF-8 bytes as the HMAC key.
2. Trim the legacy registration domain, remove its final dot and lowercase it.
   If the saved domain is absent, use the local channel tag as the legacy default.
3. Compute HMAC-SHA256 over the UTF-8 message `xp2p:reverse:v1`, one zero byte,
   then the normalized domain. Take the first 16 digest bytes.
4. Set byte 6 to `(byte & 0x0f) | 0x50` and byte 8 to
   `(byte & 0x3f) | 0x80`. Format these bytes as the standard UUID groups.

The server's dedicated VLESS account has this shape:

```json
{
  "id": "derived-reverse-uuid",
  "email": "dedicated-reverse-account",
  "reverse": {"tag": "existing-server-portal-tag"}
}
```

Its inbound uses VLESS with `decryption: "none"`. Register a separate
account for the previous credential only while its rotation grace period
is active. A disabled channel or user must have no registration account.
Do not set reverse on the existing forward account: Xray rejects ordinary
forward requests on a reverse account.

The client uses simplified VLESS settings, rather than the legacy `vnext`
array, for registration:

```json
{
  "address": "hub.example.com",
  "port": 443,
  "id": "derived-reverse-uuid",
  "encryption": "none",
  "reverse": {"tag": "existing-client-bridge-tag"}
}
```

Keep the endpoint's TLS verification, SNI and certificate pin. Retain the
existing reverse data routes and access restrictions. Registration over a
shared Trojan listener uses RAW/TLS. For an XHTTP endpoint, registration
retains its XHTTP path, mode, Host, pool and TLS settings; provision the
dedicated reverse account on that matching XHTTP listener. Importing an
endpoint does not provision or upgrade a third-party hub.
Validate the complete configuration with its actual Xray binary before apply.

## Runtime changes

HandlerService AddInbound/RemoveInbound and AddOutbound/RemoveOutbound,
combined with RoutingService rules, apply native reverse resource changes.
The mixed-resource transaction verifies handler tags and routing results,
publishes matching Live artifacts and commits Desired. Failure triggers the
existing inverse-operation rollback and apply-error reporting. Xray itself
is not restarted by this API path. Replacing an inbound handler can interrupt
its active connections. Service startup and pending apply use the same compiler.

## Coordinated rollout and rollback

Legacy reverse and native VLESS reverse are incompatible wire protocols.
Schedule a coordinated upgrade of the participating peers. Ordinary Trojan
forward compatibility does not prove reverse compatibility during a mixed
version window. External hub managers must provision matching native reverse
accounts and a compatible listener before upgraded clients can register.
Do not silently replace a hub's forward protocol with XHTTP.

Before upgrading, retain the previous package and a protected backup of
Desired, Live, LKG, TLS material and apply markers. Upgrade the disposable
representative pair first. Verify forward and reverse traffic, unauthorized
access rejection, heartbeat, failover, restart persistence and socket counts.
For rollback restore the previous package and its matching state backup on
both peers, then verify traffic with the old core. Retain recovery artifacts
through release completion.

Managed client TLS settings explicitly enable useSystemCA to preserve the
pre-upgrade operating-system trust store. Xray 26.11.9 otherwise defaults
to its bundled CA set, which excludes locally installed private CAs.
Certificate/name verification and explicit certificate pins remain active.
This setting is included in both JSON rendering and the runtime TLS codec.

Xray no longer accepts allowInsecure=true. Before upgrading an endpoint that
uses it, obtain the certificate pin through a trusted operator channel and
configure its expected name, or install its trusted CA and use a certificate
whose expected name validates. Set allowInsecure=false and verify connectivity
with the old core before upgrading. Never synthesize trust from an
unauthenticated network fetch. Without previously trusted certificate material,
this case requires operator input; it cannot be migrated securely by default.
Keep external geodata assets alongside the configuration when validating parser
compatibility.

## Custom extension egress

The compiler adds compatibility `finalRules` only to XP2P-managed Freedom
outbounds. Review custom appended Freedom outbounds before upgrading: the new
core blocks VLESS reverse egress without explicit permission, including public
destinations. Add narrowly scoped `finalRules` for the intended destinations
and preserve existing access restrictions. Custom extension policies are not
automatically broadened. Test actual reverse traffic through each custom route;
parser success alone cannot establish that its destination is reachable.

## Connection count

Mux.Cool uses concurrency 128 on compatible client proxy outbounds. Vision
is excluded. XHTTP uses its separate XMUX pool settings. Neither mechanism
is a hard TCP connection cap. Native reverse registration and diagnostics
also consume connections, so the total cannot be promised to stay below
three. Measure established, SYN-SENT, retries and reconnects separately under
the same workload, including router RSS and CPU.

[Xray release and compatibility changes](https://github.com/XTLS/Xray-core/releases/tag/v26.11.9)
