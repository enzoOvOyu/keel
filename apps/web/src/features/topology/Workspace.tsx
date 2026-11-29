import { SnapshotSwitcher } from "./SnapshotSwitcher";
import { LifecycleStrip } from "./LifecycleStrip";
import "./i18n";
import "./topology.css";
import { CopyValue, DateValue } from "../admin/common";
import { useTranslation } from "react-i18next";
import { useParams, Link } from "@/routing";
import { Layers, Network, Grid2X2, Route, Server, X } from "lucide-react";
import { Button } from "@keel/ui/components/button";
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
import { PlannedConnectionFacts } from "./PlannedConnectionFacts";
import { InstalledDevices } from "./InstalledDevices";
import { InstalledDeviceDetails } from "./InstalledDeviceDetails";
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
    { params: p, set, returnTo } = useTopologyNavigation(),
    route = useParams(),
    source = useTopologySource();
  const mobile = useIsMobile();
  const requested = p.get("view") ?? route.workspace ?? "global",
    view = views.some(([v]) => v === requested) ? requested : "global";
  const context = useTopologyContext(
    source,
    view === "cabling" || view === "trace",
  );
  const c = context.data;
  const installation = c?.provision_delivery;
  const displaySource =
    view === "global"
      ? { ...source, source: { ...source.source, network_scope: undefined } }
      : source;
  const networkControl = (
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
          owner: null,
          port: null,
          start_port: null,
          candidate: null,
          bio_node: null,
          bio_column: null,
          bio_member_cursor: null,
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
  );
  return (
    <div className="topology-workspace -m-4 md:-m-6">
      <header className="border-b bg-surface px-4 py-3 md:px-6">
        <div className="flex flex-wrap items-center gap-3">
          {returnTo && (
            <Button variant="ghost" size="sm" asChild>
              <Link to={returnTo}>{t("topo.returnPrevious")}</Link>
            </Button>
          )}
          <h1 className="text-xl font-semibold">{t("topo." + view)}</h1>
          <SnapshotSwitcher source={source} context={c} set={set} />
          {(installation || c?.working_view) &&
            source.source.stage === "installed" && (
              <InstalledDevices
                key={source.source.cmdb_revision_id}
                source={source}
                delivery={installation}
                observedCount={c?.working_view?.observed_asset_count}
                rackView={view === "racks"}
                set={set}
              />
            )}
        </div>
      </header>
      <LifecycleStrip
        source={source}
        context={c}
        returnTo={returnTo}
        set={set}
      />
      <div className="space-y-4 p-4 md:p-6">
        {!source.enabled && (
          <QueryState
            query={
              source.source.cmdb_revision_id ? source.release : source.scenario
            }
          />
        )}
        {!source.source.cmdb_revision_id &&
          !source.scenario.isPending &&
          !source.scenario.error && (
            <div className="topo-surface p-6 text-sm">
              {t("topo.snapshotNoPlanning")}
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

            <div
              className={
                "grid items-start gap-4 " +
                (p.get("selected") && view !== "racks"
                  ? installation && p.get("selected_kind") !== "port"
                    ? "xl:grid-cols-[minmax(0,1fr)_360px]"
                    : "xl:grid-cols-[minmax(0,1fr)_290px]"
                  : "")
              }
            >
              <div className="min-w-0">
                {view === "global" && (
                  <QueryGlobal source={displaySource} set={set} />
                )}
                {view === "fabric" && (
                  <QueryNetwork source={source} set={set} />
                )}
                {view === "cabling" && (
                  <QueryCabling
                    source={source}
                    set={set}
                    networkControl={networkControl}
                  />
                )}
                {view === "trace" && (
                  <QueryTrace
                    source={source}
                    set={set}
                    networkControl={networkControl}
                  />
                )}
                {view === "racks" && (
                  <QueryRacks
                    key={[
                      source.source.project_id,
                      source.source.cmdb_revision_id ?? null,
                    ].join(":")}
                    source={source}
                    set={set}
                  />
                )}
              </div>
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
                        <SheetTitle>{t("topo.objectDetails")}</SheetTitle>
                        <SheetDescription>
                          {t("topo.evidenceDetails")}
                        </SheetDescription>
                      </SheetHeader>
                      <Evidence
                        key={`${source.source.cmdb_revision_id}/${p.get("selected")}`}
                        source={displaySource}
                        installation={installation}
                        workingInstallation={
                          source.source.stage === "installed" &&
                          !!c?.working_view
                        }
                        set={set}
                      />
                    </SheetContent>
                  </Sheet>
                ) : (
                  <Evidence
                    key={`${source.source.cmdb_revision_id}/${p.get("selected")}`}
                    source={displaySource}
                    installation={installation}
                    workingInstallation={
                      source.source.stage === "installed" && !!c?.working_view
                    }
                    set={set}
                  />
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
  installation,
  workingInstallation,
  set,
}: {
  source: ReturnType<typeof useTopologySource>;
  installation?: S["ProvisionDelivery"];
  workingInstallation: boolean;
  set: SetView;
}) {
  const { t } = useTranslation();
  const p = source.params,
    id = p.get("selected")!,
    kind = p.get("selected_kind") ?? "asset";
  const installedDevice =
    kind === "asset" &&
    (workingInstallation || installation?.asset_ids.includes(id));
  const asset = useSubgraph(
    source,
    {
      view: "assets",
      root_id: id,
      q: id,
      detail: "full",
      limit: 1,
      ...(installedDevice ? { network_scope: undefined } : {}),
    },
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
    !hardwareKind && !installedDevice,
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
                <dd>
                  {typeof value.attributes?.technology === "string"
                    ? value.attributes.technology
                    : t("topo.unknownValue")}
                </dd>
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
  if (
    installedDevice &&
    (installation ||
      (workingInstallation &&
        node &&
        [
          "server",
          "management_server",
          "storage",
          "storage_appliance",
          "compute_tray",
        ].includes(node.asset.asset_type)))
  ) {
    return (
      <aside className="topo-surface min-w-0 overflow-hidden xl:sticky xl:top-20">
        <Heading
          title={t("topo.assetDetails")}
          action={
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={t("topo.close")}
              onClick={() => set({ selected: null, selected_kind: null })}
            >
              <X />
            </Button>
          }
        />
        <QueryState query={asset} />
        {node && (
          <InstalledDeviceDetails
            source={source}
            node={node}
            delivery={installation}
            set={set}
          />
        )}
      </aside>
    );
  }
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
                <PlannedConnectionFacts member={m} set={set} />
                <dl className="topo-definition text-xs">
                  {m.cable?.part_number && (
                    <>
                      <dt>{t("topo.cablePartNumber")}</dt>
                      <dd title={m.cable.model_revision_id}>
                        {m.cable.part_number}
                      </dd>
                    </>
                  )}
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
                  {m.cable?.rated_speed_bps != null && (
                    <>
                      <dt>{t("topo.cableRatedSpeed")}</dt>
                      <dd>{m.cable.rated_speed_bps / 1e9} Gb/s</dd>
                    </>
                  )}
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
