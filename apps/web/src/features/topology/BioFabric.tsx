import {
  useEffect,
  useMemo,
  useRef,
  useState,
  type PointerEvent,
  type ReactNode,
} from "react";
import { ArrowLeft, ArrowRight, Focus, Minus, Plus } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import type { SetView } from "./shared";
import { QueryState } from "./QueryShared";
import { BioFabricInspector } from "./BioFabricInspector";
import { useConnections, type MemberQuery } from "./query";
import { useEngineeringCopy, type QuerySource } from "./CablingTraceShared";
import { BioFabricPixi } from "./BioFabricPixi";
import {
  BioFabricReview,
  BioNetworkLegend,
  bioLenses,
} from "./BioFabricReview";
import {
  bioGeometry,
  bioHit,
  bioTile,
  bioLabelWidth,
  bioRowPitch,
  bioColumnPitch,
  bioPad,
  type BioColumn,
  type BioWindow,
} from "./biofabric-model";

const emptyWindow: BioWindow = {
  layout_id: "",
  rows: [],
  columns: [],
  overview: [],
  row_count: 0,
  column_count: 0,
  exception_count: 0,
};

export default function BioFabric({
  collection,
  source,
  set,
  scopeControl,
}: {
  collection: Partial<MemberQuery>;
  source: QuerySource;
  set: SetView;
  scopeControl: ReactNode;
}) {
  const c = useEngineeringCopy();
  const lens =
    bioLenses.find((item) => item === source.params.get("bio_lens")) ?? "all";
  const rack =
    lens === "tor" ? source.params.get("bio_rack") || undefined : undefined;
  const networkScope = source.source.network_scope ?? "";
  const singlePlane =
    collection.plane === "A" ||
    collection.plane === "B" ||
    /^(?:planned(?:-plane)?:\[.*,"[AB]"(?:,|\])|reviewed:nvl72:compute_p[ab]$)/.test(
      networkScope,
    );
  const [reviewCursors, setReviewCursors] = useState<string[]>([]);
  const canvas = useRef<HTMLDivElement>(null);
  const frame = useRef(0);
  const autoFocus = useRef("");
  const drag = useRef<{
    x: number;
    y: number;
    left: number;
    top: number;
    moved: boolean;
  }>(null);
  const focusTrigger = useRef<HTMLElement | SVGElement>(null);
  const [size, setSize] = useState({ width: 0, height: 0 });
  const [scroll, setScroll] = useState({ left: 0, top: 0 });
  const [zoom, setZoom] = useState(1);
  const [hovered, setHovered] = useState<string>();
  const [exceptionCursors, setExceptionCursors] = useState<string[]>();
  const [exception, setException] = useState<{
    cable?: string;
    connection?: string;
  }>();
  const cable = source.params.get("bio_column") || undefined;
  const device = source.params.get("bio_node") || undefined;
  const paneWidth = Math.max(0, size.width - bioLabelWidth);
  const rowTile = bioTile(scroll.top, size.height, bioRowPitch * zoom);
  const columnTile = bioTile(scroll.left, paneWidth, bioColumnPitch * zoom);
  const layout = useConnections(
    source,
    {
      ...collection,
      view: "biofabric",
      bio_row: rowTile.start,
      bio_rows: rowTile.count,
      bio_column: columnTile.start,
      bio_columns: columnTile.count,
      bio_lens: lens,
      bio_rack_id: rack,
      bio_review_cursor: reviewCursors.at(-1),
      bio_device_id: device,
      bio_focus_id: cable,
      bio_exceptions: exceptionCursors != null || undefined,
      bio_exception_cursor: exceptionCursors?.at(-1),
    },
    size.width > 0,
  );
  const graph = layout.data?.biofabric ?? emptyWindow;
  const geometry = useMemo(
    () =>
      bioGeometry(graph, zoom, scroll.left, scroll.top, paneWidth, size.height),
    [graph, zoom, scroll.left, scroll.top, paneWidth, size.height],
  );

  useEffect(() => {
    const el = canvas.current;
    if (!el) return;
    const observer = new ResizeObserver(() =>
      setSize({ width: el.clientWidth, height: el.clientHeight }),
    );
    observer.observe(el);
    return () => {
      observer.disconnect();
      cancelAnimationFrame(frame.current);
    };
  }, []);

  const worldWidth = graph.column_count * bioColumnPitch * zoom + 2 * bioPad;
  const worldHeight = graph.row_count * bioRowPitch * zoom + 2 * bioPad;
  const motion = () =>
    window.matchMedia("(prefers-reduced-motion: reduce)").matches
      ? "instant"
      : "smooth";
  useEffect(() => {
    if (!cable && !device) {
      autoFocus.current = "";
      return;
    }
    const id = `${cable ?? ""}:${device ?? ""}`;
    if (
      layout.isPlaceholderData ||
      autoFocus.current === id ||
      graph.focus_column == null ||
      graph.focus_row == null ||
      !canvas.current
    )
      return;
    autoFocus.current = id;
    const x = bioPad + (graph.focus_column + 0.5) * bioColumnPitch * zoom;
    const y = bioPad + (graph.focus_row + 0.5) * bioRowPitch * zoom;
    const el = canvas.current;
    if (
      x < el.scrollLeft + 12 ||
      x > el.scrollLeft + paneWidth - 12 ||
      y < el.scrollTop + 12 ||
      y > el.scrollTop + size.height - 12
    ) {
      el.scrollTo({
        left: x - paneWidth / 2,
        top: y - size.height / 2,
        behavior: motion(),
      });
    }
  }, [
    cable,
    device,
    graph.focus_column,
    graph.focus_row,
    layout.isPlaceholderData,
    paneWidth,
    size.height,
    zoom,
  ]);

  function captureFocus(element?: HTMLElement | SVGElement) {
    const active = element ?? document.activeElement;
    if (active instanceof HTMLElement || active instanceof SVGElement)
      focusTrigger.current = active;
  }

  function choose(
    edge?: BioColumn,
    owner?: string,
    id = edge?.cable_id,
    element?: HTMLElement | SVGElement,
  ) {
    if (element || (!cable && !device && !exception)) captureFocus(element);
    setException(undefined);
    set({
      bio_column: id ?? null,
      bio_node: owner ?? null,
      bio_member_cursor: null,
      selected: null,
      selected_kind: null,
    });
  }

  function closeDetail() {
    setException(undefined);
    set({ bio_column: null, bio_node: null, bio_member_cursor: null });
    (focusTrigger.current?.isConnected
      ? focusTrigger.current
      : canvas.current
    )?.focus({ preventScroll: true });
  }

  function move(event: PointerEvent<HTMLDivElement>) {
    if (drag.current) {
      const dx = event.clientX - drag.current.x,
        dy = event.clientY - drag.current.y;
      if (drag.current.moved || Math.hypot(dx, dy) > 5) {
        drag.current.moved = true;
        event.currentTarget.setPointerCapture(event.pointerId);
        event.currentTarget.scrollTo({
          left: drag.current.left - dx,
          top: drag.current.top - dy,
          behavior: "instant",
        });
        setHovered(undefined);
        return;
      }
    }
    const bounds = event.currentTarget.getBoundingClientRect();
    setHovered(
      bioHit(
        geometry,
        event.clientX - bounds.left - bioLabelWidth,
        event.clientY - bounds.top,
      )?.edge.cable_id,
    );
  }

  const displayCable =
    cable ??
    (lens !== "all" && device && !layout.isPlaceholderData
      ? graph.focus_cable_id
      : undefined);
  const selections = {
    bio_column: null,
    bio_node: null,
    bio_member_cursor: null,
  };
  const detailVisible = !!(cable || device || exception);
  const viewportHeight =
    "clamp(16rem, " + worldHeight + "px, min(48rem, 52vh))";

  return (
    <section
      className="bio2 topo-surface"
      data-biofabric="devices"
      onKeyDown={(event) => {
        if (event.key === "Escape" && detailVisible) {
          event.stopPropagation();
          closeDetail();
        }
      }}
    >
      <header className="bio2-header">
        <div>
          <h2>BioFabric</h2>
          <p>
            {graph.column_count.toLocaleString()} {c("条线缆", "cables")}
            <span aria-hidden="true"> · </span>
            {graph.row_count.toLocaleString()}{" "}
            {c("台端接设备", "connected devices")}
          </p>
        </div>
        <div className="bio2-controls">
          <div
            className="bio2-lenses"
            role="group"
            aria-label={c("布线范围", "Cabling lenses")}
          >
            {bioLenses.map((item) => (
              <Button
                key={item}
                size="sm"
                variant="ghost"
                aria-pressed={item === lens}
                onClick={() =>
                  set({
                    ...selections,
                    bio_lens: item === "all" ? null : item,
                    bio_rack: null,
                  })
                }
              >
                {item === "all"
                  ? c("全部", "All")
                  : item === "tor"
                    ? "ToR"
                    : item === "ab"
                      ? "A/B"
                      : c("存储", "Storage")}
              </Button>
            ))}
          </div>
          {scopeControl}
          <div className="bio2-zoom">
            <Button
              size="icon"
              variant="ghost"
              aria-label={c("缩小", "Zoom out")}
              disabled={zoom <= 0.65}
              onClick={() => setZoom((z) => Math.max(0.65, z - 0.15))}
            >
              <Minus />
            </Button>
            <Button
              size="sm"
              variant="ghost"
              aria-label={c("还原缩放", "Reset zoom")}
              onClick={() => setZoom(1)}
            >
              {Math.round(zoom * 100)}%
            </Button>
            <Button
              size="icon"
              variant="ghost"
              aria-label={c("放大", "Zoom in")}
              disabled={zoom >= 1.45}
              onClick={() => setZoom((z) => Math.min(1.45, z + 0.15))}
            >
              <Plus />
            </Button>
          </div>
          <Button
            size="icon"
            variant="outline"
            aria-label={c("返回画布起点", "Return to canvas origin")}
            onClick={() =>
              canvas.current?.scrollTo({ left: 0, top: 0, behavior: motion() })
            }
          >
            <Focus />
          </Button>
        </div>
      </header>
      <QueryState query={layout} />
      <BioFabricReview
        graph={graph}
        lens={lens}
        rack={rack}
        onRack={(id) => set({ ...selections, bio_rack: id ?? null })}
        onRackCable={(id, owner) => choose(undefined, owner, id)}
        previous={reviewCursors.length > 0}
        onPrevious={() => setReviewCursors(reviewCursors.slice(0, -1))}
        onNext={(cursor) => setReviewCursors([...reviewCursors, cursor])}
        pending={layout.isPending || layout.isPlaceholderData}
        singlePlane={singlePlane}
      />
      <div className="bio2-stage">
        <div className="bio2-screen">
          <div className="bio2-index">
            <span>{c("设备", "Devices")}</span>
            <span>
              {c("线缆列", "Cable columns")}{" "}
              {graph.column_count > 0 &&
                `· ${Math.min(graph.column_count, Math.max(1, Math.floor((scroll.left - bioPad) / (bioColumnPitch * zoom)) + 1))}–${Math.min(graph.column_count, Math.max(1, Math.ceil((scroll.left + paneWidth - bioPad) / (bioColumnPitch * zoom))))} / ${graph.column_count.toLocaleString()}`}
            </span>
          </div>
          <div
            ref={canvas}
            className="bio2-viewport"
            style={{ height: viewportHeight }}
            aria-label={c(
              "BioFabric 设备与物理线缆画布",
              "BioFabric device and physical cable canvas",
            )}
            tabIndex={0}
            onScroll={(event) => {
              const el = event.currentTarget;
              cancelAnimationFrame(frame.current);
              frame.current = requestAnimationFrame(() =>
                setScroll({ left: el.scrollLeft, top: el.scrollTop }),
              );
            }}
            onPointerDown={(event) => {
              if (
                event.button !== 0 ||
                (event.target as Element).closest('[role="button"]')
              )
                return;
              drag.current = {
                x: event.clientX,
                y: event.clientY,
                left: event.currentTarget.scrollLeft,
                top: event.currentTarget.scrollTop,
                moved: false,
              };
            }}
            onPointerMove={move}
            onPointerLeave={() => {
              if (!drag.current?.moved) drag.current = null;
              setHovered(undefined);
            }}
            onPointerCancel={() => {
              drag.current = null;
            }}
            onPointerUp={(event) => {
              if (!drag.current) return;
              const moved = drag.current.moved;
              drag.current = null;
              if (moved) return;
              const rect = event.currentTarget.getBoundingClientRect();
              const hit = bioHit(
                geometry,
                event.clientX - rect.left - bioLabelWidth,
                event.clientY - rect.top,
              );
              if (hit)
                choose(hit.edge, hit.device, undefined, event.currentTarget);
            }}
          >
            <div
              className="bio2-world"
              style={{
                width: Math.max(size.width, worldWidth + bioLabelWidth),
                height: Math.max(size.height, worldHeight),
              }}
            >
              <div
                className="bio2-camera"
                style={{ width: size.width, height: size.height }}
              >
                {!!paneWidth && (
                  <BioFabricPixi
                    geometry={geometry}
                    width={paneWidth}
                    height={size.height}
                    cable={displayCable}
                    device={device}
                    hovered={hovered}
                  />
                )}
                <svg
                  className="bio2-labels"
                  width={bioLabelWidth}
                  height={size.height}
                  aria-label={c("设备行", "Device rows")}
                >
                  {geometry.rows.map((row) => (
                    <g
                      key={row.device_id}
                      role="button"
                      tabIndex={0}
                      aria-pressed={row.device_id === device}
                      aria-label={`${row.label} · ${row.incident_count} ${c("条线缆", "cables")}`}
                      transform={`translate(0 ${geometry.y(row.row)})`}
                      onClick={(event) =>
                        choose(
                          undefined,
                          row.device_id,
                          undefined,
                          event.currentTarget,
                        )
                      }
                      onKeyDown={(event) => {
                        if (event.key !== "Enter" && event.key !== " ") return;
                        event.preventDefault();
                        choose(
                          undefined,
                          row.device_id,
                          undefined,
                          event.currentTarget,
                        );
                      }}
                    >
                      <title>
                        {[
                          row.label,
                          row.rack_label,
                          row.rack_access === "declared_tor"
                            ? "ToR"
                            : row.rack_access
                              ? c("同柜接入", "Rack-local access")
                              : undefined,
                        ]
                          .filter(Boolean)
                          .join(" · ")}
                      </title>
                      <rect
                        x="4"
                        y={-geometry.rowPitch / 2 + 1}
                        width={bioLabelWidth - 8}
                        height={geometry.rowPitch - 2}
                        rx="3"
                      />
                      <text x="12" dy=".34em" className="bio2-row-number">
                        {row.row + 1}
                      </text>
                      <svg
                        x="46"
                        y="-9"
                        width={bioLabelWidth - (row.rack_access ? 88 : 58)}
                        height="18"
                        overflow="hidden"
                      >
                        <text x="0" y="13">
                          {row.label}
                        </text>
                      </svg>
                      {row.rack_access && (
                        <text
                          x={bioLabelWidth - 13}
                          dy=".34em"
                          textAnchor="end"
                          className="bio2-access-tag"
                        >
                          {row.rack_access === "declared_tor"
                            ? "ToR"
                            : c("同柜", "Local")}
                        </text>
                      )}
                    </g>
                  ))}
                </svg>
                <svg
                  className="bio2-annotations"
                  width={paneWidth}
                  height={size.height}
                  aria-hidden="true"
                >
                  {geometry.columns
                    .filter((edge) => edge.status === "incomplete")
                    .map((edge) => (
                      <text
                        key={edge.cable_id}
                        x={geometry.x(edge.column) + 2}
                        y={
                          geometry.y(edge.first_row) + geometry.rowPitch / 2 + 4
                        }
                      >
                        ?
                      </text>
                    ))}
                  {geometry.columns
                    .filter((edge) => edge.cable_id === displayCable)
                    .flatMap((edge) =>
                      (edge.first_row === edge.last_row
                        ? [edge.first_row]
                        : [edge.first_row, edge.last_row]
                      ).map((row) => (
                        <circle
                          key={row}
                          cx={geometry.x(edge.column)}
                          cy={geometry.y(row)}
                          r="7"
                        />
                      )),
                    )}
                </svg>
                {layout.data && graph.column_count === 0 && (
                  <p className="bio2-empty">
                    {c(
                      "当前范围没有可绘制的线缆。",
                      "No drawable cables in the selected scope.",
                    )}
                  </p>
                )}
              </div>
            </div>
          </div>
        </div>
        {detailVisible && (
          <BioFabricInspector
            collection={collection}
            source={source}
            set={set}
            graph={graph}
            graphPending={layout.isPlaceholderData}
            cable={displayCable}
            device={device}
            waitForCable={lens !== "all" && !exception}
            exception={exception}
            onLocate={(cable, owner) => choose(undefined, owner, cable)}
            onClose={closeDetail}
          />
        )}
      </div>
      <footer className="bio2-footer">
        <div className="bio2-legend">
          <span>
            <i className="row" />
            {c("设备行", "Device row")}
          </span>
          <span>
            <i className="end" />
            {c("端接点", "Termination")}
          </span>
          <BioNetworkLegend counts={graph.network_counts} />
          {graph.exception_count > 0 && (
            <Button
              size="sm"
              variant="outline"
              aria-expanded={exceptionCursors != null}
              onClick={() =>
                setExceptionCursors((cursors) =>
                  cursors == null ? [] : undefined,
                )
              }
            >
              {c("异常记录", "Exceptions")} · {graph.exception_count}
            </Button>
          )}
        </div>
        {graph.column_count > 0 && (
          <BioOverview
            graph={graph}
            worldWidth={worldWidth}
            worldHeight={worldHeight}
            size={{ width: paneWidth, height: size.height }}
            scroll={scroll}
            canvas={canvas.current}
          />
        )}
      </footer>
      {exceptionCursors != null && (
        <div className="bio2-exceptions">
          {layout.isPlaceholderData ? (
            <p role="status">{c("正在读取异常记录", "Loading exceptions")}</p>
          ) : (
            graph.exceptions?.map((item) => (
              <Button
                key={item.cable_id ?? item.connection_id}
                size="sm"
                variant="outline"
                onClick={(event) => {
                  captureFocus(event.currentTarget);
                  setException({
                    cable: item.cable_id,
                    connection: item.connection_id,
                  });
                  set({
                    bio_column: null,
                    bio_node: null,
                    bio_member_cursor: null,
                  });
                }}
              >
                {item.reason === "missing_cable"
                  ? c("未绑定线缆", "Cable unbound")
                  : item.reason === "missing_endpoint"
                    ? c("端点不完整", "Incomplete endpoint")
                    : c("同一线缆有多个候选端接", "Ambiguous terminations")}
                <code>
                  {(item.cable_id ?? item.connection_id)?.slice(0, 8)}
                </code>
                <span>{item.connection_count}</span>
              </Button>
            ))
          )}
          {(exceptionCursors.length > 0 || graph.exception_next_cursor) && (
            <div className="flex items-center gap-2">
              <Button
                size="sm"
                variant="ghost"
                disabled={
                  exceptionCursors.length === 0 || layout.isPlaceholderData
                }
                onClick={() =>
                  setExceptionCursors(exceptionCursors.slice(0, -1))
                }
              >
                <ArrowLeft />
                {c("上一页", "Previous")}
              </Button>
              <Button
                size="sm"
                variant="ghost"
                disabled={
                  !graph.exception_next_cursor || layout.isPlaceholderData
                }
                onClick={() =>
                  graph.exception_next_cursor &&
                  setExceptionCursors([
                    ...exceptionCursors,
                    graph.exception_next_cursor,
                  ])
                }
              >
                {c("下一页", "Next")}
                <ArrowRight />
              </Button>
            </div>
          )}
        </div>
      )}
    </section>
  );
}

function BioOverview({
  graph,
  worldWidth,
  worldHeight,
  size,
  scroll,
  canvas,
}: {
  graph: BioWindow;
  worldWidth: number;
  worldHeight: number;
  size: { width: number; height: number };
  scroll: { left: number; top: number };
  canvas: HTMLDivElement | null;
}) {
  const c = useEngineeringCopy();
  const width = 216,
    height = 44;
  const w = Math.min(width, (size.width / worldWidth) * width);
  const h = Math.min(height, (size.height / worldHeight) * height);
  const x = (column: number) => (column / graph.column_count) * width;
  const y = (row: number) => (row / graph.row_count) * height;
  function move(event: PointerEvent<SVGSVGElement>) {
    const bounds = event.currentTarget.getBoundingClientRect();
    canvas?.scrollTo({
      left:
        ((event.clientX - bounds.left) / bounds.width) * worldWidth -
        size.width / 2,
      top:
        ((event.clientY - bounds.top) / bounds.height) * worldHeight -
        size.height / 2,
      behavior: "instant",
    });
  }
  return (
    <svg
      className="bio2-overview"
      viewBox={`0 0 ${width} ${height}`}
      role="group"
      tabIndex={0}
      aria-label={c(
        "全图导航，使用方向键移动视口",
        "Overview, use arrow keys to move viewport",
      )}
      onPointerDown={(event) => {
        event.currentTarget.setPointerCapture(event.pointerId);
        move(event);
      }}
      onPointerMove={(event) => {
        if (event.currentTarget.hasPointerCapture(event.pointerId)) move(event);
      }}
      onKeyDown={(event) => {
        const offsets: Record<string, [number, number]> = {
          ArrowUp: [0, -1],
          ArrowDown: [0, 1],
          ArrowLeft: [-1, 0],
          ArrowRight: [1, 0],
        };
        const offset = offsets[event.key];
        if (!offset) return;
        event.preventDefault();
        canvas?.scrollBy(
          (offset[0] * size.width) / 2,
          (offset[1] * size.height) / 2,
        );
      }}
    >
      {graph.overview.map((part) => (
        <rect
          key={part.first_column}
          x={x(part.first_column)}
          y={y(part.first_row)}
          width={Math.max(
            1,
            x(part.last_column + 1) - x(part.first_column) - 1,
          )}
          height={Math.max(1, y(part.last_row + 1) - y(part.first_row))}
        />
      ))}
      <rect
        className="viewport"
        x={Math.min(width - w, (scroll.left / worldWidth) * width)}
        y={Math.min(height - h, (scroll.top / worldHeight) * height)}
        width={w}
        height={h}
      />
    </svg>
  );
}
