package timetable

import (
	"strings"
	"testing"

	"slowcoach/internal/clock"
	"slowcoach/internal/service"
)

const line = `# name: Test Line
# interchange: 8

station aaa 20 Ayton Central
station bbb 12 Beeford

service D1 daily Day Train 1
call D1 aaa - 09:00
call D1 ccc 10:15 10:20
call D1 bbb 11:40 -

service D2 mon-fri Day Train 2
call D2 aaa - 13:00
call D2 bbb 15:20 -

service W1 sat,sun Weekend Train
call W1 aaa - 10:30
call W1 bbb 12:45 -

service N1 daily Late Train
call N1 bbb - 23:10
call N1 aaa 00:45 -
`

func build(t *testing.T, text string) *Table {
	t.Helper()
	sheet, err := service.ParseString("line.dat", text)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	held, err := Build(sheet)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return held
}

func TestBuildIndexesTheSheetByStation(t *testing.T) {
	tt := build(t, line)
	if got := strings.Join(tt.Codes(), ","); got != "aaa,bbb,ccc" {
		t.Fatalf("codes=%q", got)
	}
	if got := tt.Count("aaa"); got != 4 {
		t.Fatalf("%d calls at aaa, want 4", got)
	}
	if got := tt.Count("ccc"); got != 1 {
		t.Fatalf("%d calls at ccc, want 1", got)
	}
	if got := tt.Count("zzz"); got != 0 {
		t.Fatalf("%d calls at a station nothing touches", got)
	}
	if got := tt.Busiest(); got != "aaa" && got != "bbb" {
		t.Fatalf("the busiest station is %q", got)
	}
	// The calls at a station come out in the order the sheet printed them.
	var codes []string
	for _, point := range tt.From("aaa") {
		codes = append(codes, tt.Service(point.Service).Code)
	}
	if got := strings.Join(codes, ","); got != "D1,D2,W1,N1" {
		t.Fatalf("the calls at aaa are %q", got)
	}
	if got := tt.From("zzz"); got != nil {
		t.Fatalf("a station nothing touches lists %v", got)
	}
	if ok, why := tt.Intact(); !ok {
		t.Fatalf("a freshly built index is not intact: %s", why)
	}
	if _, err := Build(nil); err == nil {
		t.Fatalf("nothing at all was indexed")
	}
	// What is handed out belongs to the caller.
	codesOut := tt.Codes()
	codesOut[0] = "rewritten"
	if again := tt.Codes(); again[0] != "aaa" {
		t.Fatalf("writing into the codes changed the table")
	}
}

// TestAskingWhatLeavesFromHereDoesNotChangeTheTimetable covers the one thing an index
// has to promise. Whoever asks what leaves from a station is going to narrow the answer
// down: a call where the train terminates is nobody's departure, and neither is one on a
// day the train does not run. Narrowing a list down is done by writing what is kept over
// what is not, which is the ordinary way to do it and is fatal to a list that belongs to
// somebody else. The next question would then be answered out of a timetable no train
// runs to, and nothing in the answer would say so.
func TestAskingWhatLeavesFromHereDoesNotChangeTheTimetable(t *testing.T) {
	tt := build(t, line)
	before := tt.Count("aaa")
	if before != 4 {
		t.Fatalf("%d calls at aaa", before)
	}
	morning := clock.NewStamp(0, clock.Minutes(6*60))

	// A Monday board leaves out the weekend train and the one that terminates here.
	monday := tt.Departures("aaa", morning, clock.Monday)
	if got := codesOf(tt, monday); got != "D1,D2" {
		t.Fatalf("Monday from aaa is %q", got)
	}
	if ok, why := tt.Intact(); !ok {
		t.Fatalf("asking about Monday changed the timetable: %s", why)
	}
	if got := tt.Count("aaa"); got != before {
		t.Fatalf("aaa held %d calls and now holds %d", before, got)
	}

	// And a Saturday board asked afterwards still finds the weekend train.
	saturday := tt.Departures("aaa", morning, clock.Saturday)
	if got := codesOf(tt, saturday); got != "D1,W1" {
		t.Fatalf("Saturday from aaa is %q", got)
	}
	if ok, why := tt.Intact(); !ok {
		t.Fatalf("asking about Saturday changed the timetable: %s", why)
	}

	// Asking the same thing twice gives the same answer.
	again := tt.Departures("aaa", morning, clock.Monday)
	if got, want := codesOf(tt, again), codesOf(tt, monday); got != want {
		t.Fatalf("Monday asked twice gave %q and %q", want, got)
	}

	// The calls at the station are still in the order the sheet printed them, with the
	// terminating one and the weekend one back where they were.
	var codes []string
	for _, point := range tt.From("aaa") {
		codes = append(codes, tt.Service(point.Service).Code)
	}
	if got := strings.Join(codes, ","); got != "D1,D2,W1,N1" {
		t.Fatalf("the calls at aaa are now %q", got)
	}

	// Writing into what came back does not reach the index either.
	held := tt.From("bbb")
	if len(held) < 2 {
		t.Fatalf("%d calls at bbb", len(held))
	}
	held[0], held[1] = held[1], held[0]
	held = append(held, held[0])
	_ = held
	if ok, why := tt.Intact(); !ok {
		t.Fatalf("writing into what came back changed the timetable: %s", why)
	}
}

func TestDeparturesComeOutInTheOrderTheyLeave(t *testing.T) {
	tt := build(t, line)
	// Asked from six in the morning, the day trains come out in order.
	got := tt.Departures("aaa", clock.NewStamp(0, clock.Minutes(6*60)), clock.Monday)
	if len(got) != 2 {
		t.Fatalf("%d departures", len(got))
	}
	if got[0].When.At.String() != "09:00" || got[1].When.At.String() != "13:00" {
		t.Fatalf("the board reads %s then %s", got[0].When, got[1].When)
	}
	for _, one := range got {
		if one.When.Day != 0 {
			t.Fatalf("%s is on day %d", one.When, one.When.Day)
		}
	}
	// Asked from eleven, the nine o'clock has gone and comes back round tomorrow, so
	// the one o'clock leads.
	got = tt.Departures("aaa", clock.NewStamp(0, clock.Minutes(11*60)), clock.Monday)
	if len(got) != 2 {
		t.Fatalf("%d departures", len(got))
	}
	if got[0].When.At.String() != "13:00" || got[0].When.Day != 0 {
		t.Fatalf("the board leads with %s", got[0].When)
	}
	if got[1].When.At.String() != "09:00" || got[1].When.Day != 1 {
		t.Fatalf("the second line is %s", got[1].When)
	}
	// A train whose day comes round on the following day is judged on that day: asked
	// on a Friday evening, the weekend train leaves on the Saturday.
	got = tt.Departures("aaa", clock.NewStamp(0, clock.Minutes(20*60)), clock.Friday)
	// The nine o'clock is daily and comes round on the Saturday; the weekend train
	// leaves after it; and the one o'clock runs Mondays to Fridays and so does not
	// appear at all.
	if got := codesOf(tt, got); got != "D1,W1" {
		t.Fatalf("Friday evening from aaa is %q", got)
	}
	// Nothing leaves a station nothing calls at.
	if got := tt.Departures("zzz", clock.NewStamp(0, 0), clock.Monday); len(got) != 0 {
		t.Fatalf("%d departures from a station nothing touches", len(got))
	}
}

func TestRender(t *testing.T) {
	tt := build(t, line)
	got := tt.Render("aaa", clock.Monday)
	for _, want := range []string{
		"board     Ayton Central (aaa), Monday",
		"change    20m",
		"arr      dep      service  days         towards  calls",
		"-        09:00    D1       daily        bbb      Day Train 1",
		"-        13:00    D2       mon-fri      bbb      Day Train 2",
		"-        10:30    W1       sat,sun      bbb      Weekend Train (not today)",
		"00:45+1  -        N1       daily        (ends)   Late Train",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("the board says nothing about %q:\n%s", want, got)
		}
	}
	// A station the timetable does not list falls back to the default.
	if got := tt.Render("ccc", clock.Monday); !strings.Contains(got, "change    8m") {
		t.Fatalf("the board at an unlisted station reads:\n%s", got)
	}
	// And a station nothing calls at says so.
	if got := tt.Render("zzz", clock.Monday); !strings.Contains(got,
		"nothing   no service in this timetable calls at zzz") {
		t.Fatalf("the board at a station nothing touches reads:\n%s", got)
	}
	if ok, why := tt.Intact(); !ok {
		t.Fatalf("printing a board changed the timetable: %s", why)
	}
}

func codesOf(tt *Table, held []Departure) string {
	var out []string
	for _, one := range held {
		out = append(out, tt.Service(one.Point.Service).Code)
	}
	return strings.Join(out, ",")
}
