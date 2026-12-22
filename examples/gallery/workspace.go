package main

import (
	"errors"
	"fmt"

	s "github.com/egoist/mygo/style"
	mygo "github.com/egoist/mygo/ui"
	"github.com/imuxin/pele-go"
	"github.com/imuxin/pele-go/theme"
	"github.com/imuxin/pele-go/ui"
)

const (
	navigationWidth        = 224
	canvasPadding          = 18
	compactWidth           = 380
	previewWideHeaderWidth = 600
	previewSubHeaderHeight = 36
)

var (
	heading    = s.Of(s.FontWeight(s.Bold), s.SingleLine(true), s.Grow(1), s.MinWidth(0))
	panelBar   = s.Of(s.Width(s.Fill), s.Height(panelHeaderHeight), s.NoShrink(true), s.PaddingX(12), s.Gap(8), s.Align(s.Center), s.Background(s.Palette.Surface))
	fieldStyle = s.Of(s.Width(s.Fill), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(.65)), s.CaretColor(s.Palette.Text), s.SelectionColor(s.Palette.Selection))
)

func (g *gallery) toolbar(size mygo.Reader[mygo.Size]) {
	mygo.Row().Style(s.Width(s.Fill), s.Height(toolbarHeight), s.NoShrink(true), s.PaddingX(14), s.Gap(12), s.Align(s.Center), s.Background(s.Palette.Background)).
		Role(mygo.RoleToolbar).Label("Gallery controls").Children(func() {
		mygo.Text("Mermaid Gallery").Style(heading, s.FontSize(17)).Role(mygo.RoleHeading).Level(1)
		button("Find sample").Style(s.Gap(8)).KeyShortcuts(mygo.Cmd, mygo.KeyK).Expanded(g.jump).OnClick(g.toggleJump).Children(func() {
			mygo.Text("Find sample").Style(s.SingleLine(true)).AccessHidden(true)
			mygo.Text(mygo.ShortcutText(mygo.Cmd, mygo.KeyK)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted)).AccessHidden(true).Hidden(func() bool { return size.Get().Width < 600 })
		})
		segments("Theme", g.themeGroup, "Pele", "Agy")
		g.themeSwitch()
	})
}

func (g *gallery) themeSwitch() {
	get := theme.Bound()
	mygo.SwitchBase(g.dark).Label("Dark mode").BaseStyle(s.Direction(s.Horizontal), s.Height(30), s.NoShrink(true), s.Gap(6), s.Align(s.Center), s.Cursor(s.CursorPointer)).
		Style(s.Radius(func() float32 { return get().Metrics.Radius })).
		OnChange(func() {
			if g.setNativeTheme != nil {
				g.setNativeTheme(g.dark.Peek())
			}
		}).
		Children(func() {
			mygo.Row().Style(s.Width(28), s.Height(16), s.NoShrink(true), s.PaddingX(2), s.Align(s.Center), s.Radius(8), s.BorderWidth(1),
				s.Background(func() s.Color { return theme.Color(get().Colors.SurfaceAlt) }), s.BorderColor(s.Palette.Border),
				s.When(g.dark, s.Background(s.Palette.Accent), s.BorderColor(s.Palette.Accent))).Children(func() {
				mygo.Box().Style(s.Width(10), s.Height(10), s.Radius(5), s.Background(s.Palette.TextMuted),
					s.When(g.dark, s.X(12), s.Background(s.Palette.AccentText)), mygo.Animate(&mygo.Transition{Animation: mygo.Snappy, Pose: true}))
			})
			mygo.Text("Dark mode").Style(s.FontSize(13), s.SingleLine(true)).AccessHidden(true)
		})
}

type workspaceSize struct {
	sourceWidth, sourceHeight, previewWidth, previewHeight float32
	sidebar, stacked                                       bool
}

func workspaceLayout(size mygo.Size) workspaceSize {
	w, h := size.Width, max(1, size.Height-toolbarHeight-divider)
	dims := workspaceSize{sourceWidth: w, sourceHeight: h, previewWidth: w, previewHeight: h, sidebar: w >= 960, stacked: w < 680}
	if dims.stacked {
		dims.sourceHeight = min(220, h*.39)
		dims.previewHeight = max(1, h-dims.sourceHeight-divider)
	} else {
		if dims.sidebar {
			w -= navigationWidth + divider
		}
		dims.sourceWidth = min(370, w*.38)
		dims.previewWidth = max(1, w-dims.sourceWidth-divider)
	}
	return dims
}

func (g *gallery) workspace(size mygo.Reader[mygo.Size]) {
	dims := mygo.NewMemo(func() workspaceSize { return workspaceLayout(size.Get()) })
	mygo.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(divider), s.When(func() bool { return dims.Get().stacked }, s.Direction(s.Vertical))).Children(func() {
		mygo.Show(func() bool { return dims.Get().sidebar }, g.navigation)
		editor := g.sourcePane(dims)
		g.previewPane(dims, editor)
	})
}

func (g *gallery) sourcePane(dims *mygo.Memo[workspaceSize]) mygo.Element {
	get := theme.Bound()
	var editor mygo.Element
	mygo.Column().Key("source").Role(mygo.RoleRegion).Label("Editor").Style(
		s.Width(func() s.Length { return s.Px(dims.Get().sourceWidth) }), s.Height(func() s.Length { return s.Px(dims.Get().sourceHeight) }),
		s.Background(s.Palette.Surface), s.Padding(0, 12, 12, 12)).Children(func() {
		mygo.Row().Style(panelBar, s.PaddingX(0)).Children(func() {
			mygo.Text(func() string { return samples[g.current.Get()].name }).Style(heading).Role(mygo.RoleHeading).Level(2)
			button("Reset source").Disabled(func() bool { return g.source.Get() == samples[g.current.Get()].source }).
				OnClick(func() { g.source.Set(samples[g.current.Peek()].source) }).
				Children(func() { mygo.Text("Reset").AccessHidden(true) })
		})
		invalid := func() bool { return g.parsed.Get().err != nil }
		editor = mygo.TextAreaBase(g.source).Label("Mermaid source").Invalid(invalid).
			Style(fieldStyle, s.Grow(1), s.MinHeight(0), s.Font("monospace"), s.FontSize(13), s.Padding(10, 8), s.Radius(func() float32 { return get().Metrics.Radius }))
		mygo.Watch(func() s.Color {
			if invalid() {
				return theme.Color(get().FocusRing.InvalidColor)
			}
			return s.Palette.Focus
		}, func(color, _ s.Color) { editor.FocusRingColor(color) })
	})
	return editor
}

func (g *gallery) previewPane(dims *mygo.Memo[workspaceSize], editor mygo.Element) {
	width := func() float32 { return dims.Get().previewWidth }
	narrow := func() bool { return width() < previewWideHeaderWidth }
	mygo.Column().Key("preview").Role(mygo.RoleRegion).Label("Preview").Style(
		s.Width(func() s.Length { return s.Px(width()) }), s.Height(func() s.Length { return s.Px(dims.Get().previewHeight) }), s.Background(s.Palette.Background)).
		Children(func() {
			g.previewHeader(narrow)
			g.canvas(dims, editor)
		})
}

// Keep every segment and its keyboard focus across the breakpoint.
func (g *gallery) previewHeader(narrow func() bool) {
	mygo.Row().Style(panelBar,
		s.When(narrow, s.Direction(s.Vertical), s.Height(panelHeaderHeight+previewSubHeaderHeight), s.Gap(0), s.Align(s.Stretch)),
	).Children(func() {
		mygo.Row().Style(s.Grow(1), s.MinWidth(0), s.Height(panelHeaderHeight), s.Align(s.Center), s.Gap(8)).Children(func() {
			mygo.Text("Preview").Style(heading).Role(mygo.RoleHeading).Level(2)
			segments("Diagram layout", g.layout, "Natural", "Compact")
		})
		mygo.Row().Style(s.NoShrink(true), s.Align(s.Center), s.Gap(8),
			s.When(narrow, s.Height(previewSubHeaderHeight), s.PaddingBottom(6), s.Justify(s.SpaceBetween)),
		).Children(func() {
			segments("Edge style", g.edgeOverride, "Auto", "Smooth", "Ortho", "Step", "Linear")
			segments("Preview scale", g.scale, "Fit", "100%")
		})
	})
}

func (g *gallery) canvas(dims *mygo.Memo[workspaceSize], editor mygo.Element) {
	inner := mygo.NewMemo(func() mygo.Size {
		d := dims.Get()
		h := d.previewHeight - panelHeaderHeight
		if d.previewWidth < previewWideHeaderWidth {
			h -= previewSubHeaderHeight
		}
		return mygo.Size{Width: max(1, d.previewWidth-2*canvasPadding), Height: max(1, h-2*canvasPadding)}
	})
	canvas := mygo.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.ScrollBoth)).Label("Diagram canvas")
	mygo.Watch(func() bool { return g.scale.Get() == 1 && g.parsed.Get().diagram != nil }, func(full, _ bool) { canvas.TabStop(full) })
	canvas.Children(func() {
		mygo.Column().Style(s.MinWidth(func() s.Length { return s.Px(inner.Get().Width + 2*canvasPadding) }),
			s.MinHeight(func() s.Length { return s.Px(inner.Get().Height + 2*canvasPadding) }),
			s.Padding(canvasPadding), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			mygo.Show(func() bool { return g.parsed.Get().diagram != nil }, func() {
				ui.DiagramFunc(func() (*pele.Diagram, ui.DiagramProps) {
					var opt ui.DiagramProps
					if g.layout.Get() == 1 {
						opt.LayoutWidth = float64(min(compactWidth, inner.Get().Width))
					}
					return g.parsed.Get().diagram, opt
				}).Style(s.NoShrink(true), s.Dynamic(func() s.Attr {
					if g.scale.Get() != 0 {
						return s.Attr{}
					}
					box := inner.Get()
					return s.Of(s.MaxWidth(box.Width), s.MaxHeight(box.Height))
				}))
			}, func() {
				mygo.DynamicOn(func() error { return g.parsed.Get().err }, func(err error) {
					if err == nil {
						mygo.Text("Enter Mermaid source to preview a diagram.").Style(s.MaxWidth(func() s.Length { return s.Px(inner.Get().Width) }), s.TextColor(s.Palette.TextMuted)).Role(mygo.RoleStatus)
						return
					}
					editor.ErrorMessage(diagnostic(err, func() s.Length { return s.Px(min(400, inner.Get().Width)) }))
				})
			})
		})
	})
}

func diagnostic(err error, width func() s.Length) mygo.Element {
	title, message := "Preview unavailable", err.Error()
	var issue *pele.Error
	if errors.As(err, &issue) {
		message = issue.Message
		if issue.Line > 0 {
			title = fmt.Sprintf("Line %d", issue.Line)
			if issue.Column > 0 {
				title += fmt.Sprintf(", column %d", issue.Column)
			}
		}
	}
	get := theme.Bound()
	ink := func() s.Color { return theme.Color(get().FocusRing.InvalidColor) }
	return mygo.Column().Style(s.Width(width), s.Padding(12), s.Gap(6), s.Radius(func() float32 { return get().Metrics.Radius }),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(ink)).Role(mygo.RoleAlert).Label(title).Description(message).Children(func() {
		mygo.Text(title).Style(s.FontWeight(s.Bold), s.TextColor(ink)).AccessHidden(true)
		mygo.Text(message).AccessHidden(true)
	})
}

func button(label string) mygo.Element {
	get := theme.Bound()
	return mygo.ButtonBase().Label(label).BaseStyle(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Height(30), s.NoShrink(true), s.PaddingX(9), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)), s.Pressed(s.Background(s.Palette.SurfacePressed))).
		Style(s.Radius(func() float32 { return get().Metrics.Radius }), s.Background(func() s.Color { return theme.Color(get().Colors.SurfaceAlt) }))
}

func segments(label string, selected *mygo.Signal[int], names ...string) {
	get := theme.Bound()
	radius := func() float32 { return get().Metrics.Radius }
	control := mygo.SegmentedBase(selected)
	control.Group.Label(label).Style(s.Direction(s.Horizontal), s.NoShrink(true), s.Gap(2), s.Padding(2), s.Radius(radius),
		s.Background(func() s.Color { return theme.Color(get().Colors.SurfaceAlt) })).Children(func() {
		for _, name := range names {
			control.Segment().Label(name).Style(s.Height(25), s.PaddingX(7), s.Align(s.Center), s.Justify(s.Center), s.Radius(radius), s.Cursor(s.CursorPointer),
				s.TextColor(s.Palette.TextMuted), s.Hover(s.Background(s.Palette.Background), s.TextColor(s.Palette.Text)), s.Checked(s.Background(s.Palette.Background), s.TextColor(s.Palette.Text))).
				Children(func() { mygo.Text(name).Style(s.FontSize(12), s.SingleLine(true)).AccessHidden(true) })
		}
	})
}
