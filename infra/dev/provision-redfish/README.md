# Provision Redfish SIM

单个 Docker 服务提供三个独立的模拟服务器。Provision 通过正式 Go Redfish Adapter 操作并回读设备。服务只发布到本机回环地址，测试证书、凭据和模拟状态仅用于隔离验收。

## 启动

在仓库根目录运行以下命令。

```sh
./infra/dev/provision-redfish/init.sh
docker compose -f infra/dev/provision-redfish/compose.yaml up -d --build
curl --fail --cacert infra/dev/provision-redfish/.keys/ca.pem https://127.0.0.1:9445/redfish/v1/
```

测试 CA 位于 `infra/dev/provision-redfish/.keys/ca.pem`。将此 CA 和精确 HTTPS 管理端点 `127.0.0.1:9445` 配入隔离 API 实例的 Redfish 管理端点策略。接入 Keel 的三个实验室凭据分别使用 `.env.sim` 中的 `SIM_PASSWORD_1`、`SIM_PASSWORD_2`、`SIM_PASSWORD_3`。这些文件均由初始化脚本在本机生成。

| System | 序列号 | System UUID | Manager | Account |
| --- | --- | --- | --- | --- |
| `host-1` | `KEEL-SIM-001` | `7a000000-0000-4000-8000-000000000001` | `shared-bmc` | `keel-sim-1` |
| `host-2` | `KEEL-SIM-002` | `7a000000-0000-4000-8000-000000000002` | `shared-bmc` | `keel-sim-2` |
| `host-3` | `KEEL-SIM-003` | `7a000000-0000-4000-8000-000000000003` | `dedicated-bmc` | `keel-sim-3` |

System URI 格式为 `/redfish/v1/Systems/host-N`。硬件型号为 `Keel SIM Server`，硬件版本为 `A1`，初始 Manager 和 BIOS 固件版本为 `1.0.0`。每台设备的固件组件 URI 为 `/redfish/v1/UpdateService/FirmwareInventory/host-N-bios`。测试固件只需写入 `{"version":"2.0.0"}` 作为字节内容。Adapter 按 Redfish multipart 协议定向推送，由 SIM 更新任务状态、组件版本及健康回读。SIM 没有实际设备通道。 [DMTF 协议](https://redfish.dmtf.org/schemas/DSP0266_1.17.0.html)

容器上限为 96 MiB 和 0.5 CPU。三节点协议验收后的实测空闲读数为 17.45 MiB 和 0.01% CPU。模拟设备数据、轮换后的测试凭据和任务保存在单独的 Compose 卷中。停止当前实例可执行 `docker compose -f infra/dev/provision-redfish/compose.yaml stop`。移除该 Compose 项目的容器和网络可用 `down`。如需重建初始主机、任务和凭据，可仅对该隔离 Compose 项目用 `down -v` 删除模拟卷。

## 注入故障

本机控制入口需带 `X-Sim-Control` 测试令牌。路径 `/__sim/host-N` 支持 GET 查看该主机的状态、故障和操作计数，POST 更新故障。

```sh
source infra/dev/provision-redfish/.env.sim
curl --fail --cacert infra/dev/provision-redfish/.keys/ca.pem \
  -H "X-Sim-Control: ${SIM_CONTROL_TOKEN}" -H 'Content-Type: application/json' \
  -d '{"operation":"firmware","mode":"no_effect"}' \
  https://127.0.0.1:9445/__sim/host-2
```

| Operation | Mode | 结果 |
| --- | --- | --- |
| 变更操作 | `deny` / `disconnect` | 拒绝请求或在应用前断开 |
| 变更操作 | `lost_response` | 操作已执行或任务已创建，客户端连接断开 |
| `power` | `restarting` | 操作后设备临时不可查，恢复后可读实际状态 |
| `firmware` | `slow` / `fail` / `missing_task` | 任务延迟、异常结束或无可读任务 |
| `firmware` | `no_effect` / `unhealthy` | 任务完成但版本未变，或版本变化且健康异常 |
| `inventory` | `bad_link` / `expired_session` / `unknown_component` | 无效跨源链接、会话失效或固件组件缺失 |
| 任意已设置项 | `clear` | 清除相应故障 |

变更操作可用的 `operation` 为 `power`、`boot`、`bios`、`firmware`、`credential_rotate`。

## Adapter 验收

测试会改变模拟设备状态，使用端口 9446 上的单独 Compose 项目。

```sh
KEEL_PROVISION_SIM_PORT=9446 docker compose -p keel-provision-redfish-protocol \
  -f infra/dev/provision-redfish/compose.yaml up -d --build
KEEL_REDFISH_SIM_TEST_URL=https://127.0.0.1:9446 go -C services/api test -v \
  ./internal/provision/redfish -count=1
KEEL_PROVISION_SIM_PORT=9446 docker compose -p keel-provision-redfish-protocol \
  -f infra/dev/provision-redfish/compose.yaml stop
```

测试覆盖 TLS、不受信资源、会话失效、共享 Manager、设备关联限制、引导和 BIOS 暂存、依赖冲突、重启回读、条件写入、密码切换、断线后回读及异步固件的成功、失败和未生效回读。实际机型启用仍需对应设备型号、固件版本、网络和操作的现场验证。

## Kestra 固件编排

固件执行由 Keel 保存派发回执后向 Kestra 提交固定版本模板。模板的输入包含派发 ID 和阶段。只有原项目的已批准操作可由后台继续推进。Keel 从已保存回执恢复发起人及其项目、部署范围，再逐次重新校验授权。授权回调还校验原生 Execution 的命名空间、固定模板、关联标签和正在执行的任务。Provision 持有固件对象引用、BMC 凭据与逐设备执行状态。

隔离验收时将 `KEEL_FIRMWARE_CALLBACK_URL` 配成工作器可访问的 Keel API 源（例如带 host gateway 的 Docker 本地环境）。Keel API 使用 `KEEL_FIRMWARE_CALLBACK_TOKEN`，Kestra OSS 使用 `SECRET_KEEL_PROVISION_FIRMWARE_CALLBACK`，后者为同一部署密钥的 base64 值。凭据由部署注入。普通 Flow 输入和执行回执不携带凭据。项目工作台只访问其项目命名空间，受控模板使用每项目独立的后台命名空间。隔离运行时只需对 Keel 回调可达，BMC 和对象存储由 Keel 服务端访问。现场部署使用 HTTPS 回调，并以工作器和密钥的实际隔离能力为准。

原生 Flow 最多轮询 60 次和 20 分钟。运行结束后以 Provision 的设备任务与实际版本复核判定业务结果。派发响应丢失时根据原执行的固定版本和关联标签查找已有运行。无法确认派发时保留原回执并等待核对。确认原生运行已结束后，授权操作者可以请求一次独立的核对运行，仍沿同一 Provision 操作及设备回执处理。 [固定模板](../../../services/api/internal/flows/provision-firmware.yaml) · [Kestra LoopUntil](https://kestra.io/plugins/core/flow/io.kestra.plugin.core.flow.loopuntil)

## Keel 配置入口

- `KEEL_PROVISION_BMC_PROJECT_ENDPOINTS` 为项目 UUID 到允许访问的 HTTPS authority 列表的 JSON 对象，使用精确主机和端口。隔离宿主 API 示例为 `{"<project-uuid>":["127.0.0.1:9445"]}`。
- `KEEL_PROVISION_BMC_CA_FILE` 指向运行 API 的进程可读 CA 文件。隔离宿主 API 同时设置 `KEEL_PROVISION_SIM=true`、`KEEL_ENVIRONMENT=development`。SIM 模式只接受带显式端口的本地回环地址。使用隔离数据库与 S3 前缀或桶。标准开发容器保留原配置。
- `KEEL_PROVISION_BMC_QUALIFICATIONS` 是已完成现场核验的组合列表，元素含 `ProjectID`、`Manufacturer`、`Model`、`BMCVersion`、`Kind`、`Action` 与 `Evidence`。未登记组合只能使用适用的只读能力。资格必须来自真实设备验收。
- `KEEL_PROVISION_FIRMWARE_SIGNING_ROOTS` 为厂商名称到签名根证书 PEM 文件的 JSON 映射。上传的 PEM 签名证书及分离签名按同一厂商信任根核验。支持 RSA PKCS#1 v1.5 和 ASN.1 ECDSA 的 SHA-256 分离签名。
