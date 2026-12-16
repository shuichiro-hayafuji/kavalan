#!/bin/bash
# 署名、配布、外部登録を行わずに、実機向けReleaseビルドの前提を確認する。
set -euo pipefail
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
xcodebuild -quiet -project ios/Kavalan.xcodeproj -scheme Kavalan -configuration Release \
  -destination generic/platform=iOS -derivedDataPath "$work" -disableAutomaticPackageResolution \
  CODE_SIGNING_ALLOWED=NO CODE_SIGNING_REQUIRED=NO build
app="$work/Build/Products/Release-iphoneos/Kavalan.app"
test -f "$app/Kavalan"
python3 - "$app" <<'PY'
import pathlib,plistlib,sys
app=pathlib.Path(sys.argv[1])
info=plistlib.loads((app/'Info.plist').read_bytes())
if info['CFBundleSupportedPlatforms'] != ['iPhoneOS'] or not info.get('NSCameraUsageDescription'):
    raise SystemExit('実機向け設定を確認してください')
binary=(app/'Kavalan').read_bytes()
if b'mock-account' in binary or b'-local-integration' in binary:
    raise SystemExit('ローカル専用の認証処理が残っています')
print('Unsigned iOS release build OK')
print('Demo identifier:', '.demo.' in info['CFBundleIdentifier'])
print('Loopback present:', b'127.0.0.1' in binary)
print('Distribution and signing not tested')
PY
