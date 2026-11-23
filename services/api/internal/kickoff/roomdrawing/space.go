package roomdrawing

import (
	"context"
	"image"
	"math"
	"regexp"
	"sort"
	"strings"

	c "keel/services/api/internal/kickoffclient"
)

var (
	hotAisleText  = regexp.MustCompile(`(?i)\bhot[\s-]+aisle\b|热通道`)
	coldAisleText = regexp.MustCompile(`(?i)\bcold[\s-]+aisle\b|冷通道`)
	partitionText = regexp.MustCompile(`(?i)\b(?:partition|divider|fire\s*wall)\b|隔断|隔墙|防火墙`)
	hvacTitle     = regexp.MustCompile(`(?i)\b(?:m\.?v\.?a\.?c|h\.?v\.?a\.?c|ventilation|air[\s-]+conditioning)\b|暖通|通风空调|空调平面`)
	powerTitle    = regexp.MustCompile(`(?i)\b(?:electrical|power\s+distribution|single[- ]line\s+diagram)\b|配电|电气平面`)
)

func textDiscipline(title string) c.KickoffDrawingPageDiscipline {
	switch {
	case hvacTitle.MatchString(title):
		return "hvac"
	case powerTitle.MatchString(title):
		return "electrical"
	}
	return ""
}

func DrawingDiscipline(page c.KickoffDrawingPage) c.KickoffDrawingPageDiscipline {
	if page.Discipline != nil {
		return *page.Discipline
	}
	if page.Annotations != nil {
		for _, item := range *page.Annotations {
			if item.Kind == "title" {
				if kind := textDiscipline(item.Text); kind != "" {
					return kind
				}
			}
		}
	}
	return ""
}

func sheetDiscipline(words []word) *c.KickoffDrawingPageDiscipline {
	if title := sheetTitle(evidence(0, words)); title != nil {
		if kind := textDiscipline(title.Text); kind != "" {
			return &kind
		}
	}
	return nil
}

func layoutNotesOCR(ctx context.Context, img image.Image, g geometry, rooms [][]cabinetRow) []word {
	if len(rooms) == 0 {
		return nil
	}
	region := regionBox(rooms[0])
	for _, group := range rooms[1:] {
		region = union(region, regionBox(group))
	}
	margin := min(g.width*.20, region.Width*.37)
	y := max(0, region.Y-region.Height*.25)
	h := min(g.height-y, region.Height*1.35)
	areas := []box{
		{X: max(0, region.X-margin), Y: y, Width: min(margin, region.X) + 10, Height: h},
		{X: region.X + region.Width - 10, Y: y, Width: margin + 10, Height: h},
	}
	var notes []word
	for i, area := range areas {
		key := "spatial-note-" + string(rune('a'+i)) + "-"
		words := layoutAnnotationWords(recognizeCrop(ctx, img, g, area, 1.2, key, true))
		if len(words) == 0 {
			words = layoutAnnotationWords(cropOCR(ctx, img, g, area, 1.2, key))
		}
		notes = append(notes, words...)
	}
	return notes
}

func layoutAnnotationWords(words []word) []word {
	lines := map[string]bool{}
	for _, e := range evidence(0, words) {
		if aisleKind(e.Text) != "" || partitionText.MatchString(e.Text) {
			lines[e.line] = true
		}
	}
	var out []word
	for _, w := range words {
		if lines[w.line] {
			out = append(out, w)
		}
	}
	return out
}

func aisleKind(text string) c.KickoffDrawingClearanceKind {
	switch {
	case hotAisleText.MatchString(text):
		return "hot"
	case coldAisleText.MatchString(text):
		return "cold"
	}
	return ""
}

func containsAisle(text string) bool {
	text = strings.ToLower(text)
	return strings.Contains(text, "contain") || strings.Contains(text, "aisle enclosure") ||
		strings.Contains(text, "封闭") || strings.Contains(text, "围护")
}

func recognizeRoomSpace(g geometry, room *c.KickoffDrawingRoom, annotations []Evidence) {
	if room.RowClearances == nil {
		return
	}
	var notes []Evidence
	margin := max(room.Box.Width, room.Box.Height) * 1.3
	for _, e := range annotations {
		if near(room.Box, e.Box, margin) && (aisleKind(e.Text) != "" || partitionText.MatchString(e.Text)) {
			notes = append(notes, e)
		}
	}
	if len(notes) == 0 {
		return
	}
	var edges []segment
	for _, l := range g.layoutEdges {
		if near(room.Box, alongLineBox(l), 4) {
			edges = append(edges, segment{localPoint(*room, l.a), localPoint(*room, l.b)})
		}
	}
	var features []c.KickoffDrawingSpatialFeature
	for i := range *room.RowClearances {
		gap := &(*room.RowClearances)[i]
		src := originalBox(*room, gap.Box)
		if kind := labeledAisle(src, notes); kind != "" {
			gap.Kind = &kind
		}
		outline, ok := containmentOutline(gap.Box, edges)
		if !ok {
			continue
		}
		// Repeated panels give the geometry. A matching callout supplies the
		// use of the enclosure. Either signal alone leaves the aisle untyped.
		note := containmentNote(originalBox(*room, outline), notes, gap.Kind)
		if note == nil {
			continue
		}
		kind := aisleKind(note.Text)
		key := room.Key + "/containment/" + gap.RowA + "/" + gap.RowB
		gap.Kind, gap.FeatureKey = &kind, &key
		features = append(features, spatialFeature(*room, key, "aisle_containment", outline, *note))
	}
	features = append(features, labeledPartitions(g, *room, notes)...)
	if len(features) > 0 {
		room.SpatialFeatures = &features
	}
	facings := RowFacings(*room.RowClearances)
	for i := range room.Rows {
		if facing := facings[room.Rows[i].Key]; facing != "" {
			room.Rows[i].Facing = &facing
		}
	}
	for i := range *room.RowClearances {
		gap := &(*room.RowClearances)[i]
		if gap.Kind != nil {
			continue
		}
		var kind c.KickoffDrawingClearanceKind
		switch {
		case facings[gap.RowA] == "positive_y" && facings[gap.RowB] == "negative_y":
			kind = "cold"
		case facings[gap.RowA] == "negative_y" && facings[gap.RowB] == "positive_y":
			kind = "hot"
		}
		if kind != "" {
			gap.Kind = &kind
		}
	}
}

// RowFacings derives only mutually consistent directions. Positive Y points
// from the row with the smaller room-local Y across the clearance.
func RowFacings(gaps []c.KickoffDrawingClearance) map[string]c.KickoffDrawingRowFacing {
	out := map[string]c.KickoffDrawingRowFacing{}
	set := func(row string, face c.KickoffDrawingRowFacing) {
		if old, ok := out[row]; ok && old != face {
			out[row] = ""
		} else {
			out[row] = face
		}
	}
	for _, gap := range gaps {
		if gap.Kind == nil {
			continue
		}
		switch *gap.Kind {
		case "hot":
			set(gap.RowA, "negative_y")
			set(gap.RowB, "positive_y")
		case "cold":
			set(gap.RowA, "positive_y")
			set(gap.RowB, "negative_y")
		}
	}
	return out
}

func containmentOutline(gap box, edges []segment) (box, bool) {
	var seams []float64
	start, end := gap.X, gap.X+gap.Width
	bottom := gap.Y + gap.Height
	y0, y1 := bottom, gap.Y
	for _, edge := range edges {
		x := (edge.a.X + edge.b.X) / 2
		a, b := min(edge.a.Y, edge.b.Y), max(edge.a.Y, edge.b.Y)
		if math.Abs(edge.a.X-edge.b.X) > .16 || x < start-1 || x > end+1 ||
			a < gap.Y-1.5 || b > bottom+1.5 || b-a < .32*gap.Height || b-a > .70*gap.Height {
			continue
		}
		seams = append(seams, x)
		y0, y1 = min(y0, a), max(y1, b)
	}
	sort.Float64s(seams)
	unique, last := 0, math.Inf(-1)
	for _, x := range seams {
		if x-last > max(.45, gap.Height*.038) {
			unique++
			last = x
		}
	}
	if unique < max(6, int(math.Ceil(.75*gap.Width/gap.Height))) ||
		seams[len(seams)-1]-seams[0] < .70*gap.Width || y1-y0 < .72*gap.Height {
		return box{}, false
	}
	left, right := max(start, seams[0]), min(end, seams[len(seams)-1])
	top := max(gap.Y, y0)
	return box{X: left, Y: top, Width: right - left, Height: min(bottom, y1) - top}, true
}

func labeledAisle(src box, notes []Evidence) c.KickoffDrawingClearanceKind {
	var result c.KickoffDrawingClearanceKind
	for _, e := range notes {
		if kind := aisleKind(e.Text); kind != "" && near(src, e.Box, 0) {
			if result != "" && kind != result {
				return ""
			}
			result = kind
		}
	}
	return result
}

func containmentNote(src box, notes []Evidence, kind *c.KickoffDrawingClearanceKind) *Evidence {
	var best *Evidence
	dist, alternate := math.Inf(1), math.Inf(1)
	for i := range notes {
		n := &notes[i]
		aisle := aisleKind(n.Text)
		if aisle == "" || !containsAisle(n.Text) || kind != nil && *kind != aisle {
			continue
		}
		d := distanceToBox(center(n.Box), src)
		if best == nil || d < dist {
			if best != nil && aisleKind(best.Text) != aisle {
				alternate = dist
			}
			best, dist = n, d
		} else if aisleKind(best.Text) != aisle {
			alternate = min(alternate, d)
		}
	}
	if alternate < dist+10 {
		return nil
	}
	return best
}

func labeledPartitions(g geometry, room c.KickoffDrawingRoom, notes []Evidence) []c.KickoffDrawingSpatialFeature {
	var out []c.KickoffDrawingSpatialFeature
	seen := map[box]bool{}
	for _, note := range notes {
		if !partitionText.MatchString(note.Text) {
			continue
		}
		targets := []point{center(note.Box)}
		for _, l := range g.layoutEdges {
			if touching(l.a, note.Box) && !touching(l.b, note.Box) {
				targets = append(targets, l.b)
			} else if touching(l.b, note.Box) && !touching(l.a, note.Box) {
				targets = append(targets, l.a)
			}
		}
		best, distance := box{}, 4.0
		for _, b := range g.boxes {
			short, long := min(b.Width, b.Height), max(b.Width, b.Height)
			if long < 9 || short*4 > long || !near(room.Box, b, 2) {
				continue
			}
			for _, p := range targets {
				if d := distanceToBox(p, b); d < distance {
					best, distance = b, d
				}
			}
		}
		if best.Width > 0 && !seen[best] {
			seen[best] = true
			out = append(out, spatialFeature(room, room.Key+"/partition/"+note.ID, "partition", PlanBox(room, best), note))
		}
	}
	return out
}

func spatialFeature(room c.KickoffDrawingRoom, key string, kind c.KickoffDrawingSpatialFeatureKind, outline box, note Evidence) c.KickoffDrawingSpatialFeature {
	return c.KickoffDrawingSpatialFeature{
		Key: key, Kind: kind, Box: outline, SourceBox: originalBox(room, outline),
		EvidenceBox: note.Box, EvidenceText: note.Text,
	}
}

func distanceToBox(p point, b box) float64 {
	return math.Hypot(max(0, b.X-p.X, p.X-b.X-b.Width), max(0, b.Y-p.Y, p.Y-b.Y-b.Height))
}

func alongLineBox(l segment) box {
	return box{X: min(l.a.X, l.b.X), Y: min(l.a.Y, l.b.Y), Width: math.Abs(l.a.X - l.b.X), Height: math.Abs(l.a.Y - l.b.Y)}
}

func localPoint(room c.KickoffDrawingRoom, p point) point {
	if room.RowAxis == "y" {
		return point{X: p.Y - room.Box.Y, Y: room.Box.X + room.Box.Width - p.X}
	}
	return point{X: p.X - room.Box.X, Y: p.Y - room.Box.Y}
}

func originalBox(room c.KickoffDrawingRoom, b box) box {
	if room.RowAxis == "y" {
		return box{X: room.Box.X + room.Box.Width - b.Y - b.Height, Y: room.Box.Y + b.X, Width: b.Height, Height: b.Width}
	}
	return box{X: room.Box.X + b.X, Y: room.Box.Y + b.Y, Width: b.Width, Height: b.Height}
}
