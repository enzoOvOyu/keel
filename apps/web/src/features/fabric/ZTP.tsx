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
  RadioTower,
  Settings2,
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
import { Checkbox } from "@keel/ui/components/checkbox";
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
import { ZTPDiscoveries, useZTPDiscoveries } from "./ZTPDiscoveries";
import { ZTPProgress } from "./ZTPProgress";
type S = components["schemas"];
export function ZTP({
  workspace,
  selected,
  devices,
  picker,
  queryKey,
}: {
  workspace: S["FabricWorkspace"];
  selected: string[];
  devices: S["CmdbAsset"][];
  picker: {
    items: S["CmdbAsset"][];
    query: string;
    search: (query: string) => void;
    select: (ids: string[]) => void;
    previous?: () => void;
    next?: () => void;
    busy: boolean;
    error: unknown;
  };
  queryKey: unknown[];
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("en") ? en : zh;
  const context = useEngineering();
  const configure = context.data?.permissions.includes("fabric.configure");
  const cache = useQueryClient();
  const [params, setParams] = useSearchParams();
  const batchId = params.get("ztp_batch");
  const [open, setOpen] = useState(false);
  const [environmentOpen, setEnvironmentOpen] = useState(false);
  const [discoveriesOpen, setDiscoveriesOpen] = useState(false);
  const [pickerOpen, setPickerOpen] = useState(!selected.length);
  const [profileId, setProfileId] = useState("builtin");
  const [bootMode, setBootMode] = useState<"cumulus" | "onie">("cumulus");
  const [versionMode, setVersionMode] = useState<"cumulus" | "onie">("cumulus");
  const [nosVersion, setNosVersion] = useState("");
  const [imageUrl, setImageUrl] = useState("");
  const [customScript, setCustomScript] = useState(false);
  const [focusTarget, setFocusTarget] = useState<string>();
  const [path, setPath] = useState("/");
  const [file, setFile] = useState("");
  const [rev, setRev] = useState("");
  const [name, setName] = useState("");
  const [addedVersion, setAddedVersion] = useState<S["FabricZTPProfile"]>();
  const [macs, setMacs] = useState<
    Record<string, { mac: string; serial: string; address?: string }>
  >({});
  const discovery = useZTPDiscoveries(queryKey);
  const environment = useQuery({
    queryKey: [...queryKey, "ztp-environment"],
    queryFn: ({ signal }) =>
      api.GET("/fabric/ztp/environment", { signal }).then(unwrap),
    retry: false,
  });
  const defaultMAC = (id: string) =>
    discovery.data?.items.find((x) => x.asset_id === id)?.management_mac ||
    devices.find((x) => x.ci_id === id)?.source_details?.engineering
      ?.management_mac ||
    "";
  const deviceBase =
    environment.data?.bootstrap_base_url || window.location.origin;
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
  const versionOptions = [
    ...new Map(
      (profiles.data?.pages.flatMap((p) => p.items) || [])
        .concat(addedVersion ? [addedVersion] : [])
        .map((v) => [v.profile_id, v] as const),
    ).values(),
  ];
  const version = versionOptions.find((v) => v.profile_id === profileId);
  const existingImage =
    !!environment.data?.nos_image_url && !!environment.data?.nos_version;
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
          !["failed", "identity_conflict"].includes(t.status) &&
          t.management_check?.state !== "failed" &&
          !t.managed_at,
      )
        ? 4000
        : false,
  });
  const files = useInfiniteQuery({
    queryKey: [...queryKey, "ztp-files", path],
    enabled: open && customScript && !!configure,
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
    enabled: !!file && open && customScript,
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
      let ref: string | undefined;
      if (customScript) {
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
        ref = response.response.headers.get("X-File-Ref") || undefined;
        if (!ref)
          throw Error(w("文件版本引用缺失", "Missing fixed file reference"));
      }
      return api
        .POST("/fabric/ztp/profiles", {
          params: { header: csrfHeaders() },
          body: {
            name,
            file_ref: ref,
            boot_version: {
              mode: versionMode,
              nos_version: nosVersion.trim() || undefined,
              image_url: versionMode === "onie" ? imageUrl.trim() : undefined,
            },
            change_note: w("新建纳管版本", "Create onboarding version"),
            expected_revision: 0,
          },
        })
        .then(unwrap);
    },
    onSuccess: (p) => {
      setAddedVersion(p);
      setProfileId(p.profile_id);
      setName("");
      setNosVersion("");
      setImageUrl("");
      setVersionMode("cumulus");
      setCustomScript(false);
      setFile("");
      setRev("");
      setOpen(false);
      void invalidate();
    },
  });
  const create = useMutation({
    mutationFn: (retry?: {
      batch: S["FabricZTPBatch"];
      target: S["FabricZTPTarget"];
    }) => {
      const chosen = retry?.batch.profile ?? version;
      if (!chosen && profileId !== "builtin" && profileId !== "workspace-onie")
        throw Error(w("请选择纳管版本", "Select an onboarding version"));
      const targets = retry
        ? [
            {
              asset_id: retry.target.asset_id,
              management_mac: retry.target.management_mac,
              expected_serial: retry.target.expected_serial,
              management_address: retry.target.management_address ?? null,
            },
          ]
        : selected.map((id) => ({
            asset_id: id,
            management_mac: macs[id]?.mac || defaultMAC(id),
            expected_serial: macs[id]?.serial || null,
            management_address: macs[id]?.address || null,
          }));
      return api
        .POST("/fabric/ztp/batches", {
          params: {
            header: {
              ...csrfHeaders(),
              "Idempotency-Key": crypto.randomUUID(),
            },
          },
          body: {
            profile_id: chosen?.profile_id,
            profile_revision: chosen?.revision,
            boot_mode:
              retry?.batch.boot_mode ??
              chosen?.boot_version?.mode ??
              (profileId === "workspace-onie"
                ? "onie"
                : version
                  ? bootMode
                  : "cumulus"),
            workspace_revision: workspace.revision,
            bootstrap_base_url: deviceBase,
            expires_in_minutes: 120,
            targets,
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
      if (!b.dhcp_published) publishKea.mutate(b.batch_id);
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
    mutationFn: (id: string) =>
      api
        .POST("/fabric/ztp/batches/{batch_id}/kea-publication", {
          params: { path: { batch_id: id }, header: csrfHeaders() },
        })
        .then(unwrap),
    onSuccess: () => void invalidate(),
  });
  const managementCheck = useMutation({
    mutationFn: (ids: string[]) =>
      api
        .POST("/fabric/ztp/batches/{batch_id}/management-check", {
          params: { path: { batch_id: batchId! }, header: csrfHeaders() },
          body: { asset_ids: ids },
        })
        .then(unwrap),
    onSuccess: () => void invalidate(),
  });
  const confirmManaged = useMutation({
    mutationFn: (ids: string[]) =>
      api
        .POST("/fabric/ztp/batches/{batch_id}/confirm", {
          params: { path: { batch_id: batchId! }, header: csrfHeaders() },
          body: { asset_ids: ids },
        })
        .then(unwrap),
    onSuccess: () => void invalidate(),
  });
  const focused = detail.data?.targets.find((t) => t.asset_id === focusTarget);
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
      reconciled: w(
        "身份已关联，待纳管确认",
        "Identity linked; awaiting confirmation",
      ),
    })[s] || s;
  const failed = (t: S["FabricZTPTarget"]) =>
    t.status === "failed" ||
    t.status === "identity_conflict" ||
    t.management_check?.state === "failed";
  const currentStage = (t: S["FabricZTPTarget"]) => {
    if (t.managed_at) return w("已纳管", "Managed");
    if (t.management_check?.state === "failed")
      return w("互信核查失败", "SSH verification failed");
    if (t.management_check?.state === "ready")
      return w("待确认纳管", "Ready to confirm");
    if (["queued", "checking"].includes(t.management_check?.state || ""))
      return w("核查 SSH 互信", "Verifying SSH");
    if (t.status === "failed" || t.status === "identity_conflict")
      return status(t.status);
    return (
      {
        installing: w("安装 Cumulus", "Installing Cumulus"),
        installer_returned: w("等待系统启动", "Awaiting NOS boot"),
        dhcp_discovered: w("已取得地址", "Address assigned"),
        initializing: w("初始化设备", "Initializing"),
      }[t.workflow_stage || ""] || status(t.status)
    );
  };
  return (
    <div className="space-y-5">
      <datalist id="ztp-discovered-macs">
        {discovery.data?.items.map((l) => (
          <option key={l.management_mac} value={l.management_mac}>
            {l.address} {l.hostname}
          </option>
        ))}
      </datalist>
      <section className="rounded-xl border bg-card p-5">
        <div className="space-y-5">
          <div className="flex flex-wrap items-center justify-between gap-4">
            <div className="flex items-center gap-3">
              <RadioTower className="size-5 text-primary" />
              <div>
                <h2 className="text-lg font-semibold">
                  {w("批量纳管", "Batch onboarding")}
                </h2>
                {!batchId && (
                  <p className="mt-0.5 text-xs text-muted-foreground">
                    {environment.data?.subnet ||
                      w("管理网待设置", "Management network needs setup")}
                  </p>
                )}
              </div>
            </div>
            {!batchId && (
              <div className="flex flex-wrap gap-2">
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => setDiscoveriesOpen(true)}
                >
                  {w("DHCP 发现", "DHCP discovery")}
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => setEnvironmentOpen(true)}
                >
                  <Settings2 className="size-4" />
                  {w("管理网与 Kea", "Management network & Kea")}
                </Button>
                {configure && (
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => setOpen(true)}
                  >
                    <Plus className="size-4" />
                    {w("新建纳管版本", "New onboarding version")}
                  </Button>
                )}
              </div>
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
                  <div className="flex flex-wrap items-center justify-between gap-3 border-y py-3">
                    <div className="flex flex-wrap items-center gap-x-4 gap-y-2 text-sm">
                      <Badge
                        variant={
                          detail.data.dhcp_published ? "secondary" : "outline"
                        }
                      >
                        {detail.data.dhcp_published
                          ? w("引导已发布", "Boot published")
                          : w("待发布", "Unpublished")}
                      </Badge>
                      <span>
                        {
                          detail.data.targets.filter(
                            (t) =>
                              t.lease_seen_at ||
                              t.downloads > 0 ||
                              t.actual_management_address,
                          ).length
                        }{" "}
                        {w("已发现", "discovered")}
                      </span>
                      <span>
                        {
                          detail.data.targets.filter(
                            (t) =>
                              !t.managed_at &&
                              !failed(t) &&
                              (t.lease_seen_at || t.downloads > 0),
                          ).length
                        }{" "}
                        {w("处理中", "in progress")}
                      </span>
                      <span>
                        {detail.data.targets.filter((t) => t.managed_at).length}{" "}
                        / {detail.data.targets.length} {w("已纳管", "managed")}
                      </span>
                      <span>
                        {detail.data.targets.filter(failed).length}{" "}
                        {w("失败", "failed")}
                      </span>
                    </div>
                    {!detail.data.dhcp_published && (
                      <Button
                        size="sm"
                        disabled={!configure || publishKea.isPending}
                        onClick={() => publishKea.mutate(detail.data!.batch_id)}
                      >
                        {publishKea.isPending && (
                          <Loader2 className="size-4 animate-spin" />
                        )}
                        {w("发布引导", "Publish boot")}
                      </Button>
                    )}
                  </div>
                  <ErrorNotice error={publishKea.error} />
                  <div className="overflow-auto rounded-xl border">
                    <Table>
                      <TableHeader>
                        <TableRow>
                          <TableHead>{w("设备", "Device")}</TableHead>
                          <TableHead>
                            {w("实际管理 IP", "Actual management IP")}
                          </TableHead>
                          <TableHead>{w("系统版本", "NOS version")}</TableHead>
                          <TableHead>
                            {w("接入阶段", "Onboarding stage")}
                          </TableHead>
                        </TableRow>
                      </TableHeader>
                      <TableBody>
                        {detail.data.targets.map((t) => (
                          <TableRow
                            key={t.asset_id}
                            data-state={
                              focusTarget === t.asset_id
                                ? "selected"
                                : undefined
                            }
                          >
                            <TableCell>
                              <Button
                                size="sm"
                                variant="ghost"
                                className="-ml-2 font-medium"
                                onClick={() =>
                                  setFocusTarget(
                                    focusTarget === t.asset_id
                                      ? undefined
                                      : t.asset_id,
                                  )
                                }
                                aria-expanded={focusTarget === t.asset_id}
                              >
                                {t.display_name || label(t.asset_id)}
                              </Button>
                            </TableCell>
                            <TableCell className="font-mono text-xs">
                              {t.actual_management_address || "—"}
                            </TableCell>
                            <TableCell>{t.nos_version || "—"}</TableCell>
                            <TableCell>
                              <Badge
                                variant={
                                  failed(t) ? "destructive" : "secondary"
                                }
                              >
                                {currentStage(t)}
                              </Badge>
                              {failed(t) && (
                                <p className="mt-1 max-w-sm truncate text-xs text-destructive">
                                  {
                                    (t.management_check?.state === "failed"
                                      ? t.management_check.message
                                      : t.message
                                    )?.split("\n")[0]
                                  }
                                </p>
                              )}
                            </TableCell>
                          </TableRow>
                        ))}
                      </TableBody>
                    </Table>
                  </div>
                  {focused && (
                    <section className="space-y-3 rounded-xl border p-4">
                      <div className="flex flex-wrap items-center justify-between gap-3">
                        <h3 className="font-medium">
                          {focused.display_name || label(focused.asset_id)}
                        </h3>
                        <div className="flex gap-2">
                          {configure &&
                            (focused.status === "failed" ||
                              focused.management_check?.state === "failed") &&
                            detail.data.workspace_revision ===
                              workspace.revision && (
                              <Button
                                variant="outline"
                                size="sm"
                                disabled={
                                  !deviceBase ||
                                  create.isPending ||
                                  publishKea.isPending
                                }
                                onClick={() =>
                                  create.mutate({
                                    batch: detail.data!,
                                    target: focused,
                                  })
                                }
                              >
                                {w("重新引导此设备", "Retry this device")}
                              </Button>
                            )}
                          {!focused.managed_at &&
                            focused.status === "reconciled" &&
                            (!focused.management_check ||
                              focused.management_check.state === "failed") && (
                              <Button
                                variant="outline"
                                size="sm"
                                disabled={
                                  !configure || managementCheck.isPending
                                }
                                onClick={() =>
                                  managementCheck.mutate([focused.asset_id])
                                }
                              >
                                {focused.management_check
                                  ? w("重试连接核查", "Retry connection check")
                                  : w("核查连接", "Check connection")}
                              </Button>
                            )}
                          {!focused.managed_at &&
                            focused.management_check?.state === "ready" &&
                            !focused.management_check.ssh_verified && (
                              <Button
                                size="sm"
                                disabled={
                                  !configure || confirmManaged.isPending
                                }
                                onClick={() =>
                                  confirmManaged.mutate([focused.asset_id])
                                }
                              >
                                {w("确认纳管", "Confirm managed")}
                              </Button>
                            )}
                        </div>
                      </div>
                      <ErrorNotice error={create.error} />
                      <ZTPProgress batch={detail.data} target={focused} />
                      <div className="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
                        <span>
                          MAC{" "}
                          <span className="font-mono">
                            {focused.management_mac}
                          </span>
                        </span>
                        {focused.expected_serial && (
                          <span>SN {focused.expected_serial}</span>
                        )}
                        {focused.ssh_host_key_fingerprint && (
                          <span className="font-mono">
                            {focused.ssh_host_key_fingerprint}
                          </span>
                        )}
                      </div>
                      {failed(focused) && (
                        <p className="whitespace-pre-wrap break-words text-sm text-destructive">
                          {focused.management_check?.state === "failed"
                            ? focused.management_check.message
                            : focused.message}
                        </p>
                      )}
                      <ErrorNotice
                        error={managementCheck.error || confirmManaged.error}
                      />
                    </section>
                  )}
                  {focused && (
                    <details>
                      <summary className="cursor-pointer text-sm text-muted-foreground">
                        {w(
                          "查看该设备处理记录",
                          "Inspect this device's progress records",
                        )}
                      </summary>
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
                            .filter((e) => e.asset_id === focused?.asset_id)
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
                                      dhcp_discovered: w(
                                        "已取得管理地址",
                                        "DHCP lease discovered",
                                      ),
                                      installing: w(
                                        "正在安装系统",
                                        "Installing NOS",
                                      ),
                                      installer_returned: w(
                                        "安装程序已返回，等待系统启动",
                                        "Installer returned; waiting for NOS boot",
                                      ),
                                      initializing: w(
                                        "正在初始化设备",
                                        "Initializing device",
                                      ),
                                      initialized: w(
                                        "设备初始化完成",
                                        "Device initialized",
                                      ),
                                      management_checked: w(
                                        "管理通道核查已完成",
                                        "Management channel checked",
                                      ),
                                      managed: w("已确认纳管", "Managed"),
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
                    </details>
                  )}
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
                  {!detail.data.dhcp_published && configure && (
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
                </>
              )}
            </>
          ) : (
            <>
              <div className="rounded-xl border p-5">
                <h3 className="mb-4 font-medium">
                  {w("创建批次", "Create batch")}
                </h3>
                <div className="grid gap-4 md:grid-cols-2">
                  <div className="space-y-2">
                    <Label>{w("纳管版本", "Onboarding version")}</Label>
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
                            "使用设备现有 Cumulus",
                            "Use the installed Cumulus",
                          )}
                        </SelectItem>
                        {existingImage && (
                          <SelectItem value="workspace-onie">
                            {w(
                              "安装项目当前镜像",
                              "Install the current project image",
                            )}{" "}
                            · {environment.data?.nos_version}
                          </SelectItem>
                        )}
                        {versionOptions
                          .filter(
                            (p) =>
                              p.boot_version || p.source_kind !== "builtin",
                          )
                          .map((p) => (
                            <SelectItem key={p.profile_id} value={p.profile_id}>
                              {p.name}
                              {p.boot_version?.nos_version
                                ? ` · ${p.boot_version.nos_version}`
                                : ""}{" "}
                              · r{p.revision}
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
                  {version && !version.boot_version && existingImage && (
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
                          <SelectItem value="cumulus">
                            {w(
                              "已有 Cumulus：直接初始化",
                              "Existing Cumulus: initialize",
                            )}
                          </SelectItem>
                          <SelectItem value="onie">
                            {w(
                              "ONIE：安装配置的 NOS 镜像",
                              "ONIE: install configured NOS image",
                            )}
                          </SelectItem>
                        </SelectContent>
                      </Select>
                    </div>
                  )}
                </div>
                <ErrorNotice error={profiles.error} />
                <div className="mt-4 rounded-lg border">
                  <Button
                    variant="ghost"
                    className="w-full justify-start"
                    aria-expanded={pickerOpen}
                    onClick={() => setPickerOpen(!pickerOpen)}
                  >
                    {w("选择设备", "Select devices")} · {selected.length}
                  </Button>
                  {pickerOpen && (
                    <div className="space-y-3 border-t px-3 py-3">
                      <Input
                        aria-label={w(
                          "搜索实施设备",
                          "Search implementation devices",
                        )}
                        placeholder={w(
                          "搜索设备或序列号",
                          "Search devices or serial numbers",
                        )}
                        value={picker.query}
                        onChange={(event) => picker.search(event.target.value)}
                      />
                      <ErrorNotice error={picker.error} />
                      <div className="grid max-h-48 gap-1 overflow-y-auto sm:grid-cols-2">
                        {picker.items.map((device) => (
                          <div
                            key={device.ci_id}
                            className="flex min-w-0 items-center gap-2 rounded-md p-2 hover:bg-muted"
                          >
                            <Checkbox
                              id={`ztp-select-${device.ci_id}`}
                              aria-label={device.display_name}
                              checked={selected.includes(device.ci_id)}
                              onCheckedChange={(value) =>
                                picker.select(
                                  value
                                    ? [...selected, device.ci_id]
                                    : selected.filter(
                                        (id) => id !== device.ci_id,
                                      ),
                                )
                              }
                            />
                            <Label
                              htmlFor={`ztp-select-${device.ci_id}`}
                              className="truncate"
                            >
                              {device.display_name}
                            </Label>
                          </div>
                        ))}
                      </div>
                      {picker.busy && (
                        <Loader2
                          aria-label={w("加载设备", "Loading devices")}
                          className="size-4 animate-spin"
                        />
                      )}
                      {!picker.busy &&
                        !picker.error &&
                        !picker.items.length && (
                          <span className="text-sm text-muted-foreground">
                            {w("没有匹配设备", "No matching devices")}
                          </span>
                        )}
                      {(picker.previous || picker.next) && (
                        <div className="flex justify-end gap-2">
                          <Button
                            size="sm"
                            variant="outline"
                            disabled={picker.busy || !picker.previous}
                            onClick={picker.previous}
                          >
                            {w("上一页", "Previous")}
                          </Button>
                          <Button
                            size="sm"
                            variant="outline"
                            disabled={picker.busy || !picker.next}
                            onClick={picker.next}
                          >
                            {w("下一页", "Next")}
                          </Button>
                        </div>
                      )}
                    </div>
                  )}
                </div>
                {!selected.length ? null : (
                  <div className="mt-4 max-h-80 overflow-auto">
                    <Table>
                      <TableHeader>
                        <TableRow>
                          <TableHead>
                            {w("所选设备", "Selected device")}
                          </TableHead>
                          <TableHead>
                            {w("管理 MAC", "Management MAC")}
                          </TableHead>
                        </TableRow>
                      </TableHeader>
                      <TableBody>
                        {selected.map((id) => (
                          <TableRow key={id}>
                            <TableCell>{label(id)}</TableCell>
                            <TableCell>
                              {defaultMAC(id) ? (
                                <span className="font-mono text-xs">
                                  {defaultMAC(id)}
                                </span>
                              ) : (
                                <Input
                                  value={macs[id]?.mac || ""}
                                  list="ztp-discovered-macs"
                                  aria-label={
                                    w("管理 MAC", "Management MAC") +
                                    " · " +
                                    label(id)
                                  }
                                  onChange={(e) =>
                                    setMacs((p) => ({
                                      ...p,
                                      [id]: { mac: e.target.value, serial: "" },
                                    }))
                                  }
                                  placeholder={w(
                                    "从 DHCP 发现中选择",
                                    "Select from DHCP discovery",
                                  )}
                                />
                              )}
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
                      !configure ||
                      !profileId ||
                      !selected.length ||
                      !deviceBase ||
                      selected.some(
                        (id) => !(macs[id]?.mac || defaultMAC(id)),
                      ) ||
                      create.isPending
                    }
                    onClick={() => create.mutate(undefined)}
                  >
                    {create.isPending && (
                      <Loader2 className="size-4 animate-spin" />
                    )}
                    {w("启动批量纳管", "Start batch onboarding")}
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
                            {b.managed_count ?? 0} / {b.target_count}{" "}
                            {w("已纳管", "managed")}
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
      </section>
      <Sheet open={environmentOpen} onOpenChange={setEnvironmentOpen}>
        <SheetContent className="overflow-y-auto sm:max-w-3xl">
          <SheetHeader>
            <SheetTitle>
              {w("管理网与 Kea", "Management network & Kea")}
            </SheetTitle>
          </SheetHeader>
          <div className="px-6 pb-6">
            <KeaEnvironment queryKey={queryKey} />
          </div>
        </SheetContent>
      </Sheet>
      <Sheet open={discoveriesOpen} onOpenChange={setDiscoveriesOpen}>
        <SheetContent className="overflow-y-auto sm:max-w-3xl">
          <SheetHeader>
            <SheetTitle>{w("DHCP 发现", "DHCP discovery")}</SheetTitle>
          </SheetHeader>
          <div className="px-6 pb-6">
            <ZTPDiscoveries
              queryKey={queryKey}
              names={new Map(devices.map((d) => [d.ci_id, d.display_name]))}
            />
          </div>
        </SheetContent>
      </Sheet>
      <Sheet open={open} onOpenChange={setOpen}>
        <SheetContent className="overflow-y-auto sm:max-w-xl">
          <SheetHeader>
            <SheetTitle>
              {w("新建纳管版本", "New onboarding version")}
            </SheetTitle>
            <SheetDescription>
              {w(
                "保存后可直接用于多个设备批次。",
                "Reuse this version across device batches.",
              )}
            </SheetDescription>
          </SheetHeader>
          <div className="space-y-5 px-6 pb-6">
            <div className="space-y-2">
              <Label htmlFor="ztp-version-name">
                {w("版本名称", "Version name")}
              </Label>
              <Input
                id="ztp-version-name"
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="ztp-version-mode">{w("用途", "Purpose")}</Label>
              <Select
                value={versionMode}
                onValueChange={(value) =>
                  setVersionMode(value as "cumulus" | "onie")
                }
              >
                <SelectTrigger id="ztp-version-mode">
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  <SelectItem value="cumulus">
                    {w(
                      "初始化已安装的 Cumulus",
                      "Initialize installed Cumulus",
                    )}
                  </SelectItem>
                  <SelectItem value="onie">
                    {w(
                      "通过 ONIE 安装指定版本",
                      "Install selected version via ONIE",
                    )}
                  </SelectItem>
                </SelectContent>
              </Select>
            </div>
            <div className="space-y-2">
              <Label htmlFor="ztp-nos-version">
                {versionMode === "onie"
                  ? w("目标 NOS 版本", "Target NOS version")
                  : w(
                      "核对 NOS 版本（选填）",
                      "Expected NOS version (optional)",
                    )}
              </Label>
              <Input
                id="ztp-nos-version"
                value={nosVersion}
                onChange={(e) => setNosVersion(e.target.value)}
                placeholder="5.16.5"
              />
            </div>
            {versionMode === "onie" && (
              <div className="space-y-2">
                <Label htmlFor="ztp-image-url">
                  {w("安装镜像地址", "Installer URL")}
                </Label>
                <Input
                  id="ztp-image-url"
                  value={imageUrl}
                  onChange={(e) => setImageUrl(e.target.value)}
                  placeholder="https://"
                />
              </div>
            )}
            <label className="flex items-center gap-2 text-sm">
              <Checkbox
                checked={customScript}
                onCheckedChange={(value) => setCustomScript(value === true)}
              />
              {w("指定项目引导脚本", "Use a project bootstrap script")}
            </label>
            {customScript && (
              <>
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
                            <SelectItem
                              key={r.revision}
                              value={String(r.revision)}
                            >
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
              </>
            )}
            <ErrorNotice error={save.error} />
            <Button
              className="w-full"
              disabled={
                !name.trim() ||
                (customScript && !rev) ||
                (versionMode === "onie" &&
                  (!nosVersion.trim() || !imageUrl.trim())) ||
                save.isPending
              }
              onClick={() => save.mutate()}
            >
              {save.isPending && <Loader2 className="size-4 animate-spin" />}
              {w("保存纳管版本", "Save onboarding version")}
            </Button>
          </div>
        </SheetContent>
      </Sheet>
    </div>
  );
}
