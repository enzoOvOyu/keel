package roomdrawing

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"

	c "keel/services/api/internal/kickoffclient"
)

var (
	drawingTitle    = regexp.MustCompile(`(?i)\b(?:layout|floor|electrical|mechanical|power distribution)\s+(?:plan|diagram)\b|\b(?:single[- ]line diagram|drawing title)\b|图名|平面图|单线图`)
	drawingRef      = regexp.MustCompile(`(?i)\b(?:refer to|see|continue(?:d)? on)\s+(?:drawing|sheet)\b|参见.*(?:图|页)|详见.*图`)
	drawingNumber   = regexp.MustCompile(`(?i)^[a-z0-9]{2,16}(?:-[a-z0-9]{1,14}){1,5}[0-9]$`)
	revisionText    = regexp.MustCompile(`(?i)^(?:(?:rev(?:ision)?[.:]?\s+)|(?:版本|修订)\s*)[a-z0-9]{1,4}$`)
	revisionMark    = regexp.MustCompile(`^[A-Z0-9]{1,3}$`)
	sheetText       = regexp.MustCompile(`(?i)\bSHEET\s+[0-9]+\s+(?:OF|/)\s*[0-9]+\b`)
	legendHeading   = regexp.MustCompile(`(?i)^(?:[a-z ]{0,24}\s)?(?:legend|symbols?(?:\s+and\s+abbreviations)?|abbreviations)\s*[:：]?$|^图例[：:]?$`)
	legendEntry     = regexp.MustCompile(`^([A-Z][A-Z0-9/_-]{1,17})\s*(?:[:=：]|\s[-–—]\s)\s*\S`)
	scheduleTitle   = regexp.MustCompile(`(?i)\b(?:equipment|rack|load|power|panel|circuit|distribution)\s+schedule\b|(?:设备|配电|机柜|回路|负荷).{0,6}表`)
	idColumn        = regexp.MustCompile(`(?i)^(?:(?:equipment|rack|cabinet|panel|circuit|device)\s+(?:id|no\.?|tag|mark)|(?:id|tag|designation)|柜号|机柜编号|机架编号|设备编号|回路编号)\s*[:：]?$`)
	capacityColumn  = regexp.MustCompile(`(?i)\b(?:capacity|(?:available|usable|allocated|rated)\s+power|design\s+load|(?:electrical|thermal|heat)\s+load|power\s+(?:limit|budget)|rating)\b|容量|功率|负载|负荷`)
	capacityUnit    = regexp.MustCompile(`(?i)\(\s*(kW|MW|W|kVA|MVA|VA)\s*\)|(?:^|\s)(kW|MW|W|kVA|MVA|VA)$`)
	scalarText      = regexp.MustCompile(`^[0-9]+(?:[.,][0-9]+)?$`)
	explicitDevice  = regexp.MustCompile(`(?i)\b[A-Z][A-Z0-9]{1,14}(?:-[A-Z0-9]{1,14}){1,6}\b`)
	informativeNote = regexp.MustCompile(`(?i)\b(?:suppl(?:y|ied)|install(?:ed|ation)?|not to scale|n\.t\.s|power feed|dual feed|voltage|single.phase|three.phase|heat load|design load)\b|供电|配电|电压|回路|不按比例`)
)

type referenceSet struct {
	annotations []c.KickoffDrawingAnnotation
	links       []c.KickoffDrawingAssociation
	byKey       map[string]int
}

func (r *referenceSet) add(e Evidence, kind c.KickoffDrawingAnnotationKind) {
	if _, ok := r.byKey[e.ID]; ok {
		return
	}
	r.byKey[e.ID] = len(r.annotations)
	r.annotations = append(r.annotations, c.KickoffDrawingAnnotation{Key: e.ID, Kind: kind, Text: e.Text, Box: e.Box})
}

func (r *referenceSet) link(from, to string, kind c.KickoffDrawingAssociationKind, path []point) {
	if from == to {
		return
	}
	for _, old := range r.links {
		if old.FromKey == from && old.ToKey == to && old.Kind == kind {
			return
		}
	}
	l := c.KickoffDrawingAssociation{FromKey: from, ToKey: to, Kind: kind}
	if len(path) > 0 {
		l.Path = &path
	}
	r.links = append(r.links, l)
}

func collectReferences(g geometry, page *Page) {
	r := referenceSet{byKey: map[string]int{}}
	racks := rackReferences(page.Result.Rooms)
	tags := map[string][]Evidence{}
	var legends, schedules []Evidence
	title := sheetTitle(page.Evidence)
	if title != nil {
		r.add(*title, "title")
		r.sheetMetadata(*title, page.Evidence)
	}
	for _, e := range page.Evidence {
		switch {
		case drawingRef.MatchString(e.Text):
			r.add(e, "drawing_reference")
		case roomPattern.MatchString(e.Text):
			r.add(e, "room_label")
		case legendHeading.MatchString(e.Text):
			r.add(e, "legend")
			legends = append(legends, e)
		case scheduleTitle.MatchString(e.Text):
			r.add(e, "schedule")
			schedules = append(schedules, e)
		}
		if tag := engineeringTag(e.Text, racks); tag != "" {
			r.add(e, "equipment_tag")
			tags[tag] = append(tags[tag], e)
			if positioned := racks[tag]; len(positioned) == 1 && strings.EqualFold(strings.TrimSpace(e.Text), tag) && near(positioned[0].Box, e.Box, 1) {
				r.link(e.ID, positioned[0].ID, "equipment_tag", nil)
			}
		}
		if informativeNote.MatchString(e.Text) && len(e.Text) <= 240 {
			r.add(e, "note")
		}
	}
	for i := range page.Result.Rooms {
		room := &page.Result.Rooms[i]
		if room.NameEvidence == nil {
			continue
		}
		for _, e := range r.annotations {
			if e.Kind == "room_label" && e.Box == *room.NameEvidence {
				r.link(e.Key, room.Key, "room_scope", nil)
				break
			}
		}
	}
	r.linkLegends(g, legends, page.Evidence)
	if DrawingDiscipline(page.Result) != "hvac" {
		scheduled := r.scheduleReadings(g, schedules, page.Evidence, racks, tags)
		candidates := append(slices.Clone(page.Evidence), scheduled...)
		power := drawingPower(page.Result.Page, candidates, &r)
		page.Result.Power = &power
		r.linkCapacityLeaders(g, power, racks)
		for i := range power {
			assignPowerScope(&power[i], page.Result.Rooms, r.links)
		}
	}
	r.linkNoteLeaders(g)
	page.Result.Annotations, page.Result.Associations = &r.annotations, &r.links
}

func sheetTitle(all []Evidence) *Evidence {
	var caption *Evidence
	for i, e := range all {
		if drawingTitle.MatchString(e.Text) {
			if strings.Contains(strings.ToLower(e.Text), "drawing title") {
				caption = &all[i]
			} else {
				return &all[i]
			}
		}
	}
	return caption
}

func (r *referenceSet) sheetMetadata(title Evidence, all []Evidence) {
	for _, e := range all {
		if e.ID == title.ID || !near(title.Box, e.Box, max(title.Box.Width, 34)) {
			continue
		}
		if drawingNumber.MatchString(e.Text) && !strings.Contains(strings.ToUpper(e.Text), "LMCP") {
			if e.Box.Y > title.Box.Y && e.Box.X >= title.Box.X && e.Box.X < title.Box.X+title.Box.Width {
				r.add(e, "drawing_number")
				r.link(title.ID, e.ID, "title_block", nil)
				for _, mark := range all {
					if mark.Box.X > e.Box.X+e.Box.Width && math.Abs(center(mark.Box).Y-center(e.Box).Y) < e.Box.Height &&
						near(title.Box, mark.Box, max(title.Box.Width, 34)) && revisionMark.MatchString(mark.Text) {
						r.add(mark, "revision")
						r.link(e.ID, mark.ID, "title_block", nil)
					}
				}
			}
		} else if revisionText.MatchString(e.Text) || sheetText.MatchString(e.Text) && math.Abs(e.Box.Y-title.Box.Y) < 3*max(title.Box.Height, e.Box.Height) {
			kind := c.KickoffDrawingAnnotationKind("title")
			if revisionText.MatchString(e.Text) {
				kind = "revision"
			}
			r.add(e, kind)
			r.link(title.ID, e.ID, "title_block", nil)
		}
	}
}

func rackReferences(rooms []c.KickoffDrawingRoom) map[string][]Evidence {
	racks := map[string][]Evidence{}
	for _, room := range rooms {
		for _, row := range room.Rows {
			for _, rack := range row.Racks {
				if rack.Label != nil && !nonRackOutline(rack) {
					tag := strings.ToUpper(*rack.Label)
					racks[tag] = append(racks[tag], Evidence{ID: room.Key + "/" + rack.Key, Text: tag, Box: rack.Box})
				}
			}
		}
	}
	return racks
}

func engineeringTag(raw string, racks map[string][]Evidence) string {
	if drawingRef.MatchString(raw) {
		return ""
	}
	text := strings.ToUpper(strings.TrimSpace(raw))
	if _, ok := racks[text]; ok {
		return text
	}
	// Preserve every digit and dash. A sheet reference cannot double as a device ID.
	for _, candidate := range explicitDevice.FindAllString(text, -1) {
		if strings.ContainsAny(candidate, "0123456789") && (coolingMark.MatchString(candidate) || electricalMark.MatchString(candidate) ||
			strings.HasPrefix(candidate, "LMCP-") || !drawingNumber.MatchString(candidate) || candidate == text) {
			if !strings.ContainsAny(strings.Split(candidate, "-")[0], "0123456789") || len(strings.Split(candidate, "-")) > 3 {
				return candidate
			}
		}
	}
	return ""
}

func (r *referenceSet) linkLegends(g geometry, headings, all []Evidence) {
	for _, heading := range headings {
		for _, entry := range all {
			if entry.Box.Y <= heading.Box.Y || !near(heading.Box, entry.Box, 100) {
				continue
			}
			m := legendEntry.FindStringSubmatch(entry.Text)
			if len(m) == 0 {
				continue
			}
			r.add(entry, "legend_entry")
			r.link(heading.ID, entry.ID, "legend_symbol", nil)
			for _, symbol := range g.symbols {
				if symbol.box.X+symbol.box.Width > entry.Box.X || entry.Box.X-symbol.box.X > 30 ||
					math.Abs(center(symbol.box).Y-center(entry.Box).Y) > max(symbol.box.Height, entry.Box.Height)*.5 {
					continue
				}
				for i, instance := range g.symbols {
					if instance.signature != symbol.signature || near(heading.Box, instance.box, 100) {
						continue
					}
					key := fmt.Sprintf("%s-symbol-%d", heading.ID, i+1)
					r.add(Evidence{ID: key, Box: instance.box, Text: m[1]}, "symbol")
					r.link(entry.ID, key, "legend_symbol", nil)
				}
			}
			for _, other := range all {
				if strings.EqualFold(strings.TrimSpace(other.Text), m[1]) && !near(heading.Box, other.Box, 100) {
					r.add(other, "symbol")
					r.link(entry.ID, other.ID, "legend_symbol", nil)
				}
			}
		}
	}
}

func (r *referenceSet) scheduleReadings(g geometry, headings, all []Evidence, racks map[string][]Evidence, tags map[string][]Evidence) []Evidence {
	var derived []Evidence
	for _, heading := range headings {
		var ids, values []Evidence
		for _, e := range all {
			if e.Box.Y < heading.Box.Y || !near(heading.Box, e.Box, 165) {
				continue
			}
			if idColumn.MatchString(e.Text) {
				ids = append(ids, e)
			}
			if capacityColumn.MatchString(e.Text) {
				values = append(values, e)
			}
		}
		for _, id := range ids {
			for _, col := range values {
				if !sameTableRow(g.axes, id.Box, col.Box) || math.Abs(center(id.Box).X-center(col.Box).X) < 12 {
					continue
				}
				for _, cell := range all {
					if !inColumn(col, cell) {
						continue
					}
					raw := cell.Text
					if unit := capacityUnit.FindStringSubmatch(col.Text); len(unit) > 0 && scalarText.MatchString(raw) {
						raw += " " + unit[1] + unit[2]
					}
					if !powerValue.MatchString(raw) {
						continue
					}
					for _, label := range all {
						tag := strings.ToUpper(strings.TrimSpace(label.Text))
						if !inColumn(id, label) || !sameTableRow(g.axes, label.Box, cell.Box) ||
							(!(labelPattern.MatchString(tag) && strings.ContainsAny(tag, "ABCDEFGHIJKLMNOPQRSTUVWXYZ")) && engineeringTag(tag, racks) == "") {
							continue
						}
						reading := Evidence{ID: cell.ID + "-" + label.ID, Text: id.Text + " " + label.Text + " " + col.Text + " " + raw, Box: cell.Box}
						r.add(col, "schedule")
						r.add(label, "equipment_tag")
						r.add(reading, "schedule_item")
						r.link(heading.ID, col.ID, "schedule_row", nil)
						r.link(col.ID, reading.ID, "schedule_row", nil)
						r.link(reading.ID, label.ID, "schedule_row", nil)
						if positioned := racks[tag]; len(positioned) == 1 {
							r.link(label.ID, positioned[0].ID, "equipment_tag", nil)
						}
						for _, other := range tags[tag] {
							if !near(heading.Box, other.Box, 155) {
								r.link(label.ID, other.ID, "equipment_tag", nil)
							}
						}
						derived = append(derived, reading)
					}
				}
			}
		}
	}
	return derived
}

func inColumn(header, cell Evidence) bool {
	x := center(cell.Box).X
	return cell.Box.Y > header.Box.Y+header.Box.Height && cell.Box.Y < header.Box.Y+190 &&
		x >= header.Box.X-7 && x <= header.Box.X+header.Box.Width+7
}

func sameTableRow(axes []segment, a, b box) bool {
	x, y := center(a), center(b)
	if math.Abs(x.Y-y.Y) > max(a.Height, b.Height)*.65 {
		return false
	}
	var top, bottom bool
	for _, axis := range axes {
		if math.Abs(axis.a.Y-axis.b.Y) >= .15 ||
			min(axis.a.X, axis.b.X) > min(x.X, y.X) || max(axis.a.X, axis.b.X) < max(x.X, y.X) {
			continue
		}
		line := axis.a.Y
		top = top || line <= min(x.Y, y.Y) && min(x.Y, y.Y)-line < 18
		bottom = bottom || line >= max(x.Y, y.Y) && line-max(x.Y, y.Y) < 18
	}
	return top && bottom
}

func (r *referenceSet) linkCapacityLeaders(g geometry, readings []c.KickoffDrawingPower, racks map[string][]Evidence) {
	targets := []Evidence{}
	for _, a := range r.annotations {
		if a.Kind == "equipment_tag" || a.Kind == "symbol" || a.Kind == "room_label" {
			targets = append(targets, Evidence{ID: a.Key, Text: a.Text, Box: a.Box})
		}
	}
	for _, matches := range racks {
		targets = append(targets, matches...)
	}
	slices.SortFunc(targets, func(a, b Evidence) int { return strings.Compare(a.ID, b.ID) })
	for _, reading := range readings {
		for _, path := range g.leaders {
			if match := leaderTarget(reading.Box, path, targets); match != "" {
				r.link(reading.Key, match, "leader", path)
			}
		}
	}
}

func leaderTarget(origin box, path []point, targets []Evidence) string {
	start, end := path[0], path[len(path)-1]
	if !touching(start, origin) {
		start, end = end, start
	}
	if !touching(start, origin) || touching(end, origin) {
		return ""
	}
	var match string
	for _, target := range targets {
		if touching(end, target.Box) && !near(origin, target.Box, 0) {
			if match != "" {
				return ""
			}
			match = target.ID
		}
	}
	return match
}

func (r *referenceSet) linkNoteLeaders(g geometry) {
	for _, note := range slices.Clone(r.annotations) {
		if note.Kind != "note" && note.Kind != "equipment_tag" {
			continue
		}
		origin := note.Box
		for _, path := range g.leaders {
			start, end := path[0], path[len(path)-1]
			if !touching(start, origin) {
				start, end = end, start
			}
			if !touching(start, origin) || touching(end, origin) {
				continue
			}
			var outline box
			for _, b := range g.boxes {
				if min(b.Width, b.Height) < 5 || max(b.Width, b.Height) > 54 ||
					!touching(end, b) || near(b, origin, 0) {
					continue
				}
				if outline.Width > 0 && !near(outline, b, 1) && !near(b, outline, 1) {
					outline = box{}
					break
				}
				if outline.Width == 0 || b.Width*b.Height < outline.Width*outline.Height {
					outline = b
				}
			}
			if outline.Width == 0 {
				continue
			}
			key := fmt.Sprintf("%s-symbol-%d", note.Key, len(r.links)+1)
			r.add(Evidence{ID: key, Box: outline, Text: note.Text}, "symbol")
			r.link(note.Key, key, "leader", path)
		}
	}
}

func center(b box) point { return point{X: b.X + b.Width/2, Y: b.Y + b.Height/2} }

func touching(p point, b box) bool {
	tolerance := max(1.2, min(4, b.Height*.5))
	return p.X >= b.X-tolerance && p.X <= b.X+b.Width+tolerance &&
		p.Y >= b.Y-tolerance && p.Y <= b.Y+b.Height+tolerance
}

func nonRackOutline(r c.KickoffDrawingRack) bool {
	return r.Kind != nil && (*r.Kind == "reserved_space" || *r.Kind == "mechanical_equipment")
}
