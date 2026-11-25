# 代码质量审查与整改范围建议

分级沿任务书。P1 影响核心体验、交付证据或检验链。P2 有实际维护或重复工作成本。P3 是小范围清理。每项标记实测或源码证据，未测开销不当成实测性能。没有足以在当前范围定为 P0 的证据。

## 已确认的问题

| 编号 / 级别 | 当前行为与证据 | 影响 / 改造建议 / 验证 |
| --- | --- | --- |
| ENG-01 / P1 | `npm run api:lint` 退出 1。Validation 指向 Platform 中不存在的 `sessionCookie`，同时造成引用未解析和安全方案未定义。[Validation:1091](../../contracts/openapi/validation.yaml#L1091) · [Identity:3968](../../contracts/openapi/identity.yaml#L3968) · [Provision 已用的权威引用](../../contracts/openapi/provision.yaml#L979) | 阻塞当前聚合检查。建议单独确认一次**契约维护例外**，仅恢复已有认证定义的引用，不能变更 cookie、权限、HTTP 路径或业务行为。重跑正式 lint、生成及带/不带会话代表读。若未批准，保留为已知基线失败 |
| ENG-02 / P1 | CI 等初始 Web 在 `5174`，默认 Compose 宿主端口与 Playwright 都是 `8999`。源文件直接对照一致证明配置漂移，未完整执行 CI。[CI:24](../../.github/workflows/ci.yml#L24) · [Compose:164](../../infra/dev/compose.yaml#L164) · [Playwright:6](../../playwright.config.ts#L6) | readiness 可能先超时。建议配置同一有效测试地址，先用干净环境验证就绪，再运行现有冒烟 |
| ENG-03 / P1 | 老 E2E 按旧租户页面、部署与成员页操作，当前租户路径重定向，项目旧 tab 也折叠到总览或设置。[管理员用例:80](../../tests/phase1-workflows.spec.ts#L80) · [项目用例:34](../../tests/phase2.spec.ts#L34) · [App:350](../../apps/web/src/App.tsx#L350) · [Dashboard:79](../../apps/web/src/features/project/Dashboard.tsx#L79) | 流程测试会测错入口。按现行账号／项目链重写受影响用例，保留 IAM 租户隔离、权限与旧链接契约覆盖。隔离项目验证 |
| UI-01 / P1 | 已有 B300 装机基线和签收，驾驶舱仍把 Fabric 当「当前步骤」。`current` 只分 Kickoff/Fabric，装机用静态文案，Hook 未消费 Provision/Validation 当前回执。[Dashboard:391](../../apps/web/src/features/project/Dashboard.tsx#L391) · [cockpit-data:180](../../apps/web/src/features/project/cockpit-data.ts#L180) · [实屏](evidence/project-1440.png) | 首页错误引导。沿已有授权接口区分未开始／实施／部分交付／已签收，同一状态可回溯其固定回执。回归对照空工程、只到规划、网络已交付、装机与验收有证据的项目 |
| UI-02 / P2 | AppShell 嵌套两个 `main` landmark。真实浏览器以页面角色定位可见两个主区。[AppShell:17](../../packages/ui/src/app-shell.tsx#L17) · [SidebarInset:309](../../packages/ui/src/components/sidebar.tsx#L309) | 影响键盘和辅助技术定位。保留唯一工作区主区，保持语义顺序和 CSS 容器。验收检查焦点、切换项目和专业工作区，不重做组件库 |
| UI-03 / P1 | B300 资产清单实屏中型号与版本多行挤占列表，标识与状态变得难扫读。资产列表组件同时承担查询和内容级控制。[Assets.tsx](../../apps/web/src/features/cmdb/Assets.tsx) · [实屏](evidence/cmdb-assets-1440.png) | 拿列表与 Asset 360 做资源模式样板。身份与状态有稳定列宽，次要列可按规则收纳，排序、筛选、批量选择、回跳、精确型号和单元格可读性都要复验 |
| UI-04 / P1 | 同一个 B300 项目，Planning 默认将 Installed 标记为尚未交付并禁用，但指定其已有 Provision 回执和实际 Revision 即可读到 32 台实际安装对象。[前端判定](../../apps/web/src/features/topology/Workspace.tsx#L118) · [后端回执组装](../../services/api/internal/cmdb/topology_query.go#L203) · [规划实屏](evidence/topology-planning-1440.png) · [精确实际实屏](evidence/topology-installed-1440.png) | 场景入口受损。沿现有授权接口找到匹配同一项目、部署与规划版本的实际回执，再走固定 Installed 读接口。保留未授权与未观测区别，实际落位缺证据仍保持未知 |
| ENG-04 / P2 | Fabric 源文档两个 YAML 锚同名，Redocly 可读，严格 PyYAML 加载时报告重复锚。字段 Schema 在工具间重用可解析性差。[Fabric:5502](../../contracts/openapi/fabric.yaml#L5502) · [第二个同名锚](../../contracts/openapi/fabric.yaml#L7501) | 仅作为可移植性修订。需先确认实际解析结果及生成语义相等，正式文件不在当前阶段修改 |
| ENG-05 / P2 | 正式 OpenAPI 有 17 个操作未找到服务注册，包括独立 IPAM 草案、Kickoff 旧 overview 以及旧 AI 策略路径。[逐操作盘点](API-AND-DATA-CONTRACT-INVENTORY.md#实现差异和证据范围) | 已有生成代码可能让消费者误判为可调用。先核对外部消费者和受保护的正式接口，再由所有者确认处置。保留 Fabric/Topology 已在用的读写路径，不以数量补齐 API |

## 后端定向复核与等价优化候选

| 编号 / 级别 | 路径与证据 | 建议与保护的业务 |
| --- | --- | --- |
| BE-01 / P1 待查数据 | Fabric 冻结地址基线需要精确接口 CI。现行逻辑没有固定版本绑定时跳过，存在显式 IPAM Revision 时当前没有将已发布分配集接入这条转换。已有 22 台 B300 检查 45 项，仅 21 通过，21 实际地址缺同口规划，另 3 缺实际观测。[Fabric:250–293](../../services/api/internal/fabric/lifecycle_planning_sources.go#L250) · [CMDB Interface 投影](../../services/api/internal/cmdb/lifecycle_engineering_sources.go#L25) · [地址对比](../../services/api/internal/cmdb/lifecycle_addressing.go#L48) · [原验收记录](../qa/b300-dual-entry-sim/README.md#交付验收续测) | 先验证真实固定快照和输入回执是否包含可供关联的稳定接口与地址族。只修已有事实的漏消费，仍缺的保留缺证据。禁止用实际地址、当前最新数据或名称猜匹配。验证同项目、不同历史版本、无绑定及权限负例 |
| BE-02 / P2 | Flows 每页每条已绑定执行记录分别查询 Kestra 执行快照及子任务，4 路限并发只限制峰值，不减少调用。[script_batches.go:410–438](../../services/api/internal/flows/script_batches.go#L410) | 优先对终态复用可验证的已存摘要，运行态和详情保留真实数据。先测同页任务数、Kestra 请求、响应字节/耗时。验证重试、部分失败、执行结果与运行态隔离 |
| BE-03 / P2 | **交互式** Kickoff 仅重算线缆时，按每条端接分别重新列两端型号的所有端口；每次再排序。[engine.go:2177–2198](../../services/api/internal/kickoff/planning/engine.go#L2177) · [端口选择:187](../../services/api/internal/kickoff/planning/engine.go#L187) | 在同精确型号/设备条件下构建一次索引，保留端口重名选择及原对象顺序。固定 B300、NVL72 与仅改线缆的用例对账 SKU、线缆长度契约、用量、落位和连接身份 |
| BE-04 / P2 | 规划编排函数处理选组、落位、电力、生成连接和打包结果，另有路径与 BOM 优化在同文件。不是纯粹体积问题。[engine.go:408–707](../../services/api/internal/kickoff/planning/engine.go#L408) · [planCables:1107](../../services/api/internal/kickoff/planning/engine.go#L1107) | 小批提取独立的结果生成及计算职责，保持排序、稳定 key 和相同输入确定性。算法改动需单列，保护样例黄金结果与 NVL72 表达 |
| BE-05 / P2 | Flows 进程内调用以 HTTP Request 和 Recorder 调复用 handler，再编解码已经类型化的结果。此路径带有真实授权和上下文，不是无行为转发。[script_batches.go:123–127](../../services/api/internal/flows/script_batches.go#L123) · [ReadScriptBatch:458](../../services/api/internal/flows/script_batches.go#L458) · [Flows 服务](../../services/api/internal/flows/service.go) | 优先提取共享的只读应用方法，让 HTTP 与直接消费使用同一授权和结果映射。不要顺手迁写路径。验收项目隔离、游标、未找到和部分输出 |
| BE-06 / P2 | Worker 入口、claim 或 finish 的部分异常没有返回到可追踪日志，投递白名单和执行白名单也分开维护。知识库从所属子模块写入任务，不能当成没消费者。[worker.go:48–61](../../services/api/internal/kickoff/jobs/worker.go#L48) · [运行循环:125–166](../../services/api/internal/kickoff/jobs/worker.go#L125) · [启动:364](../../services/api/cmd/server/main.go#L364) | 复用已有结构化日志补齐具体失败位置。先验证可恢复异常、租约、取消和已有授权，保持 Worker 和 Kestra 的职责，暂不合并白名单或迁表 |
| BE-07 / P2 | Kestra Workbench 与宿主 API 在 `workbench.go` 混有动态外部 JSON、Keel URL 和目标映射。类型化返回是有效现状，JS/Go 生成类型不应复制。列表代理和编辑、运行职责各有调用点。[workbench.go:70](../../services/api/internal/flows/workbench.go#L70) · [列表:235](../../services/api/internal/flows/workbench.go#L235) · [编辑:338](../../services/api/internal/flows/workbench.go#L338) | 只分离已有可测职责。没有网络测量前不能把所有 Adapter 布局算成性能问题，不删除兼容原生代理或工作流校验 |
| BE-08 / P2 观测 | Topology 额外存在分组、计数、成员、双轴窗口、机柜及端口投影。这些有不同数据粒度。实屏发现进入特定空实际版本时信息和值缺口需更明确，未证实当前 SQL 全量扫描。[投影:225](../../services/api/internal/cmdb/topology_projection.go#L225) · [成员:508](../../services/api/internal/cmdb/topology_projection.go#L508) · [机柜查询](../../apps/web/src/features/topology/QueryRacks.tsx#L155) | 从确有重复的读侧选择合并声明与数据准备。基准记录同授权版本、页窗、成员、查询数和读侧耗时；保留 Planning/Network/Installed、partial 和未知语义，不能归并为通用 Graph |
| BE-09 / 保护 | CMDB 固定 Revision 用段式 SQL、COPY 与快照哈希，Provision 交付用执行与审核证据验证固定实际 Revision，属于工程完整性。[CMDB:106](../../services/api/internal/cmdb/revisions.go#L106) · [快照分段:252](../../services/api/internal/cmdb/revisions.go#L252) · [Provision:137](../../services/api/internal/provision/delivery.go#L137) · [快照读取:284](../../services/api/internal/provision/delivery.go#L284) | 保留事务、稳定身份、时态和快照表示。避免为了文件拆分引入多次数据库往返或改变幂等签名。只对明确的重复前置数据读取做同版回归 |

## 前端实现组织

| 编号 / 级别 | 路径与证据 | 建议 |
| --- | --- | --- |
| FE-01 / P2 | Kickoff 同一 Workspace 放入导入、结果、范围、轮询、采用/入库、来源、证据和映射，`ImportDetail` 持有多种查询及动作。[Workspace:766](../../apps/web/src/features/kickoff/Workspace.tsx#L766) · [轮询:842](../../apps/web/src/features/kickoff/Workspace.tsx#L842) · [Evidence:1912](../../apps/web/src/features/kickoff/Workspace.tsx#L1912) | 将任务生命周期与可见面板查询分别收敛，只有当前面板需要时读取细节；同一项目/批次/版本下分清进度与证据。先量实际请求数，后台任务跨路由继续 |
| FE-02 / P2 | Fabric 配置组件同时处理选定方案、查询与轮询、命令编辑、新旧结果分支；旧结果顽存有受支持的历史回执。[ConfigurationWorkbench:569](../../apps/web/src/features/fabric/ConfigurationWorkbench.tsx#L569) · [命令:1474](../../apps/web/src/features/fabric/ConfigurationWorkbench.tsx#L1474) · [旧结果:1985](../../apps/web/src/features/fabric/ConfigurationWorkbench.tsx#L1985) | 共用选中对象和执行视图模型，分离 Plan、Commands、Results。保留一份历史适配，审批、精确命令及逐设备状态不改变 |
| FE-03 / P2 | Provision 新 PXE 工作台已集中呈现目标、准备、结果。外层还承担旧入口、准备和目标详情适配。[Workspace:75](../../apps/web/src/features/provision/Workspace.tsx#L75) · [准备:272](../../apps/web/src/features/provision/Workspace.tsx#L272) · [PXE:90](../../apps/web/src/features/provision/PxeWorkspace.tsx#L90) | 先收口导航和详情呈现，再判断旧适配是否还有链接或待办指向。维持单抽屉、批次 URL、目标明确及固定装机回执 |
| FE-04 / P2 | 业务状态 badge 分布在 Kickoff、Fabric、Provision、Flows 和 Validation，现有底层 Badge 可复用；原始任务状态、事实和验收有不同业务语义。[Fabric TaskState](../../apps/web/src/features/fabric/TaskRecords.tsx#L64) · [Provision BootState](../../apps/web/src/features/provision/PxeBoot.tsx#L65) · [Flows NativeState](../../apps/web/src/features/flows/ExecutionState.tsx#L14) · [Validation](../../apps/web/src/features/validation/shared.tsx#L205) | 统一表现层和可访问反馈，保留模块的语义映射，让同一屏待核查、运行中、资料未知、已签收可分别理解，不合并成全局状态机 |

建议 Phase B 第一批选 ENG-02/03、UI-01/02/03/04 和 BE-03 的等价优化，ENG-01 按恢复引用单独确认。BE-01 先对账固定源，BE-02 先取性能基线。变更后不重复整仓测试。前端落地顺序见 [产品蓝图](FRONTEND-UX-REVIEW.md)。当前待恢复链路、现场证据、宽范围状态机与数据模型重写不纳入这一批。
