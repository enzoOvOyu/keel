# 前端入口盘点与 Phase A 浏览器证据

检查范围为分支 `master` 的 `6dcc734` 和本地开发服务。工程路由、相同组件的下钻或兼容路径合并记录。表中 `P` 表示 `/projects/:workspaceProjectId`。使用实际路由、组件内部分支和侧栏定义确认页面状态。

## 路由与页面

| 界面 | 实际入口及分支 | 状态与证据 |
|---|---|---|
| 登录 | `/login`，`/change-password`，`/accept-invitation` | 会话、密码变更与邀请码凭据页。应用按 session 和强制更换标志分流。见 `apps/web/src/App.tsx:154`、`features/auth/Login.tsx` |
| 工程驾驶舱 | `/`，`/projects/:projectId`，`/projects/:projectId/overview` | 当前首页，选择授权项目后进入其总览。`/projects` 是可达重定向，`/projects/:projectId/manage` 转 Admin 项目设置。见 `features/project/Dashboard.tsx:79`、`features/project/Projects.tsx:24` |
| 管理 | `/admin`，`/admin/overview`，`/admin/users`，`/admin/users/:userId`，`/admin/user-permissions`，`/admin/roles`，`/admin/roles/:roleId` | Admin 默认首个可访问页面，用户列表与详情、项目授权。角色页保留深链接但侧栏无独立入口。`/admin/tenants/*` 转用户页。见 `App.tsx:349` 和 `features/admin/Workspace.tsx:84` |
| 管理配置 | `/admin/projects?project=…`，`/admin/auth/providers` 与 `/:providerId`，`/admin/ai/providers` 与 `/:providerId`，`/admin/settings`，`/admin/storage`，`/admin/audit`，`/admin/logs` | 当前项目设置、身份认证、AI Provider、平台配置、对象存储、审计及日志。各按现有能力授权。新增、编辑和验证采取现有表单或弹层；本轮未提交。见 `App.tsx:337` |
| CMDB | `P/cmdb` 进入 `/overview`，`/models` 与 `/models/:modelId`，`/assets` 与 `/assets/:assetId`，`/spares` | 项目统计、型号、资产和备件。资产列表用 URL 查询、批量选择和授权动作，Asset 360 用固定身份和可选版本读取专业事实。现有接口提供数据。见 `App.tsx:190`、`features/cmdb/Navigation.tsx:33` |
| Kickoff 资料 | `P/kickoff`，`/kickoff/sources`，`/kickoff/imports`，`/kickoff/results` 与 `/kickoff/results/:importId`，`/kickoff/tasks`，`/kickoff/scenarios` 与 `/kickoff/scenarios/topology` | 双入口模式选择，资料概览、导入、按任务识别、确认采用与入库、场景准备。旧 `?import=` 转识别详情，保留适用视图。候选/详情/证据在现有任务上下文中。见 `App.tsx:218`、`features/kickoff/Entry.tsx:95`、`features/kickoff/Workspace.tsx:179` |
| Kickoff 交互 | `P/kickoff/interactive` 及 `/tasks`，`/scenarios` 与 `/scenarios/topology` | 同一计划的输入、生成、检查分支按 `plan`、`step`、`generation` 等参数；任务面板也依赖 `panel=tasks` 等参数。见 `App.tsx:234`、`features/kickoff/Interactive.tsx:70` 和 :172 |
| Topology | `P/topology` 与 `P/topology/{global,fabric,cabling,trace,racks}` | 五工作区均用真实固定快照。历史 `?view=` 优先，未识别的子页回到 global 视图。版本、适用回执、相邻对象、返回位置等继续由路由和快照查询管理。见 `features/topology/Navigation.tsx:35`、`features/topology/Workspace.tsx:40` |
| Fabric | `P/fabric`，`/fabric/devices` 与 `/devices/:assetId`，`/fabric/ztp`，`/fabric/tasks`，`/fabric/workbench/{plan,commands,results}` | 已实现。根根据 `tab` 或默认 devices；旧 `/fabric/plan`、`/configuration`、`/workbench` 映射正式步骤；`/architecture` 在条件齐备时衔接同项目网络拓扑，旧设备查询参数折入稳定详情路径。见 `App.tsx:282`、`features/fabric/navigation.ts:1`、`features/fabric/Workspace.tsx:128` |
| Provision | `P/provision` 与 `/overview`，`/pxe`，`/preflight`，`/os-gpu`，`/handover`，`/hardware`、`/hardware/:assetId`、`/hardware/operations/:operationId` | 根/overview 至 PXE，preflight 至 PXE prepare，handover 至配置拉齐交付页。批次、目标、准备、硬件操作都有细化上下文。见 `App.tsx:297`、`features/provision/Workspace.tsx:211` |
| Flows | `P/flows`，`/studio` 与 `/studio/:flowId`，`/runs` 与 `/runs/:executionId`，`/library`，`/jobs` 与 `/jobs/:batchId`，`/commands` | 根到 Studio，旧 workbench 编辑和执行映射现行 Studio/Center。旧 `/executions` 与 `/executions/:id` 仍渲染执行历史；其他路径现用已有重定向。见 `features/flows/Workspace.tsx:60`、`features/flows/Workbench.tsx:93`、`features/flows/ScriptTasks.tsx:106` |
| Fleet | `/fleet` 与 `/fleet/{overview,servers,gpus,exceptions}`、`/fleet/servers/:assetId` | 可按全部授权范围、项目或部署查询。工作空间导航参数独立于舰队查询，缺少查询范围显示选范围提示。见 `App.tsx:316`、`features/fleet/Workspace.tsx:107` |
| Validation | `P/validation`、`/facilities`、`/network`、`/baseline`、`/gpu-communication`、`/stability`、`/acceptance`、`/acceptance/history`、`/acceptance/:acceptanceId` | 已实现六领域；根、旧 lifecycle 和不识别子路径转 facilities 并保留送验范围。分析、核查运行列表/新建/详情、差异列表/详情、修复与 profiles 均保留在 `/lifecycle/{analysis,runs,runs/new,runs/:runId,findings,findings/:findingId,remediation,profiles}`。见 `features/validation/Workspace.tsx:87` |
| 未知与预留 | 顶层工程旧无项目 URL、`*`、驾驶舱中的持续运维阶段 | 无项目历史工程路由先转项目入口。未知路径显示「页面不存在」，但共用「后续阶段开放」文案。持续运维为驾驶舱保留阶段；无专用生产页面。见 `App.tsx:176`、`:453`、`features/admin/Workspace.tsx:612` |

页面绑定的精确 Action/字段以已冻结模块合同及当前授权上下文为准。兼容路径仍用到具体用户书签、结果深链接和环境验收。路由名和组件名包含 `Legacy`、`Planned` 或测试访问不到，仍需检查运行时分流和消费者后再判断是否清理。

## 浏览器方法与边界

在本地真实 Keel 服务 `http://127.0.0.1:8999` 使用 Playwright Chromium，启动一个浏览器和一个授权账号。代表项目为已有 32 台交互与 64 台资料 B300 模拟交付。只执行登录和页面 GET，阻止后续写请求。报告保留真实路由、视口、进入后接口响应码、页面错误及截图。测试管理员只能证明其授权可见的路径，角色变更、业务写入、现场硬件和容量另外按回归矩阵验收。

证据文件为 [首轮浏览器记录](evidence/browser-audit.json)、[精确范围复核](evidence/browser-audit-evidence.json)及 [代表截图](evidence/)，均未保存口令、令牌或响应凭据。1440×900 覆盖主要工作区，1920×1080 对照驾驶舱，并用 1280×800 核对一处密集工作区。动态数据以观察时窗口为准。给出的耗时包括本机开发环境、脚本候机和请求间隔，不能用作生产性能结论。

## 由实际证据支持的候选

| 优先级 | 表现及出处 | 最小改动与验收 |
|---|---|---|
| P1 | B300 交互项目已签署 32 台装机交付，驾驶舱却始终将网络交付作为当前行动，装机卡停在「查看装机计划」。源码只在 Fabric/Kickoff 两态切换，并写死装机动作。见 `project-1440.png`、验收签署页、`features/project/Dashboard.tsx:391` | 以授权实际 Provision Delivery 与 Validation 的固定证据补齐进度，区分部分交付和整范围交付，并在现有 API 可确认时提供相应深链接。用相同回执对照有规划、有网络、已装机、部分交付、已签署且业务结果未变的情况 |
| P2 | 资产列表列宽偏向设备名，型号/版本折成约 5 行，同时压缩日期和实施列。配置列的多行让 1440×900 首屏约只见五个完整行。见 `cmdb-assets-1440.png`、`features/cmdb/Assets.tsx:263` | 高密列表样板给型号和主体标识合理列宽，用截断/明细承载次要信息。保持原列字段、排序、筛选、批选、参数与详情返回，型号完整内容仍可读 |
| P2 | 进入项目驾驶舱同一项目详情 GET 出现两次；进入资料识别首屏出现 17 个 API 响应，其中同路径的文件和章节各两次，审核队列三次。部分请求由归一化跳转和组件依赖顺序触发，现有记录不够判断全部重复响应是否同查询维度。见 `browser-audit.json` | 先按完整 URL/计划/参数对照，清除相同授权范围、完全相同请求的重复调用。保留有效数据源以及状态刷新。采相同项目和固定快照的请求数和首个操作时间 |
| P2 | 随机未登记路径首页显示「页面不存在」，并提示「此模块尚未进入实施阶段」。壳层搜索只陈列项目与 Admin；通知 Dialog 只有一段提示内容。见 `unknown-1440.png`、`features/admin/Workspace.tsx:429`、`:480`、`:612` | 将 404、无项目、权限不足和确实规划中分清，使用已有入口转回。壳层搜索共享已有可访问导航，通知入口按已存在的能力决定是否展示。保留已确认的深链接及浏览器返回 |
| P2 | Topology 五页主工具栏与画布正常进入。生命周期标签以英文写死，中文状态后缀混排。默认 Planning 入口存在已交付 Installed 无法进入的具体缺陷，见下。见 `topology-global-1440.png`、`features/topology/Workspace.tsx:110` | 保留五种视图与固定查询语义，接现有翻译和共享页头结构。精确回执可访问时优先在周期入口暴露，保持阶段与范围 |
| P2 | CMDB、Topology、Fabric、Provision、Flows 与 Validation 分别维护折叠菜单、图标、窄屏关闭与活动项逻辑，Topology 含独有版本参数，Fabric 含兼容路径规范，不能只按组件结构去重。见各模块 `Navigation.tsx` | 将同语义的导航样式、Collapse/Dropdown 键盘与关闭行为纳入共享壳，字段、权限、兼容入口和作用域留在模块 |
| P3 | Flows 工程任务页同名批次多，首屏主要靠时间区分；来源、状态和执行进度字段在真实 25 行结果已可见。见 `flows-jobs-1440.png` | 利用已有任务标识和可用范围字段提升区分度，保留详情、日志与控制动作；不通过改任务名或新增合同字段来包装外观 |


| 优先级 | 补充证据 | 最小改动与验收 |
|---|---|---|
| P1 | 同一项目 Planning 精确版本 `c27de716…` 显示 Installed「尚未交付」且禁用。挂同项目实际回执 `4798e40c…` 和实际版本 `445ceb53…` 直达时，Topology 状态 200、显示 Installed「可用」，显示 32 台实际对象。后端只在 installed 请求绑定 Provision 回执，前端以当前上下文的 availability 判定其它阶段。见 `topology-planning-1440.png`、`topology-installed-1440.png`、`services/api/internal/cmdb/topology_query.go:203`、`apps/web/src/features/topology/Workspace.tsx:118` | 使用现有受授权的 Provision 交付读取，在同项目/部署和匹配规划版本中发现实际回执。选中后走冻结的 Installed 回执与精确快照读。保留历史 Planning 和当前 Installed 的事实层，无权读取与未交付由现有权限和事实区分。32 台均无实际落位证据的结果保持不变 |
| P2 | 共用 AppShell 的 SidebarInset 渲染 `main`，内部又包一个 `main`。浏览器 strict landmark 选择匹配到两层。见 `packages/ui/src/app-shell.tsx:15`、`packages/ui/src/components/sidebar.tsx:309` | 让工程内容拥有唯一主区域标志，复验 Sidebar 键盘、滚动、浮层与页面布局 |
| P2 | 页面 ID 与筛选、展示、请求、批任务在同一大组件混合。实际 `apps/web/src/features/kickoff/Workspace.tsx:766` 的 ImportDetail 延伸到 :1760，内有缓存、候选分组、任务操作和多个视图。Fabric 当前命令/结果同样有高耦合状态面 | 先将纯状态/显示映射按领域职责提取，再按页面段落断开渲染与查询。等价提交保护任务轮询、失效、缓存上下文、项目切换和深链接。文件长度只作为定位线索 |

## 观察摘要

首轮浏览器记录 25 次访问，收录 232 个浏览器内 API 响应。25 个文档 HTTP 200，无 API 错误响应或页面 JavaScript 异常，无业务请求触发写入阻断。Fleet 补传明确的项目查询范围后读到 32 台和 256 张模拟登记 GPU。精确网络验收另等到其真实 Delivery 读取并显示 22 对象，目标配置与回读 2360/2360，物理端接和运行待证据，各项独立。截图 `validation-ready-1440.png` 比首次固定等待截图完整。装机历史签收报告展示 32/32 目标、64/64 软件固件对照、32/32 GPU 身份，均为既有本地模拟证据。

## 统一产品蓝图

### 导航与跨模块信息

工程壳用顶部项目选择器保留共同语境。Sidebar 按工程动作组织入口，保持各模块现有精确路由，工程对象由稳定 CI、任务 ID、Release 或 Revision 下钻。页头在有必要时显示版本或目标组，仅显示当前动作需要的上下文。切项目重置旧对象，不清除后台任务或覆盖新范围数据。项目内切工作区保留适用的版本与返回条件。Fleet 查询范围仍独立。管理员入口维持权限边界，404 明确指向可访问入口。

```text
顶栏    [项目 ▼] [适用部署 ▼]                            [语言] [账号]
侧栏    驾驶舱 · 开局 · CMDB · Topology · Fabric · Provision · Flows · 验收
        Fleet 与平台管理沿现有独立入口
内容    [对象或任务范围] [必要版本]           [一个主要业务动作]
        [当前任务内容，列表／画布／工作台或验收结果]
        [仅在选中或需要时打开详情]
```

### 页面模式和首屏内容

| 页面组 / 优先级 | 角色、首屏字段与唯一主动作 | 数据、权限及恢复 |
| --- | --- | --- |
| 驾驶舱 / 首批 | 项目负责人。工程阶段与覆盖范围、当前阻塞、下一动作和最近结果，主按钮进入当前可执行事项。可保留轻量 hover 和阶段转换动效 | 复用项目、CMDB、预备回执、Fabric、Provision 与 Validation 已授权读。无项目时选择可访问项目，无该读权限时显示受限，缺现场观测不显示未做交付 |
| CMDB 资产＋Fleet / 首批清单样板 | 资产工程师。表头显示范围、搜索/筛选和当前分页。第一屏优先身份、机柜、型号与关键进度。轻详情只在选中时打开，主动作进入对应资源或显示已选批量操作 | 使用 CMDB 生成类型与稳定 ID。保留序号、项目和固定视图；GPU 主机、NVL72 整柜和成员、CPU 与存储按真实类型显示。返回保留筛选 |
| Topology / 首批画布样板 | 工程人员。主区是五个视图各自专业画布。页头保留快照、过滤和聚合交互，选对象时查看对应成员 | 复用 CMDB 固定 Revision 与各生产者回执。异常项可追踪，空实际数据与无权访问分开。Planning/Installed 不混显示，五个图形语义均保持 |
| Fabric / 首批工作台样板 | 网络工程师。设备列表突出 IP、角色、规划与实际。实施工作台左目标、中命令、右命令分段或逐设备结果，主操作随编制、核查、命令执行或结果改变 | 复用 Fabric 输入、精确配置目标、结果与 Flows 记录。保持指令编辑确认、分目标、历史执行和回采。状态错误可回到原单或只读查看任务 |
| Provision / 第二批 | 装机工程师。背景稳定的批次状态、目标范围、装机必要输入及逐设备结果，用同一批次视图完成准备和核查 | 固定上线输入、批次、引导证据和回采。仅一个轻量详情面板。跳转后保留目标与原批次，可恢复任务 |
| Kickoff / 第二批 | 开局操作员。双入口保留，页面以本次资料/规划、待人工异常和下一动作组织。候选、采用、入库、交接分别呈现 | 按现有权限、任务、模型绑定与发布。识别或生成失败保留可行动信息与任务 ID。AI 建议就地展示，正式写入保持确认 |
| Flows / 第二批 | 任务操作者。列表突出来源、目标和状态。详情顶部是任务标识与状态，左侧目标和输入/运行记录，右侧主要空间显示结果与日志。AI Ask 可展开常驻，加在当前任务上下文 | 目标选择跟随稳定 ID，从 Fabric 与 Provision 回跳时保留批次。使用原工作台、刷新和日志授权。缺失输出与执行失败分别表达 |
| Validation / 第二批 | 验收工程师。六类工作区各突出证据范围、检查结果与适用主操作。缺项只跳到具体证据或核查，签收回到准确固定版本 | 读取 Validation、CMDB 和交付精确证据，套件运行和验收结论含义独立。保留历史与单项再核查，证据为空时不伪造进度 |

### 屏幕结构样板

- 驾驶舱用一条阶段带和当前动作区表达从开局到签收，最近结果单独占次区。项目管理仍沿既有动作。旧工程阶段文案只在该阶段确实未接入时展示。
- 清单采用紧凑页头、工具栏和高密主表。稳定身份列优先，多行字段限制在可读范围，详情中可读取完整值。筛选与批选状态不遮盖核心行。
- 专业画布用可收起的上下文栏和一个详情区。无需详情时最大化主区，用现有图形组件，不调整边或几何的事实口径。
- 实施工作台按对象选择、当前工作、结果/证据三类区域布局。已批准、待审批、执行和回采样式语义一致。低分辨率折叠次栏。
- 验收视图以检查与结果为主，状态文案出现一次。具体操作跟着所属检查和准确版本，保留分组与签收范围。

验证先以驾驶舱、CMDB 清单、Fabric 工作台和 Topology 画布四类样板固定风格，再推广剩余页面。批次改动前后以同项目、同范围、同事实版本或目标角色做桌面对照，覆盖 1440×900、1920×1080 和密集页窄宽度。复核键盘焦点、字号与对比、中文与英文、项目权限、错误及空态、刷新/返回，并记录请求数和核心页面可操作时间。当前只读浏览器实际覆盖见上节，写入及权限负例属于下一阶段针对性回归。
