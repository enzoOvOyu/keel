import { useMemo, useState } from "react";
import { useInfiniteQuery } from "@tanstack/react-query";
import { CircuitBoard, History, Search, Server } from "lucide-react";
import { Link, useParams, useSearchParams } from "react-router-dom";
import { api, APIError, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Checkbox } from "@keel/ui/components/checkbox";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import { Skeleton } from "@keel/ui/components/skeleton";
import { Badge } from "@keel/ui/components/badge";
import { DateValue, ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";
import { useSession } from "../auth/session";
import { DeviceHardware } from "./DeviceHardware";
import { HardwareReceipt } from "./HardwareReceipt";
import { HardwareBatch } from "./HardwareBatch";
import {
  hardwareLabel,
  provisionHardwarePath,
  useHardwareText,
  type HardwareScope,
} from "./hardware-ui";

export function HardwareWorkspace() {
  const { workspaceProjectId, assetId, operationId } = useParams();
  const context = useEngineering();
  const { session } = useSession();
  const [params] = useSearchParams();
  const text = useHardwareText();
  if (context.isPending) return <Skeleton className="h-72" />;
  if (context.error)
    return (
      <ErrorNotice error={context.error} retry={() => context.refetch()} />
    );
  const permissions = context.data?.permissions ?? [];
  if (!workspaceProjectId || !permissions.includes("provision.oob.read"))
    return (
      <p className="text-sm text-muted-foreground" role="alert">
        {text(
          "当前项目没有硬件管理权限。",
          "No hardware access in this project.",
        )}
      </p>
    );
  const deployment = params.get("deployment_id") ?? undefined;
  const scope = {
    project: workspaceProjectId,
    deployment,
    permissions,
    key: [
      "provision-hardware",
      session?.user.user_id,
      workspaceProjectId,
      deployment,
      permissions.join("|"),
    ],
  };
  return (
    <HardwareContent
      scope={scope}
      assetId={assetId}
      operationId={operationId}
    />
  );
}

function HardwareContent({
  scope,
  assetId,
  operationId,
}: {
  scope: HardwareScope;
  assetId?: string;
  operationId?: string;
}) {
  const text = useHardwareText();
  const [params] = useSearchParams();
  const section =
    params.get("view") === "firmware"
      ? "firmware"
      : params.get("view") === "history"
        ? "history"
        : "devices";
  if (assetId)
    return (
      <DeviceHardware
        key={scope.key.join(":") + assetId}
        scope={scope}
        assetId={assetId}
      />
    );
  if (operationId)
    return (
      <HardwareReceipt
        key={scope.key.join(":") + operationId}
        scope={scope}
        operationId={operationId}
      />
    );
  const tabs = [
    ["devices", text("设备", "Devices"), Server],
    ["firmware", text("固件升级", "Firmware upgrades"), CircuitBoard],
    ["history", text("操作记录", "Operations"), History],
  ] as const;
  return (
    <div className="space-y-5">
      <header>
        <h1>{text("硬件管理", "Hardware management")}</h1>
      </header>
      <nav
        className="flex gap-2 border-b"
        aria-label={text("硬件管理视图", "Hardware views")}
      >
        {tabs.map(([value, label, Icon]) => {
          const next = new URLSearchParams(params);
          next.set("view", value);
          return (
            <Link
              key={value}
              to={"?" + next}
              aria-current={section === value ? "page" : undefined}
              className={
                "flex items-center gap-2 border-b-2 px-3 py-2.5 text-sm font-medium " +
                (section === value
                  ? "border-primary"
                  : "border-transparent text-muted-foreground hover:text-foreground")
              }
            >
              <Icon className="size-4" />
              {label}
            </Link>
          );
        })}
      </nav>
      {section !== "history" && (
        <HardwareTargets
          key={scope.key.join(":") + section}
          scope={scope}
          firmware={section === "firmware"}
        />
      )}
      {section === "history" && <HardwareHistory scope={scope} />}
    </div>
  );
}

function HardwareTargets({
  scope,
  firmware,
}: {
  scope: HardwareScope;
  firmware: boolean;
}) {
  const text = useHardwareText();
  const [params, setParams] = useSearchParams();
  const kind = params.get("asset_type") || "server";
  const search = params.get("q") || "";
  const [targets, setTargets] = useState<string[]>([]);
  const assets = useInfiniteQuery({
    queryKey: [...scope.key, "targets", kind, search],
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/cmdb/assets", {
          signal,
          params: {
            query: {
              asset_type: kind,
              q: search || undefined,
              limit: 30,
              cursor: pageParam,
            },
          },
        })
        .then(unwrap),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const rows = useMemo(
    () => assets.data?.pages.flatMap((p) => p.items) ?? [],
    [assets.data],
  );
  const pageSelection = rows.map((asset) => asset.ci_id);
  const allLoadedSelected =
    pageSelection.length > 0 &&
    pageSelection.every((id) => targets.includes(id));
  const update = (name: string, value: string) =>
    setParams(
      (p) => {
        if (value) p.set(name, value);
        else p.delete(name);
        return p;
      },
      { replace: true },
    );
  return (
    <div className="grid items-start gap-5 lg:grid-cols-[minmax(0,1fr)_minmax(18rem,0.45fr)]">
      <section className="space-y-3">
        <div className="flex flex-wrap gap-2">
          <label className="relative min-w-52 flex-1">
            <Search className="absolute left-3 top-2.5 size-4 text-muted-foreground" />
            <Input
              className="pl-9"
              type="search"
              aria-label={text("搜索设备", "Search devices")}
              placeholder={text(
                "设备名称、序列号或 CI ID",
                "Name, serial or CI ID",
              )}
              value={search}
              onChange={(e) => update("q", e.target.value)}
            />
          </label>
          <Select value={kind} onValueChange={(v) => update("asset_type", v)}>
            <SelectTrigger
              className="w-40"
              aria-label={text("设备类型", "Device type")}
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {(
                [
                  ["server", text("服务器", "Servers")],
                  [
                    "management_server",
                    text("管理服务器", "Management servers"),
                  ],
                  ["compute_tray", text("计算托盘", "Compute trays")],
                  ["storage", text("存储设备", "Storage")],
                  [
                    "storage_appliance",
                    text("存储一体机", "Storage appliance"),
                  ],
                ] as const
              ).map(([v, label]) => (
                <SelectItem value={v} key={v}>
                  {label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <ErrorNotice error={assets.error} retry={() => assets.refetch()} />
        {assets.isPending ? (
          <Skeleton className="h-64" />
        ) : (
          <div className="divide-y rounded-xl border bg-card">
            {firmware && pageSelection.length > 0 && (
              <div className="flex items-center gap-3 px-4 py-3 text-sm">
                <Checkbox
                  id="provision-firmware-loaded-devices"
                  checked={allLoadedSelected}
                  disabled={
                    !allLoadedSelected &&
                    new Set([...targets, ...pageSelection]).size > 200
                  }
                  onCheckedChange={(checked) =>
                    setTargets((ids) =>
                      checked
                        ? [...new Set([...ids, ...pageSelection])]
                        : ids.filter((id) => !pageSelection.includes(id)),
                    )
                  }
                />
                <label htmlFor="provision-firmware-loaded-devices">
                  {text("选中已加载设备", "Select loaded devices")}
                </label>
              </div>
            )}
            {rows.map((asset) => (
              <div
                key={asset.ci_id}
                className="flex min-w-0 items-center gap-3 px-4 py-3"
              >
                <Checkbox
                  aria-label={text("选择 ", "Select ") + asset.display_name}
                  checked={targets.includes(asset.ci_id)}
                  disabled={
                    targets.length >= 200 && !targets.includes(asset.ci_id)
                  }
                  onCheckedChange={(checked) =>
                    setTargets((ids) =>
                      checked
                        ? [...ids, asset.ci_id]
                        : ids.filter((id) => id !== asset.ci_id),
                    )
                  }
                />
                <Link
                  to={provisionHardwarePath(scope, "/" + asset.ci_id)}
                  className="min-w-0 flex-1 truncate text-sm font-medium hover:underline"
                >
                  {asset.display_name}
                </Link>
                <span className="text-xs text-muted-foreground">
                  {asset.fact_state}
                </span>
              </div>
            ))}
            {!rows.length && (
              <div className="p-10 text-center text-sm text-muted-foreground">
                {text("没有匹配设备。", "No matching devices.")}
              </div>
            )}
          </div>
        )}
        {assets.hasNextPage && (
          <Button
            variant="outline"
            size="sm"
            disabled={assets.isFetchingNextPage}
            onClick={() => void assets.fetchNextPage()}
          >
            {text("加载更多", "Load more")}
          </Button>
        )}
      </section>
      <HardwareBatch
        scope={scope}
        firmwareOnly={firmware}
        targets={targets}
        labels={Object.fromEntries(
          rows.map((asset) => [asset.ci_id, asset.display_name]),
        )}
        clear={() => setTargets([])}
      />
    </div>
  );
}

function HardwareHistory({ scope }: { scope: HardwareScope }) {
  const text = useHardwareText();
  const result = useInfiniteQuery({
    queryKey: [...scope.key, "operations"],
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/provision/hardware-operations", {
          signal,
          params: { query: { limit: 25, cursor: pageParam } },
        })
        .then(unwrap),
    getNextPageParam: (p) => p.next_cursor,
    retry: (n, error) =>
      !(error instanceof APIError && error.status === 403) && n < 1,
  });
  const items = result.data?.pages.flatMap((p) => p.items) ?? [];
  if (result.isPending) return <Skeleton className="h-60" />;
  if (result.error)
    return <ErrorNotice error={result.error} retry={() => result.refetch()} />;
  return (
    <div className="space-y-3">
      <section className="divide-y rounded-xl border bg-card">
        {items.map((item) => (
          <Link
            key={item.operation_id}
            to={provisionHardwarePath(
              scope,
              "/operations/" + item.operation_id,
            )}
            className="flex flex-wrap items-center gap-3 px-4 py-3 text-sm hover:bg-muted/40"
          >
            <span className="font-medium">
              {hardwareLabel(item.kind, text)}
            </span>
            <Badge variant="outline">{hardwareLabel(item.state, text)}</Badge>
            <span className="text-muted-foreground">
              {item.targets.length} {text("台设备", "devices")}
            </span>
            <span className="ml-auto text-xs text-muted-foreground">
              <DateValue value={item.created_at} />
            </span>
          </Link>
        ))}
        {!items.length && (
          <p className="p-10 text-center text-sm text-muted-foreground">
            {text("暂无硬件操作。", "No hardware operations yet.")}
          </p>
        )}
      </section>
      {result.hasNextPage && (
        <Button
          variant="outline"
          disabled={result.isFetchingNextPage}
          onClick={() => void result.fetchNextPage()}
        >
          {text("加载更多", "Load more")}
        </Button>
      )}
    </div>
  );
}
