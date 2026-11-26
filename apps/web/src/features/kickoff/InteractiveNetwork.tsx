import { useTranslation } from "react-i18next";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Textarea } from "@keel/ui/components/textarea";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Badge } from "@keel/ui/components/badge";
import { Network, ShieldCheck } from "lucide-react";
import { Field, Choice } from "./InteractiveFields";
import { hasB300Compute } from "./compute-platform";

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
  const storage = hasStorageDemand(value);
  const hostManagement = value.device_groups.filter(
    (g) => g.asset_type === "switch" && g.role === "management_switch",
  );
  const managed = value.device_groups.filter((g) =>
    ["server", "switch", "storage", "rack_scale_system"].includes(g.asset_type),
  );
  return (
    <>
      <section
        id="interactive-network"
        tabIndex={-1}
        className="scroll-mt-4 space-y-5 rounded-xl border bg-card p-5 focus-visible:ring-2 focus-visible:ring-ring"
      >
        <h2 className="flex items-center gap-2 font-medium">
          <Network className="size-5 text-primary" />
          {w("网络连接要求", "Network requirements")}
        </h2>
        {!managed.length ? (
          <p className="text-sm text-muted-foreground">
            {w(
              "先添加设备并选择用途，再设置对应的网络要求。",
              "Add devices and their purposes to define network requirements.",
            )}
          </p>
        ) : (
          <>
            <div className="flex flex-wrap gap-2">
              {managed.map((g) => (
                <Badge key={g.group_key} variant="secondary">
                  {g.group_key} · {g.quantity}
                </Badge>
              ))}
            </div>
            <div className="grid gap-5 md:grid-cols-2">
              {compute.some((g) => g.asset_type === "rack_scale_system") && (
                <p className="rounded-lg bg-primary/5 px-3 py-2 text-sm text-muted-foreground">
                  {w(
                    "整柜内部组成随型号配置继承；此处设置计算、管理及存储的外部连接要求。",
                    "Internal assembly follows the model revision; configure external compute, management and storage connections here.",
                  )}
                </p>
              )}
              {compute.length > 0 && (
                <Field
                  label={w("计算网络技术偏好", "Compute network preference")}
                >
                  <Choice
                    label={w("计算网络技术偏好", "Compute network preference")}
                    value={value.network_technology}
                    onChange={(v) =>
                      change({
                        ...value,
                        compute_pattern: undefined,
                        network_technology:
                          v as InputModel["network_technology"],
                      })
                    }
                    options={[
                      [
                        "recommend",
                        w("由规划推荐", "Recommend during planning"),
                      ],
                      ["roce", "Ethernet / RoCE"],
                      ...(allowInfiniBand
                        ? [["infiniband", "InfiniBand"] as [string, string]]
                        : []),
                      ["ethernet", "Ethernet"],
                    ]}
                  />
                  <span className="text-xs font-normal">
                    {compute.map((g) => g.group_key).join(" · ")}
                  </span>
                </Field>
              )}
              {compute.length > 0 && computePatterns.length > 0 && (
                <Field label={w("计算网络架构", "Compute fabric architecture")}>
                  <Choice
                    label={w("计算网络架构", "Compute fabric architecture")}
                    value={value.compute_pattern || ""}
                    onChange={(v) =>
                      change({
                        ...value,
                        compute_pattern: v
                          ? (v as InputModel["compute_pattern"])
                          : undefined,
                      })
                    }
                    options={[
                      ["", w("由规划推荐", "Recommend during planning")],
                      ...computePatterns
                        .filter((p) => patternLabels[p.pattern_id])
                        .map((p): [string, string] => [
                          p.pattern_id,
                          w(...patternLabels[p.pattern_id]),
                        ]),
                    ]}
                  />
                </Field>
              )}
              <div
                id="interactive-cabling"
                tabIndex={-1}
                className="scroll-mt-4 focus-visible:ring-2 focus-visible:ring-ring"
              >
                <Field label={w("线缆方案", "Cabling method")}>
                  <Choice
                    label={w("线缆方案", "Cabling method")}
                    value={value.cabling_method || "recommend"}
                    onChange={(v) =>
                      change({
                        ...value,
                        cabling_method: v as InputModel["cabling_method"],
                        cable_choices: undefined,
                      })
                    }
                    options={[
                      ["recommend", w("由规划匹配", "Automatic matching")],
                      [
                        "aoc",
                        w("AOC 一体式有源光缆", "AOC active optical cable"),
                      ],
                      [
                        "apc",
                        w("光模块＋APC 光纤", "Transceivers + APC fiber"),
                      ],
                      ...(value.cabling_method === "dac"
                        ? [["dac", "DAC"] as [string, string]]
                        : []),
                      ...(value.cabling_method === "optical_transceiver"
                        ? [
                            [
                              "optical_transceiver",
                              w("光模块＋光纤", "Transceivers + fiber"),
                            ] as [string, string],
                          ]
                        : []),
                    ]}
                  />
                  <span className="text-xs font-normal">
                    {w(
                      "用于计算网和存储网。生成时按端口和布线路径匹配型号库中的标准长度。",
                      "For compute and storage networks. Planning selects standard catalog lengths that fit the ports and routes.",
                    )}
                  </span>
                </Field>
              </div>
            </div>
            <div className="grid gap-3 md:grid-cols-2">
              <label className="flex items-start gap-3 rounded-lg border p-4 text-sm">
                <Checkbox
                  checked={value.include_oob ?? true}
                  onCheckedChange={(v) =>
                    change({ ...value, include_oob: v === true })
                  }
                />
                <span>
                  {w("需要独立带外管理网络", "Require a separate OOB network")}
                  <span className="mt-1 block text-xs text-muted-foreground">
                    {w(
                      "接入服务器专用 BMC、交换机管理口等带外接口。",
                      "Connects dedicated server BMC and switch management interfaces.",
                    )}
                  </span>
                </span>
              </label>
              {hostManagement.length > 0 && (
                <div className="rounded-lg border p-4 text-sm">
                  {w("主机管理网络", "Host management network")}
                  <span className="mt-1 block text-xs text-muted-foreground">
                    {hostManagement.map((g) => g.group_key).join(" · ")}
                  </span>
                </div>
              )}
              {storage && !value.site_constraints?.storage_groups?.length && (
                <label className="flex items-start gap-3 rounded-lg border p-4 text-sm">
                  <Checkbox
                    checked={value.include_storage ?? false}
                    onCheckedChange={(v) =>
                      change({ ...value, include_storage: v === true })
                    }
                  />
                  <span>
                    {w(
                      "需要独立存储网络",
                      "Require a separate storage network",
                    )}
                    <span className="mt-1 block text-xs text-muted-foreground">
                      {w(
                        "用于已选择的存储设备及存储用途设备组。",
                        "For the selected storage devices and storage-purpose groups.",
                      )}
                    </span>
                  </span>
                </label>
              )}
            </div>
          </>
        )}
      </section>
      <section
        id="interactive-resilience"
        tabIndex={-1}
        className="scroll-mt-4 space-y-4 rounded-xl border bg-card p-5 focus-visible:ring-2 focus-visible:ring-ring"
      >
        <h2 className="flex items-center gap-2 font-medium">
          <ShieldCheck className="size-5 text-primary" />
          {w("冗余与扩容要求", "Resilience and expansion requirements")}
        </h2>
        <p className="text-sm text-muted-foreground">
          {w(
            "填写希望规划满足的结果，并注明设备组或网络。例如：计算网络允许单台交换机故障；扩容至128台服务器或8柜整柜系统。没有明确要求可留空。",
            "Describe the desired result and group: tolerate one compute switch failure; expand to 128 servers or 8 rack-scale systems. Leave blank if unspecified.",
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
            aria-label={w(
              "冗余与扩容要求",
              "Resilience and expansion requirements",
            )}
            value={value.objectives.join("\n")}
            onChange={(e) =>
              change({ ...value, objectives: e.target.value.split("\n") })
            }
            rows={3}
          />
        </Field>
        <details className="rounded-lg border p-3">
          <summary className="cursor-pointer text-sm">
            {w(
              "客户已确定的落位限制（可选）",
              "Confirmed placement constraints (optional)",
            )}
          </summary>
          <div className="mt-3 flex flex-wrap gap-2">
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
        </details>
        <div className="mt-5 rounded-lg bg-muted/35 p-4">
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
      <details className="rounded-xl border bg-card p-5">
        <summary className="cursor-pointer text-sm font-medium">
          {w("客户已知限制（可选）", "Known customer constraints (optional)")}
        </summary>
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
      </details>
    </>
  );
}
