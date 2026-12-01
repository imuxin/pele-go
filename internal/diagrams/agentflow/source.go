package agentflow

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
)

type location struct{ line, column int }

func newParser(in syntax.Input) *parser {
	lines := make([]syntax.Line, 1, len(in.Lines)+1)
	lines[0] = syntax.Line{Number: in.HeaderLine, Text: in.Header}
	lines = append(lines, in.Lines...)
	starts := make([]int, len(lines))
	var text strings.Builder
	for i, line := range lines {
		if i > 0 && line.Number > lines[i-1].Number+1 {
			// The common preprocessor can omit lines occupied by directives.
			text.WriteByte('\n')
		}
		starts[i] = text.Len()
		text.WriteString(line.Text)
		text.WriteByte('\n')
	}
	return &parser{text: text.String(), lines: lines, starts: starts, locations: make(map[string]int)}
}

func (s *parser) locate(at int) (syntax.Line, int) {
	i := sort.Search(len(s.starts), func(i int) bool { return s.starts[i] > at }) - 1
	line := s.lines[i]
	column := utf8.RuneCountInString(line.Text[:min(len(line.Text), at-s.starts[i])]) + 1
	return line, column
}

func (s *parser) location(at int) location {
	line, column := s.locate(at)
	return location{line.Number, column}
}

func (s *parser) errorAt(at int, code, message string) error {
	line, column := s.locate(at)
	err := syntax.At(line, column, message).(*syntax.Error)
	err.Code, err.Type, err.MermaidType = code, "agentflow", "agentflow"
	return err
}

func (s *parser) fail(message string) error {
	return s.errorAt(s.pos, syntax.CodeSyntax, message)
}

func (s *parser) rest() string { return s.text[s.pos:] }

func (s *parser) peek() byte {
	if s.pos == len(s.text) {
		return 0
	}
	return s.text[s.pos]
}

func (s *parser) take(text string) bool {
	if !strings.HasPrefix(s.rest(), text) {
		return false
	}
	s.pos += len(text)
	return true
}

func (s *parser) blanks() bool {
	start := s.pos
	for s.peek() == ' ' || s.peek() == '\t' {
		s.pos++
	}
	return s.pos > start
}

func (s *parser) space() {
	s.pos = len(s.text) - len(strings.TrimLeftFunc(s.rest(), unicode.IsSpace))
}

func (s *parser) comment() bool {
	return strings.HasPrefix(s.rest(), "%%") && !strings.HasPrefix(s.rest(), "%%{")
}

func (s *parser) lineEnd() int {
	if end := strings.IndexByte(s.rest(), '\n'); end >= 0 {
		return s.pos + end
	}
	return len(s.text)
}

func (s *parser) separator() bool {
	return s.pos == len(s.text) || s.peek() == '\n' || s.peek() == ';' || s.comment()
}

func (s *parser) finish() error {
	s.blanks()
	if !s.separator() {
		return s.fail("Expected a line break or ';' after the statement.")
	}
	return nil
}

func (s *parser) keyword(word string) bool {
	after, ok := strings.CutPrefix(s.rest(), word)
	if !ok || len(after) == 0 {
		return ok
	}
	c := after[0]
	return c != '_' && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9')
}

func (s *parser) keywordBeforeSpace(word string) bool {
	after, ok := strings.CutPrefix(s.rest(), word)
	if !ok {
		return false
	}
	r, _ := utf8.DecodeRuneInString(after)
	return unicode.IsSpace(r)
}

func (s *parser) id() string {
	start := s.pos
	for s.pos < len(s.text) {
		c := s.peek()
		if c == '-' {
			if strings.ContainsRune("-.>", rune(s.text[s.pos+1])) {
				break
			}
		} else if c == ':' && strings.HasPrefix(s.rest(), ":::") {
			break
		} else if c < utf8.RuneSelf {
			if !strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789!#$%&'*+.`?\\_/,:", rune(c)) {
				break
			}
		} else {
			r, size := utf8.DecodeRuneInString(s.rest())
			if !unicode.IsLetter(r) && !unicode.IsNumber(r) && !unicode.IsMark(r) {
				break
			}
			s.pos += size
			continue
		}
		s.pos++
	}
	return s.text[start:s.pos]
}

func (s *parser) vertexID() (string, error) {
	start := s.pos
	for _, reserved := range []string{"flow", "global", "connector", "end", "style", "class", "classDef", "linkStyle", "interpolate", "agentflow-beta"} {
		if s.keyword(reserved) {
			return "", s.fail("Expected a vertex identifier.")
		}
	}
	for _, reserved := range []string{"call", "click", "href"} {
		if s.keywordBeforeSpace(reserved) {
			return "", s.fail("Expected a vertex identifier.")
		}
	}
	if id := s.id(); id != "" {
		return id, nil
	}
	return "", s.errorAt(start, syntax.CodeSyntax, "Expected a vertex identifier.")
}

type label struct{ text, kind string }

func (s *parser) quoted() (label, error) {
	start := s.pos
	s.pos++ // Opening double quote.
	closing, kind := `"`, "string"
	if s.take("`") {
		closing, kind = "`\"", "markdown"
	}
	end := strings.Index(s.rest(), closing)
	if end < 0 || kind == "markdown" && strings.ContainsRune(s.rest()[:end], '`') {
		return label{}, s.errorAt(start, syntax.CodeSyntax, "Unterminated quoted text.")
	}
	text := s.rest()[:end]
	s.pos += end + len(closing)
	return label{text, kind}, nil
}

func (s *parser) delimitedLabel(closes []string) (label, int, error) {
	start := s.pos
	var quoted label
	var plain strings.Builder
	if s.peek() == '"' {
		var err error
		quoted, err = s.quoted()
		if err != nil {
			return label{}, 0, err
		}
		if quoted.text == "" {
			return label{}, 0, s.errorAt(start, syntax.CodeSyntax, "Expected label text.")
		}
	}
	for s.pos < len(s.text) {
		for i, close := range closes {
			if s.take(close) {
				if quoted.kind != "" {
					return quoted, i, nil
				}
				if plain.Len() == 0 {
					return label{}, 0, s.errorAt(start, syntax.CodeSyntax, "Expected label text.")
				}
				return label{plain.String(), "text"}, i, nil
			}
		}
		if quoted.kind != "" {
			return label{}, 0, s.fail("Expected the label's closing delimiter.")
		}
		if s.comment() {
			s.pos = s.lineEnd()
			continue
		}
		if strings.ContainsRune("[](){}|\"%", rune(s.peek())) {
			return label{}, 0, s.fail("Unexpected character in the label. Quote labels containing delimiters.")
		}
		plain.WriteByte(s.peek())
		s.pos++
	}
	return label{}, 0, s.errorAt(start, syntax.CodeSyntax, "Unterminated label.")
}

var bracketShapes = [...]struct {
	open   string
	closes []string
	shapes []string
}{
	{"[[", []string{"]]"}, []string{"subroutine"}},
	{"[(", []string{")]"}, []string{"cylinder"}},
	{"[/", []string{"/]", `\]`}, []string{"lean_right", "trapezoid"}},
	{`[\`, []string{`\]`, "/]"}, []string{"lean_left", "inv_trapezoid"}},
	{"[", []string{"]"}, []string{"square"}},
	{"(((", []string{")))"}, []string{"doublecircle"}},
	{"((", []string{"))"}, []string{"circle"}},
	{"([", []string{"])"}, []string{"stadium"}},
	{"(-", []string{"-)", "/)", "))"}, []string{"ellipse", "ellipse", "ellipse"}},
	{"(", []string{")"}, []string{"round"}},
	{"{{", []string{"}}"}, []string{"hexagon"}},
	{"{", []string{"}"}, []string{"diamond"}},
	{">", []string{"]"}, []string{"odd"}},
}

func (s *parser) vertexLabel() (label, string, map[string]string, error) {
	if s.take("[|") {
		start := s.pos
		for s.pos < len(s.text) && !strings.ContainsRune(":|\n]", rune(s.peek())) {
			s.pos++
		}
		key := s.text[start:s.pos]
		if key == "" || !s.take(":") {
			return label{}, "", nil, s.fail("Expected a vertex property in key:value form.")
		}
		valueStart := s.pos
		for s.pos < len(s.text) && !strings.ContainsRune("|\n]", rune(s.peek())) {
			s.pos++
		}
		value := s.text[valueStart:s.pos]
		if value == "" || !s.take("|") {
			return label{}, "", nil, s.fail("Expected '|' after the vertex property.")
		}
		text, _, err := s.delimitedLabel([]string{"]"})
		return text, "rect", map[string]string{key: value}, err
	}
	for _, shape := range bracketShapes {
		if s.take(shape.open) {
			text, close, err := s.delimitedLabel(shape.closes)
			return text, shape.shapes[close], nil, err
		}
	}
	return label{}, "", nil, nil
}
