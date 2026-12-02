package cmdb

import (
	"context"
	"encoding/json"
	"errors"
	c "keel/services/api/internal/cmdbclient"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"keel/services/api/internal/iam"
	"keel/services/api/internal/platform/database"
	"keel/services/api/internal/project"
)

type Service struct {
	bioFabricLayouts          bioFabricCache
	FabricDelivery            FabricDeliveryReader
	FabricTopologyDelivery    FabricTopologyDeliveryReader
	ProvisionTopologyDelivery ProvisionTopologyDeliveryReader
	ProvisionSoftwareEvidence ProvisionSoftwareEvidenceReader
	FleetProvision            FleetProvisionReader
	FabricRelease             func(context.Context, iam.Principal, c.CmdbRevisionManifest, uuid.UUID, *uuid.UUID) ([]uuid.UUID, string, error)
	ProvisionRelease          func(context.Context, iam.Principal, c.CmdbRevisionManifest, uuid.UUID) ([]uuid.UUID, string, error)
	TopologyRelease           func(context.Context, iam.Principal, c.CmdbRevisionManifest, uuid.UUID) error
	IAM                       *iam.Service
	Projects                  *project.Service
}

func (s *Service) Register(m *http.ServeMux) {
	s.registerFleet(m)
	routes := map[string]iam.Handler{
		"GET /cmdb/projects/{projectId}/delivery-progress":                           s.projectDeliveryProgress,
		"GET /cmdb/projects/{projectId}/provision-input":                             s.provisionInput,
		"GET /cmdb/projects/{projectId}/fabric-input":                                s.fabricInput,
		"GET /topology/context":                                                      s.topologyGetContext,
		"POST /topology/working-revisions":                                           s.topologyOpenWorkingRevision,
		"GET /topology/global":                                                       s.topologyGlobalOverview,
		"GET /topology/network":                                                      s.topologyNetworkOverview,
		"GET /topology/subgraph":                                                     s.topologySubgraph,
		"GET /topology/matrix":                                                       s.topologyMatrix,
		"GET /topology/connections":                                                  s.topologyConnections,
		"POST /topology/trace":                                                       s.topologyTrace,
		"GET /topology/racks/{rack_id}/detail":                                       s.topologyRack,
		"GET /cmdb/revisions/{revisionId}/engineering":                               s.revisionEngineering,
		"POST /cmdb/assets/bulk-create":                                              s.planningBatch,
		"POST /cmdb/assets/validate":                                                 s.planningBatch,
		"GET /cmdb/assets/{assetId}/relationships":                                   s.assetRelationships,
		"POST /cmdb/assets/project-assignments/bulk":                                 s.bulkUpdateAssets,
		"POST /cmdb/assets/retire/bulk":                                              s.bulkUpdateAssets,
		"GET /cmdb/revisions/{revisionId}/model-revisions":                           s.revisionCatalog,
		"GET /cmdb/revisions/{revisionId}/external-refs":                             s.revisionCatalog,
		"POST /cmdb/assets/{assetId}/retire":                                         s.retireAsset,
		"GET /cmdb/assets/{assetId}/360":                                             s.asset360,
		"GET /cmdb/ci/{ciId}/history":                                                s.ciHistory,
		"GET /cmdb/revisions/{revisionId}/assets":                                    s.revisionAssets,
		"GET /cmdb/assets/{assetId}/overview":                                        s.assetOverview,
		"POST /cmdb/assets/bulk-update":                                              s.bulkUpdateAssets,
		"POST /cmdb/assets/model-bindings/bulk":                                      s.bulkBindModels,
		"GET /cmdb/search":                                                           s.search,
		"GET /cmdb/cables/{id}":                                                      s.getCable,
		"PUT /cmdb/cables/{id}":                                                      s.recordCable,
		"GET /cmdb/revisions":                                                        s.listCMDBRevisions,
		"POST /cmdb/revisions":                                                       s.captureCMDBRevision,
		"GET /cmdb/revisions/{revisionId}":                                           s.getCMDBRevision,
		"GET /ipam/assignments":                                                      s.listIPAssignments,
		"GET /ipam/interfaces/{interfaceId}/assignments":                             s.listIPAssignments,
		"POST /ipam/assignments":                                                     s.createIPAssignments,
		"POST /ipam/assignments/bulk":                                                s.createIPAssignments,
		"PATCH /ipam/assignments/{assignmentId}":                                     s.updateIPAssignment,
		"POST /ipam/assignments/{assignmentId}/release":                              s.updateIPAssignment,
		"POST /ipam/plan-drafts":                                                     s.writeIPDraft,
		"GET /ipam/plan-drafts/{draftId}":                                            s.getIPDraft,
		"PATCH /ipam/plan-drafts/{draftId}":                                          s.writeIPDraft,
		"POST /ipam/plan-drafts/{draftId}/validate":                                  s.validateIPDraft,
		"POST /ipam/plan-drafts/{draftId}/commit":                                    s.commitIPDraft,
		"GET /ipam/revisions/{revisionId}":                                           s.getIPRevision,
		"GET /ipam/address-domains/{domainId}":                                       s.getAddressDomain,
		"GET /ipam/address-domains":                                                  s.listAddressDomains,
		"POST /ipam/address-domains":                                                 s.createAddressDomain,
		"GET /ipam/prefixes":                                                         s.listPrefixes,
		"POST /ipam/prefixes":                                                        s.createPrefix,
		"GET /cmdb/racks/{rackId}/placements":                                        s.listPlacements,
		"GET /cmdb/assets/{assetId}/placements":                                      s.listPlacements,
		"GET /cmdb/racks/{rackId}/geometry":                                          s.rackGeometry,
		"POST /cmdb/placements":                                                      s.mutatePlacement,
		"PATCH /cmdb/placements/{id}":                                                s.mutatePlacement,
		"POST /cmdb/placements/{id}/close":                                           s.mutatePlacement,
		"GET /cmdb/connections":                                                      s.listConnections,
		"POST /cmdb/connections":                                                     s.createConnection,
		"GET /cmdb/termination-points/{id}/connections":                              s.listConnections,
		"POST /cmdb/connections/{connectionId}/close":                                s.closeConnection,
		"GET /cmdb/assets/{assetId}/ports":                                           s.listEndpoints,
		"GET /cmdb/assets/{assetId}/interfaces":                                      s.listEndpoints,
		"POST /cmdb/assets/{assetId}/ports":                                          s.recordPort,
		"POST /cmdb/assets/{assetId}/interfaces":                                     s.recordInterface,
		"PUT /cmdb/assets/{assetId}/ports/{endpointId}":                              s.recordPort,
		"PUT /cmdb/assets/{assetId}/interfaces/{endpointId}":                         s.recordInterface,
		"GET /cmdb/ci/{ciId}/relation-observations":                                  s.relationObservations,
		"POST /cmdb/ci/{ciId}/relation-observations/{observationId}/review":          s.reviewRelation,
		"GET /cmdb/gpus/{gpuId}/mig-resources":                                       s.migResources,
		"GET /cmdb/gpus/{gpuId}/mig-observations":                                    s.migObservations,
		"POST /cmdb/gpus/{gpuId}/mig-observations/{observationId}/review":            s.reviewMIG,
		"GET /cmdb/assets/{assetId}/slots":                                           s.physicalSlots,
		"POST /cmdb/assets/{assetId}/slots":                                          s.createPhysicalSlot,
		"GET /cmdb/assets/{assetId}/component-installations":                         s.installations,
		"POST /cmdb/assets/{assetId}/component-installations":                        s.installComponent,
		"POST /cmdb/assets/{assetId}/component-installations/{installationId}/close": s.removeComponent,
		"GET /cmdb/assets/{assetId}/component-expectations":                          s.componentExpectations,
		"GET /cmdb/assets/{assetId}/component-realizations":                          s.componentRealizations,
		"POST /cmdb/assets/{assetId}/component-realizations":                         s.mutateRealization,
		"POST /cmdb/assets/{assetId}/component-realizations/{realizationId}/close":   s.mutateRealization,
		"GET /cmdb/observation-producers":                                            s.listProducers,
		"POST /cmdb/observation-producers":                                           s.registerManualProducer,
		"GET /cmdb/assets/{assetId}/observations":                                    s.listAssetObservations,
		"GET /cmdb/identity/conflicts":                                               s.listIdentityConflicts,
		"POST /cmdb/identity/conflicts/{conflictId}/decision":                        s.decideInventoryIdentity,
		"PUT /cmdb/models/{modelId}/revisions/{revisionId}":                          s.createModelRevision,
		"POST /cmdb/observations/bulk":                                               s.ingestObservations,
		"GET /cmdb/model-extension-schemas":                                          s.listExtensionSchemas,
		"POST /cmdb/model-extension-schemas":                                         s.createExtensionSchema,
		"GET /cmdb/assets/{assetId}/components":                                      s.listHardware,
		"GET /cmdb/ci/{ciId}/relationships":                                          s.hardwareRelationships,
		"GET /cmdb/catalog":                                                          s.catalogProjection,
		"POST /cmdb/assets/{assetId}/model-binding":                                  s.bindModel,
		"GET /cmdb/models/{modelId}/revisions/{revisionId}/preview":                  s.previewRevision,
		"POST /cmdb/models/{modelId}/revisions/{revisionId}/transitions":             s.transitionRevision,
		"GET /cmdb/models/{modelId}/revisions":                                       s.listRevisions,
		"GET /cmdb/models/{modelId}/revisions/{revisionId}":                          s.getRevision,
		"POST /cmdb/models/{modelId}/variants":                                       s.createVariant,
		"GET /cmdb/models/{modelId}/variants":                                        s.listVariants,
		"POST /cmdb/models/{modelId}/revisions":                                      s.createModelRevision,
		"GET /cmdb/identity/lookup":                                                  s.lookup,
		"GET /cmdb/manufacturers":                                                    s.manufacturers,
		"GET /cmdb/models":                                                           s.listModels,
		"GET /cmdb/models/{modelId}":                                                 s.getModel,
		"POST /cmdb/models":                                                          s.createModel,
		"GET /cmdb/authority-policy":                                                 s.authorityPolicy,
		"GET /cmdb/overview":                                                         s.projectOverview,
		"GET /cmdb/assets":                                                           s.listAssets, "POST /cmdb/assets": s.createAsset,
		"GET /cmdb/assets/{assetId}": s.getAsset, "PATCH /cmdb/assets/{assetId}": s.updateAsset,
		"GET /projects/{projectId}/cmdb/assets": s.listAssets,
		"GET /cmdb/ci/{ciId}":                   s.getCI, "GET /cmdb/ci/{ciId}/external-refs": s.externalRefs,
		"POST /cmdb/ci/{ciId}/project-assignments":                      s.assign,
		"POST /cmdb/ci/{ciId}/project-assignments/{assignmentId}/close": s.closeAssignment,
	}
	for path, h := range routes {
		i := 0
		for path[i] != ' ' {
			i++
		}
		s.IAM.Route(m, path[:i]+" /api/v1"+path[i+1:], "", func(w http.ResponseWriter, r *http.Request) error {
			if iam.Current(r).TenantID == nil && !strings.HasPrefix(r.URL.Path, "/api/v1/cmdb/models") && r.URL.Path != "/api/v1/cmdb/manufacturers" && r.URL.Path != "/api/v1/cmdb/catalog" && r.URL.Path != "/api/v1/cmdb/model-extension-schemas" {
				return &iam.Failure{Status: 409, Code: "TENANT_CONTEXT_REQUIRED", Message: "Select a tenant first"}
			}
			err := h(w, r)
			var db *pgconn.PgError
			if errors.As(err, &db) {
				switch db.Code {
				case "23P01", "23505":
					return &iam.Failure{Status: 409, Code: "IDENTITY_CONFLICT", Message: "Conflicting identity or active assignment"}
				}
			}
			return err
		})
	}
}

func nonzeroID(r *http.Request, key string) (uuid.UUID, error) {
	id, e := iam.ID(r, key)
	if e != nil || id == uuid.Nil {
		return uuid.Nil, iam.Invalid
	}
	return id, nil
}
func etag(w http.ResponseWriter, revision int64) {
	w.Header().Set("ETag", `"`+strconv.FormatInt(revision, 10)+`"`)
}
func failure(status int, code, message string) error {
	return &iam.Failure{Status: status, Code: code, Message: message}
}

type accessScopeKey struct{ permission string }

type accessScope struct {
	Tenant          uuid.UUID
	Actor           uuid.UUID
	TenantGrant     bool
	Grants, Pending []byte
}

func (s *Service) scope(r *http.Request, permission string) (accessScope, error) {
	return s.scopeWithDB(r, s.IAM.Pool, permission)
}
func (s *Service) scopeWithDB(r *http.Request, db database.DBTX, permission string) (accessScope, error) {
	if cached, ok := r.Context().Value(accessScopeKey{permission}).(accessScope); ok {
		return cached, nil
	}
	p := iam.Current(r)
	out := accessScope{Tenant: *p.TenantID, Actor: p.UserID}
	grants, e := s.IAM.EngineeringGrantsWithDB(r.Context(), db, p, permission)
	if e != nil {
		return out, e
	}
	out.Grants, _ = json.Marshal(grants)
	creates, e := s.IAM.EngineeringGrantsWithDB(r.Context(), db, p, "cmdb.assets.create")
	if e != nil {
		return out, e
	}
	out.Pending, _ = json.Marshal(creates)
	out.TenantGrant, e = s.IAM.TenantGrantWithDB(r.Context(), db, p, permission)
	if p.ProjectID != nil {
		out.TenantGrant = false
	}
	return out, e
}

// 调用方的有效授权集合来自 IAM；SQL 只连接 CMDB 自己的时态关联，避免跨模块私有表访问。
const directVisibleCI = `(EXISTS(SELECT 1 FROM cmdb.pending_asset_access pa,
 jsonb_to_recordset($5::jsonb) AS g(project_id uuid,deployment_id uuid)
 WHERE pa.tenant_id=c.tenant_id AND pa.ci_id=c.ci_id AND pa.creator_id=$2 AND pa.consumed_at IS NULL
 AND pa.authorization_project_id=g.project_id AND (g.deployment_id IS NULL OR g.deployment_id=pa.authorization_deployment_id))
 OR (NOT EXISTS(SELECT 1 FROM cmdb.pending_asset_access pa WHERE pa.ci_id=c.ci_id AND pa.consumed_at IS NULL)
 AND ($3::boolean OR EXISTS(SELECT 1 FROM cmdb.project_ci_assignment a,
 jsonb_to_recordset($4::jsonb) AS g(project_id uuid,deployment_id uuid)
 WHERE a.tenant_id=c.tenant_id AND a.ci_id=c.ci_id AND a.project_id=g.project_id
 AND (g.deployment_id IS NULL OR a.deployment_id=g.deployment_id)
 AND tstzrange(a.valid_from,a.valid_to,'[)') @> now() AND a.recorded_to IS NULL))))`

// 组件不复制项目归属；访问由当前有效物理 Host 的授权派生。
const visibleHardwareCI = `((NOT EXISTS(SELECT 1 FROM cmdb.hardware_component hc WHERE hc.ci_id=c.ci_id) AND NOT EXISTS(SELECT 1 FROM cmdb.hardware_slot hs WHERE hs.ci_id=c.ci_id) AND NOT EXISTS(SELECT 1 FROM cmdb.mig_resource mr WHERE mr.ci_id=c.ci_id) AND NOT EXISTS(SELECT 1 FROM cmdb.termination_point ep WHERE ep.ci_id=c.ci_id) AND NOT EXISTS(SELECT 1 FROM cmdb.physical_connection pc WHERE pc.ci_id=c.ci_id) AND ` + directVisibleCI + `) OR EXISTS(SELECT 1 FROM cmdb.hardware_component_period hp
 JOIN cmdb.ci host ON host.tenant_id=hp.tenant_id AND host.ci_id=hp.root_asset_id
 WHERE hp.tenant_id=c.tenant_id AND hp.ci_id=c.ci_id AND hp.recorded_to IS NULL
 AND tstzrange(hp.valid_from,hp.valid_to,'[)') @> now()
 AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=host.ci_id AND ` + directVisibleCI + `)))`

const visiblePhysicalCI = `(` + visibleHardwareCI + ` OR EXISTS(SELECT 1 FROM cmdb.hardware_slot hs WHERE hs.tenant_id=c.tenant_id AND hs.ci_id=c.ci_id AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=hs.root_asset_id AND ` + directVisibleCI + `)))`

const visibleEndpointCI = `EXISTS(SELECT 1 FROM cmdb.termination_point ep WHERE ep.tenant_id=c.tenant_id AND ep.ci_id=c.ci_id AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=coalesce(ep.asset_id,(SELECT root_asset_id FROM cmdb.hardware_component_period hp WHERE hp.tenant_id=ep.tenant_id AND hp.ci_id=ep.component_id AND hp.recorded_to IS NULL AND tstzrange(hp.valid_from,hp.valid_to,'[)') @> now())) AND ` + directVisibleCI + `))`
const visibleCI = `(` + visiblePhysicalCI + ` OR ` + visibleEndpointCI + ` OR EXISTS(SELECT 1 FROM cmdb.mig_resource mr JOIN cmdb.hardware_component_period hp ON hp.tenant_id=mr.tenant_id AND hp.ci_id=mr.parent_gpu_ci_id WHERE mr.tenant_id=c.tenant_id AND mr.ci_id=c.ci_id AND hp.recorded_to IS NULL AND tstzrange(hp.valid_from,hp.valid_to,'[)') @> now() AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=hp.root_asset_id AND ` + directVisibleCI + `)) OR EXISTS(SELECT 1 FROM cmdb.physical_connection link WHERE link.tenant_id=c.tenant_id AND link.ci_id=c.ci_id
 AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=link.endpoint_a_id AND ` + visibleEndpointCI + `)
 AND EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=link.endpoint_b_id AND ` + visibleEndpointCI + `)
 AND (link.cable_id IS NULL OR EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.ci_id=link.cable_id AND ` + directVisibleCI + `))))`

func (s *Service) authorize(r *http.Request, db database.DBTX, id uuid.UUID, permission string) (accessScope, error) {
	scope, e := s.scopeWithDB(r, db, permission)
	if e != nil {
		return scope, e
	}
	var yes bool
	e = db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cmdb.ci c WHERE c.tenant_id=$1 AND c.ci_id=$6 AND `+visibleCI+`)`, scope.Tenant, scope.Actor, scope.TenantGrant, scope.Grants, scope.Pending, id).Scan(&yes)
	if e != nil {
		return scope, e
	}
	if !yes {
		return scope, iam.Missing
	}
	return scope, nil
}

func (s *Service) change(r *http.Request, tx pgx.Tx, id uuid.UUID, revision int64, kind string, fields []string) error {
	if e := database.New(tx).CMDBRecordAssetVersion(r.Context(), database.CMDBRecordAssetVersionParams{TenantID: *iam.Current(r).TenantID, CiID: id}); e != nil {
		return e
	}
	return s.componentChange(r, tx, id, revision, kind, fields)
}
func (s *Service) componentChange(r *http.Request, tx pgx.Tx, id uuid.UUID, revision int64, kind string, fields []string) error {
	eventID := uuid.New()
	_, e := tx.Exec(r.Context(), `INSERT INTO cmdb.ci_change_event(event_id,tenant_id,ci_id,aggregate_revision,event_type,changed_fields,actor_id) VALUES($1,$2,$3,$4,$5,$6,$7)`, eventID, iam.Current(r).TenantID, id, revision, kind, fields, iam.Current(r).UserID)
	if e != nil {
		return e
	}
	_, e = tx.Exec(r.Context(), `INSERT INTO integration.outbox_event(event_id,tenant_id,aggregate_ci_id,aggregate_revision,event_type) VALUES($1,$2,$3,$4,$5)`, eventID, iam.Current(r).TenantID, id, revision, kind)
	return e
}
func timeArg(r *http.Request, name string) (time.Time, error) {
	if v := r.URL.Query().Get(name); v != "" {
		t, e := time.Parse(time.RFC3339Nano, v)
		if e != nil {
			return t, iam.Invalid
		}
		return t.UTC(), nil
	}
	return time.Now().UTC(), nil
}
