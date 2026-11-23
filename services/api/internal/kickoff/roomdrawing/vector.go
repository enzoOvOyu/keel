package roomdrawing

import (
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"
	"strings"

	c "keel/services/api/internal/kickoffclient"
)

type box = c.KickoffDrawingBox
type point = c.KickoffDrawingPoint

type segment struct{ a, b point }
type affine [6]float64

var identity = affine{1, 0, 0, 1, 0, 0}

func (m affine) apply(p point) point {
	return point{X: m[0]*p.X + m[2]*p.Y + m[4], Y: m[1]*p.X + m[3]*p.Y + m[5]}
}

func (m affine) then(parent affine) affine {
	a, b, o := parent.apply(point{X: m[0], Y: m[1]}), parent.apply(point{X: m[2], Y: m[3]}), parent.apply(point{X: m[4], Y: m[5]})
	return affine{a.X - parent[4], a.Y - parent[5], b.X - parent[4], b.Y - parent[5], o.X, o.Y}
}

type geometry struct {
	width, height float64
	boxes         []box
	axes          []segment
	layoutEdges   []segment
	leaders       [][]point
	symbols       []drawnSymbol
}

type drawnSymbol struct {
	box       box
	signature string
}

// Cairo writes absolute move/line/close commands for CAD rectangles. Curves and
// glyphs are irrelevant here. Poppler handles PDF graphics state and page rotation.
func readVectors(r io.Reader) (geometry, error) {
	d := xml.NewDecoder(r)
	var out geometry
	matrices := []affine{identity}
	skip := 0
	for {
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return out, err
		}
		switch el := token.(type) {
		case xml.StartElement:
			if skip > 0 || el.Name.Local == "defs" || el.Name.Local == "clipPath" {
				skip++
				continue
			}
			matrix := matrices[len(matrices)-1]
			var path string
			for _, a := range el.Attr {
				switch a.Name.Local {
				case "viewBox":
					f := strings.Fields(a.Value)
					if len(f) == 4 && el.Name.Local == "svg" && out.width == 0 {
						out.width, _ = strconv.ParseFloat(f[2], 64)
						out.height, _ = strconv.ParseFloat(f[3], 64)
					}
				case "transform":
					if f, ok := strings.CutPrefix(a.Value, "matrix("); ok {
						nums := strings.FieldsFunc(strings.TrimSuffix(f, ")"), func(r rune) bool { return r == ',' || r == ' ' })
						if len(nums) == 6 {
							var local affine
							for i, n := range nums {
								local[i], _ = strconv.ParseFloat(n, 64)
							}
							matrix = local.then(matrix)
						}
					}
				case "d":
					path = a.Value
				}
			}
			matrices = append(matrices, matrix)
			if el.Name.Local == "path" && path != "" {
				out.readPath(path, matrix)
			}
		case xml.EndElement:
			if skip > 0 {
				skip--
			} else {
				matrices = matrices[:len(matrices)-1]
			}
		}
	}
	if out.width <= 0 || out.height <= 0 {
		return out, fmt.Errorf("missing PDF page bounds")
	}
	return out, nil
}

func (g *geometry) readPath(path string, matrix affine) {
	_, path, _ = strings.Cut(path, "M ")
	for path != "" {
		var sub string
		sub, path, _ = strings.Cut(path, "M ")
		if len(sub) > 240 {
			continue
		}
		f := strings.Fields(sub)
		if len(f) == 5 && f[2] == "L" {
			a, b := matrix.apply(pathPoint(f[0:2])), matrix.apply(pathPoint(f[3:5]))
			g.addLayoutEdge(a, b)
			if (math.Abs(a.X-b.X) < .15 && math.Abs(a.Y-b.Y) > 8) || (math.Abs(a.Y-b.Y) < .15 && math.Abs(a.X-b.X) > 8) {
				g.axes = append(g.axes, segment{a, b})
			} else if d := math.Hypot(a.X-b.X, a.Y-b.Y); d >= 7 && d <= 140 {
				g.leaders = append(g.leaders, []point{a, b})
			}
			continue
		}
		if len(f) < 8 {
			continue
		}
		closed := f[len(f)-1] == "Z"
		if closed {
			f = f[:len(f)-1]
		}
		points := pathVertices(f, matrix)
		if len(points) == 0 {
			continue
		}
		for i := 1; i < len(points); i++ {
			g.addLayoutEdge(points[i-1], points[i])
		}
		if closed {
			g.addLayoutEdge(points[len(points)-1], points[0])
		}
		if !closed {
			if distance := math.Hypot(points[0].X-points[len(points)-1].X, points[0].Y-points[len(points)-1].Y); distance >= 9 && distance <= 180 {
				g.leaders = append(g.leaders, points)
			}
		} else if len(points) == 4 {
			if b, ok := axisRectangle([4]point(points)); ok {
				g.boxes = append(g.boxes, b)
				continue
			}
			g.addSymbol(points)
		} else if len(points) >= 3 {
			g.addSymbol(points)
		}
	}
}

func (g *geometry) addLayoutEdge(a, b point) {
	dx, dy := math.Abs(a.X-b.X), math.Abs(a.Y-b.Y)
	if min(dx, dy) <= .16 && max(dx, dy) >= 4 {
		g.layoutEdges = append(g.layoutEdges, segment{a, b})
	}
}

func pathVertices(f []string, m affine) []point {
	if len(f)%3 != 2 || len(f) > 38 {
		return nil
	}
	points := make([]point, 0, len(f)/3+1)
	for i := 0; i < len(f); i += 3 {
		if i > 0 && f[i-1] != "L" {
			return nil
		}
		points = append(points, m.apply(pathPoint(f[i:i+2])))
	}
	return points
}

func (g *geometry) addSymbol(points []point) {
	b := box{X: points[0].X, Y: points[0].Y}
	for _, p := range points[1:] {
		b = union(b, box{X: p.X, Y: p.Y})
	}
	if min(b.Width, b.Height) < 3 || max(b.Width, b.Height) > 36 {
		return
	}
	// Keep scale and path shape. Generic rectangles cannot establish a legend match.
	var signature strings.Builder
	for _, p := range points {
		fmt.Fprintf(&signature, "%d,%d;", int(math.Round((p.X-b.X)*2)), int(math.Round((p.Y-b.Y)*2)))
	}
	g.symbols = append(g.symbols, drawnSymbol{b, signature.String()})
}

func pathPoint(f []string) point {
	x, _ := strconv.ParseFloat(f[0], 64)
	y, _ := strconv.ParseFloat(f[1], 64)
	return point{X: x, Y: y}
}

func axisRectangle(pts [4]point) (box, bool) {
	x1, y1, x2, y2 := pts[0].X, pts[0].Y, pts[0].X, pts[0].Y
	for i, p := range pts {
		prev := pts[(i+3)%4]
		if math.Abs(p.X-prev.X) > .12 && math.Abs(p.Y-prev.Y) > .12 {
			return box{}, false
		}
		x1, y1, x2, y2 = min(x1, p.X), min(y1, p.Y), max(x2, p.X), max(y2, p.Y)
	}
	w, h := x2-x1, y2-y1
	return box{X: x1, Y: y1, Width: w, Height: h}, min(w, h) > 0 && math.Abs(polygonArea(pts)-w*h) < .04*w*h
}

func polygonArea(pts [4]point) float64 {
	var a float64
	for i, p := range pts {
		q := pts[(i+1)%4]
		a += p.X*q.Y - q.X*p.Y
	}
	return math.Abs(a) / 2
}

func union(a, b box) box {
	x, y := min(a.X, b.X), min(a.Y, b.Y)
	return box{X: x, Y: y, Width: max(a.X+a.Width, b.X+b.Width) - x, Height: max(a.Y+a.Height, b.Y+b.Height) - y}
}

type cabinetRow struct {
	racks []box
	box   box
	axis  string
}

func along(b box, axis string) (start, length, cross, depth float64) {
	if axis == "y" {
		return b.Y, b.Height, b.X, b.Width
	}
	return b.X, b.Width, b.Y, b.Height
}

func (g geometry) cabinetRows(scale float64) []cabinetRow {
	var rows []cabinetRow
	for _, axis := range []string{"x", "y"} {
		candidates := make([]box, 0, len(g.boxes)/2)
		for _, b := range g.boxes {
			_, w, _, d := along(b, axis)
			if b.X < 0 || b.Y < 0 || b.X+b.Width > g.width || b.Y+b.Height > g.height || d/w < 1.27 || d/w > 3.2 {
				continue
			}
			if scale > 0 {
				if w*scale < .38 || w*scale > 1.15 || d*scale < .65 || d*scale > 1.9 {
					continue
				}
			} else {
				side := min(g.width, g.height)
				if w < side*.004 || d > side*.04 {
					continue
				}
			}
			candidates = append(candidates, b)
		}
		sort.SliceStable(candidates, func(i, j int) bool {
			_, _, a, _ := along(candidates[i], axis)
			_, _, b, _ := along(candidates[j], axis)
			return a < b
		})
		for start := 0; start < len(candidates); {
			_, _, cross, depth := along(candidates[start], axis)
			end := start + 1
			for end < len(candidates) {
				_, _, next, d := along(candidates[end], axis)
				if next-cross > max(d, depth)*.085 {
					break
				}
				end++
			}
			rows = append(rows, rowRuns(candidates[start:end], axis)...)
			start = end
		}
	}
	return rows
}

func rowRuns(lane []box, axis string) []cabinetRow {
	sort.SliceStable(lane, func(i, j int) bool {
		a, _, _, _ := along(lane[i], axis)
		b, _, _, _ := along(lane[j], axis)
		return a < b
	})
	var rows []cabinetRow
	var run []box
	finish := func() {
		if len(run) >= 3 {
			b := run[0]
			for _, next := range run[1:] {
				b = union(b, next)
			}
			rows = append(rows, cabinetRow{racks: run, box: b, axis: axis})
		}
		run = nil
	}
	for _, b := range lane {
		if len(run) != 0 {
			s, w, _, d := along(b, axis)
			prev, pw, _, pd := along(run[len(run)-1], axis)
			if s-prev < min(w, pw)*.3 {
				continue
			}
			if s-prev-pw > max(w, pw)*1.55 || math.Abs(d-pd) > pd*.25 {
				finish()
			}
		}
		run = append(run, b)
	}
	finish()
	return rows
}

func groupRooms(rows []cabinetRow) [][]cabinetRow {
	var rooms [][]cabinetRow
	for _, row := range rows {
		hits := []int{}
		for i, group := range rooms {
			for _, neighbor := range group {
				if nearbyRows(row, neighbor) {
					hits = append(hits, i)
					break
				}
			}
		}
		if len(hits) == 0 {
			rooms = append(rooms, []cabinetRow{row})
			continue
		}
		group := append(rooms[hits[0]], row)
		for i := len(hits) - 1; i > 0; i-- {
			group = append(group, rooms[hits[i]]...)
			rooms = append(rooms[:hits[i]], rooms[hits[i]+1:]...)
		}
		rooms[hits[0]] = group
	}
	return rooms
}

func nearbyRows(a, b cabinetRow) bool {
	if a.axis != b.axis {
		return false
	}
	x1, w1, y1, d1 := along(a.box, a.axis)
	x2, w2, y2, d2 := along(b.box, b.axis)
	gap := max(y1-y2-d2, y2-y1-d1)
	return min(x1+w1, x2+w2)-max(x1, x2) >= .52*min(w1, w2) && gap < 2.7*max(d1, d2)
}
