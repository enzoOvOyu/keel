import { useTranslation } from "react-i18next";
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
      <div className="grid grid-cols-[minmax(0,1fr)_minmax(58px,22%)_minmax(0,1fr)] gap-x-4 border-b pb-2 text-xs font-medium">
        <span className="text-right">A</span>
        <span className="text-center">Connection</span>
        <span>B</span>
      </div>
      {items.map((m) => (
        <div
          key={m.connection.connection_id}
          className="grid grid-cols-[minmax(0,1fr)_minmax(58px,22%)_minmax(0,1fr)] items-center gap-x-4 border-b py-2"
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
