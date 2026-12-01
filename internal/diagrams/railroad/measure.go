package railroad

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/internal/syntax"
)

// A box has left and right ports on the same baseline. Up and down include
// everything its children and routes draw on either side of that baseline.
type box struct {
	kind                   nodeKind
	label, id              string
	width, up, down, reach float64
	children               []box
	folded                 bool
}

func (m *metrics) measureExpression(e *expression, room float64) box {
	switch e.kind {
	case terminal:
		label := literalText(e.text)
		if strings.Trim(label, " ") == "" {
			label = strings.Repeat("␣", len(label))
		}
		return m.leaf(terminal, label, "")
	case reference:
		return m.leaf(reference, literalText(e.text), e.text)
	case special, predicate:
		return m.leaf(special, literalText("? "+specialText(e)+" ?"), "")
	case sequence, choice:
		margin := 4 * m.turn
		if e.kind == sequence {
			margin = 6 * m.turn // Leave room for a row's return rails if the sequence folds.
		}
		children := make([]box, len(e.children))
		for i, child := range e.children {
			children[i] = m.measureExpression(child, max(0, room-margin))
		}
		if e.kind == sequence {
			return m.measureSequence(children, room)
		}
		return m.measureChoice(children)
	case optional:
		return m.bypass(m.measureExpression(e.children[0], max(0, room-4*m.turn)))
	case repetition:
		return m.measureRepeat(e, room)
	default:
		panic("unknown railroad expression")
	}
}

func (m *metrics) leaf(kind nodeKind, label, id string) box {
	half := m.nodeHeight / 2
	width := max(m.nodeHeight, even(m.textWidth(label, m.size)+2*m.nodePadding))
	return box{kind: kind, label: label, id: id, width: width, up: half, down: half}
}

func (m *metrics) measureSequence(children []box, room float64) box {
	whole := m.row(children)
	if whole.width <= room {
		return whole
	}
	rowRoom := max(0, room-6*m.turn)
	var rows []box
	start, width := 0, children[0].width
	for i := 1; i < len(children); i++ {
		child := children[i]
		if width+m.gap+child.width > rowRoom {
			rows = append(rows, m.row(children[start:i]))
			start, width = i, child.width
		} else {
			width += m.gap + child.width
		}
	}
	if len(rows) == 0 {
		return whole
	}
	rows = append(rows, m.row(children[start:]))
	folded := box{kind: sequence, folded: true, children: rows, up: rows[0].up, down: rows[len(rows)-1].down}
	for i, row := range rows {
		folded.width = max(folded.width, row.width)
		if i > 0 {
			folded.down += rows[i-1].down + m.rowGap() + row.up
		}
	}
	folded.width += 6 * m.turn
	if folded.width >= whole.width {
		return whole
	}
	return folded
}

func (m *metrics) row(children []box) box {
	row := box{kind: sequence, width: float64(len(children)-1) * m.gap, children: children}
	for _, child := range children {
		row.width += child.width
		row.up = max(row.up, child.up)
		row.down = max(row.down, child.down)
	}
	return row
}

func (m *metrics) measureChoice(children []box) box {
	b := box{kind: choice, up: children[0].up, down: children[len(children)-1].down, children: children}
	for i, child := range children {
		b.width = max(b.width, child.width)
		if i > 0 {
			b.down += m.branchGap(children[i-1], child)
		}
	}
	b.width += 4 * m.turn
	return b
}

func (m *metrics) branchGap(above, below box) float64 {
	return max(above.down+m.separation+below.up, 2*m.turn)
}

func (m *metrics) rowGap() float64 { return max(m.separation, 2*m.turn) }

func (m *metrics) bypass(child box) box {
	clearance := max(m.separation, m.stroke, 1)
	reach := max(child.up+clearance, 2*m.turn)
	return box{kind: optional, width: child.width + 4*m.turn, up: reach, down: child.down, reach: reach, children: []box{child}}
}

func (m *metrics) measureRepeat(e *expression, room float64) box {
	if e.min == 1 && e.max == 1 {
		return m.measureExpression(e.children[0], room)
	}
	inner := room - 2*m.turn
	if e.min == 0 {
		inner -= 4 * m.turn
	}
	child := m.measureExpression(e.children[0], max(0, inner))
	label := repeatLabel(e.min, e.max)
	// The loop arrow must clear the child's border even at zero separation.
	clearance := max(m.separation, m.stroke, arrowSize/2+m.stroke/2+1)
	reach := max(child.down+clearance, 2*m.turn)
	down := reach + arrowSize/2 + 1
	if label != "" {
		down = reach + countSize + 6
	}
	loop := box{
		kind: repetition, width: max(child.width, even(m.textWidth(label, countSize))) + 2*m.turn,
		up: child.up, down: down, reach: reach, label: label, children: []box{child},
	}
	if e.min == 0 {
		return m.bypass(loop)
	}
	return loop
}

func repeatLabel(minimum, maximum float64) string {
	switch {
	case math.IsInf(maximum, 1) && minimum <= 1:
		return ""
	case minimum == maximum:
		return repeatNumber(minimum) + "×"
	case math.IsInf(maximum, 1):
		return "≥" + repeatNumber(minimum) + "×"
	case minimum == 0:
		return "≤" + repeatNumber(maximum) + "×"
	default:
		return repeatNumber(minimum) + "–" + repeatNumber(maximum) + "×"
	}
}

func repeatNumber(n float64) string {
	switch {
	case math.IsInf(n, 1):
		return "∞"
	case n >= 1e21:
		return strconv.FormatFloat(n, 'e', -1, 64)
	default:
		return strconv.FormatFloat(n, 'f', -1, 64)
	}
}

func specialText(e *expression) string {
	if e.kind != predicate {
		return e.text
	}
	var text strings.Builder
	for e.kind == predicate {
		text.WriteString(e.text)
		e = e.children[0]
	}
	switch e.kind {
	case terminal:
		text.WriteByte('"')
		text.WriteString(e.text)
		text.WriteByte('"')
	case reference, special:
		text.WriteString(e.text)
	default:
		text.WriteString("(...)")
	}
	return text.String()
}

var (
	visibleControls = strings.NewReplacer("\n", `\n`, "\r", `\r`, "\t", `\t`)
	literalMarkup   = regexp.MustCompile(`(?i:<br[\s\p{Zs}]*/?>)|\\n|&(?:#[xX][a-fA-F0-9]+|#[0-9]+|[A-Za-z][A-Za-z0-9]*);|#[A-Za-z0-9_]+;`)
)

// Scene decodes entities after splitting label lines. Protect the spellings
// that terminals and references display literally while keeping Mermaid codes.
func literalText(text string) string {
	return literalMarkup.ReplaceAllStringFunc(visibleControls.Replace(text), func(mark string) string {
		switch mark[0] {
		case '<':
			return "&lt;" + mark[1:]
		case '\\':
			return "&#92;n"
		case '&':
			if mark[1] == '#' {
				return "&amp;&#35;" + mark[2:]
			}
			return "&amp;" + mark[1:]
		case '#':
			switch syntax.DecodeEntities(mark) {
			case "\n":
				return "&#92;n"
			case "\r":
				return `\r`
			case "\t":
				return `\t`
			}
		}
		return mark
	})
}
