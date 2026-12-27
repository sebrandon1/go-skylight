package cmd

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sebrandon1/go-skylight/lib"
	"github.com/spf13/cobra"
)

// completionFixture is an API serving a few resources and an OAuth server
// that counts exchanges, with a config file naming a frame.
type completionFixture struct {
	exchanges atomic.Int32
	requests  atomic.Int32
	delay     time.Duration
	fail      bool
}

func newCompletionFixture(t *testing.T, config string) *completionFixture {
	t.Helper()
	resetAuthState(t)
	origFrame := frameID
	frameID = ""
	t.Cleanup(func() { frameID = origFrame })
	t.Setenv(cfgRefreshToken, "")
	t.Setenv(cfgFrameID, "")
	t.Setenv(cfgToken, "")
	t.Setenv(cfgUserID, "")

	f := &completionFixture{}
	oauth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		f.exchanges.Add(1)
		w.WriteHeader(http.StatusBadRequest)
	}))
	t.Cleanup(oauth.Close)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.requests.Add(1)
		time.Sleep(f.delay)
		if f.fail {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/rewards"):
			fmt.Fprint(w, `{"data":[{"id":"r1","type":"reward","attributes":{"name":"Movie night","point_value":20}},{"id":"r2","type":"reward","attributes":{"name":"Ice cream","point_value":5}}]}`)
		case strings.HasSuffix(r.URL.Path, "/categories"):
			fmt.Fprint(w, `{"data":[{"id":"6750001","attributes":{"label":"Sam"}},{"id":"6750002","attributes":{"label":"Alex"}}]}`)
		case strings.HasSuffix(r.URL.Path, "/lists/11"):
			fmt.Fprint(w, `{"data":{"id":"11","type":"list","attributes":{"label":"Groceries"}},"included":[{"id":"i1","type":"list_item","attributes":{"label":"Milk","status":"pending"}}]}`)
		default:
			fmt.Fprint(w, `{"data":[]}`)
		}
	}))
	t.Cleanup(api.Close)
	origOAuth, origURL := lib.OAuthURL, lib.SkylightURL
	lib.OAuthURL, lib.SkylightURL = oauth.URL, api.URL
	t.Cleanup(func() { lib.OAuthURL, lib.SkylightURL = origOAuth, origURL })

	configPath = filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

const refreshConfig = "SKYLIGHT_REFRESH_TOKEN=refresh-0\nSKYLIGHT_DEVICE_FINGERPRINT=fp\nSKYLIGHT_FRAME_ID=f1\n"

// complete runs "skylight __complete args..." and returns the candidate lines
// and whatever reached stderr.
func complete(t *testing.T, args ...string) (candidates []string, stderr string) {
	t.Helper()
	registerIDFlagCompletions(rootCmd)
	autoClient = nil
	var out bytes.Buffer
	rootCmd.SetArgs(append([]string{cobra.ShellCompRequestCmd}, args...))
	rootCmd.SetOut(&out)
	t.Cleanup(func() { rootCmd.SetOut(nil); rootCmd.SetArgs(nil) })
	stderr = captureStderr(func() {
		if err := rootCmd.Execute(); err != nil {
			t.Errorf("__complete %v: %v", args, err)
		}
	})
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if line != "" && !strings.HasPrefix(line, ":") {
			candidates = append(candidates, line)
		}
	}
	return candidates, stderr
}

func cacheSession(t *testing.T) {
	t.Helper()
	saveSessionCache(&lib.OAuthTokenResponse{AccessToken: "access-1", ExpiresIn: 3600}, "refresh-0")
}

func TestIDCompletion_UsesCachedSessionWithoutExchanging(t *testing.T) {
	f := newCompletionFixture(t, refreshConfig)
	cacheSession(t)
	for range 3 {
		got, stderr := complete(t, "reward", "redeem", "--reward-id", "")
		want := []string{"r1\tMovie night (20 pts)", "r2\tIce cream (5 pts)"}
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("candidates = %q, want %q", got, want)
		}
		if strings.Contains(stderr, "rror") {
			t.Errorf("stderr = %q", stderr)
		}
	}
	if f.exchanges.Load() != 0 {
		t.Errorf("completion made %d token exchanges, want 0", f.exchanges.Load())
	}
}

func TestIDCompletion_FiltersByPrefixAndCompletesListElements(t *testing.T) {
	newCompletionFixture(t, refreshConfig)
	cacheSession(t)
	if got, _ := complete(t, "reward", "redeem", "--reward-id", "r2"); len(got) != 1 || !strings.HasPrefix(got[0], "r2\t") {
		t.Errorf("prefix r2: %q", got)
	}
	got, _ := complete(t, "rotation", "create", "--assignee-ids", "6750001,")
	want := []string{"6750001,6750001\tSam", "6750001,6750002\tAlex"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("list element: %q, want %q", got, want)
	}
}

func TestIDCompletion_ItemsScopedByListID(t *testing.T) {
	f := newCompletionFixture(t, refreshConfig)
	cacheSession(t)
	if got, _ := complete(t, "list", "update-item", "--item-id", ""); len(got) != 0 || f.requests.Load() != 0 {
		t.Errorf("without --list-id: %q after %d requests, want nothing", got, f.requests.Load())
	}
	if got, _ := complete(t, "list", "update-item", "--list-id", "11", "--item-id", ""); len(got) != 1 || got[0] != "i1\tMilk" {
		t.Errorf("items of list 11: %q", got)
	}
}

func TestIDCompletion_TokenAndUserID(t *testing.T) {
	newCompletionFixture(t, "SKYLIGHT_TOKEN=tok\nSKYLIGHT_USER_ID=u1\nSKYLIGHT_FRAME_ID=f1\n")
	if got, _ := complete(t, "chore", "create", "--assignee-id", ""); len(got) != 2 {
		t.Errorf("profiles: %q", got)
	}
}

// TestIDCompletion_FailuresCompleteNothing covers the cases where a TAB must
// stay silent and make no login attempt.
func TestIDCompletion_FailuresCompleteNothing(t *testing.T) {
	cases := []struct {
		name   string
		config string
		cache  bool
		setup  func(f *completionFixture)
	}{
		{"no saved session", refreshConfig, false, nil},
		{"no credentials", "SKYLIGHT_FRAME_ID=f1\n", false, nil},
		{"no frame", "SKYLIGHT_TOKEN=tok\nSKYLIGHT_USER_ID=u1\n", false, nil},
		{"server error", refreshConfig, true, func(f *completionFixture) { f.fail = true }},
		{"deadline", refreshConfig, true, func(f *completionFixture) { f.delay = 300 * time.Millisecond }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newCompletionFixture(t, tc.config)
			if tc.cache {
				cacheSession(t)
			}
			if tc.setup != nil {
				tc.setup(f)
			}
			orig := completionTimeout
			completionTimeout = 100 * time.Millisecond
			t.Cleanup(func() { completionTimeout = orig })

			start := time.Now()
			got, stderr := complete(t, "reward", "redeem", "--reward-id", "")
			if len(got) != 0 {
				t.Errorf("candidates = %q, want none", got)
			}
			if strings.Contains(stderr, "rror") || strings.Contains(stderr, "warning") {
				t.Errorf("stderr noise: %q", stderr)
			}
			if f.exchanges.Load() != 0 {
				t.Errorf("%d token exchanges, want 0", f.exchanges.Load())
			}
			if elapsed := time.Since(start); elapsed > time.Second {
				t.Errorf("took %v, want the deadline to cut it short", elapsed)
			}
		})
	}
}

func TestIDCompletion_Registered(t *testing.T) {
	registerIDFlagCompletions(rootCmd)
	for _, path := range [][]string{
		{"chore", "complete", "chore-id"}, {"reward", "redeem", "reward-id"}, {"list", "add-item", "list-id"},
		{"list", "update-item", "item-id"}, {"calendar", "update", "event-id"}, {"meal", "update-recipe", "recipe-id"},
		{"routine", "update", "routine-id"}, {"chore", "create", "assignee-id"}, {"calendar", "create", "category-id"},
		{"reward", "create", "category-ids"}, {"profile", "update", "profile-id"},
	} {
		cmd, _, err := rootCmd.Find(path[:2])
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := cmd.GetFlagCompletionFunc(path[2]); !ok {
			t.Errorf("%v --%s has no completion", path[:2], path[2])
		}
	}
	// Meal categories aren't profiles.
	cmd, _, _ := rootCmd.Find([]string{"meal", "update-category"})
	if _, ok := cmd.GetFlagCompletionFunc("category-id"); ok {
		t.Error("meal --category-id should not complete profiles")
	}
}

func TestDescribe(t *testing.T) {
	if got := describe("1", "Dishes", "", "today"); got != "1\tDishes (today)" {
		t.Errorf("describe = %q", got)
	}
	if got := describe("1"); got != "1" {
		t.Errorf("describe without parts = %q", got)
	}
}
