# Keel Kickoff 交互式工程开局｜Codex 可执行任务书

版本：v1.6.3（2026-11-15，本阶段生成—采用—入库—固定Revision消费闭环；目录/冻结契约缺项见§0.10）
基线：Keel V2.1.8
范围：Kickoff 新增 Planning-first 交互式工程开局
平台：H100 / H200 / B200 / B300 / GB200 NVL72 / GB300 NVL72

---

# 0. 实施可行性核对与必要澄清（2026-11-14）

**结论：产品方向可行，可以开始交互式草稿与输入开发；不能将现有能力认定为可直接调用即完成全部规划、入库和正式发布。以下补齐属于本任务实现依赖，不重建型号库、不修改冻结的 CMDB/Topology 契约。**

路径核对：本次收到的任务书实际位于仓库根目录 `Keel-Kickoff-Interactive-Engineering-Taskbook.md`，设计包目录中未找到同名文件。本次在此原件补充，不生成第二份任务书；后续引用以实际路径为准。

## 0.1 产品与算法语义修正

1. **两种开局项目级互斥，但交互式内部允许上传现场资源文件。** 资源 XLSX/CSV 是交互式草稿输入，不是启动 `source_import`。沿用 `kickoff.project_mode`，不能因复用上传/核查代码改变项目模式。Review/Commit 的共用领域逻辑须按持久模式授权；原资料入口继续仅接受资料模式。
2. **阶段二不要求用户确认 Proposal。** AI Proposal 通过确定性结构/适用性校验后作为候选计算输入，集中确认在阶段三。型号未找到或存在多变体时，阶段二保留受影响部分的未评估结果，阶段三选已有精确 Revision 后局部重算；不让 AI 补造规格，也不停止其他独立设备组。
3. **位置层级引用冻结身份，现场层级只在草稿中表达。** Room/Row/路径节点不是当前已存在的正式 CMDB 位置对象的证明；映射不到正式身份的层级、现场坐标与路径留在 Kickoff 草稿。无 Pod 不生成 Pod。不得把示意位置写成测绘事实。
4. **规划连接必须区分精度。** 组到组的连接需求/数量只是草稿；只有设备与两端明确的规划 Port/Interface/TerminationPoint 可落为正式 planned Connection。经用户确认的确定性端口分配可以形成规划端接，但不是实际物理口绑定。不能用组级数量制造空端点 Cable 或伪造实际连接；不强制等待 Fabric/Provision 才能登记有效规划。
5. **功率缺失只影响对应计算。** `power_w`、`typical_power_w`、`maximum_power_w` 保持各自口径，不能把缺失 typical 静默替换为 maximum 并声称同一种结果。PSU 模板数量不等于已知 Feed 分配/冗余结构。N-1 须同时计入需要迁移的已有负载、预留及本次负载；只有总容量时明确仅完成总量估算。未知不能按零计入，也不能阻止其他已知规划入库。
6. **分配与 U 排布共享一个空间可行性模型。** 数量分配就使用精确连续区间、0.5U 步长与已知安装面占用；不能把独立 front/rear 或多个碎片区间简单相加。冻结 Placement 不能表达的 0U/内部 Tray 位置留草稿，不伪造 1U。局部交换/修复遵循同一词典序目标，不能用加权罚分牺牲更高层目标；固定排序、迭代上限和同分规则。策略只在数据足够时比较 Cable 优化，缺路径时不伪称线缆成本更优。
7. **长度和 BOM 的精度必须一致。** 未知端口面板坐标时，柜内段采用有来源的估算区间；端到端长度不能因桥架段精确就声称整体实测。光纤与光模块分别计量；兼容性需同时考虑连接器、极性、光纤类型、端口/模块模式、速率和适用距离，不能只比较长度。无兼容 SKU 仅留该采购项待确认，不阻断有效资产/落位/端接。经济方案若短于区间上界，不得作为保证可施工的采购结果。
8. **候选与正式版本分开。** 每次生成固定输入草稿 Revision、Model Revision、Knowledge Pack、Reference/Pattern 和算法版本；方案共用稳定规划键，切换方案不复制 CI。核查前不写正式 CMDB。入库后调整以明确差异产生新事实版本；重试复用幂等键与已完成批次，不重建已入库设备。Release 固定最终 CMDB Revision，不能用准备态回执冒充正式发布。

## 0.2 规划输出到冻结契约的映射

`SUPPORTED` 仅表示该范围可表达并消费，不代表交互式写入适配已经实现。

| 规划输出 | 冻结对象/字段/关系 | 既有写入入口 | Topology 消费位置 | 状态 |
| --- | --- | --- | --- | --- |
| Rack/服务器/交换机/存储等实例与精确型号 | Asset CI、project assignment、Model Revision binding、planned_asset_key | CMDBPlanning、CMDBImports、正式型号绑定领域服务 | Global/Network 摘要目录，Rack Details | SUPPORTED；须增加交互式候选与证据适配 |
| 正U、已知安装面的落位 | CmdbPlacementCreate：rack_ci_id、asset_ci_id、u_start/u_height、mounting_face、planned | CMDBImportRelations/Placement Domain Service | Rack Spatial/Dual；Global 按柜分组 | SUPPORTED；不能代表 0U/full-depth/测绘坐标 |
| 型号固有能力与预期组成 | CmdbModelRevision、component/interface/port_templates，绑定后的 Expected | 现有只读 catalog + model binding | Rack expected_components 与模板摘要 | SUPPORTED；不创建 Physical Component 或 observed 端口 |
| 明确规划端点和连接 | CmdbPortRecord/Interface、TP、CmdbConnectionCreate，两端稳定CI | 现有端点/连接领域服务及 CMDBImportRelations | Network/Matrix/Cabling/Trace/Rack Mapping | SUPPORTED；模板或组级数量本身不是端接 |
| 线缆实例及已支持规格 | Cable Asset、CmdbCableRecord：介质、连接器、length_mm 等 | 现有资产、Cable profile、连接领域服务 | 精确成员、Cable Mapping | SUPPORTED；长度区间/采购方案差异仍留草稿，不新增冻结字段 |
| 网络技术/用途和已确认角色 | 现有接口 purpose、受支持角色/来源字段、连接技术 | 现有接口/审核信息领域服务 | Network 已登记范围与角色骨架 | SUPPORTED（仅已支持字段）；不是正式 Fabric/rail/domain 身份 |
| Room/Row/资源占用预留、Feed/PDU 配额、Cable Path、方案成本/BOM | 当前无完整冻结权威对象/固定读取 | 本次新增 Kickoff 草稿和计算服务，不写 CMDB 私有表 | 不要求冻结 Topology 绘制这些草稿 | DRAFT_ONLY；资产/型号中已支持部分仍照常复用 |
| 0U、实测坐标、正式配电端接、完整 Fabric/NVL72 内部域 | 沿 Rack Consumption Contract §12 G02–G09 的具体缺项 | 当前没有完整通用写入/消费链 | 对应精确功能 | CONTRACT_GAP；按字段评估，不能把整个 NVL72 一律视为不支持 |

## 0.3 已有能力、开发依赖与真实阻塞

本节为开发前核对留档；本次前四项实现状态以§0.5及HANDOFF置顶交接为准，不重新执行此处的历史待办。

- **可复用：** 项目模式互斥（迁移53/API1.2）、项目路由/RBAC、XLSX/CSV提取与对象存储、后台任务、型号/模板/固定 Revision、CMDB事务写入和Planning Topology。当前激活官方 Knowledge Pack 含32个来源；存在资料不等于已具备结构化 Reference Model/Pattern。
- **本任务需先补的 Kickoff 合同：** 输入草稿、输入版本、生成任务、Proposal、候选方案、局部重算与选定方案提交，目前正式 OpenAPI 未定义交互式操作。按 API Governance 在原 Kickoff OpenAPI 中新增真实页面/任务需要的操作并生成客户端；不是修改被冻结的 CMDB/Topology 模型。
- **共用入库适配是闭环阻塞：** `kickoff/service.go:scope` 当前会对 import.create/review.approve 写请求声明 source_import；`review.go`/`commit.go` 绑定 import_job、chunk、source_document，证据表存在文件外键。须让真实交互式输入快照/计算结果具备服务端签发、可追溯的证据来源，再复用核查/批量入库域逻辑；不得假造 Excel 文件、伪造 Evidence ID 或删除项目互斥。
- **AI 任务适配是 AI 方案生成阻塞：** `skill/runner.go` 的任务白名单、提取输出 Schema 和文件上下文，及 `platform/aigateway/gateway.go` 的 ImportJob 绑定都尚不支持本任务。增加 typed Proposal、项目规划上下文、任务路由及固定 Pack；复用现有 Gateway/Runner，不复制第二个 Agent。
- **Reference/Pattern 初始规则是确定性网络生成阻塞：** 当前未发现已实现的结构化 Reference Model/Engineering Pattern。需在本任务中提供有限、版本化且有官方适用性来源的规则数据（规模单位、角色、端点需求、连接方式），不把检索到的自由文本直接作为执行规则，也不建立通用模板管理产品。手动降级选择的对象来自这同一集合。
- **Catalog 精确能力是局部精确计算依赖：** 现有已发布服务器 U 高与部分最大功率、交换机典型功率、线缆5/10/15/20/30m和模块事实可读；PSU馈电分配、全部设备典型/最大功率、完整端口—光模块兼容矩阵并未因此齐备。只读属性要按实际字段/已发布扩展Schema适配，不能重定义型号。缺失只标记相关设备组/计算项；若必须完整通过该精确验收，则需独立型号资料补齐任务，本任务不改目录。
- **正式 Release 是最终发布阻塞：** 当前 Kickoff OpenAPI 有 Release 契约，但 Service.Register 未注册发布/Release读取路由；CMDB TopologyRelease callback 未在启动处装配（缺失时报503）。本任务若以 Review/Commit/Release 完整闭环验收，须实现既有发布契约和 reader/receipt 接线。准备态固定 Revision 绘图可以继续，不应因此阻塞输入和优化开发；不扩展 Fabric/Provision 业务。

以上均来自当前代码/机器契约核对及只读目录查询，非全链路实测通过。尚未运行优化器、调用 AI 或写入工程数据。

## 0.4 验收澄清

- 第6片的四类导出明确为：机房资源、设备与落位、规划连接、线缆采购汇总；每项引用所选方案/输入版本，未知或估算按实际精度导出。
- 1k/10k/20k 是批量计算与分页/写入规模验收，不要求64/128台在每个场景都物理产生20k根线；性能数据集必须满足端口容量/连接模式，基准数据与真实项目证据分开。
- 路径计算按路径策略与兼容约束缓存同源/同柜对路径，不对每根线缆重复扫描整项目；单条线缆的柜内段和余量再单独计算。局部变更只失效实际依赖的结果。
- 六片为同一完整交付的工程实现顺序，用户仍只经历三个阶段，不新增六步操作向导。


## 0.5 前四项后端依赖实现基线（2026-11-14）

用户随后授权先处理§0.3的前四项开发依赖，不启动完整三阶段前端或联合优化器。

- Kickoff HTTP **1.3.0**：在原`contracts/openapi/kickoff.yaml`中新增`GET /kickoff/interactive/patterns`、`POST /kickoff/interactive/plans`、`GET /kickoff/interactive/plans/{planId}`及其`POST /proposal`、`POST /candidates`。新页面后续使用已生成Go/TypeScript契约；不创建另一套CMDB接口。
- 迁移**00054**：真实JSON输入/计算输出快照复用对象存储和SourceDocument（`source_kind=planning_snapshot`、扫描`not_applicable`，不是假造扫描成功）；不可变输入、Proposal版本、正式Release及内部消费回执均由Kickoff拥有。旧记录默认`source_import`/`file`。资料导入列表保留资料模式，新计划按稳定plan/import ID读取。
- `interactive.go`将有明确来源的确定性输出按200条批次COPY为候选，复用原Resolver、型号富化、核查/采用和入库；共享命令按持久Import origin选择模式，不开放原资料解析入口给交互式。原文件入库仍要求scan_passed；JSON快照只在交互式项目与来源匹配时可作为证据。
- `skill/planning.go`增加`Propose`任务，复用Runner/Gateway、固定Knowledge Pack、按平台检索及精确已有Model Revision。输出只含结构化建议与已签发证据引用；本地Schema/参考适用性/网络意图校验后保存版本。手动选择使用同一Reference/Pattern集合，不调用模型；正式事实仍需原核查与入库。
- 有限规则初始版本`2026-11-14.1`：5个官方来源参考入口、6类模式（RoCE/IB rail leaf-spine、双平面Ethernet、OOB/Storage fanout、NVLink内部域边界）。设备数/端点/端口容量作为确定性计算输入，不使用GPU名称推导规格。只接受已支持的参考组合；不冒充所有厂商/规模/网络组合均已认证。NVLink内部域仍要求明确模板，缺失按原冻结缺项记录。
- 正式Topology Release发布/读取/状态/回执列表已实现；精确绑定readiness、scenario、CMDB Revision、成员hash与警告确认。启动处装配`TopologyRelease` reader。读准备态不新增Release门禁；正式读取不fallback latest。内部receipt服务核对真实消费版本并幂等追加；不开放浏览器伪造回执，不把单个页面查询自动宣称完整工程验收。当前无远程推送消费者，RetryDelivery明确unavailable；Fabric/Provision业务及其发布生产者不在本次范围。
- 已验证：独立空库迁移54；交互式快照→候选→确认→共用CMDB入库→Revision→正式Release→Topology context；跨项目读取、错误版本和幂等回执；原资料Review/Commit及模式互斥回归。两种AI协议通过本地Provider仿真；外部模型的实际方案质量未在本轮验收。20k端点模式展开有确定性单元验证，不等于完整联合优化器或万级生产SLO验收。
- **仍属于后续任务：** 完整三阶段UI、资源文件导入交互、联合落位/电力/路径/SKU优化器、方案比较与局部重算、正式工作表导出，以及原列出的第5项Catalog精确资料补齐。本次未改冻结的CMDB/Topology契约、事实模型或现有页面。


## 0.6 第5项Catalog精确资料补充基线（2026-11-14）

用户另行授权补充目录资料；本节更新§0.3/§0.5的第5项状态，不扩大交互式产品范围。当前环境已按CMDB治理发布27个配置Revision，明细及全部稳定ID在`keel-v2-master-spec/04-cmdb/catalog-seed/planning-model-publication.json`，输入为同目录`planning-model-enrichment.json`及`planning-model-extensions.json`。8个原配置的新Revision、19个新配置、549条已审核字段来源；原Revision/现有资产绑定不变。后续规划读取用户选择的精确已发布Revision，不自动重绑项目。

- 系统/PSU：DGX H100/H200/B200/B300电源数量/冗余、支持的网络端口能力；SN5610条件化典型功率；DGX GB200/GB300约120kW参考配置、电源架/PSU平面Expected数量；Enterprise GB300 RA142kW独立配置。严禁跨变体拼接规格、把typical/approximate当maximum或把Expected当Physical。
- 现场资源辅助：精确Eaton SR48UBDP/SR52UBDP机柜、PDUMH32HV/PDUMV32HV PDU、9PX3000IRT2U UPS。新增5种Cat6长度、3种200G AOC、4种有固件验证范围的DAC配置及B3240独立OPN；NS400兼容范围补充。通用48/52U原模板仍仅容量。分支线缆型号记录采购结构，不生成三端CMDB Cable；0U型号不伪造1U落位。
- 字段消费：固有尺寸/最大功率仍读`specification`及`infrastructure`；`extension_schema_id`指向受控Schema **Keel reviewed model planning facts 1.0.0**。`power_supply_count`、`redundancy_required_supply_count`、`redundancy_spare_supply_count`、`power_supply_rated_output_w`、`power_shelf_count/power_shelf_supply_count/power_shelf_rated_output_w`用于来源明确的模板能力；`power_profiles[{condition,power_w,basis}]`保留条件与口径；`outlet_counts`按Connector计数；`qualified_compatibility`必须连同software_context和restriction解释。已有`ImportModelTemplates`可读取整个精确Revision，无需增加并行API。
- 仍未知：B300 PSU3.2/3.3kW官方冲突（`power_supply_rating_status=conflicting`，不填单PSU额定功率）、不明FRU、未公布typical、H100/H200精确存储网卡笼口、机柜净深冲突、NVL72外形及未被文档覆盖的兼容组合。现场Feed/相位/已有负载/预留/供电拓扑与Cable Path仍是项目输入；不得用目录输出容量代替。此轮不宣称全部型号/兼容矩阵完备。
- 重放：仅需先应用同目录`planning-manufacturer-seed.sql`的Eaton参考身份（当前厂商HTTP只读），再以原发布脚本的`--configurations`、`--extensions`、`--publication`指定上述文件；授权session文件须0600且不得提交。型号/Revision/审核/发布走现有API，不手工覆盖已发布数据。无数据库Schema、API或客户端变更。


## 0.7 当前开发检查点：端接规划待修，未正式交付（2026-11-14）

用户最新要求“端接规划有严重bug，先收口”。当前三阶段页面、planning后台任务/版本/结果/导出及共享候选适配是工作区中的未交付代码；停止继续扩展和新部署，具体状态与可恢复ID见根`HANDOFF.md`置顶记录。不得把构建/单测通过、历史QA生成数量或中间截图当作规划正确/端到端交付。

优先待修：端口占用时静默计为成功；真实网络分组和Pattern下联/上联需求；电气笼口、光模块、光纤以及Breakout采购单元的区分；完整采购数量口径。长度正确顺序为端口兼容规格→结合设备U位/柜体几何/出线位置和跨柜路径的规划估算→标准长度SKU→数量；不是凭空计算实际长度，也不是忽略空间只匹配SKU。用户已要求先停止继续长度优化，先收口上述逻辑问题。

原§0.5/§0.6中已验收基础能力及发布目录不变；当前工作区Kickoff1.4.0和迁移55–57属于未交付开发，不改冻结CMDB/Topology模型和API。开发库已55/56，57仅独立测试库通过，恢复部署必须同时考虑最新候选lineage读写。三阶段业务尚未完成最终采用入库/发布及浏览器验收。


## 0.8 机房空间输入整改基线（2026-11-14）

**2026-11-15用户收口：平面预览仅为只读尺寸画布，保留平移、缩放和适配；不提供画布点击编辑、拖动改布局或点击翻转排朝向。排列及例外修改继续使用原输入表单。未知几何仅示意，不编造尺寸。**

用户明确：先理解机房空间，再整改输入，不允许把主交互变成逐柜填写表格。本轮对应§3.1、§5.2、§5.6，仅交付机房空间资源输入，不验收端接规划。

- 机房→整排排列/朝向→机柜占地→柜内U位为不同层次。选择已有机柜型号，输入整排数量、柜间净距和适用通道净宽，批量生成规划资源与本地平面预览；按需输入房间边界/初始预留、走线方式/高度/跨排位置。支持不等长排、整排翻转、资源文件导入；单柜差异在例外编辑，不作为默认逐行流程。
- 柜间净距与柜体宽度分别计入；正面对正面是冷通道、背面对背面是热通道、同向排间用维护通道参数。柜体宽深/U高从精确Model Revision读取，不要求重复填写。尺寸/间距未知时仅示意，零与未知不同；没有完整房间边界不能给出房间可容纳结论。
- 新增空柜规划使用型号容量表达规划资源；整理已有机柜保留稳定身份、已绑定型号、可用U/占用预留/Feed电力，不将规格替代实际可用资源。用户填写的间距和推导位置仍是项目Planning，不能自动升级为测绘或实际CMDB位置。
- 在原Kickoff OpenAPI1.4.1定义`RoomLayoutSpecification`与实际使用的预览operation，保存于原输入版本/S3快照；不新建CMDB位置模型或修改冻结Topology坐标契约。走线条件录入不等于已实现合格桥架路径、准确端接或采购BOM。端接问题仍沿§0.7待修。
- 实际API/浏览器验收及QA数据见HANDOFF置顶与`docs/qa/kickoff-interactive/room-layout/`；本轮未生成连接、未写CMDB、未发布Release。


## 0.9 机房资源来源与操作语义（2026-11-14）

“新建机房布局”是默认主流程。文件与粘贴属于同一种“导入机房资料”的输入媒介，共用原列映射；“复用项目机柜”是读取当前授权项目的已登记资源，必须带回稳定CI、精确型号、授权登记占用和已有位置，不能仅复制名称/ID，不等于从型号库新建资产。

复用按稳定CI补齐，保留项目已确认型号、可用U、电力和预留。明确选择登记余量规划时，可按型号U容量扣减登记占用并标为`registered_capacity_projection`，不当现场可用证明；不以额定功率替代现场容量。文件重复导入更新相同草稿键/稳定CI，不重复追加。上述均在Kickoff草稿中完成，不扩大冻结CMDB/Topology事实模型。机器契约Kickoff1.4.2及验收见HANDOFF置顶；端接/BOM仍待后续整改。


## 0.10 生成缺项与空间—线缆链路整改（2026-11-15）

当前用户授权恢复端接规划整改，目标是完整传递本阶段已知输入，而不是只改平面预览。以下接续§0.7–0.9；本节的实现/实测范围以HANDOFF及本轮QA记录为准，不把目录缺数据或冻结契约缺项说成已补齐。

| 核查项 | 原缺口与本轮处理 | 消费与边界 |
| --- | --- | --- |
| Skill上下文 | 整份型号模板及重复输入触发AI_CONTEXT_LIMIT；改为设备组/网络意图、按能力聚合且保留准确数量的型号摘要、位置数量摘要。完整模板仍在Go及固定输入快照中 | 不扩大模型窗口，不让模型计算U位/数值/端接 |
| Skill引用 | 模型可返回空或无效知识UUID；运行时Schema将可用Knowledge Evidence ID列为非空候选集合 | 只引用本次固定Pack的已批准检索片段；不放行伪造引用 |
| 网络展开 | 占用失败被误算成功、固定半数端口及无差别填满上联；改为成功配对后计数、以有效下联需求计算1:1规划上联容量，空闲端口不自动接线 | 这是有限Pattern的规划策略，不声称官方端口配置、实际吞吐或物理绑定 |
| 范围与端点 | 同义角色、独立network_group、协议及明确管理模板统一处理；交换机已登记管理端点也能参与OOB | 管理能力未登记只报对应缺口，不按名称造口；in-band host不当BMC |
| 空间驱动长度 | 复用BuildRoom的准确型号占地、柜间距、通道、排布/朝向；明确跨排位置及桥架高度/地板深度进入正交规划路径；结合设备U区间、柜内段和服务余量 | 有显式路径图时优先使用；按介质约束求路径。不是柜中心直线或现场实测，不清楚跨排路径则保留未知 |
| 结果完整性 | Resource保留rack_layout和room_layout_id；Site/Room/Row及规划XY/朝向进入审核来源元数据；PDU资源生成明确资产候选而非仅隐藏插口计数 | PDU没有准确U位就不伪造正U落位；Feed容量/出口数量仍是输入，不虚构配电端接 |
| 采购 | 区分已选Cable SKU、未匹配连接需求及光连接备选的两端模块需求；数量和候选保留，原生800G不拿2×400G顶替 | 模块需求不是已选实物，不叠加成线缆数量；未知路径不自动选唯一短线。目录缺规格不阻断正确端接 |
| 方案与重算 | 去重同时考虑线缆结果，不因落位相同丢掉不同SKU方案；重算必须匹配算法/Proposal版本，异常表同步结果 | 不恢复旧算法的错误端接；保持输入、型号、知识版本固定 |
| 入库 | 修复模板kind=physical被当成连接technology的错误；新端口使用有限Pattern明确的规划技术；已有同类planned通用端口通过原period writer修正为unknown | 保持稳定ID、原历史和来源，不改observed，不改冻结Schema/数据库约束。原批次幂等恢复，不重复创建已入库资产 |
| 导出与页面 | 四类工作表引用实际生成记录；资源含相对空间，采购含数量口径、规格与缺项；结果页同步显示 | 沿用现有三阶段流程和共享UI，尺寸画布仍只读 |

### 冻结Topology消费映射与仍然真实存在的缺项

- **可正式消费：** 项目资产CI/精确Model Revision、Expected模板、正U和已知面的Placement、明确规划端口、双端Connection/Cable及证据；均沿CMDB领域服务写planned，再按固定Revision消费。空间尺寸中型号几何与实例U位是冻结Rack契约已有的可用部分。
- **规划上下文可复用但不冒充正式坐标：** `rack_layout`、RoomLayout、规划相对XY/朝向、通道及走线条件保留在输入/结果快照、结果API/导出与`reviewed_import.engineering`的明确planning字段中。它们已驱动本次路径估算；不是新建的CMDB位置树或测绘frame。
- **冻结契约原有缺项：** Rack Consumption Contract §12 G04/G14的正式坐标frame/空间wire边界、G03/G08/G09中的0U/完整配电/内部域等仍沿原登记；本任务不私自升级冻结CMDB/Topology。机柜型号几何、U位、有效规划连接不被这些精确能力缺项阻断。
- **本次目录数据缺项（不是代码门禁）：** 当前DGX B300/SN5610组合所需的原生800G模块/光纤完整兼容组合、部分超过现有最长Cat6标准长度的连接、SN5610管理端口模板、交换机maximum功率，以及B300型号端口能力与所检索参考片段的差异。保留具体规格需求/知识警告，不能将2×400G当原生800G、typical当maximum，也不篡改型号库。
- 线缆区间只是给现有标准SKU筛选提供上下界；缺完整现场路由/弯曲半径/面板锚点不宣称施工保证。真实Room3D、NVL72内部域和Fabric/Provision实际发现不计为本轮已完成。

---

# 1. 要实现的产品

在现有 Kickoff 中新增“交互式工程开局”。它与已有文件导入方式互补：

- 文件导入：工程师已有工程文件，Keel 解析文件并形成数据候选。
- 交互式开局：工程师集中提供项目事实和现场资源资料，Keel 生成工程规划，工程师集中核查后入库。

本功能只产出 **Planning 规划**。规划可以包含推荐方案、设备分配、网络连接计划、估算线缆和待现场确认项；不生成最终交换机配置文件，不执行 ZTP，不代表现场已经安装或验证。

## 1.1 固定三个阶段

| 阶段 | 人工操作 | 系统工作 |
|---|---|---|
| 1. 工程信息集中录入 | 导入机房/机柜资源；录入设备组、数量、网络目标和已知约束 | 解析导入资料，形成项目输入草稿 |
| 2. 型号匹配与规划生成 | 不逐项补录；等待生成 | 只读消费现有型号库；AI 形成架构建议；代码计算设备部署、供电、网络和线缆候选 |
| 3. 人工集中核查 | 比较候选方案、调整例外、确认后提交 | 展示方案指标、差异、假设和证据；局部重算 |

阶段一必须一次性收集本项目已知输入。阶段二不穿插人工补表。阶段三不要求重新录入已提交的信息。

# 2. 严格复用既有能力

1. 型号库已完成。本功能只调用现有型号查询/匹配/详情接口，读取已有服务器、交换机、机柜、PDU、线缆、光模块等型号数据。不得重新定义型号字段、型号模板、功耗字段、端口字段或兼容性字段；不得修改型号库；不得让用户重复填写型号固有属性。
2. 复用现有 Knowledge Pack、AI Gateway、EngineeringSkillRunner。
3. 复用现有 Kickoff Review/Commit/Release。
4. 复用现有 CMDB Domain Services 和 Rack/Topology 视图。
5. 严格遵循 V2.1.8 已冻结的数据契约和 Topology 消费契约。新增结果必须映射到冻结契约允许的对象、字段、关系和事实状态。
6. 不允许为本功能修改冻结契约。契约不支持的现场资源或 NVL72 关系，只能留在 Kickoff 草稿/计算上下文，记录 Contract Gap，不能写入正式 CMDB/Topology。
7. GB200/GB300 NVL72 如果现有契约不能表达 Rack Scale、Tray、内部 NVLink 等关系，保留可表达部分并记录 `NVL72 Contract Gap`，留待后续独立契约升级。不得影响 H100/H200/B200/B300 的现有契约实现。

# 3. 阶段一：一次性工程输入

## 3.1 先导入机房资源，再录入设备需求

这两个部分属于同一人工输入阶段，但必须按顺序呈现。没有机房资源模型，系统不能声称能计算最佳落位。

### A. 机房/机柜资源资料

支持 XLSX、CSV、复制粘贴和现有 CMDB 选择。允许多个 Sheet，导入时做列映射，不要求工程师按唯一模板重做资料。

至少需要以下项目现场信息：

| 数据集 | 导入内容 | 用途 |
|---|---|---|
| 机房位置 | Site、Room、Row、Rack 编号 | 建立机柜层级和相对位置 |
| 机柜排列 | Row 顺序、柜间距或坐标 | 计算机柜之间的相对路径 |
| U 位资源 | Rack、已占用 U、可用 U、预留 U 区间 | 计算设备能否放入 |
| 电力资源 | Rack、供电 Feed/回路、可分配容量、已有负载/预留 | 计算设备功率分配 |
| PDU 资源 | PDU 与 Rack/Feed 的对应关系、可用插口/容量资料（现场有则导入） | 检查电源接入可行性 |
| 线缆路径 | 顶部桥架/地板下/侧边线槽、路径段及长度、Rack 入口/出口 | 计算线缆路径和长度 |
| 现场限制 | 禁放区域、指定设备位置、保留扩容空间等 | 作为布局约束 |

机柜型号的高度、宽度、深度等固有属性从现有型号库读取。不得要求用户重复填写型号库已有信息。现场导入只描述本项目的可用资源、占用、预留、位置和变化。

机房资源提供同卡片的「手动填写」和「施工图识别」。施工图入口上传 CAD 导出的矢量 PDF，后台任务从工程开局任务记录恢复。施工图识别完成后直接展示机柜画布。按需定位柜号或电力标注，图纸缺少比例时可选点并确认标注距离。当前草稿只采用一种机房资源来源。应用时保留逐柜原图位置、局部坐标与比例依据，未校准时画布标为示意。

机房图纸 Skill 先读取图签、图号和修订，再关联设备编号、图例、引线端点与表项。设备编号按原文精确匹配。表项保留列名、单位和同一行的设备编号。图例用于确认符号类型，引线用于确认标注的目标。当前文件只提供引用文字时保留图号供核对。Go 负责机柜尺寸和净距计算，AI Gateway 复用交互式规划路由辅助解释有证据的歧义。证据保留原文及页内坐标。

图签标明 MVAC、HVAC 或通风空调平面时，提取机柜空间、冷热通道和围护几何。将可追溯的通道标注和实际矢量轮廓绑定。相邻机柜正面朝向已知冷通道，背面朝向已知热通道。只有两侧方向一致支持的开放间距才可推导成冷或热通道。原图方向用于核对画布，机柜排的局部方向用于规划。设备自身安装面继续沿既有型号和安装约束。 [美国能源部 FEMP 数据中心设计指南](https://www.energy.gov/sites/default/files/2024-07/best-practice-guide-data-center-design_0.pdf)

施工图识别结果只在有明确机柜可用上限且能关联具体柜号或适用机房时补充机柜供电。缺少有效供电证据时，画布展示柜位、尺寸和排布，并提供按整个区域或单柜填写供电的入口。手动录入的功率随柜位一起应用，也可在应用后单独修改。暖通、设备额定容量和设计负载仅用于原图识别过程。

### B. 设备需求表

按设备组录入，不逐台录入：

| 设备组 | 设备类别 | 型号描述/已有型号引用 | 数量 | 用途 | 已有/待采购 |
|---|---|---|---:|---|---|
| COMPUTE-A | GPU Server | H100/H200/B200/B300 对应整机 | 64 | Training | 待采购 |
| STORAGE-A | Storage | 现有型号或描述 | 4 | Storage | 已有/待采购 |
| LEAF-A | Switch | 现有型号或描述 | 8 | Compute | 已有 |
| OOB-A | Switch | 现有型号或描述 | 4 | OOB | 待采购 |

NVL72 按整柜数量录入，不要求用户逐个录入内部 Tray。

### C. 网络目标

用户填写业务意图，而不是先选专业拓扑：
- 网络技术偏好：IB / RoCE Ethernet / Ethernet / 由 Keel 推荐；
- 工作负载：训练/推理/混合；
- 是否需要独立存储网络、客户上联、OOB；
- 已有交换机型号/数量；
- 是否有扩容目标、冗余要求、客户特殊限制。

不要要求用户填写 Leaf 数、Spine 数、Rail 数、每台 NIC 端口数、PFC/ECN/ASN/VLAN 等后续配置参数。

### D. 设备位置限制

只输入工程师已经知道的约束：
- 某设备组必须位于指定 Rack/Row；
- 某些设备必须同柜或分柜；
- 某些 Rack 禁止高功率设备；
- 某些 U 区间预留；
- 某些设备需要靠近特定网络设备；
- 扩容预留要求。

不要求用户逐台指定 Rack/U。设备组的具体落位由阶段二计算。

## 3.2 阶段一的输入结果

阶段一结束时，系统应能展示：
- 已导入的 Rack/Row 数量；
- 每个 Rack 的总 U、已占用 U、可用 U、预留 U；
- 每个 Rack 的可用电力资源摘要；
- PDU/Feed 资料覆盖情况；
- Cable Path 覆盖情况；
- 设备组和数量；
- 网络目标和特殊限制。

阶段一只检查导入结构、引用、数量一致性和明显冲突。不要在此阶段做最终型号匹配和布局优化。

---

# 4. 阶段二：型号匹配、AI 方案形成、确定性优化

阶段二由三个互相配合但职责清晰的部分组成：

1. 现有型号库匹配：取得设备真实能力。
2. AI 工程方案建模：选择适用参考模型并组合有限工程模式。
3. 确定性优化器：计算设备落位、交换机位置、路径和线缆规格候选。

## 4.1 有限建模方法：四层组合

不要为 GPU × NIC × Switch × Rack × Network 的排列组合建立数万套模板。

采用：

- **Reference Model：** NVIDIA 官方平台/架构参考模型，描述适用平台、规模单元、网络平面和参考连接关系。
- **Engineering Pattern：** 有限的可复用连接模式，如 Rail-optimized Leaf-Spine、Dual-plane Leaf-Spine、North-South、Storage、OOB、NVLink 内部域。
- **现有设备型号能力：** 只读消费当前型号库，不在本功能定义型号结构。
- **Project Parameters：** 本项目的设备组、数量、网络目标、机房资源和约束。

项目方案由这四类组合生成，不为每个组合新建模板。

## 4.2 AI Provider 的明确职责

在现有 EngineeringSkillRunner 中增加任务类型 `interactive_engineering_plan`，复用现有 AI Gateway 和 Knowledge Pack。

AI 输入：
- 阶段一项目输入摘要；
- 现有型号库匹配结果的摘要；
- NVIDIA 官方知识检索结果；
- 已审核 Reference Model 和 Engineering Pattern；
- 现有交换机能力摘要；
- 项目网络目标和现场限制。

AI 输出结构化 Proposal：
- 推荐 Reference Model；
- 选用的 Engineering Pattern；
- 网络平面；
- 节点分组/Scalable Unit；
- 交换机角色和规模方案；
- 连接模式；
- 设备分组与机柜邻近性建议；
- 方案假设、风险、备选方案和证据。

AI 负责理解、选择、组合和解释，不负责 U 位计算、电力计算、最短路径、线缆长度数值或线缆 SKU 最终选择。AI 不直接写 CMDB，不生成最终 NOS 配置。

AI Provider 不可用时，工程师仍可手动选择已存在的 Reference Model/Pattern，确定性计算继续工作。

---

# 5. 核心算法：机柜、设备、电力、网络和线缆联合规划

这是本功能的主要开发内容。必须按下列算法分解实现，不能用“AI 推荐最佳方案”替代。

## 5.1 优化输入

优化器只接收已经准备好的结构化输入：

- Rack Resource：每个 Rack 的可用 U 区间、现场位置/Row、可用 Feed/电力容量、PDU 资源（有数据时）、可用 Cable Path。
- Device Demand：设备组、数量、设备组约束。
- Catalog Result：现有型号库返回的设备尺寸、U 高、功率、PSU、端口/网络能力、线缆/光模块兼容性等已有属性。
- Network Plan：AI Proposal 经系统结构化及确定性校验后的候选网络平面、设备组连接模式、交换机角色、端点需求；用户确认集中在阶段三。
- Project Constraints：固定位置、同柜/分柜、预留空间、冗余、扩容目标。
- Cable Catalog：现有线缆/光模块型号和标准长度选项。

任何字段均不得在优化器内部重新定义成型号库字段。优化器消费现有查询结果和项目输入。

## 5.2 优化目标与优先级

采用词典序优化，不把所有目标混成一个不可解释的总分。

**Level 0：可行性**
- 设备必须放入有足够可用 U 的 Rack；
- 不得占用预留/已占用 U；
- 设备安装面和位置约束必须满足；
- 已知电力容量不得超限；
- 已知 Feed A/B 冗余约束必须满足；
- 用户指定的同柜/分柜/固定位置必须满足。

**Level 1：网络结构合理**
- Compute 设备尽量靠近其所属 Leaf；
- 同一计算组/同一网络分组尽量减少跨 Row；
- Leaf 到 Spine 的路径尽量短；
- 双平面设备分配到不同网络故障域（仅当方案要求且资源数据能表达时）。

**Level 2：线缆成本**
- 减少所有线缆路径总长度；
- 减少过长线缆产生的余量；
- 减少标准长度 SKU 种类；
- 优先使用现有型号库中兼容的标准长度线缆；
- 在长度和 SKU 种类之间提供可比较方案。

**Level 3：资源均衡和扩展**
- 平衡 Rack 的 U 利用率；
- 平衡 Rack/Feed 的规划功率；
- 保留用户要求的扩容空间；
- 减少未来扩容时需要移动的设备。

输出不得声称数学全局最优。称为“推荐方案/优化候选”，并显示算法目标和数据覆盖范围。

## 5.3 算法分解：先分配设备组，再排 U 位

不允许直接对数千台设备做全排列搜索。

### Step A：构建设备组需求

对每个设备组计算：
- 总设备数；
- 每台设备 U 高（从现有型号库读取）；
- 每台设备规划功率（从现有型号库读取，使用项目选定的功率口径）；
- 每台设备需要的 Feed/PSU 关系（来自现有型号能力和项目供电要求）；
- 网络连接角色和端点数量（来自 Network Plan）；
- 固定 Rack/同柜/分柜约束。

### Step B：计算每个 Rack 的可用容量

每个 Rack 形成：
- 可用 U 区间集合；
- 可用 U 总量；
- 可用功率/Feed 容量；
- 可用 PDU 资源（数据存在时）；
- 所在 Row 和路径图节点；
- 固定设备和预留区域。

U 容量必须按区间计算，不能只用 `总 U - 设备数量`。例如可用区间为 U1-U8、U15-U30，两个区间不能被当成一个连续 U1-U24。

### Step C：计算设备组到 Rack 的候选分配

对每个设备组 g 和 Rack r，先计算是否可放：
- Rack 是否满足固定位置约束；
- 是否存在足够连续 U 区间；
- Rack 剩余规划功率是否足够；
- Feed/冗余要求是否可满足；
- 是否违反设备组同柜/分柜约束。

不可行的 `(g,r)` 组合直接排除。

对可行组合计算一个可解释的增量成本：
- 设备组到关联 Leaf/网络汇聚位置的路径成本；
- Rack 当前 U 利用率惩罚；
- Rack/Feed 功率利用率惩罚；
- 跨 Row 惩罚；
- 破坏扩容预留的惩罚。

### Step D：分配数量（整数分配）

定义 `x[g,r]` 为设备组 g 放入 Rack r 的设备数量。

必须满足：
- `Σ_r x[g,r] = demand[g]`；
- `x[g,r]` 为非负整数；
- 每个 Rack 的 U 占用不超过可用连续区间容量；
- 每个 Rack/Feed 的功率不超过可用容量；
- 固定位置、同柜/分柜规则满足。

实现方式：
1. 先按设备组优先级排序：固定位置组、交换机组、高功率组、高连接密度计算组、普通设备组。
2. 对每组计算所有可行 Rack 的增量成本。
3. 采用最小增量成本优先分配；每次放入一个批量数量，数量取该 Rack 当前 U/电力/约束允许的最大值或用户指定分配单位。
4. 分配完成后执行全局修复：尝试在 Rack 之间移动一个设备组批次，降低总成本且不破坏硬约束。
5. 执行局部交换：交换两个 Rack 中同类设备组的分配数量，若目标更优则接受。
6. 固定迭代上限和确定性排序，保证同样输入产生同样结果。

对于允许拆分的设备组可分配到多个 Rack；用户明确要求整组同柜时，`x[g,r]` 只能在一个 Rack 非零。若所有 Rack 均无法容纳，输出缺口，不得超配。

### Step E：具体 U 位排布

设备组分配到 Rack 后，再进行 U 位排布：
1. 先保留用户明确输入的 U Start。
2. 按设备 U 高从大到小排序。
3. 依据设备角色和项目策略决定安装面/区域；交换机优先放在有利于网络布线且不违反现场限制的位置。
4. 对每台设备执行 Best-Fit Decreasing：选择能容纳设备的可用 U 区间，使剩余碎片最小。
5. 不能连续放置时尝试同 Rack 的其他区间。
6. 仍失败时返回该 Rack 的空间缺口，回到组级分配修复，不允许越过预留 U。

此算法的目标是生成可解释的高质量初始布局，不声称求得数学上的全局最优。

## 5.4 交换机位置与网络邻近性

网络方案形成后，已知设备组之间的连接数量。将设备组视为网络连接图的节点，将连接数量/带宽需求作为边权。

对每个候选 Rack 分配：
- 计算 Compute Group 到 Leaf Group 的路径成本；
- 计算 Leaf Group 到 Spine Group 的路径成本；
- 同一网络分组优先邻近；
- 对跨 Row/跨区域连接设置额外成本；
- 对双平面设置不同故障域位置约束（如果项目机房数据支持）。

交换机位置不能先于网络结构随意决定。正确顺序是：
`网络连接模式 → 交换机角色和数量需求 → 交换机候选 Rack → 计算节点 Rack 分配 → 联合局部调整`

对 Leaf 位置先生成候选 Rack，再和服务器组分配一起做局部交换，比较连接成本变化。Spine 优先放在满足上联路径和资源条件的网络汇聚区域。没有机房坐标/路径资料时，只能按 Row/相邻关系优化，不得声称几何最短。

## 5.5 电力约束计算

电力计算使用：
- 设备功率能力：现有型号库返回；
- Rack/Feed 可用容量：阶段一现场资料；
- 设备 PSU/供电冗余能力：现有型号库返回；
- 项目功率口径：工程师选择典型/设计/最大值或项目规则。

每个 Rack 的规划负载：
`RackLoad = Σ(该 Rack 设备规划功率)`

每个 Feed 的规划负载按设备 PSU 分配关系分别计算，不能将 A/B 两路容量直接相加当成单路可用容量。

若要求 A/B 双路冗余，执行 N-1 检查：
- 正常状态下 A、B Feed 均不超限；
- 假设 A 路不可用时，项目要求由 B 路承载的负载不超过 B 的允许容量；
- 假设 B 路不可用时，反向检查。

若现场只提供 Rack 总功率、不提供 Feed/PDU 结构，则只做 Rack 总功率估算，不声称完成 A/B 冗余规划。

## 5.6 线缆路径计算

### 输入
- 已生成的规划连接关系；
- 每个 Rack 的 Row/坐标/顺序；
- 导入的 Cable Path 图；
- Rack 入口/出口位置；
- 端点设备位置/U 位（已有规划结果）；
- 服务余量规则。

### 路径图
将导入的桥架/地板/线槽建成加权图：
- Vertex：Rack Entry/Exit、路径交点、桥架节点；
- Edge：实际 Path Segment；
- Edge Weight：路径段长度；
- Edge Metadata：路径类型、允许介质/容量限制（有资料时）。

每条连接的路径：
1. 起点端口到起点 Rack Exit；
2. 在 Cable Path 图上计算到终点 Rack Entry 的最短可行路径；
3. 终点 Rack Entry 到终点端口；
4. 加上项目服务余量。

使用 Dijkstra；当路径边权非负且图规模较大时可用 A*，但必须保证启发函数不高估。多个线缆共享路径段，不重复创建物理路径。

没有完整路径图时：
- 同柜连接：按机柜内部路径规则给估算区间；
- 同 Row：按柜间距和公共路径类型给估算区间；
- 跨 Row：若无跨排路径资料，标记待现场确认；
- 不得用 Rack 中心点直线距离冒充实际线缆长度。

施工图确认后的隔断和封闭通道随柜位一同进入规划输入。正交估算使用校准的柜体、相对位置、机柜朝向及所选走线条件。估算线与围护相交且无对应登记路径时保留长度待确认。匹配到明确路径图时按已登记路径估算。

## 5.7 线缆型号和标准长度优化

线缆型号必须从现有型号库查询，禁止 AI 发明 SKU。

对每种连接先形成 Cable Requirement：
- 介质/连接器/速率/Breakout；
- 两端设备和端口能力；
- 规划路径长度或长度区间。

筛选现有 Cable Catalog 中兼容候选。然后做标准长度选择。

若每条连接都有确定需求长度 `d_i`，可选标准长度集合 `L={l1...lk}`，且只能选择 `l_j >= d_i`，则先为每条连接计算最小可用长度：
`l_i = min { l ∈ L | l >= d_i }`

随后统计各 SKU 数量和余量：
`Waste = Σ(l_i - d_i)`

为了兼顾 SKU 种类数，提供两种可比较方案：
- **Length-Minimized：** 每条连接选择最短可用规格，最小化总余量。
- **SKU-Consolidated：** 在允许的最大额外余量范围内，将相近需求合并到更少的标准长度 SKU，降低采购 SKU 种类。

SKU-Consolidated 采用有限候选长度的分组算法：
1. 按 Cable Compatibility Group 分组（介质、连接器、速率、Breakout 不同不能混组）。
2. 将需求长度排序。
3. 枚举现有标准长度作为候选规格。
4. 对每个规格，收集 `d_i <= l_j` 且额外余量不超过项目允许阈值的连接。
5. 计算该规格覆盖的连接数和总余量。
6. 用动态规划/贪心覆盖选择规格集合，目标先最小化 SKU 种类数，再最小化总余量；或者生成 Pareto 候选供用户选择。
7. 每条连接仍然分配到一个实际存在的 Cable Model，不允许只输出抽象长度而无型号引用。

如果 Cable Catalog 没有兼容标准长度，输出“需要新增采购型号/人工确认”，不创建型号记录。

对于长度区间 `d_i ∈ [min_i,max_i]`：
- 推荐规格必须不短于 `max_i` 才能作为保守采购建议；
- 如果用 `min_i` 选择规格，只能标记为低置信估算，不得作为施工保证；
- 允许用户在阶段三选择保守/经济方案。

## 5.8 候选方案生成

至少生成两个有实质差异的方案（若只有一个可行方案则只显示一个）：

**Balanced（默认）**
- 先满足空间/电力硬约束；
- 综合网络路径、Cable 长度、Rack 利用率和扩容预留。

**Cable Optimized**
- 在硬约束满足前提下，优先降低总线缆路径长度和线缆余量；
- 允许略微增加 Rack 数或改变设备组分布，但不得违反用户约束。

可选 **Power Balanced**
- 优先降低 Rack/Feed 负载不均衡；
- 不得增加网络线缆成本超过项目设定的容忍范围。

候选方案展示：
- 使用 Rack 数；
- 每柜 U 利用率；
- 每柜/每 Feed 规划负载；
- 设备组落位；
- 网络路径成本；
- Cable 总数量；
- Cable 总采购长度；
- Cable SKU 种类数；
- 线缆余量；
- 跨 Row/跨区域连接数；
- 未评估/待确认项。

不能声称数学全局最优。显示算法策略和数据覆盖情况。

---

# 6. 阶段三：集中核查和入库

核查工作台按四个主题呈现：
1. 机房资源模型；
2. 型号匹配与 AI 架构方案；
3. 设备/交换机落位和电力分配；
4. 网络连接和线缆 SKU 优化。

正常项按设备组/Rack/网络平面聚合。只有异常或用户主动展开时才显示单台设备/单根线缆。

用户可以：
- 选择 Balanced / Cable Optimized 等方案；
- 修改设备组分配；
- 锁定某些 Rack/位置；
- 修改路径或余量假设；
- 替换现有型号库中的交换机/线缆候选；
- 批量接受同组结果。

修改后只重算受影响部分：
- Rack Resource 改变 → 重算空间、电力、落位、路径和线缆；
- 设备组数量/型号改变 → 重算该组设备、功率、端点和下游规划；
- 网络 Pattern 改变 → 重算网络连接需求、交换机和线缆；
- 交换机型号改变 → 重算交换机容量和相关连接；
- Rack 落位改变 → 重算相关网络路径和线缆长度；
- Cable Path 改变 → 只重算路径、长度和 Cable SKU。

核查完成后，复用现有 Kickoff Review/Commit/Release。正式入库必须严格遵循冻结数据契约和 Topology 消费契约。

---

# 7. 前端交互必须这样实现

## 7.1 阶段一：工程信息集中录入

页面由三个连续区域组成，但仍属于同一阶段：
1. **机房资源导入工作区**：Excel/CSV/粘贴、列映射、Rack/Row/U/电力/路径预览；
2. **设备需求表**：按设备组录入型号描述和数量；
3. **网络意图与现场约束**：少量选择和自然语言约束。

机柜资源必须先导入并建立 Rack Resource Model，再录入设备需求。用户不需要在这里逐台分配设备。

### 机柜资源导入体验
- 以 Excel 导入/复制粘贴为主；
- 支持多 Sheet 和列映射；
- 导入后显示 Room → Row → Rack 资源结构；
- Rack 详情展示 U 可用区间、电力资源和路径接入情况；
- 异常集中显示：重复 Rack、U 越界、占用重叠、Feed 引用缺失、路径断开；
- 导入数据只形成项目开局草稿，未经核查不入库。

### 设备需求表体验
- 设备组为主行；
- 支持 XLSX/CSV/复制粘贴；
- 支持批量复制、填充、排序、筛选、撤销；
- 不要求逐台录入设备；
- 不要求填写型号库已有属性；
- 允许同组设备后续被优化器拆分到多个 Rack。

## 7.2 阶段二：系统生成工作台

显示处理阶段：
- 型号匹配；
- 架构方案形成；
- 设备部署优化；
- 网络连接规划；
- 线缆规划和 SKU 优化。

每一步显示输入来源和生成摘要，不要求用户中途填写表格。

## 7.3 阶段三：方案比较工作台

首屏显示方案比较表，用户先比较指标，再进入具体设备/Rack 视图。
- 方案指标；
- 设备组落位；
- Rack U/电力摘要；
- 网络连接结构；
- Cable SKU 数量分布；
- 待确认项和证据。

机柜视图用于查看和核查，不作为大规模设备主要录入方式。

---

# 8. Skill 与 AI 任务

复用现有 EngineeringSkillRunner，增加 `interactive_engineering_plan` 任务类型。

Skill 负责：
- 理解工程师的自然语言目标；
- 从批准的 NVIDIA Knowledge Pack 中检索适用参考架构；
- 结合平台、规模和已有设备，选择 Reference Model；
- 从有限 Engineering Pattern 中组合方案；
- 解释方案差异；
- 识别用户导入的布局/路径说明中的候选信息；
- 给出推荐和待确认问题。

Skill 不负责：
- 重新定义型号库；
- 计算 U 位；
- 计算电力容量；
- 计算最短路径和线缆长度；
- 发明线缆/交换机型号；
- 直接写 CMDB；
- 生成最终 NOS 配置文件。

AI 输出结构化 Proposal，代码负责确定性计算。AI 不可用时，用户仍可手动选已有 Reference Model/Pattern，优化器继续工作。

---

# 9. 冻结数据契约与 NVL72 边界

本任务不授权修改 V2.1.8 冻结数据契约和 Topology 消费契约。

Codex 开发前必须形成简短映射：
`规划输出 | 冻结对象/字段/关系 | 既有写入入口 | Topology 消费位置 | 状态`

状态：
- `SUPPORTED`：契约与消费者均支持；
- `DRAFT_ONLY`：只保留 Kickoff 草稿/优化上下文；
- `CONTRACT_GAP`：留待未来独立契约评审。

Rack Power/Feed/PDU/Cable Path 等现场输入，如果冻结契约没有正式表达能力，只能作为本次 Kickoff 草稿或计算输入，不得擅自新增 CMDB/Topology 权威对象。

GB200/GB300 NVL72 若当前契约不能表达 Rack Scale、Tray、内部 NVLink Domain 或相关关系，记录 `NVL72 Contract Gap`，本次只实现现有契约可表达的规划部分，不得为了 NVL72 扩展冻结契约，也不得阻断其他平台。

---

# 10. 实施顺序与验收

## Slice 1：机房资源导入
交付：Rack Resource Model 草稿、U 可用区间、电力资源摘要、Cable Path 图、导入预览。
验收：能识别重复/冲突/断开的输入；不重复录入型号库固有属性。

## Slice 2：设备组批量输入
交付：设备组表、XLSX/CSV/粘贴、网络意图和约束输入。
验收：64/128 台非 NVL72 设备可通过少量设备组记录完成输入，不逐台选择 Rack。

## Slice 3：AI 架构 Proposal
交付：`interactive_engineering_plan` Skill，输出 Reference Model、Pattern、网络平面、规模单元、假设和证据。
验收：AI 能区分 H100/H200/B200/B300 和 GB200/GB300；不能将不适用参考架构冒充官方方案。

## Slice 4：设备与机柜分配优化
交付：设备组到 Rack 的整数分配、U 位排布、空间/电力约束、Balanced/Cable Optimized 候选。
验收：相同输入产生相同结果；硬约束不违反；不能放置时明确报告缺口。

## Slice 5：网络和线缆规划
交付：交换机需求、连接数量/可支持精度、Cable Path、长度估算、Cable SKU 选择和聚合。
验收：不伪造端口映射；长度区间有依据；线缆 SKU 来自现有型号库；万级 Cable 按批次计算。

## Slice 6：核查、导出和入库
交付：方案比较、批量调整、四类工作表、现有 Kickoff 入库流程。
验收：用户只在第三阶段核查；入库严格符合冻结契约。

## 必测规模

至少测试：
- 64 台、128 台 GPU 服务器；
- 8/16/32 个 Rack；
- 1,000 条、10,000 条、20,000 条规划连接；
- 多种线缆长度 SKU；
- 多个 Feed/PDU 资源；
- 有路径/部分路径/无路径三种数据完整度。

记录优化耗时、内存、候选方案数量、约束检查耗时、Cable 路径计算耗时。不得用少量 Mock 数据宣称万级场景可用。

---

# 11. NVIDIA 官方参考资料

- HGX H100/H200/B200：
  https://docs.nvidia.com/enterprise-reference-architectures/hgx-ai-factory-h100-h200-b200/latest/overview.html
  https://docs.nvidia.com/enterprise-reference-architectures/hgx-ai-factory-h100-h200-b200/latest/network-logical-architecture.html
- HGX B300：
  https://docs.nvidia.com/enterprise-reference-architectures/hgx-ai-factory/latest/overview.html
  https://docs.nvidia.com/enterprise-reference-architectures/hgx-ai-factory/latest/network-logical-architecture.html
- GB200:
  https://docs.nvidia.com/dgx/dgxgb200-user-guide/hardware.html
  https://docs.nvidia.com/dgx/dgxgb200-user-guide/networking.html
- GB300 NVL72:
  https://docs.nvidia.com/enterprise-reference-architectures/nvl72-ai-factory/latest/index.html
  https://docs.nvidia.com/enterprise-reference-architectures/nvl72-ai-factory/latest/components.html
  https://docs.nvidia.com/enterprise-reference-architectures/nvl72-ai-factory/latest/network-logical-architecture.html

官方参考架构只在其适用平台、硬件形态、网络技术和规模范围内使用。AI 负责检索、解释和方案组合；结构化规则和代码负责计算。


## 工程输入参数整改（2026-11-15，当前执行边界）

以用户最新指令及原§3.1B–D、§5.1、§7.1为准：本轮只整改工程输入，不修改规划生成、Skill、入库、电力及冻结消费契约。第二部分设备组的型号从CMDB正式型号/配置/已发布Revision接口选择；精确model_revision_id与真实可读型号标签一同传递。用途按设备类型选择，已有/采购及固定机柜/同柜/分柜继续使用原字段，不新增设备库或DTO。

网络输入依赖设备组和明确用途：计算设备显示技术偏好；存储用途设备存在时才提供独立存储网络要求，编辑删除最后一个存储用途组时清除已失效的勾选；带外管理是设备的目标需求，尚无管理交换机不阻止表达需求。已指定线缆类别为可选条件，不要求用户选择专业拓扑、端口模式、Rail或人工通道数。冗余/扩容描述对象和希望满足的结果，沿现有objectives传入，客户已知限制沿constraints传入；不是新增已经确定执行的计算规则。设备组位置限制沿原结构化字段。

现有资源电力口径和N−1设置保持原样。原API可选compute_pattern/port_modes等历史字段和已有快照不删除、不迁移；当前输入不再暴露其规划实现控件，设备改选型号时清除旧型号的port_modes。没有重新生成OpenAPI，没有修改CMDB/Topology/后端。真实浏览器、目录接口和输入联动验收见docs/qa/kickoff-input-parameters/，未保存规划或调用AI。

## 网络工程输入与计算历史记录（2026-11-15，2f1e3c2）

以下是先前代码实现历史，不代表已通过产品验收；其中端口模式、拓扑模式等前端输入安排由上一节及用户最新指令替代，不得作为后续恢复旧控件的依据。

本节更新§3.1C的交互与执行映射，保留§1.1三大阶段：工程输入内依次为机房资源/电力核算、设备需求、网络连接方案、独立冗余与扩容区域；不是新增人工补表阶段。工作负载和未实现的客户上联不再作为可执行选项，旧wire字段保留并标deprecated；功率口径回资源核算，typical/maximum语义不变，旧design系数显式保留。普通备注仅作AI背景，不再自动生成PROJECT_CONSTRAINT_REVIEW；固定Rack/Row、同柜/分柜沿现有设备组结构化字段执行。

Kickoff API1.5.0新增可选compute_pattern/cabling_method及设备组port_modes（精确template_path/mode_name）。端口模式只读绑定CMDB Revision的breakout_modes；按设备组批量选择，原型号、Expected笼口和实际Breakout状态均不修改。物理笼口与规划通道分开：模式明确的child_count/child_speed_bps及requires_disabled_template_paths驱动通道展开、端点、交换机容量及采购需求；混合速率上联按剩余真实能力预算，不再一律把端口数对半。显式网络平面勾选和compute_pattern经Go应用到有限工程模式，不能只依赖AI遵从。Source模板引用保留原路径，虚拟规划channel_path另记元数据。

布线偏好对计算/存储选择兼容DAC/AOC或可插拔光方案，OOB仍按独立管理端点匹配。线缆长度继续来自现有空间/路径估算和标准SKU，不让端口模式绕过介质、速率或距离。原生800G与双400G分别核算；光模块按唯一物理笼口计数，分支/双口组件不按逻辑连接条数重复采购。多头组件尚未具备全套对端/长度核验时输出明确采购候选，不把它伪造为已选的两端实物Cable；其余正确Planning设备/端口/连接保留，不新增全项目入库门禁。

工程能力接口GET /kickoff/interactive/patterns可携带model_revision_id重复查询参数，批量返回授权精确CMDB修订，不另建型号库或扫描全目录。真实样例项目的旧DGX B300修订未登记breakout_modes、SN5610修订有64份模式模板；这是版本数据差异，不通过硬编码型号或改取latest修复。当前未改型号库/CMDB/冻结Topology契约，完整多端实物组装关系仍需原消费能力允许后再落事实；不宣称自动完成光学兼容认证/现场冗余验收。

验收见docs/qa/kickoff-network-input/及planning/port_modes_test.go、skill/planning_context_test.go：原生/双400物理计数、互斥笼口、混速上联、介质偏好、网络勾选、备注不制造任务、局部线缆重算、真实中英文UI和精确能力查询。未调用外部AI或改写现有规划/CMDB样例数据。


## 机房电力输入与容量预留（2026-11-15，当前增量要求）

本节补充§3.1A/§5.5，取代前序“本轮电力不动”的阶段边界：机房布局设置下增加电力入口，可批量应用当前机房机柜或单柜修改。单柜可用功率上限为必填（界面kW，API沿available_power_w存W）；选填power_supply_type（单相交流/三相交流/直流）、input_voltage_v（V，三相为线电压）、dual_feed（A/B双路声明；缺失为未知）。现场可用上限指扣除现场已占用后供本项目使用、尚未扣除本次规划预留的容量；不得从机柜型号额定值代填，不由电压或A/B声明推算Feed容量。批量设置只更新明确编辑的供电属性，保留各柜其他来源信息。

policy.power_reserve_ratio默认0.30，范围[0.25,1)，界面百分数，允许用户配置。设备规划负载上限=单柜可用功率×(1-预留比例)；该比例参与落位可行性/负载均衡/局部优化，不重复扣减设备功率或写入的现场容量。与现有Feed/N-1校验独立，不把预留30%解释为双路冗余；只有总容量和A/B声明时不宣称完成N-1核算。

Kickoff原OpenAPI增量至1.6.0，生成Go/TS类型与客户端同步。供电属性在既有规划输入/资源快照保存；无数据库迁移，不新增CMDB核心字段或更改冻结Topology消费契约。历史已生成结果不改写；新建/重新保存输入要求填写各柜上限；未填写比例的新生成按默认30%。没有新增AI电力计算、Feed猜测或现场验收功能。

## 规划生成联合优化（2026-11-15，当前实施基线）

本节落实§4–§8，不增加输入步骤或更改原采用/入库/Release边界。交互式工程输入选择已发布的精确Model Revision；生成不再按名称模糊猜型号，资料导入识别保持原流程。AI依据已发布官方Knowledge Pack提出Reference/Pattern及端口模式候选，模式必须引用该Revision已有template_path和mode_name；Go保留用户显式选择并校验候选，只对唯一兼容的目录模式自动补齐。不将规划通道视为已实施Breakout。原Kickoff OpenAPI增量至1.7.0，Go/TS与Skill输出Schema同步，无CMDB/Topology契约或数据库迁移。

生成顺序：批量读取精确型号→官方知识支持的AI架构候选→按同一端口模式核算设备数量与角色→组/柜批量安置→交换机与端点邻近性联合优化→优先修复连续U碎片→按最终位置重新绑定端接→路径/余量/型号库规格与BOM→原集中核查。功率按现场可用上限×(1-power_reserve_ratio)约束；未知最大功耗不以典型功率冒充，A/B声明不冒充真实故障域/N−1。算法版本planning-2026-11-15.4。

路径优先使用登记路径图最短路径；机房布局和出线方向可形成正交布线估算范围，包含U位/柜内转接范围。service_slack_m为每条连接安装/维护预留长度（当前默认1m），加在路径上下限后，再匹配目录规格长度≥上限。maximum_extra_slack_m约束可合并采购规格的额外余量，不是现场长度。光学衰减不换算成额外米数；实际光功率预算/设备散热及认证条件不伪装完成。

目录匹配区分电气笼口、已选通道模式、光模块光口及无源光纤。光模块需匹配协议、速率、波长、光纤类型、连接器和距离；物理模块按父笼口去重，光纤按真实端接计数；SKU合并不得替换已选光连接组合。不把无源光纤缺少电气速率当作不兼容。未完整登记设备散热/固件资格的光模块仅为conditional_sku，不能解释成已认证/已安装。没有报价时不宣称最低价格，仅比较真实目录采购长度、规格数、空间/功率和连接。

官方资料/目录补充均通过已有服务：新Knowledge Pack保留原来源并增加Cable Management Guidelines及HGX B300 Physical Network Topologies；B300双400G和SN5610管理网口作为新发布配置，旧Revision不改。真实长距离管理网线缺项补入Eaton N201-050-BL（15.24m）和N201-100-BL（100ft=30.48m）已发布规格，来源及Payload见docs/qa/kickoff-planning-generation/。其他模块旧绑定不变。

交互式架构任务使用任务Profile的独立timeout_seconds，避免被Provider默认30秒截断；其余AI任务超时行为不变。生成进度反映实际network/placement/cables阶段与策略。代表性隔离项目的真实API/AI、页面、数据与性能验证见同目录README；它不是生产容量或现场验收声明。


## 规划输出与确认入库整改（2026-11-15，后端交付基线）

本节落实§0.3–§0.6、§7–§9，不调整前端、AI工作机制、原Review/Commit/Release边界或冻结CMDB/Topology契约。算法版本planning-2026-11-15.6。Kickoff原OpenAPI1.8.0仅为PlanningRecord.kind增加interface，原操作不变，Go/TS按原工具生成。

| 规划输出 | 既有正式对象/写入入口 | 固定Revision消费 | 状态 |
| --- | --- | --- | --- |
| 机柜、设备、精确Model Revision | 原ImportChange/ApplyImport和型号绑定 | Assets/Model/Expected模板、Global/Rack | SUPPORTED |
| 设备U位/Face/机柜稳定ID | 原ImportRelationPlan.Placement | Placements、Rack/Matrix | SUPPORTED |
| 规划Port及网络用途 | Port和独立Interface，Interface.PortId绑定同设备的准确Port ID | Ports/Interfaces，Network用途分组 | SUPPORTED |
| 完整双端端接、选中Cable SKU | 原SourceConnection及ApplyImportDetails | Connections/Cables，Cabling/Trace | SUPPORTED |
| 标准规格线长、介质、连接器和目录速率能力 | 既有cable.length/media_type/connector/speed及型号绑定 | Cable.length_mm等既有字段 | SUPPORTED |
| 已声明的机房/行序/容量/供电条件、原生笼口模块选型 | 既有reviewed_import工程来源详情；只保留最终声明/选型，不成为新类型的领域对象 | 原Source Details读取；不声称专用投影已实现 | SUPPORTED（资料保留）；专用投影沿原缺项 |
| 正式Fabric Membership、真实Room坐标系、Feed/PDU电力连接、选中模块的类型化实现映射 | 冻结契约未提供完整当前写入/消费链；不得伪造 | Rack契约§12及原Topology交付缺项 | CONTRACT_GAP |
| 求解策略/预留比例、模板/通道映射、路径估算范围/安装余量、采购计算过程 | Kickoff输入/结果/对象存储快照 | 不写CMDB事实 | DRAFT_ONLY |

- 网络用途保留明确的roce/ethernet/infiniband/oob/storage等语义，不把任意设备组名拼进network_purpose冒充网络类型或Fabric ID。network.group仅保留用户明确的分组声明，不能替代正式Fabric Membership。OOB最终设备角色使用冻结消费者可识别的oob-switch。
- 接口生成与Port独立。候选阶段允许同批设备/端口尚未建立；原提交顺序为设备→Port→Interface→其他关系。Go通过既有授权批量端口查询绑定准确Port ID，不猜ID、不创建CMDB适配字段；同批依赖不变成人工核查门禁，真实冲突仍按原规则处理。明确双端字段不会被设备名中的斜线错误拆分。
- Cable只提交选中目录SKU的标称长度，既有CMDB写入转换为length_mm；路径估算/余量仅用于选型，既不作为测量长度，也不作为Cable事实写入。被动光纤不凭端口目标速率伪造Cable速率。SKU合并/替换同时更新型号、长度、介质和连接器。
- 模块选型按原生物理笼口去重保留所选Revision；这是Expected配置声明，不生成Physical Component、SN、MAC或安装/发现事实。绑定设备型号产生的原Expected模板保持。仅线缆重算时更新接口用途及模块选型并移除旧选型，不重新落位、不追加旧接口。
- 明确的现场供电/空间声明保留在原工程来源资料中；不把这些资料字段当作正式Feed对象、实测坐标或供电连接，不修改§9冻结边界。不存在的上游数据不靠生成器填造。

真实后端验收记录：docs/qa/kickoff-planning-backend/README.md及acceptance.json。新规划经正式生成→候选准备→确认→入库700/700；固定Revision的RoCE/OOB消费分别128/8条连接。已存在的测试项目历史轨迹不作为生成正确性的判断依据。本轮无前端开发或浏览器视觉验收。


## 集中核查前台与整方案确认（2026-11-15，当前用户确认基线）

线缆方案在第一步「网络连接要求」中确定，选项为由规划匹配、AOC 一体式有源光缆、光模块＋APC 光纤。沿用 `cabling_method`（Kickoff HTTP 1.16.0 新增 `apc`），计算网和存储网按所选方案、实际端口及布线路径匹配目录标准长度；带外和主机管理网独立匹配。集中核查仅展示结果和回到工程输入的修改入口。

本节按用户最新指令细化§6、§7.3，取代旧的五张同构宽表、常驻摘要与资料识别候选操作UI；不改变三阶段输入—生成—集中核查，不修改规划算法、Skill及冻结CMDB/Topology契约。

- 方案比较显示资源使用、连接数量、跨排、采购总长和SKU差异，不将SKU更少宣传为线长一定更短。
- 集中核查四个主题：**机房与落位、设备汇总、端接规划、线缆规划**。型号/架构方案另作可展开摘要。机房资源与设备落位合并为只读、可缩放的规划平面画布，沿用第一步的实际空间/行序；点柜按需查询本柜设备与U位。没有几何时明确示意，不写CMDB布局；both只表示占用前后两面，不推导full_depth。机柜功耗不完整时不以0替代。
- 设备汇总对照需求、规划数量与落位结果。端接默认以固定方案中的真实设备组/网络分组，展开准确成员，支持服务端搜索、平面过滤和分页，不用已载100条统计全量。线缆与光模块分区，线缆展示型号、标准长度/数量，模块按物理笼口数量口径展示；估算路径只供按需查看选型计算。
- 移除常驻320px摘要；机柜核算归回画布选柜区。待了解事项用人类可读的原因/影响/动作区分资料缺项与信息提示，不将未登记现场故障域变成整批人工判断门禁。
- 入库区突出**导出工程表格 → 页面与表格综合核对 → 确认方案入库**。不再展示或要求候选筛选、确认候选、确认采用三个前台动作。用户确认整份方案后，原后台准备/冻结/Commit自动连续执行，离开页面仍继续；保留权限、版本、真实身份冲突与证据规则。不强制下载作为额外门禁，不自动发布Release。
- 任务记录是**本页内面板**，位于三步骤卡片最右侧，由panel=tasks恢复；规划生成、方案入库、场景准备在此追踪，与资料开局任务分开。默认展开最新记录，其他记录按需展开；仅展开的入库任务按需读取日志。查看某次方案仍在本页恢复其plan/generation。旧任务URL只兼容重定向到本页面板，不提供第二个任务页面。
- 核查入库后的独立前端入口为`/projects/:projectId/kickoff/interactive/scenarios`，包含Topology/Fabric/Provision三个消费区；Topology准备为其`/topology`子路由。交互式入口文案/导航基于已入库规划，不跳智能资料开局的`/kickoff/scenarios`或识别工作区。复用既有消费/补录组件及同一后端项目接口，分别传递模式内导航；源资料模式原路径不变。Fabric/Provision继续如实显示原有未开放状态，不借导航拆分新增业务能力。
- Kickoff OpenAPI1.9.0原操作增量：select.confirm_commit可选（省略维持原仅准备行为）；records增加rack/q/plane过滤及只读connection_group分组投影，group用于准确成员查询。分组依据固定generation/solution中的真实设备记录，不从名称猜角色/设备组，不生成CMDB事实。Go/TS实际生成；无新资产API、迁移或核心模型变更。

验收：真实浏览器导出XLSX、明确确认、离页到任务区后后台700/700成功；画布选柜/URL恢复、准确分组下钻、服务端过滤、双语、同页任务及独立场景路由通过。证据docs/qa/kickoff-review/；不宣称万级生产性能或Fabric/Provision已完成。


## 场景准备第四步（2026-11-16，用户最新界面要求）

覆盖前述界面三步安排：工程输入→规划生成→集中核查→场景准备；数据生成、确认入库与发布的领域边界不变。第四步在同一交互式页面中使用左侧Topology/Fabric/Provision三个分类卡片、右侧详情，分类支持键盘及URL刷新恢复。Topology按需挂载原准备工作台且不重复Shell；Fabric/Provision维持当前真实开放状态。任务记录保留在步骤栏最右侧并同页展示，退出任务面板恢复原分类。

原项目路由采用step=scenarios、scenario=topology/fabric/provisioning，保留plan/generation及部署参数。旧场景路由仅兼容恢复第四步；不与资料开局混用导航。不新增API、领域模型、业务能力或写入动作。依据全局设计/组件规范，验证及截图见docs/qa/kickoff-scenarios-step4/。

## NVL72 交互式开局整改（2026-11-16，用户授权覆盖）

本节覆盖旧版§9中“本阶段不扩展NVL72契约”的限制；只扩展支撑当前交互式规划所需的型号装配与Planning父子身份，不新增Agent工作流或实际硬件发现。

| 工程输入 / 生成 / 核查 / 入库要求 | 实现与验收入口 |
| --- | --- |
| 每个计算组选择H100/H200/B200/B300或GB200/GB300 NVL72，同组单选；不同组允许混合，管理/存储组独立 | InteractiveInputs / compute-platform；型号按精确compute_platform和类型过滤，最终锁定published Model Revision |
| NVL72数量是整柜系统套数，服务器数量是台数 | 输入、方案、设备汇总、导出；普通U位/整组同柜约束不用于整柜 |
| 整柜占独立规划位置，不能装入既有实物空柜 | planning/assembly.go；预留贯穿allocation、repair、improve与cable-only重算，计入机柜与电力摘要 |
| 系统→Compute Tray / Switch Tray / Power Shelf / 管理TOR | assembly_templates精确展开；子设备稳定Planning key、父ID/模板路径；无单独子型号时保持未绑定，不复制根系统Model Revision |
| 端口归属与外部网络 | port_template_prefix指定成员模板；external_network_purposes明确外联用途；没有声明外联用途的内部设备不产生外部线缆需求。内部工厂连接不算现场采购 |
| 核查与CMDB正式写入 | 已有整方案确认→资产/端口/接口/装配/落位/连接分波提交；未知内部U位不编造。导出保留父级、模板路径与平台 |
| Topology消费 | 捕获asset_version父级与路径；继承固定版本的明确机柜上下文，不等同U位Placement；compute_tray纳入计算端点查询，Expected GPU总量仅计根模型一次 |

AI依据官方知识与精确模板提架构候选；Go决定数量、位置、端口与正式事实。参考架构RA不是可购买整机规格；不得靠GB名称推端口、72GPU硬件UUID、NVLink现场连接或功耗。已发布NVIDIA DGX精确模板及证据见04-cmdb/catalog-seed/rack-scale-configurations.json；这不是通用所有厂商NVL72的固定装配。

当前真实资料缺项：精确版本最大功耗/柜体尺寸、内部U起点、工厂管理汇聚上联及NVLink逐端端接仍未知。可入库已明确的Planning组成与外部端接，不将这些未知写成0、generic 52U或已实装事实；无法可靠测距的连接不自动采购固定长度。

## 设备端口用途与主机管理输入（2026-11-19）

精确型号模板中的计算高速口、主机管理 LAN、专用 BMC 和存储候选分别核算。GPU 口按项目选定模式及已审核 Rail 规则计算。BMC 与交换机专用管理口计入带外。选择「主机管理网络」用途的交换机时，既有设备组 `role` 保存为 `management_switch`，只接入同网络组明确登记的主机管理口，输出沿用 `network_purpose=management`。当前实现表达独立物理接入。共享物理 Fabric 上通过 VLAN/VXLAN 分隔管理流量需要明确逻辑网络输入及实施事实。已有 `storage-inband` 型号模板表示可兼用能力，在明确启用存储时供存储规划匹配，不同时用作主机管理和存储端接。整柜成员继续遵循明确的外联用途。存储网络组由已声明的交换机接口识别 Ethernet 或 InfiniBand，同组混用两种已知协议时报告拆分需求。

[NVIDIA DGX B300 SuperPOD Network Fabrics](https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-b300/latest/network-fabrics.html) 支撑计算、存储、带内和带外的分层判断。示例网络的设备数量、型号兼容性、软件配置及共享物理网络条件始终服从项目输入和型号版本。AI 说明只提供架构取舍与来源适用范围。用户页面上的端口容量和规划缺项采用 Go 结果。
