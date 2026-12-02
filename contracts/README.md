# Keel 契约唯一入口

契约正文集中维护在本目录。设计包保留产品和领域设计，并为旧路径提供引用入口。2026-11-16 的路径收口结果见第 5 节。

## 1. 正式 HTTP 契约

下表由 `./scripts/generate.sh` 从各模块正式 OpenAPI 的 `info.version` 同步。平台聚合的文档版本独立于各模块和 `/api/v1` 路由。CMDB 两个兼容入口随同生成。

| 模块 | 当前版本 | 唯一入口 / 正文 |
| --- | --- | --- |
| 平台聚合 | 0.1.0（聚合文档版本） | [openapi/openapi.yaml](openapi/openapi.yaml) |
| 平台基础 | 0.1.0 | [openapi/platform.yaml](openapi/platform.yaml) |
| 身份与 AI Provider | 0.2.0 | [openapi/identity.yaml](openapi/identity.yaml) |
| 项目 | 0.4.0 | [openapi/project.yaml](openapi/project.yaml) |
| CMDB / IPAM / 型号库 | 1.26.0 | [cmdb.yaml](openapi/cmdb.yaml) 为原有引用入口；[cmdb-facts.yaml](openapi/cmdb-facts.yaml) 为唯一字段/操作正文，禁止两边重复定义 |
| Kickoff | 1.54.0 | [openapi/kickoff.yaml](openapi/kickoff.yaml) |
| Fabric | 0.41.0 | [openapi/fabric.yaml](openapi/fabric.yaml)；当前实现与限制见 [FABRIC-API-BASELINE.md](FABRIC-API-BASELINE.md) |
| Topology | 1.23.0 | [openapi/topology.yaml](openapi/topology.yaml)，含固定 Revision 的多平面网络架构、工程维度矩阵、BioFabric 和实施中回采 |
| Provision | 0.19.0 | [openapi/provision.yaml](openapi/provision.yaml)；明确的启动 MAC 可随装机清单继承，基线按批次提交、逐节点自动回收，实际交付固定版本 |
| Flows / Auto Jobs | 2.12.0 | [openapi/flows.yaml](openapi/flows.yaml)；[已交付接入基线](FLOWS-API-BASELINE.md) |
| Lifecycle Comparison / Acceptance | 0.4.0 | [openapi/validation.yaml](openapi/validation.yaml) |

HTTP 请求/响应以正式 OpenAPI 为准。Markdown 是消费语义或设计说明，不能代替可生成的 HTTP 契约。`openapi/proposals/` 是未实施候选，不能作为运行时能力。

交付阶段状态与消费者边界统一冻结在 [API Contract Governance §14](governance/API-CONTRACT-GOVERNANCE.md#14-交付阶段状态与消费基线2026-11-16已批准)：规划可直接消费，生命周期不构成交付准入链，实际实施证据逐阶段富化。

## 2. 消费、字段与数据契约

| 内容 | 唯一正文 |
| --- | --- |
| Topology 五视图、项目范围、固定版本、聚合、成员与查询 | [TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md](consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md)；最终查询§12–17，Room空间扩展§14.2，交付状态§19／只读快照切换§20／实施中回采§30 |
| Rack 完整消费，当前0.4.0 | [RACK-CONSUMPTION-CONTRACT.md](consumption/RACK-CONSUMPTION-CONTRACT.md)；配套[599行字段字典](consumption/RACK-CONSUMPTION-FIELDS.csv) |
| Kickoff → CMDB 固定规划字段与关系 | [KICKOFF-CMDB-PLANNING-CONTRACT.md](consumption/KICKOFF-CMDB-PLANNING-CONTRACT.md) |
| Kickoff → CMDB → Fabric → Topology 网络交付消费 | [KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md §13](consumption/KICKOFF-FABRIC-NETWORK-INPUT-CONTRACT.md#13-当前-fabric-消费冻结2026-11-18) |
| 跨消费者 Release 载荷 | [cmdb-consumer-release.schema.json](schemas/cmdb-consumer-release.schema.json)；消费者边界以原治理与模块契约为准 |
| 生命周期比较与验收 | [LIFECYCLE-COMPARISON-CONTRACT.md](consumption/LIFECYCLE-COMPARISON-CONTRACT.md) |
| CMDB 数据库实现约束 | [CMDB-DATABASE-IMPLEMENTATION-CONTRACT.md](data/cmdb/CMDB-DATABASE-IMPLEMENTATION-CONTRACT.md)；是既有CMDB持久化约束，不是第二套模型 |
| 原始字段/规则起始表 | [canonical-field-starter.csv](data/canonical-field-starter.csv)、[asset-rule-starter.csv](data/asset-rule-starter.csv)；starter不是当前完整API字段表 |
| 通用资产载荷 | [schemas/asset.schema.json](schemas/asset.schema.json)；引用生成CMDB类型，不独立维护DTO |
| Kickoff 候选/资产/端接/连接/IP Schema | [schemas/kickoff/](schemas/kickoff/)；Skill候选Schema为[extraction-candidate.schema.json](schemas/kickoff/extraction-candidate.schema.json) |

## 3. 治理与原设计说明

- [API-CONTRACT-GOVERNANCE.md](governance/API-CONTRACT-GOVERNANCE.md)：兼容性、权限、Revision、Release、生成与验证要求。
- [ACTIVE-MODULE-API-INVENTORY.md](governance/ACTIVE-MODULE-API-INVENTORY.md)：操作覆盖清单；设计清单不等同于已交付状态，实际可调用操作以正式OpenAPI及后端为准。
- [CMDB API设计](design/cmdb/API-CONTRACTS.md)、[Kickoff API/事件设计](design/kickoff/API-AND-EVENT-CONTRACTS.md)：保留原章节、历史阶段和边界；不覆盖当前OpenAPI。
- [对象存储契约](design/platform/OBJECT-STORAGE-S3-CONTRACT.md)、[日志与审计契约](design/platform/PLATFORM-LOGGING-AND-AUDIT-CONTRACT.md)。
- [未来模块契约设计](design/FUTURE-MODULE-CONTRACTS.md)：保留其原始未来范围，不表示Fabric/Provision业务已实现。
- [CMDB可执行契约说明](openapi/CMDB-README.md)。

产品设计、Canonical Model、Authority、Temporal Graph、工程实现计划和UI规范仍在`keel-v2-master-spec/`，不因归档变成新契约或已实现能力。迁移正文中的原设计包章节引用仍保留原含义；Markdown可点击相对链接已按新位置调整。

## 4. 生成产物与当前执行链

- `packages/contracts/{openapi,cmdb,kickoff,flows,fabric}.json`：打包产物，不是可编辑源。
- `packages/api-client/src/schema.d.ts`：TypeScript生成类型；沿现有共享请求客户端消费。
- `services/api/internal/platform/httpapi/generated.go`：Go生成服务端类型/接口。
- `services/api/internal/{cmdbclient,kickoffclient,flowsclient,fabricclient}/generated.go`：Go生成HTTP客户端。
- `services/api/internal/kickoff/skill/extraction-candidate.schema.json`：运行时嵌入副本；与本目录候选Schema逐字漂移校验，不能独立修改。

仓库根目录执行：

```sh
npm run api:lint
./scripts/check-contract-layout.py
./scripts/check-generated.sh
(cd services/api && go test ./internal/cmdbcontract ./internal/cmdbclient ./internal/kickoff/skill ./internal/platform/httpapi)
```

`check-generated.sh` 先核对当前版本总表、兼容入口、聚合引用及已打包版本，再沿原工具链检查生成漂移。更新契约后执行 `./scripts/generate.sh`。

## 5. 旧路径与本次真实收口

[RELOCATION-MAP.json](RELOCATION-MAP.json)记录22个来源、目标与迁移前内容哈希。旧Markdown仅跳转，旧机器文件仅符号链接或引用门面；契约变更只修改本目录正文。兼容入口不构成第二份事实定义。

本次已核对当前平台/CMDB/Kickoff解析契约迁移前后一致；生成链路、客户端编译与Schema/载荷检查结果见[BASELINE-VERIFICATION.json](BASELINE-VERIFICATION.json)。原有项目数据、数据库结构、部署配置与冻结业务行为不在本次修改范围。
