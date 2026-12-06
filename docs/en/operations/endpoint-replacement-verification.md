# Endpoint replacement verification

The client Desired TOML owns endpoint credentials. The generated Live and LKG
files and `xp2p-client.state.json` must not provide credentials for a new
installation. The latter records the last full service/OS reconciliation and
can lag behind a successful API-only update until the next service start.

The focused Linux regression removes an endpoint, restores old generated
state/LKG copies, installs its replacement with a new credential, verifies
tunnel traffic, and restarts the service. It checks the Desired endpoint, Live
runtime metadata, Xray outbound, and final service snapshot. An unrelated
endpoint and its reverse configuration must remain unchanged.

## Startup race

On 0.3.1, running replacement could fail when removal required a service-layer
restart. Live files were published before the new Xray API listener was ready.
The following installation could then reach the runtime watcher before startup
completed. The watcher held the role lock while waiting for the API; bootstrap
needed the same lock before it could start Xray. The watcher recorded
`apply.error`; the new Desired credential was correct but the new outbound was
absent from Live. This did not demonstrate restoration of an old password.

The client watcher now waits for API readiness before taking the role lock.
The readiness wait allows up to 30 seconds, matching the service SOCKS startup
health budget. A shorter caller deadline or cancellation still wins. After
the wait, the normal locked transaction rereads the pending request and Live
configuration; the existing three-second API dial deadline remains unchanged.
Readiness failure alone neither writes failure markers nor restarts Xray: the
normal transaction determines the final apply result. Successful apply retains
the existing readback and transaction verification. Each readiness/apply
operation owns and closes its gRPC clients; there is no new background retry
loop or connection pool.

## Focused reproduction

The launcher starts only the Debian test group, writes timestamped pytest and
environment logs under `.logs/tests`, and halts that group in `finally`.

```powershell
scripts/tests/run_endpoint_replacement_state.ps1 -Package <candidate-deb>
```

The package argument is required to verify the intended candidate bytes rather
than an implicitly rebuilt or previously installed package. No production
inventory or router configuration is changed by this test.

### Troubleshooting

Use `-Scenario running` or `-Scenario staged` to rerun one failed parameter.
The default runs both cases. Failure dumps retain the complete `.state` tree,
apply markers, process information, and role logs in a separate failure journal.

Use `-KeepEnvironment` only when immediately continuing another focused check
on the same Debian group. It skips the final halt; run `make halt-deb12` after
the last check and before starting any other VM group.

## Verification recorded on 2026-12-07

- Published 0.3.1: staged replacement passed. Running replacement failed
  without a readiness barrier and passed with an explicit API-ready barrier.
- A candidate that only extended API dial time to 30 seconds still failed:
  the trace showed bootstrap starting Xray only after that wait expired.
- The lock-order correction passed the unchanged immediate running replacement
  scenario in 98.38 seconds, including traffic and restart persistence.
- Native `make test`, WSL `make test-wsl`, and `make http-lifecycle-check` passed
  after the correction. The WSL Make invocation supplied the explicit repository
  directory to avoid workstation shell quoting differences.
- No further full Linux host suite was run, as explicitly requested. The
  earlier release gate remains 154 passed / 1 failed, with six unchanged
  targeted reruns of that original failure passing; this is not an all-green
  full-suite claim. Production router/inventory acceptance is outside this
  repository-only verification.
