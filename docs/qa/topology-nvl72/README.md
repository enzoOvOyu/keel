# NVL72 专用机柜展示验收

本轮只新增前端专用单柜分支。正式API与数据库不变；从固定Revision读取本柜节点、显式父链及精确Model Revision，端口/端接继续按当前成员分页查询。

最终截图：`spatial-final-1440.png`、`endpoint-final-1440.png`、`dual-final-1920.png`；其他投影/普通机柜/英文截图为集中功能验收。`browser.json`记录五投影、37成员、稳定端口URL、真实Cable、远端普通机柜、双语、零写请求及API清单；`assembly-export.svg`为真实导出。`preview-1440.png`为早期预览，不覆盖最终截图。

规划项目没有精确内部U位，展示明确标记的组成示意，不绘制虚构U刻度/内部NVLink线缆。子设备没有独立型号时显示其系统归属，不把根型号绑定给子资产。完整U位和型号柜高均有记录时才启用位置投影；这一判断与按名称误识别/父链范围由tests/topology-rack-scale.test.ts验证。

TypeScript/Vite构建、定向ESLint、2项Node测试通过；普通RackCanvas与Room/Gallery实现未修改。不是生产规模SLO或厂内精确装配验收。
