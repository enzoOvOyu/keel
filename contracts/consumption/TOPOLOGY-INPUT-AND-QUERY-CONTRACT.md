# CMDB / Kickoff / Topology / Fabric / Provision Shared Engineering Data Contracts

## 1. Ownership

- CMDB: asset identity, model catalog, component/slot/interface/port, rack placement, physical cable/connection facts.
- Kickoff: source files, extracted candidates, review decisions, scenario readiness, immutable releases.
- Topology: read-only visualization/query projections over CMDB/Kickoff releases; no second asset store.
- Fabric (future): network Blueprint/Intent/configuration; consumes Kickoff Network Input Release and CMDB facts.
- Provision (future): installation execution; consumes Kickoff Provision Input Release.
- Auto Jobs (future): task execution engine.

## 2. Kickoff → Topology

Topology Input Release references:
- kickoff_publish_id
- cmdb_revision_id
- asset_set_hash
- placement_revision_id
- connectivity_plan_revision_id
- source_snapshot_hash
- schema_version

Contains/references:
- stable asset IDs and model variants;
- Data Center/Region/Pod/Rack hierarchy;
- planned/observed RackPlacement;
- Hardware Components and slots;
- Interface/Port/TerminationPoint identities;
- physical Cable/Connection endpoint IDs;
- fact state and verification state;
- provenance/evidence references.

Topology may build projections but may not write visual groupings/edges back as facts.

## 3. Kickoff → Fabric

Use `contracts/consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md`.
Network scenario's main user action is IP plan import and interface mapping. Fabric workspace may start after accepted release; config compilation requires Fabric-owned Blueprint/Intent and capability validation.

## 4. Kickoff → Provision

Use `05-kickoff/03-scenarios/PROVISIONING-CONSUMPTION-SCENARIO.md`.
Kickoff publishes resolved target configuration references, not job execution.

## 5. Topology query semantics

- Subgraph, Matrix, Connections, Physical Trace and Rack Detail are separate query types.
- All outputs use stable IDs and explicit typed relations.
- All responses carry source snapshot/revision fingerprint and scope.
- Every aggregate has a member query reference and counts.
- Every query can return partial/truncated status.
- Logical Trace is unsupported without actual forwarding evidence.
- 3D geometry is optional display metadata, not a physical source of truth.


## 6. Three-stage topology input contract

Every Topology response must identify its lifecycle stage:
- `planning`: Kickoff release + CMDB planned/expected facts.
- `network_implementation`: accepted Fabric observations in a pinned working revision, or the exact actual revision of a formal Fabric delivery.
- `installed`: accepted Provision observations in a pinned working revision, or the exact actual revision of a formal Provision delivery.

Every response includes:
- `stage`
- `project_id`, `deployment_id`
- `kickoff_release_id`
- `cmdb_revision_id`
- `fabric_revision_id` when applicable
- `provision_revision_id` when applicable
- `snapshot_hash`
- `generated_at`
- `fact_state` on each relevant node/edge
- evidence/provenance references

A stage can be requested before its producer exists. In that case the view remains unavailable/not-yet-populated; it must not fill missing actual data from planned data while labeling it actual.

## 7. Planned vs actual visual semantics

- Planning/Logical view renders planned/expected design facts.
- Actual/Physical view renders observed/verified facts only.
- Overlay view shows both as separate layers with different visual semantics.
- An observed edge must never visually overwrite a planned edge.
- Missing actual evidence is “not observed”, not “disconnected”.
- A mismatch is a discrepancy indicator with evidence links, not an automatic acceptance decision.
- Topology can expose filters for source stage, fact state, collection time and stale status.
- Future Acceptance/Validation consumes these facts to perform formal adjudication and sign-off.

## 8. Topology stage readiness
- Stage A is available when Kickoff Topology Input Release passes its gate.
- Stage B opens for work once an in-scope Fabric observation is accepted and recorded in CMDB. Formal Fabric delivery is still explicit.
- Stage C opens for work once an in-scope Provision observation is accepted and recorded in CMDB. Formal Provision delivery is still explicit.
- Working views pin on open and refresh. Delivery snapshots remain independently reproducible. See §30.

## 9. Snapshot consistency and stage selection
Every Topology query requires `project_id`, explicit `stage` (`planning`, `network_implementation`, `installed`) and either an explicit `snapshot_id` or `latest_accepted_snapshot=true` for initial page entry. A long-running trace/detail interaction pins the snapshot ID. The response includes Kickoff release, CMDB revision, Fabric revision and Provision revision as applicable. If a dependency changes, return `STALE_SNAPSHOT`/409 or a visibly stale response; never mix revisions silently.

## 10. V1.1 executable CMDB fact mapping (overrides earlier wire shorthand)

The CMDB fact input endpoint is `/cmdb/projects/{projectId}/topology-input` in the CMDB OpenAPI. It requires published kickoff_release_id, cmdb_revision_id and section; stage/snapshot aggregation remains the Topology API's job. Old kickoff_publish_id means the same Kickoff release_id, not another identity. Response cmdb_revision.revision_id is the requested CMDB revision; source_snapshot_hash equals its snapshot_hash. asset_set_hash fixes membership. Placement/connectivity versions are pinned members of that manifest, not separately chosen latest versions.

Section → canonical items:
- assets → CmdbAsset; hierarchy → CmdbRackHierarchyNode; model_revisions → CmdbModelRevision.
- expected_components → CmdbTopologyExpectedComponent (expectation_id, never a physical GPU CI); components → CmdbHardwareComponent; realizations → CmdbComponentRealization; slots → CmdbTopologySlot.
- interfaces → CmdbInterface; ports → CmdbPort; termination_points → CmdbTopologyTerminationPoint.
- placements → CmdbPlacement; cables → CmdbCable; connections → CmdbConnection; relationships → CmdbRelationship.
- external_refs → CmdbExternalRef; observed_facts → CmdbEngineeringFact.

Each response is a discriminated section page (items/next_cursor/has_more). Same identities and values are used by Fabric/Provision; endpoint_a_id/endpoint_b_id reference typed TerminationPoints and cannot be rewritten as interface-only IDs. Per-fact provenance/verification and valid+recorded times remain present. UI layout/coordinates cannot change these facts. Pagination never silently truncates a component graph.

Topology's own stage-aware query contract (§5–9) remains distinct: planning versus observed overlays, stage readiness, aggregate-member queries and trace evidence are produced by Topology. An absent stage is unavailable; do not add fabricated actual facts to make the CMDB input look complete.

## 11. Topology v1.2 network scopes and aggregate member summaries

The executable authority is `contracts/openapi/topology.yaml`. Existing Q1/Q3 paths remain unchanged; no second asset/relationship store or writer is introduced.

`TopologyNetworkScope` carries `plane_type`, `classification_basis`, `support`, nullable canonical `fabric_id`, independent `technology` / `protocol` / `purpose`, `source_refs` and `missing_fields`. Plane types cover Ethernet, InfiniBand, NVLink, OOB, in-band management, storage, project-defined and unknown contexts. Interface purpose and actual connection technology are classified separately. Explicit stored OOB roles may produce a **partial role context**, never a fabricated Fabric CI or proof of logical reachability. No classification uses hostname/model-name heuristics. Multi-purpose connections without explicit plane membership remain separate per-Connection sets, selectable as unresolved scope. Multiple interface purposes alone do not establish an invalid Cable or a conflict verdict.

Q1 `group_by=device` returns individual server and switch CIs. Q1 `group_by=role` can return `parent_ci_id` (actual rack CI), canonical `CmdbAsset` `member_preview` summaries and `members_has_more`. Each group preview is at most 16 assets; response groups plus previews share a fair 200-object budget. Exact aggregate counts never come from preview length. A larger group expands through the existing `group_id` and cursor contract. Full selected-asset provenance is fetched at the same Revision. Presentation groups have no fabricated CI identity.

The default Network Overview renders the role skeleton, actual rack/server markers and exact compatible connection bundles. Device Connections is a local drilldown over those same facts. Matrix/Connections/Trace contracts remain separate. Counts near bundle anchors mean Connection records, not bandwidth; member selectors retain all Cable/Relationship identities and their original undirected A/B semantics. Roles in one plane do not determine their roles in another: a business Leaf connected through its management port is a managed endpoint in OOB context.

For explicit planned wiring, the network overview starts with a complete plane scoped by technology, recorded network group and plane. Its count includes all recorded Rails and links without a Rail. An exact Rail or no-Rail scope retains its original opaque key and identifies the containing plane with `parent_scope_key`. Parent and child counts overlap. Plane bundles, asset search and exact member selectors use the same fixed Revision and plane, while OOB and other recorded scopes remain independently selectable.

NVLink consumes the existing fixed-revision CMDB engineering `components` and `relationships` pages, preserving GPU/NVSwitch CI identity and `nvlink_connected_to` relationship IDs; it never substitutes Ethernet Cable adjacency or invents a Domain. IB endpoint detail retains captured component names and port GUIDs. Logical and operational layers require their own registered facts; no VLAN/VRF/VNI/FIB or health is inferred from physical Cable records. Missing producer sources remain unavailable for later lifecycle stages, not fabricated from Planning.

All scopes, member cursors, labels and previews are authorized against the project and pinned Revision. Query caches include projection contract version as well as authorization/project/filter/snapshot context. Scope changes clear bound cursors and selections. Layout, member ordering, anchors and routing are pure presentation operations and cannot write CMDB facts.


## 12. 五工作区查询执行基线：项目 / 固定 Revision / 按需明细（2026-11-13）

本节固定后续 SQL 与前端请求优化的查询条件，不声明这些优化已实施。产品依据为 `10-topology/topology.md §3、§4.1–4.4`、`TOPOLOGY-FIVE-WORKSPACES.md §2–3、§14` 和 `rack-visualization.md §2、§5、§7`；HTTP 字段、枚举与响应仍以当前 `contracts/openapi/topology.yaml` 及其生成客户端为准。本节不新增参数、接口、领域模型或入库条件；性能优化不得改变下列集合语义。

### 12.1 共用查询条件与集合边界

- 基础范围为当前用户授权与项目固定 Revision 成员的交集。项目来自 `/projects/:projectId/...` 的请求上下文（`X-Project-ID`）；请求 `project_id`、Revision manifest 的 `project_id` 必须一致。内部 tenant ownership 保留，不要求用户选择租户。不扫描其他项目后再在前端过滤。
- 所有工作区明确传 `scope_type=project`、`project_id`、`cmdb_revision_id`、`stage=planning`；若确有 Deployment，改用 `scope_type=deployment` 和匹配 manifest 的 `deployment_id`，不混用项目级快照。初始化从现有场景接口获得 Revision 后固定，后续详情/分页/跨视图均不隐式切 latest。
- `release_id` 只在已有正式 Release 时传入；未发布的准备态仍能绘制规划，不伪造已发布来源。后续两周期只记录生产者依赖，不在当前 Planning 请求中混读 observed。
- 当前物理主查询使用 `fact_state=planned`（当前 wire 默认值）。Expected Components 单独通过已有类型化 mapping/engineering section 读取；不把 expected 组件当实际 GPU、端口或 Cable。当前 wire 不新增 `expected` / `verified` 查询枚举。
- `root_id` 是已有稳定 CI 的范围筛选；当前支持的资产/机柜范围按实际投影执行。DC/Region/Pod 未被当前固定快照捕获时，跳过不存在层级，保留未知位置对象；不得以新参数或名称推断补出层级。
- `network_scope` 只能使用同版本响应返回的 key；不凭 hostname、型号或线缆数量推断网络平面。未登记归属的记录仍属于可消费的规划事实。
- **选择不等于筛选**：`selected`、面板、相机、face、focus、布局为展示状态；只有显式范围操作才改变 API 集合。点击一个端口默认只打开对象；执行“查看该端口连接”才启用 `port_id` 筛选，并显示可清除的范围标签。
- 切换项目、Revision、网络范围、root、搜索或矩阵轴时，清除不再有效的成员引用和相应 cursor；不得携带旧成员 ref 与新条件组合。cursor/member ref 按现有契约绑定授权、版本、查询条件。

### 12.2 五工作区查询条件表

下表 API 路径均位于 `/api/v1`，`B` 表示 §12.1 基础范围；`detail=summary` 用于概览，完整来源仅按对象在同 Revision 下读取。

| 工作区 | 首屏与筛选条件 | 操作后按需查询 | 集合、计数与边界 |
| --- | --- | --- | --- |
| 全局拓扑 | Q1 `/topology/subgraph`：`B + view=hierarchy + relationship=all` 获取真实位置分组；`view=racks` 获取有界机柜/落位摘要。`root_id` 仅在用户限定真实机柜/资产时加入。网络叠加关闭时，不因位置总览去下载项目端口或精确 Cable 明细 | 搜索走 `view=assets&q=...`，命中稳定 ID 后定位；展开位置/资产目录使用返回 group/稳定 CI；开启网络关联后查询同范围 bundles；局部矩阵用 Q2；点击束/单元格用 Q3 的 `member_query_ref` 和原始 root | 资产按 CI 去重；位置分组不被网络算法改变。缺位置入未分组。范围分组/资产总量与当前分组页分别计数；边界对象不重复计入主范围资产量。当前 hierarchy 响应仍附带 bundle 信息，真正避免关闭叠加时的关联 SQL 计算是后续查询优化项，不虚构无边参数 |
| 网络架构 | Q1：`B + view=fabric + group_by=role + relationship=all`；用户选择平面时加入 `network_scope`。骨架按实际类型、角色、真实机柜组织；没有 plane 归属时仍保留未分类物理连接 | 展开组使用 `group_id`/`group_by=device` 与 cursor；设备邻域使用真实 `root_id`；束线点击用 Q3 exact member ref；成员、端口按页。NVLink 使用已有固定版本 engineering `components`、`relationships`，不套 Ethernet Cable 查询 | 聚合分别保留 network scope、fact state、介质、technology、两端角色/组及完整 selector。Connection 数与唯一 Cable 数分开；预览长度不是设备总量。搜索用独立资产结果高亮，不能从结构查询删除不匹配节点造成假断链。Logical/Operational 只消费已有明确来源，当前不冒充已实现查询 |
| 物理布线 | Q2 `/topology/matrix`：`B + axes`；API 默认 `rack_leaf` 保持兼容；Demo 布线页显式请求 `server_switch`，可切 `server_switch/server_leaf/leaf_spine/port_pair`；范围可用 root、network_scope、q。行/列各自 cursor、limit，不能先全量下载再分页 | 单元格用 Q3 `/topology/connections?member_query_ref=...`；矩阵外用 `excluded_member_query_ref`；明确查看缺端用 `status=incomplete`。设备端口面板用 Q3 `view=ports&asset_id=...`；查看端口连接用 `port_id`；BioFabric/Inventory 复用当前 exact 集合并各自分页 | `total` 为所选范围 Connection 总量；`included` 为符合轴的全部连接；`excluded=total-included`；`visible` 为本次轴窗口记录数。无记录不等于空闲。成员 selector 已含轴/介质等条件，不叠加残留 owner/port/status 意外缩小集合。BioFabric 的 Cable/Connection 多记录对应须明确；无 Cable 不伪造 CI |
| 链路追踪 | 没有起点时用有界 Q1 资产搜索及 Q3 `view=ports&asset_id` 选择登记端口（含无连接端口），不下载全图；选定真实 Port 后 POST `/topology/trace`，query=`B`，body=`from_port_id, mode=physical` | 多候选由返回结果显式选择 `candidate_connection_id`；trace cursor 只用于该起点/候选。相关支路用 Q3 `asset_id`，与当前路径分开。起点或候选变化清理旧 trace/branch cursor | 只追已有物理段；普通交换机邻接不代表可穿越。固定规划版本具有完整的无源路径段和已发布面板通道映射时，按段序追踪，可由两端发起。证据缺失时停在端口。支路记录不是下一跳/备路。缺证据 logical 返回 unsupported，不凭 LLDP/BGP 推路径，不先做全图 BFS |
| 机柜可视化 | Gallery 用 Q1 `view=racks&q=...&cursor=...` 的服务端摘要；不逐柜请求所有端口/线缆。进入真实 rack ID 后 GET `/topology/racks/{rack_id}/detail?B&view=placements`，只分页读取该柜安装记录 | 选设备后按需 `view=components/expected_components/slots/realizations&asset_id=...`；真实端口走 Q3 `view=ports&asset_id=...`，连接按 asset/port 读取。型号/几何为固定绑定 Revision。Gallery、Spatial、双面、Section/3D 共享单柜事实，不各自请求整项目 | 容量按同版本落位区间并集，不能用当前页安装数算全柜。设备/组件/预期数量分开，face 是投影而非身份；邻柜与远端连接保留稳定 ID，不能扩大为整个项目明细。缺尺寸/电力保留未知，不阻断已有安装显示 |

### 12.3 查询预算与优化实施约束

1. 项目内几千至几万条工程记录是服务端统计/聚合的完整输入，不是必须先截取的集合。`limit` 限制当前分组、轴、端口或成员页，不限制统计分母，不丢掉后续成员。默认页大小沿现有页面与 OpenAPI 预算，不能用修改成前50条作为性能方案。
2. 单条查询先限定已授权 Revision 和必要 `section`，通过捕获 FK 做集合关联；只在需要连接的查询构建连接关联。不要每处理一个 Connection 就顺序扫描全部资产、端口、落位。完整 provenance、型号模板和宽 JSON 在选页后按需展开。
3. 公共授权和版本核对仍逐请求执行。稳定网络分类/范围摘要可在服务内按授权上下文+项目/Deployment+Revision+查询版本复用并合并并发计算；有界缓存，不复制资产关系为第二套主库。
4. 共用缓存/请求键至少包含用户/收到的授权版本、项目/Deployment、Revision、Release、stage/fact、操作、root、network scope、搜索、轴/分组、cursor/limit。投影语义升级独立版本化。旧范围响应不得覆盖新范围。
5. 前端概览不预取项目全部端口、Cable、GPU 组件或所有单柜详情；同语义上下文共享，隐藏视图不主动执行重查询。搜索防抖；搜索高亮与明确缩小范围分开。
6. 优化验收对同一当前 Revision 比较：资产与原始成员 ID、全范围计数、轴窗口成员、边界/矩阵外集合均不变；同时记录 EXPLAIN 扫描/循环、API 时间与字节、浏览器可用时间。一次有针对性的前后对照，不重新验证整个 GPU/CMDB 模型。

### 12.4 当前已知差异，不新增产品范围

- 修复前公共上下文计算完整 links 且在多个 API 重复（已由§14拆出一次范围目录、§15修复读侧重复扫描）；当前资产/端口 CTE 的错误行数估计与嵌套循环已出现百万级无效比较。下一步优先按上述集合边界优化 SQL、统计与公共结果复用，不能靠事实截断提速。
- 修复前布线搜索保留旧 member ref 会返回409（§15已清理失效选择、保留精确成员）；owner/port/status 与矩阵条件未统一，四种表达不能保证相同有效集合。这是现有前端状态缺陷，按 §12.1、§12.2 修复，不删除服务端成员范围绑定。
- 当前 hierarchy 未有按需完全省去 bundle 计算的 wire 开关；上层位置捕获、正式 Fabric membership、Logical/Operational 来源及发布 reader 接线沿现有缺口台账处理。需要 wire 扩展时先修改现有 OpenAPI，再生成客户端；本节不视为批准一个未定义参数。
- 本轮只固定 Planning 查询执行条件，不声称未来两周期生产者、正式 Acceptance 或新增工作区已经实施；不变更冻结的 CMDB 核心模型。


## 13. Rack-first canonical consumption review package

The user-requested field-level Rack consumption contract is `contracts/consumption/RACK-CONSUMPTION-CONTRACT.md` with its single dictionary attachment `RACK-CONSUMPTION-FIELDS.csv`. Status is **0.1.0-review, awaiting user confirmation**, not an approved new HTTP API. It maps existing canonical objects and actual services to Gallery/Spatial/Dual/Section/Room3D/details/mapping and marks the four other workspace subsets. §12 lists exact missing/contradictory capabilities; no missing geometry/model/observed source becomes a new global Planning display or ingestion gate. Existing OpenAPI, frozen CMDB identities and typed history remain unchanged. The 8080 demo is presentation reference only.


## 14. Rack-first Topology v1.3查询实施

本节落实§12–§13，不另造资产模型。正式OpenAPI：`contracts/openapi/topology.yaml` v1.3.0。

| 请求 | 固定集合与响应边界 |
| --- | --- |
| GET /topology/context | 当前授权项目+精确Revision/Release/阶段，一次计算可用网络范围；不得用assets?limit=1替代。数据响应Context不重复范围目录SQL。 |
| Q1 subgraph?view=racks | 独立游标机柜摘要：设备/服务器/交换机、Expected GPU、实际登记GPU、端口、占用U；有界落位预览仅用于缩略图。q可搜索柜及柜内设备/型号/序列号。 |
| Q5 racks/{id}/detail?view=placements | 仅所选柜的真实落位和设备。节点的port_count/component_counts是完整计数，不依赖当前端口/组件页。 |
| Q3 connections?view=ports&asset_id=... | 设备端口分页；port_id精确查询；同页port_summaries给出精确连接计数/显式Interface ID，interfaces给出对应正式接口。不得用本页Connection条数代替端口连接总数。 |
| Q3 connections?port_id=... / connection_id=... | 精确连接成员分页和双端位置/设备/端口/Cable。选择后才读取；跨柜跳转沿location.rack_id，未知位置不伪造当前柜。 |
| Q5 typed mapping sections | 选中设备后按分区读取Expected/Physical/Slots/Realization；模板不变成实物。 |

共同版本、授权、游标绑定及异常语义沿现有契约。查询缓存包含授权版本、项目、Revision、筛选和窗口；分区加载不等于截断事实。Migration00048仅为捕获成员相关统计，结合窄列/可内联连接消除错误估算的重复扫描。没有新增CMDB业务字段、复制表或全量图下载。

交互与字段缺项以`contracts/consumption/RACK-CONSUMPTION-CONTRACT.md`§12/§14为准；模型额定电力不等于实际负载，Room示意坐标不等于现场坐标。


### 14.2 Room 3D 空间读取兼容扩展 — Topology 1.6.0（2026-11-16）

用户授权对冻结基线作此兼容富化。操作不变：`GET /topology/subgraph?view=racks` 的分页 `rack_summaries[]` 增加可选 `spatial: TopologyRackSpatial`；旧消费者继续可用，不新增资产API、不改CMDB模型/迁移。Go/TypeScript由原OpenAPI生成。

| 响应字段 | 类型 / 单位 | CMDB精确来源与语义 |
| --- | --- | --- |
| spatial.fact_state | CmdbFactState（planned/expected/observed/verified），必需 | 当前Revision捕获的asset_version.fact_state；planned不得显示成实测 |
| coordinate_basis / layout_id | 可选枚举kickoff_room_layout / UUID | 同版asset_version.attributes.reviewed_import.engineering中的location.planning_coordinate_basis / planning_layout_id；仅明确支持的生产者语义才解释坐标。layout_id是坐标系，不是Room CI |
| site / room / row | 可选string | 同工程来源location.site / room / row；仅显示标签，不用于身份匹配/分组合并坐标系 |
| x_m / y_m | 可选number，m | location.planning_x_m / planning_y_m；零是有效原点。XY为机柜平面包围矩形的最小X/Y角，非中心；Three场景X/Z对应此X/Y，中心加半宽/半深 |
| facing | 可选positive_y / negative_y | location.planning_facing，机柜正面对布局Y正/负方向；未知不假画已确定的设备朝向 |
| width_m / depth_m / height_m | 可选正number，m | 本摘要geometry_model锁定的ModelRevision.width_mm / depth_mm / height_mm除1000；不读live绑定，不由型号名称/U数推算外形 |
| room_width_m / room_depth_m | 可选正number，m | 同版来源location.room_width_m / room_depth_m；同坐标系且值一致时只描绘规划边界，不宣称墙体/桥架/安全净空 |

缺失字段省略，不以0替未知；没有坐标或未知basis的机柜进独立示意区域，不阻断其余机柜。有坐标但缺型号尺寸时保持登记位置，以明确标注的示意外形展示；此时图形中心/体积不可用于测距或净空核验。不同layout_id分别查看，不能因房间同名重叠。Room与Gallery保留机柜分页、真实总量及当前页提示，不全量下载。

资料开局的 NVL72 Planning 柜可从固定快照内唯一归属该柜的整柜系统读取已审核的工作簿网格。使用同一资料版本派生稳定布局 ID，以工作簿第 1 行、第 1 列为相对原点，将登记的列、行分别乘以每格米数并扣除一格，投影到原有 `spatial.x_m / y_m`。此坐标只定位规划格，柜体外形、朝向和房间尺寸各自沿既有来源。原有机柜显式米制布局优先。

坐标投影仅在当前游标页机柜上批量关联捕获asset_version与锁定型号；不扩大全局窄列CTE、不逐柜查询、不加载端口/线缆。授权、Revision/Snapshot、cursor/缓存隔离、旧请求取消沿§12执行。Topology只读；拖拽/示意坐标不回写。当前只完成规划空间消费；无测绘源/精度，不能宣称实测模式或自动支持未来任意坐标生产者。


## 15. Cabling / Trace query implementation baseline — v1.4.0 (2026-11-13)

This compatible read-projection extension implements §12 and the approved `10-topology/topology.md` §4.3–4.4 / five-workspace §3.3–3.4. It does not revise canonical CMDB identities, facts, model templates, relationships or lifecycle semantics. Source: `contracts/openapi/topology.yaml`; generated Go HTTP and TypeScript clients remain the wire authority. Existing v1.3 operations and Rack shapes remain available.

| Operation | Exact inputs / ordering | Output and consumer |
| --- | --- | --- |
| Q2 Matrix | B + explicit axes + root/network/q. Independent row/column limits/cursors. New `order_by=position\|name\|connections` sorts the complete registered axes before keyset pagination, with stable ID ties. Default API axis stays rack_leaf; Cabling explicitly chooses server_switch. Position uses captured Rack and U, never hostnames. | Axis optional typed location/owner/sort_key/connection_count metadata supplies human-readable row labels. No client-side page sorting. Coverage remains complete scope; media/technology/network categories keep separate exact member refs. No record ≠ disconnected. |
| Q3 Connections | B + root/network/q; optional exact asset_id/port_id/connection_id and new cable_id. `member_query_ref` restores the complete captured selected category. Any intentional new filtering clears incompatible cursor/member state. | Matrix → BioFabric → Inventory preserve exact selectors. A Cable with one known endpoint pair occupies one Cable column (§27). Ambiguous pairings and unbound Connection identities remain available in the exception list and exact member query. Port Panel explicitly changes device/Port focus; its registered-port inventory and exact connection counts are distinct from paginated connection rows. |
| Q3 registered Ports | B + view=ports + asset_id; optional exact port_id; independent cursor. | Includes registered zero-connection Ports and scoped connection counts computed before member pagination. Port capabilities are canonical fields; the panel is a numbered schematic, not actual port geometry. Selecting a Port explicitly opens its records rather than interpreting page absence as disconnected. |
| Q4 physical Trace | B + from_port_id; optional candidate_connection_id. Existing root boundary is now explicit in OpenAPI. Candidate and branch cursors are independent. | New `origin` reuses canonical Port/Asset and typed location even when no Connection exists. An absent/inaccessible captured Port returns404; a present Port without connections returns no_record. Multiple candidates require choice. Ordered Metro stations show only the selected real physical segment; switch boundary is terminal. Branches are independent start-device terminations, not next hops. |

Axis `connection_count` counts eligible records incident to that axis for the selected matrix definition before either window, not device-wide connections across other endpoint classes. Unknown location remains null; sorting sentinels are presentation keys, not invented U positions. Returning to Matrix clears inspection-only device/Port/single-record filters while retaining base scope/search and any explicit member selection.

Execution: captured asset/placement/Port scalar indexes are materialized once per query, avoiding per-Connection revision_member rescans. Interface purpose is indexed once by **typed Interface ID vs physical Port ID**; each connection combines only its four exact endpoint keys. Exact Connection/Port/asset/Cable filters are pushed before enrichment. Wide facts and provenance are expanded after pagination; full evidence is loaded only on explicit inspection. No parallel asset API/store, global graph download, hidden-mode matrix query, statistics truncation or domain migration was introduced.

Cursor execution version is v1.4; legacy cursors with incompatible ordering are rejected409 and can be reset. Member identity semantics stay compatible with v1.3. UI cache key, authorized Project/Deployment, captured Revision, lifecycle, root/network/filter and query windows remain isolated; abort signals prevent stale reads overwriting a new scope.

Navigation uses canonical `/projects/:projectId/topology/{cabling|trace|racks}` paths rather than a stale path with `?view=...`. Stable IDs and Revision survive jumps. Incompatible presentation cursors are cleared; same-project `return_to` restores the previous workspace without nested return URLs. Save-view stores only presentation/filter preferences; CSV export is explicit, paginated over the full selected collection, cancellable and labelled with the captured Revision.

Remaining source gaps are unchanged: no qualified logical forwarding source or observed passive patch-through evidence; no canonical generic Freshness/conflict projection; no actual face/panel geometry or fabricated observations. These are recorded limitations, not new gates on Planning records. Fabric/Provision delivery remains a later producer responsibility. The current1120-Connection project is a correctness/performance sample, not a10k production SLO.


## 16. BioFabric 旧版 `view=cables` 兼容入口

既有调用可继续按 Cable ID 或登记端点顺序读取列分组。分页窗口最多 24 组，每组最多 4 条 Connection 预览，通过 `members_partial` 提示更多原始记录。无绑定线缆的记录保留 Connection ID。精确成员继续用 Q3 按原范围和 Cable／Connection ID 分页。正式画布的设备行和视口语义以 §27 为准。

## 17. Global / Network dedicated Planning projections — OpenAPI 1.5

This section supersedes the generic Q1 execution path **for these two workspaces only**. HTTP authority remains `contracts/openapi/topology.yaml`; generated `TopologySubgraph`, `TopologyGroup`, canonical Asset/Port/Connection types are reused. No parallel CMDB store, asset DTO, migration or frozen-core change.

| Operation | Exact query responsibility | Full collection vs window |
|---|---|---|
| `GET /topology/global?view=summary` | Captured placements and asset/model-binding summaries. Actual Rack identities or unplaced; no fabricated DC/Region/Pod. Does not read physical Ports/Connections. | `group_total`, `unplaced_asset_count` (HTTP 1.21.0), and asset coverage count the full authorized selected root. The unplaced count remains available on each location page. Stable label/CI keyset; UI48 groups. `expected_gpu_count` comes from the bound model template, nullable if any server template is unknown; never installed GPU count. |
| `GET /topology/global?view=assets` | Bounded directory/search over captured CI, hostname/SN references and bound model name. Exact type/role/unplaced filters. | Page IDs before enriching scalar facts and first evidence reference. Full evidence is inspection-only; placement provenance is also summarized. |
| `GET /topology/global?view=relationships` | Selected location and actual incident connections grouped by canonical location endpoints, compatible media/technology, network scope and one fact layer. | Independent bundle cursor, max48 (UI8); every bundle returns an exact Q3 reference. Unlocated endpoints remain unplaced; layout supplies no location facts. |
| `GET /topology/network?view=fabric` | One selected captured network-purpose / technology / reviewed-role scope. Default scope is largest actual connection collection, with deterministic tie-break. Source scope keys are **not** invented Fabric IDs. | `role_summary` groups by exact asset type and captured role; `architecture` expands servers by actual Rack within that role. Counts precede all windows. Main groups capped100, bundles48, boundary groups included, combined group/switch-preview budget200; UI80/32 and at most16 switch previews per group. |
| `GET /topology/network?view=assets` | Canonical directory for the selected plane and optional exact role/type/Rack/unplaced restriction. | Independent cursor; directory UI16 and search8. Not a full-port or full-component response. |
| Existing Q2 / Q3 | Q2 local Server×Leaf matrix only after location selection; Q3 exact returned bundle/cell members and endpoint evidence. | Independent matrix axes; member UI12 Bipartite or25 records. All original Connection IDs/counts retained; no Cartesian-product pairs. |

`context?include_networks=false` reads lifecycle/scope metadata without repeating the old network catalogue query. Network catalogue and exact connection counts accompany the new network aggregate. Rack/Cabling/Trace continue using their approved operations; no hidden matrix/subgraph download is required for Global/Network first paint.

Shared boundary B (§14–16) remains mandatory: project/actor authorization, captured Revision, lifecycle and optional Release, root, fact state and query/window binding. Different paths, windows, filters or scopes cannot reuse cursors. New opaque member references add the originating projection/grouping and resolve through the **same** `/connections` operation. A selected member collection preserves its original `network`/`member_root` across workspace navigation; a newly default-selected network must not silently replace its scope. Search highlights/selects stable CI identities and does not prune the structural graph. Empty/unknown classification never implies verified absence or health.

Network scope grouping uses only recorded Interface purpose, reviewed role or Connection technology. Different purposes, media or technology remain separate bundles. Contradictory multi-purpose endpoints remain a separate conflict scope, not a qualified Fabric. Line width is constant; visible labels count actual Connections. Role-group boundary brackets and orthogonal corridors are presentation geometry, not extra switches, patch points or forwarding nodes. A/B remain stored endpoint order. Server Rack rows represent registered server collections and open their complete paginated directory.

`layer=physical|logical|operational` is explicit. Currently logical/operational projections return `support_state=unsupported`, no nodes/bundles, and precise `missing_fields`; they do not relabel physical Cables. Physical catalogue remains available while selecting an unsupported layer. Approved future producer lifecycle semantics remain unchanged. Existing captured sources do not yet establish canonical upper location hierarchy, actual Fabric/rail identity, or qualified logical/operational projections; these are recorded source/adapter gaps, not gates blocking valid Planning endpoints or Rack drawings.

Execution: dedicated narrow assets/placements/ports/interface-purpose/Connection indexes; each captured section read once per query, post-window evidence/model lookup. Global summary does not concatenate any connection CTE. Directory/search does not download model template trees or ports. `TestTopologyOverviewReadPlans` provides opt-in **read-only** EXPLAIN ANALYZE over an existing revision; UI regression uses the same immutable project. Representative timings are evidence, not a 10k or concurrent production SLO.

全局拓扑以机柜索引为主画布。上层范围按返回的稳定父 ID 显示，机柜显示名可省略已单列的公共前缀，搜索及跳转保留完整名称和稳定 CI。机柜目录、局部矩阵和端接成员在同一工作区打开。跨柜连线按需查询，画布仅在当前页的两个已定位对象之间画有成员引用的束线，页外对端通过成员入口保留。

## 18. 整柜系统Planning兼容消费（2026-11-16）

CMDB 1.4.0，Topology HTTP仍1.6.0；不改变五视图既有视觉。Asset的parent_asset_id/assembly_template_path来自捕获asset_version，型号assembly_templates来自锁定Model Revision。Rack→rack_scale_system→compute_tray/switch_tray/power_shelf/switch是明确装配归属，不是从设备名推位置或新增网络边。

Global/Network/Subgraph/Matrix/Connections/Mapping在同一Revision与fact_state内使用显式父链继承机柜范围；已有Placement优先。仅有父关系时u_start/u_height/face未知，不合成Placement、不占已确认U位、不伪绘实际内部安装。计算端点范围包含compute_tray；物理Cable仍只连实际登记端口。Server统计保持字面server数量；Expected GPU根系统聚合只计一次，不在36托盘反复复制72。Rack摘要资产数可包含内部成员，placement_count仍仅实际登记Placement。

装配不等同NVLink连接：没有明确内部端接不得画NVLink边；没有后续发现不得生成Physical GPU/NVSwitch身份。未提供整柜几何/U起点时仅相应精确绘制能力缺失，不阻断已有外部端接、目录和矩阵。Gallery/单柜成员/组件Mapping按原分页按需读取，不全量下载项目硬件。

当前演示目录的精确柜体几何、最大功耗、内部U位置及工厂管理/NVLink端接不足；缺项留在型号来源/后续富化，不转成每个托盘必填U位和型号任务。规划位置与系统资产保留各自稳定ID，前者保存机房空间、后者保存整柜Model Revision。


## 19. 交付状态收口与端点身份（2026-11-16）

共享状态唯一规则见 `../governance/API-CONTRACT-GOVERNANCE.md` §14。本节是现有 Topology 消费规则的兼容澄清，不改变五工作区视觉/路由。

- Planning 继续使用 `stage=planning&fact_state=planned` 和固定 CMDB Revision；准备态允许省略 Release。资产 lifecycle、identity 未核验、Connection unverified、缺未来观测均不构成统一展示门禁。
- `fact_state` 选择连接/位置等工程事实，不要求所有引用对象也处于同层。规划 Connection 的 Port CI 可解析同快照的已登记 planned/observed/verified 端口；优先同层，单 CI 确定选一个版本，实际成员返回原端口 fact_state。模板 expected 端口不进入实例端接。
- Connection 及其聚合仍保留原 planned 语义；物理关系不会生成逻辑配置。Interfaces 的网络用途仍按当前事实层取用，不把实际配置混进规划意图。只修复端口已发现后规划端接被误判缺端/排除的问题。
- `verification_state=unverified` 只表示无核验结论，不等于冲突/待审批；仅 canonical Connection 本身已是 verified 时投影 verified，不以完整双端、端口已发现、Flow 成功推断。当前没有独立连接核验工作流，不新建核验服务或把现有数据批量标绿。
- 此前单层 `observed` 查询不能被误认为完整实际视角：未来实施周期应保留规划基线参照，再独立加载 observed/verified 实际事实并保留各自状态/版本。当前两个未来 stage 继续 unavailable，不提前开放或建立假回执。
- 更新端点选择语义后使旧 cursor/member-ref 失效，客户端重新获取当前查询页；不改旧 Revision 成员、不替换最新值、不扩大授权范围。

可执行验收：相同快照的 planned Connection + observed Port 在 Subgraph、Network、Matrix、Connections 的数目/ID 一致；端口原 observed 与 Connection planned 均保留；连接无核验结果仍可消费；后续端口/资产修改不改旧快照；跨范围 cursor 仍拒绝。


## 20. 五工作区统一快照查看切换（2026-11-16）

Topology 共用顶部提供只读工程快照切换；五个工作区复用同一来源上下文，不分别建立版本系统。

- 默认仍是 Kickoff Topology 场景绑定的固定 CMDB Revision；有明确 URL `revision` / 兼容 `cmdb_revision` 时按所选版本读取，不偷偷切 latest。当前规划版本与历史快照查看清楚区分，可返回当前场景绑定版本。
- 列表使用 `GET /cmdb/revisions?project_id=...&deployment_id?&cursor?&limit=20`。服务端强制项目授权，省略 deployment 只列项目级快照；摘要含已有 CmdbRevisionRef、项目/部署、valid_at/known_at、捕获资产数，按created_at/ID倒序分页。返回列表不扫描全项目端口/连接，资产可见性与精确manifest读取一致；游标绑定调用主体、授权及项目/部署/limit，不能跨范围复用。
- Release 来源仍属于 Kickoff：既有 `GET /kickoff/scenarios/topology/releases` 支持可选精确 `cmdb_revision_id` 筛选。只读取对应快照且同项目/部署的已发布Release，并固定其ID到URL。列表查证成功且无记录才显示未发布；权限不足/查询错误显示发布信息未确认，不能用上一个快照的Release填补。不在CMDB复制发布表/发布状态，不由查看操作创建发布或回执。
- 切换清除旧版本的Release别名、root/network、设备/端口/线缆/机柜选择、bundle/member引用、所有分页游标、局部矩阵窗口及旧return_to；回到Planning，保留搜索和表现层偏好。全部后续查询重新使用同一新Revision/匹配Release，旧请求取消，旧响应不能写回新URL。未确认在新版本存在的对象不保留选择。
- 没有规划绑定时仍可选已有授权快照查看Planning；不要求先发布。其他两个生命周期的生产者边界不因增加历史入口而开放。查看/返回当前版本都不修改场景绑定、CMDB事实、规划生成、入库或发布。

本次为用户授权的冻结后只读兼容增量：CMDB HTTP 1.5.0新增快照摘要GET；Kickoff 1.11.0为原Release列表增加筛选参数；Topology HTTP仍1.6.1，原八类查询及五视图画布保持。生成客户端同步，不维护手写DTO。


## 21. Fabric qualified Network Implementation consumption (2026-11-16)

Current compatible HTTP increment: Topology1.7.0 / CMDB1.7.0 / Fabric0.5.0. Existing Planning rendering and query/member semantics remain frozen. Actual lifecycle queries bind `stage=network_implementation + fabric_delivery_id + cmdb_revision_id` to one authorized project/deployment. The owning Fabric application validates the immutable delivery, exact actual snapshot and original Planning release/revision; omission, foreign scope or mismatched snapshot is an explicit error. Installed remains unavailable without its producer. Delivery scope may be partial; only selected qualified devices are complete.

All actual network reads are CMDB-owned: the fixed revision includes immutable references for software, interface state, adjacency, baseline, port configuration, routing/BGP/BFD and RoCE/traffic mapping/buffers. Existing `GET /cmdb/revisions/{revisionId}/engineering?section=network_*` is cursor-paged and exact-version. Network actual configuration/observation details load only on demand. No current/latest configuration is substituted into a historical snapshot. Stable CI/port IDs and each record's provenance/valid time survive adaptation.

CMDB 1.9.0 adds `section=network_addressing` to the same endpoint. Each row is an immutable observed interface address configuration, with stable device and interface IDs, host CIDRs, VRF, optional gateway and evidence. Network Architecture loads it on demand in the actual configuration panel of the selected Fabric Delivery. Older snapshots without captured address records remain empty in this section. Planned addresses and IPAM allocations remain separate. [DZ retest](../../docs/qa/fabric-dz-sim/retest.md)

CMDB 1.16.0 在上述工程读取接口支持 `fabric_delivery_id` 与 `asset_id`。Topology 传实际交付 ID，可再按目标设备 CI 精确过滤。接口仅返回该交付设备在精确实际 Revision 捕获的记录。传关联规划 Revision 请求实际回采返回 422，在当前范围找不到关联交付或目标设备返回 404，更改筛选继续使用原游标返回 409。端口与接口名从同一快照解析。已确认的交换端口回采可携带网桥、Access VLAN 或 Trunk 的 Tagged／Native VLAN，随原端口配置一起版本化。历史快照保持原值。

规划端接成员按固定快照显示双端接口用途、网络组、Plane、Rail 和 Bond；线缆返回该快照已绑定的型号 Revision。详情中的 Bond 成员数为规划要求，准确成员通过同一版本的连接记录核对。 [字段与交互验收](../../docs/qa/kickoff-fabric-topology-audit/README.md)

CMDB asset roots may remain planned while interface/configuration observations are actual. A captured planned position is an explicitly labeled reference when actual placement is absent; it is not a claim of installation. Actual LLDP/IB adjacency is an observation and does not manufacture Cable IDs, port-to-port physical records or logical reachability. Without actual physical connections, the physical graph correctly has no actual Cable bundle; the Planning graph remains separately available. Empty logical/operational graph projections are not claimed as implemented merely because raw observations exist.

The shared lifecycle switch uses the delivery's exact actual revision and restores its original Planning revision on return, clearing old cursor/member/selection/Release references. Snapshot browsing clears the delivery reference and returns to Planning semantics. Context/cache keys include the delivery reference; stale responses cannot replace another snapshot. Fabric completion is not Acceptance, Provision completion, BGP convergence or network health.

Acceptance evidence and conditional hardware/IPAM boundaries: `docs/qa/fabric-completion/` and `contracts/FABRIC-API-BASELINE.md` final increment. Existing missing projections remain recorded; no second fact API or asset database is authorized.

## 22. Provision 实际装机交付消费

Topology HTTP **1.8.0** 在原八类读取操作兼容加入 `provision_delivery_id`。Installed 后端请求绑定 `stage=installed`、`fact_state=observed`、同项目/部署交付 ID 和精确实际 `cmdb_revision_id`。交付来自 [Provision 0.2.0](../openapi/provision.yaml)，响应包含合格目标、确认清单的总目标数、规划 Revision 与实际 Revision。只交付部分目标时覆盖状态为 `partial`。仅返回同作用域可读交付；选择错实际版本返回 409。Planning 与 Network Implementation 继续使用各自的引用和版本。

正式交付先核对设备序列号、已确认的软件 Observation 与已正式建立的已回采 GPU 身份，再用 CMDB 捕获目标范围并复读事实。前置现场作业、裸机启动、Flows 成功或资产规划都不能单独产生 Installed Delivery。实际连接、端口、落位或观测内容缺失时使用既有查询的缺口状态。规划和网络可按交付返回的原规划 Revision 独立读取。用户在同一工作区跨周期返回时优先恢复刚选定的历史交付，使用完整的固定 URL。

CMDB `1.17.0` 的已有工程读取接口可按 `provision_delivery_id`、`asset_id` 及交付的实际 `revisionId` 精确分页读取。复用已捕获的组件、身份、接口、端口、落位、部件对应、实际硬件关系、部件安装和 MIG 条目。`observed_facts` 每个实物部件返回截至该快照最新的已调和硬件回采，`observed_software_facts` 限于该次交付冻结的软件观测 ID。接口状态与地址使用原类型。换交付、版本、设备或分区须重开分页。Installed 的实际设备目录沿交付成员，缺少机柜落位时可直接查看设备。 [对账](../../docs/qa/kickoff-fabric-provision-topology-audit/README.md)

## 23. 物理布线的矩阵外连接与缺端计数

Topology HTTP **1.8.1** 在原 Q2 响应加入 `incomplete_count`。该数字按矩阵同一授权范围、固定 Revision、事实层和筛选统计无法解析至少一侧物理端口的记录，与矩阵轴及分页窗口无关。原 `coverage.excluded = total - included` 及 `excluded_member_query_ref` 保持完整补集语义。

界面的「矩阵外连接」显示 `coverage.excluded - incomplete_count`，使用补集成员引用和 Q3 `status=complete` 查询双端完整的确切成员。「缺端记录」显示 `incomplete_count`，使用同一范围的 Q3 `status=incomplete` 查询。数字为零时无需预加载缺端成员。此增量沿用各查询的项目授权、快照及游标约束。

## 24. NVL72 机柜配线分组（Topology HTTP 1.9.0）

Racks 的 NVL72 单柜使用既有 `GET /topology/connections?view=nvl72` 读取固定整柜范围的连接计数和同谓词分页成员。参数、分组、事实层及未知对端口径见 [Rack Consumption §14.4.2](RACK-CONSUMPTION-CONTRACT.md#1442-nvl72-整柜配线消费)。普通机柜继续使用原投影；新增跨视图入口见 §25。

## 25. NVL72 五工作区消费增量（Topology HTTP 1.10.0）

- Global 的项目内位置分组可单列 `rack_scale_system_count`、`compute_tray_count`、`management_server_count`、`storage_count`；`server_count` 始终统计原 server 类型。GPU 预期只在拥有其型号模板的整柜上计算一次。
- Network 已确认的 NVL72 外联可按 `reviewed:nvl72:*` 返回规划网络组。该分类由固定快照内的装配归属、已审核来源和接口用途证明，不能当作正式 Fabric 或实际网络健康。成员下钻与组计数沿同一谓词和原游标；普通网络范围保持原行为。NVLink 仍由真正的 CMDB 硬件关系提供。
- Cabling 与 Link Tracing 消费同一 Rack/System/Member、Connection 和 Port ID，沿现有精确查询；Planning 的绘图标尺和成员投影见 [Rack §14.4.3](RACK-CONSUMPTION-CONTRACT.md#1443-nvl72-项目规划柜高与跨视图核查)。

## 26. 物理布线工程维度（Topology HTTP 1.13.0）

沿用 Q2 Matrix 和 Q3 Connections。新增 `compute_unit_id`、`plane`、`rail`，可与项目、固定 Revision、网络组和原搜索组合。SU ID 使用 CMDB `compute_units` 的同一标识。只归属有端接、资产成员或同组同平面的已登记上联可证明的关系。选择一条 Rail 时只纳入明确标记该 Rail 的记录。无 Rail 的共享上联仍可在整个平面审阅。

| 矩阵 | 成员和核查口径 |
| --- | --- |
| SU × 设备 | CMDB 中登记的 SU 资产成员。格内端接涉及对应成员。无拓扑筛选时可查看已登记但尚无完整端接的成员。 |
| SU × 平面 | 以登记的网络组和平面核对 SU 端接。共同上联仅在可明确关联的 SU 范围内扩展。平面摘要在全筛选范围去重统计完整和登记端接、主机接入及交换机端口。跨 SU 接入按明确的连接 SU 与主机 SU、或已能唯一确定的 Leaf 归属判定。 |
| Rail × Leaf | 以有明确 Rail 的主机接入端接核对对应 Leaf。交换机的已接端口是当前筛选下完整双端涉及的唯一端口数，分母是同版本登记的该设备物理端口总数。 |
| Rack × Rack、Leaf × Spine、Spine × Core | 使用同版两端实际落位及登记角色。跨柜只计两侧柜 ID 完整且不同的端接。已知时按连接去重相加单向规划线速。 |
| GPU × 网络路径 | 在所选 SU 或设备范围内用已登记的规划 GPU 槽位证据，按同网络组和同平面的实际端接展开接入、Leaf–Spine、Spine–Core。已知双平面中可标记缺一面接入，也可标记缺端及有登记上联层时的 Leaf 上联缺失。 |
| 故障点 × GPU | 用相同路径证据联查主机 NIC、交换机、机柜及已声明的场地故障域。成员引用返回对应 GPU 的物理接入记录。A+B 表示两面都至少有登记的路径经过该对象，完整故障结果还取决于其他可用路径和现场证据。 |

所有计数采用当前固定事实层。GPU 槽位身份与现场 GPU UUID 分开。现场快照未提供 GPU 到网络端口映射时，GPU 维度显示覆盖缺口。单格按原 Connection ID 去重，同一物理记录可在多个依赖单元格中出现。全范围与可见计数同样按 Connection ID 去重。成员引用和窗口游标绑定授权、Revision、事实层、搜索、网络组及三项工程筛选。矩阵、BioFabric、清单和导出读取同一服务端集合；端口面板按选中设备读取登记端口。

## 27. BioFabric 设备行与线缆列（Topology HTTP 1.15.0）

`GET /topology/connections?view=biofabric` 对授权范围和固定 Revision 一次编排。同一布局的各个视口共享 `layout_id`。键绑定用户、授权范围、项目／部署、Revision、Release、事实层、搜索、网络、SU、Plane、Rail、原始成员引用及显式设备／端口／线缆过滤。成员引用继续按 Q3 原规则验证。

- 横轴每个槽位对应一个真实 Cable CI，纵轴每个槽位对应一个已知端接设备 CI。设备行按不同邻居数及登记名称、CI ID 定序并做 BFS，列按两端设备行号及 Cable ID 排序。并行线缆分别占列，具备实际端接设备身份的独立部件各占一行。
- 方点表示已登记端接，交叉点仅为图形相交。端点同属一台设备时绘制自环。只有一个确定端点的线缆显示局部缺端标记，同时列入异常。多组端点及无绑定线缆的记录只列入异常，保留其真实 Cable／Connection ID。异常计数按实际分组。
- `bio_row/bio_rows` 和 `bio_column/bio_columns` 使用零基索引。服务端只返回窗口设备行和与窗口相交的线缆列。即使两端都处于窗口外，穿过窗口的线仍可见。`overview` 是定位用的列区间及行跨度摘要。`coverage` 用 Connection 计数，画布设备数和列数单列。
- `bio_device_id/bio_focus_id` 返回当前布局对应的行列定位和同设备相邻线缆 ID。`bio_exceptions` 请求异常记录，`bio_exception_cursor` 绑定当前布局，每页最多 25 组。线缆规格、真实端口名称、原始记录分页及追踪沿既有 Q3 查询。
- React 管理范围、URL 选择与明细，PixiJS 绘制可见区间，SVG 承担固定设备标签、焦点与概览。选中的 `bio_column` 保存 Cable ID，`bio_node` 保存设备 ID，端接成员有独立游标。

[BioFabric 原论文](https://doi.org/10.1186/1471-2105-13-275) · [Graph Drawing 2026 Weaving Benchmark](https://doi.org/10.4230/LIPIcs.GD.2026.23)

## 28. BioFabric ToR、A/B 与存储范围（Topology HTTP 1.16.0）

`bio_lens` 在项目、固定 Revision、正式端接条件和原成员引用上进一步筛选。可用值为 `all`、`tor`、`ab` 和 `storage`。图形仍按设备 CI 行和物理 Cable 列绘制。视口、明细和追踪使用同一个固定 Revision。

- **ToR** 读取已登记的 ToR 设备角色，或根据 Leaf 角色、真实同柜资产和双端完整的主机接入辨认同柜接入。两种依据分别标记。按稳定 Rack ID 分组，`bio_rack_id` 可钻入一柜并保留相关上联。单、双接入按同一已登记网络中的不同交换机核算，带内、存储、计算和带外各自独立。单柜范围按两个稳定交换机 ID 分组同柜互连，并定位至真实线缆。明确登记 Peer Link 用途时显示其数量，逻辑 MLAG／vPC 配对需要独立的配置事实。
- **A/B** 按登记的网络组和网络技术归组。完整 Cable 分面计数，按同一设备 CI 对比实际接入端口数量、两面均已登记的 Rail 和共用交换机。结果只反映当前所选范围。未登记网络组时仅显示线缆数，单面切片时提示恢复双面范围。故障域的端到端核查沿原矩阵查询。
- **存储** 应用已登记的规划网络用途或网络范围，独立存储与显式带内共网分别着色、计数。没有存储用途的连接保留自身网络类别。同一 CMDB 请求继续支持上层已经登记的精确网络组过滤。
- 设备和出入端点使用原始 CI、Port 与 Cable ID。图例数量来自当前布局全部可绘制 Cable，视口滚动不影响数量。带筛选的设备查看定位到当前范围的一根实际线缆，再调用原有 Q3。ToR 机柜与 A/B 网络组摘要每次最多返回 12 项，`bio_review_cursor` 绑定当前布局。

## 29. Network Architecture 多平面与 Pod（Topology HTTP 1.20.0）

`GET /topology/network?view=atlas` 返回固定 Revision 内全部网络平面摘要、有序的 Fabric 角色组及一页真实端接束。 `view=atlas_assets` 按组或搜索读取精确资产目录。已发布的 Fabric ID 与明确 Plane / 技术共同形成选择键。同一 Fabric 的 A/B 保持独立，记录了不同 Fabric ID 的同用途网络各自展示。历史记录优先使用固定快照中的明确连接用途及端口用途，其次使用端点登记的专用交换角色。仅有 Ethernet 技术的记录保留在未分类范围。

| 展开维度 | 数据来源和口径 |
| --- | --- |
| Fabric 与 Plane | 已捕获 Connection Period 的 Fabric ID、类型、网络用途、Plane 和技术。计算、专用 CPU 网络、专用存储、存储与带内共网、带内管理、OOB 分开标识。共享带内接入的 CPU 节点跟随实际带内关系，保留 CPU 角色。独立 NVLink 关系沿原硬件关系投影查询。 |
| Pod 与 SU | 使用设备的捕获工程字段，或同一平面、同一端点唯一的明确连接声明。Spine 和 Core 缺少设备级 Pod 时留在未分组。没有 Pod 的平面可按已登记 Rack 展开。`network_planes[].units` 提供已登记的 SU 选择键，选择 Pod 后列出其 SU。`atlas_unit` 保留真实跨范围上联及边界设备。 |
| Rail | 当计划明确记录 Rail 时在所属平面内筛选。选择 Pod 时保留接入该 Pod 的真实跨组上联，远端沿原归属展示。 |
| 设备与连接束 | 设备用稳定 CI。关系按平面、事实层、相同技术与介质、同一组对聚合。线宽仅对应端接数量。束线和缺端均通过独立的成员引用读取原始记录；选择束线可查 Bipartite 或记录表。 |
| A/B 共用设备 | `atlas_shared_endpoint_key` 只标记同一 Fabric 中在 A/B 各有完整端接、且两面物理端口 ID 集不相交的同一组稳定设备 CI。两侧成员全集一致时画一个设备组和两个接入位置。端口、组、连接、介质、故障域及成员查询保持各自身份。 |
| 完整范围与窗口 | 网络摘要覆盖固定基础范围。组和关系窗口各自分页，返回其边界端点，总量与窗口分开统计。设备总量跨平面按 CI 去重。 |

`GET /topology/connections?view=atlas_peers&asset_id=…` 按已授权的一跳对端 CI 分页。`coverage` 统计不同对端，`atlas_connection_total` 保留完整范围端接数，每个 `atlas_peers[]` 保留该对端完整端接数、完整双端数、已登记角色和层级。网络侧和终端侧交错进入设备页，各侧内部按层级、登记名称和 CI 排序。端接数不会随设备页变化。

`view=atlas_neighbors` 依旧按原始 Connection 分页。指定 `peer_asset_id` 时只列出选中设备与该对端之间的端接。两类查询可携带 `atlas_plane`、`atlas_pod`、`atlas_unit` 和 `atlas_rail`。各自游标绑定授权、快照、设备、对端和过滤。原始端口和缺端状态保留。Kickoff 规划线速为标称值，GPU 槽位和 NIC 只表达厂商参考映射，Bond 和光组件使用捕获的规划值。实际身份和实际链路使用对应交付快照。

网络图默认显示分组和相邻层曲线。密集跨层关系可在图内展开。打开设备邻接时，原画布和选中范围仍可见，邻接嵌在同一画布中。实施配置和观测由与 Fabric Delivery 绑定的实际 CMDB Revision 提供。逻辑叠层需要独立逻辑投影。

[NVIDIA UFM Network Map](https://docs.nvidia.com/networking/display/nvidia-ufm-enterprise-user-manual-v6-22-1.1.pdf)

## 30. 实施中的当前回采（Topology HTTP 1.22.0）

- Planning 的 `GET /topology/context` 按同一项目／部署、当前授权和规划成员检查 Fabric、Provision 已接受的观测。对应阶段在 `stage_availability[].working_asset_count` 返回已回写的设备数。部分设备回写即可开放阶段；无有效回写时继续显示未就绪。
- `POST /topology/working-revisions` 接收 `planning_revision_id` 与所选实际阶段，返回可固定读取的 `cmdb_revision_id`。工作截面按规划、授权和当前事实检查点复用，同一截面可在有证据的两个阶段复用。首次打开或手动刷新时才准备该截面，读取上下文和逐页读取不会创建截面。
- 工作查询使用已有五视图和现有 CMDB 工程投影，传工作 Revision、实际阶段与 `fact_state=observed`，省略正式交付 ID。`working_view` 标注规划参照和此固定截面的已回写设备数，`delivery_state` 仍为 `preparation`。安装设备目录只列出固定截面中已回写的设备。关联机柜及规划落位保留原事实层。物理接线和 LLDP 各自消费其已登记证据。
- 工作截面不出现在通用版本选择清单，也不作为正式比较、验收或签署输入。Fabric 或 Provision 确认正式交付后，仍以各自 Delivery ID 和精确实际 Revision 查询。工作读取可以继续看后续回采，也可切回正式交付。已有交付记录与历史固定版本保持原语义。
