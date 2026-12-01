package syntax

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

func applyDirectives(lines []Line, config map[string]any) ([]Line, error) {
	kept := lines[:0]
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		start := directiveStart(line.Text)
		if start < 0 {
			kept = append(kept, line)
			continue
		}

		var visible strings.Builder
		from := 0
		for start >= 0 {
			afterLine, afterColumn, directive, ok := readDirective(lines, i, start+len("%%{"))
			if !ok {
				return nil, errorAt(CodeSyntax, line, utf8.RuneCountInString(line.Text[:start])+1, "Unterminated directive.")
			}
			mergeDirective(config, directive)
			visible.WriteString(line.Text[from:start])
			if afterLine != i {
				kept = appendVisible(kept, line.Number, visible.String())
				visible.Reset()
				i = afterLine
				line = lines[i]
				start = 0
			}
			// Keep the source columns of any diagram text after the directive.
			for _, ch := range line.Text[start:afterColumn] {
				if ch == '\t' {
					visible.WriteByte('\t')
				} else {
					visible.WriteByte(' ')
				}
			}
			from = afterColumn
			start = directiveStart(line.Text[from:])
			if start >= 0 {
				start += from
			}
		}
		visible.WriteString(line.Text[from:])
		kept = appendVisible(kept, line.Number, visible.String())
	}
	return kept, nil
}

func appendVisible(lines []Line, number int, text string) []Line {
	if trimSourceStart(text) != "" {
		return append(lines, Line{Number: number, Text: text})
	}
	return lines
}

func directiveStart(text string) int {
	if !strings.Contains(text, "%%{") {
		return -1
	}
	var quote byte
	for i := 0; i < len(text); i++ {
		ch := text[i]
		if quote != 0 {
			if ch == '\\' {
				i++
			} else if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '"', '\'', '`':
			quote = ch
		case '%':
			if strings.HasPrefix(text[i:], "%%{") {
				return i
			}
			if strings.HasPrefix(text[i:], "%%") {
				return -1
			}
		}
	}
	return -1
}

func readDirective(lines []Line, lineIndex, start int) (line, column int, body string, ok bool) {
	var text strings.Builder
	for i := lineIndex; i < len(lines); i++ {
		part := lines[i].Text[start:]
		if end := strings.Index(part, "}%%"); end >= 0 {
			text.WriteString(part[:end])
			return i, start + end + len("}%%"), text.String(), true
		}
		text.WriteString(part)
		text.WriteByte('\n')
		start = 0
	}
	return 0, 0, "", false
}

func mergeDirective(config map[string]any, text string) {
	name, args, _ := strings.Cut(text, ":")
	switch strings.TrimSpace(name) {
	case "wrap":
		config["wrap"] = true
	case "init", "initialize":
		var values map[string]any
		if json.Unmarshal([]byte(args), &values) != nil {
			if !strings.ContainsRune(args, '\'') || json.Unmarshal([]byte(jsonSingleQuotes(args)), &values) != nil {
				return
			}
		}
		mergeConfig(config, values)
	}
}

// Directives also use single-quoted strings in Mermaid documents.
func jsonSingleQuotes(text string) string {
	var normalized strings.Builder
	var quote byte
	for i := 0; i < len(text); i++ {
		ch := text[i]
		if ch == '\\' && quote != 0 && i+1 < len(text) {
			i++
			if quote != '\'' || text[i] != '\'' {
				normalized.WriteByte(ch)
			}
			normalized.WriteByte(text[i])
			continue
		}
		switch {
		case ch == '\'' && quote != '"':
			if quote == '\'' {
				quote = 0
			} else {
				quote = '\''
			}
			ch = '"'
		case ch == '"' && quote == '\'':
			normalized.WriteByte('\\')
		case ch == '"':
			if quote == '"' {
				quote = 0
			} else {
				quote = '"'
			}
		}
		normalized.WriteByte(ch)
	}
	return normalized.String()
}
