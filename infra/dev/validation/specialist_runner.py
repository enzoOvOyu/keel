#!/usr/bin/env python3
"""Execute a Keel qualification request on the site's approved Slurm runner."""

import base64
import csv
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


def short_host(name):
    return name.rstrip(".").lower().split(".", maxsplit=1)[0]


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
        self.cfg = request["parameters"]["configuration"]
        self.kind = request["parameters"]["kind"]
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
        self.raw_paths = []
        self.result = {key: request["parameters"][key] for key in
                       ("kind", "protocol_revision_id", "planning_revision_id", "actual_revision_id", "parameter_digest")}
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

    def execute(self, name, command, *, environment=None, accepted_codes=(0,), deadline=None):
        file = Path(f"{len(self.raw_paths):03d}-{name}.log")
        self.raw_paths.append(file)
        started_at = now()
        try:
            timeout = self.timeout if deadline is None else max(0, min(self.timeout, deadline - time.monotonic()))
            code = run_process(command, file, timeout, environment)
        except subprocess.TimeoutExpired:
            self.result["execution_state"] = "timed_out"
            self.result["events"].append(dict(timestamp=now(), kind="timeout", message=f"{name} exceeded the approved runtime limit"))
            raise
        self.result["events"].append(dict(timestamp=started_at, kind="started", message=name))
        self.result["events"].append(dict(timestamp=now(), kind="finished", message=f"{name} exited with status {code}"))
        if code not in accepted_codes:
            self.result["execution_state"] = "failed"
        # Preserve complete command output in its file; avoid loading arbitrary-sized logs into the JSON schema.
        if file.stat().st_size > 32 << 20:
            raise ValueError("command output exceeded the structured parsing limit; consult the raw artifact")
        return file.read_text(errors="replace"), code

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
        if transport in ("ib", "roce") and not self.confirm_rdma_layer(transport):
            raise ValueError("selected hosts lack complete active NIC evidence for the approved fabric")
        if transport == "nvlink" and not (self.confirm_local_nvlink(inventory) if len(self.nodes) == 1 else self.confirm_nvlink_fabric(count)):
            raise ValueError("selected GPUs do not share the approved healthy NVLink fabric")
        steps = []
        for first, last, factor in sweeps:
            arguments = [str(program), *self.tool_args, "-b", str(first), "-e", str(last),
                         "-g", "1", "-w", str(warmup), "-n", str(iterations), "-c", "1"]
            if factor:
                arguments += ["-f", str(factor)]
            steps.append((self.launch(arguments, tasks_per_node=count, gpu_per_task=1),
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
            output, code = self.execute("nccl", command, environment=environment, accepted_codes=(0, 1), deadline=deadline)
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
            self.result["measurements"].extend(found)
            if len(self.result["measurements"]) > 200000:
                del self.result["measurements"][200000:]
                raise ValueError("the structured sample limit was reached; complete observations remain in the raw log")
            complete = complete and reported_final and (code == 0 or any(row["metric"] == "wrong_elements" and row["value"] > 0 for row in found))
            observed_transport = re.search(r"via (?:NET/(IB|OFI|Socket)|P2P/(CUMEM|IPC))\b", output)
            if transport in ("ib", "roce", "rdma", "socket", "nvlink"):
                pattern = (r"via NET/(?:IB|OFI)\b" if transport in ("ib", "roce", "rdma")
                           else r"via NET/Socket\b" if transport == "socket" else r"via P2P/(?:CUMEM|IPC)\b")
                if not re.search(pattern, output) or (transport != "socket" and re.search(r"via NET/Socket\b", output)):
                    complete = False
                    self.result["events"].append(dict(timestamp=now(), kind="transport_unverified", message="Report did not verify the approved transport on the collective paths"))
                else:
                    self.result["events"].append(dict(timestamp=now(), kind="transport_verified", message=transport))
            if observed_transport:
                self.result["events"].append(dict(timestamp=now(), kind="transport_observed", message=observed_transport[0]))
            if code and not reported_final:
                complete = False
                self.result["execution_state"] = "failed"
                break
        return complete

    def confirm_rdma_layer(self, transport):
        expected = "InfiniBand" if transport == "ib" else "Ethernet"
        device_groups = {}
        for node in self.nodes:
            device = node.get("rdma_device", "")
            port = integer(node, "rdma_port", 1, 255, 1)
            if not HOST.fullmatch(device):
                return False
            device_groups.setdefault((device, port), []).append(node)
        for (device, port), nodes in device_groups.items():
            fields, code = self.execute("rdma-link-layer", self.launch(["cat",
                f"/sys/class/infiniband/{device}/ports/{port}/link_layer",
                f"/sys/class/infiniband/{device}/ports/{port}/state"], nodes=nodes))
            if code or fields.splitlines().count(expected) != len(nodes) or len(re.findall(r"^4:\s+ACTIVE\s*$", fields, re.M)) != len(nodes):
                return False
        return True

    def confirm_nvlink_fabric(self, gpus_per_node):
        text, code = self.execute("nvlink-fabric", self.launch(["nvidia-smi", "-q"], gpu_per_task=gpus_per_node, label=True))
        reports = {}
        for line in text.splitlines():
            match = re.fullmatch(r"\s*(\d+):\s*(.*)", line)
            if match:
                reports.setdefault(match[1], []).append(match[2])
        if code or len(reports) != len(self.nodes):
            return False
        memberships = set()
        for lines in reports.values():
            sections = re.split(r"^\s*GPU\s+[0-9a-fA-F:.]+\s*$", "\n".join(lines), flags=re.M)[1:]
            if len(sections) != gpus_per_node:
                return False
            for block in sections:
                # NVML reports domain and clique separately, so cross-clique groups cannot be graded as a single NVLink fabric.
                _, marker, fabric = block.partition("\nFabric\n")
                if not marker:
                    return False
                fields = dict((key.lower().replace(" ", ""), value.strip()) for key, value in
                              re.findall(r"^(State|Status|Clique\s?Id|Cluster\s?UUID)\s*:\s*([^\n]+)$", fabric, re.I | re.M))
                cluster = fields.get("clusteruuid", "").lower()
                clique = fields.get("cliqueid", "")
                if (fields.get("state") != "Completed" or fields.get("status") not in ("Success", "NVML_SUCCESS")
                        or not re.fullmatch(r"[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}", cluster)
                        or not cluster.replace("0", "").replace("-", "") or not clique.isdigit()):
                    return False
                memberships.add((cluster, clique))
        return len(memberships) == 1

    def confirm_local_nvlink(self, inventory):
        count = len(next(iter(inventory.values())))
        topology, code = self.execute("nvlink-topology", self.launch(["nvidia-smi", "topo", "-m"], gpu_per_task=count))
        paths = []
        for row in topology.splitlines():
            cells = row.split()
            if cells and re.fullmatch(r"GPU\d+", cells[0]) and len(cells) > count:
                paths.append(cells[1:count + 1])
        return code == 0 and len(paths) == count and all(
            (i == j and cell == "X") or (i != j and bool(re.fullmatch(r"NV\d+", cell)))
            for i, row in enumerate(paths) for j, cell in enumerate(row)
        )

    def nvbandwidth(self):
        count = integer(self.cfg, "gpus_per_node", 1, 128)
        inventory = self.gpu_inventory(count)
        if any(len(inventory.get(host, [])) != count for host in self.host_ids):
            raise ValueError("the selected hosts did not expose the requested GPU count")
        if self.cfg.get("transport") == "nvlink":
            accepted = self.confirm_local_nvlink(inventory) if len(self.nodes) == 1 else self.confirm_nvlink_fabric(count)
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
        measured = []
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
                        measured.append(quantity(metric, unit, value, mode=name,
                            asset_id=ranks[a]["asset_id"], peer_id=ranks[b]["asset_id"],
                            gpu_uuid=ranks[a]["gpu_uuid"], peer_gpu_uuid=ranks[b]["gpu_uuid"]))
        self.result["measurements"] = measured
        self.result["tool_version"] = doc.get("version") or self.result["tool_version"]
        if code == 0 and measured and len(ranks) >= 2 and len({item["asset_id"] for item in ranks.values()}) == len(self.nodes):
            self.result["execution_state"] = "completed"

    def rdma(self):
        if len(self.nodes) != 2:
            raise ValueError("an RDMA pair requires two approved endpoints")
        # 按显式批准的端点部署测试，不沿管理网络自动猜测可用的 RDMA 网卡。
        client, server = self.nodes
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
        args = ["/usr/bin/stdbuf", "-oL", "-eL", path(self.tool["executable"], "RDMA perftest"), *self.tool_args,
                "-p", str(port), "-s", str(size), "-D", str(process_duration), "-f", str(margin), "--report_gbits"]
        server_out = Path("rdma-server.log")
        self.raw_paths.append(server_out)
        with server_out.open("wb") as fd:
            process = subprocess.Popen(self.launch([*args, "-d", server["rdma_device"], "-i", str(integer(server, "rdma_port", 1, 255, 1))], nodes=[server]),
                                       stdout=fd, stderr=subprocess.STDOUT, start_new_session=True)
            try:
                # The peer's printed listen prompt is the evidence that the server reached the requested step.
                deadline = time.monotonic() + min(60, self.timeout - process_duration)
                while "Waiting for client" not in server_out.read_text(errors="replace"):
                    if process.poll() is not None or time.monotonic() >= deadline:
                        raise ValueError("the approved RDMA peer did not enter listen state")
                    time.sleep(0.2)
                data, code = self.execute("rdma-client", self.launch([*args, "-d", client["rdma_device"],
                    "-i", str(integer(client, "rdma_port", 1, 255, 1)), peer_ip], nodes=[client]))
            finally:
                if process.poll() is None:
                    os.killpg(process.pid, signal.SIGTERM)
                    try:
                        process.wait(timeout=5)
                    except subprocess.TimeoutExpired:
                        os.killpg(process.pid, signal.SIGKILL)
                        process.wait()
        measurements, elapsed = parse_rdma(data, size, client["asset"], server["asset"])
        self.result["measurements"] = measurements
        if code == 0 and measurements and elapsed > 0:
            self.result.update(execution_state="completed", elapsed_seconds=elapsed)

    def dcgm(self):
        level = integer(self.cfg, "diagnostic_level", 1, 4, 2)
        duration = integer(self.cfg, "duration_seconds", 0, 86400, 0)
        executable = path(self.tool["executable"], "DCGM")
        # Preserve exit status per node because completed diagnostic findings can produce a nonzero code.
        wrapper = 'printf "HOST %s\n" "$(hostname)"; "$@"; code=$?; printf "KEEL_STATUS %s\n" "$code"; exit "$code"'
        command = self.launch(["/bin/sh", "-c", wrapper, "dcgm", executable, "diag", "-r", str(level), "-j", *self.tool_args],
                              label=True, kill_on_bad_exit=False)
        started = time.monotonic()
        while self.dcgm_sweep(command, started + self.timeout):
            self.result["elapsed_seconds"] = time.monotonic() - started
            if self.result["elapsed_seconds"] >= duration:
                self.result["execution_state"] = "completed"
                return
        self.result["elapsed_seconds"] = time.monotonic() - started

    def dcgm_sweep(self, command, deadline):
        output, _ = self.execute("dcgm", command, accepted_codes=range(256), deadline=deadline)
        reported = labelled_host_output(output)
        complete = True
        for node in self.nodes:
            lines = reported.get(short_host(node["host"]), [])
            if not lines or not lines[-1].startswith("KEEL_STATUS "):
                complete = False
                continue
            code = int(lines[-1].split()[1])
            try:
                tests = dcgm_statuses(json.loads("\n".join(lines[:-1])))
            except json.JSONDecodeError:
                complete = False
                continue
            if not any(status in {"PASS", "FAIL"} for status in tests):
                complete = False
                continue
            failures = tests.count("FAIL")
            self.result["measurements"].append(quantity("diagnostic_failures", "count", failures,
                                                       timestamp=now(), asset_id=node["asset"]))
            unavailable = sum(status in {"SKIP", "NOT RUN", "WARN"} for status in tests)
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
        sampling = integer(self.cfg, "sample_interval_seconds", 1, 300, 10)
        if gpu_tasks:
            rank_runner = path(self.tool.get("rank_runner", "/opt/keel/validation/specialist_runner.py"), "Rank runner")
            argv = ["python3", rank_runner, "--telemetry", str(sampling), *argv]
        total = 0
        wall_deadline = time.monotonic() + self.timeout
        while total < minimum and time.monotonic() < wall_deadline:
            output, code = self.execute(self.kind, self.launch(argv, tasks_per_node=gpu_tasks or 1, gpu_per_task=1 if gpu_tasks else None))
            measured, duration = parse_hpl(output)
            self.result["measurements"].extend(measured)
            self.result["measurements"].extend(self.telemetry(output))
            total += duration
            self.result["elapsed_seconds"] = total
            if code or not measured or duration <= 0:
                return
        if total >= minimum:
            self.result["execution_state"] = "completed"

    def telemetry(self, output):
        seen = set()
        samples = []
        for line in output.splitlines():
            if not line.startswith("KEEL_GPU_SAMPLE "):
                continue
            moment, host, gpu, *values = json.loads(line.removeprefix("KEEL_GPU_SAMPLE "))
            asset = self.host_ids.get(short_host(host))
            if not asset or not gpu.startswith("GPU-") or len(values) != len(TELEMETRY):
                continue
            # Multiple local tasks may see the same device, but it contributes one actual observed sample per second.
            key = (moment[:19], gpu)
            if key in seen:
                continue
            seen.add(key)
            for (metric, unit), value in zip(TELEMETRY, values):
                try:
                    samples.append(quantity(metric, unit, value, timestamp=moment, asset_id=asset, gpu_uuid=gpu))
                except ValueError:
                    continue
        return samples

    def fio(self):
        duration = integer(self.cfg, "duration_seconds", 1, 86400)
        complete, elapsed = True, []
        # The installed job file identifies isolated site-approved test storage. No browser-supplied paths are executed.
        for node in self.nodes:
            argv = [path(self.tool["executable"], "fio"), "--readonly", "--output-format=json", "--time_based",
                    f"--runtime={duration}", path(self.tool["job_file"], "fio profile job file")]
            output, code = self.execute("fio", self.launch(argv, nodes=[node]))
            measurements, runtime = parse_fio(output, node["asset"])
            self.result["measurements"].extend(measurements)
            elapsed.append(runtime)
            complete = complete and code == 0 and runtime > 0
        self.result["elapsed_seconds"] = min(elapsed, default=0)
        if complete:
            self.result["execution_state"] = "completed"

    def workload(self):
        # Site-owned workload driver receives approved targets by the scheduler and emits measured-only records.
        duration = integer(self.cfg, "duration_seconds", 1, 86400)
        environment = dict(os.environ, KEEL_VALIDATION_DURATION_SECONDS=str(duration))
        raw, code = self.execute("workload", self.launch([path(self.tool["executable"], "workload driver"), *self.tool_args]),
                                 environment=environment)
        report = json.loads(raw)
        self.result["measurements"] = report["measurements"]
        self.result["elapsed_seconds"] = report["elapsed_seconds"]
        if code == 0 and self.result["measurements"]:
            self.result["execution_state"] = "completed"

    def finish(self):
        self.result["observed_at"] = now()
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
    task_hosts = {}
    output = {}
    for line in data.splitlines():
        match = re.fullmatch(r"\s*(\d+):\s*(.*)", line)
        if not match:
            continue
        task, value = match.groups()
        if value.startswith("HOST "):
            task_hosts[task] = short_host(value[5:])
        elif task in task_hosts:
            output.setdefault(task_hosts[task], []).append(value)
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


def dcgm_statuses(doc):
    if isinstance(doc, dict):
        status = str(doc.get("status", "")).upper().replace("_", " ")
        if status in {"PASS", "FAIL", "SKIP", "NOT RUN", "WARN"}:
            return [status]
        if isinstance(doc.get("results"), list) and doc["results"]:
            # Prefer per-entity results so a nested summary cannot count the same error twice.
            return dcgm_statuses(doc["results"])
        return [state for item in doc.values() for state in dcgm_statuses(item)]
    if isinstance(doc, list):
        return [state for item in doc for state in dcgm_statuses(item)]
    return []


def parse_hpl(output):
    token = r"[0-9]+(?:\.[0-9]+)?(?:[Ee][+-]?\d+)?"
    measurements, runtime = [], 0
    for sec, gflops in re.findall(rf"^\s*W\w+\s+(?:\S+\s+)?\d+\s+\d+\s+\d+\s+\d+\s+({token})\s+({token})\s*$", output, re.M):
        measurements.append(quantity("compute_performance", "GFLOP/s", gflops, timestamp=now()))
        runtime += float(sec)
    errors = re.search(r"^\s*(\d+)\s+tests completed and failed residual checks", output, re.M)
    if errors:
        measurements.append(quantity("correctness_errors", "count", int(errors[1]), timestamp=now()))
    else:
        # Some HPL-MxP drivers report one residual decision per solve instead of a total.
        residuals = re.findall(r"^.*(?:residual|\|\|Ax).*(?:\.{2,}|\s)\s*(PASSED|FAILED)\s*$", output, re.I | re.M)
        if residuals:
            measurements.append(quantity("correctness_errors", "count",
                                         sum(item.upper() == "FAILED" for item in residuals), timestamp=now()))
    return measurements, runtime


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
            "dcgm": run.dcgm, "hpl": run.hpl, "hpl_mxp": run.hpl, "fio": run.fio, "workload": run.workload}
    try:
        jobs[run.kind]()
    except KeyboardInterrupt:
        run.result["execution_state"] = "cancelled"
        run.result["events"].append(dict(timestamp=now(), kind="cancelled", message="The site runner interrupted the measurement"))
    except (ValueError, KeyError, OSError, subprocess.TimeoutExpired) as problem:
        run.result["events"].append(dict(timestamp=now(), kind="execution_issue", message=str(problem)[:700]))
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
    else:
        def interrupt_run(_number, _frame):
            raise KeyboardInterrupt

        signal.signal(signal.SIGTERM, interrupt_run)
        main()
