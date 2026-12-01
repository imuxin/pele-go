package timeline

import (
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func TestTimelineGroupsAndContinuation(t *testing.T) {
	m := parseTimeline(t, `---
title: Front matter
---
timeline LR
  title
  accTitle: Release dates
  accDescr {
    First line
    Second line
  }title Releases
  Before ;one; : [example](https://example.com)
  section Alpha<br/>phase
        : still early
  P1 : First<br />line : second:part
     : continued #tag;
  P2
  section Empty
  section Alpha<br/>phase
  P3 : last
`)
	if m.title != "Releases" || m.accTitle != "Release dates" || m.description != "First line\nSecond line" || m.vertical {
		t.Fatalf("metadata = %+v", m)
	}
	want := []period{
		{text: "Before ;one; ", section: -1, events: []string{"[example](https://example.com)", "still early"}},
		{text: "P1 ", section: 0, events: []string{"First<br />line ", "second:part", "continued #tag;"}},
		{text: "P2", section: 0},
		{text: "P3 ", section: 2, events: []string{"last"}},
	}
	if !reflect.DeepEqual(m.periods, want) || !slices.Equal(m.sections, []string{"Alpha<br/>phase", "Empty", "Alpha<br/>phase"}) {
		t.Fatalf("periods = %#v, sections = %v", m.periods, m.sections)
	}
	d := drawTimeline(t, m, scene.Options{})
	groups := elements(d, "pele-cluster pele-section")
	periods := elements(d, "pele-node pele-period")
	events := elements(d, "pele-node pele-event")
	if len(groups) != 3 || len(periods) != 4 || len(events) != 6 || len(elements(d, "pele-dot")) != 4 {
		t.Fatalf("shape counts = %d groups, %d periods, %d events", len(groups), len(periods), len(events))
	}
	if groups[0].X != periods[1].X || groups[0].X+groups[0].W != periods[2].X+periods[2].W ||
		groups[1].X <= periods[2].X || groups[2].X != periods[3].X || periods[0].Style.Fill != "muted" ||
		periods[1].Style.Fill != groups[0].Style.Fill || periods[3].Style.Fill == periods[1].Style.Fill {
		t.Fatalf("group spans and styles do not match their periods: %+v %+v", groups, periods)
	}
	if events[0].X != periods[0].X || events[1].X != periods[0].X || events[0].Y <= periods[0].Y+periods[0].H ||
		events[1].Y <= events[0].Y+events[0].H || events[2].X != periods[1].X || events[2].H <= events[3].H {
		t.Fatalf("events were not stacked under their respective period: %+v", events)
	}
	text := elements(d, "pele-event-label")
	if text[2].Text != "First\nline" || d.Title != "Release dates" || d.Description != m.description {
		t.Fatalf("multiline text or accessibility metadata missing: %+v", text)
	}
}

func TestTimelineVerticalAlignmentAndResponsiveLayout(t *testing.T) {
	const body = `
  title Launch
  Very<br>tall<br>period : Short : next
  Short period : First<br/>second<br />third<br>fourth
  No events
`
	m, explicit := parseTimeline(t, "timeline"+body), parseTimeline(t, "timeline TD"+body)
	wide := drawTimeline(t, m, scene.Options{})
	opts := scene.Options{MaxWidth: 320}
	d := drawTimeline(t, m, opts)
	if d.Width > opts.MaxWidth || d.Width >= wide.Width || wide.Height >= d.Height || !reflect.DeepEqual(d, drawTimeline(t, explicit, opts)) {
		t.Fatalf("responsive timeline layout differs from TD or failed to fit: %gx%g and %gx%g", wide.Width, wide.Height, d.Width, d.Height)
	}
	periods, events := elements(d, "pele-node pele-period"), elements(d, "pele-node pele-event")
	axis := elements(d, "pele-axis")[0]
	if axis.Points[0].X != axis.Points[1].X || axis.Points[0].Y >= axis.Points[1].Y {
		t.Fatalf("misdirected vertical axis: %v", axis.Points)
	}
	for i, pair := range [][2]scene.Element{{periods[0], events[0]}, {periods[1], events[2]}} {
		p, e := pair[0], pair[1]
		if p.X+p.W >= e.X || p.Y+p.H/2 != e.Y+e.H/2 || periods[i+1].Y <= max(p.Y+p.H, e.Y+e.H) {
			t.Fatalf("vertical period %d is not aligned to its first event: %+v %+v", i, p, e)
		}
	}
}

func TestTimelineSyntaxAndColors(t *testing.T) {
	for _, tc := range []struct {
		body, code string
		line, col  int
	}{
		{"  : orphan", syntax.CodeSemantic, 6, 3},
		{"  年代 :event", syntax.CodeSyntax, 6, 6},
		{"  Timeline of things : event", syntax.CodeSyntax, 6, 3},
		{"  accDescr {\n  never closed", syntax.CodeSyntax, 6, 3},
		{"  section One\n  A :%% invalid", syntax.CodeSyntax, 7, 5},
	} {
		t.Run(tc.body, func(t *testing.T) {
			in, err := syntax.Prepare("---\ntitle: metadata\n---\ntimeline\n%% removed\n"+tc.body, 0, 0, nil)
			if err != nil {
				t.Fatal(err)
			}
			_, err = Parse(in)
			var at *syntax.Error
			if !errors.As(err, &at) || at.Code != tc.code || at.Line != tc.line || at.Column != tc.col || !strings.HasSuffix(at.Snippet, "^") {
				t.Fatalf("diagnostic = %+v, want %s at %d:%d", err, tc.code, tc.line, tc.col)
			}
		})
	}
	const source = "timeline\n  title\u00a0Kept\n  A%% label : #35;1 &amp; <b>bold</b>\n  B : literal\n"
	d := drawTimeline(t, parseTimeline(t, source), scene.Options{})
	periods := elements(d, "pele-node pele-period")
	if d.Title != "Kept" || periods[0].Style.ID != "A%% label" || periods[0].Style.Fill == periods[1].Style.Fill {
		t.Fatalf("wrong timeline labels or colors: %+v", periods)
	}
	one := drawTimeline(t, parseTimeline(t, `%%{init: {"timeline":{"disableMulticolor":true},"themeVariables":{"cScale0":"#123456"}}}%%`+"\n"+source), scene.Options{})
	for _, p := range elements(one, "pele-node pele-period") {
		if p.Style.Fill != "#123456" {
			t.Fatalf("palette and disableMulticolor were not applied: %+v", p)
		}
	}
	light := drawTimeline(t, parseTimeline(t, "---\nconfig:\n  themeVariables:\n    cScale0: '#ffeb3b'\n---\ntimeline\nsection Warm\nA : before"), scene.Options{})
	if elements(light, "pele-period-label")[0].Style.Fill != "#1f1f1f" || elements(light, "pele-section-label")[0].Style.Fill != "#1f1f1f" {
		t.Fatal("a light series color should use dark text on the period and section")
	}
	svg, err := scene.SVG(d, scene.SVGOptions{Type: "timeline"})
	if err != nil || !strings.Contains(svg, "#1 &amp; &lt;b&gt;bold&lt;/b&gt;") {
		t.Fatalf("event text did not render literally: %v", err)
	}
	for _, src := range []string{"timeline", "timeline TD", "timeline title Only", "timeline TD\nsection S\nsection T"} {
		d := drawTimeline(t, parseTimeline(t, src), scene.Options{})
		if len(elements(d, "pele-axis")) != 0 {
			t.Errorf("period-free timeline %q drew an axis", src)
		}
	}
}

func TestTimelineLongEventWrap(t *testing.T) {
	word := strings.Repeat("界", 70) + "#35;" + strings.Repeat("x", 100)
	m := parseTimeline(t, "timeline\n  2024 : "+word)
	d := drawTimeline(t, m, scene.Options{})
	box := elements(d, "pele-node pele-event")[0]
	text := elements(d, "pele-event-label")[0]
	rows := strings.Split(text.Text, "\n")
	if len(rows) < 2 || strings.Join(rows, "") != word || box.W > 216+2*boxInset {
		t.Fatalf("long event lost text or grew its column: width %g, rows %v", box.W, rows)
	}
	measure := scene.Options{FontSize: text.Size}
	for _, row := range rows {
		if measure.Measure(row) > box.W-2*boxInset+1e-6 {
			t.Fatalf("row %q is wider than the card's text area", row)
		}
	}
}

func TestTimelineConcurrentLayouts(t *testing.T) {
	m := parseTimeline(t, "timeline\nsection Phase\nA : first<br>second\nB : "+strings.Repeat("界", 70)+"\nC : final")
	for i, opts := range []scene.Options{
		{}, {FontSize: 19, MaxWidth: 320, Padding: 12, Measurer: func(s string, size float64) float64 { return float64(utf8.RuneCountInString(s)) * size }},
		{FontSize: math.Inf(1), Padding: math.NaN(), Measurer: func(string, float64) float64 { return math.Inf(1) }},
	} {
		want := drawTimeline(t, m, opts)
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			for n := 0; n < 4; n++ {
				got := drawTimeline(t, m, opts)
				if !reflect.DeepEqual(got, want) {
					t.Fatal("layout changed across repeated calls")
				}
			}
		})
	}
}

func TestDocumentationCorpus(t *testing.T) {
	data, err := os.ReadFile("../../compat/testdata/corpus/timeline-docs.json")
	if err != nil {
		t.Fatal(err)
	}
	var sources []string
	counts := [][3]int{{4, 5, 0}, {4, 5, 0}, {5, 5, 2}, {4, 6, 2}, {4, 10, 2}, {4, 8, 2}, {4, 5, 0}, {4, 5, 0}, {7, 8, 0}, {7, 8, 0}, {7, 8, 0}, {7, 8, 0}, {7, 8, 0}, {7, 8, 0}}
	if err := json.Unmarshal(data, &sources); err != nil || len(sources) != len(counts) {
		t.Fatalf("timeline corpus has %d cases: %v", len(sources), err)
	}
	for i, source := range sources {
		t.Run(fmt.Sprint(i+1), func(t *testing.T) {
			m := parseTimeline(t, source)
			wide := drawTimeline(t, m, scene.Options{})
			for _, width := range []float64{0, 320, 500} {
				d := drawTimeline(t, m, scene.Options{MaxWidth: width})
				got := [3]int{len(elements(d, "pele-node pele-period")), len(elements(d, "pele-node pele-event")), len(elements(d, "pele-cluster pele-section"))}
				if got != counts[i] || d.Width > wide.Width || width > 0 && d.Width > width {
					t.Fatalf("MaxWidth %g drew width %g and counts %v, want counts %v", width, d.Width, got, counts[i])
				}
				svg, err := scene.SVG(d, scene.SVGOptions{Type: "timeline"})
				var root struct{ XMLName xml.Name }
				if err != nil || xml.Unmarshal([]byte(svg), &root) != nil || root.XMLName.Local != "svg" {
					t.Fatalf("width %g: invalid SVG: %v", width, err)
				}
			}
		})
	}
}

func parseTimeline(t *testing.T, source string) timeline {
	t.Helper()
	in, err := syntax.Prepare(source, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	return m.(timeline)
}

func drawTimeline(t *testing.T, m timeline, opts scene.Options) scene.Drawing {
	t.Helper()
	d, err := m.Layout(opts)
	if err != nil {
		t.Fatal(err)
	}
	if !(d.Width > 0 && d.Height > 0) || math.IsInf(d.Width, 0) || math.IsInf(d.Height, 0) {
		t.Fatalf("invalid dimensions: %g x %g", d.Width, d.Height)
	}
	for _, e := range d.Elements {
		if e.Kind == "rect" && !(e.X >= 0 && e.Y >= 0 && e.X+e.W <= d.Width && e.Y+e.H <= d.Height) {
			t.Fatalf("box outside drawing: %+v", e)
		}
		for _, p := range e.Points {
			if !(p.X >= 0 && p.Y >= 0 && p.X <= d.Width && p.Y <= d.Height) {
				t.Fatalf("route outside drawing: %+v", p)
			}
		}
	}
	return d
}

func elements(d scene.Drawing, class string) []scene.Element {
	var out []scene.Element
	for _, e := range d.Elements {
		if e.Style.Class == class {
			out = append(out, e)
		}
	}
	return out
}
