import { useState, type ReactNode } from "react";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { Tabs, TabsList, TabsTrigger } from "@keel/ui/components/tabs";
import { ArrowLeft, ChevronRight } from "lucide-react";
import { useTranslation } from "react-i18next";
import { QueryState } from "./QueryShared";
import { NVL72Connections } from "./NVL72Connections";
import { RackInformation } from "./RackInformation";
import { rackPlanningPower, rackPowerSettings } from "./rackPlanningPower";
import {
  useSubgraph,
  type S,
  type useConnections,
  type useTopologySource,
} from "./query";
import {
  assemblyExpectedGPUs,
  assemblyPosition,
  assemblyTemplateFor,
  sourceAssemblyStart,
  type RackNode,
} from "./rack-scale";
import type { SetView } from "./shared";

const objectTabs = {
  rack_scale_system: ["assets", "cabling", "power", "installation"],
  compute_tray: ["composition", "cabling", "management"],
  switch_tray: ["interconnect", "cabling"],
  switch: ["cabling", "management"],
  power_shelf: ["power", "cabling"],
  pdu: ["power", "management"],
  ups: ["power", "management"],
  patch_panel: ["cabling", "management"],
} as const;

type Tab = (typeof objectTabs)[keyof typeof objectTabs][number] | "evidence";

export function nvl72DetailTab(type: string, requested: string | null): Tab {
  const tabs: readonly Tab[] = objectTabs[type as keyof typeof objectTabs] ?? [
    "management",
  ];
  const preferred = requested === "capacity" ? "installation" : requested;
  return preferred === "evidence" || tabs.includes(preferred as Tab)
    ? (preferred as Tab)
    : tabs[0];
}

type Entry = [label: string, value: ReactNode];

function Facts({
  title,
  entries,
  empty,
}: {
  title: string;
  entries: Entry[];
  empty?: string;
}) {
  const populated = entries.filter(
    ([, value]) => value != null && value !== "",
  );
  if (!populated.length && !empty) return null;
  return (
    <section>
      <h4 className="mb-1.5 text-xs font-semibold">{title}</h4>
      {populated.length ? (
        <dl className="divide-y text-xs">
          {populated.map(([label, value]) => (
            <div
              className="grid grid-cols-[minmax(0,2fr)_minmax(0,3fr)] items-start gap-3 py-2"
              key={label}
            >
              <dt className="text-muted-foreground">{label}</dt>
              <dd className="min-w-0 break-words text-right font-medium tabular-nums">
                {value}
              </dd>
            </div>
          ))}
        </dl>
      ) : empty ? (
        <p className="py-2 text-xs text-muted-foreground">{empty}</p>
      ) : null}
    </section>
  );
}

const kilo = (value: number | null | undefined) =>
  value == null ? null : `${value / 1000} kW`;
const withUnit = (value: number | string | null | undefined, unit: string) =>
  value == null || value === "" ? null : `${value} ${unit}`;

export function NVL72Details({
  source,
  node,
  root,
  rack,
  members,
  summary,
  templateRackId,
  tab,
  setTab,
  set,
  onRack,
  connections,
  connectionGroup,
  onGroup,
}: {
  source: ReturnType<typeof useTopologySource>;
  node: RackNode;
  root: RackNode;
  rack: RackNode;
  members: RackNode[];
  summary?: S["TopologyRackSummary"] | null;
  templateRackId?: string;
  tab: Tab;
  setTab: (tab: string | null) => void;
  set: SetView;
  onRack: () => void;
  connections: ReturnType<typeof useConnections>;
  connectionGroup?: S["TopologyNvl72Group"];
  onGroup: (group: S["TopologyNvl72Group"] | null) => void;
}) {
  const { t, i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const w = (a: string, b: string) => (zh ? a : b);
  const type = node.asset.asset_type;
  const isRoot = node.asset.asset_id === root.asset.asset_id;
  const planning = source.source.stage === "planning";
  const template = assemblyTemplateFor(node, root);
  const planningPosition = assemblyPosition(
    node,
    summary?.planned_rack_height_u ?? summary?.rack_height_u,
    planning,
    root,
    templateRackId,
  );
  const start =
    node.placement?.u_start ??
    (planning ? sourceAssemblyStart(node) : undefined);
  const height = node.placement?.u_height ?? planningPosition?.u_height;
  const face =
    node.placement?.mounting_face ??
    (planning && node.asset.fact_state === "planned"
      ? node.asset.source_details?.mounting_face
      : undefined);
  const faceLabel = (
    {
      front: w("正面", "Front"),
      rear: w("背面", "Rear"),
      both: w("双面", "Both"),
    } as Record<string, string>
  )[face ?? ""];
  const [partsOpen, setPartsOpen] = useState(false);
  const [returnTab, setReturnTab] = useState<Tab | null>(null);

  const full = useSubgraph(
    source,
    {
      root_id: node.asset.asset_id,
      q: node.asset.asset_id,
      view: "assets",
      limit: 1,
      detail: "full",
      network_scope: undefined,
    },
    node.details_deferred &&
      (tab === "management" || tab === "power" || tab === "composition"),
  );
  const details = full.data?.nodes[0] ?? node;
  const spec = details.model?.specification;
  const infrastructure = spec?.infrastructure;
  const ext = root.model?.specification.extensions;
  const modelPowerProfiles = Array.isArray(ext?.power_profiles)
    ? ext.power_profiles
    : [];
  const approximatePower = modelPowerProfiles.find(
    (profile) =>
      profile &&
      profile.basis === "approximate" &&
      typeof profile.power_w === "number",
  );
  const importDetails = details.asset.source_details;
  const engineering = importDetails?.engineering;
  const projectMeasure = (key: Parameters<typeof rackPlanningPower>[0]) => {
    const power = rackPlanningPower(
      key,
      importDetails,
      rack.asset.source_details,
    );
    return power ? withUnit(power.value, power.unit) : null;
  };
  const reference = (key: string) =>
    typeof ext?.[key] === "number" ? (ext[key] as number) : null;
  const info = full.isEnabled && full.isFetching && !full.data;
  const tabs: readonly Tab[] = objectTabs[type as keyof typeof objectTabs] ?? [
    "management",
  ];
  const labels: Record<string, string> = {
    rack_scale_system: w("整柜系统", "Rack-scale system"),
    compute_tray: w("计算托盘", "Compute tray"),
    switch_tray: w("NVLink 交换托盘", "NVLink switch tray"),
    switch: w("管理交换机", "Management switch"),
    power_shelf: w("电源架", "Power shelf"),
    pdu: "PDU",
    ups: "UPS",
    patch_panel: w("配线架", "Patch panel"),
  };
  const label = labels[type] ?? node.asset.device_role ?? t("rack.type");
  const tabLabels: Record<Tab, string> = {
    assets: w("整柜概览", "Overview"),
    cabling:
      type === "switch"
        ? w("端口与上联", "Ports & uplinks")
        : type === "switch_tray"
          ? w("管理与固件", "Management & firmware")
          : type === "power_shelf"
            ? w("管理与监控", "Management & monitoring")
            : isRoot
              ? w("网络", "Network")
              : w("网络接口", "Network interfaces"),
    composition: w("硬件组成", "Hardware"),
    interconnect: w("NVLink 互联", "NVLink"),
    power:
      type === "power_shelf"
        ? w("供电", "Power feed")
        : isRoot
          ? w("配电与冷却", "Power & cooling")
          : w("回路与负载", "Feeds & load"),
    installation: w("安装与空间", "Space"),
    management:
      type === "compute_tray"
        ? w("装机与固件", "Provisioning")
        : w("设备信息", "Device"),
    evidence: w("型号与依据", "Model & evidence"),
  };
  const embed = (part: "composition" | "cabling" | "evidence") => (
    <RackInformation
      embedded
      source={source}
      rackId={rack.asset.asset_id}
      node={details}
      rackNode={rack}
      tab={part}
      setTab={setTab}
      set={set}
    />
  );
  const identityFields: Entry[] = [
    [
      w("设备型号", "Device model"),
      node.asset.model_name ?? importDetails?.model_name,
    ],
    [
      w("序列号", "Serial number"),
      node.asset.primary_serial ?? details.asset.primary_serial,
    ],
    [
      w("设备角色", "Role"),
      node.asset.device_role ?? importDetails?.device_role,
    ],
    [w("管理接口", "Management interface"), engineering?.management_interface],
    [
      w("管理地址 · 规划", "Management address · planned"),
      planning ? engineering?.management_ip : null,
    ],
  ];
  const positionFields: Entry[] = [
    [w("起始 U 位", "Starting U"), start != null ? `U${start}` : null],
    [
      w("占高", "Height"),
      height != null
        ? `${height}U${!node.placement && node.asset.source_details?.u_height == null ? w(" · 型号预期", " · model expected") : ""}`
        : start != null
          ? w("待确认", "Unconfirmed")
          : null,
    ],
    [w("安装面", "Mounting face"), faceLabel],
  ];

  return (
    <aside
      className="flex min-h-0 min-w-0 flex-col overflow-hidden border-t bg-surface xl:border-l xl:border-t-0"
      data-testid="nvl72-details"
      data-nvl72-detail-type={type}
    >
      <header className="shrink-0 border-b px-4 pt-3 pb-2">
        <div className="mb-2 flex items-center justify-between gap-2">
          <div className="text-xs font-medium text-muted-foreground">
            {label}
          </div>
          {!isRoot && (
            <Button
              variant="ghost"
              size="sm"
              className="h-6 gap-1 px-1.5 text-xs"
              onClick={onRack}
            >
              <ArrowLeft className="size-3.5" /> {w("整柜", "Rack")}
            </Button>
          )}
        </div>
        <h3 className="break-words text-sm font-semibold">
          {node.asset.display_name}
        </h3>
        <div className="mt-2 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
          <span>
            {rack.asset.display_name}
            {start != null ? ` · U${start}` : ""}
          </span>
          <Badge variant="outline">{t(`topo.${node.asset.fact_state}`)}</Badge>
        </div>
      </header>
      <Tabs
        value={tab === "evidence" ? "" : tab}
        onValueChange={setTab}
        className="shrink-0 border-b"
      >
        <TabsList className="h-auto w-full flex-wrap justify-start gap-0.5 rounded-none bg-transparent px-2 py-1">
          {tabs.map((key) => (
            <TabsTrigger
              className="h-7 shrink-0 px-2 text-xs"
              key={key}
              value={key}
            >
              {tabLabels[key]}
            </TabsTrigger>
          ))}
        </TabsList>
      </Tabs>
      <div className="min-h-0 flex-1 overflow-auto">
        {info && (
          <div className="px-4 pt-3" role="status">
            <span className="text-xs text-muted-foreground">
              {w("正在加载设备资料…", "Loading device details…")}
            </span>
          </div>
        )}
        {full.isEnabled && full.error && tab !== "evidence" && (
          <div className="p-4">
            <QueryState query={full} />
          </div>
        )}
        {tab === "assets" && (
          <div className="space-y-4 p-4">
            <Facts
              title={w("整柜组成", "Rack assembly")}
              entries={[
                ...(
                  [
                    "compute_tray",
                    "switch_tray",
                    "power_shelf",
                    "switch",
                  ] as const
                ).map((kind, i): Entry => [
                  [
                    w("计算托盘", "Compute trays"),
                    w("NVLink 交换托盘", "NVLink switch trays"),
                    w("电源架", "Power shelves"),
                    w("管理交换机", "Management switches"),
                  ][i],
                  members.filter((member) => member.asset.asset_type === kind)
                    .length,
                ]),
                [
                  w("型号预期 GPU", "Model-expected GPUs"),
                  assemblyExpectedGPUs(root),
                ],
                [
                  w("登记实物 GPU", "Registered physical GPUs"),
                  summary?.registered_gpu_count,
                ],
              ]}
            />
            <Facts
              title={w("当前规划", "Current plan")}
              entries={[
                [
                  w("规划柜高", "Planned rack height"),
                  withUnit(summary?.planned_rack_height_u, "U"),
                ],
                [
                  w("单柜可用功率", "Available rack power"),
                  projectMeasure("capacity"),
                ],
                [w("规划负载", "Planned load"), projectMeasure("planned_load")],
                [w("供电余量", "Planned headroom"), projectMeasure("headroom")],
              ]}
            />
          </div>
        )}
        {tab === "installation" && (
          <div className="space-y-4 p-4">
            <Facts
              title={w("柜体与位置", "Enclosure & location")}
              entries={[
                [
                  w("规划柜高", "Planned rack height"),
                  withUnit(summary?.planned_rack_height_u, "U"),
                ],
                [
                  w("登记柜高", "Registered rack height"),
                  withUnit(summary?.rack_height_u, "U"),
                ],
                [
                  w("正式落位占用", "Registered placement occupancy"),
                  summary?.placement_count
                    ? withUnit(summary.occupied_u, "U")
                    : null,
                ],
                [
                  w("宽 × 深 × 高", "W × D × H"),
                  [spec?.width_mm, spec?.depth_mm, spec?.height_mm].every(
                    (v) => v != null,
                  )
                    ? `${spec?.width_mm} × ${spec?.depth_mm} × ${spec?.height_mm} mm`
                    : w("外形未完整登记", "Dimensions incomplete"),
                ],
                [
                  w("规划 X / Y", "Planned X / Y"),
                  summary?.spatial?.x_m != null && summary.spatial.y_m != null
                    ? `${summary.spatial.x_m} / ${summary.spatial.y_m} m`
                    : null,
                ],
                [w("机房", "Room"), summary?.spatial?.room],
                [
                  w("朝向", "Facing"),
                  summary?.spatial?.facing === "positive_y"
                    ? "+Y"
                    : summary?.spatial?.facing === "negative_y"
                      ? "−Y"
                      : null,
                ],
              ]}
            />
          </div>
        )}
        {tab === "composition" && (
          <>
            <div className="space-y-4 p-4">
              <Facts
                title={w("柜内位置", "Mounting position")}
                entries={positionFields}
              />
              <Facts
                title={w("型号预期", "Model expectations")}
                empty={w(
                  "当前型号未登记单托盘部件明细",
                  "Per-tray template details are unrecorded",
                )}
                entries={(details.model?.component_templates ?? []).map((c) => [
                  c.template_path,
                  c.quantity,
                ])}
              />
              <Facts
                title={w("登记实物", "Registered hardware")}
                empty={w(
                  "尚无该托盘的实物组件记录",
                  "No physical components recorded for this tray",
                )}
                entries={(details.component_counts ?? []).map((c) => [
                  c.component_type.toUpperCase(),
                  c.count,
                ])}
              />
              <Button
                size="sm"
                variant="outline"
                className="gap-1.5"
                onClick={() => setPartsOpen(!partsOpen)}
                aria-expanded={partsOpen}
              >
                <ChevronRight className="size-3.5" />
                {w("组件明细", "Component details")}
              </Button>
            </div>
            {partsOpen && embed("composition")}
          </>
        )}
        {tab === "interconnect" && (
          <div className="space-y-4 p-4">
            <Facts
              title={w("柜内互联", "Rack interconnect")}
              entries={[
                members.some(
                  (member) => member.asset.asset_id === node.asset.asset_id,
                )
                  ? [w("所属整柜", "Rack system"), root.asset.display_name]
                  : [w("所在机柜", "Cabinet"), rack.asset.display_name],
                [
                  w("互联代际 · 型号", "Interconnect generation · model"),
                  typeof ext?.interconnect_generation === "string"
                    ? ext.interconnect_generation
                    : null,
                ],
                ...positionFields,
              ]}
            />
            <Facts
              title={w("NVSwitch 组成", "NVSwitch hardware")}
              empty={w(
                "当前托盘未登记 NVSwitch 组件明细",
                "No per-tray NVSwitch components recorded",
              )}
              entries={[
                [
                  w("型号预期", "Model expected"),
                  details.model?.component_templates?.find(
                    (c) => c.component_type === "nvswitch",
                  )?.quantity,
                ],
                [
                  w("实物登记", "Registered physical"),
                  details.component_counts?.find(
                    (c) => c.component_type === "nvswitch",
                  )?.count,
                ],
              ]}
            />
            {embed("cabling")}
          </div>
        )}
        {tab === "power" && (
          <div className="space-y-4 p-4">
            {isRoot ? (
              <>
                <Facts
                  title={w("项目供电与冷却", "Project power & cooling")}
                  empty={w(
                    "暂无项目供电预算",
                    "No project power budget recorded",
                  )}
                  entries={[
                    [
                      w("单柜可用功率", "Available rack power"),
                      projectMeasure("capacity"),
                    ],
                    ...rackPowerSettings(rack.asset.source_details, w),
                    [
                      w("规划负载", "Planned load"),
                      projectMeasure("planned_load"),
                    ],
                    [
                      w("规划余量", "Planned headroom"),
                      projectMeasure("headroom"),
                    ],
                    [
                      w("冷却方式", "Cooling"),
                      engineering?.["location.rack_power.cooling_class"],
                    ],
                  ]}
                />
                <Facts
                  title={w("型号规格", "Model specifications")}
                  entries={[
                    [
                      w("型号最大功率", "Model maximum power"),
                      kilo(infrastructure?.maximum_power_w),
                    ],
                    [
                      w("型号典型功率", "Model typical power"),
                      kilo(infrastructure?.typical_power_w),
                    ],
                    [
                      w(
                        "型号参考功耗（约）",
                        "Approximate model reference power",
                      ),
                      kilo(approximatePower?.power_w),
                    ],
                    [
                      w("供电冗余 · 型号预期", "Power redundancy · model"),
                      typeof ext?.power_redundancy === "string"
                        ? ext.power_redundancy
                        : null,
                    ],
                    [
                      w("冷却 · 型号", "Cooling · model"),
                      typeof ext?.cooling === "string" ? ext.cooling : null,
                    ],
                  ]}
                />
              </>
            ) : (
              <>
                <Facts
                  title={w("设备供电", "Device power")}
                  entries={[
                    ...positionFields,
                    [
                      w("AC 输入电压", "AC input voltage"),
                      infrastructure?.input_voltage_min_v != null &&
                      infrastructure.input_voltage_max_v != null
                        ? `${infrastructure.input_voltage_min_v}–${infrastructure.input_voltage_max_v} V`
                        : null,
                    ],
                    [
                      w("额定输出 · 设备型号", "Rated output · device model"),
                      kilo(infrastructure?.output_power_w),
                    ],
                    [
                      w("额定容量", "Rated apparent power"),
                      withUnit(infrastructure?.rated_power_va, "VA"),
                    ],
                    [
                      w("输入相数", "Input phases"),
                      infrastructure?.phase_count,
                    ],
                    [w("输出接口", "Outlet type"), infrastructure?.outlet_type],
                    [
                      w("输出接口数量", "Outlets"),
                      infrastructure?.outlet_count,
                    ],
                    [
                      w("上游馈电", "Upstream feed"),
                      w(
                        "当前快照未提供馈电关系",
                        "Feed relationships unavailable at this revision",
                      ),
                    ],
                  ]}
                />
                {type === "power_shelf" && template && (
                  <Facts
                    title={w(
                      "整柜型号的电源架预期",
                      "Rack model power shelf expectations",
                    )}
                    entries={[
                      [
                        w("单架额定输出", "Rated output per shelf"),
                        kilo(reference("power_shelf_rated_output_w")),
                      ],
                      [
                        w("每架 PSU", "PSUs per shelf"),
                        reference("power_shelf_supply_count"),
                      ],
                      [
                        w("单 PSU 额定输出", "Rated output per PSU"),
                        kilo(reference("power_supply_rated_output_w")),
                      ],
                    ]}
                  />
                )}
              </>
            )}
          </div>
        )}
        {tab === "management" && (
          <div className="space-y-4 p-4">
            <Facts
              title={w("设备身份与管理", "Identity & management")}
              entries={identityFields}
            />
            <Facts
              title={w("安装位置", "Mounting position")}
              empty={w("尚无落位信息", "No placement information recorded")}
              entries={positionFields}
            />
            {type === "compute_tray" && (
              <Facts
                title={w("装机记录", "Provisioning")}
                empty={w(
                  "当前快照无可展示的装机或固件记录",
                  "No provisioning or firmware records available in this snapshot",
                )}
                entries={[]}
              />
            )}
          </div>
        )}
        {tab === "cabling" &&
          (isRoot ? (
            <NVL72Connections
              summary={connections}
              group={connectionGroup}
              onGroup={onGroup}
              onResetScope={() => onGroup(null)}
              zh={zh}
            />
          ) : (
            <>
              {(type === "switch_tray" || type === "power_shelf") && (
                <div className="px-4 py-3">
                  <Facts
                    title={w("设备管理", "Device management")}
                    empty={w(
                      "尚无管理地址记录",
                      "No management address recorded",
                    )}
                    entries={identityFields}
                  />
                </div>
              )}
              {embed("cabling")}
            </>
          ))}
        {tab === "evidence" && (
          <>
            <div className="p-4">
              <Facts
                title={w("锁定型号", "Pinned model")}
                empty={w(
                  "该设备未单独绑定型号",
                  "No model pinned to this device",
                )}
                entries={[
                  [w("型号", "Model"), details.asset.model_name],
                  [w("版本", "Revision"), details.model?.revision_label],
                  [
                    w("所属装配模板", "Assembly template"),
                    template
                      ? `${root.asset.model_name ?? root.asset.display_name} · ${template.template_path}`
                      : null,
                  ],
                ]}
              />
            </div>
            {embed("evidence")}
          </>
        )}
      </div>
      <footer className="shrink-0 border-t px-3 py-1.5">
        <Button
          size="sm"
          variant="ghost"
          className="h-7 px-1.5 text-xs text-muted-foreground"
          onClick={() => {
            if (tab === "evidence") setTab(returnTab);
            else {
              setReturnTab(tab);
              setTab("evidence");
            }
          }}
        >
          {tab === "evidence"
            ? w("返回设备详情", "Back to details")
            : tabLabels.evidence}
        </Button>
      </footer>
    </aside>
  );
}
