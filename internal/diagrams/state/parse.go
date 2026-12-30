// Package state parses Mermaid state diagrams.
package state

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type diagram struct {
	document           bool
	wrappingWidth      float64
	title, description string
	root               *scope
	states             []*state
	transitions        []transition
	notes              []note
}

type scope struct {
	owner     *state
	direction string
	regions   []*region
}

type region struct {
	scope *scope
	key   string
	ends  int
}

type stateLink struct{ url, tooltip string }

type state struct {
	id, kind string
	link     stateLink
	parent   *region
	body     *scope
	labels   []string
	classes  []string
	paint    paint
}

type transition struct {
	from, to *state
	label    string
}
type note struct {
	target *state
	left   bool
	label  string
}

type parser struct {
	diagram
	lines     []syntax.Line
	next      int
	maxEdges  int
	stack     []frame
	statesBy  map[string]*state
	classes   map[string][]string
	classDefs map[string]paint
	styles    map[string]paint
	links     map[string]stateLink
}

type frame struct {
	scope   *scope
	opening cursor
}

// Parse reads a state diagram and resolves its scopes and transition endpoints.
func Parse(in syntax.Input) (scene.Model, error) {
	p := parser{
		diagram: diagram{title: in.Title, root: newScope(nil)}, lines: in.Lines, maxEdges: in.MaxEdges,
		statesBy: make(map[string]*state), classes: make(map[string][]string), classDefs: make(map[string]paint),
		styles: make(map[string]paint), links: make(map[string]stateLink),
	}
	config, _ := in.Config["state"].(map[string]any)
	p.document = config["style"] == "document"
	switch width := config["wrappingWidth"].(type) {
	case float64:
		p.wrappingWidth = width
	case int:
		p.wrappingWidth = float64(width)
	}
	if p.maxEdges <= 0 {
		p.maxEdges = syntax.DefaultMaxEdges
	}
	p.stack = []frame{{scope: p.root}}
	header := cursor{line: syntax.Line{Number: in.HeaderLine, Text: in.Header}}
	header.space()
	start := header.pos
	if !header.keyword("stateDiagram-v2") && !header.keyword("stateDiagram") {
		return nil, header.at(start, "expected stateDiagram or stateDiagram-v2")
	}
	if err := p.parseLine(&header); err != nil {
		return nil, err
	}
	for p.next < len(p.lines) {
		line := p.line()
		if err := p.parseLine(&line); err != nil {
			return nil, err
		}
	}
	if len(p.stack) > 1 {
		f := p.stack[len(p.stack)-1]
		return nil, f.opening.here("unclosed composite state " + f.scope.owner.id)
	}
	for _, s := range p.states {
		s.classes = append(s.classes, p.classes[s.id]...)
		for _, class := range s.classes {
			s.paint.apply(p.classDefs[class])
		}
		s.paint.apply(p.styles[s.id])
		s.link = p.links[s.id]
	}
	return &p.diagram, nil
}

func newScope(owner *state) *scope {
	s := &scope{owner: owner, direction: "TB"}
	s.addRegion()
	return s
}

func (s *scope) addRegion() {
	key := "root"
	if s.owner != nil {
		key = "state:" + s.owner.id
	}
	s.regions = append(s.regions, &region{scope: s, key: key + ":" + strconv.Itoa(len(s.regions)+1)})
}

func (s *scope) id() string {
	if s.owner != nil {
		return s.owner.id
	}
	return "root"
}

func (p *parser) scope() *scope { return p.stack[len(p.stack)-1].scope }

func (p *parser) parseLine(c *cursor) error {
	for {
		c.space()
		switch {
		case c.done():
			return nil
		case c.take(";"):
		case c.take("}"):
			if len(p.stack) == 1 {
				return c.at(c.pos-1, "unmatched '}'")
			}
			p.stack = p.stack[:len(p.stack)-1]
		default:
			if err := p.statement(c); err != nil {
				return err
			}
		}
	}
}

func (p *parser) statement(c *cursor) error {
	switch {
	case c.keyword("state"):
		return p.declaration(c)
	case c.keyword("direction"):
		c.space()
		at := c.pos
		dir := strings.ToUpper(c.word())
		switch dir {
		case "TB", "BT", "RL", "LR":
			p.scope().direction = dir
		default:
			return c.at(at, "expected TB, BT, LR or RL")
		}
	case c.keyword("note"):
		return p.note(c)
	case c.keyword("accTitle"):
		return p.accessibility(c, true)
	case c.keyword("accDescr"):
		return p.accessibility(c, false)
	case c.keyword("classDef"):
		return p.style(c, "classDef")
	case c.keyword("class"):
		return p.style(c, "class")
	case c.keyword("style"):
		return p.style(c, "style")
	case c.keyword("click"):
		return p.click(c)
	case c.keyword("hide empty description"):
	case c.keyword("scale"):
		c.space()
		at := c.pos
		if _, err := strconv.ParseUint(c.word(), 10, 64); err != nil {
			return c.at(at, "expected a scale width")
		}
		if !c.keyword("width") {
			return c.here("expected 'width' after scale")
		}
	case !strings.HasPrefix(c.rest(), "-->") && c.take("--"):
		if p.scope() == p.root {
			return c.at(c.pos-2, "a concurrent region must belong to a composite state")
		}
		p.scope().addRegion()
	default:
		return p.stateOrTransition(c)
	}
	return c.end()
}

func (p *parser) declaration(c *cursor) error {
	var title string
	var err error
	c.space()
	quoted := strings.HasPrefix(c.rest(), `"`)
	if quoted {
		title, err = p.quoted(c)
		if err != nil {
			return err
		}
		if !c.keyword("as") {
			return c.here("expected 'as' before the state ID")
		}
	}
	ref, err := c.reference()
	if err != nil {
		return err
	}
	if ref.id == "[*]" {
		return ref.at("[*] is an endpoint of a transition")
	}
	if !quoted && c.keyword("as") {
		title, err = p.quoted(c)
		if err != nil {
			return err
		}
	}
	kind := ""
	c.space()
	if c.take("<<") || c.take("[[") {
		open := c.pos - 2
		close := ">>"
		if c.line.Text[open] == '[' {
			close = "]]"
		}
		kind = strings.ToLower(c.word())
		if (kind != "choice" && kind != "fork" && kind != "join") || !c.take(close) {
			return c.at(open, "expected a choice, fork or join stereotype")
		}
	}
	if c.take("{") {
		return p.composite(c, ref, title, kind)
	}
	desc := ""
	if c.take(":") {
		desc = c.text(p.scope() != p.root)
	}
	if err := c.end(); err != nil {
		return err
	}
	// The standalone name form is `ID`. Mermaid treats `state ID` as a no-op.
	if title != "" || desc != "" || kind != "" || ref.class != "" {
		s := p.mention(ref, "")
		if kind != "" {
			if s.body != nil {
				return ref.at("a composite state cannot be a " + kind)
			}
			s.kind = kind
		}
		s.addLabel(title)
		s.addLabel(desc)
		if s.body != nil && len(s.labels) > 1 {
			return ref.at("a composite state can only have one label")
		}
	}
	return nil
}

func (p *parser) composite(c *cursor, ref reference, title, kind string) error {
	opening := *c
	opening.pos--
	if kind != "" {
		return ref.at("a composite state cannot be a " + kind)
	}
	s := p.mention(ref, "")
	if s.kind != "" {
		return ref.at("a composite state cannot be a " + s.kind)
	}
	if s.body != nil && s.parent.scope != p.scope() {
		return ref.at("composite state cannot be reopened in another scope")
	}
	if len(s.labels) > 1 || len(s.labels) == 1 && title != "" {
		return ref.at("a composite state can only have one label")
	}
	s.addLabel(title)
	if s.body == nil {
		s.body = newScope(s)
	}
	p.stack = append(p.stack, frame{scope: s.body, opening: opening})
	return nil
}

func (p *parser) stateOrTransition(c *cursor) error {
	from, err := c.reference()
	if err != nil {
		return err
	}
	if !c.take("-->") {
		if from.id == "[*]" {
			return from.at("[*] is an endpoint of a transition")
		}
		s := p.mention(from, "")
		if c.take(":") {
			s.addLabel(c.text(p.scope() != p.root))
			if s.body != nil && len(s.labels) > 1 {
				return from.at("a composite state can only have one label")
			}
		}
		return c.end()
	}
	to, err := c.reference()
	if err != nil {
		return err
	}
	label := ""
	if c.take(":") {
		label = c.text(p.scope() != p.root)
	}
	if err := c.end(); err != nil {
		return err
	}
	if len(p.transitions) == p.maxEdges {
		err := from.at(fmt.Sprintf("state diagram exceeds the limit of %d transitions", p.maxEdges)).(*syntax.Error)
		err.Code = syntax.CodeLimit
		return err
	}
	p.transitions = append(p.transitions, transition{from: p.mention(from, "start"), to: p.mention(to, "end"), label: label})
	return nil
}

func (p *parser) mention(ref reference, endpoint string) *state {
	scope := p.scope()
	region := scope.regions[len(scope.regions)-1]
	key, id, kind := ref.id, ref.id, ""
	if ref.id == "[*]" {
		key = "\x00" + region.key + ":" + endpoint
		id = scope.id() + "_" + endpoint
		if len(scope.regions) > 1 {
			id += "_" + strconv.Itoa(len(scope.regions))
		}
		// In documents each terminal pseudostate belongs to its own
		// transition. Merging them adds an unintended join.
		if p.document && endpoint == "end" {
			region.ends++
			if region.ends > 1 {
				suffix := strconv.Itoa(region.ends)
				key += ":" + suffix
				id += suffix
			}
		}
		kind = endpoint
	}
	s := p.statesBy[key]
	if s == nil {
		s = &state{id: id, parent: region, kind: kind}
		p.statesBy[key] = s
		p.states = append(p.states, s)
	} else if scope != p.root && s.body == nil {
		s.parent = region
	}
	if ref.class != "" {
		s.classes = append(s.classes, ref.class)
	}
	return s
}

func (s *state) addLabel(label string) {
	if label != "" {
		s.labels = append(s.labels, label)
	}
}

func (p *parser) note(c *cursor) error {
	c.space()
	if strings.HasPrefix(c.rest(), `"`) {
		// Floating notes are accepted by the state grammar and carry no attachment.
		text, err := p.quoted(c)
		if err != nil {
			return err
		}
		if !c.keyword("as") {
			return c.here("expected 'as' before the note ID")
		}
		ref, err := c.reference()
		if err != nil {
			return err
		}
		if ref.id == "[*]" {
			return ref.at("expected a note ID")
		}
		s := p.mention(ref, "")
		if s.body != nil {
			return ref.at("a composite state cannot be a note")
		}
		s.kind = "note"
		s.addLabel(text)
		return c.end()
	}
	left := c.keyword("left")
	if !left && !c.keyword("right") || !c.keyword("of") {
		return c.here("expected 'left of' or 'right of' after note")
	}
	ref, err := c.reference()
	if err != nil {
		return err
	}
	if ref.id == "[*]" {
		return ref.at("expected a state ID for the note")
	}
	text := ""
	if c.take(":") {
		text = c.text(p.scope() != p.root)
	} else {
		if err := c.end(); err != nil {
			return err
		}
		var lines []string
		for p.next < len(p.lines) {
			line := p.line()
			if line.keyword("end") && line.keyword("note") && line.end() == nil {
				*c = line
				p.notes = append(p.notes, note{target: p.mention(ref, ""), left: left, label: strings.TrimSpace(strings.Join(lines, "\n"))})
				return nil
			}
			lines = append(lines, strings.TrimSpace(line.line.Text))
		}
		return ref.at("unclosed state note")
	}
	p.notes = append(p.notes, note{target: p.mention(ref, ""), left: left, label: text})
	return c.end()
}

func (p *parser) accessibility(c *cursor, title bool) error {
	if c.take(":") {
		if title {
			p.title = c.text(false)
		} else {
			p.description = c.text(false)
		}
		return c.end()
	}
	if title || !c.take("{") {
		return c.here("expected accessibility text")
	}
	opening := *c
	var lines []string
	for {
		if text, _, ok := strings.Cut(c.rest(), "}"); ok {
			lines = append(lines, strings.TrimSpace(text))
			c.pos += len(text) + 1
			p.description = strings.TrimSpace(strings.Join(lines, "\n"))
			return c.end()
		}
		lines = append(lines, strings.TrimSpace(c.rest()))
		if p.next == len(p.lines) {
			return opening.at(opening.pos-1, "unclosed accessibility description")
		}
		*c = p.line()
	}
}

func (p *parser) click(c *cursor) error {
	ref, err := c.reference()
	if err != nil {
		return err
	}
	c.keyword("href")
	url, err := c.quoted()
	if err != nil {
		return err
	}
	c.space()
	var tooltip string
	if strings.HasPrefix(c.rest(), `"`) {
		tooltip, err = c.quoted()
		if err != nil {
			return err
		}
	}
	p.links[ref.id] = stateLink{url: url, tooltip: tooltip}
	return c.end()
}

func (p *parser) quoted(c *cursor) (string, error) {
	if !c.take(`"`) {
		return "", c.here("expected a quoted string")
	}
	opening := *c
	opening.pos--
	part, closed := c.quotePart()
	if closed {
		return part, nil
	}
	var b strings.Builder
	b.WriteString(part)
	for p.next < len(p.lines) {
		*c = p.line()
		b.WriteByte('\n')
		part, closed = c.quotePart()
		b.WriteString(part)
		if closed {
			return b.String(), nil
		}
	}
	return "", opening.here("unclosed quoted string")
}

func (p *parser) line() cursor {
	line := p.lines[p.next]
	p.next++
	return cursor{line: line}
}
