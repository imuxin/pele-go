package flowchart

import (
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/internal/syntax"
)

type asset struct {
	image, icon, form string
	width, height     float64
	labelTop, fit     bool
}

type metadataValue struct {
	text string
	at   int
}

func (p *parser) readMetadata(id string) error {
	opening := p.pos
	p.take("@{")
	fields := make(map[string]metadataValue)
	for {
		p.pos = skipSpace(p.text, p.pos, true)
		if p.take("}") {
			break
		}
		if p.rest() == "" {
			return p.fail(opening, "Unterminated metadata. Expected '}'.")
		}
		start := p.pos
		key, err := p.metadataKey()
		if err != nil {
			return err
		}
		p.horizontal()
		if !p.take(":") {
			return p.fail(p.pos, "Expected ':' after metadata key.")
		}
		p.horizontal()
		valueAt := p.pos
		value, err := p.readMetadataValue(start)
		if err != nil {
			return err
		}
		fields[key] = metadataValue{text: value, at: valueAt}
		p.horizontal()
		if p.take(",") || strings.HasPrefix(p.rest(), "\n") || strings.HasPrefix(p.rest(), "}") || p.rest() == "" {
			continue
		}
		return p.fail(p.pos, "Expected ',', a newline, or '}' after metadata value.")
	}
	return p.applyMetadata(id, fields)
}

func (p *parser) metadataKey() (string, error) {
	if strings.HasPrefix(p.rest(), `"`) || strings.HasPrefix(p.rest(), "'") {
		return p.quote()
	}
	start := p.pos
	for p.pos < len(p.text) {
		c := p.text[p.pos]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-') {
			break
		}
		p.pos++
	}
	if p.pos == start {
		return "", p.fail(start, "Expected a metadata key.")
	}
	return p.text[start:p.pos], nil
}

func (p *parser) readMetadataValue(keyAt int) (string, error) {
	start := p.pos
	if strings.HasPrefix(p.rest(), `"`) || strings.HasPrefix(p.rest(), "'") {
		return p.quote()
	}
	if p.take("[") {
		_, err := p.balancedText(start, "]")
		return "", err
	}
	if p.take("{") {
		_, err := p.balancedText(start, "}")
		return "", err
	}
	for p.pos < len(p.text) && !strings.ContainsRune(",}\n", rune(p.text[p.pos])) {
		p.pos++
	}
	text := strings.TrimSpace(p.text[start:p.pos])
	if text == "|" || text == "|-" || text == "|+" || text == ">" || text == ">-" || text == ">+" {
		return p.metadataBlock(keyAt, text[0] == '>'), nil
	}
	if text == "null" || text == "~" {
		return "", nil
	}
	return text, nil
}

// A block scalar ends at the first nonblank line that is not indented past
// its key. Leave that line for the metadata reader, including a closing brace.
func (p *parser) metadataBlock(keyAt int, folded bool) string {
	lineStart := strings.LastIndexByte(p.text[:keyAt], '\n') + 1
	keyIndent := skipSpace(p.text, lineStart, false) - lineStart
	margin := len(p.text)
	var lines []string
	for strings.HasPrefix(p.rest(), "\n") {
		line, _, _ := strings.Cut(p.rest()[1:], "\n")
		trimmed := strings.TrimLeft(line, " \t")
		indent := len(line) - len(trimmed)
		if trimmed != "" {
			if indent <= keyIndent {
				break
			}
			margin = min(margin, indent)
		}
		lines = append(lines, line)
		p.pos += 1 + len(line)
	}
	var value strings.Builder
	for i, line := range lines {
		if i > 0 {
			if folded && strings.TrimSpace(lines[i-1]) != "" && strings.TrimSpace(line) != "" {
				value.WriteByte(' ')
			} else {
				value.WriteByte('\n')
			}
		}
		value.WriteString(line[min(margin, len(line)):])
	}
	return value.String()
}

func (p *parser) applyMetadata(id string, fields map[string]metadataValue) error {
	if g := p.groupByID[id]; g != nil {
		if view, ok := fields["view"]; ok {
			g.collapsed = view.text == "collapsed"
		}
		return nil
	}
	if e := p.edgeByID[id]; e != nil {
		if animation, ok := fields["animation"]; ok {
			e.animation = animation.text
		}
		if animate, ok := fields["animate"]; ok {
			e.animate, _ = strconv.ParseBool(animate.text)
			if !e.animate {
				e.animation = ""
			}
		}
		if curve, ok := fields["curve"]; ok {
			e.curve = curve.text
		}
		return nil
	}
	n := p.addNode(id)
	if _, label := fields["label"]; label || fields["shape"].text != "" {
		p.declare(n)
	}
	if shape := fields["shape"]; shape.text != "" {
		canonical := canonicalShape(shape.text)
		if canonical == "" {
			message := "No such shape: " + shape.text + "."
			if shape.text != strings.ToLower(shape.text) || strings.ContainsRune(shape.text, '_') {
				message += " Shape names should be lowercase."
			}
			err := p.fail(shape.at, message)
			err.Code = syntax.CodeSemantic
			return err
		}
		n.Shape = canonical
	}
	if label, ok := fields["label"]; ok {
		kind := fields["labelType"].text
		n.Label = displayLabel(label.text, kind != "string" && kind != "text")
	}
	n.asset.apply(fields)
	if _, hasLabel := fields["label"]; !hasLabel && n.asset.present() && n.Label == n.ID {
		n.Label = ""
	}
	return nil
}

func (a *asset) apply(fields map[string]metadataValue) {
	if value, ok := fields["img"]; ok {
		a.image = value.text
	}
	if value, ok := fields["icon"]; ok {
		a.icon = value.text
	}
	if value, ok := fields["form"]; ok {
		a.form = value.text
	}
	if value, ok := fields["pos"]; ok {
		a.labelTop = value.text == "t"
	}
	if value, ok := fields["constraint"]; ok {
		a.fit = value.text == "on"
	}
	if value, ok := fields["w"]; ok {
		a.width = assetLength(value.text)
	}
	if value, ok := fields["h"]; ok {
		a.height = assetLength(value.text)
	}
}

func (a asset) present() bool { return a.image != "" || a.icon != "" }

func assetLength(value string) float64 {
	if n, ok := length(value); ok && n <= 4000 {
		return n
	}
	return 0
}
