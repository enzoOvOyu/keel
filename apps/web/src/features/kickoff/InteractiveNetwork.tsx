import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { api, unwrap } from "@keel/api-client/index";
import type { components } from "@keel/api-client/schema";
import { projectFromURL, useSearchParams } from "@/routing";
import { Button } from "@keel/ui/components/button";
import { Input } from "@keel/ui/components/input";
import { Textarea } from "@keel/ui/components/textarea";
import { Checkbox } from "@keel/ui/components/checkbox";
import { Badge } from "@keel/ui/components/badge";
import { Skeleton } from "@keel/ui/components/skeleton";
import { Network, ShieldCheck, Cable, MapPin } from "lucide-react";
import { Field, Choice } from "./InteractiveFields";
import { planningHeaders } from "./interactive-api";
import { ErrorNotice } from "../admin/common";

type InputModel = components["schemas"]["KickoffInteractiveInput"];
type Port = components["schemas"]["CmdbPortTemplate"];
function useWords() {
  const { i18n } = useTranslation();
  return (zh: string, en: string) => (i18n.language.startsWith("zh") ? zh : en);
}
function profiles(ports: Port[], kind: string) {
  const map = new Map<string, Port[]>();
  for (const port of ports) {
    const path = port.template_path.toLowerCase();
    if (
      kind === "switch"
        ? path.startsWith("management/") || path.startsWith("oob/")
        : !path.startsWith("cluster/") &&
          !path.startsWith("compute/") &&
          !path.startsWith("storage-inband/")
    )
      continue;
    const key = JSON.stringify([
      port.connector,
      port.supported_speed_bps,
      (port.breakout_modes || []).map((m) => [
        m.mode_name,
        m.child_count,
        m.child_speed_bps,
      ]),
    ]);
    map.set(key, [...(map.get(key) || []), port]);
  }
  return [...map.values()];
}
function excludedPorts(
  ports: Port[],
  modes: components["schemas"]["KickoffPlanningPortMode"][],
) {
  const selected = new Map(
    modes.map((mode) => [mode.template_path, mode.mode_name]),
  );
  const disabled = new Set<string>();
  for (const port of [...ports].sort((a, b) =>
    a.template_path < b.template_path
      ? -1
      : a.template_path > b.template_path
        ? 1
        : 0,
  )) {
    if (disabled.has(port.template_path)) continue;
    const mode = port.breakout_modes?.find(
      (m) => m.mode_name === selected.get(port.template_path),
    );
    for (const path of mode?.requires_disabled_template_paths || [])
      disabled.add(path);
  }
  return disabled;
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
  const project = projectFromURL();
  const [params] = useSearchParams();
  const ids = [
    ...new Set(
      value.device_groups.flatMap((g) =>
        g.model_revision_id ? [g.model_revision_id] : [],
      ),
    ),
  ].sort();
  const catalog = useQuery({
    queryKey: [
      "interactive",
      project,
      params.get("deployment_id"),
      "input-capabilities",
      ids,
    ],
    enabled: !!project,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/kickoff/interactive/patterns", {
          signal,
          params: {
            header: planningHeaders(),
            query: { model_revision_id: ids },
          },
        }),
      ),
    staleTime: 60000,
  });
  const models = new Map(
    (catalog.data?.model_capabilities || []).map((model) => [
      model.model_revision_id,
      model,
    ]),
  );
  const computePatterns = (catalog.data?.patterns || []).filter(
    (p) =>
      p.network_plane === "compute" &&
      p.rule !== "internal_domain" &&
      (value.network_technology !== "infiniband" ||
        p.technologies.includes("infiniband")) &&
      ((value.network_technology !== "roce" &&
        value.network_technology !== "ethernet") ||
        p.technologies.some((t) => t === "roce" || t === "ethernet")) &&
      (catalog.data?.references || []).some(
        (r) =>
          r.pattern_ids.includes(p.pattern_id) &&
          value.equipment_profiles.some((f) => r.platforms.includes(f)),
      ),
  );
  const patternNames: Record<string, string> = {
    "roce-rail-leaf-spine": w("RoCE Rail 隔离", "RoCE rail isolation"),
    "ib-rail-leaf-spine": w(
      "InfiniBand Rail 隔离",
      "InfiniBand rail isolation",
    ),
    "ethernet-dual-plane": w("Ethernet 双网络平面", "Ethernet dual plane"),
  };
  const policy = value.policy!;
  const numeric = (
    key: "service_slack_m" | "maximum_extra_slack_m" | "reserve_u",
    label: string,
  ) => (
    <Field key={key} label={label}>
      <Input
        type="number"
        min="0"
        step={key === "reserve_u" ? "0.5" : "0.1"}
        value={policy[key]}
        onChange={(e) =>
          change({
            ...value,
            policy: { ...policy, [key]: Number(e.target.value) },
          })
        }
      />
    </Field>
  );
  return (
    <>
      <section className="rounded-xl border bg-card p-5">
        <h2 className="mb-5 flex items-center gap-2">
          <Network className="size-5 text-primary" />
          {w("3 · 网络连接方案", "3 · Network connections")}
        </h2>
        <div className="grid gap-5 md:grid-cols-2">
          <Field label={w("计算网络技术", "Compute network technology")}>
            <Choice
              label={w("计算网络技术", "Compute network technology")}
              value={value.network_technology}
              onChange={(technology) =>
                change({
                  ...value,
                  network_technology:
                    technology as InputModel["network_technology"],
                  compute_pattern: undefined,
                })
              }
              options={[
                [
                  "recommend",
                  w(
                    "按设备与参考架构推荐",
                    "Recommend from equipment and references",
                  ),
                ],
                ["roce", "Ethernet / RoCE"],
                ["infiniband", "InfiniBand"],
                ["ethernet", "Ethernet"],
              ]}
            />
          </Field>
          <Field label={w("连接介质方案", "Cabling approach")}>
            <Choice
              label={w("连接介质方案", "Cabling approach")}
              value={value.cabling_method || "recommend"}
              onChange={(method) =>
                change({
                  ...value,
                  cabling_method: method as InputModel["cabling_method"],
                })
              }
              options={[
                [
                  "recommend",
                  w(
                    "按兼容性与距离推荐",
                    "Recommend by compatibility and reach",
                  ),
                ],
                ["dac", w("DAC 直连铜缆", "DAC direct attach copper")],
                ["aoc", w("AOC 有源光缆", "AOC active optical cable")],
                [
                  "optical_transceiver",
                  w("可插拔光模块 + 配套光纤", "Pluggable optics + fiber"),
                ],
              ]}
            />
          </Field>
        </div>
        <div className="mt-5 flex flex-wrap gap-5">
          {(["include_oob", "include_storage"] as const).map((key) => (
            <label key={key} className="flex items-center gap-2 text-sm">
              <Checkbox
                checked={value[key] || false}
                onCheckedChange={(checked) =>
                  change({ ...value, [key]: checked === true })
                }
              />
              {key === "include_oob"
                ? w(
                    "规划独立带外管理网络",
                    "Include an independent OOB network",
                  )
                : w(
                    "规划独立存储网络",
                    "Include an independent storage network",
                  )}
            </label>
          ))}
        </div>
        <div className="mt-6 border-t pt-5">
          <h3 className="text-sm font-medium">
            {w("设备组连接模式", "Device-group connection modes")}
          </h3>
          <p className="mt-2 text-xs leading-5 text-muted-foreground">
            {w(
              "型号提供可用模式，整组应用。800G 原生连接与双 400G 通道分别计数；不会将两种模式混成同一种物料。",
              "Apply exact model capabilities to each group. Native 800G and dual 400G channels have separate port and procurement accounting.",
            )}
          </p>
          <ErrorNotice
            error={catalog.error}
            retry={() => void catalog.refetch()}
          />
          {catalog.isPending ? (
            <Skeleton className="mt-4 h-20" />
          ) : (
            <div className="mt-4 divide-y">
              {value.device_groups.map((g, index) => {
                const model = g.model_revision_id
                  ? models.get(g.model_revision_id)
                  : undefined;
                const families = profiles(
                  model?.port_templates || [],
                  g.asset_type,
                );
                const excluded = excludedPorts(
                  model?.port_templates || [],
                  g.port_modes || [],
                );
                return (
                  <div key={g.group_key || index} className="py-4 first:pt-0">
                    <div className="mb-3 flex items-center gap-3">
                      <span className="font-medium">
                        {g.group_key || w("未命名设备组", "Unnamed group")}
                      </span>
                      <Badge variant="secondary">
                        {g.quantity.toLocaleString()} {w("台", "devices")}
                      </Badge>
                      <Button
                        type="button"
                        variant="ghost"
                        size="sm"
                        className="ml-auto"
                        onClick={() => editGroup(index)}
                      >
                        <MapPin className="size-3.5" />
                        {w("位置限制", "Placement constraints")}
                      </Button>
                    </div>
                    {families.length ? (
                      families.map((ports, fi) => {
                        const paths = new Set(
                          ports.map((p) => p.template_path),
                        );
                        const current = ports.map(
                          (p) =>
                            g.port_modes?.find(
                              (m) => m.template_path === p.template_path,
                            )?.mode_name || "native",
                        );
                        const selected = current.every((m) => m === current[0])
                          ? current[0]
                          : "custom";
                        const modes = (ports[0].breakout_modes || []).filter(
                          (mode) =>
                            ports.every((p) =>
                              p.breakout_modes?.some(
                                (m) =>
                                  m.mode_name === mode.mode_name &&
                                  m.child_count === mode.child_count &&
                                  m.child_speed_bps === mode.child_speed_bps,
                              ),
                            ),
                        );
                        const mode = modes.find(
                          (m) => m.mode_name === selected,
                        );
                        return (
                          <div
                            key={fi}
                            className="mt-3 grid items-center gap-3 rounded-lg bg-muted/35 p-3 md:grid-cols-[1fr_260px]"
                          >
                            <div>
                              <p className="text-sm">
                                {ports[0].connector || w("接口", "Interface")} ·{" "}
                                {ports.length}{" "}
                                {w(
                                  "个物理端口 / 台",
                                  "physical ports / device",
                                )}
                              </p>
                              <p className="mt-1 text-xs text-muted-foreground">
                                {mode
                                  ? `${ports.filter((p) => !excluded.has(p.template_path)).length * mode.child_count} × ${mode.child_speed_bps / 1e9}G`
                                  : ports[0].supported_speed_bps
                                      .map((rate) => `${rate / 1e9}G`)
                                      .join(" / ")}{" "}
                                · {w("规划能力", "Planning capability")}
                              </p>
                            </div>
                            <Choice
                              disabled={!modes.length && selected === "native"}
                              label={`${g.group_key} ${ports[0].connector || ""} ${fi + 1} ${w("端口模式", "port mode")}`}
                              value={selected}
                              onChange={(name) => {
                                if (name === "custom") return;
                                const retained = (g.port_modes || []).filter(
                                  (m) => !paths.has(m.template_path),
                                );
                                change({
                                  ...value,
                                  device_groups: value.device_groups.map(
                                    (group, i) =>
                                      i === index
                                        ? {
                                            ...group,
                                            port_modes: [
                                              ...retained,
                                              ...(name === "native"
                                                ? []
                                                : ports.map((p) => ({
                                                    template_path:
                                                      p.template_path,
                                                    mode_name: name,
                                                  }))),
                                            ],
                                          }
                                        : group,
                                  ),
                                });
                              }}
                              options={[
                                [
                                  "native",
                                  w(
                                    "保持型号端口，不展开通道",
                                    "Keep model ports, no channel expansion",
                                  ),
                                ],
                                ...modes.map(
                                  (m) =>
                                    [
                                      m.mode_name,
                                      `${m.mode_name} · ${m.child_count}×${m.child_speed_bps / 1e9}G`,
                                    ] as [string, string],
                                ),
                                ...(selected === "custom"
                                  ? ([
                                      [
                                        "custom",
                                        w(
                                          "已有逐端口设置",
                                          "Existing per-port choices",
                                        ),
                                      ],
                                    ] as [string, string][])
                                  : []),
                              ]}
                            />
                          </div>
                        );
                      })
                    ) : (
                      <p className="text-xs text-muted-foreground">
                        {!model
                          ? w(
                              "关联型号后读取真实端口模式；当前设备需求仍可保留。",
                              "Bind a model to read exact modes; the device demand is retained.",
                            )
                          : w(
                              "该型号未登记适用的网络端口模板。",
                              "No applicable network port templates are registered.",
                            )}
                      </p>
                    )}
                  </div>
                );
              })}
            </div>
          )}
        </div>
        <details className="mt-5 border-t pt-4">
          <summary className="cursor-pointer text-sm font-medium">
            <Cable className="mr-2 inline size-4 text-primary" />
            {w("线缆长度与采购余量", "Cable reach and procurement slack")}
          </summary>
          <p className="mt-3 text-xs leading-5 text-muted-foreground">
            {w(
              "长度由机柜空间和已登记路径估算，用于筛选标准长度 SKU；以下只控制余量，不替代现场路径。",
              "Rack geometry and registered paths estimate reach for standard SKUs; slack settings do not replace the path.",
            )}
          </p>
          <div className="mt-4 grid gap-4 md:grid-cols-2">
            {numeric(
              "service_slack_m",
              w("维护预留长度（m）", "Service slack (m)"),
            )}
            {numeric(
              "maximum_extra_slack_m",
              w("优选标准线缆额外余量（m）", "Preferred extra SKU slack (m)"),
            )}
          </div>
        </details>
      </section>
      <section className="rounded-xl border bg-card p-5">
        <h2 className="mb-5 flex items-center gap-2">
          <ShieldCheck className="size-5 text-primary" />
          {w("4 · 冗余与扩容要求", "4 · Redundancy and expansion")}
        </h2>
        <div className="grid gap-5 md:grid-cols-2">
          <Field label={w("计算网络隔离要求", "Compute-network separation")}>
            <Choice
              label={w("计算网络隔离要求", "Compute-network separation")}
              value={value.compute_pattern || "recommend"}
              onChange={(pattern) =>
                change({
                  ...value,
                  compute_pattern:
                    pattern === "recommend"
                      ? undefined
                      : (pattern as InputModel["compute_pattern"]),
                })
              }
              options={[
                [
                  "recommend",
                  w(
                    "遵循适用参考架构",
                    "Follow the applicable reference architecture",
                  ),
                ],
                ...computePatterns.map(
                  (p) =>
                    [
                      p.pattern_id,
                      patternNames[p.pattern_id] || p.pattern_id,
                    ] as [string, string],
                ),
                ...(value.compute_pattern &&
                !computePatterns.some(
                  (p) => p.pattern_id === value.compute_pattern,
                )
                  ? [
                      [
                        value.compute_pattern,
                        patternNames[value.compute_pattern] ||
                          value.compute_pattern,
                      ] as [string, string],
                    ]
                  : []),
              ]}
            />
          </Field>
          {numeric(
            "reserve_u",
            w("每柜顶部扩容预留（U）", "Top-of-rack expansion reservation (U)"),
          )}
        </div>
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
          {w("补充说明（可选）", "Additional context (optional)")}
        </summary>
        <p className="my-3 text-xs leading-5 text-muted-foreground">
          {w(
            "供 AI 理解客户背景，例如已批准的实施标准。固定机柜、同柜或分柜要求请使用设备组的“位置限制”，以便参与计算。",
            "AI context such as approved customer implementation standards. Use group placement constraints for fixed racks, co-location or separation to affect calculations.",
          )}
        </p>
        <Textarea
          aria-label={w("补充说明", "Additional context")}
          value={value.constraints.join("\n")}
          onChange={(e) =>
            change({ ...value, constraints: e.target.value.split("\n") })
          }
        />
      </details>
    </>
  );
}
