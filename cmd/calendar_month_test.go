package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/sebrandon1/go-skylight/lib"
)

func TestRollingWeeksRange(t *testing.T) {
	tests := []struct {
		name      string
		now       time.Time
		weeks     int
		wantStart string
		wantEnd   string
	}{
		{"wednesday", time.Date(2026, 12, 16, 15, 0, 0, 0, time.UTC), 5, "2026-12-14", "2027-01-18"},
		{"monday", time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), 5, "2026-12-14", "2027-01-18"},
		{"sunday belongs to previous week", time.Date(2026, 12, 20, 23, 59, 0, 0, time.UTC), 1, "2026-12-14", "2026-12-21"},
		// 2026-12-21 01:00 UTC is still Sunday 2026-12-20 in New York.
		{"frame timezone date", time.Date(2026, 12, 21, 1, 0, 0, 0, time.UTC).In(mustLoc(t, "America/New_York")), 1, "2026-12-14", "2026-12-21"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			start, end := rollingWeeksRange(tt.now, tt.weeks)
			if got := start.Format(lib.DateFormat); got != tt.wantStart {
				t.Errorf("start = %s, want %s", got, tt.wantStart)
			}
			if got := end.Format(lib.DateFormat); got != tt.wantEnd {
				t.Errorf("end = %s, want %s", got, tt.wantEnd)
			}
		})
	}
}

func mustLoc(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("loading %s: %v", name, err)
	}
	return loc
}

func TestMonthGridRange(t *testing.T) {
	tests := []struct {
		month     string
		wantStart string
		wantEnd   string
		wantWeeks int
	}{
		{"2026-12", "2026-11-30", "2027-01-04", 5}, // Tue 1st, Thu 31st
		{"2026-11", "2026-10-26", "2026-12-07", 6}, // starts on a Sunday
		{"2028-02", "2028-01-31", "2028-03-06", 5}, // leap Feb, Tue 1st, Tue 29th
		{"2027-02", "2027-02-01", "2027-03-01", 4}, // Mon 1st, Sun 28th: exactly 4 weeks
		{"2026-06", "2026-06-01", "2026-07-06", 5}, // Mon 1st, Tue 30th
		{"2027-08", "2027-07-26", "2027-09-06", 6}, // Sun 1st, Tue 31st
	}
	for _, tt := range tests {
		t.Run(tt.month, func(t *testing.T) {
			start, end, err := monthGridRange(tt.month)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got := start.Format(lib.DateFormat); got != tt.wantStart {
				t.Errorf("start = %s, want %s", got, tt.wantStart)
			}
			if got := end.Format(lib.DateFormat); got != tt.wantEnd {
				t.Errorf("end = %s, want %s", got, tt.wantEnd)
			}
			if start.Weekday() != time.Monday || end.Weekday() != time.Monday {
				t.Errorf("range %s..%s does not run Monday to Monday", start, end)
			}
			if got := int(end.Sub(start).Hours()) / (24 * 7); got != tt.wantWeeks {
				t.Errorf("weeks = %d, want %d", got, tt.wantWeeks)
			}
		})
	}
}

func TestMonthGridRange_Invalid(t *testing.T) {
	for _, m := range []string{"2026-13", "2026/12", "Dec 2026", "2026-12-01", ""} {
		if _, _, err := monthGridRange(m); err == nil {
			t.Errorf("monthGridRange(%q): expected error", m)
		}
	}
}

func TestBuildCalendarMonthView(t *testing.T) {
	start := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 0, 14)
	events := []lib.CalendarEvent{
		{ID: "late", Title: "Late", StartAt: "2026-12-01T18:00:00-06:00"},
		{ID: "early", Title: "Early", StartAt: "2026-12-01T08:00:00-06:00"},
		{ID: "sun", Title: "Sunday", StartAt: "2026-12-13T09:00:00-06:00"},
		{ID: "before", Title: "Before", StartAt: "2026-11-29T09:00:00-06:00"},
		{ID: "after", Title: "After", StartAt: "2026-12-14T09:00:00-06:00"},
	}

	weeks := buildCalendarMonthView(events, start, end)
	if len(weeks) != 2 {
		t.Fatalf("got %d weeks, want 2", len(weeks))
	}
	if weeks[0].WeekStart != "2026-11-30" || weeks[1].WeekStart != "2026-12-07" {
		t.Errorf("week starts = %s, %s", weeks[0].WeekStart, weeks[1].WeekStart)
	}
	for _, w := range weeks {
		if len(w.Days) != 7 || w.Days[0].Day != "Mon" || w.Days[6].Day != "Sun" {
			t.Fatalf("week %s is not Mon-Sun: %+v", w.WeekStart, w.Days)
		}
	}

	tue := weeks[0].Days[1]
	if tue.Date != "2026-12-01" || len(tue.Events) != 2 || tue.Events[0].ID != "early" || tue.Events[1].ID != "late" {
		t.Errorf("Tue 2026-12-01 = %+v, want early then late", tue)
	}
	if sun := weeks[1].Days[6]; len(sun.Events) != 1 || sun.Events[0].ID != "sun" {
		t.Errorf("Sun 2026-12-13 = %+v, want sun", sun)
	}

	total := 0
	for _, w := range weeks {
		for _, d := range w.Days {
			if d.Events == nil {
				t.Errorf("%s: events is nil, want empty slice", d.Date)
			}
			total += len(d.Events)
		}
	}
	if total != 3 {
		t.Errorf("bucketed %d events, want 3 (out-of-range dropped)", total)
	}
}

func monthTestHandler(gotMin, gotMax *string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasSuffix(r.URL.Path, "/calendar_events") {
			*gotMin, *gotMax = r.URL.Query().Get("date_min"), r.URL.Query().Get("date_max")
			fmt.Fprint(w, `{"data":[{"id":"e1","type":"calendar_event","attributes":{"summary":"Dentist","starts_at":"2027-02-28T10:00:00Z","all_day":false},"relationships":{"categories":{"data":[]}}}]}`)
			return
		}
		fmt.Fprint(w, `{"data":{"id":"test-frame","attributes":{"name":"Kitchen","timezone":"UTC"}}}`)
	}
}

func TestCalendarMonthCmd_Month(t *testing.T) {
	var gotMin, gotMax string
	newCmdTestClient(t, monthTestHandler(&gotMin, &gotMax))
	setFlag(t, calendarMonthCmd, flagMonth, "2027-02")

	out := captureStdout(func() {
		if err := calendarMonthCmd.RunE(calendarMonthCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	if gotMin != "2027-02-01" || gotMax != "2027-03-01" {
		t.Errorf("date_min=%q date_max=%q, want 2027-02-01 and 2027-03-01", gotMin, gotMax)
	}

	var weeks []MonthlyCalendarWeek
	if err := json.Unmarshal([]byte(out), &weeks); err != nil {
		t.Fatalf("decoding output: %v\n%s", err, out)
	}
	if len(weeks) != 4 {
		t.Fatalf("got %d weeks, want 4", len(weeks))
	}
	if sun := weeks[3].Days[6]; sun.Date != "2027-02-28" || len(sun.Events) != 1 || sun.Events[0].Title != "Dentist" {
		t.Errorf("last Sunday = %+v, want Dentist on 2027-02-28", sun)
	}
}

func TestCalendarMonthCmd_DefaultRollingWeeks(t *testing.T) {
	var gotMin, gotMax string
	newCmdTestClient(t, monthTestHandler(&gotMin, &gotMax))

	wantStart, wantEnd := rollingWeeksRange(frameNow("UTC"), defaultMonthViewWeeks)
	out := captureStdout(func() {
		if err := calendarMonthCmd.RunE(calendarMonthCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	if gotMin != wantStart.Format(lib.DateFormat) || gotMax != wantEnd.Format(lib.DateFormat) {
		t.Errorf("date_min=%q date_max=%q, want %s and %s", gotMin, gotMax,
			wantStart.Format(lib.DateFormat), wantEnd.Format(lib.DateFormat))
	}
	var weeks []MonthlyCalendarWeek
	if err := json.Unmarshal([]byte(out), &weeks); err != nil {
		t.Fatalf("decoding output: %v\n%s", err, out)
	}
	if len(weeks) != defaultMonthViewWeeks {
		t.Errorf("got %d weeks, want %d", len(weeks), defaultMonthViewWeeks)
	}
}

func TestCalendarMonthCmd_Weeks(t *testing.T) {
	var gotMin, gotMax string
	newCmdTestClient(t, monthTestHandler(&gotMin, &gotMax))
	setFlag(t, calendarMonthCmd, flagWeeks, "2")

	captureStdout(func() {
		if err := calendarMonthCmd.RunE(calendarMonthCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	start, _ := time.Parse(lib.DateFormat, gotMin)
	end, _ := time.Parse(lib.DateFormat, gotMax)
	if start.Weekday() != time.Monday || end.Sub(start) != 14*24*time.Hour {
		t.Errorf("date_min=%q date_max=%q, want a Monday and two weeks later", gotMin, gotMax)
	}
}

func TestCalendarMonthCmd_InvalidFlags(t *testing.T) {
	t.Run("bad month", func(t *testing.T) {
		newCmdTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			t.Errorf("unexpected API call: %s", r.URL.Path)
		})
		setFlag(t, calendarMonthCmd, flagMonth, "2026-13")
		err := calendarMonthCmd.RunE(calendarMonthCmd, nil)
		if err == nil || !strings.Contains(err.Error(), "YYYY-MM") {
			t.Errorf("expected YYYY-MM error, got %v", err)
		}
	})
	for _, w := range []string{"0", "13"} {
		t.Run("weeks "+w, func(t *testing.T) {
			newCmdTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				t.Errorf("unexpected API call: %s", r.URL.Path)
			})
			setFlag(t, calendarMonthCmd, flagWeeks, w)
			err := calendarMonthCmd.RunE(calendarMonthCmd, nil)
			if err == nil || !strings.Contains(err.Error(), "--weeks") {
				t.Errorf("expected --weeks error, got %v", err)
			}
		})
	}
}

func TestPrintCalendarMonthTable(t *testing.T) {
	start := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	weeks := buildCalendarMonthView([]lib.CalendarEvent{
		{Title: "Party", StartAt: "2026-12-19T18:00:00Z"},
	}, start, start.AddDate(0, 0, 14))

	out := captureStdout(func() { printCalendarMonthTable(weeks) })
	for _, want := range []string{"Week of 2026-12-14", "Week of 2026-12-21", "Party", "18:00", "(no events)"} {
		if !strings.Contains(out, want) {
			t.Errorf("table output missing %q:\n%s", want, out)
		}
	}
}
