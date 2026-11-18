# Keel Provision 全栈实施设计与开发任务书

Keel V2.1.8 · Phase 8 · 2026-11-18 仓库基线

Provision 负责项目内的裸机装机与 GPU 节点交付。首期用一个经确认的真实服务器/BMC、启动路径和镜像，贯通开局交接、身份发现、装机、软件基线核验、CMDB 回写及固定版本交付。完整产品方向仍涵盖计算、存储、管理服务器及具备厂商实施证据的 NVL72 托盘。Fleet 持续运维、Validation/Acceptance、NetTest、NCCL 和 Monitor 通过交付事实接续开发。

本任务书定义实施顺序和验收边界。HTTP 字段和操作以 [OpenAPI 聚合入口](../contracts/openapi/openapi.yaml) 与生成客户端为准。Keel V2.1.8 是设计包版本。涉及当前实现的判断以源文件和已验收证据为准。

## 1. 现有工程基线与缺口

| 依赖 | 当前可复用 | 开发缺口与影响 |
| --- | --- | --- |
| 项目与权限 | 工程路由和授权项目上下文、共享 API Client、统一鉴权与审计。`provision.read`、`provision.plan.write` 和 `provision.approve` 已激活，并用于工作台和计划确认。 | `provision.execute` 继续预留，等待实际设备执行接入。 |
| Kickoff 1.13.0 | 两种开局汇入同一 CMDB。已接通 `provisioning` 场景草稿、准备审核、`provision_input` 发布、精确读取、状态及可信消费回执。 | 当前使用部署提供的安装配置目录。Provision 已支持规划核对、清单冻结和计划确认，设备能力与执行授权待现场接续。 |
| CMDB 1.7.0 | 资产、型号、历史 Revision、IPAM、身份调和及批量 Observation 基础已实现。装机输入原 API 已接通 11 个固定版本分区，并校验 Kickoff 发布。 | 通用 Observation 接收可复用，Provision 仍需真实生产者绑定，以及软件观测正式接受与实际交付路径。 |
| Fabric 0.21.0 | 正式 Network Input、实施设备、地址、执行及 `GET /fabric/deliveries` 已有。Delivery 记录目标资产、规划 Release 与实际 CMDB Revision。现有 CMDB 工程进度只投影网络实施。 | 装机依据所选启动方式取对应网络证据。Fabric Delivery 的交换机目标集合不能当成装机服务器名单，也不能单独证明服务器所在启动网络已可用。 |
| Flows 2.10.1 | 通用脚本批次支持可信模块来源、项目执行配置、逐目标输入及状态、日志、结构化输出。已有 Fabric 接入和真实引擎验收。 | Provision 业务派发与结果回收待实现。`provision.adapter_check.v1` 是诊断任务。现有 SSH 脚本批次不提供裸机启动、镜像服务或设备 Agent 注册。 |
| Topology 1.7.0 | 规划与网络实施分别消费固定版本，跨视图用稳定 ID。 | `stage=installed` 当前返回 `STAGE_UNAVAILABLE`。需合格 Provision Delivery、精确实际 Revision 和明确的消费扩展才能启用，保留既有视图与边界。 |
| 启动与纳管环境 | `infra/dev/kea/` 具备 Fabric ZTP 的 Kea/TFTP 基础和隔离网络验收，可评估共用服务。 | 待选定真实 BMC、服务器装机网、启动工件、镜像及可信回报通道。交换机 ZTP 探活、租约和脚本不能作为服务器 PXE 安装证据。Fleet、Validation 等后续产品无可依赖的已交付业务入口。 |

实现依据包括 [Phase 8](00-master/PHASE-EXECUTION-AND-ACCEPTANCE.md#12-phase-8--provision)、[平台工程上下文](00-master/PLATFORM-WIDE-ENGINEERING-CONTEXT.md)、[现有交接](../HANDOFF.md) 和 [发现优先产品设计](09-future-modules/PROVISION-PRODUCT-DESIGN-BRIEF.md)。当前缺口以 [Kickoff 发布实现](../services/api/internal/kickoff/releases.go)、[CMDB 注册表](../services/api/internal/cmdb/service.go)、[Topology 阶段判断](../services/api/internal/cmdb/topology_query.go)、[Flows 任务目录](../services/api/internal/flows/catalog.go) 及 [Flows 接入基线 §11–13](../contracts/FLOWS-API-BASELINE.md#11-直接脚本批次与工程任务2026-11-18280) 为证据。

## 2. 数据来源、版本与所有权

### 2.1 正式输入与接口映射

下列 HTTP 路径相对 `/api/v1`。

| 所需信息 | 权威入口 | 使用方式 |
| --- | --- | --- |
| 开局装机目标、设备组、例外、目标配置 | Kickoff `GET /kickoff/scenarios/{scenarioKey}/releases`、`GET /kickoff/releases/{releaseId}`；`POST /kickoff/scenarios/{scenarioKey}/releases` 发布 | `scenarioKey=provisioning`。沿已接通的场景发布与回执机制。保留两种开局互斥，消费层共享同一交接。 |
| 目标资产、历史型号、预期组件、实际组件、接口及观测 | CMDB `GET /cmdb/projects/{projectId}/provision-input` | 按精确 Release、Revision、项目及可选 Deployment 分区游标读取。 |
| 授权范围、型号版本及位置佐证 | CMDB `GET /cmdb/revisions/{revisionId}`、`GET /cmdb/models/{modelId}/revisions/{revisionId}`；必要时走既有 CMDB 固定快照视图 | 以稳定 ID 读取，型号仅提供固有能力和预期结构。装机投影没有独立落位 section，落位优先用于核对或导航。 |
| 网络实施、地址及分配 | Fabric `GET /fabric/deliveries`、正式 Network Input；CMDB IPAM `GET /ipam/revisions/{revisionId}` | 只在本次启动依赖该网络时核对对应端点、地址域、分配和网络证据。用适用版本，保留规划、地址分配和实际接口观测的区别。 |
| 接收实际工程事实 | CMDB `POST /cmdb/observations/bulk`；需要时用既有身份冲突、观测审核和 Revision 能力 | 复用 CMDB owning API/应用服务。返回逐项裁决，按真实入库结果追踪。 |
| 批次执行及日志 | Flows 可信应用方法和 `/flows/script-batches`；需要注册工作流时复用既有 Auto Jobs | Provision 记录自身批次、节点、阶段输入与结果，关联原 Flows 批次或 Auto Jobs 执行。 |
| 机柜、端接与实装展示 | Topology 只读工作区 | 用户可按稳定 ID 跳转查看工程位置及布线。装机所需事实读 CMDB 原投影。 |

已发布载荷遵循 [共享 Release Schema](../contracts/schemas/cmdb-consumer-release.schema.json) 的 `provision_input`。外层固定 `release_id`、`cmdb_revision_id`、`snapshot_hash`、授权范围和来源版本。payload 包含 `device_set_hash`、`profile_catalog_revision`、可空 `compatibility_matrix_revision`、`network_dependency_release_ids` 和 `targets[]`。目标固定 `asset_id`、`resolved_config_ref`、`resolved_config_revision`、`image_ref`、`image_digest`、组引用及例外引用。引用必须由真实配置和镜像读取能力解析，缺失引用在所属模块补齐。发布时对目标集合及对应快照校验，不能以整个项目的当前资产列表替代。

装机投影要求 `kickoff_release_id`、`cmdb_revision_id`、`section`。现有 section 为 `devices`、`model_revisions`、`expected_components`、`components`、`realizations`、`slots`、`interfaces`、`ports`、`external_refs`、`observed_facts`、`observed_software_facts`。按实际流程读取所需 section 并分页，游标绑定范围、Release、Revision 及 section。消费者验证版本和快照哈希，范围或版本不符走既有错误协议，继续读取该固定版本，不隐式回退最新快照。见 [CMDB OpenAPI](../contracts/openapi/cmdb-facts.yaml)、[Kickoff OpenAPI](../contracts/openapi/kickoff.yaml) 和 [装机场景设计](05-kickoff/03-scenarios/PROVISIONING-CONSUMPTION-SCENARIO.md)。

### 2.2 数据归属与状态

- **CMDB** 持有资产与组件 CI、型号、位置、接口、端口、关系、IPAM 和正式工程事实。规划来自确认入库，型号预期来自精确 Model Revision，实际观测由授权生产者采集，核验由有权限的事实流程产生。四种事实层独立保存。
- **Kickoff** 持有装机输入 Release、目标组和例外引用。**Provision** 持有版本化安装配置、兼容性证据、Preflight、Install Manifest、节点和批次状态、验明后的交付结果。规格缺项影响需要该规格的操作。
- **Fabric** 持有网络意图、配置及交付。**Flows/Kestra** 持有作业提交、运行和日志；项目配置提供已授权执行凭据。**Topology** 只读呈现。后续 **Fleet/Validation** 消费正式交付，不创建第二套资产身份。
- 资产原 `lifecycle_state` 独立保留。Preflight、装机、基线核验和交付都是 Provision 业务状态，不能写成 CMDB 资产生命周期。需要在资产页或驾驶舱展示装机进度时，从 Provision 业务记录按原 CI 投影，沿用已批准的共享状态原则。计划快照和实际交付快照分别固定。

见 [API 治理 §14](../contracts/governance/API-CONTRACT-GOVERNANCE.md#14-交付阶段状态与消费基线2026-11-16已批准)、[CMDB 权威矩阵](04-cmdb/10-authority/GPU-CMDB-DATA-AUTHORITY-MATRIX.md) 与 [GPU 身份](04-cmdb/08-gpu-identity/GPU-CMDB-IDENTITY-AND-RECONCILIATION.md)。

## 3. 装机准备与固定 Manifest

### 3.1 发现优先的 Preflight

1. 以同项目正式 Release 选定目标，按设备角色、精确型号、启动机制、实际硬件和目标镜像分组。先做不改设备的身份和能力发现，CI 保持不变。根据真实可用证据核对系统序列号、明确的 BMC 身份、启动接口 MAC、架构和磁盘识别信息。缺少 SN/MAC 可进入准备或继续发现。身份有歧义时暂停该设备的危险动作，走 CMDB 身份核验。
2. 批量检查本次选择真正依赖的项。独立管理/PXE 网络验证该网络；经生产网启动才核查相关 Network Input、地址和适用 Fabric Delivery 或对应实施证据。机柜 U 位、非启动接口、GPU 软件包或其余服务器的网络交付缺项按实际影响报告。
3. 安装检查覆盖镜像固定摘要、实际可取、目标架构、启动能力、目标磁盘及授权。BIOS、Firmware、RAID、Secure Boot、TPM、RDMA 等按所选配置和真实适配能力检查。无兼容证据标明未知，需要明确选择适用方案。用于核对的项目规划和模板不自动转成实际硬件。
4. 每项结果带目标、规则及版本、判断、原因、时间和需要时的证据引用。只读准备结果区分通过、待核对、不适用和阻断。阻断定位到对象和操作；用户处理具体缺项或冲突，已满足的目标可分批推进。

配置按型号能力、适用兼容证据、项目默认、设备组、设备例外解析。记录实际生效来源，组级应用、例外按字段差量。用户从已有 CMDB/Kickoff/Fabric 引用选择，补充 Provision 专有的启动、镜像、磁盘和软件基线输入，避免重新录入设备、布线或 IPAM。

### 3.2 Install Manifest

固定项目及适用 Deployment、输入 Release 与规划 CMDB Revision、稳定目标 CI 与已核对身份、确切 Model Revision、配置引用与版本、镜像工件和摘要、所用启动网络与依赖版本、磁盘范围、基线、Preflight 结果、必要的批准记录和证据。Firmware/BMC/网络等条件引用按实际能力选用。Manifest 只保存执行输入、必要的不可变值及引用，复盘历史无需读取最新配置。

破坏性批次按确认的 Manifest 执行，执行前重新核对同一设备和磁盘及未解决冲突。会改变目标、镜像、磁盘或实际执行范围的变更形成新 Manifest 并仅重新核验受影响内容。可重试步骤关联原批次与固定输入，重装不改变设备 CI。

## 4. 启动、安装与运行接续

### 4.1 首条裸机执行路径

按真实硬件选定支持的 BMC、网络启动机制及镜像，在隔离实验室验证：

`身份与只读能力发现 → 确认 Manifest → 带外启动控制 → DHCP / PXE 或 UEFI HTTP Boot → 启动环境 → 确认目标盘 → OS 安装 → 首次启动 → 可信回报与安装后采集`

复用 Kea/TFTP 仅限验证与实际启动网、地址池、启动文件选项及权限兼容之后。保持 Fabric ZTP、装机网络和引导产物独立作用域，避免修改共享生产 DHCP 配置。Provision 的镜像/引导引用保留版本和摘要。镜像按支持的启动基础设施交付，不能塞进 Flows 脚本参数。Redfish、IPMI/OEM、MAAS 或其他适配按首个真实路径选择，只落实确有证据、被当前阶段使用的能力。

尚无 OS 的设备使用适用带外/引导适配与设备侧回报。设备成功启动且具备经过验证的项目 SSH 互信后，复用 Flows 脚本批次执行系统初始化、采集和基线任务。有设备 Agent 时可作为可信执行或采集通道，首期允许选用真实可用的引导回报与 SSH/只读 BMC 组合。需要的新 Agent 注册、认证、心跳、证书轮转与撤销由实际接入方案单独设计。凭据保留在已审核的执行通道，禁止进入脚本参数、日志、浏览器或普通资产字段。

### 4.2 Flows 执行边界

- 直接脚本采用已有生成请求 `ScriptBatchSubmit`，从 Provision 可信 Go 调用 `SubmitScriptBatch`，来源 `provision` 在服务端设置。使用固定脚本或工件引用、项目执行配置、`business_ref`、稳定 `targets[].asset_id`、逐节点地址和非敏感 `targets[].input`。结果通过 `ReadScriptBatch` 读取，以 `batch_id` 和节点关联身份，按声明的版本校验业务字段。超过现有逐目标和批次输入预算时按确定范围拆批。
- 需要固定工作流能力的带外/启动步骤走 Flows owning 边界，用经真机验证的实现和独立 Job Definition/Schema 复用 Auto Jobs。诊断任务、Fabric 任务、SSH 脚本和真实服务器引导分别验收。不得直连 Kestra 或创建通用执行引擎。
- Provision 保存自身批次及每个目标的固定输入、作用域、步骤状态、执行引用、错误、重试和核验结果。Flows 保存运行状态、日志与产物。返回等待确认时，先查询原批次。设备已执行但回执或回写失败时，重取结果或恢复回写，避免再次装机。对取消、恢复、暂停分别以运行时真正支持的安全边界为准。未启动目标可以隔离；已进入破坏性操作的目标不得被当成已安全中止。
- 高风险动作显示逐设备目标、磁盘或变更差异，由现有 RBAC 以及对应批准管理。业务提交有幂等键，读取按项目、部署与 CI 授权，优先沿现有分页、统一错误、审计、对象存储及状态恢复。批次失败隔离到设备，成功设备的事实与证据可继续处理。

## 5. 实际发现、软件基线与正式事实

| 信息域 | 检查与采集范围 |
| --- | --- |
| 系统与启动 | 系统型号、序列号、BMC 身份与版本、BIOS 版本、启动模式、OS 与内核；记录采集前后，不从产品名称推导。 |
| 物理组件及接口 | CPU、DIMM、盘、RAID/NVMe、GPU、NIC/HCA、DPU、PSU 等按采集器能力发现；保留稳定身份、槽位/PCIe、HCA GUID、MAC/端口等适用标识。GPU UUID、宿主/代际范围的 PCI BDF、DCGM 索引和适用 MIG 作用域遵循 CMDB 规则。支持真实 GPU/NIC/硬件关系的采集时写相应类型，不补造关系。 |
| 软件与基线 | 固定目标配置，采集实际 OS、驱动、固件、CUDA、RDMA/OFED/DOCA、DCGM、容器工具等适用项，并记录功能核验结果。针对 GPU 设备核查驱动加载、GPU UUID/数量和配置声明必需的能力。存储与管理节点只跑其角色所需基线。 |
| 机架级系统 | GB200/GB300 NVL72 使用现有机架级根 CI 与 Compute Tray 等实际目标，按厂商证据核对系统级固件、NVSwitch 和管理路径。普通单机试验不覆盖整柜。 |

硬件发现区分安装前、安装后及后续运维采集。持久保存原始报告引用、采集阶段、时间、collector 版本、证据、结构化结果与身份匹配。目标 Desired、实际 Installed、验证结论分别记录。软件核验失败时显示具体证据及恢复方式，驱动或固件不承诺统一自动回滚。

CMDB 写入使用现有生成的 `CmdbObservationBulkCreate`。认证集成身份与 CMDB 注册的 `source_system=provision`、collector、项目范围、字段授权及 Authority Policy Revision 一致。可用字段组由原 OpenAPI 决定，包括 `identity.external_ref`、`hardware.inventory`、`topology.relationship`、`software.installed`、`network.interface_state`。按每批最多 200 项提交并保存逐项结果。未知、无法采集、非适用与实际值保持各自语义。HTTP 200 只说明接收，`candidate`、`conflict`、`historical`、`rejected` 都不能计为当前正式事实。接入首期字段时须实际打通 CMDB 对应的调和、核验或正式接受动作并验证快照可读取。字段或接受能力缺项按原契约报告给 owning 模块，不直接写私表、套用 Fabric 特权或覆盖规划、模板和 IPAM。

## 6. 项目工作台与 API 实施

工作台挂载到 `/projects/:projectId/provision`，继承共享 Topbar、项目切换和 Sidebar。装机总览和装机准备已交付，后三条依赖现场的子路由保留。

| 子路由 | 主操作与展示 |
| --- | --- |
| `overview` 总览 | 当前计划/交付版本、各阶段数量、核心缺项和最近批次。进入实际可处理的下一步。 |
| `preflight` 装机准备 | 按目标组检查、配置或镜像归属、身份/网络/启动/基线缺项、可处理范围，生成并审核 Manifest。规划与实际并列核对。 |
| `pxe` 装机批次 | 目标、镜像、进度及失败设备。选中目标查看时间线、日志与装机前后发现。持久记录，离开后可恢复。 |
| `os-gpu` 系统与 GPU | 按组展示目标、实际及核验差异；运行所选基线、查看真实输出、处理设备级失败。 |
| `handover` 交付 | 显示合格目标、未交付原因、实际 Revision 及交付报告。真实下游入口随对应产品启用。 |

发现结果在批次详情和共享设备抽屉呈现。抽屉展示身份、网络、硬件、软件、基线及执行历史中的适用项，沿稳定 CI 跳转 CMDB Asset 360 和 Topology。日志按选定目标、翻页或所需片段读取，工程任务详情沿既有 Flows 深链接。首期复用当前任务查询、失效刷新与读取模式；只有已有推送接口符合真实消费时才接入，SSE 和固定刷新频率不是首期契约。

页面遵循 [全局 Design System](01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md) 和 [Component Stack](01-platform-foundation/COMPONENT-STACK-AND-REUSE.md)，复用共享表格、表单与 Sheet/Drawer，持久筛选和选中对象使用项目 URL。主体展示真实工程信息、操作及结果，默认按组或异常处理，支持详情渐进展开、权限和不适用说明、加载/空/错误/部分结果、中英双语、焦点与响应式。

后端使用现有 Go 模块、项目鉴权、审计、pgx/sqlc、goose 与 OpenAPI 工具链。首期 Provision-owned HTTP 只定义被总览、目标/Preflight、Manifest、批次与节点结果、交付页面实际消费的操作。日志、已存在的事实、型号、文件及执行引用复用 owning API。定义明确请求/响应、权限、作用域、分页、失败语义和变更幂等，按 [契约治理](../contracts/governance/API-CONTRACT-GOVERNANCE.md) 入 `contracts/` 并生成 Go/TS；已实施的装机准备接口见 [Provision OpenAPI](../contracts/openapi/provision.yaml)。对设备和日志的读权限与预检、执行、批准分开，传递当前项目范围，后台采用持久化范围，不依赖当前页面所选项目。所有正式操作可追溯到操作者、目标、输入版本、审批、执行及结果证据。

## 7. 首期交付、下游及暂缓范围

Provision 对符合首期配置的目标完成身份核验、真实启动/安装、实际采集、适用功能核验以及必要 Observation 正式落地，才可形成交付。业务可用「待准备、执行中、待核验、已交付」表达主进度，具体 PXE/安装/基线步骤和失败原因下钻。部分成功只包含合格目标。Flows/Kestra 任务状态不可替代交付条件。

交付保存适用项目、目标稳定 CI、输入 Release/规划 Revision、冻结 Manifest、逐目标核验与证据和精确实际 CMDB Revision。Provision 持有交付对象；用 CMDB owning Revision 能力捕获实际事实。交付 API 与 Topology Installed 对接必须同时有正式消费者和实际投影。Topology 复用同一事实源，按授权交付覆盖范围呈现实装数据，以明确标记的原规划版本作对照，不能拿旧阶段、任务成功或任意最新版充当实装交付。见 [Topology 消费契约](../contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md)。

Fleet 后续可基于 CI/交付引用接续纳管，复用 Asset 360 和既有工程事实；后续产品负责持续心跳、监控、健康、配置和设备运维。Validation/Acceptance、NetTest、NCCL 使用固定交付及硬件、PCIe、NIC/RDMA、GPU 和软件证据实现各自核验。首期交付既不要求已建成 Fleet/Validation，也不生成它们的状态。持续 BIOS/BMC 配置、固件升级和批量变更作为后续能力，从厂商能力、安全差异预览、审批、回读及审计闭环着手；首期仅使用当前装机路径必需且已验证的 BMC 操作和版本采集。

## 8. 实施顺序和阶段验收

| 阶段 | 交付 | 必须验收 |
| --- | --- | --- |
| P0 实验室确认与实施映射 | 确认一个真实目标、BMC、安装网、可信回报、镜像和软件基线。以 §1 的现状为工作清单。 | 具备真实目标前可完成契约接线、安装准备和隔离联调；只有真实硬件验证后才能冻结厂商过程并宣称首族支持。 |
| P1 装机输入与准备 | 打通 Kickoff 正式发布/读取与 CMDB 固定装机投影、预检、冻结 Manifest、项目页面及相应权限。 | 真实项目发布可读；精确版本、目标、快照哈希匹配；跨项目和错版本拒绝；可定位某个目标真正缺的启动条件。 |
| P2 裸机安装与发现 | 一个真实路径，批次、启动控制、装机、首次启动、发现与正式回写。 | 实际启动并安装；核对原 CI、镜像、节点日志与结果；至少覆盖身份冲突、一个节点失败、回执重放或回写恢复。无重复装机或重复事实。 |
| P3 软件核验与固定交付 | 完成目标角色软件基线、实际回采与核验、交付快照和 Topology Installed 兼容消费。 | 真机首族有效配置；执行成功但核验失败不能交付；部分成功按真实范围显示；实际 Revision 重读一致，Planning 保持可追溯，回切保留原版本。 |
| 后续扩展 | 按真实厂商、设备族与独立产品阶段接续 Fleet/设备配置/Validation 等。 | H100/H200/B200/B300 或 NVL72 分别按实际支持范围验收。模拟、容器 SSH 或已有设备型号资料只作为对应层的证据。 |

每阶段完成后记录变更、复用与新增 API、实际版本、运行证据、已知缺项和 Git。测试针对契约生成/漂移、授权/固定版本、关键失败和重入、真实 Flows/硬件与实际浏览器操作。真实页面核验沿全局设计标准，保留真实截图；实验室结果不能宣称生产规模或全型号支持。新发现的字段或协议缺项，先定位所属模块和阻塞操作，经原契约兼容演进，避免以复制数据、扩展全项目门禁或伪造证据绕过。

## 9. 开发入口

以 [AGENTS.md](../AGENTS.md)、[文档权威索引](00-master/DOCUMENT-INDEX-AND-AUTHORITY.md)、[Phase 8](00-master/PHASE-EXECUTION-AND-ACCEPTANCE.md#12-phase-8--provision)、[现有交接](../HANDOFF.md) 与 [契约入口](../contracts/README.md) 判断当前阶段。首先复用本任务书的实际缺口清单，针对当前改动验证对应执行链。启动路径与兼容矩阵由真实服务器实验记录确定，所有模块保留原有业务权威及版本边界。

## 10. 暂缓的装机实测清单

状态 **待测，等设备或独立虚拟机到位后执行**。截至 `5150cd8`，已验证固定清单、引导工件 HTTP 读取、安装回报、CMDB 回写与固定交付等接口；Provision 集成测试使用测试工件和受控 Flows 结果。实际 PXE 安装和真实 Flows 回采仍待联调。首轮选一台目标和一套实际安装镜像，独立装机网、DHCP 配置和可清空的目标盘。

### 10.1 单台虚拟机可完成

| 待测项 | 通过判据 |
| --- | --- |
| 发布到批次 | 从同一项目的 Kickoff Release 和固定规划 Revision 冻结并确认 Manifest，创建单目标批次。前后使用同一 CI、型号 Revision、镜像摘要与目标盘。 |
| DHCP / PXE 到安装环境 | 虚拟机从网络启动，按预定 MAC 获取地址和启动文件，经 iPXE 下载该次装机工件与逐机计划，进入实际安装程序。若使用 Kea，验收独立子网内的预留生效与租约。 |
| 写盘、重启与回报 | 安装程序按固定计划写入空白虚拟盘，重启后从该盘进入新系统。Keel 收到同一目标的安装中及首次启动回报，实际管理 IP、OS 和内核可与虚拟机实测核对。保留启动和写盘日志。 |
| 真实 Flows 与正式交付 | 使用现有 SSH 执行配置调用真实 Flows，回采同一节点的序列号、OS、内核和适用软件。故意制造一次基线差异，确认不会产生交付。通过后审核并写入 CMDB，发布固定实际 Revision，验证 Topology Installed 能读该交付且原 Planning 可独立重读。 |
| 一次失败与恢复 | 演练回报丢失或重复回报，以及回采或写回的一次失败。核对恢复是否沿原节点和批次继续，是否产生重复写盘、重复事实或错误的交付状态。若暂不支持某种恢复，记录卡住的具体步骤。 |
| 逐目标隔离 | 在同一批次保留一个未完成目标，确认可只交付合格设备，未完成目标未计入交付；验证错快照和其他项目无法消费该交付。 |

可用宿主平台新建同级虚拟机。当前开发虚拟机未看到 CPU 虚拟化标志及 `/dev/kvm`，如只能在本机执行，可用单台轻量 QEMU 软件模拟。普通 Docker 容器适用于接口和采集脚本联调。

### 10.2 首个真机组合必须完成

- **带外和启动网**：核对原 CI、BMC/UEFI 启动控制、实际启动网卡 MAC、现场 DHCP/Relay 和引导文件，记录设备与启动环境版本。
- **实际镜像与磁盘**：验证选定镜像在该机型上的引导、目标盘识别与写入、从盘重启和首次启动回报。若该方案使用 RAID、Secure Boot 或其他特定启动能力，按实际配置核查。
- **GPU 与网络软件栈**：按目标配置实测驱动加载、GPU UUID 和数量、宿主 PCI BDF 及适用 CUDA、NIC/HCA、RDMA/OFED 等。NVL72 和其他机型按各自实际构型验收。
- **留存证据**：记录目标 CI、镜像摘要、安装尝试、启动/安装日志、Flows Job ID 和实测结果、CMDB Observation、Delivery ID 及实际 Revision。标注环境和结果，方便现场复盘。
