package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

const testStoryEntry = `{"id":"1","type":"story","attributes":{"key":"goldilocks","locale":"en","title":"Goldilocks and the Three Bears","author":"Flora Annie Steel","narrator":"Geraldo Cortes","description":null,"duration_seconds":684,"color":"lavender","audio_url":"https://s3.example/secret.mp3?X-Amz-Signature=abc","thumbnail_url":"t","hero_url":"h"}}`

func deviceEntry(id, name, role string) string {
	return fmt.Sprintf(`{"id":%q,"type":"device","attributes":{"name":%q,"role":%q}}`, id, name, role)
}

// storyMockHandler serves /stories, /devices (with the given entries) and the
// playback endpoint, recording the playback path and body.
func storyMockHandler(t *testing.T, devices []string, playStatus int, gotPath *string, gotBody *map[string]any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/stories"):
			fmt.Fprint(w, `{"data":[`+testStoryEntry+`]}`)
		case strings.HasSuffix(r.URL.Path, "/devices"):
			fmt.Fprint(w, `{"data":[`+strings.Join(devices, ",")+`]}`)
		case strings.Contains(r.URL.Path, "/story_playback/"):
			*gotPath = r.URL.Path
			b, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(b, gotBody); err != nil {
				t.Errorf("decoding body: %v", err)
			}
			w.WriteHeader(playStatus)
			if playStatus >= 400 {
				fmt.Fprint(w, `{"errors":["Device must be a buddy"]}`)
			}
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}
}

func setStoryFlags(t *testing.T, flags map[string]string) {
	t.Helper()
	origID, origDev, origPos, origDry := storyID, storyDeviceID, storyPosition, dryRun
	for name, val := range flags {
		if err := storyPlayCmd.Flags().Set(name, val); err != nil {
			t.Fatalf("setting --%s: %v", name, err)
		}
	}
	t.Cleanup(func() {
		storyID, storyDeviceID, storyPosition, dryRun = origID, origDev, origPos, origDry
		for name := range flags {
			storyPlayCmd.Flags().Lookup(name).Changed = false
		}
	})
}

func TestStoryCommandsRegistered(t *testing.T) {
	assertCommandRegistered(t, rootCmd, "story")
	for _, use := range []string{subList, "play"} {
		assertCommandRegistered(t, storyCmd, use)
	}
}

func TestStoryListCmd(t *testing.T) {
	var path string
	var body map[string]any
	newCmdTestClient(t, storyMockHandler(t, nil, http.StatusOK, &path, &body))

	t.Run("json includes audio url", func(t *testing.T) {
		out := captureStdout(func() {
			if err := storyListCmd.RunE(storyListCmd, nil); err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
		if !strings.Contains(out, "Goldilocks") || !strings.Contains(out, "audio_url") {
			t.Errorf("unexpected JSON output: %s", out)
		}
	})

	t.Run("table omits audio url", func(t *testing.T) {
		orig := outputFormat
		outputFormat = outputTable
		t.Cleanup(func() { outputFormat = orig })
		out := captureStdout(func() {
			if err := storyListCmd.RunE(storyListCmd, nil); err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
		for _, want := range []string{"DURATION", "Goldilocks and the Three Bears", "Flora Annie Steel", "Geraldo Cortes", "11:24"} {
			if !strings.Contains(out, want) {
				t.Errorf("table missing %q: %s", want, out)
			}
		}
		if strings.Contains(out, "s3.example") || strings.Contains(out, "Signature") {
			t.Errorf("table leaked audio URL: %s", out)
		}
	})
}

func TestStoryPlayCmd(t *testing.T) {
	buddy := deviceEntry("d-buddy", "Kids Buddy", "buddy")
	cal := deviceEntry("d-cal", "Kitchen", "calendar")
	tests := []struct {
		name       string
		flags      map[string]string
		devices    []string
		playStatus int
		wantPath   string
		wantBody   map[string]any
		wantErr    []string
	}{
		{
			name:       "auto-selects single buddy",
			flags:      map[string]string{"story-id": "1"},
			devices:    []string{cal, buddy},
			playStatus: http.StatusOK,
			wantPath:   "/frames/test-frame/devices/d-buddy/story_playback/play",
			wantBody:   map[string]any{"story_id": float64(1)},
		},
		{
			name:       "explicit device and position",
			flags:      map[string]string{"story-id": "2", "device-id": "d-x", "position": "1m30s"},
			playStatus: http.StatusNoContent,
			wantPath:   "/frames/test-frame/devices/d-x/story_playback/play",
			wantBody:   map[string]any{"story_id": float64(2), "position_seconds": float64(90)},
		},
		{
			name:    "no buddy lists devices",
			flags:   map[string]string{"story-id": "1"},
			devices: []string{cal},
			wantErr: []string{"no Buddy device", "d-cal (Kitchen, calendar)"},
		},
		{
			name:    "multiple buddies",
			flags:   map[string]string{"story-id": "1"},
			devices: []string{buddy, deviceEntry("d-b2", "Other", "buddy")},
			wantErr: []string{"2 Buddy devices", "--device-id", "d-b2"},
		},
		{
			name:       "api rejects non-buddy device",
			flags:      map[string]string{"story-id": "1", "device-id": "d-cal"},
			playStatus: http.StatusUnprocessableEntity,
			wantErr:    []string{"is it a Buddy?", "Device must be a buddy"},
		},
		{
			name:    "bad story id",
			flags:   map[string]string{"story-id": "abc"},
			wantErr: []string{"invalid --story-id"},
		},
		{
			name:    "bad position",
			flags:   map[string]string{"story-id": "1", "position": "soon"},
			wantErr: []string{"invalid --position"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var path string
			var body map[string]any
			newCmdTestClient(t, storyMockHandler(t, tc.devices, tc.playStatus, &path, &body))
			setStoryFlags(t, tc.flags)

			var err error
			captureStdout(func() { err = storyPlayCmd.RunE(storyPlayCmd, nil) })
			if len(tc.wantErr) > 0 {
				if err == nil {
					t.Fatal("expected error")
				}
				for _, want := range tc.wantErr {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("error %q missing %q", err, want)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if path != tc.wantPath {
				t.Errorf("path = %s, want %s", path, tc.wantPath)
			}
			if fmt.Sprint(body) != fmt.Sprint(tc.wantBody) {
				t.Errorf("body = %v, want %v", body, tc.wantBody)
			}
		})
	}
}

func TestStoryPlayDryRun(t *testing.T) {
	newCmdTestClient(t, noAPICallHandler(t))
	setStoryFlags(t, map[string]string{"story-id": "4", "position": "75", "dry-run": "true"})

	out := captureStdout(func() {
		if err := storyPlayCmd.RunE(storyPlayCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	if want := "Dry run: would play story 4 on the frame's Buddy device from 1:15"; !strings.Contains(out, want) {
		t.Errorf("output %q missing %q", out, want)
	}
}

func TestParseStoryPosition(t *testing.T) {
	tests := []struct {
		in      string
		want    int
		wantErr bool
	}{
		{"", 0, false},
		{"90", 90, false},
		{"90s", 90, false},
		{"1m30s", 90, false},
		{"-5", 0, true},
		{"-1m", 0, true},
		{"later", 0, true},
	}
	for _, tc := range tests {
		got, err := parseStoryPosition(tc.in)
		if (err != nil) != tc.wantErr || got != tc.want {
			t.Errorf("parseStoryPosition(%q) = %d, %v; want %d, err=%v", tc.in, got, err, tc.want, tc.wantErr)
		}
	}
}

func TestFormatStoryDuration(t *testing.T) {
	for in, want := range map[int]string{0: "0:00", 684: "11:24", 3725: "62:05"} {
		if got := formatStoryDuration(in); got != want {
			t.Errorf("formatStoryDuration(%d) = %q, want %q", in, got, want)
		}
	}
}
