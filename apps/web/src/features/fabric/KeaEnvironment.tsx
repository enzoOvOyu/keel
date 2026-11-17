import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  CheckCircle2,
  AlertCircle,
  Loader2,
  Network,
  Radio,
  Server,
  Save,
} from "lucide-react";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import { ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";

type S = components["schemas"];
export function KeaEnvironment({ queryKey }: { queryKey: unknown[] }) {
  const configuration = useQuery({
    queryKey: [...queryKey, "ztp-environment"],
    queryFn: ({ signal }) =>
      api.GET("/fabric/ztp/environment", { signal }).then(unwrap),
    retry: false,
  });
  if (configuration.isPending) return <Skeleton className="h-80" />;
  if (configuration.error)
    return (
      <ErrorNotice
        error={configuration.error}
        retry={() => configuration.refetch()}
      />
    );
  return (
    configuration.data && (
      <EnvironmentForm
        key={configuration.data.revision}
        initial={configuration.data}
        queryKey={queryKey}
      />
    )
  );
}
function EnvironmentForm({
  initial,
  queryKey,
}: {
  initial: S["FabricZTPEnvironment"];
  queryKey: unknown[];
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("en") ? en : zh;
  const ctx = useEngineering();
  const configure = ctx.data?.permissions.includes("fabric.configure");
  const deploy = ctx.data?.permissions.includes("fabric.deploy");
  const cache = useQueryClient();
  const [value, setValue] = useState(initial);
  const [result, setResult] = useState<S["FabricKeaProbe"]>();
  const dirty = JSON.stringify(value) !== JSON.stringify(initial);
  const save = useMutation({
    mutationFn: () =>
      api
        .PUT("/fabric/ztp/environment", {
          params: { header: csrfHeaders() },
          body: value,
        })
        .then(unwrap),
    onSuccess: (data) =>
      cache.setQueryData([...queryKey, "ztp-environment"], data),
  });
  const probe = useMutation({
    mutationFn: () =>
      api
        .POST("/fabric/ztp/kea/probe", { params: { header: csrfHeaders() } })
        .then(unwrap),
    onSuccess: setResult,
  });
  const apply = useMutation({
    mutationFn: () =>
      api
        .POST("/fabric/ztp/kea/apply", {
          params: { header: csrfHeaders() },
          body: value,
        })
        .then(unwrap),
    onSuccess: setResult,
  });
  const pending = save.isPending || apply.isPending || probe.isPending;
  const fields = (
    items: [keyof S["FabricZTPEnvironment"], string, string, string][],
  ) =>
    items.map(([key, zh, en, placeholder]) => (
      <div key={key} className="space-y-2">
        <Label htmlFor={`kea-${key}`}>{w(zh, en)}</Label>
        <Input
          id={`kea-${key}`}
          value={value[key]}
          placeholder={placeholder}
          disabled={!configure || pending}
          onChange={(e) => {
            setValue((v) => ({ ...v, [key]: e.target.value }));
            setResult(undefined);
          }}
        />
      </div>
    ));
  return (
    <section className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <div className="rounded-lg bg-primary/10 p-2 text-primary">
            <Network className="size-5" />
          </div>
          <div>
            <h2 className="text-lg font-semibold">
              {w("ZTP 引导接入", "ZTP onboarding")}
            </h2>
            <p className="text-sm text-muted-foreground">
              {w(
                "管理网络 → DHCP → 初始化资源 → 设备接入",
                "Management network → DHCP → bootstrap resources → onboarding",
              )}
            </p>
          </div>
        </div>
        <Button
          variant="outline"
          disabled={pending}
          onClick={() => probe.mutate()}
        >
          {probe.isPending ? (
            <Loader2 className="size-4 animate-spin" />
          ) : (
            <Radio className="size-4" />
          )}
          {w("探活 Kea DHCP", "Probe Kea DHCP")}
        </Button>
      </div>
      <div className="grid gap-5 xl:grid-cols-[1.2fr_1fr]">
        <div className="rounded-xl border bg-card">
          <div className="flex items-center justify-between border-b px-5 py-4">
            <h3 className="flex items-center gap-2 font-medium">
              <Server className="size-4" />
              {w("管理网络与 DHCP", "Management network & DHCP")}
            </h3>
            <Badge variant={result?.ready ? "default" : "outline"}>
              {result?.ready
                ? w("DHCP 已就绪", "DHCP ready")
                : result?.reachable
                  ? w("服务可达", "Service reachable")
                  : w("待探活", "Not checked")}
            </Badge>
          </div>
          <div className="space-y-4 p-5">
            <div className="grid gap-4 sm:grid-cols-2">
              {fields([
                [
                  "interface",
                  "服务端管理网卡 *",
                  "Server management interface *",
                  "eno1 / eth0",
                ],
                ["subnet", "管理网段 *", "Management subnet *", "192.0.2.0/24"],
                [
                  "pool_start",
                  "动态地址起点 *",
                  "Dynamic pool start *",
                  "192.0.2.100",
                ],
                [
                  "pool_end",
                  "动态地址终点 *",
                  "Dynamic pool end *",
                  "192.0.2.200",
                ],
                [
                  "router",
                  "管理网关（选填）",
                  "Management gateway (optional)",
                  "192.0.2.1",
                ],
                [
                  "bootstrap_base_url",
                  "设备可访问的 Keel 地址",
                  "Device-accessible Keel URL",
                  "http://keel-host:8082",
                ],
              ])}
            </div>
            <p className="text-xs text-muted-foreground">
              {w(
                "网卡属于 Kea 所在主机。交换机通过同一管理 VLAN 或 DHCP Relay 获取地址。",
                "The interface belongs to the Kea host. Switches obtain addresses through the management VLAN or DHCP Relay.",
              )}
            </p>
            <div className="flex flex-wrap justify-end gap-2">
              <Button
                variant="outline"
                disabled={
                  !configure || pending || (!dirty && initial.revision > 0)
                }
                onClick={() => save.mutate()}
              >
                <Save className="size-4" />
                {w("保存设置", "Save settings")}
              </Button>
              <Button
                disabled={!deploy || pending || dirty || !initial.revision}
                onClick={() => apply.mutate()}
              >
                {apply.isPending && <Loader2 className="size-4 animate-spin" />}
                {w("应用 DHCP 配置", "Apply DHCP configuration")}
              </Button>
            </div>
            {dirty && (
              <p className="text-right text-xs text-muted-foreground">
                {w("有未保存的修改", "Unsaved changes")}
              </p>
            )}
            {!deploy && (
              <p className="text-xs text-muted-foreground">
                {w(
                  "当前账号没有发布 DHCP 配置的权限。",
                  "This account cannot deploy DHCP configuration.",
                )}
              </p>
            )}
          </div>
        </div>
        <div className="rounded-xl border bg-card">
          <div className="flex items-center justify-between border-b px-5 py-4">
            <h3 className="font-medium">
              {w("初始化资源", "Bootstrap resources")}
            </h3>
            <Badge variant="outline">{w("原生 ZTP", "Native ZTP")}</Badge>
          </div>
          <div className="space-y-4 p-5">
            {fields([
              [
                "nos_image_url",
                "NOS 镜像地址（选填）",
                "NOS image URL (optional)",
                "https://.../cumulus-linux.bin",
              ],
              [
                "parameter_file_url",
                "NVUE 参数文件地址（选填）",
                "NVUE parameter file URL (optional)",
                "https://.../parameters.json",
              ],
              [
                "script_file_ref",
                "初始化脚本引用（选填）",
                "Bootstrap script reference (optional)",
                w("后续关联 Flows 固定文件版本", "Flows fixed-file reference"),
              ],
            ])}
            <p className="text-xs text-muted-foreground">
              {w(
                "资源在创建批次时固定。ONIE 引导镜像安装；Cumulus 原生接入可应用 NVUE 参数文件。脚本导入与 Flows 批量执行预留。",
                "Resources are captured when a batch is created. ONIE boots the installer; native Cumulus ZTP can apply NVUE parameters. Script import and Flows dispatch remain reserved.",
              )}
            </p>
          </div>
        </div>
      </div>
      <ErrorNotice error={save.error || probe.error || apply.error} />
      {result && (
        <div
          role="status"
          className="flex flex-wrap items-start gap-3 rounded-lg border bg-muted/30 px-4 py-3 text-sm"
        >
          {result.ready ? (
            <CheckCircle2 className="mt-0.5 size-4 shrink-0 text-primary" />
          ) : (
            <AlertCircle className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
          )}
          <div className="min-w-0 flex-1">
            <p className="font-medium">
              {result.ready
                ? w(
                    "服务与项目 DHCP 配置已就绪",
                    "Service and project DHCP configuration ready",
                  )
                : result.reachable
                  ? w(
                      "Kea 服务可达，DHCP 配置尚未就绪",
                      "Kea reachable; DHCP configuration not ready",
                    )
                  : w("Kea 服务不可达", "Kea unavailable")}
            </p>
            <p className="mt-1 break-words text-xs text-muted-foreground">
              {result.ready
                ? w(
                    "项目管理网段已生效。现场交换机仍需接入对应 VLAN 或 DHCP Relay。",
                    "Project subnet is active. Site switches must connect through the management VLAN or DHCP Relay.",
                  )
                : result.reachable &&
                    result.message.startsWith("Kea is reachable;")
                  ? w(
                      "服务已连接，请保存并应用项目管理网络配置。",
                      "Service connected. Save and apply the project management network.",
                    )
                  : result.message}
            </p>
            <p className="mt-2 break-all font-mono text-xs">
              {result.control_url || "—"}
              {result.version && ` · ${result.version}`} ·{" "}
              {new Date(result.checked_at).toLocaleString(i18n.language)}
            </p>
            {result.subnets.length > 0 && (
              <p className="mt-1 text-xs">
                {result.interfaces.join(", ")} · {result.subnets.join(", ")}
              </p>
            )}
          </div>
        </div>
      )}
    </section>
  );
}
