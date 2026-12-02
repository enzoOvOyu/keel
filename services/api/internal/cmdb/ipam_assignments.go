package cmdb

import (
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgconn"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
)

func (s *Service) listIPAssignments(w http.ResponseWriter, r *http.Request) error {
	tenant, grants, e := s.ipamGrants(r)
	if e != nil {
		return e
	}
	args := r.URL.Query()
	iid := args.Get("interface_id")
	if r.PathValue("interfaceId") != "" {
		iid = r.PathValue("interfaceId")
	}
	optional := func(v string) (*uuid.UUID, error) {
		if v == "" {
			return nil, nil
		}
		id, e := uuid.Parse(v)
		if e != nil || id == uuid.Nil {
			return nil, iam.Invalid
		}
		return &id, nil
	}
	iface, e := optional(iid)
	if e != nil {
		return e
	}
	domain, e := optional(args.Get("address_domain_id"))
	if e != nil {
		return e
	}
	state := args.Get("assignment_state")
	if state != "" && !c.CmdbAssignmentState(state).Valid() {
		return iam.Invalid
	}
	p := iam.Current(r)
	cur, b, limit, e := catalogCursor(r, "assignments:"+iid+":"+args.Get("address_domain_id")+":"+state+":"+string(grants)+":"+pointerScope(p.ProjectID)+":"+pointerScope(p.DeploymentID))
	if e != nil {
		return e
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT a.assignment_id,`+assignmentJSON+` FROM cmdb.ip_assignment a JOIN cmdb.ip_address_domain d USING(tenant_id,address_domain_id)
 WHERE a.tenant_id=$1 AND `+addressDomainVisible+` AND ($2 OR EXISTS(SELECT 1 FROM jsonb_to_recordset($3::jsonb) g(project_id uuid,deployment_id uuid) WHERE g.project_id=a.project_id AND (g.deployment_id IS NULL OR g.deployment_id=a.deployment_id)))
 AND ($4::uuid IS NULL OR a.interface_id=$4) AND ($5::uuid IS NULL OR a.address_domain_id=$5) AND ($6='' OR a.state=$6)
 AND ($7::uuid IS NULL OR a.project_id=$7) AND ($8::uuid IS NULL OR a.deployment_id=$8) AND a.assignment_id>$9 ORDER BY a.assignment_id LIMIT $10`, p.TenantID, tenant, grants, iface, domain, state, p.ProjectID, p.DeploymentID, cur.ID, limit+1)
	if e != nil {
		return e
	}
	defer rows.Close()
	return ipamPage(w, rows, b, limit)
}
func pointerScope(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return id.String()
}

func (s *Service) createIPAssignments(w http.ResponseWriter, r *http.Request) error {
	bulk := strings.HasSuffix(r.URL.Path, "/bulk")
	var inputs []c.CmdbIPAssignmentCreate
	if bulk {
		var req c.CmdbIPAssignmentBulkCreate
		if iam.Decode(r, &req) != nil {
			return iam.Invalid
		}
		inputs = req.Items
	} else {
		var req c.CmdbIPAssignmentCreate
		if iam.Decode(r, &req) != nil {
			return iam.Invalid
		}
		inputs = []c.CmdbIPAssignmentCreate{req}
	}
	if len(inputs) == 0 || len(inputs) > 200 {
		return iam.Invalid
	}
	type scopeGroup struct {
		draft ipDraft
		items []c.CmdbIPPlanDraftItem
	}
	scopes := map[string]*scopeGroup{}
	var keys []string
	for n, i := range inputs {
		project := i.ProjectId
		if project == nil {
			project = iam.Current(r).ProjectID
		}
		if project == nil || iam.Current(r).TenantID == nil {
			return iam.Invalid
		}
		if !i.FactState.Valid() || (i.FactState != "planned" && (i.ProvenanceRef == nil || *i.ProvenanceRef == "")) {
			return iam.Invalid
		}
		key := i.AddressDomainId.String() + "/" + project.String() + "/" + pointerScope(i.DeploymentId)
		g := scopes[key]
		if g == nil {
			g = &scopeGroup{draft: ipDraft{Tenant: *iam.Current(r).TenantID, CmdbIPPlanDraft: c.CmdbIPPlanDraft{ProjectId: *project, DeploymentId: i.DeploymentId, AddressDomainId: i.AddressDomainId}}}
			scopes[key] = g
			keys = append(keys, key)
		}
		g.items = append(g.items, c.CmdbIPPlanDraftItem{ItemId: strconv.Itoa(n + 1), FactState: "planned", AddressFamily: i.AddressFamily, AddressUsage: i.AddressUsage, AssignmentState: i.AssignmentState, InterfaceId: i.InterfaceId, IpAddress: i.IpAddress, PrefixLength: i.PrefixLength, SharedGroupId: i.SharedGroupId, ProvenanceRef: i.ProvenanceRef})
	}
	// Acquire domain locks in stable order and read occupied addresses once per scope.
	slices.Sort(keys)
	auth := func(tx pgx.Tx, _ uuid.UUID) error {
		for _, key := range keys {
			d := scopes[key].draft
			if e := s.checkDomainForProject(r, tx, d.ProjectId, d.DeploymentId, d.AddressDomainId, true); e != nil {
				return e
			}
		}
		return nil
	}
	res, e := s.command(r, "ipam.assignments.create:"+strconv.FormatBool(bulk), inputs, auth, func(tx pgx.Tx) (commandResult, error) {
		var result commandResult
		if e := auth(tx, uuid.Nil); e != nil {
			return result, e
		}
		for _, key := range keys {
			g := scopes[key]
			v, e := s.validateIPItems(r, tx, g.draft, g.items)
			if e != nil {
				return result, e
			}
			if !v.Valid {
				return result, &ipConflict{v}
			}
		}
		summary := c.CmdbBulkResult{BatchId: uuid.New(), AcceptedCount: len(inputs), Items: []c.CmdbBulkItemResult{}}
		for index, i := range inputs {
			project := i.ProjectId
			if project == nil {
				project = iam.Current(r).ProjectID
			}
			id := uuid.New()
			var raw []byte
			e := tx.QueryRow(r.Context(), `INSERT INTO cmdb.ip_assignment AS a(assignment_id,tenant_id,project_id,deployment_id,address_domain_id,interface_id,address,prefix_length,address_usage,state,fact_state,provenance_ref,source_import_id,revision_id) VALUES($1,$2,$3,$4,$5,$6,$7::inet,$8,$9,$10,$11,$12,$13,$14) RETURNING jsonb_build_object('data',`+assignmentJSON+`)`, id, iam.Current(r).TenantID, project, i.DeploymentId, i.AddressDomainId, i.InterfaceId, i.IpAddress, i.PrefixLength, i.AddressUsage, i.AssignmentState, i.FactState, i.ProvenanceRef, i.SourceImportId, uuid.New()).Scan(&raw)
			if e != nil {
				var dup *pgconn.PgError
				if errors.As(e, &dup) && dup.Code == "23505" {
					return result, failure(409, "IPAM_ADDRESS_OCCUPIED", "The address already has an active assignment in this domain")
				}
				return result, e
			}
			if e = s.componentChange(r, tx, i.InterfaceId, 1, "IPAddressAssigned", []string{"ip_assignment"}); e != nil {
				return result, e
			}
			if !bulk {
				return commandResult{ID: id, Status: 201, Body: raw}, nil
			}
			summary.Items = append(summary.Items, c.CmdbBulkItemResult{ItemId: strconv.Itoa(index + 1), ResultRef: &id, Status: "succeeded"})
			summary.SucceededCount++
		}
		raw, e := json.Marshal(summary)
		return commandResult{ID: summary.BatchId, Status: 200, Body: raw}, e
	})
	if conflict, ok := e.(*ipConflict); ok {
		iam.JSON(w, 409, map[string]any{"error": map[string]any{"code": "IPAM_CONFLICT", "message": "Review conflicting addresses", "details": conflict.CmdbIPPlanValidationResponse}})
		return nil
	}
	if e == nil {
		if !bulk {
			etag(w, 1)
		}
		iam.JSON(w, res.Status, res.Body)
	}
	return e
}

func (s *Service) readIPAssignment(r *http.Request, tx database.DBTX, id uuid.UUID) (a c.CmdbIPAssignment, err error) {
	err = tx.QueryRow(r.Context(), "SELECT "+assignmentJSON+" FROM cmdb.ip_assignment a WHERE tenant_id=$1 AND assignment_id=$2 FOR UPDATE", iam.Current(r).TenantID, id).Scan(&a)
	if err != nil {
		return
	}
	err = s.checkDomainForProject(r, tx, *a.ProjectId, a.DeploymentId, a.AddressDomainId, true)
	return
}
func (s *Service) updateIPAssignment(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "assignmentId")
	if e != nil {
		return e
	}
	expected, e := iam.Revision(r)
	if e != nil {
		return e
	}
	var patch c.CmdbIPAssignmentPatch
	var close c.CmdbTemporalClose
	release := r.Method == http.MethodPost
	if release {
		if iam.Decode(r, &close) != nil || close.EffectiveAt.IsZero() || close.EffectiveAt.After(time.Now()) || strings.TrimSpace(close.Reason) == "" {
			return iam.Invalid
		}
	} else if iam.Decode(r, &patch) != nil || patch.AssignmentState != nil && (!patch.AssignmentState.Valid() || *patch.AssignmentState == "released") || patch.FactState != nil && (!patch.FactState.Valid() || *patch.FactState == "expected") {
		return iam.Invalid
	}
	apply := func(tx pgx.Tx) (commandResult, error) {
		var res commandResult
		a, e := s.readIPAssignment(r, tx, id)
		if e != nil {
			return res, e
		}
		if a.Revision == nil || int64(*a.Revision) != expected {
			return res, failure(412, "STALE_ASSIGNMENT", "Refresh the assignment revision")
		}
		if a.AssignmentState == "released" {
			return res, iam.Conflict
		}
		if release {
			a.AssignmentState = "released"
		} else {
			if patch.AssignmentState != nil {
				a.AssignmentState = *patch.AssignmentState
			}
			if patch.ProvenanceRef != nil {
				a.ProvenanceRef = patch.ProvenanceRef
			}
			if patch.FactState != nil {
				a.FactState = c.CmdbIPAssignmentFactState(*patch.FactState)
			}
		}
		if a.FactState != "planned" && (a.ProvenanceRef == nil || strings.TrimSpace(*a.ProvenanceRef) == "") {
			return res, iam.Invalid
		}
		var raw []byte
		e = tx.QueryRow(r.Context(), "UPDATE cmdb.ip_assignment AS a SET state=$2,fact_state=$3,provenance_ref=$4,revision=revision+1,revision_id=$5 WHERE assignment_id=$1 RETURNING jsonb_build_object('data',"+assignmentJSON+")", id, a.AssignmentState, a.FactState, a.ProvenanceRef, uuid.New()).Scan(&raw)
		if e == nil {
			e = s.componentChange(r, tx, a.InterfaceId, expected+1, "IPAssignmentChanged", []string{"ip_assignment"})
		}
		return commandResult{ID: id, Status: 200, Body: raw}, e
	}
	var result commandResult
	if release {
		result, e = s.command(r, "ipam.assignment.release:"+id.String(), []any{expected, close}, func(tx pgx.Tx, _ uuid.UUID) error { _, err := s.readIPAssignment(r, tx, id); return err }, apply)
	} else {
		e = s.IAM.Transaction(r, "ipam.assignment.patch", id.String(), func(tx pgx.Tx) error { var err error; result, err = apply(tx); return err })
	}
	if e == nil {
		etag(w, expected+1)
		iam.JSON(w, 200, result.Body)
	}
	return e
}
