// Interaction reference: Kestra v2.0.7 Logs.vue / TaskRunDetails.vue (Apache-2.0).
import { useEffect, useMemo, useRef, useState } from "react";
import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import type { components, paths } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import { Checkbox } from "@keel/ui/components/checkbox";
import {
  Copy,
  Download,
  RefreshCw,
  ChevronDown,
  ChevronRight,
  ArrowDown,
  ArrowUp,
} from "lucide-react";
import { Link, useSearchParams } from "@/routing";
import { FlowErrorNotice } from "./Notice";
import { NativeState, isActiveState } from "./ExecutionState";
type Log = components["schemas"]["WorkbenchLogEntry"];
type LogQuery = NonNullable<
  paths["/flows/workbench/executions/{execution_id}/logs"]["get"]["parameters"]["query"]
>;
type TaskPage = components["schemas"]["WorkbenchTaskRunPage"];
const liveStates = new Set([
  "CREATED",
  "QUEUED",
  "RUNNING",
  "RETRYING",
  "RESTARTED",
  "KILLING",
]);
const windowSize = 1000;
function cleanMessage(message: string) {
  // eslint-disable-next-line no-control-regex -- Terminal escape sequences are stripped before text rendering.
  return message.replace(/\x1b\[[0-9;]*[A-Za-z]/g, "");
}
export function ExecutionLogs({
  compact = false,
  showRunMetadata = true,
  project,
  executionId,
  state,
  tasks,
  tasksError,
  selected,
  onSelect,
  onNextTasks,
}: {
  compact?: boolean;
  showRunMetadata?: boolean;
  project: string;
  executionId: string;
  state?: string;
  tasks?: TaskPage;
  tasksError: unknown;
  selected?: string;
  selectedTaskId?: string;
  onSelect: (task?: string, run?: string) => void;
  onNextTasks: (cursor?: string) => void;
}) {
  const { t } = useTranslation();
  const [params, setParams] = useSearchParams();
  const level = params.get("log_level") || "INFO",
    exact = params.get("log_exact") === "1",
    q = params.get("log_q") || "",
    attempt =
      params.get("attempt") === null
        ? undefined
        : Number(params.get("attempt"));
  const [search, setSearch] = useState(q),
    [mode, setMode] = useState("grouped"),
    [wrap, setWrap] = useState(true),
    [follow, setFollow] = useState(true),
    [historical, setHistorical] = useState(false),
    [seed, setSeed] = useState(0),
    [connection, setConnection] = useState("idle"),
    [streamLines, setStreamLines] = useState<Log[]>([]),
    [count, setCount] = useState(0),
    [collapsed, setCollapsed] = useState<Set<string>>(() => new Set()),
    [error, setError] = useState<unknown>(),
    [copied, setCopied] = useState(false),
    [focused, setFocused] = useState<number>();
  const scroll = useRef<HTMLDivElement>(null);
  const active = !!state && liveStates.has(state);
  const streaming = active && !historical;
  const filters: LogQuery = {
    task_run_id: selected,
    attempt,
    q: q || undefined,
    level: exact ? level : undefined,
    min_level:
      !exact && level !== "ALL" ? (level as LogQuery["min_level"]) : undefined,
  };
  const key = JSON.stringify(filters);
  const change = (values: Record<string, string | undefined>) => {
    setHistorical(false);
    setStreamLines([]);
    setFocused(undefined);
    setParams(
      (p) => {
        for (const [k, v] of Object.entries(values)) {
          if (v !== undefined && v !== "") p.set(k, v);
          else p.delete(k);
        }
        return p;
      },
      { replace: true },
    );
  };
  const history = useInfiniteQuery({
    queryKey: ["flows-wb", project, "logs-history", executionId, key],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ signal, pageParam }) =>
      unwrap(
        await api.GET("/flows/workbench/executions/{execution_id}/logs", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            path: { execution_id: executionId },
            query: { ...filters, limit: 200, cursor: pageParam },
          },
        }),
      ),
    getNextPageParam: (last) =>
      last.has_more ? last.next_cursor || undefined : undefined,
    enabled: !!state && !streaming,
    retry: false,
    refetchOnWindowFocus: false,
  });
  useEffect(() => {
    if (!streaming) {
      setConnection("idle");
      return;
    }
    const controller = new AbortController();
    let timer: ReturnType<typeof setTimeout> | undefined;
    let buffer: Log[] = [];
    let total = 0;
    setConnection("connecting");
    setStreamLines([]);
    setCount(0);
    const flush = () => {
      timer = undefined;
      if (buffer.length) {
        const next = buffer;
        buffer = [];
        total += next.length;
        setCount(total);
        setStreamLines((old) => [...old, ...next].slice(-windowSize));
      }
    };
    (async () => {
      try {
        const response = await api.GET(
          "/flows/workbench/executions/{execution_id}/logs/follow",
          {
            signal: controller.signal,
            params: {
              header: { "X-Project-ID": project },
              path: { execution_id: executionId },
              query: JSON.parse(key),
            },
            parseAs: "stream",
          },
        );
        if (response.error || !response.data) unwrap(response);
        setConnection("live");
        const reader = response.data!.getReader();
        const decoder = new TextDecoder();
        let pending = "";
        while (!controller.signal.aborted) {
          const { value, done } = await reader.read();
          if (done) break;
          pending += decoder.decode(value, { stream: true });
          let at: number;
          while ((at = pending.indexOf("\n\n")) >= 0) {
            const event = pending.slice(0, at);
            pending = pending.slice(at + 2);
            if (event.startsWith("event: error"))
              throw Error(t("lc.streamLost"));
            for (const line of event.split("\n")) {
              if (line.startsWith("data: ")) {
                buffer.push(JSON.parse(line.slice(6)) as Log);
                if (!timer) timer = setTimeout(flush, 200);
              }
            }
          }
        }
        flush();
        if (!controller.signal.aborted) setConnection("interrupted");
      } catch (e) {
        if (!controller.signal.aborted) {
          setError(e);
          setConnection("interrupted");
        }
      }
    })();
    return () => {
      controller.abort();
      if (timer) clearTimeout(timer);
    };
  }, [streaming, project, executionId, key, seed, t]);
  const lines = useMemo(
    () =>
      streamLines.length && !historical && (streaming || !history.data)
        ? streamLines
        : history.data?.pages.flatMap((p) => p.items) || [],
    [streamLines, historical, history.data, streaming],
  );
  useEffect(() => {
    if (follow && scroll.current)
      scroll.current.scrollTop = scroll.current.scrollHeight;
  }, [lines, follow]);
  const currentTask = tasks?.items.find((r) => r.task_run_id === selected);
  const groups = useMemo(() => {
    const map = new Map<
      string,
      { id: string; name: string; lines: { log: Log; index: number }[] }
    >();
    lines.forEach((log, index) => {
      const id = log.task_run_id || "execution";
      if (!map.has(id))
        map.set(id, { id, name: log.task_id || executionId, lines: [] });
      map.get(id)!.lines.push({ log, index });
    });
    if (selected && !map.has(selected) && currentTask)
      map.set(selected, { id: selected, name: currentTask.task_id, lines: [] });
    return [...map.values()];
  }, [lines, selected, currentTask, executionId]);
  const navigateLevel = (type: string, direction: number) => {
    const indices = lines.flatMap((log, i) => (log.level === type ? [i] : []));
    if (!indices.length) return;
    const current = indices.indexOf(focused ?? -1);
    const index =
      indices[(current + direction + indices.length) % indices.length];
    setFocused(index);
    setFollow(false);
    const id = lines[index].task_run_id || "execution";
    setCollapsed((old) => {
      const next = new Set(old);
      next.delete(id);
      return next;
    });
    requestAnimationFrame(() =>
      scroll.current
        ?.querySelector(`[data-log-index="${index}"]`)
        ?.scrollIntoView({ block: "center" }),
    );
  };
  const exported = async () =>
    unwrap(
      await api.GET(
        "/flows/workbench/executions/{execution_id}/logs/download",
        {
          params: {
            header: { "X-Project-ID": project },
            path: { execution_id: executionId },
            query: filters,
          },
          parseAs: "text",
        },
      ),
    );
  const copyAll = async () => {
    try {
      await navigator.clipboard.writeText(await exported());
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    } catch (e) {
      setError(e);
    }
  };
  const download = async () => {
    try {
      const data = await exported();
      const url = URL.createObjectURL(new Blob([data], { type: "text/plain" }));
      const a = document.createElement("a");
      a.href = url;
      a.download = executionId + ".log";
      a.click();
      URL.revokeObjectURL(url);
    } catch (e) {
      setError(e);
    }
  };
  const draw = (log: Log, index: number) => (
    <div
      data-log-index={index}
      key={index}
      className={
        "group flex gap-4 border-b border-border/40 border-l-2 px-3 py-2 text-xs " +
        (log.level === "ERROR"
          ? "border-l-destructive bg-destructive/5"
          : log.level === "WARN"
            ? "border-l-warning bg-warning/5"
            : "border-l-transparent") +
        (focused === index ? " ring-1 ring-inset ring-primary" : "")
      }
    >
      <button
        title={t("lc.filterState", { state: log.level })}
        className={
          "w-12 shrink-0 self-start text-left font-semibold " +
          (log.level === "ERROR"
            ? "text-destructive"
            : log.level === "WARN"
              ? "text-warning"
              : "text-primary")
        }
        onClick={() => change({ log_level: log.level, log_exact: "1" })}
      >
        {log.level}
      </button>
      <div className="min-w-0 flex-1">
        <div className="mb-1 flex flex-wrap gap-3 font-mono text-[11px] text-muted-foreground">
          <time>
            {new Date(log.timestamp)
              .toISOString()
              .replace("T", " ")
              .replace("Z", "")}
          </time>
          {mode === "temporal" && (
            <button
              className="hover:text-primary"
              onClick={() =>
                onSelect(log.task_id || undefined, log.task_run_id || undefined)
              }
            >
              {log.task_id}
            </button>
          )}
          {log.attempt !== undefined &&
            log.attempt !== null &&
            mode === "temporal" && (
              <span>{t("lc.attempt", { number: log.attempt + 1 })}</span>
            )}
        </div>
        <pre
          className={
            "font-mono text-xs leading-5 " +
            (wrap
              ? "whitespace-pre-wrap break-words"
              : "overflow-x-auto whitespace-pre")
          }
        >
          {cleanMessage(log.message)}
        </pre>
      </div>
      <Button
        size="icon"
        variant="ghost"
        className="size-6 shrink-0 opacity-0 group-hover:opacity-100 focus:opacity-100"
        aria-label={t("lc.copyLine")}
        onClick={() =>
          void navigator.clipboard.writeText(log.message).catch(setError)
        }
      >
        <Copy className="size-3" />
      </Button>
    </div>
  );
  return (
    <div
      className={
        compact
          ? "flex max-h-80 flex-col"
          : "flex h-[calc(100dvh-260px)] min-h-[480px] flex-col"
      }
      data-testid="execution-logs"
    >
      <form
        className="flex flex-wrap items-center gap-2 border-b p-3"
        onSubmit={(e) => {
          e.preventDefault();
          change({ log_q: search });
        }}
      >
        <Input
          className="h-8 w-56"
          aria-label={t("lc.searchLogs")}
          placeholder={t("lc.searchLogs")}
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <Button type="submit" size="sm" variant="outline">
          {t("p1.searchAction")}
        </Button>
        <Select
          value={selected || "all"}
          onValueChange={(id) => {
            change({ attempt: undefined });
            const run = tasks?.items.find((t) => t.task_run_id === id);
            onSelect(run?.task_id, run?.task_run_id);
          }}
        >
          <SelectTrigger className="h-8 w-44" aria-label={t("lc.allTasks")}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="all">{t("lc.allTasks")}</SelectItem>
            {tasks?.items.map((run) => (
              <SelectItem key={run.task_run_id} value={run.task_run_id}>
                {run.task_id}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Select
          value={level}
          onValueChange={(v) => change({ log_level: v, log_exact: undefined })}
        >
          <SelectTrigger className="h-8 w-40" aria-label={t("wb.logs")}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="ALL">{t("lc.allLevels")}</SelectItem>
            {["TRACE", "DEBUG", "INFO", "WARN", "ERROR"].map((v) => (
              <SelectItem value={v} key={v}>
                {t(exact && level === v ? "lc.exactLevel" : "lc.minimum", {
                  level: v,
                })}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        {currentTask && currentTask.attempts.length > 0 && (
          <Select
            value={attempt === undefined ? "all" : String(attempt)}
            onValueChange={(v) =>
              change({ attempt: v === "all" ? undefined : v })
            }
          >
            <SelectTrigger
              className="h-8 w-36"
              aria-label={t("lc.allAttempts")}
            >
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="all">{t("lc.allAttempts")}</SelectItem>
              {currentTask.attempts.map((a) => (
                <SelectItem key={a.attempt} value={String(a.attempt)}>
                  {t("lc.attempt", { number: a.attempt + 1 })}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        )}
        <Button
          type="button"
          size="icon"
          variant="ghost"
          aria-label={t("wb.refresh")}
          onClick={() => {
            setError(undefined);
            if (streaming) setSeed((v) => v + 1);
            else {
              setStreamLines([]);
              void history.refetch();
            }
          }}
        >
          <RefreshCw className="size-4" />
        </Button>
      </form>
      <div className="flex flex-wrap items-center gap-2 border-b px-3 py-2">
        {["ERROR", "WARN"].map((type) => {
          const n = lines.filter((l) => l.level === type).length;
          return (
            <div
              key={type}
              className={
                "flex items-center rounded-md border text-xs " +
                (type === "ERROR" ? "text-destructive" : "text-warning")
              }
            >
              <span className="pl-2">
                {type} · {n}
              </span>
              <Button
                size="icon"
                variant="ghost"
                className="size-7"
                disabled={!n}
                aria-label={t(
                  type === "ERROR" ? "lc.previousError" : "lc.previousWarning",
                )}
                onClick={() => navigateLevel(type, -1)}
              >
                <ArrowUp className="size-3" />
              </Button>
              <Button
                size="icon"
                variant="ghost"
                className="size-7"
                disabled={!n}
                aria-label={t(
                  type === "ERROR" ? "lc.nextError" : "lc.nextWarning",
                )}
                onClick={() => navigateLevel(type, 1)}
              >
                <ArrowDown className="size-3" />
              </Button>
            </div>
          );
        })}
        <Button
          size="sm"
          variant="outline"
          onClick={() =>
            setCollapsed(
              collapsed.size ? new Set() : new Set(groups.map((g) => g.id)),
            )
          }
          disabled={mode === "temporal"}
        >
          {t(collapsed.size ? "lc.expand" : "lc.collapse")}
        </Button>
        <Button
          size="sm"
          variant="outline"
          onClick={() =>
            setMode((v) => (v === "grouped" ? "temporal" : "grouped"))
          }
        >
          {t(mode === "grouped" ? "lc.temporal" : "lc.grouped")}
        </Button>
        <span className="ml-auto text-xs text-muted-foreground">
          {t("lc.loadedOnly", { count: lines.length })}
        </span>
        <Button
          size="icon"
          variant="ghost"
          aria-label={t("lc.download")}
          onClick={() => void download()}
        >
          <Download className="size-4" />
        </Button>
        <Button
          size="icon"
          variant="ghost"
          aria-label={t("lc.copy")}
          onClick={() => void copyAll()}
        >
          <Copy className="size-4" />
        </Button>
        {copied && (
          <span className="text-xs text-success" role="status">
            {t("lc.copied")}
          </span>
        )}
      </div>
      <FlowErrorNotice error={error || history.error || tasksError} />
      {connection === "interrupted" && (
        <div className="flex items-center gap-2 p-3 text-sm text-warning">
          {t("lc.streamLost")}
          <Button
            size="sm"
            variant="outline"
            onClick={() => {
              setError(undefined);
              setSeed((v) => v + 1);
            }}
          >
            {t("lc.reconnect")}
          </Button>
          <Button size="sm" variant="ghost" onClick={() => setHistorical(true)}>
            {t("lc.history")}
          </Button>
        </div>
      )}
      <div
        ref={scroll}
        className="min-h-0 flex-1 overflow-auto"
        onScroll={() => {
          const el = scroll.current;
          if (el && el.scrollHeight - el.scrollTop - el.clientHeight > 80)
            setFollow(false);
        }}
      >
        {mode === "temporal"
          ? lines.map(draw)
          : groups.map((group) => {
              const run = tasks?.items.find((r) => r.task_run_id === group.id);
              return (
                <section className="border-b" key={group.id}>
                  <div className="sticky top-0 z-10 flex items-center gap-3 border-b bg-surface px-3 py-2">
                    <button
                      className="flex items-center gap-2 text-sm font-semibold"
                      aria-expanded={!collapsed.has(group.id)}
                      onClick={() =>
                        setCollapsed((old) => {
                          const next = new Set(old);
                          if (next.has(group.id)) next.delete(group.id);
                          else next.add(group.id);
                          return next;
                        })
                      }
                    >
                      {showRunMetadata ? (
                        collapsed.has(group.id) ? (
                          <ChevronRight className="size-4" />
                        ) : (
                          <ChevronDown className="size-4" />
                        )
                      ) : null}
                      {group.name}
                    </button>
                    {showRunMetadata && run && (
                      <>
                        <NativeState value={run.native_state} />
                        <span className="ml-auto text-xs text-muted-foreground">
                          {t("lc.attemptCount", { count: run.attempts.length })}
                        </span>
                      </>
                    )}
                  </div>
                  {!collapsed.has(group.id) &&
                    group.lines.map(({ log, index }, position) => (
                      <div key={index}>
                        {log.attempt != null &&
                          (showRunMetadata ||
                            (run?.attempts.length ?? 0) > 1 ||
                            log.attempt > 0) &&
                          (position === 0 ||
                            group.lines[position - 1].log.attempt !==
                              log.attempt) && (
                            <div className="border-b bg-muted/30 px-4 py-1 text-xs text-muted-foreground">
                              {t("lc.attempt", { number: log.attempt + 1 })}
                            </div>
                          )}
                        {draw(log, index)}
                      </div>
                    ))}
                </section>
              );
            })}
        {!lines.length && (
          <p className="px-4 py-8 text-sm text-muted-foreground">
            {history.isFetching || connection === "connecting"
              ? t("lc.loading")
              : t(compact ? "batch.noText" : "lc.noLogs")}
          </p>
        )}
      </div>
      <div className="flex flex-wrap items-center gap-4 border-t px-3 py-2 text-xs text-muted-foreground">
        <span className={connection === "live" ? "text-success" : ""}>
          {t(connection === "live" ? "lc.live" : "lc.history")}
        </span>
        <label className="flex items-center gap-2">
          <Checkbox
            checked={follow}
            onCheckedChange={(v) => setFollow(v === true)}
          />
          {t("lc.follow")}
        </label>
        <label className="flex items-center gap-2">
          <Checkbox
            checked={wrap}
            onCheckedChange={(v) => setWrap(v === true)}
          />
          {t("lc.wrap")}
        </label>
        {streamLines.length > 0 && !historical && (
          <Button
            size="sm"
            variant="ghost"
            onClick={() => {
              setHistorical(true);
              setStreamLines([]);
            }}
          >
            {t("lc.history")}
          </Button>
        )}
        {history.hasNextPage && !streaming && (
          <Button
            className="ml-auto"
            size="sm"
            variant="ghost"
            disabled={history.isFetchingNextPage}
            onClick={() => void history.fetchNextPage()}
          >
            {t("lc.loadMore")}
          </Button>
        )}
        {tasks?.has_more && (
          <Button
            size="sm"
            variant="ghost"
            onClick={() => onNextTasks(tasks.next_cursor || undefined)}
          >
            {t("wb.next")}: {t("wb.taskRuns")}
          </Button>
        )}
      </div>
      {count > windowSize && (
        <p className="px-3 py-1 text-xs text-muted-foreground">
          {t("lc.windowLimit", { count: windowSize })}
        </p>
      )}
      {!compact && (
        <LogChildren
          project={project}
          executionId={executionId}
          state={state}
        />
      )}
    </div>
  );
}
function LogChildren({
  project,
  executionId,
  state,
}: {
  project: string;
  executionId: string;
  state?: string;
}) {
  const { t } = useTranslation();
  const [cursor, setCursor] = useState<string>();
  const query = useQuery({
    queryKey: ["flows-wb", project, "log-children", executionId, cursor],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/workbench/executions", {
          signal,
          params: {
            header: { "X-Project-ID": project },
            query: { parent_execution_id: executionId, limit: 10, cursor },
          },
        }),
      ),
    refetchInterval: state && isActiveState(state) ? 3000 : false,
  });
  if (!query.data?.items.length) return null;
  return (
    <div className="max-h-52 shrink-0 overflow-auto border-t p-3">
      <h3 className="mb-2 text-xs font-semibold">{t("lc.childLogs")}</h3>
      <div className="flex flex-wrap gap-2">
        {query.data.items.map((child, i) => {
          let label = child.iteration_value || String(i + 1);
          try {
            const v = JSON.parse(label);
            label =
              typeof v === "object" && v !== null
                ? String(v.host || v.asset_id || child.iteration_index || i + 1)
                : String(v);
          } catch {
            /* Plain native iteration value. */
          }
          return (
            <Link
              className="flex items-center gap-2 rounded-md border px-3 py-2 text-xs hover:bg-muted"
              key={child.execution_id}
              to={"/flows/runs/" + child.execution_id + "?tab=logs"}
            >
              <span className="max-w-44 truncate">{label}</span>
              <NativeState value={child.native_state} />
            </Link>
          );
        })}
      </div>
      {query.data.has_more && (
        <Button
          size="sm"
          variant="ghost"
          onClick={() => setCursor(query.data!.next_cursor || undefined)}
        >
          {t("wb.next")}
        </Button>
      )}
    </div>
  );
}
