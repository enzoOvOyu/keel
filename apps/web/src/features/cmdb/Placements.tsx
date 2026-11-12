import "./placement-i18n";
import { useState } from "react";
import { Link, useSearchParams } from "@/routing";
import { useTranslation } from "react-i18next";
import { useForm, useWatch } from "react-hook-form";
import {
  useQuery,
  useInfiniteQuery,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { Plus, Loader2, MapPin } from "lucide-react";
import { toast } from "sonner";
import { api, unwrap, APIError } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
import { Field, ErrorNotice, DateValue } from "../admin/common";
import { useEngineering } from "../project/context";
import { useCatalogScope } from "./catalog-api";
import { useCommandHeaders } from "./api";
import { CatalogRows } from "./CatalogTables";
import { AssetPicker, RelationshipTime } from "./RelationshipControls";
type Placement = components["schemas"]["CmdbPlacement"];
const localNow = () =>
  new Date(Date.now() - new Date().getTimezoneOffset() * 60000)
    .toISOString()
    .slice(0, 23);
export function Placements({
  assetId,
  rack = false,
}: {
  assetId: string;
  rack?: boolean;
}) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const engineering = useEngineering();
  const cache = useQueryClient();
  const [params, setParams] = useSearchParams();
  const [edit, setEdit] = useState<{ item?: Placement; end?: boolean }>();
  const valid = params.get("placement_valid_at") || "",
    known = params.get("placement_known_at") || "",
    cursor = params.get("placement_cursor") || undefined,
    fact = params.get("placement_fact") as "planned" | "observed" | null;
  const canEdit = engineering.data?.permissions.includes("cmdb.assets.update");
  const query = useQuery({
    queryKey: [
      "cmdb",
      ...scope,
      "placements",
      assetId,
      rack,
      valid,
      known,
      cursor,
      fact,
    ],
    queryFn: async () => {
      const query = {
        valid_at: valid || undefined,
        known_at: known || undefined,
        cursor,
        fact_state: fact || undefined,
      };
      return rack
        ? unwrap(
            await api.GET("/cmdb/racks/{rackId}/placements", {
              params: { path: { rackId: assetId }, query },
            }),
          )
        : unwrap(
            await api.GET("/cmdb/assets/{assetId}/placements", {
              params: { path: { assetId }, query },
            }),
          );
    },
  });
  const geo = useQuery({
    queryKey: ["cmdb", ...scope, "rack-geometry", assetId, valid, known],
    enabled: rack,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/racks/{rackId}/geometry", {
          params: {
            path: { rackId: assetId },
            query: {
              valid_at: valid || undefined,
              known_at: known || undefined,
            },
          },
        }),
      ).data,
  });
  const change = (key: string, value: string) =>
    setParams((p) => {
      const n = new URLSearchParams(p);
      if (value) n.set(key, value);
      else n.delete(key);
      if (key !== "placement_cursor") n.delete("placement_cursor");
      return n;
    });
  return (
    <section className="space-y-5" aria-label={t("place.title")}>
      <div className="flex flex-wrap items-start justify-between gap-3">
        <p className="max-w-3xl text-sm text-muted-foreground">
          {t("place.help")}
        </p>
        <Button disabled={!canEdit} onClick={() => setEdit({})}>
          <Plus />
          {t("place.record")}
        </Button>
      </div>
      {rack && (
        <div className="rounded-lg border bg-card p-4">
          <ErrorNotice error={geo.error} retry={() => void geo.refetch()} />
          {geo.isPending ? (
            <Skeleton className="h-10" />
          ) : (
            <>
              <p className="text-sm font-medium">
                {t("place.capacity")} ·{" "}
                <span className="tabular-nums">
                  {geo.data?.rack_height_u
                    ? `${geo.data.rack_height_u} U`
                    : t("place.unknown")}
                </span>
              </p>
              <p className="mt-1 text-xs text-muted-foreground">
                {geo.data?.rack_height_u
                  ? t("place.geometryHelp")
                  : t("place.unknownGeometry")}
              </p>
            </>
          )}
        </div>
      )}
      <div className="max-w-56">
        <Select
          value={fact || "all"}
          onValueChange={(v) => change("placement_fact", v === "all" ? "" : v)}
        >
          <SelectTrigger aria-label={t("place.fact")}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {["all", "planned", "observed"].map((v) => (
              <SelectItem key={v} value={v}>
                {t("place." + v)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
      <details className="rounded-lg border bg-card p-3">
        <summary className="cursor-pointer text-sm font-medium">
          {t("place.history")}
        </summary>
        <div className="mt-3">
          <RelationshipTime
            key={valid + known}
            valid={valid}
            known={known}
            busy={query.isFetching}
            onSubmit={(v, k) =>
              setParams((p) => {
                const n = new URLSearchParams(p);
                for (const [key, val] of [
                  ["placement_valid_at", v],
                  ["placement_known_at", k],
                ])
                  if (val) n.set(key, val);
                  else n.delete(key);
                n.delete("placement_cursor");
                return n;
              })
            }
          />
        </div>
      </details>
      <ErrorNotice error={query.error} retry={() => void query.refetch()} />
      {query.isPending ? (
        <Skeleton className="h-40" />
      ) : query.data?.items.length ? (
        <CatalogRows
          items={query.data.items}
          columns={[
            {
              id: "device",
              header: t("place.device"),
              cell: ({ row }) => (
                <Link
                  className="block min-w-36 max-w-60 whitespace-normal font-medium hover:text-primary"
                  to={"/cmdb/assets/" + row.original.asset_id}
                >
                  {row.original.asset_name}
                </Link>
              ),
            },
            {
              id: "rack",
              header: t("place.rack"),
              cell: ({ row }) => (
                <Link
                  className="block min-w-32 max-w-56 whitespace-normal hover:text-primary"
                  to={
                    "/cmdb/assets/" + row.original.rack_id + "?tab=placements"
                  }
                >
                  {row.original.rack_name}
                </Link>
              ),
            },
            {
              id: "position",
              header: t("place.position"),
              cell: ({ row }) => (
                <div className="min-w-24 tabular-nums">
                  <p>
                    U {row.original.u_start} · {row.original.u_height} U
                  </p>
                  <span className="text-xs text-muted-foreground">
                    {t("place." + row.original.mounting_face)}
                  </span>
                </div>
              ),
            },
            {
              id: "fact",
              header: t("place.fact"),
              cell: ({ row }) => (
                <Badge variant="outline">
                  {t("place." + row.original.fact_state)}
                </Badge>
              ),
            },
            {
              id: "fit",
              header: t("place.fit"),
              cell: ({ row }) => (
                <div className="min-w-32 text-xs">
                  <p>{t("place.uPassed")}</p>
                  <p className="mt-1 text-muted-foreground">
                    {t("place.notEvaluable")}
                  </p>
                  {row.original.height_exception_reason && (
                    <p className="mt-1 max-w-52 whitespace-normal">
                      {row.original.height_exception_reason}
                    </p>
                  )}
                </div>
              ),
            },
            {
              id: "time",
              header: t("place.time"),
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
              header: t("place.evidence"),
              cell: ({ row }) => (
                <span className="block min-w-36 max-w-60 break-all whitespace-normal text-xs">
                  {row.original.provenance
                    .map((p) => p.evidence_ref)
                    .join(" · ")}
                </span>
              ),
            },
            {
              id: "actions",
              header: t("p1.actions"),
              cell: ({ row }) =>
                !row.original.valid_to && !valid && !known ? (
                  <div className="flex gap-2">
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={!canEdit}
                      onClick={() => setEdit({ item: row.original })}
                    >
                      {t("place.correct")}
                    </Button>
                    <Button
                      size="sm"
                      variant="ghost"
                      disabled={!canEdit}
                      onClick={() => setEdit({ item: row.original, end: true })}
                    >
                      {t("place.end")}
                    </Button>
                  </div>
                ) : null,
            },
          ]}
        />
      ) : (
        !query.isError && (
          <div className="rounded-lg border border-dashed p-6 text-sm text-muted-foreground">
            <MapPin className="mb-2 size-5" />
            {t("place.empty")}
          </div>
        )
      )}
      <div className="flex gap-2">
        {cursor && (
          <Button
            variant="outline"
            onClick={() => change("placement_cursor", "")}
          >
            {t("cm.first")}
          </Button>
        )}
        {query.data?.has_more && (
          <Button
            variant="outline"
            onClick={() =>
              change("placement_cursor", query.data?.next_cursor || "")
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
        <SheetContent className="overflow-y-auto sm:max-w-xl">
          <SheetHeader>
            <SheetTitle>
              {t(
                edit?.end
                  ? "place.end"
                  : edit?.item
                    ? "place.correct"
                    : "place.record",
              )}
            </SheetTitle>
            <SheetDescription>
              {t(edit?.end ? "place.endHelp" : "place.help")}
            </SheetDescription>
          </SheetHeader>
          {edit && (
            <div className="p-5">
              <PlacementForm
                assetId={assetId}
                rack={rack}
                {...edit}
                done={async () => {
                  setEdit(undefined);
                  await cache.invalidateQueries({ queryKey: ["cmdb"] });
                }}
              />
            </div>
          )}
        </SheetContent>
      </Sheet>
    </section>
  );
}
export function PlacementForm({
  assetId,
  rack,
  initial,
  item,
  end,
  done,
}: {
  assetId: string;
  rack: boolean;
  initial?: {
    rack_id?: string;
    u_start?: number;
    u_height?: number;
    mounting_face?: string;
    evidence_ref?: string;
  };
  item?: Placement;
  end?: boolean;
  done: () => Promise<void>;
}) {
  const { t } = useTranslation();
  const scope = useCatalogScope();
  const headers = useCommandHeaders();
  const [peer, setPeer] = useState(initial?.rack_id || "");
  const form = useForm({
    defaultValues: {
      u_start: item?.u_start ?? initial?.u_start ?? (initial ? "" : 1),
      u_height: item?.u_height ?? initial?.u_height ?? "",
      face: item?.mounting_face || initial?.mounting_face || "",
      state: (item?.fact_state || "planned") as "planned" | "observed",
      at: localNow(),
      evidence: initial?.evidence_ref || "",
      exception: item?.height_exception_reason || "",
    },
  });
  const values = useWatch({ control: form.control });
  const rackId = item?.rack_id || (rack ? assetId : peer);
  const geo = useQuery({
    queryKey: ["cmdb", ...scope, "rack-geometry", rackId],
    enabled: !!rackId && !end,
    queryFn: async () =>
      unwrap(
        await api.GET("/cmdb/racks/{rackId}/geometry", {
          params: { path: { rackId } },
        }),
      ).data,
  });
  const mutation = useMutation({
    mutationFn: async (v: {
      u_start: number | string;
      u_height: number | string;
      face: string;
      state: "planned" | "observed";
      at: string;
      evidence: string;
      exception: string;
    }) => {
      const stamp = new Date(v.at).toISOString();
      if (end && item) {
        const body = { valid_to: stamp, evidence_ref: v.evidence };
        return unwrap(
          await api.POST("/cmdb/placements/{id}/close", {
            params: {
              path: { id: item.placement_id },
              header: {
                ...headers({
                  body,
                  id: item.placement_id,
                  revision: item.revision,
                }),
                "If-Match": String(item.revision),
              },
            },
            body,
          }),
        );
      }
      const body = {
        u_start: Number(v.u_start),
        u_height: Number(v.u_height),
        mounting_face: v.face as "front" | "rear" | "both",
        valid_from: stamp,
        evidence_ref: v.evidence,
        height_exception_reason: v.exception.trim(),
      };
      if (item)
        return unwrap(
          await api.PATCH("/cmdb/placements/{id}", {
            params: {
              path: { id: item.placement_id },
              header: {
                ...headers({
                  body,
                  id: item.placement_id,
                  revision: item.revision,
                }),
                "If-Match": String(item.revision),
              },
            },
            body,
          }),
        );
      const create = {
        ...body,
        rack_ci_id: rackId,
        asset_ci_id: rack ? peer : assetId,
        fact_state: v.state,
      };
      return unwrap(
        await api.POST("/cmdb/placements", {
          params: { header: headers(create) },
          body: create,
        }),
      );
    },
    onSuccess: async () => {
      toast.success(t("place.saved"));
      await done();
    },
  });
  const occupancy = useInfiniteQuery({
    queryKey: [
      "cmdb",
      ...scope,
      "placement-conflicts",
      rackId,
      values.at,
      values.state,
    ],
    initialPageParam: undefined as string | undefined,
    enabled:
      mutation.error instanceof APIError &&
      mutation.error.code === "PLACEMENT_OCCUPIED" &&
      !!rackId &&
      !!values.at,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/cmdb/racks/{rackId}/placements", {
          params: {
            path: { rackId },
            query: {
              valid_at: new Date(values.at!).toISOString(),
              fact_state: values.state,
              cursor: pageParam,
            },
          },
        }),
      ),
    getNextPageParam: (last) => last.next_cursor || undefined,
  });
  return (
    <form
      className="space-y-4"
      onSubmit={form.handleSubmit((v) => mutation.mutate(v))}
    >
      {!item && (
        <Field label={t(rack ? "place.device" : "place.rack")}>
          <AssetPicker
            value={peer}
            onChange={setPeer}
            assetType={rack ? undefined : "rack"}
            excludeTypes={rack ? ["rack", "cable"] : undefined}
          />
        </Field>
      )}
      {!end && (
        <>
          <ErrorNotice error={geo.error} retry={() => void geo.refetch()} />
          {geo.data && (
            <div className="rounded-lg border bg-muted/30 p-3 text-sm">
              <span className="font-medium">
                {geo.data.rack_height_u
                  ? `${t("place.capacity")} · ${geo.data.rack_height_u} U`
                  : t("place.unknownGeometry")}
              </span>
              <p className="mt-1 text-xs text-muted-foreground">
                {t("place.geometryHelp")}
              </p>
              {rackId && (
                <Button variant="link" size="sm" className="px-0" asChild>
                  <Link
                    to={"/cmdb/assets/" + rackId + "?tab=placements"}
                    target="_blank"
                  >
                    {t("place.inspect")}
                  </Link>
                </Button>
              )}
            </div>
          )}
          <div className="grid grid-cols-2 gap-3">
            <Field label={t("place.start")}>
              <Input
                type="number"
                step="0.5"
                min="1"
                {...form.register("u_start", {
                  required: true,
                  valueAsNumber: true,
                  min: 1,
                })}
              />
            </Field>
            <Field label={t("place.height")}>
              <Input
                type="number"
                step="0.5"
                min="0.5"
                {...form.register("u_height", {
                  required: true,
                  valueAsNumber: true,
                  min: 0.5,
                })}
              />
            </Field>
          </div>
          <div className="grid grid-cols-2 gap-3">
            <Field label={t("place.face")}>
              <Select
                value={values.face}
                onValueChange={(v) =>
                  form.setValue("face", v as "front" | "rear" | "both")
                }
              >
                <SelectTrigger aria-label={t("place.face")}>
                  <SelectValue placeholder={t("place.chooseFace")} />
                </SelectTrigger>
                <SelectContent>
                  {["front", "rear", "both"].map((v) => (
                    <SelectItem key={v} value={v}>
                      {t("place." + v)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </Field>
            <Field label={t("place.fact")}>
              <Select
                disabled={!!item}
                value={values.state}
                onValueChange={(v) =>
                  form.setValue("state", v as "planned" | "observed")
                }
              >
                <SelectTrigger aria-label={t("place.fact")}>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {["planned", "observed"].map((v) => (
                    <SelectItem key={v} value={v}>
                      {t("place." + v)}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </Field>
          </div>
        </>
      )}
      <Field label={t(end ? "place.endTime" : "place.time")}>
        <Input
          type="datetime-local"
          step="0.001"
          {...form.register("at", { required: true })}
        />
      </Field>
      <Field label={t("place.evidence")}>
        <Input
          {...form.register("evidence", {
            required: true,
            validate: (v) => !!v.trim(),
          })}
        />
      </Field>
      {!end && (
        <details>
          <summary className="cursor-pointer text-sm font-medium">
            {t("place.more")}
          </summary>
          <div className="mt-3">
            <Field label={t("place.exception")}>
              <Input {...form.register("exception")} />
            </Field>
          </div>
        </details>
      )}
      <ErrorNotice error={mutation.error} />
      {mutation.error instanceof APIError &&
        mutation.error.code === "PLACEMENT_OCCUPIED" && (
          <div className="space-y-2 rounded-lg border bg-muted/20 p-3">
            <p className="text-sm font-medium">{t("place.inspect")}</p>
            <ErrorNotice
              error={occupancy.error}
              retry={() => void occupancy.refetch()}
            />
            {occupancy.isPending ? (
              <Skeleton className="h-12" />
            ) : (
              occupancy.data?.pages
                .flatMap((p) => p.items)
                .map((p) => (
                  <div
                    key={p.placement_id}
                    className="flex flex-wrap justify-between gap-2 text-xs"
                  >
                    <span className="max-w-64 break-words">{p.asset_name}</span>
                    <span className="tabular-nums">
                      U {p.u_start} · {p.u_height} U ·{" "}
                      {t("place." + p.mounting_face)}
                    </span>
                  </div>
                ))
            )}
            {occupancy.hasNextPage && (
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => void occupancy.fetchNextPage()}
                disabled={occupancy.isFetchingNextPage}
              >
                {t("cm.next")}
              </Button>
            )}
          </div>
        )}

      {mutation.isError && (
        <p className="text-xs text-muted-foreground">
          {t("place.conflictHelp")}
        </p>
      )}
      <Button
        type="submit"
        disabled={
          mutation.isPending ||
          (!item && !peer) ||
          (!end &&
            (!values.face ||
              !geo.data ||
              (values.state === "observed" && !geo.data.rack_height_u)))
        }
      >
        {mutation.isPending && <Loader2 className="animate-spin" />}
        {t(end ? "place.end" : "cm.save")}
      </Button>
    </form>
  );
}
