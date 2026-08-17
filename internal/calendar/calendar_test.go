package calendar

import (
	"strings"
	"testing"

	"slowcoach/internal/clock"
)

func TestParseTheNotesBesideAColumn(t *testing.T) {
	for _, c := range []struct {
		from string
		days []clock.Weekday
	}{
		{"daily", clock.Weekdays()},
		{"weekdays", []clock.Weekday{clock.Monday, clock.Tuesday, clock.Wednesday,
			clock.Thursday, clock.Friday}},
		{"weekends", []clock.Weekday{clock.Saturday, clock.Sunday}},
		{"mon", []clock.Weekday{clock.Monday}},
		{"sun", []clock.Weekday{clock.Sunday}},
		{"mon-fri", []clock.Weekday{clock.Monday, clock.Tuesday, clock.Wednesday,
			clock.Thursday, clock.Friday}},
		{"sat,sun", []clock.Weekday{clock.Saturday, clock.Sunday}},
		{"mon,wed,fri", []clock.Weekday{clock.Monday, clock.Wednesday, clock.Friday}},
		{"  MON , WED  ", []clock.Weekday{clock.Monday, clock.Wednesday}},
		{"mon-sun", clock.Weekdays()},
		{"tue-thu,sat", []clock.Weekday{clock.Tuesday, clock.Wednesday, clock.Thursday,
			clock.Saturday}},
	} {
		got, err := Parse(c.from)
		if err != nil {
			t.Errorf("Parse(%q): %v", c.from, err)
			continue
		}
		for _, w := range clock.Weekdays() {
			want := false
			for _, one := range c.days {
				if one == w {
					want = true
				}
			}
			if got.Runs(w) != want {
				t.Errorf("Parse(%q) runs on %s=%v, want %v", c.from, w, got.Runs(w), want)
			}
		}
		if got.Count() != len(c.days) {
			t.Errorf("Parse(%q) runs on %d day(s), want %d", c.from, got.Count(), len(c.days))
		}
	}
}

// TestARunOfDaysMayGoRoundTheEndOfTheWeek covers the note beside a summer weekend
// train. Friday to Monday is the four nights of a long weekend, and it is written the
// way a timetable writes it rather than split into two pieces at the end of the week.
func TestARunOfDaysMayGoRoundTheEndOfTheWeek(t *testing.T) {
	for _, c := range []struct {
		from  string
		count int
		days  []clock.Weekday
	}{
		{"fri-mon", 4, []clock.Weekday{clock.Friday, clock.Saturday, clock.Sunday, clock.Monday}},
		{"sat-tue", 4, []clock.Weekday{clock.Saturday, clock.Sunday, clock.Monday, clock.Tuesday}},
		{"sun-mon", 2, []clock.Weekday{clock.Sunday, clock.Monday}},
		{"thu-wed", 7, clock.Weekdays()},
		{"wed-wed", 1, []clock.Weekday{clock.Wednesday}},
	} {
		got, err := Parse(c.from)
		if err != nil {
			t.Errorf("Parse(%q): %v", c.from, err)
			continue
		}
		if got.Count() != c.count {
			t.Errorf("Parse(%q) runs on %d day(s), want %d: %s", c.from, got.Count(), c.count, got)
		}
		for _, w := range c.days {
			if !got.Runs(w) {
				t.Errorf("Parse(%q) does not run on %s", c.from, w)
			}
		}
	}
	// A run that goes round the week is not the same as one that does not.
	round, err := Parse("fri-mon")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	forward, err := Parse("mon-fri")
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if round == forward {
		t.Fatalf("fri-mon and mon-fri came out the same: %s", round)
	}
	if round.Runs(clock.Wednesday) {
		t.Fatalf("fri-mon runs on a Wednesday: %s", round)
	}
	if !round.Runs(clock.Sunday) {
		t.Fatalf("fri-mon does not run on a Sunday: %s", round)
	}
}

func TestTheSetReadsBackTheWayATimetablePrintsIt(t *testing.T) {
	for _, c := range []struct{ from, want string }{
		{"daily", "daily"},
		{"mon-sun", "daily"},
		{"weekdays", "mon-fri"},
		{"mon-fri", "mon-fri"},
		{"weekends", "sat,sun"},
		{"sat,sun", "sat,sun"},
		{"mon", "mon"},
		{"tue-thu", "tue-thu"},
		{"fri-mon", "fri-mon"},
		{"mon,wed,fri", "mon,wed,fri"},
	} {
		got, err := Parse(c.from)
		if err != nil {
			t.Errorf("Parse(%q): %v", c.from, err)
			continue
		}
		if got.String() != c.want {
			t.Errorf("Parse(%q) reads %q, want %q", c.from, got, c.want)
		}
		// And what it reads back as parses to the same thing.
		again, err := Parse(got.String())
		if err != nil {
			t.Errorf("Parse(%q): %v", got, err)
			continue
		}
		if again != got {
			t.Errorf("%q read back as %q", got, again)
		}
	}
	if got := Never.String(); got != "never" {
		t.Fatalf("no days at all reads %q", got)
	}
}

func TestLongWritesTheSetOutInFull(t *testing.T) {
	for _, c := range []struct{ from, want string }{
		{"daily", "every day"},
		{"mon", "Mondays only"},
		{"sat,sun", "Saturday and Sunday"},
		{"mon,wed,fri", "Monday, Wednesday and Friday"},
		{"fri-mon", "Monday, Friday, Saturday and Sunday"},
	} {
		got, err := Parse(c.from)
		if err != nil {
			t.Fatalf("Parse(%q): %v", c.from, err)
		}
		if held := got.Long(); held != c.want {
			t.Errorf("Parse(%q).Long()=%q, want %q", c.from, held, c.want)
		}
	}
	if got := Never.Long(); got != "no day at all" {
		t.Fatalf("no days at all reads %q", got)
	}
}

func TestParseRefusesANoteNobodyCanRead(t *testing.T) {
	for _, c := range []struct{ from, want string }{
		{"", "no running days against it"},
		{"   ", "no running days against it"},
		{"mon-frid", "is not a day of the week"},
		{"frid", "is not a day of the week"},
		{"moon-fri", "is not a day of the week"},
		{"mon,,fri", "empty part between its commas"},
		{"mon,", "empty part between its commas"},
		{"never", "is not a day of the week"},
		{"1-5", "is not a day of the week"},
	} {
		_, err := Parse(c.from)
		if err == nil {
			t.Errorf("Parse(%q) was accepted", c.from)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("Parse(%q): %v, want it to mention %q", c.from, err, c.want)
		}
	}
	// The whole note is quoted back so that the line it came from can be found.
	_, err := Parse("mon-frid")
	if err == nil || !strings.Contains(err.Error(), `"mon-frid"`) {
		t.Fatalf("%v, want it to quote the note", err)
	}
}

func TestTheSetsATimetableNames(t *testing.T) {
	if Daily.Count() != 7 {
		t.Fatalf("daily runs on %d day(s)", Daily.Count())
	}
	if Weekdays.Count() != 5 || Weekends.Count() != 2 {
		t.Fatalf("weekdays=%d weekends=%d", Weekdays.Count(), Weekends.Count())
	}
	if !Never.Empty() || Daily.Empty() {
		t.Fatalf("never=%v daily=%v", Never.Empty(), Daily.Empty())
	}
	if Weekdays&Weekends != Never {
		t.Fatalf("weekdays and weekends share a day")
	}
	if Weekdays|Weekends != Daily {
		t.Fatalf("weekdays and weekends together are not every day")
	}
	for _, w := range clock.Weekdays() {
		if !Of(w).Runs(w) {
			t.Fatalf("the set holding %s does not run on it", w)
		}
		if Of(w).Count() != 1 {
			t.Fatalf("the set holding %s holds %d days", w, Of(w).Count())
		}
		if got := Never.With(w); !got.Runs(w) || got.Count() != 1 {
			t.Fatalf("nothing with %s added is %s", w, got)
		}
	}
}
