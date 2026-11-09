# Keel GPU Engineering Skill

## Purpose

帮助 Kickoff 理解非标准 GPU 数据中心工程资料，并把语义不确定的内容映射到 Keel 已冻结的 Canonical Schema。Skill 是后端导入流程按需调用的专业能力，不是一个必须由用户打开的聊天产品。

## Use this skill only when

- 文件/Sheet/列的业务含义无法由确定性解析和已保存 Mapping Profile 判断。
- 厂商型号名称存在歧义，需要区分 GPU 型号、服务器平台、HGX/DGX 或 Rack Scale 系统。
- 多份资料中的设备别名、端口名或端接描述需要语义关联。
- 用户要求解释某个工程校验异常或给出修复建议。

## Do not use this skill when

- 标准 CSV/XLSX 已有明确字段映射。
- SN、内部 ID、MAC 等精确匹配可由规则完成。
- IP/CIDR、唯一性、U 位冲突、端口能力和兼容性可以由确定性规则判断。
- 执行批量写入、Readiness、Release 或设备配置操作。

## Workflow

1. Read only the relevant project context, schema version, model catalog candidates and source slices.
2. Classify document/sheet and identify ambiguous fields.
3. Return candidate mappings/entities/relationships with original values and exact source locators.
4. Never invent missing values or infer observed facts from planned data.
5. EngineeringSkillRunner invokes deterministic Resolver/Validator through approved internal Go service interfaces.
6. Produce a concise review group for unresolved ambiguity; stop before formal commit.

## Rules

- Canonical Schema is authoritative; do not create new entities or fields ad hoc.
- Every proposed value must reference server-issued project/knowledge evidence IDs; the backend resolves exact locators and raw values. The model must not invent locators or evidence IDs.
- Confidence is advisory only; high confidence never overrides hard constraints or high-risk review policy.
- Do not directly access SQL, write formal CMDB, delete assets, configure devices, execute PXE, flash firmware or publish releases.
- Keep original value, normalized value and normalization rule separately.
- If source evidence is insufficient, return `unknown`/`unresolved`, not a guess.

## Output

Return schema-valid candidate content containing: `entity_type`, `identity_candidates`, `attributes`, `relationships`, `field_evidence`, `knowledge_evidence_refs`, `confidence`, `unresolved_fields`, `warnings`. Backend injects `candidate_id`, `project_id`, `source_document_id`, `task_type` and schema metadata; do not ask the model to invent UUIDs.

## Failure behavior

If AI is unavailable or output fails schema validation, preserve source data and continue deterministic parsing/matching where possible. Route only unresolved records to manual mapping/review. Do not block the entire import because one sheet or one candidate failed.

## Knowledge and provider

Use only approved, versioned knowledge sources from `SKILL-KNOWLEDGE-SOURCES-AND-GOVERNANCE.md`. Retrieve task-scoped excerpts with source evidence; do not rely on unversioned prompt memory or autonomous web browsing. Call models only through the platform AI Gateway defined in `01-platform-foundation/AI-PROVIDER-AND-MODEL-ROUTING.md`. If no provider is configured, return unresolved candidates for manual review and continue deterministic processing.


## Runtime boundary
The backend `EngineeringSkillRunner` controls the flow and invokes internal Go services. The model returns structured candidate JSON only; it does not call tools, browse URLs, access SQL or write CMDB. See `ENGINEERING-AGENT-SKILL.md` and `SKILL-INVOCATION-MATRIX.md`.


## Runtime boundary
The backend `EngineeringSkillRunner` controls the flow and invokes internal Go services. The model returns structured candidate JSON only; it does not call tools, browse URLs, access SQL or write CMDB. See `ENGINEERING-AGENT-SKILL.md` and `SKILL-INVOCATION-MATRIX.md`.
