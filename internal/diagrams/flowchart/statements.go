package flowchart

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"

	"github.com/imuxin/pele-go/internal/graph"
	"github.com/imuxin/pele-go/internal/syntax"
)

func (p *parser) openGroup() error {
	opening := p.pos
	p.take("subgraph")
	p.horizontal()
	var name string
	if strings.HasPrefix(p.rest(), `"`) {
		var err error
		name, err = p.quote()
		if err != nil {
			return err
		}
	} else {
		start := p.pos
		for !p.statementEnd() && !strings.HasPrefix(p.rest(), "[") {
			if strings.ContainsRune(`](){}|@"`, rune(p.rest()[0])) {
				return p.fail(p.pos, "Unexpected delimiter in subgraph name. Quote the title to include it as text.")
			}
			p.pos++
		}
		name = strings.TrimSpace(p.text[start:p.pos])
	}
	p.horizontal()
	id, title := name, name
	if p.take("[") {
		text, _, err := p.label(p.pos-1, "]")
		if err != nil {
			return err
		}
		title = text
	} else {
		id = strings.Trim(name, "`")
		if strings.ContainsFunc(id, unicode.IsSpace) {
			id = ""
		}
	}
	p.open = append(p.open, &group{
		Group:   graph.Group{ID: strings.TrimSpace(id), Label: displayLabel(title, false)},
		opening: opening,
	})
	return nil
}

func (p *parser) closeGroup() error {
	at := p.pos
	p.take("end")
	n := len(p.open)
	if n == 0 {
		return p.fail(at, "Unexpected 'end' without a subgraph.")
	}
	g := p.open[n-1]
	p.open = p.open[:n-1]
	if g.ID == "" {
		g.ID = "subGraph" + strconv.Itoa(p.closedGroups)
	}
	p.closedGroups++
	if p.groupByID[g.ID] == nil {
		p.groups = append(p.groups, g)
		p.groupByID[g.ID] = g
	}
	// Inner groups claim their members first. Reusing a group ID extends its
	// membership and keeps the original title and direction.
	for _, id := range g.members {
		if p.parents[id] == "" && id != g.ID {
			p.parents[id] = g.ID
		}
	}
	g.members = nil
	if n := len(p.open); n > 0 {
		outer := p.open[n-1]
		outer.members = append(outer.members, g.ID)
	}
	return nil
}

func (p *parser) members(ids []string) {
	if n := len(p.open); n > 0 {
		g := p.open[n-1]
		g.members = append(g.members, ids...)
	}
}

func (p *parser) groupDirection() error {
	at := p.pos
	p.take("direction")
	dir, err := p.readDirection()
	if err != nil {
		return err
	}
	if n := len(p.open); n > 0 {
		p.open[n-1].Direction = dir
		return nil
	}
	return p.fail(at, "'direction' requires a subgraph. Set the diagram direction in its header.")
}

func (p *parser) metadataKeyword(name string, delimiter byte) bool {
	if !strings.HasPrefix(p.rest(), name) {
		return false
	}
	at := skipSpace(p.text, p.pos+len(name), false)
	return at < len(p.text) && p.text[at] == delimiter
}

func (p *parser) accessibilityLine() {
	title := p.take("accTitle")
	if !title {
		p.take("accDescr")
	}
	p.horizontal()
	p.take(":")
	// Accessibility values run to the physical line end. Semicolons and
	// inline %% belong to the value, and the renderer decodes entities.
	value, _, _ := strings.Cut(p.rest(), "\n")
	p.pos += len(value)
	value = strings.TrimSpace(value)
	if title {
		p.accTitle = value
	} else {
		p.description = value
	}
}

func (p *parser) accessibilityBlock() error {
	p.take("accDescr")
	p.horizontal()
	at := p.pos
	p.take("{")
	body, _, ok := strings.Cut(p.rest(), "}")
	if !ok {
		return p.fail(at, "Unterminated accessibility description. Expected '}'.")
	}
	p.pos += len(body) + 1
	p.description = tidyLines(body)
	return nil
}

func (p *parser) idList() ([]string, error) {
	var ids []string
	for {
		p.horizontal()
		id, err := p.readID(false)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
		end := p.pos
		p.horizontal()
		if !p.take(",") {
			p.pos = end
			return ids, nil
		}
	}
}

func (p *parser) styleStatement(keyword string) error {
	p.take(keyword)
	p.horizontal()
	ids, err := p.idList()
	if err != nil {
		return err
	}
	style, err := p.readAppearance()
	if err != nil {
		return err
	}
	for _, id := range ids {
		if keyword == "classDef" {
			def := p.classes[id]
			def.apply(style)
			p.classes[id] = def
		} else {
			p.addNode(id).style.apply(style)
		}
	}
	return nil
}

func (p *parser) classStatement() error {
	p.take("class")
	p.horizontal()
	ids, err := p.idList()
	if err != nil {
		return err
	}
	p.horizontal()
	classes, err := p.idList()
	if err != nil {
		return err
	}
	for _, id := range ids {
		p.applyClasses(id, classes)
	}
	return nil
}

func (p *parser) applyClasses(id string, classes []string) {
	if n := p.nodeByID[id]; n != nil {
		n.classes = append(n.classes, classes...)
	}
	if e := p.edgeByID[id]; e != nil {
		e.classes = append(e.classes, classes...)
	}
	if g := p.groupByID[id]; g != nil {
		g.classes = append(g.classes, classes...)
	}
}

func (p *parser) linkStyle() error {
	p.take("linkStyle")
	p.horizontal()
	at := p.pos
	ids, err := p.idList()
	if err != nil {
		return err
	}
	var indices []int
	defaults := len(ids) == 1 && ids[0] == "default"
	if !defaults {
		for _, id := range ids {
			index, err := strconv.ParseUint(id, 10, 63)
			if err != nil {
				return p.fail(at, "Expected nonnegative edge indices or 'default'.")
			}
			if index >= uint64(len(p.edges)) {
				diagnostic := p.fail(at, fmt.Sprintf("The index %s for linkStyle is out of bounds. Valid indices for linkStyle are between 0 and %d.", id, len(p.edges)-1))
				diagnostic.Code = syntax.CodeSemantic
				return diagnostic
			}
			indices = append(indices, int(index))
		}
	}
	p.horizontal()
	var curve string
	if p.followedBySpace("interpolate") {
		p.take("interpolate")
		p.horizontal()
		curve, err = p.readID(false)
		if err != nil {
			return err
		}
		p.horizontal()
	}
	var style appearance
	styled := curve == "" || !p.statementEnd()
	if styled {
		style, err = p.readAppearance()
		if err != nil {
			return err
		}
	}
	if defaults {
		if curve != "" {
			p.edgeCurve = curve
		}
		if styled {
			p.edgeStyle = style
		}
	}
	for _, index := range indices {
		if curve != "" {
			p.edges[index].curve = curve
		}
		if styled {
			p.edges[index].style = style
		}
	}
	return nil
}

func (p *parser) click() error {
	p.take("click")
	ids, err := p.idList()
	if err != nil {
		return err
	}
	p.horizontal()
	var href, tooltip, target string
	link := p.followedBySpace("href") || strings.HasPrefix(p.rest(), `"`)
	if link {
		if p.followedBySpace("href") {
			p.take("href")
			p.horizontal()
		}
		if !strings.HasPrefix(p.rest(), `"`) {
			return p.fail(p.pos, "Expected a quoted URL after 'href'.")
		}
		href, err = p.quote()
	} else {
		err = p.callback()
	}
	if err != nil {
		return err
	}
	p.horizontal()
	if strings.HasPrefix(p.rest(), `"`) {
		tooltip, err = p.quote()
		if err != nil {
			return err
		}
		p.horizontal()
	}
	if link && !p.statementEnd() {
		at := p.pos
		target, err = p.readID(false)
		if err != nil {
			return err
		}
		switch target {
		case "_blank", "_self", "_parent", "_top":
		default:
			return p.fail(at, "Expected a link target (_blank, _self, _parent, or _top).")
		}
	}
	for _, id := range ids {
		if n := p.nodeByID[id]; n != nil {
			if link {
				n.Href, n.Style.Target = href, target
			}
			if tooltip != "" {
				n.Style.Tooltip = tooltip
			}
		}
		p.applyClasses(id, []string{"clickable"})
	}
	return nil
}

func (p *parser) callback() error {
	call := p.followedBySpace("call")
	if call {
		p.take("call")
		p.horizontal()
	}
	if _, err := p.readID(false); err != nil {
		return err
	}
	p.horizontal()
	if p.take("(") {
		_, err := p.balancedText(p.pos-1, ")")
		return err
	}
	if call {
		return p.fail(p.pos, "Expected callback arguments in parentheses.")
	}
	return nil
}
