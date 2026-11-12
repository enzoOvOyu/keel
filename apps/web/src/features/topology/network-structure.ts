import type { S } from "./query";

// Roles are explicit projection values. Names and cable neighbours never classify devices.
export function networkColumns(groups: readonly S["TopologyGroup"][]) {
  const key = (g: S["TopologyGroup"]) =>
    g.kind === "host_group" ||
    g.role === "host" ||
    g.parent_group_id?.startsWith("hosts:")
      ? "host"
      : g.role || "unclassified";
  const rank = (role: string) => ({ spine: 0, leaf: 1, host: 2 })[role] ?? 3;
  const roles = [...new Set(groups.map(key))].sort(
    (a, b) => rank(a) - rank(b) || a.localeCompare(b),
  );
  return roles.map((role) => ({
    role,
    groups: groups.filter((g) => key(g) === role),
  }));
}
export function bundleWidth(count: number) {
  return Math.min(5, 1 + Math.log2(1 + count) / 2);
}
