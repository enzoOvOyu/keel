import "./i18n";
import "./topology.css";
import { CopyValue, DateValue } from "../admin/common";
import { useTranslation } from "react-i18next";
import { useParams } from "@/routing";
import {
  Layers,
  Network,
  Grid2X2,
  Route,
  Server,
  X,
  RefreshCw,
} from "lucide-react";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { useIsMobile } from "@keel/ui/hooks/use-mobile";
import { Heading, Choice, type SetView } from "./shared";
import { QueryNetwork } from "./QueryNetwork";
import { useTopologyNavigation } from "./state";
import { QueryGlobal } from "./QueryGlobal";
import { QueryCabling } from "./QueryCabling";
import { QueryTrace } from "./QueryTrace";
import { QueryRacks } from "./QueryRacks";
import { QueryState, MemberEndpoint } from "./QueryShared";
import {
  useTopologySource,
  useTopologyContext,
  useSubgraph,
  useConnections,
  useRevisionSection,
  type S,
} from "./query";
const views = [
  ["global", Layers],
  ["fabric", Network],
  ["cabling", Grid2X2],
  ["trace", Route],
  ["racks", Server],
] as const;
export function TopologyWorkspace() {
  const { t } = useTranslation(),
    { params: p, set } = useTopologyNavigation(),
    route = useParams(),
    source = useTopologySource();
  const mobile = useIsMobile();
  const requested = p.get("view") ?? route.workspace ?? "global",
    view = views.some(([v]) => v === requested) ? requested : "global";
  const context = useTopologyContext(source);
  const c = context.data;
  return (
    <div className="topology-workspace -m-4 md:-m-6">
      <header className="border-b bg-surface px-4 py-3 md:px-6">
        <div className="flex items-center justify-between gap-3">
          <h1 className="text-xl">{t("topo." + view)}</h1>
          {c && (
            <span
              className="ml-auto text-xs text-muted-foreground"
              title={c.cmdb_revision.revision_id}
            >
              {t("topo.pinnedRevisionLabel")}{" "}
              <span className="font-mono">
                {c.cmdb_revision.revision_id.slice(0, 8)}
              </span>
              {" · "}
              <time dateTime={c.known_at}>
                {new Date(c.known_at).toLocaleString()}
              </time>
            </span>
          )}
          <Button
            size="sm"
            variant="outline"
            onClick={async () => {
              const current = await source.scenario.refetch();
              if (current.data?.cmdb_revision_id)
                set({
                  revision: current.data.cmdb_revision_id,
                  ...Object.fromEntries(
                    [...p.keys()]
                      .filter(
                        (key) =>
                          key.endsWith("cursor") ||
                          key.startsWith("global_rows_") ||
                          key.startsWith("global_columns_"),
                      )
                      .map((key) => [key, null]),
                  ),
                  bundle: null,
                  selected: null,
                  member: null,
                  row_cursor: null,
                  column_cursor: null,
                  cursor: null,
                  bundle_cursor: null,
                  rack: null,
                });
            }}
          >
            <RefreshCw className="size-4" />
            {t("topo.refresh")}
          </Button>
        </div>
      </header>
      <div className="topo-lifecycle flex flex-wrap gap-2 border-b bg-surface px-4 py-1 text-xs md:px-6">
        {(
          [
            ["planning", "Planning"],
            ["network_implementation", "Network Implementation"],
            ["installed", "Installed"],
          ] as const
        ).map(([stage, label]) => {
          const availability = c?.stage_availability?.find(
            (a) => a.stage === stage,
          );
          const disabled =
            stage !== "planning" &&
            (!availability || availability.state === "unavailable");
          return (
            <Button
              key={stage}
              size="sm"
              variant={source.source.stage === stage ? "secondary" : "ghost"}
              disabled={disabled}
              title={availability?.reason ?? undefined}
              onClick={() =>
                set({
                  stage,
                  release: source.source.release_id ?? c?.release_id ?? null,
                  member: null,
                  member_cursor: null,
                  branch_cursor: null,
                  cursor: null,
                  bundle_cursor: null,
                  row_cursor: null,
                  column_cursor: null,
                  selected: null,
                  mapping_cursor: null,
                })
              }
            >
              {label}
              <span className="text-xs text-muted-foreground">
                {stage === "planning"
                  ? c?.release_id
                    ? t("topo.published")
                    : t("topo.unpublished")
                  : disabled
                    ? stage === "installed"
                      ? t("topo.notDelivered")
                      : t("topo.notDelivered")
                    : availability?.state === "partial"
                      ? t("topo.partialDelivery")
                      : t("topo.availableDelivery")}
              </span>
            </Button>
          );
        })}
      </div>
      <div className="space-y-4 p-4 md:p-6">
        {!source.enabled && <QueryState query={source.scenario} />}
        {!source.enabled &&
          !source.scenario.isPending &&
          !source.scenario.error && (
            <div className="topo-surface p-6 text-sm">
              当前项目尚未准备 Topology 固定版本，请在 Kickoff 完成拓扑准备。
            </div>
          )}
        {source.enabled && (
          <>
            <QueryState
              query={{
                ...context,
                isPending: view !== "racks" && context.isPending,
              }}
            />
            <div className="flex flex-wrap gap-3">
              {view !== "fabric" && view !== "racks" && (
                <Choice
                  label={t("topo.networkScope")}
                  value={p.get("network") ?? "all"}
                  options={[
                    { id: "all", label: t("topo.allNetworkScopes") },
                    ...(c?.network_scopes ?? []).map((n) => ({
                      id: n.key,
                      label: n.label,
                    })),
                  ]}
                  onChange={(network) =>
                    set({
                      network: network === "all" ? null : network,
                      selected: null,
                      selected_kind: null,
                      scope: null,
                      graph_device: null,
                      network_asset: null,
                      network_tier: null,
                      device_cursor: null,
                      bundle: null,
                      global_uplink_cursor: null,
                      global_group_cursor: null,
                      cursor: null,
                      bundle_cursor: null,
                      member: null,
                      member_cursor: null,
                      row_cursor: null,
                      column_cursor: null,
                    })
                  }
                />
              )}
              {view === "cabling" && (
                <Input
                  className="h-9 max-w-sm bg-surface"
                  aria-label={t("topo.searchPinned")}
                  placeholder={t("topo.searchPinnedPlaceholder")}
                  value={p.get("q") ?? ""}
                  onChange={(e) =>
                    set({
                      q: e.target.value || null,
                      global_search_cursor: null,
                      directory_cursor: null,
                      member_cursor: null,
                      row_cursor: null,
                      column_cursor: null,
                    })
                  }
                />
              )}
            </div>
            <div
              className={
                "grid items-start gap-4 " +
                (p.get("selected") && view !== "racks"
                  ? "xl:grid-cols-[minmax(0,1fr)_290px]"
                  : "")
              }
            >
              <main className="min-w-0">
                {view === "global" && <QueryGlobal source={source} set={set} />}
                {view === "fabric" && (
                  <QueryNetwork source={source} set={set} />
                )}
                {view === "cabling" && (
                  <QueryCabling source={source} set={set} />
                )}
                {view === "trace" && <QueryTrace source={source} set={set} />}
                {view === "racks" && (
                  <QueryRacks
                    key={[
                      source.source.project_id,
                      source.source.cmdb_revision_id,
                    ].join(":")}
                    source={source}
                    set={set}
                  />
                )}
              </main>
              {p.get("selected") &&
                view !== "racks" &&
                (mobile ? (
                  <Sheet
                    open
                    onOpenChange={(open) => {
                      if (!open) set({ selected: null });
                    }}
                  >
                    <SheetContent
                      className="overflow-y-auto p-0"
                      showCloseButton={false}
                    >
                      <SheetHeader className="sr-only">
                        <SheetTitle>对象详情</SheetTitle>
                        <SheetDescription>设备与连接详情</SheetDescription>
                      </SheetHeader>
                      <Evidence
                        key={p.get("selected")}
                        source={source}
                        set={set}
                      />
                    </SheetContent>
                  </Sheet>
                ) : (
                  <Evidence key={p.get("selected")} source={source} set={set} />
                ))}
            </div>
          </>
        )}
      </div>
    </div>
  );
}
function Evidence({
  source,
  set,
}: {
  source: ReturnType<typeof useTopologySource>;
  set: SetView;
}) {
  const { t } = useTranslation();
  const p = source.params,
    id = p.get("selected")!,
    kind = p.get("selected_kind") ?? "asset";
  const asset = useSubgraph(
    source,
    { view: "assets", root_id: id, q: id, detail: "full", limit: 1 },
    kind === "asset",
  );
  const hardwareKind = kind === "component" || kind === "relationship";
  const hardware = useRevisionSection(
    source,
    kind === "relationship" ? "relationships" : "components",
    hardwareKind,
  );
  const records = useConnections(
    source,
    {
      connection_id: kind === "connection" ? id : undefined,
      asset_id: kind === "asset" ? id : undefined,
      port_id: kind === "port" ? id : undefined,
      detail: kind === "asset" ? "summary" : "full",
      limit: kind === "asset" ? 1 : 12,
    },
    !hardwareKind,
  );
  if (hardwareKind) {
    const value =
      hardware.data?.section === "components"
        ? hardware.data.items.find((v) => v.ci_id === id)
        : hardware.data?.section === "relationships"
          ? hardware.data.items.find((v) => v.relationship_id === id)
          : undefined;
    return (
      <aside className="topo-surface min-w-0 overflow-hidden xl:sticky xl:top-20">
        <Heading
          title={t(
            kind === "component"
              ? "network.hardwareComponent"
              : "network.hardwareRelationship",
          )}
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
        <QueryState query={hardware} />
        {value ? (
          <div className="space-y-4 p-4">
            <h2 className="text-sm font-semibold">
              {"display_name" in value
                ? value.display_name
                : value.relationship_type}
            </h2>
            <div className="break-all font-mono text-xs">
              {id}
              <CopyValue value={id} />
            </div>
            <span className="topo-label">{t("topo." + value.fact_state)}</span>
            {"from_ci_id" in value && (
              <dl className="topo-definition">
                <dt>A</dt>
                <dd>{value.from_display_name ?? value.from_ci_id}</dd>
                <dt>B</dt>
                <dd>{value.to_display_name ?? value.to_ci_id}</dd>
                <dt>{t("topo.technology")}</dt>
                <dd>NVLink</dd>
              </dl>
            )}
            <SourceEvidence items={value.provenance} />
          </div>
        ) : (
          hardware.data && (
            <p className="p-4 text-sm text-muted-foreground">
              {t("network.hardwareMissing")}
            </p>
          )
        )}
      </aside>
    );
  }
  const node = asset.data?.nodes[0];
  return (
    <aside className="topo-surface min-w-0 overflow-hidden xl:sticky xl:top-20">
      <Heading
        title={
          kind === "asset"
            ? t("topo.assetDetails")
            : kind === "port"
              ? t("topo.portConnections")
              : t("topo.connectionDetails")
        }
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
      <div className="space-y-4 p-4">
        {kind === "asset" && <QueryState query={asset} />}
        {node && (
          <>
            <h2>{node.asset.display_name}</h2>
            <div className="break-all font-mono text-xs">
              {node.asset.ci_id}
              <CopyValue value={node.asset.ci_id} />
            </div>
            <span className="topo-label">
              {t("topo." + node.asset.fact_state)}
            </span>
            <dl className="topo-definition">
              <dt>{t("topo.role")}</dt>
              <dd>{node.asset.device_role ?? node.asset.asset_type}</dd>
              <dt>{t("topo.model")}</dt>
              <dd>{node.asset.model_name ?? t("topo.unknownValue")}</dd>
              <dt>{t("topo.location")}</dt>
              <dd>
                {node.placement
                  ? `${node.placement.rack_name ?? node.placement.rack_id} · U${node.placement.u_start} · ${node.placement.u_height}U`
                  : t("topo.noPlacement")}
              </dd>
              <dt>{t("topo.expectedGpuDetail")}</dt>
              <dd>{node.expected_gpu_count ?? t("topo.unknownValue")}</dd>
            </dl>
            {node.placement && (
              <Button
                size="sm"
                variant="outline"
                onClick={() =>
                  set({
                    view: "racks",
                    rack: node.placement!.rack_id,
                    mode: "spatial",
                  })
                }
              >
                {t("topo.locateRack")}
              </Button>
            )}
            <Button
              size="sm"
              variant="outline"
              onClick={() =>
                set({
                  view: "cabling",
                  mode: "panel",
                  owner: id,
                  port: null,
                  member: null,
                  selected: null,
                })
              }
            >
              {t("topo.registeredPorts")}
            </Button>
            <SourceEvidence items={node.asset.provenance} />
          </>
        )}
      </div>
      <QueryState query={records} />
      {records.data && (
        <div className="max-h-[65vh] space-y-4 overflow-y-auto border-t p-4">
          {kind === "asset" && (
            <Button
              variant="outline"
              size="sm"
              onClick={() =>
                set({
                  view: "cabling",
                  mode: "inventory",
                  owner: id,
                  selected: null,
                  member: null,
                  member_cursor: null,
                })
              }
            >
              {t("topo.viewConnections")} · {records.data.coverage.total}
            </Button>
          )}
          {kind !== "asset" &&
            records.data.items.map((m) => (
              <section
                key={m.connection.connection_id}
                className="space-y-3 border-b pb-4 last:border-0"
              >
                <div className="break-all font-mono text-xs">
                  {m.connection.connection_id}
                  <CopyValue value={m.connection.connection_id} />
                </div>
                {kind !== "connection" && (
                  <Button
                    variant="link"
                    className="h-auto justify-start p-0 text-xs"
                    onClick={() =>
                      set({
                        selected: m.connection.connection_id,
                        selected_kind: "connection",
                      })
                    }
                  >
                    {m.endpoint_a?.name ?? "端口"} ↔{" "}
                    {m.endpoint_b?.name ?? "端口"}
                  </Button>
                )}
                <div className="space-y-1">
                  <p className="text-xs font-semibold text-muted-foreground">
                    {t("topo.endpointA")}
                  </p>
                  <MemberEndpoint member={m} side="a" set={set} />
                </div>
                <div className="space-y-1">
                  <p className="text-xs font-semibold text-muted-foreground">
                    {t("topo.endpointB")}
                  </p>
                  <MemberEndpoint member={m} side="b" set={set} />
                </div>
                <dl className="topo-definition text-xs">
                  <dt>{t("topo.mediaLength")}</dt>
                  <dd>
                    {m.cable?.media_type && m.cable.media_type !== "unknown"
                      ? m.cable.media_type
                      : t("topo.mediaMissing")}{" "}
                    ·{" "}
                    {m.cable?.length_mm == null
                      ? t("topo.lengthMissing")
                      : m.cable.length_mm / 1000 + " m"}
                  </dd>
                  <dt>{t("topo.connectorLabel")}</dt>
                  <dd>
                    {m.cable?.connector_a_type &&
                    m.cable.connector_a_type !== "unknown"
                      ? m.cable.connector_a_type
                      : t("topo.notProvided")}{" "}
                    /{" "}
                    {m.cable?.connector_b_type &&
                    m.cable.connector_b_type !== "unknown"
                      ? m.cable.connector_b_type
                      : t("topo.notProvided")}
                  </dd>
                  <dt>{t("topo.verificationLabel")}</dt>
                  <dd>
                    {t("topo.verification_" + m.connection.verification_state)}
                  </dd>
                </dl>
                <SourceEvidence items={m.connection.provenance} />
                <Button
                  size="sm"
                  variant="outline"
                  disabled={!m.endpoint_a}
                  onClick={() =>
                    set({
                      view: "trace",
                      mode: "physical",
                      port: m.endpoint_a!.port_id,
                      candidate: m.connection.connection_id,
                      selected: null,
                      member: null,
                      member_cursor: null,
                      branch_cursor: null,
                    })
                  }
                >
                  {t("topo.traceConnection")} →
                </Button>
              </section>
            ))}
          {kind !== "asset" && records.data.has_more && (
            <Button
              variant="outline"
              size="sm"
              onClick={() =>
                set({
                  view: "cabling",
                  mode: "inventory",
                  owner: kind === "asset" ? id : null,
                  port: kind === "port" ? id : null,
                  selected: null,
                  member: null,
                  member_cursor: null,
                })
              }
            >
              {t("topo.fullConnections")} →
            </Button>
          )}
        </div>
      )}
    </aside>
  );
}

function SourceEvidence({ items }: { items: S["CmdbProvenanceRef"][] }) {
  const { t } = useTranslation();
  return (
    <details className="border-t pt-3 text-xs">
      <summary className="cursor-pointer font-medium">
        {t("topo.evidenceSources")} · {items.length}
      </summary>
      <div className="mt-3 space-y-3">
        {items.map((item, index) => (
          <div
            key={item.evidence_ref + index}
            className="space-y-1 border-b pb-2 last:border-0"
          >
            <span className="font-medium">{item.source_system}</span>
            <p className="break-all font-mono text-muted-foreground">
              {item.evidence_ref}
            </p>
            <p className="text-muted-foreground">
              {t("topo.sourceTime")} · <DateValue value={item.observed_at} />
            </p>
            <p className="break-all font-mono text-muted-foreground">
              {item.source_revision_id}
            </p>
          </div>
        ))}
      </div>
    </details>
  );
}
