# Flows Studio：任务控制与配置整改验收

本阶段在 `/tmp/keel-flows-controls`、`fix/flows-studio-controls` 独立实施；独立预览 `http://localhost:5186`，复用现有后端/权限，仅在已有 QA 项目写入明确命名的 `qa_studio_controls_*` 和回归演示 Flow。不合并主工作区，不重启其业务服务。

## 原设计与实现映射

依据用户本轮整改方案，以及 `keel-v2-master-spec/KEEL-FLOWS-Kestra.md` §5.1–5.4、全局 Design System §12–14 和 Component Stack 的表单/图形/项目上下文规范。

| 要求 | 实现与实际验收 |
| --- | --- |
| 脚本优先，保留必要流程控制 | 统一新增任务入口；Shell/Python、顺序/并行、If、Loop、LoopUntil、Dag、Subflow、Log。按真实插件 Schema 读取结果启用，失败可重试；容器/分支可添加任务，流程级 errors/finally 也有入口。七种控制结构均通过当前 Kestra 原生校验。 |
| 配置具有明确意义 | 当前插件 Schema 决定字段是否存在、必填及类型；控制/参数常用字段有用途、引用方法和默认语义。默认镜像和 Runner 只作摘要，高级区域才允许覆盖；已弃用字段不再供新增，已有字段保留到高级设置。没有高级项的任务不显示空的高级入口。 |
| 输入到脚本的完整传参路径 | 流程设置定义类型、默认值、必填、说明；脚本可绑定流程输入和 Loop 当前项到环境变量。真实运行时覆盖 message，Python 收到覆盖值与当前项；Loop 两个分支均有实际日志证据。 |
| 可选配置可删除 | 移除按钮删除 YAML 键并清理本地已添加状态，字段可再次添加。浏览器实际设置并移除 failFast，读取保存后的 source 确认不存在该字段。 |
| 单一 YAML 定义，画布不制造关系 | 继续局部 AST Patch；Canvas 折叠原生内部路由，显示真实任务与分支，每条投影边保留原生 edge IDs；支持控制流纵向布局。DAG 连接只修改同组原生依赖，不改变条件/循环包含关系。任务标识提交时更新已知依赖/输出表达式引用，保留无关脚本文本。 |
| YAML/帮助按需使用 | 删除重复的任务 YAML 编辑区域，进入唯一流程 YAML 模式并定位当前任务；插件 Markdown 文档按需展开。选控制任务时从脚本切回画布，切任务重置 Inspector 滚动。 |
| 流程输入与触发器独立 | 固定流程设置入口，输入表单与触发方式分区；Schedule 插件实际可用才允许添加，明确手动/API与自动调度的区别。新 Schedule 默认停用；支持 Cron/时区/启停/移除及自动触发输入映射。已有未知输入类型/触发器扩展不被表单重建丢弃，可转高级模式。 |

## 已执行验证

- 17 项 Node 定向测试通过：AST 边界、依赖/循环、任务控制结构、输入类型与默认值、可选字段删除、ID与输出引用更新、真实边成员与分支标签。
- TypeScript、受影响 ESLint、Vite 构建通过。既有 Monaco/ELK 大分包及 Library 混合导入提示保留。
- `tests/flows/studio_controls_browser.cjs`：1440/1920 浏览器新增、输入定义、停用 Schedule、Loop→If→Python/Log、绑定参数、移除可选字段、真实校验/保存/刷新，页面/API错误为0。
- 本次显式设置 `KEEL_RUN_LOCAL_QA=1`，经运行表单填写参数，执行本地打印/日志任务。父执行与两个 Loop 子执行均 SUCCESS；实际预期消息见 result.json。未执行 SSH、设备命令、AI 或 CMDB 写入；没有启用测试定时调度。
- 七种控制流原生校验回执：native-control-validation.json。
- 补充实际浏览器检查：配置默认环境隐藏/高级展开、画布选择、Schedule输入映射、1280×800、English 1920×1080；extra-result.json。实际截图以 final-* 为最新视图，execution-1920.png 为真实执行回执页面。

重跑浏览器需通过环境变量提供授权 QA session 和 project；不得把凭据写入 Git。默认脚本只校验保存；只有显式 `KEEL_RUN_LOCAL_QA=1` 才启动脚本内固定的本地 QA 任务。

- 最终原脚本DAG交互回归（添加、连线移除/重连、实际校验保存、刷新）：script-regression/；本轮导航/URL恢复/当前任务YAML/流程级errors/finally：navigation-result.json。
- 临时QA验收session已清理；当前5174/5186及API健康均200，主工作区Flows/HANDOFF无新增修改。

## 边界

- 本阶段无 HTTP API、OpenAPI、后端、迁移、生成类型或依赖变更；所有读写沿现有 Keel Flows API。前端投影不是第二套工作流引擎。
- 日常脚本/控制流本轮已验证；未知复杂插件、未支持的输入/触发器配置仍使用高级 YAML，不声称实现 Kestra 所有语法的表单编辑器。
- 手动设置的自定义镜像是否可执行取决于现有 Runner 环境；表单不会把任意镜像标记成已验证。
- 原始输入默认值/触发器扩展保留；任意动态计算的任务引用无法自动重写，仍需按真实 Kestra 校验结果处理。
