import i18n from "../../i18n";
const pairs: Record<string, [string, string]> = {
  platform: ["GPU 数据中心工程平台", "GPU DATA CENTER ENGINEERING"],
  brandTitle: [
    "让复杂工程，\n有序交付。",
    "Complex infrastructure.\nClear delivery.",
  ],
  brandDescription: [
    "连接规划、实施与工程事实。为 GPU 数据中心建立可追溯的交付工作空间。",
    "Connect planning, implementation and engineering evidence in one traceable workspace for GPU data centers.",
  ],
  brandFoot: [
    "从工程规划，到可信交付。",
    "From engineering intent to verified delivery.",
  ],
  evidence: ["规划 · 实施 · 验证", "PLAN · BUILD · VERIFY"],
  welcome: ["欢迎回到 Keel", "Welcome to Keel"],
  loginIntro: [
    "登录你的工程工作空间。",
    "Sign in to your engineering workspace.",
  ],
  usernamePlaceholder: ["输入用户名", "Enter your username"],
  passwordPlaceholder: ["输入密码", "Enter your password"],
  showPassword: ["显示密码", "Show password"],
  hidePassword: ["隐藏密码", "Hide password"],
  signingIn: ["正在登录…", "Signing in…"],
  accessHelp: [
    "需要访问权限？请联系你的平台管理员。",
    "Need access? Contact your platform administrator.",
  ],
  loginFooter: [
    "面向工程交付的统一工作空间",
    "A shared workspace for engineering delivery",
  ],
  providerError: [
    "暂时无法获取 SSO 登录方式，本地登录仍可用。",
    "SSO providers could not be loaded. Local sign-in is available.",
  ],
  orSSO: ["或使用组织账号", "Or continue with your organization"],
  tenantLabel: ["租户", "Tenant"],
  projectLabel: ["项目", "Project"],
  deploymentLabel: ["部署", "Deployment"],
  currentTenant: ["当前租户", "Current tenant"],
  chooseTenant: ["选择租户", "Select tenant"],
  nextPhase: [
    "将在项目与部署阶段开放",
    "Available in the Project & Deployment phase",
  ],
  search: ["搜索页面…", "Search pages…"],
  searchTitle: ["查找页面", "Find a page"],
  searchDescription: [
    "查找当前权限范围内的工作空间与管理页面。",
    "Find workspace and admin pages available to your account.",
  ],
  noPages: ["没有匹配的页面", "No matching pages"],
  notifications: ["通知", "Notifications"],
  notificationTitle: [
    "通知中心尚未接入",
    "Notifications are not connected yet",
  ],
  notificationBody: [
    "工程事件通知将在相关工作流开放后接入。当前可在概览查看平台连接状态。",
    "Engineering event notifications will arrive with the related workflows. Check platform connectivity in Overview.",
  ],
  userMenu: ["用户菜单", "User menu"],
  account: ["账号", "Account"],
  stageHint: ["后续工程阶段", "Upcoming engineering phase"],
  navFoot: ["工程交付工作空间", "Engineering workspace"],
  overviewLabel: ["工作空间 / 概览", "WORKSPACE / OVERVIEW"],
  overviewIntro: [
    "掌握平台连接状态，准备下一项工程交付。",
    "Your platform at a glance. A clear starting point for engineering delivery.",
  ],
  serviceDescription: [
    "支撑工程工作流的基础连接",
    "The connections behind your engineering workflows",
  ],
  autoRefresh: ["每 30 秒检查", "Checks every 30 seconds"],
  checked: ["最近检查", "Last checked"],
  notChecked: ["等待检查", "Awaiting check"],
  databaseDescription: ["工程数据与身份信息", "Engineering data & identity"],
  storageDescription: ["文件与工程制品", "Files & engineering artifacts"],
  secretsDescription: ["加密凭证管理", "Encrypted credential storage"],
  logsDescription: ["平台事件与运行日志", "Platform events & operational logs"],
  connected: ["连接正常", "Connected"],
  unknown: ["状态未知", "Unknown"],
  stale: ["上次检查结果", "Previous check"],
  contextIntro: ["从明确的工程上下文开始", "Start with the right context"],
  emptyTitle: ["准备你的工程工作空间", "Prepare your engineering workspace"],
  emptyDescription: [
    "这里将承载你的项目与部署。先准备好组织和成员，项目能力将在下一阶段开放。",
    "Your projects and deployments will live here. Set up your organization and members while project capabilities are prepared for the next phase.",
  ],
  manageTenants: ["管理租户", "Manage tenants"],
  viewStages: ["查看项目阶段", "View project phase"],
  tenantStep: ["组织与成员", "Organization & membership"],
  projectStep: ["目标与交付", "Goals & delivery"],
  deploymentStep: ["范围与实施", "Scope & implementation"],
  nextAvailable: ["下一阶段开放", "Available next phase"],
  workspaceReady: [
    "先建立组织上下文，再开启项目交付。",
    "Establish organizational context before starting project delivery.",
  ],
  viewSettings: ["平台设置", "Platform settings"],
  workspaceStatus: ["工程交付，从这里开始", "Engineering delivery starts here"],
  searchScope: ["页面导航", "Page navigation"],
};
for (const [language, index] of [
  ["zh-CN", 0],
  ["en-US", 1],
] as const)
  i18n.addResourceBundle(
    language,
    "translation",
    {
      design: Object.fromEntries(
        Object.entries(pairs).map(([key, value]) => [key, value[index]]),
      ),
    },
    true,
    true,
  );
