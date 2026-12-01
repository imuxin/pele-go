package agentflow

import (
	"fmt"
	"strings"
)

func shapeAlias(shape string) string {
	switch shape {
	case "task":
		return "roundedRect"
	case "tool":
		return "subroutine"
	case "input":
		return "lean-right"
	case "decision":
		return "diamond"
	case "refdoc":
		return "lin-doc"
	case "action":
		return "hexagon"
	case "round":
		return "rect"
	default:
		return shape
	}
}

// Agentflow distinguishes names the upstream shape registry knows from names
// its renderer supports. The former can still produce a plain task.
var knownShapes = strings.Fields(`
	rect proc process rectangle rounded event stadium terminal pill
	fr-rect subprocess subproc framed-rectangle subroutine cyl db database cylinder
	datastore data-store folder directory bucket console browser person circle circ bang cloud
	diam diamond question hex hexagon prepare lean-r lean-right in-out lean-l lean-left out-in
	trap-b priority trapezoid-bottom trapezoid trap-t manual trapezoid-top inv-trapezoid
	dbl-circ double-circle doublecircle text notch-rect card notched-rectangle
	lin-rect lined-rectangle lined-process lin-proc shaded-process
	sm-circ start small-circle fr-circ stop framed-circle fork join hourglass collate
	brace comment brace-l brace-r braces bolt com-link lightning-bolt doc document
	delay half-rounded-rectangle h-cyl das horizontal-cylinder lin-cyl disk lined-cylinder
	curv-trap curved-trapezoid display div-rect div-proc divided-rectangle divided-process
	tri extract triangle win-pane internal-storage window-pane f-circ junction filled-circle
	notch-pent loop-limit notched-pentagon flip-tri manual-file flipped-triangle
	sl-rect manual-input sloped-rectangle docs documents st-doc stacked-document
	st-rect procs processes stacked-rectangle bow-rect stored-data bow-tie-rectangle
	cross-circ summary crossed-circle tag-doc tagged-document tag-rect tagged-rectangle
	tag-proc tagged-process flag paper-tape odd lin-doc lined-document
	state choice note composite icon anchor constructor
`)

func validShape(raw, resolved string) bool {
	if raw != resolved {
		return true
	}
	for _, name := range knownShapes {
		if name == raw {
			return true
		}
	}
	return false
}

func (v *vertex) kind() string {
	if v.connector {
		return "connector"
	}
	switch shapeAlias(v.shape) {
	case "subroutine", "subprocess", "subproc", "framed-rectangle":
		return "tool"
	case "hexagon", "hex":
		return "action"
	case "lean-right", "lean_right":
		return "input"
	case "lin-doc", "lined-document":
		return "refdoc"
	case "diamond":
		return "decision"
	default:
		return "task"
	}
}

func (m *model) drawableShape(v *vertex) string {
	shape := shapeAlias(v.shape)
	switch shape {
	case "", "square", "rect":
		return "roundedRect"
	case "roundedRect", "subroutine", "subprocess", "subproc", "framed-rectangle", "lean-right", "diamond", "lin-doc", "lined-document", "hexagon", "hex":
		return shape
	case "doc", "stadium", "terminal", "circle", "trapezoid", "inv_trapezoid", "inv-trapezoid", "doublecircle", "double-circle", "typeDeclaration", "procs", "lean_left", "lean-left", "in-out", "cylinder", "ellipse", "odd", "tag-rect", "tagged-rectangle", "delay", "half-rounded-rectangle", "lin-rect", "lined-rectangle", "win-pane", "window-pane", "curv-trap", "curved-trapezoid":
		m.report("SHAPE_REMOVED", "error", fmt.Sprintf("shape %q was removed in v0.8.1, using %q", shape, "roundedRect"), v.id)
	default:
		m.report("SHAPE_UNSUPPORTED", "warning", fmt.Sprintf("shape %q is not supported, using %q", shape, "roundedRect"), v.id)
	}
	return "roundedRect"
}

func kindColor(kind string) string {
	switch kind {
	case "tool":
		return "series-1"
	case "decision":
		return "series-3"
	case "input":
		return "series-4"
	case "refdoc":
		return "series-5"
	case "connector":
		return "series-6"
	case "action":
		return "series-7"
	default:
		return "series-2"
	}
}

func shapeClass(shape string) string {
	switch shape {
	case "subroutine", "subprocess", "subproc", "framed-rectangle":
		return "fr-rect"
	case "diamond":
		return "diam"
	case "lean-right":
		return "lean-r"
	case "lin-doc", "lined-document":
		return "lin-doc"
	case "hex", "hexagon":
		return "hex"
	default:
		return "rounded"
	}
}
