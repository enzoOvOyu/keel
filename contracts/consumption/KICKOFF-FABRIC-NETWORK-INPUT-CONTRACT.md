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

## 13. 当前 Fabric 消费冻结（2026-11-18）

**FROZEN**。实现基线 `6cd3744`。冻结时的 HTTP 版本为 Kickoff **1.12.0**、CMDB **1.7.0**、Fabric **0.21.0**、Flows **2.10.1**、Topology **1.7.0**。当前 HTTP 版本见[契约总表](../README.md#1-正式-http-契约)。请求、响应、枚举和权限以 [正式 OpenAPI](../openapi/openapi.yaml) 与 [Network Input Release Schema](../schemas/cmdb-consumer-release.schema.json) 为准。本节冻结跨模块消费及能力边界。§1–12 中的早期设计、待实施状态与本节不同时，以本节和运行时为准。

### 13.1 项目、来源和交接版本

- **作用域与身份。** 按授权项目和可选部署交接，部署省略表示项目级范围。租户归属由服务端校验。原 `asset_id` 与 `ci_id` 指向同一稳定 CI。名称、型号、序列号和 MAC 可用于呈现或核查，不作为跨版本合并键。设备集合由发布时选定的固定快照成员决定，`device_set_hash` 表示完整集合，`snapshot_hash`／`source_snapshot_hash` 表示完整 CMDB 快照。
- **交接链。** Kickoff `GET /kickoff/scenarios/fabric` 获取当前场景，`POST /kickoff/scenarios/fabric/validate` 按精确 `cmdb_revision_id` 和场景修订检查成员，`POST /kickoff/scenarios/fabric/releases` 用该修订、`readiness_id` 和同一 CMDB Revision 发布 `network_input`。Fabric `PUT /fabric/workspace` 接收 `kickoff_release_id`、精确 `cmdb_revision_id`、对应的可空 `ip_plan_revision_id` 及 `expected_revision`。接收产生固定输入与消费回执，可按原 Release 重试接收；发布成功但接收失败时复用已发布版本。
- **版本分离。** 授权、Release 未发布、Revision/部署/成员不匹配为显式错误。新的数据版本需要新的核查、Release 和授权接收。旧快照、历史任务及交付仍可按其原版本读取。来源更新提示可能过期或待重新接收，不能替换历史事实或回退到 latest。
- **成员与目标。** 发布集合可包含用作端接对端的服务器等已登记 CI，机柜和线缆不作为成员设备；Fabric 实施设备列表从集合中取网络设备（`switch`、`router`、`network_device`、`firewall`、`load_balancer`）。工作台还以明确的目标子集、角色、平面等进一步收窄。实施列表数量与 Release 成员数量分别统计。

### 13.2 CMDB 投影和消费字段

使用 `GET /cmdb/projects/{projectId}/fabric-input`。每次读一个 `section`，必传 `kickoff_release_id`、`cmdb_revision_id`。相关页共用 `project_id`、`deployment_id`、`cmdb_revision`、`source_snapshot_hash`、`device_set_hash`、`ip_plan_revision_id` 及 `schema_version=cmdb.consumer.v1`。分页使用 `items`、`total`（响应提供时）、`has_more` 和 `next_cursor`。游标绑定授权、项目/部署、固定版本、分区、选择与窗口，切换上下文重新分页。每页按稳定成员引用返回，未经授权的端点不能由关系反查绕过。

| 已实现分区 | 现有类型与核心映射 | 用途和边界 |
| --- | --- | --- |
| `devices` | `CmdbAsset` 的 `asset_id`／`ci_id`、`asset_type`、`display_name`、`device_role`、`model_revision_id`、`primary_serial`、`fact_state`；按原类型读取可用位置、来源及已登记的项目工程属性 | 设备登记与角色覆盖。空角色、型号或 SN 保留未知；不靠名称推断角色、平面或真实设备身份 |
| `model_revisions` | `CmdbModelRevision` 的 `model_revision_id`、保存的规格、端口/接口模板和证据 | 只读绑定版本；模板是预期能力，不能覆盖项目确认值或证明实际端口、速率、Breakout、功耗 |
| `interfaces` | `interface_id`、`owner_asset_id`、`interface_kind`、`network_purpose`，及可用的 `port_id`、`mac_address`、`fact_state`、`provenance` | 按稳定接口身份匹配，MAC 可未知；无明确用途或绑定时按缺项处理 |
| `ports` | `port_id`、`owner_asset_id`、`port_kind`、`name`、`supported_speed_bps`，以及可空的 `configured_speed_bps`、`oper_speed_bps`、`fact_state`、`provenance` | 区分能力、配置和观测值。读取指定设备时只返回该设备所属记录 |
| `connections` | `connection_id`、`endpoint_a_id`、`endpoint_b_id`、`connection_kind`、可空 `cable_id`，带 `fact_state`、`verification_state`、时态及证据；同快照名称和 owner CI 为展示辅助 | 两端必须属于授权的固定 Release 集合。设备内查询取与该设备任意一端相连的记录，保留跨设备对端。物理连接不推导逻辑连通、VLAN/VRF、BGP、运行速率或健康 |

仍未在该端点实现的 `termination_points`、`address_domains`、`prefixes`、`ip_assignments`、`source_backed_network_facts` 和 `observed_facts` 返回 `422 FABRIC_SECTION_UNAVAILABLE`。不能用这些声明分区给 Kickoff 加前置条件，也不把不支持当成记录数为零。

### 13.3 准备检查与现场录入

- 当前 `validate` 确认授权固定快照和有效登记成员；其 `ready` 只表示可发输入。没有成员返回 `NO_REGISTERED_DEVICES`，非法选择返回 `NETWORK_DEVICE_NOT_IN_REVISION`。空快照在 Fabric 选择器中排除。缺 Leaf/Spine 角色、型号能力、端口映射等按具体目标显示补录项。两种开局的准备入口见 §14。
- 管理地址、Loopback、接口地址、前缀、VRF、网关等 Fabric 配置目标沿实施设备表单及准备 Excel 处理，沿 `/fabric/devices/preparation` 同一校验。明确来源值可复用，凭证及真实接入结果由 Fabric/Flows 按范围管理。静态接入按实际目标要求提供管理地址；DHCP/ZTP 按原环境及现场观测获得管理 IP；角色未齐、IP 未填、模型资料不足只影响需要这些数据的操作。AI 建议、最大功耗、未来观测和全项目 IP 填齐均不构成通用交接门槛。
- 正式 IPAM 仍由 CMDB 所有。执行契约保留显式 IP 依赖接口语义，但当前 Kickoff `network_input` 发布只支持无 IP Plan 依赖，`payload.ip_plan_revision_id` 留空，Fabric 取对应空值。设备准备中的地址是配置意图，设备回采地址是观测；两者都不能当成正式 IPAM 分配或自行发布地址版本。BGP/ASN、RoCE、配置审批、执行凭据和适配能力由 Fabric 在具体操作核查。

### 13.4 执行回写、实施进度和下一消费者

- Fabric 正式命令批次冻结工作区输入、已确认计划/命令修订、逐目标原 CI 与执行参数，经现有 Flows 工程任务提交。任务标识与稳定目标连接执行、日志及回采。执行器成功仅代表执行结果；按设备核验身份和规范输出，再经 CMDB 所有的 Observation 命令写入受权字段。局部失败保留其他成功设备。原生 Cumulus ZTP 独立运行，接入完成的设备也沿同一稳定 CI 规则回写。
- **项目与设备状态分别读。** 项目驾驶舱在输入发布后可显示「网络实施」工作阶段，发布和接收回执分别记录输入可用与交接情况。设备发现或 ZTP 纳管成功且匹配原 CI 后，该设备才投影为 `network_implementing`。适用实施结果核验并正式登记所选目标交付后，才投影为 `network_complete`。CMDB 清单、Asset 360 和驾驶舱读同一 Fabric 进度；不得批量更改 CMDB 资产生命周期、规划事实层或其他未执行设备。
- 可信来源按 [API 治理 §14](../governance/API-CONTRACT-GOVERNANCE.md#14-交付阶段状态与消费基线2026-11-16已批准) 和 [Fabric 基线的配置回写](../FABRIC-API-BASELINE.md#ownership-and-output-rules) 保留事实层、时间和证据。Observed 与 Planned 版本独立，LLDP 不生成线缆，已接收或已开始实施不等于工程验收。
- Topology 只按 [Topology 消费 §21](TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md#21-fabric-qualified-network-implementation-consumption-2026-11-16) 使用同项目 `fabric_delivery_id + cmdb_revision_id` 的精确实际快照。部分目标交付如实保留覆盖范围。Planning 仍使用原快照；没有交付时不显示实际周期为可用。

### 13.5 冻结验收锚点

- 真实「64 台 B300 · 四排机柜验收」验证了规划入库、固定规划 Revision、Topology 五工作区，以及 Fabric 核查 → 发布 → 接收。39 台交换机可在实施设备页读取，其中 12 台角色未分配是该次规划记录的真实缺项。此验收止于 Fabric 接收，真实硬件实施另按下列证据边界。
- 配置/实际回写、局部失败、交付和执行回执沿 [Fabric API 基线](../FABRIC-API-BASELINE.md) 及其 Docker/Kestra 验收记录。冻结不扩展厂商范围、正式 IPAM 发布、Kickoff 前端场景准备或现场验收。后续变更在上述原有契约按兼容性演进。

## 14. Kickoff 网络实施缺项检查

Kickoff HTTP **1.13.0** 在两种既有开局路由的场景准备中接入 `POST /kickoff/scenarios/fabric/gaps`。交互式开局携带页面的 `generation_id`，服务端核对其实际完成入库的批次及项目范围；未指定时按当前开局模式取最近完成入库的批次。CMDB 使用该批次完成时间捕获固定快照，重复计算复用已捕获版本。使用既有场景准备和 CMDB 快照权限。

计算按 §13 的可消费事实汇总缺项。范围包括可交接网络设备、稳定设备角色、绑定型号、已登记接口的用途、端口及双端端接、管理地址和适用的 Loopback 前缀。没有独立 Interface 时，已确认的物理端口和端接仍可支撑端口配置目标。旧报告的通用 `interfaces` 项保留兼容读取，当前口径不再产生此项。明确的接口及物理端口绑定由 CMDB 记录，来源地址以已确认规划证据传递，正式 IPAM 归属沿 §13。Fabric 后续录入的意图独立保存。

页面仅展示缺项、影响、数量和处理入口。管理和 Loopback 缺项引导至 Fabric「实施设备」。检查结果引用固定 CMDB Revision，不写资产或地址、不发布或接收 Release、不推进实施状态。原消费字段、必需条件和发布路径沿 §13。

已选的端口配置方案可通过既有 `confirmed_connections` 选择器从同一快照生成逐交换机端口目标。独立带外设备使用适用的初始化与端口域；计算网 RoCE 和路由生成范围按登记角色或平面排除带外设备。配置预览保留待核对的规划端口目标，命令使用实际已发现的端口名称。

交互式开局的本期端接继续通过上述固定投影消费。CPU 计算设备沿 cpu_compute 设备角色和明确的接口用途参与带内、带外及适用存储接入。带内共网使用 storage_inband 接口用途标识存储与带内共用接入端口，Fabric 在固定快照上将其归入带内物理平面。Bond、VLAN 或 RoCE 的实际配置由各自实施记录确认。

交互式开局在本步骤通过「Fabric 实施交接」接收已确认入库的生成版本。生成器已登记的备件按固定版本的项目归属排除；授权端接成员保留服务器、托盘及存储对端，实施目标使用 Fabric 网络设备投影。发布使用确认方案的有效存储要求，旧方案缺少该字段时读取同次生成的输入。备件派生版本沿不可变来源链定位原方案的 SU 容量、计算架构及网络约束。消费使用正式 Release、Fabric 工作区和消费回执。单设备进度由后续发现与关联驱动。

## 15. 项目备件与网络实施范围

- Kickoff `1.28.0` 的网络实施准备按当前固定输入列出没有业务端接、尚未发现的独立规划交换机。对带有明确本机带外用途的端口，接往带外设备的管理端接可以保留在候选中。带外交换机实际承担的接入端接仍属于业务范围。候选按稳定 CI 选择，名称用于显示。
- `POST /kickoff/scenarios/fabric/spares` 使用批次或生成版本、核对所用的 CMDB Revision 与明确的 CI 集合。复用场景准备和 CMDB 写权限、幂等回执。CMDB 将这些 CI 的项目归属 `assignment_role` 转为 `spare`，记录生效时间与原归属版本。资产角色、型号、生命周期、端接事实和原入库版本保留。同一事务捕获补录后的 Fabric 输入快照并重算缺项。
- 新 `network_input` 引用补录后的固定 CMDB Revision，成员排除快照归属为 `spare` 的 CI。已确认的其余实施设备和有效对端仍可消费。设备范围、端口和端接均沿同一 Release 读取，关联的备件端接按成员边界排除。已发布和已接收的历史版本继续按精确引用读取，工作区通过现有发布／接收流程切换到新输入。
- CMDB `1.11.0` 的项目备件库使用 `GET /cmdb/assets?project_id=…&assignment_role=spare`。可选部署、现有 CMDB 授权、游标和搜索规则沿用。备件登记描述项目用途，规划状态仍描述资产实际处于哪个业务阶段。

## 16. 已确认的计划布线及 Bond 成员

CMDB 1.15.0 的原固定 `connections` 分区可返回 `planning_network_group`、`planning_plane`、`planning_rail`。这些字段来自对应的规划端接期间，作用域为项目和当前 CMDB Revision。Topology 1.11.0 以 `planned_wiring` 呈现明确的平面与 Rail。旧快照及缺少明确字段的连接沿原登记用途消费。

Fabric 回采 Cumulus 物理分拆端口时，CMDB 使用设备已绑定 NVIDIA Spectrum 型号的机笼端口模板和拆分能力，对齐规划与实际通道。采集必须实际返回该笼口的完整通道组。唯一匹配复用规划 Port CI，另记 observed 端口名，原规划端口名与固定快照保留。速率、状态和配置取实际证据。未采集、未完成拆分和身份不确定的端口保留缺项。

用户明确选择存储 Bond 端口时，Kickoff 将已配对的端口按同一主机／托盘分组。CMDB 使用 `planning_bond_id` 和 `planning_bond_owner_id` 标识组及所有者。真实成员以端接的 `physical_port_a_id`、`physical_port_b_id` 和 `connection_id` 为准。`planning_bond_member_count` 保留用户要求的成员数，允许识别部分成员。网络共用、独立链路和 Bond 是不同的语义。

Fabric 0.29.0 在原方案核查返回 `planned_bonds`，按 Scope 关联主机成员及对端交换机端口，使用原参数编辑保存配置目标。计划组仅表达主机聚合意图，交换机侧模式、Bond 名称和 VLAN 等配置由用户在实施界面确认。Provision 的固定目标端接读取沿原 Release 可读取同一事实。 [验收](../../docs/qa/kickoff-network-closure/README.md)

Fabric 使用同一固定端接所登记的网络组、平面和端点用途划分设备及实际目标 Port。缩小设备范围时原组 ID 保持稳定。已确认的通用分组沿本工作区版本继续可用。带外独立划分，Rail 用于配对核查。设备详情从该固定输入显示接口用途、稳定端口和布线成员。CMDB 资产角色优先使用确认字段，并兼容已审核导入角色。 [字段对账](../../docs/qa/kickoff-fabric-topology-audit/README.md)

## 17. 计算单元、平面与独立存储规划

### 17.1 计算与机房

Kickoff 1.33.0 在已选方案的 `compute_units` 中列出每个计算网络组的 SU、适用参考、节点数、覆盖机柜的稳定项目键、已知设备功耗、登记的 PDU 数量、供电及液冷分区。共享设施容量归属于其分区，不能按机柜或 SU 累加。机器按精确发布型号和节点规格选用设计；整柜系统按柜计入 SU，柜内计算托盘继承原柜的 SU。工程输入的 `compute_pod` 是逻辑计算范围标签，机房楼层、机柜排、位置及电力故障域仍来自工程输入中的实际位置记录。

- DGX B300 Spectrum-X 的 SU 为 64 台，每块 GPU 通过同一 ConnectX-8 的两条 400 Gb/s 通道分别进入 A 和 B，官方两层结构的示例范围为 512 台。GB300 NVL72 的双平面 Spectrum-X 同样按 GPU 对应的 ConnectX-8 将 800 Gb/s 配为两条 400 Gb/s 通道。按精确型号记录设备端通道和端口。要求 A/B 独立时，规划先定交换机平面，再分柜落位。 [NVIDIA GB300 NVL72 计算网](https://docs.nvidia.com/reference-architectures/nvl72-ai-factory/network-logical-architecture)
- DGX GB200 的 SU 为 8 个 NVL72 整柜。计算为 InfiniBand 四 Rail。跨 SU 计算布线使用 Rail 对应的 Spine–Leaf Group 和已登记的 Core 设备；官方参考档位为 2、4、8 和 16 SU。
- DGX H100 的 InfiniBand SU 工程容量为 32 台，官方起步示例为 31 台。Enterprise HGX 和 NVL72 采用各自参考规模。按实际型号和分拆模式选择端口。客户自定义规模按已选设备和生成的链路核算。

[NVIDIA DGX B300](https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-b300/latest/network-fabrics.html) · [NVIDIA DGX GB200](https://docs.nvidia.com/dgx-superpod/reference-architecture-scalable-infrastructure-gb200/latest/network-fabrics.html) · [NVIDIA Enterprise AI Factory](https://docs.nvidia.com/enterprise-reference-architectures/white-paper/latest/design-tenets.html) · [NVIDIA DGX H100](https://docs.nvidia.com/dgx-superpod/reference-architecture-scalable-infrastructure-h100/latest/network-fabrics.html)

CMDB 1.18.0 在固定连接投影中新增 `planning_unit`、`planning_compute_pod`、`planning_line_rate_bps` 和可选的 `planning_endpoint_a_affinity`。成员身份沿原 CI、端口和 Connection ID。GPU 对应关系仅在精确型号及其发布修订有明确的端口映射证据时写入。覆盖 NVIDIA DGX H100、H200、B200 和 B300 的对应目录，记录 GPU 槽或明确标注的厂商参考索引、网卡标签和证据引用。DGX B300 通过厂商公布的 OSFP 到 PCIe 功能表及同款设备的 GPU 亲和表关联两条平面通道。 [DGX B300 端口](https://docs.nvidia.com/dgx/dgxb300-user-guide/introduction-to-dgxb300.html#dgx-b300-port-description) · [DGX B300 参考 PCIe 拓扑](https://docs.nvidia.com/ai-enterprise/planning-resource/optimizing-vm-configuration-ai-inference-blackwell-ultra-hgx/appendix/#b300-nvl8-physical-topology)现场 GPU UUID、BDF、转发性能及实物成员后续由实际采集提供。规划线速是计划的配对档位。跨 SU 数值为可达 SU 及现有物理路径的容量上界，不能用来证明任意通信矩阵下的实测带宽。叶、脊、核心按每条实际规划端接追溯。历史 Revision 保持原值。

### 17.2 存储意图

独立存储按网络组选配方案。用户确认的产品族、传输技术和每链路线速随原 `network_input` 发布到 `payload.storage_networks`，来源为完成入库且对应发布快照的规划输入。配置可以覆盖厂商方案的参考默认值；生成按所选端口、链路数量、对端和目录线缆能力核算。管理与存储分设意图。明确共用物理设施时，复用原带内共网和计划 Bond 规则。

Fabric 0.30.0 从同一发布与 CMDB Revision 读取这些意图和真实成员，在实施方案中显示产品和档位。是否适用 RoCE 要同时具备相应意图和计划端口。配置下发、现场端口确认、协议布署及验收沿原流程。已发布且早于本变更的资料开局或交互开局读取原字段。

### 17.3 CMDB 固定计算规划查询

CMDB 1.19.0 在原 `GET /cmdb/revisions/{revisionId}/engineering` 增加四个可分页分区。所有结果来自同一快照成员及其指定版本，可直接在资产总览的「工程快照」下查询。

- `compute_units` 返回项目内稳定 SU ID、参考规格、网络组及逻辑 Pod、实际规划节点数、柜内计算托盘数。整柜只按一台节点计数。GPU 总数只在所有根节点都登记目录数量时返回。
- `compute_members` 可按 SU 或资产 CI 筛选。记录平台、绑定型号、目录 GPU 数、功耗口径、规划 Rack CI、已登记 U 位与安装面、供电和冷却分区、柜内已登记 PDU CI。没有登记 PSU 插座或设备电源连接时，只展示柜级关联。整柜沿已确认的机柜归属，没有确认安装位置时不补造 U 位。
- `compute_planes` 返回稳定平面 ID、端接与交换机数量。交换机侧的隔离结论使用交换机、机柜及已登记的现场故障域。未知故障域降低覆盖结论。`shared_host_nic_count` 单独记录证据明确的本机网卡双平面接法。完整供电冗余需有设备电源路径资料。
- `compute_trace` 要求服务器或计算托盘的稳定资产 CI。返回访问边、Leaf 到 Spine、Spine 到 Core 的去重成员，每条连接保留端口、设备、Cable ID、已知线缆目录长度、Rail、平面和线速。按同组同平面追踪，游标以连接期间 ID 排序，角色来自已捕获资产。规划边描述工程端接路径，不等同于现场报文转发或最短路径。

四个分区复用 Revision 授权与游标，其键包含 Revision、快照哈希、分区、选择对象及分页大小。新字段从新一轮审核后的入库累积，旧快照按原可用范围读取。

### 17.4 大规模规划核查与 AI 传参

AI Skill 从已选型号修订、工程输入和审核知识包读取参考。它输出参考 ID、模式 ID、已登记的型号候选、端口模式候选及解释。生成任务按版本读取这份提案，再由 Go 按网络组和精确型号匹配参考和计算模式。同一项目的独立 RoCE 和 InfiniBand 组可以使用不同参考；同一组无法匹配时，报告具体组并保留其他平面的规划。当前网络组范围内的物理连通由逐条端接决定，逻辑 Pod 名称不表示跨组连通。

| 核查项 | 规划判定与证据边界 |
| --- | --- |
| 规模和工作负载 | GPU 数用于资源规模。集合通信的流量模式、并发与尾延迟决定容量和验收目标。训练、推理与存储峰值不能用一个固定的每卡数字替代。 |
| 参考匹配 | 按产品、型号修订、服务器或整柜、选定技术和布线覆盖匹配。不同产品即使 GPU 数相同，其 SU、管理接入、冷却和交换层也可能不同。公开 BOM 的节点数量与详细布线覆盖单独记录。 |
| 节点单向带宽 | 对有效计算端点按配对线速求和，逐节点、逐 A/B 平面取最低覆盖，再展示 A+B 单向合计。8 × 400G 为 3.2 Tb/s；若 4+4，则每面 1.6 Tb/s。DGX B300 Twin-Planar 的 8 个 800G 笼口在有效 2×400G 配对后则是每面 3.2 Tb/s。存储、管理和 NVLink 从外部计算网预算中排除。 |
| GPU、PCIe、NIC、CPU | 型号槽位和端口能力用于规划。真实 GPU↔NIC 拓扑、PCIe 当前代际与宽度、NUMA 归属、GPUDirect RDMA 及应用吞吐需要现场采集。规划节点的线速上界不能作为性能实测。 |
| Rail 与拆分 | 同一物理口只能选一种模式，父口和拆分子通道不重复计数。按原模板及端接计算 Rail；缺失平面和降速都会产生核查结果。 |
| Leaf、Spine、Core | 保留 Leaf 上联和已选 Core 的独立端口预算。按物理路径核对跨 SU 可达性、源端和对侧接入限制，避免把同一份容量在两个层级重复相加。登记端接提供可计算的容量上界；任意流量矩阵的无阻塞需要另行验收。 |
| 冗余 | 分开核对单交换机失效与跨电力／机柜故障域。A/B 可能共用同一块主机 NIC；同一 Core 可切断多个 Spine 的上联。配对的接入线速与失效后的应用带宽分别验证。 |
| 光链路 | 型号、端头、介质和路径长度参与选线。成套分支按真实总成计数。插损、光预算、固件与实装互操作需要按组件及现场长度核验。 |
| 存储与管理 | 主机侧有足够接入不代表存储侧足够。项目内独立存储按实际所选接入的主机侧和设备侧割核查并发目标；文件系统的读写、检查点和小 I/O 须实测。已有存储的跨域能力以交接记录为准。 |
| 供电、制冷、落位 | 用实际型号功耗和 U 位检查；参考功耗、现有负载、故障后容量、PDU 插座及冷却回路分别核实。缺少热分担时，不能把满电功耗直接当成冷却需求的实测值。 |
| 网络实施 | RoCE 的 PFC、ECN、MTU、队列与路由，InfiniBand 的 UFM、端口速率和路由，由 Fabric 配置与采集确认。单向线速只计端接容量。 |
| 验收与大规模性能 | 模型不写 CMDB，不发布交付。规划确认后生成固定 Revision。千卡、万卡按产品原型和工作负载分别验收，记录实际耗时、内存、未配端口、割上界及 NCCL 行为。 |

DGX B300 Spectrum-X 的详细示例覆盖 512 台，公开 BOM 有 1,024 台档位；DGX B300 Quantum-X800 是独立 72 台/SU 的参考。DGX B200 架构表 8 SU 档位采用两层，16/32/64 SU 档位给出 Core；布线章节详细展示 127 台。GB200 SuperPOD 四 Rail 的详细扩展覆盖 16 SU、9,216 GPU。GB300 Enterprise Spectrum-X 与 DGX GB300 SuperPOD Quantum-X800 分属不同参考，其中后者公开覆盖 128 整柜、9,216 GPU。H100/H200 的详细布线覆盖至 127 台，含 UFM 预留。公开规模表另有 256、512、1,024 和 2,048 台档位，超过 4 SU 的部署须联系 NVIDIA 复核。按同一架构将多个独立组并列放置不会自动生成跨组链路。

[NVIDIA DGX B300 架构](https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-b300/latest/dgx-superpod-architecture.html) · [NVIDIA DGX B300 Spectrum-X 布线](https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-b300/latest/network-fabrics.html) · [NVIDIA DGX B300 Quantum-X800](https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-b300-xdr/latest/dgx-superpod-architecture.html) · [NVIDIA DGX B200 规模表](https://docs.nvidia.com/dgx-superpod/reference-architecture-scalable-infrastructure-b200/latest/dgx-superpod-architecture.html) · [NVIDIA GB200 SLG](https://docs.nvidia.com/dgx-superpod/reference-architecture-scalable-infrastructure-gb200/latest/network-fabrics.html) · [NVIDIA GB300 SuperPOD](https://docs.nvidia.com/pdf/dgx-spod-gb300-ra.pdf) · [NVIDIA H100](https://docs.nvidia.com/dgx-superpod/reference-architecture-scalable-infrastructure-h100/latest/network-fabrics.html) · [NVIDIA H200](https://docs.nvidia.com/dgx-superpod/reference-architecture-scalable-infrastructure-h200/latest/network-fabrics.html) · [NVIDIA Enterprise Design Tenets](https://docs.nvidia.com/enterprise-reference-architectures/white-paper/latest/design-tenets.html) · [NVIDIA 高性能存储规划](https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-b300/latest/storage-architecture.html)

### 17.5 参考架构默认工程约束

Kickoff 在型号和参考方案匹配后补齐未设置的设计值，用户输入优先。参考目录返回可预览的组网模式及有明确依据的最低接入线速。生成版本保存有效输入并返回每个计算组采用的技术、模式和约束。选择自动推荐时，工程输入显示当前建议，集中检查显示本次采用的技术和约束。

- DGX B300 Spectrum-X 和 GB300 NVL72 的匹配双平面参考默认要求 A/B 交换机分柜，沿用 `independent_failure_domains` 字段。Kickoff 用最终计算端接和规划机柜身份核查分柜，现场故障域和供电资料独立管理。每张 GPU 每面一条 400 Gb/s，单交换机失效后的规划最低线速分别为每台 3,200 Gb/s、每个计算托盘 1,600 Gb/s。显式落位限制继续生效。 [DGX B300 网络架构](https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-b300/latest/network-fabrics.html#compute-fabric) · [GB300 NVL72 网络架构](https://docs.nvidia.com/enterprise-reference-architectures/nvl72-ai-factory/latest/network-logical-architecture.html)
- 支持的计算组沿用 1:1 跨 SU 规划目标，实际割容量和可达性仍按生成端接核算。GB200 InfiniBand 走 Rail / Leaf–Spine 及 SLG，沿已登记物理条件核算，不套用 Ethernet 双平面的故障带宽。 [GB200 网络架构](https://docs.nvidia.com/dgx-superpod/reference-architecture-scalable-infrastructure-gb200/latest/network-fabrics.html)
- 选择 DGX B300 独立存储方案后，省略的目标以 40 GB/s 即 320 Gb/s 为规划基线，采用两个独立接入对端。选定 GB300 NVL72 的项目 OOB 接入组时，默认每个接入交换机两个上联对端。BMC 接入口保持型号定义。 [DGX B300 存储与管理网络](https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-b300/latest/network-fabrics.html) · [GB300 NVL72 管理网络](https://docs.nvidia.com/enterprise-reference-architectures/nvl72-ai-factory/latest/network-logical-architecture.html)
- 机柜供电预留沿用项目默认的 30%。选型沿所选型号、端口、介质和实际规划路径，现场容量、回路、冷却、服务地址及设备功耗缺项继续明确显示。

#### 规划定容和存储读写目标

Kickoff 1.39.0 的设备需求核查接收当前草稿。编辑已有方案时可传 `plan_id`，同项目及部署范围内复用方案固定的知识包修订。新草稿使用当前发布的修订。用户选择的型号修订与设备台数／整柜数是定容输入。型号定义单台／整柜 GPU 数。Go 核查型号、规模、角色、端口与端接，AI 用批准的本地资料或同一知识包来源修订下的 RAGFlow 片段解释问题。实时查询仅发现待审核的官方资料。设备需求核查不修改方案。

`minimum_node_access_gbps` 是节点或计算托盘在故障前所有配置平面的单向最低接入线速，单位 Gbit/s。它与 `minimum_surviving_gbps` 各自核算。精确匹配 DGX B300 Spectrum-X 和 GB300 NVL72 双平面时，缺省分别为每台 6,400 Gbit/s 和每托盘 3,200 Gbit/s。其他型号未填目标时继续按型号计算口预算核算。该值沿 `effective_network_requirements` 和既有 `network.planning_requirements` JSON 工程事实保存。存储和管理设备、端口不计入 GPU 计算定容。明确的独立／共网／不用存储设置按网络组应用；老草稿仅在没有组级存储设置时使用项目级开关。带内接入与 OOB 按各自设备用途和明确选择计算。

- 完整参考规模随选定参考和网络组确定。DGX H100／H200／B200 SuperPOD 名义 SU 为 32 台，使用官方 UFM 接法的首档为 31 台 GPU 服务器；DGX B300 Spectrum-X 为 64 台，DGX GB200 SuperPOD 为 8 个 NVL72 整柜，GB300 Enterprise Spectrum-X 为 1 个 NVL72 整柜。设备需求核查和生成共用型号及定容规则，按 GPU 服务器或整柜计算下限差额，保留用户输入数量。低于首档时，机架式 InfiniBand 保留 Rail 并按本期端点和 UFM 定容，DGX B300 按本期 A/B 端口预算定容并保留 Rail，GB200 按实际整柜数保留四条 Rail。`compact_reference_su` 记录 DGX B300 实际定容模式。GB300 按最多两个整柜组织每条 Rail/Plane 的 Leaf，独立核算参考上联。
- DGX B300 本期缩编仅在两个平面分别能由一台 Leaf 的已选兼容端口承接时省去计算 Spine。设备需求和接线沿同一容量判定。单面超过一台 Leaf 的能力时继续核算上联。带内端口缺口来自同组实际配对结果，按介质及兼容速率核对。建议增配时沿用已有兼容配置，项目明确仅使用已选设备时只报告缺口。
- 带外交换机沿设备组现有 `role` 区分接入和管理汇聚，同样适用于 NVL72。柜外上联按选定参考和同组已登记汇聚端口核算对端及线速。
- DGX H200 的 UFM 首档同时显示 31 台计算主机和 32 节点 SU 网络定容口径。设备需求 AI 从确定性核查返回的实际修改动作中选优先项，已有 HTTP `advice` 返回该项原文。
- 设备需求核查按容量核算多余的计算交换机。型号和端口模式明确且没有专用落位或外联约束时，多出的同组选购 Leaf／Spine 以计划备件保留型号和数量，从实施端接及落位清单排除。只在正常确认入库时登记为 CMDB 项目备件，既有 Fabric 排除规则沿用原契约。核查操作本身只读。
- GB300 Enterprise Spectrum-X 单柜保留四条 Rail × A/B 的托盘接入，不生成独立 GPU Spine 或 Leaf–Spine 上联。独立存储、带内、OOB 和明确填写的外联仍按各自范围布线。两柜、四柜、八柜分别沿官方 Spine 档位 4、8、12 台核算；每组 Leaf 最多两柜，奇数规模末组按实际一柜端口和带宽计算。实际型号不足时报告缺失，不创建设备。超过八柜属于项目适配，需复核上联层和跨柜容量。工程输入进入生成前先以当前草稿发起设备需求核查，结果留在设备需求区供用户调整或确认继续，AI 解释缺席时保留确定性结果。 [NVIDIA 双平面规划](https://docs.nvidia.com/enterprise-reference-architectures/nvl72-ai-factory/latest/network-logical-architecture.html#compute-node-east-west-fabric-table)
- 跨 SU 按同一网络组、同一平面的端接构建 Leaf→Spine→Core 后再下行的路径，使用源接入、共享链路和对端接入的最大流。逐 SU 容量与连续、交替两种 SU 分组的并发切面分别核查。这些结果表示对应流量分布的规划物理上界。
- 存储的 `minimum_host_gbps` 是每主机合计接入线速。可选 `aggregate_read_gbps` 和 `aggregate_write_gbps` 是整个存储网络组的并发需求，单位均为 Gbit/s。聚合目标沿有效规划、固定 CMDB 存储规划和 Fabric 消费输入传递。未设置聚合目标时只核查主机端接，已有外部存储在接入容量待确认时保留目标与核查缺口。存储侧文件系统吞吐须单独验证。 [NVIDIA DGX B300 存储规划](https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-b300/latest/storage-architecture.html)

#### 工程输入核查与参考选择

Kickoff 1.40.0 在已有设备需求核查响应上增加 `compute_networks`、`effective_network_requirements`、`effective_storage_requirements` 及核查条目对应的修改入口。读取当前工程输入时，先按所选产品和型号修订、形态、网络组及明确的技术／架构意图匹配参考。组级架构选择优先于项目级默认。核查响应不保存输入；未设置的值在现有工程约束中预览，正式生成沿所用方案保存有效值。

AI 自动生成与核查复用参考匹配。所有计算组都有适用的已知参考时，沿这些参考进入确定性定容，AI 补充证据、端口模式建议和工程取舍。尚未得出唯一参考的组回到当前计算网的型号、技术与架构设置。知识检索按识别出的参考、模式和实际组规模组织，RAGFlow 只补入草稿固定知识包允许的来源修订。不同网络组保留独立端口和容量预算。已有手动方案以及历史生成版本沿原可追溯入口保留。

### 17.6 按网络组确认实施输入

Kickoff 1.36.0 按计算组保存 `compute_technology`、`compute_pattern` 和 `compute_reference`。项目级选项作为缺省，适用的型号参考补齐未明确的设置。网络预览、AI 建议和确认方案共享这些参数。匹配参考后，确认方案的有效计算约束也保留采用的技术、模式和参考，缺省值与显式输入均可核对。纯 CPU、管理及存储项目可提交空的 `equipment_profiles`。

已确定技术和模式的计算组始终返回有效设置。按型号端口容量生成、未匹配精确参考的组，其 `compute_networks.reference_id` 为空，`effective_network_requirements.compute_reference` 省略。参考专属的故障带宽和跨 SU 目标继续以匹配参考或项目输入为准。

InfiniBand 网络组的 UFM 设备由设备需求选用精确服务器型号，按既有 `purpose=fabric_management`、`role=fabric_manager` 字段登记。规划使用其型号登记的 IB 端口连接同组不同 Leaf 的可用端口，保留计算接入和上联的端口预算。IB 管理链路沿计算 Fabric 的端接成员入库，无 GPU Rail 分配。型号上的带外端口继续沿带外规划。

型号模板的 `shared-management-ipmi/` 标明管理与 IPMI 共用的物理端口。同组已启用带外接入时，该端口作为一条带外端接写入；仅有管理接入时可用作管理端接。独立的管理和 BMC 端口仍按各自用途布线。可选管理网卡由用户选择带该网卡的型号配置。

型号模板的 `oob/management/` 标明经带外网络接入的主机或控制器管理口。有此标记的设备仍可同时具备独立带内端口。存储设备的 `storage/peer-…/` 只用于明确有成组布线要求的型号。同组端口接同一交换机笼口的拆分通道，各组接不同交换机。物料按实际路径和所选拆分组合统计。

多网络组的 AI 建议按网络组提出参考架构。旧版项目级 `switch_models` 建议没有网络组身份，在多组场景不参与选型与数量计算。生成器以各组已选型号及明确端口计算所需设备。

- 计算链路的物理技术 Ethernet 与计算接口的 RoCE 用途分别随确认数据保存。Fabric 0.31.0 以固定端接、平面和用途生成配置目标。明确选择 Ethernet 的范围及独立 OOB 不生成 RoCE 目标。仅有 InfiniBand 计算端接的交换机不纳入以太网 Loopback 补录。
- 存储 `link_gbps` 表示设备侧前端，`host_link_gbps` 表示主机侧，后者省略时沿用前者。项目自建的私有后端使用 `backend_link_gbps`、`storage_backend_switch` 和独立计划端口。Fabric 按同一项目版本读取前端意图和后端成员。私有后端不继承前端 RoCE 配置意图。外部托管的后端按业主交接范围处理。
- 同一存储前端有不同接入线速时，按组内已选设备、实际端口需求和已选交换机分配拆分模式。原生速率所需端口保留，已指定的模式优先。分支总成匹配两端连接器、分支数、单分支速率和规划最大走线长度。同一物理笼口的共享采购项只计一次，未使用的分支不产生计划连接。
- 整柜的光模块散热要求可按完整父端口模板路径登记。展开托盘保留该要求，规划拆分子口仍按物理父口匹配。原生 800GbE 使用匹配的单个 800G 光口，双 400G 光口沿其实际拆分模式使用。光模块适配仍受已发布型号证据和项目固件条件约束。
- Kickoff 1.59.0 的工程输入核查按设备组、端口规格和实际规划对端返回 `optic_profiles`；`optic_choices` 可以按返回的键指定发布修订。缺省自动选型。直接光纤和已登记的被动分路总成遵循端口壳型、协议和通道规则。修改模块后沿同一规划输入复算光学物料，路由与采购长度仍由落位后计算。
- 被动分路光纤沿目录 `optical_splitter_profile` 引用两端已发布光模块的精确 Revision 和组合距离上限。一个物理笼口使用一种光学配置，每个在用 MPO 出口按其最长规划支路独立选购。同一出口的各条 Connection 共享总成键、目录修订和毫米长度；端点光模块按父端口写进资产预期配置。实际设备的光模块与固件资格仍由实施核查。
- 差额接口的 `planning_findings` 来自固定 Revision 对应的已确认方案。地址由 Fabric 补录，规划缺项按原方案提示。只有带外端接的计算交换机仍缺计算连接，也不因计算设备角色被选为 Ethernet 路由目标或要求填写 Loopback。明确的路由角色和已确认的路由意图仍按适用范围处理。旧快照没有族标签时沿用原连接口径。
- 跨 SU 的网络上界、可达对端实际接入与端到端上界分别返回。超售检查以实配双侧可承载的业务量为基准，规模不对称与网络链路不足各自核对。

[Kickoff OpenAPI](../openapi/kickoff.yaml) · [固定规划契约](KICKOFF-CMDB-PLANNING-CONTRACT.md)

### 17.7 Fabric 对固定组网结构的读取

Fabric OpenAPI `0.32.0` 的 `POST /fabric/plan/scopes` 优先使用固定端接的 Fabric ID、用途和计算 Plane ID。存储前后端保留独立范围。同名 Fabric 按 ID 分离，缺少新身份的历史输入沿原端接和用途读取。旧范围的已保存方案使用原版本与原范围键展示。仅有真实带外端接、无独立计算规划证据的旧通用 Leaf／Spine 保留为实施设备，排除空计算范围。确有规划角色或平面且等待接入的设备保留自己的计算目标。

Fabric 的 `POST /fabric/plan/review` 可返回以下固定事实，使用本次范围的端接成员。

- `compute_segments` 按 Fabric、Plane、SU、Rail、Pod 和技术统计登记端接。交互仅在用户打开平面故障域时读取同一 Revision 的 CMDB `compute_planes`，查找相同 Plane ID。
- `planned_bonds` 根据当前端接选中 Bond，再读取该固定 Revision 中发布范围授权的同一设备、同一 Bond 的成员。跨网络范围的对端参与覆盖核查，配置目标仍按当前范围取值。
- `breakout_targets` 按设备 CI 和父口归并，保留型号修订、登记模式、各子口 CI、对端 Port CI、Connection ID 和登记速率。多模式表示同一父口的规划冲突。明确模式及通道同时存在仍需以实测端口完成命令绑定。只有登记为原生口的固定端接速率可补入现有候选，显式配置值优先。
- `oob_uplinks` 仅对有最低上联对端要求的带外接入设备计数。回执保留同组上游设备和连接 ID。多个物理口到同一设备计作一个对端。
- `storage_networks` 复用消费 Release 的 `storage_network_handoff`。Kickoff OpenAPI `1.37.0` 可附带 `mode`、`minimum_host_gbps` 和 `minimum_member_count`。共网可仅有共网模式和约束，保留同一物理连接和不同逻辑用途。旧版发布缺少可选字段时，从同一 CMDB Revision 已确认且无冲突的网络组规格补读。端接速率、存储产品和协议保持原确认值。

### 17.8 固定 SU 容量与拆分实施

Fabric OpenAPI `0.33.0` 的方案审查可返回 `compute_capacity`。容量来自同一 Release 所引用且已提交到同一 CMDB Revision 的选定生成方案，按网络组和平面对照。返回 SU 的规划节点数、参考规模、接入与 Leaf 上联速率，以及有计算结果时的跨 SU 单向容量上界、对端接入、超售比下界及可达 SU 数。缺少相同提交版本时字段留空，端接结构仍按固定 CMDB 读取。

固定端接的线速随对应 Port CI 补齐。Cumulus 5.16 父口模式取固定型号目录与规划通道，命令使用实际已识别的父口 CI。存在相抵触的固定父口或相邻笼口用途时，由编制定位对应端口。初次拆分目标只配置父口模式。重新发现后才以真实子口证据编译该通道的速率和其他设置。原命令工件继续按其冻结的 Port CI 执行和回采。 [Cumulus 5.16 交换端口文档](https://docs.nvidia.com/networking-ethernet-software/cumulus-linux-516/Layer-1-and-Switch-Ports/Interface-Configuration-and-Management/Switch-Port-Attributes/)

失败的 Cumulus 引导可对当前输入下的单设备重新发起。重试固定原纳管档案版本、设备身份和管理地址，生成新批次和签名工件。Kea 对该 MAC 更新本次启动路径，原失败记录可查。


### 17.9 独立存储连通与设备预检

Kickoff OpenAPI `1.41.0` 的 `POST /kickoff/interactive/network-preview` 可在每条存储示意链路的 `compatible_speeds_bps` 返回两端已选型号的登记速率交集。主机侧和阵列侧分别核算，未能确定时省略字段。推荐值不覆盖项目明确输入，已登记速率也不能证明接口用途或固件配置。

独立存储使用实际已选交换机、预留端口和兼容线速生成交换机间端接。同一存储组的互联沿既有 Storage Fabric / Plane 和规划端接入库映射处理。只有已配对的物理端口参与计算。已登记项目内阵列或已确认外联为目的地，逐主机核算可达性、可达对端数量及接入线速。聚合上界仍按物理图计算，主机覆盖不完整时返回部分覆盖。物理可达、转发配置、故障域独立性及存储吞吐各自验收。

参考架构档位与已选设备端口定容分别显示。超出 GB300 Enterprise Spectrum-X 详细档位时标为项目定容待复核，末档 Spine 数不外推。InfiniBand 的 UFM 优先在保留同 Rail 余量的计算分组接入。预检审计记录固定知识包、RAGFlow 检索计数、纳入与过滤原因。AI 回退到确定性参考时保留检索回执和模型失败分类。


### 17.10 整柜存储与计算交换层的端口预算

已选整柜型号的存储链路需求按具备该用途的成员设备计算，再乘柜数。主机和阵列线速各自参与交换机拆分选择。含 UFM 的 InfiniBand 同步计算管理端口与 GPU Rail，已选增配 Leaf 仍归入原 SU／Rail，连接成员继续以真实端接记录。

双平面的 Spine/Core 定容按各平面独立预算。Spine 需同时承担 Leaf 侧与 Core 侧的端口需求，Core 以项目要求的跨 SU 容量计算。设备数量不足时按同平面 Leaf 需求分配剩余端口，保留不足项，并将补充数量指向设备需求。变更沿当前确认和发布流程进入固定版本。

规划存储专题允许同一固定知识包中的已批准产品来源。检索保留来源版本、引用和过滤口径，存储参考证据独立于计算架构依据。当前专项推荐覆盖 DDN AI400X3 和 VAST DASE。索引暂缺时使用同一知识包已发布的文档片段。VAST 客户端接入和内部 NVMe Fabric 的接口、线速与用途分别核对。

### 17.11 采购信息与工程方案判定

Kickoff 1.42.0 使用已选设备及其型号能力进行交换机定容、端口配对和布线路径计算。设备组的 `procurement` 保留为历史记录。网络范围的 `existing_switches_only` 限定为当前已选型号与数量，避免给出增配建议。计算组的剩余设备仍可按本期端口需求登记为备件。

方案核查按实际端接、端口速率、落位、路径和电力评估。线缆型号按每条路线的适用规格及标准长度选择。目录缺项在线缆规划供人工核对。采购总长、SKU 和待选数量继续保留在结果字段中。

### 17.12 本期工程方案

工程输入的网络推荐先从本组 BOM 和精确型号配置构造检索目标，再在草稿绑定的知识包内复核适用参考。新草稿使用当前已发布知识包。RAGFlow 提供批准来源的命中片段，网络架构 Skill 从有证据的参考中确定推荐顺序。Go 使用可执行规则和本期库存分别核算候选。无适用证据时返回当组缺项。有证据但库存不足的参考保留具体差额。多个可用接法独立预览。用户确认的稳定候选 ID 和接法进入规划求解。

GPU 计算、CPU 与主机带内、独立存储和带外采用各自的用途和端口预算。带外候选使用登记的管理端口。DDN/VAST 的专项证据只对应相关产品及适用平台，实际端口模式、线速和拓扑由项目选定的型号及物理端接决定。

用户只选计算网候选。每个候选的预览同时返回同组通用带内、存储和带外链路及各自的参考证据；相关型号、速率和用途沿正式生成的规则计算。项目缺条件时保留参考及原因，推荐位置优先给可确认的设计。生成重核草稿选定的候选 ID、当前设备和固定知识包，纯 CPU 可按通用接入直接生成。画布显示的兼容线速是端口能力，施工对端与标准线缆以生成记录为准。

Kickoff `1.58.0` 按本期服务器型号修订、服务器或整柜形态、网络组、计算网络技术、端口模式及已选交换机匹配 NVIDIA 参考架构。RAGFlow 在草稿绑定的已发布知识包中按适用参考分别检索。AI 可引用获准章节；SU 大小与物理端口配对由版本化规则决定。缺少型号能力、物料或来源支持时保留对应核查结果。

Kickoff `1.63.0` 的 `network-preview` 保留原链路数组。在 `compute_access` 增量返回 `compute_architectures`、`effective_compute` 和 `effective_compute_requirement`。候选与生成器共用型号、端口模式和同组计算交换机的匹配规则。预览使用实际设备数量与生成器基准选项；线速仍表示目录中两端能力。选中候选后，只有确认才将参考 ID、技术和模式一起写入本组工程输入草稿。规划结果继续通过生成版本和选中方案写入固定 CMDB Revision。Fabric 消费固定发布。

Kickoff 1.67.0 在同一网络预览接口接收 BOM 已采用后的有效草稿。计算候选返回稳定选型 ID 和各自的有效设备组、端口速率预览与发现项。未满足库存或型号条件的参考可给出有条件建议。用户确认沿草稿保存计算架构 ID、参考、技术、模式及适用的接入接法。生成器按发布型号与当前草稿重核身份和可行性，确认的接法沿同一规划版本交给现有集中核查及发布流程。历史没有选型 ID 的草稿沿用原有参考方案生成规则。
Kickoff 1.68.0 在同一预览返回 `effective_storage_requirement` 与带内／存储的 `architecture_evidence`。显式组设置优先，BOM 驱动的默认值按正式生成使用的同一规则求得。独立存储按组内已发布设备和交换端口计算设备侧和主机侧线速，兼容 InfiniBand 时保留 InfiniBand 事实，融合接入要求端口模板明确允许共网。CPU 与管理节点沿带内角色生成，BMC 沿带外角色生成。链路实际对端、容量及指定 Bond 成员沿现有规划记录发布。单侧型号或容量不足沿工程输入核查回报。

Kickoff 1.69.0 的参考输出附带 `hardware_family` 与 `reference_track`。只有可执行参考、精确型号和实际端口进入自动接线。文档参考缺可确认的网络 SU 时以 0 表示待核对，仅用于推荐界面。选定参考证据按当前草稿冻结知识包解析。 [硬件矩阵](../../docs/knowledge/HARDWARE-REFERENCE-MATRIX.md)

Kickoff 1.70.0 在计算网候选增加可选的 `reference_sizing`，用于 Rubin NVL72 NCP Spectrum-X 的定容和画布。字段覆盖参考文档及页码、设备实现、整柜／SU 数量、平面和 Rail 数、交换机需求与在库数量、单 Lane 速率及 Shuffle 要求。施工接线核对通过且候选可确认后，逐回路端接继续沿原规划提交链路进入固定 Revision。Fabric 读取正式发布的端接、平面、Rail 和实施范围。 [定容规则](../../docs/knowledge/RUBIN-NCP-SPX-RULES.md)

Kickoff 1.71.0 的生成结果保留 `compute_reference_choices`。同一输入版本、型号和知识包下计算出的参考选项可在集中核查重开，`tray_lanes` 随参考定容提供 Plane／Rail 到 GPU、CX9、OSFP、MPO 和 Lane 的坐标。NCP 参考变体提供 200G 端口拆分能力，默认光模块仅对参考模板中的精确端口和适用型号生效。可施工性仍由真实物料、端口与光路验证。融合南北向网络独立核算，第 42 页的两层 4 SU、参考 32 SU 分别记录，超出参考范围保留设计缺口。 [NVIDIA CVT 端口描述](https://networking-docs.nvidia.com/cablevalidationtool/2.1.1/troubleshooting-matrix) · [型号发布回读](../../keel-v2-master-spec/04-cmdb/catalog-seed/spectrum6-rubin-publication.json)

Kickoff 1.72.0 从已选八平面托盘配置和同组交换机库存生成逐端口参考接线，并随选中的候选分页读取和导出。每条 `reference_circuit` 固定双端设备、端口路径、Plane、Rail 和 SU，状态为 `optical_path_required`。其数量计入 `reference_connection_count`。光路验证后的施工记录计入 `connection_count` 并沿固定 Revision 交接。SN6800-LD 的 `native-channel` 表示物理 MMC 笼口内的原生光通道，现场 NOS 接口名继续由项目证据绑定。 [SN6800-LD 端口规格](https://networking-docs.nvidia.com/sn6000hw/nvidia-interconnect-for-spectrum-6-based-ethernet-switches)

Kickoff 1.73.0 的 Rubin NCP 定容返回 `nvlink_domain` 与 `southbound`，分别区分每柜 NVLink 6 参考域、BlueField-4 南北向参考及现有 Spectrum-X 柜间端口预算。页码随事实返回。候选的证据可用 `origin` 区分 RAGFlow 实际注入与同包已发布文本。向量检索按 NVIDIA NVOnline #1151654 对应的知识来源修订限定，使用审核过的分主题规则索引。现场硬件、线缆与交付事实仍按项目实证记录。

Kickoff 1.74.0 在同一候选的 `evidence` 返回可选的 `original_revision_id`、`original_chunk_id`、`page` 与已审核摘要。页证据按当前计划固定知识包、官方文档编号、原件 SHA-256、页码和页内定位核对。`origin=ragflow` 表示向量检索在此来源修订命中该摘要，`published_pack` 表示使用包内已批准材料。参考匹配按设备型号、配置变体、网络组与规模进行，CPU／存储／管理设备沿各自的接入规则展开。

Kickoff 1.75.0 的网络预览与集中核查共用固定知识包和整柜型号修订。候选和选定方案中的 `assembly_wiring` 按设备组给出端口、对端、每柜数量、本期数量和 bps。随柜物料带 `included_material`，单独计数。第 16 页的柜内管理口、行尾电源架 BMC 和柜外管理上联各自有明确归属。计算网候选的 `reference_sizing` 同时给出 `planes_per_switch`、`lane_radix_per_plane` 与 `optical_technology`。参考 Lane 可携带 `connector_path_a`、`connector_path_b`。只有直连且双端连接器各自对应唯一对端时给出 `optical_span_key`；需要 Shuffle 的通道保留两个出口坐标。光模块与光缆需求记录标为 `reference_requirement`，模块按占用笼口计、直连线缆按连接器对计。有 SKU、适用端接与施工长度依据的实体线缆单独计数。候选的可选 `recommendation` 提供本项目取舍、证据 ID 和来源修订。用户选择的架构与本期设备、端接、物料共同生成。

`reference_layout` 记录文档只确定架构时的编号、页码、层数、平面数和适用规模上限。NCP #1151654 第 9 页支持最多 14 柜的双平面、两层 Spectrum-X 方案，14 柜也可比较有据的八平面实现。选定的 `compute_architecture_id`、参考及模式进入本期生成版本。施工端口配线单独核对每个计算目标的双平面接入、Leaf 本平面上联及实物光路。`reference_connection_count` 只统计已生成的参考 Lane；`connection_count` 统计规划端接。带内／存储／带外按已发布端口分别统计。

规划检索在固定知识包中分别查参考架构定容和逐端口接线。接线查询覆盖笼口、拆分、Rail／Plane、适用的 Shuffle、Leaf／Spine。已批准片段保留来源修订、检索回执、定位坐标及引用窗口。相同片段共享引用。当前生成器的可执行范围以版本化接线规则及发布的设备型号为准。

跨 SU 共享容量检查使用该网络组实际端接记录中的平面 ID，按平面分别核算连续和交替 SU 分区。双平面的 A／B 缺端诊断仍由双平面规则提供。多平面物理生成需要实际设备端口、通道到 Plane／Rail 的映射、无源器件的双端口与内部通道对应、上联布线以及明确的线缆／模块型号修订。NVIDIA Vera Rubin Enterprise 与 NVOnline #1151654 各有自己的硬件和布线范围。CPO 内置分路按精确设备与固件证据处理，目录中的 MMC 笼口数量只表示物理连接位置。

| 设备与计算网络 | 官方 SU | 接线与核查口径 |
|---|---|---|
| DGX H100、H200、B200 SuperPOD · NDR | 32 台服务器 | 每节点八条计算 Rail。规划有 UFM 时按其实际端口占用核算。[H100](https://docs.nvidia.com/dgx-superpod/reference-architecture-scalable-infrastructure-h100/latest/network-fabrics.html) · [H200](https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-h200/latest/network-fabrics.html) · [B200](https://docs.nvidia.com/dgx-superpod/reference-architecture-scalable-infrastructure-b200/latest/abstract.html) |
| DGX B300 SuperPOD · Spectrum-X | 64 台服务器 | 双平面，每节点 16 条 400GbE 接入。[架构](https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-b300/latest/network-fabrics.html) |
| DGX B300 SuperPOD · Quantum-X800 | 72 台服务器 | Q3400-RA，每节点八条原生 800G XDR。[Table 3](https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-b300-xdr/latest/dgx-superpod-architecture.html) |
| HGX H100／H200／B200、HGX B300 Enterprise | 4 台服务器 | 32、64 台部署图对应 8、16 个 SU。按适用产品使用对应 Rail 与端口。[H100/H200/B200](https://docs.nvidia.com/reference-architectures/hgx-ai-factory-h100-h200-b200/network-logical-architecture/) · [B300](https://docs.nvidia.com/reference-architectures/hgx-ai-factory/network-logical-architecture/) |
| DGX GB200 NVL72 SuperPOD | 8 个整柜 | 归属按柜核算，机外端接定位到计算托盘。[GB200](https://docs.nvidia.com/dgx-superpod/reference-architecture-scalable-infrastructure-gb200/latest/dgx-superpod-architecture.html) |
| GB300 NVL72 Enterprise Spectrum-X；DGX GB300 SuperPOD Quantum-X800 | Enterprise 每 SU 1 柜；SuperPOD 每 SU 8 柜 | Quantum-X800 每个计算托盘四条 800G Rail，按对应交换机料号匹配。[Enterprise](https://docs.nvidia.com/reference-architectures/enterprise-reference-architecture-overview/design-tenets/) · [SuperPOD](https://docs.nvidia.com/pdf/dgx-spod-gb300-ra.pdf) |

每套方案按 `generation_id + solution_key` 独立定容、落位、生成端接和物料。多组项目逐组比较，替换其中一组时保留其余组的基线。用户检查的设备组取自 `effective_device_groups`，历史单方案可沿用 `matched_groups`。设备、SU、端接、线缆、备件、Excel 和确认入库均沿当前方案键读取。确认入库以 `staged_solution` 固定选中结果。

`compute_units[].reference_nodes` 和 `planned_nodes` 记录正式参考容量与本期实配数。物理接线块单列在 `effective_network_requirements[].access_group_nodes`。可选的 `access_wiring` 由生成器写入。NDR 的 64 台部署包含两个 32 台 SU。UFM 占用按实际端口核算，官方 4 SU 档位为 127 台 DGX。

| 计算网接线选择 | 硬件依据和取舍 |
|---|---|
| DGX H100／H200／B200 小规模 NDR，`basepod_ndr` | 2–8 台且项目有两台适配 QM9700 时，核算每台交换机的节点接入、ISL 和项目已选 UFM。每个节点四条 400G 连每台交换机，双通道 OSFP 的子通道接同一个对端。选用该接法保留项目的 SU 记账，2–8 指 BasePOD 部署范围。可用端口不足时，在集中核查显示所需和可用数量。[NVIDIA BasePOD 表 1、表 2](https://docs.nvidia.com/dgx-basepod/reference-architecture-infrastructure-foundation-enterprise-ai/latest/reference-architectures.html) · [节点接线](https://docs.nvidia.com/dgx-basepod/deployment-guide-dgx-basepod/latest/network-overview.html) |
| DGX B300 Spectrum-X，`paired_rails` | 单 SU 仍是 64 台。工程接线可按 32 台组成一个物理块，每块 A、B 面各四台 Leaf，同面 Rail 1/5、2/6、3/7、4/8 成对接入。依据为项目 CA2 工作簿两套端接及 HGX B300 接线参考。页面标注为工程接线。默认 DGX 64 台同 Rail 接线采用其自身参考。前者缩小单 Leaf 涉及的节点数，单个受影响节点会损失两条同面通道。跨接入块同 Rail 需经过 Spine。[DGX 64 台参考](https://docs.nvidia.com/dgx-superpod/reference-architecture/scalable-infrastructure-b300/latest/network-fabrics.html) · [HGX 双 Rail 配对](https://docs.nvidia.com/reference-architectures/hgx-ai-factory/network-logical-architecture/) |

`compute_access_review[]` 的单位由 `node_kind` 指定，可以是服务器或计算托盘。每个 `leaf_failures[]` 列出在单台 Leaf 故障时损失分布相同的一组 Leaf。按每台独立删除其入边计算失联数、降速数，以及受影响节点各自损失和剩余的单向 Gbps。最严重情形先按失联数、再按降速数排序。`critical_uplink` 给出单条上联损失占本 Leaf 总上联比例最大的一例，包括 Leaf 和 Spine 双端口及剩余单向容量。这些指标描述规划线速，实测吞吐及作业中断取决于实际实施和负载。


#### 网络推荐页的方案与端口预算（Kickoff 1.77.0）

工程输入页将完整机房和 BOM 草稿交给原有 `POST /api/v1/kickoff/interactive/network-preview`。项目上下文保留已选型号修订、整柜成员、端口能力、各类服务器和交换机、线缆和光模块。计算网候选按所选网络组求解。显式分开的网络组各自定容，其他组的库存不能计作本组可用设备。

- `compute_architectures` 返回有资料支撑且接法、故障影响或光路实现有区别的选项。`recommended_architecture_id` 是当前推荐。只有结构依据时，`documented_layout` 可展示文档确认的层数、Plane 和适用范围，`architecture_missing` 说明尚不能确定的接线。
- `project_fabric` 挂在 `compute_access` 项上。它记录项目适用的融合网参考、来源修订、页码、SU 数、层数和共享交换层。`demands` 按设备组、成员型号修订、端口路径、用途、数量和单向 bit/s 记录。`pools` 按设备组、型号修订、分区、层级和适用的 Core 组记录交换机数、端口数、上下联带宽及需增配的台数。每条交换层上联在其直接上一层占用一个下联。整柜带外接法与随柜物料由 `oob_access.assembly_wiring` 给出。
- `ready` 表示项目库存满足本次融合网定容。`additional_equipment` 返回能组成方案的型号与增配数量，用户仍可选择计算架构。`insufficient` 和 `outside_reference` 保留可核对的计算网和已知端口，省略项目推荐 ID。文档 Lane、型号端口能力、预算端口和可施工物理端接分别计量。预览请求只读。

#### 推荐确认、落位与线缆（Kickoff 1.78.0）

用户选择网络方案时，页面将候选的 `confirmation` 原样写入本网络组的 `network_requirements[].confirmed_design`。生成结果在 `effective_network_requirements` 保留同一份确认内容，包括架构 ID、知识包修订、原文修订、证据位置、设计摘要以及该组适用的融合网端口预算。生成器用本项目型号和数量重新展开已确认的方案。改变桥架路径和机柜容量会重新计算物理结果。改变会影响所选方案的设备或端口预算，需要重新确认。

DOC1151654 第 38 页给出参考立面。适用机型可使用参考 U 位作为规划候选；型号修订中的装配、项目指定位置、可用 U 位和机柜供电容量参与实际落位。采用参考立面时，工程属性的 `location.planning_placement_basis` 或 `location.planning_rack_height_basis` 标为 `reference_sample_p38`。走线采用端点实际规划位置、可用路径、机柜进出线和预留量。线长估算范围与选中的目录标称长度分别记录。缺少可匹配物料时保留原连接。参考 Lane 与具备两端的物理连接分别计数。

### 17.13 设备规划功耗

Kickoff 1.45.0 在设备需求核查和生成结果中返回按设备组和固定型号修订记录的 `power_estimates`。两处沿同一计算规则取值。设备组显示每台或每整柜的功耗、组数量、参考值和估算系数。已核实的整机最大功耗直接用于规划。缺少该值时，使用型号已登记的厂商规划参考值。只有典型值时以 `design_power_factor` 放大，缺省 1.25。旧输入的小于 1 的系数按 1 使用。型号缺少上述可用功耗时，核查提示补充型号数据。

机柜的供电预留与设备估算分别计算。扣除机柜预留后的容量再与本期设备需求比较，设备估算保留工程规划口径。旧版设备组手填功耗在草稿读取时剔除，重新生成仅按型号和全局估算系数核算。

交互式开局的上游分区总容量选填。已登记的全机房供电分区沿 `facility_groups[].rack_keys` 跟随机房柜位，`available_w` 和 `available_after_failure_w` 保留用户确认的值。独立分区沿明确登记的成员。缺少上游容量时仍可按单柜上限规划，集中检查提示未确认的供电范围。新增柜位的单柜功率需填写现场值。

### 17.14 交互式开局的网络实施交接

Kickoff 1.48.0 将已确认入库方案的 `compute_networks` 和 `storage_networks` 随 network_input Release 交接。计算组保留选定技术、参考架构及可选的 `spine_required`。该值由生成端最终采用的拓扑决定。旧 Release 缺失的参数从同项目、同 CMDB Revision 的已入库方案读取；旧方案没有声明 Spine 需求时，仅有对应组的上联容量证据才触发上联要求。

Fabric 0.38.0 的方案核查按组返回计算网络及当前选择范围的 `roce_port_ids`。计算组和专用存储前端的 RoCE 目标沿已确认技术、网络组和实际规划端接选择。已选 Spectrum-X 双平面无损计算方案随 Release 发布 `roce_mode`，Fabric 直接编译为设备目标。旧方案或未声明模式的存储方案由实施人员确认实施参数，Cumulus 的全局 RoCE 命令作用于交换机。方案中的端口集合描述规划覆盖。IB 原生回读按稳定端口 ID 对比协商速率和逻辑状态，报告未采集或偏差。

### 统一实施参数与服务器端对照

场景准备的实施参数按项目、部署及已入库规划版本保存。编辑请求带所读的参数修订；保存产生新修订。已发布的网络与装机输入分别固定该修订。已创建批次默认使用建批时的目标。Provision 可为同一固定 CMDB Revision 的原批次采用新的正式装机输入。原目标 CI、镜像、引导及已执行任务保留；新采集、预览、实施和交付核对使用所采用的配置发布。旧发布的预览不能提交为新发布的命令。

| 字段 | 所属对象与使用方式 |
|---|---|
| cmdb_revision_id、revision_id | 规划快照与已确认参数版本。Fabric 因备件产生的派生快照沿同一导入回执关联。 |
| networks | 按用途及网络组记录已确认 RoCE 模式、PFC 优先级、ECN 开关与可选的 traffic_mark（DSCP 0–63 或 PCP 0–7 映射到优先级 0–7）。Fabric 0.39.0 的 Cumulus 适配器生成设备全局分类和 trust 命令；Provision 0.12.0 对已绑定的主机物理端口预览、执行及回读 DCB 映射。可选组取自正式规划。 |
| host_networks | 按网络组补定 MTU（字节）、Bond 名称及模式、VLAN ID。已确认的端接成员来自固定快照。addresses[] 中 asset_id 和 attachment_id 指向主机与连接或主机所属 Bond，cidr 为主机地址，gateway 可选。源路由的 route_table、rule_priority 成对设置，source_cidr 可指定包括主机的源网段，省略时仅匹配单机。每个下发目标只含本机地址。 |
| host_settings | 装机输入按项目、设备角色、CI 依次解析运行版本、时区、服务和精确包版本。运行版本可填精确字符串，纯数字版本支持含端点的 min..max 及单边范围。安装包实施使用精确包版本。网络输入只投影网络侧参数。 |
| host_links | 装机配置按主机 CI 固定连接 ID、两端物理端口与对端 CI、网络组、SU、Plane、Rail、线速（bit/s）、Bond 身份和成员数。设备详情按目标单独读取。 |
| approved_settings、selected_changes | 装机目标携带已确认的逐机配置。实施按原预览的目标 ID 和差异项序号选择，执行后由同一主机重新采集。 |

**Kickoff 1.53.0、Fabric 0.41.0、Provision 0.18.0 的交接语义**

- Fabric 导出的 RoCE 配置引用固定范围的方案修订、设备及配置档案。候选来自与该范围及已分配交换机物理端口相符的规划连接。工程师可将它用于同一用途和网络组的共享参数。交换机单池缓冲保留在 Fabric，服务器继承对应的无损模式。
- `pfc_priorities` 保存 0–7 中明确启用的档位，旧单值 `pfc_priority` 继续可读。未列出的档位保持原配置。ECN 开关独立保存，主机使用明确的流量映射优先级，单一 PFC 档兼容历史行为。多档且无适用映射时保留意图，并在需要实施 ECN 的端口指出待补档位。
- 地址、VLAN、MTU 与主机所属 Bond 以主机 CI、网络用途、组及稳定附件 ID 关联。共享带内的存储前端沿存储用途实施。带外管理、原生 IB、私有存储后端具有独立语义。已发布的主机 CIDR 表示目标设置；正式分配需要 CMDB IPAM 修订，现场生效需要逐接口回读。

## RoCE 协议版本与验收

已确认计算或存储网络选择 `roce` 时，新发布的网络目标携带整数 `roce_version: 2`。CMDB 在对应规划连接固定 `planning_roce_version`，Topology 的 `planned_rocev2_links` 统计这些规划记录。历史 Planning Revision 保留原始记录。PFC、ECN、MTU 及无损策略依各组已确认的参数实施。

Fabric 依据已发布网络目标选定 RoCE 交换机端口。Provision 由稳定端口和永久 MAC 对应实际 HCA、端口及 netdev，分别核对 v2 GID 与 RDMA CM 默认模式。通信验收保留两端选定 GID 及 RDMA／NCCL 实测结果。原生 IB、普通 Ethernet、带外及存储私有后端沿用各自规划。

### 服务器实施与装机镜像

Provision 0.23.0 的命令预览按目标、阶段和轮次读取确认方案。带 `target_id` 和 `stage` 的预览返回实际 Flows `script.content` 及 `artifact.input_json`，后者为该主机 apply／verify 使用的工程输入，可按操作类别定位源文件和输入行。新方案的包版本、网络接口、地址、路由、RoCE、数据卷和 Post 参数保留实际类型。发布早于此版本的方案沿用原执行脚本和参数编码。已确认的值随方案固定，允许采集到的端口证据补齐绑定。预览令牌变化时读取最新输入。运行、派发、boot ID 和连接凭据在执行时绑定，大输入依 Flows 传输预算压缩。脚本文件的 SHA-256 与整份方案的确认令牌分别返回。[Provision 命令预览](../openapi/provision.yaml) · [Flows 批量执行](../openapi/flows.yaml)


Provision 0.19.0 的批次详情在目标上返回 `image_architecture`。工作台 `targets[].architecture` 读取同一目标冻结的镜像配置。软件包目录按目标架构筛选，APT 使用 amd64 或 arm64；混合批次按主机分组。软件包以发行版、架构、包名、精确版本和签名索引中的 SHA256 定位。

Kickoff 1.54.0 的装机发布可持有多个地址域的 `ip_plan_revision_ids`。Provision 按服务器 CI、稳定的 Ethernet 或 Bond/VLAN 附件和地址族预览地址，确认后记录地址域的固定分配和对应目标采用的装机 Release。单条已发布 CIDR 可以使用项目中唯一对应的前缀。多域歧义和地址不足返回受影响的目标。PXE 临时租约与已预留的业务地址独立。

Provision 0.22.0 的方案编制在本服务器组、本网络用途与网络组、本地址族下预览。`address_scope` 先确定全部附件，再分页。已发布 CIDR、正式 IPAM 分配及注册网关参与分配；已有明确 Fabric 和 VLAN 时，可继承同组同用途同 VLAN 唯一登记的网段。操作人员也可指定项目地址域和前缀，为特定 Plane 或 Rail 单独选池，或选定按 VLAN、Plane、Rail 或 Plane＋Rail 划分子网。平面和 Rail 名称本身不触发分段。

预览给出目标、连接／Bond、实际子网、原规划或拟分配 CIDR、源路由和容量缺口。完整范围的 `review.digest` 随方案确认。确认时重新核对可用空间，将相同的地址与接口、路由登记到正式 IPAM，并由目标采用装机发布；并发占用导致已预览结果变化时重新预览。预览和翻页均不创建子网或分配地址。网络命令消费该目标采用的地址，BMC 与产品私有存储后端留在原管理路径。 [Provision HTTP 契约](../openapi/provision.yaml)

Provision 为共享 IPv4 子网自动分配服务器地址时，以设备名称最后的完整数字段作为子网主机偏移。编号 `00035` 在 `172.16.6.0/24` 中对应 `172.16.6.35/24`。已有明确地址和分配优先，IPv4 点到点前缀以及 IPv6 沿用原有配址规则。编号对应地址已占用、已保留或超出子网时，该接口的预览返回冲突。命令工件使用确认后的 CIDR 和源策略路由。

CMDB 1.26.0 的接口状态观测及固定快照投影支持 `observed_cidrs`、`observed_routes`。空数组表示采集成功且结果为空，缺字段表示没有该项采集结果。RoCEv2 核验按实际 PCI 设备、网口、HCA 端口与该地址的 GID 类型回读。保留规划模型的 GPU 槽位引用及交换机端口身份，现场 GPU UUID、PCI 拓扑和 LLDP 邻居按实际回执展示。[正式字段](../openapi/provision.yaml) · [CMDB 工程事实](../openapi/cmdb-facts.yaml)

Provision 0.21.0 的装机批次可携带项目 `ssh_access`。Ubuntu 自动安装把公钥及带内管理 Netplan 写入目标系统。带内管理优先继承已确认地址，也可以从项目 IPAM 预留；无静态规划时沿用实际启动口 DHCP。现场脚本可在 `plan.json` 取得登录用户、公钥、管理 Netplan 和物理网卡探针。首启 `installed` 回报目标序列号、管理 IP、系统、内核，以及 `interfaces[]` 的永久 MAC、当前链路地址、PCI BDF、RDMA 设备和可观测的 LLDP 对端。使用项目 SSH 身份的批次完成主机密钥与登录核验后自动排入只读回采；同批同凭据可以共用一次 Flows 任务。每台服务器的安装尝试、现场回执和采集结果分别保留。

工作台 `targets[].discovered_nics` 与 `nic_bindings` 按目标和安装尝试消费，优先使用本次装机之后、序列号相符的完整回采。未回报、空清单、尚不能绑定和互相冲突均有独立语义。计算、带内和存储的端口依据规划永久 MAC、明确绑定的启动口、精确的 LLDP 设备与端口或工程师选择的本机物理口对齐；BMC 留给带外管理。规划 Rail、Plane、Bond、VLAN 和 CIDR 保留上游稳定标识和固定来源。非管理业务附件可生成按源路由规则及同网段直连路由；网关沿用项目输入。命令预览与实际下发共用逐机工件，自动解析仅填补此前缺失的现场 MAC。[正式请求与响应](../openapi/provision.yaml)

### 无源光配线后的交换机配置对端

固定规划连接包含完整无源光路径及确切型号通道映射时，Fabric 从原始起始端物理 Connection 查到通过面板后的配置对端。两端均在同一已授权交接范围时进入实施投影。原物理端接、分段成员、Plane／Rail 和采购键仍保存在 CMDB。型号预期和实施回采各自保留事实层。
