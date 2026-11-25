#!/usr/bin/env python3
"""Synthetic Slurm/NVIDIA command shim for the isolated Validation fixture."""

import json
import sys
from pathlib import Path


def fail(message):
    print(f"SIMULATION ONLY: {message}", file=sys.stderr)
    return 2


def main():
    root = Path(__file__).resolve().parent
    marker = root / "SIMULATION_ONLY.json"
    if not marker.is_file():
        return fail("fixture marker missing; refusing to emulate hardware")
    fixture = json.loads(marker.read_text())
    if fixture.get("simulation_only") is not True or fixture.get("project_id") not in {
        "b859772a-f2aa-4b6b-bd44-6c9f3b3dbb49",
        "7dd74507-a263-434b-9566-d32597a190cd",
    }:
        return fail("fixture scope is not an approved B300 SIM demo project")
    args = sys.argv[1:]
    hosts = []
    label = "--label" in args
    for item in args:
        if item.startswith("--nodelist="):
            hosts = item.split("=", 1)[1].split(",")
    command_index = next((i for i, item in enumerate(args) if not item.startswith("-") and item not in ("")), len(args))
    command = args[command_index:]
    if not hosts or not command:
        return fail("unexpected simulated launcher arguments")
    if any(host not in fixture.get("hosts", {}) for host in hosts):
        return fail("launcher requested a host outside the synthetic target map")

    def emit(line, task=0):
        print(f"{task}: {line}" if label else line)

    if command[0] == "/bin/sh":
        # SpecialistRun.gpu_inventory() asks this shell to print hostname and nvidia-smi.
        for host in hosts:
            gpus = fixture["hosts"][host]["gpus"]
            emit("HOST " + host)
            for gpu in gpus:
                emit(f"{gpu['pci_bdf']}, {gpu['gpu_uuid']}")
        return 0
    if Path(command[0]).name == "nvidia-smi" and command[1:] == ["topo", "-m"]:
        gpu_count = len(fixture["hosts"][hosts[0]]["gpus"])
        header = "        " + " ".join(f"GPU{i}" for i in range(gpu_count)) + " CPU Affinity NUMA Affinity"
        print(header)
        for i in range(gpu_count):
            cells = ["X" if i == j else "NV4" for j in range(gpu_count)]
            print(f"GPU{i} " + " ".join(cells) + " 0-31 0")
        return 0
    if Path(command[0]).name == "nvidia-smi" and command[1:] == ["-q"]:
        # This fixture is currently single-node. Cross-node NVML fabric membership is deliberately not emulated.
        return fail("cross-node NVML Fabric evidence is not implemented")
    if Path(command[0]).name == "all_reduce_perf":
        if len(hosts) != 1:
            return fail("contract fixture supports one explicitly selected target per run")
        scenario = fixture["hosts"][hosts[0]].get("scenario", "positive")
        rank = 0
        for host in hosts:
            for index, gpu in enumerate(fixture["hosts"][host]["gpus"]):
                emit(f"# Rank {rank} Group 0 Pid {1000+rank} on {host} device {index} [{gpu['pci_bdf']}]")
                rank += 1
        if scenario == "missing_collective_route":
            emit("NCCL INFO NET/IB : Using mlx5_0:1")
        else:
            emit("NCCL INFO Channel 00 : 0[17000] -> 1[18000] via P2P/IPC")
        if scenario == "mixed_p2p_net_ib":
            emit("NCCL INFO Channel 01 : 0[17000] -> 1[18000] via NET/IB/0")
        elif scenario == "mixed_p2p_net_socket":
            emit("NCCL INFO Channel 01 : 0[17000] -> 1[18000] via NET/Socket/0")
        elif scenario == "mixed_p2p_shm":
            emit("NCCL INFO Channel 01 : 0[17000] -> 1[18000] via SHM")
        elif scenario == "net_ib_only":
            emit("NCCL INFO Channel 00 : 0[17000] -> 1[18000] via NET/IB/0")
        tool_args = command[1:]
        sizes = [int(tool_args[i + 1]) for i, value in enumerate(tool_args[:-1]) if value == "-b"]
        ends = [int(tool_args[i + 1]) for i, value in enumerate(tool_args[:-1]) if value == "-e"]
        # Production runner collapses geometric sweeps to -b first -e last -f factor.
        low = sizes[0] if sizes else 1024
        high = ends[-1] if ends else low
        factor = next((int(tool_args[i + 1]) for i, value in enumerate(tool_args[:-1]) if value == "-f"), 0)
        measured_sizes = [low]
        while factor > 1 and measured_sizes[-1] < high:
            measured_sizes.append(measured_sizes[-1] * factor)
        if measured_sizes[-1] != high:
            measured_sizes.append(high)
        wrong = 1 if scenario == "wrong_elements" else 0
        for size in measured_sizes:
            count = max(1, size // 4)
            print(f"{size} {count} float sum 0 2.0 25.0 42.0 {wrong} 2.1 23.0 40.0 {wrong}")
        print("# Out of bounds values : 0")
        print("SIMULATION ONLY: synthetic NCCL table and transport lines; no GPU communication was run")
        return 0
    return fail("unexpected command; this fixture only supports inventory, local topology, and all_reduce_perf")


if __name__ == "__main__":
    raise SystemExit(main())
