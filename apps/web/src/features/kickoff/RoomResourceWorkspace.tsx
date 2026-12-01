import "./room-layout-i18n";
import { useEffect, useMemo, useState, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import type { components } from "@keel/api-client/schema";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { SheetClose } from "@keel/ui/components/sheet";
import { Input } from "@keel/ui/components/input";
import { Badge } from "@keel/ui/components/badge";
import { Plus, Check, Loader2, LayoutGrid, Route } from "lucide-react";
import { Field, Choice } from "./InteractiveFields";
import { ModelConfigurationPicker } from "./ModelConfigurationPicker";
import { RoomPowerSettings, updateRoomPowerGroups } from "./RoomPowerSettings";
import type { PlanningPowerSettings } from "./RoomPowerSettings";
import { RoomSettingsSheet } from "./RoomSettingsSheet";
import { RoomDimensionCanvas } from "./RoomDimensionCanvas";
import { ErrorNotice } from "../admin/common";
import { newPlanningID, planningHeaders } from "./interactive-api";
import { useEngineering } from "../project/context";
type S = components["schemas"];
type InputData = S["KickoffInteractiveInput"];
type Spec = S["KickoffRoomLayoutSpecification"];
type Rack = S["KickoffInteractiveRackResource"];
type Target = { site: string; room: string };
const inRoom = (r: Rack, target: Target) =>
  (r.site || "") === target.site && (r.room || "") === target.room;
function fromResources(resources: Rack[], saved?: Spec): Spec {
  if (saved) return saved;
  const groups = new Map<string, number>();
  for (const r of resources)
    groups.set(r.row || "A", (groups.get(r.row || "A") || 0) + 1);
  return {
    layout_id: newPlanningID(),
    room: resources[0]?.room || "",
    site: resources[0]?.site,
    model_revision_id: resources[0]?.model_revision_id,
    row_counts: groups.size ? [...groups.values()] : [8, 8],
    row_names: groups.size ? [...groups.keys()] : undefined,
    alternating: true,
    first_row_facing: "positive_y",
    routing_kind: "unknown",
    cross_row_at: "unknown",
  };
}
export function RoomResourceWorkspace({
  value,
  onChange,
  disabled,
  active = true,
  initialLayoutId,
  initialRackKey,
  planningPower,
  children,
  pending,
  onPendingChange,
}: {
  value: InputData;
  onChange: (v: InputData) => void;
  disabled: boolean;
  active?: boolean;
  initialLayoutId?: string;
  initialRackKey?: string;
  planningPower?: PlanningPowerSettings;
  children?: ReactNode;
  pending: boolean;
  onPendingChange: (pending: boolean) => void;
}) {
  const { t, i18n } = useTranslation();
  const tr = (k: string) => t("roomLayout." + k);
  const context = useEngineering();
  const rooms = useMemo(() => {
    const map = new Map<string, { target: Target; members: Rack[] }>();
    for (const r of value.resources) {
      const target = { room: r.room || "", site: r.site || "" };
      const key = JSON.stringify([target.site, target.room]);
      if (!map.has(key)) map.set(key, { target, members: [] });
      map.get(key)!.members.push(r);
    }
    for (const l of value.room_layouts || []) {
      const target = { site: l.site || "", room: l.room };
      const key = JSON.stringify([target.site, target.room]);
      if (!map.has(key)) map.set(key, { target, members: [] });
    }
    return [...map.values()];
  }, [value.resources, value.room_layouts]);
  const initialLayout = value.room_layouts?.find(
    (v) => v.layout_id === initialLayoutId,
  );
  const firstRoom =
    rooms.find(
      ({ target, members }) =>
        members.some((rack) => rack.resource_key === initialRackKey) ||
        (target.room === initialLayout?.room &&
          target.site === (initialLayout?.site || "")),
    ) || rooms[0];
  const [target, setTarget] = useState<Target | null>(
    () => firstRoom?.target || null,
  );
  const [spec, setSpec] = useState<Spec>(() =>
    fromResources(
      firstRoom?.members || [],
      value.room_layouts?.find(
        (l) =>
          l.room === firstRoom?.target.room &&
          (l.site || "") === firstRoom?.target.site,
      ),
    ),
  );
  const [layoutOpen, setLayoutOpen] = useState(!!initialRackKey && active);
  const [picker, setPicker] = useState(false);
  const [applied, setApplied] = useState(
    () =>
      !!firstRoom?.members.length &&
      !!value.room_layouts?.some(
        (l) =>
          l.room === firstRoom.target.room &&
          (l.site || "") === firstRoom.target.site,
      ),
  );
  const [applyError, setApplyError] = useState<Error | null>(null);
  const [countsText, setCountsText] = useState<string | null>(null);
  useEffect(() => () => onPendingChange(false), [onPendingChange]);
  const patch = (v: Partial<Spec>) => {
    setSpec((old) => ({ ...old, ...v }));
    setApplied(false);
    onPendingChange(true);
    setApplyError(null);
  };
  const members = useMemo(() => {
    if (!target) return [];
    const list = value.resources.filter((r) => inRoom(r, target));
    const rows = spec.row_names || [...new Set(list.map((r) => r.row || "A"))];
    return list
      .slice()
      .sort(
        (a, b) =>
          rows.indexOf(a.row || "A") - rows.indexOf(b.row || "A") ||
          (a.row_order ?? 0) - (b.row_order ?? 0),
      );
  }, [value.resources, target, spec.row_names]);
  const [request, setRequest] = useState<{
    specification: Spec;
    resources: Rack[];
  } | null>(null);
  useEffect(() => {
    const valid =
      !!spec.room.trim() &&
      spec.row_counts.every((n) => Number.isInteger(n) && n > 0) &&
      (members.length > 0 || !!spec.model_revision_id);
    const timer = setTimeout(
      () =>
        setRequest(valid ? { specification: spec, resources: members } : null),
      350,
    );
    return () => clearTimeout(timer);
  }, [spec, members]);
  const preview = useQuery({
    queryKey: [
      "interactive",
      "room-layout",
      context.data?.project_id,
      context.data?.deployment_id,
      request,
    ],
    enabled: active && !!request && !disabled,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.POST("/kickoff/interactive/resources/layout", {
          signal,
          params: { header: planningHeaders() },
          headers: { ...csrfHeaders(), "Idempotency-Key": newPlanningID() },
          body: request!,
        }),
      ),
    staleTime: 60000,
  });
  const current =
    request?.specification === spec && request.resources === members;
  const shownPreview =
    preview.data?.specification.layout_id === spec.layout_id
      ? preview.data
      : undefined;
  const apply = () => {
    const result = preview.data;
    if (!result || !current || preview.isFetching) return;
    const keep = value.resources.filter((r) => !target || !inRoom(r, target));
    const duplicate = result.resources.find((r) =>
      keep.some((k) => k.resource_key === r.resource_key),
    );
    if (duplicate) {
      setApplyError(new Error(tr("duplicateRoom")));
      return;
    }
    onChange({
      ...value,
      resources: [...keep, ...result.resources],
      room_layouts: [
        ...(value.room_layouts || []).filter(
          (l) => l.layout_id !== spec.layout_id,
        ),
        result.specification,
      ],
    });
    setSpec(result.specification);
    setTarget({
      room: result.specification.room,
      site: result.specification.site || "",
    });
    setApplied(true);
    onPendingChange(false);
  };
  const savedLayout = target
    ? value.room_layouts?.find(
        (l) => l.room === target.room && (l.site || "") === target.site,
      )
    : undefined;
  const resetLayout = () => {
    setSpec(fromResources(members, savedLayout));
    setApplied(!!savedLayout && members.length > 0);
    setCountsText(null);
    setPicker(false);
    setApplyError(null);
    onPendingChange(false);
  };
  const canApply =
    !disabled && !applied && !!preview.data && current && !preview.isFetching;
  const layoutDrawerAction = (
    <SheetClose asChild>
      <Button type="button" onClick={pending && canApply ? apply : undefined}>
        {tr(pending && canApply ? "apply" : "viewPreview")}
      </Button>
    </SheetClose>
  );
  const facings = spec.row_counts.map(
    (_, i) =>
      spec.row_facings?.[i] ||
      ((spec.first_row_facing === "positive_y") !==
      (spec.alternating && i % 2 === 1)
        ? "positive_y"
        : "negative_y"),
  );
  const aisleKinds = new Set(
    facings
      .slice(1)
      .map((f, i) =>
        facings[i] === f
          ? "service"
          : facings[i] === "positive_y"
            ? "cold"
            : "hot",
      ),
  );
  const number = (key: keyof Spec, label: string) => (
    <Field key={key} label={tr(label)}>
      <Input
        type="number"
        min="0"
        step="0.01"
        aria-label={tr(label)}
        value={typeof spec[key] === "number" ? (spec[key] as number) : ""}
        placeholder={tr("missing")}
        onChange={(e) =>
          patch({
            [key]: e.target.value === "" ? undefined : Number(e.target.value),
          })
        }
      />
    </Field>
  );
  return (
    <div className="space-y-4 p-5">
      <div className="flex flex-wrap items-center gap-2">
        {rooms.map(({ target: r, members: m }) => (
          <Button
            key={JSON.stringify([r.site, r.room])}
            type="button"
            size="sm"
            variant={
              target && target.room === r.room && target.site === r.site
                ? "secondary"
                : "ghost"
            }
            disabled={pending}
            aria-pressed={
              !!target && target.room === r.room && target.site === r.site
            }
            onClick={() => {
              const saved = value.room_layouts?.find(
                (l) => l.room === r.room && (l.site || "") === r.site,
              );
              setTarget(r);
              setSpec(fromResources(m, saved));
              setCountsText(null);
              setPicker(false);
              setApplied(!!saved && m.length > 0);
            }}
          >
            {r.room || tr("unknown")} · {m.length}
          </Button>
        ))}
        {rooms.length > 0 && (
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={pending}
            onClick={() => {
              setTarget(null);
              setSpec(fromResources([]));
              setCountsText(null);
              setPicker(true);
              setApplied(false);
              setLayoutOpen(true);
            }}
          >
            <Plus />
            {tr("newRoom")}
          </Button>
        )}
      </div>
      <div className="grid items-start gap-5 xl:grid-cols-[300px_minmax(0,1fr)]">
        <div className="space-y-4">
          <div className="divide-y border-y">
            <RoomSettingsSheet
              icon={LayoutGrid}
              title={tr("rackLayout")}
              summary={
                spec.room
                  ? t("roomLayout.layoutSummary", {
                      rows: spec.row_counts.length,
                      racks: spec.row_counts.reduce(
                        (sum, count) => sum + count,
                        0,
                      ),
                    })
                  : tr("layoutPending")
              }
              action={tr("setLayout")}
              description={tr("layoutDescription")}
              disabled={disabled}
              open={layoutOpen}
              onOpenChange={setLayoutOpen}
            >
              <div className="space-y-4">
                <div className="grid grid-cols-2 gap-3">
                  <Field label={tr("room")}>
                    <Input
                      aria-label={tr("room")}
                      value={spec.room}
                      placeholder={tr("roomPlaceholder")}
                      onChange={(e) => patch({ room: e.target.value })}
                    />
                  </Field>
                  <Field label={tr("site")}>
                    <Input
                      aria-label={tr("site")}
                      value={spec.site || ""}
                      onChange={(e) =>
                        patch({ site: e.target.value || undefined })
                      }
                    />
                  </Field>
                </div>
                <div className="space-y-2 rounded-lg border p-3">
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-sm font-medium">{tr("model")}</span>
                    {(spec.model_revision_id || members.length > 0) && (
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        onClick={() => setPicker(!picker)}
                      >
                        {tr(picker ? "hidePicker" : "changeModel")}
                      </Button>
                    )}
                  </div>
                  {spec.model_revision_id && !picker && (
                    <p className="flex items-center gap-2 text-xs text-muted-foreground">
                      <Check className="size-3.5" />
                      {tr("modelSelected")}
                      {preview.data?.racks[0]?.height_u
                        ? ` · ${preview.data.racks[0].height_u}U`
                        : ""}
                    </p>
                  )}
                  {(picker || (!spec.model_revision_id && !members.length)) && (
                    <ModelConfigurationPicker
                      compact
                      modelType="rack"
                      value={spec.model_revision_id || ""}
                      onChange={(v) => {
                        if (v) {
                          patch({ model_revision_id: v });
                          setPicker(false);
                        }
                      }}
                    />
                  )}
                  <p className="text-xs text-muted-foreground">
                    {tr("modelHint")}
                  </p>
                </div>
                {spec.drawing ? (
                  <div className="flex flex-wrap gap-2">
                    <Badge variant="secondary">
                      {t("roomDrawing.imported")}
                    </Badge>
                    <Badge variant="outline">
                      {t("roomDrawing.page", { page: spec.drawing.page })}
                    </Badge>
                  </div>
                ) : (
                  <>
                    <div className="grid grid-cols-2 gap-3">
                      <Field label={tr("rows")}>
                        <Input
                          type="number"
                          min="1"
                          max="2000"
                          step="1"
                          aria-label={tr("rows")}
                          value={spec.row_counts.length}
                          onChange={(e) => {
                            const n = Number(e.target.value);
                            if (n > 0 && n <= 2000) {
                              patch({
                                row_counts: Array.from(
                                  { length: n },
                                  (_, i) =>
                                    spec.row_counts[i] ||
                                    spec.row_counts[0] ||
                                    1,
                                ),
                                row_names: undefined,
                                row_facings: undefined,
                              });
                              setCountsText(null);
                            }
                          }}
                        />
                      </Field>
                      <Field label={tr("perRow")}>
                        <Input
                          type="number"
                          min="1"
                          step="1"
                          aria-label={tr("perRow")}
                          value={spec.row_counts[0]}
                          onChange={(e) => {
                            const n = Number(e.target.value);
                            if (n > 0) {
                              patch({
                                row_counts: spec.row_counts.map(() => n),
                              });
                              setCountsText(null);
                            }
                          }}
                        />
                      </Field>
                    </div>
                    <Choice
                      label={tr("arrangement")}
                      value={
                        !spec.alternating
                          ? "same"
                          : spec.first_row_facing === "positive_y"
                            ? "cold"
                            : "hot"
                      }
                      options={[
                        ["cold", tr("coldFirst")],
                        ["hot", tr("hotFirst")],
                        ["same", tr("sameFacing")],
                      ]}
                      onChange={(v) =>
                        patch({
                          alternating: v !== "same",
                          first_row_facing:
                            v === "hot" ? "negative_y" : "positive_y",
                          row_facings: undefined,
                        })
                      }
                    />
                    <div className="grid grid-cols-2 gap-3">
                      {Math.max(...spec.row_counts) > 1 &&
                        number("rack_gap_m", "rackGap")}
                      {aisleKinds.has("cold") &&
                        number("cold_aisle_m", "coldGap")}
                      {aisleKinds.has("hot") && number("hot_aisle_m", "hotGap")}
                      {aisleKinds.has("service") &&
                        number("service_aisle_m", "serviceGap")}
                    </div>
                    <p className="text-xs leading-5 text-muted-foreground">
                      {tr("numberHint")}
                    </p>
                  </>
                )}
                {!spec.drawing && (
                  <section className="border-t pt-3 text-sm">
                    <h3 className="font-medium">{tr("details")}</h3>
                    <div className="mt-3 space-y-3">
                      <Field label={tr("counts")}>
                        <Input
                          aria-label={tr("counts")}
                          value={countsText ?? spec.row_counts.join(", ")}
                          onChange={(e) => {
                            setCountsText(e.target.value);
                            const ns = e.target.value
                              .split(/[,，]/)
                              .map((v) => Number(v.trim()));
                            if (ns.every((n) => Number.isInteger(n) && n > 0)) {
                              e.currentTarget.setCustomValidity("");
                              patch({ row_counts: ns });
                            } else
                              e.currentTarget.setCustomValidity(
                                tr("countsHint"),
                              );
                          }}
                        />
                        <span className="text-xs font-normal">
                          {tr("countsHint")}
                        </span>
                      </Field>
                      <Field label={tr("rowNames")}>
                        <Input
                          value={spec.row_names?.join(", ") || ""}
                          onChange={(e) =>
                            patch({
                              row_names: e.target.value
                                ? e.target.value
                                    .split(/[,，]/)
                                    .map((v) => v.trim())
                                : undefined,
                            })
                          }
                        />
                      </Field>
                      {!target && (
                        <Field label={tr("prefix")}>
                          <Input
                            value={spec.rack_prefix || ""}
                            onChange={(e) =>
                              patch({
                                rack_prefix: e.target.value || undefined,
                              })
                            }
                          />
                        </Field>
                      )}
                    </div>
                  </section>
                )}
                <div className="flex justify-end border-t pt-3">
                  {layoutDrawerAction}
                </div>
              </div>
            </RoomSettingsSheet>
            <RoomSettingsSheet
              icon={Route}
              title={tr("spaceRouting")}
              summary={
                spec.room_width_m && spec.room_depth_m
                  ? `${spec.room_width_m} × ${spec.room_depth_m} m · ${tr(spec.routing_kind || "unknown")}`
                  : tr("spacePending")
              }
              action={tr("setSpaceRouting")}
              description={tr("spaceDescription")}
              disabled={disabled}
            >
              <div className="space-y-4">
                <section className="text-sm">
                  <div className="grid grid-cols-2 gap-3">
                    {number("room_width_m", "width")}
                    {number("room_depth_m", "depth")}
                    {number("offset_x_m", "offsetX")}
                    {number("offset_y_m", "offsetY")}
                  </div>
                  <div className="mt-4 grid gap-3">
                    <Field label={tr("routing")}>
                      <Choice
                        label={tr("routing")}
                        value={spec.routing_kind || "unknown"}
                        options={[
                          "unknown",
                          "overhead",
                          "underfloor",
                          "side",
                        ].map((k) => [k, tr(k)])}
                        onChange={(v) =>
                          patch({ routing_kind: v as Spec["routing_kind"] })
                        }
                      />
                    </Field>
                    {spec.routing_kind &&
                      spec.routing_kind !== "unknown" &&
                      number("routing_offset_m", "routingOffset")}
                    <Field label={tr("crossing")}>
                      <Choice
                        label={tr("crossing")}
                        value={spec.cross_row_at || "unknown"}
                        options={[
                          "unknown",
                          "row_start",
                          "row_end",
                          "custom",
                        ].map((k) => [k, tr(k)])}
                        onChange={(v) =>
                          patch({ cross_row_at: v as Spec["cross_row_at"] })
                        }
                      />
                    </Field>
                  </div>
                </section>
                <div className="flex justify-end border-t pt-3">
                  {layoutDrawerAction}
                </div>
              </div>
            </RoomSettingsSheet>
            <RoomPowerSettings
              key={JSON.stringify(target)}
              resources={members}
              disabled={disabled}
              planningPower={planningPower}
              appliedRoom={members}
              facilityGroups={value.site_constraints?.facility_groups}
              onSharedPower={(racks, patch) =>
                onChange(updateRoomPowerGroups(value, racks, patch))
              }
              onApply={(keys, patch) => {
                const selected = new Set(keys);
                onChange({
                  ...value,
                  resources: value.resources.map((r) =>
                    selected.has(r.resource_key) ? { ...r, ...patch } : r,
                  ),
                });
              }}
            />
            {children}
          </div>
          <ErrorNotice error={preview.error || applyError} />
          {pending && (
            <div className="flex items-center justify-between gap-2">
              <p role="status" className="text-xs text-muted-foreground">
                {tr("outOfSync")}
              </p>
              <Button
                type="button"
                size="sm"
                variant="ghost"
                onClick={resetLayout}
              >
                {tr("discardLayoutChanges")}
              </Button>
            </div>
          )}
          <Button
            type="button"
            className="w-full"
            id="interactive-apply-room-layout"
            disabled={!canApply}
            onClick={apply}
          >
            {preview.isFetching ? (
              <Loader2 className="animate-spin" />
            ) : applied ? (
              <Check />
            ) : (
              <LayoutGrid />
            )}
            {applied ? tr("applied") : target ? tr("update") : tr("apply")}
          </Button>
          <p className="text-xs leading-5 text-muted-foreground">
            {tr(target ? "existingHint" : "newHint")} {tr("noOverwrite")}
          </p>
        </div>
        <div className="min-w-0 overflow-hidden rounded-xl border bg-surface">
          <div className="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-3">
            <div>
              <h3 className="text-sm font-semibold">
                {spec.room ? `${spec.room} · ` : ""}
                {tr("dimensionPreview")}
              </h3>
              <p className="mt-1 text-xs text-muted-foreground">
                {shownPreview?.geometry_complete
                  ? tr("metric")
                  : tr("schematic")}
              </p>
            </div>
            {preview.isFetching && (
              <Loader2 className="size-4 animate-spin text-muted-foreground" />
            )}
          </div>
          {shownPreview ? (
            <>
              <RoomDimensionCanvas key={spec.layout_id} data={shownPreview} />
              <div className="flex flex-wrap gap-2 border-t p-3 text-xs">
                <Badge variant="secondary">
                  {shownPreview.racks.length} {tr("rackCount")} ·{" "}
                  {shownPreview.specification.row_counts.length}{" "}
                  {tr("rowCount")}
                </Badge>
                {shownPreview.extent_width_m != null &&
                  shownPreview.extent_depth_m != null && (
                    <Badge variant="outline">
                      {tr("footprint")} {shownPreview.extent_width_m.toFixed(2)}{" "}
                      × {shownPreview.extent_depth_m.toFixed(2)} m
                    </Badge>
                  )}
                <span
                  className={
                    shownPreview.room_fit === "exceeds"
                      ? "text-destructive"
                      : "text-muted-foreground"
                  }
                >
                  {tr(
                    shownPreview.room_fit === "fits"
                      ? "fits"
                      : shownPreview.room_fit === "exceeds"
                        ? "exceeds"
                        : "roomUnknown",
                  )}
                </span>
              </div>
              {shownPreview.issues.length > 0 && (
                <div className="space-y-1 border-t p-3 text-xs text-muted-foreground">
                  {shownPreview.issues.map((i) => (
                    <p key={i.code}>
                      {i.message.split(" / ")[
                        i18n.language.startsWith("zh") ? 0 : 1
                      ] || i.message}
                    </p>
                  ))}
                </div>
              )}
            </>
          ) : (
            <div className="flex min-h-[400px] items-center justify-center px-10 text-center text-sm text-muted-foreground">
              {tr(
                request && (preview.isFetching || !current)
                  ? "updatingPreview"
                  : "empty",
              )}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
