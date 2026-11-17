import { useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { useTranslation } from "react-i18next";
import { Search, Server, ArrowRight } from "lucide-react";
import type { components } from "@keel/api-client/schema";
import { Link, useSearchParams, useLocation } from "@/routing";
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
import { ErrorNotice } from "../admin/common";
import { fabricDeviceDestination, fabricDestination } from "./navigation";
import { SwitchEngineeringInfo } from "./SwitchEngineeringInfo";
import { DeliveryBadge } from "../cmdb/DeliveryProgress";
import { PreparationTools, issueName } from "./Preparation";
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
  const location = useLocation();
  const items = data?.items || [];
  const prep = new Map(data?.preparation?.map((v) => [v.asset_id, v]));
  const connectionId = params.get("inspect") || params.get("connection");
  const connection = useQuery({
    queryKey: [...queryKey, "device", workspace.revision, connectionId],
    enabled: !!connectionId && !items.some((d) => d.ci_id === connectionId),
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/devices", {
          signal,
          params: { query: { asset_ids: connectionId!, limit: 1 } },
        })
        .then(unwrap),
    retry: false,
  });
  const connectionValue = connectionId
    ? prep.get(connectionId) ||
      connection.data?.preparation?.find((v) => v.asset_id === connectionId)
    : undefined;
  const inspected =
    items.find((d) => d.ci_id === connectionId) ||
    connection.data?.items.find((d) => d.ci_id === connectionId);
  const chosen = new Set(selected);
  const open = (id: string | null) =>
    setParams(
      (p) => {
        p.delete("connection");
        if (id) p.set("inspect", id);
        else p.delete("inspect");
        return p;
      },
      { replace: true },
    );
  return (
    <section className="space-y-3">
      <div className="overflow-hidden rounded-xl border bg-card">
        <div className="flex flex-wrap items-center justify-between gap-3 border-b p-4">
          <h2 className="text-sm font-medium">
            {w("网络设备清单", "Network devices")}
          </h2>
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
                        type="button"
                        onClick={() => open(a.ci_id)}
                        className="inline-flex items-center gap-2 text-left font-medium hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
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
                        {w("查看详情", "View details")}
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
      <Sheet
        open={!!connectionId}
        onOpenChange={(v) => {
          if (!v) open(null);
        }}
      >
        <SheetContent className="overflow-y-auto sm:max-w-4xl">
          <SheetHeader>
            <SheetTitle className="flex items-center gap-3">
              {inspected?.display_name || w("交换机详情", "Switch details")}
              {inspected && (
                <DeliveryBadge
                  progress={inspected.delivery_progress || undefined}
                />
              )}
            </SheetTitle>
            <SheetDescription>
              {w(
                "设备身份、网络地址与 NOS 实施信息",
                "Device identity, network addresses and NOS implementation",
              )}
            </SheetDescription>
          </SheetHeader>
          <div className="space-y-4 p-6">
            <ErrorNotice error={connection.error} />
            {!inspected && connection.isFetching && (
              <Skeleton className="h-64" />
            )}
            {inspected && (
              <>
                <SwitchEngineeringInfo
                  key={inspected.ci_id}
                  device={inspected}
                  preparation={connectionValue}
                  plan={plan}
                  activities={(
                    data?.activities ||
                    connection.data?.activities ||
                    []
                  ).filter((a) => a.asset_id === inspected.ci_id)}
                  queryKey={queryKey}
                />
                <div className="flex justify-end">
                  <Button variant="outline" asChild>
                    <Link
                      to={fabricDeviceDestination(
                        inspected.ci_id,
                        params,
                        location.pathname + location.search,
                      )}
                    >
                      {w("打开实施详情", "Open implementation details")}
                      <ArrowRight className="size-3" />
                    </Link>
                  </Button>
                </div>
              </>
            )}
            {!inspected && !connection.isFetching && !connection.error && (
              <p className="text-sm text-muted-foreground">
                {w(
                  "当前工程输入中没有这台设备",
                  "This device is not in the accepted input",
                )}
              </p>
            )}
          </div>
        </SheetContent>
      </Sheet>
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
