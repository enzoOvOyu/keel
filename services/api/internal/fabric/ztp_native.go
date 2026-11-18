package fabric

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
)

// Device-local Cumulus ZTP, not a server-side executor or a Flows replacement.
const builtinCumulusBootstrap = `#!/bin/sh
# CUMULUS-AUTOPROVISIONING
set -eu
if [ -n "${KEEL_ZTP_PARAMETERS_FILE:-}" ]; then
    nv config patch "$KEEL_ZTP_PARAMETERS_FILE"
    nv config apply -y
fi
`

func (s *Service) builtinZTPProfile(ctx context.Context, p iam.Principal) (f.FabricZTPProfile, error) {
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte(builtinCumulusBootstrapV2)))
	id := uuid.NewSHA1(uuid.NameSpaceURL, []byte("keel:ztp:cumulus:"+p.ProjectID.String()+":"+sum))
	_, e := s.IAM.Pool.Exec(ctx, `INSERT INTO fabric.ztp_profile_revision(profile_id,revision,tenant_id,project_id,name,file_ref,file_path,file_revision,sha256,change_note,created_by,source_kind)VALUES($1,1,$2,$3,'Keel Cumulus 原生接入','keel://fabric/bootstrap/cumulus-v2','builtin/cumulus-bootstrap-v2.py',1,$4,'Built-in device-local bootstrap; no Flows execution',$5,'builtin')ON CONFLICT DO NOTHING`, id, p.TenantID, p.ProjectID, sum, p.UserID)
	if e != nil {
		return f.FabricZTPProfile{}, e
	}
	return s.ztpProfile(ctx, p, id, 1)
}
func (s *Service) publishKeaBatch(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.deploy", true); e != nil {
		return e
	}
	id, e := iam.ID(r, "batch_id")
	if e != nil {
		return e
	}
	p := *iam.Current(r)
	batch, e := s.ztpBatch(r.Context(), p, id)
	if e != nil {
		return e
	}
	if batch.Environment == nil {
		return taskError("ZTP_ENVIRONMENT_REQUIRED", "This legacy batch has no fixed DHCP environment; create a new batch or use its manual DHCP manifest")
	}
	if s.Kea == nil {
		return iam.Unavailable
	}
	env := *batch.Environment
	conn, e := s.IAM.Pool.Acquire(r.Context())
	if e != nil {
		return e
	}
	defer conn.Release()
	if _, e = conn.Exec(r.Context(), `SELECT pg_advisory_lock(7475001)`); e != nil {
		return e
	}
	defer conn.Exec(context.Background(), `SELECT pg_advisory_unlock(7475001)`)
	cfg, e := s.Kea.command(r.Context(), "config-get", nil)
	if e != nil {
		return taskError("KEA_UNAVAILABLE", e.Error())
	}
	dhcp, _ := cfg["Dhcp4"].(map[string]any)
	if dhcp == nil {
		return iam.Unavailable
	}
	ws, e := s.workspace(r.Context(), p)
	if e != nil {
		return e
	}
	subs, _ := dhcp["subnet4"].([]any)
	var target map[string]any
	for _, x := range subs {
		v, _ := x.(map[string]any)
		owner, _ := v["user-context"].(map[string]any)
		if owner["keel_workspace_id"] == ws.WorkspaceId.String() {
			if owner["keel_network_tag"] != keaNetworkTag(env) {
				return taskError("KEA_NETWORK_CHANGED", "The batch management network differs from the applied Kea network; create a batch using current settings")
			}
			target = v
			break
		}
	}
	if target == nil {
		return taskError("KEA_SUBNET_REQUIRED", "Apply this project's DHCP network first")
	}
	reservations, e := keaBatchReservations(batch, target)
	if e != nil {
		return e
	}
	if env.BootTransport != nil && *env.BootTransport == "tftp" {
		if e = stageTFTPBatch(batch); e != nil {
			return e
		}
		endpoint, _ := url.Parse(batch.Targets[0].BootstrapUrl)
		if ready, message := probeTFTP(endpoint.Hostname()); !ready {
			return taskError("TFTP_UNAVAILABLE", message)
		}
	}
	target["reservations"] = reservations
	defs, _ := dhcp["option-def"].([]any)
	for _, spec := range []struct {
		code int
		name string
	}{{239, "cumulus-provision-url"}} {
		found := false
		for _, v := range defs {
			d, _ := v.(map[string]any)
			if d["code"] == float64(spec.code) {
				found = true
			}
		}
		if !found {
			defs = append(defs, map[string]any{"name": spec.name, "code": spec.code, "type": "string", "space": "dhcp4"})
		}
	}
	dhcp["option-def"] = defs
	args := map[string]any{"Dhcp4": dhcp}
	for _, cmd := range []string{"config-test", "config-set", "config-write"} {
		if _, e = s.Kea.command(r.Context(), cmd, argsForKea(cmd, args)); e != nil {
			return taskError("KEA_PUBLICATION_FAILED", e.Error())
		}
	}
	// Only mark published after native Kea accepts and persists all reservations.
	e = s.IAM.Transaction(r, "fabric.ztp.kea.publish", id.String(), func(tx pgx.Tx) error {
		if _, e := tx.Exec(r.Context(), `UPDATE fabric.ztp_batch SET dhcp_published=true WHERE batch_id=$1`, id); e != nil {
			return e
		}
		if _, e := tx.Exec(r.Context(), `UPDATE fabric.ztp_target SET status='waiting_download' WHERE batch_id=$1 AND status='waiting_dhcp'`, id); e != nil {
			return e
		}
		for _, t := range batch.Targets {
			if e := ztpEvent(r.Context(), tx, id, t.AssetId, "dhcp_published", "Published target MAC/address and boot options to real Kea", "kea"); e != nil {
				return e
			}
		}
		iam.Audit(r, nil, map[string]any{"target_count": len(batch.Targets), "provider": "kea"})
		return nil
	})
	if e != nil {
		return e
	}
	out, e := s.ztpBatch(r.Context(), p, id)
	if e == nil {
		iam.JSON(w, 200, out)
	}
	return e
}
func keaBatchReservations(batch f.FabricZTPBatch, subnet map[string]any) ([]any, error) {
	env := batch.Environment
	prefix, e := netip.ParsePrefix(env.Subnet)
	if e != nil {
		return nil, e
	}
	selected := map[string]bool{}
	requested := map[string]bool{}
	for _, v := range batch.Targets {
		selected[strings.ToLower(v.ManagementMac)] = true
		if v.ManagementAddress != nil && *v.ManagementAddress != "" {
			requested[*v.ManagementAddress] = true
		}
	}
	out := []any{}
	existing, _ := subnet["reservations"].([]any)
	for _, x := range existing {
		v, _ := x.(map[string]any)
		mac, _ := v["hw-address"].(string)
		if selected[strings.ToLower(mac)] {
			continue
		}
		ip, _ := v["ip-address"].(string)
		if requested[ip] {
			return nil, taskError("ZTP_ADDRESS_CONFLICT", "A requested management address belongs to another MAC in Kea")
		}
		out = append(out, x)
	}
	seen := map[string]bool{}
	for _, v := range batch.Targets {
		bootstrapURL := v.BootstrapUrl
		tftp := env.BootTransport != nil && *env.BootTransport == "tftp"
		if tftp {
			bootstrapURL = tftpBootURL(batch, v, false)
		}
		options := []any{map[string]any{"code": 239, "space": "dhcp4", "data": bootstrapURL}}
		if batch.BootMode != nil && string(*batch.BootMode) == "onie" {
			if env.NosImageUrl == "" {
				return nil, taskError("ZTP_IMAGE_REQUIRED", "ONIE boot requires a NOS installer URL")
			}
			installerURL := env.NosImageUrl
			if tftp {
				installerURL = tftpBootURL(batch, v, true)
			}
			options = append(options, map[string]any{"code": 114, "space": "dhcp4", "data": installerURL})
		}
		entry := map[string]any{"hw-address": v.ManagementMac, "option-data": options, "user-context": map[string]any{"keel_batch_id": batch.BatchId.String(), "asset_id": v.AssetId.String()}}
		if v.ManagementAddress != nil && *v.ManagementAddress != "" {
			ip, e := netip.ParseAddr(*v.ManagementAddress)
			if e != nil || !prefix.Contains(ip) {
				return nil, taskError("ZTP_ADDRESS_INVALID", "Management reservation must belong to the batch's management subnet")
			}
			if seen[ip.String()] {
				return nil, taskError("ZTP_ADDRESS_CONFLICT", "Two targets cannot reserve the same unicast management address")
			}
			seen[ip.String()] = true
			entry["ip-address"] = ip.String()
		}
		out = append(out, entry)
	}
	return out, nil
}
func bootstrapResources(raw json.RawMessage) f.FabricZTPEnvironment {
	var out f.FabricZTPEnvironment
	_ = json.Unmarshal(raw, &out)
	return out
}
