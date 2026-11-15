# CMDB V2 前端 UI/UX 设计规范

## 1. 设计目标

CMDB 是专业工程资产工作台。视觉应延续 Keel 当前全局 Shell 和 Design System，使用 React + shadcn/ui，不另造组件库。

体验目标：
- 高信息密度，但层级清晰。
- 快速搜索和定位资产。
- 从资产列表快速进入 360 详情。
- 重要关系可读、可追踪，但不在 CMDB 重做拓扑图。
- 复杂字段按需展开，不把所有字段放在首屏。
- 高风险操作有明确确认；普通操作不增加多余弹窗。
- 同一对象在不同页面显示相同名称、状态、型号和身份。

## 2. 全局视觉标准

### 布局
- 延续 Keel 全局 Topbar / Sidebar / Project Context。
- CMDB 内容最大化利用主工作区，避免无意义宽边距。
- 列表页使用 12 栅格或 flex 布局；筛选栏保持一行优先，窄屏折叠到 Popover。
- 详情采用主内容 + 右侧属性/关系辅助栏；宽屏可用，窄屏转为 Tab。
- 不使用大面积渐变、厚重阴影、巨型 KPI 卡片。

### 字体与密度
- 延续现有 Design System 字体，不另设全局字体。
- 页面标题 20–24px；区块标题 14–16px；正文 13–14px；辅助信息 11–12px。
- 表格行高建议 40–44px；紧凑密度 36–40px。
- 数值使用 tabular numerals；单位与数值分离。
- 关键标识（SN、Asset ID、MAC）使用等宽字体，支持复制。

### 颜色语义
- Default/Neutral：普通信息。
- Success：已确认/正常。
- Warning：待核查/有风险。
- Destructive：冲突/退役/删除等破坏性操作。
- Info：规划/预期/说明。
- 不单纯依靠颜色传达状态，必须有文字或图标。

### 组件
- shadcn/ui Table、DataTable、Tabs、Sheet、Dialog、DropdownMenu、Command、Popover、Tooltip、Badge、Skeleton、Toast、Form。
- 资产详情使用 Sheet 进行快速预览，完整 360 使用路由页面。
- 批量操作栏仅在选择行后出现。
- 表格列管理支持保存个人偏好（若现有平台已有机制则复用）。

## 3. 页面一：资产总览 `/cmdb/overview`

目标：快速了解资产规模和进入工作，不建设数据质量中心。

布局：
1. 页标题：CMDB / 资产总览；右侧全局搜索和“查看资产”。
2. 轻量指标行：资产总数、服务器、网络设备、GPU 数量、待核查身份（只展示有实际查询支持的指标）。
3. 资产类型分布/型号 Top 列表（可选，最多两个简洁图表）。
4. 最近更新资产列表（最多 8 条）。
5. 快捷入口：资产清单、型号目录、Topology。

禁止：大量无消费者 KPI、复杂质量大屏、告警中心复制。

## 4. 页面二：资产清单 `/cmdb/assets`

这是 CMDB 最常用页面，设计必须精细。

### 顶部结构
- Title：资产
- Search：支持 Asset ID、名称、SN、型号、MAC（MAC 查询可定位 Interface 后反查设备）
- Filter：资产类型、厂商、型号、生命周期、项目、位置、身份状态
- Actions：新建资产、导出、更多
- 不把所有筛选项同时铺满；常用筛选可见，其余进入“更多筛选”。

### 表格默认列
1. Asset（名称 + 类型图标）
2. 型号（型号名 + 变体）
3. Serial Number
4. GPU/Component 摘要（仅适用设备）
5. 位置（Rack + U）
6. 生命周期
7. 身份状态/数据事实状态（避免混成一个状态）
8. 更新时间
9. 行操作

默认不显示所有 MAC、所有端口、所有组件明细。

### 交互
- 单击行主体打开资产快速预览 Sheet；点击资产名称进入完整 360。
- 多选后出现批量操作栏：导出、绑定型号、设置项目归属、批量退役（权限控制）。
- 不允许批量修改高风险身份字段。
- 空状态提供“创建资产”或“从 Kickoff 导入”入口，不显示虚假 demo 数据。
- 列表 server-side pagination、sort、filter；URL 保存查询状态，刷新可恢复。
- 快速搜索 debounce，支持键盘操作。
- SN/MAC/Asset ID 点击复制；避免整行多个按钮互相抢焦点。

## 5. 页面三：资产 360 `/cmdb/assets/:assetId`

这是 CMDB 的核心详情体验。建议采用统一头部 + Tab，而非每种资产一个完全不同页面。

### 固定头部
- Breadcrumb：CMDB / Assets / Asset Name
- 资产类型图标 + 名称
- 型号/变体
- Lifecycle Badge
- Asset ID（复制）
- 操作：编辑、更多（按权限）
- 关键身份：SN、厂商、型号、项目/位置摘要

### Tab 结构
1. **概览**：身份、型号、位置、生命周期、核心规格、来源摘要。
2. **硬件组成**：CPU/GPU/Memory/NIC/DPU/HCA/Storage/PSU 等树形组件；显示 Expected vs Observed 差异；仅有数据时显示对应类型。
3. **接口与端口**：Interface/Port 表格，MAC、速率能力、配置速率、运行状态、Transceiver；按组件/网络过滤。
4. **连接关系**：物理连接列表、两端设备/端口、Cable、介质、速率、事实状态；提供“在 Topology 中查看”链接。
5. **位置与电力**：Rack、U、Front/Rear、物理尺寸、电源关系摘要；机柜图形编辑跳转既有 Rack Detail。
6. **配置引用**：Fabric/Provision Profile 引用、型号兼容性摘要；不在 CMDB 内编辑 Fabric Intent 或 OS Profile。
7. **历史与来源**：字段来源、最近变更、来源文件/采集记录。不是独立变更中心，只是资产自身必要审计上下文。

Tab 按资产类型动态显示：例如 Switch 不显示 GPU 组件 Tab 的空壳；GPU 服务器显示硬件组成；PDU 显示电源相关信息。

### 关键交互
- 编辑基础身份：右侧 Sheet，字段分组，保存前显示变更摘要。
- 型号绑定：搜索型号 -> 选择 Variant/Revision -> 预览模板将生成/更新的 expected 组件与接口 -> 确认。
- 组件替换：选择槽位 -> 选择新组件/型号 -> 展示旧组件退役和新组件安装关系 -> 确认；保留历史。
- 位置变更：调用 Placement 服务；若 U 位冲突，直接在同一 Sheet 展示冲突对象和可选位置，不跳到复杂向导。
- 连接变更：用简洁端点选择器（设备 -> 组件 -> 端口），支持批量导入由 Kickoff 处理。
- 只读事实（Observed/Verified）不可被普通编辑表单静默覆盖；必须使用受控纠正流程。

## 6. 页面四：型号目录 `/cmdb/models`

### 列表列
- 厂商
- 产品系列
- 型号
- Variant/Form Factor
- Revision
- 资产实例数
- 模板完整度（若规则有定义）
- 状态/来源

### 详情页
- 基本信息
- 物理规格（U、尺寸、重量）
- 组件模板（expected components）
- Slot 模板
- Interface/Port 模板
- 能力摘要（GPU/NIC/PCIe/NVLink 等）
- 功耗规格
- 兼容性引用
- 官方来源和修订信息
- 已绑定资产

### 型号编辑体验
- 表单分区，先基本身份，再物理规格，再组件/接口模板。
- 组件模板支持复制已有型号变体作为起点，但保存前必须明确新 Variant。
- 不建设通用可视化规则编辑器。
- 修改已被资产引用的 Model Revision 时，创建新 Revision；不直接覆盖已发布规格。
- 型号数据应来自经过确认的产品资料；不确定值允许留空。

## 7. 页面五：关系与位置 `/cmdb/relationships`

这是结构化关系查询和维护页，不是新的拓扑画布。

提供：
- 按设备查组件关系。
- 按端口查物理连接。
- 按 Rack 查 Placement 列表。
- 按线缆查两端。
- 过滤 Planned/Observed/Verified。
- 跳转既有 Topology 的相关页面。

不提供自由拖拽画图、自动拓扑布局、复杂路径编排。专业图形能力归 Topology。

## 8. 全局交互细节

### Drawer / Sheet
- 用于快速查看和轻量编辑。
- 不承载多步骤大型表单。
- Sheet 宽度按内容：快速查看约 480–560px；复杂编辑约 600–720px。
- 详情内容分组，顶部身份摘要固定，底部操作固定。

### 表单
- 字段按业务分组，不超过 8–10 个同屏字段。
- 型号选择用可搜索 Combobox，显示厂商、型号、Variant、Revision，避免同名歧义。
- 单位始终显示。
- 自动填充字段标注“来自型号模板”，并提供来源查看。
- 规划/实际/预期字段视觉区分。
- 保存前只对有影响的变更显示简短确认。

### 表格
- 服务端分页；列宽合理；长标识截断但 hover/copy 可查看完整值。
- 支持固定首列和操作列。
- 状态标签统一。
- 不在每一行堆叠 4–5 个按钮，使用行菜单。

### 状态
- Loading：Skeleton，不阻塞整个页面。
- Empty：解释原因和下一步。
- Error：显示可重试操作和 request ID。
- Partial：明确哪些分区成功、哪些失败。
- Stale：显示数据时间和刷新入口。
- Permission：说明只读原因。
- Conflict：直接展示冲突对象和修复入口。

## 9. 前端组件复用

建议建立少量 CMDB 专属组件：
- `AssetIdentityHeader`
- `AssetTypeIcon`
- `AssetStatusBadge`
- `ModelVariantCombobox`
- `ComponentTree`
- `InterfacePortTable`
- `ConnectionList`
- `PlacementSummary`
- `ProvenancePanel`
- `AssetQuickViewSheet`

不要建立一套通用低代码表单引擎或可视化规则编辑器。

## 10. UI 验收

- 用户能在 3 次以内操作从资产列表找到指定 SN。
- 资产 360 首屏 5 秒内理解设备身份、型号、位置和状态（性能目标由真实环境测量）。
- H200/HGx/GB300 详情能展示真实硬件层级，不把整机简化成 GPU 数量。
- 型号继承字段可辨识，Observed 不会误显示为 Expected。
- 关系详情可跳转现有 Topology。
- 无权限、空数据、部分失败、加载和冲突状态完整。
- 不新增与独立产品重复的页面。

## Platform-wide engineering context

This module MUST follow `00-master/PLATFORM-WIDE-ENGINEERING-CONTEXT.md` and `00-master/MODULE-TRACEABILITY-MATRIX.md`. Its data ownership, project/deployment scope, GPU/server/network coverage, stable identifiers and downstream contracts must remain consistent with those platform-wide specifications. UI must follow `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md`.

### Asset 360 inventory review slice (schema 17)

Within **actual hardware**, place a compact “Observations & identity review” table beneath physical inventory. Columns are physical type/identifier, source and observation time, separate review status, evidence, and contextual review action. Use the shared table, tokens, Sheet, Select, Form, error and loading components; no new data-quality management page.

Manual-source registration requires `cmdb.sources.manage` in the active project; display the evidence-approval meaning explicitly. Observation entry requires `cmdb.assets.update`, selects a registered own-actor source/evidence, captures physical identity and observed time, and progressively reveals scoped runtime identifiers. Unknown component model/slot are disclosed; never infer them from Expected templates. Review shows evidence and all identity keys, offers an authorized exact existing-CI match or a new physical CI, and requires a rationale. New-CI acceptance is disabled when a visible exact match exists; backend also catches inaccessible or concurrent matches.

Required states: loading, empty, unavailable/retry, disabled permission/scope, submitting, candidate, historical/source conflict/rejected, resolved, stale/concurrent decision and readable domain errors. Success refreshes both actual inventory and observations. Cursor pagination applies to all lists; source/candidate selectors can load additional pages. Chinese/English and 390px layouts use the global Design System. Real-browser acceptance must register a source, submit an observation, prove submission alone creates no physical CI, review it, then verify actual inventory and GPU→Host lookup using real APIs.

### CMDB workspace navigation implementation

- Sidebar uses a single CMDB submenu: `/cmdb/overview`, `/cmdb/assets`, `/cmdb/models`, `/cmdb/relationships`. `/cmdb` redirects to overview. Existing asset/model detail routes remain unchanged and select their parent menu entry; Asset 360 is not a fifth permanent submenu entry.
- Expanded navigation uses shared Collapsible/Sidebar primitives; icon-only mode uses the shared DropdownMenu; mobile selection closes the navigation Sheet. A navigation entry does not declare the entire CMDB phase complete.
- Overview reads at most eight authorized current-project assets ordered by `updated_at desc`. Do not turn page length into total inventory or invent GPU/health metrics. Statistics wait for actual aggregate queries.
- Relationships initially exposes only source-backed physical component containment, with device search, server-side fact-state filtering, valid/known-time selectors and scoped cursor pagination. Parameters survive reload. Endpoint labels come from authorized CI reads, not UUIDs as names. Ports/connections/placements remain visibly unavailable until implemented; no substitute topology canvas.
- Expected realization, physical slots and installation remain separate subsequent domain slices, not implied by navigation or relationship read capability.

### Asset 360 hardware composition workflow (2026-11-10)

Within the existing hardware tab, compose three domain sections: Expected-versus-physical correspondence, observed hardware, and slots/installations; keep observation review available below. Do not create a separate management product. Tables use shared components/tokens, readable names, bounded columns and inner horizontal scrolling; create/link/install actions use shared Sheets, with bilingual loading, empty, permission, conflict, retry and success states.

Expected comparison shows source template/type, expected quantity, explicitly linked physical count and unlinked count. Unlinked never means missing hardware. Association selects a real reviewed component from the same Host, matching type and exact model when specified; reason and evidence are required. Close shows that hardware remains. Historical valid/known-time comparison is read-only, with an explicit return-to-current action.

Record individual physical slots from evidence, optionally parented to an actual component. Install/replace shows the target slot and the current occupant before confirmation. Remove ends installation only; it does not delete/retire the CI. Current and historical installation lists show readable component/slot names, times and evidence. Actual hardware shows its parent and slot when known. Refresh preserves failed form input and permits retry with updated asset revision. No template generates observed slots/components or a fabricated topology.

### GPU MIG detail and evidence review (2026-11-10)

Within Asset 360 actual hardware, GPU rows open an inline MIG detail section. Do not create an independent administration product or an empty GPU tab on unrelated assets. Scope GI/CI labels visibly to the selected GPU and configuration generation; show profile, optional MIG UUID, evidence and observed time, with technical CI identity available through copy. Page server-side, group loaded GI/CI rows by GI, and retain readable column widths with inner scrolling on mobile.

Separate hierarchy and observation-review tabs. Current/historical hierarchy supports valid/known-time selection and return to current. No reviewed snapshot means unknown, while an accepted empty snapshot explicitly has no active instances. Do not infer freshness or live allocation without a configured source.

The capture Sheet selects an approved MIG evidence source, recorded time, opaque configuration epoch and complete/partial coverage. GI/CI rows are structured fields; internal CI UUIDs and parent references are resolved by the client from generated contract types and current same-generation identity. Profile comes from captured source evidence, not a fabricated capability preset. A complete snapshot explicitly warns that omitted old instances will end. Review previews the hierarchy/evidence, requires a reason and distinguishes accept from reject. API success precedes success feedback; errors preserve input and version conflicts provide refresh/retry. Shared components, bilingual states and role-bound actions apply. No GPU reconfiguration or scheduler write controls are present.

### Physical interconnect evidence workflow (2026-11-10)

Asset 360 hardware rows open an inline Hardware Interconnect section, sharing the existing page and global components. It shows paginated typed PCIe/NVLink relations, readable endpoint labels, observed state, source-declared bandwidth or unknown, validity and provenance. Historical valid/known selectors preserve stable relationship identity. The relationships workspace uses the same real API and explicitly labels relation type; it must not label every peer as a containing device. No new topology canvas is introduced.

Capture selects existing authorized physical endpoints by asset and component, the exact relation type, validity/capture times, optional declared bandwidth and approved evidence source. UUIDs are not manual entry fields. PCIe direction is child→parent; NVLink is bidirectional. Explicit valid_to ends a known interval; missing observation never deletes a link. Review previews endpoints and validity, requires reason, and offers accept/reject with optimistic revision refresh/retry. Candidate capture is not canonical success; accepted facts remain observed, never fabricated verified/healthy facts. Loading/empty/error/permission/submitting states, bilingual labels, progressive source selection, server pagination and mobile table scrolling follow the Global Design System. Real-browser acceptance covers capture→review→current→explicit end→historical restore.

### 已实现增量：接口端口与点到点物理连接（2026-11-10）

Asset 360 的网络类设备提供“接口与端口”“连接关系”，关系与位置工作区复用同一连接视图。只选择真实资产/组件/端口，不要求手填内部 ID，不把型号 Expected 自动变为实物。端口展示类型、组件、能力速度与独立的配置/运行速度、IB GUID、事实层及来源；接口展示用途、MAC 和物理端口映射。未知值明确显示，更正保留 CI/历史；未知 GUID 可补录，已确认 GUID 与物理父级不可普通覆盖。

共享 Sheet/RHF/Select/Table/Token；登记与更正均要求证据和有效时间，双语、权限禁用、提交/错误恢复、游标、URL 时间与分页恢复。历史输入以浏览器本地时间转换 UTC，查询区渐进展开。物理连接选择两端真实端口，展示真实名称、事实层、线缆未知和“未经连通性验证”，不伪造速率/健康。结束连接需要明确时间及证据，保留历史。手机端表格内部滚动，页面不整体横向溢出。此增量不表示机柜位置、IPAM、breakout/LAG 或全量关系模块已完成。

### 已实现增量：上架、位置更正、下架与历史（2026-11-10）

Asset 360 的“机柜位置”与关系与位置页的机柜查询复用同一组件和真实 API。机柜以简洁上下文条展示精确绑定型号的可用 U 容量；无型号容量提示绑定型号，不猜测 42U/52U。列表呈现设备/机柜名称、起始 U 与占用高度、明确安装面、事实层、有效时间、证据和物理适配评估，不提供新的拓扑画布。

上架 Sheet 选择真实设备/机柜，填写半 U 位置、安装面、事实层、有效时间和来源证据；未知设备高度不默认 1U，未知安装面不默认 front。型号高度例外渐进展开。冲突在同一 Sheet 显示错误及该时间/事实层下已授权的机柜占用，保留输入供用户调整；不会自动覆盖占用。更正不改变关系身份，下架明确时间与证据并保留历史。查询时间按浏览器本地时区转换 UTC；URL 保存工作区 Tab、机柜、事实层、游标及双时态查询。历史模式不展示当前更正/下架按钮。

共享 RHF/shadcn/TanStack/Token；双语、加载/空/错误/禁用/提交和重试状态完整。手机标签从左侧滚动，表格内部横向滚动而非整页溢出。U 校验通过与物理尺寸/导轨/门体/承重完整适配严格分开；后者当前显示无法完整评估。电力连接、实测机柜几何、导轨/坐标富化与 Topology 专业图形跳转仍按领域开发顺序交付，不以本增量宣称整个“位置与电力”能力完成。

### 已实现增量：地址空间与前缀（2026-11-10）

“关系与位置”内增加“地址空间”Tab，不新增一级产品导航或独立 IPAM 管理产品。当前项目的已授权地址域列表展示名称、作用域、VRF 引用和说明；选择后读取真实地址域详情及游标分页前缀。URL 保存 Tab、地址域和分页，刷新可恢复；切换到其他项目时不能将旧地址域冒充当前项目资源。

共享 Sheet/RHF/Select/Table/Token；域表单只提供当前项目/当前部署范围，前缀表单明确 CIDR、可选网关、说明，生效时间渐进展开。IP 地址和 CIDR 完整显示并可复制，不把复制按钮替代实际字段；移动端表格内部滚动，避免将 IPv6 的前缀长度拆到下一行。规范化后的前缀从服务端读取，越界网关/重复前缀在原表单显示错误且保留输入。双语、加载/空/错误/禁用/提交状态齐全。

无 IPAM 权限显示具体权限状态，不误报空列表；资产编辑权限不自动获得 IPAM 写权限。未知网关显示“未登记”，未来 valid_from 显示尚未生效；没有虚构利用率、地址分配、网络部署或连通性。租户级地址域授权配置、接口分配/计划提交与发布恢复仍未交付。

### Implemented engineering revision and cable detail interactions
The existing Overview offers a compact engineering-fact capture action and exact manifest selected by cmdb_revision_id in the URL. Show effective/knowledge times, key section counts and progressively disclosed checksums/reference links. Clearly distinguish the frozen manifest from the live recent-assets list and from Kickoff Release publication. Only assigned authorized assets enter the capture.

Cable Asset 360 reuses the identity tab for typed specifications, planned/observed selection, source evidence, record/correct Sheet and URL-restored valid/known-time queries. Empty numeric fields remain unknown. Never seed an observed form with stale planning query data during a fact-layer switch. Shared tokens/components, bilingual labels, current scope authorization and browser desktop/mobile acceptance apply. Router, storage_appliance, switch_tray and bmc_or_manager reuse the existing endpoint UI where applicable; no additional product page is created.

### 同型号批量绑定（2026-11-10）

资产清单支持跨页选择，选择随工程上下文隔离；同类型选择可复用现有型号目录/Revision 预览执行批量绑定，首台预览仅为参考，服务端逐台检查。结果明确成功与冲突，保留名称与原因；刷新失败项后仅重试失败项，不能重复提交已成功设备。CSV 导出仅包含当前已授权选择项。复用共享 Checkbox/Table/Sheet，支持中英双语与移动端表格内部滚动。

### 外部身份历史表达（2026-11-10）

Asset360 外部标识默认读取当前双时态切片，展示查询时间；全部历史与指定历史时间为明确操作，URL 可恢复。每条标识展示有效/获知区间及核实状态，不将旧 SN、运行时 epoch 或未核实别名呈现为当前已验证事实。切换时间需重置分页；返回当前清除历史表单条件。

### 工作区批量编辑与版本内资产（2026-11-10）

资产清单复用共享 Sheet/Table/Input 批量编辑名称及设备子类，按项展示结果；失败项重新读取当前版本后再编辑，成功项不重复提交。权限/作用域沿用资产规则。Asset360 摘要分开表达型号预期与已登记物理组件；无型号为未知，零记录不表示完整发现。总览保存版本后按需展开精确版本资产列表，服务器分页；旧名称和资产版本来自快照，“打开当前资产”明确进入实时详情。加载/错误恢复、中英双语、移动端内部滚动沿用全局体系。


### Asset history, sources and shared identity review

Asset 360 includes a URL-restorable history/sources tab. Show real change entries and typed observation receipts with recorded/observed times, evidence and separate receipt/resolution states. Missing effective time is unknown, never inferred. Use cursor pagination and progressive assertion disclosure. Pending device identity reuses the existing review Sheet, displays manufacturer/provider/evidence, and confirms the original asset only. No dedicated serial management product or manual internal-ID targeting. Refresh identity after confirmation without requiring a page reload. Preserve shared tokens/components, permission-disabled actions, bilingual labels and mobile internal scrolling.


### Retirement interaction

Asset 360 offers permission-controlled retirement in the existing shared Sheet. Require a human rationale, clearly explain retained identity/history and unchanged physical facts, preserve input on errors and permit revision reload. Show recorded rationale and actual effective time in history. Disable submission while pending and hide the action for retired/replaced assets.


### Delivered asset list bulk interactions

Selected assets expose export, model binding, ordinary field editing, project/deployment assignment and retirement. Assignment and retirement reuse the shared result Sheet with read-only asset rows, appropriate explanation/confirmation, real scope names and per-item conflict results. Refresh and retry failures only, retaining explanation and target selection. Never edit scoped identity through the ordinary batch field form. Selection and an open batch dialog are bound to the current tenant/project/deployment context.


## 型号目录：类型驱动工作台（API 1.2.0，2026-11-15）

本节约束列表、详情、新建型号与配置录入；继承全局 Design System 和 Component Stack，不创建第二套视觉或分类体系。HTTP、分类与写入以原 CMDB OpenAPI1.2.0、原 API-CONTRACTS.md 冻结章节为准。

| 页面／动作 | 数据与组件 | 必须保持的行为 |
|---|---|---|
| 目录列表 | `GET /cmdb/catalog` + 生成Client；共享Collection/Table、Select、Input | 服务端按既有model_type、厂商、状态、目录及搜索组合筛选；变更筛选清游标。平台默认已发布，自定义目录默认全部；显式“全部状态”保留。不得取一页再浏览器伪筛选，不逐行请求完整模板。 |
| 目录关键参数 | 所选精确Revision的specification；CatalogKeySpecs | 线缆优先长度／两端接头／构造；光模块优先封装／总标称速率／光接口与独立光口；设备和组件各展示对应参数。类型不得从型号名称推断。 |
| 型号详情 | ModelSpecification + 原精确Revision/来源/结构/兼容性/绑定接口 | 主区展示本类型关键信息；其他已登记规格渐进展开，不打印JSON对象。服务器和NVL72的预期组成按原模板明确呈现，绝不当已发现硬件，也不把扁平计数擅自乘成嵌套BOM。 |
| 新建型号 | 小型共享Sheet；CmdbModelCreate.initial_configuration | 先选真实类型，再选厂商、型号、首个配置名称。型号与首配置原子创建，随后进入规格工作区，不再弹出第二个重复身份表单。 |
| 配置编辑 | 独立内容工作区 `?edit=1`，沿用项目路由/AppShell | 不把完整规格／四类模板塞进巨大Drawer。新建、编辑草稿、复制发布版本仍使用原Revision命令；已发布版本不覆盖。返回、刷新和版本选择保持精确ID及站内return_to。 |
| 类型化规格录入 | ModelProfileEditor；受控规格模板1.1.0 | 只提供相应类型字段；GHz/Gb/s/GB等显示单位转成API的Hz/bps/bytes；未知删除对应值，不填零。CPU/DIMM/NIC/HCA/DPU/NVSwitch/存储/电源等按各自规格，不套GPU或机柜表单。 |
| 模板／资料／扩展 | 原组件/槽位/接口/端口编辑与来源功能；共享控件、渐进展开 | 功能保留；组件引用按兼容类型选择，改变组件类型清除旧引用。受控低频扩展与逐字段来源放高级区域；正常录入不要求用户写JSON。空草稿可保存，来源和完整度在审核／发布核查，不提前加采用／入库门禁。 |

线缆、光模块、转接器在列表、筛选和录入中独立。无源光纤不填写协商速率／现场路径长度；双路2×400G与单路原生800G区分；QSA不是光模块；额定功率不等于实测负载。机柜容量、外形尺寸、可用深度与安装导轨分别表达。既有中立infrastructure profile及旧扩展字段不构成第二分类，唯一目录分类仍为model_type。

Scope只来自现有项目路由／共享适配器；目录内部所有权继续使用既有规则，前台称“平台目录／自定义目录”，不新增租户选择。权限由后端执行，只读用户不打开可写配置工作区。加载、空结果、失败重试、保存中、审核／发布状态、未知值、错误与过期版本沿用共享组件，所有类型标签和参数保持中英双语。

实现映射：Catalog.tsx负责查询、筛选、版本与路由；CatalogForms.tsx负责原API录入；ModelProfile.tsx只负责类型化标签／单位／展示映射，不是第二套DTO或数据模型；CatalogDetails.tsx保留结构、兼容性和绑定。真实浏览器1440×900／1920×1080及单位回读、草稿、返回上下文证据见docs/qa/cmdb-catalog/。既有Topology冻结视图与工程事实不改。

预置配置复用也必须走真实API：按类型查询平台当前已发布配置，用户选定稳定Revision ID后仅按需GET该精确版本，完整保留组件、槽位、接口、端口与证据；新复制记录based_on来源。不得重新引入前端catalog-seed JSON作为运行时资料源，不得在复制时清空槽位／接口或编造资料版本。无当前类型预置时不显示无效入口；读取失败保留现有输入。


## Asset 360 presentation closure — 2026-11-15

This UI implementation inherits §5 and §11.2–11.6 plus the existing global Design System/Component Stack. It changes no frozen CMDB/Topology HTTP contract, consumer contract, generated type, database model or fact. CMDB APIs remain the only production data source.

| Design requirement | Delivered UI / existing API mapping |
|---|---|
| Canonical identity header and useful overview | AssetDetail + AssetOverview: actual type icon, readable name/model/configuration, lifecycle, copyable CI; separate identity, recorded placement, exact-bound model expectations and source engineering fields. No template creates an installed fact. |
| Progressive, type-aware information | Overview default; identifiers/time controls, actual hardware, endpoints, connections, placements and history remain accessible. Rack reads its existing geometry API; Cable retains the specification editor and links by stable Cable ID to frozen Cabling, with no rack-placement requirement or irrelevant component KPI strip. |
| Existing API precision | Single-asset API is authoritative; optional readable list-projection fields are used only after exact CI+object-revision equality. Model identity resolves uniquely from exact canonical name/manufacturer, then reads the bound Revision ID, never latest. Failure/ambiguity preserves unknown and does not block other sections. |
| Facts and scopes | Source text/units, model Expected, observed components, lifecycle and verification remain distinct. Identifier families retain provider, producer generation, scope CI, last seen, evidence and dual-time history; missing epoch is not mislabeled as missing scope. |
| Hardware hierarchy | Physical inventory follows returned parent_ci_id with expandable rows and existing actions; pagination remains server-side. Parent context outside the current page remains explicit. Expected-realization, installation, MIG, interconnect and observation workflows are retained. |
| Actions/navigation | Basic edit shows changed-field old/new values, uses the existing patch API and preserves revision-error handling; role editing is limited to planned assets. Retirement is in More actions. Project/CI change resets local selections. Asset-list return retains filters; existing Topology links use owner/selected/rack/cable and stable IDs, with no unknown-location fallback to an arbitrary rack. |
| Bounded requests | External aliases load only when selected. Connection rows use returned endpoint labels and stable Cable links instead of an automatic CI request per cable. Summary/model/dictionary requests are scope-keyed, cancellable and cached; no full inventory or relationship download is introduced. |

Known boundaries: configuration_refs/runtime allocation/baseline remain unavailable in the existing API where their authoritative producer projection is not connected; no empty control product is added. The current CMDB connection-list contract cannot filter directly by Cable ID, so exact cable endpoint exploration uses the already frozen Topology entry instead of scanning all connections or extending an API. Scope-restricted or ambiguous model metadata remains unknown; actual hardware and field completeness follow gradual producer enrichment. Real/API-backed screenshots, request counts and explicit UI-only hierarchy fixture verification are recorded in `docs/qa/cmdb-asset360/`; fixtures are not added to production paths or CMDB facts.


## Asset inventory presentation closure — 2026-11-15

Implements §4/§11.1 using the current CMDB asset/model/manufacturer APIs only. No API/schema/consumer-contract/database or Topology changes are authorized by this frontend closure.

- One compact heading/action region retains create, GPU identity lookup and model-directory access. Asset names use real type icons plus readable type/role and a short CI display suffix; full identity and navigation still use the complete stable ID. SN values are visible beside copy controls.
- Mixed inventory defaults to core identity/model/location/lifecycle/fact columns. A specific supported equipment type exposes registered/expected component summaries; Cable removes irrelevant serial/component/placement columns and shows only source-declared specifications already present in the asset response. Rack is not treated as requiring placement inside another rack. No per-row profile fetch or invented endpoint/geometry summary is introduced.
- Filters are server-side and URL-restorable. Applied conditions show labeled removable chips; manufacturer filtering uses the existing dictionary. Model selection is a paginated lightweight search, not the full catalog editor. Canonical matching model types may narrow the query; generic Other is not forced to the catalog Other type because auxiliary subtypes exist. Identity-status/freshness filtering without an accepted parameter remains outside this UI, rather than being faked by filtering one browser page.
- Current-page select-all is named explicitly. Cross-page selection remains scope-bound and displays how many selections are visible/on other pages or filters. Existing bind/edit/assignment/retirement permissions and API limits remain unchanged; assignment/retirement are in More actions. CSV exports only selected rows, retaining original identifiers plus available model/variant/SN/role/location values. It does not export all project assets implicitly.
- Quick preview reads the selected response row, shows useful identity/model/role/location/state/update fields, progressively reveals technical identity and links to full Asset 360. It makes no extra enrichment requests. Keyboard row preview and Escape restore focus; sticky identity cells share hover/selection feedback. Project/deployment changes reset transient dialogs/selections.
- Evidence: `docs/qa/cmdb-assets-list/`, real API-backed 1440/1920 screenshots and read-only browser checks. Unknown project fields remain unknown; specifically, missing typed cable endpoints/geometry in list responses are not obtained by per-row traversal or derived from names/models. No production-scale SLO is claimed.


## Project asset overview closure — 2026-11-15

This implements §3 with one live project aggregate and at most eight recent asset rows, not page-derived inventory totals. The compact scale/fact strip, asset composition and model Top5 (Apache ECharts), neutral registration coverage and recent activity replace the former table-first overview. Type composition defaults to equipment/facilities (all non-cable asset CIs); an explicit all-assets switch includes cables. Cable-only projects default to all assets. Graphs expose exact counts and stable type/model drill-down; model totals merge configurations by stable Model ID, never by name. Remaining bound models and unbound equipment are explicit. Layout, optional metrics and categories follow actual query results, without static project assumptions.

The additive read-only CMDB API1.3.0 `GET /cmdb/overview` supplies all authorized current-project totals in one SQL statement; sort/cursor of the recent list cannot change these totals. Physical GPUs are distinct observed/verified physical component CIs, never Expected templates or predicted model capacity. Location coverage only concerns declared rack-placeable compute/network/storage types, excluding cables and rack containers; missing planning serials are neutral registration gaps. Fact-state counts describe stored assets, not Kickoff workflow completion or acceptance. Empty/no-project, error/retry, loading, bilingual, keyboard links and project/deployment request cancellation are required.

Current live totals and explicitly saved engineering-fact manifests remain separate. The secondary inline version section preserves the existing capture, exact revision manifest and member pagination; the capture's own Sheet is not nested inside another Sheet. Viewing the overview does not capture, publish or change facts. Frozen Topology consumption, prior CMDB operations and core data model are unchanged. Real desktop browser evidence: `docs/qa/cmdb-overview/` (1440×900 and1920×1080).
