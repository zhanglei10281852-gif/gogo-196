// Package cli is the command line of the tool.
//
// The commands follow the order the work is done in: read the timetable, look at what
// leaves from a station, plan a journey across it, break the journey into the days it
// is travelled over. check runs the lot on one journey and says whether the itinerary
// is one somebody could make.
//
// Three exit codes are used. Nought is success. One means the command was understood
// and carried out, and the answer is that something is wrong with the journey or with
// the timetable. Two means the command line itself was not understood.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"slowcoach/internal/clock"
	"slowcoach/internal/dataset"
	"slowcoach/internal/plan"
	"slowcoach/internal/service"
	"slowcoach/internal/stages"
	"slowcoach/internal/timetable"
)

// The exit codes the tool uses.
const (
	ExitOK      = 0
	ExitProblem = 1
	ExitUsage   = 2
)

const usage = `slowcoach - plan a journey across a printed railway timetable

usage: slowcoach <command> [options]

commands
  sheet       describe a timetable: its stations, its services and its night trains
  services    list the services with the days they run on
  board       what leaves from one station
  plan        the earliest way from one station to another
  stages      the same journey broken into the days it is travelled over
  check       plan a journey and say whether the itinerary is one anybody could make
  timetables  list the timetables that ship with the tool
  help        print this text

where the timetable comes from
  -timetable NAME   use a timetable that ships with the tool
  -file PATH        read a timetable file

options
  -station CODE     which station (board)
  -from CODE        where the journey starts (plan, stages, check)
  -to CODE          where the journey ends (plan, stages, check)
  -day DAY          the day of the week the journey starts, mon by default
  -depart TIME      the time of day to leave after, %s by default
  -changes N        the most changes the journey may have, %d by default

exit codes
  0 the command succeeded
  1 the command ran and found something wrong with the journey or the timetable
  2 the command line was not understood
`

// DefaultDepart is the time of day a journey leaves after when the traveller does not
// say.
const DefaultDepart = clock.Minutes(6 * 60)

func usageText() string { return fmt.Sprintf(usage, DefaultDepart, plan.DefaultChanges) }

// Run carries out one command line and answers with the exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(stderr, usageText())
		return ExitUsage
	}
	switch args[0] {
	case "sheet":
		return sheetCmd(args[1:], stdout, stderr)
	case "services":
		return servicesCmd(args[1:], stdout, stderr)
	case "board":
		return boardCmd(args[1:], stdout, stderr)
	case "plan":
		return planCmd(args[1:], stdout, stderr)
	case "stages":
		return stagesCmd(args[1:], stdout, stderr)
	case "check":
		return checkCmd(args[1:], stdout, stderr)
	case "timetables":
		if len(args) > 1 {
			fmt.Fprintf(stderr, "slowcoach timetables takes no arguments\n")
			return ExitUsage
		}
		fmt.Fprint(stdout, dataset.Catalogue())
		return ExitOK
	case "help", "-h", "-help", "--help":
		fmt.Fprint(stdout, usageText())
		return ExitOK
	default:
		fmt.Fprintf(stderr, "slowcoach: %s is not a command\n\n%s", args[0], usageText())
		return ExitUsage
	}
}

// usageError marks a complaint about the command line rather than about the timetable.
type usageError struct{ err error }

func (u usageError) Error() string { return u.err.Error() }
func (u usageError) Unwrap() error { return u.err }

func usagef(format string, a ...any) error {
	return usageError{err: fmt.Errorf(format, a...)}
}

// fail reports an error and answers with the exit code that goes with it: a misread
// command line goes to the error stream and exits two, and a journey that cannot be
// made is an answer and goes to the output.
func fail(stdout, stderr io.Writer, command string, err error) int {
	var u usageError
	if errors.As(err, &u) {
		fmt.Fprintf(stderr, "slowcoach %s: %v\n", command, err)
		return ExitUsage
	}
	fmt.Fprintf(stdout, "slowcoach %s: %v\n", command, err)
	return ExitProblem
}

// source is where a command is to read its timetable from.
type source struct {
	name string
	path string
}

func (s *source) register(fs *flag.FlagSet) {
	fs.StringVar(&s.name, "timetable", "", "a timetable that ships with the tool")
	fs.StringVar(&s.path, "file", "", "a timetable file")
}

func (s *source) read() (*service.Sheet, error) {
	switch {
	case s.name != "" && s.path != "":
		return nil, usagef("give either -timetable or -file, not both")
	case s.name != "":
		held := dataset.Of(s.name)
		if held == nil {
			return nil, usagef("there is no timetable called %q; the timetables are %s",
				s.name, strings.Join(dataset.Names(), ", "))
		}
		return service.ParseString(held.Name, held.Data)
	case s.path != "":
		raw, err := os.ReadFile(s.path)
		if err != nil {
			return nil, usagef("%v", err)
		}
		return service.Parse(s.path, strings.NewReader(string(raw)))
	default:
		return nil, usagef("nothing to read: give -timetable %s, or -file with a timetable file",
			strings.Join(dataset.Names(), "|"))
	}
}

// index reads a timetable and indexes it by station.
func (s *source) index() (*timetable.Table, error) {
	held, err := s.read()
	if err != nil {
		return nil, err
	}
	return timetable.Build(held)
}

// wanted is the journey a command was asked for.
type wanted struct {
	from    string
	to      string
	day     string
	depart  string
	changes int
}

func (w *wanted) register(fs *flag.FlagSet) {
	fs.StringVar(&w.from, "from", "", "where the journey starts")
	fs.StringVar(&w.to, "to", "", "where the journey ends")
	fs.StringVar(&w.day, "day", "mon", "the day of the week the journey starts")
	fs.StringVar(&w.depart, "depart", DefaultDepart.String(), "the time of day to leave after")
	fs.IntVar(&w.changes, "changes", plan.DefaultChanges, "the most changes the journey may have")
}

func (w *wanted) options() (plan.Options, error) {
	var out plan.Options
	if strings.TrimSpace(w.from) == "" || strings.TrimSpace(w.to) == "" {
		return out, usagef("give both -from and -to")
	}
	day, err := clock.ParseWeekday(w.day)
	if err != nil {
		return out, usagef("%v", err)
	}
	depart, err := clock.ParseTime(w.depart)
	if err != nil {
		return out, usagef("%v", err)
	}
	if w.changes < 0 {
		return out, usagef("a journey cannot have %d changes", w.changes)
	}
	if w.changes > plan.MaxChanges {
		return out, usagef("this tool searches over at most %d changes", plan.MaxChanges)
	}
	return plan.Options{Day: day, Depart: depart, Changes: w.changes}, nil
}

// parse runs a flag set and turns a parse failure into the usage exit code.
func parse(fs *flag.FlagSet, args []string, stderr io.Writer) (bool, int) {
	fs.SetOutput(stderr)
	if err := fs.Parse(args); err != nil {
		return false, ExitUsage
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "slowcoach %s: %s is not an option\n", fs.Name(), fs.Arg(0))
		return false, ExitUsage
	}
	return true, ExitOK
}

func sheetCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("sheet", flag.ContinueOnError)
	var src source
	src.register(fs)
	if ok, code := parse(fs, args, stderr); !ok {
		return code
	}
	held, err := src.read()
	if err != nil {
		return fail(stdout, stderr, "sheet", err)
	}
	fmt.Fprint(stdout, held.Render())
	return ExitOK
}

func servicesCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("services", flag.ContinueOnError)
	var src source
	src.register(fs)
	if ok, code := parse(fs, args, stderr); !ok {
		return code
	}
	held, err := src.read()
	if err != nil {
		return fail(stdout, stderr, "services", err)
	}
	fmt.Fprintf(stdout, "sheet     %s, %d service(s)\n", held.Name, held.Len())
	fmt.Fprint(stdout, held.RenderServices())
	return ExitOK
}

func boardCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("board", flag.ContinueOnError)
	var src source
	src.register(fs)
	at := fs.String("station", "", "which station")
	day := fs.String("day", "mon", "the day of the week")
	if ok, code := parse(fs, args, stderr); !ok {
		return code
	}
	if strings.TrimSpace(*at) == "" {
		fmt.Fprintf(stderr, "slowcoach board: give -station with a station code\n")
		return ExitUsage
	}
	week, err := clock.ParseWeekday(*day)
	if err != nil {
		fmt.Fprintf(stderr, "slowcoach board: %v\n", err)
		return ExitUsage
	}
	t, err := src.index()
	if err != nil {
		return fail(stdout, stderr, "board", err)
	}
	fmt.Fprint(stdout, t.Render(*at, week))
	if t.Count(*at) == 0 {
		return ExitProblem
	}
	return ExitOK
}

func planCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	var src source
	var want wanted
	src.register(fs)
	want.register(fs)
	if ok, code := parse(fs, args, stderr); !ok {
		return code
	}
	options, err := want.options()
	if err != nil {
		return fail(stdout, stderr, "plan", err)
	}
	t, err := src.index()
	if err != nil {
		return fail(stdout, stderr, "plan", err)
	}
	held, err := plan.Plan(t, want.from, want.to, options)
	if err != nil {
		return fail(stdout, stderr, "plan", err)
	}
	fmt.Fprint(stdout, held.Render(t.Stations()))
	if ok, why := held.Check(t.Stations()); !ok {
		fmt.Fprintf(stdout, "unusable  %s\n", why)
		return ExitProblem
	}
	return ExitOK
}

func stagesCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("stages", flag.ContinueOnError)
	var src source
	var want wanted
	src.register(fs)
	want.register(fs)
	if ok, code := parse(fs, args, stderr); !ok {
		return code
	}
	options, err := want.options()
	if err != nil {
		return fail(stdout, stderr, "stages", err)
	}
	t, err := src.index()
	if err != nil {
		return fail(stdout, stderr, "stages", err)
	}
	held, err := plan.Plan(t, want.from, want.to, options)
	if err != nil {
		return fail(stdout, stderr, "stages", err)
	}
	split, err := stages.Of(held, t.Stations())
	if err != nil {
		return fail(stdout, stderr, "stages", err)
	}
	fmt.Fprint(stdout, split.Render(t.Stations()))
	if split.Rough > 0 {
		return ExitProblem
	}
	return ExitOK
}

func checkCmd(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	var src source
	var want wanted
	src.register(fs)
	want.register(fs)
	if ok, code := parse(fs, args, stderr); !ok {
		return code
	}
	options, err := want.options()
	if err != nil {
		return fail(stdout, stderr, "check", err)
	}
	sheet, err := src.read()
	if err != nil {
		return fail(stdout, stderr, "check", err)
	}
	fmt.Fprint(stdout, sheet.Render())
	fmt.Fprintf(stdout, "\n")

	t, err := timetable.Build(sheet)
	if err != nil {
		return fail(stdout, stderr, "check", err)
	}
	held, err := plan.Plan(t, want.from, want.to, options)
	if err != nil {
		return fail(stdout, stderr, "check", err)
	}
	fmt.Fprint(stdout, held.Render(t.Stations()))
	fmt.Fprintf(stdout, "\n")

	split, err := stages.Of(held, t.Stations())
	if err != nil {
		return fail(stdout, stderr, "check", err)
	}
	fmt.Fprint(stdout, split.Render(t.Stations()))
	fmt.Fprintf(stdout, "\n")

	problems := 0

	// The itinerary has to be a journey somebody could make: the legs joining up,
	// every train running on the day it is caught, and every change long enough.
	if ok, why := held.Check(t.Stations()); !ok {
		problems++
		fmt.Fprintf(stdout, "usable    %s\n", why)
	} else {
		fmt.Fprintf(stdout, "usable    every train runs on the day it is caught and every change is long enough\n")
	}

	// The stages have to account for the whole journey.
	if ok, why := split.Sound(held); !ok {
		problems++
		fmt.Fprintf(stdout, "stages    %s\n", why)
	} else {
		fmt.Fprintf(stdout, "stages    the stages account for the whole journey\n")
	}

	// Planning the same journey a second time has to give the same itinerary. Nothing
	// about a timetable changes between one question and the next, so if it does not,
	// something is answering out of an index it has written on.
	again, err := plan.Plan(t, want.from, want.to, options)
	if err != nil {
		problems++
		fmt.Fprintf(stdout, "repeat    planning it again gave nothing: %v\n", err)
	} else if !held.Same(again) {
		problems++
		fmt.Fprintf(stdout, "repeat    planning it again gave a different itinerary: %s to %s in %d train(s) against %s to %s in %d\n",
			held.Board(), held.Arrive(), held.Len(), again.Board(), again.Arrive(), again.Len())
	} else {
		fmt.Fprintf(stdout, "repeat    planning it again gives the same itinerary\n")
	}

	// And the timetable has to still hold the trains it was read with.
	if ok, why := t.Intact(); !ok {
		problems++
		fmt.Fprintf(stdout, "index     the timetable is no longer the one that was read: %s\n", why)
	} else {
		fmt.Fprintf(stdout, "index     the timetable still holds every call it was read with\n")
	}

	fmt.Fprintf(stdout, "\n")
	switch problems {
	case 0:
		fmt.Fprintf(stdout, "verdict   this is a journey somebody could make\n")
		return ExitOK
	case 1:
		fmt.Fprintf(stdout, "verdict   one thing is wrong with this journey\n")
		return ExitProblem
	default:
		fmt.Fprintf(stdout, "verdict   %d things are wrong with this journey\n", problems)
		return ExitProblem
	}
}
