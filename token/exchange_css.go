package token

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"unicode"
)

const cssDocumentPrefix = "/* pele-token-document v1 "

// CSSExporter projects color, diagram, metric and primitive tokens to --pele-*
// custom properties. A single theme uses :root. Multiple themes use data-theme
// selectors. The header preserves the source sets and unresolved aliases.
type CSSExporter struct{}

func (CSSExporter) Export(d Document, w io.Writer) error {
	if err := d.Validate(); err != nil {
		return err
	}
	styles, err := renderStyles(d)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(d)
	if err != nil {
		return err
	}
	header := cssDocumentPrefix + base64.RawStdEncoding.EncodeToString(payload) + " */\n"
	_, err = io.WriteString(w, header+styles)
	return err
}

// CSSImporter restores a document from a Pele-generated stylesheet. It
// checks the custom properties against the document carried by the header.
type CSSImporter struct{}

func (CSSImporter) Import(r io.Reader) (Document, error) {
	src, err := io.ReadAll(r)
	if err != nil {
		return Document{}, err
	}
	rest, ok := strings.CutPrefix(strings.TrimSpace(string(src)), cssDocumentPrefix)
	if !ok {
		return Document{}, fmt.Errorf("stylesheet has no Pele token document header")
	}
	encoded, stylesheet, ok := strings.Cut(rest, " */")
	if !ok {
		return Document{}, fmt.Errorf("unterminated Pele token document header")
	}
	payload, err := base64.RawStdEncoding.DecodeString(encoded)
	if err != nil {
		return Document{}, fmt.Errorf("decode CSS token document: %w", err)
	}
	d, err := (JSONImporter{}).Import(bytes.NewReader(payload))
	if err != nil {
		return Document{}, err
	}
	styles, err := renderStyles(d)
	if err != nil {
		return Document{}, err
	}
	if strings.TrimSpace(stylesheet) != strings.TrimSpace(styles) {
		return Document{}, fmt.Errorf("CSS custom properties differ from the embedded token document")
	}
	return d, nil
}

func renderStyles(d Document) (string, error) {
	if len(d.Themes) == 0 {
		return "", fmt.Errorf("CSS export requires a theme binding")
	}
	sets, err := d.index()
	if err != nil {
		return "", err
	}
	var css strings.Builder
	for _, binding := range d.Themes {
		entries, err := resolveBinding(sets, binding)
		if err != nil {
			return "", err
		}
		if len(d.Themes) == 1 {
			css.WriteString(":root {\n")
		} else {
			fmt.Fprintf(&css, "[data-theme=%s] {\n", cssQuote(binding.ID))
		}
		names := make(map[string]string, len(entries))
		for _, path := range slices.Sorted(maps.Keys(entries)) {
			name := cssProperty(path)
			if previous, exists := names[name]; exists {
				return "", fmt.Errorf("tokens %q and %q map to the same CSS property %q", previous, path, name)
			}
			names[name] = path
			value, err := cssValue(entries[path])
			if err != nil {
				return "", fmt.Errorf("theme %q token %q: %w", binding.ID, path, err)
			}
			fmt.Fprintf(&css, "  %s: %s;\n", name, value)
		}
		css.WriteString("}\n")
	}
	return css.String(), nil
}

func cssValue(entry TokenEntry) (string, error) {
	v := entry.Value
	switch entry.Type {
	case "color":
		c, err := readColor(v)
		return c.CSSString(), err
	case "dimension":
		n, unit, err := readQuantity(v, "px", "rem")
		return n.String() + unit, err
	case "duration":
		n, unit, err := readQuantity(v, "ms", "s")
		return n.String() + unit, err
	case "fontFamily":
		families, err := readFontFamilies(v)
		if err != nil {
			return "", err
		}
		for i, name := range families {
			switch strings.ToLower(name) {
			case "serif", "sans-serif", "monospace", "system-ui", "cursive", "fantasy",
				"ui-serif", "ui-sans-serif", "ui-monospace", "ui-rounded", "emoji", "math", "fangsong":
				continue
			}
			families[i] = cssQuote(name)
		}
		return strings.Join(families, ", "), nil
	case "number", "fontWeight":
		if n, ok := v.(json.Number); ok {
			return n.String(), nil
		}
	case "string":
		if s, ok := v.(string); ok {
			return cssQuote(s), nil
		}
	case "boolean":
		if b, ok := v.(bool); ok {
			return fmt.Sprint(b), nil
		}
	case "":
		switch p := v.(type) {
		case string:
			return cssQuote(p), nil
		case json.Number, bool:
			return fmt.Sprint(p), nil
		}
	}
	return "", fmt.Errorf("cannot emit value of type %q (%T) as CSS", entry.Type, v)
}

func cssProperty(path string) string {
	switch path {
	case "diagram.edgeStyle":
		return "--pele-edge-style"
	case "diagram.clusterStyle":
		return "--pele-cluster-style"
	}
	var name strings.Builder
	name.WriteString("--pele-")
	for _, r := range path {
		switch {
		case r == '.':
			name.WriteByte('-')
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_':
			name.WriteRune(r)
		default:
			fmt.Fprintf(&name, "\\%x ", r)
		}
	}
	return name.String()
}

func cssQuote(s string) string {
	var quoted strings.Builder
	quoted.WriteByte('"')
	for _, r := range s {
		if r == '"' || r == '\\' || r == '<' || unicode.IsControl(r) {
			fmt.Fprintf(&quoted, "\\%x ", r)
		} else {
			quoted.WriteRune(r)
		}
	}
	quoted.WriteByte('"')
	return quoted.String()
}
