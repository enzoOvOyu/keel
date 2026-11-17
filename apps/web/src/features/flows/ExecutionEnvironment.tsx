import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import { Skeleton } from "@keel/ui/components/skeleton";
import { Field } from "../admin/common";
import { FlowErrorNotice } from "./Notice";
export type ExecutionEnvironment =
  components["schemas"]["WorkbenchExecutionEnvironment"];
export function useExecutionEnvironments(project: string) {
  return useQuery({
    queryKey: ["flows-wb", project, "execution-environments"],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/execution-environments", {
          signal,
          params: { header: { "X-Project-ID": project } },
        }),
      ),
    staleTime: 60000,
    retry: false,
  });
}
export function ExecutionEnvironmentPicker({
  project,
  value,
  disabled,
  onChange,
}: {
  project: string;
  value?: string;
  disabled: boolean;
  onChange: (environment: ExecutionEnvironment) => void;
}) {
  const { t } = useTranslation(),
    environments = useExecutionEnvironments(project);
  const selected = environments.data?.items.find(
    (e) => e.image_ref === value || e.image_tag === value,
  );
  return (
    <section className="space-y-3 rounded-md border bg-muted/10 p-3">
      <h3 className="text-xs font-semibold">{t("wb.executionEnvironment")}</h3>
      {environments.isPending && <Skeleton className="h-9" />}
      <FlowErrorNotice
        error={environments.error}
        retry={() => void environments.refetch()}
      />
      {environments.data && (
        <Field label={t("wb.executionImage")} help={t("wb.executionImageHint")}>
          <Select
            disabled={disabled}
            value={selected?.environment_id || "__current"}
            onValueChange={(id) => {
              const env = environments.data.items.find(
                (e) => e.environment_id === id,
              );
              if (env?.available) onChange(env);
            }}
          >
            <SelectTrigger
              aria-label={t("wb.executionImage")}
              className="w-full"
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {!selected && (
                <SelectItem value="__current">
                  {t(
                    value
                      ? "wb.customEnvironment"
                      : "wb.environmentNotSelected",
                  )}
                </SelectItem>
              )}
              {environments.data.items.map((e) => (
                <SelectItem
                  key={e.environment_id}
                  value={e.environment_id}
                  disabled={!e.available}
                >
                  {e.name}
                  {!e.available ? " · " + t("wb.environmentUnavailable") : ""}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </Field>
      )}
      <p className="break-all font-mono text-xs" title={value}>
        {selected?.image_tag || value || t("wb.environmentNotSelected")}
      </p>
      {selected?.image_ref && (
        <p className="break-all text-[11px] text-muted-foreground">
          {selected.image_ref}
        </p>
      )}
      {selected && (
        <details>
          <summary className="cursor-pointer text-xs font-medium">
            {t("wb.environmentTools")}
          </summary>
          <p className="mt-2 break-words font-mono text-xs leading-5 text-muted-foreground">
            {selected.tools.join(" · ")}
          </p>
          {selected.limitations.map((v) => (
            <p key={v} className="mt-1 text-xs text-muted-foreground">
              {v}
            </p>
          ))}
          {selected.verified_at && (
            <p className="mt-1 text-xs text-muted-foreground">
              {t("wb.environmentVerifiedAt")}:{" "}
              {new Date(selected.verified_at).toLocaleString()}
            </p>
          )}
        </details>
      )}
      {environments.data?.items
        .filter((e) => !e.available)
        .map((e) => (
          <p
            key={e.environment_id}
            className="text-xs leading-5 text-muted-foreground"
          >
            {e.name}: {e.unavailable_reason}
          </p>
        ))}
    </section>
  );
}
