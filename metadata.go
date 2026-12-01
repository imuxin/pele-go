package pele

import (
	"math"
	"slices"
	"strings"

	"github.com/imuxin/pele-go/scene"
)

// A chart can position its own title. The root supplies one for models that
// only describe the body of the diagram.
func completeTitle(d scene.Drawing, title string, opts scene.Options) scene.Drawing {
	if strings.TrimSpace(title) == "" {
		return d
	}
	if d.Title == "" {
		d.Title = title
	}
	for _, el := range d.Elements {
		if el.Kind == "text" && slices.Contains(strings.Fields(el.Style.Class), "pele-title") {
			return d
		}
	}

	size, pad := opts.FontSize, opts.Padding
	if size <= 0 || math.IsNaN(size) || math.IsInf(size, 0) {
		size = 16
	}
	if pad <= 0 || math.IsNaN(pad) || math.IsInf(pad, 0) {
		pad = 8
	}
	lines := strings.Split(title, "\n")
	top := math.Ceil(2*pad + 1.5*size*float64(len(lines)))
	width := max(d.Width, math.Ceil(opts.Measure(title)+2*pad))
	x := (width - d.Width) / 2
	elements := d.Elements
	d.Width, d.Height = width, d.Height+top
	d.Elements = make([]scene.Element, 0, len(elements)+len(lines))
	for i, line := range lines {
		if line != "" {
			d.Label(width/2, pad+size*(1.1+1.5*float64(i)), line, size, "middle", scene.Style{Fill: "fg", Class: "pele-title"})
		}
	}
	for _, el := range elements {
		el.X, el.Y = el.X+x, el.Y+top
		el.Points = slices.Clone(el.Points)
		for i := range el.Points {
			el.Points[i].X += x
			el.Points[i].Y += top
		}
		d.Elements = append(d.Elements, el)
	}
	return d
}
