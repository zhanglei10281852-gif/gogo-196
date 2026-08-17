// Package timetable turns a sheet of services into something a journey can be
// planned across.
//
// A printed timetable is a page per route, and planning a journey across one means
// asking the opposite question: not where does this train go, but what leaves from
// here. So the calls are indexed the other way round, by station, and every station's
// entry lists the trains that touch it in the order the sheet printed them.
//
// That order is worth keeping. It is the order a departures board is written in for a
// reader who has the sheet in front of them, and it is what makes two runs of the same
// search give the same answer. So a station's entry is handed out as a list of the
// caller's own: whoever asks what leaves from here is going to filter it down to the
// trains that leave after a given moment and sort what is left by time, and neither of
// those may reach the index that the next question will be answered from.
package timetable

import (
	"fmt"
	"sort"
	"strings"

	"slowcoach/internal/clock"
	"slowcoach/internal/service"
	"slowcoach/internal/station"
)

// Point is one call of one service, which is one line of a departures board.
type Point struct {
	// Service is the number of the service in the sheet and Call the number of the
	// call in that service's run.
	Service int
	Call    int
}

// Table is a sheet indexed by station.
type Table struct {
	sheet *service.Sheet

	// points holds every call of every service, gathered station by station, and
	// span says where each station's run of them begins and ends.
	points []Point
	span   map[string][2]int
	// counted is how many calls each station had when the table was built, which is
	// what the index is checked against.
	counted map[string]int
	order   []string
}

// Build indexes a sheet by station.
func Build(s *service.Sheet) (*Table, error) {
	if s == nil {
		return nil, fmt.Errorf("there is no sheet to index")
	}
	t := &Table{
		sheet:   s,
		span:    make(map[string][2]int),
		counted: make(map[string]int),
	}
	gathered := make(map[string][]Point)
	for at := 0; at < s.Len(); at++ {
		held := s.At(at)
		for call := 0; call < held.Len(); call++ {
			code := held.Call(call).Station
			if _, ok := gathered[code]; !ok {
				t.order = append(t.order, code)
			}
			gathered[code] = append(gathered[code], Point{Service: at, Call: call})
		}
	}
	sort.Strings(t.order)
	for _, code := range t.order {
		from := len(t.points)
		t.points = append(t.points, gathered[code]...)
		t.span[code] = [2]int{from, len(t.points)}
		t.counted[code] = len(gathered[code])
	}
	return t, nil
}

// Sheet is the sheet the table was built from.
func (t *Table) Sheet() *service.Sheet { return t.sheet }

// Stations is the set of stations the sheet lists.
func (t *Table) Stations() *station.Set { return t.sheet.Stations }

// Service is one service of the sheet.
func (t *Table) Service(index int) *service.Service { return t.sheet.At(index) }

// Call is one call, given a point.
func (t *Table) Call(p Point) service.Call { return t.sheet.At(p.Service).Call(p.Call) }

// Codes lists the stations any service calls at, in code order, in the caller's own
// copy.
func (t *Table) Codes() []string {
	out := make([]string, len(t.order))
	copy(out, t.order)
	return out
}

// From lists the calls at a station in the order the sheet printed them, in the
// caller's own copy. It is a copy because whoever asks this question filters what
// comes back and sorts it, and the index has to answer the next question the same way
// it answered this one.
func (t *Table) From(code string) []Point {
	held, ok := t.span[station.Clean(code)]
	if !ok {
		return nil
	}
	out := make([]Point, held[1]-held[0])
	copy(out, t.points[held[0]:held[1]])
	return out
}

// Count is how many calls there are at a station.
func (t *Table) Count(code string) int { return t.counted[station.Clean(code)] }

// Departures lists the trains that leave a station at or after a given moment, in the
// order they leave, with each departure put on the day it next falls. A train that
// terminates at the station is not a departure and neither is one whose running days
// do not include the day it would leave on.
//
// The board covers the twenty-four hours from the moment given and no further, which
// is what a traveller standing in front of one can see. A train that runs three days a
// week and has just gone is therefore not on it.
func (t *Table) Departures(code string, after clock.Stamp, week clock.Weekday) []Departure {
	held := t.From(code)
	// Narrow the calls down to the ones that could be caught, writing what is kept
	// over what is not: a call where the train terminates is nobody's departure, and
	// neither is one on a day the train does not run.
	keep := held[:0]
	for _, point := range held {
		call := t.Call(point)
		if !call.HasDepart {
			continue
		}
		if !t.Service(point.Service).Days.Runs(week.Plus(clock.Next(after, call.Depart.At).Day)) {
			continue
		}
		keep = append(keep, point)
	}
	out := make([]Departure, 0, len(keep))
	for _, point := range keep {
		out = append(out, Departure{
			Point: point,
			When:  clock.Next(after, t.Call(point).Depart.At),
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].When.Before(out[j].When) })
	return out
}

// Departure is one line of a departures board: a call, and the moment the train
// leaves on the day it next does so.
type Departure struct {
	Point Point
	When  clock.Stamp
}

// Intact reports whether the index still holds the calls it was built with. Nothing
// in this package changes it, so an index that has lost or gained a call has been
// written on from outside, and every question asked of it afterwards is answered from
// a timetable that no train runs to.
func (t *Table) Intact() (bool, string) {
	for _, code := range t.order {
		got := len(t.From(code))
		if want := t.counted[code]; got != want {
			return false, fmt.Sprintf("%s held %d call(s) and now holds %d", code, want, got)
		}
	}
	seen := make(map[Point]bool)
	for _, code := range t.order {
		for _, point := range t.From(code) {
			if t.Call(point).Station != code {
				return false, fmt.Sprintf("%s lists a call that belongs to %s",
					code, t.Call(point).Station)
			}
			if seen[point] {
				return false, fmt.Sprintf("%s lists a call twice", code)
			}
			seen[point] = true
		}
	}
	if len(seen) != t.sheet.Calls() {
		return false, fmt.Sprintf("the index holds %d call(s) and the sheet holds %d",
			len(seen), t.sheet.Calls())
	}
	return true, ""
}

// Busiest is the station the most trains touch.
func (t *Table) Busiest() string {
	best, most := "", -1
	for _, code := range t.order {
		if n := t.counted[code]; n > most {
			best, most = code, n
		}
	}
	return best
}

// Render prints a departures board for one station.
func (t *Table) Render(code string, week clock.Weekday) string {
	var b strings.Builder
	code = station.Clean(code)
	fmt.Fprintf(&b, "board     %s (%s), %s\n", t.Stations().Name(code), code, week)
	if t.Count(code) == 0 {
		fmt.Fprintf(&b, "nothing   no service in this timetable calls at %s\n", code)
		return b.String()
	}
	fmt.Fprintf(&b, "change    %s\n", t.Stations().Interchange(code))
	fmt.Fprintf(&b, "arr      dep      service  days         towards  calls\n")
	for _, point := range t.From(code) {
		held := t.Service(point.Service)
		call := t.Call(point)
		arrive, depart := service.Absent, service.Absent
		if call.HasArrive {
			arrive = call.Arrive.String()
		}
		if call.HasDepart {
			depart = call.Depart.String()
		}
		towards := held.Terminus()
		if !call.HasDepart {
			towards = "(ends)"
		}
		fmt.Fprintf(&b, "%-7s  %-7s  %-7s  %-11s  %-7s  %s %s\n",
			arrive, depart, held.Code, held.Days, towards, held.Name, running(held, week))
	}
	return b.String()
}

func running(held *service.Service, week clock.Weekday) string {
	if held.Days.Runs(week) {
		return ""
	}
	return "(not today)"
}
