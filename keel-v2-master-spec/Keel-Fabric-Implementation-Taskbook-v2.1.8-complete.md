# Keel Fabric 网络设备规划与批量实施任务书

**基线：Keel V2.1.8**\
**约束校准：2026-11-16，产品基线仍为 Keel V2.1.8。**\
**当前契约：CMDB 1.5.0、Kickoff 1.11.0、Topology 1.6.1、Flows 2.2.0；Rack 消费 0.4.0。**\
**当前实现增量：Fabric0.1.0已交付设备版Network Input Release、五分区固定输入、工作区、初始Plane/Role意图与AI辅助；IP Plan及其余分区、真实采集/实际事实/设备进度和Topology实际周期仍待按本任务贯通。完整状态与证据沿contracts/FABRIC-API-BASELINE.md/HANDOFF，不因类型或页面存在视为全部完成。**\
**产品中心：设备批量实施任务。**\
**核心数据原则：CMDB 是稳定身份、工程事实、生命周期和固定版本的权威底座；Fabric 是项目设备网络实施进度及完成判定的权威，CMDB 读侧投影供资产页面和驾驶舱统一消费；Flows 是脚本与通用执行权威。不得建设第二套资产库、设备总状态机或执行平台。**

------------------------------------------------------------------------

# 0. 任务书使用规则

本文件用于指导 Codex 完成 Fabric 的前端、Fabric 后端、CMDB 衔接、Flows
执行和 Docker 集成验收。每项能力必须形成完整纵向链路：用户操作 → Fabric
API → 后端领域逻辑 → 已冻结模块 API → 数据持久化 → 页面结果 →
自动化验收。

**源码目录规则：** 本任务书不预设任何未经当前 Keel
源码核实的目录、包路径、文件名或组件文件名。F0 必须先检查
Kickoff、Topology、Flows 的真实代码组织、路由、API
Client、数据库迁移、后台任务和测试结构，形成 Repository Integration
Map。Fabric 按该 Map 落位，不另建平行工程结构。

## 0.1 权威依据与契约唯一位置

路径规则：`contracts/`、`AGENTS.md`、`HANDOFF.md` 相对仓库根目录；`00-master/`、`01-platform-foundation/`、`04-cmdb/`、`09-future-modules/` 等设计目录相对 `keel-v2-master-spec/`。仅列文件名时沿用同条完整目录。本任务书位于 spec，并不意味着正式契约正文也应写回 spec。

1. 当前用户确认、根 `AGENTS.md`、最新 `HANDOFF.md`，以及 `00-master/DOCUMENT-INDEX-AND-AUTHORITY.md` 指定的已接受 ADR及 `00-master/FINAL-ENGINEERING-IMPLEMENTATION-BASELINE.md`。
2. 设计包 `00-master/PLATFORM-WIDE-ENGINEERING-CONTEXT.md`、`MODULE-TRACEABILITY-MATRIX.md`、当前任务适用的 `PHASE-EXECUTION-AND-ACCEPTANCE.md`。
3. `contracts/README.md`、`contracts/governance/API-CONTRACT-GOVERNANCE.md` **§14–14.6**、`contracts/governance/ACTIVE-MODULE-API-INVENTORY.md`。
4. `contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md` **§9–11**、`TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md` **§12–20**、同目录 `RACK-CONSUMPTION-CONTRACT.md` / `RACK-CONSUMPTION-FIELDS.csv`；旧 `06-shared-contracts/` 文件是兼容指引，不是另一份正文。
5. CMDB Canonical Model、Asset/Model Rules、GPU Identity、Temporal Graph、Authority、Query Model、Database Contract；HTTP 入口 `contracts/openapi/cmdb.yaml`，唯一字段/操作正文 `cmdb-facts.yaml`。
6. `contracts/openapi/{kickoff,topology,flows}.yaml`、`contracts/FLOWS-API-BASELINE.md` 及当前实际生成的 Go/TypeScript Client。
7. `09-future-modules/FABRIC-PRODUCT-AND-INTEGRATION.md`（含最新§11）、`FABRIC-DETAILED-REQUIREMENTS-REFERENCE.md`（技术参考，不覆盖当前产品和状态归属）。
8. `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md`、`COMPONENT-STACK-AND-REUSE.md` 与 Fabric 专业交互要求；本任务书只作执行拆解，不另造视觉规范。

已冻结能力不得随意破坏或重建。原契约实际缺口按本任务真实消费者作最小兼容增量，在原 OpenAPI 中版本化、生成、实现和验证；不得新建平行事实 API、手写重复 DTO 或只改类型不实现后端。只有真实设计冲突才暂停受影响部分，不把正常兼容补齐变成逐接口重复用户审批。

## 0.2 模块边界

| 模块 | 权威职责 | Fabric 使用方式 |
| --- | --- | --- |
| CMDB | 稳定CI、设备/型号/端口/物理连接、时态项目关联、工程事实、生命周期、观测和固定Revision；交付进度只读投影 | 通过正式API/领域服务读写，不直写私表、不复制主数据 |
| Project / IAM | 项目归属、作用域、用户授权、工程驾驶舱汇总 | 复用账号→项目→模块及共享项目适配器；内部tenant ownership保留，不新增租户选择器或切换登录会话 |
| Kickoff | 导入/审核、IP计划及对应场景发布 | 消费正式Network Input Release；当前缺失生产者在原Kickoff实现，不伪造Topology Release替代 |
| Topology | 五个专业工作区、Planning及后续两生命周期展示 | 当前Planning已交付；网络实施周期需随真实Fabric事实/固定版本接入，不重写五视图 |
| Flows / Auto Jobs | Task Definition、Flow Binding、文件版本、Kestra执行、通用日志/输出 | 批量远程执行复用既有API；首期Fabric业务任务仍需真实定义/注册 |
| Fabric | Network Plan/Intent、实施接入、任务业务范围/参数/批次、完成判定、项目设备实施进度及回采协调 | 保存自己权威业务记录和稳定引用，向CMDB提供事实及进度投影来源 |
| Provision | 服务器实际发现及OS/BIOS/Firmware/Driver安装业务 | 不重复实施，不把网络完成当装机完成 |
| Monitor / TSDB | 高频指标、告警、遥测 | 当前仅保留边界，不假称已经接入 |
| Object Storage | 原始采集、配置文件和大证据 | 复用既有存储，正式事实仅存必要类型化字段及Hash/Ref |

## 0.3 已有实现与本任务待补能力

| 能力 | 当前真实状态 | 本任务要求 |
| --- | --- | --- |
| 项目隔离/权限、稳定CI、型号、固定Revision、IPAM基础 | 已有工程基础 | 复用；不重复审查已冻结的GPU/身份模型 |
| Network Input Release | 设备范围且无IP依赖的正式Network Release已实现；IP Plan依赖仍缺 | 继续原Kickoff/IPAM发布链补相应依赖，不复制开局工作流 |
| `GET /cmdb/projects/{projectId}/fabric-input` | 路由及devices/model_revisions/interfaces/ports/connections五分区已实现；其余分区明确422 | 沿原契约逐项补真实消费需要的分区及条件性IPAM版本读取 |
| Fabric Producer与网络回写 | 公开Producer创建仅manual；bulk接收多数结果仍为candidate | 在原CMDB接入受权Fabric来源与确定性领域落库，不能只留候选或要求全量人工确认 |
| 项目设备实施进度 | Governance§14.6已确认，运行时尚未实现 | Fabric权威业务记录驱动，CMDB只读投影，不建立通用CMDB阶段写入状态机 |
| Fabric自身API/业务模块 | `fabric.yaml`0.1.0及Client/输入工作区/初始Plane与Role/AI已交付；不是完整Blueprint与实施 | 后续沿同一API按实际消费者增量，不预造无人消费接口 |
| Flows/Kestra | 2.2.0底座已交付；现有fabric.adapter_check.v1只是验收任务 | 注册真实采集/配置任务、Input/Output Schema及固定Flow Binding |
| Topology网络实施周期 | 产品/契约边界保留，当前服务端尚未开放 | 以实际回写、新Revision及合格交付引用贯通；不能只解除stage判断 |

本表是当前一次核对结果，F0按差异确认即可；不重跑已完成阶段、不通读重审整个设计包。没有真机时可推进Docker及不依赖真机的实现，硬件能力/UAT仍如实保留未验收。

------------------------------------------------------------------------

# 1. Fabric 产品目标

Fabric 面向网络工程师，负责将 CMDB 中已规划的交换机批量实施为满足 GPU
集群网络要求的设备。

主链路：

`Kickoff Network Input Release + CMDB Facts → Fabric 实施接管 → Network Plan → Device / Capability → Flows Batch Execution → Device Collection → Fabric项目设备实施进度 → CMDB事实/进度读侧投影 → Topology Network Implementation`

Fabric 的默认主工作区是
**Implementation**。网络规划为实施提供依据；架构视图用于选择和定位；设备回采证明实施结果。

Fabric 拥有： - 网络实施规划及 Revision； - Plane / Tier / Role / Device
Group / Port Intent； - 网络配置 Profile / Policy； -
批量实施任务的业务范围、参数和批次组织； - Flows
执行到设备的业务结果映射； - 回采规范化、CMDB
写回协调和设备实施完成判定。

Fabric 不拥有： - Asset / CI / Device / Interface / Port / Cable /
Connection 主数据； - Model Catalog / Model Revision / Port Template； -
Rack / Rack Placement / U 位 / 电力 / PDU / UPS； - IPAM 地址分配； -
Flow / Namespace File / Kestra Execution / Worker / 通用执行日志； -
高频网络遥测。

这些分别归 CMDB、Kickoff、Flows、Monitor 或对象存储。Fabric
只保存必要的稳定 ID、Revision、Hash 和业务引用。

------------------------------------------------------------------------

# 2. CMDB 事实、生命周期与项目设备实施进度

本章严格继承 API Governance§14–14.6；这些边界必须贯穿首个真实接入闭环，但不能先建设一套通用状态平台来阻塞Fabric开发。

## 2.1 三类语义分开，前端突出项目交付进度

当前正式 CMDB `CmdbLifecycleState`：
`planned / ordered / received / inventoried / installed / commissioned / operational / maintenance / retired / replaced`。

`in_service / degraded / isolated / implementing` 均不是该枚举；不得加入本任务伪装为当前契约，也不得要求设备逐级经历采购、到货、库存和投产才能实施。

`CmdbFactState` 保持 `planned / expected / observed / verified`，不是顺序审批流程。每项事实/关系独立保留自身类型，根资产planned不表示其接口还没有实际观测。

面向用户的项目设备网络实施进度只使用以下已确认语义：

| 展示进度 | 权威触发依据 |
| --- | --- |
| 规划中 | 已确认规划且尚无Fabric正式识别接入记录 |
| 网络实施中 | Fabric发现设备并确定关联当前项目原CI，形成正式接入结果；无歧义自动处理 |
| 网络实施完成 | 对该目标范围适用的实际实施、必要核查和事实落库已完成，Fabric形成完成记录 |

这是展示/业务语义，尚不是现有CMDB HTTP枚举或可调用阶段转换API。不得把 Project Delivery Overview 的 `READY/BLOCKED/STALE/UNKNOWN` 等汇总、诊断值照搬成每台设备的新状态机。

## 2.2 权威与当前缺口

Fabric 拥有设备接入、实施活动、完成判定和对应业务历史。CMDB 继续拥有CI、事实、时态关系和生命周期，向资产清单/360及驾驶舱提供可重建的项目设备进度读侧投影。

当前已有Project CI Assignment、Asset/360、端点/连接/IPAM、Revision及Observation接收基础；**实施进度投影和正式Fabric Producer/网络事实自动落库尚未完成**。正式输入缺口见§0.3，不把Markdown/API类型当作运行时能力。

按真实消费者补齐原模块必要能力；不得直接修改CMDB私表，不强制重建冻结核心模型，不以 `PATCH /cmdb/assets/{assetId}` 修改生命周期/fact_state代替实施进度。

## 2.3 项目设备实施进度记录与读侧投影

Fabric 自有接入/实施/完成记录是唯一业务权威，不是第二套资产库。至少能追溯：项目、可选Deployment、稳定CI、实施目标范围、Fabric Workspace/Input Snapshot/Plan Revision、接入或完成依据、相关Keel Execution、事件/业务版本及发生时间。

CMDB只保存/提供消费所需的权威引用与摘要投影；原始任务日志仍在Flows，原始采集在对象存储。投影必须可以由Fabric权威记录重建，按业务事件ID/版本幂等同步，不将旧事件倒序覆盖当前摘要。

Project-only场景允许Deployment为空，不强制新增部署。不同项目/实施范围分别关联同一CI，不能把跨项目进度串用。列表、360、驾驶舱读取同一摘要口径，不在前端用最后一条Job/端口up猜状态。

禁止创建以CMDB为业务所有者的 `Deployment CI Stage Progress` 通用写入域、万能 `delivery_status` 命令或多阶段审批平台。具体持久化和API随真实Fabric操作/消费者实现，在原契约中定义，不在此虚构表名、路径、operationId或请求JSON。

## 2.4 API与集成边界

- Fabric正式接入、任务业务结果及完成记录经Fabric领域服务生成；真实操作写`fabric.yaml`并生成Client。
- Fabric通过受控领域集成/原Outbox向CMDB读侧同步进度；CMDB查询投影在原`cmdb-facts.yaml`中作必要兼容增量，资产页面仍通过CMDB API消费。
- 域归属不因Go模块化单体共进程而改变。复用现有事务/幂等/Outbox，不新增引擎、轮询平台或跨模块分布式长事务。
- CMDB投影暂时不可用时保留源记录、显示待同步并继续恢复，不能把有效设备接入改成失败或要求用户重做发现；真正影响配置正确性的缺项只限制对应设备/操作。
- 权限、项目作用域、稳定身份矛盾、地址冲突及固定版本校验保留；不增加“必须先写Stage状态成功才能启动首个采集任务”的循环门禁。

## 2.5 开始实施与自动接入

用户选择目标并点击“开始实施”，表示发起接入/实施任务，不表示设备已经被发现：

1. 校验项目范围和固定Input Snapshot，解析稳定CI目标，不要求实装/上线/verified。
2. 已有有效Fabric接入结果的目标复用原记录；尚未接入者通过真实Flows任务执行只读发现或适用Onboarding。
3. 发现结果确定匹配原CI后，由Fabric自动形成接入记录，显示“网络实施中”；不再让用户二次确认全部设备。
4. 向CMDB同步权威进度摘要并通过原领域服务落实际事实；逐设备记录结果，幂等恢复，不重复创建CI/重复启动任务。
5. 不可达、身份歧义等留在该设备任务/发现问题中；只处理真实歧义，不将全项目推进或回退。

只浏览页面、编辑Draft、创建任务预览或点击按钮但尚未取得实际接入结果，都不能宣称“网络实施中”。ZTP引导等发现前活动仍可启动，不受尚未产生的实施进度投影阻断。

## 2.6 实施期间的活动、失败与输入变化

| 事件 | 用户主进度 | 活动/诊断归属 |
| --- | --- | --- |
| 已确认规划，未正式接入 | 规划中 | 可显示发现/接入任务进度，不伪造实施结果 |
| 发现且稳定CI关联成功 | 网络实施中 | Fabric正式接入记录 |
| ZTP/NOS/初始化/端口/Routing/RoCE适用活动 | 网络实施中 | Fabric业务活动 + 原Flows任务结果 |
| 设备任务失败/暂停/重试 | 已接入者保持网络实施中 | 原任务失败原因及恢复动作；不新增设备总状态 |
| 该目标适用实施与必要核查、正式事实落库完成 | 网络实施完成 | Fabric完成记录及固定事实版本引用 |
| 上游或Plan发生相关变化 | 保留历史完成记录 | 仅受影响工件/目标产生STALE/待重新核查提示，不全项目一刀切 |

不把高频运行状态、执行日志、Flow成功或资产fact_state变更当实施主进度。网络完成不等于Provision装机完成，也不代替独立Acceptance。

## 2.7 完成条件、汇总与版本

设备按**明确目标范围及适用能力**判定完成：该目标实际需要的NOS/初始化/Port/Routing/RoCE等工作完成；任务Output类型合法；必要实际回采与目标比较有结论；真正影响此目标的矛盾已处理；所需事实已经进入CMDB对应正式领域记录，不能仅以Observation接收成功或candidate数量判定。

不强制每台设备执行所有活动；NOT_APPLICABLE/UNSUPPORTED是针对具体检查的结果，不能造假完成。Flow SUCCESS、Schema通过或接口up均不等于上述完成结论。

Fabric完成记录是权威；CMDB投影同步状态独立，不因投影重试重新执行设备操作。新增实际工程Revision固定本次事实，Fabric交付引用与它绑定；原Planning Release/Revision不改写。Topology网络实施周期以合格交付读取同一实际版本，并明确保留规划参照。

Project/Deployment总览复用原驾驶舱汇总入口，网络目标范围及设备完成依据来自Fabric，CMDB提供统一读侧事实/摘要；不能把源数据权威转移给聚合页面，也不能以当前页设备数计算全项目完成度。

------------------------------------------------------------------------

# 3. Kickoff / CMDB / Topology 输入契约

## 3.1 Kickoff

正式Fabric Input只消费已发布 `network_input` Release；Kickoff Scenario Key `fabric` 与 Release Type `network_input` 的映射以原共享Release Schema为准。当前已实现设备版Network发布，无IP依赖时可正式消费；IP Plan依赖发布仍须在原Kickoff/IPAM补齐。不能把Topology Release当Network输入。

读取 `/cmdb/projects/{projectId}/fabric-input` 固定 `kickoff_release_id + cmdb_revision_id + section`，只在该Release声明IP依赖时必传匹配的 `ip_plan_revision_id`。无IP依赖不能强制用户补整项目地址。MAC、BGP/QoS/EVPN等缺项不能阻止打开工作区；具体配置/执行才检查自身适用目标所需参数。

输入包括： - Project / Deployment； - Kickoff Release ID； - CMDB
Revision； - Connectivity / Network / IP Plan Revision； - Device Set
Hash / Source Snapshot Hash； - Device CI ID / Model Revision； -
Interface / Port CI ID； - 已审核的物理 Connection 和 endpoint； - IP
Assignment / Prefix / Address Domain / Interface Binding； - 来源明确的
Plane / Role / ASN / BGP / VLAN / VRF / VNI / QoS 等工程事实及
provenance。

Fabric 不重新导入 BOM、设备、机柜、物理连接或 IP 计划；也不要求 Kickoff
为发布 IP 计划而强制补齐 BGP、EVPN、PFC、ECN 等 Fabric Intent。

## 3.2 CMDB

复用CMDB的原Fabric Input契约、Model Catalog、Project CI Assignment、Asset360、Interface/Port/Connection、IPAM及固定Revision查询。**Fabric Input路由及五个首段事实分区已落地，其余分区按contracts/FABRIC-API-BASELINE.md明确登记；继续原投影补齐，不能新建另一套资产查询接口绕过。**

正式HTTP入口为 `contracts/openapi/cmdb.yaml`，唯一正文为 `cmdb-facts.yaml`；Go/TS复用当前生成Client。新增参数/字段只做实际消费需要的兼容扩展，不复制冻结核心模型、手写DTO或从前端seed补生产数据。

所有设备、端口和连接引用稳定 CMDB CI ID。名称、SN、MAC、IP
仅用于展示或身份核对。

## 3.3 Input Snapshot

Fabric 保存不可变输入引用： - Kickoff Release ID； - CMDB Revision； -
Connectivity / Network / IP Plan Revision； - Device Set Hash； - Source
Snapshot Hash； - Schema Version； - Projection Fetch Time /
Fingerprint； - Consumer Receipt 引用和消费状态。

允许保存编译所需的最小只读输入副本或对象存储快照，但不能成为第二套可编辑
CMDB。版本字段及旧别名严格遵循输入契约§9；不得为每个历史名称新建独立Revision系统。
上游变更经明确采用后创建新Snapshot，仅识别实际受影响的工件/目标；旧固定版本始终可读，不因出现新Revision或新型号而全项目STALE，不自动切latest。

## 3.4 Topology

Topology五工作区的Planning实现和视觉已冻结，HTTP为1.6.1，共用只读工程快照切换已实现；Network Implementation/Installed目前尚无合格生产者，运行时不开放。Fabric不重做拓扑查看器；本任务随真实网络事实与交付引用作最小兼容接入，不能只解除stage判断就宣称第二周期完成。

Fabric 通过 CMDB 为 `network_implementation` 阶段提供： -
实际交换机身份、NOS / NVUE 版本（当前类型缺口见§9，随实际写回补齐）； - Interface /
Port、MAC、速率、FEC、MTU、状态； - LLDP 观察（只有 CMDB
有正式关系观察契约时才写入关系事实）； - 已应用配置版本 / Hash /
Artifact 引用； - PFC / ECN / Queue / Buffer 实际配置摘要； -
采集时间、来源、Collector Version、Fabric Revision、证据引用。

Topology 不得把 planned Connection 静默显示成 observed Connection。LLDP
不自动变成永久物理 Cable / Connection。

------------------------------------------------------------------------

# 4. Fabric 前端工作区

Fabric使用 `/projects/:projectId/fabric/...` 项目工作区路由和共享项目适配器，服务端校验会话与 `X-Project-ID`，确有Deployment时再携带 `X-Deployment-ID`。项目级场景允许Deployment为空，不强制新建部署；tenant ownership保留内部，不增加租户选择器或切换共享登录会话。所有跨页选择与返回使用稳定ID及站内return_to。

## 4.1 Implementation（默认主工作区）

**2026-11-17 用户确认的当前实施方向**：此页首先承接已入库、已接受固定版本的开局网络设备，核查具体实施所需的缺失信息，支持 Excel 导出/导入补充连接参数。不得重复编制已由 Kickoff/CMDB 确认的设备、平面和角色。工程建议是 devices 页专属领域 Skill：打开抽屉不执行，显示自动带入的当前项目/版本/范围，抽屉内确认后才调用 AI；结果、进度和重新核查都在抽屉内，不要求用户重新描述工程。AI仅给出精简、有依据的缺项建议，不写事实、不执行。当前交付及未完成的上游 IPAM/事实投影边界见 `contracts/FABRIC-API-BASELINE.md` 末节；以下任务能力不能被当作全部已经交付。


顶部： - Project / Deployment； - Kickoff Release / CMDB Revision； -
Network Plan Revision； - 网络实施阶段摘要； - 创建实施任务。

设备表： - Device / Model / Rack； - Plane / Tier / Role； - 当前 NOS /
目标 NOS； - 项目设备网络实施进度； - 当前实施活动； -
管理连通状态； - ZTP / NOS / Baseline / Port / Routing / RoCE 结果； -
最近执行； - 最近回采； - CMDB 写回状态。

筛选：Plane、Tier、Role、Device Group、Rack、Stage
Progress、当前活动、任务类型、执行结果。

操作：开始实施、创建批量任务、查看批次、处理阻塞设备、查看设备详情。

设备实施进度由Fabric权威接入/实施记录产生；资产清单/360及驾驶舱统一读取CMDB读侧投影，不让前端根据任务猜进度。Fabric工作区读取自己的权威业务结果及CMDB事实；执行细节仍从Flows读取。投影待同步单独显示，不能阻塞已确定目标的采集/实施。

## 4.2 Create Implementation Task Drawer

1.  选择任务类型；
2.  选择 Plane / Role / Device Group / 单设备 / Port；
3.  选择 Flows 已注册 Task Definition；
4.  选择项目 Flow Binding 和固定 Flow Revision；
5.  如任务有 FILE input，选择 Flows Namespace File 固定版本；
6.  按 Task Input Schema 填参数；
7.  预览目标设备、能力和参数差异；
8.  预览批次；
9.  创建任务预览；
10. 用户确认后提交执行。

不适用设备和原因必须显示，不能静默跳过。

## 4.3 ZTP / Onboarding

显示待纳管设备池、身份、型号、Management MAC / Base MAC、当前/目标
NOS、ZTP Profile、DHCP Option 239 状态、Bootstrap URL / Script Revision
/ SHA256、批次和设备时间线。

时间线：
`DHCP Request → Lease → Option 239 → Bootstrap URL → Script Download → Script Execute → Identity Match → Result`

无真实事件时显示等待，不用前端定时器伪造进度。

## 4.4 Network Plan

当前用户确认整改（2026-11-17，Fabric0.7.0）：网络规划消费实施设备页选择的稳定 CI，以及已接受的 Kickoff Release/固定 CMDB Revision 中的型号、角色、平面与端接信息。不得重复要求导入 Kickoff 已确认的规划，不重新维护资产/物理连接/IP分配。历史导入/映射接口保留兼容，不作为当前页面主流程。

2026-11-17 用户纠正的结果标准（Fabric0.9.0）：页面以继承的网络组织、逐设备目标参数、真正需要决定的差异和下一步实施为主体，不能把Profile匹配清单当成网络规划结果。Profile是后台复用机制，名称和版本放次级详情；明确展示DNS/NTP/端口/路由/RoCE已有参数及缺项，不凭物理连接生成IP/ASN/Peer。明确多平面成员关系保留，未知分组不猜。匹配目标不等于实际配置通过，实际差异在配置核查中确认。

页面流程：选择必要配置域 → 显式生成工程方案及可选AI建议 → 比较/确认目标参数 → 保存Fabric Plan Revision → 按准确设备组进入原配置差异预览。已确认兼容的精确配置版本沿用，不因重新生成被latest替换；缺项目标只标对应设备/配置域。生成不写CMDB、不执行命令、不推进实施状态。

新领域 Skill 复用现有 AI Gateway 和已审核知识，自动读取固定工程上下文和实际兼容配置；建议简短按组展示，模型不猜IP/ASN/Peer、不代替配置校验或发布，AI不可用不阻断手工确认。设备页工程核查工具仍专属于devices。现有Plane/Role/Group/Port Intent和Revision Diff兼容保留；配置阶段按实际端口、NOS与操作校验必要参数。

正式API与固定版本/组范围/验收边界见 `contracts/FABRIC-API-BASELINE.md` 网络规划增量及 `contracts/openapi/fabric.yaml`0.7.0；不另建规划事实库。

## 4.5 Configuration

显示 Profile / Revision、适用设备型号/NOS/Role/Port
Role、配置目标、设备实际配置摘要、参数来源、可执行 Flows Task 和差异。

不建设独立通用配置编译平台。首期配置文件或脚本参数按真实设备族和真实
Flow Task Contract 确定，交给 Flows 执行。

## 4.6 Architecture

复用 Topology Network Architecture 查询和图形组件。物理设备/连接来自
CMDB / Topology，只读；Plane / Role / Port Intent 来自
Fabric；实施进度来自Fabric权威记录及CMDB同口径读侧投影，事实来自CMDB。`observed`或端口up不能直接等价于网络实施完成。

从架构图选择设备/Plane/Group 时联动 Implementation
列表；从列表选择设备时定位架构视图。全局图不展开所有端口，端口级查看进入矩阵和
Device Drawer。

### 统一任务记录（2026-11-17 用户授权增量）

Sidebar增加真实项目子路由 `/fabric/tasks`，统一查看规划核查、设备工程核查、配置差异预览、发现、ZTP、配置执行与回采，按类型筛选及分页。核查类操作复用既有后台队列持久执行，切页不取消、刷新可恢复，结果留存并回到原业务确认，不自动保存规划或启动设备。任务参数/结果属于Fabric，原生执行日志仍属Flows；实际API及恢复边界见contracts中的Fabric0.8.0增量。

## 4.7 Device Detail Drawer

-   Overview：CMDB Asset / Model / Rack / Project / Deployment；
-   Ports：CMDB Port / Interface + Fabric Port Intent；
-   Implementation：项目设备实施进度、当前活动、相关任务引用与业务历史；
-   Configuration：目标 Profile、实际配置摘要、差异；
-   Execution：Flows Execution 引用、日志、Outputs；
-   Observations：CMDB 回采事实、时间、来源；
-   Enrichment：CMDB 写回逐项结果。

------------------------------------------------------------------------

# 5. Fabric 后端与数据持久化边界

Fabric 后端沿用 Keel 当前真实工程结构。F0
先核实代码组织，不在任务书中虚构源码目录和表名。技术路线继承当前Go模块化单体、PostgreSQL、pgx/v5 + sqlc、goose及原后台任务/Outbox；不更换驱动/框架、不重做迁移历史或回切系统。

后端职责： - Workspace / Input Provider； - Network Plan Import /
Mapping / Revision； - Device Scope Resolver； - Task Options
Aggregator； - Task Preview / Batch Planner； - Auto Jobs Invocation
Adapter； - Execution Result Mapper； - Device Collection Normalizer； -
Fabric实施进度与CMDB读侧投影同步适配； - CMDB Observation/领域事实落库适配； -
Bootstrap Service（首期 Cumulus 路径启用时）。

## 5.1 Fabric 自有持久化的最小范围

Fabric 只保存自己拥有且其他模块没有权威保存的内容： - Network Plan /
Blueprint Revision； - Plane / Tier / Role / Device Group / Port
Intent； - Fabric-owned Network Profile / Policy Revision； -
正式接入结果、目标范围内实施/完成记录及其业务历史； - 任务预览所需的业务参数快照； - Fabric 到 Flows Execution
的业务引用（Keel Execution ID、Task Key、Flow Revision、Binding
Revision、Wave / Target 映射）； - 必要的导入解析中间结果和证据引用。

Fabric不保存第二套Asset/Port/Connection、资产生命周期、Flows定义/文件/原生Execution或CMDB Observation History。Fabric保存自己的实施业务权威记录是正确领域归属；CMDB的进度读侧投影可重建，不能反过来要求Fabric丢弃自己的业务依据。

如果某个数据对象已由 CMDB 或 Flows 管理，Fabric 只引用其 ID /
Revision，不再复制为权威记录。必要的短期缓存和幂等信息复用 Keel
现有基础设施。

## 5.2 执行记录

Flows 是执行记录权威。Fabric 保存业务关联引用，以关联 Fabric
任务、Blueprint Revision、目标设备、批次、实施业务记录和CMDB事实回采结果。

Fabric 不复制 Flows 原始日志和执行状态机。页面按需调用 Flows API
读取日志、输出和原始状态，映射为 Fabric 业务语义。

## 5.3 Fabric API

Fabric 新 API 写入 `contracts/openapi/fabric.yaml`，纳入 OpenAPI Root /
lint / bundle / codegen。路径和 DTO 遵循 Keel API
Governance。以下是业务操作范围，不代表当前已存在 API：

  ---------------------------------------------------------------------------------------
  API 领域                            业务操作
  ----------------------------------- ---------------------------------------------------
  Workspace / Input                   创建/读取 Workspace、固定
                                      Snapshot、刷新输入、Readiness

  Network Plan                        创建/读取
                                      Revision、导入文件、字段映射、设备/端口匹配、应用
                                      Draft、激活、比较

  Devices                             CMDB 设备投影、能力摘要、端口和项目实施进度

  Task Options                        聚合 Flows
                                      Definition、Binding、脚本文件版本、可执行原因

  Implementation Task                 创建预览、读取任务、确认启动、设备级结果

  Execution Reference                 Fabric 执行映射、读取 Flows 日志/输出、刷新摘要

  Collection                          触发/读取设备回采

  Enrichment                          受权Producer、类型化Observation、逐项接收与正式落库结果

  ZTP                                 Profile、设备池、Batch、Bootstrap
                                      Manifest、下载和结果回传（首期支持时）
  ---------------------------------------------------------------------------------------

DTO 由 OpenAPI 生成；前端不手写第二套类型；跨模块调用复用现有生成
Client。

------------------------------------------------------------------------

# 6. Flows / Auto Jobs：批量脚本下发

**Fabric 所有批量脚本下发、远程执行、并发、任务执行日志均复用现有 Flows
/ Auto Jobs。Fabric 不自建 SSH 执行器、Worker、Scheduler 或脚本库。**

## 6.1 正式 API

按 `contracts/FLOWS-API-BASELINE.md` 和 `contracts/openapi/flows.yaml`
使用真实 Operation：

-   `GET /auto-jobs/definitions?domain=fabric`
-   `GET /flows/bindings?domain=fabric`
-   `PUT /flows/bindings`
-   `POST /auto-jobs/executions`
-   `GET /auto-jobs/executions/{execution_id}`
-   `GET /auto-jobs/executions/{execution_id}/logs`
-   `POST /auto-jobs/executions/{execution_id}/cancel`

参数和响应以冻结契约为准。共用 Project Adapter 传递认证、`X-Project-ID`
和必要的 `X-Deployment-ID`。Namespace 由服务端映射。Fabric 不持有 Kestra
凭据，不调用原生 Kestra API。

## 6.2 Definition / Binding

Fabric 读取 Task Definition： - task_key； - input_schema_version /
output_schema_version； - input_schema / output_schema； -
target_types； - required_permissions； - capabilities； -
documentation_ref。

项目 Binding 固定
task_key、flow_id、flow_revision、binding_revision。执行使用固定
Revision，不自动跟随 latest。Binding 更新遵守 Flows If-Match。

当前 `fabric.adapter_check.v1` 仅是 Adapter 验收任务，不代表已有
ZTP、NOS、NVUE、RoCE 或 DMS 业务任务。真实任务必须注册
Definition、Schema、Flow Revision 和 Project Binding 后才可启用。

## 6.3 脚本文件

脚本由 Flows Namespace Files / Flow FILE input 管理。Fabric 只选择并引用
path、server-issued file reference、revision、SHA256 和适用 Task Key /
Flow。

执行必须使用固定版本，不能使用 latest。Fabric
不复制脚本字节到自己的脚本库。

当前没有可用 ConfigArtifact Producer 时，不传虚构
`config_artifact_id`。配置文件使用 Flows 已支持的 FILE input / Namespace
File 机制；需要扩展时先由 Flows 契约所有者批准。

## 6.4 批量执行完整过程

1.  前端请求 Task Options；
2.  Fabric 后端读取 AutoJobDefinitions 和 Project Flow Bindings；
3.  用户选择 task_key、固定 Flow Revision、脚本版本和目标设备；
4.  Fabric校验设备项目关联、真实身份及所选任务能力；尚无实施进度不阻断首次只读发现或适用ZTP；
5.  Fabric 按 Model Revision、NOS、Capability 和 Task Definition
    校验适用性；
6.  按 Input Schema 校验参数；
7.  按参数兼容性拆分同质批次；
8.  前端预览目标、脚本版本、参数和不适用原因；
9.  用户确认；
10. Fabric 后端调用 Auto Jobs `launchAutoJob`；
11. 每个同质Batch对应一个Keel Execution，保存执行引用和稳定目标映射；`launchAutoJob`返回HTTP 200 KeelExecution不是批量业务完成。
12. Flows 执行脚本并返回设备级结果；
13. Fabric 按稳定 Asset CI ID 映射 Output；
14. Fabric 触发设备回采；
15. 根据真实发现/实施/必要核查更新Fabric权威进度，自动落对应CMDB事实并同步读侧投影；不以Flow成功直接标记完成。

幂等：每批使用固定 request_id /
Idempotency-Key。提交超时先查询原请求/执行引用，不盲目重复启动。重试是新的业务执行，只选择失败设备，且仅在
Task Definition 声明支持时开放。

## 6.5 首批业务任务（待注册，不代表当前已存在）

  Task Key 建议                    用途
  -------------------------------- -----------------------------------
  `fabric.cumulus_ztp.v1`          Cumulus ZTP / Bootstrap
  `fabric.nos_install.v1`          ONIE / NOS 安装（首期设备需要时）
  `fabric.nos_upgrade.v1`          NOS 升级
  `fabric.switch_initialize.v1`    初始化脚本和基础配置
  `fabric.switch_port_config.v1`   端口配置
  `fabric.switch_underlay.v1`      Underlay / BGP / BFD / Routing
  `fabric.switch_roce_qos.v1`      PFC / ECN / Queue / Buffer
  `fabric.switch_collect.v1`       设备配置和状态回采

每个 Task 必须定义真实 Input / Output Schema、target
type、适用能力、权限、supports\_\*、Flow Revision 和 Project
Binding。Output 必须逐设备包含稳定
asset_id、状态、当前步骤、实际配置摘要、错误码和证据引用。

------------------------------------------------------------------------

# 7. Cumulus ZTP / NOS / Initialization

## 7.1 阶段区分

-   ONIE / NOS Install：设备尚未运行目标 NOS 时安装；
-   NOS Upgrade：设备已有可管理 NOS 时升级；
-   Cumulus ZTP：Cumulus Linux 启动后执行 Bootstrap；
-   Baseline Initialization：纳管后注入基础管理配置；
-   Network Configuration：端口、Routing、RoCE 等网络配置。

按设备真实初始状态选择流程，不要求每个项目执行所有步骤。

## 7.2 Cumulus DHCP ZTP 流程

按目标 Cumulus Linux 版本的 NVIDIA 官方文档实施：

1.  管理接口 eth0 发起 DHCP；
2.  DHCP Server 分配管理地址；
3.  DHCP 响应 Option 239 提供 Bootstrap URL；
4.  设备请求 URL 并携带 Cumulus 设备身份 Header；
5.  Bootstrap 服务按设备身份返回固定版本脚本；
6.  脚本包含 `CUMULUS-AUTOPROVISIONING` 标记；
7.  Cumulus ZTP 在设备本地执行脚本；
8.  返回码 0 表示脚本执行成功；
9.  Fabric 关联设备身份、脚本 Revision、退出码和后续回采结果。

官方参考：\
`https://docs.nvidia.com/networking-ethernet-software/cumulus-linux/Installation-Management/Zero-Touch-Provisioning-ZTP/`

Option 239 是适用 Cumulus 版本的机制，不套用其他 NOS。

## 7.3 Bootstrap Service

Flows Namespace File 的 file_ref 不是交换机可访问 URL。需要设备可访问的
Bootstrap 下载入口：

-   ZTP Batch 创建时为每台设备生成短期高熵 Token；
-   Token 绑定 Asset CI、ZTP Batch、Profile Revision、固定 Flows File
    Revision / SHA256 和过期时间；
-   数据库只保存 Token Hash；
-   Bootstrap Manifest 生成设备到 URL 的 DHCP Option 239 映射；
-   交换机通过管理网络访问 Bootstrap URL；
-   Fabric 验证 Token / 设备身份，从 Flows
    固定文件版本读取脚本并流式返回；
-   设备执行后回传退出码、Serial、Base MAC、NOS Version 和时间；
-   Fabric 校验 Token 绑定身份后更新对应设备结果；
-   Token 过期、身份不匹配、下载失败、非零退出码显示明确原因。

公开 Bootstrap Endpoint 不使用浏览器 Session Cookie，只使用短期
Token；限制有效期、下载次数、文件大小和速率。管理网络必须可访问该服务。

DHCP Server 由现场实际系统提供。没有 DHCP API 时，Fabric 生成对应
Provider 的配置片段，由工程师发布后确认；不能把生成配置片段显示为 DHCP
已自动生效。

## 7.4 ZTP 前后端交互

前端：选设备、选 Profile、选固定脚本版本、生成 DHCP Manifest、确认 DHCP
发布、创建 ZTP Batch、查看设备时间线和结果。

后端：读取 CMDB 设备与身份、校验 Project / Deployment、读取 Flows File
Revision、生成 Token / Manifest、提供 Bootstrap Download /
Callback、调用Auto Jobs、映射结果；成功发现且稳定CI关联后自动记录网络实施中并同步投影。

------------------------------------------------------------------------

# 8. 网络配置拉齐

## 8.1 配置域

首期按真实设备族支持： - Switch Baseline； - Switch Role / Plane； -
Interface / Port； - Underlay / Routing； - QoS / RoCE Lossless； -
Overlay（项目确实使用时）； - DMS Multi-Plane（设备和版本真实支持时）。

型号能力从 CMDB Model Catalog 读取。Fabric Profile
只定义网络配置策略、参数和适用范围，不复制型号字段。

## 8.2 Profile Revision

Profile 包含： - 类型； - Revision； - 适用厂商/型号/Model Revision； -
NOS / NVUE 版本范围； - 设备 Role / Port Role； - 参数 Schema； -
参数来源； - 关联 Auto Job Task Key； - 发布状态和变更说明。

发布后的 Revision 不原地修改。修改产生新 Revision。Profile
不保存脚本字节，脚本引用 Flows 固定文件版本。

## 8.3 当前值、目标值和差异

明确区分： - CMDB 已知工程事实； - Fabric Network Intent / Profile
目标； - 最近设备实际回采； - 本次任务将执行的差异。

结果： - 已符合目标：无需下发； - 需要调整：可以创建实施任务； -
信息不足：显示缺少事实/参数； - 不支持：显示 Model / NOS / Adapter
依据； - 未采集：不能当成符合或失败。

设备配置按 Model Revision、NOS、Role、Port Role 和 Profile
展开设备级参数，不能向所有设备推同一份静态配置。

## 8.4 Port Configuration

按首期设备族支持 Admin State、Speed、FEC、Breakout、MTU、Interface
Description、Port Role、LAG / MLAG（适用时）。端口物理身份和端接关系来自
CMDB，Fabric 只编辑 Port Intent 和网络配置参数。

## 8.5 Underlay / Routing

按 Blueprint / Profile 组织 ASN、BGP Peer / Peer Group、BFD、Route
Policy、ECMP 和 IP Assignment 引用。IPAM 只读。不能从物理连线自动猜 BGP
邻居参数，缺少 ASN / Peer / 地址 / Route Policy 时显示缺失项。

## 8.6 RoCE / Lossless

输入： - Plane / Network Domain； - 交换机角色； -
端口用途（服务器下联、Spine 上联等）； - 端口速率、MTU、设备能力； -
Traffic Class / Priority Mapping； - PFC Priority； - ECN Policy； -
Queue / Priority Group； - Buffer Pool / Buffer Allocation。

流程： 1. 选择 Plane / 设备组； 2. 从 CMDB 物理连接和 Fabric Port Intent
确认端口用途； 3. 按 Model Revision / ASIC / NOS / Adapter 确认能力； 4.
选择 RoCE Profile； 5. 展示设备级参数和当前差异； 6. 通过真实 Flows Task
批量执行； 7. 回采 PFC / ECN / Queue / Buffer 实际配置； 8. 更新 CMDB
Observation及必要类型化领域事实；9. 更新Fabric设备实施活动/完成依据并同步读侧投影。

Fabric 负责交换机侧配置和设备级基础核验。端到端 RoCE 性能由后续
NetworkTest / NCCL 验证。

------------------------------------------------------------------------

# 9. 设备回采与 CMDB 富化

## 9.1 已有类型与实际缺项

| 设备数据 | 当前正式类型/所有者 | 实施约束 |
| --- | --- | --- |
| Serial等外部身份 | `identity.external_ref` / `CmdbIdentityKey` | CMDB身份调和后关联原CI，不能覆盖已确认冲突身份 |
| NOS/软件版本 | `network.switch_software` / `CmdbSoftwareObservation` | 当前值仅有software_family/version/component_ci_id；不能额外塞入未定义的配置字段 |
| Interface MAC、运行状态、实际速率 | `network.interface_state` / `CmdbInterfaceStateObservation` | 当前值仅有interface_id/mac_address/oper_state/oper_speed_bps；interface_id必须是Interface CI，不能填Port CI |
| LLDP明确双端邻接 | `network.adjacency` / `CmdbAdjacencyObservation` | 当前值为local_port_id/remote_port_id/protocol/valid_from/valid_to；是邻接观测，不是Cable事实 |
| Port/Interface登记、能力及明确归属 | 原端点领域服务/生成类型 | 复用实际适用命令；Expected模板不是实物发现，Breakout必须有实际依据 |
| Base MAC | 对应实际Interface/网络功能身份 | 不当成Asset永久主键，不伪装设备SN或通用ExternalRef |
| Admin State、FEC、MTU、实际Breakout、NVUE独立版本、管理可达性等 | 按真实首期消费者核对；现有上述Observation值不覆盖所有字段 | 必要时在原CMDB受控Schema/领域服务/投影做最小类型化兼容扩展，并与实际回写一起实现 |
| BGP/BFD、PFC/ECN/Queue/Buffer配置、Applied Config Revision/Hash/Ref | Fabric业务及源证据已有明确归属，但当前CMDB网络类型/物化投影尚不完整 | 目标Intent留Fabric；供下游消费的实际字段/引用按需扩展原契约，不自造field_path或大JSON兜底 |
| 高频Pause/Drop/Queue Depth/Latency等 | Monitor/TSDB边界 | 不写CMDB高频时序，不假称当前Monitor已接入 |
| 完整Running Config/CLI输出 | 对象存储/已有Flows文件能力 | 保留Hash/授权证据引用，CMDB不复制大文件/长日志 |

Fabric不是CPU/GPU库存权威，不借hardware.inventory写入其无权维护的服务器组件。设备采集到IP只能与正式IPAM分配对照，不能通过接口状态观测绕过IPAM赋址/冲突/Revision规则。

## 9.2 Observation Bulk：以真实契约为准

复用 `POST /api/v1/cmdb/observations/bulk` / `cmdbIngestObservations`：

- 请求：`CmdbObservationBulkCreate`；每批 **1–200 items**，不是1000。
- 当前成功响应：**HTTP 200 / `CmdbObservationBulkResponse`**，含batch_id和逐项 `CmdbObservationResult`，不是202/通用BulkResult/异步Job ID。
- 必需元数据包括project_id、source_system、collector_id、collector_version、observed_at、source_revision_id、evidence_ref、schema_version=`cmdb.observation.v1`、source_sequence（允许null）、payload_hash、authority_policy_revision及items。Deployment按实际范围传递，每项还保留自己的时间和证据。
- 逐项状态为 `accepted / candidate / conflict / historical / rejected / duplicate`。HTTP200只表示本批处理返回，candidate或accepted字面值均不能代替对应领域事实已落库的验收；重复回执恢复原结果，不重新执行设备操作。
- 先读取现有 `GET /cmdb/authority-policy` 的不可变策略版本。当前公开Producer创建只注册manual；本任务必须接入正式Fabric来源与字段授权，不能手填source_system=fabric冒充授权，不能拿manual注册绕过。

**当前bulk多数合法结果仍默认candidate、仅留存，网络字段没有全部自动物化。** 本任务必须把确定身份、来源权威、类型/时序正确且无冲突的结果经CMDB领域服务自动落正式事实；只有真正歧义/冲突保留待处理，不能要求工程师逐条确认所有采集记录。关键事实留在candidate就不能宣称回写/设备完成。

## 9.3 Observation Mapper与确定性落库

Fabric使用既有Adapter产物作确定性映射，不复制CMDB权限/权威裁决：

1. 固定实际任务Output Schema及设备/NOS适用范围，引用原始结果和证据。
2. 用稳定CI/Interface/Port身份批量关联，预加载必要映射，避免逐条SQL/HTTP查找。
3. 使用现有`CmdbObservationItem`及字段组的命名类型；校验单位/枚举/时间，保留来源身份和策略版本。
4. 生成hash并按200项以内批量提交；未变化数据不反复制造新的设备执行。
5. CMDB负责权威/人工锁/幂等/顺序裁决及领域写入。Fabric保存结果引用、失败目标与恢复游标，不复制Observation History。
6. 对正式落库的确定结果按设备推进业务；对真实冲突提供可读差异，不把整批置为人工审批。

有实际消费者但缺字段时，在 `contracts/openapi/cmdb-facts.yaml` 原类型及对应领域服务中定义最小兼容扩展，经治理/生成/实际调用验证再用；`cmdb.yaml`保持引用入口，不在两个文件复制Schema。没有具体消费者的字段/接口不提前建设。

## 9.4 保留规划、顺序和空值语义

- planned/expected/observed/verified分别保留，型号辅助不覆盖实例已确认值；SN/NOS/端口up不将整资产改为verified。
- 新采集记录实际observed；verified需要真实授权核验记录，当前直接JSON自报verified会被拒绝，不能删掉该判断假装核验通过。
- `CmdbValueState`只有 **VALUE / UNKNOWN / NOT_OBSERVED / EXPLICIT_CLEAR / SOURCE_UNAVAILABLE**。`not_applicable`属于具体任务/检查结果，不是可提交的ValueState。
- 缺字段不主张新值，采集失败/来源失联不删除已有事实。当前策略不允许任意EXPLICIT_CLEAR；不能用空字符串/null绕过正式清除规则。
- 同一原请求/幂等键重试恢复原回执；同来源版本/序号不同内容是实际冲突。只在同Producer的可比较序列内排序，opaque sequence不能跨源按字符串猜大小；旧观测保留历史，不回退当前。
- CMDB人工锁、身份矛盾和字段权威仍有效；其余无歧义内容自动落库，不新增通用可信度阈值、第二权威引擎或全项目入库门禁。

## 9.5 设备身份、端口与模板

交换机保持原Asset/CI；SN按厂商/设备类别/适用范围核对，Hostname/IP不作永久主键。变更/发现与原规划绑定经CMDB领域服务记录历史，不静默合并已确认的不同物理设备。

已有实际Interface/Port按稳定ID及明确所属设备关联；可确定的新端点通过CMDB正式领域命令创建/归并，不由Fabric私造CI。真正缺少批量发现归并能力时，在原端点领域补齐并生成Client，与首次采集一起闭环；不能把所有新端口永久停在unmatched。

型号Revision提供Expected能力/结构，不证明实际Port、Breakout、速率或模块已安装；实际发现保留自己的事实层。无法确定的端点/身份保留证据并成组呈现真正歧义，已确定数据照常落库。

## 9.6 LLDP与真实物理连接

LLDP按network.adjacency保留采集时间、明确双端和来源；能对照planned Connection但不自动造Cable或覆盖规划端接。未知远端不得猜CI。

当前topology.relationship虽有Schema，其关系领域物化实现不能被假定支持所有network关系；现有硬件关系命令仅支持其实际已实现类型。LLDP不能硬塞connected_to绕过专用连接域。确有现场/测试依据的实际Cable/Connection走原正式连接服务，网络邻接投影则随本任务实际消费补齐。

回采成功、Observation接收、正式领域写入、实施完成、Topology可消费分别有明确结果。只有实际事实已持久化并形成固定版本、合格交付引用后，才宣称Network Implementation已获得该事实；否则保留可恢复的写回结果/证据，不能伪造成功。

------------------------------------------------------------------------

# 10. Docker 本地集成验收

Docker 验收是 Fabric 正式集成验收环境。使用真实 Keel Fabric 后端、真实
Flows API / Kestra 执行链路、真实 CMDB Domain API
和独立测试数据库；只模拟交换机及现场基础设施。

## 10.1 容器

  容器                   用途
  ---------------------- ---------------------------------------------
  Keel API               真实 Fabric / CMDB / Flows API
  PostgreSQL             独立集成测试数据库，运行真实迁移
  Kestra                 通过现有 Flows Adapter 对接的真实执行运行时
  Mock Switch Spine      模拟 Spine
  Mock Switch Leaf x N   多台独立状态的模拟交换机
  Mock DHCP              DHCP / Option 239 测试
  Mock Bootstrap         HTTP Bootstrap URL 和固定脚本下载
  Object Storage         复用 S3-compatible 服务
  Test Runner            API / Playwright / E2E 验收

Compose 文件和服务名遵循当前仓库部署规范，不在本文虚构源码目录。

## 10.2 Mock Switch

每台设备必须维护独立状态：身份、NOS、Interface / Port、当前配置、BGP /
BFD、QoS / PFC / ECN / Queue / Buffer、LLDP、执行历史。

至少包含： - SSH Server，允许 Kestra Worker 实际访问； - CLI
Shim，实现首期脚本实际使用的命令子集； - State Store，保存状态变化； -
Read Adapter，供 Fabric 回采； - Fault
Controller，注入命令失败、超时、端口 Down、版本不匹配。

Flows 执行脚本必须真实调用 SSH / CLI 并改变 State
Store。回采必须读取变化后的状态，不能读取原始 fixture 伪造结果。

Cumulus ZTP 模拟使用独立 ZTP Agent 执行 DHCP Client、Option
239、Bootstrap 下载、脚本校验和回传。它模拟协议链路，不宣称容器运行真实
Cumulus Linux ZTP 服务。

## 10.3 E2E 场景

1.  读取 Kickoff Network Input Release，创建 Workspace；
2.  继承 CMDB 设备、端口、型号、连接和 IP；
3.  在明确标注、独立测试项目中选择8台Mock Switch发起接入，目标数量不是生产限制；
4.  通过真实Flows只读发现/适用Onboarding取得身份并关联原CI，验证这8个已接入目标显示“网络实施中”，无关设备保持规划中，CMDB读侧投影与Fabric权威记录一致；
5.  读取真实 Flows Task Definition / Binding；
6.  执行 ZTP / 初始化脚本；
7.  检查 Mock Switch 状态真实变化；
8.  执行端口 / Routing / RoCE 配置；
9.  回采 NOS / Port / QoS；
10. 按真实200项/HTTP200 Observation契约分批回写，并验证确定信息已进入CMDB对应正式领域记录，不只数candidate回执；
11. 检查planned/expected保留、observed正确追加，只有真正冲突需要处理；
12. 该目标适用实施和必要核查完成后形成Fabric完成记录，“网络实施完成”经CMDB读侧展示；
13. 生成并固定实际CMDB Revision及Fabric交付引用，Topology Network Implementation读取实际事实，原Planning快照不变；
14. 验证手动切换Topology历史快照只改变查看，不修改Fabric输入/实施记录、场景绑定或发布。

## 10.4 故障注入

设备不可达、脚本失败、NOS 不兼容、DHCP 无响应、Bootstrap URL
不可达、Flows 超时、重复回采、旧序号乱序、CMDB Observation
部分失败、进度投影暂不可用/重复事件、CI/Port真正无法匹配、LLDP与planned Connection不一致。

单台失败不得污染其他设备。失败设备按真实 Task Definition 能力单独处理。

## 10.5 Docker 与真机验收边界

Docker验证前后端交互、真实Flows/Kestra调用、脚本执行、批量任务、Fabric权威进度/CMDB投影、Observation幂等及正式落库、固定版本Topology消费和异常恢复。Mock设备来源/证据必须明确标注，不能混入真实项目或冒充生产观测。

真实硬件 UAT 验证 Cumulus ZTP、ONIE / NOS、NVUE、ASIC PFC / ECN / Queue
/ Buffer、RoCE 行为和 DMS。Docker 通过不能替代真机验收。

------------------------------------------------------------------------

# 11. Fabric API 与前后端实现映射

Fabric新API放入 `contracts/openapi/fabric.yaml` 并纳入现有Root/lint/bundle/codegen；其他模块增量在各自原契约实现。下表为真实业务消费者范围，不授权提前创建无消费者接口。

| 页面动作 | Fabric业务能力 | 后端行为/权威依赖 |
| --- | --- | --- |
| 进入Fabric | Workspace/Input Snapshot | 原Kickoff正式Network Release + CMDB固定Projection；缺失生产者在原模块补齐 |
| 查看设备 | Device List/Detail | CMDB稳定设备/型号/端点/位置事实 + Fabric目标Intent/接入实施进度 |
| 导入网络规划 | Import/Mapping/Apply | 解析并关联稳定ID，仅产生Fabric Blueprint/Intent，不重复写Asset/IPAM |
| 开始实施 | Onboarding/Implementation Task | 先按真实任务执行发现/接入，确定CI后产生Fabric权威接入记录；不是先写CMDB状态再允许采集 |
| 选择任务 | Task Options | 现有Flows Definition/Binding/固定文件版本及设备能力 |
| 创建预览/任务 | Task Preview/Create | 适用目标、Schema、同质批次、固定输入及真实参数；预览不启动执行 |
| 执行任务 | Launch/Execution Reference | 原Auto Jobs、稳定幂等键、KeelExecution及设备级Output映射 |
| 查看执行 | Task/Target Results | Flows按需日志/输出，Fabric记录业务影响，不复制通用引擎状态机 |
| 回采设备 | Collection | 真实任务输出归一化、稳定身份/端口关联、有来源证据 |
| 写回事实 | Enrichment | 受权Fabric Producer、类型化Observation及对应CMDB领域服务自动落库，逐项结果/恢复 |
| 展示/推进实施进度 | Fabric接入/实施/完成记录 | Fabric权威结果驱动，CMDB只读投影供资产清单/360/驾驶舱复用，不新增通用CMDB阶段写API |
| 查看拓扑 | 复用Topology | 合格Fabric交付+固定实际CMDB Revision，保留Planning参照，不开发第二拓扑产品 |

## 11.1 事务、异步与一致性

- Workspace/Input Snapshot和Blueprint/Intent在Fabric自己的短事务内保存稳定引用和版本，不将外部读取放入长事务。
- Launch先持久化业务request_id/幂等提交依据，再经原Flows逐批提交；超时先恢复原Execution，不换key重复执行。
- 接入/实施/完成结果是Fabric业务权威，按明确设备范围记录历史并用原Outbox发布消费所需摘要；不把阶段判定外包给CMDB或浏览器。
- Observation的领域写入和事实版本由CMDB自己持有事务；Fabric保存批次/逐项回执与证据引用，不直写CMDB表或假设HTTP200就是正式事实。
- CMDB进度投影失败可幂等重试，业务结果不丢、不重新下发；真正事实写入失败只影响该目标依赖的完成判定，不回滚其他设备已成功事实。
- 后台同步/恢复复用现有Jobs/Outbox，不新增Scheduler、Worker平台或自研Secret Manager。

## 11.2 前端与路由约束

前端使用生成的Fabric API Client；跨模块复用当前生成Client。CMDB资产页面仍以CMDB API为唯一事实/进度摘要来源，Fabric页面展示Fabric自己的权威业务记录，Flows详情按需读取。

DeviceScopeSelector只传稳定目标；TaskOptionSelector读取真实任务；Binding/File选择固定版本；参数表单来自实际Input Schema；批次预览显示真实设备差异；实施主进度与Flow执行、接口up/down、事实类型分别展示，不堆叠内部状态作为用户审批。

Query Key包含操作人/授权版本、Project/可选Deployment、Workspace、Input Snapshot/Release/CMDB Revision、适用筛选与窗口。分页/选择/跨视图ID保持版本一致，旧范围请求取消；切换项目不复用旧缓存或后台任务作用域。任务在离页后仍由已有后端机制持续，前台离页停止高频轮询，不以关闭页面取消执行。

UI继承全局Design System、Component Stack及本任务书专业信息架构；复用shadcn/Radix/Table/Sheet/Dialog/Toast，不重做组件库。默认突出设备范围、当前活动、真实差异及需要处理的例外，来源/原始日志/Hash按需展开；不删除已有功能、不用大段技术说明挤占操作区。

------------------------------------------------------------------------

# 12. 开发阶段与交付

保留F0–F9原业务实施顺序与范围；下列阶段只调整与当前契约、进度归属和真实依赖有关的约束。连续完成有意义的纵向闭环，不按文件/单接口碎片化拆任务。

## F0 --- Repository / Contract / 数据承接就绪核对

只读按需核对当前代码/路由/生成Client、权限、迁移、Jobs/Outbox和本任务适用设计，复用已确认上下文；Map/Dependency Matrix记入本任务书或HANDOFF，不另造架构规范。

明确§0.3实际缺口：Network场景发布、Fabric Input路由、正式Producer/自动物化、项目进度读侧、真实业务Flow及Topology实际周期。采用Governance§14.6的已确认归属，**不先设计/建设通用CMDB Stage Progress域**。

退出：第一批设备/NOS/任务与Docker范围、真实API差异和首个闭环清楚。真机条件不齐只影响硬件验收，不阻断无关开发，也不伪报UAT通过。F0不写业务代码。

## F1 --- Fabric Workspace / 固定输入闭环

在原模块补齐正式Network Input Release和既有fabric-input路由；实现Fabric首批OpenAPI/Client/Workspace、Input Snapshot、范围/Revision/Hash/分页及消费回执。IP依赖按Release声明，不强制所有地址和网络Intent先齐。

前端接现有Sidebar项目入口/Topbar/权限，展示继承设备及必要缺口。退出：真正已发布Network Release和精确CMDB Revision能够创建工作区，不复制资产/IP、不伪造Release或fallback latest。

## F2 --- Network Plan / Blueprint

实现原规划导入/映射、稳定Device/Port关联、Plan Revision、Plane/Tier/Role/Group/Port Intent及Diff。前端按专业工作台实现导入、编辑、矩阵和架构联动，不改物理事实。

退出：数据驱动多Plane/Tier，Intent归Fabric；缺Fabric自身意图不把工作区或无关设备锁死。型号规格复用锁定Revision，不从当前样例推规则。

## F3 --- 真实发现接入 / 实施进度 / 首次事实回写

复用现有Flows底座，注册首个必要只读采集或适用Onboarding任务的真实Definition、Input/Output、Flow与项目Binding；该最小调用不等待F4全部任务工作台完成。

接通正式Fabric Producer、稳定身份关联、无歧义网络事实自动进入原CMDB领域服务、Fabric正式接入记录及CMDB只读进度投影。前端“开始实施”发起任务，发现并确定关联后才显示网络实施中，不增加全量人工确认。

退出：一台或一个小批设备真实发现→原CI→正式事实→实施进度纵向闭环；原生命周期/规划历史不改，投影暂不可用可恢复，不阻断首次发现。真实冲突仅影响其目标。

## F4 --- Flows 批量业务任务工作台

在F3最小任务基础上完成Definition/Binding/File Provider、Task Options、Preview、Batch Planner、AutoJobLaunch、KeelExecution及逐设备Output映射。

前端提供固定版本、Schema参数、目标/批次差异与执行详情。退出：真正调用Flows，200 KeelExecution只代表提交结果；不重建执行平台、不把adapter_check当实施。

## F5 --- Cumulus ZTP / NOS / Initialization

实现原ZTP Profile、Bootstrap Token/Manifest/Download/Callback、适用DHCP Option239、NOS/初始化任务、身份/版本回采和设备时间线；机制按真实NOS/版本能力启用。

退出：Docker的DHCP→Bootstrap→Script→Callback真实改变Mock状态并回采；真机Cumulus UAT独立记录，未提供硬件时明确待验收，不把模拟器称为硬件支持。

## F6 --- Baseline / Port / Routing

实现Profile Revision、Model/NOS能力匹配、设备级参数、初始化/端口/Routing真实Flow任务、回采和类型化领域写回。

退出：不同设备展开正确参数，确定事实正式落库；活动进度由Fabric驱动，不把CMDB投影写入当通用执行准入。

## F7 --- RoCE / Lossless

保留原RoCE Profile、PFC/ECN/Queue/Buffer、端口用途、实际设备任务及回采比较。所需实际配置字段若缺，按§9在原CMDB受控类型/领域/投影作必要增量，不自造field_path或存大JSON假装完成。

退出：Mock设备配置真实变化、回采逐项核对、必要事实可消费；不支持能力明确，无证据不宣称无损/性能或DMS已适配。

## F8 --- 实施完成 / 固定实际版本 / Topology网络实施消费

在前述回写基础上完成重复/乱序/局部失败恢复、Fabric目标完成记录、CMDB进度读侧汇总及固定实际Revision/交付引用。

按原Topology契约扩展真实Network Implementation消费，明确规划参照与实际事实，不混版本、不重写五视图、不能只解除stage保护。

退出：必要事实不再停在candidate；仅适用目标满足必要实施/核查后显示网络实施完成，历史规划不变；Topology查询到正式持久化实际事实。

## F9 --- Docker全链路与真机边界验收

保留原Compose/独立数据库/8台Mock Switch、DHCP/Bootstrap、真实Flows/Kestra、CMDB/Outbox及故障注入。Playwright覆盖接入、批量任务、回采、事实/进度查询、历史版本和Topology跳转，不复测全仓GPU关系模型。

退出：8个测试目标完成适用ZTP→配置/Routing/RoCE→回采→正式事实→完成记录→Topology；单台失败不污染其他目标，投影同步失败可恢复，重复/乱序不重复执行或回退事实。真机UAT仍为最终验收独立条目，不用Docker结果代替。

------------------------------------------------------------------------

# 13. 最终验收标准

-   从真实 Kickoff Network Input Release 创建 Workspace；
-   CMDB 设备、型号、端口、连接和 IP 被继承，不复制主数据；
-   Network Plan / Blueprint 只保存 Fabric-owned Intent；
-   真实发现并确定关联原CI后显示“网络实施中”，单纯点按钮或预览不伪造进度；Fabric为权威，CMDB读侧一致；
-   Asset Lifecycle 不因 Fabric 开始而改变；
-   Flows 真实执行脚本并映射到设备；
-   Cumulus ZTP / NOS / 初始化 / Port / Routing / RoCE 按真实能力启用；
-   每台设备执行结果独立可追踪；
-   正式Fabric Producer及字段权威有效；回采按200项/HTTP200的真实契约提交，确定结果自动落正式领域事实，不只留候选；
-   planned / expected 不被 observed 覆盖；
-   重复、乱序、部分失败和身份不匹配有正确处理；
-   仅该目标适用实施/必要核查和正式事实落库满足条件后，Fabric形成“网络实施完成”记录；不是Flow SUCCESS或投影更新成功即完成；
-   Topology Stage B 查询到 CMDB 已持久化的实施事实；
-   Docker E2E 可重复运行；
-   至少一个真实交换机设备族完成真机 UAT；
-   未验证能力明确标记 UNKNOWN / UNSUPPORTED，不宣称已适配。

------------------------------------------------------------------------

# 14. Codex 执行顺序与本次修订边界

1. F0只读按需核查当前权威、已确认实现及§0.3缺口，Map/依赖记录复用本任务书/HANDOFF，不重复全包审查。
2. 采用已确认的事实/生命周期/实施进度归属；先落实真实消费者需要的API差异，不建设通用CMDB阶段状态平台。
3. F1在原Kickoff/CMDB补齐正式Network输入与固定版本读取，随真实Fabric工作区实现OpenAPI、权限、Client和页面。
4. F2实现Network Plan/Blueprint，仅管理Fabric Intent。
5. F3通过最小真实Flows任务贯通发现→稳定CI关联→受权自动落库→Fabric网络实施中→CMDB读侧，不制造必须先有进度才允许发现的循环依赖。
6. F4完善批量Task Options/Binding/File/Preview/Execution映射，F5实现适用ZTP/NOS/初始化，F6–F7完成网络配置和RoCE。
7. F8落实完成判定、新固定实际Revision及合格交付、Topology网络实施周期真实消费；保留原Planning历史及冻结视觉。
8. F9完成Docker全链路与故障恢复；真机UAT按实际目标独立核验，不模拟通过。

每个有意义的阶段同时处理输入、API、后端、必要前端、真实依赖和验收；不只交页面/接口清单/假成功，不以架构完美追加当前任务不用的系统。

严格复用现有项目隔离、Go/pgx/sqlc/goose、Jobs/Outbox、Flows/Secret/存储及共享UI。保留用户改动和已交付功能，按任务修改原契约；首次关系深入验证后由代码保证，只验证本轮受影响的真实消费，不每页重审整个GPU模型。不新增无意义地址限制、全项目验证门禁或重复审批。

只有真正影响正确性的设计冲突/缺失信息才暂停对应部分并说明；普通兼容修复随实现闭环，不反复等待用户许可。每个可独立验收阶段记录HANDOFF并按项目要求提交相关文件，不混入无关改动，不擅自推送。

**上次任务书修订的历史操作边界：当时仅是约束校准，不自动启动F0或后续Fabric开发、不创建HTTP接口/表/迁移或修改业务数据。实际启动阶段以用户后续指令为准。**

**最终结果：Fabric权威组织批量实施、设备进度及完成判定；Flows真实执行；CMDB保留统一身份/规划/实际工程事实、固定历史和可重建进度读侧；Topology按合格实际版本消费。当前已有与本任务待实施必须始终区分。**


## 当前实施交接（2026-11-16，用户已另行授权启动）

前文“本轮仅约束校准”记录的是该任务书上次修订边界，后续用户已明确授权开发并接入AI。当前首段实现状态见仓库 `contracts/FABRIC-API-BASELINE.md` 及最新HANDOFF：设备版Network Release、固定输入工作区、五类现有事实分区、初始Plane/Role意图及独立AI建议/诊断入口已落地；不能将此标为F1全部分区或F2–F9完成。IP Plan固定提交/消费、真实发现/事实/进度闭环及配置实施仍按原路线继续，不增加无关前置平台、不改冻结CMDB/Topology主体。

### 后续实施增量（2026-11-16）

用户随后要求主体优先、AI不作卡点。首个Cumulus只读发现→原CI→CMDB正式观测→网络实施中及统一Asset/List/360/驾驶舱投影已实现，连同Group/Port Intent、Diff、CSV/XLSX意图导入和固定Flows任务/批次/后台结果工作台。当前Fabric0.2.0/CMDB1.6.0、Flows2.2.0兼容Binding CAS；细节/真实证据/未完成范围唯一记录在contracts/FABRIC-API-BASELINE.md当前增量及HANDOFF置顶。不把Docker命令fixture称真机UAT，不将Flow成功判完成，不宣称ZTP/配置/Routing/RoCE/F8实际交付及整个Fabric已完成。


### 当前实施交付回执（2026-11-16，取代上方旧阶段“下一步”）

实现提交 `e9e8ef1`，前序ZTP提交 `96204d5`。当前正式契约及边界唯一入口为 `contracts/FABRIC-API-BASELINE.md` 最终配置/交付增量与HANDOFF置顶；不复制另一份字段/API规范。

| 路线 | 当前实际交付 | 真实验收边界 |
| --- | --- | --- |
| F0–F4 | 设备版正式Network Input、固定Workspace/Plan、意图/差异、辅助AI、原CI发现及原生Flows批量工作台 | 原阶段证据；IP依赖发布不因设备版通过而变完成 |
| F5 | 已运行支持NOS的Cumulus固定文件Profile/DHCP239/脚本/回调/事实关联 | 8台独立状态Docker实际协议链通过；ONIE镜像安装/NOS升级适配及硬件UAT未冒充完成 |
| F6 | Baseline/Port/Routing/BFD的版本化策略、参数/差异/审批、原生任务、实际回采与类型化落库；BFD时序可录入 | 8台Baseline/Port、6台适用Routing/BFD；已有目标不重复下发，不适用上下文不阻断有效目标 |
| F7 | NVUE5.16按兼容ASIC应用RoCE预置，回采PFC/ECN/TC映射/Buffer及正式事实 | 6台真实状态变化/读回；不是任意ASIC调参、端到端无损性能或MLAG通用适配的验收 |
| F8 | 显式适用目标完成记录、统一读侧进度、固定实际Revision/合格交付、Topology实际周期与Planning返回 | 8台明确完成；16条精确LLDP观测、down端口、旧实际快照/Planning不变；只提示受影响目标的输入/Plan变更，不新增状态门禁 |
| F9 | Docker协议/原生Kestra/CMDB/前后端闭环、逐设备故障隔离和结果重接收 | SSH不可达/超时/命令失败/NOS不符与正常目标并存；1440/1920真实浏览器、五工作区实际上下文、配置草稿表单和历史返回通过；硬件UAT仍须真实目标条件 |

正式证据：`docs/qa/fabric-completion/`。正式契约当前Fabric0.5.0/CMDB1.7.0/Topology1.7.0/Flows2.3.0，Kickoff1.11.0不变。生成/客户端编译/漂移、goose空库至68、独立数据库领域/权限/幂等/历史、前端TS/ESLint/构建通过；API lint零错误、124警告。未宣称万级生产SLO。

**不得将本回执改写成所有条件任务书100%或真机通过。** 当前交付闭环适用于已安装支持Cumulus的设备版输入；ONIE/NOS初态及镜像条件、IP依赖的上游正式发布、其他NOS/ASIC/MLAG适配、实机ASIC与现场物理UAT仍按其真实条件处理。缺少这些条件不影响已交付的设备版流程，也不得扩大成强制全项目预检。Provision和独立Acceptance继续保持模块边界。
