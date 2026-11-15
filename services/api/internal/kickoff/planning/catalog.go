package planning

import (
	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
)

// ModelKinds is CMDB-owned classification keyed by exact Revision ID.
// It is query context, not a second model specification or a persisted field.
type ModelKinds map[uuid.UUID]cm.CmdbModelType

func modelKind(m cm.CmdbModelRevision, kinds ModelKinds) cm.CmdbModelType {
	return kinds[m.ModelRevisionId]
}
