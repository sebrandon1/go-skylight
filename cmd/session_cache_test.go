package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sebrandon1/go-skylight/lib"
)

// sessionFixture is a single-use OAuth server plus an API that accepts only
// the newest access token, with a config file holding the first refresh token.
type sessionFixture struct {
	exchanges atomic.Int32
	mu        sync.Mutex
	valid     string // the access token the API accepts
}

func newSessionFixture(t *testing.T) *sessionFixture {
	t.Helper()
	resetAuthState(t)
	f := &sessionFixture{}
	var current = "refresh-0"
	oauth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		f.mu.Lock()
		defer f.mu.Unlock()
		if r.PostForm.Get("refresh_token") != current {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"error":"invalid_grant"}`)
			return
		}
		n := f.exchanges.Add(1)
		current = fmt.Sprintf("refresh-%d", n)
		f.valid = fmt.Sprintf("access-%d", n) // rotation revokes older access tokens
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"access_token":"access-%d","refresh_token":%q,"expires_in":3600}`, n, current)
	}))
	t.Cleanup(oauth.Close)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		ok := r.Header.Get("Authorization") == "Bearer "+f.valid
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"errors":["Invalid token"]}`)
			return
		}
		fmt.Fprint(w, `{"data":[]}`)
	}))
	t.Cleanup(api.Close)
	origOAuth, origURL, origClock := lib.OAuthURL, lib.SkylightURL, sessionClock
	lib.OAuthURL, lib.SkylightURL = oauth.URL, api.URL
	t.Cleanup(func() { lib.OAuthURL, lib.SkylightURL, sessionClock = origOAuth, origURL, origClock })
	t.Setenv(cfgRefreshToken, "")

	configPath = filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(configPath, []byte("SKYLIGHT_REFRESH_TOKEN=refresh-0\nSKYLIGHT_DEVICE_FINGERPRINT=fp\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

// run simulates one CLI invocation: load the config, then make one API call.
func (f *sessionFixture) run(t *testing.T) {
	t.Helper()
	autoClient, refreshToken, deviceFingerprint = nil, "", ""
	loadConfig()
	c, err := getClient()
	if err != nil {
		t.Fatalf("getClient: %v", err)
	}
	if _, err := c.ListRewards(context.Background(), "f1"); err != nil {
		t.Fatalf("ListRewards: %v", err)
	}
}

func readSessionCache(t *testing.T) sessionCache {
	t.Helper()
	path, err := sessionCachePath()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading session cache: %v", err)
	}
	var c sessionCache
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestSessionCache_ConsecutiveRunsExchangeOnce(t *testing.T) {
	f := newSessionFixture(t)
	f.run(t)
	f.run(t)
	f.run(t)
	if got := f.exchanges.Load(); got != 1 {
		t.Errorf("exchanges for three runs = %d, want 1", got)
	}

	path, _ := sessionCachePath()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("session cache mode = %04o, want 0600", perm)
	}
	c := readSessionCache(t)
	if c.AccessToken != "access-1" || c.RefreshTokenSHA256 != hashRefreshToken("refresh-1") {
		t.Errorf("cache = %+v, want access-1 bound to refresh-1", c)
	}
}

func TestSessionCache_ExpiredTokenRotates(t *testing.T) {
	f := newSessionFixture(t)
	f.run(t)
	// 3600s lifetime, minus the 60s margin: 59m30s later it is too close.
	sessionClock = func() time.Time { return time.Now().Add(59*time.Minute + 30*time.Second) }
	f.run(t)
	if got := f.exchanges.Load(); got != 2 {
		t.Errorf("exchanges = %d, want 2 once the cached token is near expiry", got)
	}
}

func TestSessionCache_RejectedTokenRefreshesOnceAndRewritesCache(t *testing.T) {
	f := newSessionFixture(t)
	f.run(t)
	// Another device revokes the cached token.
	f.mu.Lock()
	f.valid = "revoked-elsewhere"
	f.mu.Unlock()

	autoClient, refreshToken = nil, ""
	loadConfig()
	c, err := getClient()
	if err != nil {
		t.Fatalf("getClient: %v", err)
	}
	if got := f.exchanges.Load(); got != 1 {
		t.Fatalf("getClient with a cached token exchanged (%d exchanges)", got)
	}
	// The API now only accepts the next token the OAuth server issues.
	f.mu.Lock()
	f.valid = "access-2"
	f.mu.Unlock()
	if _, err := c.ListRewards(context.Background(), "f1"); err != nil {
		t.Fatalf("ListRewards after a 401: %v", err)
	}
	if got := f.exchanges.Load(); got != 2 {
		t.Errorf("exchanges = %d, want exactly one refresh for the 401", got)
	}
	if cache := readSessionCache(t); cache.AccessToken != "access-2" || cache.RefreshTokenSHA256 != hashRefreshToken("refresh-2") {
		t.Errorf("cache after the refresh = %+v, want access-2 bound to refresh-2", cache)
	}
}

func TestSessionCache_NewRefreshTokenInvalidatesCache(t *testing.T) {
	f := newSessionFixture(t)
	f.run(t)
	// After a new login or a config edit the refresh token differs, so the
	// hash no longer matches and the cache is ignored.
	if cachedAccessToken("some-other-refresh-token") != "" {
		t.Error("a cache bound to refresh-1 was returned for another refresh token")
	}
	if cachedAccessToken("refresh-1") != "access-1" {
		t.Error("the cache was not returned for its own refresh token")
	}
}

func TestSessionCache_FlagTokenBypassesCache(t *testing.T) {
	newSessionFixture(t)
	if sessionCacheEnabled("refresh-0", false) {
		t.Error("a --refresh-token value must not use the cache")
	}
	if !sessionCacheEnabled("refresh-0", true) {
		t.Error("a config-file token should use the cache")
	}
}

func TestSessionCache_EnvTokenBypassesCache(t *testing.T) {
	f := newSessionFixture(t)
	if err := os.WriteFile(configPath, []byte("SKYLIGHT_DEVICE_FINGERPRINT=fp\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(cfgRefreshToken, "refresh-0")
	if sessionCacheEnabled("refresh-0", true) {
		t.Fatal("a token only in SKYLIGHT_REFRESH_TOKEN must not use the cache")
	}
	f.run(t)
	if path, _ := sessionCachePath(); fileExists(path) {
		t.Error("a run with an environment token wrote the session cache")
	}
}

func TestSessionCache_InvalidGrantRemovesCache(t *testing.T) {
	newSessionFixture(t)
	saveSessionCache(&lib.OAuthTokenResponse{AccessToken: "a", ExpiresIn: 3600}, "refresh-0")
	// The server only accepts refresh-0, but the file now names a spent token.
	if err := os.WriteFile(configPath, []byte("SKYLIGHT_REFRESH_TOKEN=spent\nSKYLIGHT_DEVICE_FINGERPRINT=fp\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	session := &sessionState{enabled: true}
	if _, err := exchangeRefreshToken("spent", "fp", true, false, session); err == nil {
		t.Fatal("expected invalid_grant")
	}
	if path, _ := sessionCachePath(); fileExists(path) {
		t.Error("the session cache survived an invalid_grant")
	}
}

func TestSessionCache_ConcurrentRunsShareOneExchange(t *testing.T) {
	f := newSessionFixture(t)
	const runs = 8
	errs := make(chan error, runs)
	var wg sync.WaitGroup
	for range runs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := rotateRefreshToken("refresh-0", "fp", true)
			if err == nil {
				_, err = c.ListRewards(context.Background(), "f1")
			}
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("run failed: %v", err)
		}
	}
	// The first run rotates; the others find its access token in the cache
	// instead of rotating again and revoking it.
	if got := f.exchanges.Load(); got != 1 {
		t.Errorf("exchanges = %d, want 1", got)
	}
}

func TestSessionCache_TokenWithoutExpiryIsNotCached(t *testing.T) {
	newSessionFixture(t)
	saveSessionCache(&lib.OAuthTokenResponse{AccessToken: "a", ExpiresIn: 3600}, "r")
	saveSessionCache(&lib.OAuthTokenResponse{AccessToken: "b"}, "r")
	if path, _ := sessionCachePath(); fileExists(path) {
		t.Error("a token without expires_in replaced the cache instead of removing it")
	}
}

// TestLocalCommandsNeverAuthenticate fails if a command that doesn't need the
// API reaches the OAuth server.
func TestLocalCommandsNeverAuthenticate(t *testing.T) {
	resetAuthState(t)
	oauth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected OAuth request %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(oauth.Close)
	origOAuth := lib.OAuthURL
	lib.OAuthURL = oauth.URL
	t.Cleanup(func() { lib.OAuthURL = origOAuth })
	t.Setenv("HOME", t.TempDir()) // template commands read ~/.skylight/templates

	cfg := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(cfg, []byte("SKYLIGHT_REFRESH_TOKEN=refresh-0\nSKYLIGHT_DEVICE_FINGERPRINT=fp\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"completion", "zsh"},
		{"completion", "bash"},
		{"template", "list"},
		{"help"},
		{"--version"},
	} {
		t.Run(args[0], func(t *testing.T) {
			autoClient = nil
			rootCmd.SetArgs(append(args, "--config", cfg))
			rootCmd.SetOut(io.Discard)
			t.Cleanup(func() { rootCmd.SetOut(nil) })
			if err := rootCmd.Execute(); err != nil {
				t.Errorf("%v: %v", args, err)
			}
			if autoClient != nil {
				t.Errorf("%v built an API client", args)
			}
		})
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestSessionCache_CorruptCacheIsIgnored(t *testing.T) {
	f := newSessionFixture(t)
	path, err := sessionCachePath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := cachedAccessToken("refresh-0"); got != "" {
		t.Errorf("cachedAccessToken from a corrupt file = %q, want empty", got)
	}
	f.run(t) // falls back to an exchange and rewrites the cache
	if c := readSessionCache(t); c.AccessToken != "access-1" {
		t.Errorf("cache after recovering = %+v", c)
	}
}
