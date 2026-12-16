#!/bin/bash
# 本人用のビルドに架空の応答だけを返す。通常のChromeプロファイルには触れない。
set -euo pipefail
cd "$(dirname "$0")/../.."
chrome="/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp web/dist/private/{app.js,app.css} "$tmp/"
cp scripts/owner/web-resume.html "$tmp/"
for mode in connected expired disconnected; do
  "$chrome" --headless --no-first-run --no-default-browser-check --disable-background-networking \
    --user-data-dir="$tmp/profile-$mode" --virtual-time-budget=6000 --dump-dom \
    "file://$tmp/web-resume.html?$mode" > "$tmp/result" 2>"$tmp/log"
  grep -q 'data-result="pass"' "$tmp/result" || {
    grep -o 'data-result="[^"]*"' "$tmp/result" || true
    exit 1
  }
  echo "Web consultation $mode OK"
done
