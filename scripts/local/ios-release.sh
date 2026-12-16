#!/bin/bash
# 署名、配布、外部登録を行わずに、実機向けReleaseビルドの前提を確認する。
set -euo pipefail
cd "$(dirname "$0")/../.."
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
xcrun swiftc -enable-bare-slash-regex ios/Kavalan/LocalAPI.swift ios/Checks/OwnerConfigurationCheck.swift -o "$work/check"
"$work/check"
xcodebuild -quiet -project ios/Kavalan.xcodeproj -scheme Kavalan -configuration Release \
  -destination generic/platform=iOS -derivedDataPath "$work" -disableAutomaticPackageResolution \
  KAVALAN_HOST=owner.example.invalid KAVALAN_IOS_CLIENT=123-ios.apps.googleusercontent.com \
  KAVALAN_WEB_CLIENT=123-web.apps.googleusercontent.com KAVALAN_GOOGLE_SCHEME=com.googleusercontent.apps.123-ios \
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
if '.demo.' in info['CFBundleIdentifier'] or b'127.0.0.1' in binary:
    raise SystemExit('デモ用識別子または接続先が残っています')
if (info.get('KavalanHost') != 'owner.example.invalid' or
    info.get('GIDClientID') != '123-ios.apps.googleusercontent.com' or
    info.get('GIDServerClientID') != '123-web.apps.googleusercontent.com' or
    info['CFBundleURLTypes'][0]['CFBundleURLSchemes'] != ['com.googleusercontent.apps.123-ios']):
    raise SystemExit('本人用の設定を確認してください')
print('Owner settings and app identifier OK')
print('Distribution and signing not tested')
PY
