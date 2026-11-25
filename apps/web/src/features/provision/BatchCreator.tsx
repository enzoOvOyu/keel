import { useMemo, useState } from "react";
import { useInfiniteQuery, useMutation, useQuery } from "@tanstack/react-query";
import { ArrowUpRight } from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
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
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@keel/ui/components/sheet";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@keel/ui/components/table";
import { Link } from "@/routing";
import { ErrorNotice } from "../admin/common";
import { newPlanningID } from "../kickoff/interactive-api";
import { executeHeaders, short } from "./ExecutionShared";
import type { Manifest, Words } from "./ExecutionShared";
import { PlanTargetKind } from "./TargetKind";
export function BatchCreator({
  w,
  cacheKey,
  close,
  complete,
  releaseID,
  preparationHref = "/provision/pxe?prepare=1",
}: {
  w: Words;
  cacheKey: unknown[];
  close: () => void;
  complete: (id: string) => void;
  releaseID?: string;
  preparationHref?: string;
}) {
  const [ids, setIDs] = useState<string[]>([]);
  const [confirm, setConfirm] = useState(false);
  const [requestKey, setRequestKey] = useState("");
  const workspace = useQuery({
    queryKey: [...cacheKey, "workspace", releaseID],
    queryFn: ({ signal }) =>
      api
        .GET("/provision/workspace", {
          signal,
          params: { query: { release_id: releaseID } },
        })
        .then(unwrap),
  });
  const manifest: Manifest | null | undefined = releaseID
    ? workspace.data?.selected_manifest
    : workspace.data?.latest_manifest;
  const targets = useInfiniteQuery({
    queryKey: [...cacheKey, "batch-create-targets", manifest?.manifest_id],
    enabled: !!manifest?.confirmed_at,
    initialPageParam: undefined as string | undefined,
    queryFn: ({ signal, pageParam }) =>
      api
        .GET("/provision/preflight", {
          signal,
          params: {
            query: {
              release_id: manifest!.release_id,
              cmdb_revision_id: manifest!.cmdb_revision_id,
              limit: 25,
              cursor: pageParam,
            },
          },
        })
        .then(unwrap),
    getNextPageParam: (data) => data.next_cursor ?? undefined,
  });
  const records = targets.data?.pages.flatMap((page) => page.items) ?? [];
  const chosen = useMemo(() => new Set(ids), [ids]);
  const create = useMutation({
    mutationFn: () =>
      api
        .POST("/provision/batches", {
          params: { header: executeHeaders(requestKey) },
          body: { manifest_id: manifest!.manifest_id, asset_ids: ids },
        })
        .then(unwrap),
    onSuccess: (batch) => complete(batch.batch_id),
  });
  return (
    <>
      <Sheet
        open
        onOpenChange={(open) => {
          if (!open && !create.isPending) close();
        }}
      >
        <SheetContent className="w-full overflow-y-auto sm:max-w-2xl">
          <SheetHeader className="border-b">
            <SheetTitle>
              {w("创建装机批次", "Create installation batch")}
            </SheetTitle>
            <SheetDescription>
              {w(
                "从已确认的固定清单选择本批设备。",
                "Select targets from the confirmed, pinned manifest.",
              )}
            </SheetDescription>
          </SheetHeader>
          <div className="space-y-4 px-4 pb-6">
            <ErrorNotice
              error={workspace.error}
              retry={() => workspace.refetch()}
            />
            <ErrorNotice
              error={targets.error}
              retry={() => targets.refetch()}
            />
            {workspace.isPending ||
            (manifest?.confirmed_at && targets.isPending) ? (
              <Skeleton className="h-40" />
            ) : !manifest?.confirmed_at ? (
              <Button variant="link" asChild>
                <Link to={preparationHref}>
                  {w(
                    "先确认装机清单",
                    "Confirm the installation manifest first",
                  )}{" "}
                  <ArrowUpRight />
                </Link>
              </Button>
            ) : (
              <>
                <p className="text-sm text-muted-foreground">
                  {w("规划版本", "Planning revision")} ·{" "}
                  {short(manifest.cmdb_revision_id)}
                </p>
                <div className="max-h-[50vh] overflow-auto rounded-lg border">
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead className="w-10">
                          <span className="sr-only">{w("选择", "Select")}</span>
                        </TableHead>
                        <TableHead>{w("设备", "Device")}</TableHead>
                        <TableHead>{w("启动方式", "Boot method")}</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {records.map((target) => (
                        <TableRow key={target.asset_id}>
                          <TableCell>
                            <Checkbox
                              aria-label={target.display_name}
                              checked={chosen.has(target.asset_id)}
                              disabled={
                                ids.length >= 200 &&
                                !chosen.has(target.asset_id)
                              }
                              onCheckedChange={(checked) =>
                                setIDs((old) =>
                                  checked
                                    ? [...old, target.asset_id]
                                    : old.filter(
                                        (id) => id !== target.asset_id,
                                      ),
                                )
                              }
                            />
                          </TableCell>
                          <TableCell>
                            <div className="space-y-1">
                              <p>{target.display_name}</p>
                              <PlanTargetKind target={target} />
                            </div>
                          </TableCell>
                          <TableCell>{target.boot_method}</TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                </div>
                {targets.hasNextPage && (
                  <Button
                    variant="outline"
                    disabled={targets.isFetchingNextPage}
                    onClick={() => void targets.fetchNextPage()}
                  >
                    {w("加载更多设备", "Load more devices")}
                  </Button>
                )}
                <div className="flex justify-end">
                  <Button
                    disabled={!ids.length}
                    onClick={() => {
                      create.reset();
                      setRequestKey(newPlanningID());
                      setConfirm(true);
                    }}
                  >
                    {w("确认目标", "Review targets")} · {ids.length}
                  </Button>
                </div>
              </>
            )}
          </div>
        </SheetContent>
      </Sheet>
      <Dialog
        open={confirm}
        onOpenChange={(open) => {
          if (!create.isPending) setConfirm(open);
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>
              {w("确认创建批次", "Confirm installation batch")}
            </DialogTitle>
            <DialogDescription>
              {w(
                "将以下设备加入批次。此操作只保存装机目标。",
                "Save the following installation targets to the batch.",
              )}
            </DialogDescription>
          </DialogHeader>
          <ul className="max-h-44 space-y-1 overflow-auto text-sm">
            {records
              .filter((item) => chosen.has(item.asset_id))
              .map((item) => (
                <li key={item.asset_id}>{item.display_name}</li>
              ))}
          </ul>
          <ErrorNotice error={create.error} />
          <DialogFooter>
            <Button
              variant="outline"
              disabled={create.isPending}
              onClick={() => setConfirm(false)}
            >
              {w("返回", "Back")}
            </Button>
            <Button
              disabled={
                create.isPending || !manifest?.confirmed_at || !ids.length
              }
              onClick={() => create.mutate()}
            >
              {w("创建批次", "Create batch")}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  );
}
