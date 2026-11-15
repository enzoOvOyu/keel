import "./asset360-i18n";
import "./connection-i18n";
import { useState } from "react";
import { Link, useSearchParams } from "@/routing";
import { useForm } from "react-hook-form";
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
import { Field, ErrorNotice, DateValue } from "../admin/common";
import { useEngineering } from "../project/context";
import { useCatalogScope } from "./catalog-api";
import { useCommandHeaders } from "./api";
import { CatalogRows } from "./CatalogTables";
import { AssetPicker, RelationshipTime } from "./RelationshipControls";
type Connection = components["schemas"]["CmdbConnection"];
function localNow() {
  return new Date(Date.now() - new Date().getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 19);
}
export function Connections({ assetId }: { assetId: string }) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const engineering = useEngineering();
  const cache = useQueryClient();
  const [params, setParams] = useSearchParams();
  const [creating, setCreating] = useState(false);
  const [closing, setClosing] = useState<Connection>();
  const valid = params.get("connection_valid_at") || "";
  const known = params.get("connection_known_at") || "";
  const cursor = params.get("connection_cursor") || undefined;
  const fact = params.get("connection_fact") as "planned" | "observed" | null;
  const canEdit = engineering.data?.permissions.includes("cmdb.assets.update");
  const query = useQuery({
    queryKey: [
      "cmdb",
      ...scope,
      "connections",
      assetId,
      valid,
      known,
      cursor,
      fact,
    ],
    retry: false,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/connections", {
          params: {
            query: {
              asset_id: assetId,
              valid_at: valid || undefined,
              known_at: known || undefined,
              cursor,
              fact_state: fact || undefined,
              limit: 50,
            },
          },
        }),
      ),
  });
  const done = async () => {
    setCreating(false);
    setClosing(undefined);
    await cache.invalidateQueries({ queryKey: ["cmdb"] });
  };
  const change = (key: string, value: string) =>
    setParams((p) => {
      const next = new URLSearchParams(p);
      if (value) next.set(key, value);
      else next.delete(key);
      if (key !== "connection_cursor") next.delete("connection_cursor");
      return next;
    });
  return (
    <section className="space-y-5" aria-label={t("conn.title")}>
      <Button asChild variant="outline" size="sm">
        <Link
          to={`/topology/cabling?owner=${assetId}&selected=${assetId}&selected_kind=asset`}
        >
          {t("cm360.openTopology", { defaultValue: "在 Topology 中查看" })}
        </Link>
      </Button>
      <div className="flex flex-wrap items-start justify-between gap-3">
        <p className="max-w-3xl text-sm text-muted-foreground">
          {t("conn.help")}
        </p>
        <Button disabled={!canEdit} onClick={() => setCreating(true)}>
          <Plus />
          {t("conn.record")}
        </Button>
      </div>
      {!canEdit && (
        <p className="text-sm text-muted-foreground">{t("ep.readOnly")}</p>
      )}
      <div className="max-w-56">
        <Select
          value={fact || "all"}
          onValueChange={(v) => change("connection_fact", v === "all" ? "" : v)}
        >
          <SelectTrigger aria-label={t("ep.fact")}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">{t("cmw.allFacts")}</SelectItem>
            <SelectItem value="planned">{t("ep.planned")}</SelectItem>
            <SelectItem value="observed">{t("ep.observed")}</SelectItem>
          </SelectContent>
        </Select>
      </div>
      <RelationshipTime
        valid={valid}
        known={known}
        busy={query.isFetching}
        onSubmit={(v, k) =>
          setParams((p) => {
            const next = new URLSearchParams(p);
            for (const [key, value] of [
              ["connection_valid_at", v],
              ["connection_known_at", k],
            ])
              if (value) next.set(key, value);
              else next.delete(key);
            next.delete("connection_cursor");
            return next;
          })
        }
      />
      <ErrorNotice error={query.error} retry={() => void query.refetch()} />
      {query.isPending ? (
        <Skeleton className="h-32" />
      ) : query.data?.items.length ? (
        <CatalogRows
          items={query.data.items}
          columns={[
            {
              id: "a",
              header: t("conn.a"),
              cell: ({ row }) => (
                <div className="min-w-40 max-w-56 whitespace-normal break-words">
                  {row.original.owner_asset_a_id ? (
                    <Link
                      className="font-medium hover:text-primary hover:underline"
                      to={`/cmdb/assets/${row.original.owner_asset_a_id}`}
                    >
                      {row.original.asset_a_name || t("cm360.unknownDevice")}
                    </Link>
                  ) : (
                    <p className="font-medium">
                      {row.original.asset_a_name || t("cm360.unknownDevice")}
                    </p>
                  )}
                  <p className="text-xs text-muted-foreground">
                    {row.original.endpoint_a_name}
                  </p>
                </div>
              ),
            },
            {
              id: "b",
              header: t("conn.b"),
              cell: ({ row }) => (
                <div className="min-w-40 max-w-56 whitespace-normal break-words">
                  {row.original.owner_asset_b_id ? (
                    <Link
                      className="font-medium hover:text-primary hover:underline"
                      to={`/cmdb/assets/${row.original.owner_asset_b_id}`}
                    >
                      {row.original.asset_b_name || t("cm360.unknownDevice")}
                    </Link>
                  ) : (
                    <p className="font-medium">
                      {row.original.asset_b_name || t("cm360.unknownDevice")}
                    </p>
                  )}
                  <p className="text-xs text-muted-foreground">
                    {row.original.endpoint_b_name}
                  </p>
                </div>
              ),
            },
            {
              id: "fact",
              header: t("ep.fact"),
              cell: ({ row }) => (
                <div className="space-y-1">
                  <Badge variant="outline">
                    {t("ep." + row.original.fact_state)}
                  </Badge>
                  <p className="text-xs text-muted-foreground">
                    {t("cm360.connection_" + row.original.verification_state, {
                      defaultValue: row.original.verification_state.replaceAll(
                        "_",
                        " ",
                      ),
                    })}
                  </p>
                </div>
              ),
            },
            {
              id: "cable",
              header: t("conn.cable"),
              cell: ({ row }) =>
                row.original.cable_id ? (
                  <Link
                    className="inline-flex items-center gap-1 text-sm font-medium text-primary hover:underline"
                    to={`/cmdb/assets/${row.original.cable_id}`}
                  >
                    {t("cm360.openCable", { defaultValue: "查看线缆" })}
                  </Link>
                ) : (
                  t("conn.unknownCable")
                ),
            },
            {
              id: "valid",
              header: t("ep.valid"),
              cell: ({ row }) => (
                <div className="min-w-36 text-xs">
                  <DateValue value={row.original.valid_from} />
                  {row.original.valid_to && (
                    <p>
                      <DateValue value={row.original.valid_to} />
                    </p>
                  )}
                </div>
              ),
            },
            {
              id: "evidence",
              header: t("ep.source"),
              cell: ({ row }) => (
                <span className="block min-w-40 max-w-56 whitespace-normal break-all text-xs">
                  {row.original.provenance
                    .map((p) => p.evidence_ref)
                    .join(" · ")}
                </span>
              ),
            },
            {
              id: "action",
              header: t("real.action"),
              cell: ({ row }) => (
                <Button
                  size="sm"
                  variant="outline"
                  disabled={
                    !canEdit || !!valid || !!known || !!row.original.valid_to
                  }
                  onClick={() => setClosing(row.original)}
                >
                  {t("conn.end")}
                </Button>
              ),
            },
          ]}
        />
      ) : (
        !query.isError && (
          <p className="rounded-lg border border-dashed p-5 text-sm text-muted-foreground">
            {t("conn.empty")}
          </p>
        )
      )}
      <div className="flex gap-2">
        {cursor && (
          <Button
            variant="ghost"
            onClick={() => change("connection_cursor", "")}
          >
            {t("cm.first")}
          </Button>
        )}
        {query.data?.has_more && (
          <Button
            variant="outline"
            onClick={() =>
              change("connection_cursor", query.data?.next_cursor || "")
            }
          >
            {t("cm.next")}
          </Button>
        )}
      </div>
      <Sheet
        open={creating || !!closing}
        onOpenChange={(v) => {
          if (!v) {
            setCreating(false);
            setClosing(undefined);
          }
        }}
      >
        <SheetContent className="w-full overflow-y-auto sm:max-w-xl">
          <SheetHeader>
            <SheetTitle>{t(closing ? "conn.end" : "conn.record")}</SheetTitle>
            <SheetDescription>
              {t(closing ? "conn.closeHelp" : "conn.portHelp")}
            </SheetDescription>
          </SheetHeader>
          <div className="p-6">
            {creating && <ConnectionForm assetId={assetId} done={done} />}{" "}
            {closing && (
              <EndConnection
                item={closing}
                done={done}
                refresh={async () => {
                  const result = await query.refetch();
                  const item = result.data?.items.find(
                    (v) => v.connection_id === closing.connection_id,
                  );
                  if (item) setClosing(item);
                }}
              />
            )}
          </div>
        </SheetContent>
      </Sheet>
    </section>
  );
}
function PortPicker({
  assetId,
  value,
  onChange,
  label,
}: {
  assetId: string;
  value: string;
  onChange: (id: string) => void;
  label: string;
}) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const query = useInfiniteQuery({
    queryKey: ["cmdb", ...scope, "connection-port-options", assetId],
    enabled: !!assetId,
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
  return (
    <>
      <ErrorNotice error={query.error} retry={() => void query.refetch()} />
      <Field label={label}>
        <Select value={value} onValueChange={onChange}>
          <SelectTrigger aria-label={label}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {query.data?.pages
              .flatMap((p) => p.items)
              .filter((p) => ["ethernet", "infiniband"].includes(p.port_kind))
              .map((p) => (
                <SelectItem key={p.ci_id} value={p.ci_id}>
                  {p.name} · {p.component_display_name || t("ep.device")} ·{" "}
                  {t("ep." + p.fact_state)}
                </SelectItem>
              ))}
          </SelectContent>
        </Select>
      </Field>
      {query.hasNextPage && (
        <Button
          type="button"
          variant="outline"
          onClick={() => void query.fetchNextPage()}
        >
          {t("cm.next")}
        </Button>
      )}
    </>
  );
}
function ConnectionForm({
  assetId,
  done,
}: {
  assetId: string;
  done: () => Promise<void>;
}) {
  const { t } = useTranslation();
  const headers = useCommandHeaders();
  const [peerAsset, setPeerAsset] = useState("");
  const [a, setA] = useState("");
  const [b, setB] = useState("");
  const [fact, setFact] = useState<"planned" | "observed">("observed");
  const [at] = useState(localNow);
  const form = useForm({ defaultValues: { valid: at, evidence: "" } });
  const mutation = useMutation({
    mutationFn: async (v: { valid: string; evidence: string }) => {
      const body = {
        connection_type: "physical",
        a_termination_point_ci_id: a,
        z_termination_point_ci_id: b,
        fact_state: fact,
        valid_from: new Date(v.valid).toISOString(),
        source_ref: v.evidence,
      };
      return unwrap(
        await api.POST("/cmdb/connections", {
          params: { header: headers(body) },
          body,
        }),
      );
    },
    onSuccess: async () => {
      toast.success(t("conn.saved"));
      await done();
    },
  });
  return (
    <form
      className="space-y-4"
      onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
    >
      <PortPicker
        assetId={assetId}
        value={a}
        onChange={setA}
        label={t("conn.a")}
      />
      <Field label={t("conn.peer")}>
        <AssetPicker
          value={peerAsset}
          onChange={(id) => {
            setPeerAsset(id);
            setB("");
          }}
        />
      </Field>
      <PortPicker
        assetId={peerAsset}
        value={b}
        onChange={setB}
        label={t("conn.b")}
      />
      <Field label={t("ep.fact")}>
        <Select value={fact} onValueChange={(v) => setFact(v as typeof fact)}>
          <SelectTrigger aria-label={t("ep.fact")}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="observed">{t("ep.observed")}</SelectItem>
            <SelectItem value="planned">{t("ep.planned")}</SelectItem>
          </SelectContent>
        </Select>
      </Field>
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
      <p className="text-xs text-muted-foreground">
        {t("conn.unknownCable")} ·{" "}
        {t("conn.unverified")}
      </p>
      <ErrorNotice error={mutation.error} />
      <Button disabled={!a || !b || a === b || mutation.isPending}>
        {mutation.isPending && <Loader2 className="animate-spin" />}
        {t("conn.record")}
      </Button>
    </form>
  );
}
function EndConnection({
  item,
  done,
  refresh,
}: {
  item: Connection;
  done: () => Promise<void>;
  refresh: () => Promise<void>;
}) {
  const { t } = useTranslation();
  const headers = useCommandHeaders();
  const [at] = useState(localNow);
  const form = useForm({ defaultValues: { valid: at, evidence: "" } });
  const mutation = useMutation({
    mutationFn: async (v: { valid: string; evidence: string }) => {
      const body = {
        valid_to: new Date(v.valid).toISOString(),
        evidence_ref: v.evidence,
      };
      return unwrap(
        await api.POST("/cmdb/connections/{connectionId}/close", {
          params: {
            path: { connectionId: item.connection_id },
            header: {
              ...headers({
                body,
                id: item.connection_id,
                revision: item.revision,
              }),
              "If-Match": String(item.revision),
            },
          },
          body,
        }),
      );
    },
    onSuccess: async () => {
      toast.success(t("conn.ended"));
      await done();
    },
  });
  return (
    <form
      className="space-y-4"
      onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
    >
      <div className="rounded-lg border bg-muted/30 p-4 text-sm">
        <p>
          {item.asset_a_name} · {item.endpoint_a_name}
        </p>
        <p>
          ↔ {item.asset_b_name} · {item.endpoint_b_name}
        </p>
      </div>
      <Field label={t("conn.endAt")}>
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
      <ErrorNotice error={mutation.error} retry={() => void refresh()} />
      <Button disabled={mutation.isPending}>
        {mutation.isPending && <Loader2 className="animate-spin" />}
        {t("conn.end")}
      </Button>
    </form>
  );
}
