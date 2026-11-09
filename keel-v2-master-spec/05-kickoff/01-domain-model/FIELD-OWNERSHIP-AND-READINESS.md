# 03. 字段所有权、来源和场景就绪矩阵

## 1. 权威数据所有者

| 数据域 | 权威所有者 | Kickoff 行为 | 下游行为 |
|---|---|---|---|
| Asset identity | CMDB Asset Domain | 导入/匹配/申请绑定 | 引用 |
| Model capability | Model Catalog | 匹配型号、提出缺失型号 | 引用 Expected |
| Rack placement | CMDB Placement | 导入、审核、补录 | Topology 消费 |
| Hardware composition | CMDB Hardware | 导入/发现对账 | Topology/Provision 引用 |
| Interface/MAC | CMDB Interface Identity | 识别/导入/现场绑定 | Network 引用 |
| Physical connection | CMDB Connectivity | 导入/核查/修正 | Topology/Fabric 引用 |
| IP allocation | IPAM | 导入、分配、冲突核查 | Fabric/Provision 引用 |
| VLAN/VRF/Network Intent | 当前 Fabric/Network Domain 权威服务 | 仅引用/关联/补充明确缺项 | Fabric 权威维护 |
| OS/Image/Driver/Firmware target | Provisioning Profile/Catalog | 项目模板和例外配置 | Provision 消费 |
| Execution result | Auto Jobs/Validation | 不生成伪造状态 | 只读展示/引用 |

若代码审计发现既有模块已拥有某项主数据，必须保留其权威所有权，通过适配层集成，不能新建第二个事实源。

## 2. 来源类型

每个字段值可来自：`customer_file`、`vendor_document`、`model_catalog`、`ai_extraction`、`human_input`、`device_discovery`、`network_controller`、`execution_result`、`derived_rule`。

必须保留 raw value 和 normalized value；对枚举/单位转换记录 normalization rule version。

## 3. 低交互字段策略

每个字段定义：
- `owner_domain`
- `source_precedence`（按字段类型配置，不用全局统一优先级）
- `required_for`（场景/设备类型/阶段）
- `derivation_rule`
- `validation_rule_ids`
- `editable_by_role`
- `ai_extractable`
- `sensitive`

不要设置全局 `required=true`。必填由 `device_type + scenario + release_profile + deployment_phase` 决定。

## 4. 阶段与场景矩阵

标记：M=该条件下必须；C=条件满足时必须；O=可选；—=不属于该场景。规划资产可缺实际身份；发布规则可按设备类型/项目 profile 细化。

| 数据项 | 基础资产入库 | 拓扑发布 | 网络发布 | 装机发布 |
|---|---:|---:|---:|---:|
| Internal Asset ID | M | M | M | M |
| Asset Type | M | M | M | M |
| Project association | M | M | M | M |
| Model binding | C | C | C | M |
| Planned device name/code | C | C | C | C |
| Physical serial | O（规划阶段） | C（实际设备纳管策略） | C | C |
| Rack placement | O | C（需绘制落位的资产） | 引用 | 引用 |
| Rack height/geometry | 型号继承或机柜资料 | C（机柜视图/冲突校验） | — | — |
| Component inventory | O | C（要求硬件拓扑时） | C（接口映射需要时） | C（兼容性需要时） |
| Interface/TerminationPoint | C（存在连接规划时） | C（端接审核） | C | C（PXE/安装依赖时） |
| MAC | O | O | C（按网络角色/来源） | C（按启动/网络绑定策略） |
| Physical cable endpoints | O | C（目标拓扑范围内） | C（依赖物理关系时） | — |
| IP assignment | — | — | C（网络 profile 要求） | C（安装网络要求） |
| Network profile reference | — | — | C | C（PXE/管理网络要求） |
| VLAN/VRF/VNI | — | — | C（Fabric 方案要求） | 引用 |
| OS/image | — | — | — | M |
| BIOS profile | — | — | — | C（适用设备） |
| Firmware baseline | — | — | — | C（适用设备） |
| Driver profile | — | — | — | C（GPU/NIC/DPU 适用设备） |
| Power connections | O | C（电力交付范围启用时） | — | — |

说明：MAC 不应被无条件要求在首次资料导入时提供；如果设备未到场，可以先将 IP 绑定到规划接口身份，实际 MAC 到场后绑定。IP 是否必填取决于该接口是否承担需要静态/预分配地址的角色。某些网络通过 DHCP、自动发现或外部 IPAM 管理时，不应强制重复录入。

## 5. 就绪状态

场景状态：`not_started`、`in_progress`、`needs_review`、`blocked`、`ready`、`published`、`stale`。

发布门禁必须分别计算：
1. Entity completeness：要求的对象是否存在。
2. Field completeness：条件必填字段是否存在。
3. Relationship integrity：引用、端点和父子关系是否有效。
4. Technical validation：规则是否通过。
5. Revision consistency：依赖的数据版本是否一致。

不使用单一百分比作为发布门禁。百分比仅用于进度展示；Critical/Error 阻断，Warning 需有授权确认和记录，Info 不阻断。

## 6. 继承优先级

型号默认值 -> 平台/系统配置变体 -> 项目 Profile -> 设备组绑定 -> 设备例外覆盖 -> 解析后的目标配置。

每次覆盖必须保存来源、原因、操作者、审批（按风险）和 profile revision。继承结果只能生成 Expected/Target，不能覆盖 Observed。
