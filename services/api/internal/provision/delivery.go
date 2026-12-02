package provision

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	h "keel/services/api/internal/platform/httpapi"
)

type DeliveryEvidence struct {
	AssetID     uuid.UUID   `json:"asset_id"`
	Serial      string      `json:"serial"`
	SoftwareIDs []uuid.UUID `json:"software_ids"`
	NetworkIDs  []uuid.UUID `json:"network_ids,omitempty"`
	GPUUUIDs    []string    `json:"gpu_uuids"`
}

type deliveryBaselineEvidence struct {
	DeliveryEvidence
	BaselineID        uuid.UUID  `json:"baseline_id"`
	ImplementationRun *uuid.UUID `json:"implementation_run_id,omitempty"`
}

type frozenDelivery struct {
	Delivery    h.ProvisionDelivery
	ValidAt     time.Time
	Revision    *uuid.UUID
	PublishedAt *time.Time
	Hash        string
	Evidence    []DeliveryEvidence
}

const deliveryJoins = ` FROM provision.delivery d JOIN provision.install_batch b USING(batch_id)
 JOIN provision.install_manifest m USING(manifest_id)`
const deliveryColumns = `d.delivery_id,d.batch_id,m.release_id,m.cmdb_revision_id,d.cmdb_revision_id,d.asset_ids,d.delivered_at,m.target_count`

func scanDelivery(row pgx.Row) (out h.ProvisionDelivery, err error) {
	err = row.Scan(&out.DeliveryId, &out.BatchId, &out.ReleaseId, &out.PlanningRevisionId, &out.CmdbRevisionId, &out.AssetIds, &out.DeliveredAt, &out.PlannedTargetCount)
	return out, visibleRowError(err)
}

func savedDelivery(r *http.Request, db queryRow, p *iam.Principal, id uuid.UUID) (out frozenDelivery, err error) {
	var evidence json.RawMessage
	err = db.QueryRow(r.Context(), `SELECT d.delivery_id,d.batch_id,m.release_id,m.cmdb_revision_id,d.cmdb_revision_id,d.asset_ids,d.delivered_at,
	 d.valid_at,d.request_hash,d.evidence,m.target_count`+deliveryJoins+` WHERE `+scopedManifest+` AND d.delivery_id=$4`,
		p.TenantID, p.ProjectID, p.DeploymentID, id).
		Scan(&out.Delivery.DeliveryId, &out.Delivery.BatchId, &out.Delivery.ReleaseId, &out.Delivery.PlanningRevisionId, &out.Revision,
			&out.Delivery.AssetIds, &out.PublishedAt, &out.ValidAt, &out.Hash, &evidence, &out.Delivery.PlannedTargetCount)
	if err != nil {
		return out, err
	}
	err = json.Unmarshal(evidence, &out.Evidence)
	if out.Revision != nil && out.PublishedAt != nil {
		out.Delivery.CmdbRevisionId = *out.Revision
		out.Delivery.DeliveredAt = *out.PublishedAt
	}
	return out, err
}

func (s *Service) publishDelivery(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.approve")
	if err != nil {
		return err
	}
	key, err := requestKey(r)
	if err != nil {
		return err
	}
	var in h.ProvisionDeliveryCreate
	if err = iam.Decode(r, &in); err != nil {
		return err
	}
	if in.BatchId == uuid.Nil || !sortedIDs(in.TargetIds) {
		return iam.Invalid
	}
	if s.CheckDeliveryEvidence == nil || s.CaptureRevision == nil || s.VerifyDeliverySnapshot == nil {
		return iam.Unavailable
	}
	id := uuid.NewSHA1(*p.ProjectID, []byte("delivery:"+p.UserID.String()+":"+key))
	hash := fingerprintJSON(in)
	saved, err := savedDelivery(r, s.IAM.Pool, p, id)
	if errors.Is(err, pgx.ErrNoRows) {
		saved, err = s.freezeDelivery(r, p, id, hash, in)
	}
	if err != nil {
		return err
	}
	if saved.Hash != hash {
		return iam.Conflict
	}
	if saved.Revision != nil {
		iam.JSON(w, 201, saved.Delivery)
		return nil
	}
	// Recover the same request and the same CMDB snapshot if an earlier
	// capture succeeded but saving the delivery acknowledgement failed.
	assets := saved.Delivery.AssetIds
	snapshot, err := s.CaptureRevision(r.Context(), *p, "provision:delivery:"+id.String(), c.CmdbRevisionCreate{
		ProjectId: *p.ProjectID, DeploymentId: p.DeploymentID, ValidAt: saved.ValidAt, AssetIds: &assets,
		SourceRevisionIds: []string{"provision-delivery:" + id.String(), "kickoff:" + saved.Delivery.ReleaseId.String()},
	})
	if err != nil {
		return err
	}
	revision := snapshot.CmdbRevision.RevisionId
	if err = s.VerifyDeliverySnapshot(r.Context(), *p, revision, saved.Evidence); err != nil {
		return err
	}
	var out h.ProvisionDelivery
	err = s.IAM.Transaction(r, "provision.delivery.publish", id.String(), func(tx pgx.Tx) error {
		if err := s.Projects.CheckEngineeringScope(r.Context(), tx, p, *p.ProjectID, p.DeploymentID, "provision.approve", true); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `UPDATE provision.delivery SET cmdb_revision_id=$2,delivered_at=now()
		 WHERE delivery_id=$1 AND cmdb_revision_id IS NULL`, id, revision); err != nil {
			return err
		}
		var err error
		out, err = scanDelivery(tx.QueryRow(r.Context(), `SELECT `+deliveryColumns+deliveryJoins+` WHERE `+scopedManifest+` AND d.delivery_id=$4`,
			p.TenantID, p.ProjectID, p.DeploymentID, id))
		return err
	})
	if err != nil {
		return err
	}
	iam.JSON(w, 201, out)
	return nil
}

func (s *Service) freezeDelivery(r *http.Request, p *iam.Principal, id uuid.UUID, hash string, in h.ProvisionDeliveryCreate) (frozenDelivery, error) {
	var out frozenDelivery
	err := s.IAM.Transaction(r, "provision.delivery.freeze", id.String(), func(tx pgx.Tx) error {
		ctx := r.Context()
		if err := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, "provision.approve", true); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, id.String()); err != nil {
			return err
		}
		var err error
		out, err = savedDelivery(r, tx, p, id)
		if err == nil {
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		batch, err := scanBatch(tx.QueryRow(ctx, `SELECT `+batchColumns+batchJoins+` WHERE `+scopedManifest+` AND b.batch_id=$4`,
			p.TenantID, p.ProjectID, p.DeploymentID, in.BatchId))
		if err != nil {
			return err
		}
		var rows pgx.Rows
		if in.ImplementationRunId != nil {
			rows, err = tx.Query(ctx, `SELECT t.asset_id,t.installed_serial,bl.baseline_id,bl.result,bl.discovery
				FROM provision.implementation_registration g JOIN provision.baseline_run bl USING(baseline_id,target_id)
				JOIN provision.implementation_run x USING(run_id) JOIN provision.implementation_plan p USING(plan_id)
				JOIN provision.install_target t ON t.target_id=g.target_id AND t.batch_id=p.batch_id
				WHERE p.batch_id=$1 AND t.target_id=ANY($2) AND x.run_id=$3
				AND (x.runtime->>'through')::int=3 AND EXISTS(
					SELECT 1 FROM jsonb_array_elements(x.runtime->'members') m
					WHERE m->>'target'=t.target_id::text AND m->>'state'='completed')
				AND t.state='installed' AND g.state='recorded' AND bl.result->>'state'='recorded' ORDER BY t.asset_id`, in.BatchId, in.TargetIds, in.ImplementationRunId)
		} else {
			rows, err = tx.Query(ctx, `SELECT t.asset_id,t.installed_serial,run.baseline_id,run.result,run.discovery
				FROM provision.install_target t JOIN LATERAL(SELECT baseline_id,result,discovery FROM provision.baseline_run
				WHERE target_id=t.target_id AND `+currentAlignmentRun+`
				ORDER BY created_at DESC,baseline_id DESC LIMIT 1) run ON true
				WHERE t.batch_id=$1 AND t.target_id=ANY($2) AND t.state='installed' AND run.result->>'state'='recorded'
				AND NOT EXISTS(SELECT 1 FROM provision.implementation_run x JOIN provision.implementation_plan p USING(plan_id)
				    WHERE p.batch_id=$1 AND x.runtime IS NOT NULL AND EXISTS(SELECT 1 FROM jsonb_array_elements(x.runtime->'members') m
				    WHERE m->>'target'=t.target_id::text)) ORDER BY t.asset_id`, in.BatchId, in.TargetIds)
		}
		if err != nil {
			return err
		}
		defer rows.Close()
		evidence := []DeliveryEvidence{}
		pinnedEvidence := []deliveryBaselineEvidence{}
		assets := []uuid.UUID{}
		incompleteGPUInventory := make(map[uuid.UUID]bool)
		for rows.Next() {
			ev := deliveryBaselineEvidence{ImplementationRun: in.ImplementationRunId, DeliveryEvidence: DeliveryEvidence{GPUUUIDs: []string{}}}
			var result, raw json.RawMessage
			if err = rows.Scan(&ev.AssetID, &ev.Serial, &ev.BaselineID, &result, &raw); err != nil {
				return err
			}
			var record h.ProvisionBaselineRecord
			var discovery DiscoveryResult
			if err = json.Unmarshal(result, &record); err != nil {
				return err
			}
			if err = json.Unmarshal(raw, &discovery); err != nil {
				return err
			}
			if record.ObservationIds == nil {
				return iam.Conflict
			}
			ev.SoftwareIDs = *record.ObservationIds
			if ev.ImplementationRun != nil && record.Observations != nil {
				for _, obs := range *record.Observations {
					if strings.HasPrefix(obs.ItemId, "interface/") && obs.Status == "accepted" && obs.ObservationId != nil {
						ev.NetworkIDs = append(ev.NetworkIDs, *obs.ObservationId)
					}
				}
			}
			gpus, coverage := discoveryGPUInventory(discovery)
			incompleteGPUInventory[ev.AssetID] = coverage != "observed"
			for _, gpu := range gpus {
				ev.GPUUUIDs = append(ev.GPUUUIDs, gpu.UUID)
			}
			evidence = append(evidence, ev.DeliveryEvidence)
			pinnedEvidence = append(pinnedEvidence, ev)
			assets = append(assets, ev.AssetID)
		}
		if err = rows.Err(); err != nil {
			return err
		}
		if len(assets) != len(in.TargetIds) {
			return businessFailure(409, "INSTALL_DELIVERY_TARGETS_UNQUALIFIED", "Publish only installed targets with reconciled CMDB observations")
		}
		planned, err := s.Targets(ctx, *p, batch.CmdbRevisionId, assets)
		if err != nil {
			return err
		}
		if len(planned) != len(evidence) {
			return iam.Conflict
		}
		gpuCounts := make(map[uuid.UUID]int, len(evidence))
		for _, ev := range evidence {
			gpuCounts[ev.AssetID] = len(ev.GPUUUIDs)
		}
		for _, asset := range planned {
			expected, required, _ := installationGPUPlan(asset)
			count := gpuCounts[asset.AssetId]
			if required && (incompleteGPUInventory[asset.AssetId] || (expected != nil && count != *expected)) {
				return businessFailure(409, "INSTALL_DELIVERY_GPU_INVENTORY_MISMATCH",
					fmt.Sprintf("%s has %d reconciled GPU observations and requires complete inventory matching its installation target.", asset.DisplayName, count))
			}
		}
		if err = s.CheckDeliveryEvidence(ctx, *p, evidence); err != nil {
			return err
		}
		valid := time.Now().UTC().Truncate(time.Microsecond)
		facts, _ := json.Marshal(pinnedEvidence)
		_, err = tx.Exec(ctx, `INSERT INTO provision.delivery(delivery_id,batch_id,asset_ids,target_ids,valid_at,published_by,request_hash,evidence)
		 VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, id, in.BatchId, assets, in.TargetIds, valid, p.UserID, hash, facts)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO provision.delivery_member(target_id,delivery_id) SELECT unnest($1::uuid[]),$2`, in.TargetIds, id)
		if err != nil {
			var constraint *pgconn.PgError
			if errors.As(err, &constraint) && constraint.Code == "23505" {
				return businessFailure(409, "INSTALL_DELIVERY_TARGET_ALREADY_CLAIMED", "A selected target belongs to an existing delivery or a publication being recovered")
			}
			return err
		}
		out = frozenDelivery{Hash: hash, ValidAt: valid, Evidence: evidence, Delivery: h.ProvisionDelivery{
			DeliveryId: id, BatchId: in.BatchId, PlanningRevisionId: batch.CmdbRevisionId, ReleaseId: batch.ReleaseId, AssetIds: assets,
		}}
		return nil
	})
	return out, err
}

func (s *Service) listDeliveries(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.read")
	if err != nil {
		return err
	}
	cursor, limit, scope, err := scopedPage(r, p, "delivery")
	if err != nil {
		return err
	}
	rows, err := s.IAM.Pool.Query(r.Context(), `SELECT `+deliveryColumns+deliveryJoins+` WHERE `+scopedManifest+
		` AND d.delivered_at IS NOT NULL AND d.delivery_id>$4 ORDER BY d.delivery_id LIMIT $5`, p.TenantID, p.ProjectID, p.DeploymentID, cursor, limit+1)
	if err != nil {
		return err
	}
	defer rows.Close()
	out := h.ProvisionDeliveryPage{Items: []h.ProvisionDelivery{}}
	for rows.Next() {
		if len(out.Items) == limit {
			out.NextCursor = pageToken(scope, out.Items[len(out.Items)-1].DeliveryId)
			break
		}
		item, err := scanDelivery(rows)
		if err != nil {
			return err
		}
		out.Items = append(out.Items, item)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	iam.JSON(w, 200, out)
	return nil
}

// ReadTopologyInstallDelivery resolves a qualified immutable producer delivery.
func (s *Service) ReadTopologyInstallDelivery(ctx context.Context, p iam.Principal, m c.CmdbRevisionManifest, id uuid.UUID) (h.ProvisionDelivery, error) {
	if err := s.Projects.CheckEngineeringScope(ctx, s.IAM.Pool, &p, m.ProjectId, m.DeploymentId, "topology.read", false); err != nil {
		return h.ProvisionDelivery{}, err
	}
	delivery, err := scanDelivery(s.IAM.Pool.QueryRow(ctx, `SELECT `+deliveryColumns+deliveryJoins+` WHERE `+scopedManifest+
		` AND d.delivery_id=$4 AND d.delivered_at IS NOT NULL`,
		p.TenantID, m.ProjectId, m.DeploymentId, id))
	if err != nil {
		return delivery, err
	}
	if delivery.CmdbRevisionId != m.CmdbRevision.RevisionId {
		return h.ProvisionDelivery{}, businessFailure(409, "PROVISION_DELIVERY_REVISION_MISMATCH", "Select the actual CMDB revision pinned to this installation delivery")
	}
	return delivery, nil
}
