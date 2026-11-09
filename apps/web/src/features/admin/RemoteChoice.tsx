import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import { Input } from "@keel/ui/components/input";
import { Button } from "@keel/ui/components/button";
import { Choice, errorKey } from "./common";

type Source = "users" | "tenants" | "roles" | "providers" | "models";
export function RemoteChoice({
  name,
  label,
  source,
  tenantId,
}: {
  name: string;
  label: string;
  source: Source;
  tenantId?: string;
}) {
  const { t } = useTranslation();
  const [q, setQ] = useState("");
  const [cursor, setCursor] = useState<string>();
  const query = useQuery({
    queryKey: ["choice", source, tenantId, q, cursor],
    queryFn: async () => {
      const query = { q, cursor, limit: 50 };
      if (source === "users") {
        const page = tenantId
          ? unwrap(
              await api.GET("/tenants/{tenant_id}/members", {
                params: { path: { tenant_id: tenantId }, query },
              }),
            )
          : unwrap(await api.GET("/admin/users", { params: { query } }));
        return {
          ...page,
          options: page.items
            .filter((v) => v.status === "active")
            .map((v) => ({
              value: v.user_id,
              label: v.display_name + " · " + v.username,
            })),
        };
      }
      if (source === "tenants") {
        const page = unwrap(
          await api.GET("/admin/tenants", { params: { query } }),
        );
        return {
          ...page,
          options: page.items.map((v) => ({
            value: v.tenant_id,
            label: v.name,
          })),
        };
      }
      if (source === "roles") {
        const page = unwrap(
          await api.GET("/admin/roles", { params: { query } }),
        );
        return {
          ...page,
          options: page.items
            .filter((v) => v.scope === "tenant" || v.scope === "platform")
            .map((v) => ({
              value: v.role_id,
              label: v.name + " · " + v.scope,
            })),
        };
      }
      if (source === "providers") {
        const page = unwrap(
          await api.GET("/admin/ai/providers", { params: { query } }),
        );
        return {
          ...page,
          options: page.items.map((v) => ({
            value: v.provider_id,
            label: v.display_name,
          })),
        };
      }
      const page = unwrap(
        await api.GET("/admin/ai/models", { params: { query } }),
      );
      return {
        ...page,
        options: page.items
          .filter((v) => v.test_status === "passed")
          .map((v) => ({ value: v.model_id, label: v.provider_model_name })),
      };
    },
  });
  return (
    <div className="space-y-2">
      <Choice name={name} label={label} options={query.data?.options || []} />
      <Input
        aria-label={t("search") + " · " + t(label)}
        placeholder={t("search")}
        value={q}
        onChange={(e) => {
          setQ(e.target.value);
          setCursor(undefined);
        }}
      />
      {query.error && <p role="alert">{t(errorKey(query.error))}</p>}
      <div className="flex gap-2">
        <Button
          type="button"
          variant="ghost"
          disabled={!cursor}
          onClick={() => setCursor(undefined)}
        >
          {t("firstPage")}
        </Button>
        <Button
          type="button"
          variant="ghost"
          disabled={!query.data?.has_more}
          onClick={() => setCursor(query.data?.next_cursor || undefined)}
        >
          {t("nextPage")}
        </Button>
      </div>
    </div>
  );
}
