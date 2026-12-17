package lib

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const testIntentJSON = `{"id":"2117524","type":"auto_creation_intent","attributes":{"created_via":"email_attachment","created_at":"2025-03-02T22:03:26.306Z","label":null,"engine":"event_importer","status":"approved","external_result_url":null,"result":[{"title":"No School - Spring Break","end_date":"03-31","start_date":"03-31"},{"title":"Field Trip"}],"related_import_ids":[7,"8"],"attachment_count":0,"attachment_put_url":"https://s3.example/presigned?sig=secret"},"relationships":{"list":{"data":{"id":"55","type":"list"}}}}`

func TestListMagicImports(t *testing.T) {
	client := newMessageTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/frames/frame1/auto_creation_intents" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		fmt.Fprint(w, `{"data":[`+testIntentJSON+`]}`)
	})

	got, err := client.ListMagicImports(context.Background(), "frame1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d imports, want 1", len(got))
	}
	m := got[0]
	if m.ID != "2117524" || m.Engine != "event_importer" || m.Status != "approved" || m.CreatedVia != "email_attachment" {
		t.Errorf("unexpected import: %+v", m)
	}
	if m.ListID != "55" || m.Label != "" || m.ExternalResultURL != "" {
		t.Errorf("ListID/Label/ExternalResultURL = %q/%q/%q", m.ListID, m.Label, m.ExternalResultURL)
	}
	if strings.Join(m.RelatedImportIDs, ",") != "7,8" {
		t.Errorf("RelatedImportIDs = %v", m.RelatedImportIDs)
	}
	if n, ok := m.ItemCount(); n != 2 || !ok {
		t.Errorf("ItemCount = %d, %t, want 2, true", n, ok)
	}
	b, _ := json.Marshal(m)
	if strings.Contains(string(b), "presigned") {
		t.Errorf("attachment_put_url leaked into JSON: %s", b)
	}
	if m.AttachmentPutURL == "" {
		t.Error("AttachmentPutURL should still be available to library callers")
	}
}

func TestMagicImportItemCount(t *testing.T) {
	tests := []struct {
		result string
		want   int
		wantOK bool
	}{
		{`[{"a":1},{"b":2},{"c":3}]`, 3, true},
		{`{"new_recipes":[{"title":"x"},{"title":"y"}],"sittings":[{}],"note":"x"}`, 3, true},
		{``, 0, false},
		{`"Event created successfully!\n\nEvent [ID 1]: Trip"`, 0, false},
	}
	for _, tc := range tests {
		m := MagicImport{Result: json.RawMessage(tc.result)}
		if got, ok := m.ItemCount(); got != tc.want || ok != tc.wantOK {
			t.Errorf("ItemCount(%s) = %d, %t, want %d, %t", tc.result, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestGetMagicImport(t *testing.T) {
	client := newMessageTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/frames/frame1/auto_creation_intents/2117524" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		fmt.Fprint(w, `{"data":`+testIntentJSON+`}`)
	})
	m, err := client.GetMagicImport(context.Background(), "frame1", "2117524")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m.ID != "2117524" {
		t.Errorf("ID = %q", m.ID)
	}
}

func TestGetMagicImport_NotFound(t *testing.T) {
	client := newMessageTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	if _, err := client.GetMagicImport(context.Background(), "frame1", "x"); !IsNotFound(err) {
		t.Errorf("expected NotFound error, got %v", err)
	}
}

func TestCreateMagicImport(t *testing.T) {
	var body map[string]any
	client := newMessageTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/frames/frame1/auto_creation_intents" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		body = decodeBody(t, r)
		fmt.Fprint(w, `{"data":`+testIntentJSON+`}`)
	})

	_, err := client.CreateMagicImport(context.Background(), "frame1", MagicImportData{
		Text: "Soccer Tuesday 5pm", CategoryIDs: []string{"c1"}, ContentURL: "https://menu.example", DraftFirst: true,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := map[string]any{
		"engine": DefaultMagicImportEngine, "text": "Soccer Tuesday 5pm", "created_via": DefaultMagicImportCreatedVia,
		"content_url": "https://menu.example", "draft_first": true,
	}
	for k, v := range want {
		if body[k] != v {
			t.Errorf("body[%s] = %v, want %v", k, body[k], v)
		}
	}
	if ids, _ := body["category_ids"].([]any); len(ids) != 1 || ids[0] != "c1" {
		t.Errorf("category_ids = %v", body["category_ids"])
	}
	if _, ok := body["list_id"]; ok {
		t.Error("list_id should be omitted when empty")
	}
}

func TestCreateMagicImport_NeedsInput(t *testing.T) {
	client := newMessageTestClient(t, func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s", r.URL.Path)
	})
	if _, err := client.CreateMagicImport(context.Background(), "frame1", MagicImportData{}); err == nil {
		t.Error("expected error for empty text and URL")
	}
}

func TestListMagicImportItems(t *testing.T) {
	client := newMessageTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/frames/frame1/auto_creation_intents/7/created_items" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		fmt.Fprint(w, `{"data":[{"id":"1331095895","type":"auto_created_item","attributes":{"class_name":"CalendarEvent","label":"Spring Break","sub_label":"2025-03-12","parent_id":null,"destroyed":false}},{"id":2,"type":"auto_created_item","attributes":{"class_name":"MealRecipe","label":"Tacos","parent_id":9,"destroyed":true}}]}`)
	})
	items, err := client.ListMagicImportItems(context.Background(), "frame1", "7")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("got %d items", len(items))
	}
	a, b := items[0], items[1]
	if a.ID != "1331095895" || a.Type != "auto_created_item" || a.ClassName != "CalendarEvent" || a.Title != "Spring Break" || a.SubLabel != "2025-03-12" || a.ParentID != "" || a.Destroyed {
		t.Errorf("unexpected first item: %+v", a)
	}
	if b.ID != "2" || b.ParentID != "9" || !b.Destroyed || b.ClassName != "MealRecipe" {
		t.Errorf("unexpected second item: %+v", b)
	}
}

const testDraftEventsJSON = `{"data":[` +
	`{"id":"15904452178","type":"calendar_event","attributes":{"summary":"Dentist","status":"pending_draft_approval","all_day":false,"timezone":"America/Chicago","starts_at":"2026-12-30T15:00:00.000-06:00","ends_at":"2026-12-30T16:00:00.000-06:00","source":"magic_import"},"relationships":{"categories":{"data":[{"id":"c1","type":"category"}]}}},` +
	`{"id":"15904452179","type":"calendar_event","attributes":{"summary":"Done","status":"approved"},"relationships":{"categories":{"data":[]}}}` +
	`],"included":[]}`

func TestListMagicImportDraftEvents(t *testing.T) {
	client := newMessageTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/frames/f/auto_creation_intents/7/created_events" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		q := r.URL.Query()
		if q.Get("include") != "categories" || q.Get("timezone") != "America/Chicago" {
			t.Errorf("unexpected query %s", r.URL.RawQuery)
		}
		fmt.Fprint(w, testDraftEventsJSON)
	})
	events, err := client.ListMagicImportDraftEvents(context.Background(), "f", "7", "America/Chicago")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("got %d events", len(events))
	}
	e := events[0]
	if e.ID != "15904452178" || e.Title != "Dentist" || e.Status != MagicImportDraftEventStatus || e.Source != "magic_import" || e.CategoryID != "c1" {
		t.Errorf("unexpected event: %+v", e)
	}
}

func TestListMagicImportDraftRecipesAndMeals(t *testing.T) {
	client := newMessageTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/frames/f/auto_creation_intents/7/created_recipes":
			if r.URL.Query().Get("include") != "meal_category" {
				t.Errorf("recipes include = %q", r.URL.Query().Get("include"))
			}
			fmt.Fprint(w, `{"data":[{"id":"r1","type":"meal_recipe","attributes":{"summary":"Tacos","status":"pending_draft_approval"},"relationships":{"meal_category":{"data":{"id":"mc1"}}}}]}`)
		case "/api/frames/f/auto_creation_intents/7/created_meals":
			if r.URL.Query().Get("include") != sittingIncludes {
				t.Errorf("meals include = %q", r.URL.Query().Get("include"))
			}
			fmt.Fprint(w, `{"data":[{"id":"s1","type":"meal_sitting","attributes":{"summary":"Taco night","instances":["2026-12-20"]},"relationships":{"meal_recipe":{"data":{"id":"r1"}},"profiles":{"data":[{"id":"c1"}]}}}]}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	})
	ctx := context.Background()
	recipes, err := client.ListMagicImportDraftRecipes(ctx, "f", "7")
	if err != nil || len(recipes) != 1 || recipes[0].Title != "Tacos" || recipes[0].Status != "pending_draft_approval" || recipes[0].MealCategoryID != "mc1" {
		t.Errorf("recipes = %+v, err = %v", recipes, err)
	}
	meals, err := client.ListMagicImportDraftMeals(ctx, "f", "7")
	if err != nil || len(meals) != 1 || meals[0].Summary != "Taco night" || meals[0].Date != "2026-12-20" || meals[0].RecipeID != "r1" {
		t.Errorf("meals = %+v, err = %v", meals, err)
	}
}

func TestMagicImportPendingDraftIDs(t *testing.T) {
	client := newMessageTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/created_events"):
			fmt.Fprint(w, testDraftEventsJSON)
		case strings.HasSuffix(r.URL.Path, "/created_recipes"):
			fmt.Fprint(w, `{"data":[{"id":"r1","attributes":{"status":"pending_draft_approval"}},{"id":"r2","attributes":{"status":"approved"}},{"id":"r3","attributes":{}}]}`)
		case strings.HasSuffix(r.URL.Path, "/created_meals"):
			fmt.Fprint(w, `{"data":[{"id":"s1","attributes":{"summary":"x"}}]}`)
		case strings.HasSuffix(r.URL.Path, "/created_list_items"):
			fmt.Fprint(w, `{"data":[{"id":"li1","type":"list_item","attributes":{"label":"Milk","status":"draft"}},{"id":"li2","type":"list_item","attributes":{"label":"Eggs","status":"completed"}},{"id":"li3","type":"list_item","attributes":{"label":"Gone","destroyed":true}}]}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	})
	tests := map[MagicImportDraftKind]string{
		MagicImportEvents:    "15904452178",
		MagicImportRecipes:   "r1,r3",
		MagicImportMeals:     "s1",
		MagicImportListItems: "li1",
	}
	for kind, want := range tests {
		ids, err := client.MagicImportPendingDraftIDs(context.Background(), "f", "7", kind, "")
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", kind, err)
		}
		if got := strings.Join(ids, ","); got != want {
			t.Errorf("%s: ids = %s, want %s", kind, got, want)
		}
	}
	if _, err := client.MagicImportPendingDraftIDs(context.Background(), "f", "7", "bogus", ""); err == nil {
		t.Error("expected error for unknown kind")
	}
}

func TestListMagicImportDraftCollections(t *testing.T) {
	var paths []string
	client := newMessageTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		fmt.Fprint(w, `{"data":[{"id":"1","type":"list_item","attributes":{"label":"Milk"}}]}`)
	})
	ctx := context.Background()
	lists, err := client.ListMagicImportDraftLists(ctx, "f", "7")
	if err != nil || len(lists) != 1 {
		t.Fatalf("lists=%v err=%v", lists, err)
	}
	items, err := client.ListMagicImportDraftListItems(ctx, "f", "7")
	if err != nil || len(items) != 1 || items[0].Title != "Milk" {
		t.Fatalf("items=%v err=%v", items, err)
	}
	want := "/api/frames/f/auto_creation_intents/7/created_lists,/api/frames/f/auto_creation_intents/7/created_list_items"
	if strings.Join(paths, ",") != want {
		t.Errorf("paths = %v", paths)
	}
}

func TestApproveMagicImportItems(t *testing.T) {
	for kind, collection := range map[MagicImportDraftKind]string{
		MagicImportEvents: "created_events", MagicImportRecipes: "created_recipes",
		MagicImportMeals: "created_meals", MagicImportListItems: "created_list_items",
	} {
		t.Run(string(kind), func(t *testing.T) {
			var body map[string]any
			client := newMessageTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				want := "/api/frames/f/auto_creation_intents/7/" + collection + "/bulk_approve"
				if r.Method != http.MethodPost || r.URL.Path != want {
					t.Errorf("got %s %s, want POST %s", r.Method, r.URL.Path, want)
				}
				body = decodeBody(t, r)
				w.WriteHeader(http.StatusNoContent)
			})
			if err := client.ApproveMagicImportItems(context.Background(), "f", "7", kind, []string{"a", "b"}); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if ids, _ := body["ids"].([]any); len(ids) != 2 || ids[0] != "a" {
				t.Errorf("ids = %v", body["ids"])
			}
		})
	}
}

func TestApproveMagicImportItems_Invalid(t *testing.T) {
	client := newMessageTestClient(t, func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("unexpected request %s", r.URL.Path)
	})
	ctx := context.Background()
	if err := client.ApproveMagicImportItems(ctx, "f", "7", "bogus", []string{"a"}); err == nil {
		t.Error("expected error for unknown kind")
	}
	if err := client.ApproveMagicImportItems(ctx, "f", "7", MagicImportEvents, nil); err == nil {
		t.Error("expected error for no IDs")
	}
}

func TestUndoMagicImport(t *testing.T) {
	client := newMessageTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/frames/f/auto_creation_intents/7/undo" {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		fmt.Fprint(w, `{"data":`+testIntentJSON+`}`)
	})
	if err := client.UndoMagicImport(context.Background(), "f", "7"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
