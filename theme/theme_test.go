package theme

import (
	"image/color"
	"runtime"
	"sync"
	"testing"
	"time"
	"weak"

	s "github.com/egoist/mygo/style"
	mygo "github.com/egoist/mygo/ui"
	"github.com/imuxin/pele-go/internal/uitest"
	"github.com/imuxin/pele-go/token"
	"github.com/imuxin/pele-go/token/preset"
)

func TestNestedSiblingAndWindowScopes(t *testing.T) {
	window, panel, nested, sibling := preset.Light().Clone(), preset.Dark().Clone(), preset.Light().Clone(), preset.Dark().Clone()
	window.Colors.Background = token.RGB(18, 34, 48)
	panel.Colors.Background = token.RGB(50, 56, 68)
	nested.Colors.Background = token.RGB(220, 240, 250)
	sibling.Colors.Background = token.RGB(61, 72, 98)
	var overlay *token.Theme
	tt := uitest.New(t, func() {
		check := func(want *token.Theme) {
			if got := mygo.Untrack(Current); got != want {
				t.Fatalf("current theme = %p, want %p", got, want)
			}
		}
		Apply(window)
		check(window)
		mygo.Row().Style(s.Width(80), s.Height(40)).Children(func() {
			Scoped(panel).Style(s.Width(40), s.Height(40), s.Padding(4)).Children(func() {
				check(panel)
				Scoped(nested).Style(s.Width(20), s.Height(20)).Children(func() {
					check(nested)
					Scoped(nil).Children(func() { check(nested) })
					mygo.Overlay(func() { overlay = mygo.Untrack(Current) })
				})
				check(panel)
			})
			check(window)
			Scoped(sibling).Style(s.Width(40), s.Height(40)).Children(func() { check(sibling) })
		})
		check(window)
	}, 100, 65)
	if overlay != nested {
		t.Fatal("overlay did not inherit its subtree theme")
	}
	img := tt.Image()
	for _, sample := range []struct {
		x, y int
		want color.RGBA
	}{
		{90, 60, color.RGBA{R: 18, G: 34, B: 48, A: 255}},
		{2, 2, color.RGBA{R: 50, G: 56, B: 68, A: 255}},
		{10, 10, color.RGBA{R: 220, G: 240, B: 250, A: 255}},
		{70, 15, color.RGBA{R: 61, G: 72, B: 98, A: 255}},
	} {
		if got := img.RGBAAt(sample.x, sample.y); got != sample.want {
			t.Errorf("pixel (%d, %d) = %v, want %v", sample.x, sample.y, got, sample.want)
		}
	}
}

func TestNativeFallbackAndWideProjection(t *testing.T) {
	var current *token.Theme
	tt := uitest.New(t, func() { read := Bound(); mygo.Effect(func() { current = read() }) }, 20, 20)
	if current != preset.Light() {
		t.Fatal("native light window did not select the light preset")
	}
	tt.SetDark(true)
	if current != preset.Dark() {
		t.Fatal("native dark window did not select the dark preset")
	}
	if Project(nil) != Project(preset.Light()) {
		t.Fatal("nil should use the light preset")
	}
	theme := preset.Dark().Clone()
	theme.Colors.Accent = token.OKLCHA(.7, .22, 150, .625)
	theme.Metrics = token.Metrics{Radius: 5, Spacing: 3, FontSize: 18, Font: "Pele Sans"}
	want := s.Oklch(.7, .22, 150).Alpha(.625)
	projected := Project(theme)
	if projected.Accent != want || projected.Accent.SRGB() == want || projected.Background != Color(theme.Colors.Background) ||
		projected.FontSize != 18 || projected.Font != "Pele Sans" || projected.Radius != 5 || projected.Spacing != 3 || !projected.Dark {
		t.Fatalf("color space or metrics lost in projection: %+v", projected)
	}
}

func TestKeyboardFocusRings(t *testing.T) {
	tokens := preset.Light().Clone()
	tokens.FocusRing = token.FocusRing{Color: token.RGB(0, 40, 240), InvalidColor: token.RGB(220, 0, 35), Width: 3, Offset: 2}
	view := func() {
		Apply(tokens)
		mygo.Column().Style(s.Padding(10), s.Gap(12)).Children(func() {
			button := func(name string, invalid bool) {
				e := mygo.ButtonBase().Style(s.Width(55), s.Height(20), s.Background(s.RGB(220, 220, 220))).Label(name).Invalid(invalid)
				ApplyFocusRing(e, mygo.Untrack(Current), invalid)
			}
			button("Normal", false)
			button("Invalid", true)
		})
	}
	tt := uitest.New(t, view, 85, 85)
	for _, tc := range []struct {
		name string
		want color.RGBA
	}{
		{"Normal", color.RGBA{G: 40, B: 240, A: 255}},
		{"Invalid", color.RGBA{R: 220, B: 35, A: 255}},
	} {
		tt.Key(0, mygo.KeyTab)
		access, ok := tt.AccessNamed(tc.name)
		if !ok || !access.Focused {
			t.Fatalf("keyboard focus did not move to %s: %+v", tc.name, access)
		}
		x, y := int(access.Bounds.X+access.Bounds.W/2), int(access.Bounds.Y)-3
		if got := tt.Image().RGBAAt(x, y); got != tc.want {
			t.Errorf("%s ring pixel (%d, %d) = %v, want %v", tc.name, x, y, got, tc.want)
		}
	}
}

func TestParallelWindowsReuseOnlyTheirProjection(t *testing.T) {
	const count = 12
	var sources [count]*token.Theme
	var shared [count]*mygo.Theme
	common := preset.Light().Clone()
	for i := range sources {
		sources[i] = preset.Dark().Clone()
		sources[i].Colors.Background = token.RGB(uint8(i*10), 43, 85)
	}
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i, tokens := range sources {
		wg.Go(func() {
			<-start
			shared[i] = Project(common)
			native := Project(tokens)
			if native != Project(tokens) || source(native) != tokens {
				t.Errorf("projection %d lost its token source", i)
			}
		})
	}
	wg.Go(func() {
		<-start
		for range 4 {
			runtime.GC()
		}
	})
	close(start)
	wg.Wait()
	// Projection is concurrent; MyGo windows share the serial UI thread.
	for i, tokens := range sources {
		tt := uitest.New(t, func() {
			Apply(tokens)
			if mygo.Untrack(Current) != tokens {
				t.Error("wrong window tokens")
			}
			Scoped(common).Style(s.Width(8), s.Height(8)).Children(func() {
				if mygo.Untrack(Current) != common {
					t.Error("wrong subtree tokens")
				}
			})
		}, 20, 20)
		if pixel := tt.Image().RGBAAt(15, 15); pixel != (color.RGBA{R: uint8(i * 10), G: 43, B: 85, A: 255}) {
			t.Errorf("window %d received pixel %v", i, pixel)
		}
	}
	for _, native := range shared {
		if native != shared[0] {
			t.Fatal("one live token pointer published more than one projection")
		}
	}
}

func TestProjectionCollectsBothIndices(t *testing.T) {
	native := Project(preset.Dark().Clone())
	key := projectionKey{tokens: weak.Make(source(native)), native: weak.Make(native)}
	runtime.GC()
	if key.tokens.Value() == nil || source(native) != key.tokens.Value() {
		t.Fatal("a live projection failed to retain the source tokens")
	}
	runtime.KeepAlive(native)
	collect(t, func() bool {
		projections.RLock()
		defer projections.RUnlock()
		_, forward := projections.forward[key.tokens]
		_, reverse := projections.reverse[key.native]
		return key.tokens.Value() == nil && key.native.Value() == nil && !forward && !reverse
	})
}

func TestExpiredProjectionCleanupKeepsReplacement(t *testing.T) {
	tokens := preset.Light().Clone()
	old := projectionKey{tokens: weak.Make(tokens), native: weak.Make(Project(tokens))}
	collect(t, func() bool { return old.native.Value() == nil })
	next := Project(tokens)
	forgetProjection(old)
	if Project(tokens) != next || source(next) != tokens {
		t.Fatal("cleanup removed a newer projection of the same tokens")
	}
}

func collect(t *testing.T, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		runtime.GC()
		if done() {
			return
		}
		runtime.Gosched()
	}
	t.Fatal("temporary projection or its weak indices survived garbage collection")
}

func TestBoundFollowsOnlyTheOwningScope(t *testing.T) {
	panel := mygo.NewSignal[*token.Theme](nil)
	show := mygo.NewSignal(false)
	var window, local, late, overlay, fixed, manual *token.Theme
	tt := uitest.New(t, func() {
		ApplyThemes(preset.Light(), preset.Dark())
		observe := func(out **token.Theme) {
			read := Bound()
			mygo.Effect(func() { *out = read() })
		}
		observe(&window)
		ScopedFunc(panel.Get, func() {
			observe(&local)
			read := Bound()
			mygo.Show(show, func() {
				observe(&late)
				mygo.Overlay(func() { observe(&overlay) })
			})
			WithScope(read, func() {
				observe(&manual)
				Scoped(preset.AgyDark()).Children(func() {
					static := Bound()
					mygo.Text("fixed").Style(s.TextColor(func() s.Color { fixed = static(); return Color(fixed.Colors.Foreground) }))
				})
			})
		})
	}, 300, 160)
	if window != preset.Light() || local != window || fixed != preset.AgyDark() {
		t.Fatal("nil subtree did not inherit the window")
	}
	tt.SetDark(true)
	if window != preset.Dark() || local != window || manual != window {
		t.Fatal("inherited subtree did not follow system appearance")
	}
	panel.Set(preset.AgyLight())
	show.Set(true)
	tt.Frame()
	if late != panel.Peek() || overlay != panel.Peek() {
		t.Fatal("delayed mount lost its scope")
	}
	before := tt.Stats()
	panel.Set(preset.Light())
	tt.Frame()
	if after := tt.Stats(); after.Made != before.Made {
		t.Fatal("switching the subtree rebuilt children")
	}
	if window != preset.Dark() || local != preset.Light() || late != local || manual != local || overlay != local || fixed != preset.AgyDark() {
		t.Fatal("switch leaked into another scope or lost a binding")
	}
	panel.Set(nil)
	tt.Frame()
	if local != window || overlay != window || manual != window {
		t.Fatal("clearing override did not restore inheritance")
	}
}

func TestScopedProjectionCollected(t *testing.T) {
	native := scopedProjection(preset.Dark(), func() *token.Theme { return preset.Dark() })
	key := weak.Make(native)
	if scopeOf(native) == nil {
		t.Fatal("unreachable live scope")
	}
	runtime.KeepAlive(native)
	collect(t, func() bool { _, present := scopes.Load(key); return !present && key.Value() == nil })
}
