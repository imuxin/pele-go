// Gallery is a native Mermaid editor and a catalog of Pele diagrams.
package main

import (
	"log"
	"os"
	"strings"

	desktop "github.com/egoist/mygo"
	mygo "github.com/egoist/mygo/ui"
	"github.com/imuxin/pele-go"
	"github.com/imuxin/pele-go/theme"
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
		g.setNativeTheme(g.dark)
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
	current        int
	drafts         [len(samples)]string
	dark           bool
	layout, scale  int
	editor         mygo.Handle
	setNativeTheme func(bool)

	lastSource string
	parsed     *pele.Diagram
	parseError error
}

func newGallery() *gallery {
	g := &gallery{}
	for i, s := range samples {
		g.drafts[i] = s.source
		if s.kind == "pie" {
			g.current = i
		}
	}
	return g
}

func (g *gallery) view(c *mygo.Context) {
	switch {
	case c.Shortcut(mygo.Cmd, mygo.KeyEqual):
		c.SetZoom(min(1.5, c.Zoom()+.1))
	case c.Shortcut(mygo.Cmd, mygo.KeyMinus):
		c.SetZoom(max(.75, c.Zoom()-.1))
	case c.Shortcut(mygo.Cmd, mygo.Key0):
		c.SetZoom(1)
	}
	t := preset.Light()
	if g.dark {
		t = preset.Dark()
	}
	theme.Apply(c, t)
	width, height := c.Size()
	jump := mygo.Local(c.Root(), jumpKey{}, func() jumpState { return jumpState{} })
	if jump.takeEditorFocus() {
		// The modal is gone and this build binds the selected sample's editor.
		g.editor.Focus(c)
	}
	if c.Shortcut(mygo.Cmd, mygo.KeyK) {
		jump.toggle(g.editor.Focused(c))
	}

	mygo.Column(c).Fill().Gap(divider).Background(theme.Color(t.Colors.Border.Alpha(.55))).Children(func() {
		g.toolbar(c, t, jump, width)
		g.workspace(c, t, width, max(1, height-toolbarHeight-divider))
	})
	g.quickJump(c, t, jump, width, height)
}

func (g *gallery) parse(source string) {
	if source == g.lastSource {
		return
	}
	g.lastSource = source
	g.parsed, g.parseError = nil, nil
	if strings.TrimSpace(source) != "" {
		g.parsed, g.parseError = pele.Parse(source)
	}
}
