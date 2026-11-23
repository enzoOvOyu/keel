import { useEffect, useMemo } from "react";
import {
  ReactFlow,
  ReactFlowProvider,
  Background,
  Panel,
  useReactFlow,
  useStore,
  useViewport,
  type Node,
  type NodeProps,
} from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import { useTranslation } from "react-i18next";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { ZoomIn, ZoomOut, Scan } from "lucide-react";
import { DrawingSpaceLayer, type DrawingSpace } from "./DrawingSpaceLayer";
type Preview = components["schemas"]["KickoffRoomLayoutPreview"];
type RoomDrawing = Pick<
  Preview,
  "geometry_complete" | "aisles" | "extent_width_m" | "extent_depth_m"
> & {
  specification: Pick<
    Preview["specification"],
    "row_counts" | "row_names" | "room_width_m" | "room_depth_m" | "rack_gap_m"
  >;
  racks: (Omit<Preview["racks"][number], "facing"> & {
    facing?: Preview["racks"][number]["facing"];
    displayLabel?: string;
    excluded?: boolean;
    frontEdge?: "left" | "right" | "top" | "bottom";
  })[];
  drawingSpace?: DrawingSpace;
};
type RackSelection = {
  active?: string;
  highlighted: ReadonlySet<string>;
  counts: ReadonlyMap<string, number>;
  select: (key: string) => void;
  activeFeature?: string;
  selectFeature?: (key: string) => void;
};
type CanvasProps = { data: RoomDrawing; selection?: RackSelection };
type DimensionNode = Node<
  {
    preview: RoomDrawing;
    width: number;
    height: number;
    selection?: RackSelection;
  },
  "dimensions"
>;
const SCALE = 85;
const DRAWING_SCALE = 4;
function geometry(data: RoomDrawing) {
  const metric = data.geometry_complete;
  const racks = data.racks.map((r) => ({
    r,
    x: metric
      ? r.x_m! * SCALE
      : r.drawing_box
        ? r.drawing_box.x * DRAWING_SCALE
        : r.slot_index * 65,
    y: metric
      ? r.y_m! * SCALE
      : r.drawing_box
        ? r.drawing_box.y * DRAWING_SCALE
        : r.row_index * 160,
    w: metric
      ? r.width_m! * SCALE
      : r.drawing_box
        ? r.drawing_box.width * DRAWING_SCALE
        : 56,
    h: metric
      ? r.depth_m! * SCALE
      : r.drawing_box
        ? r.drawing_box.height * DRAWING_SCALE
        : 95,
  }));
  const roomW = metric ? data.specification.room_width_m : undefined,
    roomH = metric ? data.specification.room_depth_m : undefined;
  const width = Math.max(
    530,
    ...racks.map((r) => r.x + r.w + 140),
    (roomW || 0) * SCALE + 140,
  );
  const height = Math.max(
    360,
    ...racks.map((r) => r.y + r.h + 120),
    (roomH || 0) * SCALE + 120,
  );
  return { metric, racks, roomW, roomH, width, height };
}
function Drawing({
  data: { preview: data, width, height, selection },
}: NodeProps<DimensionNode>) {
  const { t } = useTranslation();
  const tr = (k: string) => t("roomLayout." + k);
  const zoom = useStore((state) => (selection ? state.transform[2] : 1));
  const { metric, racks, roomW, roomH } = geometry(data);
  const ox = 70,
    oy = 60;
  const right = Math.max(0, ...racks.map((r) => r.x + r.w)),
    left = Math.min(0, ...racks.map((r) => r.x));
  const measureW = roomW ?? data.extent_width_m,
    measureH = roomH ?? data.extent_depth_m;
  const cad = data.drawingSpace;
  return (
    <svg
      width={width}
      height={height}
      role={selection ? "group" : "img"}
      aria-label={tr("dimensionPreview")}
      className="pointer-events-none select-none text-foreground"
    >
      {metric && roomW != null && roomH != null && (
        <rect
          x={ox}
          y={oy}
          width={roomW * SCALE}
          height={roomH * SCALE}
          rx="2"
          className="fill-background stroke-border"
          strokeDasharray="6 4"
        />
      )}
      {!cad && metric && measureW != null && (
        <g className="stroke-muted-foreground">
          <path
            d={`M${ox} 30 H${ox + measureW * SCALE} M${ox} 24 V36 M${ox + measureW * SCALE} 24 V36`}
            fill="none"
          />
          <text
            x={ox + (measureW * SCALE) / 2}
            y="20"
            textAnchor="middle"
            stroke="none"
            className="fill-foreground text-[13px] font-medium"
          >
            {tr(roomW != null ? "roomWidth" : "layoutWidth")}{" "}
            {measureW.toFixed(2)} m
          </text>
        </g>
      )}
      {!cad && metric && measureH != null && (
        <g className="stroke-muted-foreground">
          <path
            d={`M34 ${oy} V${oy + measureH * SCALE} M28 ${oy} H40 M28 ${oy + measureH * SCALE} H40`}
            fill="none"
          />
          <text
            transform={`translate(20 ${oy + (measureH * SCALE) / 2}) rotate(-90)`}
            textAnchor="middle"
            stroke="none"
            className="fill-foreground text-[13px] font-medium"
          >
            {tr(roomH != null ? "roomDepth" : "layoutDepth")}{" "}
            {measureH.toFixed(2)} m
          </text>
        </g>
      )}
      {data.aisles.map((a) => {
        const y = metric ? a.y_m! * SCALE : a.row_a * 160 + 95;
        const h = metric ? (a.clearance_m || 0) * SCALE : 65;
        return (
          <g key={a.row_a}>
            <rect
              x={ox + left}
              y={oy + y}
              width={right - left}
              height={h}
              className={
                a.kind === "cold"
                  ? "fill-info/10"
                  : a.kind === "hot"
                    ? "fill-warning/10"
                    : "fill-muted"
              }
            />
            {h >= 18 && (
              <text
                x={ox + (right + left) / 2}
                y={oy + y + h / 2 + 4}
                textAnchor="middle"
                className="fill-muted-foreground text-[13px]"
              >
                {tr(a.kind)} ·{" "}
                {a.clearance_m != null ? `${a.clearance_m} m` : tr("missing")}
              </text>
            )}
          </g>
        );
      })}
      {cad && (
        <DrawingSpaceLayer
          data={cad}
          factor={
            cad.metersPerPoint ? cad.metersPerPoint * SCALE : DRAWING_SCALE
          }
          ox={ox}
          oy={oy}
          zoom={zoom}
          active={selection?.activeFeature}
          select={selection?.selectFeature}
        />
      )}
      {racks.map(({ r, x, y, w, h }) => {
        const key = r.resource_key;
        const active = selection?.active === key;
        const highlighted = selection?.highlighted.has(key);
        const count = selection?.counts.get(key) ?? 0;
        const label = r.displayLabel ?? (key.split("-").at(-1) || key);
        const placement =
          cad && label && !r.excluded
            ? rackLabelPlacement(label, w, h, zoom)
            : undefined;
        const centerX = ox + x + w / 2;
        const centerY = oy + y + h / 2;
        const showDetail =
          !cad && (!selection || (w * zoom >= 30 && h * zoom >= 30));
        const detail = cad
          ? ""
          : selection
            ? count
              ? t("roomLayout.assignedAssets", { count })
              : tr("standbyRack")
            : r.height_u
              ? `${r.height_u}U`
              : "—";
        return (
          <g
            key={key}
            role={selection ? "button" : undefined}
            tabIndex={selection ? 0 : undefined}
            aria-label={
              selection
                ? r.displayLabel
                  ? `${key} · ${label}`
                  : key
                : undefined
            }
            aria-pressed={selection ? active : undefined}
            className={
              selection
                ? "group nopan nodrag pointer-events-auto cursor-pointer focus-visible:outline-none"
                : undefined
            }
            onClick={selection ? () => selection.select(key) : undefined}
            onKeyDown={
              selection
                ? (event) => {
                    if (event.key === "Enter" || event.key === " ") {
                      event.preventDefault();
                      selection.select(key);
                    }
                  }
                : undefined
            }
          >
            {selection && (
              <title>
                {[key, cad ? label : detail].filter(Boolean).join(" · ")}
              </title>
            )}
            <rect
              x={ox + x}
              y={oy + y}
              width={w}
              height={h}
              rx="3"
              vectorEffect={cad ? "non-scaling-stroke" : undefined}
              className={
                r.excluded
                  ? "fill-transparent stroke-muted-foreground/55"
                  : active
                    ? "fill-primary/10 stroke-primary stroke-2"
                    : highlighted
                      ? "fill-card stroke-primary stroke-2"
                      : cad
                        ? "fill-card stroke-muted-foreground/60 group-hover:stroke-primary group-focus-visible:stroke-ring group-focus-visible:stroke-2"
                        : "fill-card stroke-border group-hover:stroke-primary group-focus-visible:stroke-ring group-focus-visible:stroke-2"
              }
              strokeDasharray={r.excluded ? "3 3" : undefined}
            />
            {!cad && (
              <rect
                x={ox + x + 3}
                y={oy + y + 3}
                width={Math.max(1, w - 6)}
                height={Math.max(1, h - 6)}
                rx="2"
                className={
                  r.excluded
                    ? "fill-transparent"
                    : active || highlighted
                      ? "fill-primary/10"
                      : "fill-muted/60"
                }
              />
            )}
            {r.facing && r.facing !== "unknown" && (
              <rect
                x={ox + x + 3}
                y={r.facing === "positive_y" ? oy + y + h - 6 : oy + y + 3}
                width={Math.max(1, w - 6)}
                height="3"
                className="fill-primary"
              />
            )}
            {r.frontEdge && !r.excluded && (
              <path
                d={rackFrontPath(r.frontEdge, ox + x, oy + y, w, h)}
                className="stroke-info"
                strokeWidth="2"
                vectorEffect="non-scaling-stroke"
              />
            )}
            {(!cad || placement) && (
              <text
                x={centerX}
                y={centerY}
                textAnchor="middle"
                dominantBaseline={!showDetail ? "central" : undefined}
                className="pointer-events-none fill-foreground text-[13px] font-medium tabular-nums"
                transform={
                  placement?.vertical
                    ? `rotate(-90 ${centerX} ${centerY})`
                    : undefined
                }
                textLength={placement?.maxLength}
                lengthAdjust={
                  placement?.maxLength ? "spacingAndGlyphs" : undefined
                }
                style={
                  placement
                    ? { fontSize: placement.fontSize }
                    : selection
                      ? {
                          fontSize: Math.min(
                            (w * 1.6) / Math.max(3, label.length),
                            Math.max(13, 10 / zoom),
                          ),
                        }
                      : undefined
                }
              >
                {label}
              </text>
            )}
            {showDetail && detail && (
              <text
                x={ox + x + w / 2}
                y={oy + y + h / 2 + 18}
                textAnchor="middle"
                className="fill-muted-foreground text-[11px]"
              >
                {detail}
              </text>
            )}
          </g>
        );
      })}
      {data.specification.row_counts.map((_, i) => {
        const row = racks.find((r) => r.r.row_index === i);
        if (!row) return null;
        const vertical = cad?.axis === "y";
        return (
          <text
            key={i}
            x={vertical ? ox + row.x + row.w / 2 : ox - (cad ? 18 / zoom : 20)}
            y={vertical ? oy - 10 / zoom : oy + row.y + (cad ? row.h / 2 : 18)}
            textAnchor="middle"
            dominantBaseline={cad ? "central" : undefined}
            className="fill-muted-foreground text-xs"
            style={cad ? { fontSize: 10 / zoom } : undefined}
          >
            {data.specification.row_names?.[i] || String.fromCharCode(65 + i)}
          </text>
        );
      })}
    </svg>
  );
}

function rackLabelPlacement(
  label: string,
  width: number,
  height: number,
  zoom: number,
) {
  const units = Array.from(label).reduce(
    (sum, char) => sum + (char.codePointAt(0)! < 128 ? 0.62 : 1),
    0,
  );
  const w = width * zoom - 2;
  const h = height * zoom - 2;
  const horizontalSize = Math.min(h, w / units);
  const verticalSize = Math.min(w, h / units);
  const vertical = horizontalSize < 9 && verticalSize > horizontalSize;
  const available = vertical ? h : w;
  const crossSize = vertical ? w : h;
  if (crossSize < 8 || available < Math.max(7, units * 4)) return undefined;
  const pixels = Math.max(8, Math.min(11, crossSize, available / units));
  return {
    vertical,
    fontSize: pixels / zoom,
    maxLength: pixels * units > available ? available / zoom : undefined,
  };
}

function rackFrontPath(
  edge: NonNullable<RoomDrawing["racks"][number]["frontEdge"]>,
  x: number,
  y: number,
  w: number,
  h: number,
) {
  switch (edge) {
    case "left":
      return `M${x} ${y}v${h}`;
    case "right":
      return `M${x + w} ${y}v${h}`;
    case "top":
      return `M${x} ${y}h${w}`;
    case "bottom":
      return `M${x} ${y + h}h${w}`;
  }
}
const nodeTypes = { dimensions: Drawing };
function CanvasControls() {
  const { t } = useTranslation();
  const tr = (k: string) => t("roomLayout." + k);
  const flow = useReactFlow();
  const { zoom } = useViewport();
  return (
    <Panel
      position="bottom-right"
      className="flex items-center gap-1 rounded-lg border bg-card p-1 shadow-sm"
    >
      <Button
        type="button"
        size="icon-sm"
        variant="ghost"
        aria-label={tr("zoomOut")}
        title={tr("zoomOut")}
        onClick={() => void flow.zoomOut({ duration: 0 })}
      >
        <ZoomOut />
      </Button>
      <span className="w-12 text-center text-xs tabular-nums text-muted-foreground">
        {Math.round(zoom * 100)}%
      </span>
      <Button
        type="button"
        size="icon-sm"
        variant="ghost"
        aria-label={tr("zoomIn")}
        title={tr("zoomIn")}
        onClick={() => void flow.zoomIn({ duration: 0 })}
      >
        <ZoomIn />
      </Button>
      <span className="mx-1 h-4 border-l" />
      <Button
        type="button"
        size="icon-sm"
        variant="ghost"
        aria-label={tr("fitCanvas")}
        title={tr("fitCanvas")}
        onClick={() => void flow.fitView({ padding: 0.12, duration: 0 })}
      >
        <Scan />
      </Button>
    </Panel>
  );
}
function DimensionViewport({ data, selection }: CanvasProps) {
  const { t } = useTranslation();
  const tr = (k: string) => t("roomLayout." + k);
  const flow = useReactFlow();
  const { width, height, racks, metric } = geometry(data);
  const focusRacks = !!selection && metric && racks.length > 0;
  // On review, start on the populated floor area, with fit-to-canvas still showing the full declared boundary.
  const x = focusRacks ? Math.min(...racks.map((rack) => rack.x)) + 28 : 0;
  const y = focusRacks ? Math.min(...racks.map((rack) => rack.y)) + 16 : 0;
  const focusWidth = focusRacks
    ? Math.max(...racks.map((rack) => rack.x + rack.w)) + 110 - x
    : width;
  const focusHeight = focusRacks
    ? Math.max(...racks.map((rack) => rack.y + rack.h)) + 96 - y
    : height;
  const nodes = useMemo<DimensionNode[]>(
    () => [
      {
        id: "room-dimensions",
        type: "dimensions",
        position: { x: 0, y: 0 },
        style: { width, height, border: 0, background: "transparent" },
        data: { preview: data, width, height, selection },
        draggable: false,
        selectable: false,
        connectable: false,
        focusable: false,
      },
    ],
    [data, width, height, selection],
  );
  useEffect(() => {
    void flow.fitBounds(
      { x, y, width: focusWidth, height: focusHeight },
      { padding: 0.12, duration: 0 },
    );
  }, [x, y, focusWidth, focusHeight, flow]);
  const models = [
    ...new Map(
      data.racks
        .filter((r) => r.width_m != null && r.depth_m != null)
        .map((r) => [`${r.width_m}x${r.depth_m}`, r]),
    ).values(),
  ];
  return (
    <div
      className="h-[520px] w-full bg-muted/20"
      role="region"
      aria-label={tr("dimensionCanvas")}
    >
      <ReactFlow<DimensionNode>
        nodes={nodes}
        edges={[]}
        nodeTypes={nodeTypes}
        fitView={!focusRacks}
        fitViewOptions={{ padding: 0.12 }}
        onInit={(instance) => {
          if (focusRacks)
            void instance.fitBounds(
              { x, y, width: focusWidth, height: focusHeight },
              { padding: 0.12, duration: 0 },
            );
        }}
        minZoom={0.05}
        maxZoom={4}
        nodesDraggable={false}
        nodesConnectable={false}
        nodesFocusable={false}
        elementsSelectable={false}
        panOnDrag
        zoomOnDoubleClick={false}
        deleteKeyCode={null}
        selectionKeyCode={null}
        proOptions={{ hideAttribution: true }}
      >
        <Background gap={20} size={1} />
        <Panel
          position="top-left"
          className="pointer-events-none max-w-[80%] rounded-md border bg-card/95 px-3 py-2 text-xs text-muted-foreground"
        >
          <p>
            {data.drawingSpace
              ? t(
                  data.geometry_complete
                    ? "roomDrawing.scaleReady"
                    : "roomDrawing.scaleUnknown",
                )
              : tr(
                  selection
                    ? data.geometry_complete
                      ? "metric"
                      : "schematic"
                    : "canvasHint",
                )}
          </p>
          {focusRacks &&
            data.specification.room_width_m != null &&
            data.specification.room_depth_m != null && (
              <p className="mt-1 tabular-nums">
                {tr("declaredRoomSize")} {data.specification.room_width_m} ×{" "}
                {data.specification.room_depth_m} m
              </p>
            )}
          {!data.drawingSpace && models.length > 0 && (
            <p className="mt-1">
              {tr("rackFootprint")}{" "}
              {models
                .map(
                  (r) =>
                    `${r.width_m!.toFixed(2)} × ${r.depth_m!.toFixed(2)} m`,
                )
                .join(" / ")}
            </p>
          )}
          {data.specification.rack_gap_m != null && (
            <p className="mt-1">
              {tr("rackGap")} {data.specification.rack_gap_m} m
            </p>
          )}
        </Panel>
        <CanvasControls />
      </ReactFlow>
    </div>
  );
}
export function RoomDimensionCanvas(props: CanvasProps) {
  return (
    <ReactFlowProvider>
      <DimensionViewport {...props} />
    </ReactFlowProvider>
  );
}
