package er

import (
	"maps"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/imuxin/pele-go/scene"
)

type styleRules map[string]string

type format struct {
	tags   []string
	styles styleRules
}

func (p *parser) inlineClasses() ([]string, error) {
	if !p.take(":::") {
		return nil, nil
	}
	return p.nameList()
}

func (p *parser) nameList() ([]string, error) {
	var names []string
	for {
		name, err := p.entityName()
		if err != nil {
			return nil, err
		}
		names = append(names, name)
		if !p.take(",") {
			return names, nil
		}
	}
}

func (p *parser) defineStyle() error {
	ids, err := p.nameList()
	if err != nil {
		return err
	}
	rules, err := p.readStyles()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if p.definitions[id] == nil {
			p.definitions[id] = make(styleRules)
		}
		maps.Copy(p.definitions[id], rules)
	}
	return nil
}

func (p *parser) styleNodes() error {
	ids, err := p.nameList()
	if err != nil {
		return err
	}
	rules, err := p.readStyles()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if entity := p.entityAt[id]; entity != nil {
			entity.format.merge(rules)
		}
		if group := p.groupAt[id]; group != nil {
			group.format.merge(rules)
		}
	}
	return nil
}

func (p *parser) tagNodes() error {
	ids, err := p.nameList()
	if err != nil {
		return err
	}
	tags, err := p.nameList()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if entity := p.entityAt[id]; entity != nil {
			entity.tag(tags...)
		}
		if group := p.groupAt[id]; group != nil {
			group.tag(tags...)
		}
	}
	return nil
}

func (p *parser) readStyles() (styleRules, error) {
	start := p.source
	text := p.statementText()
	rules := make(styleRules)
	for part := range strings.SplitSeq(text, ",") {
		property, value, ok := strings.Cut(part, ":")
		property = strings.ToLower(strings.TrimSpace(property))
		value = strings.TrimSpace(value)
		if !ok || property == "" || value == "" || strings.ContainsFunc(property, unicode.IsSpace) {
			return nil, start.error("Expected a style property and value separated by ':'.")
		}
		if strings.ContainsAny(value, "(){}<>\"'\\") {
			return nil, start.error("Invalid character in the ER style value.")
		}
		rules[property] = value
	}
	return rules, nil
}

func (f *format) tag(tags ...string) {
	f.tags = append(f.tags, tags...)
}

func (f *format) merge(rules styleRules) {
	if f.styles == nil {
		f.styles = make(styleRules)
	}
	maps.Copy(f.styles, rules)
}

func (f format) resolve(id string, definitions map[string]styleRules) (scene.Style, string) {
	resolved := make(styleRules)
	var classes []string
	for _, tag := range f.tags {
		maps.Copy(resolved, definitions[tag])
		if tag != "default" {
			classes = append(classes, tag)
		}
	}
	maps.Copy(resolved, f.styles)
	fill, ink := resolved["fill"], resolved["color"]
	if ink == "" {
		ink = scene.InkOn(fill, "")
	}
	return scene.Style{
		ID: id, Class: strings.Join(classes, " "), Fill: fill, Stroke: resolved["stroke"],
		Width: strokeWidth(resolved["stroke-width"]), Dash: dashArray(resolved["stroke-dasharray"]),
	}, ink
}

func strokeWidth(text string) float64 {
	value, _ := strconv.ParseFloat(strings.TrimSpace(strings.TrimSuffix(text, "px")), 64)
	if value > 0 && !math.IsInf(value, 0) {
		return value
	}
	return 0
}

func dashArray(text string) []float64 {
	var dash []float64
	for _, field := range strings.Fields(text) {
		value, err := strconv.ParseFloat(strings.TrimSuffix(field, "px"), 64)
		if err != nil || value < 0 || math.IsNaN(value) || math.IsInf(value, 0) {
			return nil
		}
		dash = append(dash, value)
	}
	return dash
}
