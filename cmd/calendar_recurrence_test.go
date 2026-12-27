package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
)

func chicago(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/Chicago")
	if err != nil {
		t.Skip("tzdata unavailable")
	}
	return loc
}

func TestResolveDateTime(t *testing.T) {
	loc := chicago(t)
	now := time.Date(2026, 12, 26, 15, 0, 0, 0, loc) // a Saturday
	start := time.Date(2026, 12, 29, 9, 0, 0, 0, loc)
	cases := []struct {
		in       string
		day      time.Time
		want     string
		wantTime bool
	}{
		{"2026-12-29 09:00", now, "2026-12-29T09:00:00-06:00", true},
		{"2026-12-29T09:00", now, "2026-12-29T09:00:00-06:00", true},
		{"2026-07-01 17:30", now, "2026-07-01T17:30:00-05:00", true}, // summer offset
		{"17:30", now, "2026-12-26T17:30:00-06:00", true},
		{"5:30pm", now, "2026-12-26T17:30:00-06:00", true},
		{"10:00", start, "2026-12-29T10:00:00-06:00", true}, // a time alone is on day's date
		{"tue 17:30", now, "2026-12-29T17:30:00-06:00", true},
		{"tomorrow 9am", now, "2026-12-27T09:00:00-06:00", true},
		{"fri", now, "2027-01-01T00:00:00-06:00", false},
		{"2026-12-29", now, "2026-12-29T00:00:00-06:00", false},
		{"2026-06-05T09:00:00Z", now, "2026-06-05T09:00:00Z", true}, // RFC 3339 kept as is
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			got, hasTime, err := resolveDateTime(tc.in, loc, now, tc.day)
			if err != nil {
				t.Fatal(err)
			}
			if got.Format(time.RFC3339) != tc.want || hasTime != tc.wantTime {
				t.Errorf("resolveDateTime(%q) = %s, %v; want %s, %v", tc.in, got.Format(time.RFC3339), hasTime, tc.want, tc.wantTime)
			}
		})
	}
	for _, bad := range []string{"2026-6-5 9am", "tue 25:00", "someday", "12/29 9:00"} {
		if _, _, err := resolveDateTime(bad, loc, now, now); err == nil {
			t.Errorf("resolveDateTime(%q): want an error", bad)
		}
	}
}

// eventServer serves a frame in America/Chicago and records the body of the
// event POST or PUT and how many frame lookups were made.
type eventServer struct {
	body        map[string]any
	writes      int
	frameCalls  int
	frameZone   string
	lastRequest string
}

func newEventServer(t *testing.T) *eventServer {
	s := &eventServer{frameZone: "America/Chicago"}
	newCmdTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(r.URL.Path, "/calendar_events") && (r.Method == http.MethodPost || r.Method == http.MethodPut) {
			s.writes++
			s.lastRequest = r.Method + " " + r.URL.Path
			_ = json.NewDecoder(r.Body).Decode(&s.body)
			fmt.Fprint(w, `{"data":{"id":"98765","type":"calendar_event","attributes":{"summary":"Soccer"}}}`)
			return
		}
		s.frameCalls++
		fmt.Fprintf(w, `{"data":{"id":"test-frame","attributes":{"name":"Kitchen","timezone":%q}}}`, s.frameZone)
	})
	return s
}

func fixNow(t *testing.T, now time.Time) {
	orig := dateNow
	dateNow = func() time.Time { return now }
	t.Cleanup(func() { dateNow = orig })
}

func runEventCmd(t *testing.T, cmd *cobra.Command, flags map[string]string) error {
	t.Helper()
	for name, v := range flags {
		setFlag(t, cmd, name, v)
	}
	if err := cmd.ValidateFlagGroups(); err != nil {
		return err
	}
	var err error
	captureStdout(func() { err = cmd.RunE(cmd, nil) })
	return err
}

func TestCalendarCreate_RecurringLocalEvent(t *testing.T) {
	loc := chicago(t)
	fixNow(t, time.Date(2026, 12, 26, 15, 0, 0, 0, loc))
	s := newEventServer(t)
	err := runEventCmd(t, calendarCreateCmd, map[string]string{
		subTitle: "Soccer practice", flagStart: "tue 17:30", flagDuration: "1h",
		flagRepeat: "weekly", flagOn: "tue,thu", flagUntil: "2027-05-31",
		"location": "Field 3", "description": "Bring shin guards",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"starts_at":   "2026-12-29T17:30:00-06:00",
		"ends_at":     "2026-12-29T18:30:00-06:00",
		"timezone":    "America/Chicago",
		"location":    "Field 3",
		"description": "Bring shin guards",
	}
	for k, v := range want {
		if s.body[k] != v {
			t.Errorf("%s = %v, want %v", k, s.body[k], v)
		}
	}
	rrule, _ := s.body["rrule"].([]any)
	if len(rrule) != 1 || rrule[0] != "RRULE:FREQ=WEEKLY;BYDAY=TU,TH;UNTIL=20270601T045959Z" {
		t.Errorf("rrule = %v", s.body["rrule"])
	}
	if s.frameCalls != 1 {
		t.Errorf("frame lookups = %d, want 1", s.frameCalls)
	}
}

func TestCalendarCreate_SummerOffset(t *testing.T) {
	loc := chicago(t)
	fixNow(t, time.Date(2026, 7, 1, 8, 0, 0, 0, loc))
	s := newEventServer(t)
	if err := runEventCmd(t, calendarCreateCmd, map[string]string{subTitle: "Swim", flagStart: "17:30"}); err != nil {
		t.Fatal(err)
	}
	if s.body["starts_at"] != "2026-07-01T17:30:00-05:00" {
		t.Errorf("starts_at = %v, want the -05:00 summer offset", s.body["starts_at"])
	}
}

func TestCalendarCreate_AllDayRange(t *testing.T) {
	loc := chicago(t)
	fixNow(t, time.Date(2026, 12, 26, 15, 0, 0, 0, loc))
	s := newEventServer(t)
	err := runEventCmd(t, calendarCreateCmd, map[string]string{
		subTitle: "Grandma visits", flagStart: "fri", flagEnd: "sun", "all-day": "true",
		flagRepeat: "yearly", flagCount: "3",
	})
	if err != nil {
		t.Fatal(err)
	}
	if s.body["starts_at"] != "2027-01-01" || s.body["ends_at"] != "2027-01-03" || s.body["all_day"] != true {
		t.Errorf("all-day body = %v", s.body)
	}
	if r, _ := s.body["rrule"].([]any); len(r) != 1 || r[0] != "RRULE:FREQ=YEARLY;COUNT=3" {
		t.Errorf("rrule = %v", s.body["rrule"])
	}
}

func TestCalendarCreate_TimezoneFlagSkipsFrameLookup(t *testing.T) {
	fixNow(t, time.Date(2026, 12, 26, 15, 0, 0, 0, time.UTC))
	s := newEventServer(t)
	err := runEventCmd(t, calendarCreateCmd, map[string]string{
		subTitle: "Call", flagStart: "2026-12-29 09:00", flagEnd: "10:00", flagTimezone: "Europe/Berlin",
	})
	if err != nil {
		t.Fatal(err)
	}
	if s.body["starts_at"] != "2026-12-29T09:00:00+01:00" || s.body["ends_at"] != "2026-12-29T10:00:00+01:00" || s.body["timezone"] != "Europe/Berlin" {
		t.Errorf("body = %v", s.body)
	}
	if s.frameCalls != 0 {
		t.Errorf("frame lookups = %d, want 0 with --timezone", s.frameCalls)
	}
}

func TestCalendarCreate_StartAtUnchanged(t *testing.T) {
	s := newEventServer(t)
	if err := runEventCmd(t, calendarCreateCmd, map[string]string{subTitle: "Old", "start-at": "2026-06-05T09:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	if s.body["starts_at"] != "2026-06-05T09:00:00Z" || s.body["timezone"] != nil || s.body["rrule"] != nil {
		t.Errorf("--start-at should pass through alone, body = %v", s.body)
	}
	if s.frameCalls != 0 {
		t.Errorf("frame lookups = %d, want 0", s.frameCalls)
	}
}

func TestCalendarCreate_RRulePassthrough(t *testing.T) {
	s := newEventServer(t)
	if err := runEventCmd(t, calendarCreateCmd, map[string]string{subTitle: "Club", "start-at": "2026-06-06T09:00:00Z", flagRRule: "FREQ=MONTHLY;BYDAY=1SA"}); err != nil {
		t.Fatal(err)
	}
	if r, _ := s.body["rrule"].([]any); len(r) != 1 || r[0] != "RRULE:FREQ=MONTHLY;BYDAY=1SA" {
		t.Errorf("rrule = %v", s.body["rrule"])
	}
}

// TestCalendarEventFlagErrors checks that bad combinations fail before any
// write.
func TestCalendarEventFlagErrors(t *testing.T) {
	cases := []struct {
		name    string
		cmd     *cobra.Command
		flags   map[string]string
		wantErr string
	}{
		{"end before start", calendarCreateCmd, map[string]string{subTitle: "X", flagStart: "2026-12-29 10:00", flagEnd: "09:00"}, "before the start"},
		{"end and duration", calendarCreateCmd, map[string]string{subTitle: "X", flagStart: "17:00", flagEnd: "18:00", flagDuration: "1h"}, "none of the others can be"},
		{"start and start-at", calendarCreateCmd, map[string]string{subTitle: "X", flagStart: "17:00", "start-at": "2026-06-05T09:00:00Z"}, "none of the others can be"},
		{"until and count", calendarCreateCmd, map[string]string{subTitle: "X", flagStart: "17:00", flagRepeat: "daily", flagUntil: "2027-01-01", flagCount: "3"}, "none of the others can be"},
		{"rrule and repeat", calendarCreateCmd, map[string]string{subTitle: "X", flagStart: "17:00", flagRepeat: "daily", flagRRule: "FREQ=DAILY"}, "none of the others can be"},
		{"date without time", calendarCreateCmd, map[string]string{subTitle: "X", flagStart: "fri"}, "has no time"},
		{"duration on all-day", calendarCreateCmd, map[string]string{subTitle: "X", flagStart: "fri", "all-day": "true", flagDuration: "1h"}, "all-day"},
		{"duration without start", calendarUpdateCmd, map[string]string{"event-id": "1", flagDuration: "1h"}, "needs --start"},
		{"negative duration", calendarCreateCmd, map[string]string{subTitle: "X", flagStart: "17:00", flagDuration: "-1h"}, "positive"},
		{"until without repeat", calendarUpdateCmd, map[string]string{"event-id": "1", flagUntil: "2027-01-01"}, "--until needs --repeat"},
		{"on with monthly", calendarCreateCmd, map[string]string{subTitle: "X", flagStart: "17:00", flagRepeat: "monthly", flagOn: "mon"}, "weekly"},
		{"bad repeat", calendarCreateCmd, map[string]string{subTitle: "X", flagStart: "17:00", flagRepeat: "hourly"}, "invalid frequency"},
		{"zero count", calendarCreateCmd, map[string]string{subTitle: "X", flagStart: "17:00", flagRepeat: "daily", flagCount: "0"}, "--count must be positive"},
		{"every on none", calendarUpdateCmd, map[string]string{"event-id": "1", flagRepeat: "none", flagEvery: "2"}, "doesn't apply"},
		{"bad timezone", calendarCreateCmd, map[string]string{subTitle: "X", flagStart: "17:00", flagTimezone: "Mars/Olympus"}, "invalid timezone"},
		{"occurrence ID", calendarUpdateCmd, map[string]string{"event-id": "98765-1767051000", "location": "Field 5"}, "use the series ID 98765"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fixNow(t, time.Date(2026, 12, 26, 15, 0, 0, 0, time.UTC))
			s := newEventServer(t)
			err := runEventCmd(t, tc.cmd, tc.flags)
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("want error containing %q, got %v", tc.wantErr, err)
			}
			if s.writes != 0 {
				t.Errorf("%d writes were sent despite the error", s.writes)
			}
		})
	}
}

func TestCalendarUpdate_LocationAndStopRepeating(t *testing.T) {
	s := newEventServer(t)
	if err := runEventCmd(t, calendarUpdateCmd, map[string]string{"event-id": "98765", "location": "Field 5", flagRepeat: "none"}); err != nil {
		t.Fatal(err)
	}
	if s.lastRequest != "PUT /frames/test-frame/calendar_events/98765" {
		t.Errorf("request = %q", s.lastRequest)
	}
	if s.body["location"] != "Field 5" {
		t.Errorf("location = %v", s.body["location"])
	}
	if r, ok := s.body["rrule"].([]any); !ok || len(r) != 0 {
		t.Errorf("--repeat none should send rrule: [], got %v", s.body["rrule"])
	}
	if _, ok := s.body["starts_at"]; ok || s.frameCalls != 0 {
		t.Errorf("an update of details only should not touch times or look up the frame: %v, %d", s.body, s.frameCalls)
	}
}

func TestCalendarCreate_DryRunSendsNothing(t *testing.T) {
	loc := chicago(t)
	fixNow(t, time.Date(2026, 12, 26, 15, 0, 0, 0, loc))
	s := newEventServer(t)
	setFlag(t, calendarCreateCmd, "dry-run", "true")
	for name, v := range map[string]string{subTitle: "Soccer", flagStart: "tue 17:30", flagDuration: "1h", flagOn: "tue"} {
		setFlag(t, calendarCreateCmd, name, v)
	}
	out := captureStdout(func() {
		if err := calendarCreateCmd.RunE(calendarCreateCmd, nil); err != nil {
			t.Error(err)
		}
	})
	if s.writes != 0 {
		t.Errorf("dry run sent %d writes", s.writes)
	}
	for _, want := range []string{"Dry run: would create calendar event", `"starts_at": "2026-12-29T17:30:00-06:00"`, `"RRULE:FREQ=WEEKLY;BYDAY=TU"`} {
		if !strings.Contains(out, want) {
			t.Errorf("dry run output missing %q:\n%s", want, out)
		}
	}
}

func TestCalendarCreate_AllDayUntilIsADate(t *testing.T) {
	fixNow(t, time.Date(2026, 12, 26, 15, 0, 0, 0, time.UTC))
	s := newEventServer(t)
	err := runEventCmd(t, calendarCreateCmd, map[string]string{
		subTitle: "Bin day", flagStart: "2027-01-04", "all-day": "true", flagOn: "mon", flagEvery: "2", flagUntil: "2027-06-28",
	})
	if err != nil {
		t.Fatal(err)
	}
	if r, _ := s.body["rrule"].([]any); len(r) != 1 || r[0] != "RRULE:FREQ=WEEKLY;INTERVAL=2;BYDAY=MO;UNTIL=20270628" {
		t.Errorf("rrule = %v", s.body["rrule"])
	}
}

// A frame without a timezone falls back to the local zone and sends none.
func TestCalendarCreate_FrameWithoutTimezone(t *testing.T) {
	fixNow(t, time.Date(2026, 12, 26, 15, 0, 0, 0, time.Local))
	s := newEventServer(t)
	s.frameZone = ""
	if err := runEventCmd(t, calendarCreateCmd, map[string]string{subTitle: "X", flagStart: "2026-12-29 09:00"}); err != nil {
		t.Fatal(err)
	}
	want := time.Date(2026, 12, 29, 9, 0, 0, 0, time.Local).Format(time.RFC3339)
	if s.body["starts_at"] != want || s.body["timezone"] != nil {
		t.Errorf("starts_at = %v (want %s), timezone = %v (want none)", s.body["starts_at"], want, s.body["timezone"])
	}
}
