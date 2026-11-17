export const fabricSections = [
  "devices",
  "ztp",
  "plan",
  "configuration",
  "architecture",
  "tasks",
] as const;
export type FabricSection = (typeof fabricSections)[number];
export function fabricSection(
  pathname: string,
  params: URLSearchParams,
): FabricSection {
  const parts = pathname.replace(/\/$/, "").split("/");
  if (parts[2] === "workbench")
    return parts[3] === "plan" ? "plan" : "configuration";
  if (fabricSections.some((section) => section === parts[2]))
    return parts[2] as FabricSection;
  return (
    fabricSections.find((section) => section === params.get("tab")) ?? "devices"
  );
}
export function fabricDestination(
  section: FabricSection,
  params: URLSearchParams,
) {
  const query = new URLSearchParams(params);
  query.delete("tab");
  let path = `/fabric/${section}`;
  if (section === "plan") path = "/fabric/workbench/plan";
  if (section === "configuration")
    path =
      query.get("configuration_view") === "results" ||
      query.get("config_tab") === "execution"
        ? "/fabric/workbench/results"
        : "/fabric/workbench/commands";
  return `${path}${query.size ? `?${query}` : ""}`;
}
export function fabricCanonicalLocation(
  pathname: string,
  params: URLSearchParams,
) {
  if (pathname.startsWith("/fabric/devices/"))
    return pathname + (params.size ? `?${params}` : "");
  if (pathname === "/fabric/devices" && params.get("device")) {
    const query = new URLSearchParams(params);
    const id = query.get("device")!;
    query.delete("device");
    return `/fabric/devices/${encodeURIComponent(id)}${query.size ? `?${query}` : ""}`;
  }
  if (pathname === "/fabric/workbench")
    return fabricDestination("plan", params);
  if (
    [
      "/fabric/workbench/plan",
      "/fabric/workbench/commands",
      "/fabric/workbench/results",
    ].includes(pathname)
  )
    return pathname + (params.size ? `?${params}` : "");
  if (pathname.startsWith("/fabric/workbench/"))
    return fabricDestination("plan", params);
  return fabricDestination(fabricSection(pathname, params), params);
}
export function fabricDeviceDestination(
  id: string,
  params: URLSearchParams,
  returnTo?: string,
) {
  const query = new URLSearchParams(params);
  query.delete("device");
  query.delete("connection");
  query.delete("inspect");
  query.delete("device_view");
  if (returnTo) query.set("return_to", returnTo);
  return `/fabric/devices/${encodeURIComponent(id)}${query.size ? `?${query}` : ""}`;
}
