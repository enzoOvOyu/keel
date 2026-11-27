import { useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Choice, type SetView } from "./shared";
import { Pager } from "./QueryShared";
import { useEngineeringCopy, type QuerySource } from "./CablingTraceShared";
import type { MatrixQuery, S } from "./query";

export const matrixAxes = [
  "server_switch",
  "su_device",
  "su_plane",
  "rail_leaf",
  "rack_rack",
  "server_leaf",
  "leaf_spine",
  "spine_core",
  "gpu_path",
  "fault_gpu",
  "rack_leaf",
  "port_pair",
] as const satisfies readonly NonNullable<MatrixQuery["axes"]>[];

export type CablingAxes = (typeof matrixAxes)[number];

export const matrixAxisLabels: Record<CablingAxes, [string, string]> = {
  server_switch: ["服务器 × 交换机", "Server × Switch"],
  su_device: ["SU × 设备", "SU × Device"],
  su_plane: ["SU × 平面", "SU × Plane"],
  rail_leaf: ["Rail × Leaf", "Rail × Leaf"],
  rack_rack: ["跨机柜", "Rack × Rack"],
  server_leaf: ["服务器 × Leaf", "Server × Leaf"],
  leaf_spine: ["Leaf × Spine", "Leaf × Spine"],
  spine_core: ["Spine × Core", "Spine × Core"],
  gpu_path: ["GPU × 网络路径", "GPU × Network path"],
  fault_gpu: ["故障点 × GPU", "Failure point × GPU"],
  rack_leaf: ["机柜 × Leaf", "Rack × Leaf"],
  port_pair: ["端口 × 端口", "Port × Port"],
};

export function MatrixDimensions({
  source,
  matrix,
  set,
  change,
  axes,
}: {
  source: QuerySource;
  matrix?: S["TopologyMatrix"];
  set: SetView;
  change: SetView;
  axes: CablingAxes;
}) {
  const c = useEngineeringCopy();
  const unit = source.params.get("matrix_su") ?? "";
  const plane = source.params.get("matrix_plane") ?? "";
  const rail = source.params.get("matrix_rail") ?? "";
  const cursor = source.params.get("matrix_su_cursor") ?? undefined;
  const units = useQuery({
    queryKey: [...source.key, "cabling-compute-units", cursor],
    enabled: source.enabled && source.source.stage === "planning",
    queryFn: async ({ signal }) => {
      const data = unwrap(
        await api.GET("/cmdb/revisions/{revisionId}/engineering", {
          params: {
            path: { revisionId: source.source.cmdb_revision_id },
            query: { section: "compute_units", limit: 100, cursor },
          },
          signal,
        }),
      );
      return data.section === "compute_units" ? data : undefined;
    },
    staleTime: 60_000,
    retry: false,
  });
  const unitItems = units.data?.items ?? [];
  const unitOptions = unitItems.map((item) => ({
    id: item.unit_id,
    label: [item.network_group, item.unit_key].filter(Boolean).join(" · "),
  }));
  if (unit && !unitOptions.some((item) => item.id === unit))
    unitOptions.push({ id: unit, label: c("当前 SU", "Selected SU") });
  const railOptions = [
    ...new Set([...(matrix?.rails ?? []), ...(rail ? [rail] : [])]),
  ];
  return (
    <div className="flex flex-wrap items-center gap-2">
      <Choice
        label={c("矩阵维度", "Matrix dimension")}
        value={axes}
        options={matrixAxes.map((id) => ({
          id,
          label: c(...matrixAxisLabels[id]),
        }))}
        onChange={(axes) => change({ axes })}
      />
      {(unitOptions.length > 0 ||
        axes.startsWith("su_") ||
        axes === "gpu_path" ||
        axes === "fault_gpu") && (
        <Choice
          label={c("部署单元", "Compute unit")}
          value={unit || "all"}
          options={[
            {
              id: "all",
              label: units.isError
                ? c("SU 加载失败", "SU unavailable")
                : c("全部部署单元", "All compute units"),
            },
            ...unitOptions,
          ]}
          onChange={(value) =>
            change({ matrix_su: value === "all" ? null : value })
          }
        />
      )}
      {(units.data?.has_more || cursor) && (
        <Pager
          more={units.data?.has_more ?? false}
          cursor={units.data?.next_cursor ?? null}
          set={set}
          name="matrix_su_cursor"
        />
      )}
      <Choice
        label={c("计算平面", "Compute plane")}
        value={plane || "all"}
        options={[
          { id: "all", label: c("全部平面", "All planes") },
          { id: "A", label: c("A 平面", "Plane A") },
          { id: "B", label: c("B 平面", "Plane B") },
          { id: "compute", label: c("单平面", "Single plane") },
        ]}
        onChange={(value) =>
          change({ matrix_plane: value === "all" ? null : value })
        }
      />
      {railOptions.length > 0 && (
        <Choice
          label="Rail"
          value={rail || "all"}
          options={[
            { id: "all", label: c("全部 Rail", "All rails") },
            ...railOptions.map((id) => ({ id, label: id })),
          ]}
          onChange={(value) =>
            change({ matrix_rail: value === "all" ? null : value })
          }
        />
      )}
    </div>
  );
}

export function MatrixPlaneSummary({
  planes,
  select,
}: {
  planes: NonNullable<S["TopologyMatrix"]["plane_stats"]>;
  select: (ref: string) => void;
}) {
  const c = useEngineeringCopy();
  return (
    <div className="overflow-x-auto border-b px-4 py-2">
      <table className="w-full text-left text-xs">
        <thead className="text-muted-foreground">
          <tr>
            <th className="py-1 font-medium">
              {c("计算平面", "Compute plane")}
            </th>
            <th className="py-1 font-medium">
              {c("完整 / 登记端接", "Complete / recorded")}
            </th>
            <th className="py-1 font-medium">
              {c("主机接入端口", "Host access ports")}
            </th>
            <th className="py-1 font-medium">
              {c("交换机端口", "Switch ports")}
            </th>
            <th className="py-1 font-medium">
              {c("未登记 Rail 的接入", "Access with unknown rail")}
            </th>
            <th className="py-1 font-medium">
              {c("跨 SU 接入", "Cross-SU access")}
            </th>
          </tr>
        </thead>
        <tbody className="divide-y tabular-nums">
          {planes.map((row) => (
            <tr key={JSON.stringify([row.network_group, row.plane])}>
              <th className="py-1 font-medium">
                {[row.network_group, row.plane].filter(Boolean).join(" · ")}
              </th>
              <td>
                <Button
                  type="button"
                  variant="link"
                  size="sm"
                  className="h-auto p-0 text-xs"
                  onClick={() =>
                    row.member_query_ref && select(row.member_query_ref)
                  }
                >
                  {row.complete.toLocaleString()} /{" "}
                  {row.connections.toLocaleString()}
                </Button>
              </td>
              <td>{row.access_ports.toLocaleString()}</td>
              <td>{row.switch_ports.toLocaleString()}</td>
              <td>{row.unassigned_rail_access.toLocaleString()}</td>
              <td>
                {row.cross_unit_member_query_ref ? (
                  <Button
                    type="button"
                    variant="link"
                    size="sm"
                    className="h-auto p-0 text-xs"
                    onClick={() => select(row.cross_unit_member_query_ref!)}
                  >
                    {row.cross_unit_access.toLocaleString()}
                  </Button>
                ) : (
                  "0"
                )}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
