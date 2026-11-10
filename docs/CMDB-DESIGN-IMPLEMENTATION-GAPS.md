# CMDB V2.1.8 设计与实现差距记录

审查日期：2026-11-10。代码基线：`ea2ecfc`；设计以当前工作区内容为准（含用户未提交更新），不是仅以该提交中的旧文档为准。

## 结论与审查边界

**当前具备 Kickoff 开发所需的身份、型号、事实受理及部分固定版本读取基础，但不能宣称 04-cmdb 全设计或 Phase 3 全退出条件已完成。** 可以开始 Kickoff 的导入/候选/审核接入；正式发布和三消费者共享事实的完整链路仍受下列缺口约束。

本轮为文档与当前 Greenfield 代码的静态审查，复用已有测试/浏览器/性能记录；没有重新生成契约、重跑全套测试、修改业务代码或读取旧实现。路由存在不等于实现和验收全部通过；未发现问题也不等于穷尽证明。

状态：**GAP** 为已定位的实现缺口；**DEFERRED** 为用户明确延期或依赖未来权威服务；**EVIDENCE** 为验收证据不足；**DOC** 为文档状态/范围需澄清。优先级“高/中”表示影响，不是主实施 P0–P6 或 GPU P0–P3 编号。

## 已有基础，不重复建设

- 稳定 CI、创建者待关联/项目时态归属、scoped external_ref、GPU/MIG 身份与双时态历史：`services/api/internal/cmdb/{identity,inventory,mig}.go`、身份/时态 migrations、既有专项测试和 HANDOFF。
- Global/Tenant 型号、类型优先编辑、候选/审核/发布、受控扩展、来源证据、SN5610/B300/52U 参考、预期结构及复用绑定：catalog 领域及 `Catalog*.tsx`。预期模板不冒充实物；未审定参考不冒充已发布型号。
- 实物组件、槽位/安装/realization、PCIe/NVLink、端口/接口、连接/线缆、上架/更正/下架、Observation 受理及人工审核已有领域实现，不列为“全部缺失”。
- CMDB Revision manifest/member、固定 assets/model-revisions/external-refs 读取已有实现；不能与三个消费者完整投影混称。
- 五页入口、真实数据、分页、批量编辑/绑定/归属/退役、失败重试已有验收。必要路径通过不代表满足全部工程展示要求。
- 机器 OpenAPI 与 Go/TS 生成代码真实存在，历史生成/编译/漂移验证已完成；本轮不是重新审查冻结契约。

## 当前实现缺口

| ID / 状态 / 优先级 | 设计依据（均相对 `keel-v2-master-spec/04-cmdb/`） | 实现证据与具体差距 | 影响及最小修复动作 | 阻塞边界 |
|---|---|---|---|---|
| G01 GAP 高 | `02-backend/BACKEND-ARCHITECTURE.md` §4；`13-database/CMDB-DATABASE-IMPLEMENTATION-CONTRACT.md` §11–12；`09-temporal-graph/GPU-CMDB-TEMPORAL-GRAPH-AND-EVENTS.md` §10 | `service.go:Register` 未注册 topology-input/fabric-input/provision-input。`revisions.go` 已记录多分区成员，但公开固定读取仅有 manifest、assets、model-revisions、external-refs，不能用当前组件/端点/连接查询代替旧 Revision。 | 按已冻结 operation 实现 CMDB 所有的投影与分区游标，严格使用 member 的历史版本；后续接入 Release 权限/引用校验，禁止 latest 回退。CMDB 投影实现本身不能全部归为消费者的责任。 | 不阻塞候选开发；阻塞正式三消费者固定事实消费。 |
| G02 GAP 中 | `04-api/API-CONTRACTS.md` §2 Query；OpenAPI `cmdbGetAssetRelationships` | 契约有 `GET /cmdb/assets/{assetId}/relationships`，`service.go:Register` 只有 CI 关系端点。现有前端能调用 CI 端点不代表资产端点已兑现。 | 在既有关系服务上实现契约入口，保持授权、分页、时间语义；不能要求消费者自行换 URL。 | 阻塞调用该 operation 的客户端；不阻塞现有 CI 关系页。 |
| G03 GAP 高 | `03-frontend/CMDB-UI-UX-SPEC.md` §4、§11.1 | `Assets.tsx:151` 起默认列只有名称、类型、生命周期、fact_state、更新时间及操作；缺型号/变体、SN/主别名、Rack/U、适用组件摘要和独立身份状态。`assets.go` 的列表投影也没有这些完整展示字段。 | 从真实 typed facts 扩展有界列表投影和生成类型，再加工程摘要列；不逐行请求 360。未知值明确显示，组件列按类型适用。 | 阻塞设计所要求的资产工作台验收；不阻塞基础 API 接入。 |
| G04 GAP 中 | UX §4、§11.1、§11.6；Query Catalog §4 | `Assets.tsx` 可见筛选主要为搜索、类型和排序；厂商/型号/位置/身份/来源新鲜度缺完整用户入口。表格 `first:sticky` 固定的是选择框，名称列未保持固定。 | 先接已有生命周期/型号/厂商/位置契约筛选，更多筛选折叠；身份/新鲜度缺契约时先补契约，不能客户端猜测。固定身份列而非仅复选框。 | 阻塞完整 UX 验收，不阻塞 Kickoff 服务开发。 |
| G05 GAP 中 | UX §11.2、§11.4；Query Catalog §3–4 | `Detail.tsx` 硬件 Tab 仅 server/compute_tray/rack_scale_system；switch/storage_appliance 已登记组件缺同等详情入口；placements 对所有资产显示。`search.go` 仅输出匹配标识类型/值，未返回 provider/scope/generation/host 上下文。专用 identity lookup 已有作用域校验，不能误写为身份解析整体缺失。 | 按已有类型和实际数据开放适用组件区、隐藏不适用区；搜索结果补可解释的别名作用域/归属，GPU 详情复用已有 host/GPU/MIG 视图，不新建独立产品。 | 阻塞完整类型化展示/跨来源搜索体验。 |
| G06 GAP 中 | UX §5 位置变更；API §5 错误格式 | `placements.go:109` 将 U 冲突转为通用 `PLACEMENT_OCCUPIED` 消息；未带冲突 placement/asset 引用及可选位置。`service.go` 通用约束错误同样缺对象定位。 | 冲突后仅查询当前用户有权查看的冲突对象，按错误契约提供 refs/字段；Sheet 展示冲突对象，候选 U 位置仅在有真实容量/占用数据时计算。 | 不影响数据库拒绝错误关系；影响用户修复效率和设计验收。 |
| G07 GAP 高 | Backend §3；主计划 P3/P6、最小端到端 #13–14 | 有单资产 create、批量 update/assign/retire/bind、Observation COPY；没有供 Kickoff 批次创建规划资产的批量 Domain Service 入口及对应创建契约。现有批量更新不能创建不存在的资产，不能把压测 SQL seed 当成生产导入能力。 | 在现有领域规则上提供有界批量规划创建/幂等映射及逐项结果，契约先行；复用既有任务/事务机制，不让 Kickoff 直接写 cmdb 表，不新增任务引擎。 | 不阻塞解析/候选；阻塞高效大批量正式落库闭环。 |
| G08 GAP 中 | `01-domain-model/ASSET-AND-MODEL-RULES.md` §10–11；Summary §10；Backend §8 | 核心唯一性、时态、占用规则已有代码/数据库校验，但未找到统一的 `rule_id/entity/field/severity/status/evidence_refs/blocks_scenario` CMDB 规则结果服务；当前多为错误码或领域专用预览。 | 复用现有确定性规则，为已落实规则增加稳定标识和可消费结果映射；场景汇总/发布决策留 Kickoff。缺业务输入返回 not_evaluable，不建 DSL/规则中心。 | 阻塞 Kickoff 对 CMDB 规则结果的完整呈现；不是要求重新验证全模型。 |
| G09 GAP 中 | `08-gpu-identity/GPU-CMDB-IDENTITY-AND-RECONCILIATION.md` §9；主计划 P1a | 当前有类型枚举、身份/关系代码规则及型号扩展 Schema；未找到设计要求的版本化 CITypeDefinition（identity/relationship/lifecycle/authority/display refs）。型号扩展 Schema 不等于 CI 类型元数据。 | 建立小型版本化静态类型定义及已有规则引用，复用 JSON Schema，不生成任意表、不建 EAV。 | 不阻塞已有类型；新增富化类型前需明确版本解释。 |
| G10 GAP 中 | `09-temporal-graph/...` §4 Outbox；Backend §8；Database §4 | `service.go:change` / `mig.go` 已同事务写 Outbox；当前应用搜索仅见写入，无 CMDB 事件实际投递/确认/重试消费者链。 | 在首个真实消费者出现时复用现有基础完成投递、event_id 幂等、失败重试与积压可见性；不引入新消息平台。 | 不阻塞同步 API；阻塞“可靠下游事件通知已完成”的声明。 |
| G11 GAP 中 | Backend §5 大规模导出；UX §4 | `Assets.tsx` 导出是已选资产在浏览器生成 CSV，不是完整筛选结果的服务端异步流式导出。 | 保留选中项导出；需要全量导出时按现有 bounded job/存储实现授权快照、进度及下载契约，不在浏览器拉全库。 | 不阻塞当前选中项工作流；阻塞大规模导出验收。 |

## 完整设计中的延期/依赖项（不自动纳入本轮开发）

| ID / 状态 | 来源及实证 | 差距、最小后续动作 | 阻塞边界 |
|---|---|---|---|
| D01 DEFERRED | 主计划 P3/P5；Database §6、§12；主 Phase 3 第7项及退出 IP 冲突条件 | 已实现地址域/Prefix，12 个 assignment/draft/commit/revision operation 未注册。按用户要求等 Fabric 设计，不擅自实现地址分配策略。后续落实接口绑定、地址域冲突、幂等 commit、CMDB/IP revision 对及失败恢复。 | 阻塞 Network Input Release 真实地址闭环和未裁剪的 Phase 3 退出；不阻塞不含 IP 的 Kickoff 候选开发。 |
| D02 DEFERRED | GPU 专项 P2；Authority Matrix；Query Catalog §2–3；`asset_360.go` 明确 unavailable 分区 | DCGM/Kubernetes/DRA/Slurm/Redfish 生产适配、runtime allocation、baseline/eligibility/impact 投影未闭环。手工 evidence 和已实现 reconciliation 不代表真实采集已接入。由未来权威模块逐个接入，保持只读分配及来源新鲜度。 | 阻塞 GPU P2 和相应运维问题，不阻塞当前工程事实建模。 |
| D03 DEFERRED（有操作风险） | GPU 专项 P3；Query Catalog retirement_readiness；`retirement.go:applyRetirement` | 当前退役检查版本/生命周期/时间并记证据，但不检查 active allocation/dependency 或授权例外。后续有权威输入时增加 guard/例外；输入未接入不能宣称“安全退役已验证”。 | 不把已实现退役推翻；阻塞 GPU P3 的受控运维退役验收。 |
| D04 DEFERRED / 按消费细化 | Canonical §2.7–2.10；Temporal §2；GPU-DATACENTER-COVERAGE §7–8 | 当前端点/连接为点到点事实；Switch 模板 Breakout 不等于实例 lane 映射。光模块→端口安装、实例 Breakout/LAG、供电、NUMA/domain membership、逻辑网络/依赖、机柜 measured geometry/rail/coordinate 尚未形成完整服务链。`placements.go` 明示 dimension_evaluation=not_evaluable。 | 对真实项目需要的关系逐项采用已有语义/契约补齐；没有真实输入不扩展所有关系。基础 U 位通过不代表物理适配通过。阻塞对应精细场景，不阻塞基本位置/物理连接。 |
| D05 DEFERRED | 主计划 P5；GPU P2/P3；五页 UX 的 Topology 深链 | 真实 Topology 五工作区、Fabric、Provision、Fleet/Auto Jobs 消费对账尚未验收；链接/占位/生成类型不构成真实消费。 | 各模块开发时用同一批固定事实做集成验收；其中 CMDB 自身投影缺口仍归 G01，不能一起推给未来模块。 |

## 验收证据及文档差距

| ID / 状态 | 依据、现状与最小动作 | 阻塞边界 |
|---|---|---|
| E01 EVIDENCE | 主计划 P6 性能基线；Backend §5；GPU Roadmap performance gates。已提交 `docs/CMDB-PERFORMANCE-BASELINE.json` 覆盖 10k/50k、8 GPU+2 ports+2 interfaces、5/20/50 并发六种读及 9600 项更新。未完整覆盖 1k 同版矩阵、生产批量创建、型号绑定/展开规模写入、布线/位置/历史变更负载、身份解析/as-of、72 GPU rack-scale、锁等待/池占用/CPU 峰值/缓存命中/刷新延迟。既有 1k 临时测量不能冒充最终同版完整产物。后续只补目标场景缺失测量并确定 SLO，不重跑所有已通过案例。 | P6 不能标为全部完成；当前只是实测基线。 |
| E02 EVIDENCE | UX §10–11；`tests/cmdb-readiness.spec.ts` 覆盖五页导航/刷新/空结果/失败恢复/390px，专项业务测试另有记录；没有覆盖本报告缺失的工程列/筛选/非服务器组件展示，也没有前端长任务/渲染耗时验收指标。API 压测不等于浏览器性能。补完对应 UI 后只验相应路径，记录实际浏览器渲染/请求量。 | 不推翻已有浏览器通过记录；不能称全 UX/前端性能已验收。 |
| S01 DOC | `05-migration/MIGRATION-AND-COMPATIBILITY.md` §1/3/5 仍写旧表双读、旧页面切回；ADR-CMDB-001 状态仍 Proposed 并含旧 API 迁移语句。受用户 Greenfield/无需旧迁移指令和根 AGENTS 约束，这些不是当前任务。后续在原文标注 superseded/适用边界；本轮不改用户设计。 | 不以旧迁移/回切阻塞开发；正常 goose 空库迁移仍需要。 |
| S02 DOC | Summary 同时标 Navigation Only 又含 V1 规则；主 Phase 3/主计划仍要求 IPAM 完整退出，而用户已明确延期；UX 某些早期“ports/connections/placements unavailable”记录已被后续实现覆盖。以正式 Canonical/API 和后续明确实施记录判断，保留用户延期，需在原实施状态表统一标出。 | 防止下轮把历史状态当当前缺口，或把延期当已经完成；不新建第二套架构。 |

## OpenAPI 与路由注册差集

静态逐项比对 `keel-v2-master-spec/contracts/openapi/cmdb.yaml`（根 `contracts/openapi/cmdb.yaml` 引用该定义）与 `services/api/internal/cmdb/service.go:Register`：**102 个 operation，86 个匹配注册，16 个未注册**。这不是功能完成百分比。以下在当前注册结构下没有对应领域 handler；不是 YAML 生成失败。

| Operation ID | 方法/路径（省略 `/api/v1`） | 归类 |
|---|---|---|
| cmdbGetAssetRelationships | GET `/cmdb/assets/{assetId}/relationships` | G02 |
| cmdbGetTopologyInputSnapshot | GET `/cmdb/projects/{projectId}/topology-input` | G01 |
| cmdbGetFabricInputSnapshot | GET `/cmdb/projects/{projectId}/fabric-input` | G01/D01 |
| cmdbGetProvisionInputSnapshot | GET `/cmdb/projects/{projectId}/provision-input` | G01 |
| cmdbListIPAssignments | GET `/ipam/assignments` | D01 |
| cmdbCreateIPAssignment | POST `/ipam/assignments` | D01 |
| cmdbBulkCreateIPAssignments | POST `/ipam/assignments/bulk` | D01 |
| cmdbUpdateIPAssignment | PATCH `/ipam/assignments/{assignmentId}` | D01 |
| cmdbReleaseIPAssignment | POST `/ipam/assignments/{assignmentId}/release` | D01 |
| cmdbListInterfaceIPAssignments | GET `/ipam/interfaces/{interfaceId}/assignments` | D01 |
| cmdbCreateIPPlanDraft | POST `/ipam/plan-drafts` | D01 |
| cmdbGetIPPlanDraft | GET `/ipam/plan-drafts/{draftId}` | D01 |
| cmdbUpdateIPPlanDraft | PATCH `/ipam/plan-drafts/{draftId}` | D01 |
| cmdbValidateIPPlanDraft | POST `/ipam/plan-drafts/{draftId}/validate` | D01 |
| cmdbCommitIPPlanDraft | POST `/ipam/plan-drafts/{draftId}/commit` | D01 |
| cmdbGetIPPlanRevision | GET `/ipam/revisions/{revisionId}` | D01 |

## 文档覆盖与阶段判断

| 权威范围 | 本次核查落点 |
|---|---|
| 00-overview | 领域边界、五页入口、IPAM 单写；没有建议新增产品 |
| 01-domain-model 两文档 + Summary | 稳定身份/预期与实物、类型化展示、规则结果、关系完整度：G03–G09、D04 |
| 02-backend | 领域事务/COPY、查询/导出、可靠事件、性能：G01、G07、G10–G11、E01 |
| 03-frontend | 五页必要交互已有记录，但工程密度/筛选/类型适用性仍有 gap：G03–G06、E02 |
| 04-api | 执行契约与注册差集，错误结果：G01–G02、G06、D01 |
| 05-migration | 旧系统要求不适用；不访问旧代码：S01 |
| 06-implementation + ADR | 主 P0 基线复用；P1/P1a/P2 已有主要模型而类型注册未完整；P3 核心已有、批量创建/投影缺口；P4 非全部；P5 依赖真实消费；P6 部分测量。Proposed ADR 不冒充已接受决策。 |
| 07 governance + catalog-seed | 型号候选/来源/发布/复用已有实现与验收；不要求所有未知规格被填满，不把 52U 示例当完整机柜尺寸 |
| 08 identity | scoped UUID/DCGM/BDF/MIG 基础复用；CI type registry 与搜索作用域展示：G05、G09 |
| 09 temporal/events | 已有 typed periods/as-of/事件写入；固定投影与投递、未来关系/分配：G01、G10、D02/D04 |
| 10 authority | 已有字段策略/候选审核；外部 source 实际接入与 operational freshness 不冒充完成：D02 |
| 11 query model | 资产/身份/关系已有；专业投影、运行时/基线/影响及受控退役：G03–G05、D02–D03 |
| 12 GPU roadmap | 与主计划编号独立：GPU P0/P1 有主要实现，不重新全模型验证；P2/P3 不能标完成。 |
| 13 database | 已有 schema 28 约束/历史/manifest；IPAM 计划提交、全部消费投影仍缺：G01、D01 |
| GPU coverage | 类型可表达不等于所有设备角色/电力/Breakout/冷却/软件事实已有读写闭环：D04 |
| references / legacy-field-mapping | 仅参考证据，不是当前线协议或旧实现迁移任务；不重新扫描旧系统 |

## 后续执行建议（仅记录，不在本轮实施）

1. 优先收口 G01/G02/G07/G08：CMDB 正式消费投影、漏注册契约入口、批量规划创建和规则结果；与 Kickoff 的接入顺序配合，不扩建 Agent。
2. 一次补齐 G03–G06 的工程展示和修复反馈，定向浏览器验收；不要再把“五页能打开”当完整 UX。
3. G09/G10/G11 按扩展类型/首个消费者/大规模导出需求安排；E01/E02 只补缺失证据。
4. D01–D05 保持显式延期/依赖，不擅自启动 IP 策略、发现平台、调度或运维产品。


## 后续实施更新：2026-11-10（本轮接入准备）

- G02：已实现既有资产关系 operation，复用领域服务。G07：已补 1–200 项规划资产预检/COPY 批量创建、稳定规划键、幂等和逐项结果；当前来源沿用人工授权，不冒充可信 Kickoff producer 已注册。
- G03：已补列表型号/配置、SN/核实状态、登记与预期组件数、可见 Rack/U。G04：已补型号/生命周期/事实/机柜筛选与固定身份列；独立厂商、来源新鲜度等仍非完整覆盖。G05：非服务器类型硬件区已开放；通用身份搜索作用域展示仍待补。
- G01：新增固定工程编制分区读取，已有三种固定读取之外补十种工程分区；**三正式消费者 operation 仍未实现**，缺少 Kickoff Release 权威校验服务，不能将新编制接口宣称为正式消费者闭环。
- G08：规划创建规则输出已补；型号/位置/关系等全域规则结果尚未统一。不能据此宣称全场景 readiness 完成。
- G06 证据补充：原 `Placements.tsx` 已在 PLACEMENT_OCCUPIED 后读取真实授权 occupancy 并在同一 Sheet 展示资产和 U 位；原记录未充分说明这项已有恢复能力。剩余缺口主要是服务端精确 conflict_refs 和可选位置，不能把整项描述成无冲突对象展示。
- 新增 schema 29、定向领域/浏览器验收与 1k 当前页摘要性能记录见 HANDOFF。其余延期、证据和缺口保持开放。本轮没有把全部影响正式发布的 gap 标为完成。
