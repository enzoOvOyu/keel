package fabric

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
)

func (s *Service) registerZTPWorkflow(m *http.ServeMux) {
	for path, h := range map[string]iam.Handler{"GET /fabric/ztp/discoveries": s.discoverZTP, "POST /fabric/ztp/batches/{batch_id}/management-check": s.requestZTPManagement, "POST /fabric/ztp/batches/{batch_id}/confirm": s.confirmZTPManaged} {
		s.IAM.Route(m, strings.Replace(path, " /", " /api/v1/", 1), "", h)
	}
	s.IAM.Public(m, "POST /api/v1/fabric/bootstrap/{token}/progress", s.ztpProgress)
	s.IAM.Public(m, "GET /api/v1/fabric/bootstrap/{token}/parameters", s.ztpParameters)
}
func (s *Service) discoverZTP(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.read", false); e != nil {
		return e
	}
	ws, e := s.workspace(r.Context(), *iam.Current(r))
	if e != nil {
		return e
	}
	out, e := s.discoverZTPWorkspace(r.Context(), *iam.Current(r), ws)
	if e == nil {
		iam.JSON(w, 200, out)
	}
	return e
}
func (s *Service) discoverZTPWorkspace(ctx context.Context, p iam.Principal, ws f.FabricWorkspace) (f.FabricZTPDiscoveries, error) {
	out := f.FabricZTPDiscoveries{Items: []f.FabricZTPLease{}, CheckedAt: time.Now().UTC()}
	cfg, e := s.Kea.command(ctx, "config-get", nil)
	if e != nil {
		return out, taskError("KEA_UNAVAILABLE", e.Error())
	}
	dhcp, _ := cfg["Dhcp4"].(map[string]any)
	subnets, _ := dhcp["subnet4"].([]any)
	ids := []any{}
	for _, x := range subnets {
		v, _ := x.(map[string]any)
		owner, _ := v["user-context"].(map[string]any)
		if owner["keel_workspace_id"] == ws.WorkspaceId.String() {
			ids = append(ids, v["id"])
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	result, e := s.Kea.command(ctx, "lease4-get-all", map[string]any{"subnets": ids})
	if e != nil {
		return out, taskError("KEA_LEASES_UNAVAILABLE", e.Error())
	}
	var leases []struct {
		MAC      string `json:"hw-address"`
		IP       string `json:"ip-address"`
		Hostname string `json:"hostname"`
		Cltt     int64  `json:"cltt"`
		Valid    int64  `json:"valid-lft"`
		State    int    `json:"state"`
	}
	if e = json.Unmarshal(jsonBytes(result["leases"]), &leases); e != nil && result["leases"] != nil {
		return out, e
	}
	rows, e := s.IAM.Pool.Query(ctx, `SELECT DISTINCT ON(t.management_mac) t.management_mac::text,t.asset_id FROM fabric.ztp_target t JOIN fabric.ztp_batch b USING(batch_id) WHERE b.workspace_id=$1 ORDER BY t.management_mac,b.created_at DESC`, ws.WorkspaceId)
	if e != nil {
		return out, e
	}
	known := map[string]uuid.UUID{}
	for rows.Next() {
		var mac string
		var id uuid.UUID
		if e = rows.Scan(&mac, &id); e != nil {
			rows.Close()
			return out, e
		}
		known[mac] = id
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return out, e
	}
	for _, v := range leases {
		end := time.Unix(v.Cltt+v.Valid, 0).UTC()
		if v.State != 0 || !end.After(out.CheckedAt) {
			continue
		}
		lease := f.FabricZTPLease{ManagementMac: v.MAC, Address: v.IP, Hostname: v.Hostname, LeasedAt: time.Unix(v.Cltt, 0).UTC(), ExpiresAt: end}
		if id, ok := known[v.MAC]; ok {
			lease.AssetId = &id
		}
		out.Items = append(out.Items, lease)
	}
	// Native leases remain Kea-owned; record only this project's matched device observations.
	if len(out.Items) > 0 {
		_, e = s.IAM.Pool.Exec(ctx, `WITH leases AS(SELECT * FROM jsonb_to_recordset($2::jsonb)x(management_mac text,address text,leased_at timestamptz)) UPDATE fabric.ztp_target t SET lease_seen_at=greatest(t.lease_seen_at,x.leased_at),actual_management_address=CASE WHEN t.status='reconciled' THEN coalesce(t.actual_management_address,x.address::inet) ELSE x.address::inet END,workflow_stage=CASE WHEN t.workflow_stage='prepared' THEN 'dhcp_discovered' ELSE t.workflow_stage END FROM leases x,fabric.ztp_batch b WHERE t.batch_id=b.batch_id AND b.workspace_id=$1 AND b.dhcp_published AND t.management_mac=x.management_mac::macaddr AND x.leased_at>=b.created_at AND NOT EXISTS (
 SELECT 1 FROM fabric.ztp_target newer JOIN fabric.ztp_batch nb USING(batch_id)
 WHERE nb.workspace_id=b.workspace_id AND nb.dhcp_published AND newer.management_mac=t.management_mac
 AND (nb.created_at,nb.batch_id)>(b.created_at,b.batch_id)) AND (t.actual_management_address IS DISTINCT FROM x.address::inet OR t.lease_seen_at IS NULL)`, ws.WorkspaceId, jsonBytes(out.Items))
	}
	return out, e
}
func (s *Service) ztpProgress(w http.ResponseWriter, r *http.Request) error {
	v, e := s.bootstrapTarget(r.Context(), r.PathValue("token"))
	if e != nil {
		return e
	}
	var in f.FabricZTPProgress
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	mac, e := normalizeManagementMAC(in.ManagementMac)
	if e != nil || mac != v.MAC {
		return iam.Denied
	}
	stage := string(in.Stage)
	switch stage {
	case "installing", "installer_returned":
		if v.BootMode != "onie" {
			return iam.Invalid
		}
	case "initializing", "initialized", "failed":
	default:
		return iam.Invalid
	}
	p := v.principal()
	if e = s.Projects.CheckEngineeringScope(r.Context(), s.IAM.Pool, &p, v.Project, p.DeploymentID, "fabric.configure", true); e != nil {
		return e
	}
	r = r.WithContext(iam.WithPrincipal(r.Context(), &p))
	message := ""
	if in.Message != nil {
		message = *in.Message
	}
	e = s.IAM.Transaction(r, "fabric.ztp.progress", v.Asset.String(), func(tx pgx.Tx) error {
		// A repeated/late installer message must not move an already initialized or managed device backward.
		result, e := tx.Exec(r.Context(), `UPDATE fabric.ztp_target SET workflow_stage=CASE WHEN workflow_stage IN('initialized','awaiting_management','managed') THEN workflow_stage ELSE $3 END,message=CASE WHEN $3='failed' THEN $4 ELSE message END,status=CASE WHEN $3='failed' THEN 'failed' ELSE status END WHERE batch_id=$1 AND asset_id=$2 AND managed_at IS NULL AND callback_payload IS NULL AND ($3<>'installing' OR (workflow_stage IN ('prepared','dhcp_discovered') AND expires_at>now() AND downloads=0))`, v.Batch, v.Asset, stage, message)
		if e != nil {
			return e
		}
		if result.RowsAffected() == 0 {
			if stage == "installing" {
				return iam.Conflict
			}
			return nil
		}
		kind := stage
		if kind == "failed" {
			kind = "script_failed"
		}
		return ztpEvent(r.Context(), tx, v.Batch, v.Asset, kind, message, "native")
	})
	if e == nil {
		iam.JSON(w, 200, in)
	}
	return e
}
func (s *Service) ztpParameters(w http.ResponseWriter, r *http.Request) error {
	v, e := s.bootstrapTarget(r.Context(), r.PathValue("token"))
	if e != nil {
		return e
	}
	var raw []byte
	if e = s.IAM.Pool.QueryRow(r.Context(), `SELECT bootstrap_parameters FROM fabric.ztp_target WHERE batch_id=$1 AND asset_id=$2`, v.Batch, v.Asset).Scan(&raw); e != nil {
		return e
	}
	if len(raw) == 0 {
		return iam.Missing
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	_, e = w.Write(raw)
	return e
}
func (s *Service) requestZTPManagement(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.configure", true); e != nil {
		return e
	}
	id, e := iam.ID(r, "batch_id")
	if e != nil {
		return e
	}
	var in f.FabricZTPTargetAction
	if iam.Decode(r, &in) != nil || len(in.AssetIds) == 0 {
		return iam.Invalid
	}
	if _, e = s.ztpBatch(r.Context(), *iam.Current(r), id); e != nil {
		return e
	}
	e = s.IAM.Transaction(r, "fabric.ztp.management.request", id.String(), func(tx pgx.Tx) error {
		result, e := tx.Exec(r.Context(), `UPDATE fabric.ztp_target SET management_check_requested_at=now(),management_check=jsonb_build_object('state','queued','host',coalesce(host(actual_management_address),''),'port',coalesce((management_access->>'port')::integer,22),'banner','','message','等待核查管理连接','checked_at',now()) WHERE batch_id=$1 AND asset_id=ANY($2) AND status='reconciled' AND managed_at IS NULL AND management_check_requested_at IS NULL`, id, in.AssetIds)
		if e != nil {
			return e
		}
		if result.RowsAffected() == 0 {
			return taskError("ZTP_INITIALIZATION_PENDING", "Wait for device initialization and identity reconciliation before checking management")
		}
		return nil
	})
	if e != nil {
		return e
	}
	out, e := s.ztpBatch(r.Context(), *iam.Current(r), id)
	if e == nil {
		iam.JSON(w, 200, out)
	}
	return e
}
func (s *Service) confirmZTPManaged(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.configure", true); e != nil {
		return e
	}
	id, e := iam.ID(r, "batch_id")
	if e != nil {
		return e
	}
	var in f.FabricZTPTargetAction
	if iam.Decode(r, &in) != nil || len(in.AssetIds) == 0 {
		return iam.Invalid
	}
	if _, e = s.ztpBatch(r.Context(), *iam.Current(r), id); e != nil {
		return e
	}
	e = s.IAM.Transaction(r, "fabric.ztp.managed.confirm", id.String(), func(tx pgx.Tx) error {
		result, e := tx.Exec(r.Context(), `UPDATE fabric.ztp_target SET managed_at=now(),workflow_stage='managed' WHERE batch_id=$1 AND asset_id=ANY($2) AND status='reconciled' AND management_check->>'state'='ready' AND managed_at IS NULL AND management_access IS NULL`, id, in.AssetIds)
		if e != nil {
			return e
		}
		if result.RowsAffected() == 0 {
			return taskError("ZTP_MANAGEMENT_NOT_READY", "No selected device has a successful management-channel check")
		}
		for _, asset := range in.AssetIds {
			var managed bool
			if e = tx.QueryRow(r.Context(), `SELECT managed_at IS NOT NULL FROM fabric.ztp_target WHERE batch_id=$1 AND asset_id=$2`, id, asset).Scan(&managed); e != nil {
				return e
			}
			if managed {
				if e = ztpEvent(r.Context(), tx, id, asset, "managed", "Operator confirmed onboarding after actual system and SSH transport checks", ""); e != nil {
					return e
				}
			}
		}
		return nil
	})
	if e != nil {
		return e
	}
	out, e := s.ztpBatch(r.Context(), *iam.Current(r), id)
	if e == nil {
		iam.JSON(w, 200, out)
	}
	return e
}
func (s *Service) reconcileZTPWorkflow(ctx context.Context) error {
	rows, e := s.IAM.Pool.Query(ctx, `WITH due AS(SELECT batch_id FROM fabric.ztp_batch b WHERE dhcp_published AND next_discovery_at<=now() AND EXISTS(SELECT 1 FROM fabric.ztp_target t WHERE t.batch_id=b.batch_id AND t.managed_at IS NULL AND t.status NOT IN('failed','identity_conflict')) ORDER BY next_discovery_at LIMIT 3 FOR UPDATE SKIP LOCKED) UPDATE fabric.ztp_batch b SET next_discovery_at=now()+interval '15 seconds' FROM due WHERE b.batch_id=due.batch_id RETURNING b.workspace_id,b.tenant_id,b.project_id,b.deployment_id,b.actor_id`)
	if e != nil {
		return e
	}
	type pending struct {
		workspace, tenant, project, actor uuid.UUID
		deployment                        *uuid.UUID
	}
	queue := []pending{}
	for rows.Next() {
		var v pending
		if e = rows.Scan(&v.workspace, &v.tenant, &v.project, &v.deployment, &v.actor); e != nil {
			rows.Close()
			return e
		}
		queue = append(queue, v)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return e
	}
	seen := map[uuid.UUID]bool{}
	for _, v := range queue {
		if seen[v.workspace] {
			continue
		}
		seen[v.workspace] = true
		p := iam.Principal{UserID: v.actor, TenantID: &v.tenant, ProjectID: &v.project, DeploymentID: v.deployment}
		if e = s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, v.project, v.deployment, "fabric.read", false); e != nil {
			continue
		}
		_, _ = s.discoverZTPWorkspace(ctx, p, f.FabricWorkspace{WorkspaceId: v.workspace})
	}
	checks, e := s.IAM.Pool.Query(ctx, `WITH due AS(SELECT batch_id,asset_id FROM fabric.ztp_target WHERE management_check_requested_at<=now() AND managed_at IS NULL ORDER BY management_check_requested_at LIMIT 4 FOR UPDATE SKIP LOCKED)
		UPDATE fabric.ztp_target t SET management_check_requested_at=now()+interval '45 seconds',management_check=jsonb_set(management_check,'{state}','"checking"')
		FROM due JOIN fabric.ztp_batch b USING(batch_id) WHERE t.batch_id=due.batch_id AND t.asset_id=due.asset_id
		RETURNING t.batch_id,t.asset_id,b.project_id,coalesce(host(t.actual_management_address),''),t.management_access,coalesce(t.callback_payload->>'ssh_host_key',''),
		coalesce((SELECT ssh_port FROM fabric.device_preparation p WHERE p.workspace_id=b.workspace_id AND p.workspace_revision<=b.workspace_revision AND p.asset_id=t.asset_id ORDER BY p.workspace_revision DESC LIMIT 1),22)`)
	if e != nil {
		return e
	}
	type check struct {
		batch, asset, project uuid.UUID
		host, key             string
		access                []byte
		port                  int
	}
	targets := []check{}
	for checks.Next() {
		var v check
		if e = checks.Scan(&v.batch, &v.asset, &v.project, &v.host, &v.access, &v.key, &v.port); e != nil {
			checks.Close()
			return e
		}
		targets = append(targets, v)
	}
	e = checks.Err()
	checks.Close()
	if e != nil {
		return e
	}
	for _, v := range targets {
		access := ztpAccess(v.access)
		var result f.FabricZTPManagementCheck
		verified := false
		if access == nil {
			result = checkZTPManagement(ctx, v.host, v.port)
		} else {
			result = f.FabricZTPManagementCheck{State: "failed", Host: v.host, Port: access.Port, CheckedAt: time.Now().UTC(), SshVerified: &verified}
			if s.ZTPKeys == nil {
				result.Message = "项目管理密钥不可用"
			} else if signer, err := s.ztpSigner(ctx, v.project, false); err != nil {
				result.Message = "读取项目管理密钥失败"
			} else if err = verifyZTPSSH(ctx, v.host, *access, v.key, signer); err != nil {
				result.Message = err.Error()
			} else {
				verified = true
				result.State, result.Message = "ready", "SSH 互信已建立"
			}
		}
		tx, e := s.IAM.Pool.Begin(ctx)
		if e != nil {
			return e
		}
		_, e = tx.Exec(ctx, `UPDATE fabric.ztp_target SET management_check=$3,management_check_requested_at=NULL,managed_at=CASE WHEN $4 THEN coalesce(managed_at,now()) ELSE managed_at END,workflow_stage=CASE WHEN $4 THEN 'managed' ELSE workflow_stage END WHERE batch_id=$1 AND asset_id=$2`, v.batch, v.asset, jsonBytes(result), verified)
		if e == nil {
			e = ztpEvent(ctx, tx, v.batch, v.asset, "management_checked", result.Message, result.CheckedAt.String())
		}
		if e == nil && verified {
			e = ztpEvent(ctx, tx, v.batch, v.asset, "managed", "设备身份与 SSH 互信已确认", "")
		}
		if e == nil {
			e = tx.Commit(ctx)
		} else {
			_ = tx.Rollback(ctx)
		}
		if e != nil {
			return e
		}
	}
	return nil
}
func checkZTPManagement(ctx context.Context, host string, port int) f.FabricZTPManagementCheck {
	out := f.FabricZTPManagementCheck{State: "failed", Host: host, Port: port, CheckedAt: time.Now().UTC(), Message: "No actual management address has been reported"}
	if ip, e := netip.ParseAddr(host); e != nil || !ip.IsGlobalUnicast() {
		return out
	}
	connection, e := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if e != nil {
		out.Message = e.Error()
		return out
	}
	defer connection.Close()
	_ = connection.SetReadDeadline(time.Now().Add(3 * time.Second))
	line, e := bufio.NewReaderSize(connection, 512).ReadSlice('\n')
	if e != nil {
		out.Message = e.Error()
		return out
	}
	out.Banner = strings.TrimSpace(string(line))
	if !strings.HasPrefix(out.Banner, "SSH-2.0-") {
		out.Message = "The management endpoint did not return an SSH2 banner"
		return out
	}
	out.State = "ready"
	out.Message = "SSH management channel is reachable"
	return out
}
func tftpRoot() string {
	if root := os.Getenv("KEEL_ZTP_TFTP_DIR"); root != "" {
		return root
	}
	return "/workspace/var/ztp-tftp"
}
func writeTFTPFile(name string, data []byte) error {
	root := tftpRoot()
	if e := os.MkdirAll(root, 0755); e != nil {
		return e
	}
	temp, e := os.CreateTemp(root, ".publish-")
	if e != nil {
		return e
	}
	path := temp.Name()
	defer os.Remove(path)
	if _, e = temp.Write(data); e != nil {
		temp.Close()
		return e
	}
	if e = temp.Chmod(0644); e != nil {
		temp.Close()
		return e
	}
	if e = temp.Close(); e != nil {
		return e
	}
	return os.Rename(path, filepath.Join(root, name))
}
