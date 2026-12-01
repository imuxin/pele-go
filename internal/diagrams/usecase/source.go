package usecase

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
)

// Offsets address the scanner's joined lines. Diagnostics use their original line numbers.
type scanner struct {
	text   string
	pos    int
	lines  []syntax.Line
	starts []int
}

func scan(in syntax.Input) scanner {
	lines := make([]syntax.Line, 1, len(in.Lines)+1)
	lines[0] = syntax.Line{Number: in.HeaderLine, Text: in.Header}
	lines = append(lines, in.Lines...)
	starts := make([]int, len(lines))
	var source strings.Builder
	for i, line := range lines {
		if i != 0 {
			source.WriteByte('\n')
		}
		starts[i] = source.Len()
		source.WriteString(line.Text)
	}
	return scanner{text: source.String(), lines: lines, starts: starts}
}

func (s *scanner) rest() string { return s.text[s.pos:] }

func (s *scanner) space() {
	for s.pos < len(s.text) && (s.text[s.pos] == ' ' || s.text[s.pos] == '\t') {
		s.pos++
	}
}

func (s *scanner) take(word string) bool {
	s.space()
	return s.adjacent(word)
}

func (s *scanner) adjacent(word string) bool {
	if !strings.HasPrefix(s.rest(), word) {
		return false
	}
	s.pos += len(word)
	return true
}

func (s *scanner) mark() int { return s.pos }

func (s *scanner) keyword(word string) bool {
	s.space()
	rest := s.rest()
	if !strings.HasPrefix(rest, word) || len(rest) > len(word) && identifierByte(rest[len(word)]) {
		return false
	}
	s.pos += len(word)
	return true
}

func (s *scanner) word() string {
	s.space()
	start := s.pos
	for s.pos < len(s.text) && identifierByte(s.text[s.pos]) {
		s.pos++
	}
	return s.text[start:s.pos]
}

func identifierByte(b byte) bool {
	return b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '_'
}

func (s *scanner) identifier(what string) (string, error) {
	s.space()
	at := s.pos
	id := s.word()
	if id == "" || reserved(id) {
		return "", s.at(at, "expected "+what)
	}
	return id, nil
}

func reserved(id string) bool {
	switch id {
	case "actor", "systemBoundary", "end", "direction", "note", "for", "json", "classDef", "class", "style", "true", "false", "TD", "TB", "BT", "LR", "RL":
		return true
	default:
		return strings.EqualFold(id, "include") || strings.EqualFold(id, "extend")
	}
}

func (s *scanner) onLine() string {
	if end := strings.IndexByte(s.rest(), '\n'); end >= 0 {
		return s.rest()[:end]
	}
	return s.rest()
}

func (s *scanner) readLine() string {
	text := s.onLine()
	s.pos += len(text)
	return text
}

func (s *scanner) blockText(end string) (string, bool) {
	text, _, found := strings.Cut(s.rest(), end)
	if found {
		s.pos += len(text) + len(end)
	}
	return text, found
}

func (s *scanner) stereotype() (string, error) {
	text, _, found := strings.Cut(s.onLine(), ">>")
	if !found || strings.TrimSpace(text) == "" {
		return "", s.at(s.pos-2, "expected a stereotype inside '<<' and '>>'")
	}
	s.pos += len(text) + 2
	return strings.TrimSpace(text), nil
}

func (s *scanner) extraDashes() int {
	start := s.pos
	for s.adjacent("-") {
	}
	return s.pos - start
}

func (s *scanner) associationPrefix() string {
	// A call on the right can contain dashes in its own delimited label.
	prefix, _, found := strings.Cut(s.onLine(), "--")
	if !found || strings.ContainsAny(prefix, "()[]{}\"'") || strings.HasSuffix(prefix, "<") {
		return ""
	}
	text := strings.TrimSpace(prefix)
	if text != "" {
		s.pos += len(prefix)
	}
	return text
}

func (s *scanner) endLine() error {
	s.space()
	if s.pos == len(s.text) || s.take("\n") {
		return nil
	}
	return s.here("unexpected text after the use case statement")
}

func (s *scanner) skipBlank() {
	for {
		s.space()
		if strings.HasPrefix(s.rest(), "%%") {
			s.pos += len(s.onLine())
		}
		if !s.take("\n") {
			return
		}
	}
}

func (s *scanner) here(message string) error { return s.at(s.pos, message) }

func (s *scanner) at(pos int, message string) *syntax.Error {
	i := sort.Search(len(s.starts), func(i int) bool { return s.starts[i] > pos }) - 1
	return syntax.At(s.lines[i], utf8.RuneCountInString(s.text[s.starts[i]:pos])+1, message).(*syntax.Error)
}

type caption struct {
	text     string
	markdown bool
}

func (s *scanner) quoted() (caption, bool, error) {
	s.space()
	at := s.pos
	rest := s.rest()
	if rest == "" || rest[0] != '"' && rest[0] != '\'' {
		return caption{}, false, nil
	}
	if strings.HasPrefix(rest, "\"`") {
		end := strings.Index(rest[2:], "`\"")
		if end < 0 {
			return caption{}, true, s.at(at, "unclosed Markdown label")
		}
		s.pos += end + 4
		return caption{text: rest[2 : end+2], markdown: true}, true, nil
	}
	end := strings.IndexByte(s.onLine()[1:], rest[0])
	if end < 0 {
		return caption{}, true, s.at(at, "unclosed quoted label")
	}
	s.pos += end + 2
	return caption{text: rest[1 : end+1]}, true, nil
}

func (s *scanner) delimited(close byte) (caption, error) {
	if value, quoted, err := s.quoted(); quoted {
		return value, err
	}
	at := s.pos
	end := strings.IndexByte(s.onLine(), close)
	if end < 0 {
		return caption{}, s.at(at, "unclosed use case label")
	}
	value := strings.TrimSpace(s.rest()[:end])
	if value == "" {
		return caption{}, s.at(at, "expected a label")
	}
	s.pos += end
	return caption{text: value}, nil
}

func generatedID(label string) string {
	var out strings.Builder
	for _, r := range label {
		if r < utf8.RuneSelf && identifierByte(byte(r)) {
			out.WriteByte(byte(r))
		} else {
			out.WriteByte('_')
			if r > 0xffff {
				out.WriteByte('_')
			}
		}
	}
	return out.String()
}
