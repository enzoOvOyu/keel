# 设备工作区与 Provision 维护验收

本轮用隔离 PostgreSQL、Keel API、MinIO、Kestra 2.0.7 和有状态 Redfish SIM 验证，设备和数据均标记为 SIM。现有业务项目、正式交付及设备状态未写入测试数据。

| 范围 | 验收结果与证据 |
| --- | --- |
| Fabric 设备工作区 | 现有详情路由、八个专题、名称分页和机柜筛选。Chrome 验证实际接口的稳定 CI、LLDP 成功空采集、精确 ChangeSet 以及历史。 [Fabric 验收](fabric/) |
| Fleet 授权、分页和下钻 | 账号分别读取 3、4、1 台服务器与 1、2、1 个物理 GPU。跨范围游标返回 409、越权项目返回 403。Chrome 验证无范围直达提示、GPU CI 和 MIG 下钻、观测页。 [总览](fleet-overview.png) · [Server 360](fleet-server-360.png) |
| Provision 带外和 BIOS | 三台 BMC 验证身份和凭据。批读取连接、库存与 BIOS 共七个设备结果，写入三条项目审计。跨项目拒绝，重复 ID 拒绝。隔离集成验证回包丢失后的电源回读，以及 BIOS 待重启与生效回读。 [BMC](provision-bmc.png) · [BIOS](provision-bios.png) |
| 固件真实执行 | 真实 S3 上传并比对 SHA-256，第二账户审批。Kestra 原生 Flow 推进 1 台 Canary 和 2 台后续设备，三个 BIOS 组件均回读到 2.0.0，各生成一条已接受 CMDB 观测。独立故障用例覆盖版本未生效导致部分成功。 [逐台与引擎回执](provision-firmware-result.json) · [浏览器](provision-firmware-results.png) · [浏览器请求](provision-browser.json) |
| 迁移及旧流程 | 空库迁移至 92，现有装机通过固定实际 Revision 和错误版本 409 回归。Fabric 使用独立 PostgreSQL 完成配置与回采的现有集成链。 |

运行 SIM 及设置测试 CA、回调和秘密见 [隔离部署](../../../infra/dev/provision-redfish/README.md)。正式 API 使用 CMDB 1.12.0、Fabric 0.28.0 与 Provision 0.4.0。

现场边界包括实际 NOS／传感器证据、真实 BMC 型号与固件组合、厂商私有签名格式及回滚。版本能准确关联到既有 CMDB 字段时才形成正式事实；未知组件身份保留设备操作证据。批次接受明确的资产 CI 集合和冻结参数。跨设备组自动选目标、集中维护排程和远程图形控制台无现场验收。Fleet 下钻保留读取时间，所有读取重新核对最新授权和当前归属；此查询采用实时范围和带时间的观测，已有工程快照仍沿原固定 Revision 契约。
