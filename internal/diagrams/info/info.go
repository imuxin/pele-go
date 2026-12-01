// Package info parses and lays out Mermaid's version display.
package info

import (
	"math"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

const versionLabel = "Pele v1.13.0"

type model struct {
	title, accTitle, description string
}

// Parse reads an info diagram and its optional title and accessibility labels.
func Parse(in syntax.Input) (scene.Model, error) {
	lines := make([]syntax.Line, 1, len(in.Lines)+1)
	lines[0] = syntax.Line{Number: in.HeaderLine, Text: in.Header}
	lines = append(lines, in.Lines...)
	header := strings.TrimLeftFunc(in.Header, unicode.IsSpace)
	text, ok := keyword(header, "info")
	if !ok {
		return nil, at(lines[0], header, "Expected an info header.")
	}

	var m model
	allowShowInfo := true
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if i > 0 {
			text = line.Text
		}
		text = strings.TrimLeft(text, " \t")
		if allowShowInfo {
			if rest, ok := keyword(text, "showInfo"); ok {
				allowShowInfo = false
				text = strings.TrimLeft(rest, " \t")
			}
		}
		if text == "" || strings.HasPrefix(text, "%%") {
			continue
		}
		allowShowInfo = false
		if rest, ok := keyword(text, "title"); ok {
			m.title = lineValue(rest)
			continue
		}
		if rest, ok := strings.CutPrefix(text, "accTitle"); ok {
			rest = strings.TrimLeft(rest, " \t")
			if value, ok := strings.CutPrefix(rest, ":"); ok {
				m.accTitle = lineValue(value)
				continue
			}
			return nil, at(line, rest, "Expected ':' after accTitle.")
		}
		if rest, ok := strings.CutPrefix(text, "accDescr"); ok {
			rest = strings.TrimLeft(rest, " \t")
			if value, ok := strings.CutPrefix(rest, ":"); ok {
				m.description = lineValue(value)
				continue
			}
			var err error
			i, m.description, err = description(lines, i, rest)
			if err != nil {
				return nil, err
			}
			continue
		}
		return nil, at(line, text, "Expected a title or the end of the info diagram.")
	}
	if m.title == "" {
		m.title = in.Title
	}
	return m, nil
}

func keyword(text, word string) (string, bool) {
	rest, ok := strings.CutPrefix(text, word)
	return rest, ok && (rest == "" || rest[0] == ' ' || rest[0] == '\t' || strings.HasPrefix(rest, "%%"))
}

func lineValue(text string) string {
	value, _, _ := strings.Cut(text, "%%")
	return strings.Join(strings.Fields(value), " ")
}

func description(lines []syntax.Line, i int, rest string) (int, string, error) {
	opening, location := lines[i], rest
	for rest == "" && i+1 < len(lines) {
		i++
		rest = strings.TrimLeft(lines[i].Text, " \t")
	}
	value, ok := strings.CutPrefix(rest, "{")
	if !ok {
		return i, "", at(opening, location, "Expected ':' or '{' after accDescr.")
	}
	var parts []string
	for ; i < len(lines); i++ {
		body, trailing, closed := strings.Cut(value, "}")
		if text := strings.Join(strings.Fields(body), " "); text != "" {
			parts = append(parts, text)
		}
		if closed {
			trailing = strings.TrimLeft(trailing, " \t")
			if trailing != "" && !strings.HasPrefix(trailing, "%%") {
				return i, "", at(lines[i], trailing, "Expected a line break after the accessibility description.")
			}
			return i, strings.Join(parts, "\n"), nil
		}
		if i+1 < len(lines) {
			value = lines[i+1].Text
		}
	}
	return i, "", at(opening, location, "Unterminated accessibility description.")
}

func at(line syntax.Line, remaining, message string) error {
	column := utf8.RuneCountInString(line.Text[:len(line.Text)-len(remaining)]) + 1
	return syntax.At(line, column, message)
}

var titleBreak = regexp.MustCompile(`(?i)<br\s*/?>|\\n|\r\n?|\n`)

func (m model) Layout(opts scene.Options) (scene.Drawing, error) {
	size := opts.FontSize
	if size <= 0 || math.IsNaN(size) || math.IsInf(size, 0) {
		size = 16
	}
	pad := opts.Padding
	if pad <= 0 || math.IsNaN(pad) || math.IsInf(pad, 0) {
		pad = 8
	}
	opts.FontSize = size
	lineHeight := 1.5 * size
	drawing := scene.Drawing{Title: m.accTitle, Description: m.description}
	if drawing.Title == "" {
		drawing.Title = m.title
	}
	width, height := opts.Measure(versionLabel), 2*pad+lineHeight
	var titles []string
	if m.title != "" {
		titles = titleBreak.Split(m.title, -1)
		width = max(width, opts.Measure(m.title))
		height += 8 + float64(len(titles))*lineHeight
	}
	drawing.Width, drawing.Height = math.Ceil(width+2*pad), math.Ceil(height)
	x, y := drawing.Width/2, pad+size*1.1
	for _, title := range titles {
		if title != "" {
			drawing.Label(x, y, title, size, "middle", scene.Style{Fill: "fg", Class: "pele-title"})
		}
		y += lineHeight
	}
	if len(titles) > 0 {
		y += 8
	}
	drawing.Label(x, y, versionLabel, size, "middle", scene.Style{Fill: "muted", Class: "pele-version"})
	return drawing, nil
}
