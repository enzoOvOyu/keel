package iam

import (
	"context"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/platform/database"
)

// Existing ownership is internal: accounts never need a tenant chooser to enter projects.
func accountWorkspace(ctx context.Context, db database.DBTX, user uuid.UUID) (*uuid.UUID, error) {
	var id uuid.UUID
	e := db.QueryRow(ctx, `SELECT t.tenant_id FROM iam.membership m JOIN iam.tenant t USING(tenant_id)
 WHERE m.user_id=$1 AND t.status='active'
 ORDER BY EXISTS(SELECT 1 FROM iam.role_binding b JOIN iam.role_permission rp USING(role_id) WHERE b.user_id=$1 AND b.tenant_id=t.tenant_id AND b.project_id IS NULL AND rp.permission_code='project.create') DESC,
 EXISTS(SELECT 1 FROM project.project p WHERE p.tenant_id=t.tenant_id AND p.owner_user_id=$1 AND p.status<>'archived') DESC,t.created_at,t.tenant_id LIMIT 1`, user).Scan(&id)
	if e == pgx.ErrNoRows {
		return nil, nil
	}
	if e != nil {
		return nil, e
	}
	return &id, nil
}
