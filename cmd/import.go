package cmd

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sebrandon1/go-skylight/lib"
	"github.com/spf13/cobra"
)

var (
	importFile         string
	importDryRun       bool
	importResources    string
	importSkipExisting bool
)

// importWorkerCount bounds how many items within a single resource type are
// created concurrently during import.
const importWorkerCount = 5

// parallelImport runs fn for each item in items using a bounded pool of
// importWorkerCount goroutines, aggregating each call's (total, failed)
// counts. Item order in stderr output is not preserved.
func parallelImport[T any](items []T, fn func(T) (total, failed int)) (total, failed int) {
	type result struct{ total, failed int }
	results := make(chan result, len(items))
	sem := make(chan struct{}, importWorkerCount)
	for _, item := range items {
		sem <- struct{}{}
		go func(item T) {
			var t, f int
			defer func() {
				if r := recover(); r != nil {
					fmt.Fprintf(os.Stderr, "panic in import goroutine: %v\n", r)
					t, f = 0, 1
				}
				results <- result{t, f}
				<-sem
			}()
			t, f = fn(item)
		}(item)
	}
	for range items {
		r := <-results
		total += r.total
		failed += r.failed
	}
	return total, failed
}

var importCmd = &cobra.Command{
	Use:   "import",
	Short: "Restore frame data from an export file",
	Long: `Restore frame data from a JSON file produced by the export command.

Each resource type is created in the target frame. IDs from the source frame are
ignored — new IDs are assigned by the API. Use --resources to import only specific
types. Use --dry-run to preview what would be created without making API calls.

Recurring chores are recreated once per series with their recurrence rule, starting
from the first exported occurrence on or after today that isn't done yet. If the
backup has none (for example, it is older than --days), the series starts on its
latest exported occurrence, so past dates may show as late. Series that have
already ended and completed one-off chores are skipped. Running import
twice creates everything twice.

Importing into a different frame than the export came from remaps people by
label: each assignee or category ID in chores, rewards, routines, calendar events
and bounties is replaced with the ID of the category on the target frame that has
the same label (exact match; target categories are never renamed or deleted), and
meal sittings are linked to the recipes created in the same run. Categories that
exist only in the export are created when --resources includes categories;
otherwise the import stops before writing anything and lists the unmatched
labels or unknown category IDs. The export must include categories for this. Meal categories are not
remapped. --dry-run prints the mapping and any unmatched labels.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireFrameID(); err != nil {
			return err
		}

		raw, err := os.ReadFile(importFile)
		if err != nil {
			return fmt.Errorf("reading %s: %w", importFile, err)
		}

		var data ExportData
		if err := json.Unmarshal(raw, &data); err != nil {
			return fmt.Errorf("parsing export file: %w", err)
		}

		resources, err := parseResourceFilter(importResources, allExportResources)
		if err != nil {
			return err
		}
		want := toWantMap(resources)
		if want[exportResourceCalendar] {
			data.CalendarEvents = eventsToImport(data.CalendarEvents)
		}

		// Never before the export's own date: a machine clock behind the
		// frame's would otherwise bring back series that ended the day before.
		today := time.Now().Format(lib.DateFormat)
		if t, err := time.Parse(time.RFC3339, data.ExportedAt); err == nil {
			today = max(today, t.Format(lib.DateFormat))
		}
		if importDryRun && !importSkipExisting && !isCrossFrame(data) {
			runImportDryRun(data, want, today)
			return nil
		}

		client, err := getClient()
		if err != nil {
			return err
		}
		if importDryRun {
			return runImportDryRunOnFrame(cmd.Context(), client, data, want, today, importSkipExisting)
		}
		return runImport(cmd.Context(), client, data, want, today, importSkipExisting)
	},
}

func runImportDryRun(data ExportData, want map[string]bool, today string) {
	printImportPreview(data, want, today, nil)
}

// runImportDryRunOnFrame previews an import that needs to read the target
// frame, to skip what is already on it and/or to remap categories. It changes
// nothing.
func runImportDryRunOnFrame(ctx context.Context, client *lib.Client, data ExportData, want map[string]bool, today string, skipExisting bool) error {
	var skipped map[string]int
	if skipExisting {
		existing, err := fetchExistingSets(ctx, client, data, want)
		if err != nil {
			return err
		}
		skipped = countExisting(data, existing, today)
	}
	printImportPreview(data, want, today, skipped)
	if !isCrossFrame(data) {
		return nil
	}
	plan, err := planCategoryRemap(ctx, client, data, want)
	if err != nil {
		return err
	}
	plan.print()
	return plan.check(want)
}

// countExisting reports, per resource, how many exported items a real import
// would skip. Each match mirrors the skip check in that resource's import
// function. Photos are always created, so they are never counted.
func countExisting(data ExportData, existing existingSets, today string) map[string]int {
	creates, _ := choresToImport(data.Chores, today)
	return map[string]int{
		exportResourceChores:  countMatching(creates, func(d lib.ChoreData) bool { return existing.chores[d.Title] }),
		exportResourceRewards: countMatching(data.Rewards, func(r lib.Reward) bool { return existing.rewards[r.Title] }),
		exportResourceLists:   countMatching(data.Lists, func(l lib.List) bool { return existing.lists[l.Title] }),
		exportResourceRecipes: countMatching(data.Recipes, func(r lib.Recipe) bool { return existing.recipes[r.Title] }),
		exportResourceSittings: countMatching(data.MealSittings, func(s lib.MealSitting) bool {
			return existing.sittings[sittingKey(s.Summary, s.Date)]
		}),
		exportResourceCalendar: countMatching(data.CalendarEvents, func(e lib.CalendarEvent) bool {
			return existing.events[eventKey(e.Title, e.StartAt)]
		}),
		exportResourceRoutines: countMatching(data.Routines, func(r lib.Routine) bool { return existing.routines[r.Title] }),
		exportResourceBounties: countMatching(data.Bounties, func(b lib.Bounty) bool { return existing.chores[b.Chore.Title] }),
	}
}

func countMatching[T any](items []T, match func(T) bool) int {
	n := 0
	for _, item := range items {
		if match(item) {
			n++
		}
	}
	return n
}

// printImportPreview prints what an import would create, leaving out the
// per-resource counts in skipped.
func printImportPreview(data ExportData, want map[string]bool, today string, skipped map[string]int) {
	chores, _ := choresToImport(data.Chores, today)
	counts := map[string]int{
		exportResourceChores:     len(chores),
		exportResourceRewards:    len(data.Rewards),
		exportResourceLists:      len(data.Lists),
		exportResourceRecipes:    len(data.Recipes),
		exportResourceSittings:   len(data.MealSittings),
		exportResourceCalendar:   len(data.CalendarEvents),
		exportResourceRoutines:   len(data.Routines),
		exportResourceBounties:   len(data.Bounties),
		exportResourceCategories: len(data.Categories),
		exportResourcePhotos:     len(data.Photos),
	}
	fmt.Printf("Dry run — would import into frame %s:\n", frameID)
	for _, r := range allExportResources {
		if r == exportResourceBounties && !shouldImportBounties(want) {
			continue
		}
		if want[r] && r != exportResourceCategories {
			fmt.Printf("  %-10s %d items", r, counts[r]-skipped[r])
			if skipped[r] > 0 {
				fmt.Printf(" (%d already on the frame)", skipped[r])
			}
			fmt.Println()
		}
	}
}

// shouldImportBounties reports whether bounties need their own import step. A
// bounty is only a pairing of a chore and a reward, so when both of those are
// imported the pair already exists and importing it again would duplicate it.
func shouldImportBounties(want map[string]bool) bool {
	return want[exportResourceBounties] && (!want[exportResourceChores] || !want[exportResourceRewards])
}

// titlesOf builds a set of titles from a slice using the provided accessor.
func titlesOf[T any](items []T, title func(T) string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, item := range items {
		m[title(item)] = true
	}
	return m
}

type existingSets struct {
	rewards  map[string]bool
	chores   map[string]bool
	lists    map[string]bool
	recipes  map[string]bool
	routines map[string]bool
	sittings map[string]bool
	events   map[string]bool
	// recipeIDs maps a recipe title to its ID on the frame.
	recipeIDs map[string]string
}

func sittingKey(summary, date string) string { return summary + "|" + date }

// eventKey compares start times in UTC, so the same instant matches whichever
// offset the export and the frame used.
func eventKey(title, startAt string) string {
	if t, err := time.Parse(time.RFC3339, startAt); err == nil {
		startAt = t.UTC().Format(time.RFC3339)
	}
	return title + "|" + startAt
}

// dateSpan returns the earliest and latest YYYY-MM-DD prefix among dates.
func dateSpan(dates []string) (earliest, latest string) {
	for _, d := range dates {
		if len(d) < len(lib.DateFormat) {
			continue
		}
		day := d[:len(lib.DateFormat)]
		if earliest == "" || day < earliest {
			earliest = day
		}
		if day > latest {
			latest = day
		}
	}
	return earliest, latest
}

func addDays(day string, n int) string {
	t, err := time.Parse(lib.DateFormat, day)
	if err != nil {
		return day
	}
	return t.AddDate(0, 0, n).Format(lib.DateFormat)
}

// existingChoreTitles returns titles of chores from the earliest exported chore
// through the next year, including up-for-grabs chores, which the plain query
// leaves out. The window reaches back because open chores from the past are
// imported too, and must still match the ones already on the frame.
func existingChoreTitles(ctx context.Context, client *lib.Client, data ExportData) (map[string]bool, error) {
	dates := make([]string, 0, len(data.Chores)+len(data.Bounties))
	for _, c := range data.Chores {
		dates = append(dates, c.DueDate)
	}
	for _, b := range data.Bounties {
		dates = append(dates, b.Chore.DueDate)
	}
	earliest, latest := dateSpan(dates)

	now := time.Now()
	after, before := now.Format(lib.DateFormat), now.AddDate(1, 0, 0).Format(lib.DateFormat)
	if earliest != "" {
		after, before = min(after, earliest), max(before, latest)
	}
	opts := lib.ChoreListOptions{After: after, Before: before}
	chores, err := client.ListChores(ctx, frameID, opts)
	if err != nil {
		return nil, err
	}
	opts.UpForGrabs = true
	grabs, err := client.ListChores(ctx, frameID, opts)
	if err != nil {
		return nil, err
	}
	return titlesOf(append(chores, grabs...), func(c lib.Chore) string { return c.Title }), nil
}

func existingSittingKeys(ctx context.Context, client *lib.Client, sittings []lib.MealSitting) (map[string]bool, error) {
	dates := make([]string, len(sittings))
	for i, s := range sittings {
		dates[i] = s.Date
	}
	earliest, latest := dateSpan(dates)
	if earliest == "" {
		return nil, nil
	}
	found, err := client.ListMealSittings(ctx, frameID, lib.MealSittingListOptions{DateMin: earliest, DateMax: addDays(latest, 1)})
	if err != nil {
		return nil, err
	}
	return titlesOf(found, func(s lib.MealSitting) string { return sittingKey(s.Summary, s.Date) }), nil
}

func existingEventKeys(ctx context.Context, client *lib.Client, events []lib.CalendarEvent) (map[string]bool, error) {
	dates := make([]string, len(events))
	for i, e := range events {
		dates[i] = e.StartAt
	}
	earliest, latest := dateSpan(dates)
	if earliest == "" {
		return nil, nil
	}
	frame, err := getFrameOrFail(ctx, client, frameID)
	if err != nil {
		return nil, err
	}
	// One day of padding each way, since export times may be in another offset.
	found, err := client.ListCalendarEvents(ctx, frameID, addDays(earliest, -1), addDays(latest, 1), frame.TimeZone)
	if err != nil {
		return nil, err
	}
	return titlesOf(found, func(e lib.CalendarEvent) string { return eventKey(e.Title, e.StartAt) }), nil
}

// fetchExistingSets looks up what is already on the frame for each resource
// being imported. Any failed lookup is returned, because continuing without it
// would create duplicates of everything that lookup should have found.
func fetchExistingSets(ctx context.Context, client *lib.Client, data ExportData, want map[string]bool) (existingSets, error) {
	var s existingSets
	lookups := []struct {
		name   string
		needed bool
		run    func() error
	}{
		{exportResourceRewards, want[exportResourceRewards], func() (err error) {
			var rs []lib.Reward
			rs, err = client.ListRewards(ctx, frameID)
			s.rewards = titlesOf(rs, func(r lib.Reward) string { return r.Title })
			return err
		}},
		{exportResourceChores, want[exportResourceChores] || want[exportResourceBounties], func() (err error) {
			s.chores, err = existingChoreTitles(ctx, client, data)
			return err
		}},
		{exportResourceLists, want[exportResourceLists], func() (err error) {
			var ls []lib.List
			ls, err = client.ListLists(ctx, frameID)
			s.lists = titlesOf(ls, func(l lib.List) string { return l.Title })
			return err
		}},
		{exportResourceRecipes, want[exportResourceRecipes], func() (err error) {
			var rs []lib.Recipe
			rs, err = client.ListRecipes(ctx, frameID)
			s.recipes = titlesOf(rs, func(r lib.Recipe) string { return r.Title })
			s.recipeIDs = make(map[string]string, len(rs))
			for _, r := range rs {
				s.recipeIDs[r.Title] = r.ID
			}
			return err
		}},
		{exportResourceRoutines, want[exportResourceRoutines], func() (err error) {
			var rs []lib.Routine
			rs, err = client.ListRoutines(ctx, frameID)
			s.routines = titlesOf(rs, func(r lib.Routine) string { return r.Title })
			return err
		}},
		{exportResourceSittings, want[exportResourceSittings], func() (err error) {
			s.sittings, err = existingSittingKeys(ctx, client, data.MealSittings)
			return err
		}},
		{exportResourceCalendar, want[exportResourceCalendar], func() (err error) {
			s.events, err = existingEventKeys(ctx, client, data.CalendarEvents)
			return err
		}},
	}
	for _, l := range lookups {
		if !l.needed {
			continue
		}
		if err := l.run(); err != nil {
			return existingSets{}, fmt.Errorf("checking existing %s: %w", l.name, err)
		}
	}
	return s, nil
}

func runImport(ctx context.Context, client *lib.Client, data ExportData, want map[string]bool, today string, skipExisting bool) error {
	cross := isCrossFrame(data)
	data, err := remapForTargetFrame(ctx, client, data, want)
	if err != nil {
		return err
	}

	var existing existingSets
	if skipExisting {
		var err error
		if existing, err = fetchExistingSets(ctx, client, data, want); err != nil {
			return err
		}
	}

	recipeTotal, recipeFailed := importRecipesFirst(ctx, client, &data, want, existing, cross)

	type importFn = func() (int, int)
	var tasks []importFn

	if want[exportResourceRewards] {
		tasks = append(tasks, func() (int, int) { return importRewards(ctx, client, data.Rewards, existing.rewards) })
	}
	if want[exportResourceChores] {
		tasks = append(tasks, func() (int, int) { return importChores(ctx, client, data.Chores, today, existing.chores) })
	}
	if want[exportResourceLists] {
		tasks = append(tasks, func() (int, int) { return importLists(ctx, client, data.Lists, existing.lists) })
	}
	if want[exportResourceSittings] {
		tasks = append(tasks, func() (int, int) { return importSittings(ctx, client, data.MealSittings, existing.sittings) })
	}
	if want[exportResourceCalendar] {
		tasks = append(tasks, func() (int, int) { return importCalendarEvents(ctx, client, data.CalendarEvents, existing.events) })
	}
	if want[exportResourceRoutines] {
		tasks = append(tasks, func() (int, int) { return importRoutines(ctx, client, data.Routines, existing.routines) })
	}
	if shouldImportBounties(want) {
		tasks = append(tasks, func() (int, int) { return importBounties(ctx, client, data.Bounties, existing.chores) })
	} else if want[exportResourceBounties] && len(data.Bounties) > 0 {
		fmt.Fprintf(os.Stderr, "Skipping %d bounties (their chores and rewards are imported directly)\n", len(data.Bounties))
	}
	if want[exportResourcePhotos] {
		tasks = append(tasks, func() (int, int) { return importPhotos(ctx, client, data.Photos) })
	}

	total, failed := parallelImport(tasks, func(fn importFn) (int, int) { return fn() })
	total, failed = total+recipeTotal, failed+recipeFailed

	printSuccessf("Imported %d/%d items successfully.\n", total-failed, total)
	if failed > 0 {
		return newPartialError(total-failed, total, fmt.Errorf("%d/%d items failed to import", failed, total))
	}
	return nil
}

// importRecipesFirst imports recipes ahead of everything else so that, across
// frames, sittings can be linked to the recipes created here.
func importRecipesFirst(ctx context.Context, client *lib.Client, data *ExportData, want map[string]bool, existing existingSets, cross bool) (total, failed int) {
	recipeIDs := &sync.Map{}
	if want[exportResourceRecipes] {
		total, failed = importRecipesMapped(ctx, client, data.Recipes, existing.recipes, existing.recipeIDs, recipeIDs)
	}
	if cross && want[exportResourceSittings] {
		data.MealSittings = remapSittingRecipes(data.MealSittings, recipeIDs)
	}
	return total, failed
}

func importRewards(ctx context.Context, client *lib.Client, rewards []lib.Reward, existing map[string]bool) (total, failed int) {
	return parallelImport(rewards, func(r lib.Reward) (int, int) {
		if existing[r.Title] {
			fmt.Fprintf(os.Stderr, "Skipping existing reward %q\n", r.Title)
			return 0, 0
		}
		categoryID, err := rewardCategoryID(r)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error creating reward %q: %v\n", r.Title, err)
			return 1, 1
		}
		data := lib.RewardData{
			Title:               r.Title,
			Points:              r.Points,
			EmojiIcon:           r.EmojiIcon,
			Description:         r.Description,
			RespawnOnRedemption: &r.RespawnOnRedemption,
			CategoryIDs:         []int{categoryID},
		}
		if _, err := client.CreateReward(ctx, frameID, data); err != nil {
			fmt.Fprintf(os.Stderr, "Error creating reward %q: %v\n", r.Title, err)
			return 1, 1
		}
		return 1, 0
	})
}

// rewardCategoryID returns the reward's category. The API requires one and
// takes it as a number.
func rewardCategoryID(r lib.Reward) (int, error) {
	if r.CategoryID == "" {
		return 0, errors.New("no category in export; skipping")
	}
	id, err := strconv.Atoi(r.CategoryID)
	if err != nil {
		return 0, fmt.Errorf("category ID %q is not a number", r.CategoryID)
	}
	return id, nil
}

// importChores skips chores with Routine == true: a routine is a chore, so
// it appears in both the plain chore export and the routine export, and
// importRoutines already handles it separately. Without this, a round-trip
// export/import would create each routine twice -- once as a plain
// non-recurring chore, once as the correct routine.
func importChores(ctx context.Context, client *lib.Client, chores []lib.Chore, today string, existing map[string]bool) (total, failed int) {
	creates, routines := choresToImport(chores, today)
	for _, title := range routines {
		fmt.Fprintf(os.Stderr, "Skipping routine chore %q (import routines separately with --resources routines)\n", title)
	}
	return parallelImport(creates, func(d lib.ChoreData) (int, int) {
		if existing[d.Title] {
			fmt.Fprintf(os.Stderr, "Skipping existing chore %q\n", d.Title)
			return 0, 0
		}
		create := client.CreateChore
		if d.UpForGrabs {
			create = client.CreateUpForGrabsChore
		}
		if _, err := create(ctx, frameID, d); err != nil {
			fmt.Fprintf(os.Stderr, "Error creating chore %q: %v\n", d.Title, err)
			return 1, 1
		}
		return 1, 0
	})
}

// choresToImport turns exported chore rows, one per occurrence, into the chores
// to create: one per recurring series still running on today, and one per
// non-recurring row that is not complete or skipped. It also returns the title
// of each routine series, which importRoutines creates instead.
func choresToImport(chores []lib.Chore, today string) (creates []lib.ChoreData, routines []string) {
	series := map[string][]lib.Chore{}
	var order []string
	routineSeen := map[string]bool{}
	for i, c := range chores {
		base, _, _ := strings.Cut(c.ID, "-")
		if base == "" {
			base = "#" + strconv.Itoa(i)
		}
		switch {
		case c.Routine:
			if !routineSeen[base] {
				routineSeen[base] = true
				routines = append(routines, c.Title)
			}
		case len(c.RecurrenceSet) > 0:
			if _, ok := series[base]; !ok {
				order = append(order, base)
			}
			series[base] = append(series[base], c)
		case !isDone(c):
			creates = append(creates, choreData(c))
		}
	}
	for _, base := range order {
		if d, ok := seriesChore(series[base], today); ok {
			creates = append(creates, d)
		}
	}
	return creates, routines
}

// seriesChore recreates a recurring series from its exported occurrences, or
// reports false if its UNTIL date has passed. It starts on the first occurrence
// on or after today that isn't done, else the latest one: a real occurrence
// keeps INTERVAL>1 rules in phase, and not starting earlier avoids recreating
// past occurrences.
func seriesChore(rows []lib.Chore, today string) (lib.ChoreData, bool) {
	until := ruleUntil(rows[0].RecurrenceSet)
	if until != "" && until < today {
		return lib.ChoreData{}, false
	}
	var next, latest string
	for _, c := range rows {
		if c.DueDate >= today && !isDone(c) && (next == "" || c.DueDate < next) {
			next = c.DueDate
		}
		latest = max(latest, c.DueDate)
	}
	d := choreData(rows[0])
	d.DueDate = cmp.Or(next, latest)
	d.RecurringUntil = until
	return d, true
}

func isDone(c lib.Chore) bool {
	return c.Status == lib.ChoreStatusComplete || c.Status == lib.ChoreStatusSkipped
}

func choreData(c lib.Chore) lib.ChoreData {
	return lib.ChoreData{
		Title:           c.Title,
		Description:     c.Description,
		DueDate:         c.DueDate,
		StartTime:       c.StartTime,
		EmojiIcon:       c.EmojiIcon,
		Points:          c.Points,
		AssigneeID:      c.AssigneeID,
		UpForGrabs:      c.UpForGrabs,
		RecurrenceSet:   c.RecurrenceSet,
		RenewalUnit:     c.RenewalUnit,
		RenewalInterval: c.RenewalInterval,
	}
}

var untilRe = regexp.MustCompile(`UNTIL=(\d{4})(\d{2})(\d{2})`)

// ruleUntil returns the rule's UNTIL as YYYY-MM-DD, or "" if it has none. The
// API needs the end date as recurring_until too, and older exports don't carry it.
func ruleUntil(set []string) string {
	for _, line := range set {
		if m := untilRe.FindStringSubmatch(line); m != nil {
			return m[1] + "-" + m[2] + "-" + m[3]
		}
	}
	return ""
}

// importLists parallelizes across lists, but each list's own items are
// created sequentially after it (AddListItem depends on the parent list's
// freshly assigned ID), so items are never parallelized against each other.
// The API ignores position on create and appends each item to the end of its
// section, so items are created in position order.
func importLists(ctx context.Context, client *lib.Client, lists []lib.List, existing map[string]bool) (total, failed int) {
	return parallelImport(lists, func(l lib.List) (int, int) {
		if existing[l.Title] {
			fmt.Fprintf(os.Stderr, "Skipping existing list %q\n", l.Title)
			return 0, 0
		}
		t, f := 1, 0
		created, err := client.CreateList(ctx, frameID, lib.ListData{Title: l.Title, Color: l.Color, Kind: l.Kind, HideFromFrame: &l.HideFromFrame})
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error creating list %q: %v\n", l.Title, err)
			return t, 1
		}
		items := slices.Clone(l.Items)
		slices.SortStableFunc(items, func(a, b lib.ListItem) int { return cmp.Compare(a.Position, b.Position) })
		for _, item := range items {
			t++
			if _, err := client.AddListItem(ctx, frameID, created.ID, lib.ListItemData{Title: item.Title, Completed: &item.Completed, Section: item.Section}); err != nil {
				fmt.Fprintf(os.Stderr, "Error adding item %q to list %q: %v\n", item.Title, l.Title, err)
				f++
			}
		}
		return t, f
	})
}

func importRecipes(ctx context.Context, client *lib.Client, recipes []lib.Recipe, existing map[string]bool) (total, failed int) {
	return importRecipesMapped(ctx, client, recipes, existing, nil, nil)
}

// importRecipesMapped is importRecipes that also records, in ids, the target
// frame's ID for each exported recipe ID: the new recipe's, or for a skipped
// one the existing recipe's from existingIDs.
func importRecipesMapped(ctx context.Context, client *lib.Client, recipes []lib.Recipe, existing map[string]bool, existingIDs map[string]string, ids *sync.Map) (total, failed int) {
	record := func(oldID, newID string) {
		if ids != nil && oldID != "" && newID != "" {
			ids.Store(oldID, newID)
		}
	}
	return parallelImport(recipes, func(r lib.Recipe) (int, int) {
		if existing[r.Title] {
			fmt.Fprintf(os.Stderr, "Skipping existing recipe %q\n", r.Title)
			record(r.ID, existingIDs[r.Title])
			return 0, 0
		}
		created, err := client.CreateRecipe(ctx, frameID, lib.RecipeData{Title: r.Title, Description: r.Description, Ingredients: r.Ingredients, URL: r.URL, MealCategoryID: r.MealCategoryID})
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error creating recipe %q: %v\n", r.Title, err)
			return 1, 1
		}
		record(r.ID, created.ID)
		return 1, 0
	})
}

func importSittings(ctx context.Context, client *lib.Client, sittings []lib.MealSitting, existing map[string]bool) (total, failed int) {
	return parallelImport(sittings, func(s lib.MealSitting) (int, int) {
		if existing[sittingKey(s.Summary, s.Date)] {
			fmt.Fprintf(os.Stderr, "Skipping existing meal sitting %q on %s\n", s.Summary, s.Date)
			return 0, 0
		}
		data := lib.MealSittingData{Summary: s.Summary, RecipeID: s.RecipeID, MealCategoryID: s.MealCategoryID, Date: s.Date, ProfileIDs: s.ProfileIDs}
		// A sitting takes its name from the recipe. The API rejects a summary
		// sent alongside one with 422 "must be blank".
		if data.RecipeID != "" {
			data.Summary = ""
		}
		if _, err := client.CreateMealSitting(ctx, frameID, data); err != nil {
			fmt.Fprintf(os.Stderr, "Error creating meal sitting %q: %v\n", s.Summary, err)
			return 1, 1
		}
		return 1, 0
	})
}

func importCalendarEvents(ctx context.Context, client *lib.Client, events []lib.CalendarEvent, existing map[string]bool) (total, failed int) {
	return parallelImport(events, func(e lib.CalendarEvent) (int, int) {
		if existing[eventKey(e.Title, e.StartAt)] {
			fmt.Fprintf(os.Stderr, "Skipping existing calendar event %q\n", e.Title)
			return 0, 0
		}
		allDay := e.AllDay
		data := lib.CalendarEventData{
			Title: e.Title, Description: e.Description, StartAt: e.StartAt, EndAt: e.EndAt, AllDay: &allDay,
			Color: e.Color, Location: e.Location, Timezone: e.Timezone,
		}
		if e.Recurring {
			data.RRule = e.RRule
		}
		// Restore every assigned profile; exports made before CategoryIDs
		// existed only carry CategoryID.
		if len(e.CategoryIDs) > 0 {
			data.CategoryIDs = e.CategoryIDs
		} else {
			data.CategoryID = e.CategoryID
		}
		if _, err := client.CreateCalendarEvent(ctx, frameID, data); err != nil {
			fmt.Fprintf(os.Stderr, "Error creating calendar event %q: %v\n", e.Title, err)
			return 1, 1
		}
		return 1, 0
	})
}

// eventsToImport collapses each recurring series in an export to one event.
// The API lists a recurring event once per occurrence, with IDs of the form
// "<series ID>-<start epoch>" and the series' rrule on each, so the earliest
// exported occurrence is kept and recreated with that rrule. A series whose
// rule uses COUNT restarts its count from that occurrence.
//
// A modified occurrence (MasterEventID set, not itself recurring) is dropped
// when its series is in the export, since the recreated series already has an
// event on that date. Its MasterEventID matches the series' iCalendar UID
// without the "@domain" part (verified 2026-12-15 on a Google series).
func eventsToImport(events []lib.CalendarEvent) []lib.CalendarEvent {
	first := map[string]int{} // series ID -> index in events of its earliest occurrence
	masters := map[string]bool{}
	for i, e := range events {
		id, ok := seriesID(e)
		if !ok {
			continue
		}
		if j, seen := first[id]; !seen || startsBefore(e.StartAt, events[j].StartAt) {
			first[id] = i
		}
		masters[id] = true
		if uid, _, _ := strings.Cut(e.UID, "@"); uid != "" {
			masters[uid] = true
		}
	}
	out := make([]lib.CalendarEvent, 0, len(events))
	for i, e := range events {
		if id, ok := seriesID(e); ok {
			if first[id] == i {
				out = append(out, e)
			}
			continue
		}
		if !e.Recurring && masters[e.MasterEventID] {
			fmt.Fprintf(os.Stderr, "Skipping changed occurrence %q of a recurring series\n", e.Title)
			continue
		}
		out = append(out, e)
	}
	return out
}

// seriesID returns the series an occurrence of a recurring event belongs to.
// ok is false for events that do not recur or have no ID to group by.
func seriesID(e lib.CalendarEvent) (id string, ok bool) {
	if !e.Recurring || len(e.RRule) == 0 || e.ID == "" {
		return "", false
	}
	if i := strings.LastIndexByte(e.ID, '-'); i > 0 {
		return e.ID[:i], true
	}
	return e.ID, true
}

// startsBefore reports whether start time a is earlier than b. Unparsable
// times compare as not earlier, so the first one seen is kept.
func startsBefore(a, b string) bool {
	ta, errA := time.Parse(time.RFC3339, a)
	tb, errB := time.Parse(time.RFC3339, b)
	return errA == nil && errB == nil && ta.Before(tb)
}

func importRoutines(ctx context.Context, client *lib.Client, routines []lib.Routine, existing map[string]bool) (total, failed int) {
	return parallelImport(routines, func(r lib.Routine) (int, int) {
		if existing[r.Title] {
			fmt.Fprintf(os.Stderr, "Skipping existing routine %q\n", r.Title)
			return 0, 0
		}
		data := lib.RoutineData{
			Title: r.Title, TimeOfDay: r.TimeOfDay, CategoryID: r.AssigneeID, StartDate: r.NextOccurrenceDate,
			EmojiIcon: r.EmojiIcon, Points: r.Points, TrackHabit: r.TrackHabit,
		}
		if _, err := client.CreateRoutine(ctx, frameID, data); err != nil {
			fmt.Fprintf(os.Stderr, "Error creating routine %q: %v\n", r.Title, err)
			return 1, 1
		}
		return 1, 0
	})
}

func importBounties(ctx context.Context, client *lib.Client, bounties []lib.Bounty, existingChores map[string]bool) (total, failed int) {
	return parallelImport(bounties, func(b lib.Bounty) (int, int) {
		if existingChores[b.Chore.Title] {
			fmt.Fprintf(os.Stderr, "Skipping existing bounty %q\n", b.Chore.Title)
			return 0, 0
		}
		categoryID, err := rewardCategoryID(b.Reward)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error creating bounty %q: %v\n", b.Chore.Title, err)
			return 1, 1
		}
		if _, err := client.CreateBounty(ctx, frameID, lib.BountyData{
			Title:       b.Chore.Title,
			Points:      b.Chore.Points,
			DueDate:     b.Chore.DueDate,
			AssigneeID:  b.Chore.AssigneeID,
			CategoryIDs: []int{categoryID},
			RewardTitle: b.Reward.Title,
			EmojiIcon:   b.Reward.EmojiIcon,
		}); err != nil {
			fmt.Fprintf(os.Stderr, "Error creating bounty %q: %v\n", b.Chore.Title, err)
			return 1, 1
		}
		return 1, 0
	})
}

func importPhotos(ctx context.Context, client *lib.Client, photos []PhotoExport) (total, failed int) {
	return parallelImport(photos, func(p PhotoExport) (int, int) {
		raw, err := base64.StdEncoding.DecodeString(p.Data)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error decoding photo data: %v\n", err)
			return 1, 1
		}
		if _, err := client.UploadPhoto(ctx, frameID, p.Ext, raw, ""); err != nil {
			fmt.Fprintf(os.Stderr, "Error uploading photo: %v\n", err)
			return 1, 1
		}
		return 1, 0
	})
}

func init() {
	rootCmd.AddCommand(importCmd)
	importCmd.Flags().StringVar(&importFile, "file", "", "Path to export JSON file")
	importCmd.Flags().BoolVar(&importDryRun, "dry-run", false, "Preview what would be imported without changing anything (with --skip-existing, reads the frame to count what would be skipped)")
	importCmd.Flags().StringVar(&importResources, "resources", resourceAll, "Comma-separated resource types to import")
	importCmd.Flags().BoolVar(&importSkipExisting, "skip-existing", false, "Skip resources already on the frame, matched by title, or by title and date for sittings and calendar events (photos are always created)")
	markFlagRequired(importCmd, "file")
}
