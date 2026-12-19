# XP2P and 3x-ui XHTTP verification

This comparison exercises the published XP2P 0.3.2 client against a real,
isolated 3x-ui instance on Debian 12. It imports panel-generated subscriptions,
starts the normal XP2P service, verifies Live configuration with the bundled
Xray parser, and transfers concurrent echo traffic through the configured hub.

## Configuration contract

XP2P 0.3.2 exposes `client.endpoints.xhttp.max_connections` in Desired TOML.
Its default is one. `maxConcurrency` is not exposed by the XP2P model/schema.
Do not add it to generated Live JSON: regeneration will overwrite that edit.
Supporting concurrency-based XMUX policy requires a declarative model/renderer
change; Xray's `maxConnections` and `maxConcurrency` are mutually exclusive.

The XHTTP case imports `vless-xhttp-tls`, `stream-one`, a matching path, empty
VLESS flow, verified TLS and HTTP/2 ALPN. Its Live outbound has XMUX
`maxConnections: 1`, `hMaxRequestTimes: 900`, `hMaxReusableSecs: 1800`, and no
ordinary Mux.Cool layer, even with the global client Mux default enabled.

## Reproduction

Prerequisites: the repository Debian Vagrant topology, its provisioned fixture
CA, the host pytest/testinfra environment and the published amd64 DEB under
`.tmp/published-v032/xp2p_0.3.2_amd64.deb`. The same release's `SHA256SUMS` and
the recorded package hash identify the exact input artifact.

```powershell
scripts/tests/run_3xui_xhttp.ps1
```

The launcher starts only the Debian group and halts it in `finally`. It runs
only `tests/host/linux/test_external_subscription_3xui_xhttp.py`, with verbose
output retained under `.logs/tests/3xui-xhttp-<timestamp>/`. It does not run the
complete Linux suite or deploy production inventory.

Three profiles run sequentially: Trojan/TLS without Mux, Trojan/TLS with Mux128,
and VLESS/XHTTP/TLS with XMUX1. Each uses 32 streams for eight seconds and
128 streams for 30 seconds, with a fresh client service start per case.
Every stream must complete warm-up and echo transfers without application
retries. The multiplexed cases must use fewer hub TCP sockets than stream count.

## Fixture ownership and evidence

- Client: XP2P 0.3.2, Xray 26.11.9, Debian guest deb-test-a.
- Hub: pinned 3x-ui 2.8.11 container, bundled server Xray 26.2.6, deb-test-c.
- Destination: independent echo listener at 10.62.10.12:18081 on deb-test-b.
- Panel settings and inbounds are created through authenticated panel APIs.
  Its default private-IP block is retained, with a narrow earlier rule allowing
  only TCP to that echo address/port. The template is explicitly applied through
  the panel API and verified in the running server config before measurement.
- The client is configured through subscription/Desired inputs, without editing
  generated Xray JSON. Desired bytes must remain unchanged during each run.
- Teardown stops the owned echo process, client role and panel container.

The retained directory includes `report.md`, `results.json`, individual sampled
result JSON, client/panel versions, panel inbound/template output, and per-case
Desired/Live/runtime/service-log/state-tree snapshots. `harness/` and
`harness-sha256.json` preserve the test scripts. `session.json` identifies the
package SHA256 and source commit. All saved credentials are synthetic fixtures.
Failure logs are preserved before cleanup; no production data is needed.

## Measurement interpretation

TCP ESTABLISHED and SYN-SENT are sampled separately every 500 ms for the exact
hub IP/port. Newly observed ESTABLISHED socket inodes after warm-up indicate
connection churn, including possible diagnostic probes; they do not prove a
data-stream reconnect. Brief sub-sample churn can be missed. Retransmissions
are sampled per live hub socket and reported separately from application retries.

RSS is sampled per client Xray and XP2P process, not total router memory. CPU
percentages use one core as 100%; the guests have four logical CPUs. Throughput
and RTT include the Python echo workload and shared-workstation VM scheduling.
These results establish local compatibility and observed socket reduction, not
WAN performance, router capacity, or a hard one-TCP cap.

## Recorded result: 2026-12-19

The final focused run passed all three profiles in 188.44 seconds. The tested
published DEB SHA256 was
`aef6fe6ea9c3c9b71a8e3777b304ab59db14c50c4d6ff3b49f4fea9860cf51bd`.
The client and server versions are those listed above; no production Go code
or release package was changed for this verification.

| Profile | Streams | Hub TCP established min/max | Xray sampled peak RSS MiB | CPU % of one core | Echo MiB/s | RTT p95 ms |
| --- | ---: | --- | ---: | ---: | ---: | ---: |
| Trojan without Mux | 32 | 32/32 | 44.8 | 97.7 | 27.18 | 37.75 |
| Trojan without Mux | 128 | 128/128 | 63.4 | 98.2 | 22.56 | 293.63 |
| Trojan Mux128 | 32 | 1/1 | 45.0 | 96.8 | 27.00 | 37.59 |
| Trojan Mux128 | 128 | 1/1 | 50.2 | 76.0 | 26.06 | 159.62 |
| VLESS XHTTP XMUX1 | 32 | 1/1 | 48.8 | 108.3 | 24.02 | 36.01 |
| VLESS XHTTP XMUX1 | 128 | 1/1 | 137.9 | 100.9 | 30.68 | 116.28 |

| 128-stream profile | SYN-SENT max | New established inodes after warm-up | Observed hub retransmission delta | Workload retries | XP2P sampled peak RSS MiB |
| --- | ---: | ---: | ---: | ---: | ---: |
| Trojan without Mux | 1 | 0 | 47232 | 0 | 23.9 |
| Trojan Mux128 | 0 | 0 | 5932 | 0 | 23.6 |
| VLESS XHTTP XMUX1 | 0 | 0 | 6589 | 0 | 25.0 |

All streams completed. There were no newly observed established inodes after
warm-up in the final cases. Kernel retransmissions were present under VM load;
zero application retries does not mean zero TCP retransmissions. These runs
are not a clean WAN throughput or latency comparison.

XHTTP reached 137.9 MiB for the client Xray process alone, in addition to the
XP2P service. Its final sample was also 137.9 MiB; 30 seconds does not establish
long-term memory plateau or a memory leak. The lower-memory Mux case achieved
the same observed TCP reduction. Do not assume XHTTP is suitable for a router
with a small RAM budget without measuring on that device.

Retained final evidence directory:
`.logs/tests/3xui-xhttp-20261219-131513/`.
The compact machine-readable results are versioned in
[the measurement record](measurements/3xui-xhttp-20261219.json).
The earlier eight-second 128-stream trial also passed 3/3 and recorded XHTTP
peak 121.6 MiB, reinforcing the need for a device-specific memory pilot.
Initial fixture-only failures and the private-echo routing diagnosis remain
in earlier timestamped directories. They were not counted as successful tests.

## Advanced

`-Package` selects another copy of the pinned package. `-KeepEnvironment` skips
the final halt only for immediate diagnosis on the same group; run
`make halt-deb12` afterward and before starting another VM group.
