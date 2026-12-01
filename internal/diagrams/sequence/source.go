package sequence

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
)

type position struct {
	line syntax.Line
	byte int
}

func (p position) after(text string) position {
	p.byte += len(text)
	return p
}

func (p position) diagnostic(code, message string) error {
	column := utf8.RuneCountInString(p.line.Text[:p.byte]) + 1
	err := syntax.At(p.line, column, message).(*syntax.Error)
	err.Code = code
	err.Type, err.MermaidType = "sequence", "sequence"
	return err
}

func (p position) syntax(message string) error { return p.diagnostic(syntax.CodeSyntax, message) }

func (p position) semantic(message string) error { return p.diagnostic(syntax.CodeSemantic, message) }

type sourcePart struct {
	text string
	at   position
}

func (s sourcePart) suffix(n int) sourcePart {
	return sourcePart{s.text[n:], s.at.after(s.text[:n])}
}

func (s sourcePart) trimmed() sourcePart {
	text := strings.TrimLeftFunc(s.text, unicode.IsSpace)
	s = s.suffix(len(s.text) - len(text))
	s.text = strings.TrimRightFunc(text, unicode.IsSpace)
	return s
}

type sourceCursor struct {
	lines      []syntax.Line
	row, index int
}

func (c sourceCursor) point() position { return position{c.lines[c.row], c.index} }

func (c sourceCursor) rest() string { return c.lines[c.row].Text[c.index:] }

func (c *sourceCursor) skipSpace() {
	rest := c.rest()
	c.index += len(rest) - len(strings.TrimLeftFunc(rest, func(r rune) bool {
		return r == '\ufeff' || unicode.IsSpace(r)
	}))
}

func (c *sourceCursor) nextLine() {
	c.row++
	c.index = 0
}

func (c *sourceCursor) nextStatement() bool {
	for c.row < len(c.lines) {
		c.skipSpace()
		rest := c.rest()
		switch {
		case rest == "", rest[0] == '%', rest[0] == '#':
			c.nextLine()
		case rest[0] == ';':
			c.index++
		default:
			return true
		}
	}
	return false
}

var labelEntity = regexp.MustCompile("^(?:&#[xX][0-9A-Fa-f]+|&?#[A-Za-z0-9_]+|&[A-Za-z][A-Za-z0-9]*);")

func entityLength(text string) int {
	if text[0] != '#' && text[0] != '&' {
		return 0
	}
	return len(labelEntity.FindString(text))
}

func statementEnd(text string, literalHash bool) int {
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case ';':
			return i
		case '#', '&':
			if n := entityLength(text[i:]); n > 0 {
				i += n - 1
			} else if text[i] == '#' && !literalHash {
				return i
			}
		case '%':
			if strings.HasPrefix(text[i:], "%%") && (i == 0 || unicode.IsSpace(lastRune(text[:i]))) {
				return i
			}
		}
	}
	return len(text)
}

func lastRune(text string) rune {
	r, _ := utf8.DecodeLastRuneInString(text)
	return r
}

func (c *sourceCursor) take() sourcePart { return c.takeUntil(statementEnd(c.rest(), false)) }

func (c *sourceCursor) takeUntil(n int) sourcePart {
	part := sourcePart{c.rest()[:n], c.point()}
	c.index += n
	return part.trimmed()
}

// braced reads a participant mapping, menu object, or accessibility block.
func (c *sourceCursor) braced(object bool) (string, error) {
	opening := c.point()
	c.index++
	depth := 1
	var body strings.Builder
	for c.row < len(c.lines) {
		rest := c.rest()
		for i := 0; i < len(rest); i++ {
			switch rest[i] {
			case '"', '\'':
				if object && (i == 0 || strings.ContainsRune(" \t:{,[", rune(rest[i-1]))) {
					n := quotedLength(rest[i:])
					if n == 0 {
						return "", c.point().after(rest[:i]).syntax("Unterminated quoted value.")
					}
					i += n - 1
				}
			case '{':
				if object {
					depth++
				}
			case '}':
				depth--
				if depth == 0 {
					body.WriteString(rest[:i])
					c.index += i + 1
					return body.String(), nil
				}
			}
		}
		body.WriteString(rest)
		body.WriteByte('\n')
		c.nextLine()
	}
	return "", opening.syntax("Unterminated braced sequence statement.")
}

func quotedLength(text string) int {
	quote := text[0]
	for i := 1; i < len(text); i++ {
		if quote == '"' && text[i] == '\\' {
			i++
			continue
		}
		if text[i] == quote {
			if quote == '\'' && i+1 < len(text) && text[i+1] == '\'' {
				i++
				continue
			}
			return i + 1
		}
	}
	return 0
}

func keyword(text string) (string, int) {
	n := strings.IndexFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || r == ':' || r == '{' || r == ';'
	})
	if n < 0 {
		n = len(text)
	}
	return strings.ToLower(text[:n]), n
}
