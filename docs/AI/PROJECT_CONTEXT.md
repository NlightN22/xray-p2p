# XP2P release and endpoint replacement checkpoint

Updated 2026-12-07. Continue existing work. Chat Russian; artifacts English/LF.
User authorized push/release/package publication. No additional complete Linux
host runs: explicit user instruction. Use focused regressions only. Keep VM
groups sequential, GOMAXPROCS=2, GOFLAGS=-p=2 -buildvcs=false. Retain logs under
.logs/tests; inspect only bounded failure excerpts.

## Published 0.3.1

https://github.com/NlightN22/xray-p2p/releases/tag/v0.3.1
SHA 63fb8c823b8e5fd571736359d1436a4836c7b160. All 17 assets/SHA256SUMS verified;
latest matches. CI/build/DEB/MSI passed. Resource workflow 47681808918 passed
on exact SHA: 10 cases, 444.97 seconds. Its ephemeral runner is unregistered.

Pages fix e2a78f37 bounded feed retention/size, excluded invalid MIPS package,
waited for metadata. Workflow 47689886496 passed: 866495691 bytes. Live feeds
serve 0.3.1-1; docs include Mux/XHTTP compatibility.

Features: optional client.xray.mux_enabled (nil=true), default concurrency128 on
all compatible proxy/group endpoints, Vision excluded. Opt-in VLESS XHTTP TLS
with XMUX1, Xray26.11.9, native VLESS reverse migration, TLS CA compatibility,
preserved routing/failover/security and transactional API apply.
Linux benchmark: 128 TCP baseline to1 Mux; RSS46.8 to35.9MiB; throughput cost
about4-6%. This is not router capacity evidence or a hard TCP cap. No production
router rollout: user clarified repository-only scope; others adapt inventory.

Five valid IPKs via artifacts commit7fd0b276: x86_64, i386_pentium4,
aarch64_generic, arm_cortex-a15_neon-vfpv4, mipsel_24kc. Existing MIPS64LE SDK
misdeclares mips_24kc for ELF64LE; excluded. Do not rename/publish it. Local task
.idea/tasks/openwrt-mips64le-sdk-architecture.md. Artifact worktree retained at
E:/Programming/Go/xray-p2p-artifacts-v030 with cached build workflow context.

## Original test qualification

Complete Linux gate:154passed/1failed in2182.32s. Only failure:
test_client_restart_and_server_shutdown_release_previous_owners; second server
Xray read JSON but did not open SOCKS in30s. Root cause not proven. Six unchanged
focused repetitions passed. Never claim a fully green complete gate. User
explicitly prohibited repeating it. Prepared0.3.1 schemas/native/WSL Go,
supplied3configs/7endpoints parser/authSNI/Desired preservation and exact-release
resource gate passed. Migration examples are private under .tmp; never expose.

## Current endpoint replacement fix

Branch codex/endpoint-replacement-state-audit, commit3ae02bc0. Report:
docs/en/operations/endpoint-replacement-verification.md. Original local task
.idea/tasks/xp2p-029-endpoint-replacement-state-bug-task-ru.md remains active;
inventory/Ansible acceptance is outside scope.

On published0.3.1 staged replacement passed. Immediate running remove/install
failed with context deadline exceeded: Desired had NEW credential, Live lacked
re-added tag. Old credential resurrection was not reproduced. Explicit API-ready
barrier made it pass79.71s, isolating race; barrier removed from final regression.
Increasing API dial to30s still failed: watcher held role lock waiting for API
while bootstrap needed the same lock to start Xray. Timeout-only attempt removed.

Final fix: tryRuntimeApplyPending invokes xraylive.WaitForPendingAPI BEFORE role
lock. Readiness bounded30s/caller deadline. Normal transaction rereads request
and Live under lock, retains3s API dial/readback/rollback. Readiness errors alone
do not write apply.error or restart. All clients closed per operation; no new
background retries/pools. Server unchanged.
Unit tests cover startup beyond3s, caller deadline, completed request. Final
native make test, WSL make test-wsl and HTTP lifecycle audit passed. WSL needs
Make override WSL_CD=cd /mnt/e/Programming/Go/xray-p2p to avoid shell quoting;
release scripts can use that env with MAKEFLAGS=-e.

Immediate running regression passed98.38s, no API barrier. It injects old state/
LKG, re-adds NEW credential, tests traffic/Desired/Live/runtime/restart persistence
and unrelated endpoint/reverse preservation. Diagnostic candidate repacks the
published0.3.1 DEB with current Go binary, NOT a published artifact. Launcher
scripts/tests/run_endpoint_replacement_state.ps1 clears cross-build env and
logs/halts Debian in finally. Default runs only staged/running cases.

## Active work and next steps

A separate patch release0.3.2 is planned so this fix reaches packages.
Preflight exec48989: python scripts/new_release.py check; log
.logs/tests/v032-preflight.log. Schema drift/fixtures/compat passed; WSL Go runs.
Test wrapper14028 halts Debian after PASS; log
.logs/tests/endpoint-candidate-v3-session.log. Find actual environment log rather
than guessing its timestamp. Do not start another VM group before halt finishes.
No0.3.2 version change, tag, push or workflow exists yet.

Next collect exits; prepare0.3.2 through release script. Review version-only CLI
human digests strictly, never weaken tests. Verify prepared candidate through
focused staged/running and parser checks. Then exact-SHA CI/build/DEB/MSI, valid
IPKs on artifacts, focused resource gate, aggregate, Pages and asset/feed audit.
No full Linux host gate. Dedicated IPK builder has cached SDKs; avoid VCS scans
over VBox shared folders. Update context after release and close local task only
with explicit repository-only qualification.

## Recovery data

Keep private snapshots/geodata and all protected rollback/canary data under.tmp.
Never delete old Xray rollback package. Accidental WSL diagnostic copy targeted
root due shell quoting; no hooks/services ran. Newly created files verified by
birth time+SHA256, moved to /tmp/xp2p-accidental-copy-recovery-20261207 (repair.json).
Affected777 directories restored755; existing WSL server TOML retained. Packaging
now uses a script file and dedicated mktemp directory. Detailed local journal:
.logs/release-session-state.md. Never expose secrets.
