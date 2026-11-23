import { type RefObject } from "react";
import {
  assemblySections,
  type assemblyGeometry,
  assemblyPosition,
  assemblyProjectionWidth,
  assemblyPortPreview,
  assemblyConnectionSides,
  sourceAssemblyStart,
  type RackNode,
} from "./rack-scale";
import type { S } from "./query";
export function NVL72Scene({
  root,
  members,
  rackPositions,
  selected,
  geometry: geo,
  templateRackId,
  mode,
  zoom,
  ports,
  selectedPort,
  portTotal,
  connection,
  svgRef,
  onSelect,
  onPort,
  onEndpoint,
  zh,
}: {
  root: RackNode;
  members: RackNode[];
  rackPositions: RackNode[];
  selected: string;
  geometry: ReturnType<typeof assemblyGeometry>;
  templateRackId?: string;
  mode: string;
  zoom: number;
  ports: S["CmdbPort"][];
  selectedPort?: string | null;
  portTotal?: number;
  connection?: S["TopologyConnectionMember"];
  svgRef: RefObject<SVGSVGElement | null>;
  onSelect: (id: string, rear?: boolean) => void;
  onPort: (port: S["CmdbPort"]) => void;
  onEndpoint: (
    asset: string,
    port: string | undefined,
    rack: string | null | undefined,
  ) => void;
  zh: boolean;
}) {
  const w = (a: string, b: string) => (zh ? a : b);
  const candidates = [...members, ...rackPositions];
  const rackPositionIds = new Set(rackPositions.map((n) => n.asset.asset_id));
  const dual = mode === "dual",
    back = mode === "rear",
    space = mode === "spatial",
    section = mode === "section";
  const labels: Record<string, [string, string]> = {
    compute_tray: ["计算托盘", "COMPUTE TRAYS"],
    switch_tray: ["NVLink 交换托盘", "NVLINK TRAYS"],
    power_shelf: ["电源架", "POWER SHELVES"],
    switch: ["管理交换机", "MANAGEMENT"],
    rack_switch: ["交换机", "SWITCHES"],
    other: ["其他成员", "OTHER MEMBERS"],
  };
  const heightU = geo.heightU;
  const scaled = !!heightU;
  const placements = new Map(
    candidates.map((node) => {
      const known = assemblyPosition(
        node,
        undefined,
        geo.plannedScale,
        root,
        templateRackId,
      );
      const position =
        heightU && known && known.u_start + known.u_height <= heightU + 1
          ? known
          : null;
      const start = geo.plannedScale ? sourceAssemblyStart(node) : undefined;
      // 只有起始 U 位的设备用一行展示，实际占高由详情继续标为未知。
      const markerU =
        !known &&
        heightU &&
        start != null &&
        start <= heightU &&
        !node.placement &&
        node.asset.source_details?.u_height == null
          ? start
          : undefined;
      return [node.asset.asset_id, { position, markerU }] as const;
    }),
  );
  const drawable = [
    ...members,
    ...rackPositions.filter((n) => {
      const position = placements.get(n.asset.asset_id);
      return position?.position || position?.markerU != null;
    }),
  ];
  const sections = assemblySections(drawable);
  const unpositioned = scaled
    ? members.filter((n) => {
        const placement = placements.get(n.asset.asset_id);
        return !placement?.position && placement?.markerU == null;
      })
    : [];
  const top = 158;
  const unitHeight = heightU ? Math.max(960 / heightU, 20) : 0;
  const positioned = heightU
    ? drawable
        .flatMap((node) => {
          const { position, markerU } = placements.get(node.asset.asset_id)!;
          const startU = position?.u_start ?? markerU;
          if (startU == null) return [];
          const end = heightU - startU + 1;
          return [
            {
              id: node.asset.asset_id,
              kind:
                node.asset.asset_type === "switch" &&
                rackPositionIds.has(node.asset.asset_id)
                  ? "rack_switch"
                  : node.asset.asset_type,
              start: end - (position?.u_height ?? 1),
              end,
            },
          ];
        })
        .sort((a, b) => a.start - b.start || a.id.localeCompare(b.id))
    : [];
  const runs: ((typeof positioned)[number] & { count: number })[] = [];
  for (const item of positioned) {
    const previous = runs.at(-1);
    if (previous?.kind === item.kind && item.start <= previous.end) {
      previous.end = Math.max(previous.end, item.end);
      previous.count++;
    } else {
      runs.push({ ...item, count: 1 });
    }
  }
  const bands = runs
    .map(({ id, kind, start, count }) => {
      let boundary = Math.floor(start);
      // 标题必须在 U 位分界处，不能切开已有的跨 U 设备。
      while (
        boundary > 0 &&
        positioned.some((item) => item.start < boundary && item.end > boundary)
      ) {
        boundary--;
      }
      return { id, kind, boundary, count };
    })
    .sort((a, b) => a.boundary - b.boundary);
  const yAt = (offset: number) =>
    top +
    (offset + bands.filter((band) => band.boundary <= offset).length) *
      unitHeight;
  const physicalHeight = heightU
    ? heightU * unitHeight
    : Math.max(960, drawable.length * 23 + sections.length * 32 + 45);
  const frameH = physicalHeight + bands.length * unitHeight;
  const frameW = assemblyProjectionWidth(geo, physicalHeight, section);
  const left = dual ? 48 : 105;
  const right = dual ? left + frameW + 130 : left;
  const svgW = dual ? frameW * 2 + 460 : Math.max(720, left + frameW + 320);
  const svgH =
    frameH + 245 + (unpositioned.length ? unpositioned.length * 23 + 70 : 0);
  const rows = sections.flatMap((s, groupIndex) => {
    const groupY =
      top +
      50 +
      sections
        .slice(0, groupIndex)
        .reduce((n, g) => n + g.members.length * 23 + 30, 0);
    return s.members.map((n, i) => {
      const { position, markerU } = placements.get(n.asset.asset_id)!;
      const y =
        position && heightU
          ? yAt(heightU - position.u_start - position.u_height + 1)
          : markerU != null && heightU
            ? yAt(heightU - markerU)
            : scaled
              ? top + frameH + 110 + unpositioned.indexOf(n) * 23
              : groupY + i * 23;
      const h = position
        ? position.u_height * unitHeight
        : markerU != null
          ? unitHeight
          : 21;
      return { n, y, h, kind: s.kind, position, markerU };
    });
  });
  const rowY = (id: string) => rows.find((r) => r.n.asset.asset_id === id)?.y;
  const selectedRow = rows.find((r) => r.n.asset.asset_id === selected);
  const memberClass = (n: RackNode, kind: string) =>
    `nvl-member ${kind} ${n.asset.asset_id === selected ? "selected" : ""} ${connection && [connection.asset_a?.asset_id, connection.asset_b?.asset_id].includes(n.asset.asset_id) ? "connected" : ""}`;
  const open = (n: RackNode, rear: boolean) => ({
    role: "button" as const,
    tabIndex: 0,
    "aria-label": n.asset.display_name,
    "aria-pressed": n.asset.asset_id === selected,
    "data-rack-asset": n.asset.asset_id,
    onClick: () => onSelect(n.asset.asset_id, rear),
    onKeyDown: (e: React.KeyboardEvent) => {
      if (e.key === "Enter" || e.key === " ") {
        e.preventDefault();
        onSelect(n.asset.asset_id, rear);
      }
    },
  });
  const draw = (x: number, rear: boolean) => (
    <g key={rear ? "rear" : "front"}>
      {space && (
        <>
          <path
            d={`M${x},${top} l68,-38 h${frameW} l-68,38Z`}
            className="nvl-roof"
          />
          <path
            d={`M${x + frameW},${top} l68,-38 v${frameH} l-68,38Z`}
            className="nvl-side"
          />
        </>
      )}
      <text
        x={x + frameW / 2}
        y={top - 58}
        textAnchor="middle"
        className="nvl-view-label"
      >
        {section
          ? w("安装剖面", "SECTION")
          : rear
            ? w("背面 · 端接索引", "REAR · CONNECTION INDEX")
            : w("正面 · 系统组成", "FRONT · ASSEMBLY")}
      </text>
      <rect
        x={x - 12}
        y={top - 22}
        width={frameW + 24}
        height={frameH + 48}
        rx="7"
        className="nvl-frame"
      />
      <rect
        x={x}
        y={top}
        width={frameW}
        height={frameH}
        rx="3"
        className="nvl-interior"
      />
      <text x={x + 8} y={top - 8} className="nvl-frame-label">
        {root.model?.specification.infrastructure?.compute_platform?.toUpperCase()}{" "}
        NVL72
      </text>
      <circle cx={x + frameW - 8} cy={top - 13} r="3" className="nvl-marker" />
      {scaled &&
        Array.from({ length: Math.floor(geo.heightU ?? 0) }, (_, i) => (
          <g key={i}>
            <line
              x1={x}
              x2={x + frameW}
              y1={yAt(i) + unitHeight}
              y2={yAt(i) + unitHeight}
              className="nvl-grid"
            />
            <text
              x={x - 20}
              y={yAt(i) + unitHeight * 0.7}
              textAnchor="end"
              className="nvl-unit"
              data-nvl-unit={geo.heightU! - i}
            >
              U{geo.heightU! - i}
            </text>
          </g>
        ))}
      {sections.map((s) => {
        const first = rows.find((r) => r.kind === s.kind);
        return !first || scaled ? null : (
          <g key={s.kind} className={`nvl-section ${s.kind}`}>
            <rect
              x={x + 3}
              y={first.y - 25}
              width={frameW - 6}
              height="20"
              rx="3"
              className="nvl-section-band"
            />
            <text x={x + 8} y={first.y - 10} className="nvl-group-label">
              {labels[s.kind] ? w(...labels[s.kind]) : s.kind}
            </text>
            <text
              x={x + frameW - 8}
              y={first.y - 10}
              textAnchor="end"
              className="nvl-group-label"
            >
              {s.members.length}
            </text>
          </g>
        );
      })}
      {unpositioned.length > 0 && (
        <text x={x} y={top + frameH + 95} className="nvl-group-label">
          {w(
            "未定位成员 · 组成示意",
            "Unpositioned members · assembly schematic",
          )}
        </text>
      )}
      {rows.map(({ n, y, h, kind, position, markerU }) => {
        const sourcePosition =
          geo.plannedScale &&
          !n.placement &&
          (position != null || markerU != null);
        const modelHeight =
          sourcePosition && position && n.asset.source_details?.u_height == null
            ? position.u_height
            : undefined;
        const knownStart =
          position?.u_start ??
          (geo.plannedScale ? sourceAssemblyStart(n) : undefined);
        const depth = n.model?.specification.depth_mm;
        const ww =
          section && depth && geo.depth
            ? Math.min(frameW, (frameW * depth) / geo.depth)
            : frameW;
        return (
          <g
            key={n.asset.asset_id}
            {...open(n, rear)}
            className={memberClass(n, kind)}
            data-planned-u-marker={markerU}
            data-position-source={sourcePosition ? "reviewed" : undefined}
            data-model-u-height={modelHeight}
          >
            <title>
              {n.asset.display_name}
              {knownStart ? ` · U${knownStart}` : ""}
              {sourcePosition ? ` · ${w("原表规划", "Source planning")}` : ""}
              {modelHeight != null
                ? ` · ${modelHeight}U ${w("型号预期", "model expected")}`
                : ""}
              {markerU != null
                ? ` · ${w("占高未确认", "Height unconfirmed")}`
                : ""}
            </title>
            <rect
              x={x + 4}
              y={y}
              width={ww - 8}
              height={Math.max(14, h - 2)}
              rx="2"
              strokeDasharray={sourcePosition ? "3 2" : undefined}
              className={section && !depth ? "nvl-tray uncertain" : "nvl-tray"}
            />
            <rect
              x={x + 5}
              y={y + 2}
              width="3"
              height={Math.max(10, h - 6)}
              className="nvl-handle"
            />
            <text x={x + 15} y={y + h / 2 + 4} className="nvl-tray-label">
              {n.asset.display_name.split("/").at(-1)?.slice(0, 27)}
              {knownStart ? ` · U${knownStart}` : ""}
            </text>
            {rear ? (
              <>
                <line
                  x1={x + ww - 40}
                  x2={x + ww - 16}
                  y1={y + h / 2}
                  y2={y + h / 2}
                  className="nvl-port-index"
                />
                <text
                  x={x + ww - 46}
                  y={y + h / 2 + 4}
                  textAnchor="end"
                  className="nvl-count"
                >
                  {n.port_count ?? 0}
                </text>
              </>
            ) : (
              <g className="nvl-vents">
                {Array.from({ length: 4 }, (_, v) => (
                  <line
                    key={v}
                    x1={x + ww - 28 + v * 4}
                    x2={x + ww - 28 + v * 4}
                    y1={y + 5}
                    y2={y + h - 6}
                  />
                ))}
              </g>
            )}
          </g>
        );
      })}
      {bands.map(({ id, kind, boundary, count }, index) => {
        const y = top + (boundary + index) * unitHeight;
        return (
          <g
            key={id}
            className={`nvl-section ${kind}`}
            data-assembly-category={kind}
            data-assembly-boundary={boundary}
          >
            <rect
              x={x + 3}
              y={y + 1}
              width={frameW - 6}
              height={unitHeight - 2}
              rx="3"
              className="nvl-section-band"
            />
            <text
              x={x + 12}
              y={y + unitHeight / 2 + 4}
              className="nvl-group-label"
            >
              {labels[kind] ? w(...labels[kind]) : kind}
            </text>
            <text
              x={x + frameW - 12}
              y={y + unitHeight / 2 + 4}
              textAnchor="end"
              className="nvl-group-label"
            >
              {count}
            </text>
          </g>
        );
      })}
      {drawable.length === 0 && (
        <text
          x={x + frameW / 2}
          y={top + frameH / 2}
          textAnchor="middle"
          className="nvl-group-label"
        >
          {w("尚无登记成员", "No registered members")}
        </text>
      )}
      {section && !geo.depth && (
        <text
          x={x + frameW / 2}
          y={top + frameH - 15}
          textAnchor="middle"
          className="nvl-group-label"
        >
          {w("深度未提供 · 开放边界", "Depth unknown · open boundary")}
        </text>
      )}
      <path
        d={`M${x - 7},${top + frameH + 29} v12 h${frameW + 14} v-12`}
        className="nvl-dimension"
      />
      <text
        x={x + frameW / 2}
        y={top + frameH + 60}
        textAnchor="middle"
        className="nvl-dimension-label"
      >
        {section
          ? geo.depth
            ? `${geo.depth} mm ${w("柜深", "depth")}`
            : w("剖面示意", "Schematic section")
          : geo.width
            ? `${geo.width} mm ${w("柜宽", "width")}`
            : w("柜体外形未标定", "Enclosure dimensions uncalibrated")}
      </text>
    </g>
  );
  const sides = connection
    ? assemblyConnectionSides(
        connection,
        selected,
        new Set(drawable.map((n) => n.asset.asset_id)),
      )
    : null;
  const { local, other, remotePort, remoteLocation } = sides ?? {};
  const peerY = other ? rowY(other.asset_id) : undefined;
  const preview = assemblyPortPreview(ports, selectedPort);
  const remoteY = Math.min(
    svgH - 70,
    (local ? (rowY(local.asset_id) ?? top) : top) + 240,
  );
  return (
    <svg
      ref={svgRef}
      className="nvl-canvas"
      style={{
        width: Math.max(dual ? 900 : 600, svgW) * zoom,
        height: svgH * zoom,
      }}
      viewBox={`0 0 ${svgW} ${svgH}`}
      role="img"
      aria-label={w("NVL72 整柜系统图", "NVL72 rack-scale assembly")}
      data-testid="nvl72-canvas"
    >
      <title>
        {root.asset.display_name} ·{" "}
        {geo.partialScale
          ? w(
              "已知规划 U 位 · 柜高待确认",
              "Recorded planned U positions · cabinet height unconfirmed",
            )
          : geo.sourceScale
            ? w(
                "源资料规划刻度 · 非实装占用",
                "Source planning scale · not installed occupancy",
              )
            : scaled
              ? w("登记落位", "Registered placement")
              : w(
                  "装配结构示意，非内部安装位置",
                  "Assembly schematic; internal installation positions not asserted",
                )}
      </title>
      <text x="28" y="36" className="nvl-scene-title">
        {root.asset.display_name}
      </text>
      <text x="28" y="61" className="nvl-scene-note">
        {geo.partialScale
          ? w(
              "已知规划 U 位 · 柜高待确认",
              "Recorded planned U positions · cabinet height unconfirmed",
            )
          : geo.sourceScale
            ? w(
                "源资料规划 U 轴 · 安装面与柜体外形未确认",
                "Source planned U axis · mounting face and enclosure dimensions unconfirmed",
              )
            : scaled
              ? w("固定版本登记落位", "Captured revision placements")
              : w(
                  "按成员类型排列 · 非 U 位坐标",
                  "Grouped by member type · not U coordinates",
                )}
        {geo.height ? ` · ${geo.height} mm ${w("柜高", "height")}` : ""}
      </text>
      {geo.plannedScale &&
        rows.some(
          (row) => !row.n.placement && (row.position || row.markerU != null),
        ) && (
          <text x="28" y="82" className="nvl-scene-note">
            {w(
              "虚线为规划落位，型号占高在设备详情中标注",
              "Dashed devices are planned placements. Model heights are labeled in device details.",
            )}
          </text>
        )}
      {draw(left, back)}
      {dual && draw(right, true)}
      {(back || dual) && selectedRow && (
        <g>
          {preview.map((port, i) => {
            const x = dual ? right + frameW + 24 : left + frameW + 45,
              y = selectedRow.y + 30 + i * 33;
            return (
              <g
                key={port.port_id}
                role="button"
                tabIndex={0}
                aria-label={port.name}
                className={`nvl-endpoint ${port.port_id === selectedPort ? "selected" : ""}`}
                aria-pressed={port.port_id === selectedPort}
                onClick={() => onPort(port)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" || e.key === " ") {
                    e.preventDefault();
                    onPort(port);
                  }
                }}
              >
                <path
                  d={`M${(dual ? right : left) + frameW - 8},${selectedRow.y + 10} H${x - 12} V${y} H${x}`}
                  className="nvl-guide"
                />
                <rect
                  x={x}
                  y={y - 12}
                  width="145"
                  height="26"
                  rx="4"
                  className="nvl-endpoint-box"
                />
                <text x={x + 8} y={y + 5} className="nvl-endpoint-label">
                  {port.name.slice(0, 21)}
                </text>
              </g>
            );
          })}
          {(portTotal ?? ports.length) > preview.length && (
            <text
              x={(dual ? right : left) + frameW + 45}
              y={selectedRow.y + 30 + 4 * 33}
              className="nvl-scene-note"
            >
              +{(portTotal ?? ports.length) - preview.length}{" "}
              {w("端口见详情", "ports in details")}
            </text>
          )}
        </g>
      )}
      {connection && local && other && (
        <g
          className="nvl-endpoint"
          role="button"
          tabIndex={0}
          aria-label={other.display_name}
          onClick={() =>
            onEndpoint(
              other.asset_id,
              remotePort?.port_id,
              remoteLocation?.rack_id,
            )
          }
          onKeyDown={(e) => {
            if (e.key === "Enter" || e.key === " ") {
              e.preventDefault();
              onEndpoint(
                other.asset_id,
                remotePort?.port_id,
                remoteLocation?.rack_id,
              );
            }
          }}
        >
          <path
            d={
              peerY != null
                ? `M${(dual ? right : left) + frameW},${(rowY(local.asset_id) ?? top) + 10} H${svgW - 30} V${peerY + 10} H${(dual ? right : left) + frameW}`
                : `M${(dual ? right : left) + frameW},${(rowY(local.asset_id) ?? top) + 10} H${svgW - 30} V${remoteY + 20} H${svgW - 270}`
            }
            className="nvl-cable"
          />
          {peerY == null && (
            <>
              <rect
                x={svgW - 270}
                y={remoteY}
                width="240"
                height="44"
                rx="5"
                className="nvl-endpoint-box"
              />
              <text
                x={svgW - 258}
                y={remoteY + 18}
                className="nvl-endpoint-label"
              >
                {other.display_name.slice(0, 29)}
              </text>
              <text x={svgW - 258} y={remoteY + 35} className="nvl-scene-note">
                {remotePort?.name ?? w("远端端口未知", "Remote port unknown")}
              </text>
            </>
          )}
        </g>
      )}
    </svg>
  );
}
