import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { Link } from "react-router-dom";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Skeleton } from "@keel/ui/components/skeleton";
import { CopyValue, DateValue, ErrorNotice } from "../admin/common";
import { useProvisionBaseline } from "../provision/Execution";
import {
  InventoryEvidence,
  InventoryRows,
} from "../provision/InventoryEvidence";
import { factLabel } from "./Workspace";
import {
  deviceTypeLabel,
  FleetMeasures,
  linkToServer,
  provisionStateLabel,
  type FleetServer,
} from "./presentation";

type Schema = components["schemas"];
type Text = (zh: string, en: string) => string;
type Page<T> = { items: T[]; next_cursor?: string | null };
type Context = {
  asset: FleetServer;
  headers: Record<string, string>;
  queryKey: unknown[];
  text: Text;
  asOf: string;
};

export const isCI = (value: string | undefined | null): value is string =>
  !!value && /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i.test(value);

function useEvidencePages<P extends Page<unknown>>(
  key: unknown[],
  read: (signal: AbortSignal, cursor?: string) => Promise<P>,
) {
  return useInfiniteQuery({
    queryKey: key,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) => read(signal, pageParam),
    getNextPageParam: (page) => page.next_cursor ?? undefined,
    retry: false,
  });
}

export function RackMemberEvidence({
  context,
  back,
}: {
  context: Context;
  back: string;
}) {
  const { asset, asOf, queryKey, text } = context;
  const members = useEvidencePages(
    [...queryKey, "rack-members"],
    (signal, cursor) =>
      api
        .GET("/fleet/inventory", {
          signal,
          params: {
            query: {
              scope: asset.deployment_id ? "deployment" : "project",
              project_id: asset.project_id,
              deployment_id: asset.deployment_id,
              read_at: asOf,
              view: "servers",
              parent_asset_ci_id: asset.asset_id,
              limit: 25,
              cursor,
            },
          },
        })
        .then(unwrap),
  );
  return (
    <section className="rounded-xl border bg-card px-4 pt-4">
      <h2 className="text-base font-semibold">
        {text("已登记的整柜成员", "Registered rack members")}
      </h2>
      <EvidenceRows
        query={members}
        text={text}
        render={(member) => (
          <div
            key={member.asset_id}
            className="grid gap-2 py-3 text-sm sm:grid-cols-[minmax(0,1fr)_auto]"
          >
            <div className="min-w-0">
              <Link
                className="break-words font-medium hover:underline"
                to={linkToServer(
                  member.project_id,
                  member.deployment_id,
                  member.asset_id,
                  back,
                  undefined,
                  asOf,
                )}
              >
                {member.display_name}
              </Link>
              <p className="mt-1 break-words text-xs text-muted-foreground">
                {[
                  deviceTypeLabel(member, text),
                  member.model_name,
                  member.assembly_template_path,
                  member.serial,
                ]
                  .filter(Boolean)
                  .join(" · ")}
              </p>
            </div>
            <div className="flex flex-wrap items-center gap-3">
              <FleetMeasures asset={member} text={text} compact />
              <Badge variant="outline">
                {factLabel(member.fact_state, text)}
              </Badge>
            </div>
          </div>
        )}
      />
    </section>
  );
}

function EvidenceRows<T>({
  query,
  text,
  render,
}: {
  query: ReturnType<typeof useEvidencePages<Page<T>>>;
  text: Text;
  render: (item: T) => ReactNode;
}) {
  if (query.error)
    return <ErrorNotice error={query.error} retry={() => query.refetch()} />;
  if (query.isPending) return <Skeleton className="my-4 h-36" />;
  const items = query.data.pages.flatMap((page) => page.items);
  return (
    <>
      {items.length ? (
        <div className="divide-y">{items.map(render)}</div>
      ) : (
        <p className="py-6 text-sm text-muted-foreground">
          {text("此设备暂无相关记录。", "No records for this device.")}
        </p>
      )}
      {query.hasNextPage && (
        <Button
          className="my-3"
          variant="outline"
          size="sm"
          disabled={query.isFetchingNextPage}
          onClick={() => void query.fetchNextPage()}
        >
          {text("加载更多", "Load more")}
        </Button>
      )}
    </>
  );
}

export function HardwareEvidence({
  context,
  selectGPU,
}: {
  context: Context;
  selectGPU: (ci: string) => void;
}) {
  const { asset, headers, text, queryKey } = context;
  const components = useEvidencePages(
    [...queryKey, "components"],
    (signal, cursor) =>
      api
        .GET("/cmdb/assets/{assetId}/components", {
          signal,
          headers,
          params: {
            path: { assetId: asset.asset_id },
            query: { cursor, limit: 25 },
          },
        })
        .then(unwrap),
  );
  return (
    <EvidenceRows
      query={components}
      text={text}
      render={(item) => (
        <div
          className="flex flex-wrap items-center justify-between gap-3 py-3 text-sm"
          key={item.ci_id}
        >
          <div>
            <p className="font-medium">{item.display_name}</p>
            <p className="mt-1 text-xs text-muted-foreground">
              {[item.component_type, item.slot_name, item.parent_display_name]
                .filter(Boolean)
                .join(" · ")}
            </p>
            <details className="mt-2 text-xs text-muted-foreground">
              <summary className="cursor-pointer">
                {text("组件与观测证据", "Component and observation evidence")}
              </summary>
              <CopyValue value={item.ci_id} />
              {item.provenance.map((p, index) => (
                <div key={p.evidence_ref + index} className="mt-1 break-all">
                  {p.source_system} · {p.collector_version} ·{" "}
                  <DateValue value={p.observed_at} /> · {p.evidence_ref}
                </div>
              ))}
            </details>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Badge variant="outline">{factLabel(item.fact_state, text)}</Badge>
            {item.component_type === "gpu" && (
              <Button
                variant="outline"
                size="sm"
                onClick={() => selectGPU(item.ci_id)}
              >
                {text("GPU 详情", "GPU details")}
              </Button>
            )}
          </div>
        </div>
      )}
    />
  );
}

export function ProvisionBaselineEvidence({ context }: { context: Context }) {
  const { asset, headers, queryKey, text } = context;
  const baselineId = asset.permissions.provision
    ? asset.provision?.baseline_id
    : undefined;
  const baseline = useProvisionBaseline(queryKey, baselineId, headers);
  if (!baselineId) return null;
  if (baseline.isPending) return <Skeleton className="h-28" />;
  if (baseline.error)
    return (
      <ErrorNotice error={baseline.error} retry={() => baseline.refetch()} />
    );
  const collected = baseline.data.collected_at;
  return (
    <section className="space-y-3 rounded-xl border bg-card p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-base font-semibold">
          {text("Provision 采集证据", "Provision collection evidence")}
        </h2>
        <Badge variant="outline">
          {provisionStateLabel(baseline.data.state, text)}
        </Badge>
      </div>
      <p className="text-sm text-muted-foreground">
        {collected
          ? text(
              "Provision 从设备采集这些记录。部件登记由 CMDB 管理。",
              "Provision collected these device records. CMDB maintains the registered components.",
            )
          : text("暂无设备采集时间。", "No device collection time recorded.")}
        {collected && (
          <>
            {" · "}
            <DateValue value={collected} />
          </>
        )}
      </p>
      <InventoryEvidence
        baseline={baseline.data}
        expectedGPUCount={asset.expected_gpu_count}
        full
      />
    </section>
  );
}

export function RedfishHardwareEvidence({
  device,
  text,
}: {
  device: Schema["ProvisionOobDevice"];
  text: Text;
}) {
  const coverage = device.inventory_coverage;
  const rows = device.inventory ?? [];
  if (!coverage && !rows.length) return null;
  const sourceNames: Record<string, string> = {
    cpu: "CPU",
    memory: text("内存", "Memory"),
    storage: text("存储集合", "Storage collection"),
    storage_controller: text("存储控制器", "Storage controllers"),
    drive: text("物理磁盘", "Physical drives"),
    storage_volume: text("逻辑卷", "Logical volumes"),
    psu: text("电源", "Power supplies"),
  };
  const sourceStates = {
    observed: text("已观测", "Observed"),
    not_advertised: text("设备未提供", "Not advertised by device"),
    partial: text("部分可用", "Partially available"),
    unavailable: text("读取失败", "Read unavailable"),
  };
  return (
    <section className="space-y-3 rounded-xl border bg-card p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-base font-semibold">
          {text("Redfish 硬件观测", "Redfish hardware observations")}
        </h2>
        {device.environment === "simulator" && (
          <Badge variant="outline">{text("SIM 设备", "SIM device")}</Badge>
        )}
      </div>
      {coverage?.observed_at && (
        <p className="text-sm text-muted-foreground">
          {text("观测时间", "Observed at")} ·{" "}
          <DateValue value={coverage.observed_at} />
        </p>
      )}
      {coverage?.source_states && (
        <dl className="grid gap-x-4 gap-y-2 text-sm sm:grid-cols-2 xl:grid-cols-3">
          {Object.entries(coverage.source_states).map(([kind, state]) => (
            <div
              key={kind}
              className="flex items-center justify-between gap-3 border-b pb-2"
            >
              <dt>{sourceNames[kind] ?? kind}</dt>
              <dd className="text-right text-muted-foreground">
                {coverage.counts[kind] !== undefined && (
                  <>{coverage.counts[kind]} · </>
                )}
                {sourceStates[state]}
              </dd>
            </div>
          ))}
        </dl>
      )}
      {coverage?.truncated && (
        <p className="text-sm text-muted-foreground">
          {text("采集已达到读取上限。", "Collection reached its read limit.")}
        </p>
      )}
      {rows.length > 0 && <InventoryRows inventory={rows} />}
    </section>
  );
}

export function NetworkEvidence({ context }: { context: Context }) {
  const { asset, headers, asOf, text, queryKey } = context;
  const interfaces = useEvidencePages(
    [...queryKey, "interfaces", asOf],
    (signal, cursor) =>
      api
        .GET("/cmdb/assets/{assetId}/interfaces", {
          signal,
          headers,
          params: {
            path: { assetId: asset.asset_id },
            query: { cursor, limit: 25, valid_at: asOf, known_at: asOf },
          },
        })
        .then(unwrap),
  );
  return (
    <EvidenceRows
      query={interfaces}
      text={text}
      render={(item) => (
        <div
          key={item.ci_id}
          className="grid gap-2 py-3 text-sm sm:grid-cols-[1fr_1fr_auto]"
        >
          <div>
            <p className="font-medium">{item.name}</p>
            <p className="mt-1 text-xs text-muted-foreground">
              {item.component_display_name || item.interface_kind}
            </p>
          </div>
          <div className="break-all text-muted-foreground">
            {item.mac_address || "—"} · {item.network_purpose || "—"}
          </div>
          <div className="flex items-center gap-2">
            <Badge variant="outline">{factLabel(item.fact_state, text)}</Badge>
            <CopyValue value={item.interface_id} />
          </div>
        </div>
      )}
    />
  );
}

export function IdentityEvidence({
  context,
  ci,
}: {
  context: Context;
  ci: string;
}) {
  const { headers, asOf, text, queryKey } = context;
  const aliases = useEvidencePages(
    [...queryKey, "external-refs", ci, asOf],
    (signal, cursor) =>
      api
        .GET("/cmdb/ci/{ciId}/external-refs", {
          signal,
          headers,
          params: {
            path: { ciId: ci },
            query: { cursor, limit: 25, valid_at: asOf, known_at: asOf },
          },
        })
        .then(unwrap),
  );
  return (
    <EvidenceRows
      query={aliases}
      text={text}
      render={(ref) => (
        <div key={ref.external_ref_id} className="py-3 text-sm">
          <div className="flex flex-wrap items-center gap-2">
            <span className="font-medium">{ref.identifier_type}</span>
            <Badge variant="outline">{ref.verification_state}</Badge>
          </div>
          <p className="mt-1 break-all font-mono text-xs">
            {ref.identifier_value}
          </p>
          <p className="mt-1 text-xs text-muted-foreground">
            {[ref.provider, ref.provider_instance, ref.generation]
              .filter(Boolean)
              .join(" · ")}
            {ref.scope_ci_id && (
              <>
                {" "}
                · {text("范围 CI", "Scope CI")} <code>{ref.scope_ci_id}</code>
              </>
            )}
            {" · "}
            <DateValue value={ref.last_seen_at} />
          </p>
        </div>
      )}
    />
  );
}

export function GPUEvidence({
  context,
  gpuId,
  selectGPU,
}: {
  context: Context;
  gpuId: string | null;
  selectGPU: (id: string) => void;
}) {
  const { asset, text, queryKey } = context;
  const rack = asset.fleet_kind === "rack_scale";
  const scope = {
    scope: asset.deployment_id ? ("deployment" as const) : ("project" as const),
    project_id: asset.project_id,
    deployment_id: asset.deployment_id,
    read_at: context.asOf,
    view: "gpus" as const,
    ...(rack
      ? { parent_asset_ci_id: asset.asset_id }
      : { asset_id: asset.asset_id }),
  };
  const directory = useEvidencePages(
    [...queryKey, "physical-gpus"],
    (signal, cursor) =>
      api
        .GET("/fleet/inventory", {
          signal,
          params: { query: { ...scope, cursor, limit: 25 } },
        })
        .then(unwrap)
        .then((page) => ({
          items: page.gpus ?? [],
          next_cursor: page.next_cursor,
        })),
  );
  const match = directory.error
    ? undefined
    : directory.data?.pages
        .flatMap((page) => page.items)
        .find((item) => item.ci_id === gpuId);
  const exact = useQuery({
    queryKey: [...queryKey, "physical-gpu", gpuId],
    enabled: !!gpuId && isCI(gpuId) && !match,
    queryFn: ({ signal }) =>
      api
        .GET("/fleet/inventory", {
          signal,
          params: { query: { ...scope, q: gpuId!, limit: 1 } },
        })
        .then(unwrap),
    retry: false,
  });
  const selected =
    match ||
    (!exact.error
      ? exact.data?.gpus?.find((item) => item.ci_id === gpuId)
      : undefined);
  const selectedPending =
    (!!gpuId && directory.isPending) ||
    (!!gpuId && isCI(gpuId) && exact.isPending && !match);
  return (
    <div className="space-y-4">
      <section className="rounded-xl border bg-card px-4 pt-4">
        <h2 className="text-base font-semibold">
          {text("物理 GPU", "Physical GPUs")}
        </h2>
        <EvidenceRows
          query={directory}
          text={text}
          render={(item) => (
            <div
              key={item.ci_id}
              className="flex flex-wrap items-center justify-between gap-2 py-3 text-sm"
            >
              <div>
                <p className="font-medium">{item.display_name}</p>
                <p className="mt-1 break-all text-xs text-muted-foreground">
                  {[
                    rack ? item.server_name : undefined,
                    item.model_name,
                    item.gpu_uuid,
                    item.pci_bdf,
                  ]
                    .filter(Boolean)
                    .join(" · ") || item.ci_id}
                </p>
              </div>
              <Button
                variant="outline"
                size="sm"
                aria-pressed={selected?.ci_id === item.ci_id}
                onClick={() => selectGPU(item.ci_id)}
              >
                {text("查看 GPU", "Inspect GPU")}
              </Button>
            </div>
          )}
        />
      </section>
      {selected ? (
        <GPUIdentityAndMIG
          context={{
            ...context,
            headers: {
              "X-Project-ID": selected.project_id,
              ...(selected.deployment_id
                ? { "X-Deployment-ID": selected.deployment_id }
                : {}),
            },
          }}
          gpu={selected}
        />
      ) : selectedPending ? (
        <Skeleton className="h-32" />
      ) : gpuId ? (
        <p
          role="status"
          className="rounded-xl border bg-card p-4 text-sm text-muted-foreground"
        >
          {text(
            "当前设备范围内未找到该 GPU CI。",
            "This GPU CI was not found in the current device scope.",
          )}
        </p>
      ) : null}
    </div>
  );
}

function GPUIdentityAndMIG({
  context,
  gpu,
}: {
  context: Context;
  gpu: Schema["FleetGpu"];
}) {
  const { headers, asOf, text, queryKey } = context;
  const resources = useEvidencePages(
    [...queryKey, "mig-resources", gpu.ci_id, asOf],
    (signal, cursor) =>
      api
        .GET("/cmdb/gpus/{gpuId}/mig-resources", {
          signal,
          headers,
          params: {
            path: { gpuId: gpu.ci_id },
            query: { cursor, limit: 25, valid_at: asOf, known_at: asOf },
          },
        })
        .then(unwrap),
  );
  const generation = resources.data?.pages[0];
  return (
    <div className="grid gap-4 xl:grid-cols-2">
      <section className="rounded-xl border bg-card px-4 pt-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h3 className="font-semibold">
            {gpu.display_name} · {text("GPU 身份", "GPU identity")}
          </h3>
          <CopyValue value={gpu.ci_id} />
        </div>
        <IdentityEvidence context={context} ci={gpu.ci_id} />
      </section>
      <section className="rounded-xl border bg-card px-4 pt-4">
        <h3 className="font-semibold">{text("MIG 资源", "MIG resources")}</h3>
        {generation?.generation && (
          <p className="mt-2 break-all text-xs text-muted-foreground">
            {text("配置代际", "Configuration generation")} ·{" "}
            {generation.generation} ·{" "}
            <DateValue value={generation.observed_at} />
          </p>
        )}
        <EvidenceRows
          query={resources}
          text={text}
          render={({ resource }) => (
            <div key={resource.resource_ci_id} className="py-3 text-sm">
              <p className="font-medium">
                {resource.profile} · GI {resource.gi_id}
                {resource.compute_instance_id != null &&
                  ` · CI ${resource.compute_instance_id}`}
              </p>
              <p className="mt-1 break-all text-xs text-muted-foreground">
                {resource.mig_uuid || resource.resource_ci_id}
              </p>
            </div>
          )}
        />
      </section>
    </div>
  );
}

export function ObservationEvidence({
  context,
  field = "all",
}: {
  context: Context;
  field?: string;
}) {
  const { asset, headers, asOf, text, queryKey } = context;
  const observations = useEvidencePages(
    [...queryKey, "observations", field, asOf],
    (signal, cursor) =>
      api
        .GET("/cmdb/assets/{assetId}/observations", {
          signal,
          headers,
          params: {
            path: { assetId: asset.asset_id },
            query: { cursor, limit: 25, field_path: field, known_at: asOf },
          },
        })
        .then(unwrap),
  );
  return (
    <div className="rounded-xl border bg-card px-4 pt-4">
      <h3 className="font-semibold">
        {text("观测来源", "Observation receipts")}
      </h3>
      <EvidenceRows
        query={observations}
        text={text}
        render={(item) => (
          <details className="py-3 text-sm" key={item.observation_id}>
            <summary className="cursor-pointer font-medium">
              {item.assertion.field_path} · {item.status}
            </summary>
            <dl className="mt-2 space-y-1 break-all text-xs text-muted-foreground">
              <div>
                {text("来源", "Source")} · {item.provenance.source_system} ·{" "}
                {item.provenance.collector_version}
              </div>
              <div>
                {text("来源版本", "Source revision")} ·{" "}
                {item.provenance.source_revision_id}
              </div>
              <div>
                {text("观测时间", "Observed at")} ·{" "}
                <DateValue value={item.provenance.observed_at} />
              </div>
              <div>
                {text("入库时间", "Received at")} ·{" "}
                <DateValue value={item.provenance.received_at} />
              </div>
              <div>
                {text("证据", "Evidence")} · {item.provenance.evidence_ref}
              </div>
            </dl>
            <pre className="mt-2 max-h-48 overflow-auto rounded-md bg-muted p-2 text-xs">
              {JSON.stringify(item.assertion.value, null, 2)}
            </pre>
          </details>
        )}
      />
    </div>
  );
}

export function ServerHistory({ context }: { context: Context }) {
  const { asset, headers, asOf, text, queryKey } = context;
  const history = useEvidencePages(
    [...queryKey, "history", asOf],
    (signal, cursor) =>
      api
        .GET("/cmdb/ci/{ciId}/history", {
          signal,
          headers,
          params: {
            path: { ciId: asset.asset_id },
            query: { cursor, limit: 25, known_at: asOf },
          },
        })
        .then(unwrap),
  );
  return (
    <div className="grid gap-4 xl:grid-cols-2">
      <section className="rounded-xl border bg-card px-4 pt-4">
        <h3 className="font-semibold">{text("资产变更", "Asset changes")}</h3>
        <EvidenceRows
          query={history}
          text={text}
          render={(event) => (
            <div
              className="flex flex-wrap justify-between gap-2 py-3 text-sm"
              key={event.event_id}
            >
              <div>
                <p className="font-medium">
                  {event.event_type} · r{event.aggregate_revision}
                </p>
                <p className="mt-1 text-xs text-muted-foreground">
                  {event.reason ?? event.changed_fields.join(" · ")}
                </p>
              </div>
              <DateValue value={event.recorded_from} />
            </div>
          )}
        />
      </section>
      <ObservationEvidence context={context} />
    </div>
  );
}
