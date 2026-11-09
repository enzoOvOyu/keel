# 产品定位、边界与信息架构

## 1. CMDB 在 Keel 中的定位

CMDB 是 GPU Infrastructure Engineering CMDB：统一管理工程资产、硬件组成、型号规格、接口和连接关系，为交付与运维模块提供一致资产身份和工程数据。

CMDB 的核心用户：
- 交付工程师：核对资产身份、型号、位置、组件、接口和关系。
- 网络工程师：查看设备接口、MAC、端口、物理链路和资产引用；网络意图仍由 Fabric 管理。
- 装机工程师：查看服务器硬件结构、型号和配置基线引用；安装目标配置由 Provision 管理。
- 运维工程师：查找资产、查看设备 360、确认设备身份和关系。
- 研发/管理员：维护型号目录、型号模板和受控映射。

## 2. 领域边界与数据所有权

| 数据 | 权威模块 | CMDB 的职责 |
|---|---|---|
| Asset ID、SN、设备身份 | CMDB | 权威维护 |
| Manufacturer / Model / Variant | CMDB Model Catalog | 权威维护 |
| Hardware Component / Slot | CMDB | 权威维护 |
| Interface / Port / MAC | CMDB 资产模型；实际采集由发现适配器提供 | 权威身份及事实 |
| Rack / Placement | CMDB 数据服务；Topology 专业编辑 | 保存权威数据，向 Topology 提供数据 |
| Physical Cable / Connection | CMDB | 权威物理关系 |
| IP Assignment | CMDB 领域内唯一 IPAM Domain Service | Kickoff Fabric 场景通过该 API 导入/分配并发布版本；Fabric 只消费，不双写 |
| VLAN / VRF / BGP / MTU / Network Intent | Fabric | 只保存必要引用，不复制配置引擎 |
| OS Image / BIOS / Firmware / Driver Profile | Provision / 对应目录服务 | 保存设备与 Profile 引用，不复制仓库 |
| 设备实际运行状态/指标 | Monitor / 设备采集 | 资产关联与基础状态摘要，不成为遥测存储 |
| 作业执行 | Auto Jobs | 只提供资产 ID 和配置引用 |
| 场景就绪与发布 | Kickoff | CMDB 提供稳定数据和版本引用 |

如果 P0 发现当前系统中 IPAM、型号库或 Placement 已有明确权威实现，优先复用并通过 ADR 固定，不另建第二份。

## 3. 前端信息架构

CMDB 独立产品入口建议控制在四个一级导航：

1. **资产总览**：资产规模、类型分布、型号分布、最近变更摘要、快捷搜索。
2. **资产清单**：统一资产列表、筛选、批量操作、导出、详情抽屉/详情页。
3. **型号目录**：厂商、产品系列、型号变体、规格模板、组件/接口模板。
4. **关系与位置**：结构化关系查询、位置/连接关系管理入口；专业图形查看跳转既有 Topology。

不在 CMDB 导航重复增加：
- 数据质量中心（独立产品）。
- 变更管理中心（独立产品）。
- 工作流/作业（Auto Jobs / Flows）。
- Agent 对话（AI 助手）。
- 规则编辑器。
- 机柜图和全局拓扑编辑器（既有 Topology）。

资产详情采用单一 360 视图，不再为 Server、Switch、GPU 分别设计完全不同的信息架构。通过资产类型展示不同组件和字段。

## 4. 页面路由建议

- `/cmdb/overview`
- `/cmdb/assets`
- `/cmdb/assets/:assetId`
- `/cmdb/models`
- `/cmdb/models/:modelId`
- `/cmdb/relationships`

沿用 Keel 全局 Shell、项目上下文、权限、通知和 Design System。CMDB 列表应支持全局资产范围与当前项目过滤两种模式，不能让项目切换误改变全局资产身份。

## 5. 设计原则

- 默认密度：专业数据工作台，中高密度但保持可扫描。
- 首屏重点：搜索、筛选、关键状态、数据表；避免大量 KPI 卡片。
- 主操作：新建资产、导入/批量更新（调用 Kickoff 或统一导入服务）、绑定型号、查看详情。
- 次操作：编辑、移动、关联、退役等按权限出现在行菜单或详情页。
- 复杂关系不在列表中展开；通过详情页关系面板和既有 Topology 查看。
- 不把每个字段都放在首屏；按用户任务分组、渐进披露。

## Platform-wide engineering context

This module MUST follow `00-master/PLATFORM-WIDE-ENGINEERING-CONTEXT.md` and `00-master/MODULE-TRACEABILITY-MATRIX.md`. Its data ownership, project/deployment scope, GPU/server/network coverage, stable identifiers and downstream contracts must remain consistent with those platform-wide specifications. UI must follow `01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md`.


## IPAM ownership decision
The single authoritative IPAM write API is implemented in the CMDB/platform data domain. Kickoff's Fabric scenario is the user-facing IP plan import and assignment entry. Fabric consumes the published Network Input Release and may maintain its own network intent references, but must not maintain a second writable IP allocation store.
