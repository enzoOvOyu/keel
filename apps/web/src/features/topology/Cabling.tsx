import { useTranslation } from "react-i18next";
import { useState } from "react";
import { Button } from "@keel/ui/components/button";
import { Cable as CableIcon, ArrowRight, AlertTriangle } from "lucide-react";
import type { Snapshot, Cable } from "./model";
import { connectionMatrix, endpoint } from "./model";
import {
  CableTable,
  Choice,
  Empty,
  Heading,
  Modes,
  type SetView,
} from "./shared";
export function Cabling({
  s,
  rows,
  mode,
  set,
  inspect,
  row,
  col,
  axes,
  owner,
  selected,
  rowPage,
  colPage,
}: {
  s: Snapshot;
  rows: Cable[];
  mode: string;
  set: SetView;
  inspect: (id: string) => void;
  row: string;
  col: string;
  axes: string;
  owner: string;
  selected: string;
  rowPage: number;
  colPage: number;
}) {
  const { t } = useTranslation();
  const [page, setPage] = useState(0);
  const complete = rows.filter((c) => c.b);
  const deviceIds = new Set(
    rows.flatMap((c) => [
      endpoint(s, c.a).device?.asset_id,
      endpoint(s, c.b).device?.asset_id,
    ]),
  );
  const matrix = connectionMatrix(s, rows, axes);
  const cellMembers = matrix.members;
  const left = matrix.left.slice(rowPage * 24, rowPage * 24 + 24);
  const right = matrix.right.slice(colPage * 16, colPage * 16 + 16);
  const chosen = row && col ? cellMembers(row, col) : rows;
  const device =
    s.devices.find((d) => d.asset_id === owner) ??
    s.devices.find((d) => deviceIds.has(d.asset_id));
  const ps = s.ports.filter((p) => p.owner_asset_id === device?.asset_id);
  const bio = chosen.slice(page * 12, page * 12 + 12),
    portIds = [...new Set(bio.flatMap((c) => (c.b ? [c.a, c.b] : [c.a])))];
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <Modes
          value={mode}
          items={["matrix", "bio", "panel", "inventory"]}
          onChange={(v) => {
            setPage(0);
            set({ mode: v });
          }}
        />
        {mode === "matrix" && (
          <Choice
            label={t("topo.matrix")}
            value={axes}
            options={["rackLeaf", "servers", "spines"].map((id) => ({
              id,
              label: t("topo." + id),
            }))}
            onChange={(v) =>
              set({
                axes: v,
                row: null,
                col: null,
                matrix_row_page: null,
                matrix_col_page: null,
              })
            }
          />
        )}
      </div>
      <div className="topo-surface overflow-hidden">
        <Heading
          title={t("topo." + mode)}
          detail={t("topo.noRecord")}
          action={
            <span className="text-xs text-muted-foreground">
              {mode === "matrix" ? matrix.included : complete.length} /{" "}
              {rows.length} {t("topo.connections")} · {t("topo.excludedTotal")}{" "}
              {rows.length -
                (mode === "matrix" ? matrix.included : complete.length)}
            </span>
          }
        />
        {mode === "matrix" && (
          <div className="max-h-[600px] overflow-auto">
            <table className="topo-matrix">
              <thead>
                <tr>
                  <th>
                    {t("topo.devices")}{" "}
                    <ArrowRight className="ml-3 inline size-3" />
                  </th>
                  {right.map((d) => (
                    <th key={d.id}>
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => inspect(d.id)}
                      >
                        {d.label}
                      </Button>
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {left.map((a, i) => (
                  <tr key={a.id}>
                    <th>
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() =>
                          axes === "rackLeaf"
                            ? set({
                                view: "racks",
                                mode: "spatial",
                                rack: a.id,
                                selected: null,
                              })
                            : inspect(a.id)
                        }
                      >
                        <span className="mr-3 font-mono text-xs text-muted-foreground">
                          {String(rowPage * 24 + i + 1).padStart(2, "0")}
                        </span>
                        {a.label}
                      </Button>
                    </th>
                    {right.map((b) => {
                      const cs = cellMembers(a.id, b.id);
                      return (
                        <td key={b.id}>
                          <Button
                            aria-label={`${a.label} × ${b.label}: ${cs.length}`}
                            variant="ghost"
                            className={
                              "topo-cell " +
                              (cs.length ? "has-members " : "") +
                              (row === a.id && col === b.id
                                ? "is-selected"
                                : "")
                            }
                            onClick={() => set({ row: a.id, col: b.id })}
                          >
                            {cs.length || "·"}
                          </Button>
                        </td>
                      );
                    })}
                  </tr>
                ))}
              </tbody>
            </table>
            {!left.length && <Empty />}
          </div>
        )}
        {mode === "matrix" && (
          <div className="flex flex-wrap items-center justify-end gap-2 border-t p-3 text-xs text-muted-foreground">
            <span>
              {t("topo.matrixWindow", {
                rows: left.length,
                columns: right.length,
                totalRows: matrix.left.length,
                totalColumns: matrix.right.length,
              })}
            </span>
            <Button
              size="sm"
              variant="outline"
              disabled={!rowPage}
              onClick={() => set({ matrix_row_page: String(rowPage - 1) })}
            >
              {t("topo.previousRows")}
            </Button>
            <Button
              size="sm"
              variant="outline"
              disabled={(rowPage + 1) * 24 >= matrix.left.length}
              onClick={() => set({ matrix_row_page: String(rowPage + 1) })}
            >
              {t("topo.nextRows")}
            </Button>
            <Button
              size="sm"
              variant="outline"
              disabled={!colPage}
              onClick={() => set({ matrix_col_page: String(colPage - 1) })}
            >
              {t("topo.previousColumns")}
            </Button>
            <Button
              size="sm"
              variant="outline"
              disabled={(colPage + 1) * 16 >= matrix.right.length}
              onClick={() => set({ matrix_col_page: String(colPage + 1) })}
            >
              {t("topo.nextColumns")}
            </Button>
          </div>
        )}
        {mode === "bio" && (
          <>
            <div className="overflow-auto p-5">
              <svg
                role="img"
                aria-label="BioFabric"
                width={Math.max(800, 300 + bio.length * 48)}
                height={Math.max(200, portIds.length * 32 + 75)}
              >
                {portIds.map((id, i) => {
                  const e = endpoint(s, id);
                  return (
                    <g key={id}>
                      <text
                        x={0}
                        y={66 + i * 32}
                        className="fill-muted-foreground text-xs"
                      >
                        {e.device?.display_name} / {e.port?.name}
                      </text>
                      <line
                        x1={265}
                        x2={290 + bio.length * 48}
                        y1={62 + i * 32}
                        y2={62 + i * 32}
                        stroke="var(--border-strong)"
                      />
                    </g>
                  );
                })}
                {bio.map((c, i) => {
                  const x = 290 + i * 48,
                    y1 = 62 + portIds.indexOf(c.a) * 32,
                    y2 = c.b ? 62 + portIds.indexOf(c.b) * 32 : y1 + 20;
                  return (
                    <g
                      key={c.view_key}
                      role="button"
                      tabIndex={0}
                      aria-label={`CN-${c.view_key.slice(-4)}`}
                      className="cursor-pointer"
                      onClick={() => inspect(c.view_key)}
                      onKeyDown={(e) => {
                        if (e.key === "Enter") inspect(c.view_key);
                      }}
                    >
                      <title>{c.source_locator}</title>
                      <text
                        x={x}
                        y={25}
                        textAnchor="middle"
                        className="fill-muted-foreground text-xs"
                      >
                        {i + 1 + page * 12}
                      </text>
                      <line
                        x1={x}
                        x2={x}
                        y1={y1}
                        y2={y2}
                        stroke={c.b ? "var(--primary)" : "var(--warning)"}
                        strokeWidth={selected === c.view_key ? 5 : 2}
                      />
                      <rect
                        x={x - 5}
                        y={y1 - 5}
                        width={10}
                        height={10}
                        fill="var(--primary)"
                      />
                      {c.b ? (
                        <rect
                          x={x - 5}
                          y={y2 - 5}
                          width={10}
                          height={10}
                          fill="var(--primary)"
                        />
                      ) : (
                        <text x={x} y={y2 + 12} className="fill-warning">
                          ?
                        </text>
                      )}
                    </g>
                  );
                })}
              </svg>
            </div>
            <div className="flex items-center justify-end gap-3 border-t p-3">
              <Button
                size="sm"
                variant="outline"
                disabled={!page}
                onClick={() => setPage((p) => p - 1)}
              >
                {t("topo.previous")}
              </Button>
              <span>
                {page + 1} / {Math.max(1, Math.ceil(chosen.length / 12))}
              </span>
              <Button
                size="sm"
                variant="outline"
                disabled={(page + 1) * 12 >= chosen.length}
                onClick={() => setPage((p) => p + 1)}
              >
                {t("topo.next")}
              </Button>
            </div>
          </>
        )}
        {mode === "panel" && (
          <div className="p-5">
            <div className="mb-6 flex flex-wrap items-center justify-between gap-3">
              <Choice
                label={t("topo.devices")}
                value={device?.asset_id ?? "none"}
                options={s.devices
                  .filter((d) => deviceIds.has(d.asset_id))
                  .map((d) => ({ id: d.asset_id, label: d.display_name }))}
                onChange={(v) => set({ owner: v })}
              />
              <span className="text-xs text-muted-foreground">
                {t("topo.schematic")}
              </span>
            </div>
            <div className="topo-port-chassis">
              <div className="mb-6 flex justify-between text-xs">
                <span>{device?.display_name}</span>
                <span>
                  {ps.length} {t("topo.portCount")}
                </span>
              </div>
              <div className="grid grid-cols-3 gap-3 sm:grid-cols-6 lg:grid-cols-8">
                {ps.map((p) => {
                  const cs = rows.filter(
                    (c) => c.a === p.port_id || c.b === p.port_id,
                  );
                  return (
                    <Button
                      variant="outline"
                      key={p.port_id}
                      className="h-20 flex-col gap-2 border-border-strong bg-surface"
                      onClick={() => inspect(p.port_id)}
                    >
                      <span
                        className={
                          "topo-socket " + (cs.length ? "has-record" : "")
                        }
                      />
                      <span className="font-mono text-xs">{p.name}</span>
                    </Button>
                  );
                })}
              </div>
            </div>
            <p className="mt-4 text-xs text-muted-foreground">
              {t("topo.noRecord")}
            </p>
          </div>
        )}
        {mode === "inventory" && (
          <CableTable
            s={s}
            rows={rows}
            onSelect={inspect}
            selected={selected}
          />
        )}
      </div>
      {mode === "matrix" && row && col && (
        <div className="topo-surface">
          <Heading
            title={`${matrix.left.find((d) => d.id === row)?.label} → ${matrix.right.find((d) => d.id === col)?.label}`}
            detail={`${chosen.length} ${t("topo.members")}`}
            action={
              <Button
                variant="ghost"
                size="sm"
                onClick={() => set({ mode: "bio" })}
              >
                BioFabric <ArrowRight className="size-3" />
              </Button>
            }
          />
          <CableTable s={s} rows={chosen} onSelect={inspect} />
        </div>
      )}
      {!!rows.filter((c) => !c.b).length && mode !== "inventory" && (
        <Button
          variant="outline"
          className="h-auto w-full justify-start gap-3 border-warning/30 bg-warning-subtle px-4 py-3 text-warning"
          onClick={() => set({ mode: "inventory", status: "incomplete" })}
        >
          <AlertTriangle className="size-4" />
          {rows.filter((c) => !c.b).length} {t("topo.excluded")}
          <span className="ml-auto">
            <CableIcon className="size-4" />
          </span>
        </Button>
      )}
    </div>
  );
}
