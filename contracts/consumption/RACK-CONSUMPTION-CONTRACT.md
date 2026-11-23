# Rack-First Canonical Consumption Contract

版本：`0.4.0` · 日期：2026-11-16 · **状态：用户已授权实施；Planning 机柜消费基线。**

本契约是现有 CMDB 数据的消费规范，不是第二套 CMDB 模型或新的 HTTP API。完整契约由本文与同目录 [RACK-CONSUMPTION-FIELDS.csv](RACK-CONSUMPTION-FIELDS.csv) 字段字典组成。现有 wire 仍以 OpenAPI 为准。用户后续已批准按8080 Demo交互实施机柜工作区及查询重写。批准不代表所有缺项已实现；具体交付与保留边界见§14。

## 1. 权威、阅读范围与版本

顺序遵从 `00-master/DOCUMENT-INDEX-AND-AUTHORITY.md`；用户本轮明确要求的消费边界优先于历史原型限定。已核对设计包 README/MANIFEST、CMDB README/MANIFEST；清单版本/计数是导航，不代替实际文件。

| 已阅读依据 | 本契约对应内容 |
| --- | --- |
| `10-topology/rack-visualization.md` 全文，2026-10-31，含V2空间工作台更新 | §4.1/4.1a Gallery/Room、§4.2 Spatial/Dual/Section、§4.3 Mapping、§4.4比较、§5几何/素材；历史样例数量与坐标不作正式数据 |
| `10-topology/topology.md` 全文，V3；`TOPOLOGY-FIVE-WORKSPACES.md` 适用§2/§3/§14；`IMPLEMENTATION-PLAN.md` | 其他四视图复用、稳定ID、矩阵/成员、生命周期、展示不写事实 |
| `04-cmdb/01-domain-model/` 两文件；`02-backend/BACKEND-ARCHITECTURE.md`；`04-api/API-CONTRACTS.md` | 身份、领域服务、强类型事实、读投影、实际增量与历史段落的区分 |
| `04-cmdb/07-model-catalog-governance.md`；`08-gpu-identity/`；`09-temporal-graph/`；`10-authority/`；`11-query-model/`；`13-database/` 全部指定设计文件 | 三类数据、Expected/Physical身份、代际、时态、权威、固定版本及物理字段实际缺项 |
| `05-kickoff/01-domain-model/CANONICAL-DOMAIN-MODEL.md`、`FIELD-OWNERSHIP-AND-READINESS.md`、`03-scenarios/SCENARIO-SPECIFICATIONS.md`、`PROVISIONING-CONSUMPTION-SCENARIO.md`、`05-api/API-AND-EVENT-CONTRACTS.md` | 三场景共享事实、规划输入/正式提交、独立Release、目标配置不进型号或实物事实 |
| `06-shared-contracts/` 四份Markdown契约全文 | 正式CMDB投影、IPAM唯一写入、Observation权威与Release/Receipt |
| `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md`、`COMPONENT-STACK-AND-REUSE.md` 全文 | 按需展开、工程字段可读、统一组件、未知状态、桌面主工作区；不增加第二套Token |
| 当前 CMDB/Topology OpenAPI、共享 Release JSON Schema、相关现行迁移与 Go 领域/读侧文件 | 字段级实际存在性核对；本文不将Markdown路由清单视作实现 |

**原稿缺项 D00：** `/home/ubuntu/work` 内未找到名为 `topology(1).md` 的文件。实际归档是 `10-topology/topology.md`；不能声称二者逐字相同。原稿对应关系待用户确认，不阻断已知机柜字段的整理，不借此猜测补内容。`10-topology` 当前无独立 README/MANIFEST；不擅自改写用户已有总清单。

本次字段核对版本指纹：

- `contracts/openapi/cmdb.yaml` SHA-256：`dc4fd1b40cfa8e5db13d31f4e731e5c827e2decdcb0b53040bd138c59f7ce7c9`。
- `contracts/openapi/topology.yaml` SHA-256：`9e2ef44dc937c2c3cd795162e49b20ee9e42734b77c1783873d2dd767557d012`。
- `contracts/schemas/cmdb-consumer-release.schema.json` 是已有三场景Release形状；不在本文另建Envelope。

## 2. 领域对象清单与关系

| 对象 | 唯一身份/作用 | 已有领域/持久化，不另建 |
| --- | --- | --- |
| Project / Deployment / Tenant ownership | 工程范围；Tenant只在内部授权，不让用户选租户 | Project服务；`cmdb.project_ci_assignment` 时态关联 |
| Rack / Device Asset | Rack与服务器、交换机、存储、管理服务器、Tray、电源设备等正式CI | `ci`、`asset`、`asset_version`；类型/子类型/角色独立 |
| Manufacturer / Model / Variant / Revision / Binding | 精确配置身份和不可变固有规格 | `manufacturer/product_model/model_variant/model_revision/model_binding_period` |
| Infrastructure / Physical Specification | 柜高、宽深、导轨范围、载荷、电力额定值等型号事实 | `model_revision` 类型化规格列、`infrastructure_profile`；未知不推断 |
| Placement | 柜与设备在特定事实层、时间和版本的安装关系 | `rack_placement/rack_placement_period` |
| Component / Slot / Installation | 物理CPU、GPU、DIMM、NIC、HCA、DPU、NVSwitch、PSU、Drive、Controller、Optic等及实际安装 | `hardware_component/hardware_component_period/hardware_slot/component_installation` |
| Expected Component / Slot / Interface / Port | 模板的预期结构，不是物理CI | `expected_component/expected_slot/expected_interface/expected_port`，源模板路径和binding固定 |
| Realization | 预期与实际部件的明确对应 | `component_realization/component_realization_period` |
| ExternalRef / MIG Resource | 外部身份作用域、运行代际；MIG不是物理GPU | `external_ref/mig_*`；GPU/Host/IB身份按既有规则 |
| Interface / Port / TerminationPoint | 功能接口、物理口及端接引用；不因名称相同而合并 | `termination_point/network_interface_period/network_port_period` |
| Cable / Connection | 线缆资产与两端连接事实是两个对象 | `cable_period/physical_connection/connection_period` |
| Typed hardware Relationship | PCIe、NVLink等有明确语义的关系 | `hardware_relation/hardware_relation_period`；不是可任意穿越的图 |
| Observation / Provenance / Change Event | 断言、来源及正式变更；三者不互相替代 | `fact_observation/observation_batch/ci_change_event`；Kickoff保留自己的审核ChangeSet |
| Revision / Release / ConsumerReceipt | 固定事实集合、上游发布和消费结果 | `revision/revision_member`；Release/Receipt由Kickoff拥有 |

资产类型不是页面固定白名单。管理服务器、GPU服务器等优先沿 `asset_type=server` + 已登记 `device_subtype/device_role` 表达；不能因为角色不是GPU就排除。PDU、UPS、Power Shelf、Patch Panel有Asset/类型概念不等于已有完整供电/贯通/0U几何能力。Rack Scale System、Compute Tray、Switch Tray、Power Shelf使用真实独立身份及containment；不压成一个普通Server，也不让每个机架内子模块重复占据Rack U。

```mermaid
flowchart LR
  P[Project / Deployment] -->|temporal assignment| A[Asset CI: Rack / Device]
  A -->|exact binding| MR[Model Revision]
  MR --> V[Variant] --> M[Model] --> F[Manufacturer]
  MR --> MT[Expected Templates / Geometry / Ratings]
  MT --> EX[Expected records: nonphysical]
  R[Rack CI] -->|Placement period| D[Device / Tray CI]
  D -->|physical containment| H[Component CI]
  H -->|Installation| SL[Physical Slot CI]
  EX -. explicit Realization .-> H
  D --> I[Interface CI]
  H --> I
  D --> PT[Physical Port CI]
  H --> PT
  I -->|explicit port_id| PT
  TP[TerminationPoint] -->|typed reference| I
  TP -->|typed reference| PT
  CN[Connection] -->|A / B| TP
  CN -->|optional cable_id| CB[Cable CI]
  CN --> REM[Remote endpoint: same canonical IDs]
  REV[Immutable Revision members] -. pins exact versions .-> A
  REV -. pins exact versions .-> CN
  REV -. pins exact versions .-> H
  REL[Kickoff Release] --> REV
```

箭头表达引用/类型关系，不是实物走线或流向；一个TP引用相应Interface或Port，不要求同时引用两者。组件可递归归属；所属Host由捕获的父链解析，不写第二个Topology主身份。远端可能跨柜，但必须属于本次可授权读取的工程范围；不可见端点不泄露名称/型号。

## 3. 字段字典与必需语义

[RACK-CONSUMPTION-FIELDS.csv](RACK-CONSUMPTION-FIELDS.csv) 逐字段列明：对象、现有Schema、字段、类型、单位/精度、枚举/const、wire required、消费条件、null/unknown、数据所有者、权威、事实层、Revision、设备适用性、消费视图、按需加载、表/Domain Service/API、状态、约束及缺口。它是本文的表格附件，不是新DTO、SQL字段或通用JSONB设计。

现有Schema的字段按原OpenAPI逐项记录；条件必需继续受原Schema的 `allOf/oneOf` 约束。`NOT_IN_CURRENT_OPENAPI` 行明确是所需但缺失的能力建议，不得直接当成现有字段使用。重复出现的稳定ID/时间字段逐Schema保留，不能因为名称一样就认为版本/单位语义相同。

视图代码：`G=Rack Gallery, S=Spatial, D=Dual, X=Section, R=Room3D, A=Asset/Component Details, P=Port Mapping, C=Cable Mapping, E=按需证据`；字典中“其他G/N/W/T”分别是 Global、Network、Physical Cabling、Trace。面板和数据分组按正文映射，不能要求每个消费者加载字典全部字段。

**required仅约束该响应对象的形状，不等于让用户补填整个项目。** 核心CI/项目/Revision是身份边界；几何、模板、观测、SN、MAC按具体功能条件读取。缺深度不阻断已知U绘图，缺型号不阻断已识别设备，缺实际数据不阻断Planning。

- `null`：字段Schema允许时表示未知/未提供；不能变成0、false、默认front或19英寸。
- 省略：可选字段未返回/未展开，不证明不存在；`detail=summary` 不是完整证据。
- `[]`：只在集合范围和完整性已知时表示空；分页未读完或能力不可用不是空集合。
- `valid_to/recorded_to=null`：相应时间轴开放上界，不是未知时间。
- `unknown`：仅使用现有枚举允许值；当前Placement没有unknown面，不能私自把unknown塞入正式Schema。
- `SOURCE_UNAVAILABLE / NOT_OBSERVED / EXPLICIT_CLEAR`：沿既有ValueState分开，不因采集失败或未返回字段而清空事实。
- 数量是整型记录/组件计数；实际U采用0.5U精度；mm/byte/bit/s/W/VA/V/kg/inch分别保留。未提供测量精度时不得称测绘准确；型号尺寸也不是现场实测。

## 4. 三类数据与四种事实状态

| 数据类别 | 内容/权威 | 版本 | 禁止行为 |
| --- | --- | --- | --- |
| Model Data | 制造商/配置/固有尺寸/额定功率/能力/Expected Template；CMDB Catalog | 精确已发布ModelRevision+模板path+source evidence | 把项目U位、VLAN、IP、现场SN、实际硬件状态写入模板；读catalog latest补历史 |
| Project Planning | 项目实例、审核角色、已确认落位、计划端口和端接；Kickoff经CMDB领域服务正式写入 | AssetVersion/typed periods + CMDB Revision；有发布则另引Release | 用模板覆盖已识别准确来源；型号缺失阻断已有设备/连接展示；把角色名猜成Fabric身份 |
| Actual Engineering Facts | 现场安装、实物组成、接口映射、实际端接、实施观测；获准Fabric/Provision/人工生产者经CMDB权威解析 | 各自双时态事实版本及新CMDB Revision | 直接覆盖Planning/Expected；模型候选、写入receipt或执行成功直接等于正式verified |

三类是**数据所有权/用途**分类，不是再造三个fact_state。现有四状态仍为 `planned / expected / observed / verified`；`verified`要求授权核验记录，不自动等于独立Acceptance通过。FactState、设备Lifecycle、接口oper_state、完整性、Freshness独立。

Expected数量来自确切模板和quantity；registered物理数量按唯一Component CI计数；observed/verified数量按事实层分别统计。MIG GI/CI、模板、预期槽位与同一组件在两个视角中的重复出现均不增加物理GPU数量。未知实际数量不能显示0。

## 5. Geometry / Placement 冻结语义

- **型号柜高**读取 `specification.infrastructure.rack_height_u`；`specification.height_mm` 是外高，不能互换。设备 `specification.u_height` 与Placement `u_height` 分别是型号固有占高和实例登记占高；存在明确例外时保留差异/原因。
- 型号外宽/外深与 `mounting_width_inches`、`usable_depth_mm`、`rail_depth_min_mm/max_mm` 不同；载荷额定值也不是现场称重。只有适用字段已知才能做对应比较，不能将外深当可安装净深。
- U1在底部；内部区间统一 `[u_start,u_start+u_height)`，绘图坐标是纯派生。按所有有效登记竖向区间的并集算占用；Front/Rear/Spatial重复出现不重复累计。柜高未知则未占用U、占用率与越界判断未知，仍可列出已知位置。
- `mounting_face=both` 表示两面占用语义，**不是已知full-depth**；反之full-depth几何必须有独立事实。未知面不默认front。Rear深度从rear基准读取；未知对齐/深度不能判净空通过。
- 正式Placement当前U start>=1且height>0、0.5步长；0U侧挂和未知面/高度尚不能由该对象完整表达。它们保留为未定位/0U待映射对象，不伪造成1U，不从设备目录丢失。未来只扩展所属CMDB领域，不在Topology建立隐藏位置表。
- 机柜实际测量、设备实测与型号几何不互相覆盖。没有显式来源/精度/坐标系的x/y/z不得成为施工坐标。
- 草稿、相机、分解、缩放、示意布局均为用户展示状态；本契约没有新增安装写入、ChangeSet审批或几何编辑API。

## 6. Mapping 的合法路径

1. Device CI → 捕获版本的Component父链/Physical Slot/Installation；Expected结构在独立分支，经Realization才对应实物。
2. Interface.owner_asset_id/component_id → 捕获的Port（明确 `port_id`）；未映射保留未关联，不按相同端口名补关系。
3. Connection.endpoint_a_id/endpoint_b_id引用TerminationPoint；按其类型解析Interface/Port。TP CI与对应类型CI的别名语义沿现行实现，不能把任意endpoint UUID直接当物理Port。
4. Connection可关联Cable，Cable可未知；无Cable仍能显示正式双端Connection，不创建虚构线缆。一个Cable的多段/多芯/Breakout不凭Connection数复制成多根实物。
5. 对端保持Device/Component/TP/Port/Cable稳定ID。跨柜只在当前柜定位本端，并给出真实远端跳转；无落位远端仍显示设备/端口，不要求Cable登记机柜。
6. 选中线缆的引导线表示关联，不表示线槽、实测路由或毫米长度。无端口面板锚点时使用编号索引。
7. PortTemplate.connector/breakout_modes描述能力；启用模式、父子Port/lane、实际Connector、面板坐标必须有实例事实。不能选择所有能力备选同时实例化。
8. Patch-through只有拥有明确端点、关系类型、时效和证据的正式领域模型后才能贯通；当前无完整实现，停在已知端口，不借普通`connected_to`或LLDP越过交换机。

## 7. 对象来源与现有实现映射

以下状态指结构/服务/读契约能力，不是客户数据已齐或页面已验收。READY也不能证明当前某个项目有该对象。列出的现行文件均在 `services/api/internal/cmdb/`；API均以 `/api/v1` 为前缀。

| 对象/状态 | 现有表与Domain Service证据 | 现有API与固定版本读取 | Kickoff输入 / 后续生产者 |
| --- | --- | --- | --- |
| Asset/项目关联 **READY** | `ci/asset/asset_version/project_ci_assignment`；`assets.go`、`assignments.go`、`planning.go` | `GET /cmdb/revisions/{revisionId}/assets`；`revision_assets.go`；历史显示增强字段不等于都已齐，见G01 | 已审核设备和唯一项目身份；Fabric/Provision新增实际身份需IRE，不新建重复Host |
| Model/Profile/Templates/Binding **READY**，历史目录标签 **INCOMPLETE** | `model_revision/infrastructure_profile/*_template/model_binding_period`；`catalog_read.go`、`model_binding.go` | `GET /cmdb/revisions/{revisionId}/model-revisions` 精确模板；普通catalog identity API不能补作历史标签 | 审核资料匹配已发布Revision；缺型号保留准确来源；未来实物差异独立 |
| Placement **READY（正U、已知面）**，完整空间 **INCOMPLETE** | `rack_placement_period`；`placements.go.applyPlacement`；迁移23及后续44规划容量可空修订 | Q5 placements；`revision_engineering.go` placements；`GET /cmdb/racks/{rackId}/geometry`为as-of，非无条件历史补值 | 已审核rack/设备/U位；未来现场安装写observed。规划容量未知仅not_evaluable |
| Physical Composition/Realization **READY**；完整安装读侧 **INCOMPLETE** | `hardware_component_period/hardware_slot/component_installation/component_realization_period`；`hardware.go`、`installations.go`、`realization.go` | Q5 mapping使用`CmdbHardwareComponent/CmdbPhysicalSlot/CmdbComponentExpectationStatus/CmdbComponentRealization`；不是名称相近的consumer DTO互换 | 模板提供Expected；Provision真实清单经解析采纳后提供Physical；具体安装固定读侧G07 |
| Port/Interface **READY**；完整TP/Breakout/面板 **INCOMPLETE** | `termination_point/network_port_period/network_interface_period`；`endpoints.go.applyEndpoint` | Q3 `view=ports`、Q5邻接；Revision engineering interfaces/ports；完整TP固定读取见G06 | 已审核源端口可unknown capability；后续Fabric/Provision补实际component→port、MAC/运行证据 |
| Cable/Connection **READY（基础双端）**；缺端/贯通 **INCOMPLETE** | `cable_period/physical_connection/connection_period`；`cables.go.applyCableProfile`、`connections.go.applyConnection` | Q3 Connections/精确成员；Revision engineering cables/connections | 端接表、已知介质/长度；未来现场核查与LLDP各保留语义；不是互相覆盖 |
| PCIe/NVLink关系 **READY（支持类型）**；通用domain/IB Fabric/patch **INCOMPLETE** | `hardware_relation_period`；`relations.go` | Revision engineering relationships；捕获typed period，不全关系BFS | 型号不能伪造实物互联；未来Provision/Fabric按权威矩阵富化 |
| ExternalRef/MIG **READY（已有作用域/历史域）**；全量固定版本消费 **INCOMPLETE** | `external_ref/mig_*`；`identity.go/mig.go/lookup.go` | Revision external-refs；MIG实际固定section读侧G07；live GPU lookup不是旧Revision数据 | 规划无实际SN可用；GPU UUID、BDF、DCGM、IB GUID由对应发现源供给 |
| Observation/Provenance **READY（断言账本）**；Freshness/统一Confidence **INCOMPLETE** | `fact_observation/observation_batch/field_authority_policy`；`observations.go/policy.go` | 现有typed Observation和消费者observed_facts；不能把候选账本当正式观测层完成 | 文件证据由服务端解析；Fabric/Provision以获准源提交，不授予模型写事实权限 |
| Revision **READY**；正式发布装配 **INCOMPLETE** | `revision/revision_member`；`revisions.go.applyRevisionCapture` | manifest、typed engineering、模型与别名固定读；正式`/cmdb/projects/{projectId}/topology-input`依赖Release reader | Kickoff捕获准备版本；正式Release/Receipt由Kickoff，后续两生产者不得伪造Planning交付 |
| Power Outlet/PowerConnection/测绘坐标 **INCOMPLETE** | 目前无完整对应运行领域与固定读映射；PDU Asset/PSU Component/型号额定值不是替代品 | 当前`TopologyRack.power_connection_state`仅`unavailable`；没有假造新API | 已有项目资料可以保留审核值；正式关系待各所属领域最小补齐；不提前做电力/监控产品 |

## 8. 固定Revision、Snapshot与消费一致性

- 用户范围是账号→项目工作空间；内部Tenant不由客户端任意扩大。所有读请求先复查当前授权，再读取对应Revision成员；两个端点独立授权。历史快照不是历史权限通行证。
- 一个操作组固定 `project_id/deployment_id + cmdb_revision_id + snapshot_hash + stage + release_id（若有）`。所有模型、组件、别名、落位、端口和连接使用manifest中的typed版本引用，不混入live/as-of查询当前值。
- `valid_at`决定工程有效切片，`known_at`决定已知历史切片；`observed_at/received_at`不是两者替代。每CI的整数revision、Placement revision、Model Revision、项目CMDB Revision、Kickoff Release是不同版本轴。
- 当前正式事实后来被纠正，旧Revision内容不变；按当前事实读侧的recorded_to关闭不能改变原内容hash或把新名称/安装关系塞回旧快照。捕获标签不足时明确缺口，不补latest。
- 分页游标绑定项目、用户授权、Revision、操作、根对象、网络范围、筛选、limit；成员selector保留原始范围。改变条件清掉旧cursor/ref，不能删掉服务端绑定检查来掩盖前端状态错误。
- 一次响应按section分页；Gallery summaries、placements、components、ports、connections不共享一个游标。不因当前页只有12柜/25连接就声称项目只有这些对象。
- 当前Planning准备Revision可独立绘制。正式Release采用已有JSON Schema；`release_id/release_type/schema_version/tenant_id/project_id/deployment_id/source_module/source_object_id/source_revision_ids/cmdb_revision_id/snapshot_hash/created_at/created_by/provenance_refs/readiness_summary/payload.asset_set_hash`沿原Schema（UUID、UTC时间、SHA256、固定`topology_input`等），不在本文创建新字段。source revisions不是页面摘要hash。
- Fabric/Provision正式阶段引用其合格交付和新固定版本，不把Planning复制后改标签。比较固定左右版本并按字段覆盖开放；没有实际数据不是设备缺失，不能自动裁定验收。

## 9. 数据所有权与富化矩阵

| 字段域 | 正式所有者 | Kickoff当前输入 | 后续Fabric / Provision | Topology行为 |
| --- | --- | --- | --- | --- |
| 资产/别名/项目关联 | CMDB Identity/Assignment + Project | 已审核实例、规划键、身份候选 | 获准发现、实物解析 | 引用同一CI，不以名字复制 |
| 型号/固有几何/额定电力/模板 | CMDB Catalog | 型号复用、候选经人工审核发布 | 只提出差异/新配置候选 | 读精确Revision；不覆盖型号 |
| 计划安装/端口/连接 | CMDB Facility/Connectivity | 审核资料及差额补录 | 与实际独立对照 | 当前Planning可读，不要求观测到场 |
| 现场安装/硬件/端口映射 | CMDB对应领域 | 有明确现场证据才可按权威规则输入 | Fabric网络事实；Provision硬件/接口事实 | 显示Actual及缺口，不代替领域采纳 |
| MAC、接口运行状态、LLDP | CMDB获准Observation与解析 | 资料中MAC只是匹配证据 | Fabric/Provision对应采集源 | 不用LLDP造Cable，不用无观测判down |
| IP地址分配 | CMDB唯一IPAM | Fabric场景导入正式提交 | 只走获准IPAM流程 | 读接口绑定/固定版本，不把IP放根设备 |
| 软件目标/实际版本 | Provision目标权威；CMDB存实际观测 | Provisioning场景解析目标引用 | Provision实际发现/安装回写 | 目标不标成已安装，不展示凭证 |
| Confidence/Freshness/核验 | 候选所属域/获准字段策略/核验所有者 | 候选信号和人工判定 | 源时间/策略/证据，不能自授verified | 分开显示，未知不补绿/100% |
| 布局/相机/示意坐标 | Topology展示层 | 无CMDB写入 | 无 | URL/局部状态；不生成事实 |

来源/证据保留供对象详情按需查询，**不是默认画布上的大段文字、重复状态卡或全页加载依赖**。主页面首先显示人能读懂的机柜、设备、部件、端口和连接；版本/问题只在影响当前操作时精确提示。

## 10. Rack 各表达与其他四视图的消费子集

| 表达 | 首次必要数据 | 操作后加载 | 缺项行为 / 不加载 |
| --- | --- | --- | --- |
| Gallery | 授权Rack ID/名称、确切柜高（可未知）、占用并集、独立设备/服务器/交换机/Expected GPU统计、有界Placement预览 | 搜索命中实际资产→所在柜；进入单柜 | 不为每个缩略图请求全组件/端口/Cable/证据；预览partial不改统计分母；缺型号不画假52U |
| Spatial Workspace | 单柜身份、完整已分页落位、型号已知尺寸和安装面、设备目录、唯一选择 | 选设备/组件→详细规格；选端口/连接→精确双端 | 宽深未知用开放参考边界；不显示虚构内部零件/净空，仍画已知U |
| Dual Elevation | 与Spatial同一落位集合和U刻度，front/rear共享稳定身份 | Rear请求选设备端口索引/端接；Front请求资产详情 | 不重复统计，不把端口索引画成真实型号热点；未知面不当实装front |
| Section | 柜/设备深度、可用深度、安装面/对齐/导轨，逐项已知能力 | 选设备读适用尺寸/例外 | 缺深度用未定界区间；没有rail/门位置不判可维护净空 |
| Room 3D | Gallery同版本摘要和有界条带；示意模式只要稳定身份/已知U | 选柜共享单柜详情，选设备共享同一CI | 真实坐标模式需§11完整输入；无坐标仍可示意，不混用单位 |
| Asset/Component Details | 已选CI、具体类型/型号/别名、Expected/Physical独立结构 | 适用Slot/Installation/Realization、软件/证据 | 不从GPU名称推CPU/NIC组成；无实物数据不把Expected当实际 |
| Port Mapping | 已选Device/Component、登记Interface/Port/TP | 明确Port→Connection/Cable/Remote | 能力/配置/运行速率分别显示；不全项目下载端口 |
| Cable Mapping | 当前设备/端口或精确member selector的一页Connection、可选Cable、两端 | 远端对象/机柜、物理追踪、完整来源 | Cable无机柜不是错误；跨柜不在本柜造远端坐标 |
| Evidence | 当前选择ID、确切版本、适用Provenance/原始核查引用 | 显式打开才读完整来源/事件 | 记录时间不冒充实物采集时间；无TTL不造Freshness |
| **其他：Global** | 复用Rack/Device ID、实际位置组织、摘要/落位索引 | 启用关联层再查组间束和局部矩阵 | 不加载完整单柜几何/组件/端口 |
| **其他：Network** | 复用Device/角色、明确网络范围、兼容关系聚合、准确成员ref | 束展开Q3；选设备端口；GPU域专用组件/关系 | 不按共同unknown推同Fabric，不读全柜安装与证据 |
| **其他：Physical Cabling** | 复用Port/TP/Connection/Cable/位置引用的矩阵统计 | 精确单元格→成员→BioFabric/PortPanel/Inventory | 总量、符合轴、窗口、矩阵外分别计数；不取全项目组件/几何 |
| **其他：Trace** | 已选真实Port/TP和精确候选Connection | 相邻合法物理段/明确贯通与相关支路 | 不加载完整机柜/全项目图，不凭普通邻接穿越交换机 |

跨视图继承的是身份、范围和确切版本，不是同一个巨型响应。没有一个“Rack全量JSON”被其他四页照单下载。查询策略继续使用共享输入契约§12，本文进一步固定字段/对象子集，不替代五种查询语法。

### 10.1 用户追加的8080消费Demo参考

2026-11-13实际浏览 `http://localhost:8080/#topology`，再进入 `#topology/rack-detail`（内嵌 `/topology/rack-detail`）；检查Spatial、双面、剖面、机柜阵列与“面板与端接”。这是展示/交互参考，不是正式CMDB字段、真实项目数据或API完成证明，不复制其16柜、42U、8GPU/10NIC等样例常量。

| Demo中合理的消费方式 | 本契约对应对象与按需规则 |
| --- | --- |
| 左侧按U排列柜内对象，中间仅当前柜，右侧当前设备业务信息 | Rack/Placement/Asset；Gallery只摘要，进入柜读取该柜落位，选择设备只读取该设备适用详情 |
| Front查设备与安装，Rear查端口和端接；切换仍选中同一设备 | 相同CI/Placement与固定Revision；Rear按设备请求Port和连接，不复制一份“背面设备” |
| “面板与端接”从设备到登记端口，再到线缆与对端 | 使用§6稳定映射；完整链Device→Component→Interface→Port仍需明确关系，不能把Demo中NIC名称当真实Component身份 |
| 剖面缺宽深/面时保留开放边界，未知净空不显示通过 | 已知Model/Placement尺寸与G02/G03；几何不足不妨碍已知U和设备显示 |
| 阵列只展示柜高、占用与资源摘要，点柜进入工作台 | Q1 Rack Summary与Q5单柜同一口径；真实计数独立于有界预览 |
| 来源/观测是详情中的次级Tab，主画布首先是设备和安装关系 | Evidence按需；不把数据来源说明、能力说明卡铺满首屏，也不为它预加载全部来源 |

Demo中的SYNTHETIC状态、缺端/过期/冲突案例只说明期望如何表达；没有对应正式事实或来源集合时，不伪造这些状态以匹配画面。正式项目没有Pod就按已有DC/Rack层级消费，不补虚构Pod。实际端口坐标、活动Breakout、供电关系与测绘Room3D仍沿§12缺项处理。

## 11. Room 3D：真实坐标与示意坐标边界

| 模式 | 必须具备 | 可展示 | 不能宣称 |
| --- | --- | --- | --- |
| 确定性示意 | 同Revision Rack/Placement稳定ID、排序和已知U；显示布局版本 | 机柜阵列、已知U条带、点击选择/聚焦、同数据统计 | XY距离/通道宽度/房间边界/冷热通道/实测深度/施工路线 |
| 审核规划坐标 | 正式room/coordinate frame、单位、轴向/原点、rack origin/朝向、适用外形、有效版本与审核规划值 | 明确标为规划坐标的房间布局 | 已实装或已测量 |
| 测绘坐标 | 同上，另有现场测量来源/时间/精度及实际事实版本 | 相应精度范围内的真实布局 | 超出输入精度的碰撞/维护/消防/净空通过 |

2026-11-16兼容扩展：已有审核规划的kickoff_room_layout通过固定Revision只读投影消费，字段见§14.2；不要求另建坐标主库。其他来源的坐标系和现场测绘仍属缺项，不因Canonical文档写过 `x_mm` 就宣称实现。示意坐标只在Topology展示状态，不能写入CMDB或与mm字段混用。真实模式不可用不阻断示意模式、Gallery和单柜U位；WebGL失败返回既有2D。原型的Three.js版本、16柜样例和历史审核数字不约束生产项目。

## 12. 缺项、冲突与最小修复清单

状态：READY=相应现有结构/服务/读取可复用；INCOMPLETE=缺字段/映射/运行实现；CONFLICT=现有表述或投影语义冲突；BLOCKED=特定精确能力缺必要输入，非整个Topology不可用。

| ID / 分类 | 具体缺口与当前证据 | 最小兼容修复建议（本轮不实施） | 只影响哪些能力 |
| --- | --- | --- | --- |
| D00 **INCOMPLETE** | 原稿`topology(1).md`未归档；当前只有`topology.md` | 确认原稿对应或补归档后对照差异；不伪称已读 | 原稿逐字一致性，非已知字段整理 |
| G01 **INCOMPLETE** | `CmdbPinnedModelRevision`有model_id/variant_id，无完整捕获的历史厂商/变体标签；普通catalog/live asset摘要不是快照事实 | 复用已捕获绑定/型号ID；有需要时在现有Revision读投影补确切目录引用/捕获标签；不建第二型号库 | 历史完整目录名称；身份/几何已知值继续消费 |
| G02 **INCOMPLETE** | 型号width/depth/usable/rail range已有；机柜/设备实测几何、导轨安装基准、精度/门净空无完整typed领域API | 先消费型号已知规格；仅为真实需求给现有Facility/Hardware补类型化实例断言、单位/来源和固定捕获 | 精确空间/净空；不阻断已知U |
| G03 **INCOMPLETE** | `CmdbPlacement`只有front/rear/both、正height；无unknown face、0U侧挂或独立full_depth | 保留不完整来源/未定位对象；将来最小扩展既有Facility对象和捕获；不把both当full_depth，不给Cable补机柜 | 0U/未知面/对面兼容精确绘制 |
| G04 **READY（既有规划源）/ INCOMPLETE（测绘源）** | 已有kickoff_room_layout坐标/朝向/房间尺寸可固定读取；现场测绘来源/精度及其他坐标生产者尚缺 | 沿§14.2消费规划空间；缺坐标保留示意，测绘待正式来源，禁止用示意回填 | 规划坐标已可用；测绘能力未交付，不阻断其他模式 |
| G05 **INCOMPLETE** | PortTemplate connector/breakout能力已有，实际启用lane map/实例Connector/型号面板锚点无完整模型 | 读取已登记Port；后续由Fabric与CMDB端点域补活动配置和真实映射，素材按ModelRevision绑定 | 精确端口面板/Breakout；编号索引可用 |
| G06 **INCOMPLETE** | 正式TP身份存在，Connection可引用；Revision engineering未提供独立完整TP section/名称时态捕获 | 在现有Revision/消费者section最小补捕获与读映射；仅ID不应作为可变名称历史替代 | 完整固定TP详情；已可解析Connection继续显示 |
| G07 **INCOMPLETE** | `installations_ref`、MIG等有捕获；现有Revision engineering discriminator无installations/MIG，Expected interface/port也未完整导出；不同slot/expectation DTO不能互换 | 复用既有typed FK和DTO，为确需的现有读侧补section；明确`CmdbPhysicalSlot`与`CmdbTopologySlot`、两类Expected DTO适用路径；不去读live填旧版本 | 完整Mapping/组件安装/动态资源历史；不影响基础物理计数 |
| G08 **INCOMPLETE** | 当前关系投影支持PCIe/NVLink；无正式patch-through/全Fabric domain贯通 | 保留类型化已知边；新语义由对应Connectivity域最小定义后接现有读投影，当前追踪到端口停止 | 配线架穿越/明确domain；不影响已知双端 |
| G09 **INCOMPLETE** | PDU/UPS额定值、PSU组件可读；无完整Outlet/Feed/PowerConnection，Q5只能unavailable | 先显示真实型号额定参数，不伪装实时功耗；按项目实际需最小补CMDB供电关系/捕获 | 真实配电连接/冗余，非资产/几何 |
| G10 **INCOMPLETE** | Provenance有源/时间/策略；没有通用freshness评估/正式fact confidence字段；候选confidence不能提升事实 | 原时间可读，freshness未知；仅有批准字段策略才评估，候选分数单独按需保留 | 新鲜度/可信度结论，非连接存在性 |
| G11 **INCOMPLETE** | CMDB有change event，Kickoff有独立ChangeSet；正式事实并非普遍带change_set_id | 保留已有事件/来源引用；若界面需历史链，在现有read projection补可空引用及可查目标，不造ID | 完整变更追溯；不影响事实显示 |
| G12 **INCOMPLETE** | CPU/DIMM等component_type存在，不等于容量/核心数/实测尺寸等已存在强类型Canonical字段 | 已有ModelRevision适用参数先复用；确需实例参数时扩展所属硬件typed schema/观测与捕获，不塞一包JSONB | 部件详细参数，非已有结构树 |
| G13 **READY（本轮修复）** | `revision_engineering.go` placements旧投影曾固定写`u_validation=passed` | 已改为捕获柜高缺失时not_evaluable；已知容量沿正式领域约束；不回写历史Placement | 未知柜高不误报通过，也不禁止已知事实绘图 |
| G14 **CONFLICT** | 历史Canonical举例含x/y/z/rail；实际Placement wire无这些字段；旧文有“未知型号阻断精确发布”不能变全局展示门槛 | 本文区分目标/已实现；冻结schema不动，缺项按能力降级；几何缺失不阻断已有Planning | 防止实现擅自用不存在字段或新增入库门禁 |
| G15 **INCOMPLETE** | 正式Topology Release reader尚未完成应用装配；准备Revision可读不等于正式Release消费已验收 | 仅在正式发布任务中接既有PublishedReleaseReader、核对精确Release/Revision/Receipt；不假造发布 | 正式发布消费，不阻断准备态规划 |
| G16 **INCOMPLETE** | 正式Connection两端非空；缺端可能是TP映射缺失，也可能仅在未提交导入/Observation里；当前缺端0不等于全资料无异常 | 明确正式物理记录与待解析来源两个集合，已有关系正常消费；需要时接既有来源查询，不放宽双端FK | 缺端原记录审阅，不造半条正式Connection |

## 13. 可冻结的验收条件与本次交付界限

确认后，任何实现必须满足：

1. 同一设备跨Gallery/Spatial/Dual/Mapping及其他工作区保持同一CI和固定Revision；没有名称近似重绑定。
2. 相同Rack的Gallery占用/数量与完整单柜集合一致；分页和预览不改变全柜并集/分母。
3. model/expected/project planned/actual互不覆盖；NVL72子设备、GPU物理CI与MIG数量口径清晰。
4. 确认half-U不舍入、both不重复计数、0U/未知面保留、深度/导轨未知不判通过；空缺不生成默认柜高。
5. Mapping每一步能引用真实对象；没有Component→Interface关系时明确缺口；无Cable记录不妨碍正式Connection显示；跨柜引导不产生假落位。
6. Release、manifest、所有section/游标绑定同版本；新观察/型号升级不能改变旧图；无资格的Actual/比较不由Planning伪造。
7. 其他四视图只加载本文列明子集，完整机柜消费不是全项目巨型响应；来源详情按需，默认不堆文字。
8. 后续性能验证固定当前真实Revision与实际操作；优化前后对象/成员/计数一致，不以历史Synthetic Fixture或裁剪结果冒充通过。

本次仅有文档/字段字典的静态一致性检查；不执行业务测试、迁移、造数据、生成客户端或页面验收。字段存在性由当前Schema与对应领域代码/迁移核实；没有以历史样例替代正式项目数据。**请用户确认本契约及D00原稿对应关系后，再进入缺项最小修复和性能实现；本轮在此停止。**


## 14. Planning 机柜消费实施基线（2026-11-13）

Topology OpenAPI v1.3.0落实已有契约，未修改冻结CMDB核心模型。字段字典同步至571行：543个现有/嵌套/Release字段，28个明确未建模需求。新增的是只读摘要，不是工程事实主库。

- 新增 `GET /topology/context`，一次读取授权/Revision/生命周期与网络范围目录。数据查询只携带轻量同版Context，不再每次重算全项目网络范围。客户端统一缓存；授权变化仍隔离/清理。
- Q1 `view=racks` 只返回分页机柜摘要及有界Placement预览，补充实际登记GPU/端口计数；预期GPU保持独立。Q5单柜Placement节点补充精确端口数与物理组件分类计数。均由同版typed成员计算，预览截断不改变总数。
- Q3 `view=ports&asset_id` 分页设备端口，`port_id`可精确恢复深链接；`port_summaries`给出完整范围内连接数及显式Interface ID，`interfaces`只回传本页真实映射。选择端口后才加载分页Connection/Cable双端；选中线缆保留同一Connection ID。组件/Expected/Slot/Realization沿已有Q5分区读取。
- 工作台遵从8080参考：柜内对象树、Spatial/Front/Rear/Dual/Section、右侧七类设备信息；跨柜/端口选择由稳定ID驱动。Gallery/Room仅摘要；Room使用Three.js按需渲染示意布局，无实测坐标声明。设备深度/导轨/实际端口面板坐标缺失时，不伪造装配净空/面板位置。
- 安装草稿只保存在浏览器，按Project+Revision+Rack隔离，支持0.5U移动、撤销、保存与SVG导出；不是CMDB写命令，也不改变规划事实。精确安装关系仍由已有CMDB领域服务管理。
- SQL保留授权与固定版本关联；窄列选择/分页后展开明细，适用CTE可内联。迁移00048只增加Revision/section相关统计并ANALYZE，纠正错误估算导致的重复扫描，不增加资产字段。CMDB Placement已知柜高才能给出U校验通过；缺柜高返回not_evaluable。

G02–G12、G14–G16中未提供的实测坐标、Full-depth、0U、实际Breakout/面板锚点、供电端接、MIG/安装完整固定读侧、通用Freshness及正式发布装配仍按§12登记。已知Planning资产、U位、模板和连接不因此被阻断。不宣称未来Fabric/Provision数据生产或一万条关系生产SLO已完成。


### 14.1 8080画布样式与端接联动（2026-11-13）

用户明确要求直接复刻本地8080机柜Demo的五种画布和交互。本次复用其绘制语法与材质配色：蓝灰柜架/服务器、青绿交换机、紫色选择/端接、浅蓝网格、平行透视参考面及开放剖面。`rack-canvas.css`仅作用于机柜SVG绘图材质，不定义第二套页面控件/Design System；AppShell与共享Button/Tabs/Input继续沿全局规范。

- Spatial、Front、Rear、Dual、Section按真实柜高/U位绘制；不复制42U、合成设备或固定端口数。设备类型决定中性类别符号，不冒充厂商精确面板。原型中未知深度/坐标的示意边界保持明确。
- 画布背景可拖动，缩放/适配/聚焦/选中分解/侧面参考切换/占用U导航联动；正背面和双面保留同一稳定CI、Port及Connection。柜内树/范围导航保留真实机柜，不新增Pod。
- 选择Port按现有Q3读取其真实Connection成员；选择Cable精确读取其双端。画布只画当前选择的端接引导线，点击线可定位相同Connection详情；柜外端点卡片用真实Rack/Asset/Port ID跨柜定位，未知位置转既有布线视图，不伪造本柜位置。分解/安装面的显示偏移同步端点锚点，A/B不表示业务流向。
- 背面是登记端口索引。当前所选设备按页加载，画布显示适合设备高度的索引窗口与完整端口总数，余下端口仍在右栏分页，选中页外Port以精确查询补入。没有型号面板锚点时不假造实际插口坐标；不全项目加载端口或线缆。
- 空间叠加仅根据已有Placement的U并集表达未占用区间；不标记已核实可用。实际尺寸比例不截成默认满深度；未知Full-depth不由both安装面推导。
- SVG导出内联当前计算后的材质、字体、线型及视图尺寸，保留当前版本/规划/草稿说明，不因下载后缺少CSS而改变外观。

本次无新增API、数据库结构或写入命令。真实来源仍是既有Topology v1.3正式读投影；本节新增的是绘图与交互映射，不改变冻结CMDB核心模型或上游补录要求。


## 14.2 Room 3D 规划空间消费（2026-11-16，OpenAPI 1.6.0）

原Q1 RackSummary增加可选typed spatial，完整字段级映射、单位、原点、朝向、缺失处理及查询边界见`contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md`§14.2及字段字典TopologyRackSpatial行。CMDB已审核来源→捕获asset_version→分页摘要→Room3D；不直接读取Kickoff计划，不读取live资产替换历史。

- 已知布局按米制位置与锁定型号外形展示；planned标为规划布局，不能当作实测。不同坐标系独立选择，不猜同房间同坐标系。
- 缺坐标单独示意；缺外形仅外形示意，不阻塞已知位置。房间尺寸一致才画规划边界；未知朝向不画确定面向的设备条带。
- Gallery/Room分页、稳定ID选择、入单柜及原控件保持；页面布局操作不写CMDB。没有引入测绘/碰撞/走线路径/配电领域能力。
- 本扩展取代§14早期“Room仅示意”的实现结论；原测绘、0U/full_depth及真实面板锚点等未解决缺项保持。

## 14.3 整柜系统与成员（2026-11-16）

参见共享消费§18。Rack是机房规划位置/容器，rack_scale_system是独占该位置的系统资产，成员通过捕获父ID和模板路径关联。Inherited Rack只用于范围与目录，不代表已登记U位。Dual/Section不使用排列算法猜内部安装；Mapping允许通过明确父链读取成员Expected/Physical组件，各层语义继续分开。Room真实规划空间依然按原spatial契约；缺整柜外形时标示意外形，不偷用空柜尺寸。

新增字段字典14行（599行）。型号assembly_templates定义预期子设备，不是PhysicalComponents或硬件发现。外部网络用途须显式声明；未提供用途的电源架/内部交换托盘不自动变成现场端接采购。只有Model Revision明确的u_start/u_step才生成子设备Placement；仅有u_height不能猜起点。

## 14.4 NVL72 专用单柜展示分支（2026-11-16，用户授权新增）

- 识别只使用当前Rack Detail捕获的`rack_scale_system`资产及锁定Model Revision的`compute_platform=gb200|gb300`。不通过名称、GPU数量或机柜尺寸猜测。其他机柜沿原RackCanvas/交互，Gallery和Room原查询/布局不变。
- 单柜以System→显式parent_asset_id成员组织，计算托盘、NVLink交换托盘、电源架、管理交换机分区；数量来自本柜真实节点，型号预期数量单列，Expected GPU与登记GPU分开。未知子型号不复制根型号。
- Spatial/Front/Rear/Dual/Section共用稳定成员选择。只有成员完整登记有效U位且型号提供柜高时才绘制U刻度；否则采用明确标记的组成示意，分区次序是呈现层，不是内部安装坐标。已有精确外形按锁定根型号消费，未知尺寸不替换为通用52U或其他OEM。剖面缺深度为开放边界。
- 后视端口是按需登记索引，不是实体面板坐标；只绘制已选择的真实Connection关联，远端沿原稳定Asset/Port/Rack与项目路由跳转，A/B不暗示流向。厂内NVLink/管理端接未登记时不造线，不把装配包含关系画成网络边。
- 同一项目/授权/Revision查询上下文，精确根Model Revision只按需读一次；不新增Topology事实API、数据库或平行DTO。型号详情、成员详情、端口/线缆分页与来源继续复用现有组件/操作。缩放/模式/选择可恢复，不写CMDB；普通机柜草稿功能保持，专用组成示意不提供虚构U位拖拽。
- UI需求映射：原rack-visualization§4.2/4.3/5、本契约§6/§10/§14.3、全局Design System/Component Stack；本节是新增消费者展示说明，不修改CMDB或Topology HTTP字段/版本。实测截图与验收记录见docs/qa/topology-nvl72/。

- 右侧详情按对象组织：整柜看概览、网络、配电与冷却、安装与空间；计算托盘看组成、接口与装机；NVLink 交换托盘看柜内互联与管理；管理交换机看端口、对端与设备信息；电源架看供电和管理。起始 U 位及模板占高与单柜画布共用解析，分开呈现项目规划、型号预期和正式落位。整柜供电预算取固定整柜资产上已确认且带单位的项目数据；电源架和 PSU 额定输出取精确型号，或取精确整柜模板的每架预期并明确归因。柜内外端接沿原分页查询，依据按需查看。未投影的设备级馈电、冷却回路、固件或运行状态继续保留缺口。

### 14.4.1 NVL72 显示缺陷修复边界（2026-11-16）

显式资产选择优先于旧owner，Port/Cable选择继续使用其真实owner。画布的有限端口预览必须保留当前Port，并按需精确读取页外选择；完整成员仍在原分页详情中。Connection锚点按所选成员而非数据库A/B先后确定；同柜已登记成员直接锚定，不复制为柜外对象。剖面按锁定型号深度/高度显示，正背面按宽度/高度；未知深度不偷用柜宽。缺GPU模板保持未知或捕获的预期数量，不显示虚假0。非系统成员仍可在本柜独立目录访问。查询错误可见，保留已捕获装配；普通机柜与所有HTTP字段/版本保持不变。回归证据见docs/qa/topology-nvl72-fixes/。

### 14.4.2 NVL72 整柜配线消费

- Topology HTTP 1.9.0 在既有 `GET /topology/connections` 增加 `view=nvl72`。`root_id` 为固定快照内的 Rack CI，`nvl72_system_id` 为该 Rack 中显式登记、绑定 GB200/GB300 型号版本的整柜 CI。以固定快照中的父子链解析成员；同柜其他对象与普通机柜保留原查询。可用 `asset_id` 将范围缩至整柜内的一个已选成员。
- 省略 `nvl72_group` 时只返回 `nvl72_groups` 和总覆盖数，`items` 为空。计数单位为唯一 Connection，按 `compute_pa`、`compute_pb`、`compute`、`north_south`、`oob`、`power_management`、`unclassified` 互斥分组。Planning 按快照内经采用的端接来源分组、明确角色或接口用途判定，禁止按设备名称或端口尾号猜平面。电源管理网络不表达 PDU 供电关系。实施态不借用 Planning 来源分组替代实际证据。
- 每组的 `internal`、`external`、`unknown`、`incomplete` 互斥。有效对端有指定 Rack 时才区分同柜和出柜。Planning 可使用该资产固定版本中明确登记、同快照可见的来源 Rack ID 补充位置上下文；不据此生成 U 位或安装面。缺 Rack 的完整端接仍可核对，缺端不充当完整端接；尚未采用或尚未入库的源记录留在 Kickoff 差额核算。一个 Connection 的双端都在本柜时只计一次。
- 提供 `nvl72_group` 后返回同一谓词的原始 Connection 成员分页，保留 Cable、双方资产、Port 及位置。按原 API 绑定授权、项目、Revision、Rack、系统、对象及分组，分页不可跨条件复用。画布只有显式选择 Connection 后才高亮并支持对端跳转。
- 正视、空间、双面与剖面保留固定装配归属和已登记几何；未知位置用组成示意。规划功率只显示固定资产版本明示的机柜负载及单位，和型号功率上限分开。速率、料号、长度取已登记 Cable 字段；缺料号或目录关联不丢弃连接。无需全量下载端口或连接。

### 14.4.3 NVL72 项目规划柜高与跨视图核查

- Topology HTTP 1.10.0 在原 `TopologyRackSummary` 增加可选 `planned_rack_height_u`。只读取 Planning 固定快照内 GB200/GB300 整柜资产关联的明确原表刻度，单位 U。无明确刻度或同柜来源冲突时省略。物理柜高 `rack_height_u`、实物外形、已登记落位和占用口径按原定义读取，不以来源标尺自动生成。
- 源文件清晰记录的托盘 U 位和高度可用于带规划标记的投影。高度也可由该成员所属的锁定型号装配模板提供预期值。来源未明确的安装面、U 位、外形、功率或端接继续保留未知，型号数据不代替正式 Placement。使用源标尺时未定位成员保持可访问。
- 机柜画布消费同一快照中确有 Rack CI 和起始 U 的规划对象。设备占高依次读取正式落位、原表、锁定设备型号和匹配的整柜装配模板。同柜只有一套已绑定型号的 NVL72 时，已明确类型的计算托盘、NVLink 交换托盘和电源架可读取唯一同类型模板的预期占高。仍缺占高时只显示原表 U 位索引。正式装配、占用和可用 U 容量继续按各自的正式数据读取。

- 普通机柜的规划目录可用同一固定快照中的审核来源 Rack CI 补齐归属。正式落位与装配父链优先。已知柜高时，原表 U 位可用虚线索引定位对象；缺柜高时保留对象列表。索引不生成安装面或 U 占用，不产生空闲容量结论。
- 从整柜进入物理布线时按同一快照的 Rack、系统、成员和端口限定范围。追踪端口凭已捕获父链取得柜上下文，端口身份不依赖已有 U 位。物理路径仍在实际端接端点停止；不将柜内装配或预期 NVLink 当作路径。
