package main

import (
	"slices"

	s "github.com/egoist/mygo/style"
	mygo "github.com/egoist/mygo/ui"
	"github.com/imuxin/pele-go/theme"
)

func (g *gallery) navigation() {
	mygo.Column().Key("samples").Style(s.Width(navigationWidth), s.Height(s.Fill), s.Padding(10), s.Gap(8), s.Background(s.Palette.Surface)).Role(mygo.RoleNavigation).Label("Diagram samples").Children(func() {
		matches := mygo.NewMemoFunc(func() []int { return matchingSamples(g.filter.Get()) }, slices.Equal)
		field := mygo.TextInputBase(g.filter).OnSubmit(func() {
			if hits := matches.Peek(); len(hits) > 0 {
				g.current.Set(hits[0])
			}
		})
		searchField(field, "Filter samples")
		mygo.Show(func() bool { return len(matches.Get()) == 0 }, noMatches)
		list := mygo.List(matches.Get, func(i int) int { return i }, func(i int, row mygo.ListRow) {
			mygo.Column().Style(s.Padding(4, 7)).Children(func() { sampleText(samples[i], row.Selected) })
		}).Select(g.current).KeepAccent().RowLabel(func(i int) string { return samples[i].name }).Label("Samples").
			Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(2))
		type position struct {
			index  int
			filter string
		}
		mygo.Watch(func() position { return position{slices.Index(matches.Get(), g.current.Get()), g.filter.Get()} }, func(now, prev position) {
			if now.filter != prev.filter {
				list.ScrollTo(max(0, now.index), s.Start)
			} else if now.index >= 0 {
				list.ScrollTo(now.index, 0)
			}
		})
	})
}

func (g *gallery) quickJump() {
	get := theme.Bound()
	mygo.DialogBase(g.jump, func(backdrop, panel mygo.Element) {
		backdrop.Style(s.Background(s.RGBA(0, 0, 0, .36)))
		panel.Style(s.Width(460), s.Height(440), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(94)), s.Padding(12), s.Gap(8),
			s.Radius(func() float32 { return get().Metrics.Radius + 4 }), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Overflow(s.Clip)).Label("Jump to sample")
		mygo.Text("Jump to sample").Style(s.FontWeight(s.Bold)).Role(mygo.RoleHeading).Level(2)
		combo := mygo.ComboboxBase(mygo.NewSignal(""))
		searchField(combo.Input.AutoComplete(mygo.AutoCompleteList), "Search samples").AutoFocus()
		combo.Inline(func(panel mygo.Element) {
			panel.Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Scroll), s.Padding(2), s.Gap(2)).Label("Search results")
			mygo.For(func() []int { return matchingSamples(combo.Filter()) }, func(i int) string { return samples[i].kind }, func(i int) {
				sample := samples[i]
				name := sample.name + " · " + sample.title
				combo.Item(name).Label(name).Style(s.Width(s.Fill), s.NoShrink(true), s.Justify(s.Start), s.Padding(4, 7),
					s.Radius(func() float32 { return get().Metrics.Radius }), s.Cursor(s.CursorPointer), s.Checked(s.Background(s.Palette.SurfaceHover))).
					OnClick(func() { g.current.Set(i); g.jump.Set(false) }).
					Children(func() { mygo.Column().Style(s.MinWidth(0)).Children(func() { sampleText(sample, nil) }) })
			})
			combo.Empty(noMatches)
		})
	})
}

func searchField(input *mygo.TextInputElement, label string) mygo.Element {
	get := theme.Bound()
	return input.Placeholder(label).Label(label).Style(fieldStyle, s.Height(34), s.NoShrink(true), s.PaddingX(8), s.Radius(func() float32 { return get().Metrics.Radius }))
}

func sampleText(sample sample, selected func() bool) {
	mygo.Text(sample.name).Style(s.SingleLine(true), s.FontSize(13), s.FontWeight(s.Bold))
	subtitle := mygo.Text(sample.title).Style(s.SingleLine(true), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	if selected != nil {
		subtitle.Style(s.When(selected, s.TextColor(s.Palette.AccentText)))
	}
}

func noMatches() {
	mygo.Text("No matching samples").Role(mygo.RoleStatus).Style(s.Padding(7), s.TextColor(s.Palette.TextMuted))
}
