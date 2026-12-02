import { Fragment, useDeferredValue, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Table,
  TableHeader,
  TableBody,
  TableRow,
  TableHead,
  TableCell,
} from "@keel/ui/components/table";
import { ErrorNotice } from "../admin/common";
import {
  TargetKind,
  supportsNetworkBoot,
  TargetFilters,
  type InstallationKind,
} from "./TargetKind";
import type { S } from "./ExecutionShared";

export function PxePlanningTargets({
  handoff,
  cacheKey,
  profiles,
  canEdit,
  configure,
}: {
  handoff: S["KickoffProvisionHandoff"];
  cacheKey: unknown[];
  profiles: S["ProvisionProfileOption"][];
  canEdit: boolean;
  configure: (ids?: string[]) => void;
}) {
  const { i18n } = useTranslation(),
    zh = i18n.language.startsWith("zh");
  const [search, setSearch] = useState(""),
    [kind, setKind] = useState<InstallationKind | "">(""),
    [pages, setPages] = useState<string[]>([]),
    [ids, setIds] = useState<string[]>([]);
  const term = useDeferredValue(search.trim()),
    cursor = pages.at(-1);
  const data = useQuery({
    queryKey: [
      ...cacheKey,
      "planning-roster",
      handoff.cmdb_revision_id,
      term,
      kind,
      cursor,
    ],
    queryFn: ({ signal }) =>
      api
        .GET("/cmdb/revisions/{revisionId}/assets", {
          signal,
          params: {
            path: { revisionId: handoff.cmdb_revision_id },
            query: {
              limit: 25,
              provision_targets: true,
              cursor,
              target_search: term || undefined,
              target_kind: kind || undefined,
            },
          },
        })
        .then(unwrap),
  });
  const rows = [...(data.data?.items ?? [])].sort(
      (a, b) =>
        (a.parent_asset_id ?? "").localeCompare(b.parent_asset_id ?? "") ||
        a.display_name.localeCompare(b.display_name, undefined, {
          numeric: true,
        }),
    ),
    selected = new Set(ids);
  function toggle(values: string[], on: boolean) {
    setIds((old) => {
      const next = new Set(old);
      for (const id of values) {
        if (on) next.add(id);
        else next.delete(id);
      }
      return [...next];
    });
  }
  return (
    <section className="overflow-hidden rounded-xl border bg-card">
      <header className="flex flex-wrap items-center justify-between gap-3 border-b p-4">
        <div>
          <h2 className="font-semibold">
            {zh ? "本期装机目标" : "Installation targets"}
          </h2>
          <p className="mt-1 text-sm text-muted-foreground">
            {zh ? "Kickoff 已交接" : "Received from Kickoff"} ·{" "}
            {handoff.target_count}
          </p>
        </div>
        {canEdit && (
          <Button onClick={() => configure(ids.length ? ids : undefined)}>
            {ids.length
              ? (zh ? "配置选中设备" : "Configure selection") +
                " · " +
                ids.length
              : zh
                ? "编辑装机输入"
                : "Edit installation inputs"}
          </Button>
        )}
      </header>
      <div className="border-b p-3">
        <TargetFilters
          search={search}
          kind={kind}
          onSearch={(v) => {
            setSearch(v);
            setPages([]);
          }}
          onKind={(v) => {
            setKind(v);
            setPages([]);
          }}
        />
      </div>
      <ErrorNotice error={data.error} retry={() => data.refetch()} />
      {data.isPending ? (
        <Skeleton className="h-40" />
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              {canEdit && (
                <TableHead>
                  <Checkbox
                    aria-label={zh ? "选择本页" : "Select page"}
                    checked={
                      rows.length > 0 &&
                      rows.every((a) => selected.has(a.asset_id))
                    }
                    onCheckedChange={(on) =>
                      toggle(
                        rows.map((a) => a.asset_id),
                        on === true,
                      )
                    }
                  />
                </TableHead>
              )}
              <TableHead>{zh ? "设备" : "Device"}</TableHead>
              <TableHead>{zh ? "服务器类别" : "Category"}</TableHead>
              <TableHead>{zh ? "位置" : "Placement"}</TableHead>
              <TableHead>
                {zh ? "可用装机配置" : "Compatible installation profiles"}
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((a, index) => {
              const model =
                a.model_revision_id ?? a.provision_compatible_model_revision_id;
              const match = profiles.filter(
                (p) =>
                  model &&
                  p.model_revision_ids.includes(model) &&
                  (a.asset_type !== "storage_appliance" ||
                    supportsNetworkBoot(p.boot_method)),
              );
              return (
                <Fragment key={a.asset_id}>
                  {a.asset_type === "compute_tray" &&
                    a.parent_asset_id &&
                    rows[index - 1]?.parent_asset_id !== a.parent_asset_id && (
                      <TableRow className="bg-muted/40">
                        <TableCell colSpan={canEdit ? 5 : 4}>
                          <Button
                            variant="link"
                            size="sm"
                            className="h-auto p-0"
                            title={a.parent_asset_id}
                            onClick={() => {
                              setKind("computeTray");
                              setSearch(a.parent_asset_id!);
                              setPages([]);
                            }}
                          >
                            {zh ? "查看同柜托盘" : "View sibling trays"} ·{" "}
                            {a.source_details?.rack_name ??
                              a.parent_asset_id.slice(0, 8)}
                          </Button>
                        </TableCell>
                      </TableRow>
                    )}
                  <TableRow
                    data-state={
                      selected.has(a.asset_id) ? "selected" : undefined
                    }
                  >
                    {canEdit && (
                      <TableCell>
                        <Checkbox
                          aria-label={a.display_name}
                          checked={selected.has(a.asset_id)}
                          onCheckedChange={(on) =>
                            toggle([a.asset_id], on === true)
                          }
                        />
                      </TableCell>
                    )}
                    <TableCell>
                      <p className="font-medium">{a.display_name}</p>
                      <span className="text-xs text-muted-foreground">
                        {a.model_name}
                      </span>
                    </TableCell>
                    <TableCell>
                      <TargetKind
                        assetType={a.asset_type}
                        role={a.device_role}
                        expectedGPUCount={a.provision_expected_gpu_count}
                      />
                    </TableCell>
                    <TableCell>
                      {[
                        a.locations
                          ?.map((l) => l.rack_name + " · U" + l.u_start)
                          .join(" / ") || a.source_details?.rack_name,
                        a.assembly_template_path,
                      ]
                        .filter(Boolean)
                        .join(" · ") || "—"}
                    </TableCell>
                    <TableCell>
                      {match
                        .map((p) =>
                          [p.name, p.architecture].filter(Boolean).join(" · "),
                        )
                        .join(" / ") ||
                        (zh ? "尚无匹配配置" : "No matching profile")}
                    </TableCell>
                  </TableRow>
                </Fragment>
              );
            })}
          </TableBody>
        </Table>
      )}
      {!data.isPending && !data.error && !rows.length && (
        <p className="p-6 text-sm text-muted-foreground">
          {zh ? "没有符合条件的目标" : "No matching targets"}
        </p>
      )}
      {(pages.length > 0 || data.data?.next_cursor) && (
        <footer className="flex justify-end gap-2 border-t p-2">
          <Button
            size="sm"
            variant="outline"
            disabled={!pages.length}
            onClick={() => setPages((p) => p.slice(0, -1))}
          >
            {zh ? "上一页" : "Previous"}
          </Button>
          <Button
            size="sm"
            variant="outline"
            disabled={!data.data?.next_cursor}
            onClick={() => setPages([...pages, data.data!.next_cursor!])}
          >
            {zh ? "下一页" : "Next"}
          </Button>
        </footer>
      )}
    </section>
  );
}
