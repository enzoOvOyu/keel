import "./i18n";
import { useState } from "react";
import {
  useQuery,
  useMutation,
  useQueryClient,
  useInfiniteQuery,
} from "@tanstack/react-query";
import { useForm } from "react-hook-form";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import {
  Activity,
  ArrowLeft,
  ArrowUpRight,
  CheckCircle2,
  GitBranch,
  Loader2,
  Play,
  RefreshCw,
  Settings2,
} from "lucide-react";
import type { ColumnDef } from "@tanstack/react-table";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import {
  Link,
  Navigate,
  projectFromURL,
  useLocation,
  useNavigate,
} from "@/routing";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import { Checkbox } from "@keel/ui/components/checkbox";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@keel/ui/components/dialog";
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
  Field,
  useList,
} from "../admin/common";
import { NativeWorkbench } from "./NativeWorkbench";

type Job = components["schemas"]["AutoJobDefinition"];
type ExecutionSummary = components["schemas"]["KeelExecutionSummary"];
type Binding = components["schemas"]["FlowBinding"];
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
  const native = pathname.startsWith("/flows/workbench");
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
                native
                  ? "flows.workbench"
                  : detail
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
          {!native && (
            <Button variant="outline" size="sm" asChild>
              <Link to="/flows/workbench/main/flows">
                <ArrowUpRight className="size-4" />
                {t("flows.workbench")}
              </Link>
            </Button>
          )}
        </div>
      </div>
      <ErrorNotice error={runtime.error} retry={() => void runtime.refetch()} />
      {native ? (
        runtime.data ? (
          <NativeWorkbench
            context={runtime.data}
            permissions={context.data?.permissions || []}
          />
        ) : (
          <Skeleton className="h-[600px]" />
        )
      ) : detail ? (
        <ExecutionDetail id={detail} context={runtime.data} can={can} />
      ) : pathname.includes("/executions") ? (
        <ExecutionList />
      ) : (
        <Jobs context={runtime.data} can={can} />
      )}
    </div>
  );
}
function Jobs({
  context,
  can,
}: {
  context?: Context;
  can: (p: string) => boolean;
}) {
  const { t } = useTranslation();
  const project = projectFromURL();
  const [domain, setDomain] = useState<"fabric" | "provision" | undefined>();
  const [editing, setEditing] = useState<Job>();
  const [running, setRunning] = useState<Job>();
  const jobs = useQuery({
    queryKey: ["flows", project, "jobs", domain],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/auto-jobs/definitions", {
          signal,
          params: { query: { domain, limit: 200 } },
        }),
      ),
  });
  const bindings = useQuery({
    queryKey: ["flows", project, "bindings"],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/bindings", {
          signal,
          params: { query: { limit: 200 } },
        }),
      ),
  });
  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <p className="text-sm text-muted-foreground">
          {t("flows.description")}
        </p>
        <Select
          value={domain || "all"}
          onValueChange={(v) =>
            setDomain(v === "all" ? undefined : (v as typeof domain))
          }
        >
          <SelectTrigger className="w-44" aria-label={t("flows.domain")}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">{t("flows.all")}</SelectItem>
            <SelectItem value="fabric">Fabric</SelectItem>
            <SelectItem value="provision">Provision</SelectItem>
          </SelectContent>
        </Select>
      </div>
      <ErrorNotice error={jobs.error || bindings.error} />
      {jobs.isPending ? (
        <Skeleton className="h-64" />
      ) : (
        <div className="grid gap-4 xl:grid-cols-2">
          {jobs.data?.items.map((job) => {
            const binding = bindings.data?.items.find(
              (b) => b.task_key === job.task_key,
            );
            return (
              <section
                key={job.task_key}
                className="rounded-xl border bg-surface p-6 shadow-sm"
              >
                <div className="mb-5 flex items-start justify-between gap-3">
                  <div>
                    <Badge variant="outline" className="mb-3">
                      {job.domain === "fabric" ? "Fabric" : "Provision"}
                    </Badge>
                    <h2 className="text-lg font-semibold">
                      {job.display_name}
                    </h2>
                    <p className="mt-1 text-xs text-muted-foreground">
                      {t("flows.diagnostics")}
                    </p>
                  </div>
                  <Play className="size-5 text-muted-foreground" />
                </div>
                <div className="mb-5 space-y-3 rounded-lg bg-muted/40 p-4 text-sm">
                  <div className="flex justify-between gap-4">
                    <span className="text-muted-foreground">
                      {t("flows.binding")}
                    </span>
                    <span className="font-mono text-xs">
                      {binding
                        ? `${binding.flow_id} · r${binding.flow_revision}`
                        : t("flows.noBinding")}
                    </span>
                  </div>
                  <div className="flex justify-between gap-4">
                    <span className="text-muted-foreground">
                      {t("flows.schema")}
                    </span>
                    <span className="font-mono text-xs">
                      {job.input_schema_version}
                    </span>
                  </div>
                </div>
                <div className="flex justify-end gap-2">
                  {can("flows.manage") && (
                    <Button variant="outline" onClick={() => setEditing(job)}>
                      <Settings2 className="size-4" />
                      {t("flows.bind")}
                    </Button>
                  )}
                  <Button
                    disabled={!binding || !can("autojobs.execution.launch")}
                    onClick={() => setRunning(job)}
                  >
                    <Play className="size-4" />
                    {t("flows.run")}
                  </Button>
                </div>
              </section>
            );
          })}
        </div>
      )}
      {editing && context && (
        <BindingDialog
          job={editing}
          context={context}
          binding={bindings.data?.items.find(
            (b) => b.task_key === editing.task_key,
          )}
          close={() => setEditing(undefined)}
        />
      )}
      {running && (
        <LaunchDialog job={running} close={() => setRunning(undefined)} />
      )}
    </div>
  );
}
function BindingDialog({
  job,
  binding,
  context,
  close,
}: {
  job: Job;
  binding?: Binding;
  context: Context;
  close: () => void;
}) {
  const { t } = useTranslation();
  const cache = useQueryClient();
  const form = useForm({
    defaultValues: {
      flow_id: binding?.flow_id || "",
      flow_revision: binding?.flow_revision || 1,
    },
  });
  const save = useMutation({
    mutationFn: async (v: { flow_id: string; flow_revision: number }) =>
      unwrap(
        await api.PUT("/flows/bindings", {
          params: {
            header: { "If-Match": String(binding?.binding_revision || 0) },
          },
          body: { task_key: job.task_key, ...v },
        }),
      ),
    onSuccess: () => {
      void cache.invalidateQueries({
        queryKey: ["flows", context.project_id, "bindings"],
      });
      toast.success(t("flows.bindingsSaved"));
      close();
    },
  });
  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t("flows.bindTitle")}</DialogTitle>
          <DialogDescription>{t("flows.bindHelp")}</DialogDescription>
        </DialogHeader>
        <form
          className="space-y-5"
          onSubmit={form.handleSubmit((v) => save.mutate(v))}
        >
          <div className="rounded-lg bg-muted p-3 font-mono text-xs break-all">
            {context.namespace}
          </div>
          <Field label={t("flows.flowId")}>
            <Input
              autoComplete="off"
              {...form.register("flow_id", {
                required: true,
                pattern: /^[A-Za-z0-9_-]+$/,
              })}
            />
          </Field>
          <Field label={t("flows.revision")}>
            <Input
              type="number"
              min={1}
              {...form.register("flow_revision", {
                valueAsNumber: true,
                required: true,
                min: 1,
              })}
            />
          </Field>
          <ErrorNotice error={save.error} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={close}>
              {t("flows.close")}
            </Button>
            <Button disabled={save.isPending}>
              {save.isPending && <Loader2 className="animate-spin" />}
              {t("flows.save")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
function LaunchDialog({ job, close }: { job: Job; close: () => void }) {
  const { t } = useTranslation();
  const navigate = useNavigate();
  const [targets, setTargets] = useState<Record<string, string>>({});
  const [search, setSearch] = useState("");
  const [dry, setDry] = useState(true);
  const project = projectFromURL();
  const form = useForm<Record<string, string>>();
  const [requestId] = useState(() => crypto.randomUUID());
  const [key] = useState(() => crypto.randomUUID());
  const assets = useInfiniteQuery({
    queryKey: ["flows", project, "targets", search],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET("/cmdb/assets", {
          signal,
          params: {
            query: { q: search || undefined, cursor: pageParam, limit: 20 },
          },
        }),
      ),
    getNextPageParam: (last) => last.next_cursor || undefined,
  });
  const run = useMutation({
    mutationFn: async (parameters: Record<string, string>) =>
      unwrap(
        await api.POST("/auto-jobs/executions", {
          params: { header: { "Idempotency-Key": key } },
          body: {
            request_id: requestId,
            task_key: job.task_key,
            input_schema_version: job.input_schema_version,
            parameters,
            target_assets: Object.keys(targets),
            dry_run: dry,
          },
        }),
      ),
    onSuccess: (ex) => {
      toast.success(t("flows.runSubmitted"));
      close();
      navigate(`/flows/executions/${ex.keel_execution_id}`);
    },
  });
  const fields = (job.input_schema.properties || {}) as Record<
    string,
    { type?: string; title?: string; maxLength?: number; minLength?: number }
  >;
  const required = (job.input_schema.required || []) as string[];
  return (
    <Dialog open onOpenChange={(open) => !open && close()}>
      <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>{t("flows.launchTitle")}</DialogTitle>
          <DialogDescription>
            {job.display_name} · {t("flows.diagnostics")}
          </DialogDescription>
        </DialogHeader>
        <form
          className="space-y-5"
          onSubmit={form.handleSubmit((v) => run.mutate(v))}
        >
          {Object.entries(fields).map(([name, field]) => (
            <Field
              key={name}
              label={field.title || name}
              help={required.includes(name) ? t("flows.required") : undefined}
            >
              <Input
                {...form.register(name, {
                  required: required.includes(name),
                  maxLength: field.maxLength,
                  minLength: field.minLength,
                })}
              />
            </Field>
          ))}
          <div className="space-y-2">
            <label className="text-sm font-medium" htmlFor="flow-target-search">
              {t("flows.targets")}
            </label>
            <Input
              id="flow-target-search"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder={t("p1.search")}
            />
            <p className="text-xs text-muted-foreground">
              {t("flows.targetHelp")}
            </p>
            <div className="max-h-40 overflow-y-auto rounded-lg border">
              {assets.data?.pages
                .flatMap((p) => p.items)
                .map((asset) => (
                  <label
                    key={asset.asset_id}
                    className="flex cursor-pointer items-center gap-3 border-b px-3 py-2 text-sm last:border-0 hover:bg-muted/60"
                  >
                    <Checkbox
                      checked={!!targets[asset.asset_id]}
                      onCheckedChange={(checked) =>
                        setTargets((old) => {
                          const next = { ...old };
                          if (checked)
                            next[asset.asset_id] = asset.display_name;
                          else delete next[asset.asset_id];
                          return next;
                        })
                      }
                    />
                    <span className="truncate">{asset.display_name}</span>
                    <span className="ml-auto text-xs text-muted-foreground">
                      {asset.asset_type}
                    </span>
                  </label>
                ))}
              {assets.hasNextPage && (
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={() => void assets.fetchNextPage()}
                  disabled={assets.isFetchingNextPage}
                >
                  {t("flows.next")}
                </Button>
              )}
            </div>
            {Object.values(targets).length > 0 && (
              <p className="text-xs text-muted-foreground">
                {Object.values(targets).join(" · ")}
              </p>
            )}
            <ErrorNotice error={assets.error} />
          </div>
          {job.capabilities.supports_dry_run && (
            <label className="flex items-center gap-2 text-sm">
              <Checkbox checked={dry} onCheckedChange={(v) => setDry(!!v)} />
              {t("flows.dryRun")}
            </label>
          )}
          <ErrorNotice error={run.error} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={close}>
              {t("flows.close")}
            </Button>
            <Button disabled={run.isPending}>
              {run.isPending ? <Loader2 className="animate-spin" /> : <Play />}
              {t("flows.run")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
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
