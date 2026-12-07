package schedule

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const testYAML = `
timezone: Europe/Berlin
work: {days: Mon-Fri, hours: "09:00-17:00", note: "flexible"}
blocks:
  - {name: swim class, days: Mon Wed Fri, away: "15:30-16:45", note: "x"}
  - {name: piano lesson, days: Tue Thu, away: "16:30-18:15"}
  - {name: market, days: Sat, away: "09:30-11:00"}
  - {name: hike, days: Sun, when: morning}
  - {name: yoga, days: Tue, when: unset}
vacations: [{from: 2027-02-06, to: 2027-02-13}]
`

func mustParse(t *testing.T, y string) *Schedule {
	t.Helper()
	s, err := Parse([]byte(y))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return s
}

// at builds a time in Europe/Berlin. 2026-12-07 is a Monday.
func at(t *testing.T, s string) time.Time {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	v, err := time.ParseInLocation("2006-01-02 15:04", s, loc)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestPeriod(t *testing.T) {
	s := mustParse(t, testYAML)
	noWork := mustParse(t, "timezone: Europe/Berlin\n")
	tests := []struct {
		name  string
		sched *Schedule
		at    string
		want  string
		tags  []string
	}{
		{"weekday 05:59 is late night", s, "2026-12-07 05:59", PeriodLateNight, nil},
		{"weekday 06:00 is early", s, "2026-12-07 06:00", PeriodEarly, nil},
		{"weekday 08:59 is early", s, "2026-12-07 08:59", PeriodEarly, nil},
		{"weekday 09:00 is work", s, "2026-12-07 09:00", PeriodWork, nil},
		{"weekday 15:29 is work", s, "2026-12-07 15:29", PeriodWork, nil},
		{"weekday in a block's away window", s, "2026-12-07 15:30", "usual swim class", nil},
		{"weekday 16:45 back to work", s, "2026-12-07 16:45", PeriodWork, nil},
		{"weekday 16:59 is work", s, "2026-12-07 16:59", PeriodWork, nil},
		{"weekday 17:00 is evening", s, "2026-12-07 17:00", PeriodEvening, nil},
		{"weekday 22:59 is evening", s, "2026-12-07 22:59", PeriodEvening, nil},
		{"weekday 23:00 is late night", s, "2026-12-07 23:00", PeriodLateNight, nil},
		{"block running into the evening", s, "2026-12-08 17:30", "usual piano lesson", []string{"yoga day"}},
		{"unset block tags the day", s, "2026-12-08 12:00", PeriodWork, []string{"yoga day"}},
		{"weekend", s, "2026-12-12 15:00", PeriodWeekend, nil},
		{"weekend with a block", s, "2026-12-12 10:00", "weekend, usual market", nil},
		{"late night on a weekend", s, "2026-12-13 02:00", PeriodLateNight, nil},
		{"vacation wins on a weekday", s, "2027-02-08 12:00", PeriodVacation, nil},
		{"vacation wins at night", s, "2027-02-13 23:30", PeriodVacation, nil},
		{"day after vacation", s, "2027-02-15 12:00", PeriodWork, nil},
		{"no work key", noWork, "2026-12-07 12:00", PeriodWeekday, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, tags := tt.sched.Period(at(t, tt.at))
			if got != tt.want {
				t.Errorf("period = %q, want %q", got, tt.want)
			}
			if !slices.Equal(tags, tt.tags) {
				t.Errorf("tags = %q, want %q", tags, tt.tags)
			}
		})
	}
}

func TestPeriodDayOff(t *testing.T) {
	s := mustParse(t, `{work: {days: Mon-Thu, hours: "09:00-17:00"}}`)
	s.Loc = time.UTC
	fri := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	if got, _ := s.Period(fri); got != PeriodDayOff {
		t.Errorf("Friday off = %q, want %q", got, PeriodDayOff)
	}
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name, yaml, want string
	}{
		{"bad day", `blocks: [{name: x, days: Mon Funday, away: "10:00-11:00"}]`, `unknown day "Funday"`},
		{"reversed range", `work: {days: Mon-Fri, hours: "17:00-09:00"}`, "ends before it starts"},
		{"unknown when", `blocks: [{name: x, days: Sun, when: dawn}]`, `unknown value "dawn"`},
		{"block with neither", `blocks: [{name: x, days: Sun}]`, "needs away or when"},
		{"unknown key", `wrok: {days: Mon}`, "wrok"},
		{"bad timezone", `timezone: Mars/Olympus`, "timezone"},
		{"vacation backwards", `vacations: [{from: 2027-02-13, to: 2027-02-06}]`, "before"},
		{"bad clock", `work: {days: Mon, hours: "25:00-26:00"}`, "HH:MM"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Parse([]byte(tt.yaml))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want it to mention %q", err, tt.want)
			}
		})
	}
}

func TestParseDays(t *testing.T) {
	tests := []struct {
		in   string
		want []time.Weekday
	}{
		{"Mon-Fri", []time.Weekday{1, 2, 3, 4, 5}},
		{"Mon Wed Fri", []time.Weekday{1, 3, 5}},
		{"sun", []time.Weekday{0}},
		{"Fri-Mon", []time.Weekday{0, 1, 5, 6}},
		{"Tuesday, Thu", []time.Weekday{2, 4}},
	}
	for _, tt := range tests {
		w, err := ParseDays(tt.in)
		if err != nil {
			t.Fatalf("%q: %v", tt.in, err)
		}
		var got []time.Weekday
		for d := time.Sunday; d <= time.Saturday; d++ {
			if w.Has(d) {
				got = append(got, d)
			}
		}
		if !slices.Equal(got, tt.want) {
			t.Errorf("%q = %v, want %v", tt.in, got, tt.want)
		}
	}
}

func TestEmptyFile(t *testing.T) {
	s, err := Parse(nil)
	if err != nil || s == nil || s.Work != nil {
		t.Fatalf("empty file: %v, %+v", err, s)
	}
}

func TestUpcomingDepartures(t *testing.T) {
	s := mustParse(t, testYAML)
	tests := []struct {
		at   string
		want string
	}{
		{"2026-12-07 14:44", ""},
		{"2026-12-07 14:45", "swim class"},
		{"2026-12-07 15:29", "swim class"},
		{"2026-12-07 15:30", ""},
		{"2026-12-12 08:50", "market"},
		{"2027-02-08 15:00", ""}, // vacation
	}
	for _, tt := range tests {
		var names []string
		for _, d := range s.UpcomingDepartures(at(t, tt.at), 45*time.Minute) {
			names = append(names, d.Name)
		}
		got := strings.Join(names, ",")
		if got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.at, got, tt.want)
		}
	}
}

func TestSpanned(t *testing.T) {
	s := mustParse(t, testYAML)
	tests := []struct {
		name, from, to string
		want           []string
	}{
		{"inside one away window", "2026-12-07 15:00", "2026-12-07 16:00", []string{"swim class"}},
		{"before the window", "2026-12-07 12:00", "2026-12-07 15:30", nil},
		{"Time of day window", "2026-12-13 07:00", "2026-12-13 13:00", []string{"hike"}},
		{"unset gives no window", "2026-12-08 06:00", "2026-12-08 12:00", nil},
		{"across midnight, in order", "2026-12-12 09:00", "2026-12-13 13:00", []string{"market", "hike"}},
		{"vacation days skipped", "2027-02-08 12:00", "2027-02-08 20:00", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := s.Spanned(at(t, tt.from), at(t, tt.to))
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLoadPicksTodayFile(t *testing.T) {
	now := at(t, "2026-12-07 12:00")
	weekly := "timezone: Europe/Berlin\nwork: {days: Mon-Fri, hours: \"09:00-17:00\"}\n"
	today := "timezone: Europe/Berlin\nwork: {days: Mon-Fri, hours: \"13:00-15:00\"}\n"

	t.Run("no files", func(t *testing.T) {
		if _, err := Load(t.TempDir(), now); !errors.Is(err, ErrNoSchedule) {
			t.Fatalf("err = %v, want ErrNoSchedule", err)
		}
	})
	t.Run("today file from today wins", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, WeeklyFile, weekly, now)
		write(t, dir, TodayFile, today, now)
		s, err := Load(dir, now)
		if err != nil || s.Work.Hours.Start != 13*60 {
			t.Fatalf("got %+v, %v; want the today file", s, err)
		}
	})
	t.Run("today file from yesterday falls back", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, WeeklyFile, weekly, now)
		write(t, dir, TodayFile, today, now.Add(-24*time.Hour))
		s, err := Load(dir, now)
		if err != nil || s.Work.Hours.Start != 9*60 {
			t.Fatalf("got %+v, %v; want the weekly file", s, err)
		}
	})
	t.Run("broken today file is an error", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, WeeklyFile, weekly, now)
		write(t, dir, TodayFile, "work: [", now)
		if _, err := Load(dir, now); err == nil {
			t.Fatal("want an error")
		}
	})
}

func write(t *testing.T, dir, name, body string, mtime time.Time) {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, mtime, mtime); err != nil {
		t.Fatal(err)
	}
}

// A Gap longer than the 14-day cap names the Blocks of its most recent days, even when it
// began with a Vacation.
func TestSpannedLongGapKeepsRecentDays(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "schedule.example.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2027, 8, 2, 9, 0, 0, 0, s.Loc)
	to := time.Date(2027, 8, 18, 20, 0, 0, 0, s.Loc)
	if got := s.Spanned(from, to); !slices.Equal(got, []string{"school pickup"}) {
		t.Fatalf("got %q, want the pickups of Aug 16 and 18", got)
	}
}

// The shipped example must always parse, so it cannot drift from the format.
func TestExampleParses(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "schedule.example.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(data); err != nil {
		t.Fatalf("schedule.example.yaml: %v", err)
	}
}
