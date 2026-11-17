import { useFabricBackgroundTask } from "./background";
import { toast } from "sonner";
import { useState } from "react";
import { useMutation, useQueryClient, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Download, Upload, Sparkles, Loader2, Check } from "lucide-react";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import { Badge } from "@keel/ui/components/badge";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { ErrorNotice } from "../admin/common";
import { syncAddressPlan } from "./addressing-api";
import { useEngineering } from "../project/context";
type S = components["schemas"];
type W = (z: string, e: string) => string;
export function issueName(field: string, w: W) {
  return (
    {
      management_host: w("连接地址", "Connection address"),
      ssh_username: w("登录用户", "Login user"),
      model_revision_id: w("型号配置", "Model binding"),
      device_role: w("设备角色", "Device role"),
      ports: w("登记端口", "Registered ports"),
      connections: w("端接信息", "Cable endpoints"),
      ip_plan_revision_id: w("IP 规划版本", "IP plan revision"),
    }[field] || field
  );
}
export function stageName(stage: string, w: W) {
  return (
    {
      discovery: w("发现接入前", "Before discovery"),
      configuration: w("相关配置前", "Before applicable configuration"),
      routing: w("路由配置前", "Before routing"),
    }[stage] || stage
  );
}
function issueAction(field: string, w: W) {
  return (
    {
      management_host: w(
        "补充用于 SSH 的管理 IP 或主机名，不代替 IPAM 地址分配。",
        "Provide the SSH management IP or hostname; this does not allocate an IPAM address.",
      ),
      ssh_username: w(
        "补充设备登录用户，密钥继续使用 Flows Secret 引用。",
        "Provide the login user; credentials remain in the existing Flows Secret mechanism.",
      ),
      model_revision_id: w(
        "在型号相关配置前核对 CMDB 型号绑定，不阻断首次发现。",
        "Review the CMDB model binding before model-specific configuration; initial discovery remains available.",
      ),
      device_role: w(
        "核对开局已确认的角色，不凭名称猜测。",
        "Review the role confirmed by Kickoff; do not infer it from device names.",
      ),
      ports: w(
        "核对前置端口资料，或在发现后使用实际登记端口。",
        "Review upstream port records or use registered actual ports after discovery.",
      ),
      connections: w(
        "核对开局端接资料，LLDP 不代替物理线缆记录。",
        "Review upstream cable endpoints; LLDP does not replace physical cable records.",
      ),
      ip_plan_revision_id: w(
        "路由实施前补齐正式 IP 计划及发布引用，不影响发现接入。",
        "Provide the committed IP plan and published input reference before routing; discovery remains available.",
      ),
    }[field] || ""
  );
}
export function PreparationTools({
  workspace,
  selected,
  queryKey,
}: {
  workspace: S["FabricWorkspace"];
  selected: string[];
  queryKey: unknown[];
}) {
  const { i18n } = useTranslation();
  const w: W = (z, e) => (i18n.language.startsWith("en") ? e : z);
  const engineering = useEngineering();
  const can = engineering.data?.permissions.includes("fabric.blueprint.write");
  const cache = useQueryClient();
  const [open, setOpen] = useState(false);
  const [file, setFile] = useState<File | null>(null);
  const [saved, setSaved] = useState(0);
  const download = useMutation({
    mutationFn: async () => {
      const blob = unwrap(
        await api.GET("/fabric/devices/preparation/export", {
          params: {
            query: {
              asset_ids: selected.length ? selected.join(",") : undefined,
            },
          },
          parseAs: "blob",
        }),
      );
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = `fabric-device-preparation-r${workspace.revision}.xlsx`;
      a.click();
      URL.revokeObjectURL(url);
    },
  });
  const preview = useMutation({
    mutationFn: () => {
      const form = new FormData();
      form.set("file", file!);
      return api
        .POST("/fabric/devices/preparation/import", {
          params: { header: csrfHeaders() },
          body: form as never,
          bodySerializer: (b) => b as unknown as FormData,
        })
        .then(unwrap);
    },
  });
  const apply = useMutation({
    mutationFn: async () => {
      const data = preview.data!;
      let completed = saved;
      for (let start = saved; start < data.items.length; start += 200) {
        const result = unwrap(
          await api.PUT("/fabric/devices/preparation", {
            params: { header: csrfHeaders() },
            body: {
              workspace_revision: data.workspace_revision,
              items: data.items.slice(start, start + 200),
            },
          }),
        );
        completed += result.updated;
        setSaved(completed);
      }
      if (data.items.some((v) => v.addressing !== undefined))
        await syncAddressPlan(data.workspace_revision);
    },
    onSettled: () => cache.invalidateQueries({ queryKey }),
  });
  const previewIDs =
    preview.data?.items.slice(0, 10).map((v) => v.asset_id) || [];
  const previewNames = useQuery({
    queryKey: [...queryKey, "address-import-names", previewIDs],
    enabled: previewIDs.length > 0,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/devices", {
          signal,
          params: { query: { asset_ids: previewIDs.join(","), limit: 10 } },
        })
        .then(unwrap),
    retry: false,
  });
  return (
    <>
      <div className="flex gap-2">
        <Button
          size="sm"
          variant="outline"
          disabled={download.isPending}
          onClick={() => download.mutate()}
        >
          {download.isPending ? (
            <Loader2 className="size-4 animate-spin" />
          ) : (
            <Download className="size-4" />
          )}
          {selected.length
            ? w("导出所选", "Export selected")
            : w("导出 Excel", "Export Excel")}
        </Button>
        {can && (
          <Button
            size="sm"
            variant="outline"
            onClick={() => {
              setOpen(true);
              preview.reset();
              apply.reset();
              setFile(null);
              setSaved(0);
            }}
          >
            <Upload className="size-4" />
            {w("导入Excel", "Import Excel")}
          </Button>
        )}
      </div>
      <ErrorNotice error={download.error} />
      <Sheet open={open} onOpenChange={setOpen}>
        <SheetContent className="overflow-y-auto sm:max-w-3xl">
          <SheetHeader>
            <SheetTitle>
              {w("导入设备与地址规划", "Import device & address plans")}
            </SheetTitle>
            <SheetDescription>
              {w(
                "设备清单维护接入参数；接口地址页维护 IP/前缀、VRF 与网关。先预览修改，再保存到规划。",
                "Edit access settings in the device sheet and IP/prefix, VRF and gateway in the interface-address sheet. Preview changes before saving the plan.",
              )}
            </SheetDescription>
          </SheetHeader>
          <div className="space-y-4 px-6 pb-6">
            <Input
              type="file"
              accept=".xlsx,.csv"
              aria-label={w("选择设备补充表", "Choose device edits file")}
              onChange={(e) => {
                setFile(e.target.files?.[0] || null);
                preview.reset();
                apply.reset();
                setSaved(0);
              }}
            />
            <Button
              disabled={!file || preview.isPending || apply.isPending}
              onClick={() => preview.mutate()}
            >
              {preview.isPending && <Loader2 className="size-4 animate-spin" />}
              {w("预览修改", "Preview changes")}
            </Button>
            <ErrorNotice error={preview.error} />
            {preview.data && (
              <div className="space-y-3 rounded-lg border p-4">
                <p className="font-medium">
                  {preview.data.items.length} {w("行可应用", "rows ready")} ·{" "}
                  {preview.data.issues.length}{" "}
                  {w("行需修正", "rows need correction")}
                </p>
                <p className="text-xs text-muted-foreground">
                  {w(
                    "只会保存下面确认的连接参数，不创建新设备或分配 IP。",
                    "Only connection parameters are saved; this does not create devices or allocate IP addresses.",
                  )}
                </p>
                {preview.data.issues.slice(0, 20).map((v, i) => (
                  <p key={i} className="text-sm text-destructive">
                    {w("第", "Row ")}
                    {v.row}
                    {w("行：", ": ")}
                    {v.message}
                  </p>
                ))}
                {preview.data.issues.length > 20 && (
                  <p>
                    {w(
                      "其余错误请修正表格后重新预览。",
                      "Correct the remaining rows and preview again.",
                    )}
                  </p>
                )}
                {preview.data.items.slice(0, 10).map((v) => (
                  <div
                    key={v.asset_id}
                    className="space-y-2 border-t pt-3 text-xs"
                  >
                    <p className="font-medium">
                      {previewNames.data?.items.find(
                        (d) => d.ci_id === v.asset_id,
                      )?.display_name ||
                        w("读取设备名称…", "Loading device name…")}
                    </p>
                    {v.management_host !== undefined && (
                      <p>
                        {w("接入地址：", "Access: ")}
                        {v.management_host || w("清空", "Clear")}
                      </p>
                    )}
                    {v.ssh_username !== undefined && (
                      <p>SSH {v.ssh_username}</p>
                    )}
                    {v.ssh_port !== undefined && (
                      <p>
                        SSH {w("端口：", "port: ")}
                        {v.ssh_port}
                      </p>
                    )}
                    {v.addressing?.map((g) => (
                      <p key={g.interface_name} className="font-mono">
                        {g.interface_name} · {g.addresses.join("; ")}{" "}
                        {g.vrf && `· VRF ${g.vrf}`}{" "}
                        {g.gateway && `· Gateway ${g.gateway}`}
                      </p>
                    ))}
                    {v.addressing?.length === 0 && (
                      <p>
                        {w(
                          "移除已保存的地址目标",
                          "Remove saved address goals",
                        )}
                      </p>
                    )}
                  </div>
                ))}
                {preview.data.items.length > 10 && (
                  <p className="text-xs text-muted-foreground">
                    {w(
                      "以上展示前 10 行；确认后应用全部可用行。",
                      "Showing the first 10 rows; confirmation applies all valid rows.",
                    )}
                  </p>
                )}
                <Button
                  disabled={
                    !preview.data.items.length ||
                    apply.isPending ||
                    apply.isSuccess ||
                    (saved > 0 &&
                      saved < preview.data.items.length &&
                      !!apply.error)
                  }
                  onClick={() => apply.mutate()}
                >
                  {apply.isPending ? (
                    <Loader2 className="size-4 animate-spin" />
                  ) : (
                    <Check className="size-4" />
                  )}
                  {apply.isSuccess
                    ? w("已保存", "Saved")
                    : w("确认保存有效行", "Save valid rows")}
                </Button>
                {(apply.isPending || saved > 0) && (
                  <p role="status" className="text-sm">
                    {w("已保存", "Saved")} {saved} / {preview.data.items.length}
                  </p>
                )}
                <ErrorNotice error={apply.error} />
              </div>
            )}
          </div>
        </SheetContent>
      </Sheet>
    </>
  );
}
export function PreparationForm({
  workspace,
  value,
  queryKey,
  readOnly = false,
}: {
  workspace: S["FabricWorkspace"];
  value: S["FabricDevicePreparation"];
  queryKey: unknown[];
  readOnly?: boolean;
}) {
  const { i18n } = useTranslation();
  const w: W = (z, e) => (i18n.language.startsWith("en") ? e : z);
  const cache = useQueryClient();
  const engineering = useEngineering();
  const can =
    !readOnly &&
    engineering.data?.permissions.includes("fabric.blueprint.write");
  const [host, setHost] = useState(value.management_host || "");
  const [username, setUsername] = useState(value.ssh_username || "");
  const [port, setPort] = useState(value.ssh_port ?? 22);
  const save = useMutation({
    mutationFn: () =>
      api
        .PUT("/fabric/devices/preparation", {
          params: { header: csrfHeaders() },
          body: {
            workspace_revision: workspace.revision,
            items: [
              {
                asset_id: value.asset_id,
                expected_revision: value.revision,
                management_host: host.trim(),
                ssh_username: username.trim(),
                ssh_port: port,
              },
            ],
          },
        })
        .then(unwrap),
    onSuccess: async () => {
      toast.success(w("连接参数已保存", "Connection parameters saved"));
      await cache.invalidateQueries({ queryKey });
    },
  });
  return (
    <section className="space-y-4 border-t pt-4">
      <h3 className="font-semibold">
        {w("核查与补充", "Review & supplement")}
      </h3>
      {value.issues.map((i) => (
        <div key={i.field} className="rounded-lg border p-3">
          <div className="flex items-center justify-between gap-2 text-sm">
            <strong>{issueName(i.field, w)}</strong>
            <Badge variant="outline">{stageName(i.stage, w)}</Badge>
          </div>
          <p className="mt-2 text-xs text-muted-foreground">
            {i18n.language.startsWith("en")
              ? {
                  management_host:
                    "Provide the management IP or resolvable host used for SSH. This is not an IPAM allocation.",
                  ssh_username:
                    "Provide the SSH login user; credentials remain in the existing Flows Secret mechanism.",
                  model_revision_id:
                    "Review the CMDB model binding before model-specific configuration. Discovery remains available.",
                  device_role:
                    "Review the role confirmed by Kickoff. Do not infer it from device names.",
                  ports:
                    "Review upstream port records or collect actual ports before port configuration.",
                  connections:
                    "Review source cable endpoints. LLDP does not replace physical cable records.",
                  ip_plan_revision_id:
                    "Before routing, provide the upstream committed IP plan and published input reference. Discovery remains available.",
                }[i.field]
              : i.action}
          </p>
        </div>
      ))}
      <div className="grid gap-3 sm:grid-cols-2">
        <div className="space-y-2 sm:col-span-2">
          <Label htmlFor="prep-host">
            {w(
              "连接地址（管理 IP / 主机名）",
              "Connection address (management IP / host)",
            )}
          </Label>
          <Input
            id="prep-host"
            disabled={!can}
            value={host}
            onChange={(e) => setHost(e.target.value)}
          />
        </div>
        <div className="space-y-2">
          <Label htmlFor="prep-user">
            {w("SSH 登录用户", "SSH login user")}
          </Label>
          <Input
            id="prep-user"
            disabled={!can}
            value={username}
            onChange={(e) => setUsername(e.target.value)}
          />
        </div>
        <div className="space-y-2">
          <Label htmlFor="prep-port">{w("SSH 端口", "SSH port")}</Label>
          <Input
            id="prep-port"
            disabled={!can}
            type="number"
            min={1}
            max={65535}
            value={port}
            onChange={(e) => setPort(Number(e.target.value))}
          />
        </div>
      </div>
      {can && (
        <Button
          disabled={
            save.isPending ||
            port < 1 ||
            port > 65535 ||
            (host === (value.management_host || "") &&
              username === (value.ssh_username || "") &&
              port === (value.ssh_port ?? 22))
          }
          onClick={() => save.mutate()}
        >
          {save.isPending ? (
            <Loader2 className="size-4 animate-spin" />
          ) : (
            <Check className="size-4" />
          )}
          {w("保存连接参数", "Save connection parameters")}
        </Button>
      )}
      <ErrorNotice error={save.error} />
      {save.isSuccess && (
        <p role="status" className="text-sm text-success">
          {w(
            "已保存，后续发现与配置准备自动使用。",
            "Saved for subsequent discovery and configuration preparation.",
          )}
        </p>
      )}
    </section>
  );
}
export function PreparationReviewButton({
  workspace,
  queryKey,
}: {
  workspace: S["FabricWorkspace"];
  queryKey: unknown[];
}) {
  const { i18n } = useTranslation();
  const w: W = (z, e) => (i18n.language.startsWith("en") ? e : z);
  const engineering = useEngineering();
  const can = engineering.data?.permissions.includes("fabric.blueprint.write");
  const [open, setOpen] = useState(false);
  const background = useFabricBackgroundTask(
    "device_review",
    workspace,
    queryKey,
  );
  const run = {
    isPending: background.running,
    isSuccess: background.task?.state === "succeeded",
    error: background.error,
    mutate: () =>
      background.start({
        preparation: {
          mode: "preparation",
          asset_ids: [],
          execution_id: null,
          expected_workspace_revision: workspace.revision,
          prompt: i18n.language.startsWith("en") ? "English" : "中文",
        },
      }),
  };
  const review = background.task?.preparation_result?.preparation_review;
  return (
    <>
      <Button variant="outline" disabled={!can} onClick={() => setOpen(true)}>
        {run.isPending ? (
          <Loader2 className="size-4 animate-spin" />
        ) : (
          <Sparkles className="size-4" />
        )}
        {w("工程建议", "Engineering review")}
      </Button>
      <Sheet open={open} onOpenChange={setOpen}>
        <SheetContent className="overflow-y-auto sm:max-w-2xl">
          <SheetHeader>
            <SheetTitle>
              {w("实施前信息核查", "Implementation input review")}
            </SheetTitle>
            <SheetDescription>
              {w(
                "自动核查当前项目全部网络设备，使用当前已接受的工程版本。建议不修改数据，也不执行设备任务。",
                "Automatically reviews all network devices in this project at the accepted input version. Advice does not modify data or execute device tasks.",
              )}
            </SheetDescription>
          </SheetHeader>
          <div className="space-y-4 px-6 pb-6">
            <div className="flex flex-wrap gap-2 text-xs text-muted-foreground">
              <span>
                {w("输入版本", "Input")} r{workspace.revision}
              </span>
              <span>
                {w("工程快照", "CMDB snapshot")}{" "}
                {workspace.cmdb_revision_id.slice(0, 8)}
              </span>
            </div>
            <div className="space-y-3 rounded-xl border bg-muted/20 p-4">
              <div className="flex items-center justify-between gap-3 text-sm">
                <span className="text-muted-foreground">
                  {w("核查范围", "Review scope")}
                </span>
                <strong>
                  {w(
                    "当前项目全部网络设备",
                    "All network devices in this project",
                  )}
                </strong>
              </div>
              <p className="text-xs text-muted-foreground">
                {w(
                  "设备、型号、角色、端口端接覆盖和已补充参数将由系统自动带入，无需重复填写。",
                  "Devices, models, roles, port/connection coverage and saved parameters are included automatically.",
                )}
              </p>
              <Button
                disabled={run.isPending || !can}
                onClick={() => run.mutate()}
              >
                {run.isPending ? (
                  <Loader2 className="size-4 animate-spin" />
                ) : (
                  <Sparkles className="size-4" />
                )}
                {run.isPending
                  ? w("核查中", "Reviewing")
                  : run.isSuccess
                    ? w("重新核查", "Review again")
                    : w("确认核查", "Confirm review")}
              </Button>
            </div>
            {run.isPending && (
              <div
                role="status"
                className="flex items-center gap-3 rounded-lg border p-5 text-sm"
              >
                <Loader2 className="size-4 animate-spin" />
                {w(
                  "正在汇总已确认信息并核查遗漏…",
                  "Reviewing confirmed inputs and missing prerequisites…",
                )}
              </div>
            )}
            <ErrorNotice error={run.error} />
            {background.task?.state === "failed" && (
              <p role="alert" className="text-sm text-destructive">
                {background.task.message}
              </p>
            )}
            {review && (
              <>
                <p className="text-sm font-medium">{review.summary}</p>
                <p className="text-xs text-muted-foreground">
                  {review.device_count}{" "}
                  {w(
                    "台网络设备 · 相同问题已合并",
                    "network devices · repeated issues grouped",
                  )}
                </p>
                {review.groups.map((g) => {
                  const advice = review.advice.find(
                    (a) => a.group_ref === g.group_ref,
                  );
                  return (
                    <section
                      key={g.group_ref}
                      className="rounded-xl border p-4"
                    >
                      <div className="flex items-center justify-between gap-2">
                        <h3 className="text-sm font-semibold">
                          {issueName(g.field, w)} · {g.count}{" "}
                          {w("台", "devices")}
                        </h3>
                        <Badge variant="outline">{stageName(g.stage, w)}</Badge>
                      </div>
                      <p className="mt-3 text-sm">
                        {advice?.finding ||
                          (i18n.language.startsWith("en")
                            ? `${issueName(g.field, w)}: not supplied in this input`
                            : g.message)}
                      </p>
                      <p className="mt-2 text-sm text-muted-foreground">
                        {advice?.recommendation || issueAction(g.field, w)}
                      </p>
                    </section>
                  );
                })}
                {review.advice
                  .filter((a) => a.group_ref === "project_context")
                  .map((a) => (
                    <section
                      key={a.group_ref}
                      className="rounded-xl border p-4"
                    >
                      <h3 className="text-sm font-semibold">
                        {w("建议核实", "Suggested verification")}
                      </h3>
                      <p className="mt-2 text-sm">{a.finding}</p>
                      <p className="mt-2 text-sm text-muted-foreground">
                        {a.recommendation}
                      </p>
                    </section>
                  ))}
                {review.groups.length === 0 && review.advice.length === 0 && (
                  <p className="rounded-lg border p-4 text-sm">
                    {w(
                      "本次核查未发现新增缺项。",
                      "No additional missing inputs found.",
                    )}
                  </p>
                )}
                {!review.knowledge_available && (
                  <p className="text-xs text-muted-foreground">
                    {w(
                      "本次未检索到适用的已审核知识片段，未生成厂商特定配置值。",
                      "No applicable approved knowledge excerpt was retrieved; vendor-specific settings were not generated.",
                    )}
                  </p>
                )}
              </>
            )}
          </div>
        </SheetContent>
      </Sheet>
    </>
  );
}

export function usePreparationParameters(
  workspace: S["FabricWorkspace"],
  ids: string[],
  queryKey: unknown[],
) {
  return useQuery({
    queryKey: [...queryKey, "preparation-parameters", workspace.revision, ids],
    enabled: ids.length > 0,
    queryFn: async ({ signal }) => {
      const records: (S["FabricDevicePreparation"] & {
        display_name?: string;
      })[] = [];
      for (let start = 0; start < ids.length; start += 200) {
        const page = unwrap(
          await api.GET("/fabric/devices", {
            signal,
            params: {
              query: {
                asset_ids: ids.slice(start, start + 200).join(","),
                limit: 200,
              },
            },
          }),
        );
        const names = new Map(page.items.map((a) => [a.ci_id, a.display_name]));
        records.push(
          ...(page.preparation || []).map((v) => ({
            ...v,
            display_name: names.get(v.asset_id),
          })),
        );
      }
      return Object.fromEntries(records.map((v) => [v.asset_id, v]));
    },
    retry: false,
  });
}
