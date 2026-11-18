"""Read system and accelerator facts on an authenticated installed node."""
import csv
import json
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
    except (OSError, subprocess.SubprocessError):
        return ""


def os_release():
    fields = {}
    for line in read("/etc/os-release").splitlines():
        key, sep, value = line.partition("=")
        if sep:
            fields[key] = value.strip('"')
    return " ".join(filter(None, [fields.get("ID"), fields.get("VERSION_ID")]))


versions = {"os": os_release(), "kernel": platform.release(), "bios": read("/sys/class/dmi/id/bios_version")}
for name, args in {
    "ofed": ("ofed_info", "-s"),
    "doca": ("dpkg-query", "-W", "-f=${Version}", "doca-runtime"),
    "nccl": ("dpkg-query", "-W", "-f=${Version}", "libnccl2"),
}.items():
    versions[name] = command(*args)

cuda = re.search(r"release ([0-9.]+)", command("nvcc", "--version"))
if cuda:
    versions["cuda"] = cuda.group(1)

gpus = []
drivers = set()
for row in csv.reader(command(
    "nvidia-smi",
    "--query-gpu=uuid,pci.bus_id,name,driver_version",
    "--format=csv,noheader,nounits",
).splitlines(), skipinitialspace=True):
    if len(row) != 4 or not row[0].startswith("GPU-"):
        continue
    # NVIDIA CLI may print the PCI segment as eight hex digits.
    bdf = re.sub(r"^0000(?=[0-9a-fA-F]{4}:)", "", row[1].strip())
    gpus.append({"uuid": row[0].strip(), "pci_bdf": bdf, "name": row[2].strip()})
    drivers.add(row[3].strip())
if len(drivers) == 1:
    versions["gpu_driver"] = drivers.pop()
if gpus:
    versions["gpu_count"] = str(len(gpus))

result = {
    "boot_id": read("/proc/sys/kernel/random/boot_id"),
    "serial_number": read("/sys/class/dmi/id/product_serial"),
    "manufacturer": read("/sys/class/dmi/id/sys_vendor"),
    "software": {key: value for key, value in versions.items() if value},
    "gpu": gpus,
}
print("KEEL_RESULT_JSON=" + json.dumps({"schema_version": "provision.baseline.v1", "data": result}, separators=(",", ":")))
