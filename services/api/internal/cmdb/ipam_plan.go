package cmdb

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
)

type ipDraft struct {
	c.CmdbIPPlanDraft
	Tenant       uuid.UUID
	Source, Base *uuid.UUID
}

func (s *Service) ipDraft(r *http.Request, db database.DBTX, id uuid.UUID, write bool) (ipDraft, error) {
	var d ipDraft
	query := "SELECT tenant_id,project_id,deployment_id,address_domain_id,source_import_id,base_revision_id,revision,state,validation,committed_id FROM cmdb.ip_plan_draft WHERE tenant_id=$1 AND draft_id=$2"
	if write {
		query += " FOR UPDATE"
	}
	d.DraftId = id
	err := db.QueryRow(r.Context(), query, iam.Current(r).TenantID, id).Scan(&d.Tenant, &d.ProjectId, &d.DeploymentId, &d.AddressDomainId, &d.Source, &d.Base, &d.Revision, &d.State, &d.LastValidation, &d.IpPlanRevisionId)
	if err == pgx.ErrNoRows {
		return d, iam.Missing
	}
	if err != nil {
		return d, err
	}
	if err = s.ipamScope(r, db, &d.ProjectId, d.DeploymentId, write); err != nil {
		return d, err
	}
	if d.LastValidation != nil && d.LastValidation.Valid {
		d.ValidatedRevision = &d.Revision
	}
	return d, s.authorizeAddressDomain(r, db, d.AddressDomainId, false)
}

func (s *Service) checkDomainForProject(r *http.Request, db database.DBTX, project uuid.UUID, dep *uuid.UUID, domain uuid.UUID, write bool) error {
	actor := iam.Current(r)
	if actor.ProjectID != nil && *actor.ProjectID != project || actor.DeploymentID != nil && !sameID(actor.DeploymentID, dep) {
		return iam.Missing
	}
	var domainProject, domainDep *uuid.UUID
	q := "SELECT project_id,deployment_id FROM cmdb.ip_address_domain WHERE tenant_id=$1 AND address_domain_id=$2"
	if write {
		q += " FOR UPDATE"
	}
	if err := db.QueryRow(r.Context(), q, iam.Current(r).TenantID, domain).Scan(&domainProject, &domainDep); err != nil {
		return err
	}
	if domainProject != nil && *domainProject != project || domainDep != nil && (dep == nil || *domainDep != *dep) {
		return iam.Missing
	}
	if err := s.ipamScope(r, db, &project, dep, write); err != nil {
		return err
	}
	return s.ipamScope(r, db, domainProject, domainDep, write)
}

func assignmentAddr(ip string, bits int, family c.CmdbAddressFamily) (netip.Addr, bool) {
	a, e := netip.ParseAddr(ip)
	return a, e == nil && a.Zone() == "" && !a.Is4In6() && !a.IsUnspecified() && bits >= 0 && bits <= a.BitLen() &&
		((a.Is4() && family == "ipv4") || (a.Is6() && family == "ipv6"))
}

func storeIPItems(r *http.Request, tx pgx.Tx, id uuid.UUID, items []c.CmdbIPPlanDraftItem, remove []string) error {
	seen := map[string]bool{}
	for _, item := range items {
		if item.ItemId == "" || len(item.ItemId) > 200 || seen[item.ItemId] {
			return iam.Invalid
		}
		seen[item.ItemId] = true
	}
	for _, k := range remove {
		if k == "" || seen[k] {
			return iam.Invalid
		}
		seen[k] = true
	}
	if _, e := tx.Exec(r.Context(), "DELETE FROM cmdb.ip_plan_draft_item WHERE draft_id=$1 AND item_id=ANY($2)", id, remove); e != nil {
		return e
	}
	data, e := json.Marshal(items)
	if e != nil {
		return e
	}
	if len(items) == 0 {
		return nil
	}
	_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.ip_plan_draft_item SELECT $1, i->>'item_id',i FROM jsonb_array_elements($2) i ON CONFLICT(draft_id,item_id) DO UPDATE SET item=excluded.item`, id, data)
	return e
}

func (s *Service) draftPage(r *http.Request, db database.DBTX, d ipDraft) (c.CmdbIPPlanDraft, error) {
	cur, b, limit, e := catalogCursor(r, fmt.Sprintf("ip-draft:%s:%d", d.DraftId, d.Revision))
	if e != nil {
		return d.CmdbIPPlanDraft, e
	}
	if e = db.QueryRow(r.Context(), "SELECT count(*) FROM cmdb.ip_plan_draft_item WHERE draft_id=$1", d.DraftId).Scan(&d.ItemCount); e != nil {
		return d.CmdbIPPlanDraft, e
	}
	rows, e := db.Query(r.Context(), "SELECT item FROM cmdb.ip_plan_draft_item WHERE draft_id=$1 AND item_id>$2 ORDER BY item_id LIMIT $3", d.DraftId, cur.Key, limit+1)
	if e != nil {
		return d.CmdbIPPlanDraft, e
	}
	defer rows.Close()
	d.Items = []c.CmdbIPPlanDraftItem{}
	for rows.Next() {
		var i c.CmdbIPPlanDraftItem
		if e = rows.Scan(&i); e != nil {
			return d.CmdbIPPlanDraft, e
		}
		if len(d.Items) == limit {
			d.HasMore = true
			d.NextCursor = nextCatalogCursor(b, d.Items[limit-1].ItemId, uuid.Nil)
			break
		}
		d.Items = append(d.Items, i)
	}
	return d.CmdbIPPlanDraft, rows.Err()
}

func (s *Service) getIPDraft(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "draftId")
	if e != nil {
		return e
	}
	d, e := s.ipDraft(r, s.IAM.Pool, id, false)
	if e != nil {
		return e
	}
	page, e := s.draftPage(r, s.IAM.Pool, d)
	if e == nil {
		etag(w, int64(d.Revision))
		iam.JSON(w, 200, c.CmdbIPPlanDraftResponse{Data: page})
	}
	return e
}

func (s *Service) writeIPDraft(w http.ResponseWriter, r *http.Request) error {
	var id uuid.UUID
	var request any
	var in c.CmdbIPPlanDraftCreate
	var patch c.CmdbIPPlanDraftPatch
	var expected int64
	var e error
	create := r.Method == http.MethodPost
	if create {
		if iam.Decode(r, &in) != nil || in.ProjectId == uuid.Nil || in.AddressDomainId == uuid.Nil || len(in.Items) < 1 || len(in.Items) > 200 {
			return iam.Invalid
		}
		request = in
	} else {
		id, e = nonzeroID(r, "draftId")
		if e != nil {
			return e
		}
		expected, e = iam.Revision(r)
		if e != nil {
			return e
		}
		if iam.Decode(r, &patch) != nil || int64(patch.ExpectedRevision) != expected || len(patch.Items) > 200 || patch.RemoveItemIds != nil && len(*patch.RemoveItemIds) > 200 {
			return iam.Invalid
		}
		request = patch
	}
	check := func(tx pgx.Tx, id uuid.UUID) error { _, e := s.ipDraft(r, tx, id, true); return e }
	res, e := s.command(r, "ipam.draft."+r.Method+":"+id.String(), request, check, func(tx pgx.Tx) (commandResult, error) {
		var result commandResult
		if create {
			if e := s.checkDomainForProject(r, tx, in.ProjectId, in.DeploymentId, in.AddressDomainId, true); e != nil {
				return result, e
			}
			id = uuid.New()
			if _, e := tx.Exec(r.Context(), "INSERT INTO cmdb.ip_plan_draft(draft_id,tenant_id,project_id,deployment_id,address_domain_id,source_import_id) VALUES($1,$2,$3,$4,$5,$6)", id, iam.Current(r).TenantID, in.ProjectId, in.DeploymentId, in.AddressDomainId, in.SourceImportId); e != nil {
				return result, e
			}
			if e := storeIPItems(r, tx, id, in.Items, nil); e != nil {
				return result, e
			}
		} else {
			d, e := s.ipDraft(r, tx, id, true)
			if e != nil {
				return result, e
			}
			if d.State == "committed" {
				return result, failure(409, "DRAFT_COMMITTED", "Create a new draft to revise a committed plan")
			}
			if int64(d.Revision) != expected {
				return result, failure(412, "STALE_DRAFT", "The draft has been edited")
			}
			var rem []string
			if patch.RemoveItemIds != nil {
				rem = *patch.RemoveItemIds
			}
			if e = storeIPItems(r, tx, id, patch.Items, rem); e != nil {
				return result, e
			}
			if _, e = tx.Exec(r.Context(), "UPDATE cmdb.ip_plan_draft SET revision=revision+1,state='draft',validation=NULL WHERE draft_id=$1", id); e != nil {
				return result, e
			}
		}
		d, e := s.ipDraft(r, tx, id, false)
		if e != nil {
			return result, e
		}
		page, e := s.draftPage(r, tx, d)
		if e != nil {
			return result, e
		}
		raw, e := json.Marshal(c.CmdbIPPlanDraftResponse{Data: page})
		status := 200
		if create {
			status = 201
		}
		return commandResult{ID: id, Body: raw, Status: status}, e
	})
	if e != nil {
		return e
	}
	var saved c.CmdbIPPlanDraftResponse
	if e = json.Unmarshal(res.Body, &saved); e != nil {
		return e
	}
	etag(w, int64(saved.Data.Revision))
	iam.JSON(w, res.Status, res.Body)
	return nil
}

type ipAddressSpace struct {
	prefixes    map[uuid.UUID]c.CmdbPrefix
	byAddress   map[netip.Addr][]c.CmdbIPAssignment
	byInterface map[uuid.UUID][]c.CmdbIPAssignment
}

const assignmentJSON = `(jsonb_strip_nulls(jsonb_build_object('tenant_id',a.tenant_id,'project_id',a.project_id,'deployment_id',a.deployment_id,'assignment_id',a.assignment_id,'address_domain_id',a.address_domain_id,'interface_id',a.interface_id,'ip_address',host(a.address),'prefix_length',a.prefix_length,'address_family',CASE family(a.address) WHEN 4 THEN 'ipv4' ELSE 'ipv6' END,'address_usage',a.address_usage,'assignment_state',a.state,'fact_state',a.fact_state,'source_import_id',a.source_import_id,'shared_group_id',a.shared_group_id,'revision',a.revision,'revision_id',a.revision_id,'provenance_ref',a.provenance_ref))||jsonb_build_object('shared_group_id',a.shared_group_id))`

func ipSpace(r *http.Request, db database.DBTX, domain uuid.UUID) (ipAddressSpace, error) {
	space := ipAddressSpace{map[uuid.UUID]c.CmdbPrefix{}, map[netip.Addr][]c.CmdbIPAssignment{}, map[uuid.UUID][]c.CmdbIPAssignment{}}
	rows, e := db.Query(r.Context(), "SELECT "+prefixJSON+" FROM cmdb.ip_prefix p WHERE p.tenant_id=$1 AND p.address_domain_id=$2 AND p.valid_from<=now()", iam.Current(r).TenantID, domain)
	if e != nil {
		return space, e
	}
	for rows.Next() {
		var p c.CmdbPrefix
		if e = rows.Scan(&p); e != nil {
			rows.Close()
			return space, e
		}
		space.prefixes[p.PrefixId] = p
	}
	rows.Close()
	if e = rows.Err(); e != nil {
		return space, e
	}
	rows, e = db.Query(r.Context(), "SELECT "+assignmentJSON+" FROM cmdb.ip_assignment a WHERE a.tenant_id=$1 AND a.address_domain_id=$2 AND state<>'released'", iam.Current(r).TenantID, domain)
	if e != nil {
		return space, e
	}
	defer rows.Close()
	for rows.Next() {
		var a c.CmdbIPAssignment
		if e = rows.Scan(&a); e != nil {
			return space, e
		}
		ip := netip.MustParseAddr(a.IpAddress)
		space.byAddress[ip] = append(space.byAddress[ip], a)
		space.byInterface[a.InterfaceId] = append(space.byInterface[a.InterfaceId], a)
	}
	return space, rows.Err()
}

func availableHost(ip netip.Addr, prefix netip.Prefix, gateway *string) bool {
	if !prefix.Contains(ip) || ip.IsMulticast() || ip.IsUnspecified() || ip.Is4In6() || gateway != nil && *gateway == ip.String() {
		return false
	}
	// IPv6 subnet-router anycast is reserved on ordinary links; /127 and /128 remain usable.
	if ip.Is6() && prefix.Bits() < 127 && ip == prefix.Masked().Addr() {
		return false
	}
	if ip.Is4() && prefix.Bits() < 31 {
		if ip == prefix.Masked().Addr() || !prefix.Contains(ip.Next()) {
			return false
		}
	}
	return true
}

func loadDraftItems(r *http.Request, tx pgx.Tx, id uuid.UUID) ([]c.CmdbIPPlanDraftItem, error) {
	rows, e := tx.Query(r.Context(), "SELECT item FROM cmdb.ip_plan_draft_item WHERE draft_id=$1 ORDER BY item_id", id)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var out []c.CmdbIPPlanDraftItem
	for rows.Next() {
		var item c.CmdbIPPlanDraftItem
		if e = rows.Scan(&item); e != nil {
			return nil, e
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (s *Service) validateIPItems(r *http.Request, tx pgx.Tx, d ipDraft, items []c.CmdbIPPlanDraftItem) (c.CmdbIPPlanValidationResponse, error) {
	res := c.CmdbIPPlanValidationResponse{DraftId: d.DraftId, DraftRevision: d.Revision, Valid: true, Conflicts: []c.CmdbIPAMConflict{}, Warnings: []string{}, ValidatedAt: time.Now().UTC()}
	ids := make([]uuid.UUID, 0, len(items))
	for _, i := range items {
		ids = append(ids, i.InterfaceId)
	}
	rows, e := tx.Query(r.Context(), `SELECT DISTINCT i.ci_id FROM cmdb.network_interface_period i JOIN cmdb.project_ci_assignment p ON p.tenant_id=i.tenant_id AND p.ci_id=i.owner_asset_id WHERE i.tenant_id=$1 AND i.ci_id=ANY($2) AND p.project_id=$3 AND ($4::uuid IS NULL OR p.deployment_id=$4) AND i.recorded_to IS NULL AND i.valid_to IS NULL AND i.valid_from<=now() AND p.recorded_to IS NULL AND p.valid_to IS NULL AND p.valid_from<=now()`, d.Tenant, ids, d.ProjectId, d.DeploymentId)
	if e != nil {
		return res, e
	}
	found := map[uuid.UUID]bool{}
	for rows.Next() {
		var id uuid.UUID
		if e = rows.Scan(&id); e != nil {
			rows.Close()
			return res, e
		}
		found[id] = true
	}
	rows.Close()
	if e = rows.Err(); e != nil {
		return res, e
	}
	space, e := ipSpace(r, tx, d.AddressDomainId)
	if e != nil {
		return res, e
	}
	seen := map[netip.Addr]bool{}
	conflict := func(i c.CmdbIPPlanDraftItem, code, message string) {
		res.Valid = false
		res.ConflictCount++
		if len(res.Conflicts) < 200 {
			res.Conflicts = append(res.Conflicts, c.CmdbIPAMConflict{AddressDomainId: d.AddressDomainId, InterfaceCiId: &i.InterfaceId, IpAddress: i.IpAddress, ItemId: i.ItemId, Code: code, Message: message})
		} else {
			res.Truncated = true
		}
	}
	if len(items) == 0 {
		conflict(c.CmdbIPPlanDraftItem{}, "IPAM_EMPTY_DRAFT", "Add at least one interface address")
	}
	for _, i := range items {
		ip, ok := assignmentAddr(i.IpAddress, i.PrefixLength, i.AddressFamily)
		if !ok {
			conflict(i, "IPAM_INVALID_ADDRESS", "Address family or prefix length does not match")
			continue
		}
		if !found[i.InterfaceId] {
			conflict(i, "IPAM_INTERFACE_SCOPE", "Interface must belong to a host in this project and deployment")
			continue
		}
		if i.FactState != "planned" || i.AssignmentState != "planned" && i.AssignmentState != "reserved" && i.AssignmentState != "assigned" {
			conflict(i, "IPAM_INVALID_STATE", "Select a planned address allocation")
			continue
		}
		if i.AddressUsage != "unicast_exclusive" || i.SharedGroupId != nil {
			conflict(i, "IPAM_UNSUPPORTED_USAGE", "Shared IP needs registered, authorized membership")
			continue
		}
		validPrefix := false
		for _, p := range space.prefixes {
			net, _ := netip.ParsePrefix(p.Prefix)
			if net.Bits() == i.PrefixLength && availableHost(ip, net, p.GatewayIp) {
				validPrefix = true
				break
			}
		}
		if !validPrefix {
			conflict(i, "IPAM_PREFIX_UNAVAILABLE", "Register a matching prefix and choose an available host address")
			continue
		}
		if seen[ip] {
			conflict(i, "IPAM_DUPLICATE", "Address appears several times in this draft")
			continue
		}
		seen[ip] = true
		for _, a := range space.byAddress[ip] {
			if a.InterfaceId != i.InterfaceId || a.PrefixLength != i.PrefixLength || a.ProjectId == nil || *a.ProjectId != d.ProjectId || !sameID(a.DeploymentId, d.DeploymentId) {
				conflict(i, "IPAM_ADDRESS_OCCUPIED", "Address is occupied in this domain")
				break
			}
		}
	}
	return res, nil
}

func (s *Service) validateIPDraft(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "draftId")
	if e != nil {
		return e
	}
	var empty c.CmdbEmptyCommand
	if iam.Decode(r, &empty) != nil {
		return iam.Invalid
	}
	res, e := s.command(r, "ipam.draft.validate:"+id.String(), empty, func(tx pgx.Tx, _ uuid.UUID) error { _, e := s.ipDraft(r, tx, id, true); return e }, func(tx pgx.Tx) (commandResult, error) {
		var res commandResult
		d, e := s.ipDraft(r, tx, id, true)
		if e != nil {
			return res, e
		}
		items, e := loadDraftItems(r, tx, id)
		if e != nil {
			return res, e
		}
		v, e := s.validateIPItems(r, tx, d, items)
		if e != nil {
			return res, e
		}
		raw, e := json.Marshal(v)
		if e != nil {
			return res, e
		}
		if d.State != "committed" {
			_, e = tx.Exec(r.Context(), "UPDATE cmdb.ip_plan_draft SET validation=$2,state=CASE WHEN $3 THEN 'validated' ELSE 'draft' END WHERE draft_id=$1", id, raw, v.Valid)
		}
		return commandResult{Body: raw, ID: id, Status: 200}, e
	})
	if e == nil {
		iam.JSON(w, res.Status, res.Body)
	}
	return e
}
