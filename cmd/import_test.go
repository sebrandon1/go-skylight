package cmd

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sebrandon1/go-skylight/lib"
)

// importTestToday is the import day for chore tests; export rows are dated
// around it the way a 90-day export window would date them.
const importTestToday = "2026-10-01"

// newImportTestClient builds a mock client that serves canned success
// responses for every Create*/AddListItem endpoint import.go calls, except
// for the paths listed in failPaths, which return a 500.
func newImportTestClient(t *testing.T, failPaths map[string]bool) *lib.Client {
	t.Helper()

	responses := map[string]string{
		"/rewards":         `{"data":[{"id":"r1","attributes":{"name":"Reward","point_value":5}}]}`,
		"/chores":          `{"data":{"id":"c1","attributes":{"summary":"Chore"}}}`,
		"/lists":           `{"data":{"id":"l1","type":"list","attributes":{"label":"List","color":"#2178AF","kind":"to_do"}}}`,
		"/list_items":      `{"data":{"id":"i1","type":"list_item","attributes":{"label":"Item","status":"pending","position":0}}}`,
		"/meals/recipes":   `{"data":{"id":"rc1","type":"meal_recipe","attributes":{"summary":"Recipe","description":""}}}`,
		"/meals/sittings":  `{"data":[{"id":"s1","type":"meal_sitting","attributes":{"summary":"dinner"}}]}`,
		"/calendar_events": `{"data":{"id":"e1","type":"calendar_event","attributes":{"summary":"Event","starts_at":"","ends_at":"","all_day":false},"relationships":{"categories":{"data":[]}}}}`,
	}

	return newMockClient(t, func(w http.ResponseWriter, r *http.Request) {
		for suffix, fail := range failPaths {
			if fail && strings.HasSuffix(r.URL.Path, suffix) {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
		}
		for suffix, body := range responses {
			if strings.HasSuffix(r.URL.Path, suffix) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(body))
				return
			}
		}
		t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
	})
}

func TestParallelImport_PanicRecovery(t *testing.T) {
	total, failed := parallelImport([]string{"item"}, func(string) (int, int) {
		panic("simulated goroutine panic")
	})
	if total != 0 || failed != 1 {
		t.Errorf("got total=%d failed=%d, want total=0 failed=1", total, failed)
	}
}

func TestParallelImport_MixedPanicAndSuccess(t *testing.T) {
	items := []string{"ok1", "panic", "ok2"}
	total, failed := parallelImport(items, func(s string) (int, int) {
		if s == "panic" {
			panic("simulated goroutine panic")
		}
		return 1, 0
	})
	// Panicked items contribute (0,1) — not (1,1) — since they never counted
	// the attempt. So 2 successful items give total=2; 1 panic gives failed=1.
	if total != 2 || failed != 1 {
		t.Errorf("got total=%d failed=%d, want total=2 failed=1", total, failed)
	}
}

func TestImportRewards(t *testing.T) {
	t.Run("all succeed", func(t *testing.T) {
		client := newImportTestClient(t, nil)
		total, failed := importRewards(context.Background(), client, []lib.Reward{{Title: "A", CategoryID: "1"}, {Title: "B", CategoryID: "1"}}, nil)
		if total != 2 || failed != 0 {
			t.Errorf("got total=%d failed=%d, want total=2 failed=0", total, failed)
		}
	})

	t.Run("partial failure", func(t *testing.T) {
		client := newImportTestClient(t, map[string]bool{"/rewards": true})
		total, failed := importRewards(context.Background(), client, []lib.Reward{{Title: "A", CategoryID: "1"}}, nil)
		if total != 1 || failed != 1 {
			t.Errorf("got total=%d failed=%d, want total=1 failed=1", total, failed)
		}
	})
}

func TestImportRewards_RequestBodies(t *testing.T) {
	var mu sync.Mutex
	bodies := map[string]string{}
	client := newMockClient(t, func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
		}
		var body lib.RewardData
		if err := json.Unmarshal(raw, &body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		mu.Lock()
		bodies[body.Title] = string(raw)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"data":[{"id":"r1","attributes":{"name":"x"}}]}`)
	})
	rewards := []lib.Reward{
		{ID: "1", Title: "Movie night", Points: 20, EmojiIcon: "🎬", Description: "Pick the film", CategoryID: "12", RespawnOnRedemption: true},
		{ID: "2", Title: "Pizza", Points: 50, CategoryID: "13"},
		{ID: "4", Title: "No owner", Points: 5},
		{ID: "5", Title: "Bad owner", Points: 5, CategoryID: "cat1"},
	}

	var total, failed int
	stderr := captureStderr(func() {
		total, failed = importRewards(context.Background(), client, rewards, nil)
	})

	if total != 4 || failed != 2 {
		t.Fatalf("got total=%d failed=%d, want total=4 failed=2", total, failed)
	}
	wantBodies := map[string]string{
		"Movie night": `{"name":"Movie night","point_value":20,"emoji_icon":"🎬","description":"Pick the film","respawn_on_redemption":true,"category_ids":[12]}`,
		"Pizza":       `{"name":"Pizza","point_value":50,"respawn_on_redemption":false,"category_ids":[13]}`,
	}
	if len(bodies) != len(wantBodies) {
		t.Errorf("got %d request bodies, want %d: %v", len(bodies), len(wantBodies), bodies)
	}
	for title, wantJSON := range wantBodies {
		rawGot, ok := bodies[title]
		if !ok {
			t.Errorf("missing request body for reward %q", title)
			continue
		}
		var got, want map[string]any
		_ = json.Unmarshal([]byte(rawGot), &got)
		_ = json.Unmarshal([]byte(wantJSON), &want)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("body for %q:\n got  %s\n want %s", title, rawGot, wantJSON)
		}
	}
	wantStderr := map[string]string{
		`"No owner"`:  "no category in export",
		`"Bad owner"`: "is not a number",
	}
	for title, wantMsg := range wantStderr {
		if !strings.Contains(stderr, title) {
			t.Errorf("expected %s in stderr, got: %s", title, stderr)
		}
		if !strings.Contains(stderr, wantMsg) {
			t.Errorf("expected %q in stderr for %s, got: %s", wantMsg, title, stderr)
		}
	}

	out := captureStdout(func() {
		runImportDryRun(ExportData{Rewards: rewards}, map[string]bool{exportResourceRewards: true}, importTestToday)
	})
	if want := fmt.Sprintf("rewards    %d items", total); !strings.Contains(out, want) {
		t.Errorf("expected the dry run to count the %d creates, got: %s", total, out)
	}
}

func TestImportChores(t *testing.T) {
	t.Run("all succeed", func(t *testing.T) {
		client := newImportTestClient(t, nil)
		total, failed := importChores(context.Background(), client, []lib.Chore{{Title: "Walk dog"}, {Title: "Dishes"}}, importTestToday, nil)
		if total != 2 || failed != 0 {
			t.Errorf("got total=%d failed=%d, want total=2 failed=0", total, failed)
		}
	})

	t.Run("failure counted", func(t *testing.T) {
		client := newImportTestClient(t, map[string]bool{"/chores": true})
		total, failed := importChores(context.Background(), client, []lib.Chore{{Title: "Walk dog"}}, importTestToday, nil)
		if total != 1 || failed != 1 {
			t.Errorf("got total=%d failed=%d, want total=1 failed=1", total, failed)
		}
	})

	// A routine is a chore, so ListChores and ListRoutines both return it at
	// export time -- importChores must skip routine chores so importRoutines
	// (which handles them separately) doesn't end up creating each routine
	// twice: once as a plain chore, once as a proper routine.
	t.Run("skips routine chores", func(t *testing.T) {
		client := newImportTestClient(t, nil)
		total, failed := importChores(context.Background(), client, []lib.Chore{
			{Title: "Walk dog"},
			{Title: "Make bed", Routine: true},
		}, importTestToday, nil)
		if total != 1 || failed != 0 {
			t.Errorf("got total=%d failed=%d, want total=1 failed=0 (routine chore skipped)", total, failed)
		}
	})

	// A skipped routine chore is invisible in total/failed by design (it's
	// not this function's job to import it), but that means it can vanish
	// silently if the caller didn't also request the "routines" resource --
	// warn on stderr so the skip is at least visible.
	t.Run("warns on stderr when skipping a routine chore", func(t *testing.T) {
		client := newImportTestClient(t, nil)
		stderr := captureStderr(func() {
			importChores(context.Background(), client, []lib.Chore{{Title: "Make bed", Routine: true}}, importTestToday, nil)
		})
		if !strings.Contains(stderr, "Make bed") {
			t.Errorf("expected warning naming the skipped routine chore, got: %s", stderr)
		}
	})
}

func TestChoresToImport(t *testing.T) {
	weekly := []string{"RRULE:FREQ=WEEKLY;INTERVAL=1;BYDAY=TH"}
	tests := []struct {
		name         string
		chores       []lib.Chore
		want         []lib.ChoreData
		wantRoutines []string
	}{
		{
			name: "occurrences of a series become one chore starting on its first occurrence from today",
			chores: []lib.Chore{
				{ID: "100-2026-09-24", Title: "Bins", Description: "Front and back", Status: "complete", DueDate: "2026-09-24", Points: 2, AssigneeID: "cat1", Recurring: true, RecurrenceSet: weekly, StartTime: "18:00", EmojiIcon: "🗑️"},
				{ID: "100-2026-10-08", Title: "Bins", Description: "Front and back", Status: "pending", DueDate: "2026-10-08", Points: 2, AssigneeID: "cat1", Recurring: true, RecurrenceSet: weekly, StartTime: "18:00", EmojiIcon: "🗑️"},
				{ID: "100-2026-10-01", Title: "Bins", Description: "Front and back", Status: "pending", DueDate: "2026-10-01", Points: 2, AssigneeID: "cat1", Recurring: true, RecurrenceSet: weekly, StartTime: "18:00", EmojiIcon: "🗑️"},
			},
			want: []lib.ChoreData{{Title: "Bins", Description: "Front and back", DueDate: "2026-10-01", Points: 2, AssigneeID: "cat1", RecurrenceSet: weekly, StartTime: "18:00", EmojiIcon: "🗑️"}},
		},
		{
			name: "series skips an occurrence from today that is already done",
			chores: []lib.Chore{
				{ID: "150-2026-10-01", Title: "Wash car", Status: "complete", DueDate: "2026-10-01", RecurrenceSet: weekly},
				{ID: "150-2026-10-08", Title: "Wash car", Status: "pending", DueDate: "2026-10-08", RecurrenceSet: weekly},
			},
			want: []lib.ChoreData{{Title: "Wash car", DueDate: "2026-10-08", RecurrenceSet: weekly}},
		},
		{
			name: "every-other-week series starts on a real occurrence, keeping its phase",
			chores: []lib.Chore{
				{ID: "200-2026-09-21", Title: "Mow lawn", Status: "complete", DueDate: "2026-09-21", RecurrenceSet: []string{"RRULE:FREQ=WEEKLY;INTERVAL=2;BYDAY=MO"}},
				{ID: "200-2026-10-05", Title: "Mow lawn", Status: "pending", DueDate: "2026-10-05", RecurrenceSet: []string{"RRULE:FREQ=WEEKLY;INTERVAL=2;BYDAY=MO"}},
				{ID: "200-2026-10-19", Title: "Mow lawn", Status: "pending", DueDate: "2026-10-19", RecurrenceSet: []string{"RRULE:FREQ=WEEKLY;INTERVAL=2;BYDAY=MO"}},
			},
			want: []lib.ChoreData{{Title: "Mow lawn", DueDate: "2026-10-05", RecurrenceSet: []string{"RRULE:FREQ=WEEKLY;INTERVAL=2;BYDAY=MO"}}},
		},
		{
			name: "series with no occurrence from today starts on its latest one",
			chores: []lib.Chore{
				{ID: "300-2026-06-10", Title: "Clean gutters", Status: "complete", DueDate: "2026-06-10", RecurrenceSet: []string{"RRULE:FREQ=MONTHLY;INTERVAL=3"}},
				{ID: "300-2026-09-10", Title: "Clean gutters", Status: "pending", DueDate: "2026-09-10", RecurrenceSet: []string{"RRULE:FREQ=MONTHLY;INTERVAL=3"}},
			},
			want: []lib.ChoreData{{Title: "Clean gutters", DueDate: "2026-09-10", RecurrenceSet: []string{"RRULE:FREQ=MONTHLY;INTERVAL=3"}}},
		},
		{
			name: "series whose UNTIL is before today is skipped",
			chores: []lib.Chore{
				{ID: "400-2026-09-30", Title: "Old schedule", Status: "complete", DueDate: "2026-09-30", RecurrenceSet: []string{"RRULE:FREQ=DAILY;INTERVAL=1;UNTIL=20260930"}},
			},
		},
		{
			name: "series whose UNTIL timestamp is before today is skipped",
			chores: []lib.Chore{
				{ID: "410-2026-09-30", Title: "Old schedule", Status: "complete", DueDate: "2026-09-30", RecurrenceSet: []string{"RRULE:FREQ=DAILY;INTERVAL=1;UNTIL=20260930T235959Z"}},
			},
		},
		{
			name: "UNTIL date on today is kept and sent as recurring_until",
			chores: []lib.Chore{
				{ID: "500-2026-10-01", Title: "Water seedlings", Status: "pending", DueDate: "2026-10-01", RecurrenceSet: []string{"RRULE:FREQ=DAILY;INTERVAL=1;UNTIL=20261001"}},
			},
			want: []lib.ChoreData{{Title: "Water seedlings", DueDate: "2026-10-01", RecurringUntil: "2026-10-01", RecurrenceSet: []string{"RRULE:FREQ=DAILY;INTERVAL=1;UNTIL=20261001"}}},
		},
		{
			name: "UNTIL timestamp is sent as its date",
			chores: []lib.Chore{
				{ID: "510-2026-10-02", Title: "Swim lesson bag", Status: "pending", DueDate: "2026-10-02", RecurrenceSet: []string{"RRULE:FREQ=WEEKLY;BYDAY=FR;UNTIL=20261030T125959Z"}},
			},
			want: []lib.ChoreData{{Title: "Swim lesson bag", DueDate: "2026-10-02", RecurringUntil: "2026-10-30", RecurrenceSet: []string{"RRULE:FREQ=WEEKLY;BYDAY=FR;UNTIL=20261030T125959Z"}}},
		},
		{
			name: "recurring rows without an ID are separate series",
			chores: []lib.Chore{
				{Title: "Mow lawn", Status: "pending", DueDate: "2026-10-05", RecurrenceSet: []string{"RRULE:FREQ=WEEKLY;BYDAY=MO"}},
				{Title: "Water seedlings", Status: "pending", DueDate: "2026-10-02", RecurrenceSet: []string{"RRULE:FREQ=DAILY"}},
			},
			want: []lib.ChoreData{
				{Title: "Mow lawn", DueDate: "2026-10-05", RecurrenceSet: []string{"RRULE:FREQ=WEEKLY;BYDAY=MO"}},
				{Title: "Water seedlings", DueDate: "2026-10-02", RecurrenceSet: []string{"RRULE:FREQ=DAILY"}},
			},
		},
		{
			name: "EXDATE lines are sent unchanged",
			chores: []lib.Chore{
				{ID: "600-2026-10-03", Title: "Vacuum", Status: "pending", DueDate: "2026-10-03", RecurrenceSet: []string{"RRULE:FREQ=WEEKLY;BYDAY=SA", "EXDATE;VALUE=DATE:20261010"}},
				{ID: "600-2026-10-17", Title: "Vacuum", Status: "pending", DueDate: "2026-10-17", RecurrenceSet: []string{"RRULE:FREQ=WEEKLY;BYDAY=SA", "EXDATE;VALUE=DATE:20261010"}},
			},
			want: []lib.ChoreData{{Title: "Vacuum", DueDate: "2026-10-03", RecurrenceSet: []string{"RRULE:FREQ=WEEKLY;BYDAY=SA", "EXDATE;VALUE=DATE:20261010"}}},
		},
		{
			name: "one-off chores are created unless complete or skipped",
			chores: []lib.Chore{
				{ID: "700", Title: "Fix bike", Status: "pending", DueDate: "2026-10-03", AssigneeID: "cat2"},
				{ID: "701", Title: "Return library books", Status: "complete", DueDate: "2026-09-20"},
				{ID: "702", Title: "Wash car", Status: "skipped", DueDate: "2026-09-27"},
			},
			want: []lib.ChoreData{{Title: "Fix bike", DueDate: "2026-10-03", AssigneeID: "cat2"}},
		},
		{
			name: "repeat-after-completion chore is created once from its open row",
			chores: []lib.Chore{
				{ID: "800", Title: "Water plants", Status: "pending", AssigneeID: "cat1", RenewalUnit: "day", RenewalInterval: 1},
				{ID: "800-2026-09-28", Title: "Water plants", Status: "complete", DueDate: "2026-09-28", AssigneeID: "cat1", RenewalUnit: "day", RenewalInterval: 1},
				{ID: "810-2026-09-20", Title: "Sweep deck", Status: "complete", DueDate: "2026-09-20", UpForGrabs: true, RenewalUnit: "week", RenewalInterval: 2},
				{ID: "810", Title: "Sweep deck", Status: "pending", UpForGrabs: true, RenewalUnit: "week", RenewalInterval: 2},
			},
			want: []lib.ChoreData{
				{Title: "Water plants", AssigneeID: "cat1", RenewalUnit: "day", RenewalInterval: 1},
				{Title: "Sweep deck", UpForGrabs: true, RenewalUnit: "week", RenewalInterval: 2},
			},
		},
		{
			name: "completed repeat-after-completion chore is created once from its next dated row",
			chores: []lib.Chore{
				{ID: "820-2026-09-27", Title: "Change towels", Status: "complete", DueDate: "2026-09-27", AssigneeID: "cat1", RenewalUnit: "day", RenewalInterval: 3},
				{ID: "820-2026-09-30", Title: "Change towels", Status: "complete", DueDate: "2026-09-30", AssigneeID: "cat1", RenewalUnit: "day", RenewalInterval: 3},
				{ID: "820-2026-10-03", Title: "Change towels", Status: "pending", DueDate: "2026-10-03", AssigneeID: "cat1", RenewalUnit: "day", RenewalInterval: 3},
			},
			want: []lib.ChoreData{{Title: "Change towels", DueDate: "2026-10-03", AssigneeID: "cat1", RenewalUnit: "day", RenewalInterval: 3}},
		},
		{
			name: "deleted repeat-after-completion chore leaves only history and is not created",
			chores: []lib.Chore{
				{ID: "830-2026-09-25", Title: "Clean fish tank", Status: "complete", DueDate: "2026-09-25", RenewalUnit: "week", RenewalInterval: 1},
				{ID: "830-2026-09-29", Title: "Clean fish tank", Status: "complete", DueDate: "2026-09-29", RenewalUnit: "week", RenewalInterval: 1},
			},
		},
		{
			name: "routine rows are skipped and reported once per series",
			chores: []lib.Chore{
				{ID: "900-2026-10-01-0600", Title: "Feed goldfish", Status: "pending", DueDate: "2026-10-01", Routine: true, RecurrenceSet: []string{"RRULE:FREQ=DAILY;INTERVAL=1;BYHOUR=6"}},
				{ID: "900-2026-10-02-0600", Title: "Feed goldfish", Status: "pending", DueDate: "2026-10-02", Routine: true, RecurrenceSet: []string{"RRULE:FREQ=DAILY;INTERVAL=1;BYHOUR=6"}},
			},
			wantRoutines: []string{"Feed goldfish"},
		},
		{
			name: "up-for-grabs series keeps the flag",
			chores: []lib.Chore{
				{ID: "1000-2026-10-07", Title: "Pack lunches", Status: "pending", DueDate: "2026-10-07", UpForGrabs: true, RecurrenceSet: []string{"RRULE:FREQ=WEEKLY;BYDAY=WE"}},
			},
			want: []lib.ChoreData{{Title: "Pack lunches", DueDate: "2026-10-07", UpForGrabs: true, RecurrenceSet: []string{"RRULE:FREQ=WEEKLY;BYDAY=WE"}}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, routines := choresToImport(tc.chores, importTestToday)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("creates:\n got %+v\nwant %+v", got, tc.want)
			}
			if !reflect.DeepEqual(routines, tc.wantRoutines) {
				t.Errorf("routines: got %v, want %v", routines, tc.wantRoutines)
			}
		})
	}
}

// mixedExportChores is a chores export in the shape `skylight export` writes:
// one row per occurrence, routines included.
func mixedExportChores() []lib.Chore {
	bins := []string{"RRULE:FREQ=WEEKLY;INTERVAL=1;BYDAY=TH;UNTIL=20261231", "EXDATE;VALUE=DATE:20261015"}
	lunches := []string{"RRULE:FREQ=WEEKLY;BYDAY=WE"}
	goldfish := []string{"RRULE:FREQ=DAILY;INTERVAL=1;BYHOUR=6"}
	return []lib.Chore{
		{ID: "100-2026-09-24", Title: "Bins", Status: "complete", DueDate: "2026-09-24", AssigneeID: "cat1", Recurring: true, RecurrenceSet: bins, StartTime: "18:00", EmojiIcon: "🗑️"},
		{ID: "100-2026-10-01", Title: "Bins", Status: "pending", DueDate: "2026-10-01", AssigneeID: "cat1", Recurring: true, RecurrenceSet: bins, StartTime: "18:00", EmojiIcon: "🗑️"},
		{ID: "100-2026-10-08", Title: "Bins", Status: "pending", DueDate: "2026-10-08", AssigneeID: "cat1", Recurring: true, RecurrenceSet: bins, StartTime: "18:00", EmojiIcon: "🗑️"},
		{ID: "400-2026-09-30", Title: "Old schedule", Status: "complete", DueDate: "2026-09-30", AssigneeID: "cat1", Recurring: true, RecurrenceSet: []string{"RRULE:FREQ=DAILY;INTERVAL=1;UNTIL=20260930"}},
		{ID: "700", Title: "Fix bike", Description: "Back tire", Status: "pending", DueDate: "2026-10-03", AssigneeID: "cat2"},
		{ID: "701", Title: "Return library books", Status: "complete", DueDate: "2026-09-20", AssigneeID: "cat2"},
		{ID: "900-2026-10-01-0600", Title: "Feed goldfish", Status: "pending", DueDate: "2026-10-01", AssigneeID: "cat1", Routine: true, Recurring: true, RecurrenceSet: goldfish},
		{ID: "900-2026-10-02-0600", Title: "Feed goldfish", Status: "pending", DueDate: "2026-10-02", AssigneeID: "cat1", Routine: true, Recurring: true, RecurrenceSet: goldfish},
		{ID: "1000-2026-10-07", Title: "Pack lunches", Status: "pending", DueDate: "2026-10-07", UpForGrabs: true, Recurring: true, RecurrenceSet: lunches},
		{ID: "1000-2026-10-14", Title: "Pack lunches", Status: "pending", DueDate: "2026-10-14", UpForGrabs: true, Recurring: true, RecurrenceSet: lunches},
		{ID: "1100", Title: "Wipe benches", Status: "pending", DueDate: "2026-10-02", UpForGrabs: true},
		{ID: "1200-2026-09-29", Title: "Water plants", Status: "complete", DueDate: "2026-09-29", AssigneeID: "cat2", RenewalUnit: "day", RenewalInterval: 2},
		{ID: "1200", Title: "Water plants", Status: "pending", AssigneeID: "cat2", RenewalUnit: "day", RenewalInterval: 2},
		{ID: "1300", Title: "Sweep deck", Status: "pending", UpForGrabs: true, RenewalUnit: "week", RenewalInterval: 1},
		{ID: "1300-2026-09-24", Title: "Sweep deck", Status: "complete", DueDate: "2026-09-24", UpForGrabs: true, RenewalUnit: "week", RenewalInterval: 1},
	}
}

func TestImportChores_RequestBodies(t *testing.T) {
	var mu sync.Mutex
	endpoints := map[string]string{}
	bodies := map[string]lib.ChoreData{}
	client := newMockClient(t, func(w http.ResponseWriter, r *http.Request) {
		var body lib.ChoreData
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		mu.Lock()
		endpoints[body.Title] = r.Method + " " + r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		bodies[body.Title] = body
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		if strings.HasSuffix(r.URL.Path, "/create_multiple") {
			fmt.Fprint(w, `{"data":[{"id":"c1","attributes":{"summary":"x"}}]}`)
			return
		}
		fmt.Fprint(w, `{"data":{"id":"c1","attributes":{"summary":"x"}}}`)
	})

	var total, failed int
	stderr := captureStderr(func() {
		total, failed = importChores(context.Background(), client, mixedExportChores(), importTestToday, nil)
	})

	if total != 6 || failed != 0 {
		t.Fatalf("got total=%d failed=%d, want total=6 failed=0", total, failed)
	}
	wantEndpoints := map[string]string{
		"Bins":         "POST create_multiple",
		"Fix bike":     "POST chores",
		"Pack lunches": "POST create_multiple",
		"Wipe benches": "POST create_multiple",
		"Water plants": "POST chores",
		"Sweep deck":   "POST create_multiple",
	}
	if !reflect.DeepEqual(endpoints, wantEndpoints) {
		t.Errorf("requests: got %v, want %v", endpoints, wantEndpoints)
	}
	wantBodies := map[string]lib.ChoreData{
		"Bins": {
			Title: "Bins", DueDate: "2026-10-01", AssigneeID: "cat1", CategoryIDs: []string{"cat1"},
			RecurrenceSet:  []string{"RRULE:FREQ=WEEKLY;INTERVAL=1;BYDAY=TH;UNTIL=20261231", "EXDATE;VALUE=DATE:20261015"},
			RecurringUntil: "2026-12-31", StartTime: "18:00", EmojiIcon: "🗑️",
		},
		"Fix bike":     {Title: "Fix bike", Description: "Back tire", DueDate: "2026-10-03", AssigneeID: "cat2"},
		"Pack lunches": {Title: "Pack lunches", DueDate: "2026-10-07", UpForGrabs: true, RecurrenceSet: []string{"RRULE:FREQ=WEEKLY;BYDAY=WE"}},
		"Wipe benches": {Title: "Wipe benches", DueDate: "2026-10-02", UpForGrabs: true},
		"Water plants": {Title: "Water plants", AssigneeID: "cat2", RenewalUnit: "day", RenewalInterval: 2},
		"Sweep deck":   {Title: "Sweep deck", UpForGrabs: true, RenewalUnit: "week", RenewalInterval: 1},
	}
	if !reflect.DeepEqual(bodies, wantBodies) {
		t.Errorf("bodies:\n got %+v\nwant %+v", bodies, wantBodies)
	}
	if n := strings.Count(stderr, "Feed goldfish"); n != 1 {
		t.Errorf("expected one warning for the routine series, got %d in: %s", n, stderr)
	}

	out := captureStdout(func() {
		runImportDryRun(ExportData{Chores: mixedExportChores()}, map[string]bool{exportResourceChores: true}, importTestToday)
	})
	if want := fmt.Sprintf("chores     %d items", total); !strings.Contains(out, want) {
		t.Errorf("expected the dry run to count the %d creates, got: %s", total, out)
	}
}

func TestImportRoutines_RequestBody(t *testing.T) {
	var body lib.ChoreData
	client := newMockClient(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/chores/create_multiple") {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[{"id":"rt1","attributes":{"summary":"x"}}]}`)
	})

	total, failed := importRoutines(context.Background(), client, []lib.Routine{{
		ID: "111", Title: "Brush teeth", TimeOfDay: lib.RoutineTODMorning, AssigneeID: "cat1",
		NextOccurrenceDate: importTestToday, EmojiIcon: "🪥", Points: 1, TrackHabit: true,
	}}, nil)
	if total != 1 || failed != 0 {
		t.Fatalf("got total=%d failed=%d, want total=1 failed=0", total, failed)
	}
	want := lib.ChoreData{
		Title: "Brush teeth", DueDate: importTestToday, CategoryIDs: []string{"cat1"},
		RecurrenceSet: []string{"RRULE:FREQ=DAILY;INTERVAL=1;BYHOUR=6"}, Routine: true,
		EmojiIcon: "🪥", Points: 1, TrackHabit: true,
	}
	if !reflect.DeepEqual(body, want) {
		t.Errorf("body:\n got %+v\nwant %+v", body, want)
	}
}

func TestImportLists(t *testing.T) {
	t.Run("list and items succeed", func(t *testing.T) {
		client := newImportTestClient(t, nil)
		lists := []lib.List{{
			Title: "Groceries",
			Items: []lib.ListItem{{Title: "Eggs"}, {Title: "Milk"}},
		}}
		total, failed := importLists(context.Background(), client, lists, nil)
		if total != 3 || failed != 0 {
			t.Errorf("got total=%d failed=%d, want total=3 (1 list + 2 items) failed=0", total, failed)
		}
	})

	t.Run("list creation failure skips its items", func(t *testing.T) {
		client := newImportTestClient(t, map[string]bool{"/lists": true})
		lists := []lib.List{{
			Title: "Groceries",
			Items: []lib.ListItem{{Title: "Eggs"}},
		}}
		total, failed := importLists(context.Background(), client, lists, nil)
		if total != 1 || failed != 1 {
			t.Errorf("got total=%d failed=%d, want total=1 failed=1 (item creation skipped)", total, failed)
		}
	})

	t.Run("item failure counted separately from list", func(t *testing.T) {
		client := newImportTestClient(t, map[string]bool{"/list_items": true})
		lists := []lib.List{{
			Title: "Groceries",
			Items: []lib.ListItem{{Title: "Eggs"}},
		}}
		total, failed := importLists(context.Background(), client, lists, nil)
		if total != 2 || failed != 1 {
			t.Errorf("got total=%d failed=%d, want total=2 failed=1", total, failed)
		}
	})
}

// The API ignores position on create and appends to each section, so import
// must create items in position order.
func TestImportLists_ItemRequestBodies(t *testing.T) {
	type itemBody struct {
		Label   string `json:"label"`
		Status  string `json:"status,omitempty"`
		Section string `json:"section,omitempty"`
	}
	var bodies []itemBody
	client := newMockClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		if strings.HasSuffix(r.URL.Path, "/list_items") {
			var body itemBody
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("decode body: %v", err)
			}
			bodies = append(bodies, body)
			fmt.Fprint(w, `{"data":{"id":"i1","type":"list_item","attributes":{"label":"x"}}}`)
			return
		}
		fmt.Fprint(w, `{"data":{"id":"l1","type":"list","attributes":{"label":"x"}}}`)
	})

	lists := []lib.List{{
		Title: "Groceries",
		Items: []lib.ListItem{
			{Title: "Bread", Position: 2},
			{Title: "Apples", Position: 1, Section: "Produce"},
			{Title: "Milk", Position: 1},
			{Title: "Pears", Position: 2, Section: "Produce", Completed: true, Status: "completed"},
		},
	}}
	total, failed := importLists(context.Background(), client, lists, nil)
	if total != 5 || failed != 0 {
		t.Fatalf("got total=%d failed=%d, want total=5 failed=0", total, failed)
	}
	want := []itemBody{
		{Label: "Apples", Section: "Produce"},
		{Label: "Milk"},
		{Label: "Bread"},
		{Label: "Pears", Status: "completed", Section: "Produce"},
	}
	if !reflect.DeepEqual(bodies, want) {
		t.Errorf("item bodies:\n got %+v\nwant %+v", bodies, want)
	}
}

func TestImportLists_HideOnDevice(t *testing.T) {
	var mu sync.Mutex
	hidden := map[string]any{}
	client := newMockClient(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		mu.Lock()
		hidden[body["label"].(string)] = body["hide_on_device"]
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"data":{"id":"l1","type":"list","attributes":{"label":"x"}}}`)
	})

	lists := []lib.List{{Title: "Chores", HideFromFrame: true}, {Title: "Groceries"}}
	if total, failed := importLists(context.Background(), client, lists, nil); total != 2 || failed != 0 {
		t.Fatalf("got total=%d failed=%d, want total=2 failed=0", total, failed)
	}
	if want := map[string]any{"Chores": true, "Groceries": false}; !reflect.DeepEqual(hidden, want) {
		t.Errorf("hide_on_device by list: got %v, want %v", hidden, want)
	}
}

func TestImportRecipes(t *testing.T) {
	t.Run("all succeed", func(t *testing.T) {
		client := newImportTestClient(t, nil)
		total, failed := importRecipes(context.Background(), client, []lib.Recipe{{Title: "Tacos"}}, nil)
		if total != 1 || failed != 0 {
			t.Errorf("got total=%d failed=%d, want total=1 failed=0", total, failed)
		}
	})

	t.Run("failure counted", func(t *testing.T) {
		client := newImportTestClient(t, map[string]bool{"/meals/recipes": true})
		total, failed := importRecipes(context.Background(), client, []lib.Recipe{{Title: "Tacos"}}, nil)
		if total != 1 || failed != 1 {
			t.Errorf("got total=%d failed=%d, want total=1 failed=1", total, failed)
		}
	})
}

func TestImportSittings(t *testing.T) {
	t.Run("all succeed", func(t *testing.T) {
		client := newImportTestClient(t, nil)
		total, failed := importSittings(context.Background(), client, []lib.MealSitting{{Summary: "dinner"}}, nil)
		if total != 1 || failed != 0 {
			t.Errorf("got total=%d failed=%d, want total=1 failed=0", total, failed)
		}
	})

	t.Run("failure counted", func(t *testing.T) {
		client := newImportTestClient(t, map[string]bool{"/meals/sittings": true})
		total, failed := importSittings(context.Background(), client, []lib.MealSitting{{Summary: "dinner"}}, nil)
		if total != 1 || failed != 1 {
			t.Errorf("got total=%d failed=%d, want total=1 failed=1", total, failed)
		}
	})
}

func TestImportCalendarEvents(t *testing.T) {
	t.Run("all succeed", func(t *testing.T) {
		client := newImportTestClient(t, nil)
		total, failed := importCalendarEvents(context.Background(), client, []lib.CalendarEvent{{Title: "Birthday"}}, nil)
		if total != 1 || failed != 0 {
			t.Errorf("got total=%d failed=%d, want total=1 failed=0", total, failed)
		}
	})

	t.Run("failure counted", func(t *testing.T) {
		client := newImportTestClient(t, map[string]bool{"/calendar_events": true})
		total, failed := importCalendarEvents(context.Background(), client, []lib.CalendarEvent{{Title: "Birthday"}}, nil)
		if total != 1 || failed != 1 {
			t.Errorf("got total=%d failed=%d, want total=1 failed=1", total, failed)
		}
	})
}

func TestImportCalendarEvents_SendsProfiles(t *testing.T) {
	tests := []struct {
		name    string
		event   lib.CalendarEvent
		wantIDs []any
		wantID  string
	}{
		{name: "every profile of a multi-profile event", event: lib.CalendarEvent{Title: "Trip", CategoryID: "1", CategoryIDs: []string{"1", "2"}}, wantIDs: []any{"1", "2"}},
		{name: "older export with only category_id", event: lib.CalendarEvent{Title: "Dentist", CategoryID: "3"}, wantID: "3"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var body map[string]any
			client := newMockClient(t, func(w http.ResponseWriter, r *http.Request) {
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("decoding body: %v", err)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"data":{"id":"e1","type":"calendar_event","attributes":{"summary":"x"}}}`))
			})
			if total, failed := importCalendarEvents(context.Background(), client, []lib.CalendarEvent{tc.event}, nil); total != 1 || failed != 0 {
				t.Fatalf("got total=%d failed=%d, want 1/0", total, failed)
			}
			ids, _ := body["category_ids"].([]any)
			if !reflect.DeepEqual(ids, tc.wantIDs) {
				t.Errorf("category_ids = %v, want %v", body["category_ids"], tc.wantIDs)
			}
			id, _ := body["category_id"].(string)
			if id != tc.wantID {
				t.Errorf("category_id = %q, want %q", id, tc.wantID)
			}
		})
	}
}

func TestImportCalendarEvents_SendsLocationAndRecurrence(t *testing.T) {
	rrule := []string{"RRULE:FREQ=WEEKLY;BYDAY=MO"}
	tests := []struct {
		name      string
		event     lib.CalendarEvent
		wantRRule []any
	}{
		{name: "recurring event sends its rrule", event: lib.CalendarEvent{Title: "Swim", Location: "Pool", Timezone: "America/Chicago", Recurring: true, RRule: rrule}, wantRRule: []any{rrule[0]}},
		{name: "rrule on a non-recurring event is not sent", event: lib.CalendarEvent{Title: "Swim", Location: "Pool", Timezone: "America/Chicago", RRule: rrule}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var body map[string]any
			client := newMockClient(t, func(w http.ResponseWriter, r *http.Request) {
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Errorf("decoding body: %v", err)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"data":{"id":"e1","type":"calendar_event","attributes":{"summary":"x"}}}`))
			})
			if total, failed := importCalendarEvents(context.Background(), client, []lib.CalendarEvent{tc.event}, nil); total != 1 || failed != 0 {
				t.Fatalf("got total=%d failed=%d, want 1/0", total, failed)
			}
			if body["location"] != "Pool" || body["timezone"] != "America/Chicago" {
				t.Errorf("location, timezone = %v, %v; want Pool, America/Chicago", body["location"], body["timezone"])
			}
			got, _ := body["rrule"].([]any)
			if !reflect.DeepEqual(got, tc.wantRRule) {
				t.Errorf("rrule = %v, want %v", body["rrule"], tc.wantRRule)
			}
		})
	}
}

func TestEventsToImport(t *testing.T) {
	rrule := []string{"RRULE:FREQ=WEEKLY;BYDAY=MO"}
	occ := func(id, start string) lib.CalendarEvent {
		return lib.CalendarEvent{ID: id, Title: "Swim", StartAt: start, Recurring: true, RRule: rrule, UID: "abc123@google.com"}
	}
	changed := func(master string) lib.CalendarEvent {
		return lib.CalendarEvent{ID: "9", Title: "Swim meet", StartAt: "2026-12-14T10:00:00-06:00", MasterEventID: master}
	}
	oneOff := lib.CalendarEvent{ID: "5", Title: "Dentist", StartAt: "2026-12-10T09:00:00-06:00"}
	first := occ("100-1", "2026-12-07T09:00:00-06:00")
	second := occ("100-2", "2026-12-14T09:00:00-06:00")
	tests := []struct {
		name   string
		events []lib.CalendarEvent
		want   []string // IDs kept, in order
	}{
		{name: "empty", events: nil, want: []string{}},
		{name: "one-off events pass through", events: []lib.CalendarEvent{oneOff}, want: []string{"5"}},
		{name: "series collapses to its first occurrence", events: []lib.CalendarEvent{first, oneOff, second}, want: []string{"100-1", "5"}},
		{name: "earliest occurrence kept when listed out of order", events: []lib.CalendarEvent{second, first}, want: []string{"100-1"}},
		{name: "unparsable start keeps the first seen", events: []lib.CalendarEvent{occ("100-1", "bad"), second}, want: []string{"100-1"}},
		{name: "separate series kept apart", events: []lib.CalendarEvent{first, occ("200-1", "2026-12-08T09:00:00-06:00")}, want: []string{"100-1", "200-1"}},
		{name: "ID without epoch suffix is the series ID", events: []lib.CalendarEvent{second, occ("100", "2026-12-07T09:00:00-06:00")}, want: []string{"100"}},
		{name: "recurring events without an ID are not grouped", events: []lib.CalendarEvent{occ("", "2026-12-07T09:00:00-06:00"), occ("", "2026-12-14T09:00:00-06:00")}, want: []string{"", ""}},
		{name: "recurring without rrule is not grouped", events: []lib.CalendarEvent{{ID: "100-1", Recurring: true}, {ID: "100-2", Recurring: true}}, want: []string{"100-1", "100-2"}},
		{name: "changed occurrence of an exported series skipped by series ID", events: []lib.CalendarEvent{first, changed("100")}, want: []string{"100-1"}},
		{name: "changed occurrence of an exported series skipped by UID", events: []lib.CalendarEvent{first, changed("abc123")}, want: []string{"100-1"}},
		{name: "changed occurrence of a series not in the export kept", events: []lib.CalendarEvent{first, changed("777")}, want: []string{"100-1", "9"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := eventsToImport(tc.events)
			ids := make([]string, len(got))
			for i, e := range got {
				ids[i] = e.ID
			}
			if !reflect.DeepEqual(ids, tc.want) {
				t.Errorf("kept %q, want %q", ids, tc.want)
			}
		})
	}
}

func TestRunImport_AllSuccess(t *testing.T) {
	client := newImportTestClient(t, nil)
	data := ExportData{
		Rewards:        []lib.Reward{{Title: "Reward", CategoryID: "1"}},
		Chores:         []lib.Chore{{Title: "Chore"}},
		Lists:          []lib.List{{Title: "List"}},
		Recipes:        []lib.Recipe{{Title: "Recipe"}},
		MealSittings:   []lib.MealSitting{{Summary: "dinner"}},
		CalendarEvents: []lib.CalendarEvent{{Title: "Event"}},
	}
	want := map[string]bool{
		exportResourceRewards:  true,
		exportResourceChores:   true,
		exportResourceLists:    true,
		exportResourceRecipes:  true,
		exportResourceSittings: true,
		exportResourceCalendar: true,
	}

	var err error
	out := captureStdout(func() { err = runImport(context.Background(), client, data, want, importTestToday, false) })

	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if !strings.Contains(out, "Imported 6/6 items successfully.") {
		t.Errorf("expected success summary in output, got: %s", out)
	}
}

func TestRunImport_OnlyRequestedResourcesAreImported(t *testing.T) {
	client := newImportTestClient(t, nil)
	data := ExportData{
		Rewards: []lib.Reward{{Title: "Reward", CategoryID: "1"}},
		Chores:  []lib.Chore{{Title: "Chore"}},
	}
	want := map[string]bool{exportResourceRewards: true}

	var err error
	out := captureStdout(func() { err = runImport(context.Background(), client, data, want, importTestToday, false) })

	if err != nil {
		t.Fatalf("expected no error, got: %v", err)
	}
	if !strings.Contains(out, "Imported 1/1 items successfully.") {
		t.Errorf("expected only the reward to be imported, got: %s", out)
	}
}

func TestRunImport_ReturnsErrorOnPartialFailure(t *testing.T) {
	client := newImportTestClient(t, map[string]bool{"/rewards": true})
	data := ExportData{
		Rewards: []lib.Reward{{Title: "Reward"}},
		Chores:  []lib.Chore{{Title: "Chore"}},
	}
	want := map[string]bool{
		exportResourceRewards: true,
		exportResourceChores:  true,
	}

	var err error
	_ = captureStdout(func() { err = runImport(context.Background(), client, data, want, importTestToday, false) })

	if err == nil {
		t.Fatal("expected error when some items fail, got nil")
	}
	if !strings.Contains(err.Error(), "failed to import") {
		t.Errorf("expected 'failed to import' in error, got: %v", err)
	}
}

func TestRunImport_EmptyWant(t *testing.T) {
	client := newImportTestClient(t, nil)
	data := ExportData{Rewards: []lib.Reward{{Title: "Reward"}}}

	var err error
	out := captureStdout(func() { err = runImport(context.Background(), client, data, map[string]bool{}, importTestToday, false) })

	if err != nil {
		t.Fatalf("expected no error for empty want, got: %v", err)
	}
	if !strings.Contains(out, "Imported 0/0 items") {
		t.Errorf("expected '0/0 items' in output, got: %s", out)
	}
}

func writeImportFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "export.json")
	data := []byte(`{"frame_id":"test-frame","rewards":[{"title":"Reward","category_id":"1"}],"chores":[{"title":"Chore"}]}`)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("writing fixture: %v", err)
	}
	return path
}

func TestImportCmd_Run(t *testing.T) {
	newCmdTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/rewards"):
			fmt.Fprint(w, `{"data":[{"id":"x1","attributes":{"name":"X","point_value":1}}]}`)
		default:
			fmt.Fprint(w, `{"data":{"id":"c1","attributes":{"summary":"Chore"}}}`)
		}
	})

	origFile, origResources, origDryRun := importFile, importResources, importDryRun
	importFile = writeImportFixture(t)
	importResources = "all"
	importDryRun = false
	t.Cleanup(func() { importFile, importResources, importDryRun = origFile, origResources, origDryRun })

	out := captureStdout(func() {
		if err := importCmd.RunE(importCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	if !strings.Contains(out, "Imported") {
		t.Errorf("expected import summary in output, got: %s", out)
	}
}

func TestImportCmd_DryRun(t *testing.T) {
	origFile, origResources, origDryRun := importFile, importResources, importDryRun
	importFile = writeImportFixture(t)
	importResources = "all"
	importDryRun = true
	t.Cleanup(func() { importFile, importResources, importDryRun = origFile, origResources, origDryRun })

	origFrameID := frameID
	frameID = "test-frame"
	t.Cleanup(func() { frameID = origFrameID })

	out := captureStdout(func() {
		if err := importCmd.RunE(importCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	if !strings.Contains(out, "Dry run") {
		t.Errorf("expected dry run output, got: %s", out)
	}
}

// A recurring series exported as three occurrences previews as one event.
func TestImportCmd_DryRunCollapsesRecurringSeries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "export.json")
	occ := `{"id":"100-%d","summary":"Swim","starts_at":"2026-12-%02dT09:00:00-06:00","recurring":true,"rrule":["RRULE:FREQ=WEEKLY"]}`
	data := fmt.Sprintf(`{"frame_id":"test-frame","calendar_events":[`+occ+`,`+occ+`,`+occ+`]}`, 1, 7, 2, 14, 3, 21)
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatalf("writing fixture: %v", err)
	}
	origFile, origResources, origDryRun, origFrameID := importFile, importResources, importDryRun, frameID
	importFile, importResources, importDryRun, frameID = path, exportResourceCalendar, true, "test-frame"
	t.Cleanup(func() {
		importFile, importResources, importDryRun, frameID = origFile, origResources, origDryRun, origFrameID
	})

	out := captureStdout(func() {
		if err := importCmd.RunE(importCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	if !strings.Contains(out, "calendar   1 items") {
		t.Errorf("expected the series to preview as 1 item, got: %s", out)
	}
}

func TestImportCmd_FileErrors(t *testing.T) {
	tests := []struct {
		name      string
		setupFile func(t *testing.T) string
		wantMsg   string
	}{
		{
			name:      "missing file",
			setupFile: func(t *testing.T) string { return "/nonexistent/path/export.json" },
			wantMsg:   "reading",
		},
		{
			name: "invalid JSON",
			setupFile: func(t *testing.T) string {
				path := filepath.Join(t.TempDir(), "bad.json")
				if err := os.WriteFile(path, []byte("not valid json {{{"), 0o600); err != nil {
					t.Fatalf("writing temp file: %v", err)
				}
				return path
			},
			wantMsg: "parsing",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			origFrameID, origFile := frameID, importFile
			frameID = "test-frame"
			importFile = tc.setupFile(t)
			t.Cleanup(func() { frameID, importFile = origFrameID, origFile })

			err := importCmd.RunE(importCmd, nil)
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if !strings.Contains(err.Error(), tc.wantMsg) {
				t.Errorf("expected %q in error, got: %v", tc.wantMsg, err)
			}
		})
	}
}

func TestImportBounties(t *testing.T) {
	t.Run("all succeed", func(t *testing.T) {
		client := newImportTestClient(t, nil)
		bounties := []lib.Bounty{
			{Chore: lib.Chore{Title: "Clean garage", Points: 10, DueDate: "2026-10-10"}, Reward: lib.Reward{Title: "Ice cream", Points: 10, CategoryID: "12"}},
		}
		total, failed := importBounties(context.Background(), client, bounties, nil)
		if total != 1 || failed != 0 {
			t.Errorf("got total=%d failed=%d, want total=1 failed=0", total, failed)
		}
	})

	t.Run("failure counted when chore create fails", func(t *testing.T) {
		client := newImportTestClient(t, map[string]bool{"/chores": true})
		bounties := []lib.Bounty{
			{Chore: lib.Chore{Title: "Walk dog"}, Reward: lib.Reward{Title: "Movie night", CategoryID: "12"}},
		}
		total, failed := importBounties(context.Background(), client, bounties, nil)
		if total != 1 || failed != 1 {
			t.Errorf("got total=%d failed=%d, want total=1 failed=1", total, failed)
		}
	})
}

func TestImportPhotos(t *testing.T) {
	imgBytes := []byte("fake-image-data")
	encoded := base64.StdEncoding.EncodeToString(imgBytes)

	var s3URL string
	mux := http.NewServeMux()
	mux.HandleFunc("/upload_url", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"data":{"url":%q,"key":"k1","get_url":"http://cdn/k1.jpg"}}`, s3URL)
	})
	mux.HandleFunc("/s3-put", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	s3URL = srv.URL + "/s3-put"

	client := clientAtURL(t, srv.URL)

	origFrameID := frameID
	frameID = "frame1"
	t.Cleanup(func() { frameID = origFrameID })

	photos := []PhotoExport{{Ext: "jpg", Data: encoded}}
	total, failed := importPhotos(context.Background(), client, photos)
	if total != 1 || failed != 0 {
		t.Errorf("got total=%d failed=%d, want total=1 failed=0", total, failed)
	}
}

func TestImportCmd_ResourcesFilter(t *testing.T) {
	tests := []struct {
		name          string
		resources     string
		wantPostPaths []string
		noPostPaths   []string
	}{
		{
			name:          "chores only: reward and list create not called",
			resources:     "chores",
			wantPostPaths: []string{"/chores"},
			noPostPaths:   []string{"/rewards", "/lists", "/calendar_events"},
		},
		{
			name:          "rewards only: chore and list create not called",
			resources:     "rewards",
			wantPostPaths: []string{"/rewards"},
			noPostPaths:   []string{"/chores", "/lists", "/calendar_events"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			postPaths := map[string]int{}

			newCmdTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					mu.Lock()
					postPaths[r.URL.Path]++
					mu.Unlock()
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusCreated)
				switch {
				case strings.HasSuffix(r.URL.Path, "/rewards"):
					fmt.Fprint(w, `{"data":[{"id":"r1","attributes":{"name":"R","point_value":5}}]}`)
				case strings.HasSuffix(r.URL.Path, "/chores"):
					fmt.Fprint(w, `{"data":{"id":"c1","attributes":{"summary":"C"}}}`)
				case strings.HasSuffix(r.URL.Path, "/lists"):
					fmt.Fprint(w, `{"data":{"id":"l1","type":"list","attributes":{"label":"L","color":"","kind":"to_do"}}}`)
				case strings.HasSuffix(r.URL.Path, "/calendar_events"):
					fmt.Fprint(w, `{"data":{"id":"e1","type":"calendar_event","attributes":{"summary":"E","starts_at":"","ends_at":"","all_day":false},"relationships":{"categories":{"data":[]}}}}`)
				default:
					fmt.Fprint(w, `{}`)
				}
			})

			dir := t.TempDir()
			path := filepath.Join(dir, "export.json")
			export := ExportData{
				Rewards:        []lib.Reward{{Title: "Prize", CategoryID: "1"}},
				Chores:         []lib.Chore{{Title: "Walk dog"}},
				Lists:          []lib.List{{Title: "Groceries"}},
				CalendarEvents: []lib.CalendarEvent{{Title: "Birthday"}},
			}
			raw, _ := json.Marshal(export)
			if err := os.WriteFile(path, raw, 0o600); err != nil {
				t.Fatalf("writing fixture: %v", err)
			}

			origFile, origResources, origDryRun := importFile, importResources, importDryRun
			importFile = path
			importResources = tc.resources
			importDryRun = false
			t.Cleanup(func() { importFile, importResources, importDryRun = origFile, origResources, origDryRun })

			captureStdout(func() {
				if err := importCmd.RunE(importCmd, nil); err != nil {
					t.Errorf("unexpected error: %v", err)
				}
			})

			mu.Lock()
			defer mu.Unlock()

			for _, wantPath := range tc.wantPostPaths {
				found := false
				for p := range postPaths {
					if strings.HasSuffix(p, wantPath) {
						found = true
						break
					}
				}
				if !found {
					t.Errorf("expected POST to %s to be called, but it wasn't; got posts: %v", wantPath, postPaths)
				}
			}
			for _, noPath := range tc.noPostPaths {
				for p := range postPaths {
					if strings.HasSuffix(p, noPath) {
						t.Errorf("expected POST to %s NOT to be called, but it was; got posts: %v", noPath, postPaths)
					}
				}
			}
		})
	}
}

func TestImportPhotos_BadBase64(t *testing.T) {
	client := newMockClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
	})

	origFrameID := frameID
	frameID = "frame1"
	t.Cleanup(func() { frameID = origFrameID })

	photos := []PhotoExport{{Ext: "jpg", Data: "!!!not-base64!!!"}}
	total, failed := importPhotos(context.Background(), client, photos)
	if total != 1 || failed != 1 {
		t.Errorf("got total=%d failed=%d, want total=1 failed=1", total, failed)
	}
}

// newSkipExistingClient builds a mock server that serves list responses
// pre-populated with existingTitle, and asserts that POST (create) is never
// called for that title via the provided createCalled pointer.
func newSkipExistingClient(t *testing.T, listPath, listBody, existingTitle string, createCalled *bool) *lib.Client {
	t.Helper()
	return newMockClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, listPath) {
			fmt.Fprint(w, listBody)
			return
		}
		if r.Method == http.MethodPost {
			// Decode to check the title field being created.
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			for _, key := range []string{"name", "summary", "label"} {
				if v, ok := body[key].(string); ok && v == existingTitle {
					*createCalled = true
				}
			}
		}
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"data":{"id":"x1","attributes":{}}}`)
	})
}

func TestImportSkipExisting_Rewards(t *testing.T) {
	var createCalled bool
	listBody := `{"data":[{"id":"r1","attributes":{"name":"Existing Reward","point_value":5}}]}`
	client := newSkipExistingClient(t, "/rewards", listBody, "Existing Reward", &createCalled)

	existing := map[string]bool{"Existing Reward": true}
	rewards := []lib.Reward{
		{Title: "Existing Reward", CategoryID: "1"},
		{Title: "New Reward", CategoryID: "1"},
	}
	stderr := captureStderr(func() {
		importRewards(context.Background(), client, rewards, existing)
	})

	if createCalled {
		t.Error("Create was called for existing reward — should have been skipped")
	}
	if !strings.Contains(stderr, "Existing Reward") {
		t.Errorf("expected skip log for existing reward, got: %s", stderr)
	}
}

func TestImportSkipExisting_Chores(t *testing.T) {
	var createCalled bool
	client := newSkipExistingClient(t, "/chores", `{"data":[]}`, "Existing Chore", &createCalled)

	existing := map[string]bool{"Existing Chore": true}
	chores := []lib.Chore{
		{Title: "Existing Chore"},
		{Title: "New Chore"},
	}
	stderr := captureStderr(func() {
		importChores(context.Background(), client, chores, importTestToday, existing)
	})

	if createCalled {
		t.Error("Create was called for existing chore — should have been skipped")
	}
	if !strings.Contains(stderr, "Existing Chore") {
		t.Errorf("expected skip log for existing chore, got: %s", stderr)
	}
}

func TestImportSkipExisting_Lists(t *testing.T) {
	var createCalled bool
	listBody := `{"data":[{"id":"l1","type":"list","attributes":{"label":"Existing List","color":"","kind":"to_do"}}]}`
	client := newSkipExistingClient(t, "/lists", listBody, "Existing List", &createCalled)

	existing := map[string]bool{"Existing List": true}
	lists := []lib.List{
		{Title: "Existing List"},
		{Title: "New List"},
	}
	stderr := captureStderr(func() {
		importLists(context.Background(), client, lists, existing)
	})

	if createCalled {
		t.Error("Create was called for existing list — should have been skipped")
	}
	if !strings.Contains(stderr, "Existing List") {
		t.Errorf("expected skip log for existing list, got: %s", stderr)
	}
}

func TestImportSkipExisting_Recipes(t *testing.T) {
	var createCalled bool
	listBody := `{"data":[{"id":"rc1","type":"meal_recipe","attributes":{"summary":"Existing Recipe","description":""}}]}`
	client := newSkipExistingClient(t, "/meals/recipes", listBody, "Existing Recipe", &createCalled)

	existing := map[string]bool{"Existing Recipe": true}
	recipes := []lib.Recipe{
		{Title: "Existing Recipe"},
		{Title: "New Recipe"},
	}
	stderr := captureStderr(func() {
		importRecipes(context.Background(), client, recipes, existing)
	})

	if createCalled {
		t.Error("Create was called for existing recipe — should have been skipped")
	}
	if !strings.Contains(stderr, "Existing Recipe") {
		t.Errorf("expected skip log for existing recipe, got: %s", stderr)
	}
}

func TestImportSkipExisting_RunImport(t *testing.T) {
	createCount := 0
	client := newMockClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/rewards"):
			fmt.Fprint(w, `{"data":[{"id":"r1","attributes":{"name":"Existing","point_value":5}}]}`)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/chores"):
			fmt.Fprint(w, `{"data":[]}`)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/lists"):
			fmt.Fprint(w, `{"data":[]}`)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/meals/recipes"):
			fmt.Fprint(w, `{"data":[]}`)
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/routines"):
			fmt.Fprint(w, `{"data":[]}`)
		case r.Method == http.MethodPost:
			createCount++
			w.WriteHeader(http.StatusCreated)
			fmt.Fprint(w, `{"data":[{"id":"r2","attributes":{"name":"New","point_value":5}}]}`)
		default:
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	})

	data := ExportData{
		Rewards: []lib.Reward{
			{Title: "Existing", CategoryID: "1"},
			{Title: "New", CategoryID: "1"},
		},
	}
	want := map[string]bool{exportResourceRewards: true}

	var err error
	out := captureStdout(func() {
		err = runImport(context.Background(), client, data, want, importTestToday, true)
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if createCount != 1 {
		t.Errorf("expected 1 create call (for New), got %d", createCount)
	}
	if !strings.Contains(out, "Imported 1/1") {
		t.Errorf("expected 'Imported 1/1' in output, got: %s", out)
	}
}

func TestImport_SendsAllExportedFields(t *testing.T) {
	allDay := `"all_day":false`
	tests := []struct {
		name string
		run  func(*lib.Client)
		want string
	}{
		{
			name: "calendar event with every field",
			run: func(c *lib.Client) {
				importCalendarEvents(context.Background(), c, []lib.CalendarEvent{{Title: "Trip", Description: "Beach", StartAt: "2026-10-01T10:00:00Z", EndAt: "2026-10-01T11:00:00Z", Color: "#fff", CategoryID: "7"}}, nil)
			},
			want: `{"summary":"Trip","description":"Beach","starts_at":"2026-10-01T10:00:00Z","ends_at":"2026-10-01T11:00:00Z",` + allDay + `,"color":"#fff","category_id":"7"}`,
		},
		{
			name: "calendar event omits absent fields",
			run: func(c *lib.Client) {
				importCalendarEvents(context.Background(), c, []lib.CalendarEvent{{Title: "Trip"}}, nil)
			},
			want: `{"summary":"Trip",` + allDay + `}`,
		},
		{
			name: "recipe with meal category",
			run: func(c *lib.Client) {
				importRecipes(context.Background(), c, []lib.Recipe{{Title: "Tacos", MealCategoryID: "3"}}, nil)
			},
			want: `{"summary":"Tacos","meal_category_id":"3"}`,
		},
		{
			name: "recipe omits absent category",
			run: func(c *lib.Client) {
				importRecipes(context.Background(), c, []lib.Recipe{{Title: "Tacos"}}, nil)
			},
			want: `{"summary":"Tacos"}`,
		},
		{
			name: "sitting with recipe omits summary",
			run: func(c *lib.Client) {
				importSittings(context.Background(), c, []lib.MealSitting{{Summary: "dinner", RecipeID: "9", MealCategoryID: "3", Date: "2026-10-01"}}, nil)
			},
			want: `{"meal_recipe_id":"9","meal_category_id":"3","date":"2026-10-01"}`,
		},
		{
			name: "sitting omits absent links",
			run: func(c *lib.Client) {
				importSittings(context.Background(), c, []lib.MealSitting{{Summary: "dinner", Date: "2026-10-01"}}, nil)
			},
			want: `{"summary":"dinner","date":"2026-10-01"}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []byte
			client := newMockClient(t, func(w http.ResponseWriter, r *http.Request) {
				got, _ = io.ReadAll(r.Body)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusCreated)
				fmt.Fprint(w, `{"data":[{"id":"x"}]}`)
			})
			tt.run(client)
			var gotMap, wantMap map[string]any
			if err := json.Unmarshal(got, &gotMap); err != nil {
				t.Fatalf("decoding request %q: %v", got, err)
			}
			if err := json.Unmarshal([]byte(tt.want), &wantMap); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(gotMap, wantMap) {
				t.Errorf("request body:\n got  %s\n want %s", got, tt.want)
			}
		})
	}
}

func TestRunImport_BountyDeduplication(t *testing.T) {
	bounty := lib.Bounty{
		Chore:  lib.Chore{ID: "c1", Title: "Garage", Points: 10, DueDate: "2026-10-10", AssigneeID: "12"},
		Reward: lib.Reward{ID: "r1", Title: "Ice cream", Points: 10, CategoryID: "12"},
	}
	data := ExportData{
		Chores:   []lib.Chore{bounty.Chore},
		Rewards:  []lib.Reward{bounty.Reward},
		Bounties: []lib.Bounty{bounty},
	}
	tests := []struct {
		name        string
		want        map[string]bool
		wantChores  int
		wantRewards int
		wantStderr  string
	}{
		{"all creates each once", map[string]bool{exportResourceChores: true, exportResourceRewards: true, exportResourceBounties: true}, 1, 1, "Skipping 1 bounties"},
		{"bounties alone create the pair", map[string]bool{exportResourceBounties: true}, 1, 1, ""},
		{"chores and bounties overlap on the chore", map[string]bool{exportResourceChores: true, exportResourceBounties: true}, 2, 1, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var mu sync.Mutex
			posts := map[string]int{}
			var rewardBody map[string]any
			client := newMockClient(t, func(w http.ResponseWriter, r *http.Request) {
				raw, _ := io.ReadAll(r.Body)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusCreated)
				mu.Lock()
				defer mu.Unlock()
				if strings.HasSuffix(r.URL.Path, "/rewards") {
					posts["rewards"]++
					_ = json.Unmarshal(raw, &rewardBody)
					fmt.Fprint(w, `{"data":[{"id":"r2","attributes":{"name":"x"}}]}`)
					return
				}
				posts["chores"]++
				fmt.Fprint(w, `{"data":{"id":"c2","attributes":{"summary":"x"}}}`)
			})

			var err error
			stderr := captureStderr(func() {
				captureStdout(func() { err = runImport(context.Background(), client, data, tt.want, importTestToday, false) })
			})
			if err != nil {
				t.Fatalf("runImport: %v", err)
			}
			if posts["chores"] != tt.wantChores || posts["rewards"] != tt.wantRewards {
				t.Errorf("POSTs = %v, want chores=%d rewards=%d", posts, tt.wantChores, tt.wantRewards)
			}
			if tt.wantStderr != "" && !strings.Contains(stderr, tt.wantStderr) {
				t.Errorf("stderr = %q, want %q", stderr, tt.wantStderr)
			}
			if ids, ok := rewardBody["category_ids"].([]any); !ok || len(ids) != 1 || ids[0] != float64(12) {
				t.Errorf("reward category_ids = %v, want [12]", rewardBody["category_ids"])
			}
		})
	}
}

func TestImportBounties_NeedsCategory(t *testing.T) {
	tests := []struct {
		name       string
		categoryID string
		wantMsg    string
	}{
		{"no category", "", "no category in export"},
		{"non-numeric category", "cat1", "is not a number"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := newMockClient(t, func(w http.ResponseWriter, r *http.Request) {
				t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			})
			bounties := []lib.Bounty{{Chore: lib.Chore{Title: "Garage"}, Reward: lib.Reward{Title: "Ice cream", CategoryID: tt.categoryID}}}
			var total, failed int
			stderr := captureStderr(func() { total, failed = importBounties(context.Background(), client, bounties, nil) })
			if total != 1 || failed != 1 {
				t.Errorf("got total=%d failed=%d, want 1, 1", total, failed)
			}
			if !strings.Contains(stderr, tt.wantMsg) {
				t.Errorf("stderr = %q, want %q", stderr, tt.wantMsg)
			}
		})
	}
}

func TestRunImportDryRun_BountyCounting(t *testing.T) {
	data := ExportData{Bounties: []lib.Bounty{{}}}
	tests := []struct {
		name string
		want map[string]bool
		show bool
	}{
		{"hidden when chores and rewards are imported", map[string]bool{exportResourceChores: true, exportResourceRewards: true, exportResourceBounties: true}, false},
		{"shown alone", map[string]bool{exportResourceBounties: true}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := captureStdout(func() { runImportDryRun(data, tt.want, importTestToday) })
			if got := strings.Contains(out, "bounties"); got != tt.show {
				t.Errorf("bounties shown = %v, want %v: %s", got, tt.show, out)
			}
		})
	}
}

// skipExistingMock answers every lookup from existing (path suffix to body),
// failing any suffix listed in failing, and counts POSTs.
func skipExistingMock(t *testing.T, existing map[string]string, failing string, handle func(*http.Request) (string, bool)) (*lib.Client, *int) {
	t.Helper()
	var mu sync.Mutex
	posts := 0
	client := newMockClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodPost {
			mu.Lock()
			posts++
			mu.Unlock()
			w.WriteHeader(http.StatusCreated)
			if strings.HasSuffix(r.URL.Path, "/calendar_events") {
				fmt.Fprint(w, `{"data":{"id":"new","relationships":{"categories":{"data":[]}}}}`)
				return
			}
			fmt.Fprint(w, `{"data":[{"id":"new"}]}`)
			return
		}
		if failing != "" && strings.HasSuffix(r.URL.Path, failing) {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if handle != nil {
			if body, ok := handle(r); ok {
				fmt.Fprint(w, body)
				return
			}
		}
		for suffix, body := range existing {
			if strings.HasSuffix(r.URL.Path, suffix) {
				fmt.Fprint(w, body)
				return
			}
		}
		fmt.Fprint(w, `{"data":{"id":"test-frame","attributes":{"timezone":"UTC"}}}`)
	})
	return client, &posts
}

func TestImportSkipExisting_LookupFailureStopsBeforeWrites(t *testing.T) {
	empty := map[string]string{
		"/rewards": `{"data":[]}`, "/chores": `{"data":[]}`, "/lists": `{"data":[]}`, "/meals/recipes": `{"data":[]}`,
		"/meals/sittings": `{"data":[]}`, "/calendar_events": `{"data":[]}`,
	}
	data := ExportData{
		Rewards:        []lib.Reward{{Title: "R", CategoryID: "1"}},
		Chores:         []lib.Chore{{ID: "c1", Title: "C", DueDate: importTestToday}},
		Lists:          []lib.List{{Title: "L"}},
		Recipes:        []lib.Recipe{{Title: "Rc"}},
		MealSittings:   []lib.MealSitting{{Summary: "S", Date: importTestToday}},
		CalendarEvents: []lib.CalendarEvent{{Title: "E", StartAt: importTestToday + "T10:00:00Z"}},
	}
	want := toWantMap(allExportResources)
	for _, failing := range []string{"/rewards", "/chores", "/lists", "/meals/recipes", "/meals/sittings", "/calendar_events"} {
		t.Run(failing, func(t *testing.T) {
			client, posts := skipExistingMock(t, empty, failing, nil)
			err := runImport(context.Background(), client, data, want, importTestToday, true)
			if err == nil || !strings.Contains(err.Error(), "checking existing") {
				t.Fatalf("error = %v, want a checking existing error", err)
			}
			if *posts != 0 {
				t.Errorf("made %d POSTs after a failed lookup", *posts)
			}
		})
	}
}

func TestImportSkipExisting_NewResources(t *testing.T) {
	start := importTestToday + "T10:00:00Z"
	tests := []struct {
		name      string
		existing  map[string]string
		handle    func(*http.Request) (string, bool)
		data      ExportData
		want      string
		wantPosts int
	}{
		{
			name: "up-for-grabs chore already present",
			handle: func(r *http.Request) (string, bool) {
				if !strings.HasSuffix(r.URL.Path, "/chores") {
					return "", false
				}
				if r.URL.Query().Get("include_up_for_grabs") == "true" {
					return `{"data":[{"id":"c9","attributes":{"summary":"Grab me","up_for_grabs":true}}]}`, true
				}
				return `{"data":[]}`, true
			},
			data: ExportData{Chores: []lib.Chore{{ID: "c1", Title: "Grab me", DueDate: importTestToday, UpForGrabs: true}}},
			want: exportResourceChores,
		},
		{
			name:     "sitting on the same date",
			existing: map[string]string{"/meals/sittings": `{"data":[{"id":"s1","attributes":{"summary":"Dinner","instances":["2026-10-01"]}}]}`},
			data:     ExportData{MealSittings: []lib.MealSitting{{Summary: "Dinner", Date: "2026-10-01"}}},
			want:     exportResourceSittings,
		},
		{
			name:      "sitting on another date is created",
			existing:  map[string]string{"/meals/sittings": `{"data":[{"id":"s1","attributes":{"summary":"Dinner","instances":["2026-10-02"]}}]}`},
			data:      ExportData{MealSittings: []lib.MealSitting{{Summary: "Dinner", Date: "2026-10-01"}}},
			want:      exportResourceSittings,
			wantPosts: 1,
		},
		{
			name:     "event at the same instant in another offset",
			existing: map[string]string{"/calendar_events": `{"data":[{"id":"e1","attributes":{"summary":"Trip","starts_at":"2026-10-01T05:00:00-05:00"},"relationships":{"categories":{"data":[]}}}]}`},
			data:     ExportData{CalendarEvents: []lib.CalendarEvent{{Title: "Trip", StartAt: start}}},
			want:     exportResourceCalendar,
		},
		{
			name:      "event at another time is created",
			existing:  map[string]string{"/calendar_events": `{"data":[{"id":"e1","attributes":{"summary":"Trip","starts_at":"2026-10-01T11:00:00Z"},"relationships":{"categories":{"data":[]}}}]}`},
			data:      ExportData{CalendarEvents: []lib.CalendarEvent{{Title: "Trip", StartAt: start}}},
			want:      exportResourceCalendar,
			wantPosts: 1,
		},
		{
			name:     "bounty whose chore exists",
			existing: map[string]string{"/chores": `{"data":[{"id":"c9","attributes":{"summary":"Garage"}}]}`},
			data:     ExportData{Bounties: []lib.Bounty{{Chore: lib.Chore{Title: "Garage"}, Reward: lib.Reward{Title: "Ice cream"}}}},
			want:     exportResourceBounties,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, posts := skipExistingMock(t, tt.existing, "", tt.handle)
			captureStderr(func() {
				captureStdout(func() {
					if err := runImport(context.Background(), client, tt.data, map[string]bool{tt.want: true}, importTestToday, true); err != nil {
						t.Errorf("runImport: %v", err)
					}
				})
			})
			if *posts != tt.wantPosts {
				t.Errorf("POSTs = %d, want %d", *posts, tt.wantPosts)
			}
		})
	}
}

func TestExistingSittingKeys_IncludesLastDate(t *testing.T) {
	var dateMax string
	client := newMockClient(t, func(w http.ResponseWriter, r *http.Request) {
		dateMax = r.URL.Query().Get("date_max")
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"data":[]}`)
	})
	if _, err := existingSittingKeys(context.Background(), client, []lib.MealSitting{{Summary: "Dinner", Date: "2026-10-01"}}); err != nil {
		t.Fatal(err)
	}
	// The API treats date_max as exclusive.
	if dateMax != "2026-10-02" {
		t.Errorf("date_max = %q, want 2026-10-02", dateMax)
	}
}

func TestDateSpan(t *testing.T) {
	first, last := dateSpan([]string{"2026-10-05T10:00:00Z", "", "bad", "2026-10-01", "2026-10-09"})
	if first != "2026-10-01" || last != "2026-10-09" {
		t.Errorf("got %q to %q", first, last)
	}
	if first, last := dateSpan(nil); first != "" || last != "" {
		t.Errorf("empty input gave %q to %q", first, last)
	}
}

func TestAddDays(t *testing.T) {
	if got := addDays("2026-10-31", 1); got != "2026-11-01" {
		t.Errorf("addDays = %q", got)
	}
	if got := addDays("bad", 1); got != "bad" {
		t.Errorf("unparseable day should pass through, got %q", got)
	}
}

func TestFetchExistingSets_LookupDetails(t *testing.T) {
	t.Run("failed up-for-grabs query", func(t *testing.T) {
		client, _ := skipExistingMock(t, nil, "", func(r *http.Request) (string, bool) {
			return `{"data":[]}`, r.URL.Query().Get("include_up_for_grabs") != "true"
		})
		// The fallback frame body is not a chore list, so the query fails.
		if _, err := existingChoreTitles(context.Background(), client, ExportData{}); err == nil {
			t.Error("expected the up-for-grabs failure to be returned")
		}
	})

	t.Run("no dates means no lookup", func(t *testing.T) {
		client := newMockClient(t, func(w http.ResponseWriter, r *http.Request) {
			t.Errorf("unexpected request: %s", r.URL.Path)
		})
		if got, err := existingSittingKeys(context.Background(), client, []lib.MealSitting{{Summary: "x"}}); got != nil || err != nil {
			t.Errorf("sittings: got %v, %v", got, err)
		}
		if got, err := existingEventKeys(context.Background(), client, []lib.CalendarEvent{{Title: "x"}}); got != nil || err != nil {
			t.Errorf("events: got %v, %v", got, err)
		}
	})

	t.Run("failed frame lookup", func(t *testing.T) {
		client := newMockClient(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		})
		events := []lib.CalendarEvent{{Title: "x", StartAt: importTestToday + "T10:00:00Z"}}
		if _, err := existingEventKeys(context.Background(), client, events); err == nil {
			t.Error("expected the frame failure to be returned")
		}
	})

	t.Run("titles recorded for lists recipes and routines", func(t *testing.T) {
		client, _ := skipExistingMock(t, map[string]string{
			"/lists":         `{"data":[{"id":"l1","type":"list","attributes":{"label":"Groceries"}}]}`,
			"/meals/recipes": `{"data":[{"id":"r1","type":"meal_recipe","attributes":{"summary":"Tacos"}}]}`,
			"/chores":        `{"data":[{"id":"7","attributes":{"summary":"Brush","routine":true,"recurrence_set":["RRULE:FREQ=DAILY;BYHOUR=6"]}}]}`,
		}, "", nil)
		want := map[string]bool{exportResourceLists: true, exportResourceRecipes: true, exportResourceRoutines: true}
		s, err := fetchExistingSets(context.Background(), client, ExportData{}, want)
		if err != nil {
			t.Fatal(err)
		}
		if !s.lists["Groceries"] || !s.recipes["Tacos"] || !s.routines["Brush"] {
			t.Errorf("sets = %+v", s)
		}
	})
}

func TestRunImportDryRunSkipExisting(t *testing.T) {
	data := ExportData{Rewards: []lib.Reward{{Title: "Old", CategoryID: "1"}, {Title: "New", CategoryID: "1"}}}
	want := map[string]bool{exportResourceRewards: true}
	existing := map[string]string{"/rewards": `{"data":[{"id":"1","type":"reward","attributes":{"name":"Old","title":"Old"}}]}`}

	client, posts := skipExistingMock(t, existing, "", nil)
	var err error
	out := captureStdout(func() {
		err = runImportDryRunOnFrame(context.Background(), client, data, want, importTestToday, true)
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(out, "1 items (1 already on the frame)") {
		t.Errorf("expected one to create and one skipped, got: %s", out)
	}
	if *posts != 0 {
		t.Errorf("dry run made %d POSTs", *posts)
	}
}

func TestRunImportDryRunSkipExisting_LookupFailure(t *testing.T) {
	data := ExportData{Rewards: []lib.Reward{{Title: "R", CategoryID: "1"}}}
	want := map[string]bool{exportResourceRewards: true}

	client, _ := skipExistingMock(t, nil, "/rewards", nil)
	var err error
	out := captureStdout(func() {
		err = runImportDryRunOnFrame(context.Background(), client, data, want, importTestToday, true)
	})
	if err == nil || !strings.Contains(err.Error(), "checking existing") {
		t.Fatalf("error = %v, want a checking existing error", err)
	}
	if strings.Contains(out, "Dry run") {
		t.Errorf("must not print a preview after a failed lookup, got: %s", out)
	}
}

func TestCountExisting(t *testing.T) {
	data := ExportData{
		Chores:         []lib.Chore{{ID: "c1", Title: "C", DueDate: importTestToday}, {ID: "c2", Title: "C2", DueDate: importTestToday}},
		Rewards:        []lib.Reward{{Title: "R"}},
		Lists:          []lib.List{{Title: "L"}},
		Recipes:        []lib.Recipe{{Title: "Rc"}},
		MealSittings:   []lib.MealSitting{{Summary: "S", Date: importTestToday}},
		CalendarEvents: []lib.CalendarEvent{{Title: "E", StartAt: importTestToday + "T10:00:00Z"}},
		Routines:       []lib.Routine{{Title: "Rt"}},
		Bounties:       []lib.Bounty{{Chore: lib.Chore{Title: "C"}}},
		Photos:         []PhotoExport{{}},
	}
	existing := existingSets{
		chores:   map[string]bool{"C": true},
		rewards:  map[string]bool{"R": true},
		lists:    map[string]bool{"L": true},
		recipes:  map[string]bool{"Rc": true},
		routines: map[string]bool{"Rt": true},
		sittings: map[string]bool{sittingKey("S", importTestToday): true},
		events:   map[string]bool{eventKey("E", importTestToday+"T10:00:00Z"): true},
	}

	got := countExisting(data, existing, importTestToday)
	for _, r := range []string{
		exportResourceChores, exportResourceRewards, exportResourceLists, exportResourceRecipes,
		exportResourceSittings, exportResourceCalendar, exportResourceRoutines, exportResourceBounties,
	} {
		if got[r] != 1 {
			t.Errorf("%s: got %d skipped, want 1", r, got[r])
		}
	}
	if got[exportResourcePhotos] != 0 {
		t.Errorf("photos are always created, got %d skipped", got[exportResourcePhotos])
	}
}

func TestExistingChoreTitles_Window(t *testing.T) {
	today := time.Now().Format(lib.DateFormat)
	oneYear := time.Now().AddDate(1, 0, 0).Format(lib.DateFormat)
	tests := []struct {
		name      string
		data      ExportData
		wantAfter string
		wantLast  string
	}{
		{name: "no exported chores starts today", wantAfter: today, wantLast: oneYear},
		{
			name:      "overdue chore pulls the start back",
			data:      ExportData{Chores: []lib.Chore{{DueDate: "2020-01-02"}}},
			wantAfter: "2020-01-02",
			wantLast:  oneYear,
		},
		{
			name:      "bounty chores count",
			data:      ExportData{Bounties: []lib.Bounty{{Chore: lib.Chore{DueDate: "2020-03-04"}}}},
			wantAfter: "2020-03-04",
			wantLast:  oneYear,
		},
		{
			name:      "far-future chore pushes the end out",
			data:      ExportData{Chores: []lib.Chore{{DueDate: "2099-05-06"}}},
			wantAfter: today,
			wantLast:  "2099-05-06",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var after, before string
			client, _ := skipExistingMock(t, nil, "", func(r *http.Request) (string, bool) {
				after, before = r.URL.Query().Get("after"), r.URL.Query().Get("before")
				return `{"data":[]}`, true
			})
			if _, err := existingChoreTitles(context.Background(), client, tt.data); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if after != tt.wantAfter || before != tt.wantLast {
				t.Errorf("window = %s..%s, want %s..%s", after, before, tt.wantAfter, tt.wantLast)
			}
		})
	}
}
