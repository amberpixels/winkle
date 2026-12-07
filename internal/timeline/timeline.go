// Package timeline decides when the Time part prints and what it says.
// It prints on the first Look, on a Period change, after a Gap, and before a Departure,
// and never as a heartbeat, because drift inside one Period changes nothing Claude would do.
package timeline

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/amberpixels/winkle/internal/schedule"
)

const (
	// GapThreshold is the pause since the previous Look that counts as a Gap.
	GapThreshold = 30 * time.Minute
	// DepartureLead is the Lead: how long before a Departure it is announced.
	DepartureLead = 45 * time.Minute
)

// State is what the Time part remembers between Looks.
type State struct {
	LastLook   time.Time `json:"last_look"`            // every Look, printed or not
	Period     string    `json:"period,omitempty"`     // the Period the last Time part printed
	Date       string    `json:"date,omitempty"`       // the date the last Time part printed
	Departures []string  `json:"departures,omitempty"` // recent Departures announced, as "date/name"
}

// Line returns the Time part for a Look at now, or "" when nothing is new,
// and the state to save. A nil schedule gives a line with no period.
func Line(now time.Time, prev State, s *schedule.Schedule) (string, State) {
	loc := time.Local
	if s != nil {
		loc = s.Loc
	}
	now = now.In(loc)
	date := now.Format(schedule.DateLayout)
	next := prev
	next.LastLook = now

	first := prev.LastLook.IsZero()
	var gap time.Duration
	if !first {
		gap = now.Sub(prev.LastLook)
	}
	gapFired := !first && gap >= GapThreshold

	var period string
	var tags []string
	var departures []schedule.Departure
	if s != nil {
		period, tags = s.Period(now)
		for _, d := range s.UpcomingDepartures(now, DepartureLead) {
			if !slices.Contains(prev.Departures, d.Key()) {
				departures = append(departures, d)
			}
		}
	}
	departureFired := len(departures) > 0
	periodChanged := s != nil && period != prev.Period

	if !first && !gapFired && !periodChanged && !departureFired {
		return "", next
	}

	withDate := first || date != prev.Date
	var b strings.Builder
	b.WriteString("Time: ")
	b.WriteString(now.Format("Mon"))
	if withDate {
		b.WriteString(" ")
		b.WriteString(date)
	}
	b.WriteString(now.Format(" 15:04 MST"))
	if period != "" {
		b.WriteString(", ")
		b.WriteString(period)
	}
	if withDate {
		for _, tag := range tags {
			b.WriteString(", ")
			b.WriteString(tag)
		}
	}
	if gapFired {
		fmt.Fprintf(&b, ", %s since your last message", FormatGap(gap))
		if s != nil {
			if spanned := s.Spanned(prev.LastLook, now); len(spanned) > 0 {
				b.WriteString(", spanned: ")
				b.WriteString(strings.Join(spanned, ", "))
			}
		}
	}
	if departureFired {
		b.WriteString(", usual departure")
		if len(departures) > 1 {
			b.WriteString("s")
		}
		for i, d := range departures {
			sep := ", "
			if i == 0 {
				sep = " "
			}
			fmt.Fprintf(&b, "%s%s (%s)", sep, d.Clock(), d.Name)
		}
	}

	next.Period = period
	next.Date = date
	next.Departures = recent(prev.Departures, date, now.AddDate(0, 0, 1).Format(schedule.DateLayout))
	for _, d := range departures {
		next.Departures = append(next.Departures, d.Key())
	}
	return b.String(), next
}

// FormatGap renders a gap as "2d 3h", "6h", "1h 20m" or "45m".
func FormatGap(d time.Duration) string {
	total := int(d / time.Minute)
	days, hours, mins := total/(24*60), total/60%24, total%60
	var parts []string
	if days > 0 {
		parts = append(parts, fmt.Sprintf("%dd", days))
	}
	if hours > 0 {
		parts = append(parts, fmt.Sprintf("%dh", hours))
	}
	if mins > 0 && days == 0 {
		parts = append(parts, fmt.Sprintf("%dm", mins))
	}
	if len(parts) == 0 {
		return "0m"
	}
	return strings.Join(parts, " ")
}

// recent keeps the Departures dated today or tomorrow: tomorrow's can be announced before
// midnight and must not be announced again after it. Older keys go, so the list stays short.
func recent(keys []string, today, tomorrow string) []string {
	var out []string
	for _, k := range keys {
		if strings.HasPrefix(k, today+"/") || strings.HasPrefix(k, tomorrow+"/") {
			out = append(out, k)
		}
	}
	return out
}
