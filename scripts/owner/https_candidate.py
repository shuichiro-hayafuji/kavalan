"""実機用ビルドとサーバー設定を照合し、未起動のCaddy設定を出力する。"""
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
LOCAL = """{
    admin off
    auto_https disable_redirects
    skip_install_trust
}
https://owner.example.invalid {
    tls internal
"""


def candidate(owner, public):
    # 同じ3項目をAPI自身に渡す。本人の識別子はこのプロセスやDockerで読まない。
    if len(public) > 4096:
        raise ValueError
    fields = json.loads(public)
    if not isinstance(fields, list) or len(fields) != 3 or not all(
        isinstance(v, str) and v.isascii() for v in fields
    ):
        raise ValueError
    subprocess.run(
        ["go", "run", "./cmd/kavalan", "check-client", str(owner.absolute())],
        cwd=HERE.parent.parent, env=dict(os.environ, GOPROXY="off", GOTOOLCHAIN="local"),
        input=json.dumps(fields).encode(), check=True, capture_output=True,
    )
    origin = fields[0]
    if origin.endswith((".invalid", ".example", ".test", ".internal", ".home.arpa")):
        raise ValueError
    template = (HERE / "Caddyfile").read_text()
    if not template.startswith(LOCAL):
        raise ValueError
    # 認証、API、Webの経路はローカル試験と同じものを使う。
    text = "{\n    admin off\n}\n" + origin + " {\n" + template[len(LOCAL):]
    validate(text, origin.removeprefix("https://"))
    return text


def validate(text, host):
    env = os.environ.copy()
    for key in ("DOCKER_HOST", "DOCKER_CONTEXT"):
        env.pop(key, None)

    def docker(*args, data=None):
        return subprocess.run(
            ["docker", *args], env=env, input=data, check=True, capture_output=True,
            timeout=30, text=True,
        ).stdout.strip()

    if not docker("context", "inspect", "--format", "{{.Endpoints.docker.Host}}").startswith("unix://"):
        raise ValueError
    arch = docker("image", "inspect", "caddy:2", "--format", "{{.Architecture}}")
    raw = docker("run", "--rm", "--pull", "never", "--network", "none", "--platform",
                 "linux/" + arch, "-i", "--entrypoint", "caddy", "caddy:2",
                 "adapt", "--config", "-", "--adapter", "caddyfile", "--validate", data=text)
    config = json.loads(raw)
    servers = config["apps"]["http"]["servers"]
    if len(servers) != 1 or not config["admin"]["disabled"] or "tls" in config["apps"]:
        raise ValueError
    server = next(iter(servers.values()))
    if (server["listen"] != [":443"] or server.get("automatic_https") or
            len(server["routes"]) != 1 or server["routes"][0]["match"] != [{"host": [host]}]):
        raise ValueError


def main():
    if len(sys.argv) != 3:
        sys.exit("使い方: https_candidate.py 本人設定 新規ファイル < iOS公開設定")
    try:
        text = candidate(Path(sys.argv[1]), sys.stdin.buffer.read(4097))
        target = Path(sys.argv[2])
        with tempfile.NamedTemporaryFile(mode="w", dir=target.parent) as output:
            output.write(text)
            output.flush()
            os.fsync(output.fileno())
            os.link(output.name, target)
    except (OSError, ValueError, TypeError, KeyError, RecursionError, subprocess.SubprocessError):
        sys.exit("HTTPS設定を作成できません。接続設定、ローカルのCaddy、出力先を確認してください。")
    print("HTTPS設定を照合しました。証明書の取得や公開は行っていません。")


if __name__ == "__main__":
    main()
