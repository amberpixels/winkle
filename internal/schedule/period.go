package schedule

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Period labels. A Block's Away window reads "usual <Block name>".
const (
	PeriodVacation  = "vacation"
	PeriodLateNight = "late night"
	PeriodEarly     = "early, before usual work hours"
	PeriodWork      = "work hours"
	PeriodEvening   = "evening"
	PeriodWeekend   = "weekend"
	PeriodDayOff    = "day off"
	PeriodWeekday   = "weekday"

	lateNightStart = 23 * 60
	lateNightEnd   = 6 * 60
)

// Period says which Period t falls in, and the day's Day tags ("run day").
// The labels state habits only: none of them claims the user is away.
func (s *Schedule) Period(t time.Time) (string, []string) {
	t = t.In(s.Loc)
	if s.OnVacation(t) {
		return PeriodVacation, nil
	}
	day := t.Weekday()
	m := minuteOfDay(t)
	tags := s.dayTags(day)

	// Late night is a fact on any day, the weekend included.
	if m >= lateNightStart || m < lateNightEnd {
		return PeriodLateNight, tags
	}
	block := s.awayBlock(day, m)

	if day == time.Saturday || day == time.Sunday {
		if block != "" {
			return PeriodWeekend + ", usual " + block, tags
		}
		return PeriodWeekend, tags
	}
	if block != "" {
		return "usual " + block, tags
	}
	switch {
	case s.Work == nil:
		return PeriodWeekday, tags
	case !s.Work.Days.Has(day):
		return PeriodDayOff, tags
	case m < s.Work.Hours.Start:
		return PeriodEarly, tags
	case m < s.Work.Hours.End:
		return PeriodWork, tags
	default:
		return PeriodEvening, tags
	}
}

// OnVacation reports whether t's date, in the schedule's zone, is inside a vacation range.
func (s *Schedule) OnVacation(t time.Time) bool {
	date := t.In(s.Loc).Format(DateLayout)
	for _, v := range s.Vacations {
		if date >= v.From && date <= v.To {
			return true
		}
	}
	return false
}

// awayBlock names the first Block whose Away window holds minute m on day.
func (s *Schedule) awayBlock(day time.Weekday, m int) string {
	for _, b := range s.Blocks {
		if b.Days.Has(day) && b.Away != nil && b.Away.Contains(m) {
			return b.Name
		}
	}
	return ""
}

// dayTags lists the Day tag "<name> day" for each Block on day with `when: unset`.
func (s *Schedule) dayTags(day time.Weekday) []string {
	var tags []string
	for _, b := range s.Blocks {
		if b.Days.Has(day) && b.When == WhenUnset {
			tag := b.Name + " day"
			if !slices.Contains(tags, tag) {
				tags = append(tags, tag)
			}
		}
	}
	return tags
}

// Departure is the start of a Block's Away window, announced within the Lead before it.
type Departure struct {
	Name  string
	Start int    // minutes since midnight on Date
	Date  string // the Block's own date, in DateLayout
}

// Key identifies the departure, so it is announced once.
func (d Departure) Key() string { return d.Date + "/" + d.Name }

// Clock is the start as HH:MM.
func (d Departure) Clock() string { return fmt.Sprintf("%02d:%02d", d.Start/60, d.Start%60) }

// UpcomingDepartures returns every Block whose Away window starts within lead after t, sorted by
// start. It looks at tomorrow's Blocks too, so a Lead that begins before midnight reaches a
// Block starting just after it. A Vacation day has no Departures.
func (s *Schedule) UpcomingDepartures(t time.Time, lead time.Duration) []Departure {
	t = t.In(s.Loc)
	m := minuteOfDay(t)
	leadMin := int(lead / time.Minute)
	// Noon keeps the next day's date right across a DST change.
	tomorrow := time.Date(t.Year(), t.Month(), t.Day()+1, 12, 0, 0, 0, s.Loc)
	var out []Departure
	for offset, day := range []time.Time{t, tomorrow} {
		if s.OnVacation(day) {
			continue
		}
		for _, b := range s.Blocks {
			if !b.Days.Has(day.Weekday()) || b.Away == nil {
				continue
			}
			start := b.Away.Start + offset*24*60
			if m >= start-leadMin && m < start {
				out = append(out, Departure{Name: b.Name, Start: b.Away.Start, Date: day.Format(DateLayout)})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b Departure) int {
		return cmp.Or(strings.Compare(a.Date, b.Date), cmp.Compare(a.Start, b.Start))
	})
	return out
}

// Spanned lists the blocks whose Away window or Time of day window overlaps (from, to),
// in the order they happened, each name once. Vacation days are skipped.
func (s *Schedule) Spanned(from, to time.Time) []string {
	from, to = from.In(s.Loc), to.In(s.Loc)
	var names []string
	const maxDays = 14 // a Gap longer than two weeks needs no per-Block account
	// A longer Gap keeps its most recent fortnight, because those Blocks explain the latest absence.
	start := from
	if to.Sub(from) > maxDays*24*time.Hour {
		start = to.AddDate(0, 0, -(maxDays - 1))
	}
	day := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, s.Loc)
	for i := 0; i < maxDays && !day.After(to); i++ {
		if !s.OnVacation(day) {
			type hit struct {
				start time.Time
				name  string
			}
			var hits []hit
			for _, b := range s.Blocks {
				if !b.Days.Has(day.Weekday()) {
					continue
				}
				for _, span := range blockSpans(b) {
					start, end := atMinute(day, span.Start), atMinute(day, span.End)
					if start.Before(to) && end.After(from) {
						hits = append(hits, hit{start, b.Name})
					}
				}
			}
			slices.SortStableFunc(hits, func(a, b hit) int { return a.start.Compare(b.start) })
			for _, h := range hits {
				if !slices.Contains(names, h.name) {
					names = append(names, h.name)
				}
			}
		}
		day = time.Date(day.Year(), day.Month(), day.Day()+1, 0, 0, 0, 0, s.Loc)
	}
	return names
}

func blockSpans(b Block) []Span {
	var spans []Span
	if b.Away != nil {
		spans = append(spans, *b.Away)
	}
	if w, ok := b.When.Window(); ok {
		spans = append(spans, w)
	}
	return spans
}

// minuteOfDay is the wall-clock minute of t since its midnight.
func minuteOfDay(t time.Time) int { return t.Hour()*60 + t.Minute() }

func atMinute(day time.Time, minute int) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), minute/60, minute%60, 0, 0, day.Location())
}
