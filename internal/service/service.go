// Package service holds the trains of a timetable and reads a timetable file.
//
// A service is one train: a code, a name, the days it runs on, and the run of
// stations it calls at with the times it arrives and leaves. The times in the file
// are times of day, so a train that leaves at 19:55 and arrives at 05:20 has crossed
// midnight and nothing in the file says so; the crossing is worked out while the file
// is read, by watching for a time that goes backwards, and every call is then held
// with the day it falls on.
//
// A sleeper carries a supplement and a choice of berth, and a service that is not a
// sleeper carries neither. Plenty of ordinary trains cross midnight without being
// sleepers at all: the last train out of anywhere on a Saturday night gets in after
// twelve and has nothing to lie down on.
package service

import (
	"fmt"
	"sort"
	"strings"

	"slowcoach/internal/calendar"
	"slowcoach/internal/clock"
	"slowcoach/internal/station"
)

// MaxSpan is the most days a single service may run over. Nothing in Europe takes
// three nights.
const MaxSpan = 3

// Absent is what stands in a time column where a train does not arrive or does not
// leave, which is the first and the last call of every service.
const Absent = "-"

// Call is one station a service calls at.
type Call struct {
	Station string
	// Arrive and Depart are meaningful only where HasArrive and HasDepart say so.
	Arrive    clock.Stamp
	Depart    clock.Stamp
	HasArrive bool
	HasDepart bool
	Line      int
}

// Wait is how long the train stands at the station.
func (c Call) Wait() clock.Duration {
	if !c.HasArrive || !c.HasDepart {
		return 0
	}
	return c.Depart.Since(c.Arrive)
}

func (c Call) String() string {
	arrive, depart := Absent, Absent
	if c.HasArrive {
		arrive = c.Arrive.String()
	}
	if c.HasDepart {
		depart = c.Depart.String()
	}
	return fmt.Sprintf("%-4s %6s %6s", c.Station, arrive, depart)
}

// Sleeper is what a night train carries beside its timetable.
type Sleeper struct {
	// Supplement is what a berth costs on top of the fare.
	Supplement int
	// Berths are the kinds of accommodation on the train.
	Berths []string
}

func (s *Sleeper) String() string {
	return fmt.Sprintf("%s at a supplement of %d", strings.Join(s.Berths, ", "), s.Supplement)
}

// Service is one train.
type Service struct {
	Code string
	Name string
	Days calendar.Days
	// Sleeper is what the train carries at night, and is nil for a train that is not
	// a sleeper.
	Sleeper *Sleeper
	Line    int

	calls []Call
}

// Len is how many stations the service calls at.
func (s *Service) Len() int { return len(s.calls) }

// Calls lists them in order, in the caller's own copy.
func (s *Service) Calls() []Call {
	out := make([]Call, len(s.calls))
	copy(out, s.calls)
	return out
}

// Call is one call, counted from nought.
func (s *Service) Call(at int) Call { return s.calls[at] }

// IndexOf is where in the run of calls a station falls, or minus one when the
// service does not call there.
func (s *Service) IndexOf(code string) int {
	code = station.Clean(code)
	for at, held := range s.calls {
		if held.Station == code {
			return at
		}
	}
	return -1
}

// Origin and Terminus are the two ends of the run.
func (s *Service) Origin() string   { return s.calls[0].Station }
func (s *Service) Terminus() string { return s.calls[len(s.calls)-1].Station }

// Depart is when the service leaves its origin and Arrive when it reaches its
// terminus.
func (s *Service) Depart() clock.Stamp { return s.calls[0].Depart }
func (s *Service) Arrive() clock.Stamp { return s.calls[len(s.calls)-1].Arrive }

// Duration is how long the whole run takes.
func (s *Service) Duration() clock.Duration { return s.Arrive().Since(s.Depart()) }

// Span is how many days the run touches, counting the day it starts.
func (s *Service) Span() int { return s.Arrive().Day + 1 }

// Crosses reports whether the service runs past midnight.
func (s *Service) Crosses() bool { return s.Arrive().Day > s.Depart().Day }

// IsSleeper reports whether the service carries berths.
func (s *Service) IsSleeper() bool { return s.Sleeper != nil }

func (s *Service) String() string {
	kind := "day train"
	if s.IsSleeper() {
		kind = "sleeper"
	}
	return fmt.Sprintf("%s %s, %s, %s %s to %s, %s, %s",
		s.Code, s.Name, s.Days, s.Depart(), s.Origin(), s.Terminus(),
		s.Arrive(), kind)
}

// Sheet is a whole timetable as it was read.
type Sheet struct {
	Source string
	Name   string
	About  string

	Stations *station.Set
	services []*Service
	byCode   map[string]*Service
}

// Len is how many services the sheet holds.
func (s *Sheet) Len() int { return len(s.services) }

// At is one service, counted from nought.
func (s *Sheet) At(index int) *Service { return s.services[index] }

// Services lists them in the order the file gave them, in the caller's own copy of
// the list.
func (s *Sheet) Services() []*Service {
	out := make([]*Service, len(s.services))
	copy(out, s.services)
	return out
}

// Of answers with the service of that code, or nil when the sheet has none.
func (s *Sheet) Of(code string) *Service {
	return s.byCode[strings.ToUpper(strings.TrimSpace(code))]
}

// Index is where in the sheet a service falls, or minus one.
func (s *Sheet) Index(code string) int {
	for at, held := range s.services {
		if held == s.Of(code) {
			return at
		}
	}
	return -1
}

// Calls is how many station calls the sheet holds between all its services, which
// is the size of the timetable.
func (s *Sheet) Calls() int {
	n := 0
	for _, held := range s.services {
		n += held.Len()
	}
	return n
}

// Sleepers is how many of the services carry berths.
func (s *Sheet) Sleepers() int {
	n := 0
	for _, held := range s.services {
		if held.IsSleeper() {
			n++
		}
	}
	return n
}

// Overnight is how many of the services run past midnight, whether or not they
// carry berths.
func (s *Sheet) Overnight() int {
	n := 0
	for _, held := range s.services {
		if held.Crosses() {
			n++
		}
	}
	return n
}

// Called lists every station any service calls at, in code order, whether or not the
// timetable lists it among its stations.
func (s *Sheet) Called() []string {
	seen := make(map[string]bool)
	var out []string
	for _, held := range s.services {
		for _, call := range held.calls {
			if !seen[call.Station] {
				seen[call.Station] = true
				out = append(out, call.Station)
			}
		}
	}
	sort.Strings(out)
	return out
}

// Unlisted lists the stations that are called at and that the timetable does not
// list among its stations, in code order.
func (s *Sheet) Unlisted() []string {
	var out []string
	for _, code := range s.Called() {
		if !s.Stations.Lists(code) {
			out = append(out, code)
		}
	}
	return out
}

// Render prints what the sheet holds.
func (s *Sheet) Render() string {
	var b strings.Builder
	fmt.Fprintf(&b, "sheet     %s\n", s.Name)
	if s.About != "" {
		fmt.Fprintf(&b, "about     %s\n", s.About)
	}
	fmt.Fprintf(&b, "source    %s\n", s.Source)
	fmt.Fprintf(&b, "services  %d, calling %d time(s) between them\n", s.Len(), s.Calls())
	fmt.Fprintf(&b, "called    %d station(s), of which %d are not listed: %s\n",
		len(s.Called()), len(s.Unlisted()), unlisted(s.Unlisted()))
	fmt.Fprintf(&b, "night     %d service(s) run past midnight, %d of them with berths\n",
		s.Overnight(), s.Sleepers())
	fmt.Fprint(&b, s.Stations.Render())
	return b.String()
}

func unlisted(codes []string) string {
	if len(codes) == 0 {
		return "none"
	}
	return strings.Join(codes, ", ")
}

// RenderServices prints the services with their running days.
func (s *Sheet) RenderServices() string {
	var b strings.Builder
	fmt.Fprintf(&b, "code    days         dep      from  to    arr      calls  run      kind\n")
	for _, held := range s.services {
		kind := "day"
		if held.IsSleeper() {
			kind = "sleeper"
		}
		fmt.Fprintf(&b, "%-6s  %-11s  %-7s  %-4s  %-4s  %-7s  %5d  %-7s  %s\n",
			held.Code, held.Days, held.Depart(), held.Origin(), held.Terminus(),
			held.Arrive(), held.Len(), held.Duration(), kind)
	}
	return b.String()
}
