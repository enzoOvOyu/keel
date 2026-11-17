import { useTranslation } from "react-i18next";
import { Badge } from "@keel/ui/components/badge";
import { Activity, CircleCheck, CircleAlert } from "lucide-react";
export const isActiveState = (value: string) =>
  [
    "CREATED",
    "QUEUED",
    "RUNNING",
    "RETRYING",
    "RESTARTED",
    "KILLING",
    "PAUSED",
  ].includes(value);
export function NativeState({ value }: { value: string }) {
  const { t } = useTranslation();
  const labels: Record<string, string> = {
    SUCCESS: "success",
    FAILED: "failed",
    RUNNING: "running",
    CREATED: "queued",
    QUEUED: "queued",
    RETRYING: "running",
    PAUSED: "paused",
    KILLED: "cancelled",
    WARNING: "warning",
  };
  return (
    <Badge
      variant="outline"
      className={
        "gap-1.5 " +
        (value === "SUCCESS"
          ? "text-success border-success/20 bg-success-subtle"
          : value === "FAILED"
            ? "text-destructive border-destructive/20"
            : value === "WARNING"
              ? "text-warning"
              : "text-muted-foreground")
      }
    >
      {value === "SUCCESS" ? (
        <CircleCheck className="size-3" />
      ) : value === "FAILED" ? (
        <CircleAlert className="size-3" />
      ) : (
        <Activity className="size-3" />
      )}
      {labels[value] && <span>{t("flows." + labels[value])}</span>}
      <span className="font-mono text-xs">{value}</span>
    </Badge>
  );
}
