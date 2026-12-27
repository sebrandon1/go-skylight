package lib

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

func TestListCalendarEvents(t *testing.T) {
	tests := []struct {
		name           string
		dateMin        string
		dateMax        string
		timezone       string
		status         int
		response       string
		wantLen        int
		wantFirstTitle string
		wantCategoryID string
		wantErr        bool
	}{
		{
			name:           "returns events",
			status:         http.StatusOK,
			response:       `{"data":[{"id":"1","type":"calendar_event","attributes":{"summary":"Meeting","starts_at":"2024-01-15T10:00:00-06:00","ends_at":"2024-01-15T11:00:00-06:00","all_day":false},"relationships":{"categories":{"data":[]}}},{"id":"2","type":"calendar_event","attributes":{"summary":"Lunch","starts_at":"2024-01-15T12:00:00-06:00","ends_at":"2024-01-15T13:00:00-06:00","all_day":false},"relationships":{"categories":{"data":[]}}}]}`,
			wantLen:        2,
			wantFirstTitle: "Meeting",
		},
		{
			name:           "parses category from categories relationship",
			status:         http.StatusOK,
			response:       `{"data":[{"id":"1","type":"calendar_event","attributes":{"summary":"Party","starts_at":"2024-06-01T10:00:00-05:00","all_day":false},"relationships":{"categories":{"data":[{"id":"cat42","type":"category"}]}}}]}`,
			wantLen:        1,
			wantFirstTitle: "Party",
			wantCategoryID: "cat42",
		},
		{
			name:     "passes date range and timezone params",
			dateMin:  "2024-01-01",
			dateMax:  "2024-01-31",
			timezone: "America/Chicago",
			status:   http.StatusOK,
			response: `{"data":[]}`,
		},
		{
			name:    "not found returns error",
			status:  http.StatusNotFound,
			wantErr: true,
		},
		{
			name:    "server error returns error",
			status:  http.StatusInternalServerError,
			wantErr: true,
		},
		{
			name:     "invalid JSON returns error",
			status:   http.StatusOK,
			response: `not valid json`,
			wantErr:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					t.Errorf("expected GET, got %s", r.Method)
				}
				if r.URL.Path != "/api/frames/frame1/calendar_events" {
					t.Errorf("unexpected path: %s", r.URL.Path)
				}
				q := r.URL.Query()
				if tc.dateMin != "" && q.Get("date_min") != tc.dateMin {
					t.Errorf("date_min: want %q got %q", tc.dateMin, q.Get("date_min"))
				}
				if tc.dateMax != "" && q.Get("date_max") != tc.dateMax {
					t.Errorf("date_max: want %q got %q", tc.dateMax, q.Get("date_max"))
				}
				if tc.timezone != "" && q.Get("timezone") != tc.timezone {
					t.Errorf("timezone: want %q got %q", tc.timezone, q.Get("timezone"))
				}
				if q.Get("include") != calendarEventsInclude {
					t.Errorf("include: want %q got %q", calendarEventsInclude, q.Get("include"))
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				if tc.response != "" {
					if _, err := w.Write([]byte(tc.response)); err != nil {
						t.Errorf("write: %v", err)
					}
				}
			}))
			defer srv.Close()

			old := SkylightURL
			SkylightURL = srv.URL + "/api"
			defer func() { SkylightURL = old }()

			client, _ := NewClientWithToken("u", "t")
			events, err := client.ListCalendarEvents(context.Background(), "frame1", tc.dateMin, tc.dateMax, tc.timezone)
			if (err != nil) != tc.wantErr {
				t.Fatalf("wantErr=%v got %v", tc.wantErr, err)
			}
			if tc.wantErr {
				return
			}
			if len(events) != tc.wantLen {
				t.Errorf("wantLen=%d got %d", tc.wantLen, len(events))
			}
			if tc.wantFirstTitle != "" && len(events) > 0 && events[0].Title != tc.wantFirstTitle {
				t.Errorf("events[0].Title: want %q got %q", tc.wantFirstTitle, events[0].Title)
			}
			if tc.wantCategoryID != "" && len(events) > 0 && events[0].CategoryID != tc.wantCategoryID {
				t.Errorf("events[0].CategoryID: want %q got %q", tc.wantCategoryID, events[0].CategoryID)
			}
		})
	}
}

func TestCreateCalendarEvent(t *testing.T) {
	trueVal := true
	tests := []struct {
		name           string
		input          CalendarEventData
		status         int
		response       string
		wantTitle      string
		wantBodyAllDay *bool
		wantErr        bool
	}{
		{
			name:      "creates event",
			input:     CalendarEventData{Title: "New Event", StartAt: "2024-01-16T09:00:00-06:00"},
			status:    http.StatusCreated,
			response:  `{"data":{"id":"3","type":"calendar_event","attributes":{"summary":"New Event","starts_at":"2024-01-16T09:00:00-06:00","ends_at":"","all_day":false},"relationships":{"categories":{"data":[]}}}}`,
			wantTitle: "New Event",
		},
		{
			name:      "sends all fields in request body",
			input:     CalendarEventData{Title: "Birthday Party", Description: "Fun party", StartAt: "2024-06-15T14:00:00-05:00", EndAt: "2024-06-15T18:00:00-05:00"},
			status:    http.StatusCreated,
			response:  `{"data":{"id":"evt1","type":"calendar_event","attributes":{"summary":"Birthday Party","starts_at":"2024-06-15T14:00:00-05:00","ends_at":"2024-06-15T18:00:00-05:00","all_day":false},"relationships":{"categories":{"data":[]}}}}`,
			wantTitle: "Birthday Party",
		},
		{
			name:           "AllDay true is sent in request body",
			input:          CalendarEventData{Title: "Holiday", AllDay: &trueVal},
			status:         http.StatusCreated,
			response:       `{"data":{"id":"4","type":"calendar_event","attributes":{"summary":"Holiday","all_day":true},"relationships":{"categories":{"data":[]}}}}`,
			wantTitle:      "Holiday",
			wantBodyAllDay: &trueVal,
		},
		{
			name:    "not found returns error",
			input:   CalendarEventData{Title: "Test"},
			status:  http.StatusNotFound,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var capturedBody map[string]any
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("expected POST, got %s", r.Method)
				}
				if r.URL.Path != "/api/frames/frame1/calendar_events" {
					t.Errorf("unexpected path: %s", r.URL.Path)
				}
				if err := json.NewDecoder(r.Body).Decode(&capturedBody); err != nil {
					t.Errorf("decoding request body: %v", err)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				if tc.response != "" {
					if _, err := w.Write([]byte(tc.response)); err != nil {
						t.Errorf("write: %v", err)
					}
				}
			}))
			defer srv.Close()

			old := SkylightURL
			SkylightURL = srv.URL + "/api"
			defer func() { SkylightURL = old }()

			client, _ := NewClientWithToken("u", "t")
			event, err := client.CreateCalendarEvent(context.Background(), "frame1", tc.input)
			if (err != nil) != tc.wantErr {
				t.Fatalf("wantErr=%v got %v", tc.wantErr, err)
			}
			if tc.wantErr {
				return
			}
			if event.Title != tc.wantTitle {
				t.Errorf("Title: want %q got %q", tc.wantTitle, event.Title)
			}
			if tc.wantBodyAllDay != nil {
				got, ok := capturedBody["all_day"].(bool)
				if !ok || got != *tc.wantBodyAllDay {
					t.Errorf("request body all_day: want %v got %v (present=%v)", *tc.wantBodyAllDay, got, ok)
				}
			}
		})
	}
}

func TestUpdateCalendarEvent(t *testing.T) {
	falseVal := false
	tests := []struct {
		name           string
		eventID        string
		input          CalendarEventData
		status         int
		response       string
		wantTitle      string
		wantBodyAllDay *bool
		wantErr        bool
	}{
		{
			name:      "updates event",
			eventID:   "evt1",
			input:     CalendarEventData{Title: "Updated Event"},
			status:    http.StatusOK,
			response:  `{"data":{"id":"1","type":"calendar_event","attributes":{"summary":"Updated Event","starts_at":"","ends_at":"","all_day":false},"relationships":{"categories":{"data":[]}}}}`,
			wantTitle: "Updated Event",
		},
		{
			name:           "AllDay false is sent in request body",
			eventID:        "evt1",
			input:          CalendarEventData{AllDay: &falseVal},
			status:         http.StatusOK,
			response:       `{"data":{"id":"1","type":"calendar_event","attributes":{"summary":"","starts_at":"","ends_at":"","all_day":false},"relationships":{"categories":{"data":[]}}}}`,
			wantBodyAllDay: &falseVal,
		},
		{
			name:    "server error returns error",
			eventID: "evt1",
			input:   CalendarEventData{Title: "Test"},
			status:  http.StatusInternalServerError,
			wantErr: true,
		},
		{
			name:     "invalid JSON returns error",
			eventID:  "evt1",
			input:    CalendarEventData{Title: "Test"},
			status:   http.StatusOK,
			response: `{invalid json`,
			wantErr:  true,
		},
		{
			name:    "bad request returns error",
			eventID: "evt1",
			input:   CalendarEventData{Title: "Test"},
			status:  http.StatusBadRequest,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var capturedBody map[string]any
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPut {
					t.Errorf("expected PUT, got %s", r.Method)
				}
				_ = json.NewDecoder(r.Body).Decode(&capturedBody)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				if tc.response != "" {
					if _, err := w.Write([]byte(tc.response)); err != nil {
						t.Errorf("write: %v", err)
					}
				}
			}))
			defer srv.Close()

			old := SkylightURL
			SkylightURL = srv.URL + "/api"
			defer func() { SkylightURL = old }()

			client, _ := NewClientWithToken("u", "t")
			event, err := client.UpdateCalendarEvent(context.Background(), "frame1", tc.eventID, tc.input)
			if (err != nil) != tc.wantErr {
				t.Fatalf("wantErr=%v got %v", tc.wantErr, err)
			}
			if tc.wantErr {
				return
			}
			if tc.wantTitle != "" && event.Title != tc.wantTitle {
				t.Errorf("Title: want %q got %q", tc.wantTitle, event.Title)
			}
			if tc.wantBodyAllDay != nil {
				got, ok := capturedBody["all_day"].(bool)
				if !ok || got != *tc.wantBodyAllDay {
					t.Errorf("request body all_day: want %v got %v (present=%v)", *tc.wantBodyAllDay, got, ok)
				}
			}
		})
	}
}

func TestDeleteCalendarEvent(t *testing.T) {
	tests := []struct {
		name    string
		eventID string
		status  int
		wantErr bool
	}{
		{
			name:    "deletes with 204",
			eventID: "evt1",
			status:  http.StatusNoContent,
		},
		{
			name:    "deletes with 200 OK",
			eventID: "evt1",
			status:  http.StatusOK,
		},
		{
			name:    "server error returns error",
			eventID: "evt1",
			status:  http.StatusInternalServerError,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodDelete {
					t.Errorf("expected DELETE, got %s", r.Method)
				}
				w.WriteHeader(tc.status)
			}))
			defer srv.Close()

			old := SkylightURL
			SkylightURL = srv.URL + "/api"
			defer func() { SkylightURL = old }()

			client, _ := NewClientWithToken("u", "t")
			err := client.DeleteCalendarEvent(context.Background(), "frame1", tc.eventID)
			if (err != nil) != tc.wantErr {
				t.Fatalf("wantErr=%v got %v", tc.wantErr, err)
			}
		})
	}
}

func TestListSourceCalendars(t *testing.T) {
	tests := []struct {
		name         string
		status       int
		response     string
		wantLen      int
		wantProvider string
		checkEnabled bool
		wantEnabled  bool
		wantErr      bool
	}{
		{
			name:         "returns calendars",
			status:       http.StatusOK,
			response:     `{"data":[{"id":"1","type":"source_calendar_detail","attributes":{"label":"Google Calendar","kind":"google","editable":true}}]}`,
			wantLen:      1,
			wantProvider: "google",
			checkEnabled: true,
			wantEnabled:  true,
		},
		{
			name:         "editable false maps to Enabled false",
			status:       http.StatusOK,
			response:     `{"data":[{"id":"2","type":"source_calendar_detail","attributes":{"label":"Read-only","kind":"gmail","editable":false}}]}`,
			wantLen:      1,
			checkEnabled: true,
			wantEnabled:  false,
		},
		{
			name:    "server error returns error",
			status:  http.StatusInternalServerError,
			wantErr: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					t.Errorf("expected GET, got %s", r.Method)
				}
				if r.URL.Path != "/api/frames/frame1/source_calendars" {
					t.Errorf("unexpected path: %s", r.URL.Path)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				if tc.response != "" {
					if _, err := w.Write([]byte(tc.response)); err != nil {
						t.Errorf("write: %v", err)
					}
				}
			}))
			defer srv.Close()

			old := SkylightURL
			SkylightURL = srv.URL + "/api"
			defer func() { SkylightURL = old }()

			client, _ := NewClientWithToken("u", "t")
			calendars, err := client.ListSourceCalendars(context.Background(), "frame1")
			if (err != nil) != tc.wantErr {
				t.Fatalf("wantErr=%v got %v", tc.wantErr, err)
			}
			if tc.wantErr {
				return
			}
			if len(calendars) != tc.wantLen {
				t.Errorf("wantLen=%d got %d", tc.wantLen, len(calendars))
			}
			if tc.wantProvider != "" && len(calendars) > 0 && calendars[0].Provider != tc.wantProvider {
				t.Errorf("Provider: want %q got %q", tc.wantProvider, calendars[0].Provider)
			}
			if tc.checkEnabled && len(calendars) > 0 && calendars[0].Enabled != tc.wantEnabled {
				t.Errorf("Enabled: want %v got %v", tc.wantEnabled, calendars[0].Enabled)
			}
		})
	}
}

func TestUpdateSourceCalendar(t *testing.T) {
	tests := []struct {
		name     string
		sourceID string
		enabled  bool
		status   int
		wantErr  bool
	}{
		{
			name:     "enables source calendar",
			sourceID: "sc1",
			enabled:  true,
			status:   http.StatusOK,
		},
		{
			name:     "disables source calendar",
			sourceID: "sc1",
			enabled:  false,
			status:   http.StatusNoContent,
		},
		{
			name:     "server error returns error",
			sourceID: "sc1",
			enabled:  true,
			status:   http.StatusInternalServerError,
			wantErr:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var capturedMethod string
			var capturedPath string
			var capturedBody map[string]any

			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				capturedMethod = r.Method
				capturedPath = r.URL.Path
				_ = json.NewDecoder(r.Body).Decode(&capturedBody)
				w.WriteHeader(tc.status)
			}))
			defer srv.Close()

			old := SkylightURL
			SkylightURL = srv.URL + "/api"
			defer func() { SkylightURL = old }()

			client, _ := NewClientWithToken("u", "t")
			err := client.UpdateSourceCalendar(context.Background(), "frame1", tc.sourceID, tc.enabled)
			if (err != nil) != tc.wantErr {
				t.Fatalf("wantErr=%v got %v", tc.wantErr, err)
			}
			if tc.wantErr {
				return
			}
			if capturedMethod != "PATCH" {
				t.Errorf("method: want PATCH got %s", capturedMethod)
			}
			wantPath := "/api/frames/frame1/source_calendars/" + tc.sourceID
			if capturedPath != wantPath {
				t.Errorf("path: want %q got %q", wantPath, capturedPath)
			}
			sc, ok := capturedBody["source_calendar"].(map[string]any)
			if !ok {
				t.Fatalf("request body missing source_calendar wrapper")
			}
			gotEnabled, _ := sc["enabled"].(bool)
			if gotEnabled != tc.enabled {
				t.Errorf("enabled: want %v got %v", tc.enabled, gotEnabled)
			}
		})
	}
}

func TestGetCalendarEvent(t *testing.T) {
	const list = `{"data":[` +
		`{"id":"ev1","type":"calendar_event","attributes":{"summary":"Dentist","starts_at":"2026-08-10T09:00:00Z","ends_at":"2026-08-10T10:00:00Z","all_day":false},"relationships":{"categories":{"data":[]}}},` +
		`{"id":"ev2","type":"calendar_event","attributes":{"summary":"Party","all_day":false},"relationships":{"categories":{"data":[{"id":"cat7","type":"category"}]}}}` +
		`]}`

	tests := []struct {
		name         string
		eventID      string
		status       int
		response     string
		wantTitle    string
		wantCatID    string
		wantErr      bool
		wantNotFound bool
	}{
		{name: "returns matching event", eventID: "ev1", status: http.StatusOK, response: list, wantTitle: "Dentist"},
		{name: "parses category from relationship", eventID: "ev2", status: http.StatusOK, response: list, wantTitle: "Party", wantCatID: "cat7"},
		{name: "id not in list returns NotFoundError", eventID: "nope", status: http.StatusOK, response: list, wantErr: true, wantNotFound: true},
		{name: "empty list returns NotFoundError", eventID: "ev1", status: http.StatusOK, response: `{"data":[]}`, wantErr: true, wantNotFound: true},
		{name: "invalid JSON returns error", eventID: "ev1", status: http.StatusOK, response: `not valid json`, wantErr: true},
		{name: "server error returns error", eventID: "ev1", status: http.StatusInternalServerError, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					t.Errorf("expected GET, got %s", r.Method)
				}
				if want := "/api/frames/frame1/calendar_events"; r.URL.Path != want {
					t.Errorf("path: want %q got %q", want, r.URL.Path)
				}
				// The window must span the past and the future around today.
				today := time.Now().Format(DateFormat)
				q := r.URL.Query()
				if min, max := q.Get("date_min"), q.Get("date_max"); min == "" || max == "" || min >= today || max <= today {
					t.Errorf("window [%q, %q) does not straddle today %s", min, max, today)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				if tc.response != "" {
					if _, err := w.Write([]byte(tc.response)); err != nil {
						t.Errorf("write: %v", err)
					}
				}
			}))
			defer srv.Close()

			old := SkylightURL
			SkylightURL = srv.URL + "/api"
			defer func() { SkylightURL = old }()

			client, _ := NewClientWithToken("u", "t")
			event, err := client.GetCalendarEvent(context.Background(), "frame1", tc.eventID)
			if (err != nil) != tc.wantErr {
				t.Fatalf("wantErr=%v got %v", tc.wantErr, err)
			}
			if IsNotFound(err) != tc.wantNotFound {
				t.Errorf("IsNotFound=%v, want %v (err %v)", IsNotFound(err), tc.wantNotFound, err)
			}
			if tc.wantErr {
				return
			}
			if event.Title != tc.wantTitle {
				t.Errorf("Title: want %q got %q", tc.wantTitle, event.Title)
			}
			if tc.wantCatID != "" && event.CategoryID != tc.wantCatID {
				t.Errorf("CategoryID: want %q got %q", tc.wantCatID, event.CategoryID)
			}
		})
	}
}

func TestCreateCalendarEvent_SendsEmojiIcon(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decoding request body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"data":{"id":"5","type":"calendar_event","attributes":{"summary":"Party","emoji_icon":"🎉"},"relationships":{"category":{"data":{"id":"cat1","type":"category"}}}}}`))
	}))
	defer srv.Close()

	old := SkylightURL
	SkylightURL = srv.URL + "/api"
	defer func() { SkylightURL = old }()

	client, _ := NewClientWithToken("u", "t")
	event, err := client.CreateCalendarEvent(context.Background(), "frame1", CalendarEventData{Title: "Party", EmojiIcon: "🎉"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got, _ := body["emoji_icon"].(string); got != "🎉" {
		t.Errorf("request body emoji_icon = %q, want 🎉", got)
	}
	if event.EmojiIcon != "🎉" || event.CategoryID != "cat1" {
		t.Errorf("event = %+v, want emoji 🎉 and category cat1", event)
	}
}

// TestCreateCalendarEvent_Countdown checks the request shape the web app uses
// for countdowns (kind standard + countdown_enabled + category_ids) and that
// countdown_enabled is decoded from the response (#595).
func TestCreateCalendarEvent_Countdown(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decoding request body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"data":{"id":"6","type":"calendar_event","attributes":{"summary":"Trip","all_day":true,"countdown_enabled":true}}}`))
	}))
	defer srv.Close()

	old := SkylightURL
	SkylightURL = srv.URL + "/api"
	defer func() { SkylightURL = old }()

	client, _ := NewClientWithToken("u", "t")
	on := true
	event, err := client.CreateCalendarEvent(context.Background(), "frame1", CalendarEventData{
		Title:            "Trip",
		Kind:             CalendarEventKindStandard,
		CategoryIDs:      []string{"cat1"},
		CountdownEnabled: &on,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if body["kind"] != CalendarEventKindStandard || body["countdown_enabled"] != true {
		t.Errorf("body kind/countdown_enabled = %v/%v", body["kind"], body["countdown_enabled"])
	}
	if ids, _ := body["category_ids"].([]any); len(ids) != 1 || ids[0] != "cat1" {
		t.Errorf("body category_ids = %v, want [cat1]", body["category_ids"])
	}
	if _, ok := body["event_type"]; ok {
		t.Errorf("event_type must not be sent, got %v", body["event_type"])
	}
	if !event.CountdownEnabled {
		t.Errorf("event.CountdownEnabled = false, want true")
	}
}

// TestUpdateCalendarEvent_CountdownOmittedWhenNil checks that a nil
// CountdownEnabled leaves the field out, and false is sent explicitly.
func TestUpdateCalendarEvent_CountdownOmittedWhenNil(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body = nil
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"id":"6","type":"calendar_event","attributes":{"summary":"Trip"}}}`))
	}))
	defer srv.Close()

	old := SkylightURL
	SkylightURL = srv.URL + "/api"
	defer func() { SkylightURL = old }()

	client, _ := NewClientWithToken("u", "t")
	if _, err := client.UpdateCalendarEvent(context.Background(), "frame1", "6", CalendarEventData{Title: "Trip"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, ok := body["countdown_enabled"]; ok {
		t.Errorf("countdown_enabled sent when nil: %v", body)
	}
	off := false
	if _, err := client.UpdateCalendarEvent(context.Background(), "frame1", "6", CalendarEventData{CountdownEnabled: &off}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if v, ok := body["countdown_enabled"]; !ok || v != false {
		t.Errorf("countdown_enabled = %v (present %v), want false", v, ok)
	}
}

// TestListCalendarEvents_MultipleProfilesAndAttributes uses an event shaped
// like a live API 2026-10-15 response (include=categories): a to-many
// "categories" relationship and null for unset attributes.
func TestListCalendarEvents_MultipleProfilesAndAttributes(t *testing.T) {
	const response = `{"data":[` +
		`{"id":"1","type":"calendar_event","attributes":{"summary":"Family trip","starts_at":"2026-12-20T00:00:00.000Z","ends_at":"2026-12-27T00:00:00.000Z","all_day":true,` +
		`"description":null,"location":"Orlando, FL","timezone":"America/Chicago","status":"approved","kind":"standard","source":"skylight","calendar_id":null,` +
		`"owner_email":"owner@example.com","uid":"abc123@ourskylight.com","invited_emails":null,"recurring":true,"rrule":["RRULE:FREQ=YEARLY"],` +
		`"master_event_id":null,"editable":true,"emoji_icon":null,"countdown_enabled":false,"lat":28.4,"lng":-81.5},` +
		`"relationships":{"categories":{"data":[{"id":"c1","type":"category"},{"id":"c2","type":"category"},{"id":"c3","type":"category"},{"id":"c4","type":"category"}]},` +
		`"calendar_account":{"data":null},"event_notification_setting":{"data":null}}},` +
		`{"id":"2","type":"calendar_event","attributes":{"summary":"Dentist","source":"google","calendar_id":"cal9","invited_emails":["a@example.com"]},` +
		`"relationships":{"category":{"data":{"id":"c2","type":"category"}}}},` +
		`{"id":"3","type":"calendar_event","attributes":{"summary":"Unassigned"},"relationships":{"categories":{"data":[]}}}` +
		`]}`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(response))
	}))
	defer srv.Close()

	client, _ := NewClientWithToken("u", "t", WithBaseURL(srv.URL+"/api"))
	events, err := client.ListCalendarEvents(context.Background(), "frame1", "", "", "")
	if err != nil {
		t.Fatalf("ListCalendarEvents: %v", err)
	}
	if len(events) != 3 {
		t.Fatalf("got %d events, want 3", len(events))
	}

	trip := events[0]
	if want := []string{"c1", "c2", "c3", "c4"}; !reflect.DeepEqual(trip.CategoryIDs, want) {
		t.Errorf("CategoryIDs = %v, want %v", trip.CategoryIDs, want)
	}
	if trip.CategoryID != "c1" {
		t.Errorf("CategoryID = %q, want first of CategoryIDs (c1)", trip.CategoryID)
	}
	wantTrip := CalendarEvent{
		ID: "1", Title: "Family trip", StartAt: "2026-12-20T00:00:00.000Z", EndAt: "2026-12-27T00:00:00.000Z", AllDay: true,
		CategoryID: "c1", CategoryIDs: []string{"c1", "c2", "c3", "c4"},
		Location: "Orlando, FL", Timezone: "America/Chicago", Status: "approved", Kind: CalendarEventKindStandard,
		Source: "skylight", OwnerEmail: "owner@example.com", UID: "abc123@ourskylight.com",
		Recurring: true, RRule: []string{"RRULE:FREQ=YEARLY"}, Editable: true,
	}
	if !reflect.DeepEqual(trip, wantTrip) {
		t.Errorf("event 1 =\n %+v\nwant\n %+v", trip, wantTrip)
	}

	dentist := events[1]
	if !reflect.DeepEqual(dentist.CategoryIDs, []string{"c2"}) || dentist.CategoryID != "c2" {
		t.Errorf("to-one category: CategoryIDs = %v, CategoryID = %q, want [c2] and c2", dentist.CategoryIDs, dentist.CategoryID)
	}
	if dentist.Source != "google" || dentist.CalendarID != "cal9" || !reflect.DeepEqual(dentist.InvitedEmails, []string{"a@example.com"}) {
		t.Errorf("event 2 source fields = %q %q %v", dentist.Source, dentist.CalendarID, dentist.InvitedEmails)
	}

	if unassigned := events[2]; unassigned.CategoryIDs != nil || unassigned.CategoryID != "" {
		t.Errorf("unassigned event: CategoryIDs = %v, CategoryID = %q, want none", unassigned.CategoryIDs, unassigned.CategoryID)
	}
}

func TestCalendarEventData_MarshalCategories(t *testing.T) {
	tests := []struct {
		name string
		data CalendarEventData
		want string
	}{
		{"unset leaves profiles alone", CalendarEventData{Title: "Trip"}, `{"summary":"Trip"}`},
		{"several profiles", CalendarEventData{CategoryIDs: []string{"1", "2"}}, `{"category_ids":["1","2"]}`},
		{"single legacy profile", CalendarEventData{CategoryID: "1"}, `{"category_id":"1"}`},
		{"clear", CalendarEventData{Title: "Trip", ClearCategories: true}, `{"summary":"Trip","category_ids":[]}`},
		{"clear overrides IDs", CalendarEventData{CategoryID: "1", CategoryIDs: []string{"2"}, ClearCategories: true}, `{"category_ids":[]}`},
		{"location, timezone and rrule", CalendarEventData{Location: "Pool", Timezone: "America/Chicago", RRule: []string{"RRULE:FREQ=DAILY"}}, `{"location":"Pool","timezone":"America/Chicago","rrule":["RRULE:FREQ=DAILY"]}`},
		{"clear keeps other fields", CalendarEventData{Location: "Pool", ClearCategories: true}, `{"location":"Pool","category_ids":[]}`},
		{"clear rrule", CalendarEventData{Location: "Pool", ClearRRule: true}, `{"location":"Pool","rrule":[]}`},
		{"clear rrule overrides rule", CalendarEventData{RRule: []string{"RRULE:FREQ=DAILY"}, ClearRRule: true}, `{"rrule":[]}`},
		{"clear both", CalendarEventData{ClearCategories: true, ClearRRule: true}, `{"category_ids":[],"rrule":[]}`},
		{"empty lists omitted", CalendarEventData{Title: "Trip", CategoryIDs: []string{}, RRule: []string{}}, `{"summary":"Trip"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := json.Marshal(tt.data)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			if string(got) != tt.want {
				t.Errorf("got %s, want %s", got, tt.want)
			}
		})
	}
}
