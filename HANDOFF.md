# Keel V2.1.8 当前开发交接

**收口日期 2026-11-25。** 从当前模块和用户任务继续，旧阶段、历史实现和验收过程可在 Git 及各模块证据中查阅。工作方式见 [AGENTS.md](AGENTS.md)。

- 本地开发入口为前端 `8999`、后端 `8082`、数据库 `keel_dev`、Kestra OSS `2.0.7`。本地开发数据库已应用迁移 `00119`。外部访问与热更新沿现有代理和 `KEEL_VITE_CLIENT_PORT` 配置。 [开发环境](infra/dev/README.md)
- 正式 HTTP 版本、生成客户端和消费规范集中在契约总表。`2aa314f` 已同步九模块版本、两处 CMDB 兼容入口与打包产物，并修正 Kickoff 既有请求头和 Provision 独立契约的会话引用。本地九模块代表性只读接口已验证。 [契约总表](contracts/README.md)
- 工程链路沿 **Kickoff 确认入库 → CMDB 固定 Revision → 三个场景按用途消费**。Fabric／Provision 回写实际事实并分别形成交付，Topology 在相应周期读取精确版本，Flows 承担模块发起的执行。规划、型号预期、观测和核验各有独立含义。 [交付状态规则](contracts/governance/API-CONTRACT-GOVERNANCE.md#14-交付阶段状态与消费基线2026-11-16已批准)

## 平台、账号与项目

- 登录进入工程驾驶舱 `/`。项目入口继承授权，顶栏统一选择项目，页头创建项目。工程路由和请求上下文按项目隔离，适用的部署范围作为可选参数，租户归属在服务端处理。 [请求上下文](keel-v2-master-spec/00-master/ADR-PROJECT-WORKSPACE-REQUEST-CONTEXT.md)
- 管理入口为「用户」「用户权限」与 Admin 的项目设置 `/admin/projects`。项目永久删除由 Project API 0.4.0 接受并后台执行，`GET /projects/{project_id}/deletion` 返回清理状态。清理范围含项目专属数据库记录、凭据、对象、Kestra 执行及 Kea 引导，保留共享资产、全局目录和平台审计。任务失败保留重试入口。 [项目 API](contracts/openapi/project.yaml) · [驾驶舱验收](docs/qa/engineering-dashboard/)
- 2026-11-28 清理本地 `keel_dev` 的 140 个历史项目并核对残留，项目数为 0。项目文件前缀以及对应 Kestra 执行、版本、日志、指标和触发器均已清理。浏览器对含实际上传文件的验证项目提交永久删除，184 毫秒收到 202，约 2.3 秒后查到完成，项目和文件均已移除。Kestra 旧执行按命名空间查询，兼容无 kind 的记录，Flow 历史修订在最终删除前处理。
- AI Provider 已接入 Chat Completions 与 Responses 的地址、密钥、模型和连通测试。模块通过 AI Gateway 和任务路由调用，模型输出用于候选与建议，工程判断和写入由所属服务执行。RAGFlow 向量模型由平台配置入口验证。 [RAGFlow 环境](infra/ragflow/README.md)

## CMDB

- 已交付资产总览、资产清单、Asset 360 和型号库。列表与详情消费授权项目事实，按固定快照查询身份、位置、端口、连接、组件和证据。工程交付进度与运维生命周期分别显示。Fabric 发现并关联原 CI 后进入网络实施中，目标核验及显式完成后进入网络实施完成。 [CMDB API 设计](contracts/design/cmdb/API-CONTRACTS.md) · [数据库契约](contracts/data/cmdb/CMDB-DATABASE-IMPLEMENTATION-CONTRACT.md) · [界面验收](docs/qa/cmdb-frontend-closure/)
- 型号库按 `model_type` 分类，线缆、光模块和转接器分别录入。支持平台和租户目录、候选审核、类型化规格与模板、不可变发布配置。复用精确 Model Revision 补齐预期，保留已确认的实例值。新选型仅列可用发布配置，历史绑定仍精确可读。界面显示「配置名 · 第 N 版」，`publication_number` 表示配置内发布顺序。48U／52U 通用容量模板与 Eaton 精确型号供选择。 [目录核查](docs/qa/cmdb-catalog/catalog-audit-2026-11-24.md)
- 型号库已按原厂资料发布 Dell F710、VAST Ceres 六配置和 HGX B300 GPU 的功耗更新。替代版本覆盖的旧版停用，历史绑定保持精确。另发布 H3C R4900 G7 高性能测试配置的最大功耗和 SN2201、DGX NVL72 的官方规划参考功耗。工程开局切换型号后明确要求选择发布版本，实际核查请求已验证携带精确修订 ID。 [目录复核](docs/qa/cmdb-catalog/catalog-power-and-version-review-2026-11-30.md)
- 型号绑定展开预期组件、槽位、接口和端口模板。实际硬件按实物 CI 记录，「已关联」统计固定版本中显式的实物对应关系。CMDB 硬件页支持关联实际组件，关系保存生效及记录时间、证据与结束历史。Provision 回采后的自动关联缺口见文末。 [Rack 对象与字段契约](contracts/consumption/RACK-CONSUMPTION-CONTRACT.md) · [关联服务](services/api/internal/cmdb/realization.go)
- CMDB 1.19.0 增加固定规划 SU、成员设施、计算平面和端接追踪四个分页分区。工程快照已接入，按同组、同平面读取服务器／计算托盘到 Leaf、Spine、Core 的原 Connection。单独标记已记录的 A/B 共用交换机、机柜、故障域和本机网卡。DGX B300 精确型号支持 GPU 参考索引与 OSFP/CX8 的映射。共用 PDU 或冷却的设备级路径仍依赖现场登记。 [消费契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#173-cmdb-固定计算规划查询)
- 独立 QA 项目 `ff5c642a-4a33-4841-bb4b-49f9d7328ed6` 从交互生成到正式入库，固定 Revision `490b8d21-24d4-49a0-b629-65ba3556c759` 读回 4 台 DGX B300、32 GPU、136 条规划端接。指定设备分页读取 80 条链路，包括 16 条带 GPU 参考索引的接入和 64 条 Leaf–Spine。两平面共用 1 个机柜、32 个本机网卡。柜内 PDU 与冷却分区另有独立 PostgreSQL 工程事实回归。 [桌面验收](docs/qa/cmdb-frontend-closure/compute-reference-trace-1440.png)
- 项目下新增 CMDB「备件库」`/cmdb/spares`。CMDB 1.11.0 沿用时态项目归属的 `assignment_role=spare`，可搜索并打开原 CI。 [备件契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#15-项目备件与网络实施范围)

## Kickoff

项目选择智能资料开局或交互式工程开局后保持单一模式。任务按项目持久化。正式入库收口固定 CMDB Revision，有效时间覆盖本批最后一次成功写入，按依赖分块写入并支持重试。 [Kickoff API 设计](contracts/design/kickoff/API-AND-EVENT-CONTRACTS.md)

### 智能资料开局

- 当前识别器为 `engineering-skill-v9`，文档与通用证据提示分别是 `engineering-document-v16` 和 `engineering-evidence-v7`。XLSX／CSV 原件与解析结果留在项目对象存储。明确结构由确定性提取处理，复杂区域由 AI Gateway 理解，Go 校验证据、合并格和公式、跨表身份、真实端点及重复关系。柜号别名需有原表同柜依据。知识来自工程规则、已批准 Knowledge Pack 和项目资料，RAGFlow 只提供经来源版本筛选的参照。 [入口](services/api/internal/kickoff/pipeline.go) · [Skill 设计](keel-v2-master-spec/05-kickoff/04-agent-skill/ENGINEERING-AGENT-SKILL.md)
- 识别成果按 GPU 工程、管理／存储／CPU 工程和其他资料组织。保留资料来源、系统待关联、需判断、待映射及已处理信息。匹配发布型号用于辅助补齐，原表明确值优先。用户确认候选、确认采用并冻结，再提交正式 CMDB 入库。真正的身份冲突或缺端保留证据和处理入口。
- 六份原表验收已核对 24,696 条明文双端，25,427 条已写端接在固定 Planning 快照逐条读回，RAGFlow 结果送入模型 13 次，原表证据支持的生效修正为 0。该轮六批为部分入库，未达到 Fabric 的正式批次要求。CA2 的 4 台序列号冲突设备与 384 条依赖端接属于该批次的残留。独立的 32／64 台 B300 资料样例核对 568／1,120 条端接，22／30 台交换机形成 848／1,664 个 Fabric 配置端口目标。 [六表验收](docs/qa/kickoff-ragflow/IMPLEMENTATION-REVIEW.md) · [B300 Fabric 对账](docs/qa/kickoff-review/source-import-b300-64-fabric-1440.png)

### 交互式工程开局

- 生成器 `planning-2026-11-29.1` 统一 B300 完整 SU／本期缩编、GB300 两整柜 Leaf 分组及 DGX InfiniBand UFM 预留。跨 SU 按端接拓扑计算共享容量，分别核查逐 SU 和并发分组。存储接入线速与聚合读写目标独立保存，后者沿 Kickoff 1.38.0、CMDB 1.24.0 和 Fabric 0.37.0 传递。回归覆盖 B300 两台完整／缩编、GB300 第三柜分组、UFM 争用、跨 SU 并发瓶颈和存储读写目标。B300 既有项目的桌面浏览器检查可更改 SU 策略并录入两个存储目标，未保存测试值。 [定容与存储契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#规划定容和存储读写目标)
- Kickoff API 1.40.0、生成器 `planning-2026-11-30.6`。设备需求核查增加按网络组解析出的计算参考、有效网络和存储要求，以及具体修改入口。机房容量和型号缺项回到原输入，计算接入缺口回到对应组的设置。编辑后的草稿需重新核查；推荐值不写成用户输入。画布端口速率预览、设备核查与 AI 自动生成复用计算参考匹配规则，独立存储、带内管理和带外按各自已选设备与规则核算。AI 读取当前型号、规模和批准知识；RAGFlow 按已解析的不同参考检索，引用仍须匹配固定包中的来源修订。全组有适用参考时，AI 不可用也能按已匹配的规则生成。 [消费契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#工程输入核查与参考选择)
- 桌面浏览器在 GB300 NVL72 校验草稿输入 3,500 Gb/s，核查后通过提示回到本组设置，保留 3,500 Gb/s 和参考的 1,600 Gb/s 单交换机故障目标。新验证项目 `5965a6da-3e53-47f3-8fe3-ecca56e83acb` 的 AI 生成 `01a22a99-106e-7490-ba78-cbd8ab558a46` 与同稿核查的参考、模式、技术及有效网络要求一致，生成 70 台设备和 291 条端接，留在集中检查。RAGFlow 返回一个片段，来源版本过滤后实际使用 0 个，AI 用了固定包条款。 [桌面验收](docs/qa/kickoff-input-workspace/scoped-compute-review-1440.png)

- Kickoff 1.41.0、生成器 `planning-2026-11-30.7` 沿用 12 个项目的原工程输入重跑，36 个候选逐条核对 139,920 条规划端接，仍在集中检查。独立存储增加交换机互联和逐主机可达核查，10 个项目的三套方案均可在规划图追溯到阵列。GB200 原草稿的 200G 输入仍与当前发布型号冲突，页面明确给出修改入口。H100／H200 大型 UFM 留位调整后每台恢复 8×400G，B200 满配仍明确报告缺口。GB300 超详细档位按实际端口核算，机柜容量前移预检，AI 回退保留检索回执，集中检查可直接比较三套候选。 [整改复测](docs/qa/kickoff-six-gpu-scale/repair-retest.md) · [初始审计](docs/qa/kickoff-six-gpu-scale/README.md)
- 生成器 `planning-2026-11-30.9` 补齐 GB200 200GbE 独立型号配置和逐托盘的存储拆分定容，18／576 个托盘复测均获得 2×200G 到阵列的规划接入。B200 用 68 台 Leaf 保留 256 台设备的全部 8×400G 和四条 UFM 链路。28 柜 GB300 预检按平面给出 Spine/Core 需求，64／32 台测试输入使 112 台 Leaf 都达到 14.4 Tb/s。DDN 已发布至新知识包并建立真实向量索引，8 个精确片段进入成功的 AI 核查。规划留在集中检查，200G 线材与光模块采购缺口另有记录。 [四项根因复测](docs/qa/kickoff-six-gpu-scale/remaining-four-retest.md)

- `planning-2026-11-30.9` 使用 12 个新 QA 项目验收六型号双规模 DDN 场景。36 套候选逐条读回 155,556 条端接，全部满足所填存储接入。关键缺口包括 GB200 200G 采购适配、DDN 证据适用范围、B300 上联与故障原因提示、三候选实际采购及功率口径。各案例停在集中检查。 [六型号完整复测](docs/qa/kickoff-six-gpu-scale/v9-full-rerun.md)

- Kickoff 1.43.0、生成器 `planning-2026-11-30.11` 每次只生成一套工程方案。落位、端接、线缆、核查、导出和入库确认使用同一套记录。交换机按已选型号、端口和数量规划，线缆目录状态保留在线缆规划。集中检查统一展示一套方案，优先读取已确认方案，否则读取首套结果。历史多方案和固定发布仍可经原接口读取。H100 小型项目 `64c3d7a3-70e4-4778-9545-7956de6d7df2` 的完整生成 `01a22bb8-dad5-7f0d-aa56-185542279e71` 与线缆重算 `01a22bb8-df04-7f1e-81a1-2c96ebd148a0` 各返回一套方案，逐条一致的 101 条端接均核对了双端和规划速率。项目原有 SU、端口和设施缺项仍在核查中。桌面验证了集中检查和线缆规划。 [消费契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#1712-本期工程方案)
- 生成器 `planning-2026-11-30.12` 将存储 Bond 成员限制在适用的设备组，旧草稿里交换机的 Bond 字段不再限制定容或端接端口。工程输入选型展示同配置最新发布版和项目已绑定版。SN5610 第 7 版使用满配 64 光模块时的 2.08 kW 官方典型值作为规划参考。浏览器验证第 7 版提交精确修订，交换机不显示主机 Bond 提示。 [目录说明](docs/qa/cmdb-catalog/catalog-power-and-version-review-2026-11-30.md#sn5610-选型与功耗显示)
- Kickoff 1.45.0、生成器 `planning-2026-11-30.14` 在缺厂商最大值时使用厂商规划参考，只有典型值时默认乘 1.25。已删除设备组手填功耗和规划覆盖分支。工程约束展示本次核查或生成实际采用的分组值。机柜预留单独核算。H100 小型测试的生成批次 `01a22c38-8a31-7436-8125-4bbcf07ab8a9` 按 2.6 kW/台记录四台 SN5610，与工程约束显示的估算一致。 [功耗契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#1713-设备规划功耗)
- Kickoff 1.46.0、生成器 `planning-2026-11-30.15` 移除设备需求中的装机网和服务输入。开局规划负责主机网络端接，Provision 装机由实施配置和已交付网络确认启动范围、网口与服务。旧版 `boot_groups` 供历史读取，当前规划不再生成相关告警或装机配置。
- 生成器 `planning-2026-11-30.16` 区分分区容量缺失与设备型号功耗缺失。型号按设备计数并引用设备组与型号修订，供电和液冷分区不重复汇报已覆盖的设备缺项。集中核查沿对应输入定位，旧结果中的重复分区提示合并展示。
- 生成器 `planning-2026-12-01.1` 以实际未落位设备试排同规格扩柜，集中核查显示建议数量并打开对应机房布局。现有预检触发容量不足时沿用同一试排建议。单柜馈电限制和机房共享供电缺口分别提示。84 柜复算结果 B200 建议加 5 柜（`01a22f27-94b6-7a08-965b-34728095de85`），B300 建议加 6 柜（`01a22f27-b97f-7082-9b39-2995634010d5`）。
- 生成器 `planning-2026-12-01.2`。H200 首档核查明确 31 台计算主机、按 32 节点 SU 为 UFM 定容，AI 仅选 Go 返回的可执行动作。B300 缩编两面由各一台兼容 Leaf 承接时省去 Spine，4 台原草稿复算 `01a22f32-69f4-7081-a778-bc3b126c1d77` 保留 132 条端接且无 Spine 缺项。B300 大规模预检报告带内端点 96/260，缺 164 个铜口，按已选每台 48 口建议增加 4 台同配置。NVL72 工程输入可选管理汇聚，GB300 单柜真实浏览器核查已发送 `oob_aggregation` 且最少两个独立上联对端。 [网络消费契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#175-参考架构默认工程约束)
- `.2` 缺项复测通过浏览器重提七个场景，全部停在集中检查。B200 大型 `01a22f38-d402-7487-b76c-c63a00e93415` 加到 89 柜，B300 大型 `01a22f39-1d71-72ff-8c57-e73046bdfdd9` 加到 90 柜且带内铜口 260/260，均无未落位。已有机房的手动布局仍将行数截到已登记机柜量，本次通过资料导入补柜再应用布局，原共享供电分区仍覆盖 84 柜。逐条复核确认 GB200 小／大 `01a22f36-ce4a-75dd-b030-284dcb910166`／`01a22f36-f8de-714a-b234-5ac1961e7847` 的 2／64 台柜内 OOB 交换机各有 1 个上联对端，GB300 小／大 `01a22f37-0bd0-7341-a6cf-67763e966501`／`01a22f37-2407-7d23-ac90-7810359cd878` 的 2／56 台各有 2 个。待补项包括 NVL72 电源架 BMC 端口速率／接头、GB200 200G 存储线缆或光模块组合、B300 大型 20 条超出兼容目录长度的 RJ45 带外线，以及 B300／GB300 的 A/B 交换机共柜和现场故障域。七个场景各有两台测试 CPU 设备的规划功耗待补。H200 小型 `01a22f37-2fd2-7178-b134-5b31edaa6b75` 保持 31 台计算主机，每台计划接入 8×400 Gbps。
- `.3` 六个测试项目的大小规模草稿改绑 Dell PowerEdge R660 配置第 2 版 `be800561-f5d9-4eee-a0b2-9dedee01bb73`，两台管理服务器各按单只 700 W 冗余电源的 240 V × 4.1 A 铭牌输入上取整为 1,000 W 规划估算，各有双 1GbE LOM 和独立 iDRAC。型号库通过正式 API 发布 Eaton N202-150-BL 45.72 m `44fa76f8-2d87-4252-9916-b2e12858ee64` 和 NVIDIA MFP7E40 15／20／30／50 m，沿用固定的两端光模块配置。200G QSFP112 存储端口优先连接真实 OSFP 拆分通道。GB200 小／大 `01a22f43-5017-75b6-947c-8552a1c4f4df`／`01a22f43-9b81-7be0-97de-1eeab812271c` 的 36／1,152 条 200G 托盘连接均有光纤和模块组合，B300 大型 `01a22f43-176e-7407-9ccb-a6cdca8dac0d` 选中 24 条 45.72 m RJ45，三个结果的未选线缆均为 0。 [Dell 电源表](https://www.dell.com/support/manuals/en-us/poweredge-r660/r660_ism_pub/psu-specifications?guid=guid-e770480f-00b7-476a-ab26-5690ef0e8601&lang=en-us) · [Eaton 线缆](https://automotive.eaton.com/us/en-us/skuPage.N202-150-BL.html) · [NVIDIA 分支光缆](https://networking-docs.nvidia.com/mfp7e40nxxxpub)
- 同版发布 Vertiv PowerDirect 3000 的 `PSS503319N2`／`PSS503319N3`（`14ceb1dc-bd07-441a-af27-e1733c11c0d4`／`56f8c572-93c4-46eb-9df4-715ac9cd06e6`），分别绑定 GB200／GB300 新整柜配置 `150f0b15-ca74-443d-aace-aa298d5e5e1b`／`ba672cd8-5fa6-434e-b70f-fc9e019c1feb`。每柜八个既有电源架位置保持不变，每架一个独立 1GbE RJ45 PMC。最新 GB200 小／大 `01a22f4a-87d9-7188-b65f-c919cadb0e3b`／`01a22f4a-a82e-721d-821e-16f477331873`、GB300 小／大 `01a22f4a-d762-70ac-8c23-1202da07bfa4`／`01a22f4b-08ba-7d8b-ba60-136992c88655` 共验证 496 条同柜 PMC 端接，均有线缆型号，保留柜外汇聚。12 个场景均完成重生成，每场景两台管理服务器保留四条带内链路和两条 iDRAC，规划功耗缺项为 0。Eaton N261-100-BK 30.48 m 补齐 H100／H200 大型的 10GbE RJ45，完整刷新目录后两场景各剩 3 条 SN5610 间 800GbE 互联待定双路光组件。成果留在集中检查。 [Vertiv 型号表](https://www.vertiv.com/4aac88/globalassets/shared/vertiv-powerdirect-3000-33kw-nvidia-gb200-gb300-nvl72_datasheet_global_english.pdf) · [PMC 手册](https://www.vertiv.com/4aaca1/globalassets/shared/vertiv-powerdirect-3000-33kw-for-nvidia-gb300-pmc-user-manual.pdf) · [Eaton 10GbE RJ45](https://www.eaton.com/us/en-us/skuPage.N261-100-BK.html)
- 型号库收口补齐 Corning `JC6C616GEZ-NB020M`／`JC6C616GEZ-NB025M`（20／25 m，OS2，MPO-16/APC 无针双端，Type B），配已有的 800G-O112-EDR8。仅重新计算 H100／H200 大型 `01a22f50-c113-7b75-90c6-248dc77d62e4`／`01a22f50-c12d-76d0-9fd2-5da4e470e0f9`，原各 5,280 条端接数量一致，余下 6 条 800GbE 均选出光模块和满足走线的光纤，保留 NOS 适配条件。当前 12 个规划的未选线缆、未连接端点和设备功耗缺项均为 0。 [Corning 订货说明](https://www.corning.com/catalog/coc/documents/selection-guides/LAN-2495-AEN.pdf#page=3)
- `.4` 交互式开局将机房分区总容量明确为选填。手工布局可增加柜位并保留既有机柜身份、位置和供电信息。全机房供电分区随柜位更新成员，登记的容量不变。单独登记的分区继续按明确记录的成员核算。集中检查将无上游容量的已落位机柜标为提示。B200 小型草稿在桌面浏览器验证 16 → 17 柜后分区成员同步、1,280 kW 保留，移除上游容量后真实预检仍成功，测试编辑未保存。 [供电消费口径](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#1713-设备规划功耗)
- `.5` 要求计算 A/B 独立时，先确定交换机所属平面，再用同一落位规则完成分柜、补位和调优。B300 大型与 GB300 单柜原草稿复算，共柜分别从 11 和 1 降至 0，保留 8,192 和 144 条 A/B 端接，交换机全部落位。结果仍在集中检查。现场故障域缺项保留独立提示。Twin-Planar 按 NVIDIA 每 GPU 两条 400G 通道接入 A/B，CMDB 与 Fabric 将有证据的设备端 NIC 接法独立显示。 [计算规划消费契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#173-cmdb-固定计算规划查询)
- `.6` 全量重算本地 6 项目、12 份草稿，核对 55,330 条端接。固定配电预算与落位预演分离，B300 大型恢复 256 台落位和对应 20 条线缆选型，故障后线速 6,000 Gbps，四份 A/B 方案无共柜。预检联合试排，浏览器核对工程约束汇总、待核对与机柜定位，也用未保存的超高接入要求验证 AI 优先提示。均留在集中检查。 [全量复算与复测](docs/qa/kickoff-generator-replan/full-plan-review-2026-12-01.md#修复后复测--planning-2026-12-016)
- `.7` 工程约束的 A/B 交换机分柜只按已生成端接和机柜身份判定。共柜、共用交换机、未落位及缺少平面分别指出对象和调整入口。B300／GB300 大小规模四份原草稿全部重算并在桌面显示「已分柜 · 满足」，留在集中检查。 [分柜复测](docs/qa/kickoff-generator-replan/full-plan-review-2026-12-01.md#ab-分柜核查)
- 工程输入统一四区标题图标，手工机房页保留项目机柜复用，CAD 仍支持机柜补充数据。供电预留和单路失效设置并入机房电力。网络示意各排居中并用水平直线展示兼容线速。工程约束右侧倍率沿用策略字段 `design_power_factor`，默认 1.25。浏览器验证 1.4 与 35% 预留随原核查请求传入，SN5610 的 2.08 kW 典型功耗返回 2.912 kW。测试输入未保存。 [工程约束](apps/web/src/features/kickoff/EngineeringConstraints.tsx) · [网络示意](apps/web/src/features/kickoff/NetworkIntentCanvas.tsx)
- 集中核查以 GPU、SU、实际采用的网络架构和机房承载作为方案摘要。工程约束用绿色满足、蓝色选填、黄色待处理和红色未通过。迁移 `00125` 给新规划端接持久化分组成员索引，历史批次直接以紧凑投影读取。GB300 大型历史批次实测分组概览 515 ms、浏览器打开端接分组至表格 618 ms。Excel 从固定方案流式导出，独立包含布局、机柜正背视、网络示意、电力、物料和按用途分开的端接。GB300 大型导出核对 15,654 条端接。 [集中核查](apps/web/src/features/kickoff/PlanningReview.tsx) · [工作簿](services/api/internal/kickoff/planning_export.go)


- 生成器 `planning-2026-11-30.1` 将 SU 首档数量和交换机核算接入设备需求的 AI 核查。31 台 UFM 接法适用于精确 DGX H100／H200／B200 SuperPOD，64 台适用于 DGX B300 Spectrum-X，8 柜适用于 DGX GB200 SuperPOD，1 柜适用于 GB300 Enterprise Spectrum-X。小规模按本期定容并保留参考 Rail／Plane。明确多出的计算交换机生成计划备件，用户确认入库时采用现有项目备件关联。六个原模拟项目已补齐需求并重新生成，留在集中检查。 [六项目记录](docs/qa/kickoff-su-sizing/README.md)
- 生成器 `planning-2026-11-30.2` 为 GB300 Spectrum-X 单柜保留 144 条计算接入，独立 Spine 为 0；多柜按实际 Rail 组和参考档位定容。工程输入的「核查并继续」先按当前草稿调用设备需求核查，用户审阅后进入生成。GB300 原模拟项目已重新生成待确认方案。 [定容和页面复测](docs/qa/kickoff-gb300-sizing/README.md)

- 生成器 `planning-2026-11-30.3` 和工程规则 `2026-11-30.1` 将设备需求核查与生成的型号、规模和端口规则对齐。Kickoff 1.39.0 支持以草稿固定知识包核查，计算组保存故障前单向最低接入线速。独立存储、带内和 OOB 按实际选项各自生成。知识片段走现有发布与 RAGFlow 路径，官方发现结果保留待核对状态，官方网页和 PDF 可用 `scripts/knowledge/fetch-nvidia.py --check-updates` 只读检查差异。 GB300 单柜真实浏览器核查保留 8 台 Leaf、0 台 Spine，输入 3,500 Gbit/s 时返回实际配对 3,200 Gbit/s；AI Gateway 记录 `device-demand-v3` 使用草稿固定知识包成功完成。该次使用发布条款，没有触发缺项检索。 [消费契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#规划定容和存储读写目标) · [桌面验收](docs/qa/kickoff-device-preflight/preflight-1440.png)

- `planning-2026-11-30.5` 按整柜实例计算柜内带外端接，装配专用上联端口保留，SN2201 柜内铜接入口来自所绑发布型号。按型号生成 GB200 八柜 648 条、GB300 单柜 63 条柜内端接，跨柜和端口复用均为 0。两组分别保留 16、4 条柜外上联。缺接头或速率的 64、8 个电源架管理口计入未连接，等待精确电源架资料。生成 ID 分别为 `01a22a71-faa7-79aa-9ff4-d62ede5ccaf5` 与 `01a22a71-fabf-7c75-9f32-6c8c0985aff7`，均留在集中检查。 [柜内端接生成](services/api/internal/kickoff/planning/rack_oob.go)

- `planning-2026-11-30.4` 已发布 Cisco 93108TC-FX 铜管理、DGX GB200／GB300 标准 MGX 几何、DDN AI400X3 参考功耗四个目录修订。六个测试草稿已采用新修订，GB200 增加一台带外汇聚解决 100G 缺口。复测 6,014 条端接，六组未连接端点为 0，留在集中检查。采购配置、现场装机和精确厂内 NVLink 配对的剩余信息见 [补录和复测结果](docs/qa/kickoff-generator-replan/catalog-closure-2026-11-30.md)。

- 六个交付模拟项目已用 `planning-2026-11-30.3` 全量重跑，待集中检查。逐条核对 6,005 条端接、型号修订和 GPU 数量。主要剩余缺口是 GB200 带外汇聚 100G 端口不足、H100／H200／B200 所选带内交换机型号缺带外端口模板、NVL72 整柜宽深及现场设施输入。新方案未入库或发布。 [六项目结果](docs/qa/kickoff-generator-replan/2026-11-30.md)

- 原六项目新版规划均已生成。B300 测试草稿补足完整 SU 的 16 台 Leaf、8 台 Spine。对已有模拟观测的项目重新入库时，同名 Interface 与 Port 以及并存的 planned／observed 落位触发错误冲突。H100 部分写入 336 项，未产生新 Planning Revision；其余五组停在确认清单。原下游快照继续可读，模拟数据保留原版本。 [逐项目复核](docs/qa/fabric-consumption-completion/six-model-replan-2026-11-29.md)

- 生成端接每 48 条形成一个入库检查点。GB200／GB300 的原 200 条写入块在两分钟工作租约内未能完成时会整块回滚。分批后沿原确认清单续写，固定规划分别读回 4,209／2,161 条，保留两端、线缆和原事实层。 [入库分批](services/api/internal/kickoff/commit_connection_batches.go) · [六型号复测](docs/qa/fabric-consumption-completion/six-gpu-native-retest-2026-11-28.md)

- 「保存并生成」在草稿保存成功后一次写入草稿 ID 和规划生成步骤，草稿列表刷新期间保留这次跳转。新建走查项目 `d97e8ae8-3299-4530-8336-4e59ec6253e9` 中，已有草稿保存后进入第 2 步并可刷新恢复。 [步骤路由](apps/web/src/features/kickoff/Interactive.tsx)

- 工程输入 → 规划生成 → 集中检查 → 场景准备。机房资源在同一卡片切换手工录入或施工图识别。图纸后台任务保留图签、标注、坐标和原图证据。MVAC／HVAC 图提取柜位、冷热通道、围护及朝向，明确适用于柜位或机房的供电证据才进入草稿。缺失的可用功率可直接补填。DZ 验收在单任务中应用了 230 个柜位及空间特征，测试供电数值沿后续规划保留，记录见 `ff55074`。 [任务书](Keel-Kickoff-Interactive-Engineering-Taskbook.md) · [施工图任务](services/api/internal/kickoff/room_drawing.go)
- 生成器按当前规划版本执行。Go 按型号和工程输入生成端接、落位及选型，独立处理主机管理和 OOB。选择按本期缩编的 DGX B300 方案在同一平面内按 Leaf 端口和上联容量容纳多组 Rail，选型与布线采用同一分组，端接保留原 Rail。普通线缆记录匹配 SKU 的标准长度。共用分支组件以一个采购项计数，每条已确认双端分支独立写入 CMDB Connection。外联对端待定时保留已确认的本端端口及预留信息，Fabric 的备件确认排除这些设备。集中检查可定位修改项、导出并确认当前方案入库。 [生成器](services/api/internal/kickoff/planning/engine.go) · [分支入库回归](services/api/internal/kickoff/interactive_test.go)
- 上述走查项目以 2 台 DGX B300、2 台 Leaf、2 台 Spine、1 台 OOB 和模拟 3 m 桥架高度生成并入库 368／368 项，含 70 条双端和精确目录 SKU。拓扑准备的 Revision `30e243aa-74e0-4053-8fae-2ab4e26ab484` 人工补录项为 0，同版本物理布线读取 70 条、缺端 0。已从这一版本发布并接收 Fabric 输入。录入 5 个测试管理地址和 4 个 Loopback 后，Plane A 两台交换机确认实施方案 r1。命令生成与发现续测见 Fabric。 [命令生成权限](contracts/openapi/fabric.yaml)
- 同一项目重走「规划生成 → 集中检查 → 导出 → 确认入库」。同柜 BMC 样例按柜内水平路径和施工余量改选 4.57 m（原 7.62 m），跨柜样例选 15.24 m。CMDB 现有线缆在型号与已有值兼容时可原位补齐缺失规格，机柜图跨柜端接卡读取同一线缆长度。新入库批次 `4ce5c03c-c98f-4c61-a088-d462e9627533` 停在 158／368 项成功，210 项回滚，未生成新快照。回采把两个端口的 CI 展示名更新为 `swp7s1`、`swp13s0`，原规划事实仍在同一 CI。入库按展示名查找，漏掉规划名称后重复创建，触发时态唯一约束。修复点是按所属设备与有效规划端口名解析到原稳定 ID，再沿本批次续测场景准备与下游。 [入库端点解析](services/api/internal/cmdb/import_source_connection.go)
- 规划端口按有效规划名复用原 Port CI。交互式批次按原确认续提，旧批次 368／368 项写入 Revision `aecf9a03-7f50-4947-86e9-0551f4c93267` 后发现 5 条同柜 OOB 选型未生效。已确认的交互式重新选型现在更新同一 Cable CI 的 planned 规格与型号绑定。相同项目新批次 `61d0ac28-82a2-4969-9513-53ace4d3e4bf` 入库 368／368 项，Revision `e10b489b-2a48-4fe7-884f-a036b8b64a37` 中 70 条端接的 SKU、长度与型号绑定全部对齐，原 Cable 和 Connection ID 保留。旧快照仍读 7.62 m，新快照读 4.57 m。拓扑准备 0 组补录，五个工作区用同一新版本打开，跨柜 15.24 m 在物理布线下钻的链路追踪及机柜背视均可见。 [提交计划核对](services/api/internal/kickoff/commit_relation_refresh.go) · [线缆规格提交](services/api/internal/cmdb/import_details.go)
- 工程输入中，手工填写和施工图识别沿各自的画布预览布局。机房、机柜布局、空间走线、单柜调整与电力通过摘要行打开右侧设置，电力仍覆盖单柜上限及机房共享供电。已登记液冷、桥架容量保留给诊断，启动网络在设备组配置中维护。 [机房资源](docs/qa/kickoff-input-workspace/room-resources-1440.png)
- 网络要求按 GPU 计算、带内管理、独立存储、OOB 带外分区，左侧通过摘要打开设置，右侧 React Flow 按设备需求的用途、数量、网络组和草稿参数绘制意图。已选型号按精确 Revision 和端口接口类型显示速率与拆分能力。存储需求按每台主机的链路合计速率录入。画布线标由 Kickoff 网络预览读取所选型号两端共同支持的单链路线速，图例可按速率档位高亮。速率预览沿用草稿的明确端口模式和已登记角色，光模块与线缆 SKU 由生成器按两端和路径匹配。设备需求核查按型号、网络与电力返回分区结论，复用 AI Gateway 给一条建议。Kickoff HTTP 1.32.0 保留设备核查的旧版扁平结果。 [网络画布](docs/qa/kickoff-network-workspace/network-1440.png) · [端口能力](docs/qa/kickoff-network-workspace/capabilities-1440.png)
- 「工程约束」只读展示本期供电、设备组落位、网络和物料利旧的实际草稿值。固定机柜、排和 U 位直接显示。机房资源管理电力预留和供电单路失效，设备组管理每柜上限，网络组管理 GPU A/B 故障域与失效后接入线速、OOB 独立汇聚对端和交换机利旧。线缆设置区分允许介质与优先方案，仍按兼容性和规划路径选目录 SKU。集中检查展示规划结果并定位修改入口。客户说明独立填写，交给 AI 生成待人工核对的建议，保留历史草稿可迁移。 [HTTP 契约](contracts/openapi/kickoff.yaml) · [桌面验收](docs/qa/kickoff-network-workspace/engineering-constraints-1440.png)
- 机房来源切换只替换机柜、布局、路径及机房设施分组，当前存储、客户外联与装机启动网络继续随同一工程草稿。未应用的手工布局在保存前就地应用或撤销。设备需求核查与正式生成复用共享供电和故障后上限，并按所选整柜型号读取成员修订；CPU、管理和存储组不进入 GPU 架构筛选。 [布局提交验收](docs/qa/kickoff-network-workspace/room-layout-pending-1440.png)
- 集中检查在端接行显示路径估算。AI 提案 v12 聚焦本期。CPU 计算组沿当前型号的带内、带外及适用存储端口展开，GPU 端口分配独立。已登记的旧扩容参数保留供历史读取。实现和验收边界见 [现场条件验收](docs/qa/kickoff-site-planning/README.md)。
- GPU 端口需求、模式建议与实际布线共用型号和托盘端口目录。CPU 的两条带内链路优先分配到不同交换机，存储与纯带内交换机分开匹配，BMC 保留独立带外路径。混合 B300 和 GB300 NVL72 两个新建项目均核对生成、CMDB 入库与 Fabric 发布成员数量。记录包含 CPU 网卡、NVL72 管理上联及选线的缺项。 [验收](docs/qa/kickoff-network-handoff/README.md)
- 逐设备计划 Bond、Plane 与 Rail 已随规划端接进入 CMDB 1.15.0 固定版本。Fabric 0.29.0 在方案核查显示成员及对端，原参数编辑可按这些 Port ID 选目标。Topology 1.11.0 可读取明确的计划平面与 Rail。GB300 双平面配置与五个 100 GbE AOC 目录规格已发布。五个新建项目核对生成、入库、消费，共网项目已发布 Provision 输入并建批。 [契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#16-已确认的计划布线及-bond-成员) · [验收](docs/qa/kickoff-network-closure/README.md)
- 交互开局网络输入已分为计算网、存储网、带内管理和带外管理。独立存储可选已登记的 DDN AI400X3、VAST DASE、Dell PowerScale F710 或自定义方案，并保存传输协议、单链路线速和原有每主机带宽与对端要求。已发布 16 个有证据的目录配置。Kickoff 1.33.0、CMDB 1.18.0 与 Fabric 0.30.0 衔接同一规划版本。存储证据通过现有审核版知识包查找，线缆沿工程约束选型。 [型号配置](keel-v2-master-spec/04-cmdb/catalog-seed/storage-reference-configurations.json) · [消费契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#17-计算单元平面与独立存储规划)
- 计算网记录参考 SU、逻辑 Compute Pod、计划链路速率及 A/B 或 Rail，并按实际端接评估跨 SU 可达性、容量上界和登记的共享故障域。机房及落位沿原规划数据，SU 汇总已知负载与已登记液冷分区。GPU 槽位亲和已覆盖有明确映射证据的 DGX H100、H200、B200 目录。DGX B300 Spectrum-X 采用双 400G 通道；GB200 的多 SU InfiniBand 按官方 SLG 分组，依据实际登记的 Core 设备配线。不同产品和规模的正式交付验收须按下列已实测记录判定。 [参考资料与字段](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#17-计算单元平面与独立存储规划)
- 生成器 `planning-2026-11-26.13` 与 AI 提案 v13 按网络组和型号匹配参考、计算模式、端口能力与选型。独立的 RoCE 与 InfiniBand 组可同案规划。集中检查显示逐节点单向接入、A/B 缺失、跨 SU 容量上界和官方详细布线适用范围。项目 `ff5c642a-4a33-4841-bb4b-49f9d7328ed6` 中，真实 AI Gateway 提案引用三条审核知识证据，选择 `dgx-b300-spectrum`；生成 `01a21855-30a0-7eb3-9c33-0ba836e271ee` 有 136 条双端，4 台 DGX B300 每节点 A、B 各 3.2 Tb/s，合计 6.4 Tb/s，保留为待审核规划。首次模型调用超时，精简候选端口上下文后复跑成功。万卡规模性能、PCIe／NUMA 和应用吞吐需单独验收。 [规模核查契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#174-大规模规划核查与-ai-传参) · [桌面验收](docs/qa/kickoff-planning-upgrade/scale-bandwidth-1440.png)
- Kickoff 1.34.0 → CMDB 1.20.0 固定规划新增明确 Cluster→SU、Fabric→Plane／Connection、Rack→设施分区／馈电和 PDU→馈电查询。计划分支总成的型号与标准长度随 Connection 入库。2,000 卡混合组 37,990 项、1,920 卡 InfiniBand 组 28,472 项、704 卡以太网组 16,474 项已逐字段核对生成与确认清单。正式快照结果和剩余工程输入边界见 [三组对账](docs/qa/kickoff-cmdb-planning/README.md)，消费入口见 [固定规划契约](contracts/consumption/KICKOFF-CMDB-PLANNING-CONTRACT.md)。
- 88 卡 B300／GB300 NVL72 专项固定 Revision `38a46ffa-bedb-4d11-8056-afabab2c9440` 已复核 1,580 个确认项，读回差异为 0。整柜与托盘端口按各自属主 CI 解析，Fabric 摘要按稳定 ID 返回一条。规模用例继续按各自实际快照判断。 [对账记录](docs/qa/kickoff-cmdb-planning/README.md)
- 生成器 `planning-2026-11-27.2` 与 CMDB 1.21.0 补齐已声明的设备规划 PSU→机柜回路，固定机柜查询保留正常及失效负载和覆盖状态。已生成的柜体规划宽深随机柜资产保存。现场 PSU、插座和接线继续走现场事实。 [固定规划契约](contracts/consumption/KICKOFF-CMDB-PLANNING-CONTRACT.md)
- 供电专项固定 Revision `56fc28d8-367e-46ec-84a0-bd8a1d3da318` 已核对 14 个确认项、8 个独立机柜、12 个规划 PSU 位置及 4 个 PDU，差异为 0。生成方案的 PDU 提交统一引用规划机柜资源，修复提前生成同名机柜的问题。 [供电对账](docs/qa/kickoff-cmdb-planning/README.md#cmdb-1210-供电专项)
- 生成器 `planning-2026-11-27.3` 的同名机柜专项固定 Revision `cf9ed5e3-86e0-4f6f-b3b5-34339482882d` 已核对 14 个确认项，差异为 0。新柜身份、设备落位和整柜装配沿机柜资源键；已绑定的机柜沿稳定 CI。 [固定规划契约](contracts/consumption/KICKOFF-CMDB-PLANNING-CONTRACT.md)
- Kickoff 1.35.0 按精确型号及参考架构预览并补齐工程约束。确认结果按网络组展示技术、组网模式、线速和有效约束。落位优先保持 A/B 交换侧故障域独立，项目指定值继续生效。确认清单保存组网约束与供电策略，历史快照保留原值。 [默认值与依据](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#175-参考架构默认工程约束) · [真实对账](docs/qa/kickoff-cmdb-planning/README.md)
- 新规划端接在同一事务写完成的 Connection、Cable 和规划属性，固定设备设施查询按 Revision 批量定位。342 项供电与端接专项的固定 Revision `d6c494e1-d57e-4b44-a7e0-a167798597d4` 逐项一致。较早的规模样例、实际写入进度及差异单列在 [对账记录](docs/qa/kickoff-cmdb-planning/README.md#固定版本对账与写入优化)。
- 64 台 DGX B300＋4 台 CPU＋2 台 DDN 混合项目 `8047a437-d34e-4ff9-bc86-d66c4b1701fd` 生成 `01a21801-5f2d-7e46-8b54-f64242a734ea`，分页对账全部 2,376 条双端。每台 GPU 主机有两条 400G 存储链路并接不同交换机，两台 DDN 共 8 条计划端接。128 条主机侧存储线缆已有条件选型，8 条 DDN 设备侧需要补齐符合当前 APC 策略的光模块或总成，另有 2 个待配端点。记录保留为待审核规划。此次未验证万卡端到端入库和现场实施。 [桌面画布](docs/qa/kickoff-network-workspace/storage-compute-1440.png)
- NVL72 按精确型号建模为整柜系统，以稳定父 CI 与装配模板路径生成和读取柜内资产。外联按已登记成员端口和用途规划，内部工厂连接属于装配。柜内实际几何、最大功耗等以证据为准。GB200／GB300 既有 QA 分别对账 300／298 条入库端接，型号和采购边界见 [整柜验收](docs/qa/kickoff-rack-scale/)。
- 最新的 64 台 DGX B300 验收项目为 `00189435-b02b-45fa-aa12-2c3a0f58fc01`。11,054 项已入库，Revision `f29fb32e-7f17-455e-b380-8a5fea2474c8` 对齐 24 柜、115 台设备落位、2,160 条双端与目录长度、4,320 个接口端口映射。Topology 准备为 ready，Fabric 同版待填 51 个管理地址、48 个 Loopback。QA 使用测试场地数据，该次验收未执行现场下发。 [验收记录](docs/qa/kickoff-planning-upgrade/README.md)
- 最新从零走查另用项目 `f40abd67-01a2-4e03-95d2-75e4185e47b8`、计划 `890be54d-4378-4c7a-9f36-6964d5bb59c1`。输入为 64 台 DGX B300、32 Leaf、16 Spine、3 OOB，四排 24 柜。第一轮缺 B/C 两排间热通道净宽，均衡方案 2,112 条路由待定。通过工程输入补填 1.2 m 后，生成 `01a217ac-1a14-73cf-b711-fa5cb3ed8979` 的三个方案均有 2,160 条双端、路径及选型，均衡方案分为 A/B 各 1,024 条 RoCE 与 112 条 OOB。集中核查四个分区均已打开，Excel 有 2,160 条端接明细。
- 正式批次 `13764afb-f248-4c39-a80f-60ef818105d5` 曾在 139／11,054 项停住。首个 200 端口分块原超出 120 秒执行窗口。按项目与批次限定真实端点后再展开历史与名称，原分块约 4 秒写完。原批次续提后 60 个分块均成功，固定 Revision `ad312480-8602-4102-a32f-73e737a96c5f`。拓扑准备 0 组补录，按该 Revision 分 11 页读回 2,160 条端接，双端、SKU、长度、平面与 Rail 逐条对齐，五个工作区入口可打开。2,112 条跨柜线缆全部有长度。 [端口解析查询](services/api/internal/cmdb/import_relations.go)

### 场景交接

- Kickoff 1.36.0、CMDB 1.22.0、Fabric 0.31.0 修复固定交接。规划器 `planning-2026-11-28.3` 与 AI 提案 v14 按组保存技术与架构，物理 Ethernet 与 RoCE 意图分别入库，IB 不报 Ethernet Loopback，缺项来自确认方案。DGX NVL72 的 48U 装配和 Supermicro M1 的 48U 几何按精确型号持久化。CPU 可独立开局，存储主机、前端及私有后端分速选型，共用分支按物理总成计数。B300 RoCE／Ethernet、DGX GB300 48U、Dell 和 VAST 样例已由 Fabric 接收固定输入。Supermicro GB200／GB300 的固定 Revision 已由 Topology 读回 48U。Supermicro GB300 的托盘消费整柜登记的平顶 OSFP 要求，原生 800GbE 的 72 条 Leaf–Spine 端接已配光学组合并核对固定版本，72 条托盘上联仍待对应物料。VAST 的 200G 无源光纤分路已按 MPO 出口和两端模块固定版本写入；原布局与同排布置各保留 108 条端接，物料待选均为 0。 交接复查覆盖 15 个项目、71 个 Fabric 网络范围，逐范围核对固定版本和配置目标，已补齐 H200、B200、DGX／OEM GB200、纯 CPU、DDN 及 B300＋H200 混合规划的 Fabric 草案和固定网络范围。计算组保存实际采用的技术和模式；精确参考及其设计缺省仅在匹配后记录；只有带外端接的 Leaf 不再进入默认路由和 Loopback 范围。UFM 型号 MUA960B 已发布 2×NDR、带外端口和 689 W 整机最大功耗。设备需求选定 UFM 后随 IB 计算组生成独立 Leaf 接入，固定版本交接已复测。VAST Gen6 CBox 已发布基础 BMC 和带 i350 管理口的配置，Ceres V2 DBox 已发布管理/IPMI 共口，按一条物理端接处理。最新生成复测止于 Kickoff。DDN 双控制器 M/B 接入带外，四个存储端口跨两个交换机笼口精确分组；VAST 管理共口只生成一条端接。两种规划均无待选和待配。Dell F710 的 8 条 100G 前端链路按两个 10 m 分路总成生成，混合速率分配避开禁用笼口，单机最高功耗 887 W 已计入规划。Supermicro 的具体柜内带外出口和 GB300 原生 800G 托盘到 SN5610 的精确物料仍待确认。QM9700 与 Dell 私有后端的实施配置方案仍待对应适配。 [当前消费契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#176-按网络组确认实施输入) · [复测及固定版本](docs/qa/kickoff-fabric-preflight/RETEST.md)
- Topology 差额按视图能力和固定范围计算。机柜型号／U 容量和落位支持批量补录，保留已确认值及逐项结果。保存后刷新同一检查成员范围，更新场景默认 Planning 快照，原入库回执保留原 Revision。NVL72 装配或缺端沿原批次核对。 [验收](docs/qa/kickoff-topology-preparation/)
- Fabric 依网络输入契约消费明确端口、接口、端接及角色，地址缺口在实施设备录入，正式 IPAM 按发布依赖处理。Provision 从两种开局接受固定 `provision_input`。 [Fabric 输入](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#13-当前-fabric-消费冻结2026-11-18) · [Provision HTTP](contracts/openapi/provision.yaml)
- Fabric 首次接收或更新输入从当前项目的 Kickoff「场景准备 → 网络实施准备」进入。缺项计算完成后，通过「交接到 Fabric」确认当前报告的固定版本。有备件时可在这里批量确认，生成排除备件及关联端接的新版输入。 [交接契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#15-项目备件与网络实施范围) · [备件验收](docs/qa/fabric-spare-handoff/)

- DGX B300 交付贯穿复测固定目录型号对应的官方参考。组网模式与型号参考冲突时返回可调整的工程输入项，兼容模式已通过真实 AI Provider 返回 DGX Spectrum。沿同一固定 CMDB Revision 验证了 Topology、Fabric 和 Provision 的本地交接。 [复测记录](docs/qa/dgx-b300-delivery-retest/)

## Topology

- 五个 Planning 工作区以冻结实现 `a8fe18c` 及此后的已批准增量为基线。全局按实际位置层级聚合，项目有登记 Pod 时才显示这一层，未知位置进入未分组。网络架构使用登记角色、类型、语义束、正交通道和 Bipartite。束线采用兼容的平面、事实层和介质，线宽表达成员数。布线保留矩阵、BioFabric、Port Panel 和完整成员，区分缺端与矩阵外连接。追踪从已登记端点与证据读取物理路径，有合格转发证据时才解释逻辑路径。 [五工作区设计](keel-v2-master-spec/10-topology/TOPOLOGY-FIVE-WORKSPACES.md)
- 统一固定项目、Revision、周期及适用 Release／Delivery。Planning 可查看未发布的准备快照。Topology `1.22.0` 在 Fabric／Provision 有已接受的 CMDB 回采后开放「实施中／装机中」，可刷新回采。工作版本固定查询并复用同一截面，从正式快照列表隐藏。正式交付仍读取对应 Delivery 的精确 Revision。快照切换沿统一入口清除旧选择、成员引用和游标。跨视图传递稳定 ID 与站内返回路径。 [消费契约 §30](contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md) · [六项目及浏览器验收](docs/qa/topology-working-view/README.md)
- Global／Network 用轻上下文与 `/global`、`/network` 专用投影。矩阵双轴分页，束线成员与端口按需，Gallery／Room 读摘要，单柜与部件按选择分页。聚合总量独立于显示窗口，成员与分页绑定授权范围、筛选及版本。 [查询和周期契约](contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md) · [查询入口](services/api/internal/cmdb/topology_projection.go)
- 机柜保留空间、双面、正背、剖面及端接导航，用户确认的画布采用约 16px/U 等比尺寸。Room 区分规划空间、测绘与示意。NVL72 精确型号启用专用画布，按柜及成员分页查看 PA/PB、南北向、带外和电源管理，背视选择真实线缆。相同快照按正式落位、装配或已审核柜 ID 读取归属。源 U 刻度及模板占高可分别呈现，缺少有效几何时使用装配示意。 [Rack 消费](contracts/consumption/RACK-CONSUMPTION-CONTRACT.md) · [NVL72 验收](docs/qa/topology-nvl72/)
- 「计算补充信息」优先读取明确选定的入库批次，补录后更新原检查范围。机柜 Planning 读取固定快照的可用功率、供电方式、电压、A/B 路、故障域及已写入的规划负载。容量图使用已登记的可用、占用和保留 U。三个已入库项目逐柜核对 36 个柜位、180 个供电字段、93 条落位和 2,440 个端口的计数。NVL72 样例有 PA/PB 各 72 条端接及 4 条带外端接。整柜装配有 37 个子资产，现有型号缺物理柜高和柜内起始 U，采用装配示意。 [机柜投影](services/api/internal/cmdb/topology_projection.go) · [桌面验收](docs/qa/topology-nvl72/planning-supply-1440.png)
- 实际实现从 [工作区入口](apps/web/src/features/topology/Workspace.tsx) 和 [查询适配](apps/web/src/features/topology/query.ts) 定位，具体图形看对应视图的设计。已有证据见 [概览](docs/qa/topology-overviews/)、[布线与追踪](docs/qa/topology-cabling-trace/) 和 [快照切换](docs/qa/topology-snapshots/)。
- 网络架构与物理布线按固定规划快照展示端点用途、网络组、Plane、Rail、Bond 和线缆型号版本。网络实施页按交付、实际 Revision 和设备读取八类回采事实，保留原规划参照。CMDB `1.16.0` 选择性记录经核验的端口 VLAN 与网桥。 [字段对账与验收](docs/qa/kickoff-fabric-topology-audit/README.md)
- Topology `1.21.0` 全局拓扑用按登记位置排列的机柜索引，搜索按稳定 CI 定位。柜内目录、Server × Leaf 矩阵、跨柜连接及原始端接在同一工作区打开。位置摘要跨分页返回未定位总数。首屏只读位置摘要，开启连接层后读取真实连接。 [消费契约](contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md#17-global--network-dedicated-planning-projections--openapi-15)
- Topology `1.20.0` 网络架构用固定快照并列展示计算与存储、带内、带外。A/B 同 CI 的独立口共用设备节点。范围可细化到 Fabric、Pod、SU、Rail，设备邻接按对端 CI 分页并返回完整计数，具体端接按选定对端另查。实施回采沿 Fabric Delivery 与实际 Revision，装机沿对应 Provision Delivery。 [消费契约](contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md#29-network-architecture-多平面与-podtopology-http-1200) · [验收](docs/qa/topology-cabling-trace/NETWORK-ATLAS.md)
- Topology `1.13.0` 的物理布线可组合固定 Revision、SU、计算 Plane 和 Rail。新增 SU 成员、跨柜、Rail 与 Leaf、Spine 与 Core、GPU 路径和共同故障点矩阵。现有端接、BioFabric、清单和导出沿同一范围。规划 GPU 亲和与现场 GPU 标识保持各自语义。B300 样例通过 A/B、Rail、成员与游标核对，2,000 卡样例按同一固定范围读取 7,228 条端接的矩阵窗口。 [验收](docs/qa/topology-cabling-trace/MATRIX-DIMENSIONS.md)
- Topology `1.16.0` 的 BioFabric 以设备 CI 为行、物理 Cable 为列，沿固定 Revision 提供 PixiJS／SVG 视口与精确成员。新增 ToR 机柜接入与双接入核查、A/B 网络组对账、独立存储和显式带内共网图例。互连数量按真实线缆统计，逻辑配对沿 CMDB 的实际证据。 [消费契约](contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md#28-biofabric-torab-与存储范围topology-http-1160) · [验收](docs/qa/topology-cabling-trace/BIOFABRIC-DEVICE.md)
- Installed 可按实际交付直接分页查看设备，无现场机柜落位时仍可下钻。CMDB `1.17.0` 的单设备固定查询读取物理部件、GPU/PCI 身份、接口状态、交付冻结的软件和已有关系。计划与网络回执按交付的原规划版本独立切换。 [字段对账](docs/qa/kickoff-fabric-provision-topology-audit/README.md)

## Fabric

- Fabric 0.36.0 为已匹配型号修订的 QM9700 和 N9K-C93108TC-FX 增加 MLNX-OS／NX-OS 原生命令，沿用配置审批、Flows 工程任务、回采和固定交付快照。支持主机名、管理 IPv4、已确认端口管理启停，地址变更保留设备当前 VRF。六个新项目逐项核对 12,776 条规划记录及 2,390 条双端端接，35 个范围均可生成预览，13 台模拟交换机完成基线实施和交付快照读回。 [六型号网络交付复测](docs/qa/fabric-consumption-completion/six-gpu-native-retest-2026-11-28.md)

- 同用途旧范围不会替换固定 Fabric。未绑定端口不影响其他设备事实的只读回采，已解决的连接、身份和 NOS 待办随实际回采更新。Topology 按各自固定快照读取设备序列号与基线。UFM、现场链路和协议运行核查仍须单独采集。 [此前的 Cumulus 验收](docs/qa/fabric-consumption-completion/six-gpu-projects-2026-11-28.md)

- Fabric 0.35.0 浏览器逐项目复测覆盖本地 140 个项目。88 个工作区实际探活，27 个生成待确认方案，61 个重新生成默认范围预览（238 台、523 条命令）。4 个有实施记录的项目均可查看单条命令起止时间并跳到 Flows 同设备日志。具体接入、管理子网、现场身份、端口映射和 NVL72 型号缺项见 [复测报告](docs/qa/fabric-consumption-completion/workbench-functional-retest-0350-2026-11-28.md)。

- Fabric 0.35.0 / CMDB 1.23.0 支持按 VRF 配置 IPv4、IPv6 单播与明确的前缀宣告。命令生成、NVUE 回采、时态写入和固定 Revision 投影使用同一语义。迁移 113 已应用到本地。Cumulus 模拟项目 d97e8ae8 从方案 r4 的浏览器命令生成，经 Flows 下发、实际回采和交付后，在 CMDB Revision 6682bcfe-8191-4747-85d9-196fb3e1ed3e 读回双栈单播与两个宣告前缀。 [BGP 编辑验收](docs/qa/fabric-consumption-completion/bgp-address-families-1440.png) · [BGP 接口基线](contracts/FABRIC-API-BASELINE.md#fabric-0350--cmdb-1230--bgp-地址族和前缀宣告)

- 浏览器逐项目走查覆盖本地 140 个项目，88 个已接入工作区完成六类入口检查。独立 Cumulus 模拟在浏览器走通命令编辑、独立批准、Flows 提交、回采、交付和 Topology 原快照跳转。命令审核覆盖 60 个项目的 877 个设备目标，修正 3 个 NVL72 项目 6 台交换机的主机名、自定义 Bond 类型声明和任务结果路由。真实 BGP 会话、RoCE 运行和非 Cumulus 设备验收仍依赖现场。 [逐项走查和命令审核](docs/qa/fabric-consumption-completion/workbench-functional-review-2026-11-28.md)

- Fabric `0.34.0` 的实施结果默认读取已提交批次，设备详情分别读取当前计划与最近成功回采。已复核 88 个工作区、60 个确认方案、4 个执行项目的 11 个批次和 61 条逐设备执行回执。资料开局模拟的旧方案回采可从设备详情打开，预览项目显示尚未执行。独立 PostgreSQL 的 Fabric 集成验证通过。 [接口基线](contracts/FABRIC-API-BASELINE.md#fabric-0340--实施回执与回采入口) · [浏览器证据](docs/qa/fabric-consumption-completion/historical-device-readback-1440.png)

- 本地 140 个项目已核对实际工作台记录。88 个已接收网络输入，其中 28 个未确认方案、1 个未生成预览、55 个仅生成预览、4 个已执行并回采。现有 55 台设备已有配置回采，默认详情能关联当前方案的 29 台，其余 26 台的回采只能从历史进入。资料开局全流程模拟抽查到一台设备旧方案保留 64 条端口回采，但默认详情的当前工件为空。 [逐项目核查](docs/qa/fabric-consumption-completion/workbench-data-audit-2026-11-28.csv)

- 项目交付负责人默认拥有本项目的配置准备权限（`fabric.configure`），用于生成预览和编辑设备命令。迁移 112 同时覆盖现有项目绑定和新建项目默认角色。设备命令下发仍使用独立的 `fabric.deploy` 授权。 [授权迁移](db/migrations/00112_fabric_delivery_lead_configuration.sql)

- 命令与实施逐设备展示身份、NOS、管理地址、SSH 用户、端口和方案参数待办，按相同处理入口聚合。发现按稳定 CI 限定到当前设备，地址直达原录入表单，路由或接口参数沿同版范围打开。命令预览继承设备准备记录的 SSH 端口，空值使用 22。方案端口编辑按原 Bond 成员分组，Cumulus 单交换机完整成员可显式绑定既有 Bond 目标。跨设备聚合、新 NOS 操作和现场端接证据仍按实施范围和设备能力核对。真实浏览器验证项目 `5aac5fd8` 的工件 `5d9f9b4e` 同时返回身份、NOS、端口、管理地址、SSH 用户待办，发现和地址路由通过。 [命令工作台验收](docs/qa/fabric-consumption-completion/workbench-actions-1440.png)

- 54 个历史 QA 方案已按原生成版本完整入库，全部固定交接、审查并生成命令预览。已核对 222 个网络范围、19,302 条端接、1,984 台规划网络设备和 20,058 个确认范围端口成员。17 个范围未获得配置档案分配，835 个预览目标待采集设备身份。批量交接读写连接争用和规划任务中断续跑已修复。迁移 111 将端接校验限定到稳定端口的时态版本，已在本地应用。正式下发、回采和 Topology 实施读回由独立 Cumulus 模拟闭环支撑，其他 NOS 按现有适配与实际证据判定。 [逐项目、逐范围及工作台证据](docs/qa/fabric-consumption-completion/cohort-54/)

- Fabric `0.33.0` 读取固定的 Fabric／Plane、SU／Rail、同版容量、拆分父口与通道、存储约束、Bond 完整成员和带外上联。24 个历史工作区的 100 个范围通过最新候选生成与审查。隔离项目的新命令经 Flows 下发并回采，固定交付 Revision 的 32 条端口配置及路由和 RoCE 已由 Topology 读取。失败 ZTP 可针对单设备重新引导，原记录保留，回归已走通 Kea、Option 239、TFTP、新脚本和 SSH 正式纳管。IB／UFM、Dell 非 Cumulus 适配和各项目正式交付仍按实际能力和记录核对。 [逐项目及验收证据](docs/qa/fabric-consumption-completion/) · [组网输入契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#178-固定-su-容量与拆分实施)

- 组网方案消费已核查本轮 82 个历史项目。78 个有生成结果，24 个现有工作区走现行 API 复核 116 个范围，报告保留实际绑定的生成版本。确认 16 个空计算实施范围以及 11 个 IB、2 个存储后端范围缺适用档案。已按场景归并消费适配顺序。 [全量项目与范围记录](docs/qa/kickoff-fabric-preflight/FABRIC-HISTORICAL-NETWORK-AUDIT.md) · [字段级断点](docs/qa/kickoff-fabric-preflight/FABRIC-CONSUMPTION-GAPS.md) · [Fabric 全功能补齐实施任务书](keel-v2-master-spec/Keel-Fabric-Network-Consumption-Completion-Taskbook.md)

- 64 台独立 B300 走查项目 `f40abd67` 从 Release `d414059d-f0f6-42d6-b974-30a0fd571903` 接收 51 台网络设备。Excel 已保存 51 条管理地址与 48 条 Loopback。原失败 ZTP 批次保留，通过新版入口对单台重启引导，真实 Kea、TFTP 和回报成功，SSH 已纳管。该走查使用隔离管理网，后台原默认路由保持不变。 [批次证据](docs/qa/fabric-consumption-completion/ztp-retry.json)

- 上述重规划 Revision `e10b489b-2a48-4fe7-884f-a036b8b64a37` 已从开局网络实施准备发布为 Release `fecfbc20-8f97-4052-bcc6-0c567fb34f68`，Fabric 工作区接收为输入 r2，显示 5 台网络设备及既有管理地址。走查停在 ZTP 管理网入口。浏览器探活显示 Kea 运行且 TFTP 可用，该项目尚未配置 Kea 管理子网；两台原走查交换机是 SSH/NVUE 模拟，无法执行设备侧 DHCP/引导。续测需为当前项目提供隔离 DHCP 子网和能走 DHCP Option 239 / TFTP 的模拟目标。新输入下后续命令、交付及 Topology 实施视角未继续。 [Kea 本地接入](infra/dev/kea/README.md)

- Fabric `0.25.0`。实施工作台先按固定 Kickoff Release 和 CMDB Revision 选择真实 GPU 计算、CPU／带内、存储或带外等网络范围，再独立编制、核查和确认。确认一组保留其他组，后台任务与命令按同一范围衔接，共用设备的配置按稳定端口合并。Cumulus 5.16 支持明确端口的 Access／Trunk／Native VLAN 和实测核对。Skill v7 按组内实际架构、适用配置和已审核知识提供建议。 [编制契约](contracts/FABRIC-API-BASELINE.md#fabric-0250--分网络编制与二层端口目标) · [实测和截图](docs/qa/fabric-workbench-upgrade/#fabric-0250-分网络编制)
- ZTP 由固定纳管版本驱动设备批次，支持原生 Cumulus、ONIE 安装引用和已有固定脚本。回采单列运行证据，交付批量复查当前 CMDB 事实。 [工作台和纳管验收](docs/qa/fabric-workbench-upgrade/)
- 项目下有实施设备、ZTP、实施工作台和任务记录。实施设备以已确认规划为上下文，支持规划／实际对照、地址录入、Excel 和当前版本的 AI 缺项建议。NVL72 柜内管理交换机以已登记柜外连接确定实施范围。
- Cumulus ZTP 使用原生 Kea，按项目管理接口和子网探活，关联租约、引导、设备回报及 SSH 互信。实施工作台的 `workbench/plan`、`workbench/commands`、`workbench/results` 分别承接逐设备配置目标、冻结命令及回采。正式下发和只读回采复用项目 Flows 执行配置，各自保留独立回执。
- 「命令与实施」同页保留配置范围和生成操作，下面展示所选交换机的命令。设备深链接按稳定 ID 定位，刷新保留选择。 [入口验收](docs/qa/fabric-command-entry/)
- 命令生成入口提示缺少项目实施权限，命令组成不全的设备显示「部分配置待补」。Cumulus 只读发现以已绑定的 Spectrum 型号笼口、拆分能力和实读通道对齐原规划 Port CI。走查项目以 NE 重新发现后，Leaf 的 32 个、Spine 的 16 个 2×400G 通道全部复用规划 Port ID。两台设备按命令 r1 经项目所有者 DL 审批，由 NE 使用项目 SSH 执行配置提交。 [发现身份匹配](services/api/internal/cmdb/network_breakout_discovery.go)
- 走查项目 Plane A 的两台模拟交换机通过正式批次 `b2a89d5c-a4fa-4eab-a5a6-0bad38d00860` 下发与回采，均退出 0。交付 `da11c896-92ff-5449-8894-bc3ecbdb0d36` 固定实际 Revision `2fbcba56-de07-42e0-9493-f4e4b582b4d2`。从交付入口打开 Topology 网络实施，实际事实可查 4 条地址、48 条端口配置、两台的 RoCE、路由与 NOS。模拟器没有发现邻接，拓扑按部分交付显示。
- 正式下发按当前 CMDB 项目归属检查已选设备。包含已确认备件或已移出范围的目标时整批返回冲突。相同已保存命令版本和目标集合的重试返回原回执，目标有变化时返回冲突。 [下发约束](contracts/FABRIC-API-BASELINE.md#实施工作台命令下发)
- Fabric `0.27.0` 的实施结果以设备选择、独立命令执行记录和直接展示的配置核对为主。命令记录沿冻结顺序显示任务提交、起止时间及逐命令结果。历史按已有 Flows 回执读取。 [结果契约](contracts/FABRIC-API-BASELINE.md#fabric-0270--逐命令执行记录)
- Fabric `0.29.0` 以固定端接所在的网络组、平面及端口用途确定范围，实施设备展示同源的布线、接口用途、Rail 及规划 Bond。缩小选择保持范围 ID；OOB 与计算域各自编制。 [场景输入契约](contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#16-已确认的计划布线及-bond-成员)
- 首族 NVUE 5.16 支持适用的基础、端口、路由／BFD、RoCE 配置及回采。CMDB 根据确认的实际事实记录，适用目标显式完成后捕获 Fabric Delivery 与实际 Revision。Docker 已验证 DHCP、SSH、逐设备执行、回采、局部失败与版本消费，现场的机型及 ASIC 能力另行核验。 [任务书](keel-v2-master-spec/Keel-Fabric-Implementation-Taskbook-v2.1.8-complete.md) · [API 基线](contracts/FABRIC-API-BASELINE.md) · [首族验收](docs/qa/fabric-completion/)
- Fabric 0.22.0 / CMDB 1.9.0 已闭环接口 CIDR、VRF、网关实际回采及默认 NE 的交付。DZ 第二轮验证三台 Docker 接入、只读回采、正式批次、固定实际版本与 Topology 地址展示，Provision 使用同一实际 Revision 发布两台测试安装目标的输入。五条地址事实、两条路由、两条 RoCE 可查，项目仍是部分交付。51 台设备查询实测 429 毫秒。 [DZ 第二轮验收](docs/qa/fabric-dz-sim/retest.md)

## Flows

- Keel 自研工作台通过 Go Adapter 使用原生 Kestra。Studio 管理 YAML、画布、版本文件、运行与 AI 草稿审阅，执行中心查询任务运行、日志及输出。工程任务 `/projects/:projectId/flows/jobs[/<batch_id>]` 以项目和来源组织固定脚本、逐目标参数及结果，日志 Ask 跟随当前任务或目标。业务确认由提交模块处理。
- Fabric 正式下发和 Provision 回采复用通用执行。已交付设备的批量命令入口为 `/projects/:projectId/flows/commands`，逐节点显示输出、退出码和状态，批次可恢复。隔离环境中真实 SSH 两节点的 `date` 已验收。 [Flows API 基线](contracts/FLOWS-API-BASELINE.md) · [真实引擎验收](docs/qa/flows/stage3/) · [批量命令](docs/qa/flows/batch-commands/output-1440.png)
- Flows `2.12.0` 支持项目 SSH 执行配置。Fabric 提交与 Flows 批量命令提供同一录入表单，项目 `flows.manage` 可录入私钥与可信主机公钥。私钥在 Keel SecretStore 加密保存，运行时使用 Kestra 原生 `SECRET` 输入。走查项目通过浏览器保存、选择配置并登录两台本地模拟交换机，执行详情对私钥脱敏。 [项目 SSH API 与部署配置](contracts/FLOWS-API-BASELINE.md#11-直接脚本批次与工程任务2026-11-18280)

## Provision

- 同一走查项目 `d97e8ae8-3299-4530-8336-4e59ec6253e9` 已配置项目专属的独立 iPXE 模拟镜像、引导工件及双机 SSH。开局装机输入 `f6d91e84-6fc0-4fc3-aba1-8031864cbf92` 检查无阻塞，原规划 Revision、两条启动 MAC、镜像摘要及目标盘沿发布进入装机批次 `01a2176d-f5cd-7689-8cad-a97260268549`。两台本地模拟设备通过真实引导 HTTP 资源与签名安装回报，同一 Flows 批次 `19ac7b69-e64f-4981-a35c-f2fb1d30b5c9` SSH 回采两台通过。 [装机目录与本地部署](infra/dev/README.md#provision-装机输入配置)
- 两台新序列号以首启与同 CI 的 SSH 回采对照，经 CMDB 审核后发布交付 `582d22b1-8f05-583d-8bf6-f8a7e1237f0b`，固定实际 Revision `3f6e6341-6c40-4a0f-8b65-59ee70e1a7c3`。Topology 从交付入口读取两台设备的序列号、共 16 个 GPU UUID 和 16 条 PCI BDF、56 个实物部件、6 条软件事实及 2 条网口 MAC／状态／速率。此轮使用独立引导网络和模拟回报，现场 DHCP、写盘和 U 位仍待实测。首启管理地址留在 Provision 回报，实际快照有接口状态、无地址事实或现场落位。
- 配置拉齐和交付汇总读取 CMDB 当前的设备与 GPU 身份待办，裁决后自动清除已处理项。Linux 回采可按 SMBIOS Type 39 登记有可信序列号的电源模块。
- 六型号同项目续测完成 58 个安装目标的模拟首启、Flows 回采和固定装机交付，共读回 224 个 GPU 身份。Installed 保留 NVL72 父装配，Fleet 读取两整柜位置，48U 规划刻度与实测几何分开。六项目的 Validation 基线均已运行，硬件覆盖和互联待现场证据，交付验收仍未签收。 [逐项目对账](docs/qa/provision-handoff-batch/six-model-downstream-2026-11-29.md)
- 六型号续测修正了型号硬件核查范围。共 50／124 项可比，其中 12 台管理节点缺型号部件基线，另有 62 项待补匹配实物证据。NVLink 跨托盘核查按采集主机、GPU UUID、PCI 地址、注册状态和同一 Clique 验证；装机硬件关系查询按两个端点计证据。四个 IB 场景的 8 个目标通过 UFM 只读 Flows 模拟任务，现场配置、CMDB 端口事实回写和 DDN 专用采集待正式设备数据。 [续测记录](docs/qa/provision-handoff-batch/six-model-downstream-2026-11-29.md#同项目软件补齐复测)
- 同六项目已补齐隔离演示数据，固定在各自独立的模拟工程快照。190 台交换机回采、58 个装机目标软件补采、314 条落位、224 条 NVLink 模拟关系、48 个存储控制器均已读回。原 Planning、Fabric Delivery 和 Provision Delivery 保留，模拟数据沿对应 Flows、CMDB 和 Validation 读取。 [项目、任务与快照对照](docs/qa/provision-handoff-batch/six-model-sim-data-2026-11-29.md)

- 项目装机入口为 `/projects/:projectId/provision/pxe` 与 `/projects/:projectId/provision/os-gpu`。固定输入可建批、准备 PXE/iPXE 镜像及工件、处理逐目标回报、重试和异常。NVL72 计算托盘以独立 CI 为目标，沿同版装配路径解析其型号配置。
- Kickoff 装机准备按设备补充实际启动网卡 MAC 和目标盘，可将已确认值随发布传给 PXE；缺 MAC 时在装机批次补录一次。具备相应权限时，可从场景准备直接建批。PXE 以批次显示引导准备、现场启动与真实安装回报。网络启动需要可从装机网络访问的 DHCP 和引导服务、有效镜像及明确目标盘。通过带外控制启动时才需要可用 BMC。 [工作台](apps/web/src/features/provision/PxeWorkspace.tsx) · [HTTP 契约](contracts/openapi/provision.yaml)
- CMDB HTTP 1.14.0 支持在装机准备中按目标 CI 和固定 Revision 分页读取规划端接。正式装机输入发布时，读取同时绑定 Release 和目标范围。界面在设备详情显示适用的带内／带外端接，启动网卡 MAC 与目标盘仍独立填写。 [验收](docs/qa/kickoff-network-handoff/README.md)
- 生产网启动准备按目标 CI、启动网、双方端口和正式 Network Input 校验，读取对端交换机在同一 Network Input 下的交付 Revision 和端口配置。缺项按设备提示，独立 PXE 继续使用自身的引导条件。当前现场启动、地址域可达性仍靠实际装机网验证。 [装机校验](services/api/internal/kickoff/provision_scenario.go)
- PXE 带外准备与设备详情共用单一抽屉。切换时更新当前批次的 URL 选择，关闭后保留批次和筛选。 [工作台](apps/web/src/features/provision/PxeWorkspace.tsx)
- Provision 0.9.0 的配置拉齐按设备查看安装结果、实际配置与差异。一次选择共用执行配置的设备，由一个 Flows 工程任务只读采集并自动核对逐台结果。审核后的软件与硬件观测写回原 CMDB CI，交付绑定实际 Revision，供 Topology Installed、Fleet 和已交付命令目标消费。现场网络启动、安装与带外控制仍需真机验证。 [任务书](keel-v2-master-spec/Keel-ProvisionTaskbook.md) · [验收](docs/qa/provision-handoff-batch/) · [消费契约](contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md#22-provision-实际装机交付消费)
- Provision 0.9.1 的批次读回固定型号。建批保留开局已确认的启动 MAC，生产网装机冻结发布与对端端口证据。在配置拉齐中随审核保存已实测的主机接口 MAC、状态和速率，并延用稳定接口身份。 [六段对账](docs/qa/kickoff-fabric-provision-topology-audit/README.md)

## 实施后设备工作区与 Provision 硬件维护

- Fabric 0.28.0 延续设备路由，设备详情接入实际接口、LLDP 覆盖、精确配置及核查、执行和资产历史。列表使用固定输入的服务器端机柜筛选、稳定排序和分页。规划 Cable 与已观测邻接保持独立。 [设备详情验收](docs/qa/nextstage/fabric/)
- Fleet 使用 `/fleet` 的总览、设备、GPU 与异常。CMDB 1.13.0 在同一授权读取范围内区分 GPU 主机、NVL72 整柜及成员、CPU 和存储设备。机柜主对象沿稳定父 CI 下钻，分别统计已登记、已观测、已交付计算托盘与物理 GPU。列表快速查看和分类型 360 复用正式 CMDB 数据及按设备授权读取的 Provision 实施结果。驾驶舱、项目页面与 Fleet 共享侧栏导航范围，Fleet 查询可独立切换为全部授权项目。 [Fleet 契约](contracts/openapi/cmdb-facts.yaml) · [验收](docs/qa/nextstage/)
- Fleet 入口与驾驶舱之间复用所携带工作空间的会话和项目缓存。Fleet 查询范围可独立切换并随侧栏入口恢复，`/fleet` 直接渲染总览。最新浏览器复测记录了导航期间的应用壳、会话和范围请求。 [复测](docs/qa/nextstage/README.md#fleet-入口导航回归)
- Provision 0.8.0 的固定 Revision 目标读取支持整柜托盘型号兼容和 GPU 预期数量。装机和已审批回采分别记录完成度。GPU 采集覆盖、实际数量及差异独立呈现，准确观测可先入库，存在差异的目标继续待核对。硬件管理沿原 BMC 绑定读取设备公布的 Redfish 资源，分别显示物理磁盘、逻辑卷、控制器、供电与可用性证据。批次带外核验复用已验证关系，需补充时按设备序列号验证端点并使用现有 SecretStore。 [HTTP 契约](contracts/openapi/provision.yaml) · [SIM 和启动配置](infra/dev/provision-redfish/README.md)
- 固件升级从目标设备选择或上传固件，上传可按已验证的 Redfish 清单补全同类设备兼容属性并计算摘要。经 Kestra 受控编排，在批次逐台显示变更前、计划与实际回读版本及 CMDB 回执。既有隔离验收覆盖三台 SIM 的 Canary 和后续波次、独立审批、S3 上传及恢复。现场启用仍要求已验证的机型／BMC 版本和适用动作。 [执行回执](docs/qa/nextstage/provision-firmware-result.json) · [边界与验收](docs/qa/nextstage/README.md)

## 生命周期比较与交付验收

- 项目侧栏「交付验收」下有机房与整柜、网络验收、软硬件基线、GPU 通信验收、负载与长稳、交付签收。工程驾驶舱可直接进入。原 `/validation/lifecycle` 导向机房与整柜。历史比较、问题处置和原签收报告继续可访问。 [HTTP 0.4.0](contracts/openapi/validation.yaml) · [交互设计](contracts/design/validation/DELIVERY-WORKBENCH-UX-PROPOSAL.md)
- 工程核查固定项目范围、规划 Revision、实际回执和原证据。新回执按稳定成员判断影响，保留未受影响范围的原结论。柜级和设备级设施读数支持人工记录、Provision 已核实 Redfish 和已校验的同版长稳站点数据。Fabric 阶段可基于确认的网络平面与双端物理端口独立运行 RDMA 和已批准的切换验证。PFC／ECN、IB 计数变化、Bond 回读和实际恢复证据采用各自口径。 [消费契约](contracts/consumption/LIFECYCLE-COMPARISON-CONTRACT.md)
- B300、GB200 NVL72、GB300 NVL72 和独立 Fabric 有验收方案模板。批准标准和精确目标组后，套件后台执行，回执包含逐项状态，可复测未通过组。覆盖 CPU、STREAM、CUDA、精确软件版本、DCGM、NCCL、NVBandwidth、HPL／HPL-MxP、FIO 和站点负载。测量以独立数据集后台导入并校验摘要，按目标、GPU 对和时间窗口读取。签收可纳入运维接收、用户验收、移交材料和管理确认，报告冻结同一证据。迁移 `00098`、`00099`。 [现场执行配置](infra/dev/validation/README.md)
- 专项实测由项目 Flow Binding、现场工具和授权设备映射驱动。PDU／CDU 自动数据需要现场采集器，控制路径切换需要站点批准的执行器。真机贯穿和生产规模验收由后续现场安排。 [当前桌面检查](docs/qa/lifecycle/qualification-suites/README.md) · [既有规划验收](docs/qa/lifecycle/professional/README.md)
- B300 双入口已贯穿到交付验收。两个当前固定规划落位分别通过 94/94、54/54 项。模拟网络配置签收分别覆盖 30 台交换机（8,156/8,156）和 22 台（2,360/2,360）。96 台装机基线已签收，核对了 768 个模拟 GPU UUID。交互组增配两台 Spine 后，新规划、网络和装机回执沿同一规划版本追溯。历史交付按自己的固定版本读取，精确签收成员以交付回执为准。现场物理链路、网络运行回采和 GPU 性能仍待实测。 [双入口验收记录](docs/qa/b300-dual-entry-sim/README.md)

## 代码质量治理

- Phase B 已修正驾驶舱和 Topology 固定装机回执、统一工作区主区域并优化 CMDB 清单。Fabric 执行结果和 Kickoff 来源／证据从编排组件拆出。CI 和浏览器用例已对齐现行账号／项目入口。 [Phase B 与实屏](docs/quality-review/CLEANUP-CHANGELOG.md)
- 线缆重算复用生效端口索引，B300 和 NVL72 的完整结果与基线对账。Worker 可记录数据库阶段错误。已验证旧工作台本地产物可清理，当前资源与兼容 API 保留。 [后端复验](docs/quality-review/CLEANUP-CHANGELOG.md#代码与界面)
- Phase C 已收口接手入口。根目录记录开发约定、启动和当前交接，设计包保留任务导航及权威索引。正式 OpenAPI 和数据契约继续在 `contracts/`。Validation 已修复会话引用，重生成与漂移检查通过。Flows 逐目标终态仍从 Kestra 获取。 [接手指引](keel-v2-master-spec/CODEX-START-HERE.md) · [权威索引](keel-v2-master-spec/00-master/DOCUMENT-INDEX-AND-AUTHORITY.md)

- Phase D 的契约、生产构建、精确签收浏览器与 Go vet 通过。仓库格式、两项 ESLint 及 Kickoff 四组集成失败归因到既有基线。 [完整验收与证据](docs/quality-review/ENGINEERING-QUALITY-ACCEPTANCE.md)

## 当前缺口与验收边界

- **六型号隔离模拟（2026-11-29）**。六个全新交互开局项目固定 Planning Revision，累计确认入库 19,128 条。通过签名 iPXE、Flows 基线和 Provision 写回 58 台设备及 224 张模拟 GPU，DDN 侧回写 48 个模拟控制器。CMDB 以连接事实层定位相同 Port CI 的对应时态，避免规划端口遮蔽观测端口。交付进度以项目的原生 Fabric／Provision Delivery 和实际固定版本为准。 [项目与验收记录](docs/qa/six-gpu-full-simulation/README.md)
- **预期与实物关联**。已审核回采经 CMDB 复用现有身份裁决定义和关联命令。无冲突的强身份可登记实物，型号和预期位置能唯一确定时自动关联。无稳定身份、重复或歧义项保留原回采供人核对。进入新实际快照的对应关系用于 Topology「已关联」统计，历史 Planning 保持固定版本。NVL72 专用管理、互联及整柜健康仍取现场授权证据。 [身份与实物回写](services/api/internal/cmdb/provision_inventory.go) · [关联](services/api/internal/cmdb/provision_realization.go)
- **本地恢复**。用 `./scripts/dev-up.sh --all` 恢复当前的容器和数据卷。Flows 测试目标的主机密钥在受保护的本地目录持久化，重启后可恢复严格主机校验。 [启动说明](infra/dev/README.md)
- **Topology 投影**。已核对 B02 的 75 kW、415 V、A/B 规划供电参数写入固定 CMDB 快照。机柜电力页目前读取型号额定值，还缺这些项目规划值的展示。RoCE／OOB 用途可分组，正式 Fabric／Rail 的固定读侧仍缺。现场实测几何、配电关系及适用逻辑证据继续按原消费契约登记。 [交付记录](docs/TOPOLOGY-DATA-REQUIREMENTS-AND-DELIVERY.md) · [Rack 缺项](contracts/consumption/RACK-CONSUMPTION-CONTRACT.md)
- **型号与项目事实**。精确功耗和机柜装配按现有来源与配置记录。SN5610／SN2201 的已知功耗条件用于估算，厂商整机最大值仍待证据。个别项目的型号绑定、NVL72 装配确认、ISP 对端或冲突按各批次证据处理。 [功耗证据](docs/qa/cmdb-catalog/power-evidence-2026-11-18.md)
- **现场与容量**。待现场验收的范围包括 Fabric 实际交换机与适用 ONIE/NOS 组合、Provision BMC／装机网络／镜像／GPU 软件及 Installed 浏览器联调。大工件传输、生产运行隔离、万级并发与运行 SLO 尚需专项验收。最近 B300 QA 的 60 个入库分块约用 10 分钟，验收记录保留阶段实测。 [入库及耗时](docs/qa/kickoff-planning-upgrade/README.md)
