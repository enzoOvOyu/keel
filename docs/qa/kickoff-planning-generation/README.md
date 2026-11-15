# 交互式规划生成验收 — 2026-11-15

依据：根目录 `Keel-Kickoff-Interactive-Engineering-Taskbook.md` §4–§8及末尾当前实施基线；原Kickoff契约1.7.0、全局Design System/Component Stack。未改冻结CMDB/Topology及资料导入工作流。

## 光模块与型号资料补齐后的当前结论

本节取代下方首轮记录中“2048个统一FLT/设备散热要求缺失”的结论。`optical-catalog-completion.json`记录9个正确的新发布配置和既有API验证；新配置从明确接受的基线Revision复制，逐项比较保留原端口、模式、组件、接口和非修改规格。任务中错误复制旧基线的10个试发布版本已通过正式API停用，历史保留；原接受版本/项目绑定未批量改写。

- B300计算端口登记平顶要求，SN5610 OSFP端口登记鳍片顶要求。NM-T/FLT的光口标准、芯数、极性与已有壳型用于两端独立选型。MFM1T02A-LR/-LR-F、MMS1V00-WM、MMA1B00-C100D、MMS1X00-NS400补入官方支持的缺项；对应7条原种子资料同步更新。
- NS400官方规格/订货文字仍分别500m/100m，保留冲突，以明确的`planning_reach_limit_m=100`支持保守规划，不编造通用最大值。MMA1B00按OM3/OM4分别70m/100m，光纤等级未知时使用较短范围。已有BlueField/DOCA资格条件不自动推广到任意设备/软件。
- 沿原受控扩展机制注册Schema1.2.0（见catalog-component-extensions.json）；新增端口模块要求、纤芯等级及距离条件。HTTP/OpenAPI/生成客户端、数据库结构、资料导入、CMDB事实模型和冻结Topology消费契约不变。
- `optical-integration-result.json`：同一隔离QA项目，显式选择新B300/SN5610配置，使用既有手动选方案接口复用此前成功AI给出的双平面/OOB架构及端口模式，最终重算没有再次调用AI。过程中的错误基线/不同AI试运行记录不作为本次成功证据。
- 最终Generation `01a1df66-2da9-7d0c-8460-ab2088ec2bce`：92/92落位，4272端口、2136唯一双端连接且全部线缆匹配；4096个光学端点逐端核对符合设备精确Revision。BOM为**512个MMS4X00-NM-FLT＋1536个MMS4X00-NM-T**，按物理父笼口去重，光纤仍为独立采购数量。生成未写CMDB。
- 匹配结果为`catalog_sku`只表示登记规格适配，不代表已安装、任意固件认证或现场验收。端点真实缺条件时保留`conditional_sku`，不新增整批规划门禁。规划记录携带A/B各自模块Revision引用，布局/端接生成不依赖当前样例命名。
- Go规划/Skill测试、服务编译、前端构建通过；定向Lint0error/1条已有TanStack warning。真实1440×900及1920×1080浏览器无脚本错误/失败API，刷新恢复及两种模块展示通过，见optical-browser-check.json和optical-*.png。只检查本次受影响消费。

官方依据：[NM-T产品规格](https://networking-docs.nvidia.com/mms4x00nmt800g/)、[B300参考组件](https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-b300/latest/dgx-superpod-components.html)、[MFP7E30极性](https://networking-docs.nvidia.com/mfp7e30nxxxpub/specifications)、[MFM1T02A-LR官方产品简报](https://network.nvidia.com/related-docs/prod_cables/PB_MFM1T02A-LR_10GbE_SFP+_LR_Transceiver.pdf)、[NS400订货表](https://networking-docs.nvidia.com/mms1x00ns400/ordering-information)。其余字段来源在完成记录和正式型号Source Evidence中。

## 首轮生成历史记录

隔离项目 `31efe9d5-b3ab-4b84-8dfa-5072221708a0`，计划 `3a503179-d865-4af7-bb82-9741a979bfd5`。明确标注测试输入：16个52U机柜、各100kW现场可用上限及30%预留；64台DGX B300、24台SN5610、4台SN2201。真实AI经配置Provider选择官方双平面/OOB参考方案，后续修复仅复用该AI候选重算。最终generation及模式/引用证据见generation-result.json。

- 92设备、92落位、4272规划端口、2136唯一双端连接。
- 全部2136连接有已发布目录线缆，规格长度覆盖路径上限＋安装余量；无重复连接，无额外交换机采购。
- 均衡候选：线缆2136条、9个线缆SKU，另有按物理笼口去重的光模块建议（BOM共10行）。SKU合并候选8个线缆SKU；不宣称最低报价。
- 规划生成未写入CMDB；项目资产页仍空。正式采用/提交仍沿已有工作流。
- 真实保留两种资料缺项：28台交换机缺最大功耗；没有现场故障域资料。典型功耗不当成最大值，交换机序号不当成现场独立性。
- AI保留了官方检索片段未完整覆盖RoCE具体通道映射的提醒；该Proposal是待确认参考架构，不是厂商对本项目的认证。具体端口模式另经精确目录已登记配置及Go校验，不以模型常识补造模式。
- 光模块匹配属于规格候选：设备散热/固件及厂商设备资格未完整结构化，不宣称已认证或已安装。它与纤缆规格、模块物理需求数分开显示。

## 关键信息到实现/验收

|任务要求|实现与证据|
|---|---|
|精确型号，AI不猜固定规格|planning_workspace批量读取；ApplyProposalModes精确路径/模式校验及唯一兼容补齐；模式正反例测试|
|AI基于官方实施方案|interactive-plan-v4，已发布34来源Knowledge Pack；generation-result中的proposal及其knowledge_evidence_refs|
|空间、电力、网络联合规划|批量落位、投影邻近性、局部迁移/交换、碎片修复；92/92落位及功率/不重叠测试|
|端接规整|稳定设备/父端口/模式通道、自然端口排序、近端交换机绑定、双平面上联不串平面；真实2136条无重复|
|布线路径与安装余量|路径图/机房布局/U位出线范围，service_slack_m单次加入；所选SKU覆盖上限的实测和测试|
|线缆来自型号库|cable_index区分电气与光口，catalog-additions正式发布的准确长管理线规格；未编造型号|
|模块不按逻辑通道重复买|父笼口去重测试，单父口双通道对应1个本端模块＋2个独立远端模块|
|进度/结果|生成实际阶段回调；规格建议/缺项摘要；两档真实浏览器截图，browser-check.json|

## 官方资料与目录增量

- [Cable Management Guidelines and FAQ](https://docs.nvidia.com/nvidia-cable-management-guidelines-and-faq.pdf)：厂商布线/操作指南，不能单独证明新800G器件资格。
- [HGX B300 Physical Network Topologies](https://docs.nvidia.com/enterprise-reference-architectures/hgx-ai-factory/latest/networking-physical-topologies.html)：双400G、双平面等参考架构。
- [DGX B300介绍](https://docs.nvidia.com/dgx/dgxb300-user-guide/introduction-to-dgxb300.html)：P1/P2口结构；新配置保留旧已审规格，不改旧Revision。
- [SN5000硬件接口](https://networking-docs.nvidia.com/sn5000hw/interfaces)：SN5610管理Ethernet口；不把串口当Ethernet。
- [Eaton N201-050-BL](https://www.eaton.com/us/en-us/skuPage.N201-050-BL.html)：50ft/15.24m，Cat6 RJ45，1Gb。
- [Eaton N201-100-BL官方PDF](https://assets.tripplite.com/product-pdfs/en/n201100bl.pdf)：100ft，30.48m为精确换算，厂家页面米值可能取整。

新官方Pack `01a1defe-4e89-7547-a9c7-91ffce2bc8a7` 保留原活跃来源，新增2来源，经上传/扫描/提取/审核后发布。下载件在既有对象存储链路，不提交二进制资料或凭据。catalog-supplement.json、catalog-additions.json保留正式API增量发布证据，旧绑定/Revision未修改。

## 验证边界

Go planning/skill/aigateway测试、服务build、前端TypeScript/Vite构建、定向Lint通过（原TanStack warning）；Kickoff OpenAPI校验通过（14条既有warning）。前端1440×900和1920×1080，页面错误/失败API均0，URL刷新恢复通过，详见browser-check.json及截图。

20,000条采购计算内核约544.5ms、301.3MB分配；是合成基准，不代表真实AI、对象存储、数据库全链路或生产SLO。未声明现场线路长度、价格最优、光功率预算、供电N−1或业务验收已通过。未代用户采用/入库本次QA规划。
