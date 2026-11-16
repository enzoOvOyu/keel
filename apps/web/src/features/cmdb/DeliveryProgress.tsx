import { useTranslation } from "react-i18next";
import type { components } from "@keel/api-client/schema";
import { Badge } from "@keel/ui/components/badge";
type S = components["schemas"];
export function DeliveryBadge({
  progress,
}: {
  progress?: S["CmdbProjectDeliveryProgress"] | null;
}) {
  const { i18n } = useTranslation();
  const en = i18n.language.startsWith("en");
  if (!progress) return null;
  return (
    <Badge
      variant={progress.state === "network_complete" ? "default" : "outline"}
      className={
        progress.state === "network_implementing"
          ? "border-primary/25 bg-primary/5 text-primary"
          : ""
      }
    >
      {progress.state === "planning"
        ? en
          ? "Planning"
          : "规划中"
        : progress.state === "network_implementing"
          ? en
            ? "Network implementation in progress"
            : "网络实施中"
          : en
            ? "Network implementation complete"
            : "网络实施完成"}
    </Badge>
  );
}
