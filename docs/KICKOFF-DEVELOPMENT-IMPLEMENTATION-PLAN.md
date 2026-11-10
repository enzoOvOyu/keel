# Keel Kickoff 开发实施顺序

日期：2026-11-10。依据当前工作区 V2.1.8 设计和用户已确认边界。本文是执行与验收计划，不替代权威设计，不表示所列功能已经实现。

目标：工程资料经确定性解析及可选 Skill 辅助，形成有证据的候选；人工集中处理例外，经 CMDB 领域服务写入正式事实，再按场景校验、发布不可变版本，供 Topology、Fabric、Provision 持续消费同一套工程事实。

## 1. 当前起点与实施边界

- CMDB 基线为 `2dfc5c5`，数据库 schema 29。已有型号候选/审核/Revision、身份富化、批量规划创建、项目关联、工程事实和固定 Revision 编制读取。沿用已有验证记录，不重做整个 CMDB 审查。
- CMDB 尚缺三个正式 Release 绑定消费投影；规划创建校验不等于全部场景 readiness。分别在步骤 5、6、7 随对应发布链路补齐，不能留作 Kickoff 完成后的补丁。
- `contracts/openapi/kickoff.yaml` 当前为 `paths: {}`；`services/api/internal/kickoff/jobs/worker.go` 是已有有限并发、租约、checkpoint 的基础，不是完整 ImportJob 业务。首步补契约，第二步扩展既有任务基础。
- 外部 AI 按用户要求保持关闭：实现 Gateway 接入、Schema/证据验证和降级协议测试，不擅自发起真实模型调用。无 AI 的导入、审核、入库、合法场景发布可使用；不能据此宣布完整 Skill 验收通过。
- IP 分配按用户要求等待 Fabric 定制设计。步骤 6 纳入总计划并明确依赖，当前仅做不依赖分配策略的解析、接口匹配及契约准备，不自行确定地址池、保留地址、网关、共享地址策略或分配发布流程。
- Greenfield：不做旧数据迁移、双写、回切或旧代码审计。新增数据库结构仍须 goose 空库迁移；故障恢复采用幂等重试和显式补偿。
- 不提前开发 Topology 五工作区、Fabric Blueprint、Provision 安装、Kestra 执行、OCR、爬虫、Agent Chat 或独立知识中心。

## 2. 依赖与交付关系

| 顺序 | 完整交付单元 | 前置输入 | 向后交付 |
|---|---|---|---|
| 1 | 可执行契约与权限关联 | 现有平台、CMDB、Release Schema、Kickoff 设计 | 请求/响应、状态、权限、事务及版本边界 |
| 2 | 文件到确定性候选 | 1；S3、ClamAV、解析器、既有 worker | ImportJob、稳定 chunk、Mapping Revision、字段证据、候选 |
| 3 | 知识来源与可选 Skill | 2 的扫描/解析；Phase 1 Gateway | 已审批知识版本、受约束候选、无 AI 降级 |
| 4 | 审核到 CMDB 正式事实 | 2；语义增强可选用 3；CMDB Domain Services | 逐项决策、幂等 ChangeSet、项目关联、正式事实版本 |
| 5 | Topology 准备与公共发布闭环 | 4；固定 CMDB Revision | readiness、Topology Release、正式投影、回执及 stale 机制 |
| 6 | Fabric 输入闭环 | 4、5；**Fabric 策略确认及 CMDB IPAM 批次服务** | 精确 IPAM/CMDB Revision 对、Network Release、恢复流程 |
| 7 | Provisioning 输入闭环 | 4、5；可信目标配置/镜像引用 | 设备组、差量例外、固定目标配置、Provision Release |
| 8 | 交付验收与部署 | 各条可用链路；外部依赖按门禁到位 | 可复现验收、性能与恢复记录、实际环境部署、交接 |

主链为 `1 → 2 → 3 → 4 → 5 → 8`；`4 + 5 → 6 → 8` 和 `4 + 5 → 7 → 8` 是场景分支。编号是本计划交付顺序，不是 CMDB 主计划 P0–P6 或 GPU 专项 P0–P3。

步骤 3 遵循 Phase 4 的知识来源 → Knowledge Pack → SkillRunner 顺序，但外部 AI 验收等待不会阻塞步骤 4 的确定性路径。步骤 6 若受用户边界阻塞，继续步骤 7；Provision 仅在所选 Boot/PXE Profile 声明网络依赖时依赖步骤 6，不能全局串行。

## 3. 八个步骤的实施及退出条件

### 步骤 1　把既有设计落成可执行契约

**后端与契约**

1. 依 `05-api/API-AND-EVENT-CONTRACTS.md` §11 补齐 `contracts/openapi/kickoff.yaml` 并接入根契约，明确 Imports、Candidates、Reviews、Mapping Profiles、Scenario、Readiness、Release、ConsumerReceipt 的请求、响应、错误、分页、幂等和并发语义。
2. 复用 `contracts/schemas/cmdb-consumer-release.schema.json` 的三个 Release 和 Receipt，复用 CMDB DTO，不建立第二套 Asset/Interface/Model 类型。旧简称 `kickoff_publish_id` 对应同一个 Release ID；`fabric` 场景发布 `network_input`。
3. 将四个入口及 Admin Knowledge Sources 的每个动作对应到 API、权限、状态和失败恢复。复用既有 `kickoff.import.*`、`kickoff.review.*`、`kickoff.scenario.*`、`kickoff.release.publish`、`platform.ai.knowledge.*` 权限；确有缺项先补权威权限目录再实现。
4. 定义公开领域接口：Kickoff 调 CMDB 正式写入/校验/Revision 服务；CMDB 消费查询通过窄 Release 查询接口核实已发布记录及版本归属。由应用装配依赖，不跨模块私有表写入，不形成 Go 包循环。
5. 明确 ImportJob、候选审核、CMDB 事实、Readiness、Release、投影 freshness 是不同状态；页面标签映射到契约，不混用各文档展示用大写状态或单一 `status`。

**必须先解决的具体接口关联**

- Markdown 的 canonical 路由目前未完整给出导入列表/上传关联、正式 chunk commit、回执写入与重试的可执行 DTO。按现有操作归属补足，不让前端自行猜路由，也不把 bulk-confirm 默认当作绕过正式提交的写入。
- 基础 candidate Schema 的 `attributes`/`relationships` 较宽；Runner 必须组合当前领域子 Schema 限制字段和关系，不能直接接受任意 JSON。
- candidate Schema 对 `knowledge_pack_revision=null` 的说明与无需 Knowledge Pack 的任务策略存在表述差异。实现时按平台 AI 任务契约对齐：无 AI 允许 null；不要求知识包的任务不伪造知识版本；厂商事实必须有已批准知识证据。同步契约说明与正反例，不能各层各自解释。

**退出条件**：新增契约 lint、Go/TS 实际生成编译、漂移及关键正反例通过；缺失操作和状态不再需要实现者猜测。只对新增/变更契约运行验证，不重审冻结 CMDB 成果。

### 步骤 2　多文件上传到确定性候选

**后端**：复用 S3/MinIO、权限上下文、有限 PostgreSQL worker；实现 SourceDocument、ImportJob/StageRun/ChunkRun、Mapping Profile Revision、Evidence、Candidate staging 的最小持久化。

流水线为上传与 checksum → ClamAV → Inspect → 分类 → 解析 → 标准化 → 初步候选。扫描失败或不可达必须隔离，不能先解析；项目支持 XLSX/CSV/数字文本 PDF/JSON/YAML，使用 Excelize、标准库、yaml.v3、Poppler；XLS 和扫描 PDF 显式 unsupported。保留合并单元格、隐藏行列、公式及缓存值状态、Sheet/行列/页/path，记录 raw/normalized 值与规则版本。

按 document/sheet/range 建稳定 chunk，持久化阶段计数和 checkpoint；HTTP 返回任务 ID；刷新/离页不终止后台任务。锁定文件 hash、Mapping/Schema 版本、基准项目版本；实现安全取消、失败重试、重复文件显式重处理。`initial`、`incremental`、`reconcile`、`correction` 共用管线，未出现在文件中的资产不自动删除。

**前端**：先完成“资料导入”入口和总览必要任务摘要。多文件列表、紧凑阶段条、真实处理预览、未知列人工映射、可复用 Mapping Profile；证据按需展开。正常记录折叠，复杂核查在步骤 4 补齐；不做每种文件独立向导。

**退出条件**：多 Sheet 文件可以生成带准确定位的候选；映射复用无需逐行输入；worker 重启、扫描失败、单 chunk 失败、上传中断和状态通知断连有真实恢复结果；跨租户文件/任务/证据不可读。此时仍未写正式 CMDB。

### 步骤 3　批准知识来源与可选语义增强

**后端与 Admin**：在现有 `/admin/ai/providers` 增加 Knowledge Sources Tab，复用步骤 2 的扫描/解析。官方 PDF/Markdown/TXT 显式上传 → 扫描 → 提取带定位文本 → 人工审核 → 批准。来源保存发布者、版本、适用型号/软件、hash、许可说明和审批记录；引用 URL 只是元数据，不启动爬虫。项目证据绝不自动进入全局知识包。

Knowledge Pack 为精确批准来源和规则版本的不可变集合；PostgreSQL FTS + pg_trgm 检索，按型号/版本/领域限制；检索标注回归通过才激活，可重新激活历史版本。既有 worker 当前要求 project 且仅接受 import/projection，需最小扩展以承载平台知识任务及其权限范围，不能伪造项目 ID，也不另建任务平台。

实现普通 Go `EngineeringSkillRunner`：任务策略 → 租户 AI 授权 → 精确 Schema/规则 → 有界知识和项目切片 → 脱敏 → AIGateway → 受约束 JSON → 服务端注入 ID/版本 → 校验证据引用 → Resolver/Validator → staging。只处理语义歧义，不逐行调用；不开放模型工具、SQL、任意 URL 或正式写入。厂商型号候选仍进入 CMDB Model Candidate 人工审核，不由知识包直接发布型号。

**前端**：展示候选、来源与待处理问题；不暴露推理链，不新增聊天/Prompt 编辑页面。无 Provider、租户未开启、所需知识包缺失时显示 AI unavailable，保持人工/确定性操作可用。

**退出条件**：知识来源审批和检索版本链可用；协议测试覆盖非法 JSON、捏造/跨范围证据、未知字段、超时、有限修复和降级。真实外部 AI 与真实文档评估另列依赖门禁，未开启不宣称通过。

### 步骤 4　聚合核查到 CMDB 正式入库

**后端**：批量身份/型号查询和 ID map，区分 create、bind、enrich、update、relationship change、conflict、duplicate、unresolved、no_change。SN/型号/端点歧义不得静默合并；逐步补齐可缺 SN/MAC，不猜硬件规格。新增型号复用 Global/Tenant Catalog 的类型、Variant、Candidate Validation、Human Review、Revision Publication；交换机预期端口、机柜 Geometry 都来自已审核 Revision，不夹带设备实际状态。

审核记录 decision/revision/actor/evidence；高风险身份、已核实值覆盖、改线须显式批准。忽略/驳回只处理本次候选，不消除阻断事实。字段校验复用 CMDB Authority/Identity/Temporal/Model/Placement/Connectivity，不重写资产规则。

建立可信 Kickoff 来源接入及证据授权，不能将导入冒充 manual 或允许客户端自报可信 producer。正式写入按依赖：资产身份 → 明确项目关联 → 型号绑定/预期结构 → 组件/槽位 → 接口/端口 → 位置/线缆/连接；IP/配置由后续对应场景接续。遵循创建者待关联规则，未完成关联的资产不得算作项目已完成入库。

按依赖集合组织原子 chunk，通过公开 Domain Services 参与同一应用事务，包含正式事实、provenance、ChangeSet、审核消费状态、幂等回执、Outbox/checkpoint。不能串行调用多个各自提交的 HTTP 写入后宣称 chunk 原子；若当前领域服务无法参与，应做最小事务接口适配。已成功 chunk 保留，失败 chunk 重试不重复建 CI/关系；重新授权和复核基准 revision，投影未追平不能伪装 current。

**前端**：资料导入内一张问题分组表、一个证据抽屉、批量动作栏；显示旧值/候选/事实层/来源/风险/影响场景。相同型号或映射一次决策，预览影响再提交；部分成功显示已提交/失败/跳过，保留输入，仅重试失败部分。CMDB 详情用于查看正式结果，不另造资产管理门户。

**退出条件**：多源 BOM/落位/P2P → 例外处理 → 正式事实 → CMDB 可查完整链路；重复导入不重复建资产；项目关联可恢复；SN 冲突不合并；无证据不升级 verified；事务故障与重复提交不丢来源、不丢事件、不伪装完成。

### 步骤 5　Topology 场景和公共发布机制

**后端**：实现场景级规则结果与 readiness，分别检查对象、条件字段、关系、技术规则、依赖版本；规则输出对象/字段/证据/严重度/受影响场景。复用 CMDB 规则并映射为场景结果，不将规划创建预检直接当发布门禁。Critical/Error 阻断；Warning 按授权策略确认，记录原因；unknown 不能自动 pass。

Topology 准备按所选范围检查资产、型号、机柜几何/位置、端点、连接和必要组件。规划发布不全局要求实际 SN/MAC，也不将规划连接认定已验证。源版本发生变化后重新校验对应依赖，备注等无关变更不导致所有场景 stale。

公共 Release 顺序：捕获并固定编制用 CMDB Revision → 对该版本及其他精确依赖完成 readiness → 核查并发变化 → 幂等封存 Release/发布事件 → 正式消费者凭已发布 Release + 固定 Revision 读取。发布前使用编制读取，不调用只允许已发布 Release 的消费入口，消除循环依赖。

完成 `/cmdb/projects/{projectId}/topology-input`：按既有 Schema 返回全部适用 section，逐页固定版本/哈希/范围，核查 Release 归属与实际 asset set；已有 engineering endpoint 不足的 hierarchy、termination_points、observed_facts 等分区按契约补齐，不能用空结果假装实现。Expected DTO 与 physical Component DTO 保持分离。

实现 Receipt 写入/查询、幂等接收、拒绝原因、Outbox 至少一次投递及 aggregate revision 去重；Release 内容不可变，stale 原因/消费状态独立记录。消费者当前未部署时显示未消费，不能自动写 accepted。

**前端**：场景准备 Topology Tab + 数据发布入口 + 总览状态；显示真实阻断、证据和可用 CMDB 定位。Topology Phase 5 尚未实现时只显示明确不可用入口，不重建图编辑器。发布预览显示选中范围、源版本和事实层；发布后支持历史版本、stale 原因和允许的重试。

**退出条件**：真实发布产生不可变 Topology Release；生成客户端读取全部适用分区；后续事实更改不改变旧快照；错误 Release/Revision 组合、越权和游标串用被拒绝；定向变更只影响相关发布；协议消费验收与未来 Topology 页面真实联调分别记录。

### 步骤 6　Fabric 输入与 IPAM 恢复闭环

**启动门禁**：用户确认 Fabric 定制方案与策略后，才实现 IP 分配业务。当前可复用导入/证据/匹配管线做数据规范准备；不得靠伪造 Network Profile 或设置 `requires_ip_plan=false` 绕过项目实际依赖。

**后端**：网络输入只保留源文件已明确并审核的网络事实及 Profile 引用，不代替 Fabric 设计 BGP/EVPN/QoS。CMDB/platform IPAM 唯一写入。按既定契约实现 Draft → validate → 冲突编辑并使旧验证失效 → expected_revision + 幂等提交 → 同事务固定 IP Plan Revision 与 CMDB Revision → 发布 Network Release。

IPAM 批次强一致，冲突返回明确逐项引用且整批不分配；与导入允许 chunk 部分成功区分。提交成功但发布失败进入 `commit_succeeded_release_pending`，保留原版本对和发布幂等键；丢响应通过原键或 Draft/Revision 查询恢复，不再次分配，也不回滚无关已有地址。

完成 `/cmdb/projects/{projectId}/fabric-input` 全部分区，验证 Release 引用的精确 IPAM/CMDB 对及设备集；IP 绑定 Interface，MAC 可未知；地址域/Prefix 返回定义而非悬空 ID。无需 IP 的合法网络才可省略 IPAM 依赖。

**前端**：Fabric Tab 一个 IP/接口匹配表，显示地址域、网段、来源、冲突对象与修复入口；批量处理异常、不强迫填写未知 MAC；明确展示已提交未发布恢复状态和错误清单导出。

**退出条件**：IPv4/IPv6、地址域隔离、适用策略、并发冲突、精确版本消费、提交后发布失败/重试均闭环。策略未确认时标记待依赖，不能记完成。

### 步骤 7　Provisioning 目标继承与发布

**后端**：以 exact Model Variant/Revision 和必要硬件事实分组；继承链为 Model/Platform → Compatibility Profile → Project Profile → Group Binding → Device Override → Resolved Target。覆盖只存 delta、原因与授权，目标配置留在 Kickoff/Provision 所属领域，不复制到 CMDB 事实。

优先引用 Provision-owned Profile/Image；目录尚未存在时只使用设计允许的项目目标 Profile，并定义版本化引用/解析服务，不新建镜像仓库。真实 image digest、可用性及所需兼容证据不足时保持 unknown/blocked；人工记录不能把无证据兼容性伪装成确定性通过。真实安装兼容性验收仍属于后续 Provision 真机阶段。

只有 Boot Profile 实际声明的网络依赖参与门禁。生成不可变 resolved config，发布 `provision_input`，固定 device_set_hash、profile/compatibility revisions、镜像 digest、每设备配置引用、组成员/例外和适用 Network Release。

完成 `/cmdb/projects/{projectId}/provision-input`，复用 CMDB 相同事实 DTO；目标配置由 Kickoff Release 及其版本化查询提供。NIC/型号/镜像等变化仅重算受影响设备组和发布。

**前端**：Provisioning Tab 的项目模板 + 设备组 + 例外；同配置一次应用，展示继承来源/覆盖差异/最终配置。64 台同型号不填 64 个表，两台异构网卡单独成组或例外。

**退出条件**：分组继承、差量覆盖、unknown 兼容性、条件网络依赖、镜像/配置版本固定及发布消费可复现；不执行 PXE、装机、刷固件，也不伪造安装成功。

### 步骤 8　集中验收和实际环境交付

各步骤完成时仅跑新增领域不变量、受影响契约/集成和真实浏览器任务；最后集中完成一次代表性端到端、容量与恢复验收，不逐页面重测全部 GPU 关系。

- 业务：多源、多 Sheet、规划无 SN/MAC、型号变体、B300/H200 与 Rack Scale 分层、重复导入、10% 增量、修正、高冲突密度、证据追溯、三个场景条件依赖。数量及规格以确切 BOM/Revision 为准。
- 可靠性：worker 重启/租约丢失、单 chunk Schema 失败、提交失败、Outbox 延迟、投影重建、通知断连、revision 冲突、重复接收；有状态、定位、幂等恢复及实际范围记录。
- 性能：分开记录扫描、解析、匹配、关系、验证、commit、projection、readiness、目标配置解析；模型部分在禁用时标为未测。记录硬件/PG/文件复杂度/冷热缓存、P50/P95/P99、吞吐、锁等待、round trips、内存峰值及失败率。按设计 10k Asset/100k Component/100k TP/50k Connection/1k Rack 建基线；50k IP 与并发分配须步骤 6 解锁。SLA 从目标环境实测建立，不捏造秒数。
- UI：四入口及 Admin 知识 Tab，真实 API、zh-CN/en-US、键盘/focus、1920/1440/1280/390 视口；处理/异常批量/部分失败/无 AI/权限/过期/发布恢复均可操作。性能验收不以截图替代；五个 Topology 专业视图的真实查询/浏览器验收归 Phase 5，保留交接用例。
- 运行：队列/阶段延迟、失败 chunk、DB pool/Outbox/projection lag、stale 与回执失败可定位；沿用平台日志/审计。备份与对象证据恢复可演练，RPO/RTO 和保留期限待公司策略，不自行编数字。
- 工程：新增 schema 空库迁移、SQL 生成、变更契约实际生成/编译/漂移、定向测试；部署现有 `keel-v2-dev`，保留访问方式。每个可独立验收步骤专属 Commit、HANDOFF 更新，保留用户未提交设计变更。

## 4. 跨模块关联清单

| 关联 | 权威写入/读取 | 不能丢失的关联信息 | 在哪一步关闭 |
|---|---|---|---|
| 文件 → 候选 | Kickoff ingestion | 原文件 checksum、locator、raw/normalized、Mapping/Schema/Skill 版本 | 2、3 |
| 知识 → 候选 | 平台批准来源和 Pack；Runner 引用 | source revision、适用条件、server-issued evidence ref、pack revision | 3 |
| 候选 → 型号 | CMDB Catalog Domain | 类型、Manufacturer/Model/Variant/Revision、审核与证据 | 4 |
| 候选 → CI/项目 | CMDB Domain + 已授权 Project | 稳定 CI、planned key、source、decision、有效项目归属、幂等回执 | 4 |
| 事实 → readiness | CMDB 领域规则 + Kickoff 场景规则 | 规则版本、字段/关系、严重度、影响场景、输入版本 | 5–7 |
| readiness → Release | Kickoff Release Service | 精确源版本、CMDB Revision、集合 hash、schema、证据和警告确认 | 5–7 |
| IPAM → Network Release | CMDB IPAM 提交；Kickoff 发布 | 同次提交的 IPAM/CMDB Revision 对、原幂等键、pending 恢复状态 | 6 |
| 配置 → Provision Release | Kickoff 目标解析；Provision 引用 | 每设备 resolved config、组/覆盖、digest、条件网络依赖 | 7 |
| Release → 三消费者 | Kickoff 核实发布；CMDB 固定事实投影 | 相同 CI/事实值、Release/Revision/section 绑定、游标和当前授权 | 5–7 |
| 变更 → 失效/回执 | Outbox + dependency registry + 消费者 | aggregate revision、实际受影响范围、原因、幂等 Receipt | 5–8 |

## 5. 文档覆盖与适用方式

以下路径相对 `keel-v2-master-spec/05-kickoff/`。已阅读当前存在的设计正文及 Schema；参考文件不作为旧实现复刻指令。

| 文件 | 本计划对应 |
|---|---|
| `01-domain-model/CANONICAL-DOMAIN-MODEL.md` | 1、2、4–7；长期实体按实际消费者需要落地，不全建空表 |
| `01-domain-model/FIELD-OWNERSHIP-AND-READINESS.md` | 4–7；字段权威、条件必填、继承、五类 readiness |
| `01-domain-model/ASSET-AND-MODEL-RULES.md` | 4；仅指向 CMDB 唯一资产规则，不复制规则 |
| `02-ingestion/INGESTION-PIPELINE.md` | 2、4；全管线、模式、证据、批量与恢复 |
| `03-scenarios/SCENARIO-SPECIFICATIONS.md` | 5–7；三个场景、条件依赖、IPAM 发布恢复 |
| `03-scenarios/PROVISIONING-CONSUMPTION-SCENARIO.md` | 7；分组继承、镜像、兼容性、固定消费者映射 |
| `04-agent-skill/ENGINEERING-AGENT-SKILL.md` | 3；Runner/Gateway、模型边界、评估 |
| `04-agent-skill/SKILL-INVOCATION-MATRIX.md` | 3；按需触发、任务权限、有限失败恢复 |
| `04-agent-skill/SKILL-KNOWLEDGE-SOURCES-AND-GOVERNANCE.md` | 3；上传审批、检索、Pack 版本与范围 |
| `04-agent-skill/SKILL.md` | 3；代码随版本发布的运行指令素材，不是本次代理自动调用技能 |
| `05-api/API-AND-EVENT-CONTRACTS.md` | 1、4–7；以 §11 canonical 路由及机器契约消除早期示例歧义 |
| `06-ux/UX-INTERACTION-STANDARDS.md` | 2–8；四入口、异常优先、共享视觉、状态与验收 |
| `06-ux/INTERACTION-FLOWS-DETAILED.md` | 2、4–8；多文件、证据、批量差异、发布恢复 |
| `08-acceptance/ACCEPTANCE-AND-TEST-PLAN.md` | 各步退出条件及 8；旧迁移条目不适用，五个拓扑页面归 Phase 5 |
| `09-performance/PERFORMANCE-ENGINEERING.md` | 2、4、8；流式/批量/分页/增量投影、分阶段实测；旧系统基线/切换编号不沿用 |
| `10-operations/RELIABILITY-SECURITY-OPERATIONS.md` | 2–8；chunk 原子性、至少一次事件、审计、监控与恢复 |
| `schemas/extraction-candidate.schema.json` | 1–4；model output 与持久化 envelope、上下文子 Schema、证据验证 |
| `schemas/asset.schema.json`、`termination-point.schema.json`、`physical-connection.schema.json`、`ip-assignment.schema.json` | 1、4–7；沿用 CMDB OpenAPI 派生定义，校验引用可解析；不作为原始上传行格式 |
| `KICKOFF-UI-INTERACTION.md` | 2、4–7；四入口及 Phase 5 Topology 依赖说明 |
| `KICKOFF-PRODUCT-AND-FLOWS-SUMMARY.md` | 导航入口，不替代上述详细规范 |
| `references/REFERENCE-STANDARDS.md` | 3、4、8；资料适用性与引用规则，不以 URL 清单冒充已批准知识内容 |
| `references/canonical-field-starter.csv`、`asset-rule-starter.csv` | 1、4–7；映射/规则参考种子，冲突服从 CMDB 机器契约及领域规则 |
| `references/legacy-topology-cmdb-field-inventory.csv` | 参考字段清单（90 行）按范围和消费者取用，不照抄旧路径/实体/代码；本轮未追踪旧实现 |
| `DECISIONS-TEMPLATE.md` | 仅真正新架构决策才使用；此计划不新增架构决策 |

工作区 `07-migration/REWRITE-AND-MIGRATION-PLAN.md` 已由用户删除，不恢复、不以旧迁移路线追加任务。

全局关联继续服从 `00-master` 的权威顺序/Phase 4/平台上下文/依赖门禁；UI 遵循唯一 Global Design System 和 Component Stack；HTTP/发布关联遵循 API Governance、两个共享消费契约及既有 CMDB OpenAPI/Release Schema。

## 6. 完成口径

1. **确定性业务可用**：多文件 → 人工映射/聚合审核 → CMDB 正式事实 → 当前依赖满足的场景发布 → 固定版本契约读取及恢复通过，可以用于真实准备工作。
2. **本轮代码闭环**：所有当前授权范围的步骤完成，真实浏览器/协议/恢复/性能证据齐全；AI 外部调用、Fabric 策略等待和未来真实消费者联调分别列出，不抹平为“全部完成”。
3. **完整 Phase 4 验收**：还须真实 Provider/租户 opt-in、已上传批准的知识包、代表性脱敏文件评估及三场景可复现发布/IPAM 恢复门禁全部通过。用户目前禁用 AI、暂缓 IP 分配，因此不能承诺无外部输入就满足此口径。

步骤 1 已交付契约基线：49 个操作、73 个 authored Schema、Go/TypeScript 生成代码、跨模块应用接口及 40 个载荷正反例；详见 `05-api/API-AND-EVENT-CONTRACTS.md` §12 和 HANDOFF。业务 handler 尚未注册，接口中的 `contract_only` 状态明确保留。

下一步为步骤 2：复用有限 worker，完成多文件上传、扫描、确定性解析、证据与候选闭环。步骤 3 才实现知识来源服务与 SkillRunner；当前没有启用外部 AI，也没有绕过 Fabric 策略等待。

### 2026-11-10：步骤 2 实施状态

已实现多文件上传、ClamAV、五类确定性解析、版本化映射、来源证据/候选、阶段记录、分块让出恢复与双语导入工作台。空库迁移、真实服务闭环、2,001 行检查点恢复、感染文件阻断、桌面/移动浏览器验收通过。详细运行边界和验证见 `HANDOFF.md` 同日里程碑及 API 规范 §13。下一执行项为步骤 3；正式审核/CMDB 提交仍在步骤 4，不把待审核候选当作正式工程事实。

### 2026-11-10：步骤 3 当前交付状态

已实现现有 Admin AI 页的 Knowledge Sources、来源扫描/预览/审核/替代/撤回、不可变 Pack/标注检索回归/激活、导入固定 Pack，以及按不确定 section 调用的 Go SkillRunner 和 OpenAI-compatible Gateway。定向测试包含真实 PostgreSQL/MinIO/ClamAV、来源版本/撤回边界、桌面/移动真实 UI、本地模拟 Provider 的协议/授权/预算/能力测试，以及非法 JSON/证据/字段/超时/有限修复。数据库迁移 31；详细字段、行为及边界见 API 规范 §14。

当前按用户约束保持外部 AI 关闭。已下载并扫描 11 份有效 NVIDIA PDF（另 1 份废弃通知排除），保存原文与来源清单；尚未借用管理员凭据自动入库，也未代替人工批准。真实资料入库/审核、代表性脱敏资料评估，以及实际 Provider/Model/Task Routing 配置和能力验收仍是 AI 启用门禁；不能将本地模拟服务测试说成真实模型质量通过。原有 Provider UI 仍只管理连接信息，模型/路由/租户启用管理不在本轮冒充已上线。

后续继续步骤 4 的确定性 Resolver/Validator、聚合审核与 CMDB commit；已有 Skill 输出仍只进入 staging。跨文件消歧、型号变体和 Provision 等 task 的业务适配随对应步骤接入，未实现的消费/场景/发布操作继续保留 contract_only。无需为继续确定性开发而擅自启用 AI 或放开 Fabric 分配边界。
