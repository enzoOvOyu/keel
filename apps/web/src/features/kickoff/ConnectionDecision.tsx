import { useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  useInfiniteQuery,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { Link2, Loader2, Search } from "lucide-react";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@keel/ui/components/dialog";
import { ErrorNotice } from "../admin/common";
import { sourceEndpointGroup } from "./review-lanes";
import { reviewLockMessage } from "./ReviewTasks";

type S = components["schemas"];
type Group = S["KickoffReviewGroup"];
type Candidate = S["KickoffCandidate"];
const samePort = "SOURCE_PORT_MULTIPLE_PEERS";

export function isConnectionDecision(group: Group | undefined) {
  return (
    group?.issue_type === sourceEndpointGroup || group?.issue_type === samePort
  );
}

export function ConnectionDecision({
  group,
  job,
  records,
  canDecide,
  adoptionState,
  queryKey,
  onResolved,
}: {
  group: Group;
  job: S["KickoffImport"];
  records: Candidate[];
  canDecide: boolean;
  adoptionState?: string;
  queryKey: readonly unknown[];
  onResolved: (result: S["KickoffReconcileResult"]) => void;
}) {
  const { i18n } = useTranslation();
  const w = (zh: string, en: string) =>
    i18n.language.startsWith("zh") ? zh : en;
  const owner = group.issue_type === sourceEndpointGroup;
  const [open, setOpen] = useState(false);
  const [search, setSearch] = useState("");
  const [selected, setSelected] = useState("");
  const trigger = useRef<HTMLButtonElement>(null);
  const cache = useQueryClient();
  const options = useInfiniteQuery({
    queryKey: [
      ...queryKey,
      job.import_id,
      "endpoint-owners",
      search,
      job.review_revision,
    ],
    enabled: owner && open,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET("/kickoff/imports/{importId}/candidate-selection", {
          signal,
          params: {
            path: { importId: job.import_id },
            query: { owner_query: search, cursor: pageParam, limit: 30 },
          },
        }),
      ),
    getNextPageParam: (page) => page.next_cursor || undefined,
  });
  const rows = owner
    ? (options.data?.pages.flatMap((p) =>
        p.items.map((d) => ({
          id: d.candidate_id,
          title: d.display_name,
          detail: [
            d.model_name,
            d.owner_context?.serial_number &&
              `SN ${d.owner_context.serial_number}`,
            [
              d.owner_context?.site,
              d.owner_context?.cage,
              d.owner_context?.rack_name,
              d.owner_context?.u_position && `${d.owner_context.u_position}U`,
            ]
              .filter(Boolean)
              .join(" / "),
            [d.owner_context?.sheet, d.owner_context?.cell_range]
              .filter(Boolean)
              .join("!"),
          ]
            .filter(Boolean)
            .join(" · "),
        })),
      ) ?? [])
    : records.map((c) => ({
        id: c.candidate_id,
        title: [
          c.content.attributes.endpoint_a,
          c.content.attributes.endpoint_b,
        ]
          .filter(Boolean)
          .join(" ↔ "),
        detail: Array.from(
          new Set(
            c.content.field_evidence
              .filter((field) =>
                [
                  "endpoint_a",
                  "endpoint_b",
                  "endpoint_a_device",
                  "endpoint_b_device",
                ].includes(field.field_path),
              )
              .map(({ resolved_locator }) =>
                [resolved_locator?.sheet, resolved_locator?.cell_range]
                  .filter(Boolean)
                  .join("!"),
              )
              .filter(Boolean),
          ),
        )
          .slice(0, 4)
          .join(" · "),
      }));
  const decision = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST("/kickoff/imports/{importId}/reconcile", {
          params: {
            path: { importId: job.import_id },
            header: {
              ...csrfHeaders(),
              "Idempotency-Key": crypto.randomUUID(),
            },
          },
          body: {
            expected_review_revision: job.review_revision ?? 0,
            ...(owner
              ? {
                  endpoint_owner: {
                    group_id: group.group_id,
                    device_candidate_id: selected,
                  },
                }
              : {
                  keep_connection: {
                    group_id: group.group_id,
                    connection_candidate_id: selected,
                  },
                }),
          },
        }),
      ),
    onSuccess: (result) => {
      setOpen(false);
      onResolved(result);
    },
    onSettled: () => cache.invalidateQueries({ queryKey }),
  });
  const title = owner
    ? w("确认端点设备", "Confirm endpoint device")
    : w("选择规划端接", "Choose the intended connection");
  const n = group.count.toLocaleString();
  return (
    <div className="flex flex-wrap items-start justify-between gap-3 border-b px-4 py-4">
      <div className="min-w-0 flex-1 space-y-1">
        <h3 className="break-words text-sm font-semibold">
          {group.subject_label || title}
        </h3>
        <p className="text-xs text-muted-foreground">
          {[
            group.source_context,
            w("涉及 " + n + " 条端接", n + " affected connections"),
          ]
            .filter(Boolean)
            .join(" · ")}
        </p>
        <p
          className={
            adoptionState && canDecide
              ? "text-xs text-warning"
              : "text-xs text-muted-foreground"
          }
        >
          {adoptionState && canDecide
            ? reviewLockMessage(adoptionState, w)
            : owner
              ? w(
                  "核对下方端接的两端和来源，确认后会统一关联这一组引用。",
                  "Review both ends and the source below. Confirming links all references in this group.",
                )
              : w(
                  "同一物理端口记录了多个对端。核对下方端接后，选定这一组应保留的记录。",
                  "This physical port has multiple recorded peers. Review the connections below and choose which record to keep.",
                )}
        </p>
      </div>
      {canDecide && (
        <Button
          ref={trigger}
          size="sm"
          variant="outline"
          disabled={!!adoptionState}
          onClick={() => {
            setSelected("");
            setSearch(owner ? (group.subject_label ?? "") : "");
            setOpen(true);
          }}
        >
          <Link2 className="size-4" />
          {title}
        </Button>
      )}
      <Dialog
        open={open}
        onOpenChange={(next) => {
          if (!decision.isPending) setOpen(next);
        }}
      >
        {open && (
          <DialogContent
            className="max-w-xl"
            onCloseAutoFocus={(event) => {
              if (trigger.current) {
                event.preventDefault();
                trigger.current.focus();
              }
            }}
          >
            <DialogHeader>
              <DialogTitle>{title}</DialogTitle>
              <DialogDescription>
                {owner
                  ? w(
                      "按设备名、序列号或型号查找本批资料中的设备。",
                      "Find a device in this import by name, serial number or model.",
                    )
                  : w(
                      "确认后重新检查所选端接，保留同一对端的重复来源。",
                      "Confirmation rechecks the selected pair and keeps corroborating source records.",
                    )}
              </DialogDescription>
            </DialogHeader>
            {owner && (
              <div className="relative">
                <Search className="pointer-events-none absolute left-3 top-3 size-4 text-muted-foreground" />
                <Input
                  aria-label={w("搜索端点设备", "Search endpoint devices")}
                  className="pl-9"
                  value={search}
                  onChange={(e) => {
                    setSearch(e.target.value);
                    setSelected("");
                  }}
                />
              </div>
            )}
            <ErrorNotice error={options.error || decision.error} />
            {adoptionState && (
              <p className="text-sm text-warning">
                {reviewLockMessage(adoptionState, w)}
              </p>
            )}
            <div className="max-h-72 overflow-y-auto rounded-lg border">
              <fieldset className="divide-y">
                <legend className="sr-only">{title}</legend>
                {rows.map((row) => (
                  <label
                    className="flex cursor-pointer items-center gap-3 px-3 py-2.5 hover:bg-muted/60"
                    key={row.id}
                  >
                    <input
                      type="radio"
                      name="connection-decision"
                      value={row.id}
                      checked={selected === row.id}
                      className="size-4 shrink-0 accent-primary focus-visible:outline-ring"
                      onChange={() => setSelected(row.id)}
                    />
                    <span className="min-w-0">
                      <span className="block break-all text-sm font-medium">
                        {row.title}
                      </span>
                      {row.detail && (
                        <span className="block text-xs text-muted-foreground">
                          {row.detail}
                        </span>
                      )}
                    </span>
                  </label>
                ))}
              </fieldset>
              {!rows.length && (
                <p className="p-4 text-sm text-muted-foreground">
                  {options.isFetching
                    ? w("正在查找设备…", "Finding devices…")
                    : w(
                        "当前范围内没有匹配记录。",
                        "No matching records in this scope.",
                      )}
                </p>
              )}
              {owner && options.hasNextPage && (
                <Button
                  variant="ghost"
                  size="sm"
                  className="m-2"
                  disabled={options.isFetchingNextPage}
                  onClick={() => void options.fetchNextPage()}
                >
                  {w("更多设备", "More devices")}
                </Button>
              )}
            </div>
            <DialogFooter>
              <Button
                variant="outline"
                disabled={decision.isPending}
                onClick={() => setOpen(false)}
              >
                {w("取消", "Cancel")}
              </Button>
              <Button
                disabled={
                  !selected ||
                  !canDecide ||
                  !!adoptionState ||
                  decision.isPending ||
                  !job.review_revision
                }
                onClick={() => decision.mutate()}
              >
                {decision.isPending && (
                  <Loader2 className="size-4 animate-spin" />
                )}
                {owner
                  ? w("应用到本组", "Apply to this group")
                  : w("确认保留", "Confirm and keep")}
              </Button>
            </DialogFooter>
          </DialogContent>
        )}
      </Dialog>
    </div>
  );
}
