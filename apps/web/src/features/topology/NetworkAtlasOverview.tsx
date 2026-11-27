import {
  ArrowUpRight,
  Cpu,
  Database,
  Network,
  ShieldCheck,
  Waypoints,
} from "lucide-react";
import { useEngineeringCopy } from "./CablingTraceShared";
import { atlasName, atlasTechnology } from "./network-atlas-labels";
import type { S } from "./query";

type Plane = S["TopologyAtlasPlane"];

function computeGroups(planes: Plane[]) {
  const groups = new Map<string, Plane[]>();
  for (const plane of planes) {
    // Match only registered identities, or the scoped legacy planning key.
    const key = plane.fabric_id
      ? JSON.stringify([plane.fabric_id, plane.technology])
      : legacyComputeKey(plane);
    const known = groups.get(key) ?? [];
    known.push(plane);
    groups.set(key, known);
  }
  return [...groups.entries()];
}

function legacyComputeKey(plane: Plane) {
  if (!plane.key.startsWith('["plane",')) return plane.key;
  const [, tech, group, side] = JSON.parse(plane.key) as [
    string,
    string,
    string,
    string,
  ];
  return (side === "A" || side === "B") && group
    ? JSON.stringify(["plane", tech, group])
    : plane.key;
}

function computeLabel(plane: Plane, fallback: string) {
  if (plane.fabric_id) return plane.label || fallback;
  return plane.plane && plane.label.endsWith(" · " + plane.plane)
    ? plane.label.slice(0, -plane.plane.length - 3)
    : plane.label || fallback;
}

export function NetworkAtlasOverview({
  planes,
  devices,
  links,
  state,
  onPlane,
}: {
  planes: Plane[];
  devices: number;
  links: number;
  state: string;
  onPlane: (key: string) => void;
}) {
  const c = useEngineeringCopy();
  const compute = computeGroups(
    planes.filter(
      (p) => p.network_kind === "compute" || p.network_kind === "infiniband",
    ),
  );
  const sections = [
    {
      kinds: ["storage", "storage_shared"],
      label: c("存储网络", "Storage fabric"),
      icon: Database,
      accent: "storage",
    },
    {
      kinds: ["inband"],
      label: c("带内管理", "In-band management"),
      icon: Network,
      accent: "inband",
    },
    {
      kinds: ["oob"],
      label: c("带外管理", "Out-of-band management"),
      icon: ShieldCheck,
      accent: "oob",
    },
    {
      kinds: ["ethernet", "nvlink", "other", "unclassified"],
      label: c("其他网络", "Other networks"),
      icon: Waypoints,
      accent: "other",
    },
  ]
    .map((section) => ({
      ...section,
      planes: planes.filter((p) => section.kinds.includes(p.network_kind)),
    }))
    .filter((section) => section.planes.length);
  return (
    <section
      className="atlas-overview"
      aria-label={c("网络平面总览", "Network plane overview")}
    >
      <header className="atlas-overview-head">
        <div>
          <h2>{c("网络平面总览", "Network fabric overview")}</h2>
          <span>{state}</span>
        </div>
        <dl>
          <div>
            <dt>{c("平面", "Planes")}</dt>
            <dd>{planes.length}</dd>
          </div>
          <div>
            <dt>{c("设备", "Devices")}</dt>
            <dd>{devices.toLocaleString()}</dd>
          </div>
          <div>
            <dt>{c("端接", "Terminations")}</dt>
            <dd>{links.toLocaleString()}</dd>
          </div>
        </dl>
      </header>
      {!planes.length ? (
        <p className="atlas-empty">
          {c(
            "当前快照没有已登记的网络平面。",
            "No network planes are registered in this snapshot.",
          )}
        </p>
      ) : (
        <div
          className={`atlas-overview-grid ${!compute.length || !sections.length ? "is-single" : ""}`}
        >
          {!!compute.length && (
            <section
              className="atlas-compute"
              aria-label={c("GPU 计算网", "Compute fabric")}
            >
              <h3>
                <Cpu size={17} />
                {c("GPU 计算网", "Compute fabric")}
              </h3>
              {compute.map(([id, group]) => {
                const sorted = [...group].sort((a, b) =>
                  (a.plane ?? "").localeCompare(b.plane ?? ""),
                );
                const first = sorted[0];
                return (
                  <div className="atlas-compute-row" key={id}>
                    <div className="atlas-fabric-name">
                      <strong
                        title={computeLabel(
                          first,
                          c("计算 Fabric", "Compute Fabric"),
                        )}
                      >
                        {computeLabel(
                          first,
                          c("计算 Fabric", "Compute Fabric"),
                        )}
                      </strong>
                      {first.technology && (
                        <small>{atlasTechnology(first.technology)}</small>
                      )}
                    </div>
                    <div className="atlas-compute-lanes">
                      {sorted.map((plane) => (
                        <button
                          type="button"
                          className="atlas-plane-tile"
                          data-plane={plane.plane}
                          key={plane.key}
                          aria-label={atlasName(plane, c)}
                          onClick={() => onPlane(plane.key)}
                        >
                          <span>
                            <i className="atlas-plane-line" />
                            {plane.plane === "A" || plane.plane === "B"
                              ? c(`${plane.plane} 面`, `Plane ${plane.plane}`)
                              : c("整面", "Full plane")}
                          </span>
                          <strong>
                            {plane.connection_count.toLocaleString()}
                            <small>{c("端接", "links")}</small>
                          </strong>
                          <ArrowUpRight
                            className="atlas-plane-arrow"
                            size={14}
                          />
                          {!!(plane.pods.length || plane.rails.length) && (
                            <small className="atlas-plane-facets">
                              {[
                                plane.pods.length
                                  ? `${plane.pods.length} Pod`
                                  : "",
                                plane.rails.length
                                  ? `${plane.rails.length} Rail`
                                  : "",
                              ]
                                .filter(Boolean)
                                .join(" · ")}
                            </small>
                          )}
                        </button>
                      ))}
                    </div>
                  </div>
                );
              })}
            </section>
          )}
          {!!sections.length && (
            <div className="atlas-service-networks">
              {sections.map(({ label, icon: Icon, accent, planes: items }) => (
                <section
                  key={accent}
                  className={`atlas-service-network is-${accent}`}
                  aria-label={label}
                >
                  <h3>
                    <Icon size={16} />
                    {label}
                  </h3>
                  <ul>
                    {items.map((plane) => (
                      <li key={plane.key}>
                        <button
                          type="button"
                          aria-label={atlasName(plane, c)}
                          onClick={() => onPlane(plane.key)}
                        >
                          <span>
                            {plane.label && plane.fabric_id
                              ? plane.label
                              : atlasName(plane, c)}
                            {plane.network_kind === "storage_shared" && (
                              <small>
                                {c("与带内共网", "Shared with in-band")}
                              </small>
                            )}
                          </span>
                          {plane.key !== "hardware:nvlink" && (
                            <strong>
                              {plane.connection_count.toLocaleString()}
                            </strong>
                          )}
                          <ArrowUpRight size={14} />
                        </button>
                      </li>
                    ))}
                  </ul>
                </section>
              ))}
            </div>
          )}
        </div>
      )}
    </section>
  );
}
