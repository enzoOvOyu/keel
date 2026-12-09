package main

import (
	"encoding/json"
	"fmt"
	"os"

	cm "keel/services/api/internal/cmdbclient"
	"keel/services/api/internal/kickoff/skill"
	c "keel/services/api/internal/kickoffclient"
)

// Tabular reference schedules may be transcribed locally. A schedule applies
// only to the checked original. Model capabilities are resolved independently.
func readSwitchTable(file, checksum string) ([]skill.DocumentSwitch, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	var table struct {
		Checksum string                       `json:"source_sha256"`
		Design   skill.DocumentSwitch         `json:"design"`
		Lanes    []c.KickoffReferenceTrayLane `json:"tray_lanes"`
		Switches []json.RawMessage            `json:"switches"`
	}
	if err := json.Unmarshal(data, &table); err != nil {
		return nil, err
	}
	if table.Checksum != checksum || len(table.Switches) == 0 {
		return nil, fmt.Errorf("switch schedule has no matching reference for %s", checksum)
	}
	var out []skill.DocumentSwitch
	for _, row := range table.Switches {
		sw := table.Design
		sw.TrayLanes = table.Lanes
		if err := json.Unmarshal(row, &sw); err != nil {
			return nil, err
		}
		if sw.Name == "" || sw.PartNumber == "" || len(sw.Pages) == 0 {
			return nil, fmt.Errorf("missing switch identity or source pages in %s", file)
		}
		if len(sw.TrayLanes) > 0 {
			coords := map[[2]int]bool{}
			ports := map[[2]int]bool{}
			for _, l := range sw.TrayLanes {
				c, p := [2]int{l.Plane, l.Rail}, [2]int{l.Cage, l.Lane}
				if coords[c] || ports[p] || l.Plane < 1 || l.Plane > sw.Planes || l.Rail < 1 || l.Rail > sw.Rails || l.Cage < 1 || l.Lane < 1 || l.Cx9 < 1 || l.Gpu < 1 || l.Mpo < 1 {
					return nil, fmt.Errorf("invalid tray coordinate in %s: %+v", sw.Name, l)
				}
				coords[c], ports[p] = true, true
			}
			if len(coords) != sw.Planes*sw.Rails {
				return nil, fmt.Errorf("incomplete plane/rail table for %s", sw.Name)
			}
		}
		out = append(out, sw)
	}
	return out, nil
}

func bindSwitchCapacity(sw *skill.DocumentSwitch, model cm.CmdbModelRevision) error {
	spec := model.Specification.Infrastructure
	if spec == nil || spec.SwitchCapacityBps == nil || model.Specification.Extensions == nil {
		return fmt.Errorf("missing published capacity for %s", sw.Name)
	}
	opn, _ := (*model.Specification.Extensions)["manufacturer_part_number"].(string)
	if opn == "" || sw.PartNumber != "" && opn != sw.PartNumber {
		return fmt.Errorf("orderable part number mismatch for %s", sw.Name)
	}
	sw.PartNumber = opn
	if sw.PlanesPerChassis <= 0 || sw.LaneGbps <= 0 {
		return fmt.Errorf("missing per-plane basis for %s", sw.Name)
	}
	divisor := int64(sw.PlanesPerChassis) * int64(sw.LaneGbps) * 1_000_000_000
	capacity := int64(*spec.SwitchCapacityBps)
	if capacity <= 0 || capacity%divisor != 0 {
		return fmt.Errorf("incompatible published capacity and lane rate for %s", sw.Name)
	}
	radix := int(capacity / divisor)
	if sw.Radix != 0 && sw.Radix != radix {
		return fmt.Errorf("document and catalog disagree on the lane count of %s", sw.Name)
	}
	sw.Radix = radix
	return nil
}
