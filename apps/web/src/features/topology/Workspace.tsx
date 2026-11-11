import "./i18n";
import "./topology.css";
import { useCallback, useEffect, useMemo, useState } from "react";
import { useSearchParams, useParams } from "react-router-dom";
import { useTranslation } from "react-i18next";
import {
  Network,
  Layers,
  Grid2X2,
  Route,
  Server,
  Search,
  Download,
  Database,
  X,
  ArrowUpRight,
  Copy,
  ChevronRight,
  Check,
  LockKeyhole,
} from "lucide-react";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Badge } from "@keel/ui/components/badge";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { snapshot, endpoint, members } from "./model";
import { RevisionEvidence } from "./RevisionEvidence";
import { EngineeringEvidence } from "./EngineeringEvidence";
import { GraphView, Directory } from "./Graphs";
import { Cabling } from "./Cabling";
import { Trace } from "./Trace";
import { Racks } from "./Racks";
import { Choice, Empty, Heading, Go, type SetView } from "./shared";
const views = [
  ["global", Layers],
  ["fabric", Network],
  ["cabling", Grid2X2],
  ["trace", Route],
  ["racks", Server],
] as const;
const defaults: Record<string, string> = {
  global: "canvas",
  fabric: "canvas",
  cabling: "matrix",
  trace: "physical",
  racks: "gallery",
};
export function MockTopologyWorkspace() {
  const { t } = useTranslation();
  const [params, setParams] = useSearchParams();
  const route = useParams();
  const requested = params.get("view") ?? route.workspace ?? "global";
  const view = views.some(([k]) => k === requested) ? requested : "global";
  const pod = params.get("pod") ?? (view === "global" ? "all" : "pod-1"),
    q = params.get("q") ?? "",
    selected = params.get("selected") ?? "",
    mode = params.get("mode") ?? defaults[view];
  const set: SetView = useCallback(
    (values) =>
      setParams((p) => {
        const next = new URLSearchParams(p);
        for (const [k, v] of Object.entries(values)) {
          if (v === null) next.delete(k);
          else next.set(k, v);
        }
        return next;
      }),
    [setParams],
  );
  const inspect = useCallback((id: string) => set({ selected: id }), [set]);
  const [dataOpen, setDataOpen] = useState(false),
    [copied, setCopied] = useState(false);
  useEffect(() => {
    const close = (e: KeyboardEvent) => {
      if (e.key === "Escape") set({ selected: null });
    };
    window.addEventListener("keydown", close);
    return () => window.removeEventListener("keydown", close);
  }, [set]);
  const fabricFilter = params.get("fabric") ?? "all";
  const s = useMemo(
    () => ({
      ...snapshot,
      cables: snapshot.cables.filter(
        (c) => fabricFilter === "all" || c.fabric_id === fabricFilter,
      ),
    }),
    [fabricFilter],
  );
  const scopeDevices = s.devices.filter(
    (d) => pod === "all" || d.pod_id === pod,
  );
  const filteredDevices = scopeDevices.filter((d) =>
    `${d.display_name} ${d.model_name} ${d.asset_id}`
      .toLowerCase()
      .includes(q.toLowerCase()),
  );
  const scopeRows = s.cables.filter((c) =>
    [endpoint(s, c.a).device, endpoint(s, c.b).device].some(
      (d) => d && (pod === "all" || d.pod_id === pod),
    ),
  );
  const rows = scopeRows.filter((c) => {
    const a = endpoint(s, c.a),
      b = endpoint(s, c.b);
    return (
      `${a.device?.display_name} ${a.port?.name} ${b.device?.display_name} ${b.port?.name} CN-${c.view_key.slice(-4)} ${c.view_key} ${c.connection_id} ${c.source_locator}`
        .toLowerCase()
        .includes(q.toLowerCase()) &&
      (params.get("status") !== "incomplete" || !c.b) &&
      (mode !== "inventory" ||
        !params.get("owner") ||
        a.device?.asset_id === params.get("owner") ||
        b.device?.asset_id === params.get("owner"))
    );
  });
  const device = s.devices.find((d) => d.asset_id === selected),
    cable = s.cables.find((c) => c.view_key === selected),
    port = s.ports.find((p) => p.port_id === selected),
    owner =
      device ?? s.devices.find((d) => d.asset_id === port?.owner_asset_id);
  const selectedRows = cable
    ? [cable]
    : port
      ? s.cables.filter((c) => c.a === port.port_id || c.b === port.port_id)
      : owner
        ? members(s, owner.asset_id)
        : [];
  const switchView = (v: string) =>
    set({
      view: v,
      matrix_row_page: null,
      matrix_col_page: null,
      mode: null,
      pod: v === "global" ? "all" : pod === "all" ? "pod-1" : pod,
      selected: null,
      bundle: null,
      row: null,
      col: null,
      status: null,
      owner: null,
      q: null,
    });
  const download = () => {
    const blob = new Blob(
      [
        JSON.stringify(
          {
            mode: "mock",
            snapshot_id: s.snapshot_id,
            generated_at: s.generated_at,
            view,
            pod,
            query: q,
            devices: filteredDevices,
            cables: rows,
          },
          null,
          2,
        ),
      ],
      { type: "application/json" },
    );
    const url = URL.createObjectURL(blob),
      a = document.createElement("a");
    a.href = url;
    a.download = `topology-MOCK-${view}.json`;
    a.click();
    URL.revokeObjectURL(url);
  };
  return (
    <div className="topology-workspace -m-4 md:-m-6">
      <header className="border-b bg-surface px-4 pt-5 md:px-6">
        <div className="mb-4 flex flex-wrap items-start justify-between gap-3">
          <div>
            <div className="mb-2 flex items-center gap-2 text-xs text-muted-foreground">
              <span>KEEL</span>
              <ChevronRight className="size-3" />
              <span>{t("topo.title")}</span>
              <Badge variant="outline" className="ml-2 font-mono text-[11px]">
                {t("topo.mock")}
              </Badge>
            </div>
            <h1 className="text-2xl">{t("topo." + view)}</h1>
            <p className="mt-1 text-sm text-muted-foreground">
              {t("topo." + view + "Desc")}
            </p>
          </div>
          <div className="flex gap-2">
            <Button size="sm" variant="ghost" onClick={() => setDataOpen(true)}>
              <Database className="size-4" />
              {t("topo.data")}
            </Button>
            <Button size="sm" variant="outline" onClick={download}>
              <Download className="size-4" />
              {t("topo.export")}
            </Button>
          </div>
        </div>
        <nav
          aria-label={t("topo.title")}
          className="flex gap-1 overflow-x-auto"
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
              onClick={() => switchView(v)}
            >
              <Icon className="size-4" />
              {t("topo." + v)}
            </Button>
          ))}
        </nav>
      </header>
      <div className="topo-lifecycle flex flex-wrap items-center gap-x-3 gap-y-2 border-b bg-surface px-4 py-2.5 text-xs md:px-6">
        <span className="inline-flex items-center gap-2 font-semibold text-primary">
          <span className="h-2 w-2 rounded-full bg-primary" />
          Planning
        </span>
        <span className="text-muted-foreground">
          {t("topo.lifecyclePlanning")}
        </span>
        <ChevronRight className="size-3 text-muted-foreground" />
        <span className="inline-flex items-center gap-1 text-muted-foreground">
          <LockKeyhole className="size-3" />
          Network Implementation · {t("topo.waitFabric")}
        </span>
        <ChevronRight className="size-3 text-muted-foreground" />
        <span className="inline-flex items-center gap-1 text-muted-foreground">
          <LockKeyhole className="size-3" />
          Installed · {t("topo.waitProvision")}
        </span>
        <span className="ml-auto font-mono text-muted-foreground">
          {s.snapshot_id}
        </span>
      </div>
      <div className="p-4 md:p-6">
        <div className="mb-4 flex flex-wrap items-center gap-3">
          <Choice
            value={pod}
            label={t("topo.scope")}
            options={[
              { id: "all", label: t("topo.all") },
              { id: "pod-1", label: "POD-1" },
              { id: "pod-2", label: "POD-2" },
            ]}
            onChange={(v) =>
              set({
                pod: v,
                matrix_row_page: null,
                matrix_col_page: null,
                selected: null,
                bundle: null,
                row: null,
                col: null,
                rack: null,
                owner: null,
                trace: null,
                q: null,
              })
            }
          />
          <Choice
            label="Fabric"
            value={fabricFilter}
            options={[
              { id: "all", label: t("topo.allFabrics") },
              ...Array.from(
                new Set(snapshot.cables.map((c) => c.fabric_id)),
              ).map((id) => ({ id, label: id })),
            ]}
            onChange={(fabric) =>
              set({
                fabric,
                bundle: null,
                row: null,
                col: null,
                trace: null,
                selected: null,
                matrix_row_page: null,
                matrix_col_page: null,
              })
            }
          />
          <div className="relative min-w-48 flex-1 md:max-w-sm">
            <Search className="pointer-events-none absolute left-3 top-2.5 size-4 text-muted-foreground" />
            <Input
              value={q}
              placeholder={t("topo.search")}
              aria-label={t("topo.search")}
              className="h-9 bg-surface pl-9"
              onChange={(e) =>
                set({
                  q: e.target.value || null,
                  matrix_row_page: null,
                  matrix_col_page: null,
                  row: null,
                  col: null,
                })
              }
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  const exact = filteredDevices.find(
                    (d) =>
                      d.asset_id === q ||
                      d.display_name.toLowerCase() === q.toLowerCase(),
                  );
                  const target =
                    exact ??
                    (filteredDevices.length === 1
                      ? filteredDevices[0]
                      : undefined);
                  if (target) inspect(target.asset_id);
                }
              }}
            />
          </div>
          {(q || params.get("status")) && (
            <Button
              size="sm"
              variant="ghost"
              onClick={() =>
                set({ q: null, status: null, row: null, col: null })
              }
            >
              {t("topo.clear")}
            </Button>
          )}
          <span className="ml-auto text-xs text-muted-foreground">
            <span className="font-mono text-foreground">
              {scopeDevices.length}
            </span>{" "}
            {t("topo.devices")} <span className="mx-2">/</span>
            <span className="font-mono text-foreground">
              {scopeRows.length}
            </span>{" "}
            {t("topo.connections")}
          </span>
        </div>
        <EngineeringEvidence rows={scopeRows} view={view} set={set} />
        <div
          className={
            "grid items-start gap-4 " +
            (selected ? "xl:grid-cols-[minmax(0,1fr)_310px]" : "")
          }
        >
          <div className="min-w-0">
            {(view === "global" || view === "fabric") &&
              (q ? (
                <Directory devices={filteredDevices} s={s} inspect={inspect} />
              ) : (
                <GraphView
                  s={s}
                  pod={pod}
                  fabric={view === "fabric"}
                  selected={selected}
                  bundle={params.get("bundle") ?? ""}
                  set={set}
                  inspect={inspect}
                />
              ))}
            {view === "cabling" && (
              <Cabling
                key={pod + q + params.get("status")}
                s={s}
                rows={rows}
                rowPage={Math.max(
                  0,
                  Number(params.get("matrix_row_page")) || 0,
                )}
                colPage={Math.max(
                  0,
                  Number(params.get("matrix_col_page")) || 0,
                )}
                mode={
                  ["matrix", "bio", "panel", "inventory"].includes(mode)
                    ? mode
                    : "matrix"
                }
                set={set}
                inspect={inspect}
                row={params.get("row") ?? ""}
                col={params.get("col") ?? ""}
                axes={params.get("axes") ?? "rackLeaf"}
                owner={params.get("owner") ?? ""}
                selected={selected}
              />
            )}
            {view === "trace" && (
              <Trace
                s={s}
                rows={rows}
                trace={params.get("trace") ?? ""}
                mode={mode}
                set={set}
                inspect={inspect}
              />
            )}
            {view === "racks" &&
              (q ? (
                <Directory
                  devices={filteredDevices}
                  s={s}
                  inspect={(id) => {
                    const d = s.devices.find((d) => d.asset_id === id)!;
                    set({
                      selected: id,
                      rack: d.rack_id,
                      mode: "spatial",
                      q: null,
                    });
                  }}
                />
              ) : (
                <Racks
                  s={s}
                  pod={pod}
                  rackId={params.get("rack") ?? ""}
                  mode={mode}
                  overlay={params.get("overlay") ?? "asset"}
                  selected={selected}
                  set={set}
                  inspect={inspect}
                />
              ))}
          </div>
          {selected && (
            <aside
              className="topo-surface min-w-0 overflow-hidden xl:sticky xl:top-20"
              aria-label={t("topo.selected")}
            >
              <Heading
                title={t("topo.selected")}
                action={
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={t("topo.close")}
                    onClick={() => set({ selected: null })}
                  >
                    <X />
                  </Button>
                }
              />
              {!device && !port && !cable ? (
                <Empty />
              ) : (
                <div className="space-y-5 p-5">
                  <div>
                    <span className="topo-label">{t("topo.planned")}</span>
                    <h2 className="mt-3 break-words text-lg">
                      {owner?.display_name ?? `CN-${cable?.view_key.slice(-4)}`}
                    </h2>
                    {port && (
                      <p className="mt-1 font-mono text-sm">{port.name}</p>
                    )}
                    <p className="mt-1 text-xs text-muted-foreground">
                      {t("topo.unverified")}
                    </p>
                  </div>
                  <dl className="topo-definition">
                    <dt>{t("topo.identity")}</dt>
                    <dd className="flex items-center gap-1">
                      <code className="min-w-0 break-all text-xs">
                        {selected}
                      </code>
                      <Button
                        size="icon-sm"
                        variant="ghost"
                        aria-label={t("topo.copy")}
                        onClick={() => {
                          navigator.clipboard
                            .writeText(selected)
                            .then(() => setCopied(true));
                        }}
                      >
                        {copied ? <Check /> : <Copy />}
                      </Button>
                    </dd>
                    {owner && (
                      <>
                        <dt>{t("topo.model")}</dt>
                        <dd>
                          {owner.model_name}
                          <p className="mt-1 text-xs text-muted-foreground">
                            {t("topo.fixtureModel")}
                          </p>
                        </dd>
                        <dt>{t("topo.location")}</dt>
                        <dd>
                          RACK{" "}
                          {
                            s.racks.find((r) => r.rack_id === owner.rack_id)
                              ?.name
                          }{" "}
                          · U{owner.placement?.u_start} ·{" "}
                          {owner.placement?.u_height}U
                        </dd>
                        <dt>{t("topo.role")}</dt>
                        <dd>{owner.device_role}</dd>
                      </>
                    )}
                    {cable && (
                      <>
                        <dt>{t("topo.endpointA")}</dt>
                        <dd>
                          {endpoint(s, cable.a).device?.display_name}
                          <span className="block font-mono text-xs text-muted-foreground">
                            {endpoint(s, cable.a).port?.name}
                          </span>
                        </dd>
                        <dt>{t("topo.endpointB")}</dt>
                        <dd>
                          {endpoint(s, cable.b).device?.display_name ??
                            t("topo.missing")}
                          <span className="block font-mono text-xs text-muted-foreground">
                            {endpoint(s, cable.b).port?.name}
                          </span>
                        </dd>
                        <dt>{t("topo.length")}</dt>
                        <dd>
                          {cable.length_mm === null
                            ? "—"
                            : cable.length_mm / 1000 + " m"}
                        </dd>
                      </>
                    )}
                    <dt>{t("topo.source")}</dt>
                    <dd className="break-words text-xs">
                      {cable?.source_locator ??
                        "Synthetic fixture / Planning revision 01"}
                    </dd>
                    <dt>{t("topo.snapshot")}</dt>
                    <dd className="break-all font-mono text-xs">
                      {s.snapshot_id}
                    </dd>
                  </dl>
                  {owner && (
                    <Go
                      onClick={() =>
                        set({
                          view: "racks",
                          mode: "spatial",
                          rack: owner.rack_id,
                          pod: owner.pod_id,
                        })
                      }
                    >
                      {t("topo.openRack")}
                    </Go>
                  )}
                  <div className="border-t pt-4">
                    {owner && (
                      <div className="mb-5">
                        <h3 className="mb-3 text-xs font-semibold">
                          {t("topo.portCount")}
                        </h3>
                        <div className="grid grid-cols-3 gap-2">
                          {s.ports
                            .filter((p) => p.owner_asset_id === owner.asset_id)
                            .map((p) => (
                              <Button
                                key={p.port_id}
                                variant={
                                  p.port_id === selected
                                    ? "secondary"
                                    : "outline"
                                }
                                size="sm"
                                className="font-mono text-xs"
                                onClick={() => inspect(p.port_id)}
                              >
                                {p.name}
                              </Button>
                            ))}
                        </div>
                        <p className="mt-2 text-xs text-muted-foreground">
                          {t("topo.schematic")}
                        </p>
                      </div>
                    )}
                    <h3 className="mb-3 text-xs font-semibold">
                      {t("topo.mapping")} · {selectedRows.length}
                    </h3>
                    {!selectedRows.length && (
                      <p className="text-xs text-muted-foreground">
                        {t("topo.noMember")}
                      </p>
                    )}
                    {selectedRows.slice(0, 8).map((c) => (
                      <div
                        className="mb-2 border-b pb-2 last:border-0"
                        key={c.view_key}
                      >
                        <Button
                          variant="ghost"
                          className="h-auto w-full justify-start px-0 text-left"
                          onClick={() => inspect(c.view_key)}
                        >
                          <span className="min-w-0">
                            <span className="block font-mono text-xs">
                              CN-{c.view_key.slice(-4)}
                            </span>
                            <span className="block truncate text-xs font-normal text-muted-foreground">
                              {endpoint(s, c.a).port?.name} →{" "}
                              {endpoint(s, c.b).port?.name ?? "?"}
                            </span>
                          </span>
                          <ArrowUpRight className="ml-auto size-3" />
                        </Button>
                        <Go
                          onClick={() =>
                            set({
                              view: "trace",
                              mode: "physical",
                              trace: c.view_key,
                              selected: null,
                              q: null,
                              status: null,
                            })
                          }
                        >
                          {t("topo.openTrace")}
                        </Go>
                      </div>
                    ))}
                    {selectedRows.length > 8 && (
                      <Go
                        onClick={() =>
                          set({
                            view: "cabling",
                            mode: "inventory",
                            owner: owner?.asset_id ?? null,
                            selected: null,
                          })
                        }
                      >
                        {t("topo.openCabling")}
                      </Go>
                    )}
                  </div>
                </div>
              )}
            </aside>
          )}
        </div>
      </div>
      <Sheet open={dataOpen} onOpenChange={setDataOpen}>
        <SheetContent className="overflow-y-auto sm:max-w-xl">
          <SheetHeader>
            <SheetTitle>{t("topo.requirements")}</SheetTitle>
            <SheetDescription>{t("topo.mockDetail")}</SheetDescription>
          </SheetHeader>
          <div className="space-y-5 p-6">
            <RevisionEvidence
              key={params.get("cmdb_revision") ?? ""}
              revision={params.get("cmdb_revision") ?? ""}
              set={set}
            />
            <p className="text-sm text-muted-foreground">
              {t("topo.readiness")}
            </p>
            {[
              "reqIdentity",
              "reqPlacement",
              "reqNetwork",
              "reqConnection",
              "reqTrace",
              "reqGeometry",
              "reqRelease",
            ].map((k, i) => (
              <section key={k} className="border-b pb-4">
                <h3 className="text-sm font-semibold">{t("topo." + k)}</h3>
                <p className="mt-2 text-xs text-muted-foreground">
                  {t(
                    "topo." +
                      (i < 4
                        ? "covered"
                        : i === 6
                          ? "notConnected"
                          : "needEvidence"),
                  )}
                </p>
              </section>
            ))}
            <p className="text-xs text-muted-foreground">{t("topo.noPower")}</p>
            <p className="text-xs text-muted-foreground">
              {t("topo.exportNote")}
            </p>
          </div>
        </SheetContent>
      </Sheet>
    </div>
  );
}

export { LiveTopologyWorkspace as TopologyWorkspace } from "./LiveWorkspace";
