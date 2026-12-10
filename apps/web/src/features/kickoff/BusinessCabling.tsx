import { useState } from "react";
import { Choice } from "./InteractiveFields";
import { DemandConfigurationPicker } from "./DemandConfigurationPicker";
import type { PlanningInput } from "./InteractiveInputs";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";

type Application = components["schemas"]["KickoffMaterialApplication"];
const applications: Record<Application, [string, string]> = {
  compute_access: ["GPU 计算接入", "GPU compute access"],
  compute_uplink: ["计算网交换机上联", "Compute uplinks"],
  management_access: ["带内管理接入", "In-band access"],
  management_uplink: ["带内管理上联", "In-band uplinks"],
  storage_access: ["存储接入", "Storage access"],
  storage_uplink: ["存储交换机上联", "Storage uplinks"],
  oob_access: ["BMC／设备管理口", "BMC / management ports"],
  oob_uplink: ["带外交换机上联", "OOB uplinks"],
};
export function BusinessCabling({
  value,
  change,
  disabled,
  w,
}: {
  value: PlanningInput;
  change: (v: PlanningInput) => void;
  disabled: boolean;
  w: (zh: string, en: string) => string;
}) {
  const [use, setUse] = useState<Application>("compute_access");
  const [end, setEnd] = useState("switch");
  const [kind, setKind] = useState<"cable" | "optic">("cable");
  const cableKey = "business/" + use;
  const opticKey = cableKey + "/" + end;
  const id =
    kind === "cable"
      ? value.cable_choices?.find((c) => c.compatibility_key === cableKey)
          ?.model_revision_id
      : value.optic_choices?.[opticKey];
  const stock = (value.material_demands ?? []).filter(
    (d) => d.material_type === kind,
  );
  function select(revision: string) {
    const next: PlanningInput = {
      ...value,
      cabling_method: "recommend",
      site_constraints: {
        ...value.site_constraints,
        allowed_cable_media: undefined,
        preferred_cabling: undefined,
      },
    };
    if (kind === "cable") {
      const choices = (value.cable_choices ?? []).filter(
        (c) => c.compatibility_key !== cableKey,
      );
      if (revision)
        choices.push({
          compatibility_key: cableKey,
          model_revision_id: revision,
        });
      next.cable_choices = choices.length ? choices : undefined;
    } else {
      const choices = { ...value.optic_choices };
      if (revision) choices[opticKey] = revision;
      else delete choices[opticKey];
      next.optic_choices = Object.keys(choices).length ? choices : undefined;
    }
    change(next);
  }
  return (
    <fieldset disabled={disabled} className="space-y-3">
      <Choice
        label={w("业务类型", "Network use")}
        value={use}
        options={Object.entries(applications).map(([k, n]) => [k, w(...n)])}
        onChange={(v) => {
          setUse(v as Application);
          if (v.endsWith("_uplink") && end === "host") setEnd("switch");
          if (v.endsWith("_access") && end === "spine") setEnd("switch");
        }}
      />
      <div className="flex gap-2">
        {(["cable", "optic"] as const).map((k) => (
          <Button
            type="button"
            key={k}
            size="sm"
            variant={kind === k ? "secondary" : "outline"}
            aria-pressed={kind === k}
            onClick={() => setKind(k)}
          >
            {k === "cable"
              ? w("线缆型号", "Cable model")
              : w("光模块用途", "Optic use")}
          </Button>
        ))}
      </div>
      {kind === "optic" && (
        <Choice
          label={w("安装位置", "Installation point")}
          value={end}
          options={
            use.endsWith("_uplink")
              ? [
                  ["switch", w("接入交换机端", "Access switch")],
                  ["spine", w("汇聚／Spine 端", "Aggregation / spine")],
                ]
              : [
                  ["host", w("设备端", "Device")],
                  ["switch", w("接入交换机端", "Access switch")],
                ]
          }
          onChange={setEnd}
        />
      )}
      {stock.length ? (
        <label className="grid gap-1 text-sm">
          {w("从本期物料中选择", "Select from project BOM")}
          <select
            className="h-9 rounded-md border bg-background px-2"
            value={id ?? ""}
            onChange={(e) => select(e.target.value)}
          >
            <option value="">
              {w("按 BOM 用途和端口自动匹配", "Match BOM use and ports")}
            </option>
            {stock
              .filter(
                (d) => !d.applications?.length || d.applications.includes(use),
              )
              .map((d) => (
                <option key={d.model_revision_id} value={d.model_revision_id}>
                  {d.label} × {d.quantity}
                </option>
              ))}
          </select>
        </label>
      ) : (
        <DemandConfigurationPicker
          key={kind + use + end}
          compact
          modelType={kind}
          value={id ?? ""}
          onChange={select}
        />
      )}
      {id && !stock.length && (
        <Button
          type="button"
          variant="ghost"
          size="sm"
          onClick={() => select("")}
        >
          {w("恢复方案推荐", "Use design recommendation")}
        </Button>
      )}
      {kind === "cable" && (
        <p className="text-xs text-muted-foreground">
          {w(
            "选定型号后，按机柜、桥架和施工余量匹配可用标准长度。",
            "Cable length is sized from racks, trays and installation allowance.",
          )}
        </p>
      )}
    </fieldset>
  );
}
