package eventmodeling

import (
	"math"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

const (
	boxInsetX  = 12.0
	boxInsetY  = 10.0
	boxMin     = 96.0
	boxGap     = 16.0
	laneInset  = 12.0
	laneGap    = 8.0
	cardGap    = 8.0
	stagger    = 80.0
	dataGap    = 6.0
	naturalFit = 4000.0
)

type rect struct{ x, y, w, h float64 }

func (r rect) bottom() float64 { return r.y + r.h }
func (r rect) right() float64  { return r.x + r.w }
func (r rect) midY() float64   { return r.y + r.h/2 }

type placedFrame struct {
	rect
	name, data label
}

type band struct {
	rect
	name label
}

func (m model) Layout(opts scene.Options) (scene.Drawing, error) {
	opts = layoutOptions(opts)
	d := m.drawAcross(opts)
	if opts.MaxWidth > 0 && opts.MaxWidth < 640 && d.Width > opts.MaxWidth {
		if down := m.drawDown(opts); down.Width < d.Width {
			d = down
		}
	}
	return d, nil
}

func (m model) drawAcross(opts scene.Options) scene.Drawing {
	pad := opts.Padding
	small := max(1, math.Round(opts.FontSize*.8125))
	nameSize := max(1, math.Round(opts.FontSize*.875))
	dataSize := max(1, math.Round(opts.FontSize*.75))
	title := fitLabel(opts, m.title, opts.FontSize, naturalFit)
	d, top := m.startDrawing(pad, title)
	bands := make([]band, len(m.lanes))
	var labelColumn float64
	for i, l := range m.lanes {
		bands[i].name = fitLabel(opts, l.label, small, naturalFit)
		labelColumn = max(labelColumn, bands[i].name.w)
	}
	labelColumn += 2 * laneInset
	placed := make([]placedFrame, len(m.frames))
	laneRight := make([]float64, len(m.lanes))
	payloadLabels := make(map[string]label)
	var contentRight float64
	for i, f := range m.frames {
		name := fitLabel(opts, f.name, nameSize, naturalFit)
		data, ok := payloadLabels[f.data]
		if !ok {
			data = fitLiteral(opts, f.data, dataSize, naturalFit, 48)
			payloadLabels[f.data] = data
		}
		item := placedFrame{rect: rect{w: max(boxMin, max(name.w, data.w)+2*boxInsetX), h: frameHeight(name, data)}, name: name, data: data}
		if i > 0 {
			p := placed[i-1]
			item.x = max(laneRight[f.lane]+boxGap, p.x+max(p.w/2, p.w-stagger))
		}
		laneRight[f.lane] = item.right()
		contentRight = max(contentRight, item.right())
		bands[f.lane].h = max(bands[f.lane].h, item.h)
		placed[i] = item
	}
	var width float64
	bottom := top
	if len(bands) > 0 {
		width = labelColumn + contentRight + laneInset
		for i := range bands {
			b := &bands[i]
			b.x, b.y, b.w = pad, bottom, width
			b.h = max(b.h, b.name.h) + 2*laneInset
			d.Rect(b.x, b.y, b.w, b.h, 5, scene.Style{Class: "pele-cluster pele-em-lane", ID: m.lanes[i].label, Fill: "surface", Stroke: "none"})
			b.name.draw(&d, b.x+laneInset, b.y, b.h, "start", scene.Style{Class: "pele-cluster-label", Fill: "muted"})
			bottom = b.bottom() + laneGap
		}
		bottom -= laneGap
	}
	for i, f := range m.frames {
		p := &placed[i]
		b := bands[f.lane]
		p.x += pad + labelColumn
		p.y = b.y + (b.h-p.h)/2
	}
	for _, r := range m.relations {
		if r.source != r.target {
			s, t := placed[r.source], placed[r.target]
			drawRelation(&d, m.relationID(r), acrossRoute(s.rect, t.rect, m.frames[r.source].lane == m.frames[r.target].lane))
		}
	}
	for i, p := range placed {
		drawFrame(&d, m.frames[i], p, 0)
	}
	if notesW, notesBottom := m.drawAnnotations(&d, opts, pad, bottom, 0, naturalFit, small); notesW > 0 {
		width, bottom = max(width, notesW), notesBottom
	}
	finishDrawing(&d, pad, width, bottom, title)
	return d
}

func (m model) startDrawing(pad float64, title label) (scene.Drawing, float64) {
	d := scene.Drawing{Title: m.accTitle, Description: m.description}
	if d.Title == "" {
		d.Title = m.title
	}
	top := pad
	if title.h > 0 {
		top += title.h + 12
	}
	return d, top
}

func finishDrawing(d *scene.Drawing, pad, width, bottom float64, title label) {
	d.Width = math.Ceil(max(width, title.w) + 2*pad)
	d.Height = math.Ceil(bottom + pad)
	title.draw(d, d.Width/2, pad, title.h, "middle", scene.Style{Class: "pele-title"})
}

func frameHeight(name, data label) float64 {
	h := 2*boxInsetY + name.h
	if data.h > 0 {
		h += dataGap + data.h
	}
	return h
}

func drawFrame(d *scene.Drawing, f frame, p placedFrame, idSize float64) {
	class := "pele-node pele-em-" + string(f.kind)
	if f.reset {
		class += " pele-em-reset"
	}
	stroke, width := "border", 1.0
	switch f.kind {
	case command:
		stroke, width = "series-1", 2
	case event:
		stroke, width = "series-2", 2
	case readModel:
		stroke, width = "series-3", 2
	case processor:
		stroke, width = "series-7", 2
	}
	d.Rect(p.x, p.y, p.w, p.h, 5, scene.Style{Class: class, ID: f.id, Fill: "bg", Stroke: stroke, Width: width})
	anchor, x := "middle", p.x+p.w/2
	if idSize > 0 {
		anchor, x = "start", p.x+boxInsetX
		d.Label(p.right()-boxInsetX, p.y+boxInsetY+idSize, f.id, idSize, "end", scene.Style{Class: "pele-em-frame", Fill: "muted"})
	}
	p.name.draw(d, x, p.y+boxInsetY, p.name.h, anchor, scene.Style{Class: "pele-label"})
	p.data.draw(d, p.x+boxInsetX, p.y+boxInsetY+p.name.h+dataGap, p.data.h, "start", scene.Style{Class: "pele-em-data"})
}

func acrossRoute(s, t rect, sameLane bool) []scene.Point {
	if sameLane {
		return []scene.Point{{X: s.right(), Y: s.midY()}, {X: t.x, Y: t.midY()}}
	}
	startY, endY := s.bottom(), t.y
	if t.y < s.y {
		startY, endY = s.y, t.bottom()
	}
	left, right := max(s.x, t.x), min(s.right(), t.right())
	if right-left >= 16 {
		x := (left + right) / 2
		return []scene.Point{{X: x, Y: startY}, {X: x, Y: endY}}
	}
	mid := (startY + endY) / 2
	sx, tx := s.right()-min(24, s.w/4), t.x+min(24, t.w/4)
	return []scene.Point{{X: sx, Y: startY}, {X: sx, Y: mid}, {X: tx, Y: mid}, {X: tx, Y: endY}}
}

func (m model) relationID(r relation) string {
	return m.frames[r.source].id + "-" + m.frames[r.target].id
}

func drawRelation(d *scene.Drawing, id string, points []scene.Point) {
	last := len(points) - 1
	from, tip := points[last-1], points[last]
	dx, dy := tip.X-from.X, tip.Y-from.Y
	length := math.Hypot(dx, dy)
	if length == 0 {
		d.Polyline(points, scene.Style{Class: "pele-edge", ID: id, Stroke: "line"})
		return
	}
	dx, dy = dx/length, dy/length
	reach := min(8, length)
	base := scene.Point{X: tip.X - reach*dx, Y: tip.Y - reach*dy}
	points[last] = base
	d.Polyline(points, scene.Style{Class: "pele-edge", ID: id, Stroke: "line"})
	d.Polygon([]scene.Point{tip, {X: base.X - 4*dy, Y: base.Y + 4*dx}, {X: base.X + 4*dy, Y: base.Y - 4*dx}},
		scene.Style{Class: "pele-marker", ID: id + "-arrow", Fill: "line", Stroke: "none"})
}

func (m model) drawAnnotations(d *scene.Drawing, opts scene.Options, x, bottom, minW, room, size float64) (float64, float64) {
	if len(m.notes)+len(m.specifications) == 0 {
		return 0, bottom
	}
	names := make(map[string]string, len(m.frames))
	for _, f := range m.frames {
		names[f.id] = f.name
	}
	var width float64
	if len(m.frames) > 0 {
		bottom += cardGap
	}
	draw := func(kind, heading, id, raw string) {
		heading += " · " + id
		if name := names[id]; name != "" {
			heading += " " + name
		}
		title := fitLabel(opts, heading, size, room)
		body := fitLiteral(opts, raw, size, room, 80)
		w := max(minW, max(title.w, body.w)+2*boxInsetX)
		h := 2*boxInsetY + title.h + body.h
		d.Rect(x, bottom, w, h, 5, scene.Style{Class: "pele-em-" + kind, ID: id, Fill: "bg", Stroke: "border"})
		title.draw(d, x+boxInsetX, bottom+boxInsetY, title.h, "start", scene.Style{Class: "pele-em-card-title"})
		body.draw(d, x+boxInsetX, bottom+boxInsetY+title.h, body.h, "start", scene.Style{Class: "pele-em-card-text"})
		bottom += h + cardGap
		width = max(width, w)
	}
	for _, n := range m.notes {
		draw("note", "Note", n.frame, n.text)
	}
	for _, s := range m.specifications {
		rows := []string{"Given  " + strings.Join(s.given, ", ")}
		if len(s.when) > 0 {
			rows = append(rows, "When  "+strings.Join(s.when, ", "))
		}
		rows = append(rows, "Then  "+strings.Join(s.then, ", "))
		draw("specification", "Given / When / Then", s.frame, strings.Join(rows, "\n"))
	}
	return width, bottom - cardGap
}
