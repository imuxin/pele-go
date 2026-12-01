package gantt_test

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/imuxin/pele-go"
	"github.com/imuxin/pele-go/scene"
)

func TestMonthlyExclusionDrawing(t *testing.T) {
	const source = `gantt
  dateFormat D
  excludes 15
  Work :w, 14, 32d
  Ship :milestone, ship, after w, 0d`
	d := layout(t, source)
	fullDates := layout(t, strings.Replace(source, "excludes 15", "excludes 2026-01-15 2026-02-15", 1))
	if !reflect.DeepEqual(d, fullDates) {
		t.Fatal("recurring exclusions differ from the equivalent pair of full dates")
	}
	work, ship := taskShape(t, d, "w"), taskShape(t, d, "ship")
	if work.Kind != "rect" || ship.Kind != "polygon" || len(ship.Points) != 4 || work.W <= 0 {
		t.Fatalf("incorrect task shapes: %+v %+v", work, ship)
	}
	if math.Abs(work.X+work.W-ship.Points[0].X) > 1e-6 {
		t.Fatal("milestone does not line up with the end of the work")
	}
	var exclusions []scene.Element
	for _, e := range d.Elements {
		if e.Style.Class == "pele-excluded" {
			exclusions = append(exclusions, e)
		}
	}
	if len(exclusions) != 2 {
		t.Fatalf("got %d shaded dates, want January 15 and February 15", len(exclusions))
	}
	// January 14 to February 17 is 34 days. The two excluded days are one
	// and 32 days after the start, respectively.
	dayWidth := work.W / 34
	for i, offset := range []float64{1, 32} {
		e := exclusions[i]
		if math.Abs(e.X-work.X-offset*dayWidth) > 1e-6 || math.Abs(e.W-dayWidth) > 1e-6 {
			t.Errorf("exclusion %d: x=%g width=%g, want x=%g width=%g", i+1, e.X, e.W, work.X+offset*dayWidth, dayWidth)
		}
	}
}

func TestFormattedNamedDateExclusions(t *testing.T) {
	const excludedSource = `gantt
  dateFormat MMM-D
  excludes Jan-15
  Work :w, Jan-14, 2d
  Next :n, after w, 1d`
	d := layout(t, excludedSource)
	fullDate := layout(t, strings.Replace(excludedSource, "excludes Jan-15", "excludes 2026-01-15", 1))
	if !reflect.DeepEqual(d, fullDate) {
		t.Fatal("MMM-D exclusion differs from equivalent ISO date exclusion")
	}
	work, next := taskShape(t, d, "w"), taskShape(t, d, "n")
	if math.Abs(work.X+work.W-next.X) > 1e-6 {
		t.Fatalf("next task does not start after extended work bar: work=%+v next=%+v", work, next)
	}
	var exclusions []scene.Element
	for _, e := range d.Elements {
		if e.Style.Class == "pele-excluded" {
			exclusions = append(exclusions, e)
		}
	}
	// Jan-14..Jan-17 (3 days, skipping Jan-15) followed by Jan-17..Jan-18 (1 day).
	dayWidth := next.W
	if len(exclusions) != 1 || exclusions[0].Style.Fill != "surface-alt" || math.Abs(work.W-3*dayWidth) > 1e-6 ||
		math.Abs(exclusions[0].X-(work.X+dayWidth)) > 1e-6 || math.Abs(exclusions[0].W-dayWidth) > 1e-6 {
		t.Fatalf("unexpected exclusion shading: work=%+v next=%+v shaded=%+v", work, next, exclusions)
	}

	for _, tc := range []struct {
		name, rules string
	}{
		{"override formatted exclude", "excludes Jan-15\n  includes Jan-15"},
		{"override ISO exclude", "excludes 2026-01-15\n  includes Jan-15"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			included := layout(t, strings.Replace(excludedSource, "excludes Jan-15", tc.rules, 1))
			w, n := taskShape(t, included, "w"), taskShape(t, included, "n")
			if math.Abs(w.W-2*n.W) > 1e-6 || math.Abs(w.X+w.W-n.X) > 1e-6 {
				t.Fatalf("included date was still skipped: work=%+v next=%+v", w, n)
			}
			for _, e := range included.Elements {
				if e.Style.Class == "pele-excluded" {
					t.Fatalf("unexpected shaded exclusion after includes Jan-15: %+v", e)
				}
			}
		})
	}
}

func TestCompactSectionsShareRowsByName(t *testing.T) {
	const source = `gantt
  dateFormat YYYY-MM-DD
  section API
  Design :d, 2026-03-02, 2d
  section App
  Prototype :p, 2026-03-02, 1d
  section API
  Implement :i, after d, 2d`
	d := layout(t, "---\nconfig:\n  gantt:\n    displayMode: compact\n---\n"+source)
	design, prototype, implement := taskShape(t, d, "d"), taskShape(t, d, "p"), taskShape(t, d, "i")
	if design.Y != implement.Y || design.Y >= prototype.Y || math.Abs(design.X+design.W-implement.X) > 1e-6 {
		t.Fatalf("unexpected positions for Design, Prototype and Implement: %+v %+v %+v", design, prototype, implement)
	}
	var sections []string
	for _, e := range d.Elements {
		if e.Style.Class == "pele-section-label" {
			sections = append(sections, e.Text)
		}
	}
	if !reflect.DeepEqual(sections, []string{"API", "App"}) {
		t.Errorf("compact section order = %v, want API, App", sections)
	}

	plain := layout(t, source)
	first, second, third := taskShape(t, plain, "d"), taskShape(t, plain, "p"), taskShape(t, plain, "i")
	if !(first.Y < second.Y && second.Y < third.Y) {
		t.Errorf("non-compact task order changed: y=%g, %g, %g", first.Y, second.Y, third.Y)
	}
}

func TestRecoverableTasksDrawThroughPublicAPI(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		ids          []string
		short        string
	}{
		{
			name: "unknown after and until",
			source: `gantt
  dateFormat HH:mm
  A :a, 17:49, 2m
  B :after nothing, 3m
  C :until nothing`,
			ids:   []string{"a", "task1", "task2"},
			short: "task2",
		},
		{
			name: "unrecognized end field",
			source: `gantt
 dateFormat YYYY-MM-DD
 A :a, 2014-01-07, 0d
 B :b, 2014-01-07, bogus`,
			ids:   []string{"a", "b"},
			short: "b",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := layout(t, tc.source)
			for _, id := range tc.ids {
				if e := taskShape(t, d, id); e.Kind != "rect" || e.W <= 0 || math.IsNaN(e.X) || math.IsInf(e.X, 0) {
					t.Errorf("invalid task shape for %s: %+v", id, e)
				}
			}
			if e := taskShape(t, d, tc.short); e.W != 2 {
				t.Errorf("task %s should draw at minimum width, got %g", tc.short, e.W)
			}
		})
	}
}

func layout(t *testing.T, source string) scene.Drawing {
	t.Helper()
	m, err := pele.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	d, err := m.Layout(pele.Options{Now: time.Date(2026, time.January, 15, 12, 0, 0, 0, time.UTC)})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func taskShape(t *testing.T, d scene.Drawing, id string) scene.Element {
	t.Helper()
	for _, e := range d.Elements {
		if e.Style.ID == id {
			return e
		}
	}
	t.Fatalf("missing task %q", id)
	return scene.Element{}
}
