package kickoff

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	c "keel/services/api/internal/kickoffclient"
	"keel/services/api/internal/platform/database"
)

func readProjectMode(ctx context.Context, db database.DBTX, project uuid.UUID) (c.KickoffProjectMode, error) {
	out := c.KickoffProjectMode{ProjectId: project}
	err := db.QueryRow(ctx, `SELECT mode,selected_by,selected_at FROM kickoff.project_mode WHERE project_id=$1`, project).Scan(&out.Mode, &out.SelectedBy, &out.SelectedAt)
	if err == pgx.ErrNoRows {
		err = nil
	}
	return out, err
}

// 项目主键裁决并发选择；同模式重放不改选择人/时间，异模式永远不更新原记录。
func claimProjectMode(ctx context.Context, db database.DBTX, project, actor uuid.UUID, mode c.KickoffProjectModeValue) (c.KickoffProjectMode, error) {
	out := c.KickoffProjectMode{ProjectId: project}
	err := db.QueryRow(ctx, `INSERT INTO kickoff.project_mode(project_id,mode,selected_by) VALUES($1,$2,$3) ON CONFLICT(project_id) DO NOTHING RETURNING mode,selected_by,selected_at`, project, mode, actor).Scan(&out.Mode, &out.SelectedBy, &out.SelectedAt)
	if err == pgx.ErrNoRows {
		out, err = readProjectMode(ctx, db, project)
	}
	if err != nil {
		return out, err
	}
	if out.Mode == nil || *out.Mode != mode {
		return out, &iam.Failure{Status: 409, Code: "KICKOFF_MODE_CONFLICT", Message: "This project has already selected another kickoff mode. The selected mode cannot be changed."}
	}
	return out, nil
}

func (s *Service) projectMode(w http.ResponseWriter, r *http.Request) error {
	actor := iam.Current(r)
	if actor.ProjectID == nil {
		return &iam.Failure{Status: 400, Code: "PROJECT_REQUIRED", Message: "Select a project workspace"}
	}
	project := *actor.ProjectID
	permission := "kickoff.import.read"
	if r.Method == http.MethodPut {
		permission = "kickoff.import.create"
	}
	// 模式选择本身不能走资料写入口，否则会在选择交互式前错误锁定为资料模式。
	if err := s.Projects.CheckEngineeringScope(r.Context(), s.IAM.Pool, actor, project, nil, permission, r.Method == http.MethodPut); err != nil {
		return err
	}
	iam.EngineeringAudit(r, &project, nil)
	if r.Method == http.MethodGet {
		out, err := readProjectMode(r.Context(), s.IAM.Pool, project)
		if err != nil {
			return err
		}
		iam.JSON(w, 200, out)
		return nil
	}
	var in c.KickoffSelectProjectModeJSONBody
	if err := iam.Decode(r, &in); err != nil {
		return err
	}
	if in.Mode != "source_import" && in.Mode != "interactive_engineering" {
		return iam.Invalid
	}
	var out c.KickoffProjectMode
	err := s.IAM.Transaction(r, "kickoff.mode.select", project.String(), func(tx pgx.Tx) error {
		if err := s.Projects.CheckEngineeringScope(r.Context(), tx, actor, project, nil, permission, true); err != nil {
			return err
		}
		var err error
		out, err = claimProjectMode(r.Context(), tx, project, actor.UserID, in.Mode)
		if err == nil {
			iam.Audit(r, nil, map[string]any{"mode": in.Mode})
		}
		return err
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}
