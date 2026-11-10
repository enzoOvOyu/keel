import i18n from "i18next";
i18n.addResourceBundle(
  "zh",
  "translation",
  {
    retirement: {
      title: "退役资产",
      batchTitle: "批量退役",
      assignTitle: "设置项目归属",
      assignConfirm: "确认关联",
      assignReason: "关联说明（可选）",
      projectOnly: "仅关联项目",
      assignHelp:
        "将所选资产关联到有权限的项目或部署。保留资产身份和既有历史；成功后结束创建者待关联权限。已有关联的冲突逐项显示，不会静默转移或覆盖。",
      help: "确认后将记录退役原因并保留资产身份和历史。现有上架、连接和组件事实不会自动结束；请按实际工程变更在对应分区处理。",
      reason: "退役原因",
      confirm: "确认退役",
    },
  },
  true,
  true,
);
i18n.addResourceBundle(
  "en",
  "translation",
  {
    retirement: {
      title: "Retire asset",
      batchTitle: "Retire selected",
      assignTitle: "Assign project",
      assignConfirm: "Confirm assignment",
      assignReason: "Assignment note (optional)",
      projectOnly: "Project only",
      assignHelp:
        "Associate selected assets with an authorized project or deployment. Preserve identity and history; successful association consumes creator pending access. Existing association conflicts are reported per asset, never silently transferred or overwritten.",
      help: "Retirement records your reason and preserves identity and history. Placement, connection and component facts remain intact; record actual engineering changes in their sections.",
      reason: "Reason for retirement",
      confirm: "Confirm retirement",
    },
  },
  true,
  true,
);
