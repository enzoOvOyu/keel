import { useState, useMemo, useEffect } from "react";
import { useInfiniteQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@keel/ui/components/table";
import { ErrorNotice } from "../admin/common";
import { Choice, Modes, Heading, CableTable, type SetView } from "./shared";
import type { TopologyQuery } from "./LiveWorkspace";
import { liveSnapshot } from "./live-data";
export function LiveMatrix({
  query,
  cacheKey,
  set,
  member,
  inspect,
}: {
  query: TopologyQuery;
  cacheKey: unknown[];
  set: SetView;
  member: string;
  inspect: (id: string) => void;
}) {
  const { t } = useTranslation();
  const [axes, setAxes] = useState<
    "server_switch" | "leaf_spine" | "rack_leaf" | "port_pair"
  >("server_switch");
  const [rowPage, setRowPage] = useState(0),
    [colPage, setColPage] = useState(0);
  const matrix = useInfiniteQuery({
    queryKey: [...cacheKey, "matrix", axes],
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ signal, pageParam }) =>
      unwrap(
        await api.GET("/topology/matrix", {
          params: { query: { ...query, axes, cursor: pageParam } },
          signal,
        }),
      ),
    getNextPageParam: (p) =>
      p.has_more ? (p.next_cursor ?? undefined) : undefined,
    retry: false,
  });
  useEffect(() => {
    if (matrix.hasNextPage && !matrix.isFetching && !matrix.isError)
      void matrix.fetchNextPage();
  }, [matrix]);
  const records = useInfiniteQuery({
    queryKey: [...cacheKey, "members", member],
    enabled: !!member,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ signal, pageParam }) =>
      unwrap(
        await api.GET("/topology/connections", {
          params: {
            query: { ...query, member_query_ref: member, cursor: pageParam },
          },
          signal,
        }),
      ),
    getNextPageParam: (p) =>
      p.has_more ? (p.next_cursor ?? undefined) : undefined,
    retry: false,
  });
  const cells = useMemo(
    () => matrix.data?.pages.flatMap((p) => p.cells) ?? [],
    [matrix.data],
  );
  const rows = [
      ...new Map(cells.map((c) => [c.row_id, c.row_label])).entries(),
    ],
    cols = [
      ...new Map(cells.map((c) => [c.column_id, c.column_label])).entries(),
    ];
  const visibleRows = rows.slice(rowPage * 24, rowPage * 24 + 24),
    visibleCols = cols.slice(colPage * 16, colPage * 16 + 16);
  const index = useMemo(() => {
    const m = new Map<string, typeof cells>();
    for (const c of cells) {
      const k = c.row_id + ":" + c.column_id;
      m.set(k, [...(m.get(k) ?? []), c]);
    }
    return m;
  }, [cells]);
  const data = records.data?.pages.flatMap((p) => p.items) ?? [],
    s = liveSnapshot(
      query.cmdb_revision_id,
      [],
      data,
      records.data?.pages[0]?.context.known_at ?? "",
    );
  const coverage = matrix.data?.pages[0]?.coverage;
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap justify-between gap-3">
        <Modes
          value="matrix"
          items={["matrix", "bio", "panel", "inventory"]}
          onChange={(mode) => set({ mode })}
        />
        <Choice
          label={t("topo.matrix")}
          value={axes}
          options={[
            "server_switch",
            "leaf_spine",
            "rack_leaf",
            "port_pair",
          ].map((id) => ({ id, label: t("topo.axes_" + id) }))}
          onChange={(v) => {
            setAxes(v as typeof axes);
            setRowPage(0);
            setColPage(0);
            set({ member: null });
          }}
        />
      </div>
      <ErrorNotice
        error={matrix.error || records.error}
        retry={() => void matrix.refetch()}
      />
      {matrix.isPending ? (
        <Skeleton className="h-80" />
      ) : (
        <section className="topo-surface overflow-hidden">
          <Heading
            title={t("topo.matrix")}
            detail={t("topo.matrixEvidenceHint")}
          />
          <div className="flex flex-wrap gap-4 border-b px-4 py-3 text-xs text-muted-foreground">
            <span>
              {t("topo.matrixCoverage", {
                included: coverage?.included ?? 0,
                total: coverage?.total ?? 0,
                excluded: coverage?.excluded ?? 0,
              })}
            </span>
            <span>
              {matrix.hasNextPage
                ? t("topo.partialScope")
                : t("topo.loadedComplete")}
            </span>
          </div>
          <div className="max-h-[560px] overflow-auto">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className="sticky left-0 top-0 z-20 min-w-40 bg-surface">
                    {t("topo.endpointA")} / {t("topo.endpointB")}
                  </TableHead>
                  {visibleCols.map(([id, label]) => (
                    <TableHead
                      key={id}
                      className="sticky top-0 min-w-32 bg-surface"
                    >
                      {label}
                    </TableHead>
                  ))}
                </TableRow>
              </TableHeader>
              <TableBody>
                {visibleRows.map(([id, label]) => (
                  <TableRow key={id}>
                    <TableHead className="sticky left-0 bg-surface">
                      {label}
                    </TableHead>
                    {visibleCols.map(([col]) => (
                      <TableCell key={col} className="border-l text-center">
                        {(index.get(id + ":" + col) ?? []).map((c) => (
                          <Button
                            key={c.member_query_ref}
                            variant={
                              member === c.member_query_ref
                                ? "default"
                                : "secondary"
                            }
                            size="sm"
                            className="m-1 font-mono"
                            title={c.media_type + " · " + c.fact_state}
                            onClick={() => set({ member: c.member_query_ref })}
                          >
                            {c.connection_count}
                            <span className="text-xs">{c.media_type}</span>
                          </Button>
                        ))}
                        {!index.has(id + ":" + col) && (
                          <span className="text-muted-foreground">·</span>
                        )}
                      </TableCell>
                    ))}
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </div>
          {!cells.length && (
            <p className="p-8 text-center text-sm text-muted-foreground">
              {t("topo.matrixNoClassified")}
            </p>
          )}
          <div className="flex flex-wrap items-center gap-2 border-t p-3">
            <Button
              size="sm"
              variant="ghost"
              disabled={!rowPage}
              onClick={() => setRowPage((v) => v - 1)}
            >
              {t("topo.prevRows")}
            </Button>
            <Button
              size="sm"
              variant="ghost"
              disabled={(rowPage + 1) * 24 >= rows.length}
              onClick={() => setRowPage((v) => v + 1)}
            >
              {t("topo.nextRows")}
            </Button>
            <Button
              size="sm"
              variant="ghost"
              disabled={!colPage}
              onClick={() => setColPage((v) => v - 1)}
            >
              {t("topo.prevCols")}
            </Button>
            <Button
              size="sm"
              variant="ghost"
              disabled={(colPage + 1) * 16 >= cols.length}
              onClick={() => setColPage((v) => v + 1)}
            >
              {t("topo.nextCols")}
            </Button>
            {matrix.hasNextPage && (
              <Button
                size="sm"
                variant="outline"
                disabled={matrix.isFetchingNextPage}
                onClick={() => void matrix.fetchNextPage()}
              >
                {t("topo.moreCells")}
              </Button>
            )}
          </div>
        </section>
      )}
      {member && (
        <section className="topo-surface">
          <Heading
            title={t("topo.mapping")}
            detail={`${records.data?.pages[0]?.coverage.total ?? "—"} ${t("topo.connections")}`}
          />
          {records.isPending ? (
            <Skeleton className="h-32" />
          ) : (
            <CableTable s={s} rows={s.cables} onSelect={inspect} />
          )}{" "}
          {records.hasNextPage && (
            <Button
              variant="outline"
              disabled={records.isFetchingNextPage}
              onClick={() => void records.fetchNextPage()}
            >
              {t("topo.moreConnections")}
            </Button>
          )}
        </section>
      )}
    </div>
  );
}
