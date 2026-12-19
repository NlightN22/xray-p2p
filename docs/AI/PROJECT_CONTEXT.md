# XP2P 0.3.2 release handoff

Updated 2026-12-19. Chat Russian; repository artifacts English/LF. User authorized
implementation, push, release and feed publication. Production inventory/router
adaptation is handled downstream and was explicitly excluded from this work.

## Published result

Stable release: https://github.com/NlightN22/xray-p2p/releases/tag/v0.3.2
Annotated release tag SHA: 557a73a7ce1bf86d06b85f8250ea929c6ff3ea51.
Main contains the release. Tags 0.3.0 and 0.3.1 were preserved, never retagged.
0.3.0 was a build candidate, not a stable release; 0.3.1 remains available.

CI, generic builds, all DEBs, both MSIs, MkDocs and focused resource gate passed
on the exact release SHA. Resource workflow 47695897785: 10 passed / 422.13s.
Aggregate workflow 47697841881 succeeded in SHA mode without artifact fallback.
Audit verified 17 payloads plus SHA256SUMS, all five local IPKs, latest payload
digests/manifest and latest tag target. Local report .logs/tests/v032-release-audit.json.

Pages workflow 47698416079 succeeded in both mode. All five live architecture
feeds serve0.3.2-1 with SHA256 matching audited IPKs; x86_64 also verified under
24.10.3. Configuration reference and endpoint report return200 with new content.
Reports: .logs/tests/v032-pages-live-audit.json and v032-feed-package-audit.json.

All test VM groups are halted. The ephemeral runner unregistered itself and
removed credentials; GitHub runner count is zero. Diagnostic artifact retained
at .logs/tests/v032-resource-workflow-artifact. No new test campaign is needed.

## Implemented behavior

- Optional Desired client.xray.mux_enabled defaults true; false disables Mux.
  Every compatible client/group proxy endpoint gets concurrency128, XUDP -1,
  UDP443 skip. Vision is excluded; diagnostic handlers remain separate.
- Opt-in vless-xhttp-tls with XMUX1; endpoint-group failover changes routing
  while retaining physical XHTTP pools. Existing endpoint transport/security
  and unrelated hub sw-out settings are preserved.
- All eleven checked-in Xray runtime bundles are pinned to26.11.9. Native VLESS
  reverse migration preserves tags, ACLs, selection, disabled state and rotation.
  Reverse credentials derive deterministically from shared secret and domain.
  System CA trust is preserved. Removed unauthenticated allowInsecure behavior
  requires explicit trust policy; see upgrade/compatibility docs.
- Client watcher waits for API readiness outside the role lock. This fixes the
  immediate remove/install bootstrap lock inversion. Readiness is bounded30s
  and caller cancellation; normal locked API transaction rereads request/Live,
  retains3s dial/readback/rollback and explicit failures without restart fallback.
  All operation-owned gRPC clients close; no new background retry/pool.

## Endpoint task and verification

The original local task was moved to .idea/tasks/completed/
xp2p-029-endpoint-replacement-state-bug-task-ru.md, with an English sibling
xp2p-029-endpoint-replacement-verification.md qualifying repository-only scope.
Old-password resurrection was not reproduced on0.3.1. The actual running failure
was Desired containing NEW credential while Live lacked the re-added outbound.
Simply increasing timeout failed: watcher held role lock while bootstrap needed
it to start Xray. Waiting outside that lock fixed the cause.

The normal prepared0.3.2 DEB passed staged and immediate running replacement:
2 passed /113.11s. Tests inject old generated state/LKG, verify new credentials
in Desired/Live/runtime, actual traffic, unrelated endpoint/reverse preservation,
and persistence after restart. No API barrier was inserted after removal.
Full native/WSL Go, schemas, compatibility fixtures and HTTP lifecycle audit pass.
All3 supplied configs/7 endpoints passed Mux128/auth/SNI/CA/parser checks using
exact external geodata, with Desired bytes unchanged. Repeated with downloaded
public0.3.2 DEB; .logs/tests/v032-published-parser.log.

The original complete Linux host result remains154passed/1failed in2182.32s.
Only failure: test_client_restart_and_server_shutdown_release_previous_owners;
second server Xray read config but did not open SOCKS in30s. Cause remains
unproven; six unchanged focused reruns passed. Never label that complete gate
green. User explicitly prohibited another complete Linux host run. No full
gate was repeated; focused tests and the exact-SHA10-case resource gate passed.

Linux local128-stream benchmark:128 baseline TCP sockets to1 Mux, RSS46.8 to
35.9MiB, about4-6% throughput cost. Not a hard connection cap or router-capacity
guarantee. No production node rollout/healthcheck was performed or claimed.

## Release packaging invariants

Five IPKs: x86_64, i386_pentium4, aarch64_generic,
arm_cortex-a15_neon-vfpv4, mipsel_24kc. Metadata, ELF architecture and executable
load images match source builds/bundled cores. Existing MIPS64LE SDK labels
ELF64LE as mips_24kc: package deliberately excluded, never renamed. Local open
task .idea/tasks/openwrt-mips64le-sdk-architecture.md tracks the SDK issue.
Generic ARM archive is CLI-only under existing layout; use ARMHF DEB/IPK for core.

Artifact worktree E:/Programming/Go/xray-p2p-artifacts-v030 is retained. Artifacts
commit cd163aeb archives old0.3.1 packages; stable contains ONLY five0.3.2 IPKs.
IMPORTANT: aggregate currently copies every stable/*.ipk, without version filter.
Archive previous stable packages before aggregation; preserve all recovery data.
First aggregate47697315996 was cancelled before creating a release after this
staging error was noticed. Replacement47697841881 published the correct set.

## Reusable commands and remaining work

### 3x-ui XHTTP follow-up completed on 2026-12-19

User requested a real Debian/3x-ui XHTTP compatibility and resource comparison.
Branch codex/3xui-xhttp-verification, implementation/report commit29de6f6a.
No production Go code or published0.3.2 package changed; only tests/docs added.
Current Desired exposes xhttp.max_connections (default1), not maxConcurrency.
Never edit generated Live JSON to add that missing declarative capability.

Pinned3x-ui2.8.11/serverXray26.2.6 accepted publishedXP2P0.3.2/clientXray26.11.9
VLESS XHTTP TLS stream-one, HTTP/2, XMUX1 and empty flow. Real subscriptions
were imported, Live parsed, all data echoed, Desired bytes unchanged.
Final target module:3passed/188.44s;32streams8s and128streams30s per profile.
At128streams: plainTrojan128TCP/63.4MiB XrayRSS; Mux1281TCP/50.2MiB;
XHTTP1TCP/137.9MiB. XP2P service added about24-25MiB. All workload retries0;
kernel retransmissions occurred on VM network and are recorded separately.
Do not infer clean WAN benchmarks, a hard TCP cap or router capacity. The
30-second XHTTP memory observation is not proof of a leak or long-term plateau.

Report docs/en/operations/3xui-xhttp-verification.md and versioned JSON under
docs/en/operations/measurements/3xui-xhttp-20261219.json. Full raw evidence and
exact executed harness snapshot: .logs/tests/3xui-xhttp-20261219-131513/.
Launcher scripts/tests/run_3xui_xhttp.ps1 starts ONLY Debian and halts in finally.
Final wrapper exited tests0/shutdown0; all VMs confirmed off. No full Linux suite
or additional platform tests were run. No new release is needed for this report.

Fixture isolation matters:3x-ui blocks geoip:private by default. The comparison
uses a panel API-managed exception ONLY for TCP10.62.10.12:18081 before that
block and explicitly applies/verifies the panel template. Echo runs on a third
guest, not the hub IP, avoiding XP2P endpoint-bypass routing. Initial fixture
failures and eight-second exploratory results remain in earlier log directories.
The old intermittent restart-owner full-suite failure is tracked as low-priority
GitHub issue https://github.com/NlightN22/xray-p2p/issues/1; it is not fixed/proven.

Focused launcher scripts/tests/run_endpoint_replacement_state.ps1 requires
-Package; defaults to both scenarios and always halts Debian. Advanced
-KeepEnvironment allows sequential checks in the SAME group; halt afterward.
Never run VM groups simultaneously. GOMAXPROCS=2, GOFLAGS=-p=2 -buildvcs=false.
WSL tests on this workstation need explicit WSL_CD=cd /mnt/e/Programming/Go/xray-p2p
Make override; release scripts use that env with MAKEFLAGS=-e.

Implementation, publication and verification are complete. This final handoff
is committed separately on main. No required work remains for this release or
the repository endpoint task. Future separate work: correct MIPS64LE SDK mapping.
Do not start another full Linux suite or production rollout as an inferred follow-up.

## Preserved recovery data

Keep private snapshots/geodata and all rollback/canary packages under .tmp.
Never delete protected old Xray rollback data. An accidental WSL diagnostic copy
was repaired: newly created files verified by birth time+SHA256 and moved to
/tmp/xp2p-accidental-copy-recovery-20261207 (repair.json); directory modes restored,
existing WSL server TOML retained. No package hooks/services ran. Packaging now
uses a script file in a dedicated temporary directory. Local chronological
journal: .logs/release-session-state.md. Never expose secrets or private configs.
