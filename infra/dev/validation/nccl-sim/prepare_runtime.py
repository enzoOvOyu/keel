#!/usr/bin/env python3
"""Prepare a project-scoped SIMULATION ONLY command shim in the local Kestra container."""

import argparse
import json
import os
import subprocess
from pathlib import Path

import requests


ROOT = Path(__file__).resolve().parents[4]
BASE = os.environ.get("KEEL_API_BASE", "http://127.0.0.1:8082/api/v1")
CONTAINER = os.environ.get("KEEL_NCCL_SIM_CONTAINER", "keel-v2-dev-kestra")
PROJECTS = {
    "doc": "b859772a-f2aa-4b6b-bd44-6c9f3b3dbb49",
    "int": "7dd74507-a263-434b-9566-d32597a190cd",
}
SCENARIOS = {"positive", "mixed_p2p_net_ib", "missing_collective_route", "mixed_p2p_shm", "wrong_elements"}


def read_env():
    return {line.split("=", 1)[0]: line.split("=", 1)[1].strip().strip('"\'')
            for line in (ROOT / "infra/dev/.env.bootstrap").read_text().splitlines()
            if "=" in line and not line.startswith("#")}


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("project", choices=PROJECTS)
    parser.add_argument("--scenarios", required=True,
                        help="JSON object mapping exact target CI UUIDs to one fixture scenario")
    args = parser.parse_args()
    project_id = PROJECTS[args.project]
    scenarios = json.loads(args.scenarios)
    if not scenarios or any(s not in SCENARIOS for s in scenarios.values()):
        raise SystemExit("Provide a non-empty map of exact target UUIDs to approved SIM fixture scenarios")

    env = read_env()
    session = requests.Session()
    login = session.post(BASE + "/auth/login", json={"username": env["KEEL_BOOTSTRAP_USERNAME"],
                                                       "password": env["KEEL_BOOTSTRAP_PASSWORD"]}, timeout=10)
    login.raise_for_status()
    csrf = login.json().get("csrf_token") or session.get(BASE + "/auth/session", timeout=10).json()["csrf_token"]
    session.headers.update({"X-Project-ID": project_id, "X-CSRF-Token": csrf})
    project = session.get(BASE + "/projects/" + project_id, timeout=15)
    project.raise_for_status()
    if "模拟" not in project.json().get("name", ""):
        raise SystemExit("Refusing to prepare a fixture outside the named SIM demo project")
    workspace = session.get(BASE + "/validation/professional-tests",
                            params={"workspace": "gpu_communication", "phase": "installed", "limit": 100},
                            timeout=30)
    workspace.raise_for_status()
    workspace = workspace.json()
    if not workspace.get("planning_revision_id") or not workspace.get("actual_revision_id"):
        raise SystemExit("The SIM project has no fixed planning and installation revisions")
    profile = next((p for p in workspace.get("profiles", [])
                    if p.get("kind") == "nccl" and p.get("suite_key") == "b300-sim-demo"), None)
    if not profile or profile.get("configuration", {}).get("transport") != "nvlink":
        raise SystemExit("The exact B300 SIM NCCL profile with NVLink transport is not available")
    targets = {t["id"]: t for t in workspace.get("targets", [])}
    if any(asset not in targets for asset in scenarios):
        raise SystemExit("Every scenario target must be a visible current SIM server target")
    if any(targets[asset].get("expected_gpu_count") != 8 for asset in scenarios):
        raise SystemExit("Every synthetic B300 target must have the exact expected GPU count")

    # Reuse only GPU UUID/BDF identities already recorded in this simulated target's fixed Revision.
    components = []
    cursor = None
    while True:
        params = {"section": "components", "limit": 200}
        if cursor:
            params["cursor"] = cursor
        page = session.get(BASE + f"/cmdb/revisions/{workspace['actual_revision_id']}/engineering",
                           params=params, timeout=30)
        page.raise_for_status()
        document = page.json()
        components.extend(document.get("items", []))
        cursor = document.get("next_cursor")
        if not cursor:
            break
    needed = {target: {item["ci_id"] for item in components
                       if item.get("parent_ci_id") == target and item.get("component_type", "").lower() == "gpu"}
              for target in scenarios}
    refs = []
    cursor = None
    while True:
        params = {"limit": 200}
        if cursor:
            params["cursor"] = cursor
        page = session.get(BASE + f"/cmdb/revisions/{workspace['actual_revision_id']}/external-refs",
                           params=params, timeout=30)
        page.raise_for_status()
        document = page.json()
        refs.extend(document.get("items", []))
        cursor = document.get("next_cursor")
        if not cursor:
            break
    identities = {}
    for target, child_ids in needed.items():
        for child in child_ids:
            values = {ref.get("identifier_type"): ref for ref in refs if ref.get("ci_id") == child}
            gpu, bdf = values.get("gpu_uuid"), values.get("pci_bdf")
            if not gpu or not bdf or gpu.get("verification_state") != "verified" or bdf.get("verification_state") != "verified":
                raise SystemExit(f"Target {target} has an incomplete recorded SIM GPU identity; no fixture prepared")
            identities.setdefault(target, []).append({"gpu_uuid": gpu["identifier_value"],
                                                       "pci_bdf": bdf["identifier_value"]})
        if len(identities.get(target, [])) != 8:
            raise SystemExit(f"Target {target} must resolve exactly eight fixed verified GPU identities")

    runtime = Path("/tmp/keel-b300-demo/nccl-sim") / project_id
    container_runtime = "/tmp/keel-b300-nccl-sim/" + project_id
    runtime.mkdir(parents=True, exist_ok=True)
    hosts = {}
    nodes = {}
    for asset, target in targets.items():
        host = "sim-" + args.project + "-" + asset.replace("-", "")[:12]
        gpus = identities.get(asset)
        if gpus is None:
            # The shim refuses to execute unless a target's exact eight recorded SIM identities are in its map.
            gpus = []
        hosts[host] = {"asset_id": asset, "gpus": gpus, "scenario": scenarios.get(asset, "positive")}
        nodes[asset] = {"host": host}
    marker = {"simulation_only": True, "project_id": project_id, "project_alias": args.project,
              "scenarios": scenarios, "hosts": hosts,
              "warning": "Synthetic fixture output; not physical GPU, NCCL, NVLink, or acceptance evidence."}
    (runtime / "SIMULATION_ONLY.json").write_text(json.dumps(marker, indent=2) + "\n")
    (runtime / "fake_srun.py").write_bytes((ROOT / "infra/dev/validation/nccl-sim/fake_srun.py").read_bytes())
    (runtime / "specialist_runner.py").write_bytes((ROOT / "infra/dev/validation/specialist_runner.py").read_bytes())
    (runtime / "srun").write_text(
        "#!/usr/bin/env python3\nimport runpy\nrunpy.run_path(" + repr(container_runtime + "/fake_srun.py") + ", run_name='__main__')\n")
    (runtime / "srun").chmod(0o755)
    binary_dir = runtime / "nccl-bin"
    binary_dir.mkdir(exist_ok=True)
    (binary_dir / "all_reduce_perf").write_text("SIMULATION ONLY placeholder; fake_srun.py intercepts execution\n")
    site = {"projects": {project_id: {
        "srun": container_runtime + "/srun", "launcher_args": [], "nodes": nodes,
        "tools": {"nccl": {"version": "SIMULATION ONLY / Keel NCCL contract fixture v1",
                            "binary_dir": container_runtime + "/nccl-bin", "timeout_seconds": 30,
                            "environment": {"NCCL_DEBUG": "INFO"}}}
    }}}
    (runtime / "site.json").write_text(json.dumps(site, indent=2) + "\n")
    (runtime / "container_paths.json").write_text(json.dumps({"container": CONTAINER,
        "runtime": container_runtime, "site_file": container_runtime + "/site.json",
        "runner": container_runtime + "/specialist_runner.py", "flow_id": "b300_nccl_sim_contract"}, indent=2) + "\n")

    subprocess.run(["docker", "exec", CONTAINER, "mkdir", "-p", container_runtime + "/nccl-bin"], check=True)
    for filename in ("SIMULATION_ONLY.json", "fake_srun.py", "specialist_runner.py", "srun", "site.json"):
        subprocess.run(["docker", "cp", str(runtime / filename), f"{CONTAINER}:{container_runtime}/{filename}"], check=True)
    subprocess.run(["docker", "cp", str(binary_dir / "all_reduce_perf"),
                    f"{CONTAINER}:{container_runtime}/nccl-bin/all_reduce_perf"], check=True)
    subprocess.run(["docker", "exec", CONTAINER, "chmod", "+x", container_runtime + "/srun"], check=True)
    print(json.dumps({"simulation_only": True, "project_id": project_id,
        "targets": len(targets), "scenario_targets": scenarios,
        "profile_id": profile["id"], "planning_revision_id": workspace["planning_revision_id"],
        "actual_revision_id": workspace["actual_revision_id"],
        "runtime": str(runtime), "kestra_container": CONTAINER}, ensure_ascii=False))


if __name__ == "__main__":
    main()
