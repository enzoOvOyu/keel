import { useState } from "react";
import { useQuery, useMutation, useInfiniteQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Upload, GitCompareArrows, Loader2 } from "lucide-react";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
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
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";

import { ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";

type S = components["schemas"];
export function PlanTools({
  workspace,
  plan,
  queryKey,
  devices,
  edit,
  reload,
}: {
  workspace: S["FabricWorkspace"];
  plan: S["FabricPlan"];
  queryKey: unknown[];
  devices: S["CmdbAsset"][];
  edit: (p: Partial<S["FabricPlan"]>) => void;
  reload: () => void;
}) {
  const { i18n } = useTranslation();
  const en = i18n.language.startsWith("en");
  const w = (a: string, b: string) => (en ? b : a);
  const context = useEngineering();
  const can = context.data?.permissions.includes("fabric.blueprint.write");
  const deviceName = (id: string) =>
    devices.find((d) => d.ci_id === id)?.display_name || id;
  const [open, setOpen] = useState(false);
  const [file, setFile] = useState<File | null>(null);
  const [source, setSource] = useState<S["FabricImport"] | null>(null);
  const [mapping, setMapping] = useState<Record<string, string>>({});
  const [compare, setCompare] = useState(false);
  const [from, setFrom] = useState(Math.max(0, plan.revision - 1));
  const upload = useMutation({
    mutationFn: () => {
      const form = new FormData();
      form.set("file", file!);
      return api
        .POST("/fabric/plan/imports", {
          params: { header: csrfHeaders() },
          body: form as never,
          bodySerializer: (body) => body as unknown as FormData,
        })
        .then(unwrap);
    },
    onSuccess: (value) => {
      setSource(value);
      const defaults: Record<string, string> = {};
      for (const h of value.headers) {
        const name = h.toLowerCase().trim();
        const fields: Record<string, string> = {
          asset_id: "asset_id_column",
          plane: "plane_column",
          purpose: "purpose_column",
          technology: "technology_column",
          role: "role_column",
          tier: "tier_column",
          group: "group_column",
          port_id: "port_id_column",
          port_purpose: "port_purpose_column",
        };
        if (fields[name]) defaults[fields[name]] = h;
      }
      setMapping(defaults);
    },
  });
  const apply = useMutation({
    mutationFn: () =>
      api
        .POST("/fabric/plan/imports/{import_id}/apply", {
          params: {
            path: { import_id: source!.import_id },
            header: csrfHeaders(),
          },
          body: {
            expected_plan_revision: plan.revision,
            asset_id_column: mapping.asset_id_column,
            plane_column: mapping.plane_column,
            purpose_column: mapping.purpose_column,
            technology_column: mapping.technology_column,
            role_column: mapping.role_column,
            tier_column: mapping.tier_column || null,
            group_column: mapping.group_column || null,
            port_id_column: mapping.port_id_column || null,
            port_purpose_column: mapping.port_purpose_column || null,
          },
        })
        .then(unwrap),
    onSuccess: reload,
  });
  const diff = useQuery({
    queryKey: [...queryKey, "plan-diff", from, plan.revision],
    enabled: compare && plan.revision > 0,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/plan/diff", {
          signal,
          params: {
            query: { from_revision: from, to_revision: plan.revision },
          },
        })
        .then(unwrap),
    retry: false,
  });
  const [groupName, setGroupName] = useState("");
  const [plane, setPlane] = useState("");
  const [domain, setDomain] = useState("");
  const [asset, setAsset] = useState("");
  const [port, setPort] = useState("");
  const [purpose, setPurpose] =
    useState<S["FabricPortIntent"]["purpose"]>("switch_uplink");
  const ports = useInfiniteQuery({
    queryKey: [...queryKey, workspace.revision, "intent-ports", asset],
    initialPageParam: undefined as string | undefined,
    enabled: !!asset,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/cmdb/projects/{projectId}/fabric-input", {
          signal,
          params: {
            path: { projectId: workspace.project_id },
            query: {
              section: "ports",
              asset_id: asset,
              cmdb_revision_id: workspace.cmdb_revision_id,
              kickoff_release_id: workspace.kickoff_release_id,
              ip_plan_revision_id: workspace.ip_plan_revision_id || undefined,
              deployment_id: workspace.deployment_id || undefined,
              limit: 100,
              cursor: pageParam,
            },
          },
        })
        .then(unwrap),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    retry: false,
  });
  const options =
    ports.data?.pages.flatMap((p) => (p.section === "ports" ? p.items : [])) ||
    [];
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex gap-2">
          {can && (
            <Button variant="outline" onClick={() => setOpen(true)}>
              <Upload className="size-4" />
              {w("导入网络意图", "Import network intent")}
            </Button>
          )}
          <Button
            variant="outline"
            disabled={!plan.revision}
            onClick={() => setCompare(!compare)}
          >
            <GitCompareArrows className="size-4" />
            {w("版本差异", "Revision diff")}
          </Button>
        </div>
        <span className="text-xs text-muted-foreground">
          Plan r{plan.revision}
        </span>
      </div>
      {compare && (
        <div className="rounded-lg border bg-card p-4">
          <div className="mb-3 flex items-center gap-3 text-sm">
            <Label htmlFor="fabric-from">
              {w("比较版本", "From revision")}
            </Label>
            <Input
              id="fabric-from"
              className="w-24"
              type="number"
              min={0}
              max={plan.revision}
              value={from}
              onChange={(e) => setFrom(Number(e.target.value))}
            />
            <span>→ r{plan.revision}</span>
          </div>
          <ErrorNotice error={diff.error} />
          {diff.data?.changes.map((v, i) => (
            <div
              key={`${v.object_type}:${v.object_id}:${i}`}
              className="grid grid-cols-[6rem_1fr] gap-4 border-t py-2 text-xs"
            >
              <strong>{v.object_type}</strong>
              <div className="overflow-x-auto">
                <code>{v.object_id}</code>
                <pre className="mt-1 whitespace-pre-wrap text-muted-foreground">
                  {JSON.stringify(v.before)} → {JSON.stringify(v.after)}
                </pre>
              </div>
            </div>
          ))}
          {diff.data?.changes.length === 0 && (
            <p className="text-sm text-muted-foreground">
              {w("无意图变更", "No intent changes")}
            </p>
          )}
        </div>
      )}
      {can && (
        <details className="rounded-lg border bg-card p-4">
          <summary className="cursor-pointer text-sm font-medium">
            {w("设备分组与端口意图", "Device groups & port intent")}
          </summary>
          <div className="mt-4 space-y-4">
            <div className="grid gap-3 sm:grid-cols-4">
              <Select value={plane || undefined} onValueChange={setPlane}>
                <SelectTrigger aria-label={w("网络平面", "Plane")}>
                  <SelectValue placeholder={w("网络平面", "Plane")} />
                </SelectTrigger>
                <SelectContent>
                  {plan.planes.map((p) => (
                    <SelectItem key={p.plane_id} value={p.plane_id}>
                      {p.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <Input
                aria-label={w("组名称", "Group name")}
                placeholder={w("组名称", "Group name")}
                value={groupName}
                onChange={(e) => setGroupName(e.target.value)}
              />
              <Input
                aria-label={w("故障域（可选）", "Failure domain (optional)")}
                placeholder={w("故障域（可选）", "Failure domain (optional)")}
                value={domain}
                onChange={(e) => setDomain(e.target.value)}
              />
              <Button
                variant="outline"
                disabled={!plane || !groupName.trim()}
                onClick={() => {
                  edit({
                    groups: [
                      ...(plan.groups || []),
                      {
                        group_id: crypto.randomUUID(),
                        plane_id: plane,
                        name: groupName.trim(),
                        failure_domain: domain || null,
                      },
                    ],
                  });
                  setGroupName("");
                }}
              >
                {w("添加分组", "Add group")}
              </Button>
            </div>
            {plan.groups?.map((g) => (
              <div
                key={g.group_id}
                className="flex items-center justify-between border-t py-2 text-sm"
              >
                <span>
                  {g.name} ·{" "}
                  {plan.planes.find((p) => p.plane_id === g.plane_id)?.name}
                  {g.failure_domain && ` · ${g.failure_domain}`}
                </span>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() =>
                    edit({
                      groups: plan.groups?.filter(
                        (x) => x.group_id !== g.group_id,
                      ),
                      devices: plan.devices.map((d) =>
                        d.group_id === g.group_id
                          ? { ...d, group_id: null }
                          : d,
                      ),
                    })
                  }
                >
                  {w("移除", "Remove")}
                </Button>
              </div>
            ))}
            {plan.devices.map((d) => (
              <div
                key={d.asset_id + ":" + d.plane_id}
                className="flex items-center justify-between gap-3 text-xs"
              >
                <span className="min-w-0 truncate">
                  {deviceName(d.asset_id)} · {d.role}
                </span>
                <Select
                  value={d.group_id || "none"}
                  onValueChange={(id) =>
                    edit({
                      devices: plan.devices.map((x) =>
                        x.asset_id === d.asset_id && x.plane_id === d.plane_id
                          ? { ...x, group_id: id === "none" ? null : id }
                          : x,
                      ),
                    })
                  }
                >
                  <SelectTrigger
                    className="w-48"
                    aria-label={w("设备分组", "Device group")}
                  >
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="none">
                      {w("未分组", "No group")}
                    </SelectItem>
                    {plan.groups
                      ?.filter((g) => g.plane_id === d.plane_id)
                      .map((g) => (
                        <SelectItem key={g.group_id} value={g.group_id}>
                          {g.name}
                        </SelectItem>
                      ))}
                  </SelectContent>
                </Select>
              </div>
            ))}
            <div className="grid gap-3 border-t pt-4 sm:grid-cols-4">
              <Select
                value={asset || undefined}
                onValueChange={(v) => {
                  setAsset(v);
                  setPort("");
                }}
              >
                <SelectTrigger
                  aria-label={w("原设备 CI", "Original device CI")}
                >
                  <SelectValue
                    placeholder={w("选择意图设备", "Select intent device")}
                  />
                </SelectTrigger>
                <SelectContent>
                  {[...new Set(plan.devices.map((d) => d.asset_id))].map(
                    (id) => (
                      <SelectItem key={id} value={id}>
                        {deviceName(id)}
                      </SelectItem>
                    ),
                  )}
                </SelectContent>
              </Select>
              <Select value={port || undefined} onValueChange={setPort}>
                <SelectTrigger aria-label={w("登记端口", "Registered port")}>
                  <SelectValue
                    placeholder={w("固定版本端口", "Captured port")}
                  />
                </SelectTrigger>
                <SelectContent>
                  {options.map((p) => (
                    <SelectItem key={p.ci_id} value={p.ci_id}>
                      {p.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <Select
                value={purpose}
                onValueChange={(v) => setPurpose(v as typeof purpose)}
              >
                <SelectTrigger aria-label={w("端口用途", "Port purpose")}>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {[
                    "server_downlink",
                    "switch_uplink",
                    "management",
                    "storage",
                    "interconnect",
                    "other",
                  ].map((v) => (
                    <SelectItem key={v} value={v}>
                      {v}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
              <Button
                variant="outline"
                disabled={!plane || !asset || !port}
                onClick={() => {
                  edit({
                    port_intents: [
                      ...(plan.port_intents || []).filter(
                        (p) => p.port_id !== port,
                      ),
                      {
                        port_id: port,
                        asset_id: asset,
                        plane_id: plane,
                        purpose,
                        description: null,
                      },
                    ],
                  });
                  setPort("");
                }}
              >
                {w("设定端口意图", "Set port intent")}
              </Button>
            </div>
            <ErrorNotice error={ports.error} />
            {ports.hasNextPage && (
              <Button
                variant="ghost"
                size="sm"
                onClick={() => ports.fetchNextPage()}
                disabled={ports.isFetchingNextPage}
              >
                {w("加载更多端口", "Load more ports")}
              </Button>
            )}
            {plan.port_intents?.map((p) => (
              <div
                key={p.port_id}
                className="flex items-center justify-between text-xs"
              >
                <code>
                  {p.port_id} · {p.purpose}
                </code>
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() =>
                    edit({
                      port_intents: plan.port_intents?.filter(
                        (x) => x.port_id !== p.port_id,
                      ),
                    })
                  }
                >
                  {w("移除", "Remove")}
                </Button>
              </div>
            ))}
          </div>
        </details>
      )}
      <Sheet open={open} onOpenChange={setOpen}>
        <SheetContent className="overflow-y-auto sm:max-w-2xl">
          <SheetHeader>
            <SheetTitle>{w("导入网络规划", "Import network plan")}</SheetTitle>
            <SheetDescription>
              {w(
                "仅更新 Fabric 意图，以稳定 CI / Port ID 关联已有工程对象。",
                "Updates Fabric intent only, using original stable CI / Port IDs.",
              )}
            </SheetDescription>
          </SheetHeader>
          <div className="space-y-5 px-6 pb-6">
            <Input
              aria-label={w("选择 XLSX / CSV", "Choose XLSX / CSV")}
              type="file"
              accept=".xlsx,.csv"
              onChange={(e) => {
                setFile(e.target.files?.[0] || null);
                setSource(null);
              }}
            />
            <Button
              disabled={!file || upload.isPending}
              onClick={() => upload.mutate()}
            >
              {upload.isPending ? (
                <Loader2 className="size-4 animate-spin" />
              ) : (
                <Upload className="size-4" />
              )}
              {w("读取规划表", "Read plan file")}
            </Button>
            <ErrorNotice error={upload.error} />
            {source && (
              <>
                <p className="text-sm">
                  {source.filename} · {source.row_count} {w("行", "rows")}
                </p>
                <div className="grid gap-3 sm:grid-cols-2">
                  {[
                    ["asset_id_column", "设备 CI ID", "Device CI ID"],
                    ["plane_column", "平面名称", "Plane name"],
                    ["purpose_column", "平面用途", "Plane purpose"],
                    ["technology_column", "技术类型", "Technology"],
                    ["role_column", "设备角色", "Device role"],
                    ["tier_column", "层级（可选）", "Tier (optional)"],
                    ["group_column", "分组（可选）", "Group (optional)"],
                    ["port_id_column", "端口 ID（可选）", "Port ID (optional)"],
                    [
                      "port_purpose_column",
                      "端口用途（可选）",
                      "Port purpose (optional)",
                    ],
                  ].map(([key, zh, english]) => (
                    <div key={key} className="space-y-2">
                      <Label>{w(zh, english)}</Label>
                      <Select
                        value={mapping[key] || "none"}
                        onValueChange={(v) =>
                          setMapping({
                            ...mapping,
                            [key]: v === "none" ? "" : v,
                          })
                        }
                      >
                        <SelectTrigger aria-label={w(zh, english)}>
                          <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                          <SelectItem value="none">—</SelectItem>
                          {source.headers.map((h) => (
                            <SelectItem key={h} value={h}>
                              {h}
                            </SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                    </div>
                  ))}
                </div>
                <Button
                  disabled={
                    apply.isPending ||
                    [
                      "asset_id_column",
                      "plane_column",
                      "purpose_column",
                      "technology_column",
                      "role_column",
                    ].some((k) => !mapping[k])
                  }
                  onClick={() => apply.mutate()}
                >
                  {w("应用网络意图", "Apply network intent")}
                </Button>
              </>
            )}
            <ErrorNotice error={apply.error} />
            {apply.data && (
              <div className="rounded-lg border p-4 text-sm">
                <p>
                  {apply.data.applied_rows} {w("行已应用", "rows applied")} ·{" "}
                  {apply.data.unresolved_rows}{" "}
                  {w("行需处理", "rows need attention")}
                </p>
                {apply.data.issues.map((v, i) => (
                  <p key={i} className="mt-2 text-xs text-muted-foreground">
                    {w("行", "Row")} {v.row} · {v.message}
                  </p>
                ))}
              </div>
            )}
          </div>
        </SheetContent>
      </Sheet>
    </div>
  );
}
