package fabric

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
)

// Kea owns DHCP and leases. This adapter only configures this workspace's subnet.
type KeaAdapter struct {
	URL, Username, Password string
	Client                  *http.Client
}

func (k *KeaAdapter) command(ctx context.Context, command string, args any) (map[string]any, error) {
	if k == nil || k.URL == "" {
		return nil, fmt.Errorf("Kea Control Agent is not configured")
	}
	payload := map[string]any{"command": command, "service": []string{"dhcp4"}}
	if args != nil {
		payload["arguments"] = args
	}
	body, _ := json.Marshal(payload)
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, e := http.NewRequestWithContext(ctx, "POST", k.URL, bytes.NewReader(body))
	if e != nil {
		return nil, e
	}
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(k.Username, k.Password)
	client := k.Client
	if client == nil {
		client = &http.Client{CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	}
	res, e := client.Do(req)
	if e != nil {
		return nil, fmt.Errorf("Kea Control Agent connection failed: %w", e)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("Kea Control Agent HTTP %d", res.StatusCode)
	}
	var values []struct {
		Result    int            `json:"result"`
		Text      string         `json:"text"`
		Arguments map[string]any `json:"arguments"`
	}
	if e = json.NewDecoder(res.Body).Decode(&values); e != nil {
		return nil, fmt.Errorf("Invalid Kea response: %w", e)
	}
	if len(values) != 1 {
		return nil, fmt.Errorf("Kea returned no DHCPv4 service result")
	}
	if values[0].Result != 0 && !(values[0].Result == 3 && strings.HasPrefix(command, "lease4-get")) {
		return nil, fmt.Errorf("Kea %s: %s", command, values[0].Text)
	}
	if values[0].Arguments == nil {
		values[0].Arguments = map[string]any{}
	}
	values[0].Arguments["_text"] = values[0].Text
	return values[0].Arguments, nil
}
func (s *Service) registerKea(m *http.ServeMux) {
	for path, h := range map[string]iam.Handler{"GET /fabric/ztp/environment": s.getZTPEnvironment, "PUT /fabric/ztp/environment": s.saveZTPEnvironment, "POST /fabric/ztp/kea/probe": s.probeKea, "POST /fabric/ztp/kea/apply": s.applyKea} {
		s.IAM.Route(m, strings.Replace(path, " /", " /api/v1/", 1), "", h)
	}
}
func (s *Service) ztpEnvironment(r *http.Request) (f.FabricZTPEnvironment, error) {
	workspace, e := s.workspace(r.Context(), *iam.Current(r))
	if e != nil {
		return f.FabricZTPEnvironment{}, e
	}
	var out f.FabricZTPEnvironment
	var raw []byte
	e = s.IAM.Pool.QueryRow(r.Context(), `SELECT settings,revision FROM fabric.ztp_environment WHERE workspace_id=$1`, workspace.WorkspaceId).Scan(&raw, &out.Revision)
	if e == pgx.ErrNoRows {
		v := f.FabricZTPEnvironmentBootTransport("tftp")
		out.BootTransport = &v
		return out, nil
	}
	if e != nil {
		return out, e
	}
	rev := out.Revision
	e = json.Unmarshal(raw, &out)
	out.Revision = rev
	if out.BootTransport == nil {
		v := f.FabricZTPEnvironmentBootTransport("tftp")
		out.BootTransport = &v
	}
	return out, e
}
func (s *Service) getZTPEnvironment(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.read", false); e != nil {
		return e
	}
	v, e := s.ztpEnvironment(r)
	if e == nil {
		iam.JSON(w, 200, v)
	}
	return e
}
func validateZTPEnvironment(v f.FabricZTPEnvironment) error {
	if strings.TrimSpace(v.Interface) == "" || strings.ContainsAny(v.Interface, " /\t\n") {
		return taskError("KEA_INTERFACE_REQUIRED", "Enter the DHCP server's management-network interface")
	}
	prefix, e := netip.ParsePrefix(v.Subnet)
	if e != nil || !prefix.Addr().Is4() || prefix != prefix.Masked() || prefix.Bits() > 30 {
		return taskError("KEA_SUBNET_INVALID", "Enter an IPv4 network prefix, e.g. 192.0.2.0/24")
	}
	start, e := netip.ParseAddr(v.PoolStart)
	if e != nil {
		return taskError("KEA_POOL_INVALID", "Enter a valid pool start address")
	}
	end, e := netip.ParseAddr(v.PoolEnd)
	if e != nil || !prefix.Contains(start) || !prefix.Contains(end) || start.Compare(end) > 0 {
		return taskError("KEA_POOL_INVALID", "DHCP pool must be ordered and within the management subnet")
	}
	network := prefix.Addr()
	// Network/broadcast cannot be leased to a switch.
	raw := network.As4()
	n := binary.BigEndian.Uint32(raw[:])
	last := n | (^uint32(0) >> prefix.Bits())
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], last)
	if start == network || end == netip.AddrFrom4(b) {
		return taskError("KEA_POOL_INVALID", "Exclude network and broadcast addresses from the pool")
	}
	if v.Router != "" {
		a, e := netip.ParseAddr(v.Router)
		if e != nil || !prefix.Contains(a) || a == network || a == netip.AddrFrom4(b) {
			return taskError("KEA_ROUTER_INVALID", "Router must be a usable address in the management subnet")
		}
		if a.Compare(start) >= 0 && a.Compare(end) <= 0 {
			return taskError("KEA_POOL_INVALID", "Keep the router outside the dynamic pool")
		}
	}
	for _, raw := range []string{v.BootstrapBaseUrl, v.NosImageUrl, v.ParameterFileUrl} {
		if raw == "" {
			continue
		}
		u, e := url.Parse(raw)
		if e != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https" && !(raw == v.NosImageUrl && u.Scheme == "tftp")) || u.User != nil {
			return taskError("ZTP_RESOURCE_URL_INVALID", "Use an HTTP(S) URL accessible from the switch management network")
		}
	}
	return nil
}
func (s *Service) saveZTPEnvironment(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.configure", true); e != nil {
		return e
	}
	var in f.FabricZTPEnvironment
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	if e := validateZTPEnvironment(in); e != nil {
		return e
	}
	ws, e := s.workspace(r.Context(), *iam.Current(r))
	if e != nil {
		return e
	}
	expected := in.Revision
	in.Revision++
	e = s.IAM.Transaction(r, "fabric.ztp.environment.save", ws.WorkspaceId.String(), func(tx pgx.Tx) error {
		var result pgconn.CommandTag
		var e error
		if expected == 0 {
			result, e = tx.Exec(r.Context(), `INSERT INTO fabric.ztp_environment(workspace_id,revision,settings) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, ws.WorkspaceId, in.Revision, jsonBytes(in))
		} else {
			result, e = tx.Exec(r.Context(), `UPDATE fabric.ztp_environment SET revision=$2,settings=$3,updated_at=now() WHERE workspace_id=$1 AND revision=$4`, ws.WorkspaceId, in.Revision, jsonBytes(in), expected)
		}
		if e != nil {
			return e
		}
		if result.RowsAffected() != 1 {
			return iam.Conflict
		}
		iam.Audit(r, nil, map[string]any{"revision": in.Revision})
		return nil
	})
	if e == nil {
		iam.JSON(w, 200, in)
	}
	return e
}
func keaNetworkTag(v f.FabricZTPEnvironment) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join([]string{v.Interface, v.Subnet, v.PoolStart, v.PoolEnd, v.Router}, "|"))))
}

func keaInterfaceReady(status map[string]any, configured []string, iface string) bool {
	dhcp, _ := status["dhcp-state"].(map[string]any)
	if dhcp["globally-disabled"] == true {
		return false
	}
	names := map[string]bool{}
	for _, entry := range configured {
		name, _, _ := strings.Cut(entry, "/")
		names[name] = true
	}
	if !names[iface] && !names["*"] {
		return false
	}
	sockets, _ := status["sockets"].(map[string]any)
	if sockets["status"] == "ready" {
		return true
	}
	errs, _ := sockets["errors"].([]any)
	if len(errs) == 0 {
		return false
	}
	// Kea 2.6 reports an error for the entire server even when only an unrelated interface failed.
	// Ignore only errors positively identified with another configured interface.
	for _, entry := range errs {
		message, _ := entry.(string)
		_, suffix, ok := strings.Cut(message, "interface ")
		name := strings.FieldsFunc(suffix, func(r rune) bool { return r == ' ' || r == ':' || r == '/' || r == ',' })
		if !ok || len(name) == 0 || name[0] == iface || !names[name[0]] {
			return false
		}
	}
	return true
}

func (s *Service) keaProbe(r *http.Request) (out f.FabricKeaProbe) {
	out = f.FabricKeaProbe{CheckedAt: time.Now().UTC(), Interfaces: []string{}, Subnets: []string{}}
	if s.Kea == nil {
		out.Message = "Kea Control Agent is not configured"
		return out
	}
	out.ControlUrl = s.Kea.URL
	status, e := s.Kea.command(r.Context(), "status-get", nil)
	if e != nil {
		out.Message = e.Error()
		return out
	}
	out.Reachable = true
	sockets, _ := status["sockets"].(map[string]any)
	dhcpState, _ := status["dhcp-state"].(map[string]any)
	if v, e := s.Kea.command(r.Context(), "version-get", nil); e == nil {
		out.Version, _ = v["_text"].(string)
	}
	cfg, e := s.Kea.command(r.Context(), "config-get", nil)
	if e != nil {
		out.Message = e.Error()
		return out
	}
	dhcp, _ := cfg["Dhcp4"].(map[string]any)
	interfaces, _ := dhcp["interfaces-config"].(map[string]any)
	items, _ := interfaces["interfaces"].([]any)
	for _, x := range items {
		if v, ok := x.(string); ok {
			out.Interfaces = append(out.Interfaces, v)
		}
	}
	env, e := s.ztpEnvironment(r)
	if e != nil {
		out.Message = e.Error()
		return out
	}
	if env.BootTransport != nil && *env.BootTransport == "tftp" {
		server := env.BootstrapBaseUrl
		if server == "" {
			server = s.Kea.URL
		}
		if endpoint, err := url.Parse(server); err == nil && endpoint.Hostname() != "" {
			ready, message := probeTFTP(endpoint.Hostname())
			out.TftpReady, out.TftpMessage = &ready, &message
		}
	}
	ws, e := s.workspace(r.Context(), *iam.Current(r))
	if e != nil {
		out.Message = e.Error()
		return out
	}
	subs, _ := dhcp["subnet4"].([]any)
	configured := false
	interfaceReady := keaInterfaceReady(status, out.Interfaces, env.Interface)
	for _, x := range subs {
		v, _ := x.(map[string]any)
		owner, _ := v["user-context"].(map[string]any)
		if owner["keel_workspace_id"] != ws.WorkspaceId.String() {
			continue
		}
		name, _ := v["subnet"].(string)
		out.Subnets = append(out.Subnets, name)
		if env.Revision > 0 && owner["keel_network_tag"] == keaNetworkTag(env) && name == env.Subnet && v["interface"] == env.Interface {
			configured = true
		}
	}
	out.Ready = configured && interfaceReady
	switch {
	case dhcpState["globally-disabled"] == true:
		out.Message = "DHCPv4 service is disabled in Kea"
	case out.Ready:
		out.Message = "DHCPv4 is running with this project's management subnet; switch reachability still depends on the site VLAN or DHCP Relay"
	case configured:
		out.Message = fmt.Sprintf("DHCPv4 is not listening on %s: %v", env.Interface, sockets["errors"])
	default:
		out.Message = "Kea is reachable; apply this project's management network to enable DHCP"
	}
	return out
}
func (s *Service) probeKea(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.read", true); e != nil {
		return e
	}
	iam.JSON(w, 200, s.keaProbe(r))
	return nil
}
func (s *Service) applyKea(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.configure", true); e != nil {
		return e
	}
	var in f.FabricZTPEnvironment
	if iam.Decode(r, &in) != nil {
		return iam.Invalid
	}
	if e := validateZTPEnvironment(in); e != nil {
		return e
	}
	saved, e := s.ztpEnvironment(r)
	if e != nil {
		return e
	}
	if saved.Revision == 0 || string(jsonBytes(saved)) != string(jsonBytes(in)) {
		return iam.Conflict
	}
	ws, e := s.workspace(r.Context(), *iam.Current(r))
	if e != nil {
		return e
	}
	if s.Kea == nil {
		return iam.Unavailable
	}
	// Serialize read/modify/write of the one shared Kea service; keep other projects' subnets.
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
	dhcp, ok := cfg["Dhcp4"].(map[string]any)
	if !ok {
		return taskError("KEA_CONFIG_INVALID", "Kea returned no DHCPv4 configuration")
	}
	current := json.RawMessage(jsonBytes(map[string]any{"Dhcp4": dhcp}))
	subnetID := binary.BigEndian.Uint32(ws.WorkspaceId[:4]) & 0x7fffffff
	if subnetID == 0 {
		subnetID = 1
	}
	subs, _ := dhcp["subnet4"].([]any)
	kept := []any{}
	prefix, _ := netip.ParsePrefix(in.Subnet)
	var reservations any
	for _, x := range subs {
		v, _ := x.(map[string]any)
		owner, _ := v["user-context"].(map[string]any)
		if owner["keel_workspace_id"] == ws.WorkspaceId.String() {
			if v["subnet"] == in.Subnet && v["interface"] == in.Interface {
				reservations = v["reservations"]
			}
			if id, ok := v["id"].(float64); ok {
				subnetID = uint32(id)
			}
			continue
		}
		other, _ := netip.ParsePrefix(fmt.Sprint(v["subnet"]))
		if other.IsValid() && other.Overlaps(prefix) {
			return taskError("KEA_SUBNET_CONFLICT", "Management subnet overlaps an existing Kea subnet")
		}
		if id, ok := v["id"].(float64); ok && uint32(id) == subnetID {
			return taskError("KEA_SUBNET_CONFLICT", "Kea subnet ID is already in use")
		}
		kept = append(kept, x)
	}
	subnet := map[string]any{"id": subnetID, "subnet": in.Subnet, "interface": in.Interface, "pools": []any{map[string]any{"pool": in.PoolStart + " - " + in.PoolEnd}}, "user-context": map[string]any{"keel_workspace_id": ws.WorkspaceId.String(), "keel_network_tag": keaNetworkTag(in)}}
	if in.Router != "" {
		subnet["option-data"] = []any{map[string]any{"name": "routers", "data": in.Router}}
	}
	if reservations != nil {
		subnet["reservations"] = reservations
	}
	kept = append(kept, subnet)
	dhcp["subnet4"] = kept
	interfaces, _ := dhcp["interfaces-config"].(map[string]any)
	if interfaces == nil {
		interfaces = map[string]any{}
	}
	names, _ := interfaces["interfaces"].([]any)
	found := false
	for _, x := range names {
		if x == in.Interface {
			found = true
		}
	}
	if !found {
		names = append(names, in.Interface)
	}
	interfaces["interfaces"] = names
	dhcp["interfaces-config"] = interfaces
	args := map[string]any{"Dhcp4": dhcp}
	if _, e = s.Kea.command(r.Context(), "config-test", args); e != nil {
		// Kea 2.6 parses subnet/interface bindings before its refresh of the NIC inventory.
		// Reapply only the current configuration to refresh it, then test the new network again.
		if !strings.Contains(e.Error(), "interface name "+in.Interface+" for subnet "+in.Subnet+" is not present") {
			return taskError("KEA_APPLY_FAILED", e.Error())
		}
		if _, e = s.Kea.command(r.Context(), "config-set", current); e != nil {
			return taskError("KEA_APPLY_FAILED", e.Error())
		}
		if _, e = s.Kea.command(r.Context(), "config-test", args); e != nil {
			return taskError("KEA_APPLY_FAILED", e.Error())
		}
	}
	for _, command := range []string{"config-set", "config-write"} {
		if _, e = s.Kea.command(r.Context(), command, argsForKea(command, args)); e != nil {
			return taskError("KEA_APPLY_FAILED", e.Error())
		}
	}
	if e = s.IAM.Transaction(r, "fabric.ztp.kea.apply", ws.WorkspaceId.String(), func(tx pgx.Tx) error {
		iam.Audit(r, nil, map[string]any{"subnet": in.Subnet, "revision": in.Revision})
		return nil
	}); e != nil {
		return e
	}
	iam.JSON(w, 200, s.keaProbe(r))
	return nil
}
func argsForKea(command string, args map[string]any) any {
	if command == "config-write" {
		return nil
	}
	return args
}
