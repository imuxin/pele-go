// Package cynefin parses and lays out Mermaid's Cynefin framework.
package cynefin

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type domain uint8

const (
	complexDomain domain = iota
	complicatedDomain
	chaoticDomain
	clearDomain
	confusionDomain
	domainCount
)

func (d domain) name() string {
	return [...]string{"complex", "complicated", "chaotic", "clear", "confusion"}[d]
}

type transition struct {
	from, to domain
	label    string
}

type model struct {
	title, accTitle, description string
	domains                      [domainCount][]string
	transitions                  []transition
	width, height                float64
	amplitude, seed              float64
	showDescriptions             bool
}

// Parse reads the domain blocks, transitions, and framework settings.
func Parse(in syntax.Input) (scene.Model, error) {
	r, err := scan(in)
	if err != nil {
		return nil, err
	}
	if r.peek().kind != header {
		return nil, r.expected("'cynefin-beta'")
	}
	r.take()
	limit := in.MaxEdges
	if limit <= 0 {
		limit = syntax.DefaultMaxEdges
	}
	m := &model{}
	var movements int
	for r.peek().kind != end {
		t := r.take()
		switch t.kind {
		case newline:
			continue
		case domainName:
			if r.peek().kind != arrow {
				m.domains[t.domain] = r.items()
				continue
			}
			tx, err := r.transition(t.domain)
			if err != nil {
				return nil, err
			}
			movements++
			if movements > limit {
				return nil, r.diagnostic(t.at, syntax.CodeLimit, fmt.Sprintf("Cynefin diagram exceeds the limit of %d transitions.", limit))
			}
			if tx.from != tx.to {
				m.transitions = append(m.transitions, tx)
			}
		case title:
			m.title = normalizeLine(strings.TrimPrefix(t.raw, "title"))
		case accTitle:
			_, value, _ := strings.Cut(t.raw, ":")
			m.accTitle = normalizeLine(value)
		case accDescr:
			m.description = describe(t.raw)
		default:
			r.at--
			return nil, r.expected("a domain, a transition, a title, or a line break")
		}
		if next := r.peek().kind; next != end && next != newline {
			return nil, r.expected("a line break or the end of input")
		}
	}
	if m.title == "" {
		m.title = in.Title
	}
	m.configure(in.Config)
	return m, nil
}

func (m *model) configure(config map[string]any) {
	settings, _ := config["cynefin"].(map[string]any)
	m.width = setting(settings["width"], 640, 100, 10000)
	m.height = setting(settings["height"], 440, 100, 10000)
	m.amplitude = setting(settings["boundaryAmplitude"], 8, 0, 50)
	m.seed = setting(settings["seed"], 0, -1e15, 1e15)
	if m.seed == 0 {
		// The scene has no SVG id prefix. Use the original default, hashString("pele").
		m.seed = 3437102
	}
	show, hasSetting := settings["showDomainDescriptions"].(bool)
	m.showDescriptions = !hasSetting || show
}

func setting(raw any, fallback, minimum, maximum float64) float64 {
	var value float64
	switch n := raw.(type) {
	case float64:
		value = n
	case int:
		value = float64(n)
	default:
		return fallback
	}
	if value >= minimum && value <= maximum {
		return value
	}
	return fallback
}

type tokenKind uint8

const (
	hidden tokenKind = iota
	end
	header
	arrow
	colon
	domainName
	quoted
	newline
	title
	accTitle
	accDescr
)

type token struct {
	kind   tokenKind
	raw    string
	at     int
	domain domain
}

type sourceLine struct {
	syntax.Line
	start int
}

type reader struct {
	lines  []sourceLine
	tokens []token
	at     int
}

func scan(in syntax.Input) (reader, error) {
	r := reader{lines: make([]sourceLine, 0, len(in.Lines)+1)}
	var body strings.Builder
	appendLine := func(line syntax.Line) {
		r.lines = append(r.lines, sourceLine{Line: line, start: body.Len()})
		body.WriteString(line.Text)
		body.WriteByte('\n')
	}
	appendLine(syntax.Line{Number: in.HeaderLine, Text: in.Header})
	for _, line := range in.Lines {
		appendLine(line)
	}
	source := body.String()
	at := len(source) - len(strings.TrimLeftFunc(source, sourceSpace))
	for at < len(source) {
		t, n := scanToken(source[at:])
		if n == 0 {
			return reader{}, r.diagnostic(at, syntax.CodeSyntax, "Unrecognized text.")
		}
		if t.kind != hidden {
			t.at, t.raw = at, source[at:at+n]
			r.tokens = append(r.tokens, t)
		}
		at += n
	}
	r.tokens = append(r.tokens, token{kind: end, at: at})
	return r, nil
}

var yamlBlock = regexp.MustCompile(`^---[\t ]*\n(?:[^\n]*\n)*?---(?:\n|[\t ]|$)`)
var quotedString = regexp.MustCompile(`^(?:"(?:[^"\\]|\\[^\n\r\x{2028}\x{2029}])*"|'(?:[^'\\]|\\[^\n\r\x{2028}\x{2029}])*')`)
var escapeSequence = regexp.MustCompile(`\\.`)
var extraSpace = regexp.MustCompile(`[\t ]{2,}`)

func scanToken(s string) (token, int) {
	switch s[0] {
	case ' ', '\t':
		return token{}, len(s) - len(strings.TrimLeft(s, " \t"))
	case '\n':
		return token{kind: newline}, 1
	case ':':
		return token{kind: colon}, 1
	case '\'', '"':
		return token{kind: quoted}, len(quotedString.FindString(s))
	case '-':
		if strings.HasPrefix(s, "-->") {
			return token{kind: arrow}, 3
		}
		return token{}, len(yamlBlock.FindString(s))
	case '%':
		if strings.HasPrefix(s, "%%") {
			return token{}, lineEnd(s)
		}
	}
	if rest, ok := strings.CutPrefix(s, "cynefin-beta"); ok {
		switch {
		case strings.HasPrefix(rest, ":"):
			return token{kind: header}, len("cynefin-beta:")
		case rest == "" || strings.HasPrefix(rest, "%%") || sourceSpace(firstRune(rest)):
			return token{kind: header}, len("cynefin-beta")
		}
	}
	for d := range domainCount {
		if name := d.name(); strings.HasPrefix(s, name) {
			return token{kind: domainName, domain: d}, len(name)
		}
	}
	kind, n := metadataToken(s)
	return token{kind: kind}, n
}

func metadataToken(s string) (tokenKind, int) {
	if rest, ok := strings.CutPrefix(s, "title"); ok {
		if rest != "" && (rest[0] == ' ' || rest[0] == '\t') {
			return title, commentStart(s)
		}
		return title, len("title")
	}
	if rest, ok := strings.CutPrefix(s, "accTitle"); ok && strings.HasPrefix(strings.TrimLeft(rest, " \t"), ":") {
		return accTitle, commentStart(s)
	}
	if rest, ok := strings.CutPrefix(s, "accDescr"); ok {
		if strings.HasPrefix(strings.TrimLeft(rest, " \t"), ":") {
			return accDescr, commentStart(s)
		}
		opening := len(s) - len(strings.TrimLeftFunc(rest, sourceSpace))
		if opening < len(s) && s[opening] == '{' {
			if close := strings.IndexByte(s[opening+1:], '}'); close >= 0 {
				return accDescr, opening + close + 2
			}
		}
	}
	return hidden, 0
}

func (r *reader) items() []string {
	var items []string
	for {
		switch r.peek().kind {
		case newline:
			r.take()
		case quoted:
			items = append(items, stringValue(r.take().raw))
		default:
			return items
		}
	}
}

func (r *reader) transition(from domain) (transition, error) {
	r.take() // -->
	if r.peek().kind != domainName {
		return transition{}, r.expected("token of type 'DOMAIN_NAME'")
	}
	t := transition{from: from, to: r.take().domain}
	if r.peek().kind == colon {
		r.take()
		if r.peek().kind != quoted {
			return transition{}, r.expected("token of type 'STRING'")
		}
		t.label = stringValue(r.take().raw)
	}
	return t, nil
}

func (r *reader) peek() token { return r.tokens[r.at] }

func (r *reader) take() token {
	t := r.peek()
	r.at++
	return t
}

func (r *reader) expected(expected string) error {
	t := r.peek()
	found := "`" + t.raw + "`"
	if t.kind == end {
		found = "end of input"
		for i := r.at - 1; i >= 0; i-- {
			if previous := r.tokens[i]; previous.kind != newline {
				t.at = previous.at + len(previous.raw)
				break
			}
		}
	}
	return r.diagnostic(t.at, syntax.CodeSyntax, fmt.Sprintf("Expecting %s but found %s.", expected, found))
}

func (r *reader) diagnostic(at int, code, message string) error {
	i := sort.Search(len(r.lines), func(i int) bool { return r.lines[i].start > at }) - 1
	line := r.lines[max(0, i)]
	column := utf8.RuneCountInString(line.Text[:min(at-line.start, len(line.Text))]) + 1
	err := syntax.At(line.Line, column, message).(*syntax.Error)
	err.Code, err.Type, err.MermaidType = code, "cynefin", "cynefin"
	return err
}

func stringValue(raw string) string {
	return escapeSequence.ReplaceAllStringFunc(raw[1:len(raw)-1], func(escaped string) string {
		if at := strings.IndexByte("bfnrtv0", escaped[1]); at >= 0 {
			return "\b\f\n\r\t\v\x00"[at : at+1]
		}
		return escaped[1:]
	})
}

func normalizeLine(value string) string {
	return extraSpace.ReplaceAllString(strings.TrimFunc(value, sourceSpace), " ")
}

func describe(raw string) string {
	value := strings.TrimFunc(strings.TrimPrefix(raw, "accDescr"), sourceSpace)
	if rest, ok := strings.CutPrefix(value, ":"); ok {
		return normalizeLine(rest)
	}
	var lines []string
	for line := range strings.SplitSeq(value[1:len(value)-1], "\n") {
		if text := normalizeLine(line); text != "" {
			lines = append(lines, text)
		}
	}
	return strings.Join(lines, "\n")
}

func lineEnd(s string) int {
	if at := strings.IndexByte(s, '\n'); at >= 0 {
		return at
	}
	return len(s)
}

func commentStart(s string) int {
	s = s[:lineEnd(s)]
	if at := strings.Index(s, "%%"); at >= 0 {
		return at
	}
	return len(s)
}

func sourceSpace(r rune) bool { return r == '\ufeff' || r != '\u0085' && unicode.IsSpace(r) }
func firstRune(s string) rune { r, _ := utf8.DecodeRuneInString(s); return r }
