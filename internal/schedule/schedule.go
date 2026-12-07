// Package schedule parses the Schedule and says which Period a moment falls in.
// The file describes habits, not rules, so a label describes the usual week and never claims
// where the user is.
package schedule

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

const (
	// WeeklyFile is the Weekly schedule.
	WeeklyFile = "schedule.yaml"
	// TodayFile is the Today schedule, written by a calendar sync. It wins when it is from today.
	TodayFile = "schedule.today.yaml"

	// DateLayout formats a civil date, as vacations and Departure keys spell it.
	DateLayout = "2006-01-02"
)

// Schedule is a parsed schedule file.
type Schedule struct {
	Loc       *time.Location
	Work      *Work
	Blocks    []Block
	Vacations []DateRange
}

// Work is the usual work week.
type Work struct {
	Days  Weekdays
	Hours Span
}

// Block is a usual activity on some days.
// Away is when the user is usually away for it, and When is its Time of day.
type Block struct {
	Name string
	Days Weekdays
	Away *Span
	When When
	Note string // for the reader of the file; never printed
}

// When is a Block's Time of day: a rough window, used only to explain a Gap.
type When string

// The When values a schedule may use.
const (
	WhenNone      When = ""
	WhenMorning   When = "morning"
	WhenAfternoon When = "afternoon"
	WhenEvening   When = "evening"
	WhenUnset     When = "unset" // a "<name> day" tag only, with no window
)

// Window is the span a Time of day stands for. Unset and none have no window.
func (w When) Window() (Span, bool) {
	switch w {
	case WhenMorning:
		return Span{Start: 6 * 60, End: 12 * 60}, true
	case WhenAfternoon:
		return Span{Start: 12 * 60, End: 17 * 60}, true
	case WhenEvening:
		return Span{Start: 17 * 60, End: 23 * 60}, true
	case WhenNone, WhenUnset:
	}
	return Span{}, false
}

// Span is a time range within one day, in minutes since midnight, End exclusive.
type Span struct {
	Start, End int
}

// Contains reports whether the minute of the day m falls in the span.
func (s Span) Contains(m int) bool { return m >= s.Start && m < s.End }

// DateRange is an inclusive range of dates, as YYYY-MM-DD.
type DateRange struct {
	From, To string
}

// Weekdays is a set of days, one bit per time.Weekday.
type Weekdays uint8

// Has reports whether d is in the set.
func (w Weekdays) Has(d time.Weekday) bool { return w&(1<<d) != 0 }

type fileSpec struct {
	Timezone  string         `yaml:"timezone"`
	Work      *workSpec      `yaml:"work"`
	Blocks    []blockSpec    `yaml:"blocks"`
	Vacations []vacationSpec `yaml:"vacations"`
}

type workSpec struct {
	Days  string `yaml:"days"`
	Hours string `yaml:"hours"`
	Note  string `yaml:"note"`
}

type blockSpec struct {
	Name string `yaml:"name"`
	Days string `yaml:"days"`
	Away string `yaml:"away"`
	When string `yaml:"when"`
	Note string `yaml:"note"`
}

type vacationSpec struct {
	From string `yaml:"from"`
	To   string `yaml:"to"`
}

// Parse reads a schedule from YAML. An unknown key is an error, so a typo never passes silently.
func Parse(data []byte) (*Schedule, error) {
	var spec fileSpec
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&spec); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("parse schedule: %w", err)
	}

	s := &Schedule{Loc: time.Local}
	if spec.Timezone != "" {
		loc, err := time.LoadLocation(spec.Timezone)
		if err != nil {
			return nil, fmt.Errorf("timezone: %w", err)
		}
		s.Loc = loc
	}
	if spec.Work != nil {
		days, err := ParseDays(spec.Work.Days)
		if err != nil {
			return nil, fmt.Errorf("work days: %w", err)
		}
		hours, err := ParseSpan(spec.Work.Hours)
		if err != nil {
			return nil, fmt.Errorf("work hours: %w", err)
		}
		s.Work = &Work{Days: days, Hours: hours}
	}
	for i, b := range spec.Blocks {
		block, err := parseBlock(b)
		if err != nil {
			return nil, fmt.Errorf("block %d (%s): %w", i+1, b.Name, err)
		}
		s.Blocks = append(s.Blocks, block)
	}
	for i, v := range spec.Vacations {
		r, err := parseVacation(v)
		if err != nil {
			return nil, fmt.Errorf("vacation %d: %w", i+1, err)
		}
		s.Vacations = append(s.Vacations, r)
	}
	return s, nil
}

func parseBlock(b blockSpec) (Block, error) {
	if b.Name == "" {
		return Block{}, errors.New("name is required")
	}
	days, err := ParseDays(b.Days)
	if err != nil {
		return Block{}, err
	}
	block := Block{Name: b.Name, Days: days, Note: b.Note}
	if b.Away != "" {
		span, err := ParseSpan(b.Away)
		if err != nil {
			return Block{}, fmt.Errorf("away: %w", err)
		}
		block.Away = &span
	}
	switch w := When(strings.ToLower(strings.TrimSpace(b.When))); w {
	case WhenNone, WhenMorning, WhenAfternoon, WhenEvening, WhenUnset:
		block.When = w
	default:
		return Block{}, fmt.Errorf("when: unknown value %q (morning, afternoon, evening or unset)", b.When)
	}
	if block.Away == nil && block.When == WhenNone {
		return Block{}, errors.New("needs away or when")
	}
	return block, nil
}

func parseVacation(v vacationSpec) (DateRange, error) {
	from, err := time.Parse(DateLayout, v.From)
	if err != nil {
		return DateRange{}, fmt.Errorf("from: %w", err)
	}
	to, err := time.Parse(DateLayout, v.To)
	if err != nil {
		return DateRange{}, fmt.Errorf("to: %w", err)
	}
	if to.Before(from) {
		return DateRange{}, fmt.Errorf("to %s is before from %s", v.To, v.From)
	}
	return DateRange(v), nil
}

var dayNames = []string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}

func parseDay(tok string) (time.Weekday, error) {
	t := strings.ToLower(tok)
	if len(t) >= 3 {
		for i, name := range dayNames {
			if strings.HasPrefix(name, t) {
				return time.Weekday(i), nil
			}
		}
	}
	return 0, fmt.Errorf("unknown day %q", tok)
}

// ParseDays reads "Mon-Fri", "Mon Wed Fri" or a mix. A range may wrap, as in "Fri-Mon".
func ParseDays(s string) (Weekdays, error) {
	var w Weekdays
	fields := strings.FieldsFunc(s, func(r rune) bool { return r == ' ' || r == ',' })
	if len(fields) == 0 {
		return 0, errors.New("days are required")
	}
	for _, f := range fields {
		from, to, isRange := strings.Cut(f, "-")
		start, err := parseDay(from)
		if err != nil {
			return 0, err
		}
		if !isRange {
			w |= 1 << start
			continue
		}
		end, err := parseDay(to)
		if err != nil {
			return 0, err
		}
		for d := start; ; d = (d + 1) % 7 {
			w |= 1 << d
			if d == end {
				break
			}
		}
	}
	return w, nil
}

// ParseSpan reads "HH:MM-HH:MM". The end must come after the start, because no span crosses midnight.
func ParseSpan(s string) (Span, error) {
	from, to, ok := strings.Cut(strings.TrimSpace(s), "-")
	if !ok {
		return Span{}, fmt.Errorf("range %q: want HH:MM-HH:MM", s)
	}
	start, err := parseClock(from)
	if err != nil {
		return Span{}, err
	}
	end, err := parseClock(to)
	if err != nil {
		return Span{}, err
	}
	if end <= start {
		return Span{}, fmt.Errorf("range %q ends before it starts", s)
	}
	return Span{Start: start, End: end}, nil
}

func parseClock(s string) (int, error) {
	hh, mm, ok := strings.Cut(strings.TrimSpace(s), ":")
	if !ok {
		return 0, fmt.Errorf("time %q: want HH:MM", s)
	}
	h, err1 := strconv.Atoi(hh)
	m, err2 := strconv.Atoi(mm)
	if err1 != nil || err2 != nil || h < 0 || h > 24 || m < 0 || m > 59 || (h == 24 && m != 0) {
		return 0, fmt.Errorf("time %q: want HH:MM", s)
	}
	return h*60 + m, nil
}

// ErrNoSchedule means dir holds no schedule file, so the Time part carries no Period.
var ErrNoSchedule = errors.New("no schedule file")

// Load picks the schedule for now from dir: schedule.today.yaml when it was written today,
// else schedule.yaml. Neither file existing is ErrNoSchedule.
func Load(dir string, now time.Time) (*Schedule, error) {
	todayPath := filepath.Join(dir, TodayFile)
	if info, err := os.Stat(todayPath); err == nil {
		s, perr := parseFile(todayPath)
		loc := time.Local
		if perr == nil {
			loc = s.Loc
		}
		if sameDate(info.ModTime(), now, loc) {
			return s, perr
		}
	}
	s, err := parseFile(filepath.Join(dir, WeeklyFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNoSchedule
	}
	return s, err
}

func parseFile(path string) (*Schedule, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	s, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

func sameDate(a, b time.Time, loc *time.Location) bool {
	return a.In(loc).Format(DateLayout) == b.In(loc).Format(DateLayout)
}
