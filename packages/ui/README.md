共享 UI 来自官方 shadcn/ui Radix new-york registry（CLI 3.8.5），使用 React 19 / Tailwind 4。AppShell 基于 sidebar-07；表单、表格、Dialog、Sheet、Select、DropdownMenu、Alert、Sonner 等沿用官方组件与交互。登录页采用官方双栏登录 block 的组合思路，实际视觉以现有全局规范为准。

唯一规范：`keel-v2-master-spec/01-platform-foundation/KEEL-GLOBAL-DESIGN-SYSTEM.md`。Keel 的语义 tokens、248/64px 侧栏、64px Topbar、双语与响应式样式集中于本包；模块只组合业务布局，不定义第二套视觉体系。TanStack Table / RHF / Zod 沿用既有选择，不增加竞争组件库。

字体为自托管 Inter（Google Fonts v20，Latin）和 Noto Sans SC（v41，unicode 分片），仅按当前文本加载所需 WOFF2；全部分片约 4.34 MiB，登录页实测加载约 0.4 MiB。`src/fonts/fonts.css` 为静态字体声明，OFL 许可证同目录保存，运行时不请求 Google Fonts。获取源：Google Fonts CSS2 API 与 github.com/google/fonts 的 ofl/inter、ofl/notosanssc。字体不是 UI 组件依赖。

上游组件源码：https://github.com/shadcn-ui/ui ，MIT license 见 THIRD-PARTY-LICENSE.txt。Sonner 2.0.8 为 shadcn 官方推荐 Toast 实现；精确依赖版本见根 package-lock.json。

P1 rebuild adds official shadcn Command/Popover (CLI 3.8.5, cmdk 1.1.1) for searchable cursor-backed selectors; no second UI library. Standard controls are 40px; page padding is 24px desktop/16px mobile, as required by the current global authority.
