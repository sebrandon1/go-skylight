package lib

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const testStoryJSON = `{"id":"1","type":"story","attributes":{"key":"goldilocks_and_the_three_bears","locale":"en","title":"Goldilocks and the Three Bears","author":"Flora Annie Steel","narrator":"Geraldo Cortes","description":null,"duration_seconds":684,"color":"lavender","audio_url":"https://s3.example/story.mp3?sig=x","thumbnail_url":"https://cdn.example/t.png","hero_url":"https://cdn.example/h.png"}}`

func TestListStories(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		response string
		wantLen  int
		wantErr  bool
	}{
		{name: "flattens stories", status: http.StatusOK, response: `{"data":[` + testStoryJSON + `]}`, wantLen: 1},
		{name: "empty catalog", status: http.StatusOK, response: `{"data":[]}`, wantLen: 0},
		{name: "unauthorized", status: http.StatusUnauthorized, response: `{}`, wantErr: true},
		{name: "invalid JSON", status: http.StatusOK, response: `nope`, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			client := newMessageTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					t.Errorf("expected GET, got %s", r.Method)
				}
				if r.URL.Path != "/api/stories" {
					t.Errorf("unexpected path %s", r.URL.Path)
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.response)
			})

			stories, err := client.ListStories(context.Background())
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(stories) != tc.wantLen {
				t.Fatalf("got %d stories, want %d", len(stories), tc.wantLen)
			}
			if tc.wantLen == 0 {
				return
			}
			want := Story{
				ID: "1", Key: "goldilocks_and_the_three_bears", Locale: "en",
				Title: "Goldilocks and the Three Bears", Author: "Flora Annie Steel",
				Narrator: "Geraldo Cortes", DurationSeconds: 684, Color: "lavender",
				AudioURL: "https://s3.example/story.mp3?sig=x", ThumbnailURL: "https://cdn.example/t.png",
				HeroURL: "https://cdn.example/h.png",
			}
			if stories[0] != want {
				t.Errorf("got %+v, want %+v", stories[0], want)
			}
		})
	}
}

func TestPlayStory(t *testing.T) {
	tests := []struct {
		name         string
		storyID      int
		position     int
		status       int
		wantBody     map[string]any
		wantErr      string
		wantNoServer bool
	}{
		{name: "from start", storyID: 1, status: http.StatusOK, wantBody: map[string]any{"story_id": float64(1)}},
		{name: "with position", storyID: 3, position: 90, status: http.StatusNoContent, wantBody: map[string]any{"story_id": float64(3), "position_seconds": float64(90)}},
		{name: "not a buddy", storyID: 1, status: http.StatusUnprocessableEntity, wantErr: "Device is not a buddy"},
		{name: "negative position", storyID: 1, position: -1, wantErr: "negative", wantNoServer: true},
		{name: "invalid story", storyID: 0, wantErr: "invalid story ID", wantNoServer: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			client := newMessageTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if tc.wantNoServer {
					t.Errorf("expected no request, got %s %s", r.Method, r.URL.Path)
				}
				if r.Method != http.MethodPost {
					t.Errorf("expected POST, got %s", r.Method)
				}
				if want := "/api/frames/f1/devices/d1/story_playback/play"; r.URL.Path != want {
					t.Errorf("path = %s, want %s", r.URL.Path, want)
				}
				body := decodeBody(t, r)
				if tc.wantBody != nil && fmt.Sprint(body) != fmt.Sprint(tc.wantBody) {
					t.Errorf("body = %v, want %v", body, tc.wantBody)
				}
				w.WriteHeader(tc.status)
				if tc.status == http.StatusUnprocessableEntity {
					fmt.Fprint(w, `{"errors":["Device is not a buddy"]}`)
				}
			})

			err := client.PlayStory(context.Background(), "f1", "d1", tc.storyID, tc.position)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want containing %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestStoryPlaybackRejectsUnknownCommand(t *testing.T) {
	client := newMessageTestClient(t, func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("expected no request, got %s %s", r.Method, r.URL.Path)
	})
	err := client.storyPlayback(context.Background(), "f1", "d1", "rewind", storyPlaybackBody{StoryID: 1})
	if err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Fatalf("error = %v, want unsupported command", err)
	}
}
