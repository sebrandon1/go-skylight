package cmd

import (
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func TestResolveDate(t *testing.T) {
	sat := time.Date(2026, 12, 26, 22, 30, 0, 0, time.Local) // a Saturday, late evening
	mon := time.Date(2026, 12, 21, 9, 0, 0, 0, time.Local)   // a Monday
	mar31 := time.Date(2026, 3, 31, 12, 0, 0, 0, time.Local)
	cases := []struct {
		input string
		now   time.Time
		want  string
	}{
		{"2026-12-24", sat, "2026-12-24"},
		{"today", sat, "2026-12-26"},
		{"TODAY", sat, "2026-12-26"},
		{"tomorrow", sat, "2026-12-27"},
		{"yesterday", sat, "2026-12-25"},
		{"+3d", sat, "2026-12-29"},
		{"-7d", sat, "2026-12-19"},
		{"+2w", sat, "2027-01-09"},
		{"-1m", sat, "2026-11-26"},
		{"-1m", mar31, "2026-02-28"}, // month end clamps
		{"+1m", time.Date(2027, 1, 31, 0, 0, 0, 0, time.Local), "2027-02-28"},
		{"-12m", mar31, "2025-03-31"},
		{"mon", sat, "2026-12-28"},
		{"monday", sat, "2026-12-28"},
		{"sat", sat, "2026-12-26"}, // the next occurrence counts today
		{"mon", mon, "2026-12-21"},
		{"sun", mon, "2026-12-27"},
		{"last-mon", mon, "2026-12-14"}, // strictly before today
		{"last-fri", sat, "2026-12-25"},
		{"last-saturday", sat, "2026-12-19"},
		{"week-start", sat, "2026-12-21"},
		{"week-start", mon, "2026-12-21"},
		{"week-start", time.Date(2026, 12, 27, 0, 0, 0, 0, time.Local), "2026-12-21"}, // Sunday ends the ISO week
		{"month-start", sat, "2026-12-01"},
	}
	for _, tc := range cases {
		t.Run(tc.input+"_"+tc.now.Format("2006-01-02"), func(t *testing.T) {
			got, err := resolveDate(tc.input, tc.now)
			if err != nil {
				t.Fatalf("resolveDate(%q): %v", tc.input, err)
			}
			if got != tc.want {
				t.Errorf("resolveDate(%q) at %s = %s, want %s", tc.input, tc.now.Format(time.DateOnly), got, tc.want)
			}
		})
	}
}

func TestResolveDate_Invalid(t *testing.T) {
	for _, input := range []string{"soon", "2026-13-01", "12/24/2026", "+3", "3d", "+3y", "last-", "last-today", "next-mon", ""} {
		t.Run(input, func(t *testing.T) {
			_, err := resolveDate(input, time.Now())
			if err == nil {
				t.Fatalf("resolveDate(%q): expected an error", input)
			}
			if !strings.Contains(err.Error(), "YYYY-MM-DD") || !strings.Contains(err.Error(), "-7d") {
				t.Errorf("error should list the accepted forms, got %q", err)
			}
		})
	}
}

func TestResolveDateFlags(t *testing.T) {
	origNow := dateNow
	dateNow = func() time.Time { return time.Date(2026, 12, 26, 12, 0, 0, 0, time.Local) }
	t.Cleanup(func() { dateNow = origNow })

	setFlag(t, choreListCmd, "after", "-7d")
	setFlag(t, choreListCmd, "before", "today")
	if err := resolveDateFlags(choreListCmd); err != nil {
		t.Fatalf("resolveDateFlags: %v", err)
	}
	if choreAfter != "2026-12-19" || choreBefore != "2026-12-26" {
		t.Errorf("want after 2026-12-19 and before 2026-12-26, got %q and %q", choreAfter, choreBefore)
	}

	setFlag(t, choreListCmd, "after", "soon")
	err := resolveDateFlags(choreListCmd)
	if err == nil || !strings.Contains(err.Error(), "--after") {
		t.Errorf("want an --after error for \"soon\", got %v", err)
	}
}

// TestResolveDateFlags_BareWeek keeps `chore list --week` (NoOptDefVal
// "current") meaning the current week instead of failing as a bad date.
func TestResolveDateFlags_BareWeek(t *testing.T) {
	setFlag(t, choreListCmd, "week", "current")
	if err := resolveDateFlags(choreListCmd); err != nil {
		t.Fatalf("resolveDateFlags with --week current: %v", err)
	}
	if choreWeek != "current" {
		t.Errorf("--week: want current, got %q", choreWeek)
	}
}

// TestDateFlagsAreRegistered guards the choke point: every flag whose help
// mentions YYYY-MM-DD as a bare date must be registered with dateFlagVar.
func TestDateFlagsAreRegistered(t *testing.T) {
	count := 0
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		c.Flags().VisitAll(func(f *pflag.Flag) {
			if !strings.Contains(f.Usage, "YYYY-MM-DD") || strings.Contains(f.Usage, "THH") {
				return
			}
			count++
			if f.Annotations[annotationDateFlag] == nil {
				t.Errorf("%s --%s takes a date but isn't registered with dateFlagVar", c.CommandPath(), f.Name)
			}
		})
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(rootCmd)
	if count < 30 {
		t.Errorf("expected at least 30 date flags, found %d", count)
	}
}

// TestInvalidRelativeDateFailsBeforeLogin runs the whole pre-run: a bad date
// must fail before authentication or any API call.
func TestInvalidRelativeDateFailsBeforeLogin(t *testing.T) {
	origConfig := configPath
	t.Cleanup(func() {
		configPath = origConfig
		f := analyticsCmd.Flags().Lookup("start-date")
		_ = f.Value.Set(f.DefValue)
		f.Changed = false
	})
	rootCmd.SetArgs([]string{"analytics", "--start-date", "soon", "--config", t.TempDir() + "/none"})
	err := rootCmd.Execute()
	if err == nil || !strings.Contains(err.Error(), `invalid --start-date: invalid date "soon"`) {
		t.Fatalf("want an invalid --start-date error, got %v", err)
	}
}
