# 09. Full Rewrite、迁移与切换方案

## 1. 重写策略

本项目采用 Greenfield：Kickoff V2 使用新代码、新领域模型、新数据库 Migration 和新 UI。Codex 不读取、不 Review、不复制旧实现代码。旧 CSV、经用户确认的业务规则和可导出的历史数据只作为业务证据/可选迁移源。历史数据迁移是独立的数据工程任务，不是旧代码兼容工程。

## 2. P0 业务证据审计（Greenfield）

Codex 不读取、不 Review、不复制旧代码、旧 Go packages、旧数据库实现或旧 API Handler。

只检查：
- 用户提供的 Topology 文档、字段清单和真实脱敏工程文件。
- 已确认的 Kickoff/CMDB/Fabric 设计文档。
- 公开官方硬件/网络资料。
- 用户明确提供的历史数据导出（仅作为可选迁移数据，不作为代码结构依据）。

交付：
- `ENGINEERING-FIELD-MAPPING.md`
- `SCENARIO-CONSUMER-CONTRACTS.md`
- `OPEN-DECISIONS.md`

不得输出 `CURRENT-STATE.md` 或 `LEGACY-FIELD-MAPPING.csv`，除非用户提供了明确的历史数据导出且确实需要迁移。

## 3. 输入字段与历史数据分类

每个来源字段/可选历史导出字段必须标记：
- Keep：语义正确且归属正确。
- Refactor：迁移到规范实体/关系。
- Alias：短期 API 兼容投影。
- Derived：改为计算投影，不再存为用户事实。
- Deprecate：保留读取兼容窗口后移除。
- Unknown：证据不足，必须追查实际代码/数据。

用户提供的 CSV/Topology 文档是业务消费证据；通过目标 Canonical Model、页面消费需求和正式 API 契约确定映射。不得为了映射字段而检查旧代码。

## 4. 新旧并行

1. 在全新代码库建立 V2 Schema 和服务；旧系统仅在需要历史数据迁移时作为数据来源。
2. 迁移基础资产和关系，保留旧 ID 到新 UUID 的 mapping。
3. 对账资产数量、SN、型号、Rack Placement、Connection Endpoint、IP Assignment。
4. 如需迁移历史数据，对导出数据和 V2 记录做对账；不要求双读旧 API。
5. 对下游消费者做 contract test。
6. 选择非生产/演示项目验证端到端。
7. 新平台准备好后按项目/场景切换使用；旧系统保留只读/归档窗口，按数据保留策略处理。
8. 观察后再关闭旧写入路径。

禁止新旧两边同时无约束双写同一事实。若需双写，必须有唯一写主、事务/Outbox、差异对账和回滚策略。

## 5. 回滚

- 切换前数据库备份和恢复演练。
- V2 发布保留 immutable snapshot。
- 回滚时明确旧消费者读哪个 revision。
- 旧数据迁移不能覆盖原始证据。
- 回滚不应丢弃 V2 新增但旧模型无法表示的数据；需要保留 V2 存储并切回旧读路径。

## 6. 实施阶段与完成条件

### P0 — Business Evidence & Contract Freeze
交付：字段映射、场景消费者契约、目标模型差异、性能测量方案、ADR。Greenfield 不审查旧实现代码。

### P1 — Canonical Schema
交付：ER、字段字典、关系约束、JSON Schema、Migration plan、数据所有权矩阵。由用户确认后冻结。

### P2 — CMDB Domain
交付：Asset/Model/Hardware/Placement/Connectivity/IPAM 基础服务；Provenance、Revision、ChangeSet；批量读写和幂等。

### P3 — Ingestion
交付：Raw Staging、解析、标准化、Identity Resolver、Review、Bulk Commit、恢复机制。

### P4 — Scenario Workspaces + Skill
拓扑审核、IP 网络补录、装机模板继承；Agent Skill 与导入协议并行接入。

### P5 — Readiness & Release
场景规则、快照、版本失效、消费者回执、API contract。

### P6 — Cutover & Performance
端到端数据迁移、性能测试、安全检查、灰度切换、回滚演练。

## 7. 代码组织建议

采用 Master Specification 中冻结的 Go 模块化单体结构：
- `internal/domain/asset`
- `internal/domain/modelcatalog`
- `internal/domain/hardware`
- `internal/domain/facility`
- `internal/domain/connectivity`
- `internal/domain/network/ipam`
- `internal/domain/provisioning`
- `internal/ingestion`
- `internal/validation`
- `internal/governance`
- `internal/projection`
- `internal/integration`

不要为每个领域都拆微服务；不要为了目录看起来整齐进行大规模无收益移动。
