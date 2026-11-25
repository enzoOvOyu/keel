package lifecycle

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"

	"keel/services/api/internal/iam"
	"keel/services/api/internal/lifecycle/evidence"
	h "keel/services/api/internal/platform/httpapi"
)

var facilityDefinitions = []deliveryDefinition{
	{"rack_assembly", "Rack assembly against the fixed equipment model", "placement", "topology", "planning", false},
	{"facility_power", "Power capacity and feed evidence", "placement", "topology", "facility", false},
	{"facility_cooling", "Cooling and leak-detection evidence", "placement", "topology", "facility", false},
}

func engineeringDefinitions(workspace *h.LifecycleEngineeringWorkspace) []deliveryDefinition {
	if workspace == nil {
		return deliveryDefinitions
	}
	switch *workspace {
	case "facilities":
		return append([]deliveryDefinition{deliveryDefinitions[1]}, facilityDefinitions...)
	case "network":
		return deliveryDefinitions[2:6]
	case "baseline":
		return append([]deliveryDefinition{deliveryDefinitions[0]}, deliveryDefinitions[6:11]...)
	}
	return nil
}

func workspacePhaseAvailable(workspace h.LifecycleEngineeringWorkspace, phase h.LifecycleDeliveryPhase, b h.LifecycleDeliveryBaselines) bool {
	if b.Planning == nil {
		return false
	}
	switch phase {
	case "planning":
		return true
	case "network_implementation":
		return workspace != "baseline" && b.Fabric != nil
	case "installed":
		return b.Provision != nil || workspace != "baseline" && b.Fabric != nil
	}
	return false
}

func runHasCurrentSources(run h.LifecycleRun, phase h.LifecycleDeliveryPhase, baselines h.LifecycleDeliveryBaselines, hash string) bool {
	if run.DeliveryBaselines == nil || run.DeliveryMembersHash == nil || *run.DeliveryMembersHash != hash {
		return false
	}
	prior := filterDeliverySources(phase, *run.DeliveryBaselines)
	current := filterDeliverySources(phase, baselines)
	// 网络页只依赖网络版本，装机回执增加不会让网络判定失效。
	if run.DeliveryWorkspace != nil && *run.DeliveryWorkspace == "network" {
		prior.Provision, prior.ProvisionHistory = nil, nil
		current.Provision, current.ProvisionHistory = nil, nil
	}
	return sameDeliveryBaselines(&prior, &current)
}

func (s *Service) latestEngineeringChecks(ctx context.Context, db queryReader, p *iam.Principal, scope h.LifecycleDeliveryScope,
	phase h.LifecycleDeliveryPhase, workspace h.LifecycleEngineeringWorkspace) ([]h.LifecycleRun, error) {
	columns := strings.Replace(runColumns, "r.document-'delivery_rows'", "r.document", 1)
	rows, err := db.Query(ctx, "SELECT DISTINCT ON (coalesce(r.document->>'delivery_check_key',''),r.state IN ('complete','partial')) "+columns+runTables+" WHERE "+scopeSQL+deliveryScope+
		" AND r.document->>'delivery_phase'=$4 AND r.document#>>'{delivery_scope,type}'=$5"+
		" AND coalesce(r.document#>>'{delivery_scope,id}','')=$6 AND r.document->>'delivery_workspace'=$7"+
		" ORDER BY coalesce(r.document->>'delivery_check_key',''),r.state IN ('complete','partial'),r.run_id DESC",
		p.TenantID, p.ProjectID, p.DeploymentID, phase, scope.Type, scopeIDString(scope), workspace)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []h.LifecycleRun
	for rows.Next() {
		run, err := scanRun(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, run)
	}
	if rows.Err() != nil {
		return nil, rows.Err()
	}
	rows.Close()
	visible := result[:0]
	for _, run := range result {
		if err := s.visibleDeliveryRun(ctx, p, run); err != nil {
			if errors.Is(err, iam.Denied) || errors.Is(err, iam.Missing) {
				continue
			}
			return nil, err
		}
		visible = append(visible, run)
	}
	return visible, nil
}

func latestCheckRuns(runs []h.LifecycleRun) map[string]h.LifecycleRun {
	byCheck := make(map[string]h.LifecycleRun)
	for _, run := range runs {
		if run.State != "complete" && run.State != "partial" || run.DeliveryChecks == nil {
			continue
		}
		for _, check := range *run.DeliveryChecks {
			before, exists := byCheck[check.Key]
			if !exists || run.Id.String() > before.Id.String() {
				byCheck[check.Key] = run
			}
		}
	}
	return byCheck
}

func overlayEngineeringRows(runs map[string]h.LifecycleRun) *[]h.LifecycleDeliveryRow {
	rows := map[string]h.LifecycleDeliveryRow{}
	// 单项复查覆盖同一范围的当前检查格，同时保留原整组结果。
	for key, run := range runs {
		if run.DeliveryRows == nil {
			continue
		}
		for _, source := range *run.DeliveryRows {
			rowKey := deliveryScopeKey(source.Scope)
			row := rows[rowKey]
			row.Scope = source.Scope
			for _, cell := range source.Cells {
				for _, check := range cell.Checks {
					if check.Key != key {
						continue
					}
					at := slices.IndexFunc(row.Cells, func(c h.LifecycleDeliveryCell) bool { return c.Family == cell.Family })
					if at < 0 {
						row.Cells = append(row.Cells, h.LifecycleDeliveryCell{Family: cell.Family, Checks: []h.LifecycleDeliveryCheck{check}})
					} else {
						row.Cells[at].Checks = append(row.Cells[at].Checks, check)
					}
				}
			}
			rows[rowKey] = row
		}
	}
	if len(rows) == 0 {
		return nil
	}
	out := make([]h.LifecycleDeliveryRow, 0, len(rows))
	for _, row := range rows {
		for i := range row.Cells {
			slices.SortFunc(row.Cells[i].Checks, func(a, b h.LifecycleDeliveryCheck) int {
				ai := slices.IndexFunc(engineeringDefinitions(nil), func(d deliveryDefinition) bool { return d.key == a.Key })
				bi := slices.IndexFunc(engineeringDefinitions(nil), func(d deliveryDefinition) bool { return d.key == b.Key })
				if ai < 0 || bi < 0 {
					return compareIDString(a.Key, b.Key)
				}
				return ai - bi
			})
		}
		out = append(out, row)
	}
	return &out
}

func compareIDString(a, b string) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

func runIDsFromQualification(qualification *h.LifecycleQualification) []uuid.UUID {
	if qualification == nil {
		return nil
	}
	var result []uuid.UUID
	for _, d := range qualification.Decisions {
		if d.RunId != nil && !slices.Contains(result, *d.RunId) {
			result = append(result, *d.RunId)
		}
	}
	return result
}

func engineeringTargets(workspace *h.LifecycleEngineeringWorkspace, targets []evidence.DeliveryTarget) []evidence.DeliveryTarget {
	if workspace == nil || *workspace == "facilities" {
		return targets
	}
	group := "compute"
	if *workspace == "network" {
		group = "network"
	}
	var selected []evidence.DeliveryTarget
	for _, target := range targets {
		if target.Group == group {
			selected = append(selected, target)
		}
	}
	return selected
}

func (s *Service) engineeringProjection(ctx context.Context, p *iam.Principal, runs []h.LifecycleRun, phase h.LifecycleDeliveryPhase,
	b h.LifecycleDeliveryBaselines, targets []evidence.DeliveryTarget, out *h.LifecycleDeliveryWorkspace) error {
	var plan *h.LifecycleQualificationPlan
	var observations []uuid.UUID
	if *out.Workspace == "facilities" && phase != "planning" && len(runs) > 0 {
		var err error
		plan, err = activeQualificationPlan(ctx, s.IAM.Pool, p)
		if err != nil {
			return err
		}
		observations, err = facilityInputIDs(ctx, s.IAM.Pool, p, b, phase, targets)
		if err != nil {
			return err
		}
	}
	impact := newDeliveryImpact(b)
	valid := make([]h.LifecycleRun, 0, len(runs))
	for _, run := range runs {
		if out.LatestRun == nil || run.Id.String() > out.LatestRun.Id.String() {
			summary := run
			summary.DeliveryRows = nil
			out.LatestRun = &summary
		}
		current, err := impact.currentFor(ctx, s, p, run, phase, targets)
		if err != nil {
			return err
		}
		if current {
			valid = append(valid, run)
		}
	}
	byCheck := latestCheckRuns(valid)
	for key, run := range byCheck {
		if phase != "planning" && !currentFacilityCheck(plan, run, observations, key) {
			delete(byCheck, key)
			out.SignReason = pointer("delivery_inputs_changed")
		}
	}
	for i, check := range out.Checks {
		if run, ok := byCheck[check.Key]; ok {
			for _, actual := range *run.DeliveryChecks {
				if actual.Key == check.Key {
					out.Checks[i] = actual
					break
				}
			}
		}
	}
	if out.LatestRun != nil && len(valid) == 0 {
		out.SignReason = pointer("delivery_inputs_changed")
	}
	rows := overlayEngineeringRows(byCheck)
	if rows != nil {
		out.Rows = rows
	}
	return nil
}

// 子范围的结果不能替代整个范围的签收，只有相关检查项需要刷新。
func childCheckNeedsRefresh(ctx context.Context, db queryRower, p *iam.Principal, run h.LifecycleRun, key string) (bool, error) {
	var exists bool
	err := db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM validation.comparison_run child
 WHERE child.tenant_id=$1 AND child.project_id=$2 AND child.deployment_id IS NOT DISTINCT FROM $3
 AND child.previous_run_id=$4 AND child.state IN ('complete','partial')
 AND child.document->>'delivery_check_key'=$5
 AND ((child.document->'delivery_scope') - 'label') IS DISTINCT FROM ($6::jsonb - 'label'))`,
		p.TenantID, p.ProjectID, p.DeploymentID, run.Id, key, marsh(run.DeliveryScope)).Scan(&exists)
	return exists, err
}

type networkGroupOwner interface {
	ReadLifecycleNetworkGroups(context.Context, iam.Principal, evidence.Source) ([]evidence.DeliveryNetworkGroup, error)
}

func nativeSource(ref *h.LifecycleSource) evidence.Source {
	if ref == nil {
		return evidence.Source{}
	}
	s := evidence.Source{Kind: string(ref.Kind), ReleaseID: ref.ReleaseId, RevisionID: ref.RevisionId,
		IPAMRevisionID: ref.IpamRevisionId, InputRevisionID: ref.InputRevisionId, Label: ref.Label}
	if ref.Id != nil {
		s.ID = *ref.Id
	}
	if ref.CapturedAt != nil {
		s.CapturedAt = *ref.CapturedAt
	}
	return s
}

func (s *Service) attachNetworkGroups(ctx context.Context, p *iam.Principal, b h.LifecycleDeliveryBaselines, targets []evidence.DeliveryTarget) error {
	owner, ok := s.Fabric.(networkGroupOwner)
	if !ok {
		return nil
	}
	source := b.Fabric
	if source == nil {
		source = b.Planning
	}
	if source == nil {
		return nil
	}
	groups, err := owner.ReadLifecycleNetworkGroups(ctx, *p, nativeSource(source))
	if errors.Is(err, iam.Missing) || errors.Is(err, iam.Denied) {
		return nil
	}
	if err != nil {
		return err
	}
	byAsset := map[uuid.UUID][]evidence.DeliveryNetworkGroup{}
	for _, group := range groups {
		members := group.AssetIDs
		group.AssetIDs = nil
		for _, id := range members {
			byAsset[id] = append(byAsset[id], group)
		}
	}
	for i := range targets {
		targets[i].NetworkGroups = byAsset[targets[i].ID]
	}
	return nil
}

func (s *Service) targetsForWorkspace(ctx context.Context, p *iam.Principal, b h.LifecycleDeliveryBaselines,
	scope h.LifecycleDeliveryScope, workspace *h.LifecycleEngineeringWorkspace) ([]evidence.DeliveryTarget, h.LifecycleDeliveryScope, error) {
	targets, selected, err := s.deliveryTargets(ctx, p, b, scope)
	if err != nil && (workspace == nil || *workspace != "facilities" || scope.Type != "rack" || !errors.Is(err, iam.Missing)) {
		return nil, selected, err
	}
	if workspace != nil && *workspace == "facilities" && b.Planning != nil && b.Planning.RevisionId != nil {
		if owner, ok := s.CMDB.(facilityRackOwner); ok {
			racks, err := owner.ReadLifecycleDeliveryRacks(ctx, *p, *b.Planning.RevisionId)
			if err != nil {
				return nil, selected, err
			}
			inScope := deliveryIDSet(facilityRackIDs(targets))
			for _, rack := range racks {
				if scope.Type == "project" || inScope[rack.ID] || scope.Type == "rack" && *scope.Id == rack.ID {
					targets = append(targets, rack)
					if selected.Label == nil && scope.Type == "rack" {
						selected.Label = &rack.Label
					}
				}
			}
		}
	}
	if err != nil && len(targets) == 0 {
		return nil, selected, err
	}
	targets = engineeringTargets(workspace, targets)
	if workspace != nil && *workspace == "network" && scope.Type != "network_group" {
		if err := s.attachNetworkGroups(ctx, p, b, targets); err != nil {
			return nil, selected, err
		}
	}
	slices.SortFunc(targets, func(a, b evidence.DeliveryTarget) int { return strings.Compare(a.ID.String(), b.ID.String()) })
	if workspace != nil {
		selected.MemberCount = pointer(len(targets))
	}
	return targets, selected, nil
}

func engineeringGroups(scope h.LifecycleDeliveryScope, targets []evidence.DeliveryTarget, workspace *h.LifecycleEngineeringWorkspace) []deliveryGroup {
	if workspace == nil {
		return groupDeliveryTargets(scope, targets)
	}
	if *workspace == "facilities" && scope.Type == "rack" {
		return []deliveryGroup{{scope: scope, members: targets}}
	}
	if *workspace != "network" || scope.Type != "project" {
		return groupDeliveryTargets(scope, targets)
	}
	groups := make(map[uuid.UUID]*deliveryGroup)
	var unassigned []evidence.DeliveryTarget
	for _, target := range targets {
		if len(target.NetworkGroups) == 0 {
			unassigned = append(unassigned, target)
		}
		for _, m := range target.NetworkGroups {
			row := groups[m.ID]
			if row == nil {
				row = &deliveryGroup{scope: h.LifecycleDeliveryScope{Type: "network_group", Id: &m.ID, Label: &m.Label}}
				groups[m.ID] = row
			}
			row.members = append(row.members, target)
		}
	}
	out := make([]deliveryGroup, 0, len(groups)+1)
	for _, item := range groups {
		item.scope.MemberCount = pointer(len(item.members))
		out = append(out, *item)
	}
	slices.SortFunc(out, func(a, b deliveryGroup) int {
		if order := strings.Compare(*a.scope.Label, *b.scope.Label); order != 0 {
			return order
		}
		return strings.Compare(a.scope.Id.String(), b.scope.Id.String())
	})
	return append(out, groupDeliveryTargets(scope, unassigned)...)
}
