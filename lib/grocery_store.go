package lib

import (
	"context"
	"fmt"
	"strconv"
)

// This file covers the retailer grocery flow the Skylight app uses for
// Walmart (beta): find a store, save it as the household's preference, match
// a grocery list against that store's catalog, then hand the matched
// products to the retailer's cart. Instacart ordering uses OrderGroceryList.

// keyRetailer is the retailer query parameter and body field.
const keyRetailer = "retailer"

// Error codes of the grocery endpoints, returned in the error body as
// {"errors":[...],"code":"..."}. Read them with APIErrorCode.
const (
	GroceryErrItemsInvalid           = "items_invalid"
	GroceryErrListEmpty              = "list_empty"
	GroceryErrPostalCodeInvalid      = "postal_code_invalid"
	GroceryErrProviderError          = "provider_error"
	GroceryErrRetailerInvalid        = "retailer_invalid"
	GroceryErrStoreMismatch          = "store_mismatch"
	GroceryErrStoreNotFound          = "store_not_found"
	GroceryErrStorePreferenceMissing = "store_preference_missing"
)

// IsStorePreferenceMissing reports whether err is the API saying the
// household has no saved store for the retailer (code
// store_preference_missing), as MatchGroceryItems returns without one.
func IsStorePreferenceMissing(err error) bool {
	return APIErrorCode(err) == GroceryErrStorePreferenceMissing
}

func (c *Client) groceryURL(frameID, path string) string {
	return fmt.Sprintf("%s/frames/%s/grocery/%s", c.effectiveURL(), pathSeg(frameID), path)
}

// ListGroceryStores returns the retailer's stores near postalCode, nearest
// first as ordered by the API.
func (c *Client) ListGroceryStores(ctx context.Context, frameID, retailer, postalCode string) ([]GroceryStore, error) {
	req, err := newRequest(ctx, "GET", c.groceryURL(frameID, "stores"))
	if err != nil {
		return nil, fmt.Errorf("failed to create list grocery stores request: %w", err)
	}
	addQueryParams(req, map[string]string{keyRetailer: retailer, "household_postal_code": postalCode})

	var resp groceryStoresAPIResponse
	if err := c.get(req, &resp); err != nil {
		return nil, fmt.Errorf("failed to list grocery stores: %w", err)
	}

	stores := make([]GroceryStore, len(resp.Data))
	for i := range resp.Data {
		stores[i] = resp.Data[i].toGroceryStore()
	}
	return stores, nil
}

// GetGroceryStorePreference returns the household's saved store for
// retailer, or nil (and no error) when none is saved: the API answers 404
// "store_preference_missing" in that case.
func (c *Client) GetGroceryStorePreference(ctx context.Context, frameID, retailer string) (*GroceryStorePreference, error) {
	req, err := newRequest(ctx, "GET", c.groceryURL(frameID, "store_preference"))
	if err != nil {
		return nil, fmt.Errorf("failed to create get grocery store preference request: %w", err)
	}
	addQueryParams(req, map[string]string{keyRetailer: retailer})

	var resp groceryStorePreferenceAPIResponse
	if err := c.get(req, &resp); err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get grocery store preference: %w", err)
	}
	return resp.toPreference(), nil
}

// SetGroceryStorePreference saves data.StoreID as the household's store for
// data.Retailer and returns the preference as stored.
func (c *Client) SetGroceryStorePreference(ctx context.Context, frameID string, data GroceryStorePreferenceData) (*GroceryStorePreference, error) {
	if data.Retailer == "" || data.StoreID == "" {
		return nil, fmt.Errorf("retailer and store ID are required")
	}
	req, err := newRequestWithBody(ctx, "PUT", c.groceryURL(frameID, "store_preference"), data)
	if err != nil {
		return nil, fmt.Errorf("failed to create set grocery store preference request: %w", err)
	}

	var resp groceryStorePreferenceAPIResponse
	if err := c.put(req, &resp); err != nil {
		return nil, fmt.Errorf("failed to set grocery store preference: %w", err)
	}
	return resp.toPreference(), nil
}

// MatchGroceryItems matches the items of grocery list listID against the
// catalog of the household's saved store for retailer. Without a saved store
// the API answers 422 with code store_preference_missing (see
// IsStorePreferenceMissing); an empty list gives list_empty. The Skylight
// app allows this call up to 20 seconds.
func (c *Client) MatchGroceryItems(ctx context.Context, frameID, retailer, listID string) (*GroceryItemMatches, error) {
	body := map[string]any{keyRetailer: retailer, "list_id": numericOrString(listID)}
	req, err := newRequestWithBody(ctx, "POST", c.groceryURL(frameID, "item_matches"), body)
	if err != nil {
		return nil, fmt.Errorf("failed to create grocery item matches request: %w", err)
	}

	var resp GroceryItemMatches
	if err := c.post(req, &resp); err != nil {
		return nil, fmt.Errorf("failed to match grocery items: %w", err)
	}
	return &resp, nil
}

// CreateGroceryHandoff puts products in the retailer's cart and returns the
// handoff, whose URL opens that cart. Build data.Items with
// GroceryItemMatches.HandoffItems and set data.StoreID to the matches'
// Store.StoreID.
func (c *Client) CreateGroceryHandoff(ctx context.Context, frameID string, data GroceryHandoffData) (*GroceryHandoff, error) {
	if data.Items == nil {
		data.Items = []GroceryHandoffItem{}
	}
	req, err := newRequestWithBody(ctx, "POST", c.groceryURL(frameID, "handoffs"), data)
	if err != nil {
		return nil, fmt.Errorf("failed to create grocery handoff request: %w", err)
	}

	var resp GroceryHandoff
	if err := c.post(req, &resp); err != nil {
		return nil, fmt.Errorf("failed to create grocery handoff: %w", err)
	}
	return &resp, nil
}

// numericOrString sends a numeric ID as a JSON number (as the app does) and
// anything else as a string.
func numericOrString(id string) any {
	if n, err := strconv.ParseInt(id, 10, 64); err == nil {
		return n
	}
	return id
}
