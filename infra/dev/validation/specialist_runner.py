#!/usr/bin/env python3
"""Execute a Keel qualification request on the site's approved Slurm runner."""

import base64
import csv
import ctypes
import hashlib
import ipaddress
import json
import math
import os
import re
import signal
import subprocess
import sys
import threading
import time
from datetime import datetime, timezone
from pathlib import Path
from uuid import UUID


COLLECTIVE_BINARIES = {
    "all_reduce": "all_reduce_perf",
    "all_gather": "all_gather_perf",
    "reduce_scatter": "reduce_scatter_perf",
    "all_to_all": "alltoall_perf",
    "broadcast": "broadcast_perf",
    "reduce": "reduce_perf",
    "send_recv": "sendrecv_perf",
}
HOST = re.compile(r"^[0-9A-Za-z][0-9A-Za-z_.-]*$")
PACKAGE = re.compile(r"^[a-zA-Z0-9][a-zA-Z0-9+._:-]{0,127}$")
BUS = r"(?:(?:[a-fA-F0-9]{4,8}:)?[a-fA-F0-9]{2}:[a-fA-F0-9]{2}(?:\.[0-7])?|0x[a-fA-F0-9]+)"
RANK = re.compile(rf"^#\s*Rank\s+(\d+)\s+.*?\bon\s+(\S+)\s+device\s+\d+\s+\[({BUS})\]", re.M)
STAMP = "%Y-%m-%dT%H:%M:%S.%fZ"


def now():
    return datetime.now(timezone.utc).strftime(STAMP)


def emit(result):
    print("::" + json.dumps({"outputs": {"report": result}}, allow_nan=False, separators=(",", ":")) + "::")


def quantity(metric, unit, value, **dimensions):
    value = float(value)
    if not math.isfinite(value):
        raise ValueError("non-finite measurement")
    return dict(metric=metric, unit=unit, value=value, **dimensions)


def integer(cfg, key, minimum, maximum, default=None):
    count = cfg.get(key, default)
    if type(count) is not int or not minimum <= count <= maximum:
        raise ValueError(f"invalid approved setting {key}")
    return count


def path(root, name):
    if not isinstance(root, str) or not os.path.isabs(root):
        raise ValueError(f"{name} requires an approved absolute site path")
    return root


class Measurements:
    """Keep a bounded receive-side preview and an exact on-disk measurement stream."""
    def __init__(self):
        self.path = Path("qualification-measurements.ndjson")
        self.file = self.path.open("wb")
        self.preview = []
        self.count = 0
        self.digest = hashlib.sha256()

    def append(self, item):
        line = json.dumps(item, allow_nan=False, separators=(",", ":")).encode() + b"\n"
        self.file.write(line)
        self.digest.update(line)
        self.count += 1
        if len(self.preview) < 128:
            self.preview.append(item)

    def extend(self, items):
        for item in items:
            self.append(item)

    def publish(self, result):
        self.file.close()
        result.update(measurements=self.preview, measurement_count=self.count, measurement_sha256=self.digest.hexdigest())


def short_host(name):
    return name.rstrip(".").lower().split(".", maxsplit=1)[0]


def normalize_gpu_pci(address):
    domain, device = address.strip().lower().split(":", 1)
    return f"{int(domain, 16):04x}:{device}"


def nvlink_fabric_memberships(lines):
    """Return the identity and registration fields of each reported GPU."""
    text = "\n".join(lines)
    sections = re.split(r"^GPU[ \t]+([0-9a-fA-F]{4,8}:[0-9a-fA-F]{2}:[0-9a-fA-F]{2}\.[0-7])[ \t]*$", text, flags=re.M)
    reports = {}
    for bdf, block in zip(sections[1::2], sections[2::2]):
        bdf = normalize_gpu_pci(bdf)
        identity = re.search(r"^[ \t]+GPU UUID[ \t]*:[ \t]*(GPU-[0-9a-fA-F-]+)[ \t]*$", block, re.M)
        fabric = re.search(r"^([ \t]+)(?:GPU )?Fabric[ \t]*$", block, re.M)
        if not identity or not fabric or bdf in reports:
            return {}
        fields = {}
        for line in block[fabric.end():].splitlines():
            if not line.strip():
                continue
            indent = len(line) - len(line.lstrip())
            if indent <= len(fabric[1]):
                break
            key, sep, value = line.strip().partition(":")
            if sep:
                fields.setdefault(re.sub(r"[ \t-]", "", key).lower(), value.strip())
        try:
            cluster = UUID(fields.get("clusteruuid", ""))
        except ValueError:
            return {}
        clique = fields.get("cliqueid", "")
        if (fields.get("state", "").lower() != "completed" or
                fields.get("status", "").lower() not in ("success", "nvml_success") or
                not cluster.int or not re.fullmatch(r"[0-9]+", clique) or
                fields.get("summary", "").lower() in ("unhealthy", "limited capacity")):
            return {}
        reports[bdf] = (identity[1].lower(), cluster, int(clique))
    return reports


def run_process(command, output, timeout, environment=None):
    with output.open("wb") as fd:
        process = subprocess.Popen(command, stdout=fd, stderr=subprocess.STDOUT, env=environment, start_new_session=True)
        try:
            return process.wait(timeout=timeout)
        except (subprocess.TimeoutExpired, KeyboardInterrupt):
            os.killpg(process.pid, signal.SIGTERM)
            try:
                process.wait(timeout=10)
            except subprocess.TimeoutExpired:
                os.killpg(process.pid, signal.SIGKILL)
                process.wait()
            raise


class SpecialistRun:
    def __init__(self, request, site):
        params = request["parameters"]
        self.cfg = params["configuration"]
        self.kind = params["kind"]
        self.tool = site["tools"][self.kind]
        self.targets = request["target_assets"]
        self.nodes = [dict(site["nodes"][asset], asset=asset) for asset in self.targets]
        self.host_ids = {short_host(node["host"]): node["asset"] for node in self.nodes}
        if len(self.host_ids) != len(self.nodes) or any(not HOST.fullmatch(node["host"]) for node in self.nodes):
            raise ValueError("requested targets do not identify distinct approved Slurm hosts")
        self.srun = path(site["srun"], "Slurm launcher")
        self.launcher_args = site.get("launcher_args", [])
        self.tool_args = self.tool.get("args", [])
        self.timeout = integer(self.tool, "timeout_seconds", 1, 172800, 3600)
        self.measurements = Measurements()
        self.diagnostics = []
        self.measure_started_at = now()
        self.measure_ended_at = None
        self.gpu_samples = {}
        self.observer = site.get("measurement_exporter")
        self.network_endpoints = params.get("network_endpoints", {})
        self.raw_paths = []
        self.result = {key: params[key] for key in
                       ("kind", "protocol_revision_id", "planning_revision_id", "actual_revision_id", "parameter_digest")}
        if params.get("source_release_id"):
            self.result["source_release_id"] = params["source_release_id"]
        self.result.update(target_ids=self.targets, tool=self.kind, tool_version=self.tool["version"],
                           execution_state="incomplete", elapsed_seconds=0, ranks=[], measurements=[], events=[])

    def launch(self, command, *, nodes=None, tasks_per_node=1, gpu_per_task=None, label=False, kill_on_bad_exit=True):
        nodes = self.nodes if nodes is None else nodes
        slurm = [self.srun, *self.launcher_args, f"--nodes={len(nodes)}",
                 "--nodelist=" + ",".join(node["host"] for node in nodes),
                 f"--ntasks-per-node={tasks_per_node}", f"--ntasks={tasks_per_node * len(nodes)}",
                 f"--kill-on-bad-exit={int(kill_on_bad_exit)}"]
        if gpu_per_task:
            slurm += [f"--gpus-per-task={gpu_per_task}"]
        if label:
            slurm += ["--label"]
        return [*slurm, *command]

    def execute(self, name, command, *, environment=None, accepted_codes=(0,), deadline=None, stream=False, sample=False):
        file = Path(f"{len(self.raw_paths):03d}-{name}.log")
        self.raw_paths.append(file)
        started_at = now()
        try:
            timeout = self.timeout if deadline is None else max(0, min(self.timeout, deadline - time.monotonic()))
            code = run_process(command, file, timeout, environment)
        except subprocess.TimeoutExpired:
            self.result["execution_state"] = "timed_out"
            self.result["events"].append(dict(timestamp=now(), kind="timeout", message=f"{name} exceeded the approved runtime limit"))
            if sample:
                with file.open(errors="replace") as captured:
                    self.measurements.extend(self.telemetry(captured))
            raise
        self.result["events"].append(dict(timestamp=started_at, kind="started", message=name))
        self.result["events"].append(dict(timestamp=now(), kind="finished", message=f"{name} exited with status {code}"))
        if code not in accepted_codes:
            self.result["execution_state"] = "failed"
        if sample:
            with file.open(errors="replace") as captured:
                self.measurements.extend(self.telemetry(captured))
        if stream:
            return file, code
        if sample:
            # 长稳采样随原始日志完整落盘。工具正文解析无需把采样读回内存。
            with file.open(errors="replace") as captured:
                content = []
                size = 0
                for line in captured:
                    if "KEEL_GPU_SAMPLE " in line:
                        continue
                    size += len(line)
                    if size > 32 << 20:
                        raise ValueError("command output exceeded the structured parsing limit; consult the raw artifact")
                    content.append(line)
            return "".join(content), code
        # Preserve complete command output in its file; avoid loading arbitrary-sized logs into the JSON schema.
        if file.stat().st_size > 32 << 20:
            raise ValueError("command output exceeded the structured parsing limit; consult the raw artifact")
        return file.read_text(errors="replace"), code

    def observe_command(self, argv):
        sampling = self.cfg.get("sample_interval_seconds")
        if not sampling:
            return argv
        runner = path(self.tool.get("rank_runner", "/opt/keel/validation/specialist_runner.py"), "Rank runner")
        return ["python3", runner, "--telemetry", str(sampling), *argv]

    def add_diagnostic(self, asset, check, status, **details):
        stamp = now()
        row = dict(asset_id=asset, tool_check=check, status=status, timestamp=stamp, **details)
        self.measurements.append(quantity("diagnostic_check", "count",
            1 if status == "failed" else 0, asset_id=asset, timestamp=stamp, tool_check=check,
            diagnostic_status=status, **details))
        if len(self.diagnostics) < 256:
            self.diagnostics.append(row)
        elif status != "passed":
            # 保留失败和警告的首屏线索，完整明细保存在可分页测量流中。
            index = next((i for i, item in enumerate(self.diagnostics) if item["status"] == "passed"), None)
            if index is not None:
                self.diagnostics[index] = row

    def gpu_inventory(self, count):
        # Host labels are read inside the actual Slurm step, independently of UI labels and request ordering.
        program = 'printf "HOST %s\n" "$(hostname)"; exec nvidia-smi --query-gpu=pci.bus_id,uuid --format=csv,noheader'
        data, code = self.execute("gpu-inventory", self.launch(["/bin/sh", "-c", program], gpu_per_task=count, label=True))
        if code:
            return {}
        observed = {}
        for host, lines in labelled_host_output(data).items():
            for value in lines:
                if "," not in value:
                    continue
                bdf, gpu = next(csv.reader([value], skipinitialspace=True))
                if gpu.startswith("GPU-") and host in self.host_ids:
                    observed.setdefault(host, []).append((bdf.lower(), gpu))
        return observed

    def resolve_gpu(self, inventory, rank, host, bus):
        host = short_host(host)
        bus = bus.lower()
        matches = []
        for bdf, gpu in inventory.get(host, []):
            if bus.startswith("0x"):
                match = int(bus[2:], 16) == int(bdf.split(":")[-2], 16)
            elif "." in bus:
                match = bdf == bus or (len(bus.split(":")) == 2 and bdf.endswith(":" + bus))
            else:
                match = bdf.rsplit(".", 1)[0] == bus or (len(bus.split(":")) == 2 and bdf.rsplit(".", 1)[0].endswith(":" + bus))
            if match:
                matches.append(dict(rank=int(rank), asset_id=self.host_ids[host], gpu_uuid=gpu, pci_bdf=bdf))
        return matches[0] if len(matches) == 1 else None

    def roce_port_gids(self, node, binding):
        device = binding["device"]
        if not HOST.fullmatch(device):
            raise ValueError("invalid site RDMA device")
        port = integer(binding, "port", 1, 255, 1)
        root = f"/sys/class/infiniband/{device}/ports/{port}"
        # Read the GID, type and netdev together on the selected target.
        program = """import json,sys,pathlib
p=pathlib.Path(sys.argv[1])
def read(f):
 try:return f.read_text().strip()
 except OSError:return ''
print(json.dumps({t.name:[read(p/'gid_attrs/ndevs'/t.name),read(p/'gids'/t.name)] for t in (p/'gid_attrs/types').glob('*') if t.name.isdecimal() and read(t)=='RoCE v2' and read(p/'gids'/t.name).strip(':0') and read(p/'link_layer')=='Ethernet' and read(p/'state').startswith('4:')}))
"""
        output, code = self.execute("rocev2-port-gids", self.launch(["python3", "-c", program, root], nodes=[node]))
        gids = json.loads(output.strip()) if not code else {}
        accepted = set()
        address = ipaddress.ip_address(binding["address"]) if binding.get("address") else None
        for i, (dev, gid) in gids.items():
            ip = ipaddress.ip_address(gid)
            if address and address not in (ip, getattr(ip, "ipv4_mapped", None)):
                continue
            if dev and (not binding.get("netdev") or dev == binding["netdev"]):
                accepted.add(int(i))
        if binding.get("gid_index") is not None:
            accepted &= {integer(binding, "gid_index", 0, 255)}
        if not accepted:
            raise ValueError(f"{node['host']} {device}/{port}: no active RoCEv2 GID matches the selected endpoint")
        return accepted

    def nccl_roce_bindings(self, environment):
        pins = {}
        for node in self.nodes:
            # The NCCL experiment can have several approved rails on each host.
            bindings = node.get("nccl_roce_ports") or [dict(device=node.get("rdma_device",""),port=node.get("rdma_port",1),address=node.get("rdma_address"),gid_index=node.get("rdma_gid_index"),netdev=node.get("rdma_netdev"))]
            choices = [self.roce_port_gids(node,b) for b in bindings]
            common = set.intersection(*choices)
            previous = environment.get("NCCL_IB_GID_INDEX", "-1")
            if previous != "-1":
                common &= {int(previous)}
            if len(common) != 1:
                raise ValueError(f"{node['host']}: select a common RoCEv2 GID using the site rail address or gid_index")
            hcas = ",".join(f"{b['device']}:{b.get('port',1)}" for b in bindings)
            pin = {"NCCL_IB_HCA":"="+hcas, "NCCL_IB_GID_INDEX":str(min(common)), "NCCL_IB_ROCE_VERSION_NUM":"2","NCCL_NET":"IB"}
            if environment.get("NCCL_IB_HCA") not in (None, pin["NCCL_IB_HCA"]):
                raise ValueError("NCCL_IB_HCA disagrees with the approved site rail list")
            pins[short_host(node["host"])] = pin
            self.result["events"].append(dict(timestamp=now(),kind="rocev2_gid_selected",asset_id=node["asset"],message=f"{hcas} · GID {min(common)} · RoCEv2"))
        return pins

    def nccl(self):
        collective = self.cfg["collective"]
        program = Path(path(self.tool["binary_dir"], "NCCL binary directory")) / COLLECTIVE_BINARIES[collective]
        count = integer(self.cfg, "gpus_per_node", 1, 128)
        iterations = integer(self.cfg, "iterations", 1, 100000)
        warmup = integer(self.cfg, "warmup_iterations", 0, 100000, 0)
        duration = integer(self.cfg, "duration_seconds", 0, 86400, 0)
        sizes = self.cfg["message_sizes"]
        inventory = self.gpu_inventory(count)
        if any(len(inventory.get(host, [])) != count for host in self.host_ids):
            raise ValueError("the selected hosts did not expose the requested GPU count")
        # 具有同一增量比的尺寸只启动一次通信组。其他尺寸逐个执行，保留真实 rank 映射。
        ratio = sizes[1] // sizes[0] if len(sizes) > 1 else 0
        sweeps = [(size, size, 0) for size in sizes]
        if ratio > 1 and all(b == a * ratio for a, b in zip(sizes, sizes[1:])):
            sweeps = [(sizes[0], sizes[-1], ratio)]
        environment = dict(os.environ, **self.tool.get("environment", {}))
        environment["NCCL_DEBUG"] = "INFO"
        transport = self.cfg.get("transport")
        if transport in ("ib", "rdma"):
            actual_layer = self.rdma_link_layer()
            if actual_layer is None or (transport != "rdma" and actual_layer != transport):
                raise ValueError("selected hosts lack complete active NIC evidence for the approved fabric")
            self.result["events"].append(dict(timestamp=now(), kind="rdma_link_layer", message=actual_layer))
        if transport == "nvlink" and not (self.confirm_local_nvlink(inventory) if len(self.nodes) == 1 else self.confirm_nvlink_fabric(inventory)):
            raise ValueError("selected GPUs do not share the approved healthy NVLink fabric")
        pins = self.nccl_roce_bindings(environment) if transport == "roce" else {}
        steps = []
        for first, last, factor in sweeps:
            arguments = [str(program), *self.tool_args, "-b", str(first), "-e", str(last),
                         "-g", "1", "-w", str(warmup), "-n", str(iterations), "-c", "1"]
            if factor:
                arguments += ["-f", str(factor)]
            if pins:
                wrapper = "import json,os,socket,sys; host=os.environ.get('SLURMD_NODENAME') or socket.gethostname(); os.environ.update(json.loads(sys.argv[1])[host.split('.')[0].lower()]); os.execvp(sys.argv[2],sys.argv[2:])"
                arguments = ["python3", "-c", wrapper, json.dumps(pins), *arguments]
            steps.append((self.launch(self.observe_command(arguments), tasks_per_node=count, gpu_per_task=1),
                          {size for size in sizes if first <= size <= last}))
        started = time.monotonic()
        while self.nccl_sweep(steps, collective, count, inventory, environment, transport, started + self.timeout):
            self.result["elapsed_seconds"] = time.monotonic() - started
            if self.result["elapsed_seconds"] >= duration:
                self.result["execution_state"] = "completed"
                return
        self.result["elapsed_seconds"] = time.monotonic() - started

    def nccl_sweep(self, steps, collective, count, inventory, environment, transport, deadline):
        complete = True
        for command, sizes in steps:
            output, code = self.execute("nccl", command, environment=environment, accepted_codes=(0, 1),
                                        deadline=deadline, sample=bool(self.cfg.get("sample_interval_seconds")))
            this_rank = [self.resolve_gpu(inventory, rank, host, bus) for rank, host, bus in RANK.findall(output)]
            this_rank = sorted((row for row in this_rank if row), key=lambda row: row["rank"])
            if len(this_rank) != count * len(self.nodes) or (self.result["ranks"] and self.result["ranks"] != this_rank):
                complete = False
            elif this_rank:
                self.result["ranks"] = this_rank
            found, reported_final = parse_nccl(output, collective, sizes)
            observed_at = now()
            for measurement in found:
                measurement["timestamp"] = observed_at
            self.measurements.extend(found)
            complete = complete and reported_final and (code == 0 or any(row["metric"] == "wrong_elements" and row["value"] > 0 for row in found))
            # Only NCCL channel route lines describe the collective's transport.
            # Bootstrap/plugin banners can mention NET/IB without carrying collective data.
            channel_routes = re.findall(
                r"(?m)^.*\bChannel\s+\d+(?:/\d+)?\s*:\s*.*?\bvia\s+([A-Za-z0-9_/-]+)",
                output,
            )
            observed_transport = channel_routes[0] if channel_routes else None
            if transport in ("ib", "roce", "rdma", "socket", "nvlink"):
                routes = channel_routes
                if transport in ("ib", "roce", "rdma"):
                    is_approved_net = lambda route: route.startswith("NET/IB") or (transport != "roce" and route.startswith("NET/OFI"))
                    verified = any(is_approved_net(route) for route in routes)
                    verified = verified and all(route.startswith("P2P/") or is_approved_net(route) for route in routes)
                elif transport == "socket":
                    is_socket = lambda route: route.startswith("NET/Socket")
                    verified = any(is_socket(route) for route in routes)
                    verified = verified and all(route.startswith("P2P/") or is_socket(route) for route in routes)
                else:
                    # NVLink is an all-channel claim: any collective channel using NET disproves it.
                    verified = bool(routes) and all(route.startswith("P2P/") for route in routes)
                if not verified:
                    complete = False
                    self.result["events"].append(dict(timestamp=now(), kind="transport_unverified", message="Report did not verify the approved transport on the collective paths"))
                elif transport != "roce" or (code == 0 and reported_final and found and self.result["ranks"]):
                    self.result["events"].append(dict(timestamp=now(), kind="transport_verified", message="rocev2" if transport=="roce" else transport))
            if observed_transport:
                self.result["events"].append(dict(timestamp=now(), kind="transport_observed", message=observed_transport))
            if code and not reported_final:
                complete = False
                self.result["execution_state"] = "failed"
                break
        return complete

    def confirm_rdma_layer(self, transport):
        return self.rdma_link_layer() == transport

    def rdma_link_layer(self):
        device_groups = {}
        for node in self.nodes:
            device = node.get("rdma_device", "")
            port = integer(node, "rdma_port", 1, 255, 1)
            if not HOST.fullmatch(device):
                return None
            device_groups.setdefault((device, port), []).append(node)
        transports = set()
        for (device, port), nodes in device_groups.items():
            fields, code = self.execute("rdma-link-layer", self.launch(["cat",
                f"/sys/class/infiniband/{device}/ports/{port}/link_layer",
                f"/sys/class/infiniband/{device}/ports/{port}/state"], nodes=nodes))
            if code or len(re.findall(r"^4:\s+ACTIVE\s*$", fields, re.M)) != len(nodes):
                return None
            lines = fields.splitlines()
            if lines.count("InfiniBand") == len(nodes):
                transports.add("ib")
            elif lines.count("Ethernet") == len(nodes):
                transports.add("roce")
            else:
                return None
        return next(iter(transports)) if len(transports) == 1 else None

    def confirm_nvlink_fabric(self, inventory):
        count = len(next(iter(inventory.values())))
        program = 'printf "HOST %s\\n" "$(hostname)"; exec nvidia-smi -q'
        text, code = self.execute("nvlink-fabric", self.launch(["/bin/sh", "-c", program], gpu_per_task=count, label=True))
        reports = labelled_task_output(text, preserve_indent=True)
        if code or reports.keys() != self.host_ids.keys():
            return False
        memberships = set()
        identities = set()
        for host, tasks in reports.items():
            if len(tasks) != 1:
                return False
            observed = nvlink_fabric_memberships(tasks[0])
            expected = {(normalize_gpu_pci(bdf), gpu.lower()) for bdf, gpu in inventory[host]}
            if len(expected) != count or {(bdf, value[0]) for bdf, value in observed.items()} != expected:
                return False
            for gpu, cluster, clique in observed.values():
                if gpu in identities:
                    return False
                identities.add(gpu)
                memberships.add((cluster, clique))
        return len(memberships) == 1

    def confirm_local_nvlink(self, inventory):
        count = len(next(iter(inventory.values())))
        topology, code = self.execute("nvlink-topology", self.launch(["nvidia-smi", "topo", "-m"], gpu_per_task=count))
        header = [f"GPU{i}" for i in range(count)]
        paths = {}
        for row in topology.splitlines():
            cells = row.split()
            # nvidia-smi's column header begins with GPU0 too; do not count it as a data row.
            if cells[:count] == header:
                continue
            if cells and cells[0] in header and len(cells) > count:
                if cells[0] in paths:
                    return False
                paths[cells[0]] = cells[1:count + 1]
        return code == 0 and count > 1 and paths.keys() == set(header) and all(
            (i == j and cell == "X") or (i != j and bool(re.fullmatch(r"NV[1-9][0-9]*", cell))
                                         and cell == paths[header[j]][i])
            for i, gpu in enumerate(header) for j, cell in enumerate(paths[gpu])
        )

    def nvbandwidth(self):
        count = integer(self.cfg, "gpus_per_node", 1, 128)
        inventory = self.gpu_inventory(count)
        if any(len(inventory.get(host, [])) != count for host in self.host_ids):
            raise ValueError("the selected hosts did not expose the requested GPU count")
        if self.cfg.get("transport") == "nvlink":
            accepted = self.confirm_local_nvlink(inventory) if len(self.nodes) == 1 else self.confirm_nvlink_fabric(inventory)
            if not accepted:
                raise ValueError("selected GPUs do not share the approved healthy NVLink fabric")
            self.result["events"].append(dict(timestamp=now(), kind="transport_verified", message="nvlink"))
        name = self.cfg["test_case"]
        if not re.fullmatch(r"(?:multinode_)?device_to_device_[a-z0-9_]+", name):
            raise ValueError("select an approved NVBandwidth GPU-pair test case")
        argv = [path(self.tool["executable"], "NVBandwidth"), *self.tool_args, "--format", "json", "-t", name]
        if len(self.nodes) > 1:
            argv = self.launch(argv, tasks_per_node=count, gpu_per_task=1)
        else:
            argv = self.launch(argv, gpu_per_task=count)
        raw, code = self.execute("nvbandwidth", argv)
        doc = json.loads(raw)["nvbandwidth"]
        ranks = {}
        for device in doc.get("GPU Device list", []):
            match = re.fullmatch(rf"(\d+): .*\(({BUS})\): \(([^)]+)\)", device)
            if match:
                gpu = self.resolve_gpu(inventory, match[1], match[3], match[2])
                if gpu:
                    ranks[gpu["rank"]] = gpu
        self.result["ranks"] = [ranks[key] for key in sorted(ranks)]
        measured = 0
        for case in doc.get("testcases", []):
            if case.get("status") != "Passed" or case.get("name") != name:
                continue
            description = case.get("bandwidth_description", "")
            supported = re.search(r"\((GB/s|us|ns)\)", description)
            if not supported:
                continue
            unit = supported[1]
            metric = "bandwidth" if unit == "GB/s" else "latency"
            for a, values in enumerate(case.get("bandwidth_matrix", [])):
                for b, value in enumerate(values):
                    if a != b and a in ranks and b in ranks and value != "N/A":
                        self.measurements.append(quantity(metric, unit, value, mode=name,
                            asset_id=ranks[a]["asset_id"], peer_id=ranks[b]["asset_id"],
                            gpu_uuid=ranks[a]["gpu_uuid"], peer_gpu_uuid=ranks[b]["gpu_uuid"]))
                        measured += 1
        self.result["tool_version"] = doc.get("version") or self.result["tool_version"]
        if code == 0 and measured and len(ranks) >= 2 and len({item["asset_id"] for item in ranks.values()}) == len(self.nodes):
            self.result["execution_state"] = "completed"

    def rdma(self):
        if len(self.nodes) != 2:
            raise ValueError("an RDMA pair requires two approved endpoints")
        # 按显式批准的端点部署测试，不沿管理网络自动猜测可用的 RDMA 网卡。
        transport = self.cfg.get("transport")
        if self.network_endpoints:
            if set(self.network_endpoints) != set(self.targets):
                raise ValueError("the frozen RDMA path does not cover both selected endpoint assets")
            planes = {(item["plane_id"], item["transport"]) for item in self.network_endpoints.values()}
            if len(planes) != 1:
                raise ValueError("both RDMA hosts must belong to the same frozen network plane")
            _, observed_transport = planes.pop()
            if transport and transport not in ("rdma", observed_transport):
                raise ValueError("the approved transport differs from the recorded network plane")
            transport = observed_transport
            for node in self.nodes:
                endpoint = self.network_endpoints[node["asset"]]
                binding = node.get("rdma_ports", {}).get(endpoint["local_port_id"])
                if not binding:
                    raise ValueError(f"no site RDMA binding for CMDB port {endpoint['local_port_id']}")
                node.update(rdma_device=binding["device"], rdma_port=binding["port"], rdma_address=binding["address"],
                            rdma_gid_index=binding.get("gid_index"), rdma_netdev=binding.get("netdev"),
                            lossless_priority=binding.get("lossless_priority"))

        client, server = self.nodes
        if transport in {"roce", "ib"}:
            if not self.confirm_rdma_layer(transport):
                raise ValueError("RDMA endpoints do not expose the approved active transport")
            for node in self.nodes:
                if transport == "roce":
                    indices = self.roce_port_gids(node,dict(device=node["rdma_device"],port=node.get("rdma_port",1),address=node.get("rdma_address"),netdev=node.get("rdma_netdev"),gid_index=node.get("rdma_gid_index")))
                    node["rdma_gid_index"] = min(indices)
                    self.result["events"].append(dict(timestamp=now(),kind="rocev2_gid_selected",asset_id=node["asset"],message=f"{node['rdma_device']}/{node.get('rdma_port',1)} · GID {min(indices)} · RoCEv2"))
                binding = self.network_endpoints.get(node["asset"])
                if binding:
                    self.result["events"].append(dict(timestamp=now(), kind="rdma_fabric_port", asset_id=node["asset"],
                        message=f"{binding['plane_id']} / {binding['local_port_id']} → {binding['remote_port_id']}"))
        port = integer(self.tool, "server_port", 1024, 65535)
        size = integer(self.cfg, "message_size", 1, (1 << 31) - 1, 65536)
        duration = integer(self.cfg, "duration_seconds", 1, 86400, 10)
        margin = 2
        process_duration = duration + 2 * margin
        if process_duration + 10 > self.timeout:
            raise ValueError("the approved timeout must accommodate the RDMA measurement window")
        for node in self.nodes:
            if not HOST.fullmatch(node["rdma_device"]):
                raise ValueError("RDMA targets require an approved interface binding")
        peer_ip = str(ipaddress.ip_address(server["rdma_address"]))
        before = self.read_rdma_counters(transport)
        args = ["/usr/bin/stdbuf", "-oL", "-eL", path(self.tool["executable"], "RDMA perftest"), *self.tool_args,
                "-p", str(port), "-s", str(size), "-D", str(process_duration), "-f", str(margin), "--report_gbits"]

        def port_args(node):
            options = ["-d", node["rdma_device"], "-i", str(integer(node, "rdma_port", 1, 255, 1))]
            if node.get("rdma_gid_index") is not None:
                options += ["-x", str(integer(node, "rdma_gid_index", 0, 255))]
            return options

        server_out = Path("rdma-server.log")
        self.raw_paths.append(server_out)
        with server_out.open("wb") as fd:
            process = subprocess.Popen(self.launch([*args, *port_args(server)], nodes=[server]),
                                       stdout=fd, stderr=subprocess.STDOUT, start_new_session=True)
            try:
                # The peer's printed listen prompt is the evidence that the server reached the requested step.
                deadline = time.monotonic() + min(60, self.timeout - process_duration)
                while "Waiting for client" not in server_out.read_text(errors="replace"):
                    if process.poll() is not None or time.monotonic() >= deadline:
                        raise ValueError("the approved RDMA peer did not enter listen state")
                    time.sleep(0.2)
                data, code = self.execute("rdma-client", self.launch([*args, *port_args(client), peer_ip], nodes=[client]))
            finally:
                if process.poll() is None:
                    os.killpg(process.pid, signal.SIGTERM)
                    try:
                        process.wait(timeout=5)
                    except subprocess.TimeoutExpired:
                        os.killpg(process.pid, signal.SIGKILL)
                        process.wait()
        measurements, elapsed = parse_rdma(data, size, client["asset"], server["asset"])
        self.measurements.extend(measurements)
        for asset, counters in self.read_rdma_counters(transport).items():
            for key, total in counters.items():
                prior = before.get(asset, {}).get(key)
                if prior is not None and total >= prior:
                    metric, _, direction = key.partition(":")
                    dims = {"mode": direction} if direction else {}
                    self.measurements.append(quantity(metric, "count", total - prior, asset_id=asset, timestamp=now(), **dims))
        if code == 0 and measurements and elapsed > 0:
            if transport in {"ib","roce"}:
                self.result["events"].append(dict(timestamp=now(),kind="transport_verified",message="rocev2" if transport=="roce" else transport))
            self.result.update(execution_state="completed", elapsed_seconds=elapsed)

    def read_rdma_counters(self, transport):
        if transport not in {"roce", "ib"}:
            return {}
        runner = path(self.tool.get("rank_runner", "/opt/keel/validation/specialist_runner.py"), "Rank runner")
        reported = {}
        for node in self.nodes:
            args = [transport, node["rdma_device"], str(integer(node, "rdma_port", 1, 255, 1)),
                    node.get("rdma_netdev") or "", str(node.get("lossless_priority", ""))]
            output, code = self.execute("rdma-counters", self.launch(["python3", runner, "--rdma-counters", *args],
                nodes=[node]), accepted_codes=range(256))
            if not code:
                reported[node["asset"]] = json.loads(output)
        return reported

    def network_failover(self):
        duration = integer(self.cfg, "duration_seconds", 5, 86400)
        mode = self.cfg["failover_mode"]
        if mode not in {"bond", "redundant_path"} or len(self.targets) != 2 or set(self.network_endpoints) != set(self.targets):
            raise ValueError("failover requires two approved endpoints with fixed primary and standby paths")
        planes = {(item["plane_id"], item["transport"]) for item in self.network_endpoints.values()}
        if len(planes) != 1 or next(iter(planes))[1] not in {"ib", "roce"}:
            raise ValueError("failover target paths must be in one recorded RoCE or InfiniBand plane")
        _, transport = next(iter(planes))
        if self.cfg.get("transport", transport) != transport:
            raise ValueError("the approved transport differs from the recorded failover plane")
        frozen = {}
        endpoint_fields = ("local_port_id", "remote_asset_id", "remote_port_id", "backup_local_port_id",
                           "backup_remote_asset_id", "backup_remote_port_id")
        for node in self.nodes:
            endpoint = self.network_endpoints[node["asset"]]
            if any(not isinstance(endpoint.get(field), str) or UUID(endpoint[field]).int == 0 for field in endpoint_fields):
                raise ValueError("the approved primary and standby paths must identify exact physical ports")
            primary = endpoint["local_port_id"]
            standby = endpoint["backup_local_port_id"]
            if primary == standby or endpoint["remote_port_id"] == endpoint["backup_remote_port_id"]:
                raise ValueError("failover requires distinct primary and standby physical endpoints")
            ports = node.get("rdma_ports", {})
            if primary not in ports or standby not in ports:
                raise ValueError(f"site bindings do not cover both approved ports for {node['asset']}")
            active, alternate = ports[primary], ports[standby]
            if (active["device"], active["port"]) == (alternate["device"], alternate["port"]):
                raise ValueError("the two frozen CMDB ports resolve to the same physical site interface")
            frozen[node["asset"]] = {**endpoint, "host": node["host"], "primary": active, "standby": alternate}
        environment = dict(os.environ, KEEL_VALIDATION_FAILOVER_SCOPE=json.dumps({
            "mode": mode, "duration_seconds": duration, "target_paths": frozen,
        }))
        raw, code = self.execute("network-failover", [path(self.tool["executable"], "site failover driver"), *self.tool_args],
                                 environment=environment, accepted_codes=(0, 1))
        report = json.loads(raw)
        start, finish = (sample_time(report[field]) for field in ("started_at", "finished_at"))
        if not sample_time(self.measure_started_at) <= start < finish <= sample_time(now()):
            raise ValueError("failover report is outside the actual execution window")
        transitions = {}
        for observed in report["paths"]:
            asset = observed["asset_id"]
            if asset not in frozen or asset in transitions or any(observed.get(field) != frozen[asset][field] for field in endpoint_fields):
                raise ValueError("failover transition did not identify a unique frozen physical path")
            failed_at = sample_time(observed["failed_at"])
            switched_at = sample_time(observed["standby_active_at"]) if observed.get("standby_active_at") else None
            if not start <= failed_at <= finish or (switched_at is not None and not failed_at <= switched_at <= finish):
                raise ValueError("the reported path transition has an invalid timestamp")
            transitions[asset] = failed_at, switched_at
            self.result["events"].append(dict(timestamp=failed_at.strftime(STAMP), kind="network_failover_path_failed",
                asset_id=asset, message=observed["local_port_id"]))
            if switched_at:
                self.result["events"].append(dict(timestamp=switched_at.strftime(STAMP), kind="network_failover_standby_active",
                    asset_id=asset, message=observed["backup_local_port_id"]))
        if not transitions:
            raise ValueError("the approved site driver did not observe a primary physical path transition")
        directed = {(a, b) for a in self.targets for b in self.targets if a != b}
        recovery_failed = False
        for flow in report["flows"]:
            asset, peer = flow["asset_id"], flow["peer_id"]
            if (asset, peer) not in directed:
                raise ValueError("failover traffic does not match a unique ordered measurement pair")
            directed.remove((asset, peer))
            before = sample_time(flow["last_primary_packet_at"])
            after = sample_time(flow["first_standby_packet_at"]) if flow.get("first_standby_packet_at") else None
            tx = integer(flow, "packets_sent", 1, (1 << 53) - 1)
            rx = integer(flow, "packets_received", 1, tx)
            if not start <= before <= finish or after and not before <= after <= finish:
                raise ValueError("failover probe times are outside the measured window")
            compatible = any(before <= failed and (after is None or switched is not None and switched <= after)
                             for endpoint, (failed, switched) in transitions.items() if endpoint in {asset, peer})
            if not compatible or after is not None and rx < 2:
                raise ValueError("traffic recovery time lacks measured evidence of a standby path")
            details = dict(asset_id=asset, peer_id=peer, timestamp=finish.strftime(STAMP), mode=mode)
            self.measurements.append(quantity("network_failover_lost_packets", "count", tx - rx, **details))
            self.measurements.append(quantity("network_failover_recovery_failures", "count", int(after is None), **details))
            if after is not None:
                self.measurements.append(quantity("network_failover_interruption_ms", "ms", (after - before).total_seconds() * 1000, **details))
            else:
                recovery_failed = True
                self.add_diagnostic(asset, "network_failover_recovery", "failed", message="Traffic did not recover on the standby path")
        self.result["elapsed_seconds"] = (finish - start).total_seconds()
        if (code == 0 or code == 1 and recovery_failed) and not directed:
            self.result["execution_state"] = "completed"

    def dcgm(self):
        level = integer(self.cfg, "diagnostic_level", 1, 4, 2)
        duration = integer(self.cfg, "duration_seconds", 0, 86400, 0)
        executable = path(self.tool["executable"], "DCGM")
        # Preserve exit status per node because completed diagnostic findings can produce a nonzero code.
        wrapper = ('printf "HOST %s\n" "$(hostname)"; '
                   'nvidia-smi --query-gpu=index,uuid --format=csv,noheader | sed "s/^/KEEL_GPU_MAP /"; '
                   '"$@"; code=$?; printf "KEEL_STATUS %s\n" "$code"; exit "$code"')
        argv = self.observe_command([executable, "diag", "-r", str(level), "-j", *self.tool_args])
        command = self.launch(["/bin/sh", "-c", wrapper, "dcgm", *argv],
                              gpu_per_task=self.cfg.get("gpus_per_node"), label=True, kill_on_bad_exit=False)
        started = time.monotonic()
        while self.dcgm_sweep(command, started + self.timeout):
            self.result["elapsed_seconds"] = time.monotonic() - started
            if self.result["elapsed_seconds"] >= duration:
                self.result["execution_state"] = "completed"
                return
        self.result["elapsed_seconds"] = time.monotonic() - started

    def dcgm_sweep(self, command, deadline):
        output, _ = self.execute("dcgm", command, accepted_codes=range(256), deadline=deadline,
                                 sample=bool(self.cfg.get("sample_interval_seconds")))
        reported = labelled_host_output(output)
        complete = True
        for node in self.nodes:
            lines = reported.get(short_host(node["host"]), [])
            if not lines or not lines[-1].startswith("KEEL_STATUS "):
                complete = False
                continue
            code = int(lines[-1].split()[1])
            indices = {}
            body = []
            for line in lines[:-1]:
                if line.startswith("KEEL_GPU_MAP "):
                    index, _, gpu = line.removeprefix("KEEL_GPU_MAP ").partition(",")
                    if index.strip().isdigit() and gpu.strip().startswith("GPU-"):
                        indices[int(index)] = gpu.strip()
                else:
                    body.append(line)
            try:
                tests = list(dcgm_results(json.loads("\n".join(body)), indices))
            except json.JSONDecodeError:
                complete = False
                continue
            if not any(status in {"passed", "failed"} for _, status, _ in tests):
                complete = False
                continue
            for check, status, details in tests:
                self.add_diagnostic(node["asset"], check, status, **details)
            failures = sum(status == "failed" for _, status, _ in tests)
            self.measurements.append(quantity("diagnostic_failures", "count", failures, timestamp=now(), asset_id=node["asset"]))
            unavailable = sum(status in {"skipped", "warning"} for _, status, _ in tests)
            if unavailable:
                self.result["events"].append(dict(timestamp=now(), kind="diagnostic_incomplete",
                                                  message=f"{unavailable} DCGM results were skipped, unrun, or reported a warning",
                                                  asset_id=node["asset"]))
            complete = complete and (code == 0 or failures > 0) and unavailable == 0
        return complete

    def hpl(self):
        minimum = integer(self.cfg, "duration_seconds", 1, 86400)
        gpu_tasks = integer(self.cfg, "gpus_per_node", 0, 128, 0)
        argv = [path(self.tool["executable"], self.kind), *self.tool_args]
        if gpu_tasks and not self.cfg.get("sample_interval_seconds"):
            self.cfg = {**self.cfg, "sample_interval_seconds": 10}
        argv = self.observe_command(argv)
        total = 0
        wall_deadline = time.monotonic() + self.timeout
        while total < minimum and time.monotonic() < wall_deadline:
            output, code = self.execute(self.kind, self.launch(argv, tasks_per_node=gpu_tasks or 1, gpu_per_task=1 if gpu_tasks else None),
                                        deadline=wall_deadline, stream=True, sample=bool(self.cfg.get("sample_interval_seconds")))
            with output.open(errors="replace") as captured:
                measured, duration = parse_hpl(captured)
            self.measurements.extend(measured)
            total += duration
            self.result["elapsed_seconds"] = total
            if code or not measured or duration <= 0:
                return
        if total >= minimum:
            self.result["execution_state"] = "completed"

    def telemetry(self, output):
        for line in output:
            _, marker, report = line.partition("KEEL_GPU_SAMPLE ")
            if not marker:
                continue
            moment, host, gpu, *values = json.loads(report)
            asset = self.host_ids.get(short_host(host))
            if not asset or not gpu.startswith("GPU-") or len(values) != len(TELEMETRY):
                continue
            # Multiple local tasks may see the same device, but it contributes one actual observed sample per second.
            if self.gpu_samples.get(gpu, "") >= moment[:19]:
                continue
            self.gpu_samples[gpu] = moment[:19]
            for (metric, unit), value in zip(TELEMETRY, values):
                try:
                    yield quantity(metric, unit, value, timestamp=moment, asset_id=asset, gpu_uuid=gpu)
                except ValueError:
                    continue

    def fio(self):
        duration = integer(self.cfg, "duration_seconds", 1, 86400)
        elapsed = []
        # The installed job file identifies isolated site-approved test storage. No browser-supplied paths are executed.
        argv = [path(self.tool["executable"], "fio"), "--readonly", "--output-format=json", "--time_based",
                f"--runtime={duration}", path(self.tool["job_file"], "fio profile job file")]

        def interpret(asset, output, code):
            try:
                measurements, runtime = parse_fio(output, asset)
            except (ValueError, KeyError):
                self.add_diagnostic(asset, "fio_read", "warning", message="The read-only workload did not return parseable measurements")
                return False
            self.measurements.extend(measurements)
            elapsed.append(runtime)
            return code == 0 and runtime > 0

        self.checked_nodes(self.observe_command(argv), interpret, sample=bool(self.cfg.get("sample_interval_seconds")))
        self.result["elapsed_seconds"] = min(elapsed, default=0)

    def workload(self):
        # Site-owned workload driver receives approved targets by the scheduler and emits measured-only records.
        duration = integer(self.cfg, "duration_seconds", 1, 86400)
        environment = dict(os.environ, KEEL_VALIDATION_DURATION_SECONDS=str(duration))
        argv = [path(self.tool["executable"], "workload driver"), *self.tool_args]
        raw, code = self.execute("workload", self.launch(self.observe_command(argv)), environment=environment,
                                 sample=bool(self.cfg.get("sample_interval_seconds")))
        report = json.loads(raw)
        self.measurements.extend(report["measurements"])
        self.result["elapsed_seconds"] = report["elapsed_seconds"]
        if code == 0 and report["measurements"]:
            self.result["execution_state"] = "completed"

    def checked_nodes(self, argv, interpret, *, ranks=1, duration=None, sample=False):
        wrapper = ('printf "HOST %s\n" "$(hostname)"; '
                   '"$@"; code=$?; printf "KEEL_STATUS %s\n" "$code"; exit "$code"')
        started = time.monotonic()
        output, _ = self.execute(self.kind, self.launch(["/bin/sh", "-c", wrapper, self.kind, *argv],
            tasks_per_node=ranks, gpu_per_task=1 if self.kind == "cuda_functional" else None,
            label=True, kill_on_bad_exit=False), accepted_codes=range(256), sample=sample)
        host_reports = labelled_task_output(output)
        completed = True
        for node in self.nodes:
            results = host_reports.get(short_host(node["host"]), [])
            if len(results) != ranks or any(not data or not data[-1].startswith("KEEL_STATUS ") for data in results):
                completed = False
                continue
            for window in results:
                code = int(window[-1].split()[1])
                if not interpret(node["asset"], "\n".join(window[:-1]), code):
                    completed = False
        self.result["elapsed_seconds"] = time.monotonic() - started
        if completed and (duration is None or self.result["elapsed_seconds"] >= duration):
            self.result["execution_state"] = "completed"

    def cpu(self):
        duration = integer(self.cfg, "duration_seconds", 1, 86400, 10)
        threads = integer(self.cfg, "cpu_threads", 1, 1024, 1)
        prime_limit = integer(self.cfg, "cpu_max_prime", 2, 10_000_000, 20000)
        argv = [path(self.tool["executable"], "sysbench"), "cpu", *self.tool_args,
                f"--threads={threads}", f"--time={duration}", f"--cpu-max-prime={prime_limit}", "run"]

        def interpret(asset, output, code):
            rate = re.search(r"^\s*events per second:\s*([0-9.]+)\s*$", output, re.M)
            runtime = re.search(r"^\s*total time:\s*([0-9.]+)s\s*$", output, re.M)
            if code or not rate or not runtime:
                self.add_diagnostic(asset, "sysbench_cpu", "warning", message="CPU benchmark did not complete")
                return False
            self.measurements.append(quantity("cpu_operations_per_second", "ops/s", rate[1], timestamp=now(), asset_id=asset))
            self.measurements.append(quantity("cpu_errors", "count", 0, timestamp=now(), asset_id=asset))
            self.add_diagnostic(asset, "sysbench_cpu", "passed")
            return float(runtime[1]) >= duration

        self.checked_nodes(argv, interpret, duration=duration)

    def memory_bandwidth(self):
        argv = [path(self.tool["executable"], "STREAM"), *self.tool_args]

        def interpret(asset, output, code):
            bandwidth = {mode.lower(): rate for mode, rate in re.findall(
                r"^\s*(Copy|Scale|Add|Triad):\s+([0-9.]+)\s+", output, re.M)}
            failed = bool(re.search(r"^\s*Failed Validation", output, re.M))
            verified = "Solution Validates" in output
            if not failed and (code or not verified or len(bandwidth) != 4):
                self.add_diagnostic(asset, "stream_solution", "warning", message="STREAM results or validation marker are unavailable")
                return False
            for mode, rate in bandwidth.items():
                self.measurements.append(quantity("memory_bandwidth", "MB/s", rate, mode=mode, timestamp=now(), asset_id=asset))
            self.measurements.append(quantity("memory_errors", "count", int(failed), timestamp=now(), asset_id=asset))
            self.add_diagnostic(asset, "stream_solution", "failed" if failed else "passed")
            return True

        self.checked_nodes(argv, interpret)

    def cuda_functional(self):
        count = integer(self.cfg, "gpus_per_node", 1, 128)
        inventory = self.gpu_inventory(count)
        if any(len(inventory.get(host, [])) != count for host in self.host_ids):
            raise ValueError("the CUDA sample requires the approved GPU count on every target")
        runner = path(self.tool.get("rank_runner", "/opt/keel/validation/specialist_runner.py"), "Rank runner")
        argv = ["python3", runner, "--cuda-sample", path(self.tool["executable"], "CUDA vectorAdd"), *self.tool_args]
        remaining = {self.host_ids[host]: {gpu.lower() for _, gpu in observed} for host, observed in inventory.items()}

        def interpret(asset, output, code):
            device = re.search(r"^KEEL_CUDA_UUID (GPU-[0-9a-fA-F-]{36})\s*$", output, re.M)
            if not device or device[1].lower() not in remaining[asset]:
                self.add_diagnostic(asset, "cuda_vector_add", "warning", message="The Slurm task did not report a distinct approved CUDA device")
                return False
            gpu = device[1]
            remaining[asset].remove(gpu.lower())
            passed = code == 0 and bool(re.search(r"^\s*Test PASSED\s*$", output, re.M))
            observed_failure = bool(re.search(r"Result verification failed|Test FAILED|CUDA error", output, re.I))
            if not passed and not observed_failure:
                self.add_diagnostic(asset, "cuda_vector_add", "warning", gpu_uuid=gpu, message="CUDA kernel completion could not be verified")
                return False
            self.measurements.append(quantity("cuda_errors", "count", 0 if passed else 1, timestamp=now(), asset_id=asset, gpu_uuid=gpu))
            self.add_diagnostic(asset, "cuda_vector_add", "passed" if passed else "failed", gpu_uuid=gpu)
            return True

        self.checked_nodes(argv, interpret, ranks=count)

    def software_packages(self):
        manager = self.tool["manager"]
        packages = self.cfg.get("packages")
        if manager not in {"dpkg", "rpm"} or not isinstance(packages, dict) or not packages:
            raise ValueError("select an approved exact package manifest and site package manager")
        if any(not PACKAGE.fullmatch(name) or not version.strip() for name, version in packages.items()):
            raise ValueError("the approved manifest contains an invalid package name or version")
        if manager == "dpkg":
            options = ["--show", "--showformat=${binary:Package}\t${Version}\t${db:Status-Abbrev}\n"]
        else:
            options = ["-q", "--qf", "%{NAME}\t%{EPOCHNUM}:%{VERSION}-%{RELEASE}\n"]
        argv = [path(self.tool["executable"], manager), *options, "--", *sorted(packages)]

        def interpret(asset, output, code):
            if code not in {0, 1}:
                self.add_diagnostic(asset, "package_inventory", "warning", message="The node package database could not be queried")
                return False
            installed = {}
            missing = set()
            for line in output.splitlines():
                fields = line.split("\t")
                if len(fields) >= 2 and PACKAGE.fullmatch(fields[0]):
                    if manager == "rpm" or len(fields) == 3 and fields[2].startswith("ii"):
                        installed[fields[0]] = fields[1]
                failure = re.search(r"(?:no packages found matching (\S+)|package (\S+) is not installed)", line)
                if failure:
                    missing.add(failure[1] or failure[2])
            errors = 0
            complete = True
            for name, expected in packages.items():
                value = installed.get(name)
                if value is None and manager == "dpkg" and ":" not in name:
                    variants = [version for entry, version in installed.items() if entry.startswith(name + ":")]
                    if len(variants) == 1:
                        value = variants[0]
                if value is None and name not in missing and code:
                    complete = False
                    self.add_diagnostic(asset, name, "warning", message="Package database response could not be interpreted")
                    continue
                mismatch = value != expected
                errors += mismatch
                self.add_diagnostic(asset, name, "failed" if mismatch else "passed",
                                    message=f"Expected {expected}, observed {value or 'not installed'}"[:700])
            if complete:
                self.measurements.append(quantity("package_mismatches", "count", errors, timestamp=now(), asset_id=asset))
            return complete

        self.checked_nodes(argv, interpret)

    def site_measurements(self):
        if not self.observer:
            return
        end = self.measure_ended_at
        env = dict(os.environ, KEEL_VALIDATION_OBSERVATION_SCOPE=json.dumps({
            "asset_ids": self.targets, "from": self.measure_started_at, "to": end,
        }))
        data, code = self.execute("site-telemetry", [path(self.observer["executable"], "site telemetry exporter"),
                                 *self.observer.get("args", [])], environment=env, stream=True, accepted_codes=range(256))
        if code:
            self.result["events"].append(dict(timestamp=now(), kind="site_telemetry_unavailable",
                                              message="Site telemetry exporter did not complete"))
            return
        targets = set(self.targets)
        metrics = self.observer["metrics"]
        with data.open(errors="replace") as report:
            for line in report:
                point = json.loads(line)
                stamp = datetime.fromisoformat(point["timestamp"].replace("Z", "+00:00"))
                if (point.get("asset_id") in targets and metrics.get(point["metric"]) == point["unit"]
                        and self.measure_started_at <= stamp.astimezone(timezone.utc).strftime(STAMP) <= end):
                    facility = point.get("facility_asset_id")
                    facility_target = {"facility_asset_id": str(UUID(facility))} if facility else {}
                    self.measurements.append(quantity(point["metric"], point["unit"], point["value"],
                                                      asset_id=point["asset_id"], timestamp=stamp.astimezone(timezone.utc).strftime(STAMP),
                                                      **facility_target))

    def finish(self):
        self.result["observed_at"] = self.measure_ended_at
        self.measurements.publish(self.result)
        if self.diagnostics:
            self.result["diagnostics"] = self.diagnostics
        artifact = Path("qualification.log")
        with artifact.open("wb") as combined:
            for raw in self.raw_paths:
                with raw.open("rb") as section:
                    combined.write(("\n--- " + raw.name + " ---\n").encode())
                    for block in iter(lambda: section.read(65536), b""):
                        combined.write(block)
        with artifact.open("rb") as original:
            self.result["artifact_sha256"] = hashlib.file_digest(original, "sha256").hexdigest()
        emit(self.result)


def parse_nccl(output, collective, sizes):
    measurements = []
    for line in output.splitlines():
        data = line.split()
        if len(data) != 13 or not data[0].isdigit() or int(data[0]) not in sizes:
            continue
        size = int(data[0])
        point = dict(collective=collective, size_bytes=size)
        try:
            for mode, offset in (("out_of_place", 5), ("in_place", 9)):
                timing, algorithm, bus, wrong = data[offset:offset + 4]
                measurements.extend([
                    quantity("latency", "us", timing, **point, mode=mode),
                    quantity("algorithm_bandwidth", "GB/s", algorithm, **point, mode=mode),
                    quantity("bus_bandwidth", "GB/s", bus, **point, mode=mode),
                    quantity("wrong_elements", "count", int(wrong), **point, mode=mode),
                ])
        except ValueError:
            continue
    completed = bool(re.search(r"^\s*#\s*Out of bounds values\s*:\s*\d+", output, re.M))
    return measurements, completed


def labelled_host_output(data):
    return {host: [line for task in tasks for line in task] for host, tasks in labelled_task_output(data).items()}


def labelled_task_output(data, preserve_indent=False):
    task_hosts = {}
    output = {}
    for line in data.splitlines():
        match = re.fullmatch(r"\s*(\d+):[ \t]?(.*)", line)
        if not match:
            continue
        task, value = match.groups()
        if not preserve_indent:
            value = value.lstrip()
        if value.startswith("HOST "):
            lines = []
            task_hosts[task] = lines
            output.setdefault(short_host(value[5:]), []).append(lines)
        elif task in task_hosts:
            task_hosts[task].append(value)
    return output


def parse_rdma(data, size, asset, peer):
    rows = []
    windows = []
    for line in data.splitlines():
        col = line.split()
        if len(col) >= 5 and col[0] == str(size) and col[1].isdigit():
            dimensions = dict(asset_id=asset, peer_id=peer, size_bytes=size)
            rate = float(col[4])
            if rate > 0:
                # perftest rates use the measured interval, excluding the warm-up and cool-down margins.
                windows.append(round(int(col[1]) / (rate * 1_000_000), 3))
            rows.extend([quantity("bandwidth", "Gbit/s", col[3], **dimensions, mode="average"),
                         quantity("message_rate", "Mpps", rate, **dimensions)])
            # The duration-based measurement may return zero as an unmeasured placeholder for peak bandwidth.
            if float(col[2]) > 0:
                rows.append(quantity("bandwidth", "Gbit/s", col[2], **dimensions, mode="peak"))
    return rows, min(windows, default=0)


DCGM_STATUS = {"PASS": "passed", "FAIL": "failed", "WARN": "warning", "WARNING": "warning",
               "SKIP": "skipped", "NOT RUN": "skipped"}


def dcgm_results(doc, indices):
    def fields(value):
        if isinstance(value, dict):
            if isinstance(value.get("tests"), list):
                yield from value["tests"]
                return
            for item in value.values():
                yield from fields(item)
        elif isinstance(value, list):
            for item in value:
                yield from fields(item)

    for test in fields(doc):
        name = test.get("name") or test.get("test_name")
        if not name:
            continue
        # 实体结果优先，避免把父级总结与逐 GPU 报错重复计数。
        results = test.get("results") or [test.get("test_summary") or test]
        for result in results:
            state = DCGM_STATUS.get(str(result.get("status", "")).upper().replace("_", " "))
            if not state:
                continue
            details = {}
            entity = result.get("entity_id", result.get("gpu_id", result.get("gpu_ids")))
            if isinstance(entity, list) and len(entity) == 1:
                entity = entity[0]
            if (str(result.get("entity_group", "GPU")).upper() == "GPU"
                    and str(entity).isdigit() and int(entity) in indices):
                details["gpu_uuid"] = indices[int(entity)]
            warnings = result.get("warnings") or result.get("errors") or []
            if isinstance(warnings, (dict, str)):
                warnings = [warnings]
            codes = []
            messages = []
            for value in warnings:
                if isinstance(value, str):
                    messages.append(value)
                    continue
                if not isinstance(value, dict):
                    continue
                code = value.get("error_id", value.get("error_code", value.get("code")))
                if code is not None:
                    codes.append(str(code))
                message = value.get("warning") or value.get("message") or value.get("msg")
                if isinstance(message, str) and message:
                    messages.append(message)
            if codes:
                details["error_code"] = ", ".join(dict.fromkeys(codes))[:300]
            if messages:
                details["message"] = "; ".join(dict.fromkeys(messages))[:700]
            yield name, state, details


def parse_hpl(output):
    token = r"[0-9]+(?:\.[0-9]+)?(?:[Ee][+-]?\d+)?"
    performance = re.compile(rf"^\s*W\w+\s+(?:\S+\s+)?\d+\s+\d+\s+\d+\s+\d+\s+({token})\s+({token})\s*$")
    summary = re.compile(r"^\s*(\d+)\s+tests completed and failed residual checks")
    residual = re.compile(r"(?:residual|\|\|Ax).*(?:\.{2,}|\s)\s*(PASSED|FAILED)\s*$", re.I)
    measurements, runtime, residuals, failures = [], 0, [], None
    for line in output:
        if measured := performance.match(line):
            sec, gflops = measured.groups()
            measurements.append(quantity("compute_performance", "GFLOP/s", gflops, timestamp=now()))
            runtime += float(sec)
        elif count := summary.match(line):
            failures = (failures or 0) + int(count[1])
        elif check := residual.search(line):
            residuals.append(check[1].upper() == "FAILED")
    if failures is not None or residuals:
        measurements.append(quantity("correctness_errors", "count",
                                     failures if failures is not None else sum(residuals), timestamp=now()))
    return measurements, runtime


def rdma_counters(transport, device, port, netdev, priority):
    if not HOST.fullmatch(device) or not port.isdecimal() or int(port) <= 0:
        raise ValueError("invalid site RDMA port")
    root = Path("/sys/class/infiniband") / device / "ports" / port
    reported = {}
    drivers = ({"ib_symbol_errors": "counters/symbol_error", "ib_link_downed": "counters/link_downed",
               "ib_port_rcv_errors": "counters/port_rcv_errors"} if transport == "ib"
               else {"roce_ecn_marks": "hw_counters/np_ecn_marked_roce_packets"})
    for metric, filename in drivers.items():
        try:
            value = (root / filename).read_text().strip()
            if value.isdecimal():
                reported[metric] = int(value)
        except FileNotFoundError:
            continue
    if transport == "roce" and HOST.fullmatch(netdev) and priority in {str(i) for i in range(8)}:
        try:
            result = subprocess.run(["ethtool", "-S", netdev], check=False, capture_output=True, text=True)
            if result.returncode == 0:
                for direction, value in re.findall(rf"^\s*(rx|tx)_prio{priority}_pause:\s*(\d+)\s*$", result.stdout, re.M):
                    reported["roce_pfc_pause_frames:" + direction] = int(value)
        except FileNotFoundError:
            pass
    print(json.dumps(reported))


def cuda_sample(job):
    driver = ctypes.CDLL("libcuda.so.1")
    devices = ctypes.c_int()
    device = ctypes.c_int()
    identifier = (ctypes.c_ubyte * 16)()
    read_uuid = getattr(driver, "cuDeviceGetUuid_v2", None) or driver.cuDeviceGetUuid
    if (driver.cuInit(0) or driver.cuDeviceGetCount(ctypes.byref(devices)) or devices.value != 1
            or driver.cuDeviceGet(ctypes.byref(device), 0) or read_uuid(ctypes.byref(identifier), device)):
        raise ValueError("CUDA sample requires exactly one bound physical GPU")
    print("KEEL_CUDA_UUID GPU-" + str(UUID(bytes=bytes(identifier))), flush=True)
    return subprocess.call(job)


def sample_time(value):
    stamp = datetime.fromisoformat(value.replace("Z", "+00:00"))
    if stamp.tzinfo is None:
        raise ValueError("sample timestamp requires a time zone")
    return stamp.astimezone(timezone.utc)


def parse_fio(output, asset):
    doc = json.loads(output)
    measurements, elapsed = [], []
    for job in doc.get("jobs", []):
        read = job.get("read", {})
        if read.get("io_bytes", 0) > 0 and "bw_bytes" in read and "iops" in read and read.get("runtime", 0) > 0:
            dimensions = dict(asset_id=asset, timestamp=now())
            measurements.extend([
                quantity("read_bandwidth", "MiB/s", read["bw_bytes"] / (1 << 20), **dimensions),
                quantity("read_iops", "IOPS", read["iops"], **dimensions),
                quantity("io_errors", "count", job["error"], **dimensions),
            ])
            elapsed.append(read["runtime"] / 1000)
    return measurements, min(elapsed, default=0)


def main():
    request = json.loads(base64.b64decode(os.environ["KEEL_SPECIALIST_REQUEST_B64"], validate=True))
    site_file = Path(os.environ.get("KEEL_VALIDATION_SITE_FILE", "/etc/keel/validation-sites.json"))
    site = json.loads(site_file.read_text())["projects"][request["project_id"]]
    run = SpecialistRun(request, site)
    jobs = {"nccl": run.nccl, "nvbandwidth": run.nvbandwidth, "rdma": run.rdma,
            "network_failover": run.network_failover,
            "dcgm": run.dcgm, "hpl": run.hpl, "hpl_mxp": run.hpl, "fio": run.fio, "workload": run.workload,
            "cpu": run.cpu, "memory_bandwidth": run.memory_bandwidth, "cuda_functional": run.cuda_functional,
            "software_packages": run.software_packages}
    try:
        jobs[run.kind]()
    except KeyboardInterrupt:
        run.result["execution_state"] = "cancelled"
        run.result["events"].append(dict(timestamp=now(), kind="cancelled", message="The site runner interrupted the measurement"))
    except (ValueError, KeyError, OSError, subprocess.TimeoutExpired) as problem:
        run.result["events"].append(dict(timestamp=now(), kind="execution_issue", message=str(problem)[:700]))
    run.measure_ended_at = now()
    if run.result["execution_state"] != "cancelled":
        try:
            run.site_measurements()
        except (ValueError, KeyError, OSError, subprocess.TimeoutExpired) as problem:
            run.result["events"].append(dict(timestamp=now(), kind="site_telemetry_unavailable", message=str(problem)[:700]))
    run.finish()


TELEMETRY = (
    ("gpu_temperature", "C"), ("gpu_power", "W"), ("gpu_sm_clock", "MHz"),
    ("gpu_utilization", "%"), ("gpu_uncorrected_ecc_errors", "count"),
)


def with_gpu_telemetry(interval, job):
    try:
        collector = subprocess.Popen(
            ["nvidia-smi", "--query-gpu=uuid,temperature.gpu,power.draw,clocks.sm,utilization.gpu,ecc.errors.uncorrected.volatile.total",
             "--format=csv,noheader,nounits", "-l", str(interval)],
            stdout=subprocess.PIPE, stderr=subprocess.DEVNULL, text=True)
    except FileNotFoundError:
        return subprocess.call(job)
    host = os.uname().nodename

    def samples():
        for fields in csv.reader(collector.stdout, skipinitialspace=True):
            print("KEEL_GPU_SAMPLE " + json.dumps([now(), host, *fields]), flush=True)

    thread = threading.Thread(target=samples)
    thread.start()
    try:
        return subprocess.call(job)
    finally:
        if collector.poll() is None:
            collector.terminate()
        thread.join()
        collector.wait()


if __name__ == "__main__":
    if len(sys.argv) >= 4 and sys.argv[1] == "--telemetry":
        sys.exit(with_gpu_telemetry(int(sys.argv[2]), sys.argv[3:]))
    elif len(sys.argv) == 7 and sys.argv[1] == "--rdma-counters":
        rdma_counters(*sys.argv[2:])
    elif len(sys.argv) >= 3 and sys.argv[1] == "--cuda-sample":
        sys.exit(cuda_sample(sys.argv[2:]))
    else:
        def interrupt_run(_number, _frame):
            raise KeyboardInterrupt

        signal.signal(signal.SIGTERM, interrupt_run)
        main()
