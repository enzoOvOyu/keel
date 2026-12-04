# Fabric API implementation baseline

Current module HTTP versions are listed in the generated [contract version index](README.md#1-正式-http-契约). The increments below record implementation and acceptance history. Cross-module consumption is frozen in [Kickoff–Fabric Network Input §13](consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#13-当前-fabric-消费冻结2026-11-18).

Fabric 0.43.0 移除独立 ChangeSet 审批。项目配置权限 `fabric.configure` 同时覆盖配置编制、提交实施、回采、ZTP 和交付。提交预览须匹配已保存命令的修订、摘要和目标范围。旧 `approved` 工件仍可提交，历史审批人保留供审计。

Fabric 0.42.0 在既有配置预览、工件与设备回读中提供可选字段 `addressing[].ipv4_forwarding`、`routing.ebgp_multipath_relax`。编译依据固定规划中的计算网端口和 Leaf 角色，仅在已确认的 Cumulus RoCE 三层 IPv4 端口及存在多个不同外部 ASN 的 Leaf 上缺省启用相应能力。用户明示的布尔值及单路径设置优先。CMDB 1.27.0 在实际观测记录保存设备读出的值，空值代表无证据，`false` 为已读回的关闭状态。保留同一 Planning Revision 和既有执行、签收接口。 [B300 复查](../docs/qa/b300-rocev2-provision-2026-12-04/FULL-WALK.md#转发和多路径修复后)

Initial historical increment (2026-11-16). HTTP authority: `openapi/fabric.yaml` **0.1.0**, aggregated by `openapi/openapi.yaml`. This is the first delivered input/intent/advice slice, not completion of F0–F9 or hardware UAT. Existing CMDB1.5.0 / Kickoff1.11.0 / Topology1.6.1 / Flows2.2.0 wire schemas remain unchanged.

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


## Device-oriented compilation and one batch submission — 2026-11-17

**Fabric0.14.0** supersedes the per-assignment execution split in0.11–0.13. Existing routes, standalone profile previews, saved artifacts and Flows execution contracts remain compatible. CMDB/Topology/Kickoff/Flows wire models are unchanged.

| Stage | Input → output | Ownership and behavior |
|---|---|---|
| Implementation devices | Accepted fixed input + preparation → stable CI/model/role/plane/connected-port coverage and known management connection | Reuses owning CMDB reads and Fabric preparation; no duplicate assets/IP allocation. Device list shows which confirmed planning modules already have parameters. Credentials are not sent to the model. |
| Network Plan | Selected domains and exact model/role/NOS-compatible policy + approved knowledge → complete reviewable typed draft | Validated parameter proposals enter the draft, retaining confirmed group/device overrides. One Plan confirmation, without mandatory per-group adoption. Missing site parameters remain specific gaps. A requested lossless plan is not withheld because old observed RoCE configuration is absent. |
| Configuration | Fixed confirmed Plan + selected implementation domains → **one ChangeSet**, each stable CI exactly once | Domain building is internal; compound device configuration and dependency-ordered commands are the artifact. Wrong/incomplete module inputs become typed per-device issues, leaving other valid modules intact. |
| Review / execution | One saved command revision/digest → existing explicit submission + Flows batches | Each device keeps its own script and one explicit apply. Repeating an already-saved generated batch returns the unchanged revision and preserves exclusions/edits; stale revision still conflicts. Native executor appends nothing. Existing batches of at most200devices remain internal; no per-domain manual submissions. |

Contract additions (optional, generated in Go/TypeScript); preview binding/flow revision zero is explicitly valid until an execution binding is resolved:
- `FabricConfigurationPlanResult.changeset_id`: one unified artifact. `groups` remains diagnostic planning coverage for compatibility, never a list of required execution tasks.
- `FabricChangeSet.configuration_domains` and the same field on summaries: explicit selected domain scope. Empty/absent means legacy single-profile behavior. Legacy `profile_id/revision` remains a compatible adapter anchor; complete fixed policy references remain in the artifact's immutable historical Plan, not a claim that this anchor's domain is the whole implementation.
- `FabricConfigTarget.module_issues[]`: typed `domain/code/message` for omitted modules. These do not block other complete modules from generation or explicit execution. A selected device with unresolved module issues cannot be declared fully delivered merely because its partial commands succeeded.
- Goose72 adds only Fabric artifact metadata (`configuration_domains` array and typed issue-array storage), not a second asset/configuration fact store. CMDB observations and project progress ownership stay unchanged.

Generation order is baseline → interfaces → routing → QoS/RoCE; the reviewed script has one final explicit apply. Explicit device port selections override Port Intent, which overrides fixed confirmed-connection selection. A module with invalid port identities/routing inputs is omitted with a concrete issue; an unsupported NOS or unresolved hardware identity still cannot be executed as a verified compatible device. Generation/reading requires no Flows binding or credentials; execution retains the original supported-adapter/identity and review boundaries.

UI: project-scoped Configuration → generate → left device list / middle full script / right actual command-module navigation. Categories derive from current script lines, including user edits, so clicking highlights all corresponding real lines and scrolls to them. No fixed line offsets, fake commands or copied script across unique-device compound targets. Legacy explicitly shared-script authoring remains available only for legacy single-profile artifacts. Device drafts, exact artifact/CI URL selection, results, task history and existing execution review are preserved. Source links from planning now lead to the unified generator rather than profile-specific execution setup.

Current deterministic adapter scope is baseline hostname/DNS/NTP/timezone; interface state/speed/FEC/MTU/breakout/description/bond membership; supported BGP/ECMP/BFD/policy references; and the official Cumulus5.16 NVUE RoCE mode preset. Preset selection generates actual `nv set qos roce mode lossless`, not fabricated explicit threshold/queue/buffer writes. `fabric-network-plan.v5` retains only executable preset mode from AI RoCE proposals; vendor example readback thresholds are not site targets. Existing operator-confirmed parameters remain authoritative. VLAN/VRF lifecycle, numbered-interface address assignment, complete MLAG/EVPN, arbitrary ASIC buffer tuning and management account configuration are **not newly implemented by this task**; reviewed NVUE editing remains available, and these gaps must not be advertised as automatic generated capability. No blind IP/ASN/peer allocation.

One contextual command-assistance request now receives the current device's applicable domain set and exact historical Plan, not the anchor profile's single domain. It reuses version-matching official knowledge and compact model specifications. It cannot add management RoCE because a different project device uses it. User adoption/save/review is still explicit.

Runtime fix: the main frontend proxy now addresses `keel-v2-dev-backend:8080` directly. The separately running Flows preview also advertised Docker alias `backend`, which caused alternating old/new schemas for identical browser requests. The preview remains running; the main frontend no longer routes to it. Ports/access bindings remain unchanged.

Actual verification: project6273789a-1f92-48db-9b45-10402741c46a, fixed CMDB d15d5312-0cee-433a-8d97-ab9d32f0f8c0. Real model taskfe18354b-9bca-4624-b595-ddbb763f67a5 generated complete typed lossless candidates without another adoption gate (v4); v5 additionally normalizes unsupported example thresholds, covered by the domain test. Confirmed test Planr6 and generation task3986aaba-e792-46ec-8f38-3396f422fb7a → artifacte70d6628-e50e-585e-8d46-020fe2b14ff9:8unique switches,6lossless targets,78generated target commands. OOB has no RoCE command; unknown OOB port bindings and site routing values remain per-device omissions. Batch command save covers8unique devices, with one apply each; no SSH execution/approval/delivery was performed. Go/TS generation/build, focused domain/navigation tests, OpenAPI validation, and actual browser1440/1920module highlighting/refresh are verified. Evidence:docs/qa/fabric-device-configuration/. This is not hardware acceptance, universal protocol completeness or a production SLO claim.

## Device address authoring and planned/observed comparison — 2026-11-17

Current compatible Fabric HTTP **0.15.0**. This increment supersedes the earlier assumption that Fabric must wait for an upstream IPAM Release before an operator can author switch address goals. Existing CMDB/Topology/Kickoff contracts and fact ownership remain unchanged.

- The existing `PUT /fabric/devices/preparation` accepts typed optional `addressing` goals: management, loopback, and explicitly named interfaces; IP/prefix lists, VRF and gateway. Missing property preserves saved goals, `[]` removes saved goals. Removing a goal does not silently remove an address from a device. Fabric stores desired configuration, not another IPAM allocation registry or CMDB fact store.
- The existing device list returns effective `addressing` and separately preserved `inherited_addressing`. Explicit Kickoff source prefixes are reused; a bare connection hostname/IP is never silently assigned a prefix or converted into an allocated address. Device discovery is not a prerequisite for naming a planned interface. UI and Excel use the same CAS/authorization/validation service; the selected stable CI must belong to the accepted project input.
- Prefixes are parsed with `net/netip`, retaining host bits; IPv4/IPv6 and explicit gateways are supported. Defaults for the Cumulus target are management VRF `mgmt`, other interfaces `default`; operators may specify another VRF. The scoped duplicate check applies to the same authorized project and VRF, not a global address uniqueness rule. This first address editor supports unicast targets, not authoring shared/anycast allocation groups; it does not claim IPAM allocation/publication/release is implemented.
- `FabricImplementationPlan.address_targets` captures the exact per-CI goals and preparation revision when the existing Plan confirmation operation runs. Single/batch UI save first persists preparation and then updates the current confirmed Plan through its original CAS operation; if that second operation fails, the UI reports the already saved rows. No AI rerun is required. Existing artifacts and submitted command revisions remain immutable. A device outside the current implementation scope is not silently added to that scope.
- Generation takes management goals under baseline, loopbacks under routing, and other interface addresses under ports. The supported Cumulus5.16 adapter produces actual NVUE address/VRF/gateway commands and retains the original one-script-per-switch, single explicit submission flow. Goals are additive configuration targets, not implicit deallocation; omitted goals generate no destructive address-removal commands. No address edit installs a NOS, runs SSH, or turns planning into observed/verified facts.
- Official syntax: [Cumulus5.16 Quick Start](https://docs.nvidia.com/networking-ethernet-software/cumulus-linux-516/Quick-Start-Guide/) and [Interface Configuration](https://docs.nvidia.com/networking-ethernet-software/cumulus-linux-516/Layer-1-and-Switch-Ports/Interface-Configuration-and-Management/). Static management disables the matching DHCP client; IPv4/IPv6 use their explicit NVUE branches. Gateway and interface values remain separate argv tokens.
- Excel's original preparation sheet keeps identity/access columns and read-only address summaries. The additional **接口地址** sheet is the editable address authority: one interface target per row, stable CI, purpose, VRF, prefixes, gateway and explicit update/delete action, with preserved revision/input references. Multiple loopbacks and ordinary interfaces are retained rather than collapsed into a single cell. Removing a target in this sheet requires an explicit delete action; blank addresses are not silently interpreted as device address deletion.
- The overview prioritizes device/model, management goal/current access address, Loopback, role/plane, current NOS/target platform, delivery progress and actionable gaps. It does not perform per-device execution/profile/IPAM requests. Profiles are reused by exact revision; retained device evidence is queried for the current page in one project-scoped batch. Legacy successful discovery outputs are read once through the existing owning Flows service's internal batch evidence port and retained as Fabric read-side evidence; this port does not refresh Kestra, expose a new HTTP API or query Flows private tables from Fabric.
- The drawer separates **planning** (fixed Kickoff plus Fabric goals) and **actual** (successful native collection/readback). Unknown fields stay unknown. Partial configuration readback does not erase older successful interface/MAC/hardware values; `field_observed_at` preserves each retained field's observation time. The existing model/source facts are not overwritten by view composition. IPAM's unimplemented read endpoints are no longer prerequisites for this UI; the actual column uses real collected addresses and never copies requested goals as actual values.
- The official collector now records native interface prefixes/VRFs, and the official configure/readback source reads actual NVUE/kernel values. Existing project Flow Bindings remain pinned; users must explicitly adopt the updated official Flow Revision before expecting the new address readback fields from a previously bound old script. Absence in an old result is not a successful match. Formal CMDB IPAM allocation/Revision/Release writeback remains an independently recorded owner capability gap; no substitute IP facts/API is introduced here.
- Forward migrations73/74 add controlled typed-goal/evidence storage and narrow page-query indexes in Fabric only. Runtime/Go/TypeScript/schema artifacts are generated from the existing OpenAPI source. Acceptance receipts and real1440/1920 screenshots: `docs/qa/fabric-address-planning/`.

List/detail precision: `GET /fabric/devices` returns observed identity/NOS summaries by default, with `details_deferred=true`; it does not transfer every device's interfaces/addresses. The independent implementation detail and drawer use `include_observed_details=true` for one stable CI. Both the request shape and cache key retain the project/input context. Current local browser receipts record real response byte counts; no production SLO is claimed.

## Managed Kea DHCP environment — 2026-11-17

Fabric HTTP **0.16.0**. User-authorized increment to taskbook §7; CMDB/Topology/Flows contracts and existing ZTP batch operations remain unchanged.

| Operation | Consumer / behavior |
|---|---|
| `GET /fabric/ztp/environment` | ZTP page: current project/deployment workspace network settings and optional initialization-resource references; revision0 means no settings saved. |
| `PUT /fabric/ztp/environment` | `fabric.configure`, CSRF + expected `revision`; typed interface/subnet/pool/router/Keel URL, NOS image URL, parameter URL and script reference. Stores Fabric intent only; no lease, installation or task is created. |
| `POST /fabric/ztp/kea/probe` | `fabric.read`, CSRF; probes backend-configured Control Agent and the actual DHCPv4 service. Returns checked_at/version/reachable/ready/native error and **only this workspace's** subnet names. `reachable` is not site-network reachability. |
| `POST /fabric/ztp/kea/apply` | `fabric.configure`, CSRF + exact saved environment; serial native config-get/test/set/write preserving other workspaces' subnets. Returns the actual post-apply probe, not synthetic success. |

Migration75 is a Fabric-owned workspace settings record with CAS revision. No CMDB model, lifecycle or frozen consumer change. Generated Go/TypeScript types are the wire authority. One shared Kea DHCP service owns leases; passwords stay in private deployment configuration, not project API bodies. Network configuration is applied only on explicit action; resource changes do not execute a task or invalidate an unchanged DHCP network tag.

Readiness means the service's native sockets are ready, DHCP is enabled and the project network matches the saved intent. Missing management VLAN/Relay connectivity remains a deployment fact, not an extra application approval gate. Native configuration/socket errors are surfaced. No additional readiness gate is added to legacy ZTP/discovery/configuration routes.

**Reserved integration:** resource URLs/references are project metadata. New script import, NOS-image delivery/installation, per-device MAC/IP/Option239 reservation publication and Flows batch execution are not implemented by this increment. Existing ISC manifest/manual publication and fixed-script callback remain available under the existing batch UI. Do not feed an ISC fragment into Kea or assume a ready address pool starts provisioning. Subsequent integration uses existing Flows/CMDB owning interfaces; no second execution engine or IPAM is created.

Implementation and native/browser proof: `infra/dev/kea/README.md`, `docs/qa/fabric-kea/`. Real DHCP DORA is validated on an isolated Docker network, not site hardware or production SLO.

## Native ZTP publication without Flows — 2026-11-17

Current **Fabric HTTP 0.17.0**. This user-authorized increment supersedes the 0.16 paragraph that deferred *all* device boot integration. Only new custom-script import and Flows bulk dispatch remain reserved. Existing fixed Flows profiles and all other modules remain compatible.

- Existing batch creation accepts optional profile_id/profile_revision. Omission selects the **Keel built-in device-local Cumulus bootstrap**, explicitly source_kind=builtin; it is not represented as a Flows file or Execution. Existing explicit Flows profile references continue unchanged. Built-in script revisions are content-addressed immutable profiles; preserve their source bytes/version when extending them.
- Batch creation captures the saved typed ZTP environment and boot_mode (`cumulus` or `onie`). `management_address` is optional per target; explicit values win, otherwise reuse an explicit IPv4 management target from Fabric preparation, otherwise let DHCP allocate dynamically. No address is guessed from a device name or model. Static addresses use the existing target COPY; no second IPAM allocation domain is introduced.
- `POST /fabric/ztp/batches/{batch_id}/kea-publication`, fabric.configure + project authorization/CSRF: native config-get/test/set/write; preserve other MAC reservations, update the selected MACs, reject conflicting unicast reservations, and mark publication only after persistence. Cumulus uses Option239; ONIE additionally uses the explicitly configured installer URL in Option114. Kea2.6 has a standard definition for114, so no conflicting custom option definition is added. Latest explicit publication owns the selected MACs; it does not erase old batch history.
- Published boot settings apply on the device's own boot/provisioning lifecycle. This is **not** a Keel SSH/batch executor, nor a switch reboot command. ONIE fetches its installer from the supplied reachable image server; no image bytes/license are fabricated or redistributed by Keel. This does not upgrade an already running NOS by sending ONIE options.
- The device wrapper downloads the fixed batch's parameter URL, sets KEEL_ZTP_PARAMETERS_FILE, and runs the pinned payload. The built-in Cumulus payload applies a supplied NVUE patch and applies configuration; absent parameters means onboarding/identity capture only, never “network configuration complete.” External fixed scripts can read the parameter-file path and NOS-image URL. No unrelated server/file reference is exposed in the wrapper resource envelope. URL values are captured; remote content is **not** claimed to be immutable or checksum-pinned.
- Callback includes optional actual management address and bounded diagnostic tail. It remains separate from planned management_address and is not copied into planned IPAM facts. NOS/SN/MAC follow the existing owning CMDB command; actual successful ZTP address becomes an available Fabric connection default, with explicit user connection settings taking precedence. ZTP NOS/SN joins the existing read-side evidence without treating its partial management discovery as a full replacement port inventory. A downloaded script can acknowledge after download-credential expiry; new downloads retain expiry checks.
- Batch target names are resolved by stable IDs through the CMDB owner using the **batch's original input snapshot**, not latest. UI supports built-in profile, boot-stage choice, optional static IP, native publication, planned/actual columns, and per-selected-device progress. Manual ISC export is retained but collapsed separately; it is never fed to Kea.

Migration76 adds only Fabric source kind, captured environment/boot mode and planned/actual target addresses. No frozen CMDB/Topology/Flows API change. Native API clients and SQL models are generated from the original source.

Proof: `docs/qa/fabric-ztp-native/` records real Kea DORA+MAC reservation+Option239→HTTP download→device-local built-in payload→callback→original CI reconciliation on an explicitly synthetic Docker device, no Flows execution. Native config-test verifies ONIE114 compatibility without applying a fake installer. This is not actual NOS installation, parameter application on hardware or production SLO validation.

Official script references were downloaded into git-ignored `var/ztp-sources/nvidia-cumulus-5.16/`, pinned to NVIDIA/CumulusNetworks docs commit8978e6fb46c7133c83509bb3a56d084e96a9612b. Manifest hashes and original license are retained. Official no-op/USB examples are reference downloads, not the Keel runtime or a complete site-ready implementation.

## Fabric 0.18.0 — ZTP discovery through managed confirmation

- GET /fabric/ztp/discoveries reads active Kea leases for the current workspace's subnet. MAC association uses published targets. Observing a lease never creates a CI. A newer batch only inherits evidence from leases issued during that batch.
- Existing batch creation captures device bootstrap parameters from the confirmed hostname and management address settings. The default native profile uses tftpd-hpa for the first-stage script. The script then requests its identity-bound payload and generated parameters over HTTP(S). Existing pinned profiles and manual DHCP remain available.
- Cumulus uses Option 239. ONIE adds Option 114 and requires a target image and NOS version. With TFTP, the installer shim reports the start and invokes ONIE's local installer after Keel accepts the start request. Cumulus reports the running version after boot. An installer exit or lease alone cannot establish installation success.
- GET /fabric/bootstrap/{token}/parameters delivers the per-target native parameter document. POST /fabric/bootstrap/{token}/progress records device-side initialization and installer progress. Existing callback and original-CI reconciliation remain the authority for actual device identity and NOS.
- POST /fabric/ztp/batches/{batch_id}/management-check persists a scoped request for the existing Fabric reconciler. The check uses the observed management IP and the configured SSH port. It reads an SSH2 banner. POST /fabric/ztp/batches/{batch_id}/confirm records the operator's confirmation after a successful check and original-CI reconciliation. SSH credentials and bulk execution remain in the future Flows integration.
- Native DHCP/TFTP probe reads a real TFTP object. The deployment can set KEEL_ZTP_TFTP_PROBE_HOST independently of the address advertised to switches. UI and task records distinguish discovery, initialization, management checks and confirmed management.
- Migration 77 and generated Go/TypeScript models are Fabric-only. Hardware image installation and NVUE behavior need site validation. Isolation test evidence is under docs/qa/fabric-ztp-workflow.

## Fabric 0.20.0 — Cumulus ZTP 原生接入与 SSH 互信

| 操作 | 数据与结果 |
|---|---|
| `POST /fabric/ztp/batches` 后调用原 `kea-publication` | 现有页面一次启动完成创建和发布。Kea 管理网、引导服务和装机镜像复用已保存的环境；已有关联的 MAC 自动采用。后端按原 CI 复用主机名、管理地址规划、序列号、管理账号及端口。未知 MAC 可从发现记录手动选定。发布异常时保留原批次供重试。 |
| Cumulus 引导与回报 | 设备继续按 Kea Option 239 取引导，适用裸机安装才使用 Option 114。项目 SSH 密钥由 Fabric 自动创建并复用平台加密凭据库，只有公钥写入批次。设备侧脚本应用参数、准备管理账号与授权公钥，回报实际地址、NOS、退出码和设备 SSH 主机公钥。 |
| 关联与确认纳管 | 原 CI 事实关联完成后，Fabric 直接用项目私钥验证设备回报的主机公钥并完成 SSH 认证，随后记录纳管。旧批次沿已有人工确认。单设备连接失败可原地重试，不重跑引导或影响其他目标。实施设备后续读取已记录的实际地址、账号和端口。 |
| `GET /fabric/ztp/batches/{batch_id}` | 现有目标新增可选 `nos_version`、`ssh_host_key_fingerprint` 和 `management_check.ssh_verified`。默认展示设备、实际管理 IP、版本、阶段及失败原因；失败详情和时间线按设备展开。 |

迁移 00080 给 Fabric ZTP 目标增加固定的管理访问信息。现有 Kea/DHCP、TFTP、原 CI、权限、设备回报与批次路由继续使用。ZTP 过程不创建 Flows 工程任务；已有固定文件引用仍可用于自定义脚本。Flows 工作台的执行配置保持其现有生命周期。

### 实施工作台命令下发

和 ZTP 独立。现有 `POST /fabric/configuration/changesets/{changeset_id}/launch` 使用已审阅命令修订与目标列表，逐台冻结连接信息、命令、预期配置与身份参数，经 Flows 2.9.0 工程任务执行。迁移 00079 仅保存配置工件派发关联。现有返回增加 `flows_batch_ids`。旧 Auto Jobs 执行与 Dry Run 按原接口读取。工作台真设备批次的前置身份读取仍待独立验收。

首次提交时，已选目标须具备当前项目及适用部署的有效非备件归属。确认备件与下发事务使用同一归属行协调。范围变化返回 `409 FABRIC_EXECUTION_TARGETS_CHANGED`，整批保留待提交状态。同一命令修订和目标集合的重试返回原回执，集合顺序不影响比较。目标范围变化返回 `409 CONFIGURATION_SUBMISSION_MISMATCH`。历史配置与工程任务可按原版本查看。

## Fabric 0.21.0 — 实施工作台对接准备

- 项目工作台统一为 `workbench/plan`、`workbench/commands` 和 `workbench/results`。旧链接只做兼容跳转，保留 ChangeSet、批次任务和目标 CI，清除重复的结果页参数。
- 正式确认仅针对本次实际选定且已保存的设备和命令版本。未勾选时使用全部已保存目标。正式下发从 Flows 授权配置读取可选项，单项自动采用，多项按需选择，通过原 `launch` 请求的可选 `credential_ref` 传回。绑定模板和旧 Secret 交互只保留于原只读回采设置。
- ChangeSet 返回固定的 `submitted_asset_ids`；迁移 00081 将目标对应的 Flows `flows_batch_id` 在记录派发回执时一并保存。Fabric 原位显示业务核对结果，原生执行日志从该设备所属批次打开。Dry Run 和历史任务保留各自的记录。
- 主开发环境 `5174/8082` 使用当前前后端，主数据库迁移至 81。Flows 工作台的运行态 API 标识与契约同步为 2.9.0。此前已配置的唯一项目执行配置可读取，正式现场设备的 Flows 凭据与主机信任仍按项目配置确认。

### 正式下发联调

- Fabric 的结果入口使用目标 `flows_batch_id` 与稳定 `asset_id`，在同项目及部署范围打开 Flows 工程任务的指定设备。一个工程任务可承载不同设备的不同命令和参数。
- 设备命令或回采失败时，设备程序返回失败退出码，同时保留结构化错误。Flows 记录失败及原始错误，Fabric 从同一回执识别设备身份冲突等领域结果。成功设备仍可完成回采并写入 CMDB；正式交付状态由 Fabric 核对后确定。
- 双设备真实 Kestra 联调覆盖冻结输入、逐设备命令执行与回采、部分失败、重复提交及跨项目读取。沿用已发布的 Fabric 0.21.0、Flows 2.10.1 和迁移 00081。现场设备与独立只读 Dry Run 的现场验收保留原边界。

## Fabric 0.22.0 / CMDB 1.9.0 · 地址回采和交付

- NVUE 同一设备程序负责正式下发与只读回采。接口配置以设备返回的 CIDR、VRF 和网关核对已确认目标，CIDR 保留主机位。只读回采不执行命令队列。配置目标为增量，已存在的额外地址不会造成目标比较失败。 [Cumulus Linux 5.16 接口配置](https://docs.nvidia.com/networking-ethernet-software/cumulus-linux-516/Layer-1-and-Switch-Ports/Interface-Configuration-and-Management/)
- `POST /fabric/configuration/changesets/{id}/dry-run` 与正式下发使用相同项目 `credential_ref`。回采回执的可选 `flows_batch_id` 指向工程任务，旧 `execution_id` 回执继续可读。预览连接设置省略旧 Secret 名称时保留原引用。
- `network.device_configuration` 的实际地址经 CMDB Observation 落入按接口保存的时态配置表。交付复核从 CMDB 读取该事实。固定快照新增 `network_addressing` 分区，Topology 在实际配置栏按需读取。IPAM 分配与规划仍沿各自契约。
- 默认 NE 的 `fabric.configure` 允许创建已核验范围的 Fabric Delivery。CMDB 仅捕获该项目内可读事实，通用资产编辑及通用 Revision 写入继续使用原权限。
- Kea 就绪状态按工作区子网和管理接口判断。遇到新建接口时，Kea 2.6 先刷新现有配置的接口清单，再应用候选。设备列表按同一固定快照对端点等值汇总，分页范围与数量口径保持一致。 [Kea 2.6.3 接口及重新检测](https://kea.readthedocs.io/en/kea-2.6.3/arm/dhcp4-srv.html#interface-configuration)

三台设备与下游输入的实测见 [DZ 第二轮验收](../docs/qa/fabric-dz-sim/retest.md)。

## Fabric 0.23.0 / CMDB 1.10.0 · 纳管版本和实施工作台

- **纳管版本与批次**。现有 `/fabric/ztp/profiles` 可保存固定版本 `boot_version`。已运行 Cumulus 选择 `cumulus`，可记录版本，默认走 Keel 原生引导。ONIE 安装选择 `onie`，需指定目标 NOS 版本和可达镜像 URL。项目脚本仍可绑定固定文件版本。批次锁定引导版本，沿原生 Kea 发布、租约、引导、互信及设备确认，已有脚本版本和历史批次继续可读。镜像 URL 是工件位置；现场安装行为由设备的 ONIE 执行。 [NVIDIA Cumulus ZTP](https://docs.nvidia.com/networking-ethernet-software/cumulus-linux-516/Installation-Management/Zero-Touch-Provisioning-ZTP/) · [ONIE 安装](https://docs.nvidia.com/networking-ethernet-software/cumulus-linux-516/Installation-Management/Installing-a-New-Cumulus-Linux-Image-with-ONIE/)
- **方案编制与实施核查**。Kickoff 发布仍固定原 CMDB Revision。所选稳定设备与端口从该版本读取，端接两端必须属于发布范围。`implementation_review` 提供端接、关联端口和逐项缺口对应的设备 ID。计划按型号、角色和已确认的平面／接口用途组织。版本化的 Cumulus 参考候选可以在缺少项目模板时进入规划，确认后才成为该项目可用的配置版本。AI Gateway 分别检索已审核的参考架构和适用 NOS 文档，给出可追溯的建议。地址、ASN 和邻居等现场值沿同版已确认输入和 Fabric 录入。IPAM 现有编辑与发布语义保持。 [HGX B300 网络架构](https://docs.nvidia.com/enterprise-reference-architectures/hgx-ai-factory/latest/network-logical-architecture.html) · [NVL72 网络架构](https://docs.nvidia.com/enterprise-reference-architectures/nvl72-ai-factory/latest/network-logical-architecture.html)
- **命令、实际回采与交付**。逐设备保留完整命令审阅与单目标派发，密集端口载荷可压缩。端口配置枚举增加 `1G`。`operational_checks` 独立记录已采集的端口运行状态、BGP 邻居及 RoCE 计数器覆盖，保留历史结果的兼容读取。确定的运行异常进入目标处理；读取计数器只表示取得证据。交付从已核对目标进入，以 CMDB 批量读取的当前地址、端口、路由和 RoCE 复核后捕获实际 Revision。 [端口状态](https://docs.nvidia.com/networking-ethernet-software/cumulus-linux-516/Layer-1-and-Switch-Ports/Interface-Configuration-and-Management/) · [BGP 邻居状态](https://docs.nvidia.com/networking-ethernet-software/cumulus-linux-516/Layer-3/Border-Gateway-Protocol-BGP/Troubleshooting-BGP/) · [RoCE 核查](https://docs.nvidia.com/networking-ethernet-software/cumulus-linux-516/Layer-1-and-Switch-Ports/Quality-of-Service/RDMA-over-Converged-Ethernet-RoCE/#verify-roce-configuration)

HTTP 以原有 OpenAPI 扩展并生成客户端。CMDB `1.10.0` 与 Fabric 同步扩展 `1G` 实际端口配置枚举，保留原端口身份与字段权威。迁移 `00089` 保存纳管版本。真机 ONIE 安装和交换机 ASIC、链路、收敛、无损运行的验收使用现场数据。

## Fabric 0.24.0 · 方案编制和缺项核查

- 选定网络设备和 Kickoff Network Input Release、CMDB Revision 一起固定。编制读取所选设备的真实双端和发布范围内已绑定的架构型号。报告 `implementation_review.network_groups` 按已确认用途、平面及角色保存组号和 CI 成员。组内端接按连接 ID 去重。一条物理连接可以同时属于两端的分组，整体统计按全范围去重。
- `implementation_review.checks` 保留问题代码、受影响 CI、适用配置域及可用的精确连接 ID。Leaf 缺 Spine 上联、Spine 缺 Leaf 下联、Leaf 缺已确认计算主机端接由 Go 按固定输入计算。同一事实层的两端配置速率可直接比较。带外管理口保留在端接范围，计算设备的 RoCE 和路由配置按业务端接及已确认意图单独判断。独立的带外路由由明确角色或项目意图驱动。
- `fabric-network-plan.v7` 使用现有 `fabric.planning` 和已审核 Knowledge Pack。分别检索 GPU 架构、网络用途和兼容 NOS 配置章节。直接对端型号优先，单一 Release 架构可用于没有直连主机的设备组。建议可用 `finding_codes` 关联组内真实缺项。IP、ASN、对端和配置目标继续取自操作员确认的项目数据。AI 输出用于建议及候选，编制、确认、执行各有独立回执。
- `POST /fabric/plan/review` 使用现有 `FabricPlanWrite` 和 `fabric.blueprint.write`，对当前编辑稿按预期 Workspace／Plan 版本返回 `FabricImplementationReview`。核查只计算结果。正式确认沿 `PUT /fabric/plan`，以最新录入的项目地址和固定事实重新计算并保存版本。旧方案按原版本可读，沿用旧方案更新地址时，新修订中继承的路由与 RoCE 分配收窄至当前固定事实支持的设备。前端按组浏览、定位受影响设备和编辑管理地址、参数或上游规划。既有 CMDB、IPAM 和 Flows 契约与数据库结构沿用。

## Fabric 0.25.0 · 分网络编制与二层端口目标

- 方案编制首页调用 `POST /fabric/plan/scopes`，从当前接受的 Release 和 CMDB Revision 取得真实网络范围及其设备角色。显式平面按稳定 ID 区分，登记用途或平面证据不足的设备可定位到上游核对。工作台可复用实施设备页的 CI 选择。配置域由后端按范围内实际角色、端接、项目意图及适用配置决定。
- `FabricGeneratePlan.scope_key` 固定编制范围。草稿复核与 `PUT /fabric/plan` 确认同一范围，采用现有 Plan Revision 比对。已确认范围各有成员、端口目标和确认版本，确认为新的项目 Plan Revision 时保留其他范围。先前整网方案中未接替的设备继续保留。后台任务按 `scope_key` 查回，命令入口沿用已确认的网络范围。
- 命令编译以所选范围的设备为执行目标，按稳定 CI 合并该设备所有已确认适用目标。同一设备的设置合并一次，端口按稳定 ID 区分。共用 Trunk 在网桥和 Native VLAN 相容时合并 Tagged VLAN。冲突仅定位到相应端口或配置模块。分范围版本更新后，交付可以继续使用同一固定输入中目标签名一致的原工件，按当前 Plan 记录交付。
- `FabricPortConfig.switchport` 在具体端口或其已配置的聚合接口表达 Access VLAN，或 Trunk Tagged VLAN 与可选 Native VLAN。项目 VLAN 和端口模式由用户确认，Cumulus 5.16 生成逐设备 NVUE 命令。Fabric 回采保留实际网桥、VLAN 成员和 PVID，交付核对该设备最新的实测结果及原 CMDB 配置事实。 [NVIDIA Cumulus VLAN-aware Bridge Mode](https://docs.nvidia.com/networking-ethernet-software/cumulus-linux-516/Layer-2/Ethernet-Bridging-VLANs/VLAN-aware-Bridge-Mode/)

## Fabric 0.26.0 · 实施执行结果

- 配置 ChangeSet 与设备结果分页兼容增加 `command_execution`。按实际提交的稳定 CI 和已冻结命令修订读数。设备与批次结束时间来自原 Flows 执行，旧记录按对应工程任务读取。回采观察时间与配置工件创建时间各自保留原语义。
- 新设备回执保留命令阶段结果及首条失败命令。命令执行、实际回采核对和交付分别保留各自结论。完整运行日志按原 Flows 批次与目标读取。接收结果沿现有后台任务，使用原配置目标存储和生成客户端。

## Fabric 0.27.0 · 逐命令执行记录

- 现有逐设备回执的 `command_execution` 可携带按冻结命令顺序排列的实际尝试记录。每条包含相对于命令阶段开始的毫秒偏移及实际退出码，退出失败且未取得退出码时为 null。超过结构化回执容量时从同设备执行的 stdout 工件读取完整记录。
- 结果页用独立卡片呈现 Flows 提交和设备执行起止时间，逐条匹配固定命令。缺少逐条记录的历史任务仍可查看设备级起止、退出和日志。

## Fabric 0.32.0 · 固定组网结构与范围核查

使用现有范围、候选和审查操作。计算、独立存储、共网存储和带外的范围消费语义以及新增可选的审查字段参见 [Kickoff → Fabric 输入契约](consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#177-fabric-对固定组网结构的读取)。端口拆分审查保留父口、通道和端接身份，原生速率补入原候选的对应端口。现行配置实施适配仍为已支持的 NVUE 版本。

## Fabric 0.33.0 · SU 容量与固定端口实施

方案审查新增可选 `compute_capacity`。拆分端口沿用原配置、发现、命令冻结和回采 API。ZTP 单设备重试复用原创建批次和 Kea 发布 API。 [固定组网输入与实施](consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#178-固定-su-容量与拆分实施)

## Fabric 0.34.0 · 实施回执与回采入口

- 实施结果通过 `GET /fabric/configuration/changesets?status=executed` 获取已经提交的变更，按变更创建时间和稳定 ID 倒序分页。结果保留成功、失败和执行中的批次。查询使用当前授权项目与部署，游标绑定筛选条件。无筛选的原历史查询保留原排序。
- 设备历史的 `latest_changeset_id` 仍指向当前输入和方案的配置工件。`latest_configuration_readback` 独立返回该设备最近成功的应用后回采，带原始变更 ID、输入修订、方案修订和已记录的观测时间。两个引用以相同稳定 CI 和授权项目、部署为范围，不受时间筛选或历史分页影响。接口、路由与健康标签按该回采引用读取实际信息，计划目标沿原方案展示。

## Fabric 0.35.0 / CMDB 1.23.0 · BGP 地址族和前缀宣告

- 路由目标可按 VRF 显式配置 IPv4、IPv6 单播状态和各自的宣告前缀。前缀必须是同地址族的网络 CIDR。填写前缀时同一地址族默认启用，显式禁用与宣告同一地址族前缀属于配置冲突。
- 宣告按增量生成。未填写的前缀保留设备设置。回采按设备实际应用的地址族状态和 network 配置核对，额外已配置前缀不影响目标核对。观测缺测时保持未知或读取已有记录。CMDB 以布尔和 CIDR 数组保存时态配置，固定 Revision 的 network_routing 投影及 Topology 实施视角读取同一数据。
- 单播配置与网络宣告属于配置事实。BGP 会话建立和对端实际接收前缀沿运行核查采集。 [NVIDIA Cumulus 5.16 BGP](https://docs.nvidia.com/networking-ethernet-software/cumulus-linux-516/Layer-3/Border-Gateway-Protocol-BGP/Basic-BGP-Configuration/)

## Fabric 0.36.0 · MLNX-OS 与 NX-OS 原生命令

- `FabricConfigProfileAdapter` 增加 `nvidia-mlnxos-3.12.v1` 和 `cisco-nxos-10.4.v1`。QM9700 与 N9K-C93108TC-FX 的已绑定型号修订可在方案编制使用对应的参考配置。实际设备按固定配置档案核对 NOS 版本和机箱序列号。
- 两个新增适配器分别编译主机名、管理 IPv4 地址和已确认物理端口的管理启停。命令审核后仍由原 Flows 工程任务执行。只读回采用设备 CLI，实施后按实际读取值核对，再按原 CMDB Revision 和 Fabric Delivery 契约供 Topology 消费。
- 原生 `mgmt0` 的地址变更沿用设备当前 VRF。历史录入的 Cumulus 默认值 `mgmt` 不写成原生目标。实际 VRF 由 CLI 回采后写入 CMDB。 [NVIDIA MLNX-OS 3.12](https://docs.nvidia.com/networking/display/nvidia-mlnx-os-user-manual-v3-12-5000.5000.pdf)
- UFM／Subnet Manager 配置、NX-OS 高级配置以及现场链路和协议观测仍待各自的实施与采集能力。端口名不同于已确认的设备端口时须先建立实际映射。 [NVIDIA QM9700 配置](https://docs.nvidia.com/dgx-basepod/deployment-guide-dgx-basepod/latest/switch-configurations.html) · [Cisco NX-OS 10.4 CLI](https://www.cisco.com/c/en/us/td/docs/dcn/nx-os/nexus9000/sw/104x/programmability/cisco-nexus-9000-series-nx-os-programmability-guide-104x/m-n9k-nx-api-cli-101x.html)

### UFM 只读回采任务

通过既有 Flows 工程任务以 Python 执行 [UFM 采集脚本](../infra/dev/fabric/ufm_readback.py)，使用 `fabric.ufm.readback.v1` 结构化回执。每个目标绑定真实 CI、已确认的 UFM System GUID 和受信的 UFM HTTPS 源。目标环境提供 `KEEL_UFM_ENDPOINT`、`KEEL_UFM_SYSTEM_GUID`、`KEEL_UFM_USERNAME`、`KEEL_UFM_PASSWORD`。私有 CA 使用 `KEEL_UFM_CA_FILE`。UFM 查询名与 GUID 不同时设置 `KEEL_UFM_SYSTEM_NAME`，响应仍按 GUID 核对。密码由运行环境注入，Flows 非敏感参数不承载密码。

回执包含采集时间、目标资产 ID、UFM／OpenSM 版本、系统与 SM 模式、端口及对端标识和运行状态。端口速度与宽度保留厂商值；未提供的对端保留缺失，数组为空只表示本次无返回。该任务的结果归原 Flows 记录。现场端口 GUID 对齐、CMDB 网络事实回写和 Subnet Manager 配置使用单独的现场证据及实施流程。 [NVIDIA UFM Enterprise REST API](https://docs.nvidia.com/networking/display/nvidia-ufm-enterprise-rest-api-guide-v6-23-1.1.pdf)

## 混合 NOS 范围的配置工件

同一个确认范围生成一个 ChangeSet。每个目标固定自己的 Profile ID 和 Revision。命令生成、审阅、AI 建议、执行和回采使用该绑定。不同执行方式由现有 Flows 接口分别提交，回执仍归同一个 ChangeSet。历史目标沿用原 ChangeSet 的 Profile。数据库迁移 `00133` 保存目标绑定，现有 HTTP 请求与回执结构继续适用。

配置端口继续引用固定规划的 Port ID。已经观测的接口优先按相同 Port ID 读取。若同一设备另有独立的观测 Port ID，CMDB 可在固定型号修订、模板位置和唯一实际接口名一致时建立配置查询对应。仍有冲突的端口保留为待补项。固定规划与历史端口身份保留。
