import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  ReactFlow,
  Background,
  Controls,
  Handle,
  Position,
  type NodeProps,
  type Node,
  type Edge,
} from "@xyflow/react";
import "@xyflow/react/dist/style.css";
import { Server, Network, Layers, ArrowUpRight } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import type { Snapshot, Device, Cable } from "./model";
import { between, members } from "./model";
import {
  CableTable,
  Empty,
  Heading,
  Modes,
  EndpointName,
  type SetView,
} from "./shared";
type BlockData = {
  label: string;
  subtitle: string;
  kind: string;
  items: { id: string; label: string; value: string }[];
  select: (id: string) => void;
  active: boolean;
  cluster?: { snapshot: Snapshot; pod: string; set: SetView };
};
function Block({ data }: NodeProps<Node<BlockData>>) {
  const { t } = useTranslation();
  if (data.cluster) {
    const { snapshot: s, pod, set } = data.cluster,
      racks = s.racks.filter((r) => r.pod_id === pod),
      leaves = s.devices.filter(
        (d) => d.pod_id === pod && d.device_role === "leaf",
      );
    return (
      <div className="topo-cluster">
        <Handle type="target" position={Position.Top} />
        <div className="flex items-center justify-between border-b px-5 py-4">
          <div>
            <h3 className="font-semibold">{data.label}</h3>
            <p className="text-xs text-muted-foreground">{data.subtitle}</p>
          </div>
          <Layers className="size-5 text-primary" />
        </div>
        <div className="p-4">
          <div className="mb-4 grid grid-cols-4 gap-2">
            {racks.map((r) => (
              <Button
                className="nodrag h-auto flex-col gap-2 border bg-surface py-3"
                variant="ghost"
                key={r.rack_id}
                onClick={() =>
                  set({
                    view: "racks",
                    mode: "spatial",
                    rack: r.rack_id,
                    selected: null,
                  })
                }
              >
                <span className="flex gap-0.5">
                  {s.devices
                    .filter(
                      (d) =>
                        d.rack_id === r.rack_id && d.asset_type === "server",
                    )
                    .map((d) => (
                      <span
                        key={d.asset_id}
                        className="h-6 w-2 rounded-sm bg-primary/30"
                      />
                    ))}
                </span>
                <span className="font-mono text-xs">{r.name}</span>
              </Button>
            ))}
          </div>
          <div className="mb-2 text-xs text-muted-foreground">Rack × Leaf</div>
          <div
            className="grid gap-1"
            style={{ gridTemplateColumns: `56px repeat(${leaves.length},1fr)` }}
          >
            <span />
            {leaves.map((d) => (
              <span
                key={d.asset_id}
                className="text-center text-xs text-muted-foreground"
              >
                L{d.display_name.slice(-2)}
              </span>
            ))}
            {racks.map((r) => (
              <div className="contents" key={r.rack_id}>
                <span className="self-center font-mono text-xs">{r.name}</span>
                {leaves.map((l) => {
                  const cs = s.cables.filter((c) =>
                    between(
                      s,
                      c,
                      (d) =>
                        d.rack_id === r.rack_id && d.device_role === "compute",
                      (d) => d.asset_id === l.asset_id,
                    ),
                  );
                  return (
                    <Button
                      key={l.asset_id}
                      variant="ghost"
                      className={
                        "nodrag h-8 rounded text-xs " +
                        (cs.length
                          ? "bg-primary/10 text-primary"
                          : "text-muted-foreground")
                      }
                      onClick={() =>
                        set({
                          bundle: `rack:${r.rack_id}:${l.asset_id}`,
                          selected: null,
                        })
                      }
                    >
                      {cs.length || "·"}
                    </Button>
                  );
                })}
              </div>
            ))}
          </div>
          <p className="mt-3 text-xs text-muted-foreground">
            {t("topo.noRecord")}
          </p>
        </div>
      </div>
    );
  }

  const Icon =
    data.kind === "spine" ? Network : data.kind === "pod" ? Layers : Server;
  return (
    <div className={"topo-block " + (data.active ? "is-selected" : "")}>
      <Handle type="target" position={Position.Left} />
      <div className="flex items-center gap-3 border-b p-4">
        <span className="rounded-lg bg-primary/10 p-2 text-primary">
          <Icon className="size-4" />
        </span>
        <div className="min-w-0">
          <div className="font-semibold">{data.label}</div>
          <div className="text-xs text-muted-foreground">{data.subtitle}</div>
        </div>
      </div>
      <div
        className={
          data.kind === "compute" ? "grid grid-cols-2 gap-1 p-2" : "p-2"
        }
      >
        {data.items.map((i) => (
          <Button
            key={i.id}
            variant="ghost"
            className="nodrag h-9 w-full justify-between rounded-md px-2 text-sm"
            onClick={() => data.select(i.id)}
          >
            <span className="truncate" title={i.label}>
              {data.kind === "compute" ? i.label.replace("GPU-", "") : i.label}
            </span>
            <span className="ml-3 font-mono text-muted-foreground">
              {i.value}
            </span>
          </Button>
        ))}
      </div>
      <Handle
        type="source"
        position={
          data.label === t("topo.spineRole") ? Position.Bottom : Position.Right
        }
      />
    </div>
  );
}
const nodeTypes = { block: Block };
export function GraphView({
  s,
  pod,
  fabric,
  selected,
  bundle,
  set,
  inspect,
}: {
  s: Snapshot;
  pod: string;
  fabric: boolean;
  selected: string;
  bundle: string;
  set: SetView;
  inspect: (id: string) => void;
}) {
  const { t } = useTranslation();
  const devices = s.devices.filter((d) => pod === "all" || d.pod_id === pod);
  const { nodes, edges, bundles } = useMemo(() => {
    const nodes: Node<BlockData>[] = [],
      edges: Edge[] = [],
      bundles: Record<string, Cable[]> = {};
    const spines = s.devices.filter((d) => d.device_role === "spine");
    const add = (
      id: string,
      label: string,
      subtitle: string,
      kind: string,
      x: number,
      y: number,
      items: BlockData["items"],
      select: (id: string) => void,
    ) =>
      nodes.push({
        id,
        type: "block",
        position: { x, y },
        data: { label, subtitle, kind, items, select, active: selected === id },
        draggable: false,
      });
    if (s.mode === "live") {
      const groups = new Map<string, Device[]>();
      const groupOf = (d: Device) =>
        fabric
          ? ["leaf", "spine"].includes(d.device_role ?? "")
            ? d.asset_id
            : d.asset_type === "server"
              ? "hosts:" + (d.rack_id || "unplaced")
              : "other:" + d.asset_id
          : d.asset_type === "rack"
            ? d.asset_id
            : d.rack_id || "unplaced";
      for (const d of s.devices.filter(
        (d) =>
          (pod === "all" || d.pod_id === pod) &&
          (!fabric || d.asset_type !== "rack"),
      )) {
        const key = groupOf(d);
        groups.set(key, [...(groups.get(key) ?? []), d]);
      }
      const positions = [0, 0, 0, 0];
      const nodeFor = new Map<string, string>();
      for (const [key, ds] of [...groups].sort(([a], [b]) =>
        a.localeCompare(b),
      )) {
        const first = ds[0],
          rack = s.racks.find(
            (r) => r.rack_id === key || r.rack_id === first.rack_id,
          );
        const column = fabric
          ? first.device_role === "spine"
            ? 0
            : first.device_role === "leaf"
              ? 1
              : first.asset_type === "server"
                ? 2
                : 3
          : positions.reduce(
              (best, n, i) => (n < positions[best] ? i : best),
              0,
            );
        const row = positions[column]++;
        const label =
          key === "unplaced"
            ? t("topo.unplacedScope")
            : fabric && !key.startsWith("hosts:")
              ? first.display_name
              : (rack?.name ?? t("topo.unplacedScope"));
        add(
          key,
          label,
          `${ds.length} ${t("topo.devices")}`,
          fabric ? (first.device_role ?? "unknown") : "pod",
          column * 380,
          row * 300,
          ds.map((d) => ({
            id: d.asset_id,
            label: d.display_name,
            value: d.asset_type,
          })),
          inspect,
        );
        for (const d of ds) nodeFor.set(d.asset_id, key);
      }
      const portsById = new Map(s.ports.map((p) => [p.port_id, p]));
      for (const c of s.cables) {
        const a = portsById.get(c.a),
          b = c.b ? portsById.get(c.b) : undefined;
        const x = a && nodeFor.get(a.owner_asset_id),
          y = b && nodeFor.get(b.owner_asset_id);
        if (!x || !y || c.integrity !== "complete") continue;
        const [from, to] = [x, y].sort();
        const id = [from, to, c.fact_state, c.fabric_id, c.media_type].join(
          ":",
        );
        bundles[id] = [...(bundles[id] ?? []), c];
      }
      for (const [id, cs] of Object.entries(bundles)) {
        const c = cs[0],
          a = portsById.get(c.a)!,
          b = portsById.get(c.b!)!;
        const [source, target] = [
          nodeFor.get(a.owner_asset_id)!,
          nodeFor.get(b.owner_asset_id)!,
        ].sort();
        edges.push({
          id,
          source,
          target,
          label: `${cs.length} · ${c.media_type}`,
          type: "smoothstep",
          style: {
            stroke: "var(--primary)",
            strokeWidth: Math.min(5, 1 + Math.log2(cs.length + 1)),
          },
          selected: bundle === id,
        });
      }
    } else if (!fabric) {
      add(
        "backbone",
        t("topo.spineRole"),
        "Compute Ethernet",
        "spine",
        pod === "all" ? 325 : 100,
        0,
        spines.map((d) => ({
          id: d.asset_id,
          label: d.display_name,
          value: String(members(s, d.asset_id).length),
        })),
        inspect,
      );
      ["pod-1", "pod-2"]
        .filter((p) => pod === "all" || p === pod)
        .forEach((p, i) => {
          const rs = s.racks.filter((r) => r.pod_id === p),
            ds = s.devices.filter((d) => d.pod_id === p);
          add(
            p,
            p.toUpperCase(),
            `${ds.length} ${t("topo.devices")} · ${rs.length} ${t("topo.rack")}`,
            "pod",
            i * 500,
            260,
            rs.map((r) => ({
              id: r.rack_id,
              label: `RACK ${r.name}`,
              value: `${ds.filter((d) => d.rack_id === r.rack_id).length} ↗`,
            })),
            (id) =>
              set({ rack: id, view: "racks", mode: "spatial", selected: null }),
          );
          nodes[nodes.length - 1].data.cluster = { snapshot: s, pod: p, set };
          for (const r of rs)
            for (const l of ds.filter((d) => d.device_role === "leaf"))
              bundles[`rack:${r.rack_id}:${l.asset_id}`] = s.cables.filter(
                (c) =>
                  between(
                    s,
                    c,
                    (d) =>
                      d.rack_id === r.rack_id && d.device_role === "compute",
                    (d) => d.asset_id === l.asset_id,
                  ),
              );
          const cs = s.cables.filter((c) =>
            between(
              s,
              c,
              (d) => d.pod_id === p && d.device_role === "leaf",
              (d) => d.device_role === "spine",
            ),
          );
          bundles[p] = cs;
          edges.push({
            id: p,
            source: "backbone",
            target: p,
            label: String(cs.length),
            type: "smoothstep",
            style: { stroke: "var(--primary)", strokeWidth: 3 },
            labelStyle: { fill: "var(--primary)", fontWeight: 600 },
            labelBgStyle: { fill: "var(--surface)" },
            selected: bundle === p,
          });
        });
    } else {
      spines.forEach((d, i) =>
        add(
          d.asset_id,
          d.display_name,
          t("topo.spineRole"),
          "spine",
          0,
          i * 270 + 80,
          [
            {
              id: d.asset_id,
              label: t("topo.portCount"),
              value: String(
                s.ports.filter((p) => p.owner_asset_id === d.asset_id).length,
              ),
            },
          ],
          inspect,
        ),
      );
      const racks = s.racks.filter((r) => pod === "all" || r.pod_id === pod);
      racks.forEach((r, i) => {
        const leaf = s.devices.find(
            (d) => d.rack_id === r.rack_id && d.device_role === "leaf",
          )!,
          servers = s.devices.filter(
            (d) => d.rack_id === r.rack_id && d.device_role === "compute",
          );
        add(
          leaf.asset_id,
          leaf.display_name,
          `RACK ${r.name} · ${r.pod_id.toUpperCase()}`,
          "leaf",
          370,
          i * 190,
          [
            {
              id: leaf.asset_id,
              label: t("topo.portCount"),
              value: String(
                s.ports.filter((p) => p.owner_asset_id === leaf.asset_id)
                  .length,
              ),
            },
          ],
          inspect,
        );
        add(
          r.rack_id,
          `RACK ${r.name}`,
          `${servers.length} ${t("topo.devices")}`,
          "compute",
          740,
          i * 190,
          servers.map((d) => ({
            id: d.asset_id,
            label: d.display_name,
            value: "↗",
          })),
          inspect,
        );
        spines.forEach((sp) => {
          const cs = members(s, leaf.asset_id, sp.asset_id),
            id = leaf.asset_id + sp.asset_id;
          bundles[id] = cs;
          edges.push({
            id,
            source: sp.asset_id,
            target: leaf.asset_id,
            label: String(cs.length),
            style: { stroke: "var(--primary)", strokeWidth: 1.5 },
            selected: bundle === id,
          });
        });
        const cs = s.cables.filter((c) =>
            between(
              s,
              c,
              (d) => servers.some((server) => server.asset_id === d.asset_id),
              (d) => d.asset_id === leaf.asset_id,
            ),
          ),
          id = r.rack_id;
        bundles[id] = cs;
        edges.push({
          id,
          source: leaf.asset_id,
          target: r.rack_id,
          label: String(cs.length),
          style: { stroke: "var(--primary)", strokeWidth: 4 },
          selected: bundle === id,
        });
      });
    }
    // Only compatible facts form a bundle; line width never represents throughput.
    for (const edge of [...edges]) {
      const groups = new Map<string, Cable[]>();
      for (const c of bundles[edge.id] ?? []) {
        const key = [c.fabric_id, c.fact_state, c.media_type].join(" · ");
        groups.set(key, [...(groups.get(key) ?? []), c]);
      }
      if (groups.size > 1) {
        edges.splice(edges.indexOf(edge), 1);
        for (const [category, cs] of groups) {
          const id = edge.id + ":" + category;
          bundles[id] = cs;
          edges.push({
            ...edge,
            id,
            label: `${cs.length} · ${category}`,
            selected: bundle === id,
          });
        }
      }
    }
    for (let i = edges.length - 1; i >= 0; i--)
      if (!bundles[edges[i].id]?.length) edges.splice(i, 1);
    const edge = edges.find((e) => e.id === bundle);
    if (edge)
      for (const node of nodes)
        node.data.active ||= node.id === edge.source || node.id === edge.target;
    return { nodes, edges, bundles };
  }, [s, pod, fabric, selected, bundle, set, inspect, t]);
  return (
    <div className="space-y-4">
      <div className="topo-surface overflow-hidden">
        <Heading
          title={
            fabric
              ? t(s.mode === "live" ? "topo.fabric" : "topo.network")
              : t("topo.scope")
          }
          detail={fabric ? t("topo.bundleHint") : t("topo.rackLayout")}
          action={
            <span className="font-mono text-xs text-muted-foreground">
              {nodes.length} nodes · {edges.length} bundles
            </span>
          }
        />
        <div
          className={fabric ? "h-[760px]" : "h-[620px]"}
          data-testid="topology-graph"
          data-connection-count={Object.values(bundles).reduce(
            (n, cs) => n + cs.length,
            0,
          )}
        >
          <ReactFlow
            key={`${fabric}-${pod}`}
            nodes={nodes}
            edges={edges}
            nodeTypes={nodeTypes}
            fitView
            fitViewOptions={{ padding: 0.08, maxZoom: 1, minZoom: 0.1 }}
            minZoom={0.1}
            maxZoom={1.7}
            nodesDraggable={false}
            nodesConnectable={false}
            edgesReconnectable={false}
            deleteKeyCode={null}
            onEdgeClick={(_, e) => set({ bundle: e.id, selected: null })}
            onNodeClick={(_, n) => {
              if (s.devices.some((d) => d.asset_id === n.id)) inspect(n.id);
            }}
          >
            <Background gap={24} size={1} color="var(--border-strong)" />
            <Controls showInteractive={false} />
          </ReactFlow>
        </div>
      </div>
      {bundle && bundles[bundle] && (
        <BundleDetail
          key={bundle}
          s={s}
          rows={bundles[bundle]}
          inspect={inspect}
        />
      )}
      <Directory devices={devices} s={s} inspect={inspect} />
    </div>
  );
}
export function Directory({
  devices,
  s,
  inspect,
}: {
  devices: Device[];
  s: Snapshot;
  inspect: (id: string) => void;
}) {
  const { t } = useTranslation();
  const [page, setPage] = useState(0);
  const current = Math.min(
    page,
    Math.max(0, Math.ceil(devices.length / 12) - 1),
  );
  return (
    <div className="topo-surface">
      <Heading
        title={t("topo.directory")}
        detail={`${devices.length} ${t("topo.devices")}`}
        action={
          <div className="flex items-center gap-2 text-xs">
            <span>
              {current + 1} / {Math.max(1, Math.ceil(devices.length / 12))}
            </span>
            <Button
              size="sm"
              variant="outline"
              disabled={!current}
              onClick={() => setPage(current - 1)}
            >
              {t("topo.previous")}
            </Button>
            <Button
              size="sm"
              variant="outline"
              disabled={(current + 1) * 12 >= devices.length}
              onClick={() => setPage(current + 1)}
            >
              {t("topo.next")}
            </Button>
          </div>
        }
      />
      {!devices.length ? (
        <Empty />
      ) : (
        <div className="grid divide-y md:grid-cols-2 xl:grid-cols-3">
          {devices.slice(current * 12, current * 12 + 12).map((d) => (
            <Button
              variant="ghost"
              key={d.asset_id}
              className="h-auto justify-start gap-3 rounded-none px-5 py-3 text-left"
              onClick={() => inspect(d.asset_id)}
            >
              {d.asset_type === "server" ? (
                <Server className="size-4 text-muted-foreground" />
              ) : (
                <Network className="size-4 text-primary" />
              )}
              <span className="min-w-0 flex-1">
                <span className="block truncate text-sm">{d.display_name}</span>
                <span className="block text-xs font-normal text-muted-foreground">
                  {s.racks.find((r) => r.rack_id === d.rack_id)?.name} · U
                  {d.placement?.u_start ?? "—"} · {d.device_role}
                </span>
              </span>
              <ArrowUpRight className="size-3.5 text-muted-foreground" />
            </Button>
          ))}
        </div>
      )}
    </div>
  );
}

function BundleDetail({
  s,
  rows,
  inspect,
}: {
  s: Snapshot;
  rows: Cable[];
  inspect: (id: string) => void;
}) {
  const { t } = useTranslation();
  const [mode, setMode] = useState("members"),
    [page, setPage] = useState(0);
  return (
    <div className="topo-surface">
      <Heading
        title={`${t("topo.bundle")} · ${rows.length} ${t("topo.members")}`}
        action={
          <Modes value={mode} items={["members", "pairs"]} onChange={setMode} />
        }
      />
      {mode === "members" ? (
        <CableTable s={s} rows={rows} onSelect={inspect} />
      ) : (
        <>
          <div className="space-y-2 p-5">
            {rows.slice(page * 12, page * 12 + 12).map((c) => (
              <div key={c.view_key} className="flex items-center gap-3">
                <Button
                  variant="outline"
                  className="h-auto min-w-0 flex-1 justify-start py-3 text-left"
                  onClick={() => inspect(c.a)}
                >
                  <EndpointName s={s} id={c.a} />
                </Button>
                <div className="h-px w-4 bg-primary" />
                <Button
                  className="font-mono text-xs"
                  variant="ghost"
                  onClick={() => inspect(c.view_key)}
                >
                  CN-{c.view_key.slice(-4)}
                </Button>
                <div className="h-px w-4 bg-primary" />
                <Button
                  variant="outline"
                  className="h-auto min-w-0 flex-1 justify-start py-3 text-left"
                  disabled={!c.b}
                  onClick={() => c.b && inspect(c.b)}
                >
                  <EndpointName s={s} id={c.b} />
                </Button>
              </div>
            ))}
          </div>
          <div className="flex justify-end gap-2 border-t p-3">
            <Button
              size="sm"
              variant="outline"
              disabled={page === 0}
              onClick={() => setPage((p) => p - 1)}
            >
              {t("topo.previous")}
            </Button>
            <Button
              size="sm"
              variant="outline"
              disabled={(page + 1) * 12 >= rows.length}
              onClick={() => setPage((p) => p + 1)}
            >
              {t("topo.next")}
            </Button>
          </div>
        </>
      )}
    </div>
  );
}
