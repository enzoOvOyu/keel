package kickoff

import (
	"context"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
)

// 使用现有CMDB批量端口查询计划解析精确ID，接口写入仍使用原CmdbInterfaceRecord。
// 映射只在Kickoff内完成，不给CMDB新增字段或让它解释Kickoff模板。
func (s *Service) linkPlanningInterfaces(ctx context.Context, p iam.Principal, project uuid.UUID, dep *uuid.UUID, vs []reviewCandidate, plans map[string]ports.ImportRelationPlan) error {
	queries := []ports.ImportRelationQuery{}
	owners := map[string]string{}
	for _, v := range vs {
		if v.Generation == nil || textField(v.Content, "entity_type") != "interface" {
			continue
		}
		a := attributes(v)
		port := textField(a, "port_name")
		plan, ok := plans[v.ID.String()]
		if !ok || plan.Interface == nil || plan.OwnerID == nil || port == "" {
			continue
		}
		speeds := []int{}
		values, _ := a["supported_speed_bps"].([]any)
		for _, raw := range values {
			if n, ok := raw.(float64); ok {
				speeds = append(speeds, int(n))
			}
		}
		q := ports.ImportRelationQuery{ItemID: v.ID.String(), Kind: "port", AssetID: plan.OwnerID, EndpointA: plan.OwnerID.String() + "/" + port, EndpointName: port, PortKind: textField(a, "port_kind"), SupportedSpeeds: speeds}
		queries = append(queries, q)
		owners[q.ItemID] = plan.OwnerID.String()
	}
	if len(queries) == 0 {
		return nil
	}
	adapter := s.CMDB.(ports.CMDBImportRelations)
	found, err := adapter.PlanImportRelations(ctx, p, project, dep, queries)
	if err != nil {
		return err
	}
	for _, q := range queries {
		plan := plans[q.ItemID]
		port := found[q.ItemID]
		// 准备时端口可尚未提交，保留真实依赖；端口提交后在原提交编排内重解。
		if port.Issue != "" {
			plan.Issue, plan.Summary = port.Issue, port.Summary
			plans[q.ItemID] = plan
			continue
		}
		if port.NoChangeCIID == nil {
			plan.Issue = "INTERFACE_PORT_DEPENDENCY"
			plan.Summary = "待同批规划端口建立 / Waiting for the referenced planned port"
			plans[q.ItemID] = plan
			continue
		}
		for id, revision := range port.Revisions {
			if id == owners[q.ItemID] {
				continue
			}
			parsed, e := uuid.Parse(id)
			if e != nil {
				return e
			}
			plan.Interface.PortId = &parsed
			if plan.Revisions == nil {
				plan.Revisions = map[string]int64{}
			}
			plan.Revisions[id] = revision
		}
		plans[q.ItemID] = plan
	}
	return nil
}
