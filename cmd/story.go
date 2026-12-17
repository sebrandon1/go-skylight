package cmd

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/sebrandon1/go-skylight/lib"
	"github.com/spf13/cobra"
)

var (
	storyID       string
	storyDeviceID string
	storyPosition string
)

var storyCmd = &cobra.Command{
	Use:   "story",
	Short: "Buddy audio story commands",
	Long: `List the Skylight audio story catalog and play a story on a Skylight Buddy.

Playback targets a Buddy device (role "buddy" in "skylight frame devices").
When --device-id is omitted, the frame's only Buddy is used.

  skylight story list -o table
  skylight story play --story-id 1
  skylight story play --story-id 1 --position 1m30s`,
}

var storyListCmd = &cobra.Command{
	Use:   subList,
	Short: "List the audio stories a Buddy can play",
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := getClient()
		if err != nil {
			return err
		}

		stories, err := client.ListStories(cmd.Context())
		if err != nil {
			return fmt.Errorf("listing stories: %w", err)
		}

		printOutput(stories)
		return nil
	},
}

var storyPlayCmd = &cobra.Command{
	Use:   "play",
	Short: "Play a story on a Buddy device",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}
		id, err := parseStoryID(storyID)
		if err != nil {
			return err
		}
		position, err := parseStoryPosition(storyPosition)
		if err != nil {
			return err
		}

		if dryRun {
			target := "the frame's Buddy device"
			if storyDeviceID != "" {
				target = "device " + storyDeviceID
			}
			printDryRun("play story %d on %s from %s", id, target, formatStoryDuration(position))
			return nil
		}

		client, err := getClient()
		if err != nil {
			return err
		}

		deviceID := storyDeviceID
		if deviceID == "" {
			if deviceID, err = findBuddyDevice(cmd.Context(), client); err != nil {
				return err
			}
		}

		if err := client.PlayStory(cmd.Context(), frameID, deviceID, id, position); err != nil {
			return fmt.Errorf("playing story %d on device %s (is it a Buddy?): %w", id, deviceID, err)
		}

		printSuccessf("Playing story %d on device %s\n", id, deviceID)
		return nil
	},
}

// findBuddyDevice returns the ID of the frame's only Buddy device. It fails,
// listing the frame's devices, when there is no Buddy or more than one.
func findBuddyDevice(ctx context.Context, client *lib.Client) (string, error) {
	devices, err := client.ListDevices(ctx, frameID)
	if err != nil {
		return "", fmt.Errorf("listing devices: %w", err)
	}
	var buddies []lib.Device
	for _, d := range devices {
		if strings.EqualFold(d.Role, lib.DeviceRoleBuddy) {
			buddies = append(buddies, d)
		}
	}
	switch len(buddies) {
	case 1:
		return buddies[0].ID, nil
	case 0:
		return "", fmt.Errorf("no Buddy device on frame %s; devices: %s", frameID, describeDevices(devices))
	default:
		return "", fmt.Errorf("frame %s has %d Buddy devices; pass --device-id: %s", frameID, len(buddies), describeDevices(buddies))
	}
}

// describeDevices formats devices as "ID (name, role)" for error messages.
func describeDevices(devices []lib.Device) string {
	if len(devices) == 0 {
		return "none"
	}
	parts := make([]string, len(devices))
	for i, d := range devices {
		parts[i] = fmt.Sprintf("%s (%s, %s)", d.ID, dashIfEmpty(d.Name), dashIfEmpty(d.Role))
	}
	return strings.Join(parts, "; ")
}

// parseStoryID converts --story-id to the positive integer the playback API expects.
func parseStoryID(s string) (int, error) {
	id, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || id <= 0 {
		return 0, fmt.Errorf("invalid --story-id %q: must be a positive integer (see \"skylight story list\")", s)
	}
	return id, nil
}

// parseStoryPosition converts --position to whole seconds. It accepts plain
// seconds ("90") or a Go duration ("90s", "1m30s"); empty means the start.
func parseStoryPosition(s string) (int, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	if n, err := strconv.Atoi(s); err == nil {
		if n < 0 {
			return 0, errors.New("--position must not be negative")
		}
		return n, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, fmt.Errorf("invalid --position %q: use seconds (90) or a duration (1m30s)", s)
	}
	if d < 0 {
		return 0, errors.New("--position must not be negative")
	}
	return int(d / time.Second), nil
}

// formatStoryDuration renders seconds as m:ss (minutes may exceed 59).
func formatStoryDuration(seconds int) string {
	return fmt.Sprintf("%d:%02d", seconds/60, seconds%60)
}

func init() {
	storyCmd.AddCommand(storyListCmd)
	storyCmd.AddCommand(storyPlayCmd)

	storyPlayCmd.Flags().StringVar(&storyID, "story-id", "", "Story ID to play (see \"skylight story list\")")
	storyPlayCmd.Flags().StringVar(&storyDeviceID, "device-id", "", "Buddy device ID (default: the frame's only Buddy)")
	storyPlayCmd.Flags().StringVar(&storyPosition, "position", "", "Start position: seconds (90) or a duration (1m30s); default the start")
	storyPlayCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview without making API calls")
	markFlagRequired(storyPlayCmd, "story-id")
}
