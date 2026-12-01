package flowchart

import (
	"math"
	"slices"
	"strings"

	"github.com/imuxin/pele-go/internal/graph"
	"github.com/imuxin/pele-go/scene"
)

type assetSpace struct {
	spacer, source string
	hasLabel       bool
}

func (a asset) size() (float64, float64) {
	w, h := a.width, a.height
	if a.image != "" {
		return positiveOr(w, 80), positiveOr(h, 80)
	}
	h = positiveOr(h, 48)
	return positiveOr(w, h), h
}

// Reserve the asset's space through the shared text measurement interface.
// A private spacer is measured once as a single glyph and removed before paint.
func (m model) reserveAssets(g graph.Graph, opts scene.Options) (graph.Graph, scene.Options, map[string]assetSpace) {
	var assets map[string]assetSpace
	var widths map[string]float64
	var used map[rune]bool
	size := positiveOr(opts.FontSize, 16)
	next := rune(0xf0000)
	for i, node := range g.Nodes {
		a := m.vertices[node.Style.Class].asset
		if !a.present() {
			continue
		}
		if assets == nil {
			g.Nodes = slices.Clone(g.Nodes)
			assets = make(map[string]assetSpace)
			widths = make(map[string]float64)
			used = make(map[rune]bool)
			for _, node := range g.Nodes {
				for _, r := range node.Label {
					if r >= next {
						used[r] = true
					}
				}
			}
		}
		for used[next] || next == 0xffffe || next == 0xfffff {
			next++
		}
		spacer := string(next)
		next++
		w, h := a.size()
		widths[spacer] = w
		hasLabel := strings.TrimSpace(node.Label) != ""
		assets[node.Style.Class] = assetSpace{spacer: spacer, source: opts.Resources.Image(a.image), hasLabel: hasLabel}
		lines := int(min(256, math.Ceil((h+6)/(size*1.25))))
		empty := strings.Repeat("\n", max(0, lines-1))
		label := node.Label
		markdown := len(label) >= 2 && label[0] == '`' && label[len(label)-1] == '`'
		if markdown {
			label = label[1 : len(label)-1]
		}
		switch {
		case !hasLabel:
			g.Nodes[i].Label = spacer + empty
		case a.labelTop:
			g.Nodes[i].Label = label + "\n" + empty + spacer
		default:
			g.Nodes[i].Label = spacer + empty + "\n" + label
		}
		if markdown {
			g.Nodes[i].Label = "`" + g.Nodes[i].Label + "`"
		}
	}
	if assets != nil {
		base := opts
		opts.Measurer = func(text string, size float64) float64 {
			if width := widths[text]; width != 0 {
				return width
			}
			baseAtSize := base
			baseAtSize.FontSize = size
			// The wrapper receives text that scene already decoded. Escape
			// entity introducers before measuring it through the same default.
			return baseAtSize.Measure(literalEntities.Replace(text))
		}
	}
	return g, opts, assets
}

var literalEntities = strings.NewReplacer("&", "&amp;", "#", "#35;", "<", "&lt;", `\`, "#92;", "\n", "#10;", "\r", "#13;")

func (a asset) draw(d *scene.Drawing, b box, style scene.Style, space assetSpace, opts scene.Options) {
	w, h := a.size()
	w, h = min(w, b.w), min(h, b.h)
	y := b.y + (b.h-h)/2
	if space.hasLabel {
		gap := min(8, max(0, b.h-h)/2)
		y = b.y + gap
		if a.labelTop {
			y = b.y + b.h - h - gap
		}
	}
	frame := box{b.x + (b.w-w)/2, y, w, h}
	if a.image == "" {
		a.drawIcon(d, frame, style, opts)
		return
	}
	if space.source == "" {
		drawImagePlaceholder(d, frame, style)
		return
	}
	fit := "fill"
	if a.fit {
		fit = "meet"
	}
	d.Image(frame.x, frame.y, frame.w, frame.h, space.source, fit, style)
}

func drawImagePlaceholder(d *scene.Drawing, b box, style scene.Style) {
	b.rect(d, 0, style)
	line := decoration(style)
	d.Polyline(b.points(.1, .8, .36, .5, .56, .7, .73, .57, .9, .8), line)
	sun := b.point(.7, .3)
	r := min(b.w, b.h) * .09
	d.Ellipse(sun.X, sun.Y, r, r, line)
}

func (a asset) drawIcon(d *scene.Drawing, b box, style scene.Style, opts scene.Options) {
	ink := style.Stroke
	switch a.form {
	case "circle":
		center := b.point(.5, .5)
		d.Ellipse(center.X, center.Y, b.w/2, b.h/2, style)
	case "square":
		b.rect(d, 0, style)
	case "rounded":
		b.rect(d, min(8, min(b.w, b.h)/2), style)
	default:
		style.Fill, style.Stroke = "none", "none"
		b.rect(d, 0, style)
	}
	center := b.point(.5, .5)
	w, h := .6*b.w, .6*b.h
	opts.DrawIcon(d, a.icon, center.X-w/2, center.Y-h/2, w, h, scene.Style{Fill: ink})
}

func positiveOr(value, fallback float64) float64 {
	if value > 0 && !math.IsInf(value, 0) {
		return value
	}
	return fallback
}
