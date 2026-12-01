// Package sankey parses and lays out Mermaid Sankey diagrams.
package sankey

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

type node struct {
	name, color        string
	incoming, outgoing []int
}

type link struct {
	from, to int
	weight   float64
	start    csvPosition
}

type diagram struct {
	title, alignment, linkColor, prefix, suffix string
	width, height, nodeWidth, gap               float64
	showValues, outlined                        bool
	nodes                                       []node
	links                                       []link
}

// Parse reads the three CSV fields of each link and keeps their source positions.
func Parse(in syntax.Input) (scene.Model, error) {
	header := syntax.Line{Number: in.HeaderLine, Text: in.Header}
	word, _, _ := strings.Cut(in.Header, "%%")
	word = strings.ToLower(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(word), "\ufeff")))
	if word != "sankey" && word != "sankey-beta" {
		return nil, syntax.At(header, 1, "Expected a sankey header followed by a line break.")
	}
	m := configure(in)
	cfg, _ := in.Config["sankey"].(map[string]any)
	colors, _ := cfg["nodeColors"].(map[string]any)
	ids := make(map[string]int)
	nodeID := func(name string) int {
		if id, ok := ids[name]; ok {
			return id
		}
		id := len(m.nodes)
		ids[name] = id
		color := seriesColor(id)
		if raw, ok := colors[name].(string); ok && scene.ValidColor(raw) {
			color = strings.TrimSpace(raw)
		}
		m.nodes = append(m.nodes, node{name: name, color: color})
		return id
	}

	limit := in.MaxEdges
	if limit <= 0 {
		limit = syntax.DefaultMaxEdges
	}
	r := csvReader{lines: in.Lines}
	for r.nextRecord() {
		start := r.position()
		fields, err := r.record()
		if err != nil {
			return nil, err
		}
		for _, name := range fields[:2] {
			if name.text == "" {
				return nil, name.start.error(syntax.CodeSyntax, "Expected a Sankey node name.")
			}
			decoded := syntax.DecodeEntities(strings.TrimSpace(name.text))
			if !utf8.ValidString(decoded) || strings.ContainsFunc(decoded, invalidNameChar) {
				return nil, name.start.error(syntax.CodeSyntax, "Invalid character in Sankey node name.")
			}
		}
		weight, err := strconv.ParseFloat(numberPrefix.FindString(strings.TrimSpace(fields[2].text)), 64)
		if err != nil || math.IsInf(weight, 0) || math.IsNaN(weight) {
			return nil, fields[2].start.error(syntax.CodeSyntax, "Expected a finite Sankey link value.")
		}
		if len(m.links) == limit {
			return nil, start.error(syntax.CodeLimit, fmt.Sprintf("Sankey exceeds the limit of %d links.", limit))
		}
		from := nodeID(strings.TrimSpace(fields[0].text))
		to := nodeID(strings.TrimSpace(fields[1].text))
		id := len(m.links)
		m.nodes[from].outgoing = append(m.nodes[from].outgoing, id)
		m.nodes[to].incoming = append(m.nodes[to].incoming, id)
		m.links = append(m.links, link{from: from, to: to, weight: weight, start: start})
	}
	if len(m.links) == 0 {
		return nil, syntax.At(header, utf8.RuneCountInString(in.Header)+1, "Expected at least one Sankey CSV row.")
	}
	return m, nil
}

// Mermaid treats a decimal prefix such as "2e1 kWh" as a weight of 20.
var numberPrefix = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?`)

func invalidNameChar(r rune) bool {
	return (unicode.IsControl(r) && r != '\n') || r == '\ufffe' || r == '\uffff'
}

func configure(in syntax.Input) diagram {
	cfg, _ := in.Config["sankey"].(map[string]any)
	align, _ := cfg["nodeAlignment"].(string)
	color, _ := cfg["linkColor"].(string)
	color = strings.TrimSpace(color)
	if color != "target" && !scene.ValidColor(color) {
		color = ""
	}
	return diagram{
		title: in.Title, width: setting(cfg["width"], 600, 1, 10000), height: setting(cfg["height"], 400, 1, 10000),
		nodeWidth: setting(cfg["nodeWidth"], 10, 1, 200), gap: setting(cfg["nodePadding"], 12, 0, 200),
		showValues: cfg["showValues"] != false, outlined: cfg["labelStyle"] == "outlined", alignment: align,
		linkColor: color, prefix: labelSetting(cfg["prefix"]), suffix: labelSetting(cfg["suffix"]),
	}
}

func setting(raw any, fallback, low, high float64) float64 {
	var n float64
	switch v := raw.(type) {
	case float64:
		n = v
	case int:
		n = float64(v)
	default:
		return fallback
	}
	if n < low || math.IsNaN(n) || math.IsInf(n, 0) {
		return fallback
	}
	return min(n, high)
}

func labelSetting(raw any) string {
	switch v := raw.(type) {
	case string:
		return v
	case int:
		return strconv.Itoa(v)
	case float64:
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			return strconv.FormatFloat(v, 'g', -1, 64)
		}
	}
	return ""
}

func seriesColor(i int) string { return "series-" + strconv.Itoa(1+i%8) }
