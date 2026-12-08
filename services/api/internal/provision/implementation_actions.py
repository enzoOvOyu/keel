"""Ubuntu implementation actions. Preview and post-reboot verification never change host state."""

import hashlib
import shlex
import tempfile
from functools import cache


def execute_argv(args, timeout=240):
    proc = subprocess.run(args, text=True, capture_output=True, timeout=timeout)
    if proc.returncode:
        raise ValueError((proc.stderr or proc.stdout or args[0])[-800:])
    return proc.stdout.strip()


def atomic_config(path, body, mode=0o644):
    path = Path(path)
    path.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as stream:
        try:
            os.fchmod(stream.fileno(), mode)
            stream.write(body.encode())
            stream.flush()
            os.fsync(stream.fileno())
            os.replace(stream.name, path)
        finally:
            Path(stream.name).unlink(missing_ok=True)


def action_result(ok, value):
    return {"status": "aligned" if ok else "drift", "readback": str(value)}


# keel:scope network
ROCE_STARTUP = """
if __name__ == "__main__":
    import sys
    import time
    item = json.loads(Path(sys.argv[1]).read_text())
    align = align_roce_version if item["kind"] == "host_roce_version" else align_roce
    for attempt in range(20):
        result = align(item, True)
        if result["status"] == "aligned":
            break
        if attempt == 19:
            sys.exit(result.get("detail") or result["status"])
        time.sleep(2)
"""


def persistent_roce(item, apply):
    port = str(UUID(item["name"]))
    align = align_roce_version if item["kind"] == "host_roce_version" else align_roce
    current = align(item, apply)
    if current["status"] not in ("aligned", "drift"):
        raise ValueError(current.get("detail") or current["status"])

    root = Path("/var/lib/keel/provision/roce")
    support = KEEL_HOST_ADAPTER + ROCE_STARTUP
    script = root / (hashlib.sha256(support.encode()).hexdigest() + ".py")
    name = "keel-" + item["kind"].replace("_", "-") + "-" + port
    policy = root / (name + ".json")
    unit = Path("/etc/systemd/system") / (name + ".service")
    body = (
        "[Unit]\nDescription=Apply approved RoCE settings for " + port
        + "\nAfter=network-online.target\nWants=network-online.target\n"
        + "[Service]\nType=oneshot\nTimeoutStartSec=180\nExecStart=/usr/bin/python3 -I "
        + str(script) + " " + str(policy) + "\n[Install]\nWantedBy=multi-user.target\n"
    )
    files = [(script, support), (policy, json.dumps(item, sort_keys=True)), (unit, body)]
    changed = [(path, value) for path, value in files if not path.is_file() or path.read_text() != value]
    enabled = probe(["systemctl", "is-enabled", unit.name])[0] == "enabled"
    if apply and current["status"] == "aligned" and (changed or not enabled):
        for path, value in changed:
            atomic_config(path, value)
        if any(path == unit for path, _ in changed):
            execute_argv(["systemctl", "daemon-reload"])
        if not enabled:
            execute_argv(["systemctl", "enable", unit.name])
        enabled = execute_argv(["systemctl", "is-enabled", unit.name]) == "enabled"
        changed = []
    return action_result(current["status"] == "aligned" and not changed and enabled, current["after"])


# keel:scope os
def approved_packages(rows, apply):
    osinfo = platform.freedesktop_os_release()
    arch = execute_argv(["dpkg", "--print-architecture"])
    actual = {}
    wanted = []
    for row in rows:
        name, version = row["name"], row["version"]
        if (
            osinfo.get("ID") != "ubuntu"
            or row["suite"] != osinfo.get("VERSION_CODENAME")
            or row["architecture"] != arch
        ):
            raise ValueError(
                f"{name}: package suite/architecture differs from the installed OS"
            )
        val, _ = probe(
            ["dpkg-query", "-W", "-f=" + r"${db:Status-Abbrev} ${Version}", name]
        )
        actual[name] = (val or "").strip()
        if actual[name] != "ii  " + version and actual[name].split() != ["ii", version]:
            wanted.append(row)
    if apply and wanted:
        reboot_marker = Path("/run/reboot-required")
        reboot_before = reboot_marker.stat().st_mtime_ns if reboot_marker.is_file() else None
        # 下载后独立验证批准时的签名索引摘要，才将本地 .deb 交给 APT 处理依赖。
        with tempfile.TemporaryDirectory(prefix="keel-apt-") as path:
            paths = []
            apt = ["apt-get"]
            mirror = wanted[0].get("mirror")
            if mirror:
                suite = wanted[0]["suite"]
                lists = Path(path) / "lists"
                lists.mkdir()
                (lists / "partial").mkdir()
                sources = Path(path) / "sources.list"
                sources.write_text(
                    "".join(
                        f"deb [arch={arch} signed-by=/usr/share/keyrings/ubuntu-archive-keyring.gpg] {mirror} {pocket} main restricted universe multiverse\n"
                        for pocket in (suite, suite + "-updates", suite + "-security")
                    )
                )
                apt.extend(
                    [
                        "-o",
                        "Dir::Etc::sourcelist=" + str(sources),
                        "-o",
                        "Dir::Etc::sourceparts=-",
                        "-o",
                        "Dir::State::lists=" + str(lists),
                        "-o",
                        "Acquire::Languages=none",
                    ]
                )
                execute_argv([*apt, "update"], 900)
            for row in wanted:
                dest = Path(path) / (row["name"] + ".deb")
                if row.get("url"):
                    import urllib.request

                    with (
                        urllib.request.urlopen(row["url"], timeout=90) as src,
                        dest.open("wb") as out,
                    ):
                        import shutil

                        shutil.copyfileobj(src, out)
                else:
                    pkgdir = Path(path) / row["name"]
                    pkgdir.mkdir()
                    subprocess.run(
                        ["apt-get", "download", row["name"] + "=" + row["version"]],
                        cwd=pkgdir,
                        check=True,
                        timeout=300,
                        capture_output=True,
                    )
                    files = list(pkgdir.glob("*.deb"))
                    if len(files) != 1:
                        raise ValueError("APT returned no unique package")
                    files[0].replace(dest)
                with dest.open("rb") as f:
                    if hashlib.file_digest(f, "sha256").hexdigest() != row["sha256"]:
                        raise ValueError("Package digest changed: " + row["name"])
                paths.append(str(dest))
            cmd = [*apt, "-y", "--no-remove", "install", *paths]
            execute_argv([cmd[0], "--simulate", *cmd[1:]])
            execute_argv(cmd, 1800)
        result = approved_packages(rows, False)
        reboot_after = reboot_marker.stat().st_mtime_ns if reboot_marker.is_file() else None
        result["reboot_required"] = (
            (reboot_after is not None and reboot_after != reboot_before)
            or any(
                row["name"].startswith(("linux-image-", "linux-modules-", "nvidia-driver-", "nvidia-dkms-", "nvidia-open", "nvidia-kernel-"))
                for row in wanted
            )
        )
        return result
    return action_result(not wanted, json.dumps(actual))


# keel:scope os,post
def policy_file(path, body, command, observe, apply):
    same = Path(path).is_file() and Path(path).read_text() == body
    actual, ok = observe()
    if apply and (not same or not ok):
        atomic_config(path, body)
        execute_argv(command)
        actual, ok = observe()
        same = Path(path).read_text() == body
    return action_result(same and ok, actual)


# keel:scope post
def startup_action(mode, commands, apply):
    script = Path("/usr/local/lib/keel/site-startup.sh")
    unit = Path("/etc/systemd/system/keel-site-startup.service")
    dropin = Path("/etc/systemd/system/rc-local.service.d/80-keel.conf")
    rc = Path("/etc/rc.local")
    body = "#!/bin/sh\n" + commands.rstrip() + "\n"
    service = ("[Unit]\nDescription=Keel site startup\nAfter=network-online.target remote-fs.target\n"
               "Wants=network-online.target\n[Service]\nType=oneshot\nExecStart=/bin/sh " + str(script)
               + "\n[Install]\nWantedBy=multi-user.target\n")
    wanted = {} if mode == "disabled" else {script: body}
    if mode == "systemd":
        wanted[unit] = service
    elif mode == "rc_local":
        wanted[dropin] = "[Service]\nExecStartPost=/bin/sh " + str(script) + "\n"
        if rc.exists() and not os.access(rc, os.X_OK):
            raise ValueError("Existing /etc/rc.local is not executable")
    active = unit.name if mode == "systemd" else "rc-local.service"
    files = (script, unit, dropin)
    if apply:
        if mode != "disabled":
            syntax = subprocess.run(["/bin/sh", "-n"], input=commands, text=True, capture_output=True)
            if syntax.returncode:
                raise ValueError(syntax.stderr)
        if unit.exists() and unit not in wanted:
            execute_argv(["systemctl", "disable", unit.name])
        for path in files:
            if path in wanted:
                atomic_config(path, wanted[path], 0o700 if path == script else 0o644)
            else:
                path.unlink(missing_ok=True)
        if mode == "rc_local" and not rc.exists():
            atomic_config(rc, "#!/bin/sh\nexit 0\n", 0o755)
        execute_argv(["systemctl", "daemon-reload"])
        if mode == "systemd":
            execute_argv(["systemctl", "enable", unit.name])
        if mode == "rc_local":
            execute_argv(["systemctl", "add-wants", "multi-user.target", active])
    ok = all(path.is_file() and path.read_text() == wanted[path] if path in wanted else not path.exists() for path in files)
    if mode != "disabled":
        enabled, _ = probe(["systemctl", "is-enabled", active])
        ok = ok and (enabled or "").strip() in {"enabled", "static"} and (mode != "rc_local" or os.access(rc, os.X_OK))
    return action_result(ok, "Removed" if mode == "disabled" and ok else ("Registered for next boot" if ok else "Startup configuration differs"))


# keel:scope disk
def blank_data_device(device):
    if not Path(device).is_block_device():
        raise ValueError("Stable device not present: " + device)
    tree = json.loads(execute_argv([
        "lsblk", "--json", "--paths", "--output", "NAME,TYPE,MOUNTPOINTS", device,
    ]))["blockdevices"]
    if (
        len(tree) != 1
        or tree[0].get("children")
        or any(tree[0].get("mountpoints") or [])
        or any((Path("/sys/class/block") / Path(device).name / "holders").glob("*"))
    ):
        raise ValueError("Selected device has partitions, holders or active mounts: " + device)
    if json.loads(execute_argv(["wipefs", "--no-act", "--json", device])).get("signatures"):
        raise ValueError("Selected device contains a storage signature: " + device)


def assembled_volume(layout, apply):
    name = "keel-" + layout["name"]
    members = {os.path.realpath(path) for path in layout["members"]}
    if len(members) != len(layout["members"]):
        raise ValueError("Layout members resolve to the same block device")
    raid = layout["kind"] == "raid1"
    source = "/dev/md/" + name if raid else "/dev/" + name + "/data"
    if not Path(source).is_block_device():
        if not apply:
            return None
        if not raid:
            group, err = probe(["vgs", "--noheadings", "-o", "vg_name", name])
            if not err and group.strip() == name:
                actual = lvm_members(name)
                if actual != members:
                    raise ValueError("Existing volume group has different members")
            else:
                for device in sorted(members):
                    blank_data_device(device)
                execute_argv(["vgcreate", name, *sorted(members)], 120)
            execute_argv(["lvcreate", "-l", "100%FREE", "-n", "data", name], 120)
        else:
            for device in sorted(members):
                blank_data_device(device)
            execute_argv([
                "mdadm", "--create", source, "--run", "--level=1",
                "--raid-devices=2", "--name=" + name, *sorted(members),
            ], 120)
        execute_argv(["udevadm", "settle"], 30)
    if raid:
        device = Path(os.path.realpath(source)).name
        sysblock = Path("/sys/class/block") / device
        actual = {"/dev/" + item.name for item in (sysblock / "slaves").glob("*")}
        if read(sysblock / "md/level") != "raid1" or read(sysblock / "md/degraded") != "0":
            raise ValueError("RAID device is missing members or has a different level")
    else:
        actual = lvm_members(name)
    if actual != members:
        raise ValueError("Assembled volume members differ from the approved devices")
    return source


def lvm_members(name):
    rows = execute_argv(["pvs", "--noheadings", "-o", "pv_name", "--select", "vg_name=" + name])
    return {os.path.realpath(line.strip()) for line in rows.splitlines() if line.strip()}


def volume_action(spec, apply):
    source, mount, fstype = spec["source"], spec["mount_point"], spec["filesystem"]
    if spec.get("layout"):
        source = assembled_volume(spec["layout"], apply)
        if not source:
            return dict(action_result(False, "Approved volume layout is not assembled"), initialization_pending=True)
    opts = spec.get("options") or ["defaults"]
    remote = fstype == "nfs4"
    unit = execute_argv(["systemd-escape", "--path", "--suffix=mount", mount])
    unit_path = Path("/etc/systemd/system") / unit
    if unit_path.exists() and not unit_path.read_text().startswith(
        "# Keel Provision\n"
    ):
        raise ValueError(
            "Existing mount unit belongs to another configuration: " + unit
        )
    if not remote:
        device = (
            execute_argv(["findfs", source])
            if source.startswith("UUID=")
            else os.path.realpath(source)
        )
        if not Path(device).is_block_device():
            raise ValueError("Stable volume not present: " + source)
        if source.startswith("/dev/disk/by-id/dm-uuid-mpath-"):
            wwid = source.removeprefix("/dev/disk/by-id/dm-uuid-mpath-")
            sysblock = Path("/sys/class/block") / Path(device).name
            count = sum(1 for path in (sysblock / "slaves").glob("*") if read(path / "device/state") == "running")
            if read(sysblock / "dm/uuid") != "mpath-" + wwid or count < spec.get("multipath_min_paths", 1):
                raise ValueError(f"Multipath WWID or path count differs: {wwid}, {count} running paths")
        ftype, _ = probe(["blkid", "-o", "value", "-s", "TYPE", device])
        ftype = (ftype or "").strip()
        if ftype and ftype != fstype:
            raise ValueError("Existing filesystem differs: " + ftype)
        if not ftype and spec["mode"] != "create":
            raise ValueError("No existing filesystem at " + source)
        if not ftype and not apply:
            return dict(action_result(False, "Approved volume is not formatted"), initialization_pending=True)
        if not ftype and apply:
            blank_data_device(device)
            execute_argv(["mkfs." + fstype, device], 900)
            ftype = execute_argv(["blkid", "-o", "value", "-s", "TYPE", device])
        if ftype:
            source = "UUID=" + execute_argv(
                ["blkid", "-o", "value", "-s", "UUID", device]
            )

    def observed():
        result, err = probe(
            ["findmnt", "--json", "--mountpoint", mount, "-o", "SOURCE,FSTYPE,OPTIONS"]
        )
        rec = json.loads(result)["filesystems"][0] if result and not err else {}
        present = rec.get("source", "")
        matches = (
            present == source
            if remote
            else bool(present) and os.path.realpath(present) == device
        )
        flags = set(rec.get("options", "").split(","))
        applicable = set(opts) - {"defaults", "_netdev", "nofail"}
        return rec, matches and rec.get("fstype") == fstype and applicable <= flags

    current, ok = observed()
    if current and not ok:
        raise ValueError(
            "Mount point already uses another source, filesystem or options: " + mount
        )
    # 已有 fstab 由其所有者维护。目标一致即可原样采用。
    if ok and not unit_path.exists():
        entry, err = probe(
            [
                "findmnt",
                "--fstab",
                "--evaluate",
                "--mountpoint",
                mount,
                "-n",
                "-o",
                "SOURCE,FSTYPE",
            ]
        )
        if (
            not err
            and entry
            and entry.split()[:2] == [source if remote else device, fstype]
        ):
            return action_result(True, current)
    body = f"# Keel Provision\n[Unit]\nDescription=Keel data mount\n[Mount]\nWhat={source}\nWhere={mount}\nType={fstype}\nOptions={','.join(opts)}\n[Install]\nWantedBy={'remote-fs.target' if remote else 'local-fs.target'}\n"
    enabled, _ = probe(["systemctl", "is-enabled", unit])
    persistent = (
        unit_path.exists() and unit_path.read_text() == body and enabled == "enabled"
    )
    if apply and not (persistent and ok):
        if Path(mount).is_symlink() or os.path.realpath(mount) != mount:
            raise ValueError("Mount path resolves elsewhere")
        Path(mount).mkdir(parents=True, exist_ok=True)
        if not current and any(Path(mount).iterdir()):
            raise ValueError("Mount point contains files")
        atomic_config(unit_path, body)
        execute_argv(["systemctl", "daemon-reload"])
        execute_argv(["systemctl", "enable", "--now", unit])
        return volume_action(spec, False)
    return action_result(persistent and ok, current)


# keel:scope network
def changes_ssh_path(item, artifact, before, parents, route, local):
    _, _, devices = artifact
    if parents.isdisjoint(devices):
        return False
    wanted = json.loads(item["value"])["policy"]
    if "mtu" in wanted and any(before.get(d) != str(wanted["mtu"]) for d in parents.intersection(devices)):
        return True
    bond = wanted.get("bond_name")
    if bond and (before.get("members") != " ".join(sorted(devices)) or before.get("mode") != wanted["bond_mode"]):
        return True
    logical = bond or devices[0]
    if wanted.get("vlan_id"):
        # A separate tagged network can share a physical management interface.
        import yaml
        logical = next(iter(yaml.safe_load(artifact[1])["network"]["vlans"]))
    bindings = wanted.get("addresses") or []
    if logical != route["dev"] or not bindings:
        return False
    if not any(str(ipaddress.ip_interface(b["cidr"]).ip) == local for b in bindings):
        return True
    return any(b.get("gateway") and "route_table" not in b and route.get("gateway")
               and ipaddress.ip_interface(b["cidr"]).version == ipaddress.ip_address(local).version
               and b["gateway"] != route["gateway"] for b in bindings)



def schedule_network_trial(trial, candidate, artifacts):
    prior = {str(path): path.read_text() if path.exists() else None for path, _, _ in artifacts}
    next_config = {str(path): body for path, body, _ in artifacts}
    unit = "keel-net-" + hashlib.sha256(str(trial).encode()).hexdigest()[:16]
    if trial.exists():
        previous = json.loads(trial.read_text())
        if not Path(previous["rolled_back"]).exists():
            raise ValueError("The previous management trial is still active")
        Path(previous["rolled_back"]).unlink()
    marker = str(trial.with_suffix(".rolled-back"))
    done = str(trial.with_suffix(".confirmed"))
    atomic_config(trial, json.dumps(dict(prior=prior, next=next_config, unit=unit,
                                        rolled_back=marker, confirmed=done)), 0o600)
    program = """import json, os, pathlib, subprocess, sys
trial = json.loads(pathlib.Path(sys.argv[1]).read_text())
mode = sys.argv[2]
if pathlib.Path(trial['confirmed']).exists() or pathlib.Path(trial['rolled_back']).exists():
    sys.exit(0)
for name, content in trial[mode].items():
    path = pathlib.Path(name)
    if content is None:
        path.unlink(missing_ok=True)
    else:
        tmp = path.with_suffix('.keel-tmp')
        fd = os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
        with os.fdopen(fd, 'w') as stream:
            stream.write(content)
        tmp.replace(path)
subprocess.run(['netplan', 'generate'], check=True, timeout=45)
subprocess.run(['netplan', 'apply'], check=True, timeout=60)
if mode == 'prior':
    pathlib.Path(trial['rolled_back']).touch()
"""
    def schedule(suffix, delay, mode):
        execute_argv([
            "systemd-run", "--collect", "--unit", unit + suffix, "--on-active=" + delay,
            "--timer-property=AccuracySec=1s", "flock", "/run/lock/keel-provision-implementation.lock",
            "python3", "-c", program, str(trial), mode,
        ], 20)
    schedule("-rollback", "5min", "prior")
    schedule("-apply", "3s", "next")
    return {"status": "cutover_pending", "candidate": candidate,
            "readback": "New SSH address: " + candidate + " · rollback timer armed"}


def apply_network_group(items, apply, trial=None, candidate=""):
    artifacts = []
    rows = [align_network(x, False, artifacts=artifacts) for x in items]
    if any(r["status"] == "unavailable" for r in rows):
        raise ValueError(
            "; ".join(r.get("detail", "") for r in rows if r["status"] == "unavailable")
        )
    if all(r["status"] == "aligned" for r in rows) or not apply:
        return action_result(
            all(r["status"] == "aligned" for r in rows),
            json.dumps([r["after"] for r in rows]),
        )
    changes = [(item, row, artifact) for item, row, artifact in zip(items, rows, artifacts)
               if row["status"] != "aligned"]
    artifacts = [artifact for _, _, artifact in changes]
    peer = os.environ.get("SSH_CONNECTION", "").split()
    if len(peer) == 4:
        control_route = ["ip", "-j", "route", "get", peer[0], "from", peer[2]]
        route = json.loads(execute_argv(control_route))[0]
        management = route["dev"]
        parents = set()

        def visit(dev):
            if not dev or dev in parents:
                return
            parents.add(dev)
            for lower in (Path("/sys/class/net") / dev).glob("lower_*"):
                visit(lower.name[6:])

        visit(management)
        if any(changes_ssh_path(item, artifact, json.loads(row["before"]), parents, route, peer[2])
               for item, row, artifact in changes):
            if not (trial and candidate):
                raise ValueError("Management path would change without a unique approved address for SSH verification")
            return schedule_network_trial(trial, candidate, artifacts)
    prior = {
        path: path.read_text() if path.exists() else None for path, _, _ in artifacts
    }
    try:
        for path, body, _ in artifacts:
            atomic_config(path, body, 0o600)
        execute_argv(["netplan", "generate"])
        execute_argv(["netplan", "apply"])
        if len(peer) == 4:
            after = json.loads(execute_argv(control_route))[0]
            if after.get("dev") != management or after.get("gateway") != route.get("gateway"):
                raise ValueError("The SSH return route changed")
        check = apply_network_group(items, False)
        if check["status"] != "aligned":
            raise ValueError("Netplan runtime readback differs")
        return check
    except Exception:
        for file, contents in prior.items():
            if contents is None:
                file.unlink(missing_ok=True)
            else:
                atomic_config(file, contents, 0o600)
        execute_argv(["netplan", "apply"])
        raise


def local_gpu_affinities(matrix, gpu_csv, hca):
    matrix = re.sub(r"\x1b\[[0-9;]*m", "", matrix)
    alias = next(
        (
            m[1]
            for m in re.finditer(r"^\s*(NIC\d+):\s+(\S+)", matrix, re.M)
            if m[2] == hca
        ),
        hca,
    )
    lines = [line.split() for line in matrix.splitlines()]
    header = next(
        (line for line in lines if line and line[0] == "GPU0" and alias in line), []
    )
    if not header:
        return []
    column = header.index(alias) + 1
    ids = {
        f"GPU{row[0].strip()}": (row[1].strip(), row[2].strip())
        for row in csv.reader(gpu_csv.splitlines())
        if len(row) == 3
    }
    return [
        dict(uuid=ids[line[0]][0], pci=ids[line[0]][1], locality=line[column])
        for line in lines
        if len(line) > column
        and line[0] in ids
        and line[column] in {"PIX", "PXB", "PHB", "NODE", "SYS"}
    ]


@cache
def collected_neighbors():
    return nic_neighbors()


def check_peer(link, dev):
    peers = collected_neighbors().get(dev, [])
    expected = (link.get("peer_name"), link.get("peer_port_name"))
    if not peers or not all(expected):
        return dict(
            state="unobserved" if not peers else "planned_identity_incomplete",
            records=peers,
        )
    # 比较 LLDP 广告的系统名称及接口名。仅有 MAC/本地描述时无法判定错接。
    comparable = [
        p
        for p in peers
        if p["system"]
        and (p.get("description") or p["port"])
        and not re.fullmatch(r"[0-9a-fA-F:]{17}", p["system"])
    ]
    if not comparable:
        return dict(state="unresolved", records=peers)
    exact = [
        p
        for p in comparable
        if p["system"].casefold() == expected[0].casefold()
        and expected[1] in (p["port"], p.get("description"))
    ]
    if not exact:
        matching_system = [
            p for p in comparable if p["system"].casefold() == expected[0].casefold()
        ]
        if matching_system and all(
            p.get("port") and p.get("description") for p in matching_system
        ):
            raise ValueError(
                f"{dev}: observed switch ports {matching_system} differ from planned {expected}"
            )
        return dict(state="unresolved", records=comparable)
    return dict(state="matched", records=exact)


def verify_rdma_binding(spec):
    link = spec["link"]
    dev = physical_interface(link.get("permanent_mac"))
    iface = spec.get("bond") or dev
    if spec.get("vlan"):
        runtime = network_configuration()
        vlans = [k[:-5] for k, value in runtime.items()
                 if k.endswith("/vlan") and value == str(spec["vlan"])
                 and runtime.get(k[:-5]+"/parent") == iface]
        if len(vlans) != 1:
            raise ValueError(f"{dev}: expected VLAN {spec['vlan']} on {iface}, found {vlans}")
        iface = vlans[0]
    root = Path("/sys/class/infiniband")
    pci = Path("/sys/class/net", dev, "device").resolve()
    # GID 属于特定端口、虚拟或物理网口和地址族，不能只看该卡支持 v2。
    attachments = {}
    for entry in root.glob("*/ports/*/gid_attrs/ndevs/*"):
        port = entry.parents[2]
        hca = port.parents[1]
        if read(entry) != iface or read(port / "link_layer") != "Ethernet":
            continue
        if (hca / "device").resolve() != pci:
            continue
        if read(port / "gid_attrs/types" / entry.name) != "RoCE v2":
            continue
        val = ipaddress.IPv6Address(read(port / "gids" / entry.name))
        if not val.is_unspecified:
            attachments.setdefault((hca.name, port.name), {})[
                str(val.ipv4_mapped or val)
            ] = entry.name
    if len(attachments) != 1:
        raise ValueError(
            f"{dev}: expected one RoCEv2 HCA port for {iface}, found {len(attachments)}"
        )
    (hca, port), gids = next(iter(attachments.items()))
    wanted = {str(ipaddress.ip_interface(c).ip) for c in spec["cidrs"]}
    missing = wanted - set(gids)
    if missing:
        raise ValueError(
            f"{iface} {hca}/{port}: missing RoCEv2 GID for "
            + ", ".join(sorted(missing))
        )
    observed = dict(
        netdev=dev,
        ip_netdev=iface,
        nic_pci=pci.name,
        hca=hca,
        port=port,
        gids={ip: gids[ip] for ip in sorted(wanted)},
        neighbor=check_peer(link, dev),
    )
    if link.get("gpu_affinity"):
        matrix, _ = probe(["nvidia-smi", "topo", "-m"])
        identities, _ = probe(
            ["nvidia-smi", "--query-gpu=index,uuid,pci.bus_id", "--format=csv,noheader"]
        )
        observed["planned_affinity"] = link["gpu_affinity"]
        observed["gpu_locality"] = local_gpu_affinities(
            matrix or "", identities or "", hca
        )
    return action_result(True, json.dumps(observed, ensure_ascii=False))

# keel:scope *
