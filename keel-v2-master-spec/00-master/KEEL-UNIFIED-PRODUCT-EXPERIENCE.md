# Keel Unified Product Experience — Shared Engineering Context

**Purpose:** Make Keel feel and behave as one coherent engineering delivery product without creating a new workflow product or duplicating module responsibilities.

## 1. Product promise

Keel connects one GPU data-center delivery project from initial engineering information to implementation evidence and operational asset data:

`Kickoff → Scenario Preparation → Fabric / Provision implementation → CMDB continuous enrichment → Topology evidence → later formal acceptance → operations`

The user should not need to re-enter project, device identity, source files, IP assignments, rack/cabling data or hardware facts in each module.

## 2. Shared context

Every project-scoped page receives the same validated context:
- `tenant_id`
- `project_id`
- `deployment_id` when a specific deployment is selected
- `active_release_refs`
- `cmdb_revision_id`
- `context_revision`

Tenant and Project switchers are global shell controls. Deployment selector is shown when a project has multiple deployments or the current page is deployment-specific.

Changing Tenant invalidates Project/Deployment selection and all client query caches for the previous tenant. Changing Project/Deployment refreshes page context and prevents stale data from rendering.

## 3. Project/Deployment delivery overview

The existing Project Overview is the single cross-module delivery summary. Do not create another orchestration center.

It displays:
- deployment architecture and scope;
- current delivery stage;
- Topology Planning readiness;
- Fabric input/implementation readiness;
- Provision input/discovery readiness;
- latest Kickoff, Network, Fabric, Provision and CMDB revisions;
- blockers and required upstream actions;
- latest implementation activity and evidence links.

This is a read projection assembled from module-owned APIs/events. Project does not own or rewrite module states.

## 4. Stage and readiness semantics

Do not create one global status that replaces module states.

Each module owns its lifecycle:
- Kickoff owns import/review/scenario/release status.
- CMDB owns CI lifecycle, facts, revisions and identity conflicts.
- Topology owns query/snapshot availability and evidence completeness.
- Fabric owns Blueprint/ChangeSet/implementation/assurance state.
- Provision owns discovery/install plan/execution state.
- Kestra owns execution state; Keel maps it into domain business state.

Project Overview aggregates these into:
- `NOT_STARTED`
- `IN_PROGRESS`
- `READY`
- `BLOCKED`
- `COMPLETED`
- `STALE`

Each aggregate status must include contributing module state, timestamp and blocker references. It is never manually edited as an independent source of truth.

## 5. Release and snapshot envelope

Any cross-module handoff uses a typed immutable release envelope:
- `release_id`
- `release_type`
- `tenant_id`
- `project_id`
- `deployment_id`
- `schema_version`
- `source_module`
- `source_revision_ids[]`
- `cmdb_revision_id`
- `snapshot_hash`
- `created_at`
- `created_by`
- `provenance_refs[]`
- `readiness_summary`

Consumers acknowledge:
- `consumer_module`
- `release_id`
- `consumed_revision`
- `consumed_at`
- `consumption_status`
- `rejection_reasons[]`

A release is immutable. Corrections create a new revision/release. A consumer must explicitly identify the release it used; it must not silently follow "latest" during a long-running implementation.

## 6. Stale input and change impact

When upstream CMDB/Kickoff facts change after a consumer has started:
1. Keep the existing consumer workspace and execution history.
2. Mark dependent input references as `STALE`.
3. Identify affected assets/relationships and the reason.
4. Let the owner module decide whether to rebase, accept, or create a new revision.
5. Never silently mutate an approved Fabric ChangeSet or Provision Plan.

Do not build a generic dependency workflow engine. Implement only typed dependency checks for the real cross-module contracts.

## 7. Unified navigation and interaction

The user navigates one Keel shell:
- Tenant → Project → Deployment context.
- Project Overview → Kickoff / CMDB / Topology / Fabric / Provision.
- All modules use the same breadcrumbs, page header, command/search behavior, notifications, permission handling and detail drawer conventions where appropriate.
- Domain-specific workspaces retain their own specialized UI patterns.

Avoid forcing every module into identical page layouts. Unity comes from shared context, data semantics and design system, not identical screens.

## 8. What this document does not create

- No new workflow engine.
- No global orchestration center.
- No duplicate project state machine.
- No duplicate asset catalog.
- No universal form/wizard.
- No new data quality center.
- No second topology editor.
- No requirement that every module be implemented at once.
