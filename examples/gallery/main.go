// Gallery is a native Mermaid editor and a catalog of Pele diagrams.
package main

import (
	"log"
	"os"
	"strings"

	desktop "github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	mygo "github.com/egoist/mygo/ui"
	"github.com/imuxin/pele-go"
	"github.com/imuxin/pele-go/theme"
	"github.com/imuxin/pele-go/token"
	"github.com/imuxin/pele-go/token/preset"
)

const (
	windowWidth, windowHeight = 1260, 780
	toolbarHeight             = 52
	panelHeaderHeight         = 44
	divider                   = 1
)

func main() {
	if dir := os.Getenv("GALLERY_SNAPSHOT_DIR"); dir != "" {
		if err := exportGallery(dir); err != nil {
			log.Fatal(err)
		}
		return
	}

	desktop.App.WhenReady(func() {
		g := newGallery()
		g.setNativeTheme = func(dark bool) {
			if dark {
				desktop.Theme.SetSource(desktop.ThemeDark)
			} else {
				desktop.Theme.SetSource(desktop.ThemeLight)
			}
		}
		g.setNativeTheme(g.dark.Peek())
		desktop.NewWindow(desktop.WindowOptions{
			Title: "Pele Mermaid Gallery", Width: windowWidth, Height: windowHeight,
			MinWidth: 560, MinHeight: 500, Content: mygo.View(g.view),
		})
	})
	if err := desktop.App.Run(); err != nil {
		log.Fatal(err)
	}
}

type gallery struct {
	current, themeGroup, edgeOverride, layout, scale *mygo.Signal[int]
	dark, jump                                       *mygo.Signal[bool]
	source, filter                                   *mygo.Signal[string]
	parsed                                           *mygo.Memo[preview]
	setNativeTheme                                   func(bool)
}

type preview struct {
	diagram *pele.Diagram
	err     error
}

func newGallery() *gallery {
	initial := 0
	for i, sample := range samples {
		if sample.kind == "pie" {
			initial = i
			break
		}
	}
	return &gallery{
		current:      mygo.NewSignal(initial),
		source:       mygo.NewSignal(samples[initial].source),
		filter:       mygo.NewSignal(""),
		themeGroup:   mygo.NewSignal(0),
		dark:         mygo.NewSignal(false),
		edgeOverride: mygo.NewSignal(0),
		layout:       mygo.NewSignal(0),
		scale:        mygo.NewSignal(0),
		jump:         mygo.NewSignal(false),
	}
}

func (g *gallery) activeTheme() *token.Theme {
	group := g.themeGroup.Get()
	dark := g.dark.Get()
	base := preset.Light()
	switch {
	case group == 1 && dark:
		base = preset.AgyDark()
	case group == 1:
		base = preset.AgyLight()
	case dark:
		base = preset.Dark()
	}
	edges := [...]token.EdgeStyle{"", token.EdgeSmooth, token.EdgeOrthogonal, token.EdgeRoundedStep, token.EdgeLinear}
	i := g.edgeOverride.Get()
	if i <= 0 || i >= len(edges) || edges[i] == base.Diagram.EdgeStyle {
		return base
	}
	t := base.Clone()
	t.Diagram.EdgeStyle = edges[i]
	return t
}

func (g *gallery) view() {
	c := mygo.Current()
	mygo.Shortcut(mygo.Cmd, mygo.KeyEqual, func() { c.SetZoom(min(1.5, c.Zoom()+.1)) })
	mygo.Shortcut(mygo.Cmd, mygo.KeyMinus, func() { c.SetZoom(max(.75, c.Zoom()-.1)) })
	mygo.Shortcut(mygo.Cmd, mygo.Key0, func() { c.SetZoom(1) })
	mygo.Shortcut(mygo.Cmd, mygo.KeyK, g.toggleJump)

	mygo.Watch(g.activeTheme, func(t, _ *token.Theme) { theme.Apply(t) })
	// A single retained field owns native selection, focus and composition.
	// Only the active sample participates in the reactive graph.
	var drafts [len(samples)]string
	for i, sample := range samples {
		drafts[i] = sample.source
	}
	active := g.current.Peek()
	mygo.Watch(g.current.Get, func(i, _ int) {
		if i != active {
			drafts[active] = g.source.Peek()
			active = i
			g.source.Set(drafts[i])
		}
	})
	g.parsed = mygo.NewMemo(func() preview {
		source := g.source.Get()
		if strings.TrimSpace(source) == "" {
			return preview{}
		}
		diagram, err := pele.Parse(source)
		return preview{diagram, err}
	})
	size := c.Size()
	mygo.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(divider), s.Background(s.Palette.Border.Alpha(.55))).Children(func() {
		g.toolbar(size)
		g.workspace(size)
	})
	g.quickJump()
}

func (g *gallery) toggleJump() { g.jump.Set(!g.jump.Peek()) }
