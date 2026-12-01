package class

import (
	"maps"
	"math"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/imuxin/pele-go/scene"
)

type classTag struct {
	name  string
	since int
}

type declaration struct {
	value string
	order int
}

type styleRules map[string]declaration

func (p *parser) defineStyle() error {
	var tags []string
	for {
		tag := p.word()
		if tag == "" {
			return p.error("Expected a name for the style class.")
		}
		tags = append(tags, tag)
		if !p.take(",") {
			break
		}
	}
	rules, err := p.readStyles()
	if err != nil {
		return err
	}
	for _, tag := range tags {
		if p.definitions[tag] == nil {
			p.definitions[tag] = make(styleRules)
		}
		maps.Copy(p.definitions[tag], rules)
	}
	return nil
}

func (p *parser) styleClass() error {
	name, err := p.className()
	if err != nil {
		return err
	}
	rules, err := p.readStyles()
	if err != nil {
		return err
	}
	if box := p.boxes[name.id]; box != nil {
		if box.styles == nil {
			box.styles = make(styleRules)
		}
		maps.Copy(box.styles, rules)
	}
	return nil
}

func (p *parser) tagClasses() error {
	ids, err := p.quoted('"')
	if err != nil {
		return err
	}
	tag := p.word()
	if tag == "" {
		return p.error("Expected a style class after cssClass targets.")
	}
	for id := range strings.SplitSeq(ids, ",") {
		if box := p.boxes[styleTarget(strings.TrimSpace(id))]; box != nil {
			box.tags = append(box.tags, classTag{tag, p.order})
		}
	}
	return nil
}

func styleTarget(name string) string {
	if name != "" && name[0] >= '0' && name[0] <= '9' {
		return ""
	}
	id, _, _ := strings.Cut(name, "~")
	return id
}

func (p *parser) readStyles() (styleRules, error) {
	start := p.source
	rules := make(styleRules)
	text := p.lineText()
	for {
		part, rest := cutDeclaration(text)
		property, value, ok := strings.Cut(part, ":")
		property = strings.ToLower(strings.TrimSpace(property))
		value = strings.TrimSpace(strings.ReplaceAll(value, `\,`, ","))
		if !ok || property == "" || value == "" || strings.ContainsFunc(property, unicode.IsSpace) {
			return nil, start.error("Expected a style property and value separated by ':'.")
		}
		rules[property] = declaration{value, p.order}
		if rest == "" {
			return rules, nil
		}
		text = rest
	}
}

func cutDeclaration(text string) (string, string) {
	var depth int
	var quote byte
	for i := 0; i < len(text); i++ {
		ch := text[i]
		if ch == '\\' {
			i++
			continue
		}
		if quote != 0 {
			if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '"', '\'':
			quote = ch
		case '(':
			depth++
		case ')':
			depth--
		case ',':
			if depth == 0 {
				return text[:i], text[i+1:]
			}
		}
	}
	return text, ""
}

func resolveStyle(box *classBox, definitions map[string]styleRules) (scene.Style, string) {
	base, overrides := make(styleRules), maps.Clone(box.styles)
	if overrides == nil {
		overrides = make(styleRules)
	}
	var classes []string
	for _, tag := range box.tags {
		if tag.name != "default" {
			classes = append(classes, tag.name)
		}
		for property, decl := range definitions[tag.name] {
			base[property] = decl
			// Definitions also affect boxes already bearing the class when the rule is written.
			if decl.order > tag.since && decl.order > overrides[property].order {
				overrides[property] = decl
			}
		}
	}
	maps.Copy(base, overrides)
	fill, ink := base["fill"].value, base["color"].value
	if ink == "" {
		ink = scene.InkOn(fill, "")
	}
	return scene.Style{
		ID: box.id, Class: strings.Join(classes, " "),
		Fill: fill, Stroke: base["stroke"].value,
		Width: strokeWidth(base["stroke-width"].value),
		Dash:  dashArray(base["stroke-dasharray"].value),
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
	for field := range strings.FieldsFuncSeq(text, func(r rune) bool { return unicode.IsSpace(r) || r == ',' }) {
		value, err := strconv.ParseFloat(strings.TrimSuffix(field, "px"), 64)
		if err != nil || value < 0 || math.IsNaN(value) || math.IsInf(value, 0) {
			return nil
		}
		dash = append(dash, value)
	}
	return dash
}

func (p *parser) interaction(kind string) error {
	name, err := p.className()
	if err != nil {
		return err
	}
	if kind == "" {
		switch {
		case p.keyword("href"):
			kind = "href"
		case p.keyword("call"):
			kind = "call"
		default:
			return p.error("Expected 'href' or 'call' after the clicked class.")
		}
	}
	var href, target, tooltip string
	if kind == "call" {
		if err := p.callbackCall(); err != nil {
			return err
		}
	} else {
		value, err := p.quoted('"')
		if err != nil {
			return err
		}
		if kind == "href" {
			href, target = value, "_blank"
		}
	}
	if p.has("\"") {
		tooltip, err = p.quoted('"')
		if err != nil {
			return err
		}
	}
	if kind == "href" {
		for _, option := range []string{"_self", "_blank", "_parent", "_top"} {
			if p.keyword(option) {
				target = option
				break
			}
		}
	}
	if styleTarget(name.id) != "" {
		if box := p.boxes[name.id]; box != nil {
			if kind == "href" {
				box.href, box.target = href, target
			}
			if tooltip != "" {
				box.tooltip = tooltip
			}
			box.tags = append(box.tags, classTag{"clickable", p.order})
		}
	}
	return nil
}

func normalizeWebLink(href string) string {
	parsed, err := url.Parse(href)
	if err == nil && (strings.EqualFold(parsed.Scheme, "https") || strings.EqualFold(parsed.Scheme, "http")) {
		if parsed.Path == "" {
			parsed.Path = "/"
		}
		return parsed.String()
	}
	return href
}
