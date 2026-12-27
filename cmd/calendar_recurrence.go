package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/sebrandon1/go-skylight/lib"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// Flags for calendar create/update beyond the RFC 3339 --start-at/--end-at.
var (
	calendarStart       string
	calendarEnd         string
	calendarDuration    time.Duration
	calendarRepeat      string
	calendarEvery       int
	calendarOn          []string
	calendarUntil       string
	calendarCount       int
	calendarRRule       string
	calendarLocation    string
	calendarDescription string
	calendarTimezone    string
)

const (
	flagDuration = "duration"
	flagRepeat   = "repeat"
	flagEvery    = "every"
	flagOn       = "on"
	flagUntil    = "until"
	flagCount    = "count"
	flagRRule    = "rrule"
	flagTimezone = "timezone"
	repeatNone   = "none"
)

// occurrenceIDRE matches the IDs list gives occurrences of a recurring
// event: <seriesID>-<start epoch>.
var occurrenceIDRE = regexp.MustCompile(`^(\d+)-\d+$`)

// addEventScheduleFlags registers the local-time, recurrence and detail
// flags shared by calendar create and update.
func addEventScheduleFlags(cmd *cobra.Command) {
	f := cmd.Flags()
	f.StringVar(&calendarStart, flagStart, "", `Start in the frame's timezone: a date and time ("2026-12-29 09:00"), "HH:MM" (today), or a relative date ("tue", "+1d") with an optional time; a date alone with --all-day`)
	f.StringVar(&calendarEnd, flagEnd, "", `End, in the same forms as --start, counted from the start's day ("HH:MM" alone is on that day)`)
	f.DurationVar(&calendarDuration, flagDuration, 0, "Length of the event (45m, 1h30m) instead of --end")
	f.StringVar(&calendarRepeat, flagRepeat, "", "Repeat daily, weekly, monthly or yearly; none stops repeating")
	f.IntVar(&calendarEvery, flagEvery, 0, "Repeat every N days, weeks, months or years (with --repeat)")
	f.StringSliceVar(&calendarOn, flagOn, nil, "Days of a weekly repeat: mon,tue,... or weekdays, weekends (implies --repeat weekly)")
	dateFlagVar(f, &calendarUntil, flagUntil, "Last day the event repeats (YYYY-MM-DD)")
	f.IntVar(&calendarCount, flagCount, 0, "Stop repeating after N occurrences")
	f.StringVar(&calendarRRule, flagRRule, "", `Recurrence rule passed through verbatim, e.g. "RRULE:FREQ=MONTHLY;BYDAY=1SA"`)
	f.StringVar(&calendarLocation, "location", "", "Where the event takes place")
	f.StringVar(&calendarDescription, "description", "", "Event notes")
	f.StringVar(&calendarTimezone, flagTimezone, "", `IANA timezone for --start/--end and the event, e.g. "America/Chicago" (default: the frame's)`)
	f.BoolVar(&dryRun, "dry-run", false, "Print the request instead of sending it")

	cmd.MarkFlagsMutuallyExclusive(flagStart, "start-at")
	cmd.MarkFlagsMutuallyExclusive(flagEnd, "end-at", flagDuration)
	cmd.MarkFlagsMutuallyExclusive(flagUntil, flagCount)
	for _, name := range []string{flagRepeat, flagEvery, flagOn, flagUntil, flagCount} {
		cmd.MarkFlagsMutuallyExclusive(flagRRule, name)
	}
}

// eventZone resolves the timezone for --start/--end lazily: --timezone, else
// the frame's (one GetFrame call), else the local zone.
type eventZone struct {
	ctx  context.Context
	loc  *time.Location
	name string // IANA name to send, empty when only the local zone is known
}

func (z *eventZone) location() (*time.Location, error) {
	if z.loc != nil {
		return z.loc, nil
	}
	name := calendarTimezone
	if name == "" {
		client, err := getClient()
		if err != nil {
			return nil, err
		}
		frame, err := getFrameOrFail(z.ctx, client, frameID)
		if err != nil {
			return nil, err
		}
		name = frame.TimeZone
	}
	if name == "" {
		z.loc = time.Local
		return z.loc, nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("invalid timezone %q: %w", name, err)
	}
	z.loc, z.name = loc, name
	return loc, nil
}

// applyEventSchedule fills the time, recurrence and detail fields of data
// from the flags that were set. allDay reports whether the event is all-day.
func applyEventSchedule(cmd *cobra.Command, data *lib.CalendarEventData, allDay bool) error {
	flags := cmd.Flags()
	if flags.Changed("location") {
		data.Location = calendarLocation
	}
	if flags.Changed("description") {
		data.Description = calendarDescription
	}
	zone := &eventZone{ctx: cmd.Context()}
	if flags.Changed(flagTimezone) {
		if _, err := zone.location(); err != nil {
			return err
		}
		data.Timezone = zone.name
	}
	if err := applyEventTimes(flags, data, zone, allDay); err != nil {
		return err
	}
	return applyEventRecurrence(flags, data, zone, allDay)
}

func applyEventTimes(flags *pflag.FlagSet, data *lib.CalendarEventData, zone *eventZone, allDay bool) error {
	if !flags.Changed(flagStart) && !flags.Changed(flagEnd) && !flags.Changed(flagDuration) {
		return nil
	}
	if flags.Changed(flagDuration) && !flags.Changed(flagStart) {
		return fmt.Errorf("--duration needs --start")
	}
	if allDay && flags.Changed(flagDuration) {
		return fmt.Errorf("--duration doesn't apply to an all-day event; use --end")
	}
	loc, err := zone.location()
	if err != nil {
		return err
	}
	data.Timezone = zone.name
	now := dateNow().In(loc)

	var start time.Time
	day := now
	if flags.Changed(flagStart) {
		if start, err = resolveEventTime(flagStart, calendarStart, loc, now, now, allDay); err != nil {
			return err
		}
		data.StartAt = formatEventTime(start, allDay)
		day = start
	}
	end, err := resolveEventEnd(flags, loc, start, day, allDay)
	if err != nil || end.IsZero() {
		return err
	}
	if !start.IsZero() && end.Before(start) {
		return fmt.Errorf("the end (%s) is before the start (%s)", formatEventTime(end, allDay), formatEventTime(start, allDay))
	}
	data.EndAt = formatEventTime(end, allDay)
	return nil
}

// resolveEventEnd returns the end from --end or --duration, or zero for
// neither. Relative forms in --end count from the start's day, so
// "--start fri --end sun" spans the weekend after that Friday.
func resolveEventEnd(flags *pflag.FlagSet, loc *time.Location, start, day time.Time, allDay bool) (time.Time, error) {
	switch {
	case flags.Changed(flagEnd):
		return resolveEventTime(flagEnd, calendarEnd, loc, day, day, allDay)
	case flags.Changed(flagDuration):
		if calendarDuration <= 0 {
			return time.Time{}, fmt.Errorf("--duration must be positive")
		}
		return start.Add(calendarDuration), nil
	}
	return time.Time{}, nil
}

func formatEventTime(t time.Time, allDay bool) string {
	if allDay {
		return t.Format(lib.DateFormat)
	}
	return t.Format(time.RFC3339)
}

// resolveEventTime parses a --start/--end value, requiring a time unless the
// event is all-day.
func resolveEventTime(flag, input string, loc *time.Location, now, day time.Time, allDay bool) (time.Time, error) {
	t, hasTime, err := resolveDateTime(input, loc, now, day)
	if err != nil {
		return time.Time{}, fmt.Errorf("--%s: %w", flag, err)
	}
	if !hasTime && !allDay {
		return time.Time{}, fmt.Errorf("--%s %q has no time: add one (\"%s 09:00\") or use --all-day", flag, input, input)
	}
	return t, nil
}

// clockLayouts are the time-of-day forms resolveDateTime accepts.
var clockLayouts = []string{"15:04", "15:04:05", "3:04pm", "3pm"}

// isoDateTimeRE matches "YYYY-MM-DDTHH:MM..." without an offset.
var isoDateTimeRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T`)

// resolveDateTime parses a local date and time in loc:
//
//	2026-12-29 09:00, 2026-12-29T09:00   a date and a time
//	09:00, 5:30pm                        a time on day's date
//	tue 17:30, +1d 9am                   any resolveDate form plus a time
//	fri, 2026-12-29                      a date alone (hasTime false)
//
// An RFC 3339 value with an offset is returned as is.
func resolveDateTime(input string, loc *time.Location, now, day time.Time) (t time.Time, hasTime bool, err error) {
	s := strings.TrimSpace(input)
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true, nil
	}
	datePart, clock := s, ""
	switch {
	case isoDateTimeRE.MatchString(s):
		datePart, clock = s[:10], s[11:]
	case strings.Contains(s, " "):
		i := strings.LastIndex(s, " ")
		datePart, clock = strings.TrimSpace(s[:i]), s[i+1:]
	case parseClock(s) != nil:
		datePart, clock = "", s
	}

	var y int
	var m time.Month
	var d int
	if datePart == "" {
		y, m, d = day.In(loc).Date()
	} else {
		resolved, err := resolveDate(datePart, now)
		if err != nil {
			return time.Time{}, false, err
		}
		parsed, _ := time.Parse(lib.DateFormat, resolved) // resolveDate returns YYYY-MM-DD
		y, m, d = parsed.Date()
	}
	if clock == "" {
		return time.Date(y, m, d, 0, 0, 0, 0, loc), false, nil
	}
	c := parseClock(clock)
	if c == nil {
		return time.Time{}, false, fmt.Errorf("invalid time %q: use HH:MM (24-hour) or 5:30pm", clock)
	}
	return time.Date(y, m, d, c.Hour(), c.Minute(), c.Second(), 0, loc), true, nil
}

// parseClock parses a time of day, or returns nil.
func parseClock(s string) *time.Time {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, layout := range clockLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return &t
		}
	}
	return nil
}

func applyEventRecurrence(flags *pflag.FlagSet, data *lib.CalendarEventData, zone *eventZone, allDay bool) error {
	if flags.Changed(flagRRule) {
		rule := strings.TrimSpace(calendarRRule)
		if !strings.HasPrefix(strings.ToUpper(rule), "RRULE:") {
			rule = "RRULE:" + rule
		}
		data.RRule = []string{rule}
		return nil
	}
	repeat, err := repeatFrequency(flags)
	if err != nil || repeat == "" {
		return err
	}
	if repeat == repeatNone {
		data.ClearRRule = true
		return nil
	}
	if flags.Changed(flagCount) && calendarCount <= 0 {
		return fmt.Errorf("--count must be positive")
	}
	if flags.Changed(flagEvery) && calendarEvery <= 0 {
		return fmt.Errorf("--every must be positive")
	}
	spec := lib.RecurrenceSpec{Freq: repeat, Interval: calendarEvery, Days: calendarOn, Count: calendarCount, UntilDate: allDay}
	if flags.Changed(flagUntil) {
		if spec.Until, err = repeatUntil(zone, allDay); err != nil {
			return err
		}
	}
	rule, err := lib.BuildRRule(spec)
	if err != nil {
		return err
	}
	data.RRule = []string{rule}
	return nil
}

// repeatFrequency returns the --repeat frequency ("" when no recurrence flag
// is set; --on alone means weekly), checking the flags that go with it.
func repeatFrequency(flags *pflag.FlagSet) (string, error) {
	repeat := strings.ToLower(strings.TrimSpace(calendarRepeat))
	if !flags.Changed(flagRepeat) {
		if flags.Changed(flagOn) {
			return lib.RecurWeekly, nil
		}
		for _, name := range []string{flagEvery, flagUntil, flagCount} {
			if flags.Changed(name) {
				return "", fmt.Errorf("--%s needs --repeat", name)
			}
		}
		return "", nil
	}
	if repeat == repeatNone {
		for _, name := range []string{flagEvery, flagOn, flagUntil, flagCount} {
			if flags.Changed(name) {
				return "", fmt.Errorf("--%s doesn't apply to --repeat none", name)
			}
		}
	}
	return repeat, nil
}

// repeatUntil returns --until as the recurrence end: the date itself for an
// all-day event, else the last second of that day in the event's timezone.
func repeatUntil(zone *eventZone, allDay bool) (time.Time, error) {
	until, err := time.Parse(lib.DateFormat, calendarUntil) // resolved by resolveDateFlags
	if err != nil {
		return time.Time{}, fmt.Errorf("--until: %w", err)
	}
	if allDay {
		return until, nil
	}
	loc, err := zone.location()
	if err != nil {
		return time.Time{}, err
	}
	return time.Date(until.Year(), until.Month(), until.Day(), 23, 59, 59, 0, loc), nil
}

// rejectOccurrenceID refuses an occurrence ID (<seriesID>-<epoch>) on update:
// whether the API edits that occurrence or the whole series is unverified.
func rejectOccurrenceID(id string) error {
	if m := occurrenceIDRE.FindStringSubmatch(strings.TrimSpace(id)); m != nil {
		return fmt.Errorf("%q is one occurrence of a recurring event; editing a single occurrence isn't supported, use the series ID %s to change every occurrence", id, m[1])
	}
	return nil
}

// printEventDryRun prints the request a create or update would send.
func printEventDryRun(action string, data lib.CalendarEventData) error {
	body, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return err
	}
	printDryRun("%s calendar event:\n%s", action, body)
	return nil
}
