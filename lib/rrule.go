package lib

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Recurrence frequencies accepted by BuildRRule.
const (
	RecurDaily   = "daily"
	RecurWeekly  = "weekly"
	RecurMonthly = "monthly"
	RecurYearly  = "yearly"
)

// RecurrenceSpec describes an RFC 5545 recurrence rule for BuildRRule.
type RecurrenceSpec struct {
	// Freq is daily, weekly, monthly or yearly. Empty with Days means weekly.
	Freq string
	// Interval repeats every N periods; 0 or 1 means every period.
	Interval int
	// Days restricts a weekly rule to these days: sun..sat, or the groups
	// daily, weekdays and weekends.
	Days []string
	// Until ends the recurrence at this instant, written in UTC as RFC 5545
	// requires for zoned events. Zero means no end date.
	Until time.Time
	// UntilDate writes Until as a date (YYYYMMDD), for all-day events.
	UntilDate bool
	// Count ends the recurrence after N occurrences. It excludes Until.
	Count int
}

// BuildRRule returns the rule as a recurrence line with its "RRULE:" prefix,
// e.g. "RRULE:FREQ=WEEKLY;INTERVAL=2;BYDAY=TU,TH;UNTIL=20270601T045959Z", in
// the form CalendarEventData.RRule takes.
func BuildRRule(spec RecurrenceSpec) (string, error) {
	freq := strings.ToLower(strings.TrimSpace(spec.Freq))
	if freq == "" && len(spec.Days) > 0 {
		freq = RecurWeekly
	}
	switch freq {
	case RecurDaily, RecurWeekly, RecurMonthly, RecurYearly:
	default:
		return "", fmt.Errorf("invalid frequency %q: use daily, weekly, monthly or yearly", spec.Freq)
	}
	if spec.Interval < 0 || spec.Count < 0 {
		return "", fmt.Errorf("interval and count must not be negative")
	}
	if spec.Count > 0 && !spec.Until.IsZero() {
		return "", fmt.Errorf("a recurrence ends with a count or an until date, not both")
	}
	parts := []string{"FREQ=" + strings.ToUpper(freq)}
	if spec.Interval > 1 {
		parts = append(parts, fmt.Sprintf("INTERVAL=%d", spec.Interval))
	}
	if len(spec.Days) > 0 {
		if freq != RecurWeekly {
			return "", fmt.Errorf("days only apply to a weekly recurrence, not %s", freq)
		}
		codes, err := byDayCodes(spec.Days)
		if err != nil {
			return "", err
		}
		parts = append(parts, "BYDAY="+strings.Join(codes, ","))
	}
	if end := rruleEnd(spec); end != "" {
		parts = append(parts, end)
	}
	return "RRULE:" + strings.Join(parts, ";"), nil
}

// rruleEnd returns the COUNT or UNTIL part of a rule, or "".
func rruleEnd(spec RecurrenceSpec) string {
	switch {
	case spec.Count > 0:
		return fmt.Sprintf("COUNT=%d", spec.Count)
	case spec.Until.IsZero():
		return ""
	case spec.UntilDate:
		return "UNTIL=" + spec.Until.Format("20060102")
	}
	return "UNTIL=" + spec.Until.UTC().Format("20060102T150405Z")
}

// byDayCodes maps day names and groups to BYDAY codes in Sunday-first order.
func byDayCodes(days []string) ([]string, error) {
	var codes []string
	for _, d := range days {
		name := strings.ToLower(strings.TrimSpace(d))
		if name == "" {
			continue
		}
		group, ok := dayAliases[name]
		if !ok {
			var err error
			if group, err = rruleByDay([]string{name}); err != nil {
				return nil, err
			}
		}
		for _, c := range group {
			if !slices.Contains(codes, c) {
				codes = append(codes, c)
			}
		}
	}
	slices.SortFunc(codes, func(a, b string) int {
		return strings.Index(weekOrder, a) - strings.Index(weekOrder, b)
	})
	return codes, nil
}
