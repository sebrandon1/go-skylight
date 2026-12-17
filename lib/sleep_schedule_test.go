package lib

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

const testSleepBlockJSON = `{"id":"42","type":"sleep_schedule_block","attributes":{"kind":"sleep","enabled":true,"label":"Bedtime","rrule":"FREQ=WEEKLY;BYDAY=MO,TU","start_time":"19:30","end_time":"07:00","light_color":"red","light_brightness":20}}`

const testScreensaverBlockJSON = `{"id":"43","type":"sleep_schedule_block","attributes":{"kind":"screensaver","enabled":false,"label":null,"rrule":"FREQ=WEEKLY;BYDAY=SA,SU","start_time":"09:00","end_time":null,"light_color":null,"light_brightness":null}}`

const sleepBlocksPath = "/api/frames/frame1/devices/dev1/sleep_schedule_blocks"

func ptr[T any](v T) *T { return &v }

func TestListSleepScheduleBlocks(t *testing.T) {
	client := newMessageTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != sleepBlocksPath {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[` + testSleepBlockJSON + `,` + testScreensaverBlockJSON + `]}`))
	})

	blocks, err := client.ListSleepScheduleBlocks(context.Background(), "frame1", "dev1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(blocks) != 2 {
		t.Fatalf("got %d blocks, want 2", len(blocks))
	}
	b := blocks[0]
	if b.ID != "42" || b.Kind != "sleep" || !b.Enabled || b.Label != "Bedtime" || b.RRule != "FREQ=WEEKLY;BYDAY=MO,TU" ||
		b.StartTime != "19:30" || b.EndTime != "07:00" || b.LightColor != "red" || b.LightBrightness == nil || *b.LightBrightness != 20 {
		t.Errorf("unexpected block: %+v", b)
	}
	s := blocks[1]
	if s.Kind != "screensaver" || s.Enabled || s.Label != "" || s.EndTime != "" || s.LightColor != "" || s.LightBrightness != nil {
		t.Errorf("unexpected null handling: %+v", s)
	}
}

func TestGetSleepScheduleBlock(t *testing.T) {
	client := newMessageTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != sleepBlocksPath+"/42" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":` + testSleepBlockJSON + `}`))
	})

	b, err := client.GetSleepScheduleBlock(context.Background(), "frame1", "dev1", "42")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if b.ID != "42" {
		t.Errorf("ID = %q", b.ID)
	}
}

func TestCreateSleepScheduleBlock(t *testing.T) {
	var got map[string]any
	client := newMessageTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != sleepBlocksPath {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		got = decodeBody(t, r)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"data":` + testSleepBlockJSON + `}`))
	})

	_, err := client.CreateSleepScheduleBlock(context.Background(), "frame1", "dev1", SleepScheduleBlockData{
		Kind: "wake", StartTime: "07:00", EndTime: ptr("07:30"), LightColor: ptr("green"),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := map[string]any{
		"kind": "wake", "start_time": "07:00", "end_time": "07:30", "light_color": "green",
		"enabled": true, "rrule": everyDayRRule,
	}
	if len(got) != len(want) {
		t.Errorf("body = %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("body[%s] = %v, want %v", k, got[k], v)
		}
	}
}

func TestCreateSleepScheduleBlockValidation(t *testing.T) {
	client := newMessageTestClient(t, func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("expected no API call, got %s %s", r.Method, r.URL.Path)
	})
	tests := []struct {
		name string
		data SleepScheduleBlockData
		want string
	}{
		{"missing kind", SleepScheduleBlockData{StartTime: "07:00"}, "requires a kind"},
		{"missing start", SleepScheduleBlockData{Kind: "sleep"}, "requires a kind and a start time"},
		{"bad kind", SleepScheduleBlockData{Kind: "nap", StartTime: "07:00"}, `invalid kind "nap"`},
		{"bad start", SleepScheduleBlockData{Kind: "sleep", StartTime: "7pm"}, "invalid start time"},
		{"bad end", SleepScheduleBlockData{Kind: "sleep", StartTime: "19:00", EndTime: ptr("25:00")}, "invalid end time"},
		{"bad color", SleepScheduleBlockData{Kind: "wake", StartTime: "07:00", LightColor: ptr("purple")}, "invalid light color"},
		{"bad brightness", SleepScheduleBlockData{Kind: "sleep", StartTime: "19:00", LightBrightness: ptr(101)}, "invalid light brightness"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := client.CreateSleepScheduleBlock(context.Background(), "frame1", "dev1", tc.data)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestUpdateSleepScheduleBlock(t *testing.T) {
	var got map[string]any
	client := newMessageTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch || r.URL.Path != sleepBlocksPath+"/42" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		got = decodeBody(t, r)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":` + testSleepBlockJSON + `}`))
	})

	_, err := client.UpdateSleepScheduleBlock(context.Background(), "frame1", "dev1", "42", SleepScheduleBlockData{
		Enabled: ptr(false), EndTime: ptr(""), LightBrightness: ptr(0),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 3 || got["enabled"] != false || got["light_brightness"] != float64(0) {
		t.Errorf("body = %v", got)
	}
	if v, ok := got["end_time"]; !ok || v != nil {
		t.Errorf("end_time = %v (present %v), want null", v, ok)
	}
}

func TestUpdateSleepScheduleBlockSurfacesAPIError(t *testing.T) {
	client := newMessageTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"errors":["Start time overlaps another block"]}`))
	})

	_, err := client.UpdateSleepScheduleBlock(context.Background(), "frame1", "dev1", "42", SleepScheduleBlockData{StartTime: "08:00"})
	if err == nil || !strings.Contains(err.Error(), "overlaps") {
		t.Errorf("err = %v, want API message", err)
	}
}

func TestDeleteSleepScheduleBlock(t *testing.T) {
	client := newMessageTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != sleepBlocksPath+"/42" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		w.WriteHeader(http.StatusNoContent)
	})

	if err := client.DeleteSleepScheduleBlock(context.Background(), "frame1", "dev1", "42"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestWeeklyRRule(t *testing.T) {
	tests := []struct {
		days    []string
		want    string
		wantErr bool
	}{
		{nil, everyDayRRule, false},
		{[]string{"mon", "TUE"}, "FREQ=WEEKLY;BYDAY=MO,TU", false},
		{[]string{"weekdays"}, "FREQ=WEEKLY;BYDAY=MO,TU,WE,TH,FR", false},
		{[]string{"weekends"}, "FREQ=WEEKLY;BYDAY=SU,SA", false},
		{[]string{"sat", "fri", "fri"}, "FREQ=WEEKLY;BYDAY=FR,SA", false},
		{[]string{"daily"}, everyDayRRule, false},
		{[]string{"someday"}, "", true},
	}
	for _, tc := range tests {
		got, err := WeeklyRRule(tc.days)
		if (err != nil) != tc.wantErr || got != tc.want {
			t.Errorf("WeeklyRRule(%v) = %q, %v; want %q (err %v)", tc.days, got, err, tc.want, tc.wantErr)
		}
	}
}

func TestSleepScheduleBlockAPIErrors(t *testing.T) {
	client := newMessageTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"errors":["Device must be a buddy device"]}`))
	})
	ctx := context.Background()

	if _, err := client.ListSleepScheduleBlocks(ctx, "frame1", "dev1"); err == nil {
		t.Error("ListSleepScheduleBlocks: want error")
	}
	if _, err := client.GetSleepScheduleBlock(ctx, "frame1", "dev1", "42"); err == nil {
		t.Error("GetSleepScheduleBlock: want error")
	}
	_, err := client.CreateSleepScheduleBlock(ctx, "frame1", "dev1", SleepScheduleBlockData{Kind: "sleep", StartTime: "19:30"})
	if err == nil || !strings.Contains(err.Error(), "buddy device") {
		t.Errorf("CreateSleepScheduleBlock: err = %v, want API message", err)
	}
	if err := client.DeleteSleepScheduleBlock(ctx, "frame1", "dev1", "42"); err == nil {
		t.Error("DeleteSleepScheduleBlock: want error")
	}
}
