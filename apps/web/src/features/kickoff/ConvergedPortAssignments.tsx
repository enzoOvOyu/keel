import { useState } from "react";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import type { NetworkWords } from "./network-demand";

type Binding = components["schemas"]["KickoffConvergedPortBinding"];
type Port = components["schemas"]["CmdbPortTemplate"];
export type PortAssignments = {
  value: Binding[];
  change: (bindings: Binding[]) => void;
};

export function ConvergedPortAssignments({
  ports,
  assignments,
  w,
}: {
  ports: Port[];
  assignments: PortAssignments;
  w: NetworkWords;
}) {
  const [open, setOpen] = useState(assignments.value.length > 0);
  const services = {
    control: w("控制面", "Control"),
    misc: w("其他业务", "Miscellaneous"),
    hps: "HPS",
    cmx: "CMX",
    data_lake: w("数据湖", "Data lake"),
  };
  const fields = ports.flatMap((port) => {
    if (!["physical", "ethernet"].includes(port.port_kind)) return [];
    const path = port.template_path.toLowerCase().split("/");
    const storage = path.includes("storage") || path.includes("storage-inband");
    const management =
      /(?:^|\/)(?:management\/(?:host|eth0|lan)|inband|in-band-management|inband-management)(?:\/|$)/.test(
        path.join("/"),
      ) && !path.includes("oob");
    if (!storage && !management) return [];
    return [
      {
        port,
        services: storage
          ? (["hps", "cmx", "data_lake"] as const)
          : (["control", "misc"] as const),
      },
    ];
  });
  if (!fields.length) return null;
  function update(path: string, binding?: Binding) {
    assignments.change([
      ...assignments.value.filter((b) => b.port_path !== path),
      ...(binding ? [binding] : []),
    ]);
  }
  return (
    <section className="border-t pt-3">
      <Button
        type="button"
        variant="outline"
        size="sm"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        {w("按端口指定融合网用途", "Assign converged services by port")}
      </Button>
      {open && (
        <div className="mt-2 space-y-2">
          <p className="text-xs text-muted-foreground">
            {w(
              "全部留空沿用设备组用途。逐口指定后，仅选中的端口参与融合网接线。",
              "Leave all ports empty to inherit the group service. Individual assignments use only the selected ports.",
            )}
          </p>
          {fields.map(({ port, services: allowed }) => {
            const binding = assignments.value.find(
              (b) => b.port_path === port.template_path,
            );
            return (
              <div key={port.template_path} className="space-y-1 text-sm">
                <label className="flex items-center justify-between gap-2">
                  {port.name}
                  <select
                    className="rounded border bg-background px-2 py-1"
                    value={binding?.service ?? ""}
                    onChange={(e) => {
                      const service = allowed.find((s) => s === e.target.value);
                      update(
                        port.template_path,
                        service
                          ? {
                              port_path: port.template_path,
                              service,
                              accesses: binding?.accesses?.filter(
                                (s) => s !== service,
                              ),
                            }
                          : undefined,
                      );
                    }}
                  >
                    <option value="">{w("未指定", "Unassigned")}</option>
                    {allowed.map((s) => (
                      <option key={s} value={s}>
                        {services[s]}
                      </option>
                    ))}
                  </select>
                </label>
                {binding && (
                  <fieldset className="flex flex-wrap gap-x-3 text-xs">
                    <legend>
                      {w("经此口访问", "Services reached via this port")}
                    </legend>
                    {(Object.keys(services) as Binding["service"][])
                      .filter((s) => s !== binding.service)
                      .map((s) => (
                        <label key={s}>
                          <input
                            type="checkbox"
                            checked={binding.accesses?.includes(s) ?? false}
                            onChange={(e) =>
                              update(port.template_path, {
                                ...binding,
                                accesses: e.target.checked
                                  ? [...(binding.accesses ?? []), s]
                                  : binding.accesses?.filter((v) => v !== s),
                              })
                            }
                          />{" "}
                          {services[s]}
                        </label>
                      ))}
                  </fieldset>
                )}
              </div>
            );
          })}
        </div>
      )}
    </section>
  );
}
