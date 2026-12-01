package gantt

import (
	"fmt"
	"time"

	"github.com/imuxin/pele-go/internal/syntax"
)

type span struct {
	start, end, barEnd time.Time
	ready              bool
}

// visualEnd keeps a backwards until visible at its start while preserving
// the scheduled end for dependencies.
func (s span) visualEnd() time.Time {
	if s.end.Before(s.start) {
		return s.start
	}
	return s.end
}

type endpoint uint8

const (
	startPoint endpoint = iota
	endPoint
)

type resolution uint8

const (
	unvisited resolution = iota
	visiting
	resolved
	unresolved
)

type moment struct {
	date  time.Time
	state resolution
}

type scheduler struct {
	chart        *chart
	now          time.Time
	calendar     calendar
	moments      [][2]moment
	bars         []time.Time
	calendarWork int
}

func (m *chart) schedule(now time.Time, days calendar) ([]span, error) {
	s := scheduler{
		chart: m, now: now, calendar: days,
		moments: make([][2]moment, len(m.tasks)), bars: make([]time.Time, len(m.tasks)),
	}
	result := make([]span, len(m.tasks))
	for i := range result {
		end, ready, err := s.resolve(i, endPoint)
		if err != nil {
			return nil, err
		}
		result[i] = span{start: s.moments[i][startPoint].date, end: end, barEnd: s.bars[i], ready: ready}
	}
	return result, nil
}

// Resolve starts and ends independently. An until can use a known start even
// while that task's own end depends on another task.
func (s *scheduler) resolve(i int, point endpoint) (time.Time, bool, error) {
	slot := &s.moments[i][point]
	switch slot.state {
	case resolved:
		return slot.date, true, nil
	case visiting, unresolved:
		return time.Time{}, false, nil
	}
	slot.state = visiting
	var date time.Time
	var ready bool
	var err error
	if point == startPoint {
		date, ready, err = s.start(i)
	} else {
		date, ready, err = s.end(i)
	}
	if ready {
		*slot = moment{date: date, state: resolved}
	} else {
		slot.state = unresolved
	}
	return date, ready, err
}

func (s *scheduler) start(i int) (time.Time, bool, error) {
	t := s.chart.tasks[i]
	if len(t.start.refs) > 0 {
		return s.references(t.start.refs, endPoint)
	}
	if t.start.date == "" {
		if i > 0 {
			return s.resolve(i-1, endPoint)
		}
		return midnight(s.now), true, nil
	}
	if date, ok := s.absolute(t.start.date); ok {
		return date, true, nil
	}
	return time.Time{}, false, t.scheduleError(syntax.CodeSemantic, fmt.Sprintf("Invalid start date %q.", t.start.date))
}

func (s *scheduler) end(i int) (time.Time, bool, error) {
	start, ready, err := s.resolve(i, startPoint)
	if err != nil || !ready {
		return time.Time{}, false, err
	}
	t := s.chart.tasks[i]
	end, barEnd := start, start
	if len(t.end.refs) > 0 {
		// An unknown until falls back to today's midnight, even when the task
		// starts later. Keep that endpoint for tasks which depend on this one.
		end, ready, err = s.references(t.end.refs, startPoint)
		if err != nil || !ready {
			return time.Time{}, false, err
		}
		barEnd = end
	} else if date, ok := s.absolute(t.end.date); ok {
		end = date
		if s.chart.inclusiveEnd {
			end = end.AddDate(0, 0, 1)
		}
		if end.Before(start) {
			return time.Time{}, false, t.scheduleError(syntax.CodeSemantic, "End date must be on or after the start.")
		}
		barEnd = end
	} else if amount, ok := readDuration(t.end.date); ok {
		if date, valid := amount.add(start); valid {
			end, barEnd, err = s.extend(t, start, date)
			if err != nil {
				return time.Time{}, false, err
			}
		}
	}
	// An unrecognized or out-of-range duration leaves the task at its start.
	if !validTime(end) {
		return time.Time{}, false, t.scheduleError(syntax.CodeSemantic, "End date is outside the supported calendar.")
	}
	s.bars[i] = barEnd
	return end, true, nil
}

func (s *scheduler) absolute(text string) (time.Time, bool) {
	if date, ok := s.chart.format.parse(text, s.now); ok {
		return date, true
	}
	return readAbsolute(text, s.now)
}

func (s *scheduler) references(ids []string, point endpoint) (time.Time, bool, error) {
	var best time.Time
	var found bool
	for _, id := range ids {
		index, ok := s.chart.byID[id]
		if !ok {
			continue
		}
		date, ready, err := s.resolve(index, point)
		if err != nil || !ready {
			return time.Time{}, false, err
		}
		if !found || point == endPoint && date.After(best) || point == startPoint && date.Before(best) {
			best = date
		}
		found = true
	}
	if !found {
		best = midnight(s.now)
	}
	return best, true, nil
}

func (s *scheduler) extend(t task, start, end time.Time) (time.Time, time.Time, error) {
	barEnd := end
	if !s.calendar.hasExclusions() {
		return end, barEnd, nil
	}
	// The first day is already occupied by the task. Extend for each excluded
	// date encountered in the work that follows, leaving an empty tail when
	// the next task starts beyond trailing excluded days.
	// Formatting every candidate is proportional to the length of dateFormat.
	const baseDayCost = 400
	dayCost := baseDayCost
	if len(s.calendar.format) != 0 {
		dayCost += 8 * len(s.chart.format.template)
	}
	skipped, previousExcluded := 0, false
	for day := start.AddDate(0, 0, 1); !day.After(end); day = day.AddDate(0, 0, 1) {
		s.calendarWork += dayCost
		if s.calendarWork > 1_000_000*baseDayCost {
			return time.Time{}, time.Time{}, t.scheduleError(syntax.CodeLimit, "Scheduling inspected too many calendar dates.")
		}
		if !previousExcluded {
			barEnd = end
		}
		previousExcluded = s.calendar.excluded(day)
		if previousExcluded {
			skipped++
			if skipped > 10_000 {
				return time.Time{}, time.Time{}, t.scheduleError(syntax.CodeSemantic, "Failed to find a valid date after skipping 10,000 excluded dates.")
			}
			end = end.AddDate(0, 0, 1)
		}
	}
	return end, barEnd, nil
}
