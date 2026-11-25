package lifecycle

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"

	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	h "keel/services/api/internal/platform/httpapi"
)

type professionalJobContext struct {
	TestID     uuid.UUID  `json:"test_id"`
	ActorID    uuid.UUID  `json:"actor_id"`
	Deployment *uuid.UUID `json:"deployment_id,omitempty"`
}

func professionalResultJobKey(id uuid.UUID) string { return "professional-result/" + id.String() }

func (s *Service) ensureProfessionalResultJob(ctx context.Context, p *iam.Principal, test h.LifecycleProfessionalTest) error {
	if test.RequestedBy == nil {
		return nil
	}
	_, err := s.Worker.Enqueue(ctx, *p.TenantID, *p.ProjectID, jobs.KindLifecycleSuite, professionalResultJobKey(test.Id),
		marsh(professionalJobContext{TestID: test.Id, ActorID: *test.RequestedBy, Deployment: p.DeploymentID}))
	return err
}

func (s *Service) runProfessionalResultJob(ctx context.Context, job jobs.Job, checkpoint func(json.RawMessage) error) error {
	var input professionalJobContext
	if err := json.Unmarshal(job.Payload, &input); err != nil {
		return err
	}
	p := iam.Principal{UserID: input.ActorID, ProjectID: &job.ProjectID, TenantID: &job.TenantID, DeploymentID: input.Deployment}
	test, done, err := readProfessionalTest(ctx, s.IAM.Pool, &p, input.TestID)
	if errors.Is(err, iam.Missing) {
		return nil
	}
	if err != nil || done {
		return err
	}
	if test.RequestedBy == nil || *test.RequestedBy != input.ActorID {
		return iam.Denied
	}
	if err = s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, job.ProjectID, p.DeploymentID, "validation.run", false); err != nil {
		return err
	}
	if err = s.refreshProfessionalTest(ctx, &p, &test); err != nil {
		return err
	}
	if test.State == "queued" || test.State == "running" {
		if err = checkpoint(marsh(map[string]string{"state": string(test.State)})); err != nil {
			return err
		}
		return jobs.ErrYield
	}
	return nil
}

func (s *Service) observeProfessionalTest(ctx context.Context, p *iam.Principal, test *h.LifecycleProfessionalTest) error {
	if test.RequestedBy == nil {
		// 早于后台结果导入的旧执行仍可收口。
		return s.refreshProfessionalTest(ctx, p, test)
	}
	var status, flowState string
	err := s.IAM.Pool.QueryRow(ctx, `SELECT status,coalesce(checkpoint->>'state','queued') FROM kickoff.job
 WHERE tenant_id=$1 AND project_id=$2 AND kind='lifecycle_suite' AND idempotency_key=$3`,
		p.TenantID, p.ProjectID, professionalResultJobKey(test.Id)).Scan(&status, &flowState)
	if err != nil {
		err = scopeError(err)
		if errors.Is(err, iam.Missing) {
			return s.ensureProfessionalResultJob(ctx, p, *test)
		}
		return err
	}
	test.ExecutionStatus = &flowState
	if status == "failed" || status == "cancelled" {
		test.State, test.Message = "insufficient_evidence", pointer("professional_result_import_failed")
		return nil
	}
	if status == "succeeded" {
		current, _, err := readProfessionalTest(ctx, s.IAM.Pool, p, test.Id)
		if err == nil {
			*test = current
		}
		return err
	}
	test.State = "running"
	if flowState == "queued" {
		test.State = "queued"
	}
	if flowState != "queued" && flowState != "running" {
		test.Message = pointer("professional_result_processing")
	}
	return nil
}
