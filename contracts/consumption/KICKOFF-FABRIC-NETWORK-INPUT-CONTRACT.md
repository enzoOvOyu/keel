# Kickoff → Fabric Network Input Contract

**Purpose:** Freeze the agreed low-interaction handoff. This contract is shared by Kickoff V2 now and the future Fabric module later.

## 1. The key decision

Kickoff network preparation is primarily an IP planning import and interface binding task after base asset/physical connectivity data is ready.

It is not a full Fabric configuration designer.

Fabric can begin work once Kickoff publishes the minimum accepted network input package. This enables Fabric workspace/Blueprint preparation; it does not mean the network is already compiled, deployed or operationally ready.

## 2. Required input from Kickoff

### Required core
- `project_id`
- `kickoff_publish_id`
- `cmdb_revision_id`
- `connectivity_plan_revision_id`
- `network_plan_revision_id`
- `device_set_hash`
- `schema_version`
- stable device IDs
- device type/model variant and known role facts
- interface/port stable IDs and names
- MAC when known (nullable if not yet discovered)
- physical connection endpoints and connection fact state
- IP assignments with interface binding, when required by selected network scope
- provenance/evidence references

### IP plan import minimum columns

Required logical information:
- device identity key: Asset ID, SN, or project-unique device name;
- interface identity key: Interface ID or interface name/port reference;
- IP address;
- prefix length or CIDR;
- network identifier/name or an explicit mapping to the project's network domain.

Optional columns:
- MAC (matching evidence, not authoritative overwrite);
- gateway;
- VLAN/VRF reference;
- hostname;
- DNS;
- MTU;
- role/plane/tier;
- ASN/BGP peer or other network design facts, only when already present in source engineering plans.

Do not require every optional column for every network. Requirements are conditional on the selected Fabric architecture/profile.

## 3. MAC and IP semantics

- MAC is interface identity/observed fact, not a mandatory manual planning field for every row.
- If MAC is known from BOM/device discovery, Kickoff matches and validates it.
- If MAC is absent because hardware is not onsite, allow IP assignment to a Planned Interface.
- IP is assigned to an Interface/Planned Interface within a Network/address domain, never directly to the root Server Asset.
- IP uniqueness is checked within the applicable VRF/address domain, with explicit modeling for legal shared/anycast cases.
- Duplicate/invalid IP is a deterministic blocking error.
- Device-name fuzzy matching may suggest candidates but must not silently bind ambiguous devices.

## 4. Fabric-owned intent

Fabric owns the actual Blueprint and operational network intent:
- Fabric architecture and Plane/Tier composition (unless explicitly fixed as reviewed upstream facts).
- Spine/Leaf role mapping and device groups.
- Underlay/Overlay.
- BGP/BFD, route policies, ECMP/WECMP.
- EVPN/VXLAN, VLAN/VRF/VNI intent.
- QoS/RoCE, PFC/ECN, Adaptive Routing.
- Switch/Host/Multiplane Profiles.
- NOS/NVUE/DMS/DOCA capability selection.
- Config compilation and deployment.

If upstream source documents already contain ASN, BGP neighbor, VLAN, VRF, VNI, QoS or role information, Kickoff publishes those as source-backed engineering inputs. Fabric imports them; users must not re-enter them. If absent, Fabric fills them in its own Blueprint/Intent flow.

## 5. Snapshot and readiness

Fabric Input Snapshot fields:
- `id`
- `project_id`
- `kickoff_publish_id`
- `cmdb_revision_id`
- `connectivity_plan_revision_id`
- `network_plan_revision_id`
- `device_set_hash`
- `source_snapshot_hash`
- `published_at`
- `freshness_state`

Input state:
- `READY`: core device/connectivity/address inputs accepted; Fabric workspace can start.
- `NEEDS_INPUT`: workspace may start, but a required upstream fact is missing; missing data must be resolved in its owning module or a Fabric-owned intent field.
- `BLOCKED`: contradictory identity, invalid physical endpoints, unresolved blocking IP conflict, or incompatible source revisions.
- `STALE`: a referenced upstream revision changed after snapshot creation.

Fabric workspace creation must not be blocked merely because Fabric-owned BGP/QoS/EVPN intent has not yet been authored. ConfigBuild/deployment must be blocked until relevant Blueprint/Intent and device capability checks pass.

## 6. Data flow

`CMDB base facts + reviewed physical connectivity + IP plan import -> Kickoff validation -> Kickoff Network Input Release -> Fabric Input Snapshot -> Fabric Blueprint/Intent -> ConfigBuild -> Validation/ChangeSet -> Auto Jobs -> Network Assurance`

## 7. Version and stale behavior

- Kickoff release is immutable.
- Fabric Input Snapshot references exact release/revision IDs and hashes.
- New IP/connection/asset release creates a new input snapshot; it never mutates an old Blueprint or ConfigBuild.
- Fabric calculates impact and marks only dependent artifacts STALE.
- A successful Kickoff publish means data is available to Fabric; it does not mean Fabric configuration is complete.
- A successful Auto Job does not mean Network Assurance passed.

## 8. Acceptance scenarios

1. Base asset and physical connections are ready; user imports IP plan; Kickoff matches interfaces and publishes; Fabric workspace can be created.
2. MAC is absent for planned server NIC; IP may bind Planned Interface; Fabric can start with identity caveat; later discovered MAC binds to the planned interface.
3. IP conflict exists; Kickoff blocks Network Input Release and shows grouped conflict resolution.
4. ASN/BGP/QoS are absent; Kickoff does not force user to fill them; Fabric Blueprint remains editable and ConfigBuild stays blocked until its own required intent is complete.
5. ASN/BGP/VLAN/VRF are already in approved source documents; Kickoff carries them with provenance; Fabric imports them without duplicate manual entry.
6. IP plan changes after Fabric Blueprint exists; new input snapshot is created; dependent build/validation becomes STALE, old versions remain immutable.

## 9. V1.1 executable mapping and commit/release recovery

Read `/cmdb/projects/{projectId}/fabric-input` with exact kickoff_release_id + cmdb_revision_id + section. ip_plan_revision_id is mandatory when the published Network Release declares an IP dependency; otherwise omit and the response is null. The producer verifies that all supplied references belong to that published Release and authorized scope. No latest fallback.

V1 aliases: kickoff_publish_id = Release.release_id = projection.kickoff_release_id; network_plan_revision_id = ip_plan_revision_id; cmdb_revision_id = projection.cmdb_revision.revision_id. source_snapshot_hash = cmdb_revision.snapshot_hash; device_set_hash is sorted Asset CI membership hash. All source model/connection versions are pinned in that revision manifest.

Sections use canonical DTOs: devices→CmdbAsset, model_revisions→CmdbModelRevision, interfaces→CmdbInterface, ports→CmdbPort, termination_points→CmdbTopologyTerminationPoint, connections→CmdbConnection, address_domains→CmdbAddressDomain, prefixes→CmdbPrefix, ip_assignments→CmdbIPAssignment, source_backed_network_facts→CmdbSourceBackedNetworkFact, observed_facts→CmdbEngineeringFact. Interface MAC is nullable. Switch Port identities remain Port identities. IP assignment interface_id is the same UUID as that Interface CI. Address domain/prefix definitions are returned, not merely dangling IDs. Source-backed VLAN/VRF/ASN/BGP/QoS is input evidence, not authored Fabric intent.

One section per cursor-paged response; fixed revision/Release/section binding across pages. Workspace readiness and freshness decisions remain Fabric/Kickoff-owned; CMDB returns facts and provenance, not a substitute Blueprint or readiness gate.

Recovery sequence:
1. Create draft (bounded items), validate. On conflict PATCH same mutable draft with expected_revision/If-Match; prior validation invalidated.
2. Commit revalidates transactionally; conflict => 409 with typed per-item refs, no partial assignment/revision. Success stores immutable ip_plan_revision_id and matching cmdb_revision_id, draft state committed, idempotency receipt and outbox together.
3. Lost response => same-key retry or GET draft + GET IP revision. Do not allocate again. Changed request with reused key => IDEMPOTENCY_CONFLICT.
4. Kickoff publishes Network Input Release referencing the exact returned pair and asset set. Failure => retain commit, retry publication with original publish key; duplicate retry returns same Release. New plan => new draft/revision/Release.
5. Fabric accepts only the published Release and exact pair, then records ConsumerReceipt. A committed but unpublished plan is not consumable through fabric-input. New upstream facts mark dependent work stale without changing old data.

Direct assignment bulk is atomic but does not itself publish a plan/Release. Larger plans are built in one draft using bounded item_id upserts/removals; GET draft pages pin draft_revision. Commit covers the entire draft and produces one exact IP/CMDB revision pair. Commit returns counts and the first results page; remaining immutable assignments/results are read through GET IP revision with next_cursor. Validation/conflict responses cap representative details and expose conflict_count/truncated; no valid subset is committed when any conflict remains.


## 10. 交付阶段状态归属（2026-11-16）

遵循 `../governance/API-CONTRACT-GOVERNANCE.md` §14。Fabric 读取固定输入，不需要理解或组装 CMDB 的全部内部状态。
设备仍为 planned、未安装、无 MAC/运行态/核验结论不阻断工作区和 Blueprint 编制；仅具体构建/执行需要的缺项由 Fabric 在对应设备/操作检查。
CMDB 返回事实和固定版本，Fabric 负责 Intent/能力/审批与执行准备度；不增加 CMDB 资产总就绪状态。
保留 §9 的正式 Release/Revision/IPAM 依赖及恢复要求。新版本只使相关依赖可能 STALE，历史快照和已有 Release 不自动失效。观察/任务成功不等于实际物理核验或最终 Acceptance。


## 11. 设备实施进度与正式接入前置清单（2026-11-16）

设备成功发现并确定关联当前项目CI后显示“网络实施中”，实施及必要核查完成后显示“网络实施完成”；无实施记录时为“规划中”。来源、聚合与运维边界统一遵循 `../governance/API-CONTRACT-GOVERNANCE.md` §14.6，不定义另一套状态。Fabric负责权威进度，CMDB读侧供其资产页面及驾驶舱复用；本次语义固化不是运行时功能声明。

以下为开工前核对的历史准备情况；用户授权开发后的实际增量以§12和原Fabric API基线为准：

| 条件 | 当前证据/状态 | 最小落地动作与时机 |
| --- | --- | --- |
| 项目权限、稳定CI、型号、固定Revision、IPAM与原生成客户端 | 已有工程基础，沿当前CMDB1.5.0/Kickoff1.11.0/Flows2.2.0复用；不表示Fabric业务已实现 | 不重新建设项目/租户/型号/资产库；按正式契约读取实际需要的section |
| 正式Network Input Release及fabric-input读投影 | **设计批准、运行时未完成**：releases.go的发布检查仅允许topology；CMDB service.go没有注册fabric-input路由，OpenAPI/生成Client存在不等于可调用 | Fabric第一段实现必要Network场景发布、精确Release/Revision/IPAM绑定与原fabric-input端点，遵循§9；不能伪造Topology Release或偷偷读latest替代 |
| Fabric自身正式API与项目权限 | **当前没有fabric.yaml及Fabric运行时模块**，不能把未来设计当作可调用功能 | 随首段真实工作区/接入/进度操作建立Fabric OpenAPI、Go/TS生成代码和原RBAC权限接入；复用项目路由/会话，不预造整包无消费者接口 |
| Fabric Producer及实际网络事实回写 | **基础已有、闭环未完成**：当前公开producer注册为manual；Observation bulk留存多数结果为candidate，未自动完成全部网络领域物化 | 复用原Producer/Authority和批量Observation接入，登记Fabric来源及字段权限；确定身份、权威和时序后自动调用现有领域服务落对应实际事实，仅真实冲突留人工。最先贯通SN/NOS、端口/接口及LLDP；配置引用/必要逻辑投影随对应实际功能补齐 |
| 项目设备实施进度 | **语义已确认、尚未实现** | Fabric接入记录驱动项目设备实施进度，CMDB只读投影/资产页面/驾驶舱复用；不靠job成功或根资产fact_state推测 |
| Auto Jobs执行 | **适配基础已交付，Fabric任务未交付**：正式任务仍是Adapter验收任务，见FLOWS-API-BASELINE§3 | 为首个真实设备采集任务登记任务定义、独立Input/Output Schema、Flow Binding及结果映射；复用Keel Execution，不直连Kestra，不重建Worker/Secret Manager |
| 实际版本向Topology交付 | **契约边界存在、当前仅Planning运行时开放** | 第一个实际回写闭环中形成固定实际Revision和Fabric交付引用，再接Network Implementation的数据选择/覆盖；保留规划参照，不提前解除stage保护或重绘五视图 |
| 真实设备验证条件 | 不从当前样例CMDB推断现场环境可用 | 首次真机联调前明确一个可访问目标的厂商/型号/NOS版本、管理地址、凭据的安全引用、允许操作范围；先做只读发现，写配置再按设备能力与授权执行。不要求开工前备齐全项目全部设备 |

以上按一个有实际消费者的首个闭环推进：**固定输入 → 真实识别/稳定CI关联 → 自动回写实际事实及实施中进度 → 新版本 → Topology真实消费**。这不是新增一轮全面CMDB审查，不要求先做运维、采购/库存、所有厂商适配、全项目人工核验或全部网络意图。Blueprint/配置/审批/实施仍在Fabric自身迭代，不把这些准备项变成全项目总门禁。


## 12. 首个实际消费增量（2026-11-16）

用户授权启动 Fabric 后，原 `fabric` 场景的设备范围准备、固定快照验证、正式 `network_input` 发布/读取/回执，以及原 `fabric-input` 的 devices / model_revisions / interfaces / ports / connections 五个分区已实现。范围按发布时已捕获设备集合固定；没有IP依赖的Release无需补全全项目地址。未发布、跨项目/部署、版本/成员不匹配和跨范围游标不读latest替代。

本次不等于上表全部缺口完成：IP Plan正式提交/固定读取、其余声明分区、真实采集/自动事实物化、项目实施进度及Topology实际周期仍未交付。未实现分区返回明确422；不返回假空数据、不阻断现有设备输入/手动编制。Fabric0.1.0具体已实现操作、AI边界、Repository Map、测试入口及缺项沿 `../FABRIC-API-BASELINE.md`，不另造字段/消费模型。


### Fabric planning result incidence consumption — 2026-11-17

Existing fixed-revision `fabric-input` supports device-local inspection: ports/interfaces narrow by owner CI; connections narrow by incident asset at either endpoint. Both endpoint assets must still be in the authorized immutable Release. Optional canonical endpoint/device names are resolved from that same snapshot after pagination, not current names. This corrects singleton filtering; it does not create another connection model or broaden Release authorization. Fabric planning consumes these records and its own target configuration separately: a Cable is physical evidence, never a generated BGP/IP/health claim. Fabric0.9.0 read-only network context counts group-device port records and connection endpoint incidences; multi-plane membership groups may overlap and must not be summed as unique devices or cables.
