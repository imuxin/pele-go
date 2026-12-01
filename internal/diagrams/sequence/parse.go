package sequence

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

// Parse reads a Mermaid sequence diagram using the original source positions.
func Parse(in syntax.Input) (scene.Model, error) {
	lines := make([]syntax.Line, 1, len(in.Lines)+1)
	lines[0] = syntax.Line{Number: in.HeaderLine, Text: in.Header}
	p := parser{
		sourceCursor: sourceCursor{lines: append(lines, in.Lines...)},
		model:        diagram{settings: readSettings(in.Config)},
		participants: make(map[string]int), maxEdges: in.MaxEdges,
		numbers: numbering{next: 100, step: 100},
	}
	if p.maxEdges <= 0 {
		p.maxEdges = syntax.DefaultMaxEdges
	}
	p.model.title = p.caption(in.Title)
	p.skipSpace()
	word, n := keyword(p.rest())
	if word != "sequencediagram" {
		return nil, p.point().syntax("Expected the sequenceDiagram header.")
	}
	p.index += n
	for p.nextStatement() {
		if err := p.statement(); err != nil {
			return nil, err
		}
	}
	if p.pending.name != "" {
		return nil, p.pending.unmatched()
	}
	if len(p.blocks) != 0 {
		unclosed := p.blocks[len(p.blocks)-1]
		return nil, unclosed.at.syntax(fmt.Sprintf("Unclosed %s block. Expected end.", unclosed.kind))
	}
	return p.model, nil
}

type parser struct {
	sourceCursor
	model        diagram
	participants map[string]int
	blocks       []openBlock
	pending      lifecycle
	active       []int
	numbers      numbering
	messages     int
	maxEdges     int
}

type openBlock struct {
	kind  string
	index int
	at    position
}

func (p *parser) statement() error {
	at := p.point()
	word, n := keyword(p.rest())
	tail := strings.TrimLeftFunc(p.rest()[n:], unicode.IsSpace)
	if p.inBox() {
		if word != "participant" && word != "actor" && word != "end" {
			return at.syntax("Expected a participant declaration or end in the box.")
		}
	} else if _, size := arrowAt(strings.TrimSpace(strings.TrimPrefix(tail, "()"))); size != 0 {
		// Keywords such as Link also occur as participant identifiers.
		return p.message(p.take())
	}
	switch word {
	case "participant", "actor":
		p.index += n
		return p.declare(word, false)
	case "create":
		p.index += n
		p.skipSpace()
		kind, length := keyword(p.rest())
		if kind != "participant" && kind != "actor" {
			return p.point().syntax("Expected participant or actor after create.")
		}
		p.index += length
		return p.declare(kind, true)
	case "accdescr":
		p.index += n
		return p.accessibleDescription()
	case "box", "rect":
		p.index += n
		return p.fragment(word, at, p.paintBody())
	case "links", "link", "properties", "details":
		p.index += n
		return p.menu(word)
	}
	if !isCommand(word) {
		return p.message(p.take())
	}
	p.index += n
	body := p.take()
	switch word {
	case "destroy":
		return p.destroy(body)
	case "activate", "deactivate":
		return p.activation(word, body)
	case "note":
		return p.note(body)
	case "autonumber":
		return p.numbers.update(body)
	case "title":
		value := strings.TrimSpace(strings.TrimPrefix(body.text, ":"))
		if value != "" {
			p.model.title = p.caption(value)
		}
	case "acctitle":
		if !strings.HasPrefix(body.text, ":") {
			return body.at.syntax("Expected ':' after accTitle.")
		}
		p.model.accTitle = strings.TrimSpace(body.text[1:])
	default:
		return p.fragment(word, at, body)
	}
	return nil
}

func isCommand(word string) bool {
	switch word {
	case "destroy", "activate", "deactivate", "note", "autonumber", "title", "acctitle",
		"loop", "alt", "opt", "par", "par_over", "critical", "break", "else", "and", "option", "end":
		return true
	}
	return false
}

func (p *parser) caption(raw string) caption {
	text := strings.TrimSpace(raw)
	wrap := p.model.settings.wrap
	if prefix, rest, ok := strings.Cut(strings.TrimPrefix(text, ":"), ":"); ok {
		switch prefix {
		case "wrap":
			text, wrap = strings.TrimSpace(rest), true
		case "nowrap":
			text, wrap = strings.TrimSpace(rest), false
		}
	}
	return caption{text, wrap}
}

func (p *parser) accessibleDescription() error {
	p.skipSpace()
	if strings.HasPrefix(p.rest(), ":") {
		p.index++
		p.model.description = p.takeUntil(statementEnd(p.rest(), true)).text
		return nil
	}
	opening := p.point()
	for p.rest() == "" && p.row+1 < len(p.lines) {
		p.nextLine()
		p.skipSpace()
	}
	if !strings.HasPrefix(p.rest(), "{") {
		return opening.syntax("Expected ':' or '{' after accDescr.")
	}
	body, err := p.braced(false)
	if err != nil {
		return err
	}
	if trailing := p.take(); trailing.text != "" {
		return trailing.at.syntax("Expected a statement separator after accDescr.")
	}
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(line)
	}
	p.model.description = strings.TrimSpace(strings.Join(lines, "\n"))
	return nil
}

func (p *parser) inBox() bool {
	return len(p.blocks) != 0 && p.blocks[len(p.blocks)-1].kind == "box"
}

func (p *parser) fragment(word string, at position, body sourcePart) error {
	switch word {
	case "end", "else", "and", "option":
		return p.endOrBranch(word, at, body)
	case "box":
		fill, title := boxColor(body.text)
		p.blocks = append(p.blocks, openBlock{word, len(p.model.boxes), at})
		p.model.boxes = append(p.model.boxes, participantBox{p.caption(title), fill})
	default:
		e := event{kind: openEvent, block: word, label: p.caption(body.text)}
		if word == "par_over" {
			e.block = "par"
		}
		if word == "rect" {
			e.label = caption{}
			if fill := strings.Join(strings.Fields(body.text), " "); fill != "" && scene.ValidColor(fill) {
				e.fill = fill
			}
		}
		p.blocks = append(p.blocks, openBlock{e.block, len(p.model.events), at})
		p.model.events = append(p.model.events, e)
	}
	return nil
}

func (p *parser) endOrBranch(word string, at position, body sourcePart) error {
	if len(p.blocks) == 0 {
		return at.syntax(fmt.Sprintf("Unexpected %s outside a block.", word))
	}
	frame := p.blocks[len(p.blocks)-1]
	if word == "end" {
		if body.text != "" {
			return body.at.syntax("Expected a statement separator after end.")
		}
		p.blocks = p.blocks[:len(p.blocks)-1]
		if frame.kind != "box" {
			p.model.events = append(p.model.events, event{kind: closeEvent, opening: frame.index})
		}
		return nil
	}
	if !((word == "else" && frame.kind == "alt") || (word == "and" && frame.kind == "par") || (word == "option" && frame.kind == "critical")) {
		return at.syntax(fmt.Sprintf("Unexpected %s in a %s block.", word, frame.kind))
	}
	p.model.events = append(p.model.events, event{kind: branchEvent, opening: frame.index, label: p.caption(body.text)})
	return nil
}

func (p *parser) paintBody() sourcePart {
	p.skipSpace()
	rest := p.rest()
	if strings.HasPrefix(rest, "#") {
		end := strings.IndexFunc(rest, func(r rune) bool { return r == ';' || unicode.IsSpace(r) })
		if end < 0 {
			end = len(rest)
		}
		if scene.ValidColor(rest[:end]) {
			return p.takeUntil(end + statementEnd(rest[end:], false))
		}
	}
	return p.take()
}

func boxColor(text string) (fill, title string) {
	n := strings.IndexFunc(text, unicode.IsSpace)
	if n < 0 {
		n = len(text)
	}
	if open := strings.IndexByte(text[:n], '('); open >= 0 {
		if close := strings.IndexByte(text[open:], ')'); close >= 0 {
			n = open + close + 1
		}
	}
	color := strings.Join(strings.Fields(text[:n]), " ")
	if scene.ValidColor(color) {
		return color, strings.TrimSpace(text[n:])
	}
	return "", text
}
