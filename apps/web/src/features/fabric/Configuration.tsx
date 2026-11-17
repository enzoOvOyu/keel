import { useFabricBackgroundTask } from "./background";
import { planDomainNames } from "./planPresentation";
import { usePreparationParameters } from "./Preparation";
import { useId, useState } from "react";
import {
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  Plus,
  SlidersHorizontal,
  ShieldCheck,
  Play,
  ArrowLeft,
  ChevronRight,
  Loader2,
  FileCheck2,
  Pencil,
  X,
} from "lucide-react";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Link, useSearchParams } from "@/routing";
import { useSession } from "../auth/session";
import { useEngineering } from "../project/context";
import { ErrorNotice, DateValue } from "../admin/common";
import { AssetModelFilter } from "../cmdb/AssetListControls";
import { useRevisions, type Model } from "../cmdb/catalog-api";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import { Textarea } from "@keel/ui/components/textarea";
import { Badge } from "@keel/ui/components/badge";
import { Checkbox } from "@keel/ui/components/checkbox";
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
type S = components["schemas"];
type Config = S["FabricNetworkConfiguration"];
type Profile = S["FabricConfigProfile"];
type Domain = S["FabricConfigProfileWrite"]["domain"];
type W = (zh: string, en: string) => string;
const domainNames = {
  baseline: ["基础初始化", "Baseline"],
  port: ["端口配置", "Ports"],
  routing: ["Underlay / 路由", "Underlay / Routing"],
  roce: ["RoCE / 无损网络", "RoCE / Lossless"],
} satisfies Record<Domain, [string, string]>;
const words = (text: string) =>
  text
    .split(/[,\s]+/)
    .map((v) => v.trim())
    .filter(Boolean);
function Field({
  label,
  children,
}: {
  label: string;
  children: React.ReactElement<{ id?: string }>;
}) {
  const id = useId();
  return (
    <div className="space-y-2">
      <Label htmlFor={id}>{label}</Label>
      <div>
        {/* The native/shared controls receive their own stable accessible name. */}
        {children.type === Input ? (
          <Input {...children.props} id={id} aria-label={label} />
        ) : (
          children
        )}
      </div>
    </div>
  );
}
export function Configuration({
  plan,
  planRevision,
  workspace,
  selected,
  devices,
  queryKey,
}: {
  plan?: S["FabricPlan"];
  planRevision: number;
  workspace: S["FabricWorkspace"];
  selected: string[];
  devices: S["CmdbAsset"][];
  queryKey: unknown[];
}) {
  const { i18n } = useTranslation();
  const w: W = (zh, en) => (i18n.language.startsWith("en") ? en : zh);
  const engineering = useEngineering();
  const { session } = useSession();
  const may = (p: string) => !!engineering.data?.permissions.includes(p);
  const cache = useQueryClient();
  const [params, setParams] = useSearchParams();
  const changeId = params.get("changeset");
  const [domain, setDomain] = useState<Domain | "all">("all");
  const [editor, setEditor] = useState<Profile | "new" | null>(null);
  const [prepare, setPrepare] = useState<Profile | null>(null);
  const reference = params.get("plan_profile");
  const referenceRevision = Number(params.get("profile_revision"));
  const referencePlan = Number(params.get("plan_revision"));
  const assignment = plan?.implementation?.assignments.find(
    (a) =>
      a.profile_id === reference &&
      a.profile_revision === referenceRevision &&
      (!params.get("plan_group") ||
        a.decision_key === params.get("plan_group")),
  );
  const exactPlan =
    !!assignment &&
    plan?.revision === referencePlan &&
    plan?.implementation?.cmdb_revision_id === workspace.cmdb_revision_id;
  const pinned = useQuery({
    queryKey: [
      ...queryKey,
      "plan-profile",
      reference,
      referenceRevision,
      referencePlan,
    ],
    enabled: exactPlan,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/configuration/profiles/{profile_id}", {
          signal,
          params: {
            path: { profile_id: reference! },
            query: { revision: referenceRevision },
          },
        })
        .then(unwrap),
    retry: false,
  });
  const activePrepare = prepare || (exactPlan ? pinned.data : null);
  const preparationScope = prepare
    ? selected
    : assignment?.asset_ids || selected;

  const profiles = useInfiniteQuery({
    queryKey: [...queryKey, "configuration-profiles"],
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/fabric/configuration/profiles", {
          signal,
          params: { query: { cursor: pageParam, limit: 50, status: "all" } },
        })
        .then(unwrap),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    retry: false,
  });
  const changes = useInfiniteQuery({
    queryKey: [...queryKey, "changesets"],
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/fabric/configuration/changesets", {
          signal,
          params: { query: { cursor: pageParam, limit: 25 } },
        })
        .then(unwrap),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    retry: false,
    refetchInterval: (q) =>
      q.state.data?.pages.some((p) =>
        p.items.some((c) => c.state === "submitted"),
      )
        ? 3000
        : false,
  });
  const detail = useQuery({
    queryKey: [...queryKey, "changeset", changeId],
    enabled: !!changeId,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/configuration/changesets/{changeset_id}", {
          signal,
          params: { path: { changeset_id: changeId! } },
        })
        .then(unwrap),
    retry: false,
    refetchInterval: (q) =>
      q.state.data?.state === "submitted" ||
      q.state.data?.dry_run_batches.some(
        (b) => b.state === "queued" || b.state === "running",
      )
        ? 3000
        : false,
  });
  const invalidate = () => cache.invalidateQueries({ queryKey });
  const publish = useMutation({
    mutationFn: (p: Profile) =>
      api
        .POST("/fabric/configuration/profiles/{profile_id}/publish", {
          params: { path: { profile_id: p.profile_id }, header: csrfHeaders() },
          body: { expected_revision: p.revision },
        })
        .then(unwrap),
    onSuccess: () => void invalidate(),
  });
  const approve = useMutation({
    mutationFn: () =>
      api
        .POST("/fabric/configuration/changesets/{changeset_id}/approve", {
          params: { path: { changeset_id: changeId! }, header: csrfHeaders() },
          body: { expected_state: "preview" },
        })
        .then(unwrap),
    onSuccess: () => void invalidate(),
  });
  const recover = useMutation({
    mutationFn: () =>
      api
        .POST("/fabric/configuration/changesets/{changeset_id}/reconcile", {
          params: { path: { changeset_id: changeId! }, header: csrfHeaders() },
          body: { expected_state: "needs_attention" },
        })
        .then(unwrap),
    onSuccess: invalidate,
  });
  const readback = useMutation({
    mutationFn: () =>
      api
        .POST("/fabric/configuration/changesets/{changeset_id}/dry-run", {
          params: { path: { changeset_id: changeId! }, header: csrfHeaders() },
          body: {
            expected_state:
              detail.data?.state === "approved" ? "approved" : "preview",
          },
        })
        .then(unwrap),
    onSuccess: () => void invalidate(),
  });
  const launch = useMutation({
    mutationFn: () =>
      api
        .POST("/fabric/configuration/changesets/{changeset_id}/launch", {
          params: { path: { changeset_id: changeId! }, header: csrfHeaders() },
          body: {
            expected_state:
              detail.data?.state === "preview" ? "preview" : "approved",
          },
        })
        .then(unwrap),
    onSuccess: () => void invalidate(),
  });
  const state = (s: string) =>
    ({
      preview: w("待审批", "Awaiting approval"),
      approved: w("已批准", "Approved"),
      submitted: w("后台执行中", "Executing"),
      verified: w("配置核对通过", "Configuration verified"),
      needs_attention: w("部分设备需处理", "Needs attention"),
      ready: w("待执行", "Ready"),
      unchanged: w("已符合 · 待回采确认", "Matches · readback pending"),
      pending: w("执行 / 回写中", "Executing / reconciling"),
      applied: w("回采核对通过", "Readback verified"),
      unsupported: w("不适用", "Unsupported"),
      missing_information: w("缺少操作参数", "Missing inputs"),
      failed: w("未通过", "Failed"),
      conflict: w("事实冲突", "Conflict"),
    })[s] || s;
  const displayed =
    profiles.data?.pages
      .flatMap((p) => p.items)
      .filter((p) => domain === "all" || p.domain === domain) || [];
  return (
    <div className="space-y-5">
      {reference && !exactPlan && (
        <p
          role="status"
          className="rounded-lg border border-warning/30 bg-warning/5 p-3 text-sm"
        >
          {w(
            "规划引用与当前保存版本不一致，请返回网络规划核对，不会自动替换为最新配置方案。",
            "This plan reference does not match the saved version. Return to Network Plan; the profile will not silently switch to latest.",
          )}
        </p>
      )}
      <ErrorNotice error={pinned.error} />
      {plan?.implementation && (
        <div className="rounded-xl border bg-card p-4">
          <h2 className="text-sm font-semibold">
            {w("已确认的网络规划", "Confirmed network plan")} · r{plan.revision}
          </h2>
          <div className="mt-3 flex flex-wrap gap-2">
            {plan.implementation.assignments.map((a) => {
              const p = new URLSearchParams(params);
              p.set("plan_profile", a.profile_id);
              p.set("plan_group", a.decision_key);
              p.set("profile_revision", String(a.profile_revision));
              p.set("plan_revision", String(plan.revision));
              return (
                <Button
                  variant="outline"
                  size="sm"
                  key={a.decision_key}
                  onClick={() => {
                    setPrepare(null);
                    setParams(p);
                  }}
                >
                  {w(...planDomainNames[a.domain])} · {a.profile_name} r
                  {a.profile_revision} · {a.asset_ids.length}
                </Button>
              );
            })}
          </div>
        </div>
      )}
      <div className="flex items-center justify-between gap-4">
        <div>
          <h2 className="text-lg font-semibold">
            {w("配置与核查", "Configuration & verification")}
          </h2>
          <p className="mt-1 text-sm text-muted-foreground">
            {w(
              "按设备展开策略，审核差异后执行，以实际回采确认结果。",
              "Expand policies per device, approve differences and verify actual readback.",
            )}
          </p>
        </div>
        {may("fabric.configure") && (
          <Button onClick={() => setEditor("new")}>
            <Plus className="size-4" />
            {w("新增策略", "New profile")}
          </Button>
        )}
      </div>
      {changeId ? (
        <>
          <Button
            variant="ghost"
            size="sm"
            onClick={() =>
              setParams((p) => {
                p.delete("changeset");
                return p;
              })
            }
          >
            <ArrowLeft className="size-4" />
            {w("策略与变更记录", "Profiles & changes")}
          </Button>
          <ErrorNotice error={detail.error} />
          {detail.data && (
            <>
              <div className="flex flex-wrap items-center justify-between gap-4 rounded-xl border bg-card p-5">
                <div className="flex items-center gap-3">
                  <FileCheck2 className="size-6 text-primary" />
                  <div>
                    <h3 className="font-semibold">
                      {detail.data.profile_name}{" "}
                      <span className="text-sm font-normal text-muted-foreground">
                        r{detail.data.profile_revision}
                      </span>
                    </h3>
                    <div className="mt-1 flex items-center gap-3 text-xs text-muted-foreground">
                      <Badge variant="secondary">
                        {detail.data.state === "preview" &&
                        detail.data.risk === "low"
                          ? w("待确认", "Ready for confirmation")
                          : state(detail.data.state)}
                      </Badge>
                      <span>
                        {detail.data.targets.length} {w("台设备", "devices")}
                      </span>
                      <DateValue value={detail.data.created_at} />
                      <span>Flow r{detail.data.flow_revision}</span>
                    </div>
                  </div>
                </div>
                <div className="flex gap-2">
                  {detail.data.state === "needs_attention" &&
                    may("fabric.deploy") && (
                      <Button
                        variant="outline"
                        disabled={recover.isPending}
                        onClick={() => recover.mutate()}
                      >
                        {w("重新接收执行结果", "Reconcile execution results")}
                      </Button>
                    )}
                  {["preview", "approved"].includes(detail.data.state) &&
                    may("fabric.deploy") && (
                      <Button
                        variant="outline"
                        disabled={
                          readback.isPending ||
                          detail.data.dry_run_batches.length > 0
                        }
                        onClick={() => readback.mutate()}
                      >
                        {w("只读回采核对", "Read-only preflight")}
                      </Button>
                    )}
                  {detail.data.state === "preview" &&
                    detail.data.risk === "high" &&
                    may("fabric.approve") && (
                      <Button
                        disabled={
                          approve.isPending ||
                          detail.data.created_by === session?.user.user_id
                        }
                        onClick={() => approve.mutate()}
                      >
                        <ShieldCheck className="size-4" />
                        {w("批准此变更", "Approve ChangeSet")}
                      </Button>
                    )}
                  {(detail.data.state === "approved" ||
                    (detail.data.state === "preview" &&
                      detail.data.risk === "low")) &&
                    may("fabric.deploy") && (
                      <Button
                        disabled={launch.isPending}
                        onClick={() => launch.mutate()}
                      >
                        <Play className="size-4" />
                        {w("确认执行", "Confirm execution")}
                      </Button>
                    )}
                </div>
              </div>
              <ErrorNotice
                error={
                  approve.error ||
                  launch.error ||
                  readback.error ||
                  recover.error
                }
              />
              {detail.data.dry_run_batches.length > 0 && (
                <div className="flex flex-wrap gap-3 rounded-lg border bg-muted/20 p-3 text-sm">
                  {detail.data.dry_run_batches.map((b) => (
                    <span key={b.batch_index}>
                      {w("回采批次", "Readback batch")} {b.batch_index + 1} ·{" "}
                      {
                        {
                          queued: w("排队中", "Queued"),
                          running: w("采集中", "Collecting"),
                          success: w("采集完成", "Collected"),
                          failed: w("采集失败", "Failed"),
                        }[b.state]
                      }
                      {b.execution_id && (
                        <Link
                          className="ml-2 text-primary hover:underline"
                          to={`/flows/executions/${b.execution_id}`}
                        >
                          {w("日志", "Logs")}
                        </Link>
                      )}
                      {b.message && (
                        <span className="ml-2 text-xs text-muted-foreground">
                          {b.message}
                        </span>
                      )}
                    </span>
                  ))}
                </div>
              )}
              <div className="space-y-4">
                {detail.data.targets.map((target) => (
                  <TargetResult
                    key={target.asset_id}
                    target={target}
                    state={state}
                    w={w}
                  />
                ))}
              </div>
            </>
          )}
        </>
      ) : (
        <>
          <div className="flex flex-wrap gap-2">
            {(["all", ...Object.keys(domainNames)] as (Domain | "all")[]).map(
              (k) => (
                <Button
                  key={k}
                  size="sm"
                  variant={domain === k ? "secondary" : "ghost"}
                  onClick={() => setDomain(k)}
                >
                  {k === "all"
                    ? w("全部策略", "All profiles")
                    : w(...domainNames[k])}
                </Button>
              ),
            )}
          </div>
          <ErrorNotice error={profiles.error || publish.error} />
          {!profiles.isPending && displayed.length === 0 ? (
            <div className="rounded-xl border border-dashed p-10 text-center">
              <SlidersHorizontal className="mx-auto mb-3 size-8 text-muted-foreground" />
              <h3 className="font-medium">
                {w("尚无配置策略", "No configuration profiles")}
              </h3>
              <p className="mt-2 text-sm text-muted-foreground">
                {w(
                  "从实际网络方案建立基础、端口、路由或 RoCE 策略。",
                  "Create baseline, port, routing or RoCE policies from the actual network design.",
                )}
              </p>
            </div>
          ) : (
            <div className="grid gap-4 xl:grid-cols-2">
              {displayed.map((p) => (
                <div
                  key={p.profile_id}
                  className="rounded-xl border bg-card p-5 transition-shadow hover:shadow-sm"
                >
                  <div className="flex items-start justify-between gap-3">
                    <div>
                      <div className="flex items-center gap-2">
                        <h3 className="font-semibold">{p.name}</h3>
                        <Badge variant="outline">r{p.revision}</Badge>
                      </div>
                      <div className="mt-2 text-xs text-muted-foreground">
                        {w(...domainNames[p.domain])} · Cumulus{" "}
                        {p.nos_version_prefix} ·{" "}
                        {p.model_revision_ids.length
                          ? `${p.model_revision_ids.length} ${w("个适用配置", "model revisions")}`
                          : w("不限定型号", "No model restriction")}
                      </div>
                    </div>
                    <Badge
                      variant={
                        p.status === "published" ? "secondary" : "outline"
                      }
                    >
                      {p.status === "published"
                        ? w("已发布", "Published")
                        : w("草稿", "Draft")}
                    </Badge>
                  </div>
                  <div className="mt-4 flex items-center justify-between border-t pt-3">
                    <span className="max-w-64 truncate text-xs text-muted-foreground">
                      {p.change_note}
                    </span>
                    <div className="flex gap-1">
                      {may("fabric.configure") && (
                        <Button
                          size="sm"
                          variant="ghost"
                          onClick={() => setEditor(p)}
                        >
                          <Pencil className="size-3.5" />
                          {w("修订", "Revise")}
                        </Button>
                      )}
                      {p.status === "draft" && may("fabric.configure") ? (
                        <Button
                          size="sm"
                          variant="outline"
                          disabled={publish.isPending}
                          onClick={() => publish.mutate(p)}
                        >
                          {w("发布", "Publish")}
                        </Button>
                      ) : (
                        may("fabric.configure") && (
                          <Button
                            size="sm"
                            variant="outline"
                            onClick={() => setPrepare(p)}
                          >
                            {w("准备变更", "Prepare change")}
                            <ChevronRight className="size-3.5" />
                          </Button>
                        )
                      )}
                    </div>
                  </div>
                </div>
              ))}
            </div>
          )}
          {profiles.hasNextPage && (
            <Button
              variant="ghost"
              onClick={() => void profiles.fetchNextPage()}
            >
              {w("更多策略", "More profiles")}
            </Button>
          )}
          <section className="space-y-3 border-t pt-5">
            <h3 className="font-medium">{w("变更记录", "Change history")}</h3>
            <ErrorNotice error={changes.error} />
            <div className="overflow-auto rounded-xl border">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>
                      {w("策略 / 版本", "Profile / revision")}
                    </TableHead>
                    <TableHead>{w("状态", "State")}</TableHead>
                    <TableHead>
                      {w("核对通过 / 目标", "Verified / targets")}
                    </TableHead>
                    <TableHead>{w("创建时间", "Created")}</TableHead>
                    <TableHead />
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {changes.data?.pages
                    .flatMap((p) => p.items)
                    .map((c) => (
                      <TableRow
                        key={c.changeset_id}
                        className="cursor-pointer hover:bg-muted/40"
                        onClick={() =>
                          setParams((p) => {
                            p.set("changeset", c.changeset_id);
                            return p;
                          })
                        }
                      >
                        <TableCell>
                          {c.profile_name} · r{c.profile_revision}
                        </TableCell>
                        <TableCell>
                          <Badge
                            variant={
                              c.state === "needs_attention"
                                ? "destructive"
                                : "secondary"
                            }
                          >
                            {c.state === "preview" && c.risk === "low"
                              ? w("待确认", "Ready for confirmation")
                              : state(c.state)}
                          </Badge>
                        </TableCell>
                        <TableCell>
                          {c.applied_count} / {c.target_count}
                        </TableCell>
                        <TableCell>
                          <DateValue value={c.created_at} />
                        </TableCell>
                        <TableCell>
                          <Button
                            variant="ghost"
                            size="icon"
                            aria-label={w("打开变更", "Open change")}
                          >
                            <ChevronRight className="size-4" />
                          </Button>
                        </TableCell>
                      </TableRow>
                    ))}
                </TableBody>
              </Table>
            </div>
            {changes.hasNextPage && (
              <Button
                variant="outline"
                onClick={() => void changes.fetchNextPage()}
              >
                {w("更多记录", "More changes")}
              </Button>
            )}
          </section>
        </>
      )}
      <Sheet
        open={!!editor}
        onOpenChange={(open) => {
          if (!open) setEditor(null);
        }}
      >
        <SheetContent className="overflow-y-auto sm:max-w-2xl">
          <SheetHeader>
            <SheetTitle>
              {editor === "new"
                ? w("新增配置策略", "New configuration profile")
                : w("创建策略修订", "Revise profile")}
            </SheetTitle>
            <SheetDescription>
              {w(
                "发布版本保持不变；修改产生新版本。",
                "Published revisions remain immutable.",
              )}
            </SheetDescription>
          </SheetHeader>
          {editor && (
            <ProfileForm
              key={
                editor === "new" ? "new" : editor.profile_id + editor.revision
              }
              initial={editor === "new" ? undefined : editor}
              w={w}
              onSaved={() => {
                setEditor(null);
                void invalidate();
              }}
            />
          )}
        </SheetContent>
      </Sheet>
      <Sheet
        open={!!activePrepare}
        onOpenChange={(open) => {
          if (!open) {
            setPrepare(null);
            setParams(
              (p) => {
                p.delete("plan_profile");
                p.delete("plan_group");
                p.delete("profile_revision");
                p.delete("plan_revision");
                return p;
              },
              { replace: true },
            );
          }
        }}
      >
        <SheetContent className="overflow-y-auto sm:max-w-3xl">
          <SheetHeader>
            <SheetTitle>
              {w("准备设备变更", "Prepare device ChangeSet")}
            </SheetTitle>
            <SheetDescription>
              {activePrepare?.name} · r{activePrepare?.revision}
            </SheetDescription>
          </SheetHeader>
          {activePrepare && (
            <PrepareChange
              key={`${activePrepare.profile_id}:${activePrepare.revision}:${preparationScope.join(",")}`}
              profile={activePrepare}
              workspace={workspace}
              planRevision={planRevision}
              selected={preparationScope}
              devices={devices}
              queryKey={queryKey}
              w={w}
              onCreated={(id) => {
                setPrepare(null);
                setParams((p) => {
                  p.delete("plan_profile");
                  p.delete("plan_group");
                  p.delete("profile_revision");
                  p.delete("plan_revision");
                  p.set("changeset", id);
                  return p;
                });
                void invalidate();
              }}
            />
          )}
        </SheetContent>
      </Sheet>
    </div>
  );
}
function TargetResult({
  target,
  state,
  w,
}: {
  target: S["FabricConfigTarget"];
  state: (s: string) => string;
  w: W;
}) {
  const [open, setOpen] = useState(true);
  const changed = target.diff.filter((d) => d.status !== "unchanged").length;
  const fieldLabel = (path: string) => {
    const labels: Record<string, string> = {
      hostname: w("主机名", "Hostname"),
      timezone: w("时区", "Timezone"),
      dns_servers: "DNS",
      ntp_servers: "NTP",
      admin_state: w("管理状态", "Admin state"),
      speed: w("速率", "Speed"),
      fec: "FEC",
      mtu: "MTU",
      breakout: "Breakout",
      description: w("端口描述", "Port description"),
      bond_name: "LAG",
      local_asn: w("本地 ASN", "Local ASN"),
      router_id: "Router ID",
      remote_asn: w("对端 ASN", "Remote ASN"),
      bfd: "BFD",
      bfd_profile: "BFD Profile",
      mode: "RoCE Mode",
      pfc_priorities: "PFC Priority",
      ecn_enabled: "ECN",
      ecn_min_bytes: w("ECN 最小阈值（字节）", "ECN min threshold (bytes)"),
      ecn_max_bytes: w("ECN 最大阈值（字节）", "ECN max threshold (bytes)"),
      traffic_mapping: w("流量类别映射", "Traffic class mapping"),
      buffer_pools: w("Buffer Pools", "Buffer pools"),
    };
    if (path.startsWith("ports.")) {
      const parts = path.split(".");
      return `${target.port_names?.[parts[1]] || w("端口", "Port")} · ${labels[parts[2]] || parts[2]}`;
    }
    if (path.startsWith("baseline.dns_servers."))
      return "DNS · " + path.slice(21);
    if (path.startsWith("baseline.ntp_servers."))
      return "NTP · " + path.slice(21);
    const key = path.slice(path.lastIndexOf(".") + 1);
    return labels[key] || path;
  };
  const value = (v: unknown) =>
    v === null || v === undefined
      ? "—"
      : Array.isArray(v)
        ? v.join(", ")
        : typeof v === "object"
          ? JSON.stringify(v)
          : String(v);
  return (
    <section className="overflow-hidden rounded-xl border bg-card">
      <button
        onClick={() => setOpen(!open)}
        className="flex w-full items-center justify-between gap-3 p-4 text-left transition-colors hover:bg-muted/30"
      >
        <span className="font-medium">{target.display_name}</span>
        <span className="flex items-center gap-3">
          <Badge
            variant={
              ["failed", "conflict"].includes(target.status)
                ? "destructive"
                : "secondary"
            }
          >
            {state(target.status)}
          </Badge>
          <span className="text-xs text-muted-foreground">
            {changed} {w("项差异", "differences")}
          </span>
          <ChevronRight
            className={`size-4 transition-transform ${open ? "rotate-90" : ""}`}
          />
        </span>
      </button>
      {open && (
        <div className="space-y-3 border-t p-4">
          {target.message && (
            <p className="rounded-lg bg-muted/50 p-3 text-sm">
              {target.message}
            </p>
          )}
          {target.diff.length > 0 && (
            <div className="max-h-72 overflow-auto">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{w("配置项", "Setting")}</TableHead>
                    <TableHead>{w("当前回采", "Current readback")}</TableHead>
                    <TableHead>{w("目标", "Target")}</TableHead>
                    <TableHead>{w("差异", "Difference")}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {target.diff.map((d) => (
                    <TableRow key={d.path}>
                      <TableCell className="font-mono text-xs">
                        {fieldLabel(d.path)}
                      </TableCell>
                      <TableCell>{value(d.current)}</TableCell>
                      <TableCell>{value(d.target)}</TableCell>
                      <TableCell>
                        <Badge variant="outline">
                          {d.status === "unchanged"
                            ? w("一致", "Matches")
                            : d.status === "not_collected"
                              ? w("尚未采集", "Not collected")
                              : w("需要调整", "Change")}
                        </Badge>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
          )}
          {target.commands.length > 0 && (
            <details>
              <summary className="cursor-pointer text-xs text-muted-foreground">
                {w("查看本设备执行命令", "Device command preview")} ·{" "}
                {target.commands.length}
              </summary>
              <pre className="mt-2 max-h-44 overflow-auto rounded-md bg-muted p-3 text-xs">
                {target.commands
                  .map((c) =>
                    c
                      .map((v) => (/\s/.test(v) ? JSON.stringify(v) : v))
                      .join(" "),
                  )
                  .join("\n")}
              </pre>
            </details>
          )}
          {target.execution_id && (
            <Link
              to={`/flows/executions/${target.execution_id}`}
              className="inline-flex text-xs text-primary hover:underline"
            >
              {w("执行详情与日志", "Execution details & logs")}
            </Link>
          )}
        </div>
      )}
    </section>
  );
}
function ProfileForm({
  initial,
  w,
  onSaved,
}: {
  initial?: Profile;
  w: W;
  onSaved: () => void;
}) {
  const [name, setName] = useState(initial?.name || "");
  const [domain, setDomain] = useState<Domain>(initial?.domain || "baseline");
  const [prefix, setPrefix] = useState(initial?.nos_version_prefix || "5.16");
  const [note, setNote] = useState("");
  const [roles, setRoles] = useState(initial?.roles.join(", ") || "");
  const [models, setModels] = useState(initial?.model_revision_ids || []);
  const [target, setTarget] = useState<Config>(
    initial?.target || { baseline: {} },
  );
  const [defaults, setDefaults] = useState<S["FabricPortSettings"]>(
    initial?.port_defaults || {},
  );
  const [pickModel, setPickModel] = useState<Model | null>(null);
  const [browse, setBrowse] = useState(false);
  const revisions = useRevisions(pickModel?.model_id, true);
  const save = useMutation({
    mutationFn: () => {
      const body: S["FabricConfigProfileWrite"] = {
        name,
        domain,
        adapter: "cumulus-nvue-5.16.v1",
        nos_version_prefix: prefix,
        model_revision_ids: models,
        roles: words(roles),
        target: domain === "port" ? { ports: [] } : target,
        change_note: note,
        expected_revision: initial?.revision || 0,
        ...(domain === "port" ? { port_defaults: defaults } : {}),
      };
      return (
        initial
          ? api.PUT("/fabric/configuration/profiles/{profile_id}", {
              params: {
                path: { profile_id: initial.profile_id },
                header: csrfHeaders(),
              },
              body,
            })
          : api.POST("/fabric/configuration/profiles", {
              params: { header: csrfHeaders() },
              body,
            })
      ).then(unwrap);
    },
    onSuccess: onSaved,
  });
  const baseline = target.baseline || {};
  const routing = target.routing || {
    vrf: "default",
    local_asn: 0,
    router_id: "",
    peers: [],
  };
  const roce = target.roce || { mode: "lossless" };
  return (
    <div className="mt-6 space-y-5">
      <div className="grid gap-4 sm:grid-cols-2">
        <Field label={w("策略名称", "Profile name")}>
          <Input value={name} onChange={(e) => setName(e.target.value)} />
        </Field>
        <div className="space-y-2">
          <Label>{w("配置类型", "Domain")}</Label>
          <Select
            value={domain}
            disabled={!!initial}
            onValueChange={(v) => {
              setDomain(v as Domain);
              setTarget(
                v === "baseline"
                  ? { baseline: {} }
                  : v === "routing"
                    ? {
                        routing: {
                          vrf: "default",
                          local_asn: 0,
                          router_id: "",
                          peers: [],
                        },
                      }
                    : v === "roce"
                      ? { roce: { mode: "lossless" } }
                      : { ports: [] },
              );
            }}
          >
            <SelectTrigger aria-label={w("配置类型", "Domain")}>
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {(Object.keys(domainNames) as Domain[]).map((d) => (
                <SelectItem key={d} value={d}>
                  {w(...domainNames[d])}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </div>
        <Field label={w("适用 NOS 版本前缀", "NOS version prefix")}>
          <Input
            value={prefix}
            onChange={(e) => setPrefix(e.target.value)}
            placeholder="5.16"
          />
        </Field>
        <Field label={w("适用角色（选填）", "Roles (optional)")}>
          <Input
            value={roles}
            onChange={(e) => setRoles(e.target.value)}
            placeholder="leaf, spine"
          />
        </Field>
      </div>
      <section className="space-y-3 rounded-lg border p-4">
        <div className="flex items-center justify-between">
          <Label>
            {w("适用型号配置", "Applicable model revisions")}
            {domain === "roce" ? " *" : ""}
          </Label>
          <Button variant="ghost" size="sm" onClick={() => setBrowse(!browse)}>
            <Plus className="size-3.5" />
            {w("从型号库选择", "Choose from catalog")}
          </Button>
        </div>
        <div className="flex flex-wrap gap-2">
          {models.map((id) => (
            <Badge key={id} variant="outline">
              {id.slice(0, 8)}
              <button
                className="ml-2 rounded hover:bg-muted"
                aria-label={w("移除型号配置", "Remove model revision")}
                onClick={() => setModels((p) => p.filter((x) => x !== id))}
              >
                <X className="size-3" />
              </button>
            </Badge>
          ))}
        </div>
        {browse && (
          <div className="space-y-3">
            {!pickModel ? (
              <AssetModelFilter assetType="switch" onSelect={setPickModel} />
            ) : (
              <>
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => setPickModel(null)}
                >
                  <ArrowLeft className="size-3" />
                  {pickModel.model_name}
                </Button>
                <ErrorNotice error={revisions.error} />
                {revisions.data?.pages
                  .flatMap((p) => p.items)
                  .map((r) => (
                    <label
                      key={r.model_revision_id}
                      className="flex cursor-pointer items-center gap-3 rounded-md p-2 text-sm hover:bg-muted"
                    >
                      <Checkbox
                        checked={models.includes(r.model_revision_id)}
                        onCheckedChange={(checked) =>
                          setModels((p) =>
                            checked
                              ? [...new Set([...p, r.model_revision_id])]
                              : p.filter((id) => id !== r.model_revision_id),
                          )
                        }
                      />
                      {pickModel.model_name} · {r.revision_label}
                      {r.specification.infrastructure?.switch_asic && (
                        <span className="ml-auto text-xs text-muted-foreground">
                          {r.specification.infrastructure.switch_asic}
                        </span>
                      )}
                    </label>
                  ))}
                {revisions.hasNextPage && (
                  <Button
                    size="sm"
                    variant="ghost"
                    onClick={() => void revisions.fetchNextPage()}
                  >
                    {w("更多版本", "More revisions")}
                  </Button>
                )}
              </>
            )}
          </div>
        )}
      </section>
      {domain === "baseline" && (
        <div className="grid gap-4 sm:grid-cols-2">
          <Field
            label={w(
              "主机名（可按设备覆盖）",
              "Hostname (per-device override available)",
            )}
          >
            <Input
              value={baseline.hostname || ""}
              onChange={(e) =>
                setTarget({
                  baseline: {
                    ...baseline,
                    hostname: e.target.value || undefined,
                  },
                })
              }
            />
          </Field>
          <Field label={w("时区", "Timezone")}>
            <Input
              value={baseline.timezone || ""}
              onChange={(e) =>
                setTarget({
                  baseline: {
                    ...baseline,
                    timezone: e.target.value || undefined,
                  },
                })
              }
              placeholder="Asia/Shanghai"
            />
          </Field>
          <Field label={w("DNS 服务器", "DNS servers")}>
            <Input
              value={baseline.dns_servers?.join(", ") || ""}
              onChange={(e) =>
                setTarget({
                  baseline: { ...baseline, dns_servers: words(e.target.value) },
                })
              }
              placeholder="192.0.2.53"
            />
          </Field>
          <Field label={w("NTP 服务器", "NTP servers")}>
            <Input
              value={baseline.ntp_servers?.join(", ") || ""}
              onChange={(e) =>
                setTarget({
                  baseline: { ...baseline, ntp_servers: words(e.target.value) },
                })
              }
            />
          </Field>
        </div>
      )}
      {domain === "port" && (
        <PortSettings value={defaults} onChange={setDefaults} w={w} />
      )}
      {domain === "routing" && (
        <div className="space-y-4">
          <div className="grid gap-4 sm:grid-cols-2">
            <Field label="VRF">
              <Input
                value={routing.vrf}
                onChange={(e) =>
                  setTarget({ routing: { ...routing, vrf: e.target.value } })
                }
              />
            </Field>
            <Field label={w("本地 ASN", "Local ASN")}>
              <Input
                type="number"
                value={routing.local_asn || ""}
                onChange={(e) =>
                  setTarget({
                    routing: { ...routing, local_asn: Number(e.target.value) },
                  })
                }
              />
            </Field>
            <Field label="Router ID">
              <Input
                value={routing.router_id}
                onChange={(e) =>
                  setTarget({
                    routing: { ...routing, router_id: e.target.value },
                  })
                }
                placeholder="192.0.2.1"
              />
            </Field>
            <Field label={w("ECMP 路径数（选填）", "ECMP paths (optional)")}>
              <Input
                type="number"
                value={routing.ecmp_paths || ""}
                onChange={(e) =>
                  setTarget({
                    routing: {
                      ...routing,
                      ecmp_paths: e.target.value
                        ? Number(e.target.value)
                        : undefined,
                    },
                  })
                }
              />
            </Field>
          </div>
          <div className="space-y-3 rounded-lg border p-3">
            <div className="flex items-center justify-between">
              <Label>{w("BFD 配置（选填）", "BFD profiles (optional)")}</Label>
              <Button
                size="sm"
                variant="outline"
                onClick={() =>
                  setTarget({
                    routing: {
                      ...routing,
                      bfd_profiles: [
                        ...(routing.bfd_profiles || []),
                        {
                          name: "",
                          detect_multiplier: 3,
                          min_tx_interval_ms: 300,
                          min_rx_interval_ms: 300,
                        },
                      ],
                    },
                  })
                }
              >
                {w("新增 BFD 配置", "Add BFD profile")}
              </Button>
            </div>
            {(routing.bfd_profiles || []).map((profile, index) => (
              <div key={index} className="grid gap-3 sm:grid-cols-2">
                {(
                  [
                    ["name", w("配置名称", "Profile name")],
                    ["detect_multiplier", w("检测倍数", "Detect multiplier")],
                    [
                      "min_tx_interval_ms",
                      w("发送间隔（ms）", "Transmit interval (ms)"),
                    ],
                    [
                      "min_rx_interval_ms",
                      w("接收间隔（ms）", "Receive interval (ms)"),
                    ],
                  ] as const
                ).map(([key, label]) => (
                  <Field key={key} label={label}>
                    <Input
                      type={key === "name" ? "text" : "number"}
                      value={profile[key]}
                      onChange={(e) =>
                        setTarget({
                          routing: {
                            ...routing,
                            bfd_profiles: routing.bfd_profiles!.map(
                              (item, i) =>
                                i === index
                                  ? {
                                      ...item,
                                      [key]:
                                        key === "name"
                                          ? e.target.value
                                          : Number(e.target.value),
                                    }
                                  : item,
                            ),
                          },
                        })
                      }
                    />
                  </Field>
                ))}
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() =>
                    setTarget({
                      routing: {
                        ...routing,
                        bfd_profiles: routing.bfd_profiles!.filter(
                          (_, i) => i !== index,
                        ),
                      },
                    })
                  }
                >
                  {w("移除此配置", "Remove profile")}
                </Button>
              </div>
            ))}
          </div>
          <div className="flex items-center justify-between">
            <Label>{w("明确的 BGP 邻居", "Explicit BGP peers")}</Label>
            <Button
              size="sm"
              variant="outline"
              onClick={() =>
                setTarget({
                  routing: {
                    ...routing,
                    peers: [...routing.peers, { peer: "", remote_asn: 0 }],
                  },
                })
              }
            >
              <Plus className="size-3.5" />
              {w("新增邻居", "Add peer")}
            </Button>
          </div>
          {routing.peers.map((peer, index) => (
            <div
              key={index}
              className="grid gap-3 rounded-lg border p-3 sm:grid-cols-2"
            >
              <Input
                aria-label={w("邻居地址或接口", "Peer address or interface")}
                placeholder={w(
                  "邻居 IP 或 unnumbered 接口",
                  "Peer IP or unnumbered interface",
                )}
                value={peer.peer}
                onChange={(e) =>
                  setTarget({
                    routing: {
                      ...routing,
                      peers: routing.peers.map((v, i) =>
                        i === index ? { ...v, peer: e.target.value } : v,
                      ),
                    },
                  })
                }
              />
              <Input
                aria-label={w("对端 ASN", "Remote ASN")}
                placeholder="Remote ASN"
                type="number"
                value={peer.remote_asn || ""}
                onChange={(e) =>
                  setTarget({
                    routing: {
                      ...routing,
                      peers: routing.peers.map((v, i) =>
                        i === index
                          ? { ...v, remote_asn: Number(e.target.value) }
                          : v,
                      ),
                    },
                  })
                }
              />
              <Input
                aria-label="BFD Profile"
                placeholder={w(
                  "BFD Profile（选填，必须现场已存在）",
                  "BFD profile (optional; must exist on device)",
                )}
                value={peer.bfd_profile || ""}
                onChange={(e) =>
                  setTarget({
                    routing: {
                      ...routing,
                      peers: routing.peers.map((v, i) =>
                        i === index
                          ? {
                              ...v,
                              bfd_profile: e.target.value || undefined,
                              bfd: e.target.value ? true : undefined,
                            }
                          : v,
                      ),
                    },
                  })
                }
              />
              <Button
                size="sm"
                variant="ghost"
                onClick={() =>
                  setTarget({
                    routing: {
                      ...routing,
                      peers: routing.peers.filter((_, i) => i !== index),
                    },
                  })
                }
              >
                {w("移除邻居", "Remove peer")}
              </Button>
            </div>
          ))}
        </div>
      )}
      {domain === "roce" && (
        <div className="space-y-4 rounded-lg border p-4">
          <Label>RoCE Mode</Label>
          <Select
            value={roce.mode}
            onValueChange={(v) =>
              setTarget({
                roce: {
                  ...roce,
                  mode: v as NonNullable<Config["roce"]>["mode"],
                },
              })
            }
          >
            <SelectTrigger aria-label="RoCE mode">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="lossless">Lossless · PFC + ECN</SelectItem>
              <SelectItem value="lossless-single-ipool">
                Lossless · Single shared ingress pool
              </SelectItem>
              <SelectItem value="lossy">Lossy · ECN</SelectItem>
            </SelectContent>
          </Select>
          <p className="text-xs leading-5 text-muted-foreground">
            {w(
              "由 NVUE 按型号 ASIC 生成配置；核查实际 PFC、ECN、队列映射和 Buffer，不把模式启用等同于端到端性能通过。",
              "NVUE derives configuration for the model ASIC. Verify actual PFC, ECN, queue mappings and buffers; mode enablement is not end-to-end performance acceptance.",
            )}
          </p>
        </div>
      )}
      <div className="space-y-2">
        <Label htmlFor="fabric-profile-note">
          {w("变更说明", "Change note")}
        </Label>
        <Textarea
          id="fabric-profile-note"
          value={note}
          onChange={(e) => setNote(e.target.value)}
        />
      </div>
      <ErrorNotice error={save.error} />
      <Button
        className="w-full"
        disabled={
          save.isPending ||
          !name.trim() ||
          !note.trim() ||
          (domain === "roce" && !models.length)
        }
        onClick={() => save.mutate()}
      >
        {save.isPending && <Loader2 className="size-4 animate-spin" />}
        {w("保存草稿版本", "Save draft revision")}
      </Button>
    </div>
  );
}
function PortSettings({
  value,
  onChange,
  w,
}: {
  value: S["FabricPortSettings"];
  onChange: (v: S["FabricPortSettings"]) => void;
  w: W;
}) {
  const pick = (
    key: "admin_state" | "speed" | "fec" | "breakout",
    choices: string[],
    label: string,
  ) => (
    <div className="space-y-2">
      <Label>{label}</Label>
      <Select
        value={value[key] || "keep"}
        onValueChange={(v) =>
          onChange({ ...value, [key]: v === "keep" ? undefined : v })
        }
      >
        <SelectTrigger aria-label={label}>
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="keep">{w("保持原值", "Keep existing")}</SelectItem>
          {choices.map((v) => (
            <SelectItem key={v} value={v}>
              {v}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  );
  return (
    <div className="grid gap-4 sm:grid-cols-2">
      {pick("admin_state", ["up", "down"], w("管理状态", "Admin state"))}
      {pick(
        "speed",
        ["auto", "10G", "25G", "40G", "50G", "100G", "200G", "400G", "800G"],
        w("端口速率", "Port speed"),
      )}
      {pick("fec", ["auto", "off", "rs", "baser"], "FEC")}
      {pick("breakout", ["disabled", "2x", "4x", "8x"], "Breakout")}
      <Field label="MTU">
        <Input
          type="number"
          min={576}
          max={9216}
          value={value.mtu || ""}
          onChange={(e) =>
            onChange({
              ...value,
              mtu: e.target.value ? Number(e.target.value) : undefined,
            })
          }
        />
      </Field>
      <Field label={w("接口描述", "Interface description")}>
        <Input
          value={value.description || ""}
          onChange={(e) =>
            onChange({ ...value, description: e.target.value || undefined })
          }
        />
      </Field>
    </div>
  );
}
function PrepareChange({
  profile,
  planRevision,
  workspace,
  selected,
  devices,
  queryKey,
  w,
  onCreated,
}: {
  profile: Profile;
  planRevision: number;
  workspace: S["FabricWorkspace"];
  selected: string[];
  devices: S["CmdbAsset"][];
  w: W;
  onCreated: (id: string) => void;
  queryKey: unknown[];
}) {
  const prepared = usePreparationParameters(workspace, selected, queryKey);
  const connection = (id: string) =>
    connections[id] ?? {
      host: prepared.data?.[id]?.management_host || "",
      username: prepared.data?.[id]?.ssh_username || "cumulus",
      port: prepared.data?.[id]?.ssh_port ?? 22,
      portIds: [] as string[],
    };
  const [secret, setSecret] = useState("KEEL_SSH_PRIVATE_KEY");
  const [connections, setConnections] = useState<
    Record<
      string,
      {
        host: string;
        port: number;
        username: string;
        hostname?: string;
        portIds: string[];
      }
    >
  >({});
  const [portsFor, setPortsFor] = useState("");
  const [draftIds, setDraftIds] = useState<string[]>([]);
  const ports = useInfiniteQuery({
    queryKey: [
      ...queryKey,
      "configuration-port-selection",
      portsFor,
      "observed",
    ],
    enabled: !!portsFor,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/cmdb/assets/{assetId}/ports", {
          signal,
          params: {
            path: { assetId: portsFor },
            query: { fact_state: "observed", cursor: pageParam, limit: 50 },
          },
        })
        .then(unwrap),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    retry: false,
  });
  const update = (id: string, v: Partial<(typeof connections)[string]>) =>
    setConnections((p) => ({
      ...p,
      [id]: {
        ...(p[id] ?? connection(id)),
        ...v,
      },
    }));
  const background = useFabricBackgroundTask(
    "configuration_preview",
    workspace,
    queryKey,
    (task) => {
      const input = task.request?.configuration;
      return (
        input?.profile_id === profile.profile_id &&
        input.profile_revision === profile.revision &&
        JSON.stringify(input.targets.map((t) => t.asset_id).sort()) ===
          JSON.stringify([...selected].sort())
      );
    },
  );
  const create = {
    isPending: background.running,
    error: background.error,
    mutate: () =>
      background.start({
        configuration: {
          profile_id: profile.profile_id,
          profile_revision: profile.revision,
          workspace_revision: workspace.revision,
          plan_revision: planRevision,
          ssh_private_key_secret: secret,
          targets: selected.map((id) => ({
            asset_id: id,
            host: connection(id).host,
            port: connection(id).port,
            username: connection(id).username,
            ...(profile.domain === "port"
              ? { port_ids: connections[id]?.portIds || [] }
              : {}),
            ...(profile.domain === "baseline" && connections[id]?.hostname
              ? {
                  configuration: {
                    baseline: {
                      ...profile.target.baseline,
                      hostname: connections[id].hostname,
                    },
                  },
                }
              : {}),
          })),
        },
      }),
  };
  const name = (id: string) =>
    devices.find((d) => d.ci_id === id)?.display_name ||
    prepared.data?.[id]?.display_name ||
    id;
  return (
    <div className="mt-6 space-y-5">
      {!selected.length ? (
        <div className="rounded-lg border border-dashed p-6 text-sm text-muted-foreground">
          {w(
            "请先在实施设备中选择目标设备。",
            "Select target devices in Implementation first.",
          )}
        </div>
      ) : (
        <>
          <ErrorNotice error={prepared.error} />
          <Field label={w("部署凭据引用", "Deployment credential reference")}>
            <Input value={secret} onChange={(e) => setSecret(e.target.value)} />
          </Field>
          <div className="space-y-4">
            {selected.map((id) => (
              <div key={id} className="space-y-3 rounded-lg border p-4">
                <h4 className="font-medium">{name(id)}</h4>
                <div className="grid gap-3 sm:grid-cols-[1fr_90px_130px]">
                  <Input
                    aria-label={w("管理地址", "Management host")}
                    placeholder={w("管理 IP 或 DNS", "Management IP or DNS")}
                    value={connection(id).host}
                    onChange={(e) => update(id, { host: e.target.value })}
                  />
                  <Input
                    aria-label="SSH port"
                    type="number"
                    value={connection(id).port}
                    onChange={(e) =>
                      update(id, { port: Number(e.target.value) })
                    }
                  />
                  <Input
                    aria-label="SSH username"
                    value={connection(id).username}
                    onChange={(e) => update(id, { username: e.target.value })}
                  />
                </div>
                {profile.domain === "baseline" && (
                  <Input
                    aria-label={w(
                      "本设备主机名覆盖",
                      "Device hostname override",
                    )}
                    placeholder={w(
                      "本设备主机名（选填）",
                      "Device hostname override (optional)",
                    )}
                    value={connections[id]?.hostname || ""}
                    onChange={(e) => update(id, { hostname: e.target.value })}
                  />
                )}{" "}
                {profile.domain === "port" && (
                  <>
                    <Button
                      size="sm"
                      variant="outline"
                      onClick={() => {
                        setPortsFor(portsFor === id ? "" : id);
                        setDraftIds(connections[id]?.portIds || []);
                      }}
                    >
                      {w("选择登记端口", "Select registered ports")} ·{" "}
                      {connections[id]?.portIds.length || 0}
                    </Button>
                    {portsFor === id && (
                      <div className="space-y-3 rounded-md bg-muted/30 p-3">
                        <ErrorNotice error={ports.error} />
                        <div className="max-h-52 space-y-1 overflow-auto">
                          {ports.data?.pages
                            .flatMap((p) => p.items)
                            .map((port) => (
                              <label
                                key={port.ci_id}
                                className="flex items-center gap-3 rounded px-2 py-1.5 text-sm hover:bg-muted"
                              >
                                <Checkbox
                                  checked={draftIds.includes(port.ci_id)}
                                  onCheckedChange={(checked) =>
                                    setDraftIds((p) =>
                                      checked
                                        ? [...p, port.ci_id]
                                        : p.filter((id) => id !== port.ci_id),
                                    )
                                  }
                                />
                                {port.name}
                                <span className="ml-auto text-xs text-muted-foreground">
                                  {port.port_kind}
                                </span>
                              </label>
                            ))}
                        </div>
                        <div className="flex justify-between">
                          {ports.hasNextPage ? (
                            <Button
                              variant="ghost"
                              size="sm"
                              onClick={() => void ports.fetchNextPage()}
                            >
                              {w("更多端口", "More ports")}
                            </Button>
                          ) : (
                            <span />
                          )}
                          <Button
                            size="sm"
                            onClick={() => {
                              update(id, { portIds: draftIds });
                              setPortsFor("");
                            }}
                          >
                            {w("使用所选端口", "Use selected ports")}
                          </Button>
                        </div>
                      </div>
                    )}
                  </>
                )}
              </div>
            ))}
          </div>
          <ErrorNotice error={create.error} />
          {background.task?.state === "failed" && (
            <p role="alert" className="text-sm text-destructive">
              {background.task.message}
            </p>
          )}
          {background.task?.changeset_id && (
            <Button
              variant="outline"
              onClick={() => onCreated(background.task!.changeset_id!)}
            >
              {w("查看核查结果", "View review result")}
            </Button>
          )}
          {background.running && (
            <p role="status" className="text-sm text-muted-foreground">
              {w(
                "配置差异核查正在后台执行，离开此页不会中断。",
                "Configuration review continues after leaving this page.",
              )}
            </p>
          )}

          <Button
            className="w-full"
            disabled={
              create.isPending ||
              !secret.trim() ||
              selected.some(
                (id) =>
                  !connection(id).host?.trim() ||
                  (profile.domain === "port" &&
                    !connections[id]?.portIds.length),
              )
            }
            onClick={() => create.mutate()}
          >
            {create.isPending && <Loader2 className="size-4 animate-spin" />}
            {w(
              "生成设备差异与命令预览",
              "Prepare device differences & commands",
            )}
          </Button>
        </>
      )}
    </div>
  );
}
