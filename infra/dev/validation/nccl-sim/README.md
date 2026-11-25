# NCCL/NVLink isolated simulator

This fixture exercises the Validation specialist runner and its normal Kestra/API result path without NVIDIA hardware. It is synthetic contract evidence only. It must not be used for field acceptance, installed-fact ingestion, or claims about real NCCL throughput or NVLink transport.

The current host has no NVIDIA driver utility, `/dev/nvidia*` devices, or NVIDIA PCI device. Its only display adapter is an Amazon virtual VGA. DGX B300 project assets and Redfish simulator data are planning/test records; they do not provide executable GPU hardware.

`fake_srun.py` stands in for Slurm and emits conspicuously synthetic GPU inventory, topology and NCCL output. GPU UUIDs are deterministic UUIDv5 fixtures. Each run artifact contains `SIMULATION ONLY`; the configured tool version has the same marker. The transport fixtures cover pure P2P, a mixed P2P plus NET path, and correct transport with nonzero wrong-elements.

The positive simulator case checks parser and evaluation structure only. The mixed-path case must be incomplete because NVLink was not the exclusive observed transport. The wrong-elements case must be a difference. The API runs are restricted to the two existing `模拟` projects:

- DOC: `b859772a-f2aa-4b6b-bd44-6c9f3b3dbb49`
- INT: `7dd74507-a263-434b-9566-d32597a190cd`

The QA launcher must save each existing `validation.specialist.v1` Flow binding, use a project-local Flow with this fixture path and one exact server CI, then restore that binding. Never launch the suite for all targets. Never create a delivery/signoff record from these results. Any API records remain inside these explicitly simulated projects and must retain the simulation marker.

## Local parser check

Run `python3 infra/dev/validation/nccl-sim/test_runner.py`. It runs the real `specialist_runner.py` against this fake launcher, checks the pure P2P case completes, checks mixed P2P/NET is unverified, and checks NCCL correctness errors remain visible. No API or project state is changed by this check.

## Kestra/API contract check

`prepare_runtime.py` reads the selected project's fixed Validation workspace and CMDB Revision, confirms the B300 SIM profile and eight expected GPUs, and copies the runner plus a per-project shim into the local Kestra container under `/tmp`. The shim reuses only the eight verified GPU UUID/PCI BDF identities already recorded for each selected target. The generated tool version, Flow description, manifest, and task logs all say `SIMULATION ONLY`.

The optional local launcher creates or reuses the namespaced Flow `b300_nccl_sim_contract`, saves the existing specialist binding, binds only the selected SIM project, and starts normal Validation professional tests for the listed exact targets. It restores the old binding in `finally`; the saved SIM Flow stays unbound for audit. It never launches a whole suite or the acceptance/signoff API. SIM Validation run records remain in the two SIM projects and carry a synthetic tool-version marker. If this Flow ID already exists with different source, the launcher stops without overwriting it. Its runtime copies live under a dedicated `/tmp/keel-b300-nccl-sim/<project UUID>` path, separate from the existing Fabric/Provision demo fixtures.

Example for the DOC project's positive and correctness-negative paths:

```sh
python3 infra/dev/validation/nccl-sim/prepare_runtime.py doc --scenarios '{"06ff56b7-7889-4b75-9007-c9f093e15c86":"positive","0a37652a-3d94-42aa-a076-513079521ee2":"wrong_elements","13a10476-e26e-4fda-a692-f704b2759a7c":"mixed_p2p_net_ib","181305b3-d6d0-4392-92d0-0becaf5fca39":"missing_collective_route"}'
python3 infra/dev/validation/nccl-sim/run_api_cases.py doc --cases '{"06ff56b7-7889-4b75-9007-c9f093e15c86":"positive","0a37652a-3d94-42aa-a076-513079521ee2":"wrong_elements","13a10476-e26e-4fda-a692-f704b2759a7c":"mixed_p2p_net_ib","181305b3-d6d0-4392-92d0-0becaf5fca39":"missing_collective_route"}'
```

The INT project's unknown-channel negative case uses target `00c94aef-a06b-49dc-92ad-36113d429ef8` with scenario `mixed_p2p_shm`. The API summary and full test results are kept in `/tmp/keel-b300-demo/nccl-sim/<project UUID>/`.
