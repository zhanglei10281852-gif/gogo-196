// Package journey holds an itinerary and checks it against the timetable it came
// from.
//
// An itinerary is a run of legs: catch this train here, get off there, catch that one.
// Three things have to hold for it to be a journey somebody could make, and none of
// them is implied by the arithmetic that produced it. The legs have to join up. Each
// train has to run on the day it is caught on, which for a journey that runs past
// midnight is not the day the journey started. And every change has to leave enough
// time to make it: the minutes between getting off and getting on have to be at least
// what the station takes.
//
// That last one is why an itinerary is checked at all rather than trusted. A planner
// works in minutes and a station is a building with stairs in it, and the difference
// between the two is where a journey is lost.
package journey

import (
	"fmt"
	"strings"

	"slowcoach/internal/clock"
	"slowcoach/internal/service"
	"slowcoach/internal/station"
)

// Leg is one train, caught at one station and left at another.
type Leg struct {
	Service *service.Service
	From    string
	To      string
	// Board is when the train leaves the station it is caught at, and Alight when it
	// reaches the station it is left at, both counted in days from the start of the
	// journey.
	Board  clock.Stamp
	Alight clock.Stamp
}

// Duration is how long the leg takes.
func (l Leg) Duration() clock.Duration { return l.Alight.Since(l.Board) }

// Crosses reports whether the leg is spent travelling past midnight.
func (l Leg) Crosses() bool { return l.Alight.Day > l.Board.Day }

// Sleeper reports whether the train the leg is on carries berths.
func (l Leg) Sleeper() bool { return l.Service != nil && l.Service.IsSleeper() }

func (l Leg) String() string {
	return fmt.Sprintf("%s %s %s to %s %s", l.Service.Code, l.From, l.Board, l.To, l.Alight)
}

// Journey is a whole itinerary.
type Journey struct {
	From string
	To   string
	// Day is the day of the week the journey starts on, which is the day every leg's
	// day count is measured from.
	Day clock.Weekday
	// Asked is the time of day the traveller wanted to leave after.
	Asked clock.Minutes

	legs []Leg
}

// New makes a journey out of a run of legs, which it takes a copy of.
func New(from, to string, day clock.Weekday, asked clock.Minutes, legs []Leg) *Journey {
	held := make([]Leg, len(legs))
	copy(held, legs)
	return &Journey{
		From:  station.Clean(from),
		To:    station.Clean(to),
		Day:   day,
		Asked: asked,
		legs:  held,
	}
}

// Len is how many trains the journey is made of.
func (j *Journey) Len() int { return len(j.legs) }

// Legs lists them in order, in the caller's own copy.
func (j *Journey) Legs() []Leg {
	out := make([]Leg, len(j.legs))
	copy(out, j.legs)
	return out
}

// At is one leg, counted from nought.
func (j *Journey) At(index int) Leg { return j.legs[index] }

// Changes is how many times the traveller gets off one train and onto another.
func (j *Journey) Changes() int {
	if len(j.legs) == 0 {
		return 0
	}
	return len(j.legs) - 1
}

// Board is when the journey starts and Arrive when it finishes.
func (j *Journey) Board() clock.Stamp {
	if len(j.legs) == 0 {
		return clock.NewStamp(0, j.Asked)
	}
	return j.legs[0].Board
}

func (j *Journey) Arrive() clock.Stamp {
	if len(j.legs) == 0 {
		return clock.NewStamp(0, j.Asked)
	}
	return j.legs[len(j.legs)-1].Alight
}

// Duration is how long the journey takes from the first train leaving to the last
// one arriving.
func (j *Journey) Duration() clock.Duration { return j.Arrive().Since(j.Board()) }

// Wait is how long the traveller waits before the first train leaves.
func (j *Journey) Wait() clock.Duration {
	return j.Board().Since(clock.NewStamp(0, j.Asked))
}

// Riding is how much of the journey is spent on a train.
func (j *Journey) Riding() clock.Duration {
	total := clock.Duration(0)
	for _, held := range j.legs {
		total += held.Duration()
	}
	return total
}

// Changing is how much of the journey is spent at stations between trains.
func (j *Journey) Changing() clock.Duration { return j.Duration() - j.Riding() }

// Nights is how many midnights the journey passes.
func (j *Journey) Nights() int { return j.Arrive().Day - j.Board().Day }

// Sleepers is how many of the legs are on a train with berths.
func (j *Journey) Sleepers() int {
	n := 0
	for _, held := range j.legs {
		if held.Sleeper() {
			n++
		}
	}
	return n
}

// Supplement is what the berths on the journey come to.
func (j *Journey) Supplement() int {
	total := 0
	for _, held := range j.legs {
		if held.Sleeper() {
			total += held.Service.Sleeper.Supplement
		}
	}
	return total
}

// Same reports whether two journeys are the same itinerary, train for train.
func (j *Journey) Same(other *Journey) bool {
	if other == nil || j.Len() != other.Len() {
		return false
	}
	if j.From != other.From || j.To != other.To || j.Day != other.Day {
		return false
	}
	for at := range j.legs {
		one, two := j.legs[at], other.legs[at]
		if one.Service != two.Service || one.From != two.From || one.To != two.To ||
			!one.Board.Equal(two.Board) || !one.Alight.Equal(two.Alight) {
			return false
		}
	}
	return true
}

// Check reports whether the itinerary is a journey somebody could make, and says
// what is wrong with the first thing that is not.
func (j *Journey) Check(stations *station.Set) (bool, string) {
	if len(j.legs) == 0 {
		return false, "the itinerary holds no train at all"
	}
	if j.legs[0].From != j.From {
		return false, fmt.Sprintf("the journey is from %s and its first train is caught at %s",
			j.From, j.legs[0].From)
	}
	if j.legs[len(j.legs)-1].To != j.To {
		return false, fmt.Sprintf("the journey is to %s and its last train is left at %s",
			j.To, j.legs[len(j.legs)-1].To)
	}
	for at, held := range j.legs {
		if held.Service == nil {
			return false, fmt.Sprintf("leg %d is on no train", at+1)
		}
		// The train has to run on the day the traveller catches it, which for a leg
		// boarded after a night on the way is not the day the journey began.
		when := j.Day.Plus(held.Board.Day)
		if !held.Service.Days.Runs(when) {
			return false, fmt.Sprintf("leg %d, the %s %s, runs %s and is caught on a %s",
				at+1, held.Board, held.Service.Code, held.Service.Days.Long(), when)
		}
		from := held.Service.IndexOf(held.From)
		to := held.Service.IndexOf(held.To)
		switch {
		case from < 0:
			return false, fmt.Sprintf("leg %d is on %s, which does not call at %s",
				at+1, held.Service.Code, held.From)
		case to < 0:
			return false, fmt.Sprintf("leg %d is on %s, which does not call at %s",
				at+1, held.Service.Code, held.To)
		case to <= from:
			return false, fmt.Sprintf("leg %d rides %s from %s to %s, which is the way it came",
				at+1, held.Service.Code, held.From, held.To)
		}
		if got := held.Service.Call(from).Depart.At; got != held.Board.At {
			return false, fmt.Sprintf("leg %d is caught at %s and %s leaves %s at %s",
				at+1, held.Board, held.Service.Code, held.From, got)
		}
		if got := held.Service.Call(to).Arrive.At; got != held.Alight.At {
			return false, fmt.Sprintf("leg %d is left at %s and %s reaches %s at %s",
				at+1, held.Alight, held.Service.Code, held.To, got)
		}
		if !held.Alight.After(held.Board) {
			return false, fmt.Sprintf("leg %d is caught at %s and left at %s",
				at+1, held.Board, held.Alight)
		}
		if at == 0 {
			continue
		}
		before := j.legs[at-1]
		if before.To != held.From {
			return false, fmt.Sprintf("leg %d is left at %s and leg %d is caught at %s",
				at, before.To, at+1, held.From)
		}
		need := stations.Interchange(held.From)
		if got := held.Board.Since(before.Alight); got < need {
			return false, fmt.Sprintf("the change at %s allows %s and %s takes %s",
				held.From, got, stations.Name(held.From), need)
		}
	}
	return true, ""
}

// Render prints the itinerary.
func (j *Journey) Render(stations *station.Set) string {
	var b strings.Builder
	fmt.Fprintf(&b, "journey   %s to %s, leaving %s after %s\n",
		stations.Name(j.From), stations.Name(j.To), j.Day, j.Asked)
	if len(j.legs) == 0 {
		fmt.Fprintf(&b, "nothing   there is no itinerary\n")
		return b.String()
	}
	fmt.Fprintf(&b, "depart    %s on %s\n", j.Board(), j.Day.Plus(j.Board().Day))
	fmt.Fprintf(&b, "arrive    %s on %s\n", j.Arrive(), j.Day.Plus(j.Arrive().Day))
	fmt.Fprintf(&b, "takes     %s, of which %s riding and %s changing\n",
		j.Duration(), j.Riding(), j.Changing())
	fmt.Fprintf(&b, "changes   %d, over %d night(s)\n", j.Changes(), j.Nights())
	if j.Sleepers() > 0 {
		fmt.Fprintf(&b, "berths    %d sleeper leg(s), supplement %d\n", j.Sleepers(), j.Supplement())
	}
	fmt.Fprintf(&b, "leg  dep      from  arr      to    service  days         takes    wait\n")
	for at, held := range j.legs {
		wait := ""
		if at > 0 {
			wait = held.Board.Since(j.legs[at-1].Alight).String()
		}
		fmt.Fprintf(&b, "%-3d  %-7s  %-4s  %-7s  %-4s  %-7s  %-11s  %-7s  %s\n",
			at+1, held.Board, held.From, held.Alight, held.To,
			held.Service.Code, held.Service.Days, held.Duration(), wait)
	}
	for _, held := range j.legs {
		if held.Sleeper() {
			fmt.Fprintf(&b, "sleeper   %s carries %s\n", held.Service.Code, held.Service.Sleeper)
		}
	}
	return b.String()
}
