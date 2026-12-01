package kanban

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
)

type metadataLine struct {
	at            cursor
	text, suffix  string
	prefixColumns int
}

func (p *cursor) readMetadata(item *card) error {
	start := *p
	p.pos += len("@{")
	lines, err := p.metadataLines(start)
	if err != nil {
		return err
	}
	fields, err := decodeMetadata(lines, start)
	if err != nil {
		return err
	}
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	for _, key := range keys {
		var value string
		switch scalar := fields[key].(type) {
		case string:
			value = scalar
		case float64, bool:
			value = fmt.Sprint(scalar)
		case nil:
		default:
			return fieldAt(lines, key, start).error(syntax.CodeSyntax, "Kanban metadata field "+key+" must be a scalar.")
		}
		switch key {
		case "label":
			if label := plainLabel(strings.TrimSpace(value)); label != "" {
				item.label = label
			}
		case "assigned", "assignee":
			if key == "assigned" || item.assigned == "" {
				item.assigned = value
			}
		case "ticket":
			item.ticket = value
		case "priority":
			item.priority = strings.ToLower(strings.Join(strings.Fields(value), " "))
		case "icon":
			item.icon = strings.TrimSpace(value)
		case "shape":
			// Mermaid accepts this shared metadata field but uses the card shape for every task.
			if value != "" && !shapeName.MatchString(value) {
				return fieldAt(lines, key, start).error(syntax.CodeSemantic, "Invalid Kanban metadata shape "+value+".")
			}
		default:
			return fieldAt(lines, key, start).error(syntax.CodeSyntax, "Unknown Kanban metadata field "+key+".")
		}
	}
	return nil
}

var shapeName = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
var blockIndicator = regexp.MustCompile(`:[ \t]*[|>][+-]?[1-9]?[+-]?[ \t]*(?:#.*)?$`)

func (p *cursor) metadataLines(start cursor) ([]metadataLine, error) {
	var lines []metadataLine
	var quote byte
	depth, blockIndent := 1, -1
	for ; p.row < len(p.lines); p.row, p.pos = p.row+1, 0 {
		at := *p
		text := p.rest()
		indent := len(text) - len(strings.TrimLeft(text, " \t"))
		if blockIndent >= 0 && (indent > blockIndent || strings.TrimSpace(text) == "") {
			lines = append(lines, metadataLine{at: at, text: text})
			continue
		}
		blockIndent = -1
		prev := byte(',')
		escapedBreak := false
	scan:
		for i := 0; i < len(text); i++ {
			ch := text[i]
			switch {
			case quote == '"' && ch == '\\':
				i++
				escapedBreak = i == len(text)
			case ch == quote:
				if quote == '\'' && i+1 < len(text) && text[i+1] == '\'' {
					i++
				} else {
					quote = 0
				}
			case quote != 0:
			case ch == '"' || ch == '\'' && strings.ContainsRune(",:[{?", rune(prev)):
				quote = ch
			case ch == '#' && (i == 0 || text[i-1] == ' ' || text[i-1] == '\t'):
				break scan
			case ch == '{':
				depth++
			case ch == '}':
				depth--
				if depth == 0 {
					p.pos += i + 1
					return append(lines, metadataLine{at: at, text: text[:i]}), nil
				}
			}
			if ch != ' ' && ch != '\t' {
				prev = ch
			}
		}
		part := metadataLine{at: at, text: text}
		if quote == '"' && !escapedBreak {
			// Keep physical line boundaries for YAML diagnostics and visual line breaks.
			part.suffix = `\n\`
		}
		if quote == 0 && depth == 1 && blockIndicator.MatchString(text) {
			blockIndent = indent
		}
		lines = append(lines, part)
	}
	return nil, start.error(syntax.CodeSyntax, "Unterminated Kanban metadata block.")
}

func decodeMetadata(lines []metadataLine, start cursor) (map[string]any, error) {
	// Use the same YAML decoder as document configuration. Track the synthetic
	// prefix on each line so decoder errors can point back to the task source.
	var yaml strings.Builder
	yaml.WriteString("---\nconfig:\n  metadata:\n")
	if len(lines) > 1 && strings.TrimSpace(lines[0].text) != "" {
		// The first entry may start beside @{, before the remaining entries' indentation.
		first := &lines[0]
		body := strings.TrimLeft(first.text, " \t")
		first.at.pos += len(first.text) - len(body)
		first.text = body
		indent := -1
		for _, part := range lines[1:] {
			if strings.TrimSpace(part.text) == "" {
				continue
			}
			n := len(part.text) - len(strings.TrimLeft(part.text, " \t"))
			if indent < 0 || n < indent {
				indent = n
			}
		}
		first.prefixColumns = max(0, indent)
	}
	for i := range lines {
		line := &lines[i]
		line.prefixColumns += 4
		yaml.WriteString(strings.Repeat(" ", line.prefixColumns))
		if len(lines) == 1 {
			yaml.WriteByte('{')
			line.prefixColumns++
		}
		yaml.WriteString(line.text)
		yaml.WriteString(line.suffix)
		if len(lines) == 1 {
			yaml.WriteByte('}')
		}
		yaml.WriteByte('\n')
	}
	yaml.WriteString("---\nkanban\n")
	in, err := syntax.Prepare(yaml.String(), yaml.Len(), 0, nil)
	if err != nil {
		at, message := start, err.Error()
		if diag, ok := err.(*syntax.Error); ok {
			message = strings.TrimPrefix(diag.Message, "Front matter is not valid YAML. ")
			if index := diag.Line - 4; index >= 0 && index < len(lines) {
				part := lines[index]
				at = part.at
				remaining := max(0, diag.Column-part.prefixColumns-1)
				for offset := 0; remaining > 0 && offset < len(part.text); remaining-- {
					_, n := utf8.DecodeRuneInString(part.text[offset:])
					offset += n
					at.pos += n
				}
			}
		}
		return nil, at.error(syntax.CodeSyntax, "Invalid Kanban metadata. "+message)
	}
	// Only a mapping can modify the item after successful YAML decoding.
	fields, _ := in.Config["metadata"].(map[string]any)
	return fields, nil
}

func fieldAt(lines []metadataLine, key string, fallback cursor) cursor {
	field := regexp.MustCompile(`(?:^|[{,])[ \t]*["']?(` + regexp.QuoteMeta(key) + `)["']?[ \t]*:`)
	for _, line := range lines {
		if match := field.FindStringSubmatchIndex(line.text); match != nil {
			at := line.at
			at.pos += match[2]
			return at
		}
	}
	return fallback
}
