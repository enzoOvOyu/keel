# Fabric API implementation baseline

**Current delivered increment: Fabric 0.13.0 / CMDB 1.7.0 / Topology 1.7.0 / Flows 2.3.0.** Read the final 0.13.0 project-target section below first. Earlier dated slices are historical; they do not override this increment. Kickoff remains 1.11.0.

Date: 2026-11-16. HTTP authority: `openapi/fabric.yaml` **0.1.0**, aggregated by `openapi/openapi.yaml`. This is the first delivered input/intent/advice slice, not completion of F0–F9 or hardware UAT. Existing CMDB1.5.0 / Kickoff1.11.0 / Topology1.6.1 / Flows2.2.0 wire schemas remain unchanged.

## Implemented operations and real consumers

| Operation | Consumer | Authority / effect |
| --- | --- | --- |
| `GET /fabric/workspace` | Project Fabric entry | Authorized project / optional deployment; current accepted immutable input references only |
| `PUT /fabric/workspace` | Input acceptance sheet | Verifies actual `network_input` Release + exact CMDB/IP dependency; revision CAS, immutable input history and genuine consumer receipt. Does not alter CMDB facts |
| `GET /fabric/plan` | Network plan tab | Latest Fabric-owned intent revision, still bound to its original accepted input revision |
| `PUT /fabric/plan` | Plane / role editor | Typed purpose/technology and stable device/plane mappings; exact Release membership, revision CAS; no physical CI/port/cable writes |
| `POST /fabric/assistant` | Contextual engineering advice / failure diagnosis | AIGateway `fabric.planning` / `fabric.diagnostics`; explicit bounded selected scope; no command/config execution, save, approval, CMDB write or progress transition |

Existing producer/consumer operations now implemented for this slice:

- Original Kickoff `fabric` scenario GET/PATCH/validate/preparation/readiness, formal Release publication/list/detail/status/receipts. No new parallel release API. Device-only release membership is explicit selected device IDs, or all captured devices except rack/cable when selection is empty; sorting/hash happen server-side. Empty selected device scope is not a published successful deployment.
- Original `GET /cmdb/projects/{projectId}/fabric-input`: `devices`, `model_revisions`, `interfaces`, `ports`, `connections`. Reads captured immutable records, never latest. Counts before page, page-before-large-model-enrichment, keyset cursors bound to actor/authorization/project/deployment/release/revision/section/limit. Both connection endpoints must belong to selected captured device scope. Stable CI identities and existing typed records are preserved.
- CMDB exposes typed authorized in-process application boundaries used by Fabric; callers do not query CMDB private tables. Kickoff owns publication, CMDB owns facts, Fabric owns input acceptance and intent, Flows owns execution evidence.

## Scope, state and ownership

Route: `/projects/:projectId/fabric`, tabs restore through URL. Requests use the existing project adapter; no login-session project/tenant switching. Permissions come from shared `useEngineering`, not the global-only account session permission list. Backend enforcement remains independent.

`fabric.workspace` points at the current accepted version; `fabric.input_snapshot` retains every accepted dependency set. `fabric.plan_revision.workspace_revision` references that exact immutable input. Updating input does not rewrite older intent or Planning snapshots. Reaccepting the same Release replays the existing workspace/receipt. An older plan is labeled as authored against earlier input, not silently rebased.

No discovery has taken place in this slice. All existing asset lifecycle/fact layers remain unchanged. Input acceptance, a saved plan, AI output, or an existing Flow SUCCESS cannot set “网络实施中/网络实施完成”. Fabric onboarding and completion authority / CMDB read projection remain the next implementation dependency.

Existing Fabric permissions are activated at project scope: DL read/blueprint/approve; NE read/blueprint/configure/deploy; OPS/Observer read. No new tenant selector or generic CMDB status writer. Existing project membership authorization remains in force; existing unrelated module grants are not changed.

## AI boundary

- `fabric.planning` needs project `fabric.blueprint.write`; `fabric.diagnostics` needs `fabric.read` plus authorized Flows execution evidence. Only Fabric task executions in the same deployment can be diagnosed.
- New routes initially reuse an already tested/enabled Flows primary model if one is configured. They are independent records: changing/unbinding Fabric never changes Flows/Kickoff. Provider page exposes separate human-readable Fabric integrations.
- Uses the existing Go Gateway, credential store, protocols, usage records and operation IDs; no fabricated Kickoff import. Selected CI and knowledge chunk IDs are constrained by schema and rechecked by Go.
- Resolves one approved Knowledge Pack version per request, retrieves through the owning Knowledge service, retains source revision/hash/section and resolves citations server-side. Missing reference coverage is explicit; model output remains advisory. `approved_knowledge` source permission is required when a pack is supplied.
- If AI is unavailable, input acceptance, device browsing and manual network intent editing continue. No automatic calls on entering a page, no autonomous tools or external navigation.

## Repository integration map

| Layer | Existing foundation / added implementation |
| --- | --- |
| HTTP / generated types | Original aggregate + new `fabric.yaml`; existing `scripts/generate.sh` / drift check; standalone `fabricclient`, shared TS client |
| Fabric application | `services/api/internal/fabric/{service,assistant}.go`; existing IAM transaction/audit and Project scope services |
| Input producer | Original `kickoff/releases.go`, new scenario handler `kickoff/network_scenario.go`; original Release tables extended with scenario-specific integrity checks |
| Fact projection | `cmdb/fabric_input.go`, original service registration; existing captured revision/asset/port/interface/model/connection records |
| AI / knowledge | Existing AIGateway extended with two explicit operation profiles; Knowledge Service exposes current approved pack reference; existing Flows service exposes authorized Keel execution evidence |
| Persistence | Additive goose00061; Fabric-only workspace/input/intent tables, Kickoff network authoring/version/check records; sqlc-generated models. No frozen CMDB table/model migration |
| Frontend | `features/fabric/Workspace.tsx`, scoped shared AppShell/route, shadcn controls, TanStack queries, shared loading/error/Sheet/Toast and bilingual resources |

## Explicit remaining dependencies

These are not fabricated empty facts or broad workspace admission gates:

1. Fixed IP Plan draft/commit/revision runtime is not implemented by the existing CMDB, so this release path only accepts **no IP dependency**. IP draft/address-domain/source-network-fact/profile references are explicitly unsupported in preparation rather than silently discarded. Implement through their original owners when the corresponding real configuration operation is added.
2. Remaining declared `fabric-input` sections (`termination_points`, address domains, prefixes, IP assignments, source-backed network facts, observed facts) return explicit `FABRIC_SECTION_UNAVAILABLE` until their pinned owner projections are implemented. Current delivered workbench does not call them. Do not treat all 11 section schemas as runtime delivery.
3. Real read-only collector / registered business Job and Binding, device identity reconciliation, authorized Fabric Producer/canonical network writeback and authoritative implementation progress have not been implemented here. No custom SSH worker or second task engine was added.
4. Full Blueprint/Port Intent/configuration/ChangeSet/approval/batch execution/ZTP/NOS/Routing/RoCE and completion delivery remain F2–F9. The current plan editor is initial plane/role intent, not a config compiler or a claimed full Blueprint.
5. The diagnostics UI/API is connected to existing authorized Flows evidence. No real failing Fabric business execution exists yet, so that real hardware diagnostic acceptance is pending; planning advice has been exercised through the real configured Provider.
6. Frozen Topology Planning is unchanged. Network Implementation remains closed until qualified actual facts and a fixed delivery reference exist.

## Acceptance evidence

`docs/qa/fabric-bootstrap/`: explicit independent QA project, six registered planning fixtures, actual snapshot/release/workspace/intent, real Provider advice, browser request timings and desktop screenshots. These are labeled test inputs, not hardware observations or production SLO proof. No hardware/configuration command was executed.

Focused Go tests and isolated PostgreSQL HTTP integration cover release replay, fixed membership/counts/paging, cursor isolation, project isolation, optimistic intent revision, allowed references and no AI fact writes. Prior Topology publication is separately regression-tested. Builds/generation and exact results are recorded in HANDOFF; do not infer unrun tests from this checklist.

## Discovery / intent / implementation-workbench increment — 2026-11-16

Current additive contracts: **Fabric0.2.0 / CMDB1.6.0**. Flows remains **2.2.0** with optional `AutoJobLaunch.expected_binding_revision`; omission preserves existing consumers. Kickoff1.11.0 / Topology1.6.1 remain unchanged. The first-slice descriptions above remain historical; the following entries supersede only the corresponding remaining-dependency items.

### Implemented consumption and ownership

| Operation / boundary | Actual consumer and effect |
| --- | --- |
| `GET /fabric/plan/diff` | Network Plan compares exact immutable intent revisions by stable Plane/Device/Group/Port keys; no physical fact changes |
| `POST /fabric/plan/imports`, `POST /fabric/plan/imports/{import_id}/apply` | XLSX/CSV upload/scan using the existing ingestion parser; source and parsed rows in existing object storage. Explicit column mapping applies stable CI/Port references and Fabric-only intent. Row issues are counted and sampled explicitly; no asset import or fuzzy name association |
| Existing `PUT /fabric/plan` | Adds optional Group/failure-domain and typed Port Intent. Omitted new sections preserve older clients' intent; revision CAS and exact fixed-input port ownership remain enforced |
| `POST /fabric/tasks` | Schema/target/Flow Binding preview, fixed input/plan/Flow/binding references, idempotent durable task and COPY target writes. Does not change device progress |
| `POST /fabric/tasks/{task_id}/launch` | Explicit confirmation submits persisted business task; navigation/restart does not discard it. Device execution remains exclusively Flows/Kestra |
| `GET /fabric/tasks`, `GET /fabric/tasks/{task_id}` | Project/deployment-scoped task history, chronological keyset paging, batches/KeelExecution references, per-device facts/identity errors. Native logs remain in Flows |
| Existing Auto Jobs Definition/Binding/launch/read | New real `fabric.switch_collect.v1`, input `fabric.collection.input.v1`, output `fabric.collection.output.v1`, Cumulus Linux read-only collector. Versioned built-in blueprint is available through the existing Flows library and can be saved/bound by the existing Flows APIs |
| `GET /cmdb/projects/{projectId}/delivery-progress` | Shared cockpit summary and optional current-page `asset_ids` projections. Totals are current assigned switch/router CIs in this project/deployment; optional items are the authorized intersection, not a global asset readiness state |
| Existing CMDB Asset/List/360 | Optional live `delivery_progress`, sourced from the same authoritative Fabric reader. Absent/null means unavailable/out of live scope, not a fabricated Planning result |
| Existing CMDB fabric-input | Optional exact `asset_id` narrows fixed-snapshot device/port/interface queries. Cursor binds that selection; network-plan port selector pages only its chosen device |

`fabric.switch_collect.v1` uses the installed native SSH Command and Loop plugins, fixed concurrency, existing deployment-provided secret **names**, and read-only Cumulus/Linux commands. No credentials in browser, custom SSH worker, new DAG or second Secret Manager. Null/absent optional collected fields mean not reported; they never clear known configuration/identity values. Native Loop object values use `fromJson(item.value)`; values serialize with `toJson`, and aggregate outputs resolve the actual per-iteration `outputs.device` wrapper. Job input/output runtime schemas are generated from `fabric.yaml`, not independently maintained DTOs.

The background reconciler resumes Fabric business results only. Flow transport/dependency errors retain the persisted execution/idempotency references; known scope/version/domain conflicts are shown against the affected task/target. Per-device failures do not undo successful neighbors or promote the whole project. Device endpoints are materialized before adjacency resolution, avoiding dependence on collection order. Unknown neighbors never become Cables.

### Delivery semantics

1. Preview, task submission, a successful transport or observed port-up alone do not complete implementation.
2. Successful device discovery associated with the explicit original project CI creates the Fabric onboarding record and **network_implementing**. Facts can then reconcile/retry independently without rerunning device commands or undoing onboarding.
3. CMDB lifecycle and root Planning facts remain unchanged. Canonical endpoints preserve stable CI and independent planned/observed periods. Wrong existing serial identity is a per-device conflict; no automatic duplicate asset creation.
4. Asset list/360 and cockpit display the same source record/version. No record means **planning** for the supported network-device scope. Existing complete progress cannot regress merely because another read-only scan runs.
5. **network_complete is not produced by this slice.** Applicable implementation/check completion and qualified actual Revision delivery remain later Fabric work; no Flow SUCCESS or Docker fixture is treated as completion/Acceptance.

### Acceptance and remaining scope

Real PostgreSQL integration covers preview/no progress change, exact original CI, same-ID planned/observed endpoints, multiple interface assertions, temporal software updates, unknown MAC preservation, receipt replay, fixed Planning snapshot integrity and consistent Asset/360/summary progress. Real Kestra/native SSH exercises an explicitly labeled Docker command fixture and partial two-target failure. Evidence: `docs/qa/fabric-implementation/`. No AI calls were made in this increment.

The complete F5–F9 product is **not** delivered: ZTP/NOS deployment, config artifact/profile/approval/Port/Routing/RoCE execution, completion policy, qualified actual Revision/Topology later lifecycle and real hardware UAT remain separate implementation work. IPAM/remaining input sections retain the previous explicitly recorded limits. This intent UI is not a full configuration compiler, and no unsupported FILE task or retry capability is advertised; failed devices can be selected for a new discovery task while prior evidence remains intact.

Official implementation references: [Kestra Loop object values](https://kestra.io/docs/best-practices/loop), [native SSH Command](https://kestra.io/plugins/plugin-fs/ssh-secure-shell/io.kestra.plugin.fs.ssh.command), [NVIDIA NVUE CLI](https://docs.nvidia.com/networking-ethernet-software/cumulus-linux/System-Configuration/NVIDIA-User-Experience-NVUE/NVUE-CLI/). Installed plugin schema/runtime acceptance takes precedence over assumptions based only on examples.

Noncritical enrichment does not gate discovery: model binding, rack geometry, a complete Blueprint, AI availability and unreported capability fields are not prerequisites. Stable original CI, authorized project/target scope, actual execution credentials and exact execution/input versions remain meaningful constraints. Module cooperation is through owning application services; the composition root only wires them. Unfiltered endpoint pages prefer the observed representative per stable CI, while explicit fact_state selects the requested layer; this avoids duplicate endpoint rows/cursor loss without deleting Planning history.

## Fixed-file ZTP / onboarding increment — 2026-11-16

Current Fabric HTTP **0.3.0** (CMDB1.6.0, Flows2.2.0 unchanged). Actual consumers are the Fabric ZTP workspace and the Cumulus device agent:

- `GET/POST /fabric/ztp/profiles`, `PUT /fabric/ztp/profiles/{profile_id}`: immutable configuration revisions reference an owning-Flows signed fixed namespace file revision/path/SHA256, not a duplicated script store. Cumulus shebang/marker validation only applies to this operation.
- `GET/POST /fabric/ztp/batches`, `GET /fabric/ztp/batches/{batch_id}`: explicit original CI/MAC target scope, fixed workspace/profile/script and idempotency; durable target results and immutable timeline. Cursors cannot be reused across project/deployment/actor/operation/limit.
- `POST /fabric/ztp/batches/{batch_id}/dhcp-publication`: records the operator's real site publication evidence. Generated ISC DHCP Option239 fragments are **not** automatic DHCP deployment or inferred IP assignments.
- `GET /fabric/bootstrap/{token}`, `POST /fabric/bootstrap/{token}/callback`: no browser session, device-bound short-lived credential (only hash and random derivation nonce stored), maximum32 downloads and fixed script checksum. Official Cumulus management-MAC/SN headers bind the original target. Callback authority uses the explicit device-facing batch base URL, including TLS proxies; no host whitelist or browser-origin substitution.
- The downloaded Python wrapper executes the exact original script bytes and posts actual exit/NOS/identity. Callback acknowledgement retries do not rerun the payload. Persisted successful callbacks reconcile through the **existing** Fabric business reconciler after navigation/restart/transient CMDB failure, independently of download expiry. Conflicting identities remain local to that target; exact callback replay is idempotent and contradictory concurrent results cannot overwrite it.
- CMDB owner `ApplyNetworkDiscovery` accepts a typed trusted Fabric source reference for ZTP, rather than inventing a Flows execution ID. Original planned identities/periods remain intact; successful identity association produces **network_implementing**, never network_complete. The first Cumulus ZTP adapter applies to switch/router CIs; optional model/geometry/full Blueprint/AI are not admission gates.

Migration64 is additive Fabric-owned profile/batch/target/event persistence and optional ZTP source on the existing progress record; no private cross-module SQL. Flows exposes a same-project **application method** for fixed file reads; no parallel HTTP file API.

Acceptance: isolated empty PostgreSQL migration through64 + actual HTTP/download/callback/original CI/history tests; real local Flows namespace file revision; isolated DHCP discover/request/ACK Option239 → download marked/hash-checked script → execution that changes the independent Docker switch state → callback → canonical CMDB facts/progress. Actual browser1440/1920 verifies fixed native-file selection, durable URL, timeline and results. Evidence `docs/qa/fabric-ztp/`; manifest credentials are masked/removed from saved artifacts. Stateful eight-container fixture code is present for the remaining configuration acceptance; **this increment exercises one device**, not eight-device F9 or hardware UAT. Existing static command fixtures are not used as proof of a configuration change.

Remaining F5 stage capabilities include ONIE/NOS image install/upgrade and initialized baseline jobs; ZTP callback is not a claim these have run. F6–F9 configuration/approval/Port/Routing/RoCE, completion and qualified Topology actual lifecycle remain in progress under the user's continuous-work instruction. Keep stage-specific capability boundaries; do not gate managed-device work on ONIE or require every project to execute all stages.


## Configuration, qualified delivery and Docker acceptance — 2026-11-16

Authority: Fabric taskbook §2.7, §6–10, F6–F9; canonical authority/temporal/query contracts; global Design System and Component Stack. Original project-scoped API boundaries and frozen Planning visual grammar remain intact.

### Actual API consumers

- `GET/POST /fabric/configuration/profiles`, `PUT /fabric/configuration/profiles/{profile_id}`, `POST /.../{profile_id}/publish`: reusable typed baseline/port/routing/RoCE domains, immutable revisions and separate publication. Optional model/role scope is applied per target; only the RoCE adapter requires a documented compatible ASIC. Omitted model/geometry/AI does not block discovery or baseline.
- `GET/POST /fabric/configuration/changesets`, `GET /.../{changeset_id}`: project Configuration workspace; exact input/plan/profile/Flow/binding, original CI, observed port IDs, endpoint identity, per-device command argv and current/target/diff. Summary pages do not load all target results. Targets retain their real terminal errors.
- `POST /.../{changeset_id}/dry-run`, `/approve`, `/launch`, `/reconcile`: real native readonly preflight; independent approval for high-risk changes; low-risk baseline needs one confirmation. Result reconciliation reconsumes the same persisted KeelExecution and never resends device commands. Readonly preflight does not mark a device applied or change the approved command artifact.
- `POST/GET /fabric/deliveries`: Configuration completion UI and Topology lifecycle source. Explicit selected devices plus applicable successful changes; canonical actual values must still match. Only those targets get an immutable Fabric `network_complete` record. A project is not completed by one target. Native SUCCESS, a received candidate, an interface-up or a configured mode is not completion/Acceptance.
- `GET /cmdb/revisions/{revisionId}/engineering` gains seven typed network sections: `network_software`, `network_interface_states`, `network_adjacencies`, `network_baselines`, `network_port_configurations`, `network_routing`, `network_roce`. The actual Network view consumes these records on demand; immutable member references point to owning typed periods. No large JSON fact store or second CMDB is introduced.
- Existing Topology queries accept `fabric_delivery_id`. `network_implementation` requires the exact qualified delivery and its actual snapshot; installed remains unavailable without Provision. Lifecycle switching restores the original Planning revision and clears incompatible selections/cursors. Availability is partial if only part of the captured network-device scope was completed.

### Ownership and output rules

Native task `fabric.switch_configure.v1` uses input/output `fabric.configuration.*.v1`, real Kestra Loop/SSH and the fixed Cumulus NVUE 5.16 adapter. Shared Auto Jobs has an optional `requires_config_artifact` definition capability; owning Fabric validates the exact artifact/targets/parameters/source/binding/key. Existing other jobs are unchanged. No second executor, scheduler, secret manager or arbitrary CMDB table writer is created.

CMDB source policy `38dc690a-e8b5-4bd8-81e4-8ea92454d510` extends only the trusted configuration producer with typed `network.device_configuration`; the earlier policy remains supported. Strong typed temporal baseline, port, routing/BGP/BFD, RoCE/queue-mapping/buffer tables retain valid/recorded history. An unlimited/unknown buffer has no numerical size: `allocation_value` can be absent/null; bytes/percent require a number. Optional raw native evidence can be text/JSON and never substitutes for canonical configuration. Each original target is validated independently; a malformed/absent/conflicting output affects that target rather than discarding correct peers.

NVUE derives the ASIC-specific RoCE preset; the first adapter applies the mode and reads actual PFC/ECN/mapping/pools. Advanced fields are explicit readback expectations, not an advertised arbitrary ASIC tuning compiler. Numeric thresholds are preserved only when actually reported numerically; rounded display sizes are not manufactured as exact bytes. BGP/BFD configuration readback is not session convergence, lossless performance, NCCL or acceptance evidence.

Fabric owns completion/progress; CMDB exposes the same live read-side record to List/360/cockpit. Delivery snapshot capture and its receipt recover independently from Fabric persistence without reexecuting switches. Planned roots, positions and Cable records stay planned. Actual placement wins where present; otherwise an explicitly marked captured Planning placement is a reference, never an installed-location assertion. Actual LLDP adjacency is not turned into a Cable or an invented physical connection. Old Planning and actual snapshots remain immutable after later observations.

Migrations 65–68 are additive: configuration domain periods/artifacts, per-period ownership integrity, immutable network snapshot references and qualified Fabric deliveries. Published artifacts, target histories and original stable IDs are not rewritten. API clients and embedded job schemas are generated from the original OpenAPI source.

### Actual acceptance and remaining external dependencies

`docs/qa/fabric-completion/` records eight independent stateful Docker switches in an explicitly labeled QA project, real DHCP239/download/script/callback, real native Kestra SSH, baseline/port configuration for eight, routing/BFD/RoCE for six applicable compute-network targets, canonical writes, explicit completion, exact snapshot consumption, cursor pages and Planning/older-actual preservation. Four native faults (unreachable SSH, command timeout, command error, NOS mismatch) are isolated; another valid target is applied. Explicit fixture LLDP produces 16 stable-port observations; a down port remains down evidence rather than being called healthy. Browser 1440/1920 covers configuration, actual facts, refresh and Planning return. This is not production scale or hardware UAT.

Conditional dependencies remain explicit: no ONIE/image-install/upgrade adapter is claimed; the exercised targets already run supported Cumulus. Hardware ZTP/ASIC/physical cabling validation needs an actual authorized device and NOS/image conditions. IP-dependent Network Releases remain dependent on the owning Kickoff/IPAM published input; device-only releases do not inherit that prerequisite. Provision/independent Acceptance are outside this task. These limitations must not be promoted into a gate for the delivered device-only Cumulus path.

Target-aware plan/input notices compare only each CI’s engineering inputs and associated intent (role/plane/group/ports); label-only and unrelated target edits do not stale the whole project. They preserve original statuses, approved artifacts and completed history and do not create a new execution gate. BFD profile timing fields are editable through the existing typed routing form.

Discovery keeps unsupported device contexts local: it records their unsupported status while batching only supported network targets. Those contexts need no SSH endpoint and cannot block applicable peers. The UI pins the actual current Plan revision.


## Device preparation and bounded review — 2026-11-17

This increment implements the user's corrected Implementation page: consume accepted Kickoff/CMDB network devices, review operation-specific missing inputs, supplement execution parameters, then reuse existing discovery/configuration. It does not recreate a network-plan import product. The Network Plan route is a read-only view of inherited inputs; existing saved intent and backend/configuration APIs remain compatible.

### HTTP operations and consumers

| Operation | Real consumer | Behavior |
| --- | --- | --- |
| `GET /fabric/devices` | Implementation table, device drawer, inherited plan, discovery/configuration defaults | CMDB-owned fixed-input projection, server-side network-device filtering/search/pagination; Fabric intent/progress filters remain compatible. Additive `preparation` contains inherited information, coverage counts and conditional issues. Live activity/connection parameters are explicitly distinct from snapshot facts. |
| `PUT /fabric/devices/preparation` | Drawer edit and confirmed Excel changes | Up to 200 records, stable CI IDs, exact workspace revision and per-record CAS; pipelined SQL in one audited transaction per batch. Only connection parameters are written. |
| `GET /fabric/devices/preparation/export` | Export all project network devices or explicitly selected IDs | XLSX retains read-only names/model/role/plane/rack/coverage and hidden fixed-input/CAS metadata. Does not write data. |
| `POST /fabric/devices/preparation/import` | Excel/CSV preview | Existing scanner and ingestion parser; validates original CI/scope/input metadata, ignores read-only fact edits, omits unchanged/blank parameters. Returns changed records and row issues; writes nothing until explicit confirmation through PUT. |
| `POST /fabric/assistant`, `mode=preparation` | **devices page only**, engineering-review drawer | Opening the drawer makes no AI request. Explicit confirmation supplies `expected_workspace_revision`, automatically reviews all authorized network devices by default, and returns `preparation_review` in the drawer. No user-written engineering prompt is required. Legacy planning/diagnostics API clients remain compatible. |

### Ownership and field mapping

| Field | Authority and treatment |
| --- | --- |
| CI ID, model revision/name, role, rack/U, explicit reviewed engineering fields | Existing fixed CMDB input, using generated DTOs. Source role falls back only to explicit reviewed source role. No name/model-based inference or CMDB mutation. |
| `inherited_plane` | Explicit reviewed `engineering.network_plane` / `engineering.plane`; an absent projection is shown as not supplied, never guessed from role/name/neighbors. |
| Port / connection counts | CMDB owner, exact revision members; Expected templates and LLDP are not counted as actual registered physical Cable relations. |
| `management_host`, `ssh_username`, `ssh_port` | Fabric connection parameters, not IPAM allocations, asset identity or observed hardware. Inherit explicit source parameters and successful prior execution inputs. Current-input overrides are audited; new input versions reuse prior parameters only for the same authorized CI and do not replace newly supplied source values. Port defaults to 22 only as an execution default. |
| Missing issues | Deterministic, grouped by `field + applicable stage`: discovery, configuration or routing. Not a new global ready state or execution gate. Model/port/connection/IP-plan gaps do not block first discovery. |
| IP plan revision | Read-only accepted Release dependency. A missing revision is not proof that every device lacks an IP address. Editing the connection-host column does not allocate or publish IPAM data. |

Only three Excel columns are editable: connection address, SSH login user, SSH port. Empty cells preserve existing values; unchanged rows are omitted. Mixed import problems show affected rows. Explicit confirmation saves valid changes in bounded batches and reports progress/partial completion rather than claiming all-or-nothing across multiple batches. Changing accepted input requires re-export; concurrent parameter edits return 409 and do not overwrite others. Discovery and configuration forms reuse saved parameters via the same generated API client; credentials continue through existing Flows Secret references.

### Dedicated Skill and shared AI infrastructure

Definition: `services/api/internal/fabric/skill/PREPARATION-SKILL.md`; runner: `preparation_review.go`. Reuses AI Gateway **`fabric.planning` routing**, policy/credentials/usage and approved Knowledge Service; does not create another agent runtime or routing configuration. Context pins project/Release/CMDB/workspace versions, uses actual model specifications and expected-template counts, and groups devices rather than repeating thousands of rows. Source field coverage is counted across every group member. Exact group members remain in the response.

Output is at most one 160-character summary and eight unique advice entries, each with an existing group reference, finding ≤100 characters, recommendation ≤240 characters and ≤3 approved knowledge citations. Go checks group/citation scope and lengths. `project_context` is explicitly a suggested verification, not a confirmed missing fact. AI cannot save planning, write CMDB/IPAM, publish, approve or execute. AI failure leaves deterministic review and Excel editing usable. UI entry exists only on devices; results/progress/review-again remain inside one Sheet, with no empty chat form.

### Verification and explicit remaining boundaries

- Targeted real PostgreSQL integration: fixed Release/CMDB input, network-device filtering, project-scoped automated Skill context, model/port coverage, XLSX export → edited-file preview → CAS update, stale-write rejection and unchanged CMDB asset revision. Isolated test databases migrated through goose69 and cleaned. Gateway transport in this test is explicit test code.
- Real browser 1440×900 and 1920×1080: devices, edit feedback, Excel export/import preview, inherited read-only plan, device-only AI entry, no request before drawer confirmation, concise real configured Provider response for 8 QA network devices (3 groups / 3 advice), no device task launch or plan write. Evidence: `docs/qa/fabric-preparation/`.
- Go/TypeScript clients actually generated from the original OpenAPI, affected packages compiled, frontend build/lint passed; existing Flows chunk/import build warnings remain unrelated.
- **Still not delivered:** upstream IP Plan draft/commit/Release publication and remaining declared Fabric input sections (`source_backed_network_facts`, etc.). The current page consumes only actually exposed typed facts and explicit reviewed fields; it does not claim complete plane/ASN/BGP/IP data when those projections are unavailable. Source-owned missing facts must be corrected through their owner and an explicitly accepted new input version. No broad IPAM redesign, full network-plan reauthoring or new CMDB fact model is included.
- Hardware UAT, other NOS families and ten-thousand-device production SLO are not implied by these checks. Existing ZTP/configuration/execution and three-lifecycle boundaries remain unchanged.


## Network planning generation and fixed configuration handoff — 2026-11-17

Current HTTP authority: **Fabric 0.7.0**. This supersedes the preceding increment's read-only Network Plan UI, not the existing Device review, configuration execution or completion semantics. CMDB1.7.0 / Topology1.7.0 / Flows2.3.0 remain unchanged.

| Operation / field | Real consumer and semantics |
| --- | --- |
| `POST /fabric/plan/generate` | Network Plan explicit generation. Accepts exact workspace/expected plan revisions, selected network CI IDs, requested baseline/port/routing/roce domains, optional compatible fixed profile choices and AI toggle. Returns an unsaved candidate with complete grouped members and actual published compatible profile options. Never allocates IPs, writes CMDB or executes devices. |
| Existing `PUT /fabric/plan`, optional `implementation` | Explicit confirmation persists the candidate in the existing immutable Fabric plan payload. Retains legacy planes/devices/groups/port intents. Omission preserves prior implementation for compatible callers. Validates project/input scope, non-overlapping per-device/domain assignments, published exact profile revisions and applicability. Pending groups may be saved without inventing a profile. |
| Existing `GET /fabric/plan` | Restores confirmed scope/domains/profile assignments after refresh. Each assignment includes stable decision key, exact asset IDs and pinned profile revision; profile names are server-resolved. No latest fallback. |
| `GET /fabric/configuration/profiles/{profile_id}?revision=N` | Configuration handoff reads the exact authorized published revision, including when a newer revision is published. The existing preparation Sheet receives that assignment's member IDs and creates the existing real ChangeSet preview. |

### Deterministic decisions and AI role

Grouping is by requested domain, fixed model revision and explicitly registered/reviewed roles; no hostname role guessing. The latest **published** revision per applicable profile is offered even when a newer draft exists. A unique compatible option is selected deterministically; multiple options are a meaningful user decision. Published profiles remain the original typed Fabric configuration profiles, not a new template store. Current runtime profiles target supported Cumulus switch/router operations; no claim is made that all NOS families are supported.

The new embedded `fabric-network-plan.v1` Skill in `services/api/internal/fabric/skill/NETWORK-PLAN-SKILL.md` uses the existing `fabric.planning` route/Gateway and approved Knowledge service. Context includes fixed input references, model/role/device groups, actual registered port coverage, connection endpoint incidence counts, explicit planes and compatible typed profile parameters. Output is advisory, bounded per group and checked against supplied group/profile/revision/citation references. It cannot replace explicit user choices. Failure retains editable deterministic candidates; AI is never a save/execution gate. No call is made on opening the page. The Device engineering-review drawer stays devices-only.

### Scope, routing and lifecycle

Shared selected device CIs persist per account/project/deployment; a confirmed plan restores its own scope when no selection is present. A changed selection does not silently change saved assignments. Cross-route handoff carries `plan_group`, `plan_profile`, `profile_revision`, `plan_revision`; the group key prevents two groups sharing one profile from receiving each other's targets. Configuration compares the fixed CMDB source before preparing and never silently rebases historical intent. Confirming a plan does not advance asset implementation status.

Inherited connection fields are reused by configuration preparation and validated using their resolved values, so prefilled hosts enable the existing preview action without a redundant edit. Plan/profile signatures participate in the existing per-CI version-difference notice; unrelated groups are not marked changed.

### Actual verification and remaining limits

- Focused Go tests retain all 64 group members and check unique/ambiguous/invalid profile decisions. Isolated PostgreSQL integration migrated through69, exercised unsaved generation, confirmed persistence, CAS409, invalid AI fallback, exact old profile revision after publishing a newer version and out-of-scope profile rejection. Original Fabric integration remains passing; temporary DBs cleaned.
- Go/TS generation and affected Go compile/test, frontend TypeScript/ESLint/build passed. Existing unrelated Flows build warnings remain. No schema migration or frozen CMDB core change.
- Real configured Provider and browser1440/1920 on the existing explicit QA project `6273789a-1f92-48db-9b45-10402741c46a`:8 selected devices,3 decision groups/assignments, explicit generation, confirmation r2, refresh restoration, exact two-device group handoff and actual ChangeSet `preview` with pinned profile r1/plan r2. No device execution launched. Screenshots/receipt: `docs/qa/fabric-network-plan/`.
- Missing domain profiles remain local pending decisions. Routing IPAM/ASN/Peer, actual NOS and port selection are supplied or checked at the applicable existing configuration step, not guessed during generation. Formal IPAM publication and undeployed input sections remain the previously recorded upstream dependencies. This does not implement another network authoring/import subsystem, CMDB fact model or hardware UAT/SLO.


## Persistent calculations and unified Fabric task history — 2026-11-17

**Fabric0.8.0**, existing CMDB/Topology/Flows versions unchanged. This is an authorized compatible addition to the preceding network planning increment.

| Operation | Consumer and ownership |
| --- | --- |
| `POST /fabric/background-tasks` | Explicit plan generation, devices-only engineering review and configuration-difference preview. Request identifies exactly one typed existing input and a UUID idempotency key. Returns202 with persisted task identity immediately; does not launch device commands. Planning/review requires blueprint.write; preview requires configure. |
| `GET /fabric/background-tasks/{task_id}` | Scoped task state, original typed request, actual failure message and typed candidate/review result or resulting ChangeSet ID. Restores progress/results after navigation and refresh. |
| `GET /fabric/task-records` | Project/deployment-scoped unified history, optional type/input-version filters and bound cursor pagination. Includes existing discovery tasks, ZTP batches, configuration changes/execution/readback, historical plan imports and the new background calculations. Lists summaries only; original native detail/Flows logs remain authoritative. |

The existing leased jobs worker is extended with an explicitly registered `fabric` calculation handler; no new workflow engine or device worker. Fabric owns `background_task` request/result/state, atomically linked to the existing queue through the queue owner's `EnqueueTx`. Goose70 adds this table/indexes and allows the new project-scoped queue kind. It does not change Kickoff's import/projection/knowledge handlers or CMDB facts.

Tasks retain initiating actor, authorized project/deployment, exact workspace/input and typed parameters. Domain services recheck current grants and pinned revisions when processing. Browser disconnects do not cancel jobs. Server restarts resume persisted jobs through the existing lease mechanism; recovery of an interrupted running attempt waits for its lease expiry. Terminal calculation failures are recorded for explicit user retry, not silently repeated device executions. Preview ChangeSet uses a stable task-derived ID; a retry after its commit reuses that artifact instead of duplicating it. Results are persisted and never automatically confirmed as a plan or launched as device execution.

Frontend `/projects/:projectId/fabric/tasks` is a real sixth Sidebar child route, including collapsed navigation and bilingual labels. Plan/review/preview show progress locally and recover the latest matching task; full history is filtered/paginated with one result Sheet. Configuration preview results are matched to exact profile revision and target IDs. All task types retain their original actionable workspace/detail links; original task creation/execution controls are preserved. History queries independently scope and page each indexed source before bounded target aggregation; list payloads exclude parameters, full candidates, targets and native logs.

Verification: isolated PostgreSQL migrations through70 and real HTTP/DB integration cover queueing/idempotency, task completion after the submitting request ends, recoverable persisted input/results, unchanged saved Plan, project isolation404 and multi-source cursor/filter behavior. Affected Go compilation, Go/TS generation, frontend build/lint, contract lint/layout checks and real browser1440/1920 navigation/refresh/result handoff are required for this increment. Browser evidence is `docs/qa/fabric-tasks/`; no device launch is part of this task.


## Engineering-plan results, inherited structure and concrete targets — 2026-11-17

**Fabric0.9.0** replaces the Profile-first planning result UI. Existing fixed input, confirmation, background task, configuration preview/execution, CMDB and Topology wire contracts are preserved.

- `FabricImplementationPlan.network_context` is an optional typed read-only context saved with the candidate/confirmed plan: explicit network memberships, roles, model names and complete stable member IDs, whole-member-device registered port counts and connection **endpoint incidence** counts. It never calls incidence counts unique cables or infers a plane/role from a hostname. Multiple explicit planes retain their distinct memberships; group counts may overlap and cannot be summed as unique project inventory. Unknown classifications are explicit.
- Generation reads preparation/coverage once in bounded200-device batches and shares it with deterministic context and optional AI. Confirmation recomputes the context from the owning fixed CMDB input and submitted Fabric intent, so client-edited summaries cannot become claimed facts. No new fact storage or migration.
- A still-compatible, previously confirmed exact configuration revision remains selected on regeneration, even after a newer revision is published. Existing confirmed revisions are batch-read alongside latest published alternatives; an explicit new choice can replace them. Configuration names/versions remain secondary reference metadata.
- Results organize **inherited network organization → devices and concrete target settings → meaningful decisions → next implementation actions**. Baseline DNS/NTP/timezone, port speed/MTU/FEC/Breakout, explicit routing/peer/BFD settings and RoCE PFC/ECN/queue/buffer parameters are rendered from their existing typed configurations. Missing values remain missing, absent fields are not applied settings, and an explicit empty array means clearing that list. Multiple alternatives are compared by actual parameters, not opaque Profile names.
- Device pages use existing `GET /fabric/devices` with exact40-ID windows. Single-device ports/connections use the existing CMDB `fabric-input` generated client and the same Release/Revision,40-record cursor pages; no project-wide port download. Old input versions cannot silently read current devices. Previously saved plans without context remain readable, labeled as lacking saved aggregate context rather than receiving invented groups.
- Corrected `fabric-input?section=connections&asset_id=...`: both endpoints must remain members of the authorized fixed Release; the asset filter selects **incident** connections at either endpoint instead of demanding both ends belong to that one asset. Page-only enrichment resolves device/port names from immutable member versions, not live CI names. Existing canonical optional Connection identity/name fields are reused; no CMDB model, route or new endpoint.
- Matching targets is not actual configuration compliance. Port-default policies identify no selected physical ports until the existing configuration step selects them; repeated hostname/Router ID across a group is a concrete decision to review. Formal IP dependencies are flagged only for applicable routing. Configuration preparation still compares actual NOS/identity/configuration before explicit device execution. AI advice is displayed with the affected decision, never as a replacement for target settings.

Verification: focused explicit/multi-plane/count rules; real PostgreSQL/HTTP coverage for singleton incident connections with pinned readable endpoint names, exact old target revision after publication and regeneration, unchanged confirmation/task behavior. Real1440/1920 browser evidence: `docs/qa/fabric-plan-results/`. Original IPAM publication/remaining input sections, other NOS families and hardware/SLO limitations remain unchanged; this increment does not guess or allocate missing IP/ASN/peers.


## Configuration workbench: confirmed-plan generation and reviewed commands (2026-11-17)

Current compatible Fabric HTTP increment: **0.11.0**. This section supersedes the Profile-first Configuration entry; it does not change Device, Network Plan, ZTP, CMDB/Topology ownership or other modules' APIs.

- Configuration consumes the confirmed Fabric Plan and its fixed project input. `POST /fabric/background-tasks`, kind `configuration_preview`, now accepts exactly one of legacy `configuration` or `configuration_plan`. The latter carries `workspace_revision`, `plan_revision` and selected `domains`; the server resolves exact assignments, profile revisions, original asset IDs and explicit port intents. No client-selected latest profile or repeated asset import is involved.
- The original persisted queue and ChangeSets remain the only calculation/execution records. Each assignment gets a deterministic child ChangeSet ID under the parent task, reused on lease recovery. `GET /fabric/background-tasks/{task_id}` returns `configuration_result` with fixed versions, distinct project target count and per-group `decision_key`, domain, target count, Changeset ID or concrete missing/error message. Successful groups include real ready/unchanged/attention counts; generation is not deployment success. Missing configuration goals affect only their device/domain group.
- No command runs during generation. Reading/comparing/authoring does not require a Flows binding or SSH credential. Actual execution still requires the original device identity/NOS/connection and exact supported adapter, plus project permission and explicit review. Port defaults expand only onto explicit stable ports, never inferred neighbors or arbitrary model ports.
- Existing `PUT /fabric/configuration/changesets/{id}/commands` supports `use_generated: true`, empty `targets`, and optional `generated_target_ids`. This explicitly saves **each device's own** generated commands without browser-wide target downloads or copying one device's parameters across a group. Previously saved edits and explicit exclusions are preserved. Manual `targets` remains compatible and mutually exclusive. Every save produces an immutable revision/digest and invalidates the previous approval; submission names the exact saved revision/targets.
- Current command editing/AI assistance uses the owning Fabric endpoints and existing AI Gateway/approved knowledge. AI returns a candidate; the operator explicitly applies and saves it. Reviewed native `fabric.switch_commands.v1` executes saved NVUE vectors through existing Flows/Kestra and appends no commands; explicit apply appears in the script reviewed by the user. `fabric.switch_configure.v1` and its existing readonly collection remain compatible. This is still the supported Cumulus/NVUE device family, not arbitrary NOS support.
- Frontend entry is `/projects/:projectId/fabric/configuration`: confirmed device/network scope and applicable configuration categories → persistent generation → group/device commands, differences and batch save → submission review with connection/Flows settings → inline execution/readback results. Task history can restore the parent using `configuration_task`, and legacy single-ChangeSet links remain valid. Completion/delivery and reusable-template management remain available as secondary functions.
- Persistence: migration **00071** is the previous command-workbench increment; this plan-driven addition uses existing task/result and ChangeSet storage and adds no new migration. Existing CMDB engineering facts and frozen consumption semantics are unchanged.
- Verification for this increment is generated Go/TypeScript clients, static Go build, TypeScript and affected ESLint/diff checks. Per user instruction, no new browser/SSH/AI execution regression was run; UI regression is user-led. Previous screenshots describe previous implementations and are not evidence of this new entry. No new production SLO or hardware acceptance claim.


## Network Plan: AI parameter candidates and confirmed device targets (2026-11-17)

Fabric **0.12.0** is a compatible increment to the original Plan API. No CMDB/Topology model, migration, route or external execution API is replaced.

- `FabricPlanAssignment` now optionally carries canonical `configuration`, `port_defaults`, `device_targets` and `hostname_from_device_name`. Templates remain fixed-version capability/default references; explicit project parameters belong to Fabric Plan, not the model catalog or physical observations. Shared fields inherit template defaults; explicit per-device fields override shared fields; arrays replace, including explicit clearing. The hostname option is an explicit operator choice to use each original device's registered fixed-input name; device hostname overrides take precedence.
- Existing PUT `/fabric/plan` saves these targets in the original immutable Plan Revision, with original CAS/project scope. Target CIs must belong to the assignment. Explicit port selections are checked in batch through the owning CMDB read service against their observed owner, not by names or browser assumptions. Configuration domain and canonical schema validation remain server-side. Regeneration preserves confirmed fields for the same stable decision key and filters per-device targets to the new exact scope.
- `fabric-network-plan.v2` uses the existing `fabric.planning` Gateway, tenant policy, model routing and approved Knowledge Pack. Context now includes explicit Plan and authorized fixed Model Revision specifications, alongside real role/plane/port-intent context and compatible profiles. Optional typed parameter candidates use the canonical configuration schema, not a second DTO or raw commands. Vendor-specific parameter proposals require supplied approved citations; the runner prevents invented site DNS/NTP, group hostnames and unsourced routing identities from entering parameter suggestions. Invalid suggestions do not discard other valid advice or block manual confirmation.
- `FabricPlanAdvice.configuration_suggestion` and `port_defaults_suggestion` are **candidates only**. The real Network Plan UI shows their meaningful parameters and explicit adoption action. User adoption and final Plan confirmation are separate from device execution. The parameter editor reuses the existing domain controls, supports shared baseline/port/RoCE settings and explicit device hostnames/routing/port selection, and keeps the draft until confirmed. Device details/target summaries use effective confirmed parameters rather than the unchanged source template.
- Plan-driven command generation consumes the confirmed merged targets. Already resolved device targets are not merged back under old template values, and explicit device port settings are not overwritten by reusable defaults. Multiple devices do not receive one shared template hostname or Router ID. Parameter changes affect only relevant CI input signatures; original artifacts and completed evidence remain immutable.
- Corrected DNS IP-union serialization so actual address strings enter NVUE argv. DNS/NTP lists are explicitly replaced/cleared; Cumulus5.16 NTP generation and official readback templates use `system ntp`, following NVIDIA's [NTP reference](https://docs.nvidia.com/networking-ethernet-software/nvue-reference/Set-and-Unset-Commands/NTP/) and [DNS reference](https://docs.nvidia.com/networking-ethernet-software/nvue-reference/Set-and-Unset-Commands/DNS/). Existing saved Flows/bindings retain their fixed versions; changing source blueprints does not silently rewrite a previously bound flow.
- Boundaries remain: no guessed IP allocation/ASN/BGP neighbors, arbitrary ASIC tuning, universal NOS support or automatic CMDB writes. RoCE mode uses the supported NVUE preset; custom queue/buffer programming and numbered-interface IP assignment are not newly implemented by this parameter increment. Existing IPAM references stay authoritative. No claim that a generated candidate is installed or that current data is complete.
- Verification: actual generated Go/TypeScript code, Go build, focused planning merge/explicit port/IP-union/site-source/CI-signature regressions, TypeScript and affected ESLint. No live AI, browser, SSH or equipment execution regression in this increment; do not claim model quality or hardware acceptance from unit fixtures.


### Configuration generation result visibility correction (2026-11-17)

Wire version remains 0.12.0. `unchanged` targets retain full target command suggestions for review; old artifacts can reconstruct these solely from their frozen target and port-name mapping. They are excluded from generated batch adoption by default. Saved/reviewed/submitted command revisions are unchanged. Entering the configuration review/result view without a selection resolves the first valid ChangeSet from the existing generation result. Command-assistance v2 consumes the artifact's exact historical Plan/input and CI/model context, not only the source Profile. An empty AI script is a valid no-change candidate, not a forced invalid-output error; the UI does not adopt empty suggestions. This does not add configuration goals, silently upgrade a project Plan, execute commands or change CMDB.


## Project targets, official knowledge and actual plan generation — 2026-11-17

**Fabric 0.13.0** is the current compatible increment. This section supersedes the 0.12 template/site-parameter authority wording. No new endpoints, CMDB/Topology wire changes, database migration or alternate configuration engine.

- `FabricPlanAssignment.inherit_profile_parameters` is optional: omitted/true preserves existing saved template semantics; false starts from explicit Plan parameters only, then applies explicit device overrides. A template example DNS/NTP/ASN/Router ID is never evidence of a project value. Newly AI-prepared project targets do not implicitly inherit examples. Explicit legacy profile selection remains compatible. Saved Plan Revisions and artifacts are immutable.
- `port_selection_source=confirmed_connections` is an explicit adopted Plan policy. The CMDB-owned scoped read adapter pages the accepted input's exact connection endpoints once for the selected devices; only their stable local physical Port IDs receive the adopted policy. Explicit Port Intents and per-device port overrides take precedence. No all-spare-port activation, model-derived port identity or hostname-based binding. Model capability summaries distinguish Expected from actual connected ports.
- Optional `domain_scopes` holds exact stable device sets per domain. Missing key preserves legacy whole-target scope; an explicit empty set means not applicable. Scopes are validated as subsets of the same authorized original input. Configuration generation reports genuinely unconfigured members against the domain's own scope, so management-only equipment is not a missing RoCE target. A pending, unadopted parameter group returns `missing_information` with its actual decision text, without creating an empty ChangeSet. Other groups proceed normally.
- AI Skill `fabric-network-plan.v3` must address every supplied decision key and return typed applicability (`applicable`, `requires_input`, `not_applicable`), justified parameter candidates and exact citations. The same optional applicability is preserved in Plan Advice. Hostname-by-registered-name and confirmed-connection-port selection are explicit candidate policies, not AI facts or direct writes. User adoption and immutable Plan confirmation remain separate from execution. Existing confirmed group/device parameters remain authoritative. Plain Ethernet compute does not by itself establish a RoCE requirement.
- Knowledge retrieval selects implementation topics at the compatible NOS version. Four actual NVIDIA Cumulus5.16 articles were ingested, scanned/extracted, approved and added to a new active Knowledge Pack **01a1e8c6-ce9c-7ed8-bd8b-5fa064b7fb10**, retaining every previous source. Original imports remain pinned to their prior revisions. Sources: [Quick Start](https://docs.nvidia.com/networking-ethernet-software/cumulus-linux-516/Quick-Start-Guide/), [Switch Port Attributes](https://docs.nvidia.com/networking-ethernet-software/cumulus-linux-516/Layer-1-and-Switch-Ports/Interface-Configuration-and-Management/Switch-Port-Attributes/), [RoCE](https://docs.nvidia.com/networking-ethernet-software/cumulus-linux-516/Layer-1-and-Switch-Ports/Quality-of-Service/RDMA-over-Converged-Ethernet-RoCE/), [Basic BGP](https://docs.nvidia.com/networking-ethernet-software/cumulus-linux-516/Layer-3/Border-Gateway-Protocol-BGP/Basic-BGP-Configuration/). No TOC-only knowledge is claimed as sufficient configuration evidence.
- Planning context contains compact exact-model capability summaries rather than duplicated port/component/evidence templates, and the compatible Profile menu excludes example site parameters. The existing `fabric.planning` task timeout is used rather than being silently reduced to the Provider connection-test timeout (configured120s versus30s in this environment). Shared Gateway context limits, permission/policy checks and all other tasks' timeouts remain unchanged.
- Actual live verification used the existing authorized project **6273789a-1f92-48db-9b45-10402741c46a** with8 registered SN5610 devices and its fixed CMDB Revision **d15d5312-0cee-433a-8d97-ab9d32f0f8c0**. Configured model returned12/12 decision groups in task **4cc296c2-8b59-4fe3-be76-d7852852743d**. Operator adoption saved Plan **r4**:8 unique device hostnames, connected-port policies for4Leaf+2Spine, management RoCE excluded. Generation produced **72 target commands** (8 hostname +64 interface policy commands), not UTC-only output. OOB has no confirmed connection endpoints; routing has no confirmed site ASN/Router ID/peers; compute RoCE remains an explicit unadopted proposal. These are genuine project inputs, not fabricated successful configuration or blockers for other groups.
- Verification includes actual Go/TypeScript generation and compilation, affected ESLint, targeted planning/domain tests, OpenAPI validation (existing unused-component warnings), and the real model→saved Plan→generated target API chain. No SSH/Flows execution, approval, CMDB fact write, hardware acceptance or production SLO claim. UI regression remains user-led for this bounded logic correction; old screenshots are not claimed as new evidence.
