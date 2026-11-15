import { useTranslation } from "react-i18next";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Textarea } from "@keel/ui/components/textarea";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Badge } from "@keel/ui/components/badge";
import { Network, ShieldCheck } from "lucide-react";
import { Field, Choice } from "./InteractiveFields";

type InputModel = components["schemas"]["KickoffInteractiveInput"];
export function hasStorageDemand(value: InputModel) {
  return value.device_groups.some(
    (g) =>
      g.asset_type === "storage" ||
      g.purpose === "storage" ||
      g.role === "storage_server" ||
      g.role === "storage_switch",
  );
}
function useWords() {
  const { i18n } = useTranslation();
  return (zh: string, en: string) => (i18n.language.startsWith("zh") ? zh : en);
}
export function ResourcePowerSettings({
  value,
  change,
}: {
  value: InputModel;
  change: (value: InputModel) => void;
}) {
  const w = useWords();
  const policy = value.policy!;
  return (
    <div className="flex flex-wrap items-end gap-5 rounded-xl border bg-card p-5">
      <Field label={w("电力核算口径", "Power planning basis")}>
        <Choice
          label={w("电力核算口径", "Power planning basis")}
          value={policy.power_basis}
          onChange={(basis) =>
            change({
              ...value,
              policy: {
                ...policy,
                power_basis: basis as typeof policy.power_basis,
              },
            })
          }
          options={[
            ["maximum", w("型号最大功率", "Model maximum")],
            ["typical", w("型号典型功率", "Model typical")],
            ...(policy.power_basis === "design"
              ? ([["design", w("现有设计系数", "Existing design factor")]] as [
                  string,
                  string,
                ][])
              : []),
          ]}
        />
      </Field>
      {policy.power_basis === "design" && (
        <Field label={w("最大功率系数", "Maximum power factor")}>
          <Input
            type="number"
            min="0.1"
            max="2"
            step="0.1"
            value={policy.design_power_factor ?? 1}
            onChange={(e) =>
              change({
                ...value,
                policy: {
                  ...policy,
                  design_power_factor: Number(e.target.value),
                },
              })
            }
          />
        </Field>
      )}
      <p className="max-w-xl text-xs leading-5 text-muted-foreground">
        {w(
          "用于机柜容量和设备落位，数据取自已关联型号；不代表实际运行负载。",
          "Used for rack capacity and placement from bound model data; not actual operating load.",
        )}
      </p>
    </div>
  );
}
export function NetworkPlanningInputs({
  value,
  change,
  editGroup,
}: {
  value: InputModel;
  change: (value: InputModel) => void;
  editGroup: (index: number) => void;
}) {
  const w = useWords();
  const policy = value.policy!;
  const compute = value.device_groups.filter(
    (g) =>
      ["server", "rack_scale_system"].includes(g.asset_type) &&
      (["training", "inference", "compute"].includes(g.purpose) ||
        g.role === "gpu_compute"),
  );
  const storage = hasStorageDemand(value);
  const managed = value.device_groups.filter((g) =>
    ["server", "switch", "storage", "rack_scale_system"].includes(g.asset_type),
  );
  return (
    <>
      <section className="space-y-5 rounded-xl border bg-card p-5">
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
                      ["infiniband", "InfiniBand"],
                      ["ethernet", "Ethernet"],
                    ]}
                  />
                  <span className="text-xs font-normal">
                    {compute.map((g) => g.group_key).join(" · ")}
                  </span>
                </Field>
              )}
              <Field
                label={w(
                  "已指定的线缆类别（可选）",
                  "Required cable category (optional)",
                )}
              >
                <Choice
                  label={w("已指定的线缆类别", "Required cable category")}
                  value={value.cabling_method || "recommend"}
                  onChange={(v) =>
                    change({
                      ...value,
                      cabling_method:
                        v === "recommend"
                          ? undefined
                          : (v as InputModel["cabling_method"]),
                    })
                  }
                  options={[
                    [
                      "recommend",
                      w(
                        "未指定，由规划选型",
                        "Not specified; select during planning",
                      ),
                    ],
                    ["dac", "DAC"],
                    ["aoc", "AOC"],
                    [
                      "optical_transceiver",
                      w("光模块 + 光纤", "Transceivers + fiber"),
                    ],
                  ]}
                />
              </Field>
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
                      "面向上述设备的管理需求；未选管理交换机时由规划提出设备需求。",
                      "Management for the listed devices; planning proposes switches if needed.",
                    )}
                  </span>
                </span>
              </label>
              {storage && (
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
      <section className="space-y-4 rounded-xl border bg-card p-5">
        <h2 className="flex items-center gap-2 font-medium">
          <ShieldCheck className="size-5 text-primary" />
          {w("冗余与扩容要求", "Resilience and expansion requirements")}
        </h2>
        <p className="text-sm text-muted-foreground">
          {w(
            "填写希望规划满足的结果，并注明设备组或网络。例如：计算网络允许单台交换机故障；GPU设备组未来扩容至128台。没有明确要求可留空。",
            "Describe the desired outcome and its device group or network. For example: tolerate one compute switch failure; expand the GPU group to 128 servers. Leave blank if unspecified.",
          )}
        </p>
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
