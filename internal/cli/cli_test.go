package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func run(args ...string) (string, string, int) {
	var out, errs bytes.Buffer
	code := Run(args, &out, &errs)
	return out.String(), errs.String(), code
}

func TestTimetablesCommand(t *testing.T) {
	out, _, code := run("timetables")
	if code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	for _, want := range []string{"europe", "europe-typo", "island"} {
		if !strings.Contains(out, want) {
			t.Fatalf("the list says nothing about %q:\n%s", want, out)
		}
	}
	if _, _, code := run("timetables", "extra"); code != ExitUsage {
		t.Fatalf("an argument to timetables gave exit %d", code)
	}
}

func TestSheetCommand(t *testing.T) {
	out, _, code := run("sheet", "-timetable", "europe")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, out)
	}
	for _, want := range []string{
		"sheet     Across Europe",
		"services  15, calling 32 time(s) between them",
		"called    10 station(s), of which 1 are not listed: kar",
		"night     3 service(s) run past midnight, 2 of them with berths",
		"stations  9 listed, 10m to change anywhere else",
		"par   Paris, Nord to Lyon              45m",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("the report says nothing about %q:\n%s", want, out)
		}
	}
}

func TestServicesCommand(t *testing.T) {
	out, _, code := run("services", "-timetable", "europe")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, out)
	}
	for _, want := range []string{
		"sheet     Across Europe, 15 service(s)",
		"ES9004  daily        08:31    lon   par   11:47        2  3h16     day",
		"EC199   daily        20:40    zur   muc   00:35+1      2  3h55     day",
		"NJ421   mon,wed,fri  19:16    par   vie   11:32+1      3  16h16    sleeper",
		"NJ467   fri-mon      23:35    muc   bud   08:55+1      2  9h20     sleeper",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("the table says nothing about %q:\n%s", want, out)
		}
	}
}

func TestBoardCommand(t *testing.T) {
	out, _, code := run("board", "-timetable", "europe", "-station", "par", "-day", "mon")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, out)
	}
	for _, want := range []string{
		"board     Paris, Nord to Lyon (par), Monday",
		"change    45m",
		"-        12:22    TG9203   daily        zur",
		"-        19:16    NJ421    mon,wed,fri  vie",
		"11:47    -        ES9004   daily        (ends)",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("the board says nothing about %q:\n%s", want, out)
		}
	}
	// A train that does not run today is on the board and marked.
	muc, _, code := run("board", "-timetable", "europe", "-station", "muc", "-day", "fri")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, muc)
	}
	if !strings.Contains(muc, "RJ130    sat,sun      vie      Railjet 130 (not today)") {
		t.Fatalf("the Friday board reads:\n%s", muc)
	}
	if !strings.Contains(muc, "NJ467    fri-mon      bud      Nightjet 467") {
		t.Fatalf("the Friday board reads:\n%s", muc)
	}
	// A station nothing calls at is a finding rather than an empty board.
	out, _, code = run("board", "-timetable", "europe", "-station", "zzz")
	if code != ExitProblem {
		t.Fatalf("exit %d: %s", code, out)
	}
	if !strings.Contains(out, "nothing   no service in this timetable calls at zzz") {
		t.Fatalf("the board reads:\n%s", out)
	}
	// And the station has to be given.
	if _, _, code := run("board", "-timetable", "europe"); code != ExitUsage {
		t.Fatalf("a board with no station gave exit %d", code)
	}
	if _, _, code := run("board", "-timetable", "europe", "-station", "par", "-day", "frid"); code != ExitUsage {
		t.Fatalf("a board on a day that is not a day gave exit %d", code)
	}
}

func TestPlanCommand(t *testing.T) {
	out, _, code := run("plan", "-timetable", "europe", "-from", "lon", "-to", "zur",
		"-day", "mon", "-depart", "07:00")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, out)
	}
	for _, want := range []string{
		"journey   London St Pancras to Zurich HB, leaving Monday after 07:00",
		"depart    08:31 on Monday",
		"arrive    20:26 on Monday",
		"takes     11h55, of which 7h22 riding and 4h33 changing",
		"changes   1, over 0 night(s)",
		"1    08:31    lon   11:47    par   ES9004   daily        3h16",
		"2    16:20    par   20:26    zur   TG9215   daily        4h06     4h33",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("the itinerary says nothing about %q:\n%s", want, out)
		}
	}
	// The 12:22 out of Paris is not a connection off a train that gets in at 11:47,
	// because Paris takes forty-five minutes to cross.
	if strings.Contains(out, "TG9203") {
		t.Fatalf("the 12:22 out of Paris was offered:\n%s", out)
	}
	if strings.Contains(out, "unusable") {
		t.Fatalf("the itinerary the tool offered is one it calls unusable:\n%s", out)
	}
}

func TestPlanRidesThroughTheNight(t *testing.T) {
	out, _, code := run("plan", "-timetable", "europe", "-from", "par", "-to", "vie",
		"-day", "mon", "-depart", "18:00")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, out)
	}
	for _, want := range []string{
		"depart    19:16 on Monday",
		"arrive    11:32+1 on Tuesday",
		"changes   0, over 1 night(s)",
		"berths    1 sleeper leg(s), supplement 39",
		"sleeper   NJ421 carries couchette, sleeper, seat at a supplement of 39",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("the itinerary says nothing about %q:\n%s", want, out)
		}
	}
	// Four trains and a sleeper from London to Budapest.
	bud, _, code := run("plan", "-timetable", "europe", "-from", "lon", "-to", "bud",
		"-day", "mon", "-depart", "07:00")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, bud)
	}
	for _, want := range []string{
		"arrive    08:55+1 on Tuesday",
		"changes   3, over 1 night(s)",
		"4    23:35    muc   08:55+1  bud   NJ467    fri-mon      9h20     5h00",
	} {
		if !strings.Contains(bud, want) {
			t.Fatalf("the itinerary says nothing about %q:\n%s", want, bud)
		}
	}
}

func TestAJourneyThatCannotBeMadeIsAFinding(t *testing.T) {
	out, _, code := run("plan", "-timetable", "europe", "-from", "lon", "-to", "mil",
		"-day", "mon", "-depart", "07:00")
	if code != ExitProblem {
		t.Fatalf("exit %d: %s", code, out)
	}
	if !strings.Contains(out, "there is no way from London St Pancras to Milan Centrale") {
		t.Fatalf("the complaint reads %q", out)
	}
	// And so is one that wants more changes than it is allowed.
	out, _, code = run("plan", "-timetable", "europe", "-from", "lon", "-to", "muc",
		"-day", "mon", "-depart", "07:00", "-changes", "1")
	if code != ExitProblem {
		t.Fatalf("exit %d: %s", code, out)
	}
	if !strings.Contains(out, "with 1 change(s) or fewer") {
		t.Fatalf("the complaint reads %q", out)
	}
}

// TestAMistypedRunningDaysNoteIsRefused covers the note beside a column that nobody
// can read. It is refused where it is read, because the alternative is a service that
// quietly runs on no day at all and a journey that quietly goes the long way round.
func TestAMistypedRunningDaysNoteIsRefused(t *testing.T) {
	for _, command := range [][]string{
		{"sheet", "-timetable", "europe-typo"},
		{"services", "-timetable", "europe-typo"},
		{"board", "-timetable", "europe-typo", "-station", "col"},
		{"plan", "-timetable", "europe-typo", "-from", "lon", "-to", "muc"},
		{"stages", "-timetable", "europe-typo", "-from", "lon", "-to", "muc"},
		{"check", "-timetable", "europe-typo", "-from", "lon", "-to", "muc"},
	} {
		out, errs, code := run(command...)
		if code != ExitProblem {
			t.Errorf("%s gave exit %d\nout: %s\nerr: %s", command[0], code, out, errs)
			continue
		}
		for _, want := range []string{
			"the running days of IC118",
			`"mon-frid"`,
			`"frid" is not a day of the week`,
		} {
			if !strings.Contains(out, want) {
				t.Errorf("%s says nothing about %q:\n%s", command[0], want, out)
			}
		}
	}
	// The same timetable with the note spelt right goes through.
	if _, _, code := run("sheet", "-timetable", "europe"); code != ExitOK {
		t.Fatalf("europe gave exit %d", code)
	}
}

func TestStagesCommand(t *testing.T) {
	out, _, code := run("stages", "-timetable", "europe", "-from", "mil", "-to", "bud",
		"-day", "wed", "-depart", "06:00")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, out)
	}
	for _, want := range []string{
		"stages    Milan Centrale to Budapest Keleti, leaving on a Wednesday",
		"split     2 stage(s): 2 day(s) of travelling, 0 night(s) on a train and 1 ashore",
		"longest   13h44 of travelling in one day",
		"rooms     1 night(s) to find a bed for on the way",
		"1   Wednesday  mil   07:23    muc   21:07        2   13h44    day, a long one",
		"2   Thursday   muc   08:29+1  bud   16:19+1      2   7h50     day",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("the report says nothing about %q:\n%s", want, out)
		}
	}
	// A night on a sleeper is a stage of its own and does not count as a room to find.
	night, _, code := run("stages", "-timetable", "europe", "-from", "par", "-to", "vie",
		"-day", "mon", "-depart", "18:00")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, night)
	}
	for _, want := range []string{
		"split     1 stage(s): 0 day(s) of travelling, 1 night(s) on a train and 0 ashore",
		"night, couchette/sleeper/seat",
	} {
		if !strings.Contains(night, want) {
			t.Fatalf("the report says nothing about %q:\n%s", want, night)
		}
	}
	if strings.Contains(night, "rooms     ") {
		t.Fatalf("a night on a sleeper was counted as a room to find:\n%s", night)
	}
}

func TestCheckCommand(t *testing.T) {
	out, _, code := run("check", "-timetable", "europe", "-from", "lon", "-to", "zur",
		"-day", "mon", "-depart", "07:00")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, out)
	}
	for _, want := range []string{
		"sheet     Across Europe",
		"journey   London St Pancras to Zurich HB",
		"stages    London St Pancras to Zurich HB, leaving on a Monday",
		"usable    every train runs on the day it is caught and every change is long enough",
		"stages    the stages account for the whole journey",
		"repeat    planning it again gives the same itinerary",
		"index     the timetable still holds every call it was read with",
		"verdict   this is a journey somebody could make",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("the check says nothing about %q:\n%s", want, out)
		}
	}
	// The sections come in the order the work is done in.
	at := func(text string) int { return strings.Index(out, text) }
	if !(at("sheet     Across") < at("journey   London") &&
		at("journey   London") < at("stages    London") &&
		at("stages    London") < at("usable    ") &&
		at("usable    ") < at("verdict   this is a journey")) {
		t.Fatalf("the sections are out of order:\n%s", out)
	}

	// A journey over a night on a sleeper, and a small timetable, both go through.
	for _, args := range [][]string{
		{"check", "-timetable", "europe", "-from", "par", "-to", "vie", "-day", "mon", "-depart", "18:00"},
		{"check", "-timetable", "europe", "-from", "muc", "-to", "bud", "-day", "fri", "-depart", "20:00"},
		{"check", "-timetable", "europe", "-from", "mil", "-to", "bud", "-day", "wed", "-depart", "06:00"},
		{"check", "-timetable", "island", "-from", "har", "-to", "sum", "-day", "mon", "-depart", "08:00"},
	} {
		got, _, code := run(args...)
		if code != ExitOK {
			t.Errorf("%s to %s on %s gave exit %d:\n%s", args[4], args[6], args[8], code, got)
			continue
		}
		if !strings.Contains(got, "verdict   this is a journey somebody could make") {
			t.Errorf("%s to %s: the verdict reads:\n%s", args[4], args[6], got)
		}
	}
}

func TestCommandsReadFilesToo(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hand.dat")
	if err := os.WriteFile(path, []byte(`# name: Hand Line
# interchange: 6
station aaa 15 Ayton
station bbb 6 Beeford
service H1 daily Hand Train 1
call H1 aaa - 10:00
call H1 bbb 11:30 -
service H2 daily Hand Train 2
call H2 bbb - 11:45
call H2 ccc 12:30 -
`), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	out, _, code := run("plan", "-file", path, "-from", "aaa", "-to", "ccc", "-depart", "09:00")
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, out)
	}
	for _, want := range []string{
		"journey   Ayton to ccc, leaving Monday after 09:00",
		"1    10:00    aaa   11:30    bbb   H1       daily",
		"2    11:45    bbb   12:30    ccc   H2       daily        45m      15m",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("the hand-written line says nothing about %q:\n%s", want, out)
		}
	}
	// A file that will not parse is a finding about the timetable, not a usage error.
	broken := filepath.Join(dir, "broken.dat")
	if err := os.WriteFile(broken, []byte("wagon H1 daily thing\n"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	out, _, code = run("sheet", "-file", broken)
	if code != ExitProblem {
		t.Fatalf("exit %d: %s", code, out)
	}
	if !strings.Contains(out, "is not a kind of line") {
		t.Fatalf("the complaint reads %q", out)
	}
}

func TestUsageErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"nothing at all", nil},
		{"an unknown command", []string{"fares"}},
		{"an unknown option", []string{"sheet", "-timetables", "europe"}},
		{"a stray argument", []string{"sheet", "europe"}},
		{"no source", []string{"sheet"}},
		{"both sources", []string{"sheet", "-timetable", "europe", "-file", "hand.dat"}},
		{"a file that is not there", []string{"sheet", "-file", "no-such-file.dat"}},
		{"a timetable that is not on the shelf", []string{"sheet", "-timetable", "nosuch"}},
		{"no from or to", []string{"plan", "-timetable", "europe"}},
		{"no to", []string{"plan", "-timetable", "europe", "-from", "lon"}},
		{"a day that is not a day", []string{"plan", "-timetable", "europe", "-from", "lon",
			"-to", "zur", "-day", "frid"}},
		{"a time that is not a time", []string{"plan", "-timetable", "europe", "-from", "lon",
			"-to", "zur", "-depart", "soon"}},
		{"a negative number of changes", []string{"plan", "-timetable", "europe", "-from", "lon",
			"-to", "zur", "-changes", "-1"}},
		{"more changes than the tool searches", []string{"plan", "-timetable", "europe",
			"-from", "lon", "-to", "zur", "-changes", "99"}},
	}
	for _, c := range cases {
		out, errs, code := run(c.args...)
		if code != ExitUsage {
			t.Errorf("%s: exit %d\nout: %s\nerr: %s", c.name, code, out, errs)
		}
	}
	out, _, code := run("help")
	if code != ExitOK || !strings.Contains(out, "plan a journey across a printed railway timetable") {
		t.Fatalf("help gave exit %d: %s", code, out)
	}
	if !strings.Contains(out, "06:00 by default") {
		t.Fatalf("the help does not quote the default departure:\n%s", out)
	}
	if !strings.Contains(out, "4 by default") {
		t.Fatalf("the help does not quote the default number of changes:\n%s", out)
	}
	for _, flag := range []string{"-h", "-help", "--help"} {
		if _, _, code := run(flag); code != ExitOK {
			t.Errorf("%s gave exit %d", flag, code)
		}
	}
}
