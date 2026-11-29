#!/usr/bin/env python3
"""Run the production specialist runner against explicitly synthetic NCCL command output."""

import hashlib
import json
import os
import runpy
import subprocess
import sys
import tempfile
import uuid
from pathlib import Path


ROOT = Path(__file__).resolve().parents[4]
RUNNER = ROOT / "infra/dev/validation/specialist_runner.py"
FAKE = Path(__file__).with_name("fake_srun.py")
PROJECT = "b859772a-f2aa-4b6b-bd44-6c9f3b3dbb49"
ASSET = "fad51c1c-24e0-41d7-b526-9f4b035953ed"
PLAN = "97a22f31-920f-4da0-9da7-ebcd254d8de2"
ACTUAL = "9c64c8cb-94f2-4459-8e4e-04361dfabc56"
PROFILE = "12cac9c1-74ee-5709-93c4-c7c379d52358"


def execute(scenario):
    with tempfile.TemporaryDirectory(prefix="keel-nccl-sim-") as directory:
        root = Path(directory)
        fake = root / "srun"
        fake_script = root / "fake_srun.py"
        fake_script.write_bytes(FAKE.read_bytes())
        # The shim and its marker live together in this temporary directory.
        fake.write_text(f"#!/usr/bin/env python3\nimport runpy\nrunpy.run_path({str(fake_script)!r}, run_name='__main__')\n")
        fake.chmod(0o755)
        binary_dir = root / "bin"
        binary_dir.mkdir()
        (binary_dir / "all_reduce_perf").write_text("SIMULATION ONLY placeholder; never executed directly\n")
        host = "sim-b300-node"
        gpus = []
        for index in range(8):
            value = uuid.uuid5(uuid.NAMESPACE_URL, f"keel-nccl-sim:{PROJECT}:{ASSET}:{index}")
            gpus.append({"gpu_uuid": f"GPU-{value}", "pci_bdf": f"0000:{0x17+index:02x}:00.0"})
        manifest = root / "SIMULATION_ONLY.json"
        manifest.write_text(json.dumps({"simulation_only": True, "project_id": PROJECT,
            "scenario": scenario, "hosts": {host: {"gpus": gpus, "scenario": scenario}}}))
        site = root / "site.json"
        site.write_text(json.dumps({"projects": {PROJECT: {
            "srun": str(fake), "launcher_args": [],
            "nodes": {ASSET: {"host": host}},
            "tools": {"nccl": {"version": "SIMULATION ONLY / NCCL fixture v1",
                "binary_dir": str(binary_dir), "timeout_seconds": 10,
                "environment": {"KEEL_NCCL_SIMULATION_MANIFEST": str(manifest)}}}
        }}}))
        cfg = {"collective": "all_reduce", "message_sizes": [1024, 4096, 16384],
               "gpus_per_node": 8, "iterations": 2, "warmup_iterations": 0,
               "transport": "nvlink"}
        request = {"project_id": PROJECT, "target_assets": [ASSET], "parameters": {
            "kind": "nccl", "protocol_revision_id": PROFILE, "parameter_digest": "a" * 64,
            "planning_revision_id": PLAN, "actual_revision_id": ACTUAL, "configuration": cfg}}
        env = dict(os.environ, KEEL_SPECIALIST_REQUEST_B64=__import__("base64").b64encode(
            json.dumps(request).encode()).decode(), KEEL_VALIDATION_SITE_FILE=str(site))
        run = subprocess.run([sys.executable, str(RUNNER)], cwd=root, env=env, text=True,
                             stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=30)
        result_line = next((line[2:-2] for line in run.stdout.splitlines()
                            if line.startswith("::") and line.endswith("::")), None)
        if run.returncode or result_line is None:
            raise AssertionError(f"runner did not emit its report ({scenario}): {run.stdout[-2000:]}")
        envelope = json.loads(result_line)
        report = envelope["outputs"]["report"]
        log = (root / "qualification.log").read_text()
        if "SIMULATION ONLY" not in log or not report["tool_version"].startswith("SIMULATION ONLY"):
            raise AssertionError(f"synthetic provenance marker was lost: version={report['tool_version']!r}, events={report['events']!r}, log_tail={log[-300:]!r}")
        digest = hashlib.sha256((root / "qualification-measurements.ndjson").read_bytes()).hexdigest()
        if digest != report["measurement_sha256"]:
            raise AssertionError("measurement artifact digest mismatch")
        return report


def check_rack_registration():
    specialist = runpy.run_path(str(RUNNER))["SpecialistRun"]
    runner = specialist.__new__(specialist)
    runner.nodes = ["tray-a", "tray-b"]
    runner.host_ids = {"tray-a": "a", "tray-b": "b"}
    inventory = {host: [("0000:21:00.0", f"GPU-{uuid.uuid5(uuid.NAMESPACE_DNS, host)}")]
                 for host in runner.nodes}
    report = []
    for task, (host, [(bdf, gpu)]) in enumerate(inventory.items()):
        lines = [f"HOST {host}", f"GPU 0000{bdf.upper()}", f"    GPU UUID : {gpu}",
                 "    Fabric", "        State : Completed", "        Status : Success",
                 "        Clique ID : 0", "        ClusterUUID : d4f90224-c577-43b5-859d-f623224d7949",
                 "        Health", "            Summary : Healthy", "    ECC Errors", "        Status : false"]
        report.extend(f"{task}: {line}" for line in lines)
    fixture = "\n".join(report)
    runner.launch = lambda command, **_: command

    def verdict(text):
        runner.execute = lambda *_: (text, 0)
        return runner.confirm_nvlink_fabric(inventory)

    assert verdict(fixture)
    assert not verdict(fixture.replace("Clique ID : 0", "Clique ID : 1", 1))
    assert not verdict(fixture.replace("Summary : Healthy", "Summary : Limited Capacity", 1))
    assert not verdict(fixture.replace("HOST tray-b", "HOST unrelated", 1))
    assert not verdict(fixture.replace(inventory["tray-b"][0][1], inventory["tray-a"][0][1], 1))


def main():
    check_rack_registration()
    positive = execute("positive")
    assert positive["execution_state"] == "completed", positive
    assert len(positive["ranks"]) == 8, len(positive["ranks"])
    assert any(e["kind"] == "transport_verified" and e["message"] == "nvlink" for e in positive["events"])
    assert not any(e["kind"] == "transport_unverified" for e in positive["events"])
    mixed = execute("mixed_p2p_net_ib")
    assert mixed["execution_state"] != "completed", mixed["execution_state"]
    assert any(e["kind"] == "transport_unverified" for e in mixed["events"]), mixed["events"]
    missing = execute("missing_collective_route")
    assert missing["execution_state"] != "completed", missing["execution_state"]
    assert any(e["kind"] == "transport_unverified" for e in missing["events"]), missing["events"]
    mixed_shm = execute("mixed_p2p_shm")
    assert mixed_shm["execution_state"] != "completed", mixed_shm["execution_state"]
    assert any(e["kind"] == "transport_unverified" for e in mixed_shm["events"]), mixed_shm["events"]
    wrong = execute("wrong_elements")
    assert wrong["execution_state"] == "completed", wrong["execution_state"]
    assert any(m["metric"] == "wrong_elements" and m["value"] == 1 for m in wrong["measurements"])
    print(json.dumps({"simulation_only": True,
                      "positive": {"state": positive["execution_state"], "rank_count": len(positive["ranks"])},
                      "mixed_p2p_net_ib": {"state": mixed["execution_state"],
                                           "transport_unverified": any(e["kind"] == "transport_unverified" for e in mixed["events"])},
                      "missing_collective_route": {"state": missing["execution_state"],
                                                   "transport_unverified": any(e["kind"] == "transport_unverified" for e in missing["events"])},
                      "mixed_p2p_shm": {"state": mixed_shm["execution_state"],
                                        "transport_unverified": any(e["kind"] == "transport_unverified" for e in mixed_shm["events"])},
                      "wrong_elements": {"state": wrong["execution_state"],
                                         "observed_nonzero": any(m["metric"] == "wrong_elements" and m["value"] == 1 for m in wrong["measurements"])}}))


if __name__ == "__main__":
    main()
