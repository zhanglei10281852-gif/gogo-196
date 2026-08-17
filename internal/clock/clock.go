// Package clock holds the time arithmetic a printed timetable needs.
//
// A timetable gives times of day and nothing else. The 23:55 out of Vienna and the
// 06:40 into Warsaw are eleven hours apart and the second number is smaller than the
// first, so a time of day on its own cannot be subtracted, compared or sorted. What
// can is a time of day together with how many days into the journey it falls, and
// that is what a Stamp is: the 06:40 on the morning after departure is a different
// stamp from the 06:40 on the morning of it, and the two are twenty-four hours apart.
//
// Everything here is whole minutes. No timetable is printed finer than that and no
// train is caught finer than that either.
package clock

import (
	"fmt"
	"strconv"
	"strings"
)

// Day is how many minutes there are in one.
const Day = 24 * 60

// Minutes is a time of day, counted from midnight. It is always inside one day.
type Minutes int

// ParseTime reads a time of day written as hh:mm.
func ParseTime(text string) (Minutes, error) {
	trimmed := strings.TrimSpace(text)
	parts := strings.Split(trimmed, ":")
	if len(parts) != 2 || len(parts[0]) == 0 || len(parts[1]) != 2 {
		return 0, fmt.Errorf("%q is not a time of day; it should read like 08:31", text)
	}
	hours, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, fmt.Errorf("%q is not a time of day; the hours read %q", text, parts[0])
	}
	minutes, err := strconv.Atoi(parts[1])
	if err != nil {
		return 0, fmt.Errorf("%q is not a time of day; the minutes read %q", text, parts[1])
	}
	if hours < 0 || hours > 23 {
		return 0, fmt.Errorf("%q is not a time of day; there is no hour %d", text, hours)
	}
	if minutes < 0 || minutes > 59 {
		return 0, fmt.Errorf("%q is not a time of day; there is no minute %d", text, minutes)
	}
	return Minutes(hours*60 + minutes), nil
}

// String writes a time of day as hh:mm.
func (m Minutes) String() string { return fmt.Sprintf("%02d:%02d", int(m)/60, int(m)%60) }

// Hour and Minute are the two halves of a time of day.
func (m Minutes) Hour() int   { return int(m) / 60 }
func (m Minutes) Minute() int { return int(m) % 60 }

// Duration is a length of time in minutes. It may be longer than a day.
type Duration int

// String writes a length of time the way a timetable prints one: minutes on their
// own under an hour, hours and minutes up to a day, and days after that.
func (d Duration) String() string {
	if d < 0 {
		return "-" + (-d).String()
	}
	switch {
	case d < 60:
		return fmt.Sprintf("%dm", int(d))
	case d < Day:
		return fmt.Sprintf("%dh%02d", int(d)/60, int(d)%60)
	default:
		return fmt.Sprintf("%dd %dh%02d", int(d)/Day, (int(d)%Day)/60, int(d)%60)
	}
}

// Minutes is the length of time as a plain count of minutes.
func (d Duration) Minutes() int { return int(d) }

// Stamp is a time of day together with how many days into the journey it falls.
type Stamp struct {
	// Day counts from nought, which is the day the journey starts.
	Day int
	// At is the time of day.
	At Minutes
}

// NewStamp is a stamp on a given day.
func NewStamp(day int, at Minutes) Stamp { return Stamp{Day: day, At: at} }

// Total is the stamp as a count of minutes from midnight on the day the journey
// starts, which is what makes two stamps comparable.
func (s Stamp) Total() int { return s.Day*Day + int(s.At) }

// Before reports whether one stamp comes before another.
func (s Stamp) Before(other Stamp) bool { return s.Total() < other.Total() }

// After reports whether one stamp comes after another.
func (s Stamp) After(other Stamp) bool { return s.Total() > other.Total() }

// Equal reports whether two stamps are the same moment.
func (s Stamp) Equal(other Stamp) bool { return s.Total() == other.Total() }

// Add moves a stamp on by a length of time, rolling over into the days after.
func (s Stamp) Add(d Duration) Stamp {
	total := s.Total() + int(d)
	day := total / Day
	at := total % Day
	if at < 0 {
		at += Day
		day--
	}
	return Stamp{Day: day, At: Minutes(at)}
}

// Since is how long it is from another stamp to this one.
func (s Stamp) Since(other Stamp) Duration { return Duration(s.Total() - other.Total()) }

// String writes a stamp as a time of day, with the day marked when it is not the
// day the journey started.
func (s Stamp) String() string {
	if s.Day == 0 {
		return s.At.String()
	}
	return fmt.Sprintf("%s+%d", s.At, s.Day)
}

// Next answers with the first stamp at a given time of day that is not before the
// stamp given. It is how a departures board decides which day a departure belongs
// to: the 00:15 asked for at 23:40 is tomorrow's.
func Next(after Stamp, at Minutes) Stamp {
	held := Stamp{Day: after.Day, At: at}
	if held.Before(after) {
		held.Day++
	}
	return held
}

// Weekday is a day of the week, Monday first, because that is the order a European
// timetable prints its running days in.
type Weekday int

// The days of the week.
const (
	Monday Weekday = iota
	Tuesday
	Wednesday
	Thursday
	Friday
	Saturday
	Sunday
)

var longNames = [7]string{
	"Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday",
}

var shortNames = [7]string{"mon", "tue", "wed", "thu", "fri", "sat", "sun"}

// String writes the day out in full.
func (w Weekday) String() string {
	if w < 0 || int(w) >= len(longNames) {
		return "?"
	}
	return longNames[w]
}

// Short writes the day the way a timetable prints it.
func (w Weekday) Short() string {
	if w < 0 || int(w) >= len(shortNames) {
		return "?"
	}
	return shortNames[w]
}

// Plus answers with the day so many days later, going round the week.
func (w Weekday) Plus(days int) Weekday {
	held := (int(w) + days) % 7
	if held < 0 {
		held += 7
	}
	return Weekday(held)
}

// ParseWeekday reads a day of the week written the way a timetable prints it.
func ParseWeekday(text string) (Weekday, error) {
	trimmed := strings.ToLower(strings.TrimSpace(text))
	for at, name := range shortNames {
		if trimmed == name || trimmed == longNames[at] || trimmed == strings.ToLower(longNames[at]) {
			return Weekday(at), nil
		}
	}
	return 0, fmt.Errorf("%q is not a day of the week; the days are %s",
		text, strings.Join(shortNames[:], ", "))
}

// Weekdays lists the days of the week in the order they are printed.
func Weekdays() []Weekday {
	out := make([]Weekday, 0, 7)
	for at := range shortNames {
		out = append(out, Weekday(at))
	}
	return out
}
