package fabric

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/lifecycle/evidence"
)

type lifecycleEngineeringPlan struct {
	Plan          f.FabricPlan
	InputRevision uuid.UUID
}

func (s *Service) readLifecycleEngineeringPlan(ctx context.Context, p iam.Principal, b evidence.Source) (*lifecycleEngineeringPlan, error) {
	if err := s.lifecycleAccess(ctx, p); err != nil {
		return nil, err
	}

	const inputPlanJoin = ` JOIN fabric.plan_revision pr ON pr.workspace_id=i.workspace_id AND pr.workspace_revision=i.revision`
	args := []any{p.TenantID, p.ProjectID, p.DeploymentID}
	var query string
	switch b.Kind {
	case "fabric_delivery":
		query = ` FROM fabric.delivery d
		 JOIN fabric.input_snapshot i ON i.workspace_id=d.workspace_id AND i.revision=d.workspace_revision` + inputPlanJoin + `
		 WHERE d.tenant_id=$1 AND d.project_id=$2 AND d.deployment_id IS NOT DISTINCT FROM $3::uuid
		   AND d.delivery_id=$4 AND pr.revision=d.plan_revision`
		args = append(args, b.ID)
	case "fabric_changeset":
		query = ` FROM fabric.configuration_changeset c
		 JOIN fabric.input_snapshot i ON i.workspace_id=c.workspace_id AND i.revision=c.workspace_revision` + inputPlanJoin + `
		 WHERE c.tenant_id=$1 AND c.project_id=$2 AND c.deployment_id IS NOT DISTINCT FROM $3::uuid
		   AND c.changeset_id=$4 AND pr.revision=c.plan_revision`
		args = append(args, b.ID)
	default:
		release := b.ReleaseID
		if release == nil && b.Kind == "kickoff_release" {
			release = &b.ID
		}
		input := b.InputRevisionID
		if input == nil {
			input = b.RevisionID
		}
		if release == nil || input == nil || b.CapturedAt.IsZero() {
			return nil, nil
		}
		query = ` FROM fabric.workspace w
		 JOIN fabric.input_snapshot i ON i.workspace_id=w.workspace_id` + inputPlanJoin + `
		 WHERE w.tenant_id=$1 AND w.project_id=$2 AND w.deployment_id IS NOT DISTINCT FROM $3::uuid
		   AND i.kickoff_release_id=$4 AND i.cmdb_revision_id=$5 AND pr.created_at<=$6
		 ORDER BY pr.revision DESC LIMIT 1`
		args = append(args, release, input, b.CapturedAt)
	}

	var out lifecycleEngineeringPlan
	var raw []byte
	err := s.IAM.Pool.QueryRow(ctx, `SELECT pr.payload,i.cmdb_revision_id`+query, args...).Scan(&raw, &out.InputRevision)
	switch err {
	case pgx.ErrNoRows:
		return nil, nil
	case nil:
		if err := json.Unmarshal(raw, &out.Plan); err != nil {
			return nil, err
		}
		return &out, nil
	default:
		return nil, err
	}
}

// ReadLifecycleNetworkGroups projects only persisted Fabric groups and stable CI members.
func (s *Service) ReadLifecycleNetworkGroups(ctx context.Context, p iam.Principal, b evidence.Source) ([]evidence.DeliveryNetworkGroup, error) {
	frozen, err := s.readLifecycleEngineeringPlan(ctx, p, b)
	if err != nil || frozen == nil {
		return nil, err
	}

	var implementations []*f.FabricImplementationPlan
	if frozen.Plan.Implementation != nil {
		implementations = append(implementations, frozen.Plan.Implementation)
	}
	if frozen.Plan.ScopePlans != nil {
		for _, plan := range *frozen.Plan.ScopePlans {
			implementations = append(implementations, &plan.Implementation)
		}
	}
	planes := make(map[uuid.UUID]string, len(frozen.Plan.Planes))
	for _, plane := range frozen.Plan.Planes {
		planes[plane.PlaneId] = plane.Name
	}
	groups := make(map[uuid.UUID]*evidence.DeliveryNetworkGroup)
	add := func(id uuid.UUID, label string, members []uuid.UUID) {
		if id == uuid.Nil {
			return
		}
		group := groups[id]
		if group == nil {
			group = &evidence.DeliveryNetworkGroup{ID: id, Label: label}
			groups[id] = group
		}
		group.AssetIDs = append(group.AssetIDs, members...)
	}
	for _, implementation := range implementations {
		review := implementation.ImplementationReview
		if review == nil || review.NetworkGroups == nil {
			continue
		}
		for _, group := range *review.NetworkGroups {
			if group.PlaneId != nil {
				label := planes[*group.PlaneId]
				if label == "" && group.PlaneName != nil {
					label = *group.PlaneName
				}
				if label == "" {
					label = string(group.Purpose)
				}
				add(*group.PlaneId, label, group.AssetIds)
			} else if group.Purpose != f.FabricReviewNetworkGroupPurposeUnknown && group.Purpose != "" {
				id, err := uuid.Parse(group.GroupKey)
				if err == nil {
					label := string(group.Purpose)
					if group.PlaneName != nil && *group.PlaneName != "" {
						label = *group.PlaneName
					}
					if group.Role != nil && *group.Role != "" {
						label += " · " + *group.Role
					}
					add(id, label, group.AssetIds)
				}
			}
		}
	}
	for _, device := range frozen.Plan.Devices {
		if label, known := planes[device.PlaneId]; known {
			add(device.PlaneId, label, []uuid.UUID{device.AssetId})
		}
	}
	if frozen.Plan.PortIntents != nil {
		for _, port := range *frozen.Plan.PortIntents {
			if label, known := planes[port.PlaneId]; known {
				add(port.PlaneId, label, []uuid.UUID{port.AssetId})
			}
		}
	}

	out := make([]evidence.DeliveryNetworkGroup, 0, len(groups))
	for _, group := range groups {
		sortPlanningAssetIDs(group.AssetIDs)
		group.AssetIDs = slices.Compact(group.AssetIDs)
		if len(group.AssetIDs) > 0 {
			out = append(out, *group)
		}
	}
	slices.SortFunc(out, func(a, b evidence.DeliveryNetworkGroup) int {
		return slices.Compare(a.ID[:], b.ID[:])
	})
	return out, nil
}

// ReadLifecycleQualificationPlanes exposes revision-bound membership and explicit
// port ownership. Link state and actual endpoint CIs are resolved by CMDB.
func (s *Service) ReadLifecycleQualificationPlanes(ctx context.Context, p iam.Principal, b evidence.Source) ([]evidence.DeliveryNetworkPlane, error) {
	if b.Kind != "fabric_delivery" {
		return nil, nil
	}
	frozen, err := s.readLifecycleEngineeringPlan(ctx, p, b)
	if err != nil || frozen == nil {
		return nil, err
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT DISTINCT r.asset_id
 FROM fabric.device_progress_record r JOIN fabric.delivery d ON d.delivery_id=r.delivery_id
 WHERE d.tenant_id=$1 AND d.project_id=$2 AND d.deployment_id IS NOT DISTINCT FROM $3
 AND d.delivery_id=$4 AND r.tenant_id=d.tenant_id AND r.project_id=d.project_id
 AND r.deployment_id IS NOT DISTINCT FROM d.deployment_id AND r.state='network_complete' AND r.asset_id=ANY(d.asset_ids)`,
		p.TenantID, p.ProjectID, p.DeploymentID, b.ID)
	if err != nil {
		return nil, err
	}
	completed, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil || len(completed) == 0 {
		return nil, err
	}
	delivered := make(map[uuid.UUID]bool, len(completed))
	for _, id := range completed {
		delivered[id] = true
	}
	byID := make(map[uuid.UUID]*evidence.DeliveryNetworkPlane, len(frozen.Plan.Planes))
	ports := map[uuid.UUID]uuid.UUID{}
	rocePorts := map[uuid.UUID]bool{}
	if impl := frozen.Plan.Implementation; impl != nil && impl.ImplementationReview != nil && impl.ImplementationReview.RocePortIds != nil {
		for _, ids := range *impl.ImplementationReview.RocePortIds {
			for _, id := range ids {
				rocePorts[id] = true
			}
		}
	}
	for _, plane := range frozen.Plan.Planes {
		item := &evidence.DeliveryNetworkPlane{ID: plane.PlaneId, Label: plane.Name, PortToPlane: ports}
		switch plane.Purpose {
		case f.FabricPlanePurposeCompute, f.FabricPlanePurposeClusterInterconnect, f.FabricPlanePurposeStorage:
			switch plane.Technology {
			case f.FabricPlaneTechnologyInfiniband:
				item.Transport = "ib"

			}
		}
		byID[plane.PlaneId] = item
	}
	for _, device := range frozen.Plan.Devices {
		if item := byID[device.PlaneId]; item != nil && delivered[device.AssetId] {
			item.Switches = append(item.Switches, device.AssetId)
		}
	}
	if frozen.Plan.PortIntents != nil {
		for _, port := range *frozen.Plan.PortIntents {
			// 管理、交换机上联或未分类的端口不能成为 RDMA 主机测点。
			plane := uuid.Nil
			if port.Purpose == f.FabricPortIntentPurposeServerDownlink || port.Purpose == f.FabricPortIntentPurposeStorage {
				if item := byID[port.PlaneId]; item != nil {
					if item.Transport == "ib" || rocePorts[port.PortId] {
						plane = port.PlaneId
						if item.Transport != "ib" {
							item.Transport = "roce"
						}
					}
				}
			}
			if previous, exists := ports[port.PortId]; exists && previous != plane {
				plane = uuid.Nil
			}
			ports[port.PortId] = plane
			if item := byID[plane]; item != nil && delivered[port.AssetId] {
				item.Switches = append(item.Switches, port.AssetId)
			}
		}
	}
	out := make([]evidence.DeliveryNetworkPlane, 0, len(byID))
	for _, item := range byID {
		sortPlanningAssetIDs(item.Switches)
		item.Switches = slices.Compact(item.Switches)
		out = append(out, *item)
	}
	slices.SortFunc(out, func(a, b evidence.DeliveryNetworkPlane) int {
		return strings.Compare(a.ID.String(), b.ID.String())
	})
	return out, nil
}

type lifecycleAddressBindingReader interface {
	ReadLifecyclePlanningAddressBindings(context.Context, iam.Principal, uuid.UUID, []uuid.UUID) ([]evidence.DeliveryNetworkInterface, error)
}

// ReadLifecyclePlanningIPAM returns comparable address intent from a frozen
// Fabric plan. An IPAM revision requires a published assignment set from CMDB.
func (s *Service) ReadLifecyclePlanningIPAM(ctx context.Context, p iam.Principal, b evidence.Source, targetIDs []uuid.UUID) (evidence.Snapshot, error) {
	out := evidence.Snapshot{Source: b, Coverage: map[string]evidence.Coverage{
		"ipam": {State: "source_unavailable", Reason: "No published IPAM assignment set is available at the selected revision."},
	}}
	if b.IPAMRevisionID != nil || len(targetIDs) == 0 {
		return out, nil
	}
	frozen, err := s.readLifecycleEngineeringPlan(ctx, p, b)
	if err != nil || frozen == nil || frozen.Plan.Implementation == nil || frozen.Plan.Implementation.AddressTargets == nil {
		return out, err
	}
	reader, ok := s.CMDB.(lifecycleAddressBindingReader)
	if !ok {
		return out, nil
	}
	bindings, err := reader.ReadLifecyclePlanningAddressBindings(ctx, p, frozen.InputRevision, targetIDs)
	if err != nil {
		return out, err
	}
	type lookupKey struct {
		asset uuid.UUID
		name  string
	}
	byName := make(map[lookupKey]evidence.DeliveryNetworkInterface, len(bindings))
	for _, binding := range bindings {
		key := lookupKey{asset: binding.AssetID, name: binding.Name}
		if prev, exists := byName[key]; exists && prev.ID != binding.ID {
			binding.ID = uuid.Nil // 同名的不同物理接口只在能确定稳定身份时参与比较。
		}
		byName[key] = binding
	}
	selected := make(map[uuid.UUID]bool, len(targetIDs))
	for _, id := range targetIDs {
		selected[id] = true
	}
	for _, target := range *frozen.Plan.Implementation.AddressTargets {
		if !selected[target.AssetId] {
			continue
		}
		for _, address := range target.Addressing {
			binding := byName[lookupKey{asset: target.AssetId, name: address.InterfaceName}]
			if binding.ID == uuid.Nil {
				continue
			}
			ref := evidence.Reference{
				System: "fabric", Kind: "fabric_address_goal", ID: b.ID,
				SourceRevision: fmt.Sprint(frozen.Plan.Revision),
				EvidenceRef:    fmt.Sprintf("keel://fabric/plan/%d/devices/%s", frozen.Plan.Revision, target.AssetId),
			}
			v4, v6 := splitLifecycleAddressFamilies(address.Addresses)
			for _, family := range []struct {
				name      string
				addresses []string
			}{{"ipv4", v4}, {"ipv6", v6}} {
				if len(family.addresses) == 0 {
					continue
				}
				interfaceID := binding.ID
				out.Records = append(out.Records, evidence.Record{
					Rule: "ipam.assignment", Domain: "ipam", State: "present",
					Key:     binding.ID.String() + ":" + family.name,
					Subject: evidence.Subject{AssetID: binding.AssetID, InterfaceID: &interfaceID, Label: binding.Label},
					Value:   evidence.Value{Items: family.addresses}, Evidence: []evidence.Reference{ref},
				})
			}
		}
	}
	if len(out.Records) > 0 {
		out.Coverage["ipam"] = evidence.Coverage{State: "present", Reason: "Confirmed Fabric address intent is available for the registered interfaces. Formal IPAM allocations are unavailable."}
	}
	return out, nil
}

func splitLifecycleAddressFamilies(addresses []string) (v4, v6 []string) {
	for _, value := range addresses {
		address, err := netip.ParsePrefix(value)
		if err != nil {
			continue
		}
		if address.Addr().Is4() {
			v4 = append(v4, address.String())
		} else {
			v6 = append(v6, address.String())
		}
	}
	slices.Sort(v4)
	slices.Sort(v6)
	return slices.Compact(v4), slices.Compact(v6)
}
