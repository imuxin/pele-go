// Package timeline parses and lays out Mermaid timelines.
package timeline

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type timeline struct {
	title, accTitle, description string
	vertical, singleColor        bool
	palette                      [8]seriesPaint
	sections                     []string
	periods                      []period
}

type period struct {
	text    string
	section int
	events  []string
}

// Parse reads a timeline in source order, including events on continuation lines.
func Parse(in syntax.Input) (scene.Model, error) {
	src := newSource(in)
	rest := strings.TrimLeftFunc(src.text, isSpace)
	if !keyword(rest, "timeline") {
		return nil, src.fail(rest, "Expected a timeline header.")
	}
	m := timeline{title: in.Title}
	config, _ := in.Config["timeline"].(map[string]any)
	m.singleColor, _ = config["disableMulticolor"].(bool)
	variables, _ := in.Config["themeVariables"].(map[string]any)
	for i := range m.palette {
		raw, _ := variables["cScale"+strconv.Itoa(i)].(string)
		m.palette[i] = readSeriesPaint(raw)
	}
	rest = rest[len("timeline"):]
	if dir := strings.TrimLeft(rest, " \t"); len(dir) < len(rest) {
		switch {
		case keyword(dir, "td"):
			m.vertical, rest = true, dir[2:]
		case keyword(dir, "lr"):
			rest = dir[2:]
		}
	}
	for rest = statement(rest); rest != ""; rest = statement(rest) {
		switch {
		case keyword(rest, "timeline"):
			return nil, src.fail(rest, "Unexpected timeline header in the body.")
		case keyword(rest, "title") && (rest[5:] == "" || startsSpace(rest[5:])):
			value, tail, _ := strings.Cut(rest[5:], "\n")
			if strings.TrimSpace(value) != "" {
				_, n := utf8.DecodeRuneInString(value)
				m.title = value[n:]
			}
			rest = tail
		default:
			var err error
			rest, err = m.readStatement(src, rest)
			if err != nil {
				return nil, err
			}
		}
	}
	return m, nil
}

func (m *timeline) readStatement(src source, text string) (string, error) {
	if len(text) >= 8 {
		value := strings.TrimLeftFunc(text[8:], isSpace)
		switch {
		case strings.EqualFold(text[:8], "acctitle") && strings.HasPrefix(value, ":"):
			m.accTitle, value = readAccessibleLine(value[1:])
			return value, nil
		case strings.EqualFold(text[:8], "accdescr") && strings.HasPrefix(value, ":"):
			m.description, value = readAccessibleLine(value[1:])
			return value, nil
		case strings.EqualFold(text[:8], "accdescr") && strings.HasPrefix(value, "{"):
			body, tail, closed := strings.Cut(value[1:], "}")
			if !closed {
				return "", src.fail(text, "Unterminated accessibility description.")
			}
			if body = strings.TrimFunc(body, isSpace); body != "" {
				m.description = descriptionIndent.ReplaceAllString(body, "\n")
			}
			return tail, nil
		}
	}
	if len(text) > 7 && strings.EqualFold(text[:7], "section") && startsSpace(text[7:]) {
		_, n := utf8.DecodeRuneInString(text[7:])
		value := text[7+n:]
		if end := strings.IndexAny(value, ":\n"); end != 0 {
			if end == -1 {
				end = len(value)
			}
			m.sections = append(m.sections, value[:end])
			return value[end:], nil
		}
	}
	if text[0] == ':' {
		value, tail, ok := readEvent(text)
		if !ok {
			return "", src.fail(text, "Expected whitespace and event text after ':'.")
		}
		if len(m.periods) == 0 {
			err := src.fail(text, "An event needs a time period before it.").(*syntax.Error)
			err.Code = syntax.CodeSemantic
			return "", err
		}
		p := &m.periods[len(m.periods)-1]
		p.events = append(p.events, value)
		return tail, nil
	}
	end := periodEnd(text)
	m.periods = append(m.periods, period{text: text[:end], section: len(m.sections) - 1})
	return text[end:], nil
}

func readEvent(text string) (string, string, bool) {
	r, n := utf8.DecodeRuneInString(text[1:])
	if !isSpace(r) {
		return "", text, false
	}
	value := text[1+n:]
	end := 0
	for end < len(value) && value[end] != '\n' {
		if value[end] == ':' && startsSpace(value[end+1:]) {
			break
		}
		end++
	}
	return value[:end], value[end:], end > 0
}

// Entity escapes are part of the label, even where a raw '#' starts a comment.
var hashEntity = regexp.MustCompile(`^#[A-Za-z0-9_]+;`)

func periodEnd(text string) int {
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case ':', '\n':
			return i
		case '#':
			if entity := hashEntity.FindString(text[i:]); entity != "" {
				i += len(entity) - 1
			} else {
				return i
			}
		}
	}
	return len(text)
}

var descriptionIndent = regexp.MustCompile(`\n[\s\p{Zs}\x{feff}]+`)

func readAccessibleLine(text string) (string, string) {
	value, tail, _ := strings.Cut(strings.TrimLeftFunc(text, isSpace), "\n")
	return strings.TrimFunc(value, isSpace), tail
}

func statement(text string) string {
	for text != "" {
		switch {
		case text[0] == '\n':
			text = text[1:]
		case startsSpace(text):
			text = strings.TrimLeftFunc(text, isSpace)
		case text[0] == '#' && !hashEntity.MatchString(text), text[0] == '%' && !strings.HasPrefix(text, "%{"):
			_, text, _ = strings.Cut(text, "\n")
		default:
			return text
		}
	}
	return ""
}

func keyword(text, word string) bool {
	n := len(word)
	if len(text) < n || !strings.EqualFold(text[:n], word) {
		return false
	}
	if len(text) == n {
		return true
	}
	c := text[n]
	return !(c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z')
}

func startsSpace(text string) bool {
	r, _ := utf8.DecodeRuneInString(text)
	return isSpace(r)
}

func isSpace(r rune) bool { return r == '\ufeff' || r != '\u0085' && unicode.IsSpace(r) }

type source struct {
	text  string
	lines []syntax.Line
}

func newSource(in syntax.Input) source {
	lines := append([]syntax.Line{{Number: in.HeaderLine, Text: in.Header}}, in.Lines...)
	var text strings.Builder
	for _, line := range lines {
		text.WriteString(line.Text)
		text.WriteByte('\n')
	}
	return source{text: text.String(), lines: lines}
}

func (s source) fail(rest, message string) error {
	at := len(s.text) - len(rest)
	for _, line := range s.lines {
		if at <= len(line.Text) {
			return syntax.At(line, utf8.RuneCountInString(line.Text[:at])+1, message)
		}
		at -= len(line.Text) + 1
	}
	last := s.lines[len(s.lines)-1]
	return syntax.At(last, utf8.RuneCountInString(last.Text)+1, message)
}
