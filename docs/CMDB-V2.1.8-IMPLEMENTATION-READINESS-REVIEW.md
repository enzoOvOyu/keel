# CMDB V2.1.8 — 契约修订交付与实施就绪结果

日期：2026-11-09。此版本取代此前只读审查结论；用户已明确授权直接修订。**本轮契约可进入后续实现；CMDB 业务模块尚未实现，不能据此宣称运行时验收通过。**

验收主线：Topology / Fabric / Provision 持续、准确地共享同一套工程事实，而非仅让五个页面有接口。

唯一编辑源：`keel-v2-master-spec/contracts/openapi/cmdb.yaml`；仓库 `contracts/openapi/cmdb.yaml` 是引用入口，已接入总契约。当前 60 个 operation，源文件 SHA-256：`674df5c660423c5c56718d32d3a3ad4dc6cab3bec35f182b62eb9448a9e9fbf1`。

## READY — 六项交付结果（契约层）

| 重点 | 已落实的具体结果 | 来源 / 验收 |
|---|---|---|
| 三消费者字段对应 | 三种响应都是带 section discriminator 的分页；共用 CmdbAsset、Interface、Port、Connection、ModelRevision、EngineeringFact 等。保留同一 CI/端点 UUID；型号模板和来源改为强类型。消费者自有目标配置、Blueprint、拓扑布局不混入 CMDB。IP family 统一 ipv4/ipv6 | CMDB OpenAPI 各 *InputResponse、x-section-schemas；Topology/Network/Provision 消费文档末节；同身份/接口/端点样例一致性测试 |
| Kickoff Release 精确读 Revision | 新增捕获/读取 CMDB revision manifest；固定 valid_at/known_at、对象版本成员、型号与 IP 版本、hash。三个读取均必传 Release、Revision、section；校验已发布状态及作用域/资产集/版本组合；cursor 固定同一快照，不允许 latest 回退 | API-CONTRACTS §16；数据库契约 §12；共享 Release JSON Schema；强制参数和缺失/错误版本样例 |
| Fabric/Provision 回写权威 | source/collector/evidence/policy revision 与 typed field group 必须齐全；Schema 限定 source→field→value，服务端还必须验证真实 producer。接收返回逐项裁决；manual lock、verified、clear、乱序/重放规则明确。IPAM、规划、目标配置和调度写入不走任意 observation | 权威矩阵 V1 executable field groups；CmdbObservationBulkCreate/Item/Result；Fabric 越权字段、缺证据、非法 verified/clear 等反例 |
| IPAM 全链路 | 有界 upsert/remove 组装同一大草稿；草稿分页绑定 revision；整份 commit 原子化，不部分提交。失败返回分组冲突和总数/截断标记；成功持久化 draft→IP revision→CMDB revision/outbox/幂等结果。丢响应可读草稿/版本恢复；发布失败重试同一次 Kickoff 发布，不能重新分配 | API §16、数据库 §12、Network §9；typed Draft/Validation/Commit/Revision；不接受含 failed_count 的成功提交；IPv4/anycast/版本依赖反例 |
| GPU 身份与数据库约束 | UUID/DCGM/BDF/MIG 映射到同一 external_ref；运行时 scope/epoch 条件校验、MIG CI 的父 GI、双时态字段齐全。数据库契约提供 CHECK/FK/排他键及跨 provider GPU UUID 冲突规则，区分 NVSwitch/HCA/IB 类型化关系 | ID §13、DB §12；CmdbIdentityKey / ExternalRef / lookup；缺 HostEngine/Host/epoch/GI 反例。SQL 迁移及并发运行时验证属于后续实现 |
| Go / TypeScript 可生成 | 实际 Redocly lint/bundle、oapi-codegen types/client、平台 server types、openapi-typescript 已成功；Go 编译、TypeScript 检查和生成漂移检查通过。消除 42 个重复参数、5 个结构错误及集成 operationId 重名 | scripts/generate.sh / check-generated.sh；packages/contracts、api-client 与 internal/cmdbclient；真实工具输出而非 YAML 静态解析 |

## READY — 验证证据

- Redocly：CMDB 单文件及引用入口无错误；平台全量 lint 仅保留已有 OIDC 302-only response 警告（重复校验计 4 条），不属于 CMDB。
- 49 个载荷正反例（38 个 CMDB、11 个 Release），由 Draft 2020-12 validator 验证；另有消费者 Schema 复用、身份/Revision 一致、恢复入口/同步 receipt 检查。
- `go test ./internal/cmdbcontract ./internal/cmdbclient ./internal/platform/httpapi` 通过；`go test ./... -run '^$'` 验证全项目编译（不是全项目业务测试）。
- `./scripts/check-generated.sh` 通过；`tsc -p apps/web/tsconfig.json --noEmit` 通过。
- 已有 normalized Asset/IP/TerminationPoint/Connection Schema 改为引用同一生成契约，避免三套字段各自演进。
- 示例是契约测试材料，不是生产种子、设备发现结果或伪造运行数据。

## CONFLICT — 已裁决并修订

- OpenAPI Bearer/JWT 与现有 cookie 会话不一致：改用 keel_session + 写操作 CSRF；未新建认证架构。
- IP 创建/读取/消费者的 address_family、address_usage 不同：统一枚举；shared group 显式校验，独占/共享混用不得绕过唯一约束。
- Fabric 连接端点被改成 Interface-only：复用 Canonical Connection + TerminationPoint，交换机 Port 不再被误解释为 Interface。
- 多集合一个 cursor 无法精确遍历：改为一次一个类型化 section，固定整个读取期间的 scope/Release/Revision。
- network_plan_revision_id / kickoff_publish_id 等旧名称：在共享规范明确映射至 ip_plan_revision_id / release_id，CMDB 投影使用 kickoff_release_id；不再生成平行身份。
- 型号全局写入权限与项目权限混用：新增 platform.cmdb.models.manage 并定义 catalog_scope 条件选择；不修改已部署 IAM 授权数据。

## INCOMPLETE — 后续实现职责，不是假称本轮已通过

| 来源 | 尚未实施 / 影响 | 下一步 / 是否阻塞契约交付 |
|---|---|---|
| DB §12 / Phase 3 | CMDB goose 迁移、SQL/sqlc、排他约束并发用例、immutable manifest 存储尚未实现 | 按冻结约束实施、空库迁移并验证；不阻塞本轮契约交付，阻塞 CMDB 运行时验收 |
| API §16 / 权威矩阵 | 真实授权、collector 注册匹配、来源排序/人工锁、Release 查询服务绑定、幂等事务尚未实现 | 领域服务实施时验证；JSON Schema/客户端生成不替代这些检查 |
| Phase 4/5/7/8 | Kickoff 发布与 ConsumerReceipt、Topology/Fabric/Provision 真实联调尚未实现 | 按阶段消费本契约；不提前建设未来产品，不假定它们已可调用 |
| 全局依赖与原有用户改动 | 用户更新 spec 时的 P2 ADR 删除/project.create scope 等非 CMDB 改动不属于本次修订 | 原样保留且不混入本次提交；本轮不重新裁决冻结的 P2 业务 |

## BLOCKED

本轮六项契约交付无剩余生成/字段阻塞。硬件采集、业务 handler、数据库约束执行和跨模块端到端只能在对应实现阶段验收，不能以本报告代替。

**结论：可进入 Prompt 1，按已冻结契约实施。** 不代表 CMDB 开发完成，也不代表未提供的 Prompt 1 具体任务已经执行。
