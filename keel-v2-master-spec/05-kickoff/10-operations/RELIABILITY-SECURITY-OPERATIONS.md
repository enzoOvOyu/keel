# 可靠性、安全、审计与运行手册要求

## 1. 导入任务可靠性

- ImportJob、StageRun、ChunkRun 分层记录；每个 chunk 有稳定 ID 和 checkpoint。
- 状态区分 succeeded、failed、partial、retryable、cancelled；部分成功不能伪装成完成。
- 重试只重跑失败/未提交 chunk；已提交 chunk 通过幂等键识别。
- 提交前锁定输入文件 checksum、Mapping Profile revision、Canonical Schema version 和基准 Project revision。
- 如果项目 revision 已变化，提交前重新校验差异，避免基于旧状态覆盖新事实。
- 取消只允许在不会破坏事务一致性的阶段；提交中取消应等待事务完成并返回结果。

## 2. 事务与补偿

- 同一批次的资产、关系、Provenance、ChangeSet 和 Outbox 必须有明确事务边界。
- 大批次可分 chunk 提交，但每个 chunk 原子；总任务记录 partial 状态和已提交范围。
- 失败恢复通过幂等重试和补偿变更，不通过删除所有已写数据“回滚”。
- 资产退役、连接拆除、身份解绑等高风险动作使用显式命令和审计。

## 3. 数据一致性

- 唯一约束在数据库层实现；应用层校验仅用于友好提示。
- 外键、有效期、项目范围和跨实体约束由 Domain Service + DB 约束共同保证。
- 规划、预期、观察、验证事实不得覆盖。
- Projection 可重建；Release Snapshot 不可变。
- Outbox 至少一次投递；消费者必须幂等，按 aggregate_revision 检查乱序/重复事件。
- 数据删除优先软删除/退役；保留历史关系和审计。

## 4. 安全

- 项目范围在后端每次查询/命令强制鉴权，不能依赖前端传 project_id。
- 文件是非可信输入；检查 MIME、实际文件签名、大小、压缩炸弹、宏/外部链接、公式注入和恶意内容。ClamAV scan must pass before parsing; scanner unavailable means quarantine, not bypass.
- Excel/CSV 导出对以 =、+、-、@ 开头的用户值进行公式注入防护。
- Agent 输入按最小必要原则脱敏；文件文本可能包含 Prompt Injection，不能当作系统指令。
- Secret 仅通过平台 SecretStore 引用；V1 SecretStore 使用 AES-256-GCM 加密 PostgreSQL 存储，主密钥由 `KEEL_SECRET_MASTER_KEY` 注入。日志、证据、模型上下文禁止明文凭证。
- 限制上传/解析并发、单用户任务数、模型调用速率和成本预算。
- 所有批量变更记录 actor、role、project、before/after、reason、source、request_id。

## 5. 监控告警

至少监控：Import queue depth、stage latency、chunk failure rate、AI provider latency/error/cost、review backlog、commit throughput、DB pool saturation、slow queries、lock wait、outbox lag、projection lag、stale release count、consumer receipt failure。

告警必须指向可执行操作：重试、查看失败 chunk、扩容 worker、检查数据库锁、重建投影或通知消费者。

## 6. 备份和恢复

- 数据库备份、WAL/PITR 策略按业务 RPO/RTO 定义。
- 对象存储原始文件和证据需独立备份及保留策略。
- 定期演练数据库恢复、ImportJob 恢复、Projection 重建和消费者重新消费。
- Release snapshot 的存储和校验和必须可验证。

## 7. 审计保留

记录导入来源、文件 checksum、解析器/Skill/模型版本、Mapping Profile revision、用户审核、正式变更、Release、消费者回执。保留期限由公司数据政策确定；不得自行硬编码未经批准的天数。
