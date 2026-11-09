# Provision — Discovery-driven Bare-metal Installation Product

**Approved future product direction｜Detailed implementation design deferred until real hardware environment is available**

## 1. Product positioning

Provision is the future real-hardware installation and lifecycle delivery product. It consumes Kickoff's target preparation and CMDB planned/model facts, connects to actual servers/BMC/boot infrastructure, discovers the real hardware/software state, performs supported installation actions and records results back to CMDB.

Do not freeze vendor, OS, BIOS, firmware, GPU driver, NIC/HCA/OFED, DPU/DOCA or PXE compatibility matrices before the actual hardware and software environment is selected and tested.

The first design principle is discovery and evidence, not assumed static compatibility.

## 2. Lifecycle
`Kickoff Provision Input → Hardware/BMC Discovery → Actual Inventory → Compatibility Evaluation → Install Plan → Preflight → Execution via Kestra → Post-install Discovery → CMDB Enrichment → Delivery Evidence`

The sequence can branch by device role and supported mechanism. Some devices may be inventory-only or manually assisted in the first release.

## 3. Device coverage
Must be able to represent:
- H200/B200/B300 HGX/DGX/OEM GPU servers.
- GB200/GB300 compute trays when supported by vendor workflows.
- ordinary storage servers.
- management/control-plane/login/provisioning servers.
- other rack servers and appliances only when real adapters and procedures exist.

A storage server must not receive GPU driver steps by default. An OOB switch must not be treated as a Linux compute server.

## 4. Discovery-first model
Provision discovers and records actual values where available:
- BMC type/address/firmware and management reachability.
- System manufacturer/model/SN.
- CPU, DIMM, GPU, NIC/HCA, DPU, storage, PSU and component identities.
- BIOS version/settings where readable.
- GPU/NIC/DPU firmware.
- OS family/version/kernel.
- GPU driver/CUDA.
- NIC/HCA driver/OFED.
- DPU/DOCA.
- boot mode and install capabilities.
- network interfaces/MAC/IP and link state.

Each observation records collector, adapter/command version, source, timestamp, raw evidence reference, normalized value and confidence/verification state. Unknown/not-supported is distinct from empty or failed collection.

## 5. CMDB write-back
Provision writes actual observations through CMDB domain APIs. It never overwrites Kickoff planned values or Model expected structure.

Examples:
- planned GPU count 8 / expected 8 / observed 8;
- expected NIC model X / observed NIC model Y;
- planned BIOS baseline A / observed BIOS B;
- target OS Ubuntu version X / observed installed OS version Y.

Provision owns install plan, execution stage and result state. CMDB owns persistent hardware identity and observed inventory facts.

## 6. Install profiles and compatibility
Profiles should emerge from tested real environment:
- OS/image references;
- boot mechanism;
- BIOS/firmware;
- GPU software;
- NIC/HCA/OFED;
- DPU/DOCA;
- storage boot and RAID;
- post-install validation.

Compatibility is evidence-backed and versioned. Initial implementation must allow unknown and manual review. Do not invent universal compatibility tables.

## 7. Execution
- Kestra is the execution foundation.
- Provision owns business plan, target groups, preflight, rollout policy and installation result.
- Kestra owns workflow runtime, workers, scheduling and execution logs.
- Keel adapter handles permissions, invocation, status/output synchronization and idempotency.
- Device/role-specific task templates are added only after validated procedures exist.

## 8. UI direction
- Installation overview.
- Device discovery and inventory.
- Compatibility findings.
- Install plans and target groups.
- Preflight.
- Execution timeline and per-device results.
- CMDB observation history.

Show unknown capabilities and unsupported operations honestly. Avoid forcing all device classes into a single installation wizard.

## 9. Design freeze conditions
The detailed Provision execution design is frozen only after:
1. Real server/BMC hardware is available.
2. Supported vendors and models are selected.
3. OS/image source is selected.
4. PXE/boot architecture is tested.
5. GPU/NIC/DPU/firmware collection mechanisms are verified.
6. Kestra tasks are tested against actual equipment.
7. Post-install acceptance checks are agreed.

Until then, this document is a product direction and data contract, not a final vendor-specific runbook.
