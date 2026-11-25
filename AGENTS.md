# Keel 开发约定

## 接手当前任务

1. 从用户当前任务和 HANDOFF.md 的相关章节接手。用 `git status --short --branch` 和最近相关提交区分已交付内容与工作区改动。 [当前交接](HANDOFF.md) · [按任务定位](keel-v2-master-spec/CODEX-START-HERE.md)
2. 先用 `rg --files` 或 `rg` 定位实际入口，再读目标代码、直接依赖和必要调用方。复用已确认的结论与验收证据。每个任务围绕一个可验收的业务结果推进。
3. 按任务读取所涉正式契约和权威设计的完整相关章节。通过目录清单、MANIFEST 或 README 定位时只读相关条目。仅在需要确认权威关系、阶段依赖或验收要求时查对应索引章节。 [文档权威索引](keel-v2-master-spec/00-master/DOCUMENT-INDEX-AND-AUTHORITY.md) · [阶段验收](keel-v2-master-spec/00-master/PHASE-EXECUTION-AND-ACCEPTANCE.md)
4. 项目从当前实现继续。禁止以历史 Phase 0、旧版原型或过去的交接步骤重启项目、重复全模块审查或重跑已完成阶段。若实现、交接与权威设计在当前任务上冲突，指出具体差异，继续可独立完成的工作。只有影响正确性且无法从现有证据确认的决定才询问用户。

## 契约、数据与实现边界

- 正式 HTTP、消费、字段、Schema 和数据库约束从契约总表定位。HTTP 以各模块 OpenAPI 的 `info.version` 与字段定义为准。修改正式契约后运行 `./scripts/generate.sh` 同步兼容入口和 Go、TypeScript 产物，使用 `./scripts/check-generated.sh` 核对漂移。禁止手改生成文件、复制 DTO 或在设计包旧路径增设契约正文。 [契约总表](contracts/README.md)
- 工程操作沿账号 → 项目工作空间 → 模块，路由为 `/projects/:projectId/<module>`。复用共享项目适配器，从路由传递 `X-Project-ID` 和适用的 `X-Deployment-ID`。服务端核对权限与范围，项目切换沿用登录会话，租户所有权保持在内部。缓存按项目隔离，后台任务使用保存时的项目范围。 [路由与请求上下文](keel-v2-master-spec/00-master/ADR-PROJECT-WORKSPACE-REQUEST-CONTEXT.md)
- CMDB 统一持有工程事实，Kickoff 持有开局与场景发布，Fabric 和 Provision 通过 CMDB 领域命令写回实际事实，Topology 只读固定快照，Flows 经 Kestra 执行通用任务。跨域使用所属模块的应用接口或领域服务。保持稳定身份、事实层、字段权威、Revision 与证据。保持型号预期、项目规划和现场事实各自独立。具体操作按其需求核对缺项。
- 沿用 Go 模块化单体、PostgreSQL、pgx/v5、sqlc 和 goose。复用现有能力，最小兼容修正影响当前任务的缺口。大批量按契约分批、幂等和可恢复处理。避免重复造轮子、过度防御性代码和与当前任务无关的门禁。中文注释用于说明复杂领域规则及关键取舍。
- 保留冻结的数据模型、API 和已验收交互。对缺项先定位到项目事实、读写投影或消费实现，沿现有契约解决。真实事实和任务状态以实际写入与核验为准。 [Topology 交接](HANDOFF.md#topology)

## 前端与验收

- 专业页面同时遵循全局 Design System、Component Stack 和模块当前任务适用的 UX 规范。把设计条款映射到数据、信息结构、组件和交互，复用现有全局视觉与共享组件。专业视图沿各自的图形和交互定义实现。 [全局 Design System](keel-v2-master-spec/01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md) · [Component Stack](keel-v2-master-spec/01-platform-foundation/COMPONENT-STACK-AND-REUSE.md)
- 用户动作接真实 API，按需处理加载、空态、失败、部分结果、权限与键盘焦点。工程图的边、聚合和跨视图选择可用稳定 ID 追溯成员。布局和示意保留各自的展示语义。
- 按改动选择验证。业务功能检查真实入口、变更行为与必要回归，专业界面按适用设计条款做一次真实桌面浏览器验收并留截图。CMDB 契约影响消费者时核对受影响的固定 Revision、Observation、IPAM／Release、身份规则与生成客户端。文档调整检查链接、版本来源和表述。复用既有结果，禁止无意义的反复测试。
- 完成后简明报告实际结果、主文件、验证与剩余缺口。在 HANDOFF.md 合并里程碑与当前验收边界，保留可定位的证据，历史开发过程沿 Git 查阅。

## Git

- 保留用户已有改动。每个可独立验收的阶段按 Conventional Commits 提交，暂存前核对范围，仅纳入当前任务相关改动。凭据、`.env`、临时文件不得入库。
- 禁止擅自重置、清理或覆盖他人工作，禁止重写已有提交与强推。推送与合并须经用户授权。
