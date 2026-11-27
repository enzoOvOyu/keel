import type { ReactNode } from "react";
import { useEffect, useMemo, useRef, useState } from "react";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import {
  Download,
  Bookmark,
  RotateCcw,
  X,
  ArrowUpRight,
  Network,
} from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { Heading, Choice, Empty, type SetView } from "./shared";
import { QueryState, Pager, Members } from "./QueryShared";
import {
  useConnections,
  useTopologyMatrix,
  type S,
  type MemberQuery,
} from "./query";
import { scopedTopologyQuery } from "./query-scope";
import {
  EngineeringSearch,
  EngineeringDevicePicker,
  useEngineeringCopy,
  endpointLabel,
  type QuerySource,
} from "./CablingTraceShared";
import "./cabling-trace.css";
import { NVL72CablingReview } from "./NVL72CablingReview";
import { BioFabric } from "./BioFabric";
import {
  matrixAxes,
  MatrixDimensions,
  MatrixPlaneSummary,
} from "./CablingMatrixDimensions";
const modes = ["matrix", "bio", "panel", "inventory"] as const;
const clearCollection = {
  member: null,
  member_root: null,
  row: null,
  col: null,
  member_cursor: null,
  row_cursor: null,
  column_cursor: null,
  selected: null,
  connection: null,
  cable: null,
  bio_column: null,
  bio_member_cursor: null,
};
export function QueryCabling({
  source,
  set,
  networkControl,
}: {
  source: QuerySource;
  set: SetView;
  networkControl?: ReactNode;
}) {
  const c = useEngineeringCopy(),
    p = source.params;
  const mode = modes.find((m) => m === p.get("mode")) ?? "matrix";
  const axes = matrixAxes.find((a) => a === p.get("axes")) ?? "server_switch";
  const unit = p.get("matrix_su") || undefined;
  const plane = (["A", "B", "compute"] as const).find(
    (item) => item === p.get("matrix_plane"),
  );
  const dimensionScope = {
    compute_unit_id: unit,
    plane,
    rail: p.get("matrix_rail") || undefined,
  };
  const paths = axes === "gpu_path" || axes === "fault_gpu";
  const needsPathScope = paths && !unit && !source.source.root_id;
  const order =
    (["position", "name", "connections"] as const).find(
      (a) => a === p.get("sort"),
    ) ?? "connections";
  const member = p.get("member") || undefined;
  const matrix = useTopologyMatrix(
    source,
    {
      axes,
      ...dimensionScope,
      order_by: order,
      row_cursor: p.get("row_cursor") || undefined,
      column_cursor: p.get("column_cursor") || undefined,
      row_limit: 24,
      column_limit: 12,
      q: p.get("q") || undefined,
    },
    mode === "matrix" && !needsPathScope,
  );
  const incomplete = useConnections(
    source,
    {
      ...dimensionScope,
      member_query_ref: paths ? matrix.data?.scope_member_query_ref : undefined,
      status: "incomplete",
      detail: "summary",
      limit: 3,
      q: p.get("q") || undefined,
    },
    mode === "matrix" &&
      !!(matrix.data?.incomplete_count ?? matrix.data?.coverage.excluded),
  );
  const incompleteCount =
    matrix.data?.incomplete_count ??
    (matrix.data?.coverage.excluded === 0
      ? 0
      : incomplete.data?.coverage.total);
  const status = p.get("status");
  // A member reference already represents the exact selected engineering set.
  const scopeRef = matrix.data?.scope_member_query_ref;
  const collection: Partial<MemberQuery> = {
    ...dimensionScope,
    root_id: member
      ? (p.get("member_root") ?? source.source.root_id)
      : source.source.root_id,
    member_query_ref: member ?? (mode === "matrix" ? scopeRef : undefined),
    q: p.get("q") || undefined,
    asset_id: member ? undefined : p.get("owner") || undefined,
    port_id: member ? undefined : p.get("port") || undefined,
    connection_id: member ? undefined : p.get("connection") || undefined,
    cable_id: member ? undefined : p.get("cable") || undefined,
    status: status === "complete" || status === "incomplete" ? status : "all",
  };
  const bioScoped = !!(
    member ||
    unit ||
    plane ||
    dimensionScope.rail ||
    p.get("owner") ||
    p.get("port") ||
    p.get("connection") ||
    p.get("cable") ||
    source.source.root_id
  );
  const records = useConnections(
    source,
    {
      ...collection,
      view: mode === "bio" ? "cables" : "connections",
      cursor: p.get("member_cursor") || undefined,
      limit: mode === "bio" ? 24 : 25,
    },
    (mode === "bio" && bioScoped) ||
      mode === "inventory" ||
      (mode === "matrix" && !!member) ||
      (mode === "panel" && (!!member || (!!p.get("owner") && !!p.get("port")))),
  );
  const portInventory = useConnections(
    source,
    {
      view: "ports",
      asset_id: p.get("owner") || undefined,
      limit: 48,
      cursor: p.get("port_cursor") || undefined,
    },
    mode === "panel" && !!p.get("owner"),
  );
  const rows = matrix.data?.rows?.items ?? [],
    columns = matrix.data?.columns?.items ?? [];
  const cellsByPair = useMemo(() => {
    const result = new Map<string, S["TopologyMatrixCell"][]>();
    for (const cell of matrix.data?.cells ?? []) {
      const key = `${cell.row_id}:${cell.column_id}`;
      result.set(key, [...(result.get(key) ?? []), cell]);
    }
    return result;
  }, [matrix.data?.cells]);
  const savedKey = `keel:cabling-view:${source.source.project_id}`;
  const [notice, setNotice] = useState("");
  const savedFields = [
    "mode",
    "axes",
    "sort",
    "matrix_su",
    "matrix_plane",
    "matrix_rail",
    "q",
    "root",
    "network",
    "status",
    "owner",
    "port",
  ];
  const save = () => {
    localStorage.setItem(
      savedKey,
      JSON.stringify(Object.fromEntries(savedFields.map((k) => [k, p.get(k)]))),
    );
    setNotice(c("视图已保存", "View saved"));
  };
  const restore = () => {
    const raw = localStorage.getItem(savedKey);
    if (!raw) {
      setNotice(c("尚无保存视图", "No saved view"));
      return;
    }
    try {
      const saved = JSON.parse(raw);
      set({
        ...clearCollection,
        port_cursor: null,
        ...Object.fromEntries(
          savedFields.map((k) => [
            k,
            typeof saved[k] === "string" ? saved[k] : null,
          ]),
        ),
      });
      setNotice("");
    } catch {
      setNotice(
        c("保存视图不可用，请重新保存", "Saved view unavailable; save again"),
      );
    }
  };
  const [exported, setExported] = useState<number | null>(null),
    [exportError, setExportError] = useState("");
  const exportRequest = useRef<AbortController | null>(null);
  const exportBinding = JSON.stringify([source.source, collection]);
  useEffect(
    () => () => {
      exportRequest.current?.abort();
    },
    [exportBinding],
  );
  const exportCSV = async () => {
    if (exportRequest.current) {
      exportRequest.current.abort();
      return;
    }
    const controller = new AbortController();
    exportRequest.current = controller;
    setExported(0);
    setExportError("");
    const fields = [
      "connection_id",
      "cable_id",
      "a_device",
      "a_port",
      "a_rack",
      "b_device",
      "b_port",
      "b_rack",
      "media",
      "length_m",
      "fact_state",
      "integrity",
      "revision",
    ];
    const csv = (v: unknown) => `"${String(v ?? "").replaceAll('"', '""')}"`;
    const lines = [fields.join(",")];
    try {
      let cursor: string | undefined,
        count = 0;
      do {
        const data = unwrap(
          await api.GET("/topology/connections", {
            params: {
              query: {
                ...scopedTopologyQuery(source.source, collection),
                cursor,
                limit: 200,
              },
            },
            signal: controller.signal,
          }),
        );
        for (const m of data.items)
          lines.push(
            [
              m.connection.connection_id,
              m.cable?.cable_id,
              m.asset_a?.display_name,
              m.endpoint_a?.name,
              m.location_a?.rack_name,
              m.asset_b?.display_name,
              m.endpoint_b?.name,
              m.location_b?.rack_name,
              m.cable?.media_type,
              m.cable?.length_mm == null ? null : m.cable.length_mm / 1000,
              m.connection.fact_state,
              m.integrity,
              data.context.cmdb_revision.revision_id,
            ]
              .map(csv)
              .join(","),
          );
        count += data.items.length;
        setExported(count);
        cursor = data.has_more ? (data.next_cursor ?? undefined) : undefined;
      } while (cursor);
      const url = URL.createObjectURL(
        new Blob(["\uFEFF", lines.join("\r\n")], {
          type: "text/csv;charset=utf-8",
        }),
      );
      const link = document.createElement("a");
      link.href = url;
      link.download = `cabling-${source.source.cmdb_revision_id.slice(0, 8)}.csv`;
      link.click();
      URL.revokeObjectURL(url);
    } catch (e) {
      if (!controller.signal.aborted)
        setExportError(e instanceof Error ? e.message : String(e));
    } finally {
      exportRequest.current = null;
      setExported(null);
    }
  };
  const bioDeviceControl = (
    <EngineeringDevicePicker
      source={source}
      selected={p.get("owner") ?? ""}
      onSelect={(owner) =>
        set({ ...clearCollection, owner, port: null, q: null })
      }
    />
  );
  const changeDimension: SetView = (patch) =>
    set({
      ...clearCollection,
      status: null,
      owner: null,
      port: null,
      ...patch,
    });
  const selectAxis = (item: S["TopologyAxisItem"]) => {
    if (item.kind === "su") {
      changeDimension({ matrix_su: item.id });
      return;
    }
    if (item.kind === "rack") {
      set({
        view: "racks",
        rack: item.id,
        mode: "spatial",
        selected: null,
        owner: null,
        port: null,
      });
    } else if (
      item.kind === "asset" ||
      item.kind === "port" ||
      item.owner_asset_id
    ) {
      set({
        selected:
          item.kind === "port" ? item.id : (item.owner_asset_id ?? item.id),
        selected_kind: item.kind === "port" ? "port" : "asset",
      });
    }
  };
  const actionableAxis = (item: S["TopologyAxisItem"]) =>
    ["su", "rack", "asset", "port"].includes(item.kind) ||
    !!item.owner_asset_id;
  const openMembers = (
    ref: string,
    row: string | null = null,
    col: string | null = null,
  ) => {
    const active = new URLSearchParams(window.location.search);
    const bindings = [
      "revision",
      "cmdb_revision",
      "stage",
      "network",
      "q",
      "root",
      "axes",
      "matrix_su",
      "matrix_plane",
      "matrix_rail",
    ];
    if (bindings.some((key) => active.get(key) !== p.get(key))) return;
    set({
      member: ref,
      member_root: source.source.root_id ?? null,
      member_cursor: null,
      row,
      col,
      selected: null,
      owner: null,
      port: null,
      connection: null,
      cable: null,
      status: null,
    });
  };
  const scopedInventory = (status: "complete" | "incomplete") =>
    set({
      ...clearCollection,
      mode: "inventory",
      owner: null,
      port: null,
      member: matrix.data?.scope_member_query_ref ?? null,
      member_root: source.source.root_id ?? null,
      status,
    });
  const axisExtra = (item: S["TopologyAxisItem"]) => {
    if (item.registered_ports != null)
      return c(
        `${item.connected_ports ?? 0} / ${item.registered_ports} 个登记端口已接`,
        `${item.connected_ports ?? 0} / ${item.registered_ports} registered ports connected`,
      );
    if (item.kind === "fault_domain")
      return c(
        `${item.counterpart_count ?? 0} 个 GPU 路径经过`,
        `${item.counterpart_count ?? 0} GPU paths pass through`,
      );
    if (item.availability === "incomplete_endpoint")
      return c("存在缺端", "Incomplete endpoint");
    if (item.availability === "missing_uplink")
      return c(
        "当前 Leaf 未登记完整上联",
        "Leaf has no complete uplink recorded",
      );
    if (item.availability === "missing_peer_plane")
      return c("缺少另一平面接入记录", "Peer-plane access missing");
    return item.kind === "rack"
      ? c("机柜", "Rack")
      : (item.role ?? item.location?.rack_name);
  };
  const axisLabel = (item: S["TopologyAxisItem"]) => (
    <>
      <span
        className="max-w-full truncate text-xs font-medium"
        title={item.label}
      >
        {item.kind === "port" && item.owner_name
          ? `${item.owner_name} / ${item.label}`
          : item.label}
      </span>
      {axisExtra(item) && (
        <span
          className={
            item.availability && item.availability !== "recorded"
              ? "text-[10px] text-destructive"
              : "text-[10px] text-muted-foreground"
          }
        >
          {axisExtra(item)}
          {item.kind === "asset" && item.location?.u_start != null
            ? ` · U${item.location.u_start}`
            : ""}
        </span>
      )}
    </>
  );
  const axisHeading = (item: S["TopologyAxisItem"]) =>
    actionableAxis(item) ? (
      <Button
        variant="ghost"
        className="h-auto max-w-60 flex-col items-start gap-1 py-1.5 text-left"
        onClick={() => selectAxis(item)}
      >
        {axisLabel(item)}
      </Button>
    ) : (
      <span className="flex max-w-60 flex-col items-start gap-1 px-3 py-1.5 text-left">
        {axisLabel(item)}
      </span>
    );
  return (
    <div className="cabling-workspace space-y-3">
      {p.get("nvl_rack") && p.get("nvl_system_id") && (
        <NVL72CablingReview source={source} set={set} />
      )}
      <div className="flex flex-wrap items-center gap-2">
        {networkControl}
        <EngineeringSearch
          label={c("搜索设备、端口、线缆", "Search devices, ports, cables")}
          value={p.get("q") ?? ""}
          onChange={(q) =>
            set({
              ...clearCollection,
              q: q || null,
              owner: null,
              port: null,
              port_cursor: null,
            })
          }
        />
        <Choice
          label={c("记录范围", "Record scope")}
          value={p.get("status") ?? "all"}
          options={[
            { id: "all", label: c("全部端接", "All terminations") },
            { id: "complete", label: c("完整端接", "Complete terminations") },
            { id: "incomplete", label: c("缺端记录", "Incomplete endpoints") },
          ]}
          onChange={(status) =>
            set({
              ...clearCollection,
              status: status === "all" ? null : status,
              mode: status === "incomplete" ? "inventory" : mode,
            })
          }
        />
        <div className="ml-auto flex gap-2">
          <Button size="sm" variant="outline" onClick={save}>
            <Bookmark className="size-3.5" />
            {c("保存视图", "Save view")}
          </Button>
          <Button size="sm" variant="outline" onClick={restore}>
            <RotateCcw className="size-3.5" />
            {c("恢复视图", "Restore view")}
          </Button>
          <Button size="sm" variant="outline" onClick={exportCSV}>
            <Download className="size-3.5" />
            {exported === null
              ? c("导出范围", "Export scope")
              : `${c("取消导出", "Cancel export")} · ${exported}`}
          </Button>
        </div>
      </div>
      {notice && (
        <p role="status" className="text-xs text-muted-foreground">
          {notice}
        </p>
      )}
      {exportError && (
        <p role="alert" className="text-sm text-destructive">
          {exportError}
        </p>
      )}
      <div className="flex flex-wrap items-center justify-between gap-2 border-b">
        <div
          role="tablist"
          aria-label={c("布线视图", "Cabling view")}
          className="flex flex-wrap gap-3"
        >
          {modes.map((m, i) => (
            <Button
              key={m}
              role="tab"
              aria-selected={mode === m}
              className={`cabling-tab ${mode === m ? "active" : ""}`}
              variant="ghost"
              size="sm"
              onClick={() =>
                set({
                  mode: m,
                  member_cursor: null,
                  selected: null,
                  ...(mode === "matrix" &&
                  m !== "matrix" &&
                  m !== "panel" &&
                  !member &&
                  scopeRef
                    ? {
                        member: scopeRef,
                        member_root: source.source.root_id ?? null,
                      }
                    : {}),
                  ...(m === "matrix"
                    ? {
                        owner: null,
                        port: null,
                        connection: null,
                        cable: null,
                        status: null,
                        row_cursor: null,
                        column_cursor: null,
                      }
                    : {}),
                })
              }
            >
              {
                [
                  "Connection Matrix",
                  "BioFabric",
                  "Port Panel",
                  "Cable Inventory",
                ][i]
              }
            </Button>
          ))}
        </div>
        <span className="py-2 text-xs text-muted-foreground">
          {mode === "matrix" && matrix.data
            ? `${matrix.data.coverage.included} ${c("进入矩阵", "in matrix")} / ${matrix.data.coverage.total} ${c("范围端接", "scope records")}`
            : records.data
              ? `${records.data.coverage.total} ${c("条端接", "terminations")}`
              : ""}
        </span>
      </div>
      {mode === "matrix" && (
        <MatrixDimensions
          source={source}
          matrix={matrix.data}
          axes={axes}
          set={set}
          change={changeDimension}
        />
      )}
      {mode === "matrix" && needsPathScope && (
        <div className="flex flex-wrap items-center gap-3 rounded-lg border px-4 py-5 text-sm text-muted-foreground">
          <EngineeringDevicePicker
            source={source}
            selected=""
            onSelect={(root) => changeDimension({ root: root || null })}
          />
          <span>
            {c(
              "选择一个 SU 或打开设备范围，即可核查 GPU 路径与共同故障点。",
              "Select a compute unit or open a device scope to review GPU paths and shared failure points.",
            )}
          </span>
        </div>
      )}
      {mode === "matrix" && paths && source.source.root_id && (
        <Button
          type="button"
          size="sm"
          variant="outline"
          onClick={() => changeDimension({ root: null })}
        >
          <X className="size-3.5" />
          {c("清除设备范围", "Clear device scope")}
        </Button>
      )}
      {(member ||
        p.get("owner") ||
        p.get("port") ||
        p.get("connection") ||
        p.get("cable")) && (
        <div className="flex items-center gap-2 text-xs text-muted-foreground">
          <Badge variant="secondary">
            {member
              ? c("精确成员集合", "Exact member set")
              : p.get("connection")
                ? c("指定端接", "Selected termination")
                : p.get("port")
                  ? c("指定端口", "Selected port")
                  : c("指定设备", "Selected device")}
          </Badge>
          <Button
            variant="ghost"
            size="sm"
            onClick={() =>
              set({
                ...clearCollection,
                owner: null,
                port: null,
                port_cursor: null,
              })
            }
          >
            <X className="size-3" />
            {c("清除筛选", "Clear selection filter")}
          </Button>
        </div>
      )}
      {mode === "matrix" && (
        <>
          {!needsPathScope && <QueryState query={matrix} />}
          {matrix.data && (
            <section className="topo-surface overflow-hidden">
              <Heading
                title={c(
                  "Connection Matrix / 端点核对",
                  "Connection Matrix / endpoint review",
                )}
                action={
                  <div className="flex gap-2">
                    <Choice
                      label={c("排序", "Sort")}
                      value={order}
                      options={[
                        {
                          id: "position",
                          label: c("按登记位置", "Registered position"),
                        },
                        { id: "name", label: c("按名称", "Name") },
                        {
                          id: "connections",
                          label: c("按连接数", "Connection count"),
                        },
                      ]}
                      onChange={(sort) => set({ ...clearCollection, sort })}
                    />
                  </div>
                }
              />
              {!!matrix.data.plane_stats?.length && (
                <MatrixPlaneSummary
                  planes={matrix.data.plane_stats}
                  select={openMembers}
                />
              )}
              {paths && (
                <p className="px-4 py-2 text-xs text-muted-foreground">
                  {axes === "fault_gpu"
                    ? c(
                        "显示已登记 GPU 路径经过的网卡、交换机、机柜和故障域。A+B 表示两面经过同一对象。",
                        "Shows NICs, switches, racks and domains on recorded GPU paths. A+B indicates a shared dependency.",
                      )
                    : c(
                        "从已登记 GPU 槽位沿同组同平面的接入和上联查看可达交换层。",
                        "Trace recorded GPU slots through access and uplinks in the same network group and plane.",
                      )}
                </p>
              )}
              {!member &&
                matrix.data.coverage.included > 0 &&
                matrix.data.cells.length === 0 && (
                  <div className="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-2 text-sm text-muted-foreground">
                    <span>
                      {c(
                        "当前行列窗口没有交点，可直接查看此范围的完整端接。",
                        "This row and column window has no intersections. Complete connections are available for this scope.",
                      )}
                    </span>
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => scopedInventory("complete")}
                    >
                      {c("查看范围端接", "View scoped connections")}
                    </Button>
                  </div>
                )}
              <div className="cabling-matrix-scroll">
                <table className="topo-matrix cabling-matrix">
                  <thead>
                    <tr>
                      <th>{c("对象 / 对端", "Object / peer")}</th>
                      {columns.map((col) => (
                        <th key={col.id}>{axisHeading(col)}</th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {rows.map((row) => (
                      <tr key={row.id}>
                        <th>{axisHeading(row)}</th>
                        {columns.map((col) => {
                          const cells =
                            cellsByPair.get(`${row.id}:${col.id}`) ?? [];
                          return (
                            <td key={col.id}>
                              {cells.length ? (
                                cells.map((cell) => (
                                  <Button
                                    key={cell.member_query_ref}
                                    className={`topo-cell has-members ${member === cell.member_query_ref ? "is-selected" : ""}`}
                                    size="sm"
                                    variant="ghost"
                                    aria-label={`${row.label} × ${col.label}: ${cell.connection_count}`}
                                    title={[
                                      `${cell.connection_count} ${c("端接", "connections")}`,
                                      cell.line_rate_bps != null
                                        ? `${c("规划线速", "Planned line rate")} ${(cell.line_rate_bps / 1e9).toLocaleString()} Gbps`
                                        : "",
                                    ]
                                      .filter(Boolean)
                                      .join(" · ")}
                                    onClick={() =>
                                      openMembers(
                                        cell.member_query_ref,
                                        row.id,
                                        col.id,
                                      )
                                    }
                                  >
                                    {cell.connection_count}
                                    {cell.dependency_planes?.length ? (
                                      <span className="ml-1 text-[10px] font-normal">
                                        {cell.dependency_planes.join("+")}
                                      </span>
                                    ) : null}
                                    {cells.length > 1 && (
                                      <span className="ml-1 text-[10px] font-normal">
                                        {cell.media_type} · {cell.technology}
                                      </span>
                                    )}
                                  </Button>
                                ))
                              ) : (
                                <span className="text-muted-foreground/50">
                                  {matrix.data.window_complete ? "·" : "…"}
                                </span>
                              )}
                            </td>
                          );
                        })}
                      </tr>
                    ))}
                  </tbody>
                </table>
                {!rows.length &&
                  (paths ? (
                    <p className="p-6 text-sm text-muted-foreground">
                      {c(
                        "当前范围没有足够的 GPU 与网络端口关联记录。",
                        "This scope has insufficient GPU-to-network port mapping records.",
                      )}
                    </p>
                  ) : (
                    <Empty />
                  ))}
              </div>
              <div className="cabling-matrix-footer">
                <span>
                  {c(
                    "数字 = 登记端接数 · 无记录 ≠ 已确认断线",
                    "Number = recorded terminations · no record ≠ disconnected",
                  )}
                </span>
                <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
                  <Button
                    variant="link"
                    className="h-auto p-0 text-xs"
                    disabled={
                      !matrix.data.excluded_member_query_ref ||
                      incompleteCount == null ||
                      matrix.data.coverage.excluded === incompleteCount
                    }
                    onClick={() =>
                      set({
                        ...clearCollection,
                        mode: "inventory",
                        member: matrix.data!.excluded_member_query_ref ?? null,
                        member_root: source.source.root_id ?? null,
                        owner: null,
                        port: null,
                        status: "complete",
                      })
                    }
                  >
                    {c("矩阵外连接", "Connections outside matrix")}{" "}
                    {incompleteCount == null
                      ? "—"
                      : matrix.data.coverage.excluded - incompleteCount}
                  </Button>
                  <Button
                    variant="link"
                    className="h-auto p-0 text-xs"
                    disabled={!incompleteCount}
                    onClick={() => scopedInventory("incomplete")}
                  >
                    {c("缺端记录", "Incomplete endpoints")}{" "}
                    {incompleteCount ?? "—"}
                  </Button>
                </div>
              </div>
              <div className="flex flex-wrap items-center justify-end gap-2 border-t px-3 text-xs text-muted-foreground">
                <span>
                  {rows.length} / {matrix.data.rows?.total} {c("行", "rows")}
                </span>
                <Pager
                  more={matrix.data.rows?.has_more ?? false}
                  cursor={matrix.data.rows?.next_cursor ?? null}
                  set={set}
                  name="row_cursor"
                  extra={{ member: null, member_cursor: null }}
                />
                <span>
                  {columns.length} / {matrix.data.columns?.total}{" "}
                  {c("列", "columns")}
                </span>
                <Pager
                  more={matrix.data.columns?.has_more ?? false}
                  cursor={matrix.data.columns?.next_cursor ?? null}
                  set={set}
                  name="column_cursor"
                  extra={{ member: null, member_cursor: null }}
                />
              </div>
              {!!incomplete.data?.items.length && (
                <div className="cabling-exceptions">
                  {incomplete.data.items.map((m) => (
                    <Button
                      key={m.connection.connection_id}
                      variant="ghost"
                      className="h-auto justify-start whitespace-normal text-left text-xs"
                      onClick={() =>
                        set({
                          selected: m.connection.connection_id,
                          selected_kind: "connection",
                        })
                      }
                    >
                      <span className="font-medium">
                        {c("缺端", "Incomplete")}
                      </span>
                      {endpointLabel(m, "a")} ↔ {endpointLabel(m, "b")}
                    </Button>
                  ))}
                  <Button
                    variant="link"
                    size="sm"
                    onClick={() => scopedInventory("incomplete")}
                  >
                    {c("查看全部", "View all")} {incomplete.data.coverage.total}
                    <ArrowUpRight className="size-3" />
                  </Button>
                </div>
              )}
            </section>
          )}
        </>
      )}
      {mode === "panel" && (
        <section className="topo-surface overflow-hidden">
          <Heading title="Port Panel" />
          <div className="border-b p-3">
            <EngineeringDevicePicker
              key={source.source.cmdb_revision_id}
              source={source}
              selected={p.get("owner") ?? ""}
              onSelect={(owner) =>
                set({
                  ...clearCollection,
                  owner,
                  port: null,
                  port_cursor: null,
                })
              }
            />
          </div>
          {member && records.data && (
            <div className="flex flex-wrap items-center gap-2 border-b px-4 py-3 text-xs">
              <span className="text-muted-foreground">
                {c("本页端接设备", "Devices in this member page")}
              </span>
              {[
                ...new Map(
                  records.data.items
                    .flatMap((m) => [m.asset_a, m.asset_b])
                    .filter((a) => a != null)
                    .map((a) => [a.asset_id, a]),
                ).values(),
              ].map((a) => (
                <Button
                  key={a.asset_id}
                  size="sm"
                  variant="outline"
                  onClick={() =>
                    set({
                      owner: a.asset_id,
                      port: null,
                      port_cursor: null,
                      selected: null,
                    })
                  }
                >
                  {a.display_name}
                </Button>
              ))}
              <Pager
                more={records.data.has_more}
                cursor={records.data.next_cursor}
                set={set}
                name="member_cursor"
              />
            </div>
          )}
          {p.get("owner") ? (
            <>
              <QueryState query={portInventory} />
              {portInventory.data && (
                <>
                  <div className="flex items-center justify-between px-4 pt-3 text-xs text-muted-foreground">
                    <span>
                      {portInventory.data.coverage.total}{" "}
                      {c(
                        "个登记端口 · 编号示意，不代表实体布局",
                        "registered ports · schematic, not physical geometry",
                      )}
                    </span>
                    <Pager
                      more={portInventory.data.has_more}
                      cursor={portInventory.data.next_cursor}
                      set={set}
                      name="port_cursor"
                    />
                  </div>
                  <div className="cabling-port-grid">
                    {portInventory.data.ports?.map((port) => {
                      const count = portInventory.data.port_summaries?.find(
                        (s) => s.port_id === port.port_id,
                      )?.connection_count;
                      return (
                        <Button
                          key={port.port_id}
                          variant="ghost"
                          className={`cabling-port ${p.get("port") === port.port_id ? "selected" : ""}`}
                          title={port.name}
                          onClick={() =>
                            set({
                              port: port.port_id,
                              owner: port.owner_asset_id,
                              member: null,
                              member_cursor: null,
                              selected: null,
                            })
                          }
                        >
                          <Network className="size-5" />
                          <span className="max-w-full truncate font-mono text-xs">
                            {port.name}
                          </span>
                          <span
                            className="max-w-full truncate text-[10px] text-muted-foreground"
                            title={port.supported_speed_bps
                              .map((n) => `${n / 1e9} Gbps`)
                              .join(" / ")}
                          >
                            {port.port_kind} ·{" "}
                            {port.supported_speed_bps.length
                              ? port.supported_speed_bps
                                  .map((n) => `${n / 1e9}G`)
                                  .join("/")
                              : "—"}
                          </span>
                          <span className="text-[10px] text-muted-foreground">
                            {count ?? "—"} {c("端接", "connections")}
                          </span>
                        </Button>
                      );
                    })}
                  </div>
                  {!portInventory.data.ports?.length && <Empty />}
                </>
              )}
            </>
          ) : (
            <div className="p-12 text-center text-sm text-muted-foreground">
              {c(
                "选择设备，查看登记端口和端接",
                "Select a device to inspect registered ports and terminations",
              )}
            </div>
          )}
        </section>
      )}
      {mode === "bio" && !bioScoped && (
        <div className="topo-surface p-3">
          {bioDeviceControl}
          {!bioScoped && (
            <p className="py-6 text-sm text-muted-foreground">
              {c(
                "选择设备，或从矩阵单元格进入，查看它的端口与线缆索引。",
                "Select a device or enter from a matrix cell to inspect its port and cable index.",
              )}
            </p>
          )}
        </div>
      )}
      {((mode === "bio" && bioScoped) ||
        mode === "inventory" ||
        (mode === "matrix" && member) ||
        (mode === "panel" && p.get("port"))) && (
        <>
          <QueryState query={records} />
          {records.data &&
            (mode === "bio" ? (
              <>
                <BioFabric
                  data={records.data}
                  collection={collection}
                  source={source}
                  set={set}
                  scopeControl={bioDeviceControl}
                />
                <Pager
                  more={records.data.has_more}
                  cursor={records.data.next_cursor}
                  set={set}
                  name="member_cursor"
                  extra={{ bio_column: null, bio_member_cursor: null }}
                />
              </>
            ) : (
              <Members
                data={records.data}
                set={set}
                title={
                  mode === "matrix"
                    ? c(
                        "单元格 / 精确端接成员",
                        "Cell / exact termination members",
                      )
                    : mode === "panel"
                      ? c("选中端口 / 端接", "Selected port / terminations")
                      : "Cable Inventory"
                }
              />
            ))}
        </>
      )}
    </div>
  );
}
