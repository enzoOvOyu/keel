# Kickoff 使用独立 RAGFlow

固定 RAGFlow **v1.0.0**，发行提交 db1cd5929a7885a3074547791f5ecc4d2f891739，镜像 infiniflow/ragflow:v1.0.0。独立 Compose 项目名为 keel-ragflow。官方部署起点为 4 核、16 GB RAM、50 GB 可用磁盘。[发行说明](https://github.com/infiniflow/ragflow/releases/tag/v1.0.0) · [API](https://ragflow.io/docs/http_api_reference) · [Compose](https://github.com/infiniflow/ragflow/tree/v1.0.0/docker)

1. 在目标机执行 `infra/ragflow/manage.sh check` 和 `infra/ragflow/manage.sh prepare`。在独立安装目录的 docker/.env 配置端口和服务凭据，给 Keel 后端提供可访问地址。执行 `infra/ragflow/manage.sh up`，用 ps 和 logs 核查运行状态。
2. 在 RAGFlow 原生 UI 独立配置 Embedding 与 Reranker。参与同一次检索的 Dataset 使用同一 Embedding 模型和维度。实际验证至少一份文档的解析、索引、召回和重排序。原 Keel Provider 继续负责结构化推理。
3. 在 gpu-platform、network-infrastructure、device-specifications、engineering-standards、engineering-cases 中按需建立共享 Dataset。先复用已审核来源并去重。设置 approval_status=approved 和 effective_version，并尽量记录厂商、型号、主题、文档版本、来源 URL。技术手册按章节解析，端口表、线缆规格及案例保留原表或规格组。项目上传文件继续由 Keel 解析并留在项目对象存储。
4. 无命中或版本冲突时由维护人员到官方站点补查，记录标题、URL、访问日期和版本，审核后发新版本。当前没有接入自动公网搜索服务。

| Keel 后端变量 | 用途 |
| --- | --- |
| KEEL_KICKOFF_RAGFLOW_ENABLED | 真实验收后设为 true，默认关闭 |
| KEEL_RAGFLOW_URL | 服务基址，省略 /api/v1 |
| KEEL_RAGFLOW_API_KEY | Bearer Key，注入后端受控环境 |
| KEEL_RAGFLOW_DATASETS | 领域名到 Dataset ID 的 JSON 映射，例如 {"gpu-platform":"<id>","network-infrastructure":"<id>"} |
| KEEL_RAGFLOW_KNOWLEDGE_VERSION | 与发布文档 effective_version 完全一致 |
| KEEL_RAGFLOW_RERANKER | 经验证的重排序模型 ID |

管理员在「模型服务 → 知识来源」检查连接、索引量，并输入 GPU 型号和技术问题查看命中项。识别任务按 GPU、实际型号和技术词查询，Knowledge Evidence Pack 保存在原检查点。切换知识版本时同步切换环境配置；缓存按版本、Dataset、查询和重排序参数隔离。将增强开关设为 false 并重载后端配置即可回到原路径。
