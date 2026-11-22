package kickoff

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/kickoff/jobs"
	"keel/services/api/internal/kickoff/skill"
)

type engineeringNode struct {
	RackScale  bool           `json:"nvl72_layout_evidence,omitempty"`
	Name       string         `json:"name"`
	Role       string         `json:"source_role,omitempty"`
	Model      string         `json:"model,omitempty"`
	Category   string         `json:"category,omitempty"`
	Aliases    []string       `json:"aliases,omitempty"`
	Labels     []string       `json:"labels,omitempty"`
	Refs       []uuid.UUID    `json:"refs"`
	LinkRefs   []uuid.UUID    `json:"link_refs,omitempty"`
	LinkLabels []string       `json:"link_labels,omitempty"`
	Ports      []string       `json:"ports,omitempty"`
	Candidates []uuid.UUID    `json:"candidates"`
	Neighbors  map[string]int `json:"neighbors"`
	Group      uuid.UUID      `json:"group"`
}
type engineeringEdge struct {
	Candidate uuid.UUID `json:"candidate"`
	A         string    `json:"a"`
	B         string    `json:"b"`
}
type engineeringGraph struct {
	Nodes map[string]*engineeringNode `json:"nodes"`
	Edges []engineeringEdge           `json:"edges"`
}

var engineeringDigits = regexp.MustCompile(`[0-9]+`)

func engineeringName(name string) string { return strings.ToLower(strings.TrimSpace(name)) }
func engineeringPattern(name string) string {
	return engineeringDigits.ReplaceAllString(strings.ReplaceAll(engineeringName(name), "_", "-"), "#")
}

func (s *Service) engineeringGraph(ctx context.Context, j jobs.Job, id uuid.UUID, generation int64) (engineeringGraph, error) {
	graph := engineeringGraph{Nodes: map[string]*engineeringNode{}, Edges: []engineeringEdge{}}
	var saved struct {
		Key  string `json:"key"`
		Hash string `json:"hash"`
	}
	err := s.IAM.Pool.QueryRow(ctx, `SELECT result FROM kickoff.engineering_checkpoint WHERE import_id=$1 AND normalization_generation=$2 AND skill_version=$3 AND step='graph' AND subject_id=$1`, id, generation, skill.Version).Scan(&saved)
	if err == nil {
		store, err := s.Store(ctx)
		if err != nil {
			return graph, err
		}
		body, err := store.Get(ctx, saved.Key)
		if err != nil {
			return graph, err
		}
		defer body.Close()
		raw, err := io.ReadAll(body)
		if err != nil {
			return graph, err
		}
		if fmt.Sprintf("%x", sha256.Sum256(raw)) != saved.Hash {
			return graph, fmt.Errorf("ENGINEERING_GRAPH_HASH_MISMATCH")
		}
		err = json.Unmarshal(raw, &graph)
		return graph, err
	}
	if err != pgx.ErrNoRows {
		return graph, err
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT candidate_id,source_document_id,content->>'entity_type',content->'attributes',jsonb_path_query_array(content,'$.field_evidence[*] ? (@.field_path == "display_name" || @.field_path == "endpoint_a_device" || @.field_path == "endpoint_b_device" || @.field_path == "engineering.network.plane_label" || @.field_path == "engineering.network.link_class")') FROM kickoff.candidate WHERE import_id=$1 AND review_state NOT IN('superseded','rejected') AND content->>'entity_type' IN('device','physical_connection') ORDER BY CASE WHEN content->>'entity_type'='device' THEN 0 ELSE 1 END,candidate_id`, id)
	if err != nil {
		return graph, err
	}
	aliases := sourceDeviceIndex{}
	rackMembers := map[rackSourceKey][]rackSourceMember{}
	get := func(key, name string) *engineeringNode {
		if graph.Nodes[key] == nil {
			graph.Nodes[key] = &engineeringNode{Name: name, Refs: []uuid.UUID{}, Candidates: []uuid.UUID{}, Neighbors: map[string]int{}}
		}
		return graph.Nodes[key]
	}
	for rows.Next() {
		var candidate, document uuid.UUID
		var kind string
		var attrs map[string]any
		var fields []map[string]any
		if err = rows.Scan(&candidate, &document, &kind, &attrs, &fields); err != nil {
			rows.Close()
			return graph, err
		}
		refs := map[string]uuid.UUID{}
		for _, f := range fields {
			if ref := idField(f, "project_evidence_ref"); ref != nil {
				refs[textField(f, "field_path")] = *ref
			}
		}
		if kind == "device" {
			name := textField(attrs, "display_name")
			if name == "" {
				continue
			}
			node := get(candidate.String(), name)
			identity := sourceIdentity{candidate: candidate.String()}
			if ref := refs["display_name"]; ref != uuid.Nil {
				identity.proof = workbookDatum{name, map[string]any{"project_evidence_ref": ref}}
			}
			aliases.add("name", document.String()+":"+engineeringName(name), identity)
			node.Model = textField(attrs, "model_name")
			node.Category = textField(attrs, "asset_type")
			node.Role = textField(attrs, "device_role")
			node.Candidates = append(node.Candidates, candidate)
			if ref := refs["display_name"]; ref != uuid.Nil {
				node.Refs = append(node.Refs, ref)
			}
			if semantic, ok := attrs["engineering"].(map[string]any); ok {
				if rack := sourceRackKey(attrs, semantic); rack.rack != "" {
					rackMembers[rack] = append(rackMembers[rack], rackSourceMember{name: name, model: node.Model, role: textField(semantic, "device.assembly_role"), candidate: candidate})
				}
				for _, key := range []string{"device.alias", "location.original_label"} {
					if alias := textField(semantic, key); alias != "" {
						node.Aliases = append(node.Aliases, alias)
						aliases.add("name", document.String()+":"+engineeringName(alias), identity)
					}
				}
				for _, key := range []string{"device.role", "device.role_code", "device.configuration", "device.customer_configuration"} {
					if v := textField(semantic, key); v != "" {
						node.Labels = append(node.Labels, v)
					}
				}
			}
		} else {
			a, b := textField(attrs, "endpoint_a_device"), textField(attrs, "endpoint_b_device")
			if !sourceValuePresent(a) || !sourceValuePresent(b) || attrs["source_context"] == true {
				continue
			}
			semantic, _ := attrs["engineering"].(map[string]any)
			if textField(semantic, "connection.duplicate_of") != "" || textField(semantic, "connection.validation") != "" ||
				semantic["endpoint_a.identity_conflict"] == true || semantic["endpoint_b.identity_conflict"] == true ||
				textField(attrs, "endpoint_a_port") == "" || textField(attrs, "endpoint_b_port") == "" {
				continue
			}
			keyA := engineeringEndpointKey(graph, aliases, document, semantic, "endpoint_a", a)
			keyB := engineeringEndpointKey(graph, aliases, document, semantic, "endpoint_b", b)
			na, nb := get(keyA, a), get(keyB, b)
			na.Neighbors[keyB]++
			nb.Neighbors[keyA]++
			for _, side := range []struct {
				node *engineeringNode
				path string
				port string
			}{{na, "endpoint_a_device", "endpoint_a_port"}, {nb, "endpoint_b_device", "endpoint_b_port"}} {
				if ref := refs[side.path]; ref != uuid.Nil && len(side.node.Refs) < 4 {
					side.node.Refs = append(side.node.Refs, ref)
				}
				if port := textField(attrs, side.port); port != "" && len(side.node.Ports) < 3 && !slices.Contains(side.node.Ports, port) {
					side.node.Ports = append(side.node.Ports, port)
				}
				for _, key := range []string{"network.plane_label", "network.link_class"} {
					if label := textField(semantic, key); label != "" && len(side.node.LinkLabels) < 6 && !slices.Contains(side.node.LinkLabels, label) {
						side.node.LinkLabels = append(side.node.LinkLabels, label)
						if ref := refs["engineering."+key]; ref != uuid.Nil {
							side.node.LinkRefs = append(side.node.LinkRefs, ref)
						}
					}
				}
				if label := textField(attrs, "source_group"); label != "" && !strings.ContainsRune(label, '\x1f') &&
					len(side.node.LinkLabels) < 6 && !slices.Contains(side.node.LinkLabels, label) {
					side.node.LinkLabels = append(side.node.LinkLabels, label)
				}
			}
			graph.Edges = append(graph.Edges, engineeringEdge{candidate, keyA, keyB})
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return graph, err
	}
	for _, rack := range rackSourceArchitecture(rackMembers, nil) {
		for _, member := range rackMembers[rackSourceKey{rack.Site, rack.Cage, rack.Rack}] {
			graph.Nodes[member.candidate.String()].RackScale = true
		}
	}
	for _, node := range graph.Nodes {
		key := "role:" + engineeringPattern(node.Name) + "|" + node.Model + "|" + node.Category
		planes := slices.Clone(node.LinkLabels)
		slices.Sort(planes)
		key += "|" + strings.Join(planes, "|")
		peerKinds := make([]string, 0, 4)
		for peer := range node.Neighbors {
			if known := graph.Nodes[peer]; known != nil && !roleCategoryUnknown(known.Category) && !slices.Contains(peerKinds, known.Category) {
				peerKinds = append(peerKinds, known.Category)
			}
		}
		slices.Sort(peerKinds)
		key += "|" + strings.Join(peerKinds, ",")
		if node.RackScale {
			key += "|nvl72"
		}
		node.Group = uuid.NewSHA1(id, []byte(key))
	}
	payload := marsh(graph)
	hash := sha256.Sum256(payload)
	key := fmt.Sprintf("kickoff/%s/%s/%s/engineering/%d-%s-graph.json", j.TenantID, j.ProjectID, id, generation, skill.Version)
	store, err := s.Store(ctx)
	if err != nil {
		return graph, err
	}
	if err = store.Put(ctx, key, bytes.NewReader(payload), int64(len(payload)), "application/json", base64.StdEncoding.EncodeToString(hash[:])); err != nil {
		return graph, err
	}
	tx, err := s.IAM.Pool.Begin(ctx)
	if err != nil {
		return graph, err
	}
	defer tx.Rollback(ctx)
	if err = fence(ctx, tx, j); err != nil {
		return graph, err
	}
	if err = engineeringCheckpoint(ctx, tx, j, id, generation, "graph", id, "succeeded", map[string]any{"key": key, "hash": fmt.Sprintf("%x", hash), "nodes": len(graph.Nodes), "connections": len(graph.Edges)}); err != nil {
		return graph, err
	}
	err = tx.Commit(ctx)
	return graph, err
}

func engineeringEndpointKey(graph engineeringGraph, aliases sourceDeviceIndex, document uuid.UUID, data map[string]any, side, label string) string {
	if key := textField(data, side+".device_candidate_id"); graph.Nodes[key] != nil {
		return key
	} else if owner := aliases[identityKey("name", document.String()+":"+engineeringName(label))]; key == "" && owner.candidate != "" {
		return owner.candidate
	}
	return document.String() + ":" + engineeringName(label)
}

func engineeringConnectionCount(node *engineeringNode) int {
	count := 0
	for _, n := range node.Neighbors {
		count += n
	}
	return count
}

func (s *Service) inferEngineeringRoles(ctx context.Context, j jobs.Job, id uuid.UUID) error {
	allowed, err := s.engineeringAllowed(ctx, j.TenantID)
	if err != nil || !allowed {
		return err
	}
	generation, _, err := s.engineeringRevision(ctx, id)
	if err != nil {
		return err
	}
	graph, err := s.engineeringGraph(ctx, j, id, generation)
	if err != nil {
		return err
	}
	done := map[uuid.UUID]bool{}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT subject_id FROM kickoff.engineering_checkpoint WHERE import_id=$1 AND normalization_generation=$2 AND skill_version=$3 AND step='roles' AND (state='succeeded' OR worker_job_id=$4)`, id, generation, skill.Version, j.ID)
	if err != nil {
		return err
	}
	for rows.Next() {
		var group uuid.UUID
		if err = rows.Scan(&group); err != nil {
			rows.Close()
			return err
		}
		done[group] = true
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	groups := map[uuid.UUID][]*engineeringNode{}
	for _, node := range graph.Nodes {
		if !done[node.Group] && len(node.Refs) > 0 && node.Role == "" && !node.RackScale {
			groups[node.Group] = append(groups[node.Group], node)
		}
	}
	ids := []uuid.UUID{}
	for group := range groups {
		ids = append(ids, group)
	}
	type rolePriority struct{ connections, unknown, total int }
	priority := map[uuid.UUID]rolePriority{}
	for group, members := range groups {
		p := rolePriority{total: len(members)}
		for _, node := range members {
			if roleCategoryUnknown(node.Category) {
				p.unknown++
				p.connections += engineeringConnectionCount(node)
			}
		}
		priority[group] = p
	}
	sort.Slice(ids, func(a, b int) bool {
		x, y := priority[ids[a]], priority[ids[b]]
		if x.connections != y.connections {
			return x.connections > y.connections
		}
		if x.unknown != y.unknown {
			return x.unknown > y.unknown
		}
		if x.total != y.total {
			return x.total > y.total
		}
		return ids[a].String() < ids[b].String()
	})
	if len(ids) == 0 {
		return nil
	}
	if len(ids) > 4 {
		ids = ids[:4]
	}
	summaries := []any{}
	refs := []uuid.UUID{}
	groupEvidence := map[uuid.UUID]map[uuid.UUID]bool{}
	enum := []string{}
	for _, group := range ids {
		members := groups[group]
		sort.Slice(members, func(a, b int) bool {
			x, y := members[a], members[b]
			if xCount, yCount := engineeringConnectionCount(x), engineeringConnectionCount(y); xCount != yCount {
				return xCount > yCount
			}
			return x.Name < y.Name
		})
		examples := []any{}
		neighbors := map[string]int{}
		minDegree, maxDegree := int(^uint(0)>>1), 0
		for _, node := range members {
			degree := len(node.Neighbors)
			minDegree = min(minDegree, degree)
			maxDegree = max(maxDegree, degree)
			for peer, n := range node.Neighbors {
				name := peer
				if known := graph.Nodes[peer]; known != nil {
					name = known.Name
				}
				neighbors[engineeringPattern(name)] += n
			}
		}
		proof := map[uuid.UUID]bool{}
		seenExamples := map[string]bool{}
		for _, node := range members {
			key := strings.Join(node.Labels, "\x00") + "|" + strings.Join(node.LinkLabels, "\x00") + "|" + strings.Join(node.Ports, "\x00")
			if seenExamples[key] {
				continue
			}
			seenExamples[key] = true
			examples = append(examples, map[string]any{"name": node.Name, "model": node.Model, "category": node.Category, "aliases": node.Aliases, "device_labels": node.Labels, "network_labels": node.LinkLabels, "port_examples": node.Ports, "nvl72_layout_evidence": node.RackScale})
			for _, ref := range node.Refs[:min(2, len(node.Refs))] {
				proof[ref] = true
			}
			for _, ref := range node.LinkRefs[:min(2, len(node.LinkRefs))] {
				proof[ref] = true
			}
			if len(examples) == 4 {
				break
			}
		}
		groupEvidence[group] = proof
		proofIDs := make([]uuid.UUID, 0, len(proof))
		for ref := range proof {
			proofIDs = append(proofIDs, ref)
		}
		slices.SortFunc(proofIDs, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
		refs = append(refs, proofIDs...)
		type neighbor struct {
			Pattern     string `json:"pattern"`
			Connections int    `json:"connections"`
		}
		peers := []neighbor{}
		for name, n := range neighbors {
			peers = append(peers, neighbor{name, n})
		}
		sort.Slice(peers, func(a, b int) bool { return peers[a].Connections > peers[b].Connections })
		if len(peers) > 10 {
			peers = peers[:10]
		}
		summaries = append(summaries, map[string]any{"group_ref": group, "members": len(members), "examples": examples, "distinct_neighbors_min": minDegree, "distinct_neighbors_max": maxDegree, "neighbor_groups": peers, "project_evidence_refs": proofIDs})
		enum = append(enum, group.String())
	}
	var actor uuid.UUID
	var pack *uuid.UUID
	if err = s.IAM.Pool.QueryRow(ctx, `SELECT created_by,(versions->>'knowledge_pack_revision')::uuid FROM kickoff.import_job WHERE import_id=$1 AND tenant_id=$2 AND project_id=$3`, id, j.TenantID, j.ProjectID).Scan(&actor, &pack); err != nil {
		return err
	}
	involvesUnidentifiedEndpoints := slices.ContainsFunc(ids, func(group uuid.UUID) bool { return priority[group].connections > 0 })
	input := skill.Input{TenantID: j.TenantID, ActorID: actor, ImportID: id, ProjectID: j.ProjectID, PackRevision: pack, Task: "cross_file_resolution", Authorized: true, AIAllowed: true, EntityTypes: []string{"engineering_role"}, MaxCandidates: len(ids), Context: map[string]any{"groups": summaries, "graph_nodes": len(graph.Nodes), "graph_connections": len(graph.Edges), "scope": "project candidate connection graph, not installed/verified topology", "needs_network_identity_knowledge": involvesUnidentifiedEndpoints}}
	texts := map[string]any{"type": "array", "items": map[string]any{"type": "string"}}
	if err := s.equipmentContext(ctx, &input); err != nil {
		return err
	}
	input.Attributes = map[string]any{"group_ref": map[string]any{"type": "string", "enum": enum}, "device_category": map[string]any{"type": "string"}, "engineering_class": skill.EngineeringClassSchema(), "roles": texts, "network_purposes": texts, "rationale": map[string]any{"type": "string"}}
	rows, err = s.IAM.Pool.Query(ctx, `SELECT evidence_id,source_document_id,raw_value,locator FROM kickoff.evidence WHERE import_id=$1 AND evidence_id=ANY($2) ORDER BY evidence_id`, id, refs)
	if err != nil {
		return err
	}
	for rows.Next() {
		var ref, source uuid.UUID
		var raw any
		var locator map[string]any
		if err = rows.Scan(&ref, &source, &raw, &locator); err != nil {
			rows.Close()
			return err
		}
		if input.SourceID == uuid.Nil {
			input.SourceID = source
		}
		input.AuthorizedSources = append(input.AuthorizedSources, source)
		input.Evidence = append(input.Evidence, skill.Evidence{ID: ref, ImportID: id, ProjectID: j.ProjectID, SourceID: source, Kind: "project_file", Text: string(marsh(raw)), Raw: raw, Locator: locator})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	result, runErr := s.Skill.Run(ctx, input)
	var envelope struct {
		Candidates []struct {
			Attributes map[string]any   `json:"attributes"`
			Evidence   []map[string]any `json:"field_evidence"`
		} `json:"candidates"`
	}
	if runErr == nil {
		if err = json.Unmarshal(result.Envelope, &envelope); err != nil {
			return err
		}
	}
	proposals := map[uuid.UUID]map[string]any{}
	for _, candidate := range envelope.Candidates {
		if group := idField(candidate.Attributes, "group_ref"); group != nil &&
			slices.ContainsFunc(candidate.Evidence, func(field map[string]any) bool {
				ref := idField(field, "project_evidence_ref")
				return ref != nil && groupEvidence[*group][*ref]
			}) {
			candidate.Attributes["basis"] = "inferred_from_project_connectivity"
			candidate.Attributes["field_evidence"] = candidate.Evidence
			proposals[*group] = candidate.Attributes
		}
	}
	patches := map[uuid.UUID]map[string]any{}
	for _, node := range graph.Nodes {
		proposal := proposals[node.Group]
		if proposal == nil || node.Role != "" || node.RackScale {
			continue
		}
		for _, candidate := range node.Candidates {
			patches[candidate] = map[string]any{"engineering_roles": proposal}
		}
	}
	for _, edge := range graph.Edges {
		patch := map[string]any{}
		if node := graph.Nodes[edge.A]; node != nil && node.Role == "" && !node.RackScale && proposals[node.Group] != nil {
			patch["endpoint_a_role_candidate"] = proposals[node.Group]
		}
		if node := graph.Nodes[edge.B]; node != nil && node.Role == "" && !node.RackScale && proposals[node.Group] != nil {
			patch["endpoint_b_role_candidate"] = proposals[node.Group]
		}
		if len(patch) > 0 {
			patches[edge.Candidate] = patch
		}
	}
	updates := []any{}
	for candidate, attrs := range patches {
		updates = append(updates, map[string]any{"candidate_id": candidate, "attributes": attrs})
	}
	tx, err := s.IAM.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = fence(ctx, tx, j); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE kickoff.candidate c SET content=jsonb_set(content,'{attributes}',(content->'attributes')||x.attributes),revision=revision+1 FROM jsonb_to_recordset($2::jsonb) AS x(candidate_id uuid,attributes jsonb) WHERE c.import_id=$1 AND c.candidate_id=x.candidate_id AND c.committed_at IS NULL AND c.decision_id IS NULL`, id, marsh(updates)); err != nil {
		return err
	}
	for index, group := range ids {
		var knowledge *skill.RetrievalEvidence
		if index == 0 {
			knowledge = result.Knowledge
		}
		state, code := "succeeded", ""
		if runErr != nil {
			state = "unavailable"
			code = runErr.Error()
		}
		if proposals[group] == nil && runErr == nil {
			code = "ROLE_REQUIRES_REVIEW"
		}
		if err = engineeringCheckpoint(ctx, tx, j, id, generation, "roles", group, state, map[string]any{"proposal": proposals[group], "failure_code": code, "envelope": result.Envelope, "provider_id": result.ProviderID, "model_id": result.ModelID, "knowledge": knowledge}); err != nil {
			return err
		}
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	return jobs.ErrYield
}

func roleCategoryUnknown(category string) bool {
	return category == "" || category == "unknown" || category == "unresolved"
}

// A supported role interpretation may fill a missing candidate category. It never
// replaces an explicit category or commits the inferred result as a formal asset.
func (s *Service) applySourceRackCategories(ctx context.Context, j jobs.Job, id uuid.UUID) error {
	inventory, err := s.sourceRackInventory(ctx, id)
	if err != nil {
		return err
	}
	var profiles []string
	if err = s.IAM.Pool.QueryRow(ctx, `SELECT equipment_profiles FROM kickoff.import_job WHERE import_id=$1`, id).Scan(&profiles); err != nil {
		return err
	}
	items, members := sourceRackAssembly(id, inventory, profiles)
	categories := []map[string]any{}
	for _, rack := range rackSourceArchitecture(inventory, profiles) {
		for _, member := range inventory[rackSourceKey{rack.Site, rack.Cage, rack.Rack}] {
			if category := sourceRackCategory(member); category != "" {
				categories = append(categories, map[string]any{"candidate_id": member.candidate, "category": category})
			}
		}
	}
	tx, err := s.IAM.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = fence(ctx, tx, j); err != nil {
		return err
	}
	rackTag, err := tx.Exec(ctx, `UPDATE kickoff.candidate c
 SET content=jsonb_set(jsonb_set(content,'{attributes,asset_type}',to_jsonb(x.category)),'{field_evidence}',(content->'field_evidence')||COALESCE((
   SELECT jsonb_agg(e || jsonb_build_object('field_path','asset_type','normalized_value',x.category,'resolution_rule_ref','nvl72-source-assembly-v1'))
   FROM jsonb_array_elements(content->'field_evidence') e WHERE e->>'field_path' IN('engineering.device.model','engineering.device.assembly_role','engineering.location.rack')),'[]')),revision=revision+1
 FROM jsonb_to_recordset($2::jsonb) AS x(candidate_id uuid,category text)
 WHERE c.import_id=$1 AND c.candidate_id=x.candidate_id AND COALESCE(content->'attributes'->>'asset_type','')='' AND c.committed_at IS NULL AND c.decision_id IS NULL`, id, marsh(categories))
	if err != nil {
		return err
	}
	assembled, err := persistSourceRackAssembly(ctx, tx, id, items, members)
	if err != nil {
		return err
	}
	if assembled+rackTag.RowsAffected() > 0 {
		if _, err = tx.Exec(ctx, `UPDATE kickoff.import_job SET resolved_generation=-1 WHERE import_id=$1`, id); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Service) applyEngineeringRoleCategories(ctx context.Context, j jobs.Job, id uuid.UUID) error {
	tx, err := s.IAM.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = fence(ctx, tx, j); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `UPDATE kickoff.candidate c SET content=jsonb_set(jsonb_set(content,'{attributes,asset_type}',content->'attributes'->'engineering_roles'->'device_category'),'{field_evidence}',(content->'field_evidence')||COALESCE((SELECT jsonb_agg(jsonb_set(jsonb_set(e,'{field_path}','"asset_type"'),'{resolution_rule_ref}','"engineering-role-inference-v3"')) FROM jsonb_array_elements(content->'attributes'->'engineering_roles'->'field_evidence') e WHERE e->>'field_path' IN('device_category','attributes.device_category')),'[]')),revision=revision+1
 WHERE import_id=$1 AND review_state<>'superseded' AND content->>'entity_type'='device' AND COALESCE(content->'attributes'->>'asset_type','')='' AND COALESCE(content->'attributes'->'engineering_roles'->>'device_category','') NOT IN('','unknown','unresolved') AND committed_at IS NULL AND decision_id IS NULL RETURNING candidate_id`, id)
	if err != nil {
		return err
	}
	owners, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	if len(owners) > 0 {
		affected, err := sourceConnectionNeighborhood(ctx, tx, id, nil, owners)
		if err != nil {
			return err
		}
		if len(affected) > 0 {
			read, err := sourceConnectionNeighborhood(ctx, tx, id, affected, nil)
			if err != nil {
				return err
			}
			if _, err = updateSourceConnectionEvidence(ctx, tx, id, read, affected); err != nil {
				return err
			}
		}
		if _, err = tx.Exec(ctx, `UPDATE kickoff.import_job SET resolved_generation=-1 WHERE import_id=$1`, id); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
