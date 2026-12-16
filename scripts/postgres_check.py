"""手元の使い捨てDBでテストを実行する。ホストの接続先やデータを渡さない。"""
import os
from pathlib import Path
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]


def check():
    def docker(*args, capture=False):
        return subprocess.run(["docker", *args], cwd=ROOT, check=True, text=True,
                              stdout=subprocess.PIPE if capture else None, timeout=150).stdout

    host = os.environ.get("DOCKER_HOST") or docker(
        "context", "inspect", "--format", "{{.Endpoints.docker.Host}}", capture=True).strip()
    if not host.startswith("unix://") or os.getenv("DOCKER_CONTEXT") and os.getenv("DOCKER_HOST"):
        raise ValueError("Local Docker socket required")
    image = "postgres:16-alpine"
    arch = docker("image", "inspect", "--format", "{{.Architecture}}", image, capture=True).strip()
    with tempfile.TemporaryDirectory() as tmp:
        binary = Path(tmp) / "postgres.test"
        env = dict(os.environ, GOOS="linux", GOARCH=arch, CGO_ENABLED="0")
        subprocess.run(["go", "test", "-tags=postgreschecks", "-c", "-o", binary,
                        "./internal/postgres"], cwd=ROOT, env=env, check=True)
        gateway = Path(tmp) / "gateway.test"
        subprocess.run(["go", "test", "-tags=postgreschecks", "-c", "-o", gateway,
                        "./cmd/kavalan"], cwd=ROOT, env=env, check=True)
        gateway.chmod(0o755)
        binary.chmod(0o755)
        container = docker("run", "--pull=never", "--network=none", "--rm", "--detach",
                           "--tmpfs", "/var/lib/postgresql/data:rw,size=192m",
                           "-e", "POSTGRES_HOST_AUTH_METHOD=trust", image, "postgres",
                           "-c", "listen_addresses=", capture=True).strip()
        try:
            docker("exec", container, "sh", "-ec",
                   'until [ "$(head -1 "$PGDATA/postmaster.pid" 2>/dev/null)" = 1 ] '
                   '&& pg_isready -U postgres; do sleep 0.2; done')
            docker("cp", str(binary), container + ":/tmp/postgres.test")
            suite = docker("exec", "--user", "postgres", container, "/tmp/postgres.test",
                           "-test.v", "-test.timeout=90s", capture=True)
            print(suite, flush=True)
            if "--- PASS: TestOwnerPaymentPeriods " not in suite:
                raise RuntimeError("Owner payment period check did not run")
            # 架空写真のあるスキーマを別の空DBへ復元し、同じ内容を読み直す。
            docker("exec", "--user", "postgres", container, "pg_dump", "-Fc",
                   "-n", "photo_trial", "-f", "/tmp/trial.dump", "postgres")
            docker("exec", "--user", "postgres", container, "createdb", "photo_restore")
            docker("exec", "--user", "postgres", container, "pg_restore", "--exit-on-error",
                   "-d", "photo_restore", "/tmp/trial.dump")
            restored = docker("exec", "--user", "postgres", "-e", "KAVALAN_PHOTO_TRIAL=restored",
                              container, "/tmp/postgres.test", "-test.run=^TestPhotoSizing$",
                              "-test.v", "-test.timeout=90s", capture=True)
            print(restored, flush=True)
            if "--- PASS: TestPhotoSizing " not in restored:
                raise RuntimeError("Photo restore check did not run")
            docker("cp", str(gateway), container + ":/tmp/gateway.test")
            docker("exec", "--user", "postgres", container, "/tmp/gateway.test",
                   "-test.v", "-test.timeout=90s")
        finally:
            docker("stop", "-t", "5", container)


if __name__ == "__main__":
    check()
