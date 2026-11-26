package provision

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/kickoff/jobs"
	h "keel/services/api/internal/platform/httpapi"
)

type bootPrepareRequest struct {
	Batch      uuid.UUID            `json:"batch_id"`
	Actor      uuid.UUID            `json:"actor_id"`
	Deployment *uuid.UUID           `json:"deployment_id,omitempty"`
	Targets    map[uuid.UUID]string `json:"targets"`
}

type priorBootMAC struct {
	mac, serial string
}

func resolvedBootMAC(config InstallConfig, serial *string, prior priorBootMAC) string {
	if config.BootMAC != "" {
		return config.BootMAC
	}
	if prior.mac != "" && serial != nil && strings.EqualFold(*serial, prior.serial) && config.allowsBootMAC(prior.mac) {
		return prior.mac
	}
	return ""
}

func invalidProductionBootMAC() error {
	return businessFailure(422, "BOOT_MAC_NOT_IN_DELIVERED_PATH", "启动 MAC 不属于已核对的生产启动网口 / The boot MAC does not belong to a confirmed production boot port")
}

// 只复用同一项目曾收到成功装机回报的启动网口，普通网卡 MAC 不表示该网口用于引导。
func (s *Service) readPriorBootMACs(ctx context.Context, p *iam.Principal, ids []uuid.UUID) (map[uuid.UUID]priorBootMAC, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT DISTINCT ON (t.asset_id) t.asset_id,t.boot_mac,t.installed_serial`+targetJoins+
		` WHERE `+scopedManifest+` AND t.asset_id=ANY($4) AND t.state='installed'
 AND t.boot_mac IS NOT NULL AND t.installed_serial IS NOT NULL ORDER BY t.asset_id,t.updated_at DESC,t.target_id`,
		p.TenantID, p.ProjectID, p.DeploymentID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make(map[uuid.UUID]priorBootMAC)
	for rows.Next() {
		var asset uuid.UUID
		var prior priorBootMAC
		if err = rows.Scan(&asset, &prior.mac, &prior.serial); err != nil {
			return nil, err
		}
		result[asset] = prior
	}
	return result, rows.Err()
}

func (s *Service) prepareBatchBoot(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.execute")
	if err != nil {
		return err
	}
	batch, err := iam.ID(r, "batch_id")
	if err != nil {
		return err
	}
	key, err := requestKey(r)
	if err != nil {
		return err
	}
	var in h.ProvisionBootPreparation
	if iam.Decode(r, &in) != nil || len(in.Targets) == 0 || len(in.Targets) > 200 {
		return iam.Invalid
	}
	prepare := in.PrepareBoot == nil || *in.PrepareBoot
	macs := make(map[uuid.UUID]string, len(in.Targets))
	for _, target := range in.Targets {
		mac, err := NormalizeBootMAC(target.BootMac)
		if err != nil || target.TargetId == uuid.Nil || macs[target.TargetId] != "" {
			return businessFailure(422, "BOOT_TARGET_INVALID", "Enter a valid boot MAC once for each target")
		}
		macs[target.TargetId] = mac
	}
	var items []h.ProvisionBootPreparationItem
	err = s.IAM.Transaction(r, "provision.batch.prepare_boot", batch.String(), func(tx pgx.Tx) error {
		ctx := r.Context()
		if err := s.Projects.CheckEngineeringScope(ctx, tx, p, *p.ProjectID, p.DeploymentID, "provision.execute", true); err != nil {
			return err
		}
		var err error
		items, err = s.writeBatchBoot(ctx, tx, p, batch, key, macs, prepare)
		return err
	})
	if err != nil {
		return err
	}
	iam.JSON(w, http.StatusAccepted, h.ProvisionBootPreparationReceipt{Items: items})
	return nil
}

func (s *Service) writeBatchBoot(ctx context.Context, tx pgx.Tx, p *iam.Principal, batch uuid.UUID, key string, macs map[uuid.UUID]string, prepare bool) ([]h.ProvisionBootPreparationItem, error) {
	if prepare {
		if err := s.bootPreparationConfiguration(); err != nil {
			return nil, err
		}
	}
	var pinned uuid.UUID
	err := tx.QueryRow(ctx, `SELECT b.batch_id`+batchJoins+` WHERE `+scopedManifest+` AND b.batch_id=$4 FOR UPDATE OF b`,
		p.TenantID, p.ProjectID, p.DeploymentID, batch).Scan(&pinned)
	if err != nil {
		return nil, visibleRowError(err)
	}
	var job uuid.UUID
	var jobState string
	if prepare {
		payload, err := json.Marshal(bootPrepareRequest{Batch: batch, Actor: p.UserID, Deployment: p.DeploymentID, Targets: macs})
		if err != nil {
			return nil, err
		}
		job, err = s.Worker.EnqueueTx(ctx, tx, *p.TenantID, *p.ProjectID, jobs.KindProvisionBoot,
			batch.String()+":"+p.UserID.String()+":"+key, payload)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, iam.Conflict
		}
		if err != nil {
			return nil, err
		}
		if err = tx.QueryRow(ctx, `SELECT status FROM kickoff.job WHERE job_id=$1`, job).Scan(&jobState); err != nil {
			return nil, err
		}
	}
	ids := make([]uuid.UUID, 0, len(macs))
	seenMAC := make(map[string]bool, len(macs))
	for id, mac := range macs {
		if seenMAC[mac] {
			return nil, businessFailure(422, "DUPLICATE_BOOT_MAC", "Each device in this preparation needs its own boot MAC")
		}
		seenMAC[mac] = true
		ids = append(ids, id)
	}
	rows, err := tx.Query(ctx, `SELECT t.target_id,t.state,t.expires_at,coalesce(t.boot_prepare_message,t.message),j.status,t.boot_mac,t.config
 FROM provision.install_target t LEFT JOIN kickoff.job j ON j.job_id=t.boot_prepare_job_id
 WHERE t.batch_id=$1 AND t.target_id=ANY($2) ORDER BY t.target_id FOR UPDATE OF t`, batch, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]h.ProvisionBootPreparationItem, 0, len(ids))
	savedIDs := make([]uuid.UUID, 0, len(ids))
	savedMACs := make([]string, 0, len(ids))
	now := time.Now()
	for rows.Next() {
		var id uuid.UUID
		var state string
		var expire *time.Time
		var message, pending, assignedMAC *string
		var config InstallConfig
		if err = rows.Scan(&id, &state, &expire, &message, &pending, &assignedMAC, &config); err != nil {
			return nil, err
		}
		item := h.ProvisionBootPreparationItem{TargetId: id, State: "saved"}
		if prepare {
			item.State = "queued"
		}
		live := state == "armed" && expire != nil && expire.After(now)
		busy := value(pending) == "queued" || value(pending) == "running"
		matches := value(assignedMAC) == macs[id]
		switch {
		case !config.allowsBootMAC(macs[id]):
			item.State = "failed"
			item.Message = nonempty("启动 MAC 不属于已核对的生产启动网口 / The boot MAC does not belong to a confirmed production boot port")
		case live && matches:
			if prepare {
				item.State = "armed"
			}
		case live:
			item.State = "failed"
			item.Message = nonempty("This device already has a live boot reservation for a different MAC")
		case busy && !matches:
			item.State = "failed"
			item.Message = nonempty("This device is already preparing boot with a different MAC")
		case busy:
		case jobState == "succeeded" || jobState == "failed" || jobState == "cancelled":
			item.State, item.Message = "failed", message
			if item.Message == nil {
				item.Message = nonempty("This request no longer has an active boot reservation")
			}
		case state == "prepared" || state == "failed" || state == "armed" && expire != nil:
			savedIDs, savedMACs = append(savedIDs, id), append(savedMACs, macs[id])
		default:
			item.State = "failed"
			item.Message = nonempty("Only targets awaiting preparation, expired, or failed can be prepared")
		}
		items = append(items, item)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if len(items) != len(ids) {
		return nil, iam.Missing
	}
	if len(savedIDs) > 0 {
		if prepare {
			_, err = tx.Exec(ctx, `UPDATE provision.install_target t
 SET boot_mac=entry.mac,boot_prepare_job_id=$3,boot_prepare_message=NULL,updated_at=now()
 FROM unnest($1::uuid[], $2::text[]) entry(id, mac) WHERE t.target_id=entry.id`, savedIDs, savedMACs, job)
		} else {
			_, err = tx.Exec(ctx, `UPDATE provision.install_target t
 SET boot_mac=entry.mac,updated_at=now()
 FROM unnest($1::uuid[], $2::text[]) entry(id, mac) WHERE t.target_id=entry.id AND t.boot_mac IS DISTINCT FROM entry.mac`, savedIDs, savedMACs)
		}
	}
	return items, err
}

// 仅准备镜像和引导工件。设备启动仍由现场通道触发，安装进度以设备回报为准。
func (s *Service) HandleBootPreparation(ctx context.Context, job jobs.Job, checkpoint func(json.RawMessage) error) error {
	var input bootPrepareRequest
	if err := json.Unmarshal(job.Payload, &input); err != nil {
		return err
	}
	p := &iam.Principal{UserID: input.Actor, TenantID: &job.TenantID, ProjectID: &job.ProjectID, DeploymentID: input.Deployment}
	r, err := http.NewRequestWithContext(iam.WithPrincipal(ctx, p), http.MethodPost, "/api/v1/provision/boot-preparation", nil)
	if err != nil {
		return err
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT t.target_id,t.boot_mac`+targetJoins+
		` WHERE `+scopedManifest+` AND b.batch_id=$4 AND t.boot_prepare_job_id=$5 ORDER BY t.target_id`,
		p.TenantID, p.ProjectID, p.DeploymentID, input.Batch, job.ID)
	if err != nil {
		return err
	}
	type target struct {
		id  uuid.UUID
		mac string
	}
	targets, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (target, error) {
		var t target
		err := row.Scan(&t.id, &t.mac)
		return t, err
	})
	if err != nil {
		return err
	}
	for _, target := range targets {
		if err = checkpoint(json.RawMessage(`{"stage":"prepare_boot"}`)); err != nil {
			return err
		}
		actorRequest := r.WithContext(iam.WithEngineeringAudit(r.Context(), p.ProjectID, p.DeploymentID))
		_, err = s.armInstallTarget(actorRequest, p, target.id, job.ID.String(), target.mac, &job.ID)
		if err == nil {
			continue
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		var failure *iam.Failure
		message := "Unable to prepare the boot artifacts. Retry preparation to recover."
		if errors.As(err, &failure) {
			message = failure.Message
		}
		if _, err = s.IAM.Pool.Exec(ctx, `UPDATE provision.install_target
 SET boot_prepare_job_id=NULL,boot_prepare_message=$3,updated_at=now() WHERE target_id=$1 AND boot_prepare_job_id=$2`,
			target.id, job.ID, message); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) readBatchBootReservations(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.execute")
	if err != nil {
		return err
	}
	batch, err := iam.ID(r, "batch_id")
	if err != nil {
		return err
	}
	var id uuid.UUID
	ctx := r.Context()
	if err = s.IAM.Pool.QueryRow(ctx, `SELECT b.batch_id`+batchJoins+` WHERE `+scopedManifest+` AND b.batch_id=$4`, p.TenantID, p.ProjectID, p.DeploymentID, batch).Scan(&id); err != nil {
		return visibleRowError(err)
	}
	rows, err := s.IAM.Pool.Query(ctx, `SELECT `+targetColumns+targetPrivate+targetJoins+
		` WHERE `+scopedManifest+` AND b.batch_id=$4 AND t.state IN ('armed','installing')
 AND t.boot_id IS NOT NULL AND t.expires_at>now() ORDER BY t.display_name,t.target_id`, p.TenantID, p.ProjectID, p.DeploymentID, id)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := make([]h.ProvisionBootReservation, 0)
	for rows.Next() {
		row, err := scanTarget(rows)
		if err != nil {
			return err
		}
		item, err := s.bootReservation(row)
		if err != nil {
			return err
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "private, no-store")
	iam.JSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

func (s *Service) readInstallEvents(w http.ResponseWriter, r *http.Request) error {
	p, err := s.scope(r, "provision.read")
	if err != nil {
		return err
	}
	id, err := iam.ID(r, "target_id")
	if err != nil {
		return err
	}
	if _, err = readTarget(r, s.IAM.Pool, p, id, ""); err != nil {
		return err
	}
	rows, err := s.IAM.Pool.Query(r.Context(), `SELECT e.received_at,e.attempt,e.payload`+targetJoins+
		` JOIN provision.install_event e ON e.target_id=t.target_id WHERE `+scopedManifest+
		` AND t.target_id=$4 ORDER BY e.received_at DESC,e.event_id DESC LIMIT 50`, p.TenantID, p.ProjectID, p.DeploymentID, id)
	if err != nil {
		return err
	}
	type event struct {
		ReceivedAt time.Time                  `json:"received_at"`
		Attempt    int                        `json:"attempt"`
		Report     h.ProvisionInstallerReport `json:"report"`
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (event, error) {
		var item event
		err := row.Scan(&item.ReceivedAt, &item.Attempt, &item.Report)
		return item, err
	})
	if err != nil {
		return err
	}
	iam.JSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}
