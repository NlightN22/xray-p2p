# Client transport connection benchmark

Run the repository benchmark on Linux with Python 3, OpenSSL, iproute2 and
a runnable bundled Linux x86-64 core:

```sh
python3 scripts/bench/client_transport_connections.py
```

The script starts one disposable client/server pair at a time, using a
locally generated certificate with an explicit client certificate pin. It
compares Trojan without Mux, Trojan with Mux concurrency 128 and VLESS
XHTTP stream-one with an XMUX pool of one. The benchmark never installs a
package or accesses production endpoints. It terminates and joins each
core before starting the next pair.

Each case establishes either 32 or 128 concurrent SOCKS TCP streams and
checks a complete echo. It then exchanges 16 KiB request/echo messages for
five seconds, samples TCP states and client RSS every 500 ms, and checks
all echo responses. The client is pinned to one available CPU; both cores
use GOMAXPROCS=1. CPU percentages refer to one core, RSS to the Xray client.
The final output reports throughput and median/p95 request echo time.

Established and SYN-SENT sockets are selected by the disposable hub port.
The reconnect indicator counts newly observed established socket inodes
after the first sample. Sub-sample connection churn may be missed. Hub
retransmissions come from the matching sockets' ss TCP_INFO counters;
the separate host-wide TCP RetransSegs delta also includes the echo leg
and other traffic. These counters must not be described interchangeably.
Application retry count is zero by construction: a failed stream fails
the benchmark instead of reconnecting or retrying it.

## Recorded Xray 26.11.9 result

Linux/WSL on the development workstation, 2026-12-06. The three Debian
host-test VMs were running on the same workstation, so scheduler contention
can affect throughput and timing. Values are evidence for this synthetic
local workload, not a router capacity or WAN performance guarantee.

| Streams | Transport | Hub TCP established min/max | Peak RSS MiB | CPU % | Echo MiB/s | Echo RTT median/p95 ms |
| --- | --- | --- | --- | --- | --- | --- |
| 32 | Trojan without Mux | 32/32 | 36.0 | 12.5 | 9.2 | 47.75/54.91 |
| 32 | Trojan Mux 128 | 1/1 | 32.8 | 13.9 | 9.3 | 47.70/54.14 |
| 32 | XHTTP XMUX 1 | 1/1 | 35.9 | 16.3 | 9.2 | 48.24/54.77 |
| 128 | Trojan without Mux | 128/128 | 46.8 | 28.5 | 8.3 | 212.30/292.59 |
| 128 | Trojan Mux 128 | 1/1 | 35.9 | 29.0 | 8.0 | 215.48/291.87 |
| 128 | XHTTP XMUX 1 | 1/1 | 44.9 | 37.5 | 8.6 | 215.94/293.70 |

All streams completed. All six cases observed zero SYN-SENT sockets, zero
new established socket inodes after warm-up and zero hub retransmissions
during the samples. Host-wide retransmitted segment deltas were respectively
0, 0, 6, 41, 47 and 419; these include the separate local echo connections
and do not demonstrate hub retries or reconnects. No application retry was
performed. At 128 streams the default Mux case reduced peak client RSS by
about 23% and throughput by about 4% in this run. A prior identical run
showed a roughly 6% throughput reduction. XHTTP timing and throughput varied
between runs and its CPU/RSS cost was higher than Mux in both runs.

Keep XHTTP opt-in. Measure actual router CPU, RSS and connection states
with representative traffic before changing a deployed transport. Neither
Mux nor XMUX is a hard total TCP cap: diagnostics, reverse registration,
multiple endpoints, saturation and reconnects can add connections. The
initial TCP handshake is still required and unreachable SYN paths are not
repaired by multiplexing.

## Advanced

Set `XP2P_XRAY_BIN` to compare another runnable Linux core while preserving
the exact same workload. Run sequentially on an otherwise idle host when
comparing small performance differences. Save each run's output under
`.logs/tests/` and include core version, host resources and active load in
the comparison. Do not use these local measurements as blocker resistance
ratings.
