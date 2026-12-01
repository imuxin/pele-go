package agentflow

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/internal/syntax"
)

type metadataBlock struct {
	body    string
	start   int
	present bool
}

func (s *parser) readMetadata() (metadataBlock, error) {
	start := s.pos
	if !s.take("@{") {
		return metadataBlock{}, nil
	}
	var body strings.Builder
	var quote byte
	prev := byte('{')
	depth := 1
	for s.pos < len(s.text) {
		c := s.peek()
		s.pos++
		switch {
		case quote == '"' && c == '\\' && s.pos < len(s.text):
			body.WriteByte(c)
			body.WriteByte(s.peek())
			s.pos++
			continue
		case quote == '"' && c == '\n':
			body.WriteString("<br/>")
			s.space()
			continue
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'' && strings.ContainsRune("{[:,?-", rune(prev)):
			quote = c
		case c == '{':
			depth++
		case c == '}':
			depth--
			if depth == 0 {
				return metadataBlock{body.String(), start, true}, nil
			}
		case c == '^':
			return metadataBlock{}, s.errorAt(s.pos-1, syntax.CodeSyntax, "Unexpected '^' in metadata.")
		}
		if !strings.ContainsRune(" \t\n", rune(c)) {
			prev = c
		}
		body.WriteByte(c)
	}
	return metadataBlock{}, s.errorAt(start, syntax.CodeSyntax, "Unterminated metadata block.")
}

func (p *parser) attachMetadata(id string, block metadataBlock) error {
	if !block.present {
		return nil
	}
	fields, err := decodeMetadata(block.body)
	if err != nil {
		return p.errorAt(block.start, syntax.CodeSyntax, fmt.Sprintf("Metadata of %q is not valid YAML. %s", id, err))
	}
	if err := p.model.mergeMetadata(id, fields); err != nil {
		return p.errorAt(block.start, syntax.CodeSemantic, err.Error())
	}
	return nil
}

func (m *model) mergeMetadata(id string, fields map[string]any) error {
	authored := fields["shape"]
	if name, ok := authored.(string); ok {
		fields["shape"] = shapeAlias(name)
	}
	if f := m.flowByID[id]; f != nil {
		mergeMetadata(&f.metadata, fields)
		return nil
	}
	if v := m.vertexByID[id]; v != nil && v.connector {
		return v.attachMetadata(fields, authored)
	}
	if id == "connectors" {
		return nil
	}
	if e := m.edgeByID[id]; e != nil {
		mergeMetadata(&e.metadata, fields)
		if curve, ok := fields["curve"].(string); ok {
			e.curve = curve
		}
		return nil
	}
	return m.ensureVertex(id).attachMetadata(fields, authored)
}

func (v *vertex) attachMetadata(fields map[string]any, authored any) error {
	mergeMetadata(&v.metadata, fields)
	if v.connector {
		return nil
	}
	if truthy(authored) {
		shape, ok := fields["shape"].(string)
		if !ok {
			return fmt.Errorf("No such shape: %v.", authored)
		}
		raw := authored.(string)
		if raw != strings.ToLower(raw) || strings.ContainsRune(raw, '_') {
			return fmt.Errorf("No such shape: %s. Shape names should be lowercase.", raw)
		}
		if !validShape(raw, shape) {
			return fmt.Errorf("No such shape: %s.", shape)
		}
		v.shape = shape
	}
	if value := fields["label"]; truthy(value) {
		kind, _ := fields["labelType"].(string)
		switch kind {
		case "string", "text", "markdown":
		default:
			kind = "markdown"
		}
		v.label = label{labelValue(value), kind}
	}
	return nil
}

func mergeMetadata(target *map[string]any, fields map[string]any) {
	if *target == nil {
		*target = fields
		return
	}
	for key, v := range fields {
		(*target)[key] = v
	}
}

// Agentflow uses flow YAML for an inline block and block YAML for multiple lines.
// syntax.Prepare exposes the standard YAML reader through front matter config.
func decodeMetadata(body string) (map[string]any, error) {
	multiline := strings.ContainsRune(body, '\n')
	if strings.TrimSpace(body) == "" {
		return make(map[string]any), nil
	}
	if !multiline {
		// Put the closing brace on a fresh line so a YAML comment cannot hide it.
		body = "{" + body + "\n}"
	}
	value, err := metadataYAML(body)
	if err != nil && multiline {
		if stripped := stripMetadataCommas(body); stripped != body {
			value, err = metadataYAML(stripped)
		}
	}
	if err != nil {
		return nil, err
	}
	if fields, ok := value.(map[string]any); ok {
		return fields, nil
	}
	// The upstream merges a YAML string or sequence using its positional keys.
	fields := make(map[string]any)
	switch value := value.(type) {
	case string:
		for i, r := range []rune(value) {
			fields[strconv.Itoa(i)] = string(r)
		}
	case []any:
		for i, item := range value {
			fields[strconv.Itoa(i)] = item
		}
	}
	return fields, nil
}

func metadataYAML(body string) (any, error) {
	var input strings.Builder
	input.WriteString("---\nconfig:\n  metadata:\n")
	for line := range strings.SplitSeq(body, "\n") {
		input.WriteString("    ")
		input.WriteString(line)
		input.WriteByte('\n')
	}
	input.WriteString("---\nagentflow-beta\n")
	in, err := syntax.Prepare(input.String(), input.Len(), 0, nil)
	if err != nil {
		if problem, ok := err.(*syntax.Error); ok {
			return nil, fmt.Errorf("%s", strings.TrimPrefix(problem.Message, "Front matter is not valid YAML. "))
		}
		return nil, err
	}
	return in.Config["metadata"], nil
}

var blockScalar = regexp.MustCompile(`:\s*[>|][\d+-]*\s*$`)

// A trailing comma may separate agentflow metadata lines. Leave YAML comments,
// collections, quoted values and literal block text to the YAML reader.
func stripMetadataCommas(body string) string {
	var quote byte
	depth, literalIndent := 0, -1
	lines := strings.Split(body, "\n")
	for n, line := range lines {
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		if literalIndent >= 0 && (indent > literalIndent || strings.TrimSpace(line) == "") {
			continue
		}
		literalIndent = -1
		end := len(line)
		for i := 0; i < end; i++ {
			c := line[i]
			switch {
			case quote == '"' && c == '\\':
				i++
			case quote != 0:
				if c == quote {
					quote = 0
				}
			case c == '"' || c == '\'':
				quote = c
			case c == '#' && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t'):
				end = i
			case c == '[' || c == '{':
				depth++
			case c == ']' || c == '}':
				depth = max(0, depth-1)
			}
		}
		if quote != 0 || depth > 0 {
			continue
		}
		code := strings.TrimRight(line[:end], " \t")
		if blockScalar.MatchString(code) {
			literalIndent = indent
		} else if strings.HasSuffix(code, ",") {
			lines[n] = code[:len(code)-1] + line[len(code):]
		}
	}
	return strings.Join(lines, "\n")
}

func truthy(value any) bool {
	switch v := value.(type) {
	case nil:
		return false
	case string:
		return v != ""
	case bool:
		return v
	case float64:
		return v != 0 && !math.IsNaN(v)
	default:
		return true
	}
}

func labelValue(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case map[string]any:
		return "[object Object]"
	case []any:
		parts := make([]string, len(v))
		for i, item := range v {
			parts[i] = labelValue(item)
		}
		return strings.Join(parts, ",")
	default:
		return fmt.Sprint(v)
	}
}
