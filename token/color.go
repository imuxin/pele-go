// CSS color parsing is adapted from mygo-quietui. See LICENSE.mygo-quietui.
package token

import (
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Color stores native gamma-encoded sRGB channels or OKLCH lightness,
// chroma and hue in degrees, followed by straight alpha. It is comparable
// and the zero value represents transparent black.
type Color struct {
	Space         string
	C1, C2, C3, A float32
}

// Color spaces use the CSS and DTCG names.
const (
	SpaceSRGB  = "srgb"
	SpaceOKLCH = "oklch"
)

// SRGB constructs a straight-alpha color from normalized, gamma-encoded channels.
func SRGB(r, g, b, a float32) Color {
	return Color{Space: SpaceSRGB, C1: unit(r), C2: unit(g), C3: unit(b), A: unit(a)}
}

// RGB constructs an opaque sRGB color from byte channels.
func RGB(r, g, b uint8) Color { return RGBA(r, g, b, 1) }

// RGBA constructs an sRGB color from byte channels and normalized alpha.
func RGBA(r, g, b uint8, a float32) Color {
	return SRGB(float32(r)/255, float32(g)/255, float32(b)/255, a)
}

// OKLCH constructs an opaque color with normalized lightness and hue in degrees.
func OKLCH(l, c, h float32) Color { return OKLCHA(l, c, h, 1) }

// OKLCHA retains chroma beyond the sRGB gamut. Hue wraps into [0, 360).
func OKLCHA(l, c, h, a float32) Color {
	if !finite(c) {
		c = 0
	}
	if !finite(h) {
		h = 0
	}
	h = float32(math.Mod(float64(h), 360))
	if h < 0 {
		h += 360
	}
	if h == 360 {
		h = 0
	}
	return Color{Space: SpaceOKLCH, C1: unit(l), C2: max(0, c), C3: h, A: unit(a)}
}

// WithAlpha replaces the straight alpha. Alpha multiplies the existing alpha.
func (c Color) WithAlpha(a float32) Color {
	c.A = unit(a)
	if c.Space == "" && c != (Color{}) {
		c.Space = SpaceSRGB
	}
	return c
}

func (c Color) Alpha(factor float32) Color { return c.WithAlpha(c.A * factor) }

// ToSRGB returns straight RGBA bytes. OKLCH converts through D65 OKLab and
// clips channels to sRGB. Wide-gamut renderers can use the original components.
func (c Color) ToSRGB() (r, g, b, a uint8) {
	byteOf := func(v float32) uint8 { return uint8(unit(v)*255 + 0.5) }
	a = byteOf(c.A)
	if c.Space != SpaceOKLCH {
		return byteOf(c.C1), byteOf(c.C2), byteOf(c.C3), a
	}
	sin, cos := math.Sincos(float64(c.C3) * math.Pi / 180)
	l, x, y := float64(c.C1), float64(c.C2)*cos, float64(c.C2)*sin
	ll, mm, ss := l+0.3963377774*x+0.2158037573*y, l-0.1055613458*x-0.0638541728*y, l-0.0894841775*x-1.2914855480*y
	ll, mm, ss = ll*ll*ll, mm*mm*mm, ss*ss*ss
	encode := func(v float64) uint8 {
		if v <= 0.0031308 {
			return byteOf(float32(12.92 * v))
		}
		return byteOf(float32(1.055*math.Pow(v, 1/2.4) - 0.055))
	}
	return encode(4.0767416621*ll - 3.3077115913*mm + 0.2309699292*ss),
		encode(-1.2684380046*ll + 2.6097574011*mm - 0.3413193965*ss),
		encode(-0.0041960863*ll - 0.7034186147*mm + 1.7076147010*ss), a
}

// CSSString emits the native color space with full channel and alpha precision.
// Byte-aligned sRGB colors use hex for compatibility with standalone SVG.
func (c Color) CSSString() string {
	if c == (Color{}) {
		return "transparent"
	}
	if c.Space == SpaceOKLCH {
		return fmt.Sprintf("oklch(%g %g %g / %g)", c.C1, c.C2, c.C3, c.A)
	}
	r, g, b, a := c.ToSRGB()
	if RGBA(r, g, b, float32(a)/255) == c {
		return hexColor(r, g, b, a)
	}
	return fmt.Sprintf("color(srgb %g %g %g / %g)", c.C1, c.C2, c.C3, c.A)
}

// HexString returns the sRGB representation as #rrggbb or #rrggbbaa.
func (c Color) HexString() string { return hexColor(c.ToSRGB()) }

func hexColor(r, g, b, a uint8) string {
	channels := [4]byte{r, g, b, a}
	if a == 255 {
		return "#" + hex.EncodeToString(channels[:3])
	}
	return "#" + hex.EncodeToString(channels[:])
}

// Hex parses three, four, six or eight hex digits with an optional leading #.
func Hex(s string) (Color, error) {
	digits := strings.TrimPrefix(strings.TrimSpace(s), "#")
	switch len(digits) {
	case 3, 4:
		var expanded [8]byte
		for i := range len(digits) {
			expanded[2*i], expanded[2*i+1] = digits[i], digits[i]
		}
		digits = string(expanded[:2*len(digits)])
	case 6, 8:
	default:
		return Color{}, fmt.Errorf("invalid hex color %q", s)
	}
	channels := [4]byte{0, 0, 0, 255}
	if _, err := hex.Decode(channels[:], []byte(digits)); err != nil {
		return Color{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return RGBA(channels[0], channels[1], channels[2], float32(channels[3])/255), nil
}

// MustHex parses a literal color and panics if the literal is malformed.
func MustHex(s string) Color {
	c, err := Hex(s)
	if err != nil {
		panic(err)
	}
	return c
}

// ParseColor parses CSS named colors, hex, rgb(a), hsl(a), oklch and
// color(srgb …). It accepts CSS angles, percentages and slash alpha as well
// as the legacy comma forms of rgb and hsl. Context-dependent names and
// expressions such as currentColor and var() return an error.
func ParseColor(s string) (Color, error) {
	value := strings.ToLower(strings.TrimSpace(s))
	if strings.HasPrefix(value, "#") {
		return Hex(value)
	}
	if value == "transparent" {
		return Color{}, nil
	}
	if v, ok := namedColors[value]; ok {
		return RGB(uint8(v>>16), uint8(v>>8), uint8(v)), nil
	}
	name, body, ok := strings.Cut(value, "(")
	if !ok || !strings.HasSuffix(body, ")") {
		return Color{}, fmt.Errorf("invalid CSS color %q", s)
	}
	c, err := functionalColor(name, body[:len(body)-1])
	if err != nil {
		return Color{}, fmt.Errorf("invalid CSS color %q: %w", s, err)
	}
	return c, nil
}

func functionalColor(name, body string) (Color, error) {
	channels, alpha, hasAlpha := strings.Cut(body, "/")
	parts := strings.Fields(channels)
	if strings.Contains(channels, ",") {
		if hasAlpha || (name != "rgb" && name != "rgba" && name != "hsl" && name != "hsla") {
			return Color{}, fmt.Errorf("unexpected comma")
		}
		parts = strings.Split(channels, ",")
		for i := range parts {
			parts[i] = strings.TrimSpace(parts[i])
		}
		if len(parts) == 4 {
			alpha, hasAlpha, parts = parts[3], true, parts[:3]
		}
		if (name == "rgb" || name == "rgba") && len(parts) == 3 &&
			(strings.HasSuffix(parts[0], "%") != strings.HasSuffix(parts[1], "%") || strings.HasSuffix(parts[0], "%") != strings.HasSuffix(parts[2], "%")) {
			return Color{}, fmt.Errorf("legacy rgb channels must use the same units")
		}
	}
	if name == "color" && len(parts) > 0 && parts[0] == "srgb" {
		name, parts = "color-srgb", parts[1:]
	} else if name == "color-srgb" {
		return Color{}, fmt.Errorf("unknown function %q", name)
	}
	if len(parts) != 3 {
		return Color{}, fmt.Errorf("expected three channels")
	}
	a := float32(1)
	if hasAlpha {
		var err error
		a, err = channel(strings.TrimSpace(alpha), 1, 1)
		if err != nil {
			return Color{}, err
		}
	}
	var v [3]float32
	for i, part := range parts {
		var err error
		switch name {
		case "rgb", "rgba":
			v[i], err = channel(part, 255, 1)
		case "color-srgb":
			v[i], err = channel(part, 1, 1)
		case "oklch":
			switch i {
			case 0:
				v[i], err = channel(part, 1, 1)
			case 1:
				v[i], err = channel(part, 1, 0.4)
			case 2:
				v[i], err = angle(part)
			}
		case "hsl", "hsla":
			if i == 0 {
				v[i], err = angle(part)
			} else if strings.HasSuffix(part, "%") {
				v[i], err = channel(part, 1, 1)
			} else {
				return Color{}, fmt.Errorf("expected a percentage, got %q", part)
			}
		default:
			return Color{}, fmt.Errorf("unknown color function or space %q", name)
		}
		if err != nil {
			return Color{}, err
		}
	}
	switch name {
	case "oklch":
		return OKLCHA(v[0], v[1], v[2], a), nil
	case "hsl", "hsla":
		h := math.Mod(float64(v[0]), 360) / 30
		s, l := float64(unit(v[1])), float64(unit(v[2]))
		rgb := func(n float64) float32 {
			k := math.Mod(n+h+12, 12)
			return float32(l - s*min(l, 1-l)*max(-1, min(k-3, 9-k, 1)))
		}
		return SRGB(rgb(0), rgb(8), rgb(4), a), nil
	default:
		return SRGB(v[0], v[1], v[2], a), nil
	}
}

// A CSS channel is a number in units of scale, or a percentage of percent.
func channel(s string, scale, percent float64) (float32, error) {
	if value, ok := strings.CutSuffix(s, "%"); ok {
		return number(value, percent/100)
	}
	return number(s, 1/scale)
}

func angle(s string) (float32, error) {
	for _, u := range [...]struct {
		unit    string
		degrees float64
	}{{"turn", 360}, {"grad", 0.9}, {"rad", 180 / math.Pi}, {"deg", 1}} {
		if value, ok := strings.CutSuffix(s, u.unit); ok {
			return number(value, u.degrees)
		}
	}
	return number(s, 1)
}

func number(s string, factor float64) (float32, error) {
	n, err := strconv.ParseFloat(s, 64)
	v := float32(n * factor)
	if err != nil || !finite(v) || strings.ContainsAny(s, "_xXpP") {
		return 0, fmt.Errorf("invalid number %q", s)
	}
	return v, nil
}

func finite(v float32) bool { return !math.IsInf(float64(v), 0) && !math.IsNaN(float64(v)) }
func unit(v float32) float32 {
	if math.IsNaN(float64(v)) {
		return 0
	}
	return max(0, min(1, v))
}

// CSS Color 4 named sRGB colors.
var namedColors = map[string]uint32{
	"aliceblue": 0xf0f8ff, "antiquewhite": 0xfaebd7, "aqua": 0x00ffff, "aquamarine": 0x7fffd4,
	"azure": 0xf0ffff, "beige": 0xf5f5dc, "bisque": 0xffe4c4, "black": 0x000000, "blanchedalmond": 0xffebcd,
	"blue": 0x0000ff, "blueviolet": 0x8a2be2, "brown": 0xa52a2a, "burlywood": 0xdeb887, "cadetblue": 0x5f9ea0,
	"chartreuse": 0x7fff00, "chocolate": 0xd2691e, "coral": 0xff7f50, "cornflowerblue": 0x6495ed, "cornsilk": 0xfff8dc,
	"crimson": 0xdc143c, "cyan": 0x00ffff, "darkblue": 0x00008b, "darkcyan": 0x008b8b, "darkgoldenrod": 0xb8860b,
	"darkgray": 0xa9a9a9, "darkgrey": 0xa9a9a9, "darkgreen": 0x006400, "darkkhaki": 0xbdb76b, "darkmagenta": 0x8b008b,
	"darkolivegreen": 0x556b2f, "darkorange": 0xff8c00, "darkorchid": 0x9932cc, "darkred": 0x8b0000,
	"darksalmon": 0xe9967a, "darkseagreen": 0x8fbc8f, "darkslateblue": 0x483d8b, "darkslategray": 0x2f4f4f,
	"darkslategrey": 0x2f4f4f, "darkturquoise": 0x00ced1, "darkviolet": 0x9400d3, "deeppink": 0xff1493,
	"deepskyblue": 0x00bfff, "dimgray": 0x696969, "dimgrey": 0x696969, "dodgerblue": 0x1e90ff, "firebrick": 0xb22222,
	"floralwhite": 0xfffaf0, "forestgreen": 0x228b22, "fuchsia": 0xff00ff, "gainsboro": 0xdcdcdc, "ghostwhite": 0xf8f8ff,
	"gold": 0xffd700, "goldenrod": 0xdaa520, "gray": 0x808080, "grey": 0x808080, "green": 0x008000,
	"greenyellow": 0xadff2f, "honeydew": 0xf0fff0, "hotpink": 0xff69b4, "indianred": 0xcd5c5c, "indigo": 0x4b0082,
	"ivory": 0xfffff0, "khaki": 0xf0e68c, "lavender": 0xe6e6fa, "lavenderblush": 0xfff0f5, "lawngreen": 0x7cfc00,
	"lemonchiffon": 0xfffacd, "lightblue": 0xadd8e6, "lightcoral": 0xf08080, "lightcyan": 0xe0ffff,
	"lightgoldenrodyellow": 0xfafad2, "lightgray": 0xd3d3d3, "lightgrey": 0xd3d3d3, "lightgreen": 0x90ee90,
	"lightpink": 0xffb6c1, "lightsalmon": 0xffa07a, "lightseagreen": 0x20b2aa, "lightskyblue": 0x87cefa,
	"lightslategray": 0x778899, "lightslategrey": 0x778899, "lightsteelblue": 0xb0c4de, "lightyellow": 0xffffe0,
	"lime": 0x00ff00, "limegreen": 0x32cd32, "linen": 0xfaf0e6, "magenta": 0xff00ff, "maroon": 0x800000,
	"mediumaquamarine": 0x66cdaa, "mediumblue": 0x0000cd, "mediumorchid": 0xba55d3, "mediumpurple": 0x9370db,
	"mediumseagreen": 0x3cb371, "mediumslateblue": 0x7b68ee, "mediumspringgreen": 0x00fa9a,
	"mediumturquoise": 0x48d1cc, "mediumvioletred": 0xc71585, "midnightblue": 0x191970, "mintcream": 0xf5fffa,
	"mistyrose": 0xffe4e1, "moccasin": 0xffe4b5, "navajowhite": 0xffdead, "navy": 0x000080, "oldlace": 0xfdf5e6,
	"olive": 0x808000, "olivedrab": 0x6b8e23, "orange": 0xffa500, "orangered": 0xff4500, "orchid": 0xda70d6,
	"palegoldenrod": 0xeee8aa, "palegreen": 0x98fb98, "paleturquoise": 0xafeeee, "palevioletred": 0xdb7093,
	"papayawhip": 0xffefd5, "peachpuff": 0xffdab9, "peru": 0xcd853f, "pink": 0xffc0cb, "plum": 0xdda0dd,
	"powderblue": 0xb0e0e6, "purple": 0x800080, "rebeccapurple": 0x663399, "red": 0xff0000, "rosybrown": 0xbc8f8f,
	"royalblue": 0x4169e1, "saddlebrown": 0x8b4513, "salmon": 0xfa8072, "sandybrown": 0xf4a460, "seagreen": 0x2e8b57,
	"seashell": 0xfff5ee, "sienna": 0xa0522d, "silver": 0xc0c0c0, "skyblue": 0x87ceeb, "slateblue": 0x6a5acd,
	"slategray": 0x708090, "slategrey": 0x708090, "snow": 0xfffafa, "springgreen": 0x00ff7f, "steelblue": 0x4682b4,
	"tan": 0xd2b48c, "teal": 0x008080, "thistle": 0xd8bfd8, "tomato": 0xff6347, "turquoise": 0x40e0d0,
	"violet": 0xee82ee, "wheat": 0xf5deb3, "white": 0xffffff, "whitesmoke": 0xf5f5f5, "yellow": 0xffff00,
	"yellowgreen": 0x9acd32,
}
