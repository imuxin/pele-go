package main

import (
	"slices"

	mygo "github.com/egoist/mygo/ui"
	"github.com/imuxin/pele-go/theme"
	"github.com/imuxin/pele-go/token"
)

type navigationKey struct{}

type navigationState struct {
	query string
	row   int
	list  mygo.ListState
}

func (g *gallery) navigation(c *mygo.Context, t *token.Theme, height float32) {
	pane := mygo.Column(c.Key("samples")).Size(navigationWidth, height).Padding(10).Gap(8).
		Background(theme.Color(t.Colors.Surface)).Role(mygo.RoleNavigation).Label("Diagram samples")
	nav := mygo.Local(pane, navigationKey{}, func() navigationState { return navigationState{row: -1} })
	pane.Children(func() {
		filter := searchField(c, t, &nav.query, "Filter samples")
		changed := filter.Changed()
		matches := matchingSamples(nav.query)
		if len(matches) == 0 {
			noMatches(c, t)
			return
		}
		if filter.Submitted() {
			g.current = matches[0]
		}
		nav.list.Selected = &nav.row
		nav.list.Key = func(row int) any { return samples[matches[row]].kind }
		nav.list.Label = func(row int) string { return samples[matches[row]].name }
		row := slices.Index(matches, g.current)
		if changed || row != nav.row {
			nav.list.Choose(row)
			if changed {
				nav.list.ScrollTo(max(0, row), mygo.Start)
			} else if row >= 0 {
				nav.list.ScrollIntoView(row)
			}
		}
		list := mygo.List(c, &nav.list, len(matches), func(row int) {
			mygo.Column(c).Padding(4, 7).Children(func() {
				fill := t.Colors.Muted
				if row == nav.row {
					fill = t.Controls.AccentText
				}
				sampleText(c, samples[matches[row]], fill)
			})
		}).Label("Samples").Grow(1).MinHeight(0).Gap(2)
		theme.ApplyFocusRing(list, t, false)
		if list.Changed() && nav.row >= 0 && nav.row < len(matches) {
			g.current = matches[nav.row]
		}
	})
}

type jumpKey struct{}

type jumpState struct {
	open, reveal bool
	fromEditor   bool
	query        string
	cursor       int
}

func (j *jumpState) toggle(fromEditor bool) {
	if j.open {
		j.open = false
		return
	}
	*j = jumpState{open: true, fromEditor: fromEditor}
}

func (j *jumpState) takeEditorFocus() bool {
	if j.open || !j.fromEditor {
		return false
	}
	j.fromEditor = false
	return true
}

func (g *gallery) quickJump(c *mygo.Context, t *token.Theme, jump *jumpState, width, height float32) {
	if !jump.open {
		return
	}
	choose := func(index int) { g.current, jump.open = index, false }
	mygo.DialogBase(c, &jump.open, func(backdrop, panel mygo.Element) {
		backdrop.Background(mygo.RGBA(0, 0, 0, .36))
		panel.Size(min(460, width-32), min(440, height-32)).Padding(12).Gap(8).Radius(t.Metrics.Radius+4).
			Background(theme.Color(t.Colors.Background)).Border(1, theme.Color(t.Colors.Border)).Clip().Label("Jump to sample")
		mygo.Text(c, "Jump to sample").Bold().Role(mygo.RoleHeading).Level(2)
		field := searchField(c, t, &jump.query, "Search samples").Role(mygo.RoleComboBox).
			AutoComplete(mygo.AutoCompleteList).AutoFocus()
		field.OnTextKey(func(k mygo.TextKey) bool {
			if k.Mods != 0 {
				return false
			}
			matches := matchingSamples(k.Text())
			switch k.Key {
			case mygo.KeyDown:
				jump.cursor = min(jump.cursor+1, max(0, len(matches)-1))
			case mygo.KeyUp:
				jump.cursor = max(jump.cursor-1, 0)
			case mygo.KeyEnter:
				if len(matches) != 0 {
					choose(matches[min(jump.cursor, len(matches)-1)])
				}
				return true
			default:
				return false
			}
			jump.reveal = true
			return true
		})
		if field.Changed() {
			jump.cursor, jump.reveal = 0, true
		}
		matches := matchingSamples(jump.query)
		if len(matches) == 0 {
			noMatches(c, t)
			return
		}
		results := mygo.Scroll(c).FillWidth().Grow(1).MinHeight(0).Padding(2).Gap(2).
			Role(mygo.RoleListBox).Label("Search results").FocusGroup(mygo.Vertical)
		field.Expanded(true).Controls(results)
		results.Children(func() {
			for i, index := range matches {
				s := samples[index]
				active := i == jump.cursor
				item := mygo.ButtonBase(c.Key(s.kind)).FillWidth().Justify(mygo.Start).Padding(4, 7).
					Radius(t.Metrics.Radius).Cursor(mygo.CursorPointer).Role(mygo.RoleOption).
					Label(s.name+" · "+s.title).Checked(active).PositionInSet(i+1, len(matches))
				if active || item.Hovered() {
					item.Background(theme.Color(t.Controls.SurfaceHover))
				}
				theme.ApplyFocusRing(item, t, false).Children(func() {
					mygo.Column(c).MinWidth(0).Children(func() { sampleText(c, s, t.Colors.Muted) })
				})
				if active {
					field.ActiveDescendant(item)
					if jump.reveal {
						item.ScrollIntoView()
					}
				}
				if item.Clicked() {
					choose(index)
				}
			}
		})
		jump.reveal = false
	})
	if !jump.open && jump.fromEditor {
		c.Invalidate()
	}
}

func searchField(c *mygo.Context, t *token.Theme, value *string, label string) mygo.Element {
	input := mygo.TextInputBase(c, value).Label(label).Placeholder(label).FillWidth().Height(34).Shrink(0).
		PaddingX(8).Radius(t.Metrics.Radius).Background(theme.Color(t.Colors.Background)).
		Border(1, theme.Color(t.Colors.Border.Alpha(.65))).SelectionColor(theme.Color(t.Controls.Selection))
	return theme.ApplyFocusRing(input, t, false)
}

func sampleText(c *mygo.Context, s sample, subtitle token.Color) {
	mygo.Text(c, s.name).SingleLine().FontSize(13).Bold()
	mygo.Text(c, s.title).SingleLine().FontSize(12).TextColor(theme.Color(subtitle))
}

func noMatches(c *mygo.Context, t *token.Theme) {
	mygo.Text(c, "No matching samples").Role(mygo.RoleStatus).Padding(7).TextColor(theme.Color(t.Colors.Muted))
}
