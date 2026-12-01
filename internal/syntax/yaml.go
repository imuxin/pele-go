package syntax

import (
	"fmt"
	"math"
	"math/big"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

const maxYAMLDepth = 64

type yamlReader struct {
	text   string
	lines  []Line
	starts []int
	line   int
}

func readYAML(lines []Line, margin string) (any, error) {
	r := yamlReader{lines: lines, starts: make([]int, 0, len(lines)+1)}
	var text strings.Builder
	for _, line := range lines {
		r.starts = append(r.starts, text.Len())
		text.WriteString(strings.TrimPrefix(line.Text, margin))
		text.WriteByte('\n')
	}
	r.starts = append(r.starts, text.Len())
	r.text = text.String()
	r.skipEmpty()
	if r.line == len(lines) {
		return nil, nil
	}

	indent, err := r.indent()
	if err != nil {
		return nil, err
	}
	value, err := r.readBlock(indent, 0)
	if err != nil {
		return nil, err
	}
	r.skipEmpty()
	if r.line < len(lines) && yamlPlainText(r.row(r.line)) == "..." {
		r.line++
		r.skipEmpty()
	}
	if r.line < len(lines) {
		return nil, r.fail(r.starts[r.line], "Unexpected content after the YAML document.")
	}
	return value, nil
}

func (r *yamlReader) readBlock(column, depth int) (any, error) {
	if depth > maxYAMLDepth {
		return nil, r.fail(r.starts[r.line]+column, "YAML nesting is too deep.")
	}
	s := r.row(r.line)[column:]
	switch {
	case yamlSequenceItem(s):
		return r.blockSequence(column, depth)
	case yamlKeyColon(s) >= 0:
		return r.blockMapping(column, depth)
	default:
		line := r.line
		r.line++
		return r.readInline(line, column, column-1, depth)
	}
}

func (r *yamlReader) blockMapping(indent, depth int) (map[string]any, error) {
	out := make(map[string]any)
	for {
		s := r.row(r.line)[indent:]
		colon := yamlKeyColon(s)
		if colon < 0 {
			return nil, r.fail(r.starts[r.line]+indent, "Expected a YAML mapping entry.")
		}
		key := yamlScalar(strings.TrimRight(s[:colon], " \t"))
		if s[0] == '"' || s[0] == '\'' {
			flow := yamlFlow{r: r, pos: r.starts[r.line] + indent}
			quoted, err := flow.quoted()
			if err != nil {
				return nil, err
			}
			key = quoted
		}
		column := indent + skipYAMLBlanks(s, colon+1)
		value, err := r.blockValue(column, indent, depth+1, true)
		if err != nil {
			return nil, err
		}
		out[yamlKey(key)] = value

		r.skipEmpty()
		if r.line == len(r.lines) || yamlPlainText(r.row(r.line)) == "..." {
			return out, nil
		}
		next, err := r.indent()
		if err != nil {
			return nil, err
		}
		if next < indent {
			return out, nil
		}
		if next > indent {
			return nil, r.fail(r.starts[r.line]+next, "Invalid indentation for a YAML mapping entry.")
		}
	}
}

func (r *yamlReader) blockSequence(indent, depth int) ([]any, error) {
	out := []any{}
	for {
		row := r.row(r.line)
		column := skipYAMLBlanks(row, indent+1)
		s := row[column:]
		var value any
		var err error
		if yamlSequenceItem(s) || yamlKeyColon(s) >= 0 {
			value, err = r.readBlock(column, depth+1)
		} else {
			value, err = r.blockValue(column, indent, depth+1, false)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, value)

		r.skipEmpty()
		if r.line == len(r.lines) {
			return out, nil
		}
		next, err := r.indent()
		if err != nil {
			return nil, err
		}
		if next != indent || !yamlSequenceItem(r.row(r.line)[next:]) {
			return out, nil
		}
	}
}

func (r *yamlReader) blockValue(column, indent, depth int, indentlessSequence bool) (any, error) {
	line := r.line
	r.line++
	if s := r.row(line)[column:]; s != "" && s[0] != '#' {
		return r.readInline(line, column, indent, depth)
	}
	r.skipEmpty()
	if r.line == len(r.lines) {
		return nil, nil
	}
	next, err := r.indent()
	if err != nil {
		return nil, err
	}
	if next > indent || next == indent && indentlessSequence && yamlSequenceItem(r.row(r.line)[next:]) {
		return r.readBlock(next, depth)
	}
	return nil, nil
}

func (r *yamlReader) readInline(line, column, indent, depth int) (any, error) {
	pos := r.starts[line] + column
	switch r.text[pos] {
	case '|', '>':
		return r.blockScalar(line, column, indent)
	case '{', '[', '"', '\'':
		flow := yamlFlow{r: r, pos: pos}
		value, err := flow.value(depth)
		if err != nil {
			return nil, err
		}
		endLine := r.lineAt(flow.pos)
		endColumn := flow.pos - r.starts[endLine]
		if yamlPlainText(r.row(endLine)[endColumn:]) != "" {
			return nil, r.fail(flow.pos, "Unexpected content after the YAML value.")
		}
		r.line = endLine + 1
		return value, nil
	default:
		return r.plainScalar(line, column, indent)
	}
}

func (r *yamlReader) plainScalar(line, column, indent int) (any, error) {
	part := yamlPlainText(r.row(line)[column:])
	if strings.ContainsRune("&*!%@`]}?,", rune(part[0])) || yamlBlockColon(part) >= 0 {
		return nil, r.fail(r.starts[line]+column, "Invalid YAML plain scalar.")
	}
	var text strings.Builder
	text.WriteString(part)
	breaks := 1
	for r.line < len(r.lines) {
		row := r.row(r.line)
		trimmed := strings.Trim(row, " \t")
		if trimmed == "" {
			breaks++
			r.line++
			continue
		}
		if trimmed[0] == '#' || yamlPlainText(trimmed) == "..." {
			break
		}
		next, err := r.indent()
		if err != nil {
			return nil, err
		}
		if next <= indent {
			break
		}
		part = yamlPlainText(trimmed)
		if yamlBlockColon(part) >= 0 || yamlSequenceItem(part) {
			return nil, r.fail(r.starts[r.line]+next, "Unexpected YAML collection after a scalar.")
		}
		writeFoldedBreak(&text, breaks)
		text.WriteString(part)
		breaks = 1
		r.line++
	}
	return yamlScalar(text.String()), nil
}

func (r *yamlReader) blockScalar(line, column, parentIndent int) (string, error) {
	header := yamlPlainText(r.row(line)[column:])
	var chomp byte
	indent := -1
	for i := 1; i < len(header); i++ {
		ch := header[i]
		switch {
		case (ch == '+' || ch == '-') && chomp == 0:
			chomp = ch
		case ch >= '1' && ch <= '9' && indent == -1:
			indent = max(0, parentIndent) + int(ch-'0')
		default:
			return "", r.fail(r.starts[line]+column+i, "Invalid YAML block scalar indicator.")
		}
	}

	var parts []string
	for r.line < len(r.lines) {
		row := r.row(r.line)
		spaces := leadingYAMLSpaces(row)
		if spaces == len(row) {
			parts = append(parts, "")
		} else {
			if indent == -1 && spaces > parentIndent {
				indent = spaces
			}
			if indent == -1 || spaces < indent {
				break
			}
			parts = append(parts, row[indent:])
		}
		r.line++
	}
	return joinBlockScalar(parts, header[0] == '>', chomp), nil
}

func joinBlockScalar(lines []string, folded bool, chomp byte) string {
	var text strings.Builder
	last := -1
	for i, line := range lines {
		if line == "" {
			continue
		}
		if folded && last >= 0 && !yamlBlank(lines[last][0]) && !yamlBlank(line[0]) {
			writeFoldedBreak(&text, i-last)
		} else {
			text.WriteString(strings.Repeat("\n", i-max(0, last)))
		}
		text.WriteString(line)
		last = i
	}
	if chomp == '+' {
		text.WriteString(strings.Repeat("\n", len(lines)-max(0, last)))
	} else if chomp != '-' && last >= 0 {
		text.WriteByte('\n')
	}
	return text.String()
}

func writeFoldedBreak(text *strings.Builder, breaks int) {
	if breaks == 1 {
		text.WriteByte(' ')
	} else {
		text.WriteString(strings.Repeat("\n", breaks-1))
	}
}

func (r *yamlReader) row(line int) string {
	return r.text[r.starts[line] : r.starts[line+1]-1]
}

func (r *yamlReader) skipEmpty() {
	for r.line < len(r.lines) {
		trimmed := strings.Trim(r.row(r.line), " \t")
		if trimmed != "" && trimmed[0] != '#' {
			return
		}
		r.line++
	}
}

func (r *yamlReader) indent() (int, error) {
	row := r.row(r.line)
	indent := leadingYAMLSpaces(row)
	if indent < len(row) && row[indent] == '\t' {
		return 0, r.fail(r.starts[r.line]+indent, "YAML indentation uses spaces.")
	}
	return indent, nil
}

func (r *yamlReader) lineAt(offset int) int {
	line := sort.Search(len(r.lines), func(i int) bool { return offset < r.starts[i+1] })
	return min(line, len(r.lines)-1)
}

func (r *yamlReader) fail(offset int, message string) *Error {
	i := r.lineAt(offset)
	line := r.lines[i]
	row := r.row(i)
	column := len(line.Text) - len(row) + min(offset-r.starts[i], len(row))
	return errorAt(CodeSyntax, line, utf8.RuneCountInString(line.Text[:column])+1, "Front matter is not valid YAML. "+message)
}

func leadingYAMLSpaces(text string) int {
	i := 0
	for i < len(text) && text[i] == ' ' {
		i++
	}
	return i
}

func yamlBlank(ch byte) bool { return ch == ' ' || ch == '\t' }

func skipYAMLBlanks(text string, i int) int {
	for i < len(text) && yamlBlank(text[i]) {
		i++
	}
	return i
}

func yamlSequenceItem(text string) bool {
	return text != "" && text[0] == '-' && (len(text) == 1 || yamlBlank(text[1]))
}

func yamlPlainText(text string) string {
	for i := 0; i < len(text); i++ {
		if text[i] == '#' && (i == 0 || yamlBlank(text[i-1])) {
			text = text[:i]
			break
		}
	}
	return strings.Trim(text, " \t")
}

func yamlKeyColon(text string) int {
	if text == "" {
		return -1
	}
	if quote := text[0]; quote == '"' || quote == '\'' {
		for i := 1; i < len(text); i++ {
			if quote == '"' && text[i] == '\\' {
				i++
				continue
			}
			if text[i] != quote {
				continue
			}
			if quote == '\'' && i+1 < len(text) && text[i+1] == quote {
				i++
				continue
			}
			colon := skipYAMLBlanks(text, i+1)
			if yamlBlockSeparator(text, colon) {
				return colon
			}
			break
		}
		return -1
	}
	if strings.ContainsRune("#:,[ ]{}&*!|>%@`?", rune(text[0])) {
		return -1
	}
	return yamlBlockColon(text)
}

func yamlBlockColon(text string) int {
	for i := 0; i < len(text); i++ {
		if text[i] == '#' && (i == 0 || yamlBlank(text[i-1])) {
			break
		}
		if yamlBlockSeparator(text, i) {
			return i
		}
	}
	return -1
}

func yamlBlockSeparator(text string, i int) bool {
	return i < len(text) && text[i] == ':' && (i+1 == len(text) || yamlBlank(text[i+1]))
}

func yamlKey(value any) string {
	if value == nil {
		return "null"
	}
	return fmt.Sprint(value)
}

var yamlDecimal = regexp.MustCompile(`^[-+]?([0-9]+(\.[0-9]*)?|\.[0-9]+)([eE][-+]?[0-9]+)?$`)

func yamlScalar(text string) any {
	switch text {
	case "", "~", "null", "Null", "NULL":
		return nil
	case "true", "True", "TRUE":
		return true
	case "false", "False", "FALSE":
		return false
	case ".nan", ".NaN", ".NAN":
		return math.NaN()
	case ".inf", ".Inf", ".INF", "+.inf", "+.Inf", "+.INF":
		return math.Inf(1)
	case "-.inf", "-.Inf", "-.INF":
		return math.Inf(-1)
	}
	if yamlDecimal.MatchString(text) {
		value, _ := strconv.ParseFloat(text, 64)
		return value
	}
	unsigned := strings.TrimLeft(text, "+-")
	if len(text)-len(unsigned) <= 1 && len(unsigned) > 2 && unsigned[0] == '0' {
		base := map[byte]int{'x': 16, 'o': 8, 'b': 2}[unsigned[1]]
		if base != 0 && unsigned[2] != '+' && unsigned[2] != '-' {
			if integer, ok := new(big.Int).SetString(unsigned[2:], base); ok {
				value, _ := integer.Float64()
				if text[0] == '-' {
					return -value
				}
				return value
			}
		}
	}
	return text
}
