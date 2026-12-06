# XP2P 0.3.0 implementation checkpoint

Updated 2026-12-07. Continue existing implementation; do not restart planning.
Chat Russian; repository artifacts English. User authorized push/release after
verification and explicitly prohibited any further complete Linux host runs.

## Latest verified state

Exact candidate 0561530FEAB4B37BC76D6508D13A5F3CABA480CB657022C6824037562DB60B35
completed the full Linux gate:154passed/1failed in2182.32s. The only failure
was test_client_restart_and_server_shutdown_release_previous_owners: second
server core read config but did not open SOCKS. No panic/start message appeared.
Independent targeted reruns pass; original root cause remains unproven.
Do not misreport this as a single all-green full gate. User explicitly accepts
focused follow-up instead of waiting another36minutes. No more full gates.

Current diagnostic4-repeat loop exec62486, logs restart-owner-repeat-20261207-*
under .logs/tests. Three passed74.14s/74.23s/107.94s; fourth in progress.
Earlier standalone runs passed82.95s and112.57s. Monitor exec42487 (bounded480s)
collects SIGQUIT stack only for alive Xray>=12s without SOCKS; no capture yet.
Only Debian group running. Finish diagnostics then focused prepared-artifact
upgrade/rollback/parser/reverse checks; do not launch a full host suite.

New production fixes since original checkpoint:
- service/file_watcher.go expired AfterFunc rescheduling had negative WaitGroup
  counter; separate timer ownership/admission and identity-checked removal.
  Deterministic20repeat and WSL race tests pass.
- HA coordinator now requires successful remote commits for quorum; failed
  runtime commit returns bounded peer error and leaves old local generation.
  Unit rejection/recovery coverage and focused HA failover pass.
- Legacy tunnel record removal postponed0.3.0->0.4.0. Actual version0.3.0
  schema fixture rejection reproduced, then fixed; both version boundaries tested.

Test infrastructure now honors XP2P_TEST_DEB_PACKAGE in ALL upgrade paths and
verifies installed hashes of BOTH XP2P and Xray. Previously upgrade helper
silently selected stale same-version package; older sessions diagnostic only.
Two regression tests added; full release gate includes them (155total).
Lab/default artifact hashes now match. Keep private originals/rollback backups.
Latest full Go Windows+WSL pass after production changes; finalpreflightpass:
.logs/tests/release-preflight-exact-candidate-final.log. Strict MkDocs pass.

Queued AFTER transports: user supplied task
.idea/tasks/xp2p-029-endpoint-replacement-state-bug-task-ru.md.
Do not mark completed without remove/reinstall/restart proof with stale state.
No infrastructure inventory/Ansible changes or production node access authorized.

## Objective and scope

Finish default client TCP Mux, XHTTP support, Xray core upgrade, automatic
configuration migration, full Linux verification and a published release.
Production inventory and the DCPKT2 to EX3 incident are separate. The user
provided representative private configurations for local simulation, not
production access. The user authorized push and release after verification.
Windows/OpenWrt platform host tests are deferred. Linux full gate results and
focused follow-up must be reported separately; no further full runs allowed.
Never run multiple VM platform groups together. Limit Go to GOMAXPROCS=2
and GOFLAGS=-p=2. Shut test VMs down when finished.

## Repository state

Branch: codex/client-tcp-mux. Implementation base: ea54bb72.
No implementation commit, version bump, push, tag or release has been made.
This context-only checkpoint records the handoff; implementation changes
remain in the working tree. Preserve them. Last published XP2P is 0.2.9;
planned release is 0.3.0 because native reverse requires coordinated upgrades.
origin/main is strictly behind this branch; the last fetch found no divergence.
GitHub authentication has repo/workflow access and repository admin permission.
Do not expose credentials or tokens in tool output or commits.

## Implemented

- client.xray.mux_enabled is optional and defaults to true. Compatible proxy
  outbounds and group outbounds use concurrency 128, XUDP disabled and UDP443
  skip. Vision is excluded. Diagnostics have separate unmultiplexed handlers
  to observe hub recovery independently of stale data pools.
- Opt-in client vless-xhttp-tls profile, URI import, Desired persistence,
  schema and runtime codec. XMUX defaults to one connection. XHTTP failover
  changes routing while retaining physical handlers and pools.
- Xray 26.11.9 pin and eleven platform bundles; official archive digests
  verified. Existing Wintun files retained.
- Automatic native VLESS reverse compilation for existing channel models.
  Dedicated UUIDs are derived in identity/reverse.go from the tunnel secret
  and normalized shared legacy registration domain. Missing domains fall
  back to the channel tag. Local bridge/portal tags remain independent.
- Trojan registration shares the public TLS port through a loopback VLESS
  fallback at API port plus one. VLESS listeners add separate reverse accounts.
  XHTTP registration preserves XHTTP path/mode/Host/pool/TLS. Disabled and
  unowned channels remain closed. Rotation grace credentials are retained.
- Legacy reverse objects and registration-only rules are removed; reverse
  data routes and ACLs remain. Group-bound reverse follows selection.
- Managed Freedom explicitly preserves previous IPv4/IPv6 egress. The new
  core otherwise blocks private proxy destinations and all VLESS reverse
  egress. Managed TLS explicitly uses system CAs; the new bundled CA default
  otherwise rejects private CAs installed in the operating system.
- gRPC codecs cover reverse accounts, Trojan fallback, system CA field 23,
  Freedom final rules, new geodata wrappers and Mux/XHTTP readback.
- Mixed runtime transactions support listeners, outbounds and routing with
  inverse-operation rollback and matching Desired/Live publication.
- HA ACL ordering fixed: compile the received identity snapshot without
  publishing it, verify runtime, then commit identity and Desired. Failed
  Desired persistence restores the complete prior identity state. See
  server/ha_runtime_identity.go and its regression test.

## Verification and important fixes

Full native Go, WSL Go, schema/compatibility and lint gates passed after the
HA fix. Logs are under .logs/tests, including:

- native-release-preflight-ha-atomic.log: release preflight and full WSL Go.
- make-test-ha-atomic-final.log: full native Go.
- native-release-lint-ha-final.log: vet, lifecycle analysis and schemas.
- native-release-api-smoke-final.log: running-core API, native reverse TLS
  fallback and SOCKS echo to a private interface; system CA wire readback.
- native-ha-heartbeat-candidate.log: three host tests passed in 174.01 sec,
  covering replicated HA group ACL and both heartbeat acceptance scenarios.
- native-ca-rollback-dual-focused.log: five host tests passed in 134.97 sec,
  covering package upgrade, dual deploy and 3x-ui egress.
- native-xhttp-reverse-traffic.log: actual reverse traffic over XHTTP/TLS.
- native-ha-candidate-atomicity.log: candidate ACL and full-state rollback.

Earlier full host attempts exposed real migration issues and were stopped
for fixes. Do not call them successful full gates. Fixes include:

- v0.2.6 incorrectly marks the Xray binary as a conffile. Upgrade tests now
  use force-confnew for exact package rollback and verify the installed core
  hash against the package. Production file permissions were not relaxed.
- Dual deploy now waits for the SOCKS listener after an explicit restart;
  the strict three-probe zero-loss assertion is unchanged.
- 3x-ui TLS failed with and without Mux until system CA trust was preserved.
- HA access rules were compiled against stale identity before the atomic fix.
- Heartbeat fault injection now uses administrative guest rights.
- Routing assertions accept canonical domain and legacy domains spellings,
  retaining exact domain, outbound and ACL-user checks.

The latest full Linux attempt was deliberately INTERRUPTED for this pause:
pytest-linux-ha-migration-all-20261206-155736.log. At interruption it had
39 passed and no reported failures, but no final result. It must be rerun
as one complete session. The candidate package is
build/xray-26.11.9-lab/xp2p_0.2.9_amd64.deb, with an identical copy under
build/deb/artifacts. SHA256:
3EEA1987BF0669180F62A65F90BEFE8EF1E58F835D71F6B50F1557B77B597DCD.
The package includes all current production changes, including the HA fix.

## Supplied configurations and benchmark

Private source directories must stay untracked:
.tmp/xp2p-live-migration-2026-12-06,
.tmp/xp2p-paired-live-snapshots-2026-12-06,
.tmp/xray-geodata-2026-12-06.

Three supplied client Desired examples compiled and passed the new parser
with the exact geodata and no omitted routing rules. Their source bytes
remained unchanged. Evidence: native-supplied-desired-parser.log and
native-paired-desired-parser.log. Repeat against the final prepared artifact.
Protected old-core rollback package is retained locally; details and reusable
private diagnostic entry points are in .logs/release-session-state.md.

Durable benchmark: scripts/bench/client_transport_connections.py.
Report: docs/en/operations/client-transport-benchmark.md.
At 128 streams, baseline used 128 hub TCP connections and 46.8 MiB peak RSS;
Mux used one and 35.9 MiB. Throughput was approximately 4-6% lower in repeated
local runs. XHTTP also used one but cost more CPU/RSS. All streams completed;
sampled SYN-SENT/reconnects and hub retransmissions were zero. Host-wide
retransmissions include the separate echo leg and must not be called hub
retries. These are Linux loopback measurements, not router capacity evidence.

## Independent test-session launcher

scripts/tests/run_linux_release_session.ps1 starts Debian, runs the complete
release gate, writes status/logs, then halts Debian in finally. It bounds Go
parallelism and detects the existing local pytest environment. It can be
started as an independent hidden process after resumption so a chat limit
does not terminate the test session. Read the latest session state before starting another run; never duplicate it.

The underlying run_linux_release_gate.ps1 streams logs to disk rather than
retaining the entire output in memory, writes a failure-only journal and
supports XP2P_TEST_PYTHON. It enables all six release opt-ins plus the nightly
resource plateau profile. Its final summary must be reviewed, including skips.
The launcher and streaming edits are syntax-checked only, not yet executed.
Set XP2P_TEST_DEB_PACKAGE to the candidate above when testing that artifact.
Status: .logs/tests/linux-release-session-latest.json.

## First actions on resumption

1. Confirm this checkpoint and dirty worktree; read relevant release/test
   instructions. Do not reimplement completed changes or reread full logs.
2. Verify paused Debian shutdown and absence of pytest. Start the independent
   session launcher with the candidate override; monitor its status and
   failure-only journal. Require a complete passing Linux release gate.
3. If a failure occurs, inspect only its bounded diagnostic excerpt, fix its
   cause without relaxing assertions, then rerun the full gate after focused
   diagnostics. Keep platform groups sequential.
4. Finalize compatibility audit/release notes, run final checks, commit the
   implementation, and prepare 0.3.0 using scripts/new_release.py. Retest the
   prepared artifact and the supplied-config local upgrade/rollback simulation.
5. Complete exact-candidate resource evidence, publish the authorized branch
   and annotated tag, require CI, run build/build-deb/build-msi for that SHA,
   publish verified OpenWrt IPKs from build/ipk in an artifacts worktree, then
   aggregate-release and Pages. Read the release instructions for exact inputs.
6. Record the Watcher endpoint-replacement follow-up separately. Do not claim
   production router rollout or OpenWrt platform tests were performed.

## Release execution details

A temporary ephemeral GitHub runner is registered but STOPPED. It is under
.tmp/release-actions-runner; name xp2p-release-session, labels xp2p-vagrant
and xp2p-release-session. It uses a separate checkout under the ignored local
release-actions-work directory. The official runner archive was verified.
Never clean or checkout over the original workspace/private inputs.

For its eventual resource workflow, first halt the local Debian group. Use
the original infra/vagrant/debian12/deb-test/.vagrant as the absolute
VAGRANT_DOTFILE_PATH so the separate checkout reuses the same three VMs.
Set its PATH to the original local pytest environment, Go parallel limits,
and WSLENV; remove the package override so it builds its exact checkout.
Start hidden only. Check the guest shared folder points at the verified SHA.
The resource workflow is not yet on remote main, so it becomes dispatchable
only after the authorized release integration. Ephemeral registration should
remove itself after its job; remove it explicitly if abandoned.

Use login:false for shell calls. The old venv interpreter is broken; the
working interpreter is .tmp/mux-host-tests/Scripts/python.exe. Store verbose
output in .logs/tests; inspect only summaries and failing excerpts. Write
Linux helper scripts to files to avoid PowerShell/WSL quoting expansion.

Primary implementation docs: docs/en/operations/xray-26.11.9-upgrade-preparation.md,
client-transports-compatibility.md and client-transport-benchmark.md.
Draft release notes remain in build/release-notes-client-transports-draft.md.
