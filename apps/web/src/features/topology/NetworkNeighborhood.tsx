import "@xyflow/react/dist/style.css";
import { useLayoutEffect, useRef, useState } from "react";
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
type Neighbor = S["TopologyAtlasPeer"];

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
const isSwitch = (peer: Neighbor) =>
  ["core", "spine", "edge", "switches"].includes(peer.tier);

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
    view: "atlas_peers",
    asset_id: assetId,
    detail: "summary",
    ...scope,
    limit: 16,
    cursor,
  });
  const [peerId, setPeer] = useState<string>();
  const [connection, setConnection] = useState<string>();
  const linkCursor = source.params.get("atlas_peer_link_cursor") ?? undefined;
  const peers = result.data?.atlas_peers ?? [];
  const name =
    result.data?.atlas_focus_name ?? c("设备邻接", "Device neighbors");
  const selected = peers.find((peer) => peer.asset_id === peerId);
  const members = useConnections(
    source,
    {
      view: "atlas_neighbors",
      asset_id: assetId,
      peer_asset_id: selected?.asset_id,
      detail: "summary",
      ...scope,
      limit: 16,
      cursor: linkCursor,
    },
    !!selected,
  );
  const detail = members.data?.items.find(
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
    ...placed.map(({ asset_id, name, connection_count, left, y }): Node => ({
      id: asset_id,
      position: {
        x: left ? 0 : 568,
        y,
      },
      targetPosition: left ? Position.Right : Position.Left,
      data: { label: `${name}  ·  ${connection_count}` },
      selected: asset_id === peerId,
      width: 195,
    })),
  ];
  const edges: Edge[] = placed.map(
    ({ asset_id, name, connection_count, complete_count, left, slot }) => ({
      id: asset_id,
      source: assetId,
      sourceHandle: `${left ? Position.Left : Position.Right}:${slot}`,
      target: asset_id,
      type: "default",
      ariaLabel: `${name} · ${connection_count}`,
      animated: false,
      style: {
        stroke:
          !peerId || peerId === asset_id ? "var(--primary)" : "var(--border)",
        strokeWidth: peerId === asset_id ? 2 : 1.35,
        strokeDasharray: complete_count < connection_count ? "4 3" : undefined,
      },
    }),
  );
  const select = (id: string) => {
    setPeer(id === assetId ? undefined : id);
    setConnection(undefined);
    if (linkCursor) set({ atlas_peer_link_cursor: null });
  };
  return (
    <section
      className="fabric-neighborhood"
      aria-label={c("设备邻接", "Device neighbors")}
    >
      <header className="fabric-neighborhood-header">
        <Button size="sm" variant="ghost" onClick={back}>
          <ArrowLeft className="size-4" />
          {c("收起邻接", "Close neighbors")}
        </Button>
        <div className="min-w-0 truncate font-semibold" title={name}>
          {name}
        </div>
        {result.data && (
          <span className="text-xs text-muted-foreground">
            {result.data.coverage.total} {c("台对端设备", "peers")} ·{" "}
            {result.data.atlas_connection_total ?? 0} {c("条端接", "links")}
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
              <strong>{selected?.name ?? c("对端设备", "Peer devices")}</strong>
              {selected && (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => open(selected.asset_id)}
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
            ) : selected ? (
              <>
                <div className="atlas-inspector-controls">
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={() => select(assetId)}
                  >
                    <ArrowLeft className="size-4" />
                    {c("全部对端", "All peers")}
                  </Button>
                  <span>
                    {selected.connection_count} {c("条端接", "links")}
                  </span>
                </div>
                <QueryState query={members} />
                {members.data?.items.map((m) => {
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
                })}
                <Pager
                  name="atlas_peer_link_cursor"
                  more={!!members.data?.has_more}
                  cursor={members.data?.next_cursor ?? null}
                  set={set}
                />
              </>
            ) : (
              <>
                {peers.map((peer) => (
                  <Button
                    variant="ghost"
                    className="atlas-device"
                    key={peer.asset_id}
                    onClick={() => select(peer.asset_id)}
                  >
                    <span className="min-w-0">
                      <strong>{peer.name}</strong>
                      <small>
                        {peer.role || peer.tier} · {peer.connection_count}{" "}
                        {c("条端接", "links")}
                      </small>
                    </span>
                    <ChevronRight className="size-4 shrink-0" />
                  </Button>
                ))}
                <Pager
                  name="atlas_neighbor_cursor"
                  more={result.data.has_more}
                  cursor={result.data.next_cursor}
                  set={(updates) => {
                    setPeer(undefined);
                    setConnection(undefined);
                    set({ ...updates, atlas_peer_link_cursor: null });
                  }}
                />
              </>
            )}
          </aside>
        </div>
      )}
    </section>
  );
}
