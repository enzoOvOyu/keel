# 执行生命周期与 Kestra 日志验收

本轮用户纠正取代旧“范围与时间优先”布局。开发分支 `fix/flows-execution-usability`，独立目录 `/tmp/keel-flows-execution-usability`；预览 http://localhost:5192，API127.0.0.1:8089。没有合并主分支或重启主服务。

## 依据及实现映射

| 原始要求 | 实现与证据 |
|---|---|
| 用户要求删除“范围与时间”、列表减少无意义时间列 | 删除 ExecutionScope，列表只保留发起时间；所属模块独立列。history-1440/1920.png |
| Flows任务书§2.4/§6：真实执行生命周期、TaskRun/Attempt、原生控制 | ExecutionLifecycle读取真实 state.histories；任务状态与尝试可进入日志；api-result.json记录暂停/继续/重放/终止/失败重试/原版本重启 |
| 用户要求照本地 Kestra 日志实现 | 实际打开本地OSS2.0.7，并阅读同版本 Logs.vue、TaskRunDetails.vue、LogLine.vue、executions store、LogController、ExecutionController。kestra-native-logs.png为实际原生页面 |
| Kestra原生日志交互 | 完整主内容区，任务/尝试分组、时间顺序、最低级别/精确级别、任务/尝试筛选、服务端搜索、错误警告跳转、折叠、复制、筛选下载、换行及跟随最新。logs-grouped/temporal/live截图 |
| 实时日志来自引擎而非新日志平台 | logs/follow经项目授权转发原生SSE、投影公共日志类型，取消即关闭上游；200ms批量渲染、最近1000行；断线手动恢复，无自动重放执行 |
| API治理、项目隔离、凭据留在服务端 | 原OpenAPI2.6.0与Go/TS生成；53个真实响应按聚合契约验证；原生管理上下文不进入日志响应；定向Go测试覆盖投影与过滤 |
| 全局Design System、Component Stack | 复用现有Shell、Tabs、Button、Select、Checkbox、项目路由及请求适配器；无第二套Vue运行时/设计系统 |
| 专业页面真实浏览器 | Chromium 1440×900、1920×1080、1280×800；browser-result.json与live-browser-result.json；无pageerror。实时脚本间隔8秒输出，页面无刷新追加，页面实际终止后展示真实历史 |

## 已运行检查

- 原生成链漂移检查 `bash scripts/check-flows-generated.sh`：通过，包括相关Go包。
- 定向Go测试、静态服务编译；TypeScript检查、Vite生产构建、定向ESLint。
- 21项执行展示/脚本图/配置Node回归通过。
- `tests/flows/lifecycle_e2e.py`：53个真实响应校验；安全QA Flow暂停/继续/重放/分时日志/终止/失败重试及原版本重启；筛选历史与下载一致。
- `tests/flows/lifecycle_browser.cjs`、`lifecycle_live_browser.cjs`：真实页面交互与截图；非Mock，不下发设备命令。

## 边界

- 实时窗口非虚拟列表，保留1000行；历史200行分页，完整日志按筛选下载。WARN/ERROR数量只代表已加载窗口。
- 本轮验证固定原版本重启；不同版本重启的本地Kestra返回ID行为没有在本轮解决，不声称完成该场景。
- LOOP kind 修复有定向测试；没有执行新的Fabric/Provision硬件任务，也没有声称业务验收通过。
- 普通任务没有逐设备结果时明确提示，不推算设备成功或业务完成。
- 保留已有构建分包及API风格警告。复用PG/Kestra，不迁移数据库，不改变现有作业定义；仅增加本次安全QA Flow和执行历史。
