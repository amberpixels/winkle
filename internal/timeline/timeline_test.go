package timeline

import (
	"strings"
	"testing"
	"time"

	"github.com/amberpixels/winkle/internal/schedule"
)

const testYAML = `
timezone: Europe/Berlin
work: {days: Mon-Fri, hours: "09:00-17:00"}
blocks:
  - {name: swim class, days: Mon Wed Fri, away: "15:30-16:45"}
  - {name: piano lesson, days: Tue Thu, away: "16:30-18:15"}
  - {name: hike, days: Sun, when: morning}
  - {name: yoga, days: Tue, when: unset}
vacations: [{from: 2027-02-06, to: 2027-02-13}]
`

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

// TestLine walks the print triggers. Each case starts from the state a previous line left.
// 2026-12-07 is a Monday, 2026-12-08 a Tuesday.
func TestLine(t *testing.T) {
	s, err := schedule.Parse([]byte(testYAML))
	if err != nil {
		t.Fatal(err)
	}
	printedAt := func(when, period string) State {
		v := at(t, when)
		return State{LastLook: v, Period: period, Date: v.Format(schedule.DateLayout)}
	}
	tests := []struct {
		name  string
		prev  State
		now   string
		sched *schedule.Schedule
		want  string
	}{
		{
			name: "first Look prints the full date and day tags",
			now:  "2026-12-08 12:00", sched: s,
			want: "Time: Tue 2026-12-08 12:00 CET, work hours, yoga day",
		},
		{
			name: "same period, short pause prints nothing",
			prev: printedAt("2026-12-07 12:00", schedule.PeriodWork),
			now:  "2026-12-07 12:20", sched: s,
			want: "",
		},
		{
			name: "29 minutes is not a gap",
			prev: printedAt("2026-12-07 12:00", schedule.PeriodWork),
			now:  "2026-12-07 12:29", sched: s,
			want: "",
		},
		{
			name: "30 minutes is a gap",
			prev: printedAt("2026-12-07 12:00", schedule.PeriodWork),
			now:  "2026-12-07 12:30", sched: s,
			want: "Time: Mon 12:30 CET, work hours, 30m since your last message",
		},
		{
			name: "period change prints one line",
			prev: State{LastLook: at(t, "2026-12-07 16:50"), Period: schedule.PeriodWork, Date: "2026-12-07"},
			now:  "2026-12-07 17:05", sched: s,
			want: "Time: Mon 17:05 CET, evening",
		},
		{
			name: "gap with a period change and a spanned block",
			prev: printedAt("2026-12-07 15:00", schedule.PeriodWork),
			now:  "2026-12-07 21:00", sched: s,
			want: "Time: Mon 21:00 CET, evening, 6h since your last message, spanned: swim class",
		},
		{
			name: "gap across midnight prints the new date",
			prev: printedAt("2026-12-12 22:00", schedule.PeriodWeekend),
			now:  "2026-12-13 13:30", sched: s,
			want: "Time: Sun 2026-12-13 13:30 CET, weekend, 15h 30m since your last message, spanned: hike",
		},
		{
			name: "entering the Lead",
			prev: printedAt("2026-12-08 15:30", schedule.PeriodWork),
			now:  "2026-12-08 15:50", sched: s,
			want: "Time: Tue 15:50 CET, work hours, usual departure 16:30 (piano lesson)",
		},
		{
			name: "departure already announced today stays silent",
			prev: State{
				LastLook: at(t, "2026-12-08 15:50"), Period: schedule.PeriodWork, Date: "2026-12-08",
				Departures: []string{"2026-12-08/piano lesson"},
			},
			now: "2026-12-08 16:05", sched: s,
			want: "",
		},
		{
			name: "vacation",
			prev: printedAt("2027-02-05 20:00", schedule.PeriodEvening),
			now:  "2027-02-08 10:00", sched: s,
			want: "Time: Mon 2027-02-08 10:00 CET, vacation, 2d 14h since your last message",
		},
		{
			name: "vacation suppresses departures",
			prev: printedAt("2027-02-08 15:00", schedule.PeriodVacation),
			now:  "2027-02-08 15:10", sched: s,
			want: "",
		},
		{
			name: "no schedule: first Look has no period",
			now:  "2026-12-07 12:00", sched: nil,
			want: "", // the system zone decides the text, so the loop builds it
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			now := at(t, tt.now)
			if tt.sched == nil {
				now = now.In(time.Local)
				tt.want = "Time: " + now.Format("Mon 2006-01-02 15:04 MST")
			}
			got, next := Line(now, tt.prev, tt.sched)
			if got != tt.want {
				t.Errorf("line\n got: %q\nwant: %q", got, tt.want)
			}
			if !next.LastLook.Equal(now) {
				t.Errorf("LastLook not advanced: %v", next.LastLook)
			}
			// The same moment again never prints twice.
			if again, _ := Line(now, next, tt.sched); again != "" {
				t.Errorf("second call printed %q", again)
			}
		})
	}
}

func TestDeparturesKeepOnlyToday(t *testing.T) {
	s, err := schedule.Parse([]byte(testYAML))
	if err != nil {
		t.Fatal(err)
	}
	prev := State{
		LastLook: at(t, "2026-12-09 14:40"), Period: schedule.PeriodWork, Date: "2026-12-09",
		Departures: []string{"2026-12-07/swim class"},
	}
	_, next := Line(at(t, "2026-12-09 15:00"), prev, s)
	if len(next.Departures) != 1 || next.Departures[0] != "2026-12-09/swim class" {
		t.Fatalf("departures = %q", next.Departures)
	}
}

func TestFormatGap(t *testing.T) {
	tests := map[time.Duration]string{
		45 * time.Minute:                 "45m",
		6 * time.Hour:                    "6h",
		80 * time.Minute:                 "1h 20m",
		51 * time.Hour:                   "2d 3h",
		48*time.Hour + 5*time.Minute:     "2d",
		30*time.Second + time.Nanosecond: "0m",
	}
	for d, want := range tests {
		if got := FormatGap(d); got != want {
			t.Errorf("FormatGap(%v) = %q, want %q", d, got, want)
		}
	}
}

// Every Block starting within the Lead is announced, and a Lead that begins before midnight
// announces a Block starting just after it, once.
func TestDepartures(t *testing.T) {
	s, err := schedule.Parse([]byte(`
timezone: Europe/Berlin
blocks:
  - {name: swim, days: Mon, away: "17:00-18:00"}
  - {name: piano, days: Mon, away: "17:00-17:30"}
  - {name: night shift, days: Tue, away: "00:30-01:00"}
`))
	if err != nil {
		t.Fatal(err)
	}
	prev := State{LastLook: at(t, "2026-12-07 16:10"), Period: schedule.PeriodWeekday, Date: "2026-12-07"}

	line, next := Line(at(t, "2026-12-07 16:20"), prev, s)
	if want := "usual departures 17:00 (swim), 17:00 (piano)"; !strings.Contains(line, want) {
		t.Fatalf("same start\n got: %q\nwant it to contain %q", line, want)
	}
	if again, _ := Line(at(t, "2026-12-07 16:40"), next, s); again != "" {
		t.Fatalf("announced twice: %q", again)
	}

	prev = State{LastLook: at(t, "2026-12-07 23:40"), Period: schedule.PeriodLateNight, Date: "2026-12-07"}
	line, next = Line(at(t, "2026-12-07 23:50"), prev, s)
	if want := "usual departure 00:30 (night shift)"; !strings.Contains(line, want) {
		t.Fatalf("across midnight\n got: %q\nwant it to contain %q", line, want)
	}
	if again, _ := Line(at(t, "2026-12-08 00:05"), next, s); again != "" {
		t.Fatalf("announced again after midnight: %q", again)
	}
}
