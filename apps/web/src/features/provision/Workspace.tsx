import type { ReactNode } from "react";
import { PxePlanningTargets } from "./PxePlanningTargets";
import { PxeConsole, ImageLibrary } from "./PxeConsole";
import { BatchTargets } from "./BatchCreator";
import { ProvisionReleasePreparation } from "./ReleasePreparation";
import "./i18n";
import { useRef, useState } from "react";
import {
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { ArrowLeft, ArrowRight, Server } from "lucide-react";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import {
  Link,
  Navigate,
  projectFromURL,
  useLocation,
  useSearchParams,
} from "@/routing";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@keel/ui/components/dialog";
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
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@keel/ui/components/sheet";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@keel/ui/components/table";
import { DateValue, ErrorNotice } from "../admin/common";
import { useSession } from "../auth/session";
import { useEngineering } from "../project/context";
import { PxeWorkspace } from "./PxeWorkspace";
import { ImplementationWorkbench } from "./ImplementationWorkbench";
import { PlanTargetKind } from "./TargetKind";
import { BmcState } from "./BatchBmcPreparation";

type S = components["schemas"];
type Release = Extract<
  S["KickoffRelease"],
  { release_type: "provision_input" }
>;
type Manifest = S["ProvisionManifest"];
type Target = S["ProvisionPreflightTarget"];
type ProjectScope = {
  project: string;
  deployment?: string;
  permissions: string[];
};

export function ProvisionWorkspace() {
  const context = useEngineering();
  const { t } = useTranslation();
  const project = projectFromURL();
  const [params] = useSearchParams();
  if (context.isPending) return <Skeleton className="h-64" />;
  if (context.error)
    return (
      <ErrorNotice error={context.error} retry={() => context.refetch()} />
    );
  if (!project || !context.data?.permissions.includes("provision.read"))
    return <p role="alert">{t("provisionUI.denied")}</p>;
  const deployment = params.get("deployment_id") || undefined;
  return (
    <ProjectWorkspace
      key={project + ":" + (deployment ?? "")}
      project={project}
      deployment={deployment}
      permissions={context.data.permissions}
    />
  );
}

function ProjectWorkspace(scope: ProjectScope) {
  const { pathname } = useLocation();
  const { session } = useSession();
  const [params, setParams] = useSearchParams();
  const page = pathname.split("/")[2];
  const key = [
    "provision",
    session?.user.user_id,
    scope.project,
    scope.deployment,
    scope.permissions.join("|"),
  ];
  const query = { project_id: scope.project, deployment_id: scope.deployment };
  const creating = params.get("new") === "1";
  const view = params.get("view");
  const tab =
    view === "images"
      ? "images"
      : !creating &&
          (view === "targets" ||
            params.has("prepare") ||
            params.has("input") ||
            params.has("release_id"))
        ? "targets"
        : "batches";
  const activePage =
    page === "pxe" && (creating || tab === "targets") && tab !== "images";
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const releases = useInfiniteQuery({
    queryKey: [...key, "releases"],
    enabled: activePage && scope.permissions.includes("kickoff.scenario.read"),
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/kickoff/scenarios/{scenarioKey}/releases", {
          signal,
          params: {
            path: { scenarioKey: "provisioning" },
            query: { ...query, limit: 25, cursor: pageParam },
          },
        })
        .then(unwrap),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const available: Release[] = (
    releases.data?.pages.flatMap((p) => p.items) ?? []
  ).filter(
    (source): source is Release => source.release_type === "provision_input",
  );
  const [selection, setSelection] = useState<{
    generation: string;
    ids: string[];
  }>();
  const [batchSelection, setBatchSelection] = useState<{
    release: string;
    ids: string[];
  }>();
  const explicit = params.get("release_id");
  const scenario = useQuery({
    queryKey: [...key, "scenario"],
    enabled: activePage && scope.permissions.includes("kickoff.scenario.read"),
    queryFn: ({ signal }) =>
      api
        .GET("/kickoff/scenarios/{scenarioKey}", {
          signal,
          params: { path: { scenarioKey: "provisioning" }, query },
        })
        .then(unwrap),
  });
  const releaseId = explicit || scenario.data?.current_release_id;
  const singleRelease = useQuery({
    queryKey: [...key, "release", releaseId],
    enabled:
      activePage &&
      scope.permissions.includes("kickoff.scenario.read") &&
      !!releaseId &&
      !available.some((r) => r.release_id === releaseId),
    queryFn: ({ signal }) =>
      api
        .GET("/kickoff/releases/{releaseId}", {
          signal,
          params: { path: { releaseId: releaseId! } },
        })
        .then(unwrap),
  });
  const fallback =
    singleRelease.data?.release_type === "provision_input" &&
    singleRelease.data.project_id === scope.project &&
    (singleRelease.data.deployment_id ?? undefined) === scope.deployment &&
    !available.some(
      (item) => item.release_id === singleRelease.data?.release_id,
    )
      ? singleRelease.data
      : undefined;
  const latestAvailable = [...available].sort((a, b) =>
    b.created_at.localeCompare(a.created_at),
  )[0];
  const release = releaseId
    ? (available.find((x) => x.release_id === releaseId) ?? fallback)
    : latestAvailable;
  const workspace = useQuery({
    queryKey: [...key, "workspace", release?.release_id],
    enabled: activePage,
    queryFn: ({ signal }) =>
      api
        .GET("/provision/workspace", {
          signal,
          params: { query: { release_id: release?.release_id } },
        })
        .then(unwrap),
  });
  const mode = useQuery({
    queryKey: [...key, "kickoff-mode"],
    enabled:
      activePage &&
      !release &&
      scope.permissions.includes("kickoff.scenario.read"),
    queryFn: ({ signal }) =>
      api
        .GET("/kickoff/mode", {
          signal,
          params: { header: { "X-Project-ID": scope.project } },
        })
        .then(unwrap),
  });
  const kickoffLink =
    mode.data?.mode === "interactive_engineering"
      ? "/kickoff/interactive/scenarios?scenario=provisioning"
      : mode.data?.mode === "source_import"
        ? "/kickoff/scenarios?scenario=provisioning"
        : "/kickoff";
  const follow = (path: string, values: Record<string, string> = {}) => {
    const next = new URLSearchParams(params);
    for (const [name, value] of Object.entries(values)) next.set(name, value);
    return "/provision/" + path + (next.size ? "?" + next : "");
  };
  if (page === "preflight")
    return <Navigate to={follow("pxe", { prepare: "1" })} replace />;
  if (page === "handover")
    return (
      <Navigate
        to={follow("workbench/results", { section: "delivery" })}
        replace
      />
    );
  if (page === "os-gpu")
    return (
      <Navigate
        to={follow(
          params.get("section") === "delivery"
            ? "workbench/results"
            : "workbench/plan",
        )}
        replace
      />
    );
  if (page === "workbench") {
    const stage = pathname.split("/")[3];
    return stage === "plan" || stage === "commands" || stage === "results" ? (
      <ImplementationWorkbench scope={scope} cacheKey={key} stage={stage} />
    ) : (
      <Navigate to={follow("workbench/plan")} replace />
    );
  }
  if (page !== "pxe") return <Navigate to={follow("pxe")} replace />;
  if (tab === "images")
    return (
      <PxeConsole tab={tab}>
        <ImageLibrary
          cacheKey={key}
          canEdit={scope.permissions.includes("kickoff.scenario.prepare")}
        />
      </PxeConsole>
    );
  if (tab === "batches" && !creating)
    return (
      <PxeConsole tab={tab}>
        <PxeWorkspace scope={scope} cacheKey={key} />
      </PxeConsole>
    );
  const renderInput = (content: ReactNode) => (
    <PxeConsole tab={tab}>
      {creating ? (
        <PxeWorkspace scope={scope} cacheKey={key} creation={content} />
      ) : (
        content
      )}
    </PxeConsole>
  );
  const error =
    workspace.error || releases.error || singleRelease.error || scenario.error;
  if (error)
    return renderInput(
      <ErrorNotice
        error={error}
        retry={() => {
          if (workspace.error) void workspace.refetch();
          if (releases.error) void releases.refetch();
          if (singleRelease.error) void singleRelease.refetch();
          if (scenario.error) void scenario.refetch();
        }}
      />,
    );
  if (
    workspace.isPending ||
    (releases.isEnabled && releases.isPending) ||
    (scenario.isEnabled && scenario.isPending) ||
    (singleRelease.isEnabled && singleRelease.isPending)
  ) {
    return renderInput(<Skeleton className="h-72" />);
  }
  const manifest =
    workspace.data?.selected_manifest ??
    (!explicit ? workspace.data?.latest_manifest : undefined);
  const binding =
    release ??
    (manifest && (!explicit || manifest.release_id === explicit)
      ? manifest
      : undefined);
  const explicitManifest =
    (params.get("prepare") === "1" &&
      params.get("input") !== "1" &&
      !!release) ||
    (!scope.permissions.includes("provision.execute") &&
      !!release &&
      !params.has("input") &&
      !scenario.data?.planning_handoff);
  const handoff =
    scenario.data?.planning_handoff ?? workspace.data?.planning_handoff;
  const editing = params.get("input") === "1";
  const queryFor = (values: Record<string, string>) =>
    "/provision/pxe?" +
    new URLSearchParams({
      ...(scope.deployment && { deployment_id: scope.deployment }),
      ...(params.get("batch_id") && { batch_id: params.get("batch_id")! }),
      ...values,
    });
  if (creating && !binding && !editing) {
    return renderInput(
      <div className="space-y-3">
        <p className="text-sm text-muted-foreground">
          {w(
            "当前没有可用于创建批次的装机输入。先在装机输入中核对目标和配置，再发布。",
            "There is no published input for this batch. Review the target devices and configuration in Installation inputs, then publish.",
          )}
        </p>
        <Button size="sm" asChild>
          <Link to={queryFor({ view: "targets" })}>
            {w("查看装机输入", "View installation inputs")}
          </Link>
        </Button>
      </div>,
    );
  }
  if (!explicitManifest) {
    const released =
      binding &&
      (creating ||
        !handoff ||
        (binding.release_id === scenario.data?.current_release_id &&
          binding.cmdb_revision_id === handoff.cmdb_revision_id));
    if (
      !creating &&
      !editing &&
      released &&
      scope.permissions.includes("provision.execute")
    ) {
      return renderInput(
        <section className="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-card p-4">
          <div>
            <h2 className="font-semibold">
              {w("已发布的装机输入", "Published installation input")}
            </h2>
            <p className="mt-1 text-sm text-muted-foreground">
              <code title={binding.release_id}>
                {binding.release_id.slice(0, 8)}
              </code>
              {" · "}
              {w("固定 CMDB 版本", "Pinned CMDB revision")}{" "}
              <code title={binding.cmdb_revision_id}>
                {binding.cmdb_revision_id.slice(0, 8)}
              </code>
            </p>
          </div>
          <div className="flex flex-wrap gap-2">
            {scope.permissions.includes("kickoff.scenario.read") && (
              <Button size="sm" variant="outline" asChild>
                <Link
                  to={queryFor({
                    prepare: "1",
                    release_id: binding.release_id,
                  })}
                >
                  {w("查看装机清单", "View installation manifest")}
                </Link>
              </Button>
            )}
            {scope.permissions.includes("kickoff.scenario.prepare") && (
              <Button size="sm" variant="outline" asChild>
                <Link to={queryFor({ view: "targets", input: "1" })}>
                  {w("编辑装机输入", "Edit installation inputs")}
                </Link>
              </Button>
            )}
            <Button size="sm" asChild>
              <Link
                to={queryFor({
                  view: "batches",
                  new: "1",
                  release_id: binding.release_id,
                })}
              >
                {w("创建装机批次", "Create installation batch")}
              </Link>
            </Button>
          </div>
        </section>,
      );
    }
    const inputs = fallback ? [fallback, ...available] : available;
    return renderInput(
      <div className="space-y-4">
        {creating && released && inputs.length > 0 && (
          <div className="flex flex-wrap items-end gap-2">
            <label
              className="grid gap-1 text-sm font-medium"
              htmlFor="pxe-release"
            >
              {w("已发布的装机输入", "Published installation input")}
              <select
                id="pxe-release"
                className="h-9 rounded-md border bg-background px-3 text-sm focus-visible:outline-ring"
                value={binding.release_id}
                onChange={(event) => {
                  const id = event.target.value;
                  setParams(
                    (old) => {
                      const next = new URLSearchParams(old);
                      next.set("release_id", id);
                      return next;
                    },
                    { replace: true },
                  );
                }}
              >
                {inputs.map((source) => (
                  <option key={source.release_id} value={source.release_id}>
                    {source.release_id.slice(-8)} ·{" "}
                    {new Date(source.created_at).toLocaleString(i18n.language)}
                  </option>
                ))}
              </select>
            </label>
            {releases.hasNextPage && (
              <Button
                variant="ghost"
                size="sm"
                disabled={releases.isFetchingNextPage}
                onClick={() => void releases.fetchNextPage()}
              >
                {w("加载更多装机输入", "Load more installation inputs")}
              </Button>
            )}
          </div>
        )}
        {!editing &&
        released &&
        scope.permissions.includes("provision.execute") ? (
          <section className="space-y-3">
            <header className="mb-4 flex flex-wrap items-center justify-between border-b pb-3">
              <h2 className="font-semibold">
                {w("本期装机目标", "Installation targets")}
              </h2>
              {scope.permissions.includes("kickoff.scenario.read") && (
                <Button size="sm" variant="ghost" asChild>
                  <Link
                    to={queryFor({
                      prepare: "1",
                      return_to: "create",
                      release_id: binding.release_id,
                    })}
                  >
                    {w("查看装机清单", "View installation manifest")}
                  </Link>
                </Button>
              )}
            </header>
            <BatchTargets
              key={binding.release_id}
              scope={scope}
              cacheKey={key}
              releaseID={binding.release_id}
              revision={binding.cmdb_revision_id}
              manifest={
                manifest?.release_id === binding.release_id
                  ? manifest
                  : undefined
              }
              bootService={workspace.data?.boot_service}
              w={w}
              initialSelection={
                creating &&
                batchSelection?.release === binding.release_id &&
                batchSelection.ids.length <= 200
                  ? batchSelection.ids
                  : undefined
              }
              preparationHref={queryFor({
                prepare: "1",
                return_to: "create",
                release_id: binding.release_id,
              })}
              complete={(id) =>
                setParams(
                  new URLSearchParams(
                    queryFor({ view: "batches", batch_id: id }).split("?")[1],
                  ),
                )
              }
            />
          </section>
        ) : !editing && handoff ? (
          <PxePlanningTargets
            key={handoff.generation_id}
            handoff={handoff}
            cacheKey={key}
            profiles={workspace.data?.profiles ?? []}
            canEdit={scope.permissions.includes("kickoff.scenario.prepare")}
            configure={(ids) => {
              setSelection(
                ids ? { generation: handoff.generation_id, ids } : undefined,
              );
              setParams(
                new URLSearchParams(
                  queryFor({ view: "targets", input: "1" }).split("?")[1],
                ),
              );
            }}
          />
        ) : (
          <ProvisionReleasePreparation
            onBatch={(release, ids) => setBatchSelection({ release, ids })}
            initialTargets={
              handoff && selection?.generation === handoff.generation_id
                ? selection.ids
                : undefined
            }
          />
        )}
      </div>,
    );
  }
  const returnQuery = new URLSearchParams(params);
  returnQuery.delete("prepare");
  if (returnQuery.get("return_to") === "create") {
    returnQuery.delete("return_to");
    returnQuery.set("new", "1");
  }
  const returnHref =
    "/provision/pxe" + (returnQuery.size ? "?" + returnQuery : "");
  return (
    <PxeConsole tab="targets">
      <Preparation
        scope={scope}
        returnHref={returnHref}
        cacheKey={key}
        release={release}
        releases={fallback ? [...available, fallback] : available}
        manifest={workspace.data?.selected_manifest}
        moreReleases={
          releases.hasNextPage ? () => void releases.fetchNextPage() : undefined
        }
        gettingReleases={releases.isFetchingNextPage}
        kickoffLink={kickoffLink}
        selectRelease={(id) =>
          setParams((previous) => {
            const next = new URLSearchParams(previous);
            next.set("release_id", id);
            return next;
          })
        }
      />
    </PxeConsole>
  );
}

function Heading({ title }: { title: string }) {
  return <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>;
}
function Preparation({
  scope,
  returnHref,
  cacheKey,
  release,
  releases,
  manifest,
  kickoffLink,
  selectRelease,
  moreReleases,
  gettingReleases,
}: {
  scope: ProjectScope;
  returnHref: string;
  cacheKey: unknown[];
  release?: Release;
  releases: Release[];
  manifest?: Manifest | null;
  kickoffLink: string;
  selectRelease: (id: string) => void;
  moreReleases?: () => void;
  gettingReleases: boolean;
}) {
  const { t, i18n } = useTranslation();
  const p = (key: string) => t("provisionUI." + key);
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const cache = useQueryClient();
  const [detail, setDetail] = useState<Target>();
  const detailTrigger = useRef<HTMLButtonElement | null>(null);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const targetQuery = useInfiniteQuery({
    queryKey: [
      ...cacheKey,
      "preflight",
      release?.release_id,
      release?.cmdb_revision_id,
    ],
    enabled: !!release,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/provision/preflight", {
          signal,
          params: {
            query: {
              release_id: release!.release_id,
              cmdb_revision_id: release!.cmdb_revision_id,
              cursor: pageParam,
              limit: 50,
            },
          },
        })
        .then(unwrap),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const refresh = () =>
    cache.invalidateQueries({ queryKey: [...cacheKey, "workspace"] });
  const freeze = useMutation({
    mutationFn: async (chosen: Release) =>
      unwrap(
        await api.POST("/provision/manifests", {
          params: {
            header: {
              ...csrfHeaders(),
              "Idempotency-Key": "provision-manifest:" + chosen.release_id,
            },
          },
          body: {
            release_id: chosen.release_id,
            cmdb_revision_id: chosen.cmdb_revision_id,
          },
        }),
      ),
    onSuccess: refresh,
  });
  const confirm = useMutation({
    mutationFn: async (id: string) =>
      unwrap(
        await api.POST("/provision/manifests/{manifest_id}/confirm", {
          params: { path: { manifest_id: id }, header: csrfHeaders() },
        }),
      ),
    onSuccess: async () => {
      setConfirmOpen(false);
      await refresh();
    },
  });
  const pending = freeze.isPending || confirm.isPending;
  const creationQuery = new URLSearchParams(returnHref.split("?")[1]);
  creationQuery.set("new", "1");
  if (manifest) creationQuery.set("release_id", manifest.release_id);
  return (
    <div className="mx-auto max-w-7xl space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="space-y-2">
          <Button asChild size="sm" variant="ghost" className="-ml-2">
            <Link to={returnHref}>
              <ArrowLeft />
              {p("pxe")}
            </Link>
          </Button>
          <Heading title={p("preflight")} />
        </div>
        {manifest?.confirmed_at &&
          scope.permissions.includes("provision.execute") && (
            <Button asChild>
              <Link to={"/provision/pxe?" + creationQuery}>
                {p("continueToBatch")} <ArrowRight />
              </Link>
            </Button>
          )}
      </div>
      {!release && !releases.length ? (
        <section className="rounded-xl border bg-card p-7">
          <Server className="mb-3 size-6 text-primary" />
          <h2 className="font-semibold">{p("inputMissing")}</h2>
          <p className="mb-4 mt-1.5 max-w-xl text-sm text-muted-foreground">
            {p("inputMissingText")}
          </p>
          {scope.permissions.includes("kickoff.scenario.read") && (
            <Button asChild>
              <Link to={kickoffLink}>
                {p("openKickoff")} <ArrowRight />
              </Link>
            </Button>
          )}
        </section>
      ) : (
        <>
          <div className="flex flex-wrap items-end justify-between gap-3 rounded-xl border bg-card p-4">
            <div className="flex flex-wrap items-end gap-2">
              <div className="space-y-1.5">
                <Label htmlFor="provision-release">{p("release")}</Label>
                <Select
                  value={release?.release_id ?? ""}
                  onValueChange={(id) => {
                    setDetail(undefined);
                    freeze.reset();
                    confirm.reset();
                    selectRelease(id);
                  }}
                  disabled={pending}
                >
                  <SelectTrigger id="provision-release" className="min-w-56">
                    <SelectValue placeholder={p("choose")} />
                  </SelectTrigger>
                  <SelectContent>
                    {releases.map((r) => (
                      <SelectItem value={r.release_id} key={r.release_id}>
                        <DateValue value={r.created_at} /> ·{" "}
                        {t("provisionUI.devices", {
                          count: r.payload.targets.length,
                        })}{" "}
                        · {r.release_id.slice(0, 8)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </div>
              {moreReleases && (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={moreReleases}
                  disabled={gettingReleases}
                >
                  {p("next")}
                </Button>
              )}
            </div>
            {release && (
              <div className="flex flex-wrap items-center gap-2">
                <Badge variant="secondary">
                  {p(
                    manifest?.confirmed_at
                      ? "prepared"
                      : manifest
                        ? "frozen"
                        : "publishedInput",
                  )}
                </Badge>
                {manifest &&
                  !manifest.confirmed_at &&
                  scope.permissions.includes("provision.approve") && (
                    <Button
                      onClick={() => setConfirmOpen(true)}
                      disabled={pending}
                    >
                      {p("confirm")}
                    </Button>
                  )}
                {!manifest &&
                  scope.permissions.includes("provision.plan.write") && (
                    <Button
                      onClick={() => freeze.mutate(release)}
                      disabled={pending || !targetQuery.data}
                    >
                      {p("freeze")}
                    </Button>
                  )}
              </div>
            )}
          </div>
          <ErrorNotice error={freeze.error} />
          {release &&
            (targetQuery.isPending ? (
              <Skeleton className="h-64" />
            ) : targetQuery.error ? (
              <ErrorNotice
                error={targetQuery.error}
                retry={() => targetQuery.refetch()}
              />
            ) : (
              <section className="overflow-hidden rounded-xl border bg-card">
                <div className="flex flex-wrap items-start justify-between gap-3 border-b px-5 py-4">
                  <div>
                    <h2 className="font-semibold">
                      {p("workScope")}{" "}
                      <span className="ml-2 text-xs font-medium text-muted-foreground">
                        {t("provisionUI.devices", {
                          count: targetQuery.data!.pages[0].target_count,
                        })}
                      </span>
                    </h2>
                    <p className="mt-1 text-xs text-muted-foreground">
                      {p("hardwarePending")}
                    </p>
                  </div>
                  <div
                    className="text-xs text-muted-foreground"
                    title={release.cmdb_revision_id}
                  >
                    {p("revision")}{" "}
                    <span className="font-mono">
                      {release.cmdb_revision_id.slice(0, 8)}
                    </span>
                  </div>
                </div>
                <Table>
                  <TableHeader>
                    <TableRow>
                      {[
                        "asset",
                        "targetKind",
                        "model",
                        "boot",
                        "architecture",
                        "disk",
                      ].map((k) => (
                        <TableHead key={k}>{p(k)}</TableHead>
                      ))}
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {targetQuery
                      .data!.pages.flatMap((batch) => batch.items)
                      .map((asset) => (
                        <TableRow key={asset.asset_id}>
                          <TableCell>
                            <Button
                              variant="link"
                              className="h-auto p-0 text-left"
                              onClick={(event) => {
                                detailTrigger.current = event.currentTarget;
                                setDetail(asset);
                              }}
                            >
                              {asset.display_name}
                            </Button>
                          </TableCell>
                          <TableCell>
                            <PlanTargetKind target={asset} />
                          </TableCell>
                          <TableCell>{asset.model_name || p("none")}</TableCell>
                          <TableCell>
                            <div className="flex flex-wrap items-center gap-2">
                              {asset.boot_method}
                              <BmcState
                                bmc={asset.bmc}
                                required={asset.requires_bmc}
                                w={w}
                              />
                            </div>
                          </TableCell>
                          <TableCell>{asset.architecture}</TableCell>
                          <TableCell className="text-muted-foreground">
                            {asset.target_disk || p("none")}
                          </TableCell>
                        </TableRow>
                      ))}
                  </TableBody>
                </Table>
                {targetQuery.hasNextPage && (
                  <div className="border-t px-5 py-3">
                    <Button
                      variant="outline"
                      size="sm"
                      disabled={targetQuery.isFetchingNextPage}
                      onClick={() => targetQuery.fetchNextPage()}
                    >
                      {p("next")}
                    </Button>
                  </div>
                )}
              </section>
            ))}
        </>
      )}
      <Dialog
        open={confirmOpen}
        onOpenChange={(open) => {
          if (!confirm.isPending) setConfirmOpen(open);
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{p("confirm")}</DialogTitle>
            <DialogDescription>{p("confirmText")}</DialogDescription>
          </DialogHeader>
          <ErrorNotice error={confirm.error} />
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => setConfirmOpen(false)}
              disabled={confirm.isPending}
            >
              {p("cancel")}
            </Button>
            <Button
              onClick={() => manifest && confirm.mutate(manifest.manifest_id)}
              disabled={confirm.isPending || !manifest}
            >
              {p("confirm")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <TargetDetails
        target={detail}
        close={() => {
          setDetail(undefined);
          requestAnimationFrame(() => detailTrigger.current?.focus());
        }}
      />
    </div>
  );
}

function TargetDetails({
  target,
  close,
}: {
  target?: Target;
  close: () => void;
}) {
  const { t, i18n } = useTranslation();
  const p = (key: string) => t("provisionUI." + key);
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  return (
    <Sheet
      open={!!target}
      onOpenChange={(open) => {
        if (!open) close();
      }}
    >
      <SheetContent className="overflow-y-auto sm:max-w-lg">
        {target && (
          <>
            <SheetHeader>
              <SheetTitle>{target.display_name}</SheetTitle>
              <SheetDescription>{p("hardwarePending")}</SheetDescription>
            </SheetHeader>
            <div className="space-y-5 p-4 pt-0">
              {(target.bmc || target.requires_bmc) && (
                <div className="space-y-1 rounded-md border p-3 text-sm">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-medium">
                      {w("带外连接", "BMC access")}
                    </span>
                    <BmcState
                      bmc={target.bmc}
                      required={target.requires_bmc}
                      w={w}
                    />
                  </div>
                  {target.bmc?.endpoint && (
                    <p className="break-all font-mono text-xs text-muted-foreground">
                      {target.bmc.endpoint}
                    </p>
                  )}
                  {target.bmc?.message && (
                    <p className="text-muted-foreground">
                      {target.bmc.message}
                    </p>
                  )}
                </div>
              )}
              <dl className="grid grid-cols-2 gap-4">
                {target.asset_type && (
                  <div>
                    <dt className="mb-1 text-xs text-muted-foreground">
                      {p("targetKind")}
                    </dt>
                    <dd>
                      <PlanTargetKind target={target} />
                    </dd>
                  </div>
                )}
                {target.expected_gpu_count != null &&
                  target.expected_gpu_count > 0 && (
                    <div>
                      <dt className="text-xs text-muted-foreground">
                        {p("expectedGPU")}
                      </dt>
                      <dd className="mt-0.5 tabular-nums text-sm">
                        {target.expected_gpu_count}
                      </dd>
                    </div>
                  )}
                {Object.entries({
                  model: target.model_name,
                  serial: target.serial_number,
                  hostname: target.hostname,
                  architecture: target.architecture,
                  boot: target.boot_method,
                  network: target.boot_network,
                  disk: target.target_disk,
                }).map(([key, value]) => (
                  <div key={key}>
                    <dt className="text-xs text-muted-foreground">{p(key)}</dt>
                    <dd className="mt-0.5 break-words text-sm">
                      {value || p("none")}
                    </dd>
                  </div>
                ))}
              </dl>
              <div className="border-t pt-4 text-sm">
                <div className="text-xs text-muted-foreground">
                  {p("plannedImage")}
                </div>
                <code className="mt-1 block break-all text-xs">
                  {target.image_digest}
                </code>
              </div>
              {target.baseline && (
                <div className="border-t pt-4 text-sm">
                  <h3 className="mb-3 font-semibold">{p("baseline")}</h3>
                  <dl className="grid grid-cols-2 gap-2">
                    {Object.entries(target.baseline).map(([name, value]) => (
                      <div key={name}>
                        <dt className="text-xs text-muted-foreground">
                          {name}
                        </dt>
                        <dd>{value}</dd>
                      </div>
                    ))}
                  </dl>
                </div>
              )}
              <Button asChild variant="outline">
                <Link to={"/cmdb/assets/" + target.asset_id}>
                  {p("facts")} <ArrowRight />
                </Link>
              </Button>
            </div>
          </>
        )}
      </SheetContent>
    </Sheet>
  );
}
