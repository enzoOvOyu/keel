package kickoff

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
)

func sourceEndpointScope(v reviewCandidate, side string) ports.EndpointScope {
	a := attributes(v)
	owner, name := textField(a, side+"_device"), textField(a, side+"_port")
	if ref := textField(a, side); name == "" || (ref != "" && ref != owner+"/"+name) {
		return ports.EndpointScope{}
	}
	data, _ := a["engineering"].(map[string]any)
	return ports.EndpointScope{Slot: textField(data, side+".slot"), Channel: textField(data, side+".breakout_channel")}
}

// Reuse source aliases only after inventory has a canonical, committed identity.
// Ambiguous aliases stay unresolved and are never converted by fuzzy matching.
func (s *Service) resolveSourceEndpointAliases(ctx context.Context, p iam.Principal, project uuid.UUID, dep *uuid.UUID, inputs []ports.ImportRelationQuery, candidates []reviewCandidate) error {
	// 生成规划沿本次规划的稳定身份或确切设备名称解析，资料别名只适用于资料候选。
	explicit := make(map[string]map[string]any)
	for _, candidate := range candidates {
		if candidate.Generation == nil {
			explicit[candidate.ID.String()] = attributes(candidate)
		}
	}
	needed := map[string]bool{}
	for _, q := range inputs {
		if _, sourceCandidate := explicit[q.ItemID]; !sourceCandidate {
			continue
		}
		a, _, _ := ports.SplitEndpoint(q.EndpointA, q.SourceEndpointOwners[0])
		b, _, _ := ports.SplitEndpoint(q.EndpointB, q.SourceEndpointOwners[1])
		for _, label := range []string{q.AssetName, q.RackName, a, b} {
			if key := engineeringName(label); key != "" {
				needed[key] = true
			}
		}
	}
	if len(needed) == 0 {
		return nil
	}
	labels := make([]string, 0, len(needed))
	for label := range needed {
		labels = append(labels, label)
	}
	rows, e := s.IAM.Pool.Query(ctx, `WITH committed_imports AS MATERIALIZED (
 SELECT j.import_id FROM kickoff.import_job j
 WHERE j.tenant_id=$1 AND j.project_id=$2 AND ($3::uuid IS NULL OR j.deployment_id=$3)
 AND EXISTS(SELECT 1 FROM kickoff.change_set x WHERE x.import_id=j.import_id)
 )
 SELECT DISTINCT lower(btrim(n.label)),c.result_ci_id
 FROM committed_imports j JOIN kickoff.candidate c USING(import_id)
 CROSS JOIN LATERAL unnest(ARRAY[c.content#>>'{attributes,display_name}',c.content#>>'{attributes,engineering,device.alias}',c.content#>>'{attributes,engineering,location.original_label}']) n(label)
 WHERE c.committed_at IS NOT NULL AND c.result_ci_id IS NOT NULL AND c.content->>'entity_type'='device' AND lower(btrim(n.label))=ANY($4::text[])`, p.TenantID, project, dep, labels)
	if e != nil {
		return e
	}
	defer rows.Close()
	aliases := map[string]uuid.UUID{}
	ambiguous := map[string]bool{}
	for rows.Next() {
		var name string
		var id uuid.UUID
		if e = rows.Scan(&name, &id); e != nil {
			return e
		}
		if old, ok := aliases[name]; ok && old != id {
			ambiguous[name] = true
		}
		aliases[name] = id
	}
	if e = rows.Err(); e != nil {
		return e
	}
	for i := range inputs {
		a, sourceCandidate := explicit[inputs[i].ItemID]
		if !sourceCandidate {
			continue
		}
		if inputs[i].AssetID == nil {
			key := strings.ToLower(strings.TrimSpace(inputs[i].AssetName))
			if v, ok := aliases[key]; ok && !ambiguous[key] {
				inputs[i].AssetID = &v
			}
		}
		if inputs[i].RackID == nil && inputs[i].RackResourceKey == "" {
			key := strings.ToLower(strings.TrimSpace(inputs[i].RackName))
			if v, ok := aliases[key]; ok && !ambiguous[key] {
				inputs[i].RackID = &v
			}
		}
		for side, field := range map[string]*string{"endpoint_a": &inputs[i].EndpointA, "endpoint_b": &inputs[i].EndpointB} {
			if *field == "" {
				continue
			}
			name, port, _ := strings.Cut(*field, "/")
			sourceOwner, sourcePort := textField(a, side+"_device"), textField(a, side+"_port")
			// The parsed columns disambiguate qualified owners and ports
			// such as cx8-1/1. An operator's correction replaces that pair.
			if sourceOwner != "" && sourcePort != "" && *field == sourceOwner+"/"+sourcePort {
				name, port = sourceOwner, sourcePort
			}
			key := strings.ToLower(strings.TrimSpace(name))
			if v, exists := aliases[key]; exists && port != "" && !ambiguous[key] {
				*field = v.String() + "/" + port
			}
		}
	}
	return nil
}
