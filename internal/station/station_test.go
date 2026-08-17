package station

import (
	"strings"
	"testing"

	"slowcoach/internal/clock"
)

func filled(t *testing.T) *Set {
	t.Helper()
	s := NewSet()
	for _, held := range []Station{
		{Code: "LON", Name: "London St Pancras", Interchange: 25, Line: 3},
		{Code: "par", Name: "Paris, Nord to Lyon", Interchange: 45, Line: 4},
		{Code: "zur", Name: "Zurich HB", Interchange: 12, Line: 5},
	} {
		if err := s.Add(held); err != nil {
			t.Fatalf("Add(%s): %v", held.Code, err)
		}
	}
	return s
}

func TestTheSetHoldsWhatTheTimetableListed(t *testing.T) {
	s := filled(t)
	if s.Len() != 3 {
		t.Fatalf("%d stations, want 3", s.Len())
	}
	if got := strings.Join(s.Codes(), ","); got != "lon,par,zur" {
		t.Fatalf("in the order listed=%q", got)
	}
	if got := strings.Join(s.Sorted(), ","); got != "lon,par,zur" {
		t.Fatalf("sorted=%q", got)
	}
	// A code is read without regard to case or space.
	for _, code := range []string{"lon", "LON", "  Lon  "} {
		held := s.Of(code)
		if held == nil {
			t.Fatalf("%q is not in the set", code)
		}
		if held.Code != "lon" || held.Name != "London St Pancras" {
			t.Fatalf("%q came back as %+v", code, held)
		}
	}
	if !s.Lists("par") || s.Lists("bud") {
		t.Fatalf("par=%v bud=%v", s.Lists("par"), s.Lists("bud"))
	}
	// What is handed out belongs to the caller.
	codes := s.Codes()
	codes[0] = "rewritten"
	if again := s.Codes(); again[0] != "lon" {
		t.Fatalf("writing into the codes changed the set")
	}
	sorted := s.Sorted()
	sorted[0] = "rewritten"
	if again := s.Sorted(); again[0] != "lon" {
		t.Fatalf("writing into the sorted codes changed the set")
	}
}

// TestAStationTheTimetableDoesNotListFallsBackToTheDefault covers the wayside halts.
// A timetable lists the stations worth listing; a halt that one train runs through and
// nobody changes at is left out, and that is not an error. So a question about it is
// answered out of the default rather than refused.
func TestAStationTheTimetableDoesNotListFallsBackToTheDefault(t *testing.T) {
	s := filled(t)
	if s.Default != DefaultInterchange {
		t.Fatalf("the default is %s, want %s", s.Default, DefaultInterchange)
	}
	if s.Of("kar") != nil {
		t.Fatalf("a station that was never listed came back as something")
	}
	// The name falls back to the code and the interchange time to the default.
	if got := s.Name("kar"); got != "kar" {
		t.Fatalf("an unlisted station is called %q", got)
	}
	if got := s.Interchange("kar"); got != s.Default {
		t.Fatalf("an unlisted station takes %s to change at", got)
	}
	// A timetable may say what the default is.
	s.Default = clock.Duration(8)
	if got := s.Interchange("kar"); got != clock.Duration(8) {
		t.Fatalf("an unlisted station takes %s to change at", got)
	}
	// And a listed station is unaffected by the default.
	if got := s.Interchange("par"); got != clock.Duration(45) {
		t.Fatalf("Paris takes %s to change at", got)
	}
	if got := s.Name("PAR"); got != "Paris, Nord to Lyon" {
		t.Fatalf("Paris is called %q", got)
	}
}

func TestAddRefusesWhatItCannotHold(t *testing.T) {
	s := filled(t)
	if err := s.Add(Station{Code: "  ", Name: "nowhere"}); err == nil ||
		!strings.Contains(err.Error(), "has no code") {
		t.Fatalf("a station with no code gave %v", err)
	}
	if err := s.Add(Station{Code: "PAR", Name: "Paris again", Line: 9}); err == nil ||
		!strings.Contains(err.Error(), "is already listed on line 4") {
		t.Fatalf("a station listed twice gave %v", err)
	}
	if s.Len() != 3 {
		t.Fatalf("%d stations after two refusals", s.Len())
	}
}

func TestSlowestIsTheStationMostLikelyToCostAConnection(t *testing.T) {
	s := filled(t)
	held := s.Slowest()
	if held == nil || held.Code != "par" {
		t.Fatalf("the slowest station is %v", held)
	}
	if got := NewSet().Slowest(); got != nil {
		t.Fatalf("the slowest of no stations is %v", got)
	}
}

func TestRender(t *testing.T) {
	s := filled(t)
	got := s.Render()
	for _, want := range []string{
		"stations  3 listed, 10m to change anywhere else",
		"code  station                        change",
		"lon   London St Pancras                25m",
		"par   Paris, Nord to Lyon              45m",
		"zur   Zurich HB                        12m",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("the table says nothing about %q:\n%s", want, got)
		}
	}
	// The stations come out in code order rather than the order they were listed.
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	if len(lines) != 5 {
		t.Fatalf("%d lines:\n%s", len(lines), got)
	}
}

func TestAFixSaysWhatItIs(t *testing.T) {
	held := Station{Code: "par", Name: "Paris, Nord to Lyon", Interchange: 45}
	if got := held.String(); got != "par Paris, Nord to Lyon, 45m to change" {
		t.Fatalf("the station reads %q", got)
	}
}

func TestClean(t *testing.T) {
	for _, c := range []struct{ from, want string }{
		{"lon", "lon"}, {"LON", "lon"}, {"  Lon ", "lon"}, {"", ""}, {"   ", ""},
	} {
		if got := Clean(c.from); got != c.want {
			t.Errorf("Clean(%q)=%q, want %q", c.from, got, c.want)
		}
	}
}
