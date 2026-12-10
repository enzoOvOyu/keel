import { useState } from "react";
import type { components } from "@keel/api-client/schema";
import { Button } from "@keel/ui/components/button";
import type { NetworkWords } from "./network-demand";

type Sizing = components["schemas"]["KickoffHgxNcpSizing"];

export function HgxNetworkParameters({
  sizing: s,
  platforms,
  w,
  inspect,
}: {
  sizing: Sizing;
  platforms: string[];
  w: NetworkWords;
  inspect?: (plane: string, rail: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const native400 = s.document_id === "RA-11859-001";
  const nic = native400 ? "B3140H" : "CX-8";
  const platform = platforms[0]?.toUpperCase() ?? "";
  const planes = Array.from({ length: s.planes }, (_, i) => i + 1);
  // The HGX NVL8 document defines eight numbered GPU/CX-8 rails per node.
  const rails = Array.from({ length: 8 }, (_, i) => i + 1);
  const path = (shuffle: boolean) =>
    shuffle ? w("经 Shuffle", "Via shuffle") : w("直连", "Direct");
  return (
    <section className="border-t px-4 py-3 text-sm">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h4 className="font-semibold">{w("网络参数", "Network parameters")}</h4>
        <Button
          type="button"
          size="sm"
          variant="outline"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
        >
          {open
            ? w("收起端口映射", "Hide port map")
            : w("查看端口映射", "View port map")}
        </Button>
      </div>
      <dl className="mt-2 grid grid-cols-[auto_1fr] gap-x-4 gap-y-2">
        <dt>{w("计算规模", "Compute scale")}</dt>
        <dd>
          {s.nodes} × HGX {platform} NVL8 · {s.su_count} SU · {s.nodes_per_su}{" "}
          {w("台/SU", "nodes/SU")}
        </dd>
        <dt>{w("节点接入", "Node access")}</dt>
        <dd>
          8 × {nic} · {s.planes} Plane × {s.lane_gbps}G / Rail ·{" "}
          {(8 * s.planes * s.lane_gbps) / 1000} Tb/s {w("单向", "one-way")}
        </dd>
        <dt>{w("交换层", "Switch tiers")}</dt>
        <dd>
          Leaf × {s.leaf_count} · Spine × {s.spine_count}
          {s.super_spine_count > 0 && ` · SuperSpine × ${s.super_spine_count}`}
        </dd>
        <dt>{w("光纤路径", "Fiber path")}</dt>
        <dd>
          {nic} → Leaf {path(s.access_shuffle)} · Leaf → Spine{" "}
          {path(s.uplink_shuffle)}
          {s.super_spine_count > 0 && ` · Spine → SuperSpine ${path(false)}`}
        </dd>
      </dl>
      {open && (
        <div className="mt-3 overflow-x-auto">
          <table className="w-full text-left text-xs tabular-nums">
            <caption className="pb-2 text-left">
              {native400
                ? w(
                    "单节点参考映射 · 各 Rail 独占一个 400G 接口",
                    "Per-node map · one dedicated 400G interface per rail",
                  )
                : w(
                    "单节点参考映射 · 每个 OSFP 有两个 MPO 出口",
                    "Per-node reference mapping · two MPO exits per OSFP",
                  )}
            </caption>
            <thead>
              <tr>
                <th className="p-2">GPU / {nic} / Rail</th>
                <th>{native400 ? "QSFP112" : "OSFP"}</th>
                {planes.map((p) => (
                  <th key={p}>Plane {p}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rails.map((rail) => (
                <tr key={rail} className="border-t">
                  <th scope="row" className="p-2">
                    {rail} / {rail} / {rail}
                  </th>
                  <td>{rail}</td>
                  {planes.map((p) => {
                    const exit = `MPO ${Math.ceil(p / (400 / s.lane_gbps))} · ${s.lane_gbps}G`;
                    return (
                      <td key={p}>
                        {inspect ? (
                          <button
                            type="button"
                            className="text-primary underline-offset-2 hover:underline"
                            onClick={() => inspect(String(p), String(rail))}
                          >
                            {exit}
                          </button>
                        ) : (
                          exit
                        )}
                      </td>
                    );
                  })}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}
