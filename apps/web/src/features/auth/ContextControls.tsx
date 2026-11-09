import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Building2, ChevronDown, Folder, Layers } from "lucide-react";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import { useSession } from "./session";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import { Button } from "@keel/ui/components/button";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@keel/ui/components/tooltip";
export function ContextControls() {
  const { session, replace } = useSession();
  const { t } = useTranslation();
  const queryClient = useQueryClient();
  const [cursor, setCursor] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const tenants = useQuery({
    queryKey: ["my-tenants", cursor],
    queryFn: async () =>
      unwrap(await api.GET("/auth/tenants", { params: { query: { cursor } } })),
    enabled: !!session,
  });
  const current = queryClient
    .getQueriesData<typeof tenants.data>({ queryKey: ["my-tenants"] })
    .flatMap(([, data]) => data?.items || [])
    .find((v) => v.tenant_id === session?.tenant_id);
  return (
    <div className="flex min-w-0 items-center gap-1 md:gap-2">
      <Building2 className="hidden size-4 shrink-0 text-muted-foreground sm:block" />
      {(session?.tenant_count || 0) > 1 ? (
        <Select
          value={session?.tenant_id || ""}
          disabled={busy}
          onValueChange={async (id) => {
            setBusy(true);
            setError("");
            try {
              const next = unwrap(
                await api.POST("/auth/tenant/switch", {
                  params: { header: csrfHeaders() },
                  body: { tenant_id: id },
                }),
              );
              await replace(next);
            } catch {
              setError(t("saveFailed"));
            } finally {
              setBusy(false);
            }
          }}
        >
          <SelectTrigger
            aria-label={t("tenantSelect")}
            className="h-8 w-28 border-transparent bg-transparent px-2 shadow-none sm:w-40"
          >
            <SelectValue>
              {current?.name ||
                t(
                  session?.tenant_id
                    ? "design.currentTenant"
                    : "design.chooseTenant",
                )}
            </SelectValue>
          </SelectTrigger>
          <SelectContent>
            {tenants.data?.items.map((v) => (
              <SelectItem
                key={v.tenant_id}
                value={v.tenant_id}
                disabled={v.status !== "active"}
              >
                {v.name}
              </SelectItem>
            ))}
            {cursor && (
              <Button variant="ghost" onClick={() => setCursor(undefined)}>
                {t("firstPage")}
              </Button>
            )}
            {tenants.data?.has_more && (
              <Button
                variant="ghost"
                onClick={() =>
                  setCursor(tenants.data?.next_cursor || undefined)
                }
              >
                {t("nextPage")}
              </Button>
            )}
          </SelectContent>
        </Select>
      ) : (
        <span className="max-w-28 truncate text-xs font-medium sm:max-w-40">
          {current?.name || t("design.chooseTenant")}
        </span>
      )}
      {(
        [
          ["design.projectLabel", Folder],
          ["design.deploymentLabel", Layers],
        ] as const
      ).map(([label, Icon]) => (
        <Tooltip key={label}>
          <TooltipTrigger asChild>
            <span
              tabIndex={0}
              className="hidden items-center gap-2 border-l pl-3 text-muted-foreground lg:flex"
              aria-label={`${t(label)} · ${t("design.nextPhase")}`}
            >
              <Button disabled variant="ghost" size="sm" className="gap-2 px-1">
                <Icon className="size-3.5" />
                {t(label)}
                <ChevronDown className="size-3" />
              </Button>
            </span>
          </TooltipTrigger>
          <TooltipContent>{t("design.nextPhase")}</TooltipContent>
        </Tooltip>
      ))}
      {error && (
        <span role="alert" className="text-xs text-destructive">
          {error}
        </span>
      )}
    </div>
  );
}
