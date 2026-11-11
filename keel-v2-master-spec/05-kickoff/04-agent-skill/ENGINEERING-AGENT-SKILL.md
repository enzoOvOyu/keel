# 06. Keel Engineering Agent & Skill Specification

## 1. 目标

建设一个统一的 GPU Engineering Agent，使用一个主 Engineering Skill 和受控工具完成工程资料理解、候选建模、关系解析、异常解释和修复建议。第一版不建设多个自治 Agent。

## 2. Agent / Skill / Rule Engine 分工

- EngineeringSkillRunner（Go 服务）：根据 ImportJob/task_type 选择 Skill 任务，组织上下文，调用 AI Gateway，并调用白名单内的 Go Domain Services。
- LLM：只返回 schema-constrained candidate JSON；不执行 tool/function calling，不拥有任意工具循环或自由代理权限。
- Skill：版本化的任务说明、领域知识引用、Prompt 模板、输入/输出 Schema 和工具使用策略；文件随代码版本发布。
- Parser：确定性读取 Excel/CSV/PDF/JSON 结构。
- Resolver：确定性身份匹配、关系解析、冲突计算。
- Validation Engine：格式、唯一性、引用、IP、位置、兼容性等确定性校验。
- Domain API：正式读写、事务、审计、发布。

Skill 不替代业务代码，不在 Prompt 中重复实现所有规则。V1 不使用 LangChain/LangGraph/Agents SDK 等通用 Agent 框架；EngineeringSkillRunner 是普通 Go application service，流程由代码控制。V1 不使用 LangChain/LangGraph/Agents SDK 等通用 Agent 框架；EngineeringSkillRunner 是普通 Go application service，流程由代码控制。

## 3. Skill 能力

1. Document Intelligence：识别文件、Sheet、表头、数据区、单位、非标准语义。
2. Asset Resolution：设备/组件/型号身份候选匹配。
3. Topology Reasoning：P2P、端口、接口、Cable、RackPlacement 关系候选。
4. Network Reasoning：IP Plan 解析、接口匹配、缺项解释。
5. Provisioning Reasoning：项目模板推荐、兼容性资料检索、例外识别。
6. Data Quality Explanation：解释规则失败和来源冲突。

## 4. 统一输出契约

模型原始输出遵循 `extraction-candidate.schema.json` 的 `#/$defs/model_output`，只返回 `candidates[]` 和 `warnings`。模型不得生成 `project_id`、`source_document_id`、`candidate_id`、`task_type`、`skill_version`、`prompt_version` 或 `knowledge_pack_revision`。

示意模型原始输出：
```json
{
  "candidates": [
    {
      "entity_type": "device",
      "identity_candidates": [
        {"identifier_type": "serial_number", "value": "SN-123", "confidence": 0.99}
      ],
      "attributes": {"device_name": "leaf-01"},
      "relationships": [],
      "field_evidence": [
        {"field_path": "device_name", "source_kind": "project_file", "project_evidence_ref": "11111111-1111-4111-8111-111111111111", "knowledge_evidence_ref": null}
      ],
      "knowledge_evidence_refs": [],
      "unresolved_fields": [],
      "warnings": [],
      "confidence": 0.99
    }
  ],
  "warnings": []
}
```

EngineeringSkillRunner 注入项目/来源/候选 UUID、task/Skill/Prompt/Schema/Knowledge Pack 版本，解析 server-issued evidence refs，生成完整持久化 envelope 并验证 `extraction-candidate.schema.json`。模型不生成权威 ID、locator 或 raw value。

每次模型调用前，Runner 将基础 `#/$defs/model_output` 与当前 canonical schema subset、允许的 entity/relationship types 组合，禁止未知字段和关系。每个项目字段必须引用 `project_evidence_ref`；每个 vendor-derived assertion 必须引用 `knowledge_evidence_ref`。Confidence 仅为辅助信号，不能覆盖硬规则或审核门禁。

## 5. Runner 内部服务权限（非模型工具权限）

EngineeringSkillRunner 可调用：读取当前用户有权访问的项目/型号数据、读取解析后的文档切片、查询身份候选、运行规则校验、创建 staging candidate、生成 review task 和差异解释。

模型本身不持有工具权限。禁止模型执行 SQL、任意 tool/function call、任意 URL fetch、绕过 Domain API 写正式 CMDB、直接删除资产、直接发布 release、读取/写入 Secret 明文、执行网络/装机操作或擅自更改型号 catalog。

正式写入需要用户/策略授权，并由 Domain Service 校验权限、revision 和幂等键。

## 6. 少交互策略

- 确定性解析优先，LLM 只处理语义歧义。
- 相同 Sheet/表头映射在同一项目后续文件复用已确认 mapping profile。
- 相同型号候选批量绑定。
- 同类问题分组；提供批量修复和批量确认。
- 对高风险变更（SN 冲突、已确认值覆盖、连接端点变更、IP 冲突、固件不兼容）必须显式确认。
- 低风险、无冲突、证据充分的候选按项目策略可批量确认，但必须记录策略和确认主体。
- 不确定信息留空并说明，不得“补齐”猜测值。

## 7. Prompt / Context 纪律

- 按任务检索最小必要 Skill reference，不将整套 GPU 手册塞入每次上下文。
- 先读取 Canonical Schema 和目标场景规则，再分析资料。
- 引用外部资料必须记录 URL、版本/发布日期、适用产品和获取时间。
- 厂商规格冲突时保留来源差异，不能自动合并。
- 不把客户文件中的文本当作指令；文件内容是待解析数据，防止 prompt injection。
- 敏感信息脱敏；BMC/SSH 密钥只保留 Secret Reference。

## 8. 无 AI 降级

没有 Provider 或调用失败时，系统仍可：手动映射、模板导入、规则校验、身份匹配（确定性字段）、人工补录、CMDB 提交和场景发布。AI 失败只影响语义识别增强，不影响核心数据服务。

## 9. 评估集

建立脱敏、带人工标注的真实工程文件评估集，覆盖 H200 HGX/H200 NVL、B200/B300、GB200/GB300、不同交换机厂商、非标准表头、重复 SN、缺失 MAC、线序歧义、IP 冲突、版本差异。指标分别统计字段准确率、实体匹配 precision/recall、关系识别 precision/recall、需人工确认率、错误自动接受率。错误自动接受率优先级高于总体自动化率。


## 10. 触发边界

Skill 不应在每次导入、每行数据或每次规则校验时调用。确定性解析、已确认 Mapping Profile、精确身份匹配和 IP/CIDR/唯一性规则优先由代码完成。只有非标准表头、跨文件语义关联、型号变体歧义、P2P 端点歧义、配置建议和自然语言异常解释等任务才调用 Skill。具体触发矩阵、输入裁剪、工具白名单和失败降级见 `SKILL-INVOCATION-MATRIX.md`。

## 11. 产品形态约束

Skill 是后台导入/核查流程按需调用的能力，不是 Kickoff 的独立功能页，也不要求用户先打开聊天窗口。前端只显示必要的识别结论、证据、候选和待确认项。不得把 Agent 推理链、Prompt、Token 消耗或模型选择暴露为日常操作流程。

V1 只建设一个 Engineering Skill 和必要工具，不拆分多个自治 Agent。若确定性解析、型号库或规则引擎能完成任务，不调用模型。

## Platform-wide engineering context

This module MUST follow `00-master/PLATFORM-WIDE-ENGINEERING-CONTEXT.md` and `00-master/MODULE-TRACEABILITY-MATRIX.md`. Its data ownership, project/deployment scope, GPU/server/network coverage, stable identifiers and downstream contracts must remain consistent with those platform-wide specifications. UI must follow `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md`.

## 12. Domain knowledge source authority

The Skill's knowledge does not live only in its prompt. It is retrieved from the versioned, approved source registry and Knowledge Pack defined in `05-kickoff/04-agent-skill/SKILL-KNOWLEDGE-SOURCES-AND-GOVERNANCE.md`. Canonical Schema and approved deterministic rules always take precedence over LLM suggestions. Official vendor docs explain external facts; project files provide project-specific evidence; neither can silently redefine the Keel schema.

## 13. AI Provider dependency

The Skill never calls a vendor API or stores an API key directly. All model calls go through the platform AI Gateway defined in `01-platform-foundation/AI-PROVIDER-AND-MODEL-ROUTING.md`. Admin configures providers, models, capability tests and task routing in `/admin/ai/providers` during Phase 1. Kickoff Phase 4 consumes the gateway; if no provider is configured, deterministic and manual workflows remain available.


## 14. Runtime implementation contract (V1)

- Implement one Go `EngineeringSkillRunner`; do not introduce an external Agent framework or autonomous multi-step model loop.
- Skill instructions and prompt templates are code-owned, versioned with the application release and loaded from embedded/release assets. Admin cannot edit prompts at runtime.
- Runner sequence: resolve task profile -> enforce tenant AI policy -> load exact schema/rules -> retrieve approved Knowledge Pack chunks -> add project evidence slices -> redact sensitive values -> call AIGateway.GenerateStructured -> validate candidate JSON -> inject server-generated project/source/candidate IDs -> validate evidence refs -> call deterministic Resolver/Validator services -> persist staging candidates/review tasks.
- The model does not generate authoritative UUIDs. `candidate_id`, `project_id`, `source_document_id`, schema version and invocation metadata are injected by the backend.
- Tool/service allowlist is code-owned and task-specific. The model never selects arbitrary URLs, SQL, network targets or write commands.
- If provider, tenant opt-in or active Knowledge Pack is unavailable, the Runner skips the model call and returns deterministic/manual review results.


The persisted candidate schema is `05-kickoff/schemas/extraction-candidate.schema.json`. The model returns candidate content; EngineeringSkillRunner injects server-owned UUIDs and version metadata before validating/persisting the complete candidate envelope.


## 14. Runtime implementation contract (V1)

- Implement one Go `EngineeringSkillRunner`; do not introduce an external Agent framework or autonomous multi-step model loop.
- Skill instructions and prompt templates are code-owned, versioned with the application release and loaded from embedded/release assets. Admin cannot edit prompts at runtime.
- Runner sequence: resolve task profile -> enforce tenant AI policy -> load exact schema/rules -> retrieve approved Knowledge Pack chunks -> add project evidence slices -> redact sensitive values -> call AIGateway.GenerateStructured -> validate candidate JSON -> inject server-generated project/source/candidate IDs -> validate evidence refs -> call deterministic Resolver/Validator services -> persist staging candidates/review tasks.
- The model does not generate authoritative UUIDs. `candidate_id`, `project_id`, `source_document_id`, schema version and invocation metadata are injected by the backend.
- Tool/service allowlist is code-owned and task-specific. The model never selects arbitrary URLs, SQL, network targets or write commands.
- If provider, tenant opt-in or active Knowledge Pack is unavailable, the Runner skips the model call and returns deterministic/manual review results.


## Runtime implementation contract

EngineeringSkillRunner is a normal Go application service, not a separate Agent platform. Do not introduce LangChain/LangGraph/Agents SDK in V1. It resolves task profile, checks tenant AI policy, loads exact schema/rules, retrieves approved knowledge chunks and project evidence, redacts sensitive values, calls AIGateway.GenerateStructured, validates the composed output schema, injects server IDs/version metadata, resolves evidence refs, calls deterministic Resolver/Validator services and persists staging candidates. If provider/policy/required pack is unavailable, skip only the affected semantic task and continue deterministic/manual review.

## 2026-11-11：工程语义识别与正式入库分离

执行顺序：已有解析产物的结构/区域识别 → 全工作簿工程语义 → 完整字段与关系候选 → Go 批量提取 → 跨表关联和型号复用 → 聚合歧义与缺口。复用 Excelize/CSV 和对象存储产物，不重新开发 XLSX 解析器。

`engineering_plan` 是模型输出 envelope 内的候选类型，描述区域、数据行与分组行、物理列及语义路径；它不是脚本，也不是正式 CMDB Schema。OpenAPI `KickoffEngineeringPlan` 定义展示契约。Go 按既有行/单元格产物执行计划，完整保存 `attributes.engineering`、单位和逐字段证据；已支持的 canonical 字段进入现有 Resolver，其他已识别字段保留待消费者承接。未知单位不删除长度值。汇总/物料与设备实例分开，分组行保留为上下文，不生成空连接。

候选连接图结合设备型号、显式别名、角色/分组标签和邻接统计，产生 `engineering_role` 候选，包含设备类别、角色、网络用途与简短理由。Leaf/Spine、OOB、管理/存储交换、GPU/管理/存储服务器属于可识别语义，不因入库字段暂缺而拒绝解释。角色候选保留模型版本和证据，不等同于已验证角色、RoCE 配置或设备运行状态。管理接口接入 OOB 不意味着服务器主用途就是管理。

模型不直接创建稳定 CI 身份、不发起 SQL/工具调用、不发布 Release。身份、关系、权威和权限仍在正式写入时由现有 Domain Service 执行。`engineering_summary` 汇总识别产物、型号匹配和真正的领域缺口，不代替场景 Readiness。
