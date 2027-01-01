"""Xcodeの配布候補、本人設定、HTTPS設定候補をMac内で照合する。"""
import hashlib
import json
import plistlib
import subprocess
import sys
import tempfile
from pathlib import Path

from https_candidate import HERE, candidate


# 本人用Releaseに含めない見本入力とローカル接続の目印。
TRIAL_MARKERS = (
    "://127.0.0.1", "mock-account", "-local-integration", "://localhost", "://[::1]", ":18471", ":19443",
    "ReceiptTrialCheck", "receipt-trial",
    "食費を350円にする案",
    "端末での模擬相談です。外部AIには送信しません。",
    "隔離した試験環境でのみ実行できます。",
    "-fixture-camera",
    "架空画像で確認",
    "見本のタオル",
    "見本定期券",
    "見本銀行",
    "架空の残高例を入力",
    "架空の月額明細で試す",
    "架空の2か月分を入力",
    "bank,sample,pay",
    "myjcb,demo-jcb",
    "4月3日に交通費を2400円支払い",
)


def bundled_files(folder):
    # rglob は読めないディレクトリを飛ばすため、列挙失敗を呼び出し元へ返す。
    for path in folder.iterdir():
        if path.is_symlink():
            raise ValueError
        if path.is_dir():
            yield from bundled_files(path)
        else:
            yield path


def check_contents(app):
    trial = HERE.parent.parent / "ios/Checks/receipt-trial"
    fingerprints = {hashlib.sha256(path.read_bytes()).digest()
                    for path in [trial / "expected.json", *(trial / f"{i}.png" for i in range(6))]}
    for path in bundled_files(app):
        if not path.is_file() or path.suffix.lower() in {".p12", ".p8", ".key", ".pem"}:
            raise ValueError
        if path.suffix.lower() == ".mobileprovision" and path != app / "embedded.mobileprovision":
            raise ValueError
        if path.name.lower() in {"owner.json", "owner.draft.json", "password", "registration.json"}:
            raise ValueError
        if hashlib.sha256(path.read_bytes()).digest() in fingerprints:
            raise ValueError
    binary = (app / "Kavalan").read_bytes()
    if any(marker.encode() in binary for marker in TRIAL_MARKERS):
        raise ValueError
    # Xcodeによる画像の再圧縮後は元ファイルのハッシュが一致しない。
    assets = subprocess.run(["xcrun", "--sdk", "iphoneos", "assetutil", "--info", app / "Assets.car"],
                            check=True, capture_output=True)
    entries = json.loads(assets.stdout)
    if not isinstance(entries, list) or not all(isinstance(item, dict) for item in entries):
        raise ValueError
    if {item["Name"] for item in entries if "Name" in item} != {"AppIcon"}:
        raise ValueError


def application(archive):
    root = archive.resolve(strict=True)
    app = root / "Products/Applications/Kavalan.app"
    for path in (root / "Info.plist", app / "Info.plist", app / "Kavalan"):
        if path.resolve(strict=True) != path or not path.is_file() or not path.stat().st_size:
            raise ValueError
    metadata = plistlib.loads((root / "Info.plist").read_bytes())
    props = metadata["ApplicationProperties"]
    info = plistlib.loads((app / "Info.plist").read_bytes())
    if (metadata["SchemeName"] != "Kavalan" or props["ApplicationPath"] != "Applications/Kavalan.app"
            or props["Architectures"] != ["arm64"] or info["CFBundleExecutable"] != "Kavalan"):
        raise ValueError
    for key in ("CFBundleIdentifier", "CFBundleVersion", "CFBundleShortVersionString"):
        if not isinstance(info[key], str) or not info[key] or props[key] != info[key]:
            raise ValueError
    check_contents(app)
    return app / "Info.plist"


def check(archive, owner, caddy):
    plist = application(archive)
    with tempfile.TemporaryDirectory() as work:
        binary = Path(work) / "check"
        subprocess.run(["xcrun", "swiftc", "-enable-bare-slash-regex", "ios/Kavalan/LocalAPI.swift",
                        "ios/Checks/OwnerConfigurationCheck.swift", "-o", binary],
                       cwd=HERE.parent.parent, check=True, capture_output=True)
        public = subprocess.run([binary, plist], check=True, capture_output=True).stdout
    if candidate(owner, public).encode() != caddy.read_bytes():
        raise ValueError


if __name__ == "__main__":
    if len(sys.argv) != 4:
        sys.exit("使い方: archive_check.py Kavalan.xcarchive 本人設定 Caddyfile")
    try:
        check(*map(Path, sys.argv[1:]))
    except (OSError, ValueError, TypeError, KeyError, RecursionError, RuntimeError,
            plistlib.InvalidFileException, subprocess.SubprocessError):
        sys.exit("配布候補を照合できません。アーカイブ、本人設定、HTTPS設定、ローカルの検証環境を確認してください。")
    print("アーカイブと本人用の接続設定が一致しました。署名、登録、配布は未確認です。")
