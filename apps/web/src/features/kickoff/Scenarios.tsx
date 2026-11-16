import { Navigate, useSearchParams } from "@/routing";
import { useTranslation } from "react-i18next";
import { KickoffLayout } from "./Layout";
import { ScenarioPreparationWorkspace } from "./InteractiveScenarios";

export function KickoffScenarios() {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  return (
    <KickoffLayout
      title={w("场景准备", "Scenario preparation")}
      description={w(
        "复用已识别资料、CMDB 工程事实和可用型号配置，按消费场景补齐真正缺少的信息。",
        "Reuse recognized sources, CMDB facts and available model configurations; complete only the information each consumer needs.",
      )}
    >
      <ScenarioPreparationWorkspace sourceImport />
    </KickoffLayout>
  );
}

// 保留原拓扑准备书签，统一进入相同的分类菜单与详情布局。
export function SourceTopologyPreparation() {
  const [params] = useSearchParams();
  const next = new URLSearchParams(params);
  next.set("scenario", "topology");
  return <Navigate to={`/kickoff/scenarios?${next}`} replace />;
}
