package block

import (
	"fmt"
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

func newReader(in syntax.Input) reader {
	r := reader{lines: append([]syntax.Line{{Number: in.HeaderLine, Text: in.Header}}, in.Lines...)}
	var text strings.Builder
	for i, line := range r.lines {
		if i > 0 {
			text.WriteByte('\n')
		}
		r.starts = append(r.starts, text.Len())
		text.WriteString(line.Text)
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
	err.Code, err.Type, err.MermaidType = code, "block", "block"
	return err
}

func (r *reader) syntax(message string) error {
	return r.diagnostic(r.pos, syntax.CodeSyntax, message)
}

func (r *reader) header() error {
	r.space()
	switch {
	case r.keyword("block-beta"):
		r.consume("block-beta")
	case r.keyword("block") && !strings.HasPrefix(r.text[r.pos:], "block:"):
		r.consume("block")
	default:
		return r.syntax("Expected a block or block-beta header.")
	}
	return nil
}

func (r *reader) more() bool {
	r.space()
	return r.pos < len(r.text)
}

func (r *reader) spaces(remaining int) (int, error) {
	at := r.pos
	r.consume("space")
	count := 1
	if r.consume(":") {
		digits := r.digits()
		if digits == "" {
			return 0, r.syntax("Expected the number of empty cells after space:.")
		}
		count = decimal(digits)
	}
	if count > remaining {
		return 0, r.diagnostic(at, syntax.CodeLimit, fmt.Sprintf("A block diagram can hold at most %d empty cells.", maxSpaces))
	}
	return count, nil
}

var (
	labelTag       = regexp.MustCompile(`<\w+[^>]*>`)
	labelAttribute = regexp.MustCompile(`="([^"]*)"`)
	shapeOpen      = []string{"(((", "((", "([", "(-", "(", "))", ")", "-)", "[[", "[|", "[(", `[\`, "[/", "[", "{{", "{", ">"}
	shapeEnd       = []string{")))", "))", ")]", ")", "}}", "}", "-)", "]]", "])", "]>", "]", `\]`, "/]", "(((", "((", "(-", "("}
	shapes         = map[string]string{
		"[]": "rect", "()": "rounded", "([])": "stadium", "[[]]": "subroutine", "[()]": "cylinder",
		"(())": "circle", "((()))": "doublecircle", ">]": "asymmetric", "{}": "diamond", "{{}}": "hexagon",
		"[//]": "lean-right", `[\\]`: "lean-left", `[/\]`: "trapezoid", `[\/]`: "inv-trapezoid",
	}
)

func (r *reader) node() (block, error) {
	r.space()
	at := r.pos
	if r.reserved() || r.keyword("block") || r.keyword("block-beta") || r.keyword("space") || r.keyword("end") ||
		r.command("classDef") || r.command("class") || r.command("style") || r.columns(&block{}) || strings.HasPrefix(r.text[at:], `"`) {
		return block{}, r.diagnostic(at, syntax.CodeSyntax, "Expected a block identifier.")
	}
	for r.pos < len(r.text) {
		ch, n := utf8.DecodeRuneInString(r.text[r.pos:])
		if strings.ContainsRune("()[{}<>-:=", ch) || white(ch) {
			break
		}
		r.pos += n
	}
	if r.pos == at {
		return block{}, r.syntax("Expected a block identifier.")
	}
	n := block{id: r.text[at:r.pos], span: 1}
	r.space()
	if r.consume("<[") {
		return r.arrow(n)
	}
	open := r.oneOf(shapeOpen)
	if open == "" {
		return n, nil
	}
	label, err := r.quote()
	if err != nil {
		return block{}, err
	}
	close := r.oneOf(shapeEnd)
	if close == "" {
		return block{}, r.syntax("Expected closing delimiters for the block label.")
	}
	n.label, n.shape = label, shapes[open+close]
	if n.shape == "" {
		n.shape = "rect"
	}
	return n, nil
}

func (r *reader) arrow(n block) (block, error) {
	label, err := r.quote()
	if err != nil {
		return block{}, err
	}
	if !r.consume("]>") {
		return block{}, r.syntax("Expected ']>' after the block arrow label.")
	}
	r.space()
	if !r.consume("(") {
		return block{}, r.syntax("Expected '(' before the block arrow directions.")
	}
	n.label, n.shape = label, "block-arrow"
	for {
		r.space()
		if r.consume(")") {
			if n.arrows == 0 {
				return block{}, r.diagnostic(r.pos-1, syntax.CodeSyntax, "Expected a block arrow direction.")
			}
			return n, nil
		}
		r.consume(",")
		r.space()
		switch r.oneOf([]string{"right", "left", "up", "down", "x", "y"}) {
		case "right":
			n.arrows |= rightArrow
		case "left":
			n.arrows |= leftArrow
		case "up":
			n.arrows |= upArrow
		case "down":
			n.arrows |= downArrow
		case "x":
			n.arrows |= rightArrow | leftArrow
		case "y":
			n.arrows |= upArrow | downArrow
		default:
			return block{}, r.syntax("Expected right, left, up, down, x, or y in the block arrow.")
		}
	}
}

func (r *reader) span() (int, error) {
	r.space()
	if !r.consume(":") {
		return 1, nil
	}
	value := r.digits()
	if value == "" {
		return 0, r.syntax("Expected a block width after ':'.")
	}
	return max(1, min(1000, decimal(value))), nil
}

var (
	linkEnd   = regexp.MustCompile(`^[<ox]?(?:-{2,}[ox>]|={2,}[ox>]|-{3,}|={3,}|-?\.+-[ox>]?)`)
	linkStart = regexp.MustCompile(`^<?(?:--|==|-\.)`)
)

func (r *reader) link(count, limit int) (connection, bool, error) {
	at := r.pos
	left := r.text[r.pos:]
	if left == "" || !strings.ContainsRune("-<=", rune(left[0])) {
		return connection{}, false, nil
	}
	token := linkEnd.FindString(left)
	var label string
	if token == "" {
		start := linkStart.FindString(left)
		if start == "" {
			return connection{}, false, nil
		}
		r.pos += len(start)
		r.space()
		var err error
		label, err = r.quote()
		if err != nil {
			return connection{}, false, err
		}
		r.space()
		token = linkEnd.FindString(r.text[r.pos:])
		if token == "" {
			return connection{}, false, r.syntax("Expected the rest of the link after its label.")
		}
	}
	if count >= limit {
		return connection{}, false, r.diagnostic(at, syntax.CodeLimit, fmt.Sprintf("Block diagram exceeds the limit of %d edges.", limit))
	}
	r.pos += len(token)
	link := connection{label: label, thick: strings.Contains(token, "=="), dotted: strings.Contains(token, ".-")}
	if strings.ContainsRune("<ox", rune(token[0])) {
		link.start = token[0]
	}
	if last := token[len(token)-1]; strings.ContainsRune(">ox", rune(last)) {
		link.end = last
	}
	return link, true, nil
}

func (r *reader) quote() (string, error) {
	at := r.pos
	if !r.consume(`"`) {
		return "", r.syntax("Expected a double-quoted block label.")
	}
	value, _, ok := strings.Cut(r.text[r.pos:], `"`)
	if !ok {
		return "", r.diagnostic(at, syntax.CodeSyntax, "Unterminated block label.")
	}
	if value == "" || strings.HasPrefix(value, "`") {
		return "", r.syntax("Expected a plain block label.")
	}
	r.pos += len(value) + 1
	return value, nil
}

func (r *reader) reserved() bool {
	if r.keyword("default") || r.keyword("linkStyle") || r.keyword("interpolate") {
		return true
	}
	for _, keyword := range []string{"accTitle", "accDescr"} {
		if !r.keyword(keyword) {
			continue
		}
		look := *r
		look.pos += len(keyword)
		look.space()
		if strings.HasPrefix(look.text[look.pos:], ":") || keyword == "accDescr" && strings.HasPrefix(look.text[look.pos:], "{") {
			return true
		}
	}
	return false
}

func white(ch rune) bool { return (unicode.IsSpace(ch) && ch != '\u0085') || ch == '\ufeff' }

func (r *reader) atSpace() bool {
	ch, _ := utf8.DecodeRuneInString(r.text[r.pos:])
	return white(ch)
}

func (r *reader) space() {
	for r.pos < len(r.text) {
		ch, n := utf8.DecodeRuneInString(r.text[r.pos:])
		if !white(ch) {
			break
		}
		r.pos += n
	}
}

func (r *reader) command(word string) bool {
	remaining, ok := strings.CutPrefix(r.text[r.pos:], word)
	if !ok {
		return false
	}
	ch, _ := utf8.DecodeRuneInString(remaining)
	return white(ch)
}

func (r *reader) keyword(word string) bool {
	remaining, ok := strings.CutPrefix(r.text[r.pos:], word)
	return ok && (len(remaining) == 0 || !wordByte(remaining[0]))
}

func wordByte(c byte) bool {
	return c == '_' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9'
}

func (r *reader) word() string {
	start := r.pos
	for r.pos < len(r.text) && wordByte(r.text[r.pos]) {
		r.pos++
	}
	return r.text[start:r.pos]
}

func (r *reader) digits() string {
	start := r.pos
	for r.pos < len(r.text) && r.text[r.pos] >= '0' && r.text[r.pos] <= '9' {
		r.pos++
	}
	return r.text[start:r.pos]
}

func (r *reader) oneOf(literals []string) string {
	for _, literal := range literals {
		if r.consume(literal) {
			return literal
		}
	}
	return ""
}

func (r *reader) consume(literal string) bool {
	if !strings.HasPrefix(r.text[r.pos:], literal) {
		return false
	}
	r.pos += len(literal)
	return true
}
