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

const testWalmartStores = `{"data":[{"id":"3520","type":"grocery_store","attributes":{"retailer":"walmart","name":"Secaucus Supercenter #3520","address":"400 Park Pl","city":"Secaucus","state":"NJ","postal_code":"07094","distance":3.53,"distance_unit":"mi"}}]}`

const testStorePref = `{"data":{"id":"8707","type":"grocery_store_preference","attributes":{"retailer":"walmart","household_postal_code":"10001","store_id":"3520","name":"Secaucus Supercenter #3520","address":"400 Park Pl","city":"Secaucus","state":"NJ","postal_code":"07094"}}}`

// Item matches in the web app's shape: two entries share a product, one is
// unmatched.
const testItemMatches = `{"store":{"store_id":"3520","name":"Secaucus Supercenter #3520","address":"400 Park Pl"},"matches":[` +
	`{"list_item_id":"li1","label":"Milk","product":{"id":"10450114","name":"Great Value Whole Milk","brand":"Great Value","image_url":"https://i5.walmartimages.com/milk.jpg","price_cents":398,"currency":"USD","size":1,"size_unit_name":"gal","quantity":1,"unit_of_order":"each","common":true},"alternatives":[]},` +
	`{"list_item_id":"li2","label":"more milk","product":{"id":"10450114","name":"Great Value Whole Milk","brand":"Great Value","image_url":null,"price_cents":398,"currency":"USD","size":1,"size_unit_name":"gal","quantity":1,"unit_of_order":"each","common":true},"alternatives":[]},` +
	`{"list_item_id":"li3","label":"Saffron","product":null,"alternatives":[]}]}`

// walmartMockHandler serves the grocery store endpoints. hasPref controls
// whether a store preference is saved (without one, item_matches answers
// 422 store_preference_missing as the live API does); requests are recorded
// in *calls ("METHOD path") and the handoff body in *handoff.
func walmartMockHandler(t *testing.T, hasPref bool, calls *[]string, handoff *map[string]any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		*calls = append(*calls, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/grocery/stores"):
			fmt.Fprint(w, testWalmartStores)
		case strings.HasSuffix(r.URL.Path, "/grocery/store_preference") && r.Method == http.MethodPut:
			fmt.Fprint(w, testStorePref)
		case strings.HasSuffix(r.URL.Path, "/grocery/store_preference"):
			if !hasPref {
				w.WriteHeader(http.StatusNotFound)
				fmt.Fprint(w, `{"errors":["No store preference"],"code":"store_preference_missing"}`)
				return
			}
			fmt.Fprint(w, testStorePref)
		case strings.HasSuffix(r.URL.Path, "/grocery/item_matches"):
			if !hasPref {
				w.WriteHeader(http.StatusUnprocessableEntity)
				fmt.Fprint(w, `{"errors":["No store preference"],"code":"store_preference_missing"}`)
				return
			}
			fmt.Fprint(w, testItemMatches)
		case strings.HasSuffix(r.URL.Path, "/grocery/handoffs"):
			b, _ := io.ReadAll(r.Body)
			if err := json.Unmarshal(b, handoff); err != nil {
				t.Errorf("decoding handoff body: %v", err)
			}
			fmt.Fprint(w, `{"url":"https://www.walmart.com/cart/handoff/abc"}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}
}

// setGroceryOrderFlags sets the order flags and restores them afterwards.
func setGroceryOrderFlags(t *testing.T, provider, listID, retailer string, dry bool) {
	t.Helper()
	origP, origL, origR, origD := groceryProvider, groceryListID, groceryRetailer, dryRun
	groceryProvider, groceryListID, groceryRetailer, dryRun = provider, listID, retailer, dry
	t.Cleanup(func() {
		groceryProvider, groceryListID, groceryRetailer, dryRun = origP, origL, origR, origD
	})
}

func setOutputFormat(t *testing.T, format string) {
	t.Helper()
	orig := outputFormat
	outputFormat = format
	t.Cleanup(func() { outputFormat = orig })
}

func TestGroceryStoreCommandsRegistered(t *testing.T) {
	assertCommandRegistered(t, groceryCmd, "stores")
	assertCommandRegistered(t, groceryCmd, "store-preference")
	assertCommandRegistered(t, groceryStorePrefCmd, subSet)
}

func TestGroceryStoresCmd_Table(t *testing.T) {
	var calls []string
	newCmdTestClient(t, walmartMockHandler(t, false, &calls, nil))
	setOutputFormat(t, outputTable)
	orig := groceryPostalCode
	groceryPostalCode = "10001"
	t.Cleanup(func() { groceryPostalCode = orig })

	out := captureStdout(func() {
		if err := groceryStoresCmd.RunE(groceryStoresCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	for _, want := range []string{"3520", "Secaucus Supercenter #3520", "400 Park Pl", "3.53 mi"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in output, got: %s", want, out)
		}
	}
}

func TestGroceryStorePrefCmd_None(t *testing.T) {
	var calls []string
	newCmdTestClient(t, walmartMockHandler(t, false, &calls, nil))

	out := captureStdout(func() {
		if err := groceryStorePrefCmd.RunE(groceryStorePrefCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	if !strings.Contains(out, "No walmart store preference set") {
		t.Errorf("got: %s", out)
	}
}

func TestGroceryStorePrefCmd_Set(t *testing.T) {
	var calls []string
	newCmdTestClient(t, walmartMockHandler(t, true, &calls, nil))
	origP, origS := groceryPostalCode, groceryStoreID
	groceryPostalCode, groceryStoreID = "10001", "3520"
	t.Cleanup(func() { groceryPostalCode, groceryStoreID = origP, origS })

	out := captureStdout(func() {
		if err := groceryStorePrefSetCmd.RunE(groceryStorePrefSetCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	if !strings.Contains(out, `"store_id": "3520"`) {
		t.Errorf("got: %s", out)
	}
	if len(calls) != 1 || !strings.HasPrefix(calls[0], "PUT ") || !strings.HasSuffix(calls[0], "/grocery/store_preference") {
		t.Errorf("calls = %v", calls)
	}
}

func TestGroceryStorePrefCmd_SetDryRun(t *testing.T) {
	newCmdTestClient(t, noAPICallHandler(t))
	origP, origS, origD := groceryPostalCode, groceryStoreID, dryRun
	groceryPostalCode, groceryStoreID, dryRun = "10001", "3520", true
	t.Cleanup(func() { groceryPostalCode, groceryStoreID, dryRun = origP, origS, origD })

	out := captureStdout(func() {
		if err := groceryStorePrefSetCmd.RunE(groceryStorePrefSetCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	if !strings.Contains(out, "Dry run: would save walmart store 3520") {
		t.Errorf("got: %s", out)
	}
}

func TestGroceryOrderCmd_Walmart(t *testing.T) {
	var calls []string
	var handoff map[string]any
	newCmdTestClient(t, walmartMockHandler(t, true, &calls, &handoff))
	setGroceryOrderFlags(t, "walmart", "2005019", "", false)
	setOutputFormat(t, outputTable)

	out := captureStdout(func() {
		if err := groceryOrderCmd.RunE(groceryOrderCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	for _, want := range []string{"Walmart cart URL: https://www.walmart.com/cart/handoff/abc", "Secaucus Supercenter #3520", "Great Value Whole Milk", "Great Value", "$3.98", "  - Saffron"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected %q in output, got: %s", want, out)
		}
	}
	if strings.Contains(out, "walmartimages") {
		t.Errorf("table should not print image URLs: %s", out)
	}
	// The handoff names the matched store and aggregates by product.
	got, _ := json.Marshal(handoff)
	if want := `{"items":[{"product_id":"10450114","quantity":2}],"retailer":"walmart","store_id":"3520"}`; string(got) != want {
		t.Errorf("handoff body = %s, want %s", got, want)
	}
	for _, c := range calls {
		if strings.Contains(c, "store_preference") {
			t.Errorf("item_matches reports the store, no preference read needed: %v", calls)
		}
	}
}

func TestGroceryOrderCmd_WalmartJSON(t *testing.T) {
	var calls []string
	var handoff map[string]any
	newCmdTestClient(t, walmartMockHandler(t, true, &calls, &handoff))
	setGroceryOrderFlags(t, "walmart", "2005019", "", false)
	setOutputFormat(t, outputJSON)

	out := captureStdout(func() {
		if err := groceryOrderCmd.RunE(groceryOrderCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	var result walmartOrderResult
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if result.Store.StoreID != "3520" || result.URL == "" || len(result.Items) != 1 || len(result.Matched) != 2 || len(result.Unmatched) != 1 {
		t.Errorf("result = %+v", result)
	}
}

func TestGroceryOrderCmd_NoStoreIDFlag(t *testing.T) {
	if groceryOrderCmd.Flags().Lookup(flagStoreID) != nil {
		t.Error("grocery order should not take --store-id: item matching always uses the saved store")
	}
}

func TestGroceryOrderCmd_WalmartNoStore(t *testing.T) {
	var calls []string
	newCmdTestClient(t, walmartMockHandler(t, false, &calls, nil))
	setGroceryOrderFlags(t, "walmart", "2005019", "", false)

	err := groceryOrderCmd.RunE(groceryOrderCmd, nil)
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, want := range []string{"skylight grocery stores --retailer walmart --postal-code ZIP", "skylight grocery store-preference set --retailer walmart --postal-code ZIP --store-id ID"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q should contain %q", err, want)
		}
	}
	for _, c := range calls {
		if strings.Contains(c, "handoffs") {
			t.Errorf("should stop before the handoff: %v", calls)
		}
	}
}

func TestGroceryOrderCmd_WalmartAPIErrors(t *testing.T) {
	tests := []struct{ path, body, want string }{
		{"/item_matches", `{"errors":["List is empty"],"code":"list_empty"}`, "grocery list 2005019 has no items to order"},
		{"/handoffs", `{"errors":["Product can't be blank","Quantity is not a number"],"code":"items_invalid"}`, "sending items to Walmart"},
	}
	for _, tt := range tests {
		t.Run(tt.path, func(t *testing.T) {
			newCmdTestClient(t, func(w http.ResponseWriter, r *http.Request) {
				if strings.HasSuffix(r.URL.Path, tt.path) {
					w.WriteHeader(http.StatusUnprocessableEntity)
					fmt.Fprint(w, tt.body)
					return
				}
				fmt.Fprint(w, testItemMatches)
			})
			setGroceryOrderFlags(t, "walmart", "2005019", "", false)
			err := groceryOrderCmd.RunE(groceryOrderCmd, nil)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestGroceryOrderCmd_WalmartNothingMatched(t *testing.T) {
	newCmdTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/handoffs") {
			t.Error("handoff should not be sent when nothing matched")
		}
		fmt.Fprint(w, `{"store":{"store_id":"3520","name":"S","address":"A"},"matches":[{"list_item_id":"li1","label":"Saffron","product":null,"alternatives":[]}]}`)
	})
	setGroceryOrderFlags(t, "walmart", "2005019", "", false)

	err := groceryOrderCmd.RunE(groceryOrderCmd, nil)
	if err == nil || !strings.Contains(err.Error(), "Saffron") {
		t.Fatalf("expected nothing-matched error naming Saffron, got %v", err)
	}
}

func TestGroceryOrderCmd_WalmartDryRun(t *testing.T) {
	newCmdTestClient(t, noAPICallHandler(t))
	setGroceryOrderFlags(t, "walmart", "12345678", "", true)

	out := captureStdout(func() {
		if err := groceryOrderCmd.RunE(groceryOrderCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	if !strings.Contains(out, "Dry run: would match the items of grocery list 12345678") || !strings.Contains(out, "saved Walmart store") {
		t.Errorf("got: %s", out)
	}
}

func TestGroceryOrderCmd_InstacartDryRun(t *testing.T) {
	newCmdTestClient(t, noAPICallHandler(t))
	setGroceryOrderFlags(t, "", "12345678", "costco", true)

	out := captureStdout(func() {
		if err := groceryOrderCmd.RunE(groceryOrderCmd, nil); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
	if !strings.Contains(out, "send grocery list 12345678 to Instacart (retailer costco)") {
		t.Errorf("got: %s", out)
	}
}

func TestGroceryOrderCmd_InvalidCombos(t *testing.T) {
	newCmdTestClient(t, noAPICallHandler(t))

	t.Run("unknown provider", func(t *testing.T) {
		setGroceryOrderFlags(t, "kroger", "1", "", false)
		if err := groceryOrderCmd.RunE(groceryOrderCmd, nil); err == nil || !strings.Contains(err.Error(), "unknown provider") {
			t.Errorf("got %v", err)
		}
	})
	t.Run("retailer with walmart", func(t *testing.T) {
		setGroceryOrderFlags(t, "walmart", "1", "costco", false)
		if err := groceryOrderCmd.RunE(groceryOrderCmd, nil); err == nil || !strings.Contains(err.Error(), "--retailer") {
			t.Errorf("got %v", err)
		}
	})
}

func TestPrintGroceryStorePreferenceTable(t *testing.T) {
	out := captureStdout(func() {
		printGroceryStorePreferenceTable(&lib.GroceryStorePreference{
			Retailer: "walmart", StoreID: "3520", HouseholdPostalCode: "10001",
			Name: "Secaucus Supercenter #3520", Address: "400 Park Pl", City: "Secaucus", State: "NJ", PostalCode: "07094",
		})
	})
	for _, want := range []string{"walmart", "3520", "10001", "Secaucus Supercenter #3520", "400 Park Pl", "Secaucus", "07094"} {
		if !strings.Contains(out, want) {
			t.Errorf("table missing %q:\n%s", want, out)
		}
	}
}

func TestFormatCents(t *testing.T) {
	for cents, want := range map[int]string{398: "$3.98", 5: "$0.05", 1200: "$12.00"} {
		c := cents
		if got := formatCents(&c); got != want {
			t.Errorf("formatCents(%d) = %q, want %q", cents, got, want)
		}
	}
	if got := formatCents(nil); got != "-" {
		t.Errorf("formatCents(nil) = %q", got)
	}
}
