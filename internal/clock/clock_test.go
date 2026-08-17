package clock

import (
	"strings"
	"testing"
)

func TestParseTime(t *testing.T) {
	for _, c := range []struct {
		from string
		want int
	}{
		{"00:00", 0},
		{"08:31", 8*60 + 31},
		{"23:59", 23*60 + 59},
		{"  09:05  ", 9*60 + 5},
		{"9:05", 9*60 + 5},
	} {
		got, err := ParseTime(c.from)
		if err != nil {
			t.Errorf("ParseTime(%q): %v", c.from, err)
			continue
		}
		if int(got) != c.want {
			t.Errorf("ParseTime(%q)=%d, want %d", c.from, got, c.want)
		}
	}
	for _, c := range []struct{ from, want string }{
		{"", "is not a time of day"},
		{"0831", "is not a time of day"},
		{"08:3", "is not a time of day"},
		{"08:311", "is not a time of day"},
		{"ab:cd", "the hours read"},
		{"08:cd", "the minutes read"},
		{"24:00", "there is no hour 24"},
		{"-1:00", "there is no hour -1"},
		{"08:60", "there is no minute 60"},
	} {
		_, err := ParseTime(c.from)
		if err == nil {
			t.Errorf("ParseTime(%q) was accepted", c.from)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("ParseTime(%q): %v, want it to mention %q", c.from, err, c.want)
		}
	}
}

func TestMinutesReadBackTheWayTheyWereWritten(t *testing.T) {
	for _, text := range []string{"00:00", "05:40", "08:31", "12:00", "23:59"} {
		got, err := ParseTime(text)
		if err != nil {
			t.Fatalf("ParseTime(%q): %v", text, err)
		}
		if got.String() != text {
			t.Errorf("%q read back as %q", text, got)
		}
	}
	held := Minutes(8*60 + 31)
	if held.Hour() != 8 || held.Minute() != 31 {
		t.Fatalf("08:31 is %d hours and %d minutes", held.Hour(), held.Minute())
	}
}

func TestDurationReadsTheWayATimetablePrintsOne(t *testing.T) {
	for _, c := range []struct {
		from int
		want string
	}{
		{0, "0m"},
		{1, "1m"},
		{59, "59m"},
		{60, "1h00"},
		{95, "1h35"},
		{196, "3h16"},
		{976, "16h16"},
		{1439, "23h59"},
		{1440, "1d 0h00"},
		{1976, "1d 8h56"},
		{-95, "-1h35"},
	} {
		if got := Duration(c.from).String(); got != c.want {
			t.Errorf("%d minutes reads %q, want %q", c.from, got, c.want)
		}
	}
	if got := Duration(196).Minutes(); got != 196 {
		t.Fatalf("196 minutes is %d minutes", got)
	}
}

func TestAStampCarriesTheDayItFallsOn(t *testing.T) {
	// The 23:55 out of somewhere and the 06:40 into somewhere else are eleven hours
	// apart, and a time of day on its own cannot say so.
	late := NewStamp(0, Minutes(23*60+55))
	early := NewStamp(1, Minutes(6*60+40))
	if !late.Before(early) || !early.After(late) {
		t.Fatalf("%s does not come before %s", late, early)
	}
	if got := early.Since(late); got.String() != "6h45" {
		t.Fatalf("%s to %s is %s, want 6h45", late, early, got)
	}
	// The same time of day on the day after is a day later, not nothing later.
	same := NewStamp(1, late.At)
	if got := same.Since(late); int(got) != Day {
		t.Fatalf("%s to %s is %s", late, same, got)
	}
	if late.Equal(same) {
		t.Fatalf("%s and %s came out as the same moment", late, same)
	}
	if got := late.Total(); got != 23*60+55 {
		t.Fatalf("total=%d", got)
	}
	if got := early.Total(); got != Day+6*60+40 {
		t.Fatalf("total=%d", got)
	}
	// Adding rolls over into the days after and back out of them.
	if got := late.Add(Duration(10)); got.Day != 1 || got.At.String() != "00:05" {
		t.Fatalf("%s plus ten minutes is %s", late, got)
	}
	if got := early.Add(Duration(-Day)); got.Day != 0 || got.At != early.At {
		t.Fatalf("%s less a day is %s", early, got)
	}
	if got := NewStamp(0, 5).Add(Duration(-10)); got.Day != -1 || got.At.String() != "23:55" {
		t.Fatalf("00:05 less ten minutes is %s", got)
	}
	// A stamp on the day the journey starts is printed as a plain time, and one on a
	// later day says which.
	if got := late.String(); got != "23:55" {
		t.Fatalf("a stamp on the first day reads %q", got)
	}
	if got := early.String(); got != "06:40+1" {
		t.Fatalf("a stamp on the second day reads %q", got)
	}
}

func TestNextPutsADepartureOnTheDayItNextFalls(t *testing.T) {
	// A traveller ready at 23:40 who asks for the 00:15 is asking about tomorrow.
	after := NewStamp(0, Minutes(23*60+40))
	if got := Next(after, Minutes(15)); got.Day != 1 || got.At.String() != "00:15" {
		t.Fatalf("the 00:15 asked for at 23:40 is %s", got)
	}
	// And one ready at 08:00 who asks for the 08:31 is asking about today.
	after = NewStamp(0, Minutes(8*60))
	if got := Next(after, Minutes(8*60+31)); got.Day != 0 || got.At.String() != "08:31" {
		t.Fatalf("the 08:31 asked for at 08:00 is %s", got)
	}
	// A departure at the very moment the traveller is ready counts as today's.
	if got := Next(after, Minutes(8*60)); got.Day != 0 {
		t.Fatalf("the 08:00 asked for at 08:00 is %s", got)
	}
	// And the day the asking started from is carried through.
	after = NewStamp(2, Minutes(20*60))
	if got := Next(after, Minutes(21*60)); got.Day != 2 {
		t.Fatalf("the 21:00 asked for at 20:00 on the third day is %s", got)
	}
	if got := Next(after, Minutes(6*60)); got.Day != 3 {
		t.Fatalf("the 06:00 asked for at 20:00 on the third day is %s", got)
	}
}

func TestTheDaysOfTheWeekRunFromMonday(t *testing.T) {
	if Monday != 0 || Sunday != 6 {
		t.Fatalf("Monday is %d and Sunday is %d", Monday, Sunday)
	}
	if got := len(Weekdays()); got != 7 {
		t.Fatalf("%d days in the week", got)
	}
	for at, w := range Weekdays() {
		if int(w) != at {
			t.Fatalf("day %d of the week is %d", at, w)
		}
	}
	for _, c := range []struct {
		day         Weekday
		long, short string
	}{
		{Monday, "Monday", "mon"},
		{Friday, "Friday", "fri"},
		{Saturday, "Saturday", "sat"},
		{Sunday, "Sunday", "sun"},
	} {
		if got := c.day.String(); got != c.long {
			t.Errorf("%d reads %q, want %q", c.day, got, c.long)
		}
		if got := c.day.Short(); got != c.short {
			t.Errorf("%d reads %q, want %q", c.day, got, c.short)
		}
	}
	// Plus goes round the week, forwards and backwards.
	for _, c := range []struct {
		from Weekday
		by   int
		want Weekday
	}{
		{Monday, 0, Monday},
		{Friday, 1, Saturday},
		{Sunday, 1, Monday},
		{Saturday, 2, Monday},
		{Monday, 7, Monday},
		{Monday, -1, Sunday},
		{Monday, -8, Sunday},
		{Friday, 9, Sunday},
	} {
		if got := c.from.Plus(c.by); got != c.want {
			t.Errorf("%s plus %d is %s, want %s", c.from, c.by, got, c.want)
		}
	}
	if got := Weekday(9).String(); got != "?" {
		t.Fatalf("a day that is not a day reads %q", got)
	}
	if got := Weekday(-1).Short(); got != "?" {
		t.Fatalf("a day that is not a day reads %q", got)
	}
}

func TestParseWeekday(t *testing.T) {
	for _, c := range []struct {
		from string
		want Weekday
	}{
		{"mon", Monday}, {"MON", Monday}, {"  fri  ", Friday},
		{"sunday", Sunday}, {"Saturday", Saturday},
	} {
		got, err := ParseWeekday(c.from)
		if err != nil {
			t.Errorf("ParseWeekday(%q): %v", c.from, err)
			continue
		}
		if got != c.want {
			t.Errorf("ParseWeekday(%q)=%s, want %s", c.from, got, c.want)
		}
	}
	for _, from := range []string{"", "frid", "moon", "1", "weekend"} {
		if _, err := ParseWeekday(from); err == nil {
			t.Errorf("ParseWeekday(%q) was accepted", from)
		} else if !strings.Contains(err.Error(), "is not a day of the week") {
			t.Errorf("ParseWeekday(%q): %v", from, err)
		}
	}
}
