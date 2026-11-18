# Keel Auto Jobs — Kestra Adoption and Integration Contract

**Decision:** Adopt Kestra as the execution/workflow foundation. Keel does not build its own generic Auto Jobs engine.

## 当前工程任务增量（2026-11-18）

用户已授权直接提供脚本与节点的执行路径，工程任务页面对应此路径；历史Job目录/绑定规则仅适用于原Auto Jobs，不作为新路径前置。正式契约唯一正文为仓库根`contracts/openapi/flows.yaml` 2.8.0及`contracts/FLOWS-API-BASELINE.md` §11；不在本设计文件复制字段。实现与验收见`docs/qa/flows/script-batches/`，Fabric/Provision业务页面接线仍由各模块拥有。

## 1. Responsibility split

Kestra provides:
- workflow/flow runtime;
- scheduler and triggers;
- workers/execution;
- task orchestration;
- execution logs and outputs;
- retry/timeout primitives supported by the selected Kestra version.

Keel provides:
- business-facing task catalog and templates for Fabric/Provision;
- typed and versioned task input/output contracts;
- target resolution using CMDB asset IDs and project/deployment scope;
- Keel RBAC checks before invocation;
- mapping Keel users/projects to Kestra execution identity/namespace;
- invocation adapter;
- execution status/log/output read adapter;
- business state mapping and evidence references;
- UI integrated into Fabric/Provision business pages when those modules are built.

Keel must not reimplement scheduler, worker, generic Flow editor, SSH executor, retry engine or execution log store.

## 2. Integration pattern

`Fabric/Provision Domain Service -> Keel Kestra Adapter -> Kestra API -> Flow Execution -> Kestra Output -> Keel Result Mapper -> Fabric/Provision Domain State`

Do not let the browser call Kestra directly. Credentials and namespace access remain server-side.

## 3. Task catalog contract

Each registered task template should declare:
- `task_key`
- `display_name`
- `domain` (fabric / provision)
- `kestra_namespace`
- `kestra_flow_id`
- `kestra_flow_revision` or immutable version reference
- `input_schema_version`
- `output_schema_version`
- `target_types`
- `required_permissions`
- `supports_dry_run`
- `supports_cancel`
- `supports_retry`
- `supports_rollback`
- `timeout_policy`
- `concurrency_policy`
- `capability_constraints`
- `documentation_ref`

Do not assume every Flow supports retry, rollback, dry-run or cancellation. UI actions are enabled only when the selected Flow contract advertises support.

## 4. Invocation envelope

Minimum input:
- `request_id`
- `project_id`
- `deployment_id` (when applicable)
- `initiated_by`
- `target_assets[]` with stable `asset_id`
- `source_release_id` / `config_artifact_id`
- `task_key`
- `input_schema_version`
- `parameters`
- `idempotency_key`

The adapter validates scope, permission, asset existence, artifact revision and input schema before invoking Kestra.

## 5. Execution mapping

Store a Keel execution reference:
- `keel_execution_id`
- `kestra_execution_id`
- `kestra_namespace`
- `flow_id`
- `flow_revision`
- `task_key`
- `project_id` / `deployment_id`
- target asset IDs
- source release/artifact IDs
- status
- started_at / ended_at
- result reference
- last synchronization time

Keep Kestra execution ID and Keel business operation ID distinct.

## 6. State mapping

Map Kestra-native execution states into a stable Keel adapter state, but retain original Kestra state:
- queued
- running
- paused
- success
- failed
- killed/cancelled
- warning/partial (business-derived only where output contract supports it)
- unknown

A Kestra Flow success is not automatically Fabric Network Ready or Provision Installation Complete. Domain-specific post-checks and validation determine business completion.

## 7. Security and operations

- No Kestra API token in frontend.
- Least-privilege service account and namespace separation.
- Keel authorizes every invocation before forwarding.
- Audit actor, project, deployment, target assets, task key and execution ID.
- Do not log secrets or full credential payloads.
- Adapter handles timeouts, retries and idempotency without duplicating Flow execution.
- Poll/webhook strategy depends on deployed Kestra version and available capabilities; confirm in implementation ADR.

## 8. Implementation order

- Select Kestra version and deployment mode.
- Validate API/auth/namespace/flow execution contract.
- Implement one vertical slice (e.g. Fabric dry-run task or Provision preflight task).
- Add task catalog and schema validation.
- Add status/log/output synchronization.
- Add domain-specific result mapping.
- Expand task templates only when Fabric/Provision workflows are defined.

## 9. Non-goals

- Building a Keel workflow designer.
- Building a Keel scheduler or worker pool.
- Replacing Kestra UI in full.
- Reimplementing SSH execution.
- Creating a generic task marketplace before real task templates exist.


## 10. Product/UI boundary

- Do not build a proprietary Auto Jobs product UI that duplicates Kestra Flow authoring, scheduling, workers or execution management.
- Fabric and Provision own business-facing execution context: target assets, plan, wave, preflight, approval, execution status and domain result.
- Kestra owns generic Flow authoring/runtime and its native execution details.
- Keel may provide a small task catalog/operations page only if users need to browse approved task templates; it is not a second Flow Designer.
- Link to or embed the relevant Kestra execution detail only when SSO, namespace isolation and authorization can be enforced safely. Otherwise show a Keel read-only summary and a controlled deep link.

## 11. Integrated baseline (2026-11-13)

- Runtime: pinned OSS 2.0.7, server-side login session and CSRF. Credentials use the existing SecretStore; development bootstrap reads the ignored Kestra environment file. No credential is delivered to the browser.
- Project namespace: `keel.p<project UUID without hyphens>`; the native UI/API adapter validates namespace paths, execution ownership, request sources and server-enforced search scope. Native task authoring is privileged `flows.manage`; read, launch and cancellation use separate existing `flows.read` / `autojobs.execution.*` permissions. Existing project membership remains mandatory.
- HTTP authority: `contracts/openapi/flows.yaml` 1.0.0, included in the root; generated Go client/types and existing TypeScript client. Keel owns only Job Definition, fixed Flow Binding and Keel Execution, in `flows` schema (migration 00049).
- The current real consumers are the Flows Job launcher, binding form, execution list/detail and native workbench. Fabric/Provision domain implementations remain outside this delivery. Their common invocation structure has independent versioned input/output schemas. `fabric.adapter_check.v1` and `provision.adapter_check.v1` are explicitly safe integration checks; they do not configure or install devices.
- A binding fixes a native Flow revision and a binding revision. Launch persists actor/project/deployment/targets/optional source references and the exact input. Project-scoped idempotency keys reject different inputs. Transport uncertainty is `unknown`, reconciled by the stable Keel execution label; it never triggers an automatic duplicate dispatch.
- Native runtime state is retained. Output JSON is read from Kestra 2's Outputs API and validated independently; `business_status=not_evaluated` even when the Flow succeeds. No business acceptance, CMDB enrichment or fabricated result is produced.
- Status is synchronized on demand by execution details and the visible execution-list page (at most four concurrent native reads; terminal rows remain database-only). The list never scans all project executions or returns full request/output payloads. Durable launch dispatch has a bounded context independent of a disconnected HTTP caller; no additional Keel worker/scheduler/webhook runtime. Logs use Kestra server pagination. Retry/rollback remain disabled for the two checks, as declared by their capability contracts.
- Release/configuration artifacts remain owner-validated inputs. No Fabric/Provision artifact producer or published Network/Provision Release reader is currently registered; supplying such references returns an explicit unavailable/unsupported error rather than consuming latest or accepting an unverified reference. Their future owners bind the adapter boundary when built.
- Native integration serves upstream assets and API through the authorized Go adapter, mounts Kestra's Vue workbench into a dedicated React workspace, and retains its own editor/canvas/Execution UI. No iframe, alternate designer, task runtime or Secret Manager is introduced. Native assets are pinned to the selected runtime; upgrade acceptance must cover this mount boundary.

### 11.1 Native workbench host and acceptance

- Keel owns project navigation/identity; the hosted native surface retains Flow Code, No-code, Topology canvas, Flow management, native Executions/Gantt/task states/logs. Its upstream global administration/tenant sidebar is hidden, with project-local Flow/Execution/Log navigation in Keel. No tenant chooser or native service credential is introduced into the user workflow.
- Native CSS is scoped to the native surface. Native chart readers receive only Kestra-prefixed tokens; those values are restored on exit. Upstream root-relative requests are normalized to the same authorized adapter; streaming request bodies are materialized for HTTP/1.1 compatibility. A native PWA worker is not registered over Keel.
- A fresh draft URL initializes the native shell and enters through its authoring action, preserving query parameters with a one-shot native route guard. Existing Flow/Execution routes retain their stable native IDs and project paths. Language changes do not remount the native app.
- Server configuration: `KESTRA_URL`, `KESTRA_USERNAME` (development fallback `KESTRA_ADMIN_USERNAME`), `KESTRA_PASSWORD_REF` (`purpose=kestra_password`, `scope=platform`, `owner=flows`). Only local development bootstraps from ignored `KESTRA_ADMIN_PASSWORD`; production uses SecretStore references. Missing optional Kestra configuration does not prevent other Keel modules from starting.
- Reproducible safe runtime/API acceptance: `tests/flows/kestra_e2e.py`. Evidence and real desktop screenshots: `docs/qa/flows/`. Native drafts, saved revisions, task canvas, native execution/logs, Keel Job submission, output contract, project/RBAC isolation and namespace-bound searches are covered. Diagnostic success is never domain acceptance.


### 11.2 Source-customized workbench baseline (2026-11-14)

This user-approved baseline supersedes the §11.1 runtime vendor-asset rewriting/mount workaround. The runtime remains Kestra OSS 2.0.7; the frontend is built from its exact commit `49b62a2c820d37e98a1c7b63aa35fd83f960d4ec`, with Apache 2.0 attribution retained. `integrations/kestra-workbench/` holds the source customization and reproducible build. No compressed JS replacement, browser fetch/XHR monkey-patching, PWA or mandatory page reload remains. Vue owns navigation inside its mounted workspace; React owns project/module navigation and unmounts the native app on exit. Shared source links, editor links, markdown and opened windows do not navigate outside Keel.

- Native Flow Code/scripts, No-code, dependency canvas, Flow/revision management, execution graphs/task states and logs remain native capabilities. Keel shell, project selection, session/CSRF and authorization stay unchanged. Native styles are scoped at build time and mapped to Keel tokens; editor and portal lifecycles are cleaned up. The upstream inline-completion disposal callback is adapted to the pinned Monaco API.
- Both server and UI anonymous reports are disabled in deployed Kestra configuration. Source announcement/report/PostHog initialization is removed; plugin marketplace enrichment no longer runs in the browser. Installed plugin documentation remains local. General help is provided in the workspace; vendor marketing/community/support jumps are removed. Community blueprint functionality uses a pinned local source catalog, including source, description/tags, paging/search and graph preview; browsing never downloads resources from a vendor. The immutable blueprint resource snapshot is `8dc29343076f5f672ad3ab827c1b6d5643691d94`. Templates can still contain actions requiring external systems when a user deliberately executes them; no such task is run by resource browsing.
- HTTP contract is now `flows.yaml` 1.1.0, aggregated and generated. `POST /flows/assistant` is the real source-editor consumer: explain/draft/repair via the existing AIGateway and new `flows.authoring` profile. AI Provider's module-integration selection configures the model independently of Kickoff. This explicitly extends the former Kickoff-only/browser-inference boundary for bounded Flow authoring; it is not a generic chat/tool endpoint. Outputs are candidates, native validated and only handed to the editor for user review. No automatic save, execution, CMDB write or model-controlled tools. Provider credentials remain server-side.
- Migration 00050 adds the route and non-import AI usage scope (`project_id`/`operation_id`, nullable import_id). Flow requests do not create synthetic Kickoff imports or require Kickoff import permission. Existing Kickoff routing/protocol, SecretStore, configured provider capability tests and usage controls are reused. Missing AI configuration leaves all deterministic workbench functionality available.
- Active execution list refresh stays bounded to the visible page, skips recently synchronized rows and keeps cached rows/last real sync time if an upstream refresh fails. Native Logs charts use their real data type, with server-enforced project namespace in both chart definition and global filters; a user filter cannot replace project authorization.
- Generated frontend assets and offline resources must be built before frontend packaging and supplied to the backend resource reader (`KEEL_FLOWS_RESOURCES`). Source builds require Node 24+, npm 11.7+ and the pinned Python build requirement. The reproducible script builds in an ignored cache and publishes only completed output. Development uses the existing Vite service; production bundles are still subject to size budgets, not an unmeasured production SLO.

Native source Me/action checks are adapted from the current Keel project permission context; read, Flow authoring/AI, launch and execution control remain separate. UI permission updates do not reload the native app, and never replace server authorization.


## 12. Keel 自研工作台接口候选基线（2026-11-14）

**状态：PROPOSED / 未实现、待用户统一指导。** 本轮只整理接口，不切换工作台、不改后端和页面、不迁移数据。此前源码定制界面的验收不能证明新的 React 工作台已可用。

### 12.1 契约入口与权威关系

- 可执行候选：`contracts/openapi/proposals/flows-workbench.yaml`，OpenAPI 3.1，`0.1.0-draft`。
- 已运行的正式契约仍是 `contracts/openapi/flows.yaml` **1.1.0**；本候选不加入生产 `openapi.yaml`，不改当前生成客户端。后续经用户确定范围并实施时，**将批准内容合并到原 flows.yaml 并版本化，移除本候选文件**，不保留两套正式规范。
- 候选中每个新 operation 都有 `x-status`、`x-consumer`、`x-permission` 和 `x-kestra`。它们表示真实拟开发页面的依赖及适配来源，不表示现有 handler 已实现。已有 `/flows/assistant` 使用 `$ref` 复用原契约，不重定义。
- 版本依据是本地已部署 Kestra OSS **2.0.7**，固定源码 `49b62a2c820d37e98a1c7b63aa35fd83f960d4ec` 的 `ui/packages/kestra-sdk/src/openapi/sdk.gen.ts` / `types.gen.ts`；在线最新版文档只能辅助说明，不能覆盖本地版本的请求/响应。
- 用户本轮提出自研前端方向，允许评估替换 §§1/9/10 原有“不得建设通用编辑界面”的 UI 限制；**Kestra 仍唯一拥有 Flow DSL、校验、调度、任务编排和运行时**。本轮不实现也不引入第二个执行引擎。

### 12.2 可行性和开发边界

可行：`Keel React 工作台 → 生成 Client → Go Flows Adapter → Kestra`。可以继续复用现有认证、项目 namespace、权限、审计、AI Gateway、Job Definition、Flow Binding 和 Auto Jobs。移除原生 Vue 前端依赖时，保留 Kestra 服务及已保存 Flow/Execution。

难度主要在完整编辑体验，而非调用 HTTP：YAML/可视化无损同步、嵌套条件与循环、执行实例/重试/日志关联、脚本与文件输入，以及长任务状态更新。目录、表单、日志、参数提交难度中等；完整 No-code 和可编辑任务画布难度高。不能把目录+YAML文本框称为完整替代。

后续前端采用现有 React/TypeScript、全局 Tokens、共享组件；编辑器复用成熟代码编辑组件，可视化复用现有图形技术。YAML 是唯一源文，No-code 通过成熟 YAML Document/CST 工具修改选定节点，保留未知字段、表达式、锚点和注释；保存与原生校验共用一份源文。图是 Kestra 的真实依赖投影，布局不能重新定义执行语义。本轮不新增前端依赖。

### 12.3 共同请求、分页与错误语义

- 页面继续位于 `/projects/:projectId/flows/...`；API `/api/v1/flows/workbench/...` 通过 `X-Project-ID` 传当前项目，由现有服务端 RBAC 求交集。不让用户选 tenant，不允许 caller 指定 namespace；对象读写均检查项目所属。
- 读权限 `flows.read`，编写/文件/KV/调度和 AI 用 `flows.manage`，运行用 `autojobs.execution.launch`，执行控制用 `autojobs.execution.manage`。Context/capabilities 控制按钮可用性，服务端独立执行相同授权；权限不足不会以空列表冒充无数据。
- 所有列表 `cursor/limit`（默认50，最大200），响应 `items/next_cursor/has_more`。Cursor 绑定项目、资源、排序和筛选；上游 page/size 仅由 Go 适配，不暴露给 React。不能通过遍历全 namespace 再筛选或每行补查执行来构建列表。滚动窗口数据变化必须明确重置，不能声称原生 offset 分页具有 Snapshot 一致性。
- 写请求使用现有 CSRF；创建、导入、运行和控制使用 `Idempotency-Key`。相同项目/动作/键/请求体重放同回执，改变请求体返回409；提交已发出但响应丢失时返回 `dispatch_state=unknown`，按受控 label 查询恢复，禁止自动再运行一次。
- 流程并发编辑用 source hash/ETag 和 `If-Match`，冲突409保留本地草稿。脚本/KV 写入 `expected_etag=null` 表示仅创建，字符串表示更新精确版本。Keel 串行化同一资源的检查/写入；**尚未证实上游具有原子 CAS**，不能承诺隔离绕过 Keel 的外部修改。正式切换前处理旧 native 写入口，不能让两个编辑入口绕过并发检查。
- 错误复用原 `FlowError`（code/message/request_id/details）。400参数或cursor非法；401会话失效；403权限；404项目内对象不存在；409版本/幂等/状态冲突；422原生校验或不支持动作；503引擎不可用；504查询超时。诊断条目独立提供严重度、路径和可获得的行列；缺失坐标不伪造。
- 直接手工运行返回 **原生 execution_id 字符串**。Auto Jobs 继续使用 **keel_execution_id UUID** 及现有端点，不能按格式混为一个ID，也不能伪造 task_key 把手工 Flow 塞进业务 Job。有关联时通过 `keel_execution_id` 明确跳转；无业务关联则为null。

### 12.4 页面对应的操作清单

下表由候选 OpenAPI 的实际 operation 整理；请求、响应和字段以 YAML 为准。

| API（省略 /api/v1） | operationId | 实际消费者 | 权限 |
|---|---|---|---|
| `GET /flows/workbench/context` | `getFlowWorkbenchContext` | workspace bootstrap | flows.read |
| `GET /flows/workbench/flows` | `listWorkbenchFlows` | Flow catalog | flows.read |
| `POST /flows/workbench/flows` | `createWorkbenchFlow` | new Flow editor | flows.manage |
| `GET /flows/workbench/flows/{flow_id}` | `getWorkbenchFlow` | Flow editor/catalog | flows.read |
| `PUT /flows/workbench/flows/{flow_id}` | `updateWorkbenchFlow` | Flow editor/catalog | flows.manage |
| `DELETE /flows/workbench/flows/{flow_id}` | `deleteWorkbenchFlow` | Flow editor/catalog | flows.manage |
| `GET /flows/workbench/flows/{flow_id}/source` | `getWorkbenchFlowSource` | YAML/editor/revision diff | flows.read |
| `GET /flows/workbench/flows/{flow_id}/revisions` | `listWorkbenchFlowRevisions` | revision history | flows.read |
| `POST /flows/workbench/validate` | `validateWorkbenchSource` | YAML/No-code/AI diagnostics | flows.read |
| `POST /flows/workbench/graph` | `getWorkbenchDraftGraph` | visual canvas | flows.read |
| `POST /flows/workbench/imports` | `importWorkbenchFlows` | import dialog; YAML/ZIP decoded to explicit source entries | flows.manage |
| `GET /flows/workbench/flows/{flow_id}/export` | `exportWorkbenchFlow` | export menu | flows.read |
| `GET /flows/workbench/plugins` | `listWorkbenchPlugins` | task/trigger selector | flows.read |
| `GET /flows/workbench/plugins/{plugin_type}` | `getWorkbenchPlugin` | No-code properties/Monaco completion | flows.read |
| `GET /flows/workbench/blueprints` | `listWorkbenchBlueprints` | template picker | flows.read |
| `GET /flows/workbench/blueprints/{blueprint_id}` | `getWorkbenchBlueprint` | template preview/apply to draft | flows.read |
| `GET /flows/workbench/executions` | `listWorkbenchExecutions` | native/manual/scheduled + Auto Jobs history | flows.read |
| `POST /flows/workbench/executions` | `launchWorkbenchExecution` | Run dialog | autojobs.execution.launch |
| `GET /flows/workbench/launches/{request_id}` | `getWorkbenchLaunch` | Run dialog timeout recovery | flows.read |
| `GET /flows/workbench/executions/{execution_id}` | `getWorkbenchExecution` | execution overview | flows.read |
| `GET /flows/workbench/executions/{execution_id}/source` | `getWorkbenchExecutionSource` | execution Code tab | flows.read |
| `GET /flows/workbench/executions/{execution_id}/graph` | `getWorkbenchExecutionGraph` | execution graph | flows.read |
| `GET /flows/workbench/executions/{execution_id}/task-runs` | `listWorkbenchTaskRuns` | Gantt/task list/attempts | flows.read |
| `POST /flows/workbench/executions/{execution_id}/actions` | `applyWorkbenchExecutionAction` | execution action toolbar | autojobs.execution.manage |
| `GET /flows/workbench/executions/{execution_id}/logs` | `listWorkbenchLogs` | virtualized log tab | flows.read |
| `GET /flows/workbench/executions/{execution_id}/logs/download` | `downloadWorkbenchLogs` | log export | flows.read |
| `GET /flows/workbench/executions/{execution_id}/outputs` | `listWorkbenchOutputs` | lazy output inspector | flows.read |
| `GET /flows/workbench/executions/{execution_id}/files` | `listWorkbenchExecutionFiles` | file tab/output inspector | flows.read |
| `GET /flows/workbench/executions/{execution_id}/file` | `downloadWorkbenchExecutionFile` | output file download | flows.read |
| `GET /flows/workbench/executions/{execution_id}/metrics` | `listWorkbenchExecutionMetrics` | execution metrics tab | flows.read |
| `GET /flows/workbench/executions/{execution_id}/events` | `followWorkbenchExecution` | visible execution live view | flows.read |
| `GET /flows/workbench/triggers` | `listWorkbenchTriggers` | trigger table | flows.read |
| `POST /flows/workbench/flows/{flow_id}/triggers/{trigger_id}/actions` | `applyWorkbenchTriggerAction` | trigger toolbar | flows.manage |
| `POST /flows/workbench/backfills` | `createWorkbenchBackfill` | trigger backfill dialog | flows.manage |
| `GET /flows/workbench/flows/{flow_id}/triggers/{trigger_id}/backfill` | `getWorkbenchBackfill` | trigger backfill status | flows.read |
| `POST /flows/workbench/flows/{flow_id}/triggers/{trigger_id}/backfill/actions` | `applyWorkbenchBackfillAction` | trigger backfill toolbar | flows.manage |
| `GET /flows/workbench/namespace-files` | `listWorkbenchNamespaceFiles` | script/file explorer | flows.read |
| `PUT /flows/workbench/namespace-files` | `putWorkbenchNamespaceFile` | file/script editor | flows.manage |
| `GET /flows/workbench/namespace-files/content` | `getWorkbenchNamespaceFile` | file editor/download | flows.read |
| `DELETE /flows/workbench/namespace-files/content` | `deleteWorkbenchNamespaceFile` | file explorer | flows.manage |
| `GET /flows/workbench/namespace-files/revisions` | `listWorkbenchNamespaceFileRevisions` | file revision history | flows.read |
| `GET /flows/workbench/kv` | `listWorkbenchKV` | namespace KV list | flows.read |
| `GET /flows/workbench/kv/{key}` | `getWorkbenchKV` | namespace KV editor | flows.read |
| `PUT /flows/workbench/kv/{key}` | `putWorkbenchKV` | namespace KV editor | flows.manage |
| `DELETE /flows/workbench/kv/{key}` | `deleteWorkbenchKV` | namespace KV editor | flows.manage |

另外保留已实现的 `/flows/context`、`/flows/bindings`、`/auto-jobs/definitions`、`/auto-jobs/executions` 及其详情/日志/取消，以及 `/flows/assistant`。不把 Fabric/Provision 调用改成工作台手工运行接口，不修改独立 Input/Output Schema。

### 12.5 数据与交互约定

- **流程目录**只返回摘要、版本、标签、禁用态与能力；不附带源文、全图、全部执行或统计。进入编辑器再读取明确版本源文；修订比较读取指定两版，不提供另一个 Diff 服务。
- **保存**检查 source 中 id 与 URL 一致、namespace 与项目一致，原生校验后保存并返回真实 revision/ETag。禁用/启用由同一源文保存完成，不改变其他字段。导入逐项报告成功/冲突/错误，`atomic=false`，不承诺上游跨 Flow 事务；ZIP/多文档先解析为显式源文集合再提交。删除不删执行历史，不静默修改固定 Binding。
- **画布**使用 GraphNode/GraphEdge/GraphCluster；稳定 node_id 来自上游 uid，任务属性和 Relation 元信息保留。task_id 与 task_run_id 分开，循环/重试可一对多；source_path 只有确认准确时填写。坐标和折叠属于前端。图构造失败展示诊断，不凭 YAML 顺序补依赖线。
- **No-code/编辑补全**使用已安装插件的真实 JSON Schema 和文档，保留类型扩展；动态 JSON 仅限插件Schema、用户输入/输出及原生扩展，不复制整个 Kestra DSL。尚不支持的编辑器控件应保留原文可编辑，不能在保存时删掉字段。
- **执行入口**固定 `flow_revision`，参数遵循该版本原生 inputs。FILE 参数由服务端签发的当前项目 Namespace File revision 引用转换为原生 multipart，不接受随意 storage URI。计划时间交给 Kestra，不新建 Keel scheduler。保留普通 labels，系统 namespace/关联 labels 由服务端填充。
- **控制**kill/pause/resume/restart/replay/force_run/change_task_state/update_labels/delete/resume_from_breakpoint/unqueue 按运行态返回 capabilities。restart/replay 明确指定 revision；从中间任务开始需 task_run_id；resume 可含输入，手改任务态需 target_state；不能将 replay/new execution 的结果ID当旧ID。动作方法以固定 SDK 为准，例如 kill 是DELETE，其余按对应原生API，不拼任意 method/path。
- **实时**仅当前打开的执行详情建立一条同源 SSE。首条 snapshot，随后状态/任务/日志增量；StreamEvent 是 SSE `data` JSON 的类型，HTTP本体仍是 text/event-stream，不假设生成 Client 自动解析SSE。断线重新读快照和日志cursor；无持久原生游标时发 resync_required，不能承诺 exactly-once。授权失效关闭订阅，后台执行不受页面离开影响；列表只在可见时低频刷新活跃项。
- **日志**独立过滤、分页/流式、虚拟化；详情不捆绑日志。输出按 path/task_run 懒展开，文件经项目授权代理下载，不能重定向到任意外域；秘密值遮盖且不进入日志/AI。执行指标展示原生采集值，不合成成功率或业务验收状态。
- **调度**声明存于同一 Flow YAML 的 triggers，运行状态由 Kestra维护；表格管理状态、启停、unlock/restart 和已有 backfill。原生不支持或许可证未具备的能力明确不可用，不模拟功能。
- **脚本/文件/KV**使用 Kestra 当前项目 namespace 的原生存储，不建立另一个文件库或 Secret Manager；路径只解析项目内相对路径，KV不用于存凭据，凭据仍由现有SecretStore与服务端引用解决。
- **AI与资源**继续原 `/flows/assistant` + `flows.authoring` Provider选项。结果仅作候选，用户明确应用到草稿再保存；没有自动执行。已安装插件文档、模板和帮助留在站内；不请求厂商公告、遥测、市场或远程AI UI，不引入对外跳转。

### 12.6 已有基础、需要适配及已知限制

| 分类 | 内容 | 后续动作 |
|---|---|---|
| 已实现可复用 | Adapter认证、项目/RBAC/审计、固定Binding、Auto Jobs、AI Gateway/assistant、离线模板 | 保留服务与原接口；以契约接入新React页面 |
| 已有原生API但没有本候选handler | Flow/source/revisions/validate/graph、插件、执行/日志/输出、trigger、namespace files/KV | 实现具名Go Adapter operation，生成客户端；不是把通配代理当实现 |
| 需要Keel标准化 | Context能力、ETag/冲突、cursor、图节点/任务关联、提交回执、SSE事件 | 小范围映射/关联元数据，不复制资产模型或执行引擎 |
| 上游分页边界 | 固定版本 taskRunList 随Execution返回；outputs/某些目录接口不保证真正服务端分页；file metas不是文件目录枚举 | 逐操作核实真实响应后按执行/版本复用一次读和有界缓存；日志始终原生分页。不能仅加cursor就宣称解决大执行性能 |
| 原生能力尚未逐项实测 | 部分控制、backfill、Namespace File revision、插件Schema随版本变化 | 正式开发时在对应闭环验证；本候选不标记READY，不预建Worker/轮询任务平台 |
| 当前生产行为 | React内仍挂载源码定制Vue | 本轮不切换、不删除；等待用户指导界面和功能优先级 |

本轮只验证候选契约：lint、bundle、Go/TypeScript实际生成与编译。SSE的 StreamEvent 通过扩展引用，常规生成器会给“未使用组件”提示；流解析需显式使用同一Schema类型，不另造事件DTO。未执行业务运行、数据库修改、前端截图或生产客户端替换。验证脚本：`scripts/check-flows-workbench-proposal.sh`。

## 13. V2.4 阶段一审核与接入补齐（2026-11-14）

本轮按设计包根目录 `KEEL-FLOWS-Kestra.md` §1–§14 执行阶段一。该任务书明确授权 Keel 自有工作台，取代本文件§1/§9/§10中“不自建编辑器/工作台”的旧限制；Kestra执行权威、现有Adapter、项目/RBAC、Auto Jobs边界保持。§11–§12是历史实现及候选形成记录，不代表V2.4阶段二已经完成。

### 13.1 审核依据与实际版本

- 已完整读取任务书、候选OpenAPI及其本地外部引用（原`flows.yaml`中的`/flows/assistant`和`FlowError`及所引用Schema）、现有Adapter/原生转接/AI/离线资源服务、实际Compose及SecretStore。
- **实际部署：Kestra OSS 2.0.7，commit `49b62a2`**。正式对照的是运行镜像`/app/kestra`内`META-INF/swagger/kestra.yml`，同一文件也可经已认证的`/swagger/kestra.yml`读取；不是UI SDK或最新版网站字段。
- 该公开OpenAPI共194个path；SHA256及候选46个operation的原生method/path/operationId逐项映射见`docs/qa/flows/stage1/upstream-api-audit.json`。运行`python3 scripts/check-flows-upstream-contract.py`可重现核对；不需要导出凭据。
- 当前插件目录和具体插件Schema实际读取成功：Shell Commands **1.18.0**、Python Script **1.18.0**、SSH Command（plugin-fs）**2.13.2**；Docker Runner为当前core内置，没有独立manifest版本，不能编造其版本号。
- 候选升级为 **0.2.0-draft**，仍未加入生产root；正式HTTP仍为`flows.yaml` **1.1.0**。`x-upstream-operation-ids`说明原生能力依据；`x-status=proposed-not-implemented`说明新Keel handler未实现，两者不能混淆。

### 13.2 能力差异与最小处理

以下分类严格使用任务书§4；“已有”不代表新的具名Keel工作台handler已上线。

| 工作台能力 / 任务条款 | 分类 | 实际依据、差异与处理 |
|---|---|---|
| 项目、认证、Namespace、权限、审计；§9/§11 | 已有可直接使用 | 原`Service.scope`、项目路由适配器、`Adapter.authenticate/Do/JSON`、原native授权；复用，不另建权限/会话体系。`configs`也在本版公开OpenAPI中。 |
| Flow CRUD / YAML；§4/§5 | 已有但字段/语义不足 | 公开`searchFlows/getFlow/createFlow/updateFlow/deleteFlow`及现有代理可用；候选具名handler尚未实现。源文读取明确`source=true&revision=N`；摘要不能捆绑全源文/执行历史。Keel ETag检查不是Kestra原子CAS，未来切换需收敛native写入口。 |
| Flow Validation；§4/§5.4 | 已有但字段/语义不足 | 公开`validateFlows/validateTask/validateTrigger`；当前AI已调用Flow校验。Go未来标准化诊断；上游不给出的行列必须为空，不能伪造位置。 |
| Revision；§5.5 | 已有但字段/语义不足 | 公开`listFlowRevisions/getFlow?revision=N&source=true`。Revision列表原生返回全数组且携带source；Keel cursor不意味着引擎已分页，不做逐版本补查。恢复历史通过读取旧源文再保存成新Revision，不另建版本状态机。 |
| 插件目录 / Version / Schema / Docs；§4/§5.3/§5.4 | 已有但字段/语义不足 | `listPlugins/getPluginDocumentation/getPluginDocumentationFromVersion`。具体插件详情的`schema.properties`/`schema.outputs`必须连同同级`schema.definitions`组装为输入/输出Schema的`$defs`，否则Task Runner等引用悬空；`schemas/{type}`的type是FLOW/TASK/TRIGGER等枚举，**不是插件类名**。候选映射已纠正，core无独立版本允许null。 |
| Script Editor / Canvas / Inspector；§5 | Kestra 没有可依赖的公开 API，Keel 需自建前端交互 | Monaco、YAML AST局部Patch、Diff、撤销重做、选择/焦点属于Keel前端。公开`generateFlowGraphFromSource/getExecutionFlowGraph`只提供图投影，不提供可直接替换编辑器的前端API，更不是YAML往返保证。保留未知字段、表达式；不支持的结构Code-only，不能重建整个YAML。阶段一不开发页面。 |
| Flow Dependencies；§3.1/§4 | Kestra 有公开 API、候选契约未覆盖 | 已增量补`getWorkbenchFlowDependencies`候选，映射`getFlowDependencies`。**原生不接revision参数**，仅当前定义依赖，`revision_bound=false`；固定Revision中的Subflow引用读取对应YAML。跨Namespace节点/边按授权同时裁剪并标partial，不用任务DAG替代Flow依赖。 |
| Execution / TaskRun / Attempt / Timeline；§6 | 已有但字段/语义不足 | 公开`searchExecutions/getExecution/getFlowFromExecutionById/getExecutionFlowGraph`。TaskRun列表在单个Execution内嵌，未发现独立原生分页；按选定Execution读取和复用，不对每个列表行补查。保留原生状态，不构造第二套状态机。 |
| Logs / 增量；§6 | 已有但字段/语义不足 | 公开`searchLogs/followLogsFromExecution/followExecution`；现有Auto Jobs日志已服务端分页。新工作台可适配分页/原生follow；不建日志库或后台转发服务，不承诺持久SSE游标。 |
| Inputs / Outputs / 文件 / 目标结果；§2.4/§6 | 已有但字段/语义不足 | 原生`createExecution` multipart、`getExecutionOutputs/getTaskRunOutputs/getTaskOutputsInformation/downloadFileFromExecution`。现有Launch只接受`keel_request`，本轮新增**同一Adapter的LaunchFlow**支持普通和FILE输入，原Auto Jobs委托给它，协议不变。设备结果仅取真实TaskRun或脚本结构化输出，本轮已实际取回目标状态、Exit Code、stdout/stderr文件。file/metas需明确path，不是目录枚举。 |
| Namespace脚本及固定版本；§5.3/§8 | 已有但字段/语义不足 | 现有native Namespace Files及公开`getFileRevisions/getFileContent?revision=N/createNamespaceFile`。候选原来错误复用FlowRevision，已改专用NamespaceFileRevision，仅保留原生revision；不编造hash/创建时间。选定版本后读取字节计算SHA256，不对目录逐项读内容。真实执行已使用revision=1的脚本。 |
| Flow Library / 本地模板；§3.1 | 已有可直接使用 | `resources.go`和本地固定源模板目录复用；不接插件市场/远程公告，不新增Script Repository。新的React模板选择器是阶段二工作。 |
| 完整Media Library；§8 | 已有但字段/语义不足 | 当前只有Namespace Files原生文件能力和通用S3存储，**没有已实现的独立版本化Media Library服务、资源目录或授权下载接口**。不能把字段预留说成介质库已存在。本轮验证脚本作为固定版本文件进入Runner；大型OS/驱动/Agent包的目录、来源及授权交付适配仍是§8后续缺口。先复用原文件/存储能力；不得另建文件系统或虚构已有介质API。该缺项不阻塞内联/Namespace文件脚本工作台。 |
| AI Ask / Edit / Plan / Fix；§7 | 已有但字段/语义不足 | 现有`/flows/assistant`、`flows.authoring`和Gateway可复用，当前仅prompt/source→explanation/yaml/validation。四模式、脚本Diff/局部Patch、授权TaskRun日志/Plugin Schema上下文需阶段二增量补原接口，不能声称已完成四模式，也不预建会话系统/Agent框架；模型不直接保存或运行。 |
| Runner / 简单SSH；§1/§2 | 已有但字段/语义不足 | Docker Runner和SSH插件Schema均实际存在，但原Compose无Docker socket且没有锚点镜像。本轮补socket、固定基镜像的Shell/Python/SSH工具链、原生VOLUME文件传递。**SSH插件strictHostKeyChecking默认no**，不能照默认使用；批量主路径用锚点OpenSSH的yes，本轮没有另写SSH执行器。 |
| Edition范围；§1.3/§5.4/§11 | 当前版本/Edition 限制 | 当前OSS可用Docker/Process与已装SSH；不承诺其他Runner/Worker Group/EE RBAC、EE Secret Manager。插件Schema包含EE-only资产血缘等字段不代表本版能用。OSS`secret()`读取Worker部署的base64 `SECRET_*`，不是项目级Secret ACL；保留Keel项目授权，生产不能把全局注入说成原生按项目隔离。 |
| Backfill / 通用KV / Metrics / 通用SaaS管理；§3.2/§11 | 本期不需要 | 保留既有实现；候选非首期必需operation已标`not-required-in-v2.4-first-release`，不为凑接口数实现。顺手纠正真实公开方法：set-disabled=PUT；backfill create/pause/unpause=PUT，delete=POST；移除原生不存在的backfill_id，不另造补跑身份。基本Trigger声明仍属Flow YAML。 |
| Fabric / Provision / Monitoring Agent；§1/§3.2/§9/§11 | 本期不需要 | 现有Auto Jobs不删除、不扩展业务；不开发调用端、Agent协议、Worker心跳、执行桥或结果回传。 |

### 13.3 真实SSH执行验收与运行方式

- 复用当前Kestra Worker + Docker Task Runner。镜像`keel-flows-ssh-anchor:stage1`只包含Python、Bash和OpenSSH Client；测试目标镜像为单独build target，仅用于非生产验收，没有对外发布SSH端口。
- 平台凭据复用`SecretStore.Bootstrap/Get`，独立fixture owner，不覆盖现有任何凭据。读取后按当前OSS支持机制注入Kestra `SECRET_KEEL_SSH_PRIVATE_KEY/KNOWN_HOSTS`；Flow只存`secret()`引用，Runner创建临时0600私钥文件并开启`StrictHostKeyChecking=yes`。不把私钥作为inputFiles/outputFiles、YAML、镜像或浏览器参数。
- Known Hosts来自本次创建的测试目标Host公钥，不通过关闭校验/盲目信任扫描结果绕过验证。用户已有目标互信、生产凭据和多项目Secret隔离不能由本次fixture自动代办。
- 源码：`infra/dev/kestra/ssh-anchor/{Dockerfile,acceptance-flow.yaml}`；验收：`scripts/check-flows-ssh-anchor.sh` + `internal/flows/ssh_anchor_integration_test.go`。运行一次会创建隔离测试目标/密钥和一个带明确stage1命名的测试Flow，不改CMDB事实。
- 在`test-b300`项目对应Namespace执行：**`604XG3Wx4WqQQX4ZKkXuQy`，Flow Revision 1，TaskRun `2xgVWFLqJsvl1kRvAZw1Ii`，SUCCESS，目标Exit Code 0**。实际stdout为`KEEL_SSH_ACCEPTANCE_OK`及`Linux`，stderr为空；设备结果JSON从TaskRun Output文件经原生下载API读取，而不是把Flow成功直接当设备成功。完整非敏感证据：`docs/qa/flows/stage1/ssh-execution.json`。
- 验收结束已删除fixture SecretStore记录、停止并移除测试目标、清除Kestra临时Secret环境值；原测试Flow/脚本/Execution保留追溯，但不留下可用测试私钥。Docker Runner接入、镜像和可重跑脚本保留。只重建Kestra本容器，不删除卷，不重建其他服务。
- Socket是当前开发环境原生Docker Runner接入，**不代表生产隔离验收**；当前单目标命令及Python结果生成已执行，不冒称Ansible、任意语言或批量规模已验证。

### 13.4 阶段一交付界线 / §11–§14约束核对

阶段一已完成候选差异审核、最小接入补齐和真实安全SSH路径。**没有开发阶段二页面，没有将46个候选操作冒称为HTTP实现，也没有宣布最终§12整体验收通过。** 新工作台具名handler、脚本/Canvas往返、四种AI交互及完整介质能力，按阶段二的实际消费者逐项实施；其前端/API整体闭环留到阶段三。

- §11：未新增Agent、SSH Bridge、Worker、状态机、日志回传、Secret Manager、Script Repository、队列或无消费者业务API；真正必要的私钥保护、Host Key、项目授权和不确定下发不盲重试保留。
- §12：本轮仅完成其中阶段一可做的Runner/SSH/固定脚本/TaskRun/Logs/Outputs真实验收。Script Editor、Execution Center、AI用户Diff确认、浏览器验收尚未开发，不用Mock/编译替代。
- §13：当前主工程、同一工作区，未创建Worktree，未修改冻结Topology/CMDB及用户既有改动；只测影响的Flows代码和契约。完成后停在阶段一，等待用户确认。
- §14：核对官方Docker/Script Runner、SSH插件、REST API和OSS Secrets文档；字段以本地2.0.7公开OpenAPI及已装插件Schema为准，不照搬最新版字段。

## 14. V2.4 stage two — Keel-owned React workbench (2026-11-14)

This section supersedes the source-customized Vue **frontend** baseline in earlier sections. Task authority is `KEEL-FLOWS-Kestra.md` §§1–9, §10 stage two and §§11–14. Existing Go Adapter, IAM/project context, AI Gateway, SecretStore and Auto Jobs are reused. Kestra remains the definition and execution authority. No Fabric/Provision consumer business, worker, agent, SSH bridge, scheduler, secret store or script repository was introduced.

### 14.1 Design → implementation → consumer mapping

| Taskbook | Keel page/interaction | Formal API / data |
|---|---|---|
| §5.1–5.3 script-first | Studio task outline → local Monaco Shell/Python editor → plugin configuration; local draft and keyboard editor behavior | source/revisions, installed plugins and plugin schema, native Namespace Files |
| §5.4 Canvas / AST | React Flow compound task graph with ELK; select task, add child, reorder sequence; complex task YAML remains available | native graph projection; YAML AST patches preserve unrelated fields/expressions; positions never become execution dependencies |
| §5.5 lifecycle | native validate, explicit Monaco Diff, save Revision, historical Diff/restore-to-draft, explicit server conflict comparison | flow/source/validate/revisions/dependencies; If-Match bound to namespace/id/revision; create same content is idempotent |
| §6 execution | native-state list, graph/timeline, exact TaskRun selection, attempt/level logs, inputs/outputs/files, per-target result.json | native execution/taskRuns/logs/output queries; explicit selected-task file inventory; opaque signed file references |
| §7 Copilot | expandable Ask/Edit/Plan/Fix, selected-task schema and authorized execution/log context, Diff, explicit apply-to-draft | existing `/flows/assistant` + `flows.authoring` Gateway; candidate only; no Secret resolution, automatic save or run |
| §8 fixed files | project Namespace File directory/version preview/upload/edit/download; select fixed script and bind FILE input | native file bytes/revisions; SHA256/source metadata in 00052 references only; `keel.script.<inputId>` native labels pin signed references |
| §9 API / §§11–14 controls | all new pages use generated Keel client, shared project routing/RBAC/UI, server-held Kestra credentials | formal Flows OpenAPI 2.0.0; proposal now references implemented paths, retains future operations as draft |

New routes are `/projects/:projectId/flows/studio[/<flowId>]`, `/flows/runs[/<executionId>]`, `/flows/library` under that project. Existing Jobs/business-execution pages remain. Old workbench links redirect to the new routes. The Vue host source remains historical, but its React mount and CSS have been removed. Definition mutation through the legacy native proxy is explicitly rejected after cutover; validation/read compatibility and Auto Jobs remain. Rebuild the pinned **resource-only** catalog with `scripts/build-flows-resources.sh`.

### 14.2 Query and runtime boundaries

Lists use bounded native pagination; opaque cursors bind project, operation, filters and window. They do **not** promise a transactional snapshot of a mutating engine search. Installed plugin metadata is cached separately from project data. Related requests for one authorized Execution share a three-second, size-bounded native snapshot with singleflight; permission checks still precede lookup. Logs/task pages are requested independently. Active UI queries refresh locally; no entire-project polling or full graph preload.

Dispatch receipts in migration 00051 record request identity and whether the engine launch/action result is known. They do not maintain an alternative execution lifecycle. Same-key retries reuse the receipt; ambiguous network outcomes are not blindly re-dispatched. Actual execution/TaskRun state is always read from Kestra. Flow success is not engineering acceptance success. Native graph IDs, cluster parents and TaskRun IDs are retained; selected parallel instances are not collapsed into a fabricated task identity.

### 14.3 Actual evidence and remaining boundary

Evidence is retained in `docs/qa/flows/stage2/`. Real API proof Flow `keel_studio_083132` was created/edited, rejects stale Revision writes, preserves exact old source and executes via the installed Docker runner. Compound graph projection returned seven nodes and one native cluster. Same-key launch returns the same engine execution. Fixed Namespace File revision, checksum/source, and native TaskRun artifacts were read successfully. Browser proof covers the catalog, script editor, Canvas, file library, real execution/logs and the stage-one SSH per-target result in the **new** React pages. The browser edit → Diff → save → execution path ran marker `KEEL_REACT_UI_SAVED_EXECUTED`; AI returned a proposal that was reviewed as Diff and applied to an unsaved draft. See evidence JSON for exact execution IDs and screenshot dimensions.

Stage-one SSH execution is reused as runtime-result evidence; stage two does not re-create its temporary keys/target. Focused Go/AST tests, contract/client drift checks, TypeScript/lint/build and actual browser checks are recorded in HANDOFF. This is not the stage-three complete permission/production scale matrix.

Explicit remaining limits: existing small-script/tool Namespace Files are usable; no independent Media Library exists, and large OS/firmware S3 streaming/authorized download is not delivered here. File upload is currently bounded JSON/base64 (64 MiB request), not a large-media pipeline. Unsupported plugin structures stay in YAML mode; this is not an IDE/toolchain for every language or a complete Kestra visual designer. Docker socket development exposure, OSS Secret ACL limits and production-scale SLO remain the previously recorded boundaries. No claim of stage-three completion is made.

## 15. V2.4 stage three — real execution acceptance and current API baseline (2026-11-14)

Current formal Flows HTTP contract is **2.1.0**. This is an additive revision of stage two: execution search accepts `parent_execution_id`, and summaries expose native parent/parent-TaskRun and iteration value/index. The new consumer is the Execution Center's paginated Loop/Subflow child-execution section, with stable links back to the parent and into each child's TaskRun/results. No new endpoint family, executor, scheduler, state machine or database migration was required. Prior stage summaries and the draft proposal do not supersede this baseline.

### Actual runtime corrections

- Kestra 2.0.7 `execution/{id}/flow` returns a structural definition without YAML source. Execution Source now reads `source=true` using the authorized Execution's exact Flow ID and Flow Revision. It never substitutes latest, reconstructed YAML or a later edited source.
- TaskRuns, logs, outputs and files include the observed native state in their React Query keys. The terminal transition fetches their final data once rather than leaving a last-running/empty result cached after polling stops. Normal active polling remains local to the visible execution.
- The actually installed loop plugin is `io.kestra.plugin.core.flow.Loop`, with `item.value`; the old `ForEach` shortcut and task initialization were incorrect for this pinned runtime. Studio and AST initialization now use the installed type/schema. Loop iterations are native child executions, not fabricated sibling TaskRuns.
- Child search validates the parent in the authorized project, then sends native `parentId` plus `kind IN NORMAL,LOOP`. The runtime otherwise defaults to NORMAL and omits Loop iterations. Pagination/counts come from that server-side search, not a full project scan. Scope/cursor continue binding project, parent, filters and page window. Ordinary script details do not make this request when their graph has no Loop/Subflow task.

### Taskbook §12 acceptance evidence

Evidence: `docs/qa/flows/stage3/`. Dedicated non-production project: `flows-final-21f39798` (`e17c492b-7bfb-4448-a5f9-2c1d9d4a1ecc`). Test Flow/file/execution history remains available. Temporary IAM sessions, read-only fixture role/user, SSH keys, SecretStore fixture rows and SSH target containers are cleaned after acceptance.

| Taskbook clauses | Actual consumer and evidence |
|---|---|
| §12.1–7 | Keel editor/AI-confirmed script change → explicit Diff/save r3 → Keel Run → native Docker Task Runner → strict Known Hosts SSH. `browser.json`, `ai-reviewed-1920.png`, `ssh-execution-1920.png`. Fixed script r1 still executes after a newer file revision is uploaded; original Flow r1 still executes after r2 is saved (`workbench-api.json`). |
| §12.8–10 | Native Execution/TaskRun/log/output/file reads; actual result.json, stdout and stderr. Native Loop with two isolated SSH hosts, distinct child Execution/TaskRun IDs and per-target exit code 0 (`batch.json`). Parent/child page and target drill-down use the same formal API, not a Keel worker or telemetry callback. |
| §12.11 | Real configured Provider explains/proposes selected script modification; Diff preview and explicit apply-to-draft do not save. User validates, reviews save Diff and launches separately. Saved r3 executes successfully; no automatic production action (`browser.json`). |
| §12.12 / §10 stage three | Formal request/response Schema checks, generated Go client live reads, actual TypeScript frontend, matching generated bundles; owner/read-only permissions, foreign project/file rejection, CSRF, cursor scope, same-key submission/replay, fixed version reads. Auto Jobs checks both existing domain-specific schemas without implementing Fabric/Provision business (`auto-jobs.json`, `validation.json`). |

Reproducible opt-in checks: `scripts/check-flows-generated.sh` validates/generates only Flows and actual aggregate clients, without unrelated CMDB/sqlc regeneration. `tests/flows/workbench_e2e.py`, `workbench_browser.cjs`, and `batch_e2e.py` use explicitly supplied project sessions. `scripts/check-flows-ssh-anchor.sh` prepares/cleans the existing isolated runtime fixture (`KEEL_FLOWS_WORKBENCH_ACCEPTANCE=1` for workbench, `batch` for two hosts). `tests/flows/kestra_e2e.py` now creates/edits diagnostic definitions through the formal workbench API because legacy native definition writes were intentionally retired. Run these against a dedicated acceptance project, never against production bindings.

This completes the requested Flows authoring/execution/API acceptance boundary. Fabric/Provision consumers remain in their own future tasks. The previously disclosed large OS/firmware Media Library streaming gap, OSS Secret ACL/production Docker isolation and production-scale SLO remain limits, not silently claimed deliverables. No separate media system or future business interface was added to conceal those limits. Pinned historical templates still require native validation before save; they are not guaranteed compatible merely by appearing in the local catalog.

## 16. Authoring fixes and contextual Copilot (2026-11-14)

User scope: resolve the four reviewed authoring/file issues and improve the current AI interaction using the pinned Kestra AI UI as a reference. This does not authorize the other Execution Center/Jobs redesign suggestions. Design authority remains `KEEL-FLOWS-Kestra.md` §§5/7/8/11–14 plus global Design System and Component Stack.

- **Execution intent (§5.5):** modified drafts offer “Save & run” (review Diff → native save → confirm the new Revision launch). A separate explicit action runs saved rN, with a notice that draft edits are excluded. New Flow authoring can proceed to the same confirmation after its first save; no URL or model reply automatically submits execution.
- **File integrity (§8):** native Namespace File content is consumed as Blob; download uses that Blob unchanged. UTF-8 text can be edited; binary content gets metadata/download presentation, never a lossy text reconstruction. This does not implement large-media streaming or change the existing upload boundary.
- **Local drafts (§5.3):** file editing drafts are isolated by account/project and file/revision. Switching files, versions or pages retains drafts; reload restores the latest one and exposes a small draft list. Saving/discarding only removes the intended local draft. Read-only file pickers reference saved native revisions and do not read or overwrite editable drafts. Storage failure is visible and does not block editing. Browser-session drafts are not another file repository or a new server Revision.
- **Script type mapping (§5.3–5.4):** verified Shell Commands uses `commands`; Shell Script/Python Script use `script` with the correct language/file wrapper. Unsupported script languages use YAML mode; they cannot accidentally receive a `commands` field just because their package name contains `scripts`.
- **Copilot (§7):** reference is original `49b62a2c820d37e98a1c7b63aa35fd83f960d4ec:ui/src/components/ai/copilot/` (`CopilotChat`, `CopilotComposer`, `CopilotContextChip`, `CopilotArtefactDraft`, `ProposedActionCard`), not the locally patched Vue host. Keel implements a transcript, task/whole-Flow context chips, authorized execution context selection, Ask/Edit/Plan/Fix, quick starting prompts, bottom composer, stop request, new conversation, expand/collapse, Markdown/code copy, and distinct proposal cards with native validation, Diff, explicit apply and local undo. Prior turns and proposals remain visible on panel reopening in that browser session. A proposal captures its original source and task path; changing selection cannot redirect it to another task. Changed editor content is shown as stale for that proposal, preserving newer edits.
- **Formal API 2.2.0:** additive `FlowAssistantRequest.messages` (user/assistant only) is consumed by the conversation UI and passed to the existing Gateway as history. Current editor source remains authoritative. The server includes actual Execution ID/Flow Revision with authorized logs; script suggestions are checked against a validation copy of their actual task/field, not falsely labelled validated or saved. The browser still applies an original-source AST patch, not Go-reserialized YAML. No conversation database, provider selector/configuration, arbitrary tool execution or second Agent was added.

Actual evidence: `docs/qa/flows/authoring-fixes/`. One safe Docker echo execution proves saved r2 is run; original-version launch is explicitly distinguished. Downloaded 4096-byte binary fixture matches byte-for-byte; modified text survives file switching and refresh. Two real AI turns prove history reaches the model, the follow-up candidate is natively valid, Diff/apply/undo work and neither save nor launch occurs automatically. 1440×900 and 1920×1080 screenshots cover drafts/binary and Copilot start/transcript/Diff. Existing opt-in workbench browser selectors were adjusted for the new mode tabs/proposal card; unmodified SSH/domain scenarios were not rerun. `tests/flows/authoring_fixes.cjs` reproduces this targeted path with an explicit non-production project session; it creates only safe test files and an echo Flow.
