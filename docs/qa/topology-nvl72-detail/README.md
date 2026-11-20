# NVL72 专用配线与追踪消费验收（2026-11-20）

权威映射：`10-topology/TOPOLOGY-FIVE-WORKSPACES.md` §3.3–3.5、`rack-visualization.md` §4.2/4.3/5、Topology 消费 §18/24/25、Rack 消费 §14.4，继续使用全局设计体系和共享组件。

真实只读项目 `7c3a44e3-fc28-4948-a3b6-afae73bf4dfe`、固定 Planning Revision `441ceb42-03ea-414c-9bc9-b0bdb8165dc4`、B03 Rack `b319ca57-b42c-4be6-8c03-8c337915722f`：

- NVL72 单柜保留37个真实装配成员。从「整柜配线核查」进入物理布线，在原有四种视图上方显示专用核查区。复用 `view=nvl72`，不改原矩阵、BioFabric、Port Panel 与 Inventory。
- 整柜 PA72/PB72/南北36/带外4/电源管理8；PA分页12条。选择首计算托盘后 PA/PB 各4条，PA清单恰好4条。真实Cable规格、双端Port及稳定ID由原查询返回。[1440整柜](cabling-1440.png)、[1920单托盘](cabling-member-1920.png)。
- 真实托盘Port在 `root_id=B03` 范围内 POST物理追踪返回200；origin位置通过固定快照显式父链继承Rack，仍无U落位。返回 `endpoint_boundary`，浏览器保持Port→Cable→Port三站，未穿交换机推导下一跳。[1440追踪](trace-1440.png)。页面异常0条。
- 普通A10仍使用原Rack空间画布，NVL72专用分支不启用。[1920普通机柜](ordinary-rack-1920.png)。
- 固定旧快照未提供规划柜高，仍显示装配示意。新增Planning消费只在源明示 `planned_rack_height_u` 时显示规划轴；实际型号外形独立。成员仅使用明确来源U起点及来源高度，或精确根Model Revision中同类型、直接parent、匹配template_path的预期高度。缺高度的成员进入未定位区，不构造Placement、安装面或占用。新快照规划轴的真实浏览器验收须单列；旧快照结果不能充当该项通过。
- 未登记NVLink物理端接不产生Cable或路径。该核查不写工程事实、不生成Release。

验证：`node --experimental-strip-types --test tests/topology-rack-scale.test.ts` 10/10；Web TypeScript全编译和受影响文件ESLint通过；`go test ./internal/cmdb -run '^TestTopology' -count=1`通过（真实快照环境变量测试未启用，不冒充集成验收）。真实浏览器使用8999，截图为真实API结果；凭据未写入仓库。
