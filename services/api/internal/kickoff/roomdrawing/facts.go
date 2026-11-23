package roomdrawing

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	c "keel/services/api/internal/kickoffclient"
)

var (
	powerValue     = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])([0-9]+(?:[.,][0-9]+)?)\s*(MVA|KVA|MW|KW|VA|W)\b`)
	coolingMark    = regexp.MustCompile(`(?i)\b(?:CRAC|CRAH|CDU|CUD|HVAC|DX[ -]?PAU|AHU|FCU|VRV[ -]?IU|CHILLER|COOLING)(?:\b|[0-9])|制冷|空调|冷量`)
	electricalMark = regexp.MustCompile(`(?i)\b(?:UPS|PDU|RPP|BUSWAY|BUSBAR|SWITCHBOARD|FEEDER|ELECTRIC(?:AL)?|POWER\s+SUPPLY)\b|配电|供电|母线`)
	perRackMark    = regexp.MustCompile(`(?i)(?:/\s*(?:rack|cabinet)s?\b|\b(?:per|each)\s+(?:(?:IT|data)\s+)?(?:rack|cabinet)s?\b|\b(?:rack|cabinet)\s+(?:id|no\.?|tag|mark|limit|load|power|capacity|\d)\b|柜号|每柜|每个机柜|单柜|机柜(?:负载|功率|容量)|机架(?:负载|功率|容量))`)
	eachRackMark   = regexp.MustCompile(`(?i)(?:/\s*(?:rack|cabinet)s?\b|\b(?:per|each)\s+(?:(?:IT|data)\s+)?(?:rack|cabinet)s?\b|每柜|每个机柜|每机架|单柜)`)
	availableMark  = regexp.MustCompile(`(?i)\b(?:available|usable|allowable|allocated|(?:power\s+)?limit|(?:electrical|supply)\s+capacity|power\s+budget)\b|可用|供电上限|供电容量|功率上限|可分配|分配(?:容量|功率)`)
	designMark     = regexp.MustCompile(`(?i)\b(?:design|heat(?:\s+dissipation)?|thermal|demand|planned)\b|设计|规划|发热|散热|负荷`)
	reservedMark   = regexp.MustCompile(`(?i)^(?:space|spare|future|reserved|blank(?: off)?|vacant)(?:\b|$)|预留|备用`)
)

// PlanBox preserves the drawing offsets. Turning a vertical rack row into a
// horizontal one uses a rotation, so local X/Y retain the layout's handedness.
func PlanBox(room c.KickoffDrawingRoom, b box) box {
	if room.RowAxis == "y" {
		return box{X: max(0, b.Y-room.Box.Y), Y: max(0, room.Box.X+room.Box.Width-b.X-b.Width), Width: b.Height, Height: b.Width}
	}
	return box{X: max(0, b.X-room.Box.X), Y: max(0, b.Y-room.Box.Y), Width: b.Width, Height: b.Height}
}

func populateRoomGeometry(room *c.KickoffDrawingRoom) {
	type rowExtent struct {
		key string
		box box
	}
	rows := []rowExtent{}
	for i := range room.Rows {
		row := &room.Rows[i]
		var extent box
		for j := range row.Racks {
			r := &row.Racks[j]
			b := PlanBox(*room, r.Box)
			r.PlanBox = &b
			if r.Kind != nil && (*r.Kind == "mechanical_equipment" || *r.Kind == "reserved_space") {
				continue
			}
			if extent.Width == 0 {
				extent = b
			} else {
				extent = union(extent, b)
			}
		}
		if extent.Width > 0 {
			rows = append(rows, rowExtent{row.Key, extent})
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].box.Y < rows[j].box.Y })
	gaps := []c.KickoffDrawingClearance{}
	for i := 1; i < len(rows); i++ {
		a, b := rows[i-1], rows[i]
		start, end := max(a.box.X, b.box.X), min(a.box.X+a.box.Width, b.box.X+b.box.Width)
		depth := b.box.Y - a.box.Y - a.box.Height
		if end > start && depth > .1 {
			gaps = append(gaps, c.KickoffDrawingClearance{RowA: a.key, RowB: b.key, Box: box{X: start, Y: a.box.Y + a.box.Height, Width: end - start, Height: depth}})
		}
	}
	room.RowClearances = &gaps
}

func drawingPower(page int, annotations []Evidence, refs *referenceSet) []c.KickoffDrawingPower {
	facts := []c.KickoffDrawingPower{}
	for _, e := range annotations {
		match := powerValue.FindStringSubmatch(e.Text)
		if len(match) == 0 {
			continue
		}
		number := strings.ReplaceAll(match[1], ",", ".")
		if _, tail, ok := strings.Cut(match[1], ","); ok && len(tail) == 3 {
			number = strings.ReplaceAll(match[1], ",", "")
		}
		v, err := strconv.ParseFloat(number, 64)
		if err != nil || v <= 0 {
			continue
		}
		unit := map[string]c.KickoffDrawingPowerUnit{"W": "W", "KW": "kW", "MW": "MW", "VA": "VA", "KVA": "kVA", "MVA": "MVA"}[strings.ToUpper(match[2])]
		source := strings.Join(strings.Fields(e.Text), " ")
		kind := classifyPower(source)
		b := e.Box
		keys := []string{e.ID}
		var caption *Evidence
		if kind == "unspecified_capacity" {
			if owner := powerCaption(e, annotations); owner != nil {
				text := owner.Text + " " + source
				// A stacked label can name equipment. Scope comes from a precise
				// identifier, a bounded table row or the endpoint of a leader.
				if k := classifyPower(text); k == "cooling_capacity" || k == "electrical_supply" {
					source, kind = text, k
					caption = owner
					keys = append(keys, owner.ID)
				}
			}
		}
		refs.add(e, "capacity")
		if caption != nil {
			refs.add(*caption, "equipment_tag")
			refs.link(e.ID, caption.ID, "label_block", nil)
		}
		fact := c.KickoffDrawingPower{Value: v, Unit: unit, Kind: kind, SourceText: source, Box: b, EvidenceKeys: &keys}
		// Overlapping OCR passes of the same printed annotation are one fact.
		duplicate := false
		for i := range facts {
			prior := &facts[i]
			if prior.Unit != fact.Unit || prior.Value != fact.Value || !near(prior.Box, e.Box, 4) {
				continue
			}
			if (prior.Kind == "unspecified_capacity" && fact.Kind != prior.Kind) ||
				((fact.Kind == "rack_power_limit" || fact.Kind == "rack_design_load") && prior.Kind != fact.Kind && prior.Kind != "cooling_capacity") {
				fact.Key = prior.Key
				*prior = fact
			}
			duplicate = true
			break
		}
		if !duplicate {
			fact.Key = fmt.Sprintf("p%d-power-%d", page, len(facts)+1)
			facts = append(facts, fact)
		}
	}
	return facts
}

func classifyPower(text string) c.KickoffDrawingPowerKind {
	if coolingMark.MatchString(text) {
		return "cooling_capacity"
	}
	if perRackMark.MatchString(text) {
		if availableMark.MatchString(text) {
			return "rack_power_limit"
		}
		if designMark.MatchString(text) || !electricalMark.MatchString(text) {
			return "rack_design_load"
		}
	}
	if electricalMark.MatchString(text) {
		return "electrical_supply"
	}
	return "unspecified_capacity"
}

func powerCaption(value Evidence, all []Evidence) *Evidence {
	x, y := value.Box.X+value.Box.Width/2, value.Box.Y+value.Box.Height/2
	var best *Evidence
	distance := math.Inf(1)
	for i := range all {
		label := &all[i]
		if label.ID == value.ID || len(label.Text) > 100 || (!coolingMark.MatchString(label.Text) && !electricalMark.MatchString(label.Text) && !perRackMark.MatchString(label.Text)) {
			continue
		}
		lx, ly := label.Box.X+label.Box.Width/2, label.Box.Y+label.Box.Height/2
		w, h := max(value.Box.Width, label.Box.Width), max(value.Box.Height, label.Box.Height)
		stacked := math.Abs(x-lx) <= .36*w+2 && math.Abs(y-ly) <= 2.7*h+2
		sameLine := math.Abs(y-ly) <= h*.45 && x-lx > 0 && value.Box.X-(label.Box.X+label.Box.Width) <= h*1.8
		if d := math.Hypot(x-lx, y-ly); (stacked || sameLine) && d < distance {
			best, distance = label, d
		}
	}
	return best
}

func assignPowerScope(f *c.KickoffDrawingPower, rooms []c.KickoffDrawingRoom, links []c.KickoffDrawingAssociation) {
	scope := c.KickoffDrawingPowerScope("unscoped")
	f.Scope = &scope
	f.RoomKey, f.RackKey = nil, nil
	rackPower := f.Kind == "rack_power_limit" || f.Kind == "rack_design_load"
	objectText := powerValue.ReplaceAllString(f.SourceText, " ")
	targets := map[string]bool{}
	if rackPower && f.EvidenceKeys != nil {
		for _, key := range *f.EvidenceKeys {
			for _, link := range links {
				if link.FromKey != key || link.Kind != "schedule_row" {
					continue
				}
				for _, match := range links {
					if match.FromKey == link.ToKey && match.Kind == "equipment_tag" {
						targets[match.ToKey] = true
					}
				}
			}
		}
		for _, link := range links {
			if link.FromKey == f.Key && link.Kind == "leader" {
				targets[link.ToKey] = true
			}
		}
	}
	var possible []struct{ room, rack string }
	for _, r := range rooms {
		inRoom := near(r.Box, f.Box, 0) || r.NameEvidence != nil && strings.Contains(strings.ToUpper(f.SourceText), strings.ToUpper(r.Name))
		if inRoom {
			key := r.Key
			f.RoomKey = &key
			if !rackPower {
				scope = "room_equipment"
				return
			}
			if eachRackMark.MatchString(f.SourceText) {
				scope = "each_rack_in_room"
			}
		}
		if rackPower {
			for _, row := range r.Rows {
				for _, rack := range row.Racks {
					if nonRackOutline(rack) {
						continue
					}
					inlineTag := rack.Label != nil && strings.ContainsAny(*rack.Label, "ABCDEFGHIJKLMNOPQRSTUVWXYZ") &&
						exactMark(objectText, *rack.Label)
					if targets[r.Key+"/"+rack.Key] || inRoom && inlineTag {
						possible = append(possible, struct{ room, rack string }{r.Key, rack.Key})
					}
				}
			}
		}
	}
	if len(possible) == 1 {
		f.RoomKey, f.RackKey, scope = &possible[0].room, &possible[0].rack, "specific_rack"
	}
}

func exactMark(text, mark string) bool {
	parts := strings.FieldsFunc(strings.ToUpper(text), func(r rune) bool {
		return !(r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_.", r))
	})
	return slices.Contains(parts, strings.ToUpper(mark))
}

type powerContext struct {
	Reading c.KickoffDrawingPower        `json:"reading"`
	Linked  []c.KickoffDrawingAnnotation `json:"linked_annotations"`
}

func (p *Page) AmbiguousPower() []powerContext {
	var out []powerContext
	if p.Result.Power == nil || p.Result.Associations == nil || p.Result.Annotations == nil {
		return out
	}
	for _, reading := range *p.Result.Power {
		if reading.Kind != "unspecified_capacity" {
			continue
		}
		ctx := powerContext{Reading: reading}
		ctx.Linked = p.powerEvidence(reading)
		if len(ctx.Linked) > 0 {
			out = append(out, ctx)
		}
		if len(out) == 16 {
			break
		}
	}
	return out
}

func (p *Page) powerEvidence(reading c.KickoffDrawingPower) []c.KickoffDrawingAnnotation {
	keys := map[string]bool{reading.Key: true}
	if reading.EvidenceKeys != nil {
		for _, k := range *reading.EvidenceKeys {
			keys[k] = true
		}
	}
	links := *p.Result.Associations
	related := map[string]bool{}
	for _, link := range links {
		if keys[link.FromKey] && link.Kind != "title_block" {
			related[link.ToKey] = true
		}
	}
	for _, link := range links {
		if related[link.ToKey] && link.Kind == "legend_symbol" {
			related[link.FromKey] = true
		}
	}
	var out []c.KickoffDrawingAnnotation
	for _, e := range *p.Result.Annotations {
		if related[e.Key] && !keys[e.Key] {
			out = append(out, e)
		}
	}
	return out
}

func (p *Page) LinkPowerAnnotation(key, evidenceID string) {
	if p.Result.Power == nil || p.Result.Associations == nil || p.Result.Annotations == nil {
		return
	}
	for i := range *p.Result.Power {
		f := &(*p.Result.Power)[i]
		if f.Key != key || f.Kind != "unspecified_capacity" {
			continue
		}
		for _, source := range p.powerEvidence(*f) {
			if source.Key != evidenceID {
				continue
			}
			raw := source.Text + " " + f.SourceText
			kind := classifyPower(raw)
			if kind == "cooling_capacity" || kind == "electrical_supply" {
				f.Kind, f.SourceText = kind, raw
				if f.EvidenceKeys != nil {
					*f.EvidenceKeys = append(*f.EvidenceKeys, source.Key)
				}
				assignPowerScope(f, p.Result.Rooms, *p.Result.Associations)
			}
			return
		}
	}
}
