import { useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import {
  ArrowUpRight,
  CheckCircle2,
  ChevronRight,
  CircleAlert,
  Loader2,
  Sparkles,
} from "lucide-react";
import { Link, useLocation, useSearchParams } from "@/routing";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import {
  Sheet,
  SheetContent,
  SheetHeader,
  SheetTitle,
  SheetDescription,
} from "@keel/ui/components/sheet";
import { Skeleton } from "@keel/ui/components/skeleton";
import { CopyValue, ErrorNotice } from "../admin/common";
import { useEngineering } from "../project/context";
import { useComputeFacts } from "../cmdb/RevisionCompute";
import { AddressEditor } from "./AddressEditor";
import { fabricDeviceDestination } from "./navigation";
import { roleName, type W } from "./planPresentation";

type S = components["schemas"];
type Finding = S["FabricPlanFinding"];
type Purpose = S["FabricReviewNetworkGroup"]["purpose"] | "compute";
type Domain = S["FabricPlanDecision"]["domain"];
type Inspector = {
  title: string;
  ids: string[];
  finding?: Finding;
  editAddresses?: boolean;
};

const purposeOrder: Purpose[] = [
  "gpu_compute",
  "compute",
  "inband",
  "storage",
  "oob",
  "other",
  "unknown",
];
const legacyPurposes: Record<string, Purpose> = {
  compute: "compute",
  gpu_compute: "gpu_compute",
  inband_management: "inband",
  out_of_band_management: "oob",
  storage: "storage",
  provisioning: "other",
  tenant_access: "other",
  service: "other",
  monitoring: "other",
  cluster_interconnect: "other",
  other: "other",
};

const findingOrder: Finding["code"][] = [
  "link_speed_mismatch",
  "missing_compute_uplink",
  "missing_compute_downlink",
  "missing_compute_host_link",
  "missing_management_address",
  "missing_routing_parameters",
  "missing_routing_peers",
  "missing_roce_parameters",
  "missing_confirmed_ports",
  "no_baseline_profile",
  "no_port_policy",
  "no_routing_profile",
  "no_roce_profile",
  "network_plane_unknown",
];
const linksFindings = new Set<Finding["code"]>([
  "link_speed_mismatch",
  "missing_compute_uplink",
  "missing_compute_downlink",
  "missing_compute_host_link",
]);
const legacyDomains: Partial<Record<Finding["code"], Domain>> = {
  no_baseline_profile: "baseline",
  no_port_policy: "port",
  no_routing_profile: "routing",
  no_roce_profile: "roce",
  missing_roce_parameters: "roce",
  missing_confirmed_ports: "port",
  missing_routing_parameters: "routing",
  missing_routing_peers: "routing",
};

type GroupRow = {
  key: string;
  purpose: Purpose;
  role?: string;
  plane?: string;
  model?: string;
  ids: string[];
  connections: number;
};

function networkGroups(
  implementation: S["FabricImplementationPlan"] | undefined,
  review: S["FabricImplementationReview"] | undefined,
  scope: S["FabricPlanScope"] | undefined,
): GroupRow[] {
  const groups = implementation
    ? (review || implementation.implementation_review)?.network_groups
    : scope?.network_groups;
  if (groups)
    return groups.map((group) => ({
      key: group.group_key,
      purpose: group.purpose,
      role: group.role,
      plane: group.plane_name,
      ids: group.asset_ids,
      connections: group.connection_count,
    }));
  return (implementation?.network_context?.groups || []).map((group) => ({
    key: group.group_ref,
    purpose: legacyPurposes[group.plane_purpose || ""] || "unknown",
    role: group.roles.join(" / ") || undefined,
    plane: group.plane_name || undefined,
    model: group.model_name || undefined,
    ids: group.asset_ids,
    connections: group.connection_endpoint_count,
  }));
}

type ParameterAction = { label: string; run: () => void };

function summarizeChecks(checks: Finding[], group: GroupRow | undefined) {
  const subScope = group ? new Set(group.ids) : undefined;
  const byCode = new Map<
    Finding["code"],
    {
      finding: Finding;
      devices: Set<string>;
      connections: Set<string>;
      groups: Set<string>;
    }
  >();
  for (const finding of checks) {
    if (group && finding.group_key && finding.group_key !== group.key) continue;
    const devices = subScope
      ? finding.asset_ids.filter((id) => subScope.has(id))
      : finding.asset_ids;
    if (!devices.length) continue;
    let row = byCode.get(finding.code);
    if (!row) {
      row = {
        finding,
        devices: new Set(),
        connections: new Set(),
        groups: new Set(),
      };
      byCode.set(finding.code, row);
    }
    for (const id of devices) row.devices.add(id);
    if (devices.length === finding.asset_ids.length) {
      for (const id of finding.connection_ids || []) row.connections.add(id);
    }
    if (finding.group_key) row.groups.add(finding.group_key);
  }
  return [...byCode.values()]
    .map(({ finding, devices, connections, groups }) => ({
      finding: {
        ...finding,
        asset_ids: [...devices],
        connection_ids: [...connections],
      },
      groups,
    }))
    .sort(
      (a, b) =>
        findingOrder.indexOf(a.finding.code) -
        findingOrder.indexOf(b.finding.code),
    );
}

export function PlanReview({
  implementation,
  scope,
  workspace,
  queryKey,
  review,
  pending = false,
  error,
  retry,
  can = false,
  w,
  parameterAction,
  relatedAdvice,
  onAddressSaved,
}: {
  implementation?: S["FabricImplementationPlan"];
  scope?: S["FabricPlanScope"];
  workspace: S["FabricWorkspace"];
  queryKey: unknown[];
  review?: S["FabricImplementationReview"];
  pending?: boolean;
  error?: unknown;
  retry?: () => void;
  can?: boolean;
  w: W;
  parameterAction?: (
    domain: Domain,
    finding: Finding,
  ) => ParameterAction | undefined;
  relatedAdvice?: (finding: Finding) => S["FabricPlanAdvice"][];
  onAddressSaved?: () => void;
}) {
  const { t } = useTranslation("translation", { keyPrefix: "fabricPlan" });
  const { t: translate } = useTranslation();
  const [params, setParams] = useSearchParams();
  const location = useLocation();
  const engineering = useEngineering();
  const [inspector, setInspector] = useState<Inspector | null>(null);
  const returnFocus = useRef<HTMLElement | null>(null);
  const groupHeading = useRef<HTMLHeadingElement>(null);
  const groups = networkGroups(implementation, review, scope);
  const selected = groups.find(
    (group) => group.key === params.get("plan_group"),
  );
  const selectGroup = (key?: string) =>
    setParams(
      (p) => {
        if (key) p.set("plan_group", key);
        else p.delete("plan_group");
        return p;
      },
      { replace: true },
    );
  const checkRows = summarizeChecks(review?.checks || [], selected);
  const open = (value: Inspector, element: HTMLElement) => {
    returnFocus.current = element;
    setInspector(value);
  };
  const linksTotal = (review || implementation?.implementation_review)
    ?.connections;
  const usesLegacyEndpoints =
    !!implementation &&
    !(review || implementation.implementation_review)?.network_groups;
  const groupLabel = (group: GroupRow) =>
    [
      !scope && group.plane !== t(group.purpose) ? group.plane : undefined,
      group.role ? roleName(group.role, w) : undefined,
      group.model,
    ]
      .filter(Boolean)
      .join(" · ");
  const findingLabel = (code: Finding["code"]) =>
    findingOrder.includes(code) ? t(code) : t("unknownFinding");
  const inspectorFinding = inspector?.finding;
  const related = inspectorFinding
    ? relatedAdvice?.(inspectorFinding) || []
    : [];
  const isSourceFinding =
    !!inspectorFinding &&
    (linksFindings.has(inspectorFinding.code) ||
      inspectorFinding.code === "network_plane_unknown" ||
      inspectorFinding.code === "missing_confirmed_ports");
  const historical =
    !!implementation &&
    implementation.cmdb_revision_id !== workspace.cmdb_revision_id;

  const bonds =
    (review || implementation?.implementation_review)?.planned_bonds?.filter(
      (bond) =>
        !selected ||
        bond.members.some((member) =>
          selected.ids.includes(member.peer_asset_id),
        ),
    ) || [];
  const computeNetworks =
    (review || implementation?.implementation_review)?.compute_networks ?? [];
  const computeTargets =
    scope?.purpose === "gpu_compute" &&
    computeNetworks.some(
      (network) =>
        network.technology === "roce" || network.technology === "ethernet",
    )
      ? implementation?.target_asset_ids
      : undefined;
  const missingAddressTargetIds =
    computeTargets?.filter(
      (id) =>
        !implementation?.address_targets?.some(
          (target) => target.asset_id === id,
        ),
    ) ?? [];
  const routingUnconfirmed =
    !!computeTargets?.length &&
    computeNetworks.some(
      (network) => network.technology === "roce" && network.spine_required,
    ) &&
    implementation?.domain_scopes?.routing?.length === 0;
  const rocePorts = (review || implementation?.implementation_review)
    ?.roce_port_ids;
  const roceCount = Object.entries(rocePorts ?? {}).reduce(
    (count, [assetId, ids]) =>
      count + (!selected || selected.ids.includes(assetId) ? ids.length : 0),
    0,
  );
  const computeSegments =
    (review || implementation?.implementation_review)?.compute_segments ?? [];
  const computeCapacity =
    (review || implementation?.implementation_review)?.compute_capacity ?? [];
  const oobUplinks =
    (review || implementation?.implementation_review)?.oob_uplinks ?? [];

  const planeId = scope?.purpose === "gpu_compute" ? scope.plane_id : undefined;
  const [inspectPlane, setInspectPlane] = useState<string>();
  const showPlane = !!planeId && inspectPlane === planeId;
  const planes = useComputeFacts(
    implementation?.cmdb_revision_id ?? workspace.cmdb_revision_id,
    "compute_planes",
    showPlane,
  );
  const plane = planes.data?.pages
    .flatMap((page) => (page.section === "compute_planes" ? page.items : []))
    .find((row) => row.plane_id === planeId);
  const breakoutTargets = (
    (review || implementation?.implementation_review)?.breakout_targets ?? []
  ).filter((target) => !selected || selected.ids.includes(target.asset_id));
  const breakoutIssues = breakoutTargets.filter(
    (target) => target.modes.length !== 1,
  );
  const breakoutMembers = breakoutTargets.reduce(
    (count, target) => count + target.members.length,
    0,
  );

  return (
    <>
      {planeId && (
        <section className="mb-4 text-sm">
          <Button
            size="sm"
            variant="outline"
            aria-expanded={showPlane}
            onClick={() => setInspectPlane(showPlane ? undefined : planeId)}
          >
            {w("平面故障域", "Plane failure domains")}
          </Button>
          {showPlane && (
            <div className="mt-2 space-y-1 border-l pl-3">
              {planes.isPending ? (
                <Skeleton className="h-8 w-64" />
              ) : planes.error ? (
                <ErrorNotice
                  error={planes.error}
                  retry={() => void planes.refetch()}
                />
              ) : plane ? (
                <>
                  <p className="font-medium">
                    {translate("cmr.compute." + plane.isolation)}
                  </p>
                  {(plane.shared_switch_count > 0 ||
                    plane.shared_rack_count > 0 ||
                    plane.shared_domain_count > 0) && (
                    <p className="text-muted-foreground">
                      {translate("cmr.compute.sharedCounts", {
                        switches: plane.shared_switch_count,
                        racks: plane.shared_rack_count,
                        domains: plane.shared_domain_count,
                      })}
                    </p>
                  )}
                  {plane.shared_host_nic_count > 0 && (
                    <p className="text-muted-foreground">
                      {translate("cmr.compute.hostNicMapping", {
                        count: plane.shared_host_nic_count,
                      })}
                    </p>
                  )}
                  {plane.unknown_domain_switch_count > 0 &&
                    plane.plane !== "compute" && (
                      <p className="text-muted-foreground">
                        {translate("cmr.compute.unknownDomains", {
                          count: plane.unknown_domain_switch_count,
                        })}
                      </p>
                    )}
                </>
              ) : planes.hasNextPage ? (
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={planes.isFetchingNextPage}
                  onClick={() => void planes.fetchNextPage()}
                >
                  {w("继续查找本平面", "Find this plane on the next page")}
                </Button>
              ) : (
                <p className="text-muted-foreground">
                  {w(
                    "此版本未登记该平面的故障域",
                    "Failure domains for this plane are unavailable in this revision",
                  )}
                </p>
              )}
            </div>
          )}
        </section>
      )}
      {(missingAddressTargetIds.length > 0 || routingUnconfirmed) && (
        <section className="mb-4 space-y-1 border-l-2 border-primary/40 pl-3 text-sm">
          {missingAddressTargetIds.length > 0 && (
            <div className="flex flex-wrap items-center gap-x-3">
              <p>
                {t("unconfirmedSwitchAddresses", {
                  count: missingAddressTargetIds.length,
                })}
              </p>
              {can && (
                <Button
                  size="sm"
                  variant="link"
                  className="h-auto p-0"
                  onClick={(event) =>
                    open(
                      {
                        title: t("switchAddressing"),
                        ids: missingAddressTargetIds,
                        editAddresses: true,
                      },
                      event.currentTarget,
                    )
                  }
                >
                  {t("configureAddresses")}
                </Button>
              )}
            </div>
          )}
          {routingUnconfirmed && <p>{t("unconfirmedSpineRouting")}</p>}
        </section>
      )}
      {computeCapacity.length > 0 && (
        <section className="mb-4 overflow-hidden rounded-lg border">
          <h3 className="px-3 py-2.5 text-sm font-semibold">
            {w("SU 规划容量", "Planned SU capacity")}
          </h3>
          <div className="max-h-72 overflow-auto">
            <table className="w-full text-sm">
              <thead className="sticky top-0 bg-muted text-left">
                <tr>
                  {[
                    "SU",
                    w("平面", "Plane"),
                    w("节点", "Nodes"),
                    w("接入 Gbps", "Access Gbps"),
                    w("Leaf 上联 Gbps", "Leaf uplink Gbps"),
                    w("跨 SU 上界 Gbps", "Inter-SU upper bound Gbps"),
                    w("可达 SU", "Reachable SUs"),
                    w("超售比下界", "Oversubscription lower bound"),
                  ].map((label) => (
                    <th
                      className="whitespace-nowrap px-3 py-2 font-medium"
                      key={label}
                    >
                      {label}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody className="divide-y tabular-nums">
                {computeCapacity.map((row) => (
                  <tr
                    key={JSON.stringify([
                      row.network_group,
                      row.unit,
                      row.plane,
                    ])}
                  >
                    <td className="px-3 py-2">{row.unit}</td>
                    <td className="px-3 py-2">{row.plane}</td>
                    <td className="whitespace-nowrap px-3 py-2">
                      {row.planned_nodes} / {row.reference_nodes}
                    </td>
                    <td className="px-3 py-2">
                      {row.access_gbps.toLocaleString()}
                    </td>
                    <td className="px-3 py-2">
                      {row.leaf_uplink_gbps.toLocaleString()}
                    </td>
                    <td className="px-3 py-2">
                      {row.cross_su_upper_bound_gbps?.toLocaleString() ?? "—"}
                    </td>
                    <td className="px-3 py-2">{row.reachable_units ?? "—"}</td>
                    <td className="px-3 py-2">
                      {row.cross_su_oversubscription_lower_bound?.toLocaleString(
                        undefined,
                        { maximumFractionDigits: 2 },
                      ) ?? "—"}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      )}
      {computeSegments.length > 0 && (
        <div className="mb-4 overflow-auto rounded-lg border text-sm">
          <table className="w-full">
            <thead className="bg-muted/40 text-left">
              <tr>
                {[
                  w("计算组", "Compute group"),
                  "Pod",
                  w("平面", "Plane"),
                  "SU",
                  "Rail",
                  w("技术", "Technology"),
                  w("端接", "Links"),
                ].map((label) => (
                  <th className="px-3 py-2 font-medium" key={label}>
                    {label}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody className="divide-y">
              {computeSegments.map((segment) => (
                <tr key={JSON.stringify(segment)}>
                  {[
                    segment.network_group,
                    segment.pod,
                    segment.plane,
                    segment.unit,
                    segment.rail,
                    segment.technology,
                    segment.connections,
                  ].map((value, index) => (
                    <td className="px-3 py-2 tabular-nums" key={index}>
                      {value ?? "—"}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {roceCount > 0 && (
        <p className="mb-2 text-sm">
          {w(
            `RoCEv2 规划端口 · ${roceCount} 个`,
            `Planned RoCEv2 ports · ${roceCount}`,
          )}
        </p>
      )}
      {computeNetworks.map((network) => (
        <p key={network.network_group} className="mb-3 text-sm">
          {[
            network.network_group,
            network.technology === "roce"
              ? "RoCEv2"
              : network.technology === "infiniband"
                ? "InfiniBand"
                : "Ethernet",
            network.roce_mode === "lossless"
              ? w("无损", "Lossless")
              : network.roce_mode,
            network.reference_id,
            network.spine_required == null
              ? undefined
              : network.spine_required
                ? w("规划 Spine 上联", "Planned spine uplinks")
                : w("Leaf 直连", "Direct leaf access"),
          ]
            .filter(Boolean)
            .join(" · ")}
        </p>
      ))}
      {breakoutTargets.length > 0 && (
        <section className="mb-4 rounded-lg border px-4 py-3 text-sm">
          <h3 className="font-semibold">
            {w("端口拆分规划", "Planned port breakout")}
          </h3>
          <p className="mt-1 text-muted-foreground">
            {w(
              `${breakoutTargets.length} 个父口 · ${breakoutMembers} 条通道端接`,
              `${breakoutTargets.length} parent ports · ${breakoutMembers} channel connections`,
            )}
          </p>
          {breakoutIssues.length > 0 && (
            <ul className="mt-2 max-h-48 divide-y overflow-auto">
              {breakoutIssues.map((target) => (
                <li
                  className="flex justify-between gap-3 py-2"
                  key={`${target.asset_id}:${target.parent_port_name}`}
                >
                  <Link to={fabricDeviceDestination(target.asset_id, params)}>
                    {target.parent_port_name}
                  </Link>
                  <span>
                    {target.modes.length
                      ? `${w("拆分模式冲突", "Conflicting modes")} · ${target.modes.join(" / ")}`
                      : w("未登记拆分模式", "Breakout mode missing")}
                  </span>
                </li>
              ))}
            </ul>
          )}
        </section>
      )}
      {oobUplinks.length > 0 && (
        <section className="mb-4 rounded-lg border px-4 py-3 text-sm">
          <h3 className="font-semibold">
            {w("带外接入上联", "Out-of-band access uplinks")}
          </h3>
          <ul className="mt-2 max-h-56 divide-y overflow-auto">
            {oobUplinks.map((uplink) => (
              <li
                className="flex flex-wrap justify-between gap-x-4 py-2"
                key={uplink.asset_id}
              >
                <Link to={fabricDeviceDestination(uplink.asset_id, params)}>
                  {uplink.asset_name}
                </Link>
                <span>
                  {uplink.peer_asset_ids.length}/{uplink.minimum_peers}{" "}
                  {w("个上联对端", "upstream peers")}
                  {uplink.peer_asset_ids.length < uplink.minimum_peers &&
                    ` · ${w("规划缺少上联", "Planned uplink shortage")}`}
                </span>
              </li>
            ))}
          </ul>
        </section>
      )}
      {!!(review || implementation?.implementation_review)?.storage_networks
        ?.length && (
        <section className="mb-4 rounded-lg border px-4 py-3 text-sm">
          <h3 className="font-semibold">
            {w("规划存储网络", "Planned storage networks")}
          </h3>
          <ul className="mt-2 divide-y">
            {(
              review || implementation?.implementation_review
            )?.storage_networks?.map(
              ({
                network_group,
                intent,
                mode,
                minimum_host_gbps,
                minimum_member_count,
              }) => (
                <li
                  key={network_group}
                  className="flex flex-wrap items-baseline gap-x-3 gap-y-1 py-2"
                >
                  <span className="font-medium">
                    {network_group || w("默认网络组", "Default network group")}
                  </span>
                  {mode === "converged" && (
                    <span>
                      {w("与带内管理共网", "Shared with in-band management")}
                    </span>
                  )}
                  {intent && (
                    <>
                      <span>
                        {
                          {
                            custom: w("自定义", "Custom"),
                            ddn_ai400x3: "DDN AI400X3",
                            vast_dase: "VAST DASE",
                            dell_powerscale_f710: "Dell PowerScale F710",
                          }[intent.solution]
                        }
                      </span>
                      <span className="text-muted-foreground">
                        {
                          {
                            ethernet: "Ethernet",
                            roce: "Ethernet / RoCE",
                            infiniband: "InfiniBand",
                          }[intent.transport]
                        }
                        {" · "}
                        {w("设备侧", "Device")} {intent.link_gbps} Gbps
                        {intent.host_link_gbps &&
                          ` · ${w("主机侧", "Host")} ${intent.host_link_gbps} Gbps`}
                        {intent.backend_link_gbps &&
                          ` · ${w("后端", "Backend")} ${intent.backend_link_gbps} Gbps`}
                      </span>
                    </>
                  )}
                  {minimum_host_gbps && (
                    <span>
                      {w("主机最低接入", "Minimum host access")}{" "}
                      {minimum_host_gbps} Gbps
                    </span>
                  )}
                  {minimum_member_count && (
                    <span>
                      {w("最低成员数", "Minimum members")}{" "}
                      {minimum_member_count}
                    </span>
                  )}
                </li>
              ),
            )}
          </ul>
        </section>
      )}
      {bonds.length > 0 && (
        <section className="mb-4 rounded-lg border px-4 py-3 text-sm">
          <div className="flex items-center justify-between gap-3">
            <h3 className="font-semibold">
              {w("计划 Bond 成员", "Planned Bond members")}
            </h3>
            <span className="tabular-nums text-muted-foreground">
              {bonds.length}
            </span>
          </div>
          <ul className="mt-2 max-h-56 divide-y overflow-auto">
            {bonds.map((bond) => (
              <li
                key={bond.bond_id}
                className="grid gap-1 py-2 sm:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]"
              >
                <span className="break-all font-medium">
                  {bond.owner_name || bond.owner_asset_id} ·{" "}
                  {bond.members.length}/{bond.expected_member_count} ·{" "}
                  {
                    new Set(bond.members.map((member) => member.peer_asset_id))
                      .size
                  }{" "}
                  {w("个对端设备", "peer devices")}
                </span>
                <ul className="text-xs text-muted-foreground">
                  {bond.members.map((member) => (
                    <li key={member.connection_id} className="break-all">
                      {member.local_port_name || member.local_port_id} →{" "}
                      {member.peer_name || member.peer_asset_id} /{" "}
                      {member.peer_port_name || member.peer_port_id}
                    </li>
                  ))}
                </ul>
              </li>
            ))}
          </ul>
        </section>
      )}
      <div className="@container">
        <div
          className={`grid overflow-hidden rounded-xl border bg-card ${implementation ? "@3xl:grid-cols-[minmax(0,0.9fr)_minmax(0,1.1fr)]" : ""}`}
        >
          <section
            className={`min-w-0 ${implementation ? "border-b @3xl:border-r @3xl:border-b-0" : ""}`}
            aria-labelledby="fabric-plan-network-groups"
          >
            <div className="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-3 sm:px-5">
              <h3
                id="fabric-plan-network-groups"
                ref={groupHeading}
                tabIndex={-1}
                className="text-sm font-semibold"
              >
                {t(scope ? "roleGroups" : "groups")}
              </h3>
              {linksTotal !== undefined && (
                <span className="text-xs tabular-nums text-muted-foreground">
                  {t("links", { count: linksTotal })}
                </span>
              )}
            </div>
            {groups.length ? (
              <>
                <div
                  className="grid grid-cols-[minmax(0,1fr)_3.25rem_3.5rem] gap-1.5 border-b bg-muted/25 px-4 py-2 text-xs font-medium text-muted-foreground sm:px-5"
                  aria-hidden="true"
                >
                  <span>{t(scope ? "role" : "purposeAndRole")}</span>
                  <span className="text-right">{t("groupDevices")}</span>
                  <span className="text-right">
                    {t(usesLegacyEndpoints ? "groupEndpoints" : "groupLinks")}
                  </span>
                </div>
                <div className="divide-y">
                  {purposeOrder.map((purpose) => {
                    const entries = groups.filter(
                      (group) => group.purpose === purpose,
                    );
                    if (!entries.length) return null;
                    return (
                      <div key={purpose} className="py-0.5">
                        {!scope && entries.length > 1 && (
                          <h4 className="px-4 pt-2.5 pb-0.5 text-xs font-medium text-muted-foreground sm:px-5">
                            {t(purpose)}
                          </h4>
                        )}
                        {entries.map((group) => {
                          const context = groupLabel(group);
                          const countTitle = t(
                            usesLegacyEndpoints
                              ? "groupEndpoints"
                              : "groupLinks",
                          );
                          return (
                            <Button
                              variant="ghost"
                              key={group.key}
                              type="button"
                              aria-pressed={selected?.key === group.key}
                              aria-label={[
                                t(purpose),
                                context,
                                t("devices", { count: group.ids.length }),
                                `${countTitle} ${group.connections}`,
                              ]
                                .filter(Boolean)
                                .join(" · ")}
                              className="grid h-auto min-h-10 w-full grid-cols-[minmax(0,1fr)_3.25rem_3.5rem] justify-start gap-1.5 rounded-none px-4 py-2 text-left whitespace-normal aria-pressed:bg-primary/8 aria-pressed:text-primary focus-visible:ring-inset sm:px-5"
                              onClick={() =>
                                selectGroup(
                                  selected?.key === group.key
                                    ? undefined
                                    : group.key,
                                )
                              }
                            >
                              <span className="min-w-0">
                                {!scope && entries.length === 1 && (
                                  <span>{t(purpose)}</span>
                                )}
                                {context && (
                                  <span
                                    className={
                                      !scope && entries.length === 1
                                        ? "mt-0.5 block break-words text-xs text-muted-foreground"
                                        : "block break-words"
                                    }
                                  >
                                    {context}
                                  </span>
                                )}
                                {(scope || entries.length > 1) && !context && (
                                  <span>
                                    {t(scope ? "roleUnknown" : purpose)}
                                  </span>
                                )}
                              </span>
                              <span className="text-right text-xs tabular-nums">
                                {group.ids.length.toLocaleString()}
                              </span>
                              <span className="text-right text-xs tabular-nums text-muted-foreground">
                                {group.connections.toLocaleString()}
                              </span>
                            </Button>
                          );
                        })}
                      </div>
                    );
                  })}
                </div>
                {selected && (
                  <div className="flex items-center justify-between gap-2 border-t px-3 py-1.5 sm:px-4">
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={(event) =>
                        open(
                          {
                            title: [t(selected.purpose), groupLabel(selected)]
                              .filter(Boolean)
                              .join(" · "),
                            ids: selected.ids,
                          },
                          event.currentTarget,
                        )
                      }
                    >
                      {t("groupMembers")}
                      <ChevronRight className="size-3" aria-hidden="true" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() => selectGroup()}
                    >
                      {t("clearGroup")}
                    </Button>
                  </div>
                )}
              </>
            ) : (
              <p className="px-4 py-4 text-sm text-muted-foreground sm:px-5">
                {t("noGroups")}
              </p>
            )}
          </section>
          {implementation && (
            <section className="min-w-0" aria-labelledby="fabric-plan-findings">
              <div className="flex items-center gap-2 border-b px-4 py-3 sm:px-5">
                <h3 id="fabric-plan-findings" className="text-sm font-semibold">
                  {t("findings")}
                </h3>
                {!pending && !error && checkRows.length > 0 && (
                  <span className="rounded bg-warning/10 px-1.5 py-0.5 text-xs leading-none font-medium text-warning tabular-nums">
                    {checkRows.length}
                  </span>
                )}
              </div>
              {pending ? (
                <p
                  role="status"
                  className="flex items-center gap-2 px-4 py-4 text-sm text-muted-foreground sm:px-5"
                >
                  <Loader2 className="size-4 animate-spin" aria-hidden="true" />
                  {t("reviewing")}
                </p>
              ) : error ? (
                <div className="px-4 py-3 sm:px-5">
                  <ErrorNotice error={error} />
                  <Button
                    variant="outline"
                    size="sm"
                    className="mt-2"
                    onClick={retry}
                  >
                    {t("retryReview")}
                  </Button>
                </div>
              ) : !review ? (
                <p className="px-4 py-4 text-sm text-muted-foreground sm:px-5">
                  {t("noReview")}
                </p>
              ) : checkRows.length ? (
                <ul className="divide-y">
                  {checkRows.map(({ finding, groups: groupKeys }) => {
                    const label = findingLabel(finding.code);
                    const group =
                      groupKeys.size === 1
                        ? groups.find((group) => groupKeys.has(group.key))
                        : undefined;
                    const domain =
                      finding.domain || legacyDomains[finding.code];
                    const action =
                      domain && !linksFindings.has(finding.code)
                        ? parameterAction?.(domain, finding)
                        : undefined;
                    const canEnterAddresses =
                      can && finding.code === "missing_management_address";
                    const inspect = (
                      element: HTMLElement,
                      editAddresses = false,
                    ) =>
                      open(
                        {
                          title: label,
                          ids: finding.asset_ids,
                          finding,
                          editAddresses,
                        },
                        element,
                      );
                    return (
                      <li
                        key={finding.code}
                        className="flex min-h-12 flex-wrap items-center gap-x-2 gap-y-0.5 px-4 py-2 sm:px-5"
                      >
                        <div className="flex min-w-36 flex-1 items-start gap-2 text-sm">
                          <CircleAlert
                            className="mt-0.5 size-4 shrink-0 text-warning"
                            aria-hidden="true"
                          />
                          <div>
                            <p className="font-medium">{label}</p>
                            {!selected && !!groupKeys.size && (
                              <p className="mt-0.5 text-xs text-muted-foreground">
                                {group
                                  ? [t(group.purpose), groupLabel(group)]
                                      .filter(Boolean)
                                      .join(" · ")
                                  : t("affectedGroups", {
                                      count: groupKeys.size,
                                    })}
                              </p>
                            )}
                          </div>
                        </div>
                        <div className="ml-auto flex items-center gap-1">
                          {action || canEnterAddresses ? (
                            <Button
                              variant="link"
                              size="sm"
                              className="px-1.5 text-xs tabular-nums"
                              aria-label={t("affectedDevices", {
                                count: finding.asset_ids.length,
                              })}
                              onClick={(event) => inspect(event.currentTarget)}
                            >
                              {t("devices", {
                                count: finding.asset_ids.length,
                              })}
                            </Button>
                          ) : (
                            <span className="px-1.5 text-xs text-muted-foreground tabular-nums">
                              {t("devices", {
                                count: finding.asset_ids.length,
                              })}
                            </span>
                          )}
                          <Button
                            variant="ghost"
                            size="sm"
                            className="text-primary"
                            onClick={(event) =>
                              action
                                ? action.run()
                                : inspect(
                                    event.currentTarget,
                                    canEnterAddresses,
                                  )
                            }
                          >
                            {action?.label ||
                              t(
                                canEnterAddresses
                                  ? "enterAddresses"
                                  : linksFindings.has(finding.code)
                                    ? "inspectLinks"
                                    : "viewDevices",
                              )}
                            <ChevronRight
                              className="size-3"
                              aria-hidden="true"
                            />
                          </Button>
                        </div>
                      </li>
                    );
                  })}
                </ul>
              ) : (
                <p className="flex items-center gap-2 px-4 py-4 text-sm text-muted-foreground sm:px-5">
                  <CheckCircle2
                    className="size-4 text-success"
                    aria-hidden="true"
                  />
                  {t(selected ? "noGroupFindings" : "noFindings")}
                </p>
              )}
              {implementation.ai_status === "unavailable" &&
                implementation.ai_message && (
                  <p
                    role="status"
                    className="border-t px-4 py-2.5 text-xs text-muted-foreground sm:px-5"
                  >
                    {implementation.ai_message}
                  </p>
                )}
            </section>
          )}
        </div>
      </div>
      <Sheet
        open={!!inspector}
        onOpenChange={(value) => {
          if (!value) setInspector(null);
        }}
      >
        <SheetContent
          className={`w-full overflow-y-auto ${inspector?.editAddresses ? "sm:max-w-5xl" : "sm:max-w-xl"}`}
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            if (returnFocus.current?.isConnected) returnFocus.current.focus();
            else groupHeading.current?.focus();
          }}
        >
          {inspector && (
            <>
              <SheetHeader className="border-b px-5 py-4 pr-11">
                <SheetTitle>
                  {inspector.editAddresses
                    ? t("enterAddresses")
                    : inspector.title}
                </SheetTitle>
                <SheetDescription>
                  {t("devices", { count: inspector.ids.length })}
                </SheetDescription>
              </SheetHeader>
              <div className="space-y-4 px-5 pb-5">
                {inspector.editAddresses ? (
                  <AddressEditor
                    ids={inspector.ids}
                    focusAddress="management"
                    workspace={workspace}
                    queryKey={queryKey}
                    syncPlan={false}
                    onSaved={() => {
                      setInspector(null);
                      onAddressSaved?.();
                    }}
                    onCancel={() => setInspector(null)}
                  />
                ) : (
                  <>
                    <PlanDeviceList
                      key={inspector.ids.join(",")}
                      ids={inspector.ids}
                      queryKey={[...queryKey, workspace.revision]}
                      linkTo={(id) => {
                        const url = fabricDeviceDestination(
                          id,
                          new URLSearchParams(),
                          location.pathname + location.search,
                        );
                        return isSourceFinding && !historical
                          ? `${url}&device_view=ports`
                          : url;
                      }}
                    />
                    {isSourceFinding &&
                      engineering.data?.permissions.includes(
                        "kickoff.import.read",
                      ) && (
                        <Button variant="outline" size="sm" asChild>
                          <Link to="/kickoff/scenarios?scenario=fabric">
                            {t("editSource")}
                            <ArrowUpRight
                              className="size-3.5"
                              aria-hidden="true"
                            />
                          </Link>
                        </Button>
                      )}
                    {!!inspectorFinding?.connection_ids?.length && (
                      <details className="rounded-lg border px-3 py-2 text-sm">
                        <summary className="cursor-pointer rounded focus-visible:outline-ring">
                          {t("affectedLinks", {
                            count: inspectorFinding.connection_ids.length,
                          })}
                        </summary>
                        <ul className="mt-2 max-h-64 divide-y overflow-auto">
                          {inspectorFinding.connection_ids.map((id) => (
                            <li
                              key={id}
                              className="flex items-center justify-between gap-2 py-1"
                            >
                              <code className="break-all text-xs text-muted-foreground">
                                {id}
                              </code>
                              <CopyValue value={id} />
                            </li>
                          ))}
                        </ul>
                      </details>
                    )}
                    <PlanAdviceDetails
                      advice={related}
                      references={implementation?.references || []}
                    />
                  </>
                )}
              </div>
            </>
          )}
        </SheetContent>
      </Sheet>
    </>
  );
}

function PlanDeviceList({
  ids,
  queryKey,
  linkTo,
}: {
  ids: string[];
  queryKey: unknown[];
  linkTo: (id: string) => string;
}) {
  const { t } = useTranslation("translation", { keyPrefix: "fabricPlan" });
  const [page, setPage] = useState(0);
  const pageSize = 24;
  const pageIds = ids.slice(page * pageSize, (page + 1) * pageSize);
  const devices = useQuery({
    queryKey: [...queryKey, "plan-review-devices", pageIds],
    enabled: pageIds.length > 0,
    queryFn: ({ signal }) =>
      api
        .GET("/fabric/devices", {
          signal,
          params: { query: { asset_ids: pageIds.join(","), limit: pageSize } },
        })
        .then(unwrap),
    retry: false,
  });
  const pages = Math.ceil(ids.length / pageSize);
  const unavailable = pageIds.length - (devices.data?.items.length || 0);
  return (
    <div className="space-y-3">
      <ErrorNotice error={devices.error} retry={() => void devices.refetch()} />
      {devices.isLoading && <Skeleton className="h-24 w-full" />}
      {devices.data && (
        <ul className="divide-y rounded-lg border bg-card">
          {devices.data.items.map((device) => (
            <li key={device.ci_id}>
              <Link
                to={linkTo(device.ci_id)}
                className="flex min-h-10 items-center justify-between gap-3 px-3 py-2 text-sm font-medium hover:bg-muted/30 focus-visible:outline-ring focus-visible:-outline-offset-2"
              >
                <span className="min-w-0 break-words">
                  {device.display_name}
                </span>
                <ArrowUpRight
                  className="size-4 shrink-0 text-muted-foreground"
                  aria-hidden="true"
                />
              </Link>
            </li>
          ))}
        </ul>
      )}
      {unavailable > 0 && devices.data && (
        <p className="text-xs text-muted-foreground">
          {t("unavailableDevices", { count: unavailable })}
        </p>
      )}
      {pages > 1 && (
        <div className="flex items-center justify-between gap-2 text-xs text-muted-foreground tabular-nums">
          <Button
            variant="outline"
            size="sm"
            disabled={page === 0}
            onClick={() => setPage(page - 1)}
          >
            {t("previous")}
          </Button>
          {page + 1} / {pages}
          <Button
            variant="outline"
            size="sm"
            disabled={page + 1 >= pages}
            onClick={() => setPage(page + 1)}
          >
            {t("next")}
          </Button>
        </div>
      )}
    </div>
  );
}

export function PlanAdviceDetails({
  advice,
  references,
}: {
  advice: S["FabricPlanAdvice"][];
  references: S["FabricKnowledgeReference"][];
}) {
  const { t } = useTranslation("translation", { keyPrefix: "fabricPlan" });
  const recommendations = [
    ...new Set(advice.map((item) => item.recommendation).filter(Boolean)),
  ];
  const referenceIds = new Set(
    advice.flatMap((item) => item.knowledge_chunk_ids),
  );
  const shownReferences = new Map(
    references
      .filter((ref) => referenceIds.has(ref.chunk_id))
      .map((ref) => [`${ref.canonical_url}#${ref.section || ""}`, ref]),
  );
  if (!recommendations.length) return null;
  return (
    <details className="rounded-lg border px-3 py-2 text-sm">
      <summary className="cursor-pointer rounded font-medium focus-visible:outline-ring">
        <Sparkles
          className="mr-1.5 inline size-3.5 text-primary"
          aria-hidden="true"
        />
        {t("advice")}
      </summary>
      <div className="mt-2 space-y-2 text-xs leading-relaxed text-muted-foreground">
        {recommendations.map((value) => (
          <p key={value}>{value}</p>
        ))}
        {[...shownReferences.values()].map((ref) => {
          const label = [ref.title, ref.section].filter(Boolean).join(" · ");
          return (
            <p key={ref.chunk_id}>
              {/^(https?):\/\//i.test(ref.canonical_url) ? (
                <a
                  className="text-primary hover:underline"
                  href={ref.canonical_url}
                  target="_blank"
                  rel="noreferrer"
                >
                  {label}
                </a>
              ) : (
                label
              )}
            </p>
          );
        })}
      </div>
    </details>
  );
}
