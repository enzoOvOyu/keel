package cmdb

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	c "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/lifecycle/evidence"
	"keel/services/api/internal/platform/database"
)

// ListLifecycleSources applies the same authorization policy as the existing
// CMDB revision selector, without round-tripping a private HTTP endpoint.
func (s *Service) ListLifecycleSources(ctx context.Context, p iam.Principal) ([]evidence.Source, error) {
	if p.ProjectID == nil || p.TenantID == nil {
		return nil, iam.Invalid
	}
	r := importContext(ctx, &p)
	q := url.Values{"project_id": {p.ProjectID.String()}, "limit": {"100"}}
	if p.DeploymentID != nil {
		q.Set("deployment_id", p.DeploymentID.String())
	}
	r.URL.RawQuery = q.Encode()
	page, err := s.revisionListPage(r)
	if err != nil {
		return nil, err
	}
	out := make([]evidence.Source, 0, len(page.Items))
	for _, item := range page.Items {
		id := item.CmdbRevision.RevisionId
		out = append(out, evidence.Source{
			Kind: "cmdb_revision", ID: id, Label: id.String(),
			RevisionID: &id, CapturedAt: item.CmdbRevision.CreatedAt,
			ValidAt: &item.ValidAt, KnownAt: &item.KnownAt, Hash: item.CmdbRevision.SnapshotHash,
		})
	}
	return out, nil
}

func lifecycleRevisionSource(m c.CmdbRevisionManifest) evidence.Source {
	id := m.CmdbRevision.RevisionId
	return evidence.Source{
		Kind: "cmdb_revision", ID: id, Label: id.String(), RevisionID: &id,
		CapturedAt: m.CmdbRevision.CreatedAt, ValidAt: &m.ValidAt, KnownAt: &m.KnownAt,
		Hash: m.CmdbRevision.SnapshotHash,
	}
}

func lifecycleWant(r evidence.Request, domain string) bool {
	return len(r.Domains) == 0 || slices.Contains(r.Domains, domain)
}

func eligibleLayer(layer, state string) bool {
	switch layer {
	case "planned", "expected":
		return state == "planned" || state == "expected"
	case "observed":
		return state == "observed" || state == "verified"
	case "verified":
		return state == "verified"
	default:
		return true
	}
}

func lifecycleRefs(source evidence.Source, kind string, id uuid.UUID, values []c.CmdbProvenanceRef) []evidence.Reference {
	out := []evidence.Reference{{System: "cmdb", Kind: kind, ID: id, Hash: source.Hash}}
	if source.RevisionID != nil {
		out[0].SourceRevision = source.RevisionID.String()
	}
	for _, v := range values {
		ref := evidence.Reference{System: string(v.SourceSystem), Kind: kind, ID: id, EvidenceRef: v.EvidenceRef, SourceRevision: v.SourceRevisionId}
		if v.CollectorId != nil {
			ref.Provider = *v.CollectorId
			if v.CollectorVersion != nil {
				ref.Provider += "@" + *v.CollectorVersion
			}
		}
		if !v.ObservedAt.IsZero() {
			at := v.ObservedAt
			ref.ObservedAt = &at
		}
		if !v.ReceivedAt.IsZero() {
			at := v.ReceivedAt
			ref.ReceivedAt = &at
		}
		out = append(out, ref)
	}
	return out
}

func lifecycleValue[T any](value T) *T { return &value }

func lifecycleRecord(rule, key string, subject evidence.Subject, value evidence.Value, refs []evidence.Reference) evidence.Record {
	domain, _, _ := strings.Cut(rule, ".")
	return evidence.Record{Key: key, Rule: rule, Domain: domain, Subject: subject, Value: value, State: "present", Evidence: refs}
}

// ReadLifecycleEvidence is the owning read boundary for Lifecycle Comparison.
// It reads original typed members and only returns the fields used by rules.
func (s *Service) ReadLifecycleEvidence(ctx context.Context, p iam.Principal, req evidence.Request) (evidence.Snapshot, error) {
	out := evidence.Snapshot{Coverage: map[string]evidence.Coverage{}, Records: []evidence.Record{}}
	if p.ProjectID == nil || p.TenantID == nil {
		return out, iam.Invalid
	}
	if req.Scope.GroupID != nil {
		return out, failure(http.StatusUnprocessableEntity, "LIFECYCLE_GROUP_SCOPE_UNAVAILABLE",
			"Select stable device IDs from the owning released group before reading CMDB facts")
	}
	if req.Baseline.Kind == "as_of" {
		return s.readLifecycleAsOf(ctx, p, req)
	}
	if req.Baseline.Kind != "cmdb_revision" || req.Baseline.ID == uuid.Nil {
		return out, iam.Invalid
	}
	manifest, err := s.ReadRevision(ctx, p, req.Baseline.ID)
	if err != nil {
		return out, err
	}
	if manifest.ProjectId != *p.ProjectID || !sameID(manifest.DeploymentId, p.DeploymentID) {
		return out, iam.Missing
	}
	out.Source = lifecycleRevisionSource(manifest)
	assets, err := readLifecycleRevisionAssets(ctx, s.IAM.Pool, manifest, req.Scope, req.Baseline.Layer)
	if err != nil {
		return out, err
	}
	if lifecycleWant(req, "inventory") && req.Baseline.Layer != "planned" && req.Baseline.Layer != "expected" {
		if err := readLifecyclePresence(ctx, s.IAM.Pool, req.Baseline.ID, manifest.TenantId, manifest.ProjectId, manifest.DeploymentId, assets, manifest.ValidAt, manifest.KnownAt); err != nil {
			return out, err
		}
	}
	out.AssetIDs, _ = lifecycleAssetIndex(assets)
	lifecycleAssetRecords(&out, req, assets)
	if err := readLifecycleRevisionParts(ctx, s.IAM.Pool, &out, manifest, req, assets); err != nil {
		return out, err
	}
	sortLifecycleRecords(out.Records)
	return out, nil
}

type lifecycleAsset struct {
	ID             uuid.UUID
	Label          string
	Kind           string
	State          string
	Lifecycle      string
	Role           *string
	Model          *uuid.UUID
	Provenance     []c.CmdbProvenanceRef
	ActualEvidence *evidence.Reference
	Conflict       *evidence.Reference
}

func (a lifecycleAsset) subject() evidence.Subject {
	return evidence.Subject{AssetID: a.ID, Label: a.Label}
}

func readLifecycleRevisionAssets(ctx context.Context, db database.DBTX, m c.CmdbRevisionManifest, scope evidence.Scope, layer string) ([]lifecycleAsset, error) {
	const query = `
WITH bindings AS MATERIALIZED (
 SELECT rm.object_id,mb.model_revision_id
 FROM cmdb.revision_member rm
 JOIN cmdb.model_binding_period mb ON mb.tenant_id=rm.tenant_id AND mb.period_id=rm.bindings_ref
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='bindings'
), rack_assets AS MATERIALIZED (
 SELECT p.asset_id FROM cmdb.revision_member rm
 JOIN cmdb.rack_placement_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.placements_ref
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='placements' AND p.rack_id=$5
 AND ($7::text NOT IN ('planned','observed','verified') OR p.fact_state=$7 OR ($7='observed' AND p.fact_state='verified'))
), component_hosts AS MATERIALIZED (
 SELECT DISTINCT p.root_asset_id FROM cmdb.revision_member rm
 JOIN cmdb.hardware_component_period p ON p.tenant_id=rm.tenant_id AND p.period_id=rm.components_ref
 WHERE rm.tenant_id=$1 AND rm.revision_id=$2 AND rm.section='components' AND rm.object_id=ANY($6)
)
SELECT v.ci_id,v.display_name,v.asset_type,v.fact_state,v.lifecycle_state,
 coalesce(nullif(v.attributes->>'device_role',''),nullif(v.attributes#>>'{reviewed_import,engineering,device.role}','')), b.model_revision_id,v.provenance
FROM cmdb.revision_member a
JOIN cmdb.asset_version v ON v.tenant_id=a.tenant_id AND v.ci_id=a.assets_ref AND v.revision=a.version_number
LEFT JOIN bindings b ON b.object_id=a.object_id
WHERE a.tenant_id=$1 AND a.revision_id=$2 AND a.section='assets' AND v.asset_type<>'cable'
 AND (coalesce(cardinality($3::uuid[]),0)=0 OR a.object_id=ANY($3))
 AND (coalesce(cardinality($4::text[]),0)=0 OR v.asset_type=ANY($4))
 AND ($5::uuid IS NULL OR a.object_id=$5 OR v.parent_asset_id=$5 OR a.object_id IN(SELECT asset_id FROM rack_assets)
  OR v.parent_asset_id IN(SELECT asset_id FROM rack_assets))
 AND (coalesce(cardinality($6::uuid[]),0)=0 OR a.object_id IN(SELECT root_asset_id FROM component_hosts))
ORDER BY v.ci_id`
	rows, err := db.Query(ctx, query, m.TenantId, m.CmdbRevision.RevisionId, scope.AssetIDs, scope.AssetTypes, scope.RackID, scope.ComponentIDs, layer)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanLifecycleAsset)
}

func scanLifecycleAsset(row pgx.CollectableRow) (lifecycleAsset, error) {
	var a lifecycleAsset
	var raw []byte
	if err := row.Scan(&a.ID, &a.Label, &a.Kind, &a.State, &a.Lifecycle, &a.Role, &a.Model, &raw); err != nil {
		return a, err
	}
	return a, json.Unmarshal(raw, &a.Provenance)
}

func lifecycleAssetRecords(out *evidence.Snapshot, req evidence.Request, assets []lifecycleAsset) {
	if lifecycleWant(req, "inventory") {
		out.Coverage["inventory"] = evidence.Coverage{State: "present",
			Reason: "Complete physical enumeration must be established by the producing collection."}
		if req.Baseline.Layer == "recorded" {
			out.Coverage["inventory"] = evidence.Coverage{State: "present", Complete: true,
				Reason: "Registered asset membership in the authorized version and scope."}
		}
	}
	if lifecycleWant(req, "lifecycle") {
		out.Coverage["lifecycle"] = evidence.Coverage{State: "present", Reason: "Canonical asset business lifecycle at the selected version."}
	}
	for _, asset := range assets {
		projected := eligibleLayer(req.Baseline.Layer, asset.State)
		subject := asset.subject()
		refs := lifecycleRefs(out.Source, "asset", asset.ID, asset.Provenance)
		key := asset.ID.String()
		if lifecycleWant(req, "inventory") {
			present := lifecycleRecord("inventory.presence", key, subject, evidence.Value{Boolean: lifecycleValue(true), Text: &asset.Kind}, refs)
			if !projected {
				if req.Baseline.Layer == "observed" && asset.ActualEvidence != nil {
					present.Evidence = []evidence.Reference{*asset.ActualEvidence}
				} else if asset.Conflict != nil {
					present.State, present.Evidence = "conflict", []evidence.Reference{*asset.Conflict}
					present.Explanation = "The owning CMDB records an unresolved identity conflict for this CI."
				} else {
					present.State = "not_observed"
					present.Value = evidence.Value{}
				}
			}
			out.Records = append(out.Records, present)
			// A discovery receipt can prove presence but does not promote a planned
			// model binding or role into an actual field value.
			if projected {
				if asset.Model != nil {
					out.Records = append(out.Records, lifecycleRecord("inventory.model", key, subject, evidence.Value{IDs: []uuid.UUID{*asset.Model}}, refs))
				}
				if asset.Role != nil {
					out.Records = append(out.Records, lifecycleRecord("inventory.role", key, subject, evidence.Value{Text: asset.Role}, refs))
				}
			}
			if asset.Conflict != nil {
				conflict := lifecycleRecord("inventory.identity", key, subject, evidence.Value{}, []evidence.Reference{*asset.Conflict})
				conflict.State = "conflict"
				conflict.Explanation = "Scoped observation could not be resolved to one canonical identity."
				out.Records = append(out.Records, conflict)
			}
		}
		if lifecycleWant(req, "lifecycle") && asset.Lifecycle != "" {
			out.Records = append(out.Records, lifecycleRecord("lifecycle.state", key, subject, evidence.Value{Text: &asset.Lifecycle}, refs))
		}
	}
}

func sortLifecycleRecords(records []evidence.Record) {
	slices.SortFunc(records, func(a, b evidence.Record) int {
		if order := strings.Compare(a.Rule, b.Rule); order != 0 {
			return order
		}
		return strings.Compare(a.Key, b.Key)
	})
}

func lifecycleAt(v *time.Time) time.Time {
	if v == nil {
		return time.Time{}
	}
	return v.UTC().Truncate(time.Microsecond)
}
