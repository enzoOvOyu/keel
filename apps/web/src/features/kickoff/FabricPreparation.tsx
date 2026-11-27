import { Link } from "@/routing";
import { api, csrfHeaders, unwrap, APIError } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowUpRight,
  CheckCircle2,
  ClipboardCheck,
  Loader2,
  ScanLine,
} from "lucide-react";
import { useTranslation } from "react-i18next";
import { ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";
import { FabricSpareReview } from "./FabricSpareReview";

type GapCode = components["schemas"]["KickoffFabricGapItem"]["code"];

export function FabricPreparation({
  generation,
  importId,
  input,
  review,
}: {
  generation?: string;
  importId?: string;
  input: string;
  review: string;
}) {
  const scope = useEngineering();
  const project = scope.data?.project_id ?? undefined;
  const deployment = scope.data?.deployment_id ?? undefined;
  const permissions = scope.data?.permissions ?? [];
  const canReadReport = permissions.includes("kickoff.scenario.prepare");
  return (
    <FabricGapCheck
      key={`${project}:${deployment}:${generation}:${importId}`}
      project={project}
      deployment={deployment}
      generation={generation}
      importId={importId}
      canReadReport={canReadReport}
      canHandoff={permissions.includes("fabric.blueprint.write")}
      canPrepare={canReadReport && permissions.includes("cmdb.assets.update")}
      input={input}
      review={review}
    />
  );
}

function FabricGapCheck({
  project,
  deployment,
  generation,
  importId,
  canReadReport,
  canPrepare,
  canHandoff,
  input,
  review,
}: {
  project?: string;
  deployment?: string;
  generation?: string;
  importId?: string;
  canReadReport: boolean;
  canPrepare: boolean;
  canHandoff: boolean;
  input: string;
  review: string;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const address = "/fabric/devices";
  const catalog = "/cmdb/models";
  const rows: Record<
    Exclude<GapCode, "interfaces">,
    [string, string, string, string]
  > = {
    network_devices: [
      w("没有可交接的网络设备", "No network devices to hand off"),
      w(
        "当前入库版本缺少实施对象。",
        "The committed revision has no implementation targets.",
      ),
      w("查看入库结果", "Review committed data"),
      review,
    ],
    management_address: [
      w("缺管理 IP 或前缀", "Management IP or prefix missing"),
      w(
        "影响静态管理接入。采用 DHCP／ZTP 时，随后核对实际管理地址。",
        "Affects static management access. For DHCP/ZTP, verify the resulting address after onboarding.",
      ),
      w("到 Fabric 补录", "Complete in Fabric"),
      address,
    ],
    loopback_address: [
      w("缺 Loopback 地址", "Loopback address missing"),
      w(
        "需要路由配置时会用到。",
        "Needed when preparing routing configuration.",
      ),
      w("到 Fabric 补录", "Complete in Fabric"),
      address,
    ],
    device_role: [
      w("缺网络设备角色", "Network role missing"),
      w(
        "影响网络分组与按角色生成配置。",
        "Affects network grouping and role-based configuration.",
      ),
      w("核对工程输入", "Review engineering inputs"),
      input,
    ],
    model_revision: [
      w("缺可用型号配置", "Model configuration missing"),
      w(
        "影响端口能力与配置适用性核对。",
        "Affects port capabilities and configuration applicability.",
      ),
      w("查看型号库", "Open model catalog"),
      catalog,
    ],
    ports: [
      w("缺登记端口", "Registered ports missing"),
      w(
        "影响规划端口匹配。实际端口可在 Fabric 发现后确认。",
        "Affects planned port matching. Confirm actual ports after Fabric discovery.",
      ),
      w("核对规划", "Review planning"),
      review,
    ],
    interface_purpose: [
      w("缺接口用途", "Interface purpose missing"),
      w(
        "影响管理、计算或其他网络用途的识别。",
        "Affects classification of management, compute and other network use.",
      ),
      w("核对工程输入", "Review engineering inputs"),
      input,
    ],
    connections: [
      w("缺登记端接", "Registered connections missing"),
      w(
        "影响物理连线核对和相关端口配置。",
        "Affects physical wiring review and related port configuration.",
      ),
      w("核对端接规划", "Review planned connections"),
      review,
    ],
    connection_endpoints: [
      w(
        "端接两端无法完整匹配",
        "Connection endpoints cannot be fully resolved",
      ),
      w(
        "影响使用这些连接核对物理端接。",
        "Affects physical endpoint review for these connections.",
      ),
      w("核对端接规划", "Review planned connections"),
      review,
    ],
  };
  const cache = useQueryClient();
  const snapshotKey = [
    "kickoff",
    "fabric-gap",
    project,
    deployment,
    importId,
    generation,
  ];
  const scopeQuery = { project_id: project!, deployment_id: deployment };
  const saved = useQuery({
    queryKey: snapshotKey,
    enabled: !!project && canReadReport,
    retry: false,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.POST("/kickoff/scenario-input", {
          signal,
          params: {
            query: scopeQuery,
            header: csrfHeaders(),
          },
          body: { generation_id: generation, import_id: importId },
        }),
      ),
  });
  const check = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST("/kickoff/scenarios/fabric/gaps", {
          params: {
            query: scopeQuery,
            header: csrfHeaders(),
          },
          body: { generation_id: generation, import_id: importId },
        }),
      ),
    onSuccess: () => cache.invalidateQueries({ queryKey: snapshotKey }),
  });
  const confirm = useMutation({
    mutationFn: async ({
      revision,
      ids,
    }: {
      revision: string;
      ids: string[];
    }) =>
      unwrap(
        await api.POST("/kickoff/scenarios/fabric/spares", {
          params: {
            query: scopeQuery,
            header: {
              ...csrfHeaders(),
              "Idempotency-Key": crypto.randomUUID(),
            },
          },
          body: {
            generation_id: generation,
            import_id: importId,
            cmdb_revision_id: revision,
            asset_ids: ids,
          },
        }),
      ),
    onSuccess: (report) => {
      check.reset();
      cache.setQueryData<typeof saved.data>(snapshotKey, (before) => ({
        cmdb_revision_id: before?.cmdb_revision_id ?? report.cmdb_revision_id,
        fabric_gap_report: report,
      }));
      void cache.invalidateQueries({ queryKey: snapshotKey });
      void cache.invalidateQueries({ queryKey: ["cmdb"] });
    },
  });
  const report = check.data ?? saved.data?.fabric_gap_report;
  const items = (report?.items ?? []).flatMap(({ code, count }) =>
    code === "interfaces" ? [] : [{ code, count }],
  );
  const gapError = check.error ?? saved.error;
  const handoffParams =
    report &&
    canHandoff &&
    !gapError &&
    !report.items.some((item) => item.code === "network_devices")
      ? new URLSearchParams({
          input_revision: report.cmdb_revision_id,
          ...(deployment ? { deployment_id: deployment } : {}),
        })
      : undefined;
  const commitRequired =
    gapError instanceof APIError &&
    [
      "FABRIC_PLANNING_COMMIT_REQUIRED",
      "SCENARIO_PLANNING_COMMIT_REQUIRED",
    ].includes(gapError.code);

  return (
    <section className="overflow-hidden rounded-xl border bg-card">
      <div className="flex flex-wrap items-center justify-between gap-4 border-b px-5 py-4">
        <div className="min-w-0">
          <h2 className="font-semibold">
            {w("网络实施准备", "Network preparation")}
          </h2>
          <p className="mt-1 text-sm text-muted-foreground">
            {w(
              "对照已入库规划，找出 Fabric 实施前需要补齐的信息。",
              "Compare committed planning with the information Fabric needs.",
            )}
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button
            variant={handoffParams ? "outline" : "default"}
            onClick={() => check.mutate()}
            disabled={
              !project ||
              !canPrepare ||
              saved.isPending ||
              commitRequired ||
              check.isPending ||
              confirm.isPending
            }
          >
            {check.isPending ? (
              <Loader2 className="animate-spin" />
            ) : (
              <ScanLine />
            )}
            {check.isPending
              ? w("计算中", "Calculating")
              : report
                ? w("重新计算", "Recalculate")
                : w("计算缺项", "Calculate gaps")}
          </Button>
          {handoffParams && !check.isPending && !confirm.isPending && (
            <Button asChild>
              <Link to={`/fabric/devices?${handoffParams}`}>
                {w("交接到 Fabric", "Hand off to Fabric")}
                <ArrowUpRight />
              </Link>
            </Button>
          )}
        </div>
      </div>
      <div aria-live="polite">
        {!!report?.planning_findings?.length && !gapError && (
          <section className="space-y-2 border-b px-5 py-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <h3 className="text-sm font-medium">
                {w("已确认方案仍有缺项", "Open items in the confirmed plan")}
              </h3>
              <Button variant="outline" size="sm" asChild>
                <Link to={review}>
                  {w("查看集中检查", "Review planning findings")}
                </Link>
              </Button>
            </div>
            <ul className="space-y-1 text-sm text-muted-foreground">
              {report.planning_findings.map((item) => (
                <li key={`${item.code}:${item.subject}`}>
                  {item.subject} ·{" "}
                  {item.message.split(" / ")[
                    i18n.language.startsWith("zh") ? 0 : 1
                  ] || item.message}
                </li>
              ))}
            </ul>
          </section>
        )}
        {!gapError && report && (
          <FabricSpareReview
            key={report.cmdb_revision_id}
            report={report}
            deployment={deployment}
            canPrepare={canPrepare}
            busy={confirm.isPending || check.isPending}
            error={confirm.error}
            confirm={(ids) =>
              confirm.mutate({ revision: report.cmdb_revision_id, ids })
            }
          />
        )}
        {commitRequired ? (
          <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-5">
            <p className="text-sm">
              {w(
                "请先完成规划入库，再计算实施缺项。",
                "Commit the planning data before calculating gaps.",
              )}
            </p>
            <Button variant="outline" size="sm" asChild>
              <Link to={review}>
                {w("查看入库结果", "Review committed data")}
              </Link>
            </Button>
          </div>
        ) : gapError ? (
          <div className="p-5">
            <ErrorNotice error={gapError} />
          </div>
        ) : check.isPending || (canReadReport && saved.isPending) ? (
          <p className="px-5 py-6 text-sm text-muted-foreground">
            {w(
              "正在核对入库的工程快照…",
              "Checking the committed engineering snapshot…",
            )}
          </p>
        ) : items.length || report?.planning_findings?.length ? (
          <ul className="divide-y">
            {items.map(({ code, count }) => {
              const [title, effect, action, target] = rows[code];
              return (
                <li
                  key={code}
                  className="flex flex-wrap items-center justify-between gap-3 px-5 py-4"
                >
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-baseline gap-x-2">
                      <h3 className="text-sm font-medium">{title}</h3>
                      {code !== "network_devices" && (
                        <span className="text-xs text-muted-foreground">
                          {code === "connection_endpoints"
                            ? w(`${count} 条端接`, `${count} connections`)
                            : w(`${count} 台设备`, `${count} devices`)}
                        </span>
                      )}
                    </div>
                    <p className="text-sm text-muted-foreground">{effect}</p>
                  </div>
                  <Button variant="outline" size="sm" asChild>
                    <Link to={target}>
                      {action}
                      <ArrowUpRight className="size-3.5" />
                    </Link>
                  </Button>
                </li>
              );
            })}
          </ul>
        ) : (
          <div className="flex items-center gap-3 px-5 py-6 text-sm text-muted-foreground">
            {report ? (
              <CheckCircle2 className="size-5 shrink-0 text-success" />
            ) : (
              <ClipboardCheck className="size-5 shrink-0" />
            )}
            {report
              ? w(
                  "当前检查未发现需要补齐的信息。",
                  "This check found no missing information.",
                )
              : canPrepare
                ? w("尚未计算。", "Gaps have not been calculated.")
                : w(
                    "当前账号没有计算权限。",
                    "Your account cannot calculate gaps.",
                  )}
          </div>
        )}
      </div>
    </section>
  );
}
