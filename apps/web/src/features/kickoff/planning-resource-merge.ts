import type { components } from "@keel/api-client/schema";
type Rack = components["schemas"]["KickoffInteractiveRackResource"];
type PlanningInput = components["schemas"]["KickoffInteractiveInput"];
type Mapped = components["schemas"]["KickoffPlanningMapped"];

// Both actions use stable CI identity. Exact unbound resource keys are only
// matched for explicit file imports; a similar name never binds an existing CI.
function mergeResources(
  current: Rack[],
  incoming: Rack[],
  importValues: boolean,
): Rack[] {
  const out = current.slice();
  const byCI = new Map(
    current.flatMap((r, i) =>
      r.rack_ci_id ? [[r.rack_ci_id, i] as const] : [],
    ),
  );
  const unbound = new Map(
    current.flatMap((r, i) =>
      !r.rack_ci_id ? [[r.resource_key, i] as const] : [],
    ),
  );
  const names = new Set(current.map((r) => r.resource_key));
  for (const item of incoming) {
    const index = item.rack_ci_id
      ? byCI.get(item.rack_ci_id)
      : importValues
        ? unbound.get(item.resource_key)
        : undefined;
    if (index === undefined) {
      let name = item.resource_key,
        suffix = 2;
      while (names.has(name)) name = `${item.resource_key} (${suffix++})`;
      names.add(name);
      const at = out.length;
      out.push({ ...item, resource_key: name });
      if (item.rack_ci_id) byCI.set(item.rack_ci_id, at);
      else {
        unbound.set(item.resource_key, at);
        unbound.set(name, at);
      }
      continue;
    }
    const old = out[index];
    if (importValues) {
      const patch = Object.fromEntries(
        Object.entries(item).filter(
          ([, v]) => v !== undefined && !(Array.isArray(v) && !v.length),
        ),
      );
      out[index] = {
        ...old,
        ...patch,
        resource_key: old.resource_key,
        ...(item.available_u.length
          ? { availability_basis: "site_declared" as const }
          : {}),
      };
    } else {
      // Reuse fills missing facts. It does not overwrite a site's confirmed model,
      // capacity, power or reservation with catalog-derived planning defaults.
      out[index] = {
        ...item,
        ...old,
        source_read_at: item.source_read_at,
        source_ci_revision: item.source_ci_revision,
        model_revision_id: old.model_revision_id || item.model_revision_id,
        room: old.room || item.room,
        row: old.row || item.row,
        site: old.site || item.site,
        row_order: old.row_order ?? item.row_order,
        available_u: old.available_u.length
          ? old.available_u
          : item.available_u,
        occupied_u: old.occupied_u?.length ? old.occupied_u : item.occupied_u,
        availability_basis: old.available_u.length
          ? old.availability_basis || "site_declared"
          : item.availability_basis,
      };
    }
  }
  return out;
}
export const mergeReusedRacks = (current: Rack[], incoming: Rack[]) =>
  mergeResources(current, incoming, false);
export const mergeImportedRacks = (current: Rack[], incoming: Rack[]) =>
  mergeResources(current, incoming, true);

export function mergeDrawingRoom(
  input: PlanningInput,
  data: Mapped,
  conflictMessage: string,
): PlanningInput {
  const layout = data.room_layouts?.[0];
  if (!layout?.drawing) return input;
  const layouts = input.room_layouts || [];
  const previous = layouts.find((v) => v.layout_id === layout.layout_id);
  const previousKeys = new Set(
    previous?.drawing?.placements.map((p) => p.resource_key),
  );
  const sameRoom = (r: { room?: string; site?: string }) =>
    r.room === layout.room && (r.site || "") === (layout.site || "");
  if (
    layouts.some((v) => v.layout_id !== layout.layout_id && sameRoom(v)) ||
    input.resources.some(
      (r) => !previousKeys.has(r.resource_key) && sameRoom(r),
    )
  ) {
    throw new Error(conflictMessage);
  }
  const other = input.resources.filter(
    (r) => !previousKeys.has(r.resource_key),
  );
  const otherKeys = new Set(other.map((r) => r.resource_key));
  if (data.resources.some((r) => otherKeys.has(r.resource_key))) {
    throw new Error(conflictMessage);
  }
  const old = new Map(
    input.resources
      .filter((r) => previousKeys.has(r.resource_key))
      .map((r) => [r.resource_key, r]),
  );
  const drawing = data.resources.map((rack) => {
    const previousRack = old.get(rack.resource_key);
    if (!previousRack) return rack;
    return {
      ...rack,
      ...previousRack,
      room: rack.room,
      site: rack.site,
      row: rack.row,
      row_order: rack.row_order,
      model_revision_id:
        previousRack.model_revision_id || rack.model_revision_id,
      available_power_w:
        previousRack.available_power_w ?? rack.available_power_w,
      available_u:
        previousRack.model_revision_id || previousRack.available_u.length
          ? previousRack.available_u
          : rack.available_u,
    };
  });
  return {
    ...input,
    resources: [...other, ...drawing],
    room_layouts: [
      ...layouts.filter((v) => v.layout_id !== layout.layout_id),
      { ...previous, ...layout },
    ],
    resource_source_ids: [
      ...new Set([
        ...(input.resource_source_ids || []),
        data.source_document_id,
      ]),
    ],
  };
}
