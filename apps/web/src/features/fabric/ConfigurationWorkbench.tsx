import { useState, useEffect, useRef, useMemo } from "react";
import type { editor as MonacoEditor } from "monaco-editor";
import { commandModules, type CommandModule } from "./commandModules";
import "./configuration.css";
import {
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import {
  Link,
  useSearchParams,
  projectFromURL,
  useNavigate,
  useLocation,
} from "@/routing";
import { useEngineering } from "../project/context";
import { useSession } from "../auth/session";
import { ErrorNotice, DateValue } from "../admin/common";
import { CodeEditor } from "../flows/CodeEditor";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
} from "@keel/ui/components/dropdown-menu";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@keel/ui/components/dialog";
import { Checkbox } from "@keel/ui/components/checkbox";
import {
  FileCode2,
  Ellipsis,
  SlidersHorizontal,
  Save,
  Sparkles,
  Loader2,
  RefreshCw,
  ShieldCheck,
  Terminal,
  Plus,
  ArrowRight,
} from "lucide-react";
import { ProfileForm, PrepareChange, TargetResult } from "./Configuration";
import {
  configurationFields,
  planDomainNames,
  type W,
} from "./planPresentation";
import { useFabricBackgroundTask } from "./background";
import { fabricDestination, fabricDeviceDestination } from "./navigation";
import { Delivery } from "./Delivery";
import { ConfigurationStart } from "./ConfigurationStart";
import { TaskState } from "./TaskRecords";
type S = components["schemas"];
export type ConfigurationProps = {
  plan?: S["FabricPlan"];
  planRevision: number;
  workspace: S["FabricWorkspace"];
  selected: string[];
  devices: S["CmdbAsset"][];
  queryKey: unknown[];
};
type Props = ConfigurationProps;
const readbackTask = "fabric.switch_configure.v1";
const targetLabels: Record<string, [string, string]> = {
  ready: ["待配置", "Needs configuration"],
  unchanged: ["与目标一致", "Matches target"],
  missing_information: ["需补信息", "Missing input"],
  unsupported: ["暂不适用", "Unsupported"],
  pending: ["执行中", "Executing"],
  applied: ["已核对配置", "Configuration verified"],
  failed: ["需处理", "Needs attention"],
  conflict: ["信息冲突", "Conflict"],
};
const quote = (value: string) =>
  /^[a-zA-Z0-9_./:=,@+%-]+$/.test(value)
    ? value
    : `'${value.replaceAll("'", "'\\''")}'`;
function suggestedScript(target: S["FabricConfigTarget"]) {
  const rows = target.commands.map((c) => c.map(quote).join(" "));
  if (
    rows.length &&
    !target.commands.some((c) => c[1] === "config" && c[2] === "apply")
  )
    rows.push("nv config apply --assume-yes");
  return rows.join("\n");
}
export function ConfigurationWorkbench(props: Props) {
  const { i18n } = useTranslation();
  const w: W = (z, e) => (i18n.language.startsWith("en") ? e : z);
  const [params] = useSearchParams();
  const navigate = useNavigate();
  const location = useLocation();
  const id = params.get("changeset");
  const requestedView = location.pathname.endsWith("/results")
    ? "results"
    : params.get("configuration_view");
  const view =
    requestedView === "generate" ||
    requestedView === "configure" ||
    requestedView === "results"
      ? requestedView
      : params.get("config_tab") === "execution"
        ? "results"
        : id
          ? "configure"
          : "generate";
  const setView = (value: string) => {
    const query = new URLSearchParams(params);
    query.set("configuration_view", value);
    query.delete("config_tab");
    navigate(fabricDestination("configuration", query));
  };
  const [deliveryOpen, setDeliveryOpen] = useState(false);
  const { session: draftSession } = useSession();
  const draftKey = `fabric-command-drafts:${draftSession?.user.user_id}:${props.workspace.project_id}:${props.workspace.deployment_id || ""}:${props.workspace.revision}`;
  const [draftsByChange, setDraftsByChange] = useState<
    Record<string, Record<string, string>>
  >(() => {
    try {
      return JSON.parse(sessionStorage.getItem(draftKey) || "{}");
    } catch {
      return {};
    }
  });
  useEffect(() => {
    try {
      if (Object.keys(draftsByChange).length)
        sessionStorage.setItem(draftKey, JSON.stringify(draftsByChange));
      else sessionStorage.removeItem(draftKey);
    } catch {
      /* 保留当前页面内的编辑。 */
    }
  }, [draftKey, draftsByChange]);
  const [historyOpen, setHistoryOpen] = useState(false);
  const history = useInfiniteQuery({
    queryKey: [...props.queryKey, "configuration-artifacts"],
    enabled: historyOpen,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/fabric/configuration/changesets", {
          signal,
          params: { query: { limit: 25, cursor: pageParam } },
        })
        .then(unwrap),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    retry: false,
  });
  const [profilesOpen, setProfilesOpen] = useState(false);
  const [profileEdit, setProfileEdit] = useState<
    S["FabricConfigProfile"] | "new" | null
  >(null);
  const [manualProfile, setManualProfile] = useState<
    S["FabricConfigProfile"] | null
  >(null);
  const engineering = useEngineering();
  const canWrite = !!engineering.data?.permissions.includes("fabric.configure");
  const profiles = useInfiniteQuery({
    queryKey: [...props.queryKey, "configuration-profiles"],
    enabled: profilesOpen,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/fabric/configuration/profiles", {
          signal,
          params: { query: { cursor: pageParam, limit: 30, status: "all" } },
        })
        .then(unwrap),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
  });
  const openChange = (value: string) => {
    const query = new URLSearchParams(params);
    query.set("changeset", value);
    query.set(
      "configuration_view",
      view === "results" ? "results" : "configure",
    );
    query.delete("config_asset");
    query.delete("config_tab");
    navigate(fabricDestination("configuration", query));
  };
  return (
    <div className="space-y-4">
      <div className="flex justify-end">
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button
              variant="ghost"
              size="icon"
              aria-label={w("更多操作", "More actions")}
            >
              <Ellipsis className="size-4" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem onSelect={() => setView("generate")}>
              {w("重新生成命令", "Regenerate commands")}
            </DropdownMenuItem>
            {canWrite && (
              <DropdownMenuItem onSelect={() => setProfilesOpen(true)}>
                <SlidersHorizontal className="size-4" />
                {w("复用模板", "Reusable templates")}
              </DropdownMenuItem>
            )}
            <DropdownMenuItem onSelect={() => setHistoryOpen(true)}>
              {w("历史配置", "Configuration history")}
            </DropdownMenuItem>
            <DropdownMenuItem onSelect={() => setDeliveryOpen(true)}>
              <ShieldCheck className="size-4" />
              {w("完成与交付", "Completion & delivery")}
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
      <ConfigurationStart
        {...props}
        view={view}
        activeId={id}
        onOpen={openChange}
        w={w}
      />
      {id ? (
        <div hidden={view === "generate"}>
          <ChangeWorkbench
            view={view === "results" ? "results" : "configure"}
            onResults={() => setView("results")}
            key={id}
            {...props}
            id={id}
            w={w}
            drafts={draftsByChange[id] || {}}
            onDraft={(asset, value) =>
              setDraftsByChange((current) => {
                const next = { ...current[id] };
                if (value === undefined) delete next[asset];
                else next[asset] = value;
                return { ...current, [id]: next };
              })
            }
          />
        </div>
      ) : view !== "generate" ? (
        <div className="grid min-h-[580px] overflow-hidden rounded-xl border bg-card lg:grid-cols-[280px_minmax(0,1fr)] xl:grid-cols-[320px_minmax(0,1fr)]">
          <aside className="border-b bg-muted/15 p-4 lg:border-r lg:border-b-0">
            <h3 className="text-sm font-semibold">
              {w("目标设备", "Target devices")}
            </h3>
            <p className="mt-4 text-sm text-muted-foreground">
              {w(
                "生成设备命令后查看实施目标。",
                "Generate device commands to view implementation targets.",
              )}
            </p>
          </aside>
          <main className="min-w-0 p-5">
            <h3 className="font-medium">
              {view === "results"
                ? w("实施结果", "Implementation results")
                : w("设备配置", "Device configuration")}
            </h3>
            <div className="mt-4 flex min-h-80 flex-col items-center justify-center rounded-lg border border-dashed p-6 text-center">
              <Terminal className="mb-3 size-6 text-muted-foreground" />
              <p className="text-sm font-medium">
                {w("尚未选择配置", "No configuration selected")}
              </p>
              <p className="mt-2 max-w-md text-sm text-muted-foreground">
                {w(
                  "请先生成设备命令，或从历史配置中选择。",
                  "Generate the device configuration first.",
                )}
              </p>
            </div>
          </main>
        </div>
      ) : null}
      <Sheet open={historyOpen} onOpenChange={setHistoryOpen}>
        <SheetContent className="overflow-y-auto sm:max-w-xl">
          <SheetHeader>
            <SheetTitle>{w("历史配置", "Configuration history")}</SheetTitle>
            <SheetDescription>
              {w(
                "查看当前项目已生成的配置",
                "Configurations generated for this project",
              )}
            </SheetDescription>
          </SheetHeader>
          <div className="space-y-3 p-6">
            <ErrorNotice error={history.error} />
            {history.isPending && (
              <p className="text-sm text-muted-foreground">
                {w("加载中…", "Loading…")}
              </p>
            )}
            {history.data?.pages
              .flatMap((page) => page.items)
              .map((change) => (
                <Button
                  key={change.changeset_id}
                  variant="outline"
                  className="h-auto w-full justify-between p-4 text-left"
                  onClick={() => {
                    openChange(change.changeset_id);
                    setHistoryOpen(false);
                  }}
                >
                  <span className="whitespace-normal">
                    {change.profile_name} · Plan r{change.plan_revision}
                    <span className="mt-1 block text-xs text-muted-foreground">
                      <DateValue value={change.created_at} /> ·{" "}
                      {change.target_count}
                      {w(" 台", " devices")}
                    </span>
                  </span>
                  <span className="ml-3 text-xs text-muted-foreground">
                    {w(
                      ...(
                        {
                          preview: ["待确认", "Draft"],
                          approved: ["已审阅", "Reviewed"],
                          submitted: ["已提交", "Submitted"],
                          verified: ["已核查", "Verified"],
                          needs_attention: ["待处理", "Needs attention"],
                        } satisfies Record<
                          S["FabricChangeSetSummary"]["state"],
                          [string, string]
                        >
                      )[change.state],
                    )}
                  </span>
                </Button>
              ))}
            {history.data &&
              !history.data.pages.some((p) => p.items.length) && (
                <p className="text-sm text-muted-foreground">
                  {w("暂无配置", "No configurations")}
                </p>
              )}
            {history.hasNextPage && (
              <Button
                variant="outline"
                disabled={history.isFetchingNextPage}
                onClick={() => history.fetchNextPage()}
              >
                {w("加载更多", "Load more")}
              </Button>
            )}
          </div>
        </SheetContent>
      </Sheet>
      <Sheet open={deliveryOpen} onOpenChange={setDeliveryOpen}>
        <SheetContent className="overflow-y-auto sm:max-w-6xl">
          <SheetHeader>
            <SheetTitle>{w("完成与交付", "Completion & delivery")}</SheetTitle>
            <SheetDescription>
              {w(
                "核查实施结果并生成正式交付记录。",
                "Review implementation outcomes and create the delivery record.",
              )}
            </SheetDescription>
          </SheetHeader>
          <div className="mt-5">
            <Delivery
              workspace={props.workspace}
              planRevision={props.planRevision}
              selected={props.selected}
              queryKey={props.queryKey}
            />
          </div>
        </SheetContent>
      </Sheet>
      <Sheet open={profilesOpen} onOpenChange={setProfilesOpen}>
        <SheetContent className="overflow-y-auto sm:max-w-2xl">
          <SheetHeader>
            <SheetTitle>
              {w("复用配置模板", "Reusable configuration templates")}
            </SheetTitle>
            <SheetDescription>
              {w(
                "规划中已确认的配置自动参与生成。这里仅用于维护模板或明确选择替代配置。",
                "Confirmed plan settings are used automatically. Maintain templates or explicitly choose an alternative here.",
              )}
            </SheetDescription>
          </SheetHeader>
          <div className="mt-5 space-y-4">
            <Button
              variant="outline"
              size="sm"
              onClick={() => {
                setProfileEdit("new");
                setManualProfile(null);
              }}
            >
              <Plus className="size-4" />
              {w("新建模板", "New template")}
            </Button>
            <ErrorNotice error={profiles.error} />
            {profileEdit ? (
              <ProfileForm
                key={profileEdit === "new" ? "new" : profileEdit.profile_id}
                initial={profileEdit === "new" ? undefined : profileEdit}
                w={w}
                onSaved={() => {
                  setProfileEdit(null);
                  void profiles.refetch();
                }}
              />
            ) : manualProfile ? (
              <>
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() => setManualProfile(null)}
                >
                  {w("返回模板", "Back to templates")}
                </Button>
                <p className="text-sm font-medium">
                  {manualProfile.name} · r{manualProfile.revision} ·{" "}
                  {props.selected.length}
                  {w(" 台已勾选设备", " selected devices")}
                </p>
                <PrepareChange
                  key={manualProfile.profile_id + ":" + manualProfile.revision}
                  compact
                  profile={manualProfile}
                  workspace={props.workspace}
                  planRevision={props.planRevision}
                  selected={props.selected}
                  devices={props.devices}
                  queryKey={props.queryKey}
                  w={w}
                  onCreated={(value) => {
                    setProfilesOpen(false);
                    openChange(value);
                  }}
                />
              </>
            ) : (
              profiles.data?.pages
                .flatMap((p) => p.items)
                .map((p) => (
                  <div
                    key={p.profile_id}
                    className="flex items-center justify-between gap-3 rounded-lg border p-4"
                  >
                    <div>
                      <p className="text-sm font-medium">
                        {p.name} · r{p.revision}
                      </p>
                      <p className="mt-1 text-xs text-muted-foreground">
                        {w(...planDomainNames[p.domain])} · {p.status}
                      </p>
                    </div>
                    <div className="flex gap-2">
                      <Button
                        size="sm"
                        variant="ghost"
                        onClick={() => setProfileEdit(p)}
                      >
                        {w("编辑", "Edit")}
                      </Button>
                      <Button
                        size="sm"
                        variant="outline"
                        disabled={p.status !== "published"}
                        onClick={() => setManualProfile(p)}
                      >
                        {w("为所选设备使用", "Use for selected devices")}
                      </Button>
                    </div>
                  </div>
                ))
            )}
            {!profileEdit && !manualProfile && profiles.hasNextPage && (
              <Button variant="ghost" onClick={() => profiles.fetchNextPage()}>
                {w("更多模板", "More templates")}
              </Button>
            )}
          </div>
        </SheetContent>
      </Sheet>
    </div>
  );
}
function ChangeWorkbench({
  id,
  w,
  drafts,
  onDraft,
  view,
  onResults,
  ...props
}: Props & {
  id: string;
  w: W;
  drafts: Record<string, string>;
  view: "configure" | "results";
  onResults: () => void;
  onDraft: (asset: string, value?: string) => void;
}) {
  const [params, setParams] = useSearchParams();
  const cache = useQueryClient();
  const key = [...props.queryKey, "configuration-workbench", id];
  const engineering = useEngineering();
  const may = (p: string) => !!engineering.data?.permissions.includes(p);
  const { session } = useSession();
  const listKey = `fabric-command-list:${key.join(":")}`;
  const [restoredList] = useState(() => {
    try {
      return JSON.parse(sessionStorage.getItem(listKey) || "{}") as {
        filter?: string;
        q?: string;
        cursors?: (string | undefined)[];
        batchIds?: string[];
      };
    } catch {
      return {};
    }
  });
  const [filter, setFilter] = useState(restoredList.filter || "all");
  const [q, setQ] = useState(restoredList.q || "");
  const [cursors, setCursors] = useState<(string | undefined)[]>(
    restoredList.cursors?.map((v) => v || undefined) || [undefined],
  );
  const cursor = cursors[cursors.length - 1];
  const [reviewOpen, setReviewOpen] = useState(false);
  const [reviewConfirmed, setReviewConfirmed] = useState(false);
  const [setup, setSetup] = useState(false);
  const [batchIds, setBatchIds] = useState<string[]>(
    restoredList.batchIds || [],
  );
  useEffect(() => {
    try {
      sessionStorage.setItem(
        listKey,
        JSON.stringify({ filter, q, cursors, batchIds }),
      );
    } catch {
      /* 当前页面仍可正常筛选和编辑。 */
    }
  }, [listKey, filter, q, cursors, batchIds]);
  const summary = useQuery({
    queryKey: [...key, "summary"],
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/configuration/changesets/{changeset_id}", {
          signal,
          params: {
            path: { changeset_id: id },
            query: { include_targets: false },
          },
        })
        .then(unwrap),
    refetchInterval: (q) =>
      q.state.data?.state === "submitted" ||
      q.state.data?.dry_run_batches.some((b) =>
        ["queued", "running"].includes(b.state),
      )
        ? 2500
        : false,
    retry: false,
  });
  const targets = useQuery({
    queryKey: [...key, "targets", filter, q, cursor],
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/configuration/changesets/{changeset_id}/targets", {
          signal,
          params: {
            path: { changeset_id: id },
            query: {
              status:
                filter === "all"
                  ? undefined
                  : (filter as S["FabricConfigTarget"]["status"]),
              q: q || undefined,
              cursor,
              limit: 40,
            },
          },
        })
        .then(unwrap),
    refetchInterval:
      summary.data?.state === "submitted" ||
      summary.data?.dry_run_batches.some((b) =>
        ["queued", "running"].includes(b.state),
      )
        ? 2500
        : false,
    retry: false,
  });
  const review = useQuery({
    queryKey: [...key, "commands"],
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/configuration/changesets/{changeset_id}/commands", {
          signal,
          params: { path: { changeset_id: id } },
        })
        .then(unwrap),
    retry: false,
  });
  const [launchCredential, setLaunchCredential] = useState("");
  const launchOptions = useQuery({
    queryKey: [...key, "launch-execution-profiles"],
    enabled: reviewOpen && may("fabric.deploy"),
    queryFn: ({ signal }) =>
      api
        .GET("/flows/script-batches/options", {
          signal,
          params: { header: { "X-Project-ID": props.workspace.project_id } },
        })
        .then(unwrap),
    retry: false,
  });
  const availableProfiles = launchOptions.data?.profiles ?? [];
  const launchProfile =
    availableProfiles.find((p) => p.credential_ref === launchCredential) ??
    (availableProfiles.length === 1
      ? availableProfiles[0]
      : availableProfiles.find(
          (p) => p.credential_ref === summary.data?.credential_reference,
        ));
  const selectedForExecution = new Set(batchIds);
  const reviewedTargets = (review.data?.target_asset_ids ?? []).filter(
    (id) => selectedForExecution.size === 0 || selectedForExecution.has(id),
  );
  const selected = params.get("config_asset");
  const target =
    targets.data?.items.find((t) => t.asset_id === selected) ||
    (!selected ? targets.data?.items[0] : undefined);
  const change = summary.data;
  const refresh = () => cache.invalidateQueries({ queryKey: key });
  const transition = useMutation({
    mutationFn: (
      action: "approve" | "launch" | "dry-run" | "retry-results",
    ) => {
      const body: S["FabricChangeSetTransition"] = {
        expected_state: change!.state,
        command_revision: review.data?.revision,
        command_digest: review.data?.digest,
        target_asset_ids: action === "launch" ? reviewedTargets : undefined,
        credential_ref:
          action === "launch" ? launchProfile?.credential_ref : undefined,
      };
      const options = {
        params: { path: { changeset_id: id }, header: csrfHeaders() },
        body,
      };
      if (action === "approve")
        return api
          .POST(
            "/fabric/configuration/changesets/{changeset_id}/approve",
            options,
          )
          .then(unwrap);
      if (action === "launch")
        return api
          .POST(
            "/fabric/configuration/changesets/{changeset_id}/launch",
            options,
          )
          .then(unwrap);
      if (action === "dry-run")
        return api
          .POST(
            "/fabric/configuration/changesets/{changeset_id}/dry-run",
            options,
          )
          .then(unwrap);
      return api
        .POST(
          "/fabric/configuration/changesets/{changeset_id}/reconcile",
          options,
        )
        .then(unwrap);
    },
    onSuccess: (_value, action) => {
      setReviewOpen(false);
      if (
        action === "launch" ||
        action === "dry-run" ||
        action === "retry-results"
      )
        onResults();
      void refresh();
    },
  });

  const saveGenerated = useMutation({
    mutationFn: () =>
      api
        .PUT("/fabric/configuration/changesets/{changeset_id}/commands", {
          params: { path: { changeset_id: id }, header: csrfHeaders() },
          body: {
            expected_revision: review.data!.revision,
            targets: [],
            use_generated: true,
            generated_target_ids: batchIds.length ? batchIds : undefined,
          },
        })
        .then(unwrap),
    onSuccess: () => {
      void refresh();
    },
  });
  const mutable = change?.state === "preview" || change?.state === "approved";
  const selectTarget = (v: string) =>
    setParams((p) => {
      p.set("config_asset", v);
      return p;
    });
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <div>
            <h2 className="font-semibold">
              {view === "results"
                ? w("实施结果", "Implementation results")
                : w("设备配置", "Device configuration")}
              {change && (
                <span className="ml-2 text-sm font-normal text-muted-foreground">
                  {change.target_count}
                  {w(" 台设备", " devices")}
                </span>
              )}
            </h2>
            <p className="mt-1 text-xs text-muted-foreground">
              {w("规划", "Plan")} r{change?.plan_revision} ·{" "}
              {w("已保存配置", "Saved configuration")} r
              {review.data?.revision ?? 0}
            </p>
          </div>
          {change && <TaskState state={change.state} />}
        </div>
        <div className="flex flex-wrap gap-2">
          {view === "results" &&
            change?.state === "needs_attention" &&
            may("fabric.deploy") && (
              <Button
                size="sm"
                variant="outline"
                disabled={transition.isPending}
                onClick={() => transition.mutate("retry-results")}
              >
                {w("重新接收结果", "Reconcile results")}
              </Button>
            )}
          {view === "configure" && mutable && may("fabric.configure") && (
            <Button
              size="sm"
              variant="outline"
              disabled={
                !review.data ||
                !targets.data?.counts.ready ||
                (batchIds.length > 0
                  ? batchIds.every((asset) =>
                      review.data?.target_asset_ids.includes(asset),
                    )
                  : review.data?.target_asset_ids.length ===
                    change?.target_count) ||
                saveGenerated.isPending ||
                Object.keys(drafts).length > 0 ||
                transition.isPending
              }
              onClick={() => saveGenerated.mutate()}
            >
              {saveGenerated.isPending ? (
                <Loader2 className="size-4 animate-spin" />
              ) : (
                <Save className="size-4" />
              )}
              {batchIds.length
                ? w("保存所选配置", "Save selected configurations")
                : w("保存全部设备配置", "Save all device configurations")}
            </Button>
          )}
          {view === "results" && may("fabric.deploy") && (
            <Button
              size="sm"
              variant="outline"
              disabled={
                transition.isPending ||
                !change ||
                change.state === "submitted" ||
                change.dry_run_batches.some((b) =>
                  ["queued", "running"].includes(b.state),
                )
              }
              onClick={() => {
                setSetup((v) => !v);
              }}
            >
              <RefreshCw className="size-4" />
              {w("只读回采", "Read-only collection")}
            </Button>
          )}
          {view === "configure" && mutable && (
            <Button
              size="sm"
              disabled={
                (!may("fabric.deploy") && !may("fabric.approve")) ||
                !reviewedTargets.length ||
                Object.keys(drafts).length > 0 ||
                transition.isPending ||
                !!change?.dry_run_batches.some((b) =>
                  ["queued", "running"].includes(b.state),
                )
              }
              onClick={() => {
                setSetup(false);
                setReviewConfirmed(false);
                setReviewOpen(true);
              }}
            >
              <ShieldCheck className="size-4" />
              {w("确认实施", "Confirm implementation")} ·{" "}
              {reviewedTargets.length}
            </Button>
          )}
        </div>
      </div>
      {change && (
        <details className="text-xs text-muted-foreground">
          <summary className="w-fit cursor-pointer">
            {w("配置依据", "Configuration reference")}
          </summary>
          <p className="mt-2">
            {change.configuration_domains?.length
              ? change.configuration_domains
                  .map((domain) => w(...planDomainNames[domain]))
                  .join(" / ")
              : `${change.profile_name} · r${change.profile_revision}`}{" "}
            · {w("规划", "Plan")} r{change.plan_revision}
          </p>
        </details>
      )}
      {view === "configure" && saveGenerated.isSuccess && (
        <p role="status" className="rounded-lg border px-4 py-3 text-sm">
          {w("配置已保存，尚未执行。", "Configuration saved; not executed.")}
        </p>
      )}
      {view === "configure" && Object.keys(drafts).length > 0 && (
        <p role="status" className="rounded-lg border px-4 py-3 text-sm">
          {w(
            "有未保存的设备配置，请保存或撤销修改后再提交实施。",
            "Device configuration has unsaved edits. Save or discard them before submitting.",
          )}
        </p>
      )}
      <ErrorNotice
        error={
          summary.error ||
          targets.error ||
          review.error ||
          transition.error ||
          saveGenerated.error
        }
      />
      {setup && change && (
        <div className="space-y-3">
          <ReadbackSetup
            key={`${id}:${target?.asset_id || ""}`}
            id={id}
            target={target}
            change={change}
            queryKey={key}
            w={w}
            onSaved={refresh}
          />
          <div className="flex justify-end gap-2">
            <Button size="sm" variant="ghost" onClick={() => setSetup(false)}>
              {w("取消", "Cancel")}
            </Button>
            <Button
              size="sm"
              disabled={
                transition.isPending ||
                !change.credential_reference?.trim() ||
                change.state === "submitted" ||
                change.dry_run_batches.some((b) =>
                  ["queued", "running"].includes(b.state),
                )
              }
              onClick={() => {
                onResults();
                transition.mutate("dry-run", {
                  onSuccess: () => setSetup(false),
                });
              }}
            >
              {w("确认只读回采", "Confirm read-only collection")}
            </Button>
          </div>
        </div>
      )}
      <div className="grid min-h-[580px] overflow-hidden rounded-xl border bg-card lg:grid-cols-[280px_minmax(0,1fr)] xl:grid-cols-[320px_minmax(0,1fr)]">
        <aside className="border-b bg-muted/15 lg:border-r lg:border-b-0">
          <div className="space-y-3 border-b p-4">
            <div className="flex items-center justify-between">
              <h3 className="text-sm font-semibold">
                {w("目标设备", "Target devices")}
              </h3>
              <span className="text-xs text-muted-foreground">
                {targets.data?.total ?? 0}
              </span>
            </div>
            <Input
              aria-label={w("搜索设备", "Search devices")}
              placeholder={w("搜索名称或 CI ID", "Search name or CI ID")}
              value={q}
              onChange={(e) => {
                setQ(e.target.value);
                setCursors([undefined]);
                setParams((p) => {
                  p.delete("config_asset");
                  return p;
                });
              }}
            />
            <Select
              value={filter}
              onValueChange={(v) => {
                setFilter(v);
                setCursors([undefined]);
                setParams((p) => {
                  p.delete("config_asset");
                  return p;
                });
              }}
            >
              <SelectTrigger>
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all">
                  {w("全部状态", "All states")}
                </SelectItem>
                {Object.entries(targetLabels).map(([k, n]) => (
                  <SelectItem key={k} value={k}>
                    {w(...n)} · {targets.data?.counts[k] || 0}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>
          <div className="max-h-[560px] overflow-y-auto">
            {view === "configure" && mutable && may("fabric.configure") && (
              <label className="flex items-center gap-2 border-b px-4 py-2 text-xs text-muted-foreground">
                <Checkbox
                  aria-label={w("选择本页设备", "Select devices on this page")}
                  checked={
                    !!targets.data?.items.length &&
                    targets.data.items.every((t) =>
                      batchIds.includes(t.asset_id),
                    )
                  }
                  onCheckedChange={(v) => {
                    const page = new Set(
                      targets.data?.items.map((t) => t.asset_id),
                    );
                    setBatchIds((prior) =>
                      v === true
                        ? [...new Set([...prior, ...page])]
                        : prior.filter((id) => !page.has(id)),
                    );
                  }}
                />
                {w("选择本页设备", "Select devices on this page")} ·{" "}
                {batchIds.length}
              </label>
            )}
            {targets.data?.items.map((t) => (
              <div key={t.asset_id} className="flex items-center border-b">
                {view === "configure" && mutable && may("fabric.configure") && (
                  <Checkbox
                    className="ml-4"
                    aria-label={w("选择", "Select ") + t.display_name}
                    checked={batchIds.includes(t.asset_id)}
                    onCheckedChange={(v) =>
                      setBatchIds((p) =>
                        v === true
                          ? [...p, t.asset_id]
                          : p.filter((x) => x !== t.asset_id),
                      )
                    }
                  />
                )}
                <button
                  key={t.asset_id}
                  onClick={() => selectTarget(t.asset_id)}
                  className={`flex min-w-0 flex-1 flex-col gap-1 px-4 py-3 text-left transition-colors hover:bg-muted/60 focus-visible:outline focus-visible:outline-ring ${target?.asset_id === t.asset_id ? "bg-primary/8 shadow-[inset_3px_0_0_var(--primary)]" : ""}`}
                >
                  <span className="flex w-full items-center gap-2">
                    <span className="truncate text-sm font-medium">
                      {t.display_name}
                    </span>
                    {review.data?.target_asset_ids.includes(t.asset_id) && (
                      <FileCode2 className="ml-auto size-3.5 shrink-0 text-primary" />
                    )}
                  </span>
                  <span className="text-xs text-muted-foreground">
                    {w(...targetLabels[t.status])} · {t.commands.length}
                    {w(" 条生成命令", " generated commands")}
                  </span>
                </button>
                <Link
                  to={fabricDeviceDestination(
                    t.asset_id,
                    params,
                    `/fabric/workbench/${view === "results" ? "results" : "commands"}?${params}`,
                  )}
                  className="mr-3 shrink-0 rounded p-1 text-muted-foreground hover:bg-muted hover:text-primary focus-visible:outline focus-visible:outline-ring"
                  aria-label={
                    w("实施详情：", "Implementation details: ") + t.display_name
                  }
                >
                  <ArrowRight className="size-4" />
                </Link>
              </div>
            ))}
            {targets.isPending && (
              <p className="p-4 text-sm text-muted-foreground">
                {w("加载设备…", "Loading devices…")}
              </p>
            )}
            {targets.data?.items.length === 0 && (
              <p className="p-4 text-sm text-muted-foreground">
                {w("没有符合条件的设备。", "No matching devices.")}
              </p>
            )}
          </div>
          <div className="flex items-center justify-between p-3">
            <Button
              size="sm"
              variant="ghost"
              disabled={cursors.length === 1}
              onClick={() => setCursors((p) => p.slice(0, -1))}
            >
              {w("上一页", "Previous")}
            </Button>
            <span className="text-xs text-muted-foreground">
              {cursors.length}
            </span>
            <Button
              size="sm"
              variant="ghost"
              disabled={!targets.data?.has_more}
              onClick={() => {
                setCursors((p) => [
                  ...p,
                  targets.data?.next_cursor || undefined,
                ]);
                setParams((p) => {
                  p.delete("config_asset");
                  return p;
                });
              }}
            >
              {w("下一页", "Next")}
            </Button>
          </div>
        </aside>
        <main className="min-w-0 p-5">
          <div className="space-y-5">
            {view === "configure" && target && change && (
              <CommandEditor
                key={`${target.asset_id}:${review.data?.revision || 0}`}
                id={id}
                batchIds={batchIds}
                draft={drafts[target.asset_id]}
                onDraft={onDraft}
                target={target}
                change={change}
                workspace={props.workspace}
                queryKey={props.queryKey}
                mutable={!!mutable && may("fabric.configure")}
                w={w}
                onSaved={refresh}
              />
            )}

            {view === "configure" && !target && (
              <p className="rounded-lg border border-dashed p-6 text-sm text-muted-foreground">
                {targets.isPending
                  ? w("正在加载设备配置…", "Loading device configuration…")
                  : w(
                      "选择左侧设备查看配置命令。",
                      "Select a device on the left to inspect its commands.",
                    )}
              </p>
            )}
            {view === "results" && change && (
              <ExecutionResults
                change={change}
                target={target}
                w={w}
                queryKey={key}
              />
            )}
          </div>
        </main>
      </div>
      <Dialog open={reviewOpen} onOpenChange={setReviewOpen}>
        <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-2xl">
          <DialogHeader>
            <DialogTitle>
              {w("确认本次交换机配置", "Confirm switch configuration")}
            </DialogTitle>
            <DialogDescription>
              {w(
                "仅提交已保存命令的设备，未保存的编辑内容不会执行。",
                "Only devices with saved commands are submitted. Unsaved edits are never executed.",
              )}
            </DialogDescription>
          </DialogHeader>
          <div className="space-y-4 text-sm">
            <dl className="grid grid-cols-2 gap-3 rounded-lg bg-muted/35 p-4">
              <dt className="text-muted-foreground">
                {w("命令版本", "Command revision")}
              </dt>
              <dd>r{review.data?.revision}</dd>
              <dt className="text-muted-foreground">
                {w("目标设备", "Targets")}
              </dt>
              <dd>{reviewedTargets.length}</dd>
              <dt className="text-muted-foreground">{w("风险", "Risk")}</dt>
              <dd>
                {change?.risk === "high" ? w("高", "High") : w("低", "Low")}
              </dd>
            </dl>
            {reviewOpen && review.data && (
              <ReviewSnapshot
                id={id}
                revision={review.data.revision}
                assets={reviewedTargets}
                initialAsset={target?.asset_id}
                devices={targets.data?.items}
                queryKey={key}
                w={w}
              />
            )}
            {change?.risk !== "low" && change?.state !== "approved" && (
              <p className="rounded-lg border p-3">
                {w(
                  "该变更需要另一位有审批权限的操作者审阅；发起者不能审批自己的变更。",
                  "An independent approver must review this change; the initiator cannot approve their own change.",
                )}
              </p>
            )}
            {reviewOpen &&
              may("fabric.deploy") &&
              (change?.risk === "low" || change?.state === "approved") && (
                <div className="space-y-2">
                  <ErrorNotice error={launchOptions.error} />
                  {launchOptions.isPending && (
                    <p className="text-muted-foreground">
                      {w("正在读取项目执行配置", "Loading execution profiles")}
                    </p>
                  )}
                  {launchOptions.data && availableProfiles.length === 0 && (
                    <p className="text-destructive">
                      {w(
                        "当前项目尚无可用的 Flows 执行配置",
                        "No Flows execution profile is available for this project",
                      )}
                    </p>
                  )}
                  {availableProfiles.length === 1 && launchProfile && (
                    <p>
                      <span className="text-muted-foreground">
                        {w("执行配置", "Execution profile")}
                      </span>{" "}
                      · {launchProfile.name}
                    </p>
                  )}
                  {availableProfiles.length > 1 && (
                    <>
                      <Label htmlFor="fabric-launch-profile">
                        {w("执行配置", "Execution profile")}
                      </Label>
                      <Select
                        value={launchProfile?.credential_ref}
                        onValueChange={setLaunchCredential}
                      >
                        <SelectTrigger id="fabric-launch-profile">
                          <SelectValue
                            placeholder={w(
                              "选择执行配置",
                              "Select an execution profile",
                            )}
                          />
                        </SelectTrigger>
                        <SelectContent>
                          {availableProfiles.map((p) => (
                            <SelectItem
                              key={p.credential_ref}
                              value={p.credential_ref}
                            >
                              {p.name}
                            </SelectItem>
                          ))}
                        </SelectContent>
                      </Select>
                    </>
                  )}
                </div>
              )}
            <label className="flex items-start gap-3 rounded-lg border p-4">
              <Checkbox
                checked={reviewConfirmed}
                onCheckedChange={(v) => setReviewConfirmed(v === true)}
              />
              <span>
                {w(
                  "我已核对目标范围和保存的命令。",
                  "I have reviewed the target scope and saved commands.",
                )}
              </span>
            </label>
            <ErrorNotice error={transition.error} />
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setReviewOpen(false)}>
              {w("返回编辑", "Back to editor")}
            </Button>
            {change?.risk !== "low" && change?.state !== "approved" ? (
              <Button
                disabled={
                  !reviewConfirmed ||
                  !may("fabric.approve") ||
                  session?.user.user_id === change?.created_by ||
                  transition.isPending
                }
                onClick={() => transition.mutate("approve")}
              >
                {w("批准此版本", "Approve revision")}
              </Button>
            ) : (
              <Button
                disabled={
                  !reviewConfirmed ||
                  !may("fabric.deploy") ||
                  !launchProfile ||
                  transition.isPending
                }
                onClick={() => transition.mutate("launch")}
              >
                {transition.isPending && (
                  <Loader2 className="size-4 animate-spin" />
                )}
                {w("确认提交实施", "Confirm implementation")}
              </Button>
            )}
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
function CommandEditor({
  draft,
  onDraft,
  batchIds,
  id,
  target,
  change,
  workspace,
  queryKey,
  mutable,
  w,
  onSaved,
}: {
  draft?: string;
  onDraft: (asset: string, value?: string) => void;
  batchIds: string[];
  id: string;
  target: S["FabricConfigTarget"];
  change: S["FabricChangeSet"];
  workspace: S["FabricWorkspace"];
  queryKey: unknown[];
  mutable: boolean;
  w: W;
  onSaved: () => void;
}) {
  const saved = useQuery({
    queryKey: [
      ...queryKey,
      "configuration-workbench",
      id,
      "commands",
      target.asset_id,
      change.command_revision,
    ],
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/configuration/changesets/{changeset_id}/commands", {
          signal,
          params: {
            path: { changeset_id: id },
            query: { asset_id: target.asset_id },
          },
        })
        .then(unwrap),
    retry: false,
  });
  const { i18n } = useTranslation();
  const [aiOpen, setAiOpen] = useState(false);
  const [instruction, setInstruction] = useState("");
  const [applyBatch, setApplyBatch] = useState(false);
  const persisted = saved.data?.targets[0]?.script ?? "";
  const script =
    draft ?? (saved.data?.targets.length ? persisted : suggestedScript(target));
  const dirty = script !== persisted;
  const editorRef = useRef<MonacoEditor.IStandaloneCodeEditor | null>(null);
  const decorations = useRef<MonacoEditor.IEditorDecorationsCollection | null>(
    null,
  );
  const [module, setModule] = useState<CommandModule | null>(null);
  const modules = useMemo(() => commandModules(script), [script]);
  const highlightModule = (domain: CommandModule) => {
    setModule(domain);
    const lines = modules.find((m) => m.domain === domain)?.lines || [];
    decorations.current?.set(
      lines.map((lineNumber) => ({
        range: {
          startLineNumber: lineNumber,
          startColumn: 1,
          endLineNumber: lineNumber,
          endColumn: 1,
        },
        options: {
          isWholeLine: true,
          className: "fabric-command-module-highlight",
        },
      })),
    );
    if (lines[0]) {
      editorRef.current?.revealLineInCenter(lines[0]);
      editorRef.current?.focus();
    }
  };
  useEffect(() => {
    const lines = modules.find((m) => m.domain === module)?.lines || [];
    decorations.current?.set(
      lines.map((lineNumber) => ({
        range: {
          startLineNumber: lineNumber,
          startColumn: 1,
          endLineNumber: lineNumber,
          endColumn: 1,
        },
        options: {
          isWholeLine: true,
          className: "fabric-command-module-highlight",
        },
      })),
    );
  }, [modules, module]);
  const moduleNames: Record<CommandModule, [string, string]> = {
    baseline: ["初始化与管理", "Initialization & management"],
    addressing: ["IP / 地址规划", "IP / addressing"],
    port: ["接口与端口", "Interfaces & ports"],
    layer2: ["二层与冗余", "Layer 2 & redundancy"],
    routing: ["三层与路由", "Layer 3 & routing"],
    roce: ["RoCE 无损网络", "RoCE lossless"],
    apply: ["应用配置", "Apply configuration"],
    other: ["其他命令", "Other commands"],
  };

  const targetFields = configurationFields(
    { target: { ...target.configuration, ports: undefined } },
    w,
  );
  const targetSummary = targetFields
    .slice(0, 5)
    .map((field) => `${field.label}: ${field.value}`)
    .join(" · ");
  const setDraft = (value?: string) =>
    onDraft(
      target.asset_id,
      value !== undefined && saved.data?.targets.length && value === persisted
        ? undefined
        : value,
    );
  const ai = useFabricBackgroundTask(
    "configuration_commands",
    workspace,
    queryKey,
    (t) =>
      t.request?.command_assistance?.changeset_id === id &&
      t.request.command_assistance.asset_id === target.asset_id,
  );
  const save = useMutation({
    mutationFn: () =>
      api
        .PUT("/fabric/configuration/changesets/{changeset_id}/commands", {
          params: { path: { changeset_id: id }, header: csrfHeaders() },
          body: {
            expected_revision: saved.data!.revision,
            targets: (applyBatch &&
            !change.configuration_domains?.length &&
            batchIds.length
              ? batchIds
              : [target.asset_id]
            ).map((asset_id) => ({ asset_id, script })),
          },
        })
        .then(unwrap),
    onSuccess: () => {
      onSaved();
      (applyBatch && batchIds.length ? batchIds : [target.asset_id]).forEach(
        (asset) => onDraft(asset, undefined),
      );
    },
  });
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h3 className="font-medium">{target.display_name}</h3>
          <p className="mt-1 text-xs text-muted-foreground">
            {dirty
              ? w("有未保存的修改", "Unsaved changes")
              : saved.data?.targets.length
                ? w("已保存命令", "Saved commands")
                : w(
                    "已按规划生成，待检查保存",
                    "Generated from plan; review and save",
                  )}{" "}
            ·{" "}
            {
              script
                .split("\n")
                .filter((line) => line.trim() && !line.trim().startsWith("#"))
                .length
            }
            {w(" 条命令", " commands")} · {w("命令版本", "Command revision")} r
            {saved.data?.revision || 0}
          </p>
        </div>
        <div className="flex gap-2">
          {draft !== undefined && (
            <Button
              size="sm"
              variant="ghost"
              onClick={() => setDraft(undefined)}
            >
              {w("撤销编辑", "Discard edits")}
            </Button>
          )}
          <Button
            variant="outline"
            size="sm"
            disabled={!mutable}
            onClick={() => setAiOpen(!aiOpen)}
          >
            <Sparkles className="size-4" />
            {w("AI 命令建议", "AI command suggestion")}
          </Button>
          <Button
            size="sm"
            disabled={!mutable || !saved.data || !dirty || save.isPending}
            onClick={() => save.mutate()}
          >
            <Save className="size-4" />
            {w("保存命令", "Save commands")}
          </Button>
        </div>
      </div>
      {mutable &&
        !change.configuration_domains?.length &&
        batchIds.length > 0 && (
          <label className="flex items-center gap-3 rounded-md border px-3 py-2 text-sm">
            <Checkbox
              checked={applyBatch}
              onCheckedChange={(v) => setApplyBatch(v === true)}
            />
            {w(
              "将当前命令保存到所选设备",
              "Save this script to selected devices",
            )}{" "}
            · {batchIds.length}
          </label>
        )}
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-lg bg-muted/20 px-3 py-2 text-xs">
        <span>
          <span className="mr-2 font-medium">
            {w("本次确认目标", "Confirmed targets")}
          </span>
          {targetSummary || w("未定义通用参数", "No shared parameters")}
          {!!target.configuration.ports?.length && (
            <span>
              {" "}
              · {target.configuration.ports.length}
              {w(" 个接口", " interfaces")}
            </span>
          )}
          {targetFields.length > 5 && (
            <span>
              {" "}
              · +{targetFields.length - 5}
              {w(" 项", " settings")}
            </span>
          )}
        </span>
        <Link
          to={fabricDestination("plan", new URLSearchParams())}
          className="shrink-0 text-primary hover:underline"
        >
          {w("调整规划目标", "Edit planning targets")}
        </Link>
      </div>
      {target.status === "unchanged" && (
        <p role="status" className="rounded-lg border bg-muted/20 p-3 text-sm">
          {w(
            "当前配置已符合本次确认目标。下方保留完整目标命令，无需重复下发。",
            "Current configuration matches the confirmed targets. The complete target commands are shown below; no reapplication is needed.",
          )}
        </p>
      )}
      {target.message && (
        <p role="status" className="rounded-lg border bg-muted/20 p-3 text-sm">
          {target.message}
        </p>
      )}
      <ErrorNotice error={saved.error || save.error} />
      <div className="grid min-h-[500px] gap-4 xl:grid-cols-[minmax(0,1fr)_190px]">
        <div className="h-[560px] min-w-0 overflow-hidden rounded-lg border">
          <CodeEditor
            onMount={(instance) => {
              editorRef.current = instance;
              decorations.current = instance.createDecorationsCollection();
            }}
            language="shell"
            value={script}
            onChange={(v) => setDraft(v || "")}
            onSave={() => {
              if (mutable && dirty && saved.data) save.mutate();
            }}
            options={{
              readOnly: !mutable,
              ariaLabel: w(
                "本设备待执行命令",
                "Reviewed device command editor",
              ),
            }}
          />
        </div>
        <aside
          className="space-y-2 rounded-lg border bg-muted/15 p-3"
          aria-label={w("设备命令组成", "Device command modules")}
        >
          <h4 className="mb-3 text-sm font-medium">
            {w("命令组成", "Command modules")}
          </h4>
          {modules.map((m) => (
            <button
              type="button"
              key={m.domain}
              aria-pressed={module === m.domain}
              onClick={() => highlightModule(m.domain)}
              className={`flex w-full items-center justify-between gap-2 rounded-md px-3 py-2.5 text-left text-sm transition-colors hover:bg-muted focus-visible:outline focus-visible:outline-ring ${module === m.domain ? "bg-primary/10 text-primary" : ""}`}
            >
              <span>{w(...moduleNames[m.domain])}</span>
              <span className="text-xs tabular-nums text-muted-foreground">
                {m.lines.length}
              </span>
            </button>
          ))}
          {!modules.length && (
            <p className="text-sm text-muted-foreground">
              {w("尚无生成命令", "No commands generated")}
            </p>
          )}
          {!!target.module_issues?.length && (
            <div className="mt-4 space-y-3 border-t pt-3">
              <h4 className="text-xs font-medium text-muted-foreground">
                {w("本次未包含", "Not included")}
              </h4>
              {target.module_issues.map((issue, i) => (
                <div key={`${issue.domain}:${i}`} className="text-xs">
                  <p className="font-medium">
                    {w(...moduleNames[issue.domain])}
                  </p>
                  <p className="mt-1 leading-relaxed text-muted-foreground">
                    {issue.message}
                  </p>
                </div>
              ))}
            </div>
          )}
        </aside>
      </div>
      <p className="text-xs text-muted-foreground">
        {w(
          "每行一条 NVUE 命令，应用变更需包含 nv config apply。",
          "One NVUE command per line; include nv config apply to apply changes.",
        )}
      </p>
      {aiOpen && (
        <section className="space-y-3 rounded-lg border border-primary/20 bg-primary/3 p-4">
          <h4 className="flex items-center gap-2 text-sm font-medium">
            <Sparkles className="size-4 text-primary" />
            {w(
              "结合当前设备与官方资料生成建议",
              "Suggest commands using this device and official references",
            )}
          </h4>
          <Input
            aria-label={w("补充要求", "Additional instruction")}
            placeholder={w(
              "补充要求（选填）",
              "Additional instruction (optional)",
            )}
            value={instruction}
            onChange={(e) => setInstruction(e.target.value)}
            disabled={ai.running}
          />
          <div className="flex items-center gap-3">
            <Button
              size="sm"
              disabled={ai.running}
              onClick={() =>
                ai.start({
                  command_assistance: {
                    changeset_id: id,
                    asset_id: target.asset_id,
                    instruction: instruction || undefined,
                    language: i18n.language.startsWith("en") ? "en" : "zh-CN",
                  },
                })
              }
            >
              {ai.running ? (
                <Loader2 className="size-4 animate-spin" />
              ) : (
                <Sparkles className="size-4" />
              )}
              {w("生成建议", "Generate suggestion")}
            </Button>
            <span className="text-xs text-muted-foreground">
              {w("不会保存或执行命令。", "Does not save or execute commands.")}
            </span>
          </div>
          <ErrorNotice error={ai.error} />
          {ai.task?.message && (
            <p role="alert" className="text-sm">
              {ai.task.message}
            </p>
          )}
          {ai.task?.command_suggestion && (
            <>
              <p className="text-sm">{ai.task.command_suggestion.summary}</p>
              <pre className="max-h-72 overflow-auto whitespace-pre-wrap rounded-md bg-card p-3 text-xs leading-6">
                {ai.task.command_suggestion.script}
              </pre>
              <div className="flex items-center gap-3">
                <Button
                  size="sm"
                  variant="outline"
                  disabled={!ai.task.command_suggestion.script.trim()}
                  onClick={() => setDraft(ai.task!.command_suggestion!.script)}
                >
                  {w("填入编辑器", "Use in editor")}
                </Button>
                <span className="text-xs text-muted-foreground">
                  {ai.task.command_suggestion.references.length}
                  {w("条官方资料引用", " official references")}
                </span>
              </div>
            </>
          )}
        </section>
      )}
    </div>
  );
}
export function ExecutionResults({
  change,
  target,
  w,
  queryKey,
}: {
  change: S["FabricChangeSet"];
  target?: S["FabricConfigTarget"];
  w: W;
  queryKey: unknown[];
}) {
  const [showReadback, setShowReadback] = useState(false);
  const batchIds = change.flows_batch_ids ?? [];
  const direct =
    batchIds.length > 0 ||
    (change.state === "submitted" && !target?.execution_id);
  if (!direct)
    return (
      <LegacyExecutionResults
        change={change}
        target={target}
        w={w}
        queryKey={queryKey}
      />
    );
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-3 rounded-lg border p-4 text-sm">
        <TaskState state={change.state} />
        <span>
          {w("已核对", "Verified")} {change.target_counts?.applied ?? 0} /{" "}
          {change.submitted_asset_ids?.length ?? "—"}
        </span>
        {target?.flows_batch_id ? (
          <Button asChild variant="outline" size="sm" className="ml-auto">
            <Link to={`/flows/jobs/${target.flows_batch_id}?device=${target.asset_id}`}>
              {w("查看执行日志", "Execution logs")}
            </Link>
          </Button>
        ) : (
          batchIds.map((batch, i) => (
            <Button asChild key={batch} variant="outline" size="sm">
              <Link to={`/flows/jobs/${batch}`}>
                {w("执行批次", "Execution batch")} {i + 1}
              </Link>
            </Button>
          ))
        )}
      </div>
      {target && (
        <TargetResult
          embedded
          target={target}
          w={w}
          state={(s) => (targetLabels[s] ? w(...targetLabels[s]) : s)}
        />
      )}
      {change.dry_run_batches.length > 0 && (
        <>
          <Button
            variant="ghost"
            size="sm"
            aria-expanded={showReadback}
            onClick={() => setShowReadback(!showReadback)}
          >
            {w("只读回采记录", "Read-only collection history")}
          </Button>
          {showReadback && (
            <LegacyExecutionResults change={change} w={w} queryKey={queryKey} />
          )}
        </>
      )}
    </div>
  );
}

function LegacyExecutionResults({
  change,
  target,
  w,
  queryKey,
}: {
  change: S["FabricChangeSet"];
  target?: S["FabricConfigTarget"];
  w: W;
  queryKey: unknown[];
}) {
  const executions = [
    ...new Set([
      ...(target?.execution_id ? [target.execution_id] : []),
      ...change.dry_run_batches.flatMap((b) =>
        b.execution_id ? [b.execution_id] : [],
      ),
    ]),
  ];
  const [picked, setPicked] = useState("");
  const id = executions.includes(picked) ? picked : executions[0];
  const execution = useQuery({
    queryKey: [...queryKey, "execution", id],
    enabled: !!id,
    queryFn: ({ signal }) =>
      api
        .GET("/auto-jobs/executions/{execution_id}", {
          signal,
          params: { path: { execution_id: id! } },
        })
        .then(unwrap),
    refetchInterval: (q) =>
      ["queued", "running", "paused", "unknown"].includes(
        q.state.data?.status || "",
      )
        ? 2500
        : false,
    retry: false,
  });
  const logs = useInfiniteQuery({
    queryKey: [...queryKey, "logs", id],
    enabled: !!id,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/auto-jobs/executions/{execution_id}/logs", {
          signal,
          params: {
            path: { execution_id: id! },
            query: { cursor: pageParam, limit: 100 },
          },
        })
        .then(unwrap),
    getNextPageParam: (p) =>
      p.has_more ? p.next_cursor || undefined : undefined,
    refetchInterval: ["queued", "running"].includes(
      execution.data?.status || "",
    )
      ? 3000
      : false,
    retry: false,
  });
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap gap-2">
        {change.dry_run_batches.map((b) => (
          <Button
            key={`${b.round || 0}:${b.batch_index}`}
            size="sm"
            variant={id === b.execution_id ? "secondary" : "outline"}
            onClick={() => b.execution_id && setPicked(b.execution_id)}
            disabled={!b.execution_id}
          >
            {w("回采", "Readback")} {b.round || 0} · {b.batch_index + 1}{" "}
            <TaskState state={b.state === "success" ? "succeeded" : b.state} />
          </Button>
        ))}
        {target?.execution_id && (
          <Button
            size="sm"
            variant={id === target.execution_id ? "secondary" : "outline"}
            onClick={() => setPicked(target.execution_id!)}
          >
            {w("本设备配置执行", "Device execution")}
          </Button>
        )}
      </div>
      {!id ? (
        <div className="rounded-lg border border-dashed p-8 text-center">
          <Terminal className="mx-auto mb-3 size-6 text-muted-foreground" />
          <p className="text-sm text-muted-foreground">
            {w(
              "尚无执行记录。可先只读回采，或保存命令后审阅提交。",
              "No executions yet. Collect read-only state or save and review commands first.",
            )}
          </p>
        </div>
      ) : (
        <>
          <ErrorNotice error={execution.error || logs.error} />
          {execution.data && (
            <div className="flex flex-wrap items-center gap-3 text-sm">
              <TaskState
                state={
                  execution.data.status === "success"
                    ? "succeeded"
                    : execution.data.status
                }
              />
              <span>
                {execution.data.flow_id} · r{execution.data.flow_revision}
              </span>
              {execution.data.error && (
                <p className="w-full text-destructive">
                  {execution.data.error}
                </p>
              )}
            </div>
          )}
          <div
            className="max-h-[370px] overflow-auto rounded-lg border bg-muted/20 p-4 font-mono text-xs leading-6"
            aria-label={w("执行日志", "Execution logs")}
          >
            {logs.data?.pages
              .flatMap((p) => p.items)
              .map((l, i) => (
                <div key={i} className="flex gap-3">
                  <span className="shrink-0 text-muted-foreground">
                    {l.timestamp.slice(11, 19)} {l.level}
                  </span>
                  <span className="break-all whitespace-pre-wrap">
                    {l.message}
                  </span>
                </div>
              ))}
            {logs.data?.pages[0]?.items.length === 0 && (
              <p className="text-muted-foreground">
                {w("暂无日志。", "No logs yet.")}
              </p>
            )}
          </div>
          {logs.hasNextPage && (
            <Button
              size="sm"
              variant="outline"
              onClick={() => logs.fetchNextPage()}
              disabled={logs.isFetchingNextPage}
            >
              {w("更多日志", "More logs")}
            </Button>
          )}
          {execution.data?.outputs && (
            <details className="rounded-lg border p-3">
              <summary className="cursor-pointer text-sm">
                {w("执行原始结果", "Raw execution output")}
              </summary>
              <pre className="mt-3 max-h-72 overflow-auto whitespace-pre-wrap text-xs">
                {JSON.stringify(execution.data.outputs, null, 2)}
              </pre>
            </details>
          )}
          {target && (
            <TargetResult
              embedded
              target={target}
              state={(s) => (targetLabels[s] ? w(...targetLabels[s]) : s)}
              w={w}
            />
          )}
        </>
      )}
    </div>
  );
}
function ReadbackSetup({
  id,
  target,
  change,
  queryKey,
  w,
  onSaved,
}: {
  id: string;
  target?: S["FabricConfigTarget"];
  change: S["FabricChangeSet"];
  queryKey: unknown[];
  w: W;
  onSaved: () => void;
}) {
  const cache = useQueryClient();
  const engineering = useEngineering();
  const may = (p: string) => !!engineering.data?.permissions.includes(p);
  const [secret, setSecret] = useState(change.credential_reference || "");
  const [connection, setConnection] = useState({
    host: target?.connection?.host || "",
    username: target?.connection?.username || "",
    port: target?.connection?.port || 22,
  });
  const bindings = useQuery({
    queryKey: [...queryKey, "bindings"],
    queryFn: ({ signal }) =>
      api
        .GET("/flows/bindings", {
          signal,
          params: { query: { domain: "fabric" } },
        })
        .then(unwrap),
    retry: false,
  });
  const install = useMutation({
    mutationFn: async () => {
      const blueprint = unwrap(
        await api.GET("/flows/workbench/blueprints/{blueprint_id}", {
          params: {
            header: { "X-Project-ID": projectFromURL()! },
            path: {
              blueprint_id: "keel_fabric_switch_configure_v1",
            },
          },
        }),
      );
      const flow = unwrap(
        await api.POST("/flows/workbench/flows", {
          params: {
            header: {
              ...csrfHeaders(),
              "Idempotency-Key": crypto.randomUUID(),
              "X-Project-ID": projectFromURL()!,
            },
          },
          body: {
            source: blueprint.source,
            change_note: "Install official Fabric executor from Configuration",
          },
        }),
      );
      if (flow.revision === null)
        throw new Error(w("Flow 尚未保存版本", "Flow has no saved revision"));
      const current = bindings.data?.items.find(
        (b) => b.task_key === readbackTask,
      );
      return unwrap(
        await api.PUT("/flows/bindings", {
          params: {
            header: {
              ...csrfHeaders(),
              "If-Match": String(current?.binding_revision || 0),
            },
          },
          body: {
            task_key: readbackTask,
            flow_id: flow.flow_id,
            flow_revision: flow.revision,
          },
        }),
      );
    },
    onSuccess: () =>
      cache.invalidateQueries({ queryKey: [...queryKey, "bindings"] }),
  });
  const save = useMutation({
    mutationFn: () =>
      api
        .PUT("/fabric/configuration/changesets/{changeset_id}/connection", {
          params: { path: { changeset_id: id }, header: csrfHeaders() },
          body: {
            ssh_private_key_secret: secret,
            targets: target
              ? [
                  {
                    asset_id: target.asset_id,
                    host: connection.host,
                    username: connection.username,
                    port: connection.port,
                  },
                ]
              : [],
          },
        })
        .then(unwrap),
    onSuccess: () => onSaved(),
  });
  const mutable = change.state === "preview" || change.state === "approved";
  return (
    <section className="rounded-xl border bg-card p-5">
      <div className="grid gap-6 xl:grid-cols-2">
        <div className="space-y-3">
          <h3 className="text-sm font-semibold">
            {w("Flows 执行环境", "Flows execution environment")}
          </h3>
          <ErrorNotice error={bindings.error || install.error} />
          {(() => {
            const binding = bindings.data?.items.find(
              (b) => b.task_key === readbackTask,
            );
            return binding ? (
              <p className="text-sm text-muted-foreground">
                {w("只读回采", "Read-only collection")} · {binding.flow_id} · r
                {binding.flow_revision}
              </p>
            ) : bindings.data && may("flows.manage") ? (
              <Button
                size="sm"
                variant="outline"
                disabled={install.isPending}
                onClick={() => install.mutate()}
              >
                {install.isPending && (
                  <Loader2 className="size-3 animate-spin" />
                )}
                {w("绑定只读回采", "Bind read-only collection")}
              </Button>
            ) : null;
          })()}
        </div>
        <div className="space-y-3">
          <h3 className="text-sm font-semibold">
            {w("连接信息", "Connection settings")}
            {target && (
              <span className="ml-2 font-normal text-muted-foreground">
                {target.display_name}
              </span>
            )}
          </h3>
          <Label htmlFor="fabric-credential">
            {w("SSH 私钥 Secret 名称", "SSH private-key Secret name")}
          </Label>
          <Input
            id="fabric-credential"
            placeholder="KEEL_SSH_PRIVATE_KEY"
            value={secret}
            onChange={(e) => setSecret(e.target.value)}
            disabled={!mutable}
          />
          {target && (
            <div
              key={target.asset_id}
              className="grid gap-2 sm:grid-cols-[1fr_120px_90px]"
            >
              <Input
                aria-label={w("管理地址", "Management host")}
                value={connection.host}
                onChange={(e) =>
                  setConnection((p) => ({ ...p, host: e.target.value }))
                }
                disabled={!mutable}
              />
              <Input
                aria-label="SSH username"
                value={connection.username}
                onChange={(e) =>
                  setConnection((p) => ({ ...p, username: e.target.value }))
                }
                disabled={!mutable}
              />
              <Input
                aria-label="SSH port"
                type="number"
                value={connection.port}
                onChange={(e) =>
                  setConnection((p) => ({ ...p, port: Number(e.target.value) }))
                }
                disabled={!mutable}
              />
            </div>
          )}
          <ErrorNotice error={save.error} />
          <Button
            size="sm"
            variant="outline"
            disabled={
              !mutable ||
              !may("fabric.configure") ||
              !secret.trim() ||
              save.isPending
            }
            onClick={() => save.mutate()}
          >
            {w("保存连接设置", "Save connection settings")}
          </Button>
          {save.isSuccess && (
            <p role="status" className="text-xs text-primary">
              {w("连接设置已保存", "Connection settings saved")}
            </p>
          )}
        </div>
      </div>
    </section>
  );
}

function ReviewSnapshot({
  id,
  revision,
  assets,
  initialAsset,
  devices,
  queryKey,
  w,
}: {
  id: string;
  revision: number;
  assets: string[];
  initialAsset?: string;
  devices?: S["FabricConfigTarget"][];
  queryKey: unknown[];
  w: W;
}) {
  const [index, setIndex] = useState(
    Math.max(0, assets.indexOf(initialAsset || "")),
  );
  const asset = assets[index];
  const visibleName = devices?.find(
    (device) => device.asset_id === asset,
  )?.display_name;
  const commands = useQuery({
    queryKey: [...queryKey, "review-snapshot", revision, asset],
    enabled: !!asset,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/configuration/changesets/{changeset_id}/commands", {
          signal,
          params: { path: { changeset_id: id }, query: { asset_id: asset } },
        })
        .then(unwrap),
  });
  const name = useQuery({
    queryKey: [...queryKey, "review-name", asset],
    enabled: !!asset && !visibleName,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/devices", {
          signal,
          params: { query: { asset_ids: asset, limit: 1 } },
        })
        .then(unwrap),
  });
  return (
    <section className="overflow-hidden rounded-lg border">
      <div className="flex items-center justify-between gap-3 bg-muted/25 p-3">
        <p className="font-medium">
          {visibleName ||
            name.data?.items[0]?.display_name ||
            w("目标设备", "Target device")}
        </p>
        <div className="flex items-center gap-2">
          <Button
            size="sm"
            variant="ghost"
            disabled={index === 0}
            onClick={() => setIndex(index - 1)}
          >
            ←
          </Button>
          <span className="text-xs">
            {index + 1}/{assets.length}
          </span>
          <Button
            size="sm"
            variant="ghost"
            disabled={index + 1 >= assets.length}
            onClick={() => setIndex(index + 1)}
          >
            →
          </Button>
        </div>
      </div>
      <ErrorNotice error={commands.error || name.error} />
      <pre className="max-h-56 overflow-auto whitespace-pre-wrap p-4 text-xs leading-6">
        {commands.isPending
          ? w("正在加载保存的命令…", "Loading saved commands…")
          : commands.data?.targets[0]?.script || w("无命令", "No commands")}
      </pre>
    </section>
  );
}
