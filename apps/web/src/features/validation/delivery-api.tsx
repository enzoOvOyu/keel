import { useRef } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowRight, ChevronRight } from "lucide-react";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Link, useNavigate } from "@/routing";
import { DateValue } from "../admin/common";
import {
  headingValue,
  newRequestKey,
  runPath,
  StatusBadge,
  useCopy,
  useFilters,
  useLabel,
  useValidationScope,
  writeHeaders,
} from "./shared";

export type Schema = components["schemas"];
export type Check = Schema["LifecycleDeliveryCheck"];
export type Baselines = Schema["LifecycleDeliveryBaselines"];
export type Run = Schema["LifecycleRun"];
export type DeliveryScope = Schema["LifecycleDeliveryScope"];
export type Row = NonNullable<
  Schema["LifecycleDeliveryWorkspace"]["rows"]
>[number];
export type Family = Row["cells"][number]["family"];
export type Phase = NonNullable<Schema["LifecycleDeliveryWorkspace"]["phase"]>;
export type Start = Schema["LifecycleDeliveryRequest"];

export const families = [
  "planning",
  "network",
  "hardware",
  "gpu",
  "software",
  "performance",
] as const satisfies readonly Family[];
export const phases = [
  "planning",
  "network_implementation",
  "installed",
] as const satisfies readonly Phase[];
const scopeTypes = [
  "project",
  "rack",
  "asset",
  "fabric_delivery",
  "provision_delivery",
  "network_group",
  "unplaced",
] as const satisfies readonly DeliveryScope["type"][];
export const sourceStages = [
  ["planning", "kickoff"],
  ["fabric", "fabric"],
  ["provision", "provision"],
] as const;

const owners = {
  kickoff: {
    href: "/kickoff/scenarios?scenario=topology",
    permission: "kickoff.scenario.read",
  },
  fabric: { href: "/fabric/workbench/results", permission: "fabric.read" },
  provision: {
    href: "/provision/workbench/results?section=delivery",
    permission: "provision.read",
  },
  cmdb: { href: "/cmdb/assets", permission: "cmdb.assets.read" },
  topology: { href: "/topology/cabling", permission: "topology.read" },
} as const;

export function selected<T extends string>(
  values: readonly T[],
  value: string | null,
) {
  return values.find((candidate) => candidate === value);
}

export function deliveryScopeSearch(params: URLSearchParams, run?: Run) {
  const scope = new URLSearchParams();
  for (const key of ["scope_type", "scope_id", "phase"]) {
    const value = params.get(key);
    if (value) scope.set(key, value);
  }
  if (run?.delivery_scope) {
    scope.set("scope_type", run.delivery_scope.type);
    if (run.delivery_scope.id) scope.set("scope_id", run.delivery_scope.id);
    else scope.delete("scope_id");
  }
  if (run?.delivery_phase) scope.set("phase", run.delivery_phase);
  return scope;
}

export function withDeliveryScope(
  path: string,
  params: URLSearchParams,
  run?: Run,
) {
  const target = new URL(path, window.location.origin);
  for (const [key, value] of deliveryScopeSearch(params, run)) {
    if (!target.searchParams.has(key)) target.searchParams.set(key, value);
  }
  return target.pathname + target.search + target.hash;
}

export function scopeKey(scope: DeliveryScope) {
  return scope.type + (scope.id ? ":" + scope.id : "");
}

export const cellId = (scope: DeliveryScope, family: Family) =>
  "delivery-" + scopeKey(scope) + "-" + family;

export function useDeliveryWorkbench(enabled = true) {
  const scope = useValidationScope();
  const [params] = useFilters();
  const query = {
    scope_type: selected(scopeTypes, params.get("scope_type")),
    scope_id: params.get("scope_id") || undefined,
    phase: selected(phases, params.get("phase")),
    q: params.get("q")?.trim().slice(0, 120) || undefined,
    cursor: params.get("matrix_cursor") || undefined,
  };
  return useQuery({
    queryKey: [...scope.key, "delivery", query],
    enabled,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/delivery", { params: { query }, signal }),
      ),
    refetchInterval: ({ state }) =>
      isDeliveryActive(state.data?.latest_run?.state) ? 2500 : false,
  });
}

export function useStartDelivery(stayInWorkspace = false) {
  const request = useRef<{ body: string; key: string }>(undefined);
  const scope = useValidationScope();
  const client = useQueryClient();
  const navigate = useNavigate();
  const [params, update] = useFilters();
  return useMutation({
    mutationFn: async (body?: Start) => {
      const payload = JSON.stringify(body);
      if (!request.current || request.current.body !== payload)
        request.current = { body: payload, key: newRequestKey() };
      return unwrap(
        await api.POST("/validation/delivery/checks", {
          params: { header: writeHeaders(request.current.key) },
          body: body ?? {},
        }),
      );
    },
    onSuccess: (run) => {
      request.current = undefined;
      client.setQueryData([...scope.key, "run", run.id], run);
      void client.invalidateQueries({ queryKey: [...scope.key, "delivery"] });
      void client.invalidateQueries({ queryKey: [...scope.key, "runs"] });
      if (stayInWorkspace) update({ active_run: run.id });
      else navigate(withDeliveryScope(runPath(run.id), params, run));
    },
  });
}

export function isDeliveryActive(state?: string) {
  return state === "queued" || state === "running";
}

export function useComparisonTitle() {
  const t = useCopy();
  const label = useLabel();
  return (run: Run) =>
    run.delivery_baselines
      ? t("deliveryWorkbench")
      : label("types", run.request.comparison_type);
}

export function deliveryCheckName(
  check: Pick<Check, "key" | "label">,
  t: ReturnType<typeof useTranslation>["t"],
) {
  return t(`validation.deliveryCheckMap.${check.key}`, {
    defaultValue: check.label,
  });
}

export function DeliverySourceLink({
  action,
  assetId,
}: {
  action: Check["action"];
  assetId?: string;
}) {
  const t = useCopy();
  const scope = useValidationScope();
  const owner = owners[action];
  if (
    !scope.permissions.includes(owner.permission) ||
    (action === "topology" && !scope.permissions.includes("cmdb.assets.read"))
  ) {
    return (
      <span className="text-xs text-muted-foreground">
        {t("deliveryOwnerDenied")}
      </span>
    );
  }
  const href =
    assetId && action === "cmdb"
      ? "/cmdb/assets/" + assetId
      : assetId && action === "fabric"
        ? "/fabric/devices/" + assetId
        : assetId && action === "provision"
          ? "/provision/workbench/plan?" + new URLSearchParams({ q: assetId })
          : owner.href;
  return (
    <Link
      to={href}
      className="inline-flex min-h-8 items-center gap-1.5 text-sm font-medium text-primary hover:underline"
    >
      {t(`deliveryAction_${action}`)}
      <ArrowRight className="size-3.5" aria-hidden />
    </Link>
  );
}

export function DeliveryBaselines({
  baselines,
  frozen = false,
}: {
  baselines: Baselines;
  frozen?: boolean;
}) {
  const t = useCopy();
  return (
    <details className="min-w-0 rounded-xl border bg-card">
      <summary className="flex cursor-pointer list-none flex-wrap items-center gap-x-3 gap-y-1 px-4 py-3 text-sm marker:content-none [&::-webkit-details-marker]:hidden">
        <ChevronRight
          className="size-4 text-muted-foreground [[open]>&]:rotate-90"
          aria-hidden
        />
        <span className="font-medium">
          {t(frozen ? "pinnedDeliveryEvidence" : "deliveryEvidence")}
        </span>
        <span className="text-xs text-muted-foreground">
          {sourceStages.filter(([stage]) => !!baselines[stage]).length} /{" "}
          {sourceStages.length}
        </span>
      </summary>
      <ul className="grid divide-y border-t sm:grid-cols-3 sm:divide-x sm:divide-y-0">
        {sourceStages.map(([stage, owner]) => {
          const source = baselines[stage];
          const id = source?.revision_id ?? source?.id;
          return (
            <li className="min-w-0 space-y-2 px-4 py-3.5" key={stage}>
              <div className="flex flex-wrap items-center gap-2">
                <h3 className="text-sm font-medium">
                  {t(`deliveryStage_${stage}`)}
                </h3>
                <StatusBadge
                  value={source ? "attached" : "missing_evidence"}
                  group="deliveryStates"
                />
              </div>
              {source ? (
                <div className="flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
                  <DateValue value={source.captured_at ?? source.known_at} />
                  {id && <code title={id}>{headingValue(id)}</code>}
                </div>
              ) : (
                <p className="text-xs text-muted-foreground">
                  {t(`deliveryMissing_${stage}`)}
                </p>
              )}
              {!source && !frozen && <DeliverySourceLink action={owner} />}
            </li>
          );
        })}
      </ul>
    </details>
  );
}

export function toScopeInput(scope?: DeliveryScope) {
  return scope ? { type: scope.type, id: scope.id } : undefined;
}

export const clearMatrix = {
  matrix_cursor: undefined,
  matrix_row: undefined,
  matrix_cell: undefined,
  matrix_check: undefined,
  matrix_view: undefined,
};
