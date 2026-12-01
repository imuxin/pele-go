package token

import (
	"encoding/json"
	"fmt"
	"iter"
)

// ThemeToDocument turns t into one named base set and one binding. Native
// colors use DTCG color objects. Zero colors use the CSS keyword transparent
// so the set can override a base color and round-trip the exact Go value.
// Nil returns an empty document.
func ThemeToDocument(t *Theme) Document {
	if t == nil {
		return Document{}
	}
	entries := make(TokenSet)
	for path, field := range t.fields() {
		switch v := field.(type) {
		case *Color:
			if *v == (Color{}) {
				entries[path] = TokenEntry{Type: "color", Value: v.CSSString()}
				continue
			}
			entries[path] = TokenEntry{Type: "color", Value: map[string]any{
				"colorSpace": v.Space, "components": [3]float32{v.C1, v.C2, v.C3}, "alpha": v.A,
			}}
		case *float32:
			entries[path] = TokenEntry{Type: "dimension", Value: map[string]any{"value": *v, "unit": "px"}}
		case radiusField:
			entries[path] = TokenEntry{Type: "dimension", Value: map[string]any{"value": *v.dst, "unit": "px"}}
		case *string:
			if *v != "" {
				entries[path] = TokenEntry{Type: "fontFamily", Value: *v}
			}
		case *EdgeStyle:
			if *v != "" {
				entries[path] = TokenEntry{Type: "string", Value: string(*v)}
			}
		case *ClusterStyle:
			if *v != "" {
				entries[path] = TokenEntry{Type: "string", Value: string(*v)}
			}
		}
	}
	return Document{
		Sets:   []Set{{Name: "base", Tokens: entries}},
		Themes: []ThemeBinding{{ID: t.ID, Name: t.Name, Group: t.Group, Mode: t.Mode, Sets: []string{"base"}}},
	}
}

// DocumentToTheme resolves a binding into a fresh theme. Unspecified color,
// focus-ring and metric fields retain their zero values; omitted diagram tokens
// fall back to Pele defaults (EdgeSmooth, ClusterTinted, and metrics.radius or
// the default diagram radius). Other tokens remain available as alias targets.
func DocumentToTheme(d Document, id string) (*Theme, error) {
	binding, entries, err := d.selectTheme(id)
	if err != nil {
		return nil, err
	}
	return themeFromEntries(binding, entries)
}

func themeFromEntries(b ThemeBinding, entries TokenSet) (*Theme, error) {
	t := &Theme{ID: b.ID, Name: b.Name, Group: b.Group, Mode: b.Mode}
	for path, field := range t.fields() {
		entry, ok := entries[path]
		if !ok {
			continue
		}
		if err := assignField(field, entry); err != nil {
			return nil, fmt.Errorf("theme %q token %q: %w", b.ID, path, err)
		}
	}
	if _, hasDiagramRadius := entries["diagram.radius"]; !hasDiagramRadius {
		if _, hasMetricsRadius := entries["metrics.radius"]; hasMetricsRadius {
			t.Diagram.Radius = t.Metrics.Radius
		} else {
			t.Diagram.Radius = defaultLight.Diagram.Radius
		}
	}
	t.Diagram = t.Diagram.Normalized()
	return t, nil
}

type radiusField struct{ dst *float32 }

func assignField(field any, entry TokenEntry) error {
	switch dest := field.(type) {
	case *Color:
		if entry.Type != "color" {
			return fmt.Errorf("expected color, got %q", entry.Type)
		}
		c, err := readColor(entry.Value)
		*dest = c
		return err
	case *float32:
		if entry.Type != "dimension" {
			return fmt.Errorf("expected dimension, got %q", entry.Type)
		}
		n, _, err := readQuantity(entry.Value, "px")
		if err != nil {
			return err
		}
		*dest, err = readNumber(n)
		return err
	case radiusField:
		r, err := readDiagramRadius(entry)
		if err != nil {
			return err
		}
		*dest.dst = r
		return nil
	case *string:
		if entry.Type != "fontFamily" {
			return fmt.Errorf("expected fontFamily, got %q", entry.Type)
		}
		fonts, err := readFontFamilies(entry.Value)
		if err == nil {
			// MyGo uses one family. The document retains a CSS fallback stack.
			*dest = fonts[0]
		}
		return err
	case *EdgeStyle:
		s, err := readStringToken(entry)
		if err != nil {
			return err
		}
		style, ok := ParseEdgeStyle(s)
		if !ok {
			return fmt.Errorf("invalid edge style %q", s)
		}
		*dest = style
		return nil
	case *ClusterStyle:
		s, err := readStringToken(entry)
		if err != nil {
			return err
		}
		style, ok := ParseClusterStyle(s)
		if !ok {
			return fmt.Errorf("invalid cluster style %q", s)
		}
		*dest = style
		return nil
	default:
		panic(fmt.Sprintf("unsupported theme field %T", dest))
	}
}

// Both directions use the role paths and the same addresses for native fields.
func (t *Theme) fields() iter.Seq2[string, any] {
	return func(yield func(string, any) bool) {
		for _, slot := range t.Colors.slots() {
			if !yield(slot.path, slot.color) {
				return
			}
		}
		for _, slot := range [...]struct {
			path  string
			field any
		}{
			{"controls.surface-hover", &t.Controls.SurfaceHover},
			{"controls.surface-pressed", &t.Controls.SurfacePressed},
			{"controls.accent-hover", &t.Controls.AccentHover},
			{"controls.accent-pressed", &t.Controls.AccentPressed},
			{"controls.accent-text", &t.Controls.AccentText},
			{"controls.selection", &t.Controls.Selection},
			{"controls.warning", &t.Controls.Warning},
			{"controls.success", &t.Controls.Success},
			{"focus-ring.color", &t.FocusRing.Color},
			{"focus-ring.invalid-color", &t.FocusRing.InvalidColor},
			{"focus-ring.width", &t.FocusRing.Width},
			{"focus-ring.offset", &t.FocusRing.Offset},
			{"metrics.radius", &t.Metrics.Radius},
			{"metrics.spacing", &t.Metrics.Spacing},
			{"metrics.font-size", &t.Metrics.FontSize},
			{"metrics.font", &t.Metrics.Font},
			{"diagram.radius", radiusField{&t.Diagram.Radius}},
			{"diagram.edgeStyle", &t.Diagram.EdgeStyle},
			{"diagram.clusterStyle", &t.Diagram.ClusterStyle},
		} {
			if !yield(slot.path, slot.field) {
				return
			}
		}
	}
}

func readColor(value any) (Color, error) {
	if css, ok := value.(string); ok {
		return ParseColor(css)
	}
	obj, ok := value.(map[string]any)
	if !ok {
		return Color{}, fmt.Errorf("expected a DTCG color object, got %T", value)
	}
	components, ok := obj["components"].([]any)
	if !ok || len(components) != 3 {
		return Color{}, fmt.Errorf("expected three color components")
	}
	var channels [3]float32
	for i, component := range components {
		if component == "none" {
			continue
		}
		n, err := readNumber(component)
		if err != nil {
			return Color{}, fmt.Errorf("component %d: %w", i+1, err)
		}
		channels[i] = n
	}
	alpha := float32(1)
	if value, exists := obj["alpha"]; exists {
		var err error
		alpha, err = readNumber(value)
		if err != nil || alpha < 0 || alpha > 1 {
			return Color{}, fmt.Errorf("alpha must be a number in [0, 1], got %v", value)
		}
	}
	x, y, z := channels[0], channels[1], channels[2]
	space, _ := obj["colorSpace"].(string)
	switch space {
	case SpaceSRGB:
		if x < 0 || x > 1 || y < 0 || y > 1 || z < 0 || z > 1 {
			return Color{}, fmt.Errorf("sRGB components must be in [0, 1]")
		}
		return SRGB(x, y, z, alpha), nil
	case SpaceOKLCH:
		if x < 0 || x > 1 || y < 0 {
			return Color{}, fmt.Errorf("OKLCH lightness must be in [0, 1] and chroma must be nonnegative")
		}
		return OKLCHA(x, y, z, alpha), nil
	default:
		return Color{}, fmt.Errorf("unsupported color space %q", space)
	}
}

func readNumber(value any) (float32, error) {
	n, ok := value.(json.Number)
	if !ok {
		return 0, fmt.Errorf("expected a number, got %v", value)
	}
	return number(n.String(), 1)
}

func readQuantity(value any, units ...string) (json.Number, string, error) {
	obj, ok := value.(map[string]any)
	if !ok {
		return "", "", fmt.Errorf("expected a DTCG quantity, got %T", value)
	}
	n, ok := obj["value"].(json.Number)
	if !ok {
		return "", "", fmt.Errorf("quantity value must be a number")
	}
	unit, _ := obj["unit"].(string)
	for _, allowed := range units {
		if allowed == unit {
			return n, unit, nil
		}
	}
	return "", "", fmt.Errorf("expected a unit from %v, got %q", units, unit)
}

func readFontFamilies(value any) ([]string, error) {
	if name, ok := value.(string); ok && name != "" {
		return []string{name}, nil
	}
	items, ok := value.([]any)
	if !ok || len(items) == 0 {
		return nil, fmt.Errorf("expected a font family or a list of font families")
	}
	families := make([]string, len(items))
	for i, item := range items {
		name, ok := item.(string)
		if !ok || name == "" {
			return nil, fmt.Errorf("font family %d must be a nonempty string", i+1)
		}
		families[i] = name
	}
	return families, nil
}

func readDiagramRadius(entry TokenEntry) (float32, error) {
	var (
		v   float32
		err error
	)
	switch entry.Type {
	case "dimension":
		var n json.Number
		n, _, err = readQuantity(entry.Value, "px")
		if err != nil {
			return 0, err
		}
		v, err = readNumber(n)
	case "number":
		v, err = readNumber(entry.Value)
	default:
		return 0, fmt.Errorf("expected dimension or number, got %q", entry.Type)
	}
	if err != nil {
		return 0, err
	}
	if v < 0 {
		return 0, fmt.Errorf("diagram radius must be nonnegative, got %g", v)
	}
	if v == 0 {
		v = 0
	}
	return v, nil
}

func readStringToken(entry TokenEntry) (string, error) {
	if entry.Type != "" && entry.Type != "string" {
		return "", fmt.Errorf("expected string, got %q", entry.Type)
	}
	s, ok := entry.Value.(string)
	if !ok {
		return "", fmt.Errorf("expected a string, got %T", entry.Value)
	}
	return s, nil
}
