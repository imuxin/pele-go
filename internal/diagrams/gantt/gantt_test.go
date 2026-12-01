package gantt

import (
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/imuxin/pele-go/internal/syntax"
	"github.com/imuxin/pele-go/scene"
)

func readChart(t *testing.T, text string) chart {
	t.Helper()
	in, err := syntax.Prepare(text, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	m, err := Parse(in)
	if err != nil {
		t.Fatal(err)
	}
	return m.(chart)
}

func TestScheduleDependencies(t *testing.T) {
	m := readChart(t, `gantt
section First
Window :window, 2024-01-01, until late missing early
Following :following, after early missing late, 2d
Implicit : 1d
section Second
Early :early, 2024-01-03, 3d
Late :late, 2024-01-08, 2d
`)
	now := time.Date(2030, 7, 25, 12, 0, 0, 0, time.UTC)
	got, err := m.schedule(now, m.calendar())
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range [][2]int{{1, 3}, {10, 12}, {12, 13}, {3, 6}, {8, 10}} {
		if s := got[i]; !s.ready || s.start.Day() != want[0] || s.end.Day() != want[1] {
			t.Errorf("task %d span = %+v, want January %d through %d", i+1, s, want[0], want[1])
		}
	}
}

func TestScheduleExclusions(t *testing.T) {
	m := readChart(t, `gantt
 dateFormat DD-MM-YYYY
 excludes weekends
 excludes 08-01-2024
 includes 2024-01-06
 inclusiveEndDates
 Work :a, 05-01-2024, 2d
 Continued :b, after a, 1d
 Fixed :f, 05-01-2024, 07-01-2024
 Deadline :d, 05-01-2024, until b
`)
	now := time.Date(2024, 1, 1, 12, 0, 0, 0, time.UTC)
	spans, err := m.schedule(now, m.calendar())
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range [][3]int{{5, 9, 7}, {9, 10, 10}, {5, 8, 8}, {5, 9, 9}} {
		s := spans[i]
		if got := [3]int{s.start.Day(), s.end.Day(), s.barEnd.Day()}; !s.ready || got != want {
			t.Errorf("task %d dates (start, scheduled end, bar end) = %v, want %v", i+1, got, want)
		}
	}
	d, err := m.Layout(scene.Options{Now: now})
	if err != nil {
		t.Fatal(err)
	}
	var shaded []scene.Element
	for _, e := range d.Elements {
		if e.Style.Class == "pele-excluded" {
			shaded = append(shaded, e)
		}
	}
	a, b := ganttElement(t, d, "a", ""), ganttElement(t, d, "b", "")
	if len(shaded) != 1 || math.Abs(shaded[0].X-(a.X+a.W)) > 1e-6 || math.Abs(shaded[0].X+shaded[0].W-b.X) > 1e-6 {
		t.Fatalf("excluded span %+v does not fill the gap between %+v and %+v", shaded, a, b)
	}
}

func TestScheduleMonthlyExclusions(t *testing.T) {
	now := time.Date(2026, time.January, 15, 12, 0, 0, 0, time.UTC)
	start := time.Date(2026, time.January, 14, 0, 0, 0, 0, time.UTC)
	const tasks = "\n Work :w, 14, 32d\n Ship :milestone, ship, after w, 0d"
	for _, tc := range []struct {
		name, rules string
		februaryDay int
	}{
		{"monthly", "excludes 15", 17},
		{"full date", "excludes 2026-01-15", 16},
		{"full date and recurring date", "excludes 15 2026-02-16\n includes 2026-01-15", 17},
		{"one date restored", "excludes 15\n includes 2026-01-15", 16},
		{"recurring date restored", "excludes 15\n includes 15", 15},
		{"exact formatted value", "excludes 015", 15},
		{"Friday-Saturday weekend with one working Friday", "excludes weekends\n weekend friday\n includes 2026-01-16", 26},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := readChart(t, "gantt\n dateFormat D\n "+tc.rules+tasks)
			spans, err := m.schedule(now, m.calendar())
			if err != nil {
				t.Fatal(err)
			}
			end := time.Date(2026, time.February, tc.februaryDay, 0, 0, 0, 0, time.UTC)
			work, ship := spans[0], spans[1]
			if !work.ready || !work.start.Equal(start) || !work.end.Equal(end) ||
				!ship.ready || !ship.start.Equal(end) || !ship.end.Equal(end) {
				t.Errorf("work %v–%v, ship %v–%v, want %v–%v then milestone at %v", work.start, work.end, ship.start, ship.end, start, end, end)
			}
		})
	}
}

func TestScheduleUnknownReferences(t *testing.T) {
	m := readChart(t, `gantt
  dateFormat HH:mm
  A :a, 17:49, 2m
  B :after nothing, 3m
  C :until nothing
  Follow C :d, after task2, 1m`)
	now := time.Date(2026, time.January, 15, 12, 0, 0, 0, time.UTC)
	spans, err := m.schedule(now, m.calendar())
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range [][2]time.Duration{
		{17*time.Hour + 49*time.Minute, 17*time.Hour + 51*time.Minute},
		{0, 3 * time.Minute},
		{3 * time.Minute, 0},
		{0, time.Minute},
	} {
		s := spans[i]
		if !s.ready || s.start.Sub(midnight(now)) != want[0] || s.end.Sub(midnight(now)) != want[1] {
			t.Errorf("task %q = %v–%v, want %v–%v since midnight", m.tasks[i].id, s.start, s.end, want[0], want[1])
		}
	}
}

func TestScheduleMalformedEnd(t *testing.T) {
	m := readChart(t, `gantt
 dateFormat YYYY-MM-DD
 A :a, 2014-01-07, 0d
 B :b, 2014-01-07, bogus
 C :c, after b, 1d`)
	now := time.Date(2026, time.January, 15, 12, 0, 0, 0, time.UTC)
	spans, err := m.schedule(now, m.calendar())
	if err != nil {
		t.Fatal(err)
	}
	date := time.Date(2014, time.January, 7, 0, 0, 0, 0, time.UTC)
	b, c := spans[1], spans[2]
	if !b.ready || !b.start.Equal(date) || !b.end.Equal(date) || !b.barEnd.Equal(date) ||
		!c.ready || !c.start.Equal(date) || !c.end.Equal(date.AddDate(0, 0, 1)) {
		t.Errorf("invalid end should fall back to zero duration and remain usable as a dependency: B=%+v C=%+v", b, c)
	}
}

func TestScheduleCalendarAndClock(t *testing.T) {
	loc, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2024, 11, 3, 8, 30, 0, 0, loc)
	for _, test := range []struct {
		name, source string
		start, end   time.Time
	}{
		{"implicit start across DST", "A :1d", time.Date(2024, 11, 3, 0, 0, 0, 0, loc), time.Date(2024, 11, 4, 0, 0, 0, 0, loc)},
		{"clock-only format", "dateFormat HH:mm\nA :17:49, 2m", time.Date(2024, 11, 3, 17, 49, 0, 0, loc), time.Date(2024, 11, 3, 17, 51, 0, 0, loc)},
		{"calendar month", "A :2024-01-31, 1M", time.Date(2024, 1, 31, 0, 0, 0, 0, loc), time.Date(2024, 2, 29, 0, 0, 0, 0, loc)},
		{"Unix seconds", "dateFormat X\nA :17, 20", time.Unix(17, 0), time.Unix(20, 0)},
		{"Unix milliseconds", "dateFormat x\nA :17, 0.005s", time.UnixMilli(17), time.UnixMilli(22)},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := readChart(t, "gantt\n"+test.source)
			spans, err := m.schedule(now, m.calendar())
			if err != nil {
				t.Fatal(err)
			}
			if s := spans[0]; !s.ready || !s.start.Equal(test.start) || !s.end.Equal(test.end) {
				t.Fatalf("got %v – %v, want %v – %v", s.start, s.end, test.start, test.end)
			}
		})
	}
}

func TestGanttDrawing(t *testing.T) {
	const input = `gantt
 title Plan
 accTitle: Release plan
 accDescr {
   Clock-based schedule
   for the release
 }
 dateFormat HH:mm
 axisFormat %H:%M
 tickInterval 10minute
 todayMarker stroke:#123456,stroke-width:3px
 section Release<br>team
 Work :active, a, 09:00, 20m
 Test :crit, done, b, 09:10, 10m
 Ship :milestone, m, 09:20, 10m
 Cutoff :vert, v, 09:30, 0m
 click a href "https://example.com/path?x=1&y=2"
 click b call onTask("a ) b", 3)
 click m href "javascript:alert(1)"
 click v href "notes://timeline/cutoff"
`
	m := readChart(t, input)
	opts := scene.Options{Now: time.Date(2024, 2, 3, 9, 15, 0, 0, time.UTC)}
	draw := func() scene.Drawing {
		t.Helper()
		d, err := m.Layout(opts)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	d := draw()
	if d.Title != "Release plan" || d.Description != "Clock-based schedule\nfor the release" || !reflect.DeepEqual(d, draw()) {
		t.Fatalf("unstable drawing or missing accessibility metadata")
	}
	a, b := ganttElement(t, d, "a", ""), ganttElement(t, d, "b", "")
	marker := ganttElement(t, d, "m", "")
	vert := ganttElement(t, d, "v", "")
	today := ganttElement(t, d, "", "pele-today")
	if a.Kind != "rect" || b.Kind != "rect" || math.Abs(b.X-a.X-a.W/2) > 1e-6 || math.Abs(b.W-a.W/2) > 1e-6 {
		t.Fatalf("bars do not follow the time scale: %+v %+v", a, b)
	}
	if marker.Kind != "polygon" || len(marker.Points) != 4 || math.Abs(marker.Points[0].X-a.X-a.W*1.25) > 1e-6 {
		t.Fatalf("milestone is not centered on its time span: %+v", marker)
	}
	if vert.Kind != "polyline" || math.Abs(vert.Points[0].X-a.X-a.W*1.5) > 1e-6 || math.Abs(today.Points[0].X-a.X-a.W*.75) > 1e-6 {
		t.Fatalf("unexpected marker positions: %+v %+v", vert, today)
	}
	if today.Style.Stroke != "#123456" || today.Style.Width != 3 || a.Style.Href == "" || b.Style.Href != "" || marker.Style.Href != "" ||
		!strings.Contains(a.Style.Class, "pele-active") || !strings.Contains(b.Style.Class, "pele-done") || b.Style.Stroke != "critical" {
		t.Fatalf("unexpected styles for task or marker: %+v %+v %+v %+v", a.Style, b.Style, marker.Style, today.Style)
	}
	svg, err := scene.SVG(d, scene.SVGOptions{Type: "gantt"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(svg, "<a href=") != 1 || strings.Contains(svg, "onTask") || strings.Contains(svg, "javascript:") || !strings.Contains(svg, ">09:20<") {
		t.Fatalf("SVG links or tick labels are incorrect")
	}
	opts.Resources.LinkSchemes = []string{"notes", "javascript"}
	custom := draw()
	if custom.Width != d.Width || custom.Height != d.Height || ganttElement(t, custom, "a", "").Style.Href != "" ||
		ganttElement(t, custom, "m", "").Style.Href != "" || ganttElement(t, custom, "v", "").Style.Href != "notes://timeline/cutoff" {
		t.Fatal("expected only the permitted custom marker link and the same layout")
	}
	opts.Resources = scene.ResourcePolicy{}
	opts.Now = opts.Now.Add(5 * time.Minute)
	moved := ganttElement(t, draw(), "", "pele-today")
	if math.Abs(moved.Points[0].X-today.Points[0].X-a.W/4) > 1e-6 {
		t.Fatalf("today marker did not move with the clock")
	}
	m = readChart(t, strings.Replace(input, "stroke:#123456,stroke-width:3px", "off", 1))
	for _, e := range draw().Elements {
		if e.Style.Class == "pele-today" {
			t.Fatal("todayMarker off drew a marker")
		}
	}
}

func TestConcurrentLayoutsUseTheirOwnClock(t *testing.T) {
	m := readChart(t, "gantt\n dateFormat HH:mm\n axisFormat %Y-%m-%d\n Work :08:00, 4h")
	for _, now := range []time.Time{
		time.Date(2024, 5, 4, 9, 0, 0, 0, time.UTC),
		time.Date(2030, 10, 9, 10, 0, 0, 0, time.UTC),
	} {
		date := now.Format(time.DateOnly)
		t.Run(date, func(t *testing.T) {
			t.Parallel()
			d, err := m.Layout(scene.Options{Now: now})
			if err != nil {
				t.Fatal(err)
			}
			if label := ganttElement(t, d, "", "pele-axis"); label.Text != date {
				t.Fatalf("axis used %q, want %q", label.Text, date)
			}
		})
	}
}

func TestCompactRowsAndWeeklyAxis(t *testing.T) {
	const input = `gantt
 topAxis
 axisFormat %a %e %b
 tickInterval 1week
 weekday monday
 section Work
 First :a, 2024-01-01, 1d
 Overlap :b, 2024-01-01, 2d
 After :c, 2024-01-08, 14d
`
	m := readChart(t, "---\ndisplayMode: compact\n---\n"+input)
	d, err := m.Layout(scene.Options{Now: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	a, b, c := ganttElement(t, d, "a", ""), ganttElement(t, d, "b", ""), ganttElement(t, d, "c", "")
	if a.Y == b.Y || a.Y != c.Y {
		t.Fatalf("wrong compact rows: %v, %v, %v", a.Y, b.Y, c.Y)
	}
	var ticks int
	for _, e := range d.Elements {
		if e.Style.Class == "pele-axis" {
			if !strings.HasPrefix(e.Text, "Mon ") {
				t.Fatalf("weekly axis has non-Monday tick %q", e.Text)
			}
			if e.Text == "Mon  8 Jan" {
				ticks++
			}
		}
	}
	if ticks != 2 {
		t.Fatalf("found %d ticks for January 8, want one on each axis", ticks)
	}
}

func TestGanttCyclesKeepUnrelatedTasks(t *testing.T) {
	m := readChart(t, "gantt\n A :a, after b, 1d\n B :b, after a, 1d\n C :c, 2024-01-03, 1d")
	d, err := m.Layout(scene.Options{Now: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"a", "b"} {
		if e := ganttElement(t, d, id, ""); e.Kind != "text" || !strings.Contains(e.Style.Class, "pele-unscheduled") {
			t.Fatalf("cyclic task %s rendered as %v", id, e)
		}
	}
	if c := ganttElement(t, d, "c", ""); c.Kind != "rect" || c.W <= 0 {
		t.Fatalf("unrelated scheduled task rendered as %v", c)
	}
}

func TestGanttInvalidInput(t *testing.T) {
	for _, test := range []struct {
		input, code string
		line        int
	}{
		{"gantt\n  arbitrary directive", syntax.CodeSyntax, 2},
		{"gantt\n  topAxis enabled", syntax.CodeSyntax, 2},
		{"gantt\n  Task :crit", syntax.CodeSyntax, 2},
		{"gantt\n  Task :a, after, 1d", syntax.CodeSyntax, 2},
		{"gantt\n  Task :after a; tail, 1d", syntax.CodeSyntax, 2},
		{"gantt\n  Task :a, 2024-01-01, 1d, junk", syntax.CodeSyntax, 2},
		{"gantt\n  click a href \"https://example.com", syntax.CodeSyntax, 2},
		{"gantt\n  Task :2024-02-31, 2d", syntax.CodeSemantic, 2},
		{"gantt\n  Task :2024-02-01, 2024-01-01", syntax.CodeSemantic, 2},
		{"gantt\n  excludes weekends monday tuesday wednesday thursday friday\n  Task :2024-01-01, 1d", syntax.CodeSemantic, 3},
	} {
		t.Run(test.input, func(t *testing.T) {
			in, err := syntax.Prepare(test.input, 0, 0, nil)
			if err != nil {
				t.Fatal(err)
			}
			m, err := Parse(in)
			if err == nil {
				_, err = m.Layout(scene.Options{Now: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)})
			}
			var diagnostic *syntax.Error
			if !errors.As(err, &diagnostic) || diagnostic.Code != test.code || diagnostic.Line != test.line || diagnostic.Column != 3 {
				t.Fatalf("error = %+v, want %s at %d:3", err, test.code, test.line)
			}
		})
	}
}

func ganttElement(t *testing.T, d scene.Drawing, id, class string) scene.Element {
	t.Helper()
	for _, e := range d.Elements {
		if (id == "" || e.Style.ID == id) && (class == "" || e.Style.Class == class) {
			return e
		}
	}
	t.Fatalf("no element with ID %q and class %q", id, class)
	return scene.Element{}
}
