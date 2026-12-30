package cmd

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/sebrandon1/go-skylight/lib"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// annotationDateFlag marks a flag registered with dateFlagVar, so
// resolveDateFlags rewrites its relative value to YYYY-MM-DD before RunE.
const annotationDateFlag = "skylight/date"

// relativeDateForms lists the accepted inputs, for help text and errors.
const relativeDateForms = "today, tomorrow, yesterday, +3d, -7d, +2w, -1m, mon..sun, last-mon..last-sun, week-start, month-start"

// dateFlagVar registers a date flag. Besides YYYY-MM-DD it accepts the
// relative forms of resolveDate; every such flag goes through this one choke
// point so no command forgets to resolve them.
func dateFlagVar(fs *pflag.FlagSet, p *string, name, usage string) {
	const hint = "YYYY-MM-DD, or relative: today, -7d, mon..."
	if strings.Contains(usage, "YYYY-MM-DD") {
		usage = strings.Replace(usage, "YYYY-MM-DD", hint, 1)
	} else {
		usage += " (" + hint + ")"
	}
	fs.StringVar(p, name, "", usage)
	_ = fs.SetAnnotation(name, annotationDateFlag, []string{annotationTrue})
}

// dateNow is the clock for relative dates; tests replace it.
var dateNow = time.Now

// resolveDateFlags rewrites each date flag the user set from a relative form
// ("today", "-7d", "mon") to YYYY-MM-DD, so the commands, their validation and
// the API only ever see absolute dates. "Today" is the local date of the
// machine running the CLI. Invalid input fails here, before any API call.
func resolveDateFlags(cmd *cobra.Command) error {
	var firstErr error
	cmd.Flags().Visit(func(f *pflag.Flag) {
		if firstErr != nil || f.Annotations[annotationDateFlag] == nil {
			return
		}
		v := f.Value.String()
		if v == "" || v == f.NoOptDefVal {
			return // e.g. a bare --week, which means the current week
		}
		resolved, err := resolveDate(v, dateNow())
		if err != nil {
			firstErr = fmt.Errorf("invalid --%s: %w", f.Name, err)
			return
		}
		if resolved != v {
			firstErr = f.Value.Set(resolved)
		}
	})
	return firstErr
}

var relativeOffsetRE = regexp.MustCompile(`^([+-])(\d{1,4})([dwm])$`)

var weekdayNames = map[string]time.Weekday{
	"sun": time.Sunday, "sunday": time.Sunday,
	"mon": time.Monday, "monday": time.Monday,
	"tue": time.Tuesday, "tuesday": time.Tuesday,
	"wed": time.Wednesday, "wednesday": time.Wednesday,
	"thu": time.Thursday, "thursday": time.Thursday,
	"fri": time.Friday, "friday": time.Friday,
	"sat": time.Saturday, "saturday": time.Saturday,
}

// resolveDate turns input into a YYYY-MM-DD date relative to now's calendar
// date (in now's location). It accepts YYYY-MM-DD unchanged, and:
//
//	today, tomorrow, yesterday
//	+3d, -7d, +2w, -1m      offsets in days, weeks or months (month ends clamp: -1m from 03-31 is 02-28)
//	mon..sun, monday..sunday the next occurrence, counting today
//	last-mon..last-sun      the most recent occurrence before today
//	week-start, month-start Monday of this week, the 1st of this month
func resolveDate(input string, now time.Time) (string, error) {
	if _, err := time.Parse(lib.DateFormat, input); err == nil {
		return input, nil
	}
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	s := strings.ToLower(strings.TrimSpace(input))

	var t time.Time
	switch s {
	case "today":
		t = today
	case "tomorrow":
		t = today.AddDate(0, 0, 1)
	case "yesterday":
		t = today.AddDate(0, 0, -1)
	case "week-start":
		t = mondayOf(today)
	case "month-start":
		t = time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
	default:
		var ok bool
		if t, ok = resolveRelativeForm(s, today); !ok {
			return "", fmt.Errorf("invalid date %q: use YYYY-MM-DD or one of %s", input, relativeDateForms)
		}
	}
	return t.Format(lib.DateFormat), nil
}

// resolveRelativeForm handles the offset and weekday forms of resolveDate.
func resolveRelativeForm(s string, today time.Time) (time.Time, bool) {
	if wd, ok := weekdayNames[s]; ok {
		return today.AddDate(0, 0, (int(wd)-int(today.Weekday())+7)%7), true
	}
	if name, ok := strings.CutPrefix(s, "last-"); ok {
		wd, ok := weekdayNames[name]
		if !ok {
			return time.Time{}, false
		}
		back := (int(today.Weekday()) - int(wd) + 7) % 7
		if back == 0 {
			back = 7
		}
		return today.AddDate(0, 0, -back), true
	}
	mm := relativeOffsetRE.FindStringSubmatch(s)
	if mm == nil {
		return time.Time{}, false
	}
	n, _ := strconv.Atoi(mm[2]) // the regexp allows only digits
	if mm[1] == "-" {
		n = -n
	}
	switch mm[3] {
	case "d":
		return today.AddDate(0, 0, n), true
	case "w":
		return today.AddDate(0, 0, 7*n), true
	default:
		return addMonthsClamped(today, n), true
	}
}

// addMonthsClamped moves t by n months, clamping the day to the target
// month's last day (time.AddDate would roll 03-31 minus a month into March).
func addMonthsClamped(t time.Time, n int) time.Time {
	y, m, d := t.Date()
	first := time.Date(y, m+time.Month(n), 1, 0, 0, 0, 0, t.Location())
	if last := first.AddDate(0, 1, -1).Day(); d > last {
		d = last
	}
	return first.AddDate(0, 0, d-1)
}
