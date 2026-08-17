// Package stages breaks an itinerary up into the days it is travelled over.
//
// A journey of four trains and two nights is not read as four trains. It is read as
// what happens on Friday, where the traveller sleeps, and what happens on Saturday.
// So the legs are gathered into stages: a stage is the travelling done between one
// midnight and the next, and a night spent on a train is a stage of its own because
// it is where the traveller sleeps.
//
// A night spent on a train is not the same thing as a berth. A sleeper carries
// couchettes and a supplement and is meant to be slept on; the last train out of
// anywhere on a Saturday night gets in after midnight and carries neither. Both cross
// midnight and only one of them can be booked a bed on, so the two are reported
// differently.
package stages

import (
	"fmt"
	"strings"

	"slowcoach/internal/clock"
	"slowcoach/internal/journey"
	"slowcoach/internal/station"
)

// LongDay is how much travelling in one day this tool calls a long day.
const LongDay = clock.Duration(10 * 60)

// Stage is one day of a journey, or one night spent on a train.
type Stage struct {
	// Number counts the stages from one.
	Number int
	// Day is which day of the journey the stage starts on and Weekday which day of
	// the week that is.
	Day     int
	Weekday clock.Weekday

	From string
	To   string
	// Board is when the first train of the stage leaves and Alight when the last one
	// arrives.
	Board  clock.Stamp
	Alight clock.Stamp

	// Legs is how many trains the stage is made of.
	Legs int
	// Riding is how much of the stage is spent on a train and Changing how much is
	// spent waiting between them.
	Riding   clock.Duration
	Changing clock.Duration

	// Night says the stage is spent travelling past midnight.
	Night bool
	// Berths and Supplement are what the train the night is spent on carries, and are
	// empty for a night spent on a train that carries nothing.
	Berths     []string
	Supplement int
}

// Duration is how long the stage takes.
func (s Stage) Duration() clock.Duration { return s.Alight.Since(s.Board) }

// Long reports whether the stage is more travelling in a day than this tool calls
// reasonable.
func (s Stage) Long() bool { return !s.Night && s.Duration() > LongDay }

// Sleeper reports whether the night is spent on a train with berths on it.
func (s Stage) Sleeper() bool { return s.Night && len(s.Berths) > 0 }

// Split is a journey broken into stages.
type Split struct {
	From string
	To   string
	Day  clock.Weekday

	Stages []Stage
	// Nights is how many of the stages are spent travelling past midnight and Beds
	// how many of those are on a train with berths.
	Nights int
	Beds   int
	// Ashore is how many of the journey's midnights are passed off the train, which
	// is to say how many nights the traveller has to find a room for.
	Ashore int
	// Supplement is what the berths come to.
	Supplement int
	// Longest is the most travelling done in any one day.
	Longest clock.Duration
	// Rough is how many nights are spent travelling with nothing to lie down on.
	Rough int
}

// Days is how many stages are days of travelling rather than nights on a train.
func (s *Split) Days() int { return len(s.Stages) - s.Nights }

// Of breaks a journey into stages.
func Of(j *journey.Journey, stations *station.Set) (*Split, error) {
	if j == nil {
		return nil, fmt.Errorf("there is no journey to break up")
	}
	if j.Len() == 0 {
		return nil, fmt.Errorf("the itinerary holds no train at all")
	}
	out := &Split{From: j.From, To: j.To, Day: j.Day}
	legs := j.Legs()
	at := 0
	for at < len(legs) {
		held := legs[at]
		stage := Stage{
			Number:  len(out.Stages) + 1,
			Day:     held.Board.Day,
			Weekday: j.Day.Plus(held.Board.Day),
			From:    held.From,
			Board:   held.Board,
		}
		if held.Crosses() {
			// A night on a train is a stage of its own, whatever it carries.
			stage.Night = true
			stage.To = held.To
			stage.Alight = held.Alight
			stage.Legs = 1
			stage.Riding = held.Duration()
			if berths := held.Service.Sleeper; berths != nil {
				stage.Berths = berths.Berths
				stage.Supplement = berths.Supplement
			}
			out.Stages = append(out.Stages, stage)
			at++
			continue
		}
		// Otherwise the stage runs on until a leg would cross midnight or start on a
		// later day.
		riding := clock.Duration(0)
		last := held
		for at < len(legs) {
			one := legs[at]
			if one.Board.Day != stage.Day || one.Crosses() {
				break
			}
			riding += one.Duration()
			last = one
			stage.Legs++
			at++
		}
		stage.To = last.To
		stage.Alight = last.Alight
		stage.Riding = riding
		stage.Changing = stage.Duration() - riding
		out.Stages = append(out.Stages, stage)
	}
	for _, stage := range out.Stages {
		if stage.Night {
			out.Nights++
			if stage.Sleeper() {
				out.Beds++
				out.Supplement += stage.Supplement
			} else {
				out.Rough++
			}
			continue
		}
		if stage.Duration() > out.Longest {
			out.Longest = stage.Duration()
		}
	}
	// Every midnight the journey passes is either spent on a train or spent in a bed
	// somewhere, and the ones spent in a bed are the ones that have to be booked.
	out.Ashore = j.Nights() - out.Nights
	if out.Ashore < 0 {
		out.Ashore = 0
	}
	return out, nil
}

// Sound reports whether the stages account for the whole journey, and says where they
// do not.
func (s *Split) Sound(j *journey.Journey) (bool, string) {
	legs := 0
	for _, stage := range s.Stages {
		legs += stage.Legs
	}
	if legs != j.Len() {
		return false, fmt.Sprintf("the stages account for %d of the journey's %d train(s)", legs, j.Len())
	}
	if len(s.Stages) == 0 {
		return false, "the journey broke into no stages at all"
	}
	if s.Stages[0].Board != j.Board() {
		return false, fmt.Sprintf("the first stage leaves at %s and the journey leaves at %s",
			s.Stages[0].Board, j.Board())
	}
	if s.Stages[len(s.Stages)-1].Alight != j.Arrive() {
		return false, fmt.Sprintf("the last stage arrives at %s and the journey arrives at %s",
			s.Stages[len(s.Stages)-1].Alight, j.Arrive())
	}
	for at := 1; at < len(s.Stages); at++ {
		if s.Stages[at-1].To != s.Stages[at].From {
			return false, fmt.Sprintf("stage %d finishes at %s and stage %d starts at %s",
				at, s.Stages[at-1].To, at+1, s.Stages[at].From)
		}
	}
	if s.Nights+s.Ashore != j.Nights() {
		return false, fmt.Sprintf("the stages hold %d night(s) on a train and %d ashore against the %d midnight(s) the journey passes",
			s.Nights, s.Ashore, j.Nights())
	}
	return true, ""
}

// Render prints the stages.
func (s *Split) Render(stations *station.Set) string {
	var b strings.Builder
	fmt.Fprintf(&b, "stages    %s to %s, leaving on a %s\n",
		stations.Name(s.From), stations.Name(s.To), s.Day)
	fmt.Fprintf(&b, "split     %d stage(s): %d day(s) of travelling, %d night(s) on a train and %d ashore\n",
		len(s.Stages), s.Days(), s.Nights, s.Ashore)
	if s.Days() > 0 {
		fmt.Fprintf(&b, "longest   %s of travelling in one day\n", s.Longest)
	} else {
		fmt.Fprintf(&b, "longest   no day of this journey is spent travelling\n")
	}
	if s.Nights > 0 {
		fmt.Fprintf(&b, "berths    %d night(s) with a bed at a supplement of %d, %d without\n",
			s.Beds, s.Supplement, s.Rough)
	}
	if s.Ashore > 0 {
		fmt.Fprintf(&b, "rooms     %d night(s) to find a bed for on the way\n", s.Ashore)
	}
	fmt.Fprintf(&b, "no  day        from  dep      to    arr      trains  takes    kind\n")
	for _, stage := range s.Stages {
		kind := "day"
		switch {
		case stage.Sleeper():
			kind = "night, " + strings.Join(stage.Berths, "/")
		case stage.Night:
			kind = "night, nothing to lie down on"
		case stage.Long():
			kind = "day, a long one"
		}
		fmt.Fprintf(&b, "%-2d  %-9s  %-4s  %-7s  %-4s  %-7s  %5d   %-7s  %s\n",
			stage.Number, stage.Weekday, stage.From, stage.Board, stage.To, stage.Alight,
			stage.Legs, stage.Duration(), kind)
	}
	if s.Rough > 0 {
		fmt.Fprintf(&b, "warning   %d night(s) of this journey are spent on a train with no berth on it\n", s.Rough)
	}
	return b.String()
}
