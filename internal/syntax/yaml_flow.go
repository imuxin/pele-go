package syntax

import (
	"strconv"
	"strings"
	"unicode/utf8"
)

// yamlFlow reads inline collections and quoted scalars directly from the source.
type yamlFlow struct {
	r   *yamlReader
	pos int
}

func (p *yamlFlow) value(depth int) (any, error) {
	p.skip()
	if depth > maxYAMLDepth {
		return nil, p.r.fail(p.pos, "YAML nesting is too deep.")
	}
	switch p.peek() {
	case '{':
		return p.mapping(depth)
	case '[':
		return p.sequence(depth)
	case '"', '\'':
		return p.quoted()
	case 0, ',', ']', '}':
		return nil, p.r.fail(p.pos, "Expected a YAML value.")
	case '&', '*', '!', '%', '@', '`', '|', '>', '?':
		return nil, p.r.fail(p.pos, "Invalid YAML flow value.")
	default:
		return p.plain()
	}
}

func (p *yamlFlow) mapping(depth int) (map[string]any, error) {
	out := make(map[string]any)
	p.pos++
	for {
		p.skip()
		switch p.peek() {
		case '}':
			p.pos++
			return out, nil
		case 0:
			return nil, p.r.fail(p.pos, "Unterminated YAML flow mapping.")
		}
		keyPos := p.pos
		key, err := p.value(depth + 1)
		if err != nil {
			return nil, err
		}
		switch key.(type) {
		case map[string]any, []any:
			return nil, p.r.fail(keyPos, "Expected a scalar YAML mapping key.")
		}

		var value any
		p.skip()
		if p.peek() == ':' {
			p.pos++
			p.skip()
			if p.peek() != ',' && p.peek() != '}' {
				value, err = p.value(depth + 1)
				if err != nil {
					return nil, err
				}
			}
		}
		out[yamlKey(key)] = value
		if err := p.entryEnd('}'); err != nil {
			return nil, err
		}
	}
}

func (p *yamlFlow) sequence(depth int) ([]any, error) {
	out := []any{}
	p.pos++
	for {
		p.skip()
		switch p.peek() {
		case ']':
			p.pos++
			return out, nil
		case 0:
			return nil, p.r.fail(p.pos, "Unterminated YAML flow sequence.")
		}
		value, err := p.value(depth + 1)
		if err != nil {
			return nil, err
		}
		out = append(out, value)
		if err := p.entryEnd(']'); err != nil {
			return nil, err
		}
	}
}

func (p *yamlFlow) entryEnd(close byte) error {
	p.skip()
	switch p.peek() {
	case ',':
		p.pos++
	case close, 0:
		// The enclosing collection handles its closing delimiter and EOF.
	default:
		return p.r.fail(p.pos, "Expected a comma or the end of the YAML collection.")
	}
	return nil
}

func (p *yamlFlow) plain() (any, error) {
	s := p.r.text
	start := p.pos
	for p.pos < len(s) {
		ch := s[p.pos]
		if strings.IndexByte(",[]{}", ch) >= 0 || p.comment() {
			break
		}
		if ch == ':' && (p.pos+1 == len(s) || strings.IndexByte(" \t\n,[]{}", s[p.pos+1]) >= 0) {
			break
		}
		p.pos++
	}
	if p.pos == start {
		return nil, p.r.fail(start, "Expected a YAML scalar.")
	}

	plain := strings.Trim(s[start:p.pos], " \t\n")
	if !strings.ContainsRune(plain, '\n') {
		return yamlScalar(plain), nil
	}
	var text strings.Builder
	breaks := 0
	for row := range strings.SplitSeq(plain, "\n") {
		if part := strings.Trim(row, " \t"); part != "" {
			if breaks > 0 {
				writeFoldedBreak(&text, breaks)
			}
			text.WriteString(part)
			breaks = 0
		}
		breaks++
	}
	return yamlScalar(text.String()), nil
}

func (p *yamlFlow) quoted() (string, error) {
	s := p.r.text
	quote := p.peek()
	p.pos++
	var text strings.Builder
	for p.pos < len(s) {
		ch := s[p.pos]
		switch {
		case ch == quote:
			p.pos++
			if quote != '\'' || p.peek() != quote {
				return text.String(), nil
			}
			text.WriteByte(quote)
			p.pos++
		case ch == '\\' && quote == '"':
			if err := p.escape(&text); err != nil {
				return "", err
			}
		case ch == '\n':
			breaks := 0
			for p.peek() == '\n' {
				p.pos = skipYAMLBlanks(s, p.pos+1)
				breaks++
			}
			writeFoldedBreak(&text, breaks)
		case yamlBlank(ch):
			start := p.pos
			p.pos = skipYAMLBlanks(s, p.pos)
			if p.peek() != '\n' {
				text.WriteString(s[start:p.pos])
			}
		default:
			text.WriteByte(ch)
			p.pos++
		}
	}
	return "", p.r.fail(p.pos, "Unterminated YAML quoted scalar.")
}

var yamlEscapes = map[byte]rune{
	'0': 0, 'a': '\a', 'b': '\b', 't': '\t', 'n': '\n', 'v': '\v', 'f': '\f', 'r': '\r', 'e': 0x1b,
	' ': ' ', '"': '"', '/': '/', '\\': '\\', 'N': 0x85, '_': 0xa0, 'L': 0x2028, 'P': 0x2029,
}

func (p *yamlFlow) escape(text *strings.Builder) error {
	s := p.r.text
	start := p.pos
	p.pos++
	ch := p.peek()
	if ch == '\n' {
		p.pos = skipYAMLBlanks(s, p.pos+1)
		return nil
	}
	if value, ok := yamlEscapes[ch]; ok {
		text.WriteRune(value)
		p.pos++
		return nil
	}

	width := 0
	switch ch {
	case 'x':
		width = 2
	case 'u':
		width = 4
	case 'U':
		width = 8
	default:
		return p.r.fail(start, "Unknown YAML escape sequence.")
	}
	p.pos++
	if p.pos+width > len(s) {
		return p.r.fail(start, "Incomplete YAML Unicode escape.")
	}
	code, err := strconv.ParseUint(s[p.pos:p.pos+width], 16, 32)
	if err != nil || !utf8.ValidRune(rune(code)) {
		return p.r.fail(start, "Invalid YAML Unicode escape.")
	}
	text.WriteRune(rune(code))
	p.pos += width
	return nil
}

func (p *yamlFlow) peek() byte {
	if p.pos >= len(p.r.text) {
		return 0
	}
	return p.r.text[p.pos]
}

func (p *yamlFlow) comment() bool {
	if p.peek() != '#' {
		return false
	}
	return p.pos == 0 || strings.IndexByte(" \t\n", p.r.text[p.pos-1]) >= 0
}

func (p *yamlFlow) skip() {
	s := p.r.text
	for p.pos < len(s) {
		ch := s[p.pos]
		if ch == '\n' || yamlBlank(ch) {
			p.pos++
		} else if p.comment() {
			end := strings.IndexByte(s[p.pos:], '\n')
			if end < 0 {
				p.pos = len(s)
				return
			}
			p.pos += end
		} else {
			return
		}
	}
}
