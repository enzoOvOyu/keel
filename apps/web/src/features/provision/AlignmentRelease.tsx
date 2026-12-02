import { useState } from "react";
import { useQuery, useMutation } from "@tanstack/react-query";
import { api, csrfHeaders, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { DateValue, ErrorNotice } from "../admin/common";
import type { Scope, Words } from "./ExecutionShared";

export function AlignmentRelease({
  scope,
  batch,
  revision,
  current,
  refresh,
  w,
}: {
  scope: Scope;
  batch: string;
  revision: string;
  current: string;
  refresh: () => void;
  w: Words;
}) {
  const [open, setOpen] = useState(false);
  const releases = useQuery({
    queryKey: [
      "provision",
      "alignment-releases",
      scope.project,
      scope.deployment,
      revision,
    ],
    enabled: open,
    staleTime: 0,
    queryFn: ({ signal }) =>
      api
        .GET("/kickoff/scenarios/{scenarioKey}/releases", {
          signal,
          params: {
            path: { scenarioKey: "provisioning" },
            query: {
              project_id: scope.project,
              deployment_id: scope.deployment,
              cmdb_revision_id: revision,
              limit: 1,
            },
          },
        })
        .then(unwrap),
  });
  const latest = releases.data?.items[0];
  const adopt = useMutation({
    mutationFn: (release_id: string) =>
      api
        .PUT("/provision/batches/{batch_id}/alignment-release", {
          params: { path: { batch_id: batch }, header: csrfHeaders() },
          body: { release_id },
        })
        .then(unwrap),
    onSuccess: refresh,
  });
  return (
    <div className="text-sm">
      <Button
        size="sm"
        variant="outline"
        onClick={() => setOpen(!open)}
        aria-expanded={open}
      >
        {w("更新批次方案", "Update batch plan")}
      </Button>
      {open && (
        <section className="mt-2 space-y-2 rounded-md border p-3">
          <ErrorNotice error={releases.error || adopt.error} />
          {releases.isPending ? (
            w("读取发布方案…", "Loading release…")
          ) : latest?.cmdb_revision_id !== revision ? (
            w(
              "当前规划没有可采用的新装机发布。",
              "No applicable installation release for this planning revision.",
            )
          ) : latest.release_id === current ? (
            w("已采用最新发布方案", "Using latest released plan")
          ) : (
            <>
              <div>
                {w("最新装机发布", "Latest installation release")} ·{" "}
                <DateValue value={latest.created_at} />
              </div>
              <Button
                size="sm"
                disabled={adopt.isPending}
                onClick={() => adopt.mutate(latest.release_id)}
              >
                {w("采用到本批次", "Apply to this batch")}
              </Button>
            </>
          )}
          {adopt.data != null && (
            <p role="status">
              {w("已更新设备", "Updated targets")} · {adopt.data}
            </p>
          )}
        </section>
      )}
    </div>
  );
}
