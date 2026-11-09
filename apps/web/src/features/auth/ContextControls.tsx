import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap, csrfHeaders, APIError } from "@keel/api-client/index";
import { useSession } from "./session";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import { Button } from "@keel/ui/components/button";
export function ContextControls() {
  const { session, replace } = useSession();
  const { t } = useTranslation();
  const [cursor, setCursor] = useState<string>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const tenants = useQuery({
    queryKey: ["my-tenants", cursor],
    queryFn: async () =>
      unwrap(await api.GET("/auth/tenants", { params: { query: { cursor } } })),
    enabled: !!session,
  });
  const current = tenants.data?.items.find(
    (v) => v.tenant_id === session?.tenant_id,
  );
  return (
    <>
      <span className="hidden lg:inline">{session?.user.display_name}</span>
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
          <SelectTrigger className="w-44" aria-label={t("tenantSelect")}>
            <SelectValue placeholder={t("tenantSelect")} />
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
        <span>{current?.name || t("tenant")}</span>
      )}
      <span>{t("project")}</span>
      <Button
        size="sm"
        variant="ghost"
        onClick={async () => {
          try {
            unwrap(
              await api.POST("/auth/logout", {
                params: { header: csrfHeaders() },
              }),
            );
            await replace();
          } catch (error) {
            if (
              error instanceof APIError &&
              error.code === "INVALID_CREDENTIALS"
            ) {
              await replace();
            } else {
              setError(t("saveFailed"));
            }
          }
        }}
      >
        {t("logout")}
      </Button>
      {error && (
        <span role="alert" className="text-destructive">
          {error}
        </span>
      )}
    </>
  );
}
