package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/sebrandon1/go-skylight/lib"
)

// testCmdIntentJSON is a draft import: its result is a text summary.
const testCmdIntentJSON = `{"id":"7","type":"auto_creation_intent","attributes":{"created_via":"app_form","created_at":"2026-12-01T10:00:00Z","engine":"event_importer","status":"ready_for_draft_review","result":"Event created successfully!\n\nEvent [ID e1]: Trip","related_import_ids":[],"attachment_count":0,"attachment_put_url":"https://s3.example/presigned-secret"},"relationships":{"list":{"data":null}}}`

const testCmdCreatedItemsJSON = `{"data":[{"id":"1331095895","type":"auto_created_item","attributes":{"class_name":"CalendarEvent","label":"Old trip","sub_label":"2025-03-12","parent_id":null,"destroyed":false}}]}`

const testCmdDraftEventsJSON = `{"data":[` +
	`{"id":"e1","type":"calendar_event","attributes":{"summary":"Trip","status":"pending_draft_approval","starts_at":"2026-12-30T15:00:00.000-06:00"},"relationships":{"categories":{"data":[]}}},` +
	`{"id":"e2","type":"calendar_event","attributes":{"summary":"Game","status":"approved"},"relationships":{"categories":{"data":[]}}}],"included":[]}`

// magicImportHandler serves the frame and auto_creation_intents endpoints and
// records each non-GET request as "METHOD path body". created_meals answers
// 404 so show must tolerate a missing draft collection.
func magicImportHandler(writes *[]string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method != http.MethodGet {
			b, _ := io.ReadAll(r.Body)
			*writes = append(*writes, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+string(b)))
		}
		p := r.URL.Path
		switch {
		case p == "/frames/test-frame":
			fmt.Fprint(w, `{"data":{"id":"test-frame","attributes":{"name":"Home","timezone":"America/Chicago"}}}`)
		case strings.HasSuffix(p, "/created_items"):
			fmt.Fprint(w, testCmdCreatedItemsJSON)
		case strings.HasSuffix(p, "/created_events"):
			if r.URL.Query().Get("timezone") != "America/Chicago" {
				http.Error(w, "missing timezone", http.StatusBadRequest)
				return
			}
			fmt.Fprint(w, testCmdDraftEventsJSON)
		case strings.HasSuffix(p, "/created_recipes"):
			fmt.Fprint(w, `{"data":[{"id":"r1","type":"meal_recipe","attributes":{"summary":"Tacos","status":"pending_draft_approval"}}]}`)
		case strings.HasSuffix(p, "/created_meals"):
			http.NotFound(w, r)
		case strings.HasSuffix(p, "/created_lists"):
			fmt.Fprint(w, `{"data":[{"id":"l1","type":"list","attributes":{"label":"Groceries"}}]}`)
		case strings.HasSuffix(p, "/created_list_items"):
			fmt.Fprint(w, `{"data":[{"id":"li1","type":"list_item","attributes":{"label":"Milk"}},{"id":"li2","type":"list_item","attributes":{"label":"Eggs","status":"completed"}}]}`)
		case strings.HasSuffix(p, "/bulk_approve"), strings.HasSuffix(p, "/undo"):
			w.WriteHeader(http.StatusNoContent)
		case strings.HasSuffix(p, "/auto_creation_intents") && r.Method == http.MethodGet:
			fmt.Fprint(w, `{"data":[`+testCmdIntentJSON+`]}`)
		default:
			fmt.Fprint(w, `{"data":`+testCmdIntentJSON+`}`)
		}
	}
}

func setDryRun(t *testing.T) {
	t.Helper()
	orig := dryRun
	dryRun = true
	t.Cleanup(func() { dryRun = orig })
}

func TestMagicImportCommandsRegistered(t *testing.T) {
	assertCommandRegistered(t, rootCmd, "magic-import")
	for _, use := range []string{subList, subShow, subCreate, "approve", "undo"} {
		assertCommandRegistered(t, magicImportCmd, use)
	}
}

func TestMagicImportListCmd_Table(t *testing.T) {
	var writes []string
	newCmdTestClient(t, magicImportHandler(&writes))
	setOutputFormat(t, outputTable)

	out := captureStdout(func() {
		if err := magicImportListCmd.RunE(magicImportListCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	for _, want := range []string{"ENGINE", "event_importer", "ready_for_draft_review", "app_form"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "presigned") {
		t.Errorf("table output leaked attachment_put_url:\n%s", out)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if f := strings.Fields(lines[len(lines)-1]); f[len(f)-1] != "-" {
		t.Errorf("item count for a text result should be -, got line %q", lines[len(lines)-1])
	}
}

func TestMagicImportListCmd_JSONHidesPutURL(t *testing.T) {
	var writes []string
	newCmdTestClient(t, magicImportHandler(&writes))
	setOutputFormat(t, outputJSON)

	out := captureStdout(func() {
		if err := magicImportListCmd.RunE(magicImportListCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	var got []lib.MagicImport
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("decoding output: %v\n%s", err, out)
	}
	if len(got) != 1 || got[0].ID != "7" {
		t.Fatalf("unexpected output: %+v", got)
	}
	var result string
	if err := json.Unmarshal(got[0].Result, &result); err != nil || !strings.HasPrefix(result, "Event created successfully!") {
		t.Errorf("string result not kept as raw JSON: %s (%v)", got[0].Result, err)
	}
	if strings.Contains(out, "presigned") {
		t.Errorf("JSON output leaked attachment_put_url:\n%s", out)
	}
}

func TestMagicImportShowCmd(t *testing.T) {
	var writes []string
	newCmdTestClient(t, magicImportHandler(&writes))
	setOutputFormat(t, outputTable)
	setFlag(t, magicImportShowCmd, flagImportID, "7")

	out := captureStdout(func() {
		if err := magicImportShowCmd.RunE(magicImportShowCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	for _, want := range []string{"Drafts:", "pending_draft_approval", "Trip", "Tacos", "Groceries", "Milk", "Created items:", "CalendarEvent", "Old trip"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	if len(writes) != 0 {
		t.Errorf("show must not write: %v", writes)
	}
}

func TestMagicImportShowCmd_JSON(t *testing.T) {
	var writes []string
	newCmdTestClient(t, magicImportHandler(&writes))
	setOutputFormat(t, outputJSON)
	setFlag(t, magicImportShowCmd, flagImportID, "7")

	out := captureStdout(func() {
		if err := magicImportShowCmd.RunE(magicImportShowCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	var got lib.MagicImportDetail
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("decoding output: %v\n%s", err, out)
	}
	if len(got.DraftEvents) != 2 || len(got.DraftRecipes) != 1 || len(got.DraftMeals) != 0 || len(got.DraftLists) != 1 || len(got.DraftListItems) != 2 || len(got.Items) != 1 {
		t.Errorf("unexpected detail: %+v", got)
	}
}

func TestMagicImportShowCmd_DraftError(t *testing.T) {
	newCmdTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/created_recipes") {
			http.Error(w, "boom", http.StatusInternalServerError)
			return
		}
		magicImportHandler(new([]string))(w, r)
	})
	setFlag(t, magicImportShowCmd, flagImportID, "7")
	captureStdout(func() {
		if err := magicImportShowCmd.RunE(magicImportShowCmd, nil); err == nil {
			t.Error("expected error when a draft collection fails")
		}
	})
}

func TestMagicImportCreateCmd(t *testing.T) {
	var writes []string
	newCmdTestClient(t, magicImportHandler(&writes))
	setFlag(t, magicImportCreateCmd, "text", "Soccer Tuesday 5pm")
	setFlag(t, magicImportCreateCmd, flagCategoryID, "c1,c2")

	captureStdout(func() {
		if err := magicImportCreateCmd.RunE(magicImportCreateCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	if len(writes) != 1 {
		t.Fatalf("writes = %v", writes)
	}
	for _, want := range []string{"POST /frames/test-frame/auto_creation_intents", `"engine":"event_importer"`, `"draft_first":true`, `"category_ids":["c1","c2"]`, `"created_via":"app_form"`} {
		if !strings.Contains(writes[0], want) {
			t.Errorf("request missing %s: %s", want, writes[0])
		}
	}
}

func TestMagicImportCreateCmd_Validation(t *testing.T) {
	newCmdTestClient(t, noAPICallHandler(t))
	if err := magicImportCreateCmd.RunE(magicImportCreateCmd, nil); err == nil || !strings.Contains(err.Error(), "--text or --url") {
		t.Errorf("expected --text/--url error, got %v", err)
	}
}

func TestMagicImportCreateCmd_DryRun(t *testing.T) {
	newCmdTestClient(t, noAPICallHandler(t))
	setFlag(t, magicImportCreateCmd, "text", "x")
	setDryRun(t)
	out := captureStdout(func() {
		if err := magicImportCreateCmd.RunE(magicImportCreateCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	if !strings.Contains(out, "Dry run") {
		t.Errorf("expected dry-run output, got %q", out)
	}
}

func TestMagicImportApproveCmd(t *testing.T) {
	tests := []struct {
		name      string
		flags     map[string]string
		dryRun    bool
		wantWrite string
		wantOut   string
		wantErr   string
	}{
		{
			name:      "all pending events",
			flags:     map[string]string{flagImportID: "7", subType: "events"},
			wantWrite: `POST /frames/test-frame/auto_creation_intents/7/created_events/bulk_approve {"ids":["e1"]}`,
		},
		{
			name:      "all pending recipes",
			flags:     map[string]string{flagImportID: "7", subType: "recipes"},
			wantWrite: `POST /frames/test-frame/auto_creation_intents/7/created_recipes/bulk_approve {"ids":["r1"]}`,
		},
		{
			name:      "all pending list items",
			flags:     map[string]string{flagImportID: "7", subType: "list-items"},
			wantWrite: `POST /frames/test-frame/auto_creation_intents/7/created_list_items/bulk_approve {"ids":["li1"]}`,
		},
		{
			name:    "missing meals collection",
			flags:   map[string]string{flagImportID: "7", subType: "meals"},
			wantErr: "listing drafts",
		},
		{
			name:      "explicit ids",
			flags:     map[string]string{flagImportID: "7", subType: "meals", "ids": "m1,m2"},
			wantWrite: `POST /frames/test-frame/auto_creation_intents/7/created_meals/bulk_approve {"ids":["m1","m2"]}`,
		},
		{
			name:    "dry run resolves drafts without approving",
			flags:   map[string]string{flagImportID: "7", subType: "events"},
			dryRun:  true,
			wantOut: "Dry run: would approve 1 events in magic import 7: e1",
		},
		{
			name:    "bad type",
			flags:   map[string]string{flagImportID: "7", subType: "photos"},
			wantErr: "--type",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var writes []string
			newCmdTestClient(t, magicImportHandler(&writes))
			for k, v := range tc.flags {
				setFlag(t, magicImportApproveCmd, k, v)
			}
			if tc.dryRun {
				setDryRun(t)
			}
			var err error
			out := captureStdout(func() { err = magicImportApproveCmd.RunE(magicImportApproveCmd, nil) })
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("err = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tc.wantWrite == "" && len(writes) != 0 {
				t.Errorf("expected no writes, got %v", writes)
			}
			if tc.wantWrite != "" && (len(writes) != 1 || writes[0] != tc.wantWrite) {
				t.Errorf("writes = %v, want [%s]", writes, tc.wantWrite)
			}
			if !strings.Contains(out, tc.wantOut) {
				t.Errorf("output %q missing %q", out, tc.wantOut)
			}
		})
	}
}

func TestMagicImportApproveCmd_DryRunWithIDs(t *testing.T) {
	newCmdTestClient(t, noAPICallHandler(t))
	setFlag(t, magicImportApproveCmd, flagImportID, "7")
	setFlag(t, magicImportApproveCmd, subType, "events")
	setFlag(t, magicImportApproveCmd, "ids", "e1")
	setDryRun(t)
	captureStdout(func() {
		if err := magicImportApproveCmd.RunE(magicImportApproveCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
}

func TestMagicImportUndoCmd(t *testing.T) {
	var writes []string
	newCmdTestClient(t, magicImportHandler(&writes))
	setFlag(t, magicImportUndoCmd, flagImportID, "7")
	setFlag(t, magicImportUndoCmd, "yes", "true")

	captureStdout(func() {
		if err := magicImportUndoCmd.RunE(magicImportUndoCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	if len(writes) != 1 || writes[0] != "POST /frames/test-frame/auto_creation_intents/7/undo" {
		t.Errorf("writes = %v", writes)
	}
}

func TestMagicImportUndoCmd_DryRun(t *testing.T) {
	newCmdTestClient(t, noAPICallHandler(t))
	setFlag(t, magicImportUndoCmd, flagImportID, "7")
	setDryRun(t)
	out := captureStdout(func() {
		if err := magicImportUndoCmd.RunE(magicImportUndoCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	if !strings.Contains(out, "undo magic import 7") {
		t.Errorf("unexpected output %q", out)
	}
}

func TestMagicImportApproveCmd_NoPending(t *testing.T) {
	var writes []string
	newCmdTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/created_recipes") {
			fmt.Fprint(w, `{"data":[{"id":"r1","attributes":{"summary":"Tacos","status":"approved"}}]}`)
			return
		}
		magicImportHandler(&writes)(w, r)
	})
	setFlag(t, magicImportApproveCmd, flagImportID, "7")
	setFlag(t, magicImportApproveCmd, subType, "recipes")
	out := captureStdout(func() {
		if err := magicImportApproveCmd.RunE(magicImportApproveCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	if !strings.Contains(out, "No pending recipes drafts") || len(writes) != 0 {
		t.Errorf("out = %q, writes = %v", out, writes)
	}
}
