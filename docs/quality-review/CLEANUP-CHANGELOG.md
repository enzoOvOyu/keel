# Phase B 实施与验收记录

基线 `ffffd3f`，沿 Phase A 已确认的质量治理和前端产品统一范围执行。冻结 API、数据契约、权限和工程事实语义保持。已有用户代码与设计变更保留。

## 代码与界面

| 审查项 | 实施 | 验证 |
| --- | --- | --- |
| ENG-02/03 | CI 就绪与 Playwright 共用 Compose 前端地址。原租户开局和旧团队页面的 UI 流程换成当前账号激活、项目管理、部署上下文、授权及归档，保留旧链接与平台权限回归 | 本地同址 readiness 与 4 项真实浏览器用例通过。Phase 2 核查权限拒绝、授权后可读、归档后拒绝写入。完整 GitHub Actions 未执行 |
| UI-01 | 驾驶舱从当前规划版本对应的装机回执读取目标范围，用最近签收中匹配回执的证据呈现下一步。按同一 Query key 复用顶栏和驾驶舱项目详情 | B300 交互项目显示 32/32 本次交付，主操作打开其确切签收，装机拓扑链接同时携带回执和实际 Revision。项目详情请求由 Phase A 的两次降为一次。 [驾驶舱实屏](phase-b-evidence/cockpit-signed-1440.png) · [宽屏](phase-b-evidence/cockpit-1920.png) · [签收证据](phase-b-evidence/cockpit-signoff.json) |
| UI-02/03 | 共享 Shell 保留一个主内容 landmark。密集资产表统一表头和行复用的固定列样式，型号及配置收为各一行，完整值仍可查看，保留身份、筛选、预览和批选 | 四个工作区逐一验证唯一主区域，真实资产数据与型号列正常读取。 [CMDB 实屏](phase-b-evidence/assets-1440.png) · [浏览器记录](phase-b-evidence/browser-summary.json) |
| UI-04 | Topology 规划和网络视角按项目、部署及规划 Revision 查装机回执，阶段提示区分查询中、无权限、未确认、尚未交付及部分交付。保留旧深链接、版本、选择语义和五视图 | B300 规划 66 台对象，键盘切到实际回执后为 32 台，返回原规划。核对旧游标清理、返回路径和中英文。10 项既有 Topology 用例通过。 [规划](phase-b-evidence/topology-planning-1440.png) · [装机](phase-b-evidence/topology-installed-1920.png) |
| FE-01/02 | Kickoff 的来源区、证据抽屉与映射从识别状态组件拆出，复用同一请求头和中英文适配。Fabric 执行结果从方案和命令编排组件拆出，当前与历史设备结果共用组件 | B300 资料来源与原始表头可读。Fabric 原执行回执显示逐命令内容、执行时间及配置核对。 [资料来源](phase-b-evidence/kickoff-sources-1440.png) · [Fabric 结果](phase-b-evidence/fabric-1440.png) |
| BE-03/04 | Kickoff 线缆重算按生效端口模板建立索引，连续端接复用。规划结果和物料需求构造移至独立职责，不改落位、端接和 SKU 规则 | B300 64 台及 NVL72 两整柜的生成、仅重算线缆和重新布线输出与基线 SHA256 一致，计时指标除外。 [基线](phase-b-evidence/planning-baseline-parity.txt) · [重构后](phase-b-evidence/planning-parity.txt) |
| BE-06 | Worker 认领、扫尾及结算异常接现有日志。数据库错误只记录 SQLSTATE 及定位字段。租约、重试、任务写入和队列保持 | 独立迁移至 99 的 PostgreSQL 测试库验证争抢、幂等、恢复、失败重试和日志。Go planning、jobs 与服务端装配检查通过 |

1,024 条连接的本地 Go 合成基准取三次中位数。耗时由 **75.94 ms** 降至 **40.06 ms**，每次分配量由 **42.13 MB** 降至 **21.84 MB**。这些数据仅覆盖规划引擎。 [前](phase-b-evidence/planning-before.txt) · [后](phase-b-evidence/planning-after.txt)

## 清理

- 移除未使用的 `eslint-plugin-react-refresh` 声明和对应锁项。Vite 的 React 热更新仍用现有插件。删除旧原生工作台无消费者的双语文案与改动文件中发现的未使用导入。
- 按清单清理原 Vue 的未跟踪 public 产物、TS/Python 缓存、未占用的本地 Go 二进制，以及旧工作台的三处可重建缓存。释放约 2 GiB，保留当前 Flow 模板、原生兼容 API、历史源与许可证。
- 保留工程 XLSX、固定交付与签收数据、用户本地改动和所有有效测试。浏览器写入测试使用隔离测试账号和项目，临时平台权限和会话已撤销。未清理运行容器或项目卷。

## 验证边界

- 前端 TypeScript 全量类型检查通过，改动文件 ESLint 为 0 错误，保留 TanStack Table 的既有编译器兼容提示。浏览器以本地现有服务和两组 B300 模拟项目验证。后端规划与 Worker 已通过编译、定向测试及独立数据库集成。真实设备与生产规模验收继续沿原边界。
- Flows 工程任务页在 B300 项目返回 25 个执行，单次本地读取 289 ms。当前无可信的逐目标终态摘要，父执行完成也可能包含失败目标。保留逐目标查询语义，未启用终态替换缓存。
- Validation 的 OpenAPI 认证引用仍是 Phase A 发现的聚合 lint 阻塞。契约修订按已记录的独立确认范围处理。本轮保持 Validation 及其他正式 Schema。独立 IPAM 投影缺口和 Fabric YAML 兼容性保留在 Phase A 待定表。
- Phase C 文档权威整理与 Phase D 全量验收未启动。

> 后续已完成 Validation 引用修复与 Phase C／D 收口。当前结果见 [工程质量验收](ENGINEERING-QUALITY-ACCEPTANCE.md)。
