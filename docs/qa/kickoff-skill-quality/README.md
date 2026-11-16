# 智能资料开局 Skill 质量整改 — 2026-11-16

## 范围与权威

依据 Engineering Agent Skill §7–9/工程语义识别节、Ingestion Pipeline §4/§12、Knowledge Sources §5–8、Acceptance §9、Performance §3。仅智能资料开局的工程解释输入/执行/知识上下文；未修改交互式规划、型号匹配、采用/入库、CMDB/Topology契约、权限、前台或数据库结构。

## 本次实现

- 原有200行解析批次顺带产生只含坐标、占用列、结构指纹和样本行号的索引，合并到原section metadata；原始解析值仍在对象存储。旧产物首次使用时逐块补索引并一次持久化，随后只按代表样本读取所需块。新增表头、型号/部件标记、端口格式、公式/列形态变化增加上下文；首尾保留，预算内跨全段分布，超过512样本明确记录omitted数量，不称全量理解。证据改为一次批量插入，避免样本增加产生逐行SQL往返。
- 来源边界采用真实row number/section本地列坐标，不以row_count代替末行。校验Start/End、binding/required/group/naming列和RE2规则；允许并列表。原Runner最多两次调用中进行一次带诊断的局部修复，保留有效区域；仍未解释部分保留原候选和证据，原checkpoint记录未覆盖行/单元格。没有增加整文件或型号门禁。
- 普通工程解释才使用“源部件/设备＋任务主题”的检索适配；多片段、去重、命中段落窗口、16000字符总预算、知识主题覆盖提示。topic检索未命中时只作产品背景回退，不称主题已覆盖，不阻断明文工程数据。其余Skill任务/交互式规划保持原检索行为。实际chunk/source/Pack revision/hash与证据引用保持，未改发布知识包。
- 文档解释Prompt单独标识engineering-document-v6，不改变其他任务版本或自动重跑已有项目。实际两次理解用时超过旧30秒默认，因此仅此任务默认共享90秒期限，保留最多一次修复且小于worker 2分钟租约；显式调用超时仍优先，其他任务默认30秒不变。

## 知识库真实检查

只读检查当前3855个chunk：未发现HTML/script/style原文或PDF换页控制符；有51个纯页码/罗马数字片段。仅在本次资料检索适配中过滤孤立页码/空白；模型显示文本规范化CRLF、换页符、软连字符/BOM/不可见控制字符，保留换行和表格Tab。原始文档/片段和内容hash没有重写。

真实已发布固定Pack检索：12片段、15794字符；B300/SN5610的ports/cabling主题检索有返回。这个结果证明检索/格式/引用链可用，不代表每个厂商断言已获得充分证据。

## 验证结果

- Go测试：`go test ./internal/kickoff/... ./internal/platform/aigateway -count=1`通过；需隔离服务/环境开关的测试按原逻辑跳过，不冒称完整数据库端到端。服务器Go构建通过。
- 新增定向测试：中部同宽新表头、不同型号/端口格式、真实末行、样本预算全段覆盖、合法并列表、错误行列/RE2、一次修复及有效区域保留、未覆盖计数、知识段落定位/表格保留/纯页码过滤、缺主题继续、文档与其他任务的超时隔离。
- 两项真实已发布知识检索集成检查通过，未调用AI或修改知识包。
- **真实AI评测**：使用已配置Provider和test-b300既有资料import的授权/固定Pack上下文，对仓库人工标注的`mixed.csv`测试文件调用Skill。fixture为明确标注的合成QA资料，不伪称用户项目事实；没有运行既有import流水线、采用、CMDB写入或Release发布，仅产生正常模型调用用量日志。
- 此次模型两次调用（首轮＋一次局部修复），约36.3秒；30/30目标字段正确；设备precision/recall各1（4台），连接precision/recall各1（2条）；3/3业务区域覆盖，needs_input为0；表头保留为reference而非资产。完整回执`mixed-live-evaluation.json`。这些是小样本结果，不能外推到所有文件。

## 后续可重复评测

标注和输入在`services/api/internal/kickoff/testdata/skill-recognition/`。可继续增加经人工确认/脱敏的真实工程样本和标注，不需建设新产品或接口。真实模型测试显式开启：在后端容器工作目录`/workspace/services/api`运行以下环境/命令；Import ID必须由操作者指定当前获授权的source_import，用于已有路由/权限/固定Pack，不自动挑选或修改项目：

```sh
KICKOFF_SKILL_EVAL=1 KICKOFF_EVAL_IMPORT_ID=<authorized-import-id> \
KICKOFF_EVAL_REPORT=/tmp/skill-evaluation.json \
go test ./internal/kickoff -run '^TestEngineeringRecognitionEvaluation$' -count=1 -v -timeout=140s
```

这不是持续跑模型的默认单测。大规模真实跨文件标注集、真实人工修正量、错误自动接受率和生产SLO尚未完成；本次候选评测没有自动接受事实，不能把未执行正式接受当作错误接受率0。
