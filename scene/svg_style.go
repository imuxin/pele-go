package scene

import (
	"math"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/imuxin/pele-go/token"
)

func (r *svgRenderer) elementStyle(kind string, s Style) {
	if r.err != nil {
		return
	}
	if s.ID != "" {
		r.attr("id", r.reserveID(s.ID))
		r.attr("data-id", s.ID)
	}
	r.classList(s.Class)
	if s.Icon != "" {
		r.attr("data-icon", s.Icon)
	}
	if kind == "text" {
		r.fontStyle(s)
	}
	fill, stroke := "surface", "border"
	switch kind {
	case "text":
		fill, stroke = "fg", "none"
	case "polyline", "path":
		fill, stroke = "none", "line"
	}
	if r.err != nil {
		return
	}
	fillPaint := r.fillPaint(kind, s, fill)
	r.attr("fill", fillPaint)
	if !strings.EqualFold(fillPaint, "none") {
		if opacity := math.Round(s.FillOpacity()*1e4) / 1e4; opacity < 1 {
			r.attr("fill-opacity", number(opacity))
		}
	}
	r.attr("stroke", r.paint(s.Stroke, stroke))
	if s.Width > 0 && finite(s.Width) {
		r.attr("stroke-width", number(s.Width))
	}
	if s.RoundCap && (kind == "path" || kind == "polyline" || kind == "polygon") {
		r.attr("stroke-linecap", "round")
		r.attr("stroke-linejoin", "round")
	}
	r.strokeDash(s.Dash)
}

func (r *svgRenderer) fillPaint(kind string, s Style, fallback string) string {
	if kind == "text" && strings.TrimSpace(s.Fill) == "" {
		if against := strings.TrimSpace(s.InkAgainst); against != "" {
			resolved := against
			if strings.EqualFold(against, "currentcolor") {
				resolved = r.theme.CSS("fg")
			} else if css := r.theme.CSS(against); css != "" {
				resolved = css
			}
			return r.paint(InkOn(resolved, fallback), fallback)
		}
	}
	return r.paint(s.Fill, fallback)
}

func (r *svgRenderer) fontStyle(s Style) {
	if s.Bold {
		r.attr("font-weight", "var(--pele-bold-weight,bold)")
	}
	if s.Italic {
		r.attr("font-style", "italic")
	}
	if s.Mono {
		r.attr("font-family", "var(--_fm)")
	}
	switch {
	case s.Underline && s.Strike:
		r.attr("text-decoration", "underline line-through")
	case s.Underline:
		r.attr("text-decoration", "underline")
	case s.Strike:
		r.attr("text-decoration", "line-through")
	}
}

func (r *svgRenderer) classList(raw string) {
	if r.err != nil {
		return
	}
	prefix := ` class="`
	for class := range strings.FieldsFuncSeq(raw, classBoundary) {
		r.write(prefix)
		r.write(class)
		if r.err != nil {
			return
		}
		prefix = " "
	}
	if prefix == " " {
		r.write(`"`)
	}
}

func classBoundary(c rune) bool {
	return !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_')
}

func (r *svgRenderer) strokeDash(dash []float64) {
	if r.err != nil || len(dash) == 0 {
		return
	}
	var hasLength bool
	for _, segment := range dash {
		if segment < 0 || !finite(segment) {
			return
		}
		hasLength = hasLength || segment > 0
	}
	if !hasLength {
		return
	}
	r.write(" stroke-dasharray=\"")
	for i, segment := range dash {
		if r.err != nil {
			return
		}
		if i > 0 {
			r.write(" ")
		}
		r.write(number(segment))
	}
	r.write("\"")
}

func (r *svgRenderer) paint(raw, fallback string) string {
	value := strings.TrimSpace(raw)
	if value != "" {
		if css := r.rolePaint(value); css != "" {
			return css
		}
		if safeColor(value) {
			return value
		}
	}
	return r.rolePaint(fallback)
}

func (r *svgRenderer) rolePaint(role string) string {
	if role == "none" {
		return role
	}
	if value, ok := r.paints[role]; ok {
		return value
	}
	css := r.theme.CSS(role)
	if css == "" {
		return ""
	}
	if !safeColor(css) {
		css = token.Default().CSS(role)
	}
	value := "var(--pele-" + role + "," + css + ")"
	r.paints[role] = value
	return value
}

func safeColor(value string) bool {
	if strings.EqualFold(value, "none") || strings.EqualFold(value, "currentcolor") {
		return true
	}
	if strings.ContainsFunc(value, func(r rune) bool { return r < ' ' || r > '~' }) {
		return false
	}
	return ValidColor(value)
}

// A font list may contain Unicode names and CSS quotes. Keep the CSS
// declaration delimiters outside the value under the renderer's control.
const fontName = `(?:"[^"'\\<>{}();:@]*"|'[^"'\\<>{}();:@]*'|[\p{L}\p{N}_-][\p{L}\p{N}_ .-]*)`

var fontList = regexp.MustCompile(`^` + fontName + `(?:\s*,\s*` + fontName + `)*$`)

func fontFamily(raw, fallback string) string {
	family := strings.TrimSpace(raw)
	if utf8.ValidString(family) && fontList.MatchString(family) && !strings.ContainsFunc(family, func(r rune) bool {
		return !xmlChar(r) || unicode.IsControl(r)
	}) {
		return family
	}
	return fallback
}
