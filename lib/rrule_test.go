package lib

import (
	"strings"
	"testing"
	"time"
)

func TestBuildRRule(t *testing.T) {
	chicago, err := time.LoadLocation("America/Chicago")
	if err != nil {
		t.Skip("tzdata unavailable")
	}
	until := time.Date(2027, 5, 31, 23, 59, 59, 0, chicago)
	cases := []struct {
		name    string
		spec    RecurrenceSpec
		want    string
		wantErr string
	}{
		{"daily", RecurrenceSpec{Freq: "daily"}, "RRULE:FREQ=DAILY", ""},
		{"interval", RecurrenceSpec{Freq: "Weekly", Interval: 2}, "RRULE:FREQ=WEEKLY;INTERVAL=2", ""},
		{"interval 1 omitted", RecurrenceSpec{Freq: "monthly", Interval: 1}, "RRULE:FREQ=MONTHLY", ""},
		{"days imply weekly, sorted", RecurrenceSpec{Days: []string{"thu", "tue"}}, "RRULE:FREQ=WEEKLY;BYDAY=TU,TH", ""},
		{"day groups, Sunday first like the app", RecurrenceSpec{Freq: "weekly", Days: []string{"weekends", "fri"}}, "RRULE:FREQ=WEEKLY;BYDAY=SU,FR,SA", ""},
		{"until in UTC", RecurrenceSpec{Freq: "weekly", Days: []string{"tue"}, Until: until}, "RRULE:FREQ=WEEKLY;BYDAY=TU;UNTIL=20270601T045959Z", ""},
		{"until as date", RecurrenceSpec{Freq: "yearly", Until: time.Date(2030, 1, 2, 0, 0, 0, 0, time.UTC), UntilDate: true}, "RRULE:FREQ=YEARLY;UNTIL=20300102", ""},
		{"count", RecurrenceSpec{Freq: "daily", Count: 10}, "RRULE:FREQ=DAILY;COUNT=10", ""},
		{"count and until", RecurrenceSpec{Freq: "daily", Count: 3, Until: until}, "", "not both"},
		{"bad freq", RecurrenceSpec{Freq: "hourly"}, "", "invalid frequency"},
		{"no freq", RecurrenceSpec{}, "", "invalid frequency"},
		{"days on monthly", RecurrenceSpec{Freq: "monthly", Days: []string{"mon"}}, "", "only apply to a weekly"},
		{"bad day", RecurrenceSpec{Freq: "weekly", Days: []string{"funday"}}, "", "invalid recurrence day"},
		{"negative", RecurrenceSpec{Freq: "daily", Interval: -1}, "", "negative"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := BuildRRule(tc.spec)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("BuildRRule error = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Errorf("BuildRRule = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}
