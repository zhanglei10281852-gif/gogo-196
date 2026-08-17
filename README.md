# slowcoach

A command line tool for planning a journey across a printed railway timetable. It
reads the services of a timetable, works out the earliest way from one station to
another, and then breaks the journey into the days it is travelled over: which trains
on Friday, where the night is spent, which trains on Saturday.

Go standard library only. No network, no configuration, no state on disk. Three
timetables ship inside the binary so that every command can be run and checked
without a timetable to hand.

## Building and running

```
go build ./cmd/slowcoach
./slowcoach help
```

Or in a container. The build stage runs `gofmt -l`, `go vet` and the tests, and the
run stage is `scratch` with nothing in it but the binary:

```
docker build -t slowcoach .
docker run --rm --network none slowcoach check -timetable europe -from lon -to zur
```

## Commands

| command      | what it does                                                           |
| ------------ | ---------------------------------------------------------------------- |
| `sheet`      | describe a timetable: its stations, its services and its night trains  |
| `services`   | list the services with the days they run on                            |
| `board`      | what leaves from one station                                           |
| `plan`       | the earliest way from one station to another                           |
| `stages`     | the same journey broken into the days it is travelled over             |
| `check`      | plan a journey and say whether the itinerary is one anybody could make |
| `timetables` | list the timetables that ship with the tool                            |

Every command reads either `-timetable NAME` or `-file PATH`. `plan`, `stages` and
`check` take `-from`, `-to`, `-day`, `-depart` and `-changes`.

Three exit codes are used:

- `0` the command succeeded and nothing is wrong
- `1` the command ran and found something wrong with the journey or the timetable
- `2` the command line itself was not understood

## What a timetable file looks like

A header of `# key: value` lines and then one line per thing, each beginning with a
word saying what it is:

```
# name: Island Line
# interchange: 5

station har 8 Harbour
station mid 5 Midtown
station sum 5 Summit

service R1 daily Railcar 1
call R1 har - 09:00
call R1 mid 09:40 09:45
call R1 sum 10:20 -

service R3 sat,sun Railcar 3
call R3 har - 14:00
call R3 sum 15:10 -
```

A station carries the least time it takes to change trains there; a station the file
does not list falls back to the default in the header. A service carries the days it
runs on. A call carries an arrival and a departure, with a dash where a train does not
arrive or does not leave, which is the first and the last call of every service.

A sleeper carries one line more:

```
service NJ467 fri-mon Nightjet 467
sleeper NJ467 45 couchette,sleeper
call NJ467 muc - 23:35
call NJ467 bud 08:55 -
```

## Times of day, and the day they fall on

A timetable gives times of day and nothing else. The Nightjet leaves Munich at 23:35
and reaches Budapest at 08:55, and the second number is smaller than the first because
a night has gone by. Nothing in the file says so, so the crossing is worked out while
the file is read: the times of a service go forward from where it starts to where it
finishes, and any time that reads earlier than the one before it belongs to the next
day. Everything after that is held as a time of day together with how many days into
the journey it falls, and printed with the day marked:

```
$ slowcoach services -timetable europe
code    days         dep      from  to    arr      calls  run      kind
EC199   daily        20:40    zur   muc   00:35+1      2  3h55     day
NJ421   mon,wed,fri  19:16    par   vie   11:32+1      3  16h16    sleeper
NJ467   fri-mon      23:35    muc   bud   08:55+1      2  9h20     sleeper
```

`fri-mon` is a run of days that goes round the end of the week: Friday, Saturday,
Sunday and Monday, which is the four nights of a long weekend and not a typing
mistake.

## Planning

The search is done in rounds, one round per train caught, so a limit on the number of
changes is something the search honours rather than something it has to be talked out
of afterwards.

```
$ slowcoach plan -timetable europe -from lon -to zur -day mon -depart 07:00
depart    08:31 on Monday
arrive    20:26 on Monday
takes     11h55, of which 7h22 riding and 4h33 changing
changes   1, over 0 night(s)
leg  dep      from  arr      to    service  days         takes    wait
1    08:31    lon   11:47    par   ES9004   daily        3h16
2    16:20    par   20:26    zur   TG9215   daily        4h06     4h33
```

Four and a half hours in Paris looks like a lot, and it is the answer all the same.
Getting off Eurostar at 11:47 leaves the 12:22 out of Gare de Lyon thirty-five minutes
away, and the timetable says Paris takes forty-five: the two trains are in different
stations with a Métro ride between them. Being ready to leave is not the same as having
arrived, and how long the difference is belongs to the station being changed at.

## Stages

```
$ slowcoach stages -timetable europe -from mil -to bud -day wed -depart 06:00
split     2 stage(s): 2 day(s) of travelling, 0 night(s) on a train and 1 ashore
longest   13h44 of travelling in one day
rooms     1 night(s) to find a bed for on the way
no  day        from  dep      to    arr      trains  takes    kind
1   Wednesday  mil   07:23    muc   21:07        2   13h44    day, a long one
2   Thursday   muc   08:29+1  vie   16:19+1      2   7h50     day
```

Every midnight a journey passes is either spent on a train or spent in a bed
somewhere, and the ones spent in a bed have to be booked. A night on a train is not
the same thing as a berth either:

```
$ slowcoach stages -timetable europe -from zur -to muc -day mon -depart 20:00
1   Monday     zur   20:40    muc   00:35+1      1   3h55     night, nothing to lie down on
warning   1 night(s) of this journey are spent on a train with no berth on it
```

The 20:40 out of Zurich crosses midnight and is an ordinary Eurocity: it has seats and
no couchettes and no supplement. Plenty of trains cross midnight without being
sleepers, and the difference matters to whoever has to sit up all night on one.

## check

`check` plans a journey and then asks whether the itinerary is one anybody could
make. Three things have to hold and none of them follows from the arithmetic that
produced it: the legs have to join up, every train has to run on the day it is caught
on, and every change has to be long enough.

```
$ slowcoach check -timetable europe -from zur -to vie -day fri -depart 17:00
usable    every train runs on the day it is caught and every change is long enough
stages    the stages account for the whole journey
repeat    planning it again gives the same itinerary
index     the timetable still holds every call it was read with

verdict   this is a journey somebody could make
```

The day a train is caught on is not always the day the journey started. This one
leaves Zurich on the Friday and catches the 08:15 out of Munich the next morning, and
that train runs Saturdays and Sundays: it runs on the day it is caught and it does not
run on the day the journey began.

The last two lines have nothing to do with the journey. Nothing about a timetable
changes between one question and the next, so planning the same journey twice has to
give the same itinerary, and the index has to still hold every call it was read with.

## A mistyped timetable is refused

```
$ slowcoach plan -timetable europe-typo -from lon -to muc
slowcoach plan: europe-typo line 31: the running days of IC118: "mon-frid": "frid" is
not a day of the week; the days are mon, tue, wed, thu, fri, sat, sun
```

A running-days note nobody can read is refused where it is read, because the
alternative is a service that quietly runs on no day at all and a journey that quietly
goes the long way round.
