package fabric

import (
	"context"
	"embed"
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/santhosh-tekuri/jsonschema/v6"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
	"net/http"
	"strings"
)

//go:embed configuration-profile-schema.json configuration-preview-schema.json configuration-result-schema.json collection-result-schema.json
var configurationSchemas embed.FS
var compiledConfigurationSchemas = func() map[string]*jsonschema.Schema {
	out := map[string]*jsonschema.Schema{}
	for _, name := range []string{"profile", "preview", "result", "collection-result"} {
		b, e := configurationSchemas.ReadFile(func() string {
			if name == "collection-result" {
				return "collection-result-schema.json"
			}
			return "configuration-" + name + "-schema.json"
		}())
		if e != nil {
			panic(e)
		}
		var raw any
		if e = json.Unmarshal(b, &raw); e != nil {
			panic(e)
		}
		compiler := jsonschema.NewCompiler()
		compiler.AssertFormat()
		if e = compiler.AddResource("urn:keel:fabric:"+name, raw); e != nil {
			panic(e)
		}
		out[name], e = compiler.Compile("urn:keel:fabric:" + name)
		if e != nil {
			panic(e)
		}
	}
	return out
}()

func validateConfiguration(name string, v any) error {
	var normalized any
	if e := json.Unmarshal(jsonBytes(v), &normalized); e != nil {
		return e
	}
	if e := compiledConfigurationSchemas[name].Validate(normalized); e != nil {
		return taskError("FABRIC_CONFIGURATION_INVALID", e.Error())
	}
	return nil
}
func (s *Service) registerConfiguration(m *http.ServeMux) {
	for path, h := range map[string]iam.Handler{
		"PUT /fabric/configuration/changesets/{changeset_id}/connection": s.updateConfigurationConnection,
		"GET /fabric/configuration/changesets/{changeset_id}/commands":   s.getCommandReview, "PUT /fabric/configuration/changesets/{changeset_id}/commands": s.saveCommandReview, "GET /fabric/configuration/changesets/{changeset_id}/targets": s.listConfigurationTargets,
		"GET /fabric/configuration/profiles": s.listConfigProfiles, "POST /fabric/configuration/profiles": s.saveConfigProfile, "PUT /fabric/configuration/profiles/{profile_id}": s.saveConfigProfile, "POST /fabric/configuration/profiles/{profile_id}/publish": s.publishConfigProfile,
		"GET /fabric/configuration/changesets": s.listChangeSets, "POST /fabric/configuration/changesets": s.previewChangeSet, "GET /fabric/configuration/changesets/{changeset_id}": s.getChangeSet, "POST /fabric/configuration/changesets/{changeset_id}/approve": s.approveChangeSet, "POST /fabric/configuration/changesets/{changeset_id}/launch": s.launchChangeSet,
		"POST /fabric/configuration/changesets/{changeset_id}/dry-run": s.readbackChangeSet,
	} {
		s.IAM.Route(m, strings.Replace(path, " /", " /api/v1/", 1), "", h)
	}
}

type configurationCatalog interface {
	ImportModelTemplates(context.Context, iam.Principal, []uuid.UUID) (map[uuid.UUID]cm.CmdbModelRevision, error)
}

const configProfileJSON = `(to_jsonb(p)-ARRAY['tenant_id','project_id','created_by'])||jsonb_build_object('task_key','fabric.switch_configure.v1','expected_revision',p.revision-1,'status',CASE WHEN EXISTS(SELECT 1 FROM fabric.config_profile_publication pub WHERE pub.profile_id=p.profile_id AND pub.revision=p.revision)THEN 'published' ELSE 'draft' END)`

func (s *Service) configProfile(ctx context.Context, p iam.Principal, id uuid.UUID, revision int) (out f.FabricConfigProfile, e error) {
	var b []byte
	e = s.IAM.Pool.QueryRow(ctx, `SELECT `+configProfileJSON+` FROM fabric.config_profile_revision p WHERE tenant_id=$1 AND project_id=$2 AND profile_id=$3 AND revision=$4`, p.TenantID, p.ProjectID, id, revision).Scan(&b)
	if e == pgx.ErrNoRows {
		return out, iam.Missing
	}
	if e == nil {
		e = json.Unmarshal(b, &out)
	}
	return
}
func (s *Service) saveConfigProfile(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.configure", true); e != nil {
		return e
	}
	var in f.FabricConfigProfileWrite
	if e := iam.Decode(r, &in); e != nil {
		return e
	}
	if e := validateConfiguration("profile", in); e != nil {
		return e
	}
	if !(in.Domain == "port" && in.PortDefaults != nil) {
		if e := validateConfigurationDomain(string(in.Domain), in.Target); e != nil {
			return e
		}
	}
	train := map[string]string{cumulusAdapter: "5.16", nxosAdapter: "10.4", mlnxAdapter: "3.12"}[string(in.Adapter)]
	if train == "" || !cliVersionMatches(string(in.Adapter), train, in.NosVersionPrefix) ||
		nativeCLI(string(in.Adapter)) && in.Domain != "baseline" && in.Domain != "port" {
		return taskError("CONFIG_ADAPTER_VERSION_UNSUPPORTED", "Select a supported NOS train and configuration domain")
	}
	if in.Domain == "roce" && len(in.ModelRevisionIds) == 0 {
		return taskError("ROCE_MODEL_SCOPE_REQUIRED", "Select supported exact model revisions for the ASIC-specific RoCE profile")
	}
	id := uuid.New()
	if r.Method == "PUT" {
		var e error
		id, e = iam.ID(r, "profile_id")
		if e != nil {
			return e
		}
	}
	p := *iam.Current(r)
	revision := 0
	e := s.IAM.Transaction(r, "fabric.configuration.profile.save", id.String(), func(tx pgx.Tx) error {
		if _, e := tx.Exec(r.Context(), `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, id.String()); e != nil {
			return e
		}
		if e := tx.QueryRow(r.Context(), `SELECT coalesce(max(revision),0) FROM fabric.config_profile_revision WHERE profile_id=$1 AND tenant_id=$2 AND project_id=$3`, id, p.TenantID, p.ProjectID).Scan(&revision); e != nil {
			return e
		}
		if revision != in.ExpectedRevision {
			return iam.Conflict
		}
		if r.Method == "PUT" && revision == 0 {
			return iam.Missing
		}
		revision++
		_, e := tx.Exec(r.Context(), `INSERT INTO fabric.config_profile_revision(profile_id,revision,tenant_id,project_id,name,domain,adapter,nos_version_prefix,model_revision_ids,roles,target,change_note,created_by,port_defaults)VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14)`, id, revision, p.TenantID, p.ProjectID, strings.TrimSpace(in.Name), in.Domain, in.Adapter, in.NosVersionPrefix, in.ModelRevisionIds, in.Roles, in.Target, in.ChangeNote, p.UserID, in.PortDefaults)
		iam.Audit(r, nil, map[string]any{"profile_id": id, "revision": revision})
		return e
	})
	if e != nil {
		return e
	}
	out, e := s.configProfile(r.Context(), p, id, revision)
	if e != nil {
		return e
	}
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) publishConfigProfile(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.configure", true); e != nil {
		return e
	}
	id, e := iam.ID(r, "profile_id")
	if e != nil {
		return e
	}
	var in f.FabricProfilePublish
	if iam.Decode(r, &in) != nil || in.ExpectedRevision < 1 {
		return iam.Invalid
	}
	p := *iam.Current(r)
	out, e := s.configProfile(r.Context(), p, id, in.ExpectedRevision)
	if e != nil {
		return e
	}
	if len(out.ModelRevisionIds) > 0 {
		catalog, ok := s.CMDB.(configurationCatalog)
		if !ok {
			return iam.Unavailable
		}
		models, e := catalog.ImportModelTemplates(r.Context(), p, out.ModelRevisionIds)
		if e != nil {
			return e
		}
		for _, id := range out.ModelRevisionIds {
			model, ok := models[id]
			if !ok {
				return taskError("PROFILE_MODEL_REVISION_UNAVAILABLE", "Select an accessible published model revision")
			}
			if out.Domain == "roce" && (model.Specification.Infrastructure == nil || model.Specification.Infrastructure.SwitchAsic == nil || !strings.Contains(strings.ToLower(*model.Specification.Infrastructure.SwitchAsic), "spectrum")) {
				return taskError("ROCE_ASIC_CAPABILITY_MISSING", "This NVUE RoCE adapter needs an explicitly documented NVIDIA Spectrum ASIC in the selected model revision")
			}
		}
	}
	e = s.IAM.Transaction(r, "fabric.configuration.profile.publish", id.String(), func(tx pgx.Tx) error {
		_, e := tx.Exec(r.Context(), `INSERT INTO fabric.config_profile_publication(profile_id,revision,published_by)VALUES($1,$2,$3)ON CONFLICT DO NOTHING`, id, in.ExpectedRevision, p.UserID)
		return e
	})
	if e != nil {
		return e
	}
	out.Status = "published"
	iam.JSON(w, 200, out)
	return nil
}
func (s *Service) listConfigProfiles(w http.ResponseWriter, r *http.Request) error {
	if _, e := s.scope(r, "fabric.read", false); e != nil {
		return e
	}
	status := r.URL.Query().Get("status")
	if status != "" && status != "all" && status != "draft" && status != "published" {
		return iam.Invalid
	}
	after, limit, e := ztpPage(r)
	if e != nil {
		return e
	}
	p := iam.Current(r)
	rows, e := s.IAM.Pool.Query(r.Context(), `SELECT `+configProfileJSON+` FROM(SELECT DISTINCT ON(profile_id)* FROM fabric.config_profile_revision WHERE tenant_id=$1 AND project_id=$2 AND profile_id>$3 AND ($5::text IN('','all')OR ($5='published')=EXISTS(SELECT 1 FROM fabric.config_profile_publication pub WHERE pub.profile_id=fabric.config_profile_revision.profile_id AND pub.revision=fabric.config_profile_revision.revision)) ORDER BY profile_id,revision DESC)p ORDER BY profile_id LIMIT $4`, p.TenantID, p.ProjectID, after, limit+1, status)
	if e != nil {
		return e
	}
	defer rows.Close()
	out := f.FabricConfigProfilePage{Items: []f.FabricConfigProfile{}}
	for rows.Next() {
		var b []byte
		var v f.FabricConfigProfile
		if e = rows.Scan(&b); e != nil {
			return e
		}
		if e = json.Unmarshal(b, &v); e != nil {
			return e
		}
		if len(out.Items) == limit {
			out.HasMore = true
			break
		}
		out.Items = append(out.Items, v)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	if out.HasMore {
		cursor := ztpPageBinding(r) + "." + out.Items[len(out.Items)-1].ProfileId.String()
		out.NextCursor = &cursor
	}
	iam.JSON(w, 200, out)
	return nil
}
func validateConfigurationDomain(domain string, c f.FabricNetworkConfiguration) error {
	if c.Addressing != nil {
		return taskError("DEVICE_ADDRESS_TARGET_REQUIRED", "现场地址请在设备IP规划录入，不放入共享配置模板")
	}
	sections := 0
	if c.Baseline != nil {
		sections++
		if domain != "baseline" {
			return iam.Invalid
		}
	}
	if c.Ports != nil {
		sections++
		if domain != "port" {
			return iam.Invalid
		}
		for _, port := range *c.Ports {
			if port.Switchport != nil {
				if _, err := normalizedSwitchport(*port.Switchport); err != nil {
					return err
				}
			}
		}
	}
	if c.Routing != nil {
		sections++
		if domain != "routing" {
			return iam.Invalid
		}
	}
	if c.Roce != nil {
		sections++
		if domain != "roce" {
			return iam.Invalid
		}
	}
	if sections != 1 {
		return taskError("CONFIG_PROFILE_DOMAIN_MISMATCH", "A profile owns exactly one configuration domain")
	}
	return nil
}
