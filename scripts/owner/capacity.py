"""使い捨ての署名付き試験環境で架空のPNGだけを送受信する。"""
import base64
import hashlib
import json
import math
import random
import struct
import subprocess
import sys
import threading
import time
import zlib
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

ORIGIN = "https://owner.example.invalid"
DAY = "2032-02-16"


def png(index):
    def chunk(kind, data):
        return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data))

    rng = random.Random(index)
    pixels = b"".join(b"\0" + rng.randbytes(800 * 3) for _ in range(600))
    header = struct.pack(">IIBBBBB", 800, 600, 8, 2, 0, 0, 0)
    return (b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", header)
            + chunk(b"IDAT", zlib.compress(pixels, 0)) + chunk(b"IEND", b""))


def request(root, client, path, body=None):
    cmd = ["curl", "-q", "--noproxy", "*", "--max-time", "15",
           "--connect-to", "owner.example.invalid:443:127.0.0.1:19444",
           "--cacert", root / "root.crt", "-fsS", "-b", root / (client + ".jar"),
           "-H", "X-Kavalan-Client: " + client, "-w", "\n%{http_code} %{time_total}"]
    if client == "web":
        cmd += ["-H", "Origin: " + ORIGIN]
    if body is not None:
        cmd += ["-H", "Content-Type: application/json", "--data-binary", "@-"]
    raw = subprocess.run(cmd + [ORIGIN + "/v1/day" + path], input=body,
                         stdout=subprocess.PIPE, check=True).stdout
    data, result = raw.rsplit(b"\n", 1)
    code, elapsed = result.split()
    if code != b"200":
        raise ValueError("unexpected status")
    return data, float(elapsed) * 1000


def report(label, timings):
    p95 = sorted(timings)[math.ceil(len(timings) * .95) - 1]
    print(f"capacity {label} n={len(timings)} p95_ms={p95:.2f} max_ms={max(timings):.2f}")


def register(root, count):
    initial = json.loads(request(root, "web", "?date=" + DAY)[0])
    assert not initial["Photos"]
    rev = initial["Revision"]
    ids, times = [], []
    for i in range(count):
        data = png(i)
        ids.append(hashlib.sha256(data).hexdigest())
        body = dict(OperationID=f"capacity-{i}", Date=DAY, Revision=rev+i,
                    Photo=base64.b64encode(data).decode("ascii"))
        reply, ms = request(root, "ios", "", json.dumps(body).encode())
        assert json.loads(reply)["Revision"] == rev+i+1
        times.append(ms)
    (root / "trial.json").write_text(json.dumps([rev+count, ids]))
    report("register", times)


def check(root, label, client):
    rev, ids = json.loads((root / "trial.json").read_text())
    day = json.loads(request(root, client, "?date=" + DAY)[0])
    assert day["Revision"] == rev and [p["ID"] for p in day["Photos"]] == ids
    times = []
    for key in ids:
        raw, ms = request(root, client, "?photo=" + key)
        assert hashlib.sha256(raw).hexdigest() == key
        times.append(ms)
    report(label, times)


def concurrent(root, project, bounded):
    compose = ["docker", "compose", "-p", project, "-f", "scripts/owner/compose.yaml"]
    limits = ""
    if bounded:
        compose += ["-f", "scripts/owner/bounded.yaml"]
        limits = ('test "$(cat /sys/fs/cgroup/memory.max)" = "$((192*1048576))"; '
                  'test "$(cat /sys/fs/cgroup/memory.swap.max)" = 0; ')
    _, ids = json.loads((root / "trial.json").read_text())
    ready = threading.Barrier(3, timeout=30)
    stop = threading.Event()

    def read(client):
        samples = []
        while not stop.is_set():
            key = ids[len(samples) % len(ids)]
            start = time.monotonic()
            raw, ms = request(root, client, "?photo=" + key)
            if hashlib.sha256(raw).hexdigest() != key:
                raise ValueError("photo mismatch")
            samples.append((start, time.monotonic(), ms))
            if len(samples) == len(ids):
                ready.wait()
        return samples

    with ThreadPoolExecutor(max_workers=2) as pool:
        readers = [pool.submit(read, client) for client in ("ios", "web")]
        try:
            ready.wait()
            begin = time.monotonic()
            subprocess.run([*compose,
                            "run", "--rm", "--no-deps", "-T", "--entrypoint", "sh", "backup",
                            "-ec", limits + '/pgbackup capture-owner; cd /sys/fs/cgroup; '
                            'printf "capacity backup peak_bytes="; cat memory.peak; '
                            'grep -E "^(anon|file|shmem) " memory.stat; '
                            'grep -E "^(max|oom|oom_kill) " memory.events; '
                            'grep -qx "oom 0" memory.events; grep -qx "oom_kill 0" memory.events'], check=True, timeout=120)
            end = time.monotonic()
        finally:
            stop.set()
    print(f"capacity compose_capture_s={end-begin:.2f}")
    for reader, client in zip(readers, ("ios", "web")):
        samples = reader.result()
        report(client + "-parallel", [ms for _, _, ms in samples[:len(ids)]])
        during = [ms for a, b, ms in samples if begin <= a and b <= end]
        if not during:
            raise ValueError("no concurrent reads")
        report(client + "-backup", during)


if __name__ == "__main__":
    directory = Path(sys.argv[1])
    mode = sys.argv[2]
    if mode == "register":
        register(directory, int(sys.argv[3]))
        check(directory, "web-read", "web")
    elif mode == "restart":
        check(directory, "ios-restart", "ios")
    elif mode == "concurrent":
        concurrent(directory, sys.argv[3], sys.argv[4] == "--bounded")
    else:
        raise ValueError("unknown mode")
