// Package graph lays out directed diagrams with optional nested groups.
package graph

import (
	"fmt"
	"math"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

// DocumentStyle selects page typography and family-specific ranking.
// The zero value keeps the standalone renderer's layout.
type DocumentStyle uint8

const (
	StateDocument DocumentStyle = iota + 1
	FlowDocument
	ClassDocument
	EntityDocument
)

// Graph is a reusable, ordered diagram model. Swimlane makes each top-level
// group a lane running the length of the graph in Direction.
type Graph struct {
	Direction     string
	Nodes         []Node
	Edges         []Edge
	Groups        []Group
	Swimlane      bool
	Markdown      bool
	WrappingWidth float64
	Style         DocumentStyle
}

// Node is a labeled shape. Lines forms the first compartment below the label.
// Each entry in Compartments adds a section with its own divider. Note adds
// an internal link to the title independently of the shape's click target.
type Node struct {
	ID, Label, Shape, Group, Href string
	Lines                         []string
	Style                         scene.Style
	Compartments                  [][]string
	Note                          string
	LiteralCompartments           bool
}

// Edge joins two node or group IDs. Start and End specify independent endpoint
// markers. The zero value is a plain line. Marker names include arrow, open,
// double, cross, circle, extension, composition, aggregation, only_one,
// zero_or_one, one_or_more and zero_or_more.
// MinLen requests extra rank spacing, from one by default up to 33 ranks.
// Curve optionally overrides the theme's default edge routing style (for example
// "smooth", "orthogonal", "step", "stepBefore", "stepAfter", "linear", or
// Mermaid curve names such as "basis", "cardinal", "monotoneX").
type Edge struct {
	From, To, Label, Start, End string
	Style                       scene.Style
	StartLabel, EndLabel        string
	MinLen                      int
	Curve                       string
}

// Group is a framed subgraph. Its direction inherits the enclosing direction
// when omitted. Parent names the enclosing group, if any.
type Group struct {
	ID, Label, Parent, Direction string
	Style                        scene.Style
}

var _ scene.Model = Graph{}

// Layout returns new geometry for the graph. The model and its styles are safe
// to reuse in concurrent layouts with independent options.
func (g Graph) Layout(opts scene.Options) (scene.Drawing, error) {
	l, err := newLayout(g, opts)
	if err != nil {
		return scene.Drawing{}, err
	}
	l.place()
	if g.Style == FlowDocument {
		l.joinFlowInputs()
	}
	return l.draw()
}

const (
	defaultNodeSep    = 40.0
	defaultEdgeSep    = 16.0
	defaultRankSep    = 48.0
	defaultPortSep    = 20.0
	tintedGroupPad    = 20.0
	headerGroupPad    = 18.0
	maxRankSpan       = 33
	maxGroupCrossings = 100_000
	labelPad          = 5.0
)

type frame struct {
	x, y, w, h float64
}

func (b frame) center() scene.Point {
	return scene.Point{X: b.x + b.w/2, Y: b.y + b.h/2}
}

type direction struct {
	horizontal, reverse bool
}

func directionOf(name string, inherited direction) direction {
	switch strings.ToUpper(strings.TrimSpace(name)) {
	case "TD", "TB":
		return direction{}
	case "BT":
		return direction{reverse: true}
	case "LR":
		return direction{horizontal: true}
	case "RL":
		return direction{horizontal: true, reverse: true}
	default:
		return inherited
	}
}

func hasExplicitDirection(name string) bool {
	switch strings.ToUpper(strings.TrimSpace(name)) {
	case "TD", "TB", "BT", "LR", "RL":
		return true
	default:
		return false
	}
}

func (d direction) size(w, h float64) (u, v float64) {
	if d.horizontal {
		return h, w
	}
	return w, h
}

func (d direction) point(u, v, length float64) scene.Point {
	if d.reverse {
		v = length - v
	}
	if d.horizontal {
		return scene.Point{X: v, Y: u}
	}
	return scene.Point{X: u, Y: v}
}

type vertex struct {
	parent, depth          int
	seq                    int
	laneSlot, laneEndpoint int
	frame
	shape        shape
	style        scene.Style
	hasDir       bool
	dir          direction
	title        textBlock
	note         string
	compartments []textBlock
	contentW     float64
	contentH     float64
	headerH      float64
	padX         float64
	padTop       float64
	padBottom    float64
}

type level struct {
	direction
	children      []int
	width, height float64
}

type relation struct {
	from, to             int
	style                scene.Style
	label                textBlock
	startLabel, endLabel textBlock
	start, end           marker
	minLen               int
	curve                curveStyle
	explicitCurve        bool
	route                []float64 // x, y, axis triples
	labelAt              scene.Point
	loop                 bool
}

type layout struct {
	opts      scene.Options
	markdown  bool
	style     DocumentStyle
	wrapWidth float64
	vertices  []vertex
	levels    []level // indexed by vertex ID, with the root at zero
	order     []int   // parent levels precede their children
	relations []relation
	crossings int
	lanes     []lane
	width     float64
	height    float64
}

func newLayout(g Graph, opts scene.Options) (*layout, error) {
	if !positive(opts.FontSize) {
		opts.FontSize = 16
	}
	if !positive(opts.Padding) {
		opts.Padding = 12
	}
	if !positive(opts.MaxWidth) {
		opts.MaxWidth = 0
	}
	l := &layout{
		opts:      opts,
		markdown:  g.Markdown,
		style:     g.Style,
		wrapWidth: g.WrappingWidth,
		vertices:  make([]vertex, 1+len(g.Groups)+len(g.Nodes)),
		levels:    make([]level, 1+len(g.Groups)),
		order:     []int{0},
	}
	ids := make(map[string]int, len(g.Groups)+len(g.Nodes))
	addID := func(id string, index int) error {
		if id == "" {
			return fmt.Errorf("graph: node or group ID is empty")
		}
		if _, exists := ids[id]; exists {
			return fmt.Errorf("graph: duplicate node or group ID %q", id)
		}
		ids[id] = index
		return nil
	}
	for i, group := range g.Groups {
		if err := addID(group.ID, i+1); err != nil {
			return nil, err
		}
	}
	for i, node := range g.Nodes {
		if err := addID(node.ID, len(l.levels)+i); err != nil {
			return nil, err
		}
	}
	attach := func(id int, name string) error {
		parent := ids[name]
		if name != "" && (parent == 0 || parent >= len(l.levels)) {
			return fmt.Errorf("graph: unknown enclosing group %q", name)
		}
		l.vertices[id].parent = parent
		l.levels[parent].children = append(l.levels[parent].children, id)
		return nil
	}
	headerMode := opts.HeaderClusters()
	for i, group := range g.Groups {
		id := ids[group.ID]
		defaultFill := group.Style.Fill == ""
		fill := "surface-alt"
		if headerMode {
			fill = "bg"
		}
		style := shapeStyle(group.Style, group.ID, fill, "border")
		if defaultFill && !headerMode {
			style.FillTransparency = 0.5
		}
		titleSize := opts.FontSize
		if l.style != 0 {
			titleSize = math.Round(titleSize * .9)
		}
		title := l.text(group.Label, titleSize, 220)
		padX, padTop, padBottom, headerH := clusterPadding(title, headerMode)
		if l.style != 0 && headerMode && title.h > 0 {
			headerH = max(28, title.h+12)
			padX, padTop, padBottom = 16, headerH+16, 16
		}
		l.vertices[id] = vertex{
			seq:       len(g.Nodes) + i,
			title:     title,
			style:     style,
			hasDir:    hasExplicitDirection(group.Direction),
			dir:       directionOf(group.Direction, direction{}),
			headerH:   headerH,
			padX:      padX,
			padTop:    padTop,
			padBottom: padBottom,
		}
		if err := attach(id, group.Parent); err != nil {
			return nil, err
		}
	}
	for i, node := range g.Nodes {
		id := ids[node.ID]
		v := l.measureNode(node)
		v.seq = i
		l.vertices[id] = v
		if err := attach(id, node.Group); err != nil {
			return nil, err
		}
	}
	l.levels[0].direction = directionOf(g.Direction, direction{})
	for i := 0; i < len(l.order); i++ {
		parent := l.order[i]
		for _, child := range l.levels[parent].children {
			l.vertices[child].depth = l.vertices[parent].depth + 1
			if child < len(l.levels) {
				name := g.Groups[child-1].Direction
				if g.Swimlane && parent == 0 {
					name = ""
					l.vertices[child].hasDir = false
				}
				l.levels[child].direction = directionOf(name, l.levels[parent].direction)
				l.order = append(l.order, child)
			}
		}
	}
	if len(l.order) != len(l.levels) {
		return nil, fmt.Errorf("graph: groups have cyclic parent relationships")
	}
	var laneEndpoints map[int]int
	if g.Swimlane {
		laneEndpoints = l.collectLanes(g.Edges, ids)
	}
	defaultStyle := opts.DefaultEdgeStyle()
	edgeFontSize := opts.FontSize * .875
	if l.style != 0 {
		edgeFontSize = math.Round(edgeFontSize)
	}
	for _, e := range g.Edges {
		from, to := ids[e.From], ids[e.To]
		if from == 0 || to == 0 {
			return nil, fmt.Errorf("graph: edge %q to %q refers to an unknown node or group", e.From, e.To)
		}
		if endpoint := laneEndpoints[from]; endpoint != 0 {
			from = endpoint
		}
		if endpoint := laneEndpoints[to]; endpoint != 0 {
			to = endpoint
		}
		if err := l.addRelation(e, from, to, edgeFontSize, defaultStyle); err != nil {
			return nil, err
		}
	}
	return l, nil
}

func clusterPadding(title textBlock, headerMode bool) (padX, padTop, padBottom, headerH float64) {
	if headerMode {
		padX, padBottom = headerGroupPad, headerGroupPad
		if title.h > 0 {
			headerH = title.h + 14
			padTop = headerH + 14
		} else {
			padTop = headerGroupPad
		}
		return padX, padTop, padBottom, headerH
	}
	padX, padBottom = tintedGroupPad, tintedGroupPad
	if title.h > 0 {
		padTop = title.h + 16
	} else {
		padTop = tintedGroupPad
	}
	return padX, padTop, padBottom, 0
}

func (l *layout) addRelation(e Edge, from, to int, size float64, defaultStyle string) error {
	// Count crossed group boundaries against the defensive budget.
	a, b := from, to
	for l.vertices[a].parent != l.vertices[b].parent && a != b {
		if l.crossings == maxGroupCrossings {
			return fmt.Errorf("graph: edges cross more than %d group boundaries", maxGroupCrossings)
		}
		l.crossings++
		if l.vertices[a].depth >= l.vertices[b].depth {
			a = l.vertices[a].parent
		} else {
			b = l.vertices[b].parent
		}
	}
	start, doubleStart := markerOf(e.Start)
	end, doubleEnd := markerOf(e.End)
	if doubleStart && end == noMarker {
		end = start
	}
	if doubleEnd && start == noMarker {
		start = end
	}
	_, explicit := parseCurveStyle(e.Curve)
	r := relation{
		from:          from,
		to:            to,
		style:         e.Style,
		label:         l.text(e.Label, size, 180),
		startLabel:    l.text(e.StartLabel, size, 120),
		endLabel:      l.text(e.EndLabel, size, 120),
		start:         start,
		end:           end,
		minLen:        min(maxRankSpan, max(1, e.MinLen)),
		curve:         resolveCurve(e.Curve, defaultStyle),
		explicitCurve: explicit,
		loop:          from == to,
	}
	r.label.boxed = l.style != 0
	l.relations = append(l.relations, r)
	return nil
}

func (l *layout) isGroup(id int) bool {
	return id > 0 && id < len(l.levels)
}

func (l *layout) vertexDirection(id int) direction {
	for cur := id; cur > 0; cur = l.vertices[cur].parent {
		if cur < len(l.levels) && l.vertices[cur].hasDir {
			return l.vertices[cur].dir
		}
	}
	return l.levels[0].direction
}

func positive(value float64) bool {
	return value > 0 && !math.IsInf(value, 0)
}

func translated(p, offset scene.Point) scene.Point {
	return scene.Point{X: p.X + offset.X, Y: p.Y + offset.Y}
}
