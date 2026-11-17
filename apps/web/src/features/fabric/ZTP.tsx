import { useState } from "react";
import {
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  FileCode2,
  Plus,
  Copy,
  Download,
  ChevronRight,
  ArrowLeft,
  Loader2,
} from "lucide-react";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { useSearchParams } from "@/routing";
import { useEngineering } from "../project/context";
import { ErrorNotice, DateValue } from "../admin/common";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import { Badge } from "@keel/ui/components/badge";
import { Textarea } from "@keel/ui/components/textarea";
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
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@keel/ui/components/table";
import { KeaEnvironment } from "./KeaEnvironment";
type S = components["schemas"];
export function ZTP({
  workspace,
  selected,
  devices,
  queryKey,
}: {
  workspace: S["FabricWorkspace"];
  selected: string[];
  devices: S["CmdbAsset"][];
  queryKey: unknown[];
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("en") ? en : zh;
  const context = useEngineering();
  const configure = context.data?.permissions.includes("fabric.configure");
  const deploy = context.data?.permissions.includes("fabric.deploy");
  const cache = useQueryClient();
  const [params, setParams] = useSearchParams();
  const batchId = params.get("ztp_batch");
  const [open, setOpen] = useState(false);
  const [profileId, setProfileId] = useState("builtin");
  const [bootMode, setBootMode] = useState<"cumulus" | "onie">("cumulus");
  const [focusTarget, setFocusTarget] = useState<string>();
  const [path, setPath] = useState("/");
  const [file, setFile] = useState("");
  const [rev, setRev] = useState("");
  const [name, setName] = useState("");
  const [note, setNote] = useState("");
  const [base, setBase] = useState(() => window.location.origin);
  const [macs, setMacs] = useState<
    Record<string, { mac: string; serial: string; address?: string }>
  >({});
  const profiles = useInfiniteQuery({
    queryKey: [...queryKey, "ztp-profiles"],
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/fabric/ztp/profiles", {
          signal,
          params: { query: { limit: 50, cursor: pageParam } },
        })
        .then(unwrap),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    retry: false,
  });
  const batches = useInfiniteQuery({
    queryKey: [...queryKey, "ztp-batches"],
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/fabric/ztp/batches", {
          signal,
          params: { query: { limit: 25, cursor: pageParam } },
        })
        .then(unwrap),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    retry: false,
  });
  const detail = useQuery({
    queryKey: [...queryKey, "ztp-batch", batchId],
    enabled: !!batchId,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/ztp/batches/{batch_id}", {
          signal,
          params: { path: { batch_id: batchId! } },
        })
        .then(unwrap),
    retry: false,
    refetchInterval: (q) =>
      q.state.data?.targets.some(
        (t) =>
          !["reconciled", "failed", "identity_conflict"].includes(t.status),
      )
        ? 4000
        : false,
  });
  const files = useInfiniteQuery({
    queryKey: [...queryKey, "ztp-files", path],
    enabled: open && !!configure,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/flows/workbench/namespace-files", {
          signal,
          params: {
            header: { "X-Project-ID": workspace.project_id },
            query: {
              path,
              limit: 50,
              cursor: pageParam,
            },
          },
        })
        .then(unwrap),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    retry: false,
  });
  const revisions = useInfiniteQuery({
    queryKey: [...queryKey, "ztp-file-revisions", file],
    enabled: !!file && open,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/flows/workbench/namespace-files/revisions", {
          signal,
          params: {
            header: { "X-Project-ID": workspace.project_id },
            query: {
              path: file,
              limit: 50,
              cursor: pageParam,
            },
          },
        })
        .then(unwrap),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    retry: false,
  });
  const invalidate = () => cache.invalidateQueries({ queryKey });
  const save = useMutation({
    mutationFn: async () => {
      const response = await api.GET(
        "/flows/workbench/namespace-files/content",
        {
          params: {
            header: { "X-Project-ID": workspace.project_id },
            query: {
              path: file,
              revision: Number(rev),
            },
          },
          parseAs: "blob",
        },
      );
      unwrap(response);
      const ref = response.response.headers.get("X-File-Ref");
      if (!ref)
        throw Error(w("文件版本引用缺失", "Missing fixed file reference"));
      return api
        .POST("/fabric/ztp/profiles", {
          params: { header: csrfHeaders() },
          body: {
            name,
            file_ref: ref,
            change_note: note,
            expected_revision: 0,
          },
        })
        .then(unwrap);
    },
    onSuccess: (p) => {
      setProfileId(p.profile_id);
      setOpen(false);
      void invalidate();
    },
  });
  const create = useMutation({
    mutationFn: () => {
      const p = profiles.data?.pages
        .flatMap((p) => p.items)
        .find((p) => p.profile_id === profileId);
      if (!p && profileId !== "builtin")
        throw Error(w("请选择脚本配置", "Select a profile"));
      return api
        .POST("/fabric/ztp/batches", {
          params: {
            header: {
              ...csrfHeaders(),
              "Idempotency-Key": crypto.randomUUID(),
            },
          },
          body: {
            profile_id: p?.profile_id,
            profile_revision: p?.revision,
            boot_mode: bootMode,
            workspace_revision: workspace.revision,
            bootstrap_base_url: base,
            expires_in_minutes: 120,
            targets: selected.map((id) => ({
              asset_id: id,
              management_mac: macs[id]?.mac || "",
              expected_serial: macs[id]?.serial || null,
              management_address: macs[id]?.address || null,
            })),
          },
        })
        .then(unwrap);
    },
    onSuccess: (b) => {
      setParams((p) => {
        p.set("ztp_batch", b.batch_id);
        return p;
      });
      void invalidate();
    },
  });
  const [publishedNote, setPublishedNote] = useState("");
  const publish = useMutation({
    mutationFn: () =>
      api
        .POST("/fabric/ztp/batches/{batch_id}/dhcp-publication", {
          params: { path: { batch_id: batchId! }, header: csrfHeaders() },
          body: { provider: "external", evidence_note: publishedNote },
        })
        .then(unwrap),
    onSuccess: () => void invalidate(),
  });
  const publishKea = useMutation({
    mutationFn: () =>
      api
        .POST("/fabric/ztp/batches/{batch_id}/kea-publication", {
          params: { path: { batch_id: batchId! }, header: csrfHeaders() },
        })
        .then(unwrap),
    onSuccess: () => void invalidate(),
  });
  const label = (id: string) =>
    devices.find((d) => d.ci_id === id)?.display_name || id;
  const status = (s: string) =>
    ({
      waiting_dhcp: w("待发布 DHCP", "Awaiting DHCP"),
      waiting_download: w("等待设备下载", "Awaiting download"),
      downloaded: w("脚本已下载", "Script downloaded"),
      script_succeeded: w("执行成功 · 回写中", "Executed · reconciling"),
      failed: w("执行失败", "Failed"),
      identity_conflict: w("身份冲突", "Identity conflict"),
      reconciled: w("已接入", "Onboarded"),
    })[s] || s;
  return (
    <div className="space-y-5">
      <KeaEnvironment queryKey={queryKey} />
      <details open={!!batchId} className="rounded-xl border bg-card p-5">
        <summary className="cursor-pointer text-sm font-medium">
          {w("已有脚本与接入批次", "Existing scripts & onboarding batches")}
        </summary>
        <div className="mt-5 space-y-5">
          <div className="flex items-center justify-between gap-4">
            <div>
              <h2 className="text-lg font-semibold">ZTP / Onboarding</h2>
              <p className="mt-1 text-sm text-muted-foreground">
                {w(
                  "固定脚本 → DHCP Option 239 → 设备执行 → 身份关联",
                  "Pinned script → DHCP Option 239 → device execution → identity association",
                )}
              </p>
            </div>
            {configure && (
              <Button variant="outline" onClick={() => setOpen(true)}>
                <Plus className="size-4" />
                {w("新增脚本配置", "New script profile")}
              </Button>
            )}
          </div>
          {batchId ? (
            <>
              <Button
                variant="ghost"
                size="sm"
                onClick={() =>
                  setParams((p) => {
                    p.delete("ztp_batch");
                    return p;
                  })
                }
              >
                <ArrowLeft className="size-4" />
                {w("全部批次", "All batches")}
              </Button>
              <ErrorNotice error={detail.error} />
              {detail.data && (
                <>
                  <div className="flex items-center gap-3">
                    <FileCode2 className="size-5 text-primary" />
                    <h3 className="font-medium">{detail.data.profile.name}</h3>
                    <Badge variant="secondary">
                      r{detail.data.profile.revision}
                    </Badge>
                    <DateValue value={detail.data.created_at} />
                  </div>
                  {detail.data.environment && (
                    <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg border bg-card p-4">
                      <div className="text-sm">
                        <span className="font-medium">
                          {detail.data.boot_mode === "onie"
                            ? w("ONIE 镜像安装引导", "ONIE image-install boot")
                            : w("Cumulus 原生 ZTP", "Cumulus native ZTP")}
                        </span>
                        <p className="mt-1 text-xs text-muted-foreground">
                          {detail.data.environment.subnet} ·{" "}
                          {detail.data.environment.parameter_file_url ||
                            w(
                              "无参数文件：仅接入和回采",
                              "No parameter file: onboarding only",
                            )}
                        </p>
                      </div>
                      <Button
                        disabled={!deploy || publishKea.isPending}
                        onClick={() => publishKea.mutate()}
                      >
                        {publishKea.isPending && (
                          <Loader2 className="size-4 animate-spin" />
                        )}
                        {w("发布引导到 Kea", "Publish boot options to Kea")}
                      </Button>
                    </div>
                  )}
                  <ErrorNotice error={publishKea.error} />
                  <details className="rounded-xl border">
                    <summary className="cursor-pointer p-3 text-sm">
                      {w(
                        "手工 DHCP 配置（兼容入口）",
                        "Manual DHCP configuration (legacy)",
                      )}
                    </summary>
                    <div className="rounded-xl border">
                      <div className="flex items-center justify-between border-b p-3">
                        <span className="text-sm font-medium">
                          DHCP Option 239
                        </span>
                        <div className="flex gap-2">
                          <Button
                            size="sm"
                            variant="ghost"
                            onClick={() =>
                              navigator.clipboard.writeText(
                                detail.data!.dhcp_manifest,
                              )
                            }
                          >
                            <Copy className="size-4" />
                            {w("复制", "Copy")}
                          </Button>
                          <Button
                            size="sm"
                            variant="ghost"
                            onClick={() => {
                              const url = URL.createObjectURL(
                                new Blob([detail.data!.dhcp_manifest], {
                                  type: "text/plain",
                                }),
                              );
                              const a = document.createElement("a");
                              a.href = url;
                              a.download = "keel-dhcp-239.conf";
                              a.click();
                              URL.revokeObjectURL(url);
                            }}
                          >
                            <Download className="size-4" />
                            {w("下载", "Download")}
                          </Button>
                        </div>
                      </div>
                      <pre className="max-h-48 overflow-auto p-4 text-xs">
                        {detail.data.dhcp_manifest}
                      </pre>
                    </div>
                  </details>
                  {!detail.data.dhcp_published && deploy && (
                    <div className="flex items-end gap-3">
                      <div className="flex-1 space-y-2">
                        <Label>
                          {w(
                            "现场 DHCP 发布记录",
                            "Site DHCP publication record",
                          )}
                        </Label>
                        <Input
                          value={publishedNote}
                          onChange={(e) => setPublishedNote(e.target.value)}
                          placeholder={w(
                            "在哪台 DHCP 服务发布、工单号或发布说明",
                            "DHCP server, change ticket or publication note",
                          )}
                        />
                      </div>
                      <Button
                        disabled={!publishedNote.trim() || publish.isPending}
                        onClick={() => publish.mutate()}
                      >
                        {w("确认已发布", "Confirm publication")}
                      </Button>
                    </div>
                  )}
                  <ErrorNotice error={publish.error} />
                  <div className="overflow-auto rounded-xl border">
                    <Table>
                      <TableHeader>
                        <TableRow>
                          <TableHead>{w("设备", "Device")}</TableHead>
                          <TableHead>MAC / SN</TableHead>
                          <TableHead>
                            {w(
                              "管理 IP：规划 / 实际",
                              "Management IP: planned / actual",
                            )}
                          </TableHead>
                          <TableHead>{w("状态", "Status")}</TableHead>
                          <TableHead>{w("下载次数", "Downloads")}</TableHead>
                        </TableRow>
                      </TableHeader>
                      <TableBody>
                        {detail.data.targets.map((t) => (
                          <TableRow
                            key={t.asset_id}
                            className="cursor-pointer hover:bg-muted/40"
                            onClick={() => setFocusTarget(t.asset_id)}
                          >
                            <TableCell>
                              <span className="font-medium">
                                {t.display_name || label(t.asset_id)}
                              </span>
                            </TableCell>
                            <TableCell>
                              <div className="font-mono text-xs">
                                {t.management_mac}
                              </div>
                              <div className="text-xs text-muted-foreground">
                                {t.expected_serial || "—"}
                              </div>
                            </TableCell>
                            <TableCell>
                              <div className="font-mono text-xs">
                                {t.management_address ||
                                  w("DHCP 动态分配", "DHCP dynamic")}
                              </div>
                              <div className="font-mono text-xs text-muted-foreground">
                                {t.actual_management_address || "—"}
                              </div>
                            </TableCell>
                            <TableCell>
                              <Badge
                                variant={
                                  t.status === "failed" ||
                                  t.status === "identity_conflict"
                                    ? "destructive"
                                    : "secondary"
                                }
                              >
                                {status(t.status)}
                              </Badge>
                              {t.message && (
                                <p className="mt-1 max-w-md text-xs text-muted-foreground">
                                  {t.message}
                                </p>
                              )}
                            </TableCell>
                            <TableCell>{t.downloads}</TableCell>
                          </TableRow>
                        ))}
                      </TableBody>
                    </Table>
                  </div>
                  <section>
                    <h3 className="mb-3 text-sm font-medium">
                      {w("设备处理过程", "Device progress")}
                    </h3>
                    <div className="max-h-96 space-y-3 overflow-auto border-l pl-4">
                      {!focusTarget && (
                        <p className="text-xs text-muted-foreground">
                          {w(
                            "选择一台设备查看处理过程",
                            "Select a device to inspect progress",
                          )}
                        </p>
                      )}
                      {detail.data.events
                        .filter((e) => e.asset_id === focusTarget)
                        .map((e) => (
                          <div key={e.event_id} className="text-sm">
                            <div className="flex items-center gap-3">
                              <span className="font-medium">
                                {label(e.asset_id)}
                              </span>
                              <DateValue value={e.occurred_at} />
                            </div>
                            <p className="mt-1 text-xs text-muted-foreground">
                              {
                                {
                                  manifest_created: w(
                                    "DHCP 清单已生成，等待现场发布",
                                    "Manifest generated; awaiting site publication",
                                  ),
                                  dhcp_published: w(
                                    "已记录 DHCP 发布",
                                    "DHCP publication recorded",
                                  ),
                                  script_downloaded: w(
                                    "设备已下载固定版本脚本",
                                    "Device downloaded pinned script",
                                  ),
                                  script_succeeded: w(
                                    "设备脚本执行成功",
                                    "Device script succeeded",
                                  ),
                                  script_failed: w(
                                    "设备脚本执行失败",
                                    "Device script failed",
                                  ),
                                  identity_conflict: w(
                                    "设备身份冲突",
                                    "Device identity conflict",
                                  ),
                                  facts_reconciled: w(
                                    "身份、NOS 和管理接口已关联原设备",
                                    "Identity, NOS and management interface reconciled",
                                  ),
                                }[e.kind]
                              }
                            </p>
                          </div>
                        ))}
                    </div>
                  </section>
                </>
              )}
            </>
          ) : (
            <>
              <div className="rounded-xl border p-5">
                <h3 className="mb-4 font-medium">
                  {w(
                    "为所选设备建立 ZTP 批次",
                    "Create a ZTP batch for selected devices",
                  )}
                </h3>
                <div className="grid gap-4 md:grid-cols-2">
                  <div className="space-y-2">
                    <Label>{w("脚本配置", "Script profile")}</Label>
                    <Select
                      value={profileId || undefined}
                      onValueChange={setProfileId}
                    >
                      <SelectTrigger>
                        <SelectValue
                          placeholder={w(
                            "选择固定版本配置",
                            "Select a pinned profile",
                          )}
                        />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="builtin">
                          {w(
                            "Keel 原生接入（无需 Flows）",
                            "Keel native onboarding (no Flows)",
                          )}
                        </SelectItem>
                        {profiles.data?.pages
                          .flatMap((p) => p.items)
                          .map((p) => (
                            <SelectItem key={p.profile_id} value={p.profile_id}>
                              {p.name} · r{p.revision}
                            </SelectItem>
                          ))}
                      </SelectContent>
                    </Select>
                    {profiles.hasNextPage && (
                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={() => void profiles.fetchNextPage()}
                      >
                        {w("加载更多", "Load more")}
                      </Button>
                    )}
                  </div>
                  <div className="space-y-2">
                    <Label>{w("设备启动阶段", "Device boot stage")}</Label>
                    <Select
                      value={bootMode}
                      onValueChange={(v) =>
                        setBootMode(v as "cumulus" | "onie")
                      }
                    >
                      <SelectTrigger>
                        <SelectValue />
                      </SelectTrigger>
                      <SelectContent>
                        <SelectItem value="cumulus">Cumulus ZTP</SelectItem>
                        <SelectItem value="onie">
                          {w(
                            "ONIE：安装配置的 NOS 镜像",
                            "ONIE: install configured NOS image",
                          )}
                        </SelectItem>
                      </SelectContent>
                    </Select>
                  </div>
                  <div className="space-y-2">
                    <Label>
                      {w(
                        "设备可访问的 Keel API 根地址",
                        "Device-accessible Keel API base URL",
                      )}
                    </Label>
                    <Input
                      value={base}
                      onChange={(e) => setBase(e.target.value)}
                      placeholder="http://keel-host:8082"
                    />
                  </div>
                </div>
                <ErrorNotice error={profiles.error} />
                {!selected.length ? (
                  <p className="mt-4 text-sm text-muted-foreground">
                    {w(
                      "先在实施设备中勾选目标，再到这里配置管理 MAC。型号和几何不是 ZTP 前置条件。",
                      "Select targets in Implementation first, then enter management MACs here.",
                    )}
                  </p>
                ) : (
                  <div className="mt-4 max-h-80 overflow-auto">
                    <Table>
                      <TableHeader>
                        <TableRow>
                          <TableHead>
                            {w("所选设备", "Selected device")}
                          </TableHead>
                          <TableHead>
                            {w("管理 MAC（必填）", "Management MAC (required)")}
                          </TableHead>
                          <TableHead>
                            {w("管理 IP（选填）", "Management IP (optional)")}
                          </TableHead>
                          <TableHead>
                            {w("预期 SN（选填）", "Expected SN (optional)")}
                          </TableHead>
                        </TableRow>
                      </TableHeader>
                      <TableBody>
                        {selected.map((id) => (
                          <TableRow key={id}>
                            <TableCell>{label(id)}</TableCell>
                            <TableCell>
                              <Input
                                value={macs[id]?.mac || ""}
                                onChange={(e) =>
                                  setMacs((p) => ({
                                    ...p,
                                    [id]: {
                                      mac: e.target.value,
                                      serial: p[id]?.serial || "",
                                      address: p[id]?.address,
                                    },
                                  }))
                                }
                                placeholder="00:00:00:00:00:00"
                              />
                            </TableCell>
                            <TableCell>
                              <Input
                                value={macs[id]?.address || ""}
                                placeholder={w(
                                  "复用地址规划或动态分配",
                                  "Planned IP or dynamic",
                                )}
                                onChange={(e) =>
                                  setMacs((p) => ({
                                    ...p,
                                    [id]: {
                                      mac: p[id]?.mac || "",
                                      serial: p[id]?.serial || "",
                                      address: e.target.value,
                                    },
                                  }))
                                }
                              />
                            </TableCell>
                            <TableCell>
                              <Input
                                value={macs[id]?.serial || ""}
                                onChange={(e) =>
                                  setMacs((p) => ({
                                    ...p,
                                    [id]: {
                                      mac: p[id]?.mac || "",
                                      address: p[id]?.address,
                                      serial: e.target.value,
                                    },
                                  }))
                                }
                              />
                            </TableCell>
                          </TableRow>
                        ))}
                      </TableBody>
                    </Table>
                  </div>
                )}
                <div className="mt-4 flex justify-end">
                  <Button
                    disabled={
                      !deploy ||
                      !profileId ||
                      !selected.length ||
                      !base ||
                      selected.some((id) => !macs[id]?.mac) ||
                      create.isPending
                    }
                    onClick={() => create.mutate()}
                  >
                    {create.isPending && (
                      <Loader2 className="size-4 animate-spin" />
                    )}
                    {w("创建接入批次", "Create onboarding batch")}
                  </Button>
                </div>
                <ErrorNotice error={create.error} />
              </div>
              <ErrorNotice error={batches.error} />
              <div className="overflow-hidden rounded-xl border">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>{w("批次", "Batch")}</TableHead>
                      <TableHead>{w("接入进度", "Onboarding")}</TableHead>
                      <TableHead>DHCP</TableHead>
                      <TableHead />
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {batches.data?.pages
                      .flatMap((p) => p.items)
                      .map((b) => (
                        <TableRow
                          key={b.batch_id}
                          className="cursor-pointer hover:bg-muted/40"
                          onClick={() =>
                            setParams((p) => {
                              p.set("ztp_batch", b.batch_id);
                              return p;
                            })
                          }
                        >
                          <TableCell>
                            <div className="font-medium">{b.profile_name}</div>
                            <DateValue value={b.created_at} />
                          </TableCell>
                          <TableCell>
                            {b.reconciled_count} / {b.target_count}
                            {b.failed_count > 0 && (
                              <Badge className="ml-2" variant="destructive">
                                {b.failed_count} {w("失败", "failed")}
                              </Badge>
                            )}
                          </TableCell>
                          <TableCell>
                            {b.dhcp_published
                              ? w("已确认发布", "Publication recorded")
                              : w("待发布", "Not published")}
                          </TableCell>
                          <TableCell>
                            <Button
                              variant="ghost"
                              size="icon"
                              aria-label={w("打开批次", "Open batch")}
                            >
                              <ChevronRight className="size-4" />
                            </Button>
                          </TableCell>
                        </TableRow>
                      ))}
                  </TableBody>
                </Table>
              </div>
              {batches.hasNextPage && (
                <Button
                  variant="outline"
                  onClick={() => void batches.fetchNextPage()}
                >
                  {w("加载更多", "Load more")}
                </Button>
              )}
            </>
          )}
        </div>
      </details>
      <Sheet open={open} onOpenChange={setOpen}>
        <SheetContent className="overflow-y-auto sm:max-w-xl">
          <SheetHeader>
            <SheetTitle>
              {w("新增 ZTP 脚本配置", "New ZTP script profile")}
            </SheetTitle>
            <SheetDescription>
              {w(
                "复用 Flows 文件固定版本，不复制脚本、不上传新的一套文件。",
                "Use an immutable Flows file revision.",
              )}
            </SheetDescription>
          </SheetHeader>
          <div className="mt-6 space-y-5">
            <div className="space-y-2">
              <Label>{w("配置名称", "Profile name")}</Label>
              <Input value={name} onChange={(e) => setName(e.target.value)} />
            </div>
            <div className="space-y-2">
              <Label>{w("Flows 文件目录", "Flows directory")}</Label>
              <Input
                value={path}
                onChange={(e) => {
                  setPath(e.target.value);
                  setFile("");
                  setRev("");
                }}
              />
              <div className="max-h-44 overflow-auto rounded-md border">
                {files.data?.pages
                  .flatMap((p) => p.items)
                  .map((f) => (
                    <button
                      key={f.path}
                      className={`flex w-full items-center gap-2 px-3 py-2 text-left text-sm hover:bg-muted ${file === f.path ? "bg-primary/10 text-primary" : ""}`}
                      onClick={() => {
                        if (f.directory) setPath(f.path);
                        else setFile(f.path);
                        setRev("");
                      }}
                    >
                      <FileCode2 className="size-4" />
                      {f.path}
                      {f.directory && (
                        <ChevronRight className="ml-auto size-3" />
                      )}
                    </button>
                  ))}
              </div>
              {files.hasNextPage && (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => void files.fetchNextPage()}
                >
                  {w("加载更多", "Load more")}
                </Button>
              )}
              <ErrorNotice error={files.error} />
            </div>
            {file && (
              <div className="space-y-2">
                <Label>
                  {file} · {w("固定版本", "Fixed revision")}
                </Label>
                <Select value={rev || undefined} onValueChange={setRev}>
                  <SelectTrigger>
                    <SelectValue
                      placeholder={w("选择版本", "Select revision")}
                    />
                  </SelectTrigger>
                  <SelectContent>
                    {revisions.data?.pages
                      .flatMap((p) => p.items)
                      .map((r) => (
                        <SelectItem key={r.revision} value={String(r.revision)}>
                          r{r.revision}
                        </SelectItem>
                      ))}
                  </SelectContent>
                </Select>
                {revisions.hasNextPage && (
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => void revisions.fetchNextPage()}
                  >
                    {w("加载更多版本", "More revisions")}
                  </Button>
                )}
                <ErrorNotice error={revisions.error} />
              </div>
            )}
            <div className="space-y-2">
              <Label>{w("变更说明", "Change note")}</Label>
              <Textarea
                value={note}
                onChange={(e) => setNote(e.target.value)}
              />
            </div>
            <ErrorNotice error={save.error} />
            <Button
              className="w-full"
              disabled={!name.trim() || !rev || !note.trim() || save.isPending}
              onClick={() => save.mutate()}
            >
              {save.isPending && <Loader2 className="size-4 animate-spin" />}
              {w("保存固定配置", "Save pinned profile")}
            </Button>
          </div>
        </SheetContent>
      </Sheet>
    </div>
  );
}
