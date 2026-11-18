import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Loader2, Network, Radio, Save } from "lucide-react";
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
          value={value[key] ?? ""}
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
    <section className="rounded-xl border bg-card">
      <div className="flex flex-wrap items-center justify-between gap-3 px-5 py-4">
        <div className="flex items-center gap-3">
          <Network className="size-5 text-primary" />
          <div>
            <h2 className="font-semibold">
              {w("ZTP 引导服务", "ZTP boot services")}
            </h2>
            <p className="text-xs text-muted-foreground">
              {value.subnet ||
                w("先设置管理网络", "Configure the management network")}
            </p>
          </div>
          <Badge variant="outline">
            {result?.reachable
              ? w("Kea 运行中", "Kea running")
              : w("等待探活", "Not checked")}
          </Badge>
          {result?.tftp_ready && (
            <Badge variant="outline">TFTP {w("可用", "ready")}</Badge>
          )}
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
          {w("探活 DHCP / TFTP", "Probe DHCP / TFTP")}
        </Button>
      </div>
      {result && (
        <div role="status" className="border-t bg-muted/20 px-5 py-3 text-sm">
          <p>
            {result.ready
              ? w("DHCP 配置已就绪", "DHCP configuration ready")
              : result.message}
          </p>
          {!result.tftp_ready && (
            <p className="mt-1 text-xs text-destructive">
              TFTP: {result.tftp_message || w("尚未就绪", "Not ready")}
            </p>
          )}
          <p className="mt-1 font-mono text-xs text-muted-foreground">
            {result.control_url} · {result.version} ·{" "}
            {new Date(result.checked_at).toLocaleString(i18n.language)}
          </p>
        </div>
      )}
      <details open={!initial.revision} className="border-t">
        <summary className="cursor-pointer px-5 py-3 text-sm font-medium">
          {w("环境与安装资源设置", "Environment & installation resources")}
        </summary>
        <div className="space-y-5 px-5 pb-5">
          <div className="grid gap-6 lg:grid-cols-2">
            <div className="space-y-4">
              <h3 className="text-sm font-medium">
                {w(
                  "管理网络（首次设置）",
                  "Management network (initial setup)",
                )}
              </h3>
              <div className="grid gap-4 sm:grid-cols-2">
                {fields([
                  [
                    "interface",
                    "服务端管理网卡 *",
                    "Server management interface *",
                    "eno1 / eth0",
                  ],
                  [
                    "subnet",
                    "管理网段 *",
                    "Management subnet *",
                    "192.0.2.0/24",
                  ],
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
                  ["router", "管理网关", "Management gateway", "192.0.2.1"],
                  [
                    "bootstrap_base_url",
                    "设备可访问的 Keel 地址",
                    "Device-accessible Keel URL",
                    "http://keel-host:5174",
                  ],
                ])}
              </div>
            </div>
            <div className="space-y-4">
              <h3 className="text-sm font-medium">
                {w(
                  "裸机安装（已有系统无需重装）",
                  "Bare-metal installation (skip for existing NOS)",
                )}
              </h3>
              {fields([
                [
                  "nos_image_url",
                  "NOS 镜像地址",
                  "NOS image URL",
                  "http://image-server/cumulus.bin",
                ],
                ["nos_version", "目标系统版本", "Target NOS version", "5.16.0"],
              ])}
              <p className="text-xs text-muted-foreground">
                {w(
                  "设备初始化参数从已选设备和管理地址规划生成。",
                  "Bootstrap parameters come from selected devices and management-address planning.",
                )}
              </p>
              <details>
                <summary className="cursor-pointer text-sm">
                  {w(
                    "使用自备 NVUE 配置文件",
                    "Use a custom NVUE configuration file",
                  )}
                </summary>
                <div className="mt-3">
                  {fields([
                    [
                      "parameter_file_url",
                      "NVUE 文件地址",
                      "NVUE file URL",
                      "https://.../startup.yaml",
                    ],
                  ])}
                </div>
              </details>
            </div>
          </div>
          <div className="flex justify-end gap-2">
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
        </div>
      </details>
      <ErrorNotice error={save.error || probe.error || apply.error} />
    </section>
  );
}
