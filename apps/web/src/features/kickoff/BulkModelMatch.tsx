import { useEffect, useRef, useState } from "react";
import {
  useInfiniteQuery,
  useMutation,
  useQueries,
  useQueryClient,
} from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Layers3, Loader2 } from "lucide-react";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";
import { ModelGroupBinding } from "./ModelGroupBinding";
import { TemplateDetails } from "../cmdb/CatalogDetails";
import { Link } from "@/routing";
import { useTaskLabels } from "./TaskRecord";
import { activeAdoption } from "./ReviewTasks";

type S = components["schemas"];
function useWords() {
  const { i18n } = useTranslation();
  return (zh: string, en: string) => (i18n.language.startsWith("zh") ? zh : en);
}

// 项目入口与单次导入共享同一窗口，工程上下文始终由项目路由提供。
export function BulkModelMatch({ job }: { job?: S["KickoffImport"] }) {
  const w = useWords();
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button variant="outline" size="sm" onClick={() => setOpen(true)}>
        <Layers3 />
        {w("批量匹配型号", "Match model groups")}
      </Button>
      {open && <ModelMatchWindow job={job} close={() => setOpen(false)} />}
    </>
  );
}

export function useModelGroups(projectId: string, job?: S["KickoffImport"]) {
  return useInfiniteQuery({
    queryKey: [
      "kickoff",
      "bulk-model-groups",
      projectId,
      job?.import_id,
      job?.review_revision,
    ],
    enabled: !!projectId,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET("/kickoff/review-queues", {
          signal,
          params: {
            query: {
              project_id: projectId,
              import_id: job?.import_id,
              group_by: "source_model",
              limit: 50,
              cursor: pageParam,
            },
          },
        }),
      ),
    getNextPageParam: (page) => page.next_cursor || undefined,
  });
}

function ModelMatchWindow({
  job,
  close,
}: {
  job?: S["KickoffImport"];
  close: () => void;
}) {
  const w = useWords();
  const scope = useEngineering();
  const cache = useQueryClient();
  const projectId = scope.data?.project_id || "";
  const [binding, setBinding] = useState<S["KickoffReviewGroup"]>();
  const [submitted, setSubmitted] = useState<string[]>([]);
  const [busyImports, setBusyImports] = useState<string[]>([]);
  const requestKeys = useRef(new Map<string, string>());
  const refreshed = useRef("");
  const { label: taskLabel } = useTaskLabels();
  const allowed = !!scope.data?.permissions.includes("kickoff.review.approve");
  const groups = useModelGroups(projectId, job);
  const rows = groups.data?.pages.flatMap((p) => p.items) || [];
  const tracked = [
    ...new Set(
      job ? [job.import_id] : [...rows.map((g) => g.import_id), ...submitted],
    ),
  ];
  const taskQueries = useQueries({
    queries: tracked.map((importId) => ({
      queryKey: ["kickoff-model-tasks", projectId, importId],
      queryFn: async () =>
        unwrap(
          await api.GET("/kickoff/imports/{importId}/review-tasks", {
            params: {
              path: { importId },
              query: { category: "model_matching", limit: 20 },
            },
          }),
        ),
      refetchInterval: 2000,
    })),
  });
  const latestTasks = taskQueries.flatMap(
    (query) => query.data?.items.slice(0, 1) || [],
  );
  const terminal = latestTasks
    .filter((task) => ["succeeded", "failed", "cancelled"].includes(task.state))
    .map((task) => `${task.task_id}:${task.state}`)
    .join(",");
  useEffect(() => {
    if (terminal && refreshed.current !== terminal) {
      refreshed.current = terminal;
      void cache.invalidateQueries({ queryKey: ["kickoff"] });
      void cache.invalidateQueries({ queryKey: ["kickoff-review-tasks"] });
      void cache.invalidateQueries({ queryKey: ["kickoff-task-history"] });
    }
  }, [terminal, cache]);
  const match = useMutation({
    mutationFn: async () => {
      const imports: S["KickoffImport"][] = job ? [job] : [];
      if (!job) {
        let cursor: string | undefined;
        do {
          const page = unwrap(
            await api.GET("/kickoff/imports", {
              params: { query: { project_id: projectId, limit: 100, cursor } },
            }),
          );
          imports.push(...page.items);
          cursor = page.next_cursor || undefined;
        } while (cursor);
      }
      const busy: string[] = [];
      const eligible = imports.filter((item) =>
        ["awaiting_review", "partially_committed"].includes(item.state),
      );
      for (const item of eligible) {
        const importId = item.import_id;
        const existing = unwrap(
          await api.GET("/kickoff/imports/{importId}/review-tasks", {
            params: { path: { importId }, query: { limit: 20 } },
          }),
        );
        const active = existing.items.find((task) =>
          activeAdoption(task.state),
        );
        if (active && active.action !== "match_models") {
          busy.push(item.display_name);
          continue;
        }
        if (active) requestKeys.current.delete(importId);
        if (!active) {
          let key = requestKeys.current.get(importId);
          if (!key) {
            key = crypto.randomUUID();
            requestKeys.current.set(importId, key);
          }
          unwrap(
            await api.POST("/kickoff/imports/{importId}/review-tasks", {
              params: {
                path: { importId },
                header: { ...csrfHeaders(), "Idempotency-Key": key },
              },
              body: { action: "match_models", filters: {} },
            }),
          );
          requestKeys.current.delete(importId);
        }
        setSubmitted((previous) =>
          previous.includes(importId) ? previous : [...previous, importId],
        );
        void cache.invalidateQueries({
          queryKey: ["kickoff-model-tasks", projectId, importId],
        });
      }
      setBusyImports(busy);
      return eligible.length;
    },
    onSettled: () => {
      void cache.invalidateQueries({
        queryKey: ["kickoff-model-tasks", projectId],
      });
      void cache.invalidateQueries({ queryKey: ["kickoff-review-tasks"] });
    },
  });
  const matching = latestTasks.some((task) => activeAdoption(task.state));
  return (
    <Sheet
      open
      onOpenChange={(value) => {
        if (!value) close();
      }}
    >
      <SheetContent className="w-full overflow-y-auto sm:max-w-3xl">
        <SheetHeader>
          <SheetTitle>
            {w("识别型号与配置匹配", "Recognized models and configurations")}
          </SheetTitle>
          <SheetDescription>
            {job
              ? w("当前导入批次", "Current import")
              : w("当前项目全部导入批次", "All imports in this project")}{" "}
          </SheetDescription>
        </SheetHeader>
        <div className="space-y-4 px-4 pb-6">
          <p className="text-sm text-muted-foreground">
            {w(
              "精确匹配已发布型号并复用预期配置。型号匹配不会采用或入库设备与端口；真实关系的待入库状态单独处理，已确认绑定和来源字段保持不变。",
              "Match published models and reuse expected configurations. Matching does not adopt or commit devices or ports. Pending relationships are handled separately; confirmed bindings and source fields remain unchanged.",
            )}
          </p>
          <div className="flex flex-wrap items-center gap-3">
            <Button
              disabled={
                !allowed ||
                match.isPending ||
                groups.isLoading ||
                (!!job &&
                  (matching ||
                    !["awaiting_review", "partially_committed"].includes(
                      job.state,
                    )))
              }
              onClick={() => match.mutate()}
            >
              {match.isPending && <Loader2 className="animate-spin" />}
              {match.isPending
                ? w("正在提交任务…", "Submitting tasks…")
                : job && matching
                  ? w("型号匹配进行中", "Model matching in progress")
                  : w("批量精确匹配", "Run exact matching")}
            </Button>
            {!allowed && (
              <p className="text-xs text-muted-foreground">
                {w(
                  "当前权限仅可查看",
                  "Your permissions allow inspection only",
                )}
              </p>
            )}
          </div>
          <p className="text-xs text-muted-foreground">
            {w(
              "任务创建后由后台持续匹配，可关闭窗口，进度保留在任务记录中。使用现有设备候选，不重新解析或调用 AI。",
              "Matching continues in the background after task creation. You can close this window and follow Task history. It uses existing device candidates without parsing or AI calls.",
            )}
          </p>
          {latestTasks.map((task) => (
            <section
              key={task.task_id}
              className="space-y-2 rounded-lg border p-3 text-xs"
              aria-label={w("型号匹配任务", "Model matching task")}
            >
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="font-medium">
                  {w("型号精确匹配", "Exact model matching")} ·{" "}
                  {taskLabel(task.state)}
                </span>
                <Link
                  className="text-primary hover:underline"
                  to={`/kickoff/tasks?type=model_matching&import=${task.import_id}`}
                >
                  {w("查看匹配记录", "View matching history")}
                </Link>
              </div>
              <p className="tabular-nums">
                {w("已处理", "Processed")} {task.prepared}/{task.total} ·{" "}
                {w("已匹配", "Matched")} {task.model_matched} ·{" "}
                {w("未匹配", "Unmatched")} {task.model_unmatched} ·{" "}
                {w("跳过", "Skipped")} {task.skipped}
              </p>
              {task.error_code && (
                <p className="break-all font-mono text-destructive">
                  {task.error_code}
                </p>
              )}
            </section>
          ))}
          {match.isSuccess && match.data === 0 && (
            <p className="text-xs text-muted-foreground">
              {w(
                "当前范围没有可审核的设备批次。",
                "No reviewable device imports in this scope.",
              )}
            </p>
          )}
          {!!busyImports.length && (
            <p className="text-xs text-warning">
              {w(
                "以下批次已有其他处理中任务，本次未新建匹配任务",
                "These imports already have another active task; no matching task was created",
              )}
              : {busyImports.join(" · ")}
            </p>
          )}
          <ErrorNotice
            error={
              groups.error ||
              match.error ||
              taskQueries.find((query) => query.error)?.error
            }
          />
          {groups.isLoading ? (
            <p role="status">
              {w("正在读取识别型号…", "Loading recognized models…")}
            </p>
          ) : !groups.isError && rows.length === 0 ? (
            <p className="rounded-lg border p-6 text-sm text-muted-foreground">
              {w(
                "当前范围还没有识别型号组。导入设备资料后可在这里统一匹配。",
                "No recognized model groups in this scope. Import device sources to match them here.",
              )}
            </p>
          ) : null}
          {rows.map((group) => (
            <ModelGroup
              key={group.group_id}
              group={group}
              projectId={projectId}
              allowed={allowed && !match.isPending && !matching}
              bind={() => setBinding(group)}
            />
          ))}
          {groups.hasNextPage && (
            <Button
              variant="outline"
              disabled={groups.isFetchingNextPage}
              onClick={() => void groups.fetchNextPage()}
            >
              {w("加载更多型号组", "Load more model groups")}
            </Button>
          )}
        </div>
        {binding && (
          <ModelGroupBinding
            key={binding.group_id}
            group={binding}
            close={() => setBinding(undefined)}
          />
        )}
      </SheetContent>
    </Sheet>
  );
}

function ModelGroup({
  group,
  projectId,
  allowed,
  bind,
}: {
  group: S["KickoffReviewGroup"];
  projectId: string;
  allowed: boolean;
  bind: () => void;
}) {
  const w = useWords();
  const [open, setOpen] = useState(false);
  const records = useInfiniteQuery({
    queryKey: [
      "kickoff",
      "model-group-preview",
      projectId,
      group.import_id,
      group.group_id,
    ],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET("/kickoff/imports/{importId}/candidates", {
          signal,
          params: {
            path: { importId: group.import_id },
            query: {
              issue_group_id: group.group_id,
              limit: 5,
              cursor: pageParam,
            },
          },
        }),
      ),
    getNextPageParam: (page) => page.next_cursor || undefined,
  });
  const candidates = records.data?.pages.flatMap((p) => p.items) || [];
  const configurations = [
    ...new Map(
      candidates
        .filter((c) => c.model_enrichment)
        .map((c) => [
          c.model_enrichment!.model_revision.model_revision_id,
          c.model_enrichment!.model_revision,
        ]),
    ).values(),
  ];
  return (
    <section className="space-y-3 rounded-lg border p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="min-w-0">
          <h3 className="break-words text-sm font-medium">
            {group.subject_label ||
              w("来源未填写型号", "Source model unspecified")}
          </h3>
          <p className="mt-1 text-xs text-muted-foreground">
            {group.count} {w("台设备", "devices")}
          </p>
        </div>
        <Button
          variant="outline"
          size="sm"
          disabled={!allowed || records.isLoading}
          onClick={bind}
        >
          {w("复用配置到未绑定设备", "Reuse for unbound devices")}
        </Button>
      </div>
      <ErrorNotice error={records.error} />
      {records.isLoading ? (
        <p className="text-xs text-muted-foreground">
          {w("读取当前匹配…", "Loading current bindings…")}
        </p>
      ) : (
        <>
          <div className="flex flex-wrap gap-2">
            <Badge variant="outline">
              {w("全组已匹配", "Matched in group")} {group.model_matched ?? "—"}{" "}
              · {w("未匹配", "Unmatched")} {group.model_unmatched ?? "—"}
            </Badge>
            {configurations.map((revision) => (
              <Badge variant="secondary" key={revision.model_revision_id}>
                {revision.revision_label} ·{" "}
                {revision.specification.u_height == null
                  ? w("高度未知", "Height unknown")
                  : `${revision.specification.u_height}U`}
              </Badge>
            ))}
          </div>
          {!!group.model_unmatched && (
            <p className="text-xs text-muted-foreground">
              {w(
                "本组仍有设备未匹配配置：可执行精确匹配，或为未绑定设备选择已发布配置。",
                "Some devices in this group have no configuration. Run exact matching or choose a published configuration for unbound devices.",
              )}
            </p>
          )}
          <Button
            variant="ghost"
            size="sm"
            aria-expanded={open}
            onClick={() => setOpen(!open)}
          >
            {open
              ? w("收起配置与样例", "Hide configurations and samples")
              : w(
                  "查看配置与来源样例",
                  "Inspect configurations and source samples",
                )}
          </Button>
          {open && (
            <div className="space-y-4">
              <p className="text-xs text-muted-foreground">
                {w("当前来源样例", "Loaded source samples")} {candidates.length}
                /{group.count}
              </p>
              {candidates.map((candidate) => (
                <p className="break-words text-xs" key={candidate.candidate_id}>
                  {String(
                    (candidate.content.attributes as Record<string, unknown>)
                      .display_name ||
                      (candidate.content.attributes as Record<string, unknown>)
                        .serial_number ||
                      "—",
                  )}{" "}
                  ·{" "}
                  {candidate.model_enrichment?.model_revision.revision_label ||
                    (candidate.model_revision_id
                      ? w(
                          "已绑定（配置详情暂不可用）",
                          "Bound (configuration details unavailable)",
                        )
                      : w("未匹配", "Unmatched"))}
                  {candidate.committed_at
                    ? ` · ${w("已入库", "Committed")}`
                    : ""}
                </p>
              ))}
              {configurations.map((revision) => (
                <details key={revision.model_revision_id}>
                  <summary className="cursor-pointer text-sm">
                    {revision.revision_label} ·{" "}
                    {w("预期组件与端口", "Expected components and ports")}
                  </summary>
                  <div className="mt-3">
                    <TemplateDetails data={revision} />
                  </div>
                </details>
              ))}
              {records.hasNextPage && (
                <Button
                  variant="outline"
                  size="sm"
                  disabled={records.isFetchingNextPage}
                  onClick={() => void records.fetchNextPage()}
                >
                  {w("继续读取本组设备", "Load more devices in this group")}
                </Button>
              )}
            </div>
          )}
        </>
      )}
    </section>
  );
}
