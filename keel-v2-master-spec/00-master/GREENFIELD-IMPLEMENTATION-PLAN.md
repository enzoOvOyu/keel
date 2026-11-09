
# Greenfield Implementation Plan

This file is a navigation summary only. The executable phase order, work slices and exit criteria are defined in `PHASE-EXECUTION-AND-ACCEPTANCE.md`. Do not maintain a second phase plan here.

## Approved order

0. Platform Foundation
1. Login / Admin / RBAC
2. Project / Deployment
3. CMDB
4. Kickoff
5. Topology
6. Kestra integration
7. Fabric
8. Provision
9. Later independent Acceptance / Validation and operations products

## Delivery rules

- Greenfield; old code is not an implementation reference.
- One phase at a time; vertical slices inside each phase.
- OpenAPI first, migrations/domain services next, UI integration from generated client.
- Do not implement future modules prematurely.
- Do not build duplicate UI primitives, CMDB/IPAM writers, graph engines or execution engines.
- Phase completion requires documented acceptance, not a status report alone.

