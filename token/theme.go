// Package token defines the colors and design tokens used to render Pele diagrams.
package token

// Mode is the appearance of a theme. The zero mode uses a light appearance.
type Mode string

const (
	ModeLight Mode = "light"
	ModeDark  Mode = "dark"
)

func (m Mode) valid() bool { return m == "" || m == ModeLight || m == ModeDark }

// Palette contains the colors shared by the SVG and MyGo renderers. Series
// indices 0 through 7 correspond to the roles series-1 through series-8.
type Palette struct {
	Background, Foreground, Muted, Line Color
	Surface, SurfaceAlt, Border, Accent Color
	Critical                            Color
	Series                              [8]Color
}

// ControlColors describes the state colors of the native controls around a diagram.
type ControlColors struct {
	SurfaceHover, SurfacePressed Color
	AccentHover, AccentPressed   Color
	AccentText, Selection        Color
	Warning, Success             Color
}

// FocusRing describes the keyboard focus ring in device-independent pixels.
type FocusRing struct {
	Color, InvalidColor Color
	Width, Offset       float32
}

// Metrics describes native control dimensions and the surrounding UI font.
type Metrics struct {
	Radius, Spacing, FontSize float32
	Font                      string
}

// Theme describes a named appearance. Treat themes as read-only after passing
// them to a renderer, a registry or a UI scope. Use Clone to edit a variant.
type Theme struct {
	ID, Name, Group string
	Mode            Mode
	Colors          Palette
	Controls        ControlColors
	FocusRing       FocusRing
	Metrics         Metrics
	Diagram         DiagramStyle
}

// Clone returns an independent copy of t. A nil receiver returns nil.
func (t *Theme) Clone() *Theme {
	if t == nil {
		return nil
	}
	copy := *t
	return &copy
}

// Color looks up a diagram role. The boolean distinguishes an unknown role
// from a transparent color. A nil receiver uses Default.
func (t *Theme) Color(role string) (Color, bool) {
	if t == nil {
		t = Default()
	}
	for _, slot := range t.Colors.slots() {
		if slot.path == role {
			return *slot.color, true
		}
	}
	return Color{}, false
}

// CSS returns the CSS color for a diagram role or an empty string for an
// unknown role. It preserves OKLCH and alpha.
func (t *Theme) CSS(role string) string {
	if c, ok := t.Color(role); ok {
		return c.CSSString()
	}
	return ""
}

type colorSlot struct {
	path  string
	color *Color
}

func (p *Palette) slots() [17]colorSlot {
	return [...]colorSlot{
		{"bg", &p.Background}, {"fg", &p.Foreground}, {"muted", &p.Muted}, {"line", &p.Line},
		{"surface", &p.Surface}, {"surface-alt", &p.SurfaceAlt}, {"border", &p.Border}, {"accent", &p.Accent},
		{"critical", &p.Critical},
		{"series-1", &p.Series[0]}, {"series-2", &p.Series[1]}, {"series-3", &p.Series[2]}, {"series-4", &p.Series[3]},
		{"series-5", &p.Series[4]}, {"series-6", &p.Series[5]}, {"series-7", &p.Series[6]}, {"series-8", &p.Series[7]},
	}
}

// The light diagram colors and series follow upstream Pele's SVG defaults.
// See the repository's ../LICENSE for the upstream MIT notice.
var defaultLight = Theme{
	ID: "pele-light", Name: "Pele Light", Group: "pele", Mode: ModeLight,
	Colors: Palette{
		Background: MustHex("#ffffff"), Foreground: MustHex("#1f1f1f"), Muted: MustHex("#6e6e6e"),
		Line: MustHex("#1f1f1f"), Surface: MustHex("#f3f3f3"), SurfaceAlt: MustHex("#e6e6e6"),
		Border: MustHex("#8a8a8a"), Accent: MustHex("#5b7bd5"), Critical: MustHex("#e45756"),
		Series: [8]Color{
			MustHex("#4c78a8"), MustHex("#f58518"), MustHex("#54a24b"), MustHex("#e45756"),
			MustHex("#72b7b2"), MustHex("#eeca3b"), MustHex("#b279a2"), MustHex("#9d755d"),
		},
	},
	Controls: ControlColors{
		SurfaceHover: MustHex("#eaeaea"), SurfacePressed: MustHex("#dedede"),
		AccentHover: MustHex("#6485dd"), AccentPressed: MustHex("#5474cc"), AccentText: MustHex("#121624"),
		Selection: RGBA(91, 123, 213, .26), Warning: MustHex("#a65b0a"), Success: MustHex("#287845"),
	},
	FocusRing: FocusRing{Color: OKLCHA(.55, .18, 260, .88), InvalidColor: MustHex("#b22e30"), Width: 2, Offset: 1},
	Metrics:   Metrics{Radius: 4, Spacing: 4, FontSize: 14},
	Diagram:   DiagramStyle{Radius: 4, EdgeStyle: EdgeSmooth, ClusterStyle: ClusterTinted},
}

// Default returns the read-only light preset. Clone it before customization.
func Default() *Theme { return &defaultLight }
