# Lifecycle Comparison 与验收消费

## 现状和权威映射

实施前的通用交付验收能力分布在 Kickoff、Fabric、Provision 以及 CMDB 的核查能力中。「交付验收」接续这些结果，Validation 登记比较、处置与签署。项目路由沿共享 `X-Project-ID` / `X-Deployment-ID` 适配器传递授权范围。

| 来源 | 可复用的所有者实现 | 边界 |
| --- | --- | --- |
| Kickoff | `ReadPublished`、`VerifyTopologyRelease`、场景 Release | 规划比较绑定已发布 Release 和原 CMDB Revision。 |
| CMDB | 固定 Revision 成员、版本化型号预期、组件关联、Observation、历史时态读取 | Revision 成员数代表已有事实范围。设备缺失需要覆盖证据，规划记录和 LLDP 分别保留原语义。 |
| Topology | 固定阶段快照、连接稳定 ID 和只读下钻 | 比较详情引用原连接和资产 ID。归属、物理关系与裁定由 CMDB 提供。 |
| Fabric | 固定交付 Revision、ChangeSet 的配置 Diff、回读和运行核查 | ChangeSet 会增加回读。比较冻结所消费的回读和字段证据。缺少专业核查时显示证据不足。 |
| Provision | 固定装机基线、实际回采、硬件操作前后证据和交付 Revision | 精确版本判定沿已批准基线。兼容矩阵未登记时没有兼容性结论。 |
| Flows | 平台已批准的工程任务、持久化执行和结构化输出 | 专项工作区通过项目已绑定的 `validation.specialist.v1` 提交。Validation 检查固定目标、工具输出、证据摘要和批准标准。 |

待权威覆盖的内容包括完整现场设备盘点、缺少来源的物理端接和运行事实，以及未发布的版本兼容矩阵。缺口进入覆盖和 Finding，具体支持范围以当前实现记录为准。

## 新增所有权

HTTP 以 [validation.yaml](../openapi/validation.yaml) 为准。Validation 自有 Run、左右来源引用、规则版本、Finding、追加处置和验收记录。Keel 已有 CI、型号、关系、源文件和执行事实仍沿所属模块读取。比较规则由代码版本化。项目批准标准登记必验检查、适用阶段、专项实测参数、精确目标组和阈值。每次比较固定规则版本和所用证据。整改链接只接受所属模块能够核实的已登记对象。

## 复现和验收

比较固定 Release、Revision 或明确的有效与记录时点。可变化来源记录检查所用字段和证据的摘要。运行结束后保留原始差异，复核是新 Run。Coverage 使用完成评估的规则对象数除以适用规则对象数，Pass Rate 使用评估通过数除以完成评估数。证据不足、来源不可用、新鲜度、冲突和不适用各自记录。签署只针对指定 Run 与签署时的处置记录，签署后按其冻结证据复现。

## 专业工作区

| 工作区 / 路由 | 正式数据与精度 | 工程操作 |
| --- | --- | --- |
| 机房与整柜 / `facilities` | Topology 固定机柜及落位，CMDB 固定装配，实际阶段经审核的柜级供电和冷却读数。普通机柜与 NVL72 计算／交换托盘、PDU、电源架按各自对象计数。 | 核对落位和组成，按柜登记现场值，按批准条件复查。 |
| 网络验收 / `network` | 项目登记网络平面与精确成员；规划端接和实际物理端接；配置回读、邻接与可固定的地址计划分别展示。 | 按平面或设备检查，定位端口，运行已批准的双端 RDMA 测量。 |
| 软硬件基线 / `baseline` | Provision 批准基线和实际硬件、系统、GPU、存储回采，CMDB 固定型号预期。NVL72 按实际计算托盘，普通服务器按该主机实物身份。 | 查设备项的预期／实际差异，按节点执行已批准 DCGM 诊断。 |
| GPU 通信验收 / `gpu-communication` | NCCL 以批准的集合操作、消息大小与缓冲模式呈现延迟、算法／总线带宽、错误元素，关联实际 Rank / GPU。NVBandwidth 按实际 GPU 对展示。 | 选择批准的单节点或多节点方案与目标，查看曲线、矩阵、原始工件和同类历史结果。 |
| 负载与长稳 / `stability` | HPL／HPL-MxP、FIO、站点业务负载及适用的重复 NCCL／DCGM。持续时间与采样覆盖来自工具输出。 | 选择批准时长和目标，按真实时间序列分析温度、功率、时钟、错误及结果。 |
| 交付签收 / `acceptance` | 当前批准方案、确切范围、阶段、证据摘要和未过期的批准例外。 | 管理标准，预览各项结论，签收及导出冻结报告。 |

- `GET /validation/delivery` 和 `POST /validation/delivery/checks` 接受工程工作区、固定阶段和范围。支持项目、机柜、资产、已登记网络分组、未落位与正式交付批次。成员分页、证据下钻和重查贯穿同一稳定 ID。子范围重查保留独立结果，项目签收时重新计算受影响检查。
- `GET|POST /validation/delivery/facility-observations` 只接收正式实际版本中本范围的机柜。功率容量、A/B 可用性、进风温度、供冷和漏液指标以独立字段和单位登记，绑定原始记录引用、时间与审核操作者。批准标准与读数各自冻结。
- `GET|POST /validation/delivery/plan` 保存本项目批准标准版本。提交计算依据时使用正式检查键、适用阶段、类型化阈值及固定目标 CI。标准更新后可查看原签收报告中的版本。
- `GET|POST /validation/professional-tests` 和 `GET /validation/professional-tests/{test_id}` 固定批准测试版本、实际已交付成员、规划及装机 Revision、测量和工件校验摘要。任务成功、实测判定及数据不足各自呈现。原始工件沿 Flows 已授权的文件接口取得。
- `GET|POST /validation/delivery/qualification` 预览当前判定，提交时复核证据摘要。签收凝固批准标准、范围成员、三阶段来源、适用检查、实际专项结果、例外及签收人。历史 Run、比较、现场报告及签收记录保留。

### 专业验收套件、测量与交接

- 验收标准返回 B300、GB200 NVL72、GB300 NVL72 与 Fabric 模板草稿。实际运行使用项目批准的指标、目标和固定版本。套件接口只编排已批准的 Profile，执行仍经 Flows。适用目标以 CMDB 型号和稳定身份为准。一次执行保留逐目标组、平面和实际端口；复测优先选择未通过组，工程版本变化后按当前标准重新确定必要组。
- RDMA 和冗余切换可基于 Fabric 正式实施回执运行，使用同一已登记平面和已证实的双端物理口。计数增量、实际中断、丢包和恢复独立评估。Bond 配置回读仅表示配置和成员事实。完整 IPAM 规划以所属版本发布为准。
- 设施记录可引用人工测量、Provision 已核实的 Redfish，或已通过数据集核验的同一实际 Revision 专项测量。PDU 和 CDU 使用独立设施 CI，测试主机仍保有自己的 CI。按批准单位和原始时点汇总。
- 样本由站点执行器保存为 SHA-256 绑定的数据集。后台逐批核验并索引。结果详情仅包含有界预览，完整数据按设备、GPU 对和时间窗使用 `GET /validation/professional-tests/{test_id}/measurements`。原始日志经 Flows 解析授权和重新计算摘要。模型套件或设施源缺失时保留缺证据状态。
- 签收方案可要求运维接收、用户验收、移交材料和管理确认。各项登记核对项目、范围、阶段、批准方案及工程证据基线，追加操作者、时间和依据信息。签收报告冻结当时有效的交接记录。工程范围变化时重新确认受影响的依据。

运行器与现场条件见 [Validation 现场执行](../../infra/dev/validation/README.md)。布局、操作及范围语义见 [专业工作区设计](../design/validation/DELIVERY-WORKBENCH-UX-PROPOSAL.md)。

## 当前支持范围

| 比较 | 固定输入 | 结果边界 |
| --- | --- | --- |
| 规划与实际 | Kickoff Release → CMDB Revision 或实际交付 Version | 有证据的 CI、位置、角色与连接。现场漏采按覆盖处理。 |
| 型号预期与观测 | CMDB 固定型号预期 → 实际组件 | 按主机及组件类别比较数量，稳定槽位支持组成比较。预期部件与实物 CI 保持独立。 |
| Fabric 意图与运行 | 同一 ChangeSet 的目标及所选回读 | 下发后回读与后来发生的独立运行观测可分别比较。历史批次能提供的视角取决于其已保存证据。 |
| 装机基线与实际 | 已批准 Provision 基线及其回采 | 使用已批准的精确规则，未登记的版本范围、批准集合或兼容矩阵显示规则缺失。 |
| 操作前后 | 同一 Provision 硬件 Operation | 已留存的变更前和核验后事实。BIOS 生效以重启后回采为依据。 |
| 版本与历史 | CMDB Revision 或 `valid_at` 加 `known_at` | 支持已登记的资产、时态组件、位置、端接、LLDP、GPU 和实际地址证据。历史型号模板预期选择固定 Revision。 |
| 跨阶段 | Kickoff 规划与 Fabric／Provision Delivery 或所选实际 Revision | Delivery 的实际数据限于该批已交付 CI 集合。后继来源和阶段始终保留。 |

- 网络工作区可读冻结 Fabric 规划中绑定稳定 Interface 的地址目标，以及实际接口回读。Kickoff 未发布 IPAM Revision 的范围显示正式地址规划来源不足。
- 工程范围支持项目、部署、机柜、设备类型及稳定资产或组件 ID。设备组需要权威成员目录后才能作为正式范围。
- 任务已有租约、重试、安全取消和原子结果提交。当前以一次比较为恢复粒度。保留比较与签署状态供项目内查询，后续确有事件消费者时沿平台 Outbox 契约接入。
- 实测记录见 [交付验收 QA](../../docs/qa/lifecycle/README.md)。
