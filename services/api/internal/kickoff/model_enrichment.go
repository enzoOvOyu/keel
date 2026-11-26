package kickoff

import (
	"context"
	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
)

type importModelTemplates interface {
	ImportModelTemplates(context.Context, iam.Principal, []uuid.UUID) (map[uuid.UUID]cm.CmdbModelRevision, error)
}

// Assembly templates refer to exact member revisions. Preview, demand checks
// and generation all need the published members to resolve external ports.
func loadAssemblyMembers(ctx context.Context, p iam.Principal, reader importModelTemplates, models map[uuid.UUID]cm.CmdbModelRevision) error {
	ids := []uuid.UUID{}
	seen := map[uuid.UUID]bool{}
	for _, model := range models {
		for _, member := range deref(model.AssemblyTemplates) {
			if id := deref(member.ModelRevisionId); id != uuid.Nil && models[id].ModelRevisionId == uuid.Nil && !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	children, err := reader.ImportModelTemplates(ctx, p, ids)
	if err != nil {
		return err
	}
	for id, model := range children {
		models[id] = model
	}
	return nil
}

func (s *Service) enrichModels(ctx context.Context, p iam.Principal, vs []reviewCandidate) error {
	ids := []uuid.UUID{}
	seen := map[uuid.UUID]bool{}
	for i := range vs {
		vs[i].Enrichment = nil
		if vs[i].TemplateModel != nil && !seen[*vs[i].TemplateModel] {
			seen[*vs[i].TemplateModel] = true
			ids = append(ids, *vs[i].TemplateModel)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	reader, ok := s.CMDB.(importModelTemplates)
	if !ok {
		return nil
	}
	models, e := reader.ImportModelTemplates(ctx, p, ids)
	if e != nil {
		return e
	}
	for i := range vs {
		v := &vs[i]
		if v.TemplateModel == nil {
			continue
		}
		if model, ok := models[*v.TemplateModel]; ok {
			v.Enrichment = marsh(map[string]any{"fact_state": "expected", "model_revision": model})
		}
	}
	return nil
}
