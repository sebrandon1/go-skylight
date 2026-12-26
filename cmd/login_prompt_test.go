package cmd

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebrandon1/go-skylight/lib"
)

// loginTestState isolates the package state a login run touches, with no
// terminal and a config file in a temp dir.
func loginTestState(t *testing.T) (configFile string) {
	t.Helper()
	resetAuthState(t)
	withHeadlessLoginServer(t)
	origSave, origStdinFlag, origFrame, origTTY, origPW, origReader, origFrames :=
		saveCredentials, passwordStdin, frameID, stdinIsTerminal, readHiddenPassword, loginStdin, loginFramesJSON
	t.Cleanup(func() {
		saveCredentials, passwordStdin, frameID, stdinIsTerminal, readHiddenPassword, loginStdin, loginFramesJSON =
			origSave, origStdinFlag, origFrame, origTTY, origPW, origReader, origFrames
		if f := loginCmd.Flags().Lookup("save"); f != nil {
			f.Changed = false
		}
	})
	saveCredentials, passwordStdin, frameID, loginStdin = false, false, "", nil
	email, password, deviceFingerprint = "", "", "fp-fixed"
	stdinIsTerminal = func() bool { return false }
	readHiddenPassword = func() (string, error) { t.Fatal("unexpected password prompt"); return "", nil }
	configPath = filepath.Join(t.TempDir(), "config")
	return configPath
}

func runLoginForTest(t *testing.T) (stdout string, err error) {
	t.Helper()
	stdout = captureStdout(func() {
		captureStderr(func() { err = loginCmd.RunE(loginCmd, nil) })
	})
	return stdout, err
}

func readConfig(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading config: %v", err)
	}
	return string(raw)
}

func TestLogin_PasswordStdin(t *testing.T) {
	cfg := loginTestState(t)
	email, passwordStdin, saveCredentials = "u@example.com", true, true
	mockStdin(t, "s3cret\n")

	if _, err := runLoginForTest(t); err != nil {
		t.Fatalf("login --password-stdin: %v", err)
	}
	if password != "s3cret" {
		t.Errorf("password = %q, want the trailing newline trimmed", password)
	}
	if !strings.Contains(readConfig(t, cfg), "SKYLIGHT_REFRESH_TOKEN=refresh1") {
		t.Error("refresh token not saved")
	}
}

func TestLogin_PasswordStdinEmpty(t *testing.T) {
	loginTestState(t)
	email, passwordStdin = "u@example.com", true
	mockStdin(t, "\n")
	if _, err := runLoginForTest(t); err == nil || !strings.Contains(err.Error(), "no password on stdin") {
		t.Errorf("want a no-password error, got %v", err)
	}
}

func TestLogin_PasswordAndPasswordStdinAreExclusive(t *testing.T) {
	cfg := loginTestState(t)
	t.Cleanup(func() {
		for _, name := range []string{"password", "email", "config"} {
			rootCmd.PersistentFlags().Lookup(name).Changed = false
		}
		loginCmd.Flags().Lookup("password-stdin").Changed = false
	})
	rootCmd.SetArgs([]string{"login", "--email", "u@example.com", "--password", "pw", "--password-stdin", "--config", cfg})
	var err error
	captureStdout(func() { err = rootCmd.Execute() })
	if err == nil || !strings.Contains(err.Error(), "mutually exclusive") {
		t.Errorf("want a mutually-exclusive error, got %v", err)
	}
}

func TestLogin_NoTerminalNoPasswordFailsWithoutWaiting(t *testing.T) {
	loginTestState(t)
	email = "u@example.com"
	// stdin stays open but empty: the login must not try to read it.
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close(); w.Close() })
	orig := os.Stdin
	os.Stdin = r
	t.Cleanup(func() { os.Stdin = orig })

	if _, err := runLoginForTest(t); err == nil || !strings.Contains(err.Error(), "--password-stdin") {
		t.Errorf("want an immediate error pointing at --password-stdin, got %v", err)
	}
}

func TestLogin_GuidedPromptsAndSavesByDefault(t *testing.T) {
	cfg := loginTestState(t)
	stdinIsTerminal = func() bool { return true }
	prompted := false
	readHiddenPassword = func() (string, error) { prompted = true; return "pw", nil }
	mockStdin(t, "parent@example.com\n")

	out, err := runLoginForTest(t)
	if err != nil {
		t.Fatalf("guided login: %v", err)
	}
	if !prompted || email != "parent@example.com" {
		t.Errorf("want email read from the prompt and a hidden password prompt, got email %q, prompted %v", email, prompted)
	}
	content := readConfig(t, cfg)
	if !strings.Contains(content, "SKYLIGHT_REFRESH_TOKEN=refresh1") || !strings.Contains(content, "SKYLIGHT_FRAME_ID=4123456") {
		t.Errorf("guided login should save credentials and the only frame, got config %q", content)
	}
	if strings.Contains(out, "refresh1") {
		t.Error("a saved refresh token must not be printed")
	}
	if !strings.Contains(out, `Found 1 frame: "Kitchen Calendar" (4123456)`) || !strings.Contains(out, "skylight status") {
		t.Errorf("want the frame and next steps, got %q", out)
	}
}

func TestLogin_GuidedRespectsSaveFalse(t *testing.T) {
	cfg := loginTestState(t)
	stdinIsTerminal = func() bool { return true }
	readHiddenPassword = func() (string, error) { return "pw", nil }
	email = "u@example.com"
	if err := loginCmd.Flags().Set("save", "false"); err != nil {
		t.Fatal(err)
	}
	if _, err := runLoginForTest(t); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cfg); err == nil {
		t.Error("--save=false must not write the config")
	}
}

func TestLogin_SeveralFramesPromptInTerminal(t *testing.T) {
	cfg := loginTestState(t)
	loginFramesJSON = `{"data":[{"id":"111","attributes":{"name":"Kitchen"}},{"id":"222","attributes":{"name":"Grandma"}}]}`
	stdinIsTerminal = func() bool { return true }
	email, password, saveCredentials = "u@example.com", "pw", true
	mockStdin(t, "7\n2\n") // an out-of-range answer is asked again

	out, err := runLoginForTest(t)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "1) Kitchen (111)") || !strings.Contains(out, "2) Grandma (222)") {
		t.Errorf("want the frames listed, got %q", out)
	}
	if !strings.Contains(readConfig(t, cfg), "SKYLIGHT_FRAME_ID=222") {
		t.Error("the chosen frame was not saved")
	}
}

func TestLogin_SeveralFramesWithoutTerminalSaveNone(t *testing.T) {
	cfg := loginTestState(t)
	loginFramesJSON = `{"data":[{"id":"111","attributes":{"name":"Kitchen"}},{"id":"222","attributes":{"name":"Grandma"}}]}`
	email, password, saveCredentials = "u@example.com", "pw", true

	out, err := runLoginForTest(t)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "2) Grandma (222)") {
		t.Errorf("want the frames listed, got %q", out)
	}
	if strings.Contains(readConfig(t, cfg), cfgFrameID) {
		t.Error("no frame should be saved without a terminal when there are several")
	}
}

func TestLogin_ExplicitFrameIDWins(t *testing.T) {
	cfg := loginTestState(t)
	email, password, saveCredentials, frameID = "u@example.com", "pw", true, "999"
	if _, err := runLoginForTest(t); err != nil {
		t.Fatal(err)
	}
	if content := readConfig(t, cfg); !strings.Contains(content, "SKYLIGHT_FRAME_ID=999") {
		t.Errorf("--frame-id must win over auto-selection, got %q", content)
	}
}

func TestErrorWording_NotLoggedInAndNoFrame(t *testing.T) {
	resetAuthState(t)
	autoClient, refreshToken, email, password, token, userID = nil, "", "", "", "", ""
	if _, err := getClient(); !errors.Is(err, errNotLoggedIn) || !strings.Contains(err.Error(), "skylight login") {
		t.Errorf("no credentials: got %v", err)
	}

	origFrame := frameID
	frameID = ""
	t.Cleanup(func() { frameID = origFrame })
	if err := requireFrameID(); err == nil || !strings.Contains(err.Error(), "skylight frame list") || strings.Contains(err.Error(), "frame devices") {
		t.Errorf("no frame: got %v", err)
	}
}

func TestPromptFrame(t *testing.T) {
	frames := []lib.Frame{{ID: "111"}, {ID: "222"}}
	cases := []struct{ input, want string }{
		{"\n", "111"}, // Enter takes the default
		{"2\n", "222"},
		{"abc\n0\n2\n", "222"}, // invalid answers are asked again
		{"", ""},               // closed stdin picks none
		{"9", ""},              // an invalid last answer before EOF picks none
	}
	for _, tc := range cases {
		t.Run(strings.TrimSpace(tc.input), func(t *testing.T) {
			origReader := loginStdin
			loginStdin = nil
			t.Cleanup(func() { loginStdin = origReader })
			mockStdin(t, tc.input)
			var got string
			captureStderr(func() { got = promptFrame(frames) })
			if got != tc.want {
				t.Errorf("promptFrame(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestLogin_FrameListingFailures(t *testing.T) {
	for _, tc := range []struct{ name, frames string }{
		{"no_frames", `{"data":[]}`},
		{"bad_response", `not json`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := loginTestState(t)
			loginFramesJSON = tc.frames
			email, password, saveCredentials = "u@example.com", "pw", true
			if _, err := runLoginForTest(t); err != nil {
				t.Fatalf("a frame-listing problem must not fail the login: %v", err)
			}
			content := readConfig(t, cfg)
			if !strings.Contains(content, "SKYLIGHT_REFRESH_TOKEN=refresh1") || strings.Contains(content, cfgFrameID) {
				t.Errorf("want credentials saved and no frame, got %q", content)
			}
		})
	}
}

func TestLogin_PromptedEmailAtEOF(t *testing.T) {
	loginTestState(t)
	stdinIsTerminal = func() bool { return true }
	mockStdin(t, "")
	if _, err := runLoginForTest(t); err == nil || !strings.Contains(err.Error(), "reading the email") {
		t.Errorf("want an email read error, got %v", err)
	}
}
