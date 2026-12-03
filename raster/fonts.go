package raster

import (
	"bytes"
	"io"
	"log"
	"sync"

	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/fontscan"
	"github.com/go-text/typesetting/language"
	"github.com/go-text/typesetting/shaping"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gobolditalic"
	"golang.org/x/image/font/gofont/goitalic"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/math/fixed"
)

// measureCacheLimit bounds the widths remembered for layout. Layout measures
// the same labels repeatedly while it searches for a fit.
const measureCacheLimit = 4096

// Fonts shapes and draws diagram text. It resolves each rune through the
// generic CSS families (sans-serif, monospace) and per-script fallbacks, and
// ends with the embedded Go fonts, so every label has a glyph source even on
// systems without installed fonts. Fonts is safe for concurrent use.
type Fonts struct {
	mu        sync.Mutex
	faces     *fontscan.FontMap
	segmenter shaping.Segmenter
	shaper    shaping.HarfbuzzShaper
	language  language.Language
	widths    map[measureKey]float64
}

type measureKey struct {
	text string
	size float64
}

// textFace selects the family and aspect of a label.
type textFace struct {
	bold, italic, mono bool
}

// shapedLine is a line of text shaped at a font size, in drawing units.
type shapedLine struct {
	runs  []shaping.Output
	width float64
}

var defaultFonts = sync.OnceValue(func() *Fonts { return NewFonts(true) })

// DefaultFonts returns shared fonts backed by the system fonts and the Go
// fonts. The first call scans the system fonts, which can take a few seconds;
// the index is cached on disk for later processes.
func DefaultFonts() *Fonts { return defaultFonts() }

// NewFonts returns fonts backed by the embedded Go fonts and, when system is
// true, the installed system fonts. A failed system font scan leaves the Go
// fonts as the only glyph source rather than failing every render.
func NewFonts(system bool) *Fonts {
	// fontscan reports unmatched runes through its logger. Text rendering
	// runs inside terminal UIs, where stray log output corrupts the screen.
	faces := fontscan.NewFontMap(log.New(io.Discard, "", 0))
	if system {
		_ = faces.UseSystemFonts("")
	}
	for _, f := range []struct {
		name string
		ttf  []byte
	}{
		{"go-regular", goregular.TTF}, {"go-bold", gobold.TTF},
		{"go-italic", goitalic.TTF}, {"go-bold-italic", gobolditalic.TTF},
		{"go-mono", gomono.TTF}, {"go-mono-bold", gomonobold.TTF},
	} {
		// The embedded fonts are valid TrueType files; AddFont cannot fail.
		_ = faces.AddFont(bytes.NewReader(f.ttf), f.name, "")
	}
	return &Fonts{
		faces:    faces,
		language: language.NewLanguage("en"),
		widths:   make(map[measureKey]float64),
	}
}

// Measure returns the advance width of one line of regular text at size. Its
// signature matches pele.Options.Measurer, so layout and raster agree.
func (f *Fonts) Measure(text string, size float64) float64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := measureKey{text, size}
	if width, ok := f.widths[key]; ok {
		return width
	}
	width := f.shape(text, size, textFace{}).width
	if len(f.widths) >= measureCacheLimit {
		clear(f.widths)
	}
	f.widths[key] = width
	return width
}

// shapeLine shapes one decoded line for drawing.
func (f *Fonts) shapeLine(text string, size float64, face textFace) shapedLine {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.shape(text, size, face)
}

func (f *Fonts) shape(text string, size float64, face textFace) shapedLine {
	runes := []rune(text)
	if len(runes) == 0 || !(size > 0) {
		return shapedLine{}
	}
	f.faces.SetQuery(face.query())
	input := shaping.Input{
		Text:      runes,
		RunEnd:    len(runes),
		Direction: di.DirectionLTR,
		Size:      fixed.Int26_6(size * 64),
		Language:  f.language,
	}
	var line shapedLine
	for _, run := range f.segmenter.Split(input, f.faces) {
		if run.Face == nil {
			continue
		}
		out := f.shaper.Shape(run)
		line.width += float64(out.Advance) / 64
		line.runs = append(line.runs, out)
	}
	return line
}

func (t textFace) query() fontscan.Query {
	aspect := font.Aspect{Style: font.StyleNormal, Weight: font.WeightNormal, Stretch: font.StretchNormal}
	if t.italic {
		aspect.Style = font.StyleItalic
	}
	if t.bold {
		aspect.Weight = font.WeightBold
	}
	family := fontscan.SansSerif
	if t.mono {
		family = fontscan.Monospace
	}
	return fontscan.Query{Families: []string{family}, Aspect: aspect}
}
