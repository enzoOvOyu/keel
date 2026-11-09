# Keel V2 Global Design System

**Version 2.0.0 · 全局唯一 UI/UX 权威 · 2026-11-09**

所有模块必须继承本规范。模块文档只能定义业务信息架构、字段与工作流，不得创建第二套颜色、字体、控件、导航和状态体系。实现源为 `packages/ui/src/styles.css`、`packages/ui/src/components`、共享 AppShell。Login、AppShell、Overview 是本版本的可运行视觉基准。

## 1. 视觉语言与设计目标

Keel 是 GPU Data Center Engineering Platform：精密、平静、清晰、专业，同时具有现代企业 SaaS 的完成度。采用深墨蓝导航与浅色工作区，冷中性背景、白色内容表面、节制的蓝色强调。视觉层次来自字体、间距、边界和内容结构，不靠灰色大矩形或堆叠卡片。

参考 Linear 的导航与信息层次、Vercel 的简洁与留白、Stripe 的表单清晰度；不复制任一品牌。交互与组件基础沿用官方 shadcn/ui + Radix。禁止玻璃拟态、霓虹、装饰性指标、巨幅空白、重复标题和过密的按钮墙。品牌区允许非常克制的深色光照渐变，用于表现工程层次；工作区不使用装饰渐变。

本次视觉调整不更改 API、业务逻辑、RBAC、路由或业务架构，也不得删除既有功能。后续开发不得以设计统一为名改写权限或数据契约。

### 设计质量与公开参考

- [Linear](https://linear.app/features)：借鉴收敛的导航密度、分组与文字层次；不复制其商标、界面或数据。
- [Vercel Geist Typography](https://vercel.com/geist/typography)：借鉴明确的标题/正文/标签层级与细边界；不能依靠几十个相同灰色卡片拼出后台。
- [Stripe Login](https://dashboard.stripe.com/login)：借鉴表单标签、输入留白、主动作与错误反馈；Keel 仍遵守本规范的双栏结构，不照搬其卡片构图。
- shadcn 是成熟的基础组件和交互实现，不是审美上限。允许在共享 tokens 下组合有设计感的业务页面；不能为了“统一”抹掉视觉重心，也不能在每个页面堆叠相同图标方块与嵌套卡片。
- 视觉验收必须关注构图、信息优先级、字体真实字重、对齐、疏密节奏与细节完成度。默认组件可用、功能跑通，不等于页面完成。

## 2. Design Tokens（规范值）

全部值由共享 CSS Variables 定义，Tailwind 映射语义名称。业务页禁止硬编码品牌色或另设局部 theme。深色导航是固定品牌表面，不等于全站 dark mode。

| Token | 值 | 用途 |
|---|---|---|
| background | #F8F9FB | 工作区画布 |
| surface / card / popover | #FFFFFF | 内容、卡片、弹层 |
| surface-subtle | #F2F4F7 | 辅助背景、Skeleton |
| foreground | #19202E | 主文字 |
| foreground-secondary | #687386 | 说明与元信息 |
| border | #E4E7EC | 卡片、分隔线 |
| border-strong / input | #CFD5DF | 输入边界 |
| primary | #465BD8 | 主动作、选中强调 |
| primary-hover | #394DC3 | 主按钮 hover |
| primary-foreground | #FFFFFF | 主按钮文字 |
| sidebar / brand | #111827 | 侧栏、登录品牌区 |
| sidebar-foreground | #AEB9CC | 导航普通项 |
| sidebar-accent | #243047 | hover / active 背景 |
| sidebar-accent-foreground | #FFFFFF | 活动导航文字 |
| sidebar-muted | #8996AD | 导航分组、次级信息 |
| sidebar-border | #273247 | 深色面分隔线 |
| brand-highlight | #B1C2FF | 登录品牌强调 |
| success / success-subtle | #18734D / #EAF6EF | 真实正常状态 |
| warning / warning-subtle | #95620B / #FFF5E0 | 注意、过期 |
| destructive | #C53545 | 失败、破坏性操作 |
| ring | #7394EF | focus-visible |

### 字体与排版

共享字体栈：Inter（拉丁字符）、Noto Sans SC（中文）、ui-sans-serif、system-ui、Segoe UI、PingFang SC、Microsoft YaHei、sans-serif。两款可变字体随工程自托管于 `packages/ui/src/fonts`，遵循 SIL OFL 1.1；使用 unicode-range 分片按需加载，font-display: swap，不依赖第三方字体网络请求。必须检查实际渲染字体及 400/500/600 字重，不能只写一个未安装的字体名就认为排版已经一致。中英同一层级，不用字距拉伸中文。

- 页面标题：28px / 36px，600，tracking -0.025em。
- 登录标题：32px / 40px，600；品牌主标题 desktop 44px / 1.2，mobile 28px。
- 区块标题：16px / 24px，600。
- 正文、表单：14px / 22px；表格 13–14px。
- 元数据：12px / 18px；分组标签 11px / 16px。
- 辅助文字必须可读，不以低对比灰色替代信息层次。
- 技术值用 mono + tabular-nums；UUID 不得作为租户、项目、部署的可见名称。技术详情中的 ID 可复制，不占主标题。

### 间距、形状、层级

4px 基础间距，标准尺度：4 / 8 / 12 / 16 / 20 / 24 / 32 / 40 / 48 / 64。页面边距 desktop 32px、tablet 24px、mobile 20px；区块间隔 32px，表单字段间隔 20px，卡片 padding 20–24px。

- 控件及轻量菜单圆角 8px，卡片与 Dialog 12px，Badge 全圆。
- 边界 1px；卡片只用极轻阴影，浮层用统一 overlay shadow。禁止厚重投影。
- Button/Input 默认 36px；登录 Input/主按钮 48px；移动端主要触点至少 44px。
- 表格行 44px，紧凑模式 36px；侧栏项 36px。
- 阴影与间距由共享组件控制，模块不自行调配第二套密度。

## 3. Sidebar / Topbar / AppShell

### 桌面

- Sidebar 固定 248px，折叠为 64px；深墨蓝表面，与浅工作区形成稳定分区。
- 顶部品牌区域 64px；品牌标记、Keel 名称及简短产品说明，折叠只保留标记。
- Topbar 高 64px，白底细分隔线；左侧 sidebar trigger 和 Tenant / Project / Deployment 上下文，右侧搜索、语言、通知和用户菜单。
- 内容区标准 32px padding；Overview 最大内容宽 1440px，数据表和工程画布可利用全部可用宽度。
- PageHeader 为标题、简短说明、右侧主次动作；不把标题塞进卡片。
- Sidebar 独立滚动，底部环境标识固定。选中项以浅亮文字、深蓝填充和细强调线标示；hover 与 active 有区别。

### 导航与阶段

保留既定分组与路由：Workspace（Overview/Projects）、Engineering Data（CMDB/Kickoff）、Infrastructure（Topology/Fabric/Provision）、Administration（按既有 RBAC 展示）。以后按已接受阶段引入 Automation/Operations，不能提前添加产品模块。

未开放模块保留可访问的阶段说明路由，用克制的阶段图标和 tooltip 表达；禁止每行重复“计划中”。其页面解释当前阶段，不显示虚构业务数据。管理项使用有区分度的 Lucide 图标，不能全部用同一齿轮。

### 上下文与通用入口

- Tenant 使用已验证名称和原有切换接口；切换保留原有缓存失效逻辑。单租户显示名称，多租户可选择；分页不能丢失当前名称。
- Project/Deployment 当前未开放时显示明确禁用选择器及说明，不伪造项目、不展示 UUID、不增加接口。
- 全局搜索本轮提供权限范围内的页面查找/跳转，明确检索范围；业务实体搜索依赖后续契约，不假装已经实现。
- 通知入口当前展示“尚未接入通知源”的说明，不伪装为已查询的零条通知，不出现假未读徽标。
- 用户菜单包含真实姓名/用户名、改密和退出，沿用现有行为。退出失败要能理解，不能留住已失效的登录状态。

## 4. Login 标准

采用官方 shadcn 双栏登录 block 的结构，复用现有表单和鉴权行为。

- >=1024px：品牌区约 45%，登录区约 55%，最小高度 100svh。
- 品牌区深墨蓝；顶部品牌，中部“GPU 数据中心工程交付”定位，静态等轴工程分层线稿作为主体图形，细网格与深色光照共同构成层次。图形是品牌纹理，不可被理解为真实网络或实时数据。
- 右侧白色/浅色面，表单最大 400px，垂直居中；不使用孤立小白卡。语言切换右上角；底部短产品说明与版次信息，布局不依赖巨大空白。
- 顺序：欢迎标题、登录说明、用户名、密码/显示密码按钮、错误反馈、主提交按钮、按需 SSO。
- 用户名/密码初始为空；autoComplete 正确；密码显隐有可访问名称与 pressed 状态。
- 提交显示 spinner + 动作文字，防重复提交；错误保留输入，与字段/表单关联；错误凭证、安全拒绝、限流按既有错误码展示，不改鉴权规则。
- SSO 仅展示后端已启用的 Provider；加载失败明确说明，不伪造入口。
- <1024px 单栏：保留紧凑品牌条，隐藏大拓扑纹理，表单宽度 min(400px, 可用宽度)，手机无水平溢出；软键盘打开时允许滚动。

## 5. 全局共享组件

以下全部从 `packages/ui` 使用，沿用官方 shadcn/ui + Radix 行为：Button、Input、Select、Label、Card、Badge、Table、Dialog、Sheet、Tabs、DropdownMenu、Tooltip、Alert、Skeleton、Toast（shadcn Sonner）。Lucide 是唯一图标集，不引入第二组件库。

| 组件 | 标准 |
|---|---|
| Button | 主动作实心蓝、次动作白底描边、工具动作用 ghost；同一区块只有一个主要动作；loading 保留宽度 |
| Input / Select | 白底、统一边界与 focus ring；label 在上方；placeholder 不代替 label；错误关联 aria-describedby/invalid |
| Label / Form | RHF + Zod 沿用；必须字段/单位/说明清晰；失败保留值，长表单分区 |
| Card | 白色、1px 边界、12px 圆角、20–24px padding；必须承载有意义的独立信息，不作填空 |
| Badge | 轻底/细边界、小字；状态由文字 + 图标/圆点表达，不能仅靠颜色 |
| Table | TanStack + shadcn；真实服务端游标分页，工具栏、空态、loading、错误一致；行操作次级化，横向滚动限于表格容器 |
| Dialog | 聚焦确认或短选择，标题与描述完整；Radix 负责焦点、Esc 和返回焦点；主体可滚动，不溢出视口 |
| Sheet | 保留上下文的预览/编辑；桌面 480–680px，手机全宽；固定标题与操作区域、可滚动主体 |
| Tabs | 稳定的信息分组，不作为多个互斥主动作；键盘可用、选中清晰 |
| DropdownMenu | 用户/行操作/轻量选择；label、分隔、焦点与危险操作一致；不手写定位和键盘行为 |
| Tooltip | 图标按钮及阶段说明；补充文字，不能承载唯一的重要说明 |
| Alert | 就近展示错误/注意信息与恢复方式，文本完整，支持读屏 |
| Skeleton | 与将要出现的内容形状相符；不生成假的数字、指标或占位业务事实 |
| Toast | 只在操作已完成后提示真实结果；可关闭，不遮挡主操作；不把所有错误变成弹窗 |

通用交互：hover 120–180ms；focus-visible 2–3px ring；disabled 清晰可辨且有原因；控制 disabled 的业务条件保持原有规则。尊重 prefers-reduced-motion。不要添加与业务无关的确认框或拦截规则。

### 共享组件实现约束

- 基础组件保持官方 shadcn/Radix 的语义结构、键盘与焦点行为，改动集中在共享 variants、tokens 和必要的双语标签。禁止自行实现 Select/Dropdown/Dialog 的事件、定位与焦点管理。
- Button 默认 36px、工具栏 small 32px、登录 48px；默认 icon 36px，紧凑工具 32px。主动作文字居中，图标 16px；手机关键提交动作至少 44px。
- Input 默认 36px、登录 48px；白色表面、8px 圆角、1px input 边界；focus 使用 ring/50 的 3px 环，不位移。业务输入禁止把 placeholder 当 label。
- Card 12px 圆角，1px border，阴影统一 `--shadow-card`（0 1px 2px #19202E05）；不要同时叠加 shadow-sm 和 token 阴影。服务卡不使用厚重底座和大面积灰色 footer。
- Dialog 白色表面、12px 圆角、默认最大 512px、最大高 90svh；长内容可滚动。轻量 Dropdown/Select 使用 8px 圆角，共享 `--shadow-overlay`；不得手动重做浮层。
- Tooltip 辅助信息不得替代可访问名称；错误 Alert 保留完整原因与已有恢复动作；Toast 复用 Sonner，同一区域不同时重复 Alert 和 Toast 报同一错误。
- 状态 Badge 可用轻底胶囊或无底色“状态点 + 文字”，同一信息组统一；不把所有元数据都画成 Badge。
- Tab/Table/Sheet/表单字段继续使用现有官方组件，业务模块只决定内容与信息结构。UI 调整不能增加二次确认、限流、地址白名单等业务规则。

## 6. 页面布局原则

### Overview / Dashboard

Overview 为视觉基准。Header 显示概览与实际检查动作；服务状态使用 4 个信息卡：图标、服务名称、用途、真实连接状态、客户端最近检查时间。只能读取现有 readiness；不得伪造延迟、健康度、可用率或业务数量。请求失败时旧成功数据必须标为旧检查结果，不能冒充当前正常。

工程上下文尚未建立时：一个完整空态面板，桌面左侧约 60% 为轻量文件/工程插画、标题、简短说明和下一步，右侧约 40% 为 Tenant/Project/Deployment 真实上下文与阶段状态；两侧以一条边界分隔，不再嵌套另一组卡片。手机上下排列。按权限显示管理租户或查看阶段说明等真实操作；插画不可包含假业务指标。禁止用空 KPI 卡或装饰图表填满画布。

### 数据列表

Header → 工具栏 → 表格 → 分页。避免外层卡片再嵌套整张卡片表格。相同数据密度使用相同排版。没有搜索结果与尚无数据分别说明。

### 详情页

名称/状态/主要动作 → 概要 → Tabs 或分区。主次字段清晰，技术 ID 为辅助信息；业务模块自行定义字段，视觉继承共享组件。

### 工程画布

画布占主体，工具栏紧凑，属性放 Sheet/侧面板；保留导航与上下文。图例明确 planned/expected/observed/verified，不混淆规划、观测和验证。以后使用已选 XYFlow/ECharts 等，不造图引擎。品牌 SVG 纹理不是工程画布。

## 7. 状态与可用性

- Loading：首次请求 skeleton + 可读说明；后台刷新保留内容并显示刷新中。
- Empty：原因 + 当前可做的下一步，不把未实现误报为“没有数据”。
- Error：清晰失败文案、重试入口；部分失败保留可用信息，旧值标注过期。
- Disabled：保留结构与说明；阶段能力用明确状态表达，不能只降透明度。
- Success：真实 API 结果到达后更新视图；必要时 Toast，不伪造成功。
- Conflict/Permission denied：沿用服务端语义，不用视觉重构放宽 RBAC。
- 生命周期与工程事实状态分开；全局颜色语义统一，模块不得自建颜色表。

## 8. 中英双语、响应式与无障碍

所有导航、表单、错误、空态、tooltip 和菜单具有中英文本；技术协议名称可保留英文。语言切换立即生效并持久化；英文扩展不得截断主要动作。不要把整句中文写成大写字距风格。

- >=1280px：248px expanded sidebar、64px topbar、四列服务卡。
- 1024–1279px：侧栏可折叠，上下文压缩，卡片按实际宽度调整。
- 768–1023px：内容两列，topbar 隐去低优先级文字，登录单栏。
- <768px：Sidebar 使用已有 Radix Sheet；单列内容、上下文允许在菜单中展开、表单触点 44px；禁止文档级水平滚动。
- 所有核心动作键盘可达，焦点可见；Dialog/Sheet 返回焦点；颜色对比目标 WCAG AA；SVG 装饰 aria-hidden，图标按钮有 label。

## 9. Visual QA 验收门槛

每次后续模块验收必须继承本基准并进行真实浏览器视觉检查；只通过类型检查或接口测试不代表 UI 合格。截图用于内部对照和验收记录，当前交付以部署到既有环境的可用页面为准，不以交付截图替代部署。

1. 对照 Login / Overview 可运行基准审查：颜色、排版、控件高度、边界、留白一致。
2. 截图覆盖 1440 / 1280 / 1024 / 390px；中英两种语言；登录默认/错误/提交、侧栏展开/折叠/移动 Sheet、服务 loading/error/ready、工程空态。
3. 真实浏览器验证密码显隐、语言、登录/退出、菜单、页面搜索、原有路由与 Admin 操作；不改 API/RBAC 以迁就界面。
4. 页面没有巨大灰色填充块、无意义卡片、重复“计划中”、假统计、主标题 UUID、文字重叠或页面级横向溢出。
5. 功能完整、焦点回到触发器、键盘可操作、窄屏内容可达；截图必须人工查看并修复明显问题。
6. 将修改和验证写入根 HANDOFF.md，提交相关代码与本规范；按用户要求部署到当前环境；需要产品审核时再提供截图。后续模块无需再创建设计说明副本。

官方组件参考：[shadcn blocks](https://ui.shadcn.com/blocks)、[Radix](https://www.radix-ui.com/primitives)、[Vercel Geist](https://vercel.com/geist/introduction)。组件选择仍遵循 COMPONENT-STACK-AND-REUSE.md；本版本替换旧有 240px/56px 和卡片式登录视觉基准。
