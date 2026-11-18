# 直接脚本批次与工程任务验收

用户授权：新worktree中将Fabric/Provision直接提供脚本与安装节点的能力，与工程任务页面合并整改。分支`feat/flows-script-batches`，基于8053500；本轮不合并主环境。

## 设计条款与实现映射

| 权威 / 当前授权 | 页面与代码落实 | 验收 |
|---|---|---|
| 用户当前直接脚本+节点需求；原采纳文档职责边界 | ScriptTasks新建/历史/详情；SubmitScriptBatch共享方法，原生Loop/Docker/OpenSSH | api-result.json、owning-modules-result.json |
| contracts/openapi/flows.yaml2.8.0；API Governance | 4个直接脚本操作、生成Go/TS、同键回执与固定版本 | 30次真实响应按聚合OpenAPI验证；生成漂移检查 |
| 原权限/项目工作空间契约 | 继承Shell/Project URL；执行、CMDB目标和部署引用项目授权 | 伪造caller、无权凭据、外项目目标/详情拒绝 |
| 原固定文件与幂等契约 | 固定签名revision/hash；原workbench_command同事务元数据 | 文件后续修改不改变Python执行；同键不重复、异载荷409 |
| 用户聚焦批次/时间/完成度/完成状态 | 历史真实完成数/失败数；详情整批计数、逐设备真实时间/退出码/返回文件及日志 | 3台真实SSH，成功2失败1，退出码0/7/0；分页仍保留3台总数 |
| Kestra唯一执行引擎 | 内容寻址revision1模板、原生并发/超时/日志/文件 | 非零脚本不影响后续目标；超时失败，不虚填退出码 |
| Global Design System、Component Stack；既有Flows用户交互 | 复用WBHeader/Dialog/Table/CodeEditor/FileRevisionPicker/BatchExecutionLog | 浏览器实际表单提交、中英文、1440/1920/1280、详情深链接刷新 |

原Auto Jobs注册/绑定接口及现有Fabric业务执行保留；新工程任务不以它们为前置。正式变更说明唯一入口为contracts/FLOWS-API-BASELINE.md §11，原设计文档只补导航指引。

## 真实结果

- `api-result.json`：3台专用SSH，整批3/3；2成功1失败，stderr/stdout/文件均从真实Kestra接口读取。带空格、分号、`$(literal)`参数和`{{ intact }}`脚本文本按原文执行，未被解释为模板/额外命令。固定文件Python执行成功。
- `owning-modules-result.json`：Fabric和Provision使用同一生成请求、同一共享方法与幂等机制，各执行一个真实成功脚本。HTTP不能伪造这两个来源。
- `reliability-result.json`：只将独立数据库中的本轮测试回执改为unknown，随后精确label找回原execution_id；无再次触发。真实单节点超时状态failed，无虚构退出码。历史runtime识别父Loop SUCCESS但设备失败的整批失败。
- `output-boundary-result.json`：脚本stdout不带末尾换行、可选环境/位置参数全部省略时，真实SSH成功且exit_code仍为0；结果协议单独换行，避免与脚本输出粘连。
- `browser-result.json`：本地导入、参数可删除、真实页面提交/SSH返回、深链接刷新、历史搜索、中英文、三种尺寸，0页面错误。补充只读浏览器验证跨项目列表隔离、Escape关闭和焦点返回新建入口通过。`mixed-result-1440.png`补充真实失败设备展开；`script-output-*.png`展示输出。过程发现并修正新入口漏加载日志翻译的问题。

## 验证命令

- `GOMAXPROCS=2 scripts/check-flows-generated.sh`：原Flows/聚合OpenAPI、Go/TS生成无漂移，Go相关测试通过。
- `GOMAXPROCS=2 go test ./internal/flows ./internal/platform/httpapi`及服务器构建通过；focused测试覆盖直接输入、目标/参数校验、项目profile、模板固定身份和父成功不能覆盖设备失败。
- opt-in `TestScriptBatchOwningModulesLive`：克隆库、真实Kestra和CMDB owning校验，通过；默认Go测试跳过真实下发。
- `node --experimental-strip-types --test tests/flows-{execution-presentation,document,studio-config,script-graph}.test.ts`：21/21通过。
- TypeScript/Vite、定向ESLint、契约布局检查通过。Vite原有大chunk/Library静态与动态导入提示保留，不宣称代码拆包优化。
- 可复现API/浏览器脚本：tests/flows/script_batches_e2e.py、script_batches_browser.cjs，鉴权从环境或本机0600临时session注入，不提交凭据。

## 运行隔离与边界

预览5196/API8091，数据库`keel_flows_scripts_dev`；迁移00078仅作用副本。开发时先以00077应用同一SQL，发现并行Fabric占用编号后改为00078并只校正副本迁移记录；没有在主库重编号。3个新SSH fixture无宿主端口，只运行echo/sleep/显式非零退出；主Keel、共享Kestra/PG/MinIO/Loki/Kea及原设备不由本任务重启。所有测试Flow/Execution使用本轮managed标识；不修改原Flow、业务对象或CMDB事实。副本恢复用的临时数据库dump已删除。

现有SSH profile仅授权明确测试项目；真实部署仍需配置可达锚点网络、既有Secret和真实主机公钥。完成表示脚本结束，不代表装机/网络交付验收。Fabric/Provision正式业务页面尚未改接新方法；本轮交付的是可直接继承的执行能力及其工程任务前端。列表4并发读取原生摘要/Loop计数，详情读取完整直接Loop与任务；尚未做万级目标/生产SLO及硬件UAT。
