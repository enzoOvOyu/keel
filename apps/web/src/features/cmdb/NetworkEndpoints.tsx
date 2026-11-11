import "./endpoint-i18n";
import { useState } from "react";
import { useSearchParams } from "react-router-dom";
import { useForm, useWatch } from "react-hook-form";
import {
  useQuery,
  useInfiniteQuery,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Plus, Loader2 } from "lucide-react";
import { toast } from "sonner";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { Tabs, TabsList, TabsTrigger } from "@keel/ui/components/tabs";
import { Field, ErrorNotice, DateValue, CopyValue } from "../admin/common";
import { useEngineering } from "../project/context";
import { useCatalogScope } from "./catalog-api";
import { useAsset, useCommandHeaders } from "./api";
import { CatalogRows } from "./CatalogTables";
type Port = components["schemas"]["CmdbPort"];
type Interface = components["schemas"]["CmdbInterface"];
type Endpoint = Port | Interface;
function localTime(value = new Date()) {
  return new Date(value.getTime() - value.getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 19);
}
const speed = (value: number | null | undefined) =>
  value == null ? null : `${(value / 1e9).toLocaleString()} Gbit/s`;
export function NetworkEndpoints({
  assetId,
  planning = false,
  templates = [],
  templateEvidence,
  onSaved,
}: {
  assetId: string;
  planning?: boolean;
  templates?: components["schemas"]["CmdbPortTemplate"][];
  templateEvidence?: string;
  onSaved?: () => void;
}) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const engineering = useEngineering();
  const cache = useQueryClient();
  const [params, setParams] = useSearchParams();
  const kind =
    params.get("endpoint_kind") === "interface" ? "interface" : "port";
  const cursor = params.get("endpoint_cursor") || undefined;
  const valid = params.get("endpoint_valid_at") || undefined;
  const known = params.get("endpoint_known_at") || undefined;
  const [edit, setEdit] = useState<{
    kind: "port" | "interface";
    item?: Endpoint;
  }>();
  const form = useForm({
    defaultValues: {
      valid: valid ? localTime(new Date(valid)) : "",
      known: known ? localTime(new Date(known)) : "",
    },
  });
  const canEdit = engineering.data?.permissions.includes("cmdb.assets.update");
  const query = useQuery({
    queryKey: [
      "cmdb",
      ...scope,
      "endpoints",
      assetId,
      kind,
      cursor,
      valid,
      known,
    ],
    retry: false,
    queryFn: async () =>
      kind === "port"
        ? unwrap(
            await api.GET("/cmdb/assets/{assetId}/ports", {
              params: {
                path: { assetId },
                query: { cursor, valid_at: valid, known_at: known, limit: 50 },
              },
            }),
          )
        : unwrap(
            await api.GET("/cmdb/assets/{assetId}/interfaces", {
              params: {
                path: { assetId },
                query: { cursor, valid_at: valid, known_at: known, limit: 50 },
              },
            }),
          ),
  });
  const update = (key: string, value: string) =>
    setParams((p) => {
      const next = new URLSearchParams(p);
      if (value) next.set(key, value);
      else next.delete(key);
      if (key !== "endpoint_cursor") next.delete("endpoint_cursor");
      return next;
    });
  const done = async () => {
    setEdit(undefined);
    onSaved?.();
    await cache.invalidateQueries({ queryKey: ["cmdb"] });
  };
  return (
    <section className="space-y-5" aria-label={t("ep.title")}>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <Tabs value={kind} onValueChange={(v) => update("endpoint_kind", v)}>
          <TabsList>
            <TabsTrigger value="port">{t("ep.ports")}</TabsTrigger>
            <TabsTrigger value="interface">{t("ep.interfaces")}</TabsTrigger>
          </TabsList>
        </Tabs>
        <Button disabled={!canEdit} onClick={() => setEdit({ kind })}>
          <Plus />
          {t(kind === "port" ? "ep.recordPort" : "ep.recordInterface")}
        </Button>
      </div>
      <p className="max-w-4xl text-sm text-muted-foreground">{t("ep.help")}</p>
      {!canEdit && (
        <p className="text-sm text-muted-foreground">{t("ep.readOnly")}</p>
      )}
      <details className="rounded-lg border p-3">
        <summary className="cursor-pointer text-sm font-medium">
          {t("real.history")}
        </summary>
        <form
          className="mt-3 flex flex-wrap items-end gap-3"
          onSubmit={form.handleSubmit((v) =>
            setParams((p) => {
              const next = new URLSearchParams(p);
              for (const [key, value] of [
                ["endpoint_valid_at", v.valid],
                ["endpoint_known_at", v.known],
              ])
                if (value) next.set(key, new Date(value).toISOString());
                else next.delete(key);
              next.delete("endpoint_cursor");
              return next;
            }),
          )}
        >
          <Field label={t("hw.validAt")}>
            <Input type="datetime-local" step="1" {...form.register("valid")} />
          </Field>
          <Field label={t("hw.knownAt")}>
            <Input type="datetime-local" step="1" {...form.register("known")} />
          </Field>
          <Button variant="outline">{t("mig.queryHistory")}</Button>
          <Button
            type="button"
            variant="ghost"
            onClick={() => {
              form.reset({ valid: "", known: "" });
              setParams((p) => {
                const next = new URLSearchParams(p);
                next.delete("endpoint_valid_at");
                next.delete("endpoint_known_at");
                next.delete("endpoint_cursor");
                return next;
              });
            }}
          >
            {t("real.current")}
          </Button>
        </form>
      </details>
      <ErrorNotice error={query.error} retry={() => void query.refetch()} />
      {query.isPending ? (
        <Skeleton className="h-32" />
      ) : query.data?.items.length ? (
        <CatalogRows<Endpoint>
          items={query.data.items}
          columns={[
            {
              accessorKey: "name",
              header: t("ep.name"),
              cell: ({ row }) => (
                <span className="block min-w-32 max-w-56 whitespace-normal break-all font-medium">
                  {row.original.name}
                </span>
              ),
            },
            {
              id: "kind",
              header: t("ep.kind"),
              cell: ({ row }) =>
                "port_kind" in row.original
                  ? row.original.port_kind
                  : row.original.interface_kind,
            },
            {
              id: "component",
              header: t("ep.component"),
              cell: ({ row }) => (
                <span className="block min-w-32 max-w-48 whitespace-normal break-all">
                  {row.original.component_display_name || t("ep.device")}
                </span>
              ),
            },
            ...(kind === "port"
              ? [
                  {
                    id: "supported",
                    header: t("ep.capability"),
                    cell: ({ row }: { row: { original: Endpoint } }) =>
                      "supported_speed_bps" in row.original &&
                      row.original.supported_speed_bps.length
                        ? row.original.supported_speed_bps
                            .map(speed)
                            .join(" / ")
                        : t("ep.unknown"),
                  },
                  {
                    id: "configured",
                    header: t("ep.configured"),
                    cell: ({ row }: { row: { original: Endpoint } }) =>
                      "configured_speed_bps" in row.original
                        ? speed(row.original.configured_speed_bps) ||
                          t("ep.unknown")
                        : null,
                  },
                  {
                    id: "oper",
                    header: t("ep.operational"),
                    cell: ({ row }: { row: { original: Endpoint } }) =>
                      "oper_speed_bps" in row.original
                        ? speed(row.original.oper_speed_bps) || t("ep.unknown")
                        : null,
                  },
                  {
                    id: "guid",
                    header: "IB Port GUID",
                    cell: ({ row }: { row: { original: Endpoint } }) =>
                      "ib_port_guid" in row.original
                        ? row.original.ib_port_guid || t("ep.unknown")
                        : t("ep.unknown"),
                  },
                ]
              : [
                  {
                    id: "purpose",
                    header: t("ep.purpose"),
                    cell: ({ row }: { row: { original: Endpoint } }) =>
                      "network_purpose" in row.original
                        ? row.original.network_purpose
                        : null,
                  },
                  {
                    id: "port_mapping",
                    header: t("ep.port"),
                    cell: ({ row }: { row: { original: Endpoint } }) =>
                      "port_name" in row.original
                        ? row.original.port_name || t("ep.unmapped")
                        : t("ep.unmapped"),
                  },
                  {
                    id: "mac",
                    header: "MAC",
                    cell: ({ row }: { row: { original: Endpoint } }) =>
                      "mac_address" in row.original
                        ? row.original.mac_address || t("ep.unknown")
                        : null,
                  },
                ]),
            {
              id: "fact",
              header: t("ep.fact"),
              cell: ({ row }) => (
                <Badge variant="outline">
                  {t("ep." + row.original.fact_state)}
                </Badge>
              ),
            },
            {
              id: "source",
              header: t("ep.source"),
              cell: ({ row }) => (
                <div className="min-w-40 max-w-56 whitespace-normal break-all text-xs">
                  <p>{row.original.provenance[0]?.evidence_ref}</p>
                  <DateValue value={row.original.provenance[0]?.observed_at} />
                </div>
              ),
            },
            {
              id: "action",
              header: t("real.action"),
              cell: ({ row }) => (
                <Button
                  size="sm"
                  variant="outline"
                  disabled={!canEdit || !!valid || !!known}
                  onClick={() => setEdit({ kind, item: row.original })}
                >
                  {t("ep.correct")}
                </Button>
              ),
            },
            {
              id: "identity",
              header: t("ep.identity"),
              cell: ({ row }) => <CopyValue value={row.original.ci_id} />,
            },
          ]}
        />
      ) : (
        !query.isError && (
          <p className="rounded-lg border border-dashed p-5 text-sm text-muted-foreground">
            {t("ep.empty")}
          </p>
        )
      )}
      <div className="flex gap-2">
        {cursor && (
          <Button variant="ghost" onClick={() => update("endpoint_cursor", "")}>
            {t("cm.first")}
          </Button>
        )}
        {query.data?.has_more && (
          <Button
            variant="outline"
            onClick={() =>
              update("endpoint_cursor", query.data?.next_cursor || "")
            }
          >
            {t("cm.next")}
          </Button>
        )}
      </div>
      <Sheet
        open={!!edit}
        onOpenChange={(v) => {
          if (!v) setEdit(undefined);
        }}
      >
        <SheetContent className="w-full overflow-y-auto sm:max-w-xl">
          <SheetHeader>
            <SheetTitle>
              {t(
                edit?.item
                  ? "ep.correct"
                  : edit?.kind === "port"
                    ? "ep.recordPort"
                    : "ep.recordInterface",
              )}
            </SheetTitle>
            <SheetDescription>{t("ep.evidenceHelp")}</SheetDescription>
          </SheetHeader>
          {edit && (
            <div className="p-6">
              <EndpointForm
                key={edit.item?.ci_id || edit.kind}
                assetId={assetId}
                planning={planning}
                templates={templates}
                templateEvidence={templateEvidence}
                kind={edit.kind}
                item={edit.item}
                done={done}
              />
            </div>
          )}
        </SheetContent>
      </Sheet>
    </section>
  );
}
function EndpointForm({
  assetId,
  planning = false,
  templates = [],
  templateEvidence,
  kind,
  item,
  done,
}: {
  assetId: string;
  planning?: boolean;
  templates?: components["schemas"]["CmdbPortTemplate"][];
  templateEvidence?: string;
  kind: "port" | "interface";
  item?: Endpoint;
  done: () => Promise<void>;
}) {
  const { t, i18n } = useTranslation();
  const scope = useCatalogScope();
  const headers = useCommandHeaders();
  const asset = useAsset(assetId);
  const [at] = useState(() => localTime());
  const form = useForm({
    defaultValues: {
      name: item?.name || "",
      component: item?.component_id || "asset",
      kind: item
        ? "port_kind" in item
          ? item.port_kind
          : item.interface_kind
        : kind === "port"
          ? planning
            ? ""
            : "ethernet"
          : "physical",
      state: (item?.fact_state || (planning ? "planned" : "observed")) as
        "planned" | "observed",
      valid: at,
      evidence: "",
      guid: item && "ib_port_guid" in item ? item.ib_port_guid || "" : "",
      mac: item && "mac_address" in item ? item.mac_address || "" : "",
      purpose:
        item && "network_purpose" in item ? item.network_purpose : "unknown",
      port:
        item && "port_id" in item && kind === "interface"
          ? item.port_id || "none"
          : "none",
      speeds:
        item && "supported_speed_bps" in item
          ? item.supported_speed_bps.join(", ")
          : "",
    },
  });
  const values = useWatch({ control: form.control });
  const hardware = useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "endpoint-components", assetId],
    initialPageParam: undefined as string | undefined,
    retry: false,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/assets/{assetId}/components", {
          params: {
            path: { assetId },
            query: { cursor: pageParam, limit: 50 },
          },
        }),
      ),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
  });
  const ports = useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "interface-port-options", assetId],
    enabled: kind === "interface",
    initialPageParam: undefined as string | undefined,
    retry: false,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/assets/{assetId}/ports", {
          params: {
            path: { assetId },
            query: { cursor: pageParam, limit: 50 },
          },
        }),
      ),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
  });
  const mutation = useMutation({
    mutationFn: async (v: typeof form.formState.defaultValues) => {
      if (!v) throw new Error(t("p1.formError"));
      const common = {
        name: v.name!,
        component_id: v.component === "asset" ? null : v.component!,
        fact_state: v.state!,
        valid_from: new Date(v.valid!).toISOString(),
        evidence_ref: v.evidence!,
      };
      if (kind === "port") {
        const body: components["schemas"]["CmdbPortRecord"] = {
          ...common,
          port_kind: v.kind!,
          supported_speed_bps: v.speeds?.trim()
            ? v.speeds.split(",").map((s) => Number(s.trim()))
            : [],
          ib_port_guid: v.guid?.trim() || null,
        };
        const header = {
          ...headers({
            body,
            endpoint: item?.ci_id,
            revision: asset.data!.revision,
          }),
          "If-Match": String(asset.data!.revision),
        };
        return item
          ? unwrap(
              await api.PUT("/cmdb/assets/{assetId}/ports/{endpointId}", {
                params: { path: { assetId, endpointId: item.ci_id }, header },
                body,
              }),
            )
          : unwrap(
              await api.POST("/cmdb/assets/{assetId}/ports", {
                params: { path: { assetId }, header },
                body,
              }),
            );
      }
      const body: components["schemas"]["CmdbInterfaceRecord"] = {
        ...common,
        interface_kind: v.kind!,
        network_purpose: v.purpose!,
        mac_address: v.mac?.trim() || null,
        port_id: v.port === "none" ? null : v.port!,
      };
      const header = {
        ...headers({
          body,
          endpoint: item?.ci_id,
          revision: asset.data!.revision,
        }),
        "If-Match": String(asset.data!.revision),
      };
      return item
        ? unwrap(
            await api.PUT("/cmdb/assets/{assetId}/interfaces/{endpointId}", {
              params: { path: { assetId, endpointId: item.ci_id }, header },
              body,
            }),
          )
        : unwrap(
            await api.POST("/cmdb/assets/{assetId}/interfaces", {
              params: { path: { assetId }, header },
              body,
            }),
          );
    },
    onSuccess: async () => {
      toast.success(t("ep.saved"));
      await done();
    },
  });
  const kinds = Array.from(
    new Set([
      values.kind || "other",
      ...(kind === "port"
        ? ["ethernet", "infiniband", "management", "other"]
        : ["physical", "bond", "vlan", "loopback", "management", "other"]),
    ]),
  );
  return (
    <form
      className="space-y-4"
      onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
    >
      <ErrorNotice error={asset.error} retry={() => void asset.refetch()} />
      {planning && !item && kind === "port" && templates.length > 0 && (
        <Field
          label={
            i18n.language.startsWith("zh")
              ? "采用型号端口模板"
              : "Adopt a model port template"
          }
        >
          <Select
            onValueChange={(path) => {
              const port = templates.find((p) => p.template_path === path);
              if (!port) return;
              form.setValue("name", port.name);
              form.setValue("kind", port.port_kind);
              form.setValue("speeds", port.supported_speed_bps.join(", "));
              form.setValue("state", "planned");
              if (templateEvidence) form.setValue("evidence", templateEvidence);
            }}
          >
            <SelectTrigger
              aria-label={
                i18n.language.startsWith("zh")
                  ? "型号端口模板"
                  : "Model port template"
              }
            >
              <SelectValue
                placeholder={
                  i18n.language.startsWith("zh")
                    ? "选择预期端口，带入规格"
                    : "Choose an expected port to reuse its specifications"
                }
              />
            </SelectTrigger>
            <SelectContent>
              {templates
                .filter((p) => !p.component_template_ref)
                .map((p) => (
                  <SelectItem key={p.template_path} value={p.template_path}>
                    {p.name} · {p.port_kind}
                  </SelectItem>
                ))}
            </SelectContent>
          </Select>
        </Field>
      )}
      <Field label={t("ep.name")} error={!!form.formState.errors.name}>
        <Input
          {...form.register("name", {
            required: true,
            validate: (v) => !!v.trim(),
          })}
        />
      </Field>
      <div className="grid gap-4 sm:grid-cols-2">
        <Field label={t("ep.kind")}>
          <Select
            value={values.kind}
            onValueChange={(v) => form.setValue("kind", v)}
          >
            <SelectTrigger aria-label={t("ep.kind")}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {kinds.map((v) => (
                <SelectItem key={v} value={v}>
                  {t("ep." + v, { defaultValue: v })}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </Field>
        <Field label={t("ep.fact")}>
          <Select
            disabled={!!item}
            value={values.state}
            onValueChange={(v) => {
              form.setValue("state", v as "planned" | "observed");
              form.setValue("port", "none");
              if (v === "planned") {
                form.setValue("guid", "");
                form.setValue("mac", "");
              }
            }}
          >
            <SelectTrigger aria-label={t("ep.fact")}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {!planning && (
                <SelectItem value="observed">{t("ep.observed")}</SelectItem>
              )}
              <SelectItem value="planned">{t("ep.planned")}</SelectItem>
            </SelectContent>
          </Select>
        </Field>
      </div>
      <ErrorNotice
        error={hardware.error}
        retry={() => void hardware.refetch()}
      />
      <Field label={t("ep.component")}>
        <Select
          disabled={!!item}
          value={values.component}
          onValueChange={(v) => {
            form.setValue("component", v);
            form.setValue("port", "none");
          }}
        >
          <SelectTrigger aria-label={t("ep.component")}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="asset">{t("ep.device")}</SelectItem>
            {hardware.data?.pages
              .flatMap((p) => p.items)
              .filter((p) =>
                ["nic", "hca", "dpu", "board", "tray_module", "other"].includes(
                  p.component_type,
                ),
              )
              .map((p) => (
                <SelectItem key={p.ci_id} value={p.ci_id}>
                  {p.display_name}
                </SelectItem>
              ))}
          </SelectContent>
        </Select>
      </Field>
      {hardware.hasNextPage && (
        <Button
          type="button"
          variant="outline"
          onClick={() => void hardware.fetchNextPage()}
        >
          {t("cm.next")}
        </Button>
      )}
      {kind === "port" ? (
        <>
          <Field label={t("ep.speeds")} error={!!form.formState.errors.speeds}>
            <Input
              {...form.register("speeds", {
                validate: (v) =>
                  !v.trim() ||
                  v
                    .split(",")
                    .every(
                      (s) =>
                        !!s.trim() &&
                        Number.isSafeInteger(Number(s)) &&
                        Number(s) >= 0,
                    ),
              })}
            />
          </Field>
          {values.kind === "infiniband" && values.state === "observed" && (
            <Field label={t("ep.guid")}>
              <Input
                disabled={
                  !!item && "ib_port_guid" in item && !!item.ib_port_guid
                }
                {...form.register("guid")}
              />
            </Field>
          )}
        </>
      ) : (
        <>
          <Field
            label={t("ep.purpose")}
            error={!!form.formState.errors.purpose}
          >
            <Input
              {...form.register("purpose", {
                required: true,
                validate: (v) => !!v.trim(),
              })}
            />
          </Field>
          {values.state === "observed" && (
            <Field label={t("ep.mac")}>
              <Input {...form.register("mac")} />
            </Field>
          )}
          <ErrorNotice error={ports.error} retry={() => void ports.refetch()} />
          <Field label={t("ep.port")}>
            <Select
              value={values.port}
              onValueChange={(v) => form.setValue("port", v)}
            >
              <SelectTrigger aria-label={t("ep.port")}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="none">{t("ep.unmapped")}</SelectItem>
                {ports.data?.pages
                  .flatMap((p) => p.items)
                  .filter(
                    (p) =>
                      (p.component_id || "asset") === values.component &&
                      p.fact_state === values.state,
                  )
                  .map((p) => (
                    <SelectItem key={p.ci_id} value={p.ci_id}>
                      {p.name}
                    </SelectItem>
                  ))}
              </SelectContent>
            </Select>
          </Field>
          {ports.hasNextPage && (
            <Button
              type="button"
              variant="outline"
              onClick={() => void ports.fetchNextPage()}
            >
              {t("cm.next")}
            </Button>
          )}
        </>
      )}
      <Field label={t("ep.valid")}>
        <Input
          type="datetime-local"
          step="1"
          {...form.register("valid", { required: true })}
        />
      </Field>
      <Field label={t("ep.source")} error={!!form.formState.errors.evidence}>
        <Input
          {...form.register("evidence", {
            required: true,
            validate: (v) => !!v.trim(),
          })}
        />
      </Field>
      <ErrorNotice error={mutation.error} retry={() => void asset.refetch()} />
      <Button disabled={!asset.data || mutation.isPending}>
        {mutation.isPending && <Loader2 className="animate-spin" />}
        {t(
          item
            ? "ep.correct"
            : kind === "port"
              ? "ep.recordPort"
              : "ep.recordInterface",
        )}
      </Button>
    </form>
  );
}
