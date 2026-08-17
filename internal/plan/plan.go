// Package plan works out how to get from one station to another.
//
// The search is done in rounds, one round per train caught, which is what makes a
// limit on the number of changes something the search can honour rather than something
// it has to be talked out of afterwards. Each round takes the stations reached in the
// round before, works out the earliest moment the traveller is ready to leave each of
// them, and rides every train that leaves at or after that moment to every station
// further along its run.
//
// Being ready to leave is not the same as having arrived. A traveller who has just got
// off a train has to get across the station, and how long that takes is a property of
// the station being changed at and of nothing else: the twenty minutes it takes to
// cross Munich are twenty minutes whether the journey began in London or next door.
// The station the journey started from is a special case only in that nobody has to
// change there.
package plan

import (
	"fmt"
	"sort"

	"slowcoach/internal/clock"
	"slowcoach/internal/journey"
	"slowcoach/internal/station"
	"slowcoach/internal/timetable"
)

// DefaultChanges is how many changes a journey may have when the traveller does not
// say.
const DefaultChanges = 4

// MaxChanges is the most changes this tool will search over.
const MaxChanges = 8

// MaxDays is how far ahead the search will look. Nothing in a printed timetable
// needs more.
const MaxDays = 3

// Options is what the traveller asked for.
type Options struct {
	// Day is the day of the week the journey starts on.
	Day clock.Weekday
	// Depart is the time of day the traveller is ready to leave after.
	Depart clock.Minutes
	// Changes is the most changes the journey may have.
	Changes int
}

// Plan works out the earliest arrival from one station to another.
func Plan(t *timetable.Table, from, to string, o Options) (*journey.Journey, error) {
	if t == nil {
		return nil, fmt.Errorf("there is no timetable to plan across")
	}
	from = station.Clean(from)
	to = station.Clean(to)
	stations := t.Stations()
	switch {
	case from == "":
		return nil, fmt.Errorf("there is nowhere to start from")
	case to == "":
		return nil, fmt.Errorf("there is nowhere to go to")
	case from == to:
		return nil, fmt.Errorf("%s is where the journey starts and where it ends", stations.Name(from))
	case t.Count(from) == 0:
		return nil, fmt.Errorf("no service in this timetable calls at %s", from)
	case t.Count(to) == 0:
		return nil, fmt.Errorf("no service in this timetable calls at %s", to)
	}
	changes := o.Changes
	if changes < 0 {
		changes = 0
	}
	if changes > MaxChanges {
		return nil, fmt.Errorf("a journey with %d change(s) is more than this tool will search over, which is %d",
			changes, MaxChanges)
	}

	best := map[string]clock.Stamp{from: clock.NewStamp(0, o.Depart)}
	depth := map[string]int{from: 0}
	parent := map[string]journey.Leg{}
	frontier := []string{from}

	for round := 1; round <= changes+1 && len(frontier) > 0; round++ {
		var next []string
		for _, here := range frontier {
			arrived := best[here]
			if depth[here]+1 > changes+1 {
				continue
			}
			// The traveller is ready to leave once they have crossed the station they
			// are changing at. Nobody changes at the station they started from.
			ready := arrived
			if depth[here] > 0 {
				ready = arrived.Add(stations.Interchange(here))
			}
			for _, dep := range t.Departures(here, ready, o.Day) {
				if dep.When.Day >= MaxDays {
					continue
				}
				held := t.Service(dep.Point.Service)
				// The service's own times are counted from the day it leaves its
				// origin, and the day this traveller catches it need not be that day.
				offset := dep.When.Day - held.Call(dep.Point.Call).Depart.Day
				for at := dep.Point.Call + 1; at < held.Len(); at++ {
					call := held.Call(at)
					if !call.HasArrive {
						continue
					}
					reach := clock.NewStamp(call.Arrive.Day+offset, call.Arrive.At)
					if reach.Day >= MaxDays {
						continue
					}
					if got, ok := best[call.Station]; ok && !reach.Before(got) {
						continue
					}
					best[call.Station] = reach
					depth[call.Station] = depth[here] + 1
					parent[call.Station] = journey.Leg{
						Service: held,
						From:    here,
						To:      call.Station,
						Board:   dep.When,
						Alight:  reach,
					}
					next = append(next, call.Station)
				}
			}
		}
		frontier = tidy(next)
	}

	if _, ok := best[to]; !ok {
		return nil, fmt.Errorf("there is no way from %s to %s on a %s after %s with %d change(s) or fewer",
			stations.Name(from), stations.Name(to), o.Day, o.Depart, changes)
	}
	legs, err := trace(parent, from, to, changes)
	if err != nil {
		return nil, err
	}
	return journey.New(from, to, o.Day, o.Depart, legs), nil
}

// trace follows the legs back from the destination to the start and answers with them
// the right way round.
func trace(parent map[string]journey.Leg, from, to string, changes int) ([]journey.Leg, error) {
	var backwards []journey.Leg
	here := to
	for here != from {
		held, ok := parent[here]
		if !ok {
			return nil, fmt.Errorf("the itinerary breaks off at %s", here)
		}
		backwards = append(backwards, held)
		if len(backwards) > changes+1 {
			return nil, fmt.Errorf("the itinerary runs to more than %d train(s)", changes+1)
		}
		here = held.From
	}
	out := make([]journey.Leg, 0, len(backwards))
	for at := len(backwards) - 1; at >= 0; at-- {
		out = append(out, backwards[at])
	}
	return out, nil
}

// tidy puts a frontier in order and drops the stations named twice, so that a search
// runs the same way every time.
func tidy(held []string) []string {
	sort.Strings(held)
	out := held[:0]
	for at, code := range held {
		if at > 0 && held[at-1] == code {
			continue
		}
		out = append(out, code)
	}
	return out
}
