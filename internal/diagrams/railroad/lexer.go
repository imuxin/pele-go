package railroad

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
)

type notation string

const (
	native notation = "railroad-beta"
	ebnf   notation = "railroad-ebnf-beta"
	abnf   notation = "railroad-abnf-beta"
	peg    notation = "railroad-peg-beta"
)

func (n notation) mermaidType() string {
	switch n {
	case ebnf:
		return "railroadEbnf"
	case abnf:
		return "railroadAbnf"
	case peg:
		return "railroadPeg"
	default:
		return "railroad"
	}
}

type tokenKind string

const (
	endToken         tokenKind = ""
	invalidToken     tokenKind = "invalid"
	headerToken      tokenKind = "header"
	nameToken        tokenKind = "a rule name"
	stringToken      tokenKind = "a quoted string"
	constructorToken tokenKind = "a railroad constructor"
	titleToken       tokenKind = "title"
	accTitleToken    tokenKind = "accTitle"
	descriptionToken tokenKind = "accDescr"
	descriptionBlock tokenKind = "accDescr block"
	specialToken     tokenKind = "special sequence"
	numericToken     tokenKind = "numeric value"
	countToken       tokenKind = "repeat count"
)

type token struct {
	kind tokenKind
	text string
	at   int
}

type parser struct {
	source   string
	lines    []syntax.Line
	starts   []int
	pos      int
	current  token
	notation notation
}

func newParser(in syntax.Input) parser {
	p := parser{lines: append([]syntax.Line{{Number: in.HeaderLine, Text: in.Header}}, in.Lines...)}
	var source strings.Builder
	for i, line := range p.lines {
		if i > 0 {
			source.WriteByte('\n')
		}
		p.starts = append(p.starts, source.Len())
		source.WriteString(line.Text)
	}
	p.source = source.String()
	return p
}

func (p *parser) header(detected string) error {
	line := p.lines[0].Text
	header := strings.TrimLeftFunc(line, sourceSpace)
	p.pos = len(line) - len(header)
	p.notation = native
	for _, candidate := range [...]notation{native, ebnf, abnf, peg} {
		if len(header) >= len(candidate) && strings.EqualFold(header[:len(candidate)], string(candidate)) {
			p.notation = candidate
			break
		}
		if candidate.mermaidType() == detected {
			p.notation = candidate
		}
	}
	word := string(p.notation)
	if !strings.HasPrefix(header, word) || !keywordEnd(header[len(word):]) {
		return p.diagnostic(p.pos, fmt.Sprintf("Expected the %q header.", word))
	}
	p.pos += len(word)
	p.current = p.scan()
	return nil
}

func (p *parser) diagnostic(at int, message string) error {
	line := sort.SearchInts(p.starts, at+1) - 1
	column := utf8.RuneCountInString(p.source[p.starts[line]:at]) + 1
	err := syntax.At(p.lines[line], column, message).(*syntax.Error)
	err.Type, err.MermaidType = "railroad", p.notation.mermaidType()
	return err
}

func (p *parser) expected(expected string) error {
	if p.current.kind == invalidToken {
		return p.diagnostic(p.current.at, p.current.text)
	}
	found := "end of input"
	if p.current.kind != endToken {
		found = fmt.Sprintf("%q", p.source[p.current.at:p.pos])
	}
	return p.diagnostic(p.current.at, fmt.Sprintf("Expected %s, found %s.", expected, found))
}

func (p *parser) expect(kind tokenKind) (token, error) {
	if p.current.kind == kind {
		return p.take(), nil
	}
	switch kind {
	case nameToken, stringToken, constructorToken:
		return token{}, p.expected(string(kind))
	default:
		return token{}, p.expected(fmt.Sprintf("%q", kind))
	}
}

func (p *parser) accept(kind tokenKind) bool {
	if p.current.kind != kind {
		return false
	}
	p.take()
	return true
}

func (p *parser) take() token {
	t := p.current
	p.current = p.scan()
	return t
}

func (p *parser) scan() token {
	end := p.pos
	for p.pos < len(p.source) {
		rest := p.source[p.pos:]
		c := rest[0]
		switch {
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			p.pos++
		case strings.HasPrefix(rest, "%%"), p.notation == peg && c == '#',
			p.notation == abnf && c == ';' && len(rest) > 1 && rest[1] != '\n':
			// ABNF's semicolon closes a rule only when it is the last byte of the line.
			line, _, _ := strings.Cut(rest, "\n")
			p.pos += len(line)
		case (p.notation == native || p.notation == ebnf) && strings.HasPrefix(rest, "/*"),
			p.notation == ebnf && strings.HasPrefix(rest, "(*"):
			closer := "*/"
			if c == '(' {
				closer = "*)"
			}
			close := strings.Index(rest[2:], closer)
			if close < 0 {
				return token{invalidToken, "Unterminated block comment.", p.pos}
			}
			p.pos += close + 4
		default:
			return p.scanVisible(rest)
		}
	}
	// Report a missing token at the end of the previous token, before trailing trivia.
	return token{kind: endToken, at: end}
}

func (p *parser) scanVisible(rest string) token {
	c := rest[0]
	switch {
	case letter(c) || p.notation != abnf && c == '_':
		return p.word(rest)
	case c == '"' || p.notation != abnf && c == '\'':
		return p.quoted(rest)
	case p.notation == abnf && c == '%':
		if width := numericValue(rest); width > 0 {
			return p.emit(numericToken, width)
		}
	case p.notation == abnf && (digit(c) || c == '*'):
		width := digits(rest)
		if width < len(rest) && rest[width] == '*' {
			width += 1 + digits(rest[width+1:])
		}
		return p.emit(countToken, width)
	case p.notation == ebnf && c == '?':
		if off := strings.IndexAny(rest[1:], "?;"); off >= 0 && rest[off+1] == '?' && strings.TrimSpace(rest[1:off+1]) != "" {
			return p.emit(specialToken, off+2)
		}
		return p.emit("?", 1)
	case p.notation == ebnf && strings.HasPrefix(rest, "::="):
		return p.emit("::=", 3)
	case p.notation == peg && strings.HasPrefix(rest, "<-"):
		return p.emit("<-", 2)
	case p.notation.punctuation(c):
		return p.emit(tokenKind(rest[:1]), 1)
	}
	r, _ := utf8.DecodeRuneInString(rest)
	return token{invalidToken, fmt.Sprintf("Unexpected character %q.", r), p.pos}
}

func (n notation) punctuation(c byte) bool {
	if strings.ContainsRune("=;()", rune(c)) {
		return true
	}
	switch n {
	case native:
		return c == ','
	case ebnf:
		return strings.ContainsRune("|,[]{}*+-", rune(c))
	case abnf:
		return strings.ContainsRune("/[]", rune(c))
	case peg:
		return strings.ContainsRune("/&!?*+.", rune(c))
	default:
		return false
	}
}

func (p *parser) word(rest string) token {
	width := 1
	for width < len(rest) {
		c := rest[width]
		if !(letter(c) || digit(c) || c == '-' || p.notation != abnf && c == '_') {
			break
		}
		width++
	}
	word, tail := rest[:width], rest[width:]
	switch word {
	case "title":
		if len(tail) > 0 && (tail[0] == ' ' || tail[0] == '\t') {
			return p.metadataLine(titleToken, width)
		}
		t := p.emit(titleToken, width)
		t.text = ""
		return t
	case "accTitle", "accDescr":
		if t, ok := p.accessibility(word, tail); ok {
			return t
		}
	case "terminal", "nonterminal", "special", "sequence", "choice", "optional", "zeroOrMore", "oneOrMore":
		if p.notation == native {
			return p.emit(constructorToken, width)
		}
	}
	if word == string(p.notation) && keywordEnd(tail) {
		return p.emit(headerToken, width)
	}
	return p.emit(nameToken, width)
}

func (p *parser) metadataLine(kind tokenKind, start int) token {
	line, _, _ := strings.Cut(p.source[p.pos+start:], "\n")
	text, _, _ := strings.Cut(line, "%%")
	t := p.emit(kind, start+len(text))
	t.text = text
	return t
}

func (p *parser) accessibility(word, tail string) (token, bool) {
	trimmed := strings.TrimLeft(tail, " \t")
	if strings.HasPrefix(trimmed, ":") {
		kind := descriptionToken
		if word == "accTitle" {
			kind = accTitleToken
		}
		return p.metadataLine(kind, len(word)+len(tail)-len(trimmed)+1), true
	}
	if word == "accDescr" {
		trimmed = strings.TrimLeftFunc(tail, sourceSpace)
		if strings.HasPrefix(trimmed, "{") {
			start := len(word) + len(tail) - len(trimmed) + 1
			text, _, ok := strings.Cut(trimmed[1:], "}")
			if !ok {
				return token{invalidToken, "Unterminated accessibility description.", p.pos + start - 1}, true
			}
			t := p.emit(descriptionBlock, start+len(text)+1)
			t.text = text
			return t, true
		}
	}
	return token{}, false
}

func (p *parser) quoted(rest string) token {
	for i := 1; i < len(rest); i++ {
		if rest[i] == rest[0] {
			return p.emit(stringToken, i+1)
		}
		if rest[i] == '\\' && p.notation != abnf {
			r, width := utf8.DecodeRuneInString(rest[i+1:])
			if width == 0 || r == '\n' || r == '\r' || r == '\u2028' || r == '\u2029' {
				break
			}
			i += width
		}
	}
	return token{invalidToken, "Unterminated quoted string.", p.pos}
}

func (p *parser) emit(kind tokenKind, width int) token {
	at := p.pos
	p.pos += width
	return token{kind, p.source[at:p.pos], at}
}

func numericValue(text string) int {
	if len(text) < 3 || !strings.ContainsRune("xXdDbB", rune(text[1])) || !hexDigit(text[2]) {
		return 0
	}
	end := 3
	for end < len(text) {
		if hexDigit(text[end]) {
			end++
		} else if (text[end] == '-' || text[end] == '.') && end+1 < len(text) && hexDigit(text[end+1]) {
			end += 2
		} else {
			break
		}
	}
	return end
}

func digits(text string) int {
	i := 0
	for i < len(text) && digit(text[i]) {
		i++
	}
	return i
}

func digit(c byte) bool { return c >= '0' && c <= '9' }

func letter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func hexDigit(c byte) bool { return digit(c) || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' }

func keywordEnd(tail string) bool {
	r, _ := utf8.DecodeRuneInString(tail)
	return tail == "" || strings.HasPrefix(tail, "%%") || sourceSpace(r)
}

func sourceSpace(r rune) bool { return r == '\ufeff' || r != '\u0085' && unicode.IsSpace(r) }

var metadataSpace = regexp.MustCompile(`[\t ]{2,}`)

func normalizeMetadata(text string) string {
	return metadataSpace.ReplaceAllString(strings.TrimSpace(text), " ")
}
