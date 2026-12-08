import { useRef, useState } from "react";
import { useMutation } from "@tanstack/react-query";
import { ArrowUpRight, CheckCircle2, ClipboardCheck } from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Checkbox } from "@keel/ui/components/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@keel/ui/components/dialog";
import { Skeleton } from "@keel/ui/components/skeleton";
import { Link } from "@/routing";
import { DateValue, ErrorNotice } from "../admin/common";
import { newPlanningID } from "../kickoff/interactive-api";
import { useProvisionDeliveries } from "./Execution";
import { phaseLabel } from "./WorkbenchControls";
import { executeHeaders, State } from "./ExecutionShared";
import type { Batch, S, Scope, Target, Words } from "./ExecutionShared";
import { isSimulation, pendingDeliveryIdentity } from "./AlignmentModel";

const eligible = (target: Target) =>
  target.state === "installed" &&
  target.baseline?.state === "recorded" &&
  !pendingDeliveryIdentity(target.baseline) &&
  !target.delivered_revision_id &&
  !isSimulation(target);

function deliveryStatus(target: Target) {
  if (target.delivered_revision_id) return "delivered";
  if (target.state !== "installed") return target.state;
  return target.baseline?.state ?? "noBaseline";
}

type Review = { key: string; batchID: string; targets: Target[] };

export function AlignmentDelivery({
  scope,
  cacheKey,
  batch,
  targets,
  run,
  loading,
  refresh,
  w,
}: {
  scope: Scope;
  cacheKey: unknown[];
  batch?: Batch;
  targets: Target[];
  run?: S["ProvisionImplementationRun"];
  loading: boolean;
  refresh: () => void;
  w: Words;
}) {
  const canApprove = scope.permissions.includes("provision.approve");
  const deliveries = useProvisionDeliveries(cacheKey);
  const [ids, setIDs] = useState<string[]>([]);
  const [review, setReview] = useState<Review>();
  const requestKeys = useRef(new Map<string, string>());
  const [published, setPublished] = useState<S["ProvisionDelivery"]>();
  const didDeliver = (target: Target) =>
    !isSimulation(target) &&
    (target.delivered_revision_id ||
      published?.asset_ids.includes(target.asset_id));
  const runTargets = new Map(run?.targets?.map((t) => [t.target_id, t]));
  const canDeliver = (target: Target) =>
    run
      ? run.through_stage === "post" &&
        runTargets.get(target.target_id)?.state === "completed" &&
        runTargets.get(target.target_id)?.registration_state === "recorded" &&
        !isSimulation(target)
      : eligible(target);
  const candidates = targets.filter(
    (target) => canDeliver(target) && !didDeliver(target),
  );
  const selected = candidates.filter((target) =>
    ids.includes(target.target_id),
  );
  const priorCount = targets.filter(didDeliver).length;
  const waiting = targets.filter(
    (target) =>
      !isSimulation(target) && !didDeliver(target) && !canDeliver(target),
  );
  const publish = useMutation({
    mutationFn: (input: Review) =>
      api
        .POST("/provision/deliveries", {
          params: { header: executeHeaders(input.key) },
          body: {
            batch_id: input.batchID,
            implementation_run_id: run?.run_id,
            target_ids: input.targets.map((item) => item.target_id).sort(),
          },
        })
        .then(unwrap),
    onSuccess: (delivery) => {
      setReview(undefined);
      setIDs([]);
      setPublished(delivery);
      refresh();
    },
  });
  const history = deliveries.data?.pages.flatMap((page) => page.items) ?? [];
  const simulatedAssets = new Set(
    targets.filter(isSimulation).map((target) => target.asset_id),
  );
  const shown =
    published &&
    !history.some((item) => item.delivery_id === published.delivery_id)
      ? [published, ...history]
      : history;
  const selectedAll =
    candidates.length > 0 && selected.length === candidates.length;

  return (
    <div className="space-y-4" id="alignment-delivery">
      <div className="grid min-w-0 items-start gap-3 lg:grid-cols-[minmax(0,1.25fr)_minmax(0,1fr)]">
        <section
          aria-labelledby="delivery-review"
          className="min-w-0 overflow-hidden rounded-lg border bg-card"
        >
          <header className="flex items-center gap-2 border-b px-4 py-3">
            <ClipboardCheck className="size-4 shrink-0 text-primary" />
            <h2 id="delivery-review" className="font-semibold">
              {w("交付审核", "Delivery review")}
            </h2>
          </header>
          {loading ? (
            <Skeleton className="m-4 h-24" />
          ) : !batch ? (
            <p className="p-4 text-sm text-muted-foreground">
              {w(
                "选择装机批次以核对交付范围。",
                "Select an installation batch to review the delivery scope.",
              )}
            </p>
          ) : (
            <div className="space-y-4 p-4">
              <dl className="grid grid-cols-3 gap-2 rounded-md bg-muted/40 p-3 text-sm">
                <div>
                  <dt className="text-muted-foreground">
                    {w("可交付", "Eligible")}
                  </dt>
                  <dd className="mt-1 font-semibold tabular-nums">
                    {candidates.length}
                  </dd>
                </div>
                <div>
                  <dt className="text-muted-foreground">
                    {w("已交付", "Delivered")}
                  </dt>
                  <dd className="mt-1 font-semibold tabular-nums">
                    {priorCount}
                  </dd>
                </div>
                <div>
                  <dt className="text-muted-foreground">
                    {w("尚未具备条件", "Awaiting eligibility")}
                  </dt>
                  <dd className="mt-1 font-semibold tabular-nums">
                    {waiting.length}
                  </dd>
                </div>
              </dl>
              {!canApprove && (
                <p className="text-sm text-muted-foreground">
                  {w(
                    "发布交付需要 Provision 审核权限。",
                    "Publishing a delivery requires Provision approval access.",
                  )}
                </p>
              )}
              {published && (
                <p
                  role="status"
                  className="flex items-start gap-2 rounded-md border p-3 text-sm"
                >
                  <CheckCircle2 className="mt-0.5 size-4 shrink-0 text-success" />
                  <span>
                    {w("已交付", "Delivered")} {published.asset_ids.length}{" "}
                    {w("台设备", "devices")}
                  </span>
                </p>
              )}
              {candidates.length ? (
                <>
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <h3 className="text-sm font-semibold">
                      {w(
                        "已记录正式工程事实的设备",
                        "Devices with recorded engineering facts",
                      )}
                    </h3>
                    {canApprove && (
                      <Button
                        variant="outline"
                        size="sm"
                        onClick={() =>
                          setIDs(
                            selectedAll
                              ? []
                              : candidates.map((item) => item.target_id),
                          )
                        }
                      >
                        {selectedAll
                          ? w("清除选择", "Clear selection")
                          : w("选择可交付设备", "Select eligible devices")}
                      </Button>
                    )}
                  </div>
                  <ul className="max-h-56 divide-y overflow-y-auto rounded-md border">
                    {candidates.map((target) => (
                      <li
                        key={target.target_id}
                        className="flex items-center gap-2 px-3 py-2 text-sm"
                      >
                        {canApprove && (
                          <Checkbox
                            id={"delivery-" + target.target_id}
                            checked={ids.includes(target.target_id)}
                            onCheckedChange={(checked) =>
                              setIDs((previous) =>
                                checked === true
                                  ? [...previous, target.target_id]
                                  : previous.filter(
                                      (id) => id !== target.target_id,
                                    ),
                              )
                            }
                          />
                        )}
                        {canApprove ? (
                          <label
                            className="cursor-pointer break-words"
                            htmlFor={"delivery-" + target.target_id}
                          >
                            {target.display_name}
                          </label>
                        ) : (
                          <span>{target.display_name}</span>
                        )}
                      </li>
                    ))}
                  </ul>
                  {canApprove && (
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <span className="text-sm text-muted-foreground">
                        {selected.length} / {candidates.length}{" "}
                        {w("台已选", "devices selected")}
                      </span>
                      <Button
                        size="sm"
                        disabled={!selected.length}
                        onClick={() => {
                          publish.reset();
                          const identity = selected
                            .map((item) => item.target_id)
                            .sort()
                            .join(",");
                          const key =
                            requestKeys.current.get(identity) ??
                            newPlanningID();
                          requestKeys.current.set(identity, key);
                          setReview({
                            key,
                            batchID: batch.batch_id,
                            targets: selected,
                          });
                        }}
                      >
                        {w("审核所选交付", "Review selected delivery")}
                      </Button>
                    </div>
                  )}
                </>
              ) : (
                <p className="text-sm text-muted-foreground">
                  {w(
                    "当前批次没有待发布的合格设备。",
                    "This batch has no eligible devices awaiting publication.",
                  )}
                </p>
              )}
              {!!waiting.length && (
                <details className="rounded-md border px-3 py-2 text-sm">
                  <summary className="cursor-pointer font-medium">
                    {w("未交付原因", "Reasons devices are awaiting delivery")} ·{" "}
                    {waiting.length}
                  </summary>
                  <ul className="mt-2 max-h-56 divide-y overflow-y-auto">
                    {waiting.map((target) => (
                      <li
                        key={target.target_id}
                        className="flex flex-wrap items-center justify-between gap-2 py-2"
                      >
                        <span className="break-words">
                          {target.display_name}
                        </span>
                        {isSimulation(target) ? (
                          <Badge variant="outline">
                            {w("模拟", "Simulated")}
                          </Badge>
                        ) : run ? (
                          <span className="text-xs text-muted-foreground">
                            {runTargets.get(target.target_id)
                              ?.registration_message ||
                              phaseLabel(
                                runTargets.get(target.target_id)
                                  ?.registration_state ??
                                  runTargets.get(target.target_id)?.state ??
                                  "pending",
                                w,
                              )}
                          </span>
                        ) : pendingDeliveryIdentity(target.baseline) &&
                          !target.delivered_revision_id ? (
                          <span className="text-xs text-muted-foreground">
                            {w(
                              "设备身份待核对",
                              "Device identity needs review",
                            )}
                          </span>
                        ) : (
                          <State value={deliveryStatus(target)} w={w} />
                        )}
                      </li>
                    ))}
                  </ul>
                </details>
              )}
            </div>
          )}
        </section>

        <section
          aria-labelledby="delivery-history"
          className="min-w-0 overflow-hidden rounded-lg border bg-card"
        >
          <header className="border-b px-4 py-3">
            <h2 id="delivery-history" className="font-semibold">
              {w("项目正式交付记录", "Published project deliveries")}
            </h2>
          </header>
          <div className="space-y-3 px-4 py-3">
            <ErrorNotice
              error={deliveries.error}
              retry={() => deliveries.refetch()}
            />
            {deliveries.isPending && !shown.length && (
              <Skeleton className="h-12" />
            )}
            {deliveries.isSuccess && !shown.length && (
              <p className="text-sm text-muted-foreground">
                {w(
                  "暂无正式交付。",
                  "No formal deliveries have been published.",
                )}
              </p>
            )}
            <ul className="divide-y">
              {shown.map((item) => (
                <li
                  key={item.delivery_id}
                  className="space-y-2 py-3 first:pt-0"
                >
                  <div className="flex flex-wrap items-center gap-2 text-sm">
                    <strong className="tabular-nums">
                      {item.asset_ids.length} / {item.planned_target_count}{" "}
                      {w("台设备", "devices")}
                    </strong>
                    {item.batch_id === batch?.batch_id &&
                      item.asset_ids.some((id) => simulatedAssets.has(id)) && (
                        <Badge variant="outline">
                          {w("包含模拟设备", "Includes simulated devices")}
                        </Badge>
                      )}
                    {item.asset_ids.length < item.planned_target_count && (
                      <Badge variant="outline">
                        {w("部分交付", "Partial delivery")}
                      </Badge>
                    )}
                    <span className="text-muted-foreground">
                      <DateValue value={item.delivered_at} />
                    </span>
                  </div>
                  {scope.permissions.includes("topology.read") && (
                    <Button variant="outline" size="sm" asChild>
                      <Link
                        to={
                          "/topology/global?" +
                          new URLSearchParams({
                            stage: "installed",
                            provision_delivery_id: item.delivery_id,
                            revision: item.cmdb_revision_id,
                          }).toString()
                        }
                      >
                        {w("查看实装拓扑", "View installed topology")}{" "}
                        <ArrowUpRight />
                      </Link>
                    </Button>
                  )}
                </li>
              ))}
            </ul>
            {deliveries.hasNextPage && (
              <Button
                variant="ghost"
                size="sm"
                onClick={() => void deliveries.fetchNextPage()}
                disabled={deliveries.isFetchingNextPage}
              >
                {w("更多交付记录", "More deliveries")}
              </Button>
            )}
          </div>
        </section>
      </div>

      <Dialog
        open={!!review}
        onOpenChange={(open) => {
          if (!open && !publish.isPending) setReview(undefined);
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {w("确认正式交付", "Confirm formal delivery")}
            </DialogTitle>
            <DialogDescription>
              {w(
                "交付所选设备后，可在 Topology 查看实装结果。",
                "After delivery, the selected devices can be viewed in the installed topology.",
              )}
            </DialogDescription>
          </DialogHeader>
          {review && (
            <>
              <p className="text-sm font-medium">
                {review.targets.length} / {batch?.target_count}{" "}
                {w("台设备", "devices")}
              </p>
              <ul className="max-h-44 divide-y overflow-y-auto rounded-md border px-3 text-sm">
                {review.targets.map((item) => (
                  <li key={item.target_id} className="break-words py-2">
                    {item.display_name}
                  </li>
                ))}
              </ul>
            </>
          )}
          <ErrorNotice error={publish.error} />
          <DialogFooter>
            <Button
              variant="outline"
              disabled={publish.isPending}
              onClick={() => setReview(undefined)}
            >
              {w("返回审核", "Back to review")}
            </Button>
            <Button
              disabled={!review || publish.isPending}
              onClick={() => {
                if (review) publish.mutate(review);
              }}
            >
              {publish.isPending
                ? w("发布中", "Publishing")
                : w("发布交付", "Publish delivery")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
