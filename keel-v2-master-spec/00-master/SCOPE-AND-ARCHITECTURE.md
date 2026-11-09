# Scope and Architecture

## 1. Approved scope and delivery roadmap

### Current foundation and core implementation
- Login / authentication.
- Admin / RBAC.
- Project / Deployment context.
- CMDB.
- Kickoff.
- Topology: five engineering workspaces, implemented after CMDB/Kickoff and before Fabric.

### Next major product implementation after Topology
- **Fabric**: already has a detailed product and engineering design in `09-future-modules/FABRIC-PRODUCT-AND-INTEGRATION.md`. It is an approved next implementation module, not a placeholder and not an undecided future concept.
- **Provision**: a standalone installation orchestration and delivery product. Kickoff already defines its input/release contract, but Provision still needs its own complete product design and implementation specification. It is an approved next implementation module after Topology.

Fabric and Provision product design, domain models, APIs and UI/UX should be refined during the Topology phase. After Topology, first implement the Kestra-based Auto Jobs foundation; Fabric and Provision implementation begins after that foundation is accepted.

### Auto Jobs execution foundation
- Keel will adopt **Kestra** as the execution/workflow platform foundation.
- Do not develop a proprietary scheduler, worker engine, SSH executor, generic workflow engine or Flow runtime.
- Keel will build only the integration layer, domain-specific task templates/catalog bindings, permission mapping, execution launch/status/log/result adapters and user-facing business orchestration required by Fabric and Provision.
- Kestra adoption/integration is a prerequisite phase before Fabric/Provision implementation. Product design refinement may proceed in parallel, but business implementation that depends on task execution starts after the Kestra foundation is accepted.
- Do not treat Auto Jobs as a separate custom engine to be built from scratch.

### Other future modules
- Validation, Fleet, Monitor, Issues and Flows remain separately scoped products. Their stable data contracts are documented, but they are not part of the immediate Fabric/Provision implementation unless separately approved.

## 2. Product responsibilities

| Module | Owns | Does not own |
|---|---|---|
| Login | Authentication, session, password lifecycle | Business roles and project membership |
| Admin | Users, roles, permission catalog, role bindings, audit | Project engineering data |
| Project | Project identity, metadata, lifecycle, memberships, project context | Global user credentials |
| CMDB | Asset identity, model catalog, hardware composition, interfaces, ports, physical connections, placement | Fabric intent, OS image repository, telemetry |
| Kickoff | Import, extraction, asset-rule application, review, scenario preparation, release | Full CMDB management portal, Topology editor, Fabric config, provisioning execution |
| Topology | Five engineering visualization/query workspaces over CMDB/Kickoff snapshots | Asset identity and physical relationship source of truth |

## 3. Platform architecture

Use a modular monolith:
- `identity/auth`: login and session.
- `iam`: users, roles, permissions, scopes.
- `project`: projects and memberships.
- `cmdb`: canonical asset and engineering model.
- `kickoff`: imports, candidate normalization, rules, scenario readiness and releases.
- `platform`: audit, config, API middleware, health, file metadata.

A single deployable Go backend and PostgreSQL database are preferred for the initial build. Use module boundaries and service interfaces to prevent domain coupling. Do not create a separate microservice per module.

Frontend:
- React + TypeScript.
- Vite or current approved build system.
- shadcn/ui + Tailwind.
- React Router.
- TanStack Query for server state.
- React Hook Form + Zod for forms.
- TanStack Table for data grids.
- Reuse one shared design system.

## 4. Data ownership

- Auth owns credentials and sessions.
- Admin owns users, roles, permissions, global role bindings.
- Project owns project metadata and membership relationships.
- CMDB owns canonical asset identity and hardware engineering facts.
- Kickoff owns import jobs, extraction candidates, review decisions, scenario preparation records and release metadata.
- Kickoff writes CMDB only through CMDB domain services/transactions.
- Topology is part of the current implementation scope after CMDB and Kickoff. Fabric and Provision are the next major product implementations after Topology.

## 5. Cross-module invariants

- Every project-scoped record references a valid project.
- Authorization scope is checked server-side on every API.
- Internal asset UUID is stable and never derived from SN, hostname, IP, MAC or rack position.
- Model templates create expected component structure, not observed physical inventory.
- Planned, expected, observed and verified facts remain distinguishable.
- IP is an interface/network assignment, not an asset identity field.
- Fabric configuration and provisioning execution are not implemented in this scope.


## 6. Fabric, Provision and Kestra next-stage implementation

The complete Fabric product architecture and integration contract is retained in `09-future-modules/FABRIC-PRODUCT-AND-INTEGRATION.md`. Fabric is an approved next implementation module after Topology; its detailed design is already available in `09-future-modules/FABRIC-PRODUCT-AND-INTEGRATION.md`.

The Kickoff-to-Fabric network handoff is specified in `06-shared-contracts/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md`. Kickoff's network interaction is primarily IP plan import and interface mapping; Fabric may start Blueprint work after the accepted Kickoff release. Fabric owns the actual network intent and configuration lifecycle.


## 7. Updated implementation order

Topology is a committed implementation phase after CMDB/Kickoff data contracts and before Fabric.

- Complete Login/Admin/Project.
- Freeze CMDB Canonical Model and asset rules.
- Implement CMDB.
- Implement Kickoff import and scenario releases.
- Implement Topology's five workspaces and query APIs.
- Prepare Fabric and Provision implementation from their product specifications. Adopt Kestra as the execution foundation; do not build a custom Auto Jobs engine.

The optional 3D rack view is P2 and cannot block the 2D rack view or the five Topology workspaces.


## 8. Platform-wide GPU engineering context

All modules must follow `PLATFORM-WIDE-ENGINEERING-CONTEXT.md` and `MODULE-TRACEABILITY-MATRIX.md`. The platform model includes GPU compute, Rack Scale, ordinary storage/management/control-plane servers, in-band and out-of-band switches, storage/compute networks, power and supporting infrastructure. Module-specific documents cannot narrow the platform to GPU compute nodes only.

## 9. Correct next-stage decision

Topology completion is the handoff point into the Kestra-based Auto Jobs foundation; after that, Fabric and Provision enter implementation. Fabric already has a full design baseline. Provision has a Kickoff input contract but needs its own complete product specification. Kestra is adopted as the Auto Jobs execution foundation; Keel must not build a competing execution engine.


Fabric and Provision are not route-only placeholders in the product roadmap. They are the next major build targets after the Kestra-based Auto Jobs foundation. The current foundation/CMDB/Kickoff/Topology delivery phases must not prematurely implement them, but their detailed designs and API contracts are prepared now. Fabric and Provision implementation can proceed as parallel workstreams after Topology, with Kestra as the shared execution dependency.


## 10. Final lifecycle decision

Keel's product value is not a one-time Kickoff import. It is continuous engineering data enrichment:
- Kickoff creates the initial plan and three scenario inputs.
- Fabric and Provision enrich CMDB as implementation proceeds.
- Topology provides staged planned/actual views and engineering evidence.
- A later Acceptance module consumes these records to perform formal cross-stage sign-off.
- CMDB remains the long-lived asset and engineering operations data foundation.


## 11. Current-phase platform foundations
The current phase includes complete multi-tenant Admin capabilities: tenant/user/role management, optional switchable SSO/OIDC providers, global settings, audit log, platform log viewer and S3 storage configuration. Object storage must use standard S3 APIs; MinIO is the development backend. These are not later enhancements or placeholders.
