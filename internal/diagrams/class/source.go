package class

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
)

// source keeps byte offsets for reading and uses the original physical lines for diagnostics.
type source struct {
	lines   []syntax.Line
	row, at int
}

func (s source) more() bool   { return s.row < len(s.lines) }
func (s source) rest() string { return s.lines[s.row].Text[s.at:] }
func (s *source) next()       { s.row++; s.at = 0 }

func (s *source) space() {
	text := s.rest()
	s.at += len(text) - len(strings.TrimLeftFunc(text, sourceSpace))
}

func sourceSpace(r rune) bool { return unicode.IsSpace(r) || r == '\ufeff' }

func (s *source) end() bool {
	s.space()
	return s.rest() == "" || strings.HasPrefix(s.rest(), "%%")
}

func (s *source) has(prefix string) bool {
	s.space()
	return strings.HasPrefix(s.rest(), prefix)
}

func (s *source) take(prefix string) bool {
	if !s.has(prefix) {
		return false
	}
	s.at += len(prefix)
	return true
}

func (s *source) keyword(word string) bool {
	s.space()
	rest, ok := strings.CutPrefix(s.rest(), word)
	if !ok || startsName(rest) {
		return false
	}
	s.at += len(word)
	return true
}

func startsName(text string) bool {
	r, _ := utf8.DecodeRuneInString(text)
	return nameRune(r)
}

func nameRune(r rune) bool {
	return r == '_' || r == '-' || unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r)
}

func (s *source) word() string {
	s.space()
	text := s.rest()
	for at, r := range text {
		if !nameRune(r) {
			s.at += at
			return text[:at]
		}
	}
	s.at += len(text)
	return text
}

func (s source) error(message string) *syntax.Error {
	line := s.lines[s.row]
	return syntax.At(line, utf8.RuneCountInString(line.Text[:s.at])+1, message).(*syntax.Error)
}

func (s *source) name() (string, error) {
	s.space()
	start := *s
	if s.has("`") {
		name, err := s.quoted('`')
		if err == nil && strings.TrimSpace(name) == "" {
			err = start.error("Expected a nonempty class or namespace name.")
		}
		return name, err
	}
	text := s.rest()
	end := 0
	for at, r := range text {
		if r == '.' {
			if at == 0 || !startsName(text[at+1:]) {
				break
			}
		} else if !nameRune(r) || r == '-' && strings.HasPrefix(text[at:], "--") {
			break
		}
		end = at + utf8.RuneLen(r)
	}
	if end == 0 {
		return "", start.error("Expected a class or namespace name.")
	}
	s.at += end
	return text[:end], nil
}

func (s *source) className() (className, error) {
	name, err := s.name()
	result := className{id: name}
	if err != nil || !s.has("~") {
		return result, err
	}
	start := *s
	s.at++
	typeArgs, _, closed := strings.Cut(s.rest(), "~")
	if !closed || strings.TrimSpace(typeArgs) == "" {
		return className{}, start.error("Expected a generic type between '~' delimiters.")
	}
	s.at += len(typeArgs) + 1
	result.typeArgs = typeArgs
	return result, nil
}

func (s *source) quoted(quote byte) (string, error) {
	s.space()
	start := *s
	if len(s.rest()) == 0 || s.rest()[0] != quote {
		return "", s.error("Expected quoted text.")
	}
	s.at++
	var value strings.Builder
	for s.more() {
		text := s.rest()
		for i := 0; i < len(text); i++ {
			ch := text[i]
			if ch == quote {
				s.at += i + 1
				return value.String(), nil
			}
			if ch == '\\' && i+1 < len(text) && text[i+1] == quote {
				i++
				ch = quote
			}
			value.WriteByte(ch)
		}
		value.WriteByte('\n')
		s.next()
	}
	return "", start.error("Unterminated quoted text.")
}

func (s *source) label() (string, error) {
	s.take("[")
	label, err := s.quoted('"')
	if err != nil {
		return "", err
	}
	if !s.take("]") {
		return "", s.error("Expected ']' after the label.")
	}
	return label, nil
}

func (s *source) annotation() (string, error) {
	s.take("<<")
	annotation, _, closed := strings.Cut(s.rest(), ">>")
	if !closed || strings.TrimSpace(annotation) == "" {
		return "", s.error("Expected an annotation between '<<' and '>>'.")
	}
	s.at += len(annotation) + 2
	return strings.TrimSpace(annotation), nil
}

func (s *source) memberLine() string {
	text := s.rest()
	if end := strings.IndexAny(text, "{}"); end >= 0 {
		text = text[:end]
	}
	s.at += len(text)
	return text
}

func (s *source) marker() string {
	for _, end := range [...]struct{ token, marker string }{
		{"<|", "extension"}, {"|>", "extension"}, {"<", "arrow"}, {">", "arrow"},
		{"*", "composition"}, {"()", "lollipop"},
	} {
		if s.take(end.token) {
			return end.marker
		}
	}
	if s.has("o--") || s.has("o..") {
		s.at++
		return "aggregation"
	}
	if s.keyword("o") {
		return "aggregation"
	}
	return ""
}

func (s *source) callbackCall() error {
	if _, err := s.name(); err != nil {
		return err
	}
	if !s.take("(") {
		return s.error("Expected callback arguments in parentheses.")
	}
	depth := 1
	for depth > 0 && !s.end() {
		switch s.rest()[0] {
		case '"', '\'':
			if _, err := s.quoted(s.rest()[0]); err != nil {
				return err
			}
			continue
		case '(':
			depth++
		case ')':
			depth--
		}
		s.at++
	}
	if depth != 0 {
		return s.error("Unterminated callback argument list.")
	}
	return nil
}

func (s *source) lineText() string {
	text, _, _ := strings.Cut(s.rest(), "%%")
	s.at += len(text)
	return strings.TrimSpace(text)
}

func (s *source) readDescription() (string, error) {
	if s.take(":") {
		return s.lineText(), nil
	}
	start := *s
	if !s.take("{") {
		return "", s.error("Expected ':' or '{' after accDescr.")
	}
	var lines []string
	for s.more() {
		text, _, done := strings.Cut(s.rest(), "}")
		lines = append(lines, strings.TrimSpace(text))
		if done {
			s.at += len(text) + 1
			return strings.TrimSpace(strings.Join(lines, "\n")), nil
		}
		s.next()
	}
	return "", start.error("Unterminated accessibility description.")
}
