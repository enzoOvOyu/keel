import type { components } from "@keel/api-client/schema";
import type { NetworkArea, NetworkWords } from "./network-demand";

type S = components["schemas"];
type Port = S["CmdbPortTemplate"];
type Group = S["KickoffInteractiveDeviceGroup"];

const rate = (bps: number) => `${bps / 1e9}G`;
function portMatches(port: Port, group: Group, area: NetworkArea) {
  const parts = port.template_path.toLowerCase().split("/");
  const tagged = (tags: string[]) => parts.some((part) => tags.includes(part));
  const bmc =
    tagged(["bmc", "oob"]) ||
    (group.asset_type === "switch" && tagged(["eth0"]));
  if (area === "oob") return group.purpose === "oob" || bmc;
  if (group.asset_type === "switch") return !bmc;
  if (area === "compute") return tagged(["cluster", "compute"]);
  return (
    !bmc &&
    tagged([
      "host",
      "lan",
      "inband",
      "in-band-management",
      "inband-management",
      "storage",
      "storage-inband",
    ])
  );
}

export function NetworkPortCapabilities({
  area,
  groups,
  models,
  pending,
  w,
}: {
  area: NetworkArea;
  groups: Group[];
  models: S["CmdbModelRevision"][];
  pending: boolean;
  w: NetworkWords;
}) {
  if (!groups.some((g) => g.model_revision_id)) return null;
  const revisions = new Map(
    models.map((model) => [model.model_revision_id, model]),
  );
  const read = (group: Group) => {
    const model = revisions.get(group.model_revision_id ?? "");
    if (!model) return undefined;
    const parentPorts = model.port_templates ?? [];
    const ports =
      group.asset_type === "rack_scale_system"
        ? (model.assembly_templates ?? []).flatMap((member) => {
            const purpose =
              area === "access"
                ? "management"
                : area === "cabling"
                  ? "compute"
                  : area;
            if (
              !member.external_network_purposes?.some(
                (networkPurpose) => networkPurpose === purpose,
              )
            )
              return [];
            const prefix = member.port_template_prefix;
            const overlay = prefix
              ? parentPorts.filter((port) =>
                  port.template_path.startsWith(prefix + "/"),
                )
              : [];
            const selectedPorts = overlay.length
              ? overlay
              : (revisions.get(member.model_revision_id ?? "")
                  ?.port_templates ?? []);
            return selectedPorts.filter((port) =>
              portMatches(
                port,
                { ...group, asset_type: member.asset_type },
                area,
              ),
            );
          })
        : parentPorts.filter((port) => portMatches(port, group, area));
    const forced = new Map(
      group.port_modes?.map((m) => [m.template_path, m.mode_name]),
    );
    const native = new Map<string, Set<number>>();
    const alternatives = new Set<string>();
    const chosen = new Set<string>();
    for (const port of ports) {
      const connector = port.connector ?? port.port_kind;
      const speeds = native.get(connector) ?? new Set<number>();
      for (const bps of port.supported_speed_bps) if (bps > 0) speeds.add(bps);
      native.set(connector, speeds);
      for (const mode of port.breakout_modes ?? []) {
        const label = `${mode.child_count}×${rate(mode.child_speed_bps)}`;
        alternatives.add(label);
        if (forced.get(port.template_path) === mode.mode_name)
          chosen.add(label);
      }
    }
    return [
      ...[...native].map(([connector, speeds]) =>
        [
          connector,
          [...speeds]
            .sort((a, b) => b - a)
            .map(rate)
            .join(" / "),
        ]
          .filter(Boolean)
          .join(" "),
      ),
      chosen.size
        ? w(
            `已选拆分 ${[...chosen].join(" / ")}`,
            `Selected breakout ${[...chosen].join(" / ")}`,
          )
        : alternatives.size
          ? w(
              `支持拆分 ${[...alternatives].join(" / ")}`,
              `Supports breakout ${[...alternatives].join(" / ")}`,
            )
          : "",
    ].filter(Boolean);
  };
  const rows = new Map<
    string,
    { label: string; detail: string[]; quantity: number }
  >();
  if (!pending) {
    for (const group of groups) {
      if (!group.model_revision_id) continue;
      const label = group.model_description || group.group_key;
      const detail = read(group) ?? [];
      const key = JSON.stringify([group.model_revision_id, label, detail]);
      const row = rows.get(key);
      if (row) row.quantity += group.quantity;
      else rows.set(key, { label, detail, quantity: group.quantity });
    }
  }

  return (
    <section className="space-y-2 border-t pt-3">
      <h3 className="text-sm font-semibold">
        {w("已选型号的端口能力", "Port capabilities of selected models")}
      </h3>
      {pending ? (
        <p role="status" className="text-xs text-muted-foreground">
          {w("正在读取型号配置…", "Loading the model configurations…")}
        </p>
      ) : (
        <ul className="max-h-60 divide-y overflow-y-auto">
          {[...rows].map(([key, { label, detail, quantity }]) => (
            <li key={key} className="space-y-0.5 py-2">
              <p className="break-words text-sm font-medium">
                {label}{" "}
                <span className="text-xs font-normal text-muted-foreground">
                  × {quantity}
                </span>
              </p>
              {detail.length ? (
                detail.map((line) => (
                  <p key={line} className="text-xs text-muted-foreground">
                    {line}
                  </p>
                ))
              ) : (
                <p className="text-xs text-muted-foreground">
                  {w(
                    "暂无可展示的对应端口能力",
                    "No matching port capability available",
                  )}
                </p>
              )}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
