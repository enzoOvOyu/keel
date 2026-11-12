import "./i18n";
import "./topology.css";
import { useCallback, useEffect, useMemo, useState } from "react";
import { Link, useSearchParams, useParams } from "@/routing";
import { useInfiniteQuery, useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  Layers,
  Network,
  Grid2X2,
  Route,
  Server,
  Database,
  Download,
  Search,
} from "lucide-react";
import { api, unwrap, csrfHeaders } from "@keel/api-client/index";
import type { paths } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { useEngineering } from "../project/context";
import { useSession } from "../auth/session";
import { ErrorNotice, DateValue, CopyValue } from "../admin/common";
import { GraphView, Directory } from "./Graphs";
import { EngineeringEvidence } from "./EngineeringEvidence";
import { Cabling } from "./Cabling";
import { Trace } from "./Trace";
import { Racks } from "./Racks";
import { type SetView } from "./shared";
import { liveSnapshot } from "./live-data";
import { LiveMatrix } from "./LiveMatrix";
const views = [
  ["global", Layers],
  ["fabric", Network],
  ["cabling", Grid2X2],
  ["trace", Route],
  ["racks", Server],
] as const;
export type TopologyQuery =
  paths["/topology/subgraph"]["get"]["parameters"]["query"];
const nextPage = (p: { has_more: boolean; next_cursor: string | null }) =>
  p.has_more ? (p.next_cursor ?? undefined) : undefined;
export function LiveTopologyWorkspace() {
  const { t } = useTranslation(),
    scope = useEngineering(),
    { session } = useSession();
  const [params, setParams] = useSearchParams(),
    route = useParams();
  const view = views.some(
    ([v]) => v === (params.get("view") ?? route.workspace),
  )
    ? (params.get("view") ?? route.workspace)!
    : "global";
  const revision = params.get("cmdb_revision") ?? "",
    selected = params.get("selected") ?? "",
    q = params.get("q") ?? "",
    rack = params.get("rack") ?? "";
  const mode =
    params.get("mode") ??
    { cabling: "matrix", trace: "physical", racks: "gallery" }[view] ??
    "canvas";
  const [sourceOpen, setSourceOpen] = useState(false),
    [input, setInput] = useState(revision),
    [releaseInput, setReleaseInput] = useState(params.get("release_id") ?? "");
  const set: SetView = useCallback(
    (values) =>
      setParams((p) => {
        const n = new URLSearchParams(p);
        for (const [k, v] of Object.entries(values)) {
          if (v === null) n.delete(k);
          else n.set(k, v);
        }
        return n;
      }),
    [setParams],
  );
  const inspect = useCallback((id: string) => set({ selected: id }), [set]);
  const context = scope.data;
  const preparation = useQuery({
    queryKey: [
      "topology-preparation-source",
      context?.project_id,
      context?.deployment_id,
    ],
    enabled: !!context?.project_id && !revision,
    queryFn: async () =>
      unwrap(
        await api.GET("/kickoff/scenarios/{scenarioKey}", {
          params: {
            path: { scenarioKey: "topology" },
            query: {
              project_id: context!.project_id!,
              deployment_id: context?.deployment_id || undefined,
            },
          },
        }),
      ),
  });
  useEffect(() => {
    if (!revision && preparation.data?.cmdb_revision_id)
      set({ cmdb_revision: preparation.data.cmdb_revision_id });
  }, [revision, preparation.data?.cmdb_revision_id, set]);
  const query: TopologyQuery = {
    project_id: context?.project_id ?? "",
    deployment_id: context?.deployment_id ?? undefined,
    scope_type: context?.deployment_id ? "deployment" : "project",
    cmdb_revision_id: revision,
    release_id: params.get("release_id") ?? undefined,
    fact_state: "planned",
    limit: 200,
    detail: "summary",
    q: q || undefined,
    root_id: params.get("root") ?? undefined,
  };
  const key = [
    "topology-live",
    session?.user.user_id,
    context?.tenant_id,
    context?.revision,
    query,
  ];
  const enabled = !!revision && !!context?.project_id;
  const nodes = useInfiniteQuery({
    queryKey: [...key, "nodes"],
    enabled,
    staleTime: 60_000,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ signal, pageParam }) =>
      unwrap(
        await api.GET("/topology/subgraph", {
          params: { query: { ...query, cursor: pageParam } },
          signal,
        }),
      ),
    getNextPageParam: nextPage,
    retry: false,
  });
  const links = useInfiniteQuery({
    queryKey: [...key, "links", params.get("member")],
    enabled,
    staleTime: 60_000,
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ signal, pageParam }) =>
      unwrap(
        await api.GET("/topology/connections", {
          params: {
            query: {
              ...query,
              cursor: pageParam,
              member_query_ref: params.get("member") ?? undefined,
            },
          },
          signal,
        }),
      ),
    getNextPageParam: nextPage,
    retry: false,
  });
  const rackData = useInfiniteQuery({
    queryKey: [...key, "rack", rack],
    enabled: enabled && view === "racks" && !!rack && mode !== "gallery",
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ signal, pageParam }) =>
      unwrap(
        await api.GET("/topology/racks/{rack_id}/detail", {
          params: {
            path: { rack_id: rack },
            query: { ...query, detail: "full", cursor: pageParam },
          },
          signal,
        }),
      ),
    getNextPageParam: nextPage,
    retry: false,
  });
  const ports = useInfiniteQuery({
    queryKey: [...key, "ports"],
    enabled: enabled && ["cabling", "trace", "racks"].includes(view),
    initialPageParam: undefined as string | undefined,
    queryFn: async ({ signal, pageParam }) =>
      unwrap(
        await api.GET("/cmdb/revisions/{revisionId}/engineering", {
          params: {
            path: { revisionId: revision },
            query: { section: "ports", limit: 200, cursor: pageParam },
          },
          signal,
        }),
      ),
    getNextPageParam: nextPage,
    retry: false,
  });
  // Cursor pagination is transport, never a user-managed graph boundary.
  // Keep one request per stream in flight and retain the pinned revision throughout.
  useEffect(() => {
    if (nodes.hasNextPage && !nodes.isFetching && !nodes.isError)
      void nodes.fetchNextPage();
  }, [nodes]);
  useEffect(() => {
    if (links.hasNextPage && !links.isFetching && !links.isError)
      void links.fetchNextPage();
  }, [links]);
  useEffect(() => {
    if (rackData.hasNextPage && !rackData.isFetching && !rackData.isError)
      void rackData.fetchNextPage();
  }, [rackData]);
  useEffect(() => {
    if (ports.hasNextPage && !ports.isFetching && !ports.isError)
      void ports.fetchNextPage();
  }, [ports]);
  const members = links.data?.pages.flatMap((p) => p.items) ?? [];
  const chosen = members.find(
    (m) => m.connection.connection_id === params.get("trace"),
  );
  const trace = useQuery({
    queryKey: [...key, "trace", chosen?.connection.connection_id],
    enabled: enabled && view === "trace" && mode === "physical" && !!chosen,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.POST("/topology/trace", {
          params: {
            query: { ...query, detail: "full" },
            header: csrfHeaders(),
          },
          body: {
            from_port_id:
              chosen!.connection.physical_port_a_id ??
              chosen!.connection.endpoint_a_id,
            candidate_connection_id: chosen!.connection.connection_id,
            mode: "physical",
          },
          signal,
        }),
      ),
    retry: false,
  });
  const s = useMemo(() => {
    const ns = new Map(
      nodes.data?.pages
        .flatMap((p) => p.nodes)
        .map((n) => [n.asset.asset_id, n]),
    );
    for (const p of rackData.data?.pages ?? []) {
      ns.set(p.rack.asset.asset_id, p.rack);
      for (const n of p.devices) ns.set(n.asset.asset_id, n);
    }
    const ms = new Map(
      links.data?.pages
        .flatMap((p) => p.items)
        .map((m) => [m.connection.connection_id, m]),
    );
    for (const m of trace.data?.items ?? [])
      ms.set(m.connection.connection_id, m);
    const snapshot = liveSnapshot(
      revision,
      [...ns.values()],
      [...ms.values()],
      nodes.data?.pages[0]?.context.known_at ?? "",
    );
    const ps = new Map(snapshot.ports.map((p) => [p.port_id, p]));
    for (const page of ports.data?.pages ?? [])
      if (page.section === "ports")
        for (const p of page.items) ps.set(p.port_id, p);
    snapshot.ports = [...ps.values()];
    const rackResult = rackData.data?.pages[0];
    if (rackResult) {
      const r = snapshot.racks.find(
        (r) => r.rack_id === rackResult.rack.asset.asset_id,
      );
      if (r) r.occupied_u = rackResult.occupied_u;
    }
    return snapshot;
  }, [nodes.data, rackData.data, links.data, trace.data, ports.data, revision]);
  const capture = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST("/cmdb/revisions", {
          params: {
            header: {
              ...csrfHeaders(),
              "Idempotency-Key": crypto.randomUUID(),
            },
          },
          body: {
            project_id: query.project_id,
            ...(query.deployment_id
              ? { deployment_id: query.deployment_id }
              : {}),
            valid_at: new Date().toISOString(),
            source_revision_ids: [
              `project:${query.project_id}:context:${context?.revision}`,
            ],
          },
        }),
      ).data,
    onSuccess: (m) => {
      set({
        cmdb_revision: m.cmdb_revision.revision_id,
        release_id: null,
        selected: null,
        rack: null,
        trace: null,
        member: null,
      });
      setInput(m.cmdb_revision.revision_id);
      setSourceOpen(false);
    },
  });
  const error =
    ports.error ||
    scope.error ||
    nodes.error ||
    links.error ||
    rackData.error ||
    trace.error ||
    capture.error;
  const source = nodes.data?.pages[0]?.context;
  const partial = !!nodes.hasNextPage || !!links.hasNextPage;
  const loadedNode = nodes.data?.pages
    .flatMap((p) => p.nodes)
    .concat(rackData.data?.pages.flatMap((p) => p.devices) ?? [])
    .find((n) => n.asset.asset_id === selected);
  const loadedMember = members.find(
    (m) => m.connection.connection_id === selected,
  );
  const loadedPort = s.ports.find((p) => p.port_id === selected);
  const portMember = loadedPort
    ? members.find(
        (m) =>
          m.endpoint_a?.port_id === selected ||
          m.endpoint_b?.port_id === selected,
      )
    : undefined;
  const detailMember = loadedMember || portMember;
  const nodeDetail = useQuery({
    queryKey: [...key, "node-detail", selected],
    enabled: !!loadedNode?.details_deferred,
    staleTime: 60_000,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/topology/subgraph", {
          params: {
            query: {
              ...query,
              detail: "full",
              q: undefined,
              root_id: selected,
              asset_type:
                loadedNode?.asset.asset_type === "rack" ? "rack" : undefined,
              limit: 1,
            },
          },
          signal,
        }),
      ),
    retry: false,
  });
  const memberDetail = useQuery({
    queryKey: [...key, "member-detail", detailMember?.connection.connection_id],
    enabled: !!detailMember?.details_deferred,
    staleTime: 60_000,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/topology/connections", {
          params: {
            query: {
              ...query,
              detail: "full",
              q: undefined,
              root_id: undefined,
              connection_id: detailMember!.connection.connection_id,
              limit: 1,
            },
          },
          signal,
        }),
      ),
    retry: false,
  });
  const selectedNode =
    nodeDetail.data?.nodes.find((n) => n.asset.asset_id === selected) ||
    loadedNode;
  const fullMember = memberDetail.data?.items[0];
  const selectedMember = loadedMember ? fullMember || loadedMember : undefined;
  const detailedPort =
    fullMember?.endpoint_a?.port_id === selected
      ? fullMember.endpoint_a
      : fullMember?.endpoint_b?.port_id === selected
        ? fullMember.endpoint_b
        : undefined;
  const selectedPort = detailedPort || loadedPort;
  const exportNeeds = () => {
    const requirements = s.devices.map((d) => ({
      asset_id: d.asset_id,
      display_name: d.display_name,
      model_revision_id: d.model_revision_id ?? null,
      missing: [
        ...(!d.model_revision_id ? ["model_revision_id"] : []),
        ...(d.asset_type !== "rack" && !d.placement ? ["placement"] : []),
        ...(d.asset_type === "switch" && !d.device_role ? ["device_role"] : []),
        ...(d.asset_type === "rack" &&
        s.racks.find((r) => r.rack_id === d.asset_id)?.geometry_known === false
          ? ["model.specification.infrastructure.rack_height_u"]
          : []),
      ],
    }));
    const payload = {
      schema_version: "1.0.0",
      details_deferred: source?.detail_level === "summary",
      context: source,
      coverage: {
        loaded_assets: s.devices.length,
        asset_total: nodes.data?.pages[0]?.coverage.total,
        loaded_connections: members.length,
        connection_total: links.data?.pages[0]?.coverage.total,
        partial,
      },
      requirements,
      consumer_dependencies: [
        "location hierarchy projection",
        "Fabric/Plane/Rail source",
        "formal Release binding",
      ],
      connections: members.map((m) => ({
        connection_id: m.connection.connection_id,
        cable_id: m.connection.cable_id,
        integrity: m.integrity,
        provenance: m.connection.provenance,
      })),
    };
    const url = URL.createObjectURL(
      new Blob([JSON.stringify(payload, null, 2)], {
        type: "application/json",
      }),
    );
    const a = document.createElement("a");
    a.href = url;
    a.download = `topology-kickoff-needs-${revision}.json`;
    a.click();
    URL.revokeObjectURL(url);
  };
  return (
    <div className="topology-workspace -m-4 md:-m-6">
      <header className="border-b bg-surface px-4 pt-5 md:px-6">
        <div className="mb-4 flex flex-wrap items-start justify-between gap-3">
          <div>
            <div className="mb-2 flex items-center gap-2 text-xs text-muted-foreground">
              KEEL / TOPOLOGY <Badge variant="outline">CMDB</Badge>
            </div>
            <h1 className="text-2xl">{t("topo." + view)}</h1>
            <p className="mt-1 text-sm text-muted-foreground">
              {t("topo." + view + "Desc")}
            </p>
          </div>
          <div className="flex gap-2">
            <Button
              size="sm"
              variant="outline"
              onClick={() => setSourceOpen(true)}
            >
              <Database className="size-4" />
              {t("topo.data")}
            </Button>
            <Button
              size="sm"
              variant="outline"
              disabled={!source}
              onClick={exportNeeds}
            >
              <Download className="size-4" />
              {t("topo.exportNeeds")}
            </Button>
          </div>
        </div>
        <nav
          className="flex gap-1 overflow-x-auto"
          aria-label={t("topo.title")}
        >
          {views.map(([v, Icon]) => (
            <Button
              key={v}
              variant="ghost"
              className={
                "topo-nav shrink-0 rounded-none px-4 pb-4 pt-3 " +
                (v === view ? "active" : "")
              }
              aria-current={v === view ? "page" : undefined}
              onClick={() =>
                set({
                  view: v,
                  mode: null,
                  selected: null,
                  bundle: null,
                  member: null,
                })
              }
            >
              <Icon className="size-4" />
              {t("topo." + v)}
            </Button>
          ))}
        </nav>
      </header>
      <div className="flex flex-wrap items-center gap-3 border-b bg-surface px-6 py-3 text-xs">
        <Badge variant="outline">
          {source?.delivery_state === "planning"
            ? "Planning"
            : t("topo.preparation")}
        </Badge>
        <span className="text-muted-foreground">
          {t("topo.waitDeliveries")}
        </span>
        {source && (
          <span className="ml-auto">
            <DateValue value={source.valid_at} />
          </span>
        )}
      </div>
      <main className="space-y-4 p-4 md:p-6">
        <ErrorNotice
          error={error}
          retry={() => {
            void nodes.refetch();
            void links.refetch();
            if (rack) void rackData.refetch();
          }}
        />
        {!context?.project_id ? (
          <p className="text-muted-foreground">
            {t("topo.selectProjectFirst")}
          </p>
        ) : !revision ? (
          <section className="topo-surface flex min-h-80 flex-col items-center justify-center gap-4 p-8">
            <Database className="size-8 text-primary" />
            <h2 className="text-lg">{t("topo.chooseSource")}</h2>
            <p className="max-w-xl text-center text-sm text-muted-foreground">
              {t("topo.chooseSourceHint")}
            </p>
            <Button asChild>
              <Link to="/kickoff/scenarios/topology">
                {t("topo.prepareSource", { defaultValue: "准备项目拓扑数据" })}
              </Link>
            </Button>
            <Button variant="ghost" onClick={() => setSourceOpen(true)}>
              {t("topo.data")}
            </Button>
          </section>
        ) : (
          <>
            <div className="flex flex-wrap items-center gap-3">
              <form
                className="relative min-w-48 flex-1 md:max-w-sm"
                onSubmit={(e) => {
                  e.preventDefault();
                  const fd = new FormData(e.currentTarget);
                  set({
                    q: String(fd.get("q") ?? ""),
                    selected: null,
                    bundle: null,
                    member: null,
                  });
                }}
              >
                <Search className="absolute left-3 top-2.5 size-4 text-muted-foreground" />
                <Input
                  key={q}
                  name="q"
                  defaultValue={q}
                  placeholder={t("topo.search")}
                  aria-label={t("topo.search")}
                  className="h-9 pl-9"
                />
              </form>
              {q && (
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => set({ q: null })}
                >
                  {t("topo.clear")}
                </Button>
              )}
              <span className="ml-auto text-xs text-muted-foreground">
                {t("topo.loadedScope", {
                  assets: s.devices.length,
                  connections: members.length,
                })}{" "}
                · {partial ? t("topo.partialScope") : t("topo.loadedComplete")}
              </span>
            </div>
            {(links.isPending || links.hasNextPage) && (
              <p role="status" className="mb-3 text-xs text-muted-foreground">
                {t("topo.loadingConnections")}
              </p>
            )}
            {(nodes.isPending || nodes.hasNextPage) && !nodes.isError ? (
              <Skeleton className="h-96" />
            ) : (
              (!!nodes.data || !!links.data) && (
                <>
                  <EngineeringEvidence rows={s.cables} view={view} set={set} />
                  {(view === "global" || view === "fabric") &&
                    (q ? (
                      <Directory devices={s.devices} s={s} inspect={inspect} />
                    ) : (
                      <GraphView
                        s={s}
                        pod="all"
                        fabric={view === "fabric"}
                        selected={selected}
                        bundle={params.get("bundle") ?? ""}
                        set={set}
                        inspect={inspect}
                      />
                    ))}
                  {view === "cabling" &&
                    (mode === "matrix" ? (
                      <LiveMatrix
                        query={query}
                        cacheKey={key}
                        set={set}
                        member={params.get("member") ?? ""}
                        inspect={inspect}
                      />
                    ) : (
                      <Cabling
                        s={s}
                        rows={s.cables}
                        mode={mode}
                        set={set}
                        inspect={inspect}
                        row=""
                        col=""
                        axes="servers"
                        owner={params.get("owner") ?? ""}
                        selected={selected}
                        rowPage={0}
                        colPage={0}
                      />
                    ))}
                  {view === "trace" && (
                    <>
                      <p className="text-xs text-muted-foreground">
                        {t("topo.selectTrace")}
                      </p>
                      <Trace
                        s={s}
                        rows={s.cables}
                        trace={params.get("trace") ?? ""}
                        mode={mode}
                        set={set}
                        inspect={inspect}
                      />
                      {trace.isFetching && <Skeleton className="h-8" />}
                    </>
                  )}
                  {view === "racks" && (
                    <>
                      {rackData.isFetching ? (
                        <Skeleton className="h-64" />
                      ) : (
                        <Racks
                          key={revision + ":" + rack}
                          s={s}
                          pod="all"
                          rackId={rack}
                          mode={mode}
                          overlay={params.get("overlay") ?? "asset"}
                          selected={selected}
                          set={set}
                          inspect={inspect}
                        />
                      )}{" "}
                      {rackData.hasNextPage && (
                        <Button
                          variant="outline"
                          onClick={() => void rackData.fetchNextPage()}
                        >
                          {t("topo.moreDevices")}
                        </Button>
                      )}
                    </>
                  )}
                  <div className="flex flex-wrap gap-2">
                    {ports.hasNextPage && (
                      <Button
                        variant="outline"
                        disabled={ports.isFetchingNextPage}
                        onClick={() => void ports.fetchNextPage()}
                      >
                        {t("topo.morePorts")}
                      </Button>
                    )}
                    {nodes.hasNextPage && (
                      <Button
                        variant="outline"
                        disabled={nodes.isFetchingNextPage}
                        onClick={() => void nodes.fetchNextPage()}
                      >
                        {t("topo.moreDevices")}
                      </Button>
                    )}
                    {links.hasNextPage && (
                      <Button
                        variant="outline"
                        disabled={links.isFetchingNextPage}
                        onClick={() => void links.fetchNextPage()}
                      >
                        {t("topo.moreConnections")}
                      </Button>
                    )}
                  </div>
                </>
              )
            )}
          </>
        )}
      </main>
      <Sheet open={sourceOpen} onOpenChange={setSourceOpen}>
        <SheetContent className="overflow-y-auto">
          <SheetHeader>
            <SheetTitle>{t("topo.chooseSource")}</SheetTitle>
            <SheetDescription>{t("topo.chooseSourceHint")}</SheetDescription>
          </SheetHeader>
          <div className="space-y-5 p-6">
            <details>
              <summary className="cursor-pointer text-sm text-muted-foreground">
                {t("topo.advancedSource", {
                  defaultValue: "高级：读取指定历史版本",
                })}
              </summary>
              <form
                className="mt-3 space-y-3"
                onSubmit={(e) => {
                  e.preventDefault();
                  set({
                    cmdb_revision: input.trim(),
                    release_id: releaseInput.trim() || null,
                    selected: null,
                    rack: null,
                    member: null,
                    trace: null,
                    q: null,
                  });
                  setSourceOpen(false);
                }}
              >
                <label className="block text-sm" htmlFor="live-revision">
                  CMDB Revision
                </label>
                <Input
                  id="live-revision"
                  value={input}
                  onChange={(e) => setInput(e.target.value)}
                  required
                />
                <label className="block text-sm" htmlFor="live-release">
                  Release · {t("topo.optional")}
                </label>
                <Input
                  id="live-release"
                  value={releaseInput}
                  onChange={(e) => setReleaseInput(e.target.value)}
                />
                <Button type="submit" disabled={!context?.project_id}>
                  {t("topo.readRevision")}
                </Button>
              </form>
            </details>
            {session?.permissions.includes("cmdb.assets.update") && (
              <div className="space-y-2 border-t pt-4">
                <Button
                  variant="outline"
                  disabled={capture.isPending || !context?.project_id}
                  onClick={() => capture.mutate()}
                >
                  {t("topo.captureSource")}
                </Button>
                <p className="text-xs text-muted-foreground">
                  {t("topo.captureHint")}
                </p>
              </div>
            )}
            <ErrorNotice error={capture.error} />
            {source && (
              <dl className="space-y-3 text-xs">
                <dt>Revision</dt>
                <dd>
                  <CopyValue value={revision} />
                </dd>
                <dt>Snapshot hash</dt>
                <dd className="break-all font-mono">
                  {source.cmdb_revision.snapshot_hash}
                </dd>
                <dt>{t("topo.validAt")}</dt>
                <dd>
                  <DateValue value={source.valid_at} />
                </dd>
                <dt>{t("topo.knownAt")}</dt>
                <dd>
                  <DateValue value={source.known_at} />
                </dd>
              </dl>
            )}
          </div>
        </SheetContent>
      </Sheet>
      <Sheet
        open={!!selected}
        onOpenChange={(open) => !open && set({ selected: null })}
      >
        <SheetContent className="overflow-y-auto sm:max-w-xl">
          <SheetHeader>
            <SheetTitle>
              {selectedNode?.asset.display_name ??
                selectedPort?.name ??
                t("topo.selected")}
            </SheetTitle>
            <SheetDescription>{t("topo.pinnedEvidence")}</SheetDescription>
          </SheetHeader>
          <div className="space-y-4 p-6">
            <CopyValue value={selected} />
            <ErrorNotice
              error={nodeDetail.error || memberDetail.error}
              retry={() => {
                if (loadedNode?.details_deferred) void nodeDetail.refetch();
                if (detailMember?.details_deferred) void memberDetail.refetch();
              }}
            />
            {(nodeDetail.isFetching || memberDetail.isFetching) && (
              <p role="status" className="text-xs text-muted-foreground">
                {t("topo.loadingEvidence")}
              </p>
            )}

            {selectedNode && (
              <>
                <Badge variant="outline">{selectedNode.asset.fact_state}</Badge>
                <p>
                  {selectedNode.asset.asset_type} ·{" "}
                  {selectedNode.asset.model_name ?? t("topo.unknown")}
                </p>
                {selectedNode.placement && (
                  <Button
                    variant="outline"
                    onClick={() =>
                      set({
                        view: "racks",
                        mode: "dual",
                        rack: selectedNode.placement!.rack_id,
                        selected: null,
                      })
                    }
                  >
                    {t("topo.openRack")}
                  </Button>
                )}
              </>
            )}
            {selectedMember && (
              <Button
                variant="outline"
                onClick={() =>
                  set({
                    view: "trace",
                    trace: selected,
                    mode: "physical",
                    selected: null,
                  })
                }
              >
                {t("topo.openTrace")}
              </Button>
            )}
            <dl className="grid grid-cols-[100px_minmax(0,1fr)] gap-x-4 gap-y-3 border-t pt-4 text-sm">
              <dt className="text-muted-foreground">{t("topo.fact")}</dt>
              <dd>
                {selectedNode?.asset.fact_state ??
                  selectedMember?.connection.fact_state ??
                  selectedPort?.fact_state ??
                  "—"}
              </dd>
              <dt className="text-muted-foreground">
                {t("topo.modelRevision")}
              </dt>
              <dd className="break-all font-mono text-xs">
                {selectedNode?.asset.model_revision_id ?? "—"}
              </dd>
              {selectedNode?.placement && (
                <>
                  <dt className="text-muted-foreground">
                    {t("topo.location")}
                  </dt>
                  <dd>
                    U{selectedNode.placement.u_start} ·{" "}
                    {selectedNode.placement.u_height}U ·{" "}
                    {selectedNode.placement.mounting_face}
                  </dd>
                </>
              )}
              {selectedMember && (
                <>
                  <dt className="text-muted-foreground">
                    {t("topo.endpointA")}
                  </dt>
                  <dd>
                    {selectedMember.asset_a?.display_name} /{" "}
                    {selectedMember.endpoint_a?.name ?? t("topo.unknown")}
                  </dd>
                  <dt className="text-muted-foreground">
                    {t("topo.endpointB")}
                  </dt>
                  <dd>
                    {selectedMember.asset_b?.display_name} /{" "}
                    {selectedMember.endpoint_b?.name ?? t("topo.unknown")}
                  </dd>
                  <dt className="text-muted-foreground">Cable CI</dt>
                  <dd className="break-all font-mono text-xs">
                    {selectedMember.connection.cable_id ??
                      t("topo.notRegistered")}
                  </dd>
                </>
              )}
              <dt className="text-muted-foreground">CMDB Revision</dt>
              <dd className="break-all font-mono text-xs">{revision}</dd>
            </dl>
            <section className="border-t pt-4">
              <h3 className="mb-3 text-sm font-semibold">{t("topo.source")}</h3>
              {(
                selectedNode?.asset.provenance ??
                selectedMember?.connection.provenance ??
                detailedPort?.provenance ??
                []
              ).map((p, i) => (
                <div key={i} className="mb-3 space-y-1 text-xs">
                  <p className="font-semibold">{p.source_system}</p>
                  <p className="break-all text-muted-foreground">
                    {p.evidence_ref ?? p.source_object_id ?? "—"}
                  </p>
                  {p.observed_at && <DateValue value={p.observed_at} />}
                </div>
              ))}
            </section>
          </div>
        </SheetContent>
      </Sheet>
    </div>
  );
}
