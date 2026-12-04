"""Read system and accelerator facts on an authenticated installed node."""
import csv
from fnmatch import fnmatchcase
import ipaddress
import json
import os
import shlex
from itertools import chain, islice
import platform
from pathlib import Path
import re
import subprocess


def read(path):
    try:
        return Path(path).read_text().strip()
    except (OSError, UnicodeError):
        return ""


def command(*args):
    try:
        return subprocess.check_output(args, stderr=subprocess.DEVNULL, text=True, timeout=12).strip()
    except (OSError, UnicodeError, subprocess.SubprocessError):
        return ""


def os_release():
    fields = {}
    for line in read("/etc/os-release").splitlines():
        key, sep, value = line.partition("=")
        if sep:
            fields[key] = value.strip('"')
    return " ".join(filter(None, [fields.get("ID"), fields.get("VERSION_ID")]))


def known(value):
    """Firmware placeholders are missing values, not device identities."""
    value = value.strip() if isinstance(value, str) else ""
    if value.casefold() in {"none", "unknown", "not specified", "not available",
                            "not provided", "to be filled by o.e.m.", "default string", "n/a"}:
        return ""
    return value[:160]


def serial(value):
    value = known(value)
    alnum = "".join(ch for ch in value.casefold() if ch.isalnum())
    if len(alnum) < 3 or set(alnum) in ({"0"}, {"f"}, {"x"}) or alnum == "123456789":
        return ""
    return value


def clean(row):
    return {key: value for key, value in row.items() if value}


def dmi_entries(kind, heading):
    for block in re.split(r"(?m)^Handle ", command("dmidecode", "--type", kind)):
        lines = block.splitlines()
        if heading not in lines:
            continue
        row = {}
        for line in lines:
            if not line.startswith("\t") or line.startswith("\t\t"):
                continue
            key, sep, value = line.strip().partition(":")
            if sep:
                row[key] = value.strip()
        yield row


def memory_size(size):
    found = re.fullmatch(r"(\d+)\s*(KB|MB|GB|TB)", size or "", re.IGNORECASE)
    if not found:
        return None
    magnitude = {"KB": 1, "MB": 2, "GB": 3, "TB": 4}[found[2].upper()]
    value = int(found[1]) * 1024 ** magnitude
    return value if 0 < value < 2 ** 63 else None


def power_supply_inventory():
    for row in dmi_entries("39", "System Power Supply"):
        identity = serial(row.get("Serial Number"))
        if not identity or row.get("Status", "").casefold().startswith("not present"):
            continue
        yield clean({
            "component_type": "psu", "source": "smbios.power_supply",
            "serial": identity, "slot": known(row.get("Location")),
            "vendor": known(row.get("Manufacturer")), "model": known(row.get("Name")),
            "part_number": known(row.get("Model Part Number")),
            "status": known(row.get("Status")),
        })


def cpu_inventory():
    cpus = []
    for row in dmi_entries("processor", "Processor Information"):
        if not row.get("Status", "").casefold().startswith("populated"):
            continue
        cpus.append(clean({
            "component_type": "cpu", "source": "smbios.processor",
            "vendor": known(row.get("Manufacturer")), "model": known(row.get("Version")),
            "serial": serial(row.get("Serial Number")), "part_number": known(row.get("Part Number")),
            "slot": known(row.get("Socket Designation")),
        }))
    if cpus:
        return cpus

    # The kernel socket numbers are useful as observed context. They cannot identify hardware.
    sockets = {}
    for section in read("/proc/cpuinfo").split("\n\n"):
        fields = {key.strip(): value.strip() for line in section.splitlines()
                  for key, sep, value in [line.partition(":")] if sep}
        socket = fields.get("physical id")
        if socket is not None:
            sockets.setdefault(socket, clean({
                "component_type": "cpu", "source": "proc.cpuinfo",
                "model": known(fields.get("model name")), "slot": "socket " + socket,
            }))
    return [sockets[key] for key in sorted(sockets)]


def dimm_inventory():
    for row in dmi_entries("memory", "Memory Device"):
        capacity = memory_size(row.get("Size"))
        if not capacity:
            continue
        yield clean({
            "component_type": "memory", "source": "smbios.memory_device",
            "vendor": known(row.get("Manufacturer")), "model": known(row.get("Part Number")),
            "part_number": known(row.get("Part Number")), "serial": serial(row.get("Serial Number")),
            "slot": known(row.get("Locator")), "capacity_bytes": capacity,
        })


def pci_labels():
    rows = {}
    for block in command("lspci", "-D", "-vmm").split("\n\n"):
        row = {key.strip(): value.strip() for line in block.splitlines()
               for key, sep, value in [line.partition(":")] if sep}
        if row.get("Slot"):
            rows[row["Slot"].lower()] = row
    return rows


def pci_slots():
    slots = {}
    for path in sorted(Path("/sys/bus/pci/slots").glob("*")):
        address = read(path / "address").lower()
        if address and address not in slots:
            slots[address] = known(path.name)
        elif address:
            slots[address] = ""
    return slots


def pci_vpd(path):
    labels = {}
    try:
        with (path / "vpd").open("rb") as source:
            raw = source.read(8192)
    except OSError:
        return labels
    offset = 0
    # PCI VPD large resource 0x90 is the read-only keyword record. The SN
    # keyword names the actual serial. Do not search arbitrary bytes for it.
    while offset < len(raw):
        tag = raw[offset]
        if tag & 0x80:
            if offset + 3 > len(raw):
                return labels
            start = offset + 3
            end = start + int.from_bytes(raw[offset+1:start], "little")
            if end > len(raw):
                return labels
            if tag == 0x90:
                while start + 3 <= end:
                    key = raw[start:start+2]
                    size = raw[start+2]
                    start += 3
                    if start + size > end:
                        return labels
                    if key in {b"SN", b"PN"}:
                        try:
                            value = raw[start:start+size].decode("ascii")
                            if key == b"SN":
                                labels["serial"] = serial(value)
                            else:
                                labels["part_number"] = known(value)
                        except UnicodeError:
                            pass
                    start += size
            offset = end
        else:
            if tag >> 3 == 0x0F:
                return labels
            offset += 1 + (tag & 7)
    return labels


def pci_inventory(labels, slots):
    for path in sorted(Path("/sys/bus/pci/devices").glob("*")):
        pci_class = read(path / "class")
        if not (pci_class.startswith(("0x01", "0x02")) and
                re.fullmatch(r"[0-9a-f]{4}:[0-9a-f]{2}:[0-9a-f]{2}\.[0-7]", path.name)):
            continue
        pci = labels.get(path.name, {})
        # NVMe namespace inventory below records the physical drive once.
        if pci_class.startswith("0x0108") and any((path / "nvme").glob("nvme*")):
            continue
        # A VF does not identify another physical network card or HCA.
        if (path / "physfn").is_symlink():
            continue
        guids = sorted({read(hca / "node_guid") for hca in (path / "infiniband").glob("*")} - {""})
        yield clean({
            "component_type": ("hca" if guids else "nic") if pci_class.startswith("0x02") else "storage_controller",
            "source": "linux.pci", "vendor": known(pci.get("Vendor")), "model": known(pci.get("Device")),
            **pci_vpd(path), "ib_guid": guids[0] if len(guids) == 1 else "",
            "pci_bdf": path.name, "slot": known(pci.get("PhySlot")) or slots.get(path.name.rsplit(".", 1)[0], ""),
        })


def discovered_data_volumes():
    # 只把可单独采用的本地盘交给组规则；运行期还会按稳定身份重新检查全部签名与挂载。
    raw = command("lsblk", "--json", "--tree", "--paths", "--bytes", "--output=NAME,TYPE,SIZE,ROTA,TRAN,FSTYPE,UUID,MOUNTPOINTS,RO,RM")
    try:
        disks = json.loads(raw)["blockdevices"]
    except (ValueError, KeyError, TypeError):
        return None
    aliases = {}
    for link in sorted(Path("/dev/disk/by-id").glob("*")):
        if link.is_symlink():
            aliases.setdefault(os.path.realpath(link), []).append(str(link))
    volumes = []
    for disk in disks:
        if disk.get("type") != "disk" or disk.get("children") or disk.get("ro") in (True, 1, "1") or disk.get("rm") in (True, 1, "1"):
            continue
        if disk.get("tran") not in {"nvme", "ata", "sata", "sas"}:
            continue
        if disk["tran"] == "nvme" and read(Path("/sys/class/block",Path(disk["name"]).name,"device","transport")) != "pcie":
            controller = re.fullmatch(r"(nvme[0-9]+)n[0-9]+", Path(disk["name"]).name)
            if not controller or read(Path("/sys/class/nvme",controller[1],"transport")) != "pcie":
                continue
        mounts = [m for m in disk.get("mountpoints") or [] if m]
        protected = {"/", "/boot", "/etc", "/usr", "/var", "/root", "/run", "/dev", "/sys", "/proc"}
        if len(mounts) > 1 or any(not m.startswith("/") or "/" + m.strip("/").split("/")[0] in protected for m in mounts):
            continue
        if disk["tran"] == "nvme":
            media = "nvme"
        elif disk.get("rota") in (True, 1, "1"):
            media = "hdd"
        elif disk.get("rota") in (False, 0, "0"):
            media = "ssd"
        else:
            # 介质未识别时，不能证明选择结果唯一。
            return None
        stable = next(iter(aliases.get(disk["name"], [])), "")
        if not stable and disk.get("uuid"):
            stable = "UUID=" + disk["uuid"]
        size = str(disk.get("size") or "")
        if not size.isdecimal() or int(size) < 1:
            return None
        volumes.append({
            "source": stable, "capacity_bytes": int(size), "media": media,
            "filesystem": disk.get("fstype") or "", "mount_point": next(iter(mounts), ""),
        })
    return volumes


def drive_inventory():
    try:
        block_info = json.loads(command("lsblk", "--json", "--nodeps", "--output=NAME,SERIAL,VENDOR,MODEL,TRAN"))
        block = {item["name"]: item for item in block_info.get("blockdevices", [])}
    except (AttributeError, KeyError, ValueError):
        block = {}
    seen_nvme = set()
    for path in sorted(Path("/sys/block").glob("*")):
        name = path.name
        nvme = re.fullmatch(r"(nvme\d+)n\d+", name)
        if not nvme and not re.fullmatch(r"sd[a-z]+|hd[a-z]+", name):
            continue
        dev = path / "device"
        if not dev.exists():
            continue
        observed = block.get(name, {})
        source = "linux.block"
        transport = observed.get("tran")
        if transport in {"iscsi", "fc", "fcoe", "srp"}:
            continue
        if nvme:
            controller = nvme[1]
            if controller in seen_nvme:
                continue
            seen_nvme.add(controller)
            dev = Path("/sys/class/nvme", controller)
            if read(dev / "transport") != "pcie":
                continue
            drive_serial = serial(read(dev / "serial"))
            # A namespace size does not prove the capacity of the whole device.
            capacity = None
        else:
            # RAID volumes and ambiguous SCSI LUNs are evidence only.
            if transport not in {"ata", "sata", "sas", "usb"}:
                source = "linux.block.logical"
            drive_serial = serial(read(dev / "serial")) or serial(observed.get("serial"))
            sectors = read(path / "size")
            capacity = int(sectors) * 512 if sectors.isdecimal() and int(sectors) < 2 ** 54 else None
        yield clean({
            "component_type": "drive" if source == "linux.block" else "storage_volume",
            "source": source, "device": "/dev/" + (nvme[1] if nvme else name),
            "vendor": known(read(dev / "vendor")) or known(observed.get("vendor")),
            "model": known(read(dev / "model")) or known(observed.get("model")),
            "serial": drive_serial, "capacity_bytes": capacity,
        })


def gpu_inventory(labels, slots):
    try:
        raw = subprocess.check_output(
            ["nvidia-smi", "--query-gpu=uuid,pci.bus_id,name,driver_version",
             "--format=csv,noheader,nounits"], stderr=subprocess.DEVNULL, text=True, timeout=12,
        ).strip()
    except (OSError, UnicodeError, subprocess.SubprocessError):
        return [], set(), "not_collected"
    if not raw or raw.casefold() in {"no devices were found", "no devices were found."}:
        return [], set(), "empty"
    gpus = []
    drivers = set()
    complete = True
    for row in csv.reader(raw.splitlines(), skipinitialspace=True):
        if len(row) != 4 or not re.fullmatch(r"GPU-[0-9a-fA-F]{8}(?:-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}", row[0].strip()):
            complete = False
            continue
        # NVIDIA CLI may print the PCI segment as eight hex digits.
        bdf = re.sub(r"^0000(?=[0-9a-f]{4}:)", "", known(row[1]).lower())
        slot = known(labels.get(bdf, {}).get("PhySlot")) or slots.get(bdf.rsplit(".", 1)[0], "")
        gpus.append(clean({"uuid": row[0].strip(), "pci_bdf": bdf, "name": known(row[2]), "slot": slot}))
        drivers.add(known(row[3]))
        if len(gpus) > 128:
            return gpus[:128], drivers, "not_collected"
    if len({gpu["uuid"].lower() for gpu in gpus}) != len(gpus):
        complete = False
    return gpus, drivers, "observed" if gpus and complete else "not_collected"


def host_layer3(issues):
    def kernel(args):
        value, err = probe(["ip", "-j", *args])
        if err:
            issues["ip " + " ".join(args)] = err
            return None
        try:
            return json.loads(value)
        except (ValueError, TypeError):
            issues["ip " + " ".join(args)] = "Invalid iproute2 JSON"
            return None

    addresses, routes = {}, {}
    links = kernel(["-d", "address", "show"])
    for link in links or []:
        name = link.get("ifname")
        if not name:
            continue
        cidrs = []
        for addr in link.get("addr_info", []):
            if addr.get("family") in ("inet", "inet6") and addr.get("local") and "prefixlen" in addr:
                cidrs.append(str(ipaddress.ip_interface(f'{addr["local"]}/{addr["prefixlen"]}')))
        addresses[name] = (link, sorted(set(cidrs)))
    for flag, family in [("-4", "ipv4"), ("-6", "ipv6")]:
        entries = kernel([flag, "route", "show", "table", "all"])
        if entries is None:
            routes = None
            break
        for entry in entries:
            if entry.get("type", "unicast") != "unicast":
                continue
            dest = entry.get("dst")
            if not dest:
                continue
            if dest == "default":
                dest = "0.0.0.0/0" if flag == "-4" else "::/0"
            dest = str(ipaddress.ip_network(dest, strict=False))
            for hop in entry.get("nexthops", [entry]):
                dev = hop.get("dev")
                if not dev:
                    continue
                route = dict(family=family, destination=dest, table=str(entry.get("table", "main")))
                via = hop.get("gateway") or hop.get("via")
                if isinstance(via, dict):
                    via = via.get("host")
                if via:
                    route["gateway"] = via
                if entry.get("prefsrc"):
                    route["preferred_source"] = entry["prefsrc"]
                if "metric" in entry:
                    route["metric"] = entry["metric"]
                if "weight" in hop:
                    route["weight"] = hop["weight"]
                routes.setdefault(dev, []).append(route)
    return addresses, routes


if "physical_nic_inventory" not in globals():
    from runpy import run_path
    physical_nic_inventory = run_path(str(Path(__file__).with_name("pxe_nics.py")))["physical_nic_inventory"]


def host_interfaces(issues=None):
    addresses, routes = host_layer3(issues if issues is not None else {})
    physical = {p["name"]: p for p in physical_nic_inventory()}
    for path in sorted(Path("/sys/class/net").glob("*")):
        device = path / "device"
        kind = {"1": "ethernet", "32": "infiniband"}.get(read(path / "type"))
        link, cidrs = addresses.get(path.name, ({}, None))
        attrs = link.get("linkinfo", {})
        logical = attrs.get("info_kind")
        if logical in ("bond", "vlan"):
            kind = logical
        elif path.name not in physical:
            continue
        state = read(path / "operstate").casefold()
        state = {"up": "up", "down": "down", "lowerlayerdown": "down"}.get(state, "unknown")
        speed = read(path / "speed")
        row = {"name": path.name, "kind": kind, "oper_state": state}
        if kind == "bond":
            row["members"] = sorted(read(path / "bonding/slaves").split())
        elif kind == "vlan":
            row["vlan_id"] = attrs.get("info_data", {}).get("id", 0)
            row["parent"] = link.get("link", "")
        elif device.is_symlink():
            row.update(physical[path.name])
        if cidrs is not None:
            row["observed_cidrs"] = cidrs
        if routes is not None:
            row["observed_routes"] = routes.get(path.name, [])
        if state == "up" and speed.isdecimal() and 0 < int(speed) <= 10_000_000:
            row["oper_speed_bps"] = int(speed) * 1_000_000
        mac = read(path / "address").lower()
        if kind in ("ethernet", "bond", "vlan") and re.fullmatch(r"[0-9a-f]{2}(?::[0-9a-f]{2}){5}", mac):
            row["mac_address"] = mac
        yield row


def probe(args, timeout=15):
    try:
        result = subprocess.run(args, capture_output=True, text=True, timeout=timeout, errors="replace")
    except (OSError, subprocess.TimeoutExpired) as exc:
        return None, str(exc)[:240]
    if result.returncode:
        return None, (result.stderr.strip() or result.stdout.strip() or f"exit {result.returncode}")[-240:]
    return result.stdout.strip(), ""


def physical_interface(mac):
    if not mac:
        raise ValueError("规划端口尚未绑定网卡 MAC")
    if not hasattr(physical_interface, "inventory"):
        physical_interface.inventory = physical_nic_inventory(neighbors={})
    matches = [port["name"] for port in physical_interface.inventory
               if (port.get("permanent_mac") or "").lower() == mac.lower()]
    if len(matches) != 1:
        raise ValueError("无法以永久 MAC 唯一定位网卡")
    return matches[0]


def align_roce_version(item, apply, rdma_root=Path("/sys/class/infiniband"), cm_root=Path("/sys/kernel/config/rdma_cm")):
    """Plan, port capability and the CM default have distinct evidence."""
    row = dict(setting=item, before="", after="", command="", status="unavailable")
    try:
        wanted = json.loads(item["value"])
        if wanted["version"] != 2:
            raise ValueError("Unsupported planned RoCE version")
        dev = physical_interface(wanted.get("mac"))
        ports = {}
        for entry in rdma_root.glob("*/ports/*/gid_attrs/ndevs/*"):
            if read(entry) != dev:
                continue
            port = entry.parents[2]
            if read(port / "link_layer") != "Ethernet":
                continue
            indices = ports.setdefault(port, [])
            gid = read(port / "gids" / entry.name)
            if read(port / "gid_attrs/types" / entry.name) == "RoCE v2" and gid.strip(":0"):
                indices.append(entry.name)
        if len(ports) != 1:
            raise ValueError("规划网口没有唯一对应的 RDMA 端口")
        port, indices = next(iter(ports.items()))
        if not indices:
            raise ValueError("该端口未读到可用的 RoCEv2 GID")
        hca = port.parents[1].name
        mode = cm_root / hca / "ports" / port.name / "default_roce_mode"
        def observed():
            val = read(mode)
            if not val:
                result, error = probe(["cma_roce_mode", "-d", hca, "-p", port.name])
                if not error:
                    match = re.search(r"RoCE v[12]\b", result)
                    val = match.group() if match else ""
            return val
        row["before"] = row["after"] = observed()
        row["detail"] = f"{dev} · {hca}/{port.name} · RoCEv2 GID " + ", ".join(sorted(indices,key=int)) + " · RDMA CM 默认值；实际业务使用见通信测试"
        if row["before"] not in ("RoCE v2", "RoCE v1", "IB/RoCE v1"):
            return row
        if row["before"] != "RoCE v2":
            change = ["cma_roce_mode", "-d", hca, "-p", port.name, "-m", "2"]
            row["command"] = shlex.join(change)
            if apply:
                _, error = probe(change)
                if error:
                    row.update(status="failed", detail=error)
                    return row
                row["after"] = observed()
        row["status"] = "aligned" if row["after"] == "RoCE v2" else "drift"
    except (ValueError, OSError) as exc:
        row["detail"] = str(exc)
    return row


def align_roce(item, apply):
    desired = json.loads(item["value"])
    row = dict(setting=item, before="", after="", command="", status="unavailable")
    try:
        dev = physical_interface(desired.get("mac"))
        legacy_priority = desired.get("priority")
        priorities = desired.get("priorities", [] if legacy_priority is None else [legacy_priority])
        if not isinstance(priorities, list) or any(type(p) is not int or not 0 <= p <= 7 for p in priorities):
            raise ValueError("主机侧 PFC 优先级必须是 0 到 7 的整数")
        priorities = sorted(set(priorities))
        # 旧版单档同时指定 PFC 和 ECN。多档规划必须独立指定 ECN 的适用级。
        ecn_priority = desired.get("ecn_priority", legacy_priority if "priorities" not in desired else None)
        if "ecn" in desired and (type(ecn_priority) is not int or not 0 <= ecn_priority <= 7):
            raise ValueError("已发布 ECN 意图缺少有效的主机侧适用优先级")
        mark = desired.get("traffic_mark")
        changes = []
        selectors = []
        if mark:
            field, value = mark["field"], mark["value"]
            selectors = [str(value)] if field == "dscp" else [f"{value}nd", f"{value}de"]
        def snapshot():
            state = {}
            if mark:
                field = mark["field"]+"-prio"
                output, error = probe(["dcb", "-N", "app", "show", "dev", dev, field])
                if error:
                    raise ValueError(error)
                entries = re.findall(r"(0x[0-9a-fA-F]+|[0-9]+(?:nd|de)?):([0-7])\b", output)
                table = {}
                for label, prio in entries:
                    key = str(int(label, 16)) if label.startswith("0x") else label
                    table.setdefault(key, []).append(int(prio))
                state[field] = {v: sorted(table.get(v, [])) for v in selectors}
            if priorities:
                value, error = probe(["dcb", "pfc", "show", "dev", dev, "prio-pfc"])
                if error:
                    raise ValueError(error)
                enabled = dict(re.findall(r"\b([0-7]):(on|off)\b", value))
                state["pfc"] = {}
                for priority in priorities:
                    if str(priority) not in enabled:
                        raise ValueError(f"网卡未提供优先级 {priority} 的 PFC 回读")
                    state["pfc"][priority] = enabled[str(priority)]
            if "ecn" in desired:
                for protocol in ("roce_np", "roce_rp"):
                    file = Path("/sys/class/net")/dev/"ecn"/protocol/"enable"/str(ecn_priority)
                    bit = read(file)
                    if bit not in ("0","1"):
                        raise ValueError("网卡未提供 " + protocol + " ECN 回读")
                    state[protocol] = bit
            return state

        def evidence(state):
            if legacy_priority is not None and "priorities" not in desired:
                state = {**state, "pfc": state["pfc"][legacy_priority]}
            return json.dumps(state)

        actual = snapshot()
        row["before"] = evidence(actual)
        want = {}
        if mark:
            field = mark["field"]+"-prio"
            want[field] = {v:[mark["priority"]] for v in selectors}
            if actual[field] != want[field]:
                cmd = ["dcb", "app", "replace", "dev", dev, field] + [f"{v}:{mark['priority']}" for v in selectors]
                changes.append((shlex.join(cmd), lambda c=cmd: probe(c)[1]))
        if priorities:
            want["pfc"] = {priority: "on" for priority in priorities}
            missing = [f"{priority}:on" for priority in priorities if actual["pfc"][priority] != "on"]
            if missing:
                command = ["dcb", "pfc", "set", "dev", dev, "prio-pfc", *missing]
                changes.append((shlex.join(command), lambda: probe(command)[1]))
        if "ecn" in desired:
            bit = "1" if desired["ecn"] else "0"
            for protocol in ("roce_np", "roce_rp"):
                want[protocol] = bit
                if actual[protocol] != bit:
                    path = Path("/sys/class/net")/dev/"ecn"/protocol/"enable"/str(ecn_priority)
                    def set_bit(p=path):
                        p.write_text(bit)
                    changes.append((str(path)+" ← "+bit,set_bit))
        row["command"] = "\n".join(label for label,_ in changes)
        if apply:
            for _, change in changes:
                error = change()
                if error:
                    raise ValueError(error)
        actual = snapshot()
        row.update(after=evidence(actual),status="aligned" if actual==want else "drift",
                   detail="主机网卡运行配置；重启后需要重新核验")
    except (ValueError, OSError) as exc:
        row.update(status="failed" if apply else "unavailable",detail=str(exc)[:300])
    return row


def netplan_physical_definition(config, name, mac):
    """Resolve one NIC without changing a definition shared by other physical NICs."""
    key_for_mac = "kp-" + mac.replace(":", "")
    candidates = []
    for key, definition in (config.get("ethernets") or {}).items():
        attrs = definition or {}
        match = attrs.get("match")
        if match is None:
            if key == name:
                candidates.append(key)
            continue
        wanted_mac = str(match.get("macaddress", "")).lower()
        if wanted_mac and wanted_mac != mac:
            if attrs.get("set-name") == name:
                raise ValueError("Netplan 接口重命名与永久 MAC 不一致：" + name)
            continue
        pattern = match.get("name")
        renamed = attrs.get("set-name") == name
        if pattern and not renamed and not fnmatchcase(name, pattern):
            continue
        drivers = match.get("driver")
        if drivers:
            driver_path = Path("/sys/class/net") / name / "device/driver"
            if not driver_path.is_symlink():
                raise ValueError("无法核对已有 Netplan 驱动匹配：" + key)
            driver = driver_path.resolve().name
            if not any(fnmatchcase(driver, p) for p in ([drivers] if isinstance(drivers, str) else drivers)):
                continue
        if not wanted_mac and (not pattern or any(c in pattern for c in "*?[")):
            raise ValueError("现有 Netplan 规则可匹配多张网卡，不能用作此单口：" + key)
        candidates.append(key)
    if len(candidates) > 1:
        raise ValueError("多个 Netplan 定义匹配同一网卡：" + name)
    if candidates:
        key = candidates[0]
        if key != key_for_mac:
            return key, {}
        existing = (config["ethernets"][key] or {}).get("match") or {}
        if str(existing.get("macaddress", "")).lower() != mac:
            raise ValueError("规划网卡定义标识已被占用：" + key)
        return key, {"match": existing}
    if any(isinstance(section, dict) and key_for_mac in section for section in config.values()):
        raise ValueError("规划网卡定义标识已被占用：" + key_for_mac)
    # Netplan 的 ID 仅用于引用，物理网卡名仍由系统分配，持久绑定以永久 MAC 为准。
    return key_for_mac, {"match": {"macaddress": mac}}


def align_network(item, apply, artifacts=None):
    target = json.loads(item["value"])
    policy = target["policy"]
    members = target["members"]
    row = dict(setting=item, before="", after="", command="", status="unavailable")
    try:
        import yaml
        import tempfile
        if len(members) != target["expected_members"] or not all(m["port_id"] and m["mac"] for m in members):
            raise ValueError("需先确认全部规划端口的物理网卡 MAC 与 Bond 成员")
        current, err = probe(["netplan", "get"])
        if err:
            raise ValueError(err)
        config = yaml.safe_load(current) or {}
        config = config.get("network", config)
        definitions, devices = [], []
        want = {"version": 2, "ethernets": {}}
        for member in members:
            mac = member["mac"].lower()
            name = physical_interface(mac)
            if name in devices:
                raise ValueError("同一网卡不能重复用作两个成员")
            key, ethernet = netplan_physical_definition(config, name, mac)
            devices.append(name)
            definitions.append(key)
            if "mtu" in policy:
                ethernet["mtu"] = policy["mtu"]
            if ethernet:
                want["ethernets"][key] = ethernet
        bond = policy.get("bond_name")
        if bond:
            if not target["planned_bond"] or len(devices)<2:
                raise ValueError("此端接组没有完整的规划 Bond")
            want["bonds"] = {bond: {"interfaces": sorted(definitions), "parameters": {"mode": policy["bond_mode"]}}}
        vlan = policy.get("vlan_id")
        if vlan:
            if len(devices)>1 and not bond:
                raise ValueError("VLAN 需要明确的父接口")
            parents = [name for name, spec in (config.get("vlans") or {}).items()
                       if spec.get("link") == (bond or definitions[0]) and spec.get("id") == vlan]
            if len(parents) > 1:
                raise ValueError("多个 VLAN 接口使用相同的父接口及 VLAN ID")
            tag = parents[0] if parents else f"{bond or devices[0]}.{vlan}"
            if len(tag)>15:
                raise ValueError("VLAN 接口名超过 Linux 限制")
            want["vlans"] = {tag: {"id": vlan, "link": bond or definitions[0]}}
        bindings = policy.get("addresses") or []
        if bindings:
            if target["planned_bond"] and not bond:
                raise ValueError("规划 Bond 的地址必须绑定到已指定的 Bond 接口")
            l3_name = tag if vlan else bond or devices[0]
            if vlan:
                iface = want["vlans"][tag]
            elif bond:
                iface = want["bonds"][bond]
            else:
                iface = want["ethernets"].setdefault(definitions[0], {})
            iface["addresses"] = [str(ipaddress.ip_interface(b["cidr"])) for b in bindings]
            for binding in bindings:
                gateway = binding.get("gateway")
                address = ipaddress.ip_interface(binding["cidr"])
                table = binding.get("route_table")
                if table is not None:
                    iface.setdefault("routing-policy", []).append({
                        "from": binding.get("source_cidr") or f"{address.ip}/{address.max_prefixlen}",
                        "table": table, "priority": binding["rule_priority"],
                    })
                    connected = {"to": str(address.network), "table": table}
                    if address.version == 4:
                        connected["scope"] = "link"
                    iface.setdefault("routes", []).append(connected)
                if gateway:
                    route = {"to": "0.0.0.0/0" if address.version == 4 else "::/0", "via": gateway}
                    if table is not None:
                        route["table"] = table
                    iface.setdefault("routes", []).append(route)
                elif table is not None and target.get("roce_compute"):
                    # A connected-only compute source must not fall through to the management default.
                    iface.setdefault("routes", []).append({
                        "to": "0.0.0.0/0" if address.version == 4 else "::/0",
                        "table": table, "type": "unreachable",
                    })
        if not want["ethernets"]:
            want.pop("ethernets")
        def subset(wanted, actual):
            if isinstance(wanted, dict):
                return isinstance(actual,dict) and all(subset(v,actual.get(k)) for k,v in wanted.items())
            if isinstance(wanted,list):
                return isinstance(actual,list) and all(any(subset(w, a) for a in actual) for w in wanted)
            return wanted == actual
        def observed():
            net, error = probe(["netplan","get"])
            if error:
                raise ValueError(error)
            net = yaml.safe_load(net) or {}
            persisted = subset(want, net.get("network", net))
            runtime = network_configuration()
            actual = {n:read(Path("/sys/class/net")/n/"mtu") for n in devices}
            aligned = all(v == str(policy["mtu"]) for v in actual.values()) if "mtu" in policy else True
            if bond:
                actual["members"] = runtime.get(bond+"/members","")
                actual["mode"] = runtime.get(bond+"/mode","")
                aligned = aligned and actual["members"] == " ".join(sorted(devices)) and actual["mode"] == policy["bond_mode"]
            if vlan:
                actual["vlan"] = runtime.get(tag+"/vlan","")
                actual["parent"] = runtime.get(tag+"/parent","")
                aligned = aligned and actual["vlan"] == str(vlan) and actual["parent"] == (bond or devices[0])
            if bindings:
                raw, error = probe(["ip", "-j", "address", "show", "dev", l3_name])
                assigned = {str(ipaddress.ip_interface(f"{a['local']}/{a['prefixlen']}"))
                            for nic in json.loads(raw or "[]") for a in nic.get("addr_info", [])}
                actual["addresses"] = sorted(assigned)
                aligned = aligned and not error and set(iface["addresses"]) <= assigned
                for binding in bindings:
                    if not binding.get("gateway") and "route_table" not in binding:
                        continue
                    address = ipaddress.ip_interface(binding["cidr"])
                    family = "-4" if address.version == 4 else "-6"
                    table = str(binding.get("route_table", "main"))
                    routes, error = probe(["ip", family, "-j", "route", "show", "table", table])
                    records = json.loads(routes or "[]")
                    aligned = aligned and not error
                    if binding.get("gateway"):
                        aligned = aligned and any(r.get("dst") == "default" and r.get("dev") == l3_name
                                                  and r.get("gateway") == binding["gateway"] for r in records)
                    if "route_table" in binding:
                        aligned = aligned and any(r.get("dst") in (str(address.network), str(address.network.network_address) if address.network.prefixlen == address.max_prefixlen else str(address.network))
                                                  and r.get("dev") == l3_name for r in records)
                        if target.get("roce_compute") and not binding.get("gateway"):
                            aligned = aligned and any(r.get("dst") == "default" and r.get("type") == "unreachable" for r in records)
                    if "route_table" in binding:
                        src = ipaddress.ip_network(binding.get("source_cidr") or f"{address.ip}/{address.max_prefixlen}")
                        rules, error = probe(["ip", family, "-N", "-j", "rule", "show"])
                        aligned = aligned and not error and any(
                            str(r.get("table")) == table and r.get("priority") == binding["rule_priority"]
                            and r.get("src","").split("/")[0] == str(src.network_address)
                            and int(r.get("srclen", r.get("src","").partition("/")[2] or address.max_prefixlen)) == src.prefixlen
                            for r in json.loads(rules or "[]"))
                        probe_ip = binding.get("gateway")
                        if not probe_ip:
                            # 纯直连网络也要核对策略是否选中了正确的表。route get 不发送报文。
                            probe_ip = next((str(peer) for peer in islice(address.network.hosts(), 2)
                                             if peer != address.ip), None)
                        destinations = [probe_ip] if probe_ip else []
                        for pair in target.get("route_probes", []):
                            if pair["source"] == str(address.ip) and pair["destination"] not in destinations:
                                destinations.append(pair["destination"])
                        for probe_ip in destinations:
                            lookup, error = probe(["ip", family, "-N", "-j", "route", "get",
                                                   "fibmatch", probe_ip, "from", str(address.ip)])
                            selected = (json.loads(lookup or "[]") or [{}])[0]
                            next_hop = binding.get("gateway") if ipaddress.ip_address(probe_ip) not in address.network else None
                            matches = (not error and str(selected.get("table")) == table and selected.get("dev") == l3_name
                                       and "linkdown" not in selected.get("flags", [])
                                       and selected.get("gateway") == next_hop)
                            actual.setdefault("source_routes", []).append({
                                "source": str(address.ip), "destination": probe_ip,
                                "table": selected.get("table", "main"), "interface": selected.get("dev"),
                                "gateway": selected.get("gateway"), "matches": matches,
                            })
                            aligned = aligned and matches
            actual["persistent"] = persisted
            return aligned and persisted, json.dumps(actual,ensure_ascii=False)
        correct, row["before"] = observed()
        row["after"] = row["before"]
        dest = Path("/etc/netplan") / ("99-keel-" + item["name"] + ".yaml")
        body = yaml.safe_dump({"network":want},sort_keys=True)
        if artifacts is not None:
            artifacts.append((dest,body,devices))
        row["command"] = str(dest) + "\n" + body + "\nnetplan generate && netplan apply"
        if apply and not correct:
            previous = dest.read_bytes() if dest.exists() else None
            with tempfile.NamedTemporaryFile(dir=dest.parent,delete=False) as f:
                f.write(body.encode())
            os.replace(f.name,dest)
            try:
                for action in ("generate","apply"):
                    _,error = probe(["netplan",action],60)
                    if error:
                        raise ValueError(error)
                correct,row["after"] = observed()
                if not correct:
                    raise ValueError("网络回采仍与目标不同")
            except (ValueError,OSError) as exc:
                if previous is None:
                    dest.unlink(missing_ok=True)
                else:
                    dest.write_bytes(previous)
                _,rollback_error = probe(["netplan","apply"],60)
                _,row["after"] = observed()
                raise ValueError(str(exc) + ("; rollback: " + rollback_error if rollback_error else "; prior configuration restored"))
        row["status"] = "aligned" if correct else "drift"
    except (ImportError,ValueError,OSError) as exc:
        row.update(status="failed" if apply else "unavailable",detail=str(exc)[:300])
    return row


def alignment_settings(request, identity):
    if not request.get("settings"):
        return []
    if not identity or identity.casefold() != request.get("serial", "").strip().casefold():
        raise ValueError("SSH target serial differs from the installed device")
    results = []
    for item in request["settings"]:
        kind, name, value = item["kind"], item["name"], item["value"]
        allowed = request["mode"] == "apply" and item in (request.get("apply") or [])
        if kind == "host_roce_version":
            results.append(align_roce_version(item, allowed))
            continue
        if kind == "host_roce":
            results.append(align_roce(item, allowed))
            continue
        if kind == "host_network":
            results.append(align_network(item, allowed))
            continue
        if kind == "timezone":
            inspect = ["timedatectl", "show", "-p", "Timezone", "--value"]
            change = ["timedatectl", "set-timezone", value]
        elif kind == "service_state":
            inspect = ["systemctl","show","--property=ActiveState","--value",name]
            change = ["systemctl", "start" if value=="active" else "stop",name]
        elif kind in {"driver_package", "software_package"}:
            inspect = ["dpkg-query", "-W", "-f=" + "${db:Status-Abbrev} " + "${Version}", name]
            change = ["apt-get", "-y", "--no-remove", "install", name + "=" + value]
        else:
            raise ValueError("Unsupported alignment setting")
        package = kind.endswith("_package")
        def observe():
            current, error = probe(inspect)
            if package:
                if current is None and "no packages found matching" in error.lower():
                    return "(absent)", ""
                if current is not None:
                    return (current[3:].strip() if current.startswith("ii ") else "(absent)"), ""
            return current, error
        before, error = observe()
        after = before
        if request["mode"] and before is not None and before != value and package:
            _, error = probe(["apt-get", "--simulate", "--no-remove", "install", name + "=" + value], 60)
        if not error and before != value and allowed:
            _, error = probe(change, 300)
            after, read_error = observe()
            error = error or read_error
        status = "aligned" if after == value else "drift"
        if error:
            status = "failed" if request["mode"] == "apply" else "unavailable"
        results.append({"setting": item, "before": before or "", "after": after or "",
                        "command": shlex.join(change), "status": status, "detail": error})
    return results


def network_configuration():
    network = {}
    for dev in sorted(Path("/sys/class/net").glob("*")):
        if (dev / "bonding").is_dir():
            network[dev.name + "/members"] = " ".join(sorted(read(dev / "bonding/slaves").split()))
            network[dev.name + "/mode"] = read(dev / "bonding/mode").split(" ")[0]
    for line in read("/proc/net/vlan/config").splitlines()[2:]:
        fields = [field.strip() for field in line.split("|")]
        if len(fields) == 3 and fields[1].isdigit():
            network[fields[0] + "/vlan"] = fields[1]
            network[fields[0] + "/parent"] = fields[2]
    return network


def collect_versions():
    issues = {}
    versions = {"os": os_release(), "kernel": platform.release(), "bios": read("/sys/class/dmi/id/bios_version")}
    for name, args in {
        "ofed": ("ofed_info", "-s"),
        "doca": ("dpkg-query", "-W", "-f=${Version}", "doca-runtime"),
        **{k: ("dpkg-query", "-W", "-f=" + "${Version}",pkg) for k,pkg in (("dcgm","datacenter-gpu-manager"),("container_runtime","containerd"),("container_toolkit","nvidia-container-toolkit"),("ucx","libucx0"),("mpi","openmpi-bin"),("nvme_cli","nvme-cli"),("multipath_tools","multipath-tools"),("nfs_client","nfs-common"),("chrony","chrony"),("lldpd","lldpd"),("iproute2","iproute2"))},
        "nccl": ("dpkg-query", "-W", "-f=${Version}", "libnccl2"),
    }.items():
        value, issue = probe(args)
        if issue:
            if "no packages found matching" not in issue.lower():
                issues[name] = issue
        elif value:
            versions[name] = value[:512]

    nvcc = command("nvcc", "--version")
    toolkit = re.search(r"\bV([0-9.]+)", nvcc)
    if toolkit:
        versions["cuda_toolkit"] = toolkit[1]
    cuda = re.search(r"release ([0-9.]+)", nvcc)
    if cuda:
        versions["cuda"] = cuda[1]

    labels, slots = pci_labels(), pci_slots()
    gpus, drivers, gpu_state = gpu_inventory(labels, slots)
    if gpus:
        _, issue = probe(["dcgmi", "discovery", "-l"])
        if issue:
            issues["dcgm_discovery"] = issue
    if len(drivers) == 1:
        versions["gpu_driver"] = drivers.pop()
    if gpu_state in {"observed", "empty"}:
        versions["gpu_count"] = str(len(gpus))

    return versions, issues, gpus, gpu_state


def main():
    request = json.loads(os.environ.get("KEEL_TARGET_INPUT") or "{}")
    alignment = alignment_settings(request, read("/sys/class/dmi/id/product_serial"))
    versions, issues, gpus, gpu_state = collect_versions()

    labels, slots = pci_labels(), pci_slots()
    inventory = chain(cpu_inventory(), dimm_inventory(), pci_inventory(labels, slots), drive_inventory(), power_supply_inventory())
    result = {
        "boot_id": read("/proc/sys/kernel/random/boot_id"),
        "serial_number": read("/sys/class/dmi/id/product_serial")[:160],
        "manufacturer": read("/sys/class/dmi/id/sys_vendor")[:160],
        "software": {key: value for key, value in versions.items() if value},
        "gpu": gpus,
        "gpu_inventory_state": gpu_state,
        "alignment": alignment,
        "host_network": network_configuration(),
        "probe_issues": issues,
        "hardware": [],
        "interfaces": [],
    }
    payload = {"schema_version": "provision.baseline.v1", "data": result}
    # Leave room under Flows' 64 KiB structured result limit. Retain GPU
    # identities when optional labels have to be dropped.
    if len(json.dumps(payload, separators=(",", ":"))) > 60_000:
        for gpu in gpus:
            gpu.pop("name", None)
            gpu.pop("slot", None)
        result["hardware_truncated"] = True
    for interface in host_interfaces(issues):
        result["interfaces"].append(interface)
        if len(result["interfaces"]) > min(64, 186 - len(gpus)) or len(json.dumps(payload, separators=(",", ":"))) > 60_000:
            result["interfaces"].pop()
            issues["network.truncated"] = "Interface capture exceeds the structured evidence budget"
            result["hardware_truncated"] = True
            break
    for component in inventory:
        result["hardware"].append(component)
        if len(result["hardware"]) > min(176, 186 - len(gpus) - len(result["interfaces"])) or len(json.dumps(payload, separators=(",", ":"))) > 60_000:
            result["hardware"].pop()
            result["hardware_truncated"] = True
            break
    volumes = discovered_data_volumes()
    if volumes is not None:
        result["discovered_volumes"] = volumes
        if len(json.dumps(payload, separators=(",", ":"))) > 60_000:
            # 部分清单不能用来判定某盘唯一匹配。
            del result["discovered_volumes"]
    print("KEEL_RESULT_JSON=" + json.dumps(payload, separators=(",", ":")))


if __name__ == "__main__":
    main()
