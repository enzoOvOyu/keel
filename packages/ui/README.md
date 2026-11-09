共享 UI 使用官方 shadcn/ui Radix new-york registry，由 `npx shadcn@3.8.5 add sidebar-07 badge -y -c apps/web` 安装。AppShell 基于 sidebar-07 结构，移除示例用户、团队、项目和无效动作。仅保留当前消费的 primitives。

Keel 改动：语义 tokens、240/64px 侧栏、确定性 skeleton、统一 cn 导入、i18n 可访问标签。React 19 / Tailwind 4，精确解析版本在根 package-lock.json；不添加第二套组件库。Phase 1 已接入 TanStack Table 8 / React Hook Form / Zod；登录页使用官方 login-03，表格/对话框/选择器/表单字段来自同一官方 registry。

上游源码：https://github.com/shadcn-ui/ui ，MIT license 见 THIRD-PARTY-LICENSE.txt。
