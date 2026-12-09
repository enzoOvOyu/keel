package skill

import (
	_ "embed"
	"encoding/json"
	"path"
	"slices"

	cm "keel/services/api/internal/cmdbclient"
)

// The same document rule binds catalog template paths in the preview and the solver.
// @row and @aggregation are site roles, all other peers are members of the same rack.
type AssemblyWiring struct {
	Page      int                `json:"page"`
	Rules     []AssemblyWire     `json:"rules"`
	Materials []AssemblyMaterial `json:"materials"`
}
type AssemblyWire struct {
	MemberLabel string `json:"member_label,omitempty"`
	PeerLabel   string `json:"peer_label,omitempty"`
	Member      string `json:"member"`
	Port        string `json:"port,omitempty"`
	Peer        string `json:"peer"`
	Count       int    `json:"count,omitempty"`
	Rate        int64  `json:"rate_bps"`
}
type AssemblyMaterial struct {
	Component string `json:"component"`
	Label     string `json:"label"`
}

//go:embed architecture_document/assembly-wiring.schema.json
var AssemblyWiringSchema json.RawMessage

func CatalogAssemblyWiring(model cm.CmdbModelRevision) *AssemblyWiring {
	if model.Specification.Extensions == nil {
		return nil
	}
	raw := (*model.Specification.Extensions)["assembly_wiring"]
	if raw == nil {
		return nil
	}
	buf, err := json.Marshal(raw)
	var rules AssemblyWiring
	if err != nil || json.Unmarshal(buf, &rules) != nil || rules.Page < 1 {
		return nil
	}
	return &rules
}

func (w *AssemblyWiring) MemberRule(instance, port string) *AssemblyWire {
	if w == nil {
		return nil
	}
	member := path.Dir(instance)
	index := slices.IndexFunc(w.Rules, func(r AssemblyWire) bool { return r.Member == member && r.Port == port })
	if index < 0 {
		return nil
	}
	return &w.Rules[index]
}

// Bind published facts first. Retrieved designations may label the same plug.
// A derived clause cannot move an already registered plug to a different peer.
func MergeCatalogWiring(published, derived AssemblyWiring) AssemblyWiring {
	out := AssemblyWiring{Page: published.Page, Rules: slices.Clone(published.Rules), Materials: slices.Clone(published.Materials)}
	for _, in := range derived.Rules {
		i := slices.IndexFunc(out.Rules, func(r AssemblyWire) bool { return r.Member == in.Member && r.Port == in.Port })
		if i < 0 {
			out.Rules = append(out.Rules, in)
			continue
		}
		if r := &out.Rules[i]; r.Peer == in.Peer && r.Rate == in.Rate {
			r.MemberLabel, r.PeerLabel = in.MemberLabel, in.PeerLabel
		}
	}
	for _, in := range derived.Materials {
		if !slices.ContainsFunc(out.Materials, func(m AssemblyMaterial) bool { return m.Component == in.Component }) {
			out.Materials = append(out.Materials, in)
		}
	}
	return out
}
