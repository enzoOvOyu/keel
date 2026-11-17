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
  const part = pathname.replace(/\/$/, "").split("/")[2];
  if (fabricSections.some((section) => section === part))
    return part as FabricSection;
  const legacy = params.get("tab");
  return fabricSections.find((section) => section === legacy) ?? "devices";
}
export function fabricDestination(
  section: FabricSection,
  params: URLSearchParams,
) {
  const query = new URLSearchParams(params);
  query.delete("tab");
  return `/fabric/${section}${query.size ? `?${query}` : ""}`;
}
