package kickoff

import (
	"context"
	"encoding/json"
	"keel/services/api/internal/provision"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"keel/services/api/internal/iam"
	k "keel/services/api/internal/kickoffclient"
)

func provisionIPRefs(single *uuid.UUID, multiple *[]uuid.UUID) []uuid.UUID {
	ids := slices.Clone(deref(multiple))
	if single != nil {
		ids = append(ids, *single)
	}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	return slices.Compact(ids)
}

type provisionIPVerifier interface {
	VerifyIPPlanBindings(context.Context, iam.Principal, uuid.UUID, *uuid.UUID, uuid.UUID, []uuid.UUID) error
}

func (s *Service) verifyProvisionIPRefs(ctx context.Context, p iam.Principal, project uuid.UUID, dep *uuid.UUID, base uuid.UUID, refs []uuid.UUID) error {
	if len(refs) == 0 {
		return nil
	}
	if len(refs) > 200 || slices.Contains(refs, uuid.Nil) {
		return iam.Invalid
	}
	reader, ok := s.CMDB.(provisionIPVerifier)
	if !ok {
		return iam.Unavailable
	}
	return reader.VerifyIPPlanBindings(ctx, p, project, dep, base, refs)
}

func (s *Service) deriveProvisionIPRelease(ctx context.Context, tx pgx.Tx, p iam.Principal, base k.ProvisionInput, refs []uuid.UUID) (uuid.UUID, json.RawMessage, error) {
	out := base
	out.Payload.IpPlanRevisionIds = &refs
	// The same frozen installation and IP commits resolve to the same release even after a lost acknowledgement.
	var source, check uuid.UUID
	if e := tx.QueryRow(ctx, "SELECT scenario_revision_id,readiness_id FROM kickoff.scenario_release WHERE release_id=$1 AND tenant_id=$2", base.ReleaseId, p.TenantID).Scan(&source, &check); e != nil {
		return uuid.Nil, nil, e
	}
	var frozen provisionResolution
	if err := tx.QueryRow(ctx, "SELECT resolved FROM kickoff.scenario_provision_check WHERE readiness_id=$1", check).Scan(&frozen); err != nil {
		return uuid.Nil, nil, err
	}
	if err := s.applyProvisionIPRefs(ctx, p, out, frozen.Configs); err != nil {
		return uuid.Nil, nil, err
	}
	if len(out.Payload.Targets) != len(frozen.Configs) {
		return uuid.Nil, nil, failure("RELEASE_MANIFEST_MISMATCH")
	}
	for i, cfg := range frozen.Configs {
		if out.Payload.Targets[i].AssetId != cfg.Asset {
			return uuid.Nil, nil, failure("RELEASE_MANIFEST_MISMATCH")
		}
		out.Payload.Targets[i].ResolvedConfigRevision = cfg.Revision
	}
	out.ReleaseId = uuid.NewSHA1(check, marsh([]any{base.CmdbRevisionId, refs}))
	out.CreatedAt = time.Now().UTC()
	out.CreatedBy = p.UserID
	prev := deref(base.Payload.IpPlanRevisionIds)
	out.SourceRevisionIds = slices.DeleteFunc(slices.Clone(base.SourceRevisionIds), func(v string) bool { id, e := uuid.Parse(v); return e == nil && slices.Contains(prev, id) })
	for _, id := range refs {
		out.SourceRevisionIds = append(out.SourceRevisionIds, id.String())
	}
	raw := marsh(out)
	_, e := tx.Exec(ctx, `INSERT INTO kickoff.scenario_release(release_id,tenant_id,project_id,deployment_id,scenario_key,scenario_revision_id,readiness_id,cmdb_revision_id,payload) VALUES($1,$2,$3,$4,'provisioning',$5,$6,$7,$8) ON CONFLICT DO NOTHING`, out.ReleaseId, p.TenantID, base.ProjectId, base.DeploymentId, source, check, base.CmdbRevisionId, raw)
	if e != nil {
		return uuid.Nil, nil, e
	}
	var id uuid.UUID
	e = tx.QueryRow(ctx, `SELECT release_id,payload FROM kickoff.scenario_release WHERE scenario_key='provisioning' AND tenant_id=$1 AND scenario_revision_id=$2 AND readiness_id=$3 AND cmdb_revision_id=$4 AND payload#>'{payload,ip_plan_revision_ids}'=$5::jsonb`, p.TenantID, source, check, base.CmdbRevisionId, marsh(refs)).Scan(&id, &raw)
	return id, raw, e
}

func (s *Service) PublishProvisionIPPlan(ctx context.Context, p iam.Principal, baseID uuid.UUID, refs []uuid.UUID) (uuid.UUID, error) {
	if len(refs) == 0 {
		return baseID, nil
	}
	base, e := s.provisionRelease(ctx, p, baseID)
	if e != nil {
		return uuid.Nil, e
	}
	combined := append(slices.Clone(deref(base.Payload.IpPlanRevisionIds)), refs...)
	ids := provisionIPRefs(nil, &combined)
	if e = s.verifyProvisionIPRefs(ctx, p, base.ProjectId, base.DeploymentId, base.CmdbRevisionId, ids); e != nil {
		return uuid.Nil, e
	}
	if slices.Equal(ids, deref(base.Payload.IpPlanRevisionIds)) {
		return baseID, nil
	}
	var id uuid.UUID
	e = pgx.BeginFunc(ctx, s.IAM.Pool, func(tx pgx.Tx) error {
		if e := s.Projects.CheckEngineeringScope(ctx, tx, &p, base.ProjectId, base.DeploymentId, "provision.plan.write", true); e != nil {
			return e
		}
		var err error
		id, _, err = s.deriveProvisionIPRelease(ctx, tx, p, base, ids)
		return err
	})
	return id, e
}

func (s *Service) applyProvisionIPRefs(ctx context.Context, p iam.Principal, release k.ProvisionInput, configs []provision.InstallConfig) error {
	refs := deref(release.Payload.IpPlanRevisionIds)
	if len(refs) == 0 {
		return nil
	}
	reader, ok := s.CMDB.(interface {
		ProvisionIPBindings(context.Context, iam.Principal, uuid.UUID, *uuid.UUID, uuid.UUID, []uuid.UUID) ([]k.KickoffHostAddress, error)
	})
	if !ok {
		return iam.Unavailable
	}
	published, err := reader.ProvisionIPBindings(ctx, p, release.ProjectId, release.DeploymentId, release.CmdbRevisionId, refs)
	if err != nil {
		return err
	}
	byHost := map[uuid.UUID]map[uuid.UUID][]k.KickoffHostAddress{}
	for _, a := range published {
		if byHost[a.AssetId] == nil {
			byHost[a.AssetId] = map[uuid.UUID][]k.KickoffHostAddress{}
		}
		byHost[a.AssetId][a.AttachmentId] = append(byHost[a.AssetId][a.AttachmentId], a)
	}
	for i := range configs {
		cfg := &configs[i]
		additions := byHost[cfg.Asset]
		if len(additions) == 0 {
			continue
		}
		settings := slices.Clone(cfg.ApprovedSettings)
		bound := map[uuid.UUID]bool{}
		for n, setting := range settings {
			if setting.Kind != "host_network" {
				continue
			}
			id, e := uuid.Parse(setting.Name)
			if e != nil || len(additions[id]) == 0 {
				continue
			}
			var spec map[string]json.RawMessage
			var policy k.KickoffHostNetwork
			if e = json.Unmarshal([]byte(setting.Value), &spec); e != nil {
				return e
			}
			if e = json.Unmarshal(spec["policy"], &policy); e != nil {
				return e
			}
			ips := slices.Clone(deref(policy.Addresses))
			for _, a := range additions[id] {
				if !slices.ContainsFunc(ips, func(old k.KickoffHostAddress) bool { return old.Cidr == a.Cidr }) {
					ips = append(ips, a)
				}
			}
			policy.Addresses = &ips
			spec["policy"] = marsh(policy)
			settings[n].Value = string(marsh(spec))
			bound[id] = true
		}
		// 没有 MTU/Bond 等策略的普通端口也可取得正式地址；从原发布的成员构建同一配置结构。
		bindings := map[hostAttachment][]k.KickoffHostAddress{}
		policies := map[string]k.KickoffHostNetwork{}
		for _, link := range cfg.HostLinks {
			attachment, _ := implementationAttachment(cfg.Asset, link)
			if bound[attachment.id] || len(additions[attachment.id]) == 0 {
				continue
			}
			bindings[attachment] = additions[attachment.id]
			policy := k.KickoffHostNetwork{Purpose: k.KickoffHostNetworkPurpose(attachment.purpose), NetworkGroup: attachment.group}
			policies[attachment.purpose+"/"+attachment.group] = policy
		}
		for _, name := range slices.Sorted(maps.Keys(policies)) {
			settings = append(settings, hostNetworkSettings(cfg.Asset, cfg.HostLinks, []k.KickoffHostNetwork{policies[name]}, bindings)...)
		}
		cfg.BindImplementation(cfg.ParameterRevision, settings, cfg.HostLinks)
	}
	return nil
}
