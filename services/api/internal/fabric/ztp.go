package fabric

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/ssh"
	"keel/services/api/internal/cmdb"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

var hostnamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,62}$`)

func ztpToken(batch, asset, nonce uuid.UUID, hash string) (string, error) {
	key := os.Getenv("KEEL_SECRET_MASTER_KEY")
	if key == "" {
		return "", iam.Unavailable
	}
	mac := hmac.New(sha256.New, []byte(key))
	fmt.Fprintf(mac, "fabric.ztp.v1:%s:%s:%s:%s", batch, asset, nonce, hash)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)), nil
}
func normalizeManagementMAC(raw string) (string, error) {
	v, e := net.ParseMAC(raw)
	if e != nil || len(v) != 6 {
		return "", iam.Invalid
	}
	return v.String(), nil
}
func (s *Service) createZTPBatch(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.configure", true); e != nil {
		return e
	}
	var in f.FabricZTPBatchCreate
	if iam.Decode(r, &in) != nil || len(in.Targets) == 0 {
		return iam.Invalid
	}
	if in.ExpiresInMinutes == nil {
		v := 120
		in.ExpiresInMinutes = &v
	}
	if *in.ExpiresInMinutes < 5 || *in.ExpiresInMinutes > 1440 {
		return iam.Invalid
	}
	base, e := url.Parse(in.BootstrapBaseUrl)
	if e != nil || base.Host == "" || (base.Scheme != "http" && base.Scheme != "https") || base.RawQuery != "" || base.Fragment != "" || base.User != nil {
		return iam.Invalid
	}
	in.BootstrapBaseUrl = strings.TrimRight(in.BootstrapBaseUrl, "/")
	p := *iam.Current(r)
	workspace, e := s.workspace(r.Context(), p)
	if e != nil {
		return e
	}
	if workspace.Revision != in.WorkspaceRevision {
		return iam.Conflict
	}
	var profile f.FabricZTPProfile
	if in.ProfileId == nil {
		profile, e = s.builtinZTPProfile(r.Context(), p)
	} else {
		if in.ProfileRevision == nil {
			return iam.Invalid
		}
		profile, e = s.ztpProfile(r.Context(), p, *in.ProfileId, *in.ProfileRevision)
	}
	if e != nil {
		return e
	}
	ids, e := s.CMDB.FabricDeviceIDs(r.Context(), p, workspace.CmdbRevisionId, workspace.KickoffReleaseId, workspace.IpPlanRevisionId)
	if e != nil {
		return e
	}
	allowed := map[uuid.UUID]bool{}
	for _, id := range ids {
		allowed[id] = true
	}
	environment, e := s.ztpEnvironment(r)
	if e != nil {
		return e
	}
	bootMode := "cumulus"
	if profile.BootVersion != nil {
		bootMode = string(profile.BootVersion.Mode)
		environment.NosVersion = profile.BootVersion.NosVersion
		environment.NosImageUrl = configurationString(profile.BootVersion.ImageUrl)
	} else if in.BootMode != nil {
		bootMode = string(*in.BootMode)
	}
	if bootMode != "cumulus" && bootMode != "onie" {
		return iam.Invalid
	}
	if bootMode == "onie" && (environment.NosImageUrl == "" || environment.NosVersion == nil || *environment.NosVersion == "") {
		return taskError("ZTP_IMAGE_REQUIRED", "ONIE installation needs the image URL and target NOS version")
	}
	seen := map[uuid.UUID]bool{}
	macs := map[string]bool{}
	for i := range in.Targets {
		v := &in.Targets[i]
		if !allowed[v.AssetId] || seen[v.AssetId] {
			return taskError("ZTP_TARGET_SCOPE_INVALID", "Use distinct original device CIs within the fixed input")
		}
		seen[v.AssetId] = true
	}

	assetsForPreparation := []cm.CmdbAsset{}
	for start := 0; start < len(in.Targets); start += 200 {
		selected := []uuid.UUID{}
		for _, v := range in.Targets[start:min(start+200, len(in.Targets))] {
			selected = append(selected, v.AssetId)
		}
		devices, e := s.CMDB.FabricDevices(r.Context(), p, workspace.CmdbRevisionId, workspace.KickoffReleaseId, workspace.IpPlanRevisionId, selected)
		if e != nil {
			return e
		}
		assetsForPreparation = append(assetsForPreparation, devices...)
		for _, v := range devices {
			if v.AssetType != "switch" && v.AssetType != "router" {
				return taskError("ZTP_DEVICE_TYPE_UNSUPPORTED", "Cumulus ZTP applies to network switches/routers, not "+string(v.AssetType))
			}
		}
	}
	fingerprint := fmt.Sprintf("%x", iam.Digest(string(jsonBytes(in))))
	preparations, e := s.devicePreparation(r.Context(), p, workspace, assetsForPreparation)
	if e != nil {
		return e
	}
	byAsset := map[uuid.UUID]cm.CmdbAsset{}
	for _, asset := range assetsForPreparation {
		byAsset[asset.CiId] = asset
	}
	preparation := map[uuid.UUID]f.FabricDevicePreparation{}
	for _, v := range preparations {
		preparation[v.AssetId] = v
	}
	for i := range in.Targets {
		target := &in.Targets[i]
		asset := byAsset[target.AssetId]
		if target.ManagementMac == "" && asset.SourceDetails != nil && asset.SourceDetails.Engineering != nil {
			target.ManagementMac = (*asset.SourceDetails.Engineering)["management_mac"]
		}
		mac, err := normalizeManagementMAC(target.ManagementMac)
		if err != nil {
			return taskError("ZTP_MANAGEMENT_MAC_REQUIRED", asset.DisplayName+"：请选择发现的管理 MAC")
		}
		if macs[mac] {
			return taskError("ZTP_TARGET_SCOPE_INVALID", "Each selected device must have a different management MAC")
		}
		target.ManagementMac, macs[mac] = mac, true
		if target.ExpectedSerial == nil {
			target.ExpectedSerial = asset.PrimarySerial
		}
		prep := preparation[target.AssetId]
		if configurationString(target.ManagementAddress) == "" && prep.Addressing != nil {
			for _, address := range *prep.Addressing {
				if address.Purpose == "management" && len(address.Addresses) > 0 {
					if prefix, err := netip.ParsePrefix(address.Addresses[0]); err == nil && prefix.Addr().Is4() {
						target.ManagementAddress = textPointer(prefix.Addr().String())
						break
					}
				}
			}
		}
	}
	publicKey := ""
	if s.ZTPKeys != nil {
		signer, err := s.ztpSigner(r.Context(), *p.ProjectID, true)
		if err != nil {
			return fmt.Errorf("prepare Cumulus management key: %w", err)
		}
		publicKey = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey())))
	}
	parameters := map[uuid.UUID]f.FabricZTPBootstrapParameters{}
	for _, a := range assetsForPreparation {
		commands := [][]string{}
		hostname := a.DisplayName
		if a.SourceDetails != nil && a.SourceDetails.Engineering != nil {
			if v := (*a.SourceDetails.Engineering)["hostname"]; v != "" {
				hostname = v
			}
		}
		if hostnamePattern.MatchString(hostname) {
			commands = append(commands, []string{"nv", "set", "system", "hostname", hostname})
		}
		if prep := preparation[a.CiId]; prep.Addressing != nil {
			management := []f.FabricInterfaceAddressTarget{}
			for _, goal := range *prep.Addressing {
				if goal.Purpose == "management" {
					management = append(management, goal)
				}
			}
			extra, e := addressCommands(management)
			if e != nil {
				return e
			}
			commands = append(commands, extra...)
		}
		parameters[a.CiId] = f.FabricZTPBootstrapParameters{Format: "keel.cumulus.bootstrap.v1", AssetId: a.CiId, Commands: commands}
	}
	key := r.Header.Get("Idempotency-Key")
	if key == "" || len(key) > 128 {
		return iam.Invalid
	}
	id := uuid.New()
	if _, e = ztpToken(id, id, id, profile.Sha256); e != nil {
		return e
	}
	e = s.IAM.Transaction(r, "fabric.ztp.batch.create", id.String(), func(tx pgx.Tx) error {
		if _, e := tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, workspace.WorkspaceId.String()+p.UserID.String()+key); e != nil {
			return e
		}
		var old string
		e := tx.QueryRow(r.Context(), `SELECT batch_id,request_hash FROM fabric.ztp_batch WHERE project_id=$1 AND actor_id=$2 AND request_key=$3`, p.ProjectID, p.UserID, key).Scan(&id, &old)
		if e == nil {
			if old != fingerprint {
				return iam.Conflict
			}
			return nil
		}
		if e != pgx.ErrNoRows {
			return e
		}
		id = uuid.New()
		_, e = tx.Exec(r.Context(), `INSERT INTO fabric.ztp_batch(batch_id,tenant_id,project_id,deployment_id,workspace_id,workspace_revision,profile_id,profile_revision,bootstrap_base_url,actor_id,request_key,request_hash)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`, id, p.TenantID, p.ProjectID, p.DeploymentID, workspace.WorkspaceId, workspace.Revision, profile.ProfileId, profile.Revision, in.BootstrapBaseUrl, p.UserID, key, fingerprint)
		if e != nil {
			return e
		}
		expires := time.Now().UTC().Add(time.Duration(*in.ExpiresInMinutes) * time.Minute)
		rows := [][]any{}
		for _, target := range in.Targets {
			nonce := uuid.New()
			token, e := ztpToken(id, target.AssetId, nonce, profile.Sha256)
			if e != nil {
				return e
			}
			var address any
			if target.ManagementAddress != nil && *target.ManagementAddress != "" {
				ip, e := netip.ParseAddr(*target.ManagementAddress)
				if e != nil || !ip.Is4() {
					return taskError("ZTP_ADDRESS_INVALID", "DHCPv4 reservations require an IPv4 address")
				}
				address = ip
			}
			var access any
			if publicKey != "" {
				prep := preparation[target.AssetId]
				username, port := configurationString(prep.SshUsername), 22
				if !ztpSSHUsername.MatchString(username) {
					username = "cumulus"
				}
				if prep.SshPort != nil {
					port = *prep.SshPort
				}
				access = jsonBytes(ztpSSHAccess{Username: username, Port: port, PublicKey: publicKey})
			}
			rows = append(rows, []any{id, target.AssetId, target.ManagementMac, target.ExpectedSerial, nonce, iam.Digest(token), expires, address, jsonBytes(parameters[target.AssetId]), access})
		}
		if _, e = tx.CopyFrom(r.Context(), pgx.Identifier{"fabric", "ztp_target"}, []string{"batch_id", "asset_id", "management_mac", "expected_serial", "token_nonce", "token_hash", "expires_at", "management_address", "bootstrap_parameters", "management_access"}, pgx.CopyFromRows(rows)); e != nil {
			return e
		}
		for _, v := range in.Targets {
			if e = ztpEvent(r.Context(), tx, id, v.AssetId, "manifest_created", "DHCP Option 239 manifest generated; not yet published", ""); e != nil {
				return e
			}
		}
		iam.Audit(r, nil, map[string]any{"batch_id": id, "target_count": len(in.Targets), "profile_revision": profile.Revision})
		if _, e = tx.Exec(r.Context(), `UPDATE fabric.ztp_batch SET environment=$2,boot_mode=$3 WHERE batch_id=$1`, id, jsonBytes(environment), bootMode); e != nil {
			return e
		}

		return nil
	})
	if e != nil {
		return e
	}
	out, e := s.ztpBatch(r.Context(), p, id)
	if e != nil {
		return e
	}
	iam.JSON(w, 200, out)
	return nil
}
func ztpEvent(ctx context.Context, tx pgx.Tx, batch, asset uuid.UUID, kind, message, sequence string) error {
	id := uuid.NewSHA1(batch, []byte(asset.String()+kind+sequence))
	_, e := tx.Exec(ctx, `INSERT INTO fabric.ztp_event(event_id,batch_id,asset_id,kind,message)VALUES($1,$2,$3,$4,$5)ON CONFLICT DO NOTHING`, id, batch, asset, kind, message)
	return e
}
func (s *Service) ztpBatch(ctx context.Context, p iam.Principal, id uuid.UUID) (out f.FabricZTPBatch, err error) {
	var profile uuid.UUID
	var revision int
	var base string
	var environment []byte
	var bootMode f.FabricZTPBatchBootMode
	err = s.IAM.Pool.QueryRow(ctx, `SELECT batch_id,workspace_revision,profile_id,profile_revision,bootstrap_base_url,dhcp_published,created_at,environment,boot_mode FROM fabric.ztp_batch WHERE batch_id=$1 AND tenant_id=$2 AND project_id=$3 AND deployment_id IS NOT DISTINCT FROM $4::uuid`, id, p.TenantID, p.ProjectID, p.DeploymentID).Scan(&out.BatchId, &out.WorkspaceRevision, &profile, &revision, &base, &out.DhcpPublished, &out.CreatedAt, &environment, &bootMode)
	if err == pgx.ErrNoRows {
		return out, iam.Missing
	}
	if err != nil {
		return out, err
	}
	out.Profile, err = s.ztpProfile(ctx, p, profile, revision)
	if err != nil {
		return out, err
	}
	if len(environment) > 0 && string(environment) != "null" {
		v := bootstrapResources(environment)
		out.Environment = &v
	}
	out.BootMode = &bootMode
	out.Targets = []f.FabricZTPTarget{}
	out.Events = []f.FabricZTPEvent{}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT asset_id,management_mac::text,expected_serial,token_nonce,expires_at,downloads,status,message,host(management_address),host(actual_management_address),workflow_stage,lease_seen_at,management_check,managed_at,nullif(callback_payload->>'nos_version',''),callback_payload->>'ssh_host_key' FROM fabric.ztp_target WHERE batch_id=$1 ORDER BY asset_id`, id)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	var manifest strings.Builder
	manifest.WriteString("# Operator must publish this fragment in the site's DHCP server.\noption cumulus-provision-url code 239 = text;\n")
	for rows.Next() {
		var v f.FabricZTPTarget
		var nonce uuid.UUID
		var check []byte
		var hostKey *string
		if err = rows.Scan(&v.AssetId, &v.ManagementMac, &v.ExpectedSerial, &nonce, &v.ExpiresAt, &v.Downloads, &v.Status, &v.Message, &v.ManagementAddress, &v.ActualManagementAddress, &v.WorkflowStage, &v.LeaseSeenAt, &check, &v.ManagedAt, &v.NosVersion, &hostKey); err != nil {
			return out, err
		}
		if key, e := ztpHostKey(configurationString(hostKey)); e == nil {
			v.SshHostKeyFingerprint = textPointer(ssh.FingerprintSHA256(key))
		}
		token, e := ztpToken(id, v.AssetId, nonce, out.Profile.Sha256)
		if e != nil {
			return out, e
		}
		if len(check) > 0 {
			var value f.FabricZTPManagementCheck
			if e := json.Unmarshal(check, &value); e != nil {
				return out, e
			}
			v.ManagementCheck = &value
		}
		v.BootstrapUrl = base + "/api/v1/fabric/bootstrap/" + token
		out.Targets = append(out.Targets, v)
		fmt.Fprintf(&manifest, "host keel_%s { hardware ethernet %s; option cumulus-provision-url %q; }\n", strings.ReplaceAll(v.AssetId.String(), "-", ""), v.ManagementMac, v.BootstrapUrl)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	out.DhcpManifest = manifest.String()
	selection := []uuid.UUID{}
	for _, t := range out.Targets {
		selection = append(selection, t.AssetId)
	}
	var workspace f.FabricWorkspace
	if e := s.IAM.Pool.QueryRow(ctx, `SELECT i.cmdb_revision_id,i.kickoff_release_id,i.ip_plan_revision_id FROM fabric.ztp_batch b JOIN fabric.input_snapshot i ON i.workspace_id=b.workspace_id AND i.revision=b.workspace_revision WHERE b.batch_id=$1`, id).Scan(&workspace.CmdbRevisionId, &workspace.KickoffReleaseId, &workspace.IpPlanRevisionId); e != nil {
		return out, e
	}
	names := map[uuid.UUID]string{}
	for start := 0; start < len(selection); start += 200 {
		assets, e := s.CMDB.FabricDevices(ctx, p, workspace.CmdbRevisionId, workspace.KickoffReleaseId, workspace.IpPlanRevisionId, selection[start:min(start+200, len(selection))])
		if e != nil {
			return out, e
		}
		for _, a := range assets {
			names[a.CiId] = a.DisplayName
		}
	}
	for i := range out.Targets {
		out.Targets[i].DisplayName = textPointer(names[out.Targets[i].AssetId])
	}
	events, err := s.IAM.Pool.Query(ctx, `SELECT event_id,asset_id,kind,occurred_at,message FROM fabric.ztp_event WHERE batch_id=$1 ORDER BY occurred_at,event_id`, id)
	if err != nil {
		return out, err
	}
	defer events.Close()
	for events.Next() {
		var v f.FabricZTPEvent
		if err = events.Scan(&v.EventId, &v.AssetId, &v.Kind, &v.OccurredAt, &v.Message); err != nil {
			return out, err
		}
		out.Events = append(out.Events, v)
	}
	return out, events.Err()
}
func (s *Service) getZTPBatch(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.read", false); e != nil {
		return e
	}
	id, e := iam.ID(r, "batch_id")
	if e != nil {
		return e
	}
	v, e := s.ztpBatch(r.Context(), *iam.Current(r), id)
	if e != nil {
		return e
	}
	iam.JSON(w, 200, v)
	return nil
}
func (s *Service) recordDHCP(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.configure", true); e != nil {
		return e
	}
	id, e := iam.ID(r, "batch_id")
	if e != nil {
		return e
	}
	var in f.FabricDHCPPublication
	if iam.Decode(r, &in) != nil || !in.Provider.Valid() || strings.TrimSpace(in.EvidenceNote) == "" {
		return iam.Invalid
	}
	p := *iam.Current(r)
	v, e := s.ztpBatch(r.Context(), p, id)
	if e != nil {
		return e
	}
	e = s.IAM.Transaction(r, "fabric.ztp.dhcp.publication", id.String(), func(tx pgx.Tx) error {
		if _, e := tx.Exec(r.Context(), `UPDATE fabric.ztp_batch SET dhcp_published=true WHERE batch_id=$1`, id); e != nil {
			return e
		}
		if _, e := tx.Exec(r.Context(), `UPDATE fabric.ztp_target SET status='waiting_download' WHERE batch_id=$1 AND status='waiting_dhcp'`, id); e != nil {
			return e
		}
		for _, target := range v.Targets {
			if e := ztpEvent(r.Context(), tx, id, target.AssetId, "dhcp_published", string(in.Provider)+": "+in.EvidenceNote, ""); e != nil {
				return e
			}
		}
		return nil
	})
	if e != nil {
		return e
	}
	v, e = s.ztpBatch(r.Context(), p, id)
	if e != nil {
		return e
	}
	iam.JSON(w, 200, v)
	return nil
}
func (s *Service) listZTPBatches(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.read", false); e != nil {
		return e
	}
	after, limit, e := ztpPage(r)
	if e != nil {
		return e
	}
	p := iam.Current(r)
	rows, e := s.IAM.Pool.Query(r.Context(), `WITH page AS(SELECT * FROM fabric.ztp_batch WHERE tenant_id=$1 AND project_id=$2 AND deployment_id IS NOT DISTINCT FROM $3::uuid AND batch_id>$4 ORDER BY batch_id LIMIT $5)SELECT jsonb_build_object('batch_id',b.batch_id,'profile_name',p.name,'target_count',c.total,'reconciled_count',c.done,'managed_count',c.managed,'failed_count',c.failed,'dhcp_published',b.dhcp_published,'created_at',b.created_at) FROM page b JOIN fabric.ztp_profile_revision p ON p.profile_id=b.profile_id AND p.revision=b.profile_revision CROSS JOIN LATERAL(SELECT count(*)total,count(*)FILTER(WHERE status='reconciled')done,count(*)FILTER(WHERE managed_at IS NOT NULL)managed,count(*)FILTER(WHERE status IN('failed','identity_conflict') OR management_check->>'state'='failed')failed FROM fabric.ztp_target WHERE batch_id=b.batch_id)c ORDER BY b.batch_id`, p.TenantID, p.ProjectID, p.DeploymentID, after, limit+1)
	if e != nil {
		return e
	}
	defer rows.Close()
	items := []json.RawMessage{}
	var last uuid.UUID
	more := false
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return e
		}
		if len(items) == limit {
			more = true
			break
		}
		var v struct {
			Batch uuid.UUID `json:"batch_id"`
		}
		if e = json.Unmarshal(raw, &v); e != nil {
			return e
		}
		last = v.Batch
		items = append(items, raw)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	var cursor *string
	if more {
		v := ztpPageBinding(r) + "." + last.String()
		cursor = &v
	}
	var out f.FabricZTPBatchPage
	if e = json.Unmarshal(jsonBytes(map[string]any{"items": items, "has_more": more, "next_cursor": cursor}), &out); e != nil {
		return e
	}
	iam.JSON(w, 200, out)
	return nil
}

type bootstrapTarget struct {
	Batch, Asset, Workspace, Actor, Tenant, Project uuid.UUID
	Deployment                                      *uuid.UUID
	WorkspaceRevision                               int64
	Profile                                         f.FabricZTPProfile
	MAC                                             string
	BaseURL                                         string
	Serial                                          *string
	Expires                                         time.Time
	Downloads                                       int
	Status                                          string
	Identity                                        json.RawMessage
	Callback                                        json.RawMessage
	Environment                                     json.RawMessage
	ManagementAccess                                json.RawMessage
	BootMode                                        string
}

func (s *Service) bootstrapTarget(ctx context.Context, token string) (v bootstrapTarget, err error) {
	if len(token) < 40 || len(token) > 100 {
		return v, iam.Denied
	}
	var profile uuid.UUID
	var revision int
	err = s.IAM.Pool.QueryRow(ctx, `SELECT b.batch_id,t.asset_id,b.workspace_id,b.workspace_revision,b.actor_id,b.tenant_id,b.project_id,b.deployment_id,b.profile_id,b.profile_revision,t.management_mac::text,t.expected_serial,t.expires_at,t.downloads,t.status,t.download_identity,t.callback_payload,b.bootstrap_base_url,b.environment,b.boot_mode,t.management_access FROM fabric.ztp_target t JOIN fabric.ztp_batch b USING(batch_id)WHERE token_hash=$1`, iam.Digest(token)).Scan(&v.Batch, &v.Asset, &v.Workspace, &v.WorkspaceRevision, &v.Actor, &v.Tenant, &v.Project, &v.Deployment, &profile, &revision, &v.MAC, &v.Serial, &v.Expires, &v.Downloads, &v.Status, &v.Identity, &v.Callback, &v.BaseURL, &v.Environment, &v.BootMode, &v.ManagementAccess)
	if err == pgx.ErrNoRows {
		return v, iam.Missing
	}
	if err != nil {
		return v, err
	}
	if time.Now().After(v.Expires) && v.Downloads == 0 {
		return v, &iam.Failure{Status: 403, Code: "BOOTSTRAP_CREDENTIAL_EXPIRED", Message: "Bootstrap credential expired"}
	}
	v.Profile, err = s.ztpProfile(ctx, v.principal(), profile, revision)
	return v, err
}
func (v bootstrapTarget) principal() iam.Principal {
	return iam.Principal{UserID: v.Actor, TenantID: &v.Tenant, ProjectID: &v.Project, DeploymentID: v.Deployment}
}
func (s *Service) downloadBootstrap(w http.ResponseWriter, r *http.Request) error {
	v, e := s.bootstrapTarget(r.Context(), r.PathValue("token"))
	if e != nil {
		return e
	}
	if v.Downloads >= 32 {
		return &iam.Failure{Status: 429, Code: "BOOTSTRAP_DOWNLOAD_LIMIT", Message: "Bootstrap download limit reached"}
	}
	mac, e := normalizeManagementMAC(r.Header.Get("CUMULUS-MGMT-MAC"))
	if e != nil || mac != v.MAC {
		return iam.Denied
	}
	serial := r.Header.Get("CUMULUS-SERIAL")
	if v.Serial != nil && *v.Serial != "" && serial != *v.Serial {
		cause := taskError("DISCOVERY_IDENTITY_CONFLICT", "Device header serial does not match this target")
		s.ztpReconcileError(r.Context(), v, cause)
		return cause
	}
	p := v.principal()
	facts, ok := s.CMDB.(discoveryFacts)
	if !ok {
		return iam.Unavailable
	}
	if e = facts.CheckNetworkDiscovery(r.Context(), p, v.Asset, r.Header.Get("CUMULUS-MANUFACTURER"), serial); e != nil {
		return e
	}
	var script []byte
	if v.Profile.SourceKind != nil && string(*v.Profile.SourceKind) == "builtin" {
		script, e = builtinZTPPayload(v.Profile.Sha256)
		if e != nil {
			return e
		}
	} else {
		if s.Files == nil {
			return iam.Unavailable
		}
		file, content, e := s.Files.ReadNamespaceFile(r.Context(), p, v.Profile.FileRef)
		if e != nil {
			return e
		}
		if file.Sha256 == nil || *file.Sha256 != v.Profile.Sha256 {
			return taskError("BOOTSTRAP_FILE_HASH_MISMATCH", "Fixed script hash does not match the profile")
		}
		script = content
	}
	identity := map[string]string{"serial_number": serial, "management_mac": mac, "manufacturer": r.Header.Get("CUMULUS-MANUFACTURER"), "nos_version": r.Header.Get("CUMULUS-VERSION")}
	r = r.WithContext(iam.WithPrincipal(r.Context(), &p))
	e = s.IAM.Transaction(r, "fabric.ztp.script.download", v.Asset.String(), func(tx pgx.Tx) error {
		result, e := tx.Exec(r.Context(), `UPDATE fabric.ztp_target SET downloads=downloads+1,status=CASE WHEN status IN('waiting_dhcp','waiting_download')THEN 'downloaded' ELSE status END,download_identity=$3,workflow_stage=CASE WHEN workflow_stage IN('prepared','dhcp_discovered') THEN 'downloading' ELSE workflow_stage END WHERE batch_id=$1 AND asset_id=$2 AND downloads<32 AND expires_at>now()`, v.Batch, v.Asset, identity)
		if e != nil {
			return e
		}
		if result.RowsAffected() != 1 {
			return iam.Denied
		}
		return ztpEvent(r.Context(), tx, v.Batch, v.Asset, "script_downloaded", "Fixed script "+v.Profile.Sha256, fmt.Sprint(v.Downloads+1))
	})
	if e != nil {
		return e
	}
	callback := strings.TrimRight(v.BaseURL, "/") + "/api/v1/fabric/bootstrap/" + r.PathValue("token") + "/callback"
	resources := bootstrapResources(v.Environment)
	workflow := v.Profile.FilePath == "builtin/cumulus-bootstrap-v2.py"
	if workflow && resources.ParameterFileUrl == "" {
		resources.ParameterFileUrl = strings.TrimSuffix(callback, "/callback") + "/parameters"
	}
	if v.BootMode != "onie" {
		resources.NosVersion = nil
	}
	wrapper := bootstrapProtocolWrapper(script, v.Profile.Sha256, callback, serial, mac, resources, workflow, ztpAccess(v.ManagementAccess))
	w.Header().Set("Content-Type", "text/x-python; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Source-Script-SHA256", v.Profile.Sha256)
	_, e = w.Write([]byte(wrapper))
	return e
}
func bootstrapWrapper(script []byte, sha, callback, serial, mac string) string {
	return bootstrapWrapperWithResources(script, sha, callback, serial, mac, f.FabricZTPEnvironment{})
}
func bootstrapWrapperWithResources(script []byte, sha, callback, serial, mac string, resources f.FabricZTPEnvironment) string {
	return bootstrapProtocolWrapper(script, sha, callback, serial, mac, resources, false, nil)
}
func bootstrapProtocolWrapper(script []byte, sha, callback, serial, mac string, resources f.FabricZTPEnvironment, workflow bool, access *ztpSSHAccess) string {
	return fmt.Sprintf(`#!/usr/bin/env python3
# CUMULUS-AUTOPROVISIONING
import base64,datetime,hashlib,json,os,pathlib,subprocess,tempfile,time,urllib.request,shutil
payload=base64.b64decode(%q)
if hashlib.sha256(payload).hexdigest()!=%q: raise SystemExit('script checksum mismatch')
resources=json.loads(base64.b64decode(%q))
def progress(stage,message=''):
 if not resources.get('workflow_protocol'):return
 try:
  record={'stage':stage,'management_mac':%q,'message':message}
  req=urllib.request.Request(%q,data=json.dumps(record).encode(),headers={'Content-Type':'application/json'},method='POST')
  with urllib.request.urlopen(req,timeout=30) as response:response.read()
 except Exception:pass
%s
folder=tempfile.mkdtemp(prefix='keel-ztp-')
code=1
message=''
host_key=None
try:
 expected=resources.get('nos_version','')
 if expected:
  installed=''
  for line in pathlib.Path('/etc/os-release').read_text().splitlines():
   if line.startswith('VERSION_ID='):installed=line.split('=',1)[1].strip('"')
  if installed!=expected and not installed.startswith(expected+'.'):raise RuntimeError('Installed NOS '+installed+' does not match target '+expected)
 progress('initializing')
 env=os.environ.copy()
 env['KEEL_ZTP_NOS_IMAGE_URL']=resources.get('nos_image_url','')
 parameters=resources.get('parameter_file_url','')
 if parameters:
  target=os.path.join(folder,'startup.yaml')
  with urllib.request.urlopen(parameters,timeout=120) as response,open(target,'wb') as output:shutil.copyfileobj(response,output)
  env['KEEL_ZTP_PARAMETERS_FILE']=target
 filename=os.path.join(folder,'bootstrap')
 with open(filename,'wb') as output:output.write(payload)
 os.chmod(filename,0o700)
 logname=os.path.join(folder,'output.log')
 with open(logname,'wb') as output:code=subprocess.run([filename],env=env,stdout=output,stderr=subprocess.STDOUT).returncode
 with open(logname,'rb') as output:
  output.seek(max(0,os.path.getsize(logname)-16000))
  message=output.read().decode('utf-8',errors='replace')
 print(message,end='')
 if code==0:
  host_key=establish_management(resources.get('management_access'))
 progress('initialized' if code==0 else 'failed',message)
except Exception as error:
 code=1
 message=str(error)
 progress('failed',message)
 print(message)
finally:
 shutil.rmtree(folder,ignore_errors=True)
version=''
for line in pathlib.Path('/etc/os-release').read_text().splitlines():
 if line.startswith('VERSION_ID='):version=line.split('=',1)[1].strip('"')
address=None
try:
 data=json.loads(subprocess.check_output(['ip','-j','-4','addr','show','dev','eth0'],text=True))
 address=next((a['local'] for item in data for a in item.get('addr_info',[]) if a.get('scope')=='global'),None)
except (OSError,subprocess.CalledProcessError,ValueError):pass
record={'serial_number':%q,'management_mac':%q,'nos_version':version,'exit_code':code,'observed_at':datetime.datetime.now(datetime.timezone.utc).isoformat(),'management_address':address,'message':message}
if host_key:record['ssh_host_key']=host_key
request=urllib.request.Request(%q,data=json.dumps(record).encode(),headers={'Content-Type':'application/json'},method='POST')
# Retry the acknowledgement only; never execute the bootstrap payload twice.
for attempt in range(4):
 try:
  with urllib.request.urlopen(request,timeout=30) as response:response.read()
  break
 except Exception:
  if attempt==3:raise
  time.sleep(2**attempt)
raise SystemExit(code)
`, base64.StdEncoding.EncodeToString(script), sha, base64.StdEncoding.EncodeToString(jsonBytes(map[string]any{"nos_image_url": resources.NosImageUrl, "parameter_file_url": resources.ParameterFileUrl, "nos_version": func() string {
		if resources.NosVersion != nil {
			return *resources.NosVersion
		}
		return ""
	}(), "workflow_protocol": workflow, "management_access": access})), mac, strings.TrimSuffix(callback, "/callback")+"/progress", ztpSSHProgram, serial, mac, callback)
}
func (s *Service) bootstrapCallback(w http.ResponseWriter, r *http.Request) error {
	v, e := s.bootstrapTarget(r.Context(), r.PathValue("token"))
	if e != nil {
		return e
	}
	var in f.FabricZTPCallback
	if iam.Decode(r, &in) != nil || in.ObservedAt.IsZero() {
		return iam.Invalid
	}
	mac, e := normalizeManagementMAC(in.ManagementMac)
	if e != nil || mac != v.MAC {
		return iam.Denied
	}
	if in.ManagementAddress != nil {
		if _, e := netip.ParseAddr(*in.ManagementAddress); e != nil {
			return taskError("ZTP_ADDRESS_INVALID", "Callback management address is invalid")
		}
	}
	if in.ExitCode == 0 && v.BootMode == "onie" {
		env := bootstrapResources(v.Environment)
		if env.NosVersion != nil && *env.NosVersion != "" && in.NosVersion != *env.NosVersion && !strings.HasPrefix(in.NosVersion, *env.NosVersion+".") {
			return taskError("ZTP_NOS_VERSION_MISMATCH", "The running NOS version does not match the batch target")
		}
	}
	var identity struct{ Serial, Manufacturer string }
	var downloaded map[string]string
	if json.Unmarshal(v.Identity, &downloaded) != nil {
		return taskError("BOOTSTRAP_NOT_DOWNLOADED", "Download this target's script before sending its execution result")
	}
	identity.Serial = downloaded["serial_number"]
	identity.Manufacturer = downloaded["manufacturer"]
	if in.SerialNumber != identity.Serial {
		return taskError("BOOTSTRAP_IDENTITY_CONFLICT", "Callback identity differs from the downloaded script target")
	}
	if len(v.Callback) > 0 {
		if string(jsonBytes(in)) != string(v.Callback) {
			var previous f.FabricZTPCallback
			if json.Unmarshal(v.Callback, &previous) != nil || string(jsonBytes(previous)) != string(jsonBytes(in)) {
				return iam.Conflict
			}
		}
	}
	p := v.principal()
	r = r.WithContext(iam.WithPrincipal(r.Context(), &p))
	if e = s.Projects.CheckEngineeringScope(r.Context(), s.IAM.Pool, &p, v.Project, p.DeploymentID, "fabric.configure", true); e != nil {
		return e
	}
	e = s.IAM.Transaction(r, "fabric.ztp.callback", v.Asset.String(), func(tx pgx.Tx) error {
		state := "script_succeeded"
		kind := "script_succeeded"
		message := "Bootstrap script returned zero; network implementation is not complete"
		if in.ExitCode != 0 {
			state = "failed"
			kind = "script_failed"
			message = fmt.Sprintf("Bootstrap script returned %d", in.ExitCode)
			if in.Message != nil && *in.Message != "" {
				message += ": " + *in.Message
			}
		}
		result, e := tx.Exec(r.Context(), `UPDATE fabric.ztp_target SET callback_payload=$3,status=CASE WHEN status='reconciled' THEN status ELSE $4 END,message=$5,actual_management_address=coalesce($6::inet,actual_management_address) WHERE batch_id=$1 AND asset_id=$2 AND (callback_payload IS NULL OR callback_payload=$3::jsonb)`, v.Batch, v.Asset, in, state, message, in.ManagementAddress)
		if e != nil {
			return e
		}
		if result.RowsAffected() != 1 {
			return iam.Conflict
		}
		return ztpEvent(r.Context(), tx, v.Batch, v.Asset, kind, message, "")
	})
	if e != nil {
		return e
	}
	if in.ExitCode == 0 {
		if e = s.reconcileZTP(r.Context(), v, in, identity.Manufacturer); e != nil {
			s.ztpReconcileError(r.Context(), v, e)
			// Execution acknowledgement is durable; fact retry is independent of the device script.
		}
	}
	iam.JSON(w, 200, in)
	return nil
}
func (s *Service) reconcileZTP(ctx context.Context, v bootstrapTarget, in f.FabricZTPCallback, manufacturer string) error {
	facts, ok := s.CMDB.(discoveryFacts)
	if !ok {
		return iam.Unavailable
	}
	p := v.principal()
	if e := facts.CheckNetworkDiscovery(ctx, p, v.Asset, manufacturer, in.SerialNumber); e != nil {
		return e
	}
	evidence := "keel://fabric/ztp/batches/" + v.Batch.String() + "/targets/" + v.Asset.String()
	source := cm.CmdbProvenanceRef{SourceSystem: "fabric", SourceRevisionId: v.Batch.String() + ":" + v.Asset.String(), CollectorId: networkString("fabric.cumulus_ztp.v1"), CollectorVersion: networkString("cumulus-ztp.v1"), EvidenceRef: evidence, ObservedAt: in.ObservedAt}
	// A token-bound successful identity callback is a Fabric onboarding source;
	// it is not fabricated as a Flows execution or a completed configuration task.
	_, e := s.IAM.Pool.Exec(ctx, `INSERT INTO fabric.device_progress_record(record_id,tenant_id,project_id,deployment_id,asset_id,workspace_id,workspace_revision,plan_revision,state,evidence_ref,ztp_batch_id)SELECT $1,$2,$3,$4,$5,$6,$7,0,'network_implementing',$8,$9 WHERE NOT EXISTS(SELECT 1 FROM fabric.device_progress_record WHERE tenant_id=$2 AND project_id=$3 AND deployment_id IS NOT DISTINCT FROM $4::uuid AND asset_id=$5)ON CONFLICT DO NOTHING`, uuid.New(), v.Tenant, v.Project, v.Deployment, v.Asset, v.Workspace, v.WorkspaceRevision, evidence, v.Batch)
	if e != nil {
		return e
	}
	endpoint := cmdb.NetworkDiscoveredEndpoint{Interface: cm.CmdbInterfaceRecord{Name: "eth0", InterfaceKind: "ethernet", NetworkPurpose: "out_of_band_management", MacAddress: &in.ManagementMac}, OperState: "unknown"}
	// IP remains actual evidence; it is not a fabricated IPAM allocation or a planned-prefix guess.
	_, e = facts.ApplyNetworkDiscovery(ctx, p, "ztp:"+v.Batch.String()+":"+v.Asset.String(), cmdb.NetworkDiscovery{Source: &source, AssetID: v.Asset, ObservedAt: in.ObservedAt, CollectorVersion: "cumulus-ztp.v1", Manufacturer: manufacturer, Serial: in.SerialNumber, NOSVersion: in.NosVersion, Endpoints: []cmdb.NetworkDiscoveredEndpoint{endpoint}})
	if e != nil {
		return e
	}
	tx, e := s.IAM.Pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `UPDATE fabric.ztp_target SET status='reconciled',message=NULL,workflow_stage=CASE WHEN managed_at IS NOT NULL THEN 'managed' ELSE 'awaiting_management' END,
		management_check_requested_at=CASE WHEN management_access IS NOT NULL AND management_check IS NULL THEN now() ELSE management_check_requested_at END,
		management_check=CASE WHEN management_access IS NOT NULL AND management_check IS NULL THEN jsonb_build_object('state','queued','host',coalesce(host(actual_management_address),''),'port',(management_access->>'port')::integer,'banner','','message','等待核查 SSH 互信','checked_at',now()) ELSE management_check END
		WHERE batch_id=$1 AND asset_id=$2`, v.Batch, v.Asset); e != nil {
		return e
	}
	if e = ztpEvent(ctx, tx, v.Batch, v.Asset, "facts_reconciled", "Identity and actual NOS/management interface reconciled to the original CI", ""); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func networkString(v string) *string { return &v }

// Reconcile received callbacks through the existing business reconciler. No device
// command is retried here; expired download credentials do not discard received facts.
func (s *Service) reconcileZTPPending(ctx context.Context) error {
	rows, e := s.IAM.Pool.Query(ctx, `WITH due AS(SELECT batch_id,asset_id FROM fabric.ztp_target WHERE status='script_succeeded' AND next_reconcile_at<=now() ORDER BY next_reconcile_at,batch_id,asset_id LIMIT 20 FOR UPDATE SKIP LOCKED) UPDATE fabric.ztp_target t SET next_reconcile_at=now()+interval '15 seconds' FROM due WHERE t.batch_id=due.batch_id AND t.asset_id=due.asset_id RETURNING t.batch_id,t.asset_id`)
	if e != nil {
		return e
	}
	type pair struct{ batch, asset uuid.UUID }
	items := []pair{}
	for rows.Next() {
		var v pair
		if e = rows.Scan(&v.batch, &v.asset); e != nil {
			rows.Close()
			return e
		}
		items = append(items, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	for _, item := range items {
		var v bootstrapTarget
		var profile uuid.UUID
		var revision int
		e = s.IAM.Pool.QueryRow(ctx, `SELECT b.batch_id,t.asset_id,b.workspace_id,b.workspace_revision,b.actor_id,b.tenant_id,b.project_id,b.deployment_id,b.profile_id,b.profile_revision,t.callback_payload,t.download_identity FROM fabric.ztp_target t JOIN fabric.ztp_batch b USING(batch_id)WHERE t.batch_id=$1 AND t.asset_id=$2`, item.batch, item.asset).Scan(&v.Batch, &v.Asset, &v.Workspace, &v.WorkspaceRevision, &v.Actor, &v.Tenant, &v.Project, &v.Deployment, &profile, &revision, &v.Callback, &v.Identity)
		if e != nil {
			return e
		}
		var in f.FabricZTPCallback
		var identity map[string]string
		if e = json.Unmarshal(v.Callback, &in); e != nil {
			return e
		}
		if e = json.Unmarshal(v.Identity, &identity); e != nil {
			return e
		}
		if e = s.reconcileZTP(ctx, v, in, identity["manufacturer"]); e != nil {
			s.ztpReconcileError(ctx, v, e)
		}
	}
	return nil
}
func (s *Service) ztpReconcileError(ctx context.Context, v bootstrapTarget, cause error) {
	state := "script_succeeded"
	var failure *iam.Failure
	if errors.As(cause, &failure) && failure.Code == "DISCOVERY_IDENTITY_CONFLICT" {
		state = "identity_conflict"
	}
	tx, e := s.IAM.Pool.Begin(ctx)
	if e != nil {
		return
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `UPDATE fabric.ztp_target SET status=$3,message=$4,next_reconcile_at=now()+interval '15 seconds' WHERE batch_id=$1 AND asset_id=$2 AND status<>'reconciled'`, v.Batch, v.Asset, state, cause.Error()); e != nil {
		return
	}
	if state == "identity_conflict" {
		if e = ztpEvent(ctx, tx, v.Batch, v.Asset, state, cause.Error(), ""); e != nil {
			return
		}
	}
	_ = tx.Commit(ctx)
}
