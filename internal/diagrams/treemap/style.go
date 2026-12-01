package treemap

import (
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func configure(in syntax.Input) diagram {
	cfg, _ := in.Config["treemap"].(map[string]any)
	spec, ok := cfg["valueFormat"].(string)
	if !ok {
		spec = ","
	}
	return diagram{
		title: in.Title, classes: make(map[string]paint),
		width: 10 * setting(cfg["nodeWidth"], 64, 1, 400), height: 10 * setting(cfg["nodeHeight"], 40, 1, 400),
		padding: setting(cfg["diagramPadding"], 8, 0, 2000), gap: setting(cfg["padding"], 4, 0, 200),
		showValues: cfg["showValues"] != false, format: parseFormat(spec),
	}
}

func setting(raw any, fallback, low, high float64) float64 {
	var value float64
	switch n := raw.(type) {
	case float64:
		value = n
	case int:
		value = float64(n)
	default:
		return fallback
	}
	if value < low || math.IsNaN(value) || math.IsInf(value, 0) {
		return fallback
	}
	return min(value, high)
}

func (m *diagram) readClass(p rowReader) error {
	p.skipSpace()
	class := p.classIdentifier()
	if class == "" {
		return p.error("Expected a name after classDef.")
	}
	if tail := p.rest(); tail != "" && !strings.ContainsRune(" \t;", rune(tail[0])) && !p.end() {
		return p.error("Expected a style declaration after the class name.")
	}
	style := m.classes[class]
	text := p.value()
	depth, start := 0, 0
	var quote rune
	for i, r := range text {
		if i > start && text[i-1] == '\\' {
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			}
			continue
		}
		switch r {
		case '"', '\'':
			quote = r
		case '(':
			depth++
		case ')':
			depth--
		case ',', ';':
			if depth == 0 {
				style.apply(text[start:i])
				start = i + 1
			}
		}
	}
	if quote != 0 || depth != 0 {
		return p.error("Unclosed value in treemap class definition.")
	}
	style.apply(text[start:])
	m.classes[class] = style
	return nil
}

func (p *paint) apply(declaration string) {
	key, value, ok := strings.Cut(declaration, ":")
	if !ok {
		return
	}
	key = strings.TrimSpace(key)
	value = strings.Trim(strings.TrimSpace(value), `"'`)
	value = strings.ReplaceAll(value, `\,`, ",")
	switch key {
	case "fill", "stroke", "color":
		if scene.ValidColor(value) || value == "none" {
			switch key {
			case "fill":
				p.fill = value
			case "stroke":
				p.stroke = value
			case "color":
				p.ink = value
			}
		}
	case "stroke-width", "font-size":
		size, err := strconv.ParseFloat(strings.TrimSuffix(value, "px"), 64)
		if err != nil || size <= 0 || math.IsNaN(size) || math.IsInf(size, 0) {
			return
		}
		if key == "stroke-width" {
			p.line = min(size, 20)
		} else {
			p.font = min(size, 512)
		}
	}
}

type valueFormat struct {
	precision                   int
	kind                        byte
	currency, comma, plus, trim bool
}

var formatSpec = regexp.MustCompile(`^(?:.?[<>=^])?([-+( ])?(\$)?0?\d*(,)?(?:\.(\d+))?(~)?([fde%])?$`)

func parseFormat(spec string) valueFormat {
	if spec == "$0,0" {
		spec = "$,"
	}
	parts := formatSpec.FindStringSubmatch(spec)
	if parts == nil {
		return valueFormat{kind: 'g', precision: 12, comma: true}
	}
	f := valueFormat{kind: 'g', precision: 12, plus: parts[1] == "+", currency: parts[2] != "", comma: parts[3] != "", trim: parts[5] != ""}
	if parts[6] != "" {
		f.kind, f.precision = parts[6][0], 6
	}
	if parts[4] != "" {
		precision, err := strconv.ParseUint(parts[4], 10, 8)
		if err != nil {
			precision = 20
		}
		f.precision = min(20, int(precision))
	}
	return f
}

func (f valueFormat) label(value float64) string {
	prefix, suffix := "", ""
	if f.plus {
		prefix = "+"
	}
	if f.currency {
		prefix += "$"
	}
	var text string
	switch f.kind {
	case '%':
		suffix = "%"
		if value > math.MaxFloat64/100 {
			mantissa, exp, _ := strings.Cut(strconv.FormatFloat(value, 'e', f.precision, 64), "e")
			power, _ := strconv.Atoi(exp)
			text = mantissa + "e+" + strconv.Itoa(power+2)
		} else {
			text = strconv.FormatFloat(value*100, 'f', f.precision, 64)
		}
	case 'd':
		text = strconv.FormatFloat(math.Round(value), 'f', 0, 64)
	default:
		text = strconv.FormatFloat(value, f.kind, f.precision, 64)
	}
	if f.trim && strings.ContainsRune(text, '.') && !strings.ContainsRune(text, 'e') {
		text = strings.TrimSuffix(strings.TrimRight(text, "0"), ".")
	}
	if f.comma && !strings.ContainsRune(text, 'e') {
		whole, rest, decimal := strings.Cut(text, ".")
		var grouped strings.Builder
		for i := range len(whole) {
			if i > 0 && (len(whole)-i)%3 == 0 {
				grouped.WriteByte(',')
			}
			grouped.WriteByte(whole[i])
		}
		if decimal {
			grouped.WriteByte('.')
			grouped.WriteString(rest)
		}
		text = grouped.String()
	}
	return prefix + text + suffix
}
