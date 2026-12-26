package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebrandon1/go-skylight/lib"
)

// statusHandler answers every request with status and body.
func statusHandler(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if status == http.StatusTooManyRequests {
			w.Header().Set("Retry-After", "30")
		}
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}
}

// executeForExit runs the CLI like main does and returns the exit code, the
// stderr text and the stdout text.
func executeForExit(t *testing.T, args ...string) (code int, stderr, stdout string) {
	t.Helper()
	origConfig, origFormat := configPath, outputFormat
	t.Cleanup(func() { configPath, outputFormat = origConfig, origFormat })
	var errBuf bytes.Buffer
	rootCmd.SetErr(&errBuf)
	t.Cleanup(func() { rootCmd.SetErr(nil) })
	rootCmd.SetArgs(append(args, "--config", filepath.Join(t.TempDir(), "none")))
	var err error
	stdout = captureStdout(func() { err = Execute() })
	return ExitCode(err), errBuf.String(), stdout
}

// lastJSONError parses the JSON error line that must end stderr.
func lastJSONError(t *testing.T, stderr string) jsonError {
	t.Helper()
	lines := strings.Split(strings.TrimRight(stderr, "\n"), "\n")
	var got map[string]jsonError
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &got); err != nil {
		t.Fatalf("last stderr line is not a JSON error: %v\n%s", err, stderr)
	}
	return got["error"]
}

func TestExitCodes_APIErrors(t *testing.T) {
	cases := []struct {
		name     string
		status   int
		body     string
		wantCode int
		wantKind string
	}{
		{"unauthorized", http.StatusUnauthorized, `{"errors":["Invalid token"]}`, exitAuth, kindAuth},
		{"not_found", http.StatusNotFound, `{"errors":["not found"]}`, exitNotFound, kindNotFound},
		{"unprocessable", http.StatusUnprocessableEntity, `{"errors":["bad"],"code":"items_invalid"}`, exitValidation, kindValidation},
		{"rate_limited", http.StatusTooManyRequests, `{}`, exitRetryable, kindRateLimited},
		{"unavailable", http.StatusServiceUnavailable, `{}`, exitRetryable, kindServer},
		{"other_4xx", http.StatusForbidden, `{}`, exitValidation, kindValidation},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			newCmdTestClient(t, statusHandler(tc.status, tc.body))
			code, stderr, stdout := executeForExit(t, "reward", "list", "--frame-id", "test-frame")
			if code != tc.wantCode {
				t.Errorf("exit code = %d, want %d (stderr %q)", code, tc.wantCode, stderr)
			}
			if stdout != "" {
				t.Errorf("an error wrote to stdout: %q", stdout)
			}
			if !strings.HasPrefix(stderr, "Error: ") {
				t.Errorf("stderr should start with the human message, got %q", stderr)
			}
			je := lastJSONError(t, stderr)
			if je.Kind != tc.wantKind || je.ExitCode != tc.wantCode || je.Message == "" {
				t.Errorf("JSON error = %+v, want kind %s and exit code %d", je, tc.wantKind, tc.wantCode)
			}
			if tc.status != http.StatusUnauthorized && je.HTTPStatus != tc.status {
				t.Errorf("http_status = %d, want %d", je.HTTPStatus, tc.status)
			}
		})
	}
}

func TestExitCodes_JSONDetails(t *testing.T) {
	t.Run("validation_api_code", func(t *testing.T) {
		newCmdTestClient(t, statusHandler(http.StatusUnprocessableEntity, `{"errors":["x"],"code":"store_preference_missing"}`))
		_, stderr, _ := executeForExit(t, "reward", "list", "--frame-id", "test-frame")
		je := lastJSONError(t, stderr)
		if je.APICode != lib.GroceryErrStorePreferenceMissing || !strings.Contains(je.Hint, "store-preference set") {
			t.Errorf("JSON error = %+v, want the API code and its hint", je)
		}
	})
	t.Run("rate_limit_retry_after", func(t *testing.T) {
		newCmdTestClient(t, statusHandler(http.StatusTooManyRequests, `{}`))
		_, stderr, _ := executeForExit(t, "reward", "list", "--frame-id", "test-frame")
		if je := lastJSONError(t, stderr); je.RetryAfterSeconds != 30 {
			t.Errorf("retry_after_seconds = %d, want 30", je.RetryAfterSeconds)
		}
	})
	t.Run("auth_hint", func(t *testing.T) {
		newCmdTestClient(t, statusHandler(http.StatusUnauthorized, `{}`))
		_, stderr, _ := executeForExit(t, "reward", "list", "--frame-id", "test-frame")
		if je := lastJSONError(t, stderr); je.Hint != "skylight login --save" {
			t.Errorf("hint = %q", je.Hint)
		}
	})
	t.Run("table_output_has_no_json_line", func(t *testing.T) {
		newCmdTestClient(t, statusHandler(http.StatusNotFound, `{}`))
		code, stderr, _ := executeForExit(t, "reward", "list", "--frame-id", "test-frame", "-o", "table")
		if code != exitNotFound {
			t.Errorf("exit code = %d, want %d", code, exitNotFound)
		}
		if strings.Contains(stderr, `{"error"`) || strings.Count(stderr, "\n") != 1 {
			t.Errorf("table output should print only the human message, got %q", stderr)
		}
	})
}

func TestExitCodes_UsageErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"unknown_flag", []string{"reward", "list", "--no-such-flag"}},
		{"missing_required_flag", []string{"reward", "get", "--frame-id", "f"}},
		{"invalid_output_format", []string{"reward", "list", "-o", "xml"}},
		{"unknown_command", []string{"no-such-command"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resetAuthState(t)
			code, stderr, _ := executeForExit(t, tc.args...)
			if code != exitUsage {
				t.Errorf("exit code = %d, want %d (stderr %q)", code, exitUsage, stderr)
			}
		})
	}
}

func TestExitCodes_MissingFrameIDIsUsage(t *testing.T) {
	origFrameID := frameID
	frameID = ""
	t.Cleanup(func() { frameID = origFrameID })
	if code := ExitCode(requireFrameID()); code != exitUsage {
		t.Errorf("exit code = %d, want %d", code, exitUsage)
	}
}

func TestExitCodes_NoCredentialsIsAuth(t *testing.T) {
	resetAuthState(t)
	autoClient, refreshToken, email, password, token, userID = nil, "", "", "", "", ""
	_, err := getClient()
	if code := ExitCode(err); code != exitAuth {
		t.Errorf("exit code = %d, want %d (%v)", code, exitAuth, err)
	}
	if err == nil || !strings.Contains(err.Error(), "user ID and token are required") {
		t.Errorf("the message must still explain what is missing, got %v", err)
	}
}

func TestExitCodes_PartialFailure(t *testing.T) {
	calls := 0
	newCmdTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls > 1 {
			w.WriteHeader(http.StatusUnprocessableEntity)
			fmt.Fprint(w, `{"errors":["bad item"]}`)
			return
		}
		fmt.Fprint(w, `{"data":{"id":"i1","type":"list_item","attributes":{"label":"Milk"}}}`)
	})
	t.Cleanup(func() {
		f := groceryAddCmd.Flags().Lookup("items")
		_ = f.Value.(interface{ Replace([]string) error }).Replace(nil)
		f.Changed = false
	})
	code, stderr, _ := executeForExit(t, "grocery", "add", "--frame-id", "test-frame", "--list-id", "l1", "--items", "Milk,Eggs,Bread")
	if code != exitPartial {
		t.Fatalf("exit code = %d, want %d (stderr %q)", code, exitPartial, stderr)
	}
	if je := lastJSONError(t, stderr); je.Kind != kindPartial || je.Succeeded != 1 || je.Failed != 2 {
		t.Errorf("JSON error = %+v, want partial with 1 succeeded and 2 failed", je)
	}
}

func TestNewPartialError_NothingSucceededIsPlainFailure(t *testing.T) {
	cause := &lib.NotFoundError{Resource: "list"}
	if err := newPartialError(0, 3, cause); ExitCode(err) != exitNotFound {
		t.Errorf("exit code = %d, want %d when no item succeeded", ExitCode(err), exitNotFound)
	}
	if newPartialError(2, 3, nil) != nil {
		t.Error("a nil error must stay nil")
	}
}

func TestClassifyError(t *testing.T) {
	cases := []struct {
		err  error
		want int
	}{
		{nil, exitOK},
		{errors.New("boom"), exitError},
		{fmt.Errorf("listing: %w", &lib.NetworkError{Cause: errors.New("dial")}), exitRetryable},
		{fmt.Errorf("auto-login failed: %w", &lib.AuthError{Message: "invalid_grant"}), exitAuth},
		{&explainedError{msg: "clearer", err: &lib.ValidationError{StatusCode: 422}}, exitValidation},
		{newPartialError(1, 2, &lib.NotFoundError{}), exitPartial},
		{usageErrorf("bad %s", "flag"), exitUsage},
	}
	for _, tc := range cases {
		if got := ExitCode(tc.err); got != tc.want {
			t.Errorf("ExitCode(%v) = %d, want %d", tc.err, got, tc.want)
		}
	}
}

func TestRootHelpListsExitCodes(t *testing.T) {
	if !strings.Contains(rootCmd.Long, "Exit codes:") || !strings.Contains(rootCmd.Long, "7  partial failure") {
		t.Error("skylight --help must document the exit codes")
	}
}
