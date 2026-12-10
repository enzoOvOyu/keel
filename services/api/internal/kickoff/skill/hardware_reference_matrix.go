package skill

import (
	_ "embed"
	"encoding/json"
	"slices"

	"github.com/google/uuid"
	cm "keel/services/api/internal/cmdbclient"
	c "keel/services/api/internal/kickoffclient"
)

//go:embed hardware_reference_matrix.json
var hardwareReferenceData []byte

type RackElevationExample struct {
	Page    int      `json:"page"`
	RackU   int      `json:"rack_u"`
	DeviceU int      `json:"device_u"`
	Parts   []string `json:"parts"`
	Starts  []int    `json:"starts"`
}

func ReferenceRackElevation(reference, part string) *RackElevationExample {
	doc := referenceGuide(reference)
	if doc != nil {
		for i := range doc.Elevations {
			if slices.Contains(doc.Elevations[i].Parts, part) {
				return &doc.Elevations[i]
			}
		}
	}
	return nil
}

type AssemblyElevationExample struct {
	Page    int `json:"page"`
	RackU   int `json:"rack_u"`
	Members map[string]struct {
		Height int   `json:"height"`
		Starts []int `json:"starts"`
	} `json:"members"`
}

func ReferenceAssemblyElevation(ref string, variant uuid.UUID) *AssemblyElevationExample {
	for _, r := range hardwareReferences {
		if r.ID == ref && slices.Contains(r.VariantIDs, variant) && r.Document != nil {
			return r.Document.Assembly
		}
	}
	return nil
}

type referenceDocument struct {
	Assembly    *AssemblyElevationExample `json:"assembly_elevation,omitempty"`
	Elevations  []RackElevationExample    `json:"elevations,omitempty"`
	URL         string                    `json:"url"`
	SHA256      string                    `json:"sha256"`
	SizingPages []int                     `json:"sizing_pages,omitempty"`
	Pages       []referencePage           `json:"pages"`
}

type referencePage struct {
	Shared   bool   `json:"shared,omitempty"`
	Synopsis string `json:"synopsis"`
	Page     int    `json:"page"`
	Section  string `json:"section"`
	Anchor   string `json:"anchor"`
	Question string `json:"question"`
}

func referenceGuide(id string) *referenceDocument {
	for _, row := range hardwareReferences {
		if row.ID == id && row.Document != nil {
			doc := *row.Document
			if row.Fabric == nil {
				for _, other := range hardwareReferences {
					if other.Fabric != nil && other.Document != nil && other.Document.SHA256 == doc.SHA256 {
						doc.Pages = slices.Clone(doc.Pages)
						for _, p := range other.Document.Pages {
							if p.Shared {
								doc.Pages = append(doc.Pages, p)
							}
						}
					}
				}
			}
			return &doc
		}
	}
	return nil
}

func layoutForReference(id string) *c.KickoffComputeReferenceLayout {
	for _, row := range hardwareReferences {
		if row.ID == id {
			return row.Layout
		}
	}
	return nil
}

type hardwareReference struct {
	NodeFabric       *NodeFabricProgram                           `json:"node_fabric"`
	Fabric           *ConvergedRule                               `json:"converged_fabric"`
	Platform         string                                       `json:"platform"`
	Layout           *c.KickoffComputeReferenceLayout             `json:"reference_layout"`
	Document         *referenceDocument                           `json:"document_evidence"`
	ID               string                                       `json:"id"`
	Family           string                                       `json:"family"`
	Track            string                                       `json:"track"`
	FormFactor       string                                       `json:"form_factor"`
	Technology       c.KickoffComputeArchitectureChoiceTechnology `json:"technology"`
	Pattern          string                                       `json:"pattern"`
	ScalableUnitSize int                                          `json:"scalable_unit_size"`
	MaximumUnits     int                                          `json:"maximum_units"`
	VariantIDs       []uuid.UUID                                  `json:"variant_ids"`
	SplitAccess      *struct {
		TrayVariantID   uuid.UUID `json:"tray_variant_id"`
		ManagementPorts []string  `json:"management_ports"`
	} `json:"split_access"`
	ModelIDs []uuid.UUID `json:"model_ids"`
	Sources  []string    `json:"sources"`
	Gap      string      `json:"gap"`
}

var hardwareReferences = func() []hardwareReference {
	var rows []hardwareReference
	if err := json.Unmarshal(hardwareReferenceData, &rows); err != nil {
		panic(err)
	}
	return rows
}()

// Matrix-bound products retain their identity on revisions published before the CMDB platform field.
func IsNodeFabricReference(id string) bool {
	return slices.ContainsFunc(hardwareReferences, func(r hardwareReference) bool { return r.ID == id && r.NodeFabric != nil })
}

func RequiresNodeProgram(model cm.CmdbModelRevision) bool {
	return slices.ContainsFunc(hardwareReferences, func(r hardwareReference) bool {
		return r.NodeFabric != nil && slices.Contains(r.ModelIDs, model.ModelId) && slices.Contains(r.VariantIDs, model.VariantId)
	})
}

func MatrixPlatform(model uuid.UUID) string {
	for _, row := range hardwareReferences {
		if row.Platform != "" && slices.Contains(row.ModelIDs, model) {
			return row.Platform
		}
	}
	return ""
}

func PlatformModels() map[string][]uuid.UUID {
	out := map[string][]uuid.UUID{}
	for _, row := range hardwareReferences {
		if row.Platform == "" {
			continue
		}
		for _, id := range row.ModelIDs {
			if !slices.Contains(out[row.Platform], id) {
				out[row.Platform] = append(out[row.Platform], id)
			}
		}
	}
	return out
}

func matrixReference(ref *c.KickoffEngineeringReference) {
	for _, row := range hardwareReferences {
		if row.ID == ref.ReferenceId {
			ref.HardwareFamily, ref.ReferenceTrack = &row.Family, &row.Track
			for _, source := range row.Sources {
				if !slices.Contains(ref.SourceUrls, source) {
					ref.SourceUrls = append(ref.SourceUrls, source)
				}
			}
			return
		}
	}
}

// Document-only references are consumed by scoped previews and knowledge queries.
// They stay outside the executable catalog until a reviewed wiring rule exists.
func (r hardwareReference) documents() c.KickoffEngineeringReference {
	unit := "server"
	if r.FormFactor == "rack_scale_system" {
		unit = "rack"
	}
	return c.KickoffEngineeringReference{
		ReferenceId: r.ID, HardwareFamily: &r.Family, ReferenceTrack: &r.Track,
		FormFactor: r.FormFactor, Version: "2026-12", Platforms: slices.DeleteFunc([]string{r.Platform}, func(p string) bool { return p == "" }),
		PatternIds: []string{r.Pattern}, ScalableUnitKind: unit, ScalableUnitSize: r.ScalableUnitSize,
		SourceUrls: append([]string{}, r.Sources...),
	}
}

// HardwareReferenceNeedsWiring recognizes a known model in the reference matrix
// that currently needs an exact project circuit schedule to generate compute wiring.
func HardwareReferenceNeedsWiring(model uuid.UUID, formFactor string) bool {
	return slices.ContainsFunc(hardwareReferences, func(row hardwareReference) bool {
		return row.Gap != "" && row.FormFactor == formFactor && slices.Contains(row.ModelIDs, model)
	})
}

func MatchingHardwareReferences(model, variant uuid.UUID, formFactor string, count int, technology string) []c.KickoffComputeArchitectureChoice {
	var out []c.KickoffComputeArchitectureChoice
	for _, row := range hardwareReferences {
		if row.Gap == "" || !slices.Contains(row.ModelIDs, model) || row.FormFactor != formFactor ||
			len(row.VariantIDs) > 0 && !slices.Contains(row.VariantIDs, variant) ||
			row.MaximumUnits > 0 && count > row.MaximumUnits || row.Layout != nil && count > row.Layout.MaximumRacks {
			continue
		}
		if technology != "" && technology != "recommend" && technology != string(row.Technology) &&
			!(technology == "ethernet" && row.Technology == "roce") {
			continue
		}
		feasible := false
		findings := []c.KickoffPlanningIssue{{Scope: "network", Code: "HARDWARE_REFERENCE_EVIDENCE_REQUIRED",
			Severity: "warning", Subject: row.ID, Message: row.Gap, Count: 1}}
		out = append(out, c.KickoffComputeArchitectureChoice{
			ReferenceLayout: row.Layout, Reference: row.documents(), Technology: row.Technology, PatternId: row.Pattern, Feasible: &feasible, Findings: &findings,
		})
	}
	return out
}

func previewHardwareReferences(ids []string) []c.KickoffEngineeringReference {
	var out []c.KickoffEngineeringReference
	for _, row := range hardwareReferences {
		if row.FormFactor != "" && slices.Contains(ids, row.ID) {
			out = append(out, row.documents())
		}
	}
	return out
}
