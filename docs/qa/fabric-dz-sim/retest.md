# DZ Fabric 第二轮验收

2026-11-24 UTC · DZ 验证独立入库 QA · 64×B300 · 项目 `00189435-b02b-45fa-aa12-2c3a0f58fc01`

本轮继续使用同一 Planning Revision 和 Network Input Release。测试设备为 Leaf、Spine、OOB 各一台，分别关联原 CI。验证使用实际 Kea、SSH 和 Kestra，交换机由本地 Docker 模拟。

| 首轮问题 | 复测结果 |
| --- | --- |
| 带地址的批次无法核验 | 三台均 `applied`，ChangeSet 为 `verified`。CMDB 交付快照含五条接口地址事实、两条路由配置、两条 RoCE 配置。核对了管理网关、VRF、IPv4 与 IPv6 Loopback。 |
| NE 交付返回 403 | 默认项目 NE 生成 3 台交付，HTTP 200，用时约 13.2 秒。同一账号的默认权限仍无 `cmdb.assets.update`。 |
| Dry Run 缺凭据 | 从工作台用项目 SSH 执行配置发起，HTTP 200，三台只读回采成功。三台的配置、待应用配置和命令历史哈希与发起前一致。正式命令另经 DL 审批。 |
| Kea 新接口与探活 | 在 Kea 2.6.3 持续运行时新建隔离网桥，新网段可用。旧网桥仍报告未运行，新项目子网仍正确就绪。三台取得 DHCP ACK、Option 239，通过 HTTP 引导，完成 SSH 互信。 |
| 整页设备列表超时 | 同样的 `GET /fabric/devices?limit=100` 返回全部 51 台，实测 429 毫秒。首轮请求超过 35 秒，第二轮修复前 24 秒请求也超时。 |
| Provision Input 缺项目配置 | 以专用测试工件建立项目配置，两台已入库服务器通过准备核查，发布 Provision Input。Provision 读取同一 Fabric 交付 Revision，冻结清单返回 HTTP 201。本轮验收止于输入与清单。 |

Topology Chromium 1440×900 从 Planning 切换到二阶段，地址栏显示五条固定事实，包括 IPv6 Loopback 和 OOB 网关，返回恢复原 Planning。项目仍显示部分交付，2,160 条规划线缆和端接的分区哈希一致。OOB 的目标在只读回采时已满足，正式审阅选用单条查看命令确认，没有在 OOB 写 RoCE 或计算网路由。现场设备端口匹配、实际链路、BGP 邻居收敛和装机执行仍待真机验证。 [浏览器截图](topology-addresses-retest-1440.png)

| 回执 | 固定标识 |
| --- | --- |
| Planning Revision / Network Input Release | `f29fb32e-7f17-455e-b380-8a5fea2474c8` / `733de318-bef5-47c1-8b98-1729d6acec88` |
| ZTP 批次 | `d05da27b-690a-4d0e-971d-4b845a39a345` |
| ChangeSet / 只读回采 Flows 批次 | `5981f64c-d6ea-5d73-bc11-516ac345d40d` / `e33c7443-7942-4806-957f-86bd451855e0` |
| 正式 Flows 批次 / Kestra 执行 | `f0dea7e6-489a-4f59-a6c0-56e7244cbe68` / `2KbjmEhF8r5nwwePoTxqyI` |
| Fabric Delivery / 实际 CMDB Revision | `b195f50e-cb46-5243-8ab5-bfb43b3b981c` / `861068af-e164-43cd-9996-0d2cf599eaec` |
| Provision Input / 固定清单 | `ca65e3f9-6c3f-4f11-89ec-a515f10a6210` / `eaebcf06-a580-462f-8a67-667597432e33` |

本地运行 Fabric 0.22.0、CMDB 1.9.0，迁移 00088 已应用。后端测试、TypeScript 检查和生成漂移检查通过。保留 DZ 测试数据、三台测试设备和项目限定的装机输入测试配置。 [接口基线](../../../contracts/FABRIC-API-BASELINE.md)
