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
