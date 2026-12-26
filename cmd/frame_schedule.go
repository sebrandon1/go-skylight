package cmd

import (
	"context"
	"fmt"
	"strings"

	"github.com/sebrandon1/go-skylight/lib"
	"github.com/spf13/cobra"
)

const (
	flagBlockID         = "block-id"
	flagKind            = "kind"
	flagStart           = "start"
	flagEnd             = "end"
	flagDays            = "days"
	flagScheduleLabel   = "label"
	flagEnabled         = "enabled"
	flagLightColor      = "light-color"
	flagLightBrightness = "light-brightness"
)

var (
	scheduleDeviceID        string
	scheduleBlockID         string
	scheduleKind            string
	scheduleStart           string
	scheduleEnd             string
	scheduleDays            []string
	scheduleLabel           string
	scheduleEnabled         bool
	scheduleLightColor      string
	scheduleLightBrightness int
)

var frameScheduleCmd = &cobra.Command{
	Use:   "schedule",
	Short: "Device sleep, OK-to-Wake and screensaver schedules",
	Long: `Manage a device's schedule blocks. Each block is a recurring time window
of one kind:

  sleep        sleep mode: the screen turns off, with an optional nightlight
               (Skylight Buddy only)
  wake         OK-to-Wake light: glows a color until the end time, then
               ends sleep mode (Skylight Buddy only)
  screensaver  when the screensaver may run (Skylight Calendar)

The API rejects sleep and wake blocks on a Calendar with "Device must be a
buddy device".

Schedules are set per device. --device-id is needed only when the frame has
more than one device; "frame devices" lists their IDs and roles. --days takes
sun..sat or the groups daily, weekdays and weekends (default: every day).
The API may reject a block that overlaps another one.

  # Bedtime on school nights, with a dim red nightlight
  skylight frame schedule create --kind sleep --start 19:30 --end 07:00 \
    --days sun,mon,tue,wed,thu --light-color red --light-brightness 20

  # OK-to-Wake: glow green from 7:00 to 7:30 on weekends
  skylight frame schedule create --kind wake --start 07:00 --end 07:30 \
    --days weekends --light-color green

  # Pause a block, then list the device's schedule
  skylight frame schedule update --block-id 42 --enabled=false
  skylight frame schedule list -o table`,
}

var frameScheduleListCmd = &cobra.Command{
	Use:   subList,
	Short: "List a device's schedule blocks",
	RunE: func(cmd *cobra.Command, args []string) error {
		client, deviceID, err := scheduleClient(cmd.Context())
		if err != nil {
			return err
		}
		blocks, err := client.ListSleepScheduleBlocks(cmd.Context(), frameID, deviceID)
		if err != nil {
			return fmt.Errorf("listing schedule blocks: %w", err)
		}
		printOutput(blocks)
		return nil
	},
}

var frameScheduleGetCmd = &cobra.Command{
	Use:   subGet,
	Short: "Get a schedule block",
	RunE: func(cmd *cobra.Command, args []string) error {
		client, deviceID, err := scheduleClient(cmd.Context())
		if err != nil {
			return err
		}
		block, err := client.GetSleepScheduleBlock(cmd.Context(), frameID, deviceID, scheduleBlockID)
		if err != nil {
			return fmt.Errorf("getting schedule block: %w", err)
		}
		printOutput([]lib.SleepScheduleBlock{*block})
		return nil
	},
}

var frameScheduleCreateCmd = &cobra.Command{
	Use:   subCreate,
	Short: "Add a sleep, OK-to-Wake or screensaver block",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}
		data, err := scheduleData(cmd)
		if err != nil {
			return err
		}
		if dryRun {
			printDryRun("create %s block %s on %s", data.Kind, describeScheduleData(data), scheduleDeviceLabel())
			return nil
		}

		client, deviceID, err := scheduleClient(cmd.Context())
		if err != nil {
			return err
		}
		block, err := client.CreateSleepScheduleBlock(cmd.Context(), frameID, deviceID, data)
		if err != nil {
			return fmt.Errorf("creating schedule block: %w", err)
		}
		printOutput([]lib.SleepScheduleBlock{*block})
		return nil
	},
}

var frameScheduleUpdateCmd = &cobra.Command{
	Use:   subUpdate,
	Short: "Update a schedule block",
	Long: `Update a schedule block. Only the flags you pass are sent. Pass an empty
value (--end "", --label "", --light-color "") to clear that field. --days
replaces the block's days.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}
		data, err := scheduleData(cmd)
		if err != nil {
			return err
		}
		if dryRun {
			printDryRun("update schedule block %s on %s", scheduleBlockID, scheduleDeviceLabel())
			return nil
		}

		client, deviceID, err := scheduleClient(cmd.Context())
		if err != nil {
			return err
		}
		block, err := client.UpdateSleepScheduleBlock(cmd.Context(), frameID, deviceID, scheduleBlockID, data)
		if err != nil {
			return fmt.Errorf("updating schedule block: %w", err)
		}
		printOutput([]lib.SleepScheduleBlock{*block})
		return nil
	},
}

var frameScheduleDeleteCmd = &cobra.Command{
	Use:   subDelete,
	Short: "Delete a schedule block",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}
		if dryRun {
			printDryRun("delete schedule block %s on %s", scheduleBlockID, scheduleDeviceLabel())
			return nil
		}
		if ok, err := confirmAction(fmt.Sprintf("Delete schedule block %s?", scheduleBlockID)); !ok {
			return err
		}

		client, deviceID, err := scheduleClient(cmd.Context())
		if err != nil {
			return err
		}
		if err := client.DeleteSleepScheduleBlock(cmd.Context(), frameID, deviceID, scheduleBlockID); err != nil {
			return fmt.Errorf("deleting schedule block: %w", err)
		}
		printSuccess("Schedule block deleted successfully")
		return nil
	},
}

// scheduleClient checks --frame-id, logs in and resolves the target device.
func scheduleClient(ctx context.Context) (*lib.Client, string, error) {
	if err := requireFrameID(); err != nil {
		return nil, "", err
	}
	client, err := getClient()
	if err != nil {
		return nil, "", err
	}
	deviceID, err := resolveDeviceID(ctx, client, scheduleDeviceID)
	if err != nil {
		return nil, "", err
	}
	return client, deviceID, nil
}

// scheduleData builds the request from the flags the user set and validates
// it. On update, at least one field must be set.
func scheduleData(cmd *cobra.Command) (lib.SleepScheduleBlockData, error) {
	flags := cmd.Flags()
	data := lib.SleepScheduleBlockData{
		Kind:      strings.ToLower(scheduleKind),
		StartTime: scheduleStart,
	}
	if flags.Changed(flagDays) || cmd.Use == subCreate {
		rule, err := lib.WeeklyRRule(scheduleDays)
		if err != nil {
			return data, err
		}
		data.RRule = rule
	}
	if flags.Changed(flagEnabled) {
		data.Enabled = &scheduleEnabled
	}
	if flags.Changed(flagScheduleLabel) {
		data.Label = &scheduleLabel
	}
	if flags.Changed(flagEnd) {
		data.EndTime = &scheduleEnd
	}
	if flags.Changed(flagLightColor) {
		color := strings.ToLower(scheduleLightColor)
		data.LightColor = &color
	}
	if flags.Changed(flagLightBrightness) {
		data.LightBrightness = &scheduleLightBrightness
	}
	if cmd.Use == subUpdate && data == (lib.SleepScheduleBlockData{}) {
		return data, fmt.Errorf("nothing to update: pass --%s, --%s, --%s, --%s, --%s, --%s, --%s or --%s",
			flagKind, flagStart, flagEnd, flagDays, flagScheduleLabel, flagEnabled, flagLightColor, flagLightBrightness)
	}
	return data, data.Validate()
}

// describeScheduleData summarizes a block for --dry-run, e.g.
// "19:30-07:00 weekdays".
func describeScheduleData(d lib.SleepScheduleBlockData) string {
	s := d.StartTime
	if d.EndTime != nil && *d.EndTime != "" {
		s += "-" + *d.EndTime
	}
	return s + " " + scheduleDaysLabel(d.RRule)
}

func scheduleDeviceLabel() string {
	if scheduleDeviceID == "" {
		return "the frame's device"
	}
	return "device " + scheduleDeviceID
}

// rruleDayNames maps RRULE BYDAY codes to the day names --days takes.
var rruleDayNames = map[string]string{
	"SU": "sun", "MO": "mon", "TU": "tue", "WE": "wed", "TH": "thu", "FR": "fri", "SA": "sat",
}

// scheduleDaysLabel renders a weekly rule's days as daily, weekdays,
// weekends or a list such as "mon,wed". Other rules are returned unchanged.
func scheduleDaysLabel(rrule string) string {
	var byDay string
	for part := range strings.SplitSeq(strings.TrimPrefix(rrule, "RRULE:"), ";") {
		if v, ok := strings.CutPrefix(part, "BYDAY="); ok {
			byDay = v
		}
	}
	if byDay == "" {
		return rrule
	}
	codes := strings.Split(byDay, ",")
	set := make(map[string]bool, len(codes))
	names := make([]string, 0, len(codes))
	for _, c := range codes {
		set[c] = true
		if n, ok := rruleDayNames[c]; ok {
			names = append(names, n)
		} else {
			names = append(names, c)
		}
	}
	hasAll := func(want ...string) bool {
		for _, w := range want {
			if !set[w] {
				return false
			}
		}
		return len(set) == len(want)
	}
	switch {
	case hasAll("SU", "MO", "TU", "WE", "TH", "FR", "SA"):
		return "daily"
	case hasAll("MO", "TU", "WE", "TH", "FR"):
		return "weekdays"
	case hasAll("SA", "SU"):
		return "weekends"
	}
	return strings.Join(names, ",")
}

func init() {
	frameCmd.AddCommand(frameScheduleCmd)
	frameScheduleCmd.AddCommand(frameScheduleListCmd)
	frameScheduleCmd.AddCommand(frameScheduleGetCmd)
	frameScheduleCmd.AddCommand(frameScheduleCreateCmd)
	frameScheduleCmd.AddCommand(frameScheduleUpdateCmd)
	frameScheduleCmd.AddCommand(frameScheduleDeleteCmd)

	for _, c := range frameScheduleCmd.Commands() {
		c.Flags().StringVar(&scheduleDeviceID, flagDeviceID, "", "Device ID (required if the frame has more than one device; see frame devices)")
	}

	kinds := strings.Join(lib.SleepScheduleKinds(), ", ")
	colors := strings.Join(lib.SleepScheduleLightColors(), ", ")
	for _, c := range []*cobra.Command{frameScheduleCreateCmd, frameScheduleUpdateCmd} {
		f := c.Flags()
		f.StringVar(&scheduleKind, flagKind, "", "Block kind: "+kinds)
		f.StringVar(&scheduleStart, flagStart, "", "Start time (HH:MM, 24-hour)")
		f.StringVar(&scheduleEnd, flagEnd, "", "End time (HH:MM, 24-hour); may be earlier than --start for an overnight block")
		f.StringSliceVar(&scheduleDays, flagDays, nil, "Days: sun..sat, daily, weekdays or weekends, comma-separated (default every day)")
		f.StringVar(&scheduleLabel, flagScheduleLabel, "", "Label for the block")
		f.BoolVar(&scheduleEnabled, flagEnabled, true, "Whether the block is active")
		f.StringVar(&scheduleLightColor, flagLightColor, "", "Nightlight or OK-to-Wake color: "+colors)
		f.IntVar(&scheduleLightBrightness, flagLightBrightness, 0, "Light brightness, 0-100")
		f.BoolVar(&dryRun, "dry-run", false, "Preview without making API calls")
	}
	markFlagRequired(frameScheduleCreateCmd, flagKind)
	markFlagRequired(frameScheduleCreateCmd, flagStart)

	for _, c := range []*cobra.Command{frameScheduleGetCmd, frameScheduleUpdateCmd, frameScheduleDeleteCmd} {
		c.Flags().StringVar(&scheduleBlockID, flagBlockID, "", "Schedule block ID (see frame schedule list)")
		markFlagRequired(c, flagBlockID)
	}
	frameScheduleDeleteCmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview without making API calls")
	frameScheduleDeleteCmd.Flags().BoolVar(&yes, "yes", false, "Skip confirmation prompt")
}
