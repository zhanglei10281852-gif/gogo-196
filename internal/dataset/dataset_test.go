package dataset

import (
	"strings"
	"testing"
)

func TestTheShelf(t *testing.T) {
	want := "europe,europe-typo,island"
	if got := strings.Join(Names(), ","); got != want {
		t.Fatalf("timetables=%q, want %q", got, want)
	}
	for _, name := range Names() {
		held := Of(name)
		if held == nil {
			t.Fatalf("%s is listed and is not on the shelf", name)
		}
		if held.Name != name {
			t.Fatalf("%s calls itself %s", name, held.Name)
		}
		if held.About == "" || held.Data == "" {
			t.Fatalf("%s has something missing", name)
		}
		if !strings.HasPrefix(held.Data, "# name:") {
			t.Fatalf("%s does not start with a name", name)
		}
	}
	if Of("  EUROPE  ") == nil {
		t.Fatalf("the name should be read without regard to case or space")
	}
	if Of("nosuch") != nil {
		t.Fatalf("a timetable that is not there came back as something")
	}
}

func TestEveryTimetableHasTheLinesATimetableNeeds(t *testing.T) {
	for _, name := range Names() {
		held := Of(name)
		for _, want := range []string{"# interchange:", "station ", "service ", "call "} {
			if !strings.Contains(held.Data, want) {
				t.Errorf("%s holds no %q line", name, want)
			}
		}
		if got := count(held.Data, "service "); got < 3 {
			t.Errorf("%s holds %d service(s)", name, got)
		}
	}
	// Only the big one has night trains in it.
	if got := count(Of("europe").Data, "sleeper "); got != 2 {
		t.Fatalf("europe holds %d sleeper(s), want 2", got)
	}
	if got := count(Of("island").Data, "sleeper "); got != 0 {
		t.Fatalf("island holds %d sleeper(s), want none", got)
	}
	// And a running-days note that goes round the end of the week.
	if !strings.Contains(Of("europe").Data, "fri-mon") {
		t.Fatalf("europe should hold a service running from a Friday to a Monday")
	}
}

// TestTheMistypedTimetableDiffersInOneNoteOnly covers what the second timetable is
// for: it is the first one with a running-days note nobody can read, and nothing else.
func TestTheMistypedTimetableDiffersInOneNoteOnly(t *testing.T) {
	sound := strings.Split(strings.TrimRight(Of("europe").Data, "\n"), "\n")
	typo := strings.Split(strings.TrimRight(Of("europe-typo").Data, "\n"), "\n")
	if len(sound) != len(typo) {
		t.Fatalf("%d lines against %d", len(sound), len(typo))
	}
	differ := 0
	for at := range sound {
		if sound[at] == typo[at] {
			continue
		}
		differ++
		if sound[at] != "service IC118 mon-fri Intercity 118" {
			t.Fatalf("the line that differs reads %q", sound[at])
		}
		if typo[at] != "service IC118 mon-frid Intercity 118" {
			t.Fatalf("it now reads %q", typo[at])
		}
	}
	if differ != 1 {
		t.Fatalf("%d lines differ, want 1", differ)
	}
	if !strings.Contains(Of("europe-typo").Data, "mon-frid") {
		t.Fatalf("europe-typo should hold the mistyped note")
	}
	if strings.Contains(Of("europe").Data, "mon-frid") {
		t.Fatalf("europe should not hold the mistyped note")
	}
}

func TestCatalogue(t *testing.T) {
	text := Catalogue()
	for _, name := range Names() {
		held := Of(name)
		if !strings.Contains(text, name) {
			t.Fatalf("the catalogue does not list %s:\n%s", name, text)
		}
		if !strings.Contains(text, held.About) {
			t.Fatalf("the catalogue does not say what %s is:\n%s", name, text)
		}
	}
	if !strings.HasPrefix(text, "timetable") {
		t.Fatalf("the catalogue reads:\n%s", text)
	}
}

func count(data, what string) int {
	n := 0
	for _, line := range strings.Split(data, "\n") {
		if strings.HasPrefix(line, what) {
			n++
		}
	}
	return n
}
