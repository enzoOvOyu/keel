# NVL72 Global / Network 只读消费验收（2026-11-20）

固定项目 `7c3a44e3-fc28-4948-a3b6-afae73bf4dfe`，Planning Revision `441ceb42-03ea-414c-9bc9-b0bdb8165dc4`。仅消费既有快照，没有发布或重写工程事实。

## 对账

Global 按捕获位置/明确装配父链汇总：18 个整柜系统、324 个计算托盘、28 台管理服务器、84 个存储设备。字面 `server_count` 为 0；不把托盘或存储设备改叫普通 server。每个整柜只有 72 个 Expected GPU，不在托盘重复计数，不代表 Physical GPU 身份。管理/存储资产没有明确位置时仍在未落位组。管理/存储计数字段是否提供由完整快照是否有整柜决定，不受当前页与搜索影响；普通项目保留原展示。

| 受控资料分组 | Connection 数 |
|---|---:|
| PA 计算网 | 2592 |
| PB 计算网 | 2592 |
| 南北向 | 1416 |
| 带外 | 398 |
| 电源管理 | 152 |
| 合计 | 7150 |

分类只用精确 GB200/GB300 型号上下文、已审核资料的分组/声明角色、已登记端口用途；不读取 display_name 猜平面。声明为 OOB 的交换机管理端接按 OOB 分类，包括资料表中 HDD/SSD/NS 分组里的管理端接。分组保持 `reviewed_role`、`partial`，不产生 Fabric 身份或协议事实。当前快照没有明确 NVLink 硬件关系，因此不生成 NVLink 柜内边。

Network 保留 Spine / Leaf / 按明确 Rack 的计算托盘骨架；托盘与 server 类型分组不合并。五类束线各取一个真实成员集，原束数量分别为 72、72、36、11、72；`connections.coverage.total` 与原束一一相等。成员按原分页读取，保存原 CI/Port/Cable/Connection 身份及端点顺序。

## 实际检查

- `TestTopologyNvl72OverviewSnapshot`：只读现有固定快照，核对全部分类计数、独立资产类型、单次 Expected GPU、托盘父链机柜上下文，以及没有伪造 NVLink 关系。
- `TestTopologyNetworkDescriptor`：声明角色分类保持 partial，不生成技术、协议或 Fabric。
- `TestTopologyOverviewReadPlans`：实际响应 SQL 的只读 EXPLAIN；Global 不扫描 Port/Connection。样本约 Global 564 ms、Network 2942 ms、按柜 Network 1263 ms。Network 原 JIT 样本约 15 s；现在仅对应读取事务 `SET LOCAL jit=off`，无全局数据库设置。该样本不代表生产并发 SLO。
- TypeScript `tsc --noEmit`、变更前端文件 ESLint、`git diff --check` 通过。
- Chromium 真实 API 与浏览器：1440×1000 的 Global 概览、B03 Expected GPU、第二页未落位管理/存储分项；1440×1000、1920×1080 的 PA 架构与原成员下钻。没有 Mock 响应或测试工程写入。

截图：`global-overview-1440.png`、`global-b03-1440.png`、`global-unplaced-1440.png`、`network-pa-1440.png`、`network-pa-members-1440.png`、`network-pa-1920.png`。API 样本计数见 `overviews-counts.json`。

## 依据与边界

依据 `10-topology/TOPOLOGY-FIVE-WORKSPACES.md` §3.1/§3.2、Global Design System、Component Stack，以及 `contracts/consumption/TOPOLOGY-INPUT-AND-QUERY-CONTRACT.md` §17/§18/§24。保持冻结位置概览、语义束与分页交互。OEM 几何、未提供的位置、后续实际发现和运行证据沿原契约单列缺项，不由本次投影补造。
