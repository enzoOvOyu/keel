package fabric

import (
	"context"
	"encoding/json"
	"sort"

	"github.com/google/uuid"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
)

type targetInputs interface {
	FabricTargetInputSignatures(context.Context, iam.Principal, uuid.UUID, []uuid.UUID) (map[uuid.UUID]string, error)
}

func planTargetSignatures(plan f.FabricPlan) map[uuid.UUID]string {
	planes := map[uuid.UUID]f.FabricPlane{}
	groups := map[uuid.UUID]f.FabricGroup{}
	parts := map[uuid.UUID][]string{}
	for _, p := range plan.Planes {
		planes[p.PlaneId] = p
	}
	if plan.Groups != nil {
		for _, g := range *plan.Groups {
			groups[g.GroupId] = g
		}
	}
	for _, d := range plan.Devices {
		list := []string{string(jsonBytes([]any{"device", d.Role, d.Tier, d.PlaneId, d.GroupId}))}
		if p, ok := planes[d.PlaneId]; ok {
			list = append(list, string(jsonBytes([]any{"plane", p.PlaneId, p.Purpose, p.Technology})))
		}
		if d.GroupId != nil {
			if g, ok := groups[*d.GroupId]; ok {
				list = append(list, string(jsonBytes([]any{"group", g.GroupId, g.PlaneId, g.FailureDomain})))
			}
		}
		parts[d.AssetId] = append(parts[d.AssetId], list...)
	}
	if plan.PortIntents != nil {
		for _, p := range *plan.PortIntents {
			parts[p.AssetId] = append(parts[p.AssetId], string(jsonBytes([]any{"port", p.PortId, p.PlaneId, p.Purpose})))
		}
	}
	if plan.Implementation != nil {
		for _, assignment := range plan.Implementation.Assignments {
			for _, id := range assignment.AssetIds {
				parts[id] = append(parts[id], string(jsonBytes([]any{"implementation_profile", assignment.Domain, assignment.ProfileId, assignment.ProfileRevision})))
				if assignment.Configuration != nil || assignment.PortDefaults != nil || assignment.HostnameFromDeviceName != nil || assignment.InheritProfileParameters != nil || assignment.PortSelectionSource != nil {
					parts[id] = append(parts[id], string(jsonBytes([]any{"implementation_target", assignment.Domain, assignment.Configuration, assignment.PortDefaults, assignment.HostnameFromDeviceName, assignment.InheritProfileParameters, assignment.PortSelectionSource})))
				}
			}
			if assignment.DeviceTargets != nil {
				for _, target := range *assignment.DeviceTargets {
					parts[target.AssetId] = append(parts[target.AssetId], string(jsonBytes([]any{"device_target", assignment.Domain, target})))
				}
			}
		}
		if plan.Implementation.AddressTargets != nil {
			for _, target := range *plan.Implementation.AddressTargets {
				parts[target.AssetId] = append(parts[target.AssetId], string(jsonBytes([]any{"device_addressing", target.Addressing})))
			}
		}
	}
	if plan.ScopePlans != nil {
		for _, scope := range *plan.ScopePlans {
			if scope.Implementation.ScopedPortIds == nil {
				continue
			}
			for _, id := range scope.Implementation.TargetAssetIds {
				ports := (*scope.Implementation.ScopedPortIds)[id.String()]
				parts[id] = append(parts[id], string(jsonBytes([]any{"scope_ports", scope.ScopeKey, ports})))
			}
		}
	}
	out := map[uuid.UUID]string{}
	for id, list := range parts {
		sort.Strings(list)
		out[id] = string(jsonBytes(list))
	}
	return out
}

// Read-side notice only: keep original evidence, status, approval and command
// artifact unchanged. Unrelated plan edits do not flag every project device.
func (s *Service) configurationNotices(ctx context.Context, p iam.Principal, out *f.FabricChangeSet) {
	var oldRaw, currentRaw []byte
	var oldRevision, newRevision uuid.UUID
	e := s.IAM.Pool.QueryRow(ctx, `SELECT CASE WHEN current.revision=c.plan_revision THEN '{}'::jsonb ELSE coalesce((SELECT payload FROM fabric.plan_revision WHERE workspace_id=w.workspace_id AND revision=c.plan_revision),'{}'::jsonb)END,CASE WHEN current.revision=c.plan_revision THEN '{}'::jsonb ELSE coalesce(current.payload,'{}'::jsonb)END,i.cmdb_revision_id,w.cmdb_revision_id FROM fabric.configuration_changeset c JOIN fabric.workspace w ON w.workspace_id=c.workspace_id JOIN fabric.input_snapshot i ON i.workspace_id=c.workspace_id AND i.revision=c.workspace_revision LEFT JOIN LATERAL(SELECT revision,payload FROM fabric.plan_revision WHERE workspace_id=w.workspace_id ORDER BY revision DESC LIMIT 1)current ON true WHERE c.changeset_id=$1 AND c.tenant_id=$2 AND c.project_id=$3`, out.ChangesetId, p.TenantID, p.ProjectID).Scan(&oldRaw, &currentRaw, &oldRevision, &newRevision)
	if e != nil {
		return
	}
	var old, current f.FabricPlan
	if json.Unmarshal(oldRaw, &old) != nil || json.Unmarshal(currentRaw, &current) != nil {
		return
	}
	var before, after map[uuid.UUID]string
	if oldRevision != newRevision {
		if facts, ok := s.CMDB.(targetInputs); ok {
			ids := []uuid.UUID{}
			for _, v := range out.Targets {
				ids = append(ids, v.AssetId)
			}
			before, e = facts.FabricTargetInputSignatures(ctx, p, oldRevision, ids)
			if e != nil {
				return
			}
			after, e = facts.FabricTargetInputSignatures(ctx, p, newRevision, ids)
			if e != nil {
				return
			}
		}
	}
	oldPlan, currentPlan := planTargetSignatures(old), planTargetSignatures(current)
	for i := range out.Targets {
		t := &out.Targets[i]
		if oldPlan[t.AssetId] != currentPlan[t.AssetId] || (before != nil && before[t.AssetId] != after[t.AssetId]) {
			notice := "本设备方案或工程输入已变化；这里保留原版本结果，后续实施请核对差异。 / This target's plan or engineering input changed; original results are preserved. Review differences before further implementation."
			if t.Message != nil && *t.Message != "" {
				notice = *t.Message + " · " + notice
			}
			t.Message = &notice
		}
	}
}
