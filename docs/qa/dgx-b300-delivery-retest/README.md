# DGX B300 交付贯穿复测

2026-11-25 UTC。沿用项目 `2c1739cb-c691-4cd8-9ada-1cb7a351b908` 和固定规划 Revision `f6ebf97a-7248-4d88-b4fa-04506cf2dd41`。原入库 798 项。Topology 读回 150 条双端端接，其中 RoCE 128 条、OOB 22 条。

## 开局参考选择

原输入指定 DGX B300 型号和不兼容的 `roce-rail-leaf-spine`。旧实现移除型号参考偏好并把 HGX 参考提供给 AI。本次保留精确型号的参考偏好，并在显式组网模式冲突时返回可修改的输入项。

在同一项目的独立草稿 `9254a7ac-2c8e-4a8c-b821-f26ae9f953c2` 复测。原组合返回 422 `ENGINEERING_REFERENCE_INTENT_CONFLICT`，标明 DGX Spectrum 的可用模式 `ethernet-dual-plane`。调整后通过已配置 AI Provider 返回 200，提案引用 `dgx-b300-spectrum`。原规划、正式 CMDB Revision 和消费回执仍可读取。

## 装机准备

在本地目录为 QA 项目增加隔离测试配置，保留原有配置项。当前项目经场景检查发布装机输入 `b90a36f7-f83c-46a7-9ce1-4b16b10a51a1`，冻结并确认清单 `3cc923d8-33e8-4369-8e5d-c61229ec4a4e`，创建批次 `01a211fe-96b5-7595-9a0a-a18265a66810`。四个目标状态为已准备、安装尝试 0 和带外未绑定。Chromium 1440×900 的批次及详情请求均为 200，未发现浏览器运行时错误。

装机配置沿用合同验证用的文本工件。本地缺少可启动的装机工件、PXE 客户端、引导服务配置及供该项目使用的带外映射。未启动安装，未写入装机和实际硬件事实。

## Fabric 与 Flows

项目权限使用单独的本地 NE 测试账号和原 DL 审批人。Flows SSH 配置按项目授权，执行仅针对一台已核对主机公钥和序列号的 Docker 模拟交换机 `KEEL-STATEFUL-01`。旧测试配置的主机别名与当前 Docker 网络地址不符，目标以回采序列号和实际主机公钥核对。发现任务 `34568842-9eb5-45c7-a03a-d5907f2ee079` 通过原 CI 回写 11 项模拟观测。

配置变更 `87f7cca0-0b73-5c3e-8ca6-f2ec42206d5d` 经独立审批，在 Flows 批次 `73a69350-9b01-48dd-a2fb-9e010eec64bd`、Kestra 执行 `5xy59qI4xuPznayDRGPVUp` 成功。Fabric 实测回读与该设备的管理地址和主机名配置目标一致，变更为 `verified`，目标为 `applied`。本次范围为单台带外交换机，计算网 RoCE、路由和现场连接均未执行。

单设备交付 `951b7c8b-c23b-52c9-a01d-b3cfd3e3aa8b` 固定实际 Revision `50ca21b3-3cff-4fcc-8729-6a0c12c5d798`。同版 CMDB 读回 NOS 5.16.0、主机名、管理口地址和 VRF，来源关联上述 Flows 批次。原规划与网络实施两个 Topology 版本均返回 200。Validation 对该设备执行网络交付检查 `01a21210-defd-7c36-8704-7cf606725555`，6/6 通过，差异和阻断为 0。Chromium 1440×900 的 Fabric 实施结果、实施期 Topology 和网络验收均加载了各自的真实接口，未发现浏览器运行时错误。

交付范围以实际回执为准。当前还没有项目的 PXE 实装与 Installed 快照，也没有 GPU／RDMA 设备及可执行的现场测量环境。
