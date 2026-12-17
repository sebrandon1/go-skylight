package lib

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// DefaultMagicImportEngine is the engine CreateMagicImport uses when
// MagicImportData.Engine is empty: it parses text into calendar events.
const DefaultMagicImportEngine = "event_importer"

// DefaultMagicImportCreatedVia is the created_via value the web app sends for
// imports typed into its form.
const DefaultMagicImportCreatedVia = "app_form"

// MagicImportDraftKind names a kind of draft item a Magic Import can create.
type MagicImportDraftKind string

// Draft kinds accepted by ApproveMagicImportItems.
const (
	MagicImportEvents    MagicImportDraftKind = "events"
	MagicImportRecipes   MagicImportDraftKind = "recipes"
	MagicImportMeals     MagicImportDraftKind = "meals"
	MagicImportListItems MagicImportDraftKind = "list-items"
)

// MagicImportDraftKinds lists every MagicImportDraftKind.
var MagicImportDraftKinds = []MagicImportDraftKind{MagicImportEvents, MagicImportRecipes, MagicImportMeals, MagicImportListItems}

// collection returns the API collection for the kind, e.g. "created_events".
func (k MagicImportDraftKind) collection() (string, error) {
	switch k {
	case MagicImportEvents:
		return "created_events", nil
	case MagicImportRecipes:
		return "created_recipes", nil
	case MagicImportMeals:
		return "created_meals", nil
	case MagicImportListItems:
		return "created_list_items", nil
	default:
		return "", fmt.Errorf("unknown draft kind %q", k)
	}
}

// MagicImportDraftEventStatus is the status of a calendar event that a Magic
// Import created as a draft and that has not been approved yet.
const MagicImportDraftEventStatus = "pending_draft_approval"

// isPendingDraftStatus reports whether a draft recipe, meal or list item still
// needs approval. Their draft statuses are not confirmed, so this is lenient:
// no status, or any status mentioning "pending" or "draft", counts.
func isPendingDraftStatus(status string) bool {
	return status == "" || strings.Contains(status, "pending") || strings.Contains(status, "draft")
}

func magicImportsURL(c *Client, frameID string) string {
	return fmt.Sprintf("%s/frames/%s/auto_creation_intents", c.effectiveURL(), pathSeg(frameID))
}

func magicImportURL(c *Client, frameID, importID string) string {
	return magicImportsURL(c, frameID) + "/" + pathSeg(importID)
}

// ListMagicImports returns the frame's Magic Imports (auto creation intents).
func (c *Client) ListMagicImports(ctx context.Context, frameID string) ([]MagicImport, error) {
	req, err := newRequest(ctx, "GET", magicImportsURL(c, frameID))
	if err != nil {
		return nil, fmt.Errorf("failed to create list magic imports request: %w", err)
	}

	var apiResp magicImportAPIResponse
	if err := c.get(req, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to list magic imports: %w", err)
	}

	imports := make([]MagicImport, len(apiResp.Data))
	for i := range apiResp.Data {
		imports[i] = apiResp.Data[i].toMagicImport()
	}
	return imports, nil
}

// GetMagicImport returns one Magic Import.
func (c *Client) GetMagicImport(ctx context.Context, frameID, importID string) (*MagicImport, error) {
	req, err := newRequest(ctx, "GET", magicImportURL(c, frameID, importID))
	if err != nil {
		return nil, fmt.Errorf("failed to create get magic import request: %w", err)
	}

	var apiResp magicImportAPISingleResponse
	if err := c.get(req, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to get magic import: %w", err)
	}

	m := apiResp.Data.toMagicImport()
	return &m, nil
}

// CreateMagicImport starts a Magic Import from text (and optionally a menu or
// page URL). An empty Engine defaults to DefaultMagicImportEngine and an empty
// CreatedVia to DefaultMagicImportCreatedVia. Set DraftFirst to review the
// parsed items before they are added.
func (c *Client) CreateMagicImport(ctx context.Context, frameID string, data MagicImportData) (*MagicImport, error) {
	if data.Text == "" && data.ContentURL == "" {
		return nil, errors.New("magic import needs text or a content URL")
	}
	if data.Engine == "" {
		data.Engine = DefaultMagicImportEngine
	}
	if data.CreatedVia == "" {
		data.CreatedVia = DefaultMagicImportCreatedVia
	}
	req, err := newRequestWithBody(ctx, "POST", magicImportsURL(c, frameID), data)
	if err != nil {
		return nil, fmt.Errorf("failed to create magic import request: %w", err)
	}

	var apiResp magicImportAPISingleResponse
	if err := c.post(req, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to create magic import: %w", err)
	}

	m := apiResp.Data.toMagicImport()
	return &m, nil
}

// ListMagicImportItems returns the items a Magic Import created
// (auto_created_item records). It is empty while the import's items are
// still drafts; use the ListMagicImportDraft* functions for those.
func (c *Client) ListMagicImportItems(ctx context.Context, frameID, importID string) ([]MagicImportItem, error) {
	return c.listMagicImportCollection(ctx, frameID, importID, "created_items")
}

// ListMagicImportDraftLists returns the lists a Magic Import created.
func (c *Client) ListMagicImportDraftLists(ctx context.Context, frameID, importID string) ([]MagicImportItem, error) {
	return c.listMagicImportCollection(ctx, frameID, importID, "created_lists")
}

// ListMagicImportDraftListItems returns the list items a Magic Import created.
func (c *Client) ListMagicImportDraftListItems(ctx context.Context, frameID, importID string) ([]MagicImportItem, error) {
	return c.listMagicImportCollection(ctx, frameID, importID, "created_list_items")
}

// ListMagicImportDraftEvents returns the calendar events a Magic Import
// created. Drafts have Status MagicImportDraftEventStatus. timezone (the
// frame's IANA zone) is optional and sets the zone of the returned times.
func (c *Client) ListMagicImportDraftEvents(ctx context.Context, frameID, importID, timezone string) ([]CalendarEvent, error) {
	params := map[string]string{queryParamInclude: "categories"}
	if timezone != "" {
		params["timezone"] = timezone
	}
	var apiResp calendarAPIResponse
	if err := c.getMagicImportDrafts(ctx, frameID, importID, "created_events", params, &apiResp); err != nil {
		return nil, err
	}
	events := make([]CalendarEvent, len(apiResp.Data))
	for i := range apiResp.Data {
		events[i] = apiResp.Data[i].toCalendarEvent()
	}
	return events, nil
}

// ListMagicImportDraftRecipes returns the recipes a Magic Import created.
func (c *Client) ListMagicImportDraftRecipes(ctx context.Context, frameID, importID string) ([]Recipe, error) {
	var apiResp recipeAPIResponse
	params := map[string]string{queryParamInclude: "meal_category"}
	if err := c.getMagicImportDrafts(ctx, frameID, importID, "created_recipes", params, &apiResp); err != nil {
		return nil, err
	}
	recipes := make([]Recipe, len(apiResp.Data))
	for i := range apiResp.Data {
		recipes[i] = apiResp.Data[i].toRecipe()
	}
	return recipes, nil
}

// ListMagicImportDraftMeals returns the meal sittings a Magic Import created.
func (c *Client) ListMagicImportDraftMeals(ctx context.Context, frameID, importID string) ([]MealSitting, error) {
	var apiResp mealSittingAPIResponse
	params := map[string]string{queryParamInclude: sittingIncludes}
	if err := c.getMagicImportDrafts(ctx, frameID, importID, "created_meals", params, &apiResp); err != nil {
		return nil, err
	}
	sittings := make([]MealSitting, len(apiResp.Data))
	for i := range apiResp.Data {
		sittings[i] = apiResp.Data[i].toMealSitting()
	}
	return sittings, nil
}

// MagicImportPendingDraftIDs returns the IDs of the import's drafts of one
// kind that still need approval: events with Status
// MagicImportDraftEventStatus; recipes, meals and list items with no status
// or a pending/draft status. timezone is passed to ListMagicImportDraftEvents.
func (c *Client) MagicImportPendingDraftIDs(ctx context.Context, frameID, importID string, kind MagicImportDraftKind, timezone string) ([]string, error) {
	switch kind {
	case MagicImportEvents:
		events, err := c.ListMagicImportDraftEvents(ctx, frameID, importID, timezone)
		return filterIDs(events, err, func(e *CalendarEvent) (string, bool) {
			return e.ID, e.Status == MagicImportDraftEventStatus
		})
	case MagicImportRecipes:
		recipes, err := c.ListMagicImportDraftRecipes(ctx, frameID, importID)
		return filterIDs(recipes, err, func(r *Recipe) (string, bool) { return r.ID, isPendingDraftStatus(r.Status) })
	case MagicImportMeals:
		meals, err := c.ListMagicImportDraftMeals(ctx, frameID, importID)
		return filterIDs(meals, err, func(m *MealSitting) (string, bool) { return m.ID, isPendingDraftStatus(m.Status) })
	case MagicImportListItems:
		items, err := c.ListMagicImportDraftListItems(ctx, frameID, importID)
		return filterIDs(items, err, func(it *MagicImportItem) (string, bool) {
			return it.ID, isPendingDraftStatus(it.Status) && !it.Destroyed
		})
	default:
		return nil, fmt.Errorf("unknown draft kind %q", kind)
	}
}

// filterIDs returns the IDs of items for which keep reports true, or err.
func filterIDs[T any](items []T, err error, keep func(*T) (string, bool)) ([]string, error) {
	if err != nil {
		return nil, err
	}
	var ids []string
	for i := range items {
		if id, ok := keep(&items[i]); ok {
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// getMagicImportDrafts GETs one of the import's draft collections into v.
func (c *Client) getMagicImportDrafts(ctx context.Context, frameID, importID, collection string, params map[string]string, v any) error {
	req, err := newRequest(ctx, "GET", magicImportURL(c, frameID, importID)+"/"+collection)
	if err != nil {
		return fmt.Errorf("failed to create %s request: %w", collection, err)
	}
	if len(params) > 0 {
		addQueryParams(req, params)
	}
	if err := c.get(req, v); err != nil {
		return fmt.Errorf("failed to list magic import %s: %w", collection, err)
	}
	return nil
}

func (c *Client) listMagicImportCollection(ctx context.Context, frameID, importID, collection string) ([]MagicImportItem, error) {
	var doc struct {
		Data []rawItem `json:"data"`
	}
	if err := c.getMagicImportDrafts(ctx, frameID, importID, collection, nil, &doc); err != nil {
		return nil, err
	}
	items := make([]MagicImportItem, len(doc.Data))
	for i := range doc.Data {
		items[i] = doc.Data[i].toItem()
	}
	return items, nil
}

// ApproveMagicImportItems approves draft items of one kind, adding them to the
// frame. ids come from the matching draft list (ListMagicImportDraftEvents,
// ...DraftRecipes, ...DraftMeals or ...DraftListItems); see also
// MagicImportPendingDraftIDs.
func (c *Client) ApproveMagicImportItems(ctx context.Context, frameID, importID string, kind MagicImportDraftKind, ids []string) error {
	collection, err := kind.collection()
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return errors.New("no item IDs to approve")
	}
	body := struct {
		IDs []string `json:"ids"`
	}{IDs: ids}
	req, err := newRequestWithBody(ctx, "POST", magicImportURL(c, frameID, importID)+"/"+collection+"/bulk_approve", body)
	if err != nil {
		return fmt.Errorf("failed to create approve request: %w", err)
	}

	if err := c.post(req, nil); err != nil {
		return fmt.Errorf("failed to approve magic import %s: %w", kind, err)
	}
	return nil
}

// UndoMagicImport undoes a Magic Import, discarding its drafts.
func (c *Client) UndoMagicImport(ctx context.Context, frameID, importID string) error {
	req, err := newRequest(ctx, "POST", magicImportURL(c, frameID, importID)+"/undo")
	if err != nil {
		return fmt.Errorf("failed to create undo request: %w", err)
	}

	if err := c.post(req, nil); err != nil {
		return fmt.Errorf("failed to undo magic import: %w", err)
	}
	return nil
}

// rawItem is one JSON-API resource in a created-items, created-lists or
// created-list-items response.
type rawItem struct {
	ID         flexString      `json:"id"`
	Type       string          `json:"type"`
	Attributes json.RawMessage `json:"attributes"`
}

// toItem flattens the resource, lifting the common attributes. created_items
// entries are auto_created_item records whose class_name names the real
// model (e.g. CalendarEvent) and whose label/sub_label describe it.
func (r *rawItem) toItem() MagicImportItem {
	it := MagicImportItem{ID: string(r.ID), Type: r.Type}
	if len(r.Attributes) > 0 && !isJSONNull(r.Attributes) {
		it.Attributes = r.Attributes
	}
	var a struct {
		ClassName string     `json:"class_name"`
		Label     string     `json:"label"`
		Title     string     `json:"title"`
		Summary   string     `json:"summary"`
		Name      string     `json:"name"`
		SubLabel  string     `json:"sub_label"`
		ParentID  flexString `json:"parent_id"`
		Destroyed bool       `json:"destroyed"`
		Status    string     `json:"status"`
	}
	if json.Unmarshal(r.Attributes, &a) != nil {
		return it
	}
	it.ClassName, it.SubLabel, it.ParentID = a.ClassName, a.SubLabel, string(a.ParentID)
	it.Destroyed, it.Status = a.Destroyed, a.Status
	for _, t := range []string{a.Label, a.Title, a.Summary, a.Name} {
		if t != "" {
			it.Title = t
			break
		}
	}
	return it
}
