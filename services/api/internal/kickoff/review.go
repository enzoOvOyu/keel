package kickoff

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/ports"
	c "keel/services/api/internal/kickoffclient"
)

func (s *Service) lockReview(r *http.Request, tx pgx.Tx, id uuid.UUID) (uuid.UUID, *uuid.UUID, error) {
	if _, e := tx.Exec(r.Context(), `SELECT w.job_id FROM kickoff.job w JOIN kickoff.import_job j ON j.worker_job_id=w.job_id WHERE j.import_id=$1 FOR UPDATE OF w`, id); e != nil {
		return uuid.Nil, nil, e
	}
	var project uuid.UUID
	var dep *uuid.UUID
	var state, origin string
	e := tx.QueryRow(r.Context(), `SELECT project_id,deployment_id,state,origin_mode FROM kickoff.import_job WHERE import_id=$1 AND tenant_id=$2 FOR UPDATE`, id, iam.Current(r).TenantID).Scan(&project, &dep, &state, &origin)
	if e != nil {
		return project, dep, iam.Missing
	}
	// Background review inherits the persisted import mode and project, just as
	// HTTP review does through resource(). It never changes the shared session.
	setImportOrigin(r, origin)
	if principal := iam.Current(r); principal.ProjectID == nil {
		principal.ProjectID = &project
		principal.DeploymentID = dep
	}
	if e = s.scope(r, tx, project, dep, "kickoff.review.approve"); e != nil {
		return project, dep, e
	}
	if state == "failed" || state == "cancelled" {
		var recoverable bool
		if e = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM kickoff.chunk_run WHERE import_id=$1 AND commit_state='failed')`, id).Scan(&recoverable); e != nil {
			return project, dep, e
		}
		if recoverable {
			state = "partially_committed"
		}
	}
	if state != "awaiting_review" && state != "partially_committed" {
		return project, dep, failure("REVIEW_NOT_AVAILABLE")
	}
	return project, dep, nil
}
func recordDecision(r *http.Request, tx pgx.Tx, v reviewCandidate, action, reason string) (uuid.UUID, error) {
	id := uuid.New()
	_, e := tx.Exec(r.Context(), `INSERT INTO kickoff.review_decision(decision_id,import_id,candidate_id,candidate_revision,actor_id,action,reason,evidence_refs,snapshot) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, id, v.ImportID, v.ID, v.Revision, iam.Current(r).UserID, action, reason, candidateEvidence(v), marsh(map[string]any{"content": v.Content, "resolution": v.Resolution, "target_ci_id": v.Target, "target_revision": v.TargetRevision, "model_revision_id": v.Model, "diff": v.Diff, "rule_results": v.Rules, "domain_plan": v.Plan, "identity_plan": v.Identity}))
	return id, e
}
func (s *Service) reviewBatch(w http.ResponseWriter, r *http.Request) error {
	var in c.KickoffReviewBatch
	if iam.Decode(r, &in) != nil || len(in.Items) == 0 || len(in.Items) > 200 || strings.TrimSpace(in.Reason) == "" {
		return iam.Invalid
	}
	if in.PolicyRevision != nil && *in.PolicyRevision != "kickoff-resolve-v1" {
		return failure("REVIEW_POLICY_REVISION_MISMATCH")
	}
	r.SetPathValue("importId", in.ImportId.String())
	_, project, dep, e := s.resource(r, "import_job", "import_id", "importId", "kickoff.review.approve")
	if e != nil {
		return e
	}
	seen := map[uuid.UUID]bool{}
	for _, v := range in.Items {
		if v.CandidateId == uuid.Nil || v.ExpectedRevision < 1 || seen[v.CandidateId] {
			return iam.Invalid
		}
		seen[v.CandidateId] = true
	}
	action := "accept"
	if strings.HasSuffix(r.URL.Path, "bulk-reject") {
		action = "reject"
	}
	_, response, e := s.writeResponse(r, "review_"+action, in, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		id := uuid.New()
		if _, _, e := s.lockReview(r, tx, in.ImportId); e != nil {
			return id, nil, e
		}
		if e := s.reviewIdle(r, tx, in.ImportId); e != nil {
			return id, nil, e
		}
		out := c.KickoffBatchResult{CommandId: id, Status: "succeeded", Items: []c.KickoffItemResult{}}

		ids := make([]uuid.UUID, 0, len(in.Items))
		expected := map[uuid.UUID]int64{}
		for _, item := range in.Items {
			ids = append(ids, item.CandidateId)
			expected[item.CandidateId] = item.ExpectedRevision
		}
		rows, e := tx.Query(r.Context(), `SELECT `+reviewColumns+` FROM kickoff.candidate WHERE import_id=$1 AND candidate_id=ANY($2::uuid[]) ORDER BY candidate_id FOR UPDATE`, in.ImportId, ids)
		if e != nil {
			return id, nil, e
		}
		vs := []reviewCandidate{}
		for rows.Next() {
			v, err := scanReview(rows)
			if err != nil {
				rows.Close()
				return id, nil, err
			}
			vs = append(vs, v)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return id, nil, e
		}
		if len(vs) != len(ids) {
			return id, nil, iam.Missing
		}
		for _, v := range vs {
			if v.Revision != expected[v.ID] || v.Committed || v.State == "superseded" {
				return id, nil, iam.Conflict
			}
			if action == "accept" && v.State != "suggested" {
				return id, nil, failure("RESOLUTION_REQUIRED")
			}
		}
		// Preserve the atomic preview gate while resolving the entire batch once.
		if action == "accept" {
			check := append([]reviewCandidate(nil), vs...)
			if e = s.resolveCandidates(r.Context(), *iam.Current(r), project, dep, check); e != nil {
				return id, nil, e
			}
			for i, v := range vs {
				if check[i].State != "suggested" || !samePreview(v, check[i]) {
					return id, nil, failure("PREVIEW_CHANGED")
				}
			}
		}
		for _, v := range vs {
			decision, e := recordDecision(r, tx, v, action, in.Reason)
			if e != nil {
				return id, nil, e
			}
			state := "accepted"
			if action == "reject" {
				state = "rejected"
			}
			if _, e = tx.Exec(r.Context(), `UPDATE kickoff.candidate SET review_state=$2,decision_id=$3,revision=revision+1 WHERE candidate_id=$1`, v.ID, state, decision); e != nil {
				return id, nil, e
			}
			rev := int(v.Revision + 1)
			out.Items = append(out.Items, c.KickoffItemResult{ItemId: v.ID, Status: "succeeded", Revision: &rev})
		}
		if _, e := tx.Exec(r.Context(), `UPDATE kickoff.import_job SET review_revision=review_revision+1,revision=revision+1,updated_at=now() WHERE import_id=$1`, in.ImportId); e != nil {
			return id, nil, e
		}
		if action == "reject" {
			if e := s.settleImport(r.Context(), tx, in.ImportId, false); e != nil {
				return id, nil, e
			}
		}
		return id, marsh(out), nil
	})
	if e != nil {
		return e
	}
	iam.JSON(w, 200, json.RawMessage(response))
	return nil
}
func samePreview(a, b reviewCandidate) bool {
	return string(marsh(map[string]any{"target": a.Target, "revision": a.TargetRevision, "model": effectiveModel(a), "diff": a.Diff, "kind": a.Kind, "plan": a.Plan, "identity": a.Identity})) == string(marsh(map[string]any{"target": b.Target, "revision": b.TargetRevision, "model": effectiveModel(b), "diff": b.Diff, "kind": b.Kind, "plan": b.Plan, "identity": b.Identity}))
}
func (s *Service) resolveCandidate(w http.ResponseWriter, r *http.Request) error {
	id, e := s.childScope(r, "candidate", "candidate_id", "candidateId")
	if e != nil {
		return e
	}
	var in c.KickoffResolve
	if iam.Decode(r, &in) != nil || in.ExpectedRevision < 1 || strings.TrimSpace(in.Reason) == "" {
		return iam.Invalid
	}
	var importID, project uuid.UUID
	var dep *uuid.UUID
	if e = s.IAM.Pool.QueryRow(r.Context(), `SELECT c.import_id,j.project_id,j.deployment_id FROM kickoff.candidate c JOIN kickoff.import_job j USING(import_id) WHERE candidate_id=$1`, id).Scan(&importID, &project, &dep); e != nil {
		return e
	}
	if e = s.scope(r, s.IAM.Pool, project, dep, "kickoff.review.approve"); e != nil {
		return e
	}
	_, response, e := s.writeResponse(r, "resolve", map[string]any{"id": id, "input": in}, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		if _, _, e := s.lockReview(r, tx, importID); e != nil {
			return id, nil, e
		}
		if e := s.reviewIdle(r, tx, importID); e != nil {
			return id, nil, e
		}
		v, e := scanReview(tx.QueryRow(r.Context(), `SELECT `+reviewColumns+` FROM kickoff.candidate WHERE candidate_id=$1 FOR UPDATE`, id))
		if e != nil {
			return id, nil, e
		}
		if v.Revision != in.ExpectedRevision || v.Committed || v.State == "superseded" {
			return id, nil, iam.Conflict
		}
		var editedConnection []uuid.UUID
		switch in.Action {
		case "select_existing":
			if in.TargetCiId == nil || *in.TargetCiId == uuid.Nil {
				return id, nil, iam.Invalid
			}
			v.Resolution["target_ci_id"] = in.TargetCiId.String()
		case "create_planned":
			delete(v.Resolution, "target_ci_id")
		case "correct":
			if in.TargetCiId != nil {
				v.Resolution["target_ci_id"] = in.TargetCiId.String()
			}
			if in.Corrections == nil || len(*in.Corrections) == 0 || len(*in.Corrections) > 200 {
				return id, nil, iam.Invalid
			}
			a := attributes(v)
			for _, correction := range *in.Corrections {
				field := strings.TrimPrefix(correction.FieldPath, "attributes.")
				if !allowedField(field) || len(correction.EvidenceRefs) == 0 {
					return id, nil, iam.Invalid
				}
				var count int
				if e = tx.QueryRow(r.Context(), `SELECT count(DISTINCT evidence_id) FROM kickoff.evidence WHERE import_id=$1 AND evidence_id=ANY($2::uuid[])`, importID, correction.EvidenceRefs).Scan(&count); e != nil {
					return id, nil, e
				}
				if count != len(correction.EvidenceRefs) {
					return id, nil, failure("EVIDENCE_SCOPE_MISMATCH")
				}
				a[field] = correction.Value
				if v.Generation == nil && textField(v.Content, "entity_type") == "physical_connection" && (field == "endpoint_a" || field == "endpoint_b") {
					if editedConnection == nil {
						editedConnection, e = sourceConnectionNeighborhood(r.Context(), tx, importID, []uuid.UUID{id}, nil)
						if e != nil {
							return id, nil, e
						}
					}
					owner, port, _ := ports.SplitEndpoint(textField(a, field), textField(a, field+"_device"))
					if owner != textField(a, field+"_device") || port != textField(a, field+"_port") {
						data, _ := a["engineering"].(map[string]any)
						for _, key := range []string{"device_candidate_id", "identity_conflict", "slot", "breakout_channel", "interface_kind", "serial_number", "asset_number", "guid", "site", "cage", "rack", "u_start"} {
							delete(data, field+"."+key)
						}
						a[field+"_device"], a[field+"_port"] = owner, port
					}
				}
				// Preserve source evidence; attach the explicit human correction to
				// the candidate snapshot instead of rewriting original values.
				for _, ref := range correction.EvidenceRefs {
					var locator, raw any
					if e = tx.QueryRow(r.Context(), `SELECT locator,raw_value FROM kickoff.evidence WHERE evidence_id=$1`, ref).Scan(&locator, &raw); e != nil {
						return id, nil, e
					}
					fields, _ := v.Content["field_evidence"].([]any)
					v.Content["field_evidence"] = append(fields, map[string]any{"field_path": field, "source_kind": "project_file", "project_evidence_ref": ref, "knowledge_evidence_ref": nil, "resolved_locator": locator, "raw_value": raw, "normalized_value": correction.Value, "resolution_rule_ref": "human-review-v1"})
				}
			}
			v.Content["attributes"] = a
			v.Resolution["source_reviewed"] = true
		case "defer":
		case "restore_reference":
			a := attributes(v)
			reason := textField(a, "source_filter_reason")
			if reason == "" || textField(v.Content, "entity_type") != "engineering_evidence" {
				return id, nil, iam.Conflict
			}
			delete(a, "source_filter_reason")
			v.Resolution["restored_source_filter_reason"] = reason
			v.Issue = "SOURCE_CONTEXT_REFERENCE"
			v.State = "needs_input"
			if recovered, err := s.restoreSourceRow(r.Context(), tx, &v); err != nil {
				return id, nil, err
			} else if recovered {
				vs := []reviewCandidate{v}
				if e = s.resolveCandidatesWithInventory(r.Context(), tx, *iam.Current(r), project, dep, vs); e != nil {
					return id, nil, e
				}
				v = vs[0]
			}
		case "apply_mapping":
			if in.MappingRevisionId == nil {
				return id, nil, iam.Invalid
			}
			if _, e = recordDecision(r, tx, v, string(in.Action), in.Reason); e != nil {
				return id, nil, e
			}
			var revision int64
			if e = tx.QueryRow(r.Context(), `SELECT revision FROM kickoff.import_job WHERE import_id=$1`, importID).Scan(&revision); e != nil {
				return id, nil, e
			}
			if _, e = s.applyMappingTx(r, tx, importID, project, dep, c.KickoffApplyMapping{ExpectedRevision: revision, MappingRevisionIds: []uuid.UUID{*in.MappingRevisionId}}); e != nil {
				return id, nil, e
			}
			var raw json.RawMessage
			e = tx.QueryRow(r.Context(), candidateByIDSQL, id).Scan(&raw)
			return id, raw, e
		default:
			return id, nil, iam.Invalid
		}
		if in.ModelRevisionId != nil {
			v.Resolution["model_revision_id"] = in.ModelRevisionId.String()
		}
		action := string(in.Action)
		if in.Action == "restore_reference" {
			// Restoration is a review correction of source classification.
			action = "correct"
		} else if editedConnection == nil {
			vs := []reviewCandidate{v}
			if e = s.resolveCandidatesWithInventory(r.Context(), tx, *iam.Current(r), project, dep, vs); e != nil {
				return id, nil, e
			}
			v = vs[0]
		} else {
			v.State = "suggested"
		}
		if in.Action == "defer" {
			v.State = "needs_input"
			v.Issue = "deferred"
		}
		decision, e := recordDecision(r, tx, v, action, in.Reason)
		if e != nil {
			return id, nil, e
		}
		if e = saveResolution(r.Context(), tx, v); e != nil {
			return id, nil, e
		}
		if _, e = tx.Exec(r.Context(), `UPDATE kickoff.candidate SET content=$2,resolution=$3,decision_id=$4,semantic_suggestion=NULL,revision=revision+1 WHERE candidate_id=$1`, id, marsh(v.Content), marsh(v.Resolution), decision); e != nil {
			return id, nil, e
		}
		if editedConnection != nil {
			neighbors, err := sourceConnectionNeighborhood(r.Context(), tx, importID, []uuid.UUID{id}, nil)
			if err != nil {
				return id, nil, err
			}
			records, err := s.refreshSourceConnectionNeighborhood(r, tx, importID, append(editedConnection, neighbors...))
			if err != nil {
				return id, nil, err
			}
			if _, err = s.revalidateSourceConnections(r, tx, project, dep, records); err != nil {
				return id, nil, err
			}
		}
		if v.State == "suggested" && v.Generation == nil && textField(v.Content, "entity_type") == "device" {
			if e = s.refreshSourceOwnerConnections(r, tx, project, dep, v); e != nil {
				return id, nil, e
			}
		}
		if _, e = tx.Exec(r.Context(), `UPDATE kickoff.import_job SET review_revision=review_revision+1,revision=revision+1,updated_at=now() WHERE import_id=$1`, importID); e != nil {
			return id, nil, e
		}
		var raw json.RawMessage
		e = tx.QueryRow(r.Context(), candidateByIDSQL, id).Scan(&raw)
		return id, raw, e
	})
	if e != nil {
		return e
	}
	iam.JSON(w, 200, json.RawMessage(response))
	return nil
}

func (s *Service) resolveModelBatch(w http.ResponseWriter, r *http.Request) error {
	var in c.KickoffModelResolutionBatch
	if iam.Decode(r, &in) != nil || len(in.Items) == 0 || len(in.Items) > 200 || in.ModelRevisionId == uuid.Nil || strings.TrimSpace(in.Reason) == "" {
		return iam.Invalid
	}
	r.SetPathValue("importId", in.ImportId.String())
	_, project, dep, e := s.resource(r, "import_job", "import_id", "importId", "kickoff.review.approve")
	if e != nil {
		return e
	}
	ids := []uuid.UUID{}
	expected := map[uuid.UUID]int64{}
	for _, item := range in.Items {
		if item.CandidateId == uuid.Nil || item.ExpectedRevision < 1 || expected[item.CandidateId] != 0 {
			return iam.Invalid
		}
		ids = append(ids, item.CandidateId)
		expected[item.CandidateId] = item.ExpectedRevision
	}
	_, response, e := s.writeResponse(r, "resolve_model_batch", in, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		command := uuid.New()
		if _, _, e := s.lockReview(r, tx, in.ImportId); e != nil {
			return command, nil, e
		}
		if e := s.reviewIdle(r, tx, in.ImportId); e != nil {
			return command, nil, e
		}
		rows, e := tx.Query(r.Context(), `SELECT `+reviewColumns+` FROM kickoff.candidate WHERE import_id=$1 AND candidate_id=ANY($2::uuid[]) ORDER BY candidate_id FOR UPDATE`, in.ImportId, ids)
		if e != nil {
			return command, nil, e
		}
		vs := []reviewCandidate{}
		for rows.Next() {
			v, e := scanReview(rows)
			if e != nil {
				rows.Close()
				return command, nil, e
			}
			vs = append(vs, v)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return command, nil, e
		}
		if len(vs) != len(ids) {
			return command, nil, iam.Missing
		}
		for i := range vs {
			v := &vs[i]
			if v.Revision != expected[v.ID] || v.Committed || v.State == "superseded" || textField(v.Content, "entity_type") != "device" {
				return command, nil, iam.Conflict
			}
			resolution := map[string]any{}
			for k, val := range v.Resolution {
				resolution[k] = val
			}
			resolution["model_revision_id"] = in.ModelRevisionId.String()
			v.Resolution = resolution
		}
		if e = s.resolveCandidates(r.Context(), *iam.Current(r), project, dep, vs); e != nil {
			return command, nil, e
		}
		out := c.KickoffBatchResult{CommandId: command, Status: "succeeded", Items: []c.KickoffItemResult{}}
		for _, v := range vs {
			// Unknown/incompatible configurations cannot be silently applied to a subset.
			if !hasModelChoice(v, in.ModelRevisionId) {
				return command, nil, failure("MODEL_CONFIGURATION_INCOMPATIBLE")
			}
			decision, e := recordDecision(r, tx, v, "correct", in.Reason)
			if e != nil {
				return command, nil, e
			}
			if e = saveResolution(r.Context(), tx, v); e != nil {
				return command, nil, e
			}
			if _, e = tx.Exec(r.Context(), `UPDATE kickoff.candidate SET resolution=$2,decision_id=$3,semantic_suggestion=NULL,revision=revision+1 WHERE candidate_id=$1`, v.ID, marsh(v.Resolution), decision); e != nil {
				return command, nil, e
			}
			revision := int(v.Revision + 1)
			out.Items = append(out.Items, c.KickoffItemResult{ItemId: v.ID, Status: "succeeded", Revision: &revision})
		}
		if _, e = tx.Exec(r.Context(), `UPDATE kickoff.import_job SET review_revision=review_revision+1,revision=revision+1,updated_at=now() WHERE import_id=$1`, in.ImportId); e != nil {
			return command, nil, e
		}
		return command, marsh(out), nil
	})
	if e != nil {
		return e
	}
	iam.JSON(w, 200, json.RawMessage(response))
	return nil
}
