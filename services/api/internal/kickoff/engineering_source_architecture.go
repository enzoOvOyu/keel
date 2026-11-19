package kickoff

import (
	"context"
	"sort"
	"strings"

	"github.com/google/uuid"
)

type rackSourceKey struct{ site, cage, rack string }
type rackSourceMember struct {
	name, model, role string
	candidate         uuid.UUID
}

type rackSourceMatch struct {
	Rack          string `json:"rack"`
	Site          string `json:"site,omitempty"`
	Cage          string `json:"cage,omitempty"`
	Platform      string `json:"platform,omitempty"`
	PlatformBasis string `json:"platform_basis,omitempty"`
	Conflict      bool   `json:"conflict,omitempty"`
	ComputeTrays  int    `json:"compute_trays"`
	SwitchTrays   int    `json:"switch_trays"`
	PowerShelves  int    `json:"power_shelves"`
	OOBDevices    int    `json:"oob_devices"`
}

func rackSourceArchitecture(members map[rackSourceKey][]rackSourceMember, profiles []string) []rackSourceMatch {
	hints := map[string]bool{}
	for _, profile := range profiles {
		hints[strings.ToLower(profile)] = true
	}
	out := []rackSourceMatch{}
	for key, inventory := range members {
		roles := map[string]map[string]bool{}
		devices := map[string]bool{}
		platforms := map[string]bool{}
		for _, member := range inventory {
			name := engineeringName(member.name)
			for _, value := range []string{member.model, member.role} {
				tokens := strings.FieldsFunc(strings.ToLower(value), func(r rune) bool {
					return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
				})
				for _, token := range tokens {
					switch token {
					case "gb200", "gb300":
						platforms[token] = true
					}
				}
				if name == "" || len(tokens) == 0 {
					continue
				}
				role := tokens[len(tokens)-1]
				switch role {
				case "gpu", "nvsw", "pwr", "oob":
					if roles[role] == nil {
						roles[role] = map[string]bool{}
					}
					roles[role][name] = true
					devices[name] = true
				}
			}
		}
		// Only the complete, distinct per-rack tray signature supports the
		// architecture candidate. Power and OOB counts are project evidence.
		compute, switches := len(roles["gpu"]), len(roles["nvsw"])
		power, oob := len(roles["pwr"]), len(roles["oob"])
		if compute != 18 || switches != 9 || compute+switches+power+oob != len(devices) {
			continue
		}
		match := rackSourceMatch{Rack: key.rack, Site: key.site, Cage: key.cage, ComputeTrays: compute, SwitchTrays: switches, PowerShelves: power, OOBDevices: oob}
		if len(platforms) == 1 {
			for platform := range platforms {
				match.Platform, match.PlatformBasis = platform, "source"
				match.Conflict = (hints["gb200"] || hints["gb300"]) && !hints[platform]
			}
		} else if len(platforms) > 1 {
			match.Conflict = true
		} else if hints["gb200"] != hints["gb300"] {
			match.Platform, match.PlatformBasis = "gb200", "selected_profile"
			if hints["gb300"] {
				match.Platform = "gb300"
			}
		}
		out = append(out, match)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		return a.Site+"\x00"+a.Cage+"\x00"+a.Rack < b.Site+"\x00"+b.Cage+"\x00"+b.Rack
	})
	return out
}

func sourceRackKey(attrs, engineering map[string]any) rackSourceKey {
	return rackSourceKey{
		engineeringName(textField(engineering, "location.site")),
		engineeringName(textField(engineering, "location.cage")),
		engineeringName(textField(attrs, "rack_name")),
	}
}

func (s *Service) sourceRackInventory(ctx context.Context, id uuid.UUID) (map[rackSourceKey][]rackSourceMember, error) {
	rows, err := s.IAM.Pool.Query(ctx, `SELECT c.candidate_id, COALESCE(a->'engineering'->>'location.site',''), COALESCE(a->'engineering'->>'location.cage',''), a->>'rack_name', COALESCE(a->>'display_name',''), COALESCE(a->>'model_name',''), COALESCE(a->'engineering'->>'device.assembly_role','')
 FROM kickoff.candidate c CROSS JOIN LATERAL (SELECT c.content->'attributes' a) attrs
 WHERE c.import_id=$1 AND c.review_state NOT IN ('superseded','rejected') AND c.content->>'entity_type'='device' AND nullif(btrim(a->>'rack_name'),'') IS NOT NULL`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	members := map[rackSourceKey][]rackSourceMember{}
	for rows.Next() {
		var key rackSourceKey
		var member rackSourceMember
		if err := rows.Scan(&member.candidate, &key.site, &key.cage, &key.rack, &member.name, &member.model, &member.role); err != nil {
			return nil, err
		}
		key = rackSourceKey{engineeringName(key.site), engineeringName(key.cage), engineeringName(key.rack)}
		members[key] = append(members[key], member)
	}
	return members, rows.Err()
}

func sourceRackCategory(member rackSourceMember) string {
	for _, value := range []string{member.role, member.model} {
		tokens := strings.FieldsFunc(strings.ToLower(value), func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
		})
		if len(tokens) == 0 {
			continue
		}
		switch tokens[len(tokens)-1] {
		case "gpu":
			return "compute_tray"
		case "nvsw":
			return "switch_tray"
		case "pwr":
			return "power_shelf"
		}
	}
	return ""
}
