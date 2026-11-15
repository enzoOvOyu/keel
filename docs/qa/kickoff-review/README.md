# 交互式开局集中核查验收 — 2026-11-15

最终用户要求：四个工程主题；导出核对后整方案确认入库；任务留在本页并包含规划生成；三个消费区使用交互式开局独立前端入口。资料开局功能保留。

## 设计到实现

| 权威要求 | 实现及证据 |
| --- | --- |
| 任务书§6/§7.3及最新用户覆盖条款：工程核查而非普通宽表 | PlanningReview四主题、实际方案差异；room-1440x900、devices/connections/cables-1440 |
| 机房资源与设备落位合并画布，呼应工程输入 | PlanningPlacementCanvas复用已选几何/行序，固定方案按柜查询，不执行布局写入；room-1920 |
| 正常项聚合、准确成员、真实字段 | 原records接口connection_group投影按真实生成设备组聚合；精确group/q/plane查询；connection-members-1440、browser.json |
| 全局Design System§7–§10/Component Stack：渐进披露、状态及共享组件 | shadcn/现有Tokens、TanStack Query/Table、既有XYFlow，无新依赖或第二套UI规范；未知值不冒充0，both不等于full_depth |
| 明确确认整份规划 | 导出真实XLSX→确认弹窗→原后台准备/冻结/Commit；confirm-1920、commit.json |
| 用户最终要求：本页任务，包含规划生成 | panel=tasks同页展示Generation及Commit，默认最新记录展开；tasks-1440、tasks-1920、tasks-completed-en-1440 |
| 用户最终要求：交互式消费区前台独立 | /kickoff/interactive/scenarios及/topology；interactive-scenarios-1920、interactive-topology-preparation-1920 |
| 保留另一种开局及项目隔离 | source_import项目test-b300原任务路由实际只读检查通过；browser.json |

## 实际执行

隔离项目、Plan、Generation与Import见commit.json。通过浏览器发起一次明确确认；随后切至任务区并关闭浏览器，后台继续处理，最终700/700入库、skipped=0、Import=completed。没有通过数据库改状态冒充成功，没有调用确认候选/确认采用两个前台操作，没有发布Release。

真实导出文件下载至本地临时路径核验；既有导出后端未改。检查包含1440×900、1440×1000和1920×1080，中英文、选柜、URL刷新、分组成员、服务端过滤、任务同页展开、正确消费导航。最终同页任务要求覆盖早期独立任务页设计；旧URL仅兼容重定向，截图为最终内嵌面板。

Go测试及服务构建、TS/Vite、定向ESLint通过（原TanStack兼容warning1），Kickoff OpenAPI lint通过（原warning14）。Go/TS客户端实际生成。相关改动未涉及CMDB/Topology冻结契约、数据库迁移、Skill/AI机制或规划算法。

## 边界

Fabric/Provision消费准备区沿现有真实未开放状态，没有新增业务。画布展示规划空间，不声称实测机房坐标；模块为规划选型，不是已安装Physical Components。没有用本次小规模浏览器检查宣称万级生产SLO达标。QA项目和既有记录保留，用户原业务项目未写入。
