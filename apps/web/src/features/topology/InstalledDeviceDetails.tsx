import { useState } from "react";
import { ExternalLink } from "lucide-react";
import { useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { Button } from "@keel/ui/components/button";
import { Tabs, TabsList, TabsTrigger } from "@keel/ui/components/tabs";
import { Link } from "@/routing";
import { CopyValue, DateValue } from "../admin/common";
import { useEngineeringCopy } from "./CablingTraceShared";
import { installedAssetType } from "./InstalledDevices";
import { QueryState } from "./QueryShared";
import { Choice, type SetView } from "./shared";
import type { S, useTopologySource } from "./query";

const groups = {
  identity: ["external_refs", "placements"],
  hardware: [
    "components",
    "observed_facts",
    "installations",
    "realizations",
    "relationships",
    "mig_resources",
  ],
  software: ["observed_software_facts"],
  network: [
    "network_interface_states",
    "interfaces",
    "ports",
    "network_addressing",
  ],
} as const;
type Group = keyof typeof groups;
type Section = (typeof groups)[Group][number];
type RecordPage = S["CmdbRevisionEngineeringPage"];
type Copy = ReturnType<typeof useEngineeringCopy>;
type Fields = [string, string | number | null | undefined][];
type FactRow = {
  id: string;
  title: string;
  summary?: string | null;
  fields: Fields;
  evidence?: S["CmdbProvenanceRef"][];
};

function sectionLabel(section: Section, c: Copy) {
  const labels = {
    external_refs: ["序列号与标识", "Serial and identifiers"],
    placements: ["现场落位", "Surveyed placement"],
    components: ["实物部件", "Physical components"],
    observed_facts: ["硬件回采值", "Observed inventory"],
    installations: ["槽位安装", "Slot installations"],
    realizations: ["预期部件对应关系", "Expected component matches"],
    relationships: ["PCIe / NVLink 等关系", "PCIe / NVLink relationships"],
    mig_resources: ["MIG 实例", "MIG resources"],
    observed_software_facts: [
      "已安装软件与固件",
      "Installed software and firmware",
    ],
    network_interface_states: ["接口回采状态", "Observed interface state"],
    interfaces: ["逻辑接口", "Logical interfaces"],
    ports: ["物理端口", "Physical ports"],
    network_addressing: ["已回采地址", "Observed addressing"],
  } satisfies Record<Section, [string, string]>;
  return c(...labels[section]);
}

const identifierLabels: Record<string, string> = {
  gpu_uuid: "GPU UUID",
  pci_bdf: "PCI BDF",
  mig_uuid: "MIG UUID",
  mac_address: "MAC",
  ib_guid: "IB GUID",
};

function identifierLabel(type: string, c: Copy) {
  return type === "serial_number"
    ? c("序列号", "Serial number")
    : (identifierLabels[type] ?? type);
}

function rate(value?: number | null) {
  return value == null ? undefined : `${value / 1e9} Gb/s`;
}

function payloadFields(value: unknown, c: Copy): Fields {
  if (typeof value !== "object" || value === null) return [];
  const fields: Fields = [];
  for (const [key, label] of [
    ["component_type", c("类型", "Type")],
    ["model", c("型号", "Model")],
    ["manufacturer", c("厂商", "Manufacturer")],
    ["part_number", c("部件料号", "Part number")],
    ["reported_slot", c("回采槽位", "Reported slot")],
    ["part_number", c("料号", "Part number")],
    ["reported_slot", c("回采槽位", "Reported slot")],
    ["serial_number", c("序列号", "Serial number")],
    ["firmware", c("固件", "Firmware")],
    ["parent_ci_id", c("父级 CI", "Parent CI")],
    ["model_revision_id", c("型号版本", "Model revision")],
    ["slot_id", c("槽位 ID", "Slot ID")],
    ["media_type", c("介质", "Media")],
  ] as const) {
    const field: unknown = Object.getOwnPropertyDescriptor(value, key)?.value;
    if (typeof field === "string" || typeof field === "number")
      fields.push([label, field]);
  }
  const capacity: unknown = Object.getOwnPropertyDescriptor(
    value,
    "capacity_bytes",
  )?.value;
  if (typeof capacity === "number")
    fields.push([
      c("容量", "Capacity"),
      `${new Intl.NumberFormat(undefined, { maximumFractionDigits: 2 }).format(capacity / 2 ** 30)} GiB`,
    ]);
  const refs: unknown = Object.getOwnPropertyDescriptor(
    value,
    "external_refs",
  )?.value;
  if (Array.isArray(refs)) {
    for (const ref of refs) {
      if (
        typeof ref?.identifier_type === "string" &&
        typeof ref.identifier_value === "string"
      )
        fields.push([
          identifierLabel(ref.identifier_type, c),
          ref.identifier_value,
        ]);
    }
  }
  return fields;
}

function rows(page: RecordPage, c: Copy): FactRow[] {
  const owner = c("所属 CI", "Owner CI");
  const parent = c("父级 CI", "Parent CI");
  const type = c("类型", "Type");
  const purpose = c("用途", "Purpose");
  const slot = c("槽位", "Slot");
  const fact = c("事实层", "Fact layer");
  switch (page.section) {
    case "external_refs":
      return page.items.map((v) => ({
        id: v.external_ref_id,
        title: v.identifier_value,
        summary: identifierLabel(v.identifier_type, c),
        fields: [
          [owner, v.ci_id],
          [c("适用范围 CI", "Scope CI"), v.scope_ci_id],
          [c("来源", "Provider"), v.provider],
          [c("来源版本", "Source revision"), v.source_revision],
          [c("绑定状态", "Verification"), v.verification_state],
          [c("证据", "Evidence"), v.evidence_ref],
        ],
      }));
    case "placements":
      return page.items.map((v) => ({
        id: v.placement_id,
        title: `U${v.u_start} · ${v.u_height}U`,
        summary: v.mounting_face,
        fields: [
          [c("机柜 CI", "Rack CI"), v.rack_id],
          [owner, v.asset_id],
          [fact, v.fact_state],
        ],
        evidence: v.provenance,
      }));
    case "components":
      return page.items.map((v) => ({
        id: v.ci_id,
        title: v.display_name,
        summary: v.component_type,
        fields: [
          [parent, v.parent_display_name ?? v.parent_ci_id],
          [slot, v.slot_name ?? v.slot_id],
          [c("型号版本", "Model revision"), v.model_revision_id],
          [fact, v.fact_state],
        ],
        evidence: v.provenance,
      }));
    case "observed_facts":
      return page.items.map((v) => ({
        id: v.fact_id,
        title: v.field_path,
        summary: v.ci_id,
        fields: [[owner, v.ci_id], ...payloadFields(v.value, c)],
        evidence: [v.provenance],
      }));
    case "installations":
      return page.items.map((v) => ({
        id: v.installation_id,
        title: v.component_display_name ?? v.component_id,
        summary: v.slot_name ?? v.slot_id,
        fields: [
          [c("部件 CI", "Component CI"), v.component_id],
          [slot, v.slot_id],
          [c("证据", "Evidence"), v.evidence_ref],
        ],
      }));
    case "realizations":
      return page.items.map((v) => ({
        id: v.realization_id,
        title: v.component_display_name ?? v.component_id,
        summary: c("已核对的部件", "Matched component"),
        fields: [
          [c("部件 CI", "Component CI"), v.component_id],
          [c("预期部件 ID", "Expected component ID"), v.expectation_id],
          [fact, v.fact_state],
        ],
        evidence: v.provenance,
      }));
    case "relationships":
      return page.items.map((v) => ({
        id: v.relationship_id,
        title: v.relationship_type,
        summary: `${v.from_display_name ?? v.from_ci_id} → ${v.to_display_name ?? v.to_ci_id}`,
        fields: [
          [c("起点 CI", "Source CI"), v.from_ci_id],
          [c("终点 CI", "Target CI"), v.to_ci_id],
          [c("方向", "Direction"), v.direction],
          [
            c("技术", "Technology"),
            typeof v.attributes?.technology === "string"
              ? v.attributes.technology
              : undefined,
          ],
          [
            c("额定带宽", "Bandwidth"),
            typeof v.attributes?.bandwidth_bps === "number"
              ? rate(v.attributes.bandwidth_bps)
              : undefined,
          ],
          [fact, v.fact_state],
        ],
        evidence: v.provenance,
      }));
    case "mig_resources":
      return page.items.map(({ resource: v, provenance }) => ({
        id: v.resource_ci_id,
        title: v.profile,
        summary: `GI ${v.gi_id}${v.compute_instance_id == null ? "" : ` · CI ${v.compute_instance_id}`}`,
        fields: [
          ["MIG UUID", v.mig_uuid],
          [c("物理 GPU CI", "Physical GPU CI"), v.parent_gpu_ci_id],
          [c("父 GI", "Parent GI"), v.parent_gi_ci_id],
          [type, v.entity_family],
          [c("采集代次", "Generation"), v.generation],
        ],
        evidence: provenance,
      }));
    case "observed_software_facts": {
      const labels: Record<string, string> = {
        os: "OS",
        kernel: c("内核", "Kernel"),
        gpu_driver: c("GPU 驱动", "GPU driver"),
        cuda: "CUDA",
        nccl: "NCCL",
        bios: "BIOS",
        bmc_firmware: "BMC",
        nic_firmware: c("网卡固件", "NIC firmware"),
        gpu_firmware: c("GPU 固件", "GPU firmware"),
        dpu_firmware: c("DPU 固件", "DPU firmware"),
        nic_driver: c("网卡驱动", "NIC driver"),
        ofed: "OFED",
        doca: "DOCA",
      };
      return page.items.map((v) => ({
        id: v.fact_id,
        title: labels[v.software_family] ?? v.software_family,
        summary: v.version,
        fields: [
          [owner, v.ci_id],
          [c("部件 CI", "Component CI"), v.component_ci_id],
          [fact, v.fact_state],
        ],
        evidence: [v.provenance],
      }));
    }
    case "interfaces":
      return page.items.map((v) => ({
        id: v.interface_id,
        title: v.name,
        summary: v.mac_address,
        fields: [
          [type, v.interface_kind],
          [purpose, v.network_purpose],
          ["MAC", v.mac_address],
          [c("对应物理端口", "Physical port"), v.port_name ?? v.port_id],
          [c("部件 CI", "Component CI"), v.component_id],
        ],
        evidence: v.provenance,
      }));
    case "ports":
      return page.items.map((v) => ({
        id: v.port_id,
        title: v.name,
        summary: rate(v.oper_speed_bps) ?? v.port_kind,
        fields: [
          [type, v.port_kind],
          [c("部件 CI", "Component CI"), v.component_id],
          [
            c("支持速率", "Supported rates"),
            v.supported_speed_bps.map(rate).join(" / "),
          ],
          [c("配置速率", "Configured rate"), rate(v.configured_speed_bps)],
          [c("实际速率", "Operating rate"), rate(v.oper_speed_bps)],
          ["IB GUID", v.ib_port_guid],
        ],
        evidence: v.provenance,
      }));
    case "network_interface_states":
      return page.items.map((v) => ({
        id: v.period_id,
        title: v.interface_name ?? v.interface_id ?? v.display_name,
        summary: [
          v.oper_state === "up"
            ? c("链路已连接", "Link up")
            : v.oper_state === "down"
              ? c("链路未连接", "Link down")
              : c("链路状态未知", "Link state unknown"),
          rate(v.oper_speed_bps),
          v.mac_address,
        ]
          .filter(Boolean)
          .join(" · "),
        fields: [
          [c("接口 ID", "Interface ID"), v.interface_id],
          [c("端口 ID", "Port ID"), v.port_id],
          ["MAC", v.mac_address],
          [c("实际地址", "Observed addresses"), v.observed_cidrs?.join(" · ")],
          [
            c("实际路由", "Observed routes"),
            v.observed_routes
              ?.map((route) =>
                [
                  route.destination,
                  route.gateway ? `→ ${route.gateway}` : undefined,
                  `${c("表", "table")} ${route.table}`,
                  route.preferred_source &&
                    `${c("源", "src")} ${route.preferred_source}`,
                  route.metric != null && `metric ${route.metric}`,
                  route.weight != null && `weight ${route.weight}`,
                ]
                  .filter(Boolean)
                  .join(" "),
              )
              .join(" · "),
          ],
        ],
        evidence: v.provenance,
      }));
    case "network_addressing":
      return page.items.flatMap((v) =>
        (v.configuration?.addressing ?? []).map((a) => ({
          id: v.period_id,
          title: a.interface_name,
          summary: a.addresses.join(" · "),
          fields: [
            [purpose, a.purpose],
            ["VRF", a.vrf],
            [c("网关", "Gateway"), a.gateway],
            [c("接口 ID", "Interface ID"), v.interface_id],
          ],
          evidence: v.provenance,
        })),
      );
    default:
      return [];
  }
}

function FieldList({ fields }: { fields: Fields }) {
  return (
    <dl className="topo-definition text-xs">
      {fields
        .filter(([, value]) => value != null && value !== "")
        .map(([key, value], index) => (
          <div className="contents" key={index}>
            <dt>{key}</dt>
            <dd className="break-all">{value}</dd>
          </div>
        ))}
    </dl>
  );
}

export function InstalledDeviceDetails({
  source,
  node,
  delivery,
  set,
}: {
  source: ReturnType<typeof useTopologySource>;
  node: S["TopologyNode"];
  delivery?: S["ProvisionDelivery"];
  set: SetView;
}) {
  const c = useEngineeringCopy();
  const [group, setGroup] = useState<Group>("identity");
  const [section, setSection] = useState<Section>("external_refs");
  const [cursor, setCursor] = useState<string>();
  const asset = node.asset;
  const records = useQuery({
    queryKey: [...source.key, "installed-device", asset.ci_id, section, cursor],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/cmdb/revisions/{revisionId}/engineering", {
          params: {
            path: { revisionId: source.source.cmdb_revision_id },
            query: {
              section,
              provision_delivery_id: delivery?.delivery_id,
              asset_id: asset.ci_id,
              cursor,
              limit: section === "external_refs" ? 32 : 15,
            },
          },
          signal,
        }),
      ),
    retry: false,
    staleTime: 60_000,
  });
  const available = records.data ? rows(records.data, c) : [];
  const gpu = node.component_counts?.find((v) => v.component_type === "gpu");
  return (
    <div className="space-y-3 px-4 pb-4">
      <div className="space-y-1">
        <h2 className="break-all text-sm font-semibold">
          {asset.display_name}
        </h2>
        <p className="text-xs text-muted-foreground">
          {installedAssetType(asset.asset_type, c)}
          {asset.model_name && ` · ${asset.model_name}`}
        </p>
        <div className="flex items-center gap-1">
          <span className="break-all font-mono text-xs">{asset.ci_id}</span>
          <CopyValue value={asset.ci_id} />
        </div>
      </div>
      <FieldList
        fields={[
          [
            node.placement?.fact_state === "planned"
              ? c("规划落位", "Planned placement")
              : c("现场落位", "Surveyed placement"),
            node.placement
              ? `${node.placement.rack_name ?? node.placement.rack_id} · U${node.placement.u_start}`
              : c("未回采", "No observation"),
          ],
          [c("实际 GPU", "Observed GPUs"), gpu?.count],
          [c("型号预期 GPU", "Model-expected GPUs"), node.expected_gpu_count],
          [c("型号版本", "Model revision"), asset.model_revision_id],
          [c("装配父级 CI", "Assembly parent CI"), asset.parent_asset_id],
        ]}
      />
      <div className="flex flex-wrap items-center gap-2 border-y py-2">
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
            {c("打开现场机柜", "Open surveyed rack")}
          </Button>
        )}
        <Button
          size="sm"
          variant="outline"
          onClick={() =>
            set({
              view: "cabling",
              mode: "panel",
              owner: asset.ci_id,
              port: null,
              member: null,
              selected: null,
            })
          }
        >
          {c("定位实际端口", "Find observed ports")}
        </Button>
        {delivery &&
          source.context.data?.permissions.includes("provision.read") && (
            <Button size="sm" variant="ghost" asChild>
              <Link
                to={`/projects/${source.source.project_id}/provision/workbench/results?batch_id=${delivery.batch_id}&section=delivery`}
              >
                {c("装机批次", "Installation batch")}{" "}
                <ExternalLink className="size-3" />
              </Link>
            </Button>
          )}
      </div>
      <Tabs
        value={group}
        onValueChange={(value) => {
          const next = value as Group;
          setGroup(next);
          setSection(groups[next][0]);
          setCursor(undefined);
        }}
      >
        <TabsList className="h-auto w-full flex-wrap">
          <TabsTrigger value="identity">{c("身份", "Identity")}</TabsTrigger>
          <TabsTrigger value="hardware">{c("硬件", "Hardware")}</TabsTrigger>
          <TabsTrigger value="software">{c("软件", "Software")}</TabsTrigger>
          <TabsTrigger value="network">{c("网络", "Network")}</TabsTrigger>
        </TabsList>
      </Tabs>
      {groups[group].length > 1 && (
        <Choice
          label={c("实际记录分区", "Observed record section")}
          options={groups[group].map((id) => ({
            id,
            label: sectionLabel(id, c),
          }))}
          value={section}
          onChange={(value) => {
            setSection(value as Section);
            setCursor(undefined);
          }}
        />
      )}
      <div className="max-h-[49vh] divide-y overflow-y-auto">
        <QueryState query={records} />
        {records.data && !available.length && (
          <p className="py-4 text-xs text-muted-foreground">
            {c(
              "本次交付快照未捕获该类记录",
              "This delivery snapshot has no records in this section",
            )}
          </p>
        )}
        {available.map((record) => (
          <details
            key={record.id}
            data-installed-record={record.id}
            className="py-2"
          >
            <summary className="cursor-pointer break-all py-1 text-sm font-medium">
              {record.title}
              {record.summary && (
                <span className="ml-2 text-xs font-normal text-muted-foreground">
                  {record.summary}
                </span>
              )}
            </summary>
            <div className="space-y-2 pl-2 pt-2">
              <div className="flex items-center gap-1">
                <span className="break-all font-mono text-xs">{record.id}</span>
                <CopyValue value={record.id} />
              </div>
              <FieldList fields={record.fields} />
              {record.evidence?.map((ref, index) => (
                <div
                  key={`${ref.evidence_ref}/${index}`}
                  className="space-y-1 border-t pt-2 text-xs text-muted-foreground"
                >
                  <span>
                    {ref.source_system} · <DateValue value={ref.observed_at} />
                  </span>
                  <div className="flex items-center gap-1">
                    <span className="break-all font-mono">
                      {ref.evidence_ref}
                    </span>
                    <CopyValue value={ref.evidence_ref} />
                  </div>
                </div>
              ))}
            </div>
          </details>
        ))}
      </div>
      {records.data && (cursor || records.data.next_cursor) && (
        <div className="flex justify-end gap-2">
          <Button
            size="sm"
            variant="ghost"
            disabled={!cursor}
            onClick={() => setCursor(undefined)}
          >
            {c("首页", "First page")}
          </Button>
          <Button
            size="sm"
            variant="outline"
            disabled={!records.data.next_cursor}
            onClick={() => setCursor(records.data?.next_cursor ?? undefined)}
          >
            {c("下一页", "Next page")}
          </Button>
        </div>
      )}
    </div>
  );
}
