# Kickoff 使用独立 RAGFlow

固定 RAGFlow **v1.0.0**，发行提交 db1cd5929a7885a3074547791f5ecc4d2f891739，镜像 infiniflow/ragflow:v1.0.0。独立 Compose 项目名为 keel-ragflow。官方部署起点为 4 核、16 GB RAM、50 GB 可用磁盘。[发行说明](https://github.com/infiniflow/ragflow/releases/tag/v1.0.0) · [API](https://ragflow.io/docs/http_api_reference) · [Compose](https://github.com/infiniflow/ragflow/tree/v1.0.0/docker)

1. 在 Keel 开发网络已启动的主机执行 `infra/ragflow/manage.sh prepare` 和 `infra/ragflow/manage.sh up`。本地覆盖使用官方 CPU Compose、独立数据卷及单个索引工作线程。凭据在安装目录的 `local.env` 中首次生成；原生 UI 与健康端点仅发布到 `127.0.0.1:18091`，Keel 后端通过 `http://keel-ragflow` 连接。用 `manage.sh ps` 和 `GET /api/v1/system/healthz` 核对全部依赖。
2. 为 Keel 在 RAGFlow 建立专用普通账号和 API Token。在本地 `.keys/ragflow.env` 写入 `KEEL_RAGFLOW_LOCAL_API_KEY`，仅重建 Keel 后端加载配置。管理员进入「模型服务 → RAGFlow 向量模型」，选择已配置的 Provider，填写准确的 OpenAI 兼容 Embedding API 模型名，按需填写最大输入 Token。保存时 RAGFlow 用一段固定测试文本获取向量，再设为该账号的默认 Embedding。更换默认值保留现有 Dataset 与索引；参与同一次检索的 Dataset 使用同一模型和维度。原 Keel Provider 继续负责结构化推理，Reranker 仍可在 RAGFlow 配置。
3. 在 gpu-platform、network-infrastructure、device-specifications、engineering-standards、engineering-cases 中按需建立共享 Dataset。先复用已审核来源并去重。设置 approval_status=approved 和 effective_version，并尽量记录厂商、型号、主题、文档版本、来源 URL。技术手册按章节解析，端口表、线缆规格及案例保留原表或规格组。项目上传文件继续由 Keel 解析并留在项目对象存储。
4. 无命中或版本冲突时可启用定向官方搜索，由维护人员审核后发布。

| Keel 后端变量 | 用途 |
| --- | --- |
| KEEL_KICKOFF_RAGFLOW_ENABLED | 真实验收后设为 true，默认关闭 |
| KEEL_RAGFLOW_URL | 服务基址，省略 /api/v1；开发 Compose 默认 http://keel-ragflow |
| KEEL_RAGFLOW_API_KEY | Bearer Key，注入后端受控环境；本地可由 KEEL_RAGFLOW_LOCAL_API_KEY 提供 |
| KEEL_RAGFLOW_DATASETS | 领域名到 Dataset ID 的 JSON 映射，例如 {"gpu-platform":"<id>","network-infrastructure":"<id>"} |
| KEEL_RAGFLOW_KNOWLEDGE_VERSION | 与发布文档 effective_version 完全一致 |
| KEEL_RAGFLOW_RERANKER | 经验证的重排序模型 ID |

管理员在「模型服务 → 知识来源」检查连接、索引量，并输入 GPU 型号和技术问题查看命中项。识别任务按 GPU、实际型号和技术词查询。RAGFlow 1.0 的检索响应只包含片段，Keel 按命中 ID 批量读取文档元数据，核对批准状态、固定版本和 GPU 适用范围。Knowledge Evidence Pack 保留原文标题、链接、片段 ID 和实际发送的摘录。缓存按版本、Dataset、设备系列、查询和重排序参数隔离。检索不可用时继续原识别流程。

## 迁移同一向量模型的服务地址

在 Keel 的 RAGFlow 向量模型配置保存新 Provider 后，RAGFlow 已验证新地址和密钥并更新默认模型。已建知识库各自保存模型实例。迁移同一模型时，先确认模型名、向量维度及表示兼容，再通过 RAGFlow 的 `PUT /api/v1/datasets/{dataset_id}` 将本次使用的库各自的 `embedding_model` 指向已验证实例的完整名称。按固定来源修订实际检索一段原文，核对库 ID、文档 ID 和片段。更换为不同表示的模型需要重新建索引。

## 发布已审核原件

选择活动 Knowledge Pack 中几条明确的源文档 Revision，使用现有只读数据库与 S3 凭据执行 `go run ./cmd/export-kickoff-knowledge -out <new-directory> -domain <dataset-domain> <source-revision> ...`。工作目录为 services/api。导出的源文件由 SHA-256 核对，项目 Excel 不在导出查询范围内。

在管理环境安装 requests 后执行 `python3 infra/ragflow/seed.py <directory>/manifest.json --version <effective-version> --embedding '<model>@<instance>@<provider>'`。模型引用可从 RAGFlow `GET /api/v1/models/default` 的 Embedding 项取得。工具复用已有 Dataset 和同内容、同版本文档。元数据一致时保留当前索引，解析失败或尚未开始的文档进入 RAGFlow 原生队列。检索前用诊断核实索引量和真实命中。

当 RAGFlow 与原 Knowledge Pack 均无有效参考时，可通过后端变量 KEEL_KICKOFF_OFFICIAL_SEARCH_KEY 启用定向搜索。KEEL_KICKOFF_OFFICIAL_SEARCH_HOSTS 可追加经过确认的厂商文档域名。搜索只使用抽取出的技术术语；返回的标题、URL 和访问日期单独进入核查提示，后续经既有知识发布流程才用于模型。未提供密钥时，页面只展示本地检索结果。[搜索接口](https://api-dashboard.search.brave.com/app/documentation/web-search)
