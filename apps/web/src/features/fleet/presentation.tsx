import { ArrowUpRight } from "lucide-react";
import { Link } from "react-router-dom";
import type { components } from "@keel/api-client/schema";
import { Badge } from "@keel/ui/components/badge";
import { DateValue } from "../admin/common";
import { statusText } from "../provision/ExecutionShared";
import { hardwareLabel } from "../provision/hardware-ui";

export type FleetServer = components["schemas"]["FleetServer"];
export type Text = (zh: string, en: string) => string;

export const fleetKinds = [
  "gpu_server",
  "rack_scale",
  "cpu_server",
  "storage",
  "compute_tray",
  "rack_member",
  "unclassified_server",
] as const;

export function fleetKindLabel(kind: string, text: Text) {
  switch (kind) {
    case "gpu_server":
      return text("GPU 服务器", "GPU servers");
    case "rack_scale":
      return text("整柜系统", "Rack-scale systems");
    case "cpu_server":
      return text("CPU / 管理服务器", "CPU / management servers");
    case "storage":
      return text("存储设备", "Storage devices");
    case "compute_tray":
      return text("计算托盘", "Compute trays");
    case "rack_member":
      return text("其它整柜成员", "Other rack members");
    case "unclassified_server":
      return text("未分类服务器", "Unclassified servers");
    default:
      return text("未分类设备", "Unclassified devices");
  }
}

export function deviceTypeLabel(asset: FleetServer, text: Text) {
  switch (asset.asset_type) {
    case "management_server":
      return text("管理服务器", "Management server");
    case "switch_tray":
      return text("交换托盘", "Switch tray");
    case "power_shelf":
      return text("电源框", "Power shelf");
    case "management_switch":
      return text("管理交换机", "Management switch");
    case "switch":
      return text("交换机", "Switch");
    default:
      return fleetKindLabel(asset.fleet_kind ?? "", text);
  }
}

export function keepFleetWorkspace(
  target: URLSearchParams,
  origin: URLSearchParams,
) {
  const project = origin.get("workspace_project_id");
  if (!project) return;
  target.set("workspace_project_id", project);
  const deployment = origin.get("workspace_deployment_id");
  if (deployment) target.set("workspace_deployment_id", deployment);
}

export function linkToServer(
  project: string,
  deployment: string | undefined,
  asset: string,
  back: string,
  gpu?: string,
  readAt?: string,
) {
  const query = new URLSearchParams({
    scope: deployment ? "deployment" : "project",
    project_id: project,
    return_to: back,
  });
  keepFleetWorkspace(query, new URLSearchParams(back.split("?")[1]));
  if (deployment) query.set("deployment_id", deployment);
  if (readAt) query.set("read_at", readAt);
  if (gpu) {
    query.set("detail", "gpu");
    query.set("gpu_id", gpu);
  }
  return "/fleet/servers/" + asset + "?" + query;
}

export function deviceLocation(asset: FleetServer, text: Text) {
  return asset.rack_name
    ? asset.rack_name + (asset.u_start ? " · U" + asset.u_start : "")
    : text("位置未登记", "Location not recorded");
}

type Measure = {
  label: string;
  registered?: number;
  expected?: number;
  observed?: number;
  delivered?: number;
};

function fleetMeasures(asset: FleetServer, text: Text): Measure[] {
  const gpu = {
    label: text("物理 GPU", "Physical GPUs"),
    registered: asset.gpu_count,
    expected: asset.expected_gpu_count,
  };
  switch (asset.fleet_kind) {
    case "rack_scale":
      return [
        {
          label: text("计算托盘", "Compute trays"),
          registered: asset.registered_tray_count,
          expected: asset.expected_tray_count,
          observed: asset.observed_tray_count,
          delivered: asset.delivered_tray_count,
        },
        gpu,
      ];
    case "gpu_server":
    case "compute_tray":
      return [gpu];
    case "storage":
      return [
        {
          label: text("存储部件", "Storage components"),
          registered: asset.storage_count,
        },
      ];
    case "rack_member":
      return [];
    default:
      return [
        { label: "CPU", registered: asset.cpu_count },
        { label: text("内存条", "DIMMs"), registered: asset.memory_count },
      ];
  }
}

export function FleetMeasures({
  asset,
  text,
  compact = false,
}: {
  asset: FleetServer;
  text: Text;
  compact?: boolean;
}) {
  const measures = fleetMeasures(asset, text);
  if (!measures.length) return null;
  return (
    <dl className={compact ? "space-y-1" : "grid gap-3 sm:grid-cols-2"}>
      {measures.map((measure) => {
        const { label, registered, expected, observed, delivered } = measure;
        return (
          <div
            key={label}
            className={
              compact ? "text-xs" : "rounded-lg border px-3 py-2.5 text-sm"
            }
          >
            <dt className="font-medium">{label}</dt>
            <dd className="mt-0.5 text-muted-foreground">
              {[
                registered === undefined
                  ? text("登记数未知", "Registered count unknown")
                  : text(`登记 ${registered}`, `${registered} registered`),
                expected !== undefined
                  ? text(`型号预期 ${expected}`, `${expected} model-expected`)
                  : !compact && "expected" in measure
                    ? text("型号预期未知", "Model expectation unknown")
                    : undefined,
                observed !== undefined
                  ? text(`观测 ${observed}`, `${observed} observed`)
                  : undefined,
                delivered !== undefined
                  ? text(`交付 ${delivered}`, `${delivered} delivered`)
                  : undefined,
              ]
                .filter(Boolean)
                .join(" · ")}
            </dd>
            {!compact &&
              registered !== undefined &&
              expected !== undefined &&
              registered !== expected && (
                <dd className="mt-1 text-xs">
                  {registered === 0
                    ? text("尚无实物登记", "No physical inventory registered")
                    : registered < expected
                      ? text(
                          `登记比型号预期少 ${expected - registered}`,
                          `${expected - registered} fewer registered than model-expected`,
                        )
                      : text(
                          `登记比型号预期多 ${registered - expected}`,
                          `${registered - expected} more registered than model-expected`,
                        )}
                </dd>
              )}
          </div>
        );
      })}
    </dl>
  );
}

export function provisionTargetHref(asset: FleetServer, delivery = false) {
  const provision = asset.provision;
  if (
    !asset.permissions.provision ||
    !provision?.batch_id ||
    !provision.target_id
  )
    return undefined;
  const params = new URLSearchParams({
    batch_id: provision.batch_id,
    target_id: provision.target_id,
  });
  if (asset.deployment_id) params.set("deployment_id", asset.deployment_id);
  if (delivery) params.set("section", "delivery");
  return (
    "/projects/" + asset.project_id + "/provision/workbench/plan?" + params
  );
}

export function provisionStateLabel(state: string, text: Text) {
  if (Object.hasOwn(statusText, state)) {
    const [zh, en] = statusText[state as keyof typeof statusText];
    return text(zh, en);
  }
  return hardwareLabel(state, text);
}

export function ProvisionEvidence({
  asset,
  text,
}: {
  asset: FleetServer;
  text: Text;
}) {
  const provision = asset.provision;
  if (!asset.permissions.provision || !provision) return null;
  const targetHref = provisionTargetHref(asset);
  const deliveryHref = provision.delivery_revision_id
    ? provisionTargetHref(asset, true)
    : undefined;
  return (
    <section className="rounded-xl border bg-card p-4 text-sm">
      <h2 className="font-semibold">
        {text("Provision 记录", "Provision records")}
      </h2>
      <div className="mt-3 flex flex-wrap items-center gap-2">
        {provision.state && (
          <Badge variant="secondary">
            {provisionStateLabel(provision.state, text)}
          </Badge>
        )}
        {provision.baseline_state && (
          <Badge variant="outline">
            {provisionStateLabel(provision.baseline_state, text)}
          </Badge>
        )}
        {targetHref && (
          <Link
            className="inline-flex items-center gap-1 text-primary hover:underline"
            to={targetHref}
          >
            {text("查看装机目标", "View installation target")}{" "}
            <ArrowUpRight className="size-3.5" />
          </Link>
        )}
      </div>
      {provision.updated_at && (
        <p className="mt-2 text-muted-foreground">
          {text("装机目标更新", "Installation target updated")} ·{" "}
          <DateValue value={provision.updated_at} />
        </p>
      )}
      {provision.collected_at && (
        <p className="mt-1 text-muted-foreground">
          {text("基线采集时间", "Baseline collected")} ·{" "}
          <DateValue value={provision.collected_at} />
        </p>
      )}
      {provision.delivery_revision_id && (
        <p className="mt-2 break-words">
          {deliveryHref ? (
            <Link className="text-primary hover:underline" to={deliveryHref}>
              {text("交付 Revision", "Delivery revision")}
            </Link>
          ) : (
            text("交付 Revision", "Delivery revision")
          )}{" "}
          · <code className="text-xs">{provision.delivery_revision_id}</code>
          {provision.delivered_at && (
            <>
              {" "}
              · <DateValue value={provision.delivered_at} />
            </>
          )}
        </p>
      )}
      {provision.last_operation_id && (
        <p className="mt-2">
          <Link
            className="text-primary hover:underline"
            to={
              "/projects/" +
              asset.project_id +
              "/provision/hardware/operations/" +
              provision.last_operation_id +
              (asset.deployment_id
                ? "?deployment_id=" + asset.deployment_id
                : "")
            }
          >
            {text("最近操作", "Last operation")}
          </Link>
          {provision.last_operation_kind && (
            <> · {hardwareLabel(provision.last_operation_kind, text)}</>
          )}
          {provision.last_operation_state && (
            <> · {hardwareLabel(provision.last_operation_state, text)}</>
          )}
          {provision.last_operation_at && (
            <>
              {" "}
              · <DateValue value={provision.last_operation_at} />
            </>
          )}
        </p>
      )}
    </section>
  );
}
