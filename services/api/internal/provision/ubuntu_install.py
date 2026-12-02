"""Runs in the Ubuntu installer (prepare / stage) and once in the installed OS (report)."""
import ipaddress
import json
import os
from pathlib import Path
import platform
import socket
import subprocess
import sys
import urllib.request
import uuid

PLAN = Path("/etc/keel/firstboot.json")


def serial_number():
    for path in ("/sys/class/dmi/id/product_serial", "/proc/device-tree/serial-number"):
        if Path(path).is_file():
            value = Path(path).read_text().strip("\x00\r\n ")
            if value:
                return value
    raise ValueError("No hardware serial number")


def report(plan, stage, **values):
    body = dict(event_id=str(uuid.uuid5(uuid.UUID(plan["ticket"]), stage)), stage=stage,
                boot_mac=plan["boot_mac"], serial_number=serial_number(), **values)
    request = urllib.request.Request(plan["report"], data=json.dumps(body).encode(),
                                     headers={"Content-Type": "application/json"})
    with urllib.request.urlopen(request, timeout=25) as response:
        response.read()


def target_disk(selector):
    rows = json.loads(subprocess.check_output(["lsblk", "-Jdn", "-o", "PATH,TYPE,SERIAL,WWN"]))["blockdevices"]
    found = []
    for row in rows:
        if row["type"] != "disk":
            continue
        path = Path(row["path"])
        names = {str(path), path.name}
        for field in ("serial", "wwn"):
            if row.get(field):
                names.update((row[field], field + ":" + row[field]))
        if selector in names or (selector.startswith("/dev/disk/by-id/")
                                 and Path(selector).is_symlink() and Path(selector).resolve() == path):
            found.append(str(path))
    if len(found) != 1:
        raise ValueError("Installation disk selector does not resolve to exactly one whole disk: " + selector)
    return found[0]


def prepare(plan):
    import yaml
    cfg = Path("/autoinstall.yaml")
    recipe = yaml.safe_load(cfg.read_text())
    disk = target_disk(plan["disk"])
    recipe.get("autoinstall", recipe)["storage"]["layout"]["match"] = {"path": disk}
    cfg.write_text(yaml.safe_dump(recipe))
    report(plan, "installing", target_disk=plan["disk"])


def write(path, body, mode):
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(body)
    path.chmod(mode)


def stage(plan):
    import yaml
    target = Path("/target")
    user = plan["user"]
    # The installed OS owns a persistent management path independent of the installer's lease.
    for name in ("00-installer-config.yaml", "50-cloud-init.yaml"):
        (target / "etc/netplan" / name).unlink(missing_ok=True)
    write(target / "etc/cloud/cloud.cfg.d/99-keel-network.cfg", "network: {config: disabled}\n", 0o644)
    write(target / "etc/netplan/80-keel-management.yaml", yaml.safe_dump({"network": plan["network"]}), 0o600)
    write(target / "etc/sudoers.d/90-keel-provision", user + " ALL=(root) NOPASSWD: ALL\n", 0o440)
    write(target / "usr/local/lib/keel/firstboot.py", Path(__file__).read_text(), 0o700)
    write(target / PLAN.relative_to("/"), json.dumps(plan), 0o600)
    unit = """[Unit]
Description=Report installed management access to Keel
Wants=network-online.target ssh.service
After=network-online.target ssh.service lldpd.service
ConditionPathExists=/etc/keel/firstboot.json
StartLimitIntervalSec=0
[Service]
Type=oneshot
ExecStart=/usr/bin/python3 /usr/local/lib/keel/firstboot.py report
Restart=on-failure
RestartSec=25s
[Install]
WantedBy=multi-user.target
"""
    write(target / "etc/systemd/system/keel-firstboot.service", unit, 0o644)
    subprocess.run(["curtin", "in-target", "--target=/target", "--", "netplan", "generate"], check=True)
    subprocess.run(["systemctl", "--root=/target", "enable", "keel-firstboot.service"], check=True)


def firstboot(plan):
    from urllib.parse import urlsplit
    host = urlsplit(plan["report"]).hostname
    addresses = {v[4][0] for v in socket.getaddrinfo(host, None, type=socket.SOCK_STREAM)}
    ports = physical_nic_inventory()
    intended = set(plan.get("management_macs") or [plan["boot_mac"]])
    physical = {p["name"]: p.get("permanent_mac") for p in ports}
    def uses_management(name, seen):
        if not name or name in seen:
            return False
        seen.add(name)
        if physical.get(name) in intended:
            return True
        return any(uses_management(p.name[6:], seen) for p in (Path("/sys/class/net") / name).glob("lower_*"))
    for host_ip in sorted(addresses):
        route = subprocess.run(["ip", "-j", "route", "get", host_ip], capture_output=True, text=True)
        if route.returncode:
            continue
        rows = json.loads(route.stdout)
        if not rows or not uses_management(rows[0].get("dev"), set()):
            continue
        ip = rows[0].get("prefsrc") or rows[0].get("src")
        if not ip or (plan["addresses"] and ip not in [str(ipaddress.ip_interface(a).ip) for a in plan["addresses"]]):
            continue
        # Freeze the exact receipt before sending. A lost HTTP acknowledgement must replay the same event.
        receipt = PLAN.with_suffix(".receipt")
        if not receipt.exists():
            facts = dict(management_ip=ip, kernel_version=platform.release(),
                         os_version=platform.freedesktop_os_release()["PRETTY_NAME"],
                         interfaces=ports,
                         ssh_host_key=Path("/etc/ssh/ssh_host_ed25519_key.pub").read_text().strip())
            temp = receipt.with_suffix(".new")
            write(temp, json.dumps(facts), 0o600)
            temp.replace(receipt)
        try:
            report(plan, "installed", **json.loads(receipt.read_text()))
        except urllib.error.HTTPError as exc:
            # 服务端尚未完成 SSH 接管；下一次允许采到 DHCP 更新后的实际地址。
            if exc.code == 503 and "PXE_SSH_RECONNECT" in exc.read().decode(errors="replace"):
                receipt.unlink(missing_ok=True)
            raise
        receipt.unlink()
        PLAN.unlink()
        return
    raise ValueError("No source address on the installed management path to Keel")


if __name__ == "__main__":
    action = sys.argv[1]
    data = json.loads((PLAN if action == "report" else Path("/run/keel-install.json")).read_text())
    if action == "report":
        firstboot(data)
    elif action == "prepare":
        prepare(data)
    elif action == "stage":
        stage(data)
    elif action == "failed":
        report(data, "failed", message="Ubuntu installer failed; see /var/log/installer")
