import "./room-drawing-i18n";
import { useEffect, useRef, useState, type MouseEvent } from "react";
import { useSearchParams } from "react-router-dom";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  Check,
  FileText,
  LayoutGrid,
  Loader2,
  Route,
  ScanLine,
  Upload,
} from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { SheetClose } from "@keel/ui/components/sheet";
import { Input } from "@keel/ui/components/input";
import { ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";
import { Choice, Field } from "./InteractiveFields";
import { ModelConfigurationPicker } from "./ModelConfigurationPicker";
import type { PlanningPowerSettings } from "./RoomPowerSettings";
import { planningHeaders } from "./interactive-api";
import {
  DrawingRoomCanvas,
  drawingClearanceKey,
  drawingPlanBox,
  isNonRack,
} from "./DrawingRoomCanvas";
import { DrawingEvidence, type DrawingFocus } from "./DrawingEvidence";
import { RoomSettingsSheet } from "./RoomSettingsSheet";
import {
  RoomPowerSettings,
  type RackPower,
  type RoomSharedPowerUpdate,
} from "./RoomPowerSettings";

type S = components["schemas"];
type Mapped = S["KickoffPlanningMapped"];
type Page = S["KickoffDrawingPage"];
type Room = S["KickoffDrawingRoom"];
type Point = S["KickoffDrawingPoint"];
type Layout = S["KickoffRoomLayoutSpecification"];
type Routing = Pick<
  Layout,
  "routing_kind" | "routing_offset_m" | "cross_row_at"
>;
type RoomInputs = Pick<
  S["KickoffInteractiveInput"],
  "resources" | "room_layouts" | "site_constraints"
>;
type UpdatePower = Parameters<typeof RoomPowerSettings>[0]["onApply"];
type ApplyDrawing = (
  data: Mapped,
  power: ReadonlyMap<string, RackPower>,
) => void;

export function RoomDrawingImport({
  active,
  disabled,
  onApply,
  roomInputs,
  onPower,
  onSharedPower,
  planningPower,
}: {
  active: boolean;
  disabled: boolean;
  onApply: ApplyDrawing;
  roomInputs: RoomInputs;
  onPower: UpdatePower;
  onSharedPower: RoomSharedPowerUpdate;
  planningPower?: PlanningPowerSettings;
}) {
  const { t } = useTranslation();
  const scope = useEngineering().data;
  const [params, setParams] = useSearchParams();
  const requestedDrawing = params.get("room_drawing");
  const recentDrawing = useQuery({
    queryKey: [
      "interactive",
      "last-room-drawing",
      scope?.project_id,
      scope?.deployment_id,
    ],
    enabled: active && !requestedDrawing && !!scope?.project_id,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/kickoff/interactive/resources/drawings", {
          signal,
          params: { header: planningHeaders(), query: { limit: 1 } },
        }),
      ),
  });
  const drawingId =
    requestedDrawing || recentDrawing.data?.items[0]?.drawing_id || "";
  const fileRef = useRef<HTMLInputElement>(null);
  const upload = useMutation({
    mutationFn: async (file: File) => {
      const form = new FormData();
      form.append("file", file);
      return unwrap(
        await api.POST("/kickoff/interactive/resources/drawings", {
          params: { header: planningHeaders() },
          body: { file: file.name },
          bodySerializer: () => form,
        }),
      );
    },
    onSuccess: (drawing) => {
      setParams(
        (prev) => {
          const next = new URLSearchParams(prev);
          next.set("room_drawing", drawing.drawing_id);
          return next;
        },
        { replace: true },
      );
    },
  });
  const query = useQuery({
    queryKey: [
      "interactive",
      "room-drawing",
      scope?.project_id,
      scope?.deployment_id,
      drawingId,
    ],
    enabled: active && !!drawingId && !!scope?.project_id,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/kickoff/interactive/resources/drawings/{drawingId}", {
          signal,
          params: { header: planningHeaders(), path: { drawingId } },
        }),
      ),
    refetchInterval: (q) =>
      q.state.data?.status === "queued" || q.state.data?.status === "running"
        ? 1800
        : false,
    staleTime: 1200,
  });
  const drawing = query.data;
  const waiting =
    upload.isPending ||
    (!requestedDrawing && recentDrawing.isLoading) ||
    query.isLoading ||
    drawing?.status === "running" ||
    drawing?.status === "queued";
  return (
    <div className="p-5">
      <div className="overflow-hidden rounded-xl border bg-card">
        {drawing && (
          <div className="flex items-center justify-between gap-3 border-b px-4 py-3">
            <span className="flex min-w-0 items-center gap-2 text-sm font-medium">
              <FileText className="size-4 shrink-0 text-primary" />
              <span className="truncate">{drawing.filename}</span>
              {drawing.ai_status === "completed" && (
                <Badge variant="secondary" className="shrink-0">
                  {t("roomDrawing.aiCompleted")}
                </Badge>
              )}
            </span>
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={waiting || disabled}
              onClick={() => fileRef.current?.click()}
            >
              <Upload /> {t("roomDrawing.replace")}
            </Button>
          </div>
        )}
        <input
          ref={fileRef}
          type="file"
          accept="application/pdf,.pdf"
          hidden
          aria-label={t("roomDrawing.upload")}
          onChange={(e) => {
            const file = e.currentTarget.files?.[0];
            if (file) upload.mutate(file);
            e.currentTarget.value = "";
          }}
        />
        <ErrorNotice
          error={upload.error || recentDrawing.error || query.error}
        />
        {waiting ? (
          <div
            className="flex min-h-48 items-center justify-center gap-2.5 px-5 py-8 text-sm"
            role="status"
          >
            <Loader2 className="size-4 animate-spin text-primary" />
            {t(
              drawing?.status === "queued"
                ? "roomDrawing.queued"
                : "roomDrawing.running",
            )}
          </div>
        ) : drawing?.status === "succeeded" ? (
          <DrawingReview
            key={drawingId}
            drawingId={drawingId}
            sourceId={drawing.source_document_id}
            pages={drawing.pages || []}
            aiUnavailable={drawing.ai_status === "local_only"}
            disabled={disabled}
            onApply={onApply}
            roomInputs={roomInputs}
            onPower={onPower}
            onSharedPower={onSharedPower}
            planningPower={planningPower}
          />
        ) : (
          <div className="flex min-h-48 flex-col items-center justify-center gap-3 bg-surface p-6 text-center">
            <FileText className="size-8 text-primary" />
            {drawing && (
              <p
                className="max-w-md text-sm text-muted-foreground"
                role="status"
              >
                {t(
                  drawing.status === "cancelled"
                    ? "roomDrawing.cancelled"
                    : "roomDrawing.failed",
                )}
              </p>
            )}
            <Button
              type="button"
              disabled={disabled}
              onClick={() => fileRef.current?.click()}
            >
              <Upload /> {t("roomDrawing.upload")}
            </Button>
          </div>
        )}
      </div>
    </div>
  );
}

function DrawingReview({
  drawingId,
  sourceId,
  pages,
  aiUnavailable,
  disabled,
  onApply,
  roomInputs,
  onPower,
  onSharedPower,
  planningPower,
}: {
  drawingId: string;
  sourceId: string;
  pages: Page[];
  aiUnavailable: boolean;
  disabled: boolean;
  onApply: ApplyDrawing;
  roomInputs: RoomInputs;
  onPower: UpdatePower;
  onSharedPower: RoomSharedPowerUpdate;
  planningPower?: PlanningPowerSettings;
}) {
  const { t } = useTranslation();
  const rooms = pages.flatMap((page) =>
    page.rooms.map((room) => ({ page, room })),
  );
  const [active, setActive] = useState(
    () =>
      rooms.find((r) => !r.room.needs_review)?.room.key || rooms[0]?.room.key,
  );
  const selected = rooms.find((r) => r.room.key === active);
  if (!selected) {
    return (
      <p className="px-5 py-10 text-center text-sm text-muted-foreground">
        {t("roomDrawing.noRacks")}
      </p>
    );
  }
  return (
    <>
      <div className="flex flex-wrap gap-2 border-b bg-surface px-5 py-3">
        {rooms.map(({ room, page }) => (
          <Button
            key={room.key}
            type="button"
            size="sm"
            variant={active === room.key ? "secondary" : "ghost"}
            aria-pressed={active === room.key}
            onClick={() => setActive(room.key)}
            className="gap-2"
          >
            {roomLabel(t, room.name)}
            {pages.length > 1 && (
              <span className="text-xs text-muted-foreground">
                {t("roomDrawing.page", { page: page.page })}
              </span>
            )}
          </Button>
        ))}
      </div>
      <DrawingRoomReview
        key={selected.room.key}
        drawingId={drawingId}
        page={selected.page}
        room={selected.room}
        disabled={disabled}
        aiUnavailable={aiUnavailable}
        onApply={onApply}
        resources={activeRoomResources(roomInputs, sourceId, selected.room.key)}
        savedLayout={roomInputs.room_layouts?.find(
          (layout) =>
            layout.drawing?.source_document_id === sourceId &&
            layout.drawing?.room_key === selected.room.key,
        )}
        onPower={onPower}
        onSharedPower={onSharedPower}
        planningPower={planningPower}
        facilityGroups={roomInputs.site_constraints?.facility_groups}
      />
    </>
  );
}

function activeRoomResources(
  input: RoomInputs,
  sourceId: string,
  roomKey: string,
) {
  const layout = input.room_layouts?.find(
    (layout) =>
      layout.drawing?.source_document_id === sourceId &&
      layout.drawing?.room_key === roomKey,
  );
  const keys = new Set(layout?.drawing?.placements.map((p) => p.resource_key));
  return input.resources.filter((rack) => keys.has(rack.resource_key));
}

function DrawingRoomReview({
  drawingId,
  page,
  room,
  aiUnavailable,
  disabled,
  onApply,
  resources,
  onPower,
  onSharedPower,
  facilityGroups,
  savedLayout,
  planningPower,
}: {
  drawingId: string;
  page: Page;
  room: Room;
  aiUnavailable: boolean;
  disabled: boolean;
  onApply: ApplyDrawing;
  resources: RoomInputs["resources"];
  onPower: UpdatePower;
  onSharedPower: RoomSharedPowerUpdate;
  facilityGroups?: S["KickoffSiteFacilityGroup"][];
  savedLayout?: Layout;
  planningPower?: PlanningPowerSettings;
}) {
  const { t } = useTranslation();
  const scope = useEngineering().data;
  const [name, setName] = useState(
    savedLayout?.room || roomLabel(t, room.name),
  );
  const [site, setSite] = useState(savedLayout?.site || "");
  const [model, setModel] = useState(savedLayout?.model_revision_id || "");
  const [selected, setSelected] = useState<string | null>(null);
  const [selectedFeature, setSelectedFeature] = useState<string>();
  const [excluded, setExcluded] = useState(() => {
    const applied = savedLayout?.drawing?.placements;
    if (!applied) return new Set<string>();
    const saved = new Set(applied.map((p) => drawingBoxKey(p.source_box)));
    return new Set(
      room.rows.flatMap((row) =>
        row.racks
          .filter((r) => !saved.has(drawingBoxKey(r.box)))
          .map((r) => r.key),
      ),
    );
  });
  const [labels, setLabels] = useState<Record<string, string>>({});
  const [rackPower, setRackPower] = useState(new Map<string, RackPower>());
  const [points, setPoints] = useState<Point[]>([]);
  const [calibrating, setCalibrating] = useState(false);
  const [calibration, setCalibration] = useState(
    savedLayout?.drawing?.scale?.calibration,
  );
  const [focus, setFocus] = useState<DrawingFocus>();
  const showSource = calibrating || !!focus;
  const drawingViewport = useRef<HTMLDivElement>(null);
  const [distance, setDistance] = useState("");
  const [routing, setRouting] = useState<Routing>(() => ({
    routing_kind: savedLayout?.routing_kind,
    routing_offset_m: savedLayout?.routing_offset_m,
    cross_row_at: savedLayout?.cross_row_at,
  }));
  const racks = room.rows.flatMap((r) => r.racks);
  const rack = racks.find((r) => r.key === selected);
  const feature = room.spatial_features?.find((f) => f.key === selectedFeature);
  const clearance = room.row_clearances?.find(
    (gap) =>
      drawingClearanceKey(gap) === selectedFeature ||
      (gap.feature_key === feature?.key && !!feature),
  );
  const selectRack = (key: string) => {
    setSelected(key);
    setSelectedFeature(undefined);
  };
  const selectFeature = (key: string) => {
    setSelectedFeature(key);
    setSelected(null);
  };
  const included = racks.filter((r) => !excluded.has(r.key) && !isNonRack(r));
  const count = included.length;
  const unread = included.filter(
    (r) => !(labels[r.key] ?? r.label)?.trim(),
  ).length;
  const placements = new Map(
    savedLayout?.drawing?.placements.map((p) => [
      drawingBoxKey(p.source_box),
      p.resource_key,
    ]),
  );
  const savedResources = new Map(resources.map((r) => [r.resource_key, r]));
  const powerResources = included.map((r) => ({
    available_u: [],
    ...savedResources.get(placements.get(drawingBoxKey(r.box)) || ""),
    ...rackPower.get(r.key),
    resource_key: r.key,
  }));
  const powerLabels = new Map(
    included.map((r) => {
      const label = (labels[r.key] ?? r.label)?.trim();
      return [r.key, label ? `${r.key} · ${label}` : r.key];
    }),
  );
  const hasDrawingPower =
    page.discipline !== "hvac" &&
    page.power?.some(
      (p) => p.kind === "rack_power_limit" && p.room_key === room.key,
    );
  const setPower: UpdatePower = (keys, patch) => {
    setRackPower((current) => {
      const next = new Map(current);
      for (const key of keys) next.set(key, { ...next.get(key), ...patch });
      return next;
    });
    const selection = new Set(keys);
    const applied = included
      .filter((r) => selection.has(r.key))
      .flatMap((r) => {
        const key = placements.get(drawingBoxKey(r.box));
        return key ? [key] : [];
      });
    if (applied.length) onPower(applied, patch);
  };
  const draftCalibration =
    points.length === 2 &&
    Number(distance) > 0 &&
    Math.hypot(points[0].x - points[1].x, points[0].y - points[1].y) >= 1
      ? { a: points[0], b: points[1], distance_m: Number(distance) }
      : undefined;
  const metersPerPoint = calibration
    ? calibration.distance_m /
      Math.hypot(
        calibration.a.x - calibration.b.x,
        calibration.a.y - calibration.b.y,
      )
    : page.scale?.meters_per_point;
  const preview = useQuery({
    queryKey: [
      "interactive",
      "drawing-preview",
      scope?.project_id,
      scope?.deployment_id,
      drawingId,
      page.page,
    ],
    enabled: showSource,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET(
          "/kickoff/interactive/resources/drawings/{drawingId}/pages/{page}",
          {
            signal,
            parseAs: "blob",
            params: {
              header: planningHeaders(),
              path: { drawingId, page: page.page },
            },
          },
        ),
      ),
    staleTime: Infinity,
  });
  const [imageURL, setImageURL] = useState<string>();
  useEffect(() => {
    if (!preview.data) return;
    const url = URL.createObjectURL(preview.data);
    setImageURL(url);
    return () => URL.revokeObjectURL(url);
  }, [preview.data]);
  const apply = useMutation({
    mutationFn: async () => {
      const result = unwrap(
        await api.POST(
          "/kickoff/interactive/resources/drawings/{drawingId}/layout",
          {
            params: { header: planningHeaders(), path: { drawingId } },
            body: {
              page: page.page,
              room_key: room.key,
              room_name: name.trim(),
              site: site.trim() || undefined,
              model_revision_id: model || undefined,
              calibration,
              excluded_rack_keys: [...excluded],
              rack_labels: labels,
            },
          },
        ),
      );
      const sourceRacks = new Map(
        included.map((r) => [drawingBoxKey(r.box), r.key]),
      );
      const power = new Map<string, RackPower>();
      for (const placement of result.room_layouts?.[0]?.drawing?.placements ||
        []) {
        const rackKey = sourceRacks.get(drawingBoxKey(placement.source_box));
        if (!rackKey) continue;
        const previous = savedResources.get(
          placements.get(drawingBoxKey(placement.source_box)) || "",
        );
        const edited = rackPower.get(rackKey);
        // Keep declared power when a user's corrected rack mark changes the draft resource key.
        if (
          previous?.resource_key !== placement.resource_key &&
          previous?.available_power_w != null
        ) {
          power.set(placement.resource_key, {
            available_power_w: previous.available_power_w,
            power_supply_type: previous.power_supply_type,
            input_voltage_v: previous.input_voltage_v,
            dual_feed: previous.dual_feed,
            ...edited,
          });
        } else if (edited) {
          power.set(placement.resource_key, edited);
        }
      }
      onApply(
        {
          ...result,
          room_layouts: result.room_layouts?.map((layout) => ({
            ...layout,
            ...routing,
          })),
        },
        power,
      );
      return result;
    },
  });
  const region = focus
    ? evidenceViewBox(focus)
    : `0 0 ${page.width} ${page.height}`;
  const addCalibrationPoint = (e: MouseEvent<SVGSVGElement>) => {
    if (!calibrating) return;
    const svg = e.currentTarget;
    const matrix = svg.getScreenCTM();
    if (!matrix) return;
    const p = svg.createSVGPoint();
    p.x = e.clientX;
    p.y = e.clientY;
    const absolute = p.matrixTransform(matrix.inverse());
    if (
      absolute.x < 0 ||
      absolute.y < 0 ||
      absolute.x > page.width ||
      absolute.y > page.height
    )
      return;
    setPoints((prev) =>
      prev.length === 2
        ? [{ x: absolute.x, y: absolute.y }]
        : [...prev, { x: absolute.x, y: absolute.y }],
    );
  };
  return (
    <div className="grid min-h-0 items-start gap-0 lg:grid-cols-[minmax(0,1fr)_310px]">
      <div ref={drawingViewport} className="min-w-0 bg-surface lg:border-r">
        <div className="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-2">
          <div className="flex flex-wrap items-center gap-2 text-xs">
            <Badge variant="secondary">
              {t("roomDrawing.rows", { count: room.rows.length })}
            </Badge>
            <Badge variant="outline">{t("roomDrawing.racks", { count })}</Badge>
            {page.discipline === "hvac" && (
              <Badge variant="outline">{t("roomDrawing.hvacPlan")}</Badge>
            )}
            {room.needs_review && (
              <Badge variant="outline" className="text-warning">
                {t("roomDrawing.pendingRoom")}
              </Badge>
            )}
          </div>
          {showSource ? (
            <Button
              type="button"
              size="sm"
              variant="outline"
              onClick={() => {
                setFocus(undefined);
                setCalibrating(false);
              }}
            >
              {t("roomDrawing.backToCanvas")}
            </Button>
          ) : (
            !metersPerPoint &&
            !disabled && (
              <Button
                type="button"
                size="sm"
                variant="outline"
                onClick={() => {
                  setPoints([]);
                  setDistance("");
                  setCalibrating(true);
                }}
              >
                {t("roomDrawing.calibrate")}
              </Button>
            )
          )}
        </div>
        <DrawingEvidence
          page={page}
          roomKey={room.key}
          onLocate={(next) => {
            setFocus(next);
            setCalibrating(false);
            drawingViewport.current?.scrollIntoView({ block: "start" });
          }}
        />
        {!showSource ? (
          <DrawingRoomCanvas
            room={room}
            metersPerPoint={metersPerPoint}
            selected={selected ?? undefined}
            excluded={excluded}
            labels={labels}
            onSelect={selectRack}
            selectedFeature={selectedFeature}
            onSelectFeature={selectFeature}
          />
        ) : (
          <>
            <ErrorNotice error={preview.error} />
            <div className="relative flex h-[min(59dvh,620px)] min-h-64 justify-center p-2">
              {!imageURL && !preview.error && (
                <Loader2 className="absolute top-1/2 size-5 animate-spin text-primary" />
              )}
              <svg
                viewBox={region}
                role="group"
                aria-label={t("roomDrawing.view")}
                className={`h-full w-full select-none ${calibrating ? "cursor-crosshair" : ""}`}
                onClick={addCalibrationPoint}
              >
                {imageURL && (
                  <image
                    href={imageURL}
                    x="0"
                    y="0"
                    width={page.width}
                    height={page.height}
                    preserveAspectRatio="none"
                  />
                )}
                {focus?.paths?.map((path, index) => (
                  <polyline
                    key={index}
                    points={path.map((p) => `${p.x},${p.y}`).join(" ")}
                    fill="none"
                    stroke="currentColor"
                    strokeWidth={2}
                    vectorEffect="non-scaling-stroke"
                    className="text-primary"
                  />
                ))}
                {focus && (
                  <rect
                    x={focus.box.x}
                    y={focus.box.y}
                    width={focus.box.width}
                    height={focus.box.height}
                    stroke="currentColor"
                    strokeWidth={2}
                    vectorEffect="non-scaling-stroke"
                    className="fill-primary/10 text-primary"
                  />
                )}
                {!focus && points.length === 2 && (
                  <line
                    x1={points[0].x}
                    y1={points[0].y}
                    x2={points[1].x}
                    y2={points[1].y}
                    stroke="currentColor"
                    strokeWidth="2"
                    vectorEffect="non-scaling-stroke"
                    className="text-primary"
                  />
                )}
                {!focus &&
                  points.map((p, i) => (
                    <circle
                      key={i}
                      cx={p.x}
                      cy={p.y}
                      r={page.width * 0.003}
                      fill="currentColor"
                      className="text-primary"
                    />
                  ))}
              </svg>
            </div>
          </>
        )}
      </div>
      <aside className="flex h-full min-w-0 flex-col gap-3 p-4">
        {aiUnavailable && (
          <p className="text-xs leading-5 text-muted-foreground">
            {t("roomDrawing.aiUnavailable")}
          </p>
        )}
        {calibrating && (
          <div className="space-y-2 rounded-lg border p-3">
            <p className="text-xs text-muted-foreground">
              {t("roomDrawing.calibrationHint")} {points.length}/2
            </p>
            <Field label={t("roomDrawing.distance")}>
              <Input
                type="number"
                aria-label={t("roomDrawing.distance")}
                min="0.001"
                step="any"
                value={distance}
                onChange={(e) => setDistance(e.target.value)}
              />
            </Field>
            <Button
              type="button"
              size="sm"
              disabled={!draftCalibration}
              onClick={() => {
                setCalibration(draftCalibration);
                setCalibrating(false);
              }}
            >
              {t("roomDrawing.confirmCalibration")}
            </Button>
          </div>
        )}
        <div className="divide-y border-y">
          <RoomSettingsSheet
            icon={LayoutGrid}
            title={t("roomDrawing.roomSettings")}
            summary={
              [name, site].filter(Boolean).join(" · ") ||
              t("roomLayout.missing")
            }
            action={t("roomDrawing.editRoomSettings")}
            description={t("roomDrawing.editRoomDescription")}
            disabled={disabled}
          >
            <div className="space-y-4">
              <Field label={t("roomDrawing.room")}>
                <Input
                  maxLength={120}
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                />
              </Field>
              <Field label={t("roomDrawing.site")}>
                <Input
                  maxLength={120}
                  value={site}
                  onChange={(e) => setSite(e.target.value)}
                />
              </Field>
              <div className="space-y-1.5">
                <span className="text-sm font-medium">
                  {t("roomDrawing.model")}
                </span>
                <ModelConfigurationPicker
                  compact
                  modelType="rack"
                  value={model}
                  onChange={setModel}
                />
              </div>
              <div className="flex justify-end border-t pt-3">
                <SheetClose asChild>
                  <Button type="button">{t("roomLayout.settingsDone")}</Button>
                </SheetClose>
              </div>
            </div>
          </RoomSettingsSheet>
          <RoomSettingsSheet
            icon={Route}
            title={t("roomDrawing.routing")}
            summary={t("roomLayout." + (routing.routing_kind || "unknown"))}
            action={t("roomLayout.setSpaceRouting")}
            description={t("roomLayout.spaceDescription")}
            disabled={disabled}
          >
            <div className="space-y-4">
              <Field label={t("roomLayout.routing")}>
                <Choice
                  label={t("roomLayout.routing")}
                  value={routing.routing_kind || "unknown"}
                  options={["unknown", "overhead", "underfloor", "side"].map(
                    (k) => [k, t("roomLayout." + k)],
                  )}
                  onChange={(v) =>
                    setRouting((r) => ({
                      ...r,
                      routing_kind: v as Routing["routing_kind"],
                      routing_offset_m: undefined,
                    }))
                  }
                />
              </Field>
              {(routing.routing_kind === "overhead" ||
                routing.routing_kind === "underfloor") && (
                <Field label={t("roomLayout.routingOffset")}>
                  <Input
                    type="number"
                    min={0}
                    step="any"
                    value={routing.routing_offset_m ?? ""}
                    onChange={(e) => {
                      const value =
                        e.target.value === ""
                          ? undefined
                          : Number(e.target.value);
                      setRouting((r) => ({ ...r, routing_offset_m: value }));
                    }}
                  />
                </Field>
              )}
              <Field label={t("roomLayout.crossing")}>
                <Choice
                  label={t("roomLayout.crossing")}
                  value={routing.cross_row_at || "unknown"}
                  options={["unknown", "row_start", "row_end", "custom"].map(
                    (k) => [k, t("roomLayout." + k)],
                  )}
                  onChange={(v) =>
                    setRouting((r) => ({
                      ...r,
                      cross_row_at: v as Routing["cross_row_at"],
                    }))
                  }
                />
              </Field>

              <div className="flex justify-end border-t pt-3">
                <SheetClose asChild>
                  <Button type="button">{t("roomLayout.settingsDone")}</Button>
                </SheetClose>
              </div>
            </div>
          </RoomSettingsSheet>
          {count > 0 &&
            !disabled &&
            (resources.length > 0 || !hasDrawingPower || planningPower) && (
              <RoomPowerSettings
                resources={powerResources}
                rackLabel={(key) => powerLabels.get(key) || key}
                appliedRoom={resources}
                facilityGroups={facilityGroups}
                onSharedPower={onSharedPower}
                onApply={setPower}
                planningPower={planningPower}
              />
            )}
        </div>
        <div className="min-h-20 space-y-2 border-t pt-3">
          <div className="flex items-center justify-between gap-2">
            <span className="text-sm font-medium">
              {t(
                selectedFeature
                  ? "roomDrawing.inspectSpace"
                  : "roomDrawing.inspect",
              )}
            </span>
            {rack && <Badge variant="outline">{rack.key}</Badge>}
          </div>
          {feature || clearance ? (
            <>
              <p className="text-xs font-medium">
                {feature
                  ? [
                      clearance?.kind &&
                        t("roomDrawing.aisle." + clearance.kind),
                      t("roomDrawing.feature." + feature.kind),
                    ]
                      .filter(Boolean)
                      .join(" · ")
                  : t("roomDrawing.aisle." + (clearance?.kind || "untyped"))}
              </p>
              {clearance && (
                <p className="text-xs tabular-nums text-muted-foreground">
                  {clearance.row_a} · {clearance.row_b}
                  {metersPerPoint &&
                    ` · ${t("roomDrawing.clearance", {
                      meters: (clearance.box.height * metersPerPoint).toFixed(
                        2,
                      ),
                    })}`}
                </p>
              )}
              {feature && (
                <>
                  <p className="break-words text-xs leading-5 text-muted-foreground">
                    {feature.evidence_text}
                  </p>
                  {room.needs_review && !showSource && (
                    <Button
                      type="button"
                      size="sm"
                      variant="outline"
                      onClick={() => {
                        setFocus({ box: feature.source_box });
                      }}
                    >
                      {t("roomDrawing.locateFeature")}
                    </Button>
                  )}
                </>
              )}
            </>
          ) : rack && isNonRack(rack) ? (
            <p className="text-xs text-muted-foreground">
              {rack.marking || t("roomDrawing.excludedByDrawing")}
            </p>
          ) : rack ? (
            <>
              {metersPerPoint && (
                <p className="text-xs tabular-nums text-muted-foreground">
                  {t("roomDrawing.footprint", {
                    width: (
                      drawingPlanBox(room, rack).width * metersPerPoint
                    ).toFixed(2),
                    depth: (
                      drawingPlanBox(room, rack).height * metersPerPoint
                    ).toFixed(2),
                  })}
                </p>
              )}
              <Input
                aria-label={t("roomDrawing.mark")}
                placeholder={t("roomDrawing.markUnknown")}
                maxLength={60}
                value={labels[rack.key] ?? rack.label ?? ""}
                onChange={(e) =>
                  setLabels({ ...labels, [rack.key]: e.target.value })
                }
              />
              {!(labels[rack.key] ?? rack.label)?.trim() && !showSource && (
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => setFocus({ box: rack.box })}
                >
                  {t("roomDrawing.verifyRackMark")}
                </Button>
              )}
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => {
                  const next = new Set(excluded);
                  if (next.has(rack.key)) next.delete(rack.key);
                  else next.add(rack.key);
                  setExcluded(next);
                }}
              >
                {t(
                  excluded.has(rack.key)
                    ? "roomDrawing.restore"
                    : "roomDrawing.remove",
                )}
              </Button>
            </>
          ) : (
            <p className="text-xs leading-5 text-muted-foreground">
              {t("roomDrawing.clickSpace")}
            </p>
          )}
        </div>
        <div className="mt-auto space-y-2 border-t pt-3">
          {unread > 0 && (
            <p className="text-xs text-muted-foreground">
              {t("roomDrawing.labelsMissing", { count: unread })}
            </p>
          )}
          <ErrorNotice error={apply.error} />
          <Button
            type="button"
            className="w-full"
            disabled={
              disabled ||
              calibrating ||
              apply.isPending ||
              !name.trim() ||
              !count
            }
            onClick={() => apply.mutate()}
          >
            {apply.isPending ? (
              <Loader2 className="animate-spin" />
            ) : apply.isSuccess ? (
              <Check />
            ) : (
              <ScanLine />
            )}
            {t("roomDrawing.apply", { count })}
          </Button>
          {resources.length > 0 && (
            <div
              role="status"
              className="flex flex-wrap items-center justify-between gap-2 text-xs"
            >
              <span className="flex items-center gap-1.5 text-success">
                <Check className="size-3.5" /> {t("roomDrawing.applied")}
              </span>
            </div>
          )}
        </div>
      </aside>
    </div>
  );
}

function drawingBoxKey(box: S["KickoffDrawingBox"]) {
  return `${box.x},${box.y},${box.width},${box.height}`;
}

function evidenceViewBox({ box, paths }: DrawingFocus) {
  const points = paths?.flat() || [];
  const x = Math.min(box.x, ...points.map((p) => p.x));
  const y = Math.min(box.y, ...points.map((p) => p.y));
  const w = Math.max(box.x + box.width, ...points.map((p) => p.x)) - x;
  const h = Math.max(box.y + box.height, ...points.map((p) => p.y)) - y;
  const width = Math.max(135, w + 30);
  const height = Math.max(85, h + 30);
  return `${x + (w - width) / 2} ${y + (h - height) / 2} ${width} ${height}`;
}

function roomLabel(t: ReturnType<typeof useTranslation>["t"], name: string) {
  const fallback = /^Area (\d+)$/.exec(name);
  return fallback ? t("roomDrawing.area", { number: fallback[1] }) : name;
}
