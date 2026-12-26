package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/sebrandon1/go-skylight/lib"
)

// Exit codes. They are a documented contract with scripts (#629): add new ones,
// never renumber.
const (
	exitOK         = 0
	exitError      = 1 // other or unexpected error
	exitUsage      = 2 // bad flag, missing required flag, invalid value
	exitAuth       = 3 // login failed, expired or missing
	exitNotFound   = 4 // the API has no such resource
	exitValidation = 5 // the API rejected the input (422 and similar)
	exitRetryable  = 6 // rate limited, network failure or 5xx after retries
	exitPartial    = 7 // some items of a bulk operation failed
)

// Error kinds, as printed in the JSON error line.
const (
	kindError       = "error"
	kindUsage       = "usage"
	kindAuth        = "auth"
	kindNotFound    = "not_found"
	kindValidation  = "validation"
	kindRateLimited = "rate_limited"
	kindNetwork     = "network"
	kindServer      = "server"
	kindPartial     = "partial"
)

// exitCodesHelp documents the exit codes in `skylight --help`.
const exitCodesHelp = `Exit codes:
  0  success
  1  other error
  2  usage error (bad flag, missing required flag, invalid value)
  3  authentication failed or expired: run 'skylight login --save'
  4  not found
  5  rejected by the API (invalid input)
  6  retryable: rate limited, network error or server error
  7  partial failure: some items of a bulk operation failed

With --output json (the default), a failure also prints one JSON line on
stderr after the message: {"error":{"kind":...,"exit_code":...,"message":...}}`

// usageError marks an error in how the command was invoked.
type usageError struct{ err error }

func (e *usageError) Error() string { return e.err.Error() }
func (e *usageError) Unwrap() error { return e.err }

// asUsageError wraps a non-nil err as a usage error.
func asUsageError(err error) error {
	if err == nil {
		return nil
	}
	return &usageError{err: err}
}

// usageErrorf is fmt.Errorf for usage errors.
func usageErrorf(format string, args ...any) error {
	return &usageError{err: fmt.Errorf(format, args...)}
}

// partialError reports a bulk operation in which some items succeeded and
// others failed. total is 0 when the number of items isn't known.
type partialError struct {
	succeeded, total int
	err              error
}

func (e *partialError) Error() string { return e.err.Error() }
func (e *partialError) Unwrap() error { return e.err }

// newPartialError returns err as a partialError when some items succeeded,
// and err unchanged when none did (then it is a plain failure).
func newPartialError(succeeded, total int, err error) error {
	if err == nil || succeeded == 0 {
		return err
	}
	return &partialError{succeeded: succeeded, total: total, err: err}
}

// explainedError replaces err's message with a clearer one, keeping err in
// the chain so its kind, HTTP status and API code are still reported.
type explainedError struct {
	msg string
	err error
}

func (e *explainedError) Error() string { return e.msg }
func (e *explainedError) Unwrap() error { return e.err }

// authRequiredError is returned when a command needs the API but no
// credentials are configured.
type authRequiredError struct{ err error }

func (e *authRequiredError) Error() string { return e.err.Error() }
func (e *authRequiredError) Unwrap() error { return e.err }

// cobraUsagePrefixes are the starts of the errors cobra itself returns for a
// bad invocation. Cobra has no error types for them, so they are matched here,
// in one place.
var cobraUsagePrefixes = []string{
	"unknown command ",
	"unknown flag: ",
	"unknown shorthand flag: ",
	"required flag(s) ",
	"accepts ",
	"invalid argument ",
	"flag needs an argument",
	"bad flag syntax",
	"invalid value ",
}

// classifyError maps err to its kind and exit code.
func classifyError(err error) (kind string, code int) {
	var (
		usage   *usageError
		partial *partialError
		authReq *authRequiredError
		auth    *lib.AuthError
		nf      *lib.NotFoundError
		val     *lib.ValidationError
		rl      *lib.RateLimitError
		netErr  *lib.NetworkError
		httpErr *lib.HTTPError
	)
	switch {
	case err == nil:
		return "", exitOK
	case errors.As(err, &usage):
		return kindUsage, exitUsage
	case errors.As(err, &partial):
		return kindPartial, exitPartial
	case errors.As(err, &auth), errors.As(err, &authReq):
		return kindAuth, exitAuth
	case errors.As(err, &nf):
		return kindNotFound, exitNotFound
	case errors.As(err, &val):
		return kindValidation, exitValidation
	case errors.As(err, &rl):
		return kindRateLimited, exitRetryable
	case errors.As(err, &netErr):
		return kindNetwork, exitRetryable
	case errors.As(err, &httpErr) && httpErr.StatusCode >= 500:
		return kindServer, exitRetryable
	case errors.As(err, &httpErr) && httpErr.StatusCode >= 400:
		return kindValidation, exitValidation
	}
	for _, p := range cobraUsagePrefixes {
		if strings.HasPrefix(err.Error(), p) {
			return kindUsage, exitUsage
		}
	}
	return kindError, exitError
}

// ExitCode returns the process exit code for an error from Execute.
func ExitCode(err error) int {
	_, code := classifyError(err)
	return code
}

// jsonError is the machine-readable error line.
type jsonError struct {
	Kind              string `json:"kind"`
	ExitCode          int    `json:"exit_code"`
	Message           string `json:"message"`
	HTTPStatus        int    `json:"http_status,omitempty"`
	APICode           string `json:"api_code,omitempty"`
	Resource          string `json:"resource,omitempty"`
	ID                string `json:"id,omitempty"`
	RetryAfterSeconds int    `json:"retry_after_seconds,omitempty"`
	Succeeded         int    `json:"succeeded,omitempty"`
	Failed            int    `json:"failed,omitempty"`
	Hint              string `json:"hint,omitempty"`
}

// errorHints are suggestions for errors whose fix is known. Unknown codes get
// no hint rather than a guess.
var errorHints = map[string]string{
	kindAuth:                             "skylight login --save",
	lib.GroceryErrStorePreferenceMissing: "skylight grocery store-preference set --retailer walmart --postal-code ZIP --store-id ID",
}

// describeError builds the JSON error for err.
func describeError(err error) jsonError {
	kind, code := classifyError(err)
	je := jsonError{Kind: kind, ExitCode: code, Message: err.Error(), APICode: lib.APIErrorCode(err)}

	var (
		nf      *lib.NotFoundError
		val     *lib.ValidationError
		rl      *lib.RateLimitError
		httpErr *lib.HTTPError
		partial *partialError
	)
	switch {
	case errors.As(err, &nf):
		je.HTTPStatus, je.Resource, je.ID = 404, nf.Resource, nf.ID
	case errors.As(err, &val):
		je.HTTPStatus = val.StatusCode
	case errors.As(err, &rl):
		je.HTTPStatus, je.RetryAfterSeconds = 429, int(rl.RetryAfter.Seconds())
	case errors.As(err, &httpErr):
		je.HTTPStatus = httpErr.StatusCode
	}
	if errors.As(err, &partial) {
		je.Succeeded = partial.succeeded
		if partial.total > 0 {
			je.Failed = partial.total - partial.succeeded
		}
	}
	if h := errorHints[je.APICode]; h != "" {
		je.Hint = h
	} else {
		je.Hint = errorHints[kind]
	}
	return je
}

// printError writes the human message and, for JSON output, one JSON line.
func printError(w io.Writer, err error, jsonOutput bool) {
	fmt.Fprintln(w, "Error:", err)
	if !jsonOutput {
		return
	}
	line, mErr := json.Marshal(map[string]jsonError{"error": describeError(err)})
	if mErr != nil {
		return
	}
	fmt.Fprintf(w, "%s\n", line)
}
