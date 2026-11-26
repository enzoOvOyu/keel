import type { components } from "@keel/api-client/schema";
type Rack = components["schemas"]["KickoffInteractiveRackResource"];
type PlanningInput = components["schemas"]["KickoffInteractiveInput"];
type Mapped = components["schemas"]["KickoffPlanningMapped"];
type DrawingPlacement = components["schemas"]["KickoffDrawingPlacement"];
import type { RackPower } from "./RoomPowerSettings";

function mergeByKey<T>(
  current: T[] = [],
  incoming: T[] = [],
  key: (value: T) => string,
) {
  const items = new Map(current.map((value) => [key(value), value]));
  for (const value of incoming)
    items.set(key(value), { ...items.get(key(value)), ...value });
  return [...items.values()];
}

// Both actions use stable CI identity. Explicit file imports also accept a
// matching project resource key when the two rows name no conflicting CI.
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
  const byKey = new Map(current.map((r, i) => [r.resource_key, i] as const));
  const names = new Set(current.map((r) => r.resource_key));
  for (const item of incoming) {
    const keyIndex = byKey.get(item.resource_key);
    const existingCI =
      keyIndex === undefined ? undefined : out[keyIndex].rack_ci_id;
    const keyMatches =
      !item.rack_ci_id || !existingCI || item.rack_ci_id === existingCI;
    const index =
      (item.rack_ci_id ? byCI.get(item.rack_ci_id) : undefined) ??
      (importValues && keyMatches ? keyIndex : undefined);
    if (index === undefined) {
      let name = item.resource_key,
        suffix = 2;
      while (names.has(name)) name = `${item.resource_key} (${suffix++})`;
      names.add(name);
      const at = out.length;
      out.push({ ...item, resource_key: name });
      if (item.rack_ci_id) byCI.set(item.rack_ci_id, at);
      byKey.set(name, at);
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
        feeds:
          old.feeds || item.feeds
            ? mergeByKey(old.feeds, item.feeds, (v) => v.feed_key)
            : undefined,
        pdus:
          old.pdus || item.pdus
            ? mergeByKey(old.pdus, item.pdus, (v) => v.resource_key)
            : undefined,
        ...(item.available_u.length
          ? { availability_basis: "site_declared" as const }
          : {}),
      };
      if (item.rack_ci_id) {
        byCI.set(item.rack_ci_id, index);
      }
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

type RoomDraft = Pick<
  PlanningInput,
  "resources" | "room_layouts" | "resource_source_ids" | "path_segments"
> &
  Pick<NonNullable<PlanningInput["site_constraints"]>, "facility_groups">;

export function roomDraft(input: PlanningInput): RoomDraft {
  return {
    resources: input.resources,
    room_layouts: input.room_layouts,
    resource_source_ids: input.resource_source_ids,
    path_segments: input.path_segments,
    facility_groups: input.site_constraints?.facility_groups,
  };
}

export function applyRoomDraft(
  input: PlanningInput,
  draft?: RoomDraft,
): PlanningInput {
  const { facility_groups, ...room } = draft ?? {
    resources: [],
    room_layouts: undefined,
    resource_source_ids: undefined,
    path_segments: undefined,
    facility_groups: undefined,
  };
  return {
    ...input,
    ...room,
    site_constraints: { ...input.site_constraints, facility_groups },
  };
}

function placementKey(p: DrawingPlacement) {
  const { x, y, width, height } = p.source_box;
  return `${x},${y},${width},${height}`;
}

export function mergeDrawingRoom(
  input: PlanningInput,
  data: Mapped,
  conflictMessage: string,
  power?: ReadonlyMap<string, RackPower>,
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
  const slots = new Map<string, string>();
  for (const p of previous?.drawing?.placements || []) {
    slots.set(placementKey(p), p.resource_key);
    if (p.source_rack_key) slots.set(p.source_rack_key, p.resource_key);
  }
  const resourceKeys = new Map(
    layout.drawing.placements.map((p) => [
      p.resource_key,
      slots.get(p.source_rack_key || "") ??
        slots.get(placementKey(p)) ??
        p.resource_key,
    ]),
  );
  for (const key of resourceKeys.values()) {
    if (otherKeys.has(key)) throw new Error(conflictMessage);
    otherKeys.add(key);
  }
  const old = new Map(
    input.resources
      .filter((r) => previousKeys.has(r.resource_key))
      .map((r) => [r.resource_key, r]),
  );
  const drawing = data.resources.map((rack) => {
    const resource_key =
      resourceKeys.get(rack.resource_key) || rack.resource_key;
    const previousRack = old.get(resource_key);
    const merged = previousRack
      ? {
          ...rack,
          ...previousRack,
          resource_key,
          display_name: rack.display_name || rack.resource_key,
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
        }
      : { ...rack, resource_key };
    return { ...merged, ...power?.get(rack.resource_key) };
  });
  return {
    ...input,
    resources: [...other, ...drawing],
    room_layouts: [
      ...layouts.filter((v) => v.layout_id !== layout.layout_id),
      {
        ...previous,
        ...layout,
        drawing: {
          ...layout.drawing,
          placements: layout.drawing.placements.map((p) => ({
            ...p,
            resource_key: resourceKeys.get(p.resource_key) || p.resource_key,
          })),
        },
      },
    ],
    resource_source_ids: [
      ...new Set([
        ...(input.resource_source_ids || []),
        data.source_document_id,
      ]),
    ],
  };
}
