// Package dataset holds the timetables that ship inside the tool.
//
// They are here so that every command can be run and checked without a timetable to
// hand. Nothing is read from disk and nothing is fetched.
package dataset

import (
	"fmt"
	"sort"
	"strings"
)

// Set is one timetable that ships with the tool.
type Set struct {
	Name  string
	About string
	Data  string
}

const europe = `# name: Across Europe
# about: a slow way from London to Budapest, with two night trains and a good deal of waiting about
# interchange: 10

station lon 25 London St Pancras
station bxl 20 Brussels Midi
station par 45 Paris, Nord to Lyon
station col 15 Cologne Hbf
station muc 20 Munich Hbf
station zur 12 Zurich HB
station vie 15 Vienna Hbf
station bud 20 Budapest Keleti
station mil 20 Milan Centrale

service ES9004 daily Eurostar 9004
call ES9004 lon - 08:31
call ES9004 par 11:47 -

service ES9145 daily Eurostar 9145
call ES9145 lon - 09:16
call ES9145 bxl 12:05 -

service ES9016 daily Eurostar 9016
call ES9016 lon - 12:04
call ES9016 par 15:17 -

service TH9435 daily Thalys 9435
call TH9435 bxl - 12:25
call TH9435 col 14:15 -

service IC118 mon-fri Intercity 118
call IC118 col - 14:45
call IC118 kar 16:20 16:24
call IC118 muc 18:35 -

service TG9203 daily TGV Lyria 9203
call TG9203 par - 12:22
call TG9203 zur 16:26 -

service TG9215 daily TGV Lyria 9215
call TG9215 par - 16:20
call TG9215 zur 20:26 -

service EC318 daily Eurocity 318
call EC318 mil - 07:23
call EC318 zur 10:44 -

service IC728 daily Intercity 728
call IC728 zur - 17:33
call IC728 muc 21:07 -

service EC199 daily Eurocity 199
call EC199 zur - 20:40
call EC199 muc 00:35 -

service RJ112 mon-fri Railjet 112
call RJ112 muc - 08:29
call RJ112 vie 12:39 -

service RJ130 sat,sun Railjet 130
call RJ130 muc - 08:15
call RJ130 vie 12:25 -

service RJ63 daily Railjet 63
call RJ63 vie - 13:42
call RJ63 bud 16:19 -

service NJ421 mon,wed,fri Nightjet 421
sleeper NJ421 39 couchette,sleeper,seat
call NJ421 par - 19:16
call NJ421 zur 05:20 05:40
call NJ421 vie 11:32 -

service NJ467 fri-mon Nightjet 467
sleeper NJ467 45 couchette,sleeper
call NJ467 muc - 23:35
call NJ467 bud 08:55 -
`

const island = `# name: Island Line
# about: three trains along one line, for looking at the workings
# interchange: 5

station har 8 Harbour
station mid 5 Midtown
station sum 5 Summit

service R1 daily Railcar 1
call R1 har - 09:00
call R1 mid 09:40 09:45
call R1 sum 10:20 -

service R2 daily Railcar 2
call R2 sum - 11:00
call R2 mid 11:35 11:40
call R2 har 12:20 -

service R3 sat,sun Railcar 3
call R3 har - 14:00
call R3 sum 15:10 -
`

var shelf = map[string]*Set{
	"europe": {
		Name:  "europe",
		About: "London to Budapest and back, with two night trains and a tight change in Paris",
		Data:  europe,
	},
	"europe-typo": {
		Name:  "europe-typo",
		About: "the same timetable with the running days of one service mistyped",
		Data:  strings.Replace(europe, "service IC118 mon-fri", "service IC118 mon-frid", 1),
	},
	"island": {
		Name:  "island",
		About: "three trains along one line, for looking at the workings",
		Data:  island,
	},
}

// Names lists the timetables on the shelf in name order.
func Names() []string {
	out := make([]string, 0, len(shelf))
	for name := range shelf {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// Of answers with the timetable of that name, or nil when there is none. The name is
// read without regard to case or surrounding space.
func Of(name string) *Set {
	return shelf[strings.ToLower(strings.TrimSpace(name))]
}

// Catalogue writes the shelf out.
func Catalogue() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%-14s %s\n", "timetable", "about")
	for _, name := range Names() {
		held := shelf[name]
		fmt.Fprintf(&b, "%-14s %s\n", held.Name, held.About)
	}
	return b.String()
}
