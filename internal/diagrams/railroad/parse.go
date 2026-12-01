// Package railroad parses and lays out Mermaid railroad diagrams.
package railroad

import (
	"math"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type nodeKind uint8

const (
	terminal nodeKind = iota
	reference
	special
	sequence
	choice
	optional
	repetition
	predicate
)

type expression struct {
	kind     nodeKind
	text     string
	children []*expression
	min, max float64
}

type rule struct {
	name       string
	definition *expression
}

type model struct {
	title, accTitle, description string
	rules                        []rule
	settings                     settings
}

// Parse reads the four railroad notations into the same rule model.
func Parse(in syntax.Input) (scene.Model, error) {
	p := newParser(in)
	if err := p.header(in.MermaidType); err != nil {
		return nil, err
	}
	m := model{settings: readSettings(in.Config)}
metadata:
	for {
		switch p.current.kind {
		case titleToken:
			m.title = p.title()
		case accTitleToken:
			m.accTitle = normalizeMetadata(p.take().text)
		case descriptionToken:
			m.description = normalizeMetadata(p.take().text)
		case descriptionBlock:
			var lines []string
			for line := range strings.SplitSeq(p.take().text, "\n") {
				if line = normalizeMetadata(line); line != "" {
					lines = append(lines, line)
				}
			}
			m.description = strings.Join(lines, "\n")
		default:
			break metadata
		}
	}
	if m.title == "" {
		m.title = in.Title
	}
	for p.current.kind != endToken {
		parsed, err := p.rule()
		if err != nil {
			return nil, err
		}
		m.rules = append(m.rules, parsed)
	}
	return &m, nil
}

func (p *parser) rule() (rule, error) {
	name, err := p.expect(nameToken)
	if err != nil {
		return rule{}, err
	}
	switch p.notation {
	case ebnf:
		if !p.accept("=") && !p.accept("::=") {
			return rule{}, p.expected(`"=" or "::="`)
		}
	case peg:
		if _, err := p.expect("<-"); err != nil {
			return rule{}, err
		}
	default:
		if _, err := p.expect("="); err != nil {
			return rule{}, err
		}
	}
	var definition *expression
	if p.notation == native {
		definition, err = p.constructor()
	} else {
		definition, err = p.alternatives()
	}
	if err != nil {
		return rule{}, err
	}
	if _, err = p.expect(";"); err != nil {
		return rule{}, err
	}
	return rule{name: name.text, definition: definition}, nil
}

func (p *parser) constructor() (*expression, error) {
	name, err := p.expect(constructorToken)
	if err != nil {
		return nil, err
	}
	if _, err = p.expect("("); err != nil {
		return nil, err
	}
	var result *expression
	switch name.text {
	case "terminal", "nonterminal", "special":
		argument, err := p.expect(stringToken)
		if err != nil {
			return nil, err
		}
		kind := terminal
		switch name.text {
		case "nonterminal":
			kind = reference
		case "special":
			kind = special
		}
		result = &expression{kind: kind, text: p.stringValue(argument.text)}
	default:
		child, err := p.constructor()
		if err != nil {
			return nil, err
		}
		switch name.text {
		case "sequence", "choice":
			children := []*expression{child}
			for p.accept(",") {
				child, err := p.constructor()
				if err != nil {
					return nil, err
				}
				children = append(children, child)
			}
			kind := sequence
			if name.text == "choice" {
				kind = choice
			}
			result = composite(kind, children)
		case "optional":
			result = option(child)
		case "oneOrMore":
			result = repeat(child, 1, math.Inf(1))
		case "zeroOrMore":
			result = repeat(child, 0, math.Inf(1))
		}
	}
	if _, err = p.expect(")"); err != nil {
		return nil, err
	}
	return result, nil
}

func (p *parser) alternatives() (*expression, error) {
	separator := tokenKind("/")
	if p.notation == ebnf {
		separator = "|"
	}
	var branches []*expression
	for {
		branch, err := p.concatenation()
		if err != nil {
			return nil, err
		}
		branches = append(branches, branch)
		if !p.accept(separator) {
			return composite(choice, branches), nil
		}
	}
}

func (p *parser) concatenation() (*expression, error) {
	var terms []*expression
	for {
		term, err := p.term()
		if err != nil {
			return nil, err
		}
		terms = append(terms, term)
		if p.notation == ebnf && p.accept(",") {
			continue
		}
		switch p.current.kind {
		case nameToken, stringToken, specialToken, numericToken, countToken, "(", "[", "{", ".", "&", "!":
			continue
		default:
			return composite(sequence, terms), nil
		}
	}
}

func (p *parser) term() (*expression, error) {
	var prefix string
	if p.current.kind == countToken || p.current.kind == "&" || p.current.kind == "!" {
		prefix = p.take().text
	}
	base, err := p.primary()
	if err != nil {
		return nil, err
	}
	switch p.notation {
	case abnf:
		if prefix != "" {
			base = counted(base, prefix)
		}
	case peg:
		base = p.suffix(base)
		if prefix != "" {
			base = &expression{kind: predicate, text: prefix, children: []*expression{base}}
		}
	case ebnf:
		for {
			switch p.current.kind {
			case "-":
				p.take()
				exception, err := p.primary()
				if err != nil {
					return nil, err
				}
				base = composite(sequence, []*expression{base, {kind: terminal, text: "-"}, exception})
			case "?", "*", "+":
				base = p.suffix(base)
			default:
				return base, nil
			}
		}
	}
	return base, nil
}

func (p *parser) primary() (*expression, error) {
	switch p.current.kind {
	case nameToken:
		return &expression{kind: reference, text: p.take().text}, nil
	case stringToken:
		return &expression{kind: terminal, text: p.stringValue(p.take().text)}, nil
	case numericToken:
		return &expression{kind: terminal, text: p.take().text}, nil
	case specialToken:
		text := p.take().text
		return &expression{kind: special, text: strings.TrimSpace(text[1 : len(text)-1])}, nil
	case ".":
		return &expression{kind: special, text: p.take().text}, nil
	case "(", "[", "{":
		open := p.take().kind
		close := tokenKind(")")
		switch open {
		case "[":
			close = "]"
		case "{":
			close = "}"
		}
		child, err := p.alternatives()
		if err != nil {
			return nil, err
		}
		if _, err := p.expect(close); err != nil {
			return nil, err
		}
		switch open {
		case "[":
			child = option(child)
		case "{":
			child = repeat(child, 0, math.Inf(1))
		}
		return child, nil
	}
	switch p.notation {
	case abnf:
		return nil, p.expected("a string, numeric value, rule name, or opening bracket")
	case peg:
		return nil, p.expected("a literal, rule name, dot, or opening parenthesis")
	default:
		return nil, p.expected("a terminal, rule name, special sequence, or opening bracket")
	}
}

func (p *parser) suffix(base *expression) *expression {
	switch {
	case p.accept("?"):
		return option(base)
	case p.accept("*"):
		return repeat(base, 0, math.Inf(1))
	case p.accept("+"):
		return repeat(base, 1, math.Inf(1))
	default:
		return base
	}
}

func counted(child *expression, count string) *expression {
	low, high, bounds := strings.Cut(count, "*")
	var min float64
	if low != "" {
		min, _ = strconv.ParseFloat(low, 64) // The scanner guarantees digits. Overflow is displayed as ∞.
	}
	max := min
	if bounds {
		max = math.Inf(1)
		if high != "" {
			max, _ = strconv.ParseFloat(high, 64)
		}
	}
	if min == 0 && max == 1 {
		return option(child)
	}
	return repeat(child, min, max)
}

func option(child *expression) *expression {
	return &expression{kind: optional, children: []*expression{child}}
}

func repeat(child *expression, min, max float64) *expression {
	return &expression{kind: repetition, children: []*expression{child}, min: min, max: max}
}

func composite(kind nodeKind, children []*expression) *expression {
	if len(children) == 1 {
		return children[0]
	}
	return &expression{kind: kind, children: children}
}

func (p *parser) title() string {
	text := normalizeMetadata(p.take().text)
	if len(text) > 0 && (text[0] == '"' || text[0] == '\'') && text[len(text)-1] == text[0] {
		return p.stringValue(text)
	}
	return text
}

func (p *parser) stringValue(raw string) string {
	if len(raw) < 2 {
		return ""
	}
	text := raw[1 : len(raw)-1]
	if p.notation == abnf || !strings.ContainsRune(text, '\\') {
		return text
	}
	var decoded strings.Builder
	for i := 0; i < len(text); i++ {
		c := text[i]
		if c == '\\' && i+1 < len(text) {
			i++
			c = text[i]
			switch c {
			case 'n':
				c = '\n'
			case 'r':
				c = '\r'
			case 't':
				c = '\t'
			}
		}
		decoded.WriteByte(c)
	}
	return decoded.String()
}
