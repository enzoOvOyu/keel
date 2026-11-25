# Keel V2 Development Environment

核心服务使用 `keel-v2-dev` Compose 项目和 `keel-v2-dev-net` 网络。完整本地环境还可接入独立的 Kestra、Kea、RAGFlow 和设备模拟项目。参见 [仓库启动说明](../../README.md)。

在仓库根目录运行 `./scripts/dev-up.sh` 构建并启动核心环境。追加 Compose 服务名可启动指定核心服务。主机重启后运行 `./scripts/dev-up.sh --all`，脚本先恢复核心服务，再启动已配置的 Kestra、Kea、RAGFlow、Redfish SIM 和已有的 Fabric stateful 容器。如已有 Flows SSH 配置和本地目标容器，脚本也会恢复该组目标。

全量恢复复用现有镜像、容器和数据卷。`./scripts/dev-up.sh --all --build` 可重建本地镜像并更新相关容器，Kestra 和 RAGFlow 仍复用已有容器。辅助服务沿用已有的本地配置，首次准备见 [Kea](kea/README.md)、[RAGFlow](../ragflow/README.md) 和 [Redfish SIM](provision-redfish/README.md)。RAGFlow 使用固定版本安装，`KEEL_RAGFLOW_INSTALL_DIR` 可指定安装目录。需要修复的服务会列在退出信息中，排查时可从对应 Compose 项目读取日志。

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

目录包含 `revision`、可空 `compatibility_revision` 和 `profiles[]`。每个配置至少需 `revision`、`project_id`、确切 `model_revision_ids`、`image_ref`、`image_digest`（小写 SHA-256）、`image_source`、`architecture` 和 `boot_method`，按需填写 `name`、`deployment_id`、`production_network_boot`、`boot_network`、`target_disk`、`baseline` 以及组 ID 到资产 ID 的 `groups`。镜像源仅填写工件位置，不包含凭证。镜像摘要由装机后端校验；设备与引导方式的匹配仍须现场确认。

### Provision PXE 与实际回采

- 将 `KEEL_PROVISION_ARTIFACT_ROOT` 指向容器可读的工件目录，`KEEL_PROVISION_ARTIFACT_CACHE` 指向 API 独占的私有可写目录，`KEEL_PROVISION_BOOT_URL` 指向装机网可到达的 HTTP(S) Origin。经现场反向代理发布 `/api/v1/provision/boot/`；该前缀含引导令牌，代理访问日志应排除完整路径。
- 支持 `pxe` / `ipxe`。装机配置必须提供明确的 `target_disk`、相对于工件目录的 `image_source` / `boot_script` 及小写 SHA-256 `image_digest` / `boot_script_sha256`。配置 `kea_subnet_id` 时，启用目标会生成该子网的单 MAC Kea `boot-file-name` 预留。现场在独立装机网加载此预留；老式 PXE 先使用现场 iPXE 加载器。
- 固定的 iPXE 入口脚本从 `keel_plan`、`keel_image`、`keel_report` 获取逐机契约。安装程序核对目标及摘要，必须在写盘前成功提交 `installing`（MAC、实测序列号、选中的磁盘）；首次启动沿同一报送地址提交 `installed`（相同 MAC/序列号、管理 IP、实际 OS 与 Kernel）。同一事件使用原 `event_id` 重试。安装失败提交 `failed`；已开始写盘的目标保留现场状态。
- OS 启动后，使用项目 Flows SSH 配置和已登记的主机信任执行回采。使用固定型号与托盘装配读取 GPU 预期数量，软件按冻结 `baseline` 逐项核对。CMDB 保存经审核的实际软件和可确认的硬件身份。交付只覆盖核验通过且能在固定实际 Revision 重读的目标。
- 真实 BMC 控制、DHCP Relay/UEFI 引导、所选镜像的安装配方、GPU 软件部署及正式硬件验收按首个现场组合执行，见 [任务书 §4–8](../../keel-v2-master-spec/Keel-ProvisionTaskbook.md)。
