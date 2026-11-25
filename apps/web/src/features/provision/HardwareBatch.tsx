import { useRef, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { Link, useNavigate } from "react-router-dom";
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
import { DateValue, ErrorNotice } from "../admin/common";
import { FirmwareLibrary } from "./FirmwareLibrary";
import {
  createHardwarePlan,
  hardwareLabel,
  hardwareRequestKey,
  provisionHardwarePath,
  useHardwareText,
  type FirmwarePackage,
  type HardwarePlan,
  type HardwareScope,
} from "./hardware-ui";

type Inspection =
  components["schemas"]["ProvisionHardwareInspectionRequest"]["kind"];
type BatchKind =
  HardwarePlan["kind"] | Exclude<Inspection, "bios"> | "bios_read";

export function HardwareBatch({
  scope,
  targets,
  labels,
  clear,
  firmwareOnly = false,
}: {
  scope: HardwareScope;
  targets: string[];
  labels: Record<string, string>;
  clear: () => void;
  firmwareOnly?: boolean;
}) {
  const text = useHardwareText();
  const navigate = useNavigate();
  const canPlan = scope.permissions.includes("provision.hardware.plan");
  const [kind, setKind] = useState<BatchKind>(
    firmwareOnly ? "firmware" : "verify",
  );
  const [parameter, setParameter] = useState("");
  const [firmware, setFirmware] = useState<FirmwarePackage>();
  const [biosKey, setBiosKey] = useState("");
  const [canary, setCanary] = useState(1);
  const [parallel, setParallel] = useState(2);
  const last = useRef<{ fingerprint: string; key: string } | undefined>(
    undefined,
  );
  const inspection =
    kind === "verify" || kind === "inventory" || kind === "bios_read";
  const selected = targets[0];
  const device = useQuery({
    queryKey: [...scope.key, "oob", selected],
    enabled: !!selected && (kind === "boot" || kind === "power"),
    queryFn: ({ signal }) =>
      api
        .GET("/provision/assets/{asset_id}/oob", {
          signal,
          params: { path: { asset_id: selected } },
        })
        .then(unwrap),
  });
  const bios = useQuery({
    queryKey: [...scope.key, "bios", selected],
    enabled: !!selected && kind === "bios",
    queryFn: ({ signal }) =>
      api
        .GET("/provision/assets/{asset_id}/bios", {
          signal,
          params: { path: { asset_id: selected } },
        })
        .then(unwrap),
  });
  const check = useMutation({
    mutationFn: (kind: Inspection) =>
      api
        .POST("/provision/hardware-inspections", {
          params: { header: csrfHeaders() },
          body: { kind, asset_ids: targets },
        })
        .then(unwrap),
  });
  const plan = useMutation({
    mutationFn: (input: HardwarePlan) => {
      const fingerprint = JSON.stringify(input);
      if (last.current?.fingerprint !== fingerprint)
        last.current = { fingerprint, key: hardwareRequestKey() };
      return createHardwarePlan(input, last.current.key);
    },
    onSuccess: (value) =>
      navigate(
        provisionHardwarePath(scope, "/operations/" + value.operation_id),
      ),
  });
  const options: { value: BatchKind; label: string }[] = [
    { value: "verify", label: text("验证连接", "Verify connections") },
    {
      value: "inventory",
      label: text("设备库存检查", "Read hardware inventory"),
    },
    { value: "bios_read", label: text("读取 BIOS", "Read BIOS") },
    ...(canPlan
      ? ["firmware", "power", "boot", "bios"].map((v) => ({
          value: v as HardwarePlan["kind"],
          label: hardwareLabel(v, text),
        }))
      : []),
  ];
  const attributes = Object.entries(bios.data?.attributes ?? {}).filter(
    ([, meta]) => !meta.read_only,
  );
  const attr = bios.data?.attributes[biosKey];
  const current = bios.data?.current[biosKey];
  const mode = (["Once", "Continuous"] as const).find(
    (value) =>
      device.data?.boot_modes.includes(value) &&
      device.data.capabilities["boot." + value] === "supported",
  );
  const canRun = inspection
    ? targets.length > 0 && targets.length <= 20
    : canPlan &&
      (kind === "firmware" ? firmware?.state === "approved" : !!parameter) &&
      (kind !== "bios" || !!biosKey) &&
      (kind !== "boot" || !!mode) &&
      (kind !== "firmware" ||
        (canary >= 1 &&
          canary <= Math.min(targets.length, 20) &&
          parallel >= 1 &&
          parallel <= 20));
  function submit() {
    if (inspection) {
      check.mutate(kind === "bios_read" ? "bios" : kind);
      return;
    }
    const input: HardwarePlan = { kind, asset_ids: targets };
    if (kind === "firmware" && firmware)
      Object.assign(input, {
        firmware_package_id: firmware.package_id,
        canary,
        max_parallel: parallel,
        stop_on_failure: true,
      });
    if (kind === "power") input.power_action = parameter;
    if (kind === "boot")
      Object.assign(input, { boot_target: parameter, boot_enabled: mode });
    if (kind === "bios")
      input.bios_attributes = {
        [biosKey]:
          typeof current === "boolean"
            ? parameter === "true"
            : typeof current === "number"
              ? Number(parameter)
              : parameter,
      };
    plan.mutate(input);
  }
  const pick = (label: string, items: [string, string][]) => (
    <Select value={parameter} onValueChange={setParameter}>
      <SelectTrigger aria-label={label}>
        <SelectValue placeholder={label} />
      </SelectTrigger>
      <SelectContent>
        {items.map(([value, text]) => (
          <SelectItem key={value} value={value}>
            {text}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
  return (
    <section className="space-y-4 rounded-xl border bg-card p-4">
      <div className="flex items-center justify-between gap-2">
        <h2 className="text-base font-semibold">
          {firmwareOnly
            ? text("批量升级固件", "Batch firmware upgrade")
            : text("批量硬件操作", "Batch hardware operations")}
        </h2>
        <Badge variant="outline">{targets.length}</Badge>
      </div>
      {!targets.length && firmwareOnly && (
        <FirmwareLibrary
          scope={scope}
          targets={targets}
          onSelect={setFirmware}
        />
      )}
      {!!targets.length ? (
        <>
          {!firmwareOnly && (
            <Select
              value={kind}
              onValueChange={(v) => {
                setKind(v as BatchKind);
                setParameter("");
                setBiosKey("");
                check.reset();
                plan.reset();
              }}
            >
              <SelectTrigger aria-label={text("操作类型", "Operation type")}>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {options.map(({ value, label }) => (
                  <SelectItem key={value} value={value}>
                    {label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          )}
          {kind === "power" &&
            pick(
              text("选择电源动作", "Choose power action"),
              (device.data?.reset_modes ?? [])
                .filter(
                  (v) =>
                    device.data?.capabilities["power." + v] === "supported",
                )
                .map((v) => [v, v]),
            )}
          {kind === "boot" &&
            pick(
              text("选择启动目标", "Choose boot target"),
              (device.data?.boot_targets ?? []).map((v) => [v, v]),
            )}
          {kind === "bios" && (
            <>
              <Select
                value={biosKey}
                onValueChange={(v) => {
                  setBiosKey(v);
                  setParameter("");
                }}
              >
                <SelectTrigger aria-label={text("BIOS 属性", "BIOS attribute")}>
                  <SelectValue
                    placeholder={text(
                      "选择 BIOS 属性",
                      "Choose BIOS attribute",
                    )}
                  />
                </SelectTrigger>
                <SelectContent>
                  {attributes.map(([key]) => (
                    <SelectItem key={key} value={key}>
                      {key}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              {attr &&
                (attr.allowed.length || typeof current === "boolean" ? (
                  pick(
                    text("选择目标值", "Choose target value"),
                    (attr.allowed.length
                      ? attr.allowed
                      : ["true", "false"]
                    ).map((v) => [v, v]),
                  )
                ) : (
                  <Input
                    aria-label={text("目标值", "Target value")}
                    type={typeof current === "number" ? "number" : "text"}
                    value={parameter}
                    onChange={(e) => setParameter(e.target.value)}
                  />
                ))}
            </>
          )}
          {kind === "firmware" && (
            <>
              <FirmwareLibrary
                scope={scope}
                targets={targets}
                onSelect={setFirmware}
                selected={firmware}
              />
              <details className="text-sm">
                <summary className="cursor-pointer">
                  {text("分批设置", "Rollout settings")}
                </summary>
                <div className="mt-3 grid grid-cols-2 gap-3">
                  <Label>
                    {text("先行设备数", "Canary size")}
                    <Input
                      type="number"
                      min={1}
                      max={Math.min(targets.length, 20)}
                      value={canary}
                      onChange={(e) => setCanary(Number(e.target.value))}
                    />
                  </Label>
                  <Label>
                    {text("最大并发", "Max concurrency")}
                    <Input
                      type="number"
                      min={1}
                      max={20}
                      value={parallel}
                      onChange={(e) => setParallel(Number(e.target.value))}
                    />
                  </Label>
                </div>
              </details>
            </>
          )}
          {inspection && targets.length > 20 && (
            <p role="status" className="text-xs text-muted-foreground">
              {text(
                "一次检查最多 20 台设备。",
                "Inspect up to 20 devices at a time.",
              )}
            </p>
          )}
          {(kind === "power" || kind === "boot" || kind === "bios") && (
            <p className="text-xs text-muted-foreground">
              {text(
                "选项从首个目标读取。预检会逐台核对适用性。",
                "Options are read from the first device. Preflight checks each target.",
              )}
            </p>
          )}
          <div className="flex flex-wrap justify-between gap-2">
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                clear();
                check.reset();
              }}
            >
              {text("清空选择", "Clear selection")}
            </Button>
            <Button
              disabled={!canRun || plan.isPending || check.isPending}
              onClick={submit}
            >
              {inspection
                ? text("读取设备结果", "Read device results")
                : kind === "firmware"
                  ? text(
                      "核对并创建升级批次",
                      "Verify and create upgrade batch",
                    )
                  : text("预检并生成计划", "Preflight and plan")}
            </Button>
          </div>
        </>
      ) : (
        <p className="text-sm text-muted-foreground">
          {firmwareOnly
            ? text("选择本次升级的设备。", "Select devices for this upgrade.")
            : text(
                "选择设备以检查状态或创建计划。",
                "Select devices to inspect or plan an operation.",
              )}
        </p>
      )}
      <ErrorNotice
        error={plan.error ?? check.error ?? device.error ?? bios.error}
      />
      {check.data && (
        <div className="divide-y rounded-lg border">
          {check.data.items.map((item) => (
            <div key={item.asset_id} className="space-y-1 p-3 text-xs">
              <div className="flex items-center justify-between gap-2">
                <Link
                  to={provisionHardwarePath(scope, "/" + item.asset_id)}
                  className="min-w-0 truncate font-medium hover:underline"
                >
                  {labels[item.asset_id] ?? item.asset_id}
                </Link>
                <Badge variant="outline">
                  {hardwareLabel(item.status, text)}
                </Badge>
              </div>
              {item.observed_at && <DateValue value={item.observed_at} />}
              {item.system && (
                <p className="text-muted-foreground">
                  {[
                    item.system.model,
                    item.system.bmc_version,
                    item.system.power_state,
                  ]
                    .filter(Boolean)
                    .join(" · ")}
                </p>
              )}
              {item.bios && (
                <p className="text-muted-foreground">
                  {item.bios.version} · {Object.keys(item.bios.current).length}{" "}
                  {text("个属性", "attributes")}
                </p>
              )}
              {item.message && (
                <p className="text-muted-foreground">{item.message}</p>
              )}
            </div>
          ))}
        </div>
      )}
    </section>
  );
}
