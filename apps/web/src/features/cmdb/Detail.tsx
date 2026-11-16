import { DeliveryBadge } from "./DeliveryProgress";
import "./asset360-i18n";
import { RetireAsset } from "./RetireAsset";
import { AssetHistory } from "./AssetHistory";
import {
  AssetOverview,
  AssetTypeIcon,
  useAssetPresentation,
} from "./AssetOverview";
import "./identity-history-i18n";

import { Placements } from "./Placements";
import { Connections } from "./Connections";
import { NetworkEndpoints } from "./NetworkEndpoints";
import {
  Tabs,
  TabsList,
  TabsTrigger,
  TabsContent,
} from "@keel/ui/components/tabs";
import { HardwareInventory } from "./Hardware";
import { ModelBinding } from "./ModelBinding";
import { useState } from "react";
import { Link, useParams, useSearchParams } from "@/routing";
import { useTranslation } from "react-i18next";
import { useForm, useWatch } from "react-hook-form";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowLeft,
  Pencil,
  Loader2,
  Link2,
  MoreHorizontal,
} from "lucide-react";
import { toast } from "sonner";
import { api, unwrap, csrfHeaders, APIError } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Input } from "@keel/ui/components/input";
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
} from "@keel/ui/components/dropdown-menu";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { ErrorNotice, Field, DateValue, CopyValue } from "../admin/common";
import { useEngineering } from "../project/context";
import { useAsset, type Asset } from "./api";
function localIdentityTime(value: string | null) {
  if (!value) return "";
  const time = new Date(value);
  if (Number.isNaN(time.getTime())) return "";
  return new Date(time.getTime() - time.getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 19);
}
const networkAssetTypes = [
  "server",
  "switch",
  "router",
  "storage_appliance",
  "bmc_or_manager",
  "switch_tray",
  "storage",
  "compute_tray",
  "rack_scale_system",
  "network_device",
  "management_server",
];
export function AssetSummary({ asset }: { asset: Asset }) {
  const { t } = useTranslation();
  return (
    <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-6 gap-y-4 text-sm">
      <dt className="text-muted-foreground">{t("cm.type")}</dt>
      <dd>{t("cm." + asset.asset_type, { defaultValue: asset.asset_type })}</dd>
      <dt className="text-muted-foreground">{t("cm.lifecycle")}</dt>
      <dd>
        <Badge variant="outline">{t("cm." + asset.lifecycle_state)}</Badge>
      </dd>
      <dt className="text-muted-foreground">{t("cm.assetFact")}</dt>
      <dd>{t("cm.fact_" + asset.fact_state)}</dd>
      <dt className="text-muted-foreground">{t("cm.revision")}</dt>
      <dd className="font-mono tabular-nums">{asset.revision}</dd>
      <dt className="text-muted-foreground">{t("cm.createdAt")}</dt>
      <dd>
        <DateValue value={asset.created_at} />
      </dd>
      <dt className="text-muted-foreground">{t("cm.ciId")}</dt>
      <dd className="min-w-0">
        <code className="break-all text-xs">{asset.ci_id}</code>
        <CopyValue value={asset.ci_id} />
      </dd>
    </dl>
  );
}
function EditAsset({ asset, onClose }: { asset: Asset; onClose: () => void }) {
  const { t } = useTranslation();
  const cache = useQueryClient();
  const defaults = {
    display_name: asset.display_name,
    device_subtype: asset.device_subtype || "",
    device_role: asset.device_role || "",
  };
  const form = useForm({ defaultValues: defaults });
  const values = useWatch({ control: form.control });
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const changes = (Object.keys(defaults) as (keyof typeof defaults)[]).filter(
    (key) =>
      values[key] !== defaults[key] &&
      (key !== "device_role" || asset.fact_state === "planned"),
  );
  const save = useMutation({
    mutationFn: async (v: typeof defaults) =>
      unwrap(
        await api.PATCH("/cmdb/assets/{assetId}", {
          params: {
            path: { assetId: asset.asset_id },
            header: { ...csrfHeaders(), "If-Match": String(asset.revision) },
          },
          body: Object.fromEntries(changes.map((key) => [key, v[key].trim()])),
        }),
      ),
    onSuccess: async () => {
      await cache.invalidateQueries({ queryKey: ["cmdb"] });
      toast.success(t("cm.saved"));
      onClose();
    },
  });
  const conflict =
    save.error instanceof APIError && save.error.code === "REVISION_MISMATCH";
  return (
    <Sheet
      open
      onOpenChange={(v) => {
        if (!v && !save.isPending) onClose();
      }}
    >
      <SheetContent className="sm:max-w-lg">
        <SheetHeader>
          <SheetTitle>{t("cm.editing")}</SheetTitle>
          <SheetDescription>{asset.display_name}</SheetDescription>
        </SheetHeader>
        <form
          onSubmit={form.handleSubmit((v) => save.mutate(v))}
          className="space-y-6 p-6"
        >
          <ErrorNotice error={save.error} />
          {conflict && (
            <p role="alert" className="text-sm text-warning">
              {t("cm.conflict")}
              <Button
                type="button"
                variant="ghost"
                onClick={() =>
                  void cache.invalidateQueries({ queryKey: ["cmdb"] })
                }
              >
                {t("cm.reload")}
              </Button>
            </p>
          )}
          <Field
            label={t("cm.name")}
            error={!!form.formState.errors.display_name}
          >
            <Input
              {...form.register("display_name", {
                required: true,
                validate: (v) => !!v.trim(),
              })}
            />
          </Field>
          <Field label={w("设备子类", "Device subtype")}>
            <Input {...form.register("device_subtype")} />
          </Field>
          {asset.fact_state === "planned" && (
            <Field label={w("工程角色", "Engineering role")}>
              <Input {...form.register("device_role")} />
            </Field>
          )}
          {changes.length > 0 && (
            <section className="rounded-lg border bg-muted/30 p-4">
              <h3 className="text-sm font-medium">
                {w("本次变更", "Changes to save")}
              </h3>
              <dl className="mt-3 space-y-3 text-sm">
                {changes.map((key) => (
                  <div key={key}>
                    <dt className="text-xs text-muted-foreground">
                      {key === "display_name"
                        ? t("cm.name")
                        : key === "device_role"
                          ? w("工程角色", "Engineering role")
                          : w("设备子类", "Device subtype")}
                    </dt>
                    <dd className="mt-1 break-words">
                      <span className="text-muted-foreground">
                        {defaults[key] || "—"}
                      </span>{" "}
                      → {values[key] || "—"}
                    </dd>
                  </div>
                ))}
              </dl>
            </section>
          )}
          <div className="flex justify-end gap-2">
            <Button
              type="button"
              variant="outline"
              onClick={onClose}
              disabled={save.isPending}
            >
              {t("cm.cancel")}
            </Button>
            <Button disabled={save.isPending || !changes.length}>
              {save.isPending && <Loader2 className="animate-spin" />}
              {t("cm.save")}
            </Button>
          </div>
        </form>
      </SheetContent>
    </Sheet>
  );
}
export function AssetDetail() {
  const { assetId } = useParams();
  const scope = useEngineering();
  return (
    <AssetDetailContent key={`${scope.data?.project_id || ""}:${assetId}`} />
  );
}
function AssetDetailContent() {
  const { assetId } = useParams();
  const [params, setParams] = useSearchParams();
  const { t, i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const scope = useEngineering();
  const query = useAsset(assetId);
  const presentation = useAssetPresentation(query.data);
  const cache = useQueryClient();
  const [edit, setEdit] = useState(false);
  const [binding, setBinding] = useState(false);
  const [cursor, setCursor] = useState<string>();
  const [identityNow, setIdentityNow] = useState(() =>
    new Date().toISOString(),
  );
  const allIdentityHistory = params.get("identity_history") === "all";
  const identityCut = new Date(
    Math.max(query.dataUpdatedAt || 0, Date.parse(identityNow)),
  ).toISOString();
  const identityValid = params.get("identity_valid_at") || identityCut;
  const identityKnown = params.get("identity_known_at") || identityCut;
  const [retiring, setRetiring] = useState(false);
  const [associationKey] = useState(() => crypto.randomUUID());
  const [validFrom] = useState(() => new Date().toISOString());
  const aliases = useQuery({
    queryKey: [
      "cmdb",
      scope.data?.tenant_id,
      scope.data?.project_id,
      scope.data?.deployment_id,
      "aliases",
      assetId,
      cursor,
      allIdentityHistory,
      identityValid,
      identityKnown,
    ],
    enabled: !!query.data && params.get("tab") === "identity",
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/ci/{ciId}/external-refs", {
          params: {
            path: { ciId: assetId! },
            query: {
              cursor,
              limit: 50,
              valid_at: allIdentityHistory ? undefined : identityValid,
              known_at: allIdentityHistory ? undefined : identityKnown,
            },
          },
        }),
      ),
  });
  const associate = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST("/cmdb/ci/{ciId}/project-assignments", {
          params: {
            path: { ciId: assetId! },
            header: { ...csrfHeaders(), "Idempotency-Key": associationKey },
          },
          body: {
            project_id: scope.data!.project_id!,
            ...(scope.data?.deployment_id
              ? { deployment_id: scope.data.deployment_id }
              : {}),
            valid_from: validFrom,
          },
        }),
      ),
    onSuccess: async () => {
      await cache.invalidateQueries({ queryKey: ["cmdb"] });
      toast.success(t("cm.created"));
    },
  });
  const a = presentation.asset;
  const requestedReturn = params.get("return_to");
  const listPath = `/projects/${scope.data?.project_id}/cmdb/assets`;
  const returnTo =
    requestedReturn &&
    (requestedReturn === listPath || requestedReturn.startsWith(listPath + "?"))
      ? requestedReturn
      : "/cmdb/assets";

  const canEdit = scope.data?.permissions.includes("cmdb.assets.update");
  return (
    <div className="space-y-6">
      <Link
        to={returnTo}
        className="inline-flex items-center gap-2 text-sm text-muted-foreground hover:text-foreground"
      >
        <ArrowLeft className="size-4" />
        {t("cm.assets")}
      </Link>
      <ErrorNotice error={query.error} retry={() => void query.refetch()} />
      {query.isPending ? (
        <Skeleton className="h-72" />
      ) : (
        a && (
          <>
            <header className="flex flex-wrap items-start justify-between gap-4">
              <div className="flex min-w-0 items-center gap-4">
                <span className="rounded-xl border bg-surface p-3 text-primary">
                  <AssetTypeIcon type={a.asset_type} className="size-6" />
                </span>
                <div className="min-w-0">
                  <h1 className="truncate text-2xl font-semibold tracking-tight">
                    {a.display_name}
                  </h1>
                  <div className="mt-2 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                    <span>
                      {t("cm." + a.asset_type, { defaultValue: a.asset_type })}
                    </span>
                    <DeliveryBadge progress={a.delivery_progress} />
                    {a.lifecycle_state !== "planned" && (
                      <span className="text-muted-foreground">
                        · {t("cm.lifecycle")}: {t("cm." + a.lifecycle_state)}
                      </span>
                    )}
                    <span>·</span>
                    <span>
                      {a.model_name ||
                        a.source_details?.model_name ||
                        w("型号未登记", "Model not recorded")}
                    </span>
                    {a.variant_name && <span>· {a.variant_name}</span>}
                    <CopyValue value={a.ci_id} />
                  </div>
                </div>
              </div>
              <div className="flex flex-wrap gap-2">
                <Button
                  variant="outline"
                  disabled={!canEdit}
                  onClick={() => setBinding(true)}
                >
                  <Link2 />
                  {t("catalog.bind")}
                </Button>
                <Button
                  variant="outline"
                  disabled={!canEdit}
                  onClick={() => setEdit(true)}
                >
                  <Pencil />
                  {t("cm.editing")}
                </Button>
                {a.lifecycle_state !== "retired" &&
                  a.lifecycle_state !== "replaced" && (
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button
                          variant="ghost"
                          size="icon"
                          aria-label={w("更多操作", "More actions")}
                        >
                          <MoreHorizontal className="size-4" />
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end">
                        <DropdownMenuItem
                          disabled={
                            !scope.data?.permissions.includes(
                              "cmdb.assets.retire",
                            )
                          }
                          onSelect={() => setRetiring(true)}
                        >
                          {t("retirement.title")}
                        </DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  )}
              </div>
            </header>
            {retiring && (
              <RetireAsset asset={a} onClose={() => setRetiring(false)} />
            )}
            {binding && (
              <ModelBinding
                key={a.asset_id}
                asset={a}
                onClose={() => setBinding(false)}
              />
            )}
            {a.project_assignments?.length === 0 && scope.data?.project_id && (
              <div className="flex flex-wrap items-center justify-between gap-4 rounded-lg border border-warning/30 bg-warning/5 p-4">
                <p className="text-sm">{t("cm.pendingHelp")}</p>
                <Button
                  variant="outline"
                  disabled={!canEdit || associate.isPending}
                  onClick={() => associate.mutate()}
                >
                  <Link2 />
                  {t("cm.associate")}
                </Button>
                <ErrorNotice error={associate.error} />
              </div>
            )}
            <ErrorNotice
              error={presentation.projection.error}
              retry={() => void presentation.projection.refetch()}
            />
            <Tabs
              value={
                params.get("tab") === "overview" ||
                params.get("tab") === "identity" ||
                params.get("tab") === "history" ||
                (params.get("tab") === "placements" && a.asset_type !== "cable")
                  ? params.get("tab")!
                  : networkAssetTypes.includes(a.asset_type) &&
                      ["network", "connections"].includes(
                        params.get("tab") || "",
                      )
                    ? params.get("tab")!
                    : params.get("tab") === "hardware" &&
                        [
                          "server",
                          "compute_tray",
                          "rack_scale_system",
                          "switch",
                          "storage_appliance",
                          "router",
                          "switch_tray",
                          "pdu",
                          "ups",
                          "power_shelf",
                        ].includes(a.asset_type)
                      ? "hardware"
                      : "overview"
              }
              onValueChange={(tab) =>
                setParams((p) => {
                  p.set("tab", tab);
                  return p;
                })
              }
              className="space-y-5"
            >
              <TabsList
                variant="line"
                className="max-w-full justify-start overflow-x-auto [&_[data-slot=tabs-trigger]]:flex-none"
              >
                <TabsTrigger value="overview">
                  {w("概览", "Overview")}
                </TabsTrigger>
                <TabsTrigger value="identity">
                  {w("身份标识", "Identifiers")}
                </TabsTrigger>
                {[
                  "server",
                  "compute_tray",
                  "rack_scale_system",
                  "switch",
                  "storage_appliance",
                  "router",
                  "switch_tray",
                  "pdu",
                  "ups",
                  "power_shelf",
                ].includes(a.asset_type) && (
                  <TabsTrigger value="hardware">
                    {t("hw.inventory")}
                  </TabsTrigger>
                )}
                {networkAssetTypes.includes(a.asset_type) && (
                  <>
                    <TabsTrigger value="network">{t("ep.title")}</TabsTrigger>
                    <TabsTrigger value="connections">
                      {t("conn.title")}
                    </TabsTrigger>
                  </>
                )}
                {a.asset_type !== "cable" && (
                  <TabsTrigger value="placements">
                    {t("place.title")}
                  </TabsTrigger>
                )}
                <TabsTrigger value="history">{t("activity.title")}</TabsTrigger>
              </TabsList>
              <TabsContent value="overview">
                <AssetOverview
                  key={a.ci_id}
                  asset={a}
                  onBind={canEdit ? () => setBinding(true) : undefined}
                />
              </TabsContent>
              <TabsContent value="history">
                <AssetHistory key={a.asset_id} id={a.asset_id} />
              </TabsContent>
              {a.asset_type !== "cable" && (
                <TabsContent value="placements">
                  <Placements
                    assetId={assetId!}
                    rack={a.asset_type === "rack"}
                  />
                </TabsContent>
              )}
              <TabsContent value="identity" className="space-y-6">
                <div className="grid gap-8 xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
                  <section className="rounded-xl border bg-surface p-6">
                    <h2 className="mb-6 text-base font-semibold">
                      {t("cm.identity")}
                    </h2>
                    <AssetSummary asset={a} />
                  </section>
                  <details className="rounded-xl border bg-surface p-6">
                    <summary className="cursor-pointer text-base font-semibold">
                      {t("cm.evidence")}
                    </summary>
                    <div className="mt-5 space-y-5">
                      {a.provenance.map((p, i) => (
                        <div
                          key={i}
                          className="space-y-2 border-b pb-4 text-sm last:border-0 last:pb-0"
                        >
                          <p className="break-words leading-6">
                            {p.evidence_ref}
                          </p>
                          <div className="flex flex-wrap gap-3 text-xs text-muted-foreground">
                            <span>
                              {t("cm.source")}: {p.source_system}
                            </span>
                            <DateValue value={p.observed_at} />
                          </div>
                          <p className="break-all font-mono text-xs text-muted-foreground">
                            {p.source_revision_id}
                          </p>
                        </div>
                      ))}
                    </div>
                  </details>
                </div>
                <section className="space-y-4">
                  <h2 className="text-base font-semibold">{t("cm.alias")}</h2>
                  <p className="text-sm text-muted-foreground">
                    {t(
                      allIdentityHistory
                        ? "identityHistory.allHelp"
                        : "identityHistory.cutHelp",
                    )}
                  </p>
                  <div className="flex flex-wrap gap-2">
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => {
                        setIdentityNow(new Date().toISOString());
                        setCursor(undefined);
                        const next = new URLSearchParams(params);
                        [
                          "identity_history",
                          "identity_valid_at",
                          "identity_known_at",
                        ].forEach((k) => next.delete(k));
                        setParams(next);
                      }}
                    >
                      {t("identityHistory.current")}
                    </Button>
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => {
                        setCursor(undefined);
                        const next = new URLSearchParams(params);
                        next.set("identity_history", "all");
                        setParams(next);
                      }}
                    >
                      {t("identityHistory.all")}
                    </Button>
                  </div>
                  <details className="text-sm">
                    <summary className="cursor-pointer text-muted-foreground">
                      {t("identityHistory.query")}
                    </summary>
                    <form
                      key={
                        params.get("identity_valid_at") +
                        ":" +
                        params.get("identity_known_at")
                      }
                      className="mt-3 flex flex-wrap items-end gap-3"
                      onSubmit={(event) => {
                        event.preventDefault();
                        const values = new FormData(event.currentTarget);
                        const next = new URLSearchParams(params);
                        next.delete("identity_history");
                        for (const key of ["valid_at", "known_at"]) {
                          const value = String(values.get(key) || "");
                          if (value)
                            next.set(
                              "identity_" + key,
                              new Date(value).toISOString(),
                            );
                          else next.delete("identity_" + key);
                        }
                        setIdentityNow(new Date().toISOString());
                        setCursor(undefined);
                        setParams(next);
                      }}
                    >
                      <Field label={t("identityHistory.valid")}>
                        <Input
                          type="datetime-local"
                          name="valid_at"
                          defaultValue={localIdentityTime(
                            params.get("identity_valid_at"),
                          )}
                          step="1"
                        />
                      </Field>
                      <Field label={t("identityHistory.known")}>
                        <Input
                          type="datetime-local"
                          name="known_at"
                          defaultValue={localIdentityTime(
                            params.get("identity_known_at"),
                          )}
                          step="1"
                        />
                      </Field>
                      <Button variant="outline" size="sm">
                        {t("identityHistory.apply")}
                      </Button>
                    </form>
                  </details>
                  {!allIdentityHistory && (
                    <div className="flex flex-wrap gap-4 text-xs text-muted-foreground">
                      <span>
                        {t("identityHistory.valid")}:{" "}
                        <DateValue value={identityValid} />
                      </span>
                      <span>
                        {t("identityHistory.known")}:{" "}
                        <DateValue value={identityKnown} />
                      </span>
                    </div>
                  )}

                  <ErrorNotice
                    error={aliases.error}
                    retry={() => void aliases.refetch()}
                  />
                  {aliases.isPending ? (
                    <Skeleton className="h-16" />
                  ) : aliases.data?.items.length ? (
                    <div className="divide-y rounded-xl border bg-surface">
                      {Array.from(
                        new Set(
                          aliases.data.items.map((v) => v.identifier_type),
                        ),
                      ).map((family) => (
                        <section key={family} className="space-y-2 p-4">
                          <h3 className="text-sm font-semibold">
                            {t("cm360.alias_" + family, {
                              defaultValue: family.replaceAll("_", " "),
                            })}
                          </h3>
                          {aliases
                            .data!.items.filter(
                              (v) => v.identifier_type === family,
                            )
                            .map((v) => (
                              <div
                                key={v.external_ref_id}
                                className="grid gap-3 p-4 md:grid-cols-3"
                              >
                                <div>
                                  <p className="text-xs text-muted-foreground">
                                    {v.identifier_type}
                                  </p>
                                  <code className="break-all text-sm">
                                    {v.identifier_value}
                                  </code>
                                </div>
                                <div className="text-xs leading-6 text-muted-foreground">
                                  {v.provider} · {v.entity_family}
                                  <br />
                                  <span>
                                    {w("生产者代际", "Producer generation")}:{" "}
                                    {v.generation ||
                                      w("未提供", "Not supplied")}
                                  </span>
                                  <details className="mt-2">
                                    <summary className="cursor-pointer">
                                      {w(
                                        "作用域与来源详情",
                                        "Scope and source details",
                                      )}
                                    </summary>
                                    <dl className="mt-2 space-y-2">
                                      <div>
                                        <dt>
                                          {w("来源实例", "Provider instance")}
                                        </dt>
                                        <dd className="break-all">
                                          {v.provider_instance ||
                                            w("未提供", "Not supplied")}
                                        </dd>
                                      </div>
                                      {v.scope_ci_id && (
                                        <div>
                                          <dt>{w("作用域 CI", "Scope CI")}</dt>
                                          <dd className="break-all">
                                            {v.scope_ci_id}
                                            <CopyValue value={v.scope_ci_id} />
                                          </dd>
                                        </div>
                                      )}
                                      <div>
                                        <dt>{w("最近发现", "Last seen")}</dt>
                                        <dd>
                                          <DateValue value={v.last_seen_at} />
                                        </dd>
                                      </div>
                                      {v.evidence_ref && (
                                        <div>
                                          <dt>
                                            {w(
                                              "证据引用",
                                              "Evidence reference",
                                            )}
                                          </dt>
                                          <dd className="break-all">
                                            {v.evidence_ref}
                                            <CopyValue value={v.evidence_ref} />
                                          </dd>
                                        </div>
                                      )}
                                    </dl>
                                  </details>
                                </div>
                                <div className="text-xs text-muted-foreground">
                                  <p>
                                    {t("identityHistory.valid")}:{" "}
                                    <DateValue value={v.valid_from} /> —{" "}
                                    {v.valid_to ? (
                                      <DateValue value={v.valid_to} />
                                    ) : (
                                      t("identityHistory.open")
                                    )}
                                  </p>
                                  <p>
                                    {t("identityHistory.known")}:{" "}
                                    <DateValue value={v.recorded_from} /> —{" "}
                                    {v.recorded_to ? (
                                      <DateValue value={v.recorded_to} />
                                    ) : (
                                      t("identityHistory.open")
                                    )}
                                  </p>
                                  <Badge variant="outline">
                                    {v.verification_state
                                      ? t(
                                          "identityHistory." +
                                            v.verification_state,
                                          {
                                            defaultValue:
                                              v.verification_state.replaceAll(
                                                "_",
                                                " ",
                                              ),
                                          },
                                        )
                                      : w(
                                          "核实状态未知",
                                          "Verification unknown",
                                        )}
                                  </Badge>
                                  <CopyValue value={v.identifier_value} />
                                </div>
                              </div>
                            ))}
                        </section>
                      ))}
                    </div>
                  ) : (
                    !aliases.isError && (
                      <p className="rounded-lg border border-dashed px-5 py-6 text-sm text-muted-foreground">
                        {t("cm.aliasesEmpty")}
                      </p>
                    )
                  )}
                  {aliases.data?.has_more && (
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() =>
                        setCursor(aliases.data?.next_cursor || undefined)
                      }
                    >
                      {t("cm.next")}
                    </Button>
                  )}
                </section>
              </TabsContent>
              {[
                "server",
                "compute_tray",
                "rack_scale_system",
                "switch",
                "storage_appliance",
                "router",
                "switch_tray",
                "pdu",
                "ups",
                "power_shelf",
              ].includes(a.asset_type) && (
                <TabsContent value="hardware">
                  <HardwareInventory key={a.asset_id} assetId={a.asset_id} />
                </TabsContent>
              )}
              {networkAssetTypes.includes(a.asset_type) && (
                <TabsContent value="network">
                  <NetworkEndpoints key={a.asset_id} assetId={a.asset_id} />
                </TabsContent>
              )}
              {networkAssetTypes.includes(a.asset_type) && (
                <TabsContent value="connections">
                  <Connections key={a.asset_id} assetId={a.asset_id} />
                </TabsContent>
              )}
            </Tabs>
            {edit && (
              <EditAsset
                key={a.ci_id}
                asset={a}
                onClose={() => setEdit(false)}
              />
            )}
          </>
        )
      )}
    </div>
  );
}
