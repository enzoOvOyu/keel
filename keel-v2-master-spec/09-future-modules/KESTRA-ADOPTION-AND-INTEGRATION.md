# Keel Auto Jobs — Kestra Adoption and Integration Contract

**Decision:** Adopt Kestra as the execution/workflow foundation. Keel does not build its own generic Auto Jobs engine.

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
