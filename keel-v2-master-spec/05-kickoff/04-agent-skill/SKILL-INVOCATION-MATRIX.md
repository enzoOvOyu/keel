# Engineering Skill 使用场景、触发条件与工具契约

## 1. Skill 什么时候调用

| 用户/系统场景 | 是否调用 Skill | 触发条件 | 预期输出 |
|---|---|---|---|
| 上传非标准工程 Excel | 是 | 表头/结构语义未知 | 文档分类、字段映射候选、证据 |
| 上传标准 CSV 模板 | 通常否 | 确定性解析器已识别 Schema | 直接解析和规则校验 |
| 型号库精确命中 | 否 | Manufacturer + Part Number 精确匹配 | 确定性绑定 |
| 型号名称模糊/多变体 | 是 | 需要语义区分型号/平台/系统 | 候选及来源，不自动定案 |
| SN/外部 ID 精确匹配 | 否 | 唯一约束无冲突 | Resolver 自动匹配 |
| 设备名跨文件关联 | 是/按需 | 名称不一致且需语义推断 | 匹配候选和证据 |
| P2P/线序端点含糊 | 是 | 端口命名/设备别名需要理解 | Connection Candidate |
| IP 地址合法性 | 否 | 语法、CIDR、冲突等 | 确定性 Validator 结果 |
| IP 表列语义未知 | 是 | 非标准列名/复合字段 | 列映射候选 |
| 装机模板推荐 | 是/按需 | 需要解释多型号/软件栈差异 | 推荐配置候选及证据 |
| 固件兼容性最终判定 | 否 | 有可信兼容矩阵 | Compatibility Validator |
| 解释校验失败 | 是 | 用户要求自然语言解释/修复建议 | 规则解释，不更改事实 |
| 计算变更影响范围 | 否 | dependency registry 可计算 | 确定性受影响对象清单 |
| 正式入库/发布/设备执行 | 否 | 由受控业务命令完成 | Agent 不直接执行 |

## 2. 调用决策

先运行确定性 parser、mapping profile、resolver 和 validator。只有出现语义未知、跨文件模糊关联、型号变体歧义、非标准工程表达或需要解释时才调用 LLM。

不得为了“使用 AI”而将每一行数据都发送给模型。相同表头、相同结构、已确认映射优先复用规则。

## 3. Skill 输入契约

每次调用只提供：
- task_type；
- tenant_ai_policy decision (already checked by Gateway/Runner);
- pinned knowledge_pack_revision；
- retrieved knowledge chunks with server-issued knowledge_evidence_ref and source locators；
- canonical_schema_version；
- relevant_schema_subset；
- scenario_rule_subset；
- source slices with server-issued `project_evidence_ref` values (locators are resolved server-side)；
- authorized identity/model candidates；
- relevant project context；
- model output schema (`#/$defs/model_output`)。

不得默认把整个项目 CMDB、所有历史文件、完整 GPU 手册或所有 Skill 文档塞入上下文。

## 4. Runner 允许调用的内部服务（不是 LLM Tool Calling）

1. `document.inspect`：文件结构和数据区域。
2. `document.read_range`：读取指定 Sheet/Range/Page。
3. `model_catalog.search`：型号和 Model Revision 查询。
4. `cmdb.identity_candidates`：只读身份候选查询。
5. `schema.validate`：候选结构校验。
6. `engineering.validate`：确定性业务规则校验。
7. `candidate.create_or_update`：写入 staging candidate，不写正式 CMDB。
8. `review.create_task`：创建聚合审核任务。

以上是 EngineeringSkillRunner 的内部 Go service interfaces，不会作为 provider tool/function definitions 发送给模型。每个接口必须先在 Keel 后端实现并受 RBAC/tenant scope 保护；Codex 不得假设它们已经存在。

## 5. 禁止模型工具调用与高风险操作

- 模型任意 tool/function calling、任意 URL fetch、任意 SQL/数据库连接。
- 直接正式 CMDB 写入。
- 直接资产删除/退役。
- 直接 Release/Publish。
- SSH、Redfish 写操作、网络配置下发、PXE、固件刷写。
- 读取 Secret 明文。

## 6. Skill 工作流

A. Classify：确定资料意图和结构。
B. Extract：仅对不确定语义做 LLM 提取，输出原始值和 locator。
C. Normalize：优先调用确定性标准化；AI 不自行转换未知单位。
D. Resolve：读取候选并解释匹配依据；身份最终裁决交给 Resolver/规则/用户。
E. Validate：调用后端 Validator，不能在 Prompt 内代替规则引擎。
F. Review：创建分组 Candidate/Review Task。
G. Stop：等待业务流程确认；不得自行提交或发布。

## 7. 人工交互阈值策略

置信度阈值不能单独决定自动接受。自动接受必须同时满足：
- Schema 有效；
- 确定性规则通过；
- 无身份冲突；
- 非高风险字段/关系；
- 来源满足该字段权威策略；
- 项目策略允许自动接受；
- 具备完整 evidence。

SN 冲突、设备替换、已确认值覆盖、端接改线、IP 冲突、型号大变更、固件不兼容必须进入显式审核，即使模型置信度很高。

## 8. 失败与降级

- Provider 超时：按有限次数退避重试；不阻塞确定性解析和已有候选。
- JSON 不符合 Schema：最多有限次修复请求；仍失败则标记 AI extraction failed，保留原始资料。
- 单个 Sheet 失败：隔离 Sheet，其他可独立处理部分继续；最终显示 partial。
- Token/上下文超限：缩小切片，不能丢掉 locator 或把整文件摘要冒充逐行证据。
- Provider 不可用：进入人工映射/规则导入模式。

## 9. 评估和版本

Skill、Prompt、模型、Schema、Mapping Profile 均需版本记录。建立脱敏标注集，按文件类型、厂商、H200 HGX/NVL、B200/B300、GB200/GB300、交换机厂商和异常类型评估。重点指标：字段 precision/recall、身份匹配 precision/recall、关系 precision/recall、人工修正率、错误自动接受率、单千行模型成本/延迟。

任何 Skill 版本升级先跑回归集；不能因模型升级静默改变生产解析行为。

## 10. Domain knowledge and provider dependency

- Knowledge source authority, curated source registry, Knowledge Pack revision and retrieval rules: `SKILL-KNOWLEDGE-SOURCES-AND-GOVERNANCE.md`.
- Provider/model configuration, Admin UI, AI Gateway, task routing, credentials, capability testing, fallback and budgets: `01-platform-foundation/AI-PROVIDER-AND-MODEL-ROUTING.md`.
- Skill invocation must record exact `knowledge_pack_revision`, `provider_id`, `model_id`, `task_profile`, `skill_version`, `prompt_version` and canonical schema version.
- The Skill cannot be considered integrated until Phase 1 AI Gateway and Phase 4 Skill invocation acceptance both pass.


## 11. Required evidence and provider gates

- Model output must echo only server-issued `project_evidence_ref` and `knowledge_evidence_ref` values included in its input context; backend resolves exact locators and rejects unknown/stale/cross-tenant refs.
- Project facts require project evidence refs. Vendor facts require approved Knowledge Pack evidence refs. Do not let the model create citations or source IDs.
- Every model task requires a healthy Phase 1 AI Gateway, tenant AI opt-in and a tested task-profile model.
- Profiles with `requires_knowledge_pack=true` additionally require an active Knowledge Pack. Profiles that only use canonical rules and project evidence may run without one.
- A missing Knowledge Pack is never silently replaced by pretrained model knowledge; vendor-specific tasks remain unresolved/manual.


Persisted result uses the top-level envelope in `schemas/extraction-candidate.schema.json`; EngineeringSkillRunner injects server-owned IDs/version metadata and validates the persisted envelope after model output validation.


## 11. Required evidence and provider gates

- Model output may echo only server-issued `project_evidence_ref` and `knowledge_evidence_ref` values included in its input context; the backend resolves exact locators and rejects unknown, stale or cross-tenant refs.
- Project facts require exact source locators. Vendor facts require approved Knowledge Pack evidence. Do not let the model create citations or source IDs.
- Every model task requires a healthy Phase 1 AIGateway, tenant AI opt-in and tested task-profile model. Profiles with requires_knowledge_pack=true additionally require an active Knowledge Pack; canonical/project-evidence-only profiles do not.
- A missing Knowledge Pack is not silently replaced by the model's pretrained knowledge; affected semantic tasks remain unresolved/manual.
