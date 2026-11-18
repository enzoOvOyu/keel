import "./i18n";
import { ScriptTasksWorkspace } from "./ScriptTasks";
import { BatchCommands } from "./BatchCommands";
import { useState } from "react";
import { useQuery, useMutation } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  Activity,
  ArrowLeft,
  ArrowUpRight,
  CheckCircle2,
  GitBranch,
  RefreshCw,
} from "lucide-react";
import type { ColumnDef } from "@tanstack/react-table";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Link, Navigate, projectFromURL, useLocation } from "@/routing";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Tabs,
  TabsList,
  TabsTrigger,
  TabsContent,
} from "@keel/ui/components/tabs";
import { useEngineering } from "../project/context";
import {
  Collection,
  CopyValue,
  DateValue,
  ErrorNotice,
  useList,
} from "../admin/common";
import { KeelWorkbench } from "./Workbench";

type ExecutionSummary = components["schemas"]["KeelExecutionSummary"];
type Context = components["schemas"]["FlowsContext"];
const terminal = (s: string) =>
  ["success", "failed", "cancelled", "warning"].includes(s);
function ExecutionStatus({ value }: { value: string }) {
  const { t } = useTranslation();
  return (
    <Badge
      variant="outline"
      className={
        value === "success"
          ? "border-success/20 bg-success-subtle text-success"
          : value === "failed"
            ? "border-destructive/20 text-destructive"
            : "bg-muted text-muted-foreground"
      }
    >
      {!terminal(value) && <Activity className="size-3" />}
      {t("flows." + value)}
    </Badge>
  );
}
export function FlowsWorkspace() {
  const { pathname } = useLocation();
  if (pathname === "/flows") return <Navigate to="/flows/studio" replace />;
  if (pathname === "/flows/commands") return <BatchCommands />;
  if (pathname === "/flows/jobs" || pathname.startsWith("/flows/jobs/"))
    return <ScriptTasksWorkspace />;
  if (/^\/flows\/(studio|runs|library|workbench)(\/|$)/.test(pathname))
    return <KeelWorkbench />;
  return <LegacyJobsWorkspace />;
}
function LegacyJobsWorkspace() {
  const { t } = useTranslation();
  const { pathname } = useLocation();
  const context = useEngineering();
  const project = projectFromURL();
  const can = (p: string) => !!context.data?.permissions.includes(p);
  const runtime = useQuery({
    queryKey: ["flows", project, "context"],
    queryFn: async ({ signal }) =>
      unwrap(await api.GET("/flows/context", { signal })),
    enabled: can("flows.read"),
    retry: false,
    staleTime: 60000,
  });
  if (context.isPending) return <Skeleton className="h-64" />;
  if (context.error) return <ErrorNotice error={context.error} />;
  if (!can("flows.read")) return <p role="alert">{t("flows.denied")}</p>;
  if (pathname === "/flows") return <Navigate to="/flows/jobs" replace />;
  const detail = pathname.match(/^\/flows\/executions\/([^/]+)$/)?.[1];
  return (
    <div className="mx-auto max-w-[1800px]">
      <div className="mb-5 flex flex-wrap items-center justify-between gap-3 border-b pb-4">
        <div className="flex items-center gap-3">
          <div className="rounded-lg border bg-surface p-2">
            <GitBranch className="size-5 text-primary" />
          </div>
          <div>
            <h1 className="text-xl font-semibold">
              {t(
                detail
                  ? "flows.detail"
                  : pathname.includes("/executions")
                    ? "flows.executions"
                    : "flows.jobs",
              )}
            </h1>
            <p className="mt-1 text-xs text-muted-foreground">
              Flows {runtime.data ? `· Kestra ${runtime.data.version}` : ""}
            </p>
          </div>
        </div>
        <div className="flex items-center gap-2">
          {runtime.data && (
            <Badge variant="outline" className="gap-1.5">
              <CheckCircle2 className="size-3 text-success" />
              {t("flows.connected")}
            </Badge>
          )}
          {
            <Button variant="outline" size="sm" asChild>
              <Link to="/flows/studio">
                <ArrowUpRight className="size-4" />
                {t("flows.workbench")}
              </Link>
            </Button>
          }
        </div>
      </div>
      <ErrorNotice error={runtime.error} retry={() => void runtime.refetch()} />
      {detail ? (
        <ExecutionDetail id={detail} context={runtime.data} can={can} />
      ) : pathname.includes("/executions") ? (
        <ExecutionList />
      ) : (
        <Navigate to="/flows/jobs" replace />
      )}
    </div>
  );
}
function ExecutionList() {
  const { t } = useTranslation();
  const project = projectFromURL();
  const filter = useList();
  const query = useQuery({
    queryKey: ["flows", project, "executions", filter.cursor],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/auto-jobs/executions", {
          signal,
          params: { query: { cursor: filter.cursor, limit: 25 } },
        }),
      ),
    refetchInterval: 10000,
  });
  const columns: ColumnDef<ExecutionSummary>[] = [
    {
      header: t("flows.task"),
      accessorKey: "task_key",
      cell: ({ row }) => (
        <Link
          className="font-medium text-primary hover:underline"
          to={`/flows/executions/${row.original.keel_execution_id}`}
        >
          {row.original.task_key}
        </Link>
      ),
    },
    {
      header: t("flows.binding"),
      accessorKey: "flow_id",
      cell: ({ row }) => (
        <span className="font-mono text-xs">
          {row.original.flow_id} · r{row.original.flow_revision}
        </span>
      ),
    },
    {
      header: t("flows.status"),
      accessorKey: "status",
      cell: ({ row }) => <ExecutionStatus value={row.original.status} />,
    },
    {
      header: t("flows.lastSynced"),
      accessorKey: "last_synced_at",
      cell: ({ row }) => (
        <DateValue value={row.original.last_synced_at || undefined} />
      ),
    },
    {
      header: t("flows.created"),
      accessorKey: "created_at",
      cell: ({ row }) => <DateValue value={row.original.created_at} />,
    },
    {
      header: t("flows.result"),
      id: "result",
      cell: ({ row }) => (
        <span className="text-xs text-muted-foreground">
          {t(
            row.original.result_valid === true
              ? "flows.valid"
              : row.original.result_valid === false
                ? "flows.invalid"
                : "flows.pendingResult",
          )}
        </span>
      ),
    },
  ];
  return (
    <div className="space-y-4">
      <Collection
        query={query}
        columns={columns}
        emptyAction={
          <Button asChild>
            <Link to="/flows/jobs">{t("flows.jobs")}</Link>
          </Button>
        }
      />
      <div className="flex justify-end gap-2">
        <Button
          variant="outline"
          size="sm"
          disabled={!filter.cursor || query.isFetching}
          onClick={() => filter.setCursor()}
        >
          {t("p1.first")}
        </Button>
        <Button
          variant="outline"
          size="sm"
          disabled={!query.data?.has_more || query.isFetching}
          onClick={() => filter.setCursor(query.data?.next_cursor)}
        >
          {t("flows.next")}
        </Button>
      </div>
    </div>
  );
}
function ExecutionDetail({
  id,
  context,
  can,
}: {
  id: string;
  context?: Context;
  can: (p: string) => boolean;
}) {
  const { t } = useTranslation();
  const project = projectFromURL();
  const [logCursor, setLogCursor] = useState<string>();
  const execution = useQuery({
    queryKey: ["flows", project, "execution", id],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/auto-jobs/executions/{execution_id}", {
          signal,
          params: { path: { execution_id: id } },
        }),
      ),
    refetchInterval: (q) =>
      q.state.data && terminal(q.state.data.status) ? false : 2000,
    retry: false,
  });
  const ex = execution.data;
  const logs = useQuery({
    queryKey: ["flows", project, "logs", id, logCursor],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/auto-jobs/executions/{execution_id}/logs", {
          signal,
          params: {
            path: { execution_id: id },
            query: { limit: 50, cursor: logCursor },
          },
        }),
      ),
    enabled: !!ex?.kestra_execution_id,
    refetchInterval: ex && !terminal(ex.status) ? 3000 : false,
  });
  const cancel = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST("/auto-jobs/executions/{execution_id}/cancel", {
          params: {
            path: { execution_id: id },
            header: { "Idempotency-Key": crypto.randomUUID() },
          },
        }),
      ),
    onSuccess: () => void execution.refetch(),
  });
  if (execution.isPending) return <Skeleton className="h-80" />;
  if (!ex)
    return (
      <ErrorNotice
        error={execution.error}
        retry={() => void execution.refetch()}
      />
    );
  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <Button asChild variant="ghost" size="sm">
          <Link to="/flows/executions">
            <ArrowLeft />
            {t("flows.executions")}
          </Link>
        </Button>
        <div className="flex gap-2">
          <Button
            variant="outline"
            size="sm"
            onClick={() => void execution.refetch()}
            disabled={execution.isFetching}
          >
            <RefreshCw className={execution.isFetching ? "animate-spin" : ""} />
            {t("flows.refresh")}
          </Button>
          {can("autojobs.execution.manage") && !terminal(ex.status) && (
            <Button
              variant="outline"
              size="sm"
              disabled={
                cancel.isPending ||
                !ex.kestra_execution_id ||
                ex.native_state === "KILLING"
              }
              onClick={() => cancel.mutate()}
            >
              {t("flows.cancel")}
            </Button>
          )}
        </div>
      </div>
      <ErrorNotice error={execution.error || cancel.error} />
      <section className="rounded-xl border bg-surface p-6">
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div>
            <h2 className="text-xl font-semibold">{ex.task_key}</h2>
            <p className="mt-2 text-sm text-muted-foreground">
              {ex.flow_id} · r{ex.flow_revision}
            </p>
          </div>
          <ExecutionStatus value={ex.status} />
        </div>
        <div className="mt-6 grid gap-4 border-t pt-5 lg:grid-cols-2">
          <div>
            <div className="mb-1 text-xs text-muted-foreground">
              {t("flows.executionId")}
            </div>
            <CopyValue value={ex.keel_execution_id} />
          </div>
          <div>
            <div className="mb-1 text-xs text-muted-foreground">
              {t("flows.created")}
            </div>
            <DateValue value={ex.created_at} />
          </div>
          <div>
            <div className="mb-1 text-xs text-muted-foreground">
              {t("flows.nativeId")}
            </div>
            <span className="font-mono text-xs">
              {ex.kestra_execution_id || "—"}
            </span>
          </div>
          <div>
            <div className="mb-1 text-xs text-muted-foreground">
              {t("flows.result")}
            </div>
            <span className="text-sm">
              {t(
                ex.result_valid === true
                  ? "flows.valid"
                  : ex.result_valid === false
                    ? "flows.invalid"
                    : "flows.pendingResult",
              )}
            </span>
            <span className="ml-3 text-xs text-muted-foreground">
              {t("flows.notEvaluated")}
            </span>
          </div>
        </div>
        {context && ex.kestra_execution_id && (
          <Button variant="link" className="mt-4 h-auto p-0" asChild>
            <Link
              to={`/flows/workbench/main/executions/${ex.namespace}/${ex.flow_id}/${ex.kestra_execution_id}`}
            >
              <ArrowUpRight />
              {t("flows.inspectNative")}
            </Link>
          </Button>
        )}
        {ex.error && (
          <p role="alert" className="mt-4 text-sm text-destructive">
            {ex.error}
          </p>
        )}
      </section>
      <Tabs defaultValue="logs">
        <TabsList>
          <TabsTrigger value="logs">{t("flows.logs")}</TabsTrigger>
          <TabsTrigger value="input">{t("flows.input")}</TabsTrigger>
          <TabsTrigger value="output">{t("flows.output")}</TabsTrigger>
        </TabsList>
        <TabsContent value="logs">
          <ErrorNotice error={logs.error} />
          <div className="max-h-[480px] overflow-auto rounded-xl border bg-surface p-4 font-mono text-xs leading-6">
            {logs.data?.items.length ? (
              logs.data.items.map((l, i) => (
                <div
                  key={i}
                  className="grid grid-cols-[180px_52px_minmax(0,1fr)] gap-3 border-b py-1 last:border-0"
                >
                  <span className="text-muted-foreground">
                    {new Date(l.timestamp).toLocaleTimeString()}
                  </span>
                  <span>{l.level}</span>
                  <span className="whitespace-pre-wrap break-words">
                    {l.task_id ? `[${l.task_id}] ` : ""}
                    {l.message}
                  </span>
                </div>
              ))
            ) : (
              <p className="py-8 text-center text-muted-foreground">
                {t("flows.noLogs")}
              </p>
            )}
          </div>
          <div className="mt-3 flex justify-end gap-2">
            <Button
              size="sm"
              variant="outline"
              disabled={!logCursor}
              onClick={() => setLogCursor(undefined)}
            >
              {t("p1.first")}
            </Button>
            <Button
              size="sm"
              variant="outline"
              disabled={!logs.data?.has_more}
              onClick={() => setLogCursor(logs.data?.next_cursor || undefined)}
            >
              {t("flows.next")}
            </Button>
          </div>
        </TabsContent>
        <TabsContent value="input">
          <pre className="max-h-[480px] overflow-auto rounded-xl border bg-surface p-5 text-xs">
            {JSON.stringify(ex.request, null, 2)}
          </pre>
        </TabsContent>
        <TabsContent value="output">
          <pre className="max-h-[480px] overflow-auto rounded-xl border bg-surface p-5 text-xs">
            {JSON.stringify(ex.outputs, null, 2)}
          </pre>
        </TabsContent>
      </Tabs>
    </div>
  );
}
