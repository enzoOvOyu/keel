package skill

import (
	_ "embed"
	"encoding/json"
	"slices"

	"github.com/google/uuid"
	c "keel/services/api/internal/kickoffclient"
)

//go:embed hardware_reference_matrix.json
var hardwareReferenceData []byte

type hardwareReference struct {
	ID               string                                       `json:"id"`
	Family           string                                       `json:"family"`
	Track            string                                       `json:"track"`
	FormFactor       string                                       `json:"form_factor"`
	Technology       c.KickoffComputeArchitectureChoiceTechnology `json:"technology"`
	Pattern          string                                       `json:"pattern"`
	ScalableUnitSize int                                          `json:"scalable_unit_size"`
	MaximumUnits     int                                          `json:"maximum_units"`
	ModelIDs         []uuid.UUID                                  `json:"model_ids"`
	Sources          []string                                     `json:"sources"`
	Gap              string                                       `json:"gap"`
}

var hardwareReferences = func() []hardwareReference {
	var rows []hardwareReference
	if err := json.Unmarshal(hardwareReferenceData, &rows); err != nil {
		panic(err)
	}
	return rows
}()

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
		FormFactor: r.FormFactor, Version: "2026-12", Platforms: []string{},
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

func MatchingHardwareReferences(model uuid.UUID, formFactor string, count int, technology string) []c.KickoffComputeArchitectureChoice {
	var out []c.KickoffComputeArchitectureChoice
	for _, row := range hardwareReferences {
		if row.Gap == "" || !slices.Contains(row.ModelIDs, model) || row.FormFactor != formFactor ||
			row.MaximumUnits > 0 && count > row.MaximumUnits {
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
			Reference: row.documents(), Technology: row.Technology, PatternId: row.Pattern, Feasible: &feasible, Findings: &findings,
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
