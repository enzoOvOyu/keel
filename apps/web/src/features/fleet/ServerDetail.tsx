import { useQuery } from "@tanstack/react-query";
import { ArrowUpRight, Cpu, HardDrive, Network, Server } from "lucide-react";
import { Link, useSearchParams } from "react-router-dom";
import { api, APIError, unwrap } from "@keel/api-client/index";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from "@keel/ui/components/tabs";
import { CopyValue, DateValue, ErrorNotice } from "../admin/common";
import { useSession } from "../auth/session";
import { factLabel, FleetBackLink, useFleetText } from "./Workspace";
import {
  GPUEvidence,
  HardwareEvidence,
  IdentityEvidence,
  NetworkEvidence,
  ObservationEvidence,
  ServerHistory,
  isCI,
} from "./ServerEvidence";

export function ServerDetail({ assetId }: { assetId: string }) {
  const text = useFleetText();
  const { session } = useSession();
  const [params, setParams] = useSearchParams();
  const project = params.get("project_id") ?? undefined;
  const deployment = params.get("deployment_id") ?? undefined;
  const readAt = params.get("read_at") ?? undefined;
  const requestedBack = params.get("return_to") || "";
  const back = /^\/fleet\/(overview|servers|gpus|exceptions)(\?|$)/.test(
    requestedBack,
  )
    ? requestedBack
    : "/fleet/servers";
  const requested = params.get("scope");
  const scopeMode =
    requested ?? (project ? (deployment ? "deployment" : "project") : null);
  const validScope =
    (scopeMode === "authorized" && !project && !deployment) ||
    (scopeMode === "project" && isCI(project) && !deployment) ||
    (scopeMode === "deployment" && isCI(project) && isCI(deployment));
  const requestedTab = params.get("detail");
  const tab = [
    "overview",
    "hardware",
    "gpu",
    "network",
    "software",
    "operations",
    "health",
    "identity",
    "history",
  ].includes(requestedTab ?? "")
    ? requestedTab!
    : "hardware";
  const labels = {
    overview: text("概况", "Overview"),
    hardware: text("硬件", "Hardware"),
    gpu: "GPU",
    network: text("网络", "Network"),
    software: text("软件", "Software"),
    operations: text("运维", "Operations"),
    health: text("健康", "Health"),
    identity: text("身份", "Identity"),
    history: text("历史", "History"),
  };
  const data = useQuery({
    queryKey: [
      "fleet",
      "server",
      session?.user.user_id,
      scopeMode,
      project,
      deployment,
      readAt,
      assetId,
    ],
    queryFn: ({ signal }) =>
      api
        .GET("/fleet/inventory", {
          signal,
          params: {
            query: {
              scope: scopeMode as "project" | "deployment" | "authorized",
              project_id: project,
              deployment_id: deployment,
              read_at: readAt,
              asset_id: assetId,
              view: "servers",
              limit: 1,
            },
          },
        })
        .then(unwrap),
    retry: false,
    enabled: validScope && isCI(assetId) && !!session,
  });
  const asset = data.error ? undefined : data.data?.items[0];
  const headers = asset
    ? {
        "X-Project-ID": asset.project_id,
        ...(asset.deployment_id
          ? { "X-Deployment-ID": asset.deployment_id }
          : {}),
      }
    : undefined;
  const bmc = useQuery({
    queryKey: [
      "fleet",
      "oob",
      session?.user.user_id,
      asset?.project_id,
      asset?.deployment_id,
      assetId,
    ],
    enabled:
      !!asset?.permissions.provision &&
      ["operations", "overview", "health"].includes(tab),
    retry: false,
    queryFn: ({ signal }) =>
      api
        .GET("/provision/assets/{asset_id}/oob", {
          signal,
          headers,
          params: { path: { asset_id: assetId } },
        })
        .then(unwrap),
  });
  if (!validScope || !isCI(assetId)) {
    return (
      <div className="space-y-4">
        <FleetBackLink to={back} />
        <p
          role="alert"
          className="rounded-xl border bg-card p-6 text-sm text-muted-foreground"
        >
          {text(
            "请从已授权项目范围内的服务器清单打开此设备。",
            "Open this device from the servers list for an authorized scope.",
          )}
        </p>
      </div>
    );
  }
  if (data.isPending || data.isFetching) return <Skeleton className="h-72" />;
  const empty = (
    <p className="py-6 text-sm text-muted-foreground">
      {text("此设备暂无相关记录。", "No records for this device.")}
    </p>
  );
  if (!asset)
    return (
      <div className="space-y-4">
        <FleetBackLink to={back} />
        {data.error ? (
          <ErrorNotice
            error={data.error}
            retry={() => {
              if (
                readAt &&
                data.error instanceof APIError &&
                data.error.code === "FLEET_CURSOR_EXPIRED"
              ) {
                setParams(
                  (old) => {
                    const next = new URLSearchParams(old);
                    next.delete("read_at");
                    return next;
                  },
                  { replace: true },
                );
              } else {
                void data.refetch();
              }
            }}
          />
        ) : (
          empty
        )}
      </div>
    );
  const scope = "/projects/" + asset.project_id;
  const dep = asset.deployment_id
    ? "?deployment_id=" + asset.deployment_id
    : "";
  const context = {
    asset,
    headers: headers!,
    asOf: data.data!.as_of,
    queryKey: [
      "fleet",
      "evidence",
      session?.user.user_id,
      asset.project_id,
      asset.deployment_id,
      asset.asset_id,
      data.data!.as_of,
    ],
    text,
  };
  const selectGPU = (id: string) =>
    setParams((old) => {
      const next = new URLSearchParams(old);
      next.set("detail", "gpu");
      next.set("gpu_id", id);
      return next;
    });
  const historyURL = new URLSearchParams(dep.slice(1));
  historyURL.set("view", "history");
  const unavailable = text("无可用观测", "No observation");
  const bmcEvidence = bmc.error ? undefined : bmc.data;
  const bmcState = bmc.isFetching
    ? text("读取中", "Loading")
    : bmc.error
      ? text("读取失败", "Read failed")
      : bmcEvidence?.access_state
        ? oobStatus(bmcEvidence.access_state, text)
        : unavailable;
  const states = [
    ["BMC", bmcState],
    [
      text("操作系统可达性", "OS reachability"),
      text("无连续观测", "No live observation"),
    ],
    [text("Agent 心跳", "Agent heartbeat"), text("未接入", "Not connected")],
    [text("监控新鲜度", "Monitor freshness"), text("未接入", "Not connected")],
  ] as const;
  return (
    <div className="min-w-0 space-y-5">
      <FleetBackLink to={back} />
      <header className="flex flex-wrap items-start justify-between gap-3">
        <div className="min-w-0">
          <p className="mb-1 text-sm text-muted-foreground">
            {asset.project_name}
            {asset.deployment_name && " / " + asset.deployment_name}
          </p>
          <h1 className="break-words">{asset.display_name}</h1>
          <div className="mt-2 flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted-foreground">
            {asset.model_name && <span>{asset.model_name}</span>}
            {asset.serial && <span>SN {asset.serial}</span>}
            <span>
              {asset.rack_name
                ? asset.rack_name +
                  (asset.u_start ? " · U" + asset.u_start : "")
                : text("位置未登记", "Location not recorded")}
            </span>
            <Badge variant="outline">{factLabel(asset.fact_state, text)}</Badge>
          </div>
          <div className="mt-2">
            <CopyValue value={asset.asset_id} />
          </div>
        </div>
        <div className="flex flex-wrap gap-2">
          <Button asChild variant="outline" size="sm">
            <Link to={scope + "/cmdb/assets/" + assetId + dep}>
              {text("资产 360", "Asset 360")}
              <ArrowUpRight />
            </Link>
          </Button>
          {asset.permissions.provision && (
            <Button asChild variant="outline" size="sm">
              <Link to={scope + "/provision/hardware/" + assetId + dep}>
                {text("硬件管理", "Manage hardware")}
                <ArrowUpRight />
              </Link>
            </Button>
          )}
        </div>
      </header>
      <dl className="grid gap-2 rounded-xl border bg-card px-4 py-3 sm:grid-cols-4">
        {(
          [
            ["CPU", asset.cpu_count, Cpu],
            ["GPU", asset.gpu_count, Server],
            [text("内存条", "DIMMs"), asset.memory_count, HardDrive],
            ["NIC / HCA / DPU", asset.nic_count, Network],
          ] as const
        ).map(([name, count, Icon]) => (
          <div key={name} className="flex items-center gap-2 text-sm">
            <Icon className="size-4 text-muted-foreground" />
            <dt className="text-muted-foreground">{name}</dt>
            <dd className="ml-auto tabular-nums font-medium sm:mr-3">
              {count || "—"}
            </dd>
          </div>
        ))}
      </dl>
      <Tabs
        value={tab}
        onValueChange={(value) =>
          setParams(
            (current) => {
              current.set("detail", value);
              return current;
            },
            { replace: true },
          )
        }
      >
        <TabsList className="flex h-auto max-w-full justify-start overflow-x-auto">
          {Object.entries(labels).map(([key, label]) => (
            <TabsTrigger key={key} value={key}>
              {label}
            </TabsTrigger>
          ))}
        </TabsList>
        <TabsContent value="overview" className="space-y-4">
          <OperatingStates
            states={states}
            observedAt={bmcEvidence?.observed_at}
            text={text}
          />
          <section className="rounded-xl border bg-card p-4 text-sm">
            <h2 className="font-semibold">
              {text("设备证据与范围", "Device evidence and scope")}
            </h2>
            <p className="mt-2 text-muted-foreground">
              {text("清单读取时间", "Inventory read time")} ·{" "}
              <DateValue value={context.asOf} />
            </p>
            <p className="mt-1 text-muted-foreground">
              {text("软件观测时间", "Software observed at")} ·{" "}
              <DateValue value={asset.observed_at} />
            </p>
          </section>
        </TabsContent>
        <TabsContent
          value="hardware"
          className="rounded-xl border bg-card px-4"
        >
          <HardwareEvidence context={context} selectGPU={selectGPU} />
        </TabsContent>
        <TabsContent value="gpu">
          <GPUEvidence
            context={context}
            gpuId={params.get("gpu_id")}
            selectGPU={selectGPU}
          />
        </TabsContent>
        <TabsContent value="network" className="rounded-xl border bg-card px-4">
          <NetworkEvidence context={context} />
        </TabsContent>
        <TabsContent
          value="identity"
          className="rounded-xl border bg-card px-4"
        >
          <IdentityEvidence context={context} ci={asset.asset_id} />
        </TabsContent>
        <TabsContent value="software" className="space-y-4">
          <div className="rounded-xl border bg-card px-4">
            <dl>
              {Object.entries(asset.software ?? {})
                .sort(([a], [b]) => a.localeCompare(b))
                .map(([key, value]) => (
                  <div
                    className="grid gap-1 border-b py-3 text-sm last:border-0 sm:grid-cols-[12rem_1fr]"
                    key={key}
                  >
                    <dt className="text-muted-foreground">
                      {key.toUpperCase().replaceAll("_", " ")}
                    </dt>
                    <dd>{value}</dd>
                  </div>
                ))}
            </dl>
            {asset.observed_at ? (
              <p className="py-3 text-xs text-muted-foreground">
                {text("最近观测", "Last observed")}{" "}
                <DateValue value={asset.observed_at} />
              </p>
            ) : (
              empty
            )}
          </div>
          <ObservationEvidence context={context} field="software.installed" />
        </TabsContent>
        <TabsContent value="operations" className="space-y-4">
          <OperatingStates
            states={states}
            observedAt={bmcEvidence?.observed_at}
            text={text}
          />
          {bmc.error && (
            <ErrorNotice error={bmc.error} retry={() => bmc.refetch()} />
          )}
          {asset.permissions.provision && (
            <div className="rounded-xl border bg-card p-4 text-sm">
              <h2 className="font-semibold">
                {text("Provision 操作", "Provision operations")}
              </h2>
              <Link
                className="mt-2 inline-block text-primary hover:underline"
                to={scope + "/provision/hardware?" + historyURL}
              >
                {text(
                  "查看此项目范围的硬件操作记录",
                  "View hardware operations for this project scope",
                )}
              </Link>
            </div>
          )}
        </TabsContent>
        <TabsContent value="health" className="space-y-4">
          {bmc.error && (
            <ErrorNotice error={bmc.error} retry={() => bmc.refetch()} />
          )}
          {bmc.isFetching && <Skeleton className="h-28" />}
          <section className="rounded-xl border bg-card p-4 text-sm">
            <h2 className="font-semibold">
              {text("BMC 固件部件检查", "BMC firmware component checks")}
            </h2>
            {bmcEvidence?.firmware.some((item) => !!item.health) ? (
              <>
                <p className="mt-2 text-xs text-muted-foreground">
                  {text("来源", "Source")} · Provision / BMC ·{" "}
                  <DateValue value={bmcEvidence.observed_at} />
                </p>
                <ul className="mt-2 divide-y">
                  {bmcEvidence.firmware
                    .filter((item) => !!item.health)
                    .map((item) => (
                      <li
                        className="flex flex-wrap justify-between gap-2 py-2"
                        key={item.uri}
                      >
                        <span>{item.name || item.uri}</span>
                        <Badge variant="outline">{item.health}</Badge>
                      </li>
                    ))}
                </ul>
              </>
            ) : (
              empty
            )}
            <p className="mt-2 text-xs text-muted-foreground">
              {text(
                "实时硬件监控未接入。",
                "Live hardware monitoring is not connected.",
              )}
            </p>
          </section>
        </TabsContent>
        <TabsContent value="history">
          <ServerHistory context={context} />
        </TabsContent>
      </Tabs>
    </div>
  );
}

function OperatingStates({
  states,
  observedAt,
  text,
}: {
  states: ReadonlyArray<readonly [string, string]>;
  observedAt?: string | null;
  text: (zh: string, en: string) => string;
}) {
  return (
    <section className="rounded-xl border bg-card p-4">
      <dl className="grid grid-cols-2 gap-4 text-sm lg:grid-cols-4">
        {states.map(([label, value]) => (
          <div key={label}>
            <dt className="text-muted-foreground">{label}</dt>
            <dd className="mt-1 font-medium">{value}</dd>
          </div>
        ))}
      </dl>
      {observedAt && (
        <p className="mt-3 text-xs text-muted-foreground">
          {text("最近一次 BMC 检查", "Most recent BMC check")} ·{" "}
          <DateValue value={observedAt} />
        </p>
      )}
    </section>
  );
}

function oobStatus(state: string, text: (zh: string, en: string) => string) {
  switch (state) {
    case "reachable":
      return text("最近验证可达", "Last checked reachable");
    case "unavailable":
      return text("不可达", "Unavailable");
    case "auth_failed":
      return text("认证失败", "Authentication failed");
    case "permission_denied":
      return text("权限不足", "Permission denied");
    case "unsupported":
      return text("设备不支持", "Unsupported");
    case "tls_error":
      return text("证书验证失败", "Certificate rejected");
    default:
      return text("未验证", "Not checked");
  }
}
