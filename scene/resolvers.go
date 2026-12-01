package scene

import (
	"iter"
	"slices"
	"strings"
	"sync"
)

// IconResolver supplies a drawing in a local coordinate system for an icon name.
type IconResolver func(name string) (Drawing, bool)

// MathResolver supplies a drawing whose dimensions are in scene units for TeX.
type MathResolver func(tex string, size float64) (Drawing, bool)

type resolverKey struct {
	text string
	size float64 // Zero identifies an icon; a formula always has a font size.
}

type labelResolvers struct {
	icons IconResolver
	math  MathResolver
	mu    sync.Mutex
	found map[resolverKey]*Drawing
}

// WithResolvers returns options with a new cache for one layout. Copies of
// those options within the layout share the cache, including unsuccessful lookups.
func (o Options) WithResolvers(icons IconResolver, math MathResolver) Options {
	o.resolvers = nil
	if icons != nil || math != nil {
		o.resolvers = &labelResolvers{icons: icons, math: math, found: make(map[resolverKey]*Drawing)}
	}
	return o
}

func (o Options) icon(name string) *Drawing {
	if name == "" || o.resolvers == nil || o.resolvers.icons == nil {
		return nil
	}
	return o.resolvers.resolve(resolverKey{text: decodeEntities(name)})
}

func (o Options) formula(tex string, size float64) *Drawing {
	if o.resolvers == nil || o.resolvers.math == nil {
		return nil
	}
	return o.resolvers.resolve(resolverKey{text: decodeEntities(tex), size: size})
}

func (r *labelResolvers) resolve(key resolverKey) *Drawing {
	r.mu.Lock()
	found, known := r.found[key]
	r.mu.Unlock()
	if known {
		return found
	}
	// A host callback can render another diagram synchronously.
	var d Drawing
	var ok bool
	if key.size == 0 {
		d, ok = r.icons(key.text)
	} else {
		d, ok = r.math(key.text, key.size)
	}
	if ok && positive(d.Width, 0) != 0 && positive(d.Height, 0) != 0 {
		d.Elements = slices.Clone(d.Elements)
		for i := range d.Elements {
			e := &d.Elements[i]
			e.Points, e.Path, e.Style.Dash = slices.Clone(e.Points), slices.Clone(e.Path), slices.Clone(e.Style.Dash)
		}
		found = &d
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if existing, ok := r.found[key]; ok {
		return existing
	}
	r.found[key] = found
	return found
}

// HasIcon reports whether the resolver supplied a usable drawing for name.
func (o Options) HasIcon(name string) bool { return o.icon(name) != nil }

// DrawIcon appends the resolved icon centered within its slot, preserving its
// aspect ratio. It reports whether the resolver supplied the icon.
func (o Options) DrawIcon(d *Drawing, name string, x, y, w, h float64, s Style) bool {
	glyph := o.icon(name)
	if glyph == nil {
		return false
	}
	s.Icon = decodeEntities(name)
	for element := range o.placeGlyph(glyph, x, y, w, h, "pele-icon", s) {
		d.Elements = append(d.Elements, element)
	}
	return true
}

// ExpandLabels replaces measured inline labels with ordinary scene primitives.
// It leaves the input drawing intact and can be called again on the result.
func (o Options) ExpandLabels(d Drawing) Drawing {
	for i, e := range d.Elements {
		if e.label == nil {
			continue
		}
		elements := d.Elements
		d.Elements = make([]Element, i, len(elements))
		copy(d.Elements, elements[:i])
		for _, raw := range elements[i:] {
			for out := range o.expandElement(raw) {
				d.Elements = append(d.Elements, out)
			}
		}
		return d
	}
	return d
}

func (o Options) expandElement(e Element) iter.Seq[Element] {
	return func(yield func(Element) bool) {
		if e.label == nil {
			yield(e)
			return
		}
		line := e.label
		x := labelLeft(e.X, line.width, e.Anchor)
		for _, span := range line.spans {
			if span.glyph != nil {
				style, class := e.Style, "pele-math"
				if span.icon != "" {
					style.Icon, class = span.icon, "pele-icon"
				}
				y := e.Y - e.Size*.35 - span.height/2
				for placed := range o.placeGlyph(span.glyph, x+(span.width-span.glyphWidth)/2, y, span.glyphWidth, span.height, class, style) {
					if !yield(placed) {
						return
					}
				}
			} else if span.text != "" {
				part := e
				part.label, part.Literal = nil, true
				part.X, part.Y, part.Size, part.Anchor, part.Text = x, e.Y+span.shift, span.size, "start", span.text
				span.format.apply(&part.Style)
				if !yield(part) {
					return
				}
			}
			x += span.width
		}
	}
}

func (o Options) placeGlyph(glyph *Drawing, x, y, w, h float64, class string, s Style) iter.Seq[Element] {
	return func(yield func(Element) bool) {
		if positive(w, 0) == 0 || positive(h, 0) == 0 {
			return
		}
		scale := min(w/glyph.Width, h/glyph.Height)
		if positive(scale, 0) == 0 {
			return
		}
		left := x + (w-glyph.Width*scale)/2
		top := y + (h-glyph.Height*scale)/2
		ink := s.Fill
		if ink == "" {
			ink = "fg"
		}
		for _, raw := range glyph.Elements {
			for e := range o.expandElement(raw) {
				switch e.Kind {
				case "text":
					e.Size = scale * positive(e.Size, defaultFontSize)
				case "rect", "ellipse", "polyline", "polygon", "path", "image":
				default:
					continue
				}
				e.X, e.Y = left+scale*e.X, top+scale*e.Y
				e.W, e.H, e.R = scale*e.W, scale*e.H, scale*e.R
				e.Points = slices.Clone(e.Points)
				for i, p := range e.Points {
					e.Points[i] = Point{X: left + scale*p.X, Y: top + scale*p.Y}
				}
				e.Path = slices.Clone(e.Path)
				for i, cmd := range e.Path {
					e.Path[i] = transformPathCmd(cmd, left, top, scale)
				}
				e.Style.Width *= scale
				e.Style.Dash = slices.Clone(e.Style.Dash)
				for i := range e.Style.Dash {
					e.Style.Dash[i] *= scale
				}
				e.Style.Class = strings.TrimSpace(class + " " + e.Style.Class + " " + s.Class)
				if s.Icon != "" {
					e.Style.Icon = s.Icon
				}
				if e.Style.Fill == "" || strings.EqualFold(e.Style.Fill, "currentColor") {
					e.Style.Fill = ink
					if e.Kind == "polyline" || e.Kind == "path" {
						e.Style.Fill = "none"
					}
				}
				if strings.EqualFold(e.Style.Stroke, "currentColor") || (e.Kind == "polyline" || e.Kind == "path") && e.Style.Stroke == "" {
					e.Style.Stroke = ink
				}
				if s.ID != "" && (s.Href != "" || s.Note != "") {
					e.Style.ID, e.Style.Href, e.Style.Note = s.ID, s.Href, s.Note
					e.Style.Internal, e.Style.Target, e.Style.Tooltip = s.Internal, s.Target, s.Tooltip
				}
				e.Style = o.Resources.ResolveLink(e.Style)
				if e.Kind == "image" {
					e.Source = o.Resources.Image(e.Source)
					if e.Source == "" {
						e.Kind = "rect"
					}
				}
				if !yield(e) {
					return
				}
			}
		}
	}
}

func transformPathCmd(cmd PathCmd, left, top, scale float64) PathCmd {
	switch cmd.Op {
	case PathMove, PathLine:
		cmd.X, cmd.Y = left+scale*cmd.X, top+scale*cmd.Y
	case PathQuad:
		cmd.X1, cmd.Y1 = left+scale*cmd.X1, top+scale*cmd.Y1
		cmd.X, cmd.Y = left+scale*cmd.X, top+scale*cmd.Y
	case PathCube:
		cmd.X1, cmd.Y1 = left+scale*cmd.X1, top+scale*cmd.Y1
		cmd.X2, cmd.Y2 = left+scale*cmd.X2, top+scale*cmd.Y2
		cmd.X, cmd.Y = left+scale*cmd.X, top+scale*cmd.Y
	}
	return cmd
}
