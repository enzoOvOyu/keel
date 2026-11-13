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
  connectionLabel,
  endpointLabel,
  type QuerySource,
  type ConnectionMember,
} from "./CablingTraceShared";
import "./cabling-trace.css";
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
  const axes =
    (
      [
        "server_switch",
        "server_leaf",
        "leaf_spine",
        "rack_leaf",
        "port_pair",
      ] as const
    ).find((a) => a === p.get("axes")) ?? "server_switch";
  const order =
    (["position", "name", "connections"] as const).find(
      (a) => a === p.get("sort"),
    ) ?? "position";
  const member = p.get("member") || undefined;
  const matrix = useTopologyMatrix(
    source,
    {
      axes,
      order_by: order,
      row_cursor: p.get("row_cursor") || undefined,
      column_cursor: p.get("column_cursor") || undefined,
      row_limit: 24,
      column_limit: 12,
      q: p.get("q") || undefined,
    },
    mode === "matrix",
  );
  const incomplete = useConnections(
    source,
    { status: "incomplete", limit: 3, q: p.get("q") || undefined },
    mode === "matrix" && !!matrix.data?.coverage.excluded,
  );
  // A member reference already represents the exact selected engineering set.
  const collection: Partial<MemberQuery> = {
    root_id: member
      ? (p.get("member_root") ?? source.source.root_id)
      : source.source.root_id,
    member_query_ref: member,
    q: p.get("q") || undefined,
    asset_id: member ? undefined : p.get("owner") || undefined,
    port_id: member ? undefined : p.get("port") || undefined,
    connection_id: member ? undefined : p.get("connection") || undefined,
    cable_id: member ? undefined : p.get("cable") || undefined,
    status: p.get("status") === "incomplete" ? "incomplete" : "all",
  };
  const records = useConnections(
    source,
    {
      ...collection,
      cursor: p.get("member_cursor") || undefined,
      limit: mode === "bio" ? 24 : 25,
    },
    mode === "bio" ||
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
  const selectAxis = (item: S["TopologyAxisItem"]) =>
    set(
      item.kind === "rack"
        ? {
            view: "racks",
            rack: item.id,
            mode: "spatial",
            selected: null,
            owner: null,
            port: null,
          }
        : {
            selected: item.id,
            selected_kind: item.kind === "port" ? "port" : "asset",
          },
    );
  return (
    <div className="cabling-workspace space-y-3">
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
          <QueryState query={matrix} />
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
                    <Choice
                      label={c("矩阵轴", "Matrix axes")}
                      value={axes}
                      options={[
                        { id: "server_switch", label: "Server × Switch" },
                        { id: "server_leaf", label: "Server × Leaf" },
                        { id: "leaf_spine", label: "Leaf × Spine" },
                        { id: "rack_leaf", label: "Rack × Leaf" },
                        { id: "port_pair", label: "Port × Port" },
                      ]}
                      onChange={(axes) => set({ ...clearCollection, axes })}
                    />
                  </div>
                }
              />
              <div className="cabling-matrix-scroll">
                <table className="topo-matrix cabling-matrix">
                  <thead>
                    <tr>
                      <th>{c("设备 / 对端", "Device / peer")}</th>
                      {columns.map((col) => (
                        <th key={col.id}>
                          <Button
                            variant="ghost"
                            className="h-auto max-w-44 flex-col items-start gap-1 py-2 text-left"
                            onClick={() => selectAxis(col)}
                          >
                            <span className="max-w-full truncate">
                              {col.label}
                            </span>
                            <span className="text-[11px] font-normal text-muted-foreground">
                              {col.role || col.owner_name || "—"}
                            </span>
                          </Button>
                        </th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {rows.map((row) => (
                      <tr key={row.id}>
                        <th>
                          <Button
                            variant="ghost"
                            className="h-auto max-w-60 flex-col items-start gap-0.5 py-1.5 text-left"
                            onClick={() => selectAxis(row)}
                          >
                            <span className="max-w-full truncate text-xs font-medium">
                              {row.kind === "port" && row.owner_name
                                ? `${row.owner_name} / ${row.label}`
                                : row.label}
                            </span>
                            <span className="text-[10px] text-muted-foreground">
                              {row.kind === "rack"
                                ? c("机柜", "Rack")
                                : row.location?.rack_name ||
                                  c("位置未登记", "Location unregistered")}
                              {row.location?.u_start != null
                                ? ` · U${row.location.u_start}`
                                : ""}
                            </span>
                          </Button>
                        </th>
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
                                    title={`${cell.connection_count} ${c("端接", "connections")} / ${cell.cable_count ?? "—"} Cable · ${cell.media_type}`}
                                    onClick={() =>
                                      set({
                                        member: cell.member_query_ref,
                                        member_root:
                                          source.source.root_id ?? null,
                                        member_cursor: null,
                                        row: row.id,
                                        col: col.id,
                                        selected: null,
                                        owner: null,
                                        port: null,
                                        connection: null,
                                        cable: null,
                                        status: null,
                                      })
                                    }
                                  >
                                    {cell.connection_count}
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
                {!rows.length && <Empty />}
              </div>
              <div className="cabling-matrix-footer">
                <span>
                  {c(
                    "数字 = 登记端接数 · 无记录 ≠ 已确认断线",
                    "Number = recorded terminations · no record ≠ disconnected",
                  )}
                </span>
                <Button
                  variant="link"
                  className="h-auto p-0 text-xs"
                  onClick={() =>
                    set({
                      mode: "inventory",
                      member: matrix.data!.excluded_member_query_ref ?? null,
                      member_root: source.source.root_id ?? null,
                      member_cursor: null,
                      owner: null,
                      port: null,
                      status: null,
                      row: null,
                      col: null,
                    })
                  }
                >
                  {c("矩阵外 / 缺端", "Outside matrix / incomplete")}{" "}
                  {matrix.data.coverage.excluded}
                </Button>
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
                    onClick={() =>
                      set({
                        ...clearCollection,
                        mode: "inventory",
                        status: "incomplete",
                        owner: null,
                        port: null,
                      })
                    }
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
      {(mode === "bio" ||
        mode === "inventory" ||
        (mode === "matrix" && member) ||
        (mode === "panel" && p.get("port"))) && (
        <>
          <QueryState query={records} />
          {records.data &&
            (mode === "bio" ? (
              <>
                <BioFabric items={records.data.items} set={set} />
                <Pager
                  more={records.data.has_more}
                  cursor={records.data.next_cursor}
                  set={set}
                  name="member_cursor"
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
function BioFabric({
  items,
  set,
}: {
  items: ConnectionMember[];
  set: SetView;
}) {
  const c = useEngineeringCopy();
  const names = new Map<string, string>(),
    portMap = new Map<string, S["CmdbPort"]>();
  for (const m of items)
    for (const side of ["a", "b"] as const) {
      const port = m[`endpoint_${side}`],
        asset = m[`asset_${side}`];
      if (port) portMap.set(port.port_id, port);
      if (asset) names.set(asset.asset_id, asset.display_name);
    }
  const ports = [...portMap.values()].sort(
    (a, b) =>
      (names.get(a.owner_asset_id) ?? "").localeCompare(
        names.get(b.owner_asset_id) ?? "",
      ) ||
      a.name.localeCompare(b.name, undefined, { numeric: true }) ||
      a.port_id.localeCompare(b.port_id),
  );
  const index = new Map(ports.map((p, i) => [p.port_id, i]));
  const groups = new Map<string, ConnectionMember[]>();
  for (const m of items) {
    const id = m.cable?.cable_id ?? m.connection.connection_id;
    groups.set(id, [...(groups.get(id) ?? []), m]);
  }
  let position = 0;
  const columns = [...groups].map(([id, members]) => ({
    id,
    members,
    start: position,
    end: (position += members.length),
  }));
  const width = Math.max(860, 360 + items.length * 52),
    height = Math.max(240, 90 + ports.length * 25);
  return (
    <section className="topo-surface overflow-hidden">
      <Heading
        title="BioFabric"
        detail={`${items.length} ${c("条端接 · Cable 分组 / 独立端接列", "terminations · cable groups / independent connection columns")}`}
      />
      {!items.length ? (
        <Empty />
      ) : (
        <div className="max-h-[650px] overflow-auto">
          <svg width={width} height={height} role="img" aria-label="BioFabric">
            <g>
              {ports.map((port, i) => (
                <g key={port.port_id}>
                  <text
                    x={14}
                    y={85 + i * 25}
                    fontSize={11}
                    fill="var(--foreground)"
                    onClick={() =>
                      set({
                        selected: port.port_id,
                        selected_kind: "port",
                        owner: port.owner_asset_id,
                      })
                    }
                    role="button"
                    tabIndex={0}
                    onKeyDown={(e) => {
                      if (e.key === "Enter")
                        set({
                          selected: port.port_id,
                          selected_kind: "port",
                          owner: port.owner_asset_id,
                        });
                    }}
                    style={{ cursor: "pointer" }}
                  >
                    <title>
                      {names.get(port.owner_asset_id)} / {port.name}
                    </title>
                    {`${names.get(port.owner_asset_id) ?? "—"} / ${port.name}`.slice(
                      0,
                      46,
                    )}
                  </text>
                  <line
                    x1={335}
                    x2={width - 20}
                    y1={81 + i * 25}
                    y2={81 + i * 25}
                    stroke="var(--border)"
                  />
                </g>
              ))}
            </g>
            {columns.map((group) => (
              <g key={group.id}>
                <text
                  x={360 + ((group.start + group.end - 1) / 2) * 52}
                  y={22}
                  fontSize={10}
                  textAnchor="middle"
                  fill="var(--muted-foreground)"
                >
                  <title>{group.id}</title>
                  {connectionLabel(group.members[0]).slice(0, 12)}
                </text>
                {group.members.map((m, offset) => {
                  const a = index.get(m.endpoint_a?.port_id ?? ""),
                    b = index.get(m.endpoint_b?.port_id ?? ""),
                    x = 360 + (group.start + offset) * 52,
                    y1 = a === undefined ? 52 : 81 + a * 25,
                    y2 = b === undefined ? 52 : 81 + b * 25;
                  const open = () =>
                    set({
                      selected: m.connection.connection_id,
                      selected_kind: "connection",
                    });
                  return (
                    <g
                      key={m.connection.connection_id}
                      role="button"
                      tabIndex={0}
                      onClick={open}
                      onKeyDown={(e) => {
                        if (e.key === "Enter" || e.key === " ") {
                          e.preventDefault();
                          open();
                        }
                      }}
                      style={{ cursor: "pointer" }}
                    >
                      <title>
                        {endpointLabel(m, "a")} ↔ {endpointLabel(m, "b")} ·{" "}
                        {m.connection.connection_id}
                      </title>
                      <line
                        x1={x}
                        x2={x}
                        y1={y1}
                        y2={y2}
                        stroke="var(--primary)"
                        strokeWidth={2}
                        strokeDasharray={
                          m.integrity === "incomplete" ? "4 3" : undefined
                        }
                      />
                      <line
                        x1={x}
                        x2={x}
                        y1={Math.min(y1, y2) - 6}
                        y2={Math.max(y1, y2) + 6}
                        stroke="transparent"
                        strokeWidth={18}
                      />
                      {[a, b].map((row, k) =>
                        row === undefined ? (
                          <text
                            key={k}
                            x={x}
                            y={52}
                            fill="var(--warning)"
                            textAnchor="middle"
                          >
                            ?
                          </text>
                        ) : (
                          <rect
                            key={k}
                            x={x - 4}
                            y={77 + row * 25}
                            width={8}
                            height={8}
                            fill="var(--primary)"
                          />
                        ),
                      )}
                    </g>
                  );
                })}
              </g>
            ))}
          </svg>
        </div>
      )}
      <div className="cabling-matrix-footer">
        {c(
          "横行 = 实际端口 · 竖列 = 登记端接 · 方点 = 真实端点，交叉不表示连接",
          "Rows = ports · columns = recorded connections · squares = endpoints; crossings are not connections",
        )}
      </div>
    </section>
  );
}
