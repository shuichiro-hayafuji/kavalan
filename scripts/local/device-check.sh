#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/../.."
tmp=$(mktemp -d)
sim=
cleanup() {
  status=$?
  set +e
  if [ -n "$sim" ]; then
    xcrun simctl shutdown "$sim"
    xcrun simctl delete "$sim" || status=1
  fi
  rm -rf "$tmp"
  exit "$status"
}
trap cleanup EXIT
xcrun --sdk iphonesimulator swiftc -parse-as-library -sdk "$(xcrun --sdk iphonesimulator --show-sdk-path)" -target "$(uname -m)-apple-ios18.0-simulator" -D DEBUG scripts/local/DeviceCallbackCheck.swift -o "$tmp/callback"
sim=$(xcrun simctl create "Kavalan-Plan-$(uuidgen)" com.apple.CoreSimulator.SimDeviceType.iPhone-17-Pro com.apple.CoreSimulator.SimRuntime.iOS-26-5)
xcrun simctl bootstatus "$sim" -b
xcrun simctl spawn "$sim" "$tmp/callback"
xcrun simctl launch "$sim" com.apple.mobilesafari
# 組み立て済みの端末内試験URLだけを一時シミュレータのブラウザに渡す。
python3 - "$sim" "$tmp/callback" <<'PY'
import re
import subprocess
import sys

sim, binary = sys.argv[1:]
states = set()
with subprocess.Popen(["xcrun", "simctl", "spawn", sim, binary, "--browser"],
                      text=True, stdout=subprocess.PIPE) as child:
    for raw in child.stdout:
        if not raw.startswith("OPEN "):
            print(raw.rstrip())
            continue
        url = raw[5:].strip()
        match = re.fullmatch(r"http://127\.0\.0\.1:([0-9]{1,5})/auth/callback\?state=([A-F0-9-]{36})&trial=local", url)
        if not match or not 1 <= int(match[1]) <= 65535 or match[2] in states:
            raise SystemExit("Unexpected callback")
        states.add(match[2])
        subprocess.run(["xcrun", "simctl", "openurl", sim, url], check=True, timeout=15)
    if child.wait(timeout=10) or len(states) != 2:
        raise SystemExit("Browser trial failed")
print("Safari simulator callback and retry OK")
PY
