package iam

import (
	"context"
	"github.com/google/uuid"
	"keel/services/api/internal/platform/database"
)

// EngineeringGrant 是发布给领域查询的显式项目授权；平台身份不自动扩展工程权限。
type EngineeringGrant struct {
	ProjectID    uuid.UUID  `json:"project_id"`
	DeploymentID *uuid.UUID `json:"deployment_id"`
}

func (s *Service) EngineeringGrants(ctx context.Context, p *Principal, permission string) ([]EngineeringGrant, error) {
	return s.EngineeringGrantsWithDB(ctx, s.Pool, p, permission)
}
func (s *Service) EngineeringGrantsWithDB(ctx context.Context, db database.DBTX, p *Principal, permission string) ([]EngineeringGrant, error) {
	grants := []EngineeringGrant{}
	if p.TenantID == nil {
		return grants, Denied
	}
	rows, e := db.Query(ctx, `SELECT DISTINCT b.project_id,b.deployment_id FROM iam.role_binding b
 JOIN iam.role r USING(role_id) JOIN iam.role_permission rp USING(role_id)
 JOIN iam.membership tm ON tm.user_id=b.user_id AND tm.tenant_id=b.tenant_id
 JOIN iam.tenant t ON t.tenant_id=b.tenant_id JOIN iam.app_user u ON u.user_id=b.user_id
 JOIN project.project pr ON pr.project_id=b.project_id AND pr.tenant_id=b.tenant_id
 JOIN project.member m ON m.project_id=b.project_id AND m.user_id=b.user_id
 WHERE b.user_id=$1 AND b.tenant_id=$2 AND rp.permission_code=$3 AND r.scope IN('project','deployment')
 AND t.status='active' AND u.status='active' AND m.status='active' ORDER BY b.project_id,b.deployment_id`, p.UserID, p.TenantID, permission)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	for rows.Next() {
		var g EngineeringGrant
		if e = rows.Scan(&g.ProjectID, &g.DeploymentID); e != nil {
			return nil, e
		}
		if p.ProjectID != nil {
			if g.ProjectID != *p.ProjectID {
				continue
			}
			if p.DeploymentID != nil {
				if g.DeploymentID != nil && *g.DeploymentID != *p.DeploymentID {
					continue
				}
				g.DeploymentID = p.DeploymentID
			}
		}
		grants = append(grants, g)
	}
	return grants, rows.Err()
}

func (s *Service) TenantGrant(ctx context.Context, p *Principal, permission string) (bool, error) {
	return s.TenantGrantWithDB(ctx, s.Pool, p, permission)
}
func (s *Service) TenantGrantWithDB(ctx context.Context, db database.DBTX, p *Principal, permission string) (bool, error) {
	var yes bool
	e := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam.role_binding b JOIN iam.role r USING(role_id)
 JOIN iam.role_permission rp USING(role_id) JOIN iam.membership m ON m.tenant_id=b.tenant_id AND m.user_id=b.user_id
 JOIN iam.tenant t ON t.tenant_id=b.tenant_id WHERE b.user_id=$1 AND b.tenant_id=$2
 AND b.project_id IS NULL AND r.scope='tenant' AND rp.permission_code=$3 AND t.status='active')`, p.UserID, p.TenantID, permission).Scan(&yes)
	return yes, e
}

func (s *Service) SessionEngineering(ctx context.Context, p *Principal) (*uuid.UUID, *uuid.UUID, error) {
	return s.SessionEngineeringWithDB(ctx, s.Pool, p)
}
func (s *Service) SessionEngineeringWithDB(ctx context.Context, db database.DBTX, p *Principal) (*uuid.UUID, *uuid.UUID, error) {
	if p.ProjectID != nil {
		return p.ProjectID, p.DeploymentID, nil
	}
	var project, deployment *uuid.UUID
	e := db.QueryRow(ctx, `SELECT project_id,deployment_id FROM iam.session WHERE session_id=$1 AND user_id=$2 AND (tenant_id=$3 OR tenant_id IS NULL)`, p.SessionID, p.UserID, p.TenantID).Scan(&project, &deployment)
	return project, deployment, e
}

func (s *Service) ActiveTenantMember(ctx context.Context, p *Principal) (bool, error) {
	return s.ActiveTenantMemberWithDB(ctx, s.Pool, p)
}
func (s *Service) ActiveTenantMemberWithDB(ctx context.Context, db database.DBTX, p *Principal) (bool, error) {
	if p.TenantID == nil {
		return false, nil
	}
	var yes bool
	e := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM iam.membership m JOIN iam.tenant t USING(tenant_id) JOIN iam.app_user u USING(user_id) WHERE m.tenant_id=$1 AND m.user_id=$2 AND t.status='active' AND u.status='active')`, p.TenantID, p.UserID).Scan(&yes)
	return yes, e
}
