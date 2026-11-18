# Keel V2 Development Environment

启动、检查、凭证与失败行为见根目录 `README.md`。此目录只管理 `keel-v2-dev-*` 容器、`keel-v2-dev-net` 网络和同前缀数据卷。

| 服务 | 本机访问 | 容器内部 |
|---|---|---|
| Web | http://localhost:8999 | frontend:5173 |
| API | http://localhost:8082/api/v1/health | backend:8080 |
| PostgreSQL | 127.0.0.1:5432 | postgres:5432 |
| MinIO | http://localhost:9000 | minio:9000 |
| MinIO Console | http://localhost:9001 | minio:9001 |
| Loki | http://localhost:3100/ready | loki:3100 |
| OTLP | localhost:4317 / 4318 | otel:4317 / 4318 |
| Collector health | 仅容器网络 | otel:13133 |

仅 Web 对外绑定；其他宿主端口绑定 loopback。端口可在忽略的 `.env` 中调整。开发桶 `keel-artifacts` 为私有桶。数据库名 `keel_dev`；不运行 `down -v`，不复用其他项目容器。

WebSocket 热更新使用浏览器访问的主机名，端口默认跟随 `FRONTEND_HOST_PORT`。通过不同端口的反向代理访问时，将 `KEEL_VITE_CLIENT_PORT` 设为代理对浏览器暴露的端口，并转发 WebSocket Upgrade。启用 SSO 时，`KEEL_PUBLIC_URL` 需与用户访问的地址和身份提供方登记的回调匹配。

### Provision 装机输入配置

`KEEL_PROVISION_CATALOG_FILE` 可选，指向 API 容器可读的非敏感 JSON 文件。通过部署维护版本，文件读取失败仅影响新的 Provision 准备。项目使用 `project_profile_revision_id` 引用对应项目/部署的配置版本，校验成功时固定在准备记录中。既有 Release 可读取原配置，当前目录的变化不替换历史内容。

目录包含 `revision`、可空 `compatibility_revision` 和 `profiles[]`。每个配置至少需 `revision`、`project_id`、确切 `model_revision_ids`、`image_ref`、`image_digest`（小写 SHA-256）、`image_source`、`architecture` 和 `boot_method`，按需填写 `name`、`deployment_id`、`production_network_boot`、`boot_network`、`target_disk`、`baseline` 以及组 ID 到资产 ID 的 `groups`。镜像源仅填写工件位置，不包含凭证。这里登记装机目标，实际镜像完整性、设备适配和启动验证由后续 Provision 执行阶段完成。
