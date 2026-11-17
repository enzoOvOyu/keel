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
      <span title={value}>
        {t("lc.state." + value, { defaultValue: value })}
      </span>
    </Badge>
  );
}
