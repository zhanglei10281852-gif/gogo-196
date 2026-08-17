package timetable

import (
	"fmt"
	"strings"
	"testing"

	"slowcoach/internal/clock"
	"slowcoach/internal/service"
)

const junction = `# name: Junction Line
# interchange: 6

station jct 15 Junction

service A1 daily Every Day
call A1 jct - 07:10
call A1 out 08:20 -

service B1 mon-fri Weekdays Only
call B1 jct - 09:30
call B1 out 10:40 -

service C1 sat,sun Weekends Only
call C1 jct - 11:15
call C1 out 12:25 -

service D1 fri-mon Long Weekend
call D1 jct - 13:40
call D1 out 14:55 -

service E1 daily Terminates Here
call E1 out - 16:00
call E1 jct 17:10 -

service F1 daily Late One
call F1 jct - 23:20
call F1 out 00:30 -
`

// TestTheIndexAnswersTheNextQuestionTheSameWay covers what an index has to promise.
// Asking what leaves from a station is not one question, it is one of a run of them:
// planning a journey asks it at every station it reaches and asks it again at the same
// station in the next round, with a later moment and sometimes a later day. Every one
// of those answers has to come off the same timetable.
//
// Whoever asks narrows the answer down. A call where the train terminates is nobody's
// departure. A call on a day the train does not run is not one either. Narrowing a
// list down in Go is done by writing what is kept over what is not, which is the
// ordinary way to do it and is ruinous to a list that belongs to somebody else: the
// index is left holding the trains that suited the first question, some of them twice,
// and the trains that did not are gone. Nothing in the answers says so. A Saturday
// board asked after a Monday one is simply missing the weekend train, and the journey
// that needed it comes back the long way round or not at all.
func TestTheIndexAnswersTheNextQuestionTheSameWay(t *testing.T) {
	tt := index(t, junction)
	before := written(tt)
	if before != "jct:A1,B1,C1,D1,E1,F1|out:A1,B1,C1,D1,E1,F1" {
		t.Fatalf("the index was built as %q", before)
	}
	morning := clock.NewStamp(0, clock.Minutes(6*60))

	// A Monday board leaves out the two weekend trains and the one that terminates.
	monday := boarded(tt, tt.Departures("jct", morning, clock.Monday))
	if monday != "A1,B1,D1,F1" {
		t.Fatalf("Monday from jct is %q", monday)
	}
	if got := written(tt); got != before {
		t.Fatalf("asking about Monday left the index as %q, want %q", got, before)
	}
	if ok, why := tt.Intact(); !ok {
		t.Fatalf("asking about Monday broke the index: %s", why)
	}

	// A Saturday board asked afterwards still finds both weekend trains, and the
	// weekday train is gone from it because it is Saturday and not because anything
	// was thrown away.
	saturday := boarded(tt, tt.Departures("jct", morning, clock.Saturday))
	if saturday != "A1,C1,D1,F1" {
		t.Fatalf("Saturday from jct is %q, and C1 and D1 both run on a Saturday", saturday)
	}
	if got := written(tt); got != before {
		t.Fatalf("asking about Saturday left the index as %q", got)
	}

	// Every day of the week gives the board that day's notes call for, in any order of
	// asking, and asking twice gives the same answer.
	want := map[clock.Weekday]string{
		clock.Monday:    "A1,B1,D1,F1",
		clock.Tuesday:   "A1,B1,F1",
		clock.Wednesday: "A1,B1,F1",
		clock.Thursday:  "A1,B1,F1",
		clock.Friday:    "A1,B1,D1,F1",
		clock.Saturday:  "A1,C1,D1,F1",
		clock.Sunday:    "A1,C1,D1,F1",
	}
	for _, day := range clock.Weekdays() {
		got := boarded(tt, tt.Departures("jct", morning, day))
		if got != want[day] {
			t.Errorf("%s from jct is %q, want %q", day, got, want[day])
		}
		if again := boarded(tt, tt.Departures("jct", morning, day)); again != got {
			t.Errorf("%s asked twice gave %q and then %q", day, got, again)
		}
	}
	for _, day := range []clock.Weekday{clock.Sunday, clock.Saturday, clock.Friday,
		clock.Thursday, clock.Wednesday, clock.Tuesday, clock.Monday} {
		got := boarded(tt, tt.Departures("jct", morning, day))
		if got != want[day] {
			t.Errorf("%s from jct asked the other way round is %q, want %q", day, got, want[day])
		}
	}
	if got := written(tt); got != before {
		t.Fatalf("asking about every day left the index as %q", got)
	}
	if ok, why := tt.Intact(); !ok {
		t.Fatalf("asking about every day broke the index: %s", why)
	}

	// A board asked late in the evening runs into the next day, which is a different
	// day of the week and a different set of notes, and that does not disturb it
	// either.
	night := clock.NewStamp(0, clock.Minutes(23*60+50))
	if got := boarded(tt, tt.Departures("jct", night, clock.Friday)); got != "A1,C1,D1,F1" {
		t.Fatalf("Friday at ten to midnight from jct is %q, and everything on it leaves on the Saturday", got)
	}
	if got := written(tt); got != before {
		t.Fatalf("asking about the small hours left the index as %q", got)
	}

	// And writing into what came back does not reach the index: not swapping it round,
	// not writing over it, not cutting it short, not extending it.
	held := tt.From("jct")
	if len(held) != 6 {
		t.Fatalf("%d calls at jct", len(held))
	}
	held[0], held[5] = held[5], held[0]
	held[1] = held[2]
	held = append(held[:2], held[0])
	_ = held
	if got := written(tt); got != before {
		t.Fatalf("writing into what came back left the index as %q, want %q", got, before)
	}
	if ok, why := tt.Intact(); !ok {
		t.Fatalf("writing into what came back broke the index: %s", why)
	}
	// Two askings are two lists, not the same one twice.
	one, two := tt.From("jct"), tt.From("jct")
	one[0], one[1] = one[1], one[0]
	if two[0] == one[0] && two[1] == one[1] {
		t.Fatalf("the calls at a station handed out twice came back as one list")
	}
	// A station nothing calls at is still nothing.
	if got := tt.From("zzz"); got != nil {
		t.Fatalf("a station nothing calls at lists %v", got)
	}
}

func index(t *testing.T, text string) *Table {
	t.Helper()
	sheet, err := service.ParseString("junction.dat", text)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	held, err := Build(sheet)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return held
}

// written puts the whole index down as text, which is a copy nothing can reach into.
func written(tt *Table) string {
	var out []string
	for _, code := range tt.Codes() {
		var codes []string
		for _, point := range tt.From(code) {
			codes = append(codes, tt.Service(point.Service).Code)
		}
		out = append(out, fmt.Sprintf("%s:%s", code, strings.Join(codes, ",")))
	}
	return strings.Join(out, "|")
}

func boarded(tt *Table, held []Departure) string {
	var out []string
	for _, one := range held {
		out = append(out, tt.Service(one.Point.Service).Code)
	}
	return strings.Join(out, ",")
}
