package provision

import (
	"context"
	_ "embed"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
)

const collectorVersion = "provision.baseline.v1"

//go:embed baseline_collector.py
var baselineCollector string

type executionFlows interface {
	SubmitScriptBatch(context.Context, iam.Principal, string, string, f.ScriptBatchSubmit) (f.ScriptBatchSummary, error)
	ReadScriptBatch(context.Context, iam.Principal, uuid.UUID, string, int) (f.ScriptBatchDetail, error)
}

type DiscoveryGPU struct {
	UUID   string `json:"uuid"`
	PCIBDF string `json:"pci_bdf"`
	Name   string `json:"name"`
}

type DiscoveryResult struct {
	BootID       string            `json:"boot_id"`
	Serial       string            `json:"serial_number"`
	Manufacturer string            `json:"manufacturer"`
	Software     map[string]string `json:"software"`
	GPU          []DiscoveryGPU    `json:"gpu"`
}

type BaselineFacts struct {
	AssetID    uuid.UUID
	FlowID     uuid.UUID
	BaselineID uuid.UUID
	ObservedAt time.Time
	Discovery  DiscoveryResult
}

type baselineCommand struct {
	Host    string                   `json:"host"`
	Options h.ProvisionBaselineStart `json:"options"`
}

func freshBaseline(id uuid.UUID) h.ProvisionBaselineRecord {
	return h.ProvisionBaselineRecord{BaselineId: id, State: "pending", Actual: map[string]string{}, Differences: map[string]string{}}
}

type baselineState struct {
	Record          h.ProvisionBaselineRecord
	AssetID         uuid.UUID
	Config          InstallConfig
	Command         baselineCommand
	ReadyBy         uuid.UUID
	InstalledSerial string
	InstalledAt     time.Time
	Discovery       *DiscoveryResult
}

func readBaseline(r *http.Request, db queryRow, p *iam.Principal, id uuid.UUID, lock string) (out baselineState, err error) {
	var raw, dispatch, config, discovery json.RawMessage
	err = db.QueryRow(r.Context(), `SELECT x.result,x.dispatch,t.asset_id,t.config,t.installed_serial,t.installed_at,x.created_by,x.discovery
	 FROM provision.baseline_run x JOIN provision.install_target t USING(target_id) JOIN provision.install_batch b USING(batch_id)
	 JOIN provision.install_manifest m USING(manifest_id) WHERE `+scopedManifest+` AND x.baseline_id=$4`+lock,
		p.TenantID, p.ProjectID, p.DeploymentID, id).Scan(&raw, &dispatch, &out.AssetID, &config, &out.InstalledSerial, &out.InstalledAt, &out.ReadyBy, &discovery)
	if err != nil {
		return out, visibleRowError(err)
	}
	for _, entry := range []struct {
		raw json.RawMessage
		out any
	}{{raw, &out.Record}, {dispatch, &out.Command}, {config, &out.Config}} {
		if err = json.Unmarshal(entry.raw, entry.out); err != nil {
			return out, err
		}
	}
	if discovery != nil {
		err = json.Unmarshal(discovery, &out.Discovery)
	}
	return
}

func (s *Service) startBaseline(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.execute")
	if err != nil {
		return err
	}
	if s.Flows == nil {
		return iam.Unavailable
	}
	target, err := iam.ID(r, "target_id")
	if err != nil {
		return err
	}
	key, err := requestKey(r)
	if err != nil {
		return err
	}
	var in h.ProvisionBaselineStart
	if err = iam.Decode(r, &in); err != nil {
		return err
	}
	in.Username = strings.TrimSpace(in.Username)
	if in.Username == "" || strings.TrimSpace(in.CredentialRef) == "" || (in.Port != nil && (*in.Port < 1 || *in.Port > 65535)) {
		return iam.Invalid
	}
	row, err := readTarget(r, s.IAM.Pool, p, target, "")
	if err != nil {
		return err
	}
	if row.Target.State != "installed" || row.ReportAddress == nil || row.InstalledSerial == nil {
		return businessFailure(409, "INSTALL_FIRST_BOOT_REQUIRED", "Collect the baseline after an authenticated first-boot report")
	}
	id := uuid.NewSHA1(target, []byte(p.UserID.String()+":"+key))
	hash := fingerprintJSON(in)
	record := freshBaseline(id)
	req := baselineCommand{Host: *row.ReportAddress, Options: in}
	raw, _ := json.Marshal(record)
	dispatch, _ := json.Marshal(req)
	err = s.IAM.Transaction(r, "provision.baseline.request", id.String(), func(tx pgx.Tx) error {
		if err := s.Projects.CheckEngineeringScope(r.Context(), tx, p, *p.ProjectID, p.DeploymentID, "provision.execute", true); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `INSERT INTO provision.baseline_run(baseline_id,target_id,created_by,request_hash,dispatch,result)
		  VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT(baseline_id) DO NOTHING`, id, target, p.UserID, hash, dispatch, raw); err != nil {
			return err
		}
		var old string
		if err := tx.QueryRow(r.Context(), `SELECT request_hash,result FROM provision.baseline_run WHERE baseline_id=$1`, id).Scan(&old, &raw); err != nil {
			return err
		}
		if old != hash {
			return iam.Conflict
		}
		return json.Unmarshal(raw, &record)
	})
	if err != nil {
		return err
	}
	if record.FlowBatchId == nil && record.State == "pending" {
		record, err = s.dispatchBaseline(r, p, id, row.Target.AssetId, req)
		if err != nil {
			return err
		}
	}
	iam.JSON(w, 202, record)
	return nil
}

func (s *Service) dispatchBaseline(r *http.Request, p *iam.Principal, id, asset uuid.UUID, request baselineCommand) (h.ProvisionBaselineRecord, error) {
	out := freshBaseline(id)
	ref := "provision/baselines/" + id.String()
	schema := collectorVersion
	summary, err := s.Flows.SubmitScriptBatch(r.Context(), *p, "provision", "provision-baseline:"+id.String(), f.ScriptBatchSubmit{
		Name: "Provision baseline", BusinessRef: &ref, CredentialRef: request.Options.CredentialRef, ResultSchemaVersion: &schema,
		Script:  f.ScriptBatchScript{Language: "python", Content: &baselineCollector},
		Targets: []f.ScriptBatchNode{{AssetId: asset, Host: request.Host, Username: request.Options.Username, Port: request.Options.Port}},
	})
	if err != nil {
		return out, err
	}
	out.FlowBatchId = &summary.BatchId
	if summary.DispatchState == "failed" {
		out.State = "failed"
		out.Message = nonempty("Flows was unable to start baseline collection")
	}
	raw, _ := json.Marshal(out)
	err = s.IAM.Pool.QueryRow(r.Context(), `UPDATE provision.baseline_run SET result=CASE WHEN result->>'flow_batch_id' IS NULL THEN $2 ELSE result END
	 WHERE baseline_id=$1 RETURNING result`, id, raw).Scan(&raw)
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	return out, err
}

func (s *Service) reconcileBaseline(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.execute")
	if err != nil {
		return err
	}
	if s.Flows == nil {
		return iam.Unavailable
	}
	id, err := iam.ID(r, "baseline_id")
	if err != nil {
		return err
	}
	run, err := readBaseline(r, s.IAM.Pool, p, id, "")
	if err != nil {
		return err
	}
	if run.Record.State != "pending" {
		iam.JSON(w, 200, run.Record)
		return nil
	}
	if run.Record.FlowBatchId == nil {
		if run.ReadyBy != p.UserID {
			return businessFailure(409, "BASELINE_DISPATCH_NOT_CONFIRMED", "The original requester must resume the unconfirmed dispatch")
		}
		run.Record, err = s.dispatchBaseline(r, p, id, run.AssetID, run.Command)
		if err != nil {
			return err
		}
	}
	if run.Record.State != "pending" || run.Record.FlowBatchId == nil {
		iam.JSON(w, 200, run.Record)
		return nil
	}
	detail, err := s.Flows.ReadScriptBatch(r.Context(), *p, *run.Record.FlowBatchId, "", 50)
	if err != nil {
		return err
	}
	out := run.Record
	var discovery *DiscoveryResult
	if detail.Progress != nil {
		for _, item := range detail.Progress.Items {
			if item.TargetId != run.AssetID.String() || !item.Completed {
				continue
			}
			if item.Status != "success" || item.ScriptOutput == nil || item.ScriptOutput.SchemaVersion != collectorVersion {
				out.State = "failed"
				out.Message = nonempty("The device baseline collection failed or returned no compatible result")
				break
			}
			raw, err := json.Marshal(item.ScriptOutput.Data)
			if err != nil {
				return err
			}
			var collected DiscoveryResult
			if err = json.Unmarshal(raw, &collected); err != nil {
				return err
			}
			out, err = evaluateBaseline(run, collected, item.EndedAt)
			if err != nil {
				return err
			}
			discovery = &collected
			break
		}
	}
	if out.State == "pending" && (detail.Summary.DispatchState == "failed" ||
		(detail.Summary.Runtime != nil && (detail.Summary.Runtime.Status == "failed" || detail.Summary.Runtime.Status == "cancelled"))) {
		out.State = "failed"
		out.Message = nonempty("The Flows execution ended without a successful device result")
	}
	if out.State == "pending" {
		iam.JSON(w, 200, out)
		return nil
	}
	raw, _ := json.Marshal(out)
	var collected json.RawMessage
	if discovery != nil {
		collected, _ = json.Marshal(discovery)
	}
	err = s.IAM.Transaction(r, "provision.baseline.reconcile", id.String(), func(tx pgx.Tx) error {
		if err := s.Projects.CheckEngineeringScope(r.Context(), tx, p, *p.ProjectID, p.DeploymentID, "provision.execute", true); err != nil {
			return err
		}
		return tx.QueryRow(r.Context(), `UPDATE provision.baseline_run SET
		 result=CASE WHEN result->>'state'='pending' THEN $2 ELSE result END,
		 discovery=CASE WHEN result->>'state'='pending' THEN $3 ELSE discovery END,
		 collected_at=CASE WHEN result->>'state'='pending' THEN $4 ELSE collected_at END
		 WHERE baseline_id=$1 RETURNING result`, id, raw, collected, out.CollectedAt).Scan(&raw)
	})
	if err != nil {
		return err
	}
	if err = json.Unmarshal(raw, &out); err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}

func evaluateBaseline(run baselineState, collected DiscoveryResult, endedAt *time.Time) (h.ProvisionBaselineRecord, error) {
	out := run.Record
	if endedAt == nil || endedAt.Before(run.InstalledAt) || endedAt.After(time.Now().Add(time.Second)) {
		return out, businessFailure(409, "BASELINE_TIMESTAMP_INVALID", "The execution result timestamp is outside this installation")
	}
	ts := endedAt.UTC().Truncate(time.Microsecond)
	out.CollectedAt = &ts
	if strings.TrimSpace(collected.Serial) == "" || !strings.EqualFold(strings.TrimSpace(collected.Serial), strings.TrimSpace(run.InstalledSerial)) {
		out.State = "failed"
		out.Message = nonempty("The SSH target serial did not match the first-boot identity")
		return out, nil
	}
	out.Actual = collected.Software
	if out.Actual == nil {
		out.Actual = map[string]string{}
	}
	out.Differences = map[string]string{}
	for _, family := range []string{"os", "kernel"} {
		if strings.TrimSpace(out.Actual[family]) == "" {
			out.Differences[family] = "not_observed"
		}
	}
	for family, wanted := range run.Config.Profile.Baseline {
		if value := out.Actual[family]; value == "" {
			out.Differences[family] = "not_observed"
		} else if value != wanted {
			out.Differences[family] = value
		}
	}
	if len(out.Differences) > 0 {
		out.State = "mismatch"
	} else {
		out.State = "passed"
	}
	return out, nil
}

func (s *Service) recordBaselineFacts(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.approve")
	if err != nil {
		return err
	}
	id, err := iam.ID(r, "baseline_id")
	if err != nil {
		return err
	}
	run, err := readBaseline(r, s.IAM.Pool, p, id, "")
	if err != nil {
		return err
	}
	out := run.Record
	if out.State == "recorded" {
		iam.JSON(w, 200, out)
		return nil
	}
	if out.State != "passed" || run.Discovery == nil || out.CollectedAt == nil || out.FlowBatchId == nil {
		return businessFailure(409, "BASELINE_NOT_VERIFIED", "A matching baseline with actual collector evidence is required")
	}
	if s.CommitBaselineFacts == nil {
		return iam.Unavailable
	}
	receipt, err := s.CommitBaselineFacts(r.Context(), *p, BaselineFacts{AssetID: run.AssetID, BaselineID: id, FlowID: *out.FlowBatchId, ObservedAt: *out.CollectedAt, Discovery: *run.Discovery})
	if err != nil {
		return err
	}
	out.ObservationBatchId = &receipt.BatchId
	var ids []uuid.UUID
	var dispositions []h.ProvisionObservationDisposition
	allSoftware := true
	nSoftware := 0
	for _, item := range receipt.Items {
		dispositions = append(dispositions, h.ProvisionObservationDisposition{ItemId: item.ItemId, Status: string(item.Status), Message: item.Message, ObservationId: item.ObservationId})
		if strings.HasPrefix(item.ItemId, "software/") {
			nSoftware++
			if item.Status == "accepted" && item.ObservationId != nil {
				ids = append(ids, *item.ObservationId)
			} else {
				allSoftware = false
			}
		}
	}
	out.Observations = &dispositions
	if nSoftware > 0 && allSoftware {
		out.ObservationIds = &ids
		out.State = "recorded"
	}
	raw, _ := json.Marshal(out)
	err = s.IAM.Transaction(r, "provision.baseline.record", id.String(), func(tx pgx.Tx) error {
		if err := s.Projects.CheckEngineeringScope(r.Context(), tx, p, *p.ProjectID, p.DeploymentID, "provision.approve", true); err != nil {
			return err
		}
		return tx.QueryRow(r.Context(), `UPDATE provision.baseline_run SET result=CASE WHEN result->>'state'='passed' THEN $2 ELSE result END
		 WHERE baseline_id=$1 RETURNING result`, id, raw).Scan(&raw)
	})
	if err != nil {
		return err
	}
	if err = json.Unmarshal(raw, &out); err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}
