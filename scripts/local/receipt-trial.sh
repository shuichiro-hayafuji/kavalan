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
# 実機やカメラは使わず、Macの結合試験と同じ架空画像だけを読む。
xcrun --sdk iphonesimulator swiftc -sdk "$(xcrun --sdk iphonesimulator --show-sdk-path)" \
  -target "$(uname -m)-apple-ios18.0-simulator" -enable-bare-slash-regex \
  "$PWD/ios/Kavalan/Receipt.swift" "$PWD/ios/Checks/ReceiptTrialCheck.swift" -o "$tmp/trial"
sim=$(xcrun simctl create "Kavalan-Receipt-$(uuidgen)" com.apple.CoreSimulator.SimDeviceType.iPhone-16-Pro com.apple.CoreSimulator.SimRuntime.iOS-26-5)
xcrun simctl bootstatus "$sim" -b
xcrun simctl spawn "$sim" "$tmp/trial"
