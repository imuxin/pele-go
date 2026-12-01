package c4

import (
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
)

type reader struct {
	text   string
	lines  []syntax.Line
	starts []int
	pos    int
}

var (
	labelTag         = regexp.MustCompile(`<\w+[^>]*>`)
	labelAttribute   = regexp.MustCompile(`="([^"]*)"`)
	titlePunctuation = regexp.MustCompile(`#[A-Za-z0-9_]+;|[#;]`)
)

func newReader(in syntax.Input) reader {
	r := reader{lines: append([]syntax.Line{{Number: in.HeaderLine, Text: in.Header}}, in.Lines...)}
	var text strings.Builder
	for _, line := range r.lines {
		r.starts = append(r.starts, text.Len())
		text.WriteString(line.Text)
		text.WriteByte('\n')
	}
	// Inner HTML attributes use single quotes in the upstream grammar input.
	// Replacing the quote bytes keeps source locations unchanged.
	r.text = labelTag.ReplaceAllStringFunc(text.String(), func(tag string) string {
		return labelAttribute.ReplaceAllString(tag, `='$1'`)
	})
	return r
}

func (r *reader) diagnostic(at int, code, message string) error {
	i := sort.SearchInts(r.starts, at+1) - 1
	column := utf8.RuneCountInString(r.text[r.starts[i]:at]) + 1
	err := syntax.At(r.lines[i], column, message).(*syntax.Error)
	err.Code, err.Type, err.MermaidType = code, "c4", "c4"
	return err
}

func (r *reader) syntax(message string) error {
	return r.diagnostic(r.pos, syntax.CodeSyntax, message)
}

func (r *reader) word() string {
	start := r.pos
	for r.pos < len(r.text) {
		c := r.text[r.pos]
		if c != '_' && !(c >= 'A' && c <= 'Z') && !(c >= 'a' && c <= 'z') && !(c >= '0' && c <= '9') {
			break
		}
		r.pos++
	}
	return r.text[start:r.pos]
}

func (r *reader) take(c byte) bool {
	if r.pos == len(r.text) || r.text[r.pos] != c {
		return false
	}
	r.pos++
	return true
}

func (r *reader) space() {
	for r.pos < len(r.text) {
		ch, n := utf8.DecodeRuneInString(r.text[r.pos:])
		if ch == '\n' || !(unicode.IsSpace(ch) || ch == '\ufeff') {
			break
		}
		r.pos += n
	}
}

func (r *reader) whitespace() {
	for {
		r.space()
		if !r.take('\n') {
			return
		}
	}
}

func (r *reader) betweenStatements() {
	for {
		r.whitespace()
		if !strings.HasPrefix(r.text[r.pos:], "%%") {
			return
		}
		r.line()
	}
}

func (r *reader) endLine() error {
	r.space()
	if !r.take('\n') {
		return r.syntax("Expected a line break after the C4 statement.")
	}
	return nil
}

func (r *reader) openBoundary() error {
	r.space()
	if r.take('{') {
		return r.endLine()
	}
	if err := r.endLine(); err != nil {
		return r.syntax("Expected '{' to open the C4 boundary.")
	}
	r.whitespace()
	if !r.take('{') {
		return r.syntax("Expected '{' to open the C4 boundary.")
	}
	return nil
}

func (r *reader) line() string {
	value, _, _ := strings.Cut(r.text[r.pos:], "\n")
	r.pos += len(value)
	return value
}

func (r *reader) lineBlank() bool {
	line, _, _ := strings.Cut(r.text[r.pos:], "\n")
	return strings.TrimSpace(line) == ""
}

func (r *reader) metadata(word string) (string, error) {
	if word == "title" || word == "accDescription" {
		ch, n := utf8.DecodeRuneInString(r.text[r.pos:])
		if !unicode.IsSpace(ch) {
			return "", r.syntax("Expected whitespace before the C4 title or description.")
		}
		r.pos += n
		at := r.pos
		value := r.line()
		if value == "" {
			return "", r.syntax("Expected a C4 title or description.")
		}
		for _, span := range titlePunctuation.FindAllStringIndex(value, -1) {
			if span[1]-span[0] == 1 {
				return "", r.diagnostic(at+span[0], syntax.CodeSyntax, "Unexpected punctuation after the C4 title or description.")
			}
		}
		return strings.TrimSpace(value), nil
	}
	r.whitespace()
	if r.take(':') {
		r.whitespace()
		if r.pos == len(r.text) {
			return "", r.syntax("Expected an accessibility value.")
		}
		return strings.TrimSpace(r.line()), nil
	}
	if word != "accDescr" || !r.take('{') {
		return "", r.syntax("Expected ':' after the accessibility declaration.")
	}
	body, _, ok := strings.Cut(r.text[r.pos:], "}")
	if !ok {
		return "", r.syntax("Unterminated accessibility description.")
	}
	if strings.TrimSpace(body) == "" {
		return "", r.diagnostic(r.pos+len(body), syntax.CodeSyntax, "Expected an accessibility description.")
	}
	r.pos += len(body) + 1
	lines := strings.Split(strings.TrimSpace(body), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSpace(line)
	}
	return strings.Join(lines, "\n"), nil
}

func (r *reader) arguments() ([]attribute, error) {
	if !r.take('(') {
		return nil, r.syntax("Expected '(' immediately after the C4 statement name.")
	}
	var attrs []attribute
	if p := r.afterSpaces(); p < len(r.text) && r.text[p] == ',' {
		attrs = append(attrs, attribute{at: p})
		r.pos = p + 1
	}
	for r.pos < len(r.text) {
		if r.take(')') {
			if len(attrs) == 0 {
				return nil, r.diagnostic(r.pos-1, syntax.CodeSyntax, "Expected a C4 argument.")
			}
			return attrs, nil
		}
		if r.take(',') {
			if r.take(',') {
				attrs = append(attrs, attribute{at: r.pos - 2})
			}
			continue
		}
		p := r.afterSpaces()
		a := attribute{at: p}
		switch {
		case p < len(r.text) && r.text[p] == '"':
			r.pos = p
			value, err := r.quoted()
			if err != nil {
				return nil, err
			}
			a.value = strings.TrimSpace(value)
		case p < len(r.text) && r.text[p] == '$':
			r.pos = p + 1
			key, _, found := strings.Cut(r.text[r.pos:], "=")
			if !found {
				return nil, r.syntax("Expected '=' after the named C4 argument.")
			}
			r.pos += len(key) + 1
			r.pos = r.afterSpaces()
			valueAt := r.pos
			value, err := r.quoted()
			if err != nil {
				return nil, err
			}
			if value == "" {
				return nil, r.diagnostic(valueAt+1, syntax.CodeSyntax, "Expected a value for the named C4 argument.")
			}
			a.named, a.key, a.value = true, strings.TrimSpace(key), strings.TrimSpace(value)
		default:
			// An unquoted argument ends at the next comma, even across line breaks.
			value, _, found := strings.Cut(r.text[r.pos:], ",")
			if !found {
				return nil, r.diagnostic(a.at, syntax.CodeSyntax, "Expected a comma after the unquoted C4 argument.")
			}
			r.pos += len(value)
			a.value = strings.TrimSpace(value)
		}
		attrs = append(attrs, a)
	}
	return nil, r.syntax("Expected ')' to close the C4 statement.")
}

func (r *reader) afterSpaces() int {
	p := r.pos
	for p < len(r.text) && r.text[p] == ' ' {
		p++
	}
	return p
}

func (r *reader) quoted() (string, error) {
	at := r.pos
	if !r.take('"') {
		return "", r.syntax("Expected a double-quoted C4 argument.")
	}
	value, _, ok := strings.Cut(r.text[r.pos:], `"`)
	if !ok {
		return "", r.diagnostic(at, syntax.CodeSyntax, "Unterminated quoted C4 argument.")
	}
	r.pos += len(value) + 1
	return value, nil
}
