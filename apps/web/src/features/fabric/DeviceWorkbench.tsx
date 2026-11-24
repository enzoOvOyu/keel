import { useEffect, useMemo, useState } from "react";
import { useQuery, useQueries } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { useTranslation } from "react-i18next";
import { Search, Server, ArrowRight, Columns3 } from "lucide-react";
import {
  getCoreRowModel,
  useReactTable,
  type VisibilityState,
} from "@tanstack/react-table";
import type { components } from "@keel/api-client/schema";
import { Link, useSearchParams, useLocation } from "@/routing";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Checkbox } from "@keel/ui/components/checkbox";
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuCheckboxItem,
} from "@keel/ui/components/dropdown-menu";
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
import { ErrorNotice, DateValue } from "../admin/common";
import { fabricDeviceDestination, fabricDestination } from "./navigation";
import { SwitchEngineeringInfo } from "./SwitchEngineeringInfo";
import { useEngineering } from "../project/context";
import { AddressEditor } from "./AddressEditor";
import { targetNos } from "./switchPresentation";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
} from "@keel/ui/components/dialog";
import { DeliveryBadge } from "../cmdb/DeliveryProgress";
import { PreparationTools, issueName } from "./Preparation";
type S = components["schemas"];
export type DeviceFilters = {
  q: string;
  rack: string;
  name_order: "" | "asc" | "desc";
  plane_id: string;
  role: string;
  tier: string;
  group_id: string;
  stage: "" | "planning" | "network_implementing" | "network_complete";
};
export const emptyDeviceFilters: DeviceFilters = {
  q: "",
  rack: "",
  name_order: "",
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
  const engineering = useEngineering();
  const w = (z: string, e: string) => (i18n.language.startsWith("en") ? e : z);
  const [search, setSearch] = useState(filters.q);
  const [rack, setRack] = useState(filters.rack);
  const [density, setDensity] = useState(false);
  const [visibility, setVisibility] = useState<VisibilityState>({});
  useEffect(() => {
    setSearch(filters.q);
    setRack(filters.rack);
  }, [filters.q, filters.rack]);
  const [params, setParams] = useSearchParams();
  const location = useLocation();
  const items = useMemo(() => data?.items || [], [data?.items]);
  const columns = useMemo(
    () =>
      ["management", "loopback", "role", "nos", "rack", "status"].map((id) => ({
        id,
        accessorFn: (item: S["CmdbAsset"]) => item.ci_id,
      })),
    [],
  );
  const table = useReactTable({
    data: items,
    columns,
    getCoreRowModel: getCoreRowModel(),
    state: { columnVisibility: visibility },
    onColumnVisibilityChange: setVisibility,
  });
  const displayed = (id: string) => table.getColumn(id)?.getIsVisible() ?? true;
  const headers: Record<string, string> = {
    management: w("管理IP / 接入地址", "Management IP / access"),
    loopback: "Loopback",
    role: w("角色 / 平面", "Role / plane"),
    nos: w("当前 → 目标NOS", "Current → target NOS"),
    rack: w("机柜 / 观测时间", "Rack / observed at"),
    status: w("实施状态 / 待处理", "Progress / action needed"),
  };
  const prep = new Map(data?.preparation?.map((v) => [v.asset_id, v]));
  const connectionId = params.get("inspect") || params.get("connection");
  const connection = useQuery({
    queryKey: [
      ...queryKey,
      "device",
      workspace.revision,
      connectionId,
      "observed-details",
    ],
    enabled: !!connectionId,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/devices", {
          signal,
          params: {
            query: {
              asset_ids: connectionId!,
              limit: 1,
              include_observed_details: true,
            },
          },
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
  const [addressEditor, setAddressEditor] = useState<{
    ids: string[];
    focus?: "management" | "loopback";
  } | null>(null);
  const closeAddressEditor = () => setAddressEditor(null);
  const canEditAddresses =
    !planning &&
    engineering.data?.permissions.includes("fabric.blueprint.write");
  const refs = [
    ...new Map(
      (plan?.implementation?.assignments || []).map((a) => [
        `${a.profile_id}:${a.profile_revision}`,
        a,
      ]),
    ).values(),
  ];
  const profiles = useQueries({
    queries: refs.map((a) => ({
      queryKey: [
        ...queryKey,
        "fixed-plan-profile",
        a.profile_id,
        a.profile_revision,
      ],
      queryFn: ({ signal }: { signal: AbortSignal }) =>
        api
          .GET("/fabric/configuration/profiles/{profile_id}", {
            signal,
            params: {
              path: { profile_id: a.profile_id },
              query: { revision: a.profile_revision },
            },
          })
          .then(unwrap),
      retry: false,
    })),
  });
  const observed = new Map(data?.observed_devices?.map((v) => [v.asset_id, v]));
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
            <div className="flex items-center gap-2">
              {canEditAddresses && (
                <Button
                  size="sm"
                  variant="outline"
                  disabled={!items.length && !selected.length}
                  onClick={() =>
                    setAddressEditor({
                      ids: selected.length
                        ? selected
                        : items.map((d) => d.ci_id),
                    })
                  }
                >
                  {w("批量录入IP", "Enter IPs in bulk")}
                </Button>
              )}
              <PreparationTools
                workspace={workspace}
                selected={selected}
                queryKey={queryKey}
              />
            </div>
          )}
        </div>
        <div className="flex flex-wrap gap-3 border-b p-4">
          <form
            className="flex min-w-64 flex-1 gap-2"
            onSubmit={(e) => {
              e.preventDefault();
              filter({ ...filters, q: search.trim(), rack: rack.trim() });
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
            <Input
              className="max-w-40"
              value={rack}
              maxLength={128}
              onChange={(e) => setRack(e.target.value)}
              aria-label={w("按机柜筛选", "Filter by rack")}
              placeholder={w("机柜名称或 ID", "Rack name or ID")}
            />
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
          {[
            {
              key: "role" as const,
              label: w("全部角色", "All roles"),
              values: [
                ...new Set(
                  plan?.devices.map((item) => item.role).filter(Boolean) ?? [],
                ),
              ].map((v) => [v, v]),
            },
            {
              key: "plane_id" as const,
              label: w("全部平面", "All planes"),
              values: plan?.planes.map((v) => [v.plane_id, v.name]) ?? [],
            },
            {
              key: "tier" as const,
              label: w("全部层级", "All tiers"),
              values: [
                ...new Set(
                  plan?.devices.flatMap((item) =>
                    item.tier ? [item.tier] : [],
                  ) ?? [],
                ),
              ].map((v) => [v, v]),
            },
          ]
            .filter(({ values }) => values.length > 0)
            .map(({ key, label, values }) => (
              <Select
                key={key}
                value={filters[key] || "all"}
                onValueChange={(value) =>
                  filter({ ...filters, [key]: value === "all" ? "" : value })
                }
              >
                <SelectTrigger className="w-auto" aria-label={label}>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="all">{label}</SelectItem>
                  {values.map(([value, text]) => (
                    <SelectItem value={value} key={value}>
                      {text}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            ))}
          <Select
            value={filters.name_order || "default"}
            onValueChange={(value) =>
              filter({
                ...filters,
                name_order: value === "asc" || value === "desc" ? value : "",
              })
            }
          >
            <SelectTrigger
              className="w-auto"
              aria-label={w("设备排序", "Device order")}
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="default">
                {w("固定版本顺序", "Revision order")}
              </SelectItem>
              <SelectItem value="asc">
                {w("名称升序", "Name ascending")}
              </SelectItem>
              <SelectItem value="desc">
                {w("名称降序", "Name descending")}
              </SelectItem>
            </SelectContent>
          </Select>
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="outline">
                <Columns3 />
                {w("列和密度", "Columns and density")}
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              {table.getAllColumns().map((column) => (
                <DropdownMenuCheckboxItem
                  key={column.id}
                  checked={column.getIsVisible()}
                  onCheckedChange={(value) => column.toggleVisibility(!!value)}
                >
                  {headers[column.id]}
                </DropdownMenuCheckboxItem>
              ))}
              <DropdownMenuCheckboxItem
                checked={density}
                onCheckedChange={setDensity}
              >
                {w("紧凑行距", "Compact rows")}
              </DropdownMenuCheckboxItem>
            </DropdownMenuContent>
          </DropdownMenu>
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
          <Table className={density ? "[&_td]:py-1" : undefined}>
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
                <TableHead
                  aria-sort={
                    filters.name_order === "asc"
                      ? "ascending"
                      : filters.name_order === "desc"
                        ? "descending"
                        : "none"
                  }
                >
                  {w("设备 / 型号", "Device / model")}
                </TableHead>
                {Object.entries(headers).map(([id, label]) => (
                  <TableHead hidden={!displayed(id)} key={id}>
                    {label}
                  </TableHead>
                ))}
                <TableHead>
                  <span className="sr-only">{w("操作", "Actions")}</span>
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {items.map((a) => {
                const v = prep.get(a.ci_id);
                const management = v?.addressing
                  ?.filter((g) => g.purpose === "management")
                  .flatMap((g) => g.addresses)
                  .join("; ");
                const loopback = v?.addressing
                  ?.filter((g) => g.purpose === "loopback")
                  .flatMap((g) => g.addresses)
                  .join("; ");
                const role = (v?.inherited_role || a.device_role || "")
                  .trim()
                  .toLowerCase()
                  .replaceAll("-", "_");
                const plane = (v?.inherited_plane || "")
                  .trim()
                  .toLowerCase()
                  .replaceAll("-", "_");
                const needsLoopback =
                  !/^(oob|out_of_band)(_|$)/.test(plane) &&
                  !/^(oob|out_of_band)(_|$)/.test(role) &&
                  (a.asset_type === "router" ||
                    ["leaf", "spine", "compute_leaf", "compute_spine"].includes(
                      role,
                    ));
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
                      <Link
                        to={fabricDeviceDestination(
                          a.ci_id,
                          params,
                          location.pathname + location.search,
                        )}
                        className="inline-flex items-center gap-2 text-left font-medium hover:text-primary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                      >
                        <Server className="size-4 shrink-0 text-muted-foreground" />
                        {a.display_name}
                      </Link>
                      <p className="mt-1 text-xs text-muted-foreground">
                        {a.model_name || w("未关联型号", "No model bound")}
                      </p>
                      {(observed.get(a.ci_id)?.serial_number ||
                        a.primary_serial) && (
                        <p className="mt-1 font-mono text-xs text-muted-foreground">
                          {observed.get(a.ci_id)?.serial_number ||
                            a.primary_serial}
                        </p>
                      )}
                    </TableCell>
                    <TableCell
                      hidden={!displayed("management")}
                      className="max-w-48 whitespace-normal"
                    >
                      {management ? (
                        <span className="font-mono text-xs">{management}</span>
                      ) : v && canEditAddresses ? (
                        <Button
                          variant="link"
                          size="sm"
                          className="h-auto p-0 text-xs"
                          onClick={() =>
                            setAddressEditor({
                              ids: [a.ci_id],
                              focus: "management",
                            })
                          }
                        >
                          {w("填写管理 IP", "Set management IP")}
                        </Button>
                      ) : (
                        "—"
                      )}
                      {v?.management_host && (
                        <p className="mt-1 text-xs text-muted-foreground">
                          {v.management_host}
                        </p>
                      )}
                    </TableCell>
                    <TableCell
                      hidden={!displayed("loopback")}
                      className="max-w-48 whitespace-normal font-mono text-xs"
                    >
                      {loopback ||
                        (v && needsLoopback && canEditAddresses ? (
                          <Button
                            variant="link"
                            size="sm"
                            className="h-auto p-0 font-sans text-xs"
                            onClick={() =>
                              setAddressEditor({
                                ids: [a.ci_id],
                                focus: "loopback",
                              })
                            }
                          >
                            {w("填写 Loopback", "Set loopback")}
                          </Button>
                        ) : (
                          "—"
                        ))}
                    </TableCell>
                    <TableCell hidden={!displayed("role")}>
                      <span>
                        {v?.inherited_role ||
                          a.device_role ||
                          plan?.devices.find((d) => d.asset_id === a.ci_id)
                            ?.role ||
                          "—"}
                      </span>
                      <p className="mt-1 text-xs text-muted-foreground">
                        {v?.inherited_plane ||
                          plan?.planes.find((p) =>
                            plan.devices.some(
                              (d) =>
                                d.asset_id === a.ci_id &&
                                d.plane_id === p.plane_id,
                            ),
                          )?.name ||
                          "—"}
                      </p>
                    </TableCell>
                    <TableCell
                      hidden={!displayed("nos")}
                      className="max-w-48 whitespace-normal text-xs"
                    >
                      <span>
                        {observed.get(a.ci_id)?.nos_version ||
                          w("待回采", "Not collected")}
                      </span>
                      <p className="mt-1 text-muted-foreground">
                        →{" "}
                        {targetNos(
                          profiles.flatMap((q) =>
                            q.data &&
                            plan?.implementation?.assignments.some(
                              (p) =>
                                p.profile_id === q.data!.profile_id &&
                                p.asset_ids.includes(a.ci_id),
                            )
                              ? [q.data]
                              : [],
                          ),
                        ).name || w("待确定", "Not selected")}
                      </p>
                    </TableCell>
                    <TableCell hidden={!displayed("rack")} className="text-xs">
                      {a.locations
                        ?.map((item) => `${item.rack_name} · U${item.u_start}`)
                        .join(" · ") || "—"}
                      <p className="mt-1 text-muted-foreground">
                        <DateValue value={observed.get(a.ci_id)?.observed_at} />
                      </p>
                    </TableCell>
                    <TableCell
                      hidden={!displayed("status")}
                      className="max-w-56 whitespace-normal"
                    >
                      <DeliveryBadge
                        progress={a.delivery_progress || undefined}
                      />
                      {discovery.length > 0 && (
                        <p className="mt-2 text-xs text-warning">
                          {discovery
                            .map((i) => issueName(i.field, w))
                            .join("、")}
                        </p>
                      )}
                      {other.length > 0 && (
                        <p className="mt-1 text-xs text-muted-foreground">
                          {other.length}
                          {w("项配置前核查", " configuration checks")}
                        </p>
                      )}
                    </TableCell>
                    <TableCell>
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => open(a.ci_id)}
                      >
                        {w("快速查看", "Quick inspect")}
                        <ArrowRight className="size-3" />
                      </Button>
                    </TableCell>
                  </TableRow>
                );
              })}
              {!items.length && (
                <TableRow>
                  <TableCell
                    colSpan={table.getVisibleLeafColumns().length + 3}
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
      <Dialog
        open={addressEditor !== null}
        onOpenChange={(open) => {
          if (!open) closeAddressEditor();
        }}
      >
        <DialogContent className="max-h-[90vh] overflow-auto sm:max-w-6xl">
          <DialogHeader>
            <DialogTitle>
              {w("设备IP规划录入", "Device IP planning")}
            </DialogTitle>
            <DialogDescription>
              {w(
                `编辑 ${addressEditor?.ids.length ?? 0} 台设备`,
                `Edit ${addressEditor?.ids.length ?? 0} devices`,
              )}
            </DialogDescription>
          </DialogHeader>
          <AddressEditor
            ids={addressEditor?.ids ?? []}
            focusAddress={addressEditor?.focus}
            workspace={workspace}
            queryKey={queryKey}
            onSaved={closeAddressEditor}
            onCancel={closeAddressEditor}
          />
        </DialogContent>
      </Dialog>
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
                  workspace={workspace}
                  observed={
                    connection.data?.observed_devices?.find(
                      (v) => v.asset_id === inspected.ci_id,
                    ) || observed.get(inspected.ci_id)
                  }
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
    queued: ["排队中", "Queued"],
    running: ["执行中", "Running"],
    success: ["执行成功", "Succeeded"],
    waiting_dhcp: ["待发布 DHCP", "Awaiting DHCP"],
    waiting_download: ["等待下载", "Awaiting download"],
    downloaded: ["已下载脚本", "Script downloaded"],
    script_succeeded: ["引导执行成功", "Bootstrap succeeded"],
    reconciled: ["身份已关联", "Identity linked"],
    managed: ["已纳管", "Managed"],
    management_failed: ["互信核查失败", "SSH verification failed"],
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
