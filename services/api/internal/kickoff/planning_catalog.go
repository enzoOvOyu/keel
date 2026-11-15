package kickoff

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/google/uuid"
	"io"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/planning"
	c "keel/services/api/internal/kickoffclient"
	"sort"
)

func (s *Service) planningModelTypes(ctx context.Context, p iam.Principal, ids []uuid.UUID) (planning.ModelKinds, error) {
	reader, ok := s.CMDB.(interface {
		ImportModelTypes(context.Context, iam.Principal, []uuid.UUID) (map[uuid.UUID]cm.CmdbModelType, error)
	})
	if !ok {
		return nil, iam.Unavailable
	}
	return reader.ImportModelTypes(ctx, p, ids)
}

type planningModelsSnapshot struct {
	Input  c.KickoffInteractiveInput          `json:"input"`
	Models map[uuid.UUID]cm.CmdbModelRevision `json:"models"`
	Cables []cm.CmdbModelRevision             `json:"cable_model_revisions"`
}

func (s *Service) readPlanningModels(ctx context.Context, p iam.Principal, plan, generation uuid.UUID) (planningModelsSnapshot, error) {
	var result planningModelsSnapshot
	var key, checksum string
	err := s.IAM.Pool.QueryRow(ctx, `SELECT d.object_key,d.checksum FROM kickoff.planning_run g JOIN kickoff.source_document d USING(source_document_id) WHERE g.generation_id=$1 AND g.plan_id=$2 AND d.tenant_id=$3 AND d.project_id=$4 AND g.state='succeeded'`, generation, plan, p.TenantID, p.ProjectID).Scan(&key, &checksum)
	if err != nil {
		return result, err
	}
	store, err := s.Store(ctx)
	if err != nil {
		return result, err
	}
	body, err := store.Get(ctx, key)
	if err != nil {
		return result, err
	}
	defer body.Close()
	raw, err := io.ReadAll(body)
	if err != nil {
		return result, err
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != checksum {
		return result, fmt.Errorf("PLANNING_SNAPSHOT_CHECKSUM_MISMATCH")
	}
	err = json.Unmarshal(raw, &result)
	return result, err
}

func uniquePlanningModels(models []cm.CmdbModelRevision) []cm.CmdbModelRevision {
	byID := make(map[uuid.UUID]cm.CmdbModelRevision, len(models))
	for _, m := range models {
		byID[m.ModelRevisionId] = m
	}
	out := make([]cm.CmdbModelRevision, 0, len(byID))
	for _, m := range byID {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ModelRevisionId.String() < out[j].ModelRevisionId.String() })
	return out
}
