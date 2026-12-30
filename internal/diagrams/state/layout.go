package state

import (
	"math"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/internal/graph"
	"github.com/imuxin/pele-go/scene"
)

const (
	regionClass    = "state-region"
	noteGroupClass = "state-note-group"
)

type layoutPlan struct {
	graph       graph.Graph
	ids         map[*state]string
	regionIDs   map[*region]string
	regionSets  [][]string
	noteGroups  map[*state]string
	verticalBar map[string]bool
	textPaint   map[string]string
}

func (d *diagram) Layout(opts scene.Options) (scene.Drawing, error) {
	plan := layoutPlan{
		graph: graph.Graph{
			Direction: d.root.direction, Markdown: true,
			WrappingWidth: d.wrappingWidth,
		},
		ids:       make(map[*state]string, len(d.states)),
		regionIDs: make(map[*region]string), noteGroups: make(map[*state]string),
		verticalBar: make(map[string]bool), textPaint: make(map[string]string),
	}
	if d.document {
		plan.graph.Style = graph.StateDocument
	}
	plan.compile(d)
	out, err := plan.graph.Layout(opts)
	if err != nil {
		return scene.Drawing{}, err
	}
	out.Title, out.Description = d.title, d.description
	plan.decorate(&out)
	return out, nil
}

func (p *layoutPlan) compile(d *diagram) {
	used := make(map[*region]bool)
	for i, s := range d.states {
		p.ids[s] = "state:" + strconv.Itoa(i)
		used[s.parent] = true
	}
	for _, s := range d.states {
		if s.body != nil {
			p.addRegions(s, used)
		}
	}
	for _, n := range d.notes {
		if p.noteGroups[n.target] != "" {
			continue
		}
		id := "notes:" + p.ids[n.target]
		parent := n.target.parent.scope
		direction := "LR"
		if horizontal(parent.direction) {
			direction = "TB"
		}
		p.graph.Groups = append(p.graph.Groups, graph.Group{
			ID: id, Parent: p.regionParent(n.target.parent), Direction: direction,
			Style: scene.Style{Fill: "none", Stroke: "none", Class: noteGroupClass},
		})
		p.noteGroups[n.target] = id
	}
	// Start nodes seed the graph's ordering even when a declaration appears first.
	for _, starts := range []bool{true, false} {
		for _, s := range d.states {
			if (s.kind == "start") == starts {
				p.addState(s)
			}
		}
	}
	for i, t := range d.transitions {
		p.graph.Edges = append(p.graph.Edges, graph.Edge{
			From: p.ids[t.from], To: p.ids[t.to], End: "arrow", Label: t.label,
			Style: scene.Style{ID: "transition-" + strconv.Itoa(i), Class: "state-transition"},
		})
	}
	for i, n := range d.notes {
		p.addNote(n, i)
	}
}

func (p *layoutPlan) addRegions(s *state, used map[*region]bool) {
	if len(s.body.regions) < 2 {
		return
	}
	var regions []*region
	for _, r := range s.body.regions {
		if used[r] {
			regions = append(regions, r)
		}
	}
	if len(regions) < 2 {
		return
	}
	ids := make([]string, 0, len(regions))
	for i, r := range regions {
		id := "region:" + p.ids[s] + ":" + strconv.Itoa(i)
		p.regionIDs[r] = id
		ids = append(ids, id)
		p.graph.Groups = append(p.graph.Groups, graph.Group{
			ID: id, Parent: p.ids[s], Direction: s.body.direction,
			Style: scene.Style{Fill: "none", Stroke: "none", Class: regionClass},
		})
	}
	p.regionSets = append(p.regionSets, ids)
}

func (p *layoutPlan) regionParent(r *region) string {
	if id := p.regionIDs[r]; id != "" {
		return id
	}
	return p.ids[r.scope.owner]
}

func (p *layoutPlan) addState(s *state) {
	id := p.ids[s]
	parent := p.regionParent(s.parent)
	if aside := p.noteGroups[s]; aside != "" {
		parent = aside
	}
	style := s.paint.style
	style.ID, style.Href, style.Tooltip = s.id, s.link.url, s.link.tooltip
	if style.Href != "" {
		style.Target = "_blank"
	}
	if s.paint.text != "" {
		p.textPaint[s.id] = s.paint.text
	}
	name := s.id
	if len(s.labels) != 0 {
		name = s.labels[0]
	}
	if s.body != nil {
		style.Class = strings.Join(append([]string{"state-composite"}, s.classes...), " ")
		p.graph.Groups = append(p.graph.Groups, graph.Group{
			ID: id, Label: name, Parent: parent, Direction: s.body.direction, Style: style,
		})
		return
	}
	shape, class := "rounded", "state-node"
	if s.kind != "" {
		shape, class = s.kind, "state-"+s.kind
		if s.kind == "choice" && p.graph.Style == graph.StateDocument {
			shape = "rounded"
			class += " state-node"
		} else if s.kind != "note" {
			name = ""
		}
	}
	if s.kind == "end" {
		shape = "final"
		if p.graph.Style == graph.StateDocument && style.Stroke == "" {
			style.Stroke = "fg"
			style.Width = 1.5
		}
	}
	if (s.kind == "fork" || s.kind == "join") && horizontal(s.parent.scope.direction) {
		// The point reserves the ports across the width of a vertical bar.
		shape = "point"
		p.verticalBar[s.id] = true
	}
	style.Class = strings.Join(append([]string{class}, s.classes...), " ")
	n := graph.Node{ID: id, Label: name, Group: parent, Shape: shape, Style: style}
	for i := 1; i < len(s.labels); i++ {
		n.Lines = append(n.Lines, s.labels[i])
	}
	p.graph.Nodes = append(p.graph.Nodes, n)
}

func (p *layoutPlan) addNote(n note, index int) {
	target := p.ids[n.target]
	id := "note:" + strconv.Itoa(index)
	p.graph.Nodes = append(p.graph.Nodes, graph.Node{
		ID: id, Label: n.label, Shape: "note", Group: p.noteGroups[n.target],
		Style: scene.Style{ID: n.target.id + "-note-" + strconv.Itoa(index+1), Class: "state-note"},
	})
	from, to := target, id
	if n.left {
		from, to = to, from
	}
	p.graph.Edges = append(p.graph.Edges, graph.Edge{
		From: from, To: to, Style: scene.Style{Class: "state-note-edge", Dash: []float64{4, 4}},
	})
}

func (p *layoutPlan) decorate(d *scene.Drawing) {
	regions := make(map[string]scene.Element)
	items := d.Elements[:0]
	var textColor string
	frames := 0
	minY, maxY := 0.0, d.Height
	for _, e := range d.Elements {
		switch {
		case e.Style.Class == regionClass:
			regions[e.Style.ID] = e
			continue
		case e.Style.Class == noteGroupClass:
			continue
		case p.graph.Style == graph.StateDocument && e.Kind == "rect" && hasClass(e.Style.Class, "state-node"):
			e.R = 6
		case e.Kind == "rect" && hasClass(e.Style.Class, "state-composite"):
			if p.graph.Style != graph.StateDocument {
				e.R = 8
			}
			frames++
		case e.Kind == "ellipse" && p.verticalBar[e.Style.ID]:
			e.Kind, e.X, e.Y, e.W, e.H = "rect", e.X-6, e.Y-19, 12, 38
			minY = min(minY, e.Y-e.Style.Width/2)
			maxY = max(maxY, e.Y+e.H+e.Style.Width/2)
		}
		if e.Style.ID != "" {
			textColor = p.textPaint[e.Style.ID]
		}
		if e.Kind == "text" && textColor != "" && hasClass(e.Style.Class, "state-node") {
			e.Style.Fill = textColor
		}
		items = append(items, e)
	}
	d.Elements = items
	if len(p.regionSets) > 0 {
		var dividers scene.Drawing
		for _, ids := range p.regionSets {
			for i := 1; i < len(ids); i++ {
				drawDivider(&dividers, regions[ids[i-1]], regions[ids[i]])
			}
		}
		d.Elements = make([]scene.Element, 0, len(items)+len(dividers.Elements))
		d.Elements = append(d.Elements, items[:frames]...)
		d.Elements = append(d.Elements, dividers.Elements...)
		d.Elements = append(d.Elements, items[frames:]...)
	}
	d.Height = math.Ceil(maxY - minY)
	if minY < 0 {
		for i := range d.Elements {
			e := &d.Elements[i]
			if len(e.Points) == 0 {
				e.Y -= minY
			}
			for j := range e.Points {
				e.Points[j].Y -= minY
			}
		}
	}
}

func drawDivider(d *scene.Drawing, a, b scene.Element) {
	left, right := max(a.X, b.X), min(a.X+a.W, b.X+b.W)
	top, bottom := max(a.Y, b.Y), min(a.Y+a.H, b.Y+b.H)
	style := scene.Style{Stroke: "border", Width: 1.4, Dash: []float64{4, 4}, Class: "state-divider"}
	if left-right >= top-bottom {
		x := (left + right) / 2
		d.Polyline([]scene.Point{{X: x, Y: min(a.Y, b.Y)}, {X: x, Y: max(a.Y+a.H, b.Y+b.H)}}, style)
	} else {
		y := (top + bottom) / 2
		d.Polyline([]scene.Point{{X: min(a.X, b.X), Y: y}, {X: max(a.X+a.W, b.X+b.W), Y: y}}, style)
	}
}

func horizontal(direction string) bool { return direction == "LR" || direction == "RL" }

func hasClass(classes, name string) bool {
	for class := range strings.FieldsSeq(classes) {
		if class == name {
			return true
		}
	}
	return false
}
