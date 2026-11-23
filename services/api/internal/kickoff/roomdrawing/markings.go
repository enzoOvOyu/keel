package roomdrawing

import (
	"strings"

	c "keel/services/api/internal/kickoffclient"
)

type cabinetText struct {
	label   string
	kind    c.KickoffDrawingRackKind
	marking string
}

func recognizeCabinets(rooms [][]cabinetRow, words []word, contacts map[box]string) map[box]cabinetText {
	results := map[box]cabinetText{}
	for _, group := range rooms {
		for _, row := range group {
			for _, b := range row.racks {
				if mark := contacts[b]; mark != "" {
					results[b] = cabinetText{label: mark, kind: "cabinet"}
				}
				for _, w := range words {
					if w.confidence < 60 || !near(b, w.box, 0) || w.box.Width > b.Width*1.1 || w.box.Height > b.Height*1.1 {
						continue
					}
					// A fitting equipment label has priority over isolated OCR digits.
					if coolingMark.MatchString(w.text) {
						results[b] = cabinetText{kind: "mechanical_equipment", marking: w.text}
						break
					}
					if reservedMark.MatchString(w.text) {
						results[b] = cabinetText{kind: "reserved_space", marking: w.text}
						break
					}
					label := strings.ToUpper(w.text)
					if results[b].kind == "" && w.confidence >= 75 && labelPattern.MatchString(label) && strings.ContainsAny(label, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") {
						results[b] = cabinetText{label: label, kind: "cabinet"}
					}
				}
			}
		}
	}
	return results
}
