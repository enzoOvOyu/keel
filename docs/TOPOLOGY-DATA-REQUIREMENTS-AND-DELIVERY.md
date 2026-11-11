# Topology 五工作区：数据需求、生命周期与当前交付

2026-11-11。实施记录，不是第二份全局 UI 规范或新 CMDB 架构。

## 1. 用户最新决定与边界

先实现五个工作区的专业表达和交互，验证 CMDB 数据能力，再接 Kickoff 通用识别及差额补录。允许隔离、明确标注的 Mock 支撑展示设计，禁止将其当作项目事实。当前模块只读；布局、束线、矩阵排序、相机和本地草稿都不能写 CMDB。Topology 提供后续独立 Acceptance 所需证据，不审批或判定工程验收。

权威：10-topology 的 TOPOLOGY-FIVE-WORKSPACES、IMPLEMENTATION-PLAN，以及新提供的 topology.md、rack-visualization.md 中适用的产品交互要求；全局令牌/组件服从 Global Design System 和 Component Stack。历史原型中的旧数据库、旧 API、既有上线声明、旧紫色令牌与历史样本数量不移植。

## 2. 生命周期来自工程交付，不是任意选择的 UI 模式

| 工程交付 | Topology 如何形成/丰富 | 必须固定的来源 | 尚未交付时 |
|---|---|---|---|
| Kickoff 已审核、发布基础工程信息 | Planning 基线：planned/expected、审核后的连接；型号预期结构独立于实物 | Kickoff Release、CMDB Revision、asset_set_hash、source_snapshot_hash、schema_version | 不伪造已发布状态；Mock 只称“样例” |
| Fabric 实施并回写合格观测 | Network Implementation：网络设备、接口、配置引用、现场连接观测；保留原规划 | 原 Kickoff 基线、Fabric 实施 Revision、对应 CMDB Revision、观测时间/证据 | 等待 Fabric 交付；不把规划端接改标 observed |
| Provision 实施并回写发现结果 | Installed：服务器/Tray、实际组件/NIC/GPU、软件、发现结果；保留网络实施与规划证据 | Provision Revision、关联网络实施来源、CMDB Revision、原 Kickoff 基线 | 等待 Provision 交付；不把预期 GPU 数量当实际 GPU |

生产接入时以服务端验证过的交付来源形成快照，不能让用户通过一个 stage 下拉框生成新阶段。部分设备完成时明确范围和覆盖率，不把整个项目升级成“已完成”。回看历史是选择已有合格版本，不是选择未来生命周期。

同一交互必须绑定 snapshot_id/revision fingerprint；长时间查询、分页、成员、追踪和详情不得混用 latest。关系保留 valid_from/valid_to、recorded_from/recorded_to，观测保留 observed_at/freshness。新观测不能覆写规划或历史关系。过期提示和新快照分开；旧快照可复现，但读取仍重新授权。

## 3. 五工作区的任务—数据—补录对应

| 工作区/用户任务 | CMDB 已定义的来源与字段 | 必需的查询投影 | 缺项后的行为/补录来源 |
|---|---|---|---|
| Global：定位 Pod→Rack→设备，展开局部连接 | CmdbRackHierarchyNode(ci_id,parent_ci_id,level,name,fact_state)、CmdbAsset(asset_id,display_name,asset_type,model_revision_id)、CmdbPlacement | 授权层级聚合、稳定排序、可展开有界子图、Rack×Leaf 精确成员、未定位设备集 | 位置不明进入 Unplaced；补 CMDB 层级/落位，不从名称猜 Pod |
| Network：理解角色和分组互联 | CmdbAsset.device_role；ports/termination_points/connections；源事实中的明确 Fabric/技术/用途关系 | 同 Fabric、事实层、技术/介质、端点分组的 bundles；member_query_ref、exact connection/cable IDs | 角色/Fabric 归属缺失时待确认，不按 leaf/spine 名称猜；需明确消费 DTO 的 Fabric 成员映射，不能沿用 Mock 常量 |
| Cabling：矩阵、BioFabric、Port Panel、Inventory | CmdbPort(port_id,owner_asset_id,name,port_kind,supported_speed_bps)、CmdbTopologyTerminationPoint(termination_point_ci_id,port_ci_id/interface_ci_id)、CmdbCable、CmdbConnection | 二部矩阵和精确成员分页；included/excluded/total；不完整端接独立投影 | 缺端点保留记录但不画完整边；端口模板提供预期结构，不能提供实际接线；未记录不等于空闲 |
| Trace：从端口查看证据能证明的路径 | typed TerminationPoint→Connection→peer，Cable ID、来源、verification、valid/recorded times；显式 patch-through 关系 | 物理段、断点、alternatives、停止原因、证据；起始设备其他连接独立展示 | 无内部贯通关系在设备端口停止；无 VRF/地址族/方向/窗口 FIB，逻辑追踪 UNSUPPORTED；不是普通 BFS |
| Rack：整体范围→空间/双面/剖面→端口与证据 | Rack hierarchy；CmdbPlacement(u_start,u_height,mounting_face)；CmdbRackGeometryResponse(rack_height_u,usable_depth_mm,mounting_width_inches)；CmdbModelSpecification(u_height,width_mm,height_mm,depth_mm)；组件、预期结构及端接 | 同一几何模型派生 Gallery/空间/双面/剖面；U 并集、未知几何、端口映射、柜外端点导航 | 型号已知尺寸直接复用。未知面/深度不补默认值；缺型号面板仅编号示意。供电/遥测无合格数据不展示仪表 |

设备名用于显示/搜索，不能成为身份；资产、型号、端口和线缆最终都使用 CMDB 稳定标识。当前 Mock 的 a/b 是已解析的端口引用，**不是生产 Connection wire DTO**；生产 Adapter 必须通过 typed TerminationPoint 解析 port/interface，不能把 endpoint UUID 一律当 port_id。

## 4. 字段分类和具体契约接入缺口

1. **已有契约直接复用**：资产/型号/规格、机柜 Geometry、空间层级、端口/接口/TP、Placement、Cable/Connection、Expected Component/physical Component/Realization、provenance、关系双时态。前端 model.ts 通过 generated components Pick 复用已有字段。
2. **已有实体但仍需消费投影**：资产集与层级/几何固定版本读取；跨页精确聚合成员；束的 Fabric/技术/介质/fact 分组；capability/freshness/coverage；部分端接查询。它们属于 Topology 只读查询，不新增资产事实库。
3. **明确需要核实/补齐的字段契约**：当前 CmdbPlacement.mounting_face 只有 front/rear/both，unknown 不能伪装 front；缺失位置应保留缺口，不能伪造正式 Placement。型号 depth_mm 已有，但 full_depth/安装偏移、精确面板素材及 port anchor、测绘 room XY/坐标系与证据不能用视图默认值补成事实；后续按具体功能必要性补契约。
4. **正式消费链尚未完成**：当前 topology.yaml 仍没有五类查询操作。发布固定 Revision、receipt、阶段快照和权限绑定必须实现后再接生产，不能把本轮本地数据接口当 HTTP 契约已完成。
5. **不可用能力有明确原因**：逻辑追踪缺 FIB；跨 patch panel 追踪缺显式贯通证据；实装对照缺配对快照与稳定身份映射；精确 3D/CAD、功率/健康/热力缺几何和实时观测。可选 3D 不能阻塞 2D 交付。

补录计算：所选功能和工程阶段要求 − 同范围同版本的 CMDB 已有事实 − 审核采纳的资料信息 − 已绑定型号 Revision 可提供的预期结构。冲突、歧义与版本不适用不能算已满足。汇总/样例/预期不能升级为 observed/verified。只要求当前功能真正需要的缺项，不对所有项目全局强制 SN/MAC/现场固件。

## 5. 页面实施契约

- 用户：当前登录用户查看明确隔离的展示预览；无项目数据读取、写入或外部 AI 调用。生产必须复用服务端 Tenant/Project/Deployment 授权和 topology 读取权限，Mock 不构成权限验收。
- 对象/数据：一份稳定 synthetic snapshot，8 柜、42 设备、81 连接（其中 1 条缺端）；同身份跨五视图联动。型号为明确 illustrative 配置，不声明 B300/SN5610 厂商实物规格。
- 操作：搜索/范围、精确成员下钻、对象证据、端口追踪、机柜定位、分页、URL 恢复、带 Mock 来源的 JSON 导出；机柜半 U 展示草稿保存在独立 localStorage，不提交 CMDB。
- 状态：正常、无匹配、缺端、未现场核验、未知深度、无转发证据；当前使用本地静态快照，不用假网络等待伪装 loading/error。生产 Adapter 的 loading/403/409/partial/cursor recovery 留在正式接口接入验收。
- 渲染：XYFlow 仅用于节点/边画布交互；矩阵用可访问表格，Inventory 用 TanStack Table + shadcn；BioFabric/轨迹/机柜是领域 SVG/布局，不另造图引擎。共享 CSS 令牌、Radix/shadcn、Lucide、i18next。
- 生命周期：公共进度条只说明工程交付来源和等待依赖，没有阶段切换控件；Mock 不构造 Fabric/Provision 已完成的状态。

## 6. 当前交付与后续验收边界

本轮交付五个工作区的隔离 Mock 展示与关键交互、数据需求记录、真实浏览器检查。不是生产 Topology API/权限/Release/性能全量验收，不宣称当前 CMDB 字段已支持所有高级能力。

后续顺序：补齐五类 OpenAPI 查询/生成客户端和固定版本 Adapter → 复用 CMDB 建立实际生产投影、生命周期交付快照/Receipt → 将同一组页面切换为真实数据并集中验收 → 回接 Kickoff 通用识别、型号复用、差额补录 → test.xlsx 真实全流程。不得为每个场景重写识别流程。

待继续实现的设计项：正式后端读取、授权分页/版本恢复、明确 patch-through 分支、生产来源详情链接、完整空间几何/前后端口素材、机柜高级选择性分解与可选 3D、条件实装对照、规模基准。没有借 Mock 宣称这些能力已实现。

## 7. 本轮定向验证

- 两项领域测试通过：42 设备/81 连接的稳定引用、缺端保留、精确成员；U 区间并集、重复占位不重复计数、半 U、越界排除。
- TypeScript 和 Vite production build 通过；Topology lazy chunk 约 234 kB（gzip 73 kB），原有应用主 chunk 大于 500 kB 提示保留。目标 ESLint 无错误；TanStack Table 的 React Compiler incompatible-library 提示保留，与项目既有表格一致。
- 已登录真实浏览器对五页及 Matrix→成员→证据→物理追踪、Logical UNSUPPORTED、BioFabric、编号端口、双面选择、半 U 草稿保存/恢复、英文、无匹配、1920/1440/1280/390 布线页面进行检查；无整页横向溢出、无 browser pageerror。浏览器验证使用临时测试用户，完成后清理其 session/role/user，不修改用户业务数据。
- 当前本地开发环境单次导航加截图耗时约 Global 2.24s / Network 1.37s / Cabling 1.11s / Trace 1.26s / Rack 0.81s；这包含截图开销且只有单次小样本，**不是生产首屏 SLO、P95 或数据库性能基准**。不以 Mock 证明 10k/50k 容量验收。
- 截图和执行结果保存在本机 `/tmp/keel-topology/`，页面部署在既有 5174 `/topology` 和五个子路由；无新端口、无 API/schema 变更。

### 2026-11-11：机柜展示与电力配置补充

- 按更新后的 rack-visualization.md，只修改当前机柜视图：柜体/导轨/设备轮廓层次、独立正/背视、背视登记端口索引、选中设备聚焦/展示分解/侧板隐藏。共用原 U 坐标与资产身份，分解只位移图形并保留原位置轮廓，未知深度仍为虚线开放边界。
- 单柜下方新增“型号与供电配置”。机柜配置复用 CmdbModelSpecification 与 infrastructure 的 rack_height_u/mounting_width_inches/usable_depth_mm/static_load_kg；型号功率规格使用 specification.power_w。PDU/UPS 型号额定信息复用 phase_count/input_voltage_min_v/input_voltage_max_v/outlet_count/outlet_type/rated_power_va/output_power_w。每项保留型号 Revision；VA 与 W 分开，不推导实际功耗。
- 当前整页仍是 Mock，新增 52U/19in 和两组预期 PDU 配置也是明确标注的合成示例，不代表读取了用户实际 CMDB 型号，也不声明某个真实机柜具备这些参数。无项目机柜预算、实际供电连接、实时负载时显示未知，不用型号参数代替项目配置或观测。不因无监控而隐藏静态额定配置。
- 后续接入：机柜资产→已绑定型号 Revision→静态规格；预期 PDU→对应已发布型号；实际 PDU/电源模块→CMDB 组件/关系→供电连接；实时负载另接带时间/单位/范围的合格观测。当前生成契约未提供完整 PowerConnection 消费 DTO，生产接入时补齐该明确缺口，不在前端猜接线、回路或 A/B 冗余。
- TS 检查及目标 lint；机柜定向浏览器验证聚焦、分解、隐藏侧板、背视端口到证据、供电配置和 390px 无整页横向溢出。未重新扫描或回归其他工作区，未改 API/数据库。

### 2026-11-11：GPU 实施信息展示收口与真实读取起步

本轮只优化信息表达/检索/聚合，保留 42 设备、81 连接的原样例规模；没有以扩大 Mock 数量代替规模验收。

| 工程任务 | 当前界面行为 | 后续真实数据边界 |
| --- | --- | --- |
| 从项目定位 Pod/机柜/设备 | 全局保持位置层级；目录每页 12 项，全部可翻页；支持精确身份检索，歧义搜索不自动选第一个 | 位置与 Fabric 归属分开；未上架不猜 Pod；后端授权范围分页 |
| 理解网络结构和失效隔离 | Fabric 过滤；A/B 对调不改变聚合成员；零记录不画假边；跨 Fabric/事实层/介质分开边束 | Rail、Plane、故障域来自明确事实，多线不等于冗余；边粗不等于带宽 |
| 万级端接中定位施工对象 | 默认 Rack × Leaf，下钻精确线缆；Server × Leaf、Leaf × Spine 可切换；矩阵每窗口最多 24 行 × 16 列，行列独立翻页；索引一次建立，避免逐格扫描全部连接 | 正式查询需服务端聚合+游标；当前本地窗口仅对 Mock，不宣称生产规模达标 |
| 管理缺端和计数口径 | 所有视图保留缺端入口；分别统计 unique Connection、Cable 和被引用 Port；端接表分开展示事实状态与验证状态 | Breakout/LAG/连接/线缆不可互换计数；无记录不表示空闲；后续部分结果须带 coverage |
| 现场追线与定位机柜 | 端接双端附机柜/U；机柜有自身端接清单；物理追踪明确独立支路不是下一跳，介质使用记录值 | 显式 patch-through 才可延伸；逻辑转发仍需 FIB；不能用邻接图推导影响范围 |
| 检查空间、预期硬件和配电 | 型号额定值、规划 U 占用、实际观测分开；预期 GPU 数量缺失时显示未知；本地草稿不写事实 | 空余 U 不保证深度/承重/供电/散热满足；PDU/UPS/PowerConnection 真实契约与额定参数分开 |
| 检查 RoCE 工程证据 | 网络/追踪页可展开证据边界；明确未接入的 QoS、Rail、Provision 证据，不显示虚假健康度 | Fabric 的端口 Trust、DSCP/PCP→Priority→TC/Queue、PFC、ECN/CNP、ETS/Buffer 配置与实际观测分层；Provision 的 NIC/HCA/GPU/PCIe/NUMA/软件版本按身份追溯；时序指标不存为 CMDB 静态事实 |

RoCE 信息分类核对 [NVIDIA Cumulus Linux RoCE 文档](https://docs.nvidia.com/networking-ethernet-software/cumulus-linux/Layer-1-and-Switch-Ports/Quality-of-Service/RDMA-over-Converged-Ethernet-RoCE/)。其配置区分 trust/mapping、TC、PFC、ECN 与调度/缓冲区，且硬件和配置模式有差异。因此这里不硬编码某个优先级/队列为所有项目的“无损标准”，不由连线完整推导 RoCE 就绪，也不提前开发 Fabric 配置功能。

下一步已开始：数据依据面板可在当前工程上下文中读取已有固定 CMDB Revision，复用已生成客户端和既有 GET revision / assets / engineering 契约；资产、端口、端接按需每页 25 条，显示 valid_at、known_at、snapshot_hash。查询缓存包含用户、租户、项目、部署、上下文版本、Revision、section、cursor；请求支持取消，不自动遍历全量、不回退 latest。错误保持真实错误，空类别不推断现场不存在。该入口是**工程准备读取**，不是 Release 执行消费；真实事实与样例画布不混合。

尚未完成：五类 Topology 服务端投影 DTO/分页聚合、生产画布 Adapter、Release/ConsumerReceipt、后续实际观测对照和规模 SLO；`contracts/openapi/topology.yaml` 仍是空路径预留。本轮没有修改 API/schema 或 CMDB事实规则，不能据此宣称正式 Topology 后端已完成。正式消费者接入依次推进这些已记录事项，不再反复重审 GPU 身份模型。

本轮验证：3项领域用例及五视图定向浏览器交互通过；TS/Vite build通过，Topology lazy chunk约251.54kB/gzip77.76kB。固定版本入口在独立临时数据库/当前Go服务上验证了manifest/hash、资产/端口/端接空页和404不回退；没有以空页读取冒充非空生产投影/规模性能验收。临时库、服务、测试登录状态均已清理。保留既有TanStack Compiler warning和主chunk体积提示。
