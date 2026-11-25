#!/usr/bin/env python3
"""Run marked NCCL contract cases through project Flow Binding, Kestra and Validation API."""

import argparse
import json
import os
import time
from pathlib import Path

import requests


ROOT = Path(__file__).resolve().parents[4]
BASE = os.environ.get("KEEL_API_BASE", "http://127.0.0.1:8082/api/v1")
PROJECTS = {
    "doc": "b859772a-f2aa-4b6b-bd44-6c9f3b3dbb49",
    "int": "7dd74507-a263-434b-9566-d32597a190cd",
}
FLOW_ID = "b300_nccl_sim_contract"
TASK_KEY = "validation.specialist.v1"
EXPECTED = {"positive": "passed", "wrong_elements": "difference",
            "mixed_p2p_net_ib": "insufficient_evidence",
            "missing_collective_route": "insufficient_evidence",
            "mixed_p2p_shm": "insufficient_evidence"}


def credentials():
    return {line.split("=", 1)[0]: line.split("=", 1)[1].strip().strip('"\'')
            for line in (ROOT / "infra/dev/.env.bootstrap").read_text().splitlines()
            if "=" in line and not line.startswith("#")}


def flow_source(namespace, runtime):
    runner = runtime["runner"]
    site = runtime["site_file"]
    return f'''id: {FLOW_ID}
namespace: {namespace}
description: SIMULATION ONLY. Synthetic NCCL and NVLink contract fixture; never use for field acceptance.
inputs:
  - id: keel_request
    type: JSON
tasks:
  - id: measure
    type: io.kestra.plugin.scripts.shell.Commands
    taskRunner:
      type: io.kestra.plugin.core.runner.Process
    timeout: PT10M
    env:
      KEEL_SPECIALIST_REQUEST_B64: "{{{{ inputs.keel_request | toJson | base64encode }}}}"
      KEEL_VALIDATION_SITE_FILE: {site}
    commands:
      - python3 {runner}
    outputFiles:
      - qualification.log
      - qualification-measurements.ndjson
outputs:
  - id: keel_specialist_result
    type: JSON
    value: "{{{{ outputs.measure.vars.report }}}}"
  - id: keel_specialist_artifact
    type: STRING
    value: "{{{{ outputs.measure.outputFiles['qualification.log'] }}}}"
  - id: keel_specialist_measurements
    type: STRING
    value: "{{{{ outputs.measure.outputFiles['qualification-measurements.ndjson'] }}}}"
'''


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("project", choices=PROJECTS)
    parser.add_argument("--cases", required=True, help="JSON object mapping exact target CI UUIDs to fixture scenarios")
    parser.add_argument("--timeout", type=int, default=240)
    args = parser.parse_args()
    project_id = PROJECTS[args.project]
    cases = json.loads(args.cases)
    if not cases or any(s not in EXPECTED for s in cases.values()):
        raise SystemExit("Use a non-empty map of exact targets to supported SIMULATION ONLY cases")
    runtime_dir = Path("/tmp/keel-b300-demo/nccl-sim") / project_id
    runtime = json.loads((runtime_dir / "container_paths.json").read_text())
    marker = json.loads((runtime_dir / "SIMULATION_ONLY.json").read_text())
    if marker.get("simulation_only") is not True or marker.get("project_id") != project_id or marker.get("scenarios") != cases:
        raise SystemExit("Runtime fixture marker/scope differs from the requested project cases; prepare it again first")

    env = credentials()
    session = requests.Session()
    auth = session.post(BASE + "/auth/login", json={"username": env["KEEL_BOOTSTRAP_USERNAME"],
                                                     "password": env["KEEL_BOOTSTRAP_PASSWORD"]}, timeout=10)
    auth.raise_for_status()
    csrf = auth.json().get("csrf_token") or session.get(BASE + "/auth/session", timeout=10).json()["csrf_token"]
    session.headers.update({"X-Project-ID": project_id, "X-CSRF-Token": csrf})

    def call(method, path, **kwargs):
        result = session.request(method, BASE + path, timeout=kwargs.pop("timeout", 30), **kwargs)
        try:
            payload = result.json()
        except ValueError:
            payload = {"message": result.text[:500]}
        if not result.ok:
            raise RuntimeError(f"{method} {path} HTTP {result.status_code}: {payload.get('code', '')} {payload.get('message', '')}")
        return payload

    project = call("GET", "/projects/" + project_id)
    if "模拟" not in project.get("name", ""):
        raise SystemExit("Refusing to run outside the exact SIM demo project")
    workspace = call("GET", "/validation/professional-tests",
                     params={"workspace": "gpu_communication", "phase": "installed", "limit": 100})
    profile = next(p for p in workspace["profiles"]
                   if p.get("kind") == "nccl" and p.get("suite_key") == "b300-sim-demo")
    if profile.get("configuration", {}).get("transport") != "nvlink":
        raise SystemExit("Refusing to run a profile without its approved NVLink assertion")
    if any(target not in {t["id"] for t in workspace.get("targets", [])} for target in cases):
        raise SystemExit("Case includes a target outside the current fixed project workspace")
    paths = json.loads((runtime_dir / "container_paths.json").read_text())
    source = flow_source("keel.p" + project_id.replace("-", ""), paths)

    # GET is authoritative: create once, then version-check any fixture-source update.
    existing = session.get(BASE + f"/flows/workbench/flows/{FLOW_ID}", timeout=30)
    if existing.status_code == 404:
        flow = call("POST", "/flows/workbench/flows", json={"source": source,
                     "change_note": "SIMULATION ONLY NCCL contract fixture"})
    else:
        existing.raise_for_status()
        document = call("GET", f"/flows/workbench/flows/{FLOW_ID}/source")
        if document.get("source") == source:
            flow = call("GET", f"/flows/workbench/flows/{FLOW_ID}")
        else:
            raise SystemExit(f"Project Flow ID {FLOW_ID} already exists with different source; refusing to overwrite it")
    revision = flow.get("revision")
    if not isinstance(revision, int) or revision < 1:
        raise RuntimeError("Saved simulation Flow did not return a fixed revision")

    binding_page = call("GET", "/flows/bindings", params={"limit": 100})
    current = next((b for b in binding_page.get("items", []) if b.get("task_key") == TASK_KEY), None)
    if not current or current.get("project_id") != project_id or not current.get("namespace", "").startswith("keel.p"):
        raise SystemExit("Could not verify the existing project-local specialist binding")
    binding_path = runtime_dir / "original-binding.json"
    if current.get("flow_id") != FLOW_ID:
        if not current.get("flow_id", "").startswith("keel_b300_sim_demo"):
            raise SystemExit("Refusing to replace a project binding that is not the existing B300 SIM fixture")
        binding_path.write_text(json.dumps(current, indent=2) + "\n")
    else:
        if not binding_path.is_file():
            raise SystemExit("Simulation Flow is already bound but its saved original binding is missing")
        current = json.loads(binding_path.read_text())

    def bind(flow_id, flow_revision):
        latest = call("GET", "/flows/bindings", params={"limit": 100})
        binding = next(b for b in latest.get("items", []) if b.get("task_key") == TASK_KEY)
        return call("PUT", "/flows/bindings", json={"task_key": TASK_KEY, "flow_id": flow_id,
                                                       "flow_revision": flow_revision},
                    headers={"If-Match": f'"{binding["binding_revision"]}"'})

    changed = False
    results = []
    try:
        changed = True
        bind(FLOW_ID, revision)
        for index, (asset, scenario) in enumerate(cases.items()):
            body = {"profile_id": profile["id"], "scope": {"type": "project"},
                    "target_ids": [asset], "planning_revision_id": workspace["planning_revision_id"],
                    "actual_revision_id": workspace["actual_revision_id"], "phase": "installed"}
            key = f"sim-nccl-contract-{args.project}-{scenario}-{asset}"
            created = call("POST", "/validation/professional-tests", json=body,
                           headers={"Idempotency-Key": key}, timeout=60)
            deadline = time.monotonic() + args.timeout
            item = created
            while time.monotonic() < deadline:
                item = call("GET", f"/validation/professional-tests/{created['id']}", timeout=30)
                if item.get("state") in {"passed", "difference", "insufficient_evidence", "failed", "cancelled"}:
                    break
                time.sleep(2)
            result = item.get("result") or {}
            summary = {"scenario": scenario, "test_id": item.get("id"), "state": item.get("state"),
                       "execution_status": item.get("execution_status"), "tool_version": result.get("tool_version"),
                       "execution_state": result.get("execution_state"), "ranks": len(result.get("ranks") or []),
                       "events": result.get("events"), "expected_state": EXPECTED[scenario],
                       "evaluations": item.get("evaluations")}
            if not str(summary.get("tool_version", "")).startswith("SIMULATION ONLY"):
                raise RuntimeError("The run lost its explicit synthetic tool-version marker")
            if summary["state"] != EXPECTED[scenario]:
                raise RuntimeError(f"Scenario {scenario} expected {EXPECTED[scenario]}, got {summary['state']}")
            if scenario == "positive" and (result.get("execution_state") != "completed" or len(result.get("ranks") or []) != 8):
                raise RuntimeError("Positive contract case lacks the complete synthetic rank set")
            if scenario == "wrong_elements" and not any(
                e.get("criterion", {}).get("metric") == "wrong_elements" and e.get("status") == "difference"
                for e in item.get("evaluations", [])):
                raise RuntimeError("Wrong-elements case did not become a correctness difference")
            if scenario in {"mixed_p2p_net_ib", "missing_collective_route", "mixed_p2p_shm"} and not any(
                e.get("kind") == "transport_unverified" for e in result.get("events", [])):
                raise RuntimeError("Missing/mixed collective route was not retained as transport-unverified")
            results.append(summary)
            (runtime_dir / f"api-result-{index + 1}.json").write_text(json.dumps(item, ensure_ascii=False, indent=2) + "\n")
            print(json.dumps({key: value for key, value in summary.items() if key != "evaluations"}, ensure_ascii=False))
    finally:
        if changed:
            restored = bind(current["flow_id"], current["flow_revision"])
            (runtime_dir / "binding-restored.json").write_text(json.dumps(restored, indent=2) + "\n")
    (runtime_dir / "api-summary.json").write_text(json.dumps({"simulation_only": True,
        "project_id": project_id, "flow_id": FLOW_ID, "flow_revision": revision,
        "binding_restored": True, "cases": results}, ensure_ascii=False, indent=2) + "\n")


if __name__ == "__main__":
    main()
