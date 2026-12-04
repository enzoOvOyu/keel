package provision

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/flowsclient"
	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
)

const collectorVersion = "provision.baseline.v1"

//go:embed pxe_nics.py
var physicalNICProbe string

//go:embed baseline_collector.py
var baselineEntry string

var baselineCollector = physicalNICProbe + "\n" + baselineEntry

type executionFlows interface {
	SubmitScriptBatch(context.Context, iam.Principal, string, string, f.ScriptBatchSubmit) (f.ScriptBatchSummary, error)
	ReadScriptBatch(context.Context, iam.Principal, uuid.UUID, string, int) (f.ScriptBatchDetail, error)
}

// DiscoveryGPU retains the reported product name and physical slot label as evidence.
type DiscoveryGPU struct {
	UUID   string `json:"uuid"`
	PCIBDF string `json:"pci_bdf"`
	Name   string `json:"name"`
	Slot   string `json:"slot,omitempty"`
}

type DiscoveryHardware struct {
	ComponentType string `json:"component_type"`
	Source        string `json:"source"`
	Vendor        string `json:"vendor,omitempty"`
	Model         string `json:"model,omitempty"`
	PartNumber    string `json:"part_number,omitempty"`
	Serial        string `json:"serial,omitempty"`
	Slot          string `json:"slot,omitempty"`
	PCIBDF        string `json:"pci_bdf,omitempty"`
	IBGUID        string `json:"ib_guid,omitempty"`
	Device        string `json:"device,omitempty"`
	CapacityBytes *int64 `json:"capacity_bytes,omitempty"`
}

type DiscoveryInterface struct {
	PCIBDF         string                     `json:"pci_bdf,omitempty"`
	PhysicalPort   string                     `json:"physical_port,omitempty"`
	RDMADevice     string                     `json:"rdma_device,omitempty"`
	Neighbors      []h.ProvisionNICNeighbor   `json:"neighbors,omitempty"`
	Attachment     *uuid.UUID                 `json:"-"`
	VLAN           int                        `json:"vlan_id,omitempty"`
	Parent         string                     `json:"parent,omitempty"`
	Members        []string                   `json:"members,omitempty"`
	PermanentMAC   string                     `json:"permanent_mac,omitempty"`
	ObservedCidrs  *[]string                  `json:"observed_cidrs,omitempty"`
	ObservedRoutes *[]c.CmdbObservedHostRoute `json:"observed_routes,omitempty"`
	Name           string                     `json:"name"`
	Kind           string                     `json:"kind"`
	MAC            string                     `json:"mac_address,omitempty"`
	OperState      string                     `json:"oper_state"`
	OperSpeedBPS   *int                       `json:"oper_speed_bps,omitempty"`
}

type DiscoveryResult struct {
	Volumes           *[]h.ProvisionDiscoveredVolume `json:"discovered_volumes,omitempty"`
	Alignment         []h.ProvisionAlignmentResult   `json:"alignment,omitempty"`
	HostNetwork       map[string]string              `json:"host_network,omitempty"`
	ProbeIssues       map[string]string              `json:"probe_issues,omitempty"`
	BootID            string                         `json:"boot_id"`
	Serial            string                         `json:"serial_number"`
	Manufacturer      string                         `json:"manufacturer"`
	Software          map[string]string              `json:"software"`
	GPU               []DiscoveryGPU                 `json:"gpu"`
	GPUInventoryState string                         `json:"gpu_inventory_state,omitempty"`
	Hardware          []DiscoveryHardware            `json:"hardware,omitempty"`
	Interfaces        []DiscoveryInterface           `json:"interfaces,omitempty"`
	HardwareTruncated bool                           `json:"hardware_truncated,omitempty"`
}

type BaselineFacts struct {
	PlanningRevision uuid.UUID
	PortBindings     map[string]uuid.UUID
	AssetID          uuid.UUID
	FlowID           uuid.UUID
	BaselineID       uuid.UUID
	ObservedAt       time.Time
	Discovery        DiscoveryResult
}

type baselineCommand struct {
	HostKey           string                        `json:"ssh_host_key,omitempty"`
	Network           []h.ProvisionAlignmentSetting `json:"workbench_network,omitempty"`
	AlignmentRelease  *uuid.UUID                    `json:"alignment_release_id,omitempty"`
	Baseline          map[string]string             `json:"alignment_baseline,omitempty"`
	ParameterRevision *uuid.UUID                    `json:"parameter_revision_id,omitempty"`
	Serial            string                        `json:"serial,omitempty"`
	Apply             []h.ProvisionAlignmentSetting `json:"apply,omitempty"`
	Settings          []h.ProvisionAlignmentSetting `json:"settings,omitempty"`
	Mode              string                        `json:"mode,omitempty"`
	Host              string                        `json:"host"`
	Options           h.ProvisionBaselineStart      `json:"options"`
}

func (c baselineCommand) nodeInput(serial string) *map[string]interface{} {
	var input = map[string]interface{}{}
	if len(c.Settings) > 0 {
		input["mode"], input["settings"], input["serial"], input["apply"] = c.Mode, c.Settings, serial, c.Apply
	}
	if c.HostKey != "" {
		input["provision_host_key"] = c.HostKey
	}
	if len(input) == 0 {
		return nil
	}
	return &input
}

func freshBaseline(id uuid.UUID) h.ProvisionBaselineRecord {
	return h.ProvisionBaselineRecord{BaselineId: id, State: "pending", Actual: map[string]string{}, Differences: map[string]string{}}
}

type baselineState struct {
	Record           h.ProvisionBaselineRecord
	AssetID          uuid.UUID
	DisplayName      string
	Config           InstallConfig
	Command          baselineCommand
	ReadyBy          uuid.UUID
	InstalledSerial  string
	InstalledAt      time.Time
	Discovery        *DiscoveryResult
	PlanningRevision uuid.UUID
	ExpectedGPU      *int
	GPURequired      bool
	GPUNotApplicable bool
}

func readBaseline(r *http.Request, db queryRow, p *iam.Principal, id uuid.UUID, lock string) (out baselineState, err error) {
	out, err = scanBaseline(db.QueryRow(r.Context(), baselineSelection+` WHERE `+scopedManifest+` AND x.baseline_id=$4`+lock,
		p.TenantID, p.ProjectID, p.DeploymentID, id))
	return out, visibleRowError(err)
}

const baselineSelection = `SELECT x.result,x.dispatch,t.asset_id,t.display_name,t.config,t.installed_serial,t.installed_at,x.created_by,x.discovery,m.cmdb_revision_id
 FROM provision.baseline_run x JOIN provision.install_target t USING(target_id) JOIN provision.install_batch b USING(batch_id)
 JOIN provision.install_manifest m USING(manifest_id)`

func scanBaseline(row pgx.Row) (out baselineState, err error) {
	var raw, dispatch, config, discovery json.RawMessage
	err = row.Scan(&raw, &dispatch, &out.AssetID, &out.DisplayName, &config, &out.InstalledSerial, &out.InstalledAt, &out.ReadyBy, &discovery, &out.PlanningRevision)
	if err != nil {
		return out, err
	}
	for _, entry := range []struct {
		raw json.RawMessage
		out any
	}{{raw, &out.Record}, {dispatch, &out.Command}, {config, &out.Config}} {
		if err = json.Unmarshal(entry.raw, entry.out); err != nil {
			return out, err
		}
	}
	if out.Command.AlignmentRelease != nil {
		out.Config.Profile.Baseline = out.Command.Baseline
		out.Config.ParameterRevision = out.Command.ParameterRevision
	}
	if discovery != nil {
		err = json.Unmarshal(discovery, &out.Discovery)
	}
	return
}

func (s *Service) getBaseline(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.read")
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
	if run.Discovery != nil && run.Record.State != "failed" {
		run.Record.Inventory = baselineInventory(*run.Discovery)
		run.Record.InventoryTruncated = &run.Discovery.HardwareTruncated
	}
	if err := s.refreshBaselineObservations(r.Context(), *p, &run.Record); err != nil {
		return err
	}
	iam.JSON(w, http.StatusOK, run.Record)
	return nil
}

func (s *Service) refreshBaselineObservations(ctx context.Context, p iam.Principal, records ...*h.ProvisionBaselineRecord) error {
	if s.ResolvedObservationIDs == nil {
		return nil
	}
	var pending []uuid.UUID
	for _, record := range records {
		if record == nil || record.Observations == nil {
			continue
		}
		for _, item := range *record.Observations {
			if item.Status == "candidate" && item.ObservationId != nil {
				pending = append(pending, *item.ObservationId)
			}
		}
	}
	if len(pending) == 0 {
		return nil
	}
	resolved, err := s.ResolvedObservationIDs(ctx, p, pending)
	if err != nil {
		return err
	}
	accepted := make(map[uuid.UUID]bool, len(resolved))
	for _, id := range resolved {
		accepted[id] = true
	}
	for _, record := range records {
		if record == nil || record.Observations == nil {
			continue
		}
		for i := range *record.Observations {
			item := &(*record.Observations)[i]
			if item.Status == "candidate" && item.ObservationId != nil && accepted[*item.ObservationId] {
				item.Status, item.Message = "accepted", "Resolved to a canonical CI by CMDB"
			}
		}
	}
	return nil
}

func baselineInventory(d DiscoveryResult) *[]h.ProvisionInventoryComponent {
	gpus, _ := discoveryGPUInventory(d)
	rows := make([]h.ProvisionInventoryComponent, 0, len(gpus)+len(d.Hardware))
	for _, g := range gpus {
		rows = append(rows, h.ProvisionInventoryComponent{ComponentType: "gpu", Source: "nvidia-smi",
			Model: nonempty(g.Name), PciBdf: nonempty(g.PCIBDF), GpuUuid: nonempty(g.UUID), Slot: nonempty(g.Slot)})
	}
	for _, v := range d.Hardware {
		rows = append(rows, h.ProvisionInventoryComponent{ComponentType: v.ComponentType, Source: v.Source,
			Vendor: nonempty(v.Vendor), Model: nonempty(v.Model), PartNumber: nonempty(v.PartNumber),
			Serial: nonempty(v.Serial), Slot: nonempty(v.Slot), PciBdf: nonempty(v.PCIBDF),
			IbGuid: nonempty(v.IBGUID), Device: nonempty(v.Device), CapacityBytes: v.CapacityBytes})
	}
	return &rows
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
	if !normalizeBaselineAccess(&in) {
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
	req := baselineCommand{Host: *row.ReportAddress, Options: in, Serial: *row.InstalledSerial, Settings: row.Config.ApprovedSettings}
	if b := row.Config.Bootstrap; b != nil {
		req.HostKey = b.HostKey
	}
	if plan := row.Config.AlignmentPlan; plan != nil {
		req.Settings = plan.Settings
		req.AlignmentRelease = &plan.Release
		req.ParameterRevision = plan.Revision
		req.Baseline = plan.Baseline
	}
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

func normalizeBaselineAccess(in *h.ProvisionBaselineStart) bool {
	in.Username = strings.TrimSpace(in.Username)
	in.CredentialRef = strings.TrimSpace(in.CredentialRef)
	return in.Username != "" && in.CredentialRef != "" && (in.Port == nil || (*in.Port >= 1 && *in.Port <= 65535))
}

func (s *Service) dispatchBaseline(r *http.Request, p *iam.Principal, id, asset uuid.UUID, request baselineCommand) (h.ProvisionBaselineRecord, error) {
	out := freshBaseline(id)
	ref := "provision/baselines/" + id.String()
	nodes := []f.ScriptBatchNode{{AssetId: asset, Host: request.Host, Username: request.Options.Username, Port: request.Options.Port}}
	nodes[0].Input = request.nodeInput(request.Serial)
	summary, err := s.submitBaseline(r.Context(), *p, id, ref, request.Options.CredentialRef, nodes)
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

func (s *Service) submitBaseline(ctx context.Context, p iam.Principal, id uuid.UUID, ref, credential string, nodes []f.ScriptBatchNode) (f.ScriptBatchSummary, error) {
	schema := collectorVersion
	return s.Flows.SubmitScriptBatch(ctx, p, "provision", "provision-baseline:"+id.String(), f.ScriptBatchSubmit{
		Name: "Provision baseline", BusinessRef: &ref, CredentialRef: credential, ResultSchemaVersion: &schema,
		Script:  f.ScriptBatchScript{Language: "python", Content: &baselineCollector},
		Targets: nodes,
	})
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
	if run.Record.State != "pending" || run.Record.CollectionId != nil {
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
			var asset c.CmdbAsset
			if item.Status == "success" && item.ScriptOutput != nil && item.ScriptOutput.SchemaVersion == collectorVersion {
				assets, err := s.Targets(r.Context(), *p, run.PlanningRevision, []uuid.UUID{run.AssetID})
				if err != nil {
					return err
				}
				if len(assets) != 1 {
					return iam.Conflict
				}
				asset = assets[0]
			}
			out, discovery, err = compareBaselineOutput(run, item, asset)
			if err != nil {
				return err
			}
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

func compareBaselineOutput(run baselineState, item f.WorkbenchBatchTarget, asset c.CmdbAsset) (h.ProvisionBaselineRecord, *DiscoveryResult, error) {
	out := run.Record
	if item.Status != "success" || item.ScriptOutput == nil || item.ScriptOutput.SchemaVersion != collectorVersion {
		out.State = "failed"
		out.Message = nonempty("The device baseline collection failed or returned no compatible result")
		if item.Error != nil && *item.Error != "" {
			out.Message = item.Error
		}
		return out, nil, nil
	}
	raw, err := json.Marshal(item.ScriptOutput.Data)
	if err != nil {
		return out, nil, err
	}
	var collected DiscoveryResult
	if err = json.Unmarshal(raw, &collected); err != nil {
		return out, nil, err
	}
	run.ExpectedGPU, run.GPURequired, run.GPUNotApplicable = installationGPUPlan(asset)
	out, err = evaluateBaseline(run, collected, item.EndedAt)
	return out, &collected, err
}

func installationGPUPlan(asset c.CmdbAsset) (expected *int, required, inapplicable bool) {
	role := ""
	if asset.DeviceRole != nil {
		role = *asset.DeviceRole
	}
	expected = asset.ProvisionExpectedGpuCount
	required = expected != nil || asset.AssetType == "compute_tray" || role == "gpu_compute"
	inapplicable = !required && (asset.AssetType == "management_server" || asset.AssetType == "storage" ||
		asset.AssetType == "storage_appliance" || role == "cpu_compute" || role == "storage" || role == "management" ||
		role == "storage_server" || role == "storage_compute" || role == "management_server")
	return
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
	if len(collected.HostNetwork) > 0 {
		out.HostNetwork = &collected.HostNetwork
	}
	if len(collected.ProbeIssues) > 0 {
		out.ProbeIssues = &collected.ProbeIssues
	}
	if len(run.Command.Settings) > 0 {
		if len(collected.Alignment) != len(run.Command.Settings) {
			return out, fmt.Errorf("incomplete configuration readback")
		}
		out.AlignmentResults = &collected.Alignment
		for i, item := range collected.Alignment {
			if item.Setting != run.Command.Settings[i] {
				return out, fmt.Errorf("configuration readback target mismatch")
			}
			switch item.Status {
			case "aligned":
				if item.Setting.Kind == "host_roce_version" && item.After != "RoCE v2" {
					return out, fmt.Errorf("RoCEv2 default mode readback mismatch")
				}
				if item.Setting.Kind != "host_network" && item.Setting.Kind != "host_roce" && item.Setting.Kind != "host_roce_version" && item.After != item.Setting.Value {
					return out, fmt.Errorf("configuration readback value mismatch")
				}
			case "drift", "unavailable", "failed":
				out.Differences["alignment/"+string(item.Setting.Kind)+"/"+item.Setting.Name] = string(item.Status)
			default:
				return out, fmt.Errorf("unknown configuration readback status")
			}
		}
	}
	out.ExpectedGpuCount = run.ExpectedGPU
	gpus, probe := discoveryGPUInventory(collected)
	count := len(gpus)
	out.ObservedGpuCount = nil
	if run.GPUNotApplicable && count == 0 {
		probe = "not_applicable"
	} else if probe == "observed" || probe == "empty" {
		out.ObservedGpuCount = &count
	}
	out.GpuInventoryState = &probe
	counts := make(map[string]int)
	for _, hardware := range collected.Hardware {
		counts[hardware.ComponentType]++
	}
	if count > 0 || probe == "empty" {
		counts["gpu"] = count
	}
	out.InventoryCoverage = &h.ProvisionInventoryCoverage{Counts: counts, Truncated: &collected.HardwareTruncated}
	for _, family := range []string{"os", "kernel"} {
		if strings.TrimSpace(out.Actual[family]) == "" {
			out.Differences[family] = "not_observed"
		}
	}
	for family, wanted := range run.Config.Profile.Baseline {
		if value := out.Actual[family]; value == "" {
			out.Differences[family] = "not_observed"
		} else if !matchesRuntimeGoal(value, wanted) {
			out.Differences[family] = value
		}
	}
	if run.GPURequired {
		if probe == "not_collected" {
			out.Differences["gpu_inventory"] = "not_observed"
		} else if count == 0 || (run.ExpectedGPU != nil && count != *run.ExpectedGPU) {
			out.Differences["gpu_inventory"] = strconv.Itoa(count)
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
	var out h.ProvisionBaselineRecord
	if err = s.persistBaselineFacts(r, p, id, &out); err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}

func (s *Service) persistBaselineFacts(r *http.Request, p *iam.Principal, id uuid.UUID, out *h.ProvisionBaselineRecord) error {
	if err := s.Projects.CheckEngineeringScope(r.Context(), s.IAM.Pool, p, *p.ProjectID, p.DeploymentID, "provision.approve", true); err != nil {
		return err
	}
	run, err := readBaseline(r, s.IAM.Pool, p, id, "")
	if err != nil {
		return err
	}
	*out = run.Record
	var previous []byte
	if out.ObservationBatchId != nil {
		previous, _ = json.Marshal(out)
		if err = s.refreshBaselineObservations(r.Context(), *p, out); err != nil {
			return err
		}
	} else {
		if (out.State != "passed" && out.State != "mismatch") || run.Discovery == nil || out.CollectedAt == nil || out.FlowBatchId == nil {
			return businessFailure(409, "BASELINE_NOT_VERIFIED", "Collector evidence matched to the installed device identity is required")
		}
		if s.CommitBaselineFacts == nil {
			return iam.Unavailable
		}
		discovery := *run.Discovery
		discovery.GPU, _ = discoveryGPUInventory(discovery)
		bindObservedAttachments(discovery.Interfaces, run.Command.Network)
		receipt, err := s.CommitBaselineFacts(r.Context(), *p, BaselineFacts{AssetID: run.AssetID, BaselineID: id, FlowID: *out.FlowBatchId, ObservedAt: *out.CollectedAt, Discovery: discovery, PlanningRevision: run.PlanningRevision, PortBindings: baselinePhysicalPorts(run.Config, discovery.Interfaces)})
		if err != nil {
			return err
		}
		out.ObservationBatchId = &receipt.BatchId
		dispositions := make([]h.ProvisionObservationDisposition, 0, len(receipt.Items))
		for _, item := range receipt.Items {
			dispositions = append(dispositions, h.ProvisionObservationDisposition{ItemId: item.ItemId, Status: string(item.Status), Message: item.Message, ObservationId: item.ObservationId})
		}
		if len(run.Command.Network) > 0 {
			count := 0
			for _, d := range dispositions {
				if strings.HasPrefix(d.ItemId, "interface/") {
					count++
				}
			}
			if count < len(discovery.Interfaces) {
				if out.ProbeIssues == nil {
					out.ProbeIssues = &map[string]string{}
				}
				(*out.ProbeIssues)["network.identity"] = fmt.Sprintf("%d 个接口未能唯一关联到 CMDB", len(discovery.Interfaces)-count)
			}
		}
		out.Observations = &dispositions
	}
	var ids []uuid.UUID
	if out.Observations != nil {
		for _, item := range *out.Observations {
			if !strings.HasPrefix(item.ItemId, "software/") {
				continue
			}
			if item.Status != "accepted" || item.ObservationId == nil {
				ids = nil
				break
			}
			ids = append(ids, *item.ObservationId)
		}
	}
	if len(ids) > 0 {
		out.ObservationIds = &ids
		if out.State == "passed" {
			out.State = "recorded"
		}
	}
	raw, _ := json.Marshal(out)
	err = s.IAM.Transaction(r, "provision.baseline.record", id.String(), func(tx pgx.Tx) error {
		if err := s.Projects.CheckEngineeringScope(r.Context(), tx, p, *p.ProjectID, p.DeploymentID, "provision.approve", true); err != nil {
			return err
		}
		if err := tx.QueryRow(r.Context(), `UPDATE provision.baseline_run SET result=CASE WHEN (result->>'state' IN ('passed','mismatch') AND result->>'observation_batch_id' IS NULL)
		    OR result=$3::jsonb THEN $2 ELSE result END WHERE baseline_id=$1 RETURNING result`, id, raw, previous).Scan(&raw); err != nil {
			return err
		}
		if err := json.Unmarshal(raw, out); err != nil {
			return err
		}
		state, message := registrationDisposition(out)
		_, err := tx.Exec(r.Context(), `UPDATE provision.implementation_registration SET state=$2,message=$3 WHERE baseline_id=$1`, id, state, message)
		return err
	})
	if err != nil {
		return err
	}
	if err = json.Unmarshal(raw, out); err != nil {
		return err
	}
	return nil
}
