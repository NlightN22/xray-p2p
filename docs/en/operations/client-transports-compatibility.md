# Client transport compatibility audit

Baseline: XP2P v0.2.9 and bundled Xray 26.2.6. Candidate core: Xray 26.11.9.

## Persisted inputs

- `client.xray.mux_enabled`: additive optional boolean. Omission enables TCP
  Mux.Cool with concurrency 128. Explicit false disables it on compatible
  proxy outbounds. Vision and XHTTP use their own transport rules.
- Endpoint `xhttp`: additive optional object for the opt-in `vless-xhttp-tls`
  profile. Existing endpoint profiles, credentials and TLS fields retain
  their meaning. XMUX defaults to one connection, 900 requests and 1800 seconds.
- Legacy tunnel record fields remain compatibility-normalized in 0.3.0. Their
  removal deadline moves from 0.3.0 to 0.4.0, preserving old server users on
  upgrade. Normal writes retain the existing canonical-write behavior. Tests
  explicitly accept 0.3.0 and reject removed fields at 0.4.0.
- No existing fields are removed, renamed or newly required. Existing file
  locations and CLI command/flag names remain unchanged.
- Normal reads and service compilation do not rewrite Desired. The schema
  compatibility fixtures include v0.2.6 through v0.2.9 and owner-package
  decoding/normalization checks. No persisted schema-version chain is added.

## Required security migration

The persisted syntax remains readable, but unpinned `allowInsecure = true` is a breaking
runtime compatibility case: Xray 26.11.9 removed that behavior. Before upgrade,
replace it with verified certificate trust and set it to false. Use an
operator-verified certificate pin and expected name, or install the trusted CA
and use a certificate whose expected name validates. The compiler never derives
trust from an unauthenticated network fetch. An existing configured certificate pin already forces verified TLS during
normalization. There is no safe automatic trust migration for an endpoint with no previously trusted certificate material.
The supplied configurations passed the new parser without this exclusion.
See the upgrade guide before upgrading other legacy insecure endpoints.

## Runtime compilation

The external Xray JSON format changes in the compiler, following the
normalization pipeline boundary. All configured compatible proxy endpoints
receive Mux independently of endpoint selection. Diagnostics use separate
unmultiplexed handlers so health recovery does not depend on a data Mux pool.
Native reverse registration is compiled from the existing channel and user
models, including disabled state and credential rotation overlap. Derived
registration accounts never replace ordinary forward credentials.

Managed TLS clients explicitly preserve operating-system CA trust through
useSystemCA, including private CAs installed before upgrade. The runtime
codec preserves the same setting without disabling certificate verification.

Native reverse and legacy reverse require a coordinated peer upgrade.
Managed direct egress retains its previous IPv4/IPv6 destination behavior
through explicit final rules. Custom extension outbounds remain user-owned.
The gRPC routing codec handles the new domain/IP geodata wrappers. Reverse
listener and route changes use the verified mixed HandlerService/RoutingService
transaction and its rollback path. HA replication compiles ACLs against the
received identity snapshot before publishing it. Its identity cache is
committed only after runtime verification; failed Desired persistence
restores the complete previous identity state. This avoids stale group ACLs
when a previously staged HA update becomes API-capable. HA synchronization
requires successful remote commits for its voting quorum; a prepared peer
whose runtime apply fails no longer counts as a committed acknowledgement.
The coordinator retains its old local generation when committed quorum fails.
HA synchronization has a dedicated bounded 20-second request/header budget
for runtime verification and persistence, below the control server write
timeout. Dial/TLS timeouts and cancellation remain bounded independently.

## Verification evidence

The three supplied client Desired examples compile with native reverse
registration and pass Xray 26.11.9 parser validation. The example with external
geodata uses the supplied original asset files; no rules are removed for the
test. Original Desired bytes remain unchanged. Tests with disposable peers
exercise actual TLS fallback registration and reverse SOCKS echo to a private
interface through the running core API.

[Repeatable connection-count measurements](client-transport-benchmark.md)
cover the bundled core with Mux enabled and disabled and XHTTP.

The 155-case complete Linux host session recorded 154 passes and one
intermittent core startup stall in the restart-owner test (36m22s). Six
independent repetitions of the unchanged test passed; the original startup
stall was not reproduced and its cause remains unconfirmed. No clean full
session is claimed. Further verification was explicitly narrowed to focused
checks. On the prepared 0.3.0 package, ten upgrade, credential and forward/reverse
traffic checks passed. A subsequent HA request-budget correction passed its
slow-commit/cancellation regression and the HA primary-loss/failover test.
The nightly five-client resource plateau passed in the complete host session.
Native Windows and Linux/WSL Go tests, schema checks and lifecycle analysis
passed after the final implementation change. Parser success alone is
not proof of connectivity or resource acceptance on routers. See the
[upgrade guide](xray-26.11.9-upgrade-preparation.md) for rollback and rollout.

## Separate follow-up

Review XP2P Watcher endpoint replacement behavior introduced around v0.2.9.
Cover replacement of an existing endpoint, preservation of stable tags and
reverse bindings, Desired/Live convergence, failure atomicity and restart
persistence. Keep the DCPKT2 to EX3 connectivity incident separate.

## Pinned upstream contract

The release supports the bundled 26.11.9 binaries. Compatibility observations
against 26.2.6 are migration evidence, not a promise for arbitrary intervening
or future cores. Mux fields are emitted on each outbound's top-level `mux`
object: enabled=true, concurrency=128, xudpConcurrency=-1 and
xudpProxyUDP443=skip. This policy applies to compatible TCP proxy traffic;
Vision is excluded and XHTTP uses its own XMUX transport pool.

The JSON Mux builder and its UDP policy values are defined in the pinned
[Xray configuration source](https://github.com/XTLS/Xray-core/blob/v26.11.9/infra/conf/xray.go).
System CA selection is defined by the pinned
[TLS JSON builder](https://github.com/XTLS/Xray-core/blob/v26.11.9/infra/conf/transport_security.go)
and [TLS wire contract](https://github.com/XTLS/Xray-core/blob/v26.11.9/transport/internet/tls/config.proto).
Native account registration uses the pinned
[VLESS reverse account contract](https://github.com/XTLS/Xray-core/blob/v26.11.9/proxy/vless/account.proto).
The explicit managed egress migration follows the new default rules in
[Freedom](https://github.com/XTLS/Xray-core/blob/v26.11.9/proxy/freedom/freedom.go).

Renderer/parser tests and actual running-core API readback verify these
contracts. Existing hub sw-out Mux settings neither enable nor prove support
for the router's client proxy outbounds.
