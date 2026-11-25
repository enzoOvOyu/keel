import { useEffect, useMemo, useRef, useState } from "react";
import {
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";
import {
  Activity,
  ArrowRight,
  Box,
  Cpu,
  FlaskConical,
  LoaderCircle,
  Network,
  Play,
  RotateCcw,
  Search,
  Server,
  Square,
  Terminal,
} from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Checkbox } from "@keel/ui/components/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@keel/ui/components/dialog";
import { Input } from "@keel/ui/components/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import { cn } from "@keel/ui/lib/utils";
import { Link } from "@/routing";
import { DateValue } from "../admin/common";
import {
  acceptancePath,
  EmptyState,
  headingValue,
  newRequestKey,
  QueryMessage,
  Surface,
  useFilters,
  useValidationScope,
  writeHeaders,
} from "./shared";
import { scopeKey, selected } from "./delivery-api";
import { useSpecialistCopy } from "./SpecialistCopy";
import { shortBytes } from "./SpecialistCharts";
import {
  ProfessionalState,
  SpecialistResult,
  writeDuration,
  type ProfessionalTest,
} from "./SpecialistResults";
import { QualificationSuites } from "./QualificationSuites";

type Schema = components["schemas"];
type WorkspaceType = Schema["LifecycleProfessionalWorkspaceType"];
type WorkspaceData = Schema["LifecycleProfessionalWorkspace"];
type Profile = Schema["LifecycleProfessionalProfile"];
type Target = Schema["LifecycleProfessionalTarget"];
type Scope = Schema["LifecycleDeliveryScope"];
type Phase = Schema["LifecycleDeliveryPhase"];
type Launch = Schema["LifecycleProfessionalLaunch"];
type NetworkPath = Schema["LifecycleProfessionalNetworkPath"];
type NetworkSelection = Pick<
  Launch,
  "network_plane_id" | "network_port_ids" | "backup_network_port_ids"
>;

const scopeTypes = [
  "project",
  "rack",
  "asset",
  "fabric_delivery",
  "provision_delivery",
  "network_group",
  "unplaced",
] as const satisfies Scope["type"][];

const destination = {
  gpu_communication: {
    title: "communication",
    description: "communicationContext",
    icon: Cpu,
  },
  stability: {
    title: "stability",
    description: "stabilityContext",
    icon: Activity,
  },
  network: { title: "network", icon: Network },
  baseline: { title: "baseline", icon: Server },
} as const;

const toolNames: Record<Profile["kind"], string> = {
  nccl: "NCCL",
  nvbandwidth: "NVBandwidth",
  rdma: "RDMA",
  network_failover: "Failover",
  dcgm: "DCGM",
  hpl: "HPL",
  hpl_mxp: "HPL-MxP",
  fio: "fio",
  workload: "Workload",
  cpu: "CPU",
  memory_bandwidth: "STREAM",
  cuda_functional: "CUDA",
  software_packages: "SBOM",
};

const active = (state?: string) => state === "queued" || state === "running";
const networkKind = (kind: Profile["kind"]) =>
  kind === "rdma" || kind === "network_failover";
const sameMembers = (a: string[], b: string[]) => {
  const members = new Set(b);
  return a.length === b.length && a.every((id) => members.has(id));
};

function workspaceQuery(
  workspace: WorkspaceType,
  scope?: Pick<Scope, "type" | "id">,
  phase?: Phase,
) {
  return { workspace, scope_type: scope?.type, scope_id: scope?.id, phase };
}

export function GpuCommunicationWorkspace() {
  return <SpecialistTestPanel workspace="gpu_communication" />;
}

export function LoadStabilityWorkspace() {
  return <SpecialistTestPanel workspace="stability" />;
}

export function SpecialistTestPanel({
  workspace,
  scope: suppliedScope,
  phase: suppliedPhase,
  compact = false,
  readOnly = false,
}: {
  workspace: WorkspaceType;
  scope?: Scope;
  phase?: Phase;
  compact?: boolean;
  readOnly?: boolean;
}) {
  const t = useSpecialistCopy();
  const context = useValidationScope();
  const [params, update] = useFilters();
  const queryType = selected(scopeTypes, params.get("scope_type"));
  const scope =
    suppliedScope ??
    (queryType
      ? { type: queryType, id: params.get("scope_id") ?? undefined }
      : undefined);
  const phase =
    suppliedPhase ??
    selected(
      ["planning", "network_implementation", "installed"] as const,
      params.get("phase"),
    ) ??
    (workspace === "network" ? "network_implementation" : "installed");
  const queryContext = workspaceQuery(workspace, scope, phase);
  const rootKey = useMemo(
    () => [...context.key, "professional-tests"],
    [context.key],
  );
  const key = [
    ...rootKey,
    "workspace",
    workspace,
    phase,
    scope?.type,
    scope?.id,
  ];
  const cache = useQueryClient();
  const base = useInfiniteQuery({
    queryKey: key,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ signal, pageParam }) =>
      unwrap(
        await api.GET("/validation/professional-tests", {
          signal,
          params: { query: { ...queryContext, target_cursor: pageParam } },
        }),
      ),
    getNextPageParam: (page) => page.target_next_cursor,
  });
  const workspaceData = base.data?.pages[0];
  const testCursor =
    params.get("test_workspace") === workspace
      ? (params.get("test_cursor") ?? undefined)
      : undefined;
  const archive = useQuery({
    queryKey: [...key, "history", testCursor],
    enabled: !!testCursor,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/professional-tests", {
          signal,
          params: { query: { ...queryContext, cursor: testCursor } },
        }),
      ),
  });
  const history = testCursor ? archive.data : workspaceData;
  const desiredRunId =
    params.get("test_workspace") === workspace ? params.get("test_id") : null;
  const resultPanel = useRef<HTMLDivElement>(null);
  const lastFocusedRun = useRef<string | null>(null);
  useEffect(() => {
    if (
      !workspaceData ||
      !desiredRunId ||
      lastFocusedRun.current === desiredRunId
    )
      return;
    lastFocusedRun.current = desiredRunId;
    resultPanel.current?.focus({ preventScroll: true });
    resultPanel.current?.scrollIntoView({ block: "start" });
  }, [workspaceData, desiredRunId]);
  const currentId = desiredRunId || history?.runs[0]?.id;
  const runQueryKey = [...rootKey, "run", currentId];
  const details = useQuery({
    queryKey: runQueryKey,
    enabled: !!workspaceData && !!currentId,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/professional-tests/{test_id}", {
          signal,
          params: { path: { test_id: currentId! } },
        }),
      ),
    refetchInterval: (query) =>
      active(query.state.data?.state) ? 2000 : false,
  });
  const previousStatus = useRef<{ id: string; state: string }>(undefined);
  useEffect(() => {
    const result = details.data;
    if (!result) return;
    const prior = previousStatus.current;
    previousStatus.current = { id: result.id, state: result.state };
    // 只在已观察执行到达终态时刷新，历史记录切换不会触发工作区全量重读。
    if (prior?.id === result.id && active(prior.state) && !active(result.state))
      void cache.invalidateQueries({ queryKey: context.key });
  }, [details.data, cache, context.key]);

  const targets = [
    ...new Map(
      base.data?.pages
        .flatMap((page) => page.targets)
        .map((target) => [target.id, target] as const),
    ).values(),
  ];
  const names = new Map(targets.map((target) => [target.id, target.label]));
  const scopedRun =
    details.data &&
    workspaceData &&
    details.data.profile.workspace === workspace &&
    (desiredRunId === details.data.id ||
      ((details.data.phase ?? "installed") === (workspaceData.phase ?? phase) &&
        (workspaceData.scope.type === "project" ||
          scopeKey(workspaceData.scope) === scopeKey(details.data.scope) ||
          history?.runs.some((run) => run.id === details.data.id) ||
          details.data.target_ids.every((id) => names.has(id)))))
      ? details.data
      : undefined;
  const selectRun = (id: string) =>
    update({ test_workspace: workspace, test_id: id }, false);

  const canRun =
    !readOnly &&
    context.permissions.includes("validation.run") &&
    context.permissions.includes("autojobs.execution.launch");
  const canCancel =
    !readOnly && context.permissions.includes("autojobs.execution.manage");
  const [submission, setSubmission] = useState<{
    plan: Launch;
    profile: Profile;
    oldRevision?: string;
    planeLabel?: string;
  }>();
  const [cancelId, setCancelId] = useState<string>();
  const trigger = useRef<HTMLElement>(null);
  const restoreFocus = (event: Event) => {
    if (!trigger.current?.isConnected) return;
    event.preventDefault();
    trigger.current.focus({ preventScroll: true });
  };
  const request = useRef<{ body: string; key: string }>(undefined);
  const cancelRequest = useRef<{ id: string; key: string }>(undefined);
  const launchTest = useMutation({
    mutationFn: async (body: Launch) => {
      const json = JSON.stringify(body);
      if (request.current?.body !== json)
        request.current = { body: json, key: newRequestKey() };
      return unwrap(
        await api.POST("/validation/professional-tests", {
          params: { header: writeHeaders(request.current.key) },
          body,
        }),
      );
    },
    onSuccess: (run) => {
      request.current = undefined;
      cache.setQueryData([...rootKey, "run", run.id], run);
      void cache.invalidateQueries({ queryKey: rootKey });
      update(
        { test_workspace: workspace, test_id: run.id, test_cursor: undefined },
        false,
      );
      setSubmission(undefined);
    },
  });
  const cancelTest = useMutation({
    mutationFn: async (id: string) => {
      if (cancelRequest.current?.id !== id)
        cancelRequest.current = { id, key: newRequestKey() };
      return unwrap(
        await api.POST("/auto-jobs/executions/{execution_id}/cancel", {
          params: {
            path: { execution_id: id },
            header: writeHeaders(cancelRequest.current.key),
          },
        }),
      );
    },
    onSuccess: (_, id) => {
      cancelRequest.current = undefined;
      setCancelId(undefined);
      void cache.invalidateQueries({ queryKey: [...rootKey, "run", id] });
      void cache.invalidateQueries({ queryKey: key });
    },
  });

  const openSubmission = (
    profile: Profile,
    targetIds: string[],
    previous?: ProfessionalTest,
    selectedPaths?: NetworkSelection,
  ) => {
    if (
      !workspaceData?.actual_revision_id ||
      !workspaceData.planning_revision_id
    )
      return;
    trigger.current =
      document.activeElement instanceof HTMLElement
        ? document.activeElement
        : null;
    launchTest.reset();
    const networkPlane = networkKind(profile.kind)
      ? (selectedPaths?.network_plane_id ??
        previous?.network_plane_id ??
        (workspaceData.scope.type === "network_group"
          ? workspaceData.scope.id
          : undefined))
      : undefined;
    setSubmission({
      profile,
      oldRevision: previous?.actual_revision_id,
      planeLabel: targets
        .flatMap((target) => target.network_paths ?? [])
        .find((path) => path.plane_id === networkPlane)?.plane_name,
      plan: {
        profile_id: profile.id,
        scope: { type: workspaceData.scope.type, id: workspaceData.scope.id },
        target_ids: targetIds,
        phase: workspaceData.phase ?? phase,
        network_plane_id: networkPlane,
        network_port_ids:
          selectedPaths?.network_port_ids ?? previous?.network_port_ids,
        backup_network_port_ids:
          selectedPaths?.backup_network_port_ids ??
          previous?.backup_network_port_ids,
        planning_revision_id: workspaceData.planning_revision_id,
        actual_revision_id: workspaceData.actual_revision_id,
        previous_id: previous?.id,
      },
    });
  };

  const route = destination[workspace];
  const Icon = route.icon;
  const historyView = (
    <RunHistory
      items={history?.runs ?? []}
      selectedId={currentId}
      pending={!!testCursor && archive.isPending}
      error={archive.error}
      retry={() => void archive.refetch()}
      onSelect={selectRun}
      firstPage={
        testCursor ? () => update({ test_cursor: undefined }, false) : undefined
      }
      nextPage={
        history?.next_cursor
          ? () =>
              update(
                { test_workspace: workspace, test_cursor: history.next_cursor },
                false,
              )
          : undefined
      }
    />
  );
  const matchedRetryProfile = workspaceData?.profiles.find(
    (p) => p.id === scopedRun?.profile.id,
  );
  const retryable =
    scopedRun &&
    matchedRetryProfile &&
    workspaceData?.actual_revision_id &&
    (scopedRun.phase ?? "installed") === (workspaceData.phase ?? phase) &&
    scopeKey(scopedRun.scope) === scopeKey(workspaceData.scope) &&
    !active(scopedRun.state);
  const result = (
    <div
      ref={resultPanel}
      tabIndex={-1}
      className="min-w-0 space-y-3 scroll-mt-4 focus-visible:outline-1 focus-visible:outline-ring"
    >
      <QueryMessage
        pending={!!currentId && details.isPending}
        error={details.error}
        retry={() => void details.refetch()}
      />
      {details.data && !scopedRun && (
        <Surface>
          <EmptyState title={t("scopeMismatch")} />
        </Surface>
      )}
      {scopedRun && (
        <>
          {(scopedRun.phase ?? "installed") !==
            (workspaceData?.phase ?? phase) && (
            <Button
              size="sm"
              variant="outline"
              onClick={() =>
                update(
                  {
                    phase: scopedRun.phase ?? "installed",
                    test_cursor: undefined,
                    suite_cursor: undefined,
                    suite_id: undefined,
                  },
                  false,
                )
              }
            >
              {t("openRecordedPhase")}
              <ArrowRight aria-hidden />
            </Button>
          )}
          {((canRun && retryable) ||
            (canCancel && active(scopedRun.state))) && (
            <div className="flex flex-wrap justify-end gap-2">
              {canRun && retryable && (
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() =>
                    openSubmission(
                      matchedRetryProfile,
                      scopedRun.target_ids,
                      scopedRun,
                    )
                  }
                >
                  <RotateCcw aria-hidden />
                  {t("retry")}
                </Button>
              )}
              {canCancel && active(scopedRun.state) && (
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() => {
                    trigger.current =
                      document.activeElement instanceof HTMLElement
                        ? document.activeElement
                        : null;
                    cancelTest.reset();
                    setCancelId(scopedRun.id);
                  }}
                >
                  <Square aria-hidden />
                  {t("cancelTest")}
                </Button>
              )}
            </div>
          )}
          {!suppliedScope &&
            workspaceData &&
            scopeKey(scopedRun.scope) !== scopeKey(workspaceData.scope) && (
              <Button
                size="sm"
                variant="outline"
                onClick={() =>
                  update(
                    {
                      scope_type: scopedRun.scope.type,
                      scope_id: scopedRun.scope.id,
                      test_cursor: undefined,
                    },
                    false,
                  )
                }
              >
                {t("focusScope")}
                <ArrowRight aria-hidden />
              </Button>
            )}
          <SpecialistResult
            key={scopedRun.id}
            run={scopedRun}
            names={names}
            targets={targets}
            onSelectRun={selectRun}
          />
        </>
      )}
      {!currentId && (
        <Surface className="border-dashed">
          <EmptyState title={t("noRuns")} />
        </Surface>
      )}
    </div>
  );

  const composer = workspaceData && (
    <Composer
      key={
        workspace +
        ":" +
        scopeKey(workspaceData.scope) +
        ":" +
        workspaceData.actual_revision_id
      }
      data={workspaceData}
      targets={targets}
      hasMore={base.hasNextPage}
      fetchingMore={base.isFetchingNextPage}
      loadMore={() => void base.fetchNextPage()}
      loadError={base.isFetchNextPageError ? base.error : undefined}
      canRun={canRun}
      onLaunch={openSubmission}
      compact={compact}
    />
  );

  return (
    <section
      className="min-w-0 space-y-4 scroll-mt-4"
      aria-label={t(route.title)}
    >
      {compact ? (
        <h2 className="flex items-center gap-2 text-base font-semibold">
          <Icon className="size-4 text-primary" aria-hidden />
          {t(route.title)}
        </h2>
      ) : (
        <header className="flex flex-wrap items-start justify-between gap-3">
          <div>
            <h1 className="flex items-center gap-2.5 text-2xl font-semibold tracking-tight">
              <Icon className="size-6 text-primary" aria-hidden />
              {t(route.title)}
            </h1>
            {"description" in route && (
              <p className="mt-1 text-sm text-muted-foreground">
                {t(route.description)}
              </p>
            )}
          </div>
          {workspaceData && (
            <div className="flex flex-wrap items-center gap-2 rounded-lg border bg-card px-3 py-2 text-xs">
              <span className="text-muted-foreground">{t("context")}</span>
              <span className="font-medium">
                {workspaceData.scope.label || t("projectScope")}
              </span>
              {workspaceData.actual_revision_id && (
                <code
                  className="border-l pl-2 tabular-nums text-muted-foreground"
                  title={workspaceData.actual_revision_id}
                >
                  {headingValue(workspaceData.actual_revision_id)}
                </code>
              )}
              {phase !== "installed" && (
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() =>
                    update(
                      {
                        phase: "installed",
                        test_id: undefined,
                        test_cursor: undefined,
                        suite_id: undefined,
                        suite_cursor: undefined,
                      },
                      false,
                    )
                  }
                >
                  {t("useInstalledPhase")}
                  <ArrowRight aria-hidden />
                </Button>
              )}
              {!suppliedScope && scope && scope.type !== "project" && (
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() =>
                    update(
                      {
                        scope_type: undefined,
                        scope_id: undefined,
                        test_id: undefined,
                        test_cursor: undefined,
                        suite_cursor: undefined,
                        suite_id: undefined,
                      },
                      false,
                    )
                  }
                >
                  {t("projectScopeAction")}
                </Button>
              )}
            </div>
          )}
        </header>
      )}
      <QueryMessage
        pending={base.isPending}
        error={!workspaceData ? base.error : undefined}
        retry={() => void base.refetch()}
      />
      {workspaceData && (
        <QualificationSuites
          scope={workspaceData.scope}
          phase={workspaceData.phase ?? phase}
          names={names}
          canRun={canRun && !!workspaceData.actual_revision_id}
          workspace={workspace}
        />
      )}
      {workspaceData &&
        (workspace === "gpu_communication" && !compact ? (
          <div className="grid min-w-0 items-start gap-4 xl:grid-cols-[minmax(17rem,22rem)_minmax(0,1fr)]">
            <div className="min-w-0 space-y-4">
              {composer}
              {historyView}
            </div>
            {result}
          </div>
        ) : (
          <>
            {composer}
            <div className="grid min-w-0 items-start gap-4 2xl:grid-cols-[minmax(0,1fr)_minmax(16rem,21rem)]">
              {result}
              {historyView}
            </div>
          </>
        ))}
      <Dialog
        open={!!submission}
        onOpenChange={(open) => {
          if (!open && !launchTest.isPending) setSubmission(undefined);
        }}
      >
        {submission && (
          <DialogContent onCloseAutoFocus={restoreFocus}>
            <DialogHeader>
              <DialogTitle>
                {t(submission.plan.previous_id ? "retry" : "launch")}
              </DialogTitle>
              <DialogDescription>
                {submission.profile.label} ·{" "}
                {t(`unit_${submission.profile.unit}`)}
              </DialogDescription>
            </DialogHeader>
            <dl className="grid gap-2 rounded-lg border bg-muted/30 px-3 py-3 text-sm sm:grid-cols-[max-content_minmax(0,1fr)]">
              <dt className="text-muted-foreground">{t("target")}</dt>
              <dd>
                {t("members", { count: submission.plan.target_ids.length })}
              </dd>
              {submission.plan.network_plane_id && (
                <>
                  <dt className="text-muted-foreground">{t("plane")}</dt>
                  <dd
                    className="break-words"
                    title={submission.plan.network_plane_id}
                  >
                    {submission.planeLabel ??
                      headingValue(submission.plan.network_plane_id)}
                  </dd>
                </>
              )}
              <dt className="text-muted-foreground">
                {t("testTargetSnapshot")}
              </dt>
              <dd className="min-w-0 break-all font-mono text-xs">
                {submission.plan.actual_revision_id}
              </dd>
              <dt className="text-muted-foreground">{t("planningSnapshot")}</dt>
              <dd className="min-w-0 break-all font-mono text-xs">
                {submission.plan.planning_revision_id}
              </dd>
            </dl>
            <ul className="max-h-40 divide-y overflow-auto rounded-lg border px-3 text-sm">
              {submission.plan.target_ids.map((id) => {
                const primary = submission.plan.network_port_ids?.[id];
                const backup = submission.plan.backup_network_port_ids?.[id];
                return (
                  <li key={id} className="break-words py-1.5" title={id}>
                    {names.get(id) ?? id}
                    {primary && (
                      <span className="mt-1 block text-xs text-muted-foreground">
                        {t(backup ? "primaryPort" : "measuredPort")}{" "}
                        <code title={primary}>{headingValue(primary)}</code>
                        {backup && (
                          <>
                            {" "}
                            · {t("backupPort")}{" "}
                            <code title={backup}>{headingValue(backup)}</code>
                          </>
                        )}
                      </span>
                    )}
                  </li>
                );
              })}
            </ul>
            {submission.oldRevision &&
              submission.oldRevision !== submission.plan.actual_revision_id && (
                <p className="text-sm text-warning">
                  {t("changedRevision", {
                    prior: headingValue(submission.oldRevision),
                    current: headingValue(submission.plan.actual_revision_id),
                  })}
                </p>
              )}
            <QueryMessage error={launchTest.error} />
            <DialogFooter>
              <Button
                variant="outline"
                disabled={launchTest.isPending}
                onClick={() => setSubmission(undefined)}
              >
                {t("back")}
              </Button>
              <Button
                disabled={launchTest.isPending}
                onClick={() => launchTest.mutate(submission.plan)}
              >
                {launchTest.isPending ? (
                  <LoaderCircle className="animate-spin" aria-hidden />
                ) : (
                  <Play aria-hidden />
                )}
                {t("confirm")}
              </Button>
            </DialogFooter>
          </DialogContent>
        )}
      </Dialog>
      <Dialog
        open={!!cancelId}
        onOpenChange={(open) => {
          if (!open && !cancelTest.isPending) setCancelId(undefined);
        }}
      >
        <DialogContent onCloseAutoFocus={restoreFocus}>
          <DialogHeader>
            <DialogTitle>{t("cancelTest")}</DialogTitle>
            <DialogDescription>{t("cancelDescription")}</DialogDescription>
          </DialogHeader>
          <QueryMessage error={cancelTest.error} />
          <DialogFooter>
            <Button
              variant="outline"
              disabled={cancelTest.isPending}
              onClick={() => setCancelId(undefined)}
            >
              {t("back")}
            </Button>
            <Button
              variant="destructive"
              disabled={cancelTest.isPending || !cancelId}
              onClick={() => cancelTest.mutate(cancelId!)}
            >
              {t("cancelTest")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </section>
  );
}

function Composer({
  data,
  targets,
  hasMore,
  fetchingMore,
  loadMore,
  loadError,
  canRun,
  onLaunch,
  compact,
}: {
  data: WorkspaceData;
  targets: Target[];
  hasMore: boolean;
  fetchingMore: boolean;
  loadMore: () => void;
  loadError: unknown;
  canRun: boolean;
  onLaunch: (
    profile: Profile,
    targetIds: string[],
    previous?: ProfessionalTest,
    paths?: NetworkSelection,
  ) => void;
  compact: boolean;
}) {
  const t = useSpecialistCopy();
  const context = useValidationScope();
  const [chosen, setChosen] = useState<string>();
  const profile =
    data.profiles.find((p) => p.id === chosen) ?? data.profiles[0];
  const title = t("profile");
  if (
    !profile ||
    !data.planning_revision_id ||
    !data.actual_revision_id ||
    !targets.length
  ) {
    const showPlanLink =
      !profile && context.permissions.includes("validation.signoff");
    return (
      <Surface title={title}>
        <EmptyState
          title={
            data.reason === "professional_planning_missing"
              ? t("noPlanning")
              : data.reason === "professional_network_delivery_missing"
                ? t("noNetworkDelivery")
                : data.reason === "professional_network_targets_missing"
                  ? t("noNetworkTargets")
                  : data.reason === "professional_installation_missing"
                    ? t("noActual")
                    : data.reason === "professional_targets_missing"
                      ? t("noTargets")
                      : t(!profile ? "profilesMissing" : "noActual")
          }
        >
          {showPlanLink && (
            <Button variant="outline" size="sm" asChild>
              <Link to={acceptancePath + "?qualification_view=plan"}>
                {t("openPlan")}
                <ArrowRight aria-hidden />
              </Link>
            </Button>
          )}
        </EmptyState>
      </Surface>
    );
  }
  return (
    <Surface
      title={title}
      action={
        <span className="text-xs text-muted-foreground">
          {t("members", { count: targets.length })}
          {hasMore ? "+" : ""}
        </span>
      }
    >
      <div className={cn("p-4", compact ? "space-y-3" : "space-y-4")}>
        <Select value={profile.id} onValueChange={setChosen}>
          <SelectTrigger aria-label={t("chooseProfile")} className="w-full">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {data.profiles.map((p) => (
              <SelectItem key={p.id} value={p.id}>
                {p.label} ·{" "}
                {p.kind === "network_failover"
                  ? t("failover")
                  : toolNames[p.kind]}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <TargetPicker
          key={profile.id}
          profile={profile}
          targets={targets}
          hasMore={hasMore}
          fetchingMore={fetchingMore}
          loadMore={loadMore}
          loadError={loadError}
          runs={data.runs}
          canRun={canRun}
          activePlane={
            data.scope.type === "network_group" ? data.scope.id : undefined
          }
          onLaunch={(ids, paths) => onLaunch(profile, ids, undefined, paths)}
        />
      </div>
    </Surface>
  );
}

function targetGroups(targets: Target[]) {
  const racks = new Map<string, { name?: string; targets: Target[] }>();
  for (const target of targets) {
    const id = target.rack_id ?? "_";
    const rack = racks.get(id);
    if (rack) rack.targets.push(target);
    else racks.set(id, { name: target.rack_label, targets: [target] });
  }
  return racks;
}

type PortPath = NetworkPath & { local_port_id: string; remote_port_id: string };

const differentPaths = (primary: PortPath, backup: PortPath) =>
  primary.local_port_id !== backup.local_port_id &&
  primary.remote_port_id !== backup.remote_port_id &&
  primary.transport === backup.transport;

function hostPorts(target: Target, transport: unknown) {
  const planes = new Map<string, Map<string, PortPath>>();
  for (const path of target.network_paths ?? []) {
    if (
      !path.observed ||
      !path.local_port_id ||
      !path.remote_port_id ||
      !path.transport ||
      (typeof transport === "string" &&
        transport &&
        transport !== "rdma" &&
        transport !== path.transport)
    )
      continue;
    const ports = planes.get(path.plane_id) ?? new Map();
    ports.set(path.local_port_id, {
      ...path,
      local_port_id: path.local_port_id,
      remote_port_id: path.remote_port_id,
    });
    planes.set(path.plane_id, ports);
  }
  return planes;
}

function TargetPicker({
  profile,
  targets,
  hasMore,
  fetchingMore,
  loadMore,
  loadError,
  runs,
  canRun,
  activePlane,
  onLaunch,
}: {
  profile: Profile;
  targets: Target[];
  hasMore: boolean;
  fetchingMore: boolean;
  loadMore: () => void;
  loadError: unknown;
  runs: ProfessionalTest[];
  canRun: boolean;
  activePlane?: string;
  onLaunch: (ids: string[], paths?: NetworkSelection) => void;
}) {
  const t = useSpecialistCopy();
  const [chosenGroup, setGroup] = useState(0);
  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const [search, setSearch] = useState("");
  const [rackScope, setRackScope] = useState("_");
  const [planeId, setPlane] = useState<string>();
  const [portChoices, setPortChoices] = useState<
    Record<string, { primary?: string; backup?: string }>
  >({});
  const groups = profile.target_groups ?? [];
  const pinned = groups.length > 0;
  const ids = pinned ? (groups[chosenGroup] ?? groups[0] ?? []) : selectedIds;
  const names = new Map(targets.map((target) => [target.id, target.label]));
  const units = targetGroups(targets);
  const isRack = profile.unit === "rack" || profile.unit === "multi_rack";
  const single = profile.unit === "asset" || profile.unit === "node";
  const available = [...units.entries()].filter(
    ([id]) => !isRack || id !== "_",
  );
  const visible = targets.filter(
    (target) =>
      (rackScope === "_" || target.rack_id === rackScope) &&
      (!search.trim() ||
        [target.label, target.rack_label, target.id].some((value) =>
          value?.toLowerCase().includes(search.trim().toLowerCase()),
        )),
  );
  const allSelected = new Set(ids);
  const pickedTargets = targets.filter((target) => allSelected.has(target.id));
  const network = networkKind(profile.kind);
  const failover = profile.kind === "network_failover";
  const endpointPorts =
    network && pickedTargets.length === 2
      ? pickedTargets.map((target) => ({
          target,
          planes: hostPorts(target, profile.configuration.transport),
        }))
      : [];
  const commonPlanes = new Map<string, PortPath>();
  for (const [candidate, first] of endpointPorts[0]?.planes ?? []) {
    const other = endpointPorts[1]?.planes.get(candidate);
    if (!other) continue;
    const eligible = (ports: PortPath[]) =>
      failover
        ? ports.filter((primary) =>
            ports.some((standby) => differentPaths(primary, standby)),
          )
        : ports;
    const left = eligible(Array.from(first.values()));
    const right = eligible(Array.from(other.values()));
    const representative = left.find((path) =>
      right.some((peer) => peer.transport === path.transport),
    );
    if (representative) commonPlanes.set(candidate, representative);
  }
  const plane =
    planeId && commonPlanes.has(planeId)
      ? planeId
      : commonPlanes.size === 1
        ? commonPlanes.keys().next().value
        : activePlane && commonPlanes.has(activePlane)
          ? activePlane
          : undefined;
  const planeTransport = plane ? commonPlanes.get(plane)?.transport : undefined;
  const endpointRows = plane
    ? endpointPorts.map(({ target, planes }) => {
        const all = Array.from(planes.get(plane)?.values() ?? [])
          .filter((path) => path.transport === planeTransport)
          .sort((a, b) => a.local_port_id.localeCompare(b.local_port_id));
        const options = failover
          ? all.filter((primary) =>
              all.some((backup) => differentPaths(primary, backup)),
            )
          : all;
        const key = plane + "/" + target.id;
        const choice = portChoices[key];
        const primary =
          options.find((item) => item.local_port_id === choice?.primary) ??
          (options.length === (failover ? 2 : 1) ? options[0] : undefined);
        const backups =
          failover && primary
            ? all.filter((backup) => differentPaths(primary, backup))
            : [];
        const backup =
          backups.find((item) => item.local_port_id === choice?.backup) ??
          (backups.length === 1 ? backups[0] : undefined);
        return { target, key, options, primary, backups, backup };
      })
    : [];
  const exactPorts =
    endpointRows.length === 2 &&
    endpointRows.every(
      ({ primary, backup }) => primary && (!failover || backup),
    );
  const networkSelection: NetworkSelection | undefined = exactPorts
    ? {
        network_plane_id: plane,
        network_port_ids: Object.fromEntries(
          endpointRows.map(({ target, primary }) => [
            target.id,
            primary!.local_port_id,
          ]),
        ),
        backup_network_port_ids: failover
          ? Object.fromEntries(
              endpointRows.map(({ target, backup }) => [
                target.id,
                backup!.local_port_id,
              ]),
            )
          : undefined,
      }
    : undefined;
  const knownExpectedGPUs =
    pickedTargets.length === ids.length &&
    pickedTargets.every((target) => target.expected_gpu_count !== undefined);
  const expectedGPUs = knownExpectedGPUs
    ? pickedTargets.reduce(
        (sum, target) => sum + (target.expected_gpu_count ?? 0),
        0,
      )
    : undefined;
  const racks = new Set(
    targets
      .filter((target) => allSelected.has(target.id) && target.rack_id)
      .map((target) => target.rack_id),
  );
  const rackComplete = [...racks].every((rack) =>
    units.get(rack!)?.targets.every((target) => allSelected.has(target.id)),
  );
  const missing = network
    ? ids.length !== 2
      ? "rdmaPair"
      : endpointPorts.length !== 2
        ? "loadEndpoints"
        : !plane
          ? failover && !commonPlanes.size
            ? "redundancyMissing"
            : "planeMissing"
          : !exactPorts
            ? "portsMissing"
            : undefined
    : pinned
      ? undefined
      : single && ids.length !== 1
        ? "singleTarget"
        : profile.unit === "rack" &&
            (racks.size !== 1 || !rackComplete || hasMore)
          ? "singleRack"
          : profile.unit === "multi_rack" &&
              (racks.size < 2 || !rackComplete || hasMore)
            ? "multipleRacks"
            : profile.unit === "multi_node" && ids.length < 2
              ? "multipleNodes"
              : undefined;
  const existing = runs.some(
    (item) =>
      item.profile.id === profile.id &&
      active(item.state) &&
      (!network ||
        !plane ||
        !item.network_plane_id ||
        item.network_plane_id === plane) &&
      sameMembers(item.target_ids, ids),
  );

  const switchOne = (id: string, checked: boolean) =>
    setSelectedIds((old) =>
      checked
        ? single
          ? [id]
          : [...new Set([...old, id])].slice(network ? -2 : 0)
        : old.filter((current) => current !== id),
    );
  const switchRack = (members: Target[], checked: boolean) => {
    const rackIds = members.map((target) => target.id);
    setSelectedIds((old) =>
      profile.unit === "rack"
        ? checked
          ? rackIds
          : []
        : checked
          ? [...new Set([...old, ...rackIds])]
          : old.filter((id) => !rackIds.includes(id)),
    );
  };
  return (
    <div className="min-w-0 space-y-3">
      <div className="flex flex-wrap items-center gap-2 text-xs">
        <span className="inline-flex items-center gap-1.5 rounded-md bg-muted px-2 py-1 font-medium">
          <Terminal className="size-3.5" aria-hidden />
          {profile.kind === "network_failover"
            ? t("failover")
            : toolNames[profile.kind]}
        </span>
        <span className="text-muted-foreground">
          {t(`unit_${profile.unit}`)}
        </span>
        {profile.required && (
          <span className="rounded-md bg-primary/10 px-2 py-1 font-medium text-primary">
            {t("required")}
          </span>
        )}
      </div>
      <ProtocolParameters profile={profile} />
      {pinned ? (
        <div className="space-y-2">
          <Select
            value={String(chosenGroup)}
            onValueChange={(value) => setGroup(Number(value))}
          >
            <SelectTrigger aria-label={t("selectGroup")} className="w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {groups.map((group, index) => (
                <SelectItem key={index} value={String(index)}>
                  {group.length === 1 && names.has(group[0]!)
                    ? names.get(group[0]!)
                    : t("group", { index: index + 1, count: group.length })}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <ul className="max-h-40 divide-y overflow-auto rounded-lg border px-3 text-[13px]">
            {ids.map((id) => (
              <li className="break-words py-1.5" key={id} title={id}>
                {names.get(id) ?? id}
              </li>
            ))}
          </ul>
        </div>
      ) : (
        <div className="space-y-2">
          {!isRack && (
            <div className="relative">
              <Search
                className="pointer-events-none absolute top-2.5 left-2.5 size-4 text-muted-foreground"
                aria-hidden
              />
              <Input
                value={search}
                onChange={(event) => setSearch(event.target.value)}
                placeholder={t("search")}
                aria-label={t("search")}
                className="h-9 pl-8"
              />
            </div>
          )}
          {isRack ? (
            <ul className="max-h-56 divide-y overflow-auto rounded-lg border">
              {available.map(([id, group]) => {
                const checked = group.targets.every((target) =>
                  allSelected.has(target.id),
                );
                return (
                  <li key={id}>
                    <label className="flex cursor-pointer items-center gap-2 px-3 py-2.5 text-[13px] hover:bg-muted/40">
                      <Checkbox
                        checked={checked}
                        disabled={!canRun || hasMore}
                        onCheckedChange={(checked) =>
                          switchRack(group.targets, checked === true)
                        }
                      />
                      <Box
                        className="size-4 shrink-0 text-muted-foreground"
                        aria-hidden
                      />
                      <span
                        className="min-w-0 flex-1 truncate"
                        title={group.name ?? id}
                      >
                        {group.name ?? id}
                      </span>
                      <small className="text-xs tabular-nums text-muted-foreground">
                        {t("members", { count: group.targets.length })}
                      </small>
                    </label>
                  </li>
                );
              })}
              {!available.length && (
                <li className="px-3 py-2 text-sm text-muted-foreground">
                  {t("unassigned")}
                </li>
              )}
            </ul>
          ) : (
            <>
              {available.length > 1 && (
                <Select value={rackScope} onValueChange={setRackScope}>
                  <SelectTrigger
                    aria-label={t("selectGroup")}
                    className="w-full"
                    size="sm"
                  >
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <SelectItem value="_">{t("registeredTargets")}</SelectItem>
                    {available
                      .filter(([id]) => id !== "_")
                      .map(([id, group]) => (
                        <SelectItem value={id} key={id}>
                          {group.name ?? id}
                        </SelectItem>
                      ))}
                  </SelectContent>
                </Select>
              )}
              <ul className="max-h-56 divide-y overflow-auto rounded-lg border">
                {visible.map((target) => (
                  <li key={target.id}>
                    <label className="flex cursor-pointer items-center gap-2 px-3 py-2 text-[13px] hover:bg-muted/40">
                      <Checkbox
                        checked={allSelected.has(target.id)}
                        disabled={!canRun}
                        onCheckedChange={(checked) =>
                          switchOne(target.id, checked === true)
                        }
                      />
                      <span className="min-w-0 flex-1">
                        <span
                          className="block truncate font-medium"
                          title={target.label}
                        >
                          {target.label}
                        </span>
                        {target.rack_label && (
                          <span className="block truncate text-xs text-muted-foreground">
                            {target.rack_label}
                          </span>
                        )}
                        {!!target.network_paths?.length && (
                          <span className="mt-1 flex flex-wrap gap-x-2 gap-y-0.5 text-xs text-muted-foreground">
                            {Array.from(
                              new Set(
                                target.network_paths.map((path) =>
                                  [
                                    path.plane_name,
                                    path.transport?.toUpperCase(),
                                  ]
                                    .filter(Boolean)
                                    .join(" · "),
                                ),
                              ),
                            ).map((label) => (
                              <span key={label}>{label}</span>
                            ))}
                          </span>
                        )}
                      </span>
                      {target.expected_gpu_count !== undefined && (
                        <small className="text-xs tabular-nums text-muted-foreground">
                          {target.expected_gpu_count} GPU
                        </small>
                      )}
                    </label>
                  </li>
                ))}
                {!visible.length && (
                  <li className="px-3 py-2 text-sm text-muted-foreground">
                    {t("noTargets")}
                  </li>
                )}
              </ul>
            </>
          )}
        </div>
      )}
      {hasMore && (
        <Button
          size="sm"
          variant="outline"
          disabled={fetchingMore}
          onClick={loadMore}
          className="w-full"
        >
          {fetchingMore && (
            <LoaderCircle className="animate-spin" aria-hidden />
          )}
          {t("loadTargets")}
        </Button>
      )}
      <QueryMessage error={loadError} retry={loadMore} />
      {commonPlanes.size > 1 && (
        <Select value={plane ?? ""} onValueChange={setPlane}>
          <SelectTrigger aria-label={t("plane")} className="w-full" size="sm">
            <SelectValue placeholder={t("plane")} />
          </SelectTrigger>
          <SelectContent>
            {[...commonPlanes.values()].map((path) => (
              <SelectItem key={path.plane_id} value={path.plane_id}>
                {path.plane_name ?? path.plane_id}{" "}
                {path.transport ? "· " + path.transport.toUpperCase() : ""}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      )}
      {endpointRows.some(
        ({ options, backups }) =>
          options.length > (failover ? 2 : 1) || backups.length > 1,
      ) && (
        <div className="grid gap-2 rounded-md border bg-muted/20 p-3 sm:grid-cols-2">
          {endpointRows.map(
            ({ target, key, options, primary, backups, backup }) => {
              const choosePrimary = options.length > (failover ? 2 : 1);
              if (!choosePrimary && backups.length <= 1) return null;
              const label = failover ? "primaryPort" : "measuredPort";
              return (
                <div className="min-w-0 space-y-2" key={key}>
                  <p
                    className="truncate text-xs font-medium"
                    title={target.label}
                  >
                    {target.label}
                  </p>
                  {choosePrimary && (
                    <Select
                      value={primary?.local_port_id ?? ""}
                      onValueChange={(value) =>
                        setPortChoices((old) => ({
                          ...old,
                          [key]: { primary: value },
                        }))
                      }
                    >
                      <SelectTrigger
                        size="sm"
                        className="w-full"
                        aria-label={t(label) + " " + target.label}
                      >
                        <SelectValue placeholder={t(label)} />
                      </SelectTrigger>
                      <SelectContent>
                        {options.map((item) => (
                          <SelectItem
                            key={item.local_port_id}
                            value={item.local_port_id}
                            title={item.local_port_id}
                          >
                            {headingValue(item.local_port_id)} →{" "}
                            {headingValue(item.remote_port_id)}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  )}
                  {backups.length > 1 && (
                    <Select
                      value={backup?.local_port_id ?? ""}
                      onValueChange={(value) =>
                        setPortChoices((old) => ({
                          ...old,
                          [key]: { ...old[key], backup: value },
                        }))
                      }
                    >
                      <SelectTrigger
                        size="sm"
                        className="w-full"
                        aria-label={t("backupPort") + " " + target.label}
                      >
                        <SelectValue placeholder={t("backupPort")} />
                      </SelectTrigger>
                      <SelectContent>
                        {backups.map((item) => (
                          <SelectItem
                            key={item.local_port_id}
                            value={item.local_port_id}
                            title={item.local_port_id}
                          >
                            {headingValue(item.local_port_id)} →{" "}
                            {headingValue(item.remote_port_id)}
                          </SelectItem>
                        ))}
                      </SelectContent>
                    </Select>
                  )}
                </div>
              );
            },
          )}
        </div>
      )}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-xs tabular-nums text-muted-foreground">
          {t("selected", { count: ids.length })}
          {isRack &&
            racks.size > 0 &&
            ` · ${t("selectedRacks", { count: racks.size })}`}
          {!!expectedGPUs && ` · ${t("expectedGPUs", { count: expectedGPUs })}`}
        </span>
        <Button
          size="sm"
          disabled={!canRun || !!missing || !ids.length || existing}
          onClick={() => onLaunch(ids, networkSelection)}
        >
          <Play aria-hidden />
          {t("launch")}
        </Button>
      </div>
      {(!canRun || existing || missing) && (
        <p className="text-xs text-muted-foreground">
          {t(!canRun ? "noPermission" : existing ? "alreadyRunning" : missing!)}
        </p>
      )}
    </div>
  );
}

const parameterNames = {
  collective: "collective",
  message_sizes: "parameterSizes",
  gpus_per_node: "parameterGPUs",
  iterations: "parameterIterations",
  warmup_iterations: "parameterWarmup",
  transport: "parameterTransport",
  failover_mode: "failoverMode",
  test_case: "parameterCase",
  duration_seconds: "plannedDuration",
  sample_interval_seconds: "parameterInterval",
  min_samples: "parameterSamples",
  max_sample_gap_seconds: "parameterGap",
} as const;

function ProtocolParameters({ profile }: { profile: Profile }) {
  const t = useSpecialistCopy();
  const label = (key: string) => {
    const name = parameterNames[key as keyof typeof parameterNames];
    return name ? t(name) : key;
  };
  const value = (key: string, raw: unknown) => {
    if (key === "failover_mode") {
      if (raw === "bond") return t("failoverBond");
      if (raw === "redundant_path") return t("failoverRedundant");
    }
    if (key === "message_sizes" && Array.isArray(raw))
      return raw
        .map((size) =>
          typeof size === "number" ? shortBytes(size) : String(size),
        )
        .join(" · ");
    if (key.endsWith("_seconds") && typeof raw === "number")
      return writeDuration(raw);
    return typeof raw === "string" || typeof raw === "number"
      ? raw
      : JSON.stringify(raw);
  };
  const entries = Object.entries(profile.configuration);
  return (
    <details className="rounded-md border bg-muted/25">
      <summary className="cursor-pointer px-3 py-2 text-xs font-medium hover:bg-muted focus-visible:outline-2 focus-visible:outline-ring">
        {t("protocolDetails")} ·{" "}
        {t("criterionCount", { count: profile.criteria.length })}
      </summary>
      <div className="max-h-60 overflow-auto border-t px-3 py-2 text-xs">
        {!!entries.length && (
          <dl className="grid gap-x-2 gap-y-1.5 sm:grid-cols-[max-content_minmax(0,1fr)]">
            {entries.map(([key, raw]) => (
              <div className="contents" key={key}>
                <dt className="text-muted-foreground">{label(key)}</dt>
                <dd className="min-w-0 break-words font-mono">
                  {value(key, raw)}
                </dd>
              </div>
            ))}
          </dl>
        )}
        <ul
          className={cn(
            "space-y-1.5",
            entries.length > 0 && "mt-2 border-t pt-2",
          )}
          aria-label={t("criterion")}
        >
          {profile.criteria.map((criterion, index) => (
            <li
              key={index}
              className="flex flex-wrap justify-between gap-x-2 gap-y-0.5"
            >
              <span className="text-muted-foreground">
                {[
                  criterion.metric,
                  criterion.collective,
                  criterion.size_bytes
                    ? shortBytes(criterion.size_bytes)
                    : undefined,
                  criterion.mode,
                ]
                  .filter(Boolean)
                  .join(" · ")}
              </span>
              <span className="font-mono tabular-nums">
                {{ gte: "≥", lte: "≤", eq: "=" }[criterion.operator]}{" "}
                {criterion.threshold} {criterion.unit}
              </span>
            </li>
          ))}
        </ul>
      </div>
    </details>
  );
}

function RunHistory({
  items,
  selectedId,
  pending,
  error,
  retry,
  onSelect,
  firstPage,
  nextPage,
}: {
  items: ProfessionalTest[];
  selectedId?: string | null;
  pending: boolean;
  error: unknown;
  retry: () => void;
  onSelect: (id: string) => void;
  firstPage?: () => void;
  nextPage?: () => void;
}) {
  const t = useSpecialistCopy();
  return (
    <Surface
      title={
        <span className="flex items-center gap-2">
          <FlaskConical className="size-4 text-muted-foreground" aria-hidden />
          {t("history")}
        </span>
      }
    >
      <QueryMessage pending={pending} error={error} retry={retry} />
      {!pending && !error && !items.length && (
        <p className="px-4 py-4 text-sm text-muted-foreground">{t("noRuns")}</p>
      )}
      <ul className="max-h-96 divide-y overflow-y-auto">
        {items.map((run) => (
          <li key={run.id}>
            <button
              type="button"
              className={cn(
                "flex w-full items-start justify-between gap-2 border-l-2 border-transparent px-3 py-3 text-left hover:bg-muted/50 focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring",
                run.id === selectedId && "border-primary bg-primary/5",
              )}
              onClick={() => onSelect(run.id)}
              aria-pressed={run.id === selectedId}
            >
              <span className="min-w-0">
                <span
                  className="block truncate text-[13px] font-medium"
                  title={run.profile.label}
                >
                  {run.profile.label}
                </span>
                <span className="mt-0.5 flex flex-wrap gap-x-1.5 text-xs tabular-nums text-muted-foreground">
                  <DateValue value={run.created_at} /> ·{" "}
                  {t("members", { count: run.target_ids.length })}
                </span>
              </span>
              <span className="shrink-0">
                <ProfessionalState value={run.state} />
              </span>
            </button>
          </li>
        ))}
      </ul>
      {(firstPage || nextPage) && (
        <div className="flex flex-wrap justify-end gap-2 border-t px-3 py-2">
          {firstPage && (
            <Button size="sm" variant="ghost" onClick={firstPage}>
              {t("firstPage")}
            </Button>
          )}
          {nextPage && (
            <Button size="sm" variant="outline" onClick={nextPage}>
              {t("next")}
            </Button>
          )}
        </div>
      )}
    </Surface>
  );
}
