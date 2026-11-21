# Kickoff 使用独立 RAGFlow

固定 RAGFlow **v1.0.0**，发行提交 db1cd5929a7885a3074547791f5ecc4d2f891739，镜像 infiniflow/ragflow:v1.0.0。独立 Compose 项目名为 keel-ragflow。官方部署起点为 4 核、16 GB RAM、50 GB 可用磁盘。[发行说明](https://github.com/infiniflow/ragflow/releases/tag/v1.0.0) · [API](https://ragflow.io/docs/http_api_reference) · [Compose](https://github.com/infiniflow/ragflow/tree/v1.0.0/docker)

1. 在目标机执行 `infra/ragflow/manage.sh check` 和 `infra/ragflow/manage.sh prepare`。在独立安装目录的 docker/.env 配置端口和服务凭据，给 Keel 后端提供可访问地址。执行 `infra/ragflow/manage.sh up`，用 ps 和 logs 核查运行状态。
2. 在 RAGFlow 原生 UI 独立配置 Embedding 与 Reranker。参与同一次检索的 Dataset 使用同一 Embedding 模型和维度。实际验证至少一份文档的解析、索引、召回和重排序。原 Keel Provider 继续负责结构化推理。
3. 在 gpu-platform、network-infrastructure、device-specifications、engineering-standards、engineering-cases 中按需建立共享 Dataset。先复用已审核来源并去重。设置 approval_status=approved 和 effective_version，并尽量记录厂商、型号、主题、文档版本、来源 URL。技术手册按章节解析，端口表、线缆规格及案例保留原表或规格组。项目上传文件继续由 Keel 解析并留在项目对象存储。
4. 无命中或版本冲突时可启用定向官方搜索，由维护人员审核后发布。

| Keel 后端变量 | 用途 |
| --- | --- |
| KEEL_KICKOFF_RAGFLOW_ENABLED | 真实验收后设为 true，默认关闭 |
| KEEL_RAGFLOW_URL | 服务基址，省略 /api/v1 |
| KEEL_RAGFLOW_API_KEY | Bearer Key，注入后端受控环境 |
| KEEL_RAGFLOW_DATASETS | 领域名到 Dataset ID 的 JSON 映射，例如 {"gpu-platform":"<id>","network-infrastructure":"<id>"} |
| KEEL_RAGFLOW_KNOWLEDGE_VERSION | 与发布文档 effective_version 完全一致 |
| KEEL_RAGFLOW_RERANKER | 经验证的重排序模型 ID |

管理员在「模型服务 → 知识来源」检查连接、索引量，并输入 GPU 型号和技术问题查看命中项。识别任务按 GPU、实际型号和技术词查询，Knowledge Evidence Pack 保存在原检查点。切换知识版本时同步切换环境配置；缓存按版本、Dataset、查询和重排序参数隔离。将增强开关设为 false 并重载后端配置即可回到原路径。

## 发布已审核原件

选择活动 Knowledge Pack 中几条明确的源文档 Revision，使用现有只读数据库与 S3 凭据执行 `go run ./cmd/export-kickoff-knowledge -out <new-directory> -domain <dataset-domain> <source-revision> ...`。工作目录为 services/api。导出的源文件由 SHA-256 核对，项目 Excel 不在导出查询范围内。

在管理环境安装 requests 后执行 `python3 infra/ragflow/seed.py <directory>/manifest.json --version <effective-version> --embedding <RAGFlow 配置的 Embedding 标识>`。工具复用已有 Dataset，通过内容与版本幂等键复用已有文档，保留来源及批准元数据，将待处理文档交给 RAGFlow 原生解析队列。检索前用诊断确认已经建立可用索引。不要把命令的提交回执当成索引完成。

当 RAGFlow 与原 Knowledge Pack 均无有效参考时，可通过后端变量 KEEL_KICKOFF_OFFICIAL_SEARCH_KEY 启用定向搜索。KEEL_KICKOFF_OFFICIAL_SEARCH_HOSTS 可追加经过确认的厂商文档域名。搜索只使用抽取出的技术术语；返回的标题、URL 和访问日期单独进入核查提示，后续经既有知识发布流程才用于模型。未提供密钥时，页面只展示本地检索结果。[搜索接口](https://api-dashboard.search.brave.com/app/documentation/web-search)
