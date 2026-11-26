import { useTranslation } from "react-i18next";
import { Cpu, Layers } from "lucide-react";
import { Button } from "@keel/ui/components/button";
import { QueryState, Pager } from "./QueryShared";
import {
  useRevisionSection,
  useSubgraph,
  type useTopologySource,
} from "./query";
import type { SetView } from "./shared";
import { useEngineeringCopy } from "./CablingTraceShared";

// NVLink consumes canonical component/relationship pages, never Ethernet Cable adjacency.
export function NetworkHardware({
  source,
  set,
}: {
  source: ReturnType<typeof useTopologySource>;
  set: SetView;
}) {
  const { t } = useTranslation();
  const c = useEngineeringCopy();
  const actual = source.source.stage !== "planning";
  const components = useRevisionSection(source, "components");
  const relations = useRevisionSection(source, "relationships");
  const rootAssets = useSubgraph(
    source,
    { view: "assets", limit: 100, network_scope: undefined },
    !!source.source.root_id,
  );
  const rootIds = new Set([
    source.source.root_id,
    ...(rootAssets.data?.nodes ?? []).map((n) => n.asset.ci_id),
  ]);
  const facts =
    components.data?.section === "components" ? components.data.items : [];
  const byId = new Map(facts.map((c) => [c.ci_id, c]));
  const insideRoot = (id: string) => {
    let current = id;
    while (byId.has(current) && !rootIds.has(current)) {
      current = byId.get(current)!.parent_ci_id;
    }
    return rootIds.has(current);
  };
  const links =
    relations.data?.section === "relationships"
      ? relations.data.items.filter(
          (r) =>
            r.relationship_type === "nvlink_connected_to" &&
            (actual
              ? ["observed", "verified"].includes(r.fact_state)
              : ["planned", "expected"].includes(r.fact_state)) &&
            (!source.source.root_id ||
              insideRoot(r.from_ci_id) ||
              insideRoot(r.to_ci_id)),
        )
      : [];
  const endpointIds = new Set(links.flatMap((r) => [r.from_ci_id, r.to_ci_id]));
  const devices = facts.filter(
    (c) =>
      ["gpu", "nvswitch"].includes(c.component_type) &&
      endpointIds.has(c.ci_id),
  );
  const names = new Map(devices.map((c) => [c.ci_id, c.display_name]));
  return (
    <section className="topo-surface overflow-hidden">
      <header className="flex items-center gap-2 border-b p-4 font-semibold">
        <Cpu className="size-4" />
        NVLink / NVSwitch{" "}
        <span className="ml-auto text-xs font-normal text-muted-foreground">
          {t("network.hardwareSource")}
        </span>
      </header>
      <QueryState query={components} />
      <QueryState query={relations} />
      {source.source.root_id && <QueryState query={rootAssets} />}
      <div className="space-y-5 p-4">
        {["nvswitch", "gpu"].map((kind) => (
          <section key={kind}>
            <h3 className="mb-2 flex items-center gap-2 text-sm font-medium">
              <Layers className="size-4" />
              {kind === "gpu" ? "GPU" : "NVSwitch"} ·{" "}
              {devices.filter((c) => c.component_type === kind).length}
            </h3>
            <div className="grid gap-2 sm:grid-cols-3 xl:grid-cols-6">
              {devices
                .filter((c) => c.component_type === kind)
                .map((c) => (
                  <Button
                    key={c.ci_id}
                    variant="outline"
                    className="h-auto min-w-0 flex-col items-start py-2 text-left"
                    onClick={() =>
                      set({ selected: c.ci_id, selected_kind: "component" })
                    }
                  >
                    <span className="w-full truncate">{c.display_name}</span>
                    <span className="text-xs font-normal text-muted-foreground">
                      {t("topo." + c.fact_state)}
                    </span>
                  </Button>
                ))}
            </div>
          </section>
        ))}
        <div className="overflow-auto">
          <table className="w-full text-sm">
            <thead>
              <tr className="border-b text-xs text-muted-foreground">
                <th className="py-2 text-left">GPU / NVSwitch</th>
                <th className="text-left">NVLink</th>
                <th className="text-left">GPU / NVSwitch</th>
              </tr>
            </thead>
            <tbody>
              {links.map((r) => (
                <tr key={r.relationship_id} className="border-b">
                  <td className="py-3">
                    {names.get(r.from_ci_id) ??
                      r.from_display_name ??
                      t("network.hardwareEndpointDeferred")}
                  </td>
                  <td>
                    <Button
                      variant="ghost"
                      size="sm"
                      onClick={() =>
                        set({
                          selected: r.relationship_id,
                          selected_kind: "relationship",
                        })
                      }
                    >
                      {t("topo." + r.fact_state)} ·{" "}
                      {t("network.inspectRelationship")}
                    </Button>
                  </td>
                  <td>
                    {names.get(r.to_ci_id) ??
                      r.to_display_name ??
                      t("network.hardwareEndpointDeferred")}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {relations.data && !links.length && (
          <p role="status" className="text-sm text-muted-foreground">
            {actual
              ? c(
                  "当前窗口未捕获实际 NVLink 关系。",
                  "No observed NVLink relationships in this window.",
                )
              : t("network.nvlinkEmpty")}
          </p>
        )}
        <div className="flex flex-wrap gap-4">
          <Pager
            more={components.data?.has_more ?? false}
            cursor={components.data?.next_cursor ?? null}
            name="hardware_components_cursor"
            set={set}
          />
          <Pager
            more={relations.data?.has_more ?? false}
            cursor={relations.data?.next_cursor ?? null}
            name="hardware_relationships_cursor"
            set={set}
          />
        </div>
        {(components.data?.has_more ||
          relations.data?.has_more ||
          (source.source.root_id && rootAssets.data?.has_more)) && (
          <p role="status" className="text-xs text-warning">
            {t("network.hardwarePartial")}
          </p>
        )}
        <p className="text-xs text-muted-foreground">
          {t("network.nvlinkDomainGap")}
        </p>
      </div>
    </section>
  );
}
