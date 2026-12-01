package theme

import (
	"image/color"
	"runtime"
	"sync"
	"testing"
	"time"
	"weak"

	mygo "github.com/egoist/mygo/ui"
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
	tt := mygo.NewTester(func(c *mygo.Context) {
		check := func(want *token.Theme) {
			if got := From(c); got != want || Current(c) != want {
				t.Fatalf("current theme = %p, want %p", got, want)
			}
		}
		Apply(c, window)
		check(window)
		mygo.Row(c).Size(80, 40).Children(func() {
			Scoped(c, panel).Size(40, 40).Padding(4).Children(func() {
				check(panel)
				Scoped(c, nested).Size(20, 20).Children(func() {
					check(nested)
					Scoped(c, nil).Children(func() { check(nested) })
					mygo.Overlay(c, func() { overlay = From(c) })
				})
				check(panel)
			})
			check(window)
			Scoped(c, sibling).Size(40, 40).Children(func() { check(sibling) })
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
	tt := mygo.NewTester(func(c *mygo.Context) { current = Current(c) }, 20, 20)
	if current != preset.Light() {
		t.Fatal("native light window did not select the light preset")
	}
	tt.SetDark(true)
	if current != preset.Dark() {
		t.Fatal("native dark window did not select the dark preset")
	}
	Apply(nil, nil)
	if From(nil) != preset.Light() || Scoped(nil, preset.Dark()).Valid() || Project(nil) != Project(preset.Light()) {
		t.Fatal("nil context and theme handling differs")
	}

	theme := preset.Dark().Clone()
	theme.Colors.Accent = token.OKLCHA(.7, .22, 150, .625)
	theme.Metrics = token.Metrics{Radius: 5, Spacing: 3, FontSize: 18, Font: "Pele Sans"}
	want := mygo.Oklch(.7, .22, 150).Alpha(.625)
	projected := Project(theme)
	if projected.Accent != want || projected.Accent.SRGB() == want || projected.Background != Color(theme.Colors.Background) ||
		projected.FontSize != 18 || projected.Font != "Pele Sans" || projected.Radius != 5 || projected.Spacing != 3 || !projected.Dark {
		t.Fatalf("color space or metrics lost in projection: %+v", projected)
	}
}

func TestKeyboardFocusRings(t *testing.T) {
	tokens := preset.Light().Clone()
	tokens.FocusRing = token.FocusRing{Color: token.RGB(0, 40, 240), InvalidColor: token.RGB(220, 0, 35), Width: 3, Offset: 2}
	view := func(c *mygo.Context) {
		Apply(c, tokens)
		mygo.Column(c).Padding(10).Gap(12).Children(func() {
			button := func(name string, invalid bool) {
				e := mygo.ButtonBase(c).Size(55, 20).Label(name).Invalid(invalid).Background(mygo.RGB(220, 220, 220))
				ApplyFocusRing(e, From(c), invalid)
			}
			button("Normal", false)
			button("Invalid", true)
		})
	}
	tt := mygo.NewTester(view, 85, 85)
	for _, tc := range []struct {
		name string
		want color.RGBA
	}{
		{"Normal", color.RGBA{G: 40, B: 240, A: 255}},
		{"Invalid", color.RGBA{R: 220, B: 35, A: 255}},
	} {
		tt.Key(0, mygo.KeyTab)
		access, ok := tt.Access(tc.name)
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
			tt := mygo.NewTester(func(c *mygo.Context) {
				Apply(c, tokens)
				if From(c) != tokens || c.Theme() != native {
					t.Errorf("window %d lost its published theme", i)
				}
				Scoped(c, common).Size(8, 8).Children(func() {
					if From(c) != common || c.Theme() != shared[i] {
						t.Errorf("window %d lost its subtree theme", i)
					}
				})
			}, 20, 20)
			if pixel := tt.Image().RGBAAt(15, 15); pixel != (color.RGBA{R: uint8(i * 10), G: 43, B: 85, A: 255}) {
				t.Errorf("window %d received pixel %v", i, pixel)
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
		time.Sleep(time.Millisecond)
	}
	t.Fatal("temporary projection or its weak indices survived garbage collection")
}
