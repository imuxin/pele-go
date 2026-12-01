// Package c4 parses and draws Mermaid C4 diagrams.
package c4

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type element struct {
	alias, kind string
	boundary    bool
	parent      int
	fields      map[string]string
}

type relation struct {
	from, to int
	kind     string
	fields   map[string]string
}

type model struct {
	header, title, description string
	elements                   []element // Index zero is the top-level boundary.
	relations                  []relation
	shapesPerRow, groupsPerRow int
}

type attribute struct {
	key, value string
	at         int
	named      bool
}

const (
	personSlots     = "label descr sprite tags link"
	containerSlots  = "label techn descr sprite tags link"
	boundarySlots   = "label type tags link"
	enterpriseSlots = "label tags link"
	deploymentSlots = "label type descr sprite tags link"
	relationSlots   = "label techn descr sprite tags link"
)

var elementSlots = map[string]string{
	"Person": personSlots, "Person_Ext": personSlots,
	"System": personSlots, "SystemDb": personSlots, "SystemQueue": personSlots,
	"System_Ext": personSlots, "SystemDb_Ext": personSlots, "SystemQueue_Ext": personSlots,
	"Container": containerSlots, "ContainerDb": containerSlots, "ContainerQueue": containerSlots,
	"Container_Ext": containerSlots, "ContainerDb_Ext": containerSlots, "ContainerQueue_Ext": containerSlots,
	"Component": containerSlots, "ComponentDb": containerSlots, "ComponentQueue": containerSlots,
	"Component_Ext": containerSlots, "ComponentDb_Ext": containerSlots, "ComponentQueue_Ext": containerSlots,
}

var boundaryKinds = map[string]struct{ name, slots string }{
	"Boundary":            {"system", boundarySlots},
	"Enterprise_Boundary": {"ENTERPRISE", enterpriseSlots},
	"System_Boundary":     {"SYSTEM", enterpriseSlots}, "Container_Boundary": {"CONTAINER", enterpriseSlots},
	"Deployment_Node": {"node", deploymentSlots}, "Node": {"node", deploymentSlots},
	"Node_L": {"node", deploymentSlots}, "Node_R": {"node", deploymentSlots},
}

var relationKinds = map[string]string{
	"Rel": "forward", "BiRel": "both", "Rel_Back": "back", "RelIndex": "forward",
	"Rel_U": "up", "Rel_Up": "up", "Rel_D": "down", "Rel_Down": "down",
	"Rel_L": "left", "Rel_Left": "left", "Rel_R": "right", "Rel_Right": "right",
}

type relationKey struct{ from, to string }

type builder struct {
	model
	shapes, groups map[string]int
	pairs          map[relationKey]int
	endpoints      [][2]attribute
}

// Parse reads any of the five C4 headers and their shared diagram statements.
func Parse(in syntax.Input) (scene.Model, error) {
	r := newReader(in)
	r.space()
	headerAt := r.pos
	header := r.word()
	switch header {
	case "C4Context", "C4Container", "C4Component", "C4Dynamic", "C4Deployment":
	default:
		return nil, r.diagnostic(headerAt, syntax.CodeSyntax, "Expected a C4 diagram header.")
	}
	if err := r.endLine(); err != nil {
		return nil, err
	}
	b := builder{
		model:  model{header: header, title: in.Title, elements: []element{{boundary: true}}, shapesPerRow: 4, groupsPerRow: 2},
		shapes: make(map[string]int), groups: make(map[string]int), pairs: make(map[relationKey]int),
	}
	type frame struct {
		id   int
		item bool
	}
	stack := []frame{{}}
	limit := in.MaxEdges
	if limit <= 0 {
		limit = syntax.DefaultMaxEdges
	}
	for {
		r.betweenStatements()
		current := &stack[len(stack)-1]
		if r.pos == len(r.text) {
			if len(stack) > 1 {
				return nil, r.diagnostic(r.pos, syntax.CodeSyntax, "Expected '}' to close the C4 boundary.")
			}
			if !current.item {
				return nil, r.diagnostic(r.pos, syntax.CodeSyntax, "Expected a C4 statement.")
			}
			break
		}
		at := r.pos
		if r.take('}') {
			if len(stack) == 1 || !current.item {
				return nil, r.diagnostic(at, syntax.CodeSyntax, "Unexpected end of a C4 boundary.")
			}
			stack = stack[:len(stack)-1]
			if err := r.endLine(); err != nil {
				return nil, err
			}
			continue
		}
		word := r.word()
		if word == "title" || word == "accTitle" || word == "accDescr" || word == "accDescription" {
			if word == "title" && r.lineBlank() {
				continue
			}
			if len(stack) > 1 && !current.item {
				return nil, r.diagnostic(at, syntax.CodeSyntax, "Expected a C4 diagram statement inside the boundary.")
			}
			value, err := r.metadata(word)
			if err != nil {
				return nil, err
			}
			if word == "title" || word == "accTitle" {
				b.title = value
			} else {
				b.description = value
			}
			current.item = true
			continue
		}
		slots, shape := elementSlots[word]
		group, boundary := boundaryKinds[word]
		kind, relationship := relationKinds[word]
		if !shape && !boundary && !relationship && word != "UpdateElementStyle" && word != "UpdateRelStyle" && word != "UpdateLayoutConfig" {
			return nil, r.diagnostic(at, syntax.CodeSyntax, fmt.Sprintf("Unknown C4 statement %q.", word))
		}
		attrs, err := r.arguments()
		if err != nil {
			return nil, err
		}
		current.item = true
		switch {
		case shape:
			b.addElement(b.shapes, current.id, word, slots, "", attrs, false)
		case boundary:
			if err := r.openBoundary(); err != nil {
				return nil, err
			}
			id := b.addElement(b.groups, current.id, word, group.slots, group.name, attrs, true)
			stack = append(stack, frame{id: id})
			continue
		case relationship:
			if word == "RelIndex" {
				attrs = attrs[1:]
			}
			if len(attrs) >= 3 {
				_, exists := b.pairs[relationKey{attrs[0].value, attrs[1].value}]
				if (!exists || attrs[0].named || attrs[1].named) && len(b.relations) >= limit {
					return nil, r.diagnostic(at, syntax.CodeLimit, fmt.Sprintf("C4 diagram exceeds the limit of %d relations.", limit))
				}
				b.addRelation(kind, attrs)
			}
		case word == "UpdateElementStyle":
			if id := b.find(attrs[0]); id != 0 {
				apply(b.elements[id].fields, "bgColor fontColor borderColor shadowing shape sprite techn legendText legendSprite", attrs[1:])
			}
		case word == "UpdateRelStyle":
			if len(attrs) >= 2 && !attrs[0].named && !attrs[1].named {
				if id, exists := b.pairs[relationKey{attrs[0].value, attrs[1].value}]; exists {
					apply(b.relations[id].fields, "textColor lineColor offsetX offsetY", attrs[2:])
				}
			}
		case word == "UpdateLayoutConfig":
			// As in the original grammar, each slot has a fixed meaning even when named.
			if n := integer(attrs[0].value); n > 0 {
				b.shapesPerRow = n
			}
			if len(attrs) > 1 {
				if n := integer(attrs[1].value); n > 0 {
					b.groupsPerRow = n
				}
			}
		}
		if err := r.endLine(); err != nil {
			return nil, err
		}
	}
	for i, ends := range b.endpoints {
		from, to := b.find(ends[0]), b.find(ends[1])
		if from == 0 || to == 0 {
			at := ends[1].at
			if from == 0 {
				at = ends[0].at
			}
			return nil, r.diagnostic(at, syntax.CodeSemantic, fmt.Sprintf("C4 relation %q -> %q references an unknown shape or boundary.", ends[0].value, ends[1].value))
		}
		b.relations[i].from, b.relations[i].to = from, to
	}
	return &b.model, nil
}

func (b *builder) find(a attribute) int {
	if a.named {
		return 0
	}
	if id := b.shapes[a.value]; id != 0 {
		return id
	}
	return b.groups[a.value]
}

func (b *builder) addElement(index map[string]int, parent int, kind, slots, defaultType string, attrs []attribute, boundary bool) int {
	alias := attrs[0]
	id := 0
	if !alias.named {
		id = index[alias.value]
	}
	if id == 0 {
		id = len(b.elements)
		b.elements = append(b.elements, element{fields: make(map[string]string)})
		if !alias.named {
			index[alias.value] = id
			b.elements[id].alias = alias.value
		}
	}
	e := &b.elements[id]
	e.kind, e.boundary, e.parent = kind, boundary, parent
	fields := e.fields
	if alias.named {
		fields[alias.key] = alias.value
	}
	fields["label"] = ""
	if boundary && (slots == enterpriseSlots || len(attrs) < 3) {
		fields["type"] = defaultType
	}
	apply(fields, slots, attrs[1:])
	return id
}

func (b *builder) addRelation(kind string, attrs []attribute) {
	a, z := attrs[0], attrs[1]
	key := relationKey{a.value, z.value}
	id, exists := b.pairs[key]
	if !exists || a.named || z.named {
		id = len(b.relations)
		b.relations = append(b.relations, relation{fields: make(map[string]string)})
		b.endpoints = append(b.endpoints, [2]attribute{a, z})
		if !a.named && !z.named {
			b.pairs[key] = id
		}
	}
	rel := &b.relations[id]
	rel.kind = kind
	rel.fields["label"] = ""
	apply(rel.fields, relationSlots, attrs[2:])
}

func apply(fields map[string]string, slots string, attrs []attribute) {
	names := strings.Fields(slots)
	for i, attr := range attrs {
		if attr.named {
			fields[attr.key] = attr.value
		} else if i < len(names) {
			fields[names[i]] = attr.value
		}
	}
}

// C4 counts and label offsets use the leading integer of the argument.
func integer(s string) int {
	if s == "" {
		return 0
	}
	n := 0
	if s[0] == '+' || s[0] == '-' {
		n++
	}
	start := n
	for ; n < len(s) && s[n] >= '0' && s[n] <= '9'; n++ {
	}
	if n == start {
		return 0
	}
	v, _ := strconv.Atoi(s[:n])
	if v == math.MinInt {
		return -math.MaxInt
	}
	return v
}
