# 交互式规划后端确认入库验收 — 2026-11-15

本轮只整改后端生成和既有提交链，不修改前端、CMDB/Topology冻结契约或数据库。依据原交互式任务书§0.3–§0.6、§7–§9；输出映射已写回原任务书末节。

## 输入与执行

通过正式HTTP API新建隔离项目“工程规划入库核验”，输入来自当前已发布精确型号Revision及明确标注的测试现场声明。没有用旧生成结果定义输出正确性。4台DGX B300、2 Leaf、2 Spine、1 OOB交换机、2个52U机柜；100kW/柜、明确的测试Feed/空间尺寸；按型号中实际存在的2x400G模式生成。使用现有手动Reference/Pattern执行入口，不重复调用AI，AI机制未改。

最终Plan、Generation、Import及固定Revision见acceptance.json。该项目保留排错中的历史测试计划；最终核验按本轮稳定设备ID和端点配对隔离，未把历史计划计入700条结果。

正式流程：生成→持久化快照→候选准备→确认冻结→原Commit写入→原CMDB API读取→捕获固定Revision→原Topology查询读取。

## 实际结果

- 700条候选全部确认且全部入库，Import=completed，Review Task=succeeded。
- 11设备/柜、9落位、272 Port、272 Interface、136物理连接。所有Interface绑定相同Owner下的真实Port ID，事实状态planned。
- 136条连接均有目录型号绑定的Cable；每条length_mm等于所选SKU标称length_m×1000，且型号Revision一致。出现4.57m/7.62m等真实目录规格，不人为改成整数长度；没有用路径测量值替代SKU长度。
- 固定Revision中purpose:roce为128条，purpose:oob为8条；对应Ethernet/RoCE及OOB类型。自定义设备组声明未拼入network_purpose。
- 单台B300的8个原生计算笼口保留8个选中模块Revision引用，未因双400通道重复生成Physical Components。
- CMDB设备来源资料可读到已声明的现场容量、电压/双路、机房/行序和Expected模块配置。来源资料保留不等于完成正式Feed连接、Room坐标或类型化模块投影。
- Global、Network、Matrix、Connections及单柜Placements均经原API使用同一固定Revision读取。acceptance.json中的耗时是本次本地HTTP单次读数、response_bytes为解码后JSON重编码大小，不是抓包线速字节或生产SLO。

## 代码检查

- `go test ./internal/kickoff/planning ./internal/kickoff -count=1`通过，覆盖生成、端口模式、规格长度、模块更新和接口精确绑定/同批依赖。未启用环境的集成测试有原有skip；上述真实HTTP链路单独执行。
- `go build ./cmd/server`通过。
- Kickoff OpenAPI 1.8.0实际生成Go/TypeScript产物；Redocly定向校验通过，保留原14条warning；TS生成契约编译通过。
- 用户明确暂不改前端，本轮没有浏览器视觉验收或截图，没有声称页面已优化。

## 保留的冻结边界

正式Fabric Membership、现场Feed/PDU电力连接、真实Room坐标框架及选中模块类型化实现映射沿原冻结缺项记录；不通过自由JSON字段冒充已交付领域能力。Expected不等于Physical；Planning不等于Observed；不把本次入库自动视为正式Release或Acceptance。AI/模板/端口通道映射、路由估算和策略快照仍由Kickoff持有。

证据：acceptance.json、input.json、run.json及readback-samples.json。完整快照仍在既有Kickoff/对象存储，避免把全量宽JSON反复提交仓库。
