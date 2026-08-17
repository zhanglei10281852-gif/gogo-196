package plan

import (
	"fmt"
	"strings"
	"testing"

	"slowcoach/internal/clock"
	"slowcoach/internal/dataset"
	"slowcoach/internal/journey"
	"slowcoach/internal/service"
	"slowcoach/internal/timetable"
)

func build(t *testing.T, text string) *timetable.Table {
	t.Helper()
	sheet, err := service.ParseString("line.dat", text)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	held, err := timetable.Build(sheet)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return held
}

func shelf(t *testing.T, name string) *timetable.Table {
	t.Helper()
	held := dataset.Of(name)
	if held == nil {
		t.Fatalf("there is no timetable called %s", name)
	}
	return build(t, held.Data)
}

// route writes an itinerary out as the trains it is made of, so that a whole answer
// can be compared in one line.
func route(j *journey.Journey) string {
	var out []string
	for _, held := range j.Legs() {
		out = append(out, fmt.Sprintf("%s %s %s-%s %s",
			held.Service.Code, held.Board, held.From, held.To, held.Alight))
	}
	return strings.Join(out, " | ")
}

func TestPlanFindsTheEarliestArrival(t *testing.T) {
	tt := shelf(t, "island")
	got, err := Plan(tt, "har", "sum", Options{
		Day: clock.Monday, Depart: clock.Minutes(8 * 60), Changes: DefaultChanges,
	})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if want := "R1 09:00 har-sum 10:20"; route(got) != want {
		t.Fatalf("the itinerary is %q, want %q", route(got), want)
	}
	if got.Len() != 1 || got.Changes() != 0 {
		t.Fatalf("%d legs and %d changes", got.Len(), got.Changes())
	}
	if ok, why := got.Check(tt.Stations()); !ok {
		t.Fatalf("the itinerary is unusable: %s", why)
	}
	// The other way along the line is another train.
	got, err = Plan(tt, "sum", "har", Options{
		Day: clock.Monday, Depart: clock.Minutes(8 * 60), Changes: DefaultChanges,
	})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if want := "R2 11:00 sum-har 12:20"; route(got) != want {
		t.Fatalf("the itinerary is %q, want %q", route(got), want)
	}
	// A weekend train is there on a Saturday and not on a Monday.
	got, err = Plan(tt, "har", "sum", Options{
		Day: clock.Saturday, Depart: clock.Minutes(12 * 60), Changes: DefaultChanges,
	})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if want := "R3 14:00 har-sum 15:10"; route(got) != want {
		t.Fatalf("the itinerary is %q, want %q", route(got), want)
	}
	// On a Monday afternoon the only way up is tomorrow morning's railcar.
	got, err = Plan(tt, "har", "sum", Options{
		Day: clock.Monday, Depart: clock.Minutes(12 * 60), Changes: DefaultChanges,
	})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if want := "R1 09:00+1 har-sum 10:20+1"; route(got) != want {
		t.Fatalf("the itinerary is %q, want %q", route(got), want)
	}
	if got.Nights() != 0 {
		t.Fatalf("%d nights on a journey that starts tomorrow", got.Nights())
	}
	if got.Board().Day != 1 {
		t.Fatalf("it leaves on day %d", got.Board().Day)
	}
}

func TestPlanChangesTrainsWhereItHasTo(t *testing.T) {
	tt := shelf(t, "europe")
	got, err := Plan(tt, "lon", "muc", Options{
		Day: clock.Monday, Depart: clock.Minutes(7 * 60), Changes: DefaultChanges,
	})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	want := "ES9145 09:16 lon-bxl 12:05 | TH9435 12:25 bxl-col 14:15 | IC118 14:45 col-muc 18:35"
	if route(got) != want {
		t.Fatalf("the itinerary is:\n%s\nwant:\n%s", route(got), want)
	}
	if got.Changes() != 2 {
		t.Fatalf("%d changes", got.Changes())
	}
	if ok, why := got.Check(tt.Stations()); !ok {
		t.Fatalf("the itinerary is unusable: %s", why)
	}
	// With no changes allowed there is no way at all.
	if _, err := Plan(tt, "lon", "muc", Options{
		Day: clock.Monday, Depart: clock.Minutes(7 * 60), Changes: 0,
	}); err == nil {
		t.Fatalf("London to Munich came out as a through train")
	}
	// With one change allowed it is still out of reach, because the way there is three
	// trains.
	if _, err := Plan(tt, "lon", "muc", Options{
		Day: clock.Monday, Depart: clock.Minutes(7 * 60), Changes: 1,
	}); err == nil {
		t.Fatalf("London to Munich came out in two trains")
	}
	// A through train is found with no changes allowed at all.
	got, err = Plan(tt, "lon", "par", Options{
		Day: clock.Monday, Depart: clock.Minutes(7 * 60), Changes: 0,
	})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if want := "ES9004 08:31 lon-par 11:47"; route(got) != want {
		t.Fatalf("the itinerary is %q, want %q", route(got), want)
	}
}

// TestTheTimeToChangeBelongsToTheStationBeingChangedAt covers the difference between
// having arrived and being ready to leave. Eurostar gets into Paris at 11:47 and the
// 12:22 leaves from the other side of the city: thirty-five minutes is not a
// connection, and the timetable says Paris takes forty-five. London takes
// twenty-five, and London has nothing to do with it.
func TestTheTimeToChangeBelongsToTheStationBeingChangedAt(t *testing.T) {
	tt := shelf(t, "europe")
	stations := tt.Stations()
	if got := stations.Interchange("par"); got != clock.Duration(45) {
		t.Fatalf("Paris takes %s to change at", got)
	}
	if got := stations.Interchange("lon"); got != clock.Duration(25) {
		t.Fatalf("London takes %s to change at", got)
	}
	got, err := Plan(tt, "lon", "zur", Options{
		Day: clock.Monday, Depart: clock.Minutes(7 * 60), Changes: DefaultChanges,
	})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	want := "ES9004 08:31 lon-par 11:47 | TG9215 16:20 par-zur 20:26"
	if route(got) != want {
		t.Fatalf("the itinerary is:\n%s\nwant:\n%s", route(got), want)
	}
	if got := got.Arrive().String(); got != "20:26" {
		t.Fatalf("it arrives at %s", got)
	}
	// Which is to say the 12:22 was not offered, though it leaves after the traveller
	// has arrived and after London's twenty-five minutes are up.
	if strings.Contains(route(got), "TG9203") {
		t.Fatalf("the 12:22 out of Paris was offered off a train that gets in at 11:47")
	}
	if ok, why := got.Check(tt.Stations()); !ok {
		t.Fatalf("the itinerary is unusable: %s", why)
	}
	// Nobody changes at the station they start from, so the first train of a journey
	// may leave the moment the traveller is ready.
	first, err := Plan(tt, "par", "zur", Options{
		Day: clock.Monday, Depart: clock.Minutes(12*60 + 22), Changes: 0,
	})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if want := "TG9203 12:22 par-zur 16:26"; route(first) != want {
		t.Fatalf("the itinerary is %q, want %q", route(first), want)
	}
}

func TestPlanRidesThroughTheNight(t *testing.T) {
	tt := shelf(t, "europe")
	got, err := Plan(tt, "par", "vie", Options{
		Day: clock.Monday, Depart: clock.Minutes(18 * 60), Changes: DefaultChanges,
	})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if want := "NJ421 19:16 par-vie 11:32+1"; route(got) != want {
		t.Fatalf("the itinerary is %q, want %q", route(got), want)
	}
	if got.Nights() != 1 || got.Sleepers() != 1 || got.Supplement() != 39 {
		t.Fatalf("nights=%d sleepers=%d supplement=%d",
			got.Nights(), got.Sleepers(), got.Supplement())
	}
	if ok, why := got.Check(tt.Stations()); !ok {
		t.Fatalf("the itinerary is unusable: %s", why)
	}
	// A departures board covers the next twenty-four hours and no further, so a
	// traveller ready on a Tuesday evening cannot be put on a train that runs Mondays,
	// Wednesdays and Fridays: the next one is twenty-five hours off.
	if _, err := Plan(tt, "par", "vie", Options{
		Day: clock.Tuesday, Depart: clock.Minutes(18 * 60), Changes: 0,
	}); err == nil {
		t.Fatalf("a Tuesday evening traveller was put on a Wednesday sleeper")
	}
	// Ready half an hour later on the Tuesday, the same traveller catches it on the
	// Wednesday, because by then it is inside the day the board covers.
	got, err = Plan(tt, "par", "vie", Options{
		Day: clock.Tuesday, Depart: clock.Minutes(19*60 + 30), Changes: 0,
	})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	if want := "NJ421 19:16+1 par-vie 11:32+2"; route(got) != want {
		t.Fatalf("the itinerary is %q, want %q", route(got), want)
	}
	if got.Board().Day != 1 || got.Arrive().Day != 2 {
		t.Fatalf("it leaves on day %d and arrives on day %d", got.Board().Day, got.Arrive().Day)
	}
}

func TestALegBoardedOnALaterDayIsJudgedOnThatDay(t *testing.T) {
	// Milan to Budapest is two days: the second morning's train is caught on the
	// Thursday, not on the Wednesday the journey began.
	tt := shelf(t, "europe")
	got, err := Plan(tt, "mil", "bud", Options{
		Day: clock.Wednesday, Depart: clock.Minutes(6 * 60), Changes: DefaultChanges,
	})
	if err != nil {
		t.Fatalf("Plan: %v", err)
	}
	want := "EC318 07:23 mil-zur 10:44 | IC728 17:33 zur-muc 21:07 | " +
		"RJ112 08:29+1 muc-vie 12:39+1 | RJ63 13:42+1 vie-bud 16:19+1"
	if route(got) != want {
		t.Fatalf("the itinerary is:\n%s\nwant:\n%s", route(got), want)
	}
	if got.At(2).Board.Day != 1 {
		t.Fatalf("the third train is caught on day %d", got.At(2).Board.Day)
	}
	if ok, why := got.Check(tt.Stations()); !ok {
		t.Fatalf("the itinerary is unusable: %s", why)
	}
}

func TestPlanRefusesWhatItCannotDo(t *testing.T) {
	tt := shelf(t, "europe")
	ordinary := Options{Day: clock.Monday, Depart: clock.Minutes(7 * 60), Changes: DefaultChanges}
	for _, c := range []struct {
		name     string
		from, to string
		want     string
	}{
		{"nowhere to start", "", "zur", "nowhere to start from"},
		{"nowhere to go", "lon", "  ", "nowhere to go to"},
		{"the same place twice", "lon", "LON", "where the journey starts and where it ends"},
		{"a station nothing calls at", "zzz", "zur", "no service in this timetable calls at zzz"},
		{"somewhere nothing calls at", "lon", "zzz", "no service in this timetable calls at zzz"},
	} {
		if _, err := Plan(tt, c.from, c.to, ordinary); err == nil {
			t.Errorf("%s: no error", c.name)
		} else if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want it to mention %q", c.name, err, c.want)
		}
	}
	if _, err := Plan(nil, "lon", "zur", ordinary); err == nil {
		t.Fatalf("a journey was planned across nothing")
	}
	// Milan is reached from London by no route this timetable holds.
	if _, err := Plan(tt, "lon", "mil", ordinary); err == nil {
		t.Fatalf("London to Milan came out as a journey")
	} else if !strings.Contains(err.Error(), "there is no way from London St Pancras to Milan Centrale") {
		t.Fatalf("%v", err)
	}
	// And more changes than the tool searches over is a refusal rather than a search.
	if _, err := Plan(tt, "lon", "zur", Options{
		Day: clock.Monday, Depart: 0, Changes: MaxChanges + 1,
	}); err == nil || !strings.Contains(err.Error(), "more than this tool will search over") {
		t.Fatalf("%v", err)
	}
}

func TestPlanningTheSameJourneyTwiceGivesTheSameItinerary(t *testing.T) {
	tt := shelf(t, "europe")
	options := Options{Day: clock.Monday, Depart: clock.Minutes(7 * 60), Changes: DefaultChanges}
	for _, to := range []string{"par", "bxl", "col", "muc", "zur", "vie", "bud"} {
		one, err := Plan(tt, "lon", to, options)
		if err != nil {
			t.Fatalf("Plan to %s: %v", to, err)
		}
		two, err := Plan(tt, "lon", to, options)
		if err != nil {
			t.Fatalf("Plan to %s again: %v", to, err)
		}
		if !one.Same(two) {
			t.Fatalf("to %s gave\n%s\nand then\n%s", to, route(one), route(two))
		}
		if ok, why := one.Check(tt.Stations()); !ok {
			t.Fatalf("to %s is unusable: %s", to, why)
		}
	}
	// And the timetable is the one it was read as, after all that asking.
	if ok, why := tt.Intact(); !ok {
		t.Fatalf("planning changed the timetable: %s", why)
	}
}
