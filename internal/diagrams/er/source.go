package er

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
)

// source walks prepared lines without changing their diagnostic coordinates.
type source struct {
	lines   []syntax.Line
	row, at int
}

func (s source) more() bool   { return s.row < len(s.lines) }
func (s source) rest() string { return s.lines[s.row].Text[s.at:] }
func (s *source) next()       { s.row++; s.at = 0 }

func (s *source) space() {
	text := s.rest()
	s.at += len(text) - len(strings.TrimLeftFunc(text, func(r rune) bool { return unicode.IsSpace(r) || r == '\ufeff' }))
}

func (s *source) end() bool {
	s.space()
	return s.rest() == "" || strings.HasPrefix(s.rest(), "%%")
}

func (s *source) skipLines() {
	for s.more() && s.end() {
		s.next()
	}
}

func (s *source) take(token string) bool {
	s.space()
	if !strings.HasPrefix(s.rest(), token) {
		return false
	}
	s.at += len(token)
	return true
}

func (s *source) takeFold(token string) bool {
	s.space()
	text := s.rest()
	if len(text) < len(token) || !strings.EqualFold(text[:len(token)], token) {
		return false
	}
	s.at += len(token)
	return true
}

func (s *source) keyword(keyword string) bool {
	s.space()
	text := s.rest()
	if len(text) < len(keyword) || !strings.EqualFold(text[:len(keyword)], keyword) {
		return false
	}
	after := text[len(keyword):]
	if width := wordWidth(after); width > 0 {
		return false
	}
	s.at += len(keyword)
	return true
}

func (s *source) phrase(text string) bool {
	start := *s
	for word := range strings.SplitSeq(text, " ") {
		if !s.keyword(word) {
			*s = start
			return false
		}
	}
	return true
}

func (s source) error(message string) *syntax.Error {
	line := s.lines[s.row]
	return syntax.At(line, utf8.RuneCountInString(line.Text[:s.at])+1, message).(*syntax.Error)
}

func (s *source) word() string {
	s.space()
	width := wordWidth(s.rest())
	value := s.rest()[:width]
	s.at += width
	return value
}

func wordWidth(text string) int {
	end := 0
	for at, r := range text {
		switch {
		case (r == '-' || r == '.') && at+1 < len(text) && (text[at+1] == '-' || text[at+1] == '.'):
			return at
		case r == '-', r == '.', r == '_', r == '*', unicode.IsLetter(r), unicode.IsDigit(r):
		case r >= utf8.RuneSelf && !unicode.IsSpace(r) && !unicode.IsControl(r) && r != utf8.RuneError:
		default:
			return at
		}
		end = at + utf8.RuneLen(r)
	}
	return end
}

func (s *source) entityName() (string, error) {
	s.space()
	start := *s
	if !strings.HasPrefix(s.rest(), "\"") {
		if name := s.word(); name != "" {
			return name, nil
		}
		return "", start.error("Expected an entity name.")
	}
	name, err := s.quoted('"', false)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(name) == "" || strings.ContainsAny(name, "%\\\r\n\v\b") {
		return "", start.error("Invalid quoted entity name.")
	}
	return name, nil
}

func (s *source) role() (string, error) {
	s.space()
	if strings.HasPrefix(s.rest(), "\"") {
		return s.quoted('"', true)
	}
	if value := s.word(); value != "" {
		return value, nil
	}
	return "", s.error("Expected a relationship label.")
}

func (s *source) quoted(quote byte, multiline bool) (string, error) {
	start := *s
	s.at++
	if before, _, closed := strings.Cut(s.rest(), string(quote)); closed {
		s.at += len(before) + 1
		return before, nil
	}
	if multiline {
		var value strings.Builder
		for s.more() {
			text, _, closed := strings.Cut(s.rest(), string(quote))
			value.WriteString(text)
			if closed {
				s.at += len(text) + 1
				return value.String(), nil
			}
			value.WriteByte('\n')
			s.next()
		}
	}
	return "", start.error("Unterminated quoted text.")
}

func (s *source) lineText() string {
	text, _, _ := strings.Cut(s.rest(), "%%")
	s.at += len(text)
	return strings.TrimSpace(text)
}

func (s *source) statementText() string {
	text, _, _ := strings.Cut(s.rest(), "%%")
	text, _, _ = strings.Cut(text, ";")
	s.at += len(text)
	return text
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
		text, _, closed := strings.Cut(s.rest(), "}")
		lines = append(lines, strings.TrimSpace(text))
		if closed {
			s.at += len(text) + 1
			return strings.TrimSpace(strings.Join(lines, "\n")), nil
		}
		s.next()
	}
	return "", start.error("Unterminated accessibility description.")
}
