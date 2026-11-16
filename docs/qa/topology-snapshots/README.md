# Topology 统一工程快照切换验收

2026-11-16。仅增加共用查看入口及必要只读查询，不改五视图画布、场景绑定、规划事实或业务发布。

依据：Topology五工作区§8/§9/生命周期与状态段、原topology设计的稳定ID/范围与URL原则、Rack设计§1/§5的数据边界、全局Design System§6–9/§12–14、Component Stack、API Governance§14。正式消费增量位于原Topology消费契约§20。

| 验收项 | 证据 |
| --- | --- |
| 快照列表 | 新GET /cmdb/revisions，仅当前授权项目/精确部署，分页摘要；无全图/端口/线缆下载；Go临时数据库验证倒序、捕获资产数、分页、项目权限和游标范围 |
| 发布归属 | 原Kickoff Release列表增加cmdb_revision_id精确筛选；通过真实入库/固定快照/发布链验证匹配Release、无匹配返回空、非法参数拒绝；不读取其他模块私表 |
| 来源绑定 | 默认场景规划版本；历史查看与当前版本有标记；精确Release固定到URL，没有发布或不可读时不会挪用上一版本Release |
| 切换 | 清除旧成员/游标/ID/组/Release与return_to，保留搜索和表现层偏好；回到Planning，原两个未交付周期不开放 |
| 五工作区 | 真实test-b300快照间切换，全局→网络→物理布线→链路追踪→机柜，Sidebar跳转和刷新保留固定Revision，返回当前规划可用 |
| UX | 1440×900、1920×1080、中英文、共享Dialog、Escape与触发按钮焦点恢复、原刷新能力保留；不增加第二导航或独立详情面板 |

浏览器用原已有1234资产历史快照，不生成或修改数据；项目/版本/查询回执见verification.json。截图来自真实项目，错误和业务写请求均为0。所用临时管理员session已删除。已发布筛选通过独立临时数据库真实HTTP发布链验证，开发项目的所选历史快照无Release，不伪造已发布截图。

定向Go包、Go构建、生成链/漂移、OpenAPI校验（原120 warnings）、TS/Vite、定向ESLint及URL状态测试通过。两个临时数据库定向测试分别验证快照列表和真实Release匹配，完成后删除测试库。未做全库/GPU关系复审或生产规模SLO测试。

已知既存测试问题：全量Kickoff契约检查TestOperationsScopeAndPermissions报告kickoffRunReviewTask缺X-CSRF-Token；对应OpenAPI操作与HEAD完全一致，本次不修改其权限/写入行为。原交互式Workbench集成fixture也未跟随已有必填功率/精确型号要求更新，本次复用其真实提交/发布前半段为独立TestTopologySnapshotReleaseLookup，不冒称整个旧Workbench验收通过。没有借本任务修复无关业务或放松既有写入规则。
