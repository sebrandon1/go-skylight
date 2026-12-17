package lib

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Shapes captured from the live API (2026-12-17).
const (
	buddyCharacterJSON   = `{"data":{"id":null,"type":"buddy_character","attributes":{"kind":"kirk","color":"sprout","hat_kind":"none","shirt_kind":"none","shoes_kind":"none","pants_kind":"none","accessory_point_value":null,"kind_value":0,"color_value":0,"hat":0,"shirt":0}}}`
	buddyAccessoriesJSON = `{"data":[` +
		`{"id":"1","type":"category_buddy_accessory","attributes":{"kind":"hat","key":"cap","expires_at":null,"starts_on":null,"ends_on":null,"redeemable":false,"image_url":"https://example.com/cap.png","seasonal":false,"unlocked":true}},` +
		`{"id":"7","type":"category_buddy_accessory","attributes":{"kind":"shoes","key":"boots","expires_at":null,"starts_on":"2026-12-01","ends_on":"2026-12-31","redeemable":true,"image_url":"https://example.com/boots.png","seasonal":true,"unlocked":false}}` +
		`],"meta":{"accessory_point_value":5,"reward_points":{"category_id":6751003,"lifetime_points_earned":81,"current_point_balance":7}}}`
)

func newBuddyTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	client, err := NewClientWithToken("u", "t", WithBaseURL(srv.URL+"/api"))
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestGetBuddyCharacter(t *testing.T) {
	client := newBuddyTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/frames/f1/categories/c1/buddy_character" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(buddyCharacterJSON))
	})
	ch, err := client.GetBuddyCharacter(context.Background(), "f1", "c1")
	if err != nil {
		t.Fatalf("GetBuddyCharacter: %v", err)
	}
	want := BuddyCharacter{Kind: "kirk", Color: "sprout", HatKind: "none", ShirtKind: "none", PantsKind: "none", ShoesKind: "none"}
	if *ch != want {
		t.Errorf("decoded %+v, want %+v", *ch, want)
	}
}

func TestUpdateBuddyCharacter_SendsOnlyChangedFields(t *testing.T) {
	var body string
	client := newBuddyTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/api/frames/f1/categories/c1/buddy_character" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		_, _ = w.Write([]byte(strings.Replace(buddyCharacterJSON, `"kind":"kirk"`, `"kind":"robot"`, 1)))
	})
	kind, hat := BuddyKindRobot, "cap"
	ch, err := client.UpdateBuddyCharacter(context.Background(), "f1", "c1", BuddyCharacterUpdate{Kind: &kind, HatKind: &hat})
	if err != nil {
		t.Fatalf("UpdateBuddyCharacter: %v", err)
	}
	if body != `{"kind":"robot","hat_kind":"cap"}` {
		t.Errorf("PUT body = %s", body)
	}
	if ch.Kind != BuddyKindRobot {
		t.Errorf("Kind = %q, want robot", ch.Kind)
	}
}

func TestUpdateBuddyCharacter_Validation(t *testing.T) {
	client := newBuddyTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("no request expected")
	})
	bad, color := "dragon", "clementine"
	tests := []struct {
		name   string
		update BuddyCharacterUpdate
		want   string
	}{
		{"empty", BuddyCharacterUpdate{}, "no buddy character settings"},
		{"kind", BuddyCharacterUpdate{Kind: &bad}, "invalid buddy kind"},
		{"color", BuddyCharacterUpdate{Color: &color}, "invalid buddy color"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := client.UpdateBuddyCharacter(context.Background(), "f1", "c1", tt.update)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want %q", err, tt.want)
			}
		})
	}
}

func TestValidateBuddyCharacterUpdate_AcceptsAllEnums(t *testing.T) {
	for _, k := range BuddyCharacterKinds() {
		if err := ValidateBuddyCharacterUpdate(BuddyCharacterUpdate{Kind: &k}); err != nil {
			t.Errorf("kind %q: %v", k, err)
		}
	}
	for _, c := range BuddyCharacterColors() {
		if err := ValidateBuddyCharacterUpdate(BuddyCharacterUpdate{Color: &c}); err != nil {
			t.Errorf("color %q: %v", c, err)
		}
	}
	freeForm := "anything"
	if err := ValidateBuddyCharacterUpdate(BuddyCharacterUpdate{ShoesKind: &freeForm}); err != nil {
		t.Errorf("accessory keys are free-form: %v", err)
	}
}

func TestListBuddyAccessories(t *testing.T) {
	client := newBuddyTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/frames/f1/categories/c1/buddy_accessories" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		_, _ = w.Write([]byte(buddyAccessoriesJSON))
	})
	got, err := client.ListBuddyAccessories(context.Background(), "f1", "c1")
	if err != nil {
		t.Fatalf("ListBuddyAccessories: %v", err)
	}
	if len(got.Accessories) != 2 {
		t.Fatalf("got %d accessories, want 2", len(got.Accessories))
	}
	cap0, boots := got.Accessories[0], got.Accessories[1]
	if cap0.ID != "1" || cap0.Kind != BuddyAccessoryHat || cap0.Key != "cap" || !cap0.Unlocked || cap0.Seasonal || cap0.ExpiresAt != "" {
		t.Errorf("first accessory = %+v", cap0)
	}
	if boots.ID != "7" || !boots.Seasonal || !boots.Redeemable || boots.Unlocked || boots.StartsOn != "2026-12-01" || boots.EndsOn != "2026-12-31" {
		t.Errorf("second accessory = %+v", boots)
	}
	if got.AccessoryPointValue == nil || *got.AccessoryPointValue != 5 {
		t.Errorf("AccessoryPointValue = %v, want 5", got.AccessoryPointValue)
	}
	want := BuddyRewardPoints{CategoryID: 6751003, LifetimePointsEarned: 81, CurrentPointBalance: 7}
	if got.RewardPoints != want {
		t.Errorf("RewardPoints = %+v, want %+v", got.RewardPoints, want)
	}
}

func TestUnlockBuddyAccessory(t *testing.T) {
	var body string
	client := newBuddyTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/frames/f1/categories/c1/buddy_accessory_unlocks" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		_, _ = w.Write([]byte(`{"meta":{"reward_points":{"category_id":6751003,"lifetime_points_earned":81,"current_point_balance":2}}}`))
	})
	pts, err := client.UnlockBuddyAccessory(context.Background(), "f1", "c1", 7)
	if err != nil {
		t.Fatalf("UnlockBuddyAccessory: %v", err)
	}
	if body != `{"buddy_accessory_id":7}` {
		t.Errorf("POST body = %s", body)
	}
	if pts.CurrentPointBalance != 2 || pts.CategoryID != 6751003 {
		t.Errorf("points = %+v", pts)
	}
}

func TestBuddy_ServerErrors(t *testing.T) {
	client := newBuddyTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "nope", http.StatusNotFound)
	})
	ctx := context.Background()
	if _, err := client.GetBuddyCharacter(ctx, "f1", "c1"); err == nil {
		t.Error("GetBuddyCharacter: expected error on 404")
	}
	kind := BuddyKindTiger
	if _, err := client.UpdateBuddyCharacter(ctx, "f1", "c1", BuddyCharacterUpdate{Kind: &kind}); err == nil {
		t.Error("UpdateBuddyCharacter: expected error on 404")
	}
	if _, err := client.ListBuddyAccessories(ctx, "f1", "c1"); err == nil {
		t.Error("ListBuddyAccessories: expected error on 404")
	}
	if _, err := client.UnlockBuddyAccessory(ctx, "f1", "c1", 1); err == nil {
		t.Error("UnlockBuddyAccessory: expected error on 404")
	}
}
