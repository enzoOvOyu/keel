import { ModelConfigurationPicker } from "./ModelConfigurationPicker";
import { useEffect, useRef, useState } from "react";
import { Link } from "react-router-dom";
import { useTranslation } from "react-i18next";
import {
  useMutation,
  useInfiniteQuery,
  useQueryClient,
} from "@tanstack/react-query";
import {
  useReactTable,
  getCoreRowModel,
  flexRender,
  type ColumnDef,
  type RowSelectionState,
} from "@tanstack/react-table";
import { ArrowRight, Check, Loader2, Search } from "lucide-react";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Badge } from "@keel/ui/components/badge";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Input } from "@keel/ui/components/input";
import { Label } from "@keel/ui/components/label";
import {
  Table,
  TableHeader,
  TableHead,
  TableBody,
  TableRow,
  TableCell,
} from "@keel/ui/components/table";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from "@keel/ui/components/dialog";
import {
  Select,
  SelectTrigger,
  SelectValue,
  SelectContent,
  SelectItem,
} from "@keel/ui/components/select";
import { ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";

type Candidate = components["schemas"]["KickoffCandidate"];
type Selection = components["schemas"]["KickoffCandidateSelection"];
const selectable = (c: Selection) =>
  !c.committed &&
  !["accepted", "rejected", "superseded"].includes(c.review_state);
const selectionItem = (c: Candidate): Selection => ({
  candidate_id: c.candidate_id,
  revision: c.revision,
  review_state: c.review_state,
  review_lane: c.review_lane || "attention",
  change_kind: c.change_kind,
  display_name: display(c),
  entity_type: c.content.entity_type,
  asset_type: String(c.content.attributes.asset_type || ""),
  model_name: String(c.content.attributes.model_name || ""),
  issue_type: c.rule_results[0]?.rule_id || "",
  committed: !!c.committed_at,
});
type Import = components["schemas"]["KickoffImport"];
const headers = (key: string) => ({ ...csrfHeaders(), "Idempotency-Key": key });
function useWords() {
  const { i18n } = useTranslation();
  return (zh: string, en: string) => (i18n.language.startsWith("zh") ? zh : en);
}
const display = (c: Candidate) =>
  String(
    c.content.attributes.display_name ||
      c.content.attributes.serial_number ||
      (c.content.attributes.endpoint_a && c.content.attributes.endpoint_b
        ? `${c.content.attributes.endpoint_a} ↔ ${c.content.attributes.endpoint_b}`
        : (
            c.content.attributes.engineering as
              Record<string, unknown> | undefined
          )?.["material.model"]) ||
      "—",
  );
function value(v: unknown) {
  return v == null
    ? "—"
    : typeof v === "object"
      ? JSON.stringify(v)
      : String(v);
}
export function ReviewRows({
  items,
  open,
  job,
  queryKey,
  filters,
  dependencies,
}: {
  items: Candidate[];
  dependencies: () => void;
  filters: {
    review_lane?: components["schemas"]["KickoffReviewLane"];
    review_state?: components["schemas"]["KickoffReviewState"];
    issue_group_id?: string;
  };
  open: (c: Candidate) => void;
  job: Import;
  queryKey: unknown[];
}) {
  const w = useWords();
  const cache = useQueryClient();
  const engineering = useEngineering();
  const can =
    !!engineering.data?.permissions.includes("kickoff.review.approve") &&
    ["awaiting_review", "partially_committed", "cancelled", "failed"].includes(
      job.state,
    );
  const [allItems, setAllItems] = useState<Selection[]>();
  const [actionItems, setActionItems] = useState<Selection[]>([]);
  const selectionRequest = useRef<AbortController | null>(null);
  const [selectionProgress, setSelectionProgress] = useState(0);
  useEffect(() => () => selectionRequest.current?.abort(), []);
  const [processed, setProcessed] = useState(0);
  const [selection, setSelection] = useState<RowSelectionState>({});
  const [action, setAction] = useState<"accept" | "reject" | "model">();
  const [reason, setReason] = useState("");
  const [batchModel, setBatchModel] = useState("");
  const [key, setKey] = useState("");
  const stateName = (c: Candidate) =>
    c.committed_at
      ? w("已入库", "Committed")
      : c.review_lane === "dependency"
        ? w("等待关联", "Awaiting association")
        : c.review_lane === "reference"
          ? w("来源资料", "Source reference")
          : {
              suggested: w("待确认", "Ready for review"),
              needs_input: w("待处理", "Needs input"),
              accepted: w("已确认", "Approved"),
              rejected: w("已忽略", "Rejected"),
              blocked: w("已阻断", "Blocked"),
              unresolved: w("待识别", "Unresolved"),
              superseded: w("已替代", "Superseded"),
            }[c.review_state] || c.review_state;
  const kindName = (c: Pick<Candidate, "change_kind">) =>
    ({
      create: w("创建规划资产", "Create planned asset"),
      bind: w("关联已有资产", "Bind existing asset"),
      conflict: w("身份冲突", "Identity conflict"),
      update: w("变更已有值", "Change existing value"),
      unresolved: w("尚未形成入库变更", "No commit change yet"),
      relationship_add: w("新增关系", "Add relationship"),
      no_change: w("无变化", "No change"),
      duplicate: w("重复候选", "Duplicate"),
      enrich: w("补齐事实", "Enrich facts"),
      relationship_remove: w("结束关系", "End relationship"),
    })[c.change_kind] || c.change_kind;
  const columns: ColumnDef<Candidate>[] = [
    {
      id: "selection",
      header: ({ table }) => (
        <Checkbox
          aria-label={w("选择已加载记录", "Select loaded records")}
          checked={
            table.getIsAllPageRowsSelected() ||
            (table.getIsSomePageRowsSelected() ? "indeterminate" : false)
          }
          disabled={!can || selectAll.isPending}
          onCheckedChange={(v) => table.toggleAllPageRowsSelected(!!v)}
        />
      ),
      cell: ({ row }) => (
        <Checkbox
          aria-label={w("选择 ", "Select ") + display(row.original)}
          checked={row.getIsSelected()}
          disabled={!row.getCanSelect() || selectAll.isPending}
          onCheckedChange={(v) => row.toggleSelected(!!v)}
        />
      ),
    },
    {
      id: "record",
      header: w("工程对象", "Engineering object"),
      cell: ({ row }) => (
        <button
          className="text-left hover:text-primary focus-visible:outline-ring"
          onClick={() => open(row.original)}
        >
          <span className="font-medium">{display(row.original)}</span>
          <span className="mt-1 block text-xs text-muted-foreground">
            {String(
              row.original.content.attributes.asset_type ||
                row.original.content.entity_type,
            )}
          </span>
        </button>
      ),
    },
    {
      id: "change",
      header: w("拟执行变更", "Proposed change"),
      cell: ({ row }) => (
        <div>
          <span>{kindName(row.original)}</span>
          {row.original.rule_results[0] &&
            !["dependency", "reference"].includes(
              row.original.review_lane || "",
            ) && (
              <p className="mt-1 max-w-sm text-xs text-muted-foreground">
                {row.original.rule_results[0].message}
              </p>
            )}
        </div>
      ),
    },
    {
      id: "state",
      header: w("审核状态", "Review"),
      cell: ({ row }) => (
        <Badge
          variant="outline"
          className={
            row.original.review_lane === "attention"
              ? "border-warning/30 text-warning"
              : "font-normal"
          }
        >
          {stateName(row.original)}
        </Badge>
      ),
    },
    {
      id: "risk",
      header: w("风险", "Risk"),
      cell: ({ row }) => (
        <span
          className={
            row.original.risk === "high"
              ? "text-warning"
              : "text-muted-foreground"
          }
        >
          {row.original.review_lane === "dependency"
            ? w("关联后校验", "Validate after binding")
            : row.original.review_lane === "reference"
              ? w("保留为参考", "Retained reference")
              : row.original.risk === "high"
                ? w("入库前批量审阅", "Batch review before commit")
                : w("规划变更", "Planning change")}
        </span>
      ),
    },
    {
      id: "actions",
      header: () => null,
      cell: ({ row }) =>
        row.original.result_ci_id ? (
          <Button size="sm" variant="ghost" asChild>
            <Link
              to={
                row.original.content.entity_type === "physical_connection"
                  ? "/cmdb/relationships?view=connections"
                  : `/cmdb/assets/${row.original.result_ci_id}`
              }
            >
              {w("查看资产", "View asset")}
              <ArrowRight className="size-3.5" />
            </Link>
          </Button>
        ) : (
          <Button variant="ghost" size="sm" onClick={() => open(row.original)}>
            <Search className="size-3.5" />
            {w("证据与差异", "Evidence & diff")}
          </Button>
        ),
    },
  ];
  const table = useReactTable({
    data: items,
    columns,
    getCoreRowModel: getCoreRowModel(),
    getRowId: (r) => r.candidate_id,
    state: { rowSelection: selection },
    onRowSelectionChange: setSelection,
    enableRowSelection: (r) => can && selectable(selectionItem(r.original)),
  });
  const selected = allItems
    ? allItems.filter((c) => selection[c.candidate_id])
    : table.getSelectedRowModel().rows.map((r) => selectionItem(r.original));
  const selectAll = useMutation({
    mutationFn: async () => {
      const controller = new AbortController();
      selectionRequest.current = controller;
      setSelectionProgress(0);
      const result: Selection[] = [];
      let cursor: string | undefined;
      try {
        do {
          const page = unwrap(
            await api.GET("/kickoff/imports/{importId}/candidate-selection", {
              signal: controller.signal,
              params: {
                path: { importId: job.import_id },
                query: { ...filters, limit: 1000, cursor },
              },
            }),
          );
          result.push(...page.items);
          setSelectionProgress(result.length);
          cursor = page.next_cursor || undefined;
        } while (cursor);
        return result.filter(selectable);
      } catch (error) {
        if (controller.signal.aborted) return null;
        throw error;
      }
    },
    onSuccess: (result) => {
      if (!result) return;
      setAllItems(result);
      setSelection(
        Object.fromEntries(result.map((c) => [c.candidate_id, true])),
      );
    },
  });
  const modelType = String(
    (action ? actionItems : selected)[0]?.asset_type || "",
  );
  const canSelectModel =
    !!modelType &&
    selected.every(
      (c) => c.entity_type === "device" && c.asset_type === modelType,
    );
  const actionable =
    action === "accept"
      ? actionItems.filter((c) => c.review_state === "suggested")
      : actionItems;
  const begin = (next: "accept" | "reject" | "model") => {
    setActionItems(selected);
    setProcessed(0);
    setAction(next);
    setBatchModel("");
    setReason(
      next === "accept"
        ? w(
            "依据来源证据及工程校验，确认所选就绪候选",
            "Approve ready candidates based on source evidence and engineering validation",
          )
        : "",
    );
    setKey(crypto.randomUUID());
    mutation.reset();
  };
  const mutation = useMutation({
    mutationFn: async () => {
      for (let offset = processed; offset < actionable.length; offset += 200) {
        const body = {
          import_id: job.import_id,
          items: actionable.slice(offset, offset + 200).map((c) => ({
            candidate_id: c.candidate_id,
            expected_revision: c.revision,
          })),
          reason,
        };
        const options = {
          params: { header: headers(`${key}:${offset}`) },
          body,
        };
        if (action === "model")
          unwrap(
            await api.POST("/kickoff/reviews/bulk-resolve-model", {
              ...options,
              body: { ...body, model_revision_id: batchModel },
            }),
          );
        else if (action === "accept")
          unwrap(await api.POST("/kickoff/reviews/bulk-confirm", options));
        else unwrap(await api.POST("/kickoff/reviews/bulk-reject", options));
        setProcessed(offset + body.items.length);
      }
    },
    onSuccess: () => {
      setAction(undefined);
      const completed = new Set(actionable.map((c) => c.candidate_id));
      setSelection((old) =>
        Object.fromEntries(
          Object.entries(old).filter(([id]) => !completed.has(id)),
        ),
      );
      setProcessed(0);
      void cache.invalidateQueries({ queryKey });
    },
  });
  const leaveAction = () => {
    if (processed > 0) {
      const completed = new Set(
        actionable.slice(0, processed).map((c) => c.candidate_id),
      );
      setSelection((old) =>
        Object.fromEntries(
          Object.entries(old).filter(([id]) => !completed.has(id)),
        ),
      );
      setProcessed(0);
      void cache.invalidateQueries({ queryKey });
    }
    setAction(undefined);
  };
  return (
    <>
      <div className="flex flex-wrap items-center gap-2 border-b px-4 py-3">
        <span className="mr-auto text-xs text-muted-foreground">
          {w("已加载", "Loaded")} {items.length}
          {allItems
            ? ` · ${w("筛选范围可选", "Selectable in filter")} ${allItems.length}`
            : ""}
        </span>
        <Button
          variant="outline"
          size="sm"
          disabled={!can || selectAll.isPending}
          onClick={() => {
            setAllItems(undefined);
            table.toggleAllRowsSelected(true);
          }}
        >
          {w("全选已加载", "Select loaded")}
        </Button>
        <Button
          variant="outline"
          size="sm"
          disabled={!can || selectAll.isPending}
          onClick={() => selectAll.mutate()}
        >
          {selectAll.isPending ? <Loader2 className="animate-spin" /> : null}
          {selectAll.isPending
            ? `${w("已读取", "Read")} ${selectionProgress}`
            : w("全选当前筛选结果", "Select all matching results")}
        </Button>
        <Button
          variant="ghost"
          size="sm"
          disabled={!selected.length && !selectAll.isPending}
          onClick={() => {
            selectionRequest.current?.abort();
            setSelection({});
            setAllItems(undefined);
          }}
        >
          {selectAll.isPending
            ? w("取消读取", "Cancel loading")
            : w("取消选择", "Clear selection")}
        </Button>
      </div>
      <ErrorNotice error={selectAll.error} />
      {selected.length > 0 && (
        <div className="flex flex-wrap items-center gap-3 border-b bg-muted/30 px-4 py-3">
          <span className="mr-auto text-sm">
            {w("已选择 ", "Selected ")}
            {selected.length}
            {w(" 条", " records")}
          </span>
          {canSelectModel && (
            <Button
              size="sm"
              variant="outline"
              disabled={selectAll.isPending}
              onClick={() => begin("model")}
            >
              {w("统一型号配置", "Set shared configuration")}
            </Button>
          )}
          <Button
            size="sm"
            variant="outline"
            disabled={selectAll.isPending}
            onClick={() => begin("reject")}
          >
            {w("忽略本次候选", "Reject candidates")}
          </Button>
          <Button
            size="sm"
            disabled={selectAll.isPending}
            onClick={() => begin("accept")}
          >
            <Check className="size-4" />
            {w("预览并确认", "Preview & approve")}
          </Button>
        </div>
      )}
      <Table>
        <TableHeader>
          {table.getHeaderGroups().map((g) => (
            <TableRow key={g.id}>
              {g.headers.map((h) => (
                <TableHead key={h.id}>
                  {flexRender(h.column.columnDef.header, h.getContext())}
                </TableHead>
              ))}
            </TableRow>
          ))}
        </TableHeader>
        <TableBody>
          {table.getRowModel().rows.map((r) => (
            <TableRow
              key={r.id}
              data-state={r.getIsSelected() ? "selected" : undefined}
            >
              {r.getVisibleCells().map((c) => (
                <TableCell key={c.id}>
                  {flexRender(c.column.columnDef.cell, c.getContext())}
                </TableCell>
              ))}
            </TableRow>
          ))}
        </TableBody>
      </Table>
      <Dialog
        open={!!action}
        onOpenChange={(v) => {
          if (!v && !mutation.isPending) leaveAction();
        }}
      >
        <DialogContent className="max-h-[90vh] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>
              {action === "model"
                ? w("统一型号配置", "Set shared model configuration")
                : action === "accept"
                  ? w("确认工程变更", "Approve engineering changes")
                  : w("忽略本次候选", "Reject these candidates")}
            </DialogTitle>
            <DialogDescription>
              {action === "model"
                ? w(
                    "对所选同类设备应用一个已发布配置，再分别核查影响；不会自动批准入库。",
                    "Apply one published configuration to the selected compatible devices, then review the impact. This does not approve commit.",
                  )
                : action === "accept"
                  ? w(
                      "确认只保存审核决定。正式入库将再次核查权限和 CMDB 版本。",
                      "Approval records your decision. Commit rechecks permissions and CMDB versions.",
                    )
                  : w(
                      "保留原始证据与审核记录，不移除工程阻断问题。",
                      "Source evidence and review history remain; engineering blockers are not removed.",
                    )}
            </DialogDescription>
          </DialogHeader>
          {action === "accept" && (
            <div className="space-y-3 rounded-lg border p-3 text-sm">
              <p>
                {w("已选", "Selected")} {actionItems.length} ·{" "}
                {w("可确认", "Ready to approve")} {actionable.length} ·{" "}
                {w("暂未就绪", "Not ready")}{" "}
                {actionItems.length - actionable.length}
              </p>
              {actionItems.length > actionable.length && (
                <>
                  <p className="text-muted-foreground">
                    {w(
                      "待关联记录已保留，但尚不能成为工程事实。设备需匹配已发布型号，端接需关联正式设备与端口；来源冲突需先处理。本次只确认就绪记录，不忽略或驳回其余记录。",
                      "Pending associations remain retained. Devices require published models, connections require canonical endpoints, and source conflicts require resolution. Only ready records will be approved; the others stay unchanged.",
                    )}
                  </p>
                  <Button
                    variant="outline"
                    onClick={() => {
                      leaveAction();
                      dependencies();
                    }}
                  >
                    {w(
                      "处理型号与关联依赖",
                      "Resolve model and association dependencies",
                    )}
                  </Button>
                </>
              )}
            </div>
          )}
          <div className="max-h-48 space-y-2 overflow-y-auto rounded-lg border p-3">
            {(actionable.length ? actionable : actionItems)
              .slice(0, 30)
              .map((c) => (
                <div
                  key={c.candidate_id}
                  className="flex justify-between gap-3 text-sm"
                >
                  <span>{c.display_name}</span>
                  <span className="text-muted-foreground">{kindName(c)}</span>
                </div>
              ))}
          </div>
          <p className="text-xs text-muted-foreground">
            {w(
              "展示最多30条样例，本次操作数量：",
              "Showing up to 30 examples. Action count: ",
            )}
            {actionable.length}
          </p>
          {processed > 0 && (
            <p role="status" className="text-xs text-muted-foreground">
              {w("已处理", "Processed")} {processed}/{actionable.length}
            </p>
          )}
          {action === "model" && (
            <fieldset disabled={mutation.isPending || processed > 0}>
              <ModelConfigurationPicker
                modelType={modelType}
                value={batchModel}
                onChange={(v) => {
                  setBatchModel(v);
                  setKey(crypto.randomUUID());
                }}
              />
            </fieldset>
          )}
          <Label htmlFor="review-reason">
            {w("审核说明", "Review reason")}
          </Label>
          <Input
            id="review-reason"
            disabled={mutation.isPending || processed > 0}
            value={reason}
            onChange={(e) => {
              setReason(e.target.value);
              setKey(crypto.randomUUID());
            }}
            placeholder={w("说明核查依据", "Describe the evidence reviewed")}
          />
          <ErrorNotice error={mutation.error} />
          <DialogFooter>
            <Button
              variant="outline"
              disabled={mutation.isPending}
              onClick={leaveAction}
            >
              {w("返回", "Back")}
            </Button>
            <Button
              disabled={
                !reason.trim() ||
                actionable.length === 0 ||
                mutation.isPending ||
                (action === "model" && !batchModel)
              }
              onClick={() => mutation.mutate()}
            >
              {mutation.isPending && (
                <Loader2 className="size-4 animate-spin" />
              )}
              {w("确认决定", "Confirm decision")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}

export function CommitPanel({
  job,
  queryKey,
}: {
  job: Import;
  queryKey: unknown[];
}) {
  const w = useWords();
  const cache = useQueryClient();
  const engineering = useEngineering();
  const [preview, setPreview] = useState(false);
  const [key, setKey] = useState("");
  const chunks = useInfiniteQuery({
    queryKey: [...queryKey, job.import_id, "commit-chunks", job.revision],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam }) =>
      unwrap(
        await api.GET("/kickoff/imports/{importId}/chunks", {
          params: {
            path: { importId: job.import_id },
            query: { limit: 1000, cursor: pageParam },
          },
        }),
      ),
    getNextPageParam: (p) => p.next_cursor || undefined,
  });
  const items = chunks.data?.pages.flatMap((p) => p.items) || [];
  const ready = items.filter((c) => c.ready_for_commit).slice(0, 200);
  const failed = items.filter((c) => c.commit_state === "failed");
  const mutation = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST("/kickoff/imports/{importId}/commit", {
          params: { path: { importId: job.import_id }, header: headers(key) },
          body: {
            expected_revision: job.revision,
            review_revision: job.review_revision!,
            base_cmdb_revision_id: job.versions.base_cmdb_revision_id,
            chunk_ids: ready.map((c) => c.chunk_id),
          },
        }),
      ),
    onSuccess: () => {
      setPreview(false);
      void cache.invalidateQueries({ queryKey });
    },
  });
  return (
    <div className="space-y-3 rounded-xl border bg-surface px-5 py-4">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div>
          <h3 className="text-sm font-semibold">
            {w("工程事实入库", "Commit engineering facts")}
          </h3>
          <p className="mt-1 text-xs text-muted-foreground">
            {job.counts.committed}
            {w(" 条已入库 · ", " committed · ")}
            {ready.length}
            {w(" 组可提交", " dependency groups ready")}
            {failed.length > 0 &&
              ` · ${failed.length} ${w("组失败，已回滚", "groups failed and rolled back")}`}
          </p>
        </div>
        <Button
          size="sm"
          disabled={
            !engineering.data?.permissions.includes("kickoff.review.approve") ||
            !ready.length ||
            !job.review_revision ||
            ![
              "awaiting_review",
              "partially_committed",
              "cancelled",
              "failed",
            ].includes(job.state)
          }
          onClick={() => {
            setKey(crypto.randomUUID());
            setPreview(true);
          }}
        >
          {w("预览入库", "Preview commit")}
          <ArrowRight className="size-4" />
        </Button>
      </div>
      {failed.map((c) => (
        <div
          key={c.chunk_id}
          className="rounded-md border border-destructive/20 bg-destructive/5 px-3 py-2 text-sm"
        >
          {c.commit_failure?.message}
          <span className="ml-2 text-xs text-muted-foreground">
            {w(
              "成功组保留，仅重试失败组。",
              "Successful groups are retained; retry failed groups only.",
            )}
          </span>
        </div>
      ))}
      {chunks.hasNextPage && (
        <Button
          variant="ghost"
          size="sm"
          disabled={chunks.isFetchingNextPage}
          onClick={() => void chunks.fetchNextPage()}
        >
          {w("加载更多提交组", "Load more dependency groups")}
        </Button>
      )}
      <ErrorNotice error={chunks.error} />
      <Dialog
        open={preview}
        onOpenChange={(v) => {
          if (!mutation.isPending) setPreview(v);
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {w("提交已审核的工程事实", "Commit approved engineering facts")}
            </DialogTitle>
            <DialogDescription>
              {w(
                "创建规划资产并明确关联当前项目；型号结构来自已发布版本。每组内事实、证据、事件和回执一同成功或回滚。",
                "Create planned assets and explicitly associate them with this project. Expected structures use published models. Facts, evidence, events and receipts commit atomically per group.",
              )}
            </DialogDescription>
          </DialogHeader>
          <div className="rounded-lg bg-muted/40 p-4 text-sm">
            {ready.length}
            {w(
              " 个已审核依赖组。不会发布 Release，也不会提升为 verified。",
              " approved dependency groups. This does not publish a Release or promote facts to verified.",
            )}
          </div>
          <ErrorNotice error={mutation.error} />
          <DialogFooter>
            <Button
              variant="outline"
              disabled={mutation.isPending}
              onClick={() => setPreview(false)}
            >
              {w("返回审核", "Back to review")}
            </Button>
            <Button
              disabled={mutation.isPending}
              onClick={() => mutation.mutate()}
            >
              {mutation.isPending && (
                <Loader2 className="size-4 animate-spin" />
              )}
              {w("提交入库", "Commit facts")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}

export function CandidateReview({
  candidate,
  onChange,
  queryKey,
}: {
  candidate: Candidate;
  onChange: (c: Candidate) => void;
  queryKey: unknown[];
}) {
  const w = useWords();
  const cache = useQueryClient();
  const engineering = useEngineering();
  const [target, setTarget] = useState(candidate.target_ci_id || "none");
  const [model, setModel] = useState(candidate.model_revision_id || "none");
  const [reason, setReason] = useState("");
  const [key, setKey] = useState(crypto.randomUUID());
  const [name, setName] = useState(
    String(candidate.content.attributes.display_name || ""),
  );
  const [kind, setKind] = useState(
    String(candidate.content.attributes.asset_type || "none"),
  );
  const fields: Record<string, string> =
    candidate.content.entity_type === "rack_placement"
      ? {
          display_name: w("设备名称", "Device name"),
          rack_name: w("机柜名称", "Rack name"),
          u_start: w("起始 U 位", "U start"),
          u_height: w("高度（U）", "Height (U)"),
          relationship_action: w(
            "关系操作：add / replace / remove",
            "Action: add / replace / remove",
          ),
          mounting_face: w(
            "安装面：front / rear / both",
            "Mounting face: front / rear / both",
          ),
        }
      : candidate.content.entity_type === "physical_connection"
        ? {
            relationship_action: w(
              "关系操作：add / remove",
              "Action: add / remove",
            ),
            endpoint_a: w("A 端：设备/端口", "Endpoint A: asset/port"),
            endpoint_b: w("B 端：设备/端口", "Endpoint B: asset/port"),
          }
        : candidate.content.entity_type === "port"
          ? {
              display_name: w("设备名称", "Device name"),
              port_name: w("端口名称", "Port name"),
              port_kind: w("端口类型", "Port kind"),
              supported_speed_bps: w(
                "支持速率（bps，逗号分隔）",
                "Supported speeds (bps, comma separated)",
              ),
            }
          : candidate.content.entity_type === "interface"
            ? {
                display_name: w("设备名称", "Device name"),
                interface_name: w("接口名称", "Interface name"),
                interface_kind: w("接口类型", "Interface kind"),
                network_purpose: w("网络用途", "Network purpose"),
                mac: w("MAC 地址（可选）", "MAC address (optional)"),
              }
            : {
                manufacturer: w("厂商名称", "Manufacturer"),
                model_name: w("型号名称", "Model name"),
              };
  const [edited, setEdited] = useState<Record<string, string>>({});
  const can =
    !!engineering.data?.permissions.includes("kickoff.review.approve") &&
    !candidate.committed_at;
  const mutation = useMutation({
    mutationFn: async () => {
      const refs = [
        ...new Set(
          candidate.content.field_evidence
            .map((e) => e.project_evidence_ref)
            .filter((id): id is string => !!id),
        ),
      ];
      const corrections: components["schemas"]["KickoffFieldCorrection"][] = [];
      if (name !== String(candidate.content.attributes.display_name || ""))
        corrections.push({
          field_path: "display_name",
          value: name,
          evidence_refs: refs,
        });
      if (
        kind !== "none" &&
        kind !== String(candidate.content.attributes.asset_type || "none")
      )
        corrections.push({
          field_path: "asset_type",
          value: kind,
          evidence_refs: refs,
        });
      for (const [field, next] of Object.entries(edited)) {
        if (next !== String(candidate.content.attributes[field] ?? ""))
          corrections.push({
            field_path: field,
            value: ["u_start", "u_height"].includes(field)
              ? Number(next)
              : field === "supported_speed_bps"
                ? next.split(",").map((value) => Number(value.trim()))
                : next,
            evidence_refs: refs,
          });
      }
      return unwrap(
        await api.POST("/kickoff/candidates/{candidateId}/resolve", {
          params: {
            path: { candidateId: candidate.candidate_id },
            header: headers(key),
          },
          body: {
            expected_revision: candidate.revision,
            action: corrections.length
              ? "correct"
              : target !== "none"
                ? "select_existing"
                : "create_planned",
            target_ci_id: target !== "none" ? target : undefined,
            model_revision_id: model !== "none" ? model : undefined,
            corrections: corrections.length ? corrections : undefined,
            reason,
          },
        }),
      );
    },
    onSuccess: (c) => {
      onChange(c);
      void cache.invalidateQueries({ queryKey });
    },
  });
  const dependency = candidate.review_lane === "dependency";
  const reference = candidate.review_lane === "reference";
  const hasChoices = !!candidate.choices?.length;
  const issue = candidate.rule_results.map((r) => r.rule_id);
  const prompt = reference
    ? w(
        "这是一条物料或汇总资料，已保留供场景准备使用，无需逐条批准为资产。",
        "This material or summary record is retained for scenario preparation. It does not require approval as an asset.",
      )
    : dependency && candidate.content.entity_type === "physical_connection"
      ? w(
          "来源已给出两端名称。需要先建立或关联对应设备与端口，再由系统解析正式端点；无需在这里重新抄写端接表。",
          "The source supplies endpoint names. Establish or associate the devices and ports before formal endpoint resolution; do not transcribe the cable sheet again.",
        )
      : issue.includes("MODEL_REVISION_REQUIRED")
        ? w(
            "设备信息已识别，尚未绑定已发布的型号配置。有可用配置时选择它；没有时先在型号目录发布，再对同组设备批量关联。",
            "Device information is extracted, but no published model configuration is bound. Choose an available configuration, or publish one in the catalog and apply it to compatible devices in bulk.",
          )
        : issue.includes("IDENTITY_REVIEW_REQUIRED")
          ? w(
              "请对照原始设备名称、型号与已有资产，选择真实对应的对象。只有存在歧义的身份需要你判断。",
              "Compare the source name and model with existing assets and choose the matching object. Only ambiguous identities need your decision.",
            )
          : w(
              "查看下面的具体问题与来源，只修改识别有误或缺失的内容。正常字段无需再次填写。",
              "Inspect the specific issue and evidence below. Correct only missing or misinterpreted information; do not re-enter valid fields.",
            );
  const touch = () => setKey(crypto.randomUUID());
  return (
    <div className="space-y-4">
      <div className="rounded-lg border bg-muted/20 p-4">
        <h3 className="text-sm font-semibold">
          {reference
            ? w("已保留的场景资料", "Retained scenario reference")
            : dependency
              ? w("等待入库依赖", "Waiting for commit dependencies")
              : w("当前需要处理什么", "What needs a decision")}
        </h3>
        <p className="mt-2 text-sm leading-6 text-muted-foreground">{prompt}</p>
      </div>
      <div>
        <h3 className="text-sm font-semibold">
          {w("拟执行变更", "Proposed changes")}
        </h3>
        <p className="mt-1 text-xs text-muted-foreground">
          {w(
            "正式值 → 候选值 · 来源证据在下方",
            "Current → proposed · Source evidence below",
          )}
        </p>
      </div>
      <div className="divide-y rounded-lg border">
        {candidate.diff?.map((d, i) => (
          <div key={i} className="px-3 py-2">
            <div className="flex justify-between text-xs text-muted-foreground">
              <span>
                {(
                  {
                    display_name: w("设备名称", "Device name"),
                    asset_type: w("设备类型", "Device category"),
                    model_revision_id: w("型号配置", "Model configuration"),
                    relationships: w("工程关系", "Engineering relationship"),
                    "identity.serial_number.candidate": w(
                      "SN 候选（未核实）",
                      "Serial candidate (unverified)",
                    ),
                  } as Record<string, string>
                )[d.field_path] || d.field_path}
              </span>
              <Badge variant="outline" className="text-[10px]">
                {d.fact_state}
              </Badge>
            </div>
            <div className="mt-1 flex items-start gap-3 break-all text-sm">
              <span className="text-muted-foreground">
                {d.field_path === "model_revision_id" && d.old_value
                  ? w("当前已绑定配置", "Currently bound configuration")
                  : value(d.old_value)}
              </span>
              <ArrowRight className="mt-1 size-3 shrink-0" />
              <span>
                {d.field_path === "model_revision_id"
                  ? candidate.choices?.find((c) => c.id === d.proposed_value)
                      ?.display_name ||
                    w("已发布配置", "Published configuration")
                  : value(d.proposed_value)}
              </span>
            </div>
          </div>
        ))}
      </div>
      <EngineeringInterpretation candidate={candidate} />
      {candidate.semantic_suggestion?.state === "awaiting_review" && (
        <div className="rounded-md border bg-muted/30 p-3 text-sm">
          <p className="font-medium">
            {w("识别建议 · 待确认", "Interpretation · confirmation required")}
          </p>
          <p className="mt-1 text-muted-foreground">
            {candidate.semantic_suggestion.message}
          </p>
          {candidate.semantic_suggestion.recommended_choice_id && (
            <p className="mt-2">
              {w("建议候选：", "Suggested option: ")}
              {candidate.choices?.find(
                (c) =>
                  c.id === candidate.semantic_suggestion?.recommended_choice_id,
              )?.display_name ??
                w(
                  "当前候选已变化，请重新核查",
                  "The available choices changed; review again",
                )}
            </p>
          )}
        </div>
      )}
      {!dependency &&
        !reference &&
        candidate.rule_results.map((rule) => (
          <p key={rule.result_id} className="text-sm text-warning">
            {rule.message}
          </p>
        ))}
      {candidate.rule_results.some((r) =>
        [
          "MODEL_REVISION_REQUIRED",
          "EXPECTED_MODEL_TEMPLATE_REQUIRED",
        ].includes(r.rule_id),
      ) && (
        <Button variant="outline" asChild>
          <Link to="/cmdb/models" target="_blank" rel="noreferrer">
            {w(
              "在型号目录补充并审核配置",
              "Create and review a catalog configuration",
            )}
            <ArrowRight className="size-4" />
          </Link>
        </Button>
      )}
      {candidate.result_ci_id ? (
        <Button variant="outline" asChild>
          <Link
            to={
              candidate.content.entity_type === "physical_connection"
                ? "/cmdb/relationships?view=connections"
                : `/cmdb/assets/${candidate.result_ci_id}`
            }
          >
            {w("查看正式资产", "View CMDB asset")}
            <ArrowRight className="size-4" />
          </Link>
        </Button>
      ) : (
        can && (
          <details
            open={(!dependency && !reference) || hasChoices}
            className="rounded-lg border p-4"
          >
            <summary className="cursor-pointer text-sm font-medium">
              {dependency || reference
                ? w(
                    "修正来源或选择关联对象",
                    "Correct source or choose association",
                  )
                : w("处理此问题", "Resolve this issue")}
            </summary>
            <div className="mt-4 space-y-3">
              <details
                open={
                  issue.includes("ASSET_FIELDS_REQUIRED") ||
                  issue.includes("unmapped_fields")
                }
              >
                <summary className="cursor-pointer text-xs text-muted-foreground">
                  {w(
                    "修正已识别字段（仅在识别有误时）",
                    "Correct extracted fields (only if incorrect)",
                  )}
                </summary>
                <div className="mt-3 space-y-3">
                  {candidate.content.entity_type === "device" && (
                    <div className="grid gap-3 sm:grid-cols-2">
                      <div className="space-y-1.5">
                        <Label htmlFor="candidate-name">
                          {w("设备名称", "Device name")}
                        </Label>
                        <Input
                          id="candidate-name"
                          value={name}
                          onChange={(e) => {
                            setName(e.target.value);
                            touch();
                          }}
                        />
                      </div>
                      <div className="space-y-1.5">
                        <Label>{w("设备类型", "Device category")}</Label>
                        <Select
                          value={kind}
                          onValueChange={(v) => {
                            setKind(v);
                            touch();
                          }}
                        >
                          <SelectTrigger
                            aria-label={w("设备类型", "Device category")}
                          >
                            <SelectValue />
                          </SelectTrigger>
                          <SelectContent>
                            <SelectItem value="none">
                              {w("选择类型", "Select category")}
                            </SelectItem>
                            {[
                              "server",
                              "switch",
                              "rack",
                              "pdu",
                              "ups",
                              "storage",
                            ].map((k) => (
                              <SelectItem value={k} key={k}>
                                {
                                  {
                                    server: w("服务器", "Server"),
                                    switch: w("交换机", "Switch"),
                                    rack: w("机柜", "Rack"),
                                    pdu: "PDU",
                                    ups: "UPS",
                                    storage: w("存储", "Storage"),
                                  }[k]
                                }
                              </SelectItem>
                            ))}
                          </SelectContent>
                        </Select>
                      </div>
                    </div>
                  )}
                  <div className="grid gap-3 sm:grid-cols-2">
                    {Object.entries(fields).map(([field, label]) => (
                      <div key={field} className="space-y-1.5">
                        <Label htmlFor={`candidate-${field}`}>{label}</Label>
                        <Input
                          id={`candidate-${field}`}
                          value={
                            edited[field] ??
                            String(candidate.content.attributes[field] ?? "")
                          }
                          onChange={(e) => {
                            setEdited({ ...edited, [field]: e.target.value });
                            touch();
                          }}
                        />
                      </div>
                    ))}
                  </div>
                </div>
              </details>
              {!!candidate.choices?.some((c) => c.kind === "asset") && (
                <div className="space-y-1.5">
                  <Label>{w("复用已有资产", "Reuse existing asset")}</Label>
                  <Select
                    value={target}
                    onValueChange={(v) => {
                      setTarget(v);
                      touch();
                    }}
                  >
                    <SelectTrigger>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="none">
                        {w("尚未确认关联", "No confirmed association")}
                      </SelectItem>
                      {candidate.choices
                        .filter((c) => c.kind === "asset")
                        .map((c) => (
                          <SelectItem value={c.id} key={c.id}>
                            {c.display_name} · {c.description}
                          </SelectItem>
                        ))}
                    </SelectContent>
                  </Select>
                </div>
              )}
              {!!candidate.choices?.some(
                (c) => c.kind === "model_revision",
              ) && (
                <div className="space-y-1.5">
                  <Label>{w("型号配置", "Model configuration")}</Label>
                  <Select
                    value={model}
                    onValueChange={(v) => {
                      setModel(v);
                      touch();
                    }}
                  >
                    <SelectTrigger>
                      <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                      <SelectItem value="none">
                        {w("选择已发布配置", "Choose published configuration")}
                      </SelectItem>
                      {candidate.choices
                        .filter((c) => c.kind === "model_revision")
                        .map((c) => (
                          <SelectItem value={c.id} key={c.id}>
                            {c.display_name}
                          </SelectItem>
                        ))}
                    </SelectContent>
                  </Select>
                </div>
              )}
              {candidate.content.entity_type === "device" &&
                kind !== "none" && (
                  <details>
                    <summary className="cursor-pointer text-sm">
                      {w(
                        "从最新型号目录选择配置",
                        "Choose from the current model catalog",
                      )}
                    </summary>
                    <div className="mt-3">
                      <ModelConfigurationPicker
                        key={kind}
                        modelType={kind}
                        value={model === "none" ? "" : model}
                        onChange={(v) => {
                          setModel(v || "none");
                          touch();
                        }}
                      />
                    </div>
                  </details>
                )}
              <div className="space-y-1.5">
                <Label htmlFor="resolution-reason">
                  {w(
                    "说明你修改或选择的依据",
                    "Explain your correction or choice",
                  )}
                </Label>
                <Input
                  id="resolution-reason"
                  placeholder={w(
                    "例如：型号与原表一致，采用已发布的 64 端口配置",
                    "For example: the source model matches this published 64-port configuration",
                  )}
                  value={reason}
                  onChange={(e) => {
                    setReason(e.target.value);
                    touch();
                  }}
                />
              </div>
              <ErrorNotice error={mutation.error} />
              <Button
                className="w-full"
                disabled={!reason.trim() || mutation.isPending}
                onClick={() => mutation.mutate()}
              >
                {mutation.isPending && (
                  <Loader2 className="size-4 animate-spin" />
                )}
                {w("应用此修正", "Apply correction")}
              </Button>
            </div>
          </details>
        )
      )}
    </div>
  );
}

// Read-only interpretation in the existing review panel; formal actions stay in CandidateReview.
function EngineeringInterpretation({ candidate }: { candidate: Candidate }) {
  const w = useWords();
  const attrs = candidate.content.attributes;
  const fields = attrs.engineering as Record<string, unknown> | undefined;
  const roles = [
    [w("设备", "Device"), attrs.engineering_roles],
    [w("本端", "Local endpoint"), attrs.endpoint_a_role_candidate],
    [w("对端", "Remote endpoint"), attrs.endpoint_b_role_candidate],
  ].filter(([, proposal]) => proposal) as [string, Record<string, unknown>][];
  const terms: Record<string, string> = {
    device: w("设备", "Device"),
    endpoint_a: w("本端", "Local"),
    endpoint_b: w("对端", "Remote"),
    module: w("模块", "Module"),
    model: w("型号", "Model"),
    port: w("端口", "Port"),
    name: w("名称", "Name"),
    alias: w("别名", "Alias"),
    category: w("类别", "Category"),
    manufacturer: w("厂商", "Manufacturer"),
    location: w("位置", "Location"),
    site: w("数据中心", "Site"),
    cage: w("区域", "Cage"),
    rack: w("机柜", "Rack"),
    u_start: w("起始 U 位", "Start U"),
    u_height: w("高度 U", "Height U"),
    rack_alias: w("机柜别名", "Rack alias"),
    cable: w("线缆", "Cable"),
    length: w("长度原值", "Source length"),
    speed: w("速率", "Speed"),
    fiber_core_count: w("芯数", "Fiber count"),
    label: w("标签", "Label"),
    installation: w("施工", "Installation"),
    contractor: w("施工方", "Contractor"),
    time: w("时间", "Time"),
    material: w("物料", "Material"),
    quantity: w("数量", "Quantity"),
    source: w("来源", "Source"),
    sequence: w("序号", "Sequence"),
    role: w("角色", "Role"),
    role_code: w("角色编码", "Role code"),
    configuration: w("配置", "Configuration"),
    dedup_key: w("去重标识", "Deduplication key"),
    first_occurrence: w("首次出现标记", "First occurrence"),
  };
  if (!fields && !roles.length) return null;
  return (
    <div className="space-y-3">
      {roles.map(([label, proposal]) => (
        <div key={label} className="rounded-lg border p-3 text-sm">
          <div className="flex flex-wrap items-center gap-2">
            <span className="font-medium">{label}</span>
            <Badge variant="outline">
              {w("角色推断 · 候选", "Inferred role · candidate")}
            </Badge>
          </div>
          <div className="mt-2 flex flex-wrap gap-1">
            {[
              ...((proposal.roles as string[]) || []),
              ...((proposal.network_purposes as string[]) || []),
            ].map((role, index) => (
              <Badge variant="secondary" key={`${role}-${index}`}>
                {role}
              </Badge>
            ))}
          </div>
          <p className="mt-2 text-muted-foreground">
            {String(proposal.rationale || "")}
          </p>
        </div>
      ))}
      {fields && (
        <details className="rounded-lg border">
          <summary className="cursor-pointer px-3 py-2 text-sm font-medium focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring">
            {w("已识别工程信息", "Recognized engineering information")} ·{" "}
            {Object.keys(fields).length}
          </summary>
          <Table>
            <TableBody>
              {Object.entries(fields).map(([path, raw]) => (
                <TableRow key={path}>
                  <TableCell className="w-2/5 align-top text-xs text-muted-foreground">
                    {path
                      .split(".")
                      .map((part) => terms[part] || part.replaceAll("_", " "))
                      .join(" · ")}
                  </TableCell>
                  <TableCell className="break-all text-sm">
                    {value(raw)}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </details>
      )}
    </div>
  );
}
