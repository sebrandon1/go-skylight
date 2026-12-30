package cmd

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sebrandon1/go-skylight/lib"
)

// useEmitter routes watch events to a buffer for the test.
func useEmitter(t *testing.T, em *watchEmitter) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	em.out = &buf
	if em.hookTimeout == 0 {
		em.hookTimeout = 5 * time.Second
	}
	activeWatchEmitter = em
	t.Cleanup(func() { activeWatchEmitter = nil })
	return &buf
}

// pointsServer serves reward balances that the test can change between polls.
func pointsServer(t *testing.T, balances *atomic.Value) (*watchState, *lib.Client) {
	t.Helper()
	client := newWatchTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/reward_points"):
			fmt.Fprint(w, balances.Load().(string))
		case strings.HasSuffix(r.URL.Path, "/categories"):
			fmt.Fprint(w, `{"data":[{"id":"6750001","attributes":{"label":"Sam"}},{"id":"6750002","attributes":{"label":"Alex"}}]}`)
		case strings.HasSuffix(r.URL.Path, "/chores"):
			fmt.Fprint(w, `{"data":[{"id":"c1-2026-12-22","attributes":{"summary":"Unload dishwasher","status":"complete","reward_points":2},"relationships":{"category":{"data":{"id":"6750001","type":"category"}}}}]}`)
		default:
			fmt.Fprint(w, `{"data":[]}`)
		}
	})
	state := &watchState{seenChoreIDs: map[string]struct{}{}, balances: map[string]int{}}
	state.loadNames(context.Background(), client)
	return state, client
}

func TestPollPoints_ChangesOnly(t *testing.T) {
	var balances atomic.Value
	balances.Store(`[{"category_id":6750001,"current_point_balance":18},{"category_id":6750002,"current_point_balance":5}]`)
	state, client := pointsServer(t, &balances)
	out := useEmitter(t, &watchEmitter{format: watchFormatNDJSON})

	state.seeding = true
	pollPoints(context.Background(), client, state, "2026-12-22T18:04:11-06:00")
	state.seeding = false
	pollPoints(context.Background(), client, state, "2026-12-22T18:05:11-06:00") // unchanged
	if out.Len() != 0 {
		t.Fatalf("seeding or unchanged balances emitted: %s", out)
	}

	balances.Store(`[{"category_id":6750001,"current_point_balance":20},{"category_id":6750002,"current_point_balance":5},{"category_id":6750003,"current_point_balance":7}]`)
	pollPoints(context.Background(), client, state, "2026-12-22T18:06:11-06:00")
	want := `{"type":"points_changed","ts":"2026-12-22T18:06:11-06:00","category_id":"6750001","name":"Sam","from":18,"to":20,"delta":2}` + "\n"
	if out.String() != want {
		t.Errorf("got  %s\nwant %s", out, want)
	}

	out.Reset()
	balances.Store(`[{"category_id":6750001,"current_point_balance":0},{"category_id":6750002,"current_point_balance":5},{"category_id":6750003,"current_point_balance":7}]`)
	pollPoints(context.Background(), client, state, "2026-12-22T18:07:11-06:00")
	if !strings.Contains(out.String(), `"from":20,"to":0,"delta":-20`) {
		t.Errorf("a drop to zero must keep its fields: %s", out)
	}
}

// TestWatchNDJSON_EveryLineIsAnEvent decodes stdout line by line.
func TestWatchNDJSON_EveryLineIsAnEvent(t *testing.T) {
	var balances atomic.Value
	balances.Store(`[{"category_id":6750001,"current_point_balance":1}]`)
	state, client := pointsServer(t, &balances)
	out := useEmitter(t, &watchEmitter{format: watchFormatNDJSON})

	state.seeding = true
	pollPoints(context.Background(), client, state, "2026-12-22T18:00:00Z")
	state.seeding = false
	balances.Store(`[{"category_id":6750001,"current_point_balance":3}]`)
	pollChores(context.Background(), client, state, time.Now(), "2026-12-22T18:01:00Z")
	pollPoints(context.Background(), client, state, "2026-12-22T18:01:00Z")

	sc := bufio.NewScanner(out)
	var types []string
	for sc.Scan() {
		var e map[string]any
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			t.Fatalf("line is not one JSON object: %q: %v", sc.Text(), err)
		}
		if e["type"] == nil || e["ts"] == nil {
			t.Errorf("event without type and ts: %s", sc.Text())
		}
		types = append(types, e["type"].(string))
		if e["type"] == "chore_completed" && (e["assignee_name"] != "Sam" || e["points"] != float64(2)) {
			t.Errorf("chore event lacks the assignee name or points: %s", sc.Text())
		}
	}
	if strings.Join(types, ",") != "chore_completed,points_changed" {
		t.Errorf("event types = %v", types)
	}
}

func TestWatchFormats(t *testing.T) {
	e := watchEvent{Type: "list_created", TS: "2026-12-22T18:04:11-06:00", ID: "l1", Title: "Groceries"}
	for format, want := range map[string]string{
		watchFormatNDJSON: `{"type":"list_created","ts":"2026-12-22T18:04:11-06:00","id":"l1","title":"Groceries"}` + "\n",
		watchFormatPretty: "{\n  \"type\": \"list_created\",\n  \"ts\": \"2026-12-22T18:04:11-06:00\",\n  \"id\": \"l1\",\n  \"title\": \"Groceries\"\n}\n",
		watchFormatText:   "[18:04:11] LIST CREATED     Groceries\n",
	} {
		out := useEmitter(t, &watchEmitter{format: format})
		emitWatchEvent(e, "LIST CREATED     Groceries")
		if out.String() != want {
			t.Errorf("%s:\ngot  %q\nwant %q", format, out, want)
		}
	}
}

func TestDefaultWatchFormat(t *testing.T) {
	orig := outputFormat
	t.Cleanup(func() { outputFormat = orig })
	outputFormat = outputJSON
	if defaultWatchFormat(false) != watchFormatNDJSON || defaultWatchFormat(true) != watchFormatPretty {
		t.Error("json output: want ndjson when piped, pretty in a terminal")
	}
	outputFormat = outputTable
	if defaultWatchFormat(false) != watchFormatText {
		t.Error("-o table: want text")
	}
}

func TestWatchExec(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("hook scripts use /bin/sh")
	}
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	// The hook appends its env vars and stdin to the log, one event per line.
	hook := fmt.Sprintf(`cd %q && printf '%%s %%s %%s ' "$SKYLIGHT_EVENT_TYPE" "$SKYLIGHT_EVENT_ID" "$SKYLIGHT_EVENT_TS" >> log && cat >> log`, dir)
	useEmitter(t, &watchEmitter{format: watchFormatNDJSON, hook: hook})

	titles := []string{"first", "Unload $(touch pwned) `touch pwned2`; touch pwned3", "third"}
	for i, title := range titles {
		emitWatchEvent(watchEvent{Type: "list_created", TS: "2026-12-22T18:00:00Z", ID: fmt.Sprint(i), Title: title}, title)
	}
	raw, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 3 {
		t.Fatalf("hook ran %d times, want 3:\n%s", len(lines), raw)
	}
	for i, line := range lines {
		prefix := fmt.Sprintf("list_created %d 2026-12-22T18:00:00Z ", i)
		if !strings.HasPrefix(line, prefix) {
			t.Errorf("run %d out of order or missing env: %q", i, line)
			continue
		}
		var e watchEvent
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, prefix)), &e); err != nil || e.Title != titles[i] {
			t.Errorf("run %d stdin = %q (%v), want the title unmodified", i, line, err)
		}
	}
	for _, f := range []string{"pwned", "pwned2", "pwned3"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err == nil {
			t.Errorf("a title's shell metacharacters ran (%s exists)", f)
		}
	}
}

func TestWatchExec_FailureAndTimeoutContinue(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("hook scripts use /bin/sh")
	}
	for name, hook := range map[string]string{"failure": "exit 3", "timeout": "sleep 5; true"} {
		t.Run(name, func(t *testing.T) {
			out := useEmitter(t, &watchEmitter{format: watchFormatNDJSON, hook: hook, hookTimeout: 200 * time.Millisecond})
			start := time.Now()
			stderr := captureStderr(func() {
				emitWatchEvent(watchEvent{Type: "list_created", TS: "t", ID: "1"}, "")
				emitWatchEvent(watchEvent{Type: "list_created", TS: "t", ID: "2"}, "")
			})
			if n := strings.Count(out.String(), "\n"); n != 2 {
				t.Errorf("emitted %d events, want both", n)
			}
			if strings.Count(stderr, "warning: --exec hook") != 2 {
				t.Errorf("want a warning per failed run, got %q", stderr)
			}
			if name == "timeout" && (!strings.Contains(stderr, "timed out") || time.Since(start) > 4*time.Second) {
				t.Errorf("timeout not enforced: %q after %v", stderr, time.Since(start))
			}
		})
	}
}

func TestNewWatchEmitter_Validates(t *testing.T) {
	setFlag(t, watchCmd, "format", "xml")
	if _, err := newWatchEmitter(watchCmd); err == nil || !strings.Contains(err.Error(), "--format") || ExitCode(err) != exitUsage {
		t.Errorf("bad --format: want a usage error, got %v", err)
	}
	setFlag(t, watchCmd, "format", watchFormatText)
	setFlag(t, watchCmd, "exec-timeout", "0s")
	if _, err := newWatchEmitter(watchCmd); err == nil || !strings.Contains(err.Error(), "--exec-timeout") || ExitCode(err) != exitUsage {
		t.Errorf("zero --exec-timeout: want a usage error, got %v", err)
	}
}

func TestPollPoints_ErrorGoesToStderr(t *testing.T) {
	client := newWatchTestClient(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
	out := useEmitter(t, &watchEmitter{format: watchFormatNDJSON})
	stderr := captureStderr(func() {
		pollPoints(context.Background(), client, &watchState{balances: map[string]int{}}, "2026-12-22T18:00:00Z")
	})
	if out.Len() != 0 || !strings.Contains(stderr, "[18:00:00] Error listing points") {
		t.Errorf("stdout %q, stderr %q", out, stderr)
	}
}
