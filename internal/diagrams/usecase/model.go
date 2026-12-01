package usecase

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type diagram struct {
	title, description, direction string
	nodes                         []*node
	relations                     []*relation
	notes                         []note
	padding                       float64
	rotateColors                  bool
}

type appearance struct {
	classes []string
	paint   paint
}

type node struct {
	appearance
	id, kind, group, shape, stereotype string
	actorType, icon                    string
	label                              caption
	business                           bool
	rows                               []jsonRow
}

type relation struct {
	appearance
	relationSpec
	from, to  string
	animation string
	animate   bool
}

type relationSpec struct {
	id, kind, start, end string
	label                caption
	minLen               int
}

type note struct {
	target string
	label  caption
	at     int
}

type symbol struct {
	node       *node
	edge       *relation
	at         int
	generated  bool
	properties map[string]property
}

func (s *symbol) kind() string {
	if s.edge != nil {
		return "edge"
	}
	return s.node.kind
}

func (s *symbol) style() *appearance {
	if s.edge != nil {
		return &s.edge.appearance
	}
	return &s.node.appearance
}

type resolver struct {
	*parser
	symbols map[string]*symbol
	first   map[string]int
	nodes   []*node
	edges   []*relation
}

func (p *parser) resolve(config map[string]any) (scene.Model, error) {
	r := resolver{parser: p, symbols: make(map[string]*symbol), first: make(map[string]int)}
	for _, decl := range p.declarations {
		if err := decl.declare(&r); err != nil {
			return nil, err
		}
		r.mention(decl.id, decl.at)
	}
	if err := r.connect(); err != nil {
		return nil, err
	}
	for _, m := range p.metadata {
		s := r.symbols[m.id]
		if s == nil {
			return nil, p.semantic(m.at, fmt.Sprintf("unresolved metadata target %q", m.id))
		}
		for _, property := range m.properties {
			if err := r.applyProperty(s, m.id, property); err != nil {
				return nil, err
			}
		}
	}
	for _, n := range r.nodes {
		if err := r.validateNode(n); err != nil {
			return nil, err
		}
	}
	for _, n := range p.notes {
		s := r.symbols[n.target]
		if s == nil || s.kind() != "actor" && s.kind() != "usecase" {
			return nil, p.semantic(n.at, fmt.Sprintf("note target %q must be an actor or a use case", n.target))
		}
	}
	if err := r.applyStyles(); err != nil {
		return nil, err
	}
	slices.SortStableFunc(r.nodes, func(a, b *node) int { return cmp.Compare(r.first[a.id], r.first[b.id]) })
	section, _ := config["usecase"].(map[string]any)
	padding, _ := section["diagramPadding"].(float64)
	return &diagram{
		title: p.title, description: p.description, direction: p.direction,
		nodes: r.nodes, relations: r.edges, notes: p.notes, padding: padding, rotateColors: section["colorScheme"] == "rotate",
	}, nil
}

func (d declaration) declare(r *resolver) error {
	s := r.symbols[d.id]
	if s == nil {
		n := &node{
			appearance: appearance{classes: d.classes}, id: d.id, kind: d.kind, group: d.group,
			shape: d.shape, stereotype: d.stereotype, label: d.label, rows: d.rows,
		}
		s = &symbol{node: n, at: d.at, generated: d.generated}
		r.symbols[d.id] = s
		r.nodes = append(r.nodes, n)
	} else {
		n := s.node
		switch {
		case n.kind != d.kind:
			return r.conflict(d.at, s.at, fmt.Sprintf("ID %q is declared as both %s and %s", d.id, n.kind, d.kind))
		case d.generated || s.generated:
			return r.conflict(d.at, s.at, fmt.Sprintf("generated ID %q collides with another declaration", d.id))
		case n.kind == "json":
			return r.conflict(d.at, s.at, fmt.Sprintf("duplicate JSON node %q", d.id))
		case n.label != d.label:
			return r.conflict(d.at, s.at, fmt.Sprintf("conflicting labels for %q", d.id))
		case n.shape != "" && d.shape != "" && n.shape != d.shape:
			return r.conflict(d.at, s.at, fmt.Sprintf("conflicting shapes for %q", d.id))
		case n.group != "" && d.group != "" && n.group != d.group:
			return r.conflict(d.at, s.at, fmt.Sprintf("element %q belongs to more than one system boundary", d.id))
		case n.stereotype != "" && d.stereotype != "" && n.stereotype != d.stereotype:
			return r.conflict(d.at, s.at, fmt.Sprintf("conflicting stereotypes for %q", d.id))
		}
		if n.group == "" {
			n.group = d.group
		}
		if n.shape == "" {
			n.shape = d.shape
		}
		if n.stereotype == "" {
			n.stereotype = d.stereotype
		}
		n.classes = append(n.classes, d.classes...)
	}
	for _, prop := range d.properties {
		if previous, ok := s.properties[prop.key]; ok && (previous.value != prop.value || previous.boolean != prop.boolean) {
			return r.conflict(prop.at, previous.at, fmt.Sprintf("conflicting %s metadata for %q", prop.key, d.id))
		}
		if err := r.applyProperty(s, d.id, prop); err != nil {
			return err
		}
		if s.properties == nil {
			s.properties = make(map[string]property)
		}
		s.properties[prop.key] = prop
	}
	return nil
}

func (r *resolver) connect() error {
	anonymous := 0
	for _, l := range r.links {
		e := l.bind()
		if e.id == "" {
			e.id = "edge-" + strconv.Itoa(anonymous)
			anonymous++
		} else {
			if s := r.symbols[e.id]; s != nil {
				return r.conflict(l.at, s.at, fmt.Sprintf("duplicate relationship ID %q", e.id))
			}
			r.symbols[e.id] = &symbol{edge: e, at: l.at}
		}
		r.edges = append(r.edges, e)
	}
	for i, l := range r.links {
		e := r.edges[i]
		from, err := r.endpoint(l.from)
		if err != nil {
			return err
		}
		to, err := r.endpoint(l.to)
		if err != nil {
			return err
		}
		switch e.kind {
		case "include", "extend":
			if from != "usecase" || to != "usecase" {
				return r.semantic(l.at, e.kind+" relationships require use-case endpoints")
			}
		case "generalization":
			if from != to || from == "json" {
				return r.semantic(l.at, "generalization requires two actors or two use cases")
			}
		case "association":
			if (from == "json" || to == "json") && (!pointOrLine(e.start) || !pointOrLine(e.end)) {
				return r.semantic(l.at, "JSON associations permit only a point arrow or a plain line")
			}
		}
	}
	return nil
}

func (l link) bind() *relation {
	return &relation{relationSpec: l.spec, from: l.from.id, to: l.to.id}
}

func pointOrLine(marker string) bool { return marker == "" || marker == "arrow" }

func (r *resolver) endpoint(d declaration) (string, error) {
	if len(d.classes) > 0 && !d.declaresNode() {
		return "", r.semantic(d.at, "':::' on a relationship endpoint requires a node declaration")
	}
	r.mention(d.id, d.at)
	if s := r.symbols[d.id]; s != nil {
		kind := s.kind()
		if kind == "boundary" || kind == "edge" {
			return "", r.conflict(d.at, s.at, fmt.Sprintf("relationship endpoint %q cannot be a %s", d.id, kind))
		}
		return kind, nil
	}
	n := &node{id: d.id, label: d.label, kind: "usecase", shape: "ellipse"}
	r.symbols[d.id] = &symbol{node: n, at: d.at, generated: d.generated}
	r.nodes = append(r.nodes, n)
	return n.kind, nil
}

func (r *resolver) applyProperty(s *symbol, id string, p property) error {
	key, value := p.key, p.value
	if s.edge != nil {
		switch {
		case key == "animate" && p.boolean:
			s.edge.animate = value == "true"
			return nil
		case key == "animation" && (value == "fast" || value == "slow"):
			s.edge.animation = value
			return nil
		}
	} else {
		n := s.node
		switch {
		case key == "business" && p.boolean && (n.kind == "actor" || n.kind == "usecase"):
			n.business = value == "true"
			return nil
		case key == "type" && n.kind == "actor" && (value == "normal" || value == "hollow" || value == "awesome"):
			n.actorType = value
			return nil
		case key == "icon" && n.kind == "actor" && !p.boolean:
			n.icon = value
			return nil
		case key == "type" && n.kind == "boundary" && (value == "package" || value == "rect"):
			n.shape = value
			return nil
		}
	}
	return r.semantic(p.at, fmt.Sprintf("invalid metadata property %q for %s %q", key, s.kind(), id))
}

func (r *resolver) validateNode(n *node) error {
	at := r.symbols[n.id].at
	switch {
	case n.icon != "" && n.actorType != "" && n.actorType != "normal":
		return r.semantic(at, fmt.Sprintf("actor %q cannot combine icon and type %q", n.id, n.actorType))
	case n.business && (n.icon != "" || n.actorType == "awesome"):
		return r.semantic(at, fmt.Sprintf("business actor %q requires normal or hollow geometry", n.id))
	case n.business && n.kind == "usecase" && n.shape == "rect":
		return r.semantic(at, fmt.Sprintf("rectangular use case %q cannot be a business use case", n.id))
	}
	return nil
}

func (r *resolver) mention(id string, at int) {
	if previous, ok := r.first[id]; !ok || at < previous {
		r.first[id] = at
	}
}

func (p *parser) semantic(at int, message string) error {
	err := p.at(at, message)
	err.Code = syntax.CodeSemantic
	return err
}

func (r *resolver) conflict(at, previous int, message string) error {
	where := r.at(previous, "")
	return r.semantic(at, fmt.Sprintf("%s; previous declaration at line %d, column %d", message, where.Line, where.Column))
}
