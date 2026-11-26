import { useDeferredValue, useState, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { api, unwrap } from "@keel/api-client/index";
import { useTranslation } from "react-i18next";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Textarea } from "@keel/ui/components/textarea";
import { Checkbox } from "@keel/ui/components/checkbox";
import {
  Cable,
  Cpu,
  Network,
  Server,
  ShieldCheck,
  Waypoints,
  type LucideIcon,
} from "lucide-react";
import { Choice, Field, PlanningChoices } from "./InteractiveFields";
import { hasB300Compute } from "./compute-platform";
import {
  ExternalHandoffs,
  StorageRequirements,
  siteInputAnchor,
} from "./SitePlanningInputs";

import { RoomSettingsSheet } from "./RoomSettingsSheet";
import { NetworkPortCapabilities } from "./NetworkPortCapabilities";
import { NetworkIntentCanvas } from "./NetworkIntentCanvas";
import {
  deviceCount,
  networkDemand,
  networkGroupLabel,
  storageMode,
  type NetworkArea,
} from "./network-demand";
import { SheetClose } from "@keel/ui/components/sheet";
import { planningHeaders } from "./interactive-api";
import { useEngineering } from "../project/context";
import type { PlanningInputTarget } from "./planning-review-findings";

type InputModel = components["schemas"]["KickoffInteractiveInput"];
type PreviewInput = components["schemas"]["KickoffNetworkPreviewInput"];
export function hasStorageDemand(value: InputModel) {
  return (
    !!value.site_constraints?.storage_groups?.some(
      (group) => group.mode !== "none",
    ) ||
    value.device_groups.some(
      (g) =>
        g.asset_type === "storage" ||
        g.purpose === "storage" ||
        g.role === "storage_server" ||
        g.role === "storage_switch",
    )
  );
}
function useWords() {
  const { i18n } = useTranslation();
  return (zh: string, en: string) => (i18n.language.startsWith("zh") ? zh : en);
}
export function NetworkPlanningInputs({
  value,
  patterns,
  change,
  editGroup,
  focus,
  disabled,
}: {
  value: InputModel;
  patterns?: components["schemas"]["KickoffEngineeringPattern"][];
  change: (value: InputModel) => void;
  editGroup: (index: number) => void;
  focus?: PlanningInputTarget;
  disabled: boolean;
}) {
  const w = useWords();
  const policy = value.policy!;
  const allowInfiniBand = !hasB300Compute(value);
  const groupKeys = [
    ...new Set(value.device_groups.map((g) => g.network_group ?? "")),
  ];
  const [requestedGroup, setGroup] = useState("");
  const activeGroup = groupKeys.includes(requestedGroup)
    ? requestedGroup
    : (groupKeys[0] ?? "");
  const demand = networkDemand(
    value.device_groups.filter((g) => (g.network_group ?? "") === activeGroup),
  );
  const projectDemand = networkDemand(value.device_groups);
  const [editing, setEditing] = useState<NetworkArea | undefined>(() => {
    if (focus?.focus === "cabling") return "cabling";
    if (focus?.focus === "site" && focus.subject === "external_links_oob")
      return "oob";
    if (
      focus?.focus === "site" &&
      ["storage_groups", "external_links"].includes(focus.subject ?? "")
    )
      return "access";
    return undefined;
  });
  const computePatterns = (patterns || []).filter(
    (pattern) =>
      pattern.network_plane === "compute" &&
      (allowInfiniBand || !pattern.technologies.includes("infiniband")) &&
      (value.network_technology === "recommend" ||
        pattern.technologies.includes(value.network_technology)),
  );
  const patternLabels: Record<string, [string, string]> = {
    "roce-rail-leaf-spine": ["RoCE 分 Rail", "RoCE rail leaf–spine"],
    "ib-rail-leaf-spine": ["InfiniBand 分 Rail", "InfiniBand rail leaf–spine"],
    "ethernet-dual-plane": ["以太网双平面", "Ethernet dual plane"],
  };
  const externalLinks = value.site_constraints?.external_links ?? [];
  const hasAccessHandoffs =
    projectDemand.management.length > 0 ||
    projectDemand.storage.length > 0 ||
    externalLinks.some((link) => link.network !== "oob");
  const hasOobHandoffs =
    projectDemand.oob.length > 0 ||
    projectDemand.oobAggregation.length > 0 ||
    externalLinks.some((link) => link.network === "oob");
  const includeOob = value.include_oob;
  const architectures = computePatterns.flatMap((pattern) => {
    const label = patternLabels[pattern.pattern_id];
    return label ? [[pattern.pattern_id, w(...label)] as const] : [];
  });
  const selectedPattern = patternLabels[value.compute_pattern ?? ""];
  const technology = {
    recommend: w("自动推荐", "Automatic recommendation"),
    roce: "Ethernet / RoCE",
    ethernet: "Ethernet",
    infiniband: "InfiniBand",
  }[value.network_technology];
  const computeSettings = (
    <>
      <PlanningChoices
        label={w("网络技术", "Network technology")}
        value={value.network_technology}
        options={[
          ["recommend", w("自动推荐", "Recommend")],
          ["roce", "Ethernet / RoCE"],
          ...(allowInfiniBand ? ([["infiniband", "InfiniBand"]] as const) : []),
          ["ethernet", "Ethernet"],
        ]}
        onChange={(network_technology) =>
          change({ ...value, network_technology, compute_pattern: undefined })
        }
      />
      {architectures.length > 0 && (
        <PlanningChoices
          label={w("计算网架构", "Compute fabric architecture")}
          value={value.compute_pattern || ""}
          options={[["", w("自动推荐", "Recommend")], ...architectures]}
          onChange={(v) =>
            change({
              ...value,
              compute_pattern: (v ||
                undefined) as InputModel["compute_pattern"],
            })
          }
        />
      )}
    </>
  );
  const cablingOptions: [NonNullable<InputModel["cabling_method"]>, string][] =
    [
      ["recommend", w("按端口和距离匹配", "Match ports and distance")],
      ["aoc", w("AOC 一体式有源光缆", "AOC active optical cable")],
      ["apc", w("光模块＋APC 光纤", "Transceivers + APC fiber")],
    ];
  if (value.cabling_method === "dac") cablingOptions.push(["dac", "DAC"]);
  if (value.cabling_method === "optical_transceiver")
    cablingOptions.push([
      "optical_transceiver",
      w("光模块＋光纤", "Transceivers + fiber"),
    ]);
  const cableLabel =
    cablingOptions.find(
      ([key]) => key === (value.cabling_method ?? "recommend"),
    )?.[1] ?? "";
  const mode = storageMode(value, activeGroup);
  const storageLabel = {
    none: w("未规划存储接入", "No storage access"),
    dedicated: w("独立存储网", "Dedicated storage"),
    converged: w("存储与带内共网", "Converged storage"),
  }[mode];
  const capabilityGroups = {
    compute: [...demand.compute, ...demand.computeSwitches],
    access: [...demand.hosts, ...demand.management, ...demand.storage],
    oob: [
      ...demand.hosts,
      ...demand.oob,
      ...demand.oobAggregation,
      ...demand.oobClients,
    ],
  };
  const scope = useEngineering().data;
  const previewInput = {
    device_groups: value.device_groups
      .filter((g) => (g.network_group ?? "") === activeGroup && g.quantity > 0)
      .map((g) => ({
        group_key: g.group_key,
        model_description: "",
        quantity: 1,
        asset_type: g.asset_type,
        purpose: g.purpose,
        role: g.role,
        platform: g.platform,
        network_group: g.network_group,
        model_revision_id: g.model_revision_id,
        port_modes: g.port_modes,
        storage_bond_ports: g.storage_bond_ports,
      })),
    network_technology: value.network_technology,
    compute_pattern: value.compute_pattern,
    include_oob: value.include_oob,
    include_storage: value.include_storage,
    storage_groups: value.site_constraints?.storage_groups
      ?.filter((g) => g.network_group === activeGroup)
      .map(({ network_group, mode }) => ({ network_group, mode })),
  } satisfies PreviewInput;
  const previewKey = JSON.stringify({
    group: activeGroup,
    input: previewInput,
  });
  const deferredPreviewKey = useDeferredValue(previewKey);
  const rates = useQuery({
    queryKey: [
      "interactive",
      scope?.project_id,
      scope?.deployment_id,
      "network-link-preview",
      deferredPreviewKey,
    ],
    enabled: !!scope?.project_id && previewInput.device_groups.length > 0,
    staleTime: 60_000,
    queryFn: async ({ signal }) => {
      const draft = JSON.parse(deferredPreviewKey) as {
        group: string;
        input: PreviewInput;
      };
      return unwrap(
        await api.POST("/kickoff/interactive/network-preview", {
          signal,
          params: {
            header: planningHeaders(),
            query: { network_group: draft.group },
          },
          body: draft.input,
        }),
      );
    },
  });
  const updatingRates =
    (deferredPreviewKey !== previewKey || rates.isPending) &&
    previewInput.device_groups.length > 0;
  const capabilityRevisions =
    editing && editing !== "cabling"
      ? [
          ...new Set(
            capabilityGroups[editing].flatMap((group) =>
              group.model_revision_id ? [group.model_revision_id] : [],
            ),
          ),
        ].sort()
      : [];
  const capabilities = useQuery({
    queryKey: [
      "interactive",
      scope?.project_id,
      scope?.deployment_id,
      "model-capabilities",
      capabilityRevisions,
    ],
    enabled: !disabled && !!scope?.project_id && capabilityRevisions.length > 0,
    staleTime: 300_000,
    queryFn: async ({ signal }) => {
      const readModels = async (ids: string[]) => {
        const models: components["schemas"]["CmdbModelRevision"][] = [];
        for (let start = 0; start < ids.length; start += 200) {
          const batch = unwrap(
            await api.GET("/kickoff/interactive/patterns", {
              signal,
              params: {
                header: planningHeaders(),
                query: { model_revision_id: ids.slice(start, start + 200) },
              },
            }),
          );
          models.push(...(batch.model_capabilities ?? []));
        }
        return models;
      };
      const roots = await readModels(capabilityRevisions);
      const childIds = [
        ...new Set(
          roots.flatMap((model) =>
            (model.assembly_templates ?? []).flatMap((member) =>
              member.model_revision_id &&
              member.external_network_purposes?.length &&
              !capabilityRevisions.includes(member.model_revision_id)
                ? [member.model_revision_id]
                : [],
            ),
          ),
        ),
      ];
      return [...roots, ...(await readModels(childIds))];
    },
  });
  const networkName = networkGroupLabel(activeGroup, w);
  const settings: {
    area: NetworkArea;
    icon: LucideIcon;
    title: string;
    summary: string;
    description: string;
    content: ReactNode;
    anchor?: string;
  }[] = [
    {
      area: "compute",
      icon: Cpu,
      title: w("GPU 东西向", "GPU east–west"),
      summary: projectDemand.compute.length
        ? technology
        : w("尚无 GPU 计算设备组", "No GPU compute group"),
      description: w(
        "为设备需求中的 GPU 服务器和整柜系统设置计算网。该技术和架构适用于本期。",
        "Set the compute fabric for GPU servers and rack-scale systems in device requirements. This preference applies to the plan.",
      ),
      content: projectDemand.compute.length ? (
        computeSettings
      ) : (
        <a
          className="text-sm font-medium text-primary hover:underline"
          href="#interactive-device-demand"
        >
          {w("前往设备需求", "Go to device requirements")}
        </a>
      ),
    },
    {
      area: "access",
      icon: Server,
      title: w("CPU、管理与存储", "CPU, management and storage"),
      summary: demand.management.length
        ? w(
            `${deviceCount(demand.management)} 台带内交换机 · ${storageLabel}`,
            `${deviceCount(demand.management)} in-band switches · ${storageLabel}`,
          )
        : storageLabel,
      description: w(
        `当前网络组：${networkName}。主机和交换机沿用设备需求中的用途及数量。`,
        `Scope: ${networkName}. Host and switch roles and quantities come from device requirements.`,
      ),
      content: (
        <>
          <StorageRequirements
            value={value}
            change={change}
            w={w}
            networkGroup={activeGroup}
            hasHosts={demand.hosts.length > 0}
          />
          {hasAccessHandoffs && (
            <ExternalHandoffs value={value} change={change} w={w} />
          )}
        </>
      ),
    },
    {
      area: "oob",
      icon: Waypoints,
      title: w("独立带外 OOB", "Independent OOB"),
      summary:
        includeOob === false
          ? w("本期不规划", "Omitted from this plan")
          : demand.oob.length
            ? w(
                `${deviceCount(demand.oob)} 台带外交换机`,
                `${deviceCount(demand.oob)} OOB switches`,
              )
            : includeOob
              ? w(
                  "需要带外接入 · 待补交换机",
                  "OOB requested · switches pending",
                )
              : w("由规划确认带外接入", "OOB access to be determined"),
      description: w(
        "设置服务器 BMC 与交换机管理口的带外接入。带外交换机来自设备需求。",
        "Set out-of-band access for BMCs and switch management ports. Switches come from device requirements.",
      ),
      content: (
        <>
          <PlanningChoices
            label={w("带外接入", "OOB access")}
            value={
              includeOob === undefined
                ? "recommend"
                : includeOob
                  ? "required"
                  : "omitted"
            }
            options={[
              ["recommend", w("由规划推荐", "Recommend during planning")],
              [
                "required",
                w("规划独立带外网络", "Plan independent OOB network"),
              ],
              ["omitted", w("本期不规划", "Omit from this plan")],
            ]}
            onChange={(v) =>
              change({
                ...value,
                include_oob: v === "recommend" ? undefined : v === "required",
              })
            }
          />
          {hasOobHandoffs && (
            <ExternalHandoffs value={value} change={change} w={w} oob />
          )}
        </>
      ),
    },
    {
      area: "cabling",
      icon: Cable,
      title: w("线缆方案", "Cabling method"),
      anchor: "interactive-cabling",
      summary: cableLabel,
      description: w(
        "用于计算网与独立存储网。规划生成按端口和路径匹配型号库规格。",
        "For compute and dedicated storage. Planning matches catalog options to ports and routes.",
      ),
      content: (
        <PlanningChoices
          label={w("线缆", "Cabling")}
          value={value.cabling_method || "recommend"}
          options={cablingOptions}
          onChange={(cabling_method) =>
            change({ ...value, cabling_method, cable_choices: undefined })
          }
        />
      ),
    },
  ];
  return (
    <>
      <section
        id="interactive-network"
        tabIndex={-1}
        className="scroll-mt-20 overflow-hidden rounded-xl border bg-card focus-visible:ring-2 focus-visible:ring-ring"
      >
        <header className="flex items-center gap-2 border-b px-5 py-4">
          <Network className="size-5 text-primary" aria-hidden="true" />
          <h2 className="font-semibold">
            {w("网络连接要求", "Network requirements")}
          </h2>
        </header>
        <div
          id={siteInputAnchor("storage_groups")}
          className="grid items-start gap-5 p-5 xl:grid-cols-[300px_minmax(0,1fr)]"
        >
          <div className="divide-y border-y">
            {settings.map(
              ({
                area,
                icon,
                title,
                summary,
                description,
                content,
                anchor,
              }) => (
                <div
                  key={area}
                  id={
                    anchor ||
                    (area === "access"
                      ? siteInputAnchor("external_links")
                      : area === "oob"
                        ? siteInputAnchor("external_links_oob")
                        : undefined)
                  }
                  tabIndex={-1}
                  className="scroll-mt-20"
                >
                  <RoomSettingsSheet
                    icon={icon}
                    title={title}
                    summary={summary}
                    action={
                      {
                        compute: w("设置计算网", "Set compute fabric"),
                        access: w("设置带内与存储", "Set in-band and storage"),
                        oob: w("设置带外", "Set OOB"),
                        cabling: w("设置线缆", "Set cabling"),
                      }[area]
                    }
                    description={description}
                    disabled={disabled}
                    open={!disabled && editing === area}
                    onOpenChange={(open) => setEditing(open ? area : undefined)}
                  >
                    <div className="space-y-4">
                      {content}
                      {area === "cabling" ? (
                        <p className="text-xs leading-5 text-muted-foreground">
                          {w(
                            "AOC 自带光模块。分体光方案按两端接口、速率和介质匹配模块，再按布线路径选择标准长度。",
                            "AOCs have integrated optics. Separate optics are matched to both endpoints by connector, speed and media. The route determines the standard fiber length.",
                          )}
                        </p>
                      ) : (
                        <NetworkPortCapabilities
                          area={area}
                          groups={capabilityGroups[area]}
                          models={capabilities.data ?? []}
                          pending={capabilities.isFetching}
                          w={w}
                        />
                      )}
                      <div className="flex justify-end border-t pt-3">
                        <SheetClose asChild>
                          <Button type="button">{w("完成设置", "Done")}</Button>
                        </SheetClose>
                      </div>
                    </div>
                  </RoomSettingsSheet>
                </div>
              ),
            )}
          </div>
          <div className="min-w-0 overflow-hidden rounded-xl border bg-surface">
            <div className="flex flex-wrap items-center justify-between gap-2 border-b px-4 py-3">
              <div>
                <h3 className="text-sm font-semibold">
                  {w("网络规划示意", "Network intent preview")}
                </h3>
                <p className="mt-1 text-xs text-muted-foreground">
                  {w(
                    "线旁显示两端共同支持的单链路线速。",
                    "Labels show compatible catalog rates per link.",
                  )}
                </p>
              </div>
              {groupKeys.length > 1 && (
                <Choice
                  label={w("预览网络组", "Preview network group")}
                  value={activeGroup}
                  options={groupKeys.map((key) => [
                    key,
                    networkGroupLabel(key, w),
                  ])}
                  onChange={setGroup}
                />
              )}
            </div>
            <NetworkIntentCanvas
              input={value}
              group={activeGroup}
              demand={demand}
              computePattern={selectedPattern ? w(...selectedPattern) : ""}
              cabling={cableLabel}
              linkRates={updatingRates ? undefined : rates.data}
              ratesStatus={
                updatingRates ? "loading" : rates.isError ? "error" : "ready"
              }
              w={w}
              onEdit={(area) => {
                if (!disabled) setEditing(area);
              }}
            />
          </div>
        </div>
      </section>
      <section
        id="interactive-resilience"
        tabIndex={-1}
        className="scroll-mt-4 space-y-4 rounded-xl border bg-card p-5 focus-visible:ring-2 focus-visible:ring-ring"
      >
        <h2 className="flex items-center gap-2 font-medium">
          <ShieldCheck className="size-5 text-primary" />
          {w("冗余要求", "Resilience requirements")}
        </h2>
        <p className="text-sm text-muted-foreground">
          {w(
            "填写已明确的冗余要求，并注明作用范围。例如：计算网络允许单台交换机故障。",
            "Add confirmed redundancy requirements and their scope, such as tolerating a single compute switch failure.",
          )}
        </p>
        <Field
          label={w(
            "电力预留比例（%，最低25%）",
            "Power reserve (%, minimum 25%)",
          )}
        >
          <Input
            id="interactive-power-reserve"
            className="scroll-mt-4"
            type="number"
            min="25"
            max="99.99"
            step="0.01"
            required
            aria-label={w("电力预留比例", "Power reserve percentage")}
            value={Number(
              ((policy.power_reserve_ratio ?? 0.3) * 100).toFixed(2),
            )}
            onChange={(e) =>
              change({
                ...value,
                policy: {
                  ...policy,
                  power_reserve_ratio: Number(e.target.value) / 100,
                },
              })
            }
          />
          <span className="font-normal">
            {w(
              "预留30%表示设备规划负载最多使用单柜可用功率的70%；不等同于A/B路冗余。",
              "A 30% reserve permits planning loads up to 70% of the rack's available power; distinct from A/B redundancy.",
            )}
          </span>
        </Field>
        <Field
          label={w(
            "已知要求（可选，每行一项）",
            "Known requirements (optional, one per line)",
          )}
        >
          <Textarea
            aria-label={w("冗余要求", "Resilience requirements")}
            value={value.objectives.join("\n")}
            onChange={(e) =>
              change({ ...value, objectives: e.target.value.split("\n") })
            }
            rows={3}
          />
        </Field>

        <div className="border-t pt-3">
          <h3 className="text-sm font-medium">
            {w(
              "客户已确定的落位限制（可选）",
              "Confirmed placement constraints (optional)",
            )}
          </h3>
          <div className="mt-2 flex flex-wrap gap-2">
            {value.device_groups.map((g, index) => (
              <Button
                key={g.group_key}
                variant="outline"
                size="sm"
                onClick={() => editGroup(index)}
              >
                {g.group_key} · {w("落位限制", "Placement constraints")}
              </Button>
            ))}
          </div>
        </div>
        <div className="border-t pt-3">
          <label className="flex items-center gap-2 text-sm font-medium">
            <Checkbox
              checked={policy.require_n_minus_one}
              onCheckedChange={(checked) =>
                change({
                  ...value,
                  policy: { ...policy, require_n_minus_one: checked === true },
                })
              }
            />
            {w(
              "核算双路供电单路失效容量",
              "Evaluate dual-feed single-feed-loss capacity",
            )}
          </label>
          <p className="mt-2 text-xs leading-5 text-muted-foreground">
            {w(
              "使用机房资源中的独立 Feed、已有负载与预留核算；不代表网络冗余，也不代替实际接线验证。",
              "Uses independent feeds, baseline loads and reservations; distinct from network redundancy and installed wiring verification.",
            )}
          </p>
        </div>
      </section>
      <section className="border-t pt-4">
        <h2 className="text-sm font-medium">
          {w("客户已知限制（可选）", "Known customer constraints (optional)")}
        </h2>
        <Textarea
          className="mt-3"
          aria-label={w("客户已知限制", "Known customer constraints")}
          placeholder={w(
            "例如：只能采购光纤线缆；必须使用客户现有交换机。",
            "For example: fiber cabling only; reuse customer-owned switches.",
          )}
          value={value.constraints.join("\n")}
          onChange={(e) =>
            change({ ...value, constraints: e.target.value.split("\n") })
          }
        />
      </section>
    </>
  );
}
