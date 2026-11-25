# 清理候选与保留边界

本表仅提请 Phase B/C 确认。当前没有清理动作。按运行消费者和可重建性判断，不按跟踪状态或文件大小单独作决定。

| 编号 / 对象 | 判定与证据 | 最小处理与复验 |
| --- | --- | --- |
| CL-01 / 旧 `apps/web/public/flows-workbench/` | **可在范围确认后清理**。本地约 222 MiB，Git 未跟踪，当前 UI 已换为 React，旧集成顶部明确运行未挂载。仍在 Vite public 下会进入前端构建。[历史说明](../../integrations/kestra-workbench/README.md#L3) | 清理旧生成目录，仅复验当前 Flows Studio、现有模板资源与打包目录；保留源码、License 及正式兼容 HTTP |
| CL-02 / `apps/web/tsconfig.tsbuildinfo`、`tests/flows/__pycache__/` | **可在范围确认后清理**。TS 与 Python 可以重建的未跟踪本地产物，与契约、项目数据或业务测试无关 | 清理确切产物。必要时补精确忽略项，保留实际测试脚本 |
| CL-03 / `services/api/server` | **需先核实占用**。未跟踪本地 ELF，当前见 [Compose](../../infra/dev/compose.yaml) 用 `go run ./cmd/server` 启动。未证实本机没有另一个进程引用该二进制 | 核对实际进程及调用脚本，再确认可删除。保留源和当前容器，不重启服务 |
| CL-04 / `.cache/kestra-workbench/` | **分项核实**。约 1.8 GiB，混有可重建旧 build/release 与模板加工历史，当前资源另有生成脚本及配置。[资源构建](../../scripts/build-flows-resources.sh) | 只列出确认无用的旧 Vue 产物目录并核实占用。保留受当前工具引用和不能重新取得的材料 |
| CL-05 / `eslint-plugin-react-refresh` | **依赖清理候选**。[无生效配置](../../eslint.config.mjs)，不能据此删 Vite 的 React 插件 | 使用仓库 npm 工作流独立移除，核对 lockfile 和 lint，见 [依赖审查](DEPENDENCY-REVIEW.md) |
| CL-06 / 工作台 i18n 旧文案 | **先核对运行键**。旧 native 工作台翻译仍有候选。[Flows i18n](../../apps/web/src/features/flows/i18n.ts#L68) | 先查动态 key、双语回退和运行时兼容页面。证明无引用后才删除具体 key |
| CL-07 / 旧页面及 wrapper | **保留入口**。Fabric 旧配置结果、Provision 旧地址、Flows 原生 HTTP 和工程执行记录、Validation 原生命周期入口仍有历史读取或重定向。[前端路由证据](FRONTEND-UX-REVIEW.md) | UI 可以收口，保留旧链接的授权、版本和定位。核实没有真实消费者前不删底层 |
| CL-08 / 生成与占位说明 | **保留**。`generated.go`、打包契约、运行时 Schema、Topology 包说明均有生成或分层语义。测试 fixture、embed 和发布模板可能没有普通 import 命中 | 沿正式工具链，避免手改或重复定义。保留记录旧实现的历史入口 |
| CL-09 / 真实样本、待定业务文件 | **保留**。工程 XLSX、用户截图、未跟踪 Topology 字典及 readiness Go、迁移 `.pending`、未提交业务和设计变更属于输入、证据或开发内容 | 与用户范围单独会签，未确认前不暂存或归并。勿清空本地数据、卷或其它项目 |
| CL-10 / 过期文档 | **修订优先**。START HERE 旧 Phase 0、HANDOFF 迁移号与全局规范旧租户入口有冲突。[权威关系](ENGINEERING-OVERVIEW.md#文档权威与接手路径) | Phase C 更新权威定位，历史说明迁为引用。禁止批删有效设计和回归证据 |
