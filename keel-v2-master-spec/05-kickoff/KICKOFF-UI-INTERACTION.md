# Kickoff UI/UX Interaction Contract

All pages MUST conform to `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md`. This file only defines Kickoff-specific workflows. Kickoff is backend-heavy and interaction-light.

## Navigation
Four entries only:
1. Overview
2. Import
3. Scenario Preparation (Topology / Fabric / Provisioning tabs)
4. Publish

No independent CMDB portal, data quality center, change center, agent chat, rule editor or workflow builder.

## Overview
- Compact project summary.
- Import progress.
- Topology/Network/Provisioning readiness.
- Only actionable blockers and next actions.
- No oversized KPI dashboard.

## Import
- Multi-file upload with clear file type/size guidance.
- Import mode: initial/full, incremental, reconcile.
- Show staged progress: inspect, parse, normalize, match, validate, review, commit.
- Normal records auto-process; only exceptions enter review.
- Group exceptions by issue type/model/device group/field.
- Evidence preview shows file, sheet, row/cell and original value.
- Batch accept/reject/fix where semantically safe.
- Partial success clearly reports committed, pending and failed counts.
- Retry resumes from safe checkpoint; duplicate submit is idempotent.

## Scenario Preparation
### Topology
- Use the Topology module implemented after CMDB/Kickoff. Kickoff only shows readiness summary and links to topology review; it does not embed or rebuild topology visualization.
- No topology canvas or rack editor in Kickoff.

### Network
- Import IP plan.
- Auto-match by internal ID/SN/name/MAC evidence in priority order.
- Show unmatched/conflicting rows grouped.
- Batch assign network/profile/interface/IP.
- MAC is interface identity; do not require manual MAC entry if discovery/model source supplies it.
- IP conflicts are deterministic errors, not AI judgments.
- Do not duplicate Fabric network intent UI.

### Provisioning
- Select a Provision-owned profile/image reference.
- Group devices by compatible model/hardware/network requirements.
- Apply inherited profile to group.
- Display only exception devices and fields.
- Device override stores only changed fields, not full copied profile.
- Kickoff does not run PXE or installation jobs.

## Publish
- Show per-scenario readiness and blocking reasons.
- Publish action only when mandatory rules pass.
- Show release version and consumer delivery status.
- Do not add complex workflow designer.
