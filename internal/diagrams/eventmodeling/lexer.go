package eventmodeling

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
)

type tokenKind string

const (
	eof         tokenKind = "end of input"
	header      tokenKind = "eventmodeling"
	timeFrame   tokenKind = "timeframe"
	resetFrame  tokenKind = "resetframe"
	entityWord  tokenKind = "entity"
	dataWord    tokenKind = "data"
	noteWord    tokenKind = "note"
	gwtWord     tokenKind = "gwt"
	givenWord   tokenKind = "given"
	whenWord    tokenKind = "when"
	thenWord    tokenKind = "then"
	entityType  tokenKind = "an entity type"
	payloadType tokenKind = "a data type"
	identifier  tokenKind = "an identifier"
	frameID     tokenKind = "a frame number (one to three digits)"
	inlineData  tokenKind = "inline data"
	blockData   tokenKind = "a multiline data block"
	title       tokenKind = "title"
	accTitle    tokenKind = "accTitle"
	accDescr    tokenKind = "accDescr"
	arrow       tokenKind = "->>"
	openRef     tokenKind = "[["
	closeRef    tokenKind = "]]"
	dot         tokenKind = "."
	tick        tokenKind = "`"
	invalid     tokenKind = "invalid"
)

type token struct {
	kind   tokenKind
	text   string
	offset int
}

type source struct {
	lines []syntax.Line
	text  string
}

func newSource(in syntax.Input) source {
	lines := append([]syntax.Line{{Text: in.Header, Number: in.HeaderLine}}, in.Lines...)
	var text strings.Builder
	for _, line := range lines {
		text.WriteString(line.Text)
		text.WriteByte('\n')
	}
	return source{lines: lines, text: text.String()}
}

func (s source) diagnostic(offset int, message string) *syntax.Error {
	for _, line := range s.lines {
		if offset <= len(line.Text) {
			return syntax.At(line, utf8.RuneCountInString(line.Text[:offset])+1, message).(*syntax.Error)
		}
		offset -= len(line.Text) + 1
	}
	last := s.lines[len(s.lines)-1]
	return syntax.At(last, utf8.RuneCountInString(last.Text)+1, message).(*syntax.Error)
}

func (s source) tokens() ([]token, error) {
	var out []token
	end := 0
	for offset := 0; offset < len(s.text); {
		text := s.text[offset:]
		kind, n := scan(text)
		if kind == invalid {
			r, _ := utf8.DecodeRuneInString(text)
			return nil, s.diagnostic(offset, fmt.Sprintf("Unexpected character %q in event modeling.", r))
		}
		if kind != "" {
			out = append(out, token{kind: kind, text: text[:n], offset: offset})
			end = offset + n
		}
		offset += n
	}
	// An incomplete statement ends after its last token, before any trailing comments.
	return append(out, token{kind: eof, offset: end}), nil
}

func scan(text string) (tokenKind, int) {
	if text[0] == ' ' || text[0] == '\t' {
		trimmed := strings.TrimLeft(text, " \t")
		if kind, n := metadata(trimmed); kind != "" {
			return kind, len(text) - len(trimmed) + n
		}
	}
	if startsSpace(text) {
		return "", len(text) - len(strings.TrimLeftFunc(text, isSpace))
	}
	if identifierStart(text[0]) {
		i := 1
		for i < len(text) && identifierPart(text[i]) {
			i++
		}
		return wordKind(text[:i], text[i:]), i
	}
	if digit(text[0]) {
		i := 1
		for i < min(3, len(text)) && digit(text[i]) {
			i++
		}
		return frameID, i
	}
	switch {
	case strings.HasPrefix(text, "->>"):
		return arrow, 3
	case strings.HasPrefix(text, "[["):
		return openRef, 2
	case strings.HasPrefix(text, "]]"):
		return closeRef, 2
	case text[0] == '`':
		return tick, 1
	case text[0] == '.':
		return dot, 1
	case text[0] == '{', text[0] == '\'', text[0] == '"':
		if end := inlineEnd(text); end > 0 {
			return inlineData, end
		}
		if end := fencedEnd(text, "{", "}"); end > 0 {
			return blockData, end
		}
	case strings.HasPrefix(text, "%%"), strings.HasPrefix(text, "//"):
		return "", lineEnd(text)
	case strings.HasPrefix(text, "/*"):
		if end := strings.Index(text[2:], "*/"); end >= 0 {
			return "", end + 4
		}
	case strings.HasPrefix(text, "---"):
		if end := fencedEnd(text, "---", "---"); end > 0 {
			return "", end
		}
	}
	return invalid, 0
}

func wordKind(word, rest string) tokenKind {
	switch word {
	case "eventmodeling":
		if rest == "" || startsSpace(rest) || strings.HasPrefix(rest, "%%") {
			return header
		}
	case "tf", "timeframe":
		return timeFrame
	case "rf", "resetframe":
		return resetFrame
	case "json", "jsobj", "figma", "salt", "uri", "md", "html", "text":
		return payloadType
	case "entity", "data", "note", "gwt", "given", "when", "then":
		return tokenKind(word)
	}
	if kindOf(word) != "" {
		return entityType
	}
	return identifier
}

func lineEnd(text string) int {
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		return i
	}
	return len(text)
}

func inlineEnd(text string) int {
	end := len(text)
	if i := strings.IndexAny(text, "\n\r\u2028\u2029"); i >= 0 {
		end = i
	}
	close := text[0]
	if close == '{' {
		close = '}'
	}
	if i := strings.LastIndexByte(text[1:end], close); i >= 0 {
		return i + 2
	}
	return 0
}

// Block fences close at the start of a physical line. The interior is a
// single token, so comment syntax stays literal there.
func fencedEnd(text, open, close string) int {
	rest, ok := strings.CutPrefix(text, open)
	if !ok {
		return 0
	}
	rest = strings.TrimLeft(rest, " \t")
	if !strings.HasPrefix(rest, "\n") {
		return 0
	}
	fence := "\n" + close
	for i := len(text) - len(rest); i < len(text); {
		at := strings.Index(text[i:], fence)
		if at < 0 {
			break
		}
		i += at + len(fence)
		if i == len(text) || startsSpace(text[i:]) {
			return i
		}
	}
	return 0
}

// These metadata tokens start in horizontal whitespace. A newline belongs to
// the whitespace token, so a title on its own line is an identifier instead.
func metadata(text string) (tokenKind, int) {
	switch {
	case strings.HasPrefix(text, "title"):
		rest := text[5:]
		if rest == "" || !identifierPart(rest[0]) {
			if strings.HasPrefix(rest, " ") || strings.HasPrefix(rest, "\t") {
				return title, 5 + len(beforeComment(rest))
			}
			return title, 5
		}
	case strings.HasPrefix(text, "accTitle"):
		rest := strings.TrimLeft(text[8:], " \t")
		if strings.HasPrefix(rest, ":") {
			return accTitle, len(text) - len(rest) + len(beforeComment(rest))
		}
	case strings.HasPrefix(text, "accDescr"):
		rest := strings.TrimLeft(text[8:], " \t")
		if strings.HasPrefix(rest, ":") {
			return accDescr, len(text) - len(rest) + len(beforeComment(rest))
		}
		rest = strings.TrimLeftFunc(rest, isSpace)
		if strings.HasPrefix(rest, "{") {
			if end := strings.IndexByte(rest, '}'); end >= 0 {
				return accDescr, len(text) - len(rest) + end + 1
			}
		}
	}
	return "", 0
}

func beforeComment(text string) string {
	line := text[:lineEnd(text)]
	part, _, _ := strings.Cut(line, "%%")
	return part
}

var horizontalSpace = regexp.MustCompile(`[ \t]{2,}`)

func singleLine(value string) string {
	return horizontalSpace.ReplaceAllString(strings.TrimFunc(value, isSpace), " ")
}

func description(value string) string {
	value = strings.TrimLeftFunc(value, isSpace)
	if after, ok := strings.CutPrefix(value, ":"); ok {
		return singleLine(after)
	}
	var lines []string
	for line := range strings.SplitSeq(value[1:len(value)-1], "\n") {
		if line = singleLine(line); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

func startsSpace(text string) bool {
	r, _ := utf8.DecodeRuneInString(text)
	return isSpace(r)
}

func isSpace(r rune) bool { return r == '\ufeff' || r != '\u0085' && unicode.IsSpace(r) }

func identifierStart(c byte) bool { return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }
func identifierPart(c byte) bool  { return identifierStart(c) || digit(c) }
func digit(c byte) bool           { return c >= '0' && c <= '9' }
