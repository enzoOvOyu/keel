# 04. 统一资料导入与增量对账引擎

## 1. 目标

导入引擎必须支持非标准 Excel/CSV/PDF 和多批次资料，统一转换为 Canonical Candidate；不能为每一种客户表格写一套业务逻辑。AI 负责语义理解，代码负责解析、标准化、匹配约束、事务和正式写入。

## 2. 支持的资料意图

- 基础资产/BOM/设备清单。
- Rack Inventory/机柜落位。
- P2P/线序/布线清单。
- Network Plan/IP Plan/Subnet Plan。
- Hardware Inventory/Redfish 导出。
- OS/BIOS/Firmware/Driver 目标配置。
- Power/PDU/供电规划。
- 现场修正、设备替换和增量补充。

V1 supported project-file formats are `.xlsx`, `.csv`, digital-text `.pdf`, `.json` and `.yaml`. Legacy binary `.xls` must be converted to `.xlsx` before upload. Image-only/scanned PDF is unsupported in V1 and goes to manual structured entry; no OCR service is part of this release. The parser implementations are Excelize for XLSX, Go standard library for CSV/JSON, `yaml.v3` for YAML, and Poppler `pdftotext` for text PDF extraction.

## 3. 导入任务模式

- `initial`：项目首次建模；仅创建/绑定明确数据，不自动删除缺失对象。
- `incremental`：补充缺字段、增加对象/关系。
- `reconcile`：将资料与当前 revision 比较，输出新增/更新/冲突/疑似删除。
- `correction`：对指定对象/字段进行有证据的修正。

“全量文件”不等于“全量覆盖”。文件中未出现的对象不得自动删除；删除/退役必须走独立操作和授权。

## 4. 流水线

1. Upload：文件类型/大小/权限检查；S3/MinIO 存储；ClamAV `clamd` scan；计算 SHA-256。只有 `scan_passed` 文件可进入 Inspect；scanner unavailable/failed 时文件保持 quarantined，不得绕过扫描。
2. Inspect：提取文件结构、Sheet、表头、合并单元格、区域、公式、隐藏行列和数据类型。
3. Classify：识别资料业务意图；允许一份文件包含多个 Sheet/多个意图。
4. Extract：确定性解析优先；AI 处理非标准表头、语义和模糊结构。
5. Normalize：字段别名、单位、格式、枚举转换；保留 raw value。
6. Resolve Identity：SN/内部 ID/厂商 ID/项目设备名/MAC 等候选匹配；不同标识权重按对象类型配置。
7. Resolve Relationships：解析 RackPlacement、Cable Endpoint、Component Parent/Slot、IP Assignment 等引用。
8. Validate：JSON Schema、类型、格式、唯一性、外键、能力、业务规则。
9. Review：只呈现不确定、冲突、危险覆盖和阻断问题；支持分组批量处理。
10. Commit：用户/策略授权后，经 Domain Service 批量提交；幂等、可恢复、审计。
11. Projection：异步更新读取投影；显示投影 revision 和 freshness。
12. Readiness：重算受影响场景；不自动发布。

每阶段有状态、耗时、处理量、失败数、重试策略和可恢复 checkpoint。

## 5. 匹配规则

推荐匹配顺序，但不是绝对固定权重：
1. 已知 Keel Asset ID / 外部系统稳定 ID。
2. SN + Manufacturer + Asset/Component type。
3. Component serial / part number + parent identity。
4. MAC + 接口类型/设备上下文（MAC 可能重复/虚拟/变更，不能单独作为永久设备主键）。
5. 项目范围内唯一设备名称/hostname。
6. Rack + U + model + role 等组合候选。

每个匹配返回 `match_method`、候选、置信度、证据和冲突。高置信度不等于自动覆盖：只有无冲突、非破坏性、策略允许时才可自动接受。SN 冲突、已确认身份变更、型号大幅变化、连接重接等必须审核。

## 6. 差异分类

- `create`：新实体。
- `bind`：规划资产与实际资产绑定。
- `enrich`：补充空缺字段，不覆盖已确认值。
- `update`：改变现有值，需按字段风险等级审核。
- `relationship_add/remove`：新增/移除关系，移除需明确确认。
- `conflict`：来源之间或与现有事实冲突。
- `duplicate`：疑似重复对象。
- `unresolved`：无法可靠识别。
- `no_change`：幂等无变化。

## 7. 审核交互策略

按对象类型/问题类型分组，而不是逐行展示所有正确数据：
- 设备型号未匹配组。
- SN 冲突组。
- 机柜 U 位冲突组。
- 未匹配端口组。
- IP 重复/越界组。
- 未识别列组。

提供“批量接受相同映射”“批量绑定同一型号”“对选中项应用同一修复”等操作。默认只预选安全、无冲突候选；高风险变更不允许一键静默确认。所有批量操作显示影响数量和示例预览，提交前可撤销。

## 8. 证据和追溯

Evidence locator 支持：Excel workbook/sheet/cell/range、CSV row/column、PDF page/table/region、JSON path、API resource URI。字段级保存原始值、规范值、提取方式、解析器/模型版本、确认人和确认时间。

## 9. 幂等和并发

- 文件 checksum + project + import mode + explicit idempotency key 用于任务去重；相同文件允许用户明确选择重新处理。
- Commit 使用稳定 external identity 和唯一约束防止重复资产。
- 关系使用端点、关系类型、有效期/来源等唯一键策略。
- IP 使用数据库约束和事务分配，不能仅依赖 UI 校验。
- 同一项目并发变更使用 revision/optimistic locking；提交时检查基于的 revision 是否过期。
- 批量事务按实体依赖顺序和可恢复批次执行；不能在半成功时宣称全批完成。

## 10. 大规模写入

优先测量 ORM 行为、SQL round trips、索引、触发器、锁等待、关系查询和投影刷新。可采用 COPY 到 staging、批量 INSERT/UPSERT、批量 ID map、批量关系写入。不要默认关闭约束或索引以换速度；必要时使用 staging 验证后正式提交。分批事务大小通过基准测试确定。

## 11. 导入状态

`uploaded -> inspecting -> extracting -> normalizing -> resolving -> validating -> awaiting_review -> committing -> projecting -> completed`；失败状态包含失败阶段、可重试标识和错误详情。任务完成不代表场景 Ready。


## 12. 性能与资源治理补充

导入不得同步占用 HTTP 请求直至完成；上传后创建任务并返回 job_id。原始文件放对象存储/受控文件存储，数据库存 checksum、元数据和引用。解析器按 Sheet/表/页/范围分块，建立稳定 chunk_id 和 checkpoint。确定性解析优先，AI 只处理未知语义；不得对每行重复调用模型。

每个阶段记录输入/输出行数、耗时、重试、失败和资源指标。对 XLSX 处理公式、合并单元格、隐藏行列和无缓存公式值；对 CSV 处理编码、分隔符、引号和公式注入；对 PDF 记录页码/表格/区域 locator。解析失败要定位到文件/Sheet/行/列/页，不只返回通用错误。

## 13. 交互闭环

处理预览必须在正式提交前展示预计新增、补充、更新、冲突、关系变化和疑似删除数量。核查默认按问题分组，不显示大量成功行。批量操作必须展示数量、影响对象、差异样例、风险和回滚/补偿方式。部分成功要明确标记 `partial`，并允许只重试失败 chunk。详见 `06-ux/INTERACTION-FLOWS-DETAILED.md`。

## Platform-wide engineering context

This module MUST follow `00-master/PLATFORM-WIDE-ENGINEERING-CONTEXT.md` and `00-master/MODULE-TRACEABILITY-MATRIX.md`. Its data ownership, project/deployment scope, GPU/server/network coverage, stable identifiers and downstream contracts must remain consistent with those platform-wide specifications. UI must follow `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md`.


## 14. File scanner and parser runtime dependencies (V1)

- Kickoff worker image includes the pinned Poppler `pdftotext` binary and the Go parser libraries defined in `TECHNICAL-FOUNDATION.md`.
- Development/test deployment includes ClamAV daemon. The worker calls it through a `FileScanner` interface.
- Original files and extracted text/evidence references are stored in S3/MinIO; PostgreSQL stores metadata, checksums, job/chunk state and structured extracted candidates.
- No OCR, arbitrary web crawler, external document-conversion service or filesystem business-storage fallback is included in V1.
- The same scanner/parser services are reused by Admin Knowledge Source ingestion. Project evidence remains ImportJob-scoped; official source documents enter the platform Knowledge Source registry only through explicit Admin upload/review.
