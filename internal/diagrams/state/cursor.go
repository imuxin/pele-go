package state

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
)

type reference struct {
	id, class string
	start     cursor
}

func (r reference) at(message string) error { return r.start.here(message) }

type cursor struct {
	line syntax.Line
	pos  int
}

func (c *cursor) rest() string { return c.line.Text[c.pos:] }

func (c *cursor) space() {
	c.pos = len(c.line.Text) - len(strings.TrimLeftFunc(c.rest(), unicode.IsSpace))
}

func (c *cursor) take(text string) bool {
	c.space()
	if !strings.HasPrefix(c.rest(), text) {
		return false
	}
	c.pos += len(text)
	return true
}

func (c *cursor) keyword(text string) bool {
	c.space()
	rest := c.rest()
	if len(rest) < len(text) || !strings.EqualFold(rest[:len(text)], text) {
		return false
	}
	after := rest[len(text):]
	if r, _ := utf8.DecodeRuneInString(after); after != "" && !unicode.IsSpace(r) && !strings.ContainsRune(":{};", r) {
		return false
	}
	c.pos += len(text)
	return true
}

func (c *cursor) word() string { return c.identifier(false) }

func (c *cursor) identifier(stateID bool) string {
	start := c.pos
	for c.pos < len(c.line.Text) {
		r, width := utf8.DecodeRuneInString(c.rest())
		if !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r) && r != '_' && r != '.' && !(stateID && r == '/') {
			break
		}
		c.pos += width
	}
	return c.line.Text[start:c.pos]
}

func (c *cursor) reference() (reference, error) {
	c.space()
	ref := reference{start: *c}
	if c.take("[*]") {
		ref.id = "[*]"
	} else if ref.id = c.identifier(true); ref.id == "" {
		return ref, c.here("expected a state ID or [*]")
	}
	if c.take(":::") {
		c.space()
		ref.class = c.word()
		if ref.class == "" {
			return ref, c.here("expected a class after ':::'")
		}
	}
	return ref, nil
}

func (c *cursor) quoted() (string, error) {
	if !c.take(`"`) {
		return "", c.here("expected a quoted string")
	}
	start := c.pos - 1
	if text, closed := c.quotePart(); closed {
		return text, nil
	}
	return "", c.at(start, "unclosed quoted string")
}

// quotePart scans one physical line after the opening quote or a line break.
func (c *cursor) quotePart() (text string, closed bool) {
	rest := c.rest()
	if end := strings.IndexByte(rest, '"'); end >= 0 {
		c.pos += end + 1
		return rest[:end], true
	}
	c.pos = len(c.line.Text)
	return rest, false
}

func (c *cursor) text(endsAtBrace bool) string {
	start := c.pos
	braces := 0
text:
	for c.pos < len(c.line.Text) {
		switch c.line.Text[c.pos] {
		case '%':
			if strings.HasPrefix(c.rest(), "%%") {
				break text
			}
		case '#', '&':
			if width := entityWidth(c.rest()); width > 0 {
				c.pos += width
				continue
			}
		case ';':
			break text
		case '{':
			braces++
		case '}':
			if endsAtBrace && braces == 0 {
				break text
			}
			braces = max(0, braces-1)
		}
		c.pos++
	}
	return strings.TrimSpace(c.line.Text[start:c.pos])
}

func entityWidth(s string) int {
	start := 1
	if strings.HasPrefix(s, "&#") {
		start++
	}
	for i := start; i < len(s); i++ {
		ch := s[i]
		if ch == ';' && i > start {
			return i + 1
		}
		if !(ch >= '0' && ch <= '9' || ch >= 'a' && ch <= 'z' || ch >= 'A' && ch <= 'Z') {
			break
		}
	}
	return 0
}

func (c *cursor) done() bool {
	return c.rest() == "" || strings.HasPrefix(c.rest(), "%%") || strings.HasPrefix(c.rest(), "#")
}

func (c *cursor) end() error {
	c.space()
	if c.done() || strings.HasPrefix(c.rest(), ";") || strings.HasPrefix(c.rest(), "}") {
		return nil
	}
	return c.here("unexpected text after the state statement")
}

func (c cursor) here(message string) error { return c.at(c.pos, message) }

func (c cursor) at(pos int, message string) error {
	return syntax.At(c.line, utf8.RuneCountInString(c.line.Text[:pos])+1, message)
}
