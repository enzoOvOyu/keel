# 07. API、事件与场景发布契约

## 1. 原则

- 所有 API 固定使用 `/api/v1` 前缀；资源、命令和查询语义按本文件定义，不允许实现时自行更改路径或命名。
- 前端不得直接操作数据库。
- 场景消费者不得依赖 Kickoff 前端 API。
- 写入命令必须携带幂等键/预期 revision（适用时）。
- 所有列表接口分页；不得默认返回项目全部组件/连接。
- 所有发布消费必须显式指定 release_id 或 revision_id。

## 2. 建议 API 分组

| Group | 示例路由 | 责任 |
|---|---|---|
| Imports | `/api/v1/kickoff/imports` | 创建任务、状态、重试、取消（安全阶段） |
| Extractions | `/api/v1/kickoff/imports/{id}/candidates` | 候选和证据 |
| Reviews | `/api/v1/kickoff/reviews` | 审核、批量确认、驳回、修正 |
| Assets | `/api/v1/cmdb/assets` | 资产、身份、绑定 |
| Models | `/api/v1/cmdb/models` | 型号、revision、profile |
| Hardware | `/api/v1/cmdb/components` | 组件和槽位 |
| Placement | `/api/v1/cmdb/placements` | 机柜落位 |
| Connectivity | `/api/v1/cmdb/connections` | 端点、线缆、物理连接 |
| IPAM | `/api/v1/ipam/address-domains`, `/prefixes`, `/assignments` | 地址、分配、释放 |
| Scenarios | `/api/v1/kickoff/scenarios/{topology|fabric|provisioning}` | 场景资料、状态 |
| Readiness | `/api/v1/kickoff/readiness` | 规则和阻断项 |
| Releases | `/api/v1/kickoff/releases` | 创建、查看、消费发布版本 |
| Changes | `/api/v1/kickoff/changes` | 变更、影响分析 |
| Projections | `/api/v1/topology/views/*` | 五个拓扑页面查询投影 |

## 3. 命令/查询分离

Command 示例：CreateImport、ConfirmCandidates、CreateAssetBinding、UpdatePlacement、AssignIP、ApplyProfile、PublishScenario。Command 返回 command_id、revision、affected_entities 和 validation summary，不返回整个项目图。

Query 示例：GetImportStatus、ListReviewItems、GetRackDetail、TraceLink、GetNetworkArchitecture、GetReadiness、GetReleaseSnapshot。

## 4. 标准响应元数据

```json
{
  "meta": {
    "schema_version": "1.0.0",
    "project_id": "uuid",
    "revision_id": "uuid",
    "generated_at": "2026-11-04T08:00:00Z",
    "freshness": "current"
  },
  "data": {},
  "validation": {"errors": 0, "warnings": 0, "status": "pass"}
}
```

错误响应应包含稳定 `code`、用户可读 `message`、字段路径、冲突对象、可执行建议和 trace_id。不得把 SQL 错误或内部栈直接暴露前端。

## 5. 导入 API

- `POST /imports`：上传完成后创建 ImportJob，声明 mode、project、文件引用、目标意图（可选）。
- `GET /imports/{id}`：阶段、进度、耗时、计数、失败详情。
- `GET /imports/{id}/candidates`：分页读取候选。
- `POST /reviews/bulk-confirm`：候选 ID + expected revision + decision policy；服务端重新校验。
- `POST /reviews/{id}/resolve`：单个冲突处理。
- `POST /imports/{id}/retry`：从可恢复 checkpoint 重试。

不要在一个请求中等待大文件完成全部解析和写库。采用任务状态查询/SSE 或短轮询；SSE 断开后可恢复查询。

## 6. 场景发布协议

ScenarioRelease 必须冻结：project_id、scenario、release_no、data_revision_id、schema_version、dependency_release_ids、validation_summary、snapshot_ref、released_by、released_at。

Topology/Fabric/Provision 读取不可变 snapshot。发布后基础数据发生变化时，不覆盖历史 snapshot；根据 dependency registry 标记受影响 release 为 stale，并要求重新验证/发布。

下游确认消费可记录 ConsumerReceipt：consumer、release_id、consumed_at、status、correlation_id。不能把“发布成功”误报为“下游已消费成功”。

## 7. 事件

建议 Outbox 事件：AssetCreated、AssetBound、ModelBindingChanged、PlacementChanged、ComponentChanged、InterfaceChanged、PhysicalConnectionChanged、IPAssignmentChanged、ProfileChanged、ScenarioReadinessChanged、ScenarioReleased、ScenarioInvalidated。

事件包含 event_id、event_type、schema_version、project_id、aggregate_id、aggregate_revision、occurred_at、correlation_id、change_set_id。事件只传变更元数据和引用，不广播整个资产数据。

消费者必须幂等处理；事件顺序按 aggregate revision 检查；失败可重试和死信处理。

## 8. 五个拓扑查询

- Global Topology：按 project/site/region 范围分页，返回摘要和稳定 ID；局部节点展开按需加载。
- Network Architecture：按 network/fabric/revision 读取节点、逻辑链路、层级关系。
- Physical Cabling：按 rack/device/port 读取 Cable、Endpoint、Transceiver 和状态。
- Link Tracing：输入起点 TP、拓扑类型、方向、最大 hop/depth；返回节点/边路径、缺口和截断标记。
- Rack Detail：返回 Rack 几何、placements、组件摘要、端口连接和电力摘要；不得把 UI 坐标当物理坐标。

Link Tracing 必须设置最大深度、访问节点上限和环路检测，支持路径类型过滤（physical/logical/technology）。

## 9. 版本与并发

所有修改类请求使用 If-Match/expected_revision 或等价机制。revision 不匹配返回 409 Conflict 和差异信息。批量命令必须说明 all-or-nothing 或 partial success 语义；不能模糊处理。IP 分配等强一致约束必须在事务/数据库层执行。


## 10. Canonical scenario keys
The three user-facing scenario keys are exactly `topology`, `fabric`, and `provisioning`. Labels are Topology, Fabric, Provisioning. The Fabric scenario is the Kickoff IP Plan/IPAM import and review entry; it is not the Fabric Blueprint workspace. API paths, event payloads, Release types and frontend routes must use these canonical keys.

Canonical release types: `topology_input`, `network_input`, `provision_input`. The UI label `fabric` maps to `network_input` for downstream compatibility; do not create two different network input release types.



## 11. Canonical Kickoff operation paths
All paths are under `/api/v1`; all collection endpoints use cursor pagination.

### Imports
- `POST /api/v1/kickoff/imports`
- `GET /api/v1/kickoff/imports/{importId}`
- `GET /api/v1/kickoff/imports/{importId}/files`
- `POST /api/v1/kickoff/imports/{importId}/start`
- `POST /api/v1/kickoff/imports/{importId}/cancel`
- `POST /api/v1/kickoff/imports/{importId}/retry`
- `GET /api/v1/kickoff/imports/{importId}/candidates`
- `GET /api/v1/kickoff/candidates/{candidateId}`

### Review
- `GET /api/v1/kickoff/review-queues`
- `POST /api/v1/kickoff/reviews/bulk-confirm`
- `POST /api/v1/kickoff/reviews/bulk-reject`
- `POST /api/v1/kickoff/candidates/{candidateId}/resolve`

### Scenario preparation
- `GET /api/v1/kickoff/scenarios/{scenarioKey}` where scenarioKey is `topology|fabric|provisioning`.
- `PATCH /api/v1/kickoff/scenarios/{scenarioKey}`
- `POST /api/v1/kickoff/scenarios/{scenarioKey}/validate`
- `GET /api/v1/kickoff/scenarios/{scenarioKey}/readiness`
- `POST /api/v1/kickoff/scenarios/{scenarioKey}/releases`
- `GET /api/v1/kickoff/releases/{releaseId}`
- `GET /api/v1/kickoff/releases/{releaseId}/consumers`

### Mapping profiles
- `GET /api/v1/kickoff/mapping-profiles`
- `POST /api/v1/kickoff/mapping-profiles`
- `GET /api/v1/kickoff/mapping-profiles/{profileId}`
- `POST /api/v1/kickoff/mapping-profiles/{profileId}/revisions`

The Fabric scenario calls the CMDB IPAM Plan Draft API. Kickoff does not expose a second IP assignment write endpoint.


## 12. Step 1 executable contract baseline

The executable HTTP source is repository `contracts/openapi/kickoff.yaml`, included by the root OpenAPI. Paths are under `/api/v1`; operation-level `x-permission`, session authentication, CSRF for writes and `Idempotency-Key` are mandatory. `x-implementation-status: contract_only` explicitly means the handler is not delivered yet. This is contract preparation, not a functioning import/release service.

The Step 1 contract extends §11 only where the documented workflow needs a concrete operation:

- `POST /kickoff/files` accepts scoped multipart bytes and returns a quarantined source-document reference; `GET /kickoff/files/{fileId}` reads its status. It does not accept arbitrary S3 keys. `POST /kickoff/imports` references authorized uploaded source IDs; `GET /kickoff/imports` is cursor-paged.
- `GET /kickoff/overview` returns scoped counts/readiness references; unknown counts are null.
- `GET /kickoff/imports/{importId}/chunks` exposes recovery state. `POST /kickoff/imports/{importId}/commit` accepts reviewed chunk IDs and exact import/review/base CMDB revisions; it returns asynchronous job state, not a success assertion. Each dependency-ordered chunk is atomic; the job may be partial. Retry only failed/uncommitted chunks. No HTTP loop of separately committed CMDB commands may masquerade as atomic chunk commit.
- `GET /kickoff/evidence/{evidenceId}` resolves authorized source locators. Candidate queries filter by review state/issue group; review-queue queries filter by import.
- `POST /reviews/bulk-confirm` and `bulk-reject` record item-level decisions, not canonical writes. Resolve preserves a reason and evidence; identity selection requires a target and field correction requires actual corrections. Approval never bypasses CMDB domain write authorization or high-risk confirmation.
- `GET /kickoff/mapping-profiles/{profileId}/revisions` and `.../{revisionId}` read history/exact immutable mappings, never silently latest.
- `GET /kickoff/scenarios/{scenarioKey}/preparation` pages a pinned scenario revision. PATCH upserts bounded membership/configuration deltas by stable ID; `remove_asset_ids` removes only scenario membership, never the CMDB CI. Route scenario and body discriminator must agree. All scenario routes validate project/deployment authorization server-side.
- `GET /kickoff/scenarios/{scenarioKey}/readiness/results` pages the exact readiness ID. GET readiness pins scenario revision; absence is a real not-started/not-found result, not fabricated readiness.
- Scenario releases can be listed. `GET /kickoff/releases/{releaseId}` returns the unchanged shared Release envelope; `GET .../status` returns mutable freshness/stale reasons separately; `GET .../consumers` pages real receipts.
- Admin Knowledge Sources/Pack operations follow `ACTIVE-MODULE-API-INVENTORY.md`; source chunks can be read through `GET /admin/ai/knowledge-sources/{source_id}/chunks` at an exact source revision for human approval. Knowledge endpoints are platform scoped and do not accept a project as authority. No URL-fetch endpoint exists.

### Publication and consumer boundary

Reuse `contracts/schemas/cmdb-consumer-release.schema.json`; no second envelope is authored. Caller sends readiness/scenario/CMDB/IPAM revisions and authorized warning acknowledgements, never a client-calculated published envelope. The service checks current authorization, exact source dependencies and member set, then seals the server-calculated snapshot. For Network Input, use the exact IPAM commit's CMDB/IPAM revision pair. If publish fails after commit, preserve the pair and original publication idempotency key; do not allocate again.

`services/api/internal/kickoff/ports/contracts.go` defines the in-process application boundaries for the modular monolith:

- `CMDBPlanning`: existing canonical DTOs, validation and transaction-participating planning command with trusted import evidence. Implementations follow in the commit slice; no arbitrary candidate JSON-to-table bypass.
- `CMDBRevisions`: capture/read exact authoring revisions before publication; it must not require a published Release.
- `PublishedReleaseReader`: invoked by CMDB formal consumer projections, checks current principal, scope, consumer/release type, exact CMDB/IPAM binding and member hash; only published releases are returned. No cross-module private table queries and no Go package cycle.
- `ConsumerReceipts`: record/retry through a consumer-bound in-process service. The application composition supplies the trusted consumer identity; request JSON is not proof of consumer identity. No browser-facing receipt write API is exposed. Replays with the same key/content return the existing result; different content conflicts. Retry only real failed delivery, never automatically mark accepted. Remote service authentication, if introduced later, needs its own explicit contract.

A published Release remains readable as a historical immutable input; freshness is explicit. Stale-policy decisions do not silently replace the pinned release. Reading a draft through a published consumer endpoint must fail. The three CMDB projection handlers are implemented with their scenario release slices, not claimed by this contract milestone.

### Evidence and state semantics

Model output uses the shared `model_output` schema. It may echo only server-issued evidence IDs: project facts require project evidence, vendor assertions approved knowledge evidence. The Runner composes canonical field/relationship subsets before inference and validates ownership/actual existence after inference; static JSON Schema cannot prove authorization or citation truth. Server IDs, locators, raw values and trusted decision/rule provenance are hydrated server-side.

A nullable Knowledge Pack revision is allowed for deterministic/manual processing and task profiles with `requires_knowledge_pack=false`. Vendor-dependent tasks still require a pinned approved pack. In-flight imports pin source/mapping/schema/rule/pack versions; newly activated packs never alter old candidates.

Import state, candidate review state, CMDB fact state, readiness, publication state, projection freshness and consumption status are distinct. `202` means accepted for processing; `completed` requires all relevant chunks/projections finished; review accepted is not CMDB committed; published is not consumed or deployed. Errors use the platform envelope with stable code, field/conflict references and request ID. Semantic 409 errors include revision/idempotency/dependency mismatch, and 422 indicates invalid domain input; handlers must preserve these distinctions.

UI action mapping: Overview → scoped summary/import/scenario reads; Import → upload/start/cancel/retry, candidates/evidence/mapping/review/commit; Scenario Preparation → exact draft/readiness and bounded edits; Publish → release creation/history/freshness/receipts. Knowledge Sources remains the Admin AI tab. Frontend uses generated types and the shared API client; no inferred routes or duplicate domain DTOs.

## 13. Step 2 ingestion runtime (2026-11-10)

The `x-implementation-status` on each OpenAPI operation distinguishes executable ingestion from later review/Skill/scenario/publication contracts. The frontend overview currently reads scoped recent imports; it does not call the future scenario-readiness overview operation.

- `GET /kickoff/imports/{importId}/sections` returns cursor-paged source partitions, original column names, inspection metadata and actual row counts. `POST /kickoff/imports/{importId}/mapping` pins immutable project mapping revisions and schedules normalization again under `expected_revision` and `Idempotency-Key`. Original evidence and superseded candidates are retained. Applying an identical mapping set returns `MAPPING_UNCHANGED`.
- `KickoffImport.stage_runs` exposes persisted source/stage/attempt/byte/row/time/failure records; no fabricated progress or performance metrics. `versions.project_revision` captures the project revision at creation. `base_cmdb_revision_id` stays null until the formal review/write step captures its actual baseline.
- Duplicate source checksums in the same project/deployment and import mode resolve to the existing import. `reprocess_of_import_id` explicitly requests another run of those same authorized sources. A different idempotency key alone is not permission to silently duplicate processing.
- A worker invocation persists at most ten 200-row chunks, then yields. Checkpoint replay preserves committed candidate/evidence chunks; expired leases and cancellation cannot authorize later writes. Exhausted workers surface a terminal failure on the import rather than leaving the frontend indefinitely processing.
- Step 2 retries unfinished **file parsing boundaries**, reusing successful chunks. `failed_chunk_ids` is not yet an independently selectable formal commit/retry operation; it returns `RETRY_FILE_BOUNDARY_REQUIRED` in this step. Transactional CMDB commit and commit-chunk selection belong to step 4.
- CSV is UTF-8 (optional BOM, comma/tab/semicolon); structured JSON/YAML input is an array of object records. XLSX preserves sheet/cell/formula/hidden/merge metadata and raw values. Digital-text PDF preserves pages and text; uncertain structure remains unresolved. Unsupported or malformed content is explicit, never converted into invented facts. Source metadata retains parser revision.
- Runtime never writes CMDB, creates official knowledge, calls an external model or marks candidates accepted. `awaiting_review` means deterministic extraction is available, not that engineering validation or formal publication succeeded.

## 14. Step 3 knowledge and bounded Skill runtime (2026-11-10)

- Knowledge Sources/Pack operations in `contracts/openapi/kickoff.yaml` are implemented under the existing Admin AI route. Source multipart input adds optional `supersedes_revision_id`; output adds filename/MIME/size, failure/review notes and predecessor revision. Chunk preview requires the exact `source_revision_id` query parameter and source ownership; chunks are cursor-paged in document order. Pack output includes typed labeled `regression_results`. Generated Go/TypeScript contracts remain the wire source of truth.
- Official uploads require global knowledge permissions and explicit metadata. Original bytes/hash/metadata and pack membership are immutable. ClamAV precedes PDF/Markdown/TXT extraction. PostgreSQL worker jobs use actual global scope (null tenant/project), leased writes and terminal failure propagation. Review decisions require expected revision, reason, CSRF and idempotency. Upload/ingest is never approval.
- An approved replacement supersedes its predecessor without rewriting historical packs. Retrieval/rollback can use approved or superseded members of the exact pinned pack; withdrawal makes affected references ineligible and clears the active pack if affected. Import creation pins the active pack once; replay keeps the original import and explicit reprocessing captures a new baseline.
- Pack builds accept code-owned schema/rule/retrieval/regression versions. Current global pack mapping list is empty because existing mapping profiles are tenant/project scoped. English FTS/CJK trigrams support exact publisher/applicability/document-version/domain filters. Uncovered reference families fail with `REGRESSION_COVERAGE_MISSING`, not a fabricated passing result. Activation compares the expected active revision and requires a passed regression plus eligible sources.
- The Go SkillRunner composes a closed task field subset, bounds project/reference slices, redacts credential values, validates model JSON and evidence ownership, and stamps IDs/locators/versions server-side. The initial import adapter runs once per ambiguous section/generation, retains deterministic results on failure and creates only `needs_input` staging records. Formal identity/domain resolution remains step 4; relation-producing and scenario-specific adapters are not silently enabled.
- The V1 OpenAI-compatible Chat Completions gateway checks project/import scope, tenant opt-in, reviewed provider policy and allowed tenants, tested current provider/model revisions, task limits, budget reservations and concurrency. It records usage/version metadata without prompts or secrets, validates JSON Schema locally, and permits only bounded fallback/repair. Synthetic model probing can select JSON mode or validated JSON text; it does not enable the provider/model/tenant. Runtime composition remains explicitly disabled per user instruction. Real provider/model routing setup, real capability tests and document-quality evaluation remain activation gates.
- The Admin UI uses the existing global component stack for upload, source/revision preview, review, pack build/regression/activation and historical version selection. Import UI shows honest disabled/unavailable enrichment and preserves manual mappings. No chat/prompt editor, model tool invocation, formal CMDB write or release is introduced.

Acquisition inventory: `docs/knowledge/nvidia-source-manifest.json`; operator workflow and exact current upload/approval state: `docs/knowledge/README.md`. Downloaded PDFs are candidate sources, not approved knowledge or certified compatibility data.

## 15. Step 4 review and CMDB commit runtime (2026-11-11)

- Review/resolve/commit operations are implemented. `POST /kickoff/reviews/bulk-resolve-model` applies one published, category-compatible configuration to a bounded selected candidate set; records reason/evidence/version and returns the existing item-result envelope. It does not approve candidates or publish model revisions. Canonical wire schemas remain in `contracts/openapi/kickoff.yaml`.
- Candidate read models expose chunk, exact target/model revision, typed old/proposed/fact-layer/evidence diffs, authorized resolution choices and committed CI result. Review is explicitly separate from commit. Decisions and ChangeSets are database-immutable; replays preserve the original command response.
- The first commit captures an exact immutable CMDB baseline through the existing CMDB revision writer in the acceptance transaction. Subsequent requests echo that pinned ID and current import/review revisions. Every actual write additionally checks the reviewed object revisions and current actor authorization. This baseline is not a published consumer Release.
- Commit groups follow asset/association/model-generated expected structure, endpoint and relationship dependencies. Each group atomically writes CMDB facts/provenance/events, audit consumption, ChangeSet and worker checkpoint through transaction-participating domain services. Completed groups survive later failure; `failed_chunk_ids` selects only failed commit groups. Cancellation and exhausted workers expose recoverable partial state.
- Kickoff origin is injected internally. BOM serial identities stay candidate, never verified; expected components/slots derive from approved Model Revision binding. Actual observed components remain subject to the established CMDB authority/reconciliation path. Planned placement moves and exact connection removals retain temporal history; an observed relationship cannot be removed as a planning correction. Rewiring requires explicit old-pair removal and new-pair addition.
- Project-scoped evidence, duplicate identity resolution, model governance and CMDB domain constraints remain mandatory. Unknown/scenario-only input remains staging; rejection does not imply scenario readiness. The UI uses the existing model catalog for missing templates and keeps corrections/retry in the import workspace. External AI, scenario readiness and publication are not implicitly enabled.

## 工程识别候选契约（Skill v3）

- `KickoffSection.metadata.engineering_plan`：OpenAPI `KickoffEngineeringPlan`，包含区域、数据/上下文行选择和按物理列定位的语义 bindings。描述字段含义，不是可执行脚本或 CMDB 写入命令。
- `KickoffCandidate.content.attributes.engineering`：语义路径到来源值的映射，例如 `endpoint_a.module.model`、`cable.fiber_core_count`、`location.cage`。对应单位保存在 `engineering_units`；没有单位仍保留值。每个值均有 `field_evidence` 指向当前项目源单元格。未绑定 canonical 字段的已识别信息不得丢弃或冒充正式事实。
- `attributes.engineering_roles`、`endpoint_a_role_candidate`、`endpoint_b_role_candidate`：连接图推断候选，包含 `device_category`、`roles[]`、`network_purposes[]`、`rationale`、`basis=inferred_from_project_connectivity` 与服务端解析后的 `field_evidence`。`group_ref` 只标识本次候选图中的分析组，不是 CI 身份。
- `KickoffImport.engineering_summary`：识别时的对象类型计数、保留字段数、上下文行数、角色组数、已匹配型号数、领域问题和 Skill 失败项。它不代表候选已确认、CMDB 已提交或 Release 已就绪。
- `material_summary` 保留数量及公式证据，不能按数量直接生成设备/线缆实例。跨表明确别名用于候选图关联；正式身份及型号 Revision 仍使用现有受权 Domain Service。不存在或未发布的型号进入同类补齐项，不降低正式目录约束。

### 2026-11-11：已有候选的确定性关联刷新

`POST /api/v1/kickoff/imports/{importId}/reconcile`（kickoffReconcileImport，kickoff.review.approve）是已识别资料的关联刷新命令。输入 expected_review_revision 和可选不透明 cursor，返回 processed/ready/needs_input、下一 cursor 与当前 review_revision；每次最多 200 条，客户端一次发起顺序完成剩余批次。每批独立幂等、版本冲突明确失败，可用同一 key/body 继续未确认回执。

只刷新尚未决定的工程候选及其型号/身份/关系计划，复用 CMDB Domain Service；不重新解析文件、不调用 AI、不创建 CMDB 事实、不自动批准。已批准、已驳回、已延期、已提交候选保持不变；物料参考不作为待入库资产重新解析。候选与导入审核版本随计划更新，旧选择不能绕过版本门禁。既有正式提交完成后的下游 resolveImport 链路保持复用。

型号配置选择直接查询现有 CMDB Models/Variants/Published Revisions；不再局限于识别时的 choices 快照。明确选择 exact published revision，后端仍校验目录可见范围及设备类型；不存在已发布版本时提示先审核发布，不能自行发布或回退到候选版本。

### 2026-11-11：Topology 补录上下文

RuleResult.preparation_context 提供可读对象、需求条目、影响视图、input_state、精确型号Revision/高度/预期端口数、建议值、冲突字段、来源候选版本/证据及recognized_ports。Readiness.gap_summary区分missing/source_available/template_available/conflict/contract_unavailable。Scenario.input_summary显示项目待采用设备与端接，不代表正式CMDB事实。
上下文随检查冻结。名称和显式别名必须唯一，才从来源端接保留端口名。根模板精确匹配可复用规格，其余未知不猜。工作台采用已有CMDB命令逐项保存并保留失败；角色等无写入契约时显示能力边界。无新CMDB模型或迁移，不把准备结果等同于Release或五视图全部发布通过。

## Reviewed source materialization correction (2026-11-12)

- Optional unmapped source columns, informational extraction warnings and unavailable model configurations do not block independently evidenced device/connection data. Exact, unique project-scoped identity matches are automatically associated; ambiguous identity/category and conflicting relationships retain domain review.
- Adoption remains an explicit immutable decision; commit passes reviewed source details through the transaction-participating CMDB import adapter before marking a candidate materialized. Published model binding is optional. Source model text, role, rack identity/U coordinate, scalar engineering values and units are retained with provenance independently of template availability.
- CMDB exposes `CmdbAsset.source_details` from the versioned, schema-defined `reviewed_import` metadata. Incomplete coordinates are not asserted as validated occupancy; transceiver part/model text is not fabricated as discovered physical components. Explicit cable measurements with known units populate the typed planned cable profile; unqualified source measurements remain source values.
- Existing committed decisions can be materialized by the bounded import worker (`repair_commit`), with per-candidate `materialization_version`, current authorization, source evidence checks and atomic checkpoints. It does not reparse sources, rerun AI, reopen approval, rewrite frozen revisions or reset committed markers. Connection cable identity changes use close/new temporal commands; old Revision members remain intact.

### 2026-11-12 — Processing failures are not human ambiguity

`KickoffReviewLane.processing` and `review_summary.processing` identify retained source records whose semantic interpretation is unfinished. They are excluded from `attention`; a failed model call must not turn every affected source row into a human decision. Explicit connection dependencies remain `dependency`, name-derived proposals and genuine conflicting identities remain `attention`, and reference material remains `reference`.

The recognition overview prioritizes usable/adoptable and committed data, then unfinished system processing with its cause and affected scope. Human decisions explain the evidence, proposed interpretation and affected cohort. Raw rule identifiers are not the primary user instruction. Existing explicit reprocessing creates a new import using retained source files and preserves prior results/facts; it must not imply failed rows have been recognized or approved.


## 型号组命令参数（Kickoff OpenAPI 1.1.0，2026-11-13）

正式机器契约仍为`contracts/openapi/kickoff.yaml`，本次为既有接口的兼容字段扩展，不新增资产API或数据库结构。

- `GET /api/v1/kickoff/review-queues?group_by=source_model`：原分组、计数和游标语义保留；关联数兼容旧候选已保存的有效Model Revision快照。追加`asset_type/source_model_name/manufacturer/editable_count/operation_active/model_task`，页面只消费组摘要及最近任务状态，不读设备明细。旧sample_candidate_ids仍保留，不强迫客户端追加明细请求。
- `POST /api/v1/kickoff/imports/{importId}/review-tasks`：`action=match_models`、`filters.issue_group_id=<source-model-group-id>`；可选`model_revision_id=<published-revision-uuid>`。省略Revision沿原自动匹配；明确提供时将配置应用于该组尚未采用、未入库设备候选。复用既有项目授权、导入级执行互斥、幂等键和持久化任务。
- 后端固定成员ID/版本及参数，按既有200条批次/执行者租约续接；显式配置通过已有CMDB目录服务校验可见性、已发布状态和类型。保存候选配置及审核记录，不确认采用、不写CMDB事实。明确选择可以替换候选之前的配置，不改变已采用/入库记录。
- `KickoffReviewTask.model_group_id`用于展示任务归属，不是CI身份；任务日志继续由既有任务记录读取。该路径复用有效配置/写入差量分离语义，不以型号缺失阻断已有有效候选采用。
- Go/TypeScript生成产物随原OpenAPI同步；CMDB与冻结Topology契约保持不变。

匹配任务并发修正：独立型号组可以分别排队，创建时用固定候选集合求交集，拒绝重复/相交的匹配范围；采用、入库仍占用导入审核范围。source_model组的operation_active只反映本组匹配或导入级审核操作，不因另一个独立组匹配而锁定本组。


## Model Catalog consumption compatibility correction — 2026-11-15

Both Kickoff modes produce reviewed project planning candidates, optionally enrich them from CMDB Model Catalog, then use CMDB domain services for formal writes. Consumers subsequently read CMDB facts/revisions. HTTP remains the existing generated CMDB/Kickoff contract; in-process modular-monolith adapters reuse generated types and the same ownership, authorization and transaction boundaries. No parallel model API or fact store is introduced.

- Parent `model_type` is authoritative. The CMDB adapter batch-reads exact Revision→model_type; planning passes this typed query context explicitly. Cable/optic selection no longer requires legacy `extensions.product_kind`. Extension geometry, connector, protocol, speed and length properties remain governed engineering inputs, not a second classification; missing compatibility data is not fabricated.
- Model lookup and binding share the existing auxiliary-type compatibility rules. Source `device_subtype` is carried into lookup and asset creation; explicit mismatched types remain invalid. Unknown or ambiguous models are optional enrichment, not source-asset adoption gates.
- Model selection uses existing server-side `model_type` filters with type-partitioned query keys/cursors. Rack preparation requests published rack configurations directly; it no longer traverses unrelated catalog types. No HTTP field/operation or database migration is added.
- An available published exact model binding still uses the unchanged CMDB binding command and creates Expected structures. If an optional model becomes unavailable/deprecated before commit, imported source facts may still be written: the exact catalog row is checked/locked in the import transaction, no replacement Revision is selected, and the skipped Revision/outcome is retained in immutable ChangeSet results. Existing instance binding wins for suggested cable enrichment. Category/identity/relationship/authorization failures are not swallowed; published catalog/evidence rules are unchanged.
- Explicit cable-only recalculation with unchanged placement inputs reads the prior successful generation's object-storage snapshot and exact catalog. It preserves prior model decisions; explicit user SKU selections may extend it. General placement reuse also restores the prior catalog before cable computation. Full regeneration refreshes the authorized published catalog. Snapshots remain project/tenant scoped and checksum verified; no current project sample determines compatibility or geometry.
- Evidence: `docs/qa/kickoff-catalog-adapter/`. Focused isolated-DB tests cover source import, auxiliary-type lookup, retirement during enrichment, both-mode shared commit/release, and catalog publication between planning generation and cable recalculation. Browser verification is read-only and checks the real typed model request. Existing production project candidates, bindings and frozen Topology are not rewritten.


## Interactive network input — additive Kickoff API1.5.0 (2026-11-15)

Original authority remains contracts/openapi/kickoff.yaml. Optional input compute_pattern selects an existing finite compute pattern; explicit OOB/storage flags control actual Go pattern expansion. Optional cabling_method filters compatible computation/storage procurement candidates, leaving OOB independent. Device-group port_modes references exact template_path/mode_name from its bound model Revision, never an arbitrary lane count or installed configuration. A changed model binding clears stale UI mode choices; changing architecture/modes invalidates the proposal, while cable-method-only recalculation retains pinned placements and expected channels.

GET /kickoff/interactive/patterns gains optional repeated model_revision_id (max200 unique input groups); model_capabilities returns authorized pinned CmdbModelRevision objects through the existing owning CMDB adapter. No new model API, private CMDB query, catalog-wide scan or duplicated model authority. Clients use the existing generated operation and CMDB schema reference; no DB migration. Legacy workload/customer_uplink fields stay replayable but deprecated, with no active input controls.

quantity_basis distinguishes catalog_sku, logical connection_requirement and physical_endpoint_requirement. The latter is unique physical optic-cage or branch/twin-assembly demand, not logical channel count and not installed/confirmed procurement. Branch assemblies remain explicit qualification candidates when their full physical composition/reach is unresolved; they are not silently materialized as one-to-one Cable assets. Planning ports retain original template path plus separate channel/mode/parent metadata. No modification to frozen CMDB or Topology wire semantics.

The frontend and deterministic tests are the actual consumers; current real UI/capability checks and known old-model mode gaps are recorded in the original Interactive Taskbook appendix and HANDOFF. All pre-existing HTTP operations remain except the additive parameters/response of this same patterns operation.

## 2026-11-16 兼容增量：Kickoff 1.10.0

原HTTP入口/任务/四步骤不变。DeviceGroup.platform为每组单选六平台；equipment_profiles由已选择组归纳，旧草稿无新字段时保留旧上下文。最终生成以精确Model Revision的category/compute_platform校验与归一，不靠名称猜测。GB200/GB300使用rack_scale_system数量与独立机柜位置。

PlanningRecord增加assembly种类、parent_label、assembly_template_path、compute_platform；device记录保留rack_key但内部U位可未知。InteractiveItem增加asset_assembly及parent_asset_name/assembly_template_path，走原共享采用/入库服务。模板、架构候选、导入意图留在Kickoff；CMDB只接收已确认、具稳定ID的Planning资产/装配/端点/端接。Cable-only重算必须保留assembly意图和成员端口归属。

AI不会生成正式GPU UUID、NVSwitch发现事实或内部工厂线缆。内部成员外联用途由模板显式声明，不把整柜端口库存都连到计算交换机。服务器资料导入流程和模式互斥不变。
