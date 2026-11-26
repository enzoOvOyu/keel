import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Textarea } from "@keel/ui/components/textarea";
import { Checkbox } from "@keel/ui/components/checkbox";
import {
  Cpu,
  Network,
  Server,
  ShieldCheck,
  Waypoints,
  type LucideIcon,
} from "lucide-react";
import { Field, PlanningChoices } from "./InteractiveFields";
import { hasB300Compute } from "./compute-platform";
import { ExternalHandoffs, StorageRequirements } from "./SitePlanningInputs";

type InputModel = components["schemas"]["KickoffInteractiveInput"];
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
function NetworkArea({
  icon: Icon,
  title,
  direction,
  path,
  summary,
  children,
}: {
  icon: LucideIcon;
  title: string;
  direction: string;
  path: string;
  summary: string;
  children: ReactNode;
}) {
  return (
    <section className="grid gap-4 border-t px-5 py-5 lg:grid-cols-[minmax(0,1fr)_minmax(0,2fr)] lg:gap-6">
      <div className="flex items-start gap-3">
        <Icon
          className="mt-0.5 size-5 shrink-0 text-primary"
          aria-hidden="true"
        />
        <div className="min-w-0 space-y-1">
          <div className="flex flex-wrap items-baseline gap-x-2">
            <h3 className="text-sm font-semibold">{title}</h3>
            <span className="text-xs font-medium text-primary">
              {direction}
            </span>
          </div>
          <p className="text-xs leading-5 text-muted-foreground">{path}</p>
          <p className="break-words text-xs leading-5 text-muted-foreground">
            {summary}
          </p>
        </div>
      </div>
      <div className="min-w-0 space-y-4">{children}</div>
    </section>
  );
}
export function NetworkPlanningInputs({
  value,
  patterns,
  change,
  editGroup,
}: {
  value: InputModel;
  patterns?: components["schemas"]["KickoffEngineeringPattern"][];
  change: (value: InputModel) => void;
  editGroup: (index: number) => void;
}) {
  const w = useWords();
  const policy = value.policy!;
  const allowInfiniBand = !hasB300Compute(value);
  const compute = value.device_groups.filter(
    (g) =>
      ["server", "rack_scale_system"].includes(g.asset_type) &&
      (["training", "inference", "compute"].includes(g.purpose) ||
        g.role === "gpu_compute"),
  );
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
  const northSouth = value.device_groups.filter(
    (g) =>
      g.asset_type === "storage" ||
      ["cpu_compute", "management", "storage"].includes(g.purpose) ||
      [
        "cpu_compute",
        "management_server",
        "management_switch",
        "storage_server",
        "storage_switch",
      ].includes(g.role ?? ""),
  );
  const oob = value.device_groups.filter(
    (g) =>
      g.asset_type === "switch" &&
      (g.purpose === "oob" ||
        g.role === "oob_switch" ||
        g.role === "oob_aggregation"),
  );
  const hasExternalLinks =
    value.device_groups.some((g) => g.asset_type === "switch") ||
    !!value.site_constraints?.external_links?.length;
  const includeOob = value.include_oob ?? true;
  const groupSummary = (groups: InputModel["device_groups"], empty: string) =>
    groups.length
      ? groups.map((g) => `${g.group_key} × ${g.quantity}`).join(" · ")
      : empty;
  const architectures = computePatterns.flatMap((pattern) => {
    const label = patternLabels[pattern.pattern_id];
    return label ? [[pattern.pattern_id, w(...label)] as const] : [];
  });
  return (
    <>
      <section
        id="interactive-network"
        tabIndex={-1}
        className="scroll-mt-20 overflow-hidden rounded-xl border bg-card focus-visible:ring-2 focus-visible:ring-ring"
      >
        <header className="flex items-center gap-2 px-5 py-4">
          <Network className="size-5 text-primary" aria-hidden="true" />
          <h2 className="font-semibold">
            {w("网络连接要求", "Network requirements")}
          </h2>
        </header>
        <NetworkArea
          icon={Cpu}
          title={w("GPU 计算", "GPU compute")}
          direction={w("东西向", "East–west")}
          path={w(
            "GPU 节点之间的高速互联",
            "High-speed links between GPU nodes",
          )}
          summary={groupSummary(
            compute,
            w(
              "设备需求尚未添加 GPU 计算组",
              "No GPU compute group in device requirements",
            ),
          )}
        >
          {compute.length > 0 ? (
            <>
              <PlanningChoices
                label={w("网络技术", "Network technology")}
                value={value.network_technology}
                options={[
                  ["recommend", w("自动推荐", "Recommend")],
                  ["roce", "Ethernet / RoCE"],
                  ...(allowInfiniBand
                    ? [["infiniband", "InfiniBand"] as const]
                    : []),
                  ["ethernet", "Ethernet"],
                ]}
                onChange={(network_technology) =>
                  change({
                    ...value,
                    network_technology,
                    compute_pattern: undefined,
                  })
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
          ) : (
            <a
              className="text-sm font-medium text-primary underline-offset-4 hover:underline"
              href="#interactive-device-demand"
            >
              {w("前往设备需求", "Go to device requirements")}
            </a>
          )}
        </NetworkArea>
        <NetworkArea
          icon={Server}
          title={w("CPU、管理与存储", "CPU, management and storage")}
          direction={w("南北向接入", "North–south access")}
          path={w(
            "主机业务与带内管理接入，存储可独立或共网",
            "Host and in-band management access with dedicated or converged storage",
          )}
          summary={groupSummary(
            northSouth,
            w(
              "尚未指定 CPU、管理或存储设备组",
              "No CPU, management or storage groups specified",
            ),
          )}
        >
          <StorageRequirements value={value} change={change} w={w} />
          {hasExternalLinks && (
            <ExternalHandoffs value={value} change={change} w={w} />
          )}
        </NetworkArea>
        <NetworkArea
          icon={Waypoints}
          title={w("OOB 管理", "OOB management")}
          direction={w("独立带外", "Out of band")}
          path={w(
            "服务器 BMC、交换机管理口接入带外交换机",
            "Server BMCs and switch management ports connect to OOB switches",
          )}
          summary={groupSummary(
            oob,
            w(
              "设备需求尚未添加带外交换机",
              "No OOB switches in device requirements",
            ),
          )}
        >
          <PlanningChoices
            label={w("带外接入", "OOB access")}
            value={includeOob ? "required" : "omitted"}
            options={[
              [
                "required",
                w("规划独立带外网络", "Plan independent OOB network"),
              ],
              ["omitted", w("本期不规划", "Omit from this plan")],
            ]}
            onChange={(v) =>
              change({ ...value, include_oob: v === "required" })
            }
          />
          {hasExternalLinks && (
            <ExternalHandoffs value={value} change={change} w={w} oob />
          )}
        </NetworkArea>
        <div
          id="interactive-cabling"
          tabIndex={-1}
          className="space-y-2 scroll-mt-4 border-t bg-muted/25 px-5 py-4 focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring"
        >
          <PlanningChoices
            label={w(
              "计算网与独立存储网的线缆",
              "Compute and dedicated storage cabling",
            )}
            value={value.cabling_method || "recommend"}
            options={[
              ["recommend", w("按端口和距离匹配", "Match ports and distance")],
              ["aoc", w("AOC 一体式有源光缆", "AOC active optical cable")],
              ["apc", w("光模块＋APC 光纤", "Transceivers + APC fiber")],
              ...(value.cabling_method === "dac"
                ? ([["dac", "DAC"]] as const)
                : []),
              ...(value.cabling_method === "optical_transceiver"
                ? ([
                    [
                      "optical_transceiver",
                      w("光模块＋光纤", "Transceivers + fiber"),
                    ],
                  ] as const)
                : []),
            ]}
            onChange={(cabling_method) =>
              change({ ...value, cabling_method, cable_choices: undefined })
            }
          />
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
