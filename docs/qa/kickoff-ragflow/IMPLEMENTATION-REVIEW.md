# Kickoff RAGFlow 接入审查与验收

依据 Keel-Kickoff-RAGFlow-Integration-Taskbook.md §§1–14、Kickoff Ingestion / Skill / UX、API Contract Governance 与 CMDB／Topology 冻结契约。本次范围为智能资料识别。

## 审查与复用

- 原 Parser 已支持坐标、公式、隐藏项、明确合并锚点、多区域和双端列；补充嵌入图片存在性检测。原设备别名、落位、关系预校验、人工冻结和 Planning 继续复用。新版增加反转 A/Z 重复、同端、多对端诊断，使用独立槽位限定来源端口，保留原始记录。
- 开发库有 57 份已审核来源、4,752 个片段和一个活动 Knowledge Pack。旧 Skill 会查询固定包。历史 CA 样本有 36 次返回待审核候选、9 次 AI_BUDGET_EXCEEDED、8 次 AI_UNAVAILABLE，未发现足以将旧异常归因于从未调用知识检索的证据。
- 知识源现有标签覆盖 HGX、DGX、RoCE、IB、光模块、布线、功率、端口及机柜。现有资料先去重后迁入 RAGFlow，只有真实检索后才能确认型号、规范、章节或版本缺口。
- RAGFlow 按已有 GPU 参数、来源设备型号和网络术语检索。技能保留实际注入的片段、检索和 Provider 用量，知识引用与工程证据分开。Kickoff HTTP 1.19.0 增加管理员诊断，识别摘要沿用开放对象。现有 CMDB 与 Topology HTTP、数据库迁移和 Planning 写入路径未修改。Planning 使用已有项目工作区路由。

## 来源回归

当前 ca1.xlsx 到 ca4.xlsx 的文件哈希与已登记的四个同名 Keel 来源一致。未找到任务书指定的原文件名或已确认的别名映射。另有 TX B300 Layout-new.xlsx，其哈希与 ca2.xlsx 不同。

以下为新版 Parser 和确定性提取实测，与上一版同口径一致。双端为提取阶段已具备可读两端的记录，早于关系归属和人工核查。

| 文件 | Sheet | 行数 | 端接候选 | 可读双端 |
| --- | ---: | ---: | ---: | ---: |
| ca1.xlsx | 30 | 16,284 | 4,938 | 4,564 |
| ca2.xlsx | 32 | 22,107 | 14,914 | 14,910 |
| ca3.xlsx | 21 | 4,453 | 3,784 | 2,801 |
| ca4.xlsx | 8 | 253 | 159 | 41 |

CA4 另有 89 条指向同批尚无正式名称的设备候选。NVL72 既有回归基线为 18 个整柜、324 个计算托盘和 216 条核对的 OOB 连接。

## 验收状态

- Adapter HTTP 契约覆盖 Bearer、Dataset 探测、批准和版本筛选、临时错误重试、认证失败、无命中及版本不匹配。Skill 测试核对 Provider 请求体包含实际片段、检索故障可回退、上下文不足时卸掉可选片段后沿原路径继续。
- CA4 开发 API 基线批次 01a1fbb8-6494-7165-923e-d90437d961ab 在约 190 秒后进入待审核。159 条端接候选中 41 条有可读双端，2 个来源端口有多个候选对端。文档理解及角色调用共记录 59,705 Token。RAGFlow 未配置，没有采用或入库。
- 全站 TypeScript 检查仍报已有的 Provision PxeWorkspace.tsx:422 TS2556，本次没有改动该文件。
- 真实 Chromium 通过管理员诊断页面提交 GPU 型号和技术问题，开发后端返回 not_configured。
- 当前 Docker 29.9、Compose 5.6、4 核、vm.max_map_count 1048576。仅 3.1 GiB 可用内存和 17 GB 磁盘。独立 RAGFlow、Embedding、Reranker 与持久 Dataset 尚未验证，增强默认关闭。
- 完整 §12 验收需要独立实例、后端凭据和经确认的四份源文件及人工 Ground Truth。保持同一 Provider 和输入，分别关闭／启用增强，逐行核对身份、端接、冲突、重复、引用和耗时 Token。再通过现有审核链发布一个固定 CMDB Revision 供 Topology Planning 读取。当前未公布增强准确率或召回率。

部署见 [RAGFlow 配置及运维](../../../infra/ragflow/README.md)。
