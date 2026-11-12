import { useRef, useState } from "react";
import {
  useInfiniteQuery,
  useMutation,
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

type S = components["schemas"];
type Command = {
  importId: string;
  body: S["KickoffReconcileRequest"];
  key: string;
};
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
  const [progress, setProgress] = useState({ imports: 0, processed: 0 });
  const pending = useRef<
    { jobs: string[]; index: number; command?: Command } | undefined
  >(undefined);
  const allowed = !!scope.data?.permissions.includes("kickoff.review.approve");
  const groups = useInfiniteQuery({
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
  const match = useMutation({
    mutationFn: async () => {
      if (!pending.current) {
        const imports: S["KickoffImport"][] = job ? [job] : [];
        if (!job) {
          let cursor: string | undefined;
          do {
            const page = unwrap(
              await api.GET("/kickoff/imports", {
                params: {
                  query: { project_id: projectId, limit: 100, cursor },
                },
              }),
            );
            imports.push(...page.items);
            cursor = page.next_cursor || undefined;
          } while (cursor);
        }
        pending.current = {
          jobs: imports
            .filter((item) =>
              ["awaiting_review", "partially_committed"].includes(item.state),
            )
            .map((item) => item.import_id),
          index: 0,
        };
        setProgress({ imports: 0, processed: 0 });
      }
      const run = pending.current;
      while (run.index < run.jobs.length) {
        const importId = run.jobs[run.index];
        if (!run.command) {
          const current = unwrap(
            await api.GET("/kickoff/imports/{importId}", {
              params: { path: { importId } },
            }),
          );
          if (current.review_revision == null)
            throw new Error(
              w("请刷新导入任务后重试", "Refresh the import before retrying"),
            );
          run.command = {
            importId,
            body: { expected_review_revision: current.review_revision },
            key: crypto.randomUUID(),
          };
        }
        const command = run.command;
        const result = unwrap(
          await api.POST("/kickoff/imports/{importId}/reconcile", {
            params: {
              path: { importId },
              header: { ...csrfHeaders(), "Idempotency-Key": command.key },
            },
            body: command.body,
          }),
        );
        setProgress((p) => ({
          ...p,
          processed: p.processed + result.processed,
        }));
        // 重试保留完全相同的命令与幂等键，成功批次不重复执行。
        run.command = result.next_cursor
          ? {
              importId,
              body: {
                expected_review_revision: result.review_revision,
                cursor: result.next_cursor,
              },
              key: crypto.randomUUID(),
            }
          : undefined;
        if (!run.command) {
          run.index++;
          setProgress((p) => ({ ...p, imports: run.index }));
        }
      }
      pending.current = undefined;
    },
    onSettled: () => {
      void cache.invalidateQueries({ queryKey: ["kickoff"] });
    },
  });
  const rows = groups.data?.pages.flatMap((p) => p.items) || [];
  return (
    <Sheet
      open
      onOpenChange={(value) => {
        if (!value && !match.isPending) close();
      }}
    >
      <SheetContent
        className="w-full overflow-y-auto sm:max-w-3xl"
        showCloseButton={!match.isPending}
      >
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
              "精确匹配已发布型号并复用预期配置；未匹配型号仍保留来源，不阻止基础设备入库。已确认绑定和来源字段保持不变。",
              "Match published models exactly and reuse expected configurations. Unmatched models retain their source and do not block basic device adoption. Confirmed bindings and source fields are preserved.",
            )}
          </p>
          <div className="flex flex-wrap items-center gap-3">
            <Button
              disabled={!allowed || match.isPending || groups.isLoading}
              onClick={() => match.mutate()}
            >
              {match.isPending && <Loader2 className="animate-spin" />}
              {match.isPending
                ? w("正在匹配", "Matching")
                : match.isError
                  ? w("继续未完成的匹配", "Resume matching")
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
              "使用现有识别结果刷新型号、设备和端口关联，无需重新解析或调用 AI。匹配期间请保持此窗口打开。",
              "Refresh model, device and port associations from existing results, without parsing or AI. Keep this window open while matching.",
            )}
          </p>
          {(match.isPending || match.isSuccess || match.isError) && (
            <p role="status" className="text-sm">
              {match.isSuccess
                ? w("匹配完成", "Matching complete")
                : w("已处理", "Processed")}{" "}
              · {progress.processed} {w("条记录", "records")} ·{" "}
              {progress.imports} {w("个批次完成", "imports completed")}
            </p>
          )}
          <ErrorNotice error={groups.error || match.error} />
          {match.isError && (
            <Button
              variant="ghost"
              size="sm"
              onClick={() => {
                pending.current = undefined;
                match.reset();
              }}
            >
              {w(
                "结果已改变？从当前版本重新匹配",
                "Results changed? Restart from current revisions",
              )}
            </Button>
          )}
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
              allowed={allowed && !match.isPending}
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
        .map((c) => [c.model_revision_id, c.model_enrichment!.model_revision]),
    ).values(),
  ];
  const bound = candidates.filter((c) => c.model_revision_id).length;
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
              {w("已读取", "Loaded")} {candidates.length}/{group.count} ·{" "}
              {w("已关联", "Bound")} {bound}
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
          {candidates.some((c) => !c.model_revision_id) && (
            <p className="text-xs text-muted-foreground">
              {w(
                "部分已读取设备未匹配配置：可执行精确匹配，或为同组未绑定设备选择已发布配置。",
                "Some loaded devices have no configuration. Run exact matching or choose a published configuration for the unbound cohort.",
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
