package cmdb

import (
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

const addressDomainJSON = `jsonb_strip_nulls(jsonb_build_object('address_domain_id',d.address_domain_id,'tenant_id',d.tenant_id,'project_id',d.project_id,'deployment_id',d.deployment_id,'name',d.name,'scope_type',d.scope_type,'vrf_name',d.vrf_name,'description',d.description,'revision',d.revision,'created_at',d.created_at))`
const prefixJSON = `jsonb_build_object('prefix_id',p.prefix_id,'address_domain_id',p.address_domain_id,'prefix',p.prefix::text,'address_family',CASE family(p.prefix) WHEN 4 THEN 'ipv4' ELSE 'ipv6' END,'description',p.description,'gateway_ip',host(p.gateway_ip),'valid_from',p.valid_from,'revision',p.revision,'created_at',p.created_at)`

// IAM supplies explicit effective grants. A project/deployment grant does not authorize a tenant-wide address domain.
const addressDomainVisible = `($2::boolean OR EXISTS(SELECT 1 FROM jsonb_to_recordset($3::jsonb) AS g(project_id uuid,deployment_id uuid) WHERE d.project_id=g.project_id AND (g.deployment_id IS NULL OR d.deployment_id=g.deployment_id)))`

func (s *Service) ipamGrants(r *http.Request) (bool, []byte, error) {
	p := iam.Current(r)
	if p.TenantID == nil {
		return false, nil, iam.Denied
	}
	tenant, e := s.IAM.TenantGrant(r.Context(), p, "cmdb.ipam.read")
	if e != nil {
		return false, nil, e
	}
	grants, e := s.IAM.EngineeringGrants(r.Context(), p, "cmdb.ipam.read")
	if e != nil {
		return false, nil, e
	}
	if !tenant && len(grants) == 0 {
		return false, nil, iam.Denied
	}
	raw, _ := json.Marshal(grants)
	return tenant, raw, nil
}
func (s *Service) ipamScope(r *http.Request, db database.DBTX, project, dep *uuid.UUID, write bool) error {
	permission := "cmdb.ipam.read"
	if write {
		permission = "cmdb.ipam.manage"
	}
	p := iam.Current(r)
	if p.TenantID == nil {
		return iam.Denied
	}
	if project == nil {
		yes, e := s.IAM.TenantGrant(r.Context(), p, permission)
		if e != nil {
			return e
		}
		if !yes {
			return iam.Denied
		}
		iam.EngineeringAudit(r, nil, nil)
		return nil
	}
	if e := s.Projects.CheckEngineeringScope(r.Context(), db, p, *project, dep, permission, write); e != nil {
		return e
	}
	iam.EngineeringAudit(r, project, dep)
	return nil
}
func (s *Service) authorizeAddressDomain(r *http.Request, db database.DBTX, id uuid.UUID, write bool) error {
	var project, dep *uuid.UUID
	query := `SELECT project_id,deployment_id FROM cmdb.ip_address_domain WHERE tenant_id=$1 AND address_domain_id=$2`
	if write {
		query += ` FOR SHARE`
	}
	if e := db.QueryRow(r.Context(), query, iam.Current(r).TenantID, id).Scan(&project, &dep); e != nil {
		return e
	}
	return s.ipamScope(r, db, project, dep, write)
}
func (s *Service) listAddressDomains(w http.ResponseWriter, r *http.Request) error {
	tenantGrant, grants, e := s.ipamGrants(r)
	if e != nil {
		return e
	}
	project := uuid.Nil
	if v := r.URL.Query().Get("project_id"); v != "" {
		project, e = uuid.Parse(v)
		if e != nil || project == uuid.Nil {
			return iam.Invalid
		}
	}
	cursor, binding, limit, e := catalogCursor(r, "address-domains:"+project.String()+":"+string(grants))
	if e != nil {
		return e
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT d.address_domain_id,`+addressDomainJSON+` FROM cmdb.ip_address_domain d WHERE d.tenant_id=$1 AND `+addressDomainVisible+` AND ($4='00000000-0000-0000-0000-000000000000'::uuid OR d.project_id=$4 OR d.scope_type='tenant') AND d.address_domain_id>$5 ORDER BY d.address_domain_id LIMIT $6`, iam.Current(r).TenantID, tenantGrant, grants, project, cursor.ID, limit+1)
	if e != nil {
		return e
	}
	defer rows.Close()
	return ipamPage(w, rows, binding, limit)
}
func (s *Service) listPrefixes(w http.ResponseWriter, r *http.Request) error {
	tenantGrant, grants, e := s.ipamGrants(r)
	if e != nil {
		return e
	}
	domain := uuid.Nil
	if v := r.URL.Query().Get("address_domain_id"); v != "" {
		domain, e = uuid.Parse(v)
		if e != nil || domain == uuid.Nil {
			return iam.Invalid
		}
		if e = s.authorizeAddressDomain(r, s.IAM.Pool, domain, false); e != nil {
			return e
		}
	}
	cursor, binding, limit, e := catalogCursor(r, "ip-prefixes:"+domain.String()+":"+string(grants))
	if e != nil {
		return e
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT p.prefix_id,`+prefixJSON+` FROM cmdb.ip_prefix p JOIN cmdb.ip_address_domain d USING(tenant_id,address_domain_id) WHERE d.tenant_id=$1 AND `+addressDomainVisible+` AND ($4='00000000-0000-0000-0000-000000000000'::uuid OR p.address_domain_id=$4) AND p.prefix_id>$5 ORDER BY p.prefix_id LIMIT $6`, iam.Current(r).TenantID, tenantGrant, grants, domain, cursor.ID, limit+1)
	if e != nil {
		return e
	}
	defer rows.Close()
	return ipamPage(w, rows, binding, limit)
}
func ipamPage(w http.ResponseWriter, rows pgx.Rows, binding string, limit int) error {
	items := []json.RawMessage{}
	last := uuid.Nil
	more := false
	for rows.Next() {
		var id uuid.UUID
		var raw []byte
		if e := rows.Scan(&id, &raw); e != nil {
			return e
		}
		if len(items) == limit {
			more = true
			break
		}
		last = id
		items = append(items, raw)
	}
	if e := rows.Err(); e != nil {
		return e
	}
	var next *string
	if more {
		next = nextCatalogCursor(binding, "", last)
	}
	iam.JSON(w, 200, map[string]any{"items": items, "next_cursor": next, "has_more": more})
	return nil
}
func (s *Service) createAddressDomain(w http.ResponseWriter, r *http.Request) error {
	var in contract.CmdbAddressDomainCreate
	if iam.Decode(r, &in) != nil || strings.TrimSpace(in.Name) == "" {
		return iam.Invalid
	}
	if (in.ScopeType == "tenant" && (in.ProjectId != nil || in.DeploymentId != nil)) || (in.ScopeType == "project" && (in.ProjectId == nil || in.DeploymentId != nil)) || (in.ScopeType == "deployment" && (in.ProjectId == nil || in.DeploymentId == nil)) || !strings.Contains("|tenant|project|deployment|", "|"+string(in.ScopeType)+"|") {
		return iam.Invalid
	}
	auth := func(tx pgx.Tx, id uuid.UUID) error { return s.authorizeAddressDomain(r, tx, id, true) }
	result, e := s.command(r, "ipam.address-domain.create", in, auth, func(tx pgx.Tx) (commandResult, error) {
		if e := s.ipamScope(r, tx, in.ProjectId, in.DeploymentId, true); e != nil {
			return commandResult{}, e
		}
		id := uuid.New()
		var raw []byte
		e := tx.QueryRow(r.Context(), `INSERT INTO cmdb.ip_address_domain AS d(address_domain_id,tenant_id,scope_type,project_id,deployment_id,name,vrf_name,description,created_by) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING jsonb_build_object('data',`+addressDomainJSON+`)`, id, iam.Current(r).TenantID, in.ScopeType, in.ProjectId, in.DeploymentId, strings.TrimSpace(in.Name), in.VrfName, stringOrEmpty(in.Description), iam.Current(r).UserID).Scan(&raw)
		return commandResult{ID: id, Body: raw, Status: 201}, e
	})
	if e != nil {
		return e
	}
	etag(w, 1)
	iam.JSON(w, result.Status, result.Body)
	return nil
}
func stringOrEmpty(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}
func (s *Service) createPrefix(w http.ResponseWriter, r *http.Request) error {
	var in contract.CmdbPrefixCreate
	if iam.Decode(r, &in) != nil || in.AddressDomainId == uuid.Nil {
		return iam.Invalid
	}
	network, e := netip.ParsePrefix(strings.TrimSpace(in.Prefix))
	if e != nil {
		return failure(422, "IPAM_PREFIX_INVALID", "Enter a valid IPv4 or IPv6 CIDR prefix")
	}
	network = network.Masked()
	var gateway *string
	if in.GatewayIp != nil && strings.TrimSpace(*in.GatewayIp) != "" {
		ip, e := netip.ParseAddr(strings.TrimSpace(*in.GatewayIp))
		if e != nil || ip.Zone() != "" || ip.BitLen() != network.Addr().BitLen() || !network.Contains(ip) {
			return failure(422, "IPAM_GATEWAY_OUTSIDE_PREFIX", "Gateway must be a same-family host address inside the prefix")
		}
		v := ip.String()
		gateway = &v
	}
	auth := func(tx pgx.Tx, _ uuid.UUID) error { return s.authorizeAddressDomain(r, tx, in.AddressDomainId, true) }
	result, e := s.command(r, "ipam.prefix.create", in, auth, func(tx pgx.Tx) (commandResult, error) {
		if e := s.authorizeAddressDomain(r, tx, in.AddressDomainId, true); e != nil {
			return commandResult{}, e
		}
		var now time.Time
		if e := tx.QueryRow(r.Context(), `SELECT clock_timestamp()`).Scan(&now); e != nil {
			return commandResult{}, e
		}
		valid := now
		if in.ValidFrom != nil {
			valid = *in.ValidFrom
		}
		id := uuid.New()
		var raw []byte
		e := tx.QueryRow(r.Context(), `INSERT INTO cmdb.ip_prefix AS p(prefix_id,tenant_id,address_domain_id,prefix,gateway_ip,description,valid_from,created_by) VALUES($1,$2,$3,$4::cidr,$5::inet,$6,$7,$8) RETURNING jsonb_build_object('data',`+prefixJSON+`)`, id, iam.Current(r).TenantID, in.AddressDomainId, network.String(), gateway, stringOrEmpty(in.Description), valid, iam.Current(r).UserID).Scan(&raw)
		var db *pgconn.PgError
		if errors.As(e, &db) && db.Code == "23505" {
			return commandResult{}, failure(409, "IPAM_PREFIX_EXISTS", "This canonical prefix already exists in the selected address domain")
		}
		return commandResult{ID: id, Status: 201, Body: raw}, e
	})
	if e != nil {
		return e
	}
	etag(w, 1)
	iam.JSON(w, result.Status, result.Body)
	return nil
}

func (s *Service) getAddressDomain(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "domainId")
	if e != nil {
		return e
	}
	if e = s.authorizeAddressDomain(r, s.IAM.Pool, id, false); e != nil {
		return e
	}
	var raw []byte
	e = s.IAM.Pool.QueryRow(r.Context(), `SELECT jsonb_build_object('data',`+addressDomainJSON+`) FROM cmdb.ip_address_domain d WHERE d.tenant_id=$1 AND d.address_domain_id=$2`, iam.Current(r).TenantID, id).Scan(&raw)
	if e != nil {
		return e
	}
	etag(w, 1)
	iam.JSON(w, 200, json.RawMessage(raw))
	return nil
}
