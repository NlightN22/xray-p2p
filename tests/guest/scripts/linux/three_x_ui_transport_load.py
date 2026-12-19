#!/usr/bin/env python3
"""Measure real SOCKS traffic and client-to-panel sockets without retries."""

import argparse
import asyncio
import json
import os
from pathlib import Path
import re
import socket
import statistics
import subprocess
import time


def process(pid):
    root = Path("/proc") / str(pid)
    stat = (root / "stat").read_text().rsplit(")", 1)[1].split()
    rss = next(line.split()[1] for line in (root / "status").read_text().splitlines()
               if line.startswith("VmRSS:"))
    return {"rss_mib": int(rss) / 1024, "ticks": int(stat[11]) + int(stat[12])}


def sockets(host, port):
    output = subprocess.check_output(
        ["ss", "-ntieH", "dst", host, "dport", "=", ":" + str(port)], text=True,
    )
    records = []
    for line in output.splitlines():
        if not line or line[0].isspace():
            continue
        fields = line.split()
        inode = re.search(r"ino:(\d+)", line)
        records.append({"state": fields[0], "local": fields[3], "peer": fields[4],
                        "inode": inode.group(1) if inode else None})
    states = [record["state"] for record in records]
    return {
        "established": states.count("ESTAB"), "syn_sent": states.count("SYN-SENT"),
        "inodes": sorted({r["inode"] for r in records if r["state"] == "ESTAB" and r["inode"]}),
        "socket_states": records,
        "retransmitted_segments": sum(int(x) for x in re.findall(r"retrans:\d+/(\d+)", output)),
    }


async def connect(args):
    reader, writer = await asyncio.open_connection("127.0.0.1", 51180)
    try:
        writer.write(b"\x05\x01\x00")
        await writer.drain()
        assert await reader.readexactly(2) == b"\x05\x00", "SOCKS negotiation failed"
        writer.write(b"\x05\x01\x00\x01" + socket.inet_aton(args.target) + args.echo_port.to_bytes(2, "big"))
        await writer.drain()
        reply = await reader.readexactly(4)
        assert reply[1] == 0, "SOCKS CONNECT failed"
        if reply[3] == 1:
            await reader.readexactly(6)
        elif reply[3] == 4:
            await reader.readexactly(18)
        else:
            size = (await reader.readexactly(1))[0]
            await reader.readexactly(size + 2)
        writer.write(b"fixture-ready")
        await writer.drain()
        assert await reader.readexactly(13) == b"fixture-ready", "Warm-up echo mismatch"
        return reader, writer
    except BaseException:
        writer.close()
        await writer.wait_closed()
        raise


async def measure(args):
    idle = {name: process(pid) for name, pid in (("xray", args.xray_pid), ("xp2p", args.xp2p_pid))}
    flows = []
    tasks = []
    try:
        results = await asyncio.gather(
            *(asyncio.wait_for(connect(args), 30) for _ in range(args.streams)),
            return_exceptions=True,
        )
        flows = [result for result in results if isinstance(result, tuple)]
        failures = [repr(result) for result in results if isinstance(result, BaseException)]
        assert len(flows) == args.streams, f"Only {len(flows)}/{args.streams} streams connected; {failures[:3]}"
        samples = []
        payload = bytes(range(256)) * 64
        started = time.monotonic()
        deadline = started + args.seconds
        ticks = {name: process(pid)["ticks"] for name, pid in (("xray", args.xray_pid), ("xp2p", args.xp2p_pid))}

        async def traffic(reader, writer):
            transferred, latencies = 0, []
            while time.monotonic() < deadline:
                begin = time.perf_counter()
                writer.write(payload)
                await writer.drain()
                assert await asyncio.wait_for(reader.readexactly(len(payload)), 15) == payload
                latencies.append(1000 * (time.perf_counter() - begin))
                transferred += len(payload)
            return transferred, latencies

        tasks = [asyncio.create_task(traffic(*flow)) for flow in flows]
        while time.monotonic() < deadline:
            sample = sockets(args.hub, args.hub_port)
            sample.update(seconds=time.monotonic() - started, xray=process(args.xray_pid), xp2p=process(args.xp2p_pid))
            samples.append(sample)
            await asyncio.sleep(0.5)
        results = await asyncio.gather(*tasks)
        elapsed = time.monotonic() - started
        latencies = sorted(value for _, values in results for value in values)
        assert latencies and samples
        first = set(samples[0]["inodes"])
        observed = set().union(*(set(sample["inodes"]) for sample in samples))
        report = {
            "streams": args.streams, "successful_streams": len(flows), "duration_seconds": elapsed,
            "established_min": min(s["established"] for s in samples),
            "established_max": max(s["established"] for s in samples),
            "syn_sent_max": max(s["syn_sent"] for s in samples),
            "new_established_inodes_after_warmup": len(observed - first),
            "hub_retransmissions_observed_delta": max(s["retransmitted_segments"] for s in samples) - samples[0]["retransmitted_segments"],
            "application_retries": 0,
            "echo_mib_per_second": sum(n for n, _ in results) / 1024**2 / elapsed,
            "echo_rtt_median_ms": statistics.median(latencies),
            "echo_rtt_p95_ms": latencies[min(len(latencies) - 1, int(len(latencies) * 0.95))],
            "guest_logical_cpus": os.cpu_count(), "samples": samples,
        }
        for name, pid in (("xray", args.xray_pid), ("xp2p", args.xp2p_pid)):
            report[name] = {
                "idle_rss_mib": idle[name]["rss_mib"],
                "peak_rss_mib": max(s[name]["rss_mib"] for s in samples),
                "cpu_percent_one_core": 100 * (process(pid)["ticks"] - ticks[name]) / os.sysconf("SC_CLK_TCK") / elapsed,
            }
        print(json.dumps(report), flush=True)
    finally:
        for task in tasks:
            if not task.done():
                task.cancel()
        await asyncio.gather(*tasks, return_exceptions=True)
        for _, writer in flows:
            writer.close()
        await asyncio.gather(*(writer.wait_closed() for _, writer in flows), return_exceptions=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--hub", required=True)
    parser.add_argument("--target", default="10.62.10.12")
    parser.add_argument("--hub-port", required=True, type=int)
    parser.add_argument("--echo-port", type=int, default=18081)
    parser.add_argument("--streams", type=int, required=True)
    parser.add_argument("--seconds", type=int, default=8)
    parser.add_argument("--xray-pid", type=int, required=True)
    parser.add_argument("--xp2p-pid", type=int, required=True)
    asyncio.run(measure(parser.parse_args()))
