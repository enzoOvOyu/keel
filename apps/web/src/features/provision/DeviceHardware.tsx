import { useRef, useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Plug, RefreshCw } from "lucide-react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Tabs,
  TabsContent,
  TabsList,
  TabsTrigger,
} from "@keel/ui/components/tabs";
import { Confirm, DateValue, ErrorNotice } from "../admin/common";
import { InventoryRows } from "./InventoryEvidence";
import {
  commandHeaders,
  createHardwarePlan,
  hardwareLabel,
  hardwareRequestKey,
  provisionHardwarePath,
  useHardwareText,
  type HardwarePlan,
  type HardwareScope,
  type OobDevice,
} from "./hardware-ui";

type Schema = components["schemas"];

export function DeviceHardware({
  scope,
  assetId,
}: {
  scope: HardwareScope;
  assetId: string;
}) {
  const text = useHardwareText();
  const [params, setParams] = useSearchParams();
  const requestedTab = params.get("tab") ?? "";
  const tab = ["inventory", "bios", "firmware"].includes(requestedTab)
    ? requestedTab
    : "oob";
  function setTab(next: string) {
    const url = new URLSearchParams(params);
    if (next === "oob") url.delete("tab");
    else url.set("tab", next);
    setParams(url, { replace: true });
  }
  const canManage = scope.permissions.includes("provision.oob.manage");
  const canPlan = scope.permissions.includes("provision.hardware.plan");
  const asset = useQuery({
    queryKey: [...scope.key, "asset", assetId],
    queryFn: ({ signal }) =>
      api
        .GET("/cmdb/assets/{assetId}", {
          signal,
          params: { path: { assetId } },
        })
        .then(unwrap),
  });
  const oob = useQuery({
    queryKey: [...scope.key, "oob", assetId],
    queryFn: ({ signal }) =>
      api
        .GET("/provision/assets/{asset_id}/oob", {
          signal,
          params: { path: { asset_id: assetId } },
        })
        .then(unwrap),
    retry: false,
  });
  const name = asset.data?.data.display_name ?? assetId;
  return (
    <div className="space-y-5">
      <Button asChild variant="ghost" size="sm" className="-ml-2">
        <Link to={provisionHardwarePath(scope)}>
          <ArrowLeft />
          {text("硬件设备", "Hardware devices")}
        </Link>
      </Button>
      <header className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h1 className="break-all">{name}</h1>
          <p className="mt-1 break-all text-xs text-muted-foreground">
            {assetId}
          </p>
        </div>
        {oob.data?.environment && (
          <Badge variant="outline">
            {hardwareLabel(oob.data.environment, text)}
          </Badge>
        )}
      </header>
      {oob.isPending && <Skeleton className="h-72" />}
      <ErrorNotice error={oob.error} retry={() => oob.refetch()} />
      {oob.data && (
        <Tabs value={tab} onValueChange={setTab}>
          <TabsList>
            <TabsTrigger value="oob">
              {text("带外管理", "Out-of-band")}
            </TabsTrigger>
            <TabsTrigger value="inventory">
              {text("组件盘点", "Inventory")}
            </TabsTrigger>
            <TabsTrigger value="bios">BIOS</TabsTrigger>
            <TabsTrigger value="firmware">
              {text("固件", "Firmware")}
            </TabsTrigger>
          </TabsList>
          <TabsContent value="oob">
            <BmcControls
              scope={scope}
              assetId={assetId}
              device={oob.data}
              canManage={canManage}
              canPlan={canPlan}
            />
          </TabsContent>
          <TabsContent value="inventory">
            <HardwareInventory
              device={oob.data}
              onManage={canManage ? () => setTab("oob") : undefined}
            />
          </TabsContent>
          <TabsContent value="bios">
            {tab === "bios" && (
              <BiosControls
                scope={scope}
                assetId={assetId}
                device={oob.data}
                canPlan={canPlan}
              />
            )}
          </TabsContent>
          <TabsContent value="firmware">
            {tab === "firmware" && (
              <DeviceFirmware
                scope={scope}
                assetId={assetId}
                device={oob.data}
                canPlan={canPlan}
              />
            )}
          </TabsContent>
        </Tabs>
      )}
    </div>
  );
}

function HardwareInventory({
  device,
  onManage,
}: {
  device: OobDevice;
  onManage?: () => void;
}) {
  const text = useHardwareText();
  const states = {
    observed: text("已回采", "Collected"),
    not_advertised: text("设备未提供", "Not advertised"),
    partial: text("部分回采", "Partially collected"),
    unavailable: text("未取得证据", "Evidence unavailable"),
  };
  return (
    <section className="space-y-3 rounded-lg border bg-card p-4">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h2 className="font-semibold">
          {text("带外组件盘点", "Out-of-band component inventory")}
        </h2>
        {device.observed_at && <DateValue value={device.observed_at} />}
      </div>
      {device.inventory_coverage && (
        <dl className="flex flex-wrap gap-x-5 gap-y-1 text-sm">
          {Object.entries(device.inventory_coverage.source_states ?? {}).map(
            ([source, state]) => (
              <div key={source} className="flex items-center gap-2">
                <dt className="text-muted-foreground">{source}</dt>
                <dd>{states[state]}</dd>
              </div>
            ),
          )}
        </dl>
      )}
      {device.inventory_coverage?.truncated && (
        <p className="text-sm text-muted-foreground">
          {text(
            "接口仅返回部分组件记录。",
            "The interface returned a partial component inventory.",
          )}
        </p>
      )}
      {device.inventory?.length ? (
        <InventoryRows inventory={device.inventory} />
      ) : (
        <div className="flex flex-wrap items-center gap-2">
          <p className="text-sm text-muted-foreground">
            {text(
              "当前没有可读的带外组件记录。",
              "No readable out-of-band component inventory is available.",
            )}
          </p>
          {onManage && (
            <Button size="sm" variant="outline" onClick={onManage}>
              {text("查看带外连接", "Review out-of-band connection")}
            </Button>
          )}
        </div>
      )}
    </section>
  );
}

function usePlanAction(scope: HardwareScope) {
  const navigate = useNavigate();
  const last = useRef<{ fingerprint: string; key: string } | undefined>(
    undefined,
  );
  return useMutation({
    mutationFn: (plan: HardwarePlan) => {
      const fingerprint = JSON.stringify(plan);
      if (last.current?.fingerprint !== fingerprint)
        last.current = { fingerprint, key: hardwareRequestKey() };
      return createHardwarePlan(plan, last.current.key);
    },
    onSuccess: (plan) =>
      navigate(
        provisionHardwarePath(scope, "/operations/" + plan.operation_id),
      ),
  });
}

function BmcControls({
  scope,
  assetId,
  device,
  canManage,
  canPlan,
}: {
  scope: HardwareScope;
  assetId: string;
  device: OobDevice;
  canManage: boolean;
  canPlan: boolean;
}) {
  const text = useHardwareText();
  const navigate = useNavigate();
  const cache = useQueryClient();
  const path = { asset_id: assetId };
  const [editing, setEditing] = useState(device.binding_state === "unbound");
  const [confirm, setConfirm] = useState<"binding" | "credential" | null>(null);
  const [power, setPower] = useState("");
  const [boot, setBoot] = useState("");
  const [bootMode, setBootMode] =
    useState<HardwarePlan["boot_enabled"]>("Once");
  const enabledBootModes = (["Once", "Continuous", "Disabled"] as const).filter(
    (value) =>
      device.boot_modes.includes(value) &&
      device.capabilities["boot." + value] === "supported",
  );
  const selectedBootMode =
    bootMode && enabledBootModes.includes(bootMode)
      ? bootMode
      : enabledBootModes[0];
  const binding = useMutation({
    mutationFn: (body: Schema["ProvisionOobBindingWrite"]) =>
      api
        .PUT("/provision/assets/{asset_id}/oob/binding", {
          params: { path, header: csrfHeaders() },
          body,
        })
        .then(unwrap),
    onSuccess: (value) => {
      cache.setQueryData([...scope.key, "oob", assetId], value);
      setEditing(false);
    },
  });
  const credential = useMutation({
    mutationFn: (body: Schema["ProvisionOobCredentialWrite"]) =>
      api
        .PUT("/provision/assets/{asset_id}/oob/credential", {
          params: { path, header: csrfHeaders() },
          body,
        })
        .then(unwrap),
    onSuccess: (value) =>
      cache.setQueryData([...scope.key, "oob", assetId], value),
  });
  const refresh = useMutation({
    mutationFn: () =>
      api
        .POST("/provision/assets/{asset_id}/oob/refresh", {
          params: { path, header: csrfHeaders() },
        })
        .then(unwrap),
    onSuccess: (value) => {
      cache.setQueryData([...scope.key, "oob", assetId], value);
      void cache.invalidateQueries({
        queryKey: [...scope.key, "bios", assetId],
      });
    },
  });
  const remove = useMutation({
    mutationFn: (target: "binding" | "credential") =>
      (target === "binding"
        ? api.DELETE("/provision/assets/{asset_id}/oob/binding", {
            params: { path, header: csrfHeaders() },
          })
        : api.DELETE("/provision/assets/{asset_id}/oob/credential", {
            params: { path, header: csrfHeaders() },
          })
      ).then(unwrap),
    onSuccess: (value) => {
      cache.setQueryData([...scope.key, "oob", assetId], value);
      setConfirm(null);
    },
  });
  const rotationKey = useRef(hardwareRequestKey());
  const rotation = useMutation({
    mutationFn: (body: Schema["ProvisionOobRotateWrite"]) =>
      api
        .POST("/provision/assets/{asset_id}/oob/credential/rotate", {
          params: { path, header: commandHeaders(rotationKey.current) },
          body,
        })
        .then(unwrap),
    onSuccess: (value) =>
      navigate(
        provisionHardwarePath(scope, "/operations/" + value.operation_id),
      ),
  });
  const plan = usePlanAction(scope);
  const submitBinding = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    const fields = new FormData(event.currentTarget);
    binding.mutate({
      endpoint: String(fields.get("endpoint")).trim(),
      expected_system_uuid: String(fields.get("uuid")).trim(),
      expected_serial: String(fields.get("serial")).trim(),
    });
  };
  return (
    <div className="mt-4 grid items-start gap-4 lg:grid-cols-[1.1fr_1fr]">
      <section className="space-y-4 rounded-xl border bg-card p-5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 className="flex items-center gap-2 text-base font-semibold">
            <Plug className="size-4" />
            {text("设备管理端点", "Management endpoint")}
          </h2>
          {canManage && !editing && (
            <Button
              size="sm"
              variant="outline"
              onClick={() => setEditing(true)}
            >
              {text("编辑绑定", "Edit binding")}
            </Button>
          )}
        </div>
        <div className="flex flex-wrap gap-2">
          <Badge variant="secondary">
            {hardwareLabel(device.binding_state, text)}
          </Badge>
          <Badge variant="outline">
            {hardwareLabel(device.access_state, text)}
          </Badge>
        </div>
        {editing && canManage ? (
          <form className="grid gap-3" onSubmit={submitBinding}>
            <Label htmlFor="bmc-endpoint">
              {text("BMC HTTPS 端点", "BMC HTTPS endpoint")}
            </Label>
            <Input
              id="bmc-endpoint"
              name="endpoint"
              type="url"
              required
              placeholder="https://…"
              defaultValue={device.endpoint}
            />
            <Label htmlFor="bmc-uuid">System UUID</Label>
            <Input
              id="bmc-uuid"
              name="uuid"
              required
              defaultValue={device.system_uuid}
            />
            <Label htmlFor="bmc-serial">
              {text("设备序列号", "System serial number")}
            </Label>
            <Input
              id="bmc-serial"
              name="serial"
              required
              defaultValue={device.serial}
            />
            <ErrorNotice error={binding.error} />
            <div className="flex gap-2">
              <Button disabled={binding.isPending}>
                {text("保存待验证绑定", "Save binding for verification")}
              </Button>
              {device.endpoint && (
                <Button
                  type="button"
                  variant="ghost"
                  onClick={() => setEditing(false)}
                >
                  {text("取消", "Cancel")}
                </Button>
              )}
            </div>
          </form>
        ) : (
          <dl className="grid grid-cols-[auto_1fr] gap-x-5 gap-y-2 text-sm">
            {(
              [
                [text("端点", "Endpoint"), device.endpoint],
                ["System UUID", device.system_uuid],
                ["SN", device.serial],
                [
                  text("型号", "Model"),
                  [device.manufacturer, device.model].filter(Boolean).join(" "),
                ],
                [text("BMC 版本", "BMC version"), device.bmc_version],
                [text("电源", "Power"), device.power_state],
                [
                  text("启动引导", "Boot override"),
                  [device.boot_target, device.boot_enabled]
                    .filter(Boolean)
                    .join(" · "),
                ],
              ] as const
            ).map(([label, value]) => (
              <div className="contents" key={label}>
                <dt className="text-muted-foreground">{label}</dt>
                <dd className="min-w-0 break-all">{value || "—"}</dd>
              </div>
            ))}
          </dl>
        )}
        {device.observed_at && (
          <div className="text-xs text-muted-foreground">
            {text("最近检查", "Last check")}{" "}
            <DateValue value={device.observed_at} />
          </div>
        )}
        {canManage && device.endpoint && (
          <div className="flex flex-wrap gap-2 border-t pt-3">
            <Button
              size="sm"
              variant="secondary"
              disabled={!device.credential || refresh.isPending}
              onClick={() => refresh.mutate()}
            >
              <RefreshCw className={refresh.isPending ? "animate-spin" : ""} />
              {text("验证连接并刷新", "Verify connection and refresh")}
            </Button>
            <Button
              size="sm"
              variant="ghost"
              onClick={() => setConfirm("binding")}
            >
              {text("解除绑定", "Unbind")}
            </Button>
          </div>
        )}
        <ErrorNotice error={refresh.error} />
      </section>
      <div className="space-y-4">
        {device.endpoint && (
          <section className="space-y-3 rounded-xl border bg-card p-5">
            <h2 className="text-base font-semibold">
              {text("凭据", "Credentials")}
            </h2>
            {device.credential && (
              <p className="text-sm text-muted-foreground">
                {device.credential.username} · v{device.credential.version} ·{" "}
                <DateValue value={device.credential.verified_at} />
              </p>
            )}
            {canManage && (
              <form
                className="grid gap-3"
                onSubmit={(e) => {
                  e.preventDefault();
                  const form = e.currentTarget;
                  const data = new FormData(form);
                  credential.mutate(
                    {
                      username: String(data.get("username")),
                      password: String(data.get("password")),
                    },
                    {
                      onSuccess: () => {
                        form.reset();
                        credential.reset();
                      },
                    },
                  );
                }}
              >
                <Label htmlFor="bmc-account">
                  {text("BMC 账户", "BMC account")}
                </Label>
                <Input
                  id="bmc-account"
                  name="username"
                  autoComplete="off"
                  required
                  defaultValue={device.credential?.username}
                />
                <Label htmlFor="bmc-password">
                  {text("BMC 密码", "BMC password")}
                </Label>
                <Input
                  id="bmc-password"
                  name="password"
                  type="password"
                  required
                  autoComplete="new-password"
                />
                <div className="flex flex-wrap gap-2">
                  <Button size="sm" disabled={credential.isPending}>
                    {text("验证并保存凭据", "Verify and save credentials")}
                  </Button>
                  {device.credential && (
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      onClick={() => setConfirm("credential")}
                    >
                      {text("解绑凭据", "Unbind credential")}
                    </Button>
                  )}
                </div>
                <ErrorNotice error={credential.error} />
              </form>
            )}
            {canManage &&
              device.capabilities.credential_rotate === "supported" && (
                <details className="border-t pt-3">
                  <summary className="cursor-pointer text-sm font-medium">
                    {text("轮换远端 BMC 密码", "Rotate remote BMC password")}
                  </summary>
                  <form
                    className="mt-3 space-y-3"
                    onSubmit={(e) => {
                      e.preventDefault();
                      const form = e.currentTarget;
                      const data = new FormData(form);
                      rotation.mutate(
                        {
                          password: String(data.get("password")),
                          recovery_evidence: String(data.get("evidence")),
                        },
                        { onSuccess: () => form.reset() },
                      );
                    }}
                  >
                    <Label>
                      {text("新密码", "New password")}
                      <Input
                        name="password"
                        type="password"
                        required
                        autoComplete="new-password"
                      />
                    </Label>
                    <Label>
                      {text(
                        "远端账户恢复依据",
                        "Remote account recovery evidence",
                      )}
                      <Input name="evidence" required />
                    </Label>
                    <Button
                      variant="outline"
                      size="sm"
                      disabled={rotation.isPending}
                    >
                      {text("生成轮换计划", "Plan rotation")}
                    </Button>
                    <ErrorNotice error={rotation.error} />
                  </form>
                </details>
              )}
          </section>
        )}
        <section className="space-y-3 rounded-xl border bg-card p-5">
          <h2 className="text-base font-semibold">
            {text("电源与引导", "Power and boot")}
          </h2>
          {canPlan &&
          device.capabilities.power === "supported" &&
          !!device.reset_modes.length ? (
            <div className="flex flex-wrap items-center gap-2">
              <Select value={power} onValueChange={setPower}>
                <SelectTrigger
                  aria-label={text("电源动作", "Power action")}
                  className="w-40"
                >
                  <SelectValue placeholder={text("电源动作", "Power action")} />
                </SelectTrigger>
                <SelectContent>
                  {device.reset_modes
                    .filter(
                      (value) =>
                        device.capabilities["power." + value] === "supported",
                    )
                    .map((value) => (
                      <SelectItem key={value} value={value}>
                        {value}
                      </SelectItem>
                    ))}
                </SelectContent>
              </Select>
              <Button
                variant="outline"
                size="sm"
                disabled={!power || plan.isPending}
                onClick={() =>
                  plan.mutate({
                    kind: "power",
                    asset_ids: [assetId],
                    power_action: power,
                  })
                }
              >
                {text("预检电源操作", "Preflight power action")}
              </Button>
            </div>
          ) : (
            <p className="text-sm text-muted-foreground">
              {text("电源控制", "Power control")} ·{" "}
              {hardwareLabel(
                device.capabilities.power ?? "needs_discovery",
                text,
              )}
            </p>
          )}
          {canPlan &&
          device.capabilities.boot === "supported" &&
          !!device.boot_targets.length ? (
            <div className="flex flex-wrap items-center gap-2">
              <Select value={boot} onValueChange={setBoot}>
                <SelectTrigger
                  aria-label={text("启动目标", "Boot target")}
                  className="w-36"
                >
                  <SelectValue placeholder={text("启动目标", "Boot target")} />
                </SelectTrigger>
                <SelectContent>
                  {device.boot_targets.map((value) => (
                    <SelectItem key={value} value={value}>
                      {value}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <Select
                value={selectedBootMode}
                onValueChange={(v) => {
                  if (v === "Once" || v === "Disabled" || v === "Continuous")
                    setBootMode(v);
                }}
              >
                <SelectTrigger
                  aria-label={text("启动模式", "Boot mode")}
                  className="w-28"
                >
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {device.boot_modes
                    .filter((v) =>
                      ["Once", "Continuous", "Disabled"].includes(v),
                    )
                    .map((value) => (
                      <SelectItem key={value} value={value}>
                        {value}
                      </SelectItem>
                    ))}
                </SelectContent>
              </Select>
              <Button
                variant="outline"
                size="sm"
                disabled={
                  !selectedBootMode ||
                  (!boot && selectedBootMode !== "Disabled") ||
                  plan.isPending
                }
                onClick={() =>
                  plan.mutate({
                    kind: "boot",
                    asset_ids: [assetId],
                    boot_target:
                      selectedBootMode === "Disabled" ? undefined : boot,
                    boot_enabled: selectedBootMode,
                  })
                }
              >
                {text("预检启动引导", "Preflight boot override")}
              </Button>
            </div>
          ) : (
            <p className="text-sm text-muted-foreground">
              {text("启动引导", "Boot override")} ·{" "}
              {hardwareLabel(
                device.capabilities.boot ?? "needs_discovery",
                text,
              )}
            </p>
          )}
          <ErrorNotice error={plan.error} />
        </section>
      </div>
      <Confirm
        open={!!confirm}
        title={
          confirm === "credential"
            ? text("解绑凭据", "Unbind credential")
            : text("解除带外绑定", "Unbind management endpoint")
        }
        description={text(
          "此操作将更新该设备的管理绑定。既有执行记录将保留。",
          "This updates the device management binding. Existing operation records are retained.",
        )}
        pending={remove.isPending}
        error={remove.error}
        onConfirm={() => confirm && remove.mutate(confirm)}
        onClose={() => setConfirm(null)}
      />
    </div>
  );
}

function BiosControls({
  scope,
  assetId,
  device,
  canPlan,
}: {
  scope: HardwareScope;
  assetId: string;
  device: OobDevice;
  canPlan: boolean;
}) {
  const text = useHardwareText();
  const [changes, setChanges] = useState<Record<string, unknown>>({});
  const result = useQuery({
    queryKey: [...scope.key, "bios", assetId],
    queryFn: ({ signal }) =>
      api
        .GET("/provision/assets/{asset_id}/bios", {
          signal,
          params: { path: { asset_id: assetId } },
        })
        .then(unwrap),
    retry: false,
  });
  const plan = usePlanAction(scope);
  const current = result.data;
  const writable = canPlan && device.capabilities.bios === "supported";
  const update = (key: string, value: unknown) =>
    setChanges((map) => {
      const next = { ...map };
      if (value === current?.current[key]) delete next[key];
      else next[key] = value;
      return next;
    });
  return (
    <section className="mt-4 space-y-3 rounded-xl border bg-card p-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-base font-semibold">
          {text("BIOS 属性", "BIOS attributes")}
          {current?.version && " · " + current.version}
        </h2>
        <Button
          variant="outline"
          size="sm"
          disabled={result.isFetching}
          onClick={() => void result.refetch()}
        >
          <RefreshCw />
          {text("刷新", "Refresh")}
        </Button>
      </div>
      <ErrorNotice error={result.error ?? plan.error} />
      {result.isPending && <Skeleton className="h-48" />}
      {current && current.state !== "available" && (
        <p className="text-sm text-muted-foreground">
          {hardwareLabel(current.state, text)}
        </p>
      )}
      {current?.state === "available" && (
        <div>
          <div className="flex flex-wrap gap-3 border-b pb-3 text-xs text-muted-foreground">
            {current.registry && <span>{current.registry}</span>}
            {current.observed_at && <DateValue value={current.observed_at} />}
          </div>
          <div className="divide-y">
            {Object.entries(current.current).map(([key, value]) => {
              const attr = current.attributes[key];
              const available = writable && !!attr && !attr.read_only;
              return (
                <div
                  key={key}
                  className="grid items-center gap-2 py-3 text-sm md:grid-cols-[1.4fr_1fr_1fr_1.4fr]"
                >
                  <p className="break-all font-medium">{key}</p>
                  <p>
                    <span className="text-muted-foreground">
                      {text("生效 ", "Current ")}
                    </span>
                    {String(value)}
                  </p>
                  <p>
                    <span className="text-muted-foreground">
                      {text("待生效 ", "Pending ")}
                    </span>
                    {String(current.pending[key] ?? "—")}
                  </p>
                  {available ? (
                    attr.allowed.length || typeof value === "boolean" ? (
                      <Select
                        value={String(changes[key] ?? value)}
                        onValueChange={(v) =>
                          update(
                            key,
                            typeof value === "boolean"
                              ? v === "true"
                              : typeof value === "number"
                                ? Number(v)
                                : v,
                          )
                        }
                      >
                        <SelectTrigger aria-label={key}>
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          {[
                            ...new Set([
                              String(value),
                              ...(attr.allowed.length
                                ? attr.allowed
                                : ["true", "false"]),
                            ]),
                          ].map((v) => (
                            <SelectItem value={v} key={v}>
                              {v}
                            </SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                    ) : (
                      <Input
                        value={String(changes[key] ?? value)}
                        type={typeof value === "number" ? "number" : "text"}
                        aria-label={key}
                        onChange={(e) =>
                          update(
                            key,
                            typeof value === "number"
                              ? Number(e.target.value)
                              : e.target.value,
                          )
                        }
                      />
                    )
                  ) : (
                    <span className="text-xs text-muted-foreground">
                      {attr?.read_only ? text("只读", "Read only") : "—"}
                    </span>
                  )}
                </div>
              );
            })}
          </div>
          {writable && (
            <div className="mt-3 flex justify-end gap-2 border-t pt-3">
              <Button variant="ghost" onClick={() => setChanges({})}>
                {text("清除编辑", "Clear edits")}
              </Button>
              <Button
                disabled={!Object.keys(changes).length || plan.isPending}
                onClick={() =>
                  plan.mutate({
                    kind: "bios",
                    asset_ids: [assetId],
                    bios_attributes: changes,
                  })
                }
              >
                {text("生成 BIOS 变更计划", "Plan BIOS changes")}
              </Button>
            </div>
          )}
        </div>
      )}
    </section>
  );
}

function DeviceFirmware({
  scope,
  assetId,
  device,
  canPlan,
}: {
  scope: HardwareScope;
  assetId: string;
  device: OobDevice;
  canPlan: boolean;
}) {
  const text = useHardwareText();
  const [selected, setSelected] = useState("");
  const result = useQuery({
    queryKey: [...scope.key, "packages-for-device"],
    enabled: canPlan && device.capabilities.firmware === "supported",
    queryFn: ({ signal }) =>
      api
        .GET("/provision/firmware-packages", {
          signal,
          params: { query: { limit: 100 } },
        })
        .then(unwrap),
  });
  const plan = usePlanAction(scope);
  return (
    <section className="mt-4 space-y-3 rounded-xl border bg-card p-5">
      <h2 className="text-base font-semibold">
        {text("已发现组件和固件", "Discovered components and firmware")}
      </h2>
      <div className="divide-y">
        {device.firmware.map((part) => (
          <div
            key={part.uri}
            className="flex justify-between gap-3 py-3 text-sm"
          >
            <span className="font-medium">{part.name}</span>
            <span className="tabular-nums">{part.version || "—"}</span>
          </div>
        ))}
      </div>
      {!device.firmware.length && (
        <p className="text-sm text-muted-foreground">
          {text("暂无设备固件观测。", "No device firmware observations.")}
        </p>
      )}
      {canPlan && device.capabilities.firmware === "supported" ? (
        <div className="flex flex-wrap gap-2 border-t pt-3">
          <Select value={selected} onValueChange={setSelected}>
            <SelectTrigger
              className="w-60"
              aria-label={text("选择固件包", "Choose firmware package")}
            >
              <SelectValue
                placeholder={text(
                  "选择已批准固件包",
                  "Choose approved package",
                )}
              />
            </SelectTrigger>
            <SelectContent>
              {result.data?.items
                .filter((p) => p.state === "approved")
                .map((p) => (
                  <SelectItem key={p.package_id} value={p.package_id}>
                    {p.component} · {p.version}
                  </SelectItem>
                ))}
            </SelectContent>
          </Select>
          <Button
            disabled={!selected || plan.isPending}
            onClick={() =>
              plan.mutate({
                kind: "firmware",
                asset_ids: [assetId],
                firmware_package_id: selected,
                canary: 1,
              })
            }
          >
            {text("核对适配性", "Check compatibility")}
          </Button>
        </div>
      ) : (
        <p className="text-sm text-muted-foreground">
          {hardwareLabel(
            device.capabilities.firmware ?? "needs_discovery",
            text,
          )}
        </p>
      )}
      <ErrorNotice error={result.error ?? plan.error} />
    </section>
  );
}
