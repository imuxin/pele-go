package flowchart

// canonicalShape resolves the lowercase names and aliases accepted in @{…}.
// Legacy bracket spellings are assigned directly by the vertex parser.
func canonicalShape(name string) string {
	switch name {
	case "rect", "proc", "process", "rectangle":
		return "rect"
	case "rounded", "event", "state":
		return "rounded"
	case "stadium", "terminal", "pill":
		return "stadium"
	case "fr-rect", "subprocess", "subproc", "framed-rectangle", "subroutine":
		return "fr-rect"
	case "cyl", "db", "database", "cylinder":
		return "cyl"
	case "datastore", "data-store":
		return "datastore"
	case "folder", "directory":
		return "folder"
	case "circle", "circ":
		return "circle"
	case "diam", "diamond", "decision", "question", "choice":
		return "diam"
	case "hex", "hexagon", "prepare":
		return "hex"
	case "lean-r", "lean-right", "in-out":
		return "lean-r"
	case "lean-l", "lean-left", "out-in":
		return "lean-l"
	case "trap-b", "priority", "trapezoid-bottom", "trapezoid":
		return "trap-b"
	case "trap-t", "manual", "trapezoid-top", "inv-trapezoid":
		return "trap-t"
	case "dbl-circ", "double-circle", "doublecircle":
		return "dbl-circ"
	case "notch-rect", "card", "notched-rectangle":
		return "notch-rect"
	case "lin-rect", "lined-rectangle", "lined-process", "lin-proc", "shaded-process":
		return "lin-rect"
	case "sm-circ", "start", "small-circle":
		return "sm-circ"
	case "fr-circ", "stop", "framed-circle":
		return "fr-circ"
	case "fork", "join":
		return "fork"
	case "hourglass", "collate":
		return "hourglass"
	case "brace", "comment", "brace-l":
		return "brace"
	case "bolt", "com-link", "lightning-bolt":
		return "bolt"
	case "doc", "document":
		return "doc"
	case "delay", "half-rounded-rectangle":
		return "delay"
	case "h-cyl", "das", "horizontal-cylinder":
		return "h-cyl"
	case "lin-cyl", "disk", "lined-cylinder":
		return "lin-cyl"
	case "curv-trap", "curved-trapezoid", "display":
		return "curv-trap"
	case "div-rect", "div-proc", "divided-rectangle", "divided-process":
		return "div-rect"
	case "tri", "extract", "triangle":
		return "tri"
	case "win-pane", "internal-storage", "window-pane":
		return "win-pane"
	case "f-circ", "junction", "filled-circle":
		return "f-circ"
	case "notch-pent", "loop-limit", "notched-pentagon":
		return "notch-pent"
	case "flip-tri", "manual-file", "flipped-triangle":
		return "flip-tri"
	case "sl-rect", "manual-input", "sloped-rectangle":
		return "sl-rect"
	case "docs", "documents", "st-doc", "stacked-document":
		return "docs"
	case "st-rect", "procs", "processes", "stacked-rectangle":
		return "st-rect"
	case "bow-rect", "stored-data", "bow-tie-rectangle":
		return "bow-rect"
	case "cross-circ", "summary", "crossed-circle":
		return "cross-circ"
	case "tag-doc", "tagged-document":
		return "tag-doc"
	case "tag-rect", "tagged-rectangle", "tag-proc", "tagged-process":
		return "tag-rect"
	case "flag", "paper-tape":
		return "flag"
	case "lin-doc", "lined-document":
		return "lin-doc"
	case "bucket", "console", "browser", "person", "bang", "cloud", "text", "brace-r", "braces", "odd", "note", "composite", "icon", "anchor":
		return name
	default:
		return ""
	}
}

// graphShape gives shared layout an outline and space for each node. Shapes
// with extra geometry replace or decorate that outline when drawing.
func graphShape(shape string) string {
	switch shape {
	case "rounded", "stadium", "fr-rect", "cyl", "lin-cyl", "circle", "ellipse", "odd", "diam", "hex", "lean-r", "lean-l", "trap-b", "trap-t", "dbl-circ", "text", "fork", "note":
		return shape
	case "sm-circ", "f-circ", "anchor":
		return "point"
	case "fr-circ":
		return "final"
	case "cross-circ":
		return "circle"
	case "tri", "flip-tri":
		return "diamond"
	case "tag-rect", "st-rect", "collapsed-group", "composite", "console", "browser":
		return "rounded"
	default:
		return "rect"
	}
}

func shapeHasLabel(shape string) bool {
	switch shape {
	case "sm-circ", "f-circ", "fr-circ", "cross-circ", "fork", "bolt", "hourglass", "anchor":
		return false
	default:
		return true
	}
}
