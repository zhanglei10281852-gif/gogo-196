package journey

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
station ccc 30 Ceeholme

service D1 daily Day Train 1
call D1 aaa - 09:00
call D1 ccc 11:40 -

service D2 daily Day Train 2
call D2 ccc - 12:30
call D2 bbb 14:05 -

service D3 daily Day Train 3
call D3 ccc - 12:05
call D3 bbb 13:40 -

service D4 daily Day Train 4
call D4 bbb - 15:00
call D4 ddd 16:00 -

service W1 sat,sun Weekend Train
call W1 ccc - 12:40
call W1 bbb 14:20 -

service N1 fri-mon Night Train
sleeper N1 45 couchette,sleeper
call N1 ccc - 22:35
call N1 bbb 07:15 -
`

func sheet(t *testing.T) *service.Sheet {
	t.Helper()
	held, err := service.ParseString("line.dat", line)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return held
}

// good is the ordinary journey these tests work from: the nine o'clock to Ceeholme,
// fifty minutes to cross the station, and the half past twelve on to Beeford.
func good(s *service.Sheet, day clock.Weekday) *Journey {
	one, two := s.Of("D1"), s.Of("D2")
	legs := []Leg{
		{Service: one, From: "aaa", To: "ccc",
			Board: at(9, 0), Alight: at(11, 40)},
		{Service: two, From: "ccc", To: "bbb",
			Board: at(12, 30), Alight: at(14, 5)},
	}
	return New("aaa", "bbb", day, clock.Minutes(8*60), legs)
}

func at(hour, minute int) clock.Stamp {
	return clock.NewStamp(0, clock.Minutes(hour*60+minute))
}

func on(day, hour, minute int) clock.Stamp {
	return clock.NewStamp(day, clock.Minutes(hour*60+minute))
}

func TestAJourneyIsARunOfLegs(t *testing.T) {
	s := sheet(t)
	j, stations := good(s, clock.Monday), s.Stations
	if j.Len() != 2 || j.Changes() != 1 {
		t.Fatalf("%d legs and %d changes", j.Len(), j.Changes())
	}
	if j.From != "aaa" || j.To != "bbb" || j.Day != clock.Monday {
		t.Fatalf("%+v", j)
	}
	if got := j.Board().String(); got != "09:00" {
		t.Fatalf("it leaves at %s", got)
	}
	if got := j.Arrive().String(); got != "14:05" {
		t.Fatalf("it arrives at %s", got)
	}
	if got := j.Duration().String(); got != "5h05" {
		t.Fatalf("it takes %s", got)
	}
	if got := j.Riding().String(); got != "4h15" {
		t.Fatalf("%s is spent on a train", got)
	}
	if got := j.Changing().String(); got != "50m" {
		t.Fatalf("%s is spent changing", got)
	}
	if got := j.Wait().String(); got != "1h00" {
		t.Fatalf("the traveller waits %s for the first train", got)
	}
	if j.Nights() != 0 || j.Sleepers() != 0 || j.Supplement() != 0 {
		t.Fatalf("nights=%d sleepers=%d supplement=%d", j.Nights(), j.Sleepers(), j.Supplement())
	}
	if got := j.At(1).Service.Code; got != "D2" {
		t.Fatalf("the second leg is on %s", got)
	}
	if got := j.At(0).Duration().String(); got != "2h40" {
		t.Fatalf("the first leg takes %s", got)
	}
	if j.At(0).Crosses() || j.At(0).Sleeper() {
		t.Fatalf("the first leg is %+v", j.At(0))
	}
	if ok, why := j.Check(stations); !ok {
		t.Fatalf("an ordinary journey was called unusable: %s", why)
	}
	// What is handed out belongs to the caller, and the legs handed to New are copied.
	legs := j.Legs()
	legs[0].From = "rewritten"
	if again := j.Legs(); again[0].From != "aaa" {
		t.Fatalf("writing into the legs changed the journey")
	}
	held := []Leg{{Service: s.Of("D1"), From: "aaa", To: "ccc",
		Board: at(9, 0), Alight: at(11, 40)}}
	made := New("aaa", "ccc", clock.Monday, 0, held)
	held[0].To = "rewritten"
	if made.At(0).To != "ccc" {
		t.Fatalf("New kept the list it was handed")
	}
	// An empty journey answers for itself rather than falling over.
	empty := New("aaa", "bbb", clock.Monday, clock.Minutes(600), nil)
	if empty.Len() != 0 || empty.Changes() != 0 {
		t.Fatalf("%d legs and %d changes", empty.Len(), empty.Changes())
	}
	if got := empty.Board().String(); got != "10:00" {
		t.Fatalf("an empty journey leaves at %s", got)
	}
	if got := empty.Duration(); got != 0 {
		t.Fatalf("an empty journey takes %s", got)
	}
	if ok, why := empty.Check(stations); ok || !strings.Contains(why, "no train at all") {
		t.Fatalf("an empty journey was called usable: %v %q", ok, why)
	}
	if !strings.Contains(empty.Render(stations), "nothing   there is no itinerary") {
		t.Fatalf("an empty journey reads:\n%s", empty.Render(stations))
	}
}

func TestANightOnATrainIsCountedAndPricedUp(t *testing.T) {
	s := sheet(t)
	night := s.Of("N1")
	j := New("ccc", "bbb", clock.Friday, clock.Minutes(20*60), []Leg{
		{Service: night, From: "ccc", To: "bbb", Board: at(22, 35), Alight: on(1, 7, 15)},
	})
	if j.Nights() != 1 {
		t.Fatalf("%d nights", j.Nights())
	}
	if j.Sleepers() != 1 || j.Supplement() != 45 {
		t.Fatalf("sleepers=%d supplement=%d", j.Sleepers(), j.Supplement())
	}
	if !j.At(0).Crosses() || !j.At(0).Sleeper() {
		t.Fatalf("the night leg is %+v", j.At(0))
	}
	if got := j.Duration().String(); got != "8h40" {
		t.Fatalf("it takes %s", got)
	}
	if ok, why := j.Check(s.Stations); !ok {
		t.Fatalf("a night train caught on a Friday was called unusable: %s", why)
	}
	rendered := j.Render(s.Stations)
	for _, want := range []string{
		"journey   Ceeholme to Beeford, leaving Friday after 20:00",
		"depart    22:35 on Friday",
		"arrive    07:15+1 on Saturday",
		"changes   0, over 1 night(s)",
		"berths    1 sleeper leg(s), supplement 45",
		"sleeper   N1 carries couchette, sleeper at a supplement of 45",
	} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("the itinerary says nothing about %q:\n%s", want, rendered)
		}
	}
}

// TestATrainHasToRunOnTheDayItIsCaught covers the note beside the column. A journey
// worked out in minutes will happily put a traveller on a train that does not run.
func TestATrainHasToRunOnTheDayItIsCaught(t *testing.T) {
	s := sheet(t)
	weekend := s.Of("W1")
	// The weekend train caught on a Saturday is a journey.
	j := New("ccc", "bbb", clock.Saturday, clock.Minutes(12*60), []Leg{
		{Service: weekend, From: "ccc", To: "bbb", Board: at(12, 40), Alight: at(14, 20)},
	})
	if ok, why := j.Check(s.Stations); !ok {
		t.Fatalf("the weekend train on a Saturday was called unusable: %s", why)
	}
	// The same train caught on a Monday is not.
	j = New("ccc", "bbb", clock.Monday, clock.Minutes(12*60), []Leg{
		{Service: weekend, From: "ccc", To: "bbb", Board: at(12, 40), Alight: at(14, 20)},
	})
	ok, why := j.Check(s.Stations)
	if ok {
		t.Fatalf("the weekend train on a Monday was called usable")
	}
	for _, want := range []string{"leg 1", "12:40", "W1", "Saturday and Sunday", "caught on a Monday"} {
		if !strings.Contains(why, want) {
			t.Fatalf("%q, want it to mention %q", why, want)
		}
	}
}

func TestCheckFindsWhatIsWrongWithAnItinerary(t *testing.T) {
	s := sheet(t)
	one, two, four := s.Of("D1"), s.Of("D2"), s.Of("D4")
	cases := []struct {
		name     string
		from, to string
		legs     []Leg
		want     string
	}{
		{"a first train caught somewhere else", "aaa", "bbb",
			[]Leg{{Service: two, From: "ccc", To: "bbb", Board: at(12, 30), Alight: at(14, 5)}},
			"the journey is from aaa and its first train is caught at ccc"},
		{"a last train left somewhere else", "aaa", "bbb",
			[]Leg{{Service: one, From: "aaa", To: "ccc", Board: at(9, 0), Alight: at(11, 40)}},
			"the journey is to bbb and its last train is left at ccc"},
		{"a leg on no train at all", "aaa", "bbb",
			[]Leg{{From: "aaa", To: "bbb", Board: at(9, 0), Alight: at(11, 40)}},
			"leg 1 is on no train"},
		{"a train that does not call where it is left", "aaa", "bbb",
			[]Leg{{Service: one, From: "aaa", To: "bbb", Board: at(9, 0), Alight: at(11, 40)}},
			"which does not call at bbb"},
		{"a train that does not call where it is caught", "zzz", "ccc",
			[]Leg{{Service: one, From: "zzz", To: "ccc", Board: at(9, 0), Alight: at(11, 40)}},
			"which does not call at zzz"},
		{"a train ridden the way it came", "ccc", "aaa",
			[]Leg{{Service: one, From: "ccc", To: "aaa", Board: at(11, 40), Alight: at(9, 0)}},
			"which is the way it came"},
		{"a train caught at a time it does not leave", "aaa", "bbb",
			[]Leg{
				{Service: one, From: "aaa", To: "ccc", Board: at(9, 5), Alight: at(11, 40)},
				{Service: two, From: "ccc", To: "bbb", Board: at(12, 30), Alight: at(14, 5)},
			},
			"leg 1 is caught at 09:05 and D1 leaves aaa at 09:00"},
		{"a train left at a time it does not arrive", "aaa", "bbb",
			[]Leg{
				{Service: one, From: "aaa", To: "ccc", Board: at(9, 0), Alight: at(11, 45)},
				{Service: two, From: "ccc", To: "bbb", Board: at(12, 30), Alight: at(14, 5)},
			},
			"leg 1 is left at 11:45 and D1 reaches ccc at 11:40"},
		{"legs that do not join up", "aaa", "ddd",
			[]Leg{
				{Service: one, From: "aaa", To: "ccc", Board: at(9, 0), Alight: at(11, 40)},
				{Service: four, From: "bbb", To: "ddd", Board: at(15, 0), Alight: at(16, 0)},
			},
			"leg 1 is left at ccc and leg 2 is caught at bbb"},
	}
	for _, c := range cases {
		j := New(c.from, c.to, clock.Monday, clock.Minutes(8*60), c.legs)
		ok, why := j.Check(s.Stations)
		if ok {
			t.Errorf("%s: the itinerary was called usable", c.name)
			continue
		}
		if !strings.Contains(why, c.want) {
			t.Errorf("%s: %q, want it to mention %q", c.name, why, c.want)
		}
	}
}

// TestAChangeHasToBeLongEnoughToMake covers what a planner working in minutes cannot
// see. Ceeholme takes half an hour to cross, so the 12:05 is not a connection off a
// train that gets in at 11:40 however good the arithmetic is.
func TestAChangeHasToBeLongEnoughToMake(t *testing.T) {
	s := sheet(t)
	one, two, three := s.Of("D1"), s.Of("D2"), s.Of("D3")
	if got := s.Stations.Interchange("ccc"); got != clock.Duration(30) {
		t.Fatalf("Ceeholme takes %s to change at", got)
	}
	// Fifty minutes is enough.
	j := New("aaa", "bbb", clock.Monday, clock.Minutes(8*60), []Leg{
		{Service: one, From: "aaa", To: "ccc", Board: at(9, 0), Alight: at(11, 40)},
		{Service: two, From: "ccc", To: "bbb", Board: at(12, 30), Alight: at(14, 5)},
	})
	if ok, why := j.Check(s.Stations); !ok {
		t.Fatalf("fifty minutes at Ceeholme was called too little: %s", why)
	}
	// Twenty-five is not.
	j = New("aaa", "bbb", clock.Monday, clock.Minutes(8*60), []Leg{
		{Service: one, From: "aaa", To: "ccc", Board: at(9, 0), Alight: at(11, 40)},
		{Service: three, From: "ccc", To: "bbb", Board: at(12, 5), Alight: at(13, 40)},
	})
	ok, why := j.Check(s.Stations)
	if ok {
		t.Fatalf("twenty-five minutes at Ceeholme was called enough")
	}
	for _, want := range []string{"the change at ccc allows 25m", "Ceeholme takes 30m"} {
		if !strings.Contains(why, want) {
			t.Fatalf("%q, want it to mention %q", why, want)
		}
	}
	// The time it takes belongs to the station being changed at, not to where the
	// journey started: Ayton takes twenty minutes and Ceeholme thirty, and it is the
	// thirty that decides this.
	if s.Stations.Interchange("aaa") >= s.Stations.Interchange("ccc") {
		t.Fatalf("this line does not put the tests to the point")
	}
	if !strings.Contains(why, "30m") || strings.Contains(why, "20m") {
		t.Fatalf("%q, want it to blame the station being changed at", why)
	}
}

func TestSame(t *testing.T) {
	s := sheet(t)
	j := good(s, clock.Monday)
	if !j.Same(good(s, clock.Monday)) {
		t.Fatalf("the same journey twice came out different")
	}
	if j.Same(nil) {
		t.Fatalf("a journey is the same as nothing")
	}
	if j.Same(good(s, clock.Tuesday)) {
		t.Fatalf("the same trains on another day came out the same")
	}
	shorter := New("aaa", "ccc", clock.Monday, clock.Minutes(8*60), []Leg{
		{Service: s.Of("D1"), From: "aaa", To: "ccc", Board: at(9, 0), Alight: at(11, 40)},
	})
	if j.Same(shorter) {
		t.Fatalf("a journey of two trains is the same as one of one")
	}
	moved := New("aaa", "bbb", clock.Monday, clock.Minutes(8*60), []Leg{
		{Service: s.Of("D1"), From: "aaa", To: "ccc", Board: at(9, 0), Alight: at(11, 40)},
		{Service: s.Of("D3"), From: "ccc", To: "bbb", Board: at(12, 5), Alight: at(13, 40)},
	})
	if j.Same(moved) {
		t.Fatalf("two different second trains came out the same")
	}
}

func TestRender(t *testing.T) {
	s := sheet(t)
	j, stations := good(s, clock.Monday), s.Stations
	got := j.Render(stations)
	for _, want := range []string{
		"journey   Ayton Central to Beeford, leaving Monday after 08:00",
		"depart    09:00 on Monday",
		"arrive    14:05 on Monday",
		"takes     5h05, of which 4h15 riding and 50m changing",
		"changes   1, over 0 night(s)",
		"leg  dep      from  arr      to    service  days         takes    wait",
		"1    09:00    aaa   11:40    ccc   D1       daily        2h40",
		"2    12:30    ccc   14:05    bbb   D2       daily        1h35     50m",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("the itinerary says nothing about %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "berths") {
		t.Fatalf("a day journey quotes berths:\n%s", got)
	}
}
