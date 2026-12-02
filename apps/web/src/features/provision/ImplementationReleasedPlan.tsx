import { useState } from "react";
import { Button } from "@keel/ui/components/button";
import { settingLabel } from "./AlignmentModel";
import {
  AlignmentNetworkPlan,
  useAlignmentLinks,
} from "./AlignmentNetworkPlan";
import { ErrorNotice } from "../admin/common";
import type { Target, Words } from "./ExecutionShared";

export function ImplementationReleasedPlan({
  targets,
  cacheKey,
  w,
}: {
  targets: Target[];
  cacheKey: unknown[];
  w: Words;
}) {
  const [selected, setSelected] = useState("");
  const target = targets.find((t) => t.target_id === selected) ?? targets[0];
  return (
    <section className="space-y-3 rounded-lg border p-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="font-semibold">
          {w("已发布的服务器方案", "Released server plan")}
        </h2>
        {!!targets.length && (
          <select
            aria-label={w("核对服务器方案", "Inspect server plan")}
            className="h-9 rounded-md border bg-background px-2 text-sm"
            value={target?.target_id}
            onChange={(event) => setSelected(event.target.value)}
          >
            {targets.map((t) => (
              <option key={t.target_id} value={t.target_id}>
                {t.display_name}
              </option>
            ))}
          </select>
        )}
      </div>
      {target ? (
        <ReleasedDetails
          key={target.target_id}
          target={target}
          cacheKey={cacheKey}
          w={w}
        />
      ) : (
        <p className="text-sm text-muted-foreground">
          {w(
            "选择组内设备后查看已发布方案。",
            "Select group members to inspect the released plan.",
          )}
        </p>
      )}
    </section>
  );
}

function ReleasedDetails({
  target,
  cacheKey,
  w,
}: {
  target: Target;
  cacheKey: unknown[];
  w: Words;
}) {
  const links = useAlignmentLinks(target, cacheKey);
  const compute = (links.data ?? []).filter(
    (link) =>
      link.fabric_type === "compute" || link.fabric_type === "gpu_compute",
  );
  const [open, setOpen] = useState(true);
  const settings = target.approved_settings ?? [];
  const versions = Object.entries(target.desired_software ?? {});
  const labels = new Map<string, string>();
  for (const link of links.data ?? []) {
    for (const id of [link.connection_id, link.local_port_id, link.bond_id]) {
      if (id && link.local_port_name)
        labels.set(id, link.bond_id === id ? "Bond" : link.local_port_name);
    }
  }
  return (
    <>
      <div className="flex flex-wrap gap-x-4 gap-y-2 text-sm">
        <strong>{target.model_name || target.display_name}</strong>
        {links.isSuccess && (
          <span>
            {w("计算网口", "Compute ports")} ·{" "}
            {
              new Set(
                compute.map((link) => link.local_port_id ?? link.connection_id),
              ).size
            }
          </span>
        )}
      </div>
      <ErrorNotice error={links.error} />
      {!!target.host_link_count && (
        <>
          <Button
            type="button"
            variant="outline"
            size="sm"
            aria-expanded={open}
            onClick={() => setOpen(!open)}
          >
            {w("规划端口与对端", "Planned ports and peers")} ·{" "}
            {target.host_link_count}
          </Button>
          {open && (
            <AlignmentNetworkPlan target={target} cacheKey={cacheKey} w={w} />
          )}
        </>
      )}
      {!!(settings.length || versions.length) && (
        <dl className="grid max-h-60 gap-x-4 gap-y-2 overflow-auto border-t pt-2 text-sm sm:grid-cols-2">
          {versions.map(([key, value]) => (
            <div key={key}>
              <dt className="text-muted-foreground">{key}</dt>
              <dd>{value}</dd>
            </div>
          ))}
          {settings.map((setting) => {
            const [label, value] = settingLabel(setting, w);
            return (
              <div key={setting.kind + setting.name}>
                <dt className="text-muted-foreground">
                  {[labels.get(setting.name), label]
                    .filter(Boolean)
                    .join(" · ")}
                </dt>
                <dd className="break-words">{value}</dd>
              </div>
            );
          })}
        </dl>
      )}
      {!settings.length && !versions.length && (
        <p className="text-sm text-muted-foreground">
          {w(
            "发布中没有主机实施参数。按本组需求补录软件、服务或地址。",
            "The release has no host implementation parameters. Add group software, service or address requirements below.",
          )}
        </p>
      )}
    </>
  );
}
