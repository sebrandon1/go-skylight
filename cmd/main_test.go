//go:build !integration

package cmd

import (
	"fmt"
	"os"
	"testing"
)

// TestMain points HOME at an empty temp dir and clears SKYLIGHT_* variables,
// so no unit test can read the real ~/.skylight/config. Without this, a test
// that runs the root command without --config loads the developer's refresh
// token into the package globals, and a later test that reaches getClient
// refreshes it against the live API.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "skylight-cmd-test-home")
	if err != nil {
		fmt.Fprintln(os.Stderr, "creating temp HOME:", err)
		os.Exit(1)
	}
	if err := os.Setenv("HOME", home); err != nil {
		fmt.Fprintln(os.Stderr, "setting HOME:", err)
		os.Exit(1)
	}
	for _, key := range []string{
		"SKYLIGHT_EMAIL", "SKYLIGHT_PASSWORD", "SKYLIGHT_TOKEN", "SKYLIGHT_USER_ID",
		"SKYLIGHT_FRAME_ID", "SKYLIGHT_REFRESH_TOKEN", "SKYLIGHT_DEVICE_FINGERPRINT",
	} {
		_ = os.Unsetenv(key)
	}
	code := m.Run()
	_ = os.RemoveAll(home)
	os.Exit(code)
}
