import i18n from "i18next";
import { initReactI18next } from "react-i18next";
const resources = {
  "zh-CN": {
    translation: {
      close: "关闭",
      brand: "Keel",
      foundation: "工程基础",
      workspace: "工作空间",
      data: "工程数据",
      infrastructure: "基础设施",
      administration: "管理",
      overview: "概览",
      projects: "项目",
      cmdb: "CMDB",
      kickoff: "开局",
      kickoffEntry: {
        locked: "已冻结",
        selected: "已选用",
        selectedProject: "本项目已选择：{{mode}}",
        lockedDescription:
          "本项目已选择{{mode}}。为避免两种开局同时写入工程数据，此入口已冻结，不能切换。",
        unavailable: "当前项目不可使用",
        continue: "继续开局",
        select: "选择此方式",
        confirmTitle: "确认项目开局方式",
        confirmDescription:
          "确认选用“{{mode}}”后，本项目将仅能使用此方式，另一种开局将被冻结。已有工程数据不会被清空。",
        confirm: "确认选用",
        cancel: "取消",
        noReadPermission: "你没有查看本项目开局的权限。",
        noSelectPermission: "需要资料导入权限才能选择开局方式",
        pendingWarning:
          "交互式工程开局的具体流程尚待接入。现在选用后，资料导入开局也会被冻结。",
        title: "选择开局方式",
        description: "每个项目只能确认一种开局方式，确认后另一种方式将被冻结。",
        sourcesTitle: "智能资料导入开局",
        sourcesDescription:
          "从设备清单、落位表和端接资料开始，智能识别工程信息，完成核对、采用、入库与场景准备。",
        interactiveTitle: "交互式工程开局",
        interactiveDescription:
          "通过交互式流程开展工程准备，无需以资料上传作为第一步。",
        enterSources: "进入资料开局",
        enterInteractive: "查看工程开局入口",
        pending: "待接入",
        pendingDescription: "交互式工程开局的独立入口。",
        reservedTitle: "工程开局流程待接入",
        reservedDescription:
          "具体交互流程将在后续任务中接入。当前项目和已有资料不受影响。",
        back: "返回选择开局方式",
        changeMode: "开局方式",
        switchHint: "开局模式在项目内持久保存，确认后不可切换。",
      },

      topology: "拓扑",
      fabric: "网络实施",
      provision: "装机",
      admin: "平台管理",
      planned: "计划中",
      environment: "开发环境",
      tenant: "租户未选择",
      project: "项目未选择",
      deployment: "部署未选择",
      context: "工程上下文",
      contextHelp:
        "登录与项目功能将在后续阶段开放。当前没有已验证的租户、项目或部署上下文。",
      subtitle: "平台连接状态与工程工作空间",
      health: "基础服务状态",
      database: "数据库",
      storage: "对象存储",
      secrets: "密钥存储",
      logs: "日志后端",
      available: "可用",
      unavailable: "不可用",
      loading: "正在检查服务…",
      error: "无法连接基础服务",
      retry: "重新检查",
      language: "切换语言",
      navigation: "切换侧栏",
      phase: "Phase 0",
      plannedHelp: "此模块尚未进入实施阶段。",
      notFound: "页面不存在",
      home: "返回概览",
      request: "请求编号",
      ready: "服务就绪",
    },
  },
  "en-US": {
    translation: {
      close: "Close",
      brand: "Keel",
      foundation: "Engineering foundation",
      workspace: "Workspace",
      data: "Engineering data",
      infrastructure: "Infrastructure",
      administration: "Administration",
      overview: "Overview",
      projects: "Projects",
      cmdb: "CMDB",
      kickoff: "Kickoff",
      kickoffEntry: {
        locked: "Locked",
        selected: "Selected",
        selectedProject: "Project kickoff mode: {{mode}}",
        lockedDescription:
          "This project uses {{mode}}. This entry is locked to prevent both kickoff workflows from writing engineering data.",
        unavailable: "Unavailable for this project",
        continue: "Continue kickoff",
        select: "Select this mode",
        confirmTitle: "Confirm project kickoff mode",
        confirmDescription:
          "Choosing “{{mode}}” permanently selects it for this project and locks the other kickoff mode. Existing engineering data is preserved.",
        confirm: "Confirm selection",
        cancel: "Cancel",
        noReadPermission:
          "You do not have permission to view kickoff for this project.",
        noSelectPermission:
          "Source import permission is required to select a mode",
        pendingWarning:
          "The interactive workflow is not yet available. Selecting it now will also lock source kickoff.",
        title: "Choose how to start",
        description:
          "Each project uses one kickoff mode. Confirming a mode locks the other option.",
        sourcesTitle: "Intelligent source kickoff",
        sourcesDescription:
          "Start with inventories, rack plans and connection schedules. Recognize engineering information, then review, adopt, commit and prepare scenarios.",
        interactiveTitle: "Interactive engineering kickoff",
        interactiveDescription:
          "Begin engineering preparation through an interactive workflow, without uploading sources first.",
        enterSources: "Enter source kickoff",
        enterInteractive: "View engineering kickoff entry",
        pending: "Not yet available",
        pendingDescription:
          "A dedicated entry for interactive engineering kickoff.",
        reservedTitle: "Engineering kickoff workflow is not yet available",
        reservedDescription:
          "The interactive workflow will be added in a subsequent task. Your project and existing sources remain available.",
        back: "Back to kickoff options",
        changeMode: "Kickoff options",
        switchHint:
          "Your confirmed choice is saved for this project and cannot be changed.",
      },

      topology: "Topology",
      fabric: "Fabric",
      provision: "Provision",
      admin: "Admin",
      planned: "Planned",
      environment: "Development",
      tenant: "No tenant selected",
      project: "No project selected",
      deployment: "No deployment selected",
      context: "Engineering context",
      contextHelp:
        "Login and project features arrive in later phases. No tenant, project or deployment context has been verified.",
      subtitle: "Platform connectivity and engineering workspace",
      health: "Foundation services",
      database: "Database",
      storage: "Object storage",
      secrets: "Secret store",
      logs: "Log backend",
      available: "Available",
      unavailable: "Unavailable",
      loading: "Checking services…",
      error: "Cannot connect to foundation services",
      retry: "Check again",
      language: "Switch language",
      navigation: "Toggle sidebar",
      phase: "Phase 0",
      plannedHelp: "This module has not entered its implementation phase.",
      notFound: "Page not found",
      home: "Back to overview",
      request: "Request ID",
      ready: "Service ready",
    },
  },
};
const saved = localStorage.getItem("keel.locale");
void i18n.use(initReactI18next).init({
  resources,
  lng: saved === "en-US" ? "en-US" : "zh-CN",
  fallbackLng: "zh-CN",
  interpolation: { escapeValue: false },
});
i18n.on("languageChanged", (lang) => {
  document.documentElement.lang = lang;
  localStorage.setItem("keel.locale", lang);
});
document.documentElement.lang = i18n.language;
export default i18n;
