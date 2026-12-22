// Package theme projects Pele's tokens into MyGo windows and subtrees.
package theme

import (
	"runtime"
	"sync"
	"weak"

	s "github.com/egoist/mygo/style"
	mygo "github.com/egoist/mygo/ui"
	"github.com/imuxin/pele-go/token"
	"github.com/imuxin/pele-go/token/preset"
)

// Apply installs an immutable window theme. Nil selects Pele Light.
func Apply(t *token.Theme) { mygo.Current().SetTheme(Project(t)) }

// ApplyThemes follows the operating system. Passing nil for either theme
// restores MyGo's native light and dark pair.
func ApplyThemes(light, dark *token.Theme) {
	c := mygo.Current()
	if light == nil || dark == nil {
		c.SetThemes(nil, nil)
		return
	}
	c.SetThemes(Project(light), Project(dark))
}

// Current reads the native theme at the current mount point. Use Bound
// for values that will be read again after mounting.
func Current() *token.Theme { return fromNative(mygo.Current().Theme()) }

func fromNative(native *mygo.Theme) *token.Theme {
	if sc := scopeOf(native); sc != nil {
		return sc.tokens
	}
	if t := source(native); t != nil {
		return t
	}
	if native != nil && native.Dark {
		return preset.Dark()
	}
	return preset.Light()
}

// Color projects straight-alpha color into MyGo, preserving native OKLCH.
func Color(c token.Color) s.Color {
	if c.Space == token.SpaceOKLCH {
		return s.Oklch(c.C1, c.C2, c.C3).Alpha(c.A)
	}
	r, g, b, a := c.ToSRGB()
	return s.RGBA(r, g, b, float32(a)/255)
}

// ApplyFocusRing configures the element's native keyboard focus ring. The
// active MyGo scope supplies its width and the element keeps its focus behavior.
// Invalid selects the ring color for controls with a validation error.
func ApplyFocusRing(e mygo.Element, t *token.Theme, invalid bool) mygo.Element {
	if t == nil {
		t = token.Default()
	}
	ring := t.FocusRing
	color := ring.Color
	if invalid {
		color = ring.InvalidColor
	}
	return e.FocusRingColor(Color(color)).FocusRingOffset(ring.Offset)
}

// A mounted native theme keeps its source alive via the same allocation.
// The indices and cleanup argument hold only weak references to both ends.
// This layout follows mygo-quietui. See ../token/LICENSE.mygo-quietui.
type projection struct {
	native mygo.Theme
	tokens *token.Theme
}

type projectionKey struct {
	tokens weak.Pointer[token.Theme]
	native weak.Pointer[mygo.Theme]
}

var projections = struct {
	sync.RWMutex
	forward map[weak.Pointer[token.Theme]]weak.Pointer[mygo.Theme]
	reverse map[weak.Pointer[mygo.Theme]]weak.Pointer[token.Theme]
}{
	forward: make(map[weak.Pointer[token.Theme]]weak.Pointer[mygo.Theme]),
	reverse: make(map[weak.Pointer[mygo.Theme]]weak.Pointer[token.Theme]),
}

// Project returns a read-only native theme. Calls for an immutable token
// pointer reuse the projection for as long as it is reachable. Nil uses light.
func Project(t *token.Theme) *mygo.Theme {
	if t == nil {
		t = token.Default()
	}
	key := weak.Make(t)
	projections.RLock()
	native := projections.forward[key].Value()
	projections.RUnlock()
	if native != nil {
		return native
	}

	projections.Lock()
	defer projections.Unlock()
	if native = projections.forward[key].Value(); native != nil {
		return native
	}
	p := &projection{native: nativeTheme(t), tokens: t}
	ref := weak.Make(&p.native)
	projections.forward[key] = ref
	projections.reverse[ref] = key
	runtime.AddCleanup(p, forgetProjection, projectionKey{tokens: key, native: ref})
	return &p.native
}

func source(native *mygo.Theme) *token.Theme {
	key := weak.Make(native)
	projections.RLock()
	t := projections.reverse[key].Value()
	projections.RUnlock()
	runtime.KeepAlive(native)
	return t
}

func forgetProjection(key projectionKey) {
	projections.Lock()
	defer projections.Unlock()
	// Cleanup can run after Project has published a replacement.
	if projections.forward[key.tokens] == key.native {
		delete(projections.forward, key.tokens)
	}
	delete(projections.reverse, key.native)
}

func nativeTheme(t *token.Theme) mygo.Theme {
	p, controls := t.Colors, t.Controls
	return mygo.Theme{
		Dark:            t.Mode == token.ModeDark,
		Background:      Color(p.Background),
		Surface:         Color(p.Surface),
		SurfaceHover:    Color(controls.SurfaceHover),
		SurfacePressed:  Color(controls.SurfacePressed),
		Border:          Color(p.Border),
		Text:            Color(p.Foreground),
		TextMuted:       Color(p.Muted),
		Accent:          Color(p.Accent),
		AccentHover:     Color(controls.AccentHover),
		AccentPressed:   Color(controls.AccentPressed),
		AccentText:      Color(controls.AccentText),
		Danger:          Color(p.Critical),
		Warning:         Color(controls.Warning),
		Success:         Color(controls.Success),
		Selection:       Color(controls.Selection),
		Focus:           Color(t.FocusRing.Color),
		FocusRingWidth:  t.FocusRing.Width,
		FocusRingOffset: t.FocusRing.Offset,
		Inverse:         Color(p.Foreground),
		InverseText:     Color(p.Background),
		Scrollbar:       Color(p.Muted.Alpha(.55)),
		Radius:          t.Metrics.Radius,
		Spacing:         t.Metrics.Spacing,
		FontSize:        t.Metrics.FontSize,
		Font:            t.Metrics.Font,
	}
}
