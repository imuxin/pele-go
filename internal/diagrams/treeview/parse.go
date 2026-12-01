// Package treeview parses and lays out Mermaid file trees.
package treeview

import (
	"math"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type tree struct {
	title, accTitle, description string
	settings                     settings
	entries                      []entry
}

type entry struct {
	name, classes, icon, description string
	directory                        bool
	level, depth, parent             int
}

// Parse accepts indented entries and the light and heavy box-drawing prefixes
// produced by terminal tree commands.
func Parse(in syntax.Input) (scene.Model, error) {
	header := newSource(syntax.Line{Number: in.HeaderLine, Text: in.Header}, 0)
	tail, ok := strings.CutPrefix(header.text(), "treeView-beta")
	if !ok || !atEnd(tail) {
		return nil, header.fail("Expected the treeView-beta header.")
	}
	m := &tree{title: in.Title, settings: readSettings(in.Config)}
	iconConfig := readIcons(in.Config)
	var open []int
	var firstIndented source
	var sawIndent, boxed bool
	segmentWidth, edges := 0, 0
	for row := 0; row < len(in.Lines); row++ {
		line := in.Lines[row]
		at := newSource(line, 0)
		if atEnd(at.text()) {
			continue
		}
		if directive, value := readDirective(at.text()); directive != "" {
			if len(m.entries) > 0 {
				return nil, at.fail("Tree view metadata must precede entries.")
			}
			switch directive {
			case "title":
				if value != "" {
					m.title = value
				}
			case "accTitle":
				if title, ok := strings.CutPrefix(value, ":"); ok {
					m.accTitle = strings.TrimSpace(title)
				} else {
					return nil, at.fail("Expected ':' after accTitle.")
				}
			case "accDescr":
				var err error
				row, m.description, err = readDescription(in.Lines, row, at, value)
				if err != nil {
					return nil, err
				}
			}
			continue
		}
		level := utf8.RuneCountInString(line.Text[:at.pos])
		prefix, detail := boxPrefix(line)
		switch prefix {
		case guideOnly:
			continue
		case branchPrefix:
			if sawIndent {
				return nil, firstIndented.fail("Indented tree entries in box-drawing format need a branch prefix.")
			}
			boxed = true
			at = detail.at
			if atEnd(at.text()) {
				return nil, at.fail("Expected a file or directory name after the branch prefix.")
			}
			if segmentWidth == 0 && detail.column > 0 {
				segmentWidth = detail.column
			}
			level = 1
			if segmentWidth > 0 {
				level += int(math.Round(float64(detail.column) / float64(segmentWidth)))
			}
		case invalidGuide:
			return nil, at.fail("Expected a branch after the vertical tree line.")
		case plainPrefix:
			if level > 0 {
				if boxed {
					return nil, at.fail("Indented tree entries in box-drawing format need a branch prefix.")
				}
				if !sawIndent {
					firstIndented, sawIndent = at, true
				}
			}
		}
		n, next, err := readEntry(in.Lines, row, at)
		if err != nil {
			return nil, err
		}
		row = next
		n.level, n.parent = level, -1
		n.icon = n.iconWith(iconConfig)
		for len(open) > 0 && m.entries[open[len(open)-1]].level >= level {
			open = open[:len(open)-1]
		}
		if len(open) > 0 {
			if in.MaxEdges > 0 && edges >= in.MaxEdges {
				return nil, at.failCode(syntax.CodeLimit, "Tree view exceeds the configured edge limit.")
			}
			edges++
			n.depth = len(open)
			n.parent = open[n.depth-1]
		}
		open = append(open, len(m.entries))
		m.entries = append(m.entries, n)
	}
	return m, nil
}

type source struct {
	line syntax.Line
	pos  int
}

func newSource(line syntax.Line, pos int) source {
	return source{line: line, pos: len(line.Text) - len(strings.TrimLeftFunc(line.Text[pos:], unicode.IsSpace))}
}

func (at source) text() string { return at.line.Text[at.pos:] }

func (at source) fail(message string) error { return at.failCode(syntax.CodeSyntax, message) }

func (at source) failCode(code, message string) error {
	err := syntax.At(at.line, utf8.RuneCountInString(at.line.Text[:at.pos])+1, message).(*syntax.Error)
	err.Code = code
	return err
}

func atEnd(text string) bool {
	text = strings.TrimSpace(text)
	return text == "" || strings.HasPrefix(text, "%%")
}

type prefixKind uint8

const (
	plainPrefix prefixKind = iota
	branchPrefix
	guideOnly
	invalidGuide
)

type branch struct {
	at     source
	column int
}

func boxPrefix(line syntax.Line) (prefixKind, branch) {
	columns := 0
	vertical := false
	for pos, r := range line.Text {
		switch r {
		case ' ':
			columns++
		case '\t':
			columns += 4
		case '│', '┃':
			columns++
			vertical = true
		case '├', '└', '┣', '┗':
			offset := pos + utf8.RuneLen(r)
			for offset < len(line.Text) {
				ch, size := utf8.DecodeRuneInString(line.Text[offset:])
				if ch != '─' && ch != '━' {
					break
				}
				offset += size
			}
			return branchPrefix, branch{at: newSource(line, offset), column: columns}
		default:
			if vertical {
				return invalidGuide, branch{}
			}
			return plainPrefix, branch{}
		}
	}
	return guideOnly, branch{}
}

func readDirective(text string) (string, string) {
	if text == "title" || strings.HasPrefix(text, "title%%") {
		return "title", ""
	}
	for _, name := range []string{"title", "accTitle", "accDescr"} {
		if rest, ok := strings.CutPrefix(text, name); ok && rest != "" {
			r, _ := utf8.DecodeRuneInString(rest)
			if unicode.IsSpace(r) || name != "title" && (r == ':' || r == '{') {
				if name == "title" {
					rest, _, _ = strings.Cut(rest, "%%")
				}
				return name, strings.TrimSpace(rest)
			}
		}
	}
	return "", ""
}

func readDescription(lines []syntax.Line, row int, at source, text string) (int, string, error) {
	if value, ok := strings.CutPrefix(text, ":"); ok {
		return row, strings.TrimSpace(value), nil
	}
	value, ok := strings.CutPrefix(text, "{")
	if !ok {
		return row, "", at.fail("Expected ':' or '{' after accDescr.")
	}
	var parts []string
	for ; row < len(lines); row++ {
		part, tail, closed := strings.Cut(value, "}")
		parts = append(parts, strings.TrimSpace(part))
		if closed {
			if !atEnd(tail) {
				return row, "", newSource(lines[row], len(lines[row].Text)-len(tail)).fail("Unexpected text after accDescr.")
			}
			return row, strings.TrimSpace(strings.Join(parts, "\n")), nil
		}
		if row+1 < len(lines) {
			value = lines[row+1].Text
		}
	}
	return row, "", at.fail("Unterminated tree view accessibility description.")
}

func readEntry(lines []syntax.Line, row int, at source) (entry, int, error) {
	text := at.text()
	var n entry
	var rest string
	if text[0] == '"' || text[0] == '\'' {
		var err error
		n.name, rest, row, err = quotedName(lines, row, at)
		if err != nil {
			return entry{}, row, err
		}
		if r, _ := utf8.DecodeRuneInString(rest); rest != "" && !unicode.IsSpace(r) {
			return entry{}, row, source{line: lines[row], pos: len(lines[row].Text) - len(rest)}.fail("Expected a space after the quoted name.")
		}
	} else {
		pos := annotationStart(text)
		n.name, rest = strings.TrimRightFunc(text[:pos], unicode.IsSpace), text[pos:]
	}
	if strings.TrimSpace(n.name) == "" {
		return entry{}, row, at.fail("Expected a file or directory name.")
	}
	n.directory = strings.HasSuffix(n.name, "/")
	if err := n.readAnnotations(lines[row], rest); err != nil {
		return entry{}, row, err
	}
	return n, row, nil
}

func quotedName(lines []syntax.Line, row int, opening source) (name, tail string, end int, err error) {
	quote := opening.text()[0]
	text := opening.text()[1:]
	var value strings.Builder
	for {
		for i := 0; i < len(text); i++ {
			ch := text[i]
			if ch == quote {
				return value.String(), text[i+1:], row, nil
			}
			if ch == '\\' && i+1 < len(text) && text[i+1] == quote {
				i++
				ch = quote
			}
			value.WriteByte(ch)
		}
		row++
		if row >= len(lines) {
			return "", "", row, opening.fail("Unterminated quoted tree entry name.")
		}
		value.WriteByte('\n')
		text = lines[row].Text
	}
}

func annotationStart(text string) int {
	boundary := true
	for i, r := range text {
		if boundary && (r == ':' || r == '#' || r == 'i' || r == '@' || r == '%') {
			tail := text[i:]
			if strings.HasPrefix(tail, "::") || strings.HasPrefix(tail, "##") || strings.HasPrefix(tail, "icon(") || strings.HasPrefix(tail, "@{") || strings.HasPrefix(tail, "%%") {
				return i
			}
		}
		boundary = unicode.IsSpace(r)
	}
	return len(text)
}

var className = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)
var iconName = regexp.MustCompile(`^[A-Za-z0-9_-]+(?::[A-Za-z0-9_-]+)?$`)

func (n *entry) readAnnotations(line syntax.Line, rest string) error {
	for !atEnd(rest) {
		at := newSource(line, len(line.Text)-len(rest))
		text := at.text()
		switch {
		case strings.HasPrefix(text, "##"):
			n.description = strings.TrimSpace(text[2:])
			return nil
		case strings.HasPrefix(text, ":::"):
			value := strings.TrimLeftFunc(text[3:], unicode.IsSpace)
			end := strings.IndexFunc(value, unicode.IsSpace)
			if end == -1 {
				end = len(value)
			}
			if !className.MatchString(value[:end]) {
				return at.fail("Expected a class name after :::.")
			}
			n.classes = strings.TrimSpace(n.classes + " " + value[:end])
			rest = value[end:]
		case strings.HasPrefix(text, "icon("):
			name, tail, closed := strings.Cut(text[5:], ")")
			if !closed || name != "" && !iconName.MatchString(name) {
				return at.fail("Expected icon(name) or icon(pack:name).")
			}
			n.icon = name
			if name == "" {
				n.icon = "none"
			}
			if r, _ := utf8.DecodeRuneInString(tail); !atEnd(tail) && !unicode.IsSpace(r) {
				return source{line: line, pos: len(line.Text) - len(tail)}.fail("Expected a space after the icon annotation.")
			}
			rest = tail
		default:
			return at.fail("Unknown tree view annotation.")
		}
	}
	return nil
}
