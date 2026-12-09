import { useState } from "react";
import { useQueries } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { planningHeaders } from "./interactive-api";
import { ArrowUpRight, Network } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import { Skeleton } from "@keel/ui/components/skeleton";
import { ErrorNotice } from "../admin/common";
import { recordRows, usePlanningRecords, useReviewText, type PlanningSolution } from "./planning-review-data";

const planes = ["compute", "management", "storage", "oob"] as const;

export function PlanningNetworkCanvas({ plan, generation, solution, deviceGroups, onOpen }: {
  plan: string;
  generation: string;
  solution: PlanningSolution;
  deviceGroups: NonNullable<PlanningSolution["effective_device_groups"]>;
  onOpen: (group: string, plane: string) => void;
}) {
  const { w, name } = useReviewText();
  const [plane, setPlane] = useState("");
  const result = usePlanningRecords(plan, generation, solution.solution_key, "connection_group", plane ? { plane } : {});
  const rows = recordRows(result.data?.pages);
  const groups = new Map(deviceGroups.map(group => [group.group_key, group]));
  // Earlier local API builds omit the endpoint group labels for reference lanes.
  // Read one member only for the affected visible groups and recover its exact allocated keys.
  const unnamed = solution.reference_connection_count ? rows.filter(row => !row.endpoint_a_group || !row.endpoint_b_group) : [];
  const samples = useQueries({ queries: unnamed.map(row => ({
    queryKey: ["planning-canvas-reference-sample", plan, generation, solution.solution_key, row.record_key],
    staleTime: Infinity,
    queryFn: async ({ signal }: { signal: AbortSignal }) => unwrap(await api.GET(
      "/kickoff/interactive/plans/{planId}/generations/{generationId}/records",
      { signal, params: { header: planningHeaders(), path: { planId: plan, generationId: generation },
        query: { solution: solution.solution_key, kind: "connection", group: row.group_key ?? row.record_key, limit: 1 } } },
    )).items[0]?.reference_circuit,
  })) });
  const sampled = new Map(unnamed.map((row, index) => [row.record_key, samples[index]]));
  const deviceGroup = (key?: string) => {
    if (!key) return undefined;
    const root = key.split("/", 1)[0];
    const group = root.replace(/-\d+$/, "");
    return groups.has(group) ? group : undefined;
  };
  const label = (key?: string | null) => {
    const group = key && groups.get(key);
    return group ? group.model_description || key : key || w("未分组", "Ungrouped");
  };
  const planeLabel = (value: string) => ({
    compute: w("计算 · 东西向", "Compute · east–west"),
    management: w("带内 · 南北向", "In-band · north–south"),
    storage: w("存储", "Storage"),
    oob: w("带外", "Out-of-band"),
  })[value] ?? name(value);
  const lanes = [...new Set([...planes, ...rows.map(row => row.plane || "other")])];
  return (
    <section className="min-w-0 bg-muted/15" aria-label={w("当前候选网络画布", "Selected design network canvas")}>
      <header className="flex flex-wrap items-center justify-between gap-2 border-b bg-card px-4 py-3">
        <h3 className="flex items-center gap-2 font-medium">
          <Network className="size-4 text-primary" aria-hidden="true" />
          {w("网络连接", "Network connections")}
        </h3>
        <div className="flex flex-wrap gap-1">
          {["", ...lanes.filter(key => key !== "other")].map(key => <Button key={key} size="sm" type="button"
            variant={key === plane ? "secondary" : "ghost"} aria-pressed={key === plane} onClick={() => setPlane(key)}>
            {key ? planeLabel(key) : w("全部", "All")}
          </Button>)}
        </div>
      </header>
      <div className="max-h-[28rem] overflow-auto px-4 py-3">
        {result.isPending ? <Skeleton className="h-28" /> : result.error ? <ErrorNotice error={result.error} /> :
          !rows.length ? <p className="py-6 text-sm text-muted-foreground">{w("本范围没有已生成的端接记录。", "No generated connections in this scope.")}</p> :
          lanes.map(key => {
            const members = rows.filter(row => row.plane === key || (key === "other" && !row.plane));
            if (!members.length) return null;
            return <section key={key} className="border-b pb-2 last:border-b-0">
              <h4 className="py-2 text-xs font-semibold text-muted-foreground">{planeLabel(key)}</h4>
              <div className="grid gap-1">
                {members.map(edge => {
                  const sample = sampled.get(edge.record_key);
                  const a = edge.endpoint_a_group || deviceGroup(sample?.data?.device_key_a);
                  const b = edge.endpoint_b_group || deviceGroup(sample?.data?.device_key_b);
                  const labelA = a ? label(a) : sample?.data?.device_a || label(a);
                  const labelB = b ? label(b) : sample?.data?.device_b || label(b);
                  const roles = [a,b].map(key => key ? groups.get(key)?.role : undefined);
                  const segment = key !== "compute" ? "" : roles.includes("super_spine") ? "Spine → SuperSpine" : roles.includes("spine") ? "Leaf → Spine" : roles.includes("leaf") ? w("主机接入","Host access") : "";
                  const sourceRole = a && groups.get(a)?.role;
                  const targetRole = b && groups.get(b)?.role;
                  const roleChoice = solution.compute_reference_choices?.flatMap(g => g.choices).find(choice =>
                    choice.hgx_ncp_sizing && solution.effective_network_requirements?.some(req => req.compute_architecture_id === choice.architecture_id) &&
                    [a,b].every(group => choice.device_groups?.some(device => device.group_key === group)));
                  const rate = key === "compute" && roleChoice?.hgx_ncp_sizing?.lane_gbps;
                  return <button key={edge.record_key} type="button"
                    className="group grid w-full grid-cols-[minmax(0,1fr)_minmax(5rem,0.65fr)_minmax(0,1fr)] items-center gap-2 rounded-md py-1.5 text-left text-sm hover:bg-accent/40 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    onClick={() => onOpen(edge.group_key ?? edge.record_key, key === "other" ? "" : key)}>
                    <span className="min-w-0 rounded border bg-card px-2 py-1.5">
                      <span className="block truncate font-medium" title={labelA}>{labelA}</span>
                      <span className="block truncate text-xs text-muted-foreground">{a !== labelA ? a : sourceRole && name(sourceRole)}</span>
                    </span>
                    <span className="relative grid place-items-center px-1">
                      <span aria-hidden="true" className="absolute inset-x-0 top-1/2 border-t border-primary/40" />
                      <span className="z-10 inline-flex items-center gap-1 rounded border bg-card px-1.5 text-xs tabular-nums">
                        {segment} {edge.quantity?.toLocaleString()}{rate ? ` × ${rate}G` : ""} <ArrowUpRight className="size-3 text-primary" aria-hidden="true" />
                      </span>
                    </span>
                    <span className="min-w-0 rounded border bg-card px-2 py-1.5">
                      <span className="block truncate font-medium" title={labelB}>{labelB}</span>
                      <span className="block truncate text-xs text-muted-foreground">{b !== labelB ? b : targetRole && name(targetRole)}</span>
                    </span>
                  </button>;
                })}
              </div>
            </section>;
          })}
        {result.hasNextPage && <Button type="button" size="sm" variant="outline" className="mt-3"
          disabled={result.isFetchingNextPage} onClick={() => void result.fetchNextPage()}>
          {w("加载更多分组", "Load more groups")}
        </Button>}
      </div>
      <footer className="flex flex-wrap gap-x-4 gap-y-1 border-t bg-card px-4 py-2 text-xs text-muted-foreground">
        <span>{w("已生成端接", "Planned connections")} {solution.connection_count.toLocaleString()}</span>
        {!!solution.reference_connection_count && <span className="text-warning">
          {w("计算网逻辑 Lane", "Compute fabric logical lanes")} {solution.reference_connection_count.toLocaleString()}
        </span>}
        <span>{w("线旁数字为记录数。点击查看双端。", "Labels count records. Select a link to inspect its endpoints.")}</span>
      </footer>
    </section>
  );
}
