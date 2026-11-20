import { useTranslation } from "react-i18next";
import { Badge } from "@keel/ui/components/badge";
import { Button } from "@keel/ui/components/button";
import { ArrowRight, Cable, Cpu, Network, Zap } from "lucide-react";
import { CopyValue } from "../admin/common";
import {
  assemblyMemberTemplate,
  assemblyPosition,
  sourceAssemblyStart,
  type RackNode,
} from "./rack-scale";

const memberProfiles = {
  compute_tray: {
    label: ["计算托盘", "Compute tray"],
    components: ["计算硬件", "Compute hardware"],
    connections: ["端口与外联", "Ports & external links"],
    kinds: ["gpu", "nic", "dpu", "hca", "cpu"],
    icon: Cpu,
  },
  switch_tray: {
    label: ["NVLink 交换托盘", "NVLink switch tray"],
    components: ["NVSwitch 组件", "NVSwitch components"],
    connections: ["NVLink 端接", "NVLink connections"],
    kinds: ["nvswitch"],
    icon: Network,
  },
  power_shelf: {
    label: ["电源架", "Power shelf"],
    components: ["电源模块", "Power modules"],
    connections: ["网络管理口", "Network management ports"],
    kinds: ["psu"],
    icon: Zap,
  },
  switch: {
    label: ["柜内管理交换机", "In-rack management switch"],
    components: ["硬件组件", "Hardware components"],
    connections: ["管理端口与端接", "Management ports & links"],
    kinds: ["optic"],
    icon: Network,
  },
} as const;

export type NVL72MemberContext = {
  root: RackNode;
  planning: boolean;
  heightU?: number | null;
};

export function nvl72MemberProfile(node: RackNode) {
  const kind = node.asset.asset_type;
  if (
    kind === "compute_tray" ||
    kind === "switch_tray" ||
    kind === "power_shelf"
  )
    return memberProfiles[kind];
  if (
    kind === "switch" &&
    (node.asset.assembly_template_path?.split("/")[0] === "management-tor" ||
      /\b(?:oob|management)\b/i.test(node.asset.device_role ?? ""))
  )
    return memberProfiles.switch;
}

export function NVL72MemberOverview({
  node,
  context,
  profile,
  openTab,
}: {
  node: RackNode;
  context: NVL72MemberContext;
  profile: NonNullable<ReturnType<typeof nvl72MemberProfile>>;
  openTab: (tab: string) => void;
}) {
  const { t, i18n } = useTranslation();
  const zh = i18n.language.startsWith("zh");
  const word = (a: string, b: string) => (zh ? a : b);
  const { root, heightU, planning } = context;
  const template = assemblyMemberTemplate(root, node);
  const planned = planning && node.asset.fact_state === "planned";
  const source = planned ? node.asset.source_details : undefined;
  const position = assemblyPosition(node, heightU, planned, root);
  const start =
    node.placement?.u_start ??
    position?.u_start ??
    (planned ? sourceAssemblyStart(node) : undefined);
  const size =
    node.placement?.u_height ??
    position?.u_height ??
    source?.u_height ??
    template?.u_height;
  const face = node.placement?.mounting_face ?? source?.mounting_face;
  const rated = node.model?.specification;
  const output = rated?.infrastructure?.output_power_w;
  const maximum = rated?.infrastructure?.maximum_power_w;
  const primaryComponents = (node.component_counts ?? []).filter((x) =>
    profile.kinds.some((kind) => kind === x.component_type),
  );
  const hasHardware =
    profile !== memberProfiles.switch || !!node.component_counts?.length;
  const model = node.asset.model_name ?? source?.model_name;
  const managementAddress =
    profile === memberProfiles.switch
      ? source?.engineering?.management_ip
      : undefined;
  const row = (label: string, value: string | number) => (
    <div className="flex justify-between gap-4 py-2">
      <dt className="shrink-0 text-muted-foreground">{label}</dt>
      <dd className="min-w-0 break-words text-right font-medium">{value}</dd>
    </div>
  );

  return (
    <div className="space-y-5 p-4" data-nvl72-member={node.asset.asset_type}>
      <section className="rounded-lg border bg-muted/20 px-3 py-2">
        <dl>
          {row(
            node.placement
              ? word("登记落位", "Registered placement")
              : word("规划 U 位", "Planned U position"),
            start != null ? `U${start}` : word("未登记", "Not recorded"),
          )}
          {size != null &&
            row(
              node.placement || source?.u_height != null
                ? word("设备高度", "Device height")
                : word("型号预期高度", "Expected model height"),
              `${size}U`,
            )}
          {face &&
            row(
              word("安装面", "Mounting face"),
              t(
                "rack." +
                  ({ front: "front", rear: "rear", both: "dual" }[face] ??
                    "unknown"),
              ),
            )}
          {model &&
            row(
              node.asset.model_name
                ? word("已关联型号", "Bound model")
                : word("来源型号", "Source model"),
              model,
            )}
          {managementAddress &&
            row(
              word("规划管理地址", "Planned management address"),
              managementAddress,
            )}
          {row(word("所属整柜", "Rack system"), root.asset.display_name)}
        </dl>
      </section>

      {hasHardware && (
        <section className="space-y-2">
          <h4 className="font-medium">
            {word(profile.components[0], profile.components[1])}
          </h4>
          {primaryComponents.length ? (
            <div className="flex flex-wrap gap-2">
              {primaryComponents.map((x) => (
                <Badge key={x.component_type} variant="secondary">
                  {x.component_type === "nvswitch"
                    ? "NVSwitch"
                    : x.component_type.toUpperCase()}{" "}
                  × {x.count}
                </Badge>
              ))}
            </div>
          ) : (
            <p className="text-xs text-muted-foreground">
              {word(
                "当前快照未登记此成员的实装组件。",
                "This snapshot has no installed components registered for this member.",
              )}
            </p>
          )}
          {node.asset.asset_type === "compute_tray" &&
            node.expected_gpu_count != null && (
              <p className="text-xs text-muted-foreground">
                {word("型号预期 GPU", "Model-expected GPUs")} ×{" "}
                {node.expected_gpu_count}
              </p>
            )}
          {node.asset.asset_type === "power_shelf" &&
            (output != null || maximum != null) && (
              <dl className="divide-y">
                {output != null &&
                  row(word("型号输出功率", "Model output"), `${output} W`)}
                {maximum != null &&
                  row(
                    word("型号最大功率", "Model maximum power"),
                    `${maximum} W`,
                  )}
              </dl>
            )}
          <Button
            size="sm"
            variant="ghost"
            className="justify-start px-0 text-primary"
            onClick={() => openTab("composition")}
          >
            {word("查看实装与型号预期", "View installed & model-expected")}{" "}
            <ArrowRight className="size-3.5" />
          </Button>
        </section>
      )}

      <section className="space-y-2 border-t pt-3">
        <h4 className="flex items-center gap-2 font-medium">
          <Cable className="size-3.5" />{" "}
          {word(profile.connections[0], profile.connections[1])}
        </h4>
        <p className="text-xs text-muted-foreground">
          {node.port_count
            ? word(
                `${node.port_count} 个登记端口`,
                `${node.port_count} registered ports`,
              )
            : word(
                "当前快照未登记此成员的端口。",
                "This snapshot has no ports registered for this member.",
              )}
        </p>
        <Button size="sm" variant="outline" onClick={() => openTab("cabling")}>
          {word("查看端口和对端", "View ports & remote endpoints")}{" "}
          <ArrowRight className="size-3.5" />
        </Button>
      </section>
      <details className="border-t pt-3">
        <summary className="cursor-pointer text-xs text-muted-foreground">
          {t("rack.identity")}
        </summary>
        <div className="mt-2 break-all">
          <CopyValue value={node.asset.asset_id} />
        </div>
      </details>
    </div>
  );
}
