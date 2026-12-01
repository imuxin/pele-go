package agentflow

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func (p *parser) nodeStyle(keyword string) error {
	p.take(keyword)
	if !p.blanks() {
		return p.fail("Expected a space before the style target.")
	}
	ids := p.id()
	if ids == "" || !p.blanks() {
		return p.fail("Expected a style target followed by its definition.")
	}
	if keyword == "class" {
		class := p.id()
		if class == "" {
			return p.fail("Expected a class name.")
		}
		p.model.setClass(ids, class)
		return p.finish()
	}
	styles, err := p.styleList()
	if err != nil {
		return err
	}
	if keyword == "classDef" {
		p.model.defineClass(ids, styles)
	} else {
		p.model.styleVertex(ids, styles)
	}
	return p.finish()
}

func (m *model) defineClass(ids string, styles []string) {
	for id := range strings.SplitSeq(ids, ",") {
		m.classes[id] = append(m.classes[id], styles...)
	}
}

func (m *model) styleVertex(id string, styles []string) {
	if id != "connectors" && m.edgeByID[id] == nil {
		m.ensureVertex(id).addStyles(styles)
	}
}

func (m *model) setClass(ids, name string) {
	for id := range strings.SplitSeq(ids, ",") {
		if v := m.vertexByID[id]; v != nil {
			v.addClass(name)
		}
		if f := m.flowByID[id]; f != nil {
			f.classes = append(f.classes, name)
		}
		if e := m.edgeByID[id]; e != nil {
			e.classes = append(e.classes, name)
		}
	}
}

func (p *parser) styleList() ([]string, error) {
	var styles []string
	start, depth := p.pos, 0
	for !p.separator() {
		c := p.peek()
		if c == '\\' && strings.HasPrefix(p.rest(), `\,`) {
			p.pos += 2
			continue
		}
		if c == ',' && depth == 0 {
			styles = append(styles, p.text[start:p.pos])
			start = p.pos + 1
		}
		switch c {
		case '(':
			depth++
		case ')':
			depth--
		}
		p.pos++
	}
	styles = append(styles, p.text[start:p.pos])
	for i, style := range styles {
		styles[i] = strings.TrimSpace(strings.ReplaceAll(style, `\,`, ","))
		if styles[i] == "" {
			return nil, p.fail("Expected a style declaration.")
		}
	}
	return styles, nil
}

func (p *parser) linkStyle() error {
	at := p.pos
	p.take("linkStyle")
	if !p.blanks() {
		return p.fail("Expected an edge index or 'default'.")
	}
	positions := p.id()
	if positions == "" || !p.blanks() {
		return p.fail("Expected an edge index followed by its style.")
	}
	var curve string
	if p.keyword("interpolate") {
		p.take("interpolate")
		if !p.blanks() {
			return p.fail("Expected a curve name.")
		}
		curve = p.id()
		if curve == "" {
			return p.fail("Expected a curve name.")
		}
		p.blanks()
	}
	var styles []string
	if curve == "" || !p.separator() {
		var err error
		styles, err = p.styleList()
		if err != nil {
			return err
		}
	}
	if err := p.model.setLinkStyle(positions, curve, styles); err != nil {
		return p.errorAt(at, syntax.CodeSemantic, err.Error())
	}
	return p.finish()
}

func (m *model) setLinkStyle(positions, curve string, styles []string) error {
	if positions == "default" {
		if curve != "" {
			m.defaultCurve = curve
		}
		if styles != nil {
			m.defaultEdgeStyle = styles
		}
		return nil
	}
	if styles != nil && !hasFill(styles) {
		styles = append(styles, "fill:none")
	}
	for pos := range strings.SplitSeq(positions, ",") {
		i, err := strconv.Atoi(pos)
		if err != nil || i < 0 || i >= len(m.edges) {
			return fmt.Errorf("Edge index %q for linkStyle is out of bounds.", pos)
		}
		e := m.edges[i]
		if curve != "" {
			e.curve = curve
		}
		if styles != nil {
			e.styles = styles
		}
	}
	return nil
}

func hasFill(styles []string) bool {
	for _, style := range styles {
		if strings.HasPrefix(style, "fill:") {
			return true
		}
	}
	return false
}

func (p *parser) click() error {
	p.take("click")
	if !p.blanks() {
		return p.fail("Expected a node identifier after 'click'.")
	}
	ids := p.id()
	if ids == "" || !p.blanks() {
		return p.fail("Expected a link or callback after the node identifier.")
	}
	var url, target, tooltip string
	isLink := p.peek() == '"'
	if p.keyword("href") {
		p.take("href")
		p.blanks()
		isLink = true
	}
	if isLink {
		if p.peek() != '"' {
			return p.fail("Expected a quoted link.")
		}
		text, err := p.quoted()
		if err != nil {
			return err
		}
		url = text.text
	} else {
		if p.keyword("call") {
			p.take("call")
			p.blanks()
		}
		if p.id() == "" {
			return p.fail("Expected a callback name.")
		}
		if p.take("(") {
			end := strings.IndexByte(p.rest(), ')')
			if end < 0 {
				return p.fail("Unterminated callback arguments.")
			}
			p.pos += end + 1
		}
	}
	p.blanks()
	if p.peek() == '"' {
		text, err := p.quoted()
		if err != nil {
			return err
		}
		tooltip = text.text
		p.blanks()
	}
	if isLink && !p.separator() {
		target = p.id()
		switch target {
		case "_blank", "_self", "_parent", "_top":
		default:
			return p.fail("Expected a link target such as '_blank'.")
		}
	}
	p.model.markClickable(ids, url, target, tooltip, isLink)
	return p.finish()
}

func (m *model) markClickable(ids, url, target, tooltip string, isLink bool) {
	for id := range strings.SplitSeq(ids, ",") {
		if v := m.vertexByID[id]; v != nil {
			v.setClickDetails(url, target, tooltip, isLink)
		}
	}
	m.setClass(ids, "clickable")
}

func (v *vertex) setClickDetails(href, target, tooltip string, isLink bool) {
	if isLink {
		v.href, v.linkTarget = href, target
	}
	if tooltip != "" {
		v.tooltip = tooltip
	}
}

func (v *vertex) addStyles(styles []string) {
	v.styles = append(v.styles, styles...)
}

func (v *vertex) addClass(name string) {
	v.classes = append(v.classes, name)
}

func applyStyles(style scene.Style, declarations []string) scene.Style {
	for _, declaration := range declarations {
		key, value, _ := strings.Cut(declaration, ":")
		value = strings.TrimSpace(value)
		switch strings.TrimSpace(key) {
		case "fill":
			style.Fill = value
		case "stroke":
			style.Stroke = value
		case "stroke-width":
			if width, err := strconv.ParseFloat(strings.TrimSuffix(value, "px"), 64); err == nil && width > 0 && !math.IsInf(width, 0) {
				style.Width = width
			}
		case "stroke-dasharray":
			var dash []float64
			for _, token := range strings.FieldsFunc(value, func(r rune) bool { return r == ',' || unicode.IsSpace(r) }) {
				if n, err := strconv.ParseFloat(strings.TrimSuffix(token, "px"), 64); err == nil && n > 0 && !math.IsInf(n, 0) {
					dash = append(dash, n)
				}
			}
			style.Dash = dash
		}
	}
	return style
}
