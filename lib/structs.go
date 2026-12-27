package lib

import (
	"encoding/json"
	"strings"
)

// apiRelationshipData is the JSON-API "data" object inside a to-one relationship.
type apiRelationshipData struct {
	ID string `json:"id"`
}

// Session holds the authenticated user credentials extracted from login.
type Session struct {
	UserID   string
	APIToken string
}

// sessionResponse represents the JSON-API response from POST /api/sessions.
type sessionResponse struct {
	Data struct {
		ID         string `json:"id"`
		Attributes struct {
			Token string `json:"token"`
		} `json:"attributes"`
	} `json:"data"`
}

// SessionRequest represents the login request body.
type SessionRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// OAuthTokenResponse holds the OAuth2 token response from Skylight.
type OAuthTokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int    `json:"expires_in"`
	TokenType    string `json:"token_type"`
}

// CalendarEvent represents a calendar event.
type CalendarEvent struct {
	ID          string `json:"id,omitempty"`
	Title       string `json:"summary,omitempty"`
	Description string `json:"description,omitempty"`
	StartAt     string `json:"starts_at,omitempty"`
	EndAt       string `json:"ends_at,omitempty"`
	AllDay      bool   `json:"all_day"`
	Color       string `json:"color,omitempty"`
	// CategoryID is the first entry of CategoryIDs, kept for callers that
	// only handle one profile. Use CategoryIDs for events assigned to
	// several profiles.
	CategoryID string `json:"category_id,omitempty"`
	// CategoryIDs lists every profile (category) the event is assigned to.
	CategoryIDs []string `json:"category_ids,omitempty"`
	EmojiIcon   string   `json:"emoji_icon,omitempty"`
	Location    string   `json:"location,omitempty"`
	// Timezone is the event's own IANA zone, when the API sends one.
	Timezone string `json:"timezone,omitempty"`
	// Status is the event's status, e.g. "approved".
	Status string `json:"status,omitempty"`
	// Kind is the event kind, e.g. CalendarEventKindStandard.
	Kind string `json:"kind,omitempty"`
	// Source is where the event came from: "skylight" for events made on
	// Skylight, "magic_import" for events imported by email, or the
	// provider of a linked source calendar, e.g. "google".
	Source string `json:"source,omitempty"`
	// CalendarID is the linked source calendar the event came from; empty
	// for events made on Skylight.
	CalendarID string `json:"calendar_id,omitempty"`
	// OwnerEmail is the email address of the event's owner.
	OwnerEmail string `json:"owner_email,omitempty"`
	// UID is the event's iCalendar UID.
	UID           string   `json:"uid,omitempty"`
	InvitedEmails []string `json:"invited_emails,omitempty"`
	Recurring     bool     `json:"recurring"`
	// RRule holds the recurrence rule lines of a recurring event.
	RRule []string `json:"rrule,omitempty"`
	// MasterEventID is set on an occurrence of a recurring event and
	// names the event it repeats.
	MasterEventID string `json:"master_event_id,omitempty"`
	// Editable reports whether the current user may change the event.
	Editable bool `json:"editable"`
	// CountdownEnabled is true when the frame shows a countdown to the event.
	CountdownEnabled bool `json:"countdown_enabled"`
	// CreatedAt and UpdatedAt are not sent by the calendar_events endpoints
	// as of API version 2026-10-15, so they are normally empty.
	CreatedAt string `json:"created_at,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

// CalendarEventKindStandard is the kind the Skylight web app sends for
// events it creates, countdowns included.
const CalendarEventKindStandard = "standard"

// CalendarEventTypeCountdown was sent as event_type to create a countdown.
//
// Deprecated: the API answers event_type "countdown" with HTTP 500. Set
// CalendarEventData.CountdownEnabled instead.
const CalendarEventTypeCountdown = "countdown"

// CalendarEventData holds the event fields for create/update requests.
// Field names match the Skylight API JSON field names.
//
// Profiles on update (verified live, API version 2026-10-15): CategoryIDs
// replaces the event's whole set of profiles, and so does CategoryID, which
// leaves just that one profile. Leaving both empty keeps the profiles as
// they are. Set ClearCategories to remove every profile.
//
// The create and update responses carry only one profile. Use
// GetCalendarEvent or ListCalendarEvents to read them all.
type CalendarEventData struct {
	Title       string `json:"summary,omitempty"`
	Description string `json:"description,omitempty"`
	StartAt     string `json:"starts_at,omitempty"`
	EndAt       string `json:"ends_at,omitempty"`
	AllDay      *bool  `json:"all_day,omitempty"`
	Color       string `json:"color,omitempty"`
	// CategoryID assigns a single profile. On update it replaces every
	// profile the event had. Prefer CategoryIDs.
	CategoryID string `json:"category_id,omitempty"`
	EmojiIcon  string `json:"emoji_icon,omitempty"`
	// Kind is the event kind; the web app sends CalendarEventKindStandard.
	Kind string `json:"kind,omitempty"`
	// CategoryIDs assigns the event to profiles, as the web app does. On
	// update it replaces the event's profiles.
	CategoryIDs []string `json:"category_ids,omitempty"`
	// ClearCategories sends category_ids: [] to remove every profile from
	// the event. It overrides CategoryID and CategoryIDs.
	ClearCategories bool `json:"-"`
	// CountdownEnabled turns the frame's countdown for this event on or off.
	// nil leaves it unchanged on update.
	CountdownEnabled *bool  `json:"countdown_enabled,omitempty"`
	Location         string `json:"location,omitempty"`
	// Timezone is the event's IANA zone, e.g. "America/Chicago".
	Timezone string `json:"timezone,omitempty"`
	// RRule makes the event recurring. Each entry is a recurrence line with
	// its "RRULE:" prefix, as CalendarEvent.RRule returns it.
	RRule []string `json:"rrule,omitempty"`
	// ClearRRule sends rrule: [] to stop the event repeating. It overrides
	// RRule.
	ClearRRule bool `json:"-"`
	// Deprecated: the API answers event_type "countdown" with HTTP 500. Use
	// CountdownEnabled.
	EventType string `json:"event_type,omitempty"`
}

// MarshalJSON sends an empty category_ids list when ClearCategories is set,
// and an empty rrule list when ClearRRule is set, which omitempty would
// otherwise drop.
func (d CalendarEventData) MarshalJSON() ([]byte, error) {
	type plain CalendarEventData
	// A nil pointer omits the field; a pointer to an empty list sends [].
	listField := func(values []string, clear bool) *[]string {
		switch {
		case clear:
			return &[]string{}
		case len(values) > 0:
			return &values
		}
		return nil
	}
	categoryIDs := listField(d.CategoryIDs, d.ClearCategories)
	rrule := listField(d.RRule, d.ClearRRule)
	if d.ClearCategories {
		d.CategoryID = ""
	}
	d.CategoryIDs, d.RRule = nil, nil
	return json.Marshal(struct {
		plain
		CategoryIDs *[]string `json:"category_ids,omitempty"`
		RRule       *[]string `json:"rrule,omitempty"`
	}{plain(d), categoryIDs, rrule})
}

// calendarAPIResponse wraps the JSON-API envelope for calendar event list responses.
type calendarAPIResponse struct {
	Data []calendarAPIEntry `json:"data"`
}

// calendarAPISingleResponse wraps the JSON-API envelope for single calendar event responses.
type calendarAPISingleResponse struct {
	Data calendarAPIEntry `json:"data"`
}

// calendarAPIEntry represents a single calendar event in JSON-API format.
type calendarAPIEntry struct {
	ID         string `json:"id"`
	Attributes struct {
		Summary          string   `json:"summary"`
		Description      string   `json:"description"`
		StartsAt         string   `json:"starts_at"`
		EndsAt           string   `json:"ends_at"`
		AllDay           bool     `json:"all_day"`
		Color            string   `json:"color"`
		EmojiIcon        string   `json:"emoji_icon"`
		Location         string   `json:"location"`
		Timezone         string   `json:"timezone"`
		Status           string   `json:"status"`
		Kind             string   `json:"kind"`
		Source           string   `json:"source"`
		CalendarID       string   `json:"calendar_id"`
		OwnerEmail       string   `json:"owner_email"`
		UID              string   `json:"uid"`
		InvitedEmails    []string `json:"invited_emails"`
		Recurring        bool     `json:"recurring"`
		RRule            []string `json:"rrule"`
		MasterEventID    string   `json:"master_event_id"`
		Editable         bool     `json:"editable"`
		CountdownEnabled bool     `json:"countdown_enabled"`
		CreatedAt        string   `json:"created_at"`
		UpdatedAt        string   `json:"updated_at"`
	} `json:"attributes"`
	Relationships struct {
		// With include=categories (what ListCalendarEvents sends, as the
		// web app does) the API answers with a to-many "categories"
		// relationship listing every assigned profile. Without it,
		// responses have been seen to carry a to-one "category" instead;
		// that form is still accepted.
		Category struct {
			Data *apiRelationshipData `json:"data"`
		} `json:"category"`
		Categories struct {
			Data []apiRelationshipData `json:"data"`
		} `json:"categories"`
	} `json:"relationships"`
}

func (e *calendarAPIEntry) toCalendarEvent() CalendarEvent {
	ev := CalendarEvent{
		ID:               e.ID,
		Title:            e.Attributes.Summary,
		Description:      e.Attributes.Description,
		StartAt:          e.Attributes.StartsAt,
		EndAt:            e.Attributes.EndsAt,
		AllDay:           e.Attributes.AllDay,
		Color:            e.Attributes.Color,
		EmojiIcon:        e.Attributes.EmojiIcon,
		Location:         e.Attributes.Location,
		Timezone:         e.Attributes.Timezone,
		Status:           e.Attributes.Status,
		Kind:             e.Attributes.Kind,
		Source:           e.Attributes.Source,
		CalendarID:       e.Attributes.CalendarID,
		OwnerEmail:       e.Attributes.OwnerEmail,
		UID:              e.Attributes.UID,
		InvitedEmails:    e.Attributes.InvitedEmails,
		Recurring:        e.Attributes.Recurring,
		RRule:            e.Attributes.RRule,
		MasterEventID:    e.Attributes.MasterEventID,
		Editable:         e.Attributes.Editable,
		CountdownEnabled: e.Attributes.CountdownEnabled,
		CreatedAt:        e.Attributes.CreatedAt,
		UpdatedAt:        e.Attributes.UpdatedAt,
	}
	if refs := e.Relationships.Categories.Data; len(refs) > 0 {
		ev.CategoryIDs = make([]string, len(refs))
		for i, r := range refs {
			ev.CategoryIDs[i] = r.ID
		}
	} else if d := e.Relationships.Category.Data; d != nil {
		ev.CategoryIDs = []string{d.ID}
	}
	if len(ev.CategoryIDs) > 0 {
		ev.CategoryID = ev.CategoryIDs[0]
	}
	return ev
}

// SourceCalendar represents a source calendar linked to a frame.
type SourceCalendar struct {
	ID       string `json:"id,omitempty"`
	Name     string `json:"label,omitempty"`
	Color    string `json:"color,omitempty"`
	Enabled  bool   `json:"enabled"`
	Provider string `json:"kind,omitempty"`
}

// sourceCalendarAPIResponse wraps the JSON-API envelope for source calendar list responses.
type sourceCalendarAPIResponse struct {
	Data []sourceCalendarAPIEntry `json:"data"`
}

// sourceCalendarAPIEntry represents a single source calendar in JSON-API format.
type sourceCalendarAPIEntry struct {
	ID         string `json:"id"`
	Attributes struct {
		Label   string `json:"label"`
		Kind    string `json:"kind"`
		Enabled bool   `json:"editable"`
	} `json:"attributes"`
}

func (e *sourceCalendarAPIEntry) toSourceCalendar() SourceCalendar {
	return SourceCalendar{
		ID:       e.ID,
		Name:     e.Attributes.Label,
		Provider: e.Attributes.Kind,
		Enabled:  e.Attributes.Enabled,
	}
}

// Chore represents a chore/task (flattened from JSON-API response).
type Chore struct {
	ID              string   `json:"id,omitempty"`
	Title           string   `json:"title,omitempty"`
	Description     string   `json:"description,omitempty"`
	Status          string   `json:"status,omitempty"`
	DueDate         string   `json:"due_date,omitempty"`
	StartTime       string   `json:"start_time,omitempty"`
	EmojiIcon       string   `json:"emoji_icon,omitempty"`
	Points          int      `json:"points,omitempty"`
	Recurring       bool     `json:"recurring"`
	Frequency       string   `json:"frequency,omitempty"`
	Interval        int      `json:"interval,omitempty"`
	RecurrenceDays  []string `json:"recurrence_days,omitempty"`
	EndDate         string   `json:"end_date,omitempty"`
	RecurFrom       string   `json:"recur_from,omitempty"`
	AssigneeID      string   `json:"assignee_id,omitempty"`
	UpForGrabs      bool     `json:"up_for_grabs,omitempty"`
	Routine         bool     `json:"routine,omitempty"`
	RecurrenceSet   []string `json:"recurrence_set,omitempty"`
	TrackHabit      bool     `json:"track_habit,omitempty"`
	RenewalUnit     string   `json:"renewal_unit,omitempty"`
	RenewalInterval int      `json:"renewal_interval,omitempty"`
	// LinkedTaskGroupID is set when the chore is linked across several profiles.
	LinkedTaskGroupID string `json:"linked_task_group_id,omitempty"`

	// Habit holds streak stats from the chore's habit_tracker record. It is
	// only populated by list calls, and only when the chore tracks a habit.
	Habit *HabitTracker `json:"habit,omitempty"`
}

// HabitProgress is a habit's completion progress over a time range, e.g.
// {Type: "week", Total: 2, Possible: 2}. The API returns a list of these.
type HabitProgress struct {
	Type     string `json:"type,omitempty"`
	Total    int    `json:"total"`
	Possible int    `json:"possible"`
}

// HabitTracker holds the streak stats Skylight keeps for a routine with
// track_habit enabled. There is no habit endpoint; the record arrives as an
// included habit_tracker resource on the chores list response.
type HabitTracker struct {
	ID            string          `json:"id,omitempty"`
	CurrentStreak int             `json:"current_streak"`
	LongestStreak int             `json:"longest_streak"`
	Progress      []HabitProgress `json:"time_range_progress,omitempty"`
}

// choreAPIResponse wraps the JSON-API envelope for chore list responses.
type choreAPIResponse struct {
	Data     []choreAPIEntry     `json:"data"`
	Included []includedAPIRecord `json:"included"`
}

// includedAPIRecord is a JSON-API included resource. Attributes stay raw so
// that only habit_tracker records are decoded; other included types (such as
// categories) can never break chore list decoding.
type includedAPIRecord struct {
	ID         string          `json:"id"`
	Type       string          `json:"type"`
	Attributes json.RawMessage `json:"attributes"`
}

type habitTrackerAttributes struct {
	CurrentStreak     int             `json:"current_streak"`
	LongestStreak     int             `json:"longest_streak"`
	TimeRangeProgress []HabitProgress `json:"time_range_progress"`
}

// habitTrackers indexes the response's included habit_tracker records by ID.
func (r *choreAPIResponse) habitTrackers() map[string]*HabitTracker {
	out := make(map[string]*HabitTracker)
	for _, inc := range r.Included {
		if inc.Type != "habit_tracker" {
			continue
		}
		var attrs habitTrackerAttributes
		if err := json.Unmarshal(inc.Attributes, &attrs); err != nil {
			continue
		}
		out[inc.ID] = &HabitTracker{
			ID:            inc.ID,
			CurrentStreak: attrs.CurrentStreak,
			LongestStreak: attrs.LongestStreak,
			Progress:      attrs.TimeRangeProgress,
		}
	}
	return out
}

// habitTrackerID returns the ID of the entry's habit_tracker relationship, or "".
func (e *choreAPIEntry) habitTrackerID() string {
	if d := e.Relationships.HabitTracker.Data; d != nil {
		return d.ID
	}
	return ""
}

type choreAPIAttributes struct {
	Summary         string   `json:"summary"`
	Description     string   `json:"description"`
	Status          string   `json:"status"`
	Start           string   `json:"start"`
	StartTime       string   `json:"start_time"`
	EmojiIcon       string   `json:"emoji_icon"`
	RewardPoints    int      `json:"reward_points"`
	Recurring       bool     `json:"recurring"`
	Frequency       string   `json:"frequency"`
	Interval        int      `json:"interval"`
	RecurrenceDays  []string `json:"recurrence_days"`
	EndDate         string   `json:"end_date"`
	RecurFrom       string   `json:"recur_from"`
	UpForGrabs      bool     `json:"up_for_grabs"`
	Routine         bool     `json:"routine"`
	RecurrenceSet   []string `json:"recurrence_set"`
	RenewalUnit     string   `json:"renewal_unit"`
	RenewalInterval int      `json:"renewal_interval"`
}

// choreAPIEntry represents a single chore in JSON-API format.
type choreAPIEntry struct {
	ID            string             `json:"id"`
	Attributes    choreAPIAttributes `json:"attributes"`
	Relationships struct {
		Category struct {
			Data *apiRelationshipData `json:"data"`
		} `json:"category"`
		HabitTracker struct {
			Data *apiRelationshipData `json:"data"`
		} `json:"habit_tracker"`
		LinkedTaskGroup struct {
			Data *apiRelationshipData `json:"data"`
		} `json:"linked_task_group"`
	} `json:"relationships"`
}

// choreAPISingleResponse wraps the JSON-API envelope for single chore responses.
type choreAPISingleResponse struct {
	Data choreAPIEntry `json:"data"`
}

// toChore converts a JSON-API chore entry to a flat Chore struct.
func (e *choreAPIEntry) toChore() Chore {
	c := Chore{
		ID:              e.ID,
		Title:           e.Attributes.Summary,
		Description:     e.Attributes.Description,
		Status:          e.Attributes.Status,
		DueDate:         e.Attributes.Start,
		StartTime:       e.Attributes.StartTime,
		EmojiIcon:       e.Attributes.EmojiIcon,
		Points:          e.Attributes.RewardPoints,
		Recurring:       e.Attributes.Recurring,
		Frequency:       e.Attributes.Frequency,
		Interval:        e.Attributes.Interval,
		RecurrenceDays:  e.Attributes.RecurrenceDays,
		EndDate:         e.Attributes.EndDate,
		RecurFrom:       e.Attributes.RecurFrom,
		UpForGrabs:      e.Attributes.UpForGrabs,
		Routine:         e.Attributes.Routine,
		RecurrenceSet:   e.Attributes.RecurrenceSet,
		TrackHabit:      e.Relationships.HabitTracker.Data != nil,
		RenewalUnit:     e.Attributes.RenewalUnit,
		RenewalInterval: e.Attributes.RenewalInterval,
	}
	if e.Relationships.Category.Data != nil {
		c.AssigneeID = e.Relationships.Category.Data.ID
	}
	if e.Relationships.LinkedTaskGroup.Data != nil {
		c.LinkedTaskGroupID = e.Relationships.LinkedTaskGroup.Data.ID
	}
	return c
}

// ChoreData holds the chore fields for create/update requests.
// JSON tags match the Skylight API field names.
type ChoreData struct {
	Title           string   `json:"summary,omitempty"`
	Description     string   `json:"description,omitempty"`
	DueDate         string   `json:"start,omitempty"`
	StartTime       string   `json:"start_time,omitempty"`
	EmojiIcon       string   `json:"emoji_icon,omitempty"`
	Points          int      `json:"reward_points,omitempty"`
	Status          string   `json:"status,omitempty"`
	AssigneeID      string   `json:"category_id,omitempty"`
	Recurring       bool     `json:"recurring,omitempty"`
	Frequency       string   `json:"frequency,omitempty"`
	Interval        int      `json:"interval,omitempty"`
	RecurrenceDays  []string `json:"recurrence_days,omitempty"`
	EndDate         string   `json:"end_date,omitempty"`
	RecurFrom       string   `json:"recur_from,omitempty"`
	UpForGrabs      bool     `json:"up_for_grabs,omitempty"`
	CategoryIDs     []string `json:"category_ids,omitempty"`
	RecurrenceSet   []string `json:"recurrence_set,omitempty"`
	RecurringUntil  string   `json:"recurring_until,omitempty"`
	Routine         bool     `json:"routine,omitempty"`
	TrackHabit      bool     `json:"track_habit,omitempty"`
	RenewalUnit     string   `json:"renewal_unit,omitempty"`
	RenewalInterval int      `json:"renewal_interval,omitempty"`
	// ApplyToProfiles scopes an update of a linked chore: "all" edits every
	// linked profile's copy, "one" edits only this chore and detaches it.
	ApplyToProfiles string `json:"apply_to_profiles,omitempty"`
	// After and Before are the date window the API requires with ApplyToProfiles.
	After  string `json:"after,omitempty"`
	Before string `json:"before,omitempty"`
}

// List represents a list (e.g., grocery list, todo list).
type List struct {
	ID            string     `json:"id,omitempty"`
	Title         string     `json:"label,omitempty"`
	Color         string     `json:"color,omitempty"`
	Kind          string     `json:"kind,omitempty"`
	HideFromFrame bool       `json:"hide_from_frame"` // export file key; the API field is hide_on_device
	Items         []ListItem `json:"list_items,omitempty"`
	CreatedAt     string     `json:"created_at,omitempty"`
	UpdatedAt     string     `json:"updated_at,omitempty"`
}

// ListItem represents an item within a list.
type ListItem struct {
	ID        string `json:"id,omitempty"`
	Title     string `json:"label,omitempty"`
	Completed bool   `json:"completed"`
	Status    string `json:"status,omitempty"`
	Position  int    `json:"position,omitempty"`
	Section   string `json:"section,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

// ListData holds the list fields for create/update requests.
type ListData struct {
	Title         string `json:"label,omitempty"`
	Color         string `json:"color,omitempty"`
	Kind          string `json:"kind,omitempty"`
	HideFromFrame *bool  `json:"hide_on_device,omitempty"`
}

// ListItemData holds the list item fields for create/update requests.
// Completed is a pointer so nil means "leave the status unchanged", true means
// completed, and false means pending. This lets --completed=false work
// alongside other flags without being silently dropped.
type ListItemData struct {
	Title     string `json:"label,omitempty"`
	Completed *bool  `json:"-"`
	Position  int    `json:"position,omitempty"`
	Section   string `json:"section,omitempty"`
}

// listItemSendData is the internal struct used when sending list item requests to the API.
type listItemSendData struct {
	Label    string `json:"label,omitempty"`
	Status   string `json:"status,omitempty"`
	Position int    `json:"position,omitempty"`
	Section  string `json:"section,omitempty"`
}

// listAPIResponse wraps the JSON-API envelope for list responses.
type listAPIResponse struct {
	Data     []listAPIEntry     `json:"data"`
	Included []listItemAPIEntry `json:"included"`
}

// listAPISingleResponse wraps the JSON-API envelope for single list responses.
type listAPISingleResponse struct {
	Data     listAPIEntry       `json:"data"`
	Included []listItemAPIEntry `json:"included"`
}

// listAPIEntry represents a single list in JSON-API format.
type listAPIEntry struct {
	ID         string `json:"id"`
	Attributes struct {
		Label         string `json:"label"`
		Color         string `json:"color"`
		Kind          string `json:"kind"`
		HideFromFrame bool   `json:"hide_on_device"`
		CreatedAt     string `json:"created_at"`
		UpdatedAt     string `json:"updated_at"`
	} `json:"attributes"`
}

func (e *listAPIEntry) toList() List {
	return List{
		ID:            e.ID,
		Title:         e.Attributes.Label,
		Color:         e.Attributes.Color,
		Kind:          e.Attributes.Kind,
		HideFromFrame: e.Attributes.HideFromFrame,
		CreatedAt:     e.Attributes.CreatedAt,
		UpdatedAt:     e.Attributes.UpdatedAt,
	}
}

// listItemAPIEntry represents a single list item in JSON-API format.
type listItemAPIEntry struct {
	ID         string `json:"id"`
	Type       string `json:"type"`
	Attributes struct {
		Label     string `json:"label"`
		Status    string `json:"status"`
		Position  int    `json:"position"`
		Section   string `json:"section"`
		CreatedAt string `json:"created_at"`
	} `json:"attributes"`
	Relationships struct {
		List struct {
			Data apiRelationshipData `json:"data"`
		} `json:"list"`
	} `json:"relationships"`
}

// listItemAPISingleResponse wraps the JSON-API envelope for single list item responses.
type listItemAPISingleResponse struct {
	Data listItemAPIEntry `json:"data"`
}

func (e *listItemAPIEntry) toListItem() ListItem {
	return ListItem{
		ID:        e.ID,
		Title:     e.Attributes.Label,
		Status:    e.Attributes.Status,
		Completed: e.Attributes.Status == listItemStatusCompleted,
		Position:  e.Attributes.Position,
		Section:   e.Attributes.Section,
		CreatedAt: e.Attributes.CreatedAt,
	}
}

// TaskBoxItem represents a task box item.
type TaskBoxItem struct {
	ID        string `json:"id,omitempty"`
	Title     string `json:"title,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
}

// TaskBoxItemRequest represents the request body for creating a task box item.
type TaskBoxItemRequest struct {
	TaskBoxItem TaskBoxItemData `json:"task_box_item"`
}

// TaskBoxItemData holds the task box item fields for create requests.
type TaskBoxItemData struct {
	Title string `json:"title,omitempty"`
}

// Reward represents a reward (flattened from JSON-API response).
type Reward struct {
	ID                  string `json:"id,omitempty"`
	Title               string `json:"title,omitempty"`
	Points              int    `json:"points,omitempty"`
	EmojiIcon           string `json:"emoji_icon,omitempty"`
	CategoryID          string `json:"category_id,omitempty"`
	Redeemed            bool   `json:"redeemed"`
	Description         string `json:"description,omitempty"`
	RespawnOnRedemption bool   `json:"respawn_on_redemption"`
}

// rewardAPIResponse wraps the JSON-API envelope for reward list responses.
type rewardAPIResponse struct {
	Data []rewardAPIEntry `json:"data"`
}

// rewardAPISingleResponse wraps the JSON-API envelope for single reward responses.
type rewardAPISingleResponse struct {
	Data rewardAPIEntry `json:"data"`
}

// rewardAPIEntry represents a single reward in JSON-API format.
type rewardAPIEntry struct {
	ID         string `json:"id"`
	Attributes struct {
		Name                string  `json:"name"`
		EmojiIcon           string  `json:"emoji_icon"`
		Description         string  `json:"description"`
		PointValue          int     `json:"point_value"`
		RespawnOnRedemption bool    `json:"respawn_on_redemption"`
		RedeemedAt          *string `json:"redeemed_at"`
	} `json:"attributes"`
	Relationships struct {
		Category struct {
			Data *apiRelationshipData `json:"data"`
		} `json:"category"`
	} `json:"relationships"`
}

// toReward converts a JSON-API reward entry to a flat Reward struct.
func (e *rewardAPIEntry) toReward() Reward {
	r := Reward{
		ID:                  e.ID,
		Title:               e.Attributes.Name,
		Points:              e.Attributes.PointValue,
		EmojiIcon:           e.Attributes.EmojiIcon,
		Redeemed:            e.Attributes.RedeemedAt != nil,
		Description:         e.Attributes.Description,
		RespawnOnRedemption: e.Attributes.RespawnOnRedemption,
	}
	if e.Relationships.Category.Data != nil {
		r.CategoryID = e.Relationships.Category.Data.ID
	}
	return r
}

// RewardData holds the reward fields for create/update requests.
// JSON tags match the Skylight API field names.
type RewardData struct {
	Title               string `json:"name,omitempty"`
	Points              int    `json:"point_value,omitempty"`
	EmojiIcon           string `json:"emoji_icon,omitempty"`
	Description         string `json:"description,omitempty"`
	RespawnOnRedemption *bool  `json:"respawn_on_redemption,omitempty"`
	CategoryIDs         []int  `json:"category_ids,omitempty"`
}

// removeStarsRequest is the request body for updating reward points.
// The Skylight API uses POST /frames/{id}/reward_points with category_ids array
// and a negative points value to deduct stars.
type removeStarsRequest struct {
	CategoryIDs []int `json:"category_ids"`
	Points      int   `json:"points"`
}

// ChoreCompletionData is the request body for the chore completions endpoint.
type ChoreCompletionData struct {
	Status       string `json:"status"`
	InstanceDate string `json:"instance_date,omitempty"`
	InstanceTime string `json:"instance_time,omitempty"`
	DeferUntil   string `json:"defer_until,omitempty"`
}

// ChoreListOptions holds optional filters for listing chores.
type ChoreListOptions struct {
	Date        string
	Status      string
	AssigneeID  string
	After       string
	Before      string
	IncludeLate bool
	UpForGrabs  bool
	Search      string
}

// RewardPointEntry represents a per-category point balance.
type RewardPointEntry struct {
	CategoryID          int `json:"category_id"`
	CurrentPointBalance int `json:"current_point_balance"`
}

// Recipe represents a meal recipe.
type Recipe struct {
	ID             string   `json:"id,omitempty"`
	Title          string   `json:"summary,omitempty"`
	Description    string   `json:"description,omitempty"`
	Ingredients    []string `json:"ingredients,omitempty"`
	URL            string   `json:"url,omitempty"`
	ImageURL       string   `json:"image_url,omitempty"`
	MealCategoryID string   `json:"meal_category_id,omitempty"`
	// Status is set on drafts from a Magic Import.
	Status    string `json:"status,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

// RecipeData holds the recipe fields for create/update requests.
type RecipeData struct {
	Title          string   `json:"summary,omitempty"`
	Description    string   `json:"description,omitempty"`
	Ingredients    []string `json:"ingredients,omitempty"`
	URL            string   `json:"url,omitempty"`
	MealCategoryID string   `json:"meal_category_id,omitempty"`
}

// recipeAPIResponse wraps the JSON-API envelope for recipe list responses.
type recipeAPIResponse struct {
	Data []recipeAPIEntry `json:"data"`
}

// recipeAPISingleResponse wraps the JSON-API envelope for single recipe responses.
type recipeAPISingleResponse struct {
	Data recipeAPIEntry `json:"data"`
}

// recipeAPIEntry represents a single recipe in JSON-API format.
type recipeAPIEntry struct {
	ID         string `json:"id"`
	Attributes struct {
		Summary     string   `json:"summary"`
		Description string   `json:"description"`
		Ingredients []string `json:"ingredients"`
		URL         string   `json:"url"`
		ImageURL    string   `json:"image_url"`
		Status      string   `json:"status"`
		CreatedAt   string   `json:"created_at"`
		UpdatedAt   string   `json:"updated_at"`
	} `json:"attributes"`
	Relationships struct {
		MealCategory struct {
			Data *apiRelationshipData `json:"data"`
		} `json:"meal_category"`
	} `json:"relationships"`
}

func (e *recipeAPIEntry) toRecipe() Recipe {
	r := Recipe{
		ID:          e.ID,
		Title:       e.Attributes.Summary,
		Description: e.Attributes.Description,
		Ingredients: e.Attributes.Ingredients,
		URL:         e.Attributes.URL,
		ImageURL:    e.Attributes.ImageURL,
		Status:      e.Attributes.Status,
		CreatedAt:   e.Attributes.CreatedAt,
		UpdatedAt:   e.Attributes.UpdatedAt,
	}
	if e.Relationships.MealCategory.Data != nil {
		r.MealCategoryID = e.Relationships.MealCategory.Data.ID
	}
	return r
}

// MealSitting represents a meal sitting (scheduled meal).
type MealSitting struct {
	ID             string `json:"id,omitempty"`
	Summary        string `json:"summary,omitempty"`
	RecipeID       string `json:"recipe_id,omitempty"`
	MealCategoryID string `json:"meal_category_id,omitempty"`
	Date           string `json:"date,omitempty"`
	// ProfileIDs are the Profiles (category IDs) the sitting is assigned to.
	ProfileIDs []string `json:"profile_ids,omitempty"`
	// Status is set on drafts from a Magic Import.
	Status    string `json:"status,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

// MealSittingData holds the meal sitting fields for create requests.
type MealSittingData struct {
	Summary        string   `json:"summary,omitempty"`
	RecipeID       string   `json:"meal_recipe_id,omitempty"`
	MealCategoryID string   `json:"meal_category_id,omitempty"`
	Date           string   `json:"date,omitempty"`
	ProfileIDs     []string `json:"profile_ids,omitempty"`
}

// MealSittingUpdateData holds the fields for updating one dated occurrence of
// a meal sitting. Only non-empty fields are sent. ProfileIDs is a pointer so
// an explicit empty list clears the assigned profiles.
type MealSittingUpdateData struct {
	Summary        string    `json:"summary,omitempty"`
	RecipeID       string    `json:"meal_recipe_id,omitempty"`
	MealCategoryID string    `json:"meal_category_id,omitempty"`
	ProfileIDs     *[]string `json:"profile_ids,omitempty"`
}

// MealSittingListOptions holds filters for listing meal sittings.
type MealSittingListOptions struct {
	DateMin string
	DateMax string
}

// mealSittingAPIResponse wraps the JSON-API envelope for meal sitting list/create responses.
type mealSittingAPIResponse struct {
	Data []mealSittingAPIEntry `json:"data"`
}

// SittingWithRecipe holds a meal sitting and its linked recipe details.
type SittingWithRecipe struct {
	Sitting MealSitting `json:"sitting"`
	Recipe  *Recipe     `json:"recipe,omitempty"`
}

// mealSittingAPIEntry represents a single meal sitting in JSON-API format.
type mealSittingAPIEntry struct {
	ID         string `json:"id"`
	Attributes struct {
		Summary   string   `json:"summary"`
		Instances []string `json:"instances"`
		Status    string   `json:"status"`
	} `json:"attributes"`
	Relationships struct {
		MealCategory struct {
			Data *apiRelationshipData `json:"data"`
		} `json:"meal_category"`
		MealRecipe struct {
			Data *apiRelationshipData `json:"data"`
		} `json:"meal_recipe"`
		Profiles struct {
			Data []apiRelationshipData `json:"data"`
		} `json:"profiles"`
	} `json:"relationships"`
}

func (e *mealSittingAPIEntry) toMealSitting() MealSitting {
	s := MealSitting{
		ID:      e.ID,
		Summary: e.Attributes.Summary,
		Status:  e.Attributes.Status,
	}
	if len(e.Attributes.Instances) > 0 {
		s.Date = e.Attributes.Instances[0]
	}
	if e.Relationships.MealCategory.Data != nil {
		s.MealCategoryID = e.Relationships.MealCategory.Data.ID
	}
	if e.Relationships.MealRecipe.Data != nil {
		s.RecipeID = e.Relationships.MealRecipe.Data.ID
	}
	for _, p := range e.Relationships.Profiles.Data {
		s.ProfileIDs = append(s.ProfileIDs, p.ID)
	}
	return s
}

// MealCategory represents a meal category.
type MealCategory struct {
	ID    string `json:"id,omitempty"`
	Name  string `json:"label,omitempty"`
	Color string `json:"color,omitempty"`
}

// MealCategoryData holds the fields for meal category create/update requests.
type MealCategoryData struct {
	Name  string `json:"label,omitempty"`
	Color string `json:"color,omitempty"`
}

// mealCategoryAPIResponse wraps the JSON-API envelope for meal category list responses.
type mealCategoryAPIResponse struct {
	Data []mealCategoryAPIEntry `json:"data"`
}

// mealCategoryAPISingleResponse wraps the JSON-API envelope for single meal category responses.
type mealCategoryAPISingleResponse struct {
	Data mealCategoryAPIEntry `json:"data"`
}

// mealCategoryAPIEntry represents a single meal category in JSON-API format.
type mealCategoryAPIEntry struct {
	ID         string `json:"id"`
	Attributes struct {
		Label string `json:"label"`
		Color string `json:"color"`
	} `json:"attributes"`
}

func (e *mealCategoryAPIEntry) toMealCategory() MealCategory {
	return MealCategory{
		ID:    e.ID,
		Name:  e.Attributes.Label,
		Color: e.Attributes.Color,
	}
}

// Category represents a family member category (profile or label).
type Category struct {
	ID                    string `json:"id,omitempty"`
	Name                  string `json:"label,omitempty"`
	Color                 string `json:"color,omitempty"`
	AvatarURL             string `json:"avatar_url,omitempty"`
	AvatarID              string `json:"avatar_id,omitempty"`
	HatID                 string `json:"hat_id,omitempty"`
	LinkedToProfile       bool   `json:"linked_to_profile"`
	SelectedForChoreChart bool   `json:"selected_for_chore_chart"`
	CreatedAt             string `json:"created_at,omitempty"`
	UpdatedAt             string `json:"updated_at,omitempty"`
}

// categoryAPIResponse wraps the JSON-API envelope for category list responses.
type categoryAPIResponse struct {
	Data []categoryAPIEntry `json:"data"`
}

// categoryAPIEntry represents a single category in JSON-API format.
type categoryAPIEntry struct {
	ID         string `json:"id"`
	Attributes struct {
		Label                 string `json:"label"`
		Color                 string `json:"color"`
		LinkedToProfile       bool   `json:"linked_to_profile"`
		SelectedForChoreChart bool   `json:"selected_for_chore_chart"`
		ProfilePictureURLs    struct {
			Original *string `json:"original"`
			XL       *string `json:"xl"`
			Large    *string `json:"large"`
			Medium   *string `json:"medium"`
			Small    *string `json:"small"`
		} `json:"profile_picture_urls"`
	} `json:"attributes"`
	Relationships struct {
		Avatar struct {
			Data *apiRelationshipData `json:"data"`
		} `json:"avatar"`
		Hat struct {
			Data *apiRelationshipData `json:"data"`
		} `json:"hat"`
	} `json:"relationships"`
}

// categoryAPISingleResponse wraps the JSON-API envelope for single category responses.
type categoryAPISingleResponse struct {
	Data categoryAPIEntry `json:"data"`
}

// CategoryData holds the category fields for create/update requests.
type CategoryData struct {
	Name            string `json:"label,omitempty"`
	Color           string `json:"color,omitempty"`
	LinkedToProfile *bool  `json:"linked_to_profile,omitempty"`
}

func (e *categoryAPIEntry) toCategory() Category {
	c := Category{
		ID:                    e.ID,
		Name:                  e.Attributes.Label,
		Color:                 e.Attributes.Color,
		LinkedToProfile:       e.Attributes.LinkedToProfile,
		SelectedForChoreChart: e.Attributes.SelectedForChoreChart,
	}
	switch {
	case e.Attributes.ProfilePictureURLs.XL != nil:
		c.AvatarURL = *e.Attributes.ProfilePictureURLs.XL
	case e.Attributes.ProfilePictureURLs.Large != nil:
		c.AvatarURL = *e.Attributes.ProfilePictureURLs.Large
	case e.Attributes.ProfilePictureURLs.Original != nil:
		c.AvatarURL = *e.Attributes.ProfilePictureURLs.Original
	}
	if e.Relationships.Avatar.Data != nil {
		c.AvatarID = e.Relationships.Avatar.Data.ID
	}
	if e.Relationships.Hat.Data != nil {
		c.HatID = e.Relationships.Hat.Data.ID
	}
	return c
}

// Frame represents a Skylight frame/device group.
// FeatureState represents the enabled/disabled state of a single frame feature.
type FeatureState struct {
	Enabled bool `json:"enabled"`
}

type Frame struct {
	ID            string                  `json:"id,omitempty"`
	Name          string                  `json:"name,omitempty"`
	TimeZone      string                  `json:"timezone,omitempty"`
	Plus          bool                    `json:"plus,omitempty"`
	FeatureBundle map[string]FeatureState `json:"feature_bundle,omitempty"`
	CreatedAt     string                  `json:"created_at,omitempty"`
	UpdatedAt     string                  `json:"updated_at,omitempty"`
}

// frameAPIResponse wraps the JSON-API envelope for single frame responses.
type frameAPIResponse struct {
	Data frameAPIEntry `json:"data"`
}

// framesAPIResponse wraps the JSON-API envelope for frame list responses.
type framesAPIResponse struct {
	Data []frameAPIEntry `json:"data"`
}

// frameAPIEntry represents a frame in JSON-API format.
type frameAPIEntry struct {
	ID         string `json:"id"`
	Attributes struct {
		Name          string                     `json:"name"`
		TimeZone      string                     `json:"timezone"`
		Plus          bool                       `json:"plus"`
		FeatureBundle map[string]json.RawMessage `json:"feature_bundle"`
	} `json:"attributes"`
}

func (e *frameAPIEntry) toFrame() Frame {
	bundle := make(map[string]FeatureState, len(e.Attributes.FeatureBundle))
	for k, raw := range e.Attributes.FeatureBundle {
		var fs FeatureState
		if err := json.Unmarshal(raw, &fs); err == nil {
			bundle[k] = fs
		}
	}
	return Frame{
		ID:            e.ID,
		Name:          e.Attributes.Name,
		TimeZone:      e.Attributes.TimeZone,
		Plus:          e.Attributes.Plus,
		FeatureBundle: bundle,
	}
}

// Device represents a physical Skylight device.
type Device struct {
	ID                   string `json:"id,omitempty"`
	Name                 string `json:"name,omitempty"`
	Online               bool   `json:"online,omitempty"`
	Timezone             string `json:"timezone,omitempty"`
	Role                 string `json:"role,omitempty"`
	CategoryID           string `json:"category_id,omitempty"`
	Brightness           int    `json:"brightness,omitempty"`
	SleepsAt             string `json:"sleeps_at,omitempty"`
	WakesAt              string `json:"wakes_at,omitempty"`
	CurrentlySleeping    bool   `json:"currently_sleeping,omitempty"`
	SleepModeOn          bool   `json:"sleep_mode_on,omitempty"`
	SleepMode            string `json:"sleep_mode,omitempty"`
	Nightlight           bool   `json:"nightlight,omitempty"`
	NightlightBrightness int    `json:"nightlight_brightness,omitempty"`
}

// deviceAPIResponse wraps the JSON-API envelope for device list responses.
type deviceAPIResponse struct {
	Data []deviceAPIEntry `json:"data"`
}

// deviceAPIEntry represents a single device in JSON-API format.
type deviceAPIEntry struct {
	ID         string `json:"id"`
	Attributes struct {
		Name                 string `json:"name"`
		Activated            bool   `json:"activated"`
		Timezone             string `json:"timezone"`
		Role                 string `json:"role"`
		CategoryID           string `json:"category_id"`
		Brightness           int    `json:"brightness"`
		SleepsAt             string `json:"sleeps_at"`
		WakesAt              string `json:"wakes_at"`
		CurrentlySleeping    bool   `json:"currently_sleeping"`
		SleepModeOn          bool   `json:"sleep_mode_on"`
		SleepMode            string `json:"sleep_mode"`
		Nightlight           bool   `json:"nightlight"`
		NightlightBrightness int    `json:"nightlight_brightness"`
	} `json:"attributes"`
}

func (e *deviceAPIEntry) toDevice() Device {
	return Device{
		ID:                   e.ID,
		Name:                 e.Attributes.Name,
		Online:               e.Attributes.Activated,
		Timezone:             e.Attributes.Timezone,
		Role:                 e.Attributes.Role,
		CategoryID:           e.Attributes.CategoryID,
		Brightness:           e.Attributes.Brightness,
		SleepsAt:             e.Attributes.SleepsAt,
		WakesAt:              e.Attributes.WakesAt,
		CurrentlySleeping:    e.Attributes.CurrentlySleeping,
		SleepModeOn:          e.Attributes.SleepModeOn,
		SleepMode:            e.Attributes.SleepMode,
		Nightlight:           e.Attributes.Nightlight,
		NightlightBrightness: e.Attributes.NightlightBrightness,
	}
}

// DeviceConfig holds the navigation tab visibility of a single Skylight
// device. Tab visibility is per device, not per frame.
type DeviceConfig struct {
	DeviceID string `json:"device_id"`
	// Tabs maps each tab name (see HideableTabs) to whether it is shown.
	Tabs map[string]bool `json:"tabs"`
}

// deviceConfigAPIResponse wraps the JSON-API envelope for device_config
// responses. Attributes are kept raw so tabs added by Skylight later are
// surfaced without a code change.
type deviceConfigAPIResponse struct {
	Data struct {
		Attributes map[string]any `json:"attributes"`
	} `json:"data"`
}

func (r *deviceConfigAPIResponse) toDeviceConfig(deviceID string) DeviceConfig {
	cfg := DeviceConfig{DeviceID: deviceID, Tabs: map[string]bool{}}
	for k, v := range r.Data.Attributes {
		name, ok := strings.CutSuffix(k, tabAttrSuffix)
		if b, isBool := v.(bool); ok && isBool {
			cfg.Tabs[name] = b
		}
	}
	return cfg
}

// Album represents a photo album on a Skylight frame.
type Album struct {
	ID                   string `json:"id,omitempty"`
	Title                string `json:"title,omitempty"`
	Kind                 string `json:"kind,omitempty"`
	PhotosCount          int    `json:"photos_count,omitempty"`
	VideosCount          int    `json:"videos_count,omitempty"`
	Editable             bool   `json:"editable,omitempty"`
	ExcludeFromSlideshow bool   `json:"exclude_from_slideshow,omitempty"`
}

// albumsAPIResponse wraps the JSON-API envelope for album list responses.
type albumsAPIResponse struct {
	Data []albumAPIEntry `json:"data"`
}

// albumAPIEntry represents a single album in JSON-API format.
type albumAPIEntry struct {
	ID         string `json:"id"`
	Attributes struct {
		Title                string `json:"title"`
		Kind                 string `json:"kind"`
		PhotosCount          int    `json:"photos_count"`
		VideosCount          int    `json:"videos_count"`
		Editable             bool   `json:"editable"`
		ExcludeFromSlideshow bool   `json:"exclude_from_slideshow"`
	} `json:"attributes"`
}

func (e *albumAPIEntry) toAlbum() Album {
	return Album{
		ID:                   e.ID,
		Title:                e.Attributes.Title,
		Kind:                 e.Attributes.Kind,
		PhotosCount:          e.Attributes.PhotosCount,
		VideosCount:          e.Attributes.VideosCount,
		Editable:             e.Attributes.Editable,
		ExcludeFromSlideshow: e.Attributes.ExcludeFromSlideshow,
	}
}

// Avatar represents an available avatar option.
type Avatar struct {
	ID              string `json:"id,omitempty"`
	Name            string `json:"name,omitempty"`
	ImageURL        string `json:"image_url,omitempty"`
	Kind            string `json:"kind,omitempty"`
	DisplayPosition *int   `json:"display_position,omitempty"`
}

// avatarAPIResponse wraps the JSON-API envelope for avatar list responses.
type avatarAPIResponse struct {
	Data []avatarAPIEntry `json:"data"`
}

// avatarAPIEntry represents a single avatar in JSON-API format.
type avatarAPIEntry struct {
	ID         string `json:"id"`
	Attributes struct {
		Name            string `json:"name"`
		ImageURL        string `json:"image_url"`
		Kind            string `json:"kind"`
		DisplayPosition *int   `json:"display_position"`
	} `json:"attributes"`
}

func (e *avatarAPIEntry) toAvatar() Avatar {
	return Avatar{
		ID:              e.ID,
		Name:            e.Attributes.Name,
		ImageURL:        e.Attributes.ImageURL,
		Kind:            e.Attributes.Kind,
		DisplayPosition: e.Attributes.DisplayPosition,
	}
}

// Color represents an available color option.
type Color struct {
	Name string `json:"name,omitempty"`
	Hex  string `json:"hex,omitempty"`
}

// colorAPIResponse wraps the data envelope for color list responses.
type colorAPIResponse struct {
	Data []Color `json:"data"`
}

// BountyData holds the input for creating a bounty (chore + paired reward).
type BountyData struct {
	Title       string `json:"title"`
	Points      int    `json:"points"`
	DueDate     string `json:"due_date,omitempty"`
	AssigneeID  string `json:"assignee_id,omitempty"`
	CategoryIDs []int  `json:"category_ids,omitempty"`
	Recurring   bool   `json:"recurring,omitempty"`
	RewardTitle string `json:"reward_title"`
	EmojiIcon   string `json:"emoji_icon,omitempty"`
}

// Bounty represents a chore with a paired reward.
type Bounty struct {
	Chore  Chore  `json:"chore"`
	Reward Reward `json:"reward"`
}

// BountyListOptions holds optional filters for listing bounties.
// When After or Before are empty, ListBounties falls back to its default window (yesterday → +1 month).
type BountyListOptions struct {
	After  string
	Before string
}

// RotationData holds the input for creating a chore rotation schedule.
type RotationData struct {
	Chores      []string `json:"chores"`
	AssigneeIDs []string `json:"assignee_ids"`
	StartDate   string   `json:"start_date"`
	Weeks       int      `json:"weeks"`
	Points      int      `json:"points,omitempty"`
}

// RotationResult holds the chores created by a rotation schedule.
type RotationResult struct {
	Chores []Chore `json:"chores"`
}

// MealPlanData holds the input for scheduling meals from a recipe list.
type MealPlanData struct {
	RecipeIDs   []string
	CategoryIDs []string
	StartDate   string
}

// MealPlanResult holds the sittings created by a meal plan.
type MealPlanResult struct {
	Sittings []MealSitting `json:"sittings"`
}

// Photo represents a photo (or video) message on a Skylight frame.
type Photo struct {
	ID           string `json:"id"`
	Status       string `json:"status"`
	AssetType    string `json:"asset_type"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
	ThumbnailURL string `json:"thumbnail_url"`
	AssetURL     string `json:"asset_url"`
	SenderID     int    `json:"sender_id"`
}

// PhotoListOptions holds optional filters for listing photos.
type PhotoListOptions struct {
	// PageToken controls pagination. Use "__START__" for the first page.
	PageToken string
}

// PhotoUploadResponse holds the result of a successful upload URL request.
type PhotoUploadResponse struct {
	// UploadURL is the presigned S3 PUT URL to upload the image bytes to.
	UploadURL  string   `json:"url"`
	Key        string   `json:"key"`
	GetURL     string   `json:"get_url"`
	MessageIDs []int    `json:"message_ids"`
	FrameNames []string `json:"frame_names"`
}

// photoAPIResponse is the JSON-API envelope for messages list responses.
type photoAPIResponse struct {
	Data []photoAPIEntry `json:"data"`
	Meta *photoMeta      `json:"meta"`
}

// photoMeta holds pagination tokens returned by the messages endpoint.
type photoMeta struct {
	NextPageToken string `json:"next_page_token"`
	SyncToken     string `json:"sync_token"`
}

// photoAPIEntry is a single message_status item in JSON-API format.
type photoAPIEntry struct {
	ID         string `json:"id"`
	Attributes struct {
		Status       string `json:"status"`
		AssetType    string `json:"asset_type"`
		CreatedAt    string `json:"created_at"`
		UpdatedAt    string `json:"updated_at"`
		ThumbnailURL string `json:"thumbnail_url"`
		AssetURL     string `json:"asset_url"`
		SenderID     int    `json:"sender_id"`
	} `json:"attributes"`
}

func (e photoAPIEntry) toPhoto() Photo {
	return Photo{
		ID:           e.ID,
		Status:       e.Attributes.Status,
		AssetType:    e.Attributes.AssetType,
		CreatedAt:    e.Attributes.CreatedAt,
		UpdatedAt:    e.Attributes.UpdatedAt,
		ThumbnailURL: e.Attributes.ThumbnailURL,
		AssetURL:     e.Attributes.AssetURL,
		SenderID:     e.Attributes.SenderID,
	}
}

// photoUploadURLRequest is the request body for POST /api/upload_url.
type photoUploadURLRequest struct {
	Ext      string   `json:"ext"`
	FrameIDs []string `json:"frame_ids"`
	Caption  string   `json:"caption,omitempty"`
}

// photoUploadURLResponse is the API response for POST /api/upload_url.
type photoUploadURLResponse struct {
	Data PhotoUploadResponse `json:"data"`
}

// photoDeleteRequest is the body for DELETE /messages/destroy_multiple.
type photoDeleteRequest struct {
	MessageIDs []int `json:"message_ids"`
}

// Message is a household text message (the API calls it a "nudge") sent to
// one or more family member categories, optionally scheduled and recurring.
// ListMessages returns only messages that have not been delivered yet, with
// one entry per occurrence for recurring messages.
type Message struct {
	ID          string   `json:"id"`
	Body        string   `json:"body"`
	DeliverAt   string   `json:"deliver_at,omitempty"`
	RRule       string   `json:"rrule,omitempty"`
	Recurring   bool     `json:"recurring"`
	VoiceKind   string   `json:"voice_kind,omitempty"`
	AudioURL    string   `json:"audio_url,omitempty"`
	CategoryIDs []string `json:"category_ids"`
}

// MessageData holds the fields for message create/update requests.
// CategoryIDs is required on create. DeliverAt (RFC 3339) schedules the
// message; SendMessage fills in the current time when it is empty. RRule (e.g.
// "FREQ=WEEKLY;BYDAY=SA") makes a scheduled message repeat.
type MessageData struct {
	Body        string   `json:"body,omitempty"`
	DeliverAt   string   `json:"deliver_at,omitempty"`
	RRule       string   `json:"rrule,omitempty"`
	CategoryIDs []string `json:"category_ids,omitempty"`
}

// messageAPIResponse wraps the JSON-API envelope for message list responses.
type messageAPIResponse struct {
	Data []messageAPIEntry `json:"data"`
}

// messageAPISingleResponse wraps the JSON-API envelope for single message responses.
type messageAPISingleResponse struct {
	Data messageAPIEntry `json:"data"`
}

// messageAPIEntry represents a single nudge in JSON-API format.
type messageAPIEntry struct {
	ID         string `json:"id"`
	Attributes struct {
		Body      string `json:"body"`
		DeliverAt string `json:"deliver_at"`
		RRule     string `json:"rrule"`
		Recurring bool   `json:"recurring"`
		VoiceKind string `json:"voice_kind"`
		AudioURL  string `json:"audio_url"`
	} `json:"attributes"`
	Relationships struct {
		Categories struct {
			Data []apiRelationshipData `json:"data"`
		} `json:"categories"`
	} `json:"relationships"`
}

func (e *messageAPIEntry) toMessage() Message {
	m := Message{
		ID:          e.ID,
		Body:        e.Attributes.Body,
		DeliverAt:   e.Attributes.DeliverAt,
		RRule:       e.Attributes.RRule,
		Recurring:   e.Attributes.Recurring,
		VoiceKind:   e.Attributes.VoiceKind,
		AudioURL:    e.Attributes.AudioURL,
		CategoryIDs: make([]string, len(e.Relationships.Categories.Data)),
	}
	for i, c := range e.Relationships.Categories.Data {
		m.CategoryIDs[i] = c.ID
	}
	return m
}

// DeviceRoleBuddy is the Device.Role of a Skylight Buddy, the device that
// plays audio stories.
const DeviceRoleBuddy = "buddy"

// Story is an audio story from the Skylight catalog that a Buddy device can
// play. AudioURL is a short-lived presigned URL; treat it as a credential and
// keep it out of logs.
type Story struct {
	ID              string `json:"id"`
	Key             string `json:"key,omitempty"`
	Locale          string `json:"locale,omitempty"`
	Title           string `json:"title"`
	Author          string `json:"author,omitempty"`
	Narrator        string `json:"narrator,omitempty"`
	Description     string `json:"description,omitempty"`
	DurationSeconds int    `json:"duration_seconds"`
	Color           string `json:"color,omitempty"`
	AudioURL        string `json:"audio_url,omitempty"`
	ThumbnailURL    string `json:"thumbnail_url,omitempty"`
	HeroURL         string `json:"hero_url,omitempty"`
}

// storyAPIResponse wraps the JSON-API envelope for story list responses.
type storyAPIResponse struct {
	Data []storyAPIEntry `json:"data"`
}

// storyAPIEntry represents a single story in JSON-API format. The
// attributes share Story's JSON names, so they decode straight into it.
type storyAPIEntry struct {
	ID         string `json:"id"`
	Attributes Story  `json:"attributes"`
}

func (e *storyAPIEntry) toStory() Story {
	s := e.Attributes
	s.ID = e.ID
	return s
}

// SleepScheduleBlock is one entry in a device's sleep schedule: a recurring
// time block that turns on sleep mode (Kind "sleep"), the OK-to-Wake light
// (Kind "wake"), or allows the screensaver (Kind "screensaver"). Blocks are
// per device; see ListDevices for device IDs.
type SleepScheduleBlock struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Enabled   bool   `json:"enabled"`
	Label     string `json:"label,omitempty"`
	RRule     string `json:"rrule"`
	StartTime string `json:"start_time"`
	EndTime   string `json:"end_time,omitempty"`
	// LightColor is the nightlight or OK-to-Wake glow color, one of
	// SleepScheduleLightColors.
	LightColor string `json:"light_color,omitempty"`
	// LightBrightness is 0-100, or nil when the block sets no brightness.
	LightBrightness *int `json:"light_brightness,omitempty"`
}

// SleepScheduleBlockData holds the fields for sleep schedule block
// create/update requests. Nil fields are not sent, so an update changes only
// the fields that are set. For Label, EndTime and LightColor, a pointer to ""
// clears the value (sends null). Create requires Kind and StartTime; RRule
// (e.g. "FREQ=WEEKLY;BYDAY=MO,TU", see WeeklyRRule) defaults to every day and
// Enabled to true.
type SleepScheduleBlockData struct {
	Kind            string
	Enabled         *bool
	Label           *string
	RRule           string
	StartTime       string
	EndTime         *string
	LightColor      *string
	LightBrightness *int
}

// sleepScheduleBlockAPIResponse wraps the JSON-API envelope for sleep
// schedule block list responses.
type sleepScheduleBlockAPIResponse struct {
	Data []sleepScheduleBlockAPIEntry `json:"data"`
}

// sleepScheduleBlockAPISingleResponse wraps the JSON-API envelope for single
// sleep schedule block responses.
type sleepScheduleBlockAPISingleResponse struct {
	Data sleepScheduleBlockAPIEntry `json:"data"`
}

// sleepScheduleBlockAPIEntry is a sleep_schedule_block in JSON-API format.
type sleepScheduleBlockAPIEntry struct {
	ID         string `json:"id"`
	Attributes struct {
		Kind            string  `json:"kind"`
		Enabled         bool    `json:"enabled"`
		Label           *string `json:"label"`
		RRule           string  `json:"rrule"`
		StartTime       string  `json:"start_time"`
		EndTime         *string `json:"end_time"`
		LightColor      *string `json:"light_color"`
		LightBrightness *int    `json:"light_brightness"`
	} `json:"attributes"`
}

func (e *sleepScheduleBlockAPIEntry) toSleepScheduleBlock() SleepScheduleBlock {
	a := e.Attributes
	return SleepScheduleBlock{
		ID:              e.ID,
		Kind:            a.Kind,
		Enabled:         a.Enabled,
		Label:           derefString(a.Label),
		RRule:           a.RRule,
		StartTime:       a.StartTime,
		EndTime:         derefString(a.EndTime),
		LightColor:      derefString(a.LightColor),
		LightBrightness: a.LightBrightness,
	}
}

// Household member roles. A frame has one MemberRoleOwner; ownership moves
// through a separate transfer flow, not SetMemberRole.
const (
	MemberRoleOwner      = "owner"
	MemberRoleMember     = "member"
	MemberRoleSenderOnly = "sender_only"
)

// Member is a household member with access to a frame. ID is the member's
// Skylight user ID, which SetMemberRole, BlockMember and ApproveMember take.
// MembershipID is the frame_user record that links the user to the frame;
// the member routes do not accept it. Status is "approved" for members with
// access; other values (such as pending requests or blocked members) are
// passed through as the API returns them.
type Member struct {
	ID           string `json:"id"`
	MembershipID string `json:"membership_id"`
	Email        string `json:"email,omitempty"`
	Role         string `json:"role"`
	Status       string `json:"status"`
	IsOwner      bool   `json:"is_owner"`
}

// memberAPIResponse wraps the JSON-API envelope for frame user lists.
type memberAPIResponse struct {
	Data     []memberAPIEntry    `json:"data"`
	Included []includedAPIRecord `json:"included"`
}

// memberAPISingleResponse wraps the JSON-API envelope for a single frame
// user. Data is nil when the API answers without a body.
type memberAPISingleResponse struct {
	Data     *memberAPIEntry     `json:"data"`
	Included []includedAPIRecord `json:"included"`
}

// memberAPIEntry is a single frame_user in JSON-API format.
type memberAPIEntry struct {
	ID         string `json:"id"`
	Attributes struct {
		Status  string `json:"status"`
		IsOwner bool   `json:"is_owner"`
		Role    string `json:"role"`
	} `json:"attributes"`
	Relationships struct {
		User struct {
			Data *apiRelationshipData `json:"data"`
		} `json:"user"`
	} `json:"relationships"`
}

// includedUserEmails indexes included user records by ID to their email.
func includedUserEmails(included []includedAPIRecord) map[string]string {
	out := make(map[string]string)
	for _, inc := range included {
		if inc.Type != "user" {
			continue
		}
		var attrs struct {
			Email string `json:"email"`
		}
		if err := json.Unmarshal(inc.Attributes, &attrs); err != nil {
			continue
		}
		out[inc.ID] = attrs.Email
	}
	return out
}

// toMember flattens e, resolving the user's email from emails.
func (e *memberAPIEntry) toMember(emails map[string]string) Member {
	m := Member{
		MembershipID: e.ID,
		Role:         e.Attributes.Role,
		Status:       e.Attributes.Status,
		IsOwner:      e.Attributes.IsOwner,
	}
	if u := e.Relationships.User.Data; u != nil {
		m.ID = u.ID
		m.Email = emails[u.ID]
	}
	return m
}

// Buddy character kinds accepted by the API.
const (
	BuddyKindKirk    = "kirk"
	BuddyKindRobot   = "robot"
	BuddyKindTiger   = "tiger"
	BuddyKindUnicorn = "unicorn"
)

// BuddyAccessoryNone is the accessory key that clears an accessory slot.
const BuddyAccessoryNone = "none"

// Buddy accessory kinds (slots) reported by BuddyAccessory.Kind.
const (
	BuddyAccessoryHat   = "hat"
	BuddyAccessoryShirt = "shirt"
	BuddyAccessoryPants = "pants"
	BuddyAccessoryShoes = "shoes"
)

// BuddyCharacterKinds returns the character kinds the API accepts.
func BuddyCharacterKinds() []string {
	return []string{BuddyKindKirk, BuddyKindRobot, BuddyKindTiger, BuddyKindUnicorn}
}

// BuddyCharacterColors returns the character colors the API accepts. The
// spellings ("clementime", "marshmellow") are the API's own.
func BuddyCharacterColors() []string {
	return []string{
		"sprout", "sunshine", "clementime", "blush", "reddy_ready",
		"lavender", "freshstep", "marshmellow", "skylight_blue",
	}
}

// BuddyCharacter is the Buddy character of one profile (category): its kind,
// its color and the accessory worn in each slot ("none" for an empty slot).
type BuddyCharacter struct {
	Kind                string `json:"kind"`
	Color               string `json:"color"`
	HatKind             string `json:"hat_kind"`
	ShirtKind           string `json:"shirt_kind"`
	PantsKind           string `json:"pants_kind"`
	ShoesKind           string `json:"shoes_kind"`
	AccessoryPointValue *int   `json:"accessory_point_value"`
}

// BuddyCharacterUpdate is a partial update of a Buddy character; nil fields
// are left unchanged. Accessory fields take an accessory key from
// ListBuddyAccessories, or BuddyAccessoryNone to clear the slot.
type BuddyCharacterUpdate struct {
	Kind      *string `json:"kind,omitempty"`
	Color     *string `json:"color,omitempty"`
	HatKind   *string `json:"hat_kind,omitempty"`
	ShirtKind *string `json:"shirt_kind,omitempty"`
	PantsKind *string `json:"pants_kind,omitempty"`
	ShoesKind *string `json:"shoes_kind,omitempty"`
}

// IsEmpty reports whether the update changes nothing.
func (u BuddyCharacterUpdate) IsEmpty() bool {
	return u.Kind == nil && u.Color == nil && u.HatKind == nil &&
		u.ShirtKind == nil && u.PantsKind == nil && u.ShoesKind == nil
}

// BuddyAccessory is one accessory in a profile's Buddy accessory shop.
type BuddyAccessory struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Key        string `json:"key"`
	ExpiresAt  string `json:"expires_at,omitempty"`
	StartsOn   string `json:"starts_on,omitempty"`
	EndsOn     string `json:"ends_on,omitempty"`
	Redeemable bool   `json:"redeemable"`
	Seasonal   bool   `json:"seasonal"`
	Unlocked   bool   `json:"unlocked"`
	ImageURL   string `json:"image_url,omitempty"`
}

// BuddyRewardPoints is a profile's star balance as reported alongside Buddy
// accessories.
type BuddyRewardPoints struct {
	CategoryID           int `json:"category_id"`
	LifetimePointsEarned int `json:"lifetime_points_earned"`
	CurrentPointBalance  int `json:"current_point_balance"`
}

// BuddyAccessories is a profile's Buddy accessory shop together with its star
// balance.
type BuddyAccessories struct {
	Accessories         []BuddyAccessory  `json:"accessories"`
	AccessoryPointValue *int              `json:"accessory_point_value"`
	RewardPoints        BuddyRewardPoints `json:"reward_points"`
}

type buddyCharacterResponse struct {
	Data struct {
		Attributes BuddyCharacter `json:"attributes"`
	} `json:"data"`
}

type buddyAccessoryEntry struct {
	ID         string         `json:"id"`
	Attributes BuddyAccessory `json:"attributes"`
}

type buddyAccessoriesResponse struct {
	Data []buddyAccessoryEntry `json:"data"`
	Meta struct {
		AccessoryPointValue *int              `json:"accessory_point_value"`
		RewardPoints        BuddyRewardPoints `json:"reward_points"`
	} `json:"meta"`
}

type buddyAccessoryUnlockResponse struct {
	Meta struct {
		RewardPoints BuddyRewardPoints `json:"reward_points"`
	} `json:"meta"`
}

// RetailerWalmart is the retailer slug for Walmart grocery ordering
// (store search, store preference, item matching and cart handoff).
const RetailerWalmart = "walmart"

// GroceryStore is a retailer store near a postal code, as returned by
// GET /frames/{id}/grocery/stores. Distance is in DistanceUnit (e.g. "mi").
type GroceryStore struct {
	ID           string  `json:"id"`
	Retailer     string  `json:"retailer"`
	Name         string  `json:"name"`
	Address      string  `json:"address"`
	City         string  `json:"city"`
	State        string  `json:"state"`
	PostalCode   string  `json:"postal_code"`
	Distance     float64 `json:"distance"`
	DistanceUnit string  `json:"distance_unit"`
}

// groceryStoreAPIEntry is a grocery_store item in JSON-API format.
type groceryStoreAPIEntry struct {
	ID         string       `json:"id"`
	Attributes GroceryStore `json:"attributes"`
}

func (e *groceryStoreAPIEntry) toGroceryStore() GroceryStore {
	s := e.Attributes
	s.ID = e.ID
	return s
}

// groceryStoresAPIResponse wraps the JSON-API envelope for store search results.
type groceryStoresAPIResponse struct {
	Data []groceryStoreAPIEntry `json:"data"`
}

// GroceryStorePreference is the store a household has saved for a retailer
// (GET/PUT /frames/{id}/grocery/store_preference). PostalCode is the
// store's; HouseholdPostalCode is the one the store was searched near.
type GroceryStorePreference struct {
	ID                  string `json:"id"`
	Retailer            string `json:"retailer"`
	HouseholdPostalCode string `json:"household_postal_code"`
	StoreID             string `json:"store_id"`
	Name                string `json:"name"`
	Address             string `json:"address"`
	City                string `json:"city"`
	State               string `json:"state"`
	PostalCode          string `json:"postal_code"`
}

// groceryStorePreferenceAPIResponse wraps the JSON-API envelope of a
// grocery_store_preference.
type groceryStorePreferenceAPIResponse struct {
	Data struct {
		ID         string                 `json:"id"`
		Attributes GroceryStorePreference `json:"attributes"`
	} `json:"data"`
}

func (r *groceryStorePreferenceAPIResponse) toPreference() *GroceryStorePreference {
	p := r.Data.Attributes
	p.ID = r.Data.ID
	return &p
}

// GroceryStorePreferenceData is the body of PUT /frames/{id}/grocery/store_preference.
type GroceryStorePreferenceData struct {
	Retailer            string `json:"retailer"`
	HouseholdPostalCode string `json:"household_postal_code"`
	StoreID             string `json:"store_id"`
}

// GroceryProduct is a retailer product offered for a grocery list item.
// PriceCents is nil when the retailer gave no price; Quantity is how many
// units the app puts in the cart (at least 1).
type GroceryProduct struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Brand        string   `json:"brand"`
	ImageURL     string   `json:"image_url"`
	PriceCents   *int     `json:"price_cents"`
	Currency     string   `json:"currency"`
	Size         *float64 `json:"size"`
	SizeUnitName string   `json:"size_unit_name"`
	Quantity     int      `json:"quantity"`
	UnitOfOrder  string   `json:"unit_of_order"`
	Common       *bool    `json:"common"`
}

// GroceryItemMatch is one grocery list item and the product matched to it.
// Product is nil when nothing matched; Alternatives are other candidates.
type GroceryItemMatch struct {
	ListItemID   string           `json:"list_item_id"`
	Label        string           `json:"label"`
	Product      *GroceryProduct  `json:"product"`
	Alternatives []GroceryProduct `json:"alternatives"`
}

// GroceryMatchStore is the store the items were matched at (the household's
// saved store for the retailer).
type GroceryMatchStore struct {
	StoreID string `json:"store_id"`
	Name    string `json:"name"`
	Address string `json:"address"`
}

// GroceryItemMatches is the response of POST /frames/{id}/grocery/item_matches.
type GroceryItemMatches struct {
	Store   GroceryMatchStore  `json:"store"`
	Matches []GroceryItemMatch `json:"matches"`
}

// Matched returns the matches that have a product.
func (m *GroceryItemMatches) Matched() []GroceryItemMatch {
	out := []GroceryItemMatch{}
	for _, x := range m.Matches {
		if x.Product != nil {
			out = append(out, x)
		}
	}
	return out
}

// Unmatched returns the matches with no product; their items must be added
// on the retailer's site by hand.
func (m *GroceryItemMatches) Unmatched() []GroceryItemMatch {
	out := []GroceryItemMatch{}
	for _, x := range m.Matches {
		if x.Product == nil {
			out = append(out, x)
		}
	}
	return out
}

// HandoffItems builds the cart items for CreateGroceryHandoff the way the
// Skylight app does: one entry per product ID, in first-seen order, whose
// quantity is the sum of the product's quantity (1 when unset) over every
// match that picked it.
func (m *GroceryItemMatches) HandoffItems() []GroceryHandoffItem {
	items := []GroceryHandoffItem{}
	index := map[string]int{}
	for _, x := range m.Matches {
		if x.Product == nil {
			continue
		}
		qty := x.Product.Quantity
		if qty < 1 {
			qty = 1
		}
		if i, ok := index[x.Product.ID]; ok {
			items[i].Quantity += qty
			continue
		}
		index[x.Product.ID] = len(items)
		items = append(items, GroceryHandoffItem{ProductID: x.Product.ID, Quantity: qty})
	}
	return items
}

// GroceryHandoffItem is one cart line sent to the retailer.
type GroceryHandoffItem struct {
	ProductID string `json:"product_id"`
	Quantity  int    `json:"quantity"`
}

// GroceryHandoffData is the body of POST /frames/{id}/grocery/handoffs.
// StoreID is the store_id from the item matches response.
type GroceryHandoffData struct {
	Retailer string               `json:"retailer"`
	StoreID  string               `json:"store_id"`
	Items    []GroceryHandoffItem `json:"items"`
}

// GroceryHandoff is the response of POST /frames/{id}/grocery/handoffs: URL
// opens the cart on the retailer's site.
type GroceryHandoff struct {
	URL string `json:"url"`
}

// MagicImport is one Magic Import run (the API calls it an "auto creation
// intent"): text, a photo, an email attachment or a menu URL that Skylight's
// AI parsed into events, recipes, meals or list items. With draft_first the
// parsed items are drafts until approved (see ApproveMagicImportItems).
//
// Result is the engine's raw output and its shape depends on Engine and
// status: an array of events for an approved event_importer import, an object
// such as {"new_recipes":[...]} for meal_sittings_generator, or a text summary
// (a JSON string) while the import awaits draft review. Status is one of
// failed, retried, corrupted_upload, rejected, awaiting_upload,
// partially_undone, too_large, no_results, restored_message, undone,
// awaiting_approval, processing, approved, ready_for_draft_review or
// partially_approved. AttachmentPutURL is a presigned upload URL and is
// never serialized.
type MagicImport struct {
	ID                string          `json:"id"`
	CreatedAt         string          `json:"created_at"`
	CreatedVia        string          `json:"created_via,omitempty"`
	Engine            string          `json:"engine"`
	Status            string          `json:"status"`
	Label             string          `json:"label,omitempty"`
	ExternalResultURL string          `json:"external_result_url,omitempty"`
	Result            json.RawMessage `json:"result,omitempty"`
	RelatedImportIDs  []string        `json:"related_import_ids"`
	AttachmentCount   int             `json:"attachment_count"`
	ListID            string          `json:"list_id,omitempty"`
	AttachmentPutURL  string          `json:"-"`
}

// ItemCount returns the number of items in Result: the array length, or for
// an object the total length of its array values (e.g. new_recipes). ok is
// false when Result is not an array or object, e.g. the text summary a draft
// import reports.
func (m *MagicImport) ItemCount() (n int, ok bool) {
	var arr []json.RawMessage
	if json.Unmarshal(m.Result, &arr) == nil {
		return len(arr), true
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(m.Result, &obj) != nil {
		return 0, false
	}
	for _, v := range obj {
		if json.Unmarshal(v, &arr) == nil {
			n += len(arr)
		}
	}
	return n, true
}

// MagicImportItem is a list, list item or created item of a Magic Import.
// created_items entries have Type "auto_created_item", with the model in
// ClassName (e.g. "CalendarEvent") and a description in Title (the API's
// label) and SubLabel (e.g. a date). Attributes keeps every attribute.
type MagicImportItem struct {
	ID         string          `json:"id"`
	Type       string          `json:"type"`
	ClassName  string          `json:"class_name,omitempty"`
	Title      string          `json:"title,omitempty"`
	SubLabel   string          `json:"sub_label,omitempty"`
	ParentID   string          `json:"parent_id,omitempty"`
	Status     string          `json:"status,omitempty"`
	Destroyed  bool            `json:"destroyed,omitempty"`
	Attributes json.RawMessage `json:"attributes,omitempty"`
}

// MagicImportDetail is a Magic Import with what it created: the items
// (filled once approved) and the drafts of each kind.
type MagicImportDetail struct {
	MagicImport
	Items          []MagicImportItem `json:"created_items"`
	DraftEvents    []CalendarEvent   `json:"created_events"`
	DraftRecipes   []Recipe          `json:"created_recipes"`
	DraftMeals     []MealSitting     `json:"created_meals"`
	DraftLists     []MagicImportItem `json:"created_lists"`
	DraftListItems []MagicImportItem `json:"created_list_items"`
}

// MagicImportData is the body for creating a Magic Import from text.
// DraftFirst makes the parsed items drafts that must be approved.
// CategoryIDs assigns imported events to profiles; ContentURL is a menu or
// web page to import; ListID targets an existing list for list engines.
type MagicImportData struct {
	Engine      string   `json:"engine"`
	Text        string   `json:"text"`
	CategoryIDs []string `json:"category_ids,omitempty"`
	CreatedVia  string   `json:"created_via"`
	ContentURL  string   `json:"content_url,omitempty"`
	ListID      string   `json:"list_id,omitempty"`
	DraftFirst  bool     `json:"draft_first"`
}

// magicImportAPIResponse wraps the JSON-API envelope for auto creation intent lists.
type magicImportAPIResponse struct {
	Data []magicImportAPIEntry `json:"data"`
}

// magicImportAPISingleResponse wraps the JSON-API envelope for one auto creation intent.
type magicImportAPISingleResponse struct {
	Data magicImportAPIEntry `json:"data"`
}

// magicImportAPIEntry is one auto_creation_intent in JSON-API format.
type magicImportAPIEntry struct {
	ID         flexString `json:"id"`
	Attributes struct {
		CreatedVia        string          `json:"created_via"`
		CreatedAt         string          `json:"created_at"`
		Label             *string         `json:"label"`
		Engine            string          `json:"engine"`
		Status            string          `json:"status"`
		ExternalResultURL *string         `json:"external_result_url"`
		Result            json.RawMessage `json:"result"`
		RelatedImportIDs  []flexString    `json:"related_import_ids"`
		AttachmentCount   int             `json:"attachment_count"`
		AttachmentPutURL  *string         `json:"attachment_put_url"`
	} `json:"attributes"`
	Relationships struct {
		List struct {
			Data *struct {
				ID flexString `json:"id"`
			} `json:"data"`
		} `json:"list"`
	} `json:"relationships"`
}

func (e *magicImportAPIEntry) toMagicImport() MagicImport {
	a := &e.Attributes
	m := MagicImport{
		ID:                string(e.ID),
		CreatedAt:         a.CreatedAt,
		CreatedVia:        a.CreatedVia,
		Engine:            a.Engine,
		Status:            a.Status,
		Label:             derefString(a.Label),
		ExternalResultURL: derefString(a.ExternalResultURL),
		AttachmentCount:   a.AttachmentCount,
		AttachmentPutURL:  derefString(a.AttachmentPutURL),
		RelatedImportIDs:  make([]string, len(a.RelatedImportIDs)),
	}
	if len(a.Result) > 0 && !isJSONNull(a.Result) {
		m.Result = a.Result
	}
	for i, id := range a.RelatedImportIDs {
		m.RelatedImportIDs[i] = string(id)
	}
	if d := e.Relationships.List.Data; d != nil {
		m.ListID = string(d.ID)
	}
	return m
}

// flexString decodes a JSON string or number (IDs arrive as either) into a string.
type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	if isJSONNull(b) {
		*f = ""
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*f = flexString(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*f = flexString(n.String())
	return nil
}
