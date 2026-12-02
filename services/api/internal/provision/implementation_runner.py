"""Execute the saved Provision implementation plan for one confirmed host."""
import fcntl
import hashlib
import ipaddress
import json
import os
from pathlib import Path
import subprocess
import sys
from datetime import datetime, timezone


def run(arguments):
    result = subprocess.run(arguments, capture_output=True, text=True, timeout=300)
    if result.stdout:
        print(result.stdout, end="")
    if result.stderr:
        print(result.stderr, end="", file=sys.stderr)
    if result.returncode:
        raise RuntimeError(f"{arguments[0]} returned {result.returncode}")
    return result.stdout.strip()


def configure_address(args):
    import yaml

    mac, cidr, gateway = args
    address = ipaddress.ip_interface(cidr)
    interfaces = json.loads(run(["ip", "-j", "link", "show"]))
    names = [item["ifname"] for item in interfaces if item.get("address", "").lower() == mac.lower()]
    if len(names) != 1:
        raise RuntimeError("Planned MAC does not identify a unique interface")
    name = names[0]
    raw = yaml.safe_load(run(["netplan", "get"]))
    definitions = raw.get("network", raw).get("ethernets", {})
    keys = [k for k, v in definitions.items() if k == name
            or v.get("set-name") == name
            or v.get("match", {}).get("macaddress", "").lower() == mac.lower()]
    if len(keys) != 1:
        raise RuntimeError("Interface has no unique existing Netplan definition")
    network = {"addresses": [str(address)]}
    if gateway:
        network["routes"] = [{"to": "default", "via": gateway}]
    fragment = {"network": {"version": 2, "ethernets": {keys[0]: network}}}
    suffix = hashlib.sha256((mac.lower() + "/" + str(address.version)).encode()).hexdigest()[:16]
    dest = Path("/etc/netplan") / ("95-keel-implementation-" + suffix + ".yaml")
    previous = dest.read_bytes() if dest.exists() else None
    tmp = dest.with_suffix(".tmp")
    try:
        with os.fdopen(os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600), "w") as handle:
            yaml.safe_dump(fragment, handle)
        tmp.replace(dest)
        run(["netplan", "generate"])
        run(["netplan", "apply"])
        facts = json.loads(run(["ip", "-j", "address", "show", "dev", name]))
        if not any(str(ipaddress.ip_interface(f"{i['local']}/{i['prefixlen']}")) == str(address)
                   for item in facts for i in item.get("addr_info", [])):
            raise RuntimeError("Address readback differs from the approved address")
        if gateway:
            family = "-4" if address.version == 4 else "-6"
            routes = json.loads(run(["ip", family, "-j", "route", "show", "default"]))
            if not any(item.get("gateway") == gateway and item.get("dev") == name for item in routes):
                raise RuntimeError("Gateway readback differs from the approved gateway")
        return f"{name} {address}" + (f" via {gateway}" if gateway else "")
    except Exception:
        if previous is None:
            dest.unlink(missing_ok=True)
        else:
            dest.write_bytes(previous)
        run(["netplan", "apply"])
        raise
    finally:
        tmp.unlink(missing_ok=True)


def apply_step(step, versions):
    args = step["arguments"]
    if step["kind"] == "packages":
        run([args[0], "--simulate", "--no-remove", "install", *args[4:]])
        run(args)
        evidence = run(step["readback"])
        installed = {line[3:].strip() for line in evidence.splitlines() if line.startswith("ii ")}
        if not set(args[4:]).issubset(installed):
            raise RuntimeError("Installed package versions differ from the approved versions")
        return evidence
    if step["kind"] == "service":
        name, action, boot = args
        run(["systemctl", boot, name])
        run(["systemctl", action, name])
        evidence = run(step["readback"])
        expected = {"ActiveState=" + ("active" if action == "start" else "inactive"),
                    "UnitFileState=" + ("enabled" if boot == "enable" else "disabled")}
        if not expected.issubset(evidence.splitlines()):
            raise RuntimeError("Service readback differs from the approved state")
        return evidence
    if step["kind"] == "address":
        return configure_address(args)
    if step["kind"] == "runtime_version":
        name, goal = args
        value = versions.get(name, "")
        def comparable(value):
            if not re.fullmatch(r"[0-9]{1,9}(\.[0-9]{1,9}){0,7}", value):
                return None
            parts = tuple(map(int, value.split(".")))
            return parts + (0,) * (8 - len(parts))
        if ".." in goal:
            lower, upper = goal.split("..",1)
            number = comparable(value)
            matched = number is not None and (not lower or number >= comparable(lower)) and (not upper or number <= comparable(upper))
        else:
            matched = value == goal
        if not matched:
            raise RuntimeError(f"{name}: expected {goal}, observed {value or 'unavailable'}")
        return value
    if step["kind"] in {"driver_package", "software_package", "timezone", "service_state", "host_network", "host_roce_version", "host_roce"}:
        setting = {"kind": step["kind"], "name": args[0], "value": args[1]}
        identity = read("/sys/class/dmi/id/product_serial")
        row = alignment_settings({"mode": "apply", "serial": identity, "settings": [setting], "apply": [setting]}, identity)[0]
        if row.get("command"):
            print(row["command"])
        if row["status"] != "aligned":
            raise RuntimeError(row.get("detail") or f"{row['status']}: {row.get('after', '')}")
        return row.get("after") or row.get("detail") or "aligned"
    raise RuntimeError("Unknown implementation step")


def now():
    return datetime.now(timezone.utc).isoformat()


def main():
    plan = json.loads(os.environ["KEEL_TARGET_INPUT"])
    serial = Path("/sys/class/dmi/id/product_serial").read_text().strip()
    if not serial or serial.casefold() != plan["serial"].strip().casefold():
        raise RuntimeError("SSH destination does not match the installed server")
    outcomes = []
    failed = False
    blocked = False
    versions = None
    for index, step in enumerate(plan["steps"]):
        result = {"index": index, "kind": step["kind"], "started_at": now(), "status": "skipped"}
        if step["kind"].startswith("host_") or step["kind"] == "runtime_version":
            result["subject"] = step["readback"][0]
        if not blocked or step["kind"] == "runtime_version":
            try:
                if step["kind"] == "runtime_version" and versions is None:
                    versions, _, _, _ = collect_versions()
                result.update(status="verified", readback=apply_step(step, versions)[-1200:])
            except (RuntimeError, OSError, ValueError, ImportError, subprocess.TimeoutExpired) as error:
                result.update(status="failed", error=str(error)[:600])
                failed = True
                blocked = blocked or step["kind"] != "runtime_version"
        result["ended_at"] = now()
        outcomes.append(result)
    print("KEEL_RESULT_JSON=" + json.dumps({"schema_version": "provision.implementation.v1",
          "data": {"target_id": plan["target_id"], "verified": not failed, "steps": outcomes}}, separators=(",", ":")))


if __name__ == "__main__":
    with open("/run/lock/keel-provision-implementation.lock", "a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        main()
