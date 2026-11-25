# Provision 装机交接、批量回采与 CMDB 验收

## 本地桌面浏览器

使用现有 B300 32 台模拟批次和真实项目 API，在 1440×900 Chromium 查看页面。

- Kickoff 已发布装机输入可直接进入同一发布的建批表单。[装机准备](kickoff-1440.png) · [建批](pxe-setup-1440.png)
- PXE 可查看已装机目标与设备回报，关闭详情后返回原批次。[PXE 工作台](pxe-1440.png)
- 配置拉齐按设备显示管理地址、序列号、安装时间、目标与实际配置。模拟批次明确标记；任务记录按所选设备关联原 Flows 任务。[配置拉齐](alignment-1440.png)

## 隔离 API 与 PostgreSQL

- [装机与 CMDB 往返集成](../../../services/api/internal/kickoff/provision_integration_test.go)通过正式接口保存、发布并继承启动 MAC，提交模拟首启、采集和审核。实际固定快照读回 8 张唯一 GPU、1 条 DIMM 型号对应；Fleet 读回 OS、GPU 和交付结果；Topology Installed 在机柜上下文读回 9 个部件。原规划快照继续保留原事实层，未被实际数据覆盖。
- [批量采集集成](../../../services/api/internal/provision/baseline_batch_integration_test.go)通过实际 HTTP 和持久 Worker 提交两台目标。受控 Flows 适配边界收到一次派发。反序结果按稳定 CI 持久化为通过和失败，共用一个任务 ID。同键重放及目标重叠处理已覆盖。
- 真机 DHCP／PXE、写盘和带外启动仍待现场验收。批量任务执行只读采集和比对，正式 CMDB 写入沿已有人工审核。
