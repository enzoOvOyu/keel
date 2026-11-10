import i18n from "i18next";
i18n.addResourceBundle(
  "zh",
  "translation",
  {
    retirement: {
      title: "退役资产",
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
      help: "Retirement records your reason and preserves identity and history. Placement, connection and component facts remain intact; record actual engineering changes in their sections.",
      reason: "Reason for retirement",
      confirm: "Confirm retirement",
    },
  },
  true,
  true,
);
