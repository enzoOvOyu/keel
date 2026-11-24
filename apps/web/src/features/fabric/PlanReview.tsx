import { ArrowRight, CheckCircle2, Network, Sparkles } from "lucide-react";
import { Link, useSearchParams } from "@/routing";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { fabricDestination, fabricDeviceDestination } from "./navigation";
import type { W } from "./planPresentation";

type S = components["schemas"];
type Finding = S["FabricPlanFinding"]["code"];
type Domain = S["FabricPlanDecision"]["domain"];

const items: Record<Finding, { label: [string, string]; domain?: Domain }> = {
  network_plane_unknown: {
    label: ["网络平面待确认", "Network plane to confirm"],
  },
  no_baseline_profile: {
    label: ["缺少适用的基础配置", "Baseline policy missing"],
    domain: "baseline",
  },
  no_port_policy: {
    label: ["缺少适用端口策略", "Port policy missing"],
    domain: "port",
  },
  no_routing_profile: {
    label: ["缺少适用路由策略", "Routing policy missing"],
    domain: "routing",
  },
  no_roce_profile: {
    label: ["RoCE 设备能力或平面待确认", "Confirm RoCE capability or plane"],
    domain: "roce",
  },
  missing_management_address: {
    label: [
      "管理地址待录入或由 ZTP 获取",
      "Enter management addresses or use ZTP",
    ],
  },
  missing_confirmed_ports: {
    label: ["端口目标待补充", "Port targets to confirm"],
    domain: "port",
  },
  missing_routing_parameters: {
    label: ["VRF、ASN 或 Router ID 待录入", "Enter VRF, ASN or router ID"],
    domain: "routing",
  },
  missing_routing_peers: {
    label: ["BGP 邻居待录入", "Enter BGP neighbors"],
    domain: "routing",
  },
};

export function PlanReview({
  implementation,
  focused,
  onFinding,
  w,
}: {
  implementation: S["FabricImplementationPlan"];
  focused?: Finding;
  onFinding: (code?: Finding, domain?: Domain) => void;
  w: W;
}) {
  const [params] = useSearchParams();
  const scope = new URLSearchParams();
  const deployment = params.get("deployment_id");
  if (deployment) scope.set("deployment_id", deployment);
  const review = implementation.implementation_review!;
  return (
    <section
      className="overflow-hidden rounded-xl border bg-card"
      aria-label={w("实施核查", "Implementation review")}
    >
      <div className="flex flex-wrap items-center justify-between gap-3 border-b bg-muted/20 px-5 py-4">
        <div className="flex items-center gap-3">
          <Network className="size-5 text-primary" />
          <div>
            <h3 className="text-sm font-semibold">
              {w("实施核查", "Implementation review")}
            </h3>
            <p
              className="mt-1 text-xs text-muted-foreground"
              title={review.cmdb_revision_id}
            >
              {review.connections} {w("条开局端接", "planning connections")} ·{" "}
              {review.connected_ports} {w("个关联端口", "linked ports")}
            </p>
          </div>
        </div>
        {implementation.ai_status === "applied" && (
          <span className="inline-flex items-center gap-1.5 text-xs font-medium text-primary">
            <Sparkles className="size-3.5" />
            {w("AI 复核建议已生成", "AI review generated")}
          </span>
        )}
      </div>
      {implementation.ai_status === "unavailable" && (
        <p
          role="status"
          className="border-b px-5 py-3 text-xs text-muted-foreground"
        >
          {implementation.ai_message}
        </p>
      )}
      {review.checks.length ? (
        <ul className="grid gap-2 p-4 sm:grid-cols-2 lg:grid-cols-3">
          {review.checks.map((finding) => {
            const item = items[finding.code];
            const active = finding.code === focused;
            const label = w(...item.label);
            return (
              <li key={finding.code}>
                {item.domain ? (
                  <Button
                    type="button"
                    variant={active ? "secondary" : "ghost"}
                    className="h-auto w-full justify-between gap-2 whitespace-normal px-2.5 py-2 text-left"
                    aria-pressed={active}
                    onClick={() => onFinding(finding.code, item.domain)}
                  >
                    <span>{label}</span>
                    <span className="shrink-0 text-xs tabular-nums text-muted-foreground">
                      {finding.asset_ids.length}
                    </span>
                  </Button>
                ) : (
                  <Button
                    asChild
                    variant="ghost"
                    className="h-auto w-full justify-between gap-2 whitespace-normal px-2.5 py-2 text-left"
                  >
                    <Link
                      to={
                        finding.asset_ids.length === 1
                          ? fabricDeviceDestination(finding.asset_ids[0], scope)
                          : fabricDestination("devices", scope)
                      }
                    >
                      <span>{label}</span>
                      <span className="inline-flex shrink-0 items-center gap-1 text-xs tabular-nums text-muted-foreground">
                        {finding.asset_ids.length}
                        <ArrowRight className="size-3" />
                      </span>
                    </Link>
                  </Button>
                )}
              </li>
            );
          })}
        </ul>
      ) : (
        <p className="flex items-center gap-2 px-5 py-4 text-sm">
          <CheckCircle2 className="size-4 text-success" />
          {w(
            "已具备本次配置编制所需参数",
            "Inputs for this configuration scope are available",
          )}
        </p>
      )}
    </section>
  );
}
