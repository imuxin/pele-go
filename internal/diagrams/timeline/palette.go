package timeline

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

type seriesPaint struct{ fill, text string }

var paletteColor = regexp.MustCompile(`(?i)^(?:[a-z]+|(?:rgb|rgba|hsl|hsla|oklch|color)\([a-z0-9.%+ ,/\t-]+\))$`)

func readSeriesPaint(raw string) seriesPaint {
	value := strings.TrimSpace(raw)
	if !strings.HasPrefix(value, "#") {
		if len(value) <= 200 && !strings.EqualFold(value, "none") && paletteColor.MatchString(value) {
			return seriesPaint{fill: value, text: "bg"}
		}
		return seriesPaint{}
	}
	digits := value[1:]
	n, err := strconv.ParseUint(digits, 16, 32)
	if err != nil {
		return seriesPaint{}
	}
	var bits uint
	switch len(digits) {
	case 3, 4:
		bits = 4
	case 6, 8:
		bits = 8
	default:
		return seriesPaint{}
	}
	mask := (uint64(1) << bits) - 1
	p := seriesPaint{fill: value, text: "bg"}
	if len(digits) == 4 || len(digits) == 8 {
		if n&mask <= mask/2 {
			return p
		}
		n >>= bits
	}
	p.text = "#fff"
	r, g, b := float64(n>>(2*bits))/float64(mask), float64(n>>bits&mask)/float64(mask), float64(n&mask)/float64(mask)
	luminance := .2126*linearChannel(r) + .7152*linearChannel(g) + .0722*linearChannel(b)
	// Match the contrast crossover between Pele's light and dark ink colors.
	if luminance > math.Sqrt(1.05*(linearChannel(31.0/255)+.05))-.05 {
		p.text = "#1f1f1f"
	}
	return p
}

func linearChannel(c float64) float64 {
	if c <= .04045 {
		return c / 12.92
	}
	return math.Pow((c+.055)/1.055, 2.4)
}
