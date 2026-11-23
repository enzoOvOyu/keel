import {
  DropdownMenu,
  DropdownMenuTrigger,
  DropdownMenuContent,
  DropdownMenuItem,
} from "@keel/ui/components/dropdown-menu";
import {
  CandidateIdentity,
  CandidateFields,
  candidateName,
  candidateModelRevisionId,
} from "./CandidatePreview";
import { reviewLockMessage } from "./ReviewTasks";
import { ModelConfigurationPicker } from "./ModelConfigurationPicker";
import { useState, useRef } from "react";
import { TemplateDetails, CapabilityDetails } from "../cmdb/CatalogDetails";
import { Link } from "@/routing";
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
  type OnChangeFn,
} from "@tanstack/react-table";
import { ArrowRight, Loader2, ChevronDown } from "lucide-react";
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
import { sourceFilterLabel } from "./FilteredSourceRecords";
import { reviewLaneLabels } from "./review-lanes";

type Candidate = components["schemas"]["KickoffCandidate"];
type Selection = components["schemas"]["KickoffCandidateSelection"];
const recognizedConnection = (c: Candidate) => {
  const attrs = c.content.attributes as Record<string, unknown>;
  const endpointA = String(attrs.endpoint_a || "").trim();
  const endpointB = String(attrs.endpoint_b || "").trim();
  return (
    c.review_lane === "dependency" &&
    c.content.entity_type === "physical_connection" &&
    c.rule_results.some(
      (rule) => rule.rule_id === "CONNECTION_ENDPOINTS_REQUIRED",
    ) &&
    !!endpointA &&
    !!endpointB &&
    endpointA !== endpointB &&
    c.content.field_evidence.length > 0
  );
};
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
const display = candidateName;
function value(v: unknown) {
  return v == null
    ? "—"
    : typeof v === "object"
      ? JSON.stringify(v)
      : String(v);
}
function candidateStatus(c: Candidate, w: ReturnType<typeof useWords>) {
  if (c.committed_at) return w("已入库", "Committed");
  if (c.review_state === "accepted")
    return w("已采用 · 待入库", "Adopted · awaiting commit");
  if (c.review_state === "rejected") return w("已忽略", "Ignored");
  if (c.review_state === "superseded") return w("已替代", "Superseded");
  return c.review_lane
    ? reviewLaneLabels(w)[c.review_lane]
    : w("审核状态未登记", "Review status unavailable");
}

export function ReviewRows({
  items,
  open,
  job,
  queryKey,
  selection,
  onSelectionChange,
  locked,
}: {
  items: Candidate[];
  selection: RowSelectionState;
  onSelectionChange: OnChangeFn<RowSelectionState>;
  open: (c: Candidate) => void;
  job: Import;
  queryKey: unknown[];
  locked: boolean;
}) {
  const w = useWords();
  const cache = useQueryClient();
  const engineering = useEngineering();
  const can =
    !!engineering.data?.permissions.includes("kickoff.review.approve") &&
    ["awaiting_review", "partially_committed", "cancelled", "failed"].includes(
      job.state,
    );
  const [actionItems, setActionItems] = useState<Selection[]>([]);
  const [processed, setProcessed] = useState(0);
  const setSelection = onSelectionChange;
  const [action, setAction] = useState<"reject" | "model">();
  const [reason, setReason] = useState("");
  const [batchModel, setBatchModel] = useState("");
  const [key, setKey] = useState("");
  const kindName = (c: Pick<Candidate, "change_kind">) =>
    ({
      create: w("新增规划记录", "Create planned record"),
      bind: w("复用已有对象", "Reuse existing object"),
      conflict: w("身份冲突", "Identity conflict"),
      update: w("变更已有值", "Change existing value"),
      unresolved: w("尚未形成入库变更", "No commit change yet"),
      relationship_add: w("新增关系", "Add relationship"),
      no_change: w("与已有信息一致", "Matches existing data"),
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
          disabled={!can || locked}
          onCheckedChange={(v) => table.toggleAllPageRowsSelected(!!v)}
        />
      ),
      cell: ({ row }) => (
        <Checkbox
          aria-label={w("选择 ", "Select ") + display(row.original)}
          checked={row.getIsSelected()}
          disabled={!row.getCanSelect() || locked}
          onCheckedChange={(v) => row.toggleSelected(!!v)}
        />
      ),
    },
    {
      id: "record",
      header: w("工程对象 / CI", "Engineering object / CI"),
      cell: ({ row }) => (
        <button
          className="w-full min-w-56 text-left hover:text-primary focus-visible:outline-ring"
          onClick={() => open(row.original)}
        >
          <CandidateIdentity candidate={row.original} w={w} />
        </button>
      ),
    },
    {
      id: "engineering",
      header: w("工程信息", "Engineering data"),
      cell: ({ row }) => (
        <div className="min-w-80 max-w-xl">
          <CandidateFields candidate={row.original} w={w} />
        </div>
      ),
    },
    {
      id: "state",
      header: w("处理状态", "Status"),
      cell: ({ row }) => {
        const c = row.original;
        const attention = c.review_lane === "attention";
        const issue = c.rule_results.find(
          (rule) => rule.status !== "pass" && rule.severity !== "info",
        );
        const detail = attention
          ? issue?.message
          : c.review_lane === "ready" && !c.committed_at
            ? kindName(c)
            : undefined;
        return (
          <div className="min-w-32 space-y-1.5">
            <Badge
              variant="outline"
              className={
                attention ? "border-warning/30 text-warning" : "font-normal"
              }
            >
              {candidateStatus(c, w)}
            </Badge>
            {detail && (
              <p className="max-w-48 whitespace-normal text-xs text-muted-foreground">
                {detail}
              </p>
            )}
          </div>
        );
      },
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
                  ? `/topology/cabling?connection=${row.original.result_ci_id}`
                  : `/cmdb/assets/${row.original.result_ci_id}`
              }
            >
              {row.original.content.entity_type === "physical_connection"
                ? w("查看布线", "View cabling")
                : w("查看资产", "View asset")}
              <ArrowRight className="size-3.5" />
            </Link>
          </Button>
        ) : null,
    },
  ];
  const table = useReactTable({
    data: items,
    columns,
    getCoreRowModel: getCoreRowModel(),
    getRowId: (r) => r.candidate_id,
    state: { rowSelection: selection },
    onRowSelectionChange: setSelection,
    enableRowSelection: (r) =>
      can && !locked && selectable(selectionItem(r.original)),
  });
  const selected = table
    .getSelectedRowModel()
    .rows.map((r) => selectionItem(r.original));
  const modelType = String(
    (action ? actionItems : selected)[0]?.asset_type || "",
  );
  const canSelectModel =
    !!modelType &&
    selected.every(
      (c) => c.entity_type === "device" && c.asset_type === modelType,
    );
  const actionable = actionItems;
  const operation = useRef<
    | {
        items: Selection[];
        model: string;
        reason: string;
        action: "model" | "reject" | undefined;
        key: string;
      }
    | undefined
  >(undefined);
  const begin = (next: "reject" | "model") => {
    operation.current = undefined;
    setActionItems(selected);
    setProcessed(0);
    setAction(next);
    setBatchModel("");
    setReason("");
    setKey(crypto.randomUUID());
    mutation.reset();
  };
  const mutation = useMutation({
    mutationFn: async () => {
      operation.current ??= {
        items: actionable,
        model: batchModel,
        reason,
        action,
        key,
      };
      const command = operation.current;
      for (
        let offset = processed;
        offset < command.items.length;
        offset += 200
      ) {
        const body = {
          import_id: job.import_id,
          items: command.items.slice(offset, offset + 200).map((c) => ({
            candidate_id: c.candidate_id,
            expected_revision: c.revision,
          })),
          reason: command.reason,
        };
        const options = {
          params: { header: headers(`${command.key}:${offset}`) },
          body,
        };
        if (command.action === "model")
          unwrap(
            await api.POST("/kickoff/reviews/bulk-resolve-model", {
              ...options,
              body: { ...body, model_revision_id: command.model },
            }),
          );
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
    operation.current = undefined;
    setAction(undefined);
    void cache.invalidateQueries({ queryKey });
  };
  return (
    <>
      <div className="flex flex-wrap items-center gap-2 border-b px-4 py-3">
        <span className="mr-auto text-xs text-muted-foreground">
          {w("已加载", "Loaded")} {items.length}
          {selected.length > 0 && (
            <span className="ml-3 font-medium text-foreground">
              {w("已选择", "Selected")} {selected.length}
            </span>
          )}
        </span>
        <Button
          variant="outline"
          size="sm"
          disabled={!can || locked}
          onClick={() => {
            table.toggleAllRowsSelected(true);
          }}
        >
          {w("全选已加载", "Select loaded")}
        </Button>
        <Button
          variant="ghost"
          size="sm"
          disabled={!selected.length || locked}
          onClick={() => {
            setSelection({});
          }}
        >
          {w("取消选择", "Clear selection")}
        </Button>
        {selected.length > 0 && (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <Button variant="ghost" size="sm">
                {w("所选操作", "Selection actions")}
                <ChevronDown className="size-3.5" />
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end">
              {canSelectModel && (
                <DropdownMenuItem
                  disabled={locked}
                  onSelect={() => begin("model")}
                >
                  {w("统一型号配置", "Set shared configuration")}
                </DropdownMenuItem>
              )}
              <DropdownMenuItem
                disabled={locked}
                onSelect={() => begin("reject")}
              >
                {w("忽略本次候选", "Ignore selected candidates")}
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </div>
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
                <TableCell key={c.id} className="py-4 align-top">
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
                : w("忽略本次候选", "Reject these candidates")}
            </DialogTitle>
            <DialogDescription>
              {action === "model"
                ? w(
                    "对所选同类设备应用一个已发布配置，再分别核查影响；不会自动批准入库。",
                    "Apply one published configuration to the selected compatible devices, then review the impact. This does not approve commit.",
                  )
                : w(
                    "保留原始证据与审核记录。",
                    "Source evidence and review history remain.",
                  )}
            </DialogDescription>
          </DialogHeader>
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
            <fieldset disabled={mutation.isPending || !!operation.current}>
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
            disabled={mutation.isPending || !!operation.current}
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
            query: { limit: 200, cursor: pageParam },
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
  adoptionState,
}: {
  candidate: Candidate;
  onChange: (c: Candidate) => void;
  queryKey: unknown[];
  adoptionState?: string;
}) {
  const w = useWords();
  const cache = useQueryClient();
  const engineering = useEngineering();
  const [target, setTarget] = useState(candidate.target_ci_id || "none");
  const [model, setModel] = useState(
    candidateModelRevisionId(candidate) || "none",
  );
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
  const lockMessage =
    can && adoptionState ? reviewLockMessage(adoptionState, w) : undefined;
  const filterReason = String(
    candidate.content.attributes.source_filter_reason || "",
  );
  const restore = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST("/kickoff/candidates/{candidateId}/resolve", {
          params: {
            path: { candidateId: candidate.candidate_id },
            header: headers(key),
          },
          body: {
            expected_revision: candidate.revision,
            action: "restore_reference",
            reason: "Restore an automatically filtered source record",
          },
        }),
      ),
    onSuccess: (c) => {
      onChange(c);
      void cache.invalidateQueries({ queryKey });
    },
  });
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
            model_revision_id:
              model !== "none" && model !== candidateModelRevisionId(candidate)
                ? model
                : undefined,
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
  const connectionPendingCommit = recognizedConnection(candidate);
  const reference = candidate.review_lane === "reference";
  const hasChoices = !!candidate.choices?.length;
  const issue = candidate.rule_results.map((r) => r.rule_id);
  const prompt = reference
    ? w(
        "这是保留的参考信息，可包含物料汇总、备注、分组标题或辅助列。按需查看来源或忽略，无需将其逐条批准为资产。",
        "This retained reference may contain material summaries, notes, group headings or supporting columns. Inspect or ignore it as needed; it does not require approval as an asset.",
      )
    : connectionPendingCommit
      ? w(
          "两端设备名与端口已识别。确认候选 → 采用 → 入库后，系统自动建立正式设备、端口与端接关联；只有真实缺失或歧义需要处理。",
          "Device names and ports at both ends are recognized. Confirm candidates → adopt → commit to establish canonical device, port and connection associations automatically. Only actual missing information or ambiguity needs attention.",
        )
      : issue.includes("MODEL_REVISION_REQUIRED") ||
          issue.includes("MODEL_CATALOG_NOTICE")
        ? w(
            "设备信息已识别。采用任务会自动匹配并复用可用型号配置；未匹配型号仅作提示，不影响采用，后续按需补充。",
            "The adoption task automatically reuses matching model configurations. Unmatched models are informational and can be enriched later without blocking adoption.",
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
  if (filterReason)
    return (
      <div className="space-y-3 rounded-lg border bg-muted/20 p-4">
        <h3 className="text-sm font-semibold">
          {sourceFilterLabel(filterReason, w)}
        </h3>
        <ErrorNotice error={restore.error} />
        {lockMessage && <p className="text-xs text-warning">{lockMessage}</p>}
        {can && (
          <Button
            variant="outline"
            size="sm"
            disabled={restore.isPending || !!adoptionState}
            onClick={() => restore.mutate()}
          >
            {w("恢复到工程参考", "Restore to engineering references")}
          </Button>
        )}
      </div>
    );
  if (candidate.review_lane === "processing")
    return (
      <div className="rounded-lg border bg-muted/20 p-4 space-y-2">
        <h3 className="text-sm font-semibold">
          {w(
            "这片区域尚未建立字段映射",
            "This region has no field mapping yet",
          )}
        </h3>
        <p className="text-sm text-muted-foreground">
          {w(
            "查看来源和表头，确认这一片原文包含哪些工程字段。整片资料可以统一映射，已有工程结果仍可继续采用。",
            "Review the source and headers to identify the engineering fields. Map the region together and continue adopting the recognized engineering data.",
          )}
        </p>
      </div>
    );
  return (
    <div className="space-y-4">
      <div className="rounded-lg border bg-muted/20 p-4">
        <h3 className="text-sm font-semibold">
          {candidate.committed_at ||
          candidate.review_state === "accepted" ||
          candidate.review_state === "rejected"
            ? candidateStatus(candidate, w)
            : reference
              ? w("已保留的场景资料", "Retained scenario reference")
              : connectionPendingCommit
                ? w(
                    "端接已识别 · 待入库建立关联",
                    "Connections recognized · association at commit",
                  )
                : dependency
                  ? w("等待入库依赖", "Waiting for commit dependencies")
                  : candidate.review_state === "suggested"
                    ? w("已识别，可采用", "Recognized and ready to adopt")
                    : w("当前需要处理什么", "What needs a decision")}
        </h3>
        {!candidate.committed_at &&
          !["accepted", "rejected"].includes(candidate.review_state) &&
          (dependency ||
            reference ||
            candidate.review_lane === "attention") && (
            <p className="mt-2 text-sm leading-6 text-muted-foreground">
              {prompt}
            </p>
          )}
        {lockMessage && (
          <p className="mt-2 text-xs text-warning">{lockMessage}</p>
        )}
      </div>
      {!!candidate.diff?.length && (
        <details className="rounded-lg border">
          <summary className="cursor-pointer px-4 py-3 text-sm font-medium">
            {candidate.committed_at
              ? w("入库前后的字段差异", "Changes recorded at commit")
              : w("候选值与已有值的差异", "Candidate changes")}
          </summary>
          <div className="divide-y border-t">
            {candidate.diff?.map((d, i) => (
              <div key={i} className="px-3 py-2">
                <div className="flex justify-between text-xs text-muted-foreground">
                  <span>
                    {(
                      {
                        display_name: w("设备名称", "Device name"),
                        asset_type: w("设备类型", "Device category"),
                        model_revision_id: w("型号配置", "Model configuration"),
                        relationships: w(
                          "工程关系",
                          "Engineering relationship",
                        ),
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
                      ? candidate.choices?.find(
                          (c) => c.id === d.proposed_value,
                        )?.display_name ||
                        w("已发布配置", "Published configuration")
                      : value(d.proposed_value)}
                  </span>
                </div>
              </div>
            ))}
          </div>
        </details>
      )}
      {candidate.model_enrichment && (
        <details className="rounded-lg border p-4">
          <summary className="cursor-pointer text-sm font-medium">
            {w(
              "已自动补齐型号配置 · 预期结构",
              "Automatically enriched model configuration · expected structure",
            )}
          </summary>
          <div className="mt-4 space-y-4">
            <CapabilityDetails
              data={candidate.model_enrichment.model_revision}
            />
            <TemplateDetails data={candidate.model_enrichment.model_revision} />
          </div>
        </details>
      )}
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
          <p
            key={rule.result_id}
            className={
              rule.severity === "info"
                ? "text-sm text-muted-foreground"
                : "text-sm text-warning"
            }
          >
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
                ? `/topology/cabling?connection=${candidate.result_ci_id}`
                : `/cmdb/assets/${candidate.result_ci_id}`
            }
          >
            {candidate.content.entity_type === "physical_connection"
              ? w("查看布线", "View cabling")
              : w("查看正式资产", "View CMDB asset")}
            <ArrowRight className="size-4" />
          </Link>
        </Button>
      ) : (
        can &&
        !adoptionState && (
          <details
            open={(!dependency && !reference) || hasChoices}
            className="rounded-lg border p-4"
          >
            <summary className="cursor-pointer text-sm font-medium">
              {connectionPendingCommit
                ? w(
                    "查看或修正来源（可选）",
                    "Inspect or correct sources (optional)",
                  )
                : dependency || reference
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
                  issue.includes("unmapped_fields") ||
                  (candidate.review_lane === "attention" &&
                    candidate.content.entity_type === "physical_connection")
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
                      <SelectValue>
                        {model === candidateModelRevisionId(candidate) &&
                        !candidate.choices?.some(
                          (c) => c.kind === "model_revision" && c.id === model,
                        )
                          ? candidate.model_enrichment?.model_revision
                              .revision_label ||
                            w("已有关联配置", "Existing configuration")
                          : undefined}
                      </SelectValue>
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
