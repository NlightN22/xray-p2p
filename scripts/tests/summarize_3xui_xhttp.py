"""Create a retained summary from the real 3x-ui comparison artifacts."""

import argparse
import hashlib
import json
from pathlib import Path


def summarize(root):
    repo = Path(__file__).resolve().parents[2]
    sources = [
        "scripts/tests/run_3xui_xhttp.ps1", "scripts/tests/summarize_3xui_xhttp.py",
        "tests/host/linux/_three_x_ui_xhttp.py",
        "tests/host/linux/test_external_subscription_3xui_xhttp.py",
        "tests/guest/scripts/linux/three_x_ui_xhttp_fixture.py",
        "tests/guest/scripts/linux/three_x_ui_transport_load.py",
        "infra/vagrant/debian12/deb-test/3x-ui/compose.yaml",
    ]
    hashes = {}
    for relative in sources:
        data = (repo / relative).read_bytes()
        target = root / "harness" / relative
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_bytes(data)
        hashes[relative] = hashlib.sha256(data).hexdigest()
    (root / "harness-sha256.json").write_text(json.dumps(hashes, indent=2) + "\n", encoding="utf-8", newline="\n")
    session = json.loads((root / "session.json").read_text(encoding="utf-8-sig"))
    lines = ["# XP2P and 3x-ui transport comparison", "",
             f"Test exit code: {session['test_exit_code']}",
             f"Package: `{session['package']}`", f"Package SHA256: `{session['package_sha256']}`",
             f"Source commit: `{session['source_commit']}`", "",
             "| Profile | Streams | Established min/max | SYN-SENT max | New socket inodes | Xray RSS idle/peak MiB | Xray CPU % | Echo MiB/s | RTT median/p95 ms |",
             "| --- | ---: | --- | ---: | ---: | --- | ---: | ---: | --- |"]
    rows = []
    for profile in ("trojan-baseline", "trojan-mux128", "xhttp-xmux1"):
        for streams in (32, 128):
            path = root / f"{profile}-n{streams}.json"
            if not path.exists():
                lines.append(f"| {profile} | {streams} | Missing result | | | | | | |")
                continue
            r = json.loads(path.read_text())
            rows.append(r)
            x = r["xray"]
            lines.append(
                f"| {profile} | {streams} | {r['established_min']}/{r['established_max']} | "
                f"{r['syn_sent_max']} | {r['new_established_inodes_after_warmup']} | "
                f"{x['idle_rss_mib']:.1f}/{x['peak_rss_mib']:.1f} | "
                f"{x['cpu_percent_one_core']:.1f} | {r['echo_mib_per_second']:.2f} | "
                f"{r['echo_rtt_median_ms']:.2f}/{r['echo_rtt_p95_ms']:.2f} |"
            )
    lines += ["", "## Scope and measurement limits", "",
              "- Real pinned 3x-ui 2.8.11 / server Xray 26.2.6; XP2P 0.3.2 / client Xray 26.11.9.",
              "- Inbounds created through the panel API; client endpoints imported from its subscription.",
              "- All profiles use verified TLS and the same echo destination on a third Debian guest (not the hub IP).",
              "- A narrow panel-template rule allows only TCP to 10.62.10.12:18081 before its default private-IP block.",
              "- Separate service start per case; 32 streams for eight seconds, 128 streams for 30 seconds; 500 ms sampling.",
              "- Client-to-panel sockets include diagnostics using the same destination port, not only data streams.",
              "- CPU is expressed relative to one CPU core; guests are VirtualBox VMs on the same workstation.",
              "- RSS is sampled per process, not total router memory or an absolute high-water mark. XP2P RSS/CPU are in JSON.",
              "- New socket inodes are an observed connection-churn indicator; brief sub-sample churn may be missed.",
              "- Hub retransmission deltas come from sampled live sockets; they are not an authoritative lifetime retry count.",
              "- Application retries are zero: a failed stream fails the case. SYN-SENT is reported separately.",
              "- These local results do not establish WAN performance, router capacity, or a hard TCP connection cap.",
              "- Saved Desired/Live and panel JSON contain only synthetic fixture credentials, never production data.",
              "", "## Retained evidence", "",
              "Session/package metadata, panel/client versions, panel inbound settings, six result JSON files",
              "with individual samples, and per-case Desired/Live/runtime/service log/state-tree snapshots.",
              "The harness directory and SHA256 inventory preserve the exact test scripts used for this comparison.",
              "The timestamped pytest log and failure journal sit alongside this report.", ""]
    (root / "report.md").write_text("\n".join(lines), encoding="utf-8", newline="\n")
    (root / "results.json").write_text(json.dumps(rows, indent=2) + "\n", encoding="utf-8", newline="\n")
    print(f"Comparison report: {root / 'report.md'}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("directory", type=Path)
    summarize(parser.parse_args().directory)
