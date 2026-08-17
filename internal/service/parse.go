package service

import (
	"bufio"
	"fmt"
	"io"
	"strconv"
	"strings"

	"slowcoach/internal/calendar"
	"slowcoach/internal/clock"
	"slowcoach/internal/station"
)

// MaxInterchange is the longest interchange time this tool will believe, in minutes.
const MaxInterchange = 240

// Parse reads a timetable.
//
// Lines beginning with a hash carry the name of the timetable and the default
// interchange time. Every other line begins with a word saying what it is: station,
// service, sleeper or call. The calls of a service follow it and are put in the order
// the file gives them, which is the order the train runs in.
func Parse(source string, r io.Reader) (*Sheet, error) {
	s := &Sheet{
		Source:   source,
		Stations: station.NewSet(),
		byCode:   make(map[string]*Service),
	}
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	line := 0
	for scanner.Scan() {
		line++
		text := strings.TrimSpace(scanner.Text())
		if text == "" {
			continue
		}
		if strings.HasPrefix(text, "#") {
			if err := s.header(line, strings.TrimSpace(strings.TrimPrefix(text, "#"))); err != nil {
				return nil, err
			}
			continue
		}
		fields := strings.Fields(text)
		var err error
		switch strings.ToLower(fields[0]) {
		case "station":
			err = s.readStation(line, fields[1:])
		case "service":
			err = s.readService(line, fields[1:])
		case "sleeper":
			err = s.readSleeper(line, fields[1:])
		case "call":
			err = s.readCall(line, fields[1:])
		default:
			err = fmt.Errorf("%s line %d: %q is not a kind of line; the kinds are station, service, sleeper and call",
				source, line, fields[0])
		}
		if err != nil {
			return nil, err
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("%s: %v", source, err)
	}
	if s.Name == "" {
		s.Name = source
	}
	if len(s.services) == 0 {
		return nil, fmt.Errorf("%s: the file holds no service", source)
	}
	for _, held := range s.services {
		if err := s.finish(held); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// ParseString reads a timetable held in a string.
func ParseString(source, text string) (*Sheet, error) {
	return Parse(source, strings.NewReader(text))
}

func (s *Sheet) header(line int, text string) error {
	cut := strings.Index(text, ":")
	if cut < 0 {
		return nil
	}
	key := strings.ToLower(strings.TrimSpace(text[:cut]))
	value := strings.TrimSpace(text[cut+1:])
	switch key {
	case "name":
		s.Name = value
	case "about":
		s.About = value
	case "interchange":
		minutes, err := strconv.Atoi(value)
		if err != nil {
			return fmt.Errorf("%s line %d: the default interchange reads %q, which is not a whole number of minutes",
				s.Source, line, value)
		}
		if minutes < 0 || minutes > MaxInterchange {
			return fmt.Errorf("%s line %d: the default interchange is %d minutes, and it runs from 0 to %d",
				s.Source, line, minutes, MaxInterchange)
		}
		s.Stations.Default = clock.Duration(minutes)
	}
	return nil
}

func (s *Sheet) readStation(line int, fields []string) error {
	if len(fields) < 3 {
		return fmt.Errorf("%s line %d: a station wants a code, an interchange time and a name",
			s.Source, line)
	}
	minutes, err := strconv.Atoi(fields[1])
	if err != nil {
		return fmt.Errorf("%s line %d: the interchange time at %s reads %q, which is not a whole number of minutes",
			s.Source, line, fields[0], fields[1])
	}
	if minutes < 0 || minutes > MaxInterchange {
		return fmt.Errorf("%s line %d: the interchange time at %s is %d minutes, and it runs from 0 to %d",
			s.Source, line, fields[0], minutes, MaxInterchange)
	}
	held := station.Station{
		Code:        fields[0],
		Name:        strings.Join(fields[2:], " "),
		Interchange: clock.Duration(minutes),
		Line:        line,
	}
	if err := s.Stations.Add(held); err != nil {
		return fmt.Errorf("%s line %d: %v", s.Source, line, err)
	}
	return nil
}

func (s *Sheet) readService(line int, fields []string) error {
	if len(fields) < 3 {
		return fmt.Errorf("%s line %d: a service wants a code, its running days and a name",
			s.Source, line)
	}
	code := strings.ToUpper(strings.TrimSpace(fields[0]))
	if other, ok := s.byCode[code]; ok {
		return fmt.Errorf("%s line %d: %s is already given on line %d", s.Source, line, code, other.Line)
	}
	days, err := calendar.Parse(fields[1])
	if err != nil {
		return fmt.Errorf("%s line %d: the running days of %s: %v", s.Source, line, code, err)
	}
	held := &Service{
		Code: code,
		Name: strings.Join(fields[2:], " "),
		Days: days,
		Line: line,
	}
	s.services = append(s.services, held)
	s.byCode[code] = held
	return nil
}

func (s *Sheet) readSleeper(line int, fields []string) error {
	if len(fields) != 3 {
		return fmt.Errorf("%s line %d: a sleeper wants a service, a supplement and a list of berths",
			s.Source, line)
	}
	held := s.Of(fields[0])
	if held == nil {
		return fmt.Errorf("%s line %d: there is no service %s to put berths on", s.Source, line, fields[0])
	}
	if held.Sleeper != nil {
		return fmt.Errorf("%s line %d: %s already carries berths", s.Source, line, held.Code)
	}
	supplement, err := strconv.Atoi(fields[1])
	if err != nil {
		return fmt.Errorf("%s line %d: the supplement on %s reads %q, which is not a whole number",
			s.Source, line, held.Code, fields[1])
	}
	if supplement < 0 {
		return fmt.Errorf("%s line %d: the supplement on %s is %d", s.Source, line, held.Code, supplement)
	}
	var berths []string
	for _, one := range strings.Split(fields[2], ",") {
		one = strings.TrimSpace(strings.ToLower(one))
		if one != "" {
			berths = append(berths, one)
		}
	}
	if len(berths) == 0 {
		return fmt.Errorf("%s line %d: %s carries berths and none is named", s.Source, line, held.Code)
	}
	held.Sleeper = &Sleeper{Supplement: supplement, Berths: berths}
	return nil
}

func (s *Sheet) readCall(line int, fields []string) error {
	if len(fields) != 4 {
		return fmt.Errorf("%s line %d: a call wants a service, a station, an arrival and a departure",
			s.Source, line)
	}
	held := s.Of(fields[0])
	if held == nil {
		return fmt.Errorf("%s line %d: there is no service %s to call anywhere", s.Source, line, fields[0])
	}
	code := station.Clean(fields[1])
	if code == "" {
		return fmt.Errorf("%s line %d: a call on %s has no station", s.Source, line, held.Code)
	}
	if at := held.IndexOf(code); at >= 0 {
		return fmt.Errorf("%s line %d: %s already calls at %s on line %d",
			s.Source, line, held.Code, code, held.calls[at].Line)
	}
	call := Call{Station: code, Line: line}
	if fields[2] != Absent {
		at, err := clock.ParseTime(fields[2])
		if err != nil {
			return fmt.Errorf("%s line %d: the arrival of %s at %s: %v", s.Source, line, held.Code, code, err)
		}
		call.Arrive = clock.NewStamp(0, at)
		call.HasArrive = true
	}
	if fields[3] != Absent {
		at, err := clock.ParseTime(fields[3])
		if err != nil {
			return fmt.Errorf("%s line %d: the departure of %s at %s: %v", s.Source, line, held.Code, code, err)
		}
		call.Depart = clock.NewStamp(0, at)
		call.HasDepart = true
	}
	if !call.HasArrive && !call.HasDepart {
		return fmt.Errorf("%s line %d: %s neither arrives at nor leaves %s", s.Source, line, held.Code, code)
	}
	held.calls = append(held.calls, call)
	return nil
}

// finish works out which day each call of a service falls on and checks that the
// run hangs together.
//
// The file gives times of day only, so the crossing of midnight has to be found: the
// times of a service go forward from its origin to its terminus, and any time that
// reads earlier than the one before it belongs to the next day.
func (s *Sheet) finish(held *Service) error {
	if len(held.calls) < 2 {
		return fmt.Errorf("%s line %d: %s calls at %d station(s); a service runs between at least two",
			s.Source, held.Line, held.Code, len(held.calls))
	}
	// The first call of a service is where it starts from, so it is left and not
	// arrived at, and the last is where it finishes. Every call carries at least one
	// of the two times, so these two say the whole of it.
	if held.calls[0].HasArrive {
		return fmt.Errorf("%s line %d: %s arrives at %s, which is where it starts from",
			s.Source, held.calls[0].Line, held.Code, held.calls[0].Station)
	}
	last := len(held.calls) - 1
	if held.calls[last].HasDepart {
		return fmt.Errorf("%s line %d: %s leaves %s, which is where it finishes",
			s.Source, held.calls[last].Line, held.Code, held.calls[last].Station)
	}

	day := 0
	previous := clock.Minutes(-1)
	for at := range held.calls {
		call := &held.calls[at]
		if call.HasArrive {
			if call.Arrive.At < previous {
				day++
			}
			previous = call.Arrive.At
			call.Arrive = clock.NewStamp(day, call.Arrive.At)
		}
		if call.HasDepart {
			if call.Depart.At < previous {
				day++
			}
			previous = call.Depart.At
			call.Depart = clock.NewStamp(day, call.Depart.At)
		}
		if day+1 > MaxSpan {
			return fmt.Errorf("%s line %d: %s runs over more than %d days by the time it reaches %s",
				s.Source, call.Line, held.Code, MaxSpan, call.Station)
		}
	}
	// A train has to reach the next station after it left the last one. Two calls at
	// the same minute are what a mistyped time looks like once the crossing has been
	// worked out, and they would leave a leg that takes no time at all.
	for at, call := range held.calls {
		if at == 0 {
			continue
		}
		if !call.Arrive.After(held.calls[at-1].Depart) {
			return fmt.Errorf("%s line %d: %s leaves %s at %s and reaches %s at %s",
				s.Source, call.Line, held.Code, held.calls[at-1].Station,
				held.calls[at-1].Depart, call.Station, call.Arrive)
		}
	}
	return nil
}
