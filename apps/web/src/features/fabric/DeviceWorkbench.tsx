import { useState } from "react";
import { useQuery, useInfiniteQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Search, Server, ArrowRight } from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Link, useSearchParams } from "@/routing";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Checkbox } from "@keel/ui/components/checkbox";
import {
  Table,
  TableHeader,
  TableHead,
  TableBody,
  TableRow,
  TableCell,
} from "@keel/ui/components/table";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { Skeleton } from "@keel/ui/components/skeleton";
import { ErrorNotice, CopyValue, DateValue } from "../admin/common";
import { DeliveryBadge } from "../cmdb/DeliveryProgress";
import { fabricDestination } from "./navigation";
import { planDomainNames } from "./planPresentation";
import { PreparationTools, PreparationForm, issueName } from "./Preparation";
type S = components["schemas"];
export type DeviceFilters = {
  q: string;
  plane_id: string;
  role: string;
  tier: string;
  group_id: string;
  stage: "" | "planning" | "network_implementing" | "network_complete";
};
export const emptyDeviceFilters: DeviceFilters = {
  q: "",
  plane_id: "",
  role: "",
  tier: "",
  group_id: "",
  stage: "",
};
export function DeviceWorkbench({
  workspace,
  plan,
  data,
  loading,
  error,
  retry,
  filters,
  filter,
  selected,
  select,
  previous,
  next,
  canPrevious,
  busy,
  queryKey,
  planning = false,
}: {
  workspace: S["FabricWorkspace"];
  plan?: S["FabricPlan"];
  data?: S["FabricDevicePage"];
  loading: boolean;
  error: unknown;
  retry: () => void;
  filters: DeviceFilters;
  filter: (v: DeviceFilters) => void;
  selected: string[];
  select: (v: string[]) => void;
  previous: () => void;
  next: () => void;
  canPrevious: boolean;
  busy: boolean;
  queryKey: unknown[];
  planning?: boolean;
}) {
  const { i18n } = useTranslation();
  const w = (z: string, e: string) => (i18n.language.startsWith("en") ? e : z);
  const [search, setSearch] = useState(filters.q);
  const [params, setParams] = useSearchParams();
  const items = data?.items || [];
  const prep = new Map(data?.preparation?.map((v) => [v.asset_id, v]));
  const chosen = new Set(selected);
  const open = (id: string | null) =>
    setParams(
      (p) => {
        if (id) p.set("device", id);
        else p.delete("device");
        return p;
      },
      { replace: true },
    );
  return (
    <section className="space-y-3">
      <div className="overflow-hidden rounded-xl border bg-card">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b p-4">
          <div>
            <h2 className="text-sm font-semibold">
              {planning
                ? w(
                    "前置网络设备与规划",
                    "Inherited network devices and planning",
                  )
                : w("实施信息核查", "Implementation input review")}
            </h2>
            <p className="mt-1 text-xs text-muted-foreground">
              {w(
                "继承已入库的网络设备与规划，仅补充当前实施需要的信息。",
                "Inherits registered network devices and planning; supplement only the information needed for implementation.",
              )}
            </p>
          </div>
          {!planning && (
            <PreparationTools
              workspace={workspace}
              selected={selected}
              queryKey={queryKey}
            />
          )}
        </div>
        <div className="flex flex-wrap gap-3 border-b p-4">
          <form
            className="flex min-w-64 flex-1 gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              filter({ ...filters, q: search.trim() });
            }}
          >
            <div className="relative flex-1">
              <Search className="absolute left-3 top-3 size-4 text-muted-foreground" />
              <Input
                className="pl-9"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                aria-label={w(
                  "搜索设备、型号、SN或CI ID",
                  "Search device, model, SN or CI ID",
                )}
                placeholder={w(
                  "搜索设备、型号、SN或CI ID",
                  "Search device, model, SN or CI ID",
                )}
              />
            </div>
            <Button variant="outline" type="submit">
              {w("搜索", "Search")}
            </Button>
          </form>
          <Select
            value={filters.stage || "all"}
            onValueChange={(v) =>
              filter({
                ...filters,
                stage: v === "all" ? "" : (v as DeviceFilters["stage"]),
              })
            }
          >
            <SelectTrigger
              className="w-40"
              aria-label={w("实施进度筛选", "Filter delivery progress")}
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">
                {w("全部实施进度", "All delivery progress")}
              </SelectItem>
              <SelectItem value="planning">
                {w("规划中", "Planning")}
              </SelectItem>
              <SelectItem value="network_implementing">
                {w("网络实施中", "Network implementation")}
              </SelectItem>
              <SelectItem value="network_complete">
                {w("网络实施完成", "Network complete")}
              </SelectItem>
            </SelectContent>
          </Select>
        </div>
        <div className="flex items-center justify-between px-4 py-3 text-sm">
          <span>
            {w("网络设备", "Network devices")}{" "}
            <strong>{data?.total ?? "—"}</strong> · {w("已选", "Selected")}{" "}
            <strong>{selected.length}</strong>
          </span>
          {selected.length > 0 && (
            <Button variant="outline" size="sm" asChild>
              <Link to={fabricDestination("plan", params)}>
                {w("生成网络规划", "Plan selected devices")}
                <ArrowRight className="size-3" />
              </Link>
            </Button>
          )}
          {selected.length > 0 && (
            <Button variant="ghost" size="sm" onClick={() => select([])}>
              {w("清空选择", "Clear selection")}
            </Button>
          )}
        </div>
        {error ? (
          <ErrorNotice error={error} retry={retry} />
        ) : loading ? (
          <Skeleton className="m-4 h-64" />
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="w-10">
                  <Checkbox
                    aria-label={w("选择本页", "Select page")}
                    checked={
                      items.length > 0 &&
                      items.every((a) => chosen.has(a.ci_id))
                        ? true
                        : items.some((a) => chosen.has(a.ci_id))
                          ? "indeterminate"
                          : false
                    }
                    onCheckedChange={(v) =>
                      select(
                        v
                          ? [
                              ...new Set([
                                ...selected,
                                ...items.map((a) => a.ci_id),
                              ]),
                            ]
                          : selected.filter(
                              (id) => !items.some((a) => a.ci_id === id),
                            ),
                      )
                    }
                  />
                </TableHead>
                {[
                  w("设备 / 型号", "Device / model"),
                  w("前置角色 / 平面", "Inherited role / plane"),
                  w("机柜 / U 位", "Rack / U"),
                  w("端口 / 端接", "Ports / connections"),
                  w("连接地址 / 用户", "Connection / user"),
                  w("待补充信息", "Missing inputs"),
                  "",
                ].map((v, i) => (
                  <TableHead key={i}>{v}</TableHead>
                ))}
              </TableRow>
            </TableHeader>
            <TableBody>
              {items.map((a) => {
                const v = prep.get(a.ci_id);
                const discovery =
                  v?.issues.filter((i) => i.stage === "discovery") || [];
                const other =
                  v?.issues.filter((i) => i.stage !== "discovery") || [];
                return (
                  <TableRow
                    key={a.ci_id}
                    data-state={chosen.has(a.ci_id) ? "selected" : undefined}
                  >
                    <TableCell>
                      <Checkbox
                        aria-label={`${w("选择", "Select")} ${a.display_name}`}
                        checked={chosen.has(a.ci_id)}
                        onCheckedChange={(v) =>
                          select(
                            v
                              ? [...new Set([...selected, a.ci_id])]
                              : selected.filter((id) => id !== a.ci_id),
                          )
                        }
                      />
                    </TableCell>
                    <TableCell>
                      <button
                        className="inline-flex items-center gap-2 text-left font-medium hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                        onClick={() => open(a.ci_id)}
                      >
                        <Server className="size-4 shrink-0 text-muted-foreground" />
                        {a.display_name}
                      </button>
                      <p className="mt-1 text-xs text-muted-foreground">
                        {a.model_name || w("未关联型号", "No model bound")}
                      </p>
                    </TableCell>
                    <TableCell>
                      <span>
                        {v?.inherited_role ||
                          w("未登记角色", "No recorded role")}
                      </span>
                      <p className="mt-1 text-xs text-muted-foreground">
                        {v?.inherited_plane ||
                          w(
                            "前置输入未提供平面",
                            "Plane not supplied in input",
                          )}
                      </p>
                    </TableCell>
                    <TableCell>
                      {a.locations?.length ? (
                        a.locations.map((l, i) => (
                          <p className="text-xs" key={i}>
                            {l.rack_name} · U{l.u_start}
                          </p>
                        ))
                      ) : (
                        <span className="text-xs text-muted-foreground">
                          {w("未登记位置", "No recorded placement")}
                        </span>
                      )}
                    </TableCell>
                    <TableCell className="tabular-nums">
                      {v?.port_count ?? "—"} / {v?.connection_count ?? "—"}
                    </TableCell>
                    <TableCell>
                      <span className="font-mono text-xs">
                        {v?.management_host || "—"}
                      </span>
                      <p className="mt-1 text-xs text-muted-foreground">
                        {v?.ssh_username || w("未填用户", "No login user")}
                      </p>
                    </TableCell>
                    <TableCell className="max-w-56 whitespace-normal">
                      {discovery.length > 0 ? (
                        <p className="text-xs text-warning">
                          {w("发现接入前：", "Before discovery: ")}
                          {discovery
                            .map((i) => issueName(i.field, w))
                            .join("、")}
                        </p>
                      ) : (
                        <p className="text-xs">
                          {w(
                            "发现连接参数已齐",
                            "Discovery connection parameters present",
                          )}
                        </p>
                      )}
                      {!!plan?.implementation && (
                        <p className="mt-2 text-xs text-muted-foreground">
                          {w("规划配置：", "Planned modules: ")}
                          {[
                            ...new Set(
                              plan.implementation.assignments
                                .filter(
                                  (group) =>
                                    group.asset_ids.includes(a.ci_id) &&
                                    (group.configuration ||
                                      group.port_defaults ||
                                      group.hostname_from_device_name),
                                )
                                .map((group) => group.domain),
                            ),
                          ]
                            .map((domain) => w(...planDomainNames[domain]))
                            .join(" / ") ||
                            w("尚未编制参数", "Parameters not prepared")}
                        </p>
                      )}
                      {other.length > 0 && (
                        <p className="mt-1 text-xs text-muted-foreground">
                          {w(
                            "相关配置前核查",
                            "Review before applicable configuration",
                          )}{" "}
                          · {other.length}
                        </p>
                      )}
                    </TableCell>
                    <TableCell>
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => open(a.ci_id)}
                      >
                        {planning
                          ? w("查看规划", "View planning")
                          : w("核查与补充", "Review & edit")}
                        <ArrowRight className="size-3" />
                      </Button>
                    </TableCell>
                  </TableRow>
                );
              })}
              {!items.length && (
                <TableRow>
                  <TableCell
                    colSpan={8}
                    className="h-36 text-center text-muted-foreground"
                  >
                    {w(
                      "当前范围没有网络设备。请核对已接受的开局输入或调整搜索条件。",
                      "No network devices in this scope. Check the accepted Kickoff input or adjust search.",
                    )}
                  </TableCell>
                </TableRow>
              )}
            </TableBody>
          </Table>
        )}
        <div className="flex justify-end gap-2 border-t p-3">
          <Button
            variant="outline"
            size="sm"
            disabled={!canPrevious || busy}
            onClick={previous}
          >
            {w("上一页", "Previous")}
          </Button>
          <Button
            variant="outline"
            size="sm"
            disabled={!data?.has_more || busy}
            onClick={next}
          >
            {w("下一页", "Next")}
          </Button>
        </div>
      </div>
      <DeviceDetails
        readOnly={planning}
        id={params.get("device")}
        close={() => open(null)}
        workspace={workspace}
        plan={plan}
        initial={items.find((a) => a.ci_id === params.get("device"))}
        queryKey={queryKey}
      />
    </section>
  );
}
export function activityLabel(
  status: string,
  w: (z: string, e: string) => string,
) {
  const labels: Record<string, [string, string]> = {
    pending: ["执行中 / 待回采", "Running / awaiting readback"],
    collected: ["回采已入库", "Facts recorded"],
    applied: ["回读相符", "Readback matched"],
    unchanged: ["已相符，无需修改", "Already matched"],
    failed: ["失败", "Failed"],
    unsupported: ["不适用", "Unsupported"],
    identity_conflict: ["身份冲突", "Identity conflict"],
    conflict: ["存在差异", "Conflict"],
    missing_information: ["参数待补齐", "Missing parameters"],
    ready: ["待执行", "Ready"],
  };
  return labels[status] ? w(...labels[status]) : status;
}
function DeviceDetails({
  id,
  close,
  workspace,
  plan,
  initial,
  queryKey,
  readOnly = false,
}: {
  id: string | null;
  close: () => void;
  workspace: S["FabricWorkspace"];
  plan?: S["FabricPlan"];
  initial?: S["CmdbAsset"];
  queryKey: unknown[];
  readOnly?: boolean;
}) {
  const { i18n } = useTranslation();
  const w = (z: string, e: string) => (i18n.language.startsWith("en") ? e : z);
  const [params] = useSearchParams();
  const detail = useQuery({
    queryKey: [...queryKey, "device", workspace.revision, id],
    enabled: !!id,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/devices", {
          signal,
          params: { query: { asset_ids: id!, limit: 1 } },
        })
        .then(unwrap),
    retry: false,
  });
  const a = detail.data?.items[0] || initial;
  const preparation = detail.data?.preparation?.[0];
  const activity = detail.data?.activities[0];
  const ports = useInfiniteQuery({
    queryKey: [...queryKey, "device-ports", workspace.revision, id],
    enabled: !!id,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/cmdb/projects/{projectId}/fabric-input", {
          signal,
          params: {
            path: { projectId: workspace.project_id },
            query: {
              section: "ports",
              asset_id: id!,
              cmdb_revision_id: workspace.cmdb_revision_id,
              kickoff_release_id: workspace.kickoff_release_id,
              ip_plan_revision_id: workspace.ip_plan_revision_id || undefined,
              deployment_id: workspace.deployment_id || undefined,
              limit: 50,
              cursor: pageParam,
            },
          },
        })
        .then(unwrap),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    retry: false,
  });
  return (
    <Sheet
      open={!!id}
      onOpenChange={(v) => {
        if (!v) close();
      }}
    >
      <SheetContent className="overflow-y-auto sm:max-w-2xl">
        <SheetHeader>
          <SheetTitle>
            {a?.display_name || w("实施设备", "Implementation device")}
          </SheetTitle>
          <SheetDescription>
            {[a?.model_name, a?.variant_name].filter(Boolean).join(" · ") ||
              w("设备实施详情", "Device implementation details")}
          </SheetDescription>
        </SheetHeader>
        <div className="space-y-6 px-6 pb-6">
          <ErrorNotice error={detail.error} />
          {detail.isPending && !a ? (
            <Skeleton className="h-40" />
          ) : (
            a && (
              <>
                <div className="flex items-center justify-between">
                  <DeliveryBadge progress={a.delivery_progress ?? undefined} />
                  <Link
                    className="text-sm text-primary hover:underline"
                    to={`/cmdb/assets/${a.ci_id}`}
                  >
                    {w("资产 360", "Asset 360")} ↗
                  </Link>
                </div>
                <div className="text-xs text-muted-foreground">
                  <CopyValue value={a.ci_id} />
                </div>
                <section>
                  <h3 className="mb-3 font-semibold">
                    {w("规划归属与位置", "Planning & placement")}
                  </h3>
                  <div className="space-y-2 text-sm">
                    {a.locations?.map((l, i) => (
                      <p key={i}>
                        {l.rack_name} · U{l.u_start} · {l.fact_state}
                      </p>
                    ))}
                    {plan?.devices
                      .filter((d) => d.asset_id === id)
                      .map((d) => (
                        <p key={d.plane_id}>
                          {
                            plan.planes.find((p) => p.plane_id === d.plane_id)
                              ?.name
                          }{" "}
                          / {d.role} {d.tier}{" "}
                          {
                            plan.groups?.find((g) => g.group_id === d.group_id)
                              ?.name
                          }
                        </p>
                      ))}
                  </div>
                </section>
                {preparation && (
                  <PreparationForm
                    key={`${id}:${preparation.revision}`}
                    workspace={workspace}
                    value={preparation}
                    queryKey={queryKey}
                    readOnly={readOnly}
                  />
                )}
                <section className="space-y-3 border-t pt-4">
                  <h3 className="font-semibold">
                    {w("最近实施结果", "Latest implementation result")}
                  </h3>
                  {activity ? (
                    <>
                      <p className="text-sm">
                        {w(
                          activity.kind === "discovery"
                            ? "设备发现"
                            : "配置实施",
                          activity.kind === "discovery"
                            ? "Discovery"
                            : "Configuration",
                        )}{" "}
                        · {activityLabel(activity.status, w)}
                      </p>
                      <p className="text-xs text-muted-foreground">
                        <DateValue value={activity.updated_at} />
                        {activity.host && ` · ${activity.host}`}
                      </p>
                      {activity.message && (
                        <p className="text-sm text-destructive">
                          {activity.message}
                        </p>
                      )}
                      <div className="flex gap-3 text-sm">
                        <Link
                          className="text-primary hover:underline"
                          to={fabricDestination(
                            activity.kind === "discovery"
                              ? "devices"
                              : "configuration",
                            new URLSearchParams({
                              ...Object.fromEntries(params),
                              [activity.kind === "discovery"
                                ? "task"
                                : "changeset"]: activity.reference_id,
                            }),
                          )}
                        >
                          {w("逐设备结果", "Device results")}
                        </Link>
                        {activity.execution_id && (
                          <Link
                            className="text-primary hover:underline"
                            to={`/flows/executions/${activity.execution_id}`}
                          >
                            {w("执行日志与输出", "Execution logs & outputs")}
                          </Link>
                        )}
                      </div>
                    </>
                  ) : (
                    <p className="text-sm text-muted-foreground">
                      {w(
                        "尚无已提交的实施任务。",
                        "No submitted implementation task.",
                      )}
                    </p>
                  )}
                </section>
                <section className="space-y-3 border-t pt-4">
                  <h3 className="font-semibold">
                    {w("登记端口与规划用途", "Registered ports & intent")}
                  </h3>
                  <ErrorNotice error={ports.error} />
                  {ports.isPending ? (
                    <Skeleton className="h-24" />
                  ) : (
                    <Table>
                      <TableHeader>
                        <TableRow>
                          <TableHead>{w("端口", "Port")}</TableHead>
                          <TableHead>
                            {w("规划用途", "Planned purpose")}
                          </TableHead>
                          <TableHead>{w("网络平面", "Plane")}</TableHead>
                        </TableRow>
                      </TableHeader>
                      <TableBody>
                        {ports.data?.pages
                          .flatMap((p) =>
                            p.section === "ports" ? p.items : [],
                          )
                          .map((p) => {
                            const intent = plan?.port_intents?.find(
                              (v) => v.port_id === p.ci_id,
                            );
                            return (
                              <TableRow key={p.ci_id}>
                                <TableCell>{p.name}</TableCell>
                                <TableCell>
                                  {intent
                                    ? portPurpose(intent.purpose, w)
                                    : "—"}
                                </TableCell>
                                <TableCell>
                                  {plan?.planes.find(
                                    (v) => v.plane_id === intent?.plane_id,
                                  )?.name || "—"}
                                </TableCell>
                              </TableRow>
                            );
                          })}
                      </TableBody>
                    </Table>
                  )}
                  {ports.hasNextPage && (
                    <Button
                      variant="outline"
                      disabled={ports.isFetchingNextPage}
                      onClick={() => ports.fetchNextPage()}
                    >
                      {w("更多端口", "More ports")}
                    </Button>
                  )}
                </section>
              </>
            )
          )}
        </div>
      </SheetContent>
    </Sheet>
  );
}
export function portPurpose(v: string, w: (z: string, e: string) => string) {
  const labels: Record<string, [string, string]> = {
    server_downlink: ["服务器下联", "Server downlink"],
    switch_uplink: ["交换机上联", "Switch uplink"],
    management: ["管理连接", "Management"],
    storage: ["存储连接", "Storage"],
    interconnect: ["设备互联", "Interconnect"],
    other: ["其他", "Other"],
  };
  return labels[v] ? w(...labels[v]) : v;
}
