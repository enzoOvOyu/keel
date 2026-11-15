# 低交互工作台：详细交互流程与状态规范

## 1. 交互目标

最少交互不是让用户逐条确认，也不是隐藏不确定性。目标是：系统自动完成确定性工作；将不确定性聚合成少量可批量处理的决策；只在需要用户提供新事实或作出高风险决定时中断。

产品主要形态是工作台、数据表、差异对比、证据抽屉和批量操作。聊天只作为辅助入口，不能成为唯一操作方式。

## 2. 项目开局总览

首屏必须回答五个问题：
1. 当前项目有多少规划/实际资产、机柜、组件和连接？
2. 最近一次导入处理到哪里，是否有失败/部分成功？
3. 拓扑、网络、装机各自是否 Ready，阻断原因是什么？
4. 用户现在最值得处理的 1-3 类问题是什么？
5. 当前发布版本及其数据是否 Stale？

不要用单一总百分比代表项目可交付。进度数字必须标明分母和统计范围；未知数量不得显示为 0。

## 3. 多文件导入流程

### Step 1：选择/拖入文件
- 支持一次选择多个文件。
- 项目上下文明确显示；无权限项目不可选。
- 显示文件名、大小、类型、checksum、上传状态。
- 允许移除文件；上传后原文件不可被解析器修改。

### Step 2：自动识别资料意图
- 系统自动识别每个文件/Sheet 的业务意图，可以一份文件多个意图。
- 用户只需在低置信度或多意图冲突时选择：基础资产、机柜落位、P2P、IP Plan、装机配置、供电等。
- 用户确认的表头映射保存为可复用 Mapping Profile（项目/客户范围由权限控制）。

### Step 3：处理预览
显示将处理的对象数、识别到的类型、数据覆盖范围、匹配到已有资产数、预计新增数、疑似更新数、冲突数、未识别数。预览统计必须由解析/匹配结果产生，不能由 AI 自由估算。

### Step 4：自动处理
显示阶段进度和计数：解析、标准化、匹配、关系解析、校验。提供后台运行、离开页面后继续、取消（安全阶段）和重试。不能出现长时间无反馈的“处理中”。

### Step 5：聚合核查
默认显示问题组而不是成功行。每组显示数量、风险、示例、影响场景和推荐动作。用户展开后可查看原文件位置与前后值。

### Step 6：提交
提交前展示新增/补充/更新/关系变更/冲突解决数量。高风险变更需显式确认。支持按安全边界分批提交；返回成功、失败、跳过计数和可恢复状态。

## 4. 核查工作台交互

默认采用一张问题分组表；选中某组后在侧边抽屉查看证据和候选。不要固定三栏大工作台，不要为展示 AI 推理过程占用主界面。

问题分组至少包括：未匹配型号、身份冲突、疑似重复资产、规划/实际不一致、机柜 U 位冲突、端点未匹配、端口/介质不兼容、IP 冲突、配置兼容性 Unknown。

每行必须显示：对象、字段、当前值、候选值、来源、事实状态（Planned/Expected/Observed/Verified）、风险、影响场景、建议动作。

操作：接受候选、选择已有对象、创建规划对象、应用映射、修改值、标记待现场发现、忽略本次、驳回。忽略本次不能等同于修复；阻断问题不能通过忽略绕过门禁。

### 批量操作
- 批量动作前显示选择数量、涉及实体、变更字段、受影响场景和风险。
- 提供少量样例预览及“查看全部差异”。
- 对相同低风险映射允许一次确认并保存规则。
- 不允许把同一字段值批量覆盖到不同型号/不同接口而不展示适用范围。
- 批量提交使用 expected_revision；过期返回冲突并要求刷新差异。
- 支持可逆操作撤销；不可逆动作不提供伪撤销，使用补偿变更。

## 5. 基础数据与拓扑审核

- 基础资产表支持按类型/状态/型号/机柜/身份状态筛选。
- 资产详情使用抽屉，展示身份、型号继承、组件、接口、来源、变更历史。
- 拓扑审核复用既有五个拓扑视图；在图上定位问题对象，右侧显示问题和证据。
- 用户可批量审核同类落位/端接问题，不要求逐台打开设备详情。
- 规划关系和现场观察关系用不同视觉标记；不得把 Planned 显示为 Verified。

## 6. Fabric IP 规划工作台

主表列：资产/规划资产、设备名、接口/规划接口、MAC、Network Profile、Subnet、IP/CIDR、分配状态、匹配状态、校验状态、来源。

流程：选择 Fabric/Network Profile -> 导入 IP 表 -> 自动识别和匹配 -> 展示匹配覆盖率及异常组 -> 批量处理 -> 提交 IPAM -> Readiness。

- MAC 从已有接口事实继承；缺失时显示“待发现”，不能强迫手填。
- 未到场设备允许 IP 绑定 Planned Interface。
- 多个接口/网络的 IP 必须分别呈现，不把 IP 简化为 Server 字段。
- 重复 IP、网段外地址、保留地址、错误 VRF/Network 关联按规则分组。
- Anycast/VRRP 等共享地址只能走显式地址共享模型和策略。
- 支持 CSV/XLSX 导出错误清单和匹配结果。

## 7. 装机配置工作台

- 先选项目 Provisioning Profile 或创建模板。
- 系统按型号 revision、硬件 variant、NIC/DPU、OS/软件栈分组。
- 展示“继承来源 -> 项目覆盖 -> 设备例外 -> 最终解析配置”。
- 设备列表默认只显示缺失、Unknown、不兼容和例外项；成功继承设备折叠显示。
- 应用模板前显示影响设备数、差异、兼容性来源和可能阻断项。
- 镜像使用不可变 ID/digest；配置目标和实际执行结果分开。
- 例外可批量设置，但必须说明原因、范围和审批要求。

## 8. 变更和发布交互

- 变更预览显示字段差异、来源、受影响对象和受影响场景。
- 发布前显示错误/警告/信息，列出依赖 Release 和其状态。
- 发布动作创建不可变 Snapshot；显示 Release ID、revision、schema version。
- 发布后显示每个消费者的接收/消费回执，不把“已发布”显示为“已部署”。
- 依赖变更使对应 Release 标记 Stale，并说明原因和重新验证入口。

## 9. 状态与反馈

必须覆盖：idle、uploading、inspecting、processing、awaiting_review、partially_committed、completed、failed、cancelled、retryable、stale、permission_denied、AI_unavailable。

列表/抽屉统一显示状态文本和下一步操作。颜色不能是唯一含义。SSE 断连后显示连接状态并通过查询恢复。

## 10. 交互指标

产品埋点测量：每千条记录人工动作数、自动匹配接受率、人工纠正率、错误自动接受率、平均核查耗时、批量操作比例、导入重试率、每个场景补录字段数、发布阻断问题关闭时间。

核心指标是错误自动接受率接近零、人工交互集中在不确定项；不能只优化点击次数。

## 11. 页面范围控制

Kickoff V1 只实现四个一级入口：开局总览、资料导入、场景准备（拓扑/网络/装机三个 Tab）、数据发布。不要将基础数据、型号库、数据质量、变更、Skill 对话拆成独立复杂页面。

“补录”必须表现为聚合任务，而不是逐设备详情表单：同类缺失项合并、一次输入批量应用、只有例外项单独展开。任何需要用户填写的字段都必须显示缺失原因、消费场景和来源/继承状态。


### Interactive network input closure — 2026-11-15

The user-approved Taskbook network-input appendix replaces the ambiguous combined Network goals/constraints card. Keep the three macro phases. Inside Engineering Input, power basis belongs to resources; Network Connections shows actual technology, high-speed cabling preference and group-level native/declared channel alternatives; Redundancy/Expansion is an independent section with finite network separation patterns, power single-feed-loss capacity and reserved U. Workload and inactive customer-uplink controls are removed without deleting old input snapshots.

Read exact model capability data in one batch, aggregate equivalent port families, expose a mode choice only when the model provides alternatives, and apply it to that group rather than every device individually. Show physical ports versus planning channels/rates. Location constraints open the existing group editor. Optional notes are AI context, not an automatic human review task. Original resource/room geometry, model binding, review/commit/Release and source-import workflows remain. Do not invent modes for a bound old Revision or silently switch to latest. Physical optic/assembly demand is labeled distinctly from cable SKU quantities and logical links. Real screenshots: docs/qa/kickoff-network-input/.
