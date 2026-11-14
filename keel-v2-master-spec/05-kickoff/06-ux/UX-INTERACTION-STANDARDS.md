# 前端信息架构与轻交互规范

## 1. 定位

Kickoff 是重后端逻辑、轻前端交互的工程数据准备模块。界面不是让工程师管理所有 CMDB 对象，而是让工程师快速完成资料导入、少量异常处理和场景数据发布。

## 2. 只保留四个一级入口

### 2.1 开局总览

只显示：
- 项目资产/机柜/连接的基础数量（明确规划/实际口径）。
- 最近导入任务及处理结果。
- 拓扑、网络、装机三个场景状态。
- 待核查/待补录/阻断问题数量。
- 一个明确的“下一步处理”入口。

不做复杂 KPI Dashboard，不展示与开局决策无关的图表、趋势、排名和大面积说明卡。

### 2.2 资料导入

这是主入口。支持多文件上传，自动识别资料意图和 Sheet；展示处理统计；默认聚合异常；提供差异预览和批量提交。导入成功记录折叠展示，不要求逐行审核。

### 2.3 场景准备

统一的场景准备入口，按三个消费场景进入各自工作台；入口与工作台共享 Kickoff 页头和页内导航：
- 拓扑：复用现有五个拓扑页面/组件，以问题定位、来源证据、审核和发布为补充，不复制拓扑编辑器。
- 网络：一个批量 IP/接口映射工作台。
- 装机：一个项目模板、设备组继承、例外处理工作台。

不得把三个场景扩展成三套独立的资产管理门户。

### 2.4 数据发布

仅展示场景 Ready 状态、阻断项、当前 Release、发布时间、下游消费回执和失败重试入口。不建设复杂发布编排器。

## 3. 统一交互模式

前端主要只有四种交互：
1. 上传文件。
2. 异常分组审核。
3. 分组批量补录。
4. 场景发布。

详情统一使用行内展开或抽屉。聊天不是主流程，不得要求用户通过对话完成结构化录入。

## 4. 核查交互

默认只显示需要用户处理的组：未匹配型号、身份冲突、重复候选、端点不匹配、U 位冲突、IP 冲突、兼容性未知等。

每组显示：问题类型、对象数量、影响场景、推荐处理方式、来源样例。展开后显示记录表格及原文件定位（文件/Sheet/行/列或单元格）。

支持：批量接受、批量选择目标对象、批量修改同一字段、应用映射规则、标记待现场发现、驳回。批量操作必须显示影响数量和覆盖旧值数量。

不要把所有正常记录显示为待审核，不要为每条记录弹出确认框。

## 5. 网络补录交互

一个表格工作台，支持 IP 文件导入、自动匹配、异常筛选和批量提交。

默认列：设备/规划设备、接口/规划接口、MAC、网络 Profile、Subnet、IP/CIDR、匹配状态、校验状态。

操作顺序：选择网络 Profile -> 导入文件 -> 系统匹配 -> 用户处理未匹配/冲突组 -> 批量提交。

MAC 缺失显示“待发现”，不强迫手工填写。未到场设备允许绑定 Planned Interface。普通成功行不需要人工确认。

## 6. 装机补录交互

一个项目模板和设备组工作台：
- 选择或创建项目装机模板。
- 系统根据型号 revision、硬件 variant 和 OS 兼容性自动分组。
- 显示每组设备数量、继承配置和异常数量。
- 一次应用模板到整组。
- 只有缺失、不兼容、未知和设备例外进入处理列表。

禁止逐台重复填写相同 OS、镜像、驱动、BIOS 和固件配置。

## 7. 交互状态

必须清楚区分处理中、待审核、部分成功、失败可重试、完成、被取消、AI 不可用、数据版本过期和无权限。SSE 仅用于状态通知，页面刷新后仍可通过 API 恢复任务状态。

## 8. 明确禁止的前端发散

V1 不开发：独立 CMDB 全功能管理门户、独立数据质量中心、规则可视化编辑器、Agent Chat 工作台、复杂工作流编排器、独立变更管理门户、重复拓扑绘制/机柜编辑器、每种文件一个专属向导。

前端沿用项目现有 React + shadcn/ui 和 design-system。不要为追求“完整”新增大量页面、卡片、抽屉和重复说明。

## 11. 已识别结果、人工例外与入库依赖（2026-11-11）

- 导入任务内采用共享 Tabs 渐进展示：识别摘要、识别结果、处理过程与来源、审阅与入库。保持既有四个一级入口，不建立独立审核产品。处理中默认显示真实后台阶段；未处理、失败和取消不得展示为全部成功。
- 摘要先展示实际识别数量和需要判断的问题组。后端 `review_lane` 区分 attention（来源/身份/规则例外）、dependency（正式关联尚未完成）、reference（保留的物料汇总）、ready（可批量审阅）、closed（已作决定或已提交）。这些是读取分类，不替换 review_state，不批准事实，不跳过权限、版本、身份、关系或入库门禁。
- `review_summary` 按当前候选实时聚合；engineering_summary 是识别时快照，两者不可混用。检查全部候选规则，不能让最后一条型号依赖遮蔽之前的来源或身份冲突。物料汇总的额外未映射列不触发资产逐行审核，字段保留供场景差额判断；真正来源冲突仍归 attention。
- 同类型/厂商/来源型号归为一组配置依赖，默认折叠型号明细，复用既有批量选择已发布型号接口。端接两端名称和证据齐全但缺少正式端点时归关联依赖，不要求重抄或逐根确认。缺端名称、同端自连、身份多义仍需处理；历史尚未完成的端点解析不得宣称唯一性已通过。
- 每个问题说明“识别出了什么、为何需要判断、下一步如何处理、影响多少记录”。候选抽屉先展示具体依赖/决策与来源，字段改写折叠为按需修正，保留批量审核和批量型号关联。不得把修正源字段当成默认必填表单。
- 区域映射只在处理来源页的高级修正中展开。逐字段证据按需打开，正常来源无需重新映射。并排多区域表格中，另一有效区域已解释的列不是本区域的未映射字段。
- 契约：KickoffImport.review_summary；KickoffCandidate.review_lane；KickoffReviewGroup.review_lane/subject_label；候选列表 review_lane 筛选。group_id 是不透明游标分组标识，包含分类及型号分组，客户端不得自行拼接；服务端仍兼容旧 issue_type/导入+issue_type 筛选。
- 验收路径：摘要→型号组/连接依赖→记录与证据→处理来源与高级映射→批量审阅/入库入口；检查实际 API、中文/英文、手机宽度、无权限和空结果。不得通过只改标签把未解决依赖伪装成正式就绪。

### 关联依赖解除后的继续操作

- 在识别摘要提供“刷新工程关联”，说明只使用已有结果重新匹配最新型号、设备与端口，不重新上传/解析/调用 AI。显示实际已处理数量与可审阅数量；失败保留已完成批次，允许原命令重试；版本改变时明确从当前版本重新开始。
- 批量和单条型号关联均可查询最新授权目录，按设备类型选择型号，再选择已发布配置与 Revision。不能因为旧 choices 为空而隐藏型号选择；也不能自动选择一个未显示给用户的版本。模型建议与用户明确选择区分保留。
- 继续复用批量型号关联/审核/提交接口。刷新不等于确认，目录候选不等于已发布，型号批准不等于实际硬件存在。设备提交后仍由既有服务解析下游端点，不另建一套关系流程。

### 2026-11-11：Kickoff 前端导航按任务分层

按用户最新导航要求，将识别工作区从上传页独立出来，复用原有页面内容及操作，不新增业务模块：
- `/kickoff`：开局引导和下一步入口，不重复展示任务清单或上传表单。
- `/kickoff/imports`：资料选择、上传、导入模式与开始处理；保留原上传交互，已上传任务统一进入识别工作区。
- `/kickoff/results`：唯一识别任务列表，保留状态、处理数量及继续分页。
- `/kickoff/results/:importId`：原完整详情，保留识别摘要、全部结果/证据、工程关联/型号处理、处理来源/高级映射、审核入库；`view=outcome|records|processing|commit` 保存详情位置，支持刷新与浏览器前后退。
- 兼容旧 `/kickoff/imports?import=…`（以及开局页原查询入口），通过replace跳转新详情，保留view；上传和重新处理均进入新任务详情。场景准备与发布入口的既有阶段状态不变。
此变更只涉及前端路由、导航和入口归属；没有删改已实现业务操作，没有修改后端/API或数据库。

### P5 场景准备接入（2026-11-11）

/kickoff/scenarios 为 Topology 准备入口：选择所需视图，复用授权项目资产，固定 CMDB Revision 后按问题组展示剩余输入。当前实现草稿、准备检查、分组结果、复用 CMDB 批量型号关联及既有编辑入口；识别工作区继续负责原资料与候选审核。
当前规则覆盖型号、所选机柜视图的落位/几何、布线/追踪端口和角色未知；不要求实际SN/MAC。准备检查不等于完整发布门禁；五视图全部差额覆盖、内嵌批量补录、Release/stale/ConsumerReceipt尚待后续同一P5主线收口，页面不得宣称已发布。

### 2026-11-11：Topology 补录工作台

按资料可采用、模板已有、真正缺失、冲突和能力边界组织任务。Sheet中展示对象/影响视图/来源，连续处理同组对象；保留来源候选版本和可查询证据。落位带入机柜/U位/型号高度，整组只补未明确安装面；端口直接采用已识别名称，根模板精确匹配时带入规格。未知类型显式选择，未声明速率保持未知，组件与分拆模式不猜。
保存逐项显示结果，失败续接保留成功项；之后提示重新计算固定版本差额。规划数据不升级observed，冲突不自动采用；未开放契约不展示无法保存的输入。原CMDB页面默认行为通过可选props保持。发布不属于本轮工作台交付。


### 2026-11-11 用户确认：型号增强与持续采用任务

- 型号是自动数据富化来源，不是设备采用门禁。唯一匹配到可读的已发布配置时自动关联精确Revision；没有匹配或存在多种配置时保留来源名称并提示可后补，设备身份和已知字段仍可正常采用。不得要求先建型号再采用设备。
- 匹配配置的规格、组件/槽位/接口/端口模板在待入库候选中保存为model_enrichment（Expected），并在详情展示；来源资料保持独立，不被模板覆盖。正式提交复用CMDB既有型号绑定和预期结构生成，不伪造Observed。
- 全选直接冻结服务端选择范围并创建持久任务，不把浏览器逐页下载当作批处理引擎。现有Kickoff PostgreSQL Worker执行准备与采用，按批保存进度；切页、刷新和关闭浏览器不取消任务。准备完成后一次预览/确认，后台执行审核决定，正式入库继续走既有提交命令。
- 未就绪的实际关系/身份异常与参考资料保留，不阻止同一任务内其他就绪记录采用。不得再以“检查型号”为默认阻断或让用户重抄已知配置。


### 2026-11-11 场景入口与工作台层级

- 项目内`/kickoff/scenarios`是Topology、Fabric、Provision三个消费者的统一入口，不直接呈现任一消费者的专属表单。入口使用共享Card/Button/Badge展示各场景范围与真实开放状态，不伪造Ready、Release或缺口数量。
- Topology补录工作台位于`/kickoff/scenarios/topology`；通过页内“场景准备”返回三场景入口。Fabric与Provision尚未开放时显示明确禁用状态，不扩展业务实现。
- 两层页面以及工程开局、资料导入、识别工作区复用同一个KickoffLayout：1440px内容宽度、Engineering kickoff页头、项目资料标记、页内导航及共享间距。场景工作台内仅补充轻量面包屑，不再实现第二套标题导航。
- 所有上述路径自动继承`/projects/:projectId`前缀及当前部署查询范围；本阶段不增加侧栏子菜单。


### 2026-11-12 识别工作区操作收口与采用互斥（替代旧任务面板交互）

- 导入详情保留三个标签：识别概览、工程数据、来源与修正。概览回答识别内容与真实异常；工程数据承载分类筛选/选择/证据；来源与修正保留原文件、映射和必要纠正。移除独立“审阅与入库”标签及摘要重复的浏览/来源导航按钮。
- 采用是主操作：默认采用全部或当前筛选；选中行时采用所选。准备结果在原操作位置内联显示数量、型号复用与确认操作，确认后后台连续执行既有审核与可入库分组提交。不得在页面顶部堆叠任务卡、自动弹窗或切换用户当前标签。型号未匹配只提示可后补；手工型号、忽略与重新匹配收于次要操作。
- 同一导入任务仅允许一个有效采用流程，范围涵盖整理、待确认、采用和入库。后端在原导入行事务锁下检查互斥，前端各位置共享状态；其他页面或浏览器重复请求返回ADOPTION_IN_PROGRESS。待确认/整理选择可取消并保留记录，重新选择必须释放原选择。相关手工写入不得穿插修改锁定快照。
- /projects/:projectId/kickoff/tasks为统一任务记录页面：按导入查看资料处理阶段、采用历史、入库分组、真实失败信息和分页；历史遗留可提交/失败分组在此提供继续/重试入口。主流程仅展示当前进度与简短结果，详细记录按需打开。
- “已确认”与“已入库”分别统计，不将因真实身份/关系/整组依赖而保留的记录伪装成入库成功。后台采用复用既有CMDB提交门禁、原子分组与证据规则，不增加调度器。


### 2026-11-12 三步确认、冻结、入库（替代合并采用入库按钮）

- 识别概览的统计前保留一个流程操作区：①确认候选并匹配→②确认采用→③入库CMDB；每一步只突出当前主操作。工程数据的筛选/选择工具条启动相同流程，按当前筛选或选中范围确认，进度原位展示。
- 第一步固定候选范围并自动匹配型号/工程对象；第二步明确确认采用，保存候选、匹配、型号Revision、来源文件ID/校验和及证据关联等冻结快照，进入frozen状态。两步均不得写入CMDB。只有第三步显式commit动作调用已有CMDB提交服务。
- 冻结快照不可覆写；提交前核对冻结候选版本，后续采用/入库仍按同一导入互斥。待入库批次可以取消并保留记录；正式事实不会因取消而删除。该导入快照不等同于正式Kickoff Release，不替代后续固定Revision/Release交付。
- 历史已确认未入库记录恢复到冻结待入库批次，保留已有decision和来源，不再次识别或批准。旧无效选择保留为取消历史，避免阻断恢复批次。
- 型号未匹配只提示可后补。已确认、冻结待入库、实际入库分别表达；未满足真实原子组依赖的资料保留待处理，不显示假完成。第三步仅重试未完成/失败分组，已成功结果保留。
- 来源与修正不放采用或入库按钮；任务记录页只读展示详细执行记录。取消、入库及重试仍在流程操作区，撤除日志页旧的独立提交入口。


### 2026-11-12 型号匹配入口独立显示

型号手工关联属于可选增强，不得依赖MODEL_REVISION_REQUIRED错误或dependency分类才能显示。识别概览的关联区域按来源设备类型/厂商/型号独立展示“型号匹配与配置”，包括已确认的设备，并保留目录入口、整组查看关联与分页。使用review-queues的source_model分组及同一group_id筛选候选；不读取整个文件的完整候选来拼组。冻结批次可查看配置，调整前先取消冻结；已入库设备在CMDB调整，不能通过导入候选修改正式事实。

### 2026-11-12 — 采用意图与依赖执行分离

有明确两端及来源证据、没有真实歧义的端接候选可确认采用并冻结；CMDB端点尚未实例化不构成采用门禁。显式入库阶段按已确认设备身份/别名复用或创建规划端口，再调用CMDB连接领域服务。参考物料不作为资产写入。未匹配的外部设备保持明确缺口，独立执行分组，不拖住其他可执行连接；不得将未知规格标为已验证。

Topology补充计算提交为持久任务，范围整理、固定Revision和差额计算由既有Go worker执行，切页不取消。工作台仅展示当前状态，执行及失败记录统一进入任务记录。Topology默认承接当前项目准备结果的确切Revision，指定UUID保留为高级历史读取；无准备结果引导场景准备，不静默消费latest。当前仅接通功能状态，视觉优化另行统一实施。


## 2026-11-12 — Existing Kickoff workspace information hierarchy

- Dependency chain: source upload → background recognition → candidate confirmation/matching → explicit adoption freeze → explicit CMDB commit → scenario gap preparation → exact-revision Topology consumption. Recognition counts are not committed facts or release readiness.
- Five primary project-scoped routes remain `/kickoff`, `/kickoff/imports`, `/kickoff/results[/:importId]`, `/kickoff/scenarios`, `/kickoff/tasks`; shared project navigation supplies `/projects/:projectId`. Task history remains a first-class navigation destination, not a header shortcut. Existing query-tab deep links remain valid.
- Overview is a live latest-batch briefing: source name, recognized device/connection counts, available decision summary, next processing/review action, recent batches and consumer destination. Label batch scope explicitly; missing counts remain unknown. Never fabricate project totals or stage completion.
- Recognition detail keeps evidence/results and exception groups in the main column; adoption/freeze/commit controls occupy a dedicated companion rail on wide screens and stack on smaller screens. The engineering-data tab retains filters, selection, pagination and evidence. Mapping corrections and optional model configuration remain secondary progressive disclosure, not a mandatory review of every record.
- Scenario landing retains Topology, Fabric and Provision; only implemented workbenches are actionable. Topology view selection precedes existing source/template/missing/conflict groups. Calculation remains a persistent background job, with details in task history and fixed-revision consumption.
- Prototype is an information/interaction reference only. No prototype-only modules, business actions, fabricated metrics or release publishing were introduced. Existing shared tokens, controls, authorization and API contracts remain authoritative.


### Task history — classified execution workbench

- Preserve the primary Task history menu. Categories are Source recognition, Adoption & commit, and Scenario preparation, persisted in `type` query state. Existing `import` deep links remain valid; contextual adoption/preparation links select the correct category.
- Recognition and adoption use a source-batch selector, automatically showing the most recent available batch if none is selected. Keep cursor pagination for batches, adoption records and processing groups. Scope project/deployment queries and preserve background polling.
- Use one aligned expandable list per category: task, time, state and progress first; counts, failures, attempts and revision identity in expanded detail. Processing/commit groups are secondary disclosure, not another wall of cards. No fabricated global totals.
- Keep one contextual batch/workbench return link. Exact historical topology is accessible inside a successful calculation record; do not repeat prominent navigation buttons on every row. Do not remove logs, historical revisions or explicit adoption/commit operations.

### 2026-11-13 — 识别工作区整体重排与工程数据主表（当前实施基线）

本节按用户本轮确认更新识别详情的信息架构，替代此前“概览侧栏 + 表前各一套完整采用流程”的页面安排；候选确认、显式采用冻结、显式CMDB入库的业务语义不变。

- **页面整体**：识别概览、工程数据、来源与修正保留既有路由和功能。概览和工程数据共用一个紧凑、原位持续显示的三步操作区；来源修正不承载采用/入库。无默认空白侧栏，不把完整任务日志或反复说明放在主操作区。
- **概览**：同一摘要展示本批设备、端接、独立落位候选与已入库记录数，区分对象计数与记录计数。展示真实例外，系统关联放在按需展开区域，型号匹配为可选增强。稀疏分组计数中未出现的类别按现有API零计数语义处理；整份摘要缺失仍显示未知，不用0伪装完成。
- **工程数据**：使用现有TanStack Table + shadcn Table，直接展示工程对象/CI、待入库字段、处理状态与详情操作。设备行展示名称、类型、型号、SN、已识别机柜/U位/安装面和已有角色；端接行明确A/B设备与端口，展示已识别线缆型号、介质、原文长度、模块与标签。其他已有端口、接口、IP和参考信息按候选类型展示，不输出原始JSON充当主表。
- **身份与事实**：已有对象只显示服务端target_ci_id/result_ci_id；未入库的新设备显示“新建后生成CI”，candidate_id只作为候选行身份，不冒充CMDB CI。主表适配现有content/diff/model_enrichment，不按名字推断机柜、不生成事实、不把型号Expected规格显示成实物发现。原文没有单位的长度标明原文，不能擅自加米。
- **筛选与选择**：分类、问题组和处理状态集中在一个工具栏，提供清除筛选，lane/status/group与当前view保存在原URL参数中；变化时清空旧行选择，查询遵循现有服务端分页且取消旧请求。已加载条数与当前选择数单独表达，不把50条已加载当作全批；完整筛选采用仍交给既有后台任务，不遍历下载全部候选。
- **操作范围**：概览默认整批，工程数据无勾选时按当前筛选、有勾选时按显式候选ID和版本；已创建批次始终展示服务端固定总数，不随着当前筛选重写范围。切换概览/工程数据保留表格选择；后台进度、冻结与失败恢复来自既有持久任务。禁用动作就近说明权限/处理阶段/无可采用记录原因。
- **渐进展开**：主表无需打开抽屉即可理解待入库内容；原有唯一详情Sheet保留字段差异、证据、型号模板与高级修正。批量型号配置、按型号组匹配、忽略候选、参考清理、原文件/映射修正和任务记录全部保留。详细匹配结果及执行历史回到型号窗口/统一任务记录。
- **范围**：本轮只重排已有前端能力，复用正式生成Client，不增加后端接口、字段门禁、资产模型或Skill流程。已有API尚不提供按实体类型/任意字段搜索的列表和整批选择契约，不能把已加载页的本地筛选伪装成全批筛选；后续若需要，应在原契约内一致补齐。

### 2026-11-13 — 识别概览整改

- 概览按“本批识别成果→真正需要判断的问题→型号配置/参考资料”组织；保留共享选择全部、采用、入库流程，不新增确认步骤。设备/端接为识别候选统计，已入库单列；不得将独立rack_placement候选数量当作设备机柜/U位覆盖率。现有摘要未提供真实位置覆盖聚合，本轮撤除误导计数，位置详情仍在工程数据查看，不下载全量候选在浏览器拼统计。
- 零人工问题缩为一行，有问题才按组展开；正常入库关联与人工例外分开，只有确定的完整端接依赖可标记入库时自动关联，其余保留中性关联状态。系统错误只展示原因与现有重识别/处理记录入口，详细错误留在统一任务记录；重识别本批资料不伪装为仅续做失败部分。
- 型号概览与型号窗口共用既有source_model分页查询/cache，显示未忽略设备候选的已关联/未关联配置数；有后续页时明确仅统计已加载型号组，不自动遍历全部页面。未关联包含尚无唯一绑定等情况，不等于全部未找到型号。现有接口没有独立多匹配总量，不伪造；多配置仍在型号窗口处理。
- equipment_profiles明确为“本次参考方案”，不冒充模型识别结论。原文件/来源、型号选择、查看关联、参考清理和任务记录入口均保留，未修改Skill、入库、API或CMDB模型。


### 型号组操作页 — API 参数与后台整组应用（2026-11-13）

- 本页是型号组命令参数页，不是设备明细/证据查询工作台。每行仅显示来源型号（辅助类别/厂商）、设备数量、已匹配/部分匹配/未匹配及关联数、选择型号操作。系统继续自动关联唯一确定的配置，用户处理未找到、多配置与错误匹配；原自动匹配重试保留为次操作。
- 选择型号在当前行内展开，复用正式目录的型号、配置及已发布Revision选择器；确认执行只提交来源型号组ID、所选Model Revision和幂等键，不从浏览器遍历设备ID，不逐页下载候选，不要求填写无意义的变更说明。移除窗口中的设备样例、配置来源和全量设备查询。旧API的sample_candidate_ids保持兼容，但本页不消费其详情。
- 后端任务持久化范围和所选Revision，分批应用尚未采用/入库的设备候选。明确选择可以纠正本组之前的匹配；已采用/入库记录不变。匹配不等于采用，不产生CMDB事实，不新增型号必填门禁，也不覆盖来源实例字段。
- 型号组汇总返回类别、来源名、可操作数量、操作占用和本组最近匹配任务元信息，一次分页请求支撑列表；不为每行单独查任务。仅活动任务期间轮询；本行显示进度，详细记录沿统一任务记录入口。关闭窗口/切换页面不停止已提交任务。
- 继续复用全局Design System、共享Table/Sheet/Select/Button与项目路由上下文；不改Skill或“候选→采用→入库”的主体流程。

- 型号组操作不得用刷新图标表示写命令。行内“自动匹配”明确提交后台任务；窗口“刷新状态”只读取组摘要。提交反馈应说明来源型号及处理数量，不让用户把刷新与任务执行混淆。

- 匹配提交/执行状态必须按型号组隔离：独立组允许各自提交后台任务，不因A组任务禁用B组。后端以实际候选交集防止同组重复或范围重叠；采用/入库仍独占导入审核范围。刷新和其他组完成不能关闭正在编辑的另一组参数。


### 识别工作区 — 同屏任务与详情（2026-11-13）

- 桌面以两张独立共享Card组成主从工作区，左“识别任务”、右“任务详情”，列宽1:10；左栏紧凑显示任务名、日期及处理提示，可独立滚动、继续分页。窄屏自然上下折叠，不缩小详情文字强塞双栏。
- 无指定任务时默认显示既有API倒序列表的最新任务；点击任务只切换右侧详情并在当前工作区以task查询参数保存选择，不再先展示独立列表再进入另一张详情页。原results/:importId深链仍展示相同双栏布局，来源/任务记录的既有链接保持可用。
- 选中任务使用固定侧边强调线和背景高亮；hover只提供轻背景反馈，不能改变选择；键盘焦点独立可见，aria-pressed标识当前任务。任务名截断只影响左栏展示，完整名字保留在标题提示与右侧详情。
- 切换任务清除上一任务的表格勾选、详情对象和过滤上下文；右侧原识别概览、工程数据、来源与修正及候选/采用/入库、型号匹配、任务记录等能力原样复用。读取继续使用项目隔离的生成Client与TanStack Query，不新增业务API或Skill步骤。


### 2026-11-14：开局方式二选一入口（当前导航增量）

按用户新要求，项目内开局先选择“智能资料导入开局”或“交互式工程开局”。本节替代旧文档中将 `/kickoff` 直接等同资料开局概览的入口定义，不改变既有识别、候选、采用、入库和场景准备业务语义。

| 页面/区域 | 数据与组件 | 交互/路由 |
|---|---|---|
| 开局入口 | 共享KickoffLayout、两个同级Link入口；不读取导入批次或启动任务 | `/projects/:projectId/kickoff`，默认无预选，选择直接进入对应分支 |
| 智能资料导入开局 | 原KickoffOverview及其真实批次、设备方案、型号匹配、继续处理入口原样复用 | 新聚合概览 `/kickoff/sources`；原 `/imports`、`/results[/:importId]`、`/scenarios[/topology]`、`/tasks` 保持可达 |
| 交互式工程开局 | 独立入口和明确“待接入”状态，具体流程待用户任务书 | `/kickoff/interactive`；此阶段无伪造表单/任务/入库，返回选择可用 |
| 分支导航 | 资料分支保留既有页内导航，分支顶部提供返回开局方式；选择页及待接入页不堆放资料操作 | 全部Link沿共用项目导航适配器；不增加租户选择或项目模式写入，不清理既有数据 |

旧 `/kickoff?import=...&view=...` 仍replace到对应识别任务。二选一是当前工作入口选择，不是不可逆项目锁定，不阻止旧深链或已有后台任务。新增文案有中英文，卡片整面可点击，hover/focus明确；默认不弹Dialog。后续工程开局接入本分支，不重建资料流水线。


### 2026-11-14：项目级开局模式互斥（替代上节可切换语义）

用户已明确：同一项目只能选择一种开局方式，因为后续两条流程都会大量写入工程数据。本节替代上一入口增量中“选择只导航/可切换/不锁定”的表述，其余资料页面路由与业务流程保留。

- 项目持久模式只有 `source_import`（智能资料导入）或 `interactive_engineering`（交互式工程），未选择为null；不是Deployment、浏览器偏好或导入任务的initial/incremental模式。
- 入口卡片首次点击后显示一次明确确认，说明确认后不可切换；交互式流程未接入的事实必须同时提示。确认成功才进入分支，取消不写入。已选模式显示“已选用/继续开局”，另一卡片disabled并显示“已冻结”和当前项目已选方式，不能只改颜色。只读用户能看当前模式和进入已选入口，不能首次选用。
- `GET /api/v1/kickoff/mode`读取，`PUT`原子选定，正式Kickoff OpenAPI **1.2.0**。服务端会话/`X-Project-ID`授权与已有`kickoff.import.read/create`权限复用；同模式重放不改操作者/时间，异模式409 `KICKOFF_MODE_CONFLICT`，无切换/解锁API。
- `kickoff.project_mode`项目主键裁决并发相反选择，保存选择人和时间。迁移00053把已有source_document/import_job项目归属source_import，不重写或重跑历史数据。兼容旧资料客户端：首次授权资料写操作原子选用source_import；选择交互式后，绕过前端直接上传/导入/审核写接口也拒绝。
- 资料分支深链在未选择或已选交互式时返回模式入口；交互式深链在已选资料时返回模式入口。共用的场景/任务页不另建资产或写入体系，已选模式的数据与后台任务保持原样。
- 新增前端mode查询按项目隔离，选定后更新缓存；409后刷新服务端模式。选择表单随项目切换重置。并发浏览器不能通过旧页面解开模式锁；真正写入由服务端检查，而非仅靠disabled。
