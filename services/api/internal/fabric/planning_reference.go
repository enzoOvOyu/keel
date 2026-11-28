package fabric

import (
	"context"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	cm "keel/services/api/internal/cmdbclient"
	f "keel/services/api/internal/fabricclient"
	"keel/services/api/internal/iam"
)

func referenceProfileTitle(adapter string) string {
	switch adapter {
	case nxosAdapter:
		return "Cisco NX-OS 10.4"
	case mlnxAdapter:
		return "NVIDIA MLNX-OS 3.12"
	default:
		return "NVIDIA Cumulus 5.16"
	}
}

func referenceProfileID(project, model uuid.UUID, domain string) uuid.UUID {
	return uuid.NewSHA1(project, []byte("fabric:nvidia-reference:v1:"+model.String()+":"+domain))
}

var cumulusReferenceModel = regexp.MustCompile(`(?i)(^|[^a-z0-9])m?sn(2201|3700|4600|4700|5600|5610)[a-z]*([^a-z0-9]|$)`)
var nxosReferenceModel = regexp.MustCompile(`(?i)\b(?:N9K-C|N)93108TC-FX\b`)
var mlnxReferenceModel = regexp.MustCompile(`(?i)\bQM9700\b`)

func planningArchitectureTerms(models []string) []string {
	terms := []string{}
	for _, model := range models {
		words := strings.FieldsFunc(strings.ToLower(model), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		for i, word := range words {
			term := ""
			switch word {
			case "gb200", "gb300":
				if slices.Contains(words, "nvl72") {
					term = word + " nvl72"
				}
			case "h100", "h200", "b200", "b300":
				term = " " + word + " "
				if i > 0 && (words[i-1] == "dgx" || words[i-1] == "hgx") {
					term = words[i-1] + " " + word
				}
			}
			if term != "" && !slices.Contains(terms, term) {
				terms = append(terms, term)
			}
		}
	}
	sort.Strings(terms)
	return terms
}

func planningPlaneNames(asset cm.CmdbAsset, plan f.FabricPlan) []string {
	names := []string{}
	for _, member := range plan.Devices {
		if member.AssetId != asset.CiId {
			continue
		}
		for _, plane := range plan.Planes {
			if plane.PlaneId == member.PlaneId && !slices.Contains(names, plane.Name) {
				names = append(names, plane.Name)
			}
		}
	}
	if len(names) == 0 {
		if source := inheritedPreparation(asset).InheritedPlane; nonempty(source) {
			names = append(names, *source)
		}
	}
	sort.Strings(names)
	return names
}

func planningPlaneKeys(asset cm.CmdbAsset, plan f.FabricPlan, purposes []string) []string {
	keys := []string{}
	for _, member := range plan.Devices {
		if member.AssetId == asset.CiId {
			keys = append(keys, member.PlaneId.String())
		}
	}
	if len(keys) == 0 {
		keys = append(keys, planningPlaneNames(asset, plan)...)
		keys = append(keys, purposes...)
	}
	sort.Strings(keys)
	return keys
}

// 调用方已按项目端接及用途核对配置域。此处只匹配参考适配器的适用型号。
func referencePlanningProfile(w f.FabricWorkspace, asset cm.CmdbAsset, domain string) (f.FabricConfigProfile, bool) {
	if asset.AssetType != "switch" || asset.ModelRevisionId == nil || asset.ModelName == nil {
		return f.FabricConfigProfile{}, false
	}
	match := cumulusReferenceModel.FindStringSubmatch(*asset.ModelName)
	adapter, train := cumulusAdapter, "5.16"
	switch {
	case len(match) != 0:
	case nxosReferenceModel.MatchString(*asset.ModelName):
		adapter, train = nxosAdapter, "10.4"
	case mlnxReferenceModel.MatchString(*asset.ModelName):
		adapter, train = mlnxAdapter, "3.12"
	default:
		return f.FabricConfigProfile{}, false
	}
	if nativeCLI(adapter) && domain != "baseline" && domain != "port" {
		return f.FabricConfigProfile{}, false
	}
	title := referenceProfileTitle(adapter)
	profile := f.FabricConfigProfile{
		ProfileId: referenceProfileID(w.ProjectId, *asset.ModelRevisionId, domain),
		Revision:  1, Status: "published", Name: title + " · " + domain,
		CreatedAt: w.CreatedAt, Domain: f.FabricConfigProfileDomain(domain), Adapter: f.FabricConfigProfileAdapter(adapter),
		ModelRevisionIds: []uuid.UUID{*asset.ModelRevisionId}, Roles: []string{}, NosVersionPrefix: train,
		TaskKey: "fabric.switch_configure.v1", ChangeNote: title + " reference · revision 1",
	}
	switch domain {
	case "baseline":
		profile.Target.Baseline = &f.FabricBaselineConfig{}
	case "port":
		state := f.FabricPortSettingsAdminState("up")
		profile.PortDefaults = &f.FabricPortSettings{AdminState: &state}
	case "routing":
		// ASN、路由邻居及站点参数由实际工程输入提供。
	case "roce":
		if match[2] == "2201" {
			return f.FabricConfigProfile{}, false
		}
		profile.Target.Roce = &f.FabricRoCEConfig{Mode: "lossless"}
	default:
		return f.FabricConfigProfile{}, false
	}
	return profile, true
}

func storePlanningReferences(ctx context.Context, tx pgx.Tx, actor iam.Principal, references map[uuid.UUID]f.FabricConfigProfile) error {
	ids := make([]uuid.UUID, 0, len(references))
	for id := range references {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].String() < ids[j].String() })
	for _, id := range ids {
		profile := references[id]
		var defaults []byte
		if profile.PortDefaults != nil {
			defaults = jsonBytes(profile.PortDefaults)
		}
		_, err := tx.Exec(ctx, `INSERT INTO fabric.config_profile_revision
			(profile_id,revision,tenant_id,project_id,name,domain,adapter,nos_version_prefix,model_revision_ids,roles,target,change_note,created_by,port_defaults)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14) ON CONFLICT DO NOTHING`,
			profile.ProfileId, profile.Revision, actor.TenantID, actor.ProjectID, profile.Name, profile.Domain, profile.Adapter,
			profile.NosVersionPrefix, profile.ModelRevisionIds, profile.Roles, jsonBytes(profile.Target), profile.ChangeNote, actor.UserID, defaults)
		if err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO fabric.config_profile_publication(profile_id,revision,published_by)
			VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, profile.ProfileId, profile.Revision, actor.UserID); err != nil {
			return err
		}
	}
	return nil
}
