import type { S } from "./query";

export type LocationCluster = Readonly<{
  id: string;
  label: string;
  ciId: string | null;
  ancestors: readonly S["TopologyGroup"][];
  racks: readonly S["TopologyGroup"][];
  unplaced: boolean;
  upperUnknown: boolean;
}>;
const compare = (a: S["TopologyGroup"], b: S["TopologyGroup"]) =>
  a.label.localeCompare(b.label, undefined, { numeric: true }) ||
  a.group_id.localeCompare(b.group_id);

// Presentation containers retain canonical parents. An unknown-parent lane is not a Pod CI.
export function locationClusters(
  groups: readonly S["TopologyGroup"][],
  contextGroups: readonly S["TopologyGroup"][] = [],
): LocationCluster[] {
  const primary = [...new Map(groups.map((g) => [g.group_id, g])).values()];
  const byId = new Map(
    [...contextGroups, ...primary].map((g) => [g.group_id, g]),
  );
  const ancestors = (g: S["TopologyGroup"]) => {
    const chain: S["TopologyGroup"][] = [];
    const visited = new Set([g.group_id]);
    let parent = g.parent_group_id ? byId.get(g.parent_group_id) : undefined;
    while (parent && !visited.has(parent.group_id)) {
      chain.unshift(parent);
      visited.add(parent.group_id);
      parent = parent.parent_group_id
        ? byId.get(parent.parent_group_id)
        : undefined;
    }
    return chain;
  };
  const result = new Map<string, LocationCluster>();
  const pods = primary.filter((g) => g.location_level === "pod").sort(compare);
  for (const pod of pods)
    result.set(pod.group_id, {
      id: pod.group_id,
      label: pod.label,
      ciId: pod.ci_id,
      ancestors: ancestors(pod),
      racks: [],
      unplaced: false,
      upperUnknown: false,
    });
  for (const rack of primary.filter((g) => g.kind === "rack").sort(compare)) {
    const chain = ancestors(rack);
    const pod = [...chain].reverse().find((g) => g.location_level === "pod");
    const knownParent = pod ?? chain.at(-1);
    const id =
      pod?.group_id ??
      (knownParent
        ? "location:" + knownParent.group_id
        : "location:upper-unknown");
    if (!result.has(id))
      result.set(id, {
        id,
        label: knownParent?.label ?? "",
        ciId: knownParent?.ci_id ?? null,
        ancestors: knownParent ? ancestors(knownParent) : [],
        racks: [],
        unplaced: false,
        upperUnknown: !knownParent,
      });
    const cluster = result.get(id)!;
    result.set(id, { ...cluster, racks: [...cluster.racks, rack] });
  }
  const unknown = [...byId.values()].find((g) => g.kind === "unplaced");
  if (unknown && unknown.asset_count)
    result.set("location:unplaced", {
      id: "location:unplaced",
      label: unknown.label,
      ciId: null,
      ancestors: [],
      racks: [],
      unplaced: true,
      upperUnknown: true,
    });
  return [...result.values()];
}

// Bounds and ordering describe the drawing, never room coordinates or CMDB placement.
export function locationLayout(
  clusters: readonly LocationCluster[],
  focused: boolean,
) {
  let y = 24;
  return clusters.map((cluster) => {
    const height = cluster.unplaced
      ? 184
      : 156 +
        Math.max(1, Math.min(cluster.racks.length, 12)) * 36 +
        (focused ? 100 : 0);
    const frame = { id: cluster.id, x: 24, y, width: 1020, height };
    y += height + 40;
    return frame;
  });
}

export type LocationBox = {
  id: string;
  parentId?: string;
  x: number;
  y: number;
  width: number;
  height: number;
  cluster?: LocationCluster;
  ancestor?: S["TopologyGroup"];
};
export function compoundLocationLayout(
  clusters: readonly LocationCluster[],
  focused: boolean,
): LocationBox[] {
  type Branch = {
    id: string;
    cluster?: LocationCluster;
    ancestor?: S["TopologyGroup"];
    children: Branch[];
    width: number;
    height: number;
  };
  const roots: Branch[] = [],
    ancestors = new Map<string, Branch>();
  const sizes = new Map(
    locationLayout(clusters, focused).map((f) => [f.id, f]),
  );
  for (const cluster of clusters) {
    let children = roots;
    for (const ancestor of cluster.ancestors) {
      const id = "location-frame:" + ancestor.group_id;
      let branch = ancestors.get(id);
      if (!branch) {
        branch = { id, ancestor, children: [], width: 0, height: 0 };
        ancestors.set(id, branch);
        children.push(branch);
      }
      children = branch.children;
    }
    const size = sizes.get(cluster.id)!;
    children.push({
      id: cluster.id,
      cluster,
      children: [],
      width: size.width,
      height: size.height,
    });
  }
  function measure(branch: Branch) {
    if (branch.cluster) return;
    branch.children.forEach(measure);
    branch.width =
      Math.max(...branch.children.map((child) => child.width), 0) + 32;
    branch.height = branch.children.reduce(
      (sum, child) => sum + child.height + 24,
      42,
    );
  }
  roots.forEach(measure);
  const result: LocationBox[] = [];
  function place(siblings: Branch[], parentId?: string) {
    let y = parentId ? 42 : 24;
    for (const branch of siblings) {
      result.push({
        id: branch.id,
        parentId,
        x: parentId ? 16 : 24,
        y,
        width: branch.width,
        height: branch.height,
        cluster: branch.cluster,
        ancestor: branch.ancestor,
      });
      place(branch.children, branch.id);
      y += branch.height + 24;
    }
  }
  place(roots);
  return result;
}
