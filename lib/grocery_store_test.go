package lib

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// Captured live from GET /frames/{id}/grocery/stores (2026-12-17).
const groceryStoresJSON = `{"data":[{"id":"3520","type":"grocery_store","attributes":{"retailer":"walmart","name":"Secaucus Supercenter #3520","address":"400 Park Pl","city":"Secaucus","state":"NJ","postal_code":"07094","distance":3.53,"distance_unit":"mi"}},{"id":"2124","type":"grocery_store","attributes":{"retailer":"walmart","name":"North Bergen Supercenter","address":"2100 88th St","city":"North Bergen","state":"NJ","postal_code":"07047","distance":4.1,"distance_unit":"mi"}}]}`

func groceryTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	client, err := NewClientWithToken("u", "t", WithBaseURL(srv.URL+"/api"))
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestListGroceryStores(t *testing.T) {
	client := groceryTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/frames/f1/grocery/stores" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		if q := r.URL.Query(); q.Get("retailer") != "walmart" || q.Get("household_postal_code") != "10001" {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(groceryStoresJSON))
	})

	stores, err := client.ListGroceryStores(context.Background(), "f1", RetailerWalmart, "10001")
	if err != nil {
		t.Fatalf("ListGroceryStores: %v", err)
	}
	if len(stores) != 2 {
		t.Fatalf("got %d stores, want 2", len(stores))
	}
	want := GroceryStore{ID: "3520", Retailer: "walmart", Name: "Secaucus Supercenter #3520", Address: "400 Park Pl", City: "Secaucus", State: "NJ", PostalCode: "07094", Distance: 3.53, DistanceUnit: "mi"}
	if stores[0] != want {
		t.Errorf("stores[0] = %+v, want %+v", stores[0], want)
	}
}

func TestGetGroceryStorePreference_Missing(t *testing.T) {
	client := groceryTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/frames/f1/grocery/store_preference" || r.URL.Query().Get("retailer") != "walmart" {
			t.Errorf("unexpected request %s %s?%s", r.Method, r.URL.Path, r.URL.RawQuery)
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"errors":["No store preference"],"code":"store_preference_missing"}`))
	})

	pref, err := client.GetGroceryStorePreference(context.Background(), "f1", RetailerWalmart)
	if err != nil {
		t.Fatalf("expected no error for a missing preference, got %v", err)
	}
	if pref != nil {
		t.Errorf("expected nil preference, got %+v", pref)
	}
}

func TestGetGroceryStorePreference_ServerError(t *testing.T) {
	client := groceryTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	if _, err := client.GetGroceryStorePreference(context.Background(), "f1", RetailerWalmart); err == nil {
		t.Fatal("expected error on 500")
	}
}

// Shape captured live (2026-12-17).
const groceryStorePrefJSON = `{"data":{"id":"8707","type":"grocery_store_preference","attributes":{"retailer":"walmart","household_postal_code":"55901","store_id":"1971","name":"Rochester Supercenter","address":"25 25th St SE","city":"Rochester","state":"MN","postal_code":"55904"}}}`

func TestGetGroceryStorePreference(t *testing.T) {
	client := groceryTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(groceryStorePrefJSON))
	})
	pref, err := client.GetGroceryStorePreference(context.Background(), "f1", RetailerWalmart)
	if err != nil {
		t.Fatalf("GetGroceryStorePreference: %v", err)
	}
	want := GroceryStorePreference{ID: "8707", Retailer: "walmart", HouseholdPostalCode: "55901", StoreID: "1971", Name: "Rochester Supercenter", Address: "25 25th St SE", City: "Rochester", State: "MN", PostalCode: "55904"}
	if *pref != want {
		t.Errorf("got %+v, want %+v", *pref, want)
	}
}

func TestSetGroceryStorePreference(t *testing.T) {
	var body map[string]any
	client := groceryTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/api/frames/f1/grocery/store_preference" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(groceryStorePrefJSON))
	})

	pref, err := client.SetGroceryStorePreference(context.Background(), "f1", GroceryStorePreferenceData{Retailer: "walmart", HouseholdPostalCode: "55901", StoreID: "1971"})
	if err != nil {
		t.Fatalf("SetGroceryStorePreference: %v", err)
	}
	if body["retailer"] != "walmart" || body["household_postal_code"] != "55901" || body["store_id"] != "1971" {
		t.Errorf("PUT body = %v", body)
	}
	if pref.StoreID != "1971" || pref.Name != "Rochester Supercenter" {
		t.Errorf("preference = %+v", pref)
	}
}

func TestSetGroceryStorePreference_RequiresStore(t *testing.T) {
	client, _ := NewClientWithToken("u", "t", WithBaseURL("http://127.0.0.1:0/api"))
	if _, err := client.SetGroceryStorePreference(context.Background(), "f1", GroceryStorePreferenceData{Retailer: "walmart"}); err == nil {
		t.Fatal("expected error without a store ID")
	}
}

// Shape from the web app (useGroceryOrderItems): milk and a second milk entry
// pick the same product, eggs has a quantity of 2, saffron is unmatched.
const groceryItemMatchesJSON = `{"store":{"store_id":"1971","name":"Rochester Supercenter","address":"25 25th St SE"},"matches":[` +
	`{"list_item_id":"li1","label":"Milk","product":{"id":"10450114","name":"Great Value Whole Milk","brand":"Great Value","image_url":"https://i5.walmartimages.com/milk.jpg","price_cents":398,"currency":"USD","size":1,"size_unit_name":"gal","quantity":1,"unit_of_order":"each","common":true},"alternatives":[{"id":"2","name":"Other Milk","brand":null,"image_url":null,"price_cents":null,"currency":"USD","size":null,"size_unit_name":null,"quantity":1,"unit_of_order":null,"common":null}]},` +
	`{"list_item_id":"li2","label":"Eggs","product":{"id":"145051970","name":"Eggs 12ct","brand":null,"image_url":null,"price_cents":250,"currency":"USD","size":12,"size_unit_name":"ct","quantity":2,"unit_of_order":"each","common":false},"alternatives":[]},` +
	`{"list_item_id":"li3","label":"more milk","product":{"id":"10450114","name":"Great Value Whole Milk","brand":"Great Value","image_url":null,"price_cents":398,"currency":"USD","size":1,"size_unit_name":"gal","quantity":1,"unit_of_order":"each","common":true},"alternatives":[]},` +
	`{"list_item_id":"li4","label":"Saffron","product":null,"alternatives":[]}]}`

func TestMatchGroceryItems(t *testing.T) {
	var body map[string]any
	client := groceryTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/frames/f1/grocery/item_matches" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		_, _ = w.Write([]byte(groceryItemMatchesJSON))
	})

	m, err := client.MatchGroceryItems(context.Background(), "f1", RetailerWalmart, "2005019")
	if err != nil {
		t.Fatalf("MatchGroceryItems: %v", err)
	}
	// The app sends list_id as a number.
	if body["retailer"] != "walmart" || body["list_id"] != float64(2005019) {
		t.Errorf("POST body = %v", body)
	}
	if m.Store.StoreID != "1971" || m.Store.Name != "Rochester Supercenter" {
		t.Errorf("store = %+v", m.Store)
	}
	if len(m.Matches) != 4 || len(m.Matched()) != 3 || len(m.Unmatched()) != 1 || m.Unmatched()[0].Label != "Saffron" {
		t.Fatalf("matches = %+v", m.Matches)
	}
	milk := m.Matches[0]
	if p := milk.Product; p.Name != "Great Value Whole Milk" || p.Brand != "Great Value" || p.PriceCents == nil || *p.PriceCents != 398 || p.Size == nil || *p.Size != 1 || p.SizeUnitName != "gal" || p.Common == nil || !*p.Common {
		t.Errorf("milk product = %+v", p)
	}
	if alt := milk.Alternatives; len(alt) != 1 || alt[0].PriceCents != nil || alt[0].Brand != "" {
		t.Errorf("alternatives = %+v", alt)
	}
}

func TestHandoffItems_AggregatesByProduct(t *testing.T) {
	var m GroceryItemMatches
	if err := json.Unmarshal([]byte(groceryItemMatchesJSON), &m); err != nil {
		t.Fatal(err)
	}
	got := m.HandoffItems()
	want := []GroceryHandoffItem{{ProductID: "10450114", Quantity: 2}, {ProductID: "145051970", Quantity: 2}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("HandoffItems = %+v, want %+v", got, want)
	}
}

func TestHandoffItems_DefaultQuantity(t *testing.T) {
	m := GroceryItemMatches{Matches: []GroceryItemMatch{{Product: &GroceryProduct{ID: "p1"}}, {Product: nil}}}
	got := m.HandoffItems()
	if len(got) != 1 || got[0] != (GroceryHandoffItem{ProductID: "p1", Quantity: 1}) {
		t.Errorf("HandoffItems = %+v", got)
	}
	if empty := (&GroceryItemMatches{}).HandoffItems(); empty == nil || len(empty) != 0 {
		t.Errorf("expected empty non-nil slice, got %#v", empty)
	}
}

func TestMatchGroceryItems_StorePreferenceMissing(t *testing.T) {
	// Verified live: item_matches without a saved store preference.
	client := groceryTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"errors":["No store preference"],"code":"store_preference_missing"}`))
	})
	_, err := client.MatchGroceryItems(context.Background(), "f1", RetailerWalmart, "2005019")
	if !IsStorePreferenceMissing(err) || !IsValidation(err) {
		t.Errorf("expected a store_preference_missing validation error, got %v", err)
	}
}

func TestCreateGroceryHandoff(t *testing.T) {
	var body string
	client := groceryTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/frames/f1/grocery/handoffs" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		body = string(b)
		_, _ = w.Write([]byte(`{"url":"https://www.walmart.com/sc/cart/handoff?x=1"}`))
	})

	h, err := client.CreateGroceryHandoff(context.Background(), "f1", GroceryHandoffData{
		Retailer: "walmart", StoreID: "1971",
		Items: []GroceryHandoffItem{{ProductID: "10450114", Quantity: 2}},
	})
	if err != nil {
		t.Fatalf("CreateGroceryHandoff: %v", err)
	}
	if h.URL != "https://www.walmart.com/sc/cart/handoff?x=1" {
		t.Errorf("URL = %q", h.URL)
	}
	if want := `{"retailer":"walmart","store_id":"1971","items":[{"product_id":"10450114","quantity":2}]}`; body != want {
		t.Errorf("POST body = %s, want %s", body, want)
	}
}

func TestCreateGroceryHandoff_ItemsInvalid(t *testing.T) {
	// Seen live when items were not {product_id, quantity}.
	client := groceryTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"errors":["Product can't be blank","Quantity is not a number"],"code":"items_invalid"}`))
	})
	_, err := client.CreateGroceryHandoff(context.Background(), "f1", GroceryHandoffData{Retailer: "walmart"})
	if APIErrorCode(err) != GroceryErrItemsInvalid {
		t.Errorf("code = %q, err = %v", APIErrorCode(err), err)
	}
}
