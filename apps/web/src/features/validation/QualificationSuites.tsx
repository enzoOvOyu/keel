import { useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowUpRight, Layers3, Play, RotateCcw } from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@keel/ui/components/dialog";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@keel/ui/components/table";
import { Link } from "@/routing";
import { useSpecialistCopy } from "./SpecialistCopy";
import {
  newRequestKey,
  QueryMessage,
  Surface,
  useFilters,
  useValidationScope,
  writeHeaders,
} from "./shared";
import { ProfessionalState } from "./SpecialistResults";

type Schema = components["schemas"];
type SuiteRun = Schema["LifecycleProfessionalSuiteRun"];
type Phase = Schema["LifecycleDeliveryPhase"];
type Scope = Schema["LifecycleDeliveryScope"];
type Workspace = Schema["LifecycleProfessionalWorkspaceType"];
type Copy = ReturnType<typeof useSpecialistCopy>;

const running = (state?: string) =>
  !!state && ["queued", "running"].includes(state);
const finished = (state: string) =>
  [
    "passed",
    "failed",
    "difference",
    "insufficient_evidence",
    "skipped",
    "cancelled",
  ].includes(state);
const retryable = (state: string) =>
  ["failed", "difference", "insufficient_evidence", "cancelled"].includes(
    state,
  );

const workspacePath = {
  gpu_communication: "/validation/gpu-communication",
  stability: "/validation/stability",
  network: "/validation/network",
  baseline: "/validation/baseline",
} as const;

type SuiteAction =
  | { kind: "start"; key: string; label: string }
  | { kind: "retry"; id: string; label: string };

export function QualificationSuites({
  scope,
  phase,
  names,
  canRun,
  workspace,
}: {
  scope: Scope;
  phase: Phase;
  names: Map<string, string>;
  canRun: boolean;
  workspace: Workspace;
}) {
  const t = useSpecialistCopy();
  const context = useValidationScope();
  const [params, update] = useFilters();
  const [choice, setChoice] = useState<string>();
  const [action, setAction] = useState<SuiteAction>();
  const trigger = useRef<HTMLElement | null>(null);
  const requestKey = useRef<string | undefined>(undefined);
  const cache = useQueryClient();
  const cursor = params.get("suite_cursor") ?? undefined;
  const filters = { scope_type: scope.type, scope_id: scope.id, phase, cursor };
  const key = [
    ...context.key,
    "professional-suites",
    scope.type,
    scope.id,
    phase,
    cursor,
  ];
  const listing = useQuery({
    queryKey: key,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/professional-suites", {
          signal,
          params: { query: filters },
        }),
      ),
  });
  const data = listing.data;
  const requested = params.get("suite_id");
  const selection =
    data?.runs.find((run) => run.id === requested) ?? data?.runs[0];
  const selectionId = requested ?? selection?.id;
  const details = useQuery({
    queryKey: [...context.key, "professional-suite", selectionId],
    enabled: !!selectionId,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/validation/professional-suites/{suite_id}", {
          signal,
          params: { path: { suite_id: selectionId! } },
        }),
      ),
    refetchInterval: (query) =>
      running(query.state.data?.state ?? selection?.state) ? 2500 : false,
  });
  const detail = details.data;
  const current =
    detail?.phase === phase &&
    detail.scope.type === scope.type &&
    detail.scope.id === scope.id
      ? detail
      : selection;
  const presets = data?.suites ?? [];
  const selected =
    presets.find((preset) => preset.key === choice) ?? presets[0];
  const submit = useMutation({
    mutationFn: async (next: SuiteAction) => {
      const header = writeHeaders((requestKey.current ??= newRequestKey()));
      if (next.kind === "retry")
        return unwrap(
          await api.POST("/validation/professional-suites/{suite_id}/retry", {
            params: { path: { suite_id: next.id }, header },
          }),
        );
      return unwrap(
        await api.POST("/validation/professional-suites", {
          params: { header },
          body: {
            scope: { type: scope.type, id: scope.id },
            phase,
            suite_key: next.key,
          },
        }),
      );
    },
    onSuccess: (run) => {
      requestKey.current = undefined;
      cache.setQueryData([...context.key, "professional-suite", run.id], run);
      cache.setQueryData<typeof data>(key, (old) =>
        old
          ? {
              ...old,
              runs: [
                run,
                ...old.runs.filter((existing) => existing.id !== run.id),
              ],
            }
          : old,
      );
      update({ suite_id: run.id }, false);
      setAction(undefined);
    },
  });
  const show = (next: SuiteAction) => {
    trigger.current =
      document.activeElement instanceof HTMLElement
        ? document.activeElement
        : null;
    requestKey.current = undefined;
    submit.reset();
    setAction(next);
  };
  if (!data) {
    return (
      <QueryMessage
        error={listing.error}
        retry={() => void listing.refetch()}
      />
    );
  }
  if (!presets.length && !current) return null;
  const done =
    current?.steps.filter((step) => finished(step.state)).length ?? 0;
  const failed =
    current?.steps.filter((step) => retryable(step.state)).length ?? 0;
  const total = current?.steps.length ?? 0;
  const runs =
    current && !data.runs.some((run) => run.id === current.id)
      ? [current, ...data.runs]
      : data.runs;
  return (
    <Surface className="overflow-hidden">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2 border-b px-4 py-3">
        <div className="flex min-w-0 flex-1 items-center gap-2">
          <Layers3 className="size-4 shrink-0 text-primary" aria-hidden />
          <h2 className="font-semibold">{t("suites")}</h2>
          {current && (
            <span className="ml-1 text-xs tabular-nums text-muted-foreground">
              {t("suiteProgress", { done, total })}
            </span>
          )}
        </div>
        {selected && (
          <Select value={selected.key} onValueChange={setChoice}>
            <SelectTrigger
              size="sm"
              aria-label={t("chooseSuite")}
              className="max-w-[min(20rem,100%)]"
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {presets.map((preset) => (
                <SelectItem key={preset.key} value={preset.key}>
                  {preset.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        )}
        {selected && canRun && (
          <Button
            size="sm"
            disabled={runs.some(
              (run) =>
                run.suite_key === selected.key &&
                running(run.id === current?.id ? current.state : run.state),
            )}
            onClick={() =>
              show({ kind: "start", key: selected.key, label: selected.label })
            }
          >
            <Play aria-hidden />
            {t("runSuite")}
          </Button>
        )}
      </div>
      {current ? (
        <>
          <div className="flex flex-wrap items-center gap-2 bg-muted/25 px-4 py-2.5">
            {runs.length > 1 ? (
              <Select
                value={current.id}
                onValueChange={(id) => update({ suite_id: id }, false)}
              >
                <SelectTrigger size="sm" aria-label={t("suiteRuns")}>
                  <SelectValue />
                </SelectTrigger>
                <SelectContent>
                  {runs.map((run) => (
                    <SelectItem value={run.id} key={run.id}>
                      {run.label} · {new Date(run.created_at).toLocaleString()}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            ) : (
              <span className="text-sm font-medium">{current.label}</span>
            )}
            <ProfessionalState value={current.state} />
            {total > 0 && (
              <progress
                aria-label={t("suiteProgress", { done, total })}
                value={done}
                max={total}
                className="ml-1 h-1.5 w-16 accent-primary sm:w-24"
              />
            )}
            <span className="ml-auto">
              {!!failed && !running(current.state) && canRun && (
                <Button
                  size="sm"
                  variant="outline"
                  onClick={() =>
                    show({
                      kind: "retry",
                      id: current.id,
                      label: current.label,
                    })
                  }
                >
                  <RotateCcw aria-hidden />
                  {t("retrySuite", { count: failed })}
                </Button>
              )}
            </span>
          </div>
          <QueryMessage
            error={details.error}
            retry={() => void details.refetch()}
          />
          <SuiteSteps
            key={current.id}
            run={current}
            workspace={workspace}
            t={t}
            names={names}
          />
          {(cursor || data.next_cursor) && (
            <div className="flex justify-end gap-1 border-t px-3 py-1.5">
              <Button
                type="button"
                size="sm"
                variant="ghost"
                disabled={!cursor}
                onClick={() =>
                  update(
                    { suite_cursor: undefined, suite_id: undefined },
                    false,
                  )
                }
              >
                {t("firstPage")}
              </Button>
              <Button
                type="button"
                size="sm"
                variant="ghost"
                disabled={!data.next_cursor}
                onClick={() =>
                  update(
                    { suite_cursor: data.next_cursor, suite_id: undefined },
                    false,
                  )
                }
              >
                {t("next")}
              </Button>
            </div>
          )}
        </>
      ) : (
        <p className="px-4 py-2.5 text-sm text-muted-foreground">
          {t("suiteStartHint", { count: selected?.profile_ids.length ?? 0 })}
        </p>
      )}
      <Dialog
        open={!!action}
        onOpenChange={(open) => {
          if (!open && !submit.isPending) setAction(undefined);
        }}
      >
        <DialogContent
          onCloseAutoFocus={(event) => {
            if (!trigger.current?.isConnected) return;
            event.preventDefault();
            trigger.current.focus({ preventScroll: true });
          }}
        >
          <DialogHeader>
            <DialogTitle>
              {t(action?.kind === "retry" ? "confirmSuiteRetry" : "runSuite")}
            </DialogTitle>
            <DialogDescription>
              {action?.label} · {scope.label || t("projectScope")}
            </DialogDescription>
          </DialogHeader>
          <p className="text-sm text-muted-foreground">
            {t(
              action?.kind === "retry" ? "suiteRetryHint" : "suiteConfirmHint",
              { count: failed },
            )}
          </p>
          <QueryMessage error={submit.error} />
          <DialogFooter>
            <Button
              variant="outline"
              disabled={submit.isPending}
              onClick={() => setAction(undefined)}
            >
              {t("back")}
            </Button>
            <Button
              disabled={!action || submit.isPending}
              onClick={() => action && submit.mutate(action)}
            >
              {t("confirm")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </Surface>
  );
}

function SuiteSteps({
  run,
  workspace,
  t,
  names,
}: {
  run: SuiteRun;
  workspace: Workspace;
  t: Copy;
  names: Map<string, string>;
}) {
  const [filter, setFilter] = useState<"all" | "this" | "failed">("all");
  const [page, setPage] = useState(0);
  const matches = run.steps.filter(
    (step) =>
      filter === "all" ||
      (filter === "this"
        ? step.workspace === workspace
        : retryable(step.state)),
  );
  const size = 10;
  const activePage = Math.min(
    page,
    Math.max(0, Math.ceil(matches.length / size) - 1),
  );
  return (
    <>
      <div className="flex flex-wrap items-center gap-1 border-y px-3 py-1.5">
        {(
          [
            ["all", "allSuiteSteps"],
            ["this", "workspaceSuiteSteps"],
            ["failed", "failedSuiteSteps"],
          ] as const
        ).map(([value, title]) => (
          <Button
            key={value}
            type="button"
            size="sm"
            variant={filter === value ? "secondary" : "ghost"}
            aria-pressed={filter === value}
            onClick={() => {
              setFilter(value);
              setPage(0);
            }}
          >
            {t(title)}
          </Button>
        ))}
      </div>
      {matches.length === 0 ? (
        <p className="px-4 py-3 text-sm text-muted-foreground">
          {t("noSuiteSteps")}
        </p>
      ) : (
        <Table className="min-w-[36rem] text-[13px]" aria-label={t("suites")}>
          <TableHeader>
            <TableRow>
              <TableHead className="pl-4">{t("suiteStep")}</TableHead>
              <TableHead>{t("target")}</TableHead>
              <TableHead>{t("execution")}</TableHead>
              <TableHead className="text-right pr-4">
                {t("availableResults")}
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {matches
              .slice(activePage * size, (activePage + 1) * size)
              .map((step) => {
                const query = new URLSearchParams({
                  phase: run.phase,
                  scope_type: run.scope.type,
                  test_workspace: step.workspace,
                  suite_id: run.id,
                });
                if (run.scope.id) query.set("scope_id", run.scope.id);
                if (step.test_id) query.set("test_id", step.test_id);
                const target =
                  step.target_ids.length === 1
                    ? names.get(step.target_ids[0]!)
                    : undefined;
                return (
                  <TableRow key={step.id}>
                    <TableCell className="max-w-[25rem] whitespace-normal pl-4">
                      <span className="font-medium">{step.label}</span>
                      {step.message && (
                        <span className="mt-0.5 block text-xs text-muted-foreground">
                          {step.message}
                        </span>
                      )}
                    </TableCell>
                    <TableCell>
                      {target ||
                        t("members", { count: step.target_ids.length })}
                    </TableCell>
                    <TableCell>
                      <ProfessionalState value={step.state} />
                    </TableCell>
                    <TableCell className="text-right pr-4">
                      {step.test_id ? (
                        <Button size="sm" variant="ghost" asChild>
                          <Link
                            to={workspacePath[step.workspace] + "?" + query}
                          >
                            {t("viewTest")} <ArrowUpRight aria-hidden />
                          </Link>
                        </Button>
                      ) : (
                        <span className="text-muted-foreground">—</span>
                      )}
                    </TableCell>
                  </TableRow>
                );
              })}
          </TableBody>
        </Table>
      )}
      {matches.length > size && (
        <div className="flex justify-end gap-1 border-t px-3 py-1.5">
          <Button
            variant="ghost"
            size="sm"
            disabled={!activePage}
            onClick={() => setPage(activePage - 1)}
          >
            {t("previous")}
          </Button>
          <Button
            variant="ghost"
            size="sm"
            disabled={(activePage + 1) * size >= matches.length}
            onClick={() => setPage(activePage + 1)}
          >
            {t("next")}
          </Button>
        </div>
      )}
    </>
  );
}
