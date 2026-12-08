package provision

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	h "keel/services/api/internal/platform/httpapi"
)

type registrationBatch struct {
	run      uuid.UUID
	commands map[uuid.UUID]baselineCommand
}
type implementationRegistration struct {
	baseline       *uuid.UUID
	attempt        int
	state, message string
}

func (s *Service) implementationRegistrations(ctx context.Context, run uuid.UUID) (map[uuid.UUID]implementationRegistration, error) {
	rows, err := s.IAM.Pool.Query(ctx, `SELECT target_id,baseline_id,attempt,state,message FROM provision.implementation_registration WHERE run_id=$1`, run)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	results := map[uuid.UUID]implementationRegistration{}
	for rows.Next() {
		var target uuid.UUID
		var reg implementationRegistration
		if err = rows.Scan(&target, &reg.baseline, &reg.attempt, &reg.state, &reg.message); err != nil {
			return nil, err
		}
		results[target] = reg
	}
	return results, rows.Err()
}

func registrationDisposition(record *h.ProvisionBaselineRecord) (string, string) {
	switch record.State {
	case "pending":
		return "collecting", ""
	case "failed":
		return "failed", value(record.Message)
	}
	if record.ObservationBatchId == nil {
		return "recording", ""
	}
	if record.State == "mismatch" {
		keys := make([]string, 0, len(record.Differences))
		for k := range record.Differences {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		return "mismatch", strings.Join(keys, "、")
	}
	if record.ProbeIssues != nil {
		var gaps []string
		for key, message := range *record.ProbeIssues {
			if strings.HasPrefix(key, "ip ") || strings.HasPrefix(key, "network.") {
				gaps = append(gaps, key+" · "+message)
			}
		}
		if len(gaps) > 0 {
			slices.Sort(gaps)
			return "partial", strings.Join(gaps, "；")
		}
	}
	optional := 0
	if record.Observations != nil {
		unresolved := 0
		for _, item := range *record.Observations {
			if item.Status != "accepted" {
				if strings.HasPrefix(item.ItemId, "hardware/") {
					optional++
					continue
				}
				unresolved++
			}
		}
		if unresolved > 0 {
			return "partial", fmt.Sprintf("%d 项观察尚未获 CMDB 接受", unresolved)
		}
	}
	if record.State == "recorded" && record.ObservationIds != nil && len(*record.ObservationIds) > 0 {
		if optional > 0 {
			return "recorded", fmt.Sprintf("%d 项附加硬件观察待处理", optional)
		}
		return "recorded", ""
	}
	return "partial", "尚未取得完整的软件事实回执"
}

func (s *Service) saveRegistration(ctx context.Context, run, target uuid.UUID, state, message string, release bool) error {
	return pgx.BeginFunc(ctx, s.IAM.Pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO provision.implementation_registration(run_id,target_id,state,message) VALUES($1,$2,$3,$4)
			ON CONFLICT(run_id,target_id) DO UPDATE SET state=excluded.state,message=excluded.message`, run, target, state, message); err != nil {
			return err
		}
		if release {
			_, err := tx.Exec(ctx, `DELETE FROM provision.implementation_active_host l USING provision.install_target t WHERE t.target_id=$2 AND l.asset_id=t.asset_id AND l.run_id=$1`, run, target)
			return err
		}
		return nil
	})
}

func (s *Service) registerImplementationEvidence(ctx context.Context, actor iam.Principal, run uuid.UUID, finalAttempt bool) error {
	ctx = iam.WithEngineeringAudit(iam.WithPrincipal(ctx, &actor), actor.ProjectID, actor.DeploymentID)
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://keel.internal/api/v1/provision/implementation-runs/"+run.String(), nil)
	if err != nil {
		return err
	}
	r.Header.Set("X-Request-ID", "provision-implementation-evidence:"+run.String())
	var batch uuid.UUID
	var rt executionRuntime
	var hosts []frozenExecutionNode
	if err = s.IAM.Pool.QueryRow(ctx, `SELECT b.batch_id,x.runtime,x.nodes`+implementationRunScope+` AND x.run_id=$4`, actor.TenantID, actor.ProjectID, actor.DeploymentID, run).Scan(&batch, &rt, &hosts); err != nil {
		return err
	}
	known, err := s.implementationRegistrations(ctx, run)
	if err != nil {
		return err
	}
	selected := map[uuid.UUID]bool{}
	for _, m := range rt.Members {
		if m.State == "completed" {
			selected[m.Target] = true
		}
	}
	addresses := make(map[uuid.UUID]string, len(rt.Members))
	for _, member := range rt.Members {
		addresses[member.Target] = member.Host
	}

	commands := map[uuid.UUID]baselineCommand{}
	var collect []uuid.UUID
	attempts := map[uuid.UUID]int{}
	for _, host := range hosts {
		t := host.Input.Target
		if !selected[t] {
			continue
		}
		g := known[t]
		if g.baseline != nil || g.state == "failed" {
			continue
		}
		commands[t] = host.Input.Baseline
		if address := addresses[t]; address != "" {
			command := commands[t]
			command.Host = address
			commands[t] = command
		}
		collect = append(collect, t)
		attempts[t] = max(1, g.attempt)
	}
	if len(collect) > 0 {
		in := h.ProvisionBaselineBatchStart{CredentialRef: rt.Credential, Username: commands[collect[0]].Options.Username, TargetIds: collect}
		var receipt h.ProvisionBaselineBatchReceipt
		err = s.enqueueBatchBaseline(r, &actor, batch, "implementation/"+run.String()+"/"+fingerprintJSON(attempts), in, &registrationBatch{run, commands}, &receipt)
		if err == nil {
			return jobs.ErrYield
		}
		var failure *iam.Failure
		if !errors.As(err, &failure) || failure.Status >= 500 {
			return err
		}
		if failure.Code == "BASELINE_COLLECTION_ACTIVE" {
			return jobs.ErrYield
		}
		for _, id := range collect {
			if saveErr := s.saveRegistration(ctx, run, id, "failed", failure.Message, true); saveErr != nil {
				return saveErr
			}
		}
	}
	pending := false
	for _, host := range hosts {
		t := host.Input.Target
		g := known[t]
		if !selected[t] || g.baseline == nil || g.state == "recorded" {
			continue
		}
		entry, err := readBaseline(r, s.IAM.Pool, &actor, *g.baseline, "")
		if err != nil {
			return err
		}
		state, message := registrationDisposition(&entry.Record)
		if state == "collecting" {
			var stalled bool
			if err = s.IAM.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM kickoff.job WHERE job_id=$1 AND status IN('failed','cancelled'))`, entry.Record.CollectionId).Scan(&stalled); err != nil {
				return err
			}
			if !stalled {
				pending = true
				continue
			}
			state, message = "failed", "回采任务已结束，未收到本机证据"
			if _, err = s.IAM.Pool.Exec(ctx, `UPDATE provision.baseline_run SET result=result||jsonb_build_object('state','failed','message',$2::text) WHERE baseline_id=$1 AND result->>'state'='pending'`, g.baseline, message); err != nil {
				return err
			}
			if err = s.saveRegistration(ctx, run, t, state, message, true); err != nil {
				return err
			}
			continue
		}
		if entry.Record.State != "failed" {
			err = s.persistBaselineFacts(r, &actor, *g.baseline, &entry.Record)
			if err != nil {
				var failure *iam.Failure
				if !errors.As(err, &failure) || failure.Status >= 500 {
					state = "recording"
					if finalAttempt {
						state = "failed"
					}
					if saveErr := s.saveRegistration(ctx, run, t, state, "CMDB 登记暂时失败，原始回采已保留", true); saveErr != nil {
						return saveErr
					}
					if !finalAttempt {
						return err
					}
					continue
				}
				state, message = "failed", failure.Message
				if failure.Status == http.StatusForbidden {
					state = "approval_required"
					message = "现场已回采，等待有登记权限的用户确认"
				}
			} else {
				state, message = registrationDisposition(&entry.Record)
			}
		}
		if err = s.saveRegistration(ctx, run, t, state, message, true); err != nil {
			return err
		}
	}
	if pending {
		return jobs.ErrYield
	}
	return nil
}
