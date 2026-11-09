# Keel V2 Engineering Code Standards
**版本：1.0.0｜全局强制规范｜适用于 Login、Admin/RBAC、Project、CMDB、Kickoff、Topology**

## 1. 目标

代码必须易于理解、修改和扩展，模块之间低耦合；保证 API 契约完整、前后端一致、中文维护友好及中英文产品体验一致。

本规范追求清晰和可维护，不追求抽象数量。禁止为了“架构先进”引入无实际收益的框架、层级、接口和中间件。

## 2. 模块解耦

采用 Go 模块化单体 + React 模块化前端。

### 后端
- 按业务域划分 `auth`、`iam`、`project`、`cmdb`、`kickoff`、`topology`、`platform`。
- 每个领域拥有自己的 Domain、Service、Repository、API DTO；简单模块可合并文件，不要求机械分层。
- 模块之间通过公开 Service Interface / Application Service 调用，不直接读写其他模块私有表。
- 共享代码仅放 `platform` 或 `shared`，只允许放真正通用能力；不得把业务规则塞入 `utils/common`.
- Domain 不依赖 HTTP Handler、数据库 ORM 或其他业务模块。
- API DTO 不直接复用数据库 Model。
- 外部系统通过 Adapter 接入，业务域不绑定厂商 SDK。
- 依赖方向保持单向：HTTP/API → Application Service → Domain/Repository Interface；Infrastructure 实现 Repository/Adapter。
- 禁止循环依赖、跨模块 SQL 写表、通过全局可变变量共享业务状态。

### 前端
- 按 `features/<domain>` 组织页面和业务组件；全局 Design System 放 `packages/ui`。
- 页面负责组合；业务 Hook 负责状态和请求；API Client 负责网络；Schema 负责表单校验。
- 禁止页面直接拼接 API URL 或散落 fetch。
- 禁止模块复制 Button、Table、Sheet、Dialog、Badge 等全局组件。
- 跨模块共享只抽象稳定、重复且语义一致的能力；不要提前建设通用低代码框架。

## 3. 文件与命名

- Go package 使用短小、清晰、小写名称；避免 `common`, `misc`, `manager` 等含义模糊命名。
- Go 导出类型/函数使用 PascalCase；局部变量 camelCase。
- TypeScript 组件 PascalCase，函数/变量 camelCase，常量按项目统一约定。
- 数据库表和字段使用 snake_case。
- API JSON 字段统一使用 snake_case；OpenAPI 是唯一命名来源，模块不得自行选择 camelCase。
- 文件按业务职责命名；避免 `helpers2`, `new_final`, `misc`.
- 单文件过大时按稳定职责拆分，不以固定行数机械拆文件。

## 4. 中文注释要求（适量）

大型功能模块必须有中文维护注释，帮助后续开发者快速理解业务边界和复杂规则。

必须写中文注释的位置：
- Go package/module 的职责说明。
- 复杂领域规则、非直观约束和关键算法。
- 资产身份匹配、型号模板展开、组件继承、端口/线缆关系、U 位冲突等工程规则。
- 复杂查询、分页游标、快照一致性、权限范围计算。
- 非显然的事务边界、并发控制、幂等和失败恢复。
- 前端复杂交互状态机、图形布局/聚合规则、批量编辑和继承逻辑。
- 重要 API DTO 中不容易从字段名理解的业务语义。

不需要注释：
- `i++`、简单 getter/setter、明显的 if/for。
- 重复描述代码本身的行注释。
- 每个字段都翻译一遍。
- 逐行解释 JSX/SQL。
- 与实现不同步的长篇注释。

注释规则：
- 注释说明“为什么”和业务约束，不复述“做了什么”。
- 注释语言中文为主；关键领域术语首次出现可附英文 canonical term。
- 复杂模块入口提供简短 `README.md` 或 package doc，说明职责、依赖、关键流程和扩展点，通常控制在一页。
- 修改代码时同步修改相关注释；发现过期注释应删除或修正。

## 5. API 契约：先定义、再实现

API Contract 是前后端协作的唯一依据，不允许前端和后端各自猜字段。

必须：
- 使用 OpenAPI 3.1 维护 API 契约。
- 所有接口有 operationId、summary、description、tags、security、request schema、response schema、错误响应。
- 面向开发者的 description 采用中英双语简述；字段名和 enum 使用稳定英文。
- 请求/响应 DTO 有示例，覆盖正常、空值、冲突和部分成功。
- 统一分页、排序、过滤、错误 envelope、request_id、时间和单位。
- 统一 UUID、UTC ISO-8601、速率 bit/s、长度 mm、功率 W、温度 °C 等规范。
- 前端 API Client 和类型从 OpenAPI 生成或由契约校验；禁止长期手工维护两套不一致类型。
- API breaking change 必须升级版本或提供兼容期。
- 错误码稳定，不能依赖解析错误文案判断业务状态。
- 批量接口返回逐项结果，支持幂等键。
- 权限在服务端执行，OpenAPI 明确声明所需权限/安全要求。

API 评审清单：
1. 谁是权威数据所有者？
2. 项目/租户权限范围如何确定？
3. 是否需要分页？最大 limit 是多少？
4. 是否会返回超大嵌套对象？
5. 是否支持幂等/并发更新？
6. 错误码和冲突对象是否明确？
7. 空值、未知值和未采集如何表达？
8. 是否携带 revision/snapshot/provenance？
9. 是否有消费者和兼容策略？

## 6. 中英双语规范

### 产品界面
- 默认语言：简体中文 `zh-CN`。
- 必须支持英文 `en-US`。
- 所有用户可见文案进入 i18n 资源文件，禁止在 JSX/TSX 中散落硬编码中文或英文。
- 术语建立统一 Glossary，避免同一词多种翻译。
- 语言切换不改变业务数据、API 字段、枚举值和 URL 稳定 ID。
- 日期、数字、单位按 locale 格式化；工程单位本身不随语言改变。
- 用户输入的设备名、SN、型号、接口名、IP 不翻译。
- 错误文案有用户可读翻译，日志保留稳定错误码和技术上下文。

### 文档
- 规范文档中文为主，关键领域术语首次出现标注英文。
- API/OpenAPI 字段、枚举、代码标识使用英文。
- 对外 API 描述和关键集成契约提供中英双语摘要。
- 不要求每段内部实现说明重复翻译两遍，避免文档膨胀。

### 代码
- 代码标识使用英文。
- 复杂业务注释使用中文，canonical term 可括号标注英文。
- 日志字段名、错误码、metric 名称使用英文稳定标识；日志 message 可中文或结构化英文，但全项目统一。

## 7. 错误处理与日志

- 使用统一错误类型/错误码。
- API 返回稳定 `code`, `message`, `details`, `request_id`。
- 不向客户端暴露 SQL、堆栈、凭证或内部路径。
- 日志使用结构化字段：request_id、user_id、project_id、module、operation、entity_id、duration_ms、result。
- 不记录密码、token、密钥或完整敏感文件内容。
- 重要批量任务记录阶段耗时、成功/失败数和 checkpoint。

## 8. 测试规范（不过度测试）

必须测试：
- 资产身份唯一性和规划/实际绑定。
- H200 SXM/NVL 型号变体区别。
- 型号模板 expected 与 observed 分离。
- U 位冲突、端点合法性、IP 冲突。
- RBAC 和项目越权。
- Kickoff 幂等、批量提交和失败恢复。
- Topology 成员追溯、缺端和逻辑 trace unsupported。
- Provision profile 继承和例外。
- 核心端到端流程。

不要求：
- 为简单 getter/setter 写单元测试。
- 对 UI 每个静态文本做快照测试。
- 重复跑无变化的全量测试。
- 为了覆盖率堆砌无业务价值测试。

## 9. 性能规范

- 所有大数据列表服务端分页。
- 批量写入禁止逐条 ORM round-trip。
- 避免 N+1。
- 所有图形视图后端聚合、限额、分页。
- 查询使用明确字段投影。
- 性能指标记录 P50/P95/P99。
- 先测基线再设 SLO。
- 不允许为了“性能”无证据引入缓存或消息中间件。

## 10. 代码评审与 Codex 执行纪律

每个任务完成时简要报告：
- 变更模块和关键文件。
- API/Schema 是否变化。
- 执行了哪些聚焦测试。
- 未完成项和已知风险。

禁止：
- 无关全仓库 Review。
- 擅自重命名稳定 API/数据库字段。
- 为小需求重写整个模块。
- 过度抽象和过度分层。
- 重复创建已有共享组件。
- 留下 TODO 按钮或假成功状态。
- 只改 UI 不接 API，或只改 API 不更新契约。


## 11. Third-party UI reuse
The authoritative frontend library selection is `COMPONENT-STACK-AND-REUSE.md` and `TECH-STACK-DECISIONS.md`. Do not build base primitives or substitute another component library without an ADR. Prefer official shadcn/ui blocks for Login, Sidebar, Dashboard, Settings and Data Table scaffolding.

## 12. Contract artifacts
All production APIs must be represented in `contracts/openapi/` using OpenAPI 3.1. A prose API table alone is not a complete API contract. The generated frontend client/types and CI contract checks are required before a module is considered integrated.
