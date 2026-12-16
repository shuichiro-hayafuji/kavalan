"""ローカル試験の構成だけを確認する。値やホストのパスは出力しない。"""
import json
import sys
from pathlib import Path
import os


def check(data):
    services = data["services"]
    if set(services) != {"db", "api", "proxy", "backup", "drill"}:
        raise ValueError("services")
    allowed = {"db": {"POSTGRES_HOST_AUTH_METHOD"}, "drill": {"POSTGRES_HOST_AUTH_METHOD"},
               "api": {"LOCAL_SHORT_SESSION"}}
    mounts = {"db": {"dbdata", "socket"}, "api": {"socket"}, "backup": {"socket", "archive", "witness"},
              "proxy": {"tls"}, "drill": {"archive", "witness"}}
    build = Path(os.environ["LOCAL_BUILD"]).resolve()
    binds = {"proxy": {"/etc/caddy/Caddyfile": Path(__file__).resolve().with_name("Caddyfile"), "/srv": build / "web"},
             "api": {"/kavalan": build / "api"}, "backup": {"/pgbackup": build / "pgbackup"},
             "drill": {"/pgbackup": build / "pgbackup"}}
    for name, service in services.items():
        if service.get("privileged") or service.get("secrets") or set(service.get("environment", {})) != allowed.get(name, set()):
            raise ValueError("credentials")
        if name != "proxy" and service.get("ports"):
            raise ValueError("published port")
        if name in {"db", "drill", "backup"} and service.get("network_mode") != "none":
            raise ValueError("network")
        volumes = service.get("volumes", [])
        if {v["source"] for v in volumes if v["type"] == "volume"} != mounts[name]:
            raise ValueError("mounts")
        if {v["target"]: Path(v["source"]).resolve() for v in volumes if v["type"] == "bind"} != binds.get(name, {}):
            raise ValueError("unexpected bind")
        for v in volumes:
            if (v["type"] == "bind" or name in {"api", "drill"}) and not v.get("read_only"):
                raise ValueError("writable mount")
    ports = services["proxy"]["ports"]
    if len(ports) != 1 or ports[0]["host_ip"] != "127.0.0.1" or str(ports[0]["published"]) != "19443":
        raise ValueError("loopback")
    if set(services["api"]["networks"]) != {"default"} or not data["networks"]["default"]["internal"]:
        raise ValueError("private API")


if __name__ == "__main__":
    check(json.load(sys.stdin))
    print("Local network and volume isolation OK")
