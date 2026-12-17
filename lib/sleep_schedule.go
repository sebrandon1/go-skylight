package lib

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Sleep schedule block kinds.
const (
	SleepScheduleKindSleep       = "sleep"
	SleepScheduleKindWake        = "wake"
	SleepScheduleKindScreensaver = "screensaver"
)

// sleepScheduleBlockBodyKey wraps create/update bodies as {key: attributes}
// when set. The API takes flat attributes, like nudges, so it is empty.
const sleepScheduleBlockBodyKey = ""

// everyDayRRule is the rule a block gets when no days are given.
const everyDayRRule = "FREQ=WEEKLY;BYDAY=SU,MO,TU,WE,TH,FR,SA"

// SleepScheduleKinds returns the valid SleepScheduleBlock kinds.
func SleepScheduleKinds() []string {
	return []string{SleepScheduleKindSleep, SleepScheduleKindWake, SleepScheduleKindScreensaver}
}

// SleepScheduleLightColors returns the valid SleepScheduleBlock light colors.
func SleepScheduleLightColors() []string {
	return []string{"off", "red", "orange", "amber", "yellow", "green", "blue", "pink"}
}

// dayAliases expands the shorthand day groups WeeklyRRule accepts to BYDAY codes.
var dayAliases = map[string][]string{
	"daily":    {"SU", "MO", "TU", "WE", "TH", "FR", "SA"},
	"weekdays": {"MO", "TU", "WE", "TH", "FR"},
	"weekends": {"SA", "SU"},
}

// weekOrder orders BYDAY codes Sunday-first, as the Skylight app writes them.
const weekOrder = "SUMOTUWETHFRSA"

// WeeklyRRule builds a weekly rule such as "FREQ=WEEKLY;BYDAY=MO,TU" (no
// "RRULE:" prefix) from day names: sun..sat, or the groups daily, weekdays
// and weekends. No days means every day.
func WeeklyRRule(days []string) (string, error) {
	var codes []string
	for _, d := range days {
		name := strings.ToLower(strings.TrimSpace(d))
		if name == "" {
			continue
		}
		group, ok := dayAliases[name]
		if !ok {
			var err error
			if group, err = rruleByDay([]string{name}); err != nil {
				return "", err
			}
		}
		for _, c := range group {
			if !slices.Contains(codes, c) {
				codes = append(codes, c)
			}
		}
	}
	if len(codes) == 0 {
		return everyDayRRule, nil
	}
	slices.SortFunc(codes, func(a, b string) int { return strings.Index(weekOrder, a) - strings.Index(weekOrder, b) })
	return "FREQ=WEEKLY;BYDAY=" + strings.Join(codes, ","), nil
}

// Validate checks enum, time and brightness values that are set. It does not
// check required fields, which differ between create and update.
func (d SleepScheduleBlockData) Validate() error {
	if d.Kind != "" && !slices.Contains(SleepScheduleKinds(), d.Kind) {
		return fmt.Errorf("invalid kind %q: must be one of %s", d.Kind, strings.Join(SleepScheduleKinds(), ", "))
	}
	if d.StartTime != "" && !isClockTime(d.StartTime) {
		return fmt.Errorf("invalid start time %q: use HH:MM (24-hour, 00:00-23:59)", d.StartTime)
	}
	if d.EndTime != nil && *d.EndTime != "" && !isClockTime(*d.EndTime) {
		return fmt.Errorf("invalid end time %q: use HH:MM (24-hour, 00:00-23:59)", *d.EndTime)
	}
	if d.LightColor != nil && *d.LightColor != "" && !slices.Contains(SleepScheduleLightColors(), *d.LightColor) {
		return fmt.Errorf("invalid light color %q: must be one of %s", *d.LightColor, strings.Join(SleepScheduleLightColors(), ", "))
	}
	if d.LightBrightness != nil && (*d.LightBrightness < 0 || *d.LightBrightness > 100) {
		return fmt.Errorf("invalid light brightness %d: must be 0-100", *d.LightBrightness)
	}
	return nil
}

// body returns the request body with only the set fields; a pointer to ""
// on a nullable field is sent as null.
func (d SleepScheduleBlockData) body() any {
	attrs := map[string]any{}
	if d.Kind != "" {
		attrs["kind"] = d.Kind
	}
	if d.Enabled != nil {
		attrs["enabled"] = *d.Enabled
	}
	if d.RRule != "" {
		attrs["rrule"] = strings.TrimPrefix(d.RRule, "RRULE:")
	}
	if d.StartTime != "" {
		attrs["start_time"] = d.StartTime
	}
	for key, v := range map[string]*string{"label": d.Label, "end_time": d.EndTime, "light_color": d.LightColor} {
		if v == nil {
			continue
		}
		if *v == "" {
			attrs[key] = nil
		} else {
			attrs[key] = *v
		}
	}
	if d.LightBrightness != nil {
		attrs["light_brightness"] = *d.LightBrightness
	}
	if sleepScheduleBlockBodyKey == "" {
		return attrs
	}
	return map[string]any{sleepScheduleBlockBodyKey: attrs}
}

func (c *Client) sleepScheduleBlocksURL(frameID, deviceID string) string {
	return fmt.Sprintf("%s/frames/%s/devices/%s/sleep_schedule_blocks", c.effectiveURL(), pathSeg(frameID), pathSeg(deviceID))
}

func (c *Client) sleepScheduleBlockURL(frameID, deviceID, blockID string) string {
	return c.sleepScheduleBlocksURL(frameID, deviceID) + "/" + pathSeg(blockID)
}

// ListSleepScheduleBlocks retrieves a device's sleep, OK-to-Wake and
// screensaver schedule blocks.
func (c *Client) ListSleepScheduleBlocks(ctx context.Context, frameID, deviceID string) ([]SleepScheduleBlock, error) {
	req, err := newRequest(ctx, "GET", c.sleepScheduleBlocksURL(frameID, deviceID))
	if err != nil {
		return nil, fmt.Errorf("failed to create list sleep schedule blocks request: %w", err)
	}

	var apiResp sleepScheduleBlockAPIResponse
	if err := c.get(req, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to list sleep schedule blocks: %w", err)
	}

	blocks := make([]SleepScheduleBlock, len(apiResp.Data))
	for i := range apiResp.Data {
		blocks[i] = apiResp.Data[i].toSleepScheduleBlock()
	}
	return blocks, nil
}

// GetSleepScheduleBlock retrieves a single sleep schedule block.
func (c *Client) GetSleepScheduleBlock(ctx context.Context, frameID, deviceID, blockID string) (*SleepScheduleBlock, error) {
	req, err := newRequest(ctx, "GET", c.sleepScheduleBlockURL(frameID, deviceID, blockID))
	if err != nil {
		return nil, fmt.Errorf("failed to create get sleep schedule block request: %w", err)
	}

	var apiResp sleepScheduleBlockAPISingleResponse
	if err := c.get(req, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to get sleep schedule block: %w", err)
	}

	result := apiResp.Data.toSleepScheduleBlock()
	return &result, nil
}

// CreateSleepScheduleBlock adds a block to a device's schedule. data.Kind and
// data.StartTime are required; RRule defaults to every day and Enabled to
// true. The API may reject a block that overlaps another of the same kind.
func (c *Client) CreateSleepScheduleBlock(ctx context.Context, frameID, deviceID string, data SleepScheduleBlockData) (*SleepScheduleBlock, error) {
	if data.Kind == "" || data.StartTime == "" {
		return nil, errors.New("sleep schedule block requires a kind and a start time")
	}
	if err := data.Validate(); err != nil {
		return nil, err
	}
	if data.RRule == "" {
		data.RRule = everyDayRRule
	}
	if data.Enabled == nil {
		enabled := true
		data.Enabled = &enabled
	}

	req, err := newRequestWithBody(ctx, "POST", c.sleepScheduleBlocksURL(frameID, deviceID), data.body())
	if err != nil {
		return nil, fmt.Errorf("failed to create sleep schedule block request: %w", err)
	}

	var apiResp sleepScheduleBlockAPISingleResponse
	if err := c.post(req, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to create sleep schedule block: %w", err)
	}

	result := apiResp.Data.toSleepScheduleBlock()
	return &result, nil
}

// UpdateSleepScheduleBlock changes the set fields of a sleep schedule block.
func (c *Client) UpdateSleepScheduleBlock(ctx context.Context, frameID, deviceID, blockID string, data SleepScheduleBlockData) (*SleepScheduleBlock, error) {
	if err := data.Validate(); err != nil {
		return nil, err
	}

	req, err := newRequestWithBody(ctx, "PATCH", c.sleepScheduleBlockURL(frameID, deviceID, blockID), data.body())
	if err != nil {
		return nil, fmt.Errorf("failed to create update sleep schedule block request: %w", err)
	}

	var apiResp sleepScheduleBlockAPISingleResponse
	if err := c.patch(req, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to update sleep schedule block: %w", err)
	}

	result := apiResp.Data.toSleepScheduleBlock()
	return &result, nil
}

// DeleteSleepScheduleBlock removes a block from a device's schedule.
func (c *Client) DeleteSleepScheduleBlock(ctx context.Context, frameID, deviceID, blockID string) error {
	req, err := newRequest(ctx, "DELETE", c.sleepScheduleBlockURL(frameID, deviceID, blockID))
	if err != nil {
		return fmt.Errorf("failed to create delete sleep schedule block request: %w", err)
	}

	if err := c.doDelete(req); err != nil {
		return fmt.Errorf("failed to delete sleep schedule block: %w", err)
	}
	return nil
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
