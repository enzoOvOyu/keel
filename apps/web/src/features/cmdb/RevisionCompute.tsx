import { useState } from "react";
import { useInfiniteQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { GitBranch } from "lucide-react";
import { api, unwrap } from "@keel/api-client/index";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Skeleton } from "@keel/ui/components/skeleton";
import { ErrorNotice } from "../admin/common";
import { useCatalogScope } from "./catalog-api";

type Section =
  "compute_units" | "compute_planes" | "compute_members" | "compute_trace";

export function useComputeFacts(
  revisionId: string,
  section: Section,
  enabled: boolean,
  selector: { unit?: string; asset?: string } = {},
) {
  const scope = useCatalogScope();
  return useInfiniteQuery({
    queryKey: ["cmdb", ...scope, revisionId, section, selector],
    enabled,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ pageParam, signal }) =>
      unwrap(
        await api.GET("/cmdb/revisions/{revisionId}/engineering", {
          signal,
          params: {
            path: { revisionId },
            query: {
              section,
              asset_id: selector.asset,
              compute_unit_id: selector.unit,
              cursor: pageParam,
              limit: 40,
            },
          },
        }),
      ),
    getNextPageParam: (page) => page.next_cursor ?? undefined,
    retry: false,
  });
}

export function RevisionCompute({ revisionId }: { revisionId: string }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);
  const [unit, setUnit] = useState<string>();
  const [asset, setAsset] = useState<string>();
  const units = useComputeFacts(revisionId, "compute_units", open);
  const planes = useComputeFacts(revisionId, "compute_planes", open);
  const members = useComputeFacts(
    revisionId,
    "compute_members",
    open && !!unit,
    { unit },
  );
  const trace = useComputeFacts(revisionId, "compute_trace", open && !!asset, {
    asset,
  });
  const unitRows =
    units.data?.pages.flatMap((p) =>
      p.section === "compute_units" ? p.items : [],
    ) ?? [];
  const planeRows =
    planes.data?.pages.flatMap((p) =>
      p.section === "compute_planes" ? p.items : [],
    ) ?? [];
  const memberRows =
    members.data?.pages.flatMap((p) =>
      p.section === "compute_members" ? p.items : [],
    ) ?? [];
  const hopOrder = { access: 0, leaf_spine: 1, spine_core: 2 };
  const traceRows = (
    trace.data?.pages.flatMap((p) =>
      p.section === "compute_trace" ? p.items : [],
    ) ?? []
  ).sort(
    (a, b) =>
      hopOrder[a.hop] - hopOrder[b.hop] ||
      (a.connection.planning_plane ?? "").localeCompare(
        b.connection.planning_plane ?? "",
      ) ||
      (a.connection.endpoint_a_name ?? "").localeCompare(
        b.connection.endpoint_a_name ?? "",
        undefined,
        { numeric: true },
      ),
  );

  const more = (query: ReturnType<typeof useComputeFacts>) =>
    query.hasNextPage && (
      <Button
        variant="outline"
        size="sm"
        disabled={query.isFetchingNextPage}
        onClick={() => void query.fetchNextPage()}
      >
        {t("cm.next")}
      </Button>
    );

  return (
    <div className="border-t pt-3">
      <Button
        variant="ghost"
        className="-ml-3"
        aria-expanded={open}
        aria-controls="revision-compute"
        onClick={() => setOpen(!open)}
      >
        <GitBranch className="size-4" />
        {t("cmr.compute.title")}
      </Button>
      {open && (
        <div id="revision-compute" className="mt-3 space-y-5 text-sm">
          <ErrorNotice error={units.error} retry={() => void units.refetch()} />
          <ErrorNotice
            error={planes.error}
            retry={() => void planes.refetch()}
          />
          {units.isPending || planes.isPending ? (
            <Skeleton className="h-16" />
          ) : (
            <div className="grid items-start gap-5 xl:grid-cols-2">
              <section className="space-y-2">
                <h3 className="font-semibold">{t("cmr.compute.units")}</h3>
                {unitRows.length === 0 && (
                  <p className="text-muted-foreground">
                    {t("cmr.compute.noUnits")}
                  </p>
                )}
                <ul className="divide-y">
                  {unitRows.map((row) => (
                    <li key={row.unit_id}>
                      <button
                        type="button"
                        aria-pressed={unit === row.unit_id}
                        onClick={() => {
                          setUnit(row.unit_id);
                          setAsset(undefined);
                        }}
                        className="flex w-full items-center justify-between gap-3 rounded px-2 py-2 text-left hover:bg-accent/60 focus-visible:ring-2 focus-visible:ring-ring aria-pressed:bg-accent"
                      >
                        <span className="min-w-0">
                          <span className="block truncate font-medium">
                            {row.unit_key}
                          </span>
                          <span className="block truncate text-xs text-muted-foreground">
                            {[row.compute_pod, row.network_group]
                              .filter(Boolean)
                              .join(" · ")}
                          </span>
                        </span>
                        <span className="shrink-0 tabular-nums text-muted-foreground">
                          {row.node_count}
                          {row.reference_nodes
                            ? ` / ${row.reference_nodes}`
                            : ""}{" "}
                          {t("cmr.compute.nodes")}
                          {row.gpu_count != null && ` · ${row.gpu_count} GPU`}
                        </span>
                      </button>
                    </li>
                  ))}
                </ul>
                {more(units)}
              </section>
              <section className="space-y-2">
                <h3 className="font-semibold">{t("cmr.compute.planes")}</h3>
                {planeRows.length === 0 && (
                  <p className="text-muted-foreground">
                    {t("cmr.compute.noPlanes")}
                  </p>
                )}
                <ul className="divide-y">
                  {planeRows.map((row) => (
                    <li key={row.plane_id} className="space-y-1 py-2">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="font-medium">
                          {[row.network_group, row.plane]
                            .filter(Boolean)
                            .join(" · ")}
                        </span>
                        <Badge variant="secondary">
                          {t("cmr.compute." + row.isolation)}
                        </Badge>
                        <span className="ml-auto tabular-nums text-muted-foreground">
                          {t("cmr.compute.counts", {
                            links: row.connection_count,
                            switches: row.switch_count,
                          })}
                        </span>
                      </div>
                      {(row.shared_switch_count > 0 ||
                        row.shared_rack_count > 0 ||
                        row.shared_domain_count > 0) && (
                        <div className="text-xs text-muted-foreground">
                          {t("cmr.compute.sharedCounts", {
                            switches: row.shared_switch_count,
                            racks: row.shared_rack_count,
                            domains: row.shared_domain_count,
                          })}
                        </div>
                      )}
                      {row.shared_host_nic_count > 0 && (
                        <div className="text-xs text-muted-foreground">
                          {t("cmr.compute.hostNicMapping", {
                            count: row.shared_host_nic_count,
                          })}
                        </div>
                      )}
                      {row.unknown_domain_switch_count > 0 &&
                        row.plane !== "compute" && (
                          <div className="text-xs text-muted-foreground">
                            {t("cmr.compute.unknownDomains", {
                              count: row.unknown_domain_switch_count,
                            })}
                          </div>
                        )}
                    </li>
                  ))}
                </ul>
                {more(planes)}
              </section>
            </div>
          )}
          {unit && (
            <section className="space-y-2 border-t pt-3">
              <h3 className="font-semibold">{t("cmr.compute.members")}</h3>
              <ErrorNotice
                error={members.error}
                retry={() => void members.refetch()}
              />
              {members.isPending && <Skeleton className="h-16" />}
              <ul className="grid max-h-72 grid-cols-1 gap-x-5 overflow-auto md:grid-cols-2">
                {memberRows.map((row) => {
                  const f = row.facility;
                  const detail = [
                    f.rack_name,
                    f.u_start == null
                      ? undefined
                      : `U${f.u_start} · ${f.u_height}U`,
                    row.gpu_count == null ? undefined : `${row.gpu_count} GPU`,
                    row.planning_power_w == null
                      ? undefined
                      : `${row.planning_power_w / 1000} kW`,
                    f.pdu_asset_ids.length
                      ? `${f.pdu_asset_ids.length} PDU`
                      : undefined,
                    ...f.power_zones,
                    ...f.cooling_zones,
                  ]
                    .filter(Boolean)
                    .join(" · ");
                  return (
                    <li key={row.asset_id}>
                      <button
                        type="button"
                        aria-pressed={asset === row.asset_id}
                        disabled={row.asset_type === "rack_scale_system"}
                        onClick={() => setAsset(row.asset_id)}
                        className="flex w-full items-center justify-between gap-3 rounded px-2 py-2 text-left hover:bg-accent/60 focus-visible:ring-2 focus-visible:ring-ring aria-pressed:bg-accent disabled:cursor-default"
                      >
                        <span className="truncate font-medium">
                          {row.display_name}
                        </span>
                        <span className="text-right text-xs text-muted-foreground">
                          {detail || "—"}
                        </span>
                      </button>
                    </li>
                  );
                })}
              </ul>
              {more(members)}
            </section>
          )}
          {asset && (
            <section className="space-y-2 border-t pt-3">
              <h3 className="font-semibold">{t("cmr.compute.trace")}</h3>
              <ErrorNotice
                error={trace.error}
                retry={() => void trace.refetch()}
              />
              {trace.isPending ? (
                <Skeleton className="h-16" />
              ) : (
                !traceRows.length &&
                !trace.error && (
                  <p className="text-muted-foreground">
                    {t("cmr.compute.noTrace")}
                  </p>
                )
              )}
              <ul className="max-h-96 divide-y overflow-auto">
                {traceRows.map(({ hop, cable_length_mm, connection: link }) => (
                  <li
                    key={link.connection_id}
                    className="grid gap-1 py-2 md:grid-cols-[8rem_minmax(0,1fr)_auto]"
                  >
                    <span className="text-muted-foreground">
                      {t("cmr.compute." + hop)} ·{" "}
                      {link.planning_plane || "compute"}
                    </span>
                    <span className="break-words font-medium">
                      {link.asset_a_name}{" "}
                      {link.endpoint_a_name || link.physical_port_a_id} ↔{" "}
                      {link.asset_b_name}{" "}
                      {link.endpoint_b_name || link.physical_port_b_id}
                    </span>
                    <span className="text-xs text-muted-foreground">
                      {[
                        link.planning_rail && `Rail ${link.planning_rail}`,
                        cable_length_mm != null &&
                          `${cable_length_mm / 1000} m`,
                        link.planning_line_rate_bps &&
                          `${link.planning_line_rate_bps / 1e9} Gbps`,
                        link.planning_endpoint_a_affinity &&
                          `${t(link.planning_endpoint_a_affinity.gpu_label_basis === "reference_index" ? "cmr.compute.gpuReference" : "cmr.compute.gpuSlot")} ${link.planning_endpoint_a_affinity.gpu_slot} · ${link.planning_endpoint_a_affinity.nic_label}`,
                      ]
                        .filter(Boolean)
                        .join(" · ")}
                    </span>
                  </li>
                ))}
              </ul>
              {more(trace)}
            </section>
          )}
        </div>
      )}
    </div>
  );
}
