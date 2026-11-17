package fabric

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/cmdb"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
	"net/http"
	"slices"
	"sort"
	"strings"
)

const configurationTask = "fabric.switch_configure.v1"

type configurationFacts interface {
	ReadNetworkConfiguration(context.Context, iam.Principal, uuid.UUID, []uuid.UUID, string) (cmdb.NetworkConfigurationState, error)
}

const changesetJSON = `(to_jsonb(c)-ARRAY['tenant_id','deployment_id','workspace_id','ssh_private_key_secret','next_poll_at','launched_by','dry_run_actor_id','dry_run_next_poll_at'])||jsonb_build_object('profile_name',(SELECT name FROM fabric.config_profile_revision p WHERE p.profile_id=c.profile_id AND p.revision=c.profile_revision))`
const configurationTargetJSON = `to_jsonb(t)-ARRAY['changeset_id','host','port','username','raw_result','expected_serial','expected_management_mac','eligible']`

func (s *Service) changeSet(ctx context.Context, p iam.Principal, id uuid.UUID) (out f.FabricChangeSet, e error) {
	var raw []byte
	e = s.IAM.Pool.QueryRow(ctx, `SELECT (`+changesetJSON+`)||jsonb_build_object('dry_run_batches',coalesce((SELECT jsonb_agg(to_jsonb(b)-'changeset_id' ORDER BY batch_index) FROM fabric.configuration_dry_run b WHERE b.changeset_id=c.changeset_id),'[]'::jsonb),'targets',coalesce((SELECT jsonb_agg(`+configurationTargetJSON+` ORDER BY asset_id) FROM fabric.configuration_target t WHERE t.changeset_id=c.changeset_id),'[]'::jsonb)) FROM fabric.configuration_changeset c WHERE c.tenant_id=$1 AND c.project_id=$2 AND c.deployment_id IS NOT DISTINCT FROM $3::uuid AND c.changeset_id=$4`, p.TenantID, p.ProjectID, p.DeploymentID, id).Scan(&raw)
	if e == pgx.ErrNoRows {
		return out, iam.Missing
	}
	if e == nil {
		e = json.Unmarshal(raw, &out)
	}
	return
}
func (s *Service) getChangeSet(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.read", false); e != nil {
		return e
	}
	id, e := iam.ID(r, "changeset_id")
	if e != nil {
		return e
	}
	out, e := s.changeSet(r.Context(), *iam.Current(r), id)
	if e != nil {
		return e
	}
	s.configurationNotices(r.Context(), *iam.Current(r), &out)
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) previewChangeSet(w http.ResponseWriter, r *http.Request) error {
	var in f.FabricConfigPreview
	if e := iam.Decode(r, &in); e != nil {
		return e
	}
	result, e := s.buildConfigurationPreview(r, in, uuid.New())
	if e != nil {
		return e
	}
	iam.JSON(w, 200, result)
	return nil
}
func (s *Service) buildConfigurationPreview(r *http.Request, in f.FabricConfigPreview, id uuid.UUID) (result f.FabricChangeSet, err error) {
	if _, e := s.scope(r, "fabric.configure", true); e != nil {
		return result, e
	}
	if e := validateConfiguration("preview", in); e != nil {
		return result, e
	}
	if len(in.Targets) == 0 {
		return result, iam.Invalid
	}
	facts, ok := s.CMDB.(configurationFacts)
	if !ok || s.Jobs == nil {
		return result, iam.Unavailable
	}
	p := *iam.Current(r)
	workspace, e := s.workspace(r.Context(), p)
	if e != nil {
		return result, e
	}
	if workspace.Revision != int64(in.WorkspaceRevision) {
		return result, iam.Conflict
	}
	plan, e := s.plan(r.Context(), workspace)
	if e != nil {
		return result, e
	}
	if in.PlanRevision != 0 && int64(in.PlanRevision) != plan.Revision {
		return result, iam.Conflict
	}
	profile, e := s.configProfile(r.Context(), p, in.ProfileId, in.ProfileRevision)
	if e != nil {
		return result, e
	}
	if profile.Status != "published" {
		return result, taskError("PROFILE_NOT_PUBLISHED", "Publish this exact profile revision before preparing a configuration task")
	}
	allowed, e := s.CMDB.FabricDeviceIDs(r.Context(), p, workspace.CmdbRevisionId, workspace.KickoffReleaseId, workspace.IpPlanRevisionId)
	if e != nil {
		return result, e
	}
	members := map[uuid.UUID]bool{}
	for _, id := range allowed {
		members[id] = true
	}
	selected := map[uuid.UUID]f.FabricConfigTargetInput{}
	ids := []uuid.UUID{}
	for _, target := range in.Targets {
		if !members[target.AssetId] {
			return result, iam.Denied
		}
		if _, ok := selected[target.AssetId]; ok {
			return result, taskError("DUPLICATE_CONFIGURATION_TARGET", "Each original CI can occur once per ChangeSet")
		}
		selected[target.AssetId] = target
		ids = append(ids, target.AssetId)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
	devices := map[uuid.UUID]cm.CmdbAsset{}
	for start := 0; start < len(ids); start += 200 {
		rows, e := s.CMDB.FabricDevices(r.Context(), p, workspace.CmdbRevisionId, workspace.KickoffReleaseId, workspace.IpPlanRevisionId, ids[start:min(start+200, len(ids))])
		if e != nil {
			return result, e
		}
		for _, v := range rows {
			devices[v.CiId] = v
		}
	}
	type prepared struct {
		input       f.FabricConfigTargetInput
		target      f.FabricConfigTarget
		names       map[string]string
		serial, mac string
	}
	records := []prepared{}
	job := f.FabricConfigJobParameters{SshPrivateKeySecret: in.SshPrivateKeySecret, Targets: []f.FabricConfigJobTarget{}}
	for _, id := range ids {
		input := selected[id]
		device := devices[id]
		target := f.FabricConfigTarget{AssetId: id, DisplayName: device.DisplayName, Status: "ready", Commands: [][]string{}, Diff: []f.FabricConfigDiff{}}
		names := map[string]string{}
		serial, mac := "", ""
		config, cause := expandedConfiguration(profile, input)
		reason := func(status, message string) {
			target.Status = f.FabricConfigTargetStatus(status)
			target.Message = &message
		}
		if cause != nil {
			reason("missing_information", cause.Error())
		} else if cause = validateConfigurationDomain(string(profile.Domain), config); cause != nil {
			reason("missing_information", "The device override must remain in the profile's configuration domain")
		}
		target.Configuration = config
		if device.AssetType != "switch" && device.AssetType != "router" {
			reason("unsupported", "The NVUE adapter applies to network switches/routers")
		}
		if len(profile.ModelRevisionIds) > 0 && (device.ModelRevisionId == nil || !slices.Contains(profile.ModelRevisionIds, *device.ModelRevisionId)) {
			reason("unsupported", "The exact bound model revision is outside this profile's supported model scope")
		}
		if len(profile.Roles) > 0 {
			matched := device.DeviceRole != nil && slices.Contains(profile.Roles, *device.DeviceRole)
			for _, v := range plan.Devices {
				if v.AssetId == id && slices.Contains(profile.Roles, v.Role) {
					matched = true
				}
			}
			if !matched {
				reason("unsupported", "The device's registered role does not match this profile")
			}
		}
		if target.Status == "ready" {
			current, e := facts.ReadNetworkConfiguration(r.Context(), p, id, configurationPorts(config), configurationVRF(config))
			if e != nil {
				return result, e
			}
			serial, mac = current.SerialNumber, current.ManagementMAC
			if serial == "" && mac == "" {
				reason("missing_information", "Collect a stable serial or management MAC before configuration")
			} else if current.NOSVersion == "" {
				reason("missing_information", "Collect the actual NOS version before applying configuration")
			} else if !strings.HasPrefix(current.NOSVersion, profile.NosVersionPrefix) {
				reason("unsupported", "Collected NOS "+current.NOSVersion+" does not match "+profile.NosVersionPrefix)
			} else {
				target.Diff = configurationDiff(current.Configuration, config)
				target.Commands, cause = configurationCommands(config, current.PortNames)
				for id, name := range current.PortNames {
					names[id.String()] = name
				}
				if cause != nil {
					reason("missing_information", cause.Error())
				} else if len(target.Diff) == 0 {
					reason("missing_information", "The selected profile has no concrete device settings")
				} else if configurationMatches(current.Configuration, config) {
					target.Status = "unchanged"
					target.Commands = [][]string{}
				}
			}
		}
		records = append(records, prepared{input, target, names, serial, mac})
		job.Targets = append(job.Targets, f.FabricConfigJobTarget{AssetId: id, Host: input.Host, Port: input.Port, Username: input.Username, Adapter: f.FabricConfigJobTargetAdapter(profile.Adapter), NosVersionPrefix: profile.NosVersionPrefix, Commands: target.Commands, ExpectedConfiguration: config, PortNames: names, ExpectedSerial: &serial, ExpectedManagementMac: &mac})
	}
	var parameters map[string]any
	_ = json.Unmarshal(jsonBytes(job), &parameters)
	def, binding, e := s.Jobs.TaskBinding(r.Context(), p, configurationTask, parameters)
	if e != nil {
		return result, e
	}
	if def.Domain != "fabric" {
		return result, iam.Invalid
	}
	risk := "high"
	if profile.Domain == "baseline" {
		risk = "low"
	}
	e = s.IAM.Transaction(r, "fabric.configuration.preview", id.String(), func(tx pgx.Tx) error {
		_, e := tx.Exec(r.Context(), `INSERT INTO fabric.configuration_changeset(changeset_id,tenant_id,project_id,deployment_id,workspace_id,workspace_revision,plan_revision,profile_id,profile_revision,created_by,state,binding_revision,flow_id,flow_revision,ssh_private_key_secret,risk)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,'preview',$11,$12,$13,$14,$15)`, id, p.TenantID, p.ProjectID, p.DeploymentID, workspace.WorkspaceId, workspace.Revision, in.PlanRevision, profile.ProfileId, profile.Revision, p.UserID, binding.BindingRevision, binding.FlowId, binding.FlowRevision, in.SshPrivateKeySecret, risk)
		if e != nil {
			return e
		}
		rows := [][]any{}
		for _, v := range records {
			rows = append(rows, []any{id, v.target.AssetId, v.target.DisplayName, v.target.Status, v.target.Message, v.input.Host, v.input.Port, v.input.Username, v.target.Configuration, v.target.Commands, v.target.Diff, v.names, v.serial, v.mac, v.target.Status == "ready" || v.target.Status == "unchanged"})
		}
		_, e = tx.CopyFrom(r.Context(), pgx.Identifier{"fabric", "configuration_target"}, []string{"changeset_id", "asset_id", "display_name", "status", "message", "host", "port", "username", "configuration", "commands", "diff", "port_names", "expected_serial", "expected_management_mac", "eligible"}, pgx.CopyFromRows(rows))
		iam.Audit(r, nil, map[string]any{"changeset_id": id, "targets": len(rows), "profile_revision": profile.Revision})
		return e
	})
	if e != nil {
		return result, e
	}
	out, e := s.changeSet(r.Context(), p, id)
	if e != nil {
		return result, e
	}

	return out, nil
}
func (s *Service) listChangeSets(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.read", false); e != nil {
		return e
	}
	after, limit, e := ztpPage(r)
	if e != nil {
		return e
	}
	p := iam.Current(r)
	rows, e := s.IAM.Pool.Query(r.Context(), `WITH page AS(SELECT * FROM fabric.configuration_changeset WHERE tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid AND changeset_id>$4 ORDER BY changeset_id LIMIT $5)SELECT (`+changesetJSON+`)||jsonb_build_object('target_count',n.total,'applied_count',n.applied,'failed_count',n.failed) FROM page c CROSS JOIN LATERAL(SELECT count(*)total,count(*)FILTER(WHERE status='applied')applied,count(*)FILTER(WHERE status IN('failed','conflict','unsupported','missing_information'))failed FROM fabric.configuration_target WHERE changeset_id=c.changeset_id)n ORDER BY c.changeset_id`, p.TenantID, p.ProjectID, p.DeploymentID, after, limit+1)
	if e != nil {
		return e
	}
	defer rows.Close()
	out := f.FabricChangeSetPage{Items: []f.FabricChangeSetSummary{}}
	for rows.Next() {
		var raw []byte
		var v f.FabricChangeSetSummary
		if e = rows.Scan(&raw); e != nil {
			return e
		}
		if e = json.Unmarshal(raw, &v); e != nil {
			return e
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		out.Items = append(out.Items, v)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if out.HasMore {
		cursor := ztpPageBinding(r) + "." + out.Items[len(out.Items)-1].ChangesetId.String()
		out.NextCursor = &cursor
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) approveChangeSet(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.approve", true); e != nil {
		return e
	}
	id, e := iam.ID(r, "changeset_id")
	if e != nil {
		return e
	}
	var in f.FabricChangeSetTransition
	if iam.Decode(r, &in) != nil || in.ExpectedState != "preview" {
		return iam.Invalid
	}
	p := *iam.Current(r)
	v, e := s.changeSet(r.Context(), p, id)
	if e != nil {
		return e
	}
	if v.CreatedBy == p.UserID {
		return taskError("INDEPENDENT_APPROVER_REQUIRED", "The initiator cannot approve their own network configuration ChangeSet")
	}
	e = s.IAM.Transaction(r, "fabric.configuration.approve", id.String(), func(tx pgx.Tx) error {
		result, e := tx.Exec(r.Context(), `UPDATE fabric.configuration_changeset SET state='approved',approved_by=$2 WHERE changeset_id=$1 AND state='preview'`, id, p.UserID)
		if e != nil {
			return e
		}
		if result.RowsAffected() != 1 {
			return iam.Conflict
		}
		iam.Audit(r, nil, map[string]any{"changeset_id": id, "profile_revision": v.ProfileRevision})
		return nil
	})
	if e != nil {
		return e
	}
	out, e := s.changeSet(r.Context(), p, id)
	if e != nil {
		return e
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) launchChangeSet(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.deploy", true); e != nil {
		return e
	}
	id, e := iam.ID(r, "changeset_id")
	if e != nil {
		return e
	}
	var in f.FabricChangeSetTransition
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	p := *iam.Current(r)
	v, e := s.changeSet(r.Context(), p, id)
	if e != nil {
		return e
	}
	lowRiskPreview := v.State == "preview" && v.Risk == "low" && in.ExpectedState == "preview"
	if !lowRiskPreview && v.State != "approved" && v.State != "submitted" && v.State != "verified" && v.State != "needs_attention" {
		return iam.Conflict
	}
	if v.State == "approved" && in.ExpectedState != "approved" {
		return iam.Conflict
	}
	eligible := false
	for _, t := range v.Targets {
		if t.Status == "ready" || t.Status == "unchanged" {
			eligible = true
		}
	}
	if (v.State == "approved" || lowRiskPreview) && !eligible {
		return taskError("NO_APPLICABLE_TARGETS", "No applicable configuration targets; inspect per-device reasons")
	}
	e = s.IAM.Transaction(r, "fabric.configuration.launch", id.String(), func(tx pgx.Tx) error {
		_, e := tx.Exec(r.Context(), `UPDATE fabric.configuration_changeset SET state='submitted',launched_by=$2,approved_by=coalesce(approved_by,$2),next_poll_at=now() WHERE changeset_id=$1 AND (state='approved' OR(state='preview'AND risk='low'AND $3='preview'))`, id, p.UserID, in.ExpectedState)
		return e
	})
	if e != nil {
		return e
	}
	// Submission is durable; the existing reconciler owns resumable Flows submission/results.
	out, e := s.changeSet(r.Context(), p, id)
	if e != nil {
		return e
	}
	iam.JSON(w, 200, out)
	return nil
}
