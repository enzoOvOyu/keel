import { ArrowDown, Cable } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import type { S } from "./query";
import { QueryState } from "./QueryShared";
import type { useConnections } from "./query";

type Group = S["TopologyNvl72Group"];
type Result = ReturnType<typeof useConnections>;
export const nvl72Groups: Record<Group, [string, string]> = {
  compute_pa: ["计算网 PA", "Compute PA"],
  compute_pb: ["计算网 PB", "Compute PB"],
  compute: ["计算网", "Compute"],
  north_south: ["南北向", "North–south"],
  oob: ["带外管理", "Out-of-band"],
  power_management: ["电源管理", "Power management"],
  unclassified: ["待分类", "Unclassified"],
};

export function NVL72Connections({
  summary,
  group,
  onGroup,
  scopeName,
  onResetScope,
  zh,
}: {
  summary: Result;
  group?: Group;
  onGroup: (group: Group | null) => void;
  scopeName?: string;
  onResetScope: () => void;
  zh: boolean;
}) {
  const w = (a: string, b: string) => (zh ? a : b);
  const groupCounts = summary.data?.nvl72_groups ?? [];
  const totals = groupCounts.reduce(
    (a, b) => ({
      internal: a.internal + b.internal,
      external: a.external + b.external,
      unresolved: a.unresolved + b.unknown + b.incomplete,
    }),
    { internal: 0, external: 0, unresolved: 0 },
  );
  return (
    <section
      aria-label={w("整柜配线", "Rack cabling")}
      className="shrink-0 border-b px-4 py-3"
    >
      {summary.data ? (
        <>
          <div className="mb-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-sm">
            <span className="flex items-center gap-2 font-medium">
              <Cable className="size-4" />
              {w("配线", "Cabling")}
            </span>
            <span>
              <b>{totals.external}</b> {w("出柜", "external")}
            </span>
            <span>
              <b>{totals.internal}</b> {w("同柜", "same rack")}
            </span>
            {scopeName && (
              <div className="ml-auto flex min-w-0 items-center gap-2">
                <span className="max-w-56 truncate" title={scopeName}>
                  {scopeName}
                </span>
                <Button variant="ghost" size="sm" onClick={onResetScope}>
                  {w("看全柜", "Show whole rack")}
                </Button>
              </div>
            )}
            {totals.unresolved > 0 && (
              <span className="text-warning">
                <b>{totals.unresolved}</b>{" "}
                {w(
                  "对端位置或端点待核对",
                  "remote location or endpoint to review",
                )}
              </span>
            )}
          </div>
          <div
            className="flex flex-wrap gap-2"
            aria-label={w("配线分组", "Cabling groups")}
          >
            {(Object.keys(nvl72Groups) as Group[]).map((id) => {
              const row = groupCounts.find((g) => g.group === id);
              return (
                row && (
                  <Button
                    key={id}
                    size="sm"
                    variant={group === id ? "secondary" : "outline"}
                    aria-pressed={group === id}
                    onClick={() => onGroup(group === id ? null : id)}
                  >
                    {w(...nvl72Groups[id])}{" "}
                    <b>
                      {row.internal +
                        row.external +
                        row.unknown +
                        row.incomplete}
                    </b>
                  </Button>
                )
              );
            })}
          </div>
        </>
      ) : (
        <QueryState query={summary} />
      )}
    </section>
  );
}

export function NVL72ConnectionMembers({
  members,
  group,
  onPage,
  owner,
  localIds,
  selected,
  onSelect,
  zh,
}: {
  members: Result;
  group: Group;
  onPage: (cursor: string | null) => void;
  owner: string;
  localIds: ReadonlySet<string>;
  selected: string | null;
  onSelect: (id: string, owner: string, port?: string) => void;
  zh: boolean;
}) {
  const w = (a: string, b: string) => (zh ? a : b);
  return (
    <section
      aria-label={w("分组端接清单", "Group connection members")}
      className="min-w-0 space-y-2 border-b bg-surface p-3"
    >
      <h4 className="text-sm font-semibold">{w(...nvl72Groups[group])}</h4>
      {members.data ? (
        <>
          <ul className="max-h-48 divide-y overflow-auto rounded-md border">
            {members.data.items.map((m) => {
              const a = m.endpoint_a;
              const b = m.endpoint_b;
              const id = m.connection.connection_id;
              const focus =
                b &&
                (b.owner_asset_id === owner ||
                  ((!a || !localIds.has(a.owner_asset_id)) &&
                    localIds.has(b.owner_asset_id)))
                  ? b
                  : (a ?? b);
              const local = focus === b ? b : a;
              const remote = focus === b ? a : b;
              const localName =
                focus === b ? m.asset_b?.display_name : m.asset_a?.display_name;
              const remoteName =
                focus === b ? m.asset_a?.display_name : m.asset_b?.display_name;
              const cable = m.cable;
              return (
                <li key={id}>
                  <button
                    type="button"
                    aria-pressed={selected === id}
                    className="grid w-full gap-1 px-3 py-2 text-left text-sm hover:bg-muted focus-visible:outline-ring aria-pressed:bg-accent"
                    onClick={() =>
                      onSelect(
                        id,
                        focus?.owner_asset_id ?? owner,
                        focus?.port_id,
                      )
                    }
                  >
                    <span className="break-words font-medium">
                      {localName} / {local?.name ?? "—"} ↔{" "}
                      {remoteName ?? w("对端未知", "Unknown endpoint")} /{" "}
                      {remote?.name ?? "—"}
                    </span>
                    <span className="text-xs text-muted-foreground">
                      {[
                        cable?.rated_speed_bps
                          ? `${cable.rated_speed_bps / 1e9} Gb/s`
                          : null,
                        cable?.part_number,
                        cable?.length_mm != null
                          ? `${cable.length_mm / 1000} m`
                          : null,
                      ]
                        .filter(Boolean)
                        .join(" · ") ||
                        w("线缆规格待补", "Cable specification pending")}
                    </span>
                  </button>
                </li>
              );
            })}
          </ul>
          <div className="flex items-center justify-between text-xs text-muted-foreground">
            <span>
              {members.data.coverage.total} {w("条端接", "connections")}
            </span>
            {members.data.next_cursor && (
              <Button
                size="sm"
                variant="ghost"
                onClick={() => onPage(members.data!.next_cursor!)}
              >
                <ArrowDown className="size-4" />
                {w("下一页", "Next page")}
              </Button>
            )}
          </div>
        </>
      ) : (
        <QueryState query={members} />
      )}
    </section>
  );
}
