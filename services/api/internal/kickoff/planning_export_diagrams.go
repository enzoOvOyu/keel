package kickoff

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/xuri/excelize/v2"
	c "keel/services/api/internal/kickoffclient"
)

const (
	exportRackElevation = "机柜正背视"
	exportFabricDiagram = "网络示意图"
)

type planningGraphic struct {
	file  *excelize.File
	sheet string
	err   error
}

func (g *planningGraphic) set(err error) {
	if g.err == nil {
		g.err = err
	}
}

func sheetCell(col, row int) string {
	key, _ := excelize.CoordinatesToCellName(col, row)
	return key
}

func (g *planningGraphic) box(col, row, lastCol, lastRow, style int, label string) {
	if g.err != nil {
		return
	}
	start, end := sheetCell(col, row), sheetCell(lastCol, lastRow)
	if start != end {
		g.set(g.file.MergeCell(g.sheet, start, end))
	}
	g.set(g.file.SetCellStyle(g.sheet, start, end, style))
	g.set(g.file.SetCellStr(g.sheet, start, label))
}

type graphicPalette struct {
	heading, rack, label, link int
	devices                    map[string]int
}

func planningGraphicPalette(f *excelize.File) (graphicPalette, error) {
	style := func(background, ink string, strong bool) (int, error) {
		return f.NewStyle(&excelize.Style{
			Font:      &excelize.Font{Color: ink, Bold: strong, Size: 10},
			Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{background}},
			Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
			Border:    []excelize.Border{{Type: "bottom", Color: "B9CADC", Style: 1}, {Type: "right", Color: "B9CADC", Style: 1}},
		})
	}
	var p graphicPalette
	p.devices = map[string]int{}
	for _, role := range []struct {
		key, background, ink string
		strong               bool
		target               *int
	}{
		{"heading", "193450", "FFFFFF", true, &p.heading},
		{"rack", "F0F4FA", "193450", true, &p.rack},
		{"label", "F6F8FB", "334862", false, &p.label},
		{"link", "E1F4FA", "124C67", true, &p.link},
		{"server", "D6E9FF", "163A66", true, nil},
		{"compute_tray", "D6E9FF", "163A66", true, nil},
		{"switch", "E5DFFC", "422B77", true, nil},
		{"switch_tray", "E5DFFC", "422B77", true, nil},
		{"power_shelf", "FDEBC7", "67420A", true, nil},
		{"pdu", "FDEBC7", "67420A", true, nil},
		{"storage", "DBF1E6", "205941", true, nil},
	} {
		id, err := style(role.background, role.ink, role.strong)
		if err != nil {
			return p, err
		}
		if role.target != nil {
			*role.target = id
		} else {
			p.devices[role.key] = id
		}
	}
	return p, nil
}

func writePlanningDiagrams(f *excelize.File, layoutSheet, revision string, resources, placements []c.KickoffPlanningRecord, links map[networkDiagramKey]*networkDiagramLink) error {
	p, err := planningGraphicPalette(f)
	if err != nil {
		return err
	}
	slices.SortFunc(resources, func(a, b c.KickoffPlanningRecord) int {
		ar, br := a.Resource, b.Resource
		return cmp.Or(cmp.Compare(deref(ar.Site), deref(br.Site)), cmp.Compare(deref(ar.Room), deref(br.Room)),
			cmp.Compare(deref(ar.Row), deref(br.Row)), cmp.Compare(deref(ar.RowOrder), deref(br.RowOrder)),
			cmp.Compare(ar.ResourceKey, br.ResourceKey))
	})
	g := planningGraphic{file: f, sheet: layoutSheet}
	g.set(f.SetColWidth(layoutSheet, "A", "M", 20))
	g.box(1, 1, 13, 1, p.heading, "机房布局 · 按机房和排展示")
	g.box(1, 2, 13, 2, p.label, revision)
	g.box(1, 3, 13, 3, p.label, "示意按登记的排与排内顺序排版。坐标及柜间距离见场地资源和线缆路径。")
	row := 5
	for start := 0; start < len(resources); {
		r := resources[start].Resource
		end := start + 1
		for end < len(resources) {
			next := resources[end].Resource
			if deref(next.Site) != deref(r.Site) || deref(next.Room) != deref(r.Room) || deref(next.Row) != deref(r.Row) {
				break
			}
			end++
		}
		loc := strings.Trim(strings.Join([]string{deref(r.Site), deref(r.Room), deref(r.Row)}, " / "), " /")
		if loc == "" {
			loc = "位置未登记"
		}
		g.box(1, row, 13, row, p.heading, loc)
		row++
		for i, record := range resources[start:end] {
			column := i%12 + 2
			if column == 2 {
				g.set(f.SetRowHeight(layoutSheet, row, 39))
			}
			detail := record.Label
			if record.RackLayout != nil && record.RackLayout.Facing != "" {
				face := map[c.KickoffRoomLayoutRackFacing]string{"positive_y": "正面 ↑", "negative_y": "正面 ↓", "positive_x": "正面 →", "negative_x": "正面 ←"}[record.RackLayout.Facing]
				if face != "" {
					detail += "\n" + face
				}
			}
			g.box(column, row, column, row, p.rack, detail)
			if column == 13 {
				row++
			}
		}
		row += 2
		start = end
	}
	if g.err != nil {
		return g.err
	}
	if err = drawRackElevations(f, p, revision, resources, placements); err != nil {
		return err
	}
	return drawPlanningFabric(f, p, revision, links)
}

func drawRackElevations(f *excelize.File, p graphicPalette, revision string, resources, placements []c.KickoffPlanningRecord) error {
	sheet := exportRackElevation
	g := planningGraphic{file: f, sheet: sheet}
	byRack := map[string][]c.KickoffPlanningRecord{}
	for _, place := range placements {
		if place.RackKey != nil && deref(place.UHeight) > 0 && deref(place.UStart) > 0 {
			byRack[*place.RackKey] = append(byRack[*place.RackKey], place)
		}
	}
	g.set(f.SetColWidth(sheet, "A", "A", 8))
	g.set(f.SetColWidth(sheet, "B", "M", 23))
	g.box(1, 1, 13, 1, p.heading, "机柜正背视 · 规划落位")
	g.box(1, 2, 13, 2, p.label, revision)
	g.box(1, 3, 13, 3, p.label, "按已登记柜高和 U 位绘制。整机占用两面时在正、背视各显示一次。")
	row := 5
	for block := range slices.Chunk(resources, 6) {
		var height float64
		for _, rack := range block {
			height = max(height, math.Round(float64(deref(rack.RackCapacityU))*2))
		}
		maxSlots := int(height)
		for slot := 0; slot < maxSlots; slot += 2 {
			g.box(1, row+2+slot, 1, row+3+slot, p.label, fmt.Sprintf("%d U", (maxSlots-slot)/2))
		}
		for i, rack := range block {
			first := 2 + i*2
			g.box(first, row, first+1, row, p.heading, rack.Label)
			g.box(first, row+1, first, row+1, p.rack, "正面")
			g.box(first+1, row+1, first+1, row+1, p.rack, "背面")
			slots := int(math.Round(float64(deref(rack.RackCapacityU)) * 2))
			if slots == 0 {
				g.box(first, row+2, first+1, row+2, p.label, "柜高未登记")
				continue
			}
			top, bottom := row+2+maxSlots-slots, row+1+maxSlots
			g.set(f.SetCellStyle(sheet, sheetCell(first, top), sheetCell(first+1, bottom), p.label))
			for _, d := range byRack[rack.Resource.ResourceKey] {
				face := deref(d.MountingFace)
				if face != "front" && face != "rear" && face != "both" {
					continue
				}
				start := int(math.Round(float64(deref(d.UStart)-1) * 2))
				size := int(math.Round(float64(deref(d.UHeight)) * 2))
				if start < 0 || size <= 0 || start+size > slots {
					continue
				}
				style := p.devices[deref(d.AssetType)]
				if style == 0 {
					style = p.rack
				}
				y := bottom - start - size + 1
				label := d.Label
				if face != "rear" {
					g.box(first, y, first, y+size-1, style, label)
				}
				if face != "front" {
					g.box(first+1, y, first+1, y+size-1, style, label)
				}
			}
		}
		row += max(maxSlots, 1) + 5
	}
	return g.err
}

func drawPlanningFabric(f *excelize.File, p graphicPalette, revision string, links map[networkDiagramKey]*networkDiagramLink) error {
	g := planningGraphic{file: f, sheet: exportFabricDiagram}
	g.set(f.SetColWidth(exportFabricDiagram, "A", "I", 16))
	g.box(1, 1, 9, 1, p.heading, "网络示意图 · 按平面与实际规划端接聚合")
	g.box(1, 2, 9, 2, p.label, revision)
	g.box(1, 3, 9, 3, p.label, "连线标注为规划端接数量和单链路线速。成员见各端接工作表。")
	families := map[string]string{"compute": "计算网络 · 东西向", "storage": "存储网络", "management": "带内管理 · 南北向", "oob": "带外管理"}
	order := map[string]int{"compute": 1, "storage": 2, "management": 3, "oob": 4}
	keys := make([]networkDiagramKey, 0, len(links))
	for key := range links {
		keys = append(keys, key)
	}
	slices.SortFunc(keys, func(a, b networkDiagramKey) int {
		return cmp.Or(cmp.Compare(order[a.family], order[b.family]), cmp.Compare(a.family, b.family),
			cmp.Compare(a.group, b.group), cmp.Compare(a.plane, b.plane), cmp.Compare(a.technology, b.technology),
			cmp.Compare(a.source, b.source), cmp.Compare(a.target, b.target))
	})
	var last [4]string
	row := 5
	for i, key := range keys {
		band := [4]string{key.family, key.group, key.plane, key.technology}
		if i == 0 || band != last {
			family := families[key.family]
			if family == "" {
				family = key.family
			}
			if family == "" {
				family = "其他连接"
			}
			heading := []string{family}
			if key.group != "" {
				heading = append(heading, key.group)
			}
			if key.plane == "A" || key.plane == "B" {
				heading = append(heading, key.plane+" 平面")
			}
			if key.technology != "" {
				heading = append(heading, key.technology)
			}
			g.box(1, row, 9, row, p.heading, strings.Join(heading, " · "))
			row++
			last = band
		}
		link := links[key]
		rates := make([]int64, 0, len(link.rates))
		for rate := range link.rates {
			rates = append(rates, rate)
		}
		slices.Sort(rates)
		rateLabels := make([]string, 0, len(rates))
		for _, rate := range rates {
			rateLabels = append(rateLabels, fmt.Sprintf("%gG", float64(rate)/1e9))
		}
		left, right := key.source, key.target
		if left == "" {
			left = "端点未归组"
		}
		if right == "" {
			right = "端点未归组"
		}
		g.set(f.SetRowHeight(exportFabricDiagram, row, 30))
		g.box(1, row, 3, row, p.rack, left)
		label := fmt.Sprintf("──── %d 条 ────", link.count)
		if len(rateLabels) > 0 {
			label += "\n" + strings.Join(rateLabels, " / ")
		}
		g.box(4, row, 6, row, p.link, label)
		g.box(7, row, 9, row, p.rack, right)
		row++
	}
	return g.err
}
