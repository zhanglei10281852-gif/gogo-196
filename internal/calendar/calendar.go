// Package calendar reads the days a service runs on.
//
// Beside every column of a printed timetable there is a note saying which days that
// train runs: daily, Mondays to Fridays, Saturdays and Sundays only, Fridays and
// Saturdays through the summer. A journey that is planned without reading those
// notes is a journey that works on paper and not at the station.
//
// The notation here is the one the notes are written in: a comma-separated list of
// days and runs of days, where a run may go round the end of the week. Friday to
// Monday is the four nights of a long weekend and is written fri-mon, not
// fri-sun,mon.
package calendar

import (
	"fmt"
	"strings"

	"slowcoach/internal/clock"
)

// Days is the set of days of the week a service runs on.
type Days uint8

// The sets a timetable names.
const (
	// Daily is every day of the week.
	Daily = Days(0x7f)
	// Weekdays is Monday to Friday and Weekends is Saturday and Sunday.
	Weekdays = Days(0x1f)
	Weekends = Days(0x60)
	// Never is no day at all, which no service may be marked with.
	Never = Days(0)
)

// Of is the set holding one day.
func Of(w clock.Weekday) Days { return Days(1) << uint(w) }

// Runs reports whether a service with this set runs on a given day.
func (d Days) Runs(w clock.Weekday) bool { return d&Of(w) != 0 }

// Count is how many days of the week the set holds.
func (d Days) Count() int {
	n := 0
	for _, w := range clock.Weekdays() {
		if d.Runs(w) {
			n++
		}
	}
	return n
}

// With answers with the set and one more day in it.
func (d Days) With(w clock.Weekday) Days { return d | Of(w) }

// Empty reports whether the set holds no day at all.
func (d Days) Empty() bool { return d&Daily == 0 }

// String writes the set the way a timetable prints it: daily where it is every day,
// a run where the days are consecutive, and a list otherwise.
func (d Days) String() string {
	switch {
	case d&Daily == Daily:
		return "daily"
	case d&Daily == Weekdays:
		return "mon-fri"
	case d&Daily == Weekends:
		return "sat,sun"
	case d.Empty():
		return "never"
	}
	// A run of days, which may go round the end of the week. There is one only if
	// exactly one day in the set has a day before it that is not in the set.
	starts := make([]clock.Weekday, 0, 7)
	for _, w := range clock.Weekdays() {
		if d.Runs(w) && !d.Runs(w.Plus(-1)) {
			starts = append(starts, w)
		}
	}
	if len(starts) == 1 {
		from := starts[0]
		to := from
		for d.Runs(to.Plus(1)) {
			to = to.Plus(1)
		}
		if from != to {
			return fmt.Sprintf("%s-%s", from.Short(), to.Short())
		}
		return from.Short()
	}
	parts := make([]string, 0, 7)
	for _, w := range clock.Weekdays() {
		if d.Runs(w) {
			parts = append(parts, w.Short())
		}
	}
	return strings.Join(parts, ",")
}

// Long writes the set out in full, for a report that has room for it.
func (d Days) Long() string {
	if d&Daily == Daily {
		return "every day"
	}
	if d.Empty() {
		return "no day at all"
	}
	parts := make([]string, 0, 7)
	for _, w := range clock.Weekdays() {
		if d.Runs(w) {
			parts = append(parts, w.String())
		}
	}
	if len(parts) == 1 {
		return parts[0] + "s only"
	}
	return strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
}

// Parse reads a running-days note.
func Parse(text string) (Days, error) {
	trimmed := strings.ToLower(strings.TrimSpace(text))
	if trimmed == "" {
		return Never, fmt.Errorf("a service has no running days against it")
	}
	out := Never
	for _, token := range strings.Split(trimmed, ",") {
		token = strings.TrimSpace(token)
		if token == "" {
			return Never, fmt.Errorf("%q has an empty part between its commas", text)
		}
		switch token {
		case "daily":
			out |= Daily
			continue
		case "weekdays":
			out |= Weekdays
			continue
		case "weekends":
			out |= Weekends
			continue
		}
		if from, to, ok := strings.Cut(token, "-"); ok {
			first, err := clock.ParseWeekday(from)
			if err != nil {
				return Never, fmt.Errorf("%q: %v", text, err)
			}
			last, err := clock.ParseWeekday(to)
			if err != nil {
				return Never, fmt.Errorf("%q: %v", text, err)
			}
			// The run may go round the end of the week, so it is walked forward from
			// the first day until the last is reached rather than counted up between
			// them: fri-mon is the four nights of a long weekend.
			for day := first; ; day = day.Plus(1) {
				out = out.With(day)
				if day == last {
					break
				}
			}
			continue
		}
		day, err := clock.ParseWeekday(token)
		if err != nil {
			return Never, fmt.Errorf("%q: %v", text, err)
		}
		out = out.With(day)
	}
	if out.Empty() {
		return Never, fmt.Errorf("%q leaves a service running on no day at all", text)
	}
	return out, nil
}
