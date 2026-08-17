package service

import (
	"strings"
	"testing"

	"slowcoach/internal/clock"
)

const line = `# name: Test Line
# about: a made-up line for the tests
# interchange: 8

station aaa 20 Ayton Central
station bbb 12 Beeford

service D1 daily Day Train 1
call D1 aaa - 09:00
call D1 ccc 10:15 10:20
call D1 bbb 11:40 -

service N1 fri-mon Night Train 1
sleeper N1 45 couchette,sleeper
call N1 bbb - 22:35
call N1 aaa 07:15 -
`

func read(t *testing.T, text string) *Sheet {
	t.Helper()
	held, err := ParseString("line.dat", text)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return held
}

func TestParseReadsTheSheet(t *testing.T) {
	s := read(t, line)
	if s.Name != "Test Line" || s.About != "a made-up line for the tests" {
		t.Fatalf("name=%q about=%q", s.Name, s.About)
	}
	if s.Source != "line.dat" {
		t.Fatalf("source=%q", s.Source)
	}
	if s.Len() != 2 {
		t.Fatalf("%d services, want 2", s.Len())
	}
	if s.Calls() != 5 {
		t.Fatalf("%d calls, want 5", s.Calls())
	}
	if got := s.Stations.Default; got != clock.Duration(8) {
		t.Fatalf("the default interchange is %s", got)
	}
	if got := s.Stations.Len(); got != 2 {
		t.Fatalf("%d stations listed, want 2", got)
	}
	// Every station any service calls at, whether or not the timetable lists it.
	if got := strings.Join(s.Called(), ","); got != "aaa,bbb,ccc" {
		t.Fatalf("called=%q", got)
	}
	if got := strings.Join(s.Unlisted(), ","); got != "ccc" {
		t.Fatalf("unlisted=%q", got)
	}
	// A service is found by its code, without regard to case or space.
	for _, code := range []string{"D1", "d1", "  D1 "} {
		if got := s.Of(code); got == nil || got.Code != "D1" {
			t.Fatalf("%q came back as %v", code, got)
		}
	}
	if s.Of("nosuch") != nil {
		t.Fatalf("a service that is not there came back as something")
	}
	if got := s.Index("N1"); got != 1 {
		t.Fatalf("N1 is service %d", got)
	}
	if got := s.Index("nosuch"); got != -1 {
		t.Fatalf("a service that is not there is at %d", got)
	}
	// What is handed out belongs to the caller.
	services := s.Services()
	services[0] = nil
	if again := s.Services(); again[0] == nil {
		t.Fatalf("writing into the list of services changed the sheet")
	}
	calls := s.At(0).Calls()
	calls[0].Station = "rewritten"
	if again := s.At(0).Calls(); again[0].Station != "aaa" {
		t.Fatalf("writing into the calls changed the service")
	}
}

func TestADayTrainRunsForwardThroughOneDay(t *testing.T) {
	s := read(t, line)
	held := s.Of("D1")
	if held.Name != "Day Train 1" {
		t.Fatalf("name=%q", held.Name)
	}
	if held.Days.String() != "daily" {
		t.Fatalf("days=%q", held.Days)
	}
	if held.Len() != 3 {
		t.Fatalf("%d calls", held.Len())
	}
	if held.Origin() != "aaa" || held.Terminus() != "bbb" {
		t.Fatalf("%s to %s", held.Origin(), held.Terminus())
	}
	if got := held.Depart().String(); got != "09:00" {
		t.Fatalf("it leaves at %s", got)
	}
	if got := held.Arrive().String(); got != "11:40" {
		t.Fatalf("it arrives at %s", got)
	}
	if got := held.Duration().String(); got != "2h40" {
		t.Fatalf("it takes %s", got)
	}
	if held.Crosses() {
		t.Fatalf("a day train crossed midnight")
	}
	if held.Span() != 1 {
		t.Fatalf("it runs over %d day(s)", held.Span())
	}
	if held.IsSleeper() || held.Sleeper != nil {
		t.Fatalf("a day train carries berths")
	}
	// The first call has no arrival and the last no departure.
	if held.Call(0).HasArrive || !held.Call(0).HasDepart {
		t.Fatalf("the first call is %+v", held.Call(0))
	}
	if held.Call(2).HasDepart || !held.Call(2).HasArrive {
		t.Fatalf("the last call is %+v", held.Call(2))
	}
	// And the one in the middle has both, with the standing time between them.
	middle := held.Call(1)
	if !middle.HasArrive || !middle.HasDepart {
		t.Fatalf("the middle call is %+v", middle)
	}
	if got := middle.Wait().String(); got != "5m" {
		t.Fatalf("it stands at ccc for %s", got)
	}
	if got := held.Call(0).Wait(); got != 0 {
		t.Fatalf("the first call stands for %s", got)
	}
	if got := held.IndexOf("CCC"); got != 1 {
		t.Fatalf("ccc is call %d", got)
	}
	if got := held.IndexOf("zzz"); got != -1 {
		t.Fatalf("a station it does not call at is call %d", got)
	}
}

// TestATrainThatCrossesMidnightIsWorkedOutFromItsTimesGoingBackwards covers the one
// thing a printed timetable does not say. The Night Train leaves at 22:35 and arrives
// at 07:15, and the only thing in the file that says a night has gone by is that the
// second number is smaller than the first.
func TestATrainThatCrossesMidnightIsWorkedOutFromItsTimesGoingBackwards(t *testing.T) {
	s := read(t, line)
	held := s.Of("N1")
	if !held.Crosses() {
		t.Fatalf("the night train does not cross midnight")
	}
	if got := held.Depart(); got.Day != 0 || got.At.String() != "22:35" {
		t.Fatalf("it leaves at %s", got)
	}
	if got := held.Arrive(); got.Day != 1 || got.At.String() != "07:15" {
		t.Fatalf("it arrives at %s", got)
	}
	if got := held.Arrive().String(); got != "07:15+1" {
		t.Fatalf("the arrival reads %q", got)
	}
	if got := held.Duration().String(); got != "8h40" {
		t.Fatalf("it takes %s", got)
	}
	if held.Span() != 2 {
		t.Fatalf("it runs over %d day(s)", held.Span())
	}
	// It carries berths and says what they are.
	if !held.IsSleeper() {
		t.Fatalf("the night train carries no berths")
	}
	if got := held.Sleeper.Supplement; got != 45 {
		t.Fatalf("the supplement is %d", got)
	}
	if got := strings.Join(held.Sleeper.Berths, ","); got != "couchette,sleeper" {
		t.Fatalf("the berths are %q", got)
	}
	if got := held.Sleeper.String(); got != "couchette, sleeper at a supplement of 45" {
		t.Fatalf("the berths read %q", got)
	}
	// The running days go round the end of the week.
	if got := held.Days.String(); got != "fri-mon" {
		t.Fatalf("days=%q", got)
	}
	if s.Overnight() != 1 || s.Sleepers() != 1 {
		t.Fatalf("overnight=%d sleepers=%d", s.Overnight(), s.Sleepers())
	}
	// A train may cross midnight and carry nothing at all to lie down on.
	rough := read(t, `# name: Late Line
station aaa 5 Ayton
service L1 daily Late Train
call L1 aaa - 23:10
call L1 bbb 00:45 -
`)
	one := rough.Of("L1")
	if !one.Crosses() {
		t.Fatalf("the late train does not cross midnight")
	}
	if one.IsSleeper() || one.Sleeper != nil {
		t.Fatalf("the late train carries berths")
	}
	if rough.Overnight() != 1 || rough.Sleepers() != 0 {
		t.Fatalf("overnight=%d sleepers=%d", rough.Overnight(), rough.Sleepers())
	}
	if got := one.Duration().String(); got != "1h35" {
		t.Fatalf("it takes %s", got)
	}
}

func TestRender(t *testing.T) {
	s := read(t, line)
	got := s.Render()
	for _, want := range []string{
		"sheet     Test Line",
		"about     a made-up line for the tests",
		"services  2, calling 5 time(s) between them",
		"called    3 station(s), of which 1 are not listed: ccc",
		"night     1 service(s) run past midnight, 1 of them with berths",
		"stations  2 listed, 8m to change anywhere else",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("the report says nothing about %q:\n%s", want, got)
		}
	}
	got = s.RenderServices()
	for _, want := range []string{
		"code    days         dep      from  to    arr      calls  run      kind",
		"D1      daily        09:00    aaa   bbb   11:40        3  2h40     day",
		"N1      fri-mon      22:35    bbb   aaa   07:15+1      2  8h40     sleeper",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("the table says nothing about %q:\n%s", want, got)
		}
	}
	// A sheet with nothing unlisted says so rather than leaving the line blank.
	whole := read(t, `# name: Whole
station aaa 5 Ayton
station bbb 5 Beeford
service D1 daily Day Train
call D1 aaa - 09:00
call D1 bbb 10:00 -
`)
	if !strings.Contains(whole.Render(), "of which 0 are not listed: none") {
		t.Fatalf("the report reads:\n%s", whole.Render())
	}
}

func TestParseRefusesWhatItCannotUse(t *testing.T) {
	const head = "station aaa 5 Ayton\n"
	cases := []struct {
		name string
		text string
		want string
	}{
		{"nothing at all", "# name: empty\n", "holds no service"},
		{"a kind of line nobody knows", "wagon D1 daily thing\n", "is not a kind of line"},
		{"a station with no name", "station aaa 5\n", "wants a code, an interchange time and a name"},
		{"an interchange that is not a number", "station aaa soon Ayton\n", "not a whole number of minutes"},
		{"an interchange past belief", "station aaa 900 Ayton\n", "it runs from 0 to 240"},
		{"a station listed twice", "station aaa 5 Ayton\nstation AAA 5 Ayton again\n", "is already listed"},
		{"a default interchange that is not a number", "# interchange: soon\nstation aaa 5 Ayton\n",
			"not a whole number of minutes"},
		{"a default interchange past belief", "# interchange: 900\nstation aaa 5 Ayton\n", "it runs from 0 to 240"},
		{"a service with no name", head + "service D1 daily\n", "wants a code, its running days and a name"},
		{"a service with running days nobody can read", head + "service D1 mon-frid Day Train\n",
			"the running days of D1"},
		{"a service given twice", head + "service D1 daily One\nservice d1 daily Two\n", "is already given on line"},
		{"berths on a service that is not there", head + "sleeper N9 45 couchette\n",
			"there is no service N9 to put berths on"},
		{"berths given twice", head + "service N1 daily Night\nsleeper N1 45 couchette\nsleeper N1 45 couchette\n",
			"already carries berths"},
		{"a supplement that is not a number", head + "service N1 daily Night\nsleeper N1 lots couchette\n",
			"not a whole number"},
		{"a negative supplement", head + "service N1 daily Night\nsleeper N1 -5 couchette\n",
			"the supplement on N1 is -5"},
		{"berths with none named", head + "service N1 daily Night\nsleeper N1 45 ,,\n", "and none is named"},
		{"a sleeper line with too few fields", head + "service N1 daily Night\nsleeper N1 45\n",
			"wants a service, a supplement and a list of berths"},
		{"a call on a service that is not there", head + "call D9 aaa - 09:00\n",
			"there is no service D9 to call anywhere"},
		{"a call with too few fields", head + "service D1 daily One\ncall D1 aaa 09:00\n",
			"wants a service, a station, an arrival and a departure"},
		{"a call at the same station twice", head + "service D1 daily One\ncall D1 aaa - 09:00\ncall D1 AAA 10:00 -\n",
			"already calls at aaa on line"},
		{"a time that is not a time", head + "service D1 daily One\ncall D1 aaa - soon\n",
			"the departure of D1 at aaa"},
		{"an arrival that is not a time", head + "service D1 daily One\ncall D1 aaa - 09:00\ncall D1 bbb soon -\n",
			"the arrival of D1 at bbb"},
		{"a call that is neither", head + "service D1 daily One\ncall D1 aaa - -\n",
			"neither arrives at nor leaves"},
		{"a service calling once", head + "service D1 daily One\ncall D1 aaa - 09:00\n",
			"a service runs between at least two"},
		{"a service that arrives where it starts", head + "service D1 daily One\ncall D1 aaa 08:00 09:00\ncall D1 bbb 10:00 -\n",
			"which is where it starts from"},
		{"a service that leaves where it finishes", head + "service D1 daily One\ncall D1 aaa - 09:00\ncall D1 bbb 10:00 10:05\n",
			"which is where it finishes"},
		{"a train that arrives the minute it left", head + "service D1 daily One\ncall D1 aaa - 09:00\ncall D1 bbb 09:00 -\n",
			"leaves aaa at 09:00 and reaches bbb at 09:00"},
	}
	for _, c := range cases {
		_, err := ParseString("broken.dat", c.text)
		if err == nil {
			t.Errorf("%s: no error", c.name)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want it to mention %q", c.name, err, c.want)
		}
	}
}

func TestASheetMayRunToThreeDaysAndNoFurther(t *testing.T) {
	// Two crossings of midnight is the most anything does.
	long := read(t, `# name: Long
station aaa 5 Ayton
service X1 daily Long Train
call X1 aaa - 22:00
call X1 bbb 06:00 07:00
call X1 ccc 05:00 -
`)
	held := long.Of("X1")
	if held.Span() != 3 {
		t.Fatalf("it runs over %d day(s)", held.Span())
	}
	if got := held.Arrive().String(); got != "05:00+2" {
		t.Fatalf("it arrives at %s", got)
	}
	// Three crossings is more than the tool believes.
	_, err := ParseString("toolong.dat", `station aaa 5 Ayton
service X1 daily Long Train
call X1 aaa - 22:00
call X1 bbb 06:00 07:00
call X1 ccc 05:00 06:00
call X1 ddd 04:00 -
`)
	if err == nil || !strings.Contains(err.Error(), "runs over more than 3 days") {
		t.Fatalf("a four day train gave %v", err)
	}
}

func TestACallReadsBackTheWayItWasWritten(t *testing.T) {
	s := read(t, line)
	held := s.Of("D1")
	if got := held.Call(0).String(); got != "aaa       -  09:00" {
		t.Fatalf("the first call reads %q", got)
	}
	if got := held.String(); !strings.Contains(got, "D1 Day Train 1, daily, 09:00 aaa to bbb, 11:40, day train") {
		t.Fatalf("the service reads %q", got)
	}
	if got := s.Of("N1").String(); !strings.Contains(got, "sleeper") {
		t.Fatalf("the night train reads %q", got)
	}
}
