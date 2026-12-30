package cmd

import (
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/sebrandon1/go-skylight/lib"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var testProfiles = []lib.Category{
	{ID: "6750001", Name: "Sam"},
	{ID: "6750002", Name: "Alex"},
	{ID: "6750003", Name: "Parents"},
	{ID: "6750009", Name: "Twin"},
	{ID: "6750010", Name: "twin"},
}

func TestResolveProfileName(t *testing.T) {
	cases := []struct {
		in, want, wantErr string
	}{
		{"6750001", "6750001", ""},
		{"42", "42", ""}, // numeric values are IDs even if unknown
		{"", "", ""},
		{"sam", "6750001", ""},
		{"  ALEX ", "6750002", ""},
		{"sa", "", `no profile named "sa". Profiles: Sam (6750001), Alex (6750002)`},
		{"twin", "", `"twin" matches 2 profiles: 6750009, 6750010; use the ID`},
	}
	for _, tc := range cases {
		t.Run(tc.in, func(t *testing.T) {
			got, err := resolveProfileName(tc.in, testProfiles)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("resolveProfileName(%q) error = %v, want %q", tc.in, err, tc.wantErr)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Errorf("resolveProfileName(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
			}
		})
	}
	if _, err := resolveProfileName("sam", nil); err == nil || !strings.Contains(err.Error(), "no profiles") {
		t.Errorf("no profiles: got %v", err)
	}
}

// profilesHandler serves the test profiles and counts the category calls.
func profilesHandler(calls *atomic.Int32) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if !strings.HasSuffix(r.URL.Path, "/categories") {
			http.Error(w, "unexpected request "+r.URL.Path, http.StatusTeapot)
			return
		}
		calls.Add(1)
		var b strings.Builder
		for i, c := range testProfiles {
			if i > 0 {
				b.WriteString(",")
			}
			fmt.Fprintf(&b, `{"id":%q,"attributes":{"label":%q}}`, c.ID, c.Name)
		}
		fmt.Fprintf(w, `{"data":[%s]}`, b.String())
	}
}

// TestResolveProfileFlags_EveryCommandGroup sets a name on a profile flag of
// each command group and checks it is rewritten to the ID.
func TestResolveProfileFlags_EveryCommandGroup(t *testing.T) {
	cases := []struct {
		cmd   *cobra.Command
		flag  string
		value string
		want  string
	}{
		{choreListCmd, "assignee-id", "sam", "6750001"},
		{choreCreateCmd, "assignee-ids", "sam,Alex", "[6750001,6750002]"},
		{choreStreakCmd, "assignee-id", "Alex", "6750002"},
		{calendarCreateCmd, flagCategoryID, "sam,6750002", "[6750001,6750002]"},
		{rewardListCmd, "assignee-id", "parents", "6750003"},
		{rewardCreateCmd, "category-ids", "alex", "[6750002]"},
		{rewardRemoveStarsCmd, "assignee-id", "Sam", "6750001"},
		{routineListCmd, "assignee-id", "sam", "6750001"},
		{routineCreateCmd, "category-id", "sam", "6750001"},
		{bountyCreateCmd, "assignee-id", "sam", "6750001"},
		{rotationCreateCmd, "assignee-ids", "sam,alex", "[6750001,6750002]"},
		{buddyCharacterGetCmd, flagCategoryID, "alex", "6750002"},
		{categoryUpdateCmd, "category-id", "Parents", "6750003"},
		{profileUpdateCmd, "profile-id", "sam", "6750001"},
		{magicImportCreateCmd, flagCategoryID, "sam", "[6750001]"},
	}
	for _, tc := range cases {
		t.Run(tc.cmd.CommandPath()+"_"+tc.flag, func(t *testing.T) {
			var calls atomic.Int32
			newCmdTestClient(t, profilesHandler(&calls))
			profileCategoriesClient = nil
			setFlag(t, tc.cmd, tc.flag, tc.value)

			if err := resolveProfileFlags(tc.cmd); err != nil {
				t.Fatalf("resolveProfileFlags: %v", err)
			}
			if got := tc.cmd.Flags().Lookup(tc.flag).Value.String(); got != tc.want {
				t.Errorf("--%s %s resolved to %s, want %s", tc.flag, tc.value, got, tc.want)
			}
			if calls.Load() != 1 {
				t.Errorf("category calls = %d, want 1", calls.Load())
			}
		})
	}
}

func TestResolveProfileFlags_NumericMakesNoCall(t *testing.T) {
	var calls atomic.Int32
	newCmdTestClient(t, profilesHandler(&calls))
	profileCategoriesClient = nil
	setFlag(t, choreCreateCmd, "assignee-ids", "6750001,6750002")
	setFlag(t, choreCreateCmd, "assignee-id", "6750001")
	if err := resolveProfileFlags(choreCreateCmd); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 0 {
		t.Errorf("numeric IDs made %d category calls, want 0", calls.Load())
	}
}

func TestResolveProfileFlags_OneCallForSeveralFlags(t *testing.T) {
	var calls atomic.Int32
	newCmdTestClient(t, profilesHandler(&calls))
	profileCategoriesClient = nil
	setFlag(t, choreUpdateCmd, "assignee-id", "sam")
	setFlag(t, choreUpdateCmd, "assignee-ids", "sam,alex,parents")
	if err := resolveProfileFlags(choreUpdateCmd); err != nil {
		t.Fatal(err)
	}
	// Rendering a table afterwards reuses the same list too.
	loadCatNames(choreUpdateCmd.Context(), autoClient)
	if calls.Load() != 1 {
		t.Errorf("category calls = %d, want 1", calls.Load())
	}
}

func TestResolveProfileFlags_UnknownNameFailsBeforeWrites(t *testing.T) {
	var calls atomic.Int32
	newCmdTestClient(t, profilesHandler(&calls)) // any non-category request fails
	profileCategoriesClient = nil
	setFlag(t, choreCreateCmd, "assignee-id", "nobody")
	err := resolveProfileFlags(choreCreateCmd)
	if err == nil || !strings.Contains(err.Error(), `--assignee-id: no profile named "nobody". Profiles: Sam (6750001)`) {
		t.Errorf("want an unknown-name error listing the profiles, got %v", err)
	}
	if code := ExitCode(err); code != exitUsage {
		t.Errorf("exit code = %d, want %d (usage error)", code, exitUsage)
	}
}

func TestResolveProfileFlags_DryRunShowsResolution(t *testing.T) {
	var calls atomic.Int32
	newCmdTestClient(t, profilesHandler(&calls))
	profileCategoriesClient = nil
	origDry := dryRun
	dryRun = true
	t.Cleanup(func() { dryRun = origDry })
	setFlag(t, rewardRemoveStarsCmd, "assignee-id", "sam")
	stderr := captureStderr(func() {
		if err := resolveProfileFlags(rewardRemoveStarsCmd); err != nil {
			t.Error(err)
		}
	})
	if !strings.Contains(stderr, "--assignee-id sam: Sam (6750001)") {
		t.Errorf("dry run should show the resolved profile, got %q", stderr)
	}
}

func TestAtoiIDs(t *testing.T) {
	if got, err := atoiIDs([]string{"1", " 2"}); err != nil || len(got) != 2 || got[1] != 2 {
		t.Errorf("atoiIDs = %v, %v", got, err)
	}
	if _, err := atoiIDs([]string{"x"}); err == nil {
		t.Error("expected an error for a non-numeric ID")
	}
}

// TestProfileFlagsAreRegistered guards the choke point: every flag that takes
// a profile must accept names. Meal categories are not profiles.
func TestProfileFlagsAreRegistered(t *testing.T) {
	names := map[string]bool{"assignee-id": true, "assignee-ids": true, "category-id": true, "category-ids": true, "profile-id": true}
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		if !strings.HasPrefix(c.CommandPath(), "skylight meal") {
			c.Flags().VisitAll(func(f *pflag.Flag) {
				if names[f.Name] && f.Annotations[annotationProfileFlag] == nil {
					t.Errorf("%s --%s takes a profile but doesn't accept names (use profileFlagVar)", c.CommandPath(), f.Name)
				}
			})
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(rootCmd)
}
