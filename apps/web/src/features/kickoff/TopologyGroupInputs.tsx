import { Input } from "@keel/ui/components/input";
import { useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import { ErrorNotice } from "../admin/common";
type S = components["schemas"];
type Props = {
  items: S["KickoffRuleResult"][];
  updated: () => void;
  busyChanged?: (busy: boolean) => void;
};
export function NetworkRoleGroup({ items, updated, busyChanged }: Props) {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const [role, setRole] = useState("");
  const save = useMutation({
    onMutate: () => busyChanged?.(true),
    onSettled: () => busyChanged?.(false),
    mutationFn: async () => {
      const assets = await Promise.all(
        items.map(
          async (i) =>
            unwrap(
              await api.GET("/cmdb/assets/{assetId}", {
                params: { path: { assetId: i.entity_ref } },
              }),
            ).data,
        ),
      );
      if (!assets.some((a) => !a.device_role))
        return { items: [], succeeded_count: 0, failed_count: 0 };
      return unwrap(
        await api.POST("/cmdb/assets/bulk-update", {
          params: {
            header: {
              ...csrfHeaders(),
              "Idempotency-Key": crypto.randomUUID(),
            },
          },
          body: {
            items: assets
              .filter((a) => !a.device_role)
              .map((a) => ({
                asset_id: a.asset_id,
                revision: a.revision,
                patch: { device_role: role },
              })),
          },
        }),
      );
    },
    onSuccess: updated,
  });
  return (
    <div className="space-y-4 rounded-lg border p-4">
      <p className="text-sm">
        {zh
          ? `为这 ${items.length} 台设备确认共同的网络用途。仅填写仍未知的角色，已有角色保持不变。`
          : `Confirm the shared network role for ${items.length} devices. Existing roles are preserved.`}
      </p>
      <Select value={role} onValueChange={setRole} disabled={save.isPending}>
        <SelectTrigger>
          <SelectValue
            placeholder={zh ? "选择网络用途" : "Choose a network role"}
          />
        </SelectTrigger>
        <SelectContent>
          {[
            ["oob", "带外管理", "Out-of-band management"],
            ["management", "管理网络", "Management"],
            ["leaf", "Leaf 接入", "Leaf"],
            ["spine", "Spine 汇聚", "Spine"],
            ["storage", "存储网络", "Storage"],
          ].map(([v, c, e]) => (
            <SelectItem key={v} value={v}>
              {zh ? c : e}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      <ErrorNotice error={save.error} />
      {save.data && (
        <p role="status" className="text-sm">
          {zh
            ? `已保存 ${save.data.succeeded_count} 台，未保存 ${save.data.failed_count} 台`
            : `Saved ${save.data.succeeded_count}; failed ${save.data.failed_count}`}
        </p>
      )}
      {save.data?.items
        .filter((i) => i.status !== "succeeded")
        .map((i) => (
          <p key={i.item_id} className="text-sm text-destructive">
            {
              items.find((x) => x.entity_ref === i.item_id)?.preparation_context
                ?.display_name
            }
            : {i.message}
          </p>
        ))}
      <Button
        disabled={!role || !items.length || save.isPending}
        onClick={() => save.mutate()}
      >
        {save.isPending
          ? zh
            ? "正在保存…"
            : "Saving…"
          : zh
            ? "批量确认网络用途"
            : "Confirm roles for group"}
      </Button>
    </div>
  );
}
export function PortSpecificationsGroup({
  items,
  templates,
  updated,
  busyChanged,
}: Props & { templates: S["CmdbPortTemplate"][] }) {
  const { i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const [mapping, setMapping] = useState<Record<string, string>>({});
  const [progress, setProgress] = useState(0);
  const [sourceSeries, setSourceSeries] = useState("");
  const [targetSeries, setTargetSeries] = useState("");
  const [offset, setOffset] = useState("0");
  const ports = useQuery({
    queryKey: ["cmdb", "supplement-ports", items.map((i) => i.entity_ref)],
    queryFn: async () => {
      const output: {
        assetId: string;
        assetName: string;
        port: S["CmdbPort"];
      }[] = [];
      for (let start = 0; start < items.length; start += 6)
        await Promise.all(
          items.slice(start, start + 6).map(async (item) => {
            let cursor: string | undefined;
            do {
              const page = unwrap(
                await api.GET("/cmdb/assets/{assetId}/ports", {
                  params: {
                    path: { assetId: item.entity_ref },
                    query: { fact_state: "planned", limit: 200, cursor },
                  },
                }),
              );
              output.push(
                ...page.items
                  .filter(
                    (p) =>
                      p.port_kind === "unknown" ||
                      p.supported_speed_bps.length === 0,
                  )
                  .map((port) => ({
                    assetId: item.entity_ref,
                    assetName: item.preparation_context?.display_name || "",
                    port,
                  })),
              );
              cursor = page.next_cursor || undefined;
            } while (cursor);
          }),
        );
      return output;
    },
  });
  const groups = new Map<string, NonNullable<typeof ports.data>>();
  for (const row of ports.data || [])
    groups.set(row.port.name, [...(groups.get(row.port.name) || []), row]);
  const numbered = (name: string) => {
    const match = name.match(/^(.*?)(\d+)([^\d]*)$/);
    return match
      ? {
          series: `${match[1]}#{${match[3]}}`,
          label: `${match[1]}…${match[3]}`,
          number: Number(match[2]),
        }
      : null;
  };
  const sourceOptions = [
    ...new Map(
      [...groups.keys()].flatMap((name) => {
        const n = numbered(name);
        return n ? [[n.series, n.label] as const] : [];
      }),
    ),
  ];
  const targetOptions = [
    ...new Map(
      templates
        .filter((t) => !t.component_template_ref)
        .flatMap((t) => {
          const n = numbered(t.name);
          return n ? [[n.series, n.label] as const] : [];
        }),
    ),
  ];
  const rulePairs = [...groups.keys()].flatMap((name) => {
    const source = numbered(name);
    if (
      !source ||
      source.series !== sourceSeries ||
      !offset.trim() ||
      !Number.isInteger(Number(offset))
    )
      return [];
    const matches = templates.filter((t) => {
      const target = numbered(t.name);
      return (
        !t.component_template_ref &&
        target?.series === targetSeries &&
        target.number === source.number - Number(offset)
      );
    });
    return matches.length === 1
      ? [[name, matches[0].template_path] as const]
      : [];
  });
  const templateFor = (name: string) => {
    const choice = mapping[name];
    if (choice === "skip") return undefined;
    if (choice) return templates.find((t) => t.template_path === choice);
    const matches = templates.filter(
      (t) => t.name === name && !t.component_template_ref,
    );
    return matches.length === 1 ? matches[0] : undefined;
  };
  const changes = (ports.data || []).flatMap((row) => {
    const t = templateFor(row.port.name);
    if (!t) return [];
    const kind =
      row.port.port_kind === "unknown" ? t.port_kind : row.port.port_kind;
    const speeds = row.port.supported_speed_bps.length
      ? row.port.supported_speed_bps
      : t.supported_speed_bps;
    if (
      kind === row.port.port_kind &&
      speeds.length === row.port.supported_speed_bps.length
    )
      return [];
    return [{ ...row, template: t, kind, speeds }];
  });
  const save = useMutation({
    onMutate: () => busyChanged?.(true),
    onSettled: () => busyChanged?.(false),
    mutationFn: async () => {
      setProgress(0);
      let count = 0;
      const errors: string[] = [];
      for (let start = 0; start < items.length; start += 6)
        await Promise.all(
          items.slice(start, start + 6).map(async (item) => {
            const rows = changes.filter((c) => c.assetId === item.entity_ref);
            if (!rows.length) return;
            try {
              let asset = unwrap(
                await api.GET("/cmdb/assets/{assetId}", {
                  params: { path: { assetId: item.entity_ref } },
                }),
              ).data;
              const livePorts: S["CmdbPort"][] = [];
              let cursor: string | undefined;
              do {
                const page = unwrap(
                  await api.GET("/cmdb/assets/{assetId}/ports", {
                    params: {
                      path: { assetId: item.entity_ref },
                      query: { fact_state: "planned", limit: 200, cursor },
                    },
                  }),
                );
                livePorts.push(...page.items);
                cursor = page.next_cursor || undefined;
              } while (cursor);
              for (const row of rows) {
                const current = livePorts.find(
                  (p) => p.port_id === row.port.port_id,
                );
                if (!current) continue;
                const kind =
                  current.port_kind === "unknown"
                    ? row.kind
                    : current.port_kind;
                const speeds = current.supported_speed_bps.length
                  ? current.supported_speed_bps
                  : row.speeds;
                if (
                  kind === current.port_kind &&
                  speeds.length === current.supported_speed_bps.length
                )
                  continue;
                unwrap(
                  await api.PUT("/cmdb/assets/{assetId}/ports/{endpointId}", {
                    params: {
                      path: {
                        assetId: item.entity_ref,
                        endpointId: current.port_id,
                      },
                      header: {
                        ...csrfHeaders(),
                        "Idempotency-Key": crypto.randomUUID(),
                        "If-Match": String(asset.revision),
                      },
                    },
                    body: {
                      name: current.name,
                      component_id: current.component_id,
                      fact_state: "planned",
                      valid_from: new Date().toISOString(),
                      evidence_ref: `cmdb:model_revision:${item.preparation_context?.model_revision_id}`,
                      ib_port_guid: current.ib_port_guid ?? null,
                      port_kind: kind,
                      supported_speed_bps: speeds,
                    },
                  }),
                );
                count++;
                setProgress(count);
                asset = { ...asset, revision: asset.revision + 1 };
              }
            } catch (error) {
              errors.push(
                `${item.preparation_context?.display_name}: ${error instanceof Error ? error.message : String(error)}`,
              );
            }
          }),
        );
      return { count, errors };
    },
    onSuccess: () => {
      updated();
      void ports.refetch();
    },
  });
  return (
    <div className="space-y-4">
      <div className="rounded-lg border bg-muted/20 p-4 text-sm leading-6">
        {zh
          ? "端口名称来自端接资料，能力范围来自已绑定的型号配置。相同名称自动对应；名称不同的，只需为一组端口选择一次对应模板。仅补齐未知的规划规格，不更改端接关系或已知速率，也不把支持速率当成实际运行速率。"
          : "Source port names and bound model capabilities are shown together. Exact names match automatically; choose a template once per unmatched name. Only missing planned specifications are filled; links and known speeds remain unchanged."}
      </div>
      {sourceOptions.length > 0 && targetOptions.length > 0 && (
        <div className="space-y-3 rounded-lg border p-4">
          <h4 className="text-sm font-medium">
            {zh ? "按端口编号批量对应" : "Map numbered ports as a group"}
          </h4>
          <p className="text-xs text-muted-foreground">
            {zh
              ? "选择资料命名与型号命名的对应规则，下表会展示结果，确认后再保存。例如 swp49 对应 QSFP28 cage 1 时，编号差为 48。"
              : "Choose a naming correspondence, inspect the preview below, then save. For swp49 → QSFP28 cage 1, the number offset is 48."}
          </p>
          <div className="grid gap-3 sm:grid-cols-3">
            <Select
              value={sourceSeries}
              onValueChange={setSourceSeries}
              disabled={save.isPending}
            >
              <SelectTrigger
                aria-label={zh ? "资料端口命名" : "Source port naming"}
              >
                <SelectValue
                  placeholder={zh ? "资料端口命名" : "Source port naming"}
                />
              </SelectTrigger>
              <SelectContent>
                {sourceOptions.map(([v, label]) => (
                  <SelectItem key={v} value={v}>
                    {label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <Select
              value={targetSeries}
              onValueChange={setTargetSeries}
              disabled={save.isPending}
            >
              <SelectTrigger
                aria-label={zh ? "型号端口命名" : "Model port naming"}
              >
                <SelectValue
                  placeholder={zh ? "型号端口命名" : "Model port naming"}
                />
              </SelectTrigger>
              <SelectContent>
                {targetOptions.map(([v, label]) => (
                  <SelectItem key={v} value={v}>
                    {label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <label className="flex items-center gap-2 text-xs">
              {zh ? "资料编号减型号编号" : "Source − model number"}
              <Input
                type="number"
                value={offset}
                onChange={(e) => setOffset(e.target.value)}
                disabled={save.isPending}
              />
            </label>
          </div>
          <Button
            variant="secondary"
            disabled={!rulePairs.length || save.isPending}
            onClick={() =>
              setMapping((old) => ({
                ...old,
                ...Object.fromEntries(rulePairs),
              }))
            }
          >
            {zh
              ? `预览 ${rulePairs.length} 种端口对应`
              : `Preview ${rulePairs.length} port mappings`}
          </Button>
        </div>
      )}
      <ErrorNotice error={ports.error || save.error} />
      {ports.isLoading ? (
        <p className="text-sm">
          {zh ? "正在整理已登记端口…" : "Loading registered ports…"}
        </p>
      ) : (
        <div className="max-h-[50vh] overflow-auto rounded-lg border">
          <table className="w-full text-sm">
            <thead className="sticky top-0 bg-muted">
              <tr>
                <th className="p-3 text-left">
                  {zh ? "资料中的端口" : "Source port"}
                </th>
                <th className="p-3 text-left">
                  {zh
                    ? "型号预期结构 → 补齐能力"
                    : "Model structure → capabilities"}
                </th>
              </tr>
            </thead>
            <tbody>
              {[...groups]
                .sort(([a], [b]) =>
                  a.localeCompare(b, undefined, { numeric: true }),
                )
                .map(([name, rows]) => {
                  const t = templateFor(name);
                  return (
                    <tr key={name} className="border-t">
                      <td className="p-3 align-top font-medium">
                        {name}
                        <p className="mt-1 text-xs font-normal text-muted-foreground">
                          {new Set(rows.map((r) => r.assetId)).size}{" "}
                          {zh ? "台设备" : "devices"}
                        </p>
                      </td>
                      <td className="p-3">
                        <Select
                          value={mapping[name] || t?.template_path || "skip"}
                          onValueChange={(v) =>
                            setMapping((old) => ({ ...old, [name]: v }))
                          }
                          disabled={save.isPending}
                        >
                          <SelectTrigger>
                            <SelectValue />
                          </SelectTrigger>
                          <SelectContent>
                            <SelectItem value="skip">
                              {zh ? "暂不补齐 · 保留未知" : "Leave unknown"}
                            </SelectItem>
                            {templates
                              .filter((t) => !t.component_template_ref)
                              .map((t) => (
                                <SelectItem
                                  key={t.template_path}
                                  value={t.template_path}
                                >
                                  {t.name}
                                </SelectItem>
                              ))}
                          </SelectContent>
                        </Select>
                        {t && (
                          <p className="mt-1 text-xs text-muted-foreground">
                            {t.port_kind} ·{" "}
                            {t.supported_speed_bps
                              .map((n) => `${n / 1e9}G`)
                              .join(" / ") ||
                              (zh ? "模板未声明速率" : "Speed unspecified")}
                          </p>
                        )}
                      </td>
                    </tr>
                  );
                })}
            </tbody>
          </table>
        </div>
      )}
      {save.data && (
        <div role="status" className="text-sm">
          {zh
            ? `已补齐 ${save.data.count} 个端口`
            : `Updated ${save.data.count} ports`}
          {save.data.errors.map((e) => (
            <p key={e} className="text-destructive">
              {e}
            </p>
          ))}
        </div>
      )}
      <Button
        disabled={!changes.length || save.isPending}
        onClick={() => save.mutate()}
      >
        {save.isPending
          ? zh
            ? `正在保存 · ${progress}/${changes.length}`
            : `Saving ${progress}/${changes.length}`
          : zh
            ? `为 ${changes.length} 个端口补齐规划规格`
            : `Fill ${changes.length} planned port specifications`}
      </Button>
    </div>
  );
}
