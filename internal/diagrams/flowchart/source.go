package flowchart

import (
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
)

type sourceMap struct {
	lines  []syntax.Line
	starts []int
}

func newSource(in syntax.Input) (string, sourceMap) {
	lines := make([]syntax.Line, 1, 1+len(in.Lines))
	lines[0] = syntax.Line{Number: in.HeaderLine, Text: in.Header}
	lines = append(lines, in.Lines...)
	starts := make([]int, len(lines))
	var text strings.Builder
	for i, line := range lines {
		if i > 0 {
			text.WriteByte('\n')
		}
		starts[i] = text.Len()
		text.WriteString(line.Text)
	}
	return text.String(), sourceMap{lines: lines, starts: starts}
}

func (s sourceMap) fail(at int, message string) *syntax.Error {
	i, found := slices.BinarySearch(s.starts, at)
	if !found {
		i--
	}
	line := s.lines[i]
	column := utf8.RuneCountInString(line.Text[:at-s.starts[i]]) + 1
	return syntax.At(line, column, message).(*syntax.Error)
}

func (s *parser) rest() string { return s.text[s.pos:] }

func (s *parser) take(prefix string) bool {
	if !strings.HasPrefix(s.rest(), prefix) {
		return false
	}
	s.pos += len(prefix)
	return true
}

func (s *parser) horizontal() { s.pos = skipSpace(s.text, s.pos, false) }

func skipSpace(text string, at int, multiline bool) int {
	for at < len(text) {
		r, size := utf8.DecodeRuneInString(text[at:])
		if !isSpace(r) || !multiline && r == '\n' {
			break
		}
		at += size
	}
	return at
}

func isSpace(r rune) bool { return unicode.IsSpace(r) || r == '\ufeff' }

func (s *parser) comment() bool {
	if !strings.HasPrefix(s.rest(), "%%") || strings.HasPrefix(s.rest(), "%%{") {
		return false
	}
	line, _, _ := strings.Cut(s.rest(), "\n")
	s.pos += len(line)
	return true
}

func (s *parser) statementEnd() bool {
	return s.rest() == "" || s.rest()[0] == '\n' || s.rest()[0] == ';' ||
		strings.HasPrefix(s.rest(), "%%") && !strings.HasPrefix(s.rest(), "%%{")
}

// word matches a statement keyword at a token boundary. Punctuation that is
// part of an identifier (for example, in classDef-node) belongs to the word.
func (s *parser) word(word string) bool {
	if !strings.HasPrefix(s.rest(), word) {
		return false
	}
	rest := s.rest()[len(word):]
	r, _ := utf8.DecodeRuneInString(rest)
	return rest == "" || isSpace(r) || strings.ContainsRune(";[{:", r)
}

func idRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) ||
		(r < utf8.RuneSelf && strings.ContainsRune("!#$%'*+.`?\\_/:,-&", r))
}

func (s *parser) idEnd(at int, comma bool) int {
	start := at
	for at < len(s.text) {
		rest := s.text[at:]
		r, size := utf8.DecodeRuneInString(rest)
		switch {
		case !idRune(r), r == ',' && !comma,
			strings.HasPrefix(rest, "--"), strings.HasPrefix(rest, "-."),
			strings.HasPrefix(rest, ":::"), strings.HasPrefix(rest, "%%"):
			return at
		case r == '&' || r == '#':
			if size := entitySize(rest); size > 0 {
				at += size
				continue
			}
			if r == '&' && at != start && s.hasEndpoint(at+1) {
				return at
			}
		}
		at += size
	}
	return at
}

func (s *parser) hasEndpoint(at int) bool {
	at = skipSpace(s.text, at, false)
	r, _ := utf8.DecodeRuneInString(s.text[at:])
	if r == '-' && (strings.HasPrefix(s.text[at:], "--") || strings.HasPrefix(s.text[at:], "-.")) {
		return false
	}
	return idRune(r) || r == '"'
}

func entitySize(text string) int {
	i := 1
	if text[0] == '&' && len(text) > 1 && text[1] == '#' {
		i++
	}
	for ; i < len(text) && i <= 34; i++ {
		c := text[i]
		if c == ';' {
			entity := text[:i+1]
			if syntax.DecodeEntities(entity) != entity {
				return len(entity)
			}
			return 0
		}
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_') {
			break
		}
	}
	return 0
}

func (s *parser) readID(comma bool) (string, error) {
	if strings.HasPrefix(s.rest(), `"`) {
		id, err := s.quote()
		if err == nil && strings.TrimSpace(id) == "" {
			err = s.fail(s.pos, "Expected a nonempty ID.")
		}
		return id, err
	}
	end := s.idEnd(s.pos, comma)
	if end == s.pos {
		return "", s.fail(s.pos, "Expected a node ID.")
	}
	id := s.text[s.pos:end]
	s.pos = end
	return id, nil
}

// quotedEnd accepts escaped quotes, YAML's doubled apostrophe, and Mermaid's
// double-quoted Markdown string. A Markdown string can contain literal quotes.
func (s *parser) quotedEnd(at int) (int, error) {
	text := s.text
	quote := text[at]
	if quote == '"' && strings.HasPrefix(text[at+1:], "`") {
		if end := strings.Index(text[at+2:], "`\""); end >= 0 {
			return at + end + 4, nil
		}
		return 0, s.fail(at, "Unterminated Markdown string.")
	}
	for i := at + 1; i < len(text); i++ {
		switch {
		case quote == '"' && text[i] == '\\' && i+1 < len(text) && (text[i+1] == '"' || text[i+1] == '\\'):
			i++
		case text[i] == quote:
			if quote == '\'' && i+1 < len(text) && text[i+1] == '\'' {
				i++
				continue
			}
			return i + 1, nil
		}
	}
	return 0, s.fail(at, "Unterminated quoted string.")
}

func (s *parser) quote() (string, error) {
	end, err := s.quotedEnd(s.pos)
	if err != nil {
		return "", err
	}
	text := unquote(s.text[s.pos:end])
	s.pos = end
	return text, nil
}

var quoteEscapes = strings.NewReplacer(`\"`, `"`, `\\`, `\`)

func unquote(text string) string {
	if len(text) < 2 {
		return text
	}
	if text[0] == '"' && text[len(text)-1] == '"' {
		if strings.HasPrefix(text, "\"`") && strings.HasSuffix(text, "`\"") && len(text) >= 4 {
			return text[1 : len(text)-1]
		}
		return quoteEscapes.Replace(text[1 : len(text)-1])
	}
	if text[0] == '\'' && text[len(text)-1] == '\'' {
		return strings.ReplaceAll(text[1:len(text)-1], "''", "'")
	}
	return text
}

// label reads literal Mermaid text in a shape or between pipes. An initial
// quoted string protects all its delimiters. Bare text can contain separators
// such as semicolons, but structural brackets must be quoted.
func (s *parser) label(opening int, closes ...string) (string, string, error) {
	var quoted string
	if strings.HasPrefix(s.rest(), `"`) {
		var err error
		quoted, err = s.quote()
		if err != nil {
			return "", "", err
		}
	}
	start := s.pos
	for s.pos < len(s.text) {
		for _, close := range closes {
			end := s.pos
			if s.take(close) {
				if quoted == "" && end == start {
					return "", "", s.fail(start, "Expected a label before '"+close+"'.")
				}
				return quoted + s.text[start:end], close, nil
			}
		}
		if strings.ContainsRune(`[](){}|"`, rune(s.text[s.pos])) {
			return "", "", s.fail(s.pos, "Unexpected delimiter in label. Quote the label to include it as text.")
		}
		s.pos++
	}
	return "", "", s.fail(opening, "Unterminated label. Expected '"+closes[0]+"'.")
}

// balancedText reads blocks and callback arguments, which can contain nested
// bracket pairs and both kinds of quoted string.
func (s *parser) balancedText(opening int, close string) (string, error) {
	start := s.pos
	var nested []byte
	for s.pos < len(s.text) {
		end := s.pos
		if len(nested) == 0 && s.take(close) {
			return s.text[start:end], nil
		}
		switch c := s.text[s.pos]; c {
		case '"', '\'':
			end, err := s.quotedEnd(s.pos)
			if err != nil {
				return "", err
			}
			s.pos = end
			continue
		case '[', '(', '{':
			nested = append(nested, c)
		case ']', ')', '}':
			n := len(nested)
			if n == 0 || !matching(nested[n-1], c) {
				return "", s.fail(s.pos, "Unexpected closing delimiter.")
			}
			nested = nested[:n-1]
		}
		s.pos++
	}
	return "", s.fail(opening, "Unterminated block. Expected '"+close+"'.")
}

func matching(open, close byte) bool {
	return open == '[' && close == ']' || open == '(' && close == ')' || open == '{' && close == '}'
}
