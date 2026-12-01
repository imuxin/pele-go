// Package block parses and draws Mermaid block diagrams.
package block

import (
	"math"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

const maxSpaces = 100000

type block struct {
	id, label, shape string
	span, arrows     int
	children         []int
	columns          int
	columnAt         int
	classes          []string
	style            string
}

type connection struct {
	from, to   int
	label      string
	start, end byte
	thick      bool
	dotted     bool
}

type model struct {
	title   string
	blocks  []block // The root has index zero and no drawn frame.
	edges   []connection
	classes map[string]string
	gap     float64
}

type builder struct {
	model
	ids              map[string]int
	styles           map[string]string
	classAssignments map[string][]string
	generated        int
	spaceCount       int
}

type frame struct {
	id, statements int
}

// Parse reads both block headers, keeping source order within each grid.
func Parse(in syntax.Input) (scene.Model, error) {
	r := newReader(in)
	if err := r.header(); err != nil {
		return nil, err
	}
	b := builder{
		model: model{title: in.Title, blocks: []block{{shape: "composite", columns: -1}}, classes: make(map[string]string), gap: blockGap(in.Config)},
		ids:   make(map[string]int), styles: make(map[string]string), classAssignments: make(map[string][]string),
	}
	stack := []frame{{}}
	limit := in.MaxEdges
	if limit <= 0 {
		limit = syntax.DefaultMaxEdges
	}
	for r.more() {
		current := &stack[len(stack)-1]
		parent := current.id
		if r.keyword("end") {
			if len(stack) == 1 || current.statements == 0 {
				return nil, r.syntax("Unexpected end of a block.")
			}
			r.consume("end")
			stack = stack[:len(stack)-1]
			continue
		}
		current.statements++
		switch {
		case r.keyword("block-beta"), r.keyword("block"):
			outer, err := r.composite()
			if err != nil {
				return nil, err
			}
			named := outer.id != ""
			if !named {
				b.generated++
				outer.id = "id-" + strconv.Itoa(b.generated)
			}
			id := b.declare(outer, parent)
			if named {
				if err := b.chain(&r, parent, id, limit); err != nil {
					return nil, err
				}
			}
			stack = append(stack, frame{id: id})
		case r.columns(&b.blocks[parent]):
		case r.keyword("space"):
			count, err := r.spaces(maxSpaces - b.spaceCount)
			if err != nil {
				return nil, err
			}
			if count > 0 {
				b.spaceCount += count
				b.append(block{shape: "space", span: count}, parent)
			}
		case r.command("classDef"), r.command("class"), r.command("style"):
			if err := r.style(&b); err != nil {
				return nil, err
			}
		default:
			if r.reserved() {
				return nil, r.syntax("Unexpected keyword in a block diagram.")
			}
			first, err := r.node()
			if err != nil {
				return nil, err
			}
			if first.span, err = r.span(); err != nil {
				return nil, err
			}
			if err := b.chain(&r, parent, b.declare(first, parent), limit); err != nil {
				return nil, err
			}
		}
	}
	if len(stack) > 1 {
		return nil, r.syntax("Expected end to close the composite block.")
	}
	if stack[0].statements == 0 {
		return nil, r.syntax("Expected a block statement.")
	}
	for i := range b.blocks {
		n := &b.blocks[i]
		if n.shape == "composite" && n.columns == 0 {
			return nil, r.diagnostic(n.columnAt, syntax.CodeSemantic, "Columns must be a positive integer or auto.")
		}
		if n.id != "" {
			n.style = b.styles[n.id]
			n.classes = b.classAssignments[n.id]
		}
	}
	return &b.model, nil
}

func blockGap(config map[string]any) float64 {
	section, _ := config["block"].(map[string]any)
	var padding float64
	switch value := section["padding"].(type) {
	case float64:
		padding = value
	case int:
		padding = float64(value)
	default:
		return 12
	}
	if padding < 0 || math.IsNaN(padding) || math.IsInf(padding, 0) {
		return 12
	}
	return min(200, padding)
}

func (b *builder) append(n block, parent int) int {
	id := len(b.blocks)
	b.blocks = append(b.blocks, n)
	b.blocks[parent].children = append(b.blocks[parent].children, id)
	return id
}

func (b *builder) declare(n block, parent int) int {
	if id := b.ids[n.id]; id != 0 {
		known := &b.blocks[id]
		if id != parent && n.shape != "" && known.shape != "composite" {
			known.shape, known.arrows = n.shape, n.arrows
			if n.shape == "composite" {
				known.columns = -1
			}
		}
		if n.label != "" && n.label != n.id {
			known.label = n.label
		}
		return id
	}
	if n.label == "" && n.shape != "composite" {
		n.label = n.id
	}
	id := b.append(n, parent)
	b.ids[n.id] = id
	return id
}

func (b *builder) chain(r *reader, parent, from, limit int) error {
	for {
		r.space()
		link, hasLink, err := r.link(len(b.edges), limit)
		if err != nil {
			return err
		}
		if !hasLink {
			return nil
		}
		to, err := r.node()
		if err != nil {
			return err
		}
		link.from, link.to = from, b.declare(to, parent)
		b.edges = append(b.edges, link)
		from = link.to
	}
}

func decimal(digits string) int {
	n, _ := strconv.Atoi(digits)
	return n
}

func (r *reader) columns(parent *block) bool {
	if !r.command("columns") {
		return false
	}
	saved := r.pos
	r.pos += len("columns")
	r.space()
	at := r.pos
	if r.keyword("auto") {
		r.pos += len("auto")
		parent.columns = -1
		parent.columnAt = at
		return true
	}
	if n := r.digits(); n != "" {
		parent.columns, parent.columnAt = decimal(n), at
		return true
	}
	r.pos = saved
	return false
}

func (r *reader) composite() (block, error) {
	if r.keyword("block-beta") {
		r.pos += len("block-beta")
		return block{shape: "composite", span: 1, columns: -1}, nil
	}
	if !r.consume("block:") {
		r.pos += len("block")
		return block{shape: "composite", span: 1, columns: -1}, nil
	}
	outer, err := r.node()
	if err != nil {
		return block{}, err
	}
	outer.shape, outer.columns = "composite", -1
	outer.span, err = r.span()
	return outer, err
}

func (r *reader) style(b *builder) error {
	var command string
	for _, candidate := range []string{"classDef", "class", "style"} {
		if r.command(candidate) {
			command = candidate
			r.pos += len(command)
			break
		}
	}
	r.space()
	first := r.word()
	if first == "" {
		return r.syntax("Expected a block or class identifier.")
	}
	ids := []string{first}
	if command != "classDef" {
		for r.consume(",") {
			r.space()
			id := r.word()
			if id == "" {
				return r.syntax("Expected a block identifier after ','.")
			}
			ids = append(ids, id)
		}
	} else {
		if first == "DEFAULT" || !r.atSpace() {
			return r.syntax("Expected styles after the class identifier.")
		}
		r.space()
	}
	body, _, _ := strings.Cut(r.text[r.pos:], "\n")
	r.pos += len(body)
	value := strings.TrimSpace(body)
	switch command {
	case "classDef":
		previous := b.model.classes[first]
		if previous != "" {
			value = previous + ";" + value
		}
		b.model.classes[first] = value
	case "class":
		for _, id := range ids {
			b.classAssignments[id] = append(b.classAssignments[id], value)
		}
	case "style":
		if value != "" {
			for _, id := range ids {
				b.styles[id] = value
			}
		}
	}
	return nil
}
