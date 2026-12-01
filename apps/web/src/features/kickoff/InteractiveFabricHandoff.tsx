import { useState } from "react";
import { useTranslation } from "react-i18next";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowUpRight, Network } from "lucide-react";
import { Link } from "@/routing";
import { Button } from "@keel/ui/components/button";
import { api, APIError, csrfHeaders, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { useEngineering } from "../project/context";
import { ErrorNotice } from "../admin/common";
import { acceptNetworkInput } from "../fabric/acceptNetworkInput";

type Solution = components["schemas"]["KickoffPlanningSolution"];

export function InteractiveFabricHandoff({
  generation,
  solution,
  groups,
}: {
  generation?: string;
  solution?: Solution;
  groups?: components["schemas"]["KickoffInteractiveDeviceGroup"][];
}) {
  const scope = useEngineering().data;
  const project = scope?.project_id;
  const deployment = scope?.deployment_id ?? undefined;
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const cache = useQueryClient();
  const [cursor, setCursor] = useState<string>();
  const key = [
    "kickoff",
    "interactive-fabric-handoff",
    project,
    deployment,
    generation,
  ];
  const binding = useQuery({
    queryKey: key,
    enabled: !!project && !!generation && !!solution,
    retry: false,
    queryFn: async ({ signal }) => {
      const input = unwrap(
        await api.POST("/kickoff/scenario-input", {
          signal,
          params: {
            query: { project_id: project!, deployment_id: deployment },
            header: csrfHeaders(),
          },
          body: { generation_id: generation },
        }),
      );
      const target =
        input.fabric_gap_report?.cmdb_revision_id ?? input.cmdb_revision_id;
      const response = await api.GET("/fabric/workspace", { signal });
      let workspace;
      try {
        workspace = unwrap(response);
      } catch (error) {
        if (!(
          error instanceof APIError &&
          error.code === "FABRIC_INPUT_NOT_ACCEPTED"
        ))
          throw error;
      }
      const scenario = unwrap(await api.GET("/kickoff/scenarios/{scenarioKey}",{signal,params:{path:{scenarioKey:"fabric"},query:{project_id:project!,deployment_id:deployment}}}));
      return { target, workspace, currentRelease:scenario.current_release_id };
    },
  });
  const submit = useMutation({
    mutationFn: async () => {
      const { target, workspace } = binding.data!;
      const releases = unwrap(
        await api.GET("/kickoff/scenarios/{scenarioKey}/releases", {
          params: {
            path: { scenarioKey: "fabric" },
            query: {
              project_id: project!,
              deployment_id: deployment,
              cmdb_revision_id: target,
              limit: 1,
            },
          },
        }),
      );
      const existing = releases.items.find(
        (item) =>
          item.release_type === "network_input" &&
          item.cmdb_revision_id === target,
      );
      const accepted = await acceptNetworkInput(
        project!,
        deployment,
        target,
        workspace,
        existing?.release_type === "network_input" ? existing : undefined,
      );
      cache.setQueryData(key, { target, workspace: accepted,currentRelease:accepted.kickoff_release_id });
      await cache.invalidateQueries({ queryKey: ["fabric"] });
    },
  });
  const accepted =
    binding.data?.workspace &&
    binding.data.workspace.cmdb_revision_id === binding.data.target && binding.data.workspace.kickoff_release_id===binding.data.currentRelease;
  const devices = useQuery({
    queryKey: [...key, binding.data?.workspace?.revision, cursor],
    enabled: !!accepted,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/devices", {
          signal,
          params: { query: { cursor, limit: 25 } },
        })
        .then(unwrap),
  });
  const spares =
    solution?.issues.filter(
      (issue) => ["COMPUTE_SWITCH_SPARES", "MANAGEMENT_SWITCH_SPARES"].includes(issue.code),
    ) ?? [];
  return (
    <section className="rounded-xl border bg-card">
      <header className="flex flex-wrap items-center justify-between gap-3 border-b px-5 py-4">
        <h2 className="flex items-center gap-2 font-semibold">
          <Network className="size-4" />
          {w("网络实施准备", "Network preparation")}
        </h2>
        {accepted ? (
          <Button asChild>
            <Link
              to={
                "/fabric/devices" +
                (deployment ? "?deployment_id=" + deployment : "")
              }
            >
              {w("进入 Fabric", "Open Fabric")}
              <ArrowUpRight />
            </Link>
          </Button>
        ) : (
          <Button
            disabled={
              !binding.data ||
              submit.isPending ||
              !scope?.permissions.includes("fabric.blueprint.write")
            }
            onClick={() => submit.mutate()}
          >
            {submit.isPending
              ? w("交接中…", "Handing off…")
              : w("Fabric 实施交接", "Hand off to Fabric")}
          </Button>
        )}
      </header>
      <div className="space-y-4 px-5 py-4" aria-live="polite">
        {binding.error || submit.error ? (
          <ErrorNotice error={binding.error ?? submit.error} />
        ) : null}
        {!solution && (
          <p>
            {w(
              "请先确认方案并完成入库。",
              "Confirm and commit the plan first.",
            )}
          </p>
        )}
        {solution && (
          <div className="space-y-2">
            <h3 className="text-sm font-semibold">
              {w("本期网络方案", "Approved network plan")}
            </h3>
            {solution.compute_networks?.map((n) => {
              const units =
                solution.compute_units?.filter(
                  (u) => u.network_group === n.network_group,
                ) ?? [];
              const planes = [
                ...new Set(units.flatMap((u) => u.planes.map((p) => p.plane))),
              ];
              const access = solution.effective_network_requirements?.find(
                (r) =>
                  r.network_group === n.network_group && r.plane === "compute",
              )?.minimum_node_access_gbps;
              return (
                <p key={n.network_group}>
                  {[
                    w("计算网", "Compute"),
                    n.network_group,
                    n.technology === "roce"
                      ? "RoCE"
                      : n.technology === "infiniband"
                        ? "InfiniBand"
                        : "Ethernet",
                    n.pattern_id,
                    planes.join(" / "),
                    units.length ? units.length + " SU" : "",
                    access
                      ? w("节点接入 ≥ ", "Node access ≥ ") + access + " Gbps"
                      : "",
                  ]
                    .filter(Boolean)
                    .join(" · ")}
                </p>
              );
            })}
            {solution.effective_storage_requirements?.map((n) => (
              <p key={n.network_group}>
                {[
                  w("存储网", "Storage"),
                  n.network_group,
                  n.mode === "dedicated"
                    ? w("独立组网", "Dedicated")
                    : n.mode === "converged"
                      ? w("带内共网", "Converged")
                      : n.mode,
                  n.minimum_host_gbps
                    ? w("主机接入 ≥ ", "Host access ≥ ") +
                      n.minimum_host_gbps +
                      " Gbps"
                    : "",
                ]
                  .filter(Boolean)
                  .join(" · ")}
              </p>
            ))}
            {groups
              ?.filter(
                (g) =>
                  g.asset_type === "switch" &&
                  /^(oob|inband|management)[_-]/i.test(g.role ?? ""),
              )
              .map((g) => (
                <p key={g.group_key}>
                  {[
                    /^oob/i.test(g.role ?? "")
                      ? w("带外管理", "Out-of-band")
                      : w("带内管理", "In-band"),
                    g.group_key,
                    g.model_description,
                  ]
                    .filter(Boolean)
                    .join(" · ")}
                </p>
              ))}
            {spares.map((s) => (
              <p key={s.subject}>
                {w("规划备件", "Planned spares")} · {s.subject} · {s.count}
              </p>
            ))}
          </div>
        )}
        {accepted && (
          <div className="space-y-2">
            <h3 className="text-sm font-semibold">
              {w("已交接实施设备", "Accepted devices")} {devices.data?.total}
            </h3>
            {devices.isPending && (
              <p>{w("正在读取设备…", "Loading devices…")}</p>
            )}
            {devices.error && <ErrorNotice error={devices.error} />}
            {devices.data?.items.map((device) => (
              <div
                key={device.ci_id}
                className="flex justify-between gap-3 border-b py-2 text-sm"
              >
                <span>{device.display_name}</span>
                <span className="text-muted-foreground">
                  {[device.model_name, device.device_role]
                    .filter(Boolean)
                    .join(" · ")}
                </span>
              </div>
            ))}
            {cursor && (
              <Button variant="outline" onClick={() => setCursor(undefined)}>
                {w("首页", "First page")}
              </Button>
            )}
            {devices.data?.next_cursor && (
              <Button
                variant="outline"
                onClick={() => setCursor(devices.data!.next_cursor!)}
              >
                {w("下一页", "Next page")}
              </Button>
            )}
          </div>
        )}
      </div>
    </section>
  );
}
