import type { Source } from "./query";
// Per-view filters cannot replace the route-authorized scope or pinned source.
export function scopedTopologyQuery<T extends object>(scope: Source, query: T) {
  return {
    ...scope,
    ...query,
    project_id: scope.project_id,
    deployment_id: scope.deployment_id,
    scope_type: scope.scope_type,
    cmdb_revision_id: scope.cmdb_revision_id,
    stage: scope.stage,
    release_id: scope.release_id,
    fabric_delivery_id: scope.fabric_delivery_id,
    provision_delivery_id: scope.provision_delivery_id,
  };
}
