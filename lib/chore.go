package lib

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	ChoreStatusComplete = "complete"
	ChoreStatusPending  = "pending"
	ChoreStatusSkipped  = "skipped"

	choreStatusPending = ChoreStatusPending
	paramTrue          = "true"
	applyToAll         = "all"
	queryKeyApplyTo    = "apply_to"

	// ApplyToProfilesAll and ApplyToProfilesOne scope an update or delete of a
	// linked (multi-profile) chore.
	ApplyToProfilesAll      = "all"
	ApplyToProfilesOne      = "one"
	queryKeyApplyToProfiles = "apply_to_profiles"
)

var errBothAssignees = errors.New("set either AssigneeID or CategoryIDs, not both")

func validateApplyToProfiles(v string) error {
	if v != "" && v != ApplyToProfilesAll && v != ApplyToProfilesOne {
		return fmt.Errorf("invalid apply_to_profiles %q: must be all or one", v)
	}
	return nil
}

// choreIDRe matches composite chore IDs like "18731133-2026-04-28" or "70190003-2026-04-28-0600".
// The trailing HHMM group is present for routine (time-of-day) occurrences.
var choreIDRe = regexp.MustCompile(`^(\d+)-(\d{4}-\d{2}-\d{2})(?:-(\d{4}))?`)

// parseChoreID splits a composite chore ID into its base numeric ID, instance date,
// and optional instance time in HH:MM format (e.g. "06:00"). The ID encodes time
// as HHMM (e.g. "0600"); we convert to HH:MM because that is what the completions
// endpoint requires. For plain numeric IDs, all but baseID are empty.
func parseChoreID(choreID string) (baseID, instanceDate, instanceTime string) {
	if m := choreIDRe.FindStringSubmatch(choreID); m != nil {
		hhmm := m[3]
		if len(hhmm) == 4 {
			hhmm = hhmm[:2] + ":" + hhmm[2:]
		}
		return m[1], m[2], hhmm
	}
	return choreID, "", ""
}

// setCompletion calls the chore completions endpoint with the given data.
// It fills in InstanceDate and InstanceTime from the choreID before sending.
// When the ID has a date but no time (e.g. "70190003-2026-04-28"), the
// occurrence is looked up so a routine still gets its slot; the API rejects a
// routine completion without one with 422 "instance_time can't be blank".
func (c *Client) setCompletion(ctx context.Context, frameID, choreID string, data ChoreCompletionData) error {
	baseID, instanceDate, instanceTime := parseChoreID(choreID)
	if instanceDate != "" && instanceTime == "" {
		instanceTime = c.routineInstanceTime(ctx, frameID, choreID)
	}
	data.InstanceDate = instanceDate
	data.InstanceTime = instanceTime
	req, err := newRequestWithBody(ctx, "PUT",
		fmt.Sprintf("%s/frames/%s/chores/%s/completions", c.effectiveURL(), pathSeg(frameID), pathSeg(baseID)), data)
	if err != nil {
		return fmt.Errorf("failed to create completion request: %w", err)
	}
	var result choreAPISingleResponse
	return c.put(req, &result)
}

// routineInstanceTime returns the HH:MM slot of the routine occurrence named
// by choreID, read from the listed occurrence's ID or its BYHOUR rule. It
// returns "" for plain chores. A lookup error also returns "": a plain chore
// completes fine without a time, and for a routine the API's own 422 is the
// more useful error.
func (c *Client) routineInstanceTime(ctx context.Context, frameID, choreID string) string {
	ch, err := c.GetChore(ctx, frameID, choreID)
	if err != nil {
		return ""
	}
	if _, _, t := parseChoreID(ch.ID); t != "" {
		return t
	}
	if hour, ok := routineByHour[timeOfDayFromRecurrence(ch.RecurrenceSet)]; ok {
		return fmt.Sprintf("%02d:00", hour)
	}
	return ""
}

func (opts ChoreListOptions) queryParams() map[string]string {
	params := map[string]string{}
	if opts.Date != "" {
		params["date"] = opts.Date
	}
	if opts.Status != "" {
		params["status"] = opts.Status
	}
	if opts.AssigneeID != "" {
		params["assignee_id"] = opts.AssigneeID
	}
	if opts.IncludeLate {
		params["include_late"] = paramTrue
	}
	if opts.UpForGrabs {
		params["include_up_for_grabs"] = paramTrue
		params["filter"] = "linked_to_profile"
	}
	if opts.Search != "" {
		params["q"] = opts.Search
	}

	// The Skylight API rejects any chore query without an explicit date window
	// (422 "after can't be blank" / "before can't be blank"), so default one in.
	// Up-for-grabs queries always get a full week-ahead window with any caller-
	// supplied bounds winning. Otherwise explicit bounds are sent as-is — a lone
	// bound passes through untouched so the API's own validation error names the
	// missing side. With no bounds at all: Date becomes a same-day window and
	// everything else falls back to the current calendar month.
	switch {
	case opts.UpForGrabs:
		now := time.Now()
		if opts.After != "" {
			params["after"] = opts.After
		} else {
			params["after"] = now.Format(DateFormat)
		}
		if opts.Before != "" {
			params["before"] = opts.Before
		} else {
			params["before"] = now.AddDate(0, 0, 7).Format(DateFormat)
		}
	case opts.After != "" || opts.Before != "":
		if opts.After != "" {
			params["after"] = opts.After
		}
		if opts.Before != "" {
			params["before"] = opts.Before
		}
	case opts.Date != "":
		params["after"], params["before"] = opts.Date, opts.Date
	default:
		now := time.Now()
		start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		params["after"], params["before"] = start.Format(DateFormat), start.AddDate(0, 1, -1).Format(DateFormat)
	}
	return params
}

// ListChores retrieves chores for a frame with optional filters.
func (c *Client) ListChores(ctx context.Context, frameID string, opts ChoreListOptions) ([]Chore, error) {
	req, err := newRequest(ctx, "GET", fmt.Sprintf("%s/frames/%s/chores", c.effectiveURL(), pathSeg(frameID)))
	if err != nil {
		return nil, fmt.Errorf("failed to create list chores request: %w", err)
	}

	if params := opts.queryParams(); len(params) > 0 {
		addQueryParams(req, params)
	}

	var apiResp choreAPIResponse
	if err := c.get(req, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to list chores: %w", err)
	}

	searchLower := strings.ToLower(opts.Search)
	trackers := apiResp.habitTrackers()
	chores := make([]Chore, 0, len(apiResp.Data))
	for i := range apiResp.Data {
		c := apiResp.Data[i].toChore()
		c.Habit = trackers[apiResp.Data[i].habitTrackerID()]
		if opts.Status != "" && c.Status != opts.Status {
			continue
		}
		if opts.UpForGrabs && !c.UpForGrabs {
			continue
		}
		if searchLower != "" && !strings.Contains(strings.ToLower(c.Title), searchLower) && !strings.Contains(strings.ToLower(c.Description), searchLower) {
			continue
		}
		chores = append(chores, c)
	}

	return chores, nil
}

// CreateChore creates a new chore on a frame. POST /chores ignores frequency, interval and
// recurrence_days, so a chore with Frequency, RecurrenceDays or RecurrenceSet goes through
// create_multiple with an RRULE instead.
//
// A chore with more than one CategoryIDs entry is a linked task: it goes through
// create_multiple, which links the per-profile copies only on API version
// 2026-08-05 or later (the default). Use CreateLinkedChore to get every copy back.
func (c *Client) CreateChore(ctx context.Context, frameID string, chore ChoreData) (*Chore, error) {
	if err := ValidateStartTime(chore.StartTime); err != nil {
		return nil, err
	}
	if len(chore.CategoryIDs) > 1 {
		chores, err := c.CreateLinkedChore(ctx, frameID, chore)
		if err != nil {
			return nil, err
		}
		return &chores[0], nil
	}
	if isRecurring(chore) {
		if chore.AssigneeID != "" {
			chore.CategoryIDs = []string{chore.AssigneeID}
		}
		chores, err := c.createMultiple(ctx, frameID, chore, "chore")
		if err != nil {
			return nil, err
		}
		return &chores[0], nil
	}
	if chore.Interval != 0 || chore.EndDate != "" {
		return nil, errRuleRequired
	}

	req, err := newRequestWithBody(ctx, "POST", fmt.Sprintf("%s/frames/%s/chores", c.effectiveURL(), pathSeg(frameID)), chore)
	if err != nil {
		return nil, fmt.Errorf("failed to create chore request: %w", err)
	}

	var apiResp choreAPISingleResponse
	if err := c.post(req, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to create chore: %w", err)
	}

	result := apiResp.Data.toChore()
	return &result, nil
}

// CreateLinkedChore creates one chore linked across the profiles in
// chore.CategoryIDs (two or more) and returns every created copy. Each returned
// chore carries the shared LinkedTaskGroupID when the API links them.
func (c *Client) CreateLinkedChore(ctx context.Context, frameID string, chore ChoreData) ([]Chore, error) {
	if len(chore.CategoryIDs) < 2 {
		return nil, errors.New("a linked chore needs at least two category IDs")
	}
	if chore.AssigneeID != "" {
		return nil, errBothAssignees
	}
	if err := ValidateStartTime(chore.StartTime); err != nil {
		return nil, err
	}
	return c.createMultiple(ctx, frameID, chore, "linked chore")
}

// CreateUpForGrabsChore creates a shared chore that anyone can claim, using the
// create_multiple endpoint which accepts up_for_grabs without a category_id.
func (c *Client) CreateUpForGrabsChore(ctx context.Context, frameID string, chore ChoreData) (*Chore, error) {
	if err := ValidateStartTime(chore.StartTime); err != nil {
		return nil, err
	}
	chore.UpForGrabs = true
	chores, err := c.createMultiple(ctx, frameID, chore, "up-for-grabs chore")
	if err != nil {
		return nil, err
	}
	return &chores[0], nil
}

// ValidateStartTime checks a chore due time is "HH:MM" (24-hour, 00:00-23:59).
// An empty value is valid and means "not set". The API accepts junk silently
// ("5pm" becomes 17:00, "25:00" clears the time), so it is checked client-side.
func ValidateStartTime(v string) error {
	if v == "" {
		return nil
	}
	if !isClockTime(v) {
		return fmt.Errorf("invalid due time %q: use HH:MM (24-hour, 00:00-23:59)", v)
	}
	return nil
}

// isClockTime reports whether v is a 24-hour HH:MM time.
func isClockTime(v string) bool {
	_, err := time.Parse("15:04", v)
	return err == nil && len(v) == 5
}

var errRuleRequired = errors.New("interval and end date require a frequency or recurrence days: the API replaces the whole rule")

func isRecurring(chore ChoreData) bool {
	return chore.Frequency != "" || len(chore.RecurrenceDays) > 0 || len(chore.RecurrenceSet) > 0
}

// withRule fills RecurrenceSet (and RecurringUntil from EndDate) for a recurring chore.
func withRule(chore ChoreData) (ChoreData, error) {
	if !isRecurring(chore) {
		if chore.Interval != 0 || chore.EndDate != "" {
			return chore, errRuleRequired
		}
		return chore, nil
	}
	if len(chore.RecurrenceSet) > 0 {
		return chore, nil
	}
	rrule, err := choreRRule(chore)
	if err != nil {
		return chore, err
	}
	chore.RecurrenceSet = []string{rrule}
	chore.RecurringUntil = chore.EndDate
	chore.EndDate = ""
	return chore, nil
}

func (c *Client) createMultiple(ctx context.Context, frameID string, chore ChoreData, kind string) ([]Chore, error) {
	chore, err := withRule(chore)
	if err != nil {
		return nil, err
	}

	req, err := newRequestWithBody(ctx, "POST", fmt.Sprintf("%s/frames/%s/chores/create_multiple", c.effectiveURL(), pathSeg(frameID)), chore)
	if err != nil {
		return nil, fmt.Errorf("failed to create %s request: %w", kind, err)
	}

	var apiResp choreAPIResponse
	if err := c.post(req, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to create %s: %w", kind, err)
	}
	if len(apiResp.Data) == 0 {
		return nil, fmt.Errorf("no chore returned from create_multiple")
	}

	result := make([]Chore, len(apiResp.Data))
	for i := range apiResp.Data {
		result[i] = apiResp.Data[i].toChore()
	}
	return result, nil
}

const (
	freqDaily   = "daily"
	freqWeekly  = "weekly"
	freqMonthly = "monthly"
)

var rruleDays = map[string]string{
	"sun": "SU",
	"mon": "MO",
	"tue": "TU",
	"wed": "WE",
	"thu": "TH",
	"fri": "FR",
	"sat": "SA",
}

// rruleByDay maps day names (sun..sat, any case) to RRULE BYDAY codes,
// dropping duplicates and keeping the input order.
func rruleByDay(names []string) ([]string, error) {
	var days []string
	for _, d := range names {
		day, ok := rruleDays[strings.ToLower(strings.TrimSpace(d))]
		if !ok {
			return nil, fmt.Errorf("invalid recurrence day %q: use sun, mon, tue, wed, thu, fri, sat", d)
		}
		if !slices.Contains(days, day) {
			days = append(days, day)
		}
	}
	return days, nil
}

// choreRRule builds the rule in the form the Skylight app writes, e.g.
// RRULE:FREQ=WEEKLY;INTERVAL=1;WKST=SU;BYDAY=MO,WE. Days without a frequency imply weekly.
func choreRRule(chore ChoreData) (string, error) {
	freq := strings.ToLower(chore.Frequency)
	if freq == "" {
		freq = freqWeekly
	}
	if freq != freqDaily && freq != freqWeekly && freq != freqMonthly {
		return "", fmt.Errorf("invalid frequency %q: must be daily, weekly, or monthly", chore.Frequency)
	}
	if len(chore.RecurrenceDays) > 0 && freq != freqWeekly {
		return "", fmt.Errorf("recurrence days only apply to weekly chores, not %s", freq)
	}
	if chore.Interval < 0 {
		return "", fmt.Errorf("invalid interval %d: must be 1 or more", chore.Interval)
	}
	rule := fmt.Sprintf("RRULE:FREQ=%s;INTERVAL=%d;WKST=SU", strings.ToUpper(freq), max(chore.Interval, 1))
	days, err := rruleByDay(chore.RecurrenceDays)
	if err != nil {
		return "", err
	}
	if len(days) > 0 {
		rule += ";BYDAY=" + strings.Join(days, ",")
	}
	return rule, nil
}

// GetChore retrieves a single chore by ID. The Skylight API has no dedicated
// single-item GET endpoint; this fetches the day's chore list and matches by
// ID. For composite instance IDs like "12345-2026-04-28" the embedded date is
// used as the query window; plain numeric IDs default to today.
func (c *Client) GetChore(ctx context.Context, frameID, choreID string) (*Chore, error) {
	baseID, instanceDate, _ := parseChoreID(choreID)
	date := instanceDate
	if date == "" {
		date = time.Now().Format(DateFormat)
	}

	req, err := newRequest(ctx, "GET", fmt.Sprintf("%s/frames/%s/chores", c.effectiveURL(), pathSeg(frameID)))
	if err != nil {
		return nil, fmt.Errorf("failed to create get chore request: %w", err)
	}
	addQueryParams(req, map[string]string{
		"after":        date,
		"before":       date,
		"include_late": paramTrue,
	})

	var apiResp choreAPIResponse
	if err := c.get(req, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to get chore: %w", err)
	}

	for i := range apiResp.Data {
		id := apiResp.Data[i].ID
		entryBase, _, _ := parseChoreID(id)
		if id == choreID || entryBase == baseID {
			result := apiResp.Data[i].toChore()
			return &result, nil
		}
	}
	return nil, &NotFoundError{Resource: "chore", ID: choreID}
}

// UpdateChore updates an existing chore. Composite instance IDs are normalized
// to their base ID before the request. PUT ignores frequency, interval and recurrence_days
// too, so a recurrence change is sent as a replacement RRULE, which replaces the whole schedule.
//
// For a linked chore set ApplyToProfiles ("all" or "one"), together with After and Before
// (the instance date, which the API requires). With "all", send the full CategoryIDs list:
// adding an ID links another profile, dropping one deletes that profile's copy.
func (c *Client) UpdateChore(ctx context.Context, frameID, choreID string, chore ChoreData) (*Chore, error) {
	if err := ValidateStartTime(chore.StartTime); err != nil {
		return nil, err
	}
	if err := validateApplyToProfiles(chore.ApplyToProfiles); err != nil {
		return nil, err
	}
	chore, err := withRule(chore)
	if err != nil {
		return nil, err
	}
	baseID, _, _ := parseChoreID(choreID)
	req, err := newRequestWithBody(ctx, "PUT", fmt.Sprintf("%s/frames/%s/chores/%s", c.effectiveURL(), pathSeg(frameID), pathSeg(baseID)), chore)
	if err != nil {
		return nil, fmt.Errorf("failed to create update chore request: %w", err)
	}

	var apiResp choreAPISingleResponse
	if err := c.put(req, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to update chore: %w", err)
	}

	result := apiResp.Data.toChore()
	return &result, nil
}

// SkipChore skips a single instance of a recurring chore. Pass deferUntil as
// a YYYY-MM-DD date to reschedule the instance, or "" to skip without deferring.
func (c *Client) SkipChore(ctx context.Context, frameID, choreID, deferUntil string) error {
	return c.setCompletion(ctx, frameID, choreID, ChoreCompletionData{Status: ChoreStatusSkipped, DeferUntil: deferUntil})
}

// CompleteChore marks a chore instance as completed via the completions endpoint.
func (c *Client) CompleteChore(ctx context.Context, frameID, choreID string) error {
	return c.setCompletion(ctx, frameID, choreID, ChoreCompletionData{Status: ChoreStatusComplete})
}

// ClaimChore assigns an up-for-grabs chore to the given assignee.
func (c *Client) ClaimChore(ctx context.Context, frameID, choreID, assigneeID string) (*Chore, error) {
	return c.UpdateChore(ctx, frameID, choreID, ChoreData{AssigneeID: assigneeID})
}

// DeleteChore deletes a one-time (non-recurring) chore. The Skylight API
// rejects apply_to for one-time chores, so it is not sent.
func (c *Client) DeleteChore(ctx context.Context, frameID, choreID string) error {
	return c.deleteChore(ctx, frameID, choreID, "")
}

// DeleteRecurringChore deletes all instances of a recurring chore.
// apply_to=all is required by the Skylight API for recurring chores.
func (c *Client) DeleteRecurringChore(ctx context.Context, frameID, choreID string) error {
	return c.deleteChore(ctx, frameID, choreID, applyToAll)
}

// DeleteLinkedChore deletes a linked chore. applyToProfiles "all" removes it for every
// profile; "one" removes only this profile's copy and leaves the rest linked.
func (c *Client) DeleteLinkedChore(ctx context.Context, frameID, choreID, applyToProfiles string) error {
	if applyToProfiles != ApplyToProfilesAll && applyToProfiles != ApplyToProfilesOne {
		return fmt.Errorf("invalid apply_to_profiles %q: must be all or one", applyToProfiles)
	}
	return c.deleteChoreWith(ctx, frameID, choreID, map[string]string{queryKeyApplyToProfiles: applyToProfiles})
}

func (c *Client) deleteChore(ctx context.Context, frameID, choreID, applyTo string) error {
	var params map[string]string
	if applyTo != "" {
		params = map[string]string{queryKeyApplyTo: applyTo}
	}
	return c.deleteChoreWith(ctx, frameID, choreID, params)
}

func (c *Client) deleteChoreWith(ctx context.Context, frameID, choreID string, params map[string]string) error {
	req, err := newRequest(ctx, "DELETE", fmt.Sprintf("%s/frames/%s/chores/%s", c.effectiveURL(), pathSeg(frameID), pathSeg(choreID)))
	if err != nil {
		return fmt.Errorf("failed to create delete chore request: %w", err)
	}
	if len(params) > 0 {
		addQueryParams(req, params)
	}
	if err := c.doDelete(req); err != nil {
		return fmt.Errorf("failed to delete chore: %w", err)
	}
	return nil
}
