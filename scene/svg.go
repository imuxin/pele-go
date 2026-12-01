package scene

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/token"
)

const defaultOutputLimit = 4_000_000

// ErrOutputLimit is returned when the SVG exceeds its byte budget.
var ErrOutputLimit = errors.New("SVG output limit exceeded")

// SVGOptions controls the document and its presentation. A nonpositive
// OutputLimit uses the default limit of 4,000,000 bytes.
type SVGOptions struct {
	Type, IDPrefix, FontFamily, FontFamilyMono string
	Theme                                      *token.Theme
	Responsive                                 bool
	OutputLimit                                int
	Resources                                  ResourcePolicy
}

// SVG serializes d into an SVG document. On error it returns no partial output.
func SVG(d Drawing, o SVGOptions) (string, error) {
	limit := o.OutputLimit
	if limit <= 0 {
		limit = defaultOutputLimit
	}
	prefix := idPart(o.IDPrefix)
	if prefix == "" {
		prefix = "pele"
	} else if !idStart(prefix) {
		prefix = "pele-" + prefix
	}
	theme := d.ResolveTheme(o.Theme)
	r := svgRenderer{
		svgWriter: svgWriter{limit: limit},
		prefix:    prefix,
		theme:     theme,
		ids:       make(map[string]int),
		paints:    make(map[string]string),
		resources: o.Resources,
	}
	r.document(d, o)
	if r.err != nil {
		return "", r.err
	}
	return r.output.String(), nil
}

type svgRenderer struct {
	svgWriter
	prefix    string
	ids       map[string]int
	theme     *token.Theme
	paints    map[string]string
	resources ResourcePolicy
}

func (r *svgRenderer) document(d Drawing, o SVGOptions) {
	kind := idPart(o.Type)
	if kind == "" {
		kind = "diagram"
	}
	width, height := number(positive(d.Width, 1)), number(positive(d.Height, 1))
	fg := r.paint("fg", "none")
	r.write(`<svg xmlns="http://www.w3.org/2000/svg"`)
	r.attr("class", "pele pele-"+kind)
	r.attr("viewBox", "0 0 "+width+" "+height)
	r.attr("width", width)
	r.attr("height", height)
	r.write(` style="`)
	if o.Responsive {
		r.write("max-width:100%;height:auto;")
	}
	r.write("color:")
	r.escaped(fg, true)
	r.write(";--_fm:var(--pele-font-mono,")
	r.escaped(fontFamily(o.FontFamilyMono, "monospace"), true)
	r.write(");font:16px sans-serif;letter-spacing:normal;word-spacing:normal;text-transform:none;direction:ltr;font-family:var(--pele-font,")
	r.escaped(fontFamily(o.FontFamily, "sans-serif"), true)
	r.write(`)"`)
	r.attr("fill", fg)
	r.attr("role", "graphics-document document")
	r.attr("aria-roledescription", kind)

	var titleID, descID string
	if d.Title != "" && r.err == nil {
		titleID = r.reserveID("title")
		r.attr("aria-labelledby", titleID)
	}
	if d.Description != "" && r.err == nil {
		descID = r.reserveID("desc")
		r.attr("aria-describedby", descID)
	}
	r.write(">")
	if titleID != "" {
		r.accessibleText("title", titleID, d.Title)
	}
	if descID != "" {
		r.accessibleText("desc", descID, d.Description)
	}
	opts := Options{Resources: o.Resources}
	for _, e := range d.Elements {
		if r.err != nil {
			return
		}
		for element := range opts.expandElement(e) {
			if r.err != nil {
				return
			}
			r.element(element)
		}
	}
	r.write("</svg>")
}

func (r *svgRenderer) accessibleText(tag, id, text string) {
	r.write("<" + tag)
	r.attr("id", id)
	r.write(">")
	r.text(text)
	r.write("</" + tag + ">")
}

func (r *svgRenderer) element(e Element) {
	switch e.Kind {
	case "rect", "ellipse", "polyline", "polygon", "text":
	case "path":
		if !hasPathCmds(e.Path) {
			return
		}
	case "image":
		e.Source = r.resources.Image(e.Source)
		if e.Source == "" {
			e.Kind = "rect"
		}
	default:
		return
	}
	linked := r.openAnchor(r.resources.ResolveLink(e.Style))
	r.write("<" + e.Kind)
	switch e.Kind {
	case "rect", "image":
		r.attr("x", number(e.X))
		r.attr("y", number(e.Y))
		r.attr("width", number(max(0, e.W)))
		r.attr("height", number(max(0, e.H)))
		if e.Kind == "image" {
			r.attr("href", e.Source)
			r.attr("preserveAspectRatio", imageAspectRatio(e.ImageFit))
		} else if radius := r.rectRadius(e); radius > 0 {
			r.attr("rx", number(radius))
		}
	case "ellipse":
		r.attr("cx", number(e.X))
		r.attr("cy", number(e.Y))
		r.attr("rx", number(max(0, e.W)))
		r.attr("ry", number(max(0, e.H)))
	case "polyline", "polygon":
		r.points(e.Points)
	case "path":
		r.pathData(e.Path)
	case "text":
		e.X, e.Y, e.Size = coordinate(e.X), coordinate(e.Y), positive(e.Size, defaultFontSize)
		switch e.Anchor {
		case "start", "middle", "end":
		default:
			e.Anchor = "start"
		}
		r.attr("x", number(e.X))
		r.attr("y", number(e.Y))
		r.attr("font-size", number(e.Size))
		r.attr("text-anchor", e.Anchor)
		r.attr("xml:space", "preserve")
	}
	r.elementStyle(e.Kind, e.Style)
	if e.Kind == "text" || e.Style.Tooltip != "" {
		r.write(">")
		if e.Style.Tooltip != "" {
			r.write("<title>")
			r.text(e.Style.Tooltip)
			r.write("</title>")
		}
		if e.Kind == "text" {
			r.label(e)
		}
		r.write("</" + e.Kind + ">")
	} else {
		r.write("/>")
	}
	if linked {
		r.write("</a>")
	}
}

func (r *svgRenderer) openAnchor(style Style) bool {
	note := style.Internal && style.Note != ""
	if style.Href == "" && !note {
		return false
	}
	r.write("<a")
	if style.Href != "" {
		r.attr("href", style.Href)
		switch style.Target {
		case "_blank", "_self", "_parent", "_top":
			r.attr("target", style.Target)
		}
		rel := "noopener"
		if r.resources.LinkRel != nil {
			rel = *r.resources.LinkRel
		}
		if rel != "" {
			r.attr("rel", rel)
		}
	}
	if note {
		r.attr("class", "internal-link")
		r.attr("data-href", style.Note)
	}
	r.write(">")
	return true
}

func imageAspectRatio(fit string) string {
	switch fit {
	case "slice":
		return "xMidYMid slice"
	case "fill":
		return "none"
	default:
		return "xMidYMid meet"
	}
}

func (r *svgRenderer) points(points []Point) {
	r.write(` points="`)
	for i, p := range points {
		if r.err != nil {
			return
		}
		if i > 0 {
			r.write(" ")
		}
		r.pathPoint(p.X, p.Y)
	}
	r.write(`"`)
}

func (r *svgRenderer) rectRadius(e Element) float64 {
	if e.ThemeRadius {
		w, h := max(0, coordinate(e.W)), max(0, coordinate(e.H))
		return min(float64(r.theme.Diagram.Normalized().Radius), w/2, h/2)
	}
	if e.R > 0 && finite(e.R) {
		return e.R
	}
	return 0
}

func hasPathCmds(cmds []PathCmd) bool {
	for _, cmd := range cmds {
		switch cmd.Op {
		case PathMove, PathLine, PathQuad, PathCube:
			return true
		}
	}
	return false
}

func (r *svgRenderer) pathPoint(x, y float64) {
	r.write(number(x))
	r.write(",")
	r.write(number(y))
}

func (r *svgRenderer) pathData(cmds []PathCmd) {
	r.write(` d="`)
	wrote := false
	for _, cmd := range cmds {
		if r.err != nil {
			return
		}
		switch cmd.Op {
		case PathMove:
			if wrote {
				r.write(" ")
			}
			r.write("M ")
			r.pathPoint(cmd.X, cmd.Y)
			wrote = true
		case PathLine:
			if wrote {
				r.write(" ")
			}
			r.write("L ")
			r.pathPoint(cmd.X, cmd.Y)
			wrote = true
		case PathQuad:
			if wrote {
				r.write(" ")
			}
			r.write("Q ")
			r.pathPoint(cmd.X1, cmd.Y1)
			r.write(" ")
			r.pathPoint(cmd.X, cmd.Y)
			wrote = true
		case PathCube:
			if wrote {
				r.write(" ")
			}
			r.write("C ")
			r.pathPoint(cmd.X1, cmd.Y1)
			r.write(" ")
			r.pathPoint(cmd.X2, cmd.Y2)
			r.write(" ")
			r.pathPoint(cmd.X, cmd.Y)
			wrote = true
		case PathClose:
			if wrote {
				r.write(" Z")
			}
		}
	}
	r.write(`"`)
}

func (r *svgRenderer) label(e Element) {
	if r.err != nil {
		return
	}
	if e.Literal {
		r.escaped(e.Text, false)
		return
	}
	line, rest, more := cutLabelLine(e.Text)
	if !more {
		r.text(line)
		return
	}
	x, y := number(e.X), e.Y
	lineHeight := positive(math.Round(e.Size*1.3), e.Size)
	for {
		r.write("<tspan")
		r.attr("x", x)
		r.attr("y", number(y))
		r.write(">")
		if line == "" {
			line = " "
		}
		r.text(line)
		r.write("</tspan>")
		if !more || r.err != nil {
			return
		}
		y += lineHeight
		line, rest, more = cutLabelLine(rest)
	}
}

func (r *svgRenderer) reserveID(raw string) string {
	base := r.prefix + "-" + idPart(raw)
	id := base
	if next, used := r.ids[base]; used {
		for {
			id = base + "-" + strconv.Itoa(next)
			next++
			if _, used := r.ids[id]; !used {
				r.ids[base] = next
				break
			}
		}
	}
	r.ids[id] = 2
	return id
}

func idPart(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '-' || r == '_' || r == '.' || unicode.IsLetter(r) || unicode.IsDigit(r) {
			return r
		}
		return '-'
	}, s)
}

func idStart(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return r == '_' || unicode.IsLetter(r)
}

func coordinate(n float64) float64 {
	if !finite(n) || n == 0 {
		return 0
	}
	return n
}

func number(n float64) string { return strconv.FormatFloat(coordinate(n), 'g', -1, 64) }
