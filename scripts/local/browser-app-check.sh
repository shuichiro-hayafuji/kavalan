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
app="$tmp/Trial.app"
mkdir "$app"
id=invalid.example.kavalan.browsertrial
python3 - "$app/Info.plist" "$id" <<'PY'
import plistlib, sys
with open(sys.argv[1], "wb") as f:
    plistlib.dump(dict(CFBundleIdentifier=sys.argv[2], CFBundleName="Trial", CFBundleExecutable="Trial",
                      CFBundlePackageType="APPL", CFBundleVersion="1", CFBundleShortVersionString="1.0",
                      MinimumOSVersion="18.0", UILaunchScreen={}, UIDeviceFamily=[1]), f)
PY
xcrun --sdk iphonesimulator swiftc -parse-as-library -sdk "$(xcrun --sdk iphonesimulator --show-sdk-path)" \
  -target "$(uname -m)-apple-ios18.0-simulator" -D DEBUG -D APP_TRIAL \
  scripts/local/DeviceCallbackCheck.swift scripts/local/BrowserTrialApp.swift -o "$app/Trial"
sim=$(xcrun simctl create "Kavalan-Browser-$(uuidgen)" com.apple.CoreSimulator.SimDeviceType.iPhone-17-Pro com.apple.CoreSimulator.SimRuntime.iOS-26-5)
xcrun simctl bootstatus "$sim" -b
xcrun simctl launch "$sim" com.apple.mobilesafari
xcrun simctl install "$sim" "$app"
python3 - "$sim" "$id" <<'PY'
from pathlib import Path
import re, subprocess, sys, time
sim, app = sys.argv[1:]

def ctl(action, *args):
    return subprocess.check_output(["xcrun", "simctl", action, sim, *args], text=True, timeout=35).strip()

root = Path(ctl("get_app_container", app, "data")) / "Documents"
def wait(event, timeout=15):
    until = time.monotonic() + timeout
    while not (root / event).exists():
        if time.monotonic() > until:
            raise SystemExit("Event missing: " + event)
        time.sleep(.2)

old = None
for mode in ("immediate", "previous", "delayed"):
    if old:
        ctl("terminate", app)
        for event in ("opened", "background", "returned", "destination", "received", "landing", "rejected"):
            (root / event).unlink(missing_ok=True)
    ctl("launch", app, "--immediate" if not old else "--delayed")
    wait("background")
    wait("opened")
    url = (root / "destination").read_text()
    if not re.fullmatch(r"http://127\.0\.0\.1:[0-9]{1,5}/auth/callback\?state=[A-F0-9-]{36}&trial=local", url):
        raise SystemExit("Invalid destination")
    if old:
        wait("landing")
        if url.split("?")[1] == old.split("?")[1]:
            raise SystemExit("Reused state")
        time.sleep(12)
        destination = url.split("?")[0]+"?"+old.split("?")[1] if mode == "previous" else url
        ctl("openurl", destination)
    time.sleep(4)
    early = (root / "received").exists()
    if (root / "returned").exists():
        raise SystemExit("Unexpected return")
    ctl("launch", app)
    wait("returned")
    if mode == "previous":
        wait("rejected")
        if (root / "received").exists():
            raise SystemExit("Accepted previous attempt")
        print("previous attempt rejected", flush=True)
        old = url
        continue
    time.sleep(2)
    if not (root / "received").exists():
        raise SystemExit(mode + " response missing after return")
    result = "before return" if early else "on resume"
    print(mode, result, flush=True)
    old = url
PY
