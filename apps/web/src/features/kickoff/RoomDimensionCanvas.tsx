import { useEffect, useMemo } from "react";
import {
  ReactFlow,
  ReactFlowProvider,
  Background,
  Panel,
  useReactFlow,
  useViewport,
  type Node,
  type NodeProps,
} from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import { useTranslation } from "react-i18next";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { ZoomIn, ZoomOut, Scan } from "lucide-react";
type Preview = components["schemas"]["KickoffRoomLayoutPreview"];
type DimensionNode = Node<
  { preview: Preview; width: number; height: number },
  "dimensions"
>;
const SCALE = 85;
function geometry(data: Preview) {
  const metric = data.geometry_complete;
  const racks = data.racks.map((r) => ({
    r,
    x: metric ? r.x_m! * SCALE : r.slot_index * 65,
    y: metric ? r.y_m! * SCALE : r.row_index * 160,
    w: metric ? r.width_m! * SCALE : 56,
    h: metric ? r.depth_m! * SCALE : 95,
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
  data: { preview: data, width, height },
}: NodeProps<DimensionNode>) {
  const { t } = useTranslation();
  const tr = (k: string) => t("roomLayout." + k);
  const { metric, racks, roomW, roomH } = geometry(data);
  const ox = 70,
    oy = 60;
  const right = Math.max(0, ...racks.map((r) => r.x + r.w)),
    left = Math.min(0, ...racks.map((r) => r.x));
  const measureW = roomW ?? data.extent_width_m,
    measureH = roomH ?? data.extent_depth_m;
  return (
    <svg
      width={width}
      height={height}
      role="img"
      aria-label={tr("dimensionPreview")}
      className="pointer-events-none text-foreground select-none"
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
      {metric && measureW != null && (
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
      {metric && measureH != null && (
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
      {racks.map(({ r, x, y, w, h }) => (
        <g key={r.resource_key}>
          <rect
            x={ox + x}
            y={oy + y}
            width={w}
            height={h}
            rx="3"
            className="fill-card stroke-border"
          />
          <rect
            x={ox + x + 3}
            y={oy + y + 3}
            width={Math.max(1, w - 6)}
            height={Math.max(1, h - 6)}
            rx="2"
            className="fill-muted/60"
          />
          <rect
            x={ox + x + 3}
            y={r.facing === "positive_y" ? oy + y + h - 6 : oy + y + 3}
            width={Math.max(1, w - 6)}
            height="3"
            className="fill-primary"
          />
          <text
            x={ox + x + w / 2}
            y={oy + y + h / 2}
            textAnchor="middle"
            className="fill-foreground text-[13px] font-medium"
          >
            {r.resource_key.split("-").at(-1)}
          </text>
          <text
            x={ox + x + w / 2}
            y={oy + y + h / 2 + 18}
            textAnchor="middle"
            className="fill-muted-foreground text-[11px]"
          >
            {r.height_u ? `${r.height_u}U` : "—"}
          </text>
        </g>
      ))}
      {data.specification.row_counts.map((_, i) => {
        const row = racks.find((r) => r.r.row_index === i);
        return row ? (
          <text
            key={i}
            x={ox - 20}
            y={oy + row.y + 18}
            textAnchor="middle"
            className="fill-muted-foreground text-xs"
          >
            {data.specification.row_names?.[i] || String.fromCharCode(65 + i)}
          </text>
        ) : null;
      })}
    </svg>
  );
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
function DimensionViewport({ data }: { data: Preview }) {
  const { t } = useTranslation();
  const tr = (k: string) => t("roomLayout." + k);
  const flow = useReactFlow();
  const { width, height } = geometry(data);
  const nodes = useMemo<DimensionNode[]>(
    () => [
      {
        id: "room-dimensions",
        type: "dimensions",
        position: { x: 0, y: 0 },
        style: { width, height, border: 0, background: "transparent" },
        data: { preview: data, width, height },
        draggable: false,
        selectable: false,
        connectable: false,
        focusable: false,
      },
    ],
    [data, width, height],
  );
  useEffect(() => {
    void flow.fitBounds(
      { x: 0, y: 0, width, height },
      { padding: 0.12, duration: 0 },
    );
  }, [width, height, flow]);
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
        fitView
        fitViewOptions={{ padding: 0.12 }}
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
          <p>{tr("canvasHint")}</p>
          {models.length > 0 && (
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
export function RoomDimensionCanvas({ data }: { data: Preview }) {
  return (
    <ReactFlowProvider>
      <DimensionViewport data={data} />
    </ReactFlowProvider>
  );
}
