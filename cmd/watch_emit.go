package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"sync"
	"time"
)

// Watch output formats.
const (
	watchFormatNDJSON = "ndjson"
	watchFormatPretty = "pretty"
	watchFormatText   = "text"
)

// watchEvent is one event, with a fixed key order: type and ts first, then
// the resource's fields. Pointer fields keep a legitimate 0 in the output.
type watchEvent struct {
	Type         string `json:"type"`
	TS           string `json:"ts"`
	ID           string `json:"id,omitempty"`
	Title        string `json:"title,omitempty"`
	Summary      string `json:"summary,omitempty"`
	Date         string `json:"date,omitempty"`
	StartAt      string `json:"start_at,omitempty"`
	MinutesUntil *int   `json:"minutes_until,omitempty"`
	AssetType    string `json:"asset_type,omitempty"`
	Points       *int   `json:"points,omitempty"`
	AssigneeID   string `json:"assignee_id,omitempty"`
	AssigneeName string `json:"assignee_name,omitempty"`
	CategoryID   string `json:"category_id,omitempty"`
	Name         string `json:"name,omitempty"`
	// ChildName is the name the persisted rewards poller reports; kept for
	// scripts that read it. Name carries the same value.
	ChildName string `json:"child_name,omitempty"`
	From      *int   `json:"from,omitempty"`
	To        *int   `json:"to,omitempty"`
	Delta     *int   `json:"delta,omitempty"`
}

func intPtr(n int) *int { return &n }

// watchEmitter writes events one at a time, in order, and runs the --exec
// hook for each before the next is written.
type watchEmitter struct {
	mu          sync.Mutex
	out         io.Writer
	format      string
	hook        string
	hookTimeout time.Duration
	ctx         context.Context
}

// activeWatchEmitter is set by watch; nil falls back to the -o format, for
// code paths (and tests) that poll without the command.
var activeWatchEmitter *watchEmitter

func defaultWatchFormat(isTTY bool) string {
	switch {
	case outputFormat == outputTable:
		return watchFormatText
	case isTTY:
		return watchFormatPretty
	}
	return watchFormatNDJSON
}

func stdoutIsTerminal() bool {
	fi, err := os.Stdout.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// emitWatchEvent writes e (or text, a human line, in text format).
func emitWatchEvent(e watchEvent, text string) {
	em := activeWatchEmitter
	if em == nil {
		em = &watchEmitter{out: os.Stdout, format: watchFormatText}
		if outputFormat == outputJSON {
			em.format = watchFormatPretty
		}
	}
	em.emit(e, text)
}

func (em *watchEmitter) emit(e watchEvent, text string) {
	em.mu.Lock()
	defer em.mu.Unlock()
	line, err := json.Marshal(e)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: encoding %s event: %v\n", e.Type, err)
		return
	}
	switch em.format {
	case watchFormatText:
		fmt.Fprintf(em.out, "[%s] %s\n", watchClock(e.TS), text)
	case watchFormatPretty:
		var buf bytes.Buffer
		_ = json.Indent(&buf, line, "", "  ")
		fmt.Fprintln(em.out, buf.String())
	default:
		fmt.Fprintf(em.out, "%s\n", line)
	}
	if em.hook != "" {
		em.runHook(e, line)
	}
}

// runHook runs the --exec command with the event JSON on stdin. Event data
// never reaches the shell command line, only stdin and the environment, so
// a title like "$(rm -rf ~)" stays data. The hook's stdout goes to stderr so
// it can't corrupt the event stream. Failures warn and the watch goes on.
func (em *watchEmitter) runHook(e watchEvent, line []byte) {
	ctx := em.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, em.hookTimeout)
	defer cancel()
	shell, flag := "/bin/sh", "-c"
	if runtime.GOOS == "windows" {
		shell, flag = "cmd", "/C"
	}
	c := exec.CommandContext(ctx, shell, flag, em.hook) //nolint:gosec // the user's own --exec command; event data goes only to stdin and env
	c.Stdin = bytes.NewReader(append(line, '\n'))
	c.Stdout, c.Stderr = os.Stderr, os.Stderr
	c.Env = append(os.Environ(),
		"SKYLIGHT_EVENT_TYPE="+e.Type,
		"SKYLIGHT_EVENT_ID="+e.ID,
		"SKYLIGHT_EVENT_TS="+e.TS,
	)
	isolateHook(c)
	c.WaitDelay = time.Second // don't hang on a hook's orphaned children holding stderr
	if err := c.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			err = fmt.Errorf("timed out after %v", em.hookTimeout)
		}
		fmt.Fprintf(os.Stderr, "warning: --exec hook for %s %s: %v\n", e.Type, e.ID, err)
	}
}

// watchClock shows an RFC 3339 timestamp as HH:MM:SS for text output.
func watchClock(ts string) string {
	if t, err := time.Parse(time.RFC3339, ts); err == nil {
		return t.Format("15:04:05")
	}
	return ts
}
