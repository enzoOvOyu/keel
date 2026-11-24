# Cross-Module API Contract Governance

## 1. Single source
OpenAPI 3.1 is the single source of truth for HTTP APIs. Keep specs in `contracts/openapi/` grouped by domain or a single root spec with references. Generate/validate frontend types from these contracts.

## 2. Common context headers/fields
- `X-Request-ID` (or platform standard)
- authenticated session
- project scope from route/body/context, validated server-side
- deployment_id when operation is deployment-specific
- `If-Match`/revision token for concurrency-sensitive writes where appropriate
- `Idempotency-Key` for retryable create/bulk operations

Do not trust client-supplied project_id without authorization validation.

## 3. Shared response metadata
Where versioned snapshots are relevant:
- schema_version
- project_id
- deployment_id (optional)
- revision_id
- release_id (optional)
- generated_at
- partial/truncated flags where relevant

## 4. API compatibility
- Stable operationId and error codes.
- No module-specific pagination conventions.
- No silent enum semantic changes.
- Breaking changes require API version change or documented compatibility period.
- Consumers must ignore unknown additive fields but reject unsupported schema major versions.
- Contract tests validate producer and consumer.

## 5. Ownership
- Auth/IAM owns session and permission decisions.
- Project owns project membership/context.
- CMDB owns asset/hardware/physical connectivity facts.
- Kickoff owns import/review/release records.
- Topology owns query response projections, not asset facts.
- Future Fabric/Provision/Auto Jobs own their respective business intents/execution.


## 6. Required repository artifacts

- `contracts/openapi/openapi.yaml` (or a modular OpenAPI root with `$ref`) is the authoritative API contract.
- `contracts/schemas/` contains reusable JSON Schema definitions for domain payloads and import/release artifacts.
- `packages/api-client/` is generated from OpenAPI; do not hand-maintain duplicate DTO types.
- Each implemented module contributes its paths/schemas and examples before its handler/UI is considered complete.
- CI must run OpenAPI lint, schema validation and generated-client drift check.
- API descriptions and operation summaries should be bilingual (zh-CN / en-US) for human-facing contracts; property names and enum wire values remain stable English.


## 7. Multi-tenant and observation metadata
All tenant-scoped APIs resolve tenant from authenticated context and validate project/deployment membership. Do not rely on caller-provided tenant_id as authorization proof.

For observed facts written by Fabric/Provision, include:
- `source_system`
- `collector_id`
- `collector_version`
- `observed_at`
- `source_revision_id`
- `evidence_ref`
- `fact_state=observed` or `verified`
- `tenant_id/project_id/deployment_id` as applicable

For CMDB enrichment, use append/versioned observation or explicit fact revision. Do not overwrite planned/expected facts.


## 8. Greenfield API version freeze
All module examples use `/api/v1`. Legacy source documents mentioning `/api/v2` are not authoritative for this new codebase. OpenAPI 3.1 root specs must define the shared server path and module tags consistently.


## 9. Required machine-readable contract artifacts
Markdown API descriptions are design references, not the executable contract. Before implementing an endpoint, create/update the corresponding OpenAPI 3.1 YAML under `contracts/openapi/`:
- `platform.yaml` (auth, tenant, admin, audit, logs, settings, storage)
- `project.yaml`
- `cmdb.yaml` (includes IPAM)
- `kickoff.yaml`
- `topology.yaml`
- later `fabric.yaml` and `provision.yaml`

Use shared components for auth, tenant/project/deployment context, pagination, error envelope, revision/ETag and provenance. Run lint and frontend type generation in CI. Do not hand-maintain a second frontend API type model.


## 10. Canonical ID and DTO mapping
- `ci_id` is the universal CMDB CI primary key.
- `asset_id` is the Asset-class alias of the same UUID, not a second identity.
- `component_id`, `interface_id`, `port_id` are typed API aliases of their CI UUIDs.
- `external_ref_id` is a separate mapping-record ID; provider identifiers are never primary keys.
- API DTOs must use the typed alias appropriate to the endpoint while preserving the same underlying UUID.


## 11. Canonical pagination contract
All collection endpoints use cursor pagination:
- request: `cursor?`, `limit` (default 50, maximum 200), `sort?`, `order?`, filters.
- response: `items`, `next_cursor`, `has_more`.
- `total` is optional and returned only when explicitly requested and affordable.
Do not mix `page/page_size` with cursor pagination in new APIs.

## 12. Cross-module Release Envelope and Consumer Receipt

Every cross-module handoff that must be reproducible uses an immutable Release:
- release_id, release_type, schema_version;
- tenant_id, project_id, deployment_id;
- source_module, source_object_id;
- source_revision_ids[];
- cmdb_revision_id;
- snapshot_hash;
- created_at, created_by;
- provenance_refs[];
- readiness_summary.

Consumer receipt:
- consumer_module;
- release_id;
- consumed_revision;
- consumed_at;
- consumption_status (`accepted`, `rejected`, `stale`, `partially_accepted`);
- rejection_reasons[].

Do not let Fabric/Provision/Topology silently consume `latest` during a long-running operation. A plan/change/execution records the exact Release ID it used. Upstream changes create a stale-input finding and require an explicit rebase or new plan.

## 13. CMDB cross-consumer contract acceptance

CMDB's contract gate is a shared fact lifecycle for Topology/Fabric/Provision, not page endpoint coverage. Use the single editable CMDB fact body at repository `contracts/openapi/cmdb-facts.yaml`, referenced by domain entry `contracts/openapi/cmdb.yaml` and platform entry `contracts/openapi/openapi.yaml`. The former design-package path is a compatibility link only; never maintain a second body. CI must lint the root AND execute Go/TypeScript generation, compile generated code, check drift and validate typed positive/negative payload fixtures. The Go CMDB HTTP client is generated with oapi-codegen; TypeScript uses root-generated types with existing openapi-fetch.

CMDB-owned fact projections reuse the same typed record schemas. Kickoff owns Release/ConsumerReceipt; CMDB owns the revision manifest and enforces exact authorized Release/revision bindings via published service/query contracts. Shared release payload shape is `contracts/schemas/cmdb-consumer-release.schema.json`; it does not implement Kickoff endpoints. Retained immutable revisions cannot silently resolve to latest. Consumer field mappings and source authority rules are part of this gate, even when syntactically valid OpenAPI can generate code.

Each active module owns its OpenAPI `info.version`. Generation synchronizes the two CMDB compatibility entries and the current contract version index from those sources. The existing generated-artifact check verifies the module references in the platform aggregate and the resulting bundle versions. Dated implementation records describe their original release baselines. [Current module versions](../README.md#1-正式-http-契约)


## 14. 交付阶段状态与消费基线（2026-11-16，已批准）

本节落实用户批准的交付收敛规则，适用于 Kickoff → CMDB → Topology / Fabric / Provision。
它约束现有字段和消费者，不新增状态、资产库或审批产品；各 HTTP 字段仍以对应 OpenAPI 为准。

### 14.1 状态归属：不能组合成资产总通行证

| 维度 / 现有字段 | 必要含义及所有者 | 交付阶段如何使用 |
| --- | --- | --- |
| `lifecycle_state` | CMDB 的资产业务生命周期 | 保留既有十个枚举和历史，不要求按采购→到货→库存→投产逐级推进。交付消费者不得隐含筛选 `installed/commissioned/operational` 才读取规划。后续维护、移动、退役、替换由授权运维命令处理，不在本轮建设运维流程。 |
| `fact_state=planned` | 已确认入库的项目规划 | 可立即用于 Topology Planning 及 Fabric / Provision 的规划输入；正式实施仍引用对应已发布输入 Release。不是尚未入库的 AI 候选。 |
| `fact_state=expected` | 锁定 Model Revision 的预期模板 | 辅助补齐和对比，不是下一道审批；不转换成实际组件、端口、连接，不覆盖实例确认值。 |
| `fact_state=observed` | 有来源和时间的实际采集/现场事实 | Fabric、Provision 等按原 Authority 写入；与规划分别保留。任务成功、接口 up 不自动产生已核验事实。 |
| `fact_state=verified` | 对特定事实的授权核验结论 | 保留原核验权限和证据要求；不是每条数据、每个消费者的必经门槛。不得以自报 JSON 值、端接完整或型号匹配代替核验。 |
| `identity_status` / 身份冲突 | CMDB 身份调和结果 | 仅真正矛盾的对象/绑定需处理；缺 SN/MAC、未发现硬件不阻断稳定 CI 的规划入库/读取。 |
| `verification_state` | 对特定记录的核验结果 | `unverified` 表示无核验结论，既不表示端接错误，也不要求用户二次批准才能画图。`rejected` 必须有真实拒绝结论，不由缺资料推导。 |
| 型号 candidate/review/published/deprecated | CMDB 型号治理 | 新绑定按原发布规则；已有锁定配置因后来 deprecated 不得失去历史可读性。型号缺项只影响需要该规格的操作。 |
| Job queued/running/succeeded/failed 等 | Kickoff / Fabric / Provision / Flows 各任务 | 只描述执行进度。任务成功不等于物理核验、业务验收或资产已投产。 |
| READY / NEEDS_INPUT / BLOCKED / STALE | Kickoff / 对应消费者的准备度 | 针对具体输入版本、对象和操作计算；不得回写成每条 CMDB 资产的另一个总状态。 |
| partial / truncated / unsupported / unavailable | 当前查询结果/能力覆盖 | 描述响应，不改变资产事实；不足不伪装零，不阻断不受影响的事实展示。 |
| up/down、运行分配状态 | 原实际数据生产者 | 无采集时保留未知；不是规划准入条件。 |
| IPAM planned/reserved/assigned/released | CMDB IPAM | 保留地址域、占用、防重复、幂等和恢复语义，不合并为通用资产状态。 |
| VALUE/UNKNOWN/NOT_OBSERVED/EXPLICIT_CLEAR/SOURCE_UNAVAILABLE | CMDB 观测协议 | 保留，以免失败采集删除已有事实；无需用户逐条填写这些内部状态。 |

四种 `fact_state` **不是** `planned → expected → observed → verified` 的顺序状态机。

### 14.2 交付消费者的固定输入与操作边界

| 消费者 / 操作 | 可消费内容 | 不能额外要求 |
| --- | --- | --- |
| Topology Planning（五工作区） | 授权项目固定 Revision 的已确认规划、稳定对象、规划位置/端接；型号预期独立展示。准备态不强制 Release；正式发布时绑定真实 Release。 | 实装/上线、接口 up、全局 verified、所有型号/几何齐备、Fabric/Provision 先完成。 |
| Fabric 工作区/设计 | 已发布 Network Input Release + 精确 CMDB Revision；设备/端点/规划连接及当前网络范围所需 IPAM 版本。缺省 Fabric intent 在 Fabric 内编制。 | 全项目实际发现完成，或先有 BGP/QoS/EVPN 配置才允许建立工作区。 |
| Fabric 配置构建/执行 | 上述输入 + Fabric 自己的 Intent、设备能力、审批和相关预检 | 不相关设备/字段的缺项；不能把 Flow 成功当网络验收。 |
| Provision 规划/实施 | 对应正式输入 Release + 精确 CMDB Revision；稳定目标、型号预期、装机目标引用；实际执行再检查相关 BMC/硬件/镜像/能力。 | 将全部资产生命周期统一推进为 installed/operational；未知 GPU/接口先造假实例。 |
| 后续 Topology 网络实施/实装视角 | 原规划基线作为明确标识的参考 + 对应合格生产者、固定版本的实际富化 | 将原规划对象整体替换成 observed、丢弃规划位置、用上周期冒充当前已实施。生产者未交付则该周期 unavailable。 |

服务端负责项目授权、固定版本、稳定身份和正式事实完整性；消费者负责自己的具体业务可执行性。
不得要求前端或 Fabric / Provision 拼接几十种内部状态才能读取 CMDB。既有 IP 唯一性、端接真实冲突、权限和版本矛盾约束继续保留；阻塞定位到对应对象和操作，除非矛盾本身影响整个输入基线。

### 14.3 身份引用不等于事实升级

同一固定 Revision 内，规划 Connection 可引用已登记的 planned / observed / verified Port CI。
端口的来源层必须原样返回，连接仍是 planned；不能因为端口已发现而隐藏规划连接，也不能据此宣称已实装。
同一端口在快照捕获多层记录时，优先请求层，仅选一个确定版本；否则选已核验/已观测记录，防止 JOIN 放大连接数。
Expected Port/Component 是模板对象，不能充当实物 CI；Logical Membership 的来源层仍独立，不能从物理 Cable 推导 VLAN/VRF。

实际视角与规划参照必须分开查询/标识并各自锁定版本；不得使用无标识的 `planned OR observed OR verified` 合集画成“实际”。
当前 Topology HTTP 仍仅开放 Planning；未来生产者交付时落实该参考/实际组合，不通过放开当前 stage 校验假装完成。

### 14.4 版本、变化与运维

- Asset `revision` 是该对象版本；CMDB Revision 是不可变工程事实快照；Model Revision 是精确型号配置；Release 是模块已发布输入基线，四者不互相替代。
- 后续资产修改、新 CMDB Revision 或型号发布不会使旧快照自动失效；旧 Release/快照仍按原版本可复现。消费者只将实际依赖已变化的工件标记 STALE，不全项目一刀切。
- 交付允许纠错、身份关联、实际发现富化、经确认的规划调整，仍通过原领域服务和版本历史，不直接改旧快照。
- 同一设备改名/移动保留 CI；更换物理服务器使用新身份并保留替换历史；更换 GPU/NIC 等结束旧安装关系、关联新组件，不能改旧 SN 假装还是同一组件。
- 运维退役/替换不物理删除交付历史；采集失败、来源失联、NOT_OBSERVED 都不是删除或退役命令。

### 14.5 当前实现验收边界

本次冻结的是交付消费语义及现有 Planning 实现的兼容修复；不宣称 Fabric/Provision 生产者、Acceptance 或运维工作流已实现。
验收应证明：稳定规划无实装/核验门槛；跨层端口身份不丢规划端接且不改变事实层；成员/聚合口径一致；旧 Revision 在后来变更后仍可读；实际证据不足不伪造完成。


### 14.6 项目内设备交付进度（用户确认，2026-11-16）

交付阶段面向用户的主状态是**当前项目/实施范围内的设备交付进度**，不是资产的采购/运维生命周期，也不是根资产记录的事实类型。以下为批准的业务展示语义；本次只固化规则，尚未创建Fabric运行时状态字段/API或修改已交付页面。

| 用户可见进度 | 自动触发依据 | 边界 |
| --- | --- | --- |
| 规划中 | 已确认入库，尚未由Fabric正式识别并接入当前实施范围 | 仍可用于规划、Blueprint设计，不要求实物已上线 |
| 网络实施中 | Fabric接入流程成功发现设备、确定关联当前项目的原稳定CI，并记录正式接入结果 | 无歧义匹配自动处理；扫描到未纳入范围的设备、无法确定的候选或只发现一个名字不触发。不是再加一次人工确认 |
| 网络实施完成 | Fabric按该设备/实施范围既定目标完成实际实施及必要网络核查，并形成可追溯的完成记录 | 单次Flow SUCCESS、接口up、某条verified事实不能代替完成结论；不代表Provision完成或项目最终Acceptance通过 |

- 进度由Fabric领域记录权威驱动，目标关联使用project_id、稳定asset/CI ID及实际实施范围。失败/暂停/重试详情沿原任务/执行状态表达，不再增加一套设备总状态；失败不会把设备退回规划、删除采集结果或直接标为退役。
- CMDB资产清单/360与工程驾驶舱统一消费该项目进度摘要。Fabric通过其受控领域集成向CMDB读侧提供权威进度引用，投影可重建；CMDB业务页面仍经CMDB API读取，不让前端自行拼多个任务/观测推断状态。该投影尚待Fabric首个闭环实现，不把文档记录说成已交付。
- 不新增当前CMDB Asset的通用delivery_status写入命令，不复用或强改ci.lifecycle_state、asset.fact_state，不建立第二套资产库。未来正式Fabric API/事件随其真实消费者实现，继续使用本节语义，不先创建无实现接口。
- 一个设备显示“网络实施中”时，规划连接、型号Expected与实际Port/Interface观测可以并存，分别保留来源、时间和版本。已发现接口不要求把整台资产或每个相关对象改为observed；SN/NOS/接口up不表示整机已核验或运行投产。
- 只推进已接入的目标设备，不能因发现一台交换机就将全项目、全部服务器、机柜或线缆一起标记实施中。项目进度汇总必须基于明确目标范围；不能用当前页数量或无关资产做分母。
- 网络实施完成后，CMDB生成包含本次正式实际事实的新工程Revision；Fabric交付记录引用它。原Planning Release/Revision继续可读；Topology Network Implementation消费对应合格交付和实际富化，同时明确保留规划参照，不伪造实际周期已开放。
