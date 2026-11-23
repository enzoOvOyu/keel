package roomdrawing

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"os"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/image/draw"
	c "keel/services/api/internal/kickoffclient"
)

const Version = "room-drawing-v1"

type Evidence struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	Box  box    `json:"box"`
}

type Page struct {
	Result   c.KickoffDrawingPage
	Evidence []Evidence
	Preview  []byte
}

type word struct {
	text       string
	box        box
	line       string
	confidence float64
}

func PageCount(ctx context.Context, pdf string) (int, error) {
	b, err := exec.CommandContext(ctx, "pdfinfo", pdf).Output()
	if err != nil {
		return 0, err
	}
	for line := range strings.SplitSeq(string(b), "\n") {
		if count, ok := strings.CutPrefix(line, "Pages:"); ok {
			if n, err := strconv.Atoi(strings.TrimSpace(count)); err == nil && n > 0 {
				return n, nil
			}
		}
	}
	return 0, fmt.Errorf("missing PDF pages")
}

func Extract(ctx context.Context, pdf string, n int) (Page, error) {
	var out Page
	page := strconv.Itoa(n)
	vectors := exec.CommandContext(ctx, "pdftocairo", "-f", page, "-l", page, "-svg", pdf, "-")
	stream, err := vectors.StdoutPipe()
	if err != nil {
		return out, err
	}
	if err := vectors.Start(); err != nil {
		return out, err
	}
	g, parseErr := readVectors(stream)
	if parseErr != nil {
		_ = vectors.Process.Kill()
	}
	if err = vectors.Wait(); err != nil || parseErr != nil {
		return out, fmt.Errorf("read page vectors: %w", errorsOr(parseErr, err))
	}
	t, err := exec.CommandContext(ctx, "pdftotext", "-f", page, "-l", page, "-bbox-layout", pdf, "-").Output()
	if err != nil {
		return out, err
	}
	words := nativeWords(t)
	raster, err := exec.CommandContext(ctx, "pdftoppm", "-f", page, "-l", page, "-scale-to", "5400", "-png", "-gray", "-singlefile", pdf).Output()
	if err != nil {
		return out, err
	}
	img, err := png.Decode(bytes.NewReader(raster))
	if err != nil {
		return out, err
	}
	result := c.KickoffDrawingPage{Page: n, Width: g.width, Height: g.height, Rooms: []c.KickoffDrawingRoom{}}
	if _, err := exec.LookPath("tesseract"); err == nil && len(g.boxes) > 0 {
		ocrCtx, cancel := context.WithTimeout(ctx, 55*time.Second)
		defer cancel()
		// Read dimensions near the rack areas, then OCR only the centers of the
		// cabinet boxes. HVAC lines and glyph outlines stay in the preview.
		rough := g.cabinetRows(nominalScale(words))
		words = append(words, dimensionOCR(ocrCtx, img, g, rough, words)...)
		result.Scale = checkedScale(g, words)
		rooms := groupRooms(g.cabinetRows(scaleValue(result.Scale, nominalScale(words))))
		plan := img
		if underlay := planUnderlay(img); underlay != nil {
			plan = underlay
		}
		labels := cabinetLabels(ocrCtx, plan, g, rooms)
		words = append(words, roomText(ocrCtx, plan, g, rooms)...)
		result.Rooms = drawingRooms(n, rooms, words, labels)
	} else {
		result.Scale = checkedScale(g, words)
		result.Rooms = drawingRooms(n, groupRooms(g.cabinetRows(scaleValue(result.Scale, nominalScale(words)))), words, nil)
	}
	out.Result = result
	out.Evidence = evidence(n, words)
	var preview bytes.Buffer
	previewWidth := min(2400, img.Bounds().Dx())
	previewHeight := max(1, previewWidth*img.Bounds().Dy()/img.Bounds().Dx())
	if err = png.Encode(&preview, sampleImage(img, img.Bounds(), previewWidth, previewHeight)); err != nil {
		return out, err
	}
	out.Preview = preview.Bytes()
	return out, nil
}

func errorsOr(a, b error) error {
	if a != nil {
		return a
	}
	return b
}

func scaleValue(scale *c.KickoffDrawingScale, fallback float64) float64 {
	if scale != nil {
		return scale.MetersPerPoint
	}
	return fallback
}

func nativeWords(raw []byte) []word {
	d := xml.NewDecoder(bytes.NewReader(raw))
	d.Strict = false
	var words []word
	line := 0
	for {
		token, err := d.Token()
		if err != nil {
			return words
		}
		e, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		if e.Name.Local == "line" {
			line++
		}
		if e.Name.Local != "word" {
			continue
		}
		var text string
		if d.DecodeElement(&text, &e) != nil {
			return words
		}
		coords := map[string]float64{}
		for _, a := range e.Attr {
			coords[a.Name.Local], _ = strconv.ParseFloat(a.Value, 64)
		}
		words = append(words, word{strings.TrimSpace(text), box{X: coords["xMin"], Y: coords["yMin"], Width: coords["xMax"] - coords["xMin"], Height: coords["yMax"] - coords["yMin"]}, "native-" + strconv.Itoa(line), 100})
	}
}

func ocr(ctx context.Context, img image.Image, mode string, options ...string) []word {
	if ctx.Err() != nil {
		return nil
	}
	var input bytes.Buffer
	if png.Encode(&input, img) != nil {
		return nil
	}
	args := append([]string{"stdin", "stdout", "-l", "eng", "--psm", mode}, options...)
	cmd := exec.CommandContext(ctx, "tesseract", append(args, "tsv")...)
	cmd.Env = append(os.Environ(), "OMP_THREAD_LIMIT=1")
	cmd.Stdin = &input
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	reader := csv.NewReader(bytes.NewReader(out))
	reader.Comma, reader.LazyQuotes, reader.FieldsPerRecord = '\t', true, -1
	var words []word
	for {
		fields, err := reader.Read()
		if err == io.EOF {
			return words
		}
		if err != nil || len(fields) != 12 || fields[0] != "5" || strings.TrimSpace(fields[11]) == "" {
			continue
		}
		var v [5]float64
		for i := range v {
			v[i], _ = strconv.ParseFloat(fields[6+i], 64)
		}
		if v[4] >= 22 {
			words = append(words, word{strings.TrimSpace(fields[11]), box{X: v[0], Y: v[1], Width: v[2], Height: v[3]}, strings.Join(fields[2:5], "."), v[4]})
		}
	}
}

func rasterBounds(src image.Image, g geometry, clip box) image.Rectangle {
	x, y := float64(src.Bounds().Dx())/g.width, float64(src.Bounds().Dy())/g.height
	return image.Rect(int(clip.X*x), int(clip.Y*y), int(math.Ceil((clip.X+clip.Width)*x)), int(math.Ceil((clip.Y+clip.Height)*y))).Intersect(src.Bounds())
}

func sampleImage(src image.Image, area image.Rectangle, w, h int) *image.Gray {
	out := image.NewGray(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(out, out.Bounds(), src, area, draw.Src, nil)
	return out
}

func cropOCR(ctx context.Context, src image.Image, g geometry, b box, zoom float64, key string, options ...string) []word {
	area := rasterBounds(src, g, b)
	if area.Empty() {
		return nil
	}
	w, h := max(1, int(float64(area.Dx())*zoom)), max(1, int(float64(area.Dy())*zoom))
	words := ocr(ctx, sampleImage(src, area, w, h), "11", options...)
	xScale := g.width / float64(src.Bounds().Dx()) / zoom
	yScale := g.height / float64(src.Bounds().Dy()) / zoom
	for i := range words {
		b := &words[i].box
		b.X, b.Y = (b.X+float64(area.Min.X)*zoom)*xScale, (b.Y+float64(area.Min.Y)*zoom)*yScale
		b.Width, b.Height = b.Width*xScale, b.Height*yScale
		words[i].line = key + words[i].line
	}
	return words
}

func dimensionOCR(ctx context.Context, src image.Image, g geometry, rows []cabinetRow, native []word) []word {
	if len(rows) == 0 {
		return nil
	}
	top := g.height
	for _, row := range rows {
		top = min(top, row.box.Y)
	}
	// Dimension strings normally sit just outside the corresponding view.
	// More than one candidate datum line can occur on the same sheet.
	var evidence []word
	for i, line := range dimensionBands(g, top) {
		y := line.a.Y
		left, right := min(line.a.X, line.b.X), max(line.a.X, line.b.X)
		band := box{X: max(0, left), Y: max(0, y-47), Width: right - left, Height: 56}
		evidence = append(evidence, cropOCR(ctx, src, g, band, 1.75, fmt.Sprintf("dim-%d-", i), "-c", "tessedit_char_whitelist=0123456789")...)
		if checkedScale(g, append(native[:len(native):len(native)], evidence...)) != nil {
			break
		}
	}
	return evidence
}

func dimensionBands(g geometry, top float64) []segment {
	type datum struct {
		line  segment
		score float64
	}
	var bands []datum
	for _, line := range g.axes {
		y := (line.a.Y + line.b.Y) / 2
		length := math.Abs(line.a.X - line.b.X)
		if math.Abs(line.a.Y-line.b.Y) > .15 || length < g.width*.13 || y < top-g.height*.35 || y > top+g.height*.07 {
			continue
		}
		bands = append(bands, datum{line, length})
	}
	sort.SliceStable(bands, func(i, j int) bool { return bands[i].score > bands[j].score })
	out := []segment{}
	for _, b := range bands {
		close := false
		for _, earlier := range out {
			close = close || math.Abs(earlier.a.Y-b.line.a.Y) < 19
		}
		if !close {
			out = append(out, b.line)
		}
		if len(out) == 4 {
			break
		}
	}
	return out
}

var scalePattern = regexp.MustCompile(`^1\s*:\s*([0-9]{2,4})$`)
var dimensionPattern = regexp.MustCompile(`^[1-9][0-9]{2,4}$`)

func nominalScale(words []word) float64 {
	for _, w := range words {
		if m := scalePattern.FindStringSubmatch(w.text); len(m) > 0 {
			n, _ := strconv.Atoi(m[1])
			return float64(n) * .0254 / 72
		}
	}
	return 0
}

func checkedScale(g geometry, words []word) *c.KickoffDrawingScale {
	nominal := nominalScale(words)
	if nominal == 0 {
		return nil
	}
	var values []float64
	var locations []float64
	for _, w := range words {
		if !dimensionPattern.MatchString(w.text) {
			continue
		}
		length, _ := strconv.Atoi(w.text)
		x, y := w.box.X+w.box.Width/2, w.box.Y+w.box.Height/2
		target := float64(length) / 1000 / nominal
		left, right := math.Inf(-1), math.Inf(1)
		for _, a := range g.axes {
			if math.Abs(a.a.X-a.b.X) > .15 || math.Abs(a.a.Y-a.b.Y) < 14 || y < min(a.a.Y, a.b.Y)-12 || y > max(a.a.Y, a.b.Y)+12 {
				continue
			}
			xx := a.a.X
			if math.Abs(xx-(x-target/2)) < min(.2*target, math.Abs(left-(x-target/2))) {
				left = xx
			}
			if math.Abs(xx-(x+target/2)) < min(.2*target, math.Abs(right-(x+target/2))) {
				right = xx
			}
		}
		if delta := right - left; math.Abs(delta/target-1) < .025 {
			duplicate := false
			for _, px := range locations {
				duplicate = duplicate || math.Abs(px-x) < 12
			}
			if !duplicate {
				locations = append(locations, x)
				values = append(values, float64(length)/1000/delta)
			}
		}
	}
	if len(values) < 2 {
		return nil
	}
	sort.Float64s(values)
	return &c.KickoffDrawingScale{Basis: "dimensions", MetersPerPoint: values[len(values)/2]}
}

var labelPattern = regexp.MustCompile(`(?i)^[a-z]{0,4}[0-9]{1,4}(?:[-_.][a-z0-9]{1,6})?$`)

// CAD prints often put the building plan in a distinct gray underlay and draw
// later mechanical work in black over it. Use the dominant gray only if it
// represents a substantial ink peak; a typical monochrome drawing stays intact.
func planUnderlay(src image.Image) *image.Gray {
	gray, ok := src.(*image.Gray)
	if !ok {
		return nil
	}
	var frequencies [256]int
	for y := 0; y < gray.Bounds().Dy(); y += 3 {
		for x := 0; x < gray.Bounds().Dx(); x += 3 {
			frequencies[gray.GrayAt(x, y).Y]++
		}
	}
	ink, peak := 0, 0
	for v, count := range frequencies[:236] {
		ink += count
		if v >= 100 && v <= 205 && (peak == 0 || count > frequencies[peak]) {
			peak = v
		}
	}
	if peak == 0 || frequencies[peak]*9 < ink || frequencies[peak] < 200 {
		return nil
	}
	out := image.NewGray(gray.Bounds())
	for i, p := range gray.Pix {
		v := int(p)
		if v < peak-29 {
			out.Pix[i] = 255
		} else {
			out.Pix[i] = uint8(min(255, max(0, (v-peak+6)*3)))
		}
	}
	return out
}

func cabinetLabels(ctx context.Context, src image.Image, g geometry, rooms [][]cabinetRow) map[box]string {
	labelByBox := map[box]string{}
	for _, room := range rooms {
		var racks []box
		for _, row := range room {
			racks = append(racks, row.racks...)
		}
		readCabinetLabels(ctx, src, g, racks, labelByBox)
	}
	return labelByBox
}

func readCabinetLabels(ctx context.Context, src image.Image, g geometry, racks []box, labelByBox map[box]string) {
	const cols, stepX, stepY, batchSize = 14, 106, 52, 280
	for offset := 0; offset < len(racks) && ctx.Err() == nil; offset += batchSize {
		batch := racks[offset:min(offset+batchSize, len(racks))]
		sheet := image.NewGray(image.Rect(0, 0, cols*stepX, ((len(batch)+cols-1)/cols)*stepY))
		for i := range sheet.Pix {
			sheet.Pix[i] = 255
		}
		for i, b := range batch {
			clip := rasterBounds(src, g, box{X: b.X + b.Width*.09, Y: b.Y + b.Height*.11, Width: b.Width * .82, Height: b.Height * .78})
			if clip.Empty() {
				continue
			}
			scale := min(2.0, 88/float64(clip.Dx()), 42/float64(clip.Dy()))
			crop := sampleImage(src, clip, max(1, int(float64(clip.Dx())*scale)), max(1, int(float64(clip.Dy())*scale)))
			x0, y0 := (i%cols)*stepX+(stepX-crop.Bounds().Dx())/2, (i/cols)*stepY+(stepY-crop.Bounds().Dy())/2
			for y := range crop.Bounds().Dy() {
				from, to := y*crop.Stride, (y+y0)*sheet.Stride+x0
				copy(sheet.Pix[to:to+crop.Bounds().Dx()], crop.Pix[from:from+crop.Bounds().Dx()])
			}
		}
		confidence := map[int]float64{}
		for _, word := range ocr(ctx, sheet, "11", "-c", "load_system_dawg=0", "-c", "load_freq_dawg=0", "-c", "tessedit_char_whitelist=0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ-_.") {
			start, end := int(word.box.X)/stepX, int(word.box.X+word.box.Width-1)/stepX
			index := int(word.box.Y+word.box.Height/2)/stepY*cols + start
			if index >= 0 && index < len(batch) && start == end && word.confidence >= 54 && word.confidence > confidence[index] && labelPattern.MatchString(word.text) {
				labelByBox[batch[index]] = strings.ToUpper(word.text)
				confidence[index] = word.confidence
			}
		}
	}
}

func roomText(ctx context.Context, src image.Image, g geometry, rooms [][]cabinetRow) []word {
	var words []word
	for i, rows := range rooms {
		b := regionBox(rows)
		// Sparse annotations are cheaper and more legible per region than OCR
		// over the complete construction sheet. Leave space for room tags.
		b.X -= 12
		b.Y -= 20
		b.Width += 24
		b.Height += 40
		words = append(words, cropOCR(ctx, src, g, b, 1, fmt.Sprintf("room-%d-", i))...)
	}
	return words
}

func regionBox(rows []cabinetRow) box {
	b := rows[0].box
	for _, row := range rows[1:] {
		b = union(b, row.box)
	}
	return b
}

var roomPattern = regexp.MustCompile(`(?i)\b(?:data\s*hall|server\s*room|equipment\s*room|computer\s*room)[\s:#-]*[a-z]{0,3}[0-9]+(?:[.-][0-9]+)?\b`)

func drawingRooms(n int, groups [][]cabinetRow, words []word, labels map[box]string) []c.KickoffDrawingRoom {
	sort.SliceStable(groups, func(i, j int) bool {
		a, b := regionBox(groups[i]), regionBox(groups[j])
		if math.Abs(a.Y-b.Y) > .25 {
			return a.Y < b.Y
		}
		return a.X < b.X
	})
	allEvidence := evidence(n, words)
	rooms := make([]c.KickoffDrawingRoom, 0, len(groups))
	for i, rows := range groups {
		region := regionBox(rows)
		key := fmt.Sprintf("p%d-area-%d", n, i+1)
		name := fmt.Sprintf("Area %d", i+1)
		for _, e := range allEvidence {
			if near(region, e.Box, 5) {
				if match := roomPattern.FindString(e.Text); match != "" {
					name = strings.Join(strings.Fields(match), " ")
					break
				}
			}
		}
		sort.SliceStable(rows, func(i, j int) bool {
			_, _, a, _ := along(rows[i].box, rows[i].axis)
			_, _, b, _ := along(rows[j].box, rows[j].axis)
			return a < b
		})
		out := c.KickoffDrawingRoom{Key: key, Name: name, Box: region, RowAxis: c.KickoffDrawingRoomRowAxis(rows[0].axis), Rows: []c.KickoffDrawingRow{}}
		for ri, row := range rows {
			r := c.KickoffDrawingRow{Key: fmt.Sprintf("R%02d", ri+1), Racks: []c.KickoffDrawingRack{}}
			for si, b := range row.racks {
				cabinet := c.KickoffDrawingRack{Key: fmt.Sprintf("%s-%03d", r.Key, si+1), Box: b}
				if label := labels[b]; label != "" {
					cabinet.Label = &label
				}
				r.Racks = append(r.Racks, cabinet)
			}
			out.Rows = append(out.Rows, r)
		}
		rooms = append(rooms, out)
	}
	return rooms
}

func evidence(page int, words []word) []Evidence {
	var out []Evidence
	indices := map[string]int{}
	for _, w := range words {
		if i, ok := indices[w.line]; ok {
			out[i].Text += " " + w.text
			out[i].Box = union(out[i].Box, w.box)
		} else {
			indices[w.line] = len(out)
			out = append(out, Evidence{ID: fmt.Sprintf("p%d-text-%d", page, len(out)+1), Text: w.text, Box: w.box})
		}
	}
	return out
}

func near(a, b box, margin float64) bool {
	x, y := b.X+b.Width/2, b.Y+b.Height/2
	return x >= a.X-margin && x <= a.X+a.Width+margin && y >= a.Y-margin && y <= a.Y+a.Height+margin
}
