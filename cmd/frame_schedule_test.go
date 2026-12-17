package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

const testScheduleBlockEntry = `{"id":"42","type":"sleep_schedule_block","attributes":{"kind":"sleep","enabled":true,"label":"Bedtime","rrule":"FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR","start_time":"19:30","end_time":"07:00","light_color":"red","light_brightness":20}}`

// scheduleRequest records one request the schedule mock server received.
type scheduleRequest struct {
	method, path string
	body         map[string]any
}

// scheduleMockHandler serves a single-device frame and its schedule blocks,
// appending every request to *reqs.
func scheduleMockHandler(t *testing.T, reqs *[]scheduleRequest) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		req := scheduleRequest{method: r.Method, path: r.URL.Path}
		if r.Method == http.MethodPost || r.Method == http.MethodPatch {
			b, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(b, &req.body); err != nil {
				t.Errorf("decoding request body: %v", err)
			}
		}
		*reqs = append(*reqs, req)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/devices"):
			fmt.Fprint(w, `{"data":[{"id":"dev1","type":"device","attributes":{"name":"Buddy","role":"buddy"}}]}`)
		case strings.HasSuffix(r.URL.Path, "/sleep_schedule_blocks") && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"data":[`+testScheduleBlockEntry+`]}`)
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			fmt.Fprint(w, `{"data":`+testScheduleBlockEntry+`}`)
		}
	}
}

// setScheduleFlags sets flags on cmd and resets the backing vars and
// pflag's Changed state when the test ends.
func setScheduleFlags(t *testing.T, cmd *cobra.Command, flags map[string]string) {
	t.Helper()
	origDevice, origBlock, origKind, origStart, origEnd := scheduleDeviceID, scheduleBlockID, scheduleKind, scheduleStart, scheduleEnd
	origDays, origLabel, origEnabled, origColor, origBright, origDry := scheduleDays, scheduleLabel, scheduleEnabled, scheduleLightColor, scheduleLightBrightness, dryRun
	t.Cleanup(func() {
		scheduleDeviceID, scheduleBlockID, scheduleKind, scheduleStart, scheduleEnd = origDevice, origBlock, origKind, origStart, origEnd
		scheduleDays, scheduleLabel, scheduleEnabled, scheduleLightColor, scheduleLightBrightness, dryRun = origDays, origLabel, origEnabled, origColor, origBright, origDry
		for name := range flags {
			if f := cmd.Flags().Lookup(name); f != nil {
				f.Changed = false
			}
		}
	})
	for name, val := range flags {
		if err := cmd.Flags().Set(name, val); err != nil {
			t.Fatalf("setting --%s: %v", name, err)
		}
	}
}

func TestFrameScheduleCommandsRegistered(t *testing.T) {
	assertCommandRegistered(t, frameCmd, "schedule")
	for _, use := range []string{subList, subGet, subCreate, subUpdate, subDelete} {
		assertCommandRegistered(t, frameScheduleCmd, use)
	}
}

func TestFrameScheduleListAutoSelectsDevice(t *testing.T) {
	var reqs []scheduleRequest
	newCmdTestClient(t, scheduleMockHandler(t, &reqs))
	origFmt := outputFormat
	outputFormat = outputTable
	t.Cleanup(func() { outputFormat = origFmt })

	out := captureStdout(func() {
		if err := frameScheduleListCmd.RunE(frameScheduleListCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	if len(reqs) != 2 || reqs[1].path != "/frames/test-frame/devices/dev1/sleep_schedule_blocks" {
		t.Errorf("unexpected requests: %+v", reqs)
	}
	for _, want := range []string{"42", "sleep", "weekdays", "19:30", "07:00", "red 20%", "Bedtime"} {
		if !strings.Contains(out, want) {
			t.Errorf("table missing %q:\n%s", want, out)
		}
	}
}

func TestFrameScheduleCreateCmd(t *testing.T) {
	tests := []struct {
		name     string
		flags    map[string]string
		wantBody map[string]any
		wantErr  string
	}{
		{
			name:  "ok-to-wake on weekends",
			flags: map[string]string{flagDeviceID: "dev1", flagKind: "wake", flagStart: "07:00", flagEnd: "07:30", flagDays: "weekends", flagLightColor: "Green"},
			wantBody: map[string]any{
				"kind": "wake", "start_time": "07:00", "end_time": "07:30", "rrule": "FREQ=WEEKLY;BYDAY=SU,SA",
				"light_color": "green", "enabled": true,
			},
		},
		{
			name:  "defaults to every day",
			flags: map[string]string{flagDeviceID: "dev1", flagKind: "screensaver", flagStart: "09:00", flagEnabled: "false"},
			wantBody: map[string]any{
				"kind": "screensaver", "start_time": "09:00", "rrule": "FREQ=WEEKLY;BYDAY=SU,MO,TU,WE,TH,FR,SA", "enabled": false,
			},
		},
		{name: "bad kind", flags: map[string]string{flagKind: "nap", flagStart: "07:00"}, wantErr: `invalid kind "nap"`},
		{name: "bad time", flags: map[string]string{flagKind: "sleep", flagStart: "7:00"}, wantErr: "invalid start time"},
		{name: "bad day", flags: map[string]string{flagKind: "sleep", flagStart: "19:00", flagDays: "funday"}, wantErr: "invalid recurrence day"},
		{name: "bad brightness", flags: map[string]string{flagKind: "sleep", flagStart: "19:00", flagLightBrightness: "150"}, wantErr: "invalid light brightness"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var reqs []scheduleRequest
			newCmdTestClient(t, scheduleMockHandler(t, &reqs))
			setScheduleFlags(t, frameScheduleCreateCmd, tc.flags)

			var err error
			captureStdout(func() { err = frameScheduleCreateCmd.RunE(frameScheduleCreateCmd, nil) })
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("err = %v, want %q", err, tc.wantErr)
				}
				if len(reqs) != 0 {
					t.Errorf("expected no API calls, got %+v", reqs)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(reqs) != 1 || reqs[0].method != http.MethodPost || reqs[0].path != "/frames/test-frame/devices/dev1/sleep_schedule_blocks" {
				t.Fatalf("unexpected requests: %+v", reqs)
			}
			got := reqs[0].body
			if len(got) != len(tc.wantBody) {
				t.Errorf("body = %v, want %v", got, tc.wantBody)
			}
			for k, v := range tc.wantBody {
				if got[k] != v {
					t.Errorf("body[%s] = %v, want %v", k, got[k], v)
				}
			}
		})
	}
}

func TestFrameScheduleUpdateCmd(t *testing.T) {
	var reqs []scheduleRequest
	newCmdTestClient(t, scheduleMockHandler(t, &reqs))
	setScheduleFlags(t, frameScheduleUpdateCmd, map[string]string{flagDeviceID: "dev1", flagBlockID: "42", flagEnabled: "false", flagScheduleLabel: ""})

	captureStdout(func() {
		if err := frameScheduleUpdateCmd.RunE(frameScheduleUpdateCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	if len(reqs) != 1 || reqs[0].method != http.MethodPatch || reqs[0].path != "/frames/test-frame/devices/dev1/sleep_schedule_blocks/42" {
		t.Fatalf("unexpected requests: %+v", reqs)
	}
	body := reqs[0].body
	if len(body) != 2 || body["enabled"] != false {
		t.Errorf("body = %v", body)
	}
	if v, ok := body["label"]; !ok || v != nil {
		t.Errorf("label = %v (present %v), want null", v, ok)
	}
}

func TestFrameScheduleUpdateNothingToUpdate(t *testing.T) {
	newCmdTestClient(t, noAPICallHandler(t))
	setScheduleFlags(t, frameScheduleUpdateCmd, map[string]string{flagBlockID: "42"})

	err := frameScheduleUpdateCmd.RunE(frameScheduleUpdateCmd, nil)
	if err == nil || !strings.Contains(err.Error(), "nothing to update") {
		t.Errorf("err = %v, want nothing to update", err)
	}
}

func TestFrameScheduleDryRun(t *testing.T) {
	newCmdTestClient(t, noAPICallHandler(t))
	tests := []struct {
		cmd   *cobra.Command
		flags map[string]string
		want  string
	}{
		{frameScheduleCreateCmd, map[string]string{flagKind: "sleep", flagStart: "19:30", flagEnd: "07:00", flagDays: "weekdays", "dry-run": "true"},
			"Dry run: would create sleep block 19:30-07:00 weekdays on the frame's device"},
		{frameScheduleUpdateCmd, map[string]string{flagBlockID: "42", flagStart: "20:00", flagDeviceID: "dev1", "dry-run": "true"},
			"Dry run: would update schedule block 42 on device dev1"},
		{frameScheduleDeleteCmd, map[string]string{flagBlockID: "42", "dry-run": "true"},
			"Dry run: would delete schedule block 42 on the frame's device"},
	}
	for _, tc := range tests {
		t.Run(tc.cmd.Use, func(t *testing.T) {
			setScheduleFlags(t, tc.cmd, tc.flags)
			out := captureStdout(func() {
				if err := tc.cmd.RunE(tc.cmd, nil); err != nil {
					t.Errorf("unexpected error: %v", err)
				}
			})
			if !strings.Contains(out, tc.want) {
				t.Errorf("output = %q, want %q", out, tc.want)
			}
		})
	}
}

func TestFrameScheduleDeleteCmd(t *testing.T) {
	var reqs []scheduleRequest
	newCmdTestClient(t, scheduleMockHandler(t, &reqs))
	setScheduleFlags(t, frameScheduleDeleteCmd, map[string]string{flagBlockID: "42"})
	origYes := yes
	yes = true
	t.Cleanup(func() { yes = origYes })

	out := captureStdout(func() {
		if err := frameScheduleDeleteCmd.RunE(frameScheduleDeleteCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	if len(reqs) != 2 || reqs[1].method != http.MethodDelete || reqs[1].path != "/frames/test-frame/devices/dev1/sleep_schedule_blocks/42" {
		t.Errorf("unexpected requests: %+v", reqs)
	}
	if !strings.Contains(out, "deleted") {
		t.Errorf("output = %q", out)
	}
}

func TestScheduleDaysLabel(t *testing.T) {
	tests := map[string]string{
		"FREQ=WEEKLY;BYDAY=SU,MO,TU,WE,TH,FR,SA": "daily",
		"FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR":       "weekdays",
		"RRULE:FREQ=WEEKLY;BYDAY=SA,SU":          "weekends",
		"FREQ=WEEKLY;BYDAY=MO,WE":                "mon,wed",
		"FREQ=DAILY":                             "FREQ=DAILY",
	}
	for in, want := range tests {
		if got := scheduleDaysLabel(in); got != want {
			t.Errorf("scheduleDaysLabel(%q) = %q, want %q", in, got, want)
		}
	}
}
