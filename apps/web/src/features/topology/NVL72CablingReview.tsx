import { useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Choice, type SetView } from "./shared";
import { useConnections, type S } from "./query";
import { type QuerySource, useEngineeringCopy } from "./CablingTraceShared";
import { assemblyMembers, nvl72Systems, type RackNode } from "./rack-scale";
import {
  NVL72Connections,
  NVL72ConnectionMembers,
  nvl72Groups,
} from "./NVL72Connections";
import { QueryState } from "./QueryShared";

export function NVL72CablingReview({
  source,
  set,
}: {
  source: QuerySource;
  set: SetView;
}) {
  const c = useEngineeringCopy(),
    p = source.params;
  const rack = p.get("nvl_rack") ?? "",
    systemId = p.get("nvl_system_id") ?? "";
  const detail = useQuery({
    queryKey: [...source.key, "nvl72-review-members", rack],
    enabled: source.enabled && !!rack && !!systemId,
    retry: false,
    queryFn: async ({ signal }) => {
      const devices: RackNode[] = [];
      let cursor: string | undefined;
      do {
        const page = unwrap(
          await api.GET("/topology/racks/{rack_id}/detail", {
            signal,
            params: {
              path: { rack_id: rack },
              query: {
                ...source.source,
                view: "placements",
                detail: "summary",
                limit: 100,
                cursor,
              },
            },
          }),
        );
        devices.push(...page.devices);
        cursor = page.has_more ? (page.next_cursor ?? undefined) : undefined;
      } while (cursor);
      return devices;
    },
  });
  const system = nvl72Systems(detail.data ?? []).find(
    (n) => n.asset.asset_id === systemId,
  );
  const members = assemblyMembers(detail.data ?? [], systemId);
  const missingAssembly =
    source.source.stage === "planning" && members.length === 0;
  const owner = members.find((n) => n.asset.asset_id === p.get("nvl_owner"));
  const name = p.get("nvl_group");
  const group =
    name && Object.hasOwn(nvl72Groups, name)
      ? (name as S["TopologyNvl72Group"])
      : undefined;
  const query = {
    root_id: rack,
    nvl72_system_id: systemId,
    asset_id: owner?.asset.asset_id,
    view: "nvl72" as const,
    detail: "summary" as const,
  };
  const summary = useConnections(source, query, !!system);
  const records = useConnections(
    source,
    {
      ...query,
      nvl72_group: group,
      limit: 12,
      cursor: p.get("nvl_cursor") ?? undefined,
    },
    !!system && !!group,
  );
  if (!system)
    return detail.data ? (
      <p className="topo-surface p-3 text-sm">
        {c(
          "当前固定快照中未找到该整柜系统。",
          "This rack-scale system is absent from the selected revision.",
        )}
      </p>
    ) : (
      <QueryState query={detail} />
    );
  return (
    <section
      className="topo-surface overflow-hidden"
      data-testid="nvl72-cabling-review"
    >
      <header className="flex flex-wrap items-center gap-3 border-b p-3">
        <b className="text-sm">
          {system.asset.display_name} ·{" "}
          {c("整柜配线核查", "Rack cabling review")}
        </b>
        <Choice
          label={c("整柜或成员", "System or member")}
          value={owner?.asset.asset_id ?? systemId}
          options={[
            { id: systemId, label: c("整柜", "Whole system") },
            ...members.map((n) => ({
              id: n.asset.asset_id,
              label: n.asset.display_name,
            })),
          ]}
          onChange={(nvl_owner) =>
            set({
              nvl_owner: nvl_owner === systemId ? null : nvl_owner,
              nvl_cursor: null,
              selected: null,
            })
          }
        />
        <Button
          size="sm"
          variant="outline"
          onClick={() =>
            set({
              view: "racks",
              rack,
              mode: "rear",
              selected: owner?.asset.asset_id ?? systemId,
              selected_kind: "asset",
              owner: owner?.asset.asset_id ?? systemId,
            })
          }
        >
          {c("打开机柜", "Open rack")}
        </Button>
        <Button
          size="sm"
          variant="ghost"
          onClick={() =>
            set({
              nvl_rack: null,
              nvl_system_id: null,
              nvl_group: null,
              nvl_owner: null,
              nvl_cursor: null,
            })
          }
        >
          {c("关闭核查", "Close review")}
        </Button>
      </header>
      {missingAssembly && summary.data?.coverage.total === 0 ? (
        <div className="flex flex-wrap items-center justify-between gap-2 border-b p-3 text-xs text-muted-foreground">
          <span>
            {c(
              "当前快照缺少整柜装配关系，可核查机柜范围内的已有端接。",
              "Assembly relationships are missing from this snapshot. Review the recorded connections in this rack.",
            )}
          </span>
          <Button
            size="sm"
            variant="outline"
            onClick={() =>
              set({
                root: rack,
                nvl_rack: null,
                nvl_system_id: null,
                nvl_group: null,
                nvl_owner: null,
                nvl_cursor: null,
                network: null,
                member: null,
                member_cursor: null,
                selected: null,
                owner: null,
                port: null,
              })
            }
          >
            {c("查看机柜端接", "View connections in this rack")}
          </Button>
        </div>
      ) : (
        <NVL72Connections
          zh={c("中", "en") === "中"}
          summary={summary}
          group={group}
          scopeName={owner?.asset.display_name}
          onResetScope={() => set({ nvl_owner: null, nvl_cursor: null })}
          onGroup={(nvl_group) => set({ nvl_group, nvl_cursor: null })}
        />
      )}
      {group && (
        <NVL72ConnectionMembers
          zh={c("中", "en") === "中"}
          group={group}
          members={records}
          owner={owner?.asset.asset_id ?? systemId}
          localIds={new Set(members.map((n) => n.asset.asset_id))}
          selected={p.get("selected")}
          onPage={(nvl_cursor) => set({ nvl_cursor })}
          onSelect={(selected, asset, port) =>
            set({
              view: "racks",
              rack,
              mode: "rear",
              selected,
              selected_kind: "connection",
              owner: asset,
              port: port ?? null,
              rack_tab: "cabling",
            })
          }
        />
      )}
      <p className="px-4 py-2 text-xs text-muted-foreground">
        {c(
          "分组来自固定快照已登记端接；未登记 NVLink 端接不生成路径。",
          "Groups use recorded terminations in this revision; undocumented NVLink connections do not generate paths.",
        )}
      </p>
    </section>
  );
}
