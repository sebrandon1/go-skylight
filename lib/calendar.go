package lib

import (
	"context"
	"fmt"
	"time"
)

// calendarEventsInclude is the include list Skylight's web app sends when
// listing events. With it the API returns every profile assigned to an
// event (a to-many "categories" relationship); without it, responses have
// been seen to carry only one (a to-one "category").
const calendarEventsInclude = "categories,calendar_account,event_notification_setting"

// queryParamInclude is the JSON:API query parameter naming related
// resources to return alongside the primary data.
const queryParamInclude = "include"

// ListCalendarEvents retrieves calendar events for a frame within a date range.
// Each event's CategoryIDs lists every profile it is assigned to.
func (c *Client) ListCalendarEvents(ctx context.Context, frameID, dateMin, dateMax, timezone string) ([]CalendarEvent, error) {
	req, err := newRequest(ctx, "GET", fmt.Sprintf("%s/frames/%s/calendar_events", c.effectiveURL(), pathSeg(frameID)))
	if err != nil {
		return nil, fmt.Errorf("failed to create list calendar events request: %w", err)
	}

	params := map[string]string{queryParamInclude: calendarEventsInclude}
	if dateMin != "" {
		params["date_min"] = dateMin
	}
	if dateMax != "" {
		params["date_max"] = dateMax
	}
	if timezone != "" {
		params["timezone"] = timezone
	}
	addQueryParams(req, params)

	var apiResp calendarAPIResponse
	if err := c.get(req, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to list calendar events: %w", err)
	}

	events := make([]CalendarEvent, len(apiResp.Data))
	for i := range apiResp.Data {
		events[i] = apiResp.Data[i].toCalendarEvent()
	}
	return events, nil
}

// Search window GetCalendarEvent scans, relative to now.
const (
	calendarEventLookbackYears  = 2
	calendarEventLookaheadYears = 3
)

// GetCalendarEvent retrieves a single calendar event by ID. The Skylight API
// has no single-event GET endpoint (it returns 404 for every ID), so this
// lists events from two years ago to three years ahead and matches by ID.
// Events outside that window return a *NotFoundError.
func (c *Client) GetCalendarEvent(ctx context.Context, frameID, eventID string) (*CalendarEvent, error) {
	now := time.Now()
	dateMin := now.AddDate(-calendarEventLookbackYears, 0, 0).Format(DateFormat)
	dateMax := now.AddDate(calendarEventLookaheadYears, 0, 0).Format(DateFormat)

	events, err := c.ListCalendarEvents(ctx, frameID, dateMin, dateMax, "")
	if err != nil {
		return nil, fmt.Errorf("failed to get calendar event: %w", err)
	}
	for i := range events {
		if events[i].ID == eventID {
			return &events[i], nil
		}
	}
	return nil, &NotFoundError{Resource: "calendar_event", ID: eventID}
}

// CreateCalendarEvent creates a new calendar event on a frame.
func (c *Client) CreateCalendarEvent(ctx context.Context, frameID string, event CalendarEventData) (*CalendarEvent, error) {
	req, err := newRequestWithBody(ctx, "POST", fmt.Sprintf("%s/frames/%s/calendar_events", c.effectiveURL(), pathSeg(frameID)), event)
	if err != nil {
		return nil, fmt.Errorf("failed to create calendar event request: %w", err)
	}

	var apiResp calendarAPISingleResponse
	if err := c.post(req, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to create calendar event: %w", err)
	}

	result := apiResp.Data.toCalendarEvent()
	return &result, nil
}

// UpdateCalendarEvent updates an existing calendar event.
func (c *Client) UpdateCalendarEvent(ctx context.Context, frameID, eventID string, event CalendarEventData) (*CalendarEvent, error) {
	req, err := newRequestWithBody(ctx, "PUT", fmt.Sprintf("%s/frames/%s/calendar_events/%s", c.effectiveURL(), pathSeg(frameID), pathSeg(eventID)), event)
	if err != nil {
		return nil, fmt.Errorf("failed to create update calendar event request: %w", err)
	}

	var apiResp calendarAPISingleResponse
	if err := c.put(req, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to update calendar event: %w", err)
	}

	result := apiResp.Data.toCalendarEvent()
	return &result, nil
}

// DeleteCalendarEvent deletes a calendar event.
func (c *Client) DeleteCalendarEvent(ctx context.Context, frameID, eventID string) error {
	req, err := newRequest(ctx, "DELETE", fmt.Sprintf("%s/frames/%s/calendar_events/%s", c.effectiveURL(), pathSeg(frameID), pathSeg(eventID)))
	if err != nil {
		return fmt.Errorf("failed to create delete calendar event request: %w", err)
	}

	if err := c.doDelete(req); err != nil {
		return fmt.Errorf("failed to delete calendar event: %w", err)
	}

	return nil
}

// UpdateSourceCalendar enables or disables a source calendar.
func (c *Client) UpdateSourceCalendar(ctx context.Context, frameID, sourceID string, enabled bool) error {
	body := struct {
		SourceCalendar struct {
			Enabled bool `json:"enabled"`
		} `json:"source_calendar"`
	}{}
	body.SourceCalendar.Enabled = enabled
	req, err := newRequestWithBody(ctx, "PATCH", fmt.Sprintf("%s/frames/%s/source_calendars/%s", c.effectiveURL(), pathSeg(frameID), pathSeg(sourceID)), body)
	if err != nil {
		return fmt.Errorf("failed to create update source calendar request: %w", err)
	}
	return c.patch(req, nil)
}

// ListSourceCalendars retrieves source calendars for a frame.
func (c *Client) ListSourceCalendars(ctx context.Context, frameID string) ([]SourceCalendar, error) {
	req, err := newRequest(ctx, "GET", fmt.Sprintf("%s/frames/%s/source_calendars", c.effectiveURL(), pathSeg(frameID)))
	if err != nil {
		return nil, fmt.Errorf("failed to create list source calendars request: %w", err)
	}

	var apiResp sourceCalendarAPIResponse
	if err := c.get(req, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to list source calendars: %w", err)
	}

	calendars := make([]SourceCalendar, len(apiResp.Data))
	for i := range apiResp.Data {
		calendars[i] = apiResp.Data[i].toSourceCalendar()
	}
	return calendars, nil
}
