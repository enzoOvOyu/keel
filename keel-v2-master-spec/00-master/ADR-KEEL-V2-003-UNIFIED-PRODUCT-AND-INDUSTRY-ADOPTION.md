# ADR-KEEL-V2-003 — Unified Product Experience & Industry Capability Adoption

Status: Accepted
Date: 2026-11-05

## Context
Keel must connect complex GPU data-center engineering delivery end-to-end. It must not become a bundle of unrelated products or reimplement mature infrastructure engines.

## Decision
1. Keel is one product with one Tenant/Project/Deployment context, one CI identity system, one engineering data lifecycle and one shared design system.
2. Each domain module owns its business objects and states; Project Overview aggregates them through read projections, not a second global state machine.
3. Cross-module handoff uses immutable versioned Release envelopes with source revisions, CMDB revision, schema version, snapshot hash and consumer receipt.
4. CMDB remains the canonical identity/engineering fact layer, while authority is field-specific and external systems retain their own control-plane authority.
5. Mature components are integrated through adapters only when their APIs, licensing, security, hardware compatibility and operational footprint are validated.
6. NetBox, Infrahub, Nautobot and Sunbird are design/model references; they are not embedded as duplicate products.
7. NVIDIA NICo, RMS, Switch Config Manager and Topograph are candidate specialized adapters, not mandatory dependencies.
8. Kestra remains the generic execution runtime. It is not the CMDB event bus, product workflow state machine or data authority.
9. No new global orchestration center, data-quality center, visual rule editor or generic workflow designer is introduced.

## Consequences
- Project Overview gains a compact cross-module delivery projection.
- Module APIs must publish immutable release references and consumer receipts.
- Upstream changes mark downstream references stale; they do not silently rewrite active implementation plans.
- Keel remains a cohesive product while specialized modules retain professional depth.
