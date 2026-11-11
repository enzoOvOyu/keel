package project

import (
	"context"
	"github.com/google/uuid"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
)

// CheckEngineeringScope 向其他领域发布作用域检查，不让调用方读取 Project 私有表。
// 写事务传入自身 tx，以共享锁保证归档不能与领域写入交错提交。
func (s *Service) CheckEngineeringScope(ctx context.Context, db database.DBTX, p *iam.Principal, project uuid.UUID, deployment *uuid.UUID, permission string, write bool) error {
	if p.ProjectID != nil && *p.ProjectID != project {
		return iam.Denied
	}
	if p.TenantID == nil || !s.IAM.AllowedWithDB(ctx, db, p.UserID, permission, p.TenantID, &project, deployment) {
		return iam.Denied
	}
	var state string
	query := `SELECT status FROM project.project WHERE tenant_id=$1 AND project_id=$2`
	if write {
		query += ` FOR SHARE`
	}
	if e := db.QueryRow(ctx, query, p.TenantID, project).Scan(&state); e != nil {
		return iam.Missing
	}
	if write && state == "archived" {
		return &iam.Failure{Status: 409, Code: "PROJECT_ARCHIVED", Message: "Archived projects are read-only"}
	}
	if deployment != nil {
		query = `SELECT status FROM project.deployment WHERE project_id=$1 AND deployment_id=$2`
		if write {
			query += ` FOR SHARE`
		}
		if e := db.QueryRow(ctx, query, project, deployment).Scan(&state); e != nil {
			return iam.Missing
		}
		if write && state == "archived" {
			return &iam.Failure{Status: 409, Code: "DEPLOYMENT_ARCHIVED", Message: "Archived deployments are read-only"}
		}
	}
	return nil
}
