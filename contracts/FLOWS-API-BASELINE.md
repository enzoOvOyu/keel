# Flows / Auto Jobs — 已交付 API 接入基线

当前 Flows HTTP 版本见生成的[契约版本总表](README.md#1-正式-http-契约)。Kestra OSS 引擎当前为 **2.0.7**。原 2026-11-14／Flows 2.2.0／`29048a0` 为历史接入锚点，直接脚本批次的 Flows 2.8.0 增量见 §11。

## 1. 权威与生成产物

| 内容 | 唯一入口 |
|---|---|
| 正式 Flows OpenAPI 3.1 | [openapi/flows.yaml](openapi/flows.yaml) |
| 平台聚合 API | [openapi/openapi.yaml](openapi/openapi.yaml)，请求前缀 `/api/v1` |
| 可执行打包契约 | [flows.json](../packages/contracts/flows.json)、[openapi.json](../packages/contracts/openapi.json) |
| Go Client | [flowsclient/generated.go](../services/api/internal/flowsclient/generated.go)，`ClientWithResponses` |
| Go 服务端生成类型 | [httpapi/generated.go](../services/api/internal/platform/httpapi/generated.go) |
| TypeScript 类型 / 共用请求基础 | [schema.d.ts](../packages/api-client/src/schema.d.ts)、[api-client](../packages/api-client/src) |
| 领域与边界 | [Kestra 集成规范](../keel-v2-master-spec/09-future-modules/KESTRA-ADOPTION-AND-INTEGRATION.md) §14–16；当前交接见根目录 HANDOFF |
| 未实施候选 | [proposals/flows-workbench.yaml](openapi/proposals/flows-workbench.yaml)，`proposal-not-runtime`，不作为可调用能力 |

字段、必填、枚举、参数、响应码以正式 YAML 为准。不得手改生成文件，不得把旧候选/原生通配代理当成新模块接入契约。本文表格是当前正式 OpenAPI 的操作索引，不单独维护另一套请求/响应定义。

## 2. 共同上下文与调用边界

- 用户层级：账号 → `/projects/:projectId/flows/...`。沿共用项目适配器携带会话及 `X-Project-ID`，必要时携带 `X-Deployment-ID`；项目由服务端校验，不要求租户选择、不切换登录会话。
- Namespace 由服务端映射为 `keel.p<project UUID去连字符>`，调用方不自行传入或选择其他 Namespace。Kestra 凭据只在 Go Adapter 服务端使用。
- `flows.read` 读取工作台/目录；`flows.manage` 保存定义/文件/绑定；`autojobs.execution.launch` 启动执行；`autojobs.execution.read` 读取业务执行；`autojobs.execution.manage` 执行操作/取消。Job 还校验其 `required_permissions`、项目目标及适用 Release。AI ask 使用 `flows.read`，edit/plan/fix 使用 `flows.manage`。
- 集合采用 `items / next_cursor / has_more`。Cursor 当不透明值沿原查询继续；切换项目/筛选/limit 后重新起查。工作台将原生页窗口适配为 cursor，**不是不可变历史 Snapshot**。
- 400 输入/范围错误，401 未登录，403 无权限，404 对象不存在，409 并发或幂等冲突，422 输入/原生校验或能力不支持，503 引擎/依赖不可用；错误体及各操作的确切响应以 YAML 为准。保持真实错误，不把失败变成成功。

## 3. Fabric / Provision 使用 Auto Jobs

两个模块共享调用结构，各自使用独立 Input/Output JSON Schema。业务服务经 Keel Flows/Adapter 调用，不直连 Kestra，不使用手工执行 API 冒充业务任务。

1. 调用 `listAutoJobDefinitions`（按 `domain=fabric|provision`），读取 `task_key`、版本化 Input/Output Schema、目标类型、权限和 capability。
2. 管理员/Flows 任务入口先建立项目内 Flow Binding：`saveFlowBinding`，写入 `task_key / flow_id / flow_revision`。初建 `If-Match: "0"`，修改携带已有 `binding_revision`；Flow 必须有 JSON input `keel_request`。
3. `launchAutoJob` 传稳定 CMDB `target_assets`、`request_id`、`task_key`、`input_schema_version`、`parameters`，可选 `dry_run / source_release_id / config_artifact_id`。项目、操作人和 Namespace 由服务端补入，不增加客户端租户参数。
4. 同一逻辑提交复用 `Idempotency-Key` 和完全相同请求；同项目同键异载荷返回409。响应是 **HTTP 200 的 KeelExecution**，不等于业务已完成。执行固定绑定时的 `flow_revision + binding_revision`，不追随 latest。
5. 保存 `keel_execution_id`（UUID），用详情读取同步状态/outputs，用日志接口分页。`kestra_execution_id`（原生字符串）是独立运行标识，不互换。列表是轻摘要，详细输出按需读取。
6. 成功后 `result_valid` 表示输出符合注册 Schema；`business_status` 当前固定 `not_evaluated`。业务后置校验、CMDB Observation/证据写回和验收由 Fabric/Provision 自己负责，Flow SUCCESS 不表示 Network Ready / Installation Complete。
7. 根据 capability 与当前状态调用取消；当前 API 不承诺通用 rollback/retry。提交状态 unknown 时查询既有业务执行以核对引擎结果，不换新幂等键盲目重发。

当前正式注册的两个任务是 **Adapter 验收任务**，不是 Fabric/Provision 业务流程：

| task_key | input_schema_version | parameters | output_schema_version |
|---|---|---|---|
| `fabric.adapter_check.v1` | `fabric.adapter-check.input.v1` | `{"message":"..."}` | `fabric.adapter-check.output.v1` |
| `provision.adapter_check.v1` | `provision.adapter-check.input.v1` | `{"note":"..."}` | `provision.adapter-check.output.v1` |

实际 Schema 从 definitions 读取；两者当前不需资产目标，可传空数组。后续业务任务由其领域定义并注册，再绑定真实 Flow，不能把这些测试 task_key 当作实施能力。当前没有配置 Artifact 生产者；提交非空 `config_artifact_id` 会返回 `ARTIFACT_PRODUCER_UNAVAILABLE`，不能因字段存在就宣称 Artifact 链路完成。Release 引用通过现有校验入口验证，生产者的业务交付不属于 Flows 完成范围。

最小业务调用示例（仅 Adapter 检查，要求项目内已完成 binding）：

```http
POST /api/v1/auto-jobs/executions
X-Project-ID: <authorized-project-uuid>
Idempotency-Key: <stable-key-for-this-submission>
Content-Type: application/json
Cookie: <existing-authenticated-session>

{
  "request_id": "11111111-1111-4111-8111-111111111111",
  "task_key": "fabric.adapter_check.v1",
  "input_schema_version": "fabric.adapter-check.input.v1",
  "target_assets": [],
  "parameters": {"message": "adapter integration check"},
  "dry_run": true
}
```

## 4. 工作台与 AI 的接入语义

- Studio 使用 `source → validate/graph → 显式Diff → save`。更新/删除遵循该操作的 `If-Match`；冲突不覆盖用户编辑。原文和未知插件字段通过 YAML AST 局部修改保留；图是投影，不是第二份 Flow 定义。
- 手工执行使用 `launchWorkbenchExecution`，显式 `flow_revision`，`Idempotency-Key`；返回 **HTTP 202 的 WorkbenchLaunchReceipt**。以 `request_id` 读取 launch 回执，再以原生 `execution_id` 查询执行，不能把 request_id 当 Execution ID。unknown 保留并查询原回执，不能直接宣称失败或另发一份。
- 手工运行与 Auto Jobs 是两条不同入口：前者没有业务 task_key/KeelExecution 时不伪造业务映射；后者必须使用§3的业务接口。执行 Source 固定读取该执行的 Flow Revision；Loop/Subflow 子执行通过 `parent_execution_id` 分页，不扫描全项目。
- 执行动作当前是 kill/pause/resume/restart/replay；由实际 capability 和原生状态决定是否可用，restart/replay 显式传目标 Flow Revision。`schedule_at` 非空当前返回 `USE_FLOW_TRIGGER`，定时通过 Flow Trigger，不虚报已支持手工延时提交。
- Namespace 文件引用由服务端签发，保留 path/revision/SHA256/source；绑定 FILE input 或 `keel.script.<inputId>` 时使用固定引用，启动不偷偷改用文件 latest。二进制下载消费 Blob/原始 bytes，不转文本；当前上传请求64MiB、原始内容约48MiB，尚非大介质流式分发能力。
- `assistFlowAuthoring` 复用 `flows.authoring` AI Gateway：`prompt/source` 必填，支持 `mode`、`task_path`、实际 `execution_id/task_run_id` 与可选 `messages`（user/assistant）。返回解释和候选，native validation 不是保存/执行。前端显示会话/上下文/建议卡/Diff，用户明确应用到草稿、保存及运行。
- 文件草稿和 AI 对话按账号/项目/Flow 隔离在浏览器 session storage；不是服务端版本仓库或持久聊天服务。AI 不可用不阻断手工编辑/执行。
- `/flows/native/{project_id}/{native_path}` 五个方法只保留旧兼容代理；新 React 工作台和后续业务模块不经此入口。定义写入已返回 `FLOW_STUDIO_REQUIRED`，不能绕过版本检查；不挂载旧 Vue UI。

## 5. 全量正式操作索引

所有路径相对 `/api/v1`。请求和响应 `$ref` 均指向 [flows.yaml](openapi/flows.yaml) 的 `components/schemas`；查询/header/path 参数详见该 operation。`—` 代表无 body；原始文件/文本响应按实际 Content-Type 消费。

### 5.1 业务 Auto Jobs 与绑定

| 方法与路径 | operationId | 请求体 | 成功响应 |
|---|---|---|---|
| `GET /flows/context` | `getFlowsContext` | — | 200 FlowsContext |
| `GET /auto-jobs/definitions` | `listAutoJobDefinitions` | — | 200 AutoJobPage |
| `GET /flows/bindings` | `listFlowBindings` | — | 200 FlowBindingPage |
| `PUT /flows/bindings` | `saveFlowBinding` | FlowBindingWrite | 200 FlowBinding |
| `POST /auto-jobs/executions` | `launchAutoJob` | AutoJobLaunch | 200 KeelExecution |
| `GET /auto-jobs/executions` | `listKeelExecutions` | — | 200 KeelExecutionPage |
| `GET /auto-jobs/executions/{execution_id}` | `getKeelExecution` | — | 200 KeelExecution |
| `GET /auto-jobs/executions/{execution_id}/logs` | `listKeelExecutionLogs` | — | 200 FlowLogPage |
| `POST /auto-jobs/executions/{execution_id}/cancel` | `cancelKeelExecution` | — | 200 KeelExecution |

### 5.2 自研工作台

| 方法与路径 | operationId | 请求体 | 成功响应 |
|---|---|---|---|
| `GET /flows/workbench/context` | `getFlowWorkbenchContext` | — | 200 WorkbenchWorkbenchContext |
| `GET /flows/workbench/flows` | `listWorkbenchFlows` | — | 200 WorkbenchFlowPage |
| `POST /flows/workbench/flows` | `createWorkbenchFlow` | WorkbenchSourceWrite | 201 WorkbenchSourceDocument |
| `GET /flows/workbench/flows/{flow_id}` | `getWorkbenchFlow` | — | 200 WorkbenchFlowSummary |
| `PUT /flows/workbench/flows/{flow_id}` | `updateWorkbenchFlow` | WorkbenchSourceWrite | 200 WorkbenchSourceDocument |
| `DELETE /flows/workbench/flows/{flow_id}` | `deleteWorkbenchFlow` | — | 204 |
| `GET /flows/workbench/flows/{flow_id}/source` | `getWorkbenchFlowSource` | — | 200 WorkbenchSourceDocument |
| `GET /flows/workbench/flows/{flow_id}/revisions` | `listWorkbenchFlowRevisions` | — | 200 WorkbenchRevisionPage |
| `POST /flows/workbench/validate` | `validateWorkbenchSource` | WorkbenchSourceWrite | 200 WorkbenchValidation |
| `POST /flows/workbench/graph` | `getWorkbenchDraftGraph` | WorkbenchSourceWrite | 200 WorkbenchGraph |
| `GET /flows/workbench/flows/{flow_id}/export` | `exportWorkbenchFlow` | — | 200 binary |
| `GET /flows/workbench/plugins` | `listWorkbenchPlugins` | — | 200 WorkbenchPluginPage |
| `GET /flows/workbench/plugins/{plugin_type}` | `getWorkbenchPlugin` | — | 200 WorkbenchPluginDetail |
| `GET /flows/workbench/blueprints` | `listWorkbenchBlueprints` | — | 200 WorkbenchBlueprintPage |
| `GET /flows/workbench/blueprints/{blueprint_id}` | `getWorkbenchBlueprint` | — | 200 WorkbenchBlueprintDetail |
| `GET /flows/workbench/executions` | `listWorkbenchExecutions` | — | 200 WorkbenchExecutionPage |
| `POST /flows/workbench/executions` | `launchWorkbenchExecution` | WorkbenchExecutionLaunch | 202 WorkbenchLaunchReceipt |
| `GET /flows/workbench/launches/{request_id}` | `getWorkbenchLaunch` | — | 200 WorkbenchLaunchReceipt |
| `GET /flows/workbench/executions/{execution_id}` | `getWorkbenchExecution` | — | 200 WorkbenchExecutionDetail |
| `GET /flows/workbench/executions/{execution_id}/source` | `getWorkbenchExecutionSource` | — | 200 WorkbenchSourceDocument |
| `GET /flows/workbench/executions/{execution_id}/graph` | `getWorkbenchExecutionGraph` | — | 200 WorkbenchGraph |
| `GET /flows/workbench/executions/{execution_id}/task-runs` | `listWorkbenchTaskRuns` | — | 200 WorkbenchTaskRunPage |
| `POST /flows/workbench/executions/{execution_id}/actions` | `applyWorkbenchExecutionAction` | WorkbenchExecutionAction | 202 WorkbenchActionReceipt |
| `GET /flows/workbench/executions/{execution_id}/logs` | `listWorkbenchLogs` | — | 200 WorkbenchLogPage |
| `GET /flows/workbench/executions/{execution_id}/logs/download` | `downloadWorkbenchLogs` | — | 200 binary |
| `GET /flows/workbench/executions/{execution_id}/outputs` | `listWorkbenchOutputs` | — | 200 WorkbenchOutputPage |
| `GET /flows/workbench/executions/{execution_id}/files` | `listWorkbenchExecutionFiles` | — | 200 WorkbenchFilePage |
| `GET /flows/workbench/executions/{execution_id}/file` | `downloadWorkbenchExecutionFile` | — | 200 binary |
| `GET /flows/workbench/namespace-files` | `listWorkbenchNamespaceFiles` | — | 200 WorkbenchNamespaceFilePage |
| `PUT /flows/workbench/namespace-files` | `putWorkbenchNamespaceFile` | WorkbenchFileWrite | 200 WorkbenchNamespaceFile |
| `GET /flows/workbench/namespace-files/content` | `getWorkbenchNamespaceFile` | — | 200 binary |
| `DELETE /flows/workbench/namespace-files/content` | `deleteWorkbenchNamespaceFile` | — | 204 |
| `GET /flows/workbench/namespace-files/revisions` | `listWorkbenchNamespaceFileRevisions` | — | 200 WorkbenchNamespaceFileRevisionPage |
| `GET /flows/workbench/flows/{flow_id}/dependencies` | `getWorkbenchFlowDependencies` | — | 200 WorkbenchFlowDependencies |

### 5.3 AI 与历史兼容代理

| 方法与路径 | operationId | 请求体 | 成功响应 |
|---|---|---|---|
| `GET /flows/native/{project_id}/{native_path}` | `nativeFlowsGet` | — | 200 inline, string; 204 |
| `POST /flows/native/{project_id}/{native_path}` | `nativeFlowsPost` | inline, string | 200 inline, string; 204 |
| `PUT /flows/native/{project_id}/{native_path}` | `nativeFlowsPut` | inline, string | 200 inline, string; 204 |
| `PATCH /flows/native/{project_id}/{native_path}` | `nativeFlowsPatch` | inline, string | 200 inline, string; 204 |
| `DELETE /flows/native/{project_id}/{native_path}` | `nativeFlowsDelete` | inline, string | 200 inline, string; 204 |
| `POST /flows/assistant` | `assistFlowAuthoring` | FlowAssistantRequest | 200 FlowAssistantResponse |

## 6. 已验证基线与剩余边界

- 实现：`services/api/internal/flows/`；React 消费者：`apps/web/src/features/flows/`。原生 Kestra 提供 Flow/TaskRun/日志/文件/执行状态，Keel 只保留绑定、执行映射/提交回执、文件来源元数据等必要记录，不另建引擎、DAG、Worker、Secret Manager。
- 已通过真实 SSH 固定脚本/固定版本、双目标 Loop 子执行及结果隔离、Auto Jobs 两领域 Schema/幂等/固定绑定、项目与权限、React 浏览器、AI 候选到人工执行验收；见 [stage3](../docs/qa/flows/stage3/)。
- 四项 authoring 修复与两轮真实 AI 会话、Diff/应用/撤销证据：[authoring-fixes](../docs/qa/flows/authoring-fixes/)。不将测试项目或测试 Flow ID 写死为业务依赖。
- 尚未交付：Fabric/Provision 业务任务/领域验收和 Artifact 生产者；proposal 中独立候选的导入/高级触发器/Backfill/KV/Metrics 等；生产并发/大介质流式传输 SLO。依赖图 `revision_bound=false` 的结果不能用作固定历史依赖证明。构建的 Monaco/ELK 大分包及 Library 静态/动态引用提示保留。
- 变更正式 HTTP 时在原 `flows.yaml` 兼容版本化，生成并使用 Go/TS，执行 `bash scripts/check-flows-generated.sh`。本次仅文档收口，沿用已通过的运行时证据，不重跑 SSH/浏览器/生成器。

## 7. 2.4.0：显式镜像与本地容器试运行

| 新增方法与路径（前缀/api/v1） | operationId | 权限/结果 |
|---|---|---|
| `GET /flows/workbench/execution-environments` | `listWorkbenchExecutionEnvironments` | flows.read；200 已验证环境目录、镜像固定ID、工具和能力限制 |
| `POST /flows/workbench/script-trials` | `createWorkbenchScriptTrial` | flows.manage + autojobs.execution.launch；项目授权、CSRF、幂等；202 原WorkbenchLaunchReceipt |

请求为草稿source、task_id、environment_id、inputs、environment_variables、files；客户端不能指定任意试运行镜像/挂载/Runner。服务端选固定已验证镜像和必要entry_point，将单个Shell/Python脚本包装为项目namespace内独立Kestra Flow，原流程、版本、触发器和锚点机执行均不改变。普通Flow目录在原生分页前排除keel_script_trial标签的内部定义。无新增数据库迁移、执行引擎或权限代码。

既有执行详情/task-runs/outputs/file/actions/launches接口复用；Kestra2任务文件必须以task_run_id及path=outputFiles读取，不能把Flow outputs误当Task outputs。实际脚本退出码在`.keel_result.json`与原生输出变量中；包装任务成功只表示结果收集完成，UI对比真实退出码与显式预期值。stdout/stderr和用户声明outputFiles均从Kestra存储读取，不复制到Keel数据库。

试运行不继承beforeCommands、原Runner、宿主挂载、namespace文件或设备凭据。SECRET/FILE及前序任务/Loop/运行上下文需要显式本地测试输入，不能伪造。默认断网、非privileged、1CPU/1GB、PT2M。Ubuntu基础工具和原生NVUE容器支持已实测命令；NVUE不是完整VX，不宣称ASIC/端口/转发验证。镜像构建与能力边界见`infra/dev/flows-runtime/README.md`。

同键同载荷复用持久回执，同键异载荷409；可能接受但响应丢失时沿已持久化request_id标签、项目namespace及精确flow_id核对，不盲目重发。状态/结果暂不可读保留真实错误。内部测试定义与执行保留于Kestra，可按既有保留策略清理。

本次同步原OpenAPI、聚合引用、Go Client/服务端类型及TypeScript类型；实际浏览器通过生成TS客户端调用新API，Python验收对真实响应逐项执行OpenAPI Schema校验。验收证据见`docs/qa/flows/container-dry-run/`，独立预览5188/8087不合入或重启当前业务服务。

### 当前环境合入（2026-11-17）

用户已授权合入主工作区。合并保留当前Fabric HTTP0.13.0，原Flows契约2.4.0与当前聚合OpenAPI共同生成Go/TypeScript，不覆盖其他模块新字段；没有新增HTTP路径、权限或迁移超出本节两个接口。5174/8082使用同一正式契约，当前环境的真实浏览器/API验收独立存放于`docs/qa/flows/container-dry-run/current-environment/`。上方“独立预览不合入”仅描述先前开发阶段。

## 8. 2.5.0：执行中心按下发范围和时间组织

本次用户授权在独立worktree整改执行中心，以任务范围、提交/执行时间和实际返回结果为主视图；图/TaskRun/日志/文件等现有能力保留按需查看。

- 原GET `/flows/workbench/executions`及GET详情的`WorkbenchExecutionSummary`增加**可选**`dispatch: WorkbenchDispatchMetadata`；没有新增端点或迁移。新增字段为`submitted_at`、`initiated_by`、`initiator_name`、`scope_kind`（assets/flow_inputs/local_container）、可空`target_count`，以及业务作业的task_key/job_name/module。时间是Keel原持久记录的提交时间，不是设备收到命令的时间；发起人名称是当前IAM名称，身份以稳定ID为准。
- 当前原生分页完成后，一次批量读取同项目Keel提交记录，精确匹配Kestra ID、Flow ID及提交时Revision。普通提交还匹配真实request标签，操作回执不能冒充原始下发。业务信息额外要求`autojobs.execution.read`；没有该权限、没有精确记录或只有原生触发器执行时，不猜造提交信息。Context权限集合增加既有的该权限供页面控制读取，不新增权限代码。
- assets的target_count是原始提交目标资产ID去重后的数量。列表只补摘要；详情沿**既有**GET `/auto-jobs/executions/{execution_id}`读取原请求中的完整稳定目标引用，并分页展示；不解析脚本推断范围，不把TaskRun/Loop条数当设备数，不读CMDB私表或复制设备事实。资产详情沿原项目路由链接，未知名称/IP/锚点/逐设备时间不补造。
- 已有started_after/started_before现开放为页面时间筛选，验证RFC3339及上下限。修复Kestra2.0.7适配：其工具层会把两个startDate操作数重写为同一边界，因此采用原生startDate下界/endDate上界，并显式dateFilter=START_DATE；公共语义仍是**开始时间区间**，不是结束时间筛选，不在浏览器或分页后过滤。已实测开始时间命中但结束晚于上界的真实记录仍返回。源码依据为当前部署v2.0.7的QueryFilterUtils及AbstractJdbcExecutionRepository。
- 本地容器试运行独立标识，原始脚本退出码沿现有结果文件读取；列表明确显示引擎状态。引擎SUCCESS不等于脚本或目标设备成功。逐设备结果仅按唯一、准确的target_id匹配原始提交引用；没有回报或重复不明时显示未知，不补齐成功、不计算伪造的整体设备进度。
- Go Client、服务端类型、聚合JSON及TypeScript沿原工具链生成。权威验收与截图为`docs/qa/flows/execution-center/`。不声明当前字段已经覆盖执行锚点、计划下发时间、设备实际接收/开始/结束时间；这些仍需具体生产者提供正式事实。

### 2.5.0 当前环境合入（2026-11-17）

用户明确授权从独立分支合入主环境5174/8082。保持当前Fabric0.14.0及其他模块正式契约，按合并后的原OpenAPI重新生成聚合Go/TS；本次无新增接口或迁移超出§8。此前worktree-only表述仅描述开发阶段，当前运行验收见`docs/qa/flows/execution-center/current-environment/`。

## 9. 执行生命周期与原生日志交互（2026-11-17，2.6.0）

- 原 Execution Detail 增加可选 `histories`，来自 Kestra Execution.state.histories，不按任务状态推测生命周期。
- 原日志分页与下载统一支持 `task_run_id / attempt / q / level / min_level`；level 为精确匹配，min_level 为最低级别，两者互斥。attempt 使用原生零基编号。LOOP 日志显式传递执行 kind，避免默认 NORMAL 丢失循环日志。
- 新增 `GET /flows/workbench/executions/{execution_id}/logs/follow`，沿现有项目及 flows.read 授权，以 text/event-stream 返回正规 WorkbenchLogEntry；不暴露原生租户、Namespace 或凭据。前端切换筛选、项目、执行或退出页面时取消上游连接；断线明确提示手动重连，不重复自动触发执行。
- 实时显示保留最近1000行，历史按200行分页；完整筛选日志使用原下载接口。没有新增日志数据库、事件平台或工作流引擎。
- 原 actions 接口不变：resume 修正为 Kestra2.0.7要求的 multipart 空表单；明确原生4xx回执为 failed，网络不确定仍为 unknown，不盲目重复。同版本 restart 不传原生可选 revision，仍沿原 Execution 固定版本原地重启，避开本地2.0.7显式 revision 创建新执行却返回旧 ID 的行为。
- 页面默认完整日志区；执行过程展示真实状态变化及任务尝试；执行结果只展示实际输出。删除“范围与时间”页面，列表只保留一个发起时间、所属模块及关键执行信息。旧§8布局说明由本节及本轮用户指令取代。

## 10. 批次执行日志（2026-11-17，2.7.0）

- 新增 `GET /flows/workbench/executions/{execution_id}/batch`：沿现有项目/flows.read授权，将固定提交目标、原生Loop子执行和TaskRun投影为批次明细。整批total/completed/success/failed/running/pending/cancelled/warning/unknown先于目标分页；分页cursor沿原规则绑定项目、路径、筛选及limit。
- 完成度包含已结束的失败/取消/警告，不等同成功率；等待和未报告不补造为成功。重复设备迭代保持独立记录并声明unit=iteration；无设备Loop时展示真实task单元，不冒充设备清单。
- 已保存的Auto Jobs目标与结果只在原项目、原生执行ID、Flow及固定Revision精确匹配且有autojobs.execution.read时使用，返回结果必须通过注册Job输出Schema。设备失败覆盖行结果但保留native_state；不改变Fabric/Provision业务状态或CMDB。
- Loop子执行继承的state.startDate不是脚本实际开始：开始时间取TaskRun真实RUNNING历史；无RUNNING记录时留空。排队/已提交显示等待执行，具体提交与运行时间在任务展开区保留。
- Kestra2.0.7搜索仅提供轻执行，批次聚合需按200条原生分页读取全部直接Loop，再以最多4并发读取TaskRun快照，复用原3秒缓存；不把分页前20行当全批次。首期未声称万级SLO。命令文本、任务输出和文件仅按所选设备/任务读取；无新日志数据库、迁移、队列或执行引擎。
- 前端默认日志页即批次明细，点击设备就地展开任务时间/尝试、结构化返回、stdout/stderr日志、输出文件。终态前后补读直至原生状态赶上，避免停止轮询时遗留运行中。既有日志SSE/筛选/复制下载接口不变。

## 11. 直接脚本批次与工程任务（2026-11-18，2.8.0）

本节按用户新授权补齐“Fabric/Provision提供脚本与节点，Flows执行并返回进度”的公共能力。§3的注册Job/Flow Binding保留给已接入的业务，不再作为直接脚本执行的前置，也不再对应工程任务首页。

| 方法与路径（相对 /api/v1） | 用途 / 生成类型 |
|---|---|
| POST /flows/script-batches | 直接提交；ScriptBatchSubmit → HTTP202 ScriptBatchSummary |
| GET /flows/script-batches | 当前项目批次历史、名称筛选、cursor分页；ScriptBatchPage |
| GET /flows/script-batches/options | 当前项目的 SSH 执行配置及获授权的部署引用；ScriptBatchOptions |
| POST /flows/script-batches/ssh-profiles | 添加项目 SSH 执行配置；ScriptSSHProfileCreate → HTTP 201 ScriptSSHProfile |
| GET /flows/script-batches/{batch_id} | 批次状态、整批完成度、分页节点结果；ScriptBatchDetail |

- `X-Project-ID`来自既有项目URL/可信Principal，后端检查项目/部署及执行权限；每个asset_id通过CMDB owning ValidateExecutionTargets校验。客户端提交name、script（Shell/Python原文或已签发的固定file_ref，二选一）、targets（稳定asset_id及明确host/username/port）、credential_ref、可选parameters/arguments/concurrency/timeout_seconds/business_ref。精确字段、边界与错误以原OpenAPI为准。
- **无需task_key、Job注册、Flow选择或Binding。** 对外HTTP来源固定flows；同进程Fabric/Provision owning服务调用`SubmitScriptBatch(ctx, actor, "fabric"|"provision", key, generatedRequest)`，来源由服务端确定。Flows统一检查`autojobs.execution.launch`、项目和CMDB目标权限；调用模块自行验证业务对象和本模块操作权限。不存在客户端可伪造的caller_module字段。
- POST沿既有CSRF及Idempotency-Key；同键同载荷返回原batch_id，同键异载荷409。批次UUID是稳定业务入口；execution_id是独立的Kestra原生ID。请求接收不代表脚本执行完成。unknown通过精确项目namespace/managed Flow/revision/request label核对，不自动重复触发。
- 服务端使用内容寻址的原生Loop模板，固定Flow revision1；模板变动产生新ID，不静默升级已有执行。已有同名模板被外部改动时拒绝下发。模板不进入普通流程目录，也不能从Studio修改/删除。原生Docker Runner是SSH执行锚点，脚本通过OpenSSH在目标执行；不把本地容器dry-run当成远端执行。
- 项目权限 `flows.manage` 可添加 SSH 名称、未设置口令的私钥及已核对的 OpenSSH `known_hosts`。凭据在 Keel SecretStore 中按项目加密保存。列表和保存回执只返回引用、名称和镜像摘要。Fabric 和 Provision 按同一 `credential_ref` 选择执行配置。
- 新增项目配置使用 Kestra 原生 `SECRET` 输入。部署需配置稳定的 `kestra.encryption.secret-key`，且 Keel 到 Kestra 的连接应处于受信任的内部网络。执行器用临时 0600 文件和 `StrictHostKeyChecking=yes`。本地部署在 `infra/dev/kestra/.env` 设置 `KESTRA_ENCRYPTION_SECRET_KEY`，在 `.keys/flows-ssh-runtime.env` 设置 `KEEL_FLOWS_SCRIPT_SSH_IMAGE` 和 `KEEL_FLOWS_SCRIPT_SSH_NETWORK`，分别为已安装的固定 runner 镜像 ID 和管理网。这些值按部署配置一次。
- 已配置的 `KEEL_FLOWS_SCRIPT_SSH_PROFILES` 部署引用继续按项目白名单读取，通过 Kestra 的 `secret()` 注入。
- parameters为环境变量，arguments为独立位置参数，经shell安全引用；KEEL_TARGET_ID/KEEL_BATCH_ID系统保留。脚本原文不自动加set-e、不改写命令；Base64传输避免把脚本当Pebble模板解析。固定文件先经已有文件服务校验项目、revision、签名与SHA256，再固定字节执行；后续文件修改不影响批次。
- 仅新增`flows.script_batch`提交元数据表（迁移00078）：与原workbench_command同事务，捕获所属模块、业务引用、脚本hash、目标数量/连接信息；不复制状态/日志数据库、不保存私钥。原生Loop并发/超时仍归Kestra；一个节点失败不阻止其他节点执行。
- GET详情提供归一化runtime执行状态、原生状态及整批total/completed/success/failed/running/pending等计数，先于节点分页；节点包含实际时间、status、原生ID、可空exit_code和结构化结果。超时/未产出结果不伪造exit_code。完成度包含失败结束，不等于成功率；原生父Loop成功不覆盖失败设备结果。列表从真实原生状态/Loop投影完成数和失败数，最多4并发，读取失败保留历史并将runtime留空；日志/文件仍仅按所选节点读取。
- 工程任务路由仍为`/projects/:projectId/flows/jobs[/<batch_id>]`。首页为直接新建、批次历史/来源/完成度/一次提交时间/执行状态；新建支持脚本编辑、本地导入、固定文件、项目节点选择、逐节点SSH地址、可删除环境参数及位置参数。详情复用批次日志组件；项目切换卸载旧表单/查询，深链接刷新恢复批次及选中设备。旧Auto Jobs API及既有Fabric任务继续可用。
- 执行结束仅为脚本完成，不自动更新Fabric/Provision业务完成状态或写CMDB；两个模块业务页面的正式接线不属于本轮。当前同步聚合有真实200条原生分页/4并发，无万级或生产SLO承诺。真实SSH/API/浏览器证据见`docs/qa/flows/script-batches/`。

## 12. 工程任务逐节点输入与结构化结果（2.9.0）

原脚本批次操作兼容扩展，继续使用生成的 Go/TypeScript 类型、原项目授权、固定脚本和幂等键。一个提交仍产生一个工程任务，节点并发由 Flows 管理。

- `targets[].input` 是可选、非敏感的节点专属 JSON 对象，紧凑 JSON 上限 32 KiB。脚本通过 `KEEL_TARGET_INPUT` 读取本节点对象，通过原 `KEEL_TARGET_ID` 读取稳定节点身份。整批仍可共享 `parameters` 和 `arguments`。完整请求上限 1 MiB，超过时调用方按确定范围拆批并保留各批次关联。
- 调用模块需要结构化回执时传 `result_schema_version`。脚本在 stdout 单独输出一行 `KEEL_RESULT_JSON={"schema_version":"example.result.v1","data":{}}`，JSON 外壳上限 64 KiB。Flows 检查外壳、版本和唯一性，绑定原节点 ID 并通过 `progress.items[].script_output` 返回。模块负责校验自己的业务字段。执行退出码为 0 但缺少、重复或返回不匹配结果时，该节点判为失败，同时保留真实退出码。非零退出仍为执行失败。省略版本时继续按原退出码语义处理。
- 后端模块沿可信调用 `SubmitScriptBatch` 和 `ReadScriptBatch`，HTTP 读取共享同一状态恢复和分页。业务模块保存自己的任务和 Flows `batch_id` 关系；Kestra `execution_id` 只用于执行详情。回执待确认时查询原批次。

### Fabric 消费方

实施工作台的正式命令下发原请求保留已审阅目标与逐台命令，通用派发与回执见 [Fabric 对接记录](FABRIC-API-BASELINE.md#实施工作台命令下发)。可信调用方可通过 `ResolveScriptCredential` 把项目执行配置或既有 Secret 名解析为 Flows 执行引用。Cumulus ZTP 原生引导和 SSH 互信由 Fabric 完成。Flows HTTP 契约保持 2.9.0。

## 13. 通用工程任务运行记录（2.10.0）

- 工程任务仍使用原项目路由。来源只用于标识提交方，页面按任务范围和执行单元读取「输出、输入、运行记录」。任务级结果、日志和文件使用既有 Kestra 执行输出接口，节点结构化结果使用 `ScriptBatchOutput`。没有原生任务级输出时可直接进入一个可用的执行单元。Flows 展示执行事实。
- 原 `GET /flows/script-batches/{batch_id}` 的默认投影和可信 Go 读取保留，Fabric 回采兼容。新 `view=directory` 使用原生轻量目录状态，按查询与单元状态过滤后分页，整批计数独立。目录只保留每个稳定单元最新的实际执行，精确时间和输出按选中单元读取。
- `GET /flows/script-batches/{batch_id}/record` 读取冻结的公共脚本、非敏感参数和位置参数。使用 `unit_id` 时返回该单元实际收到的输入及单元结果。新批次沿原提交事务保存输入快照，既有批次在可读取时从其绑定的原生执行恢复，凭据内容及适配器内部字段不进入此投影。可选 `presentation` 仅提供输出标题、主输出字段、字段名称/单位和明确的报告生成单元，原始输出及业务语义仍由提交方确定。
- `POST /flows/script-batches/{batch_id}/log-analysis` 在已授权批次内由用户明确触发。选中单元时仅用该单元日志，整批最多取主执行和三个失败或警告单元的近期日志。经过已知凭据格式清理后交给现有 Flows AI Gateway 模型配置，保留 `flows.manage` 和执行读取权限。只返回摘要、带日志摘录的发现和建议检查，无执行动作。
- 无需新数据库表。由 Kestra 编排的跨节点任务可使用同一类输出投影，专用跨节点编排和业务接入留给实际消费方；没有对应运行输出的历史记录保持未知。

### 2.10.1 日志 Ask

原日志分析请求兼容增加 `question` 和可选 `previous_turns`。上文最多四轮，只用于理解追问引用。证据仍由服务端从该授权批次或目标的原始执行日志提取。前端在当前浏览器会话按账号、项目、部署、任务及目标保存对话；问答不执行设备或修改流程。

## 14. 已交付设备批量命令（Flows 2.11.0 / Provision 0.3.0）

- `GET /provision/command-targets` 按当前项目及请求限定的部署读取正式交付设备，返回稳定资产 ID、名称、管理地址，支持搜索与游标分页。
- `POST /provision/command-batches` 接收最多 200 个资产 ID、Shell 内容、已授权 SSH 执行配置及幂等键。Provision 复核交付范围并从装机回报与已记录基线解析 SSH 地址、用户名和端口。请求体不接受地址或用户名。沿用 Flows 目标校验和 Kestra 批次派发。应用鉴权见对应 OpenAPI。
- `ScriptBatchNode.display_name` 可选，用于逐节点回显。新执行结果的 `result` 提供 `stdout_preview`、`stderr_preview`，各最多读取 4096 字节，并附截断标记。外层节点状态和退出码保持 Kestra 投影语义。工程任务保留完整输出文件。
