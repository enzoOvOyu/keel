## Fabric 实施工作台与 Flows 工程任务联调（2026-11-18）

- Fabric 按已审阅的命令版本和所选 CI 提交工程任务，逐设备冻结连接、命令与预期配置。结果页的「查看执行日志」按项目、批次与 CI 直接打开对应设备。设备执行失败同时保留真实错误日志和结构化结果，Fabric 按设备核对并回写实际事实。
- 使用隔离 PostgreSQL、真实 Kestra 和两个独立 Docker NVUE 设备完成联调。双设备不同命令同批执行，工程任务读取各自冻结输入、结构化输出和日志引用，跨项目读取返回 404。混合批次保留一台成功和一台身份冲突，重复提交复用原派发。范围为正式下发，Dry Run 保留独立只读链路，ZTP 仍由 Fabric 原生处理。现场交换机验收需要项目执行配置和设备凭据。
- 本次沿用 Fabric 0.21.0 与 Flows 2.10.1 契约及迁移 00081，运行规则记录在 `contracts/FABRIC-API-BASELINE.md` 末节。

## Flows 任务双栏与日志 Ask（2026-11-18）

- 后续整改将工程任务的「问日志」固定为页面内右侧面板。打开后切换左侧目标、点击输出、刷新都保留展开状态，关闭入口显式可见。多目标列表支持搜索、筛失败、列表内滚动和前后分页；输入、原始数据、附件及日志引用改用文字入口。真实历史批次验收截图见 `docs/qa/flows/engineering-inline-ask/`。

- 工程任务标题栏统一显示来源、整批状态和进度；左侧是可搜索、分页的任务目标列表以及冻结输入、运行时间线。右侧独占输出和日志，普通附件折叠。1440×900 实测右栏占工作区宽度 78%，输出区域从约 y=182 开始。
- 日志 Ask 复用流程工作台 Copilot 的交互形式，支持范围提示、多轮追问、停止、重试、展开和浏览器会话恢复。日志和问答引用沿既有项目授权读取。Flows 2.10.1 兼容增量见 `contracts/FLOWS-API-BASELINE.md` §13。
- 验收使用真实历史批次和已配置模型，验证追问上下文、刷新恢复及唯一日志区。截图见 `docs/qa/flows/engineering-ask/`。

## Flows 通用工程任务与日志分析（2026-11-18）

- 工程任务详情使用宽幅「输出、输入、运行记录」。执行单元目录按范围搜索、分页及筛失败，单元切换和刷新保持稳定 ID。支持原生整批输出及提交方指定的结构化报告，输出格式由实际数据决定。原设备日志抽屉从工程任务入口移除，执行中心沿用既有行为。
- Flows 2.10.0 新增冻结记录读取、轻量目录和任务内日志分析。现有 Fabric 的默认批次投影和回采调用保持兼容。异常日志分析复用现有 Flows 模型，按批次或当前单元读取并返回真实引用。契约见 `contracts/FLOWS-API-BASELINE.md` §13。
- Go、TypeScript、ESLint 和生成漂移检查通过。用真实历史批次验收 1440/1920 页面及实际模型 HTTP 200，截图见 `docs/qa/flows/engineering-record/`。主 API 8082 已更新，经过 5174 验证版本及冻结输入读取。无迁移、无设备下发、无 Provision 或 NCCL 业务编排变更。

## Flows 工程任务界面收口（2026-11-18）

- 工程任务列表以来源、状态、整批进度和提交时间组织，按服务端的 `caller_module` 标明 Flows 手动发起、Fabric 网络实施、Provision 服务器装机。任务名称是详情入口。
- 原批次地址展示任务摘要、整批进度和分页设备结果。选择设备打开共享 Sheet，按日志、结构化输出及文件、任务运行记录查看；设备选择和节点分页可由 URL 恢复。业务关联与 Kestra 标识可展开。沿用 Flows 2.9.0 的查询、路由和 RBAC，无后端或数据库变更。
- 验收使用 5174 当前前端和既有隔离 API 的真实 Kestra 历史批次，证据在 `docs/qa/flows/engineering-tasks-layout/`。本轮未发起设备执行。

## Fabric 实施工作台对接准备与开发环境统一（2026-11-18）

- Fabric 0.21.0 保留方案、命令、结果三个正式子路由，旧地址兼容重定向。审阅范围等于提交范围，正式下发复用项目 Flows 执行配置；独立的 Dry Run 保留。结果页按目标关联既有工程任务，迁移 00081 增加同一派发回执中的逐目标关联。
- 主开发 API 和 5174 前端已使用当前实现，主库至 81，Flows 运行态版本为 2.9.0。更新只重载主后端。Go 隔离集成、路由及命令分类回归和前端静态检查通过。此阶段未发起设备命令；工作台正式下发的现场凭据与双设备实施验收保留给对接阶段。参数边界见 `contracts/FABRIC-API-BASELINE.md` 末节。
- 主环境只读浏览器核对旧路由兼容、勾选范围按真实设备名展示、正式审阅不出现旧模板配置，以及独立只读回采入口。1440/1920 截图和结果在 `docs/qa/fabric-workbench-navigation/standardized-*`。

## Fabric Cumulus ZTP 原生闭环（2026-11-18）

- Fabric 0.20.0 已撤除 ZTP 管理核查的 Flows 派发接线。复用 Kea 与原设备回报；项目密钥自动生成、平台密文保管；设备安装授权公钥，Fabric 按设备回报的主机公钥验证 SSH 后登记纳管。结果表聚焦实际 IP、NOS、阶段和失败原因。现有契约正文见 `contracts/FABRIC-API-BASELINE.md` 末节。
- 00079 仅属于此前实施工作台的正式 Flows 派发；00080 是 ZTP 管理结果。隔离空库迁移至 80，Fabric HTTP 集成及实际 SSH 双向身份校验通过。未在主环境安装 Cumulus 或部署新的 API。此前工作台正式下发的双设备实际执行仍待独立验收。
- 实际浏览器 1440/1920 使用隔离 API 验证 ZTP 页多选设备、实际 IP/NOS、自动纳管和批次 URL 恢复。批次详情隐藏环境表单；证据见 `docs/qa/fabric-ztp-workflow/native-ssh-*`。

## Flows 工程任务逐节点契约与 Fabric 参数核对（2026-11-18）

- Flows OpenAPI **2.9.0** 兼容扩展原工程任务，新增逐节点 JSON、可选版本化结果和共享后端读取；无新 HTTP 路由或迁移。唯一正文见 `contracts/FLOWS-API-BASELINE.md` §12。Fabric 实施工作台正式执行和 Dry Run 当前仍沿既有 Auto Jobs；ZTP 仍沿原 Kea/TFTP 及纳管。同节记录实际节点字段、回采适配和独立 batch_id 关联缺口。
- 独立数据库与专用执行节点：真实 Kestra 分别按 Fabric 和 Provision 来源各提交一个工程任务，每批两个不同节点对象，四份返回按稳定节点 ID 与各自输入完全一致；幂等复用同一执行。测试脚本只返回参数，未执行交换机配置或写 CMDB。生产 Fabric 入口接线、实际 NVUE 回采和 ZTP 批次业务验收未在本轮变更。无部署或服务重启。

## Flows 临时文件清理（2026-11-18）

- 依据 `/tmp/keel-flows-cleanup.md` 执行报告范围内的清理。核对运行中和已停止容器的挂载、进程打开文件及内存映射后，移除已合并且干净的 `/tmp/keel-flows-script-batches-merge` worktree。保留分支 `merge/flows-script-batches-current` 与提交 `16d1940`，需要时可用 `git worktree add <磁盘路径> merge/flows-script-batches-current` 恢复源码。
- 归档报告所列验证二进制、临时截图和构建日志共 46 个文件。核对 SHA-256 后移出 /tmp，释放 187,953,152 字节（约 179 MiB）。归档、原清单及逐文件回执位于 `/home/ubuntu/work/.keel-local-storage/flows-cleanup/20261118T013745Z/`，逐文件记录与验收结果见 `receipt.json`。
- 清理前后运行容器 ID 和启动时间一致。主环境 5174/8082、7 个独立预览以及 5 个预览后端共 14 个入口均返回 HTTP 200。保留预览挂载、SSH 测试配置及其余未列入报告的临时文件。未修改业务代码或运行配置。

## Flows 直接脚本批次与工程任务（合并到当前环境）— 2026-11-18

- 用户授权新worktree把“Fabric/Provision直接提供脚本及节点，Flows返回状态和完成度”与工程任务页面一起整改。分支feat/flows-script-batches基于8053500，用户随后授权合并至包含Fabric 0.18.0的master，不要求Job注册/Flow选择/绑定，不改Fabric/Provision业务页面。
- 当前Flows **2.8.0**：原OpenAPI增加POST/GET `/flows/script-batches`、GET `/flows/script-batches/options`、GET `/flows/script-batches/{batch_id}`。生成Go/TS已同步；正式语义唯一入口contracts/FLOWS-API-BASELINE.md §11及原清单。旧Auto Jobs及已接入Fabric调用保留。
- 新共享SubmitScriptBatch应用方法供可信Fabric/Provision服务继承，HTTP来源固定flows。既有执行RBAC、项目/部署与CMDB目标授权、固定文件签名/hash、workbench_command幂等审计沿原能力；部署profile按项目授权SSH Secret/公钥/固定镜像/网络。原生Loop/Docker/OpenSSH负责并发/超时/远端执行，不新建引擎或Secret Manager。
- 工程任务已替换旧注册目录/绑定入口：脚本编辑/导入/固定文件、目标选择及明确SSH地址、可删除环境变量和位置参数；首页显示批次来源/真实完成数/失败数/单一提交时间/执行状态，详情复用逐设备日志、真实时间/退出码/输出文件。项目URL/共享Shell继承，深链接刷新/中英文/三种尺寸通过；修复新入口日志翻译加载及对话框关闭焦点恢复。
- 真实3台专用SSH：3/3结束、成功2失败1、退出码0/7/0，参数和stdout/stderr/文件核对；固定文件Python、同键不重发/异载荷409、伪造caller和无权项目/凭据拒绝通过。unknown回执精确核对原Execution；真实超时失败无虚构退出码。Fabric/Provision各通过相同应用方法真实执行成功。
- 并行Fabric已在主分支使用00077，故本分支最终迁移改为00078（预览副本同步迁移记录，不改主库）；迁移00078仅提交元数据，**先应用独立数据库副本keel_flows_scripts_dev**；预览前端5196/API8091，compose入口infra/dev/flows-script-batches-preview/。预览阶段新建3个无宿主端口的SSH fixture及预览服务。主环境合并沿5174/8082，仅重载Keel后端并应用00078。敏感env/临时session在/tmp不提交，数据库dump已删除。
- Go/服务器构建、TS/Vite、定向ESLint、原契约生成漂移/布局检查及21项Node定向回归通过；真实证据/截图/映射docs/qa/flows/script-batches/。Vite既有chunk提示保留。脚本完成不代表装机/网络验收，不写CMDB；尚未接线两个业务模块页面或验收万级/生产SLO/硬件UAT。下述独立预览验收为合并前证据。主环境后端可通过忽略提交的 .keys/flows-script-batches.env 注入本地 SSH profile。
- 合并提交16d1940，主库迁移至78。经5174原代理实际提交专用SSH测试节点，批次1/1成功、退出码0、stdout与同键回执通过，9个JSON响应按聚合契约校验。详情轮询同时跟踪引擎终态。用户要求本次不做截图验证。仅重载Keel后端，其他运行容器ID保持。

## Fabric ZTP 设备接入闭环（2026-11-18）

- Fabric HTTP 0.18.0，goose 77。环境保留手动探活，真实读取 Kea DHCPv4 与 TFTP 测试对象。新主视图展示租约发现和设备接入结果。管理网和镜像集中设置。原 Profile、手工发布入口及旧批次保留。
- 原生引导按选中设备生成参数，Kea 按 MAC 发布后由设备通过 tftpd-hpa 获取引导。Cumulus 继续通过绑定设备身份的 HTTP(S) 原有机制取得载荷。ONIE 用 Option 114 启动安装。确认安装以启动后的目标 NOS 版本为依据。
- 原 CI 关联成功后可后台核查实际管理 IP 的 SSH 通道。操作者单独确认纳管。脚本成功、探活和租约没有被改作纳管成功。Flows 自定义脚本导入、批量下发及凭据验证继续预留。依据 Fabric 任务书 §7、Fabric 产品工作台规范和全局 Design System。
- 隔离 Docker 验收使用真实 Kea、TFTP、原 CI 回写和 OpenSSH。测试设备模拟 NVUE 和 systemd 行为，现场交换机 ONIE 装机及 NVUE 参数实际应用待硬件验收。证据见 docs/qa/fabric-ztp-workflow。契约细节见 contracts/FABRIC-API-BASELINE.md 末节。

## Fabric ZTP：原生发布、资源下发与回报 — 2026-11-17

- 用户明确要求继续完成不依赖Flows的部分，并下载官方脚本。本节取代0.16将逐设备发布/镜像/参数全部预留的边界。当前Fabric **0.17.0**；仅自定义脚本导入和Flows批量执行继续预留，不增加其他模块前置门禁。
- 既有批次API允许省略Profile，使用明确source_kind=builtin的Keel设备本地Cumulus脚本，不伪造Flows File/Execution；旧Flows固定文件仍可用。内建脚本是内容寻址的不可变Profile，后续扩展要保留原版本源码，不能改掉旧批次payload。goose76只增加Fabric原生来源、批次环境/启动模式及规划/实际管理地址。
- 原生发布经Kea config-get/test/set/write，按MAC保留其他目标、写入明确/继承的管理IP和Option239；ONIE模式额外发布已填写的镜像URL Option114。Kea标准114不可重定义。发布后由设备启动流程拉取，不发SSH/重启、不把ONIE安装当成运行中NOS升级。已发布MAC以后续显式发布为准，旧批次历史保留。
- 批次捕获项目资源URL，设备包装脚本下载NVUE参数文件后执行固定payload；无参数仅接入，有参数按NVUE原生patch/apply。回报真实IP/NOS/退出码/诊断，IP作为Fabric实际连接默认值，显式人工连接设置优先，不伪造IPAM分配。ZTP部分发现不覆盖已有完整端口库存。旧Planning身份/事实保持，成功只到网络实施中。
- 批次名称通过CMDB owning读取且绑定原input_snapshot。页面有原生Profile/启动阶段/可选静态IP/Kea发布，规划与实际地址分列；过程仅在选中设备后展示，旧手工ISC配置折叠保留。批次URL/原功能/其他模块不变。
- 下载官方5.16文档及no-op、USB NVUE示例到git忽略的var/ztp-sources/nvidia-cumulus-5.16；固定源码commit8978e6fb46c7133c83509bb3a56d084e96a9612b，附原license和SHA256。未执行官方示例，也没有把其当可直接下发的成品；不存在“万能官方ZTP脚本”。
- 真实验收沿独立QA项目6273789a-1f92-48db-9b45-10402741c46a：原生Kea静态MAC/IP与239的DORA、实际HTTP下载、一次性Docker设备本地脚本、callback及原CI落库通过；同键同batch、稳定名称和界面刷新/1440/1920通过。Option114+239通过原生config-test，未发布假镜像或执行安装；无Flows Execution。证据docs/qa/fabric-ztp-native。原生NVUE参数应用/ONIE实机安装仍需现场镜像与硬件验证，不能将本次Docker协议测试称为硬件UAT/生产SLO。
- URL元数据固定不代表远端字节已固化/校验；这点在原API基线明确记录。当前API/schema/生成、Go构建/定向回归及前端构建、截图沿原工具完成；只重载Keel后端，其他基础服务保持。后续从contracts/FABRIC-API-BASELINE.md末节与infra/dev/kea/README.md继续，不重启旧阶段。

## Flows 批次日志已合入当前环境 — 2026-11-17

- 用户授权合并ee96fc0；合并a5ebc9b已在master及5174/8082生效，保留Fabric0.16.0/Kea及全部原未提交改动。Flows正式HTTP2.7.0，原API清单、基线§10及生成客户端保持。
- 合并后相关Go/Fabric测试、服务构建、Go/TS生成无漂移、TS/Vite/定向ESLint及21项Node回归通过；主后端实际工作区另行编译通过。当前真实API8个JSON响应按Schema校验，历史身份冲突1/1失败、真实时间、三设备3/3成功2失败1、分页总数、stderr/文件返回、跨项目拒绝和主代理SSE均通过。
- 当前浏览器1440/1920/1280、设备展开、失败原因、输出文件与深链接刷新恢复通过，0页面错误；证据docs/qa/flows/batch-log/current-environment/。只读既有执行，无新Flow/Execution或设备命令。
- 仅重载Keel后端，无新迁移（数据库75）；Kestra/PG/MinIO/Loki/前端/Kea两容器启动时间不变。临时session已清理。原聚合性能/复杂多层归并等未验收边界保留，工程任务目录未整改。

## Flows 批次日志合并授权 — 2026-11-17

- 用户明确要求合并ee96fc0到当前环境，取代下方本轮仅worktree的阶段限制。基于master712af76在独立集成worktree合并，保留Fabric0.16.0/Kea、双方交接和原API清单，聚合Go/TS从合并后原契约重新生成。
- Flows2.7.0新增只读batch投影，无新增迁移；保留主工作区未提交修改。仅重载Keel API，保持5174/8082端口，Kestra/PG/MinIO/Loki/Kea/前端不重启。当前环境验收追加到docs/qa/flows/batch-log/current-environment/。

## Fabric ZTP：真实 Kea DHCP 与主动探活 — 2026-11-17

- 用户授权采用Docker Kea，先建立DHCP与前端探活、初始化资源准备；脚本导入/批量执行留待后续Flows联调。本节取代旧“仅现场手工DHCP”的唯一接入方式，不删除旧批次/固定脚本/回调功能。
- 当前Fabric HTTP **0.16.0**，原OpenAPI新增项目环境GET/PUT与Kea probe/apply四操作，Go/TS实际生成；goose75仅Fabric workspace设置及CAS版本。CMDB/Topology/Flows API与工程事实模型不变。
- `infra/dev/kea/`为真实Kea DHCPv4与Control Agent **2.6.3**、Linux host网络、持久租约。私密配置与随机认证在git忽略的.keys/kea；后端经host gateway访问18080。默认不启用现场网卡，页面指定Kea主机网卡/网段/池/网关后显式应用。原生config-get/test/set/write保留其他项目网段，锁定共享服务配置更新；DHCP/租约仍归Kea，不自写服务器。
- ZTP主页面展示管理网络和初始化资源、主动探活；服务可达与DHCP监听/本项目配置就绪分开。版本/时间/原生原因真实返回，不能把控制API连通说成现场交换机可达。原脚本与批次放在可展开的既有入口，batch URL仍可恢复。资源字段只保存NOS镜像URL、参数URL、固定脚本引用，不执行安装/导入/批量下发。
- **后续明确边界**：本轮仅地址服务与资源准备；逐设备MAC/IP/Option239发布、镜像交付/安装、脚本导入及Flows联调尚未实现。旧ISC片段不是Kea配置，不能声称应用地址池已触发ZTP。不要把NOS未实现或资源未填变为现有发现/配置的额外门禁。
- 真实2.6.3原生探活/配置持久化、独立Docker管理网DORA及分配198.18.75.100验证通过；QA项目6273789a-1f92-48db-9b45-10402741c46a。测试服务仅监听QA桥接网络，不配置物理ens5；现场VLAN/Relay及硬件未验证。浏览器1440/1920、中英文、刷新恢复/主动探活/旧入口通过；Go领域测试/服务器构建、TS/Vite/定向ESLint和生成检查见docs/qa/fabric-kea。未执行Flows设备任务、NOS安装或CMDB事实写入。
- 后续入口contracts/FABRIC-API-BASELINE.md末节及infra/dev/kea/README.md。5174/8082保持，仅更新Keel后端并新增Kea，其他基础容器未重启；用户未提交变更保持。

## Flows 批次执行日志（独立 Worktree）— 2026-11-17

- 用户最新要求取代上轮“文本日志占满默认页”的组织：只聚焦批量脚本的批次、时间、完成度、完成状态和按设备读取返回内容。新worktree `/tmp/keel-flows-batch-log`、分支 `fix/flows-batch-execution-log`，基于bc706e0；未合并主环境。
- 默认日志页为BatchExecutionLog：整批计数/完成度先于分页，设备行展开TaskRun历史/尝试、结构化结果、stdout/stderr与输出文件。5kXL4XCS3e9XXlI9FeOYCs真实回归：引擎SUCCESS但设备身份冲突失败，1/1完成、失败1；空文本不再隐藏状态/结果。开始取TaskRun真实RUNNING历史，不用Loop继承的批次创建时间冒充脚本启动；等待时间留空。
- 正式Flows2.7.0新增只读GET execution batch，原OpenAPI、API清单及contracts/FLOWS-API-BASELINE.md §10记录并生成Go/TS。复用原项目/RBAC、Loop、快照、日志SSE/输出/文件，无新引擎、队列、日志库或迁移；业务结果额外原权限与Schema验证，不改Fabric/Provision状态/CMDB。
- 真实3目标断网Docker批次验证等待/运行/部分完成/成功2失败1、跨分页总数、stdout/stderr/文件返回与外项目拒绝；历史零日志失败回归。5项新Go投影测试、既有相关Go、生成漂移、TS/Vite/ESLint及21项Node回归通过；真实浏览器和截图见docs/qa/flows/batch-log/。仅安全QA执行，不下发设备命令。
- 独立预览http://localhost:5194、API127.0.0.1:8090，唯一服务别名；禁用bootstrap/后台消费者/AI，复用基础服务但不重启主5174/8082/Kestra/PG/MinIO。首期聚合成本/复杂多层归并/万级SLO等边界见QA记录；工程任务目录尚未整改。

## Flows 生命周期与日志已在当前环境生效 — 2026-11-17

- 合并09cd8d6已在master和5174/8082生效，保留Fabric0.15.0及用户/并行未提交改动。工程任务页面仅检查，未混入其整改。
- 合并后相关Go/Fabric测试、服务构建、Go/TS生成无漂移、TypeScript/Vite/定向ESLint与21项Node回归通过。主容器实际源码额外编译通过；主API健康200，Flows context2.6.0，3个JSON响应按当前契约校验，真实重启历史/ERROR筛选与经5174代理的SSE读取通过。
- 当前真实浏览器1440/1920/1280、日志分组/时间顺序/错误跳转/搜索/筛选下载/历史/单时间列表通过，0页面错误；证据docs/qa/flows/execution-lifecycle/current-environment/。仅GET既有历史，无新Execution或设备命令。
- 仅重载Keel后端；Kestra/PG/MinIO/Loki/前端未重启，端口不变，无新增迁移。临时session已清理。原独立预览证据与不同版本restart等限制保留。

## Flows 生命周期与日志整改合并授权 — 2026-11-17

- 用户明确要求“先合并”，授权把b289d8e合入当前环境。本节取代下方本轮“仅独立worktree、不合并”的阶段限制；工程任务页面本轮仅检查，未做整改，不包含在本次合并中。
- 基于当前master cd77fea，在独立集成worktree保留Fabric HTTP0.15.0、双方HANDOFF和API清单，按合并后的原OpenAPI重新生成聚合Go/TS。Flows保持2.6.0，无新增迁移；用户未提交设计、Kickoff及共享清单改动保留。仅重载Keel API，现有5174/8082端口不变，Kestra/PG/MinIO及其他基础容器不重启。
- 当前环境验收将在docs/qa/flows/execution-lifecycle/current-environment/归档；原独立浏览器及安全真实执行证据保留，不冒充Fabric/Provision业务验收。

## Fabric IP录入、固定规划与规划/实际双栏 — 2026-11-17

- 用户本轮目标是Fabric录入工程地址，不能把CMDB/IPAM读取当作录入前置。本节取代上一条“只读交换机详情/等待IPAM读接口”的实施方向。当前 **Fabric HTTP0.15.0**，唯一正文contracts/openapi/fabric.yaml及contracts/FABRIC-API-BASELINE.md末节；CMDB/Topology/Kickoff冻结事实模型、HTTP与既有业务主流程保持。
- 现有preparation接口增加强类型addressing：管理口、Loopback及明确接口名、IPv4/IPv6主机地址/前缀、VRF/网关；保留inherited_addressing。页面单台编辑、25台分页批量编辑/多行TSV粘贴和Excel共用原保存/CAS/RBAC服务。Excel新增“接口地址”明细页，支持多Loopback及普通接口，不用一个通用JSON格或单个Loopback摘要覆盖全部目标；明细更新/删除显式、源身份/版本只读。单纯连接host不被伪装成正式地址分配。
- 保存地址后沿原PUT Plan确认目标，不重跑AI；server捕获精确CI、preparation revision及完整目标到不可变Plan。原统一生成器按配置域合成IPv4/IPv6/VRF/Gateway命令，命令编辑器新增IP地址组成定位。Go检查CIDR保留主机位、同项目同VRF的单播目标冲突；地址不来自模型常识/共享模板，不要求先发现物理端口，不再增加“无上游IPAM版本”全局缺项。管理VRF默认mgmt，其他default，均可显式编辑。目标移除不暗中执行设备地址删除，具体增量配置范围见原API基线。
- 抽屉分“规划信息 / 实际信息”，同字段两栏对齐、空缺明确；Kickoff/Fabric目标不能填入实际栏。修复部分配置回采遮盖先前MAC/接口/硬件的缺陷：逐字段保留最近成功数据及field_observed_at，旧结果不倒灌新NOS。Fabric保留自己的业务证据；旧成功执行通过Flows所有者新增内部批量只读证据方法补一次缓存，不读其私有表、不刷新Kestra、不加平行HTTP API。首页默认轻摘要，单设备按需include_observed_details读取接口，details_deferred不是零库存。首页优先设备、管理IP/当前接入、Loopback、角色平面、当前NOS/实施平台及真实交付进度；未新增Sidebar入口。
- 原官方Flow源码增加原生接口IP/VRF采集与真实地址回采；**旧项目绑定仍固定原版本**，采用新版官方Flow Revision后才会返回新增字段。旧结果缺字段只显示未回采，不假装匹配。正式CMDB IPAM分配/Revision/Release写回仍是既有未交付能力，本轮没有建立替代IPAM或伪造正式事实；它不再阻断Fabric目标录入。单播地址编辑不等于已交付Anycast/共享分配工作流。
- Forward goose73/74仅Fabric目标/证据存储及窄索引，sqlc模型按原工具生成。Go模块单元测试/服务器构建、TS/Vite/受影响ESLint、9项Node测试、Go/TS/runtime schema实际生成及漂移检查通过。实际API验证单/批量录入、前缀与冲突、固定Plan、管理/Loopback命令、Excel明细导入导出及旧工件不受后改影响；浏览器1440/1920、中英文、两栏/时间/旧MAC保留、单台保存、多行粘贴、Excel预览与保存/刷新通过。证据docs/qa/fabric-address-planning/。收尾发现并修复过一次OpenAPI参数缩进导致的启动失败，当前8082 ready200，5174已生效；其余基础服务未重启。
- 验收沿独立既有QA项目6273789a-1f92-48db-9b45-10402741c46a：地址确认Plan r7、实际生成工件ID见api.json；页面编辑/导入到r10，验收后恢复原地址目标，当前r11，历史固定工件保留。无AI调用、交换机SSH/安装/配置下发或新CMDB工程事实写入，未宣称真机/生产SLO通过。临时验证session已清理；当前任务之外的用户未提交改动保留。

## Fabric 交换机关键详情抽屉 — 2026-11-17

- 用户最新要求取代上条连接参数小抽屉：实施设备清单点名称/查看详情，打开宽版高密度只读交换机详情；移除清单及独立详情的连接参数按钮/编辑抽屉。已有Excel导入导出、设备选择、AI核查、规划/命令/实施流程保留。独立实施详情路由继续有效，抽屉内可进入，返回恢复inspect稳定CI；旧connection查询仅兼容打开信息详情，不恢复编辑表单。
- 依据Fabric任务书§4.1/4.3/4.7、当前已确认工作台及全局Design System/Component Stack。共享SwitchEngineeringInfo展示型号/SN、角色/平面、机柜/U位、管理地址、设备MAC、管理IP/MAC、Loopback、当前NOS、目标系统及配置兼容版本；接口表按设备分页，普通接口地址按需查询。事实来自现有CMDB/接口身份/IPAM正式Client及Fabric固定Plan/真实执行结果，不从设备名猜接口类型，不把兼容版本当安装镜像版本，不新建DTO/资产API。当前没有正式安装镜像版本投影，明确显示暂无信息。
- 修复真实遗漏：Auto Jobs正式输出直接是outputs.targets，旧详情误读outputs.result，已有成功回采NOS也显示为空。现在按精确CI读取direct输出，兼容历史result包装；失败/其他CI的输出不当作当前设备成功回采。验收项目现有设备实际显示Cumulus Linux 5.16.0，确认Plan兼容5.16；没有启动任何安装/生成/执行操作。
- **真实查询缺口，不能伪装为数据未登记**：`GET /ipam/interfaces/{interfaceId}/assignments`虽然在当前冻结OpenAPI/生成Client存在，当前服务未实现（真实404）；项目级IP分配相关领域/表实现也未交付。本轮不扩张IPAM业务或修改冻结契约。管理IP/Loopback保留正式接口对接和分页，服务不可用显示“地址查询尚未接通”，不能将连接host/DNS伪装成接口IP，不能用空数组宣称没有地址。后续由IPAM所有者实现既有Operation后自动消费。管理地址和已登记MAC/接口/NOS现在正常展示。
- TypeScript/Vite、受影响ESLint、6项导航/交换机语义定向测试通过；真实5174在既有验收项目6273789a-1f92-48db-9b45-10402741c46a，1440/1920截图及请求记录见`docs/qa/fabric-switch-details/`。验证抽屉字段/NOS、URL刷新、独立实施详情返回和Escape，0页面错误/业务写入；IPAM404按上述真实未交付项单独记录，不宣称全API通过。未改API/Schema/迁移/后端，不影响其他模块；临时验证session已清理。

## Flows 执行生命周期与 Kestra 日志整改（独立 Worktree）— 2026-11-17

- 用户否决旧“范围与时间”页面与四时间列；本记录取代下方旧执行中心布局结论。主任务是生命周期及本地Kestra日志交互。分支 `fix/flows-execution-usability`、目录 `/tmp/keel-flows-execution-usability`，不合并主环境，不触碰并行修改。
- 实际检查本地Kestra OSS2.0.7日志页面与同版源码。默认全宽日志；任务/尝试分组、时间顺序、错误/警告跳转、搜索、最低/精确级别、任务/尝试筛选、折叠、复制/下载、实时跟随；执行过程使用真实Execution/TaskRun.histories；画布移到更多检查。列表只有一个发起时间，保留模块、目标范围、发起人和状态。
- Flows HTTP2.6.0：原详情增加histories，原日志及下载增加一致筛选，新增项目授权logs/follow SSE；原OpenAPI、contracts/FLOWS-API-BASELINE.md §9及API清单记录并生成Go/TS。修复LOOP日志遗漏、LEVEL不支持EQUALS、resume必须multipart，以及同原版本restart显式revision导致原生返回旧ID；无迁移/新日志库/事件平台。
- 安全QA真实执行覆盖暂停/继续/重放/终止/失败重试/原版本重启；53个真实响应按Schema校验。真实浏览器验证日志分组/时间顺序/搜索/过滤下载/错误跳转，分时输出经SSE无需刷新，页面终止、状态历史及1440/1920/1280截图；21项Node回归及相关Go、生成漂移检查通过。详细验收、限制和截图见docs/qa/flows/execution-lifecycle/。
- 独立预览http://localhost:5192、API127.0.0.1:8089；唯一代理别名与容器，禁用bootstrap/后台消费者。主5174/8082及Kestra/PG/MinIO未重启。未执行硬件命令，不声称Fabric/Provision业务完成；不同版本restart未验收。

## Flows 执行中心合入当前环境 — 2026-11-17

- 合并f1867af已在master及当前5174/8082生效。合并后Go/TS生成无漂移、Go构建、TS/Vite、定向ESLint及21项Node测试通过；当前真实API2.5.0的8个响应按Schema校验，开始时间区间/非法时间/cursor隔离与提交元数据实测通过。当前浏览器1440/1920/1280、中英文、真实资产范围/结果、URL刷新及local试运行退出码通过，0页面/API错误；原chunk/Library和契约告警保留。仅GET业务历史，无新Execution/SSH/CMDB写入，临时验证session已清理。
- 用户已明确授权合并7069b13；本节取代下方“仅worktree、不合并”的阶段限制。保留当前Fabric0.14及实施工作台导航重组，不回退并行成果；双方HANDOFF记录完整保留，受影响聚合Go/TS从合并后的原契约重新生成。
- 当前Flows HTTP2.5.0，执行中心按下发范围、发起人和提交/开始/结束时间组织；真实结果、任务/日志/文件和高级执行图仍在。原contracts/openapi/flows.yaml、contracts/FLOWS-API-BASELINE.md §8及API清单记录可选dispatch元数据、权限和时间过滤修复，无新端点/迁移。
- 5174沿现有前端加载，8082只重启Keel API；不改端口，不重启Kestra/PG/MinIO，不覆盖主工作区无关未提交修改。当前环境验收独立归档docs/qa/flows/execution-center/current-environment/；此前独立预览证据保留。

## Flows 执行中心：下发范围与时间优先（独立 Worktree）— 2026-11-17

- 验收已完成：21项Node测试、相关Go测试与真实DB投影权限/项目/Revision隔离、OpenAPI/Go/TS生成漂移、TS/Vite构建及定向ESLint通过。原生开始时间上下界与分页/非法时间/cursor隔离实测，7个真实响应按Schema校验；浏览器1440/1920/1280、中英文、URL刷新、真实4资产范围/返回名称与状态、local trial退出码、默认无graph请求均通过，0页面/API错误。未运行任何新Execution或设备命令；原大分包/Library及契约风格警告保留。
- 用户明确要求关注任务下发范围与时间、不关注画布，并授权在worktree整改。分支feat/flows-execution-center，目录/tmp/keel-flows-execution-center；基于已提交f8e6965，不复制主工作区并行Fabric0.14/设计改动，不合并或重启主环境。
- 列表增加真实目标数量、发起人、提交/引擎开始/结束时间、耗时，时间区间与流程/状态筛选保存在URL。详情默认“范围与时间”，按原始提交的稳定资产引用展示范围和实际返回结果/名称，任务时间线与执行图是次级查看。日志、输入、输出、文件、精确历史Source、原生操作和父子执行保留；默认不查graph。未知范围/结果不猜，不把引擎成功当设备成功。
- Flows正式分支API2.5.0：原执行摘要增加可选dispatch（原持久提交元数据），分页后一次批量精确匹配项目/引擎ID/Flow/Revision，业务字段额外校验autojobs.execution.read；Context补该已有权限。详情复用原Auto Jobs读取原请求目标，无新端点/迁移/CMDB私表访问/执行引擎。原contracts/FLOWS-API-BASELINE.md §8、OpenAPI及API清单记录，Go/TS按原工具链生成。
- 修复真实时间过滤缺陷：Kestra2.0.7会把两个startDate操作数重写成同一边界；现在原生startDate下界/endDate上界+dateFilter=START_DATE，公共语义仍为开始时间范围，分页前过滤。已实测开始命中且结束晚于上界的原记录仍返回。校验非法/倒置时间和cursor筛选隔离。提交时间是Keel回执，不是设备收到命令的时间；执行锚点/预约时间/逐设备接收或起止时间缺少正式事实时不补造。
- 本地试运行标识不下发设备，实际退出码独立展示；原生Replay无新回执时也保留local-only标签语义。业务结果仅消费原Schema验证通过的明确版本输出并按asset_id匹配，脚本结果按唯一target_id匹配；设备输出名称不是CMDB事实。没有成功率/设备进度假聚合或自动业务状态更改。
- 独立预览http://localhost:5190，API127.0.0.1:8088；服务名/代理地址唯一，避免并行Fabric已发现的共享backend别名问题。开发预览禁用bootstrap/后台消费者，不迁移数据库，不覆盖共享作业定义。测试只读取现有授权历史，不运行设备命令或新Execution。验收映射、原回执及截图见docs/qa/flows/execution-center/。
## Fabric 页面职责收敛与实施工作台子路由 — 2026-11-17

- 用户批准本轮只重组页面/路由，不改变规划生成、命令编制、审阅、Flows提交、回采、RBAC及固定版本语义。依据 Fabric 任务书§4.1–4.7/§6/§8、全局Design System/Component Stack；用户新批准的独立设备详情取代旧§4.7大抽屉形式。当前Fabric HTTP仍 **0.14.0**，无API/Schema/生成客户端/后端/数据库迁移修改。
- Sidebar保留实施设备、ZTP/接入、实施工作台、网络架构、任务记录；原网络规划及配置与核查合为一个工作台入口。工作台真实子路由为 `/projects/:projectId/fabric/workbench/{plan,commands,results}`，原 `/fabric/plan`、`/fabric/configuration`（含旧结果参数）兼容转向，不再被Workspace归一化抹掉子路径。共享项目导航适配器、稳定CI/工件/任务ID、项目授权与请求上下文保持。
- 实施设备页只负责准备清单、筛选/选择、Excel及本页AI缺项核查；点设备名进入 `/projects/:projectId/fabric/devices/:ciId`。独立详情按实施概况、端口与连接、配置与结果组织，读取现有Fabric/固定CMDB输入及已有执行结果，连接参数仍用小抽屉编辑，不再把所有元数据塞入大抽屉。显示已确认Plan目标与真实已返回活动，不伪称完整历史或推断实际NOS；命令工件Plan版本独立标识。
- 方案编制按配置域切换，展示角色/型号组的真实目标参数，保留兼容方案选择、缺项、AI建议和原参数编辑确认；删除重复设备目录/网络统计/无效下一步链接，模板/依据收进次级详情。命令与实施保留左设备、中编辑器、右命令组成及原保存/审阅/提交链路；结果单独子路由。历史配置仍可从更多操作按需分页选择，所有后台任务沿原任务记录访问；发现/接入的原任务能力保留在方案页次级入口及旧task链接，不删除功能。
- 命令草稿、命令清单筛选/分页/批量选择以及规划编辑草稿按用户/项目/授权上下文/输入版本隔离恢复；设备详情返回传精确CI/工件和站内return_to，工作台类别与详情Tab由URL恢复。不会因查看设备而保存规划、执行AI或操作交换机。
- 验证：受影响ESLint、TypeScript、Vite构建与5项导航/命令分类Node测试通过（原有大chunk/Flows动态导入提示保留）。真实5174浏览器在既有验收项目6273789a-1f92-48db-9b45-10402741c46a读取现有Plan r6/8设备：旧URL兼容、独立详情/端口、三子路由/刷新、命令草稿返回恢复、参数编辑/连接抽屉Escape、历史配置、任务记录及中英文通过；1440×900/1920×1080截图在 `docs/qa/fabric-workbench-navigation/`，browser.json与state-browser.json记录结果。仅GET业务数据，无新生成/保存/执行/CMDB写入；没有重复真机或AI流程测试。主5174沿现有HMR生效，未重启其他模块/基础服务；原工作区无关未提交修改保留。

## Fabric 按交换机统一编制、三栏命令工作台与单次批量提交 — 2026-11-17

- 用户最新授权取代按域多次执行：实施设备→网络规划→配置生成联动；当前 **Fabric0.14.0 / planning Skill v5 / command-assist v3**。权威入口contracts/openapi/fabric.yaml及contracts/FABRIC-API-BASELINE.md末节，依据原任务书§4.4/4.5/6/8和全局Design System/Component Stack。本轮不改冻结CMDB/Topology/Kickoff/Flows事实或HTTP契约。
- 真实根因不只界面：原生成按Assignment建立多个ChangeSet，同一交换机被按初始化/端口/路由/RoCE拆成多次执行；AI有lossless候选却需要额外采用才进入目标。现在校验后的参数直接编入待确认Plan（既有确认参数优先），用户统一确认；后端按稳定CI合并4类目标、固定源策略/NOS和端接端口，生成**一个ChangeSet、每设备一份完整有序命令**。后台任务恢复复用已保存工件及原Revision，不因后续新Plan重建。
- 新可选result.changeset_id、ChangeSet/summary.configuration_domains、Target.module_issues为正式生成类型；goose72仅增加Fabric工件元数据。模块缺项只省略相应模块，保留设备其他完整命令，不用空ChangeSet/全设备失败代替。已有单Profile接口及历史工件兼容。配置分类只是编制/导航，正式执行仍沿原命令修订/digest/明确审阅及Flows≤200设备内部批次，一次用户提交。已全部保存时按钮禁用；重复保存不新增修订、不覆盖已编辑/排除设备，旧修订仍冲突。部分实施不自动成为完整交付。
- 页面保持三个内部页面，检查页为左设备、中完整命令、右命令组成。类别从当前脚本实时识别，点选滚动并高亮全部对应行，编辑后自动重算；保存/切设备/刷新/稳定ID与任务入口保持。统一工件不再显示可重复执行的域组卡片，也不允许把一台设备的完整脚本批量覆盖其他设备；原legacy共享脚本能力保留。设备列表增加已编制模块摘要，规划链接进入统一生成器；命令AI读取此设备实际适用的全部域，避免只读初始化模板或给OOB套RoCE。
- RoCE采用官方Cumulus5.16 NVUE ASIC预设的实际mode命令，自动参数候选不能把文档回采示例ECN阈值/动态Buffer数值冒充明确下发目标。用户已有确认参数不覆盖。当前确定性范围仍是基础初始化、接口、支持的BGP/ECMP/BFD/策略引用及RoCE mode；完整VLAN/MLAG/EVPN、编号接口IP下发、任意ASIC Buffer及管理账号配置没有被本轮伪装为自动生成完成，具体边界在原API基线列明；人工审阅NVUE命令编辑仍可用。
- **重要环境根因**：旧Flows预览后端与主后端都宣告Docker别名backend，5174会交替拿到新旧Fabric结构，造成同一任务刷新后root字段/合并展示随机消失。infra/dev/compose.yaml将主前端代理固定到keel-v2-dev-backend:8080；只重建主frontend，保留预览后端、端口与其他基础服务。后续预览不得依赖共享backend别名指向唯一服务。
- 真实验收沿验收项目6273789a-1f92-48db-9b45-10402741c46a（Fabric Stateful Acceptance a747fb71），不是test-b300。真实AI任务fe18354b-9bca-4624-b595-ddbb763f67a5已返回无损参数并进入草稿（v4）；最终v5另外收敛不可执行的示例阈值，定向领域测试覆盖。测试Plan r6，生成任务3986aaba-e792-46ec-8f38-3396f422fb7a，工件e70d6628-e50e-585e-8d46-020fe2b14ff9：8唯一交换机、6个lossless目标、78条生成命令；一次保存8份各自脚本，每台1次明确apply。OOB无lossless，端接/IP/路由缺项留在实际设备相应模块，不阻断其他模块。
- Go/TS实际生成与构建、受影响ESLint、定向编译/参数保留/模块隔离/脚本行号测试、OpenAPI校验通过（6个既有unused warnings）。浏览器1440/1920验证真实目标、RoCE/端口高亮和刷新，证据docs/qa/fabric-device-configuration/。后端迁移至72并部署，前端5174生效；临时验证session收口清理。未下发SSH、未启动Flows设备Execution、未审批/标记交付/修改CMDB事实，不声称真机或生产SLO通过。用户及其他任务的未提交修改保持原样。

## Flows 容器试运行合入当前环境 — 2026-11-17

- 合并提交54d6010已在master生效。当前5174/8082真实API读取Flows2.4.0、Kestra2.0.7与两项可用镜像；Ubuntu Shell/Python、NVUE候选diff/无效命令、同键幂等/异载荷409/CSRF验收通过，87个真实响应按OpenAPI校验。当前页面1440/1920/1280及中英文实测通过，0页面/API错误；截图及回执已归档current-environment。主API/前端就绪200；仅重启Keel后端，其他基础服务未重启；临时验证session已清理。
- 用户明确授权将控制流恢复207ba14与容器试运行7305e0a合入当前master；本节取代下方“仅独立预览、不合并”的阶段限制。先在独立集成worktree合并，保留当前Fabric0.13.0及双方交接记录，按合并后OpenAPI重新生成全部受影响Go/TS产物，不采用旧分支的聚合客户端覆盖当前契约。
- 正式Flows API保持本次新基线2.4.0：GET `/api/v1/flows/workbench/execution-environments`、POST `/api/v1/flows/workbench/script-trials`；原OpenAPI、聚合引用、`contracts/FLOWS-API-BASELINE.md` §7与`contracts/governance/ACTIVE-MODULE-API-INVENTORY.md`记录权限、Envelope、幂等、结果读取和环境限制。无迁移、端口变更或其他模块API改动。
- 主工作区其他未提交设计、Fabric/Kickoff代码及契约清理保持原样；仅对共享API清单做三方合并以叠加本次Flows记录，不将他人未提交修改纳入本次提交。前端沿5174热更新，后端8082加载新代码；不重建/重启PG、Kestra、MinIO或其他业务容器。当前环境验收追加到`docs/qa/flows/container-dry-run/current-environment/`，原独立验收证据保留。

## Flows Studio：显式环境与真实本地 Docker 试运行 — 2026-11-17

- 用户当前授权在独立worktree `/tmp/keel-flows-dry-run`、`feat/flows-container-dry-run`继续整改（基于207ba14控制流恢复）。最新明确最小Docker即可，不要求完整Cumulus VX/KVM；不合并主工作区，不覆盖并行Fabric开发。
- 执行镜像移回任务配置显式位置：已验证环境自动默认，展示镜像tag/固定ID、工具与范围；已有自定义镜像不静默替换。原有控制任务、参数绑定及高级Runner配置保留。单Shell/Python草稿可不保存原Flow直接“容器试运行”。
- 当前Flows HTTP **2.4.0**：原OpenAPI增加GET execution-environments / POST script-trials，原聚合引用和Go/TS实际生成。变更与消费者记录在contracts/FLOWS-API-BASELINE.md §7及原API清单；无数据库迁移或新增权限。结果复用原execution/task-runs/outputs/file/actions接口，Kestra2按task_run_id读取任务文件。
- 试运行生成独立项目namespace Flow，经原Kestra Docker Runner执行，断网/非privileged/1CPU/1GB/PT2M，不继承原hooks/凭据/namespace文件/挂载/Runner。采集真实退出码、stdout/stderr与文件，Collector SUCCESS不伪装脚本成功；空stderr正确处理。原流程不修改，内部试运行定义在原生分页前从普通目录排除。
- 实际构建Ubuntu26.10 GPU实施基础工具镜像，以及Debian12+原始NVIDIA NVUE组件镜像（Cumulus5.18.3源，NVUE1.14.0.81-cl5.18.2u5）。原生nvued初始化无Mock；help、hostname候选、diff和无效命令已实测，不冒充完整VX/ASIC/端口/转发或GPU硬件验证。构建/校验/能力边界见infra/dev/flows-runtime/README.md。
- 幂等复用原workbench_command；同键同载荷复用执行，异载荷409。修复原回执核对的Kestra2标签过滤格式，并按原flow_id/namespace/request_id核对；真实QA模拟丢失响应后找回原执行，无重发。独立开发API禁用后台消费者和bootstrap，防止旧worktree领取共享业务任务或覆盖定义。
- 独立预览http://localhost:5188、API127.0.0.1:8087；启动说明infra/dev/flows-dry-run-preview/README.md。主5174/API8082未由本次重启。真实API覆盖NVUE有效/无效与Python退出3、参数/文件/幂等/CSRF；原OpenAPI校验78个响应，生成Go Client现场调用通过。相关Go、17项Node回归、TS/ESLint/Vite及定向生成漂移检查通过；既有大分包/Library及契约风格告警保留。浏览器与截图、逐条需求映射和限制见docs/qa/flows/container-dry-run/，不宣称真机或生产SLO。

## Flows Studio：恢复流程控制、明确配置及完整传参 — 2026-11-17

- 用户已纠正上一轮“只能新增脚本”的错误收窄，本节取代先前 Flows 独立整改的产品边界。本阶段仅在 `/tmp/keel-flows-controls`、`fix/flows-studio-controls` 实施，不合并当前主工作区，不覆盖并行 Codex 工作。依据当前 Flows 任务书§5.1–5.4及全局 Design System/Component Stack。
- 新增任务恢复 Shell/Python、顺序/并行、If、Loop、LoopUntil、Dag、Subflow及Log，按当前插件Schema可用性启用；分支/循环/容器、流程级失败/结束处理有真实添加入口。当前Kestra使用Loop而不是不存在的ForEach；控制任务图折叠内部路由、保留原生边成员及then/else，纵向布局避免全部缩成不可读。非脚本选择返回画布，Inspector选择重置滚动，唯一高级YAML定位当前任务。
- 字段由实际Schema控制，常用项说明用途/引用/默认；镜像/Runner自动沿原锚点默认，摘要显示，高级才编辑。弃用字段不供新增，已有值保留；可选字段可移除真实YAML键及再次添加。移除重复任务YAML区域、插件帮助按需Markdown；没有高级项不显示空入口。
- 固定流程设置入口：类型化输入定义、运行时填写→脚本环境变量绑定（含Loop item.value）；Schedule与输入分区，默认停用、Cron/时区/启停/移除/触发输入映射。未知输入/触发器扩展保留到高级模式。改任务ID按明确引用更新DAG及Pebble outputs，不修改无关脚本文本。
- 无API/OpenAPI/后端/Schema/迁移/生成类型/依赖变更，按用户要求明确记录；沿现有source/graph/plugin/validate/save/launch接口。独立预览容器keel-v2-dev-flows-controls-preview，端口5186，复用现有后端权限；5174及既有服务未重启。
- 验证：17项Node测试、TS/受影响ESLint/Vite通过（原有构建提示保留）；七种控制结构实际Kestra校验均成功；真实1440/1920浏览器新增Loop→If→Python/Log、类型输入/绑定/删除可选字段/保存/刷新通过，补充1280及英文/高级环境展开检查。实际运行仅QA本地打印/日志：父执行与两个Loop子执行SUCCESS，运行参数与两个分支消息实际核对，未SSH/设备/AI/CMDB写入，Schedule未启用。证据docs/qa/flows/studio-controls/，最新截图final-*；预览启动文档infra/dev/flows-controls-preview/。原脚本DAG连线/删除/保存/刷新回归及控制选择/URL刷新/当前任务YAML定位也已通过；临时QA验证session已清理，主Web/预览/API健康200。
## Fabric 实际网络规划与命令生成闭环 — 2026-11-17

- 当前 **Fabric HTTP0.13.0 / fabric-network-plan.v3**，权威入口contracts/openapi/fabric.yaml及contracts/FABRIC-API-BASELINE.md末节。依据原任务书§4.4/4.5/8、既有固定CMDB输入与全局UI规范。上两轮仅补参数能力/空白页，不等于项目完成了网络规划；本轮已通过真实模型→确认Plan→设备命令链路，取代“仍只含UTC”的状态。
- 根因：原规划把选中Profile示例当项目目标，知识命中DGX目录/错误NOS版本，整份型号模板重复撑爆上下文，任务120秒又被Provider30秒截断。现在兼容Profile仅为Adapter/策略引用，显式项目参数与设备覆盖优先；inherit_profile_parameters=false不继承示例地址/时区。AI逐一回答全部决策组，返回适用性与强类型参数候选；既有确认目标不能被新建议自动删除。
- 端口策略可明确采用confirmed_connections，CMDB自有固定输入投影按所选设备分页读取真实端接端口；Port Intent/逐设备覆盖优先。domain_scopes区分真实适用域，OOB不被强制要求RoCE。不复制CMDB事实、不全量浏览器下载。未采用参数的组直接返回真实待确认项，不创建空ChangeSet；正确组正常生成。
- 官方Quick Start/Port Attributes/RoCE/Basic BGP四份Cumulus5.16正文已通过原上传、扫描、提取、审核及Pack构建发布，当前Pack01a1e8c6-ce9c-7ed8-bd8b-5fa064b7fb10保留全部旧源。检索按NOS版本与实际配置主题，型号上下文仅保留能力摘要。原Kickoff已固定Pack不变；旧SearchBatch与其他AI任务超时规则不变。
- 真实范围：项目6273789a-1f92-48db-9b45-10402741c46a，固定CMDB d15d5312-0cee-433a-8d97-ab9d32f0f8c0，8台SN5610。真实模型任务4cc296c2-8b59-4fe3-be76-d7852852743d返回12/12组，已明确采用5组有效参数并通过原PUT保存新Plan r4；旧r3及证据未改。最终生成任务50012500-3efe-4e32-87b1-f58c25799724：5组/14个设备-配置域目标ready，8个唯一设备，**72条命令（8主机名+64接口策略）**。端口策略为已登记16个本地端口的admin up/speed auto/FEC auto/MTU9216，没有UTC或伪造现场地址。
- 真实未决输入：OOB没有确认端接；路由没有正式现场ASN/Router ID/Peer；计算网RoCE lossless建议尚未由用户选定。保留原规划页建议/参数采用入口和确认步骤，不自动启用RoCE或造路由，不阻断已明确初始化/端口组。暂无新迁移、CMDB/Topology冻结契约修改或其他模块页面修改。
- 验证：Go/TS生成和实际构建、受影响TypeScript/ESLint、定向规划/域回归、OpenAPI校验通过（6个既有未使用组件警告）；真实API确认以上目标和命令。后端已部署/ready，前端5174沿HMR生效。按用户要求不重复浏览器/设备测试，前端回归用户执行；未运行SSH、Flows执行、审批、交付或CMDB事实写入，不声称真机通过。临时授权验证session收口时清理。

## Fabric 生成命令→检查页空白与旧 AI 上下文修复 — 2026-11-17

- 用户实际任务40d66e7e-a530-4992-a7cb-5a89b2efed4f已成功生成3组/8设备，但检查页不自动选择ChangeSet；旧规划r3只包含baseline.timezone=UTC且设备已一致，旧代码清空commands，造成点击生成后像没有结果。修复为进入检查/结果页自动选第一个有效工件，已有选中保持；不假造新配置、不修改用户项目规划。
- unchanged目标保留完整待审阅目标命令，同时明确无需重复下发；旧工件按其保存的configuration/port_names恢复只读展示，不读取latest、不改原命令修订或事实。批量保存只选ready，避免把展示命令变成无意义重复执行。编辑页展示精简的真实确认目标及规划入口。
- AI命令建议升级fabric-command-assist.v2：读取工件绑定的历史Plan/Input Snapshot、该CI角色/端口/明确目标和真实型号规格，旧Profile不再独占上下文。空脚本现在允许表示无必要变更，显示模型摘要并禁用空内容填入，避免为了非空输出重复时区命令；不让AI补造现场配置，不扩大配置域或写CMDB。
- 验证仅定向：新增legacy unchanged命令展示单测、Go构建、受影响TypeScript/ESLint；对用户现有任务做真实GET，3组返回成功，首组2/2设备各有1条目标命令，状态仍为unchanged。没有新建规划、启动设备/AI任务或做浏览器全量回归；临时只读验证session已清理。真实模型新上下文输出尚未验证，不宣称完整工程配置已生成。
- API字段/Schema/迁移/CMDB和其他模块均不变，Fabric仍0.12.0。重要：上轮补齐的是规划参数与AI候选能力，不等于现有项目r3已经补齐了初始化/端口/Routing/RoCE目标；本节纠正之前含糊的完成表述。

## Fabric 网络规划：AI 参数候选与确认实施目标 — 2026-11-17

- 用户在Configuration收敛后要求补齐规划，并纠正“只硬写模板和表单”的方向。当前 **Fabric HTTP0.12.0**、规划Skill **fabric-network-plan.v2**。权威契约仍为contracts/openapi/fabric.yaml和contracts/FABRIC-API-BASELINE.md末节；不改CMDB/Topology冻结事实/API，不开发其他模块。
- Plan Assignment新增可选强类型configuration/port_defaults/device_targets/hostname_from_device_name，沿原PUT Plan/CAS/不可变Revision保存。共享参数、逐设备覆盖和明确端口身份贯通命令生成；重生成保留同稳定组的确认参数，显式配置不再被旧模板覆盖。多台设备不自动复制同一个模板Hostname/Router ID；可明确选择采用各设备登记名作为主机名。参数改变只提示对应CI，不污染旧证据。
- 规划AI复用原Gateway/路由/知识/策略，输入增加完整明确Plan及CMDB型号规格；除方案推荐外可返回同Canonical Schema的配置参数候选。前端展示真实建议参数，用户明确采用并确认Plan后生效。模型不能编造现场DNS/NTP/ASN/Peer或直接写库/执行；单条参数候选无效不丢弃其他建议，AI不可用不作卡点。
- 网络规划“编制实施参数”复用原共享控件，支持整组基础/端口/RoCE与逐设备主机名、Routing和真实端口选择；表单用于确认/补缺，AI建议先展示，配置来源仍固定版本。端口/设备按选择分页，所属设备在后端批量验证；设备目标摘要和详情读有效参数，不继续只展示旧Profile内容。
- 同步修正新字段真正消费时暴露的DNS IPv4/IPv6 union命令序列化，以及Cumulus5.16 NTP使用system ntp和DNS/NTP列表替换/清空。官方依据见原API基线链接。只更新官方Flow源码，不擅改用户已绑定的固定Flow版本；旧绑定需按原Flows版本机制显式升级。
- 本次验证限定Go/TS实际生成、Go构建、受影响TS/ESLint及定向领域回归，不跑浏览器/AI/设备任务，不用样例数据判定完工。仍不宣称任意ASIC QoS、编号接口IP下发、全厂商或真机验收；这些不是本轮参数编制已实现的能力。

## Fabric Configuration：三页面一致布局与操作层级 — 2026-11-17

- 用户最新要求取代上条“统一单页”：保留从左到右三个内部页面“生成配置 / 检查与编辑 / 实施结果”，仅一层导航，URL通过configuration_view恢复；不增加Sidebar菜单，不恢复差异Tab或第二套顶部导航。
- 三页沿同一标题、导航、卡片/工具栏规范。生成页只处理范围与命令生成，生成按钮移到卡片右上；检查页保留设备列表、编辑、批量保存及明确提交；结果页同一设备列表配执行/回采结果，回采/结果恢复操作在顶部。模板及交付仍在更多菜单，不删除能力。
- 移除重复说明、底部生成/结果恢复操作和混杂的结果展开区；成功提交/回采切到结果页。选择配置组保留当前结果视角，组内草稿及选中对象沿现有上下文保留；进入生成页不重建后台任务/命令编辑工作区。
- 本次仅修改ConfigurationWorkbench.tsx、ConfigurationStart.tsx及本记录；API/schema/数据/执行语义均不变。TypeScript、受影响ESLint及差异检查；遵用户指令未做浏览器/设备测试，未调用AI、未下发设备命令。

## Fabric Configuration：统一单页布局整改 — 2026-11-17

- 用户明确移除“规划与实际差异”入口，纠正三步条+顶部双页签叠加及进入配置后整页变形的问题。本轮只调整前端，不改配置生成后端、API、数据或其他模块。
- 主页面固定为“配置范围与生成→生成结果组→左设备/右命令”。生成前后范围区、设备配置区均保留，不再隐藏生成区/切换成第二种页面；移除三步条、配置/交付双页签和差异Tab。生成按钮明确为“生成设备命令”，说明实际产物是现有确认目标对应的NVUE命令，不声称自动补齐未定义参数。
- 设备命令始终为主内容，执行/回采结果在下方按需展开，展开前不请求原生日志。提交/回采仍需原明确确认；设备缺项消息保留。模板与完成交付保留到“更多操作”的次级面板，不删除功能。
- 切换配置组保留本页各组未保存的编辑；旧configuration_task/changeset深链接及旧execution参数仍可恢复结果入口，生成/选择清理无用config_tab。原目标差异计算及回采核对后端保留，不再作为独立页面导航。
- 依据本轮用户指令、Fabric任务书§4.5及全局Design System/Component Stack。仅执行TypeScript、受影响ESLint和Git差异检查，按用户要求未跑浏览器/设备/AI回归。当前规划若仅绑定时区测试目标，仍只生成该目标；本次布局调整不将它包装为完整初始化配置。

## Fabric Configuration：确认规划驱动的真实配置实施工作台 — 2026-11-17

- 用户已否定上一轮只改元素的整改；本节取代旧“Configuration收敛”说明。当前 **Fabric HTTP0.11.0**，契约唯一正文是`contracts/openapi/fabric.yaml`及`contracts/FABRIC-API-BASELINE.md`末节。其他模块的HTTP/事实语义不变。
- 已替换Profile-first主入口：`ConfigurationStart.tsx`按已确认规划展示网络/型号/角色/去重设备范围和适用配置类别。用户选择类别并一次发起生成；后端`configuration_plan.go`从固定Plan取得所有准确Assignment、Profile Revision和Port Intent，按组生成原ChangeSet。没有模板参数冒充范围，也不让用户逐个选择Profile拼装主流程。
- 复用原configuration_preview持久任务，新增typed configuration_plan输入/configuration_result输出。每组采用父任务派生稳定ID，重启/租约恢复复用已生成工件；缺项/失败按设备域组返回，其他组可以继续。ready/unchanged/attention实际数量明确，不把“生成工件”说成“配置成功”。无新队列/配置引擎、无新迁移；旧单Profile预览和任务链接兼容。
- 工作区按生成结果切换配置组，设备/命令/差异按页和选择读取。直接展示生成命令并编辑；可显式保存各设备自己的生成配置（后台批量，不复制一台命令给全组），保留之前保存的编辑/排除。AI仍只是当前设备命令建议，需应用/保存。审阅确认精确已保存版本后经原Flows实施，执行及回采结果留本页，详细历史归任务记录。
- 上一轮未提交的命令编辑后端为本次必要依赖：迁移71、不可变command revision/digest、原生reviewed NVUE任务及连接/回采/结果恢复等一并承接；未修改其他用户未提交设计/数据文件。模板管理、完成交付和原ZTP/设备/规划入口保留。
- 依据Fabric任务书§4.5/§6/§8、全局Design System与Component Stack及本轮用户明确边界。按用户要求不跑浏览器/设备/AI回归，由用户验证前端；本次仅生成正式客户端、Go构建、TypeScript及受影响ESLint/差异检查。不得使用旧截图冒充新界面验收，也不宣称真机/生产SLO通过。

## Flows 脚本与画布独立整改 — 2026-11-17

- 用户最终范围收窄为“脚本功能的画布包装”，不扩展通用工作流、dry-run、工具栏或其他模块。分支fix/flows-studio-usability，worktree /tmp/keel-flows-studio；本次先前主工作区的Flows前端修改已迁走并反向恢复，仅触及本任务文件，未覆盖其他Codex的Fabric/后端/契约修改。
- 新增可见Shell/Python脚本入口，自动选择与脚本编辑同步；配置读取实际插件Schema，支持说明、可选字段及复杂JSON显式应用。YAML AST修复block/flow集合互换时的前后换行，删除最后任务不再拼成[]inputs:；保留无关原文/表达式。
- 画布只包装脚本：折叠Kestra内部路由节点，连线保留实际原生边成员。顺序流程显式转换成Dag保留原先后关系；连接/移除依赖写入真实{task,dependsOn}结构，拒绝循环/跨组，删除清理同组引用；脚本选择/首次保存后的深链接与刷新恢复。其他复杂控制流保留原生图，不伪称完整通用编排器。
- API/Schema/迁移/后端/生成文件：无修改；复用现有source/graph/validate/save。按用户要求明确记录，HTTP契约版本保持。主要文件Studio/FlowCanvas/document/TaskFields/scriptGraph及定向测试。
- 验证：12项Node定向测试、TS、ESLint、Vite构建通过（既有大分包/Library混合导入提示保留）；真实浏览器1440/1920新增/编辑/连线移除再连接/原生校验/保存/刷新，另验空任务后重建、复杂JSON错误和英文入口，0页面/API错误。未启动Execution或设备命令。证据docs/qa/flows/script-studio/；仅QA namespace内保留明确命名的演示Flow。
- 独立构建预览容器keel-v2-dev-flows-studio-preview运行5185，沿项目命名前缀与现有网络，依赖卷只读、Vite缓存私有；5174及API健康200。预览复用现有后端和权限，保存写入对应真实项目namespace；验收使用记录的QA项目。启动文件infra/dev/flows-studio-preview/。已按用户要求合入当前master（e21efe1），5174热更新生效；合并仅交接记录新增段落冲突，双方记录均保留。合并后12项定向测试通过，当前5174真实浏览器1440/1920验证双脚本节点、原生依赖及脚本选择，0页面错误；Web/API健康200，未重启现有服务、未触发Execution。当前环境证据docs/qa/flows/script-studio/current-environment/；临时验证session已清理。

## Fabric 网络规划结果整改：工程结构、设备目标、差异决策与实施衔接 — 2026-11-17

- Fabric **0.9.0**；本节取代0.7/0.8的Profile清单式结果展示。网络规划结果按“已有网络组织→设备与目标→需要决定→下一步实施”呈现，设备名/型号/位置/角色与真实DNS/NTP/MTU/FEC/路由/PFC/ECN等参数为主体；Profile名称、Adapter及版本收进次级详情。没有将匹配成功说成实际配置通过。
- 新可选 `implementation.network_context`来自固定CMDB输入及Fabric明确Intent，保存网络分组、角色、型号、稳定成员和设备端口/连接端点计数。未知不猜，明确多平面关系保留，端点计数不是独立线缆总量、重叠分组不求和当总量。生成的覆盖查询与AI共享；保存时服务端重算，不信任前端汇总。
- 复用已有生成API/持久后台任务和确认Plan接口；已确认的兼容精确配置版本在重新生成时保留，不被latest替换。配置预览/审批/执行逻辑不重建。无新迁移、CMDB冻结模型/Topology无改动。
- 设备按40个明确CI分页读取原devices；单设备端口/连接按选择走原固定Release/Revision的CMDB fabric-input分页。已修连接asset_id筛选错误要求双端同设备造成漏连接的问题；双端仍必须属于授权Release。端接设备名/端口名在页后从快照版本富化，不取live名称。
- 具体决策只列未定义目标、多个备选、实际端口未选、组内固定Hostname/Router ID需逐设备确认及适用IP规划缺项。端口默认策略不伪装已应用；没有将无采集当符合。下一步按准确组/固定配置版本进入原差异预览，确认规划不下发命令。
- 实际验收：独立PostgreSQL迁移至70并通过原Fabric完整HTTP集成及新增单设备连接/快照名称/重生成保留旧配置版本；明确/未知/多平面分组定向测试通过。Go/TS实际生成及漂移、Go构建、前端TS/ESLint/Vite、契约lint/layout通过。真实1440/1920浏览器8台设备→3个明确网络/角色组→设备目标/单设备端口及2条连接→保存r3→固定组配置准备通过，0页面错误，无设备下发/CMDB写入。QA项目沿既有明确fixture，不以样例替代通用领域实现；截图及回执见本节目录。
- 依据原Fabric任务书§3/§4.4/§8及全局Design System/Component Stack；原契约唯一入口contracts/FABRIC-API-BASELINE.md末节、OpenAPI0.9.0。实现 `PlanResult.tsx`、`PlanDeviceDetails.tsx`、`planPresentation.ts`及原network_plan.go。验收证据 `docs/qa/fabric-plan-results/`；原IPAM正式发布/投影缺项与真机/生产SLO边界保留，未用模板或AI补造事实。用户原未提交文件保留，不push。

## Fabric 持久核查任务与统一任务记录 — 2026-11-17

- Fabric **0.8.0**；现有CMDB/Topology/Flows契约不变。新增真实项目子路由 `/fabric/tasks`，Sidebar第六入口“任务记录”，按类型筛选/游标分页/详情恢复，统一现有发现、ZTP、配置变更/执行/回采、历史规划导入和新增核查任务。原业务按钮和原执行/日志入口保留，不复制Flows原始日志。
- 网络规划生成、devices专属工程核查、配置差异预览改用 `POST /fabric/background-tasks`202；typed请求、固定输入、发起者/项目/部署及结果持久保存，GET精确任务恢复。进度留在发起操作处，切页/刷新不丢结果；确认方案和设备启动仍需原有显式操作。
- 复用原 `kickoff/jobs.Worker`，仅增加注册的fabric计算handler及原子EnqueueTx/状态读取边界，不新建引擎。goose70新增Fabric后台任务记录和两个范围索引/队列kind约束；原Kickoff handler、CMDB事实和冻结Topology不变。服务重启由原租约恢复，运行中断需等租约过期；配置预览以同任务稳定ID恢复已提交ChangeSet，不重复生成。原同步端点保持兼容，同后台共用类型化领域方法。
- 契约唯一正文 `contracts/openapi/fabric.yaml`0.8.0、`contracts/FABRIC-API-BASELINE.md`末节；代码 `background_tasks.go`、`background.ts`、`TaskRecords.tsx`；新旧任务来源分页后才做本页计数，不全量下载目标/结果。
- 验证/截图见 `docs/qa/fabric-tasks/`。独立空库至70、受影响真实HTTP/DB集成已覆盖提交结束后执行、幂等、结果留存、Plan不自动保存、跨项目404及多源分页/筛选；Go/TS生成及构建/lint通过后收口。真实浏览器覆盖任务入口、切页/刷新、规划结果恢复、配置预览精确结果跳转；不启动设备执行。原有IPAM/NOS/生产SLO边界不因任务化而改变。用户原未提交工作保留，不push。

## Fabric 网络规划：设备范围 → 方案候选 → 确认版本 → 精确配置预览 — 2026-11-17

- 当前 Fabric **0.7.0**；CMDB1.7.0/Topology1.7.0/Flows2.3.0不变。本节取代上一增量“网络规划只读核查”的页面边界；Device专属AI核查、既有配置/执行/交付不重建。
- `/fabric/plan`按实施设备已选稳定CI生成；选择按账号/项目/部署隔离保留，无勾选时恢复已确认范围。只选择实际需配置的baseline/port/routing/roce域，继承固定输入、角色和型号；按真实型号/角色分组，唯一已发布方案自动关联，多方案供用户选择，无适用方案可先保存待补。不重新导设备/Plane/Role、猜IP/ASN/Peer或调用设备。
- 新 `POST /fabric/plan/generate`返回未保存候选；既有PUT确认写原不可变Plan Revision的类型化implementation，旧调用省略时保留原值。新精确GET配置Profile Revision支撑配置准备；路由传plan_group/profile/revision及plan_revision，组内完整资产传入原ChangeSet预览，不因同Profile多组串范围，不fallback latest。
- 规划AI是新领域Skill `fabric/skill/NETWORK-PLAN-SKILL.md`，复用fabric.planning Gateway/批准知识/用量/权限；上下文自动带固定工程输入、覆盖、真实兼容Profile参数。显式生成才调用，短建议按组展示，不覆盖用户选择；不可用仍保留确定性候选。Device工程建议仍只属于devices页。
- 已修配置准备使用继承连接地址却仍禁用预览的问题；前端与后端按相同解析参数执行。配置版本差异按CI签名关联此规划，不波及无关设备。无CMDB事实/Topology修改、无迁移、无设备下发。
- 验证：Go/TS实际生成；受影响Go/TS/ESLint/Vite通过；独立真实PostgreSQL至goose69、原Fabric集成及新增固定版本/候选不落库/CAS/无效AI退回/64成员不截断通过。真实Provider+1440/1920浏览器8台QA设备→3组→确认r2→刷新→精确2台配置Profile r1→实际ChangeSet preview通过；未启动设备任务。截图/回执 `docs/qa/fabric-network-plan/`。代码入口 `NetworkPlan.tsx`、`network_plan{,_ai}.go`；唯一契约正文 `contracts/FABRIC-API-BASELINE.md`末节及原OpenAPI0.7.0。
- 保留边界：现有Cumulus已发布Profile才可选，不伪造其他NOS支持；正式IPAM发布及原输入投影缺项未扩大开发。无适用配置只提示具体组，不设项目总门禁；没有真机/万级SLO结论。用户原未提交文件保留，不push。

## Fabric 实施设备：继承输入、缺项核查与专用 Skill — 2026-11-17

- 用户已重新授权并明确纠正方向，取代本轮早期暂停/重复编制方案：实施设备首页收集当前已接受 Kickoff Release/固定 CMDB Revision 中的网络设备，展示已有型号/角色/位置、端口/端接覆盖和操作相关缺项。服务器不混入列表；不凭名称猜角色/平面，不重新导入资产。原“网络规划”子路由改为继承输入只读核查，重复 Plane/Role 导入编辑入口已移除；原后端 intent/配置兼容性保留。
- **当前 Fabric0.6.0；其他契约版本不变。** 正文唯一入口 `contracts/FABRIC-API-BASELINE.md` 末节及 `contracts/openapi/fabric.yaml`。新 devices 读组合和 preparation 导出/导入预览/批量更新均有实际页面消费者与生成客户端。CMDB 只增加其所有者内部读投影，不改冻结核心模型/Topology。goose69仅 Fabric 执行连接参数，原CI/事实/IPAM不改。
- Excel仅补连接地址、SSH用户、端口；源信息和固定输入/CAS元数据只读，空白保留、无修改跳过、预览后确认，按200项管道批量事务保存；并发冲突不覆盖。复用现有扫描/解析器、审计与项目权限；成功执行记录/已确认源参数可复用，发现与配置准备自动带入。密钥仍沿 Flows Secret，不新建Secret Manager。
- **AI仅 devices 页专属**：入口只打开抽屉，显示当前项目范围/版本；抽屉内“确认核查”才调用，进度/结果/重新核查留在同一抽屉。新领域Skill定义 `services/api/internal/fabric/skill/PREPARATION-SKILL.md`，Go runner组织固定输入、型号规格、分组缺项和批准知识；复用 `fabric.planning` AI Gateway 路由/权限/策略/用量，不添加通用Agent或聊天入口。输出限制与组/证据校验在原契约和Go中固定。建议不修改数据、不发布、不执行。
- 验证：独立PostgreSQL迁移至69，受影响真实HTTP/DB集成覆盖网络设备范围、固定上下文、Excel编辑/预览/保存、CAS和CMDB资产版本不变；Skill定向测试覆盖条件缺项、完整分组、非法引用/冗长输出。真实浏览器1440/1920的编辑/Excel/路由及抽屉确认通过，实际配置Provider成功核查8台QA网络设备，3组/3条建议；无设备任务启动。证据 `docs/qa/fabric-preparation/`。前端构建/ESLint/TS及Go受影响包通过，Go/TS客户端实际生成；既有Flows构建警告保留。
- 明确边界：IPAM正式计划提交/发布及其余 CMDB Fabric 分区仍是原上游缺项，未用连接地址冒充IP计划，也未伪造平面/ASN/BGP事实。缺项按具体操作说明，不新增项目总就绪门禁。没有扩展到运维、真机UAT或宣称万级SLO。先读本节及原契约末节，不恢复早期重复规划UI。

## Fabric Sidebar 子路由整改 — 2026-11-17

- 按用户确认改为五个Sidebar子入口：`/projects/:projectId/fabric/devices|ztp|plan|configuration|architecture`。默认devices，删除内容区四个主Tab，沿既有AppShell/Sidebar Collapsible与折叠菜单、Lucide图标和中英标签；编辑权限、业务功能/API保持。共用Fabric父工作区保留设备勾选与未保存Plan草稿，子路由切换不重建项目会话。
- 旧`/fabric?tab=...`以replace迁移，保留任务/changeset/批次与Deployment参数；“将所选设备加入平面”等内部入口转向真实子路由。Architecture为复用入口，带固定规划Revision、项目/部署和站内return_to进入原Topology；原正式交付的实际快照入口保留，不修改图形/事实/契约。
- 依据原Fabric任务书§4.1/4.3–4.6、全局Design System§5/§6及Component Stack路由/共享组件；本轮只改前端路由/菜单，未改后端、API/schema或迁移，未生成契约、未执行设备任务或AI。ESLint/TS/Vite通过（原Flows构建提示保留）。真实1440/1920浏览器验证五个菜单、默认/旧链接、详情参数、刷新、选中与草稿保留、Topology固定版本/返回、折叠菜单、中英；无页面/API错误和业务写请求。
- 截图/回执：`docs/qa/fabric-sidebar/`。5174已生效；临时验证session已清理，原用户未提交改动保留。

## Fabric 首族配置、实际版本交付与 Docker 闭环 — 2026-11-16

实现提交：`e9e8ef1`；ZTP前序：`96204d5`。原任务书末尾已增加实际交付/条件验收映射，旧阶段“下一步”不覆盖当前记录。

- **当前入口**：`contracts/FABRIC-API-BASELINE.md` 最后“Configuration, qualified delivery and Docker acceptance”及本节；旧F0–F5“下一步/未实现”是历史，不得据此重做。当前 **Fabric0.5.0 / CMDB1.7.0 / Topology1.7.0 / Flows2.3.0**，Kickoff1.11.0不变。用户授权持续完成主体；AI不作卡点，没有重写其他模块或更改冻结Planning的视觉。
- 已实施：不可变Baseline/Port/Routing/RoCE Profile与发布；原CI/实际Port身份展开、当前/目标/差异；真正原生Kestra Loop+SSH配置/只读回采；低风险一次确认，高风险独立审批；逐设备实际比较和正式CMDB类型化写回；后台持续对账/同Execution结果重接收，不重发设备命令。已相符目标不下发变更。首族为Cumulus NVUE5.16；RoCE应用官方ASIC预置并读取真实PFC/ECN/映射/Buffer，不冒充任意ASIC调参或端到端无损性能。
- 当前方案/固定输入变化只对关联CI显示版本差异提示；忽略名称等非工程变动，不废弃完成历史、不追加执行门禁。读取按目标批量签名，未变化方案不反复反序列化整份Plan。Routing表单已支持BFD Profile/检测倍数/收发间隔，沿原类型化API。
- 首次发现支持混合工程上下文：不适用设备标明unsupported，不索取无意义管理地址、不连带阻断有效网络设备。发现任务和配置工件由界面固定当前Plan版本。
- 正式完成：显式所选目标及适用已核查配置→Fabric不可变完成记录→同一CMDB读侧network_complete→新固定实际快照/合格交付。完整目标仅按明确配置和实际事实检查，不要求每台执行全部域；局部失败不影响正确目标。CMDB Root生命周期/Planning不改。回采/投影/快照恢复独立于设备执行；历史Planning和旧实际版本不改。
- Topology兼容增量：`fabric_delivery_id + stage=network_implementation + cmdb_revision_id`精确同项目交付，部分目标只报partial；统一三周期切换可返回原Planning。现有固定Revision engineering扩展七个network_*类型化分区，实际配置/观测按需分页，无另一事实API。规划落位只作明确Planning参照；LLDP不造Cable，零实际Cable不伪造束线；Provision仍未交付。本次不重新绘制五视图。
- 数据库65–68：配置工件/类型化时态事实、源策略增量、不可变network成员引用和Fabric交付；真实空库goose至68、独立DB应用/权限/幂等/事实历史/合格交付测试通过。OpenAPI按原工具生成Go/TS与嵌入Schema，未手改DTO；权限/Scope声明已对齐运行时。Go受影响模块/服务构建、TS/ESLint/Vite、契约layout/lint/漂移检查通过；124个既存/Schema lint warnings非错误，原Flows构建包体/动态导入提示保留。
- **真实验收**：明确QA项目`6273789a-1f92-48db-9b45-10402741c46a`（Fabric Stateful Acceptance a747fb71），8个独立持久状态Docker交换机，真实DHCP239→固定文件→脚本→回调→原CI；8台Baseline/Port、6台适用Routing/BFD/RoCE，经真实Flows执行/回采/领域落库；显式完成8台及固定实际消费。4类真实原生故障单目标隔离；结果适配修复后重接收同Execution，不重复命令。16条精确LLDP观测及一个down端口，旧实际快照仍0邻接。1440/1920浏览器配置/详情/实际事实、刷新、Planning返回通过。证据`docs/qa/fabric-completion/`、ZTP早期证据`docs/qa/fabric-ztp/`；样例不是硬件/生产SLO。
- **真实边界**：现有验收目标已运行支持的Cumulus，未实现/宣称ONIE镜像安装或NOS升级适配；需要该初态的项目必须提供目标/镜像条件后开发适配。IP依赖Network Release仍依赖Kickoff/IPAM正式发布能力，设备版不强加IP门禁。MLAG/任意ASIC自定义调参及逻辑转发图能力没有被Docker冒充支持。真机管理地址/型号/NOS/安全凭据引用未提供，Cumulus ZTP/ASIC/现场物理UAT待实机；不能将本节说成全厂商/所有条件任务书100%。后续仅处理这些明确条件依赖或用户新任务，不回头重复审查/重画冻结Topology。
- QA工程事实与执行记录保留；临时验证session/SSH材料/独立测试库及Docker设备已清理（设备卷保留），Kestra已恢复原配置且真实工作台API可读，后端readyz=200。用户原有未提交改动保留，不push。运行基线为keel-v2-dev-backend/5174；不使用其他项目容器。

# Keel 当前交接

## Fabric 持续实施：固定文件 ZTP 闭环 — 2026-11-16

- 用户已扩展授权持续到原任务书完成；本节为可独立验收的中间里程碑，不能据旧“下一边界”停止F6–F9。Fabric HTTP0.3.0，原CMDB/Flows/Topology版本保持；当前仍不宣称整个Fabric完成。
- 原任务书§7的Cumulus ZTP：固定Flows文件/Profile Revision、原CI/管理MAC/可选SN、短期设备凭据、Option239清单、现场发布确认、实际下载/执行回调/时间线及原CI事实关联完成。只保存凭据Hash与随机派生nonce，脚本字节留Flows；设备URL使用明确可达地址。下载失败、身份冲突、非零退出、回调回放均为目标级状态；已确认回调后台回写恢复不重跑设备脚本、不依赖下载凭据继续有效。
- 复用原业务reconciler、权限、审计、CMDB owning command；ZTP有自己的真实来源，不伪造KeelExecution。型号/几何/完整Blueprint/AI不是接入条件；实施进度只到网络实施中。原Planning快照与Topology冻结画面未改。
- goose64：Fabric自有不可变Profile/事件和批次/目标，原进度记录增加可选ZTP来源。空库迁移/独立真实DB handler验证、实际Flows固定文件+UDP DHCP DISCOVER/REQUEST/ACK239+Docker设备执行改变状态+CMDB回写通过。1440/1920浏览器固定文件选择/URL刷新/时间线通过，截图及已脱敏协议结果docs/qa/fabric-ztp/。Go受影响包/服务构建、TS/ESLint及契约生成通过；无AI调用。本里程碑不是交换机真机UAT，也未宣称8目标全链路通过。
- 后续继续：首族Baseline/Port/Routing/RoCE Profile/配置产物/审批/设备级差异、真实执行与回采；必要强类型CMDB事实及实际快照/完成交付；Docker8目标故障场景。ONIE/NOS安装升级按设备初态独立适用，不能拿ZTP成功替代。真机型号/版本/管理地址/凭据引用已询问，未提供不影响其余开发。
- 全部正式操作与恢复/验收边界追加在原contracts/FABRIC-API-BASELINE.md。用户未提交改动保持，不push，不另建引擎/SSH Worker/Secret Manager。

## Fabric 发现／回写／实施工作台闭环 — 2026-11-16

- 用户明确要求Fabric主体优先、AI不作卡点。本轮承接首段并完成首个Cumulus设备族的真实只读发现闭环及必要意图/批量工作台：**Fabric0.2.0 / CMDB1.6.0 / Flows2.2.0兼容增量**；Kickoff1.11.0、Topology1.6.1及其冻结Planning视图不改。原阶段记录保留历史，本节和 `contracts/FABRIC-API-BASELINE.md` 新增段为当前继续入口，不能据旧“尚未发现”重新实施。
- Fabric原Plan增加Group/故障域、Port Intent、稳定引用验证、版本Diff；XLSX/CSV复用原解析/ClamAV/对象存储，映射只写Fabric Intent，不导第二套资产或物理关系。既有客户端省略新增可选段时保留原内容。原CMDB fabric-input增加精确asset_id收窄及游标绑定，端口选择按单设备分页，不取项目首200条充全量。
- 正式注册 `fabric.switch_collect.v1`（input/output `fabric.collection.*.v1`），沿既有Flows Library/Flow保存/项目Binding/AutoJobs/API执行。原生Kestra Loop + SSH Command，固定版本/并发和部署Secret名称；不建SSH Worker/DAG/Secret Manager。输入/输出Schema由fabric.yaml生成并校验实际格式，适配原生Loop对象字符串/输出包装和空字段省略；不改Skill/Kickoff或调用AI。
- 新Fabric任务预览/确认/分页/详情，COPY目标写入，业务结果后台持续对账；固定原Input/Plan/Flow/Binding，稳定幂等键映射KeelExecution，切页/重启可恢复，不重复执行设备。先落各目标端点再解析精确邻接，真实冲突只影响本设备。日志沿原Flows，不复制执行中心；当前已开放实施设备/网络规划两区，未假开放未来ZTP/配置功能。
- **进度语义已落地**：没有接入记录为规划中；成功发现且关联当前项目原CI后自动网络实施中；本轮不产生网络实施完成，更不冒充Acceptance。Fabric为权威；CMDB通过同一只读应用投影供Asset/List/360及驾驶舱实时读，按页批量，不让用户手工同步/改生命周期。未知/失败目标不推进其他资产，已接入者富化失败不撤销接入，后续只读发现不回退已有完成历史。
- CMDB由 owning command物化四类受权观测（identity.external_ref、network.switch_software、network.interface_state、network.adjacency），公开候选接收规则不放开。goose62补齐强类型软件/接口运行状态/邻接时态表及Fabric业务记录，修复原端口排斥约束缺fact_state导致同CI无法保留规划+实际的问题；每层原身份/时态唯一性保留，不覆盖规划、不从型号猜实际、不将LLDP造Cable。缺报MAC/物理Port关联/速率能力保留既有确定值，PostgreSQL统一微秒精度避免时态区间舍入重叠。63仅补精确MAC/alias索引，不扫描全图。
- 实际验证：受影响Go包/服务构建、TS/ESLint/Vite、OpenAPI、生成漂移；全新独立PostgreSQL空库到63，真实handler/DB验证固定范围、回放、稳定端点双事实层、多个接口、时态软件/未知MAC和三处同口径进度。真实Keel→Kestra→SSH在明确Docker命令fixture中成功，双目标部分失败不影响成功目标；不是交换机真机UAT。1440/1920实际浏览器验证任务/URL、CSV扫描存储映射保存、CMDB列表/360/驾驶舱及Flow/批次预览，0页面/API错误。未反复全库/GPU审查，无AI调用。证据 `docs/qa/fabric-implementation/`，样例查询字节/耗时仅该6资产QA项目，不宣称生产SLO。
- 后续解耦纪律：型号/几何/完整Blueprint/AI/未采集能力不是发现准入；关键权限、稳定CI及执行版本保留。装配层只连应用接口，不含Fabric私表查询。端口未筛事实层时按稳定CI取实际优先代表，显式fact_state仍读原层，避免双层记录出现重复UI行或分页遗漏；规划历史不删。
- **下一边界**：原F5–F9的ZTP/NOS部署、配置Profile/Artifact/审批/Port/Routing/RoCE、适用核查/完成判定、合格实际Revision捕获/Topology后续周期及真机UAT仍未交付；已有IPAM/剩余输入分区缺项继续沿原契约记录。本轮不是整个Fabric完成，也未把Intent编辑器说成完整配置编译器。当前正式消费入口/限制在contracts，不另造规范。
- 交付保留原用户全部未提交改动；测试项目、Flow版本/失败痕迹和接入证据保留。临时验证凭据/测试容器与独立数据库收尾清理；不提交密钥、不推送。


## Fabric 首段：固定输入、网络意图与 AI 辅助 — 2026-11-16

- 用户授权启动 Fabric 并接入AI。本次交付 **Fabric HTTP0.1.0的首段闭环**，不是F0–F9完成：正式设备版Network Input Release→CMDB固定分区→项目工作区/回执→初始Plane/Role网络意图→AI辅助。主任务书与F0Repository Map/后续真实依赖已指向 `contracts/FABRIC-API-BASELINE.md`，不另建架构。CMDB1.5.0 / Kickoff1.11.0 / Topology1.6.1 / Flows2.2.0既有wire字段不变，Topology冻结视图未改。
- 新 `fabric.yaml` 五个真实消费操作及Go/TS生成：GET/PUT workspace、GET/PUT plan、POST assistant。原Kickoff扩展fabric场景准备/校验/正式发布/读取/状态/回执，原CMDB注册fabric-input并实现devices/model_revisions/interfaces/ports/connections五分区。按发布设备范围、固定Revision、独立授权和keyset分页读取，计数先于分页、页面后富化、复用生成的Canonical DTO过滤内部列；未实现分区明确422，不fallback latest/Mock。
- goose00061（开发库已应用）：Kickoff网络场景及特定Release依赖完整性；Fabric自有workspace、不可变input_snapshot和plan_revision，旧输入/方案保留。不改CMDB核心表/事实/生命周期、不建第二资产库或CMDB总状态引擎。Plane/Role仅Fabric Intent，当前没有实际发现，不将接收输入、AI或Job成功显示为实施中。沿原项目授权激活预留Fabric权限；前端复用工程上下文权限（不误用全局session权限），账号/其他模块授权不重建。
- AI：独立 `fabric.planning` / `fabric.diagnostics`，初值仅复用已测试启用的Flows主模型，随后可分别改配/取消，原Flows/Kickoff路由未改。沿原AIGateway/Secret/operation用量及Knowledge Service；固定批准Pack、按工程主题一次批量检索/去重，Schema与Go约束CI/知识引用；不执行命令、不写事实/方案、不审批。诊断使用授权同项目/部署的Fabric KeelExecution错误/输出及固定执行引用，原始执行仍归Flows。AI不可用不影响手动工作。
- 前台入口 `/projects/:projectId/fabric`：既有Shell/Sidebar、固定输入选择、分页设备、可保存版本的Plane/Role编制、上下文建议/诊断Sheet、中英及loading/empty/error/conflict/早期输入提示。URL保存tab，跨项目重置局部状态；Topology站内导航只传固定版本引用，不重绘其图形。
- 验证：新OpenAPI lint、Go/TS实际生成与漂移、契约路径检查通过；受影响Fabric/CMDB/Kickoff/Flows/Gateway/Knowledge Go包及服务编译通过。独立空库goose到61，真实HTTP+PostgreSQL测试覆盖发布重放、固定集合/分页/总数、非空2端口/1精确连接、跨游标/项目、方案CAS、AI不写事实；原 `TestTopologySnapshotReleaseLookup` 通过。实际批准Pack批量检索6片段/未知Pack不泄露。前端TS/ESLint/Vite构建通过，构建仅原Flows包体/动态导入提示。没有反复全库/GPU审查。
- 真实浏览器1440×900/1920×1080：输入发布/接收、设备选择、保存/刷新、站内Topology跳转返回及真实已配置Provider一次建议成功；后续样式/英文只读检查无重复AI/业务写入。实际HTTP workspace/plan/network_input及五分区经生成OpenAPI载荷校验通过。证据 `docs/qa/fabric-bootstrap/`；QA项目 `9c8f7d93-6ba7-47c4-836c-7f9d071a5496` 保留6条明确测试Planning设备及方案，不是硬件发现。后端已部署且readyz ready；临时验证session在收尾清理。样例响应时间/字节已记录，未宣称万级生产SLO。
- **继续位置**：F1未实现IP依赖/其余分区，F2仅初始Plane/Role并非完整Blueprint；下一闭环为首个真实只读Flows业务采集→稳定CI绑定→Fabric Producer/规范网络事实自动落库→实施中进度/CMDB读侧。随后按F4–F9完成配置/批次/ZTP/Routing/RoCE、完成判定及固定实际版本交付。不能假称真实业务任务、硬件诊断、实际周期/真机UAT已完成，不把缺项变成额外全项目准入门禁。原用户未提交改动继续保留、不混入阶段提交。


## Fabric 任务书对齐当前 CMDB 与正式契约 — 2026-11-16

- 原地修订用户上传的 `keel-v2-master-spec/Keel-Fabric-Implementation-Taskbook-v2.1.8-complete.md`，保留设备批量实施、规划导入、ZTP/NOS、Port/Routing/RoCE、Docker/真机验收及F0–F9范围；不另建任务书、不启动Fabric开发。
- 对齐CMDB1.5.0 / Kickoff1.11.0 / Topology1.6.1 / Flows2.2.0、正式契约唯一位置contracts及Governance§14.6：Fabric权威接入/实施/完成记录，CMDB可重建只读进度投影；生命周期、事实类型、任务状态、实施进度分开。实际发现并关联原CI才显示网络实施中，不先建设通用CMDB Stage Progress写入域或增加全项目人工门禁。
- 校正Observation真实请求/响应、HTTP200、每批最多200项、逐项结果、ValueState大小写与实际网络字段；明确Interface/Port身份、LLDP邻接和Cable区别、型号Expected与实际发现区别、正式Producer/确定性领域落库要求。正式输入绑定Release/Revision/section，IPAM版本只在Release声明依赖时必需；项目隔离沿原适配器，Deployment可选。
- 将原任务书误当已交付的Network Release、fabric-input运行时路由、网络观测物化、进度投影、真实业务Flow及Topology实际周期列为待实现依赖，并贯穿阶段和验收。F3允许先注册首个真实只读任务完成发现闭环，不等待F4整套工作台，避免循环依赖；真实采集不被进度投影暂不可用阻断。
- 本轮仅任务书/HANDOFF文档修改；依据原文对照及当前OpenAPI机器读取核对枚举、Schema、批量上限、返回码、操作路径和版本，检查Markdown/路径及Git Diff。无业务代码/API/schema、生成文件、数据库、页面或数据变化；纯文档不运行构建、浏览器或全库验证。保留原用户未提交修改。

## Fabric 开工前设备交付进度与承接规则固化 — 2026-11-16

- 用户确认：项目内设备由Fabric成功发现并确定关联原稳定CI后，主进度为“网络实施中”；对应实施及必要核查完成后为“网络实施完成”，没有实施记录则“规划中”。Fabric权威驱动，CMDB只读投影供资产清单/360及驾驶舱复用；不强改资产生命周期/fact_state、不再建立设备总状态写入系统。批量发现只影响明确接入的目标，不推进整个项目；Flow成功/up不等于完成或Acceptance。
- 已固化在原API Governance§14.6、原Kickoff→Fabric消费§11、Fabric产品设计§11。本轮只改设计/消费说明，无HTTP/schema版本、业务代码、数据、迁移或页面变化；这些进度投影目前尚未实现，不能把记录当交付。
- 开工前实际缺口已确认：当前场景发布仅允许topology，Network Input Release尚未实现；fabric-input有OpenAPI/生成Client但没有CMDB路由；Producer公开注册仅manual、bulk观测默认候选，不能当正式网络事实回写闭环。Flows2.2.0底座可复用，当前正式任务仍为Adapter验收任务，非Fabric采集/实施业务。首段集中实现精确输入→正式Fabric Producer→确定结果自动落领域事实→实施进度→新Revision→Topology实际消费，不扩展运维或全项目人工门禁。
- 首次真机验证需明确一个实际目标的厂商/型号/NOS、管理地址、凭据安全引用及允许操作范围，先做只读采集；不是开工前要求全部厂商/设备齐全。文档检查及Git Diff核对；纯文档不重跑构建、API生成、数据库或浏览器。原用户改动保留。


## Topology 统一工程快照切换 — 2026-11-16

- 用户授权在冻结Topology共用顶部增加只读切换入口。新SnapshotSwitcher复用共享Dialog/按钮/Badge，保留原刷新；默认当前场景绑定版本，项目已有快照按时间/资产数/短ID呈现，历史查看标记、返回当前规划、URL刷新及五Sidebar工作区共享来源。不会改场景绑定/发布/资产事实，不开放未来两个无生产者周期，不重绘五视图。
- **当前兼容基线：CMDB1.5.0 / Kickoff1.11.0；Topology HTTP保持1.6.1。** 新GET /cmdb/revisions为授权项目/精确Deployment的分页摘要，采用原CmdbRevisionRef/生成DTO；同精确读取的资产可见性，分页前裁剪、按created_at/ID倒序，cursor绑定主体/权限/范围。只读manifest元数据，无工程全图下载/新资产库/数据库迁移。
- 原Kickoff Release列表增加可选cmdb_revision_id精确筛选，省略保留旧语义。查看快照只匹配自身Release并将其固定到URL；无发布时可Planning绘制；无权限/查询失败标明发布信息未确认，不假称未发布或借用旧Release。CMDB不访问Kickoff私表、不复制发布状态。
- 快照切换清理旧Release及别名、root/network、对象/端口/机柜/线缆、member/bundle、局部组/矩阵窗口、所有cursor及旧return_to，重置Planning；保留搜索/表现偏好，不未经确认继承新版本未知对象。旧请求沿原AbortSignal取消，URL写回Release时再次核对当前Revision。切换与返回均不执行业务写入。
- 权威：Topology五工作区/原topology的稳定ID、范围、URL与版本设计、Rack§1/§5边界、全局Design System/Component Stack、API Governance§14；只读增量记入原消费契约§20、README和API清单。OpenAPI及Go/TS按原链实际生成，未手写重复DTO。
- 验证：新增列表/分页/权限/游标及真实入库→固定版本→发布→精确Release匹配在独立临时PostgreSQL库通过，测试库已删除。定向Go、构建、OpenAPI（原120warnings）、生成漂移、TS/Vite、ESLint及URL清理测试通过。真实test-b300现有1234资产历史快照验证五视图、刷新、返回当前、中英、1440/1920、Dialog Escape/焦点；0pageerror/API错误/业务写请求。后端重启前无queued/running任务，readyz ready；临时浏览器session已清理。截图/回执及限制见docs/qa/topology-snapshots/。
- 已知既存检查失败单独记录：Kickoff契约TestOperationsScopeAndPermissions的kickoffRunReviewTask缺CSRF声明（该操作与HEAD完全一致）；原交互Workbench集成fixture缺已有必填功率/精确型号。本轮未借机修改这些无关业务，复用原真实提交/发布链新增独立TestTopologySnapshotReleaseLookup通过，不能声称旧Workbench全验收通过。用户已有改动保持，旧迁移归档证明不改。


## CMDB 交付状态前端表达收口 — 2026-11-16

- 依据用户批准的交付语义、API Governance§14、CMDB UX§3–5/Asset360收口与全局Design System§7–9/§12–14、Component Stack，仅调整前端展示。沿用原React/shadcn/TanStack/i18next，没有后端、API/schema、生成类型、数据库迁移或工程数据变更。
- 工程事实版本展示为“工程快照”，保留原固定Revision读取、明细、复制链接和保存能力；明确只保存已有数据，不执行入库/发布/验收。当前资产和快照内资产继续区分，技术ID/Hash渐进展示。总览事实分布明确“资产记录类型·按资产计数”，不冒称整个项目发现或实施覆盖率。
- 按用户当前授权，将原UX§4的默认生命周期列降为次要信息：默认隐藏，“更多筛选”可显示；既有全部生命周期过滤保留，按生命周期筛选时自动展示列，URL刷新仍还原筛选。360头部不重复突出planned生命周期，完整值保留在“稳定身份与版本”；快速预览保留有标签的次要生命周期，不删退役等原操作。
- 资产根标签/筛选明确“资产记录类型”，仅描述本记录；组件/位置/端口/连接各自事实保持。新增独立事实标签键“项目规划/型号预期/实际观测/已核验”，修复位置和型号关联资产的observed误显示“来源记录时间”，保留时间键原义。序列号状态不再写整机身份核实；连接unverified明确“无核验结论”，rejected有准确文案，未增加确认/门禁。
- 定向ESLint通过（既有TanStack兼容warning1，0error）、TS检查与Vite生产构建通过（原Flows动态导入/包体提示未作无关重构）。真实test-b300项目浏览器1440×900/1920×1080、中英文、生命周期列开关/筛选/刷新、根记录筛选、预览/Escape、360及已有固定快照/保存表单均通过；无页面/API错误及业务写请求。没有保存新快照、导入、退役或AI调用。临时管理员验证session已删除；未生成实际观测/核验数据，相关标签静态核查，不冒称实际发现验收。
- 截图及回执：docs/qa/cmdb-state-presentation/。开发前端Vite已即时生效；保留用户原有未提交修改。契约基线继续CMDB1.4.1/Topology1.6.1，未重生成契约或改动冻结Topology。


## 交付阶段状态与消费基线收口 — 2026-11-16

- 用户批准按交付目标收敛。唯一共享规则为 `contracts/governance/API-CONTRACT-GOVERNANCE.md` §14，Topology 消费§19、Fabric输入§10及平台工程上下文同步引用。区分生命周期、四种事实来源、核验、身份/型号治理、任务进度、消费者准备度与响应覆盖；不增加字段/总就绪状态。采购→到货→投产不是交付审批链，维护/退役/替换由后续运维管理并保留历史。
- 确认现有 Planning 已允许准备态固定Revision消费，无需先安装/上线/核验；未发现统一生命周期门禁，不虚称删除。真正修复跨层端口误排除：通用/概览共用窄列 captured Port identity CTE，优先请求层、每CI确定一版本；只取当前Revision的planned/observed/verified实例，expected模板不混入。规划Connection引用已发现端口不再误判缺端/排除，端口原事实层与Connection planned保持；Interface逻辑用途仍按原层查询。无新全量图/数据库/资产API。
- 普通Connection/关系、固定Revision engineering及Topology成员统一核验投影：仅canonical事实本身verified时返回verified，其余unverified表示无核验结论，不成为规划门禁。不因为端接完整、型号或Job成功推断核验；没有新增核验写入工作流。查询cursor/member绑定版本已更新，部署前生成的旧引用需重新查询，不能跨新语义复用。
- 当前兼容补丁版本 **CMDB1.4.1 / Topology1.6.1**；OpenAPI字段/枚举/操作不变，说明与Go/TS生成产物同步。Fabric工作区读正式Release+固定CMDB Revision；构建/执行缺项由Fabric本身按设备和操作判断；Provision同样保留模块职责。旧快照不因新资产/型号/Release而失效，只评估相关工件依赖。未来实际视角保留明确规划参考并独立叠加实际事实，当前不放开无生产者的stage，不声称未来模块已交付。
- 验证：OpenAPI lint通过（原120 warning）、契约路径及生成漂移检查、受影响CMDB/契约/Kickoff包、Go服务构建、TS编译通过。独立临时PostgreSQL库迁移到既有60后执行真实HTTP handler+数据库定向集成：跨层端口、Network/Subgraph/Matrix/Connections成员一致，Planning不升格/不要求型号核验，退役后旧Revision内容不变，既有权限/分页/跨范围游标断言通过；8.438秒为整测试含建数据，不是生产SLO。临时库已清理；没有更改开发项目事实或运行AI。纯后端/契约变更，无页面改动/浏览器截图。后端部署前确认无queued/running Kickoff任务；已重启keel-v2-dev-backend，readyz返回ready（数据库/日志/密钥/存储均available）。
- 本次保留已有用户未提交改动和两份未跟踪Topology前端字段资料，不纳入提交。原迁移归档哈希证明保持历史，当前兼容更新单列在contracts/BASELINE-VERIFICATION.json；不重建CMDB、不重绘Topology、不扩展运维功能。



## 交互式开局 AI 知识链整改 — 2026-11-16

- 依据交互式任务书§4/§8与Knowledge Governance，仅改Proposal知识输入/参考适用性及原目录数据。按固定批准Pack、Reference精确官方文档路径与问题主题一次批量检索，优先架构/网络/硬件对应章节；保留源适用范围，避免OS支持表/导航/其他GPU参考混入。对选定Reference关联自己的供应证据，去掉未选参考的旁支引用；模型漏引用时由Go补已有对应来源，局部章节缺项只警告，不加人工/入库门禁。其他资料Skill、优化器、型号规格和主体采用入库不改。
- 原工程目录2026-11-16.1补DGX H200/B200官方IB参考（32系统SU，复用原rail规则），修GB300 URL和GB200/H100来源；Prompt interactive-plan-v5。无HTTP/Schema/数据库迁移，CMDB/Topology冻结契约不动，原手动模式保留。
- 18份官方单页正文经原Admin API扫描、提取、审核、批准，新Pack01a1e325-8cc6-76a7-9634-df276b8f9a64含48来源；从新包排除四份组合/导航噪声导出，保留原HTML/hash和历史版本。离线DOM导出工具保留标题/表格，不执行外部脚本。原清单及publication_history同步。**历史计划/导入不换Pack、不重跑；新计划固定新包。**
- 验证：Go受影响全包/构建、六平台真实检索及引用链、混合参考各自证据检查通过；七组合检索检查约0.13秒非生产SLO。独立QA项目406f9134-13b0-4632-a34a-13897bba698c一次真实AI调用约21.6秒，精确DGX H200＋新包得到H200 IB/独立OOB及有效引用，未生成/采用/写CMDB/发Release；项目草稿保留。后端部署及readyz通过，无前台改动。发布、来源hash、检索与真实模型回执见docs/qa/kickoff-planning-knowledge/；图片/完整架构认证和生产SLO仍非本轮结论，用户原改动保持。

## 智能资料开局 Skill 结构覆盖与知识上下文整改 — 2026-11-16

- 仅资料开局：固定首中末抽样改为原解析批次的坐标/占用列/结构指纹索引及多样样本；索引复用原section metadata，无原始单元格值复制/新解析器/迁移，旧产物按块补索引后缓存。证据一次批量保存，最多512样本跨全段分布并记录超额，非“任意文件100%识别”。
- Understand采用实际来源行列边界，校验Start/End、binding/required/group/naming列与RE2，支持横向并列表；在原最多两次调用中一次带诊断修复并保留有效区域。提取checkpoint记录来源/覆盖/未覆盖行列，未解释原候选与证据保留，不加整文件/型号/人工审核门禁。仅文档Prompt记engineering-document-v6，默认共享90秒（实测两次36.3秒超旧30秒）；其他任务默认超时/显式配置不变，不自动重跑历史导入。
- 仅engineering_plan检索按实际设备/部件＋ports/cabling/rack/power/architecture主题取多片段、命中窗口、去重和16000字符预算，记录主题缺口但不阻断明文。检查3855片段：0 HTML污染，发现51孤立页码/罗马数字；资料检索侧过滤，规范化模型显示控制字符并保留表格/段落，固定来源/Pack/hash/引用和发布知识内容不变。交互式规划及其他Skill检索不变。
- 验证：Kickoff/Skill/规划/解析/Worker/Knowledge/Gateway Go测试与Go服务构建通过（环境依赖测试按原开关跳过）；真实固定Pack检索12片段/15794字符。真实已配置Provider对人工标注混合格式QA文件一次评测、含一次修复：30/30字段、4/4设备、2/2连接、3/3区域，needs_input=0。使用test-b300既有import授权/固定Pack，仅模型用量写入，不运行原导入、不采用/写CMDB/发布。fixture明确非生产事实；非大规模跨文件准确率结论。资料/回执/复测方法见docs/qa/kickoff-skill-quality/。
- 未修改前台、交互式生成、型号匹配、采用入库主体或CMDB/Topology冻结HTTP/数据/消费契约；用户原未提交修改保持。真实跨文件标注集、人工修正量、错误自动接受率及生产SLO仍待后续实际评测，不以边界单测或此次小样本冒称完成。

## NVL72 机柜图缺陷收口 — 2026-11-16

- 仅修复新增NVL72展示分支：显式资产选择优先于残留owner，切换资产时忽略旧端口/分页；页外当前Port精确按需补读并保留高亮，画布余量用真实端口总数。键盘Enter/Space均可操作。
- Connection按当前选中成员定位真实A/B端；柜内已登记连接锚定两端成员，不再把内部成员重复画成柜外对象。剖面使用深度/高度比例，宽剖面为远端端点留出画布空间；未知深度保持示意。缺GPU模板不显示假0，无效负U高度不作为有效Placement。
- 本柜其他登记对象保留独立目录，不能因进入NVL72分支而隐藏；型号/端口/Connection读取失败显示原查询错误且不清空已捕获装配。未修改普通RackCanvas、Gallery、Room、其他四工作区、CMDB/Kickoff服务或HTTP/数据契约。
- 验证：7项定向回归、定向ESLint、TypeScript检查通过；本轮Vite生产构建通过。真实固定Revision项目验证五种画法、37成员/双面74呈现、页外端口、URL刷新、跨柜进入普通机柜及返回、SVG导出，1440×900/1920×1080无pageerror/API错误或业务写入。另以浏览器隔离503/几何响应验证错误态及已知尺寸剖面，明确非项目事实，未改数据库。
- 依据原Rack设计§4.2/4.3/5、消费契约§14.4及全局前端规范；截图/回执见docs/qa/topology-nvl72-fixes/。未获得内部U/工厂端接的项目仍保持组成示意，不将未登记数据算已完成。用户原未提交修改保持。

## Topology NVL72 专用单柜展示 — 2026-11-16

- 用户授权在冻结机柜工作区新增独立NVL72分支。仅根据捕获资产rack_scale_system及精确Model Revision.compute_platform=gb200/gb300识别；QueryRacks中的普通机柜原画布/草稿/Room/Gallery保留，不按名称识别。
- 新增NVL72RackWorkspace / NVL72Scene / rack-scale ViewModel和局部CSS；按显式父ID展示系统→计算托盘/交换托盘/电源架/管理交换机。专用Spatial/Front/Rear/Dual/Section；完整有效Placement才用真实U刻度，缺内部U位显示组成示意，外形/功耗来自锁定型号，Expected GPU与登记GPU分开，不造工厂内部P2P/实际硬件。
- 复用原RackInformation、Connections和项目路由；选择成员、端口、Cable、远端柜均传稳定ID。一个精确根型号请求、当前成员端口/Connection分页按需；没有全项目硬件下载或每成员请求。缩放/模式/对象URL恢复及SVG导出保持。装配示意不写CMDB、不提供虚构U位拖拽；普通机柜草稿不变。
- 依据原rack-visualization§4.2/4.3/5、Rack消费§6/§10/§14.3与全局Design System/Component Stack；新增说明记录原Rack契约§14.4。没有HTTP/API/schema/migration修改，无Kickoff或项目数据写入。
- 验证：范围/稳定父链/未知U位的2项Node测试，TypeScript/Vite构建与定向ESLint；真实项目f133a65d-a5c5-44e2-8de3-388e26b1c0c7的固定Revision c00edcd1-b319-4165-b9de-b76dffb89fb3验证37成员、五投影、端口/真实连接、远端普通机柜跳转、URL刷新恢复与普通画布、中英文、1440/1920桌面及SVG导出。证据docs/qa/topology-nvl72/；不重复AI/入库或全库审查，不宣称已具完整内部U位/P2P数据。


## NVL72 官方资料富化与发布 — 2026-11-16

- 用户授权核查并补型号库。按CMDB Model Governance的精确厂商/配置/证据与不可变发布要求，正常API候选→审核→发布5份配置；没有修改业务代码、API、数据库结构、前台或已有项目绑定。
- **新增可选OEM：Supermicro SRS-GB200-NVL72-M1 / SRS-GB300-NVL72-M1**。官方产品页确认48U、19英寸、W600×D1068×H2236 mm；官方datasheet给出125–135kW / 132–140kW工作范围。maximum_power_w分别135000/140000仅取该厂商已声明工作范围上限，power_condition明确不是瞬时/EDPP峰值，CDU/机房配套另算。132kW电源架容量另记rated profile，不当设备实际负载。18计算托盘/9交换托盘/8电源架是本OEM精确组成；可选DPU/磁盘/CDU不冒充已包含。
- **原3份NVIDIA GB200/GB300 DGX配置发布新Revision**：补18个Expected NVSwitch ASIC、每计算托盘BlueField BMC端口及交换托盘BMC/COMe管理端口与成员归属；登记NVLink5被动铜缆盒/盲插结构、管理用途、8电源架/48PSU、N+N及约120kW功耗口径。内部管理用途仍不自动生成外部采购端接。GB200官方1RU电源架高度保留，未知内部U起点不猜。
- **证据边界**：本轮公开DGX来源仍无可确认的精确外形和保证最大交流输入功耗；OEM数据不套用DGX。NVIDIA Omniverse DSX明确为演示数据，136kW铭牌/142kW AC EDPP/240kW DC EDPP等示例值未填入生产DGX最大功耗。官方文档确认内部结构和部分接口用途，但未给逐连接器完整P2P编号/内部U排布，仍未知；没有建立实际项目GPU或NVLink端接。
- 当前新配置唯一可复用记录：04-cmdb/catalog-seed/nvl72-official-enrichment.json；官方资料URL/内容hash、发布及API读回见docs/qa/cmdb-nvl72-official/。新OEM通过原compute_platform筛选接口可选；旧项目继续锁原Model Revision，重新选择新配置才使用新增数据。
- 校验只做5份published真实读回、OEM尺寸/功率口径、DGX未知值未偷填、NVSwitch数量/成员U未知、平台筛选可见；未重跑AI/规划/入库/浏览器。厂商HTTP原本只读，按既有catalog-seed方式补Supermicro参考身份，型号/Revision全走正式API。来源：NVIDIA DGX GB hardware/network guide、GB200 BCM power-shelf说明，Supermicro官方GB200/GB300 datasheet和产品页。


## 交互式开局 NVL72 独立建模整改 — 2026-11-16

- **当前增量基线：CMDB1.4.0 / Kickoff1.10.0 / Rack消费0.4.0（599字段）；Topology HTTP仍1.6.0，五视图冻结视觉保持。** 下方旧版本是当时交接，不覆盖本节。原归档哈希证明保留为历史，新增兼容能力在contracts/BASELINE-VERIFICATION.json单列。
- 依据当前用户授权、交互式任务书新增NVL72整改节、CMDB Canonical/Model Governance/Database与现有消费契约，以及全局Design System/Component Stack；未重写资料导入Skill/主体流程。
- 工程输入每个计算组单选H100/H200/B200/B300/GB200 NVL72/GB300 NVL72；不同组允许混合。精确published Model Revision驱动类型/平台，型号选择按compute_platform过滤，RA不充当物理设备。切换平台清除不兼容配置；NVL数量以柜/套表达，不显示普通服务器整组同柜/U位约束。
- Go规划用assembly_templates展开系统→计算托盘/交换托盘/电源架/管理TOR；整柜占独立规划柜位，不能放进已有实物机柜，预留贯穿分配/修复/优化与线缆重算。已知电力受可用功率/Feed/N-1约束，根系统功耗不按成员重复计；未知不作0。精确子型号可独立绑定，未知子型号不能复制根系统型号。外部端口归属计算托盘，external_network_purposes缺省/空不产生现场外联；工厂内部NVLink/管理连接不凭空采购。
- 原整方案确认→后台准备/采用/入库继续使用；asset_assembly为Planning依赖分波提交，父ID/模板路径写asset与asset_version，固定Revision捕获。migration00060已在开发库goose执行：强类型模板表、父级FK/索引/同项目服务检查及数据库循环约束。没有将预期组件变成Physical GPU/NVSwitch发现，不替代未来实际安装双时态领域模型。
- Topology仅兼容显式装配归属读取：同Revision/事实层继承Rack范围，Placement优先，内部U位未知保持未知；Global/Network/Matrix纳入Compute Tray，Rack成员目录/Mapping可读父链。Expected GPU只计根模型一次；目录资产数与placement_count分开，未修改冻结布局或增加新事实API。
- 通过正常候选→审核→发布API发布8份精确DGX配置（含GB200/GB300 NVL72及H100/H200/B200/B300平台标签），未覆盖旧发布版本。完整来源/配置保存在04-cmdb/catalog-seed/rack-scale-configurations.json；发布回执见docs/qa/kickoff-rack-scale/catalog-publication.json。NVIDIA DGX参考装配18计算托盘/9交换托盘/8电源架/2管理TOR只用于该精确配置，不硬编码所有NVL72厂商。
- **真实闭环**：首次隔离项目真实调用已配置AI一次；后续复用其审核架构进行确定性最终收口，不反复调用AI。最终项目`f133a65d-a5c5-44e2-8de3-388e26b1c0c7`，Plan `f7f2919c-6a59-40d9-99a7-3f9b108a7328`，Generation `01a1e27a-a105-7950-b4b3-beba581aacb7`，Import `065d0e09-a3ba-4e84-a48d-8804f1d6fa24`，固定Revision `c00edcd1-b319-4165-b9de-b76dffb89fb3`。2套系统、74个内部成员、76条父关系、11台独立交换机，16规划Rack；1630/1630候选全部入库（含288连接）。场景准备后台任务完成，Global/Network/Matrix/Gallery与单柜真实读取成功。两个系统位置各38资产/72 Expected GPU/0伪造Placement；原资料开局test-b300识别工作区只读回归通过。
- 验证：目标Go领域/Skill/契约/HTTP测试、Go构建、TS/Vite构建、定向ESLint（0error，原库兼容warning2）、OpenAPI校验（原warning120）、正式生成链与漂移检查通过。实际DB循环写入验证事务回滚。1440/1920浏览器验证GB200↔B300平台/型号筛选、清除旧选择、装配目录、路由刷新、场景入口及导出父列，无pageerror；截图/载荷/查询时间在docs/qa/kickoff-rack-scale。查询时间仅此代表性样例，不宣称万级SLO。
- **保留真实资料缺项**：精确系统最大功耗与柜体外形、内部U起点、工厂NVLink逐端关系、管理TOR精确端口/外部汇聚边界尚无完整可用模板；当前外部交换机管理能力、故障域及部分线缆/模块适配也有目录缺项。已明确组成与端接照常入库；不猜generic52U、近似120kW最大值、内部U顺序或线缆SKU。不将此称为NVLink实际互联/精确电力/全线缆采购已完成，缺项沿原消费§18、Rack§14.3和任务书记录。
- 原用户未提交修改保留（A01a1e27a-a105-7950-b4b3-beba581aacb7TS、ports/contracts.go及设计包等），不混入本功能提交；无push。当前部署仍为keel-v2-dev开发容器。


## 登录页工程船体骨架 — 2026-11-16

- 按用户授权改为明确横截船尾、上扬船首、底部龙骨与U形横向肋架，补充淡纵向结构线，保留蓝色线描及现有登录版式。主梁/肋架/船舷按12秒周期依序描亮，完成后流光掠过并静息；reduced-motion禁用全部新增动画。
- 依据本次用户确认方向及全局Design System，仅修改KeelStructure.tsx/login-art.css；无API/schema/认证逻辑修改。定向ESLint通过；真实浏览器1440/1920/390宽度无横向溢出和pageerror，全部动画的减少动态效果检查通过。截图docs/qa/login-brand/hull-*.png；未重复全量构建。


## 契约统一归档与真实开发基线 — 2026-11-16

- 用户授权统一归档，唯一入口`contracts/README.md`。22个原spec契约正文迁入contracts；保留原章节/版本/历史状态，旧Markdown为指引，旧机器路径为引用或链接。`contracts/RELOCATION-MAP.json`记录原路径与原内容哈希；不增加第二份工程事实或DTO。
- CMDB仍用原cmdb.yaml域入口，唯一事实正文现为contracts/openapi/cmdb-facts.yaml；平台、Topology、Kickoff的正式引用不再依赖spec。迁移前后平台/CMDB/Kickoff解析后契约完全相等，生成Go/TS与原嵌入Schema漂移检查沿当前环境执行；不因整理路径修改API版本或业务能力。
- 当前正式版本：CMDB1.3.0、Kickoff1.9.0、Topology1.6.0、Rack消费0.3.0/585字段、Flows2.2.0。消费契约在contracts/consumption，治理在governance，Schema在schemas，原设计型API/存储/审计契约在design、数据库约束/starter在data。未实施候选/未来生产者不声明已交付。
- AGENTS及文档权威索引已同步。新增目录/引用校验进入现有CI；实际验证、运行环境只读状态与局限记录contracts/BASELINE-VERIFICATION.json。没有改业务代码、数据库、项目数据或页面，不重跑AI/导入/浏览器。
- 原用户未提交修改保留；其中API库存清单的原工作区修改随文件保留到contracts/governance/ACTIVE-MODULE-API-INVENTORY.md，未混入本次整理提交。其他原未提交文件保持。


## 登录页龙骨动画细化 — 2026-11-16

- 沿用户已确认的登录视觉和全局Design System，减淡船舷/肋骨静态线条，突出主龙骨与柔和流光；11根肋骨按船尾到船首每0.4秒依次描亮，8秒一轮并保留静息。移除引线与重复图注，仅保留一条短品牌标识。减少动态效果继续支持。
- 修改KeelStructure.tsx/login-art.css，无认证/API/schema变动。定向ESLint通过；真实浏览器1440/1920/390宽度无横向溢出及pageerror，reduced-motion通过；动画定格截图docs/qa/login-brand/refined-*.png。本轮未重复全量构建。


## 登录页比例与统一字体 — 2026-11-16

- 按用户要求将左右比例调整为约60/40，表单最大宽度400→360px，龙骨画布265→300–400px；压缩品牌区上下留白。所有注释/阶段编号继承全局Inter/Noto Sans SC字体，不再混用monospace；继续遵守全局Design System及原登录行为规范。
- 真实浏览器1440×900/1920×1080/1280×800/390×844检查无横向溢出，1440/1920页面适配整屏；主要标题、图注及表单标题计算字体一致。截图docs/qa/login-brand/compact-*.png。仅Login.tsx/login-art.css展示变化，无API/schema/migration变更。


## Room 3D 固定版本规划空间消费 — 2026-11-16

- 用户授权冻结后兼容扩展：Topology OpenAPI **1.6.0**、Rack消费契约**0.3.0**；只补原RackSummary可选spatial，不变更CMDB核心、数据库或Kickoff流程。冻结基线a8fe18c其他五视图语义/视觉保持，当前Room空间能力以此记录及共享契约§14.2为准。
- 原因：CMDB已保留审核规划坐标，但原摘要丢弃，Room恒用示意网格。现从固定Revision捕获asset_version提取已定义kickoff_room_layout及锁定geometry_model尺寸，当前机柜页一次批量富化，无逐柜/端口/线缆请求。Go/TS契约重新生成。
- Room按登记XY、朝向、米制型号外形绘制，规划房间尺寸一致时画边界；同名不同layout_id分开选择。planned明确规划布局，非实测。缺坐标进示意布局；缺外形标注示意外形；未知朝向不伪画面向条带。原分页、稳定Rack选择、进入单柜、俯视/透视保留。
- 原共享消费契约§14.2、Rack契约§11/12/G04/14.2及字段字典记录14个新增投影字段（共585字段行）。测绘精度/来源、其他坐标生产者及原0U/full_depth等缺项保持，不新增门禁。
- 验证：目标Go测试与服务构建、TS/Vite构建、定向ESLint、OpenAPI校验通过。真实固定Revision读取空间字段；1440×900/1920×1080规划/俯视、布局切换/刷新/稳定Rack进入单柜、无坐标项目示意回退实际浏览器验收。截图与脱敏读结果在docs/qa/topology-room-spatial/；没有重新导入/执行AI或修改项目业务数据，不宣称万级SLO。


## 登录页品牌动效与文案 — 2026-11-16

- 按用户指定的 enzoOvOyu/keel main/web 登录参考，适配 KeelStructure 船体/龙骨 SVG、肋骨分段描线与主梁流光；独立 login-art 样式限定登录品牌区，使用现有 sidebar/primary 蓝色系列 tokens。保留来源注释，未引入依赖。
- Slogan 为 Knowledge-led Execution, Enforcement & Lifecycle；中英文说明围绕 GPU 数据中心知识引导规划、设计实施、工程事实与全生命周期；补充规划/实施/核验/演进展示。登录 API、表单校验、SSO 和会话流程沿用现状。
- 权威：用户本次样式覆盖要求、全局 KEEL-GLOBAL-DESIGN-SYSTEM/COMPONENT-STACK-AND-REUSE、Login/Admin 登录行为规范。浏览器实际检查 1440/1920/390 宽度无横向溢出、无 pageerror；英文、Tab 焦点、密码显隐及 reduced-motion 通过。截图 docs/qa/login-brand/。TypeScript/Vite 构建及定向 ESLint 通过（构建既有分包体积/混合导入提示）；无 API/schema/migration 修改。


## 智能资料开局导航与场景菜单样式对齐 — 2026-11-16

- 用户范围仅两处前台：资料开局顶部沿原“资料开局概览/资料导入/识别工作区/场景准备”入口改为与交互式一致的编号圆点、箭头、选中/hover/focus样式，任务链接保持最右侧及原路由；没有改候选、采用、入库或任务记录功能。
- 资料场景页复用同款左侧Topology/Fabric/Provision分类卡片＋右侧详情的展示组件，保持source_import导航和识别入口。原Topology准备组件继续使用相同API/业务逻辑；旧/topology场景书签恢复到分类菜单，保留查询参数。Fabric/Provision开放状态不变。交互式组件默认输出保持，两个模式仅共用展示组成，不混用入口或领域流程。
- 主要修改Layout、Scenarios、展示组件的sourceImport参数及原场景路由入口；没有后端、API、数据契约、数据库或其他业务页面修改。按全局Design System/Component Stack及原Kickoff UX规范实施。
- TS/Vite、定向ESLint通过；真实浏览器1440×900/1920×1080只读检查原入口名称/路径、活动步骤、左右布局、分类刷新、识别/任务入口、旧书签及交互式第四步，无pageerror/API写请求。证据docs/qa/kickoff-source-navigation/。

## 交互式开局场景准备第四步 — 2026-11-16

- 最新用户要求覆盖前序三步入口安排：工程输入→规划生成→集中核查→场景准备，任务记录仍在步骤栏最右侧、同页展开。场景准备为左侧Topology/Fabric/Provision三个分类卡片、右侧详细工作台；Topology嵌入原准备组件，隐藏重复Shell/导航，其他两类保留真实后续开放状态。
- URL使用原项目交互式路由的step=scenarios及scenario参数，保留plan/generation/deployment；分类刷新恢复、键盘切换、进入/返回任务记录均保持上下文。入库完成入口、准备任务返回入口及旧场景URL均回到第四步，资料开局入口不变。
- 仅前端展示/导航与原准备组件的embedded参数，无后端/API/契约/数据库变化，无资料写入。依据全局Design System/Component Stack、原任务书§6/§7.3及本次用户覆盖要求。
- TS/Vite通过，定向ESLint0error/原TanStack warning1；真实浏览器1440×900、1920×1080验证四步、左右布局、分类/刷新/任务返回、中英及旧链接，无pageerror/API写请求。截图与记录docs/qa/kickoff-scenarios-step4/。

## 交互式开局集中核查与确认入库最终前台 — 2026-11-15

- 按用户最新确认重做集中核查：机房与落位合并只读XYFlow画布，选柜后按需读取本柜U位/设备/电力；设备需求改设备汇总；端接按真实设备组/网络分组→准确成员分页/搜索；线缆采购改线缆规划，线缆与模块独立字段。方案展示SKU/长度取舍，常驻摘要移除，缺项说明原因和动作；未知功耗/几何不伪造，both不推导full_depth。
- 前台只有导出核对后“确认方案并入库”，不再套用识别模式候选/采用UI。通过原select的confirm_commit显式批准整份方案，原后台准备→冻结→Commit持久化连续执行；离页不终止。只读分组投影不进入候选或CMDB；源资料工作流保持。旧局部选择在尚未写入时取消后按整份方案准备；失败重试沿原权限/快照/幂等能力，不增门禁。
- **任务记录最终为本页内面板**：步骤卡片最右侧按钮，URL panel=tasks；记录规划生成、方案入库与场景准备，默认展开最新生成，其他按需展开，无识别任务混入。旧/kickoff/tasks、/interactive/tasks在交互模式只重定向本页面板，不恢复独立任务页面。source_import模式原资料任务页保持可用。
- **交互式场景前台独立**：/projects/:projectId/kickoff/interactive/scenarios及/topology，不与资料开局共用入口链接。三个消费区保持实际开放状态，Fabric/Provision没有因复制前台而变成已实现。复用原补录业务组件和项目API，传独立导航；返回集中核查/同页任务时保留plan/generation，旧共享场景书签按模式转其独立入口。
- Kickoff OpenAPI1.9.0：原select新增可选confirm_commit，records新增rack/q/plane精确过滤和connection_group只读汇总/成员group引用；实际生成Go/TS。无CMDB/Topology冻结契约、数据库、Skill或求解算法修改。主要文件PlanningReview/PlanningPlacementCanvas/PlanningHistory/InteractiveScenarios、Interactive/Layout及原准备页导航参数；后端planning_confirmation/planning_record_groups及原编排扩展。
- 真实QA项目1670941a-ce6e-49f2-81a6-5aa4a77fe177，Plan041ce036-c550-4286-8b17-1847847eecdc，Generation01a1dfeb-d99e-7127-b77b-5f3649963846。浏览器导出并确认后离开核查，后台700/700确认与入库，Import完成；分组计数/成员、选柜/恢复、服务端搜索、完成态、中英、同页任务和独立场景路由实际验收。source_import项目test-b300资料任务页只读回归通过。截图/记录docs/qa/kickoff-review/。
- Go包测试/服务构建、TS/Vite通过；定向ESLint0error/原TanStack兼容warning1，定向OpenAPI lint通过/既有warning14。未重跑AI或全库一致性/生产SLO。原用户未提交修改保持，正式项目无业务写入；本次QA项目保留。

## 交互式规划生成 → 确认 → CMDB 入库后端收口 — 2026-11-15

- 当前用户范围仅后端；前端留待后续统一优化。依据原交互式任务书§0.3–§0.6/§7–§9、现有CMDB写入契约及冻结Topology消费§12–§17整改，未改CMDB/Topology核心模型、HTTP契约、数据库或前端。模板、映射、求解过程仍留Kickoff。
- planning-2026-11-15.6生成独立规划Interface并绑定精确Port ID，按设备→Port→Interface→关系提交。复用原授权批量关系查询，修复仅传OwnerID但未传可查询端口引用导致Interface找不到Port的问题。同批依赖可在原提交编排中重解，不新增人工门禁。显式双端字段支持名称中有斜线的设备；既有候选身份映射回稳定ID。
- 规范网络用途为roce/ethernet/infiniband/oob/storage等，不拼任意组名；组声明独立保留，OOB最终角色为oob-switch。Cable正式写入所选SKU标称长度/介质/连接器及适用目录速率，SKU优化整体更新属性；路径测算、余量、策略不写Cable事实。原生笼口的选中模块Revision保留为Expected配置声明，不虚构Physical Components。仅线缆重算同步更新接口/模块配置并去掉旧选型。
- 已知机柜空间/容量/供电声明在原工程来源资料中保留；不能当成已实现的正式Feed/电力连接/实测Room坐标。正式Fabric Membership、类型化模块实现映射及原Room/电力专用投影缺项沿冻结契约，不绕过、不扩展。本任务书末节记录SUPPORTED/DRAFT_ONLY/CONTRACT_GAP映射。
- Kickoff原OpenAPI1.8.0仅增PlanningRecord.kind=interface，现有操作不变；Go/TS生成产物同步，无手写DTO。生成/接口绑定/同批依赖及长度断言的Go测试通过，服务构建通过；定向OpenAPI lint通过（原14条warning）、TS契约编译通过。
- 新建隔离QA项目4593bf2a-8cd5-4815-86a7-b73527b01820，最终Plan b64b4884-c25c-4acb-8ee5-616382071995，Generation 01a1dfcf-7c04-73d4-9463-9f70456b529d，Import09b7b0b3-9136-44ba-8ca9-e8f1e276dcef：700/700入库，11设备/柜、9落位、272 Port、272同Owner精确关联Interface、136连接/目录线缆。固定Revision1f0c9ee8-da7b-433b-8030-d0e4316c22eb下原Topology真实接口读取成功，RoCE128/OOB8；所有线缆的标称长度和绑定Revision与选中SKU一致。记录docs/qa/kickoff-planning-backend/，含历史排错痕迹的QA项目保留；正式业务项目未改。本轮不重跑AI、不宣称正式Release或生产SLO验收、不做浏览器/前端优化。

## 型号库光模块资料与双端匹配整改 — 2026-11-15

- 当前光模块基线取代下方“设备散热要求缺失/全2048个FLT”的旧结论。沿CMDB现有受控扩展注册catalog Schema1.2.0：精确父端口路径对应模块壳型、光纤等级/分级距离、保守规划距离上限；原HTTP/OpenAPI/生成客户端、核心模型和数据库无变化。权威字段语义见04-cmdb/07-model-catalog-governance.md末节。
- 正式API发布9个补齐配置：B300、SN5610及NM-T/NM-FLT、MFM1T02A-LR/-LR-F、MMS1V00-WM、MMA1B00-C100D、MMS1X00-NS400。B300计算端口平顶、SN5610 OSFP鳍片顶，补光口、单/多模、标准、芯数、极性/距离条件；旧已接受Revision和绑定不改。7个光模块种子同步。发布时纠正了误用修订列表首项的脚本错误，以精确接受基线逐项对比保留原能力；仅本任务10个错误试发布版本已停用，历史保留。
- planning-2026-11-15.5按两端精确设备Revision/父端口能力分别选模块，缓存不再跨设备套用平顶组合，先选适配组合再按纤缆SKU去重。核对光口标准、纤芯和极性，区分LC与历史LC-LC描述，APC/UPC不合并；物理笼口去重不变。A/B模块Revision及条件进入既有规划engineering元数据，不创建Physical Components或实际安装事实。前端按真实status展示匹配结果，不再把所有模块硬显示成规格建议。
- NS400官方500m/100m矛盾保留，以有来源的100m planning cap支持计算；不声称补出了通用最大值。MMA1B00按OM3/OM4的70/100m处理；资格资料的软件/设备适用域保留，不提升为任意项目已认证。未知条件只标建议，不新增整批门禁。
- 同一隔离QA项目31efe9d5-b3ab-4b84-8dfa-5072221708a0，明确重选新设备配置，以现有手动方案接口复用先前成功AI的双平面/OOB选择，最终Generation01a1df66-2da9-7d0c-8460-ab2088ec2bce：92/92落位、4272端口、2136唯一连接、全部线缆覆盖长度；4096光学端点逐端符合精确设备配置，BOM为512个FLT＋1536个NM-T。生成未写CMDB。不是现场验收或生产SLO声明。
- 规划/Skill测试及Go编译、前端构建通过；Lint0error/原TanStack warning1；两档桌面真实浏览器无错误/失败API。证据/截图见docs/qa/kickoff-planning-generation/README.md的“当前结论”。没有改其他模块业务，也不自动替换用户项目的固定Revision。

## 交互式规划生成闭环 — 2026-11-15

- 按交互式开局任务书§4–§8优化生成，不改资料导入、原采用/入库/Release及冻结CMDB/Topology。精确型号批量读取一次；AI用已发布官方Knowledge Pack提出架构/已有模式候选，Go确定数量、角色、空间/功率、端接、路径和SKU。新增唯一兼容模式补齐、双平面上联、按位置绑定交换机、组柜批量安置及小设备迁移修复连续U碎片；型号数核算使用同一模式，不再误加采购。planning-2026-11-15.4。
- 路径范围＋可配置安装余量（service_slack_m默认1m）→兼容目录规格≥上限；无源光纤与电气接口/光模块分开匹配，模块按物理父笼口计数，SKU合并保留兼容组合。不猜线缆价格/实际走线/已安装状态。最大功耗缺失保留真实提示，默认30%功率预留保持。
- 原Kickoff OpenAPI1.7.0仅增量group_port_modes，Go/TS/Schema已生成。交互式AI架构任务使用任务Profile超时，修复Provider30秒覆盖120秒导致实际模型请求中断；其他任务保持原行为。真实进度/规格建议/缺项摘要按现有UI展示，无新步骤。
- 已正式发布增量B300双400G及SN5610管理口配置；补入Eaton15.24m/30.48m管理网线。旧Revision不改。官方知识Pack01a1defe-4e89-7547-a9c7-91ffce2bc8a7共34来源，原Pack及历史绑定不改。资料/型号发布证据见docs/qa/kickoff-planning-generation/，缺设备散热资格的光模块仍为条件候选，不宣称整机认证。
- 隔离QA项目31efe9d5-b3ab-4b84-8dfa-5072221708a0，计划3a503179-d865-4af7-bb82-9741a979bfd5：真实配置AI成功，最终确定性重算16柜/64GPU服务器+24数据交换机+4OOB，92/92落位、4272端口、2136唯一端接、2136目录线缆覆盖计算长度，生成未写CMDB。仅剩交换机最大功耗及现场故障域资料提示。该输入明确为测试数据，非现场事实。
- Go规划/Skill/Gateway测试与服务编译通过，前端构建通过，OpenAPI校验通过（14条既有警告），定向Lint0error/1条TanStack兼容警告；真实1440×900、1920×1080页面无异常/失败API，刷新恢复通过。20,000端接采购内核约545ms/301MB是合成测试实测，不是生产SLO。验收报告/截图见同目录README。没有改数据库结构、权限/路由或其他模块业务。

## 移除电力核算口径控件 — 2026-11-15

- 按用户要求删除ResourcePowerSettings及工程输入中的独立“电力核算口径”区域（含设计系数控件/说明）。现场电力表单、30%默认预留及最低25%约束保持。仅前端删除控件；原power_basis字段、新输入maximum默认值及历史数据/后端计算不改。未运行测试。

## 机房电力输入与默认30%容量预留 — 2026-11-15

- 第一部分RoomResourceWorkspace布局设置下增加“电力信息”折叠入口：当前机房批量/单柜应用；单柜可用上限必填（UI kW→API W），供电方式/输入电压/A-B双路声明选填。批量修改只覆盖编辑过的供电属性，其他差异保留；先应用布局再填写电力，不自动用目录额定功率代填。
- 冗余区域增加power_reserve_ratio，默认30%，最低25%、小于100%。新建/重新保存时，前后端校验必填功率及比例；生成按available_power_w×(1-ratio)限制新规划负载，并统一落位/均衡/优化的容量口径。旧生成快照不改，未指定比例的新生成默认30%。独立于Feed/N−1，不根据dual_feed声明虚构Feed容量/独立性或已通过冗余校验。
- Kickoff OpenAPI原文件1.6.0增量字段：rack.power_supply_type/input_voltage_v/dual_feed，policy.power_reserve_ratio；沿available_power_w，不新增平行DTO，已生成聚合契约/Go客户端/HTTP类型/TS类型。原JSON输入及资源快照承载，无迁移，CMDB/Topology冻结契约不动。任务书原文追加当前电力增量语义。
- Go服务编译通过、前端类型检查通过；前端构建通过；定向Lint无error，仅原TanStack兼容warning；开发后端已重启加载。按用户当前要求未运行测试/浏览器截图，未调用AI或改写项目数据。

## 线缆类别归还规划推荐 — 2026-11-15

- 移除工程输入中DAC/AOC/模块+光纤指定类别控件。创建/重新保存输入时不再提交旧cabling_method限制，由现有规划按设备型号接口、项目规模、路径距离及兼容SKU推荐介质/规格；不是只凭规模决定。历史已保存版本不批量改写，后端/API/规划算法/电力不动。遵循当前仅整改输入边界，未运行测试或截图。

## 型号选择抽屉职责收敛 — 2026-11-15

- 设备型号抽屉仅选择CMDB型号和已发布配置，移除尚未参与采购扣减的设备来源及项目落位控件。机柜资源原编辑器及电力不变。
- 冗余/扩容区的“客户已确定的落位限制”默认收起，独立入口只提供已知固定柜/排；不再提供通用整组同柜/每台分柜开关。旧数据若有这两项限制，明确显示并可主动移除，避免隐藏约束或静默改写。保留原字段/规划生成/入库/契约，未新增生成后调柜功能。按用户要求延续不运行测试或截图，仅检查本次Diff。

## 设备用途参数修正 — 2026-11-15

- 仅修改工程输入设备用途：服务器GPU计算/管理服务/存储服务；交换机计算网络/存储网络/带外管理；存储设备为存储，整柜系统为GPU计算，PDU/UPS不展示网络用途。旧training/inference在输入页兼容显示为GPU计算，选择时使用原purpose/role字段。型号选择、电力、规划生成及契约不改。
- 核对实际后端发现switch purpose=management会被解释为oob_switch，因此当前不提供“带内管理”选项，避免将带内需求错误传为带外；该细分须后续规划生成支持，本轮不扩大后端范围。按用户要求未运行测试/浏览器截图。

## 交互式开局工程输入参数收敛 — 2026-11-15

- 当前指令仅整改参数输入，补充修改第二部分设备需求；电力、规划生成、Skill、入库及冻结CMDB/Topology不动。下方“网络输入与计算整改”是2f1e3c2历史实现，不能作为当前UI已获验收的依据。原任务书§3.1B–D/§5.1/§7.1及最新用户指令控制输入边界。
- 设备型号改为目录选择按钮；复用CMDB models/revisions/variants的类型过滤、发布状态和分页。共享Picker新增可选元数据回调，精确Revision和目录可读标签一起传入，不破坏其他调用者。类型改动清理不兼容型号；改选型号清理旧port_modes；设备用途/已有或采购/落位限制沿原字段。普通输入不再要求Leaf/Spine角色或端口模式。
- 网络区根据实际设备组/用途提供计算技术偏好、独立OOB/存储要求和可选线缆类别。无存储用途不展示存储开关，删除/改变最后一个存储用途组时清除失效选择；OOB是目标，不要求先购买交换机。冗余与扩容只填写作用对象及目标，沿objectives传入，已知限制沿constraints传入；不新建协议字段，不宣称本轮新增确定性计算能力。历史快照/可选后端字段保留，不在加载时改写。
- 删除网络输入中的型号端口遍历/模式下拉、Rail/双平面实现模式和通用U预留控件。ResourcePowerSettings逐字比较保持一致，原N−1控件行为保持。只改三个前端文件及本任务记录，无API/schema/migration/后端变化。
- 真实项目浏览器检查：CMDB目录及已发布Revision选择、设备用途切换联动存储网络、无端口模式/拓扑模式控件、1440×900/1920×1080、中英页面、无pageerror、无保存/规划/AI/CMDB写入。证据docs/qa/kickoff-input-parameters/。TS/Vite构建通过；定向ESLint无error，仅原TanStack兼容warning。沿用项目样例只作交互验证，不据此硬编码输入规则。



## 交互式开局网络输入与计算整改 — 2026-11-15

- 用户批准审阅整改：移除无实际作用的工作负载/客户上联控件（旧字段deprecated保留快照）；功率口径回资源核算，旧design系数可见。网络区为技术/介质/精确型号端口模式；冗余与扩容独立区域；位置限制沿原组编辑器；补充说明不再一填就生成PROJECT_CONSTRAINT_REVIEW。全局三阶段/资料开局/原Review-Commit-Release不重写。
- Kickoff OpenAPI1.5.0原文件加compute_pattern/cabling_method/group.port_modes；GET patterns加精确Revision批量能力参数/响应，复用CMDB只读Adapter，无平行型号库/新路由/迁移。Go/TS已实际生成/编译。模式按catalog child_count/速率/互斥模板展开临时规划通道，原模板路径与channel path分开，型号/实际Breakout不变。Go严格应用显式OOB/Storage/计算模式；混速上联按能力预算，模式进入匹配/架构失效/固定重算链路。
- DAC/AOC/光方案偏好驱动高速网络候选；OOB独立。模块按物理笼口、分支/双口组件按实体需求去重，不能把双400当原生800或重复买两套。physical_endpoint_requirement与逻辑connection_requirement/SKU数量分开。多端实物尚未完整核验时保留组合采购候选和正确规划通道/连接，不虚构两端Cable或增加全项目门禁。机柜路径/标准长度/介质及原型号兼容规则保持。
- 已知资料差异：真实QA项目旧DGX B300绑定Revision无breakout_modes，SN5610有64份；UI按精确版本展示，无其他模式时只读，不硬编码或自动latest替换。固定twin硬件是否存在原生单通道仍以正式型号能力为准；不凭总速率/名字猜测。完整多端实物表达与光学组件终验沿原契约范围，不冒充完成。
- 受影响Go包及新port_modes/Skill上下文测试通过：通道速率/源型号不变/互斥笼口、混速容量、模块/组件物理计数、显式网络勾选、介质选择、备注无假任务、局部重算。TS/Vite通过，定向ESLint0error保留原TanStack兼容warning。真实1440中英UI/能力查询/整组模式/位置限制通过，无pageerror；仅既有POST layout纯预览，无AI/规划/CMDB写入。证据docs/qa/kickoff-network-input/。原任务书/API/交互规范追加当前基线，CMDB/冻结Topology未改。


## 工程驾驶舱 Hover 最终收口 — 2026-11-15

- 仅改dashboard.css：实际入口悬停时所在模块边框/阴影轻增强，方向箭头微移，Topology入口轻移，开局图标联动；键盘focus同等可见。无操作的信息区/未来阶段不伪装可点击，触屏不触发hover位移，reduced-motion关闭位移；只用现有主题Token，路由/数据/API/业务不变。
- 真实浏览器1440×900检查hover、箭头、focus和reduced-motion通过；截图`docs/qa/engineering-dashboard/cockpit-hover-1440.png`。纯CSS未重跑构建/业务测试；前述驾驶舱、项目抽屉、改名/状态显式保存基线保持。本轮收口，等待用户下一步指令。


## Sidebar 图标语义收口 — 2026-11-15

- 仅按现有名称/路由调整Lucide映射：驾驶舱Gauge、CMDB Database、开局Sparkles、Topology Waypoints、Flows Workflow、网络实施EthernetPort、装机HardDriveDownload；CMDB子项区分ChartPie/Boxes/LibraryBig，Topology区分Map/Network/Cable/Route/Server，Flows区分SquareCode/History/BookOpen/ListTodo，运行日志Logs。展开与折叠导航共用同一映射，状态/展开箭头保持。
- 仅查导航映射，未审查业务实现。图标导出存在、修改前后路由字符串一致及diff检查通过；未跑业务测试/浏览器截图。路由、名称、权限、API和页面功能均未改。


## 工程驾驶舱与轻量项目抽屉最终收口 — 2026-11-15

- 最新用户确认：只保留一个“工程驾驶舱”，项目不是首页主角。登录`/`按最近可访问项目直接进入`/projects/:projectId/overview`；不再跳项目列表，不另造控制台。Sidebar保留一个驾驶舱入口及工程模块，项目收为右上角按钮：Sheet内搜索/8项分页选择、创建项目（名称/编码，所有者默认登录用户）。
- 当前项目设置同Sheet内展开，仅改名、状态。名称/状态各有保存键，状态按钮只暂选，点“保存状态”才提交，归档/恢复沿原API。删除前端部署/成员管理、添加部署/成员/负责人转移及独立管理页；后台API/表/历史数据/项目隔离不变。旧`/projects`、项目详情/manage/tab书签转驾驶舱或设置抽屉，不能从旧文档恢复已删除UI。控制沿账号有效权限，不另设本地角色规则或额外页面权限查询。
- 主体展示真实工程输出：开局—网络实施—装机交付—运维阶段带；CMDB授权统计/分类下钻；最近资料任务已处理/实际歧义，或交互式方案/需求设备组/机柜资源；五个Topology入口、最新3条Flows执行、真实待处理和动态（连续重复操作按实际条数归并）。规划数量不算实际资产，执行成功不算验收。Fabric/Provision/运维预留区域，无虚假操作。
- 当前delivery-overview后端各模块仍UNKNOWN，缺实际阶段完成率；本轮仅展示已有成果，不编百分比、不在纯前端任务改后端补聚合。原PROJECT-MODULE.md §12记录最终入口、字段来源及缺口。无跨项目扇出/全量端口线缆下载/后台轮询，查询按用户/项目/部署隔离并取消旧请求；原模块部署范围与既有数据消费保持。
- 视觉沿全局Design System/Component Stack和Project适用规范：阶段结构、事实/AI/图形/自动化区域、短入场动效与reduced-motion、单Sheet和Escape焦点恢复。本次无新依赖、API/生成客户端/数据库迁移/领域模型变更，CMDB/冻结Topology/Kickoff/Flows原工作机制保持。
- 验证：TS/Vite、定向ESLint通过（原chunk/Flows提示保留）；真实浏览器1440/1920、唯一驾驶舱、项目抽屉选择/创建/轻量设置、旧链接、跨项目、中英/reduced-motion检查通过，无pageerror/真实工程写入。另以浏览器拦截写请求校验改名/保存状态/归档恢复的原API、If-Match和其他元数据保留；这属于UI-only校验，不宣称真实后台写入。截图及结果`docs/qa/engineering-dashboard/`，未重跑AI/后端全库检查，完成后删除临时QA会话。

## CMDB 前端优化最终收口 — 2026-11-15

**本轮前端优化已完成。后续以此汇总及下方各能力的实际交付记录为准，不从旧页面规划重新实施。**

- 项目CMDB主导航收敛为“资产总览 / 资产清单 / 型号目录”，资产360沿资产清单/稳定CI链接进入。按用户本次明确指令移除`/projects/:projectId/cmdb/relationships`页面路由、懒加载及展开/折叠Sidebar入口；原UX §7的独立页面不再作为当前产品入口。关系、硬件、端接、落位领域能力和后端API保持，资产360相关交互保留，未删除底层共享组件。
- 清理两个Kickoff已入库连接跳转：改走既有`/topology/cabling?connection=<稳定Connection CI ID>`，继续由共享导航补项目路径，避免指向已移除页面；Topology冻结实现及契约不改。
- 已交付基线：型号库类型化筛选/录入/详情与精确Revision（`ec008ae`/`c4617b9`）、Kickoff型号辅助适配（`2823d87`）、资产360分阶段富化展示（`c284ef4`）、资产清单按类型展示/筛选/预览/批量交互（`c79a32b`）、动态项目总览与只读授权聚合（`76a91c5`）。总览CMDB OpenAPI1.3.0为加法扩展，旧操作/Schema保持；型号库原1.2.0操作语义及Topology1.5.0冻结基线不变。
- 共同约束：CMDB为工程事实唯一来源；型号Expected、项目Planning与Observed/Verified实际组件分开；按项目路由授权、稳定ID跳转、精确绑定Revision、不猜数据。遵循全局Design System、Component Stack及CMDB适用UX；后端领域能力、模型和既有业务功能不因入口精简而裁剪。
- 本次验证：TypeScript、定向ESLint与真实浏览器1440×900导航检查通过；三项主入口及真实总览正常，无旧入口、无pageerror。截图/结果`docs/qa/cmdb-frontend-closure/`。各页面既有1440/1920中英文、真实API/交互证据分别在`docs/qa/cmdb-catalog/`、`docs/qa/cmdb-asset360/`、`docs/qa/cmdb-assets-list/`、`docs/qa/cmdb-overview/`，以实际目录/记录为准。本次无API/数据模型/迁移变更，无生成客户端重跑、Skill识别或工程数据写入；未宣称未来生产者/SLO完成。


## 项目资产总览动态展示闭环 — 2026-11-15

- 按CMDB UX §3及全局Design System/Component Stack重做Overview：项目规模与事实条、ECharts类型构成/主力型号、适用范围登记比例、最多8条近期资产、稳定ID下钻。设备与设施/全部资产可切分母，随项目真实资产组成变化；不把列表页长度当总数，不展示伪造趋势/健康/验收分数。型号按稳定Model ID合并配置；物理GPU仅数observed/verified实际组件，型号Expected不代替实际。规划缺SN保持中性，Cable/Rack容器不计入设备落位缺口。
- 用户授权新增只读`GET /cmdb/overview`，CMDB OpenAPI1.3.0；一次SQL语句先构造授权项目/部署资产集合，再做聚合，返回生成类型。现有所有CMDB path/schema逐项结构比较不变；不改冻结Topology、核心模型、迁移或工程事实。Project服务/IAM复用，项目必传，部署不可扩大；客户端项目/部署隔离及旧请求取消。首屏仅1个聚合+recent8，代表项目返回1084字节（非生产SLO）。
- 工程事实版本保持次级内联区域及原捕获Sheet、精确Revision读取/成员分页；实时统计不伪装固定快照，也不自动保存版本。ECharts按组件栈要求新增，按需加载，仅用共享分类色CSS变量，无第二套图表库；本地前端容器依赖安装并重启Vite后已生效。
- 验证：隔离数据库迁移至59，`TestProjectOverviewScopeAndCounts`覆盖空项目、跨项目/部署拒绝、计数/分母和生成Go Client真实HTTP调用；CMDB/生成客户端/httpapi包通过。TypeScript/Vite、定向ESLint通过，原chunk/Flows及OpenAPI组合Schema14条warning保留。OpenAPI lint0error，Go/TS实际重生成无漂移；历史path/schema结构不变。真实浏览器1440/1920、中英文、ECharts实际渲染、切分母、类型下钻及原版本入口通过，无pageerror/CMDB写入。证据`docs/qa/cmdb-overview/`；未重跑Skill/导入/全库关系审查，无业务数据写入。现有缺项（未来Fabric/Provision、生产SLO）不冒充完成。

## 资产清单前端整改（冻结契约不变）— 2026-11-15

- 按CMDB UX §4/§11.1和全局Design System/Component Stack收口Assets.tsx及AssetListControls.tsx。头部合并，GPU身份查询/型号目录/新建均保留；真实类型图标、角色及CI缩写辅助区分同名资产，SN直接显示。按类型显隐适用列：Cable不套组件/落位，Rack不套上级机柜；只展示现有API字段，来源规格不伪装实际配置。
- 服务端筛选/游标分页/排序/URL保持；新增已有API支持的厂商控件，条件标签可单独移除。型号筛选改轻量分页查询，同类可用正式model_type收窄，Other保留辅助类型兼容。无身份状态/新鲜度参数就不做假筛选；不增加接口、推断事实或逐行查规格。
- 明确选择本页，跨页范围数量可见；绑定/编辑/归属/退役权限与上限保留，次要动作移更多菜单；CSV仅导出已选行，补可读型号/配置/SN/角色/位置。预览使用已有列表行，展示有用工程摘要，不再重复360技术信息且无额外请求；键盘、Escape焦点、sticky hover/selected及项目/部署切换状态处理完成。
- 验证：TS/Vite通过，定向ESLint无错误，保留原TanStack兼容及构建chunk/Flows提示。真实浏览器1440/1920覆盖类型列、键盘预览与焦点恢复、无额外预览查询、本页选择、选中CSV、批量菜单、厂商/型号筛选、刷新恢复和英文，无pageerror、无CMDB写入。证据docs/qa/cmdb-assets-list/。后台、冻结消费/数据/API契约和生成客户端未改，未重跑Skill或导入。

## 资产 360 全面展示整改（仅现有 CMDB API）— 2026-11-15

- 依CMDB UX §5/§11及全局Design System/Component Stack重组前端。默认工程概览展示身份/型号配置/位置/精确绑定Expected规格/来源工程字段；类型图标与内容区分Server/Switch/Rack/Cable。原身份时态、型号绑定、组件预期/实现、实际硬件、MIG、互联、观测审核、接口、连接、落位、历史和退役功能保留。
- CMDB为唯一生产数据源。详情与列表投影仅在CI及对象Revision一致时组合；配置按目录精确名称/厂商唯一解析后读取已绑定Revision，不取latest、不猜规格。Rack读取原Geometry API；Cable不再展示无关组件指标或要求落位，端接按稳定Cable ID跳冻结Topology。
- 修正useAsset依赖登录tenant_id导致项目会话无法读取的问题；查询按项目隔离，旧请求可取消。连接列表移除逐条CI名称查询；真实代表页从1+9请求变为1个列表请求，无生产SLO宣称。身份页按需读取并按别名族展示scope/provider/generation/evidence，来源技术细节渐进展开。
- 实际硬件以API父子关系展开当前分页层级，保留原全部动作；编辑增加字段变更摘要/子类/规划角色，Observed硬件事实不被普通表单覆盖；退役移至更多操作。跨资产/项目重置本地状态；资产清单筛选返回及Topology稳定ID/站内return_to保持。
- 无后端修改、迁移、API/消费/数据契约变更或客户端重生成。原CMDB UX追加实现映射与缺项：配置引用等生产者未接入不冒充完成；原API无Cable直接过滤时不扫描全量连接，以既有Topology入口呈现。
- 验证：TS/Vite及定向ESLint通过（保留原TanStack React Compiler兼容警告及既有构建chunk/Flows提示）。1920/1440真实浏览器覆盖Server/Switch/Rack/Cable、身份/历史/连接、编辑预览、中英文、筛选返回、稳定机柜链接及tenant_id=null项目会话，无pageerror；层级展开折叠另用明确的UI-only API fixture检验，未写入CI。证据docs/qa/cmdb-asset360/。未重跑Skill、导入或全库一致性检查，未改现有工程事实。

## Kickoff → 型号辅助富化 → CMDB 消费适配收口 — 2026-11-15

- 按用户要求做局部适配，不重写Skill、两种开局、采用/入库流程或冻结Topology。CMDB内部适配器批量返回正式model_type，规划显式传递类型上下文；生产算法不再依赖旧product_kind。前端型号/机柜选择走原API服务端类型筛选，不遍历无关目录。
- 型号匹配与最终绑定共用辅助设备兼容规则，来源device_subtype保留到新资产。可选型号停用/不可用时保留正确来源入库，不自动替换版本；事务内锁定检查并在ChangeSet记录跳过Revision。衔接现有线缆精确Revision绑定，已有实例绑定不被规划建议覆盖；身份/权限/关系/分类错误仍按原领域规则处理。
- 线缆局部重算读取前一成功生成的对象存储快照，保留精确目录及自动型号选择；明确新SKU选择可增量加入。全量重新生成使用当前授权目录。去重按Revision ID、排序确定，避免重复建议。已冻结决定与工程数据不改。
- 原契约说明补充在contracts/design/kickoff/API-AND-EVENT-CONTRACTS.md；无新增HTTP接口、wire DTO、迁移或第二型号库。记录字段/单位和模板仍是稳定消费依赖，不能承诺任意破坏性契约修改对消费者无影响。
- 验证：隔离空库迁移至59；CMDB导入事务（含辅助类型、停用型号）、Kickoff两模式共享提交/Release及发布新型号后局部重算固定目录通过；受影响Go包、TypeScript、Vite及定向ESLint通过。真实浏览器1440×900检查服务端model_type=server请求200、无pageerror、无写入；证据docs/qa/kickoff-catalog-adapter/。没有重跑AI识别、修改用户现有项目数据或宣称全场景生产SLO。


## 型号库全面优化闭环：类型化展示与配置录入 — 2026-11-15

- 后端基线`ec008ae`的CMDB API1.2.0保持：既有model_type唯一分类，共28类，无重复分类字段。目录类型/厂商/状态/搜索均服务端筛选，平台默认发布、自定义默认全部；变更筛选清游标，列表只读精确版本规格摘要，不逐行拉全模板。
- 列表、详情和新增录入按真实类型组织：线缆、光模块、转接器独立；服务器、机柜、NVL72及CPU/内存/NIC/HCA/DPU/存储/电源等分别展示对应规格。预期组成不冒充实际硬件；未知不填零，2×400G、额定功率、容量模板与实测几何保持边界。高级规格／来源／四类模板／兼容性／绑定功能保留，不用原始JSON当主界面。预置复用已替换静态seed/硬编码样例：按类型查询实际已发布配置，按稳定Revision ID读取完整四类模板及证据，不再丢弃Slot/Interface或伪造资料版本。
- 新建型号+首配置调用冻结原子API，随即进入独立规格工作区；大配置不再塞入Drawer。项目路由、精确版本、query筛选、return_to和自定义目录上下文保持，刷新可恢复编辑入口。已发布配置仍复制新版本，草稿可保存未知与无来源，审核发布要求不删。
- 新受控规格模板1.1.0及迁移00059保证空环境亦能录入组件参数；旧schema和发布数据不改。CMDB PlanningCatalog使用model_type选择产品，组件引用单批查询并核对兼容类型；修复“switch requires”英文字符串误判导致空交换机草稿不能保存的真实bug。没有新增业务API、平行资产库或Topology改动。
- 实际验收：28类型API/空库迁移到59、受影响Go包与生成漂移通过；TS/Vite通过，定向ESLint无错误（保留RHF兼容警告、既有构建chunk/Flows提示）。浏览器1440/1920覆盖线缆/光模块/CPU/交换机草稿、原子首配置、编辑保存、刷新、筛选返回、独立编辑工作区和英文；CPU2.5/2.6GHz以Hz真实保存。截图与验证记录在docs/qa/cmdb-catalog/，QA只新增明确命名的自定义草稿，无工程CI/绑定写入。原库缺项和9条测试Revision停用记录沿上节审查结果保留。
- 后续开发入口：原API-CONTRACTS.md冻结章节+追加闭环记录、原CMDB-UI-UX-SPEC.md类型驱动章节、ModelProfile.tsx映射及catalog-component-extensions.json。其他模块须消费新model_type枚举；不得继续用旧other或product_kind替代正式分类。厂商仍为既有注册字典，本轮不声称已提供厂商管理POST。

## 型号库后端与录入数据审查：API 1.2.0 基线 — 2026-11-15

- 按用户纠正直接扩展既有`model_type`至28个Canonical设备/组件/线缆/光模块/转接器类型；**没有resource_type等重复分类字段**。原路径/operationId/ID/Revision/绑定保持；目录及型号查询新增同字段类型筛选，目录含精确版本的规格摘要。初始配置可与型号原子创建；草稿可先无来源保存，审核/发布证据要求保留。取消交换机CPU/DIMM一刀切禁止，并修正目录授权计数的OR括号。
- 冻结依据和逐类型字段/消费者映射维护在原`contracts/design/cmdb/API-CONTRACTS.md`“Model Catalog API1.2.0”及原OpenAPI；迁移00058只扩展枚举并按明确scope/受控规格修正存量分类。种子输入同步分类，不能按旧other重放出重复型号。旧profile/extension中立类别不替代model_type；BlueField DPU不可因旧adapter描述被当QSA。
- 冻结前已核查真实全局84配置、76条精确资料快照和发布字段来源。停用9条无来源历史P4-Lab合成Revision，事实不改；115条Revision工程内容及567条绑定保留。当前published审查未发现错误，未知几何/容量模板边界和光模块距离冲突明确记录。证据：`docs/qa/cmdb-catalog/`；只读工具`scripts/audit-model-catalog.py`。
- 空库迁移、28类型真实HTTP创建/筛选/配置/草稿/发布证据/游标检查及受影响CMDB/Kickoff/HTTP包通过。生成客户端同步；前端仅先调整枚举兼容，信息展示、筛选与录入交互仍待本任务下一阶段，不宣称UI完成。其他模块需感知新model_type枚举，具体注意项见冻结章节。

## 官方模块与多长度光纤目录补齐 — 2026-11-15

- 按用户清单完成官方逐料号审核，复用 `04-cmdb/07-model-catalog-governance.md` 与原型号 Revision 候选→审核→发布 API；当前环境发布 **31 个配置**：7个光模块（含独立LR-F）、1个QSA转接器、14档MFP7E30、7档Eaton LC-LC单模、2档FS多模UPC。完整判定、官方URL、精确ID、发布回读在 `04-cmdb/catalog-seed/official-interconnect-{review,configurations,publication}.json`；重放方式见review。
- 关键区别：MMS4X00-NM-T/FLT是800G聚合的2×400G DR4，不能当单口原生800G；FLT官方家族支持IB/Ethernet，修正旧IB-only值。MMS1X00-NS400官方规格500m/订货100m仍冲突，保存双证据与已验证平台上下文，不填无条件reach。QSA是QSFP+→SFP+/SFP转接器；LR与LR-F分开；MPO12 MM UPC、LC-LC SM是通用规格，不自动当NVIDIA SKU或已验证系统组合。
- MFP长度：1/2/3/5/7/10/15/20/30/50/60/70/100/150m；150m出自光纤产品订货表，交换机推荐表仅至100m，不能混称全部为交换机推荐。LC-LC UPC双工OS2：1/2/3/5/10/15/20m；FS OM4 MTP12 UPC母头TypeB：1/5m。无源光纤不虚填固定协议速率，UPC/APC、多模/单模不得混配。
- 扩展Schema复用现有planning-facts1.0.0，无新API/迁移/前端/Skill/规划算法修改。厂商只读API不提供创建，FS登记用幂等reference seed `official-interconnect-manufacturer.sql`，所有型号配置及审核发布走正式CMDB API。
- 验证：31/31发布内容、已批准证据、展开preview和正式Catalog projection可见性通过；原84条Revision及567条绑定逐记录摘要未变化，新增绑定0。只做本次目录发布的必要回读，未重跑识别或全流程测试。现有项目不会被静默升级到新Revision；官网兼容列表有设备/固件范围，未声称所有型号适用所有GPU系统。

## 交互式开局：生成缺项、空间驱动线缆与真实入库闭环 — 2026-11-15

**当前开发入口以本节及原任务书v1.6.3 §0.10为准。用户已授权恢复§0.7端接整改；本轮代码缺口已修复并完成独立QA的生成→采用→入库→固定Revision Topology消费。目录/冻结契约缺项仍明确保留，不声称现场可施工、万级生产SLO或完整NVL72内部域完成。** 冻结Topology视觉、API1.5.0与CMDB核心模型不变；资料导入Skill机制/已有业务不重写。

- **真实根因与修复**：规划Skill原先发送完整型号端口模板与重复项目输入，触发AI_CONTEXT_LIMIT；现只提供设备组/意图/按能力聚合的准确计数及批准知识片段，完整模板留Go/快照。知识引用由本次固定Pack的服务端Evidence ID动态Schema约束，真实AI调用成功。有限Catalog升级2026-11-15.1，运行快照保存完整规则目录；提示版本interactive-plan-v3，算法planning-2026-11-15.1。
- **端接**：占用失败不再计作成功；按下联需求产生1:1规划上联，不连接所有闲置端口；独立network_group、角色别名、IB/Ethernet与明确管理模板分别处理。明确PDU资源保留资产/型号/机柜引用，不再只有隐藏插口计数，也不凭空放入正U。
- **空间→线缆**：与预览共用BuildRoom的精确型号占地、排布/朝向、柜间和通道；显式跨排位置、桥架高度/地板深度、设备U区间及服务余量进入正交规划区间，显式路径/允许介质保留优先级。布局优化与SKU筛选使用相同空间口径；不把中心直线或SKU标称长度当现场线长。候选去重考虑SKU，重算校验算法/Proposal版本。采购区分SKU、待匹配连接及备选光连接端点需求，2×400G不冒充原生800G。
- **入库核心bug**：通用模板kind=physical曾被写成端口技术，再进入connection.technology触发数据库检查失败。新输出写明确的规划技术；历史同类planned端口通过既有period writer改为unknown，稳定ID/旧历史/证据不变，不改observed、不删约束或添迁移。后续规划可复用这些同能力的通用planned端口，不强迫重复创建或去CMDB手填。真实原批次从2376恢复到3464全部完成。
- **实际性能根因**：端点CASE JOIN及通用预备计划按租户扫描约33015条端口。现先按稳定CI锁定端口/接口版本集合，再按固定有效/记录时间读取，授权保持；同绑定generic-plan EXPLAIN从31.531ms降到0.885ms。20k合规合成端接展开约111ms，采购计算约1.60s/累计分配343MB；均非生产SLO。
- **API/页面**：原Kickoff OpenAPI **1.4.3**只加性扩展结果Record的rack_layout、room_layout_id、procurement_kind；真实生成Go/TS/HTTP代码、编译与漂移检查通过。机房空间与采购结果页/四表导出补齐相同字段；尺寸画布仍只读，沿用全局Design System/Component Stack，不改路由或三阶段交互。
- **真实验收**：独立QA项目`6fe868d2-b290-43df-a160-9870d58ab0ff`；plan `1a059a74-4195-441c-9f15-2e53d321c0cd`；generation `01a1dcd2-eb73-76af-97e2-30caab32dd42`；staging import `4004840a-d467-4e72-a681-8767ed2b8c74`。64 B300＋28交换机＋16机柜，92设备落位，2176端口、1088连接；3464候选全部采用/入库，remaining=0。Revision `020e7477-0062-4ca6-980d-fb67da18fd5c`的Global含108资产，Network含1088连接，server_leaf Matrix含512（排除512上联＋64 OOB为轴口径），Connections分页、单柜几何/落位与物理Trace均真实读取。Live是准备态Revision；正式Release/Receipt另由隔离库集成验证，不伪造现场/发布状态。
- **检查与证据**：受影响Go包、隔离库共享入库/Release及通用端口回归通过；TS/Vite与定向ESLint通过，保留既有14条OpenAPI warning、TanStack warning和大chunk提示。浏览器1440/1920 pageerror=0；`docs/qa/kickoff-interactive/room-layout/generation-closure-verification.json`及`generated-resources-1440.png`、`generated-procurement-1920.png`为本次证据。测试数据/失败修复过程保留于独立QA项目，未重跑用户资料识别或修改test-b300工程事实。
- **明确缺项，不新增门禁**：原生800G光连接完整兼容组合、部分更长Cat6标准规格、SN5610管理口模板/maximum功率、B300参考片段与型号口能力说明差异仍是目录/证据缺项。冻结Rack契约§12的正式房间frame/精度、0U、完整配电及内部域仍未交付。已知型号几何/U/明确端接可消费；相对XY/朝向/通道在输入/结果快照、API/导出及reviewed planning来源元数据保留，不伪造正式测绘坐标。详细映射只维护原任务书§0.10，不另建第二套规范。
- **工作区保护**：用户原有AGENTS/spec、CMDB import_details.go线缆绑定补充、ports/contracts.go与topology_readiness.go等原改动继续保留，不被本轮覆盖或擅自提交。当前环境验收包含这些既存工作区能力；它们不是本轮新实现。

## 机房平面预览：只读尺寸画布 — 2026-11-15

- 按用户最新范围仅展示尺寸预览：复用现有XYFlow平移、缩放与适配，显示机房/布局范围、型号柜体占地、柜间净距及通道尺寸。画布不提供机柜点击编辑、排朝向翻转或拖动修改；排列设置和单柜例外仍走原表单。
- 使用现有布局预览API，未知几何仍标示意，不编造尺寸；切换机房立即隐藏上一机房结果，避免新标题配旧图。没有API、数据库、规划算法或冻结Topology变更。
- TS检查通过，定向ESLint无错误（保留既有TanStack warning）；真实浏览器1440/1920验证尺寸、平移/缩放/适配、参数预览、机房切换及无点击弹窗，pageerror=0、工程写入=0。截图：`docs/qa/kickoff-interactive/room-layout/dimension-canvas-{1440,1920}.png`。端接/BOM未验收状态不变。

## 机房资源：导入/复用语义与重复按钮整改，完整展开验收 — 2026-11-14

**当前入口以本节为准。`e6c79f8`仅把三个按钮收进菜单，没有解决业务语义，已被本轮替代。此次完成机房资源操作闭环，不代表端接规划/BOM通过验收。**

- 主流程仍是型号驱动的批量机房布局。辅助操作分为两类：“导入机房资料”在同一Dialog中选择文件或粘贴，随后共用原列映射；“复用项目机柜”独立批量选择，读取项目内已有资源。不是三条平级导入流程，不开启智能资料识别，也不切换项目开局模式。
- 原CMDB入口仅复制名称/ID且重复追加的问题已修复。Kickoff OpenAPI **1.4.2**在原契约新增实际消费的`POST /kickoff/interactive/resources/reuse`及强类型结果，已生成Go/TS/HTTP服务代码。Kickoff通过CMDB拥有的`ReadPlanningRackResources`内部适配批量读取精确绑定、当前授权登记占用、已有来源位置及CI版本/读取时间；同一只读RepeatableRead事务内完成，三次有界查询，不逐柜调用资产/几何/端口接口。不增加CMDB/Topology HTTP路径或迁移，不写正式工程事实。
- “按型号容量与登记占用规划剩余U”是明确的规划选项，`availability_basis=registered_capacity_projection`；半U和重复事实层占用按并集扣减，不声称现场可用空间。取消该选项保留未知可用U；没有型号几何不编造容量。**CMDB当前没有完整现场可用电力/Feed配额运行模型**，因此不拿型号额定功率当可用电力；项目已填写的电力、预留、可用U和型号优先保留。正式设施位置若只缺数据/契约，保留未知，不能从名称猜机房/排。
- 按稳定CI合并复用数据，同一机柜重复选择不复制；不同CI重名仅分配不同草稿显示别名，不合并身份。显式文件导入按稳定CI或无CI的精确草稿资源键更新，重复机柜/设备组/路径/机房参数不不断追加；现场已录信息不会因缺字段被清空。合并建立索引，避免每个导入项重复扫描全列表。
- 按钮去重：空表单不再另放“新增机房”；选型展开时不重复放选择入口，选择完成收起，取消不清除原型号；布局应用后禁用重复执行；单柜入口为“编辑单柜”。导入/复用/单柜Sheet关闭后恢复触发焦点。完整展开还发现并修复了“新建规划”瞬时保留旧型号/画布的局部状态问题，表单按fresh规划上下文重挂载，草稿选择和版本徽标同步。
- 实际验收：Go相关包和半U占用投影测试；Go/TS契约实际生成、OpenAPI校验、TS/定向ESLint；真实API批量复用52U/48U机柜、2U登记占用、规划余量、未知现场电力及错误范围404；浏览器完成房间边界/走线/局部设置/策略展开、型号选型与取消、单柜Sheet、文件选择/粘贴到列映射、批量复用、重复复用、保留7500W、保存刷新、新规划清空及1440/1920焦点恢复，pageerror=0。原TanStack lint warning与OpenAPI14 warning保留，不做无关治理。
- 证据：`docs/qa/kickoff-interactive/room-layout/resource-actions-verification.json`及`resources-expanded-{1440,1920}.png`、`reuse-project-racks-1440.png`、`rack-exception-expanded-1920.png`、`resource-actions-1440.png`。QA只在独立项目`6fe868d2-b290-43df-a160-9870d58ab0ff`创建2个明确QA planned机柜及1个2U占用测试设备，通过既有CMDB创建/绑定/分配/落位API，不是客户工程数据；元数据ID见验收JSON。未跑AI、未生成端接或发布Release。临时会话已清理；用户其他未提交内容保留。


## 交互式工程开局：机房空间资源录入整改 — 2026-11-14

**实现检查点`9138d33`。本轮仅完成机房空间输入闭环；端接规划/光模块与线缆BOM仍未验收，不恢复其功能扩展。** 用户授权从空间录入先改。下方“开发检查点，端接规划未验收”继续约束未完成部分，但其中“尚未部署57/最新代码未重启”的环境状态以本节为准。

- **资源导入入口收口（2026-11-14）**：机房资源右上角的文件导入、粘贴和CMDB选择合并为一个“导入已有资源”DropdownMenu；保留原文件选择、粘贴Dialog和CMDB Dialog及全部处理逻辑。沿用全局共享Radix/shadcn组件、中英文及禁用/上传状态，无API或后端变更。定向ESLint/TS检查通过（TanStack既有warning）；浏览器验证三个入口、Escape焦点恢复和pageerror=0，截图`docs/qa/kickoff-interactive/room-layout/import-menu-1440.png`。本轮未上传资料或执行规划任务。
- **交互**：`/projects/:projectId/kickoff/interactive`的工程输入以“机柜型号＋整排参数→规划平面预览→应用资源→保存输入”为主。填写机房、排数/每排柜数、排列朝向及适用的柜间/冷热/维护通道净距；房间边界、预留和走线条件渐进展开。允许各排数量不同和整排翻转。机柜例外表默认收起且不挂载隐藏全表；已有XLSX/CSV/粘贴及CMDB选择入口保留。不是逐柜重新填写型号尺寸的流程。
- **数据与几何**：新`RoomLayoutSpecification`只属于Kickoff项目规划草稿，随原输入版本和对象存储快照保存。宽深/U高读取精确已发布Model Revision，柜间净距不含柜宽，通道按正面/背面关系分类。混合柜深按同排正面基准对齐；已知尺寸才计算米制范围。空白间距保持unknown，零表示明确贴合；无完整房间边界不宣称已核对放得下。新增空柜规划可使用型号U容量；已有机柜的身份、绑定、U可用区间、占用预留和电力保持原值，不把型号容量覆盖成现场空闲。
- **正式Kickoff OpenAPI工作区版本1.4.1**：在原契约新增真实消费的`POST /kickoff/interactive/resources/layout`，项目模式/RBAC/精确目录读取复用现有基础，预览本身不落库。`input.room_layouts`加性扩展，资源导入增加`rooms`数据集，一行可描述整个机房的数量/间距/型号/走线条件；四表导出中的Resources增加机房布局参数。Go/TS/服务端类型已从原契约生成。没有修改冻结的CMDB/Topology HTTP模型，也没有正式坐标写入或新数据库迁移。
- **代码**：`RoomResourceWorkspace.tsx`＋`InteractiveFields.tsx`为紧凑录入和SVG规划预览；`InteractiveInputs.tsx`负责原资源导入/例外入口集成；`room_layout.go`和`planning/room.go`实现授权适配/确定性几何。`Interactive.tsx`补齐已有草稿未填可选policy时的UI默认值，避免页面直接报错；显示默认不伪造功耗事实。
- **实际验证**：规划域/Kickoff/client/httpapi Go测试、TS/Vite构建、定向ESLint通过（TanStack既有2warning）；OpenAPI校验通过（14既有warning）。真实API验证16柜型号尺寸、柜间净距、冷热通道、保留已有可用U/7500W、输入版本保存回读，以及一行CSV机房参数映射。浏览器1440/1920、中文/英文、修改通道实时预览、整排翻转、应用→保存→刷新恢复通过，pageerror为0。证据`docs/qa/kickoff-interactive/room-layout/`。不重跑Skill识别，不重新生成端接，不写CMDB或发布Release。
- **环境与QA**：确认没有queued/running Kickoff任务后重启开发后端，现有待部署迁移57随既有启动流程应用；本任务未新增58。QA沿用独立项目`6fe868d2-b290-43df-a160-9870d58ab0ff`，新增plan`60e341c1-4b11-4775-acb4-1e92379779cf`（Room layout input QA），只产生Kickoff规划/资源资料，不改变用户项目。临时验收会话完成后清理。
- **后续边界**：本次整排位置是用户参数推导的Planning，不是现场测绘或冻结Topology Room3D坐标。走线方式/高度/跨排位置已能录入保存，但不因此宣称完整桥架图或线长算法已完成。完整端接需求、端口分配、光模块/光纤组合与采购数量仍按下方缺陷清单等待后续整改。
- **提交范围说明**：前序三阶段规划工作区尚无代码提交，本次保存该页面/API/worker与迁移55–57等必要前置代码作为开发检查点，便于新输入能力可复现。该检查点不等于整个交互式开局交付；未提交用户原有设计/权限等改动，也不包含尚待修复的线缆绑定扩展。


## 交互式工程开局：开发检查点，端接规划未验收 — 2026-11-14

**最新用户指令：端接规划存在严重bug，先收口。已停止功能扩展、线缆优化和新部署。本轮不是交付完成，不得将当前规划结果认定为已批准的工程端接或正式采购BOM。** 已提交可靠基线仍是`bf49662`（基础能力）及`add7dbb`（目录资料）；下面三阶段产品代码留在工作区，未作为完成版本提交。用户已有其他未提交文件保持原样。

### 当前代码与环境

- 新增交互式三阶段页面`Interactive.tsx`、`InteractiveInputs.tsx`及项目范围API适配/i18n，现有资料导入流程保留。实现输入版本、资源XLSX/CSV导入映射、精确型号读取、后台生成/任务记录、方案/结果分页、选择方案转共享候选、四类XLSX导出。**实现存在不等于业务已验收。**
- 原Kickoff OpenAPI工作区草稿为**1.4.0**，新增planning paths/read models，Go/TS/服务类型已实际生成；不是冻结的CMDB/Topology API变更。新增`planning/engine.go`、`planning_workspace.go`、`planning_resources.go`，复用既有Go Job、CMDB内部适配、对象存储，不建设第二套事实库。
- 开发库已应用迁移55、56；**57仅在独立测试库验证，尚未向开发库部署**。57为确定性生成候选的内部lineage，不能由模型输出或浏览器指定。最新resolver依赖57，不能只替换后端二进制而遗漏迁移。
- 本轮后期改动没有重启后端/重新跑真实生成。前端开发服务会读取当前工作区；浏览器看到的历史生成结果仍属于旧generation，不会被新代码自动重算。
- 已定位并修正代码中的后台Review origin丢失、确定性端口/落位的写入依赖波次适配；**最新全量生成→采用→CMDB实际落库尚未验收**。不要把小型共享适配集成测试当作本轮大方案端到端通过。

### 端接与采购必须先解决的事项

1. `planning/engine.go:network`中`add`遇到已占用端口直接return，调用方仍递增cursor并标记found。重叠模式/端口占用时可能静默漏连接；应让实际添加结果决定成功和数量。
2. 当前网络展开以角色和最高速率端口集合为主，Leaf固定半数downlink/半数uplink并遍历上联；需对照已选Pattern和真实下联需求核对，而不是把所有可用端口自动当成连接需求。`network_group`/设备用途隔离及双平面不能由页面标签代替实际分配规则。
3. 当前直连候选按设备电气笼口与线缆接头匹配，**没有完整光模块→光纤组合的选择与计量**；OSFP与MPO不是相同层级接口。不能把一条光连接需求直接认作一根普通直连线，也不能将2×400G模块当原生800G。Breakout采购单元、分支端点和CMDB双端Cable必须分别解释，不能伪造三端Cable。
4. 当前采购草稿已开始保留未匹配连接数量、候选SKU/标准长度与显式选择，但仍需上述连接/组件口径校正。不得宣称现有SKU数量覆盖完整BOM。型号/兼容缺项不应阻断有效设备和落位结果。
5. 先前统一柜内长度区间未使用逐设备U位，且曾将SKU标称长度写到实例`cable.length`。当前工作区已改为U位/高度区间、柜体几何、出线方向及项目跨柜路径的**规划估算区间**；标称长度不再当现场实测写入。此改动只做了定向单测，真实工程合理性未完成验收；用户最新要求先停止继续长度优化。
6. 结果表先前共用不合适的通用列、需求逐实例呈现、资源信息不足、采购漏未匹配需求。当前工作区已改分业务列、设备组需求、资源字段和候选采购，但**最新UI未完成浏览器验收**，不能称已全部修复。

### 实际已做验证及边界

- 最新Go Kickoff/CMDB/httpapi/client测试、规划域测试及TS/Vite构建通过；空库goose到57，共享交互适配/原资料Review-Commit/项目模式集成测试通过（约30.9s）。这些证明编译与受测行为，不证明本轮端接规划正确。
- 既有截图`docs/qa/kickoff-interactive/`是中间版本1440/1920页面证据，**不是当前结果表或端接逻辑的最终验收截图**。
- QA项目`6fe868d2-b290-43df-a160-9870d58ab0ff`，名称`Interactive engineering QA 2026-11-14`；plan `e6954efd-515f-4052-9a3d-54b7c876db95`。旧generation `01a1da8e-b302-7c49-afd0-62677ebc0f25`、staging import `c5121500-e028-48e5-a917-0e6474136c6d`保留。64B300/24SN5610/4SN2201/16柜为明确QA输入；旧结果92设备/1088连接不是正确性结论。此前后台采用失败，尚未完成该方案CMDB提交/Release验证；不影响用户原项目。
- 不重新运行Skill资料识别、不重绘冻结Topology、不扩展其他模块。**等待用户下一指令后，先修端接规划及采购语义，再针对一次完整实际方案验收；不要继续围绕长度做局部优化。**


## 交互式工程开局：第5项型号资料补充 — 2026-11-14

**已在当前开发环境发布27个精确配置Revision（8个原配置补充版本、19个新配置），549条字段来源全部approved。仅补目录数据，不交付完整交互式开局，也不改变冻结CMDB/Topology契约、现有资产绑定或资料导入流程。** 本节接续下方前四项；其“第5项仍待补齐”为历史状态，当前以本节及任务书§0.6为准。

- 可复现数据：`keel-v2-master-spec/04-cmdb/catalog-seed/planning-model-enrichment.json`；受控扩展Schema：`planning-model-extensions.json`；发布ID、证据数、预览、保留核对及未知项：`planning-model-publication.json`。复用`publish-implementation-models.py`的可选数据文件参数，默认旧数据集/执行方式不变。使用既有强类型规格、Expected模板及受控型号扩展，无API/迁移/生成客户端变更。
- 服务器：DGX H100/H200/B200/B300补电源数量/冗余和有来源的storage/in-band端口能力；SN5610区分900W被动线缆与2080W满光模块**典型**口径，不当作最大/实测值。DGX GB200/GB300补约120kW的明确参考条件、8个33kW电源架/48个5.5kW电源；另列Enterprise GB300 RA最大142kW配置，不混合其每Tray一个DPU与DGX每Tray两个DPU。Expected组成仍为平面模板，不创造实际组件/PCI关系。
- 新配置：BlueField-3 B3240精确OPN；Eaton SR48UBDP/SR52UBDP具名机柜（外形尺寸、19英寸安装宽度、额定静/动承重）；PDUMH32HV/PDUMV32HV（2U/0U、单相电压/额定输出、C13/C19数量）；9PX3000IRT2U UPS。通用48U/52U容量模板未改。新增5种长度Cat6 OOB线、3种200G AOC、2种800(2×400)G分支DAC、2种IB twin-port DAC；NS400补版本限定的兼容记录。能力/采购分支不等于现场端接，不自动创建三端Cable。
- 厂商HTTP集合当前只有GET；按既有目录seed规范执行`planning-manufacturer-seed.sql`只增加Eaton参考身份（幂等不覆盖），没有增设管理API。其余Schema、型号、配置、候选Revision、审核、发布均调用现有授权CMDB API，候选→pending_review→published，未绕过Domain Service。发布器支持独立数据集、精确variant复用、字段来源及UTC时间等价核对。
- 验证：27组受控扩展JSON Schema校验；27个实际API发布/精确Revision回读和Expected展开预览，无blocking；549证据approved；12个初始已发布Revision及本次8个based_on Revision内容未变；型号绑定历史456条，前后hash均`e83216fe4b1d4c5570b4ba85b916d472`。无前端修改，未做浏览器截图/全库性能测试或重跑识别。临时会话已删除。
- **继续保留未知：** B300官方同页PSU 3.2/3.3kW冲突、不明PSU/电源架FRU、未公布的typical、H100/H200精确存储网卡笼口、机柜42/45英寸净深冲突及NVL72外形。兼容性只在引用的SKU/固件/模式内有效，不宣称全产品矩阵。现场Feed/相位/已有负载/预留/电源接线/路径仍由项目资源输入；不把型号额定输出当现场可用容量，不以未知阻塞其他已知规划。

## 交互式工程开局：前四项后端依赖接入 — 2026-11-14

**当前范围已完成：共享核查/入库适配、规划Skill、有限Reference/Pattern、正式Topology Release接线。不是完整交互式开局产品交付，不自动开始三阶段前端或联合优化器。** 下方可行性审查为历史；当前入口为原任务书v1.6.2 §0.5。

- 正式Kickoff OpenAPI **1.3.0**；新增5个交互式路径（patterns、plans创建/读取、proposal、candidates），其余复用原Review/Commit。生成Go/TS及HTTP服务类型同步；Proposal运行Schema由`generate-interactive-proposal-schema.py`从机器契约派生并纳入漂移检查。
- 迁移**54**仅增加Kickoff origin/snapshot/计划/建议历史/不可变Release/回执及新AI任务路由，不改CMDB/Topology模型和HTTP契约。已有资料/任务默认source_import/file；新路由复用当前已配置Kickoff主模型，不改变旧任务路由。新来源为真实S3 JSON快照，服务端签发JSON Pointer证据，绝不伪装为已扫描Excel；原文件扫描校验保留。
- `interactive.go`按项目模式与持久Import origin复用Resolver/审核/采用/原批量入库（候选与证据COPY≤200/批），原上传/解析入口仍拒绝交互式项目。资料列表不混入交互式计划，显式稳定ID读取/共享任务保留；前端页面未改。
- `skill/planning.go`/`engineering-patterns.json`：任务interactive_engineering_plan、固定Pack逐平台检索、精确型号摘要、结构化Proposal、本地Schema/适用性与网络技术校验、手动降级；版本和Provider/Model/证据引用保留。5参考/6模式只提供有限结构与确定性展开，未知容量不生成，NVL72内部域沿冻结缺口，不声称完整官方架构组合均覆盖。
- `releases.go`实现现有Topology发布/读取/状态/回执契约，绑定readiness/scenario/Revision、成员hash和授权警告；Reader在main装配，复用查询已加载manifest。准备态不要求发布、不混latest；Fabric/Provision尚无正式生产者，不伪造发布或消费。回执为内部可信服务，成功查询不等于独立验收；远程RetryDelivery未注册则503。状态在不能证明上游未变时返回unknown，不伪造current。
- 验证：独立空库54；`TestInteractiveSharedCommitAndRelease`真实HTTP→CMDB→正式Release→Topology通过（含跨项目、错Revision、重复请求/回执）；原`TestReviewCommitTransaction`25.14s及`TestProjectModeChoice`通过。`TestScopedGateway`两种协议的本地Provider仿真包含新任务Pack/origin绑定通过；没有调用真实外部模型。目标Go包/TS/OpenAPI lint通过（14原有warning）；20k端点规则展开仅单元规模验证，不宣称联合优化器或生产SLO。
- 开发库迁移54，确认无queued/running Kickoff任务后重启backend；未重跑识别、未修改任何用户工程事实。下一步按用户指令开发完整交互式能力；第5项型号精确资料仍独立保留，不无故扩大当前任务。


## 交互式工程开局任务书可行性核对 — 2026-11-14

**本次仅评估与任务书澄清，未开始开发。** 实际任务书位于仓库根目录`Keel-Kickoff-Interactive-Engineering-Taskbook.md`，设计包内未找到同名文件。原件v1.6.1 §0保存冻结字段映射、算法/交互修正和依赖；产品仍为三个用户阶段、六个实现片段。

- 现有项目互斥、型号/模板/Revision、Planning Topology可复用；交互式内部上传资源文件不能走source_import模式。必须适配`scope`、文件绑定的Review/Commit及可信证据；不删除互斥、不假造文件/证据。
- Runner白名单/提取Schema与Gateway的ImportJob绑定尚不支持interactive_engineering_plan；Reference/Pattern结构化规则尚未实现。这些是本任务必需开发，不是新Agent/模板管理产品。
- 只读查询确认当前激活官方Pack为32源；已有尺寸、不同功率口径、线缆长度等资料，不能据此声称完整PSU/Feed与兼容矩阵已经具备。缺项按设备组/计算项降级，任务不改型号库。
- Release当前仅契约：Kickoff未注册发布/读取路由，TopologyRelease未装配。若最终宣称Review/Commit/Release闭环须补现有契约实现；固定Revision准备态消费可继续。
- 未修改API/生成客户端/数据库/前端/Skill；未调用模型、运行性能测试或写入工程数据。待用户后续开发指令，不自动进入实现。

## Kickoff 开局方式入口与项目互斥 — 2026-11-14

**当前基线：一个项目只能确认一种开局模式，持久保存且不可切换。** 用户明确修订上一版入口语义；本节取代`ecef3d2`中“仅导航/可自由切换”的记录。不是浏览器状态，也不是部署/导入任务的initial/incremental选择。

- `/projects/:projectId/kickoff`二选一：智能资料导入`source_import`，交互式工程`interactive_engineering`。首次点击有一次明确确认；已选入口可继续，另一卡片显示“已冻结”与原因。交互式流程仍待用户任务书，确认前明确提示尚未接入；不提前建设其业务。原资料概览聚合在`/kickoff/sources`，上传、识别、场景、任务及旧import/view深链保留，未清理既有工程数据。
- 正式Kickoff OpenAPI **1.2.0**：新增`GET/PUT /kickoff/mode`，使用会话＋X-Project-ID和既有import.read/create；项目原子选择，同模式重复请求保持原选择人/时间，异模式409 `KICKOFF_MODE_CONFLICT`。没有模式切换/解锁API；已有项目读/写授权、归档只读及审计保留。已同步聚合契约、Kickoff Go Client、HTTP服务类型和TS，未修改Flows、CMDB、Topology正式契约。
- 迁移**00053**增加`kickoff.project_mode`（project_id主键、mode受控值、selected_by/at）。已有source_document/import_job的项目按最早资料记录自动归属资料开局，历史任务不重跑。兼容旧资料客户端首次授权资料写操作原子选择source_import；已选交互式后，直接调用上传/导入/审核写接口也被服务端拒绝，不能仅靠前端disabled。未来交互式写路径必须复用同一模式约束，不能绕开模式域服务。
- Layout在错误/未选模式时把分支深链带回入口；共用场景/任务页不复制。mode查询按项目隔离，409重新读取服务端结果，项目切换重新挂载选择组件。交互/状态映射追加在原`05-kickoff/06-ux/UX-INTERACTION-STANDARDS.md`，只提交本次追加，保留用户既有未提交内容。
- 验证：独立空库goose至53；`TestProjectModeChoice`真实HTTP与数据库并发20请求通过（两个模式各10次，10成功/10冲突），包含同模式不改时间、相反模式拒绝、上传API绕过、未知项目及归档只读。定向Go测试、TS、Vite生产构建、ESLint和Kickoff OpenAPI lint通过（14条原有warning保留）。生成客户端由正式OpenAPI生成；非本任务路径/原Schema语义保持。
- 真实浏览器1440×900/1920×1080证据`docs/qa/kickoff-mode/`：test-b300历史资料归属、冻结卡片/路由拦截、新QA项目确认交互式、刷新持久、另一模式/上传API409、同模式重放和中英文通过，无pageerror。QA项目`28bda322-9182-4ea9-9acb-1976e0812bb0`保留，仅选择模式，无资料识别/CMDB写入；临时会话清理。
- 部署：确认无queued/running Kickoff任务后当前开发库迁移至53，backend重启成功、Vite生效。不解冻Topology，不增加型号/事实门禁，不把本次必要的双流程互斥扩展为其他防御规则。

## Flows 功能收口交接 — 2026-11-14

**状态：当前授权范围已完成（100%）；正式 Flows HTTP 2.2.0，Kestra OSS 2.0.7，实现锚点 `29048a0`。** 当前入口以本节为准，下方 Flows 阶段一/二/三和 authoring 记录仅保留验收演进，不再执行其中“等待下一阶段”的历史指令。此状态不是未开发 Fabric/Provision 业务的完成声明，也不额外授权扩展功能。

- **接入入口**：`contracts/FLOWS-API-BASELINE.md`，已记录全部49个正式操作（含5个旧兼容代理）、请求/成功响应Schema索引、项目/RBAC、固定版本/幂等/并发、执行ID与回执、AI、文件和已知边界。正式可执行来源仍为`contracts/openapi/flows.yaml`，由`contracts/openapi/openapi.yaml`聚合；不另建平行契约。Go Client `services/api/internal/flowsclient/generated.go`、服务类型`services/api/internal/platform/httpapi/generated.go`、TS `packages/api-client/src/schema.d.ts`及`packages/contracts/{flows,openapi}.json`保持2.2.0基线。
- **已完成能力**：React Script-first Studio（Monaco/YAML/Inspector/ELK、原文AST、校验/Diff/Revision）、执行中心（固定版本/TaskRun/日志/输出/文件/Loop子执行及动作）、Namespace文件/固定脚本引用、Job Definition/Flow Binding/Keel Execution和两领域共用Auto Jobs；统一项目权限与审计。四项修复（保存后运行语义、二进制原字节、草稿保留、脚本字段映射）及带上下文/历史/四模式/建议卡/Diff/应用撤销的Copilot已交付。模型只建议，不自动保存/运行。
- **业务接入边界**：Fabric/Provision后续使用Auto Jobs正式接口，不能直接访问Kestra或通过native通配代理拼业务API。当前注册`fabric.adapter_check.v1`/`provision.adapter_check.v1`仅是实际跑通的适配验收任务；真实业务Schema/Flow/后置校验由后续模块实现。保留`business_status=not_evaluated`，Flow SUCCESS不等于业务验收。非空配置Artifact仍无生产者，不能宣称端到端业务交付。
- **验收证据**：`docs/qa/flows/stage1/`、`stage2/`、`stage3/`与`authoring-fixes/`；实际SSH、固定Flow/文件版本、双目标Loop、两个Auto Jobs领域、同键重放/异载荷409、项目权限及React浏览器和两轮真实AI均有记录。最新6项专项测试、Flows/Client/httpapi Go测试、TS/Vite/ESLint、OpenAPI及Go/TS实际生成漂移检查通过；本次文档收口只核对现有契约/实现/链接，不重复运行时验收。
- **保留限制**：未实施候选仍只在`contracts/openapi/proposals/flows-workbench.yaml`；原Vue不再挂载，native定义写入关闭。Namespace上传约48MiB原始内容/64MiB请求，不是大型介质流式服务；草稿/会话为浏览器session存储；依赖图不是固定Revision快照；Monaco/ELK大分包及Library引用构建提示、生产并发SLO未虚报消除。详见contracts接入基线§6。
- **后续纪律**：保留当前项目路由、API、技术路线和已验收交互；按后续明确任务修缺陷或为真实消费者兼容扩展，在原OpenAPI同步版本和生成客户端。当前不启动Fabric/Provision业务，不改冻结Topology/CMDB，不提交用户原有未提交文件。


## Topology 模块最终冻结交接 — 2026-11-13

**状态：FROZEN；用户明确冻结。实现锚点：`a8fe18c`；原冻结Topology OpenAPI：`1.5.0`；Rack Consumption Contract：`0.2.0`；2026-11-16用户授权Room兼容扩展至`1.6.0`/`0.3.0`，见置顶记录。**

本节是Topology唯一当前交接，已合并30条独立阶段记录。当前五工作区的Planning代码、API消费语义、交互与视觉作为后续开发基线保留。三个生命周期的边界保留，未来Fabric/Provision富化及明确登记缺项不伪报交付；本地1120连接样例不代表万级/并发生产SLO已完成。原2026-11-13冻结动作仅合并文档；2026-11-16用户授权的Room兼容扩展及实际验收以置顶记录为准，不启动其他工作区或未来生命周期开发。

旧记录中Mock默认、`paths:{}`、全量前端排空游标、`11f90df`整版回退、旧API版本、Stage A等待再次确认以及历史“继续开发”指令均不再作为执行入口。`11f90df`仅为历史视觉参照，不是当前恢复目标。保留在下方的CMDB/Kickoff历史属于其所属模块，不覆盖本节；完整历史可从`a8fe18c:HANDOFF.md`追溯。

### 1. 权威文件与版本定位

| 内容 | 当前唯一依据 |
|---|---|
| 正式HTTP | `contracts/openapi/topology.yaml`1.6.0（原冻结1.5.0+Room空间兼容投影）；聚合入口`contracts/openapi/openapi.yaml` |
| 生成客户端/服务类型 | `packages/contracts/openapi.json`、`packages/api-client/src/schema.d.ts`、`services/api/internal/platform/httpapi/generated.go`；独立Topology Go Client实际生成/编译已验证，临时产物不入库 |
| 统一消费/范围/计数/窗口 | `contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md`§12–17；§14机柜、§15布线/追踪、§16 BioFabric、§17 Global/Network |
| 机柜完整消费 | `contracts/consumption/RACK-CONSUMPTION-CONTRACT.md`0.3.0（Room空间见§14.2），§12明确缺项、§14实施、§14.1 Demo画布/端接；`RACK-CONSUMPTION-FIELDS.csv`585字段行（原571行+14个空间投影；G04规划读取已补，测绘仍缺） |
| 专业产品及视觉 | 设计包`10-topology/topology.md`、`rack-visualization.md`、`TOPOLOGY-FIVE-WORKSPACES.md`与适用实施章节；全局Design System/Component Stack仍约束共享tokens/组件，不取代专业可视化方法 |
| 实际交付/差异/截图 | `docs/TOPOLOGY-DATA-REQUIREMENTS-AND-DELIVERY.md`§17–20；`docs/qa/topology-cabling-trace/`、`docs/qa/topology-overviews/` |

以上设计路径相对`keel-v2-master-spec/`（除已写明根路径的文件）。没有单独归档的`topology(1).md`，不得声称已读或从文件名猜内容。用户设计源`topology.md`、`rack-visualization.md`当前存在于工作区但尚未被Git跟踪；本次不擅自收录用户未提交文件，原件必须保留。哈希用于定位当前原件，不授权覆盖后来用户修订。

### 2. 五个工作区冻结行为

| 工作区 | 必须保持的已落地行为 | 主要前端入口 |
|---|---|---|
| Global | 最低默认密度、真实位置/Rack轮廓及资产摘要；选择后Server×Leaf局部矩阵/分页目录；显式开启位置关系束；稳定ID搜索定位/成员下钻。无Pod不造Pod，未知位置保留；默认不查端口/连接。 | `QueryGlobal.tsx`、`LocalOverviewMatrix.tsx`、`overview-layout.ts` |
| Network | 实际CMDB角色/类型驱动的Fabric Flow、兼容语义束、正交通道/角色组边界、服务器按真实Rack展开、完整分页目录；选束→Bipartite/记录表。实际OOB独立可见；不按名称推断网络类型，不强制三列Spine–Leaf。 | `QueryNetwork.tsx`、`overview-layout.ts`、`NetworkMembers.tsx`、`NetworkHardware.tsx` |
| Cabling | Server×Switch等批准双轴及独立分页、精确格成员；BioFabric唯一Port行/唯一Cable列、固定标签/编号、完整成员下钻；Port Panel/Inventory、真实缺端入口及显式分页/可取消CSV。选择端点不偷偷修改集合筛选。 | `QueryCabling.tsx`、`BioFabric.tsx`、`biofabric-model.ts`及专用组件 |
| Trace | 设备/登记Port选择、实际物理Metro段、显式候选分支、起点设备的独立端接树和工程事实表。无连接的登记Port可显示origin/no_record；交换机边界不推导转发；无合格FIB保持逻辑追踪unsupported。 | `QueryTrace.tsx`及专用组件 |
| Rack | Gallery摘要、Spatial/Front/Rear/Dual/Section、Room按需加载；稳定设备树和Asset/Ports/Parts/Fit/Space/Power/Data信息；真实端接引导线及远端Rack/Asset/Port跳转。保留8080 Demo确认的材质/配色/透视/平移/缩放/聚焦/分解/正背面交互，原型假数据不进入生产路径。 | `QueryRacks.tsx`、`RackCanvas.tsx`、`RackInformation.tsx`、`RackRoom.tsx`、`rack-canvas.css` |

机柜比例：原逻辑12.8px/U按1.25等比放大，默认约16px/U，柜宽与设备宽同步缩放；阅读模式允许滚动，Fit是显式概览。短标签不覆盖U标记，完整身份留详情/标题。半U草稿、撤销/恢复/导出、布局、示意3D不写CMDB；示意端口锚点和关联引导线不冒充真实面板坐标或实体走线路径。

### 3. 冻结API及执行边界

全部HTTP路径前缀`/api/v1`，具体参数/枚举/Schema以当前1.6.0 OpenAPI为准，禁止维护平行DTO。

| 查询 | 负责的数据范围/加载时机 |
|---|---|
| `GET /topology/context` | 生命周期/版本/范围上下文。Global/Network用`include_networks=false`，网络目录随其专用聚合返回，不重复执行重查询。 |
| `GET /topology/global` | `summary`只读位置/资产/模板预期摘要；`assets`分页搜索/目录；`relationships`按需局部关系聚合。 |
| `GET /topology/network` | `fabric`角色骨架/按柜展开、实际网络用途/角色/技术范围；`assets`所选范围目录。`layer=physical/logical/operational`分层；缺合格逻辑/运行投影返回明确unsupported，不用Cable冒充。 |
| `GET /topology/subgraph` | 其他视图兼容、固定资产详情和Rack Gallery/Room摘要；不得让Global/Network首屏回到旧全图执行链。 |
| `GET /topology/matrix` | 已定义双轴，行列独立游标和排序；总量先于窗口，选格引用精确成员。 |
| `GET /topology/connections` | asset/port/connection/cable/member_query_ref精确筛选；`view=ports`登记端口及完整连接数，`view=cables`唯一Cable窗口及成员预览；完整证据按选择加载。 |
| `POST /topology/trace` | 固定版本物理追踪、真实起点/候选/断点/边界；不代替逻辑转发证据。 |
| `GET /topology/racks/{rack_id}/detail` | 单柜落位及typed组件/端口/Expected/Mapping等既有分区，按选择及游标读取，不全项目扩展。 |

Global UI48组/位置束8；Network UI80主组/32束（后端主组预算100、束上限48），边界组与交换机预览共享200对象预算，每组预览最多16；目录16/搜索8，Bipartite12或记录25。BioFabric服务端每窗最多24个唯一Cable、每列最多4个成员预览，额外成员可独立分页读取。这些是可见窗口，不缩减任何工程集合总量；计数单位必须区分CI/Connection/Cable/Port及预期/物理GPU。

后端入口位于`services/api/internal/cmdb/`：`topology_query.go`、`topology_projection.go`、`topology_mapping.go`、`topology_cables.go`、`topology_overview.go`、`topology_overview_core.go`、`topology_overview_directory.go`、`topology_network_overview.go`；前端公共上下文/导航位于`apps/web/src/features/topology/`的`Workspace.tsx`、`query.ts`、`state.ts`。

### 4. 跨模块和时态不变量

- CMDB唯一事实源，Topology只读查询/适配/展示，无资产主库，无布局写事实。线缆不作为需机柜落位的设备；确认的Planning双端关系不因缺型号、几何或未来观测而被额外门禁阻断。
- 账号→项目工作空间；统一`/projects/:projectId/topology/{global|fabric|cabling|trace|racks}`与共享请求范围适配器、服务端授权。内部Tenant所有权不变，不暴露租户选择作为工程入口。
- 所有相关请求绑定同一CMDB Revision/Snapshot、适用Release和事实层；授权版本/Project/Deployment/root/filter/window进入cache/cursor/member绑定，旧响应取消或丢弃。项目准备态Planning可绘制，不要求先发布Release或完成后续生产者；显式Release读取仍需所有者正式reader，缺失不能fallback latest/假发布。
- 稳定CI/Port/Connection/Cable/Rack ID跨视图；URL恢复选择/范围/筛选/版本，站内return_to不嵌套；成员始终保留创建时网络/root范围，不被新页面默认平面覆盖。最多一个统一对象/证据面板；Escape关闭并恢复焦点。
- 模型号规格/Expected模板、项目实例Planning、实际Observed/Verified分开。确认实例/固定Revision优先，不用旧候选或型号默认覆盖准确来源；型号仅辅助富化，不由模板猜实际NIC/cage/Breakout/速率。
- 聚合只合并同范围/事实层及兼容角色组/介质/连接类型，完整成员可追溯；不同用途/矛盾端点不混为健康网络。线宽/标签只表示记录数，A/B不等于流向；角色组边界、走线汇合不新增实物设备。物理Cable不证明VLAN/VRF或转发可达。
- 三周期保持一个事实源：Kickoff规划、Fabric网络实施、Provision实际装机逐阶段富化；当前冻结Planning，后续生产者只作未来依赖记录，不把planned重标as-built，不用上一周期冒充下一周期，不代替Acceptance。
- 窄列/必要section一次读取、先分页后富化、精确集合计数；Global默认不扫描Port/Connection。迁移00048只添加Revision/section相关统计并ANALYZE，非领域模型扩建。禁止前50条截断或浏览器全量下载来伪装性能。

### 5. 已验证证据与运行边界

- 按各已完成切片保存验证：Go cmdb/httpapi编译/测试、Go/TS实际生成、独立Go Client编译、23个Schema正反例、TypeScript/定向ESLint/Vite build；Rack真实交互/空与403/DPR2专项，Cabling/Trace API/UI、BioFabric语义、Global/Network布局及真实浏览器专项。不是本次冻结重新跑过全套测试；也不声称所有未来状态/权限撤销/超时注入已覆盖。
- 1440×900和1920×1080真实桌面流程涵盖端接成员/分页、矩阵、OOB、服务器按柜展开、固定Revision/刷新、Sidebar跨视图、Rack正背面端接与远端/Trace跳转、草稿/导出、Room选择。使用现有真实API，无生产路径Synthetic Fixture；测试会话/密钥不入Git。
- 代表性test-b300 Revision：`ae6d29df-5f7b-4470-a940-fc9ed708c818`，20Rack、64Server、30Switch、2240Port、1120Connection；未分类物理范围1024、OOB96。数字是当前样本，不能硬编码成通用模型/查询或客户必须满足的条件。
- 样例SQL计划Global约16ms（无Port/Connection扫描）、Network约138ms、按柜展开约92ms；12设备目录约221KB→26KB且补齐实际Rack名称。较早关联查询约1847→54ms，BioFabric24列约221–318ms/155KB。这些不同查询的本机测量不可当同一请求P95或生产SLO。现有前端大chunk警告、峰值内存/独立GPU绘制耗时/万级并发验收未被宣称解决。
- 修复并保留：Rack草稿/撤销/窗口挂载与来源选择、正背面精确端接、Room DPR/选择、真实项目路由/返回、BioFabric列语义/固定标签、按柜展开SQL500、目录证据过载及落位标签、跨视图成员范围、翻译资源、宽度观察与列表页脚重叠。具体回归见原交付§17–19，不重复全CMDB/GPU模型审查。

### 6. 保留缺项：记录，不作为Planning门禁

| 所属来源/能力 | 后续边界 |
|---|---|
| CMDB上层位置投影 | 当前Captured Revision无正式DC/Region/Pod层级投影；按已有Rack/未知位置绘制，后续由CMDB兼容补齐，不从名称/邻居猜。 |
| Fabric/Network Plane/rail与逻辑/运行投影 | 当前用途/角色/技术范围不是正式Fabric身份。VLAN/VRF/VNI/Subnet/ASN、LLDP/FDB/ARP/FIB/Freshness须有权威来源和版本；当前unsupported保持，不伪造逻辑可达/健康。 |
| 实际几何与空间 | 实测深度/导轨/Room坐标、full_depth/0U、实际面板锚点/Breakout等沿Rack契约§12；型号几何不冒充现场测量，示意空间明确其边界。 |
| 工程硬件与供电读侧 | 完整MIG/安装固定读侧、供电Outlet端接、通用Freshness/Confidence/ChangeSet、明确patch-through等沿原契约缺项；模板/额定功率不当实际组件/负载，缺介质/技术保持未知。 |
| Release/Receipt及后续生产者 | 正式Release reader装配、发布/消费回执的所有者闭环和Fabric/Provision资格证据另行集成；不把准备态样本当已发布Release，不扩大当前任务。 |
| 设备详情入口 | 仓库无独立命名`NetworkDeviceDrawer`，当前复用唯一Workspace对象/证据面板；不要再造第二套抽屉。 |

补录优先填权威CMDB已有字段/型号Revision；区分项目没有数据、领域/契约缺项和消费者适配bug。缺项沿原Rack契约§12/交付§19更新，不建立第二套模型/规范，不要求用户逐条填模板可复用信息，不用过期检查覆盖固定版本。下方Kickoff规则版本历史不是重新执行旧门禁的指令。

### 7. 后续修改方式与提交定位

收到用户新任务后，仅修改受影响的业务链；不因模块冻结重复全库一致性审查、不自动重启Phase5、不自动开发Fabric/Provision或重做已确认页面。缺陷/性能改动保持现有语义，兼容富化由相应所有者提供；必要API修改在原OpenAPI版本化并同步生成客户端和受影响真实消费，不能偷偷改冻结CMDB核心、另造API/DTO或添加新的展示/入库限制。纯文档/样式无需重新生成接口或重跑无关测试。

定位提交：`774df48`查询/机柜基础，`ae58c3e`Demo画布/端接，`512cf73`等比尺寸，`ec2a2b4`机柜bug收口，`f6a0d1a`布线/追踪，`2750769`BioFabric，**`a8fe18c`最终实现基线**。这些提交用于定位，不授权reset/revert/覆盖用户改动。冻结文档提交另行记录于Git历史，不amend实现提交、不push。

### 8. 冻结定位哈希（SHA-256）

| 文件 | SHA-256 |
|---|---|
| `contracts/openapi/topology.yaml` | `1a17106008561199b4e839e2b3dd729f8d31c378b02f45a5497c89bc871bfc03` |
| `contracts/openapi/cmdb-facts.yaml` | `dc4fd1b40cfa8e5db13d31f4e731e5c827e2decdcb0b53040bd138c59f7ce7c9` |
| `contracts/consumption/RACK-CONSUMPTION-CONTRACT.md` | `2448bd638b93d66b87452d2ae82c5459457209c3a11a82c2cf24aae4d67ec983` |
| `contracts/consumption/RACK-CONSUMPTION-FIELDS.csv` | `44fa8aa82ae61f75942f4d1410d12fa7e51310678d71edf6ffb30e321627c57f` |
| `keel-v2-master-spec/10-topology/topology.md` | `ad6a8488317ff36f7a39ad2356f41363314ac93bef6147143dd10883d6fe2628` |
| `keel-v2-master-spec/10-topology/rack-visualization.md` | `273ba68863dd951aa944005bdf1b049ac3c6c9e5f3d5f736215cc1648d2e277e` |

---

以下保留其他模块及CMDB/Kickoff关联历史，仅用于其所属模块追溯，不覆盖上述Topology最终冻结交接。

# Phase 0 交接

日期：2026-11-09。范围：`CODEX-PHASE-0-TASK.md`，没有实现 Phase 1 登录/Admin 或后续业务。

## 已完成里程碑

- 在 `/home/ubuntu/work/keel` 初始化独立 Git 仓库，避免继承 `/home/ubuntu` 的仓库范围。采用规范 `apps/services/packages/db/contracts` 结构；旧本地 `backend/`、`frontend/` 脚手架未读取业务实现，保留但不使用。
- OpenAPI 3.1 根与 platform/project/cmdb/kickoff/topology 模块，TS 类型/openapi-fetch 与 Go 接口生成、sqlc 生成、漂移校验。
- Goose 空库迁移启用 btree_gist/pg_trgm，创建 `platform.secret_record`、`kickoff.job`，无业务种子。
- SecretStore AES-256-GCM、身份 AAD、版本元数据、轮换与缺 key 行为；开发 S3 凭证 bootstrap 后由密文库读取；无 secret read-back API。
- AWS SDK v2 S3 适配器，单对象流式读写、SHA-256、大小限制、短时 presign。
- Kickoff 专用 worker：import/projection allowlist、SKIP LOCKED、租约 token、checkpoint、幂等冲突、有限重试和取消；默认无业务 handler。
- JSON/OTLP 双写日志、请求/trace ID、脱敏、健康/就绪；API -> Collector -> Loki 实际关联验证。
- 官方 shadcn sidebar-07 + Radix、共享 tokens/AppShell、真实服务状态、未选择 Tenant/Project/Deployment 状态、双语与错误重试。1440/1280/1024 UI 验收。
- 仅更新 `keel-v2-dev-*` 前后端和 Collector，保留所有开发数据卷；其他项目容器未操作。
- 固定 MinIO commit 的 Docker 源码构建成功，独立临时容器 `--version` 启动检查成功；未替换已运行的 MinIO。
- 本地 CI 同项检查通过；GitHub Actions 已配置，未配置 remote，未执行远端托管 CI。

## 契约与 Schema

新增 `GET /api/v1/health`、`GET /api/v1/readiness`，公共探针不含租户数据；兼容容器探针 `/healthz`、`/readyz`。错误为 code/message/details/request_id。其余模块 specs 暂无业务路径。

`00001_foundation.sql` 创建基础 schema/表与扩展；`00002_secret_identity.sql` 增加 secret purpose/scope/owner 唯一约束。sqlc 仓库来自 `db/queries/secrets.sql`。

## 实际执行与结果

```sh
npm ci
npm run api:generate
npm run api:lint
./scripts/generate.sh
./scripts/check.sh
./scripts/test-integration.sh
./scripts/dev-up.sh backend frontend
npx playwright install chromium
npm run test:ui
python3 scripts/check-logs.py
curl -fsS http://127.0.0.1:8082/api/v1/readiness
docker build -t keel-v2-dev-minio-buildcheck:phase0 -f infra/dev/docker/minio.Dockerfile .
docker run --rm --network none --name keel-v2-dev-minio-buildcheck keel-v2-dev-minio-buildcheck:phase0 --version
```

- `check.sh`：Prettier、ESLint、TypeScript、Redocly、生成漂移、gofmt、go vet、Go race tests、Vite production build 通过。
- 空库运行两条 migration 成功；临时测试库由脚本自动删除。SecretStore roundtrip/轮换/身份隔离/防篡改/缺 key；MinIO put/get/head/delete；worker 同时抢占/重复投递/失效租约/checkpoint/取消/有限重试；探针错误及日志脱敏通过。
- Playwright 4 条通过：3 种宽度各自验证双语、刷新持久化、侧栏操作和无水平溢出；额外验证 503/重试恢复。截图在忽略的 `test-results/`；已人工查看 1440 中文与其他布局截图。
- 就绪返回 database/storage/secrets/logs 全 available；Loki 按 request_id 查询能关联本次 API 请求。

## 限制与下一步

- Phase 0 没有登录/角色/上下文切换接口；后续调用 SecretStore、存储或 jobs 的业务服务必须先完成授权。worker 没有实际文件解析或投影 handler，不假报任务成功。
- multipart 上传、审计业务事件、Admin 管理入口属于后续消费阶段。
- 固定 oapi-codegen v2.4.1 对 3.1 发出兼容性 warning；当前 schema 生成、编译及契约 DTO 测试正常，不降级 OpenAPI 源文件。后续 3.1 特有 schema 需验证支持度。
- 生产端点、最小权限凭证、TLS、主密钥托管/轮换作业、日志保留策略尚未提供；本地值来自已有忽略环境文件，未写入 Git。
- 下一步在获得 Phase 1 授权后实施 Login/Admin/RBAC，并按依赖矩阵接入 SecretStore 与 AI Provider/Gateway。此任务到 Phase 0 停止。

提交前发现用户新增阶段文档路径索引，保留为工作区改动，不混入 Phase 0 工程提交。原始规范文件作为新仓库的输入基线纳入版本控制。

## Phase 1 进行中 — 2026-11-09

已获得 Phase 1 开发授权；用户明确要求暂不启用外部 AI，仅完成实现与本地协议测试。继续使用 `keel-v2-dev` 环境，不涉及旧实现。

- 已新增身份/RBAC、Admin 配置和 AI Gateway 的主体实现，以及迁移 `00003`–`00005`。这些工作仍待整体验收，不能标记 Phase 1 完成。
- 空库迁移、Go race 集成测试通过：bootstrap/密码轮换、CSRF/Origin、租户隔离、最后管理员保护、审计不可修改、会话撤销；AI 默认禁用、策略撤销、回退、超时、输出 Schema 与预算拦截。
- OIDC 本地模拟服务验证 PKCE、签名、nonce、受众、浏览器绑定、单次 state、显式身份映射及 Provider 禁用。测试使用合成凭证和临时数据库，没有访问真实 IdP 或模型服务。
- 修正模型测试 Schema 的 Go typed slice 问题；Gateway 预算包含 Schema、系统提示词和消息开销，保留 Provider 上报的实际使用量。新增成员返回真实成功确认，不再返回虚构角色绑定 ID。
- OpenAPI 生成工具升级至 oapi-codegen v2.8.2，以支持 3.1 nullable schema；生成成功。OIDC 的合法 302-only 响应仍触发生成器“缺少 2XX”提示。
- 待完成：角色绑定查询/撤销和租户角色管理 UI 闭环、页面操作权限对齐、Admin 集成验收、登录后的浏览器验收、最终文档与可独立验收阶段提交。当前估算约 60%，以验收项为准。
- 用户修改的 `AGENTS.md` 与阶段规范保留在工作区，不混入工程提交；`.env.bootstrap`、密钥和临时日志不纳入 Git。
- 本轮补充验证：前端 lint/TypeScript 无错误（两个库兼容提示），production build 通过；Playwright 登录入口 3 条通过（两种宽度、未登录重定向、错误凭证）。原 Phase 0 shell 用例仍需迁移到认证后执行，尚未跑全套 UI。
- 前端 workspace 的 `node_modules` 加入 `keel-v2-dev-web-node-modules` 独立卷，解决容器 root 写入宿主 Vite 缓存导致本机构建 EACCES。重新启动后 backend/frontend 及依赖健康。

## Phase 1 实现与协议验收 — 2026-11-09

本节取代上方进行中的百分比记录。按用户授权完成 Login/Admin/RBAC 和 AI Provider/Gateway 的实现与本地协议验收；外部 AI 保持关闭，不把真实外部服务联调计为已完成。

### 交付范围

- 身份：Argon2id 本地登录、一次性 bootstrap/强制改密、HttpOnly Cookie/CSRF/Origin、限流、退出和会话撤销、受控邀请接受/防重放、租户切换与查询缓存清理。
- 权限：内置权限目录/保护角色、平台/租户角色 CRUD、作用域绑定查询/授予/撤销、最后管理员并发保护。Project/Deployment 仅提供授权边界和测试端口，真实业务实现留至 Phase 2，默认拒绝访问。
- Admin：租户、用户、身份绑定、会话及成员关系、租户角色管理、审计筛选与安全差异、平台日志、分组设置、S3 配置/测试、OIDC 配置/测试/启停；所有集合接口使用游标分页，远程选项支持检索/翻页。
- OIDC：发现、Code + PKCE、签名/issuer/audience/nonce/browser-state 校验、显式 subject 绑定；拒绝未绑定身份、回放和禁用 Provider。失败记录不包含回调凭证。
- AI：Provider/Model 配置与加密凭证、能力测试、任务路由、租户默认关闭与主动授权、调用前策略/版本重查、保守预算预留、超时/单次协议降级/主备回退、严格 Schema 输出验证、使用追踪；无工具调用、文件直传或公共推理 API。

### 文件与契约

- `services/api/internal/iam`、`internal/auth/password.go`、`cmd/bootstrap`：身份/RBAC/OIDC/审计。
- `services/api/internal/platform/admin`、`aigateway`、`egress`：配置、协议、策略及安全出站。
- `apps/web/src/features/auth`、`features/admin` 和共享官方 shadcn primitives：真实管理流程与双语 UI。
- `contracts/openapi/identity.yaml` 与根契约新增 Phase 1 API；TS client/Go DTO/sqlc 产物同步生成。
- `00003_identity.sql`、`00004_permission_seed.sql`、`00005_admin_configuration.sql`；不修改已落地的 Phase 0 schema。
- `scripts`、CI、Playwright、README：bootstrap、空库测试、认证后的页面验收、部署边界。开发依赖卷仍全部限定 `keel-v2-dev-*`。

### 验证记录

- `scripts/check.sh`：Prettier、ESLint/TypeScript、OpenAPI lint、生成漂移、gofmt、go vet、Go race、生产构建通过。
- `scripts/test-integration.sh`：从随机空库运行全部 5 个迁移；身份、邀请防重放、跨租户/项目/部署授权、角色越权、并发最后管理员、会话撤销、审计不可变、OIDC 本地签名协议、Admin AI 测试/启用/失效、Gateway 超时/回退/预算/默认关闭等通过。
- `npm run test:ui`：9 条通过，包括无登录重定向、错误凭证、双语和三种宽度、依赖故障恢复、全部 Admin 页面与用户安全信息、租户创建及租户角色授予/撤销。人工查看租户管理截图，未见溢出或不可用布局。
- `scripts/check-logs.py`：API -> Collector -> Loki request_id 关联通过。
- 非阻塞提示：TanStack Table 8 的 React Compiler 静态兼容提示（本项目未启用 Compiler）；OIDC 302-only 响应的 2XX 提示；前端 bundle 大小提示。

### 限制与下一步

- 真实模型服务、真实 IdP、SMTP 未配置/未联调；模型和 OIDC 验收使用本地合成协议服务。SMTP 邮件重置尚不可用，受控邀请替代邮件邀请。当前保留本地管理员恢复入口。
- 密码最小长度/空闲会话时长固定；会话绝对时长可配置。保留策略字段仅记录部署策略引用，不假装执行 Loki/数据库历史清理。
- Knowledge Pack/Skill、项目业务、基础设施执行不在本阶段。下一阶段为 Project/Deployment；开始前按阶段规范读取其文档。
- UI 验收在开发库留下带 `UI` 前缀的测试租户/角色；会话文件仅保存在忽略的 `.keys/`。真实凭证、主密钥、环境文件不提交。
- 用户自行修改的 `AGENTS.md` 和阶段规范保留在工作区，不纳入本次工程提交。未执行远端 CI 或推送。

## 登录访问地址修复 — 2026-11-09

用户要求不配置访问地址限制。原先 0.0.0.0 监听与固定 localhost Origin 校验不一致，导致通过其他地址登录时返回 403；Vite 字符串代理配置还会默认改写 Host。

- 登录同源校验改为匹配实际请求 Host，不使用 `KEEL_PUBLIC_URL` 白名单；保留 CSRF、Cookie 和跨站请求拒绝。
- Vite 允许任意访问 Host，并显式 `changeOrigin: false` 保留原 Host。
- 登录页面分别提示安全策略拒绝、频率限制和凭证失败。API/数据库契约无变化。
- 空库集成/race、静态检查通过；通过代理模拟 IP/域名 Host 的真实登录与退出均为 200；127.0.0.1 地址下 4 条浏览器登录测试通过。容器已更新，密码未修改。
- `KEEL_PUBLIC_URL` 仍用于可选 OIDC 回调和邀请链接的规范地址，不再限制登录访问地址。

## 退出与登录限流修复 — 2026-11-09

- 账号限流原本累计所有成功登录，开发验收与人工操作共享 admin 的 15 分钟 10 次额度，导致真实用户被 429 拦截。本轮仅清除开发库登录限流记录，恢复访问；成功登录现在清除账号失败计数，保留账号失败保护，代理共享 IP 的总量阈值调整为 15 分钟 120 次，429 返回 Retry-After。
- 退出原本清空整个 QueryCache，导致 SessionProvider 的活动订阅无法及时收到退出状态。现在保留 session 查询并更新为 null，同时移除其他上下文缓存；过期会话收到 401 时也清理前端登录状态。
- 空库集成/race 通过，覆盖连续 12 次成功登录；浏览器真实点击退出、重定向登录页、刷新仍未登录通过；静态检查无错误。退出用例使用独立会话，避免影响并行页面测试。服务端已部署至 keel-v2-dev，密码未修改。无 API/数据库 schema 变化。

## 全局 UI/UX 重建与部署 — 2026-11-09

- 按用户最新要求直接部署到 `keel-v2-dev` 的现有 5174；截图只用于内部视觉检查，不作为最终交付。前端容器健康，监听 `0.0.0.0:5174`，沿用现有访问方式。
- 原有 `KEEL-GLOBAL-DESIGN-SYSTEM.md` 原位升级至 2.0.0；记录公开参考、视觉质量标准、实际 tokens、自托管中英文字体、布局、全部基础组件约束、状态、双语/响应式和验收标准。根 AGENTS.md 增加强制继承，不创建第二份规范。
- 首轮视觉反馈不通过后，重新调整构图、导航密度、字体字重、主次动作、卡片边界与空态。Login 采用 45/55 双栏、等轴工程分层品牌图形、400px 表单和移动单栏；AppShell 使用 248px Sidebar / 64px Topbar；Overview 保持真实 readiness 和工程阶段状态。
- 字体通过实际浏览器定位到系统 fallback 后，改为随工程自托管 Inter / Noto Sans SC 可变 WOFF2、Unicode 按需分片，OFL 许可证随附；无运行时外部字体请求，登录页实测字体传输约 0.4 MiB。
- 共享 primitives 继续基于官方 shadcn/Radix；补齐 DropdownMenu / Alert / Sonner。页面导航搜索、未接入通知源说明、用户改密/退出菜单均可用。租户切换使用既有 API，并从已有查询缓存保留分页中的租户名称。
- 变更范围：`apps/web/src` 的 Login/AppShell/Overview、`packages/ui` 的 tokens/组件/字体、相关依赖锁、UI 回归、全局规范、AGENTS 与本记录。没有 API、OpenAPI、数据库 schema、RBAC 或后端业务架构变更；外部 AI 继续关闭。
- 验收：Prettier、ESLint/TypeScript、production build；21 项真实浏览器回归覆盖登录、退出、Admin 页面、租户/角色操作、4 种宽度、中英切换、移动侧栏、密码显隐、页面搜索、通知/用户菜单、服务 loading/error/ready。内部截图检查桌面与手机布局。保留既有 TanStack Compiler 提示和 bundle 大小提示，不将其当作本轮业务改造理由。
- 限制：通知源、项目/部署仍按既有阶段未接入，未伪造功能、指标或业务实体；既有管理业务页面只继承共享组件，本轮没有扩展其业务。用户先前修改的阶段规范和 AGENTS 其他段落保留为未提交工作区内容。
- 下一步：在当前部署进行产品使用反馈，后续模块继续继承此唯一设计规范与运行基准。

## Phase 1 删除重建：旧实现移除 — 2026-11-09

用户明确要求删除 Phase 1 前后端后按新规范重写。已删除原有 auth/admin/workspace 页面、IAM/RBAC/OIDC、平台 Admin、AI Gateway/出站策略、bootstrap 及其实现绑定测试；移除服务器和前端接入。保留共享 UI、Phase 0 服务、正式 OpenAPI、生成契约、已执行迁移及开发数据库，不删除凭证或业务数据。

本次仅为删除里程碑，**不代表 Phase 1 重写完成**。前端明确显示重建状态；后端回到基础服务入口，旧管理/登录接口应为 404。原有 Phase 1 完成/21 项回归记录属于已移除版本，不能作为新版验收依据。下一步从登录/会话/租户上下文垂直切片重建，再完成租户/用户、角色定义/权限目录/成员授权、SSO、审计/日志、配置及 Provider/Model/Task Routing。外部 AI 仍不启用。新规范与用户其他文档修改保持原样。

删除里程碑验证：ESLint/TypeScript、前端 build、Go test ./... 通过；keel-v2-dev 前后端已重建且健康；基础接口/旧接口移除测试 1 项通过（readiness 200、原 session/users/AI providers 路由 404）。没有执行数据库重置或迁移回滚。新版 Phase 1 的功能与协议验收尚未开始，不能沿用旧版完成状态。


## P1 重建完成与部署 — 2026-11-09

本节描述 `4c6dba7` 删除里程碑之后的新实现；前面的旧版完成记录不作为本次证据。新代码未从旧提交恢复。

### 已实现与契约
- `services/api/internal/iam`：本地登录/会话/改密/退出、租户与成员、用户邀请、角色定义与显式授权、最后管理员保护、OIDC 配置及官方库协议校验、不可变审计。租户边界在服务端校验；平台身份不自动获得项目数据权限。
- `services/api/internal/platform/admin`：系统设置、S3 配置/读写测试、Loki 日志适配、AI Provider 必要连接字段；凭证通过既有 SecretStore 加密存储。后台只读健康检查不产生测试对象，显式连接测试才执行 Put/Head/Delete。
- `apps/web/src/features`：Login/AppShell/Overview 与租户、用户、角色、SSO、Provider、设置、存储、审计/日志页面；共享官方 shadcn Command/Popover、TanStack、RHF/Zod，统一 tokens。修复租户创建时条件读取 RHF dirty 状态导致保存按钮不能启用的问题。
- OpenAPI 仍是唯一接口源；同步生成 TS/Go DTO/sqlc。补充租户角色详情、用户/成员授权列表；租户修改不再要求初始管理员；Role/Binding/User/Tenant 补齐可读名称、说明、数量与实际时间；Audit 增加可读名称、时间倒序及既有筛选参数；ProviderWrite 收敛为名称/地址/key/协议。
- 增量迁移 `00006_phase1_interaction.sql` 增加角色说明、授权时间、配置测试时间及模型未知限制表达。历史授权时间保留 NULL，不伪造。既有数据、凭证和前五份迁移保留，未做重置/回滚。

### 已通过验证
- ESLint/TypeScript、Prettier、OpenAPI lint、生成产物一致性；Go vet、Go race tests；前端 production build。现有 RHF/TanStack React Compiler 提示与 bundle 大小提示为非阻塞警告；OIDC 302 响应导致生成工具的 2XX 提示不应改成虚假 200。
- 随机一次性数据库从零迁移到 version 6，并通过全套 Go 集成测试：登录退出/CSRF/强制改密、失败计数清除、跨租户拒绝、平台不隐式继承项目权限、最后管理员保护、角色版本冲突、审计不可变；本地签名 OIDC/PKCE/nonce/回调重放测试，无外部身份或 AI 调用。
- 审计专项验证 actor 筛选、可读名称、最新优先游标和无效日期；Loki 适配验证原始文本消息及结构化 metadata，不再丢弃非 JSON body。
- 独立验收库 `keel_p1_acceptance_20261109` + 独立 API 18082/Vite 15174：真实浏览器验证登录/首次改密/退出、现有管理路由、四档宽度、英文登录与移动布局；验证 Provider 创建/编辑空 key 保留/禁止启用、角色创建、租户创建初始管理员、邀请接受及重复 token 拒绝。测试数据未写入开发库。

### 用户确认的简化与待补充项
- **AI**：当前 P1 只要求客户填写显示名称、API 地址、API key、协议。V1 固定 OpenAI-compatible Chat Completions；创建后不启用，不发送外部 AI 请求。模型能力、Task Routing、租户 AI 策略与实际 Gateway/Skill 调用，按用户明确指示留到 Kickoff Skill 阶段。本次范围调整已写入 Phase 执行文档及唯一全局设计规范。
- **租户**：扁平数据隔离边界＋成员关系＋显式角色授权；不做租户嵌套、跨租户继承、共享工程上下文或自动项目授权。Project/Deployment 在 P2 实现。
- Tenant Admin 管理本租户已有成员及授权。当前新增成员选择依赖平台用户目录权限，避免向租户暴露全平台用户；后续由用户补充租户自主邀请/用户发现规则，不能绕过边界临时开放目录。
- 邀请采用一次性链接，24 小时有效；不假装发送邮件。邮件投递、邀请重发/撤销界面没有新增契约，后续明确需求后补充。真实企业 OIDC 需客户配置并完成联调；本轮仅完成本地协议验证。
- 仅修改当前 P1 与共享设计系统；用户其他模块设计文件修改保持原样。上传的实施标准保留作为输入，唯一持续维护的规范仍是 `KEEL-GLOBAL-DESIGN-SYSTEM.md`。

部署状态：现有 `keel-v2-dev` backend/frontend 已更新且均 healthy，前端继续监听 `0.0.0.0:5174`，没有增加访问地址白名单。原有管理员凭证登录 200；退出后 session 401。readiness 的 database/storage/secrets/logs 均 available；现有管理只读接口均 200。部署版本已核对 1920×1080、1440×900、1280×800、390×844 及英文 Overview。独立验收 API/Vite 已停止，验收库已删除；没有清理或改写开发业务数据。当前用户约定的 P1 范围完成，后续进入 P2 需按用户安排，不自动开展。


## P2 Project/Deployment 完成并部署 — 2026-11-09

用户已授权一次完成 P2。本轮继承已认可的 P1 共享视觉和交互，没有扩展 CMDB/Kickoff/AI 业务。

- 新增 `contracts/openapi/project.yaml` 正式接口、生成 TS/Go 契约，以及 `00007_project.sql`：项目、部署、项目成员、会话工程上下文、审计工程范围。项目编码在租户内唯一且创建后不可变；归档保留数据并禁止修改。
- `services/api/internal/project` 实现项目/部署 CRUD（删除采用归档）、成员角色与状态、负责人初始化/转移/保护、作用域候选列表、服务端分页排序筛选、上下文和只读交付概览。
- 身份模块扩展项目权限校验：有效租户成员＋有效项目成员＋用户状态＋显式角色。平台/租户身份不自动获得项目数据。项目授权只能从项目成员接口修改，不能绕过负责人保护使用平台角色撤权接口。移出租户成员前由 Project 模块检查是否仍负责未归档项目。
- ADR-KEEL-V2-005 解决原 `project.create` 项目级授权造成的首项目创建循环：迁移为租户级权限，授予内置 Tenant Admin/Platform Admin，但仍要求当前租户成员资格。canonical permission catalog 与角色基线同步；没有重写历史迁移。
- 前端新增项目列表、创建对话框、交付概览/部署/成员/设置工作区。复用既有控件、远程选择器和查询库。顶部上下文联动，移动端工程选择器进入项目工作区。上下文改变只淘汰旧工程查询，保留全局 Admin 和当前项目有效数据，避免整页闪回加载态。
- 概览来源未接入时返回 UNKNOWN、null revision/time；不伪造 CMDB 数量、发布、阻塞或模块完成状态。源路由携带真实 project/deployment 上下文。真实模块接入在后续阶段按来源模块协议补充。

验证：空库迁移 1–7；完整 Go race 集成测试；项目专项覆盖重复编码、创建者/负责人初始化、非成员与跨租户拒绝、Observer 只读、无效部署上下文、租户切换清空上下文、只读概览不写入、负责人转移与项目/租户成员删除保护、乐观并发、撤权、归档只读。真实浏览器通过项目创建、部署创建/选择、成员角色分配（待邀请用户状态真实展示）和归档；1440/1920/1280/390 宽度与中英文核对。测试在独立库/端口进行，不向开发库添加测试项目。

约束与后续：P2 不新增 DeploymentWave、不另建物理站点目录、不开放部署独立角色编辑、不新增批量成员接口；现有 API 是明确的单成员操作。site_id 保留可空契约，UI 站点选择待 P3 CMDB；目标架构只是标签。账号停用仍可由平台执行，不增加阻止安全处置的额外规则。AI 外部调用继续关闭。下一阶段为 P3 CMDB，需用户安排，不自动开始。

部署：当前 `keel-v2-dev` backend/frontend 已更新，迁移到 version 7，均 healthy；5174 原管理员凭证登录成功，项目列表/上下文 API 返回 200，创建项目表单可用且无预填数据，readiness 四项均 available。开发库未加入测试项目。独立 API 18083/Vite 15175 已停止，验收数据库已删除。当前约定 P2 范围完成，下一步为 P3 CMDB，等待用户安排。

## 2026-11-09 — CMDB shared-fact API contract delivery

User explicitly authorized fixing the supplied contract after a read-only review. CMDB acceptance is shared facts for Topology/Fabric/Provision, not five UI pages. The design-package OpenAPI is the only editable CMDB source; repository entry is $ref-only and integrated into the platform root. Generated Go CMDB HTTP client and TypeScript types now compile.

Frozen: canonical typed consumer section pages; Release/revision/scope/cursor pinning; immutable CMDB manifest/member versions; source-authorized typed observations and policy discovery; large IP draft bounded upserts with whole-draft atomic commit and exact revision/publication recovery; GPU scoped/epoch identity and PostgreSQL constraint definitions. Shared Release Schema and normalized import aliases use the same contracts. New platform.cmdb.models.manage is contract-only until CMDB permission migrations. No deployed business routes, database or IAM grants were changed.

Validation: 49 positive/negative JSON Schema cases plus cross-consumer identity/schema and recovery checks; CMDB OpenAPI lint and Go/TS generation; generated Go compile and TypeScript check; reproducible generation. Details and limitations: docs/CMDB-V2.1.8-IMPLEMENTATION-READINESS-REVIEW.md. Next: implement the first CMDB identity/revision vertical slice using these contracts; execute actual DB scope/exclusion/idempotency invariants, then consumer integration in its phase. Preserve unrelated user spec changes, especially the P2 ADR/project-create edits; do not infer they were part of this contract change.

## 2026-11-09 — CMDB-00 Implementation Bootstrap：READY

- 已确认开始检查时 HEAD 为 `6323d06`。冻结的 CMDB 源契约、平台入口、bundle、Go/TypeScript 生成文件及生成脚本与该提交逐字节一致；本次没有重新审查或生成 OpenAPI，没有修改业务代码、API 或数据库 schema。
- 当前环境为 `keel-v2-dev`：PostgreSQL 17.6，开发库 goose version 7，`btree_gist`/`pg_trgm` 可用；未发现 CMDB 历史表。随机独立数据库从空库执行 goose 迁移 1–7 成功，完成后删除；确认没有遗留 `keel_cmdb00_*` 数据库，没有向开发库写入测试业务数据。
- pgx/v5、goose、sqlc 配置与共享数据库包可复用。sqlc v1.29.0 在临时目录生成成功，输出与现有数据库代码一致；临时验证首次使用绝对 schema 路径触发工具路径解析错误，改用临时目录内相对路径后通过，无需修改工程配置。
- 现有 Go CMDB client/HTTP 契约编译、Go server build、前端 TypeScript 编译通过。冻结基线的客户端生成验收沿用原记录，本次只校验文件一致性与编译，不重复运行生成器或 49 个契约样例。
- 在独立数据库通过 `TestIdentityLifecycleAndTenantBoundary` 和 `TestProjectLifecycleIsolationAndContext`：身份生命周期、Tenant/Project 隔离与工程上下文可复用。CMDB 接入时仍需在服务端验证资源归属，并向 `IAM.Allowed` 传入经验证的 project/deployment；通用 Route 鉴权不替代项目作用域校验。
- 真实浏览器打开现有 5174 Login，渲染正常、无页面运行异常；直接调用实际共享 API Client：health/readiness 为 200，database/storage/secrets/logs 均 available；匿名 session 为 401，`unwrap` 正确产生 APIError。共享 UI/tokens、API Client、CSRF 与错误处理基础可复用，未重建 Login/RBAC 或重启部署。
- CMDB 当前只有领域包边界预留，业务 Service/Repository、CMDB 表与权限种子属于后续正式实现，不伪称已完成，也不是 CMDB-00 基础设施阻塞。GPU 专项路线文件实际位于 `04-cmdb/12-implementation/GPU-CMDB-IMPLEMENTATION-ROADMAP.md`。
- 真正启动阻塞：无。本次仅追加本 HANDOFF 记录；保留全部用户已有未提交文件（包括设计规范修改和 ADR 删除）。CMDB-00 完成，停止并等待用户下达 CMDB-01，不自动开发业务功能。

## 2026-11-09 — Phase 3 CMDB 实施中（不是完成声明）

用户授权按 Phase 3 继续开发。复用 `6323d06` 冻结契约和 CMDB-00，不重复 P0 审计。以下为现有规范的实施追踪，不是新架构；所有条目需以实现/验收证据关闭：

| 设计来源（04-cmdb 内） | 实施归属与必须验证的要求 |
| --- | --- |
| 00-overview；01-domain-model；GPU-DATACENTER-COVERAGE | 全切片：统一身份、完整设备类别、角色/用途/技术分离，不推测 GPU BOM |
| 02-backend；13-database | 全切片：pgx/sqlc/goose、强类型表、租户 FK、事务、批量 COPY、索引和恢复 |
| 03-frontend | 各切片同步 UI；最终五页、类型感知 360、分页/渐进展开、状态与双语验收 |
| 04-api；冻结 cmdb.yaml；共享消费者契约 | 各切片按现有 operation/schema 落地；固定 Revision、三消费者共用事实、无旧 API 双写 |
| 05-migration；references/legacy-field-mapping.csv | 用户明确排除旧系统迁移、兼容双读双写、灰度回切和旧 API 恢复；仅使用 Canonical 字段语义，不实施历史迁移方案。goose 仅用于新工程建表版本 |
| 06-implementation（含 ADR-CMDB-001） | 平台 Phase 3 控制范围；内部 P0–P6 不等于目录编号，已冻结步骤不重做；该 ADR 为 Proposed，不覆盖已接受全局决策 |
| 07-model-catalog-governance；catalog-seed；references/STANDARDS-AND-SOURCES | 型号切片：Global/Tenant 权限、来源证据、不可变版本、公开种子只导入 draft，不推断未知规格 |
| 08-gpu-identity | 身份/实体切片：GPU UUID、DCGM/BDF 作用域与 epoch、MIG 父级及代际、冲突不误合并 |
| 09-temporal-graph；10-authority | 事实/时态切片：来源权威、缺失与清除分离、乱序历史、双时态、append-only ledger、Outbox |
| 11-query-model；12-implementation | 查询/验收切片：GPU/host/model、历史关系、边界明确的投影；GPU P0/P1 先行，后续运行时适配和运维依赖按平台阶段启用 |
| README；CMDB-DOMAIN-AND-BACKEND-SUMMARY；MANIFEST | 导航/索引，不覆盖权威；全局基线、工程上下文、traceability、依赖登记、API 治理、Design System 与组件规范始终适用 |

2026-11-09 用户确认的创建授权补充：允许当前项目具备 cmdb.assets.create 的用户创建租户所有的待关联资产；仅创建者在原授权上下文仍有效时可临时访问/关联；关联目标必须有显式权限，成功后清除临时访问能力，之后按时态项目关联授权。撤权、租户切换、并发与幂等必须验证。不得为此把 project_id 加入 CI 作为所有权，也不扩大平台管理员的隐式访问权。

### CMDB-01 身份/规划资产首个可运行切片

- 新工程建表版本 8：CI、Asset、不可变 AssetVersion、统一 external_ref 的 scope/epoch/双时态排他约束、ProjectAssignment、一次性 PendingAccess、幂等回执、变更事件及事务 Outbox。没有旧数据迁移、兼容 API 或回切实现。
- 实现创建/列表/读取/基础编辑、CI 读取、外部标识分页、项目关联/关闭、权威策略读取。使用现有 Go/TS DTO；sqlc 从新增 SQL 生成。新增 IAM/Project 公开授权查询，CMDB 不自行访问其私有业务表。已落实用户确认的创建者待关联规则。
- `/cmdb/assets` 与基础详情使用真实 API：服务端游标/过滤/排序、URL 查询、预览 Sheet、手工规划证据、创建与项目关联重试、基础编辑/版本冲突、双语及响应式。仅展示已接入的身份/来源，不冒充完整 Asset 360 或 Phase 3 已完成；导航仍保留阶段标识。
- 已验证：空库建立版本 1–8；CMDB 单元及独立数据库集成；Go vet；TypeScript；针对新增文件 ESLint（仅现有选型的 RHF/TanStack React Compiler 提示）；真实浏览器创建→关联→预览→编辑→搜索及 1440/390 宽度、中英文。独立测试数据不写开发库。
- 关键用例：重放不重复创建；同 key 不同请求冲突；待关联资产仅创建者可见；撤权后禁止重放读取；关联目标需授权；关闭不恢复临时权限；改名身份稳定；版本不可改写；GPU UUID 跨来源归属冲突、DCGM 重启/双 Host、PCI Host scope、MIG 缺 GI 拒绝。
- 尚未完成：型号/序列号绑定、类型扩展 schema、受控生命周期转换、GPU→Host/Model 查询、Observation 调解、完整时态关系/Revision 消费者读取、IPAM、其余 UI 与性能基线。首切片明确拒绝尚未实现的型号写入/扩展/筛选，不忽略参数或伪造成功；这些限制随对应切片实现解除。权威策略版本当前保留候选审核语义；Observation 接入时按字段矩阵实现解析和新的不可变策略版本，不修改历史策略。

### 型号目录切片进行中（未完成阶段验收）

- 新工程 schema 9 建立 Manufacturer/Family/Model/Variant/Revision、强类型组件/槽位/接口/端口模板及来源证据；公开种子只保留有来源的草稿身份，不自动发布或推断规格。
- 已实现既有契约的厂商/型号列表、型号读取/创建、草稿 Revision 创建，模板使用 COPY；全局目录写入使用独立平台权限，租户目录复用现有作用域授权。数据库保护已发布规格、模板和来源证据，模板变更锁定 Revision，避免与发布并发穿透。
- 独立空库 schema 1–9、CMDB 集成通过：目录租户隔离、禁止越权全局写入、幂等、真实 Revision POST/COPY、同槽位多个模板的合计容量校验、发布后的不可变约束。没有重新生成冻结 OpenAPI 或写入开发库测试数据。
- 必要契约补充已获用户授权（2026-11-09）：Variant 创建/列表与 DTO、Revision 分页列表和精确详情读取、确认发布及状态转换、发布前/资产绑定前 Expected 结构与影响预览。此前“仍待确认”已失效，不再重复请求授权。先补现有 cmdb.yaml 及必要说明，再生成/编译 Go、TypeScript 契约代码，贯通后端与 UI；保留既有操作和三消费者契约，不新增第二套契约或审批系统。以上补充尚未实现，不能将本切片视为目录完整交付。身份查询也仍缺 GPU→Host/Model 结果，GPU 专项 P0 尚未验收。
- 当前运行环境仍是已部署的首切片 `9f381e1` / schema 8；以上为后续开发中的工作区改动，不代表已部署。
- 进度口径：Phase 3 整体约 12%，按可验收业务闭环估算。冻结基线的客户端生成/编译通过不等于目录业务流程完整；此前“契约完全可交付”的判断过满，以此处明确列出的剩余工作为准。下一步先闭合型号目录，再推进硬件、Observation、时态 Revision、IPAM 及消费者端到端验证；不重复审查整个设计包。

### 2026-11-09 — 型号目录草稿创建 API 闭环

- 本条更新上文“契约尚未补充”的工作状态：已新增 `GET/POST /cmdb/models/{modelId}/variants` 与 Variant DTO。其余 Revision 列表/详情、状态转换及 Expected 预览仍未完成，授权继续有效。
- 服务端从父型号继承目录作用域，提供显式授权、游标分页、幂等创建及数据库唯一约束；创建 Revision 的集成用例已改为通过 Variant API 获得 variant_id，不再直接插入 Variant 测试夹具。型号草稿 API 是独立可验证子闭环，不等于完整目录 UI/发布/绑定验收。
- 用户授权后已实际重新生成 Go 客户端、Go 服务类型、TypeScript 类型及 bundles；OpenAPI lint、Go 契约/生成包测试与编译、TypeScript 编译、独立空库 1–9 和 CMDB 集成通过。按结构对比确认原有 CMDB operations/schemas（含三个消费者）未改变，仅增补 Variant 契约。生成时仅出现既有 OIDC 跳转接口没有 2XX 的提示。
- 本轮没有新增前端页面或部署 schema 9。下步继续 Revision 精确读取/历史列表、发布与预览，然后完成目录前端和资产绑定闭环。

### 2026-11-09 — 目录剩余契约补齐，继续业务实现

- 用户明确要求补齐契约后继续原 CMDB 开发，不等待第二次授权。已在单一源 cmdb.yaml 增补 Revision 分页列表、精确详情、确认状态转换和 Expected/可选资产影响预览；Variant 补充已在 `047c2d9`。旧 operation/schema 逐项结构比较保持不变，包含三个消费者；不重设已有跨模块事实契约。
- 已实现上述目录读取/转换/预览服务。发布要求精确 ETag、人为确认及字段/模板来源覆盖；记录 actor/time/reason。新工程 schema 10 保存不可变转换记录，允许 published→deprecated 仅改变可用状态，禁止改动已发布工程内容。预览使用共享纯函数计算 expected 数量、父组件接口倍数和 create/update/retain/remove，不创建物理 CI。
- 验证通过：空库 1–10、CMDB 集成（读取完整模板、越权隔离、旧 ETag、来源缺失、发布幂等、不可逆退回草稿、停用、预览分页和过期游标）、展开/差异单测；新增 6 个契约载荷案例；OpenAPI lint、Go 契约/生成包、Go vet、TypeScript 编译；实际生成及 check-generated 漂移检查。测试修复了 BEFORE trigger 中生成列尚未计算导致合法停用被拒绝的问题。
- 明确剩余：资产绑定写入与 Expected 持久化尚未接入，当前资产尚无型号绑定，预览有资产参数时只涉及当前未绑定资产。虽然差异算法已验证，升级已有绑定的端到端验收必须在绑定实现后补做。目录前端、完整硬件/Observation/时态消费者/IPAM 等仍未完成。运行环境仍为 `9f381e1` / schema 8，本轮尚未部署。
- 收尾修正：首次严格 YAML 结构对比因分段生成的重名锚点失败（Redocly 校验/生成此前通过），已将锚点全局唯一化。随后严格解析及相对 `047c2d9` 的逐 operation/schema 比较通过；再次生成的文件与修正前逐字节相同。此修正单独提交，不改写已有提交。

### 2026-11-09 — 恢复资产型号绑定与 Expected 持久化

- 契约补齐后已继续原业务开发：实现既有 `POST /cmdb/assets/{assetId}/model-binding`，只绑定有权读取的已发布精确 Revision，复用资产写入作用域、If-Match、幂等及事务事件/Outbox。没有新增消费者 API 或旧系统迁移。
- 新工程 schema 11：绑定身份、双时态绑定区间、四类独立 Expected 表（component/slot/interface/port），直接 FK 到强类型来源模板；批量 COPY，Expected ID 不进入 CI 表。改绑关闭旧 recorded 区间并保留有效时间左段，旧 known_at 可还原历史；旧 Expected 保留。数据库校验目录租户边界及历史不可变性。
- 资产详情/列表读取当前精确型号与厂商，型号/厂商列表筛选已接入；AssetVersion 保存当时型号引用。预览复用实际展开逻辑，游标绑定源型号、资产 revision 和现有 Expected 结构。
- 已通过独立空库 1–11 和 CMDB 集成：首次绑定、旧版本拒绝、幂等不重复、跨租户拒绝、Expected 不伪造物理 CI、型号筛选、停用后已有绑定仍有效/新绑定拒绝、R1→R2 数量差异预览、升级写入、旧 known_at 读取与历史 Expected 保留。已生成新增 SQL 类型。
- 此项替代上条“绑定尚未接入”的状态；目录前端仍待开发，端到端浏览器验收、完整硬件与消费者等仍未完成。开发环境尚未部署 schema 9–11，不能将 API 集成验收当作整阶段 UI/消费者验收。

### 2026-11-09 — 基础型号目录与绑定前端已部署

- 页面契约：目录面向工程人员查找 Global/Tenant 型号；精确 Revision 详情区分规格、Expected 模板、来源；只对有目录写权限者提供新建/发布/停用。资产绑定沿用项目授权，通过型号→带 Variant 名称的已发布版本→差异预览→确认流程，不改写 Observed。路由为 `/cmdb/models`、`/cmdb/models/:modelId`，资产详情新增绑定 Sheet，原路由保留。
- 复用现有 PageHeader、TanStack/shadcn 表格、Radix Select/Sheet/Dialog、RHF/Zod、共享 API Client 和 CSS tokens。新增手工型号/变体创建；草稿录入 U/功耗及组件模板；可从原版本复制并保留槽位/接口/端口模板。未知字段不填默认数值，来源待确认，发布需显式确认与精确 ETag。写入保留幂等 key；错误与冲突支持双语提示及重新读取。
- 浏览器真实验收通过：手工新建型号→变体→带来源草稿→核对模板/来源→发布→规划资产绑定；原资产创建/关联/编辑/查询未回归；390px 详情和复制表单、1440px 页面、实际切换中英文、无页面异常。合成 BOM 明确标记测试用途，测试数据通过真实 API/UI 创建，只放独立数据库，结束后测试服务和数据库已清理。
- TypeScript、生产构建、目标 ESLint 通过；仍有 RHF/TanStack React Compiler 兼容性提示和既有 bundle 体积提示，没有新增依赖或第二套基础控件。实际桌面页面做了视觉检查，未把截图当成交付目标。
- 已部署到 `keel-v2-dev`：后端健康，开发数据库 goose version 11；前端源码由现有开发服务加载。本条替代上文“尚未部署 schema 9–11”。未向开发库导入合成测试业务数据。
- 仍非完整目录/Phase 3 验收：目录列表尚缺批量可读厂商/Variant/Revision/实例数聚合；草稿编辑目前只有 U/功耗/组件，完整规格及槽位/接口/端口编辑待补；资产详情尚非完整 360。后续继续补齐目录表达与编辑，再做实际硬件、Observation、全局固定 Revision、IPAM、三个消费者及性能验收，不能将此基础闭环宣称为整体完成。

### 2026-11-09 — 型号目录工程展示、完整契约字段编辑与版本升级闭环

- 本条替代上一条目录列表/完整模板编辑待补状态。本步骤完成型号目录切片，不代表 Phase 3、完整 Asset 360 或 GPU 专项 P0 验收。执行映射：主实施计划的型号服务/目录 UI 工作；GPU 路线编号独立，实际硬件身份和关系验收仍待后续。
- 列表使用新增 `GET /api/v1/cmdb/catalog` 一次读取投影：厂商、Family、Variant/FormFactor、精确最新 Revision、来源/状态、授权范围内当前绑定资产数；型号没有 Variant 也可见。分页、搜索、状态/目录筛选来自真实 API。资产数明确租户/项目授权范围，无租户上下文返回 null，不泄露全局统计；型号详情中的资产列表按型号查询，不能把它解释为仅绑定所选 Revision 的资产。
- 编辑器覆盖当前强类型契约全部规格字段、Component/Slot/Interface/Port 四类模板、父组件/槽位引用、可选组件精确型号版本、来源逐字段录入和复制。组件型号可选择历史已发布 Revision，不受最新草稿遮挡。复制必须显式选择 Variant 并确认来源适用性；未知保持未知。发布前缺失/拒绝证据阻塞，待人工确认的证据是审核提示，确认发布才转为有效来源。
- 详情采用全局 Tokens、共享 shadcn/Radix/TanStack/RHF 组件：完整规格、四类模板、能力摘要、兼容性证据引用、来源与版本、授权绑定资产渐进查询。能力摘要仅展示已定义规格/预期模板数量；不推断 PCIe/NVLink 实测能力、兼容性结论或尚无规则的完整度百分比。兼容性/目标配置权威仍属 Provision，CMDB 仅保存来源引用。组件引用为精确 Revision，Expected 不创建物理 CI。
- 契约变更：仅新增 catalog operation 和对应读投影 schemas、3 个正反载荷例；逐项结构比较确认既有 paths/schemas（包含三个消费者）不变。实际 Go/TS 生成、编译、check-generated 漂移检查通过。没有数据库结构变化，开发库保持 goose 11；没有新依赖或旧系统迁移工作。
- 验证：独立空库 1–11 与 CMDB 集成通过，覆盖目录厂商/版本/资产计数、他人待关联资产计数为零、跨租户隔离、分页/过滤游标；既有发布、Expected、双时态绑定及历史保留断言通过。Go 契约/HTTP 编译测试及 vet 通过；TypeScript/生产构建通过；目标 ESLint 无错误，保留 4 条 RHF/TanStack 编译器兼容性提示及已有 bundle 体积提示。
- 实际浏览器：完整规格及 GPU/HCA、槽位、IB 接口/200–400Gbps 端口编辑→来源审核→发布→规划资产绑定→目录计数及绑定资产查询→复制 R2（改 GPU 数量并更新对应来源）→发布→预览差异/升级→确认 R2 绑定且 R1 内容不变。原资产创建/关联/编辑回归通过；390px 无横向溢出、桌面视觉检查、中英文切换、无页面异常。数据为明确标识的合成夹具，只存在独立测试库，不导入开发库。
- 已部署当前实现至 `keel-v2-dev`，后端 readiness 各依赖 available，前端由现有 5174 开发服务加载。测试进程/临时数据库在本步骤结束清理。保留用户已有设计文档修改，不将其纳入实现提交。
- 下一切片：实际硬件 CI 与 GPU/Host/Model 身份及关系查询，继续遵循 08/09/10/11/13 的作用域、代际、时态和权威要求。随后 Observation、固定全局 Revision、IPAM、其余页面和三消费者端到端验证；不提前实现消费者业务。本次完整目录字段闭环不等同于这些后续能力已完成。

### 2026-11-09 — GPU 身份与实际组件读侧子切片

- 主实施计划映射：P3 的 Component/身份查询基础、P4 的类型感知详情局部；GPU 专项映射：P0 的 UUID→物理 GPU CI→Host/精确 Model Revision 读取，以及 P1 双时态归属读取基础。两套编号独立；本次不宣称 GPU P0/P1 或整个实际硬件切片完成。
- 新工程 schema 12：独立 `hardware_component` 身份和 `hardware_component_period` 双时态父级/Host/精确型号/槽位/事实状态/来源。Expected 不进入物理 CI；同组件的 valid+recorded 区间排他，租户 FK、根资产检查、嵌套父级 Host 一致性、目录租户/版本状态约束。历史内容不可改，只能关闭 recorded 区间；已有物理数据禁止降级删除。仅新工程 schema 演进，无旧系统迁移/回切。
- 实现既有 `GET /cmdb/assets/{assetId}/components`、`GET /cmdb/ci/{ciId}/relationships` 的物理组件及 component_of 投影，增强 `GET /cmdb/identity/lookup` 的 gpu 对象。按精确 valid_at/known_at 读取组件型号和归属；关系游标固定时间对，分页不随“现在”滑动。该关系端点目前仅有已实施的 component_of 事实，不代表 NVLink/PCIe/IB/MIG/位置/线缆服务已经实现。
- 组件权限从当前有效 Host 的已有项目授权派生，不复制项目归属或恢复已消费的待关联权限。历史 Host/父级也必须当前有权读取；外部标识按其 scope CI/parent reference 再过滤，避免显示无权访问的旧主机。原资产、型号权限路径保留。
- 页面实施契约：工程人员在当前租户授权范围内从资产清单打开 GPU 查询 Sheet，输入 UUID，可指定有效/获知时间；展示真实结果、稳定 CI、Host 导航、精确组件型号引用和有权读取的别名/代际/来源。查无结果或歧义不推测绑定。服务器/Compute Tray/Rack Scale 详情新增按需加载的实际硬件 Tab，URL 保存页签；其他资产类型不增加 GPU 空页签。共享 tokens、Radix/shadcn、TanStack Query/Table、RHF、双语错误/加载/空状态，无新组件库。
- 验证：独立空库 1–12；CMDB 集成测试（GPU Host 查询、组件权限继承、他人待关联/跨租户不可见、Expected 不伪造物理组件、历史不可变/区间排他、更正后旧 known_at 仍读旧型号）；Go vet；sqlc 实际生成且无漂移；TypeScript/生产构建；新文件及修改详情 ESLint 无错误。OpenAPI 未改变，未重复生成冻结 Go/TS 客户端。
- 真实浏览器验收：UUID 精确匹配、历史时间未解析、恢复当前时间、Host 跳转、实际硬件 Tab、390px 查询 Sheet、桌面视觉及无页面异常；原规划资产创建/关联/编辑/查询/移动端回归通过。回归定位器改成唯一测试名称和目标行，避免与新硬件夹具混淆。夹具通过既有资产 API 建立 Host，并在独立数据库准备“已调解物理观察”的测试前置；这只证明读侧，绝不等同 Observation 业务入口已通过。
- 已部署至 `keel-v2-dev`，开发数据库 goose 12，后端 readiness available，前端沿用 5174。未导入合成硬件至开发库；临时测试库/服务在收尾清理。用户已有未提交规范修改不纳入本次提交。
- 明确未完成/紧接下一任务：`hardware.inventory` Observation 入库、authenticated producer/collector 校验、版本化权威策略与候选/冲突调解、事实变更事件/Outbox、实际槽位安装/替换和 Expected realization；随后 MIG epoch/父级、PCIe/NVLink/HCA/IB 关系与来源顺序。现阶段没有 UI/API 命令创建真实组件，开发库无已调解记录时应显示真实空状态。不得绕过上述入口，用型号模板/浏览器假数据填充，也不得将本次读侧子切片记为完整实际硬件写入闭环。

### 2026-11-09 — 项目驱动型号候选与基础设施模板闭环

- 将能力纳入当前 CMDB 交付：Global 预置路线保留，Tenant 型号支持项目来源、候选验证、提交人工审核、精确 Revision 发布、已有型号复用与资产绑定。未开发 Kickoff/Agent；项目来源不改变目录所有权或租户内复用边界。
- 新工程 schema 13：强类型基础设施规格、端口 Breakout 能力、不可变扩展 Schema 注册及精确引用，候选审核要求和来源版本引用。交换机/机柜/PDU/UPS 规格按类别校验；扩展采用版本化 JSON Schema 验证与受控 JSONB，支持后续富化而非只允许固定字段。已发布工程内容不可变，来源和人审记录沿用现有流程。
- OpenAPI 增加 extension-schema 列表/注册及类型化规格/Breakout/候选元数据；原 operation 保留，消费者引用同一精确 Model Revision 类型。后端、生成 Go/TS、共享前端与规范同步。消费端运行时仍待后续实现，不能将类型可生成等同消费场景已经交付。
- SN5610 示例依据 NVIDIA 硬件/软件文档提供 64 OSFP + 2 SFP28 预期物理端口及 2×400/4×200 能力；不将所有 Breakout 模式同时实例化。需要邻端口禁用映射的 8×模式没有凭空录入。52U 示例仅确定 rack_height_u=52，不猜宽深/承重。两者仅供显式加载候选并人工审核，不自动作为全局正式种子。型号模板不保存设备实测状态或项目网络配置。
- 共享 UI 提供分组规格、渐进端口/来源编辑、Schema 选择/登记、项目来源、人审说明和生命周期动作；复用现有组件和权限，双语、移动端保留。Variant 可选交换机、机柜、PDU、UPS 类别。
- 验证通过：空库 goose 1–13；CMDB 集成（候选不得直接发布、审核发布、66 个预期端口、52U 未知字段、扩展类型拒绝/接受、跨租户拒绝、发布不可变）；Go 契约/HTTP 编译及 vet；实际生成/漂移检查；TS/生产构建；浏览器新模板→审核→发布→绑定及既有型号复制/升级回归各通过，390px 无溢出。ESLint 无错误，保留既有 RHF/TanStack 提示。
- 已部署 keel-v2-dev/schema 13，后端 readiness available，前端沿用 5174。用户预先存在的规范改动不纳入提交。后续继续 Observation 入口、生产者鉴权与身份协调；当前实际硬件仍只有已实现的读侧，不能宣称 GPU 专项全部完成。

### 2026-11-09 — 已继续 Observation 批量接收与留痕子切片

- 型号补充提交 `96c29df` 后继续原开发，接入既有 `POST /cmdb/observations/bulk`。OpenAPI operation/业务契约没有修改，也未重复生成 Go/TS 客户端。运行时校验从现有 OpenAPI 提取引用闭包，覆盖类型/条件字段/来源限制；生成脚本与漂移检查纳入该产物。
- 新工程 schema 14：有身份/租户/项目/Deployment/来源/collector/字段边界的 producer 注册、不可变 batch/assertion、来源版本冲突记录；注册仅可启停，不可改写身份与授权历史。保留调用方 source payload hash，同时以服务端 request hash 校验请求一致性。批量 COPY 与幂等 receipt 同事务。
- 命令复用 IAM/Project 与 CI 授权，引用必须属于生产者的工程范围，不能借用户拥有其他项目权限跨界。未注册来源拒绝；manual 需显式批准的 evidence；自报 verified 不获得验证资格；重复请求回原回执，重放先于策略版本检查且重新鉴权；来源版本内容冲突留存 conflict_id，旧观察保留 historical。
- 验证通过：空库 1–14、既有 CMDB 集成，以及未注册/伪造来源、Schema 条件校验、重复 key/跨 key 源重放、政策变化后原回执、来源内容冲突、乱序、伪造 verified、错误 policy、越界 CI、immutable ledger、撤销注册后拒绝重放。GPU inventory 候选可留存，但不会创建真实 GPU CI；原 planned 资产 revision/fact_state 不变。运行时 Schema 与源契约逐 schema 比较和观察载荷正反例通过，新增产物无漂移；sqlc 已生成；Go vet/契约及 HTTP 包验证通过。
- 准确边界：当前策略仍 candidate-only；本切片不等于 IRE、实际组件写入或三消费者已经完成。开发环境没有自动登记任何 producer，也没有启用外部 AI/采集适配器。生产者登记/验证记录的实际接入、人审调解、候选转物理身份/时态关系、canonical change + Outbox 是接下来的工作；不要用数据库手工插入替代将来的业务命令。本次测试注册仅存在隔离测试库。
- 已部署至 `keel-v2-dev` / goose 14，readiness 各依赖 available；5174 保持现有前端。本步骤只新增后端接收能力，无新的前端任务，沿用型号闭环已通过的实际浏览器验收；隔离浏览器进程和测试数据库已清理。

### 2026-11-09 — 型号类型、配置编辑与官方预置补全整改

- 修正上次型号闭环的交互缺口：型号创建先选 `model_type`，厂商保留为独立属性；配置继承类型，服务器/交换机/机柜等不能交叉选择规格。新建型号后直接进入新增配置，配置成功后立即进入规格编辑；不再通过空回调静默关闭。统一用户用语“配置”，领域 Variant/Revision 仍保留。
- Schema 15：型号类型持久化、已有种子按显式 entity_scope 分类、数据库限制配置/Profile 类型不一致及改变既有型号类型。API/绑定/预览均检查类型；单 GPU 显存/形态/MIG 字段不再套用到服务器规格。类型化扩展保留，系统总显存、CPU、内存、冗余等通过受控 Schema 表达。
- OpenAPI：Model/ModelCreate 新增必填 model_type；InfrastructureProfile 增加 baseboard/rack_scale_system；既有 revision 资源增加 PUT。草稿/candidate 原位修改，精确 If-Match、幂等、租户权限；pending review 先退回，已发布/停用版本保持不可变。保存不会变更已有绑定。Go/TS 生成、编译及漂移检查已通过，未绕过契约手写客户端类型。
- Global 只读目录说明权限；有 Tenant 目录权限的用户可以复制所选官方配置及来源到租户后完善。重复复用会定位已有基于同一源 Revision 的租户配置；中断重试可复用已创建的 Model/Variant，不覆盖已有配置。配置创建/规格编辑失败在原表单反馈。
- Schema 16 + `catalog-seed/official-model-configurations.json`：按 NVIDIA 官方产品页/User Guide/Reference Architecture 补录 12 个配置，覆盖 H200 SXM/NVL、HGX H200/B200/B300、DGX H200/B200/B300、B300 GPU、GB200/GB300 NVL72、SN5610。每个已录字段/预期模板带来源，新建 candidate Revision，不覆盖旧 seed/已发布内容、不自动发布。B300 GPU、HGX 基板、DGX 整机分别建模；DGX B300 示例为 AC PSU 配置，不混用 DC busbar 重量。52U 通用机柜仍只确认容量。
- 官方资料只提供的推荐值或未确认物理槽位/PCIe/NUMA 连接不录成确定事实；GB→bytes 明确按十进制名义规格换算。HGX 不套用 DGX 的 CPU/机箱/电源数据。source_revision 的 hash 标识整理的事实载荷，不冒充网页文件校验值。
- UI 详情按类型显示规格，扩展规格用字段展示并将系统容量显示为 GB；来源核对改为真实数量/阻塞数摘要和按需展开，避免长警告列表淹没规格。SN5610/52U/B300 示例按类型启用，B300 一键分别载入 GPU/HGX/DGX 对应配置。
- 验证：空库 1–16 和 CMDB 集成通过；覆盖类别错配、数据库约束、草稿原位编辑/旧 ETag/幂等、跨租户、发布不可变；Go 契约实跑/编译、vet、生成漂移、TS/生产构建通过。真实浏览器通过类型优先创建→配置自动编辑→B300 填充→保存→原位编辑→Global-to-Tenant 复用/重复复用；SN5610/52U 审核发布与绑定、原资产流程、目录 R1→R2 预览升级均通过。390px 无溢出，桌面视觉检查通过。ESLint 无错误，保留已有 RHF 编译器兼容性提示及 bundle 体积提示。
- 设计约束同步到既有 Canonical Model、Model Catalog Governance、API Contracts 和数据库实施契约。用户预先修改的全局/UIUX 规范保持原样，不混入提交。本轮没有推进新的 CMDB/消费者模块。
- 已部署 `keel-v2-dev`，开发库 schema 16，12 个官方配置已实际入库；readiness 的数据库、日志、密钥和存储均 available，前端继续 5174。OpenAPI lint 无错误（保留既有告警）。隔离浏览器服务和测试数据库已清理。

### 2026-11-09 — Observation → 人工身份调解 → 真实组件前后端闭环

- 本步骤位于主实施计划的后端核心/资产 360 垂直切片，同时落实 GPU 专项身份调解与时态基础；不把主计划 P0–P6 与 GPU P0–P3 编号混用，不宣称整个 CMDB 或 GPU P0/P1 已完成。
- Schema 17：独立项目权限 `cmdb.sources.manage`（默认 protected DL），人工来源登记绑定当前认证用户、精确 Project/Deployment、hardware.inventory 和明确批准的证据。普通 assets.update 不自动获得来源登记权限；接口不能冒充 DCGM/Provision 或登记外部适配器。来源列表只返回当前用户获授权范围内的登记。
- 新增 typed `identity_candidate`、immutable `identity_decision`，以租户复合 FK/校验触发器连接原始观察、物理父级与裁决目标；已有 schema-14 合格回执只建立候选索引，不改原文、不产生物理 CI。候选的 proposed CI 不是已存在物理身份。原始观察/原始接收回执始终不变，审核状态单独派生。
- OpenAPI-first：新增来源 GET/POST 与资产观察 GET；落实既有身份冲突列表/裁决 POST。列表显式 asset_id 与游标，裁决要求 If-Match、reason、evidence_refs、Idempotency-Key。Go/TS 客户端及 SQL 类型已实际生成，漂移检查通过；没有手写并行客户端契约。
- 人审命令原子提交 CI、hardware_component、双时态父级 period、scoped external_ref、审核记录、变更事件、Outbox、幂等回执。GPU UUID 优先，板卡序列号 + 物理 Host 上下文可作为人工确认的次级证据。BDF/DCGM 索引单独不能建立物理身份；相同索引跨 Host 隔离，新的 Hostengine 代际复用同一 GPU CI、关闭旧运行时别名有效期并保留历史获知时间。矛盾 UUID、过期观察、重复身份不能强制覆盖/合并。
- 审核确认的是身份关联：physical inventory 仍是 observed；不会伪造 verified 硬件验收。已有 verified period 不被普通观察覆盖；缺失 model 不清空已知 model（保留原来源）；UNKNOWN/未观测不删除组件。冻结 authority policy revision 未改。
- Asset 360 实际硬件页内加入“观察与身份审核”，含人工来源/证据批准、真实观察表单、渐进展开运行时标识、匹配现有 CI/创建新组件/拒绝候选、来源时间/证据/原始状态/审核状态和错误恢复。共享 shadcn、表格、Sheet、Select、RHF、Token；中英双语、权限禁用、游标、loading/empty/error/submitting。表单保留同一次尝试的幂等 key/身份，网络丢失回执可安全重试。
- 视觉验收修复了长硬件标识撑宽工作区的问题：AppShell flex 子项 min-w-0；专业表格限制名称宽度并保留移动端内部横向滚动，避免逐字窄列。没有修改路由、Login/RBAC 业务逻辑或另建 UI 系统。
- 验证：空库 goose 1–17、CMDB 集成通过；实际 API 覆盖来源登记/幂等/跨租户/待关联创建者权限、候选→物理组件、UUID/Host 查询、两主机同 BDF/DCGM 0、Hostengine 重启同 CI、双时态别名/组成、旧观察、矛盾 UUID拒绝、UNKNOWN 不删除、板卡序列号次级路径、Outbox 与审核数量。Go 契约校验/编译、vet、OpenAPI lint（0 errors，14 既有 warnings）、生成漂移、TS/生产构建、目标 ESLint 通过。保留已有 bundle 体积提示。
- 真实浏览器在隔离库通过：登记来源→录入观察→模拟服务端提交后丢失响应→表单重试且仅一个观察→人工确认→实际 GPU/Host 查询；另走板卡序列号路径。测试没有 SQL 插入物理组件。1440px 桌面及 390px 手机检查通过，页面无整体横向溢出。
- 已部署 `keel-v2-dev`，开发数据库 schema 17，readiness database/logs/secrets/storage 全部 available；前端继续现有 5174。测试来源/观察仅在隔离库，未向开发业务库塞入测试硬件或启用外部 AI/采集器。
- 后续边界：Expected→实际 Component 的显式 realization、物理 Slot/installation 与 Host 迁移、嵌套组件、MIG/GI/CI 动态资源、其余字段调解、可信外部适配器登记及消费者固定 Revision/Release 事实投影仍待后续步骤。当前命令明确拒绝用物理 inventory 绕过这些领域边界；不会把模板当实物。当前观察列表覆盖直接 Host inventory 及其已知物理组件的 UNKNOWN 等证据。
- 规范同步至已有 Backend/API/DB/Asset360 UX/API Inventory/permission catalog；对用户已有改动的三个文件只提交本次新增段落/权限行，其余用户改动保留。
- 隔离浏览器 API/Vite 进程与测试数据库已清理，未影响现有 5174/8082 开发服务。

### 2026-11-10 — CMDB 二级导航与真实查询工作区

- 阅读用户指定的 `CMDB-DOMAIN-AND-BACKEND-SUMMARY.md`：文件明确是 Navigation Only；资产规则落实到其指向的 ASSET-AND-MODEL-RULES、Canonical Model、数据库/身份/时态/权威/API/Query/UX 规范，不在 Summary 复制规则。
- Sidebar 增加 CMDB 二级菜单：资产总览、资产清单、型号目录、关系与位置；`/cmdb` 转到 `/cmdb/overview`。既有 `/cmdb/assets`、`/cmdb/assets/:assetId`、型号路由保留，详情选择父级菜单。使用共享 Radix Collapsible/Sidebar/DropdownMenu，支持图标折叠、键盘、移动端选中关闭。
- 总览读取当前项目已授权资产，按 updated_at desc 展示最多 8 条；无虚构总数/GPU/健康指标。关系工作区目前只呈现真实 component_of，含当前项目设备搜索、服务端事实状态过滤、valid/known-time、URL 恢复、游标、授权 CI 名称、来源证据、加载/空/错误/重试。端口连接和机柜位置明确尚未开放，不冒充完整关系模块。
- 既有 `GET /cmdb/ci/{ciId}/relationships` 增加可选 fact_state，过滤先于分页并绑定游标；仍检查当前组件/父级/Host 权限。无数据库 schema 变更；开发库保持 17。生成 Go/TS 客户端与漂移、契约编译/校验、vet、目标 ESLint、TS/生产构建通过（保留既有 bundle 提示）。
- 空库 CMDB 集成通过，新增事实状态过滤、非法状态和跨租户断言。真实浏览器通过总览→设备关系→事实过滤→历史获知时间→刷新恢复→资产 360→折叠菜单型号目录→移动导航，总览 390px 无页面溢出，桌面视觉核对通过；原资产/型号绑定浏览器用例两项回归通过。测试数据通过真实 CMDB API 建立。
- 已部署 keel-v2-dev，前端继续 5174，后端 readiness 检查通过。用户已有文档改动保留；仅提交本次 UX 规范追加段落。此切片是主计划 P4 的增量，不代表主计划 P3/P4 或 GPU 路线全部完成。
- 下一领域切片为 Expected→实际 Component 的显式 realization；当前契约已有读取对象，但缺少独立关联/解除命令与资产级 Expected 对账入口，需先补齐既有 OpenAPI，再实现数量/型号/父级/时态约束及 UI。槽位安装、MIG、IPAM、固定 Revision/消费者仍按既定后续顺序，不列为本次完成项。

### 2026-11-10 — 收敛交付粒度与硬件型号审核修复

- 根据用户反馈，后续以四个较大业务验收包推进：①硬件组成（Expected 对账/realization、槽位安装替换历史、嵌套组件及 GPU/MIG 身份）；②连接与位置（接口端口、线缆、机柜/供电、IPAM 提交与恢复）；③共享事实（固定 Revision、三消费者投影、Observation/Outbox 一致性）；④整体交付（五页面完整交互、搜索/批量/历史、代表性工程链与性能）。这只是执行组织，不替换主实施计划 P0–P6 或 GPU 专项 P0–P3，不取消任何设计要求。
- 不再将导航/展示/单个接口分别作为业务完成口径；每包联合实现后端、契约、前端，再做关键路径验收。当前继续硬件组成；下列修复不表示该包已完成。
- 修复 inventory reconciliation 非空 model_revision_id 校验引用不存在的 cmdb.model，改为真实 product_model。无 API/schema 变更。集成测试通过正式 API 创建并发布 GPU 型号 Revision，再完成 Observation→人工审核→物理 GPU 查询，确认精确型号保留；后续型号未知的观察不会清空已确认型号。
- 独立临时数据库 goose 1–17 与 CMDB 集成测试通过，测试数据库自动清理。Expected realization、安装/MIG 等仍未完成，不能从本修复推断完成。

### 2026-11-10 — 硬件组成联合交付：Expected 对账、物理槽位、安装替换

- 复用 Asset 360 硬件 Tab，一起实现预期对账、关联/解除、实际父级/槽位、记录物理槽位、安装/替换/移除、valid_at/known_at 历史查询；没有拆分新的业务管理页面。中英双语，共享 Sheet/Select/Table/Token，权限与错误恢复。
- OpenAPI 增加资产级 Expected/Realization、物理 slots 和 installation 查询/关闭；补齐既有 installation POST 的资产 If-Match 和必需来源证据。实际生成 Go/TS 客户端及 sqlc models，不手写并行 DTO。
- Schema 18：realization identity/period、physical slot、installation period，tenant composite FK、双时态排他、预期数量约束、Host/type/exact-model 检查。型号重绑关闭旧 Expected 关联并保留获知历史；不创建/删除物理组件。物理槽位为独立位置，不能从 Expected 聚合模板自动变为实物。
- 安装/替换更新组件父级/槽位双时态、组件及根资产版本、审计/Outbox/幂等回执，同事务。嵌套槽位父级可为实际组件，禁止自环/祖先环。拆除不自动退役，物理身份仍可查询。观察富化保留已确认 parent/slot；精确型号变化结束不再匹配的关联。
- 关键 API 集成覆盖：真实型号发布及绑定→数量对账→实物关联→重复提交/过期版本/越权→解除/历史→回溯重绑；物理槽位→安装→占用冲突→显式替换→历史→移除；嵌套及循环拒绝。浏览器新增 `tests/cmdb-composition.spec.ts` 完整走通同一操作链，390px 无页面溢出；保留已有硬件浏览器测试，未覆盖它们。
- 准确边界：本次是硬件能力包的联合增量，仍不表示完整 CMDB 或 GPU 专项完成。MIG/GI/CI 代际实体调解、PCIe/NVLink/HCA/IB 专业关系、跨 Host 转移、消费者固定 Revision 等仍待后续；不虚构采集器或外部硬件行为。当前安装命令只记录有来源的 observed 事实，不绕过 verified 权威流程。
- 验证结果：空库 goose 1–18 与集中 CMDB 集成通过；Go 客户端/HTTP 契约编译测试、vet、前端 TS/生产构建、目标 ESLint、生成漂移检查通过。浏览器完整链路通过；视觉检查后修正长组件名称/证据列的换行。保留既有 bundle 体积提示，不为此引入新框架或无关重构。
- 已部署至 keel-v2-dev：开发库 goose 18、后端 healthy，readiness database/logs/secrets/storage 均 available，前端继续 0.0.0.0:5174。未将浏览器夹具写入开发业务库，未修改用户原有文档变更。

### 2026-11-10 — MIG 代际身份、观察审核与历史前后端闭环

- 主计划 P3/P4、GPU 专项 P0/P1 的联合增量；两套编号仍分别使用，不表示 GPU 路线全部完成。复用 `gpu.mig_hierarchy` Observation、现有字段权威和人工来源登记；可显式批准 MIG field_paths，原有注册保持原权限，未启用外部 AI/DCGM/NVML 采集器。
- Schema 19：typed MIG generation/configuration period/resource/resource period/review。物理 GPU 与 GI/CI 动态 CI 分离；同一 GPU/代际/GI 内 CI 编号唯一，两个 GI 的 CI=0 不冲突；数据库约束 parent family/GPU/epoch、配置/父 GI 的时态覆盖、不可变身份/Profile，禁止重新打开旧代际。动态实例不计入物理组件数量。
- 首次/新代际必须完整快照；同代际部分快照不删除未出现的实例；完整切换关闭旧资源/别名，复制历史时同步重映射 CI→GI alias。较旧/同时间快照不能回退当前事实；UNKNOWN 留证据、不清空层级。人工审核确认层级事实仍为 observed，不伪造硬件 verified。
- 复用根资产→GPU 锁序、项目授权、幂等；资源/GI/CI/别名分批 COPY，历史关闭、事件及 Outbox 集合写入。审核理由/证据/回执同事务。MIG lookup 保持动态 matched_ci，并返回其物理 GPU、Host 和型号上下文。
- 前端在实际 GPU 行展开 MIG 详情，提供 GI/CI 当前与双时态历史、采集来源批准、结构化 GI/CI 快照录入、候选预览及采纳/拒绝。无需手填内部 UUID；按同代际真实身份复用，Profile/UUID 未采集则不推断。中英双语、分页、错误恢复、禁用权限、加载/未知/显式空状态；复用共享组件，没有独立审批产品。
- 关键集成覆盖两个 GI 下 CI=0、父级 lookup、部分快照保留、完整换代新 CI、旧代际拒绝、历史/历史别名父引用还原、跨租户、幂等重放、空层级与物理计数隔离。真实浏览器走通登记来源→两 GI/CI 录入→审核→新代际→当前/历史切换；桌面与 390px 视觉检查、无页面横向溢出通过。
- 剩余：PCIe/NVLink/NVSwitch/HCA/IB 专业关系、跨 Host 转移、实际 DCGM/NVML/调度器适配与 allocation 投影、固定 Revision/三消费者闭环仍未完成；本次不虚构硬件行为或运行时分配，也不宣称硬件包/整个 CMDB 已完成。下一步按既定硬件包补齐专业关系，再进入连接/位置/IPAM。
- 验证：空库 goose 1–19 + 集中 CMDB 集成通过；Go 客户端/HTTP 契约编译测试、vet、生成漂移检查、前端 TS/生产构建和目标 ESLint 通过。仅针对新链路开展浏览器验收，保留已有 bundle 体积提示，没有重跑登录等无关流程。后续契约说明同步后重新生成产物。
- 已部署 keel-v2-dev / schema 19；后端 healthy，readiness database/logs/secrets/storage 全部 available；前端继续 0.0.0.0:5174。隔离浏览器 API/Vite、测试库和测试会话文件已清理，未向开发业务库写入示例 GPU/MIG 数据。用户已有未提交文件与文档变更保持原样，仅提交本次新增规范段落。

### 2026-11-10 — PCIe / NVLink 物理互连事实闭环

- 主计划 P3/P4 与 GPU 专项 P1 增量，不混淆编号、不宣称硬件包/CMDB 全部完成。遵循 CMDB-DOMAIN-AND-BACKEND-SUMMARY 导航指向的领域标准。按用户新增参考读取 `/home/ubuntu/keel-dev/docs/modules/topology.md` 及其 visualization API 字段说明，只作消费者证据，未查看/移植旧代码。旧 snapshot_id 修订指纹不替代 V2 不可变 CMDB Revision。
- Schema 20：typed hardware_relation/period/review；稳定关系身份、租户端点 FK、observed 层、来源带宽可未知、双时态历史。数据库负责 PCIe 单父级、同 Host、无环/有界递归、NVLink GPU/NVSwitch 类型及方向/技术约束。NVLink 双向端点规范化、允许多个对端和有证据的跨 Host 连接，不伪造 NVL72 结构。HCA 可作为物理 PCIe 端点；HCA→IB Port/声明 fabric/domain 成员关系等待真实端口/域实体，未用占位 CI 实现。
- 复用 topology.relationship Observation 和来源批准；新增候选列表/审核 API。审核重查双方权限、原生产者工程范围、证据、策略、If-Match；事实、双方 CI revision/事件/Outbox、审核及幂等回执同事务。修正关系来源顺序按具体端点/关系比较，避免不同连接相互误判历史；时间精度与 PostgreSQL 微秒一致。明确结束保留历史；未知/缺失不删除关系。
- Asset 360 硬件行内互连详情支持选择真实组件、记录/审核、当前和双时态查询；关系与位置页显示明确关系类型，Host 查询含其硬件互连。中英双语、共享表格/Sheet/Select、来源分页、错误恢复、权限禁用、移动端内部滚动。未重做拓扑页面或启用外部采集器。
- 本次验收聚焦新关系不变量及真实业务链，不重审整个 GPU 模型。后续靠本次自动化测试保持规则，真正跨模块消费验证留在固定 Revision/三消费者集成阶段，不能以本次页面/API 成功替代。
- 验证通过：空库 goose 1–20、集中 CMDB 领域集成（PCIe 第二父级/环路/自环/跨 Host 拒绝，NVLink 多对端/反向重复/GPU→NVSwitch/跨 Host、HCA 错作 NVLink 端点拒绝，明确结束/重建/属性保护/双时态/稳定 ID/重放/越权/不可变身份）。GPU UUID 查询同步读取同一互连事实，已断言与关系查询一致；这不是三消费者集成验收。Go 契约编译、vet、生成漂移、TS、目标 ESLint 和生产构建通过，保留已有 bundle 体积提示。真实浏览器 1 条完整操作链通过；桌面/390px 视觉检查通过。后续修改仅增加同一读侧投影及关闭属性保护，相应 Go 集成已通过。
- 剩余：真实 HCA/IB Port、NVLink domain/IB fabric 实体及成员关系、接口/连接/位置/IPAM、跨 Host 物理转移、真实适配器、固定 Revision 与三消费者实际集成及整体性能验收。下一步结合端口/接口领域实现 HCA/IB 连接与身份，不能把这次 PCIe/NVLink 完成等同于 GPU 专项 P1 完成。
- 已部署到 `keel-v2-dev-backend`（Compose 项目 `keel-v2-dev`），开发库 schema 20，8082 readiness 的 database/logs/secrets/storage 全部 available；前端仍为现有 0.0.0.0:5174。隔离浏览器 API/Vite、测试数据库和测试会话文件已清理。未写入开发库示例硬件，未改用户既有文档内容；共享 UX/API Inventory 只提交本次追加段落。

### 2026-11-10 — HCA/网络端点与点到点物理连接闭环

- 主计划 P3/P4、GPU 专项 HCA/IB 身份的联合增量；两套路线编号不混用，未宣称硬件包/连接位置包/整个 CMDB 完成。
- Schema 21–22：typed termination_point、Port/Interface 双时态 period、physical_connection、connection period 与数据库自动维护的 occupancy。物理父级为资产或实际组件，HCA 端口身份不永久绑定某个 Host；权限沿当前物理归属计算。HCA→Port 和 connected_to 与业务查询使用同一事实投影。
- IB Port GUID 可从未知补录到同一 CI，已知 GUID 不可覆盖；历史 period 保留当时的未知。MAC 是接口的 scoped alias。接口映射必须指向相同物理归属/事实层的真实端口；能力、配置、运行速度分离，后两者当前保持未知。手工证据命令不冒充外部 Observation 生产者，不伪造 verified。
- 物理点到点连接解析实际端口，按双方授权根锁序与项目范围校验；同一事实层/时间不可重复占用，planned/observed 独立。连接期间禁止静默改绑接口/改变端口技术；明确结束释放占用并保留双时态历史。可引用已授权 cable 资产，未知线缆保持 null；该排他规则不套用于 NVLink 多对端或 IB 逻辑关系。
- OpenAPI 新增端点登记/更正与连接结束；实现既有端点/连接查询、物理连接创建。端点使用根资产 If-Match，连接结束使用连接版本；证据/时间/幂等/事件/Outbox 同事务。生成 Go/TypeScript 客户端与 SQL 类型，未手写另一套 API 模型。
- Asset 360 增加接口端口/连接关系，关系与位置工作区复用连接组件；共享组件、双语、来源/未知状态、权限、游标、历史、错误恢复。查询时间按浏览器本地时区转 UTC，真实组件/端口选择不要求填写内部 ID。桌面与 390px 检查无页面横向溢出。
- 验证通过：独立空库 goose 1–22、集中 CMDB 集成（GUID 唯一/未知富化/旧时间未知、错误物理父级、MAC/映射更正、HCA 关系、占用冲突、planned 并存、连接期间改绑拒绝、结束/重放/旧版本/历史/释放后复用、跨租户）；Go vet/契约编译测试、生成漂移、目标 ESLint、TS/生产构建通过。真实浏览器完成 HCA 端口→接口映射→更正→物理连接→结束→历史查询；测试硬件通过真实 API 建立。保留已有 bundle 体积提示，不反复重审 GPU 关系模型。
- 已部署 keel-v2-dev-backend，开发库 schema 22，8082 readiness database/logs/secrets/storage 全部 available；前端继续现有 0.0.0.0:5174。测试仅使用隔离数据库，未向开发库灌入测试硬件。规范更新至既有 Backend/API/DB/UX/API Inventory；用户原有未提交文档保持不变。
- 后续继续连接与位置能力包：实际线缆专业属性/机柜与供电/IPAM 提交恢复；IB fabric/NVLink domain 成员、跨 Host 转移、breakout/LAG、真实适配器、固定 Revision 与三个消费者实际集成仍待完成。本次不以页面可调用替代共享工程事实交付。

### 2026-11-10 — 机柜上架、更正、下架与历史查询闭环

- 遵循主计划 P3/P4 的 RackPlacement 与关系/位置工作区要求；GPU 专项 P0–P3 编号继续独立，未重复审查已建立的 GPU 关系。CMDB-DOMAIN-AND-BACKEND-SUMMARY 作为权威导航，落实其指向的 Canonical/Asset Rules、Backend、Authority、Temporal、API、DB、Query 与 UX 规范。
- Schema 23：typed rack_placement identity/period、半 U 范围、front/rear/both、精确 rack/device ModelRevision、容量、可选型号高度例外、来源和双时态。数据库排他约束防止同事实层/时间的 U+Face 占用及同设备多位置；both 与 front/rear 均冲突，planned/observed 独立。稳定关系身份不能改 rack/asset/fact layer；换柜明确结束旧关系后创建新关系。
- 容量来自生效时间精确绑定的已发布机柜型号，不使用设备 u_height 代替 rack_height_u。未知容量不能假装校验通过；未知设备高度不默认 1U，安装面不默认 front。已知型号高度不匹配需明确例外证据；普通更换型号不能缩小已占用机柜容量或静默违背设备高度。历史截断副本保留原型号知识，不用后来的绑定重写历史。
- 新增资产位置/机柜几何查询与明确下架 API，落实既有位置列表/创建/PATCH；补齐证据、有效时间、幂等与 known_at。PATCH/下架使用 Placement If-Match。双方授权根按固定顺序锁定，位置事实、双方资产版本/Change/Outbox/回执同事务；历史查询仍检查当前权限。mounted_at 与 rack_id 资产过滤直接读取相同 period，不复制页面关系事实。
- Asset 360 与关系与位置复用 Placements UI；实际型号容量、设备/机柜名称、U/面、事实层、来源、历史和例外分层展示。冲突在同一 Sheet 显示真实授权占用，保留输入供修正；中英双语、共享控件、分页、错误恢复、禁用、提交、URL 恢复及移动端内部滚动。关系工作区 Tab/rack 查询可刷新恢复；没有新增拓扑画布或另建视觉体系。
- 验证通过：空库 goose 1–23 和集中 CMDB 集成，覆盖容量上界、半 U、双面冲突、前后面独立、规划/观测并存、位置更正身份/历史、过期版本、下架/重放/释放复用、跨租户、型号高度例外及清除拒绝、直接 DB 越界拒绝、rack_id 过滤、mounted_at 一致、缩小机柜型号绑定拒绝并完整回滚。Go vet/契约编译、生成漂移、目标 ESLint、TS/生产构建通过；保留既有 bundle 体积提示。
- 真实浏览器使用独立测试库和 API 建立/审核/发布 52U 型号与资产，走通上架→冲突→原表单查看占用并修正→更正→下架→双时态历史→关系工作区 URL 恢复。1440px/390px 验收通过，页面无整体横向溢出；未 SQL 注入业务位置事实，未向开发业务库写入测试设备。
- 已部署 keel-v2-dev-backend，开发库 schema 23，8082 readiness database/logs/secrets/storage 全部 available；现有前端保持 0.0.0.0:5174。测试 API/Vite、独立测试数据库和会话文件已清理。规范同步至原 Backend/API/DB/UX/API Inventory；用户既有文档改动保留，公共脏文件只提交本次追加段落。
- 边界/后续：U 校验不等于物理适配或 verified 验收；实测机柜几何、导轨/坐标、深度/门体/承重完整评估仍显示 not_evaluable，供电关系/实际线缆属性/IPAM 提交恢复继续连接与位置能力包。跨 Host 转移、IB fabric/NVLink domain、真实适配器、固定 Revision/三消费者实际集成与整体性能仍未完成；本次不宣称完整位置与电力或整个 CMDB 交付。

### 2026-11-10 — IPAM 地址空间基础前后端闭环

- 按平台 Phase 3 的 IPAM Domain Service 路线推进主计划 P3/P4；与 GPU 专项 P0–P3 分开计量，没有重新检查已验证的 GPU 关系模型。当前先落实已明确的地址域/前缀契约，不伪造尚未实现的 IP Plan/CMDB Revision 或供电端口规则。
- Schema 24：cmdb.ip_address_domain / ip_prefix。项目/部署/租户范围形状与复合 FK、稳定身份、native cidr/inet、同地址域规范化前缀唯一、同地址族/网段内网关约束。父子前缀允许共存，相同 CIDR 可以存在于不同地址域；名称不是身份主键。网关未知保持 null，不猜测 network+1，不把 VRF 引用变成网络配置。
- 既有 cmdb.ipam.read/manage 权限入库，按角色基线仅给 protected NE 默认项目授权；DL/DE/其他角色须显式授权，资产编辑权限不会自动扩大。后端复用 IAM EngineeringGrants/Project CheckEngineeringScope，过滤先于分页；跨租户/项目/部署伪造被拒绝。登记通过既有事务、审计与幂等回执，同 key 重试返回同一身份并重新检查写权限。
- 实现已有地址域/前缀 GET/POST，新增地址域单项 GET 供真实名称与 URL 恢复；读取补齐 scope_type/description/created_at 与 gateway_ip/valid_from。实际生成 Go/TS 客户端和 sqlc 类型，生成漂移通过。
- “关系与位置 → 地址空间”复用全局组件/Token/RHF/TanStack，未添加一级产品模块。域/前缀分页、选择和刷新恢复、项目上下文切换、只读/无权限、空/错误/加载/提交状态、中英双语。CIDR/IP 真实文本+复制，IPv6 前缀长度不拆行；移动端表格内部滚动。越界网关和重复 CIDR 在原表单恢复，不抹掉输入。
- 验证：空库 goose 1–24 与集中 CMDB 集成通过，覆盖项目/部署范围、错误部署、租户范围默认拒绝、跨租户、单项读取、幂等、IPv4/IPv6 归一、同域重复/跨域复用、父子前缀、未知网关、错误地址族/越界网关、游标换过滤器拒绝、DB 越界/跨租户引用/身份修改拒绝。Go vet/契约编译、生成漂移、TS/生产构建与目标 ESLint 通过。真实浏览器使用独立库走通地址域→IPv4 错误修复→重复前缀修复为 IPv6→URL 刷新→390px；桌面/手机验收通过。没有向开发库注入测试业务数据，保留已有 bundle 体积提示。
- 已部署 keel-v2-dev-backend，开发库 schema 24，8082 readiness database/logs/secrets/storage 全部 available；前端仍 0.0.0.0:5174。隔离浏览器 API/Vite、测试库及会话文件已清理。用户既有未提交文档改动保留；共享 UX/API Inventory 仅提交本次新增段落。
- 明确依赖：租户级地址域要求显式 tenant-scope IPAM grant，但当前公开角色编辑只接受与角色相同 scope 的 permission，而 IPAM permissions 是 project scope。因此当前可用 UI 是项目/部署地址域，租户级授权创建/共享机制仍待明确；未为此重构 RBAC，也未绕过权限。供电当前只有 powered_by 关系及通用观测定义，端口级电气角色/规则不应靠猜测落库。
- 未完成（后续用户指令已明确：等待 Fabric 定制设计，不作为当前自动启动任务）：Interface IP Assignment、分配冲突/时态、all-or-nothing 批量、Draft/Validate/Commit、IP Plan Revision 和分配/发布失败恢复。Kickoff 发布仍作为后续模块依赖，Fabric 不能消费未发布计划。当前地址空间记录不是地址分配，不证明三消费者已经共享事实。供电、线缆专业属性、完整机柜物理适配、跨 Host/IB domain、外部适配器及最终性能/消费者验收仍在总计划中。


### 2026-11-10 — 用户明确 Fabric 依赖边界与前置验收口径

- IP 分配相关业务等待 Fabric 定制设计确认后开发；当前只允许按既定数据规范完成独立于 Fabric 策略的 CMDB 准备与验证，不自行决定地址池、保留地址、网关策略、VRF/VLAN 配置或批量分配/发布流程。覆盖上一节原先“下一步联合完成 IP 分配”的错误排期。
- CMDB-DOMAIN-AND-BACKEND-SUMMARY.md 是参考导航（文件自身声明 Navigation Only），不是另一套资产规则权威；实现仍遵循其指向的 Canonical、Asset Rules、Backend、API、Authority、Temporal、Query、DB 与全局/模块 UX。
- 已完成的地址空间前置：AddressDomain/Prefix 真实 API 与强类型数据、原生 IPv4/IPv6、同域前缀去重/跨域复用、网关基本合法性、作用域与权限、幂等、生成客户端、前后端及浏览器验收。上述验证已有记录，不为本次边界确认重跑测试。
- 尚不能声明“全部可前置工作完成”：通用固定 CMDB Revision 与历史事实一致读取、对现有三消费者数据契约的 CMDB 侧准备及验证、其余未完成 CMDB 专业事实仍在实施计划内。只做现有契约明确、无需猜测 Fabric 业务的部分；真实跨模块消费验收等待对应模块可用，不用模拟成功替代。
- 本次仅更正交接记录，不修改代码/API/schema，不启动 IP 分配，也不重开已冻结契约审查。租户级共享地址域授权缺口保持待明确状态。

### 2026-11-10 — 收敛本阶段范围；固定事实版本、线缆规格与身份检索联合交付

- 用户新增 CMDB-DOMAIN-AND-BACKEND-SUMMARY 的资产规则/本阶段数据类型要求已阅读。按具体消费者需求逐步富化，重点完成必需数据类型和可执行规则，不把完整 Redfish/DCIM/电力仿真、所有厂商目录、无消费者的图关系变成当前交付条件。此前聊天中将跨 Host/IB 域/全部外部适配器等一概列为本轮必做，范围口径过宽；是否当期实现依据实际阶段消费者要求。IP 分配仍等待 Fabric 定制，Provision 配置继承和发布/真实消费留在所属模块。现有 GPU 关系规则由既有自动化保证，不逐页重审。
- Schema 25：revision/revision_member 保存不可变 manifest 与强类型精确版本 FK；repeatable-read 捕获授权范围内时态关联资产，COPY 写成员。包括 AssetVersion、归属、型号/Expected、组件/安装/realization、MIG、端口/接口、连接、机柜、互连、别名、观测和线缆事实。成员封存、历史引用、稳定哈希、当前权限复查、幂等回执同事务。不存在版本返回 REVISION_NOT_FOUND，不回退 latest。额外并发捕获冲突返回可用同 key 恢复的 409。
- 落实既有 POST /cmdb/revisions、GET /cmdb/revisions/{revisionId}。总览增加轻量保存/读取版本清单，URL 可恢复，显示真实分区数量与 valid/known cut，checksum 渐进展开；实时资产列表明确仍为当前数据。此处是 CMDB 版本清单/成员基础，不等于已实现 Release-bound 三消费者投影或实际集成。
- Cable 作为稳定 cable Asset，增加 typed cable_period 的介质、连接器、长度、额定速率、部件号、事实层、证据和双时态；规划/观测并存，修改保留历史，未知保持显式未知/NULL。落实已有 GET cable 并补齐 PUT 命令与历史参数、生成 Go/TS 客户端。Asset360 复用身份 Tab/Sheet，支持分层登记、更正、来源和历史。线缆规格登记不冒充连接器/光模块兼容性验证或物理连通性验收。
- 实现既有 GET /cmdb/search；资产清单 q 支持型号名称、接口 MAC/组件别名反查当前所属资产。MAC 规范化只用于查找，不改变身份；跨租户过滤先于分页。补齐前端 cable/bmc_or_manager 类型入口及 router/storage_appliance/switch_tray 等已有端点功能展示。
- 针对新增链路验证：空库 goose 1–25 和 CMDB 领域集成通过（版本重放/变更后原清单及精确版本不变/成员封存/当前权限撤销/跨租户；线缆未知、事实分层、有效与获知历史；MAC→Interface→Host 检索）。Go vet/契约编译、生成漂移、TS/目标 ESLint/构建通过；既有 TanStack React Compiler 与 bundle 体积提示未另行重构。新增浏览器 Revision 保存→刷新/移动端、Cable 规划→观测分层→刷新/移动端通过。
- 浏览器实际发现并修复 URL 导航过渡时旧规划数据可能进入观测表单：事实层立即同步，查询就绪后才允许编辑，且只采用对应事实层数据。没有用规划值冒充观测富化。测试业务只在独立库，不向开发业务库导入演示硬件。
- 仍未完成：消费者投影的 CMDB 读侧与真实 Release 集成、当前要求中剩余批量/历史交互及必要规则收口、最终有针对性的性能/交付验收。不能把新增清单入口说成 CMDB 整体完成，也不继续使用缺乏逐条验收依据的总体百分比。
- 本轮已部署 `keel-v2-dev-backend`，开发库 schema 25；8082 readiness 的 database/logs/secrets/storage 全部 available，前端保持现有 0.0.0.0:5174。生成漂移与最终前端构建已通过。

### 2026-11-10 — 同型号资产批量绑定与例外恢复

- 落实本阶段“64 台同型号服务器复用一次模板、单独处理例外”的要求：资产清单增加跨页选择、同类型批量绑定、选择项 CSV 导出，复用原型号目录、预览与共享 Sheet，不增加独立管理页面。选择按租户/项目/部署隔离；批量结果逐台显示，刷新失败项后只重试失败项。
- 新增 POST /api/v1/cmdb/assets/model-bindings/bulk，输入明确 model_revision_id 与每台 asset_id/revision，1–200 项；返回既有 CmdbBulkResult。全量授权检查、稳定顺序锁定、单项 savepoint、原 applyModelBinding 领域规则与预期结构生成、成功项和批次幂等回执同事务。版本冲突不吞掉其他设备的成功结果；意外数据库错误整批回滚。不新增表或修改 schema，仍为 25。
- 验证：64 台实际 API 集成中 63 成功/1 过期冲突；重放不重复绑定，失败项无残留，刷新后单项成功，越权拒绝。只运行新增 BulkModelBinding 子测试及必要共享准备，没有重跑整个 GPU 关系测试。Go/TS 契约实际生成与漂移、前端构建和目标 ESLint 通过（保留已有 TanStack/bundle 提示）。独立库真实浏览器走通选择→CSV→模板→部分成功→刷新失败项→重试成功，桌面与移动端通过。
- 本项不代表型号以外全部批量操作、到货身份登记、消费者 Release 读侧或 CMDB 总体验收完成。型号规则仍由原服务验证；不引入 Fabric IP 分配与 Kickoff 工作流。
- 已部署 keel-v2-dev-backend；8082 readiness 四项 available，前端沿用 0.0.0.0:5174。用户原有设计文件改动保留，共享 UX/Inventory 只提交本次追加内容。

### 2026-11-10 — 身份别名双时态读取与历史展示

- 检查到货身份链路时确认：当前人工候选决策仅处理 hardware.inventory 组件，尚未完成设备级到货 SN 候选/确认写入。不能把直接修改 Asset.serial_number 或任意写 external_ref 当作到货闭环。后续必须按制造商/设备类别/适用范围识别，复用候选证据与人工确认，保持规划 CI 身份及事实历史；本次没有实现该写入流程。
- 先补齐真实读取缺口：GET /cmdb/ci/{ciId}/external-refs 增加 valid_at/known_at，任一提供即按两个时间过滤，另一时间默认当前；游标固定时间对并绑定过滤条件。不提供时间仍返回全部历史，保留既有消费者与历史调用语义。授权过滤沿用原实现。无需 schema 变更。
- Asset360 默认展示当前时间切片，显式显示查询时间，提供全部历史与有效/获知时间查询，URL 刷新可恢复。每条显示有效区间、知识区间与核实状态，不将历史记录或候选当作当前已验证身份。共享控件、中英双语、移动端保持现有视觉体系。
- 针对性集成 ExternalRefTimeCuts 通过：过期过滤、历史保持、未来知识不可见、固定分页、换过滤器拒绝、非法时间、跨租户拒绝。实际 Go/TS 生成与漂移、前端构建通过；真实浏览器当前→全部历史→刷新→历史切片→当前和 390px 检查通过。未重跑整个 GPU 关系模型。
- 已部署 keel-v2-dev-backend；8082 readiness 四项 available，前端仍为现有 0.0.0.0:5174。隔离测试服务、数据库及会话文件已清理。用户未提交文档改动保留。

### 2026-11-10 — 面向 Kickoff 接入的资产工作区与固定版本读取

- 用户明确优先完成当前 CMDB 领域服务/契约/五页必要交互，数据富化工作流留给 Kickoff；不再独立扩建 SN 产品流程，不以未来真实消费者未开发阻塞当前实现。此前“下一步单独做 SN 登记”的排期撤销；身份专属校验仍是通用富化中的规则，不意味着可以绕过身份/权威约束直接写事实。
- 落实已有 POST /cmdb/assets/bulk-update：复用单资产 applyAssetPatch，逐项版本检查和失败结果；先授权全部目标、稳定顺序锁定、savepoint 保留成功项，变更历史/Outbox/幂等回执同事务。缺少 revision 返回该项 REVISION_REQUIRED；模型、事实层、身份、生命周期不能通过普通 patch 越权改写。资产清单批量编辑名称/设备子类；冲突后重读失败项再编辑，不重发成功项。
- 落实已有 GET /cmdb/assets/{assetId}/overview：单 SQL 当前一致读汇总已登记物理组件、绑定型号预期数量、接口和授权可见连接。Asset360 显示真实摘要，未绑定型号显示未知；已登记为零不冒充完整发现或验收通过。完整 /360 多分区聚合接口不在本次完成清单中。
- 新增 GET /cmdb/revisions/{revisionId}/assets 与 CmdbRevisionAssetPage，读取 revision_member 精确引用的 AssetVersion、绑定及归属；响应携带原 CMDB snapshot reference，分页绑定 Revision/hash，始终重新检查当前授权。不使用 latest，不把当前名称混进历史。总览版本清单增加按需分页资产列表，明确“打开当前资产”会进入实时详情。此为 Kickoff 编制/共享事实读取基础，不绕过后续执行消费者的 published Release 要求。
- 无 schema 变更，仍为 25。专项 AssetWorkbench 与 PinnedCMDBRevision 集成通过（部分成功/过期版本/非法生命周期/缺版本/幂等/越权、真实预期数量、改名后固定读取与分页/权限撤销）。只跑这两条新增相关子测试，未重跑 GPU 全模型。Go/TS 实际生成与漂移、前端生产构建、目标 ESLint 通过；保留已有 bundle 提示。
- 真实浏览器通过批量选择→连续键入→部分成功→失败项重读编辑→成功、Asset360 未知/数量展示、固定版本资产与当前改名区分、URL 刷新、桌面/390px。测试使用独立库，不向开发业务库灌入数据。
- 范围仍需诚实区分：本次不是 CMDB 全部验收。完整 /360 分区聚合、通用富化中的设备身份确认写入、完整固定版本消费者投影尚未完成；Kickoff 的 Agent/导入审核/发布与 Fabric 的 IP 分配按所属模块开发，不在 CMDB 内重复建设。
- 已部署 keel-v2-dev-backend，8082 readiness database/logs/secrets/storage 全部 available；前端仍为 0.0.0.0:5174。Go vet 通过；隔离测试服务、数据库与会话文件已清理。用户已有未提交设计改动保留。


### 2026-11-10 — Asset 360 与共用身份富化闭环

- 实现既有 /360 与 /ci/{ciId}/history；360 在单个 repeatable-read 只读事务复用领域查询，返回类型化分区、截断状态和继续分页链接。未来配置/运行时分配/软件基线明确 unavailable。历史忠实显示变更记录；未记录的有效时间和来源保持 null，双时态事实通过原领域查询读取。
- 历史与来源 Tab 支持真实变更、各类来源回执、证据渐进展开和分页；候选受理不冒充正式事实。复用原 ReviewIdentity Sheet 完成设备 identity.external_ref 审核，不建立单独 SN 产品。审核后原规划 CI 保持不变，身份立即刷新；planned 状态不自动改为 verified。
- Schema 26：manufacturer-aware external_ref 排他规则与候选决策约束。同制造商/设备类别 SN 跨 provider 不得归属两个 CI；不同制造商允许相同 SN。更正保留有效/获知历史，直接数据库写入不能绕过约束。固定 Revision 的旧 NULL manufacturer 行哈希保持兼容。生成 Go/TS 契约及 SQL 类型。
- 定向 Asset360、AssetIdentityEnrichment 集成及两条真实浏览器业务链通过；空库迁移 1–26、前端构建、生成漂移通过。没有重跑整个 GPU 模型。用户未提交设计改动保留。
- 本阶段继续处理既有退役操作和 CMDB 固定版本读取缺口；不把未来 Kickoff Release/Fabric IP 策略/Provision 配置与真实消费者未开发等同于当前 CMDB 新增任务，也不宣称 CMDB 已整体完成。


### 2026-11-10 — 退役操作与固定型号/身份读取

- 已实现既有 POST /cmdb/assets/{assetId}/retire：权限、If-Match、幂等、原因、实际有效时间、变更事件/Outbox/AssetVersion 同事务。Schema 27 的 asset_retirement 保留不可改写的决策；不删除 CI、不修改事实层、不自动结束组件/连接/位置。未来时间不调度；有效时间不能早于资产创建。历史显示真实原因和有效时间。
- Asset360 共享 Sheet 提供原因输入、确认、版本冲突恢复；真实浏览器完成退役→历史→刷新→移动端。AssetRetirement 定向集成验证越权/幂等/过期版本/原因与时间/事件及证据不可改写，空库迁移 1–27 通过。
- 新增固定 Revision 的 /model-revisions 和 /external-refs 编制读取。型号返回原修订规格、预期模板与来源，排除可变目录生命周期 state；别名读取原成员引用，后续更正不影响原返回内容。沿用当前范围授权和游标、原 snapshot hash；不是 published Release 执行消费者入口。PinnedCatalog 定向集成通过。
- Go/TypeScript 实际生成、漂移检查、Go vet、前端构建和目标 ESLint 已通过。部署 keel-v2-dev-backend/schema 27，readiness 四项 available，5174 保持原访问方式。上轮被对话打断时仅剩文档/提交收尾；后台构建与测试已完成，没有等待中的开发任务。
- 尚未整体完成：完整消费者分区投影、必要批量交互与最终性能验收仍需推进；真实 published Release/三消费者集成依赖后续模块。Fabric 的 IP 分配策略按用户要求等待 Fabric，不在本轮扩建。


### 2026-11-10 — 资产清单批量操作闭环

- 完成设计要求的批量退役与设置项目归属，复用现有 AssetBatchEdit Sheet/逐项结果/失败项重读；选中资产只读展示，不把生命周期与项目归属当作普通字段编辑。支持项目/部署真实名称选择、权限禁用、原因/说明、确认、部分失败、保留输入、只重试失败项和移动端布局。
- 新增 POST /cmdb/assets/retire/bulk 与 /project-assignments/bulk（1–200 项，逐项资产 revision）。复用单项 applyRetirement/applyAssignment 与批量事务管线：全量授权、固定顺序锁、单项 savepoint、事件/Outbox/幂等回执。目的项目/部署在重放前也检查；只有成功关联消耗创建者待关联权限。保留既有身份、事实层和历史，不自动转移或覆盖关联。无新 schema，仍为 27。
- 定向 BulkRetirement/AssetWorkbench/BulkAssignment 集成通过；两条浏览器链分别覆盖部分成功→版本冲突→重读失败项→重试成功，原因保留、真实归属/退役状态及 390px 布局。Go/TS 生成与漂移、TS/生产构建、目标 ESLint/Go vet 通过；保留原 TanStack Compiler/bundle 提示。
- 已部署 keel-v2-dev-backend，readiness available。用户将重点收口到“支持 Kickoff 开发”的五页必要交互与性能验收；后续不继续扩建消费者业务或提前做 Fabric IP 策略。当前正在隔离测试库建立合成规模数据，性能尚未验收，不能宣称完成。


### 2026-11-10 — Kickoff 开发准备：五页交互与性能收口

- 总览、资产清单、资产 360、型号目录、关系与位置真实浏览器验收通过：导航、URL 刷新恢复、空结果、失败重试、390px 布局。批量编辑/型号绑定/归属/退役及冲突重试见此前验收记录。
- 修复实测连接池饥饿：事务内权限查询复用 DBTX，360/批量请求内复用权限集合，目标资产及目的范围仍逐项校验，不跨请求缓存。MaxConns=1 下 360、批量更新、租户型号创建通过。
- 资产列表使用资产根授权；搜索一次解析匹配资产，时间排序使用原生时间索引，保留游标协议。Schema 28 增加名称 trigram/组件身份索引；根资产非组件身份时跳过必为空的祖先递归，真实组件循环和时态规则保持。无 API 字段变更。
- 性能结果：docs/CMDB-PERFORMANCE-BASELINE.json；复现脚本 scripts/performance/cmdb.py、cmdb-write.py。共享 4 CPU/约 16 GB 开发机，1 万/5 万服务器，每台 8 GPU、2 端口、2 接口，5/20/50 并发六类读取无错误。5 万/50 并发 P95：清单 3.52s、总览近期列表 1.63s、搜索 0.61s、完整 360 0.63s、关系 2.92s、型号 0.15s。不同规模缓存/负载差异明显，不能推断规模越大越快。
- 真实批量更新 9600 项全部成功，版本/审计/Outbox 保留；5/20/50 并发约 263/318/281 项每秒，50 并发每批 64 项 P95 12.08s。高并发仍有排队延迟；这是测量基线，不宣称满足尚未定义的生产 SLO。大规模布线/位置/历史变更及同资产竞争写入未覆盖。
- 最终空库 goose 1–28、QueryHotPaths/Asset360BoundedPool/BulkAssignment/BulkRetirement/AssetWorkbench/PinnedCatalog 定向集成、Go vet、目标 ESLint、Python 编译、diff 检查通过；未重复生成不变的 OpenAPI，未重跑全 GPU 模型。已部署 keel-v2-dev-backend/schema 28；8082 readiness 四项 available，前端仍为 5174。
- 当前范围可转入 Kickoff 接入开发，不等于 P0–P6 全部验收。完整 published Release 消费投影及真实 Topology/Fabric/Provision 联调留在消费者实施；Fabric IP 分配继续等待 Fabric 设计。

### 2026-11-10 — 04-cmdb 设计差距审查

- 应用户要求按当前工作区设计与 ea2ecfc 实现做静态 review，结果：`docs/CMDB-DESIGN-IMPLEMENTATION-GAPS.md`。记录 11 项实现 gap、5 项延期/依赖、2 项证据不足和2项文档范围问题；逐项含来源、代码证据、影响、最小动作和阻塞边界。
- 修正交付表述：具备开始 Kickoff 接入开发的基础，不等于 Phase 3/主 P0–P6 全退出。三消费者 CMDB 投影仍是 CMDB 自身待实现职责，不能全推给后续模块；IPAM 策略依用户要求延期。
- OpenAPI 102 operation 对照 CMDB 注册匹配86、未注册16（资产关系1、消费者投影3、延期 IPAM12），不是完成百分比。五页工程摘要列/高级筛选/类型适用区、批量规划创建与规则结果仍有缺口。
- 本轮只新增审查记录和此交接条目，无业务/API/schema 修改，无重复生成或测试；既有用户未提交设计变更保留。


### 2026-11-10 — Kickoff 接入前置：批量规划、规则结果、工程快照与资产工作台

- 新增 POST /cmdb/assets/validate、/bulk-create：显式授权 Project/Deployment，Tenant 取会话；1–200 项，稳定 item_id/planned_asset_key，复用单资产规划规则；预检与持锁提交共用判断。COPY staging + 集合插入 CI/Asset/创建者待关联/AssetVersion/事件/Outbox，回执同事务；合法项保留、非法项逐项返回，重放重新授权；同项目规划键跨批次不重复建 CI。不自动关联项目，不接受 AI 自报已核实身份或伪装 source。当前仍接受经授权人工规划来源；可信 Kickoff producer enrollment 待所属模块接入。
- 返回版本化规划创建规则结果（item/rule/field/status/severity/evidence/blocks_scenario）；这是规划创建校验，不是完整场景 readiness/所有 CMDB 规则引擎。已有型号/位置等领域规则仍保持原专用结果。
- 实现既有 GET /cmdb/assets/{assetId}/relationships，复用 CI 关系领域查询并检查 Asset 身份。新增 GET /cmdb/revisions/{revisionId}/engineering，支持 components/realizations/slots/interfaces/ports/placements/cables/connections/relationships/expected_components；配合已有 assets/model-revisions/external-refs 固定读取供工程编制。只查 manifest 引用的 typed history；分页固定 revision/hash/section/limit，后续更正不混入。relationships 当前聚合已捕获的 component_of、PCIe/NVLink、connected_to、mounted_at，不冒称覆盖所有未来关系。
- Schema 29：revision_member 保存组件快照展示名并纳入新捕获的内容哈希；历史无展示名的组件分区返回 SNAPSHOT_SECTION_UNAVAILABLE，不用当前名称伪造历史，也不改写旧快照。原有快照入口不受影响。
- 资产清单新增型号/配置、SN 与独立核实状态、登记/预期组件数、带事实层的 Rack/U；摘要只补当前页一次集合查询。型号/生命周期/事实/机柜筛选与 URL 恢复、固定身份列；非服务器类型硬件区开放。型号选择复用现有目录组件，unknown 不冒充零或已验收。
- 定向 PlanningBatch/PinnedEngineering/PinnedCMDBRevision 通过：部分成功、200 项 COPY、幂等、跨批次去重、越权、事务 Outbox、组件改名/端口更正后固定读取、分页绑定。真实浏览器通过新增列、空结果、筛选刷新、Switch 硬件、390px。Go vet、实际 Go/TS 生成与漂移、生产构建、目标 ESLint 通过（既有 TanStack/compiler 与 bundle 提示保留）。空库迁移 1–29 通过。
- 当前页摘要变更后的定向 1k/5、20、50 并发列表实测无错误，P95 0.27/0.54/1.37s；详见 docs/CMDB-KICKOFF-PREPARATION-PERFORMANCE.json。不把前一版本 10k/50k 指标当本次新查询已重新测过，不重复全量压力测试。
- **尚未全部关闭 review gap**：G01 的三正式 Release 绑定消费者投影仍未实现；当前工程编制 endpoint 不是它的替代品。Release 权威查询服务尚未开发，不允许绕过发布验证或静默 latest。G08 仅关闭规划创建规则结果部分，未做全领域规则结果统一；G04/G05 部分补齐；IPAM 按用户要求延期。此状态必须继续保留，不宣称全部影响 Kickoff 发布的缺口已完成。

### 2026-11-10 — Kickoff 实施顺序与闭环依赖计划

- 按用户要求阅读当前 05-kickoff 设计、Schema、全局 Phase 4/运行依赖/设计体系及共享消费契约，保存 `docs/KICKOFF-DEVELOPMENT-IMPLEMENTATION-PLAN.md`。本轮仅计划，无业务/API/schema 修改，无部署及重复测试。
- 八步：可执行契约 → 文件与确定性候选 → Knowledge Sources/Pack/可选 Skill → 聚合审核与 CMDB commit → Topology 与公共 Release → Fabric 输入（待策略确认）→ Provisioning 目标继承 → 集中验收部署。每步记录前置、后端/前端、恢复及退出条件，附设计文档覆盖与跨模块关联表。
- 确认 kickoff.yaml 仍为空 paths，既有 worker 仅为基础；规划首步补齐可生成契约，不把 Markdown 当已实现 API。CMDB 三个正式消费者投影与对应 Release 同步完成，固定工程编制读取不能替代正式消费查询。
- 保留用户边界：不启用外部 AI；IP 分配等 Fabric 定制确认后开发；Greenfield 不做旧迁移回切；不提前做 Topology 五视图/执行产品。确定性可用、当前代码交付、完整 Phase 4 外部依赖验收分开记录。
- 下一步如获开发指令，从计划步骤 1 接步骤 2 开始，不重审整个 CMDB。

### 2026-11-10 — Kickoff 第 1 步可执行契约基线

- 用户“phase1”按刚确认的 Kickoff 八步计划解释为步骤 1，不重做平台 Login/Admin Phase 1。本轮完成契约与服务边界，未进入步骤 2 业务实现。
- `contracts/openapi/kickoff.yaml` 从空 paths 补齐为 49 个操作、73 个 authored Schema，并接入根 OpenAPI。覆盖多文件/ImportJob/chunk/candidate/evidence、聚合审核、Mapping Revision、三个场景 draft/readiness、不可变 Release/freshness/Receipt 查询、Admin Knowledge Sources/Pack。全部操作明确认证、既有权限和写入 CSRF/幂等；分页及条件输入结构可执行校验。
- 审核决定与正式 chunk commit 分开；202 仅代表受理。发布请求固定 readiness/scenario/CMDB/IPAM 引用，由服务端生成 hash 和封存；直接引用既有共享 Release Schema，没有重写 CMDB 契约。资产/型号/接口写入继续归 CMDB；Fabric 分配策略保持延期。
- `internal/kickoff/ports` 定义事务参与型规划接口、发布前 CMDB Revision 接口、发布后 Release 核查接口、可信消费者 Receipt/重试接口；这些接口在后续步骤实现，没有假成功实现。Receipt 不提供普通浏览器写入口，消费模块身份由服务端装配绑定。CMDB 三个正式投影仍按步骤 5–7 接入，不能宣称已实现。
- Skill persisted/model output 继续共用设计 Schema；补充按 source_kind 要求对应证据 ID，禁止模型权威 UUID/locator。Knowledge Pack 可为空的说明对齐无需知识包任务；厂商事实仍必须引用已批准包。实际 evidence 归属/存在性和动态领域子 Schema 校验在步骤 3 Runner 实现，协议测试不冒充运行时校验。
- 新增 Go Kickoff 生成客户端、bundle，扩展生成与漂移脚本；根 TS 类型/Go HTTP 类型真实生成。新枚举显式命名避免污染其他模块，readiness 服务仅适配生成器的 ReadinessStatusReady 常量名，HTTP wire 行为不变。
- 验证：40 个载荷正反例、全部 bundled Schema 编译、操作/权限/root 引用/分页/CSRF/幂等检查、真实生成 Go 客户端 HTTP 编解码通过；现有 readiness 定向测试、全 Go 包编译（不重复业务测试）、目标 Go vet、前端 tsc 通过。生成漂移及 OpenAPI lint 检查通过，既有共享契约/根 OIDC lint 提示保留。数据库无修改，不运行无关迁移/压力/浏览器测试，不部署未实现业务端点。
- 更新原 API 规范 §12、实施计划状态与本记录。所有 operation 标注 contract_only，未注册业务路由；知识来源服务未上线、外部 AI 未启用。下一步：步骤 2 的上传→扫描→确定性解析→证据/候选→任务恢复及真实前端。

### 2026-11-10 — Kickoff 第 2 步：资料导入与确定性候选

- 当前阶段为 Kickoff 八步计划的步骤 2。新增 `/kickoff` 总览任务摘要和 `/kickoff/imports` 工作台：共享 AppShell/tokens/shadcn、响应式双语、多文件上传、近期任务、后台轮询、例外优先候选、原始证据 Sheet、项目映射复用、取消/失败恢复。权限来自服务端 engineering-context，而非仅租户 Session 权限。
- 新增迁移 `00030_kickoff_ingestion.sql`：SourceDocument、ImportJob、ImportFile、StageRun、Section、ChunkRun、Mapping Profile/Revision、Evidence、Candidate、CommandReceipt。范围由后端校验；文件 S3 key 不接受浏览器任意指定。阶段/候选不是正式 CMDB 事实。
- 复用既有 MinIO、加密凭证、pgx/COPY、有限 PostgreSQL worker；真实 ClamAV INSTREAM 在解析前阻断感染/不可用文件。解析器 Excelize 2.10.1、Go CSV/JSON、yaml.v3 3.0.1、开发镜像固定 Poppler 25.04.0-r0。CSV UTF-8、JSON/YAML 对象数组、文本 PDF；没有 OCR 或外部 AI。
- 每 200 行事务保存候选/证据，最多 10 个 chunk 后让出 worker，从文件/行检查点恢复。文件 hash、项目 revision、Mapping/Schema/规则版本固定；取消和租约失效受锁保护，终止 worker 回写真实失败。重复文件复用原任务；显式 reprocess 创建新任务；重新映射保留历史候选和证据。
- 契约新增 sections GET、mapping POST，Import 增补真实 StageRun 与 project_revision；Go/TS/sqlc 生成文件同步。其他 review/Skill/scenario/release 操作仍 contract_only。正式身份匹配、CMDB 写入/审核、Knowledge Pack、SkillRunner、场景和 Release 未冒充完成。
- 定向验证：隔离空库迁移至 30；真实 PostgreSQL/MinIO/ClamAV 上传→解析→映射复用→重处理→取消恢复；2,001 行/11 chunks 的让出恢复且无重复；EICAR 测试文件隔离且零候选；既有 worker 租约/抢占/重试测试；XLSX/CSV/JSON/YAML 原值与定位、容器内真实 Poppler 文本/空 PDF；OpenAPI 响应 Schema 校验。Playwright 1440px/390px 真实 API 上传、证据、映射、刷新恢复与中英切换通过。
- 工程检查：前端 lint/TS/build 和全 Go 编译；已有 CMDB TanStack 编译器警告与前端包体提示保留，不在本步骤重构。仅清理本轮隔离测试库与临时对象，未动开发业务数据。
- 已部署到 `keel-v2-dev-backend` / 现有前端 5174，增加 `keel-v2-dev-clamav`。保留用户原有未提交设计文档。
- 当前边界：重试以未完成文件解析为单位，内部复用成功 chunk；`failed_chunk_ids` 的正式提交选择属于步骤 4。未识别/复杂 PDF 结构保留原始证据等待人工或步骤 3，不声称自动理解完成。
- 下一步：步骤 3——官方知识来源上传/扫描/人工批准、不可变 Knowledge Pack 与受约束 Go SkillRunner；继续保持外部 AI 关闭，先做协议与降级路径。

### 2026-11-10 — Kickoff 第 3 步：知识来源与受约束语义增强（外部 AI 关闭）

- 新增 Admin AI 现有路由的知识来源 Tab：双语/响应式共享组件，上传、扫描、真实原文分页、审核/拒绝/撤回、新修订、Pack 构建/回归结果/激活。浏览器实际验证 1440px 与 390px 上传→扫描→预览→审核；修复后台扫描完成后的原文缓存刷新。导入页明确显示 AI 禁用/不可用，不阻断人工映射。
- `00031_kickoff_knowledge.sql` 增加平台来源/文本块/不可变 Pack/激活指针/幂等命令、Skill 调用版本记录，以及模型结构化输出能力模式。复用有限 PostgreSQL worker，真实全局任务使用 null tenant/project；无伪造项目。原文存 MinIO，扫描先于解析，批量 COPY，失败/租约/权限撤回正确落状态。来源替代保留旧 Pack 可读；撤回停止检索并清除受影响的激活版本。
- API 的 Knowledge 操作改为 implemented；补充原文元数据、前置修订和回归结果。预览严格绑定 source_id/source_revision_id。Go/TS/sqlc 已生成并检查漂移。新导入固定 active Pack，旧任务不漂移。其他正式审核/场景/发布仍 contract_only。
- Go SkillRunner：代码拥有的版本化 prompt、动态封闭字段 Schema、最多 32 个/24KB 证据切片、凭据脱敏、最多一次 Schema 修复、项目/知识证据归属验证、服务端 ID/版本/locator 注入。初始适配器处理不确定资产文档 section，错误或不可用保留确定性结果；型号适用范围不明确时保持人工处理，不混入不相关代际知识。仅 staging/needs_input，正式 Resolver/Validator/CMDB 提交属于步骤 4。
- 补齐此前缺少的 OpenAI-compatible text Gateway：真实 SecretStore/授权/当前能力版本/允许租户/数据政策/上下文与输出限制、按 tenant/provider 并发及 import token 预算预留、有限 fallback、JSON Schema 校验、纯元数据 usage；拒绝模型工具调用/截断输出，禁用时零请求。能力测试只用合成文本，支持 JSON mode 或本地校验的 JSON text。**当前 server composition 仍明确关闭外部 AI**，未读取生产模型密钥或调用任何外部模型。
- NVIDIA 下载：`docs/knowledge/nvidia-source-manifest.json` + `var/knowledge-sources/nvidia/`（原文不进 Git）。11 份有效 PDF，共 166,513,024 bytes，含 B300/B200、H100/H200、GB200/GB300、SN5000/SN5610、ConnectX-7、Quantum-2/3、MIG、H100 机房设计、H200 SXM/NVL。另 1 份 LinkX PDF 实际为废弃通知，明确排除。全部下载原文经过 ClamAV；保留官方 URL/解析 URL/hash/版本证据/适用范围/许可。没有把网页链接清单冒充已批准知识。
- 资料状态必须准确：原文已在工作目录下载、扫描，**尚未上传开发环境 Admin 库、尚未批准/激活**。提供显式下载校验与经过正常认证的批量上传/扫描脚本；不伪造管理员会话或人工审批。未知版本保持未确认；旧版/预发布资料保持真实适用范围。当前 DCGM HTML 未冒充 PDF 或已覆盖来源。
- 验证：隔离空库迁移到 31；现有导入关键路径含禁用 Skill，知识来源/实际扫描/检索/替代版本/错误 revision/撤回及未知回归集失败通过；Runner 非法 JSON/字段/关系/跨项目或伪造证据/凭据脱敏/超时/一次修复测试通过；Gateway 本地 HTTP 协议、实际数据库授权/政策/旧能力版本/预算/使用量及 synthetic capability fallback 通过。前端 TS/build、目标 lint（保留原有 React Hook Form/TanStack 警告）、全 Go 编译、生成漂移检查通过。协议测试用本地模拟 Provider，绝不代表真实模型质量通过。
- 保留用户全部原有未提交设计改动。剩余门禁：真实 Provider/模型/Task Routing 配置及对应管理入口、实际 capability acceptance、官方资料上传人工审核及代表性文档质量评估。当前 Provider 页面仍是原有连接配置，不宣称模型/路由管理已开放。下一项可继续步骤 4 确定性聚合核查→CMDB；外部 AI 和 Fabric 分配边界保持关闭。
- 收尾修复：Markdown 批量分块时复制每块的章节定位值，避免复用可变指针导致所有块显示最后一章。新增两章节真实扫描/提取/游标分页断言通过；不改变契约或数据库。后端最终部署包含此修复。

### 2026-11-11 — Kickoff 第 4 步：审核、依赖提交与 CMDB 正式事实

- 交付范围是 `docs/KICKOFF-DEVELOPMENT-IMPLEMENTATION-PLAN.md` 步骤 4，不是整个平台 Phase 4。外部 AI 仍关闭；不进入场景 readiness/Release、Fabric 分配和 Provision 执行。
- 导入页复用共享组件实现问题分组、证据/旧新值抽屉、明确身份选择、带证据字段修正、共同型号批量选择、确认/驳回、依赖组入库预览、失败组重试和 CMDB 结果链接。批量选择型号是一次候选修正，不等同批准或发布型号。新增型号仍进入既有 CMDB Catalog Candidate → Validation → Review → Publication，不另造型号产品。
- 领域接口复用 CMDB 原有身份、项目关联、型号绑定、预期结构、规划端口/接口、P2P 和落位规则；抽出原事务内实现，HTTP 行为和授权保留。Kickoff 由服务端注入可信来源及 source revision/decision/evidence，不能通过 HTTP 自报 manual 或跳过权限。SN 仅提出 manufacturer/category 范围内 candidate 身份，不升级 verified，不允许覆盖/合并不同身份。
- 首次正式提交在同一受理事务捕获不可变 CMDB baseline，后续提交/重试固定该 ID；每个对象仍复核已审核 revision。模型绑定生成 expected component/slot/port；BOM 不产生 observed physical component，实际组件登记保留 CMDB Observation/Reconciliation 权威路径。未经审核的模板、未知型号、歧义、同一导入重复规划身份明确阻断，不以默认值补齐。
- 规划落位支持新增、移动、关闭；连接支持新增、精确旧端点对关闭，改线需明确审核旧关系移除和新关系新增。相同端口规格可复用；不同规格不能静默覆盖。observed 关系不能被 Kickoff 计划移除。IP/配置/供电等后续场景资料保留证据，不假装已形成正式事实。
- 新迁移 `00032_kickoff_review.sql`：候选解析/差异/选择/结果、review_revision、不可改写 review_decision/ChangeSet、chunk commit 状态、回执响应；worker 终止正确回写可恢复状态。资产/项目关联/型号/关系、来源、审核消费、ChangeSet、Outbox/checkpoint 共用事务；成功组保留，失败组回滚，重新映射不得覆盖已提交记录，defer 不被后台自动批准。
- 新增 OpenAPI `POST /kickoff/reviews/bulk-resolve-model`，实现原定 bulk-confirm/reject、resolve、commit、failed_chunk_ids 重试；新增候选 diff/choices、review_revision、chunk commit read models。Go/TS/sqlc 生成、编译与漂移检查通过。CMDB API 路由/消费者 DTO 未变。
- 验证：空库从 0 到 32；真实 PostgreSQL 域测试覆盖回滚、来源/关联、SN candidate 与冲突、过期 revision、端口/P2P/落位重叠、移动/关闭；审核集成测试在 ChangeSet 处注入故障验证事实/事件/审核消费原子回滚，然后重试/幂等回放；混合来源分为资产 → 两端口 → P2P 三个依赖组闭环；baseline 可读取、审核记录与 ChangeSet 不可改写。Playwright 1440/390 真实 API 完成证据查看→批量确认→入库→CMDB，非截图代替验收。
- 本步骤不声称完成全规模容量基准：10k/100k 级性能、完整多场景 Release 消费和真实外部 AI 评估仍按原计划步骤 8/对应场景门禁验收。保留已有 TanStack React Compiler 提示和前端大 chunk 构建提示，不借此重构全站。
- 部署：现有 `keel-v2-dev-backend` 启动迁移至 32；前端继续 5174。用户原有未提交设计文件保持原样。本次只提交 P4 相关代码、契约、迁移、定向测试和交接记录，不 push。
- 下一步：步骤 5，Topology 准备 + 公共 readiness/不可变 Release/固定 Revision 消费及 receipt；不提前实现 Fabric 分配策略。

### 2026-11-11 — AI Provider 最小 Responses 协议补充

- Provider 新增 `openai_responses`（保留 Chat Completions 默认），共享 Select 可选择、编辑回显；修复保存逻辑遗漏 protocol 的问题。OpenAPI 和 Go/TS 生成文件同步，无数据库 schema 变更。
- Gateway/合成能力测试按所选协议调用 `/responses`，使用 instructions/input、text.format、max_output_tokens 和 store=false；读取 message/output_text 和 usage，拒绝 incomplete/refusal/tool output，继续复用本地 JSON Schema 校验。协议参考 OpenAI 官方 Responses create 文档：https://developers.openai.com/api/reference/resources/responses/methods/create 。
- 已有 models/test 契约入口接入 TestModel，仅发送合成 JSON；核查 model/provider 归属及管理权限。provider 的 enable/test 和模型/路由管理仍是原有未开放范围，未伪称已完成。Kickoff 总开关从硬编码 false 改为 `KEEL_AI_ENABLED=true` 显式开启，Compose 默认 false，现有租户授权和 Provider policy 门禁保留。
- 当前开发库检查：0 个 Provider、0 个模型、0 条租户 AI Policy，5 个 Kickoff task profile 均未绑定模型。因此不能声称真实厂商 API 或实际 Kickoff 文档测试已通过；需提供实际 endpoint/key/model，再配置模型路由/租户授权并明确启用测试。未自动创建凭据或对外发送项目资料。
- 验证：两协议单元测试、真实隔离 PostgreSQL + SecretStore + 合成 HTTP Gateway 的路由/用量/权限/能力降级测试通过；前端 TS、定向 lint、OpenAPI lint 通过（既有 React Compiler/OIDC redirect 提示保留）。修改部署现有 keel-v2-dev。隔离测试数据库和临时 UI 测试身份清理，不改用户已有设计/上传资料。

### 2026-11-11 — AI Provider 创建页保存前测试连接

- 新增创建页“测试连接”按钮，使用当前地址/Key/协议，无须先保存；显示 pending、成功和具体认证/连接错误，编辑输入后清除旧结果。删除 AI 表单的“连接信息”标题、协议说明及推迟开发说明，OIDC 表单保持原样。
- OpenAPI 新增 `POST /api/v1/admin/ai/providers/test`，复用管理权限/CSRF/出站客户端，通过 `/models` 验证连接和认证；不写数据库、不保存 Key、不发送工程资料、不触发推理。Models 不可用明确报错，不宣称模型能力测试通过。Go/TS 契约生成，无数据库 schema 变更。
- 定向服务测试覆盖两种协议、正常/认证失败/端点错误；前端 TS、lint 和生成漂移检查通过。部署现有 keel-v2-dev，保留所有用户未提交文件。

### 2026-11-11 — Provider 连接错误详情展示修复

- 共享 API Client 保留后端 message；Admin 对没有已知翻译映射的错误展示实际 message，避免统一替换为“操作未完成，请重试”。已有已知错误翻译保持使用。
- 连接测试返回上游 HTTP 状态与 JSON error.message/message，网络失败返回实际 DNS/超时/连接原因；无 JSON 详情用 HTTP 状态文本，不展示任意 HTML；完整 API Key 脱敏，限制错误长度。新增无效地址专属错误。
- 定向 Go 测试验证上游错误详情与 Key 脱敏；前端 TS 检查及浏览器合成 HTTP 401 错误展示验证。无 API/schema 变更，部署现有环境。

### 2026-11-11 — Provider 模型配置缺口闭环

- 创建页增加模型 API 标识、请求上下文预算和输出上限；ProviderWrite 增补可选 initial_model，仅创建时使用，在现有事务中写 Provider + 首个 Model，避免保存两步造成半成品。编辑旧 Provider 不重建模型。
- 同一详情页提供模型列表/新增/编辑、真实合成 JSON 能力测试、测试后启用/停用，以及按既定 Kickoff task profile 绑定主模型；复用既有 Model/TaskProfile API 与 RBAC，不新建模型实体/路由产品。请求预算是配置值，不声称探测出模型实际最大容量。
- 实现原定 GET/POST/PATCH ai/models、GET/PUT ai/task-profiles；游标分页、If-Match、审计、模型归属约束。模型名/预算变更作废旧测试；启用和任务绑定核查当前 Provider revision 的测试结果。模型测试按已配置输出上限预算（最多 2048 tokens）及 Provider timeout（最多 30 秒），不再固定 64 tokens；HTTP 失败保留脱敏上游错误。
- Go/TS/OpenAPI 生成与漂移、定向 lint/TS 通过。隔离 PostgreSQL + 真实 SecretStore + 合成 Responses HTTP 测试覆盖原子创建→能力测试→启用→任务绑定、配置失效和过期写入；两协议 Gateway 隔离测试通过。实际浏览器验证创建 Provider+模型、详情回显、编辑、模型测试入口及 390px 无溢出。浏览器只配置合成地址/Key，未向外部服务发送资料；临时配置/身份已清理，审计保持不可改写。
- 无数据库 schema 变更；部署现有 keel-v2-dev，保留用户原有设计和上传资料。外部 AI 总开关仍默认 false，Provider 数据政策/租户授权门禁保持：模型测试及任务配置完成不等同于项目资料已获外发授权，也未宣称真实厂商模型/真实工程文档效果验收完成。

### 2026-11-11 — Provider 创建表单对齐

- 删除“模型配置”分栏标题，模型字段使用与连接字段相同的无标题容器，消除 240px 左侧偏移；协议选择框改为全宽，与输入框对齐。仅两处 JSX 调整，未改业务/API，未重复运行测试。

### 2026-11-11 — AI 任务解绑与地址规范化

- “当前主模型”旁增加“取消使用”，使用既有 TaskProfileWrite 将 primary_model_id 设为 null，保留 fallback/预算/数据类别；服务端仍核查权限与 If-Match。该动作只解除当前任务主模型绑定，不删除或停用模型。
- 基础地址和完整 /chat/completions、/responses、/models 地址统一提取 base 后按所选协议生成请求路径；保存、连接测试和实际推理共用处理，历史完整地址也能直接使用。不改变用户所选协议，不改已有数据/Key。
- 定向测试覆盖基础地址、完整地址与尾斜杠，以及两种协议和 /models 实际请求路径；前端 TS 检查。无 API/schema 变更，部署现有环境。

## 2026-11-11 — Kickoff Skill v2：对象存储切片与候选映射（当前只做 Skill）

- 用户再次明确本轮集中重写 Skill，不开发 P5/Release/Topology、不做聊天 Agent、不逐行调用模型。共同依据为本轮指定的 ingestion、Engineering Skill/Definition/Invocation/Knowledge、Canonical、Scenario、API、extraction schema、performance/acceptance、AI Gateway、全局设计与平台上下文文件，已阅读。
- 替换 `skill_pipeline.go` 的随机 UUID 排序取24个单元格、设备专用提取。解析分块保存到 S3/MinIO；`kickoff.parsed_artifact` 只存 chunk/object key/hash/size/parser revision。Runner读取首/中/尾分块中的完整代表行，保留列、公式、隐藏状态、locator和已有server-issued evidence ID，不把抽样结果冒充全量实体提取。
- Skill Definition 改为代码内嵌 `skill/definition.md`，版本 engineering-skill-v2/engineering-evidence-v2。Go `EngineeringSkillRunner` 组织闭合Schema、来源/任务上下文、敏感值处理、Gateway调用和候选校验；厂商任务仍要求固定批准Knowledge Pack，复用现有Search，不引入框架/工具调用/网络抓取。项目列映射本身不强制厂商知识。
- `SuggestMapping` 返回现有extraction envelope中的field_mapping候选，再转换为typed `KickoffMappingSuggestion`；只持久化section.mapping_suggestion及invocation，不插入可提交的资产候选。前端必要接入尚未做，生成API已能读取建议；现有映射确认API可保存并应用对应fields。未把这一点宣称完整UI闭环。
- 正式工程事实仍走已有 Mapping → deterministic normalize → bulk identity/relation resolver → validator/review → CMDB Domain Service。新增明确 `_ignore`（只忽略事实提取，原证据保留）、成对设备/端口列合成endpoint引用；缺一端保持待处理。字段/单位不确定不得补猜。重映射清除旧建议，保留历史候选/证据。
- 合同只增加KickoffMappingSuggestion与section可空建议，未改变冻结CMDB/extraction envelope。Go/TS/root+Kickoff bundle已生成。迁移为 `00033_kickoff_skill_documents.sql`。先前未应用的P5迁移草稿保留为 `00033_kickoff_topology_delivery.sql.pending`，不提交、不执行；未来恢复P5时必须重新编号。ports/Topology readiness草稿保持未提交，未新增P5操作。
- 验证：Runner schema/evidence/secret/disabled/repair边界、映射候选及paired-endpoint测试通过；XLSX/CSV source locator测试通过；隔离PostgreSQL+实际MinIO+ClamAV的TestIngestionLifecycle通过（测试替身只替代模型，包含对象切片→映射建议→人工确认API→重解析、历史、2001行checkpoint恢复）；测试对象和隔离库已清理。Go server build、前端TypeScript通过。没有外部模型调用，没有上传test.xlsx，没有全CMDB一致性回归。
- 限制必须保留：XLSX解析器当前仍以每Sheet首个非空行作为初始表头；任意多区域/多层表头结构识别和跨文件歧义任务的专用调用适配尚未闭环，不能称为所有复杂工程资料已可自动识别。这里交付的是重写后的文档映射核心，不是完整Kickoff P1–P5或全部Skill任务验收。后续继续在Skill内补结构识别/任务适配，再用获授权的真实模型做识别验证；不要跳回P5或扩张消费者。
- 外部AI运行开关和Tenant AI Policy未擅自打开。用户此前“开发完Skill再验证”的要求仍适用：未实现能力不以更多测试代替；真实Provider识别准确率没有验收结论。

## 2026-11-11 — Skill v2.1：区域解释与歧义审核接入

- 按用户“直接完成Skill”继续，未推进P5/Release/Topology。补齐上一记录所列的结构解释执行路径：source_region冻结源文件、Sheet、表头行区间、数据行区间和列区间；支持多层表头、上下分区与横向并列表。模型提出区域候选，用户可在原映射Sheet确认/修正；Go按坐标重解析，表头不产生资产，区域外资料仍保留后续解释。没有把首个非空行继续当作唯一不可修改的表头。
- 原映射页直接带出模型建议、normalizer/unit/enum、区域和警告；保留人工路径与明确忽略列。仍是原导入流程，不增加Agent聊天页。模型只产生候选，确认映射不等于确认资产或提交CMDB。
- 在确定性Resolver之后按16条有歧义候选组成受限上下文，跨源证据必须来自当前Import且经过服务端授权；推荐只允许既有授权候选ID。型号变体任务要求固定批准Knowledge Pack并做适用范围检索；缺包/无证据继续人工审核。明确规则失败不自动调用模型。建议单独存储并在原审核详情展示，不修改target/model绑定、规则结果、审核状态或CMDB；人工修正后清除过期建议。
- 已完成代际检查，等待下一组AI解释时不反复重跑全量身份/关系Resolver。区域按连续批次输出，避免横向表交错造成逐行数据库事务；继续200行COPY/checkpoint。源产物、证据、候选、正式事实保持分层。
- 契约：新增KickoffSourceRegion及mapping create/revision/read/suggestion中的可选source_region；Candidate可空semantic_suggestion；生成Go/TS/root+Kickoff契约。迁移00034增加mapping_revision.source_region、candidate.semantic_suggestion、import_job.resolved_generation；未修改CMDB冻结模型。
- 验证完成：区域多表头/横向双表/重复范围、Runner来源边界、映射候选与端接测试；隔离PostgreSQL/真实MinIO/ClamAV导入测试；Go编译与TS检查；实际浏览器经原页面确认CSV区域→保存映射→重解析，两设备正确、表头排除。临时测试库、S3对象、临时服务和测试工具清理。截图/tmp/keel-skill2-region.png。浏览器夹具曾缺本机对象存储信任配置与正确代理Host，修正夹具后通过，没有放宽产品规则。
- 当前完成的是XLSX/CSV领域Skill执行与人工确认闭环，不宣称“任何未知文件100%自动识别”。歧义/未知单位/缺知识仍按设计留待人工；现场能力与兼容性不靠模型常识补齐。真实Provider识别准确率尚未验收，没有向外部Provider发送test.xlsx，没有擅自打开Tenant AI Policy。下一步为获授权后的真实文件识别效果验收，不重新设计Skill或提前扩展P5。

## 2026-11-11 — Engineering Skill v3：整表语义、批量提取与候选连接图（已实测）

- 用户明确纠正：不能把识别能力限制成固定字段白名单；不得新增 XLSX 解析器。新流程：已有结构/区域产物 → 整体工程语义计划 → 完整字段/关系候选 → Go 批量提取 → 跨表别名、连接邻域和型号匹配 → 真正的歧义/缺口。继续复用 Excelize/CSV、MinIO 解析产物、Go Runner、AI Gateway、现有 Resolver/CMDB Domain Service；没有 Agent 框架、模型工具调用或新消费者模块。
- `skill/engineering.go`、新版 `definition.md` 与 `skill_pipeline.go` 按区域解释完整表格，模型输出仍使用 extraction-candidate envelope。语义路径不是 CMDB 写入字段白名单；模块/线缆/芯数/标签/施工/位置等信息保存在候选 attributes.engineering 与逐单元格 evidence。未知单位不删除原值，源分组行不创建空连接，左右并列表分别提取；物料数量不生成设备实例。
- `engineering_extract.go` 从现有对象存储 JSON 产物按批执行计划；`engineering_graph.go` 关联显式别名、构建候选连接邻域、合并同类分析组并提出角色/用途候选。模型可理解 Leaf/Spine/OOB/管理/存储交换及 GPU/管理/存储服务器，不把管理口连到 OOB 等同于服务器主用途。角色为带证据的推断，不能当作 installed/verified、无损配置或兼容性结论。缺失设备类别可由角色建议补为候选，再经过原领域规则。
- API：新增可选 `KickoffSection.metadata.engineering_plan`（类型 KickoffEngineeringPlan）、`KickoffImport.engineering_summary`，生成 Go/TS/主契约与 Kickoff bundle。候选公开 envelope 保持不变，扩展属性/角色含义回填现有 API/Skill 规范。没有修改冻结 CMDB 模型/API。迁移 00035 保留显式重试历史，00036 保存分阶段工程 checkpoint；派生连接图放对象存储。Gateway 不再把原始 UTF-8 字节数当 token 数，预算为估算并由实际 usage 对账。
- 前端只补现有审核流程：连接/物料记录有可读标题；工程字段渐进展开；两端角色与用途、理由明确标为候选；识别完成与正式入库待关联分开显示；原文证据不再因 normalized_value 为 null 而错误显示 null。没有新建聊天页/复杂管理产品。
- **真实验收**：项目 123（74645092-d80c-4715-9f3b-43f10a237019），用户配置的 Provider test，原 docs/test.xlsx。导入 `01a1c997-c15a-7511-9b59-6806bc0b4b6f`，继续保留全部文件/旧失败/映射/候选/证据/模型用量；未新建重复测试导入。V3 共 19 次实际模型调用（8 次整表理解、11 次角色分组），8 个 Sheet、44 个角色组全部成功，Skill 失败项 0。142,684 个工程字段值；7,154 条端接候选、967 条设备候选、32 条物料汇总；34 条分组上下文正确排除；候选图 971 节点/7,154 连接。数据量是本文件验收结果，不是硬编码产品规模/表头/Sheet 流程。
- 已看到实际角色结果包括 GPU compute server、CPU management/control server、PA/PB spine、CPU/GPU/storage leaf、SSD/HDD/power OOB 管理等。44 组均有结果。**没有正式 CMDB 写入/Release 发布；committed=0。** 当前型号匹配数 0：例如 NVIDIA SN5610 目录 revision 仍为 candidate，不能冒充 published；其他型号/Revision 尚需发布或选择。967 条型号关联、7,154 条正式端点关联、32 条汇总消费者承接属于后续工程准备，不应再解释为表头未识别。
- 检查：针对性 Go 单元/编译（区域/缺身份仍保留型号/模块标签及未知长度/并列物料、Runner、Gateway）、Go 契约生成编译、TypeScript、目标 ESLint。真实浏览器实际 API 打开导入→候选→工程字段与角色→原始证据（示例 Sheet3!B738 MMS1X00-NS400），无页面错误。未反复全库检查/GPU 关系验证；未模拟数万条数据。当前 5174 热更新，后端 keel-v2-dev 已加载。
- 测试使用的临时 Provider/路由/租户策略/项目启用状态按原快照恢复；测试记录保留。后续外部调用仍需启用原有 Provider、任务路由与租户策略，不能把一次项目文件授权扩大为全平台永久外发。临时凭证未提交。
- 下一步：围绕已识别工程候选完成型号发布/复用、对象与端点关联及 Topology 差额补录。不要再把第一步退回四列白名单映射，不要把物料汇总与分组行当资产实例，不要把角色推断自动写为正式事实。用户已有 spec 改动与原 P5 草稿仍独立保留。

### 2026-11-11 — Kickoff 例外优先的导入体验

- 用户任务：优化已完成 Kickoff 前端，解决全部资料混在导入页、映射/消歧难理解、8,000 多条正常来源被误呈现为逐行核查的问题。
- 实现文件：Workspace.tsx 拆为摘要/结果/处理来源/入库四个任务 Tab；新增 ImportOutcome.tsx 聚合问题与型号组；Review.tsx 区分依赖、参考、真实例外，保留批量操作，来源改写和逐字段证据按需展开。默认不请求完整候选列表，进入结果再分页读取。映射与全量重新处理移到来源页。
- 后端 review_triage.go 为当前候选提供统一读取分类，queries.go 与 service.go 返回分类、实时统计、按来源型号归组与服务端筛选。检查全部 rule_results，避免后一个依赖覆盖之前冲突；material_summary 未解释的额外列保留为参考，不要求当资产审核。没有修改 approval/commit 门禁，也没有自动接受或写入候选。
- 实际根因修正：engineering_extract.go 的并排区域共享已解释列集合，避免邻表字段误报 unmapped；import_relations.go 把身份多义/同端口与正式端点缺失区分为 CONNECTION_ENDPOINT_AMBIGUOUS。冻结 CMDB 模型/数据库结构未修改，无迁移。
- API：kickoff.yaml 增加可选 review_summary、review_lane、subject_label 和候选 review_lane 查询参数。重新生成并编译 Go、TS 与两个 bundle；旧 issue_type 分组筛选继续兼容。review_summary 实时，engineering_summary 为历史识别快照，不以读取分类宣称 Release ready。
- 项目 123 原导入 `01a1c997-c15a-7511-9b59-6806bc0b4b6f` 实际呈现：967 设备/13 型号组、7,154 端接关联依赖、32 物料参考；不再全部显示人工工程核查。此结果没有证明尚未建立的正式端点唯一性，也没有宣称已发布型号匹配成功。原候选、证据、review_state 均保留，没有重跑 AI/重新上传/正式提交。
- 验证：Kickoff/CMDB Go 测试；专门 PostgreSQL 只读样例验证完整端接/缺端/自连/身份冲突/前置来源告警/物料参考与真实来源冲突分类；并排物料区域回归；TypeScript、前端构建、目标 ESLint（仅已有 TanStack 编译器 warning）。实际浏览器访问现有 API：摘要、分组下钻、Sheet3!B738 原文证据、来源映射默认折叠、入库入口、390px 移动端，无页面异常或横向溢出。没有重复全库/GPU 模型验证。
- 部署：keel-v2-dev-backend 已重启加载，5174 前端热更新。临时只读浏览器会话在验收后删除；Provider、租户 AI 策略、项目归档状态未变动。
- 边界与下一步：本次完成展示与读取分类闭环，不等于完成型号发布/正式设备端口建立/P5 补录入库。依赖解除后的确定性解析与正式提交应沿已有领域服务推进，不能重新要求逐条抄表、不能用“无单列例外”代替工程 Ready。用户已有设计修改与 P5 草稿继续保留。

### 2026-11-11 — 型号复用与工程关联刷新

- 接续前一 UX 闭环，补齐“型号/设备/端口在 CMDB 更新后如何继续”的真实操作，未扩展 AI 识别或 Release 工作流。
- 新增 `POST /kickoff/imports/{importId}/reconcile`，OpenAPI-first、生成 Go/TS/root/Kickoff bundle。`reconcile.go` 按 200 条刷新未决定候选，通过原 CMDB Imports 领域端口重算型号、身份和关系；检查项目权限、review_revision、幂等回执及游标范围。保留已批准/驳回/延期/提交记录，不解析源文件、不调用模型、不正式写 CMDB。没有 schema/migration 改动。
- `RefreshAssociations.tsx` 提供一次发起、实际进度、逐批继续与失败恢复入口，接入摘要；原正式提交后的 `finishCommit → resolveImport` 已经重算下游关系，本次直接复用。
- `ModelConfigurationPicker.tsx` 复用 CMDB Models/Variants/Published Revisions 接口，按当前设备类型显示目录与可选配置。`Review.tsx` 批量与单条关联不再被旧 choices 为空卡住；用户明确选择已发布 exact revision，显示配置名称/版本，空结果引导目录审核发布。没有擅自发布目录型号、猜测规格、生成端口或改变正式写入门禁。
- 验证：隔离 PostgreSQL 的 TestReviewCommitTransaction（实际 CMDB 服务）增加刷新/同键重放/陈旧版本/已批准不变验证，并继续完成提交故障回滚→重试→固定基线→实际资产。真实浏览器连接同一隔离 Go API，点击刷新、进入结果、选择设备、打开批量型号目录，确认只显示服务器型号（DGX B200/B300/H200），无页面异常；随后继续提交测试通过，隔离库已删除。无外部 AI 调用，项目123原候选与归档状态未改动。
- Go Kickoff/client/httpapi、TypeScript、前端构建；仅已有 TanStack 编译器 warning。部署继续使用 keel-v2-dev-backend/5174。相关约束补回既有 Kickoff API/UX 文档。
- 下一步仍是按真实来源完成型号审核发布/复用、资产与正式端点建立及 P5 差额补录；本次提供可用的继续入口，没有宣称967设备/7154连接已经正式入库，未变更冻结 CMDB 模型或用户原 P5 草稿。

### 2026-11-11 — 按用户收窄范围完成型号组关联

- 用户明确收窄：只处理识别型号与现有目录关联、目录缺失时核验入库，随后直接进入 P5 补录；此前列出的端口/机柜候选派生等不再作为新增前置任务。
- ModelGroupBinding 读取同来源型号整组候选，预览实际数量与样例，一次选择已发布配置，复用原 bulk-resolve-model 按200条应用，保留分批成功进度与同键重试。324台组无需逐页选择。权限和型号类型仍由现有服务检查。
- ModelConfigurationPicker 按来源型号搜索；缺失时携带名称/类型打开现有 Tenant Catalog 创建页面。Catalog/CatalogForms 仅增加预填，复用原配置、核验和发布流程，不猜规格、不自动发布。CMDB LookupImports 增加已知制造商前缀的等价匹配（SN5610 / NVIDIA SN5610），仍仅返回授权范围已发布配置，多结果保持原选择流程。
- 验证：TypeScript、目标lint（既有表单编译器warning）、CMDB Go测试。真实项目123页面整组加载324设备，缺失型号跳转后正确预填mm-GPU及服务器类型，无浏览器异常；未向正式项目提交型号或设备，未调用AI。临时会话清理；5174热更新/当前容器后端加载。
- 无API/数据库schema变化。下一项直接实施P5 Topology差额补录，按已有消费者数据依据计算缺项，不再增加新的“前置工程”。用户原未提交设计和P5草稿保持独立。

### 2026-11-11 — Kickoff 菜单与路由分层（仅前端）

- 按用户要求保留各页面功能和详情展现：开局页为引导与下一步；资料导入只负责上传；识别工作区独立展示唯一任务列表及完整识别详情。消除开局/上传重复的最近导入清单。
- App.tsx 增加 `/kickoff/results` 与 `/kickoff/results/:importId`；Workspace.tsx 复用全部原上传、任务列表和详情组件。旧查询链接replace兼容，上传/重处理转新详情，返回到工作区列表。详情view存URL，刷新与前后退恢复原标签，原证据、关联、型号、映射、审核和提交均保留。
- 不改后端、API契约、数据库、权限或其他模块。用户原设计改动保持独立；导航说明补回现有Kickoff UX规范。
- 验证：TypeScript、目标ESLint；真实浏览器检查开局/上传无重复列表、工作区任务列表、旧链接跳转、原记录证据操作、详情刷新/后退恢复、390px无横向溢出。临时只读验证会话验收后清理。

### 2026-11-11 — P5 Topology 场景准备启动

- 新增 /kickoff/scenarios：实际场景草稿、视图范围、固定版本准备检查、分组缺口及复用CMDB批量型号关联/资产/落位入口。既有导入与识别页面保留。
- topology_scenario.go 接入6个既有operation；00037仅存Kickoff场景版本/检查/结果，不修改CMDB冻结模型。topology_preparation_rules.go 在CMDB领域内检查精确Revision中的型号、落位、机柜几何、端口与角色未知。SN/MAC不作为规划门槛。
- 隔离数据库+真实CMDB服务验证：已审核资产提交→场景草稿→固定Revision→型号/落位/端口缺口；过期版本409、幂等重放、准备分页通过。浏览器实际点击计算并展示3组缺口，390px无溢出、无页面异常。测试库清理。Go针对性测试、TypeScript、目标lint通过。5174热更新，后端重启加载00037。
- P5尚未完成：当前是准备检查，不能当完整发布门禁。导入暂存/型号继承与五视图需求全面差额归并、内嵌批量补录、不可变Release/stale/Receipt及test.xlsx最终消费仍待完成。无缺项不代表全Topology已就绪。继续同一P5主线，不增加前置阶段。
- 用户原ports、旧readiness和00033 pending草稿保持独立，未覆盖或提交。

### 2026-11-11 — P5 差额计算与内嵌补录工作台

- 固定版本缺项对照当前项目已明确绑定CI的识别资料和型号模板，保存source/template/missing/conflict/contract_unavailable状态、需求条目/影响视图、来源候选版本及证据。Scenario显示待采用设备与端接数量，不把识别候选当正式事实。
- 新增TopologyPreparationContexts、topology_gap_context/source_ports：只从唯一显式名称/别名保留端口名，不猜类型、支持速率、组件和分拆模式。规则v2，不重新解析文件或调用AI。
- TopologyGapTask内嵌复用型号、落位和端口组件，带入来源U位及型号高度。整组采用已知落位，仅补未明确的安装面；整组端口采用名称，精确根模板复用规格，未知类型显式选择、支持速率缺失保持未知。复用现有CMDB命令，逐项幂等，保留成功与失败，不宣称跨HTTP整体原子。
- 共享组件仅新增可选props，原CMDB页面默认行为保留。冲突值不自动采用，规划端口不升级observed，型号按同来源/类型处理。修正固定版本进入Topology的URL参数。
- 只扩展Kickoff可选上下文/统计契约，Go/TS/bundle生成，无新迁移或冻结CMDB模型变化；用户原ports/readiness/pending草稿保留。
- 验证：Go；隔离PostgreSQL+真实CMDB的提交至P5检查，确认已有落位/端口不被列为重填、eth0证据、幂等与过期版本；浏览器验证U12/2U/source-rack-01预填、eth0采用清单，390px无溢出或页面错误。测试库清理。TypeScript/lint/build通过。未在用户项目执行整组写入，未宣称test.xlsx全部正式入库。
- Release/Receipt与正式全项目五视图交付另行收口；角色写入等未开放能力明确显示，不通过自由JSON绕过契约。准备规则不能当完整发布门禁。

### 2026-11-11 — 识别结果全选与筛选澄清

- 结果表增加全选已加载、全选当前筛选结果、取消选择。全筛选按同一分类/分组/审核状态游标读取，跨页选择不增加表格DOM；排除已入库、已忽略和被替代记录。筛选改变通过组件key清空选择，防止带到其他分组。
- 修正全部记录与待判断同时高亮、可批量审阅高亮不正确、分组与旧审核状态隐式叠加的问题。空筛选结果不再写成尚无解析记录。
- 沿用现有批量接口，按200条分批，显示完整选择数量和处理进度，确认框只展开30条样例。失败保留进度；关闭部分完成操作时从选择中移除已成功项。仅前端修改，无后端/API/schema变化。
- 验证：TypeScript、目标lint（原TanStack warning）；真实项目123只读浏览器，当前加载50条→按mm-GPU型号组全选324条→取消→改变筛选清空选择；390px无溢出/页面异常。未对用户数据执行批量确认或驳回。临时验证会话删除。

### 2026-11-11 — 修复识别结果全选/确认链路与批量性能

- 根因：旧全选下载完整候选（实测200条约6.18MB，包含证据/语义产物）；混选任一needs_input会禁用整个预览；后端批量确认对每条单独执行整套关联解析。上一轮仅324条选择验证未覆盖完整8153条及实际确认，此次补齐。
- 新增只读 `/kickoff/imports/{importId}/candidate-selection` OpenAPI：轻量身份/版本/状态/显示字段，复用候选相同AND筛选和服务端权限；游标每页至多1000，正式写入仍每批200、expected_revision及幂等键。Go/TS契约代码已生成。无数据库迁移，无CMDB冻结模型变更。
- Review与ModelGroupBinding使用轻量选择；全选显示进度、允许取消，切换范围卸载会终止读取。审核操作冻结选择快照，混合状态可预览，仅提交suggested；其余保留并提供型号/关联处理入口。已批准不再重复选入。后端批量读取锁定候选、整批解析一次，保留预览变化/版本/原子事务门禁。
- 验证：真实项目123完整8153条仅约3.06MB；最终浏览器9次轻量请求，约5.14秒，全选过程0次完整候选请求。已加载预览、全量预览、mm-GPU筛选324、切换清空、依赖入口及390px检查通过。项目123仍有8153条needs_input，本次未批准/写入其候选，不将缺少正式关联伪装成就绪。
- 独立测试库真实浏览器完成选择→确认→正式入库。完整TestReviewCommitTransaction通过（分页/筛选一致、批量审核、幂等重放、过期版本、提交回滚与后续依赖等原测试）；Go编译/针对性测试、TS及目标lint通过（原TanStack compiler warning）。开发后端已重启，5174前端已更新。测试库及临时会话清理。新增tests/kickoff-selection.spec.ts保留可复跑验收。
- 后续仍按P5既有主线推进；需要在识别摘要处理真实型号/端点关联，不以放宽确认状态替代领域准备。

### 2026-11-11 — 型号非阻断富化与持久采用任务

- 用户明确纠正：型号匹配是增强能力，不是设备采用门禁。resolver自动关联唯一可读已发布Revision；未匹配/多配置只保留来源型号及MODEL_CATALOG_NOTICE，不再把普通设备置needs_input。显式错误配置与真实身份/关系异常仍不能伪造事实。Topology准备中的型号缺失改为提示，不把型号作为独立阻断项。
- 增加CMDB领域内ImportModelTemplates，按不同Revision批量读取已有强类型配置。candidate.model_enrichment保存规格、组件/槽位/接口/端口模板及来源，Expected状态，保留原始资料不覆盖。候选详情复用现有Catalog展示；正式入库复用已有型号绑定/预期结构生成。无型号的设备仍可正式入库。
- 00038增加持久review_task/item与候选富化快照。OpenAPI增加创建/列表/执行任务，Go/TS生成同步。全选在PostgreSQL冻结ID/版本，现有import Worker按200条事务准备/采用，保存进度并可重启继续；不新增调度器/Agent、不调用AI、不依赖页面存活。
- ReviewTasks在识别详情各标签上持续显示任务。全选/所选预览创建后台准备任务，准备完成后一次确认采用；页面离开不取消任务，返回可见进度和结果。其余关系依赖和参考记录保留。正式提交仍使用原commit命令。高级手工型号/驳回入口保留。
- 修正上一轮误改的CommitPanel chunks查询limit=1000：该接口上限仍为200，错误参数会造成可提交组取不到、按钮禁用。本轮恢复200。
- 已部署开发后端迁移38，5174前端热更新。Go构建、TS/目标lint通过（原TanStack warning）；只做一次集中浏览器闭环：未知型号设备后台全选准备→切页返回→后台采用→切页返回→正式CMDB入库。定位并修复上述分页参数后从已有采用结果继续完成提交，未重跑全面测试。独立测试库清理，真实项目候选未被自动采用。
- 真实123项目当前仍是archived，既有项目层规则拒绝正式写入（PROJECT_ARCHIVED）；未擅自改动项目生命周期。使用该项目实际采用前需恢复项目状态。原有用户未提交设计/代码及pending草稿保留。
- 下一步继续P5真实来源关联与场景差额补录，不再把型号库覆盖率列为采用前置条件。

### 2026-11-11 — 项目归档恢复

- 修复project.save将归档状态恢复一律拦截的问题。复用既有PATCH /projects/{project_id}、project.update权限和If-Match版本；恢复到正常状态时清空archived_at，项目内工程操作恢复可写。
- 项目详情增加“恢复项目”按钮及中英文文案，复用缓存刷新；API行为说明和生成契约同步，无新接口或数据库迁移。
- 聚焦项目生命周期测试通过，包含归档只读→恢复active→旧版本冲突→恢复后创建部署；TS通过。真实浏览器点击恢复，项目123已恢复active、archived_at为空、正常控件恢复。临时会话清理。后端及5174已更新。

### 2026-11-11 — 账号/项目工作空间路由

- 按用户指令，登录默认/projects，项目概览保留/projects/:projectId；CMDB/Kickoff/Topology工程路由加项目前缀。routing.tsx复用React Router，把现有功能链接/导航接到项目URL；多数页面仅替换导航import，未重写业务组件。旧无项目工程入口进入项目列表。
- 删除前台租户选择与租户导航；内部tenant表、ID、权限和历史数据保留。项目列表按账号的授权项目成员关系查询，工程请求由项目解析内部tenant。
- API客户端从URL发送X-Project-ID及可选X-Deployment-ID；IAM验证项目访问后只绑定请求Principal，SessionEngineering优先使用此上下文，不写共享session。工程项目不匹配拒绝，CMDB工程授权与事实可见性收窄到当前项目；共享型号目录仍沿用目录权限。后台任务原project保持固定。OpenAPI根契约记录共享请求上下文语义。
- React Query缓存和页面状态按项目隔离；工程导航与查询参数保留部署范围。工作空间切换改为跳转项目URL，取消前台/auth/engineering-context和tenant/switch调用。
- 验证：Go构建、TS、目标lint；项目生命周期针对性测试通过，含URL项目覆盖旧会话、无权项目拒绝、跨内部tenant解析、请求不修改原会话。真实浏览器检查项目内Kickoff详情直达/刷新、工程链接带项目前缀、CMDB路径和登录后项目入口。未运行全库一致性或GPU关系检查。
- 无数据库迁移。新增接受的请求上下文ADR并写入AGENTS约束。用户原未提交设计文件与pending实现保持独立。新部署后后续工程页面继续使用项目导航适配器，不恢复隐式会话切换。

### 2026-11-11 — Kickoff三场景入口与统一布局

- /projects/:projectId/kickoff/scenarios恢复为Topology/Fabric/Provision统一入口，Topology原工作台迁到其/topology子路径，功能/API不变。Fabric/Provision按真实阶段显示尚未开放，不新增业务或伪造状态。
- 新增KickoffLayout复用原Workspace的页头、1440px内容宽度、导航与标记。场景入口、Topology工作台及原开局/上传/识别页面共用，场景导航在子路径保持选中；Topology用轻量面包屑回入口。复用共享Card/Button/Badge，不增加侧栏层级。
- TS、目标ESLint通过；真实浏览器检查三场景入口、Topology子页点击/刷新/返回、原资料导入页和390px无溢出。仅前端路由/布局调整，无API/schema/数据库变更。现有UX权威规范同步，用户未提交内容保持独立。

### 2026-11-12 — 采用互斥、内联进度与统一任务记录

- 根因：同一导入可创建多个改写候选版本的选择快照，后续任务因版本被另一任务推进而跳过记录。创建/执行采用在原import行锁内检查互斥，范围包括preparing/ready/running/committing；相关手工审核/型号/关联刷新及旧手工提交同时受互斥保护。取消使用原run operation的cancel动作，采用一致的worker→import加锁顺序，避免取消与执行互等。
- 00039扩展committing/cancelled状态，保留历史并取消既有重叠旧选择。只有未失败/未取消的有效任务占用流程；不删除来源、候选、决定或已写入事实。
- 确认采用后复用从原commitWithInput提取的queueCommit事务，后台连续提交所选候选中满足既有组条件的分组，每次至多200组并续接。保留版本、CMDB授权、证据、原子组规则。committed由实际候选committed_at计算，区别于accepted；未满足真实依赖的分组保留，不声称全部入库。
- 前端三个标签：识别概览/工程数据/来源与修正。采用位置内联显示唯一当前流程、预览数量、确认/取消和进度；删除顶部任务堆叠及采用Dialog，入库不再强制切到来源标签。型号/忽略/重新匹配降为次要操作，摘要重复浏览/来源按钮移除。
- 新增项目内/kickoff/tasks统一查看处理阶段、采用历史、入库分组和真实失败信息，集合有游标加载更多；旧可提交或失败分组在日志页保留继续/重试入口。共用KickoffLayout与导航，无新全局视觉体系。
- OpenAPI更新原run动作、任务状态和真实committed计数，Go/TS生成同步。目标lint无错误（既有TanStack warning），TS与Go构建通过。一次集中浏览器闭环验证：重复请求409→取消→重新选择→一次确认→自动CMDB入库、无Dialog/顶部任务卡、任务记录保留取消历史、390px无溢出。隔离测试库已清理；未在用户真实123项目自动采用数据。初次空库迁移发现排序字段歧义已修正，迁移39随后通过。
- 真实项目既有重叠任务会在迁移时保留一个有效尝试，其余标记取消；如保留的是旧待确认选择，可在采用位置取消后重新选择。后续继续P5补录，不增加型号门禁。

### 2026-11-12 — 移除项目开局的租户选择前置

- 根因：原登录仅在恰好一个membership时设置tenant_id，admin关联6个内部归属时得到null；项目页的enabled与整页早退仍要求tenant_id，导致已隐藏的租户切换成为必经步骤。
- accountWorkspace统一解析已有内部默认归属，优先项目创建权限、已有负责项目，再稳定排序；新登录自动解析，旧null会话按请求恢复。请求中显式项目仍决定实际内部tenant，未新增成员/权限或改动项目归属。
- 项目列表改为账号登录即可加载，删除“先选租户”拦截及文案，项目选择器不再依赖tenant_id。已有空会话SessionEngineering读取兼容null，创建/开局不要求手选租户。无新API、Schema或数据库迁移。
- Go构建与针对性生命周期测试通过，覆盖多membership+null会话直接取得项目；TS通过。真实浏览器用admin六membership、临时null tenant/project会话验证项目列表→项目开局→资料导入，无租户选择提示。临时会话清理；后端及5174已更新。原用户设计变更保持独立。

### 2026-11-12 — 候选确认/采用冻结/CMDB入库三阶段

- 按用户纠正拆为三个明确动作：prepare只按范围确认候选并匹配；accept仅确认采用并保存快照，最终state=frozen；commit才明确发起CMDB写入。原“确认采用并入库”合并按钮撤除。概览与工程数据共用流程条和唯一当前主操作、原位进度；来源页/日志页不提供另一套采用提交按钮。
- 00040新增冻结时间/操作者、task_item.snapshot及不可覆写触发器；快照含候选版本、原确认决定、内容/解析/差异/目标版本、型号配置、源文件ID/校验和与证据关联。提交前检查冻结版本；frozen加入互斥范围。冻结只涉及Kickoff草稿数据，不伪造CMDB事实或Release。
- 已确认未入库记录不再被新选择直接排除，匹配时复用原结果/决定；新冻结批次保留原确认不重复批准。迁移把真实123项目967条旧accepted记录恢复为一个frozen批次并保存967份快照，失效旧选择保留取消历史；没有自动创建CMDB事实，真实committed仍为0，等待用户第三步提交。
- commit复用原分组服务，显式重试可选择pending/failed分组，自动续批只处理pending；尚未入库的已确认记录不再被标记整批成功。冻结人和实际提交人分别记录；每次显式提交尝试独立幂等键，避免重试永久重放旧尝试。已成功分组不会重复写入。
- OpenAPI原run新增commit动作、任务新增frozen状态及时间/操作者，Go/TS生成同步。DB迁移40在空库与开发库均已应用。
- 一次集中浏览器验证：确认候选/匹配→取消/重选→确认采用→GET验证frozen、accepted且committed_at=null→第三步提交→实际入库；无弹窗/顶部任务卡，任务历史及手机宽度通过。Go构建、TS/目标lint通过（原TanStack warning）；隔离测试库清理。没有重复GPU/全库一致性检查。
- 后续按用户在123项目点击“入库CMDB”推进，完成后现有解析服务刷新端接关联；真实缺少的端口/位置等继续P5补录。未擅自将7154条端接或32条参考资料伪造为正式事实。用户原未提交设计与pending代码保留。

### 2026-11-12 — 恢复独立型号匹配入口

- 根因：ImportOutcome把型号入口限定为dependency下的MODEL错误组；型号变为可选、候选已确认后，该错误组消失，导致入口被隐藏。
- 恢复“型号匹配与配置”及原目录/整组查看关联功能。review-queues新增可选group_by=source_model，仅做按设备类型/厂商/来源型号的独立只读分组，包含已确认设备；group_id可直接筛选已有轻量candidate-selection接口，不全量下载文件详情。无数据库迁移或业务写入规则变化。
- ModelGroupBinding继续复用原目录选择与批量关联命令，只关联未入库且未忽略的设备，数量显示与实际范围一致；冻结状态明确提示先取消冻结，已入库对象回CMDB修改。
- OpenAPI、Go/TS生成同步；TS/目标lint、Go构建通过。真实123项目独立分组返回13组967台，浏览器展开入口、打开mm-GPU组及已冻结提示/目录选择加载通过。仅只读验收，未取消冻结或修改型号数据。临时会话清理，5174和后端已更新。用户原设计/代码变更保持独立。

## 2026-11-12 — Kickoff adoption / Topology preparation repair

- Adoption now freezes complete evidenced source connection intent independently of existing CMDB endpoints. Explicit commit batch-resolves confirmed aliases to stable CI IDs, materializes planned ports, reuses known endpoints, and invokes canonical connection services. Missing external owners are separated into retained failed groups, preserving unrelated valid groups. Device model enrichment remains optional; unknown port capability is never fabricated.
- Schema 43 repairs old ready-task counters only; polling uses stored preparation counters rather than re-evaluating every historical batch.
- Schema 41 stores durable Topology preparation jobs; existing scoped worker performs membership, exact revision capture and calculation, with current/failure state in task history. Topology automatically opens the project preparation Revision. UI changes are functional wiring only; user explicitly postponed visual optimization.
- Schema 42 permits unknown technology only for incomplete planned connections; known compatibility, observed evidence, temporal occupancy, immutable CI/endpoints and provenance remain enforced. Unknown specifications appear as preparation warnings. See database contract addendum.
- Project 123: previous 967 devices remain committed. Existing 7,154 connections can now be adopted; source-only ISP-1/2/3/4 owners remain genuine scope gaps. No new AI recognition or provider calls. Actual 967-device background calculation completed after page navigation and saved fixed Revision. Production connection adoption/commit remains an explicit operator action.
- Focused integration verifies source freeze does not write CMDB, explicit commit creates planned endpoints/connection, idempotent replay, rejection of observed unknown connections, and durable preparation; Go/TS compilation and browser wiring checked.


## 2026-11-12 — Kickoff UI information hierarchy

- Replaced static overview entrances with a real latest-batch briefing, recognized device/connection statistics, next-action routing, recent sources and scenario handoff. Counts are explicitly batch-scoped; unavailable counts show unknown.
- Four primary navigation destinations; task history is a separate utility. Recognition outcome now separates result/exception content from a responsive adoption action rail. Existing three explicit operations, matching, filters, selection, evidence and background processing remain available.
- Scenario landing emphasizes implemented Topology and retains unavailable Fabric/Provision; Topology view-scope controls expose selection clearly. Advanced source mapping remains progressive disclosure. No backend/API/schema changes, new product functionality or prototype data.
- Focused TypeScript and ESLint passed. Real project 123 browser navigation covered overview, source upload, recognition outcome/data/source tabs, scenario hub, Topology preparation and task history; no page errors or horizontal overflow. Mobile overview/detail/preparation and English overview checked. No adoption/commit or AI actions executed. User changes to existing specifications preserved separately in index.


## 2026-11-12 — Restore and organize Kickoff task history

- Corrects the previous navigation change: Task history is restored as a primary Kickoff menu. Three URL-persisted categories separate source recognition, adoption/commit and scenario preparation. Contextual links open the relevant category directly.
- Replaced stacked cards and per-row navigation buttons with aligned expandable task rows and a source-batch selector. Retained live progress, failure details, stage attempts, adoption counters, processing/commit groups, cursor loading and exact-revision topology links inside task details. Existing import deep links remain valid.
- Frontend only; no API/schema or backend changes. Shared Radix tabs/select, existing tokens and project routing retained. Real-browser checks: all three categories, expanded records, reload persistence, active primary navigation, mobile overflow and English labels; no page errors. TypeScript/targeted ESLint checked. No data adoption, commit or AI action executed.

## 2026-11-12 — Fix transient missing project on tab changes

- Root cause: `useEngineering` keyed project context by the entire URL search string. Changing `view`, `type` or selected import discarded available context during the new query, and consumers mistook pending data for an unselected project. It was not a requirement to select a recognition batch first.
- Minimal fix: key context by tenant/project/`deployment_id` only. Real workspace/deployment changes remain isolated; UI-only query parameters no longer reset authorization context. No API/backend/schema changes.
- Focused real-browser reproduction with a delayed context response: before fix, changing the engineering-data tab issued one new context request and showed “先选择一个项目”; after fix, zero new context requests and no missing-project message, with the target tab selected. Targeted ESLint passed. No business mutations executed.

## 2026-11-12 — Topology calculation timeout repaired; import completeness audit takes priority

- Fixed repeated correlated scans of the full JSON port projection in CMDB preparation rules: aggregate typed port counts once by owner within the same immutable revision. Real 967-device SQL execution: 230.703 ms. No domain-rule/model changes. Preparation timeouts now persist a reason using a bounded logging context guarded by the current worker token.
- Existing stale pre-fix task exhausted its lease; a new project 123 task `01a1cdca-a856-7c0f-b13d-2a5e0477279c` succeeded in ~34 seconds, readiness `63d3d05b-ffd5-4e75-8063-8883f977dec9`, fixed revision `f7398440-8ec8-49f6-ba7d-9635f1beb25a`. Browser opened a real gap panel and navigated to fixed-revision Topology; subgraph returned 200. Full consumer completeness is NOT claimed.
- Corrected gap action selection to open the clicked object; unknown existing port specifications now expose the existing endpoint editor. No supplemental engineering facts were written. Go build, isolated TestReviewCommitTransaction, TS and targeted lint passed.
- USER PRIORITY: stop improving supplementation UI and investigate recognized information not fully committed. Confirmed on the real import `01a1c997-c15a-7511-9b59-6806bc0b4b6f`: 967 device candidates marked committed, all 967 CMDB asset attributes empty, zero active rack placements and zero model bindings. Candidate fields include rack_name/u_start/model_name/engineering/engineering_roles for all 967. Device commit only forwards name/type/planned identity; resolver only creates placement plans for standalone rack_placement candidates, not embedded device placement information.
- 7,150 physical-connection candidates marked committed, all carrying cable.model/cable.length/cable.speed/endpoint_a.module.model; none of their CMDB connections has a cable_id. Resolver relation query and source-connection plan carry endpoint identity only and omit these source fields. This is field loss in the commit mapping, not missing source evidence.
- Whole-candidate committed_at is set once the partial command succeeds; review selection/resolve/commit then exclude these candidates. Reclicking commit cannot recover omitted fields. Repair needs field-complete domain mappings and idempotent enrichment of existing CI/connection identities, not resetting candidates or duplicate CI creation. Original evidence remains retained in Kickoff.
- Four accepted but uncommitted connections reference ISP-1/2/3/4 and remain genuine unresolved owners; 32 material summaries remain reference data. Do not conflate these with the bulk field omissions.
- Model check: all device candidate model_revision_id values are null. Current NVIDIA SN5610 catalog revision is candidate, not published; B300 examples are also candidate/draft. Automatic binding searches published revisions. Therefore no claim that published matching configurations were dropped; model publication/reuse is a separate actual prerequisite and must not be bypassed or used to block unrelated fields.
- Audit complete; mapping/backfill correction NOT implemented yet. Do not claim all known information has reached CMDB or ask operators to retype already recognized values into P5.

## 2026-11-12 — Complete reviewed source materialization and remove blanket gates

- Removed whole-candidate blockers caused solely by optional unmapped columns, general extraction warnings and unavailable model configurations. Unique exact authorized identity/category matches bind automatically; identity ambiguity, domain relationship conflicts and tenant/project scope remain enforced. Review → freeze → explicit commit remains distinct.
- Commit now invokes transaction-participating `ApplyImportDetails` before marking materialization complete. Source model/manufacturer, engineering scalars/units, inferred single role and rack/U source information survive into immutable asset versions and the additive `CmdbAsset.source_details` contract. Explicit rack names resolve/create planned rack identities. Missing device height/face remains partial source location, never invented occupancy. Source-only transceiver model text remains source specification, not a fabricated observed component.
- Source connections now materialize cable assets/profiles and preserve endpoint module/label specifications. Length/speed convert only with explicit units; bare values remain source data. Existing connections with missing cable references are temporally closed/replaced through domain commands, preserving old frozen Revision reads. Reusing an existing connection returns its connection CI rather than an endpoint owner's CI. Remove-relation commands skip enrichment.
- Topology keeps cable assets/profiles in the fixed revision and connection edges, but excludes them from device nodes and device placement/model completeness rules.
- Migration 44 allows known planned placements without a published rack geometry, returning `u_validation=not_evaluable` with nullable model/capacity. Existing known-capacity, overlap, temporal history and observed-geometry rules remain. Candidate `materialization_version` tracks actual source write completion independently of the old committed marker.
- `repair_commit` reuses the bounded PostgreSQL worker, existing approved decisions and scoped evidence; no AI/parsing, approval resets or CMDB direct-table maintenance scripts. Live project 123 repair job: `b6cc1ab3-336d-4cd0-aa7c-5c41670b41ee`, import `01a1c997-c15a-7511-9b59-6806bc0b4b6f`. Recovery succeeded: 8,117 materialized candidates (967 devices and 7,150 connections). Four unresolved ISP-owner connections remain uncommitted; 32 material summaries remain reference data.
- Focused CMDB integration covers source retention, repeated enrichment, typed cable/provenance, historical connections and planned placement without rack model. Kickoff review/freeze/commit integration passes. Go build, TypeScript compilation and generated Go/TS contracts pass. Actual asset API reads confirm source model/rack/U/role fields. No UI redesign or unrelated user changes included.


## 2026-11-12 — Naming inference, published model reuse and consumer correction

- Document Skill now returns optional per-region RE2 naming conventions with named rack/U captures. Explicit columns win; name-only values retain server-issued evidence as inference proposals. Review cohorts can confirm inferred fields in one persistent task, then separately freeze and commit; clear source endpoints do not require naming confirmation. Migration 45 adds the existing task action/counter, with regenerated Go/TS API contracts. No new parser, worker or Agent framework.
- Durable confirmation → ready → adoption → frozen → CMDB commit passed the focused integration path. Confirmation does not create a frozen snapshot; phase progress resets correctly. Backend deployment includes migration 45. Actual project 123 recognition page renders the current/later dependency explanation without browser errors.
- Topology presentation normalizes unambiguous leaf/spine role labels without changing CMDB facts. Cable assets remain connection evidence but are excluded from device placement/model rules. Supplementation prefers stable source rack IDs and fixed-Revision source values over old candidate hints; formal rack membership still requires Placement per G02/R02.
- GPT-6.1 Sol researched and published all 13 reviewed presets through normal candidate/review/publication APIs. Catalog JSON and publication script are updated. Generic 52U has only user-specified rack height, with unknown vendor dimensions/power kept unknown. 168 project-123 devices with explicit SN5610 source model were bound to published revision fc9ebf87-5b45-5f57-a9c0-6dafa378a8e7 through bulk model binding; 168 succeeded, zero failed. Do not infer B300 from generic GPU labels or assign 52U to every rack automatically.
- User requested a fresh-project end-to-end test by GPT-6.1 Sol after development. Assigned to official_catalog agent: create independent test project, import docs/test.xlsx using configured Provider, confirm actual inference/ambiguity cohorts, freeze and commit, compare CMDB facts/evidence. Main agent handles code defects. This full workflow is IN PROGRESS, not yet claimed passed; preserve test artifacts.

## 2026-11-12 — Separate recognition failures from human decisions

- User explicitly removed tenant AI enrollment: user/project permissions authorize Skill/Gateway; internal ownership stays isolated. Model selection activates its tested provider. Removed inaccessible tenant-policy/provider-allowlist gates; document semantics does not require global vendor knowledge. Updated existing ADR/AI routing authority. Development AI switch enabled locally; credentials unchanged/uncommitted.
- Independent test project df564b47-b18d-4890-98f4-4c70a1d7dc99. Second import 01a1ce1b-f745-7480-a08e-df7193001681: 5,586 uninterpreted records from the old 8,192-token per-import budget, not human ambiguity; 2,592 connections retain all endpoint fields but dependency resolution is incomplete. Dot-path mapping hypothesis was disproven by actual content; do not duplicate that mapping.
- Added processing review lane/count. Existing failed results now display system work, not attention. Overview/detail prioritize usable data, affected scope, readable cause and existing rerun action. Uninterpreted record detail explains retained source instead of an irrelevant decision form. Top-level status no longer claims completion. No facts/decisions changed by this projection.
- Focused PostgreSQL triage test passed; generated Go/TS compile; real browser confirmed 5,586 processing / 0 attention without JS errors. Actual task profiles configured via API: per-import budget 500,000, output 2,048, timeout 120; model context remains 8,192.
- Sol reviewed 15 official sources and activated pack 01a1ce28-d5ef-744e-b004-4467510f2ec0: 8 labeled retrieval probes passed; 7 approved extracted sources honestly lack semantic probe coverage. Unknown titles no longer block publication; probes filter exact source revisions. Third import 01a1ce29-28b2-753e-b9b6-d6320af2676c pins that pack and is running. Full recognition-to-CMDB acceptance is NOT yet claimed.

## 2026-11-12 — 64-server B300 connectivity workbook

- Created docs/B300-64台-GPU集群端接关系表.xlsx using docs/test.xlsx column order and naming conventions. Synthetic planned topology: 64 DGX B300 servers (512 GPUs), 16 SN5610 Leaf, 8 SN5610 Spine, 4 SN2201 OOB Leaf, 2 SN2201 OOB Spine; 20 planned 52U racks; 1,120 unique cables/2,240 unique endpoint uses.
- Device names include rack and starting U (dc01-a01-01u-gpu01); inventory and rack sheets match. Four 10U servers per compute rack; network placements do not overlap. Included assumptions, official hardware links, cable estimates, source-compatible summaries, and explicit exclusions (storage network, power connections, Fabric configuration). No project/API facts were written for this generated fixture.
- Artifact checks passed: workbook reopens; all connection owners exist; no duplicate endpoint allocations; no rack overlap/overflow; connection and inventory totals agree.

## 2026-11-12 — GPU-guided recognition and exception-focused review

- Kickoff overview/import now has an optional multi-select for H100/H200/B200/B300/GB200/GB300. Project-isolated drafts become immutable import `equipment_profiles`; reprocessing retains that run's hints. Migration 46 and optional OpenAPI fields are deployed/generated for Go and TypeScript. This is reference context, never a substitute for actual source model or an OEM-system identity.
- SkillRunner supplies those hints to document understanding, graph-role interpretation and ambiguity resolution. It retrieves bounded excerpts from the import's pinned approved Knowledge Pack using source hardware names before selected families. Source evidence and server-issued reference provenance remain separate. Explicit project fields win; published templates remain expected structures, never observed facts.
- Group headings/notes are reference candidates, not defective physical connections. Existing heading-only connection rows are classified read-only as reference. Partial real endpoints remain actionable. `review-tasks` accepts explicit `action=reject` for persistent, scoped reference cleanup; evidence/audit records remain and CMDB facts are untouched. Task history distinguishes ignore progress from adoption/commit.
- Batch model Sheet reuses existing source-model queues and cursor reconciliation, showing source samples and published expected structures. Exact matches fill missing bindings; existing bindings require explicit replacement. Missing catalog entries do not block basic adoption. This reconciliation runs while the window remains open; it is not represented as a durable background job.
- Overview/result lanes prioritize devices, connections, placement, genuine human decisions, processing failures, model enrichment and supporting material. Actual Chromium checked multi-profile handoff, SN5610 model/template detail, desktop/mobile layout and zero page errors. Full frontend TypeScript passed; targeted lint passed (existing TanStack warning retained).
- Commit execution now prioritizes device chunks before ports/connections and permits approved members of mixed chunks without approving unrelated reference rows. Focused PostgreSQL adoption/freeze/commit and reference-ignore tests passed; source-title vs partial-endpoint test and real published-pack retrieval passed. No repeated whole-workbook recognition was used for these changes.
- Sol is extending official sources and catalog publication separately. Existing third E2E import/task are preserved for retry after the concrete commit-order/chunk fixes; final counts/publication IDs will be recorded after completion, not assumed here.

### Deployment and preserved E2E result

- Core commit `a556034`; reference-cleanup live progress/cache refresh `3f9c0fa`. Production frontend build passed. Final backend restart loaded the narrowed hardware-manual retrieval probes and heading-only reference projection; `/readyz` returned 200.
- The same frozen third test batch `01a1ce30-6bce-7eeb-adaf-bda268f499a5` / import `01a1ce29-28b2-753e-b9b6-d6320af2676c` now has **8,117 committed**: **967 devices + 7,150 physical connections**. Only four explicit ISP external endpoints lack corresponding source devices. The task remains frozen for those four; do not mark the full source workflow complete or invent external equipment. No new AI recognition was run for this recovery.

### Official publication completed

- Active Knowledge Pack: `01a1ce65-be97-7748-bcfb-a6db61f86195`, 32 scanned/extracted/reviewed approved official sources (17 added). Build results: 10 labeled retrieval probes and 22 approved-content readiness checks; the latter do not claim semantic probe coverage. New imports pin this version.
- Sol published 25 catalog configurations/revisions through candidate → review → publication APIs: 21 new configurations (2 GPU, 1 HGX baseboard, 1 DGX server, 5 switches, 12 optical/cable/adapter configurations), 3 updated DGX H200/B200/B300 revisions, and 1 explicitly scoped DGX GB300 NVL72 configuration. Publication includes 335 port templates, 54 component templates and 975 approved field-evidence entries. Existing published revisions/bindings are preserved.
- Unknown exact SKU suffixes and conflicting official optic reach remain unknown; MFP7E30 bare-family/25m labels are not fabricated into nonexistent N025 products. Existing closed `other` extension schemas carry verified interconnect facts; this does not add actual optic/cable discovery or a new nested NVL72 component domain.
- Final small triage correction covers textual section captions placed in `source.sequence` as well as `source.group`, without hiding numeric missing-endpoint rows. It is a read projection/resolver change, not a source rewrite or re-recognition. Targeted PostgreSQL triage and source-context tests passed; backend redeployed healthy.
- Final read-only result projection: **46 reference records** (32 material summaries + all 14 section captions), **0 attention records**. Those sources remain reviewable/ignorable, not fabricated devices or connections. Four unresolved ISP dependencies remain in the frozen batch as described above.

## 2026-11-12 — Recognition task presentation and expanded model window

- Sol added RecognitionHistory and integrated it into TaskHistory: real batch metrics, source/stage timeline, grouped retry history, expandable raw errors and source/chunk details. Existing adoption/preparation workflows, pagination and a single project-scoped result entry remain. Browser checks include test-b300's actual partial recognition (1,024 processing, 20 attention, two Skill failures), mobile layout and zero mutations/errors. Timing explicitly represents recorded stage span, not unrecorded AI duration.
- Diagnosed test-b300 import 01a1ce95-ec3e-71e6-853a-86382018bbb5: two source sections stopped in local preflight under the configured 8,192 context window; eight successful model calls used only 33,834 tokens against 500,000 cumulative budget. Historical AI_BUDGET_EXCEEDED conflated context, budget and concurrency; it was not an upstream balance error.
- At the user's request, changed the configured model through Admin API to context_limit=65,536 and output_limit=8,192, ran the existing configuration protocol test once, re-enabled it, and set both Kickoff routing max_tokens=8,192. Cumulative budget remains 500,000. This is the configured local window, not certification of the Provider's maximum capacity. No import was started or history rewritten.
- Gateway now reports AI_CONTEXT_LIMIT, AI_PROVIDER_BUSY and AI_BUDGET_EXCEEDED separately. Removed fixed 32KiB request-context/64KB evidence gates; the full prompt/schema/context plus reserved output is evaluated against the configured token window without truncating source evidence. Existing schema validation, authorization and candidate boundaries remain.
- Focused configured-window/error-classification and Runner tests passed; TypeScript, scoped lint/format and actual browser checks passed. Backend redeployed when no worker was running. New parameters apply to subsequent calls; failed historical sections require an explicit recovery action.

## 2026-11-12 — Exact model matching and persistent matching history

- Root cause in test-b300: 64 DGX B300 devices matched two published revisions of the **same variant**, which were incorrectly treated as competing configurations. Import lookup now selects the newest visible published revision per variant for automatic unaccepted/uncommitted matching. Explicit selected revisions, existing bindings and frozen snapshots remain pinned; distinct variants still require a real choice. Governance clarification added to the existing catalog authority.
- The prior browser reconciliation loop counted traversed records as “matching complete”; each group displayed only its five sampled rows. Source-model groups now return whole-group model_matched/model_unmatched counts. Bulk exact matching creates durable `match_models` tasks in the existing PostgreSQL import worker, processes only eligible device candidates, records actual matching counts and succeeds without adoption/freezing/CMDB writes. Migration 47 adds the action; OpenAPI/Go/TS generated contracts include task category filters and group counters.
- Task history now has a model-matching category; adoption history excludes those tasks. Matching progress survives closing the window or navigating away. The adoption control distinguishes matching completion from adoption/commit. Existing source/template inspection and other task categories remain.
- Twenty rack rows containing multi-device U-position summaries were incorrectly treated as incomplete individual placements. Strongly identified aggregate schedules are now reference information while source fields remain intact. Complete connections remain pending canonical endpoint materialization at explicit CMDB commit; model matching does not invent those facts.
- One real normal-API matching task on latest test-b300 import `01a1ceaf-5d58-7819-b89a-83401320ae88`: task `01a1cebd-e483-7cc1-8c04-9a07502cdcba` succeeded, processed/matched **94**, unmatched **0** (DGX B30064, SN5610 24, SN2201 6), accepted/committed **0**. Whole-group API counts agree. Source content checksum before/after is identical (`251f064fe8d1c41c08047c79b4294ea9`); all 94 carry expected model enrichment. No parsing or AI rerun.
- Focused domain test covers latest revision per variant, explicit historical pin and true multiple-variant choices; source-summary/triage checks and TypeScript compile passed. User explicitly requested no further repetitive checks; stop additional validation and deliver. Unrelated user changes remain untouched.

## 2026-11-12 — Clarify recognized connection status

- At the user's request, Sol updated ImportOutcome, Review and Workspace wording for complete evidenced connection dependencies to “端接已识别 · 待入库建立关联”. Details explain candidate confirmation → adoption → explicit commit, when canonical endpoint associations are materialized; source corrections remain optional for these records.
- The overview uses that connection-specific title only when all dependency groups are loaded and their counts match the entire dependency count. Mixed/incomplete group views retain neutral wording; real missing/ambiguous endpoints and model/placement dependencies are not relabeled as complete connections.
- Frontend presentation only. No API/schema/domain changes, recognition rerun or new jobs. Targeted formatting/lint passed (existing TanStack warning unchanged); no repetitive browser/backend tests.

## 2026-11-12 — Topology supplementation as engineering task groups

- Replaced raw rule-by-rule task presentation with engineering groups: rack model/capacity gaps deduplicate by stable CI; port specification tasks group by exact model Revision; object scope is selectable. Known inputs, purpose and affected views precede technical evidence. Merely closing a preview does not mark facts changed.
- Rack workflow loads published rack configurations and opens the existing batch binding preview directly; selected objects are freshly read before binding. GPT-6.1 Sol published generic 48U capacity Revision `3303f437-ae4b-4fb4-96d2-844f4656d6d7` and reused unchanged 52U Revision `914c6915-72f1-421c-9d45-5d633ba14c29`. Source/publication records: `04-cmdb/catalog-seed/generic-rack-capacity-{configurations,publication}.json`. Only user-specified U capacity is asserted; depth/width/load/power remain unknown. No project racks were automatically bound.
- Port completion shows source names against pinned model templates; exact names preselect, differing names support a user-confirmed numbered correspondence (including offset) and per-name exceptions. Preview shows affected port counts and supported capabilities. Save fills only unknown planned kind/supported speeds using existing temporal endpoint commands and per-asset revisions; it preserves stable endpoint identity, connections and known specifications. Six assets maximum in flight; within each asset writes are sequential. Model-supported speeds are not operating/configured speeds. Existing endpoint correction was fixed to carry configured/operating speeds forward instead of dropping them. This UI batch uses existing endpoint commands, not a new persistent worker task.
- Real OOB root cause: six committed assets retained explicit `device.role=oob-leaf/oob-spine` in reviewed engineering details, but the typed role projection ignored it. Import propagation and CMDB asset/Topology fixed-revision projections now use that explicit source only when direct role is absent; confirmed direct roles retain priority. No device-name role guessing and no old candidate overwrite.
- Minimal additive contract: `CmdbAssetPatch.device_role` supports a human-confirmed planned engineering role via existing single/bulk update APIs. Observed role changes remain in Observation. Go/TypeScript clients and OpenAPI bundles regenerated. No migration or frozen identity model change. Role groups can select affected objects; existing roles are not overwritten by completion.
- Verification: Go CMDB/Kickoff unit packages and focused source-role regression passed; TypeScript/build and changed-file ESLint passed. Real browser on test-b300 verified merged rack scope (20), 48U batch binding preview, and SN5610 `swpN → Port N` preview (1536 planned ports), without committing those user choices. No browser errors. One real preparation recalculation completed: readiness `f424ead3-c1ec-41a6-b381-c2c16b7c8c1c`, missing40 (20 rack objects, two rules), template_available94, contract_unavailable0; NETWORK_ROLE_UNKNOWN disappeared. Four UI task groups remain. No repeat recognition/model calls.
- Limits/next action: choose applicable rack capacity and port naming correspondences, save, then recalculate to capture a new immutable Revision. Actual rack power/dimensions and template-unspecified speeds remain unknown until supplied. Bulk port writes and manual role writes were compiled but not submitted against the user's project during this preview-focused browser acceptance.

## 2026-11-12 — Correct planning port boundary and rack completion UX (supersedes c15be96 port mapping)

- User correction accepted: source endpoint names do not establish actual NIC/cage/breakout mappings. GPT-6.1 Sol removed the entire template-mapping/number-offset/bulk-port-PUT workflow. Model capability remains expected/read-only; Fabric/Provision provide actual implementation evidence. Source-backed planned endpoints and declared facts remain; genuine missing endpoint checks remain. `AdoptPortGroup` no longer derives port facts by matching template names.
- Preparation rule v3 no longer emits `PORT_SPECIFICATIONS_UNKNOWN` as a manual gap. Legacy results exclude that obsolete task and project effective task counts without rewriting stored checks or CMDB history. Both old/new pages explain stage boundaries and link to the exact Revision for inspecting planning data. No OpenAPI, migration, trigger or connection integrity rule was changed.
- Actual correction audit: only six BMC ports (gpu04/17/32/33/41/60) had successful template-derived writes during 09:15:48–09:16:03 UTC. Reviewed exact rev2/template provenance, then used existing API to record rev3 restoring original unknown technology/empty speed arrays. Stable identities, connections, original/erroneous history and source evidence retained. Exact affected IDs and correction receipts: `docs/TOPOLOGY-PORT-TEMPLATE-CORRECTION-2026-11-12.json`. Failed attempts created no port versions; no invented failure count.
- Rack persistence was already correct: all 20 racks A01–A16/N01–N04 bound to published 52U Revision `914c6915-72f1-421c-9d45-5d633ba14c29` at 09:14:47 UTC. No rebinding performed during repair. Shared ModelBinding now has opt-in completion handling for Kickoff: immediate receipt feedback independent of cache refresh, all-success closes both sheets and triggers one background preparation calculation; partial failures retain only failed-object retry. If an earlier calculation is active, one recalculation is queued for after completion. Ordinary CMDB callers retain their existing result view.
- Root acceptance: reviewed phase boundary and exact correction scope; Sol tsc/targeted Go/ESLint passed. Real-browser network-fixture tests covered all-success (20 requests items) and partial retry (20 then only 2 failed items), both closed sheets and issued exactly one preparation request, zero endpoint writes/page errors. Those binding receipts were browser test fixtures, not additional project mutations.
- Real browser then submitted exactly one actual preparation task and opened the pinned Topology link. Result: readiness `50fbac59-7dcc-4b5d-905a-f0a0bbb08b48`, CMDB Revision `275c9e44-b611-4640-95f0-8347b63e1a98`, state ready, blocking/warning/unknown counts all 0 at 09:33:28 UTC. No new recognition or model calls; no Release published. Ready means implemented planning checks pass, not actual port mapping/hardware discovery or Fabric/Provision completion.

## 2026-11-12 — Topology preparation fact gaps, rule v4

- Preparation now checks applicable Planning inputs only: missing catalog models no longer create cross-view device tasks. Rack model/height gaps affect exact elevation/capacity and remain warnings; missing rack placement remains explicit Unplaced, independent of Pod ancestry. Missing physical ports still require real source-backed input; unknown roles remain unclassified.
- Gap contexts carry selected affected views and G/N/C/L/R requirement references. Confirmed/source instance dimensions take precedence; catalog height is a fallback expectation. Model templates do not satisfy recorded physical-port requirements.
- Existing grouped UX remains: selected rows govern placement adoption, model bulk preparation rereads assets and excludes existing bindings. Already-bound rack geometry gaps lead to normal CMDB review. Consumer/write capability gaps and Fabric/Provision, forwarding, optional geometry/power dependencies are separate from manual project-input groups.
- Immutable historical checks retain their contents. The UI identifies pre-v4 checks, withholds obsolete task groups/success conclusions and offers the existing background recalculation action; successful tasks refresh latest scenario/readiness. Opening the page does not create a project task automatically.
- Focused CMDB rule tests (10 cases plus reviewed role precedence) passed; TypeScript and targeted ESLint passed. A later Go compile was temporarily blocked by concurrent shared httpapi changes (undefined Available/Unavailable); root must rerun after those land and perform consolidated real-browser acceptance. No project data, frozen CMDB schema, migration or OpenAPI changes in this slice.

## 2026-11-12 — CMDB rack placement applicability and planning input

- Confirmed asset creation already accepts planned assets without a model, serial, MAC or rack; cable specifications also have no rack dependency. The misleading cable rack requirement came from the unconditional Asset Detail placement tab and generic placement picker, while the placement API did not reject cables as U-consuming devices.
- Cable details now expose their identity/specifications without the rack-placement tab, including recovery from stale `tab=placements` links. Rack detail continues managing its contained devices; its picker excludes racks and cables. The API rejects creating/correcting rack or cable U occupancy after the existing authorization and project-scope checks; closing historical records remains possible.
- Planned positions with unknown rack geometry can now be entered, matching existing migration 00044/server behavior. Their capacity remains explicitly unevaluable; observed placement still requires known rack capacity. Unknown device height and installation face are not defaulted, and existing overlap, identity, evidence and permissions remain enforced.
- Focused verification passed: isolated DB migrations and RackPlacementLifecycle integration (including rack/cable 422 with no persisted occupancy), scoped-identity/planning Go tests, TypeScript and targeted ESLint. Real-browser check used an existing cable read-only, then intercepted unknown rack geometry for a server form: planned save enabled, observed save disabled, zero write requests and zero page errors.
- No OpenAPI, schema or migration changes; no project data modified. Other custom asset categories are unchanged. Restart the API with this commit to activate the new command validation.

## 2026-11-13 — Kickoff 关联整理超时：最小断点续跑修复

- 用户限定：不改Skill工作机制和Kickoff主体流程，仅修复`test-skill-e2e-20261112-045201`新识别任务失败。导入`01a1d30d-c396-79dc-8d86-556c3e79b944`（线缆连接信息汇总.xlsx）已解析8180行、8次区域语义调用全部成功、保存8187候选；后续resolveImport在Worker单轮2分钟窗口内连续处理全量候选且无持久游标，超时重试从头扫描，最终3次耗尽；04:06:30 UTC PostgreSQL关联查询取消与此吻合。
- 生产代码只改`services/api/internal/kickoff/resolver.go`：保持原200条批次、CMDB匹配/规则/权限和事务结果；每轮读取201条以判断续页，结果与当前代次游标原子保存到既有`kickoff.job.checkpoint.resolution`，通过现有`jobs.ErrYield`续调；失败回滚不推进游标。完成标记仅属于当前任务/Import/normalization_generation，新识别或入库任务不继承旧完成状态。原文件checkpoint字段保留。
- 未修改Skill定义/Prompt/AI Gateway、finishImport/finishCommit编排、Worker租约/重试配置、前端、HTTP契约或数据库结构；冻结Topology和用户已有改动未动。未增加模型/资料/入库门禁，不自动采用或写入CMDB。
- 增加`resolver_resume_test.go`：隔离空库迁移至48，401候选跨批续跑、故障后断点不前移、已提交候选不重复、原文件checkpoint保留、代次变化不误用完成标记通过（约0.34秒）；隔离库已清理。Kickoff/jobs包测试与编译、gofmt/diff检查通过；没有重复全系统/CMDB/GPU审查或外部模型测试。
- 已部署当前keel-v2-dev后端，通过现有`/kickoff/imports/{importId}/retry`恢复同一原任务；最终导入`awaiting_review`、Worker`succeeded`、resolved_generation=1、resolution.complete=true。8187候选全部保留，document_semantics调用仍为原8次，无重新解析/重新调用识别模型；本次没有自动确认采用、入库或发布。原失败记录保留，用户刷新原任务即可继续后续步骤。

## 2026-11-13 — Kickoff 识别→候选→采用→入库工作流核查（仅审查）

- 用户要求全面核查工作流，本轮未改业务代码/Skill/HTTP/数据库结构或冻结Topology，未对用户项目执行识别、采用、入库、发布。依据现有`05-kickoff/02-ingestion/INGESTION-PIPELINE.md`§5–13、`01-domain-model/CANONICAL-DOMAIN-MODEL.md`“型号增强与持续采用任务”、`05-api/API-AND-EVENT-CONTRACTS.md`§15、当前`contracts/openapi/kickoff.yaml`、`06-ux/INTERACTION-FLOWS-DETAILED.md`§3–4、`09-performance/PERFORMANCE-ENGINEERING.md`§3。以`d39c1f8`为代码定位，不把上次超时修复等同全流程验收。
- 当前正确职责：Skill生成有证据的候选；prepare任务服务端冻结所选ID/版本、自动匹配；accept冻结结果/审核决定而不写CMDB；commit通过领域服务按依赖事务写事实/证据/ChangeSet。型号Expected富化与来源分开，无型号不阻断普通设备；项目授权和固定身份检查存在。上次8187候选的关联断点修复保持有效，不重复调用AI。

| 优先级/编号 | 已确认问题与定位 | 影响 | 最小修复方向 |
|---|---|---|---|
| P1 KWF-01 | `review_tasks.go:454`仅将选择换成chunk，`commit.go:195`按chunk读取全部accepted候选，不携带当前task选择边界。隔离复现：任务仅选1条，同chunk另有1条此前已采用记录，入库适配器调用2次，候选提交标记2条。 | 先前批次残留/取消后仍accepted的记录可能随本次提交；不是“任意未审核数据入库”，但超出本次用户确认范围。 | 将当前任务的稳定候选/决定/快照范围传递到提交执行，不能仅靠chunk推导；旧显式chunk命令保持其原语义。 |
| P1 KWF-02 | Worker失败触发器（migration00032）恢复Import/chunk，却不恢复review_task。隔离复现：任务存储仍committing，`reviewTaskJSON`显示failed；`runReviewTask`commit只允许frozen，cancel也不允许committing（`review_tasks.go:144/170`）。 | 原批次入口无法直接重试/取消，只能绕路建新批次或旧chunk命令。 | 统一失败后的可恢复冻结态，保留快照/已成功批次，并从原任务继续失败成员；前端使用同一恢复语义。 |
| P1 KWF-03 | `commands.go:134–183 applyMappingTx`只检查Import状态/已入库，不检查采用任务；直接supersede所有候选，未同步作废旧冻结批次。隔离复现：旧task=frozen，其已采用candidate=superseded。 | 重映射使已冻结选择失效，旧任务/计数仍保留，后续可能空提交或阻止新选择。 | 重映射与采用/入库采用一致锁顺序；显式作废旧待执行批次并保留历史，使新代次重新选择，不能沿用旧冻结快照。 |
| P2 KWF-04 | `services/api/internal/cmdb/import_details.go:196–212`在已有planned Cable Profile时跳过正式规格更新，新字段只进reviewed_import。代码确认，未对用户项目做增量写入试验。 | “已入库”但新的明确长度/料号/介质等可能无法被正式typed消费者读取，逐步富化不完整。 | 复用CMDB现有时态Profile服务补空缺；已确认冲突显式处理，不覆盖Observed，不改核心模型/Topology契约。 |
| P2 KWF-05 | `apps/web/src/features/kickoff/Workspace.tsx:771`结果表调用完整`/candidates`，既有`/candidate-selection`未用于该主列表。真实只读样例50条：完整1,677,452字节，轻量18,357字节（约91倍）；本机单次179/103ms，不是SLO。 | 证据/型号快照重复下载，增大传输、解析与表格内存，已加载更多时累积；不是缺数据。 | 使用现有轻量选择接口承载列表，必要展示字段按原契约补齐，选中再读取详情；不新造API/DTO，不减少集合或总量。 |
| P2 KWF-06 | `pipeline.go:441`后处理未同步准确阶段；`jobs/worker.go:74/111`和终止触发器将错误折成JOB_FAILED/WORKER_ATTEMPTS_EXHAUSTED。上次恢复时关联已推进，Import仍显示scanning/scan。 | 识别、关联和入库失败的阶段/原因难定位，页面可能表现为一直扫描；不等于文件/模型出错。 | 在现有任务记录内保存真实阶段、进度与可读错误码/关联日志，不改变Skill或另造任务框架。 |
| P2 KWF-07 | 现有`TestReviewCommitTransaction`本轮隔离执行在`review_test.go:245`失败：旧P5断言要求缺型号/端口导致≥2个blocking；当前规则v4实为blocking1/unknown2/warning1。 | 后续source-intent冻结/入库与命名确认子例未执行，不能宣称当前端到端测试已通过。 | 更新过期断言，将核心审核/提交与P5断言独立验收；不能为了测试恢复已取消的型号/端口规格门禁。 |

- 证据：三个P1在单次最终隔离探针中复现（约0.23秒；真实数据库/控制流，入库写适配器为记录桩，非生产CMDB写入），临时探针与随机数据库已清理。既有集成测试在过期P5断言前确实完成“事务末尾注入失败→事实/提交标记全回滚→显式重试→completed”，但整个测试为失败，不能写成全套通过。真实现有项目页面1440×900只读检查无pageerror、无POST/写请求；请求上下文含正确项目，审阅/入库权限可见。
- 证据归档：`docs/qa/kickoff-workflow-audit/evidence.json`及`recognition-records-1440.png`。本轮未执行用户项目的正式采用/提交，也未重跑文件识别或改变Provider。建议后续一次修复KWF-01/02/03的选择、冻结、失败恢复闭环，再补KWF-04正式字段富化，同时完成KWF-05/06/07的轻量读取、状态与验收；不重写Skill/主体流程，不追加新的门禁。本记录是审查结果，不是修复完成声明。


## 2026-11-13 — Kickoff KWF-01/02/03 修复闭环

- 用户授权先修审查中的三个P1；本节更新上述审查项的当前状态为已修复，KWF-04/05/06/07仍保留原记录，不宣称全量工作流缺陷全部消除。没有重写Skill、增加型号门禁、改变候选→采用冻结→CMDB入库主体流程或触碰冻结Topology。依据既有Ingestion Pipeline、Canonical Domain Model中持续采用任务、API §15及当前Kickoff OpenAPI；不增改HTTP契约、生成代码或数据库结构。
- **KWF-01 选择范围**：`review_tasks.go/queueTaskCommit`将混合来源组中的本次冻结成员拆成独立执行组，再调用既有提交服务；拆组与排队在同一事务中，最多处理既有200组窗口。原组的未选记录保留可提交状态，后续批次仍可入库；不是简单过滤后把整个来源组误标完成。提交进度计数只包含本批次真正完成并持有冻结快照的成员。
- **KWF-02 失败恢复**：统一任务状态表达，committing批次的执行者failed/cancelled时对外呈现frozen；读取、原批次commit/cancel和互斥判断均使用相同有效状态。保留原冻结成员、快照及已成功ChangeSet，既有按钮即可重试剩余组或取消；不会另起批次绕过未完成的冻结范围。数据库原始执行历史仍保留committing/failed，实际当前状态须联合任务与执行者读取，不直接按单表状态判断。
- **KWF-03 重映射作废**：`commands.go/applyMappingTx`在同一事务中取消旧待处理/冻结批次，并将旧候选superseded且revision递增；保留审核决定和历史快照。旧review worker在下一批次边界识别取消并退出，不重新处理旧结果；保持既有锁顺序，不在持有import锁后反向锁review执行者。已提交正式事实仍遵循既有禁止重映射规则，没有修改CMDB历史。
- 验证：独立PostgreSQL空库迁移到48，`TestReviewTaskLifecycle`五个子例全部通过（scope/failure/worker_cancelled/cancel/mapping）；覆盖选一条只写一条、未选成员后续独立入库、部分成功后失败重试不重复写入、执行者取消后的恢复、显式取消和旧批次作废。使用真实事务/触发器/权限及HTTP命令，CMDB写适配器为记录桩；不冒称用户项目生产端到端入库。独立测试库已清理。开发容器`go test ./internal/kickoff ./internal/kickoff/jobs`通过。
- 部署：确认Kickoff没有queued/running任务后重启`keel-v2-dev-backend`，启动正常、迁移仍为48。真实现有项目页面1440×900只读浏览无pageerror、无API写请求；没有重跑识别、采用或入库用户数据。临时浏览器会话已删除。前端源码未改动，失败恢复使用既有frozen批次按钮。
- 证据：`docs/qa/kickoff-workflow-audit/lifecycle-fix-evidence.json`、`recognition-after-lifecycle-fix-1440.png`；回归代码`services/api/internal/kickoff/review_lifecycle_test.go`。原审查截图/结果保留作为历史，不覆盖为已通过结果。


## 2026-11-13 — 识别工作区整体UI/UX与工程数据展示完成

- 范围：按用户确认的八类问题整体重排识别详情，不只修改工程数据表。前端已在当前5174 Vite环境生效；无后端/API/迁移/生成客户端/Skill变更，没有触碰冻结Topology。
- 页面/数据/交互映射：`Workspace.tsx`集中分类/问题组/状态筛选，将lane/status/group/view保存到既有URL，清除筛选和旧请求取消；概览/工程数据共用唯一`ReviewTasks`，整批、当前筛选、显式所选的输入边界明确，采用后不再将已关闭记录留在当前选择范围。`ReviewTasks.tsx`使用紧凑横向三步和当前主操作，保留推断批量确认、取消、冻结、独立入库、失败恢复与任务记录；撤除与主按钮调用完全相同prepare命令的重复重新匹配入口。
- `CandidatePreview.tsx`是只读领域展示组合，主表直接展示设备/类型/型号/SN/机柜/U位/角色，以及A/B设备和端口、模块、线缆规格和标签；使用现有content/diff/model_enrichment，不生成事实。已有CI显示真实target/result ID；新设备显示“新建后生成CI”，不把候选UUID伪装成CI。明确保留型号Expected与候选角色语义，原文长度无单位时不擅自加米。
- `ImportOutcome.tsx`合并本批统计、突出真实人工例外；系统关联按需展开，型号复用为可选增强。`Review.tsx`保留已有唯一详情Sheet、证据、差异与修正，批量忽略和同类型型号配置改用共享DropdownMenu；主表与概览仍可打开型号分组匹配。来源/映射修正、参考清理、正式资产跳转和统一任务记录均保留。
- 权威：全局Design System §6–9/§12、Component Stack、Kickoff详细交互§3–4与密度/批量规则；在现有`05-kickoff/06-ux/UX-INTERACTION-STANDARDS.md`追加“2026-11-13 识别工作区整体重排与工程数据主表”。仅提交该追加段，用户原有未提交的规范内容继续留在工作区，未混入本次Commit。
- 验证：前端TypeScript/Vite build通过；定向ESLint无error，保留TanStack React Compiler兼容性warning及既有大chunk构建warning。真实现有项目只读Playwright通过选择/跨标签范围、筛选刷新恢复/清除、详情Escape、批量忽略弹窗取消、型号窗口、来源和任务记录跳转；1440×900、1920×1080截图及英文展示通过，无pageerror/API写操作。
- 关键操作另用独立空库与现有API浏览器fixture验证：所选1条→准备→取消重选→显式冻结；API验证frozen/total1/committed0；切换概览→显式入库→主表显示真实CI，API确认committed_at。独立库已删除，未采用/入库用户项目数据。API fixture模式只做初始化及已有轻量选择子例后承载浏览器操作，不继续旧P5断言，不能称KWF-07已修复。
- 证据：`docs/qa/kickoff-recognition-workspace/evidence.json`与六张真实截图；用例`tests/kickoff-recognition-workspace.spec.ts`。临时浏览器会话已删除。
- 保留边界：审查KWF-04/05/06/07状态不变；主表仍使用现有完整candidate正式接口、服务端每页50条，不宣称API瘦身或生产性能SLO达标。现有契约未提供实体类型/任意字段搜索与整批选择的一致过滤能力，未自行增加假全量本地筛选或第二套API。


## 2026-11-13 — 识别概览六项整改完成

- 仅整改识别概览及其型号分组查询复用；“选择全部→确认采用→入库”和勾选行为保持本轮开始时的实现，未修改后台、Skill、API、CMDB或冻结Topology。`ImportOutcome.tsx`改为识别成果、真实人工问题、型号配置/参考资料；撤除独立落位数量和后台分类统计排布，零人工问题仅一行，入库关联/参考资料按需展开，参考参数明确标为本次参考方案，错误原因及重识别操作简化。
- `BulkModelMatch.tsx`提取既有`useModelGroups`查询供概览与型号窗口共享，保留原query key、分页、请求及匹配命令。已关联/未关联按未忽略的设备候选统计；未加载完整型号组时明确是局部统计，不自动遍历。未知位置覆盖率/多匹配总量当前API没有聚合字段，本轮不伪造数字、不增加后端接口；位置详情和多配置选择仍由工程数据/型号窗口提供。缺口与展示规则已追加原UX规范。
- 前端构建与两个变更组件ESLint通过；仅对既有项目概览和型号窗口作只读浏览检查，1440×900/1920×1080截图更新，无pageerror、无API写操作。未重新跑Skill、采用或入库测试。临时浏览器会话已清理。既有只读用例的概览主按钮期望同步为用户前次确定的“选择全部”；未扩展流程测试。
- 当前5174 Vite已生效；证据更新于`docs/qa/kickoff-recognition-workspace/evidence.json`的overview_refinement，以及原overview两张截图。保留用户规范文件原有未提交内容，仅提交本次追加规则。


## 2026-11-13 — 型号匹配严重逻辑修复（查询按用户要求暂缓）

- 本轮边界：用户要求先修严重逻辑，随后明确“不修改查询，下一轮另给方案”。没有修改查询接口、SQL、分页、分组查询或轮询策略；`queries.go`、`service.go`和CMDB `import_service.go`保持不变。整组关联的后台化依赖下一轮范围传递方案，本轮未实施；现有浏览器分批执行不保证关闭页面后继续，不能宣称已解决。
- `resolver.go`：有效型号关联与实际绑定写入分开。已有CI绑定在相同型号、来源型号不同/别名未命中、目录暂无唯一匹配时仍保留，不再用model_revision_id=NULL表示无变化；自动匹配不能替换已有绑定。显式选择新配置才形成型号变更。候选原文/机柜/U位等内容保持不变，未匹配或多配置不增加采用门禁。
- `commit.go/modelBindingChange`：只把真正改变绑定的Revision传给CMDB，复用相同配置不重复执行绑定；不改正式写入/权限/冻结规则。`review_tasks.go`按有效型号计本次匹配结果，兼容旧候选Enrichment内已有Revision。`samePreview`比较有效型号，避免仅因旧数据把无变化关联存成NULL而重复要求审阅。
- 前端：配置集合改按Enrichment内真实Model Revision ID去重，避免多个旧NULL键合并漏项；有效型号读取兼容旧配置快照，整组“只补未绑定”不再把已有快照当作未绑定。单条详情修改非型号字段时不把继承配置隐式作为替换指令发送，已有配置不在名称匹配候选中时仍显示其可读版本。
- `ModelGroupBinding.tsx`与`Review.tsx`的手工批量命令：首次提交固定候选ID/版本、型号、说明和幂等键，失败后沿原参数/分批进度重试；即便服务端已成功而响应丢失、刷新后可关联数变为0，仍允许重放该已开始命令。更换配置需退出当前操作重新开始；失败/退出刷新已有数据缓存，避免继续用旧版本。此为浏览器当前操作内的重试一致性修复，不是持久后台续接。
- 验证：独立PostgreSQL迁移到48；`TestEffectiveModelAndBindingDelta`、`TestModelResolutionPreservesBindingsAndSource`、`TestReviewTaskLifecycle`的16个子例通过，覆盖复用/无变化不写绑定、自动不覆盖、显式替换、新设备、歧义不阻断、源字段不覆盖、持久化关联及既有入库范围/失败恢复。写入适配器为记录/模拟端口，匹配阶段不写CMDB事实；不冒称生产项目全流程。独立库已清理。开发容器Kickoff/Jobs单测及前端构建通过；定向ESLint零错误，保留TanStack兼容warning。没有重跑用户识别、修改其型号绑定或批量改写历史快照。
- 部署：确认无queued/running Kickoff任务后重启backend，前端Vite同步生效。没有迁移/OpenAPI/生成代码变更。注意历史source_model汇总和历史任务计数未追溯重算；旧NULL字段的历史汇总口径由下一轮查询方案统一处理，不能把本轮说成历史统计全部已修复。


## 2026-11-13 — 型号组参数页与持久后台应用

- 用户本轮明确了查询/交互方案，接续并取代上一条“查询暂缓”的待办：型号组只看型号、数量和匹配状态，选择正式配置后提交命令，不显示设备样例、配置来源或全量查询。`BulkModelMatch.tsx`改为分页组表，`ModelGroupBinding.tsx`改为行内参数选择；复用`ModelConfigurationPicker`的已发布Revision选项。移除浏览器枚举全组候选、样例详情、历史配置来源面板和全导入扫描按钮；系统既有自动匹配及按组重新匹配保留。
- Kickoff OpenAPI兼容升级1.1.0：既有review-tasks接收可选model_revision_id，source_model组返回类别/型号/厂商/可操作数量/活动占用/最近匹配任务；Task追加model_group_id。生成TS、聚合契约和Go客户端/HTTP类型；没有修改CMDB或冻结Topology契约，没有新增路由、表或迁移。组摘要兼容旧Enrichment配置关联计数，sample_candidate_ids保持原有兼容但UI不读取设备详情；分页后补任务元数据，避免每组查询任务列表。
- Go复用已有后台任务/200条批次，持久化组范围、候选版本和所选配置，允许明确纠正尚未采用候选的既有匹配；自动匹配仍保留已有CI绑定和用户明确选择。记录审核决定，匹配阶段不采用、不入CMDB、不覆盖来源字段。缺身份但型号有效的候选可保存型号，原工程身份规则仍决定其采用就绪，不新增型号门禁。关页面不会终止已提交任务；详细日志在任务记录，本行显示进度。
- 验证：一次独立PostgreSQL集中测试通过TestModelGroupBackgroundTask（500设备跨200条批次、切换执行者继续、幂等重放、再次选配置纠错、已采用/其他组不变、旧快照计数、任务摘要）、TestModelResolutionPreservesBindingsAndSource及TestReviewTaskLifecycle。独立库已清理，写事实端口使用测试替身，不冒称生产入库全流程。前端构建、定向ESLint、Kickoff OpenAPI lint及生成Go客户端/HTTP编译通过；保留14条既有契约warning及前端chunk warning，不宣称生产SLO。
- 当前5174只读浏览验收：既有项目/导入下型号组表、行内配置选择、任务入口可见；1440×900与1920×1080无页面异常/API失败；型号窗口未调用候选详情或全量选择API，无POST/实际型号修改。证据`docs/qa/kickoff-recognition-workspace/model-parameters-evidence.json`及model-groups-1440/model-parameters-1920截图。后台确认无queued/running任务后重启，最新服务与前端已生效；临时IAM会话清理。本轮未重新识别/采用/入库用户项目数据。


## 2026-11-13 — 型号组行操作消歧

- 修复行尾RefreshCw图标实际提交匹配任务造成的误导：行操作改为带文字“自动匹配”，提交中标明状态；反馈包含来源型号和处理数量。窗口顶部另设“刷新状态”，仅refetch组摘要，不提交后台任务。配置选择及后端工作流不变。
- 接续用户反馈修复全部行变灰：前端提交中状态按group_id隔离，明确配置提交也使用同一行状态；后端创建匹配任务改为按实际候选集合判断重叠，独立组可分别排队，同组/部分候选相交拒绝重入，采用/入库仍保留导入级互斥。组摘要operation_active只标记当前组匹配或导入级采用占用；完成A组不会关闭用户正在选择的B组配置。
- 集中验证TestModelGroupBackgroundTask及TestReviewTaskLifecycle通过：A组活动时B组状态可操作，B组可提交/取消，重复A组、跨组ID但成员相交、采用任务仍按预期拒绝。沿用500条任务续接校验；独立测试库已清理，不重跑用户识别/入库。定向ESLint及前端构建通过。仅在原Kickoff OpenAPI修正operation_active说明并同步生成客户端，无新字段/路径/迁移；冻结CMDB与Topology未改动。


## 2026-11-13 — 识别工作区同屏任务/详情与型号组轻量状态

- 用户本轮要求：左右两张独立卡片，识别任务:任务详情=1:10，默认最新任务，点击只切换右侧内容，明确hover/highlight。`Workspace.tsx`复用共享Card，桌面1fr:10fr，左栏独立滚动/分页；当前任务固定侧边强调与背景高亮，hover轻背景，焦点独立，aria-pressed表达选中。右侧复用原ImportDetail的全部概览/工程数据/来源修正、候选/采用/入库、型号匹配和任务记录能力；撤除返回单独列表的箭头。
- 默认使用既有项目导入API的首条最新记录，选择以当前results路由的task参数保存；刷新恢复，切换任务重建详情上下文并清理上一任务勾选/过滤。既有results/:importId和import旧深链继续有效，上传、来源或任务记录跳入后同样展示双卡片。项目和Deployment隔离保持，未修改Skill/业务流程或新增API。
- 真实数据联调暴露型号组占用查询过重：组内候选ID只在数据库聚合一次，使用现有task_item索引与该组成员求交集，不再为每个活动任务重复扫描候选/计算来源组哈希；最近匹配任务复用统一基础元信息，排除其不需要的采用样例和已入库计数子查询，避免把审核明细查询带入组摘要。API字段、客户端和互锁语义不变，不发送完整成员ID到浏览器。
- 验证：修改后独立库的TestModelGroupBackgroundTask/TestReviewTaskLifecycle通过，覆盖不同组可提交、同组/成员重叠不可重入及采用互斥、原500条续接；独立库清理。前端定向ESLint和构建通过，既有chunk warning保留。当前环境型号组摘要一次真实读取200、15组约0.91秒，不声称生产SLO。当前backend已在无活动Kickoff任务时重启；Vite5174已生效。
- 只读浏览验收1440×900和1920×1080：默认最新任务、选中/hover区分、同路由切换详情、刷新恢复和旧深链、型号“自动匹配”与只读“刷新状态”均通过；1440实测左右102.53/1025.47px，比例10.002，页面无横向溢出。无pageerror/API失败/写请求；截图与证据在`docs/qa/kickoff-recognition-workspace/tasks-detail-*`。临时IAM会话已删除，未重跑项目识别或入库，用户既有未提交规范与代码保持不变。


## 2026-11-13 — Kickoff Topology补录规则v5：冻结消费口径与真实差额

- 本轮用户授权整改此前核查的补录问题。依据冻结共享输入契约§12–17、Rack消费§3/5/8/10/12，保持Topology 1.5.0、CMDB核心/API、五工作区视觉/查询不变；无schema/迁移或客户端生成。
- `cmdb/topology_preparation_rules.go`正确识别捕获Cable，不再把设备查询排除当版本缺成员；取消零端口全场景阻塞。机柜使用Placement捕获几何/型号和绑定回退的冻结口径，版本差异只提示审阅；已知几何不因缺新绑定而重复要求型号。资产身份与项目授权检查保留。
- `kickoff/topology_gap_context.go`、`topology_source_ports.go`、`topology_source_gaps.go`按`known_at`固定已确认来源建议，以稳定Asset ID优先、唯一精确旧别名辅助，比较具体来源端点与捕获端口集合，而非数量是否为零；Expected不实例化、不覆盖确认值。来源回执CI和CMDB成员由CMDB领域reader读取，Kickoff不访问CMDB私表。按导入任务/所选视图汇总已确认待入库与版本未包含的回执，回原采用/入库流程；明确移除记录不作为漏入库。
- 3类冻结投影缺项通过现有`contract_unavailable`单列，计算和读取均不计入人工unknown/warning/blocking；不扩展到未来Fabric/Provision。前端v5识别旧结果需重新计算；Rack ID优先预填、几何冲突入口、来源任务恢复链接与计数对齐。“未入库识别记录”与当前快照事实明确区分。未重做补录页面或增加新门禁。
- 独立库新`TestTopologyPreparationFrozenContract`、原`TestReviewCommitTransaction`、CMDB适用缺项单测通过；覆盖来源未确认/晚于快照、部分端口缺口、Cable、选择视图、计数一致和原采用/入库/持久准备。最后窄列/范围SQL调整后新专项再次通过，测试库均清理。TS/定向ESLint/构建通过，保留现有chunk警告。
- test-b300实际准备任务`01a1d59f-70e8-701e-919a-0d9edfd31c6c`成功，1234对象，Revision`e9963b2e-b472-47db-be54-ced40d4fea45`，state ready、人工0、阻塞0、能力依赖3。只运行场景计算/捕获，不重跑识别、不采用/写入工程事实、不发布Release；不代表全部资料已确认或万级SLO完成。1440/1920浏览器只读验收通过，证据`docs/qa/kickoff-topology-preparation/`，交付说明原文件§20。后端在无活动任务时重启，5174已更新；旧v4快照保留，其他项目按需重新计算。用户原未提交文件保持独立。

## Flows / Kestra — stage 1 backend baseline (2026-11-13)

User authorized the complete three-stage integration; Topology remains frozen. Stage 1 adds `contracts/openapi/flows.yaml` 1.0.0, generated Go/TS types, migration 00049, `internal/flows` Go adapter and CMDB-owned batch target authorization. Kestra OSS 2.0.7 now authenticates correctly: the old local password failed Kestra validation; only its ignored local credential was rotated and only its container recreated. No secrets in Git.

Real API checks against project test-b300: both diagnostic domain jobs executed successfully, independent outputs validated, logs returned, idempotent replay reused execution, invalid input/project omission/cross-namespace write rejected. Evidence `docs/qa/flows/api-evidence.json`. These are Adapter checks, not Fabric/Provision implementation or business acceptance. On-demand synchronization, pinned bindings, namespace authorization and native upstream routing remain server-owned. Source Release/artifact producers are not built here; see original Kestra contract §11. Next authorized stages: frontend native workbench and final browser/API acceptance, not Fabric/Provision development.

### Flows stage 2 — native and Keel workspaces

Added `/projects/:projectId/flows/{workbench/*|jobs|executions|executions/:id}` through the shared navigation adapter and existing Shell/Topbar/project selector. Native Kestra Vue UI mounts in-page (no iframe); its editor, task canvas and native execution tooling remain upstream-owned. The adapter normalizes native request URLs, isolates CSS, supplies only prefixed native tokens for native chart readers, handles native portals and server-enforces project namespaces. Native read/query POST operations remain read operations; authoring, launching and execution control use separate permissions. Credentials/CSRF for upstream remain server-side.

Keel Job forms use generated API types and existing shadcn/Radix/React Hook Form; bindings are optimistic-concurrency checked, targets use project CMDB IDs, executions have status/output validation/logs/native links. Execution lists now return a thin generated summary instead of repeating full requests/outputs; the native passthrough is documented in the original OpenAPI rather than copied into a second API model. Native list/editor loaded without HTTP or browser errors; real YAML save and canvas verified. Final end-to-end and permission checks follow in stage 3.


### Flows stage 3 — complete real-runtime acceptance (2026-11-13)

- Three authorized stages are complete: real Kestra OSS 2.0.7 adapter, typed shared Auto Jobs API, project-scoped Keel Job/execution workspaces and native workbench without iframe. Stage commits: `ac9ba44`, `dfa04f1`; this final milestone closes runtime and browser regressions. Entry: `/projects/:projectId/flows/jobs`, `/executions`, `/workbench` under that module. Existing Shell, project adapter and RBAC are retained; Topology remains frozen.
- Real API acceptance used test-b300 and one existing CMDB target without changing engineering facts: independent Fabric/Provision schemas, pinned native Flow revision despite later edits, idempotent replay/changed-payload conflict, validated outputs, paginated native logs and bound cursors. Actual Sleep Flow cancellation reached KILLED/cancelled; its temporary binding was restored. Observer read/launch/author isolation, nonmember and foreign-project execution rejection, native namespace search/write/import isolation and unknown-dispatch reconciliation passed. Temporary RBAC fixtures were removed. Native SUCCESS remains `business_status=not_evaluated`.
- Fixed genuine integration issues: native root-relative assets/API and HTTP/1.1 request bodies, scoped CSS/native chart tokens, draft direct links, hosted PWA registration and native project navigation; real YAML import is namespace checked. Durable dispatch is independent of HTTP disconnect. Execution lists refresh only active rows in the visible page, max four concurrent upstream reads, reuse the shared cursor reader, and return thin summaries; terminal history does not cause whole-project refreshes.
- Real browser checks covered Keel Job submission/result/logs, URL refresh, list, Chinese/English and 1440×900/1920×1080; native Flow creation/edit, saved revision, canvas, execution graph/status/logs and direct draft entry. Screenshots and JSON evidence: `docs/qa/flows/`. No page errors/API failures in final browser evidence. Go adapter/IAM/HTTP tests, actual generated Go client HTTP calls, TypeScript/build/targeted ESLint, OpenAPI lint, generation drift and empty-database migration to 49 passed. Existing large-chunk/OpenAPI warnings are not production SLO evidence.
- Deployment: 5174 frontend and 8082 backend use the current source; optional development Kestra credentials remain ignored/0600. Production configuration and native version-coupling boundaries are in the original Kestra integration document §11. No second engine, worker, secret manager or domain asset store. Fabric/Provision business implementations, owner-produced Release/artifact readers and Docker task execution remain outside this task. Supplying unavailable owner references is explicit, never silently accepted as verified.
- Preserve all pre-existing uncommitted user changes; permission catalog and active API inventory contain only this task's additions in the commit. Do not resume older stage-one/two pending work or change frozen Topology from this entry.


## Flows — source-customized final baseline (2026-11-14)

- User authorized a Kestra source fork/customization with full core authoring/execution capabilities, no nonessential external requests/jumps and Flows configuration in Keel AI Provider. This entry supersedes the earlier stage-two/three vendor-asset rewriting and mandatory-reload implementation; do not restore that host. Kestra runtime remains pinned 2.0.7.
- Source pin, Apache attribution, reproducible Node 24+/npm/Python build, Vue mount/navigate/unmount and source changes live under `integrations/kestra-workbench/`. Generated assets/offline templates are intentionally ignored and built into frontend public/dist; backend reads the same offline catalog. Existing React shell/project routing/RBAC and Auto Jobs API are reused. Unrelated engineering modules are route-lazy-loaded, without changing their page routes or frozen Topology implementation.
- Native YAML/scripts, No-code, canvas, revisions, execution graph/task states/logs remain. Native API calls use a dedicated SDK interceptor, not global fetch/XHR patches. Source shutdown cleans the router/stores/editor listeners; CSS/theme and portals are scoped. React/Vue history is not mutually rewritten on each native navigation. Main navigation returns without full document reload. Genuine Monaco disposal and Logs chart adapter defects found in browser acceptance are fixed.
- Server/UI telemetry disabled and verified false in runtime configs. Removed announcement/report/PostHog/PWA initialization and vendor marketing/support jumps. Markdown/editor/ordinary links do not open external destinations. Community templates are pinned local resources with real source/metadata and member reads; templates themselves may require external services when explicitly run. No automatic execution is caused by browsing.
- Flows OpenAPI 1.1.0 adds typed `/flows/assistant`; root and Go/TS generation are synchronized. Migration 00050 seeds `flows.authoring` and independent project/operation AI usage. AI Provider exposes the module selection; current environment uses the existing tested primary model. Actual AI generation returned a native-valid Log-only draft, with no automatic save/execution. Future Flow business jobs, Fabric/Provision domain implementations and business acceptance remain outside this change.
- Acceptance: clean pinned-source build, Go tests, existing generated-client pipeline/drift, frontend build/lint, OpenAPI lint and fresh migration through 50. Real native creation/save/execute/canvas/logs passed; final source navigation, no external requests and screenshots are in `docs/qa/flows/`. No credentials in artifacts. Cold first load still includes native editor/library initialization; do not promote desktop diagnostic timings to a production SLO. Preserve all user uncommitted changes.

- Performance root cause resolved in the source bridge: first snapshot all computed native tokens, then write them in a separate pass; do not restore the interleaved computed-style-read/root-style-write loop. Final measured navigation remains in the original document with no external requests or browser/API errors; see the evidence JSON for exact local timing. List statistics/labels/technical namespace are optional columns, not removed capabilities. Legacy proxied upstream HTML routes redirect to the source-customized project workbench, so the unmodified vendor bootstrap cannot reintroduce external requests.

- Final desktop diagnostic: workbench return to visible real Flow rows improved from ~5.2–5.5s to 581ms after batching token reads/writes; initial path in that run was 2387ms including initial Keel/Jobs load. One document request, zero external requests/browser errors/API failures. AI UI submission returned a native-valid draft and opened it in the editor; No-code uses upstream BlockEditor (not the legacy `.no-code` component). See final evidence, not earlier loading-frame measurements.

- Native UI action visibility maps the existing Keel read/author/launch/execution-control permissions rather than OSS Me always granting every action; role refresh updates the native user without remounting or losing the editor. This is UI adaptation only; Go authorization remains authoritative.


## Flows — 自研工作台接口整理（2026-11-14，等待用户指导）

- 当前任务已收窄为只整理后续开发接口。新增 `contracts/openapi/proposals/flows-workbench.yaml` 0.1.0-draft；45个新operation与原assistant引用。原集成规范§12记录页面/权限/原生接口映射、ID、分页、并发、控制/日志/SSE、文件输入、AI及上游实际分页边界。
- **候选未实现、未接入生产root；正式仍为flows.yaml 1.1.0。** 不把静态契约/生成通过当作接口已交付。后续按用户统一指导批准并合并原flows.yaml，移除候选，不保留第二套正式契约。
- 本轮不修改工作台、Adapter、数据库或运行数据，不停止Kestra；现有界面及Auto Jobs/AI保持。Go/TS生成在临时目录完成，不触碰正式客户端；只有SSE扩展引用产生的未使用组件提示。后续开发针对对应操作验证上游能力，不重跑全套业务。

## Flows — V2.4 阶段一完成（2026-11-14，等待阶段二确认）

- 最新任务权威：设计包根目录`KEEL-FLOWS-Kestra.md` V2.4，严格执行§1–§9及§11–§14；本轮只完成§10阶段一，不自行进入阶段二。原生UI仍运行，既有Auto Jobs保留，不开发Fabric/Provision调用端。Topology冻结不变。
- 在运行Kestra OSS **2.0.7**镜像内读取正式`META-INF/swagger/kestra.yml`（亦由`/swagger/kestra.yml`公开提供），对照现有Adapter和已装Schema完成审核；不是依赖UI SDK/静态YAML解析。原集成规范新增§13，逐项使用任务书§4的六类状态，说明前端自建、Edition和实际缺项。原规范早期禁止自研UI的条款被此次明确授权替代，不再作为后续阻碍。
- 唯一候选`contracts/openapi/proposals/flows-workbench.yaml` **0.2.0-draft**：46个新operation，加原assistant引用；补Flow Dependencies、独立NamespaceFileRevision，纠正插件Schema输入/输出及同级definitions→$defs、源文读取source=true、真实触发器/Backfill方法。逐operation登记运行版本公开operationId；非首期必需Backfill/KV/Metrics仅作候选，不实施。**候选handler未实现、未并入生产root，正式flows.yaml仍1.1.0**，不宣称阶段二API/页面已完成。
- 现有Adapter新增`LaunchFlow`原生普通/FILE multipart输入，原Auto Jobs `Launch`直接复用，现有envelope/权限/业务Schema不变。没有另建Adapter、执行器、状态机、日志服务或Secret Manager。
- 当前开发Kestra补Docker socket及原生VOLUME传文件；`infra/dev/kestra/ssh-anchor/`是无密钥Shell/Python/OpenSSH镜像和验收Flow，不是新常驻服务。`compose.ssh-test.yaml`仅是无宿主端口的临时测试目标。凭据从既有SecretStore经当前OSS的SECRET_*运行时机制注入，严格Host Key校验开启。
- **真实SSH通过**：test-b300 Namespace，Execution `604XG3Wx4WqQQX4ZKkXuQy` / Revision 1 / TaskRun `2xgVWFLqJsvl1kRvAZw1Ii`；固定版本脚本、远端安全命令、stdout/stderr、目标JSON结果均经Kestra API读取成功。证据`docs/qa/flows/stage1/`，可重跑`scripts/check-flows-ssh-anchor.sh`。临时SecretStore记录/私钥、Kestra测试Secret环境值和测试目标已清理；Flow/脚本/执行历史留存，不触碰CMDB。
- 验证：当前公开OpenAPI逐操作映射、插件实际Schema及引用核对、Flows Go模块测试、候选lint/bundle及Go/TS实际生成编译、脚本语法和定向diff检查通过。保留既有SSE StreamEvent扩展引用未使用提示。无前端修改，不做浏览器截图/全仓测试，不将编译当最终业务验收。
- 明确缺项：当前没有完整版本化Media Library服务，只有Namespace Files和通用S3；已验证固定脚本文件路径，不能冒称大型介质目录/来源/授权下载已完成。原assistant尚无完整四模式/脚本Patch及TaskRun上下文，留阶段二增量接入原Gateway；OSS SECRET_*没有原生项目Secret ACL。Docker socket开发接入和单目标验收不等于生产隔离/批量SLO。详见原集成规范§13，不另造架构或凭据代理。
- 停在阶段一。等待用户确认后按脚本优先开发Keel自有工作台；不会自动重做Adapter或开始未来业务。用户预存未提交文件保持原状。

## Flows — V2.4 阶段二：自研 React 工作台（2026-11-14）

- 用户已授权阶段二；当前权威仍为`KEEL-FLOWS-Kestra.md`§1–9、§10阶段二及§11–14。本节取代此前Vue源码定制的**前端入口**，不重新实现已有Adapter/Auto Jobs，不启动Fabric/Provision业务。Topology冻结保持。
- 新入口：项目内`/flows/studio[/flowId]`、`/flows/runs[/executionId]`、`/flows/library`；既有Jobs/业务Execution保留。旧原生工作台入口跳转新Studio，删除React NativeWorkbench挂载和旧CSS，历史Vue定制源保留审计；浏览器不再加载其UI。旧native proxy的Flow定义写入关闭，防止绕过新版保存冲突检查；原有正式Auto Jobs不受影响。
- Script-first Studio：本地Monaco、Shell/Python、真实插件Schema Inspector、任务/子任务组合和顺序调整、ELK compound Canvas、YAML高级模式、原文AST局部Patch、草稿按账号/项目/Flow隔离。校验、显式Diff保存、Revision历史/还原到草稿、并发冲突对照均使用真实Kestra。Canvas不是第二份定义或执行状态。
- 执行中心：真实native状态、TaskRun/attempt、图/时间线、日志分页和筛选、输入/输出/实际文件、逐目标result.json；选择图节点保留真实TaskRun ID。单Execution三秒有界snapshot+singleflight复用，仍先授权，不全项目轮询。确定失败和不确定dispatch区分，同幂等键不重复下发。
- 文件库复用Kestra Namespace Files；固定版本+SHA256+来源引用，FILE input/`keel.script.<inputId>`绑定已签发的项目内引用，启动时由既有Adapter取固定版本文件。00051仅dispatch receipt，00052仅native文件来源元数据；没有新文件系统/状态机/脚本仓库。
- AI Ask/Edit/Plan/Fix在原Gateway上接入任务Schema/授权Execution日志上下文；返回候选Diff，人工应用至草稿，仍需单独保存和执行。无模型密钥/SSH密钥进入浏览器，无自动执行。
- 正式契约`contracts/openapi/flows.yaml`2.0.0，同步聚合OpenAPI、Go与TS生成代码；draft proposal引用已实施操作，未来无消费者操作仍留draft，不假装交付。构建离线模板只运行`scripts/build-flows-resources.sh`，输出`apps/web/public/flows-resources`（ignored）；生产配置`KEEL_FLOWS_RESOURCES`，不再需要Vue UI构建。
- 设计/接口/组件映射、代码边界和限制集中到原集成规范§14及原本地开发规范新增节。新增Monaco/yaml/ELK版本与原因记入原TECH-STACK-DECISIONS，不另造架构规范。
- **明确边界**：大型OS/固件S3介质流式上传/授权下载尚未完成；现有小脚本/工具文件可用，JSON/base64请求64MiB上限，不能冒称完整大型Media Library。未知插件复杂结构回YAML；生产Docker/OSS Secret ACL/规模SLO沿阶段一限制。阶段三最终SSH重跑、完整权限/整体验收需用户确认后进入。
- 验证实录：定向Go包`flows/flowsclient/httpapi`通过；4项YAML AST往返/未知字段保护测试通过；新Flows文件ESLint、TypeScript及Vite生产构建通过（Monaco/ELK分包体积及Library静态引用警告保留，不宣称消除所有构建提示）。正式Flows和draft lint无错误，既有示例/operation提示未当新业务缺陷；实际重新生成Go/TS并比对修正了2个Namespace File响应header漂移。
- 真实证据：`docs/qa/flows/stage2/api.json`记录r1/r2、409、历史原文、compound graph及幂等；`ui-edit-run.json`记录React页面Diff保存并执行`5CEaELou4OxOJfQ8IaIJWk`，新脚本marker出现在真实日志；`fixed-file-run.json`记录固定文件r1由正式launch解析执行成功`52zSHhHElSRECkhxQDp7PG`；`ai.json`记录真实Provider候选→Diff→草稿，无自动保存/执行。浏览器1440×900/1920×1080截图在同目录，catalog/studio/canvas/library/execution/target-results/AI Diff；全入口检查无pageerror、HTTP失败或非本地请求。收口发现并修复Diff卸载model生命周期异常，后续AI Diff关闭无错误。
- 本阶段到此停止，等待用户确认阶段三；本地5174已切换新React页面，8082使用新后端，Kestra8099仍为执行引擎。用户已有未提交规范/数据/其他模块文件保留，不纳入本次提交。
- 最终diff核查：28个正式workbench路径；生成聚合契约中所有非Flows路径与HEAD语义一致，原有Schema只修改FlowAssistantRequest/Response。高级Execution操作仍留draft，正式Action只公布当前执行中心使用的kill/pause/resume/restart/replay，确定4xx保留真实错误，不伪报已接收。

## Flows — V2.4 阶段三完成／当前自研工作台基线（2026-11-14）

**当前正式契约：`contracts/openapi/flows.yaml` 2.1.0；运行引擎：Kestra OSS 2.0.7。** 本节与原集成规范§15是最新Flows入口，覆盖旧“等待阶段二/三”、Vue入口和候选契约未交付的历史状态。当前已实现的正式API通过自研React前端使用；候选中未进入首期的高级操作仍是draft，不能据此重启或扩张任务。

- 严格执行任务书§1–9、§10阶段三、§11–14：真实Keel Script Editor/AI Diff确认→校验→保存r3→正式Run→既有Adapter→Docker Task Runner SSH锚点→真实目标→原生Execution/TaskRun/logs/outputs→Keel逐目标结果；未新建Agent、SSH Bridge、Worker、调度器、Secret Manager、脚本仓库或第二套执行状态机。Fabric/Provision业务端未提前开发；Topology冻结不动。
- 本轮修复三处真实问题：①Execution原文接口原先读了Kestra不含YAML的结构响应，现按该执行的Flow ID＋固定Revision读取原文，不读latest；②终态变化触发TaskRun/日志/输出/文件最终读取，避免停止轮询后仍缓存running/空结果；③当前实际循环插件是`core.flow.Loop`、上下文`item.value`，纠正Studio/AST旧ForEach快捷项，并接通原生Loop子执行。
- 当前Loop按目标产生原生子Execution。正式现有执行列表新增`parent_execution_id`过滤；Summary增补parent/parent TaskRun及iteration value/index，兼容升级2.1.0并同步生成Go/TS。后端先授权父执行，原生Search使用parentId＋kind IN NORMAL,LOOP，服务端计数/分页；UI只在真实Loop/Subflow图上按需加载分页子执行，按真实目标值下钻及返回父执行，普通脚本不增加子查询。没有全项目扫描/浏览器拼全量。
- 验收项目：`flows-final-21f39798`，ID`e17c492b-7bfb-4448-a5f9-2c1d9d4a1ecc`。单目标固定版本Execution `4PqfUx9dcwNO3F1Tt0eFOU`；AI人工确认后r3执行`7FtksTF1RB4e02AltgQqf0`，重放`1rb7368LEX3ZHQxHT6IYzX`，同键返回原回执；固定脚本r1在文件r2存在时仍被正确执行。真实双目标Loop父Execution `6L5t7tzHF7CXCG5189DJzQ`；两个独立目标各自子Execution/TaskRun/结果文件，均SSH退出0、StrictHostKeyChecking=yes，不伪造多目标结果。
- 实际验收：正式响应Schema校验（主链32项、双目标16项）；两项生成Go Client真实HTTP测试；Go定向测试、YAML AST4项、TypeScript/Vite生产构建、受影响ESLint、正式合约lint与Go/TS实际再生成漂移检查通过。12项剩余draft上游operation与镜像内正式Swagger核对；无无关sqlc/CMDB再生成。聚合契约中非Flows路径语义与阶段二一致。构建仍有Monaco/ELK大分包及Library静态/动态引用警告，不虚报已消除或已达生产性能SLO。
- 浏览器1440×900／1920×1080实测：新Sidebar/项目路由、AI草稿与显式保存执行、重放、多TaskRun实例选择、URL刷新恢复、只读账号无保存且禁止启动；父执行分页→真实目标子执行→结果/固定版本源文。API还验证了跨项目/文件访问拒绝、只读写入拒绝、CSRF、游标范围、幂等、409版本冲突，以及两套Auto Jobs独立Schema/结果映射；引擎SUCCESS不等于业务验收。
- 证据及截图：`docs/qa/flows/stage3/`，以`validation.json`、`workbench-api.json`、`auto-jobs.json`、`browser.json`、`batch.json`、`batch-browser.json`及同目录真实截图为准。原集成规范§15记录设计条款→真实消费者/证据映射。可复跑脚本`check-flows-generated.sh`只检查本模块及实际聚合客户端；SSH脚本支持workbench/batch两种独立验收。旧Auto Jobs验收已切到正式Flow保存API，不能再依赖退休的native定义写入口。
- 清理：临时SSH目标容器、私钥/runtime.env、SecretStore fixture和运行时Secret注入已清理；临时验收session及只读IAM fixture清理；保留验收项目、Flow、文件Revision和执行历史以便用户查看。用户原有未提交规范/数据/其他模块改动保持原样，不纳入本阶段提交。
- 已知边界仍明确：大型OS/固件Media Library流式传输尚未实现，当前固定版本脚本/工具文件可用；OSS Secret ACL、开发Docker socket生产隔离、生产规模SLO不因本次通过而变成已完成。没有为这些边界新建框架或虚构“全能力”。当前任务边界完成，等待下一项指令。

## Flows — 四项 authoring 修复与 AI 交互升级（2026-11-14）

- 当前正式Flows API **2.2.0**，在2.1.0上仅兼容增加assistant对话历史字段；同步聚合契约、Go/TS生成产物和上下文版本。用户本次只授权四项已审查问题及AI交互优化，未展开其他Jobs/执行中心建议，也未触碰冻结Topology、CMDB或未来业务。
- 修复：①草稿“保存并运行”先Diff/保存，再确认新版本运行；另有明确“运行已保存rN”，展示草稿不参与的说明；②Namespace File按Blob读取/原始字节下载，二进制不进入文本编辑；③文件草稿按账号/项目/路径/Revision保存在浏览器会话，切换/刷新可恢复，保存/放弃仅清除对应草稿；④Shell Commands、Shell Script、Python Script使用正确字段/语言/引用包装器，不支持的类型明确走YAML，不写错commands。
- 新React Copilot依据Kestra固定版本**原始Git源文**的Chat/Composer/ContextChip/ArtefactDraft设计，复用Keel控件与tokens：上下文选择（任务/整个Flow、已有执行）、四模式、快捷起点、连续对话、底部输入、停止、新对话、展开、Markdown/复制代码、建议卡、真实校验、Diff、应用及撤销。候选绑定发起时的原文和任务路径；只改草稿，不自动保存/运行。历史在当前账号/项目/Flow的浏览器会话中恢复，不新建服务端聊天产品或Agent。
- 原Gateway接收生成类型的user/assistant历史、当前编辑源文和已授权实际执行/版本/日志。脚本候选用对应任务的校验副本提交Kestra native validation；前端应用仍保留原文AST。没有模型工具调用、凭据明文访问、新Provider配置或第二套执行引擎。
- 可见证据`docs/qa/flows/authoring-fixes/`：测试Flow `keel_fix_0fe35327`，新版本r2执行 `6WAdM7sVVqOm2DsPZda3KN` 成功；二进制下载4096字节完全一致，文本草稿切换/刷新保持。真实AI两轮能引用上一轮标记，native校验、Diff、应用/撤销、面板重开历史通过；AI未自动保存/执行，浏览器无pageerror/失败请求/外链请求。1440及1920截图同目录。
- 验证：6项AST/脚本类型/二进制测试、Flows/生成Client/httpapi定向Go测试、TypeScript/Vite构建、相关ESLint、正式OpenAPI和实际Go/TS再生成漂移检查通过。新增成熟Markdown文本渲染依赖记录在原TECH-STACK-DECISIONS，不引入竞争UI库。原SSH/多目标/全仓检查未重复执行；当前构建大分包提示和大型介质流式传输边界仍按原记录保留。
- 原集成规范§16记录本次设计→交互→API映射，测试可用`tests/flows/authoring_fixes.cjs`配显式测试会话复跑；既有workbench browser脚本已适配新AI选择器。用户原有未提交改动保留，测试Flow/文件/历史保留，临时验收会话清理。
