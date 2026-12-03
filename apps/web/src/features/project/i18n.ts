import i18n from "i18next";
const words: Record<string, [string, string]> = {
  projects: ["工程项目", "Projects"],
  projectHelp: [
    "围绕项目组织交付范围、部署与团队权限。",
    "Organize delivery scope, deployments and team access.",
  ],
  create: ["创建项目", "Create project"],
  name: ["项目名称", "Project name"],
  code: ["项目编码", "Project code"],
  customer: ["客户", "Customer"],
  customerReference: ["客户参考编号", "Customer reference"],
  owner: ["负责人", "Owner"],
  members: ["成员", "Members"],
  updated: ["更新时间", "Updated"],
  overview: ["交付概览", "Delivery overview"],
  deployments: ["部署", "Deployments"],
  settings: ["项目设置", "Project settings"],
  deleteProject: ["彻底删除项目", "Permanently delete project"],
  deleteProjectPending: ["正在清理项目…", "Deleting project…"],
  deleteProjectFailed: [
    "项目清理未完成，可以重新尝试。",
    "Project deletion did not complete. You can retry.",
  ],
  deleteProjectImpact: [
    "删除项目及其专属工程数据，此操作不可恢复。",
    "Delete the project and its project-owned engineering data. This cannot be undone.",
  ],
  deleteProjectConfirm: [
    "确认彻底删除「{{name}}」及其专属工程数据？",
    "Permanently delete “{{name}}” and its project-owned engineering data?",
  ],

  draft: ["草稿", "Draft"],
  active: ["进行中", "Active"],
  on_hold: ["暂停", "On hold"],
  completed: ["已完成", "Completed"],
  archived: ["已归档", "Archived"],
  all: ["全部状态", "All statuses"],
  allMembers: ["我参与的项目", "My projects"],
  owned: ["我负责的项目", "Owned by me"],
  updatedSort: ["最近更新", "Recently updated"],
  nameSort: ["名称排序", "Name"],
  empty: ["开始第一个工程项目", "Start your first project"],
  emptyHelp: [
    "建立项目范围、负责人和团队，再添加具体部署。",
    "Define the scope, owner and team, then add deployments.",
  ],
  scope: ["项目范围", "Project scope"],
  scopeHelp: [
    "项目绑定当前租户，编码创建后不可修改。",
    "Projects belong to the current tenant. The code cannot change after creation.",
  ],
  restore: ["恢复项目", "Restore project"],
  archive: ["归档项目", "Archive project"],
  archiveImpact: [
    "归档后项目及其部署只读，已有成员、历史和审计记录保留。",
    "The project and its deployments become read-only. Membership, history and audit records are preserved.",
  ],
  readOnly: [
    "项目已归档。具备项目管理权限的用户可点击“恢复项目”，恢复后可继续工程操作。",
    "This project is archived. Users with project update permission can restore it to resume engineering work.",
  ],
  transfer: ["转移负责人", "Transfer ownership"],
  transferHelp: [
    "新负责人必须是本租户的有效用户，将获得 DL 项目权限；原负责人保留原有成员权限。",
    "The new owner must be an active tenant member and receives DL access. The previous owner retains existing membership.",
  ],
  createDeployment: ["添加部署", "Add deployment"],
  deploymentName: ["部署名称", "Deployment name"],
  deploymentCode: ["部署编码", "Deployment code"],
  deploymentHelp: [
    "一个部署代表具体的集群、园区或交付阶段。",
    "A deployment represents a concrete cluster, site rollout or delivery phase.",
  ],
  architecture: ["目标架构", "Target architecture"],
  type: ["部署类型", "Deployment type"],
  start: ["计划开始", "Planned start"],
  end: ["计划结束", "Planned end"],
  sitePending: [
    "物理站点由 CMDB 管理，P3 接入后选择；不在此重复创建站点。",
    "Physical sites belong to CMDB. Site selection arrives in P3.",
  ],
  archiveDeployment: ["归档部署", "Archive deployment"],
  archiveDeploymentImpact: [
    "该部署将只读，历史记录继续保留。",
    "The deployment becomes read-only and its history is preserved.",
  ],
  addMember: ["添加成员", "Add member"],
  role: ["项目角色", "Project role"],
  memberHelp: [
    "只从当前租户选择成员；项目授权不会扩展到其他项目。",
    "Select existing tenant members. Access never extends to other projects.",
  ],
  removeMember: ["移除成员", "Remove member"],
  removeImpact: [
    "该成员立即失去本项目权限。移除负责人前必须先转移负责人。",
    "Access to this project is revoked immediately. Transfer ownership before removing the owner.",
  ],
  sourceHelp: [
    "查看工程准备、实施与交付状态。工程模块将按阶段接入，未接入时明确显示未知。",
    "Track engineering preparation, implementation and delivery. Source modules become available in later phases; unavailable states remain unknown.",
  ],
  sourceUnavailable: [
    "模块尚未接入，暂无可靠状态。",
    "Source module is not integrated; no reliable state is available.",
  ],
  sourceUnknown: ["状态未知", "Unknown"],
  sourceRevision: ["源版本", "Source revision"],
  freshness: ["更新时间", "Updated"],
  activity: ["近期项目活动", "Recent project activity"],
  noActivity: ["暂无项目活动", "No project activity yet"],
  noReleases: [
    "尚无可展示的工程发布。后续模块接入后，显示真实发布与阻塞信息。",
    "No engineering releases are available. Real releases and blockers will appear when source modules are integrated.",
  ],
  selectProject: ["选择项目", "Select project"],
  selectProjectToContinue: ["请先选择项目", "Select a project to continue"],
  noAccessibleProjects: ["暂无可访问的项目", "No accessible projects"],
  selectDeployment: ["全部部署", "All deployments"],
  open: ["打开项目", "Open project"],
  select: ["切换到此部署", "Use this deployment"],
  unknown: ["未知", "Unknown"],
  notAllowed: [
    "你没有该项目的访问权限，或项目不属于当前租户。",
    "The project is unavailable in your current tenant or permissions.",
  ],
  status: ["状态", "Status"],
  noDeployments: ["还没有部署", "No deployments yet"],
  noDeploymentsHelp: [
    "将具体集群或交付阶段添加到这个项目。",
    "Add a concrete cluster or delivery phase to this project.",
  ],
  noMembersHelp: [
    "项目创建时已建立负责人权限。",
    "Owner access is established when the project is created.",
  ],
  description: ["项目说明", "Description"],
  save: ["保存更改", "Save changes"],
  cancel: ["取消", "Cancel"],
  back: ["返回项目", "Back to projects"],
  roleRequired: ["请选择成员和项目角色。", "Choose a member and project role."],
  clearOwner: ["全部负责人", "All owners"],
  context: ["工程上下文", "Engineering context"],
  ownerConflict: [
    "请先在项目设置中转移负责人。",
    "Transfer ownership in project settings first.",
  ],
};
for (const [lng, index] of [
  ["zh-CN", 0],
  ["en-US", 1],
] as const)
  i18n.addResourceBundle(
    lng,
    "translation",
    {
      p2: Object.fromEntries(
        Object.entries(words).map(([k, v]) => [k, v[index]]),
      ),
    },
    true,
    true,
  );

i18n.addResourceBundle(
  "zh-CN",
  "translation",
  {
    p2: {
      source: {
        UNKNOWN: "状态未知",
        NOT_STARTED: "尚未开始",
        STALE: "输入已过期",
        BLOCKED: "受阻",
        READY: "已就绪",
        COMPLETED: "已完成",
      },
    },
  },
  true,
  true,
);
i18n.addResourceBundle(
  "en-US",
  "translation",
  {
    p2: {
      source: {
        UNKNOWN: "Unknown",
        NOT_STARTED: "Not started",
        STALE: "Stale inputs",
        BLOCKED: "Blocked",
        READY: "Ready",
        COMPLETED: "Completed",
      },
    },
  },
  true,
  true,
);

i18n.addResourceBundle(
  "zh-CN",
  "translation",
  {
    p2: {
      activityLabels: {
        "project.save": "保存项目",
        "project.archive": "归档项目",
        "project.member.save": "更新项目成员",
        "project.member.remove": "移除项目成员",
        "deployment.save": "保存部署",
        "deployment.archive": "归档部署",
        "project.context.switch": "切换工程上下文",
      },
    },
  },
  true,
  true,
);
i18n.addResourceBundle(
  "en-US",
  "translation",
  {
    p2: {
      activityLabels: {
        "project.save": "Project saved",
        "project.archive": "Project archived",
        "project.member.save": "Project member updated",
        "project.member.remove": "Project member removed",
        "deployment.save": "Deployment saved",
        "deployment.archive": "Deployment archived",
        "project.context.switch": "Engineering context selected",
      },
    },
  },
  true,
  true,
);
