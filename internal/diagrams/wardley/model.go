package wardley

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type node struct {
	id, label, strategy                 string
	point                               scene.Point
	offset                              *scene.Point
	anchor, inertia, inPipeline, parent bool
}

type pipeline struct {
	parent  int
	members []int
}

type flow uint8

const (
	forward flow = 1 << iota
	backward
)

type link struct {
	from, to int
	label    string
	flow     flow
	dashed   bool
}

type trend struct {
	node   int
	target scene.Point
}

type namedPoint struct {
	label string
	point scene.Point
}

type annotation struct {
	number float64
	namedPoint
}

type model struct {
	title, accTitle, description string
	width, height                float64
	showGrid                     bool
	stages                       []stage
	nodes                        []node
	pipelines                    []pipeline
	links                        []link
	trends                       []trend
	annotations                  []annotation
	annotationBox                *scene.Point
	notes                        []namedPoint
	accelerators, deaccelerators []namedPoint
}

func (d declarations) build(origin sourceMap, config map[string]any) (scene.Model, error) {
	m := &model{title: d.title, accTitle: d.accTitle, description: d.description, stages: d.stages}
	m.configure(config, d.size)
	registry := nodeRegistry{byID: make(map[string]int, len(d.anchors)+len(d.components))}
	for _, a := range d.anchors {
		at, err := a.coordinates.project(origin, "Anchor \""+a.label+"\"")
		if err != nil {
			return nil, err
		}
		registry.add(node{id: a.label, label: a.label, point: at, anchor: true})
	}
	for _, c := range d.components {
		at, err := c.coordinates.project(origin, "Component \""+c.label+"\"")
		if err != nil {
			return nil, err
		}
		registry.add(node{id: c.label, label: c.label, point: at, offset: c.offset, strategy: c.strategy, inertia: c.inertia})
	}
	var err error
	m.notes, err = points(origin, d.notes, "Note")
	if err != nil {
		return nil, err
	}
	m.pipelines, err = registry.buildPipelines(origin, d.pipelines)
	if err != nil {
		return nil, err
	}
	m.nodes = registry.nodes
	m.links = registry.resolveLinks(d.relationships, m.pipelines)
	m.trends, err = registry.buildTrends(origin, d.evolutions)
	if err != nil {
		return nil, err
	}
	if d.annotationBox != nil {
		at, err := d.annotationBox.project(origin, "Annotations box")
		if err != nil {
			return nil, err
		}
		m.annotationBox = &at
	}
	for _, a := range d.annotations {
		at, err := a.placement.coordinates.project(origin, "Annotation "+numberText(a.number))
		if err != nil {
			return nil, err
		}
		m.annotations = append(m.annotations, annotation{number: a.number, namedPoint: namedPoint{label: a.placement.label, point: at}})
	}
	m.accelerators, err = points(origin, d.accelerators, "Accelerator")
	if err != nil {
		return nil, err
	}
	m.deaccelerators, err = points(origin, d.deaccelerators, "Deaccelerator")
	if err != nil {
		return nil, err
	}
	return m, nil
}

const canvasMargin = 48

func (m *model) configure(config map[string]any, size *scene.Point) {
	settings, _ := config["wardley-beta"].(map[string]any)
	m.showGrid, _ = settings["showGrid"].(bool)
	width := setting(settings["width"], 900)
	height := setting(settings["height"], 600)
	if size != nil {
		if !math.IsInf(size.X, 0) {
			width = size.X
		}
		if !math.IsInf(size.Y, 0) {
			height = size.Y
		}
	}
	m.width = min(10000, max(200, width)) - 2*canvasMargin
	m.height = min(10000, max(200, height)) - 2*canvasMargin
}

func setting(raw any, fallback float64) float64 {
	var value float64
	switch n := raw.(type) {
	case float64:
		value = n
	case int:
		value = float64(n)
	}
	if value >= 1 && value <= 1e6 {
		return value
	}
	return fallback
}

func (c coordinates) project(origin sourceMap, context string) (scene.Point, error) {
	x, err := c.evolution.fraction(origin, context+" evolution")
	if err != nil {
		return scene.Point{}, err
	}
	y, err := c.visibility.fraction(origin, context+" visibility")
	return scene.Point{X: x, Y: y}, err
}

func (n number) fraction(origin sourceMap, context string) (float64, error) {
	if n.value <= 1 {
		return n.value, nil
	}
	if n.value <= 100 {
		return n.value / 100, nil
	}
	message := context + " must be between 0-1 (decimal) or 0-100 (percentage). Received: " + numberText(n.value)
	return 0, origin.diagnostic(n.at, syntax.CodeSemantic, message)
}

func numberText(n float64) string {
	if math.IsInf(n, 1) {
		return "Infinity"
	}
	if n != 0 && (math.Abs(n) < 1e-6 || math.Abs(n) >= 1e21) {
		return strings.Replace(strconv.FormatFloat(n, 'e', -1, 64), "e-0", "e-", 1)
	}
	return strconv.FormatFloat(n, 'f', -1, 64)
}

func points(origin sourceMap, placements []placement, kind string) ([]namedPoint, error) {
	out := make([]namedPoint, 0, len(placements))
	for _, p := range placements {
		at, err := p.coordinates.project(origin, kind+" \""+p.label+"\"")
		if err != nil {
			return nil, err
		}
		out = append(out, namedPoint{label: p.label, point: at})
	}
	return out, nil
}

type nodeRegistry struct {
	byID  map[string]int
	nodes []node
}

func (g *nodeRegistry) add(n node) int {
	if index, ok := g.byID[n.id]; ok {
		old := g.nodes[index]
		if n.offset == nil {
			n.offset = old.offset
		}
		n.inPipeline, n.parent = n.inPipeline || old.inPipeline, old.parent
		g.nodes[index] = n
		return index
	}
	index := len(g.nodes)
	g.byID[n.id] = index
	g.nodes = append(g.nodes, n)
	return index
}

func (g *nodeRegistry) buildPipelines(origin sourceMap, declarations []pipelineDeclaration) ([]pipeline, error) {
	var pipelines []pipeline
	byParent := make(map[int]int, len(declarations))
	for _, d := range declarations {
		parent, ok := g.byID[d.parent]
		if !ok {
			return nil, origin.diagnostic(d.at, syntax.CodeSemantic, fmt.Sprintf("Pipeline \"%s\" must reference an existing component with coordinates.", d.parent))
		}
		y := g.nodes[parent].point.Y
		g.nodes[parent].parent = true
		p := pipeline{parent: parent, members: make([]int, 0, len(d.members))}
		for _, member := range d.members {
			x, err := member.evolution.fraction(origin, "Pipeline component \""+member.name+"\" evolution")
			if err != nil {
				return nil, err
			}
			index := g.add(node{
				id: d.parent + "_" + member.name, label: member.name, inPipeline: true,
				point: scene.Point{X: x, Y: y}, offset: member.offset,
			})
			p.members = append(p.members, index)
		}
		if index, ok := byParent[parent]; ok {
			pipelines[index] = p
		} else {
			byParent[parent] = len(pipelines)
			pipelines = append(pipelines, p)
		}
	}
	return pipelines, nil
}

func (g *nodeRegistry) resolveLinks(relationships []relationship, pipelines []pipeline) []link {
	byLabel := make(map[string]int, len(g.nodes))
	for index, n := range g.nodes {
		if _, exists := byLabel[n.label]; !exists {
			byLabel[n.label] = index
		}
	}
	resolve := func(id string) (int, bool) {
		if index, ok := g.byID[id]; ok {
			return index, true
		}
		index, ok := byLabel[id]
		return index, ok
	}
	members := make(map[[2]int]bool)
	for _, p := range pipelines {
		for _, index := range p.members {
			members[[2]int{index, p.parent}] = true
		}
	}
	var links []link
	for _, l := range relationships {
		from, fromOK := resolve(l.from)
		to, toOK := resolve(l.to)
		if fromOK && toOK && from != to && !members[[2]int{from, to}] {
			links = append(links, link{from: from, to: to, label: l.label, flow: l.flow, dashed: l.dashed})
		}
	}
	return links
}

func (g *nodeRegistry) buildTrends(origin sourceMap, evolutions []evolution) ([]trend, error) {
	var trends []trend
	byNode := make(map[int]int, len(evolutions))
	for _, e := range evolutions {
		index, exists := g.byID[e.name]
		if !exists {
			continue
		}
		x, err := e.target.fraction(origin, "Evolve target for \""+e.name+"\"")
		if err != nil {
			return nil, err
		}
		t := trend{node: index, target: scene.Point{X: x, Y: g.nodes[index].point.Y}}
		if previous, ok := byNode[index]; ok {
			trends[previous] = t
		} else {
			byNode[index] = len(trends)
			trends = append(trends, t)
		}
	}
	return trends, nil
}
