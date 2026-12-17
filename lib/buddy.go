package lib

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

func (c *Client) buddyURL(frameID, categoryID, resource string) string {
	return fmt.Sprintf("%s/frames/%s/categories/%s/%s", c.effectiveURL(), pathSeg(frameID), pathSeg(categoryID), resource)
}

// GetBuddyCharacter retrieves the Buddy character of a profile (category).
// It works whether or not the frame has a Buddy device.
func (c *Client) GetBuddyCharacter(ctx context.Context, frameID, categoryID string) (*BuddyCharacter, error) {
	req, err := newRequest(ctx, "GET", c.buddyURL(frameID, categoryID, "buddy_character"))
	if err != nil {
		return nil, fmt.Errorf("failed to create get buddy character request: %w", err)
	}
	var resp buddyCharacterResponse
	if err := c.get(req, &resp); err != nil {
		return nil, fmt.Errorf("failed to get buddy character: %w", err)
	}
	return &resp.Data.Attributes, nil
}

// ValidateBuddyCharacterUpdate checks the kind and color of an update against
// the values the API accepts. Accessory keys are not checked: they come from
// ListBuddyAccessories.
func ValidateBuddyCharacterUpdate(update BuddyCharacterUpdate) error {
	if update.IsEmpty() {
		return fmt.Errorf("no buddy character settings to update")
	}
	if update.Kind != nil && !slices.Contains(BuddyCharacterKinds(), *update.Kind) {
		return fmt.Errorf("invalid buddy kind %q: must be one of %s", *update.Kind, strings.Join(BuddyCharacterKinds(), ", "))
	}
	if update.Color != nil && !slices.Contains(BuddyCharacterColors(), *update.Color) {
		return fmt.Errorf("invalid buddy color %q: must be one of %s", *update.Color, strings.Join(BuddyCharacterColors(), ", "))
	}
	return nil
}

// UpdateBuddyCharacter changes a profile's Buddy character and returns it as
// stored afterwards. Only the non-nil fields of update are sent.
func (c *Client) UpdateBuddyCharacter(ctx context.Context, frameID, categoryID string, update BuddyCharacterUpdate) (*BuddyCharacter, error) {
	if err := ValidateBuddyCharacterUpdate(update); err != nil {
		return nil, err
	}
	req, err := newRequestWithBody(ctx, "PUT", c.buddyURL(frameID, categoryID, "buddy_character"), update)
	if err != nil {
		return nil, fmt.Errorf("failed to create update buddy character request: %w", err)
	}
	var resp buddyCharacterResponse
	if err := c.put(req, &resp); err != nil {
		return nil, fmt.Errorf("failed to update buddy character: %w", err)
	}
	return &resp.Data.Attributes, nil
}

// ListBuddyAccessories retrieves a profile's Buddy accessory shop (every
// accessory with whether it is unlocked) and the profile's star balance.
func (c *Client) ListBuddyAccessories(ctx context.Context, frameID, categoryID string) (*BuddyAccessories, error) {
	req, err := newRequest(ctx, "GET", c.buddyURL(frameID, categoryID, "buddy_accessories"))
	if err != nil {
		return nil, fmt.Errorf("failed to create list buddy accessories request: %w", err)
	}
	var resp buddyAccessoriesResponse
	if err := c.get(req, &resp); err != nil {
		return nil, fmt.Errorf("failed to list buddy accessories: %w", err)
	}
	out := &BuddyAccessories{
		Accessories:         make([]BuddyAccessory, len(resp.Data)),
		AccessoryPointValue: resp.Meta.AccessoryPointValue,
		RewardPoints:        resp.Meta.RewardPoints,
	}
	for i, e := range resp.Data {
		a := e.Attributes
		a.ID = e.ID
		out.Accessories[i] = a
	}
	return out, nil
}

// UnlockBuddyAccessory unlocks an accessory for a profile's Buddy. This
// spends the profile's stars. It returns the profile's star balance
// afterwards.
func (c *Client) UnlockBuddyAccessory(ctx context.Context, frameID, categoryID string, accessoryID int) (*BuddyRewardPoints, error) {
	body := map[string]int{"buddy_accessory_id": accessoryID}
	req, err := newRequestWithBody(ctx, "POST", c.buddyURL(frameID, categoryID, "buddy_accessory_unlocks"), body)
	if err != nil {
		return nil, fmt.Errorf("failed to create unlock buddy accessory request: %w", err)
	}
	var resp buddyAccessoryUnlockResponse
	if err := c.post(req, &resp); err != nil {
		return nil, fmt.Errorf("failed to unlock buddy accessory: %w", err)
	}
	return &resp.Meta.RewardPoints, nil
}
