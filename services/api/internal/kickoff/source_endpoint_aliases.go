package kickoff

import (
	"context"
	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
	"strings"
)

func sourceEndpointScope(v reviewCandidate, side string) ports.EndpointScope {
	a := attributes(v)
	owner, name := textField(a, side+"_device"), textField(a, side+"_port")
	if owner == "" || name == "" || textField(a, side) != owner+"/"+name {
		return ports.EndpointScope{}
	}
	data, _ := a["engineering"].(map[string]any)
	return ports.EndpointScope{Slot: textField(data, side+".slot"), Channel: textField(data, side+".breakout_channel")}
}

// Reuse source aliases only after inventory has a canonical, committed identity.
// Ambiguous aliases stay unresolved and are never converted by fuzzy matching.
func (s *Service) resolveSourceEndpointAliases(ctx context.Context, p iam.Principal, project uuid.UUID, dep *uuid.UUID, inputs []ports.ImportRelationQuery, candidates []reviewCandidate) error {
	rows, e := s.IAM.Pool.Query(ctx, `SELECT c.content->'attributes'->>'display_name',c.content->'attributes'->'engineering'->>'device.alias',c.content->'attributes'->'engineering'->>'location.original_label',c.result_ci_id FROM kickoff.candidate c JOIN kickoff.import_job j USING(import_id) WHERE j.tenant_id=$1 AND j.project_id=$2 AND ($3::uuid IS NULL OR j.deployment_id=$3) AND c.committed_at IS NOT NULL AND c.content->>'entity_type'='device'`, p.TenantID, project, dep)
	if e != nil {
		return e
	}
	defer rows.Close()
	type owner struct {
		id   uuid.UUID
		name string
	}
	aliases := map[string]owner{}
	ambiguous := map[string]bool{}
	for rows.Next() {
		var name string
		var a, b *string
		var id uuid.UUID
		if e = rows.Scan(&name, &a, &b, &id); e != nil {
			return e
		}
		names := []string{name}
		if a != nil {
			names = append(names, *a)
		}
		if b != nil {
			names = append(names, *b)
		}
		for _, v := range names {
			key := strings.ToLower(strings.TrimSpace(v))
			if key == "" {
				continue
			}
			if old, ok := aliases[key]; ok && old.id != id {
				ambiguous[key] = true
			}
			aliases[key] = owner{id, name}
		}
	}
	if e = rows.Err(); e != nil {
		return e
	}
	explicit := map[string]map[string]any{}
	for _, v := range candidates {
		explicit[v.ID.String()] = attributes(v)
	}
	for i := range inputs {
		if inputs[i].AssetID == nil {
			key := strings.ToLower(strings.TrimSpace(inputs[i].AssetName))
			if v, ok := aliases[key]; ok && !ambiguous[key] {
				id := v.id
				inputs[i].AssetID = &id
			}
		}
		if inputs[i].RackID == nil {
			key := strings.ToLower(strings.TrimSpace(inputs[i].RackName))
			if v, ok := aliases[key]; ok && !ambiguous[key] {
				id := v.id
				inputs[i].RackID = &id
			}
		}
		for side, field := range map[string]*string{"endpoint_a": &inputs[i].EndpointA, "endpoint_b": &inputs[i].EndpointB} {
			name, port, _ := strings.Cut(*field, "/")
			a := explicit[inputs[i].ItemID]
			sourceOwner, sourcePort := textField(a, side+"_device"), textField(a, side+"_port")
			// The parsed columns disambiguate qualified owners and ports
			// such as cx8-1/1. An operator's correction replaces that pair.
			if sourceOwner != "" && sourcePort != "" && (*field == "" || *field == sourceOwner+"/"+sourcePort) {
				name, port = sourceOwner, sourcePort
			}
			key := strings.ToLower(strings.TrimSpace(name))
			if v, exists := aliases[key]; exists && port != "" && !ambiguous[key] {
				*field = v.id.String() + "/" + port
			}
		}
	}
	return nil
}
