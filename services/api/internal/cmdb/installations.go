package cmdb

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
	"net/http"
	"slices"
	"strings"
	"time"
)

const slotJSON = `jsonb_build_object('ci_id',s.ci_id,'parent_asset_id',s.root_asset_id,'parent_ci_id',s.parent_ci_id,'slot_name',s.slot_name,'slot_type',s.slot_type,'position',s.position,'supported_component_types',s.supported_component_types,'capacity',1,'provenance',s.provenance)`
const installationJSON = `jsonb_build_object('installation_id',p.installation_id,'component_id',p.component_id,'slot_id',p.slot_id,'valid_from',p.valid_from,'valid_to',p.valid_to,'recorded_from',p.recorded_from,'recorded_to',p.recorded_to,'revision',p.revision,'evidence_ref',p.evidence_ref,'slot_name',(SELECT slot_name FROM cmdb.hardware_slot s WHERE s.tenant_id=p.tenant_id AND s.ci_id=p.slot_id),'component_display_name',(SELECT display_name FROM cmdb.ci c WHERE c.tenant_id=p.tenant_id AND c.ci_id=p.component_id))`

func (s *Service) physicalSlots(w http.ResponseWriter, r *http.Request) error {
	asset, e := nonzeroID(r, "assetId")
	if e != nil {
		return e
	}
	scope, e := s.authorize(r, s.IAM.Pool, asset, "cmdb.assets.read")
	if e != nil {
		return e
	}
	cursor, binding, limit, e := catalogCursor(r, "slots:"+asset.String()+":"+r.URL.Query().Get("valid_at")+":"+r.URL.Query().Get("known_at"))
	if e != nil {
		return e
	}
	valid, known, e := hardwareTimes(r, cursor.Key)
	if e != nil {
		return e
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT `+slotJSON+` FROM cmdb.hardware_slot s WHERE s.tenant_id=$1 AND s.root_asset_id=$2 AND s.ci_id>$3 AND s.created_at<=$4 AND s.created_at<=$5 ORDER BY s.ci_id LIMIT $6`, scope.Tenant, asset, cursor.ID, valid, known, limit+1)
	if e != nil {
		return e
	}
	defer rows.Close()
	out := contract.CmdbPhysicalSlotListResponse{Items: []contract.CmdbPhysicalSlot{}}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return e
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		var item contract.CmdbPhysicalSlot
		if e = json.Unmarshal(raw, &item); e != nil {
			return e
		}
		out.Items = append(out.Items, item)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if out.HasMore {
		out.NextCursor = nextCatalogCursor(binding, hardwareTimeKey(valid, known), out.Items[len(out.Items)-1].CiId)
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) installations(w http.ResponseWriter, r *http.Request) error {
	asset, e := nonzeroID(r, "assetId")
	if e != nil {
		return e
	}
	scope, e := s.authorize(r, s.IAM.Pool, asset, "cmdb.assets.read")
	if e != nil {
		return e
	}
	cursor, binding, limit, e := catalogCursor(r, "installations:"+asset.String()+":"+r.URL.Query().Get("valid_at")+":"+r.URL.Query().Get("known_at"))
	if e != nil {
		return e
	}
	valid, known, e := hardwareTimes(r, cursor.Key)
	if e != nil {
		return e
	}
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT `+installationJSON+` FROM cmdb.component_installation p WHERE p.tenant_id=$1 AND p.asset_id=$2 AND p.installation_id>$3 AND tstzrange(p.valid_from,p.valid_to,'[)') @> $4::timestamptz AND tstzrange(p.recorded_from,p.recorded_to,'[)') @> $5::timestamptz ORDER BY p.installation_id LIMIT $6`, scope.Tenant, asset, cursor.ID, valid, known, limit+1)
	if e != nil {
		return e
	}
	defer rows.Close()
	out := contract.CmdbComponentInstallationListResponse{Items: []contract.CmdbComponentInstallation{}}
	for rows.Next() {
		var raw []byte
		if e = rows.Scan(&raw); e != nil {
			return e
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		var item contract.CmdbComponentInstallation
		if e = json.Unmarshal(raw, &item); e != nil {
			return e
		}
		out.Items = append(out.Items, item)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if out.HasMore {
		out.NextCursor = nextCatalogCursor(binding, hardwareTimeKey(valid, known), out.Items[len(out.Items)-1].InstallationId)
	}
	iam.JSON(w, 200, out)
	return nil
}
func manualHardwareProvenance(now time.Time, evidence string) []byte {
	raw, _ := json.Marshal([]contract.CmdbProvenanceRef{{SourceSystem: "manual", SourceRevisionId: uuid.NewString(), EvidenceRef: evidence, ObservedAt: now, ReceivedAt: now, AuthorityPolicyRevision: uuid.MustParse("14ec8826-7a61-5f34-8d75-d6847ed5d260")}})
	return raw
}

// All slot/installation writes serialize on the authorized root before touching component identities.
func (s *Service) hardwareCommand(w http.ResponseWriter, r *http.Request, op string, input any, apply func(pgx.Tx, uuid.UUID, uuid.UUID, time.Time, int64) (any, error)) error {
	asset, e := nonzeroID(r, "assetId")
	if e != nil {
		return e
	}
	revision, e := iam.Revision(r)
	if e != nil {
		return e
	}
	if _, e = s.authorize(r, s.IAM.Pool, asset, "cmdb.assets.update"); e != nil {
		return e
	}
	payload := struct {
		Asset    uuid.UUID
		Target   string
		Revision int64
		Input    any
	}{asset, r.PathValue("installationId"), revision, input}
	result, e := s.command(r, op, payload, func(tx pgx.Tx, _ uuid.UUID) error { _, e := s.authorize(r, tx, asset, "cmdb.assets.update"); return e }, func(tx pgx.Tx) (commandResult, error) {
		tenant := *iam.Current(r).TenantID
		ci, e := database.New(tx).CMDBLockCI(r.Context(), database.CMDBLockCIParams{TenantID: tenant, CiID: asset})
		if e != nil {
			return commandResult{}, e
		}
		if _, e = s.authorize(r, tx, asset, "cmdb.assets.update"); e != nil {
			return commandResult{}, e
		}
		if e = s.writeScope(r, tx, asset); e != nil {
			return commandResult{}, e
		}
		if ci.Revision != revision {
			return commandResult{}, failure(412, "REVISION_MISMATCH", "Refresh the asset before changing hardware")
		}
		var now time.Time
		if e = tx.QueryRow(r.Context(), `SELECT clock_timestamp()`).Scan(&now); e != nil {
			return commandResult{}, e
		}
		out, e := apply(tx, tenant, asset, now, revision+1)
		if e != nil {
			return commandResult{}, e
		}
		if _, e = tx.Exec(r.Context(), `UPDATE cmdb.ci SET revision=revision+1,updated_at=$3 WHERE tenant_id=$1 AND ci_id=$2`, tenant, asset, now); e != nil {
			return commandResult{}, e
		}
		if e = s.change(r, tx, asset, revision+1, op, []string{"hardware_structure"}); e != nil {
			return commandResult{}, e
		}
		raw, e := json.Marshal(out)
		status := 201
		if r.PathValue("installationId") != "" || r.Method == "PUT" {
			status = 200
		}
		return commandResult{ID: asset, Status: status, Body: raw}, e
	})
	if e != nil {
		return e
	}
	etag(w, revision+1)
	iam.JSON(w, result.Status, result.Body)
	return nil
}
func (s *Service) createPhysicalSlot(w http.ResponseWriter, r *http.Request) error {
	var in contract.CmdbPhysicalSlotCreate
	if iam.Decode(r, &in) != nil || strings.TrimSpace(in.SlotName) == "" || strings.TrimSpace(in.SlotType) == "" || strings.TrimSpace(in.EvidenceRef) == "" || len(in.SupportedComponentTypes) == 0 {
		return iam.Invalid
	}
	for _, kind := range in.SupportedComponentTypes {
		if !slices.Contains([]string{"cpu", "gpu", "memory", "nic", "hca", "dpu", "nvswitch", "pcie_switch", "drive", "storage_controller", "psu", "fan", "optic", "board", "tray_module", "other"}, kind) {
			return iam.Invalid
		}
	}
	return s.hardwareCommand(w, r, "PhysicalSlotRecorded", in, func(tx pgx.Tx, tenant, asset uuid.UUID, now time.Time, revision int64) (any, error) {
		parent := asset
		if in.ParentCiId != nil {
			parent = *in.ParentCiId
		}
		if parent != asset {
			var exists bool
			if e := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cmdb.hardware_component_period WHERE tenant_id=$1 AND ci_id=$2 AND root_asset_id=$3 AND recorded_to IS NULL AND tstzrange(valid_from,valid_to,'[)') @> $4::timestamptz)`, tenant, parent, asset, now).Scan(&exists); e != nil {
				return nil, e
			}
			if !exists {
				return nil, failure(422, "SLOT_PARENT_MISMATCH", "Select an actual parent component in this Host")
			}
		}
		id := uuid.New()
		if _, e := tx.Exec(r.Context(), `INSERT INTO cmdb.ci(ci_id,tenant_id,ci_type,display_name,lifecycle_state) VALUES($1,$2,'hardware_slot',$3,'inventoried')`, id, tenant, in.SlotName); e != nil {
			return nil, e
		}
		position := ""
		if in.Position != nil {
			position = *in.Position
		}
		var raw []byte
		e := tx.QueryRow(r.Context(), `INSERT INTO cmdb.hardware_slot AS s(tenant_id,ci_id,root_asset_id,parent_ci_id,slot_name,slot_type,position,supported_component_types,provenance,created_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING `+slotJSON, tenant, id, asset, parent, in.SlotName, in.SlotType, position, in.SupportedComponentTypes, manualHardwareProvenance(now, in.EvidenceRef), now).Scan(&raw)
		if e != nil {
			return nil, e
		}
		var item contract.CmdbPhysicalSlot
		e = json.Unmarshal(raw, &item)
		return contract.CmdbPhysicalSlotResponse{Data: item, AssetRevision: int(revision)}, e
	})
}
func closeInstallation(r *http.Request, tx pgx.Tx, tenant, id uuid.UUID, effective, known time.Time, reason, evidence string) error {
	_, e := tx.Exec(r.Context(), `WITH closed AS(UPDATE cmdb.component_installation SET recorded_to=$4 WHERE tenant_id=$1 AND installation_id=$2 AND recorded_to IS NULL AND (valid_to IS NULL OR valid_to>$3) RETURNING *) INSERT INTO cmdb.component_installation(period_id,installation_id,tenant_id,asset_id,component_id,slot_id,valid_from,valid_to,recorded_from,revision,reason,evidence_ref) SELECT gen_random_uuid(),installation_id,tenant_id,asset_id,component_id,slot_id,valid_from,$3,$4,revision+1,$5,$6 FROM closed WHERE valid_from<$3`, tenant, id, effective, known, reason, evidence)
	return e
}

// Installation modifies physical containment explicitly, without changing immutable component identity.
func (s *Service) placeComponent(r *http.Request, tx pgx.Tx, tenant, asset, component, parent uuid.UUID, slot *uuid.UUID, effective, known time.Time, evidence string) error {
	var period uuid.UUID
	var start time.Time
	var state string
	var revision int64
	e := tx.QueryRow(r.Context(), `SELECT p.period_id,p.valid_from,p.fact_state,c.revision FROM cmdb.hardware_component_period p JOIN cmdb.ci c USING(tenant_id,ci_id) WHERE p.tenant_id=$1 AND p.ci_id=$2 AND p.root_asset_id=$3 AND p.recorded_to IS NULL AND p.valid_to IS NULL FOR UPDATE OF p,c`, tenant, component, asset).Scan(&period, &start, &state, &revision)
	if e != nil {
		return e
	}
	if effective.Before(start) || state == "verified" {
		return failure(409, "INSTALLATION_TIME_CONFLICT", "Installation must follow current observed hardware; verified facts need their authority workflow")
	}
	var cycle bool
	e = tx.QueryRow(r.Context(), `WITH RECURSIVE ancestors(id,parent) AS(SELECT ci_id,parent_ci_id FROM cmdb.hardware_component_period WHERE tenant_id=$1 AND ci_id=$2 AND recorded_to IS NULL AND tstzrange(valid_from,valid_to,'[)') @> $4::timestamptz UNION SELECT p.ci_id,p.parent_ci_id FROM cmdb.hardware_component_period p JOIN ancestors a ON p.ci_id=a.parent WHERE p.tenant_id=$1 AND p.recorded_to IS NULL AND tstzrange(p.valid_from,p.valid_to,'[)') @> $4::timestamptz) SELECT $2=$3 OR EXISTS(SELECT 1 FROM ancestors WHERE id=$3 OR parent=$3)`, tenant, parent, component, effective).Scan(&cycle)
	if e != nil {
		return e
	}
	if cycle {
		return failure(409, "COMPONENT_CYCLE", "A component cannot be installed below itself")
	}
	if _, e = tx.Exec(r.Context(), `UPDATE cmdb.hardware_component_period SET recorded_to=$2 WHERE period_id=$1`, period, known); e != nil {
		return e
	}
	if _, e = tx.Exec(r.Context(), `INSERT INTO cmdb.hardware_component_period(period_id,tenant_id,ci_id,root_asset_id,parent_ci_id,model_revision_id,slot_id,fact_state,provenance,valid_from,valid_to,recorded_from) SELECT gen_random_uuid(),tenant_id,ci_id,root_asset_id,parent_ci_id,model_revision_id,slot_id,fact_state,provenance,valid_from,$2,$3 FROM cmdb.hardware_component_period WHERE period_id=$1 AND valid_from<$2`, period, effective, known); e != nil {
		return e
	}
	if _, e = tx.Exec(r.Context(), `INSERT INTO cmdb.hardware_component_period(period_id,tenant_id,ci_id,root_asset_id,parent_ci_id,model_revision_id,slot_id,fact_state,provenance,valid_from,recorded_from) SELECT gen_random_uuid(),tenant_id,ci_id,root_asset_id,$4,model_revision_id,$5,fact_state,$6::jsonb||provenance,$2,$3 FROM cmdb.hardware_component_period WHERE period_id=$1`, period, effective, known, parent, slot, manualHardwareProvenance(known, evidence)); e != nil {
		return e
	}
	if _, e = tx.Exec(r.Context(), `UPDATE cmdb.ci SET revision=revision+1,updated_at=$3 WHERE tenant_id=$1 AND ci_id=$2`, tenant, component, known); e != nil {
		return e
	}
	return s.componentChange(r, tx, component, revision+1, "ComponentInstallationChanged", []string{"slot_id", "parent_ci_id"})
}
func (s *Service) installComponent(w http.ResponseWriter, r *http.Request) error {
	var in contract.CmdbComponentInstallationCreate
	if iam.Decode(r, &in) != nil || in.ComponentCiId == uuid.Nil || in.SlotCiId == uuid.Nil || in.FactState != "observed" || strings.TrimSpace(in.SourceRef) == "" {
		return iam.Invalid
	}
	return s.hardwareCommand(w, r, "ComponentInstalled", in, func(tx pgx.Tx, tenant, asset uuid.UUID, now time.Time, _ int64) (any, error) {
		effective := now
		if in.InstalledAt != nil {
			effective = in.InstalledAt.UTC()
		}
		if effective.After(now) {
			return nil, failure(422, "INSTALLATION_TIME_CONFLICT", "Observed installation cannot be in the future")
		}
		var parent uuid.UUID
		var allowed []string
		var created time.Time
		e := tx.QueryRow(r.Context(), `SELECT parent_ci_id,supported_component_types,created_at FROM cmdb.hardware_slot WHERE tenant_id=$1 AND root_asset_id=$2 AND ci_id=$3`, tenant, asset, in.SlotCiId).Scan(&parent, &allowed, &created)
		if e != nil {
			return nil, e
		}
		if effective.Before(created) {
			return nil, failure(422, "INSTALLATION_TIME_CONFLICT", "Installation cannot precede the evidenced slot")
		}
		var kind string
		if e = tx.QueryRow(r.Context(), `SELECT component_type FROM cmdb.hardware_component WHERE tenant_id=$1 AND ci_id=$2`, tenant, in.ComponentCiId).Scan(&kind); e != nil {
			return nil, e
		}
		if !slices.Contains(allowed, kind) {
			return nil, failure(422, "SLOT_TYPE_MISMATCH", "Component type is not supported by this slot")
		}
		var previous, oldInstallation uuid.UUID
		e = tx.QueryRow(r.Context(), `SELECT component_id,installation_id FROM cmdb.component_installation WHERE tenant_id=$1 AND slot_id=$2 AND recorded_to IS NULL AND valid_to IS NULL`, tenant, in.SlotCiId).Scan(&previous, &oldInstallation)
		if e != nil && e != pgx.ErrNoRows {
			return nil, e
		}
		if e == nil {
			if in.ReplacesComponentCiId == nil || *in.ReplacesComponentCiId != previous || previous == in.ComponentCiId {
				return nil, failure(409, "SLOT_OCCUPIED", "Explicitly confirm the current component to replace")
			}
			if e = closeInstallation(r, tx, tenant, oldInstallation, effective, now, "Replaced", in.SourceRef); e != nil {
				return nil, e
			}
			if e = s.placeComponent(r, tx, tenant, asset, previous, parent, nil, effective, now, in.SourceRef); e != nil {
				return nil, e
			}
		} else if in.ReplacesComponentCiId != nil {
			return nil, failure(409, "SLOT_OCCUPANT_CHANGED", "The expected occupant is no longer installed")
		}
		if e = s.placeComponent(r, tx, tenant, asset, in.ComponentCiId, parent, &in.SlotCiId, effective, now, in.SourceRef); e != nil {
			return nil, e
		}
		id := uuid.New()
		var raw []byte
		e = tx.QueryRow(r.Context(), `INSERT INTO cmdb.component_installation AS p(period_id,installation_id,tenant_id,asset_id,component_id,slot_id,valid_from,recorded_from,evidence_ref) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING `+installationJSON, uuid.New(), id, tenant, asset, in.ComponentCiId, in.SlotCiId, effective, now, in.SourceRef).Scan(&raw)
		if e != nil {
			return nil, e
		}
		var item contract.CmdbComponentInstallation
		e = json.Unmarshal(raw, &item)
		return contract.CmdbComponentInstallationResponse{Data: item}, e
	})
}
func (s *Service) removeComponent(w http.ResponseWriter, r *http.Request) error {
	id, e := nonzeroID(r, "installationId")
	if e != nil {
		return e
	}
	var in contract.CmdbInstallationClose
	if iam.Decode(r, &in) != nil || strings.TrimSpace(in.Reason) == "" || strings.TrimSpace(in.EvidenceRef) == "" {
		return iam.Invalid
	}
	return s.hardwareCommand(w, r, "ComponentRemoved", in, func(tx pgx.Tx, tenant, asset uuid.UUID, now time.Time, _ int64) (any, error) {
		var raw []byte
		e := tx.QueryRow(r.Context(), `SELECT `+installationJSON+` FROM cmdb.component_installation p WHERE tenant_id=$1 AND asset_id=$2 AND installation_id=$3 AND recorded_to IS NULL AND valid_to IS NULL`, tenant, asset, id).Scan(&raw)
		if e != nil {
			return nil, e
		}
		var item contract.CmdbComponentInstallation
		if e = json.Unmarshal(raw, &item); e != nil {
			return nil, e
		}
		if e = closeInstallation(r, tx, tenant, id, now, now, in.Reason, in.EvidenceRef); e != nil {
			return nil, e
		}
		if e = s.placeComponent(r, tx, tenant, asset, item.ComponentId, asset, nil, now, now, in.EvidenceRef); e != nil {
			return nil, e
		}
		item.ValidTo = &now
		item.RecordedFrom = now
		item.Revision++
		return contract.CmdbComponentInstallationResponse{Data: item}, nil
	})
}
