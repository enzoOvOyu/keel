import { useDeferredValue, useRef, useState } from "react";
import { useInfiniteQuery, useMutation, useQuery } from "@tanstack/react-query";
import { ArrowUpRight, Loader2, Search, Server, Terminal } from "lucide-react";
import { useTranslation } from "react-i18next";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@keel/ui/components/select";
import { Skeleton } from "@keel/ui/components/skeleton";
import { Textarea } from "@keel/ui/components/textarea";
import { Link, useSearchParams } from "@/routing";
import { ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";
import "./batchI18n";

export function BatchCommands() {
  const { t } = useTranslation();
  const scope = useEngineering();
  if (scope.isPending) return <Skeleton className="h-72" />;
  if (scope.error) return <ErrorNotice error={scope.error} />;
  const project = scope.data?.project_id;
  const permissions = scope.data?.permissions ?? [];
  if (
    !project ||
    !["flows.read", "provision.read", "autojobs.execution.read"].every(
      (permission) => permissions.includes(permission),
    )
  )
    return <p role="alert">{t("flows.denied")}</p>;
  return (
    <CommandWorkspace
      key={project + ":" + (scope.data?.deployment_id ?? "")}
      project={project}
      deployment={scope.data?.deployment_id ?? ""}
      canLaunch={permissions.includes("autojobs.execution.launch")}
    />
  );
}

function CommandWorkspace({
  project,
  deployment,
  canLaunch,
}: {
  project: string;
  deployment: string;
  canLaunch: boolean;
}) {
  const { t, i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const [params, setParams] = useSearchParams();
  const batchId = params.get("batch");
  const [search, setSearch] = useState("");
  const q = useDeferredValue(search.trim());
  const [selection, setSelection] = useState<Set<string>>(() => new Set());
  const [command, setCommand] = useState("");
  const [profile, setProfile] = useState("");
  const attempt = useRef<{ signature: string; key: string } | null>(null);
  const scopeKey = ["flows", project, deployment, "commands"];
  const targets = useInfiniteQuery({
    queryKey: [...scopeKey, "targets", q],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET("/provision/command-targets", {
          signal,
          params: { query: { q, cursor: pageParam, limit: 50 } },
        }),
      ),
    getNextPageParam: (page) => page.next_cursor ?? undefined,
  });
  const profiles = useQuery({
    queryKey: [...scopeKey, "profiles"],
    enabled: canLaunch,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/script-batches/options", {
          signal,
          params: { header: { "X-Project-ID": project } },
        }),
      ),
  });
  const availableProfiles = profiles.data?.profiles ?? [];
  const credential =
    profile ||
    (availableProfiles.length === 1 ? availableProfiles[0].credential_ref : "");
  const launch = useMutation({
    mutationFn: async () => {
      const body = {
        asset_ids: [...selection].sort(),
        command,
        credential_ref: credential,
      };
      const signature = JSON.stringify(body);
      if (attempt.current?.signature !== signature)
        attempt.current = { signature, key: crypto.randomUUID() };
      return unwrap(
        await api.POST("/provision/command-batches", {
          params: {
            header: {
              ...csrfHeaders(),
              "Idempotency-Key": attempt.current.key,
            },
          },
          body,
        }),
      );
    },
    onSuccess: (batch) => {
      if (batch.dispatch_state !== "unknown") attempt.current = null;
      setParams((previous) => {
        const next = new URLSearchParams(previous);
        next.set("batch", batch.batch_id);
        return next;
      });
    },
  });
  const rows = targets.data?.pages.flatMap((page) => page.items) ?? [];
  return (
    <main className="mx-auto max-w-[1680px] space-y-7 py-2">
      <div className="flex items-center gap-4">
        <div className="grid size-11 shrink-0 place-items-center rounded-xl bg-primary/10 text-primary">
          <Terminal className="size-5" />
        </div>
        <h1 className="text-2xl font-semibold tracking-tight">
          {t("flows.commands")}
        </h1>
      </div>
      <div className="grid overflow-hidden rounded-xl border bg-card lg:min-h-[34rem] lg:grid-cols-[minmax(19rem,24rem)_minmax(0,1fr)]">
        <div className="flex min-w-0 flex-col border-b lg:border-r lg:border-b-0">
          <section className="flex-1 space-y-4 p-5">
            <div className="flex items-center justify-between gap-2">
              <h2 className="flex items-center gap-2.5 text-sm font-semibold">
                <Server className="size-4 text-muted-foreground" />
                {w("已交付设备", "Delivered devices")}
              </h2>
              <Badge variant="secondary">
                {w(`已选 ${selection.size}`, `${selection.size} selected`)}
              </Badge>
            </div>
            <div className="relative">
              <Search className="pointer-events-none absolute left-3 top-2.5 size-4 text-muted-foreground" />
              <Input
                className="pl-9"
                aria-label={w("搜索设备", "Search devices")}
                placeholder={w(
                  "按设备名或管理地址搜索",
                  "Find a device or management address",
                )}
                maxLength={200}
                value={search}
                onChange={(event) => setSearch(event.target.value)}
              />
            </div>
            <ErrorNotice
              error={targets.error}
              retry={() => void targets.refetch()}
            />
            {targets.isPending ? (
              <Skeleton className="h-24" />
            ) : rows.length ? (
              <div className="max-h-80 divide-y overflow-y-auto rounded-md">
                {rows.map((device) => {
                  const selected = selection.has(device.asset_id);
                  return (
                    <label
                      key={device.asset_id}
                      className="flex cursor-pointer items-center gap-3 px-3 py-3 transition-colors hover:bg-muted/50 has-[[data-state=checked]]:bg-primary/5"
                    >
                      <Checkbox
                        checked={selected}
                        disabled={
                          !canLaunch ||
                          launch.isPending ||
                          (!selected && selection.size === 200)
                        }
                        onCheckedChange={(checked) =>
                          setSelection((previous) => {
                            const next = new Set(previous);
                            if (checked) next.add(device.asset_id);
                            else next.delete(device.asset_id);
                            return next;
                          })
                        }
                      />
                      <span className="min-w-0">
                        <span className="block truncate text-sm font-medium">
                          {device.display_name}
                        </span>
                        <span className="block truncate font-mono text-xs text-muted-foreground">
                          {device.management_address}
                        </span>
                      </span>
                    </label>
                  );
                })}
              </div>
            ) : (
              !targets.error && (
                <p className="px-2 py-5 text-sm text-muted-foreground">
                  {q
                    ? w("没有匹配的设备", "No matching devices")
                    : w(
                        "当前项目暂无具备管理地址的已交付设备",
                        "No delivered devices with a management address in this project",
                      )}
                </p>
              )
            )}
            {targets.hasNextPage && (
              <Button
                size="sm"
                variant="outline"
                disabled={targets.isFetchingNextPage}
                onClick={() => void targets.fetchNextPage()}
              >
                {w("加载更多设备", "Load more devices")}
              </Button>
            )}
          </section>
          <section className="space-y-3 border-t bg-muted/20 p-5">
            <Label htmlFor="batch-command">{w("命令", "Command")}</Label>
            <Textarea
              id="batch-command"
              value={command}
              onChange={(event) => setCommand(event.target.value)}
              placeholder="date"
              className="min-h-32 border-border/75 bg-card font-mono text-sm leading-6"
              maxLength={262144}
              spellCheck={false}
              disabled={!canLaunch || launch.isPending}
            />
            <ErrorNotice error={profiles.error || launch.error} />
            {availableProfiles.length > 1 && (
              <Select
                value={credential}
                onValueChange={setProfile}
                disabled={launch.isPending}
              >
                <SelectTrigger
                  aria-label={w("SSH 执行配置", "SSH execution profile")}
                  className="w-full"
                >
                  <SelectValue
                    placeholder={w(
                      "选择 SSH 执行配置",
                      "Select an SSH execution profile",
                    )}
                  />
                </SelectTrigger>
                <SelectContent>
                  {availableProfiles.map((item) => (
                    <SelectItem
                      key={item.credential_ref}
                      value={item.credential_ref}
                    >
                      {item.name}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            )}
            {canLaunch && profiles.isSuccess && !availableProfiles.length && (
              <p className="text-xs text-muted-foreground">
                {w(
                  "当前项目尚未配置 SSH 执行配置。",
                  "No SSH execution profile is configured for this project.",
                )}
              </p>
            )}
            {!canLaunch && (
              <p className="text-xs text-muted-foreground">
                {w(
                  "当前账号没有执行权限。",
                  "Your account cannot launch executions.",
                )}
              </p>
            )}
            <Button
              className="w-full"
              disabled={
                !canLaunch ||
                !selection.size ||
                !command.trim() ||
                !credential ||
                launch.isPending
              }
              onClick={() => launch.mutate()}
            >
              {launch.isPending ? (
                <Loader2 className="animate-spin" />
              ) : (
                <Terminal />
              )}
              {selection.size
                ? w(
                    `在 ${selection.size} 台设备上执行`,
                    `Run on ${selection.size} devices`,
                  )
                : w("执行命令", "Run command")}
            </Button>
          </section>
        </div>
        <CommandResults
          key={batchId}
          batchId={batchId}
          project={project}
          deployment={deployment}
        />
      </div>
    </main>
  );
}

function CommandResults({
  batchId,
  project,
  deployment,
}: {
  batchId: string | null;
  project: string;
  deployment: string;
}) {
  const { t, i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const [cursors, setCursors] = useState<string[]>([]);
  const cursor = cursors.at(-1);
  const result = useQuery({
    queryKey: ["flows", project, deployment, "command-result", batchId, cursor],
    enabled: !!batchId,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/flows/script-batches/{batch_id}", {
          signal,
          params: {
            path: { batch_id: batchId! },
            header: { "X-Project-ID": project },
            query: { cursor, limit: 20 },
          },
        }),
      ),
    refetchInterval: (query) => {
      const data = query.state.data;
      if (!data || data.summary.dispatch_state === "failed") return false;
      if (
        data.progress &&
        data.progress.counts.completed >= data.progress.counts.total &&
        data.progress.counts.total > 0
      )
        return false;
      if (
        data.summary.runtime &&
        ["success", "failed", "cancelled", "warning"].includes(
          data.summary.runtime.status,
        )
      )
        return false;
      return 2500;
    },
  });
  const summary = result.data?.summary;
  const progress = result.data?.progress;
  return (
    <section className="min-w-0 bg-sidebar text-sidebar-foreground">
      <div className="flex min-h-16 flex-wrap items-center justify-between gap-3 border-b border-sidebar-border px-5 py-3">
        <div className="flex items-center gap-3">
          <Terminal className="size-4 text-sidebar-muted" />
          <h2 className="text-sm font-semibold text-sidebar-accent-foreground">
            {w("执行回显", "Command output")}
          </h2>
        </div>
        {batchId && (
          <Button
            asChild
            size="sm"
            variant="ghost"
            className="text-sidebar-foreground hover:bg-sidebar-accent hover:text-sidebar-accent-foreground"
          >
            <Link to={`/flows/jobs/${batchId}`}>
              {w("工程任务", "Engineering task")} <ArrowUpRight />
            </Link>
          </Button>
        )}
      </div>
      {progress && (
        <div className="flex flex-wrap items-center gap-x-5 gap-y-2 border-b border-sidebar-border px-5 py-3 text-xs tabular-nums">
          <span className="font-medium">
            {w(
              `${progress.counts.completed}/${progress.counts.total} 已结束`,
              `${progress.counts.completed}/${progress.counts.total} finished`,
            )}
          </span>
          <span className="text-sidebar-muted">
            {w(
              `成功 ${progress.counts.success}`,
              `${progress.counts.success} succeeded`,
            )}
          </span>
          {progress.counts.failed > 0 && (
            <Badge variant="destructive">
              {w(
                `失败 ${progress.counts.failed}`,
                `${progress.counts.failed} failed`,
              )}
            </Badge>
          )}
        </div>
      )}
      <div className="p-5" aria-live="polite">
        <ErrorNotice error={result.error} retry={() => void result.refetch()} />
        {!batchId ? (
          <p className="grid min-h-52 content-center px-4 text-center text-sm text-sidebar-muted lg:min-h-[25rem]">
            {w(
              "命令执行后，输出将按设备显示在这里。",
              "Run a command to see output for each device.",
            )}
          </p>
        ) : result.isPending ? (
          <Skeleton className="h-32" />
        ) : (
          <>
            {summary?.message && (
              <p
                role="status"
                className="mb-3 break-words text-sm text-destructive"
              >
                {summary.message}
              </p>
            )}
            {!progress?.items.length &&
              !result.error &&
              summary?.dispatch_state !== "failed" && (
                <p className="py-8 text-center text-sm text-sidebar-muted">
                  {w(
                    "正在等待 Kestra 返回节点状态。",
                    "Waiting for Kestra to report device status.",
                  )}
                </p>
              )}
            <div className="divide-y divide-sidebar-border">
              {progress?.items.map((node) => {
                const stdout = node.result?.stdout_preview;
                const stderr = node.result?.stderr_preview;
                const output = [stdout, stderr || node.error].filter(
                  (value): value is string =>
                    typeof value === "string" && value.length > 0,
                );
                return (
                  <article
                    key={node.target_id}
                    className="px-1 py-3 first:pt-0"
                  >
                    <div className="mb-2 flex flex-wrap items-center gap-2">
                      <h3 className="mr-auto min-w-0 break-all text-sm font-medium">
                        {node.label}
                      </h3>
                      {node.exit_code != null && (
                        <code className="text-xs text-sidebar-muted">
                          exit {node.exit_code}
                        </code>
                      )}
                      <Badge
                        variant={
                          node.status === "failed" ? "destructive" : "secondary"
                        }
                      >
                        {t(`batch.status.${node.status}`)}
                      </Badge>
                    </div>
                    {output.length > 0 && (
                      <pre className="max-h-52 overflow-auto whitespace-pre-wrap break-words rounded-md bg-sidebar-accent px-3 py-2.5 font-mono text-xs leading-5">
                        {output.join("\n")}
                      </pre>
                    )}
                    {node.completed && !output.length && (
                      <p className="text-xs text-sidebar-muted">
                        {w("无文本回显", "No text output")}
                      </p>
                    )}
                    {(node.result?.stdout_truncated === true ||
                      node.result?.stderr_truncated === true) && (
                      <p className="pt-1.5 text-xs text-sidebar-muted">
                        {w(
                          "完整输出见工程任务。",
                          "Full output is available in the engineering task.",
                        )}
                      </p>
                    )}
                  </article>
                );
              })}
            </div>
            {(cursor || progress?.next_cursor) && (
              <div className="mt-4 flex justify-end gap-2">
                <Button
                  variant="ghost"
                  className="border border-sidebar-border hover:bg-sidebar-accent hover:text-sidebar-accent-foreground"
                  size="sm"
                  disabled={!cursor}
                  onClick={() =>
                    setCursors((previous) => previous.slice(0, -1))
                  }
                >
                  {w("上一页", "Previous")}
                </Button>
                <Button
                  variant="ghost"
                  className="border border-sidebar-border hover:bg-sidebar-accent hover:text-sidebar-accent-foreground"
                  size="sm"
                  disabled={!progress?.next_cursor}
                  onClick={() => {
                    if (progress?.next_cursor)
                      setCursors((previous) => [
                        ...previous,
                        progress.next_cursor!,
                      ]);
                  }}
                >
                  {w("下一页", "Next")}
                </Button>
              </div>
            )}
          </>
        )}
      </div>
    </section>
  );
}
