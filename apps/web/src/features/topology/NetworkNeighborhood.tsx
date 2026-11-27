import "@xyflow/react/dist/style.css";
import { useLayoutEffect, useMemo, useRef, useState } from "react";
import {
  ReactFlow,
  Background,
  Handle,
  Position,
  type Edge,
  type Node,
  type ReactFlowInstance,
} from "@xyflow/react";
import { ArrowLeft, ChevronRight, Network } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import { Pager, QueryState } from "./QueryShared";
import { EndpointPairs } from "./NetworkMembers";
import { useConnections, type MemberQuery, type S } from "./query";
import type { SetView } from "./shared";
import { useEngineeringCopy, type QuerySource } from "./CablingTraceShared";

type Member = S["TopologyConnectionMember"];
type Asset = NonNullable<Member["asset_a"]>;
type Neighbor = { asset: Asset; links: Member[] };

function NeighborCenter({
  data,
}: {
  data: { label: string; leftCount: number; rightCount: number };
}) {
  const columns = [
    { side: Position.Left, length: data.leftCount },
    { side: Position.Right, length: data.rightCount },
  ];
  return (
    <div
      className="fabric-neighbor-core"
      style={{
        minHeight: Math.max(
          42,
          10 + 7 * Math.max(data.leftCount, data.rightCount),
        ),
      }}
    >
      <Network size={15} aria-hidden="true" />
      <strong title={data.label}>{data.label}</strong>
      {columns.flatMap(({ side, length }) =>
        Array.from({ length }, (_, index) => (
          <Handle
            key={`${side}:${index}`}
            type="source"
            id={`${side}:${index}`}
            position={side}
            style={{ top: `${(100 * (index + 1)) / (length + 1)}%` }}
          />
        )),
      )}
    </div>
  );
}

const neighborNodeTypes = { center: NeighborCenter };
const topologyFit = { padding: 0.16, maxZoom: 1.08 };
const isSwitch = ({ asset }: Neighbor) =>
  ["switch", "switch_tray", "router"].includes(asset.asset_type);

function graphMembers(assetId: string, items: Member[]) {
  const peers = new Map<string, Neighbor>();
  let focus: Asset | undefined;
  for (const member of items) {
    const left = member.asset_a?.asset_id === assetId;
    focus ??= (left ? member.asset_a : member.asset_b) ?? undefined;
    const asset = left ? member.asset_b : member.asset_a;
    if (!asset || asset.asset_id === assetId) continue;
    const peer = peers.get(asset.asset_id);
    if (peer) peer.links.push(member);
    else peers.set(asset.asset_id, { asset, links: [member] });
  }
  return {
    focus,
    peers: [...peers.values()].sort(
      (a, b) =>
        a.asset.display_name.localeCompare(b.asset.display_name, undefined, {
          numeric: true,
        }) || a.asset.asset_id.localeCompare(b.asset.asset_id),
    ),
  };
}

function ConnectionPlan({ member }: { member: Member }) {
  const c = useEngineeringCopy();
  const link = member.connection;
  if (link.fact_state !== "planned") return null;
  const affinity = link.planning_endpoint_a_affinity;
  const assembly = link.planning_optical_assembly;
  const fields = [
    [c("规划用途", "Planned purpose"), link.planning_network_purpose],
    ["Pod", link.planning_compute_pod],
    ["SU", link.planning_unit?.split("/").at(-1)],
    [
      c("标称线速", "Nominal line rate"),
      link.planning_line_rate_bps
        ? `${link.planning_line_rate_bps / 1e9} Gb/s`
        : null,
    ],
    [
      c("参考 GPU / NIC", "Reference GPU / NIC"),
      affinity ? `GPU ${affinity.gpu_slot} · ${affinity.nic_label}` : null,
    ],
    [
      c("光组件规格", "Optical assembly"),
      assembly ? `${assembly.standard_length_mm / 1000} m` : null,
    ],
  ].filter(([, value]) => !!value);
  if (!fields.length) return null;
  return (
    <dl className="fabric-connection-plan">
      {fields.map(([label, value]) => (
        <div key={label}>
          <dt>{label}</dt>
          <dd>{value}</dd>
        </div>
      ))}
    </dl>
  );
}

export function NetworkNeighborhood({
  assetId,
  source,
  scope,
  set,
  back,
  open,
}: {
  assetId: string;
  source: QuerySource;
  scope: Pick<
    MemberQuery,
    "atlas_plane" | "atlas_pod" | "atlas_rail" | "atlas_unit"
  >;
  set: SetView;
  back: () => void;
  open: (asset: string) => void;
}) {
  const c = useEngineeringCopy();
  const cursor = source.params.get("atlas_neighbor_cursor") ?? undefined;
  const result = useConnections(source, {
    view: "atlas_neighbors",
    asset_id: assetId,
    detail: "summary",
    ...scope,
    limit: 16,
    cursor,
  });
  const [peerId, setPeer] = useState<string>();
  const [connection, setConnection] = useState<string>();
  const { focus, peers } = useMemo(
    () => graphMembers(assetId, result.data?.items ?? []),
    [assetId, result.data?.items],
  );
  const name = focus?.display_name ?? c("设备邻接", "Device neighbors");
  const selected = peers.find((peer) => peer.asset.asset_id === peerId);
  const displayed = selected?.links ?? result.data?.items ?? [];
  const detail = displayed.find(
    (item) => item.connection.connection_id === connection,
  );
  const viewport = useRef<HTMLDivElement>(null);
  const [flow, setFlow] = useState<ReactFlowInstance>();
  useLayoutEffect(() => {
    if (!flow || !viewport.current) return;
    const observer = new ResizeObserver(() => {
      void flow.fitView(topologyFit);
    });
    observer.observe(viewport.current);
    return () => observer.disconnect();
  }, [flow]);
  const switches = peers.filter(isSwitch);
  const devices = peers.filter((peer) => !isSwitch(peer));
  const mixed = switches.length > 0 && devices.length > 0;
  const middle = Math.ceil(peers.length / 2);
  const lane = mixed
    ? [devices, switches]
    : [peers.slice(0, middle), peers.slice(middle)];
  const rows = Math.max(...lane.map((list) => list.length), 1);
  const placed = lane.flatMap((list, column) =>
    list.map((peer, i) => ({
      ...peer,
      slot: i,
      left: column === 0,
      y: (i + (rows - list.length) / 2) * 66,
    })),
  );
  const nodes: Node[] = [
    {
      id: assetId,
      position: { x: 280, y: (rows - 1) * 33 },
      type: "center",
      data: {
        label: name,
        leftCount: lane[0].length,
        rightCount: lane[1].length,
      },
      className: "fabric-neighbor-center",
      width: 204,
    },
    ...placed.map(({ asset, left, y }): Node => ({
      id: asset.asset_id,
      position: {
        x: left ? 0 : 568,
        y,
      },
      targetPosition: left ? Position.Right : Position.Left,
      data: { label: asset.display_name },
      selected: asset.asset_id === peerId,
      width: 195,
    })),
  ];
  const edges: Edge[] = placed.map(({ asset, links, left, slot }) => ({
    id: asset.asset_id,
    source: assetId,
    sourceHandle: `${left ? Position.Left : Position.Right}:${slot}`,
    target: asset.asset_id,
    type: "default",
    ariaLabel: `${asset.display_name} · ${links.length}`,
    animated: false,
    style: {
      stroke:
        !peerId || peerId === asset.asset_id
          ? "var(--primary)"
          : "var(--border)",
      strokeWidth: peerId === asset.asset_id ? 2 : 1.35,
    },
  }));
  const select = (id: string) => {
    setPeer(id === assetId ? undefined : id);
    setConnection(undefined);
  };
  return (
    <section
      className="fabric-neighborhood"
      aria-label={c("设备邻接", "Device neighbors")}
    >
      <header className="fabric-neighborhood-header">
        <Button size="sm" variant="ghost" onClick={back}>
          <ArrowLeft className="size-4" />
          {c("返回架构", "Back to architecture")}
        </Button>
        <div className="min-w-0 truncate font-semibold" title={name}>
          {name}
        </div>
        {result.data && (
          <span className="text-xs text-muted-foreground">
            {result.data.coverage.total} {c("条端接", "links")}
          </span>
        )}
      </header>
      <QueryState query={result} />
      {result.data && (
        <div className="fabric-neighborhood-body">
          {peers.length > 0 ? (
            <div
              ref={viewport}
              className="fabric-neighbor-flow"
              aria-label={c("实际设备与对端", "Actual devices and their peers")}
            >
              <ReactFlow
                key={cursor ?? assetId}
                nodeTypes={neighborNodeTypes}
                nodes={nodes}
                edges={edges}
                fitView
                fitViewOptions={topologyFit}
                onInit={setFlow}
                minZoom={0.25}
                nodesDraggable={false}
                nodesConnectable={false}
                elementsSelectable={false}
                onNodeClick={(_, node) => select(node.id)}
                onEdgeClick={(_, edge) => select(edge.target)}
                onPaneClick={() => select(assetId)}
                zoomOnScroll={false}
                panOnScroll
                panOnDrag
                onNodeDoubleClick={(_, node) => {
                  if (node.id !== assetId) open(node.id);
                }}
              >
                <Background gap={18} />
              </ReactFlow>
            </div>
          ) : (
            <div className="atlas-empty">
              <Network className="size-4" />
              {c("当前范围没有对端设备", "No peer devices in this scope")}
            </div>
          )}
          <aside className="fabric-neighbor-detail">
            <header>
              <strong>
                {selected?.asset.display_name ??
                  c("当前页端接", "Links on this page")}
              </strong>
              {selected && (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => open(selected.asset.asset_id)}
                >
                  {c("查看邻接", "View neighbors")}{" "}
                  <ChevronRight className="size-4" />
                </Button>
              )}
            </header>
            {detail ? (
              <>
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() => setConnection(undefined)}
                >
                  <ArrowLeft className="size-4" />
                  {c("全部端接", "All links")}
                </Button>
                <EndpointPairs items={[detail]} set={set} />
                <ConnectionPlan member={detail} />
              </>
            ) : (
              displayed.map((m) => {
                const a = m.asset_a?.asset_id === assetId;
                const other = a ? m.asset_b : m.asset_a;
                const localPort = (a ? m.endpoint_a : m.endpoint_b)?.name;
                const remotePort = (a ? m.endpoint_b : m.endpoint_a)?.name;
                return (
                  <Button
                    key={m.connection.connection_id}
                    variant="ghost"
                    className="atlas-device"
                    onClick={() => setConnection(m.connection.connection_id)}
                  >
                    <span className="min-w-0">
                      <strong>
                        {other?.display_name ??
                          c("对端未登记", "Unregistered peer")}
                      </strong>
                      <small>
                        {localPort ?? "—"} ↔ {remotePort ?? "—"}
                        {m.connection.planning_plane
                          ? ` · ${m.connection.planning_plane}`
                          : ""}
                      </small>
                    </span>
                    <ChevronRight className="size-4 shrink-0" />
                  </Button>
                );
              })
            )}
            <Pager
              name="atlas_neighbor_cursor"
              more={result.data.has_more}
              cursor={result.data.next_cursor}
              set={(updates) => {
                setPeer(undefined);
                setConnection(undefined);
                set(updates);
              }}
            />
          </aside>
        </div>
      )}
    </section>
  );
}
