// Package station holds the places a timetable calls at.
//
// A station is a code, a name, and the least time it takes to change trains there.
// That last figure is the one that decides whether an itinerary is a journey or a
// piece of arithmetic: eight minutes is generous at a country halt with one island
// platform and hopeless at a terminus where the two trains are twenty minutes' walk
// apart with a passport check in between.
//
// A timetable need not list every station it calls at. The ones worth listing are
// the ones where somebody might change or where the name is not obvious from the
// code; a wayside halt that one train passes through and nobody changes at is left to
// the default. So a station that is not listed is not an error, and everything here
// answers for it out of the default rather than refusing to answer.
package station

import (
	"fmt"
	"sort"
	"strings"

	"slowcoach/internal/clock"
)

// DefaultInterchange is the least time to change trains at a station the timetable
// says nothing about.
const DefaultInterchange = clock.Duration(10)

// Station is one place a timetable calls at.
type Station struct {
	Code string
	Name string
	// Interchange is the least time it takes to change trains here.
	Interchange clock.Duration
	Line        int
}

func (s Station) String() string {
	return fmt.Sprintf("%s %s, %s to change", s.Code, s.Name, s.Interchange)
}

// Set is the stations a timetable lists, together with the default for the ones it
// does not.
type Set struct {
	// Default is the interchange time for a station the timetable does not list.
	Default clock.Duration

	codes  []string
	byCode map[string]*Station
}

// NewSet makes an empty set with the usual default.
func NewSet() *Set {
	return &Set{Default: DefaultInterchange, byCode: make(map[string]*Station)}
}

// Add puts a station in the set.
func (s *Set) Add(held Station) error {
	code := Clean(held.Code)
	if code == "" {
		return fmt.Errorf("a station has no code")
	}
	if other, ok := s.byCode[code]; ok {
		return fmt.Errorf("%s is already listed on line %d", code, other.Line)
	}
	held.Code = code
	s.codes = append(s.codes, code)
	s.byCode[code] = &held
	return nil
}

// Clean puts a station code into the form codes are compared in.
func Clean(code string) string { return strings.ToLower(strings.TrimSpace(code)) }

// Len is how many stations the timetable lists.
func (s *Set) Len() int { return len(s.codes) }

// Of answers with the station of that code, or nil when the timetable does not list
// it. A timetable is not obliged to list every station it calls at.
func (s *Set) Of(code string) *Station { return s.byCode[Clean(code)] }

// Lists reports whether the timetable lists a station.
func (s *Set) Lists(code string) bool { return s.Of(code) != nil }

// Name is what a station is called, falling back to its code where the timetable
// does not say.
func (s *Set) Name(code string) string {
	if held := s.Of(code); held != nil {
		return held.Name
	}
	return Clean(code)
}

// Interchange is the least time it takes to change trains at a station, falling
// back to the default where the timetable does not say.
func (s *Set) Interchange(code string) clock.Duration {
	if held := s.Of(code); held != nil {
		return held.Interchange
	}
	return s.Default
}

// Codes lists the stations the timetable names, in the order it named them, in the
// caller's own copy.
func (s *Set) Codes() []string {
	out := make([]string, len(s.codes))
	copy(out, s.codes)
	return out
}

// Sorted lists them in code order, in the caller's own copy.
func (s *Set) Sorted() []string {
	out := s.Codes()
	sort.Strings(out)
	return out
}

// Slowest is the listed station that takes longest to change at, which is the one
// an itinerary is most likely to come unstuck at.
func (s *Set) Slowest() *Station {
	var worst *Station
	for _, code := range s.codes {
		held := s.byCode[code]
		if worst == nil || held.Interchange > worst.Interchange {
			worst = held
		}
	}
	return worst
}

// Render prints the stations the timetable lists.
func (s *Set) Render() string {
	var b strings.Builder
	fmt.Fprintf(&b, "stations  %d listed, %s to change anywhere else\n", len(s.codes), s.Default)
	fmt.Fprintf(&b, "code  station                        change\n")
	for _, code := range s.Sorted() {
		held := s.byCode[code]
		fmt.Fprintf(&b, "%-4s  %-28s  %6s\n", held.Code, held.Name, held.Interchange)
	}
	return b.String()
}
