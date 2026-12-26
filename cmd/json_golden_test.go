package cmd

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// The JSON printed by commands is a contract with scripts: fields may be added,
// but removing or renaming one is a breaking change (#626). These golden tests
// fail when a command's JSON shape changes. After an intended change, rewrite
// the files with:
//
//	go test ./cmd -run TestJSONGolden -update
var updateGolden = flag.Bool("update", false, "rewrite cmd/testdata/json/*.golden from the current output")

// goldenDateRE matches the dates and timestamps that depend on when the test
// runs (status, home and export default to windows around today), so the
// golden files only pin the shape and the fixed values.
var goldenDateRE = regexp.MustCompile(`\d{4}-\d{2}-\d{2}(T\d{2}:\d{2}(:\d{2}(\.\d+)?)?(Z|[+-]\d{2}:\d{2})?)?`)

// goldenAnalyticsHandler serves two profiles with chores in the window, so the
// analytics golden file pins category_id, points_earned and point_balance.
func goldenAnalyticsHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/categories"):
			fmt.Fprint(w, `{"data":[{"id":"1","attributes":{"label":"Sam"}},{"id":"2","attributes":{"label":"Alex"}}]}`)
		case strings.HasSuffix(r.URL.Path, "/chores"):
			fmt.Fprint(w, `{"data":[
				{"id":"c1","attributes":{"summary":"Dishes","status":"complete","reward_points":3},"relationships":{"category":{"data":{"id":"1","type":"category"}}}},
				{"id":"c2","attributes":{"summary":"Dishes","status":"complete","reward_points":2},"relationships":{"category":{"data":{"id":"1","type":"category"}}}},
				{"id":"c3","attributes":{"summary":"Trash","status":"pending","reward_points":5},"relationships":{"category":{"data":{"id":"1","type":"category"}}}},
				{"id":"c4","attributes":{"summary":"Trash","status":"pending","reward_points":5},"relationships":{"category":{"data":{"id":"2","type":"category"}}}}
			]}`)
		case strings.HasSuffix(r.URL.Path, "/rewards"):
			fmt.Fprint(w, `{"data":[{"id":"r1","attributes":{"name":"Ice cream","point_value":10,"redeemed_at":"2026-12-15T10:00:00Z"}}]}`)
		case strings.HasSuffix(r.URL.Path, "/reward_points"):
			fmt.Fprint(w, `[{"category_id":1,"current_point_balance":12},{"category_id":2,"current_point_balance":4}]`)
		case strings.HasSuffix(r.URL.Path, "/calendar_events"):
			fmt.Fprint(w, `{"data":[]}`)
		default:
			fmt.Fprint(w, `{"data":{"id":"test-frame","attributes":{"name":"Kitchen","timezone":"UTC"}}}`)
		}
	}
}

// resetFlagForTest clears a flag another test may have left set (pflag marks a
// Set flag as changed for the rest of the process).
func resetFlagForTest(t *testing.T, c *cobra.Command, name string) {
	t.Helper()
	f := c.Flags().Lookup(name)
	if f == nil {
		t.Fatalf("flag --%s not found on %s", name, c.CommandPath())
	}
	orig, origChanged := f.Value.String(), f.Changed
	_ = f.Value.Set(f.DefValue)
	f.Changed = false
	t.Cleanup(func() {
		_ = f.Value.Set(orig)
		f.Changed = origChanged
	})
}

func TestJSONGolden(t *testing.T) {
	cases := []struct {
		name    string
		handler http.HandlerFunc
		cmd     *cobra.Command
		setup   func(t *testing.T)
		// fixedDates leaves dates alone; the other commands default to a
		// window around today, so their dates are masked.
		fixedDates bool
	}{
		{name: "reward_points", handler: goldenAnalyticsHandler(), cmd: rewardPointsCmd},
		{
			name: "analytics", handler: goldenAnalyticsHandler(), cmd: analyticsCmd, fixedDates: true,
			setup: func(t *testing.T) {
				setFlag(t, analyticsCmd, "start-date", "2026-12-14")
				setFlag(t, analyticsCmd, "end-date", "2026-12-20")
			},
		},
		{
			name: "chore_list", handler: choreMockHandler(), cmd: choreListCmd,
			setup: func(t *testing.T) { resetFlagForTest(t, choreListCmd, "week") },
		},
		{name: "status", handler: statusMockHandler(), cmd: statusCmd},
		{
			name: "home", handler: homeMockHandler(), cmd: homeCmd,
			setup: func(t *testing.T) {
				orig := [4]bool{homeNoTasks, homeNoLists, homeNoMeals, homeNoRoutines}
				homeNoTasks, homeNoLists, homeNoMeals, homeNoRoutines = false, false, false, false
				t.Cleanup(func() { homeNoTasks, homeNoLists, homeNoMeals, homeNoRoutines = orig[0], orig[1], orig[2], orig[3] })
			},
		},
		{
			name: "export", handler: exportMockHandler(), cmd: exportCmd,
			setup: func(t *testing.T) {
				origFile, origResources, origDays := exportOutputFile, exportResources, exportDays
				exportOutputFile, exportResources, exportDays = "", resourceAll, 7
				t.Cleanup(func() { exportOutputFile, exportResources, exportDays = origFile, origResources, origDays })
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			newCmdTestClient(t, tc.handler)
			origFormat := outputFormat
			outputFormat = outputJSON
			t.Cleanup(func() { outputFormat = origFormat })
			if tc.setup != nil {
				tc.setup(t)
			}

			var runErr error
			out := captureStdout(func() { runErr = tc.cmd.RunE(tc.cmd, nil) })
			if runErr != nil {
				t.Fatalf("%s: %v", tc.cmd.CommandPath(), runErr)
			}
			got := out
			if !tc.fixedDates {
				got = goldenDateRE.ReplaceAllString(out, "<date>")
			}

			path := filepath.Join("testdata", "json", tc.name+".golden")
			if *updateGolden {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("reading %s (run with -update to create it): %v", path, err)
			}
			if got != string(want) {
				t.Errorf("%s JSON changed. Removing or renaming a field breaks scripts; if the change is intended, "+
					"run `go test ./cmd -run TestJSONGolden -update` and add a CHANGELOG entry.\n--- got\n%s\n--- want\n%s",
					tc.cmd.CommandPath(), got, want)
			}
		})
	}
}
