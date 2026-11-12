export function safeTopologyReturnTo(
  value: string | null,
  project: string,
): string | null {
  if (
    !value ||
    !value.startsWith(`/projects/${project}/`) ||
    value.includes("\\") ||
    /[\r\n]/.test(value)
  )
    return null;
  const url = new URL(value, "https://keel.invalid");
  return url.origin === "https://keel.invalid" &&
    url.pathname.startsWith(`/projects/${project}/`)
    ? url.pathname + url.search + url.hash
    : null;
}
export function topologySelection(params: URLSearchParams) {
  const id = params.get("selected");
  const kind = params.get("selected_kind") ?? "asset";
  return {
    id,
    kind,
    asset_id: kind === "asset" ? id : null,
    port_id: params.get("port"),
    cable_id: params.get("cable"),
    rack_id: params.get("rack"),
  } as const;
}
