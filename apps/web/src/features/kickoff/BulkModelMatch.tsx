import { Fragment, useRef, useState } from "react";
import {
  useInfiniteQuery,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { Layers3, Loader2, RefreshCw, WandSparkles } from "lucide-react";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import {
  Table,
  TableHeader,
  TableHead,
  TableBody,
  TableRow,
  TableCell,
} from "@keel/ui/components/table";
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
import { Link } from "@/routing";
import { useTaskLabels } from "./TaskRecord";
import { activeAdoption } from "./ReviewTasks";

type S = components["schemas"];
export function pendingFactoryServerConfiguration(
  group: S["KickoffReviewGroup"],
) {
  if (
    !["server", "management_server", "storage", "storage_appliance"].includes(
      group.asset_type ?? "",
    )
  )
    return 0;
  const manufacturer = group.manufacturer?.trim();
  if (manufacturer && !/^(h3c\b|新华三)/i.test(manufacturer)) return 0;
  const sourceModel = group.source_model_name?.trim() ?? "";
  if (
    !/(?:^|[^a-z0-9])r(?:4300[ -]*g6|4900[ -]*g(?:6|7(?:[ -]*ap)?))$/i.test(
      sourceModel,
    )
  )
    return 0;
  const baseOnly = (group.matched_models ?? []).reduce(
    (total, model) =>
      total + (/\bfactory-fixed-/i.test(model.label) ? model.count : 0),
    0,
  );
  return (
    Math.max(
      0,
      group.model_unmatched ?? group.count - (group.model_matched ?? 0),
    ) + baseOnly
  );
}

function useWords() {
  const { i18n } = useTranslation();
  return (zh: string, en: string) => (i18n.language.startsWith("zh") ? zh : en);
}
type RecognitionRetry = {
  reprocess?: () => void;
  reprocessing?: boolean;
};

export function BulkModelMatch({
  job,
  reprocess,
  reprocessing,
}: { job?: S["KickoffImport"] } & RecognitionRetry) {
  const w = useWords();
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button variant="outline" size="sm" onClick={() => setOpen(true)}>
        <Layers3 />
        {w("型号配置", "Model configurations")}
      </Button>
      {open && (
        <ModelMatchWindow
          job={job}
          close={() => setOpen(false)}
          reprocess={reprocess}
          reprocessing={reprocessing}
        />
      )}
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
    refetchInterval: (query) =>
      query.state.data?.pages.some((page) =>
        page.items.some((group) => group.operation_active),
      )
        ? 2000
        : false,
  });
}

function ModelMatchWindow({
  job,
  close,
  reprocess,
  reprocessing,
}: {
  job?: S["KickoffImport"];
  close: () => void;
} & RecognitionRetry) {
  const w = useWords(),
    scope = useEngineering(),
    cache = useQueryClient();
  const projectId = scope.data?.project_id || "";
  const groups = useModelGroups(projectId, job);
  const rows = groups.data?.pages.flatMap((p) => p.items) || [];
  const [binding, setBinding] = useState<S["KickoffReviewGroup"]>();
  const [feedback, setFeedback] = useState("");
  const [changedTask, setChangedTask] = useState<string>();
  const savedChange = rows.some(
    (row) =>
      row.model_task?.task_id === changedTask &&
      row.model_task?.state === "succeeded" &&
      row.model_task.model_matched > 0,
  );
  const keys = useRef(new Map<string, string>());
  const [submittingGroups, setSubmittingGroups] = useState(new Set<string>());
  const setSubmitting = (groupId: string, pending: boolean) => {
    setSubmittingGroups((previous) => {
      const next = new Set(previous);
      if (pending) next.add(groupId);
      else next.delete(groupId);
      return next;
    });
  };
  const allowed = !!scope.data?.permissions.includes("kickoff.review.approve");
  const { label: taskLabel } = useTaskLabels();
  const submitted = (task: S["KickoffReviewTask"]) => {
    setFeedback(
      task.total
        ? w(
            `已提交后台任务，处理 ${task.total} 台设备候选。`,
            `Background task submitted for ${task.total} device candidates.`,
          )
        : w(
            "本组没有尚未采用的设备候选。",
            "This group has no unadopted device candidates.",
          ),
    );
    setBinding((current) =>
      current?.group_id === task.model_group_id ? undefined : current,
    );
    void cache.invalidateQueries({
      queryKey: ["kickoff", "bulk-model-groups", projectId],
    });
    void cache.invalidateQueries({
      queryKey: ["kickoff-review-tasks", task.import_id],
    });
  };
  const match = useMutation({
    onMutate: (group: S["KickoffReviewGroup"]) =>
      setSubmitting(group.group_id, true),
    mutationFn: async (g: S["KickoffReviewGroup"]) => {
      let key = keys.current.get(g.group_id);
      if (!key) {
        key = crypto.randomUUID();
        keys.current.set(g.group_id, key);
      }
      const result = unwrap(
        await api.POST("/kickoff/imports/{importId}/review-tasks", {
          params: {
            path: { importId: g.import_id },
            header: { ...csrfHeaders(), "Idempotency-Key": key },
          },
          body: {
            action: "match_models",
            filters: { issue_group_id: g.group_id },
          },
        }),
      );
      keys.current.delete(g.group_id);
      return result;
    },
    onSuccess: (task, group) => {
      submitted(task);
      if (task.total) {
        const name =
          group.source_model_name || w("未填写型号", "Model unspecified");
        setFeedback(
          w(
            `${name}：已提交自动匹配，后台处理 ${task.total} 台设备候选。进度在本组显示，详情见任务记录。`,
            `${name}: automatic matching submitted for ${task.total} device candidates. Progress appears in this row; details are in task history.`,
          ),
        );
      }
    },
    onSettled: (_data, _error, group) => {
      setSubmitting(group.group_id, false);
      void cache.invalidateQueries({
        queryKey: ["kickoff", "bulk-model-groups", projectId],
      });
    },
  });
  const typeNames: Record<string, string> = {
    server: w("服务器", "Server"),
    switch: w("交换机", "Switch"),
    rack: w("机柜", "Rack"),
    rack_scale_system: w("整柜系统", "Rack-scale system"),
    storage: w("存储", "Storage"),
    pdu: "PDU",
    ups: "UPS",
  };
  const typeName = (type?: string) => typeNames[type || ""] || type || "";
  return (
    <Sheet
      open
      onOpenChange={(v) => {
        if (!v) close();
      }}
    >
      <SheetContent className="w-full overflow-x-hidden overflow-y-auto sm:max-w-3xl">
        <SheetHeader>
          <div className="flex items-center justify-between gap-3 pr-6">
            <SheetTitle>{w("型号匹配", "Model matching")}</SheetTitle>
            <Button
              variant="ghost"
              size="sm"
              disabled={groups.isFetching}
              onClick={() => void groups.refetch()}
            >
              <RefreshCw
                className={
                  groups.isFetching ? "size-3.5 animate-spin" : "size-3.5"
                }
              />
              {w("刷新状态", "Refresh status")}
            </Button>
          </div>
          <SheetDescription>
            {job
              ? job.display_name
              : w(
                  "当前项目的识别型号组",
                  "Recognized model groups in this project",
                )}
          </SheetDescription>
        </SheetHeader>
        {reprocess && savedChange && (
          <section
            className="mx-4 flex flex-wrap items-center justify-between gap-3 rounded-lg border bg-muted/30 p-3"
            aria-label={w("型号已保存", "Model saved")}
          >
            <div>
              <p className="text-sm font-medium">
                {w(
                  "型号已保存。要按新型号重新识别吗？",
                  "Model saved. Reprocess using the new configuration?",
                )}
              </p>
              <p className="mt-1 text-xs text-muted-foreground">
                {w(
                  "重新识别会创建新批次，并继承已保存的选型。",
                  "Reprocessing creates a new batch with the saved configuration.",
                )}
              </p>
            </div>
            <div className="flex flex-wrap gap-2">
              <Button
                size="sm"
                variant="ghost"
                disabled={reprocessing}
                onClick={() => setChangedTask(undefined)}
              >
                {w("暂不重新识别", "Keep current recognition")}
              </Button>
              <Button size="sm" disabled={reprocessing} onClick={reprocess}>
                {reprocessing
                  ? w("正在启动…", "Starting…")
                  : w("按新型号重新识别", "Reprocess with new model")}
              </Button>
            </div>
          </section>
        )}
        <div className="space-y-4 px-4 pb-6">
          {feedback && (
            <p
              role="status"
              className="rounded-lg bg-primary/5 px-3 py-2 text-sm text-primary"
            >
              {feedback}
            </p>
          )}
          <ErrorNotice error={groups.error || match.error} />
          <div className="overflow-hidden rounded-lg border">
            <Table className="table-fixed">
              <colgroup>
                <col className="w-[30%]" />
                <col className="w-[43%]" />
                <col className="w-[27%]" />
              </colgroup>
              <TableHeader>
                <TableRow>
                  <TableHead className="whitespace-normal">
                    {w("来源型号", "Source model")}
                  </TableHead>
                  <TableHead className="whitespace-normal">
                    {w("已匹配配置", "Matched configurations")}
                  </TableHead>
                  <TableHead className="text-right">
                    {w("操作", "Actions")}
                  </TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {groups.isLoading ? (
                  <TableRow>
                    <TableCell
                      colSpan={3}
                      className="py-10 text-center text-muted-foreground"
                    >
                      <Loader2 className="mx-auto size-4 animate-spin" />
                    </TableCell>
                  </TableRow>
                ) : !rows.length ? (
                  <TableRow>
                    <TableCell
                      colSpan={3}
                      className="py-10 text-center text-muted-foreground"
                    >
                      {w(
                        "本范围没有识别到设备型号组。",
                        "No device model groups in this scope.",
                      )}
                    </TableCell>
                  </TableRow>
                ) : (
                  rows.map((g) => {
                    const active = !!g.operation_active;
                    const task = g.model_task || undefined;
                    const busy =
                      !!active ||
                      submittingGroups.has(g.group_id) ||
                      g.editable_count === 0 ||
                      (!!job &&
                        !["awaiting_review", "partially_committed"].includes(
                          job.state,
                        ));
                    const complete = g.model_matched === g.count;
                    const needsConfiguration =
                      pendingFactoryServerConfiguration(g);
                    return (
                      <Fragment key={g.group_id}>
                        <TableRow>
                          <TableCell className="py-4 align-top whitespace-normal">
                            <p className="break-words font-medium">
                              {g.source_model_name ||
                                w("未填写型号", "Model unspecified")}
                            </p>
                            <p className="mt-1 text-xs text-muted-foreground">
                              {[typeName(g.asset_type), g.manufacturer]
                                .filter(Boolean)
                                .join(" · ")}
                            </p>
                            <p className="mt-1 text-xs text-muted-foreground tabular-nums">
                              {w(
                                `${g.count.toLocaleString()} 个对象`,
                                `${g.count.toLocaleString()} objects`,
                              )}
                            </p>
                          </TableCell>
                          <TableCell className="py-4 align-top whitespace-normal">
                            <Badge variant={complete ? "secondary" : "outline"}>
                              {complete
                                ? w("已匹配", "Matched")
                                : g.model_matched
                                  ? w("部分匹配", "Partially matched")
                                  : w("未匹配", "Not matched")}
                            </Badge>
                            <p className="mt-1 text-xs tabular-nums text-muted-foreground">
                              {w("已关联", "Linked")} {g.model_matched ?? "—"}/
                              {g.count}
                            </p>
                            {needsConfiguration > 0 && (
                              <p className="mt-2 text-xs leading-5 text-warning">
                                {w(
                                  `${needsConfiguration.toLocaleString()} 台需录入实际配置，包括处理器、内存、存储、控制器、扩展槽、接口和电源。`,
                                  `Enter the actual CPU, memory, storage, controller, slots, interfaces and power for ${needsConfiguration.toLocaleString()} systems.`,
                                )}
                              </p>
                            )}
                            {!!g.matched_models?.length && (
                              <ul className="mt-2 space-y-1 text-xs">
                                {g.matched_models.map((configuration) => {
                                  const [model, ...details] =
                                    configuration.label.split(" · ");
                                  return (
                                    <li
                                      key={configuration.model_revision_id}
                                      className="break-words"
                                    >
                                      <p className="font-medium">
                                        {model ||
                                          w(
                                            "已发布配置",
                                            "Published configuration",
                                          )}
                                        {configuration.count !== g.count && (
                                          <span className="ml-1 font-normal text-muted-foreground">
                                            ·{" "}
                                            {configuration.count.toLocaleString()}
                                          </span>
                                        )}
                                      </p>
                                      {details.length > 0 && (
                                        <p className="mt-0.5 text-muted-foreground">
                                          {details.join(" · ")}
                                        </p>
                                      )}
                                    </li>
                                  );
                                })}
                              </ul>
                            )}
                            {task &&
                              ["preparing", "running", "failed"].includes(
                                task.state,
                              ) && (
                                <Link
                                  to={`/kickoff/tasks?type=model_matching&import=${g.import_id}`}
                                  className="mt-1 inline-flex items-center gap-1 text-xs text-primary"
                                >
                                  {activeAdoption(task.state) && (
                                    <Loader2 className="size-3 animate-spin" />
                                  )}
                                  {taskLabel(task.state)} {task.prepared}/
                                  {task.total}
                                </Link>
                              )}
                          </TableCell>
                          <TableCell className="py-4 align-top">
                            <div className="flex flex-col items-end gap-1 [&>button]:h-auto [&>button]:max-w-full [&>button]:whitespace-normal [&>button]:py-1.5">
                              <Button
                                size="sm"
                                variant="outline"
                                disabled={!allowed || busy}
                                onClick={() => {
                                  setFeedback("");
                                  setBinding(
                                    binding?.group_id === g.group_id
                                      ? undefined
                                      : g,
                                  );
                                }}
                              >
                                {g.model_matched
                                  ? w("更换型号", "Change model")
                                  : w("选择型号", "Choose model")}
                              </Button>
                              <Button
                                size="sm"
                                variant="ghost"
                                disabled={!allowed || busy}
                                onClick={() => match.mutate(g)}
                              >
                                {submittingGroups.has(g.group_id) ? (
                                  <Loader2 className="size-3.5 animate-spin" />
                                ) : (
                                  <WandSparkles className="size-3.5" />
                                )}
                                {submittingGroups.has(g.group_id)
                                  ? w("正在提交", "Submitting")
                                  : w("自动匹配", "Auto-match")}
                              </Button>
                            </div>
                          </TableCell>
                        </TableRow>
                        {binding?.group_id === g.group_id && (
                          <TableRow>
                            <TableCell
                              colSpan={3}
                              className="bg-muted/15 p-4 whitespace-normal"
                            >
                              <ModelGroupBinding
                                group={g}
                                close={() => setBinding(undefined)}
                                submitted={(task) => {
                                  if (task.total) setChangedTask(task.task_id);
                                  submitted(task);
                                }}
                                locked={
                                  !!g.operation_active ||
                                  submittingGroups.has(g.group_id)
                                }
                                onSubmitting={(pending) =>
                                  setSubmitting(g.group_id, pending)
                                }
                              />
                            </TableCell>
                          </TableRow>
                        )}
                      </Fragment>
                    );
                  })
                )}
              </TableBody>
            </Table>
          </div>
          {groups.hasNextPage && (
            <Button
              variant="outline"
              disabled={groups.isFetchingNextPage}
              onClick={() => void groups.fetchNextPage()}
            >
              {w("加载更多型号组", "Load more model groups")}
            </Button>
          )}
          <Button variant="link" size="sm" asChild>
            <Link
              to={`/kickoff/tasks?type=model_matching${job ? `&import=${job.import_id}` : ""}`}
            >
              {w("查看任务记录", "Task history")}
            </Link>
          </Button>
        </div>
      </SheetContent>
    </Sheet>
  );
}
