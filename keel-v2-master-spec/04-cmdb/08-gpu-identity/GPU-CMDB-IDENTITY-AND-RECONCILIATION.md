# GPU CMDB — Identity & Reconciliation

**CMDB V2 architecture extension｜P0 priority｜Not a monitoring implementation**

## 1. Design decision

Use one immutable internal `ci_id` for every durable or explicitly managed Configuration Item (CI). Keep `asset_id` as the existing public/domain identifier for physical top-level assets during migration; new component-level and resource-level CIs also receive `ci_id`. Do not make any external identifier the CMDB primary key.

The CMDB is an identity translation and reconciliation layer. It does not force Redfish, DCGM, Kubernetes, scheduler, Fabric and Monitor to share a primary key.

## 2. CI classes

### Durable physical/engineering CIs
- Site, Room, Rack.
- Server, Switch, Router, Storage Appliance, Rack Scale System, Tray, PDU/UPS.
- Physical GPU, CPU, DIMM, NIC/HCA, DPU, NVSwitch, transceiver, drive, PSU when independently identifiable/maintainable.
- Interface, Port, Slot, Cable and other independently referenced engineering objects.

### Dynamic resource CIs
- GPU Instance (GI).
- Compute Instance (CI).
- vGPU / allocatable virtual device where the provider exposes a meaningful resource identity.

Dynamic resource CIs are not permanent physical assets. They have a parent physical GPU, a configuration generation and a bounded lifetime. Recreating a MIG layout closes the old resource instances and creates new instances; it does not rewrite the historical children in place.

### External runtime entities
Kubernetes Node, ResourceSlice, ResourceClaim, Pod, Job, tenant workload and scheduler allocation are normally external entities, not CMDB-owned physical CIs. Store scoped external references and time-bounded runtime bindings as integration projections. Do not copy the full Kubernetes object model or make CMDB the scheduler control plane.

## 3. External identity model

Use an `external_ref` mapping with at least:
- `external_ref_id`
- `ci_id`
- `provider` (nvidia_dcgm, nvml, redfish, kubernetes, slurm, fabric_adapter, provision_adapter, procurement, manual, etc.)
- `provider_instance` (DCGM host engine, cluster UID, Redfish service, scheduler cluster, etc.)
- `entity_family`
- `identifier_type`
- `identifier_value`
- `scope_ci_id` / `scope_external_ref` where the identifier is only meaningful under a parent
- `generation` / `epoch` where the provider ID can be reused
- `valid_from`, `valid_to`
- `first_seen_at`, `last_seen_at`
- `source_revision`, `evidence_ref`
- `verification_state`, `match_method`

Uniqueness is scoped, not global. A provider numeric ID is never globally unique by itself.

## 4. GPU identity policy

| Identifier | Meaning | CMDB treatment |
|---|---|---|
| `ci_id` | Keel permanent identity | Primary internal identity |
| GPU UUID | NVIDIA physical GPU identity | Preferred external reference for physical GPU correlation |
| Board Serial | Hardware serial when available | Secondary physical identity evidence |
| PCI BDF | Current host PCI location | Scoped to Host CI and observation/boot context; topology locator, not global identity |
| DCGM GPU numeric ID | DCGM host-engine runtime ID | Ephemeral alias scoped to host engine instance/generation and entity family |
| NVML index | Runtime enumeration index | Ephemeral observation only |
| MIG UUID | Current MIG resource identity where exposed | Scoped external reference to a dynamic resource CI; not physical GPU identity |
| GI/CI numeric IDs | MIG hierarchy positions | Must include entity family, parent GPU, and configuration generation |
| IB GUID / Port GUID | InfiniBand adapter/port identity | Typed external reference to HCA/port CI |
| MAC | Interface identity/evidence | Interface-level alias, not server or GPU identity |
| K8s Node UID | Kubernetes Node object identity | External reference mapped to Host CI; never equated to hardware identity |
| ResourceSlice / Device / Claim | DRA resource representation/allocation | Scoped runtime references; scheduler remains authoritative |

NVIDIA DCGM explicitly distinguishes entity family and numeric ID; its runtime IDs are scoped to a host engine and should be rediscovered after engine restart. DCGM documentation also states that GPU UUID is the durable cross-system correlation value and that MIG GI/CI IDs require their entity family and parent placement. See `07-reference-and-migration/GPU-CMDB-SOURCE-NOTES.md`.

### 4.1 MIG identity

Represent:
`Physical GPU CI -> GPU Instance CI -> Compute Instance CI`

For each dynamic instance keep:
- parent physical GPU `ci_id`;
- entity family (`instance` or `compute_instance`);
- GI/CI numeric IDs;
- MIG UUID if exposed;
- profile and slice attributes;
- `mig_config_generation`;
- observed time and source;
- valid time.

On MIG reconfiguration:
1. ingest a new hierarchy snapshot/event;
2. compare parent + family + IDs + profile + generation;
3. close removed instances (`valid_to`);
4. create newly observed instances with new `ci_id`;
5. update current hierarchy projection;
6. preserve historical allocation bindings to old instances.

Do not treat `GI=0` or `CI=0` as globally unique or durable.

### 4.2 PCI identity

Use `(host_ci_id, pci_domain:bus:device.function, observed_generation)` as the scoped locator. PCI BDF can change after firmware, BIOS, slot, enumeration or host changes. Keep it as a topology location and matching signal, not the GPU's permanent identity.

### 4.3 DCGM identity

Use `(dcgm_host_engine_instance, engine_generation, entity_family, numeric_entity_id)` as the runtime reference. Do not persist `gpu_id=0` as a physical GPU identity.

## 5. Identity Resolution Engine (IRE)

Implement a small deterministic reconciliation service, not a generic CMDB mega-framework.

### Match outcomes
- `MATCHED`: one unambiguous CI.
- `CANDIDATE`: one or more possible CIs; requires confirmation based on policy.
- `CONFLICT`: identifiers map to incompatible CIs or authoritative values disagree.
- `NEW_PLANNED`: no physical identity yet; create or retain a planned CI.
- `UNRESOLVED`: insufficient evidence.

### Match policy
Rules are per CI type and identifier type:
- Physical GPU: GPU UUID first; serial/part + host/slot context as secondary evidence; PCI BDF only scoped to host and time.
- Server: manufacturer-scoped serial / service tag / Redfish identity, with project planning key for pre-arrival.
- Switch: serial + manufacturer/model + management identity evidence.
- MIG: parent GPU + entity family + GI/CI + generation; MIG UUID as provider reference.
- Interface: hardware owner + interface/port identity + MAC/port evidence; MAC changes must not silently create a new physical device.
- Kubernetes Node: cluster UID + Node UID; then explicit mapping to Host CI.

Fuzzy hostname/model matching may propose candidates but never auto-merge.

### Identity conflict policy
- Preserve every source candidate.
- Never auto-merge two already verified physical CIs solely because a new source reports a shared serial/UUID incorrectly.
- Human merge/split requires permission, reason, evidence and audit.
- A manually locked field cannot be overwritten by discovery.
- Source disappearance is not a deletion event.
- A missing field is not an explicit clear.
- Explicit clear is a distinct operation with actor/source/reason.
- `observed_at` and `recorded_at` are separate.
- Identity resolution must be idempotent.

## 6. Attribute-level authority and freshness

Do not rank sources globally. Authority is per field or field group.

For each canonical field policy define:
- `authoritative_sources[]`
- `allowed_observation_sources[]`
- `auto_accept_policy`
- `manual_lock_allowed`
- `freshness_ttl`
- `conflict_policy`
- `clear_policy`
- `required_evidence`

Authority and freshness are separate:
- Authority answers “which source is entitled to set this field?”
- Freshness answers “is this source's value still current enough?”
A newer low-authority observation must not automatically override an older authoritative value.

All source candidates are retained. Current canonical value is a resolved projection with `winning_observation_id` and resolution reason.

## 7. Field value semantics

Distinguish:
- `VALUE`: source provided a value.
- `UNKNOWN`: source explicitly cannot determine it.
- `NOT_OBSERVED`: source did not report it in this collection.
- `EXPLICIT_CLEAR`: authorized source intentionally cleared the value.
- `SOURCE_UNAVAILABLE`: source failed or was unreachable.

Do not interpret absent fields, partial payloads or source silence as deletion.

## 8. GPU identity acceptance cases

1. Search by GPU UUID returns the same physical GPU CI across DCGM, Redfish/host discovery and CMDB.
2. DCGM GPU ID changes after host-engine restart but the physical GPU `ci_id` remains unchanged.
3. Two hosts both reporting `gpu_id=0` resolve to different GPUs.
4. PCI BDF only matches within its host and observation context.
5. MIG GI/CI IDs under different parents never collide.
6. MIG reconfiguration closes old resource CIs and creates new ones without deleting history.
7. Kubernetes Node UID maps to a Host CI but does not replace server serial/asset identity.
8. Missing source payload fields do not clear canonical values.
9. Manual locked fields are not auto-overwritten.
10. Ambiguous identity produces a conflict/candidate, not a silent merge.


## 9. Versioned CI Type Registry — one meta-model, not one universal table

Maintain a small versioned `CITypeDefinition` registry. It defines how each CI type is interpreted; it does not dynamically create arbitrary database tables.

Definition fields:
- `ci_type`
- `schema_version`
- `parent_types`
- `identity_policy_ref`
- `typed_attribute_schema_ref`
- `extension_schema_ref` (JSON Schema)
- `allowed_relationships[]`
- `lifecycle_policy_ref`
- `authority_policy_ref`
- `display_projection_ref`

Rules:
- Use JSON Schema as the first versioned metadata/extension contract.
- Keep query-critical attributes in typed relational columns/tables.
- Keep only sparse, low-frequency vendor extensions in schema-validated JSONB.
- Do not build a generic EAV property engine.
- Do not require Protobuf for internal database modeling. Use Protobuf only if a concrete external streaming integration requires it.
- CI Type schema changes are versioned; old observations retain the schema version under which they were captured.

## 10. Canonical CI ID 与现有领域 ID 的统一规则（必须遵守）

为避免 `ci_id`、`asset_id`、`component_id` 变成三套互相映射的主键，统一规定：

- 数据库层：所有被 CMDB 独立管理/引用的 CI 使用一个 UUID 主键 `ci_id`。
- Asset 类型 CI 的 API/领域别名 `asset_id` **等于同一个 `ci_id`**，不生成第二个 UUID。
- HardwareComponent/GPU/Interface/Port/Rack/Cable 等 CI 的领域别名（如 `component_id`、`interface_id`）也等于其 `ci_id`，只用于表达类型语义，不是第二套身份。
- 外部系统标识只存 `external_ref`，永远不作为主键。
- Project、Tenant、ModelRevision、Release 等业务实体有各自业务 UUID，不强行全部纳入 CI。
- 同一个物理 Host 从 Planned 到 Observed 通过受控 identity binding 保持同一 Host CI；其内部 GPU 等物理组件首次发现时可创建新的物理 CI，并通过 `realizes` / `fulfills_expected_component` 关系关联到原先的 Expected Component Slot/Expectation。

因此，全平台文档/API 中的 `asset_id` 是 Asset-class CI 的兼容/领域名称；GPU 详情 API 中的 `ci_id` 是该 GPU Component CI 的唯一内部身份。不得建立 Asset ID 与 CI ID 的双向同步表。

## 11. AssetIdentifier 与 external_ref 合并规则

Canonical storage 只保留一张统一 `external_ref` 表。旧 Canonical Model 中的 `AssetIdentifier` 是该表针对 Asset CI 的领域视图/查询投影，不再单独建立第二张标识事实表。

`external_ref` 必须支持任意 CI 类型，不只 Asset：
- Asset SN / vendor tag / service tag；
- GPU UUID / MIG UUID；
- DCGM / NVML scoped runtime identifiers；
- PCI BDF scoped to Host；
- IB GUID / Port GUID；
- MAC scoped to Interface；
- Kubernetes Node UID / ResourceSlice / Claim；
- Redfish resource URI / system UUID。

所有外部标识的有效期(valid time)和 Keel 记录有效期(recorded time)均需可回溯。`external_ref` 唯一性约束必须根据 provider、provider_instance、entity_family、identifier_type、scope、generation 和有效时间设计；禁止用简单的 `UNIQUE(identifier_value)`。

## 12. Expected Component 与 Observed Component 的身份绑定

型号模板生成的是 `ComponentExpectation` / Expected Slot，不应伪造真实物理组件 CI。

真实发现时：
1. 创建或匹配实际物理 Component CI。
2. 通过 `fulfills_expected_component` 关系关联预期组件。
3. 保留 expected model/slot 与 observed model/slot 的差异。
4. 同一个物理组件不能同时满足两个互斥的有效预期槽位，除非规则明确允许共享。
5. 更换组件时关闭旧安装关系、创建新组件/安装关系，保留旧 CI 和历史。

对已规划 GPU 通过 host + slot + 型号匹配到物理 GPU 的情况，若证据不充分则进入候选审核，不得仅凭 PCI BDF 或 slot 自动合并。

## 13. Executable V1.1 identities and constraints

Use CmdbIdentityKey/CmdbExternalRef and lookup parameters in CMDB OpenAPI. generation is opaque string consistently in query/request/response. MIG compute instance identity includes its parent GI reference in addition to physical GPU/config epoch/family; two GI parents can each contain CI=0. UUID/BDF normalization and nullable-scope rules are frozen in database contract §12; it supplies exclusion/check/FK semantics for migrations. CmdbGPUIdentityReference is referenced by lookup response and resolves host/model plus historical aliases; it is not an unused illustrative schema.

Conditional schema rules require scope/epoch for DCGM, PCI BDF and MIG; provider_instance is mandatory for DCGM. Lookup missing required conditional fields returns IDENTITY_SCOPE_REQUIRED/422, not a global numeric match. History exposes valid_from/to and recorded_from/to. NVSwitch/HCA/IB relations use the typed relation/endpoint policies in database §12, never blanket one-link constraints or unverified hardware topology.
