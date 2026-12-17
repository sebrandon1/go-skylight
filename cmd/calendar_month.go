package cmd

import (
	"fmt"
	"time"

	"github.com/sebrandon1/go-skylight/lib"
	"github.com/spf13/cobra"
)

const (
	flagMonth = "month"
	flagWeeks = "weeks"

	monthFlagFormat       = "2006-01"
	defaultMonthViewWeeks = 5
	maxMonthViewWeeks     = 12
)

var (
	calendarMonth      string
	calendarMonthWeeks int
)

// MonthlyCalendarWeek is one Mon-Sun row of the month view.
type MonthlyCalendarWeek struct {
	WeekStart string              `json:"week_start"`
	Days      []WeeklyCalendarDay `json:"days"`
}

// rollingWeeksRange returns the Monday of the week containing now and the
// Monday weeks later. The end is exclusive, matching the API's date_max.
func rollingWeeksRange(now time.Time, weeks int) (start, end time.Time) {
	start = mondayOf(now)
	return start, start.AddDate(0, 0, 7*weeks)
}

// monthGridRange returns the Mon-Sun grid covering every day of the month
// given as YYYY-MM: the Monday on or before the 1st, and the Monday after the
// Sunday on or after the last day. The end is exclusive.
func monthGridRange(month string) (start, end time.Time, err error) {
	first, err := time.Parse(monthFlagFormat, month)
	if err != nil {
		return time.Time{}, time.Time{}, fmt.Errorf("invalid month %q: use YYYY-MM format", month)
	}
	last := first.AddDate(0, 1, -1)
	return mondayOf(first), mondayOf(last).AddDate(0, 0, 7), nil
}

// buildCalendarMonthView buckets events into Mon-Sun weeks from start
// (a Monday) up to end (exclusive, also a Monday).
func buildCalendarMonthView(events []lib.CalendarEvent, start, end time.Time) []MonthlyCalendarWeek {
	var weeks []MonthlyCalendarWeek
	for monday := start; monday.Before(end); monday = monday.AddDate(0, 0, 7) {
		weeks = append(weeks, MonthlyCalendarWeek{
			WeekStart: monday.Format(lib.DateFormat),
			Days:      buildCalendarWeeklyView(events, monday),
		})
	}
	return weeks
}

// frameNow returns the current time in the frame's timezone, falling back to
// the local timezone when the frame has none or it is unknown.
func frameNow(tz string) time.Time {
	now := time.Now()
	if tz == "" {
		return now
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return now
	}
	return now.In(loc)
}

var calendarMonthCmd = &cobra.Command{
	Use:   "month",
	Short: "Show a month view of calendar events in Mon-Sun weeks",
	Long: `Show calendar events as Mon-Sun weeks.

By default the view starts with the current week (in the frame's timezone)
and runs for --weeks weeks, like Skylight's own month view. With --month
YYYY-MM it shows that calendar month instead, from the week holding the 1st
through the week holding the last day.

Weather is not shown: the Skylight API does not return weather data.

  skylight calendar month
  skylight calendar month --weeks 6
  skylight calendar month --month 2027-02 --output table`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}

		var start, end time.Time
		if cmd.Flags().Changed(flagMonth) {
			var err error
			start, end, err = monthGridRange(calendarMonth)
			if err != nil {
				return err
			}
		} else if calendarMonthWeeks < 1 || calendarMonthWeeks > maxMonthViewWeeks {
			return fmt.Errorf("--weeks must be between 1 and %d", maxMonthViewWeeks)
		}

		client, err := getClient()
		if err != nil {
			return err
		}

		ctx := cmd.Context()
		frame, err := getFrameOrFail(ctx, client, frameID)
		if err != nil {
			return err
		}

		if start.IsZero() {
			start, end = rollingWeeksRange(frameNow(frame.TimeZone), calendarMonthWeeks)
		}

		events, err := client.ListCalendarEvents(
			ctx,
			frameID,
			start.Format(lib.DateFormat),
			end.Format(lib.DateFormat), // date_max is exclusive
			frame.TimeZone,
		)
		if err != nil {
			return fmt.Errorf("listing calendar events: %w", err)
		}

		printOutput(buildCalendarMonthView(events, start, end))
		return nil
	},
}

func init() {
	calendarCmd.AddCommand(calendarMonthCmd)
	calendarMonthCmd.Flags().StringVar(&calendarMonth, flagMonth, "", "Show this calendar month (YYYY-MM) as full Mon-Sun weeks")
	calendarMonthCmd.Flags().IntVar(&calendarMonthWeeks, flagWeeks, defaultMonthViewWeeks, fmt.Sprintf("Number of weeks to show from the current week (1-%d)", maxMonthViewWeeks))
	calendarMonthCmd.MarkFlagsMutuallyExclusive(flagMonth, flagWeeks)
}
