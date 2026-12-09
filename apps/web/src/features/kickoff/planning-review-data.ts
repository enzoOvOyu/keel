import { useInfiniteQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { planningHeaders } from "./interactive-api";
export type PlanningRecord = components["schemas"]["KickoffPlanningRecord"];
export type PlanningRun = components["schemas"]["KickoffPlanningRun"];
export type PlanningSolution = components["schemas"]["KickoffPlanningSolution"];
export function useReviewText() {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const name = (v?: string | null) => {
    const values: Record<string, [string, string]> = {
      rack_scale_system: ["整柜系统", "Rack-scale system"],
      compute_tray: ["计算托盘", "Compute tray"],
      switch_tray: ["NVLink交换托盘", "NVLink switch tray"],
      power_shelf: ["电源架", "Power shelf"],
      assembly_management_switch: [
        "柜内管理交换机",
        "Internal management switch",
      ],
      server: ["服务器", "Server"],
      switch: ["交换机", "Switch"],
      rack: ["机柜", "Rack"],
      storage: ["存储设备", "Storage"],
      gpu_compute: ["GPU计算服务器", "GPU compute"],
      cpu_compute: ["CPU计算服务器", "CPU compute"],
      management_server: ["管理服务器", "Management server"],
      fabric_manager: ["InfiniBand 管理（UFM）", "InfiniBand management (UFM)"],
      storage_server: ["存储服务器", "Storage server"],
      leaf: ["Leaf交换机", "Leaf switch"],
      spine: ["Spine交换机", "Spine switch"],
      oob_switch: ["带外交换机", "OOB switch"],
      "oob-switch": ["带外交换机", "OOB switch"],
      management_switch: ["主机管理交换机", "Host management switch"],
      management: ["主机管理网络", "Host management"],
      oob_aggregation: ["带外管理汇聚", "OOB aggregation"],
      compute: ["计算网络", "Compute"],
      oob: ["带外管理", "OOB management"],
      ethernet: ["以太网", "Ethernet"],
      roce: ["RoCE计算网络", "RoCE"],
      infiniband: ["InfiniBand", "InfiniBand"],
      passive_fiber: ["无源光纤", "Passive fiber"],
      front: ["正面", "Front"],
      rear: ["背面", "Rear"],
      both: ["占用前后两面", "Both faces"],
      planned: ["已规划", "Planned"],
      catalog_sku: ["已匹配规格", "Catalog matched"],
      conditional_sku: ["有适用条件", "Conditional match"],
      optic_qualification_required: [
        "待核对光连接组合",
        "Optical assembly to review",
      ],
      assembly_qualification_required: [
        "待确认光连接方案",
        "Assembly to confirm",
      ],
      specification_required: ["缺少匹配规格", "No matching specification"],
      choose_catalog_sku: ["待选择规格", "Choose specification"],
      assembly_required: ["待选择连接组件", "Choose assembly"],
      access_32: ["每组 32 台", "32 nodes per group"],
      access_64: ["每组 64 台", "64 nodes per group"],
      balanced: ["工程方案", "Engineering plan"],
      cable_optimized: ["线缆优化", "Cable optimized"],
      power_balanced: ["功率均衡", "Power balanced"],
      succeeded: ["已完成", "Completed"],
      queued: ["排队中", "Queued"],
      running: ["执行中", "Running"],
      failed: ["未完成", "Failed"],
      cancelled: ["已取消", "Cancelled"],
      completed: ["已入库", "Committed"],
      partially_committed: ["部分入库", "Partially committed"],
      awaiting_review: ["等待确认入库", "Awaiting confirmation"],
      committing: ["正在入库", "Committing"],
      preparing: ["准备入库数据", "Preparing records"],
      frozen: ["准备写入CMDB", "Ready to write"],
      ready: ["入库数据已准备", "Records prepared"],
      cable: ["线缆计算", "Cable sizing"],
      allocation: ["设备分配", "Device allocation"],
      validation: ["规则核对", "Rule validation"],
      knowledge: ["参考资料检索", "Knowledge retrieval"],
      matching: ["读取型号配置", "Reading models"],
      proposal: ["形成架构方案", "Architecture proposal"],
      network: ["计算网络与设备规模", "Network sizing"],
      placement: ["优化设备落位", "Placement optimization"],
      cables: ["匹配端接及线缆规格", "Cable planning"],
      review: ["规划已生成", "Plan generated"],
    };
    return v ? (values[v] ? w(...values[v]) : v) : w("未提供", "Not provided");
  };
  return { w, name };
}
export function usePlanningRecords(
  plan: string,
  run: string,
  solution: string,
  kind: string,
  filters: { rack?: string; q?: string; plane?: string; group?: string; rail?: string; logical_plane?: string; architecture_id?: string } = {},
  enabled = true,
) {
  return useInfiniteQuery({
    queryKey: ["planning-review", plan, run, solution, kind, filters],
    enabled: enabled && !!run && !!solution,
    initialPageParam: undefined as string | undefined,
    staleTime: Infinity,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET(
          "/kickoff/interactive/plans/{planId}/generations/{generationId}/records",
          {
            signal,
            params: {
              header: planningHeaders(),
              path: { planId: plan, generationId: run },
              query: {
                solution,
                kind,
                limit: 100,
                cursor: pageParam,
                ...filters,
              },
            },
          },
        ),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
}
export const recordRows = (pages?: { items: PlanningRecord[] }[]) =>
  pages?.flatMap((p) => p.items) || [];
export const power = (v?: number | null) =>
  v == null
    ? "—"
    : `${(v / 1000).toLocaleString(undefined, { maximumFractionDigits: 1 })} kW`;
