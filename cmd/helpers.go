package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/sebrandon1/go-skylight/lib"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

const (
	boolYes = "yes"
	boolNo  = "no"
)

// dryRun and yes are shared by all destructive commands. Only one command
// runs per invocation, so sharing a backing var across multiple flag
// registrations is safe.
var (
	dryRun bool
	yes    bool
)

// errNoConfirmation is returned when a confirmation prompt reaches EOF on stdin
// before any answer, as in cron, CI or `< /dev/null`.
var errNoConfirmation = errors.New("confirmation required but no answer was given on stdin; re-run with --yes to proceed without a prompt")

// confirmAction prompts on stderr to keep stdout pipeable. It returns true to
// proceed. A declined answer ("n", or a blank line) prints "Aborted." and
// returns (false, nil), so the caller exits 0. Stdin at EOF without an answer
// returns errNoConfirmation, so an unattended run fails instead of silently
// doing nothing. Callers use: if ok, err := confirmAction(p); !ok { return err }
func confirmAction(prompt string) (bool, error) {
	if yes {
		return true, nil
	}
	fmt.Fprintf(os.Stderr, "%s [y/N]: ", prompt)
	sc := bufio.NewScanner(os.Stdin)
	if !sc.Scan() {
		fmt.Fprintln(os.Stderr)
		return false, errNoConfirmation
	}
	r := strings.ToLower(strings.TrimSpace(sc.Text()))
	if r == "y" || r == boolYes {
		return true, nil
	}
	fmt.Fprintln(os.Stderr, "Aborted.")
	return false, nil
}

// activeCatNames holds the category ID → name map used by table renderers to
// resolve raw IDs to human-readable names. Set by list commands that support
// table output before calling printOutput.
var activeCatNames map[string]string

// loadCatNames fetches category names for table rendering. Errors are silently
// ignored so that a failed category lookup never blocks the primary output.
func loadCatNames(ctx context.Context, client *lib.Client) {
	cats, err := client.ListCategories(ctx, frameID)
	if err != nil {
		return
	}
	activeCatNames = buildCatNames(cats)
}

// maybeLoadCatNames populates activeCatNames only when table output is active,
// so JSON-mode invocations incur no extra API call.
func maybeLoadCatNames(ctx context.Context, client *lib.Client) {
	if outputFormat == outputTable {
		loadCatNames(ctx, client)
	}
}

// printSuccess prints a human-readable confirmation message, unless --quiet
// was set, in which case it's suppressed. Use for post-mutation confirmations
// (e.g. "X deleted successfully") — never for primary command output.
func printSuccess(msg string) {
	if quiet {
		return
	}
	fmt.Println(msg)
}

// printSuccessf is printSuccess with fmt.Printf-style formatting, for
// confirmations that carry dynamic content (e.g. an item count).
func printSuccessf(format string, args ...any) {
	if quiet {
		return
	}
	fmt.Printf(format, args...)
}

// printDryRun prints a "Dry run: would ..." preview for --dry-run commands.
// Deliberately not gated by --quiet: it's the only output a dry-run
// invocation produces, so suppressing it would leave no signal that
// anything was evaluated at all — unlike printSuccess/printSuccessf, which
// gate confirmations layered on top of output that already happened.
func printDryRun(format string, args ...any) {
	fmt.Printf("Dry run: would "+format+"\n", args...)
}

// markFlagRequired marks a flag as required, panicking if the flag name
// doesn't exist on the command. A failure here is a programmer error
// (typo'd flag name) that should be caught immediately rather than
// silently leaving the flag optional.
func markFlagRequired(cmd *cobra.Command, name string) {
	if err := cmd.MarkFlagRequired(name); err != nil {
		panic(fmt.Sprintf("marking flag %q required on %q: %v", name, cmd.CommandPath(), err))
	}
}

// validateRequiredFlags fails fast, before any login, when a required flag
// is missing or a required string flag was given an empty or whitespace-only
// value (e.g. --chore-id "" from an unset shell variable). Cobra only checks
// that a required flag is present, and only after the pre-run hooks, so a
// blank ID would otherwise reach the API as a missing path segment and come
// back as a confusing "not found".
func validateRequiredFlags(cmd *cobra.Command) error {
	if err := cmd.ValidateRequiredFlags(); err != nil {
		return asUsageError(err)
	}
	var blank []string
	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		if f.Value.Type() != "string" || f.Annotations[cobra.BashCompOneRequiredFlag] == nil {
			return
		}
		if strings.TrimSpace(f.Value.String()) == "" {
			blank = append(blank, "--"+f.Name)
		}
	})
	if len(blank) > 0 {
		return usageErrorf("required flag(s) %s must not be empty", strings.Join(blank, ", "))
	}
	return nil
}

func getFrameOrFail(ctx context.Context, client *lib.Client, id string) (*lib.Frame, error) {
	frame, err := client.GetFrame(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("getting frame info: %w", err)
	}
	return frame, nil
}

// validateDate returns an error if date is non-empty and not in YYYY-MM-DD format.
func validateDate(date string) error {
	if date == "" {
		return nil
	}
	if _, err := time.Parse(lib.DateFormat, date); err != nil {
		return usageErrorf("invalid date %q: use YYYY-MM-DD format", date)
	}
	return nil
}

// shiftMonths returns date moved by the given number of months.
func shiftMonths(date string, months int) (string, error) {
	t, err := time.Parse(lib.DateFormat, date)
	if err != nil {
		return "", fmt.Errorf("invalid date %q: use YYYY-MM-DD format", date)
	}
	return t.AddDate(0, months, 0).Format(lib.DateFormat), nil
}

// fillDateRange completes a date range for the API endpoints that reject a
// query missing either bound. With no bounds it returns the current calendar
// month, and a lone bound is paired with a date one month away. The API treats
// the end date as exclusive, so the month's end is the first of the next month.
func fillDateRange(start, end string, now time.Time) (string, string, error) {
	switch {
	case start != "" && end != "":
		return start, end, nil
	case start != "":
		shifted, err := shiftMonths(start, 1)
		return start, shifted, err
	case end != "":
		shifted, err := shiftMonths(end, -1)
		return shifted, end, err
	default:
		first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		return first.Format(lib.DateFormat), first.AddDate(0, 1, 0).Format(lib.DateFormat), nil
	}
}

// validateEnum returns an error if value is non-empty and not present in allowed.
func validateEnum(value string, allowed []string) error {
	if value == "" || slices.Contains(allowed, value) {
		return nil
	}
	return usageErrorf("invalid value %q: must be one of %s", value, strings.Join(allowed, ", "))
}

// pointEntry is a reward point balance with its category ID resolved to a
// human-readable name. CategoryID is a string so scripts can join it with the
// other ID fields (chore assignee_id, category id), which are all strings.
type pointEntry struct {
	CategoryID string `json:"category_id"`
	Name       string `json:"name"`
	Balance    int    `json:"balance"`
}

// resolveRewardPointNames maps each point entry's numeric CategoryID to a
// human-readable name via categories, falling back to the numeric ID as a
// string when no matching category is found.
func resolveRewardPointNames(points []lib.RewardPointEntry, categories []lib.Category) []pointEntry {
	catNames := buildCatNames(categories)

	entries := make([]pointEntry, 0, len(points))
	for _, p := range points {
		key := strconv.Itoa(p.CategoryID)
		name := catNames[key]
		if name == "" {
			name = key
		}
		entries = append(entries, pointEntry{CategoryID: key, Name: name, Balance: p.CurrentPointBalance})
	}
	return entries
}

func resolveCatName(id string) string {
	if id == "" {
		return ""
	}
	if n := activeCatNames[id]; n != "" {
		return n
	}
	return id
}

func buildCatNames(categories []lib.Category) map[string]string {
	m := make(map[string]string, len(categories))
	for _, c := range categories {
		m[c.ID] = c.Name
	}
	return m
}

func printJSON(data any) {
	output, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "error formatting output: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(string(output))
}

// printOutput prints data in the format specified by --output (json or table).
// Defaults to JSON for types that don't have a dedicated table renderer.
func printOutput(data any) {
	if outputFormat == outputTable && printTableOutput(data) {
		return
	}
	printJSON(data)
}

func printTableOutput(data any) bool {
	switch v := data.(type) {
	case []lib.Chore:
		printChoresTable(v)
	case []lib.Reward:
		printRewardsTable(v)
	case []lib.Frame:
		printFramesTable(v)
	case []lib.CalendarEvent:
		printCalendarTable(v)
	case []lib.Category:
		printCategoriesTable(v)
	case []ChoreStreakStats:
		printChoreStreakTable(v)
	case []WeeklyChoreDay:
		printChoreWeekTable(v)
	case []WeeklyCalendarDay:
		printCalendarWeekTable(v)
	case []MonthlyCalendarWeek:
		printCalendarMonthTable(v)
	case []ScheduleDay:
		printCalendarScheduleTable(v)
	case []lib.Bounty:
		printBountiesTable(v)
	case []lib.Message:
		printMessagesTable(v)
	case []lib.SleepScheduleBlock:
		printSleepScheduleTable(v)
	case []lib.DeviceConfig:
		printDeviceTabsTable(v)
	default:
		return printTableOutputMore(data)
	}
	return true
}

func printTableOutputMore(data any) bool {
	switch v := data.(type) {
	case []lib.SourceCalendar:
		printSourceCalendarsTable(v)
	case []lib.Device:
		printDevicesTable(v)
	case []lib.Avatar:
		printAvatarsTable(v)
	case []lib.Color:
		printColorsTable(v)
	case []lib.List:
		printListsTable(v)
	case []lib.MealCategory:
		printMealCategoriesTable(v)
	case []lib.Recipe:
		printRecipesTable(v)
	case []lib.MealSitting:
		printMealSittingsTable(v)
	case []lib.Album:
		printAlbumsTable(v)
	case []lib.Photo:
		printPhotosTable(v)
	case []lib.Routine:
		printRoutinesTable(v)
	case []pointEntry:
		printPointsTable(v)
	case []lib.ListItem:
		printListItemsTable(v)
	case map[string]lib.FeatureState:
		printFeatureBundleTable(v)
	default:
		return printObjectTableOutput(data)
	}
	return true
}

// printObjectTableOutput renders single-object results (views and settings)
// and list types that overflow printTableOutputMore.
func printObjectTableOutput(data any) bool {
	switch v := data.(type) {
	case *lib.AllTasks:
		printAllTasksTable(v)
	case *lib.TaskNotificationSettings:
		printTaskNotificationsTable(v)
	case *lib.HouseholdConfig:
		printHouseholdConfigTable(v)
	case []lib.Story:
		printStoriesTable(v)
	case []lib.Member:
		printMembersTable(v)
	case *lib.BuddyCharacter:
		printBuddyCharacterTable(v)
	case *lib.BuddyAccessories:
		printBuddyAccessoriesTable(v)
	case *lib.BuddyRewardPoints:
		printBuddyRewardPointsTable(v)
	case []lib.GroceryStore:
		printGroceryStoresTable(v)
	case *lib.GroceryStorePreference:
		printGroceryStorePreferenceTable(v)
	case *walmartOrderResult:
		printWalmartOrderTable(v)
	case *lib.MagicImportDetail:
		printMagicImportDetailTable(v)
	case []lib.MagicImport:
		printMagicImportsTable(v)
	default:
		return false
	}
	return true
}

func newTableWriter() *tabwriter.Writer {
	return tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
}

// parseResourceFilter splits input on commas, warns on unknown values, and
// returns the filtered list. Returns all valid resources when input is empty or
// "all". Returns an error when no valid resources remain after filtering.
func parseResourceFilter(input string, valid []string) ([]string, error) {
	if input == "" || input == resourceAll {
		return valid, nil
	}
	lookup := make(map[string]bool, len(valid))
	for _, r := range valid {
		lookup[r] = true
	}
	var out []string
	for _, r := range strings.Split(input, ",") {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		if !lookup[r] {
			fmt.Fprintf(os.Stderr, "Warning: unknown resource %q (valid: %s)\n", r, strings.Join(valid, ", "))
			continue
		}
		out = append(out, r)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no valid resources specified")
	}
	return out, nil
}

func filterEmptyStrings(ss []string) []string {
	out := ss[:0:0]
	for _, s := range ss {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}
