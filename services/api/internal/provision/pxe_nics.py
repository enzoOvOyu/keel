"""Physical ports as seen by the installed Linux kernel. All probes are read-only."""
import json
from pathlib import Path
import re
import subprocess


def nic_value(path):
    try:
        return path.read_text().strip()
    except (OSError, UnicodeError):
        return ""


def nic_command(args):
    try:
        p = subprocess.run(args, capture_output=True, text=True, timeout=4, errors="replace")
        return p.stdout if p.returncode == 0 else ""
    except (OSError, subprocess.TimeoutExpired):
        return ""


def nic_json(args, fallback):
    try:
        return json.loads(nic_command(args))
    except ValueError:
        return fallback


def lldp_ports(payload):
    result = {}
    interfaces = payload.get("lldp", {}).get("interface", [])
    for block in interfaces if isinstance(interfaces, list) else [interfaces]:
        for name, entries in block.items():
            for entry in entries if isinstance(entries, list) else [entries]:
                port = entry.get("port", {})
                peer_port = port.get("id", {}).get("value") or port.get("descr")
                for label, chassis in entry.get("chassis", {}).items():
                    system = chassis.get("name") or label
                    if system and peer_port:
                        peer = {"system": system, "port": peer_port}
                        if port.get("descr"):
                            peer["description"] = port["descr"]
                        result.setdefault(name, []).append(peer)
    return result


def nic_neighbors():
    found = lldp_ports(nic_json(["lldpctl", "-f", "json"], {}))
    if found:
        return found
    # Ubuntu 24.04 的 networkctl lldp 只输出定宽表；按完整表头取列，端口描述允许空格。
    listing = nic_command(["env", "LC_ALL=C", "SYSTEMD_COLORS=0", "networkctl", "--full", "--no-pager", "lldp"])
    lines = listing.splitlines()
    columns = ("LINK", "CHASSIS-ID", "SYSTEM-NAME", "CAPS", "PORT-ID", "PORT-DESCRIPTION")
    header = next((i for i, line in enumerate(lines) if all(k in line for k in columns)), None)
    if header is None:
        return found
    starts = [lines[header].index(k) for k in columns]
    for line in lines[header+1:]:
        if not line.strip():
            break
        fields = [line[a:b].strip() for a, b in zip(starts, starts[1:] + [len(line)])]
        name, _, system, _, port, description = fields
        if all(v and v not in {"-", "—"} for v in (name, system, port)):
            peer = {"system": system, "port": port}
            if description and description not in {"-", "—"}:
                peer["description"] = description
            found.setdefault(name, []).append(peer)
    return found


def physical_nic_inventory(sysroot=Path("/sys"), links=None, neighbors=None):
    if links is None:
        links = nic_json(["ip", "-jd", "link", "show"], [])
    if neighbors is None:
        neighbors = nic_neighbors()
    by_name = {v["ifname"]: v for v in links}
    hcas = {}
    for path in (sysroot / "class/infiniband").glob("*/ports/*/gid_attrs/ndevs/*"):
        dev = nic_value(path)
        if dev:
            hcas[dev] = path.parents[4].name
    rows = []
    for path in sorted((sysroot / "class/net").glob("*")):
        kind = {"1": "ethernet", "32": "infiniband"}.get(nic_value(path / "type"))
        device = path / "device"
        if not kind or not device.exists() or (device / "physfn").exists():
            continue
        port = nic_value(path / "phys_port_name")
        # A switchdev VF/SF representor is not a server uplink.
        if re.fullmatch(r"(?:c\d+)?pf\d+(?:vf|sf)\d+", port):
            continue
        row = dict(name=path.name, kind=kind)
        current = nic_value(path / "address").lower()
        permanent = (nic_value(path / "bonding_slave/perm_hwaddr")
                     or by_name.get(path.name, {}).get("permaddr", "")
                     or (current if nic_value(path / "addr_assign_type") == "0" else ""))
        if not permanent:
            answer = nic_command(["ethtool", "-P", path.name])
            match = re.search(r"Permanent address:\s*([0-9a-f:]+)", answer, re.I)
            permanent = match[1] if match else ""
        if current:
            row["mac_address"] = current
        if permanent and any(c not in "0:" for c in permanent):
            row["permanent_mac"] = permanent.lower()
        pci = device.resolve().name
        if re.fullmatch(r"[0-9a-f]{4}:[0-9a-f]{2}:[0-9a-f]{2}\.[0-7]", pci, re.I):
            row["pci_bdf"] = pci.lower()
        if port:
            row["physical_port"] = port
        if path.name in hcas:
            row["rdma_device"] = hcas[path.name]
        if path.name in neighbors:
            row["neighbors"] = neighbors[path.name]
        rows.append(row)
    return rows
