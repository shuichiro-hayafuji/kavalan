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
python3 - "$app" "$work/Build/Intermediates.noindex" <<'PY'
import pathlib,plistlib,sys
app=pathlib.Path(sys.argv[1])
info=plistlib.loads((app/'Info.plist').read_bytes())
if info['CFBundleSupportedPlatforms'] != ['iPhoneOS'] or not info.get('NSCameraUsageDescription'):
    raise SystemExit('実機向け設定を確認してください')
binary=(app/'Kavalan').read_bytes()
if b'mock-account' in binary or b'-local-integration' in binary:
    raise SystemExit('ローカル専用の認証処理が残っています')
print('Unsigned iOS release build OK')
# GTMSessionFetcherのIsLocalhostに比較用のIPがある。アプリ自身の全オブジェクトは単独のIPも禁止する。
build=pathlib.Path(sys.argv[2])
objects=list(build.glob("Kavalan.build/Release-iphoneos/Kavalan.build/Objects-normal/*/*.o"))
if not objects or not any(b'unconfigured.invalid' in p.read_bytes() for p in objects):
    raise SystemExit('アプリ本体のオブジェクトを確認できません')
local=b'127.0.0.1'
if any(local in p.read_bytes() for p in objects):
    raise SystemExit('アプリ本体にループバックアドレスが残っています')
if local in binary:
    sdk=list(build.rglob('GTMSessionFetcher.o'))
    if not any(local in p.read_bytes() for p in sdk) or binary.count(local) != binary.count(b'\0'+local+b'\0'):
        raise SystemExit('依存ライブラリの判定用文字列以外にループバックアドレスがあります')
    print('Loopback comparison only in GTMSessionFetcher, app objects clean:', len(objects))
if '.demo.' in info['CFBundleIdentifier'] or any(x in binary for x in (b'://localhost', b'://[::1]', b':18471', b':19443')):
    raise SystemExit('デモ用識別子または接続先が残っています')
if (info.get('KavalanHost') != 'owner.example.invalid' or
    info.get('GIDClientID') != '123-ios.apps.googleusercontent.com' or
    info.get('GIDServerClientID') != '123-web.apps.googleusercontent.com' or
    info['CFBundleURLTypes'][0]['CFBundleURLSchemes'] != ['com.googleusercontent.apps.123-ios']):
    raise SystemExit('本人用の設定を確認してください')
print('Owner settings and app identifier OK')
print('Distribution and signing not tested')
PY
