package main

import (
	"errors"
	"fmt"
	"runtime"

	mygo "github.com/egoist/mygo/ui"
	"github.com/imuxin/pele-go"
	"github.com/imuxin/pele-go/theme"
	"github.com/imuxin/pele-go/token"
	"github.com/imuxin/pele-go/ui"
)

const (
	navigationWidth        = 224
	canvasPadding          = 18
	compactWidth           = 380
	previewWideHeaderWidth = 600
	previewSubHeaderHeight = 36
)

func (g *gallery) toolbar(c *mygo.Context, t *token.Theme, jump *jumpState, width float32) {
	mygo.Row(c).FillWidth().Height(toolbarHeight).Shrink(0).PaddingX(14).Gap(12).AlignItems(mygo.Center).
		Role(mygo.RoleToolbar).Label("Gallery controls").Background(theme.Color(t.Colors.Background)).Children(func() {
		mygo.Text(c, "Mermaid Gallery").FontSize(17).Bold().SingleLine().Grow(1).MinWidth(0).
			Role(mygo.RoleHeading).Level(1)
		find := button(c, t, "Find sample").Shrink(0).Gap(8).KeyShortcuts(mygo.Cmd, mygo.KeyK).Expanded(jump.open)
		find.Children(func() {
			mygo.Text(c, "Find sample").SingleLine().AccessHidden(true)
			if width >= 600 {
				keys := "Ctrl+K"
				if runtime.GOOS == "darwin" {
					keys = "⌘K"
				}
				mygo.Text(c, keys).FontSize(12).TextColor(theme.Color(t.Colors.Muted)).AccessHidden(true)
			}
		})
		if find.Clicked() {
			jump.toggle(false)
		}
		segments(c, t, "Theme", &g.themeGroup, "Pele", "Agy")
		g.themeSwitch(c, t)
	})
}

func (g *gallery) themeSwitch(c *mygo.Context, t *token.Theme) {
	switcher := mygo.SwitchBase(c, &g.dark).Label("Dark mode").Height(30).Shrink(0).Gap(6).AlignItems(mygo.Center).
		Radius(t.Metrics.Radius).Cursor(mygo.CursorPointer)
	if switcher.Changed() && g.setNativeTheme != nil {
		g.setNativeTheme(g.dark)
	}
	theme.ApplyFocusRing(switcher, t, false).Children(func() {
		track := mygo.Row(c).Size(28, 16).Shrink(0).PaddingX(2).AlignItems(mygo.Center).Radius(8).
			Background(theme.Color(t.Colors.SurfaceAlt)).Border(1, theme.Color(t.Colors.Border))
		if g.dark {
			track.Justify(mygo.End).Background(theme.Color(t.Colors.Accent)).Border(1, theme.Color(t.Colors.Accent))
		}
		track.Children(func() {
			fill := t.Colors.Muted
			if g.dark {
				fill = t.Controls.AccentText
			}
			mygo.Box(c).Size(10, 10).Radius(5).Background(theme.Color(fill))
		})
		mygo.Text(c, "Dark mode").FontSize(13).SingleLine().AccessHidden(true)
	})
}

func (g *gallery) workspace(c *mygo.Context, t *token.Theme, width, height float32) {
	if width < 680 {
		mygo.Column(c).Size(width, height).Gap(divider).Children(func() {
			sourceHeight := min(220, height*.39)
			editor := g.source(c, t, width, sourceHeight)
			g.preview(c, t, width, height-sourceHeight-divider, editor)
		})
		return
	}

	mygo.Row(c).Size(width, height).Gap(divider).Children(func() {
		if width >= 960 {
			g.navigation(c, t, height)
			width -= navigationWidth + divider
		}
		sourceWidth := min(370, width*.38)
		editor := g.source(c, t, sourceWidth, height)
		g.preview(c, t, width-sourceWidth-divider, height, editor)
	})
}

func (g *gallery) source(c *mygo.Context, t *token.Theme, width, height float32) mygo.Element {
	s := samples[g.current]
	draft := &g.drafts[g.current]
	var area mygo.Element
	mygo.Column(c.Key("source")).Size(width, height).Role(mygo.RoleRegion).Label("Editor").
		Background(theme.Color(t.Colors.Surface)).Padding(0, 12, 12, 12).Children(func() {
		mygo.Row(c).Height(panelHeaderHeight).Shrink(0).AlignItems(mygo.Center).Children(func() {
			mygo.Text(c, s.name).Bold().SingleLine().Grow(1).MinWidth(0).Role(mygo.RoleHeading).Level(2)
			reset := button(c, t, "Reset source").Disabled(*draft == s.source)
			reset.Children(func() { mygo.Text(c, "Reset").AccessHidden(true) })
			if reset.Clicked() {
				*draft = s.source
			}
		})
		area = mygo.TextAreaBase(c.Key(s.kind), draft).Bind(&g.editor).FillWidth().Grow(1).MinHeight(0).
			Role(mygo.RoleTextField).Label("Mermaid source").Font("monospace").FontSize(13).
			Padding(10, 8).Radius(t.Metrics.Radius).Background(theme.Color(t.Colors.Background)).
			Border(1, theme.Color(t.Colors.Border.Alpha(.65))).CaretColor(theme.Color(t.Colors.Foreground)).
			SelectionColor(theme.Color(t.Controls.Selection))
		area.Changed() // Apply this frame's edits before updating the preview and validity.
		g.parse(*draft)
		theme.ApplyFocusRing(area.Invalid(g.parseError != nil), t, g.parseError != nil)
	})
	return area
}

func (g *gallery) preview(c *mygo.Context, t *token.Theme, width, height float32, editor mygo.Element) {
	mygo.Column(c.Key("preview")).Size(width, height).Role(mygo.RoleRegion).Label("Preview").
		Background(theme.Color(t.Colors.Background)).Children(func() {
		headerHeight := g.previewHeader(c, t, width)
		g.canvas(c.Key(samples[g.current].kind), t, width, max(1, height-headerHeight), editor)
	})
}

func (g *gallery) previewHeader(c *mygo.Context, t *token.Theme, width float32) float32 {
	if width >= previewWideHeaderWidth {
		mygo.Row(c).FillWidth().Height(panelHeaderHeight).Shrink(0).PaddingX(12).Gap(8).AlignItems(mygo.Center).
			Background(theme.Color(t.Colors.Surface)).Children(func() {
			mygo.Text(c, "Preview").SingleLine().Bold().Grow(1).MinWidth(0).Role(mygo.RoleHeading).Level(2)
			segments(c, t, "Diagram layout", &g.layout, "Natural", "Compact")
			segments(c, t, "Edge style", &g.edgeOverride, "Auto", "Smooth", "Ortho", "Step", "Linear")
			segments(c, t, "Preview scale", &g.scale, "Fit", "100%")
		})
		return panelHeaderHeight
	}
	headerHeight := float32(panelHeaderHeight + previewSubHeaderHeight)
	mygo.Column(c).FillWidth().Height(headerHeight).Shrink(0).Background(theme.Color(t.Colors.Surface)).Children(func() {
		mygo.Row(c).FillWidth().Height(panelHeaderHeight).Shrink(0).PaddingX(12).Gap(8).AlignItems(mygo.Center).Children(func() {
			mygo.Text(c, "Preview").SingleLine().Bold().Grow(1).MinWidth(0).Role(mygo.RoleHeading).Level(2)
			segments(c, t, "Diagram layout", &g.layout, "Natural", "Compact")
		})
		mygo.Row(c).FillWidth().Height(previewSubHeaderHeight).Shrink(0).Padding(0, 12, 6, 12).Gap(8).
			AlignItems(mygo.Center).Justify(mygo.SpaceBetween).Children(func() {
			segments(c, t, "Edge style", &g.edgeOverride, "Auto", "Smooth", "Ortho", "Step", "Linear")
			segments(c, t, "Preview scale", &g.scale, "Fit", "100%")
		})
	})
	return headerHeight
}

func (g *gallery) canvas(c *mygo.Context, t *token.Theme, width, height float32, editor mygo.Element) {
	innerWidth := max(1, width-2*canvasPadding)
	innerHeight := max(1, height-2*canvasPadding)
	canvas := mygo.ScrollBoth(c).Size(width, height).Role(mygo.RoleScroll).Label("Diagram canvas")
	if g.scale == 1 && g.parsed != nil {
		theme.ApplyFocusRing(canvas.Focusable(), t, false)
	}
	canvas.Children(func() {
		mygo.Column(c).MinWidth(width).MinHeight(height).Padding(canvasPadding).Center().Children(func() {
			switch {
			case g.parseError != nil:
				editor.ErrorMessage(diagnostic(c, t, g.parseError, min(400, innerWidth)))
			case g.parsed == nil:
				mygo.Text(c, "Enter Mermaid source to preview a diagram.").MaxWidth(innerWidth).
					TextColor(theme.Color(t.Colors.Muted)).Role(mygo.RoleStatus)
			default:
				props := ui.DiagramProps{}
				if g.layout == 1 {
					props.LayoutWidth = float64(min(compactWidth, innerWidth))
				}
				diagram := ui.Diagram(c, g.parsed, props).Shrink(0)
				if g.scale == 0 {
					diagram.MaxWidth(innerWidth).MaxHeight(innerHeight)
				}
			}
		})
	})
}

func diagnostic(c *mygo.Context, t *token.Theme, err error, width float32) mygo.Element {
	heading, message := "Preview unavailable", err.Error()
	var issue *pele.Error
	if errors.As(err, &issue) {
		message = issue.Message
		if issue.Line > 0 {
			heading = fmt.Sprintf("Line %d", issue.Line)
			if issue.Column > 0 {
				heading += fmt.Sprintf(", column %d", issue.Column)
			}
		}
	}
	return mygo.Column(c).Width(width).Padding(12).Gap(6).Radius(t.Metrics.Radius).
		Background(theme.Color(t.Colors.Surface)).Border(1, theme.Color(t.FocusRing.InvalidColor)).
		Role(mygo.RoleAlert).Label(heading).Description(message).Children(func() {
		mygo.Text(c, heading).Bold().TextColor(theme.Color(t.FocusRing.InvalidColor)).AccessHidden(true)
		mygo.Text(c, message).AccessHidden(true)
	})
}

func button(c *mygo.Context, t *token.Theme, label string) mygo.Element {
	b := mygo.ButtonBase(c).Role(mygo.RoleButton).Label(label).Height(30).PaddingX(9).
		Radius(t.Metrics.Radius).Cursor(mygo.CursorPointer).Background(theme.Color(t.Colors.SurfaceAlt))
	if b.Pressed() {
		b.Background(theme.Color(t.Controls.SurfacePressed))
	} else if b.Hovered() {
		b.Background(theme.Color(t.Controls.SurfaceHover))
	}
	return theme.ApplyFocusRing(b, t, false)
}

func segments(c *mygo.Context, t *token.Theme, label string, selected *int, names ...string) {
	control := mygo.SegmentedBase(c.Key(label), selected, len(names))
	control.Track.Label(label).Shrink(0).Gap(2).Padding(2).Radius(t.Metrics.Radius).
		Background(theme.Color(t.Colors.SurfaceAlt)).Children(func() {
		for i, name := range names {
			segment := control.Segment(i).Label(name).Height(25).PaddingX(7).Radius(t.Metrics.Radius).
				Cursor(mygo.CursorPointer)
			fill := t.Colors.Muted
			if *selected == i || segment.Hovered() {
				segment.Background(theme.Color(t.Colors.Background))
				fill = t.Colors.Foreground
			}
			theme.ApplyFocusRing(segment, t, false).Children(func() {
				mygo.Text(c, name).FontSize(12).SingleLine().TextColor(theme.Color(fill)).AccessHidden(true)
			})
		}
	})
}
