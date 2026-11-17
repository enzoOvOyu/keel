# 批次执行日志验收 — 2026-11-17

用户本轮限定：在新worktree快速完成批量执行脚本的批次、时间、完成度、完成状态，以及按设备展开命令返回内容。目录 `/tmp/keel-flows-batch-log`，分支 `fix/flows-batch-execution-log`。独立预览5194/8090，主环境未合并或重载。

| 权威条款 / 用户要求 | 实际实现和证据 |
|---|---|
| Flows任务书§2.4/§6：TaskRun、Attempt、设备结果、时间和日志；本轮用户要求默认批次进度 | BatchExecutionLog为默认日志主体，批次ID/起止时间/完成度/成功失败等计数，目标表分页；只展开所选设备 |
| Kestra为执行权威，不另建状态机/日志库 | 原生Loop、TaskRun状态历史与原结果查询投影；新增一个只读batch操作，无迁移或业务状态写入 |
| 整批完成度，不能把本页冒充全部 | 后端先读取整批轻子执行和TaskRun事实，汇总后分页；真实3目标API以limit1读取，计数仍为3，各页一致；API结果保留逐次进度 |
| 执行时间可信 | Loop继承批次创建时间不作为脚本开始；取TaskRun实际RUNNING历史。提交但未运行的目标时间为空，状态等待。单元测试及3目标顺序执行开始时间校验 |
| 引擎成功不等于目标成功 | 5kXL4XCS3e9XXlI9FeOYCs：引擎SUCCESS，目标失败，完成1/1且失败1；IDENTITY_CONFLICT在目标行可见；注册Schema验证结果沿原权限消费 |
| 返回内容有明确位置 | 点设备展开任务过程/尝试、返回结果、命令输出与文件；实际stdout START/RETURN、stderr EXPECTED_FAILURE、return.txt内容读取通过 |
| 空文本不能隐藏执行过程 | 历史失败执行零文本日志仍展示设备结果和configure提交/运行/结束；空白日志换成短说明，输出面板紧凑且不占满主区域 |
| Global Design System§1/§7/§8/§9，Component Stack | 沿原Shell、路由、项目适配、Table、Button、Badge和Select，复用原日志流/筛选/复制下载；无第二套页面体系 |
| 真实浏览器 | Chromium1440/1920/1280；历史失败、设备返回/文件、实时进度无需刷新推进到3/3，错误计数1；截图和browser-result.json |

验证：新投影的5项定向Go测试，以及既有Flows/httpapi包通过；OpenAPI/Go/TS沿原工具生成并通过漂移检查；TS/Vite、受影响ESLint、21项Node回归通过。API结果中的validated_responses为实际Schema校验数。使用现有隔离QA项目和断网Ubuntu Docker任务，无SSH、设备配置命令或CMDB更新。既有本地试运行退出3的回归也通过：collector SUCCESS仍显示脚本失败，见local-trial-regression.json。临时鉴权session清理。

当前HTTP2.7.0，原契约变化见contracts/FLOWS-API-BASELINE.md §10与API清单。客户端权限不能替代后端验证：batch先校验项目与flows.read，业务结果额外沿autojobs.execution.read及精确原绑定关联；外项目执行404实测。目标清单未知时展示实际迭代/任务单元，不猜设备数；已结束但未返回的目标标未报告，不补造成功。

首期使用Kestra2.0.7原生200条轻执行分页、最多4并发TaskRun快照与现有3秒缓存计算整批状态；输出/文件按选择加载。未验证万级SLO、复杂多层Subflow的设备归并或新硬件场景；没有伪造历史stdout。原生偏移分页仍为动态窗口。工程任务目录、Flow编辑器、Fabric/Provision业务功能不属于本轮改动。
