import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Server, ArrowUpRight } from "lucide-react";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Link } from "@/routing";
import { ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";
import { TargetKind } from "../provision/TargetKind";
import { newPlanningID } from "./interactive-api";

export function InteractiveProvisionHandoff({
  generation,
}: {
  generation?: string;
}) {
  const scope = useEngineering().data;
  const project = scope?.project_id;
  const deployment = scope?.deployment_id ?? undefined;
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const cache = useQueryClient();
  const [cursor, setCursor] = useState<string>();
  const query = { project_id: project!, deployment_id: deployment };
  const key = ["kickoff", "interactive-provision-handoff", project, deployment];
  const scenario = useQuery({
    queryKey: key,
    enabled: !!project,
    queryFn: ({ signal }) =>
      api
        .GET("/kickoff/scenarios/{scenarioKey}", {
          signal,
          params: { path: { scenarioKey: "provisioning" }, query },
        })
        .then(unwrap),
  });
  const submit = useMutation({
    mutationFn: () =>
      api
        .POST("/kickoff/scenarios/provisioning/handoff", {
          params: {
            query,
            header: { ...csrfHeaders(), "Idempotency-Key": newPlanningID() },
          },
          body: {
            generation_id: generation!,
            expected_revision: scenario.data!.revision,
          },
        })
        .then(unwrap),
    onSuccess: async () => {
      setCursor(undefined);
      await Promise.all([
        cache.invalidateQueries({ queryKey: key }),
        cache.invalidateQueries({ queryKey: ["provision"] }),
      ]);
    },
    onError: () => {
      void scenario.refetch();
    },
  });
  const handoff = scenario.data?.planning_handoff;
  const accepted =
    handoff && handoff.generation_id === generation ? handoff : undefined;
  const devices = useQuery({
    queryKey: [...key, accepted?.cmdb_revision_id, cursor],
    enabled: !!accepted,
    queryFn: ({ signal }) =>
      api
        .GET("/cmdb/revisions/{revisionId}/assets", {
          signal,
          params: {
            path: { revisionId: accepted!.cmdb_revision_id },
            query: { provision_targets: true, limit: 25, cursor },
          },
        })
        .then(unwrap),
  });
  const next = new URLSearchParams({ prepare: "1", input: "1" });
  if (deployment) next.set("deployment_id", deployment);
  return (
    <section className="rounded-xl border bg-card">
      <header className="flex flex-wrap items-center justify-between gap-3 border-b px-5 py-4">
        <h2 className="flex items-center gap-2 font-semibold">
          <Server className="size-4" />
          {w("装机准备", "Installation preparation")}
        </h2>
        {accepted ? (
          <Button asChild>
            <Link to={"/provision/pxe?" + next}>
              {w("进入装机工作台", "Open installation workspace")}
              <ArrowUpRight />
            </Link>
          </Button>
        ) : (
          <Button
            disabled={
              !generation ||
              !scenario.data ||
              submit.isPending ||
              !scope?.permissions.includes("kickoff.scenario.prepare")
            }
            onClick={() => submit.mutate()}
          >
            {submit.isPending
              ? w("交接中…", "Handing off…")
              : w("Provision 装机交接", "Hand off to Provision")}
          </Button>
        )}
      </header>
      <div className="space-y-3 px-5 py-4" aria-live="polite">
        <ErrorNotice error={scenario.error || submit.error || devices.error} />
        {accepted ? (
          <>
            <h3 className="text-sm font-semibold">
              {w("已交接装机范围", "Accepted installation scope")} ·{" "}
              {accepted.target_count}
            </h3>
            {devices.isPending && (
              <p>{w("正在读取设备…", "Loading devices…")}</p>
            )}
            {devices.data?.items.map((a) => (
              <div
                key={a.asset_id}
                className="flex flex-wrap items-center justify-between gap-2 border-b py-2 text-sm"
              >
                <div>
                  {a.display_name}
                  <span className="ml-2 text-muted-foreground">
                    {a.model_name}
                  </span>
                </div>
                <TargetKind
                  assetType={a.asset_type}
                  role={a.device_role}
                  expectedGPUCount={a.provision_expected_gpu_count}
                  assemblyPath={a.assembly_template_path}
                />
              </div>
            ))}
            {cursor && (
              <Button variant="outline" onClick={() => setCursor(undefined)}>
                {w("首页", "First page")}
              </Button>
            )}{" "}
            {devices.data?.next_cursor && (
              <Button
                variant="outline"
                onClick={() =>
                  setCursor(devices.data?.next_cursor ?? undefined)
                }
              >
                {w("下一页", "Next page")}
              </Button>
            )}
          </>
        ) : (
          <p className="text-sm text-muted-foreground">
            {generation
              ? w(
                  "交接已入库方案中的服务器、计算托盘和存储目标。镜像与启动参数在装机工作台确认。",
                  "Hand off servers, compute trays and storage targets from the committed plan. Confirm images and boot settings in Provision.",
                )
              : w(
                  "请先确认方案并完成入库。",
                  "Confirm and commit the plan first.",
                )}
          </p>
        )}
      </div>
    </section>
  );
}
