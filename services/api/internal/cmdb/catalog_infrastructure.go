package cmdb

import (
	"encoding/json"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	contract "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/iam"
	"maps"
	"net/http"
	"strings"
)

func infrastructureIssues(in contract.CmdbModelRevision) []contract.CmdbModelPreviewIssue {
	out := []contract.CmdbModelPreviewIssue{}
	issue := func(path, msg string) {
		out = append(out, contract.CmdbModelPreviewIssue{Code: "MODEL_PROFILE_INVALID", FieldPath: path, Message: msg, Blocking: true})
	}
	profile := in.Specification.Infrastructure
	if profile != nil {
		raw, _ := json.Marshal(profile)
		var v map[string]any
		_ = json.Unmarshal(raw, &v)
		category := string(profile.Category)
		if profile.SchemaVersion != "cmdb.infrastructure.v1" || !strings.Contains("|server|gpu|switch|rack|pdu|ups|other|baseboard|rack_scale_system|", "|"+category+"|") {
			issue("specification.infrastructure", "Unsupported profile category or schema version")
		}
		for k, val := range v {
			if n, ok := val.(float64); ok && (n < 0 || n == 0 && !strings.Contains("|static_load_kg|dynamic_load_kg|typical_power_w|maximum_power_w|", "|"+k+"|")) {
				issue("specification.infrastructure."+k, "Value must be non-negative")
			}
			if str, ok := val.(string); ok && strings.TrimSpace(str) == "" {
				issue("specification.infrastructure."+k, "Empty profile string")
			}
			if strings.HasPrefix(k, "switch_") && category != "switch" {
				issue("specification.infrastructure."+k, "Switch-only field")
			}
			if strings.Contains("|rack_height_u|mounting_width_inches|usable_depth_mm|rail_depth_min_mm|rail_depth_max_mm|static_load_kg|dynamic_load_kg|", "|"+k+"|") && category != "rack" && category != "rack_scale_system" {
				issue("specification.infrastructure."+k, "Rack-only geometry field")
			}
			if strings.Contains("|phase_count|rated_power_va|output_power_w|outlet_count|outlet_type|", "|"+k+"|") && category != "pdu" && category != "ups" {
				issue("specification.infrastructure."+k, "Power equipment field")
			}
		}
		for _, pair := range [][2]string{{"rail_depth_min_mm", "rail_depth_max_mm"}, {"input_voltage_min_v", "input_voltage_max_v"}, {"typical_power_w", "maximum_power_w"}} {
			a, aok := v[pair[0]].(float64)
			b, bok := v[pair[1]].(float64)
			if aok && bok && a > b {
				issue("specification.infrastructure."+pair[1], "Upper bound is below lower bound")
			}
		}
		if category == "rack" && (profile.RackHeightU == nil || *profile.RackHeightU < 1) {
			issue("specification.infrastructure.rack_height_u", "Rack usable U capacity is required")
		}
		if category == "switch" && len(sliceOrEmpty(in.PortTemplates)) == 0 {
			issue("port_templates", "Switch requires physical expected port templates")
		}
		if profile.PhaseCount != nil && *profile.PhaseCount != 1 && *profile.PhaseCount != 3 {
			issue("specification.infrastructure.phase_count", "Phase count must be 1 or 3")
		}
	}
	ports := map[string]bool{}
	for _, p := range sliceOrEmpty(in.PortTemplates) {
		ports[p.TemplatePath] = true
	}
	for _, p := range sliceOrEmpty(in.PortTemplates) {
		modes := map[string]bool{}
		var max int
		for _, s := range p.SupportedSpeedBps {
			if s > max {
				max = s
			}
		}
		for _, m := range sliceOrEmpty(p.BreakoutModes) {
			path := "port_templates." + p.TemplatePath
			if m.ModeName == "" || modes[m.ModeName] || m.ChildCount < 2 || m.ChildCount > 16 || m.ChildSpeedBps < 1 || strings.TrimSpace(m.SourceSoftware) == "" {
				issue(path, "Invalid or duplicate breakout capability")
			}
			modes[m.ModeName] = true
			if max > 0 && int64(m.ChildCount)*int64(m.ChildSpeedBps) > int64(max) {
				issue(path, "Breakout exceeds physical cage capacity")
			}
			for _, peer := range m.RequiresDisabledTemplatePaths {
				if peer == p.TemplatePath || !ports[peer] {
					issue(path, "Disabled peer must reference another template in this revision")
				}
			}
		}
	}
	if profile := in.Specification.OpticalShuffle; profile != nil {
		known := make(map[string]contract.CmdbPortTemplate, len(ports))
		for _, p := range sliceOrEmpty(in.PortTemplates) {
			known[p.TemplatePath] = p
		}
		if err := validateOpticalShuffle(*profile, known); err != "" {
			issue("specification.optical_shuffle", err)
		}
	}

	return out
}

func validateOpticalShuffle(profile contract.CmdbOpticalShuffleProfile, ports map[string]contract.CmdbPortTemplate) string {
	if profile.LineRateBps <= 0 || len(profile.Mappings) == 0 || len(profile.Mappings) > 16384 {
		return "Declare the model's documented passive channel mappings"
	}
	used := make(map[contract.CmdbOpticalShuffleChannel]bool, 2*len(profile.Mappings))
	for _, mapping := range profile.Mappings {
		if mapping.Ingress.PortTemplatePath == mapping.Egress.PortTemplatePath {
			return "Each mapping requires distinct connector templates"
		}
		for _, endpoint := range []contract.CmdbOpticalShuffleChannel{mapping.Ingress, mapping.Egress} {
			port, ok := ports[endpoint.PortTemplatePath]
			if !ok || port.Connector == nil || *port.Connector == "" || endpoint.Channel < 1 || endpoint.Channel > 64 {
				return "Each mapped channel requires a connector in this revision and a valid channel number"
			}
			if used[endpoint] {
				return "A passive channel may connect to only one peer channel"
			}
			used[endpoint] = true
		}
	}
	return ""
}

func (s *Service) saveInfrastructure(r *http.Request, tx pgx.Tx, id uuid.UUID, in contract.CmdbModelRevisionCreate) error {
	extensions := map[string]any{}
	if in.Specification.Extensions != nil {
		maps.Copy(extensions, *in.Specification.Extensions)
	}
	if _, exists := extensions["keel.optical_shuffle.v1"]; exists {
		return failure(422, "MODEL_PROFILE_INVALID", "Use the typed optical_shuffle property")
	}
	if profile := in.Specification.OpticalShuffle; profile != nil {
		extensions["keel.optical_shuffle.v1"] = profile
	}
	rawExtensions, err := json.Marshal(extensions)
	if err != nil {
		return err
	}
	if _, e := tx.Exec(r.Context(), `UPDATE cmdb.model_revision SET extension_schema_id=$2,extensions=$3 WHERE model_revision_id=$1`, id, in.Specification.ExtensionSchemaId, rawExtensions); e != nil {
		return e
	}
	initial := "draft"
	if in.InitialState != nil {
		initial = string(*in.InitialState)
	}
	if initial != "draft" && initial != "candidate" {
		return iam.Invalid
	}
	if in.OriginProjectId != nil {
		if e := s.Projects.CheckEngineeringScope(r.Context(), tx, iam.Current(r), *in.OriginProjectId, nil, "cmdb.models.manage", true); e != nil {
			return e
		}
	}
	if in.BasedOnRevisionId != nil {
		var yes bool
		e := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM cmdb.model_revision WHERE model_revision_id=$1 AND(tenant_id IS NULL OR tenant_id=(SELECT tenant_id FROM cmdb.model_revision WHERE model_revision_id=$2)))`, in.BasedOnRevisionId, id).Scan(&yes)
		if e != nil {
			return e
		}
		if !yes {
			return iam.Missing
		}
	}
	_, e := tx.Exec(r.Context(), `UPDATE cmdb.model_revision SET state=$2,origin_project_id=$3,based_on_revision_id=$4,review_required=$5 WHERE model_revision_id=$1`, id, initial, in.OriginProjectId, in.BasedOnRevisionId, initial == "candidate" || in.Specification.Infrastructure != nil || in.Specification.OpticalShuffle != nil)
	if e != nil {
		return e
	}
	if in.Specification.Infrastructure != nil {
		raw, _ := json.Marshal(in.Specification.Infrastructure)
		_, e = tx.Exec(r.Context(), `INSERT INTO cmdb.infrastructure_profile SELECT (jsonb_populate_record(NULL::cmdb.infrastructure_profile,$2::jsonb||jsonb_build_object('model_revision_id',$1::text))).*`, id.String(), raw)
		if e != nil {
			return e
		}
	}
	rows := [][]any{}
	for _, p := range sliceOrEmpty(in.PortTemplates) {
		for _, m := range sliceOrEmpty(p.BreakoutModes) {
			rows = append(rows, []any{id, p.TemplatePath, m.ModeName, m.ChildCount, m.ChildSpeedBps, m.SourceSoftware, m.RequiresDisabledTemplatePaths})
		}
	}
	if len(rows) > 0 {
		_, e = tx.CopyFrom(r.Context(), pgx.Identifier{"cmdb", "port_breakout_mode"}, []string{"model_revision_id", "template_path", "mode_name", "child_count", "child_speed_bps", "source_software", "requires_disabled_template_paths"}, pgx.CopyFromRows(rows))
	}
	return e
}
