package lib

import (
	"context"
	"errors"
	"fmt"
)

// StoryPlaybackCommand is a playback action sent to a Buddy device. Only
// StoryPlaybackPlay has been confirmed against the Skylight web app; add new
// commands here (and to validStoryPlaybackCommands) once they are verified.
type StoryPlaybackCommand string

// StoryPlaybackPlay starts a story, optionally from a position in seconds.
const StoryPlaybackPlay StoryPlaybackCommand = "play"

var validStoryPlaybackCommands = map[StoryPlaybackCommand]bool{
	StoryPlaybackPlay: true,
}

// storyPlaybackBody is the request body for a story playback command.
type storyPlaybackBody struct {
	StoryID         int `json:"story_id"`
	PositionSeconds int `json:"position_seconds,omitempty"`
}

// ListStories retrieves the catalog of audio stories a Buddy device can play.
// The catalog is account-wide, not per frame.
func (c *Client) ListStories(ctx context.Context) ([]Story, error) {
	req, err := newRequest(ctx, "GET", fmt.Sprintf("%s/stories", c.effectiveURL()))
	if err != nil {
		return nil, fmt.Errorf("failed to create list stories request: %w", err)
	}

	var apiResp storyAPIResponse
	if err := c.get(req, &apiResp); err != nil {
		return nil, fmt.Errorf("failed to list stories: %w", err)
	}

	stories := make([]Story, len(apiResp.Data))
	for i := range apiResp.Data {
		stories[i] = apiResp.Data[i].toStory()
	}
	return stories, nil
}

// PlayStory starts storyID on a Buddy device, positionSeconds into the story
// (0 plays from the start). The API rejects devices that are not a Buddy.
func (c *Client) PlayStory(ctx context.Context, frameID, deviceID string, storyID, positionSeconds int) error {
	if positionSeconds < 0 {
		return errors.New("position must not be negative")
	}
	return c.storyPlayback(ctx, frameID, deviceID, StoryPlaybackPlay,
		storyPlaybackBody{StoryID: storyID, PositionSeconds: positionSeconds})
}

// storyPlayback sends a playback command to a device. The response body is
// ignored; any 2xx status means the command was accepted.
func (c *Client) storyPlayback(ctx context.Context, frameID, deviceID string, command StoryPlaybackCommand, body storyPlaybackBody) error {
	if !validStoryPlaybackCommands[command] {
		return fmt.Errorf("unsupported story playback command %q", command)
	}
	if body.StoryID <= 0 {
		return fmt.Errorf("invalid story ID %d", body.StoryID)
	}
	url := fmt.Sprintf("%s/frames/%s/devices/%s/story_playback/%s",
		c.effectiveURL(), pathSeg(frameID), pathSeg(deviceID), command)
	req, err := newRequestWithBody(ctx, "POST", url, body)
	if err != nil {
		return fmt.Errorf("failed to create story %s request: %w", command, err)
	}

	if err := c.post(req, nil); err != nil {
		return fmt.Errorf("failed to %s story: %w", command, err)
	}
	return nil
}
