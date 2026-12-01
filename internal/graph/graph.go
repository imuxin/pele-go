// Package graph lays out directed diagrams with optional nested groups.
package graph

import (
	"fmt"
	"math"
	"strings"

	"github.com/imuxin/pele-go/scene"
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
type Edge struct {
	From, To, Label, Start, End string
	Style                       scene.Style
	StartLabel, EndLabel        string
	MinLen                      int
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
	return l.draw()
}

const (
	groupPad    = 24.0
	nodeGap     = 28.0
	maxRankSpan = 33
	// Every crossed boundary adds a route and a set of visible bends.
	maxGroupCrossings = 100_000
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

// The rank coordinate system uses u across the flow and v along it. Text and
// shape geometry stay upright in scene coordinates.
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
	laneSlot, laneEndpoint int
	frame
	shape        shape
	style        scene.Style
	title        textBlock
	note         string
	compartments []textBlock
	contentW     float64
	contentH     float64
}

type level struct {
	direction
	children, pieces []int
	width, height    float64
	inset, origin    scene.Point
}

type relation struct {
	style                scene.Style
	startLabel, endLabel textBlock
	start, end           marker
	pieces               []int
}

type piece struct {
	level, from, to int
	// A zero endpoint denotes a continuation across the current group's frame.
	points           []scene.Point
	label            textBlock
	labelAt          scene.Point
	fromRoom, toRoom scene.Point
	minLen           int
}

type layout struct {
	opts      scene.Options
	markdown  bool
	wrapWidth float64
	vertices  []vertex
	levels    []level // indexed by vertex ID, with the root at zero
	order     []int   // parent levels precede their children
	relations []relation
	pieces    []piece
	crossings int
	lanes     []lane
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
	for _, group := range g.Groups {
		id := ids[group.ID]
		l.vertices[id] = vertex{
			title: l.text(group.Label, opts.FontSize, 220),
			style: shapeStyle(group.Style, group.ID, "surface-alt", "border"),
		}
		if err := attach(id, group.Parent); err != nil {
			return nil, err
		}
	}
	for _, node := range g.Nodes {
		id := ids[node.ID]
		l.vertices[id] = l.measureNode(node)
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
		if err := l.addRelation(e, from, to); err != nil {
			return nil, err
		}
	}
	return l, nil
}

func (l *layout) addRelation(e Edge, a, b int) error {
	size := l.opts.FontSize * .875
	start, doubleStart := markerOf(e.Start)
	end, doubleEnd := markerOf(e.End)
	if doubleStart && end == noMarker {
		end = start
	}
	if doubleEnd && start == noMarker {
		start = end
	}
	r := relation{
		style: e.Style, start: start, end: end,
		startLabel: l.text(e.StartLabel, size, 120),
		endLabel:   l.text(e.EndLabel, size, 120),
	}
	add := func(parent, from, to int) int {
		id := len(l.pieces)
		l.pieces = append(l.pieces, piece{level: parent, from: from, to: to, minLen: min(maxRankSpan, max(1, e.MinLen))})
		l.levels[parent].pieces = append(l.levels[parent].pieces, id)
		return id
	}
	var incoming []int
	// Project each end up through the group tree until both are represented
	// in the same level. Each crossed group gets a local continuation.
	for l.vertices[a].parent != l.vertices[b].parent && a != b {
		if l.crossings == maxGroupCrossings {
			return fmt.Errorf("graph: edges cross more than %d group boundaries", maxGroupCrossings)
		}
		l.crossings++
		if l.vertices[a].depth >= l.vertices[b].depth {
			parent := l.vertices[a].parent
			r.pieces = append(r.pieces, add(parent, a, 0))
			a = parent
		} else {
			parent := l.vertices[b].parent
			incoming = append(incoming, add(parent, 0, b))
			b = parent
		}
	}
	labelPiece := -1
	if a != b || len(r.pieces)+len(incoming) == 0 {
		labelPiece = add(l.vertices[a].parent, a, b)
		r.pieces = append(r.pieces, labelPiece)
	}
	for i := len(incoming) - 1; i >= 0; i-- {
		r.pieces = append(r.pieces, incoming[i])
	}
	if labelPiece < 0 {
		labelPiece = r.pieces[len(r.pieces)/2]
	}
	l.pieces[labelPiece].label = l.text(e.Label, size, 180)
	l.pieces[r.pieces[0]].fromRoom = r.startLabel.endLabelRoom(r.start.reach())
	l.pieces[r.pieces[len(r.pieces)-1]].toRoom = r.endLabel.endLabelRoom(r.end.reach())
	l.relations = append(l.relations, r)
	return nil
}

func positive(value float64) bool {
	return value > 0 && !math.IsInf(value, 0)
}

func translated(p, offset scene.Point) scene.Point {
	return scene.Point{X: p.X + offset.X, Y: p.Y + offset.Y}
}
