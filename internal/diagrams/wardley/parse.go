// Package wardley parses and lays out Mermaid Wardley maps.
package wardley

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type number struct {
	value float64
	at    int
}

type coordinates struct{ visibility, evolution number }

type placement struct {
	label       string
	coordinates coordinates
}

type component struct {
	placement
	offset   *scene.Point
	strategy string
	inertia  bool
}

type pipelineMember struct {
	name      string
	evolution number
	offset    *scene.Point
}

type pipelineDeclaration struct {
	parent  string
	at      int
	members []pipelineMember
}

type relationship struct {
	from, to, label string
	flow            flow
	dashed          bool
}

type evolution struct {
	name   string
	target number
}

type annotationDeclaration struct {
	number    float64
	placement placement
}

type stage struct {
	name        string
	boundary    float64
	hasBoundary bool
}

type declarations struct {
	title, accTitle, description string
	size                         *scene.Point
	stages                       []stage
	anchors                      []placement
	components                   []component
	pipelines                    []pipelineDeclaration
	relationships                []relationship
	evolutions                   []evolution
	notes                        []placement
	annotationBox                *coordinates
	annotations                  []annotationDeclaration
	accelerators, deaccelerators []placement
}

// Parse reads a Wardley map and resolves relationships and pipelines.
func Parse(in syntax.Input) (scene.Model, error) {
	source, origin := readSource(in)
	r, err := lex(source, origin)
	if err != nil {
		return nil, err
	}
	limit := in.MaxEdges
	if limit <= 0 {
		limit = syntax.DefaultMaxEdges
	}
	d, err := r.declarations(limit)
	if err != nil {
		return nil, err
	}
	if d.title == "" {
		d.title = in.Title
	}
	return d.build(origin, in.Config)
}

func (r *reader) declarations(limit int) (declarations, error) {
	var d declarations
	r.expect(kwWardley)
	for r.err == nil && r.peek().kind != end {
		if r.accept(newline) {
			continue
		}
		first := r.peek()
		r.at++
		switch first.kind {
		case kwTitle:
			d.title = normalizeLine(strings.TrimPrefix(first.raw, "title"))
		case kwAccTitle:
			_, value, _ := strings.Cut(first.raw, ":")
			d.accTitle = normalizeLine(value)
		case kwAccDescr:
			d.description = accessibleDescription(first.raw)
		case kwSize:
			a, b := r.pair(integer)
			d.size = &scene.Point{X: a.value, Y: b.value}
		case kwEvolution:
			d.stages = r.stages()
		case kwAnchor:
			d.anchors = append(d.anchors, r.placement(r.name()))
		case kwComponent:
			d.components = append(d.components, r.component())
		case kwEvolve:
			d.evolutions = append(d.evolutions, evolution{name: r.name(), target: r.number(decimal)})
		case kwPipeline:
			d.pipelines = append(d.pipelines, r.pipeline())
		case kwNote:
			d.notes = append(d.notes, r.placement(r.readQuoted()))
		case kwAnnotations:
			at := r.coordinates("")
			if d.annotationBox == nil {
				d.annotationBox = &at
			}
		case kwAnnotation:
			n := r.number(integer).value
			r.expect(",")
			at := r.coordinates("")
			d.annotations = append(d.annotations, annotationDeclaration{number: n, placement: placement{label: r.readQuoted(), coordinates: at}})
		case kwAccelerator:
			d.accelerators = append(d.accelerators, r.placement(r.name()))
		case kwDeaccelerator:
			d.deaccelerators = append(d.deaccelerators, r.placement(r.name()))
		case nameToken, quoted:
			r.at--
			d.relationships = append(d.relationships, r.relationship())
			if r.err == nil && len(d.relationships) > limit {
				r.err = r.origin.diagnostic(first.at, syntax.CodeLimit, fmt.Sprintf("Wardley map exceeds the limit of %d links.", limit))
			}
		default:
			r.at--
			r.fail("a statement")
		}
		r.endOfLine()
	}
	return d, r.err
}

func (r *reader) endOfLine() {
	if r.err != nil || r.peek().kind == end {
		return
	}
	if !r.accept(newline) {
		r.fail("a line break or the end of input")
	}
	for r.accept(newline) {
	}
}

func (r *reader) name() string {
	if r.peek().kind == quoted {
		return r.readQuoted()
	}
	if r.peek().kind == nameToken {
		return r.expect(nameToken).raw
	}
	r.fail("a name")
	return ""
}

func (r *reader) readQuoted() string {
	t := r.expect(quoted)
	if t.raw == "" {
		return ""
	}
	return quotedValue(t.raw)
}

func (r *reader) number(kind tokenKind) number {
	if kind == "" {
		kind = integer
		if r.peek().kind == decimal {
			kind = decimal
		}
	}
	t := r.expect(kind)
	// An overflowing digit sequence gives Infinity, as it does in the original parser.
	value, _ := strconv.ParseFloat(t.raw, 64)
	return number{value: value, at: t.at}
}

func (r *reader) pair(kind tokenKind) (number, number) {
	r.expect("[")
	a := r.number(kind)
	r.expect(",")
	b := r.number(kind)
	r.expect("]")
	return a, b
}

func (r *reader) coordinates(kind tokenKind) coordinates {
	v, e := r.pair(kind)
	return coordinates{visibility: v, evolution: e}
}

func (r *reader) placement(name string) placement {
	return placement{label: name, coordinates: r.coordinates(decimal)}
}

func (r *reader) labelOffset() *scene.Point {
	if !r.accept(kwLabel) {
		return nil
	}
	r.expect("[")
	negX := r.accept("-")
	x := r.number(integer).value
	r.expect(",")
	negY := r.accept("-")
	y := r.number(integer).value
	r.expect("]")
	if negX {
		x = -x
	}
	if negY {
		y = -y
	}
	return &scene.Point{X: x, Y: y}
}

func (r *reader) component() component {
	c := component{placement: r.placement(r.name()), offset: r.labelOffset()}
	if r.err != nil {
		return c
	}
	if r.peek().kind == "(" && r.tokens[r.at+1].kind == strategyToken {
		r.at++
		c.strategy = r.expect(strategyToken).raw
		r.expect(")")
	}
	if r.accept(kwInertia) {
		c.inertia = true
	} else if r.accept("(") {
		r.expect(kwInertia)
		r.expect(")")
		c.inertia = true
	}
	return c
}

func (r *reader) stages() []stage {
	readStage := func() stage {
		s := stage{name: strings.TrimSpace(r.name())}
		if r.accept("@") {
			s.boundary = r.number(decimal).value
			s.hasBoundary = true
		}
		if r.accept("/") {
			if other := r.name(); other != "" {
				s.name += " / " + strings.TrimSpace(other)
			}
		}
		return s
	}
	stages := []stage{readStage()}
	r.expect(arrow)
	stages = append(stages, readStage())
	for r.accept(arrow) {
		stages = append(stages, readStage())
	}
	return stages
}

func (r *reader) pipeline() pipelineDeclaration {
	p := pipelineDeclaration{at: r.peek().at, parent: r.name()}
	r.expect("{")
	r.expect(newline)
	for r.accept(newline) {
	}
	for {
		r.expect(kwComponent)
		name := r.name()
		r.expect("[")
		at := r.number(decimal)
		r.expect("]")
		p.members = append(p.members, pipelineMember{name: name, evolution: at, offset: r.labelOffset()})
		r.endOfLine()
		if r.err != nil || r.peek().kind != kwComponent {
			break
		}
	}
	r.expect("}")
	return p
}

func (r *reader) relationship() relationship {
	l := relationship{from: r.name()}
	readPort := func() flow {
		t := r.peek()
		if r.accept(linkPort) {
			return arrowFlow(t.raw)
		}
		return 0
	}
	l.flow = readPort()
	var rawArrow string
	t := r.peek()
	if r.accept(arrow) || r.accept(linkArrow) {
		rawArrow = t.raw
	}
	l.to = r.name()
	if port := readPort(); l.flow == 0 {
		l.flow = port
	}
	t = r.peek()
	if r.accept(linkLabel) {
		l.label = strings.TrimSpace(t.raw[1:])
	}
	l.dashed = strings.Contains(rawArrow, "-.->") || strings.Contains(rawArrow, ".-.")
	if rest, ok := strings.CutPrefix(rawArrow, "+'"); ok {
		l.label, _, _ = strings.Cut(rest, "'")
		if l.flow == 0 {
			l.flow = arrowFlow(rawArrow)
		}
	}
	return l
}

func arrowFlow(raw string) flow {
	switch {
	case strings.Contains(raw, "<>"):
		return forward | backward
	case strings.Contains(raw, "<"):
		return backward
	case strings.Contains(raw, ">"):
		return forward
	default:
		return 0
	}
}

func normalizeLine(value string) string {
	return extraSpace.ReplaceAllString(strings.TrimFunc(value, sourceSpace), " ")
}

func accessibleDescription(raw string) string {
	value := strings.TrimFunc(strings.TrimPrefix(raw, "accDescr"), sourceSpace)
	if rest, ok := strings.CutPrefix(value, ":"); ok {
		return normalizeLine(rest)
	}
	var lines []string
	for line := range strings.SplitSeq(value[1:len(value)-1], "\n") {
		if text := normalizeLine(line); text != "" {
			lines = append(lines, text)
		}
	}
	return strings.Join(lines, "\n")
}
