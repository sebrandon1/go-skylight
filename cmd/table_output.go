package cmd

import (
	"fmt"
	"strings"
	"time"

	"github.com/sebrandon1/go-skylight/lib"
)

func printChoresTable(chores []lib.Chore) {
	w := newTableWriter()
	fmt.Fprintln(w, "ID\tTITLE\tSTATUS\tDUE DATE\tDUE TIME\tPOINTS\tASSIGNEE\tFREQUENCY\tINTERVAL\tDAYS\tEND DATE\tLINKED")
	for _, c := range chores {
		freq, interval, days, endDate := "-", "-", "-", "-"
		if c.Recurring {
			freq = c.Frequency
			if c.Interval > 0 {
				interval = fmt.Sprintf("%d", c.Interval)
			}
			if len(c.RecurrenceDays) > 0 {
				days = strings.Join(c.RecurrenceDays, ",")
			}
			if c.EndDate != "" {
				endDate = c.EndDate
			}
		}
		dueTime := "-"
		if c.StartTime != "" {
			dueTime = c.StartTime
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%d\t%s\t%s\t%s\t%s\t%s\t%s\n",
			c.ID, c.Title, c.Status, c.DueDate, dueTime, c.Points, resolveCatName(c.AssigneeID),
			freq, interval, days, endDate, dashIfEmpty(c.LinkedTaskGroupID))
	}
	w.Flush()
}

func printRewardsTable(rewards []lib.Reward) {
	w := newTableWriter()
	fmt.Fprintln(w, "ID\tTITLE\tPOINTS\tEMOJI\tREDEEMED\tCATEGORY")
	for _, r := range rewards {
		redeemed := boolNo
		if r.Redeemed {
			redeemed = boolYes
		}
		fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%s\t%s\n",
			r.ID, r.Title, r.Points, r.EmojiIcon, redeemed, resolveCatName(r.CategoryID))
	}
	w.Flush()
}

func printFramesTable(frames []lib.Frame) {
	w := newTableWriter()
	fmt.Fprintln(w, "ID\tNAME\tTIMEZONE")
	for _, f := range frames {
		fmt.Fprintf(w, "%s\t%s\t%s\n", f.ID, f.Name, f.TimeZone)
	}
	w.Flush()
}

func printCalendarTable(events []lib.CalendarEvent) {
	w := newTableWriter()
	fmt.Fprintln(w, "ID\tTITLE\tSTART\tEND\tALL DAY\tLOCATION")
	for _, e := range events {
		allDay := boolNo
		if e.AllDay {
			allDay = boolYes
		}
		title := e.Title
		if e.EmojiIcon != "" {
			title = e.EmojiIcon + " " + title
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n",
			e.ID, title, e.StartAt, e.EndAt, allDay, dashIfEmpty(e.Location))
	}
	w.Flush()
}

func printCategoriesTable(cats []lib.Category) {
	w := newTableWriter()
	fmt.Fprintln(w, "ID\tNAME\tCOLOR")
	for _, c := range cats {
		fmt.Fprintf(w, "%s\t%s\t%s\n", c.ID, c.Name, c.Color)
	}
	w.Flush()
}

func printChoreStreakTable(stats []ChoreStreakStats) {
	w := newTableWriter()
	fmt.Fprintln(w, "NAME\tCURRENT STREAK\tLONGEST STREAK\tCOMPLETED\tTOTAL\tRATE")
	for _, s := range stats {
		fmt.Fprintf(w, "%s\t%d days\t%d days\t%d\t%d\t%.1f%%\n",
			s.AssigneeName, s.CurrentStreak, s.LongestStreak, s.CompletedChores, s.TotalChores, s.CompletionRate)
	}
	w.Flush()
}

func printChoreWeekTable(days []WeeklyChoreDay) {
	w := newTableWriter()
	fmt.Fprintln(w, "DAY\tDATE\tTITLE\tSTATUS")
	for _, d := range days {
		if len(d.Chores) == 0 {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", d.Day, d.Display, "(no chores)", "—")
			continue
		}
		for i, c := range d.Chores {
			dayCol, dateCol := d.Day, d.Display
			if i > 0 {
				dayCol, dateCol = "", ""
			}
			status := "✗"
			if c.Status == lib.ChoreStatusComplete {
				status = "✓"
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", dayCol, dateCol, c.Title, status)
		}
	}
	w.Flush()
}

func printCalendarWeekTable(days []WeeklyCalendarDay) {
	w := newTableWriter()
	fmt.Fprintln(w, "DAY\tDATE\tTITLE\tTIME\tALL DAY")
	for _, d := range days {
		if len(d.Events) == 0 {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", d.Day, d.Display, "(no events)", "—", "—")
			continue
		}
		for i, e := range d.Events {
			dayCol, dateCol := d.Day, d.Display
			if i > 0 {
				dayCol, dateCol = "", ""
			}
			timeCol := "All day"
			if !e.AllDay {
				timeCol = "—"
				if len(e.StartAt) >= 16 {
					timeCol = e.StartAt[11:16]
				}
			}
			allDayCol := boolNo
			if e.AllDay {
				allDayCol = boolYes
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", dayCol, dateCol, e.Title, timeCol, allDayCol)
		}
	}
	w.Flush()
}

// printCalendarMonthTable prints one week-table section per Mon-Sun week.
func printCalendarMonthTable(weeks []MonthlyCalendarWeek) {
	for i, wk := range weeks {
		if i > 0 {
			fmt.Println()
		}
		fmt.Printf("Week of %s\n", wk.WeekStart)
		printCalendarWeekTable(wk.Days)
	}
}

func printCalendarScheduleTable(days []ScheduleDay) {
	w := newTableWriter()
	fmt.Fprintln(w, "DATE\tTIME\tTITLE\tALL DAY")
	for _, d := range days {
		if len(d.Events) == 0 {
			fmt.Fprintf(w, "%s %s\t%s\t%s\t%s\n", d.Day, d.Display, "(no events)", "—", "—")
			continue
		}
		for i, e := range d.Events {
			dateCol := d.Day + " " + d.Display
			if i > 0 {
				dateCol = ""
			}
			var timeCol string
			if e.AllDay {
				timeCol = "All day"
			} else {
				s := formatScheduleTime(e.StartAt)
				end := formatScheduleTime(e.EndAt)
				if end != "—" && end != s {
					timeCol = s + " – " + end
				} else {
					timeCol = s
				}
			}
			allDayCol := boolNo
			if e.AllDay {
				allDayCol = boolYes
			}
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", dateCol, timeCol, e.Title, allDayCol)
		}
	}
	w.Flush()
}

func formatScheduleTime(s string) string {
	if len(s) >= 19 {
		if t, err := time.Parse("2006-01-02T15:04:05", s[:19]); err == nil {
			return t.Format("3:04 PM")
		}
	}
	if len(s) >= 16 {
		return s[11:16]
	}
	return "—"
}

func printBountiesTable(bounties []lib.Bounty) {
	w := newTableWriter()
	fmt.Fprintln(w, "CHORE ID\tCHORE TITLE\tPOINTS\tDUE DATE\tREWARD ID\tREWARD TITLE")
	for _, b := range bounties {
		fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%s\t%s\n",
			b.Chore.ID, b.Chore.Title, b.Chore.Points, b.Chore.DueDate, b.Reward.ID, b.Reward.Title)
	}
	w.Flush()
}

func printSourceCalendarsTable(cals []lib.SourceCalendar) {
	w := newTableWriter()
	fmt.Fprintln(w, "ID\tNAME\tPROVIDER\tENABLED")
	for _, c := range cals {
		enabled := boolNo
		if c.Enabled {
			enabled = boolYes
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", c.ID, c.Name, c.Provider, enabled)
	}
	w.Flush()
}

func printDevicesTable(devices []lib.Device) {
	w := newTableWriter()
	fmt.Fprintln(w, "ID\tNAME\tONLINE\tBRIGHTNESS\tSLEEP SCHEDULE\tNIGHTLIGHT")
	for _, d := range devices {
		online := boolNo
		if d.Online {
			online = boolYes
		}
		nightlight := boolNo
		if d.Nightlight {
			nightlight = boolYes
		}
		sleepSchedule := fmt.Sprintf("%s-%s", d.SleepsAt, d.WakesAt)
		fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%s\t%s\n", d.ID, d.Name, online, d.Brightness, sleepSchedule, nightlight)
	}
	w.Flush()
}

// printDeviceTabsTable prints one row per device and one column per tab,
// in the order the Skylight app lists them.
func printDeviceTabsTable(configs []lib.DeviceConfig) {
	tabs := lib.HideableTabs()
	w := newTableWriter()
	fmt.Fprintln(w, "DEVICE\t"+strings.ToUpper(strings.Join(tabs, "\t")))
	for _, c := range configs {
		row := make([]string, len(tabs))
		for i, t := range tabs {
			shown, ok := c.Tabs[t]
			switch {
			case !ok:
				row[i] = "-"
			case shown:
				row[i] = "shown"
			default:
				row[i] = "hidden"
			}
		}
		fmt.Fprintf(w, "%s\t%s\n", c.DeviceID, strings.Join(row, "\t"))
	}
	w.Flush()
}

func printAvatarsTable(avatars []lib.Avatar) {
	w := newTableWriter()
	fmt.Fprintln(w, "ID\tNAME\tIMAGE URL")
	for _, a := range avatars {
		fmt.Fprintf(w, "%s\t%s\t%s\n", a.ID, a.Name, a.ImageURL)
	}
	w.Flush()
}

func printColorsTable(colors []lib.Color) {
	w := newTableWriter()
	fmt.Fprintln(w, "NAME\tHEX")
	for _, c := range colors {
		fmt.Fprintf(w, "%s\t%s\n", c.Name, c.Hex)
	}
	w.Flush()
}

func printListsTable(lists []lib.List) {
	w := newTableWriter()
	fmt.Fprintln(w, "ID\tTITLE\tCOLOR\tKIND\tITEMS")
	for _, l := range lists {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%d\n", l.ID, l.Title, l.Color, l.Kind, len(l.Items))
	}
	w.Flush()
}

func printMealCategoriesTable(cats []lib.MealCategory) {
	w := newTableWriter()
	fmt.Fprintln(w, "ID\tNAME\tCOLOR")
	for _, c := range cats {
		fmt.Fprintf(w, "%s\t%s\t%s\n", c.ID, c.Name, c.Color)
	}
	w.Flush()
}

func printRecipesTable(recipes []lib.Recipe) {
	w := newTableWriter()
	fmt.Fprintln(w, "ID\tTITLE\tCATEGORY\tURL")
	for _, r := range recipes {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", r.ID, r.Title, r.MealCategoryID, r.URL)
	}
	w.Flush()
}

func printMealSittingsTable(sittings []lib.MealSitting) {
	w := newTableWriter()
	fmt.Fprintln(w, "ID\tSUMMARY\tDATE\tRECIPE ID\tCATEGORY ID\tPROFILES")
	for _, s := range sittings {
		names := make([]string, len(s.ProfileIDs))
		for i, p := range s.ProfileIDs {
			names[i] = resolveCatName(p)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", s.ID, s.Summary, s.Date, s.RecipeID, s.MealCategoryID, strings.Join(names, ", "))
	}
	w.Flush()
}

func printAlbumsTable(albums []lib.Album) {
	w := newTableWriter()
	fmt.Fprintln(w, "ID\tTITLE\tKIND\tPHOTOS\tVIDEOS")
	for _, a := range albums {
		fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%d\n", a.ID, a.Title, a.Kind, a.PhotosCount, a.VideosCount)
	}
	w.Flush()
}

func printPhotosTable(photos []lib.Photo) {
	w := newTableWriter()
	fmt.Fprintln(w, "ID\tTYPE\tSTATUS\tCREATED")
	for _, p := range photos {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", p.ID, p.AssetType, p.Status, p.CreatedAt)
	}
	w.Flush()
}

func printRoutinesTable(routines []lib.Routine) {
	w := newTableWriter()
	habits := false
	for _, r := range routines {
		if r.Habit != nil {
			habits = true
			break
		}
	}
	if !habits {
		fmt.Fprintln(w, "ID\tTITLE\tTIME OF DAY\tASSIGNEE")
		for _, r := range routines {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", r.ID, r.Title, r.TimeOfDay, resolveCatName(r.AssigneeID))
		}
		w.Flush()
		return
	}
	fmt.Fprintln(w, "ID\tTITLE\tTIME OF DAY\tASSIGNEE\tSTREAK\tLONGEST\tPROGRESS")
	for _, r := range routines {
		streak, longest, progress := "-", "-", "-"
		if h := r.Habit; h != nil {
			streak, longest = fmt.Sprint(h.CurrentStreak), fmt.Sprint(h.LongestStreak)
			if len(h.Progress) > 0 {
				p := h.Progress[0]
				progress = fmt.Sprintf("%d/%d this %s", p.Total, p.Possible, p.Type)
			}
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", r.ID, r.Title, r.TimeOfDay, resolveCatName(r.AssigneeID), streak, longest, progress)
	}
	w.Flush()
}

func printPointsTable(entries []pointEntry) {
	w := newTableWriter()
	fmt.Fprintln(w, "NAME\tBALANCE")
	for _, e := range entries {
		fmt.Fprintf(w, "%s\t%d\n", e.Name, e.Balance)
	}
	w.Flush()
}

func printListItemsTable(items []lib.ListItem) {
	w := newTableWriter()
	fmt.Fprintln(w, "ID\tTITLE\tCOMPLETED\tSTATUS\tPOSITION")
	for _, i := range items {
		completed := boolNo
		if i.Completed {
			completed = boolYes
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%d\n", i.ID, i.Title, completed, i.Status, i.Position)
	}
	w.Flush()
}

func printFeatureBundleTable(bundle map[string]lib.FeatureState) {
	w := newTableWriter()
	fmt.Fprintln(w, "FEATURE\tENABLED")
	for name, state := range bundle {
		enabled := boolNo
		if state.Enabled {
			enabled = boolYes
		}
		fmt.Fprintf(w, "%s\t%s\n", name, enabled)
	}
	w.Flush()
}

func printMessagesTable(messages []lib.Message) {
	w := newTableWriter()
	fmt.Fprintln(w, "ID\tDELIVER AT\tTO\tREPEATS\tTEXT")
	for _, m := range messages {
		to := make([]string, len(m.CategoryIDs))
		for i, id := range m.CategoryIDs {
			to[i] = resolveCatName(id)
		}
		deliverAt, repeats := m.DeliverAt, "-"
		if t, err := time.Parse(time.RFC3339, m.DeliverAt); err == nil {
			deliverAt = t.Local().Format("2006-01-02 15:04")
		}
		if m.RRule != "" {
			repeats = m.RRule
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", m.ID, deliverAt, strings.Join(to, ","), repeats, m.Body)
	}
	w.Flush()
}

// printStoriesTable renders the story catalog. AudioURL is a presigned URL,
// so it is deliberately left out of the table.
func printStoriesTable(stories []lib.Story) {
	w := newTableWriter()
	fmt.Fprintln(w, "ID\tTITLE\tAUTHOR\tNARRATOR\tDURATION")
	for _, s := range stories {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n",
			s.ID, s.Title, dashIfEmpty(s.Author), dashIfEmpty(s.Narrator), formatStoryDuration(s.DurationSeconds))
	}
	w.Flush()
}

func printSleepScheduleTable(blocks []lib.SleepScheduleBlock) {
	w := newTableWriter()
	fmt.Fprintln(w, "ID\tKIND\tENABLED\tDAYS\tSTART\tEND\tLIGHT\tLABEL")
	for _, b := range blocks {
		enabled := boolNo
		if b.Enabled {
			enabled = boolYes
		}
		light := dashIfEmpty(b.LightColor)
		if b.LightBrightness != nil {
			light = fmt.Sprintf("%s %d%%", light, *b.LightBrightness)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n", b.ID, b.Kind, enabled, scheduleDaysLabel(b.RRule),
			b.StartTime, dashIfEmpty(b.EndTime), light, dashIfEmpty(b.Label))
	}
	w.Flush()
}

// printMembersTable lists members by user ID, the ID that --member-id takes.
func printMembersTable(members []lib.Member) {
	w := newTableWriter()
	fmt.Fprintln(w, "ID\tEMAIL\tROLE\tSTATUS\tOWNER")
	for _, m := range members {
		id, email, owner := m.ID, m.Email, boolNo
		if id == "" {
			id = "-"
		}
		if email == "" {
			email = "-"
		}
		if m.IsOwner {
			owner = boolYes
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", id, email, m.Role, m.Status, owner)
	}
	w.Flush()
}

func printBuddyCharacterTable(ch *lib.BuddyCharacter) {
	w := newTableWriter()
	fmt.Fprintln(w, "SETTING\tVALUE")
	fmt.Fprintf(w, "%s\t%s\n", flagBuddyKind, ch.Kind)
	fmt.Fprintf(w, "%s\t%s\n", flagBuddyColor, ch.Color)
	fmt.Fprintf(w, "%s\t%s\n", flagBuddyHat, ch.HatKind)
	fmt.Fprintf(w, "%s\t%s\n", flagBuddyShirt, ch.ShirtKind)
	fmt.Fprintf(w, "%s\t%s\n", flagBuddyPants, ch.PantsKind)
	fmt.Fprintf(w, "%s\t%s\n", flagBuddyShoes, ch.ShoesKind)
	w.Flush()
}

func printBuddyAccessoriesTable(acc *lib.BuddyAccessories) {
	w := newTableWriter()
	fmt.Fprintln(w, "ID\tKIND\tKEY\tUNLOCKED\tSEASONAL\tREDEEMABLE")
	for _, a := range acc.Accessories {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n", a.ID, a.Kind, a.Key,
			enabledLabel(a.Unlocked), enabledLabel(a.Seasonal), enabledLabel(a.Redeemable))
	}
	w.Flush()
	fmt.Printf("\nStar balance: %d (lifetime earned: %d)\n",
		acc.RewardPoints.CurrentPointBalance, acc.RewardPoints.LifetimePointsEarned)
	if acc.AccessoryPointValue != nil {
		fmt.Printf("Accessory price: %d stars\n", *acc.AccessoryPointValue)
	}
}

func printBuddyRewardPointsTable(p *lib.BuddyRewardPoints) {
	w := newTableWriter()
	fmt.Fprintln(w, "CATEGORY\tBALANCE\tLIFETIME EARNED")
	fmt.Fprintf(w, "%d\t%d\t%d\n", p.CategoryID, p.CurrentPointBalance, p.LifetimePointsEarned)
	w.Flush()
}
