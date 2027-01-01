package cmd

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/spf13/cobra"
)

// TestDateMaxIncludesLastDay checks that commands covering a fixed number of
// days send the day after the last one as date_max, which the API excludes.
func TestDateMaxIncludesLastDay(t *testing.T) {
	const (
		events   = "/calendar_events"
		sittings = "/meals/sittings"
	)
	run := func(c *cobra.Command) func(*testing.T) {
		return func(t *testing.T) {
			if err := c.RunE(c, nil); err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		}
	}

	tests := []struct {
		name  string
		setup func(*testing.T)
		run   func(*testing.T)
		// days is how many days each request covers, by path suffix. 0 means
		// from today through this week's Sunday.
		days map[string]int
	}{
		{
			name:  "calendar week",
			setup: func(t *testing.T) { setFlag(t, calendarWeekCmd, subDate, "2026-12-17") },
			run:   run(calendarWeekCmd),
			days:  map[string]int{events: 7},
		},
		{
			name:  "calendar day",
			setup: func(t *testing.T) { setFlag(t, calendarDayCmd, subDate, "2026-12-31") },
			run:   run(calendarDayCmd),
			days:  map[string]int{events: 1},
		},
		{
			name:  "calendar schedule",
			setup: func(t *testing.T) { setFlag(t, calendarScheduleCmd, subDate, "2026-12-20") },
			run:   run(calendarScheduleCmd),
			days:  map[string]int{events: 3},
		},
		{
			name: "analytics",
			setup: func(t *testing.T) {
				setFlag(t, analyticsCmd, "start-date", "2026-12-01")
				setFlag(t, analyticsCmd, "end-date", "2026-12-07")
			},
			run:  run(analyticsCmd),
			days: map[string]int{events: 7},
		},
		{name: "home", run: run(homeCmd), days: map[string]int{events: 7, sittings: 7}},
		{name: "status", run: run(statusCmd), days: map[string]int{events: 1, sittings: 1}},
		{
			name: "watch",
			run: func(t *testing.T) {
				client, err := getClient()
				if err != nil {
					t.Fatalf("getting client: %v", err)
				}
				pollCalendar(context.Background(), client, &watchState{}, time.Now(), "12:00:00")
				pollMealSittings(context.Background(), client, &watchState{}, time.Now(), "12:00:00")
			},
			days: map[string]int{events: 1, sittings: 0},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			got := map[string][2]string{}
			handler := statusMockHandler()
			newCmdTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				for suffix := range tc.days {
					if strings.HasSuffix(r.URL.Path, suffix) {
						mu.Lock()
						got[suffix] = [2]string{r.URL.Query().Get("date_min"), r.URL.Query().Get("date_max")}
						mu.Unlock()
					}
				}
				if strings.HasSuffix(r.URL.Path, "/rewards") {
					fmt.Fprint(w, `{"data":[]}`)
					return
				}
				handler(w, r)
			}))
			if tc.setup != nil {
				tc.setup(t)
			}
			captureStdout(func() { tc.run(t) })

			for suffix, days := range tc.days {
				bounds, ok := got[suffix]
				if !ok {
					t.Errorf("%s: no request", suffix)
					continue
				}
				want := addDays(bounds[0], days)
				if days == 0 {
					monday, err := weekStart(bounds[0])
					if err != nil {
						t.Fatalf("week of %q: %v", bounds[0], err)
					}
					want = addDays(monday.Format("2006-01-02"), 7)
				}
				if bounds[0] == "" || bounds[1] != want {
					t.Errorf("%s: date_min=%q date_max=%q, want date_max=%q", suffix, bounds[0], bounds[1], want)
				}
			}
		})
	}
}
