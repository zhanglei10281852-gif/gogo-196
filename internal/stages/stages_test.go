package stages

import (
	"strings"
	"testing"

	"slowcoach/internal/clock"
	"slowcoach/internal/dataset"
	"slowcoach/internal/journey"
	"slowcoach/internal/plan"
	"slowcoach/internal/service"
	"slowcoach/internal/station"
	"slowcoach/internal/timetable"
)

func table(t *testing.T, name string) *timetable.Table {
	t.Helper()
	held := dataset.Of(name)
	if held == nil {
		t.Fatalf("there is no timetable called %s", name)
	}
	sheet, err := service.ParseString(held.Name, held.Data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	built, err := timetable.Build(sheet)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return built
}

func split(t *testing.T, name, from, to string, day clock.Weekday, depart int) (*journey.Journey, *Split, *station.Set) {
	t.Helper()
	tt := table(t, name)
	held, err := plan.Plan(tt, from, to, plan.Options{
		Day: day, Depart: clock.Minutes(depart), Changes: plan.DefaultChanges,
	})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	got, err := Of(held, tt.Stations())
	if err != nil {
		t.Fatalf("Of: %v", err)
	}
	return held, got, tt.Stations()
}

func TestAJourneyInsideOneDayIsOneStage(t *testing.T) {
	j, got, stations := split(t, "island", "har", "sum", clock.Monday, 8*60)
	if len(got.Stages) != 1 {
		t.Fatalf("%d stages, want 1", len(got.Stages))
	}
	held := got.Stages[0]
	if held.Number != 1 || held.Day != 0 || held.Weekday != clock.Monday {
		t.Fatalf("the stage is %+v", held)
	}
	if held.From != "har" || held.To != "sum" || held.Legs != 1 {
		t.Fatalf("the stage is %+v", held)
	}
	if held.Night || held.Sleeper() || held.Long() {
		t.Fatalf("the stage is %+v", held)
	}
	if got.Days() != 1 || got.Nights != 0 || got.Ashore != 0 || got.Rough != 0 {
		t.Fatalf("days=%d nights=%d ashore=%d rough=%d",
			got.Days(), got.Nights, got.Ashore, got.Rough)
	}
	if held := got.Longest.String(); held != "1h20" {
		t.Fatalf("the longest day is %s", held)
	}
	if ok, why := got.Sound(j); !ok {
		t.Fatalf("the stages do not account for the journey: %s", why)
	}
	if !strings.Contains(got.Render(stations), "split     1 stage(s): 1 day(s) of travelling, 0 night(s) on a train and 0 ashore") {
		t.Fatalf("the report reads:\n%s", got.Render(stations))
	}
}

// TestANightOnASleeperIsAStageOfItsOwn covers where the traveller sleeps. A night
// train is not part of the day before it or the day after it: it is where the bed is.
func TestANightOnASleeperIsAStageOfItsOwn(t *testing.T) {
	j, got, stations := split(t, "europe", "par", "vie", clock.Monday, 18*60)
	if len(got.Stages) != 1 {
		t.Fatalf("%d stages, want 1", len(got.Stages))
	}
	held := got.Stages[0]
	if !held.Night || !held.Sleeper() {
		t.Fatalf("the stage is %+v", held)
	}
	if got := strings.Join(held.Berths, ","); got != "couchette,sleeper,seat" {
		t.Fatalf("the berths are %q", got)
	}
	if held.Supplement != 39 {
		t.Fatalf("the supplement is %d", held.Supplement)
	}
	if held.Weekday != clock.Monday || held.Day != 0 {
		t.Fatalf("the night starts on %s, day %d", held.Weekday, held.Day)
	}
	if got.Nights != 1 || got.Beds != 1 || got.Rough != 0 || got.Ashore != 0 {
		t.Fatalf("nights=%d beds=%d rough=%d ashore=%d",
			got.Nights, got.Beds, got.Rough, got.Ashore)
	}
	if got.Days() != 0 {
		t.Fatalf("%d days of travelling", got.Days())
	}
	if got.Supplement != 39 {
		t.Fatalf("the supplement comes to %d", got.Supplement)
	}
	if ok, why := got.Sound(j); !ok {
		t.Fatalf("the stages do not account for the journey: %s", why)
	}
	rendered := got.Render(stations)
	for _, want := range []string{
		"split     1 stage(s): 0 day(s) of travelling, 1 night(s) on a train and 0 ashore",
		"longest   no day of this journey is spent travelling",
		"berths    1 night(s) with a bed at a supplement of 39, 0 without",
		"night, couchette/sleeper/seat",
	} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("the report says nothing about %q:\n%s", want, rendered)
		}
	}
	if strings.Contains(rendered, "no berth on it") {
		t.Fatalf("a sleeper was reported as having nothing to lie down on:\n%s", rendered)
	}
}

// TestANightSpentInABedSomewhereIsCountedToo covers the midnights a journey passes
// without being on a train. Milan to Budapest is two days of travelling with a night
// in Munich in the middle, and that night has to be booked.
func TestANightSpentInABedSomewhereIsCountedToo(t *testing.T) {
	j, got, stations := split(t, "europe", "mil", "bud", clock.Wednesday, 6*60)
	if len(got.Stages) != 2 {
		t.Fatalf("%d stages, want 2", len(got.Stages))
	}
	if got.Days() != 2 || got.Nights != 0 || got.Ashore != 1 {
		t.Fatalf("days=%d nights=%d ashore=%d", got.Days(), got.Nights, got.Ashore)
	}
	first, second := got.Stages[0], got.Stages[1]
	if first.Weekday != clock.Wednesday || second.Weekday != clock.Thursday {
		t.Fatalf("the two days are %s and %s", first.Weekday, second.Weekday)
	}
	if first.From != "mil" || first.To != "muc" || first.Legs != 2 {
		t.Fatalf("the first day is %+v", first)
	}
	if second.From != "muc" || second.To != "bud" || second.Legs != 2 {
		t.Fatalf("the second day is %+v", second)
	}
	if !first.Long() {
		t.Fatalf("%s of travelling was not called a long day", first.Duration())
	}
	if second.Long() {
		t.Fatalf("%s of travelling was called a long day", second.Duration())
	}
	if held := got.Longest.String(); held != "13h44" {
		t.Fatalf("the longest day is %s", held)
	}
	if ok, why := got.Sound(j); !ok {
		t.Fatalf("the stages do not account for the journey: %s", why)
	}
	rendered := got.Render(stations)
	for _, want := range []string{
		"split     2 stage(s): 2 day(s) of travelling, 0 night(s) on a train and 1 ashore",
		"longest   13h44 of travelling in one day",
		"rooms     1 night(s) to find a bed for on the way",
		"day, a long one",
	} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("the report says nothing about %q:\n%s", want, rendered)
		}
	}
}

func TestAJourneyOfSeveralTrainsAndANightOnOne(t *testing.T) {
	j, got, stations := split(t, "europe", "lon", "bud", clock.Monday, 7*60)
	if j.Len() != 4 {
		t.Fatalf("%d legs", j.Len())
	}
	// Three trains across the Monday and then the sleeper into Budapest.
	if len(got.Stages) != 2 {
		t.Fatalf("%d stages, want 2", len(got.Stages))
	}
	day, night := got.Stages[0], got.Stages[1]
	if day.Night || day.Legs != 3 || day.From != "lon" || day.To != "muc" {
		t.Fatalf("the day is %+v", day)
	}
	if !night.Night || !night.Sleeper() || night.Legs != 1 {
		t.Fatalf("the night is %+v", night)
	}
	if night.From != "muc" || night.To != "bud" {
		t.Fatalf("the night runs %s to %s", night.From, night.To)
	}
	if got.Nights != 1 || got.Beds != 1 || got.Ashore != 0 || got.Rough != 0 {
		t.Fatalf("nights=%d beds=%d ashore=%d rough=%d",
			got.Nights, got.Beds, got.Ashore, got.Rough)
	}
	if got.Supplement != 45 {
		t.Fatalf("the supplement comes to %d", got.Supplement)
	}
	if ok, why := got.Sound(j); !ok {
		t.Fatalf("the stages do not account for the journey: %s", why)
	}
	if !strings.Contains(got.Render(stations), "night, couchette/sleeper") {
		t.Fatalf("the report reads:\n%s", got.Render(stations))
	}
}

func TestOfRefusesWhatItCannotBreakUp(t *testing.T) {
	if _, err := Of(nil, nil); err == nil {
		t.Fatalf("nothing at all was broken into stages")
	}
	tt := table(t, "island")
	empty := journey.New("har", "sum", clock.Monday, clock.Minutes(600), nil)
	if _, err := Of(empty, tt.Stations()); err == nil ||
		!strings.Contains(err.Error(), "no train at all") {
		t.Fatalf("an empty itinerary gave %v", err)
	}
}

func TestSoundFindsStagesThatDoNotAddUp(t *testing.T) {
	j, got, _ := split(t, "europe", "mil", "bud", clock.Wednesday, 6*60)
	if ok, _ := got.Sound(j); !ok {
		t.Fatalf("the stages of a sound journey do not add up")
	}
	// Losing a train from a stage is noticed.
	broken := *got
	broken.Stages = append([]Stage{}, got.Stages...)
	broken.Stages[0].Legs--
	if ok, why := broken.Sound(j); ok || !strings.Contains(why, "account for 3 of the journey's 4") {
		t.Fatalf("%v %q", ok, why)
	}
	// So is a stage that does not start where the one before it finished.
	broken = *got
	broken.Stages = append([]Stage{}, got.Stages...)
	broken.Stages[1].From = "zzz"
	if ok, why := broken.Sound(j); ok || !strings.Contains(why, "stage 1 finishes at muc and stage 2 starts at zzz") {
		t.Fatalf("%v %q", ok, why)
	}
	// And so is a count of nights that does not match the midnights the journey passes.
	broken = *got
	broken.Stages = append([]Stage{}, got.Stages...)
	broken.Ashore = 0
	if ok, why := broken.Sound(j); ok || !strings.Contains(why, "midnight(s) the journey passes") {
		t.Fatalf("%v %q", ok, why)
	}
	// A split with no stages at all accounts for nothing.
	broken = *got
	broken.Stages = nil
	if ok, _ := broken.Sound(j); ok {
		t.Fatalf("no stages at all accounted for the journey")
	}
}

func TestLongDayIsTheFigureItSaysItIs(t *testing.T) {
	if LongDay != clock.Duration(600) {
		t.Fatalf("a long day is %s", LongDay)
	}
}
