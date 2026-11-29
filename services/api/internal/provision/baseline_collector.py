"""Read system and accelerator facts on an authenticated installed node."""
import csv
import json
from itertools import chain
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


def host_interfaces():
    for path in sorted(Path("/sys/class/net").glob("*")):
        device = path / "device"
        kind = {"1": "ethernet", "32": "infiniband"}.get(read(path / "type"))
        # A bridge, veth, VLAN, bond or SR-IOV VF is not a host's physical adapter interface.
        if not kind or not device.is_symlink() or (device / "physfn").is_symlink():
            continue
        state = read(path / "operstate").casefold()
        state = {"up": "up", "down": "down", "lowerlayerdown": "down"}.get(state, "unknown")
        speed = read(path / "speed")
        row = {"name": path.name, "kind": kind, "oper_state": state}
        if state == "up" and speed.isdecimal() and 0 < int(speed) <= 10_000_000:
            row["oper_speed_bps"] = int(speed) * 1_000_000
        mac = read(path / "address").lower()
        if kind == "ethernet" and re.fullmatch(r"[0-9a-f]{2}(?::[0-9a-f]{2}){5}", mac):
            row["mac_address"] = mac
        yield row


def main():
    versions = {"os": os_release(), "kernel": platform.release(), "bios": read("/sys/class/dmi/id/bios_version")}
    for name, args in {
        "ofed": ("ofed_info", "-s"),
        "doca": ("dpkg-query", "-W", "-f=${Version}", "doca-runtime"),
        "nccl": ("dpkg-query", "-W", "-f=${Version}", "libnccl2"),
    }.items():
        versions[name] = command(*args)[:512]

    cuda = re.search(r"release ([0-9.]+)", command("nvcc", "--version"))
    if cuda:
        versions["cuda"] = cuda[1]

    labels, slots = pci_labels(), pci_slots()
    gpus, drivers, gpu_state = gpu_inventory(labels, slots)
    if len(drivers) == 1:
        versions["gpu_driver"] = drivers.pop()
    if gpu_state in {"observed", "empty"}:
        versions["gpu_count"] = str(len(gpus))

    inventory = chain(cpu_inventory(), dimm_inventory(), pci_inventory(labels, slots), drive_inventory(), power_supply_inventory())
    result = {
        "boot_id": read("/proc/sys/kernel/random/boot_id"),
        "serial_number": read("/sys/class/dmi/id/product_serial")[:160],
        "manufacturer": read("/sys/class/dmi/id/sys_vendor")[:160],
        "software": {key: value for key, value in versions.items() if value},
        "gpu": gpus,
        "gpu_inventory_state": gpu_state,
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
    for interface in host_interfaces():
        result["interfaces"].append(interface)
        if len(result["interfaces"]) > min(64, 186 - len(gpus)) or len(json.dumps(payload, separators=(",", ":"))) > 60_000:
            result["interfaces"].pop()
            result["hardware_truncated"] = True
            break
    for component in inventory:
        result["hardware"].append(component)
        if len(result["hardware"]) > min(176, 186 - len(gpus) - len(result["interfaces"])) or len(json.dumps(payload, separators=(",", ":"))) > 60_000:
            result["hardware"].pop()
            result["hardware_truncated"] = True
            break
    print("KEEL_RESULT_JSON=" + json.dumps(payload, separators=(",", ":")))


if __name__ == "__main__":
    main()
