import { useTranslation } from "react-i18next";
import {
  ReactFlow,
  Handle,
  Position,
  Background,
  Controls,
  type Node,
  type Edge,
  type NodeProps,
} from "@xyflow/react";
import { Button } from "@keel/ui/components/button";
import type { S } from "./query";
import type { SetView } from "./shared";
import {
  EndpointPurposes,
  PlannedConnectionFacts,
} from "./PlannedConnectionFacts";

function Endpoint({
  member,
  side,
  set,
}: {
  member: S["TopologyConnectionMember"];
  side: "a" | "b";
  set: SetView;
}) {
  const { t } = useTranslation();
  const asset = member[`asset_${side}`],
    port = member[`endpoint_${side}`];
  return (
    <div className={`min-w-0 ${side === "a" ? "text-right" : "text-left"}`}>
      <Button
        variant="link"
        className="h-auto max-w-full truncate p-0 text-sm"
        disabled={!asset}
        onClick={() =>
          set({ selected: asset!.asset_id, selected_kind: "asset" })
        }
      >
        {asset?.display_name ?? t("network.unknownEndpoint")}
      </Button>
      <div>
        <Button
          variant="ghost"
          className="h-auto max-w-full truncate px-0 text-xs text-muted-foreground"
          disabled={!port}
          onClick={() =>
            set({ selected: port!.port_id, selected_kind: "port" })
          }
        >
          {port?.name ?? t("network.unknownEndpoint")}
        </Button>
      </div>
      <EndpointPurposes connection={member.connection} side={side} />
      {port?.component_display_name && (
        <div className="truncate text-xs text-muted-foreground">
          {port.component_display_name}
        </div>
      )}
      {port?.ib_port_guid && (
        <div className="font-mono text-xs text-muted-foreground">
          GUID {port.ib_port_guid}
        </div>
      )}
    </div>
  );
}
export function EndpointPairs({
  items,
  set,
}: {
  items: S["TopologyConnectionMember"][];
  set: SetView;
}) {
  const { t } = useTranslation();
  return (
    <div className="px-4 py-3">
      <p className="mb-2 text-xs text-muted-foreground">
        {t("network.pairLegend")}
      </p>
      <div className="grid grid-cols-[minmax(0,1fr)_140px_minmax(0,1fr)] gap-x-4 border-b pb-2 text-xs font-medium">
        <span className="text-right">A</span>
        <span className="text-center">Connection</span>
        <span>B</span>
      </div>
      {items.map((m) => (
        <div
          key={m.connection.connection_id}
          className="grid grid-cols-[minmax(0,1fr)_140px_minmax(0,1fr)] items-center gap-x-4 border-b py-2"
        >
          <Endpoint member={m} side="a" set={set} />
          <div className="min-w-0">
            <Button
              variant="ghost"
              className="h-auto w-full flex-col gap-1 whitespace-normal px-1"
              title={m.connection.connection_id}
              onClick={() =>
                set({
                  selected: m.connection.connection_id,
                  selected_kind: "connection",
                })
              }
            >
              <span
                className={`block w-full border-t-2 ${m.integrity === "complete" ? "border-primary" : "border-warning border-dashed"}`}
              />
              <span className="text-xs text-muted-foreground">
                {t(`network.${m.connection.fact_state}`)} ·{" "}
                {m.cable?.media_type && m.cable.media_type !== "unknown"
                  ? m.cable.media_type
                  : t("network.missing")}
              </span>
            </Button>
            <PlannedConnectionFacts member={m} />
          </div>
          <Endpoint member={m} side="b" set={set} />
        </div>
      ))}
    </div>
  );
}

type EndpointData = {
  name: string;
  portName: string;
  assetId: string | null;
  portId: string | null;
  side: "a" | "b";
  set: SetView;
};
function EndpointNode({ data }: NodeProps<Node<EndpointData>>) {
  const { t } = useTranslation();
  return (
    <div className="w-52 rounded-md border bg-surface px-3 py-2">
      <Handle
        type={data.side === "a" ? "source" : "target"}
        position={data.side === "a" ? Position.Right : Position.Left}
      />
      <Button
        variant="link"
        className="h-auto max-w-full truncate p-0"
        disabled={!data.assetId}
        onClick={() =>
          data.set({ selected: data.assetId, selected_kind: "asset" })
        }
      >
        {data.name}
      </Button>
      <div>
        <Button
          variant="ghost"
          className="h-auto max-w-full truncate px-0 text-xs text-muted-foreground"
          disabled={!data.portId}
          onClick={() =>
            data.set({ selected: data.portId, selected_kind: "port" })
          }
        >
          {data.portName || t("network.unknownEndpoint")}
        </Button>
      </div>
    </div>
  );
}
const memberNodeTypes = { endpoint: EndpointNode };
export function MemberLinks({
  items,
  set,
}: {
  items: S["TopologyConnectionMember"][];
  set: SetView;
}) {
  const { t } = useTranslation();
  const nodes: Node[] = [];

  const endpointId = (m: S["TopologyConnectionMember"], side: "a" | "b") =>
    `${side}:${m.connection.connection_id}:${m[`endpoint_${side}`]?.port_id ?? "missing"}`;
  for (const [row, m] of items.entries())
    for (const side of ["a", "b"] as const) {
      const id = endpointId(m, side);
      const asset = m[`asset_${side}`],
        port = m[`endpoint_${side}`];
      nodes.push({
        id,
        type: "endpoint",
        position: { x: side === "a" ? 0 : 560, y: row * 88 },
        data: {
          name: asset?.display_name ?? t("network.unknownEndpoint"),
          portName: port?.name ?? "",
          assetId: asset?.asset_id ?? null,
          portId: port?.port_id ?? null,
          side,
          set,
        },
      });
    }
  const edges: Edge[] = items.map((m) => ({
    id: m.connection.connection_id,
    source: endpointId(m, "a"),
    target: endpointId(m, "b"),
    type: "straight",
    style: {
      stroke: m.integrity === "complete" ? "var(--primary)" : "var(--warning)",
      strokeDasharray:
        m.integrity !== "complete" || m.connection.fact_state === "planned"
          ? "8 4"
          : m.connection.fact_state === "expected"
            ? "2 5"
            : undefined,
    },
    label: t(`network.${m.connection.fact_state}`),
    labelStyle: { fontSize: 12 },
    labelBgStyle: { fill: "var(--surface)" },
  }));
  return (
    <div className="h-full">
      <p className="px-4 py-2 text-xs text-muted-foreground">
        {t("network.pairLegend")}
      </p>
      <div className="h-[calc(100%-36px)]">
        <ReactFlow
          nodes={nodes}
          edges={edges}
          nodeTypes={memberNodeTypes}
          defaultViewport={{ x: 20, y: 20, zoom: 1 }}
          nodesDraggable={false}
          nodesConnectable={false}
          deleteKeyCode={null}
          minZoom={0.85}
          onEdgeClick={(_, e) =>
            set({ selected: e.id, selected_kind: "connection" })
          }
        >
          <Background gap={24} color="var(--border)" />
          <Controls showInteractive={false} />
        </ReactFlow>
      </div>
    </div>
  );
}
