package kickoff

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	c "keel/services/api/internal/kickoffclient"
)

// Refresh deterministic plans and apply an optional explicit group decision.
func (s *Service) reconcileImport(w http.ResponseWriter, r *http.Request) error {
	var in c.KickoffReconcileRequest
	if iam.Decode(r, &in) != nil || in.ExpectedReviewRevision < 1 {
		return iam.Invalid
	}
	if (in.EndpointOwner != nil && in.KeepConnection != nil) ||
		(in.Cursor != nil && (in.EndpointOwner != nil || in.KeepConnection != nil)) {
		return iam.Invalid
	}
	id, project, dep, e := s.resource(r, "import_job", "import_id", "importId", "kickoff.review.approve")
	if e != nil {
		return e
	}
	if s.CMDB == nil {
		return iam.Unavailable
	}
	q := r.URL.Query()
	q.Set("limit", "200")
	if in.Cursor != nil {
		q.Set("cursor", *in.Cursor)
	}
	r.URL.RawQuery = q.Encode()
	after, _, finger, e := pageCursor(r)
	if e != nil {
		return e
	}
	afterID := uuid.Nil
	relationships := false
	if after != "" {
		var value string
		value, relationships = strings.CutPrefix(after, "relations:")
		afterID, e = uuid.Parse(value)
		if e != nil {
			return iam.Invalid
		}
	}
	_, response, e := s.writeResponse(r, "reconcile", map[string]any{"import_id": id, "input": in}, func(tx pgx.Tx) (uuid.UUID, json.RawMessage, error) {
		command := uuid.New()
		if _, _, e := s.lockReview(r, tx, id); e != nil {
			return command, nil, e
		}
		if e := s.reviewIdle(r, tx, id); e != nil {
			return command, nil, e
		}
		var revision int64
		if e := tx.QueryRow(r.Context(), `SELECT review_revision FROM kickoff.import_job WHERE import_id=$1`, id).Scan(&revision); e != nil {
			return command, nil, e
		}
		if revision != in.ExpectedReviewRevision {
			return command, nil, iam.Conflict
		}
		if in.EndpointOwner != nil || in.KeepConnection != nil {
			result, e := s.applyConnectionReview(r, tx, id, project, dep, command, in)
			return command, marsh(result), e
		}
		refreshed := false
		if after == "" {
			if refreshed, e = prepareSourceConnectionEvidence(r.Context(), tx, id); e != nil {
				return command, nil, e
			}
		}
		rows, e := tx.Query(r.Context(), `SELECT `+reviewColumns+` FROM kickoff.candidate WHERE import_id=$1
 AND ((content->>'entity_type'<>'device'),candidate_id)>($3,$2) AND review_state IN('suggested','needs_input') AND issue_type<>'deferred' AND committed_at IS NULL
 AND content->>'entity_type' IN('device','physical_connection','rack_placement','port','interface','component')
 ORDER BY (content->>'entity_type'<>'device'),candidate_id LIMIT 201 FOR UPDATE`, id, afterID, relationships)
		if e != nil {
			return command, nil, e
		}
		vs := []reviewCandidate{}
		for rows.Next() {
			v, err := scanReview(rows)
			if err != nil {
				rows.Close()
				return command, nil, err
			}
			vs = append(vs, v)
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return command, nil, e
		}
		more := len(vs) > 200
		if more {
			vs = vs[:200]
		}
		if len(vs) > 0 && textField(vs[0].Content, "entity_type") == "device" {
			boundary := slices.IndexFunc(vs, func(v reviewCandidate) bool { return textField(v.Content, "entity_type") != "device" })
			if boundary > 0 {
				vs, more = vs[:boundary], true
			}
		}
		if len(vs) > 0 {
			if e = s.resolveCandidates(r.Context(), *iam.Current(r), project, dep, vs); e != nil {
				return command, nil, e
			}
		}
		ready := 0
		for _, v := range vs {
			if e = saveResolution(r.Context(), tx, v); e != nil {
				return command, nil, e
			}
			if _, e = tx.Exec(r.Context(), `UPDATE kickoff.candidate SET revision=revision+1,semantic_suggestion=NULL WHERE candidate_id=$1`, v.ID); e != nil {
				return command, nil, e
			}
			if v.State == "suggested" {
				ready++
			}
		}
		if refreshed || len(vs) > 0 {
			if e = tx.QueryRow(r.Context(), `UPDATE kickoff.import_job SET review_revision=review_revision+1,revision=revision+1,updated_at=now() WHERE import_id=$1 RETURNING review_revision`, id).Scan(&revision); e != nil {
				return command, nil, e
			}
		}
		var next *string
		if more {
			cursor := vs[len(vs)-1].ID.String()
			if textField(vs[0].Content, "entity_type") != "device" {
				cursor = "relations:" + cursor
			}
			v := base64.RawURLEncoding.EncodeToString([]byte(finger + ":" + cursor))
			next = &v
		}
		return command, marsh(map[string]any{"command_id": command, "processed": len(vs), "ready": ready, "needs_input": len(vs) - ready, "next_cursor": next, "review_revision": revision}), nil
	})
	if e != nil {
		return e
	}
	iam.JSON(w, 200, json.RawMessage(response))
	return nil
}
