package wardley

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
)

type tokenKind string

const (
	end             tokenKind = "end of input"
	newline         tokenKind = "line break"
	nameToken       tokenKind = "NAME_WITH_SPACES"
	quoted          tokenKind = "STRING"
	integer         tokenKind = "INT"
	decimal         tokenKind = "WARDLEY_NUMBER"
	arrow           tokenKind = "ARROW"
	linkArrow       tokenKind = "LINK_ARROW"
	linkPort        tokenKind = "LINK_PORT"
	linkLabel       tokenKind = "LINK_LABEL"
	strategyToken   tokenKind = "STRATEGY"
	kwWardley       tokenKind = "KW_WARDLEY"
	kwSize          tokenKind = "KW_SIZE"
	kwEvolution     tokenKind = "KW_EVOLUTION"
	kwAnchor        tokenKind = "KW_ANCHOR"
	kwComponent     tokenKind = "KW_COMPONENT"
	kwLabel         tokenKind = "KW_LABEL"
	kwInertia       tokenKind = "KW_INERTIA"
	kwEvolve        tokenKind = "KW_EVOLVE"
	kwPipeline      tokenKind = "KW_PIPELINE"
	kwNote          tokenKind = "KW_NOTE"
	kwAnnotations   tokenKind = "KW_ANNOTATIONS"
	kwAnnotation    tokenKind = "KW_ANNOTATION"
	kwAccelerator   tokenKind = "KW_ACCELERATOR"
	kwDeaccelerator tokenKind = "KW_DEACCELERATOR"
	kwTitle         tokenKind = "TITLE"
	kwAccTitle      tokenKind = "ACC_TITLE"
	kwAccDescr      tokenKind = "ACC_DESCR"
)

type lexeme struct {
	kind tokenKind
	raw  string
	at   int
}

type sourceLine struct {
	syntax.Line
	start int
}

type sourceMap []sourceLine

type lexer struct {
	text      string
	digitsEnd int
}

func readSource(in syntax.Input) (string, sourceMap) {
	lines := make(sourceMap, 0, len(in.Lines)+1)
	var body strings.Builder
	appendLine := func(line syntax.Line) {
		lines = append(lines, sourceLine{Line: line, start: body.Len()})
		body.WriteString(line.Text)
		body.WriteByte('\n')
	}
	appendLine(syntax.Line{Number: in.HeaderLine, Text: in.Header})
	for _, line := range in.Lines {
		appendLine(line)
	}
	return body.String(), lines
}

func lex(text string, origin sourceMap) (reader, error) {
	l := lexer{text: text}
	r := reader{origin: origin}
	at := len(l.text) - len(strings.TrimLeftFunc(l.text, sourceSpace))
	for at < len(l.text) {
		kind, length := l.token(at)
		if length == 0 {
			return reader{}, origin.diagnostic(at, syntax.CodeSyntax, "Unrecognized text.")
		}
		if kind != "" {
			r.tokens = append(r.tokens, lexeme{kind: kind, raw: l.text[at : at+length], at: at})
		}
		at += length
	}
	r.tokens = append(r.tokens, lexeme{kind: end, at: at})
	return r, nil
}

func (l *lexer) token(at int) (tokenKind, int) {
	s := l.text[at:]
	switch s[0] {
	case ' ', '\t':
		return "", len(s) - len(strings.TrimLeft(s, " \t"))
	case '\n':
		return newline, 1
	case '[', ']', ',', '@', '/', '(', ')', '{', '}':
		return tokenKind(s[:1]), 1
	case '-':
		switch {
		case strings.HasPrefix(s, "->"):
			return arrow, 2
		case strings.HasPrefix(s, "-->"):
			return linkArrow, 3
		case strings.HasPrefix(s, "-.->"):
			return linkArrow, 4
		case strings.HasPrefix(s, "---"):
			if block := yamlBlock.FindStringIndex(s); block != nil {
				return "", block[1]
			}
		}
		return "-", 1
	case '>':
		return linkArrow, 1
	case '+':
		return flowToken(s)
	case ';':
		if n := lineEnd(s); n > 1 {
			return linkLabel, n
		}
	case '%':
		if strings.HasPrefix(s, "%%") {
			return "", lineEnd(s)
		}
	case '\'', '"':
		return quoted, quoteEnd(s)
	default:
		if digit(s[0]) {
			return l.numeric(at)
		}
		return wordToken(s)
	}
	return "", 0
}

var yamlBlock = regexp.MustCompile(`^---[\t ]*\n(?:[^\n]*\n)*?---(?:\n|[\t ]|$)`)
var extraSpace = regexp.MustCompile(`[\t ]{2,}`)

func wordToken(s string) (tokenKind, int) {
	for _, value := range [...]string{"build", "buy", "outsource", "market"} {
		if strings.HasPrefix(s, value) {
			return strategyToken, len(value)
		}
	}
	for _, keyword := range [...]struct {
		word string
		kind tokenKind
	}{
		{"wardley-beta", kwWardley}, {"size", kwSize}, {"evolution", kwEvolution},
		{"anchor", kwAnchor}, {"component", kwComponent}, {"label", kwLabel}, {"inertia", kwInertia},
		{"evolve", kwEvolve}, {"pipeline", kwPipeline}, {"note", kwNote},
		{"annotations", kwAnnotations}, {"annotation", kwAnnotation},
		{"accelerator", kwAccelerator}, {"deaccelerator", kwDeaccelerator},
	} {
		if strings.HasPrefix(s, keyword.word) {
			return keyword.kind, len(keyword.word)
		}
	}
	if kind, length := metadataToken(s); length > 0 {
		return kind, length
	}
	if letter(s[0]) && !strings.HasPrefix(s, "accTitle") && !strings.HasPrefix(s, "accDescr") {
		return nameToken, nameEnd(s)
	}
	if wordByte(s[0]) {
		last := 1
		for i := 1; i < len(s); i++ {
			if wordByte(s[i]) {
				last = i + 1
			} else if s[i] != '-' {
				break
			}
		}
		return nameToken, last
	}
	return "", 0
}

func metadataToken(s string) (tokenKind, int) {
	if rest, ok := strings.CutPrefix(s, "title"); ok && (rest == "" || sourceSpace(firstRune(rest))) {
		if rest != "" && (rest[0] == ' ' || rest[0] == '\t') {
			return kwTitle, commentStart(s)
		}
		return kwTitle, len("title")
	}
	for _, item := range [...]struct {
		keyword string
		kind    tokenKind
	}{{"accTitle", kwAccTitle}, {"accDescr", kwAccDescr}} {
		rest, ok := strings.CutPrefix(s, item.keyword)
		if !ok {
			continue
		}
		if strings.HasPrefix(strings.TrimLeft(rest, " \t"), ":") {
			return item.kind, commentStart(s)
		}
		if item.kind == kwAccDescr {
			opening := len(s) - len(strings.TrimLeftFunc(rest, sourceSpace))
			if opening < len(s) && s[opening] == '{' {
				if close := strings.IndexByte(s[opening+1:], '}'); close >= 0 {
					return kwAccDescr, opening + close + 2
				}
			}
		}
	}
	return "", 0
}

func (l *lexer) numeric(at int) (tokenKind, int) {
	if at >= l.digitsEnd {
		l.digitsEnd = at + 1
		for l.digitsEnd < len(l.text) && digit(l.text[l.digitsEnd]) {
			l.digitsEnd++
		}
	}
	n := l.digitsEnd
	if n+1 < len(l.text) && l.text[n] == '.' && digit(l.text[n+1]) {
		n += 2
		for n < len(l.text) && digit(l.text[n]) {
			n++
		}
		return decimal, n - at
	}
	if l.text[at] == '0' {
		return integer, 1
	}
	return integer, n - at
}

func nameEnd(s string) int {
	i := 1
	for {
		for i < len(s) && (wordByte(s[i]) || s[i] == '(' || s[i] == ')' || s[i] == '&' ||
			s[i] == '-' && (i+1 == len(s) || s[i+1] != '>')) {
			i++
		}
		end := i
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i == end || i == len(s) || !(letter(s[i]) || s[i] == '(') {
			return end
		}
		i++
	}
}

func flowToken(s string) (tokenKind, int) {
	if strings.HasPrefix(s, "+<>") {
		return linkPort, 3
	}
	if strings.HasPrefix(s, "+<") || strings.HasPrefix(s, "+>") {
		return linkPort, 2
	}
	if strings.HasPrefix(s, "+'") {
		if close := strings.IndexByte(s[2:], '\''); close >= 0 {
			n := close + 3
			switch {
			case strings.HasPrefix(s[n:], "<>"):
				return linkArrow, n + 2
			case n < len(s) && (s[n] == '<' || s[n] == '>'):
				return linkArrow, n + 1
			}
		}
	}
	return "", 0
}

func quoteEnd(s string) int {
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case s[0]:
			return i + 1
		case '\\':
			i++
			if i == len(s) || s[i] == '\n' || s[i] == '\r' || strings.HasPrefix(s[i:], "\u2028") || strings.HasPrefix(s[i:], "\u2029") {
				return 0
			}
		}
	}
	return 0
}

func quotedValue(raw string) string {
	raw = raw[1 : len(raw)-1]
	if !strings.ContainsRune(raw, '\\') {
		return raw
	}
	var value strings.Builder
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c == '\\' {
			i++
			c = raw[i]
			if at := strings.IndexByte("bfnrtv0", c); at >= 0 {
				c = "\b\f\n\r\t\v\x00"[at]
			}
		}
		value.WriteByte(c)
	}
	return value.String()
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
func digit(b byte) bool       { return b >= '0' && b <= '9' }
func letter(b byte) bool      { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }
func wordByte(b byte) bool    { return letter(b) || digit(b) || b == '_' }

type reader struct {
	origin sourceMap
	tokens []lexeme
	at     int
	err    error
}

func (r *reader) peek() lexeme { return r.tokens[r.at] }

func (r *reader) accept(kind tokenKind) bool {
	if r.err != nil || r.peek().kind != kind {
		return false
	}
	r.at++
	return true
}

func (r *reader) expect(kind tokenKind) lexeme {
	found := r.peek()
	if r.accept(kind) {
		return found
	}
	r.fail(fmt.Sprintf("token of type '%s'", kind))
	return lexeme{}
}

func (r *reader) fail(expected string) {
	if r.err != nil {
		return
	}
	token := r.peek()
	found := "`" + token.raw + "`"
	if token.kind == end {
		found = string(end)
		for i := r.at - 1; i >= 0; i-- {
			if previous := r.tokens[i]; previous.kind != newline {
				token.at = previous.at + len(previous.raw)
				break
			}
		}
	}
	r.err = r.origin.diagnostic(token.at, syntax.CodeSyntax, fmt.Sprintf("Expecting %s but found %s.", expected, found))
}

func (origin sourceMap) diagnostic(at int, code, message string) error {
	i := sort.Search(len(origin), func(i int) bool { return origin[i].start > at }) - 1
	line := origin[max(0, i)]
	column := utf8.RuneCountInString(line.Text[:min(at-line.start, len(line.Text))]) + 1
	err := syntax.At(line.Line, column, message).(*syntax.Error)
	err.Code, err.Type, err.MermaidType = code, "wardley", "wardley"
	return err
}
