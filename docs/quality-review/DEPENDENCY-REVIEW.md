# 依赖审查

| 对象 | 现存消费者和判定 | Phase B 建议、风险与复验 |
| --- | --- | --- |
| npm 工作区及共享 React/i18next/Lucide | [Workspace 定义](../../package.json)、[Web](../../apps/web/package.json)、[共享 UI](../../packages/ui/package.json)、[Lock](../../package-lock.json)。不同 workspace 分别使用，锁定根安装各解析为一份 | 保留。删除声明会让包隐式依赖其它 workspace 的安装 |
| `eslint-plugin-react-refresh` | 根 [package 声明](../../package.json#L25)，仓库内 [ESLint 配置](../../eslint.config.mjs#L1) 无消费者。React 热更新实际由 [Vite 配置](../../apps/web/vite.config.ts) 的 Vite React 插件承担。源码、脚本与 CI 搜索未发现其它使用点 | P3 首批候选。独立使用 npm 卸载、核对 lockfile 及 lint，不替换 Vite 插件或升级其它包 |
| 图形与大型编辑器 | ECharts、XYFlow、ELK 与 Three 的图表、布局或 3D 语义不同。Flows 用 [Monaco editor](../../apps/web/src/features/flows/CodeEditor.tsx#L3) 与 Worker，Wrapper 与底层包均使用。Topology 有独立 [图形目录](../../apps/web/src/features/topology/) | 保留。后续按真实 chunk 与首屏测量评估懒加载，可分割编辑器和图形、不可只凭 bundle 大小删除 |
| 页面、表格、表单与协议 | [共享 UI](../../packages/ui/src/) 由 Radix/shadcn 等构成。TanStack Query 缓存请求，TanStack Table 承担数据表示，Zod 与 RHF 负责不同部分；客户端生成与运行绑定见 [统一入口](../../packages/api-client/src/index.ts) | 保留。共用视觉与语义只改变使用方式，避免额外的图表或 UI 套件 |
| Go / SQL / 持久化 | [go.mod](../../services/api/go.mod) 和 [sqlc 配置](../../sqlc.yaml)。pgx 连接及事务，goose 迁移，sqlc 查询，S3 SDK 存储，Go 生成链和现有认证各有职责 | 未发现在当前证据下可安全删除的 Go 运行时依赖。提议移除前沿 build tags、脚本、嵌入、注册路由和间接消费者逐项检查 |
| Kestra、Kea、RAGFlow 与 Redfish | [实际 Go 装配](../../services/api/cmd/server/main.go#L181)、[开发环境](../../infra/dev/README.md)。引擎与设备协议各自独立。Kea 与 PXE/SIM 不等价于工作流引擎 | 保留当前集成和固定运行版本。旧 Vue 静态包为独立产物，删除资格不传递给历史源码、许可证、原生兼容 API 或模板 |
| Flows 资源 | 当前用 `apps/web/public/flows-resources` 和 [构建脚本](../../scripts/build-flows-resources.sh)，[旧集成说明](../../integrations/kestra-workbench/README.md#L3) 明确 Vue 工作台被接替 | 当前模板包保留，旧包列 [清理候选](CLEANUP-CANDIDATES.md)。核对构建产物不再带旧静态包，现有模板与工作台启动正常 |

现有版本基线来自 npm lockfile、`go.mod`、CI 及 Compose 镜像。宿主 Node/npm/Go 和本地安装布局与 CI 存在差异，依赖验证使用项目锁定工具链和隔离工作区。Phase A 未执行安装、卸载或更新锁文件。
