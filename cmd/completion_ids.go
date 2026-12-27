package cmd

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/sebrandon1/go-skylight/lib"
	"github.com/spf13/cobra"
)

// completionTimeout caps how long one TAB may wait on the API.
var completionTimeout = 1500 * time.Millisecond

// completionFn lists candidates for an ID flag, as "ID\tdescription".
type completionFn func(ctx context.Context, cmd *cobra.Command, client *lib.Client) ([]string, error)

// idFlagCompletions maps ID flag names to their candidate lists. Every flag
// of these names, on any command, completes to live values.
var idFlagCompletions = map[string]completionFn{
	"chore-id":    completeChores,
	"reward-id":   completeRewards,
	"list-id":     completeLists,
	"item-id":     completeListItems,
	"event-id":    completeEvents,
	"recipe-id":   completeRecipes,
	"routine-id":  completeRoutines,
	"assignee-id": completeProfiles,
	"category-id": completeProfiles,
	// Comma-separated lists complete their last element.
	"assignee-ids": completeProfiles,
	"category-ids": completeProfiles,
	"profile-id":   completeProfiles,
}

// registerIDFlagCompletions wires idFlagCompletions into every command. Meal
// categories share --category-id but are not profiles.
func registerIDFlagCompletions(root *cobra.Command) {
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		for name, fn := range idFlagCompletions {
			if c.Flags().Lookup(name) == nil || (name == "category-id" && strings.HasPrefix(c.CommandPath(), "skylight meal")) {
				continue
			}
			_ = c.RegisterFlagCompletionFunc(name, idCompletion(fn))
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)
}

// idCompletion adapts fn to cobra. Any failure (no credentials, no frame, a
// network error, the deadline) completes to nothing, silently: the shell
// parses stdout, and the user's prompt is no place for errors.
func idCompletion(fn completionFn) cobra.CompletionFunc {
	return func(cmd *cobra.Command, _ []string, toComplete string) ([]cobra.Completion, cobra.ShellCompDirective) {
		ctx := cmd.Context()
		if ctx == nil {
			ctx = context.Background()
		}
		ctx, cancel := context.WithTimeout(ctx, completionTimeout)
		defer cancel()

		client, err := completionClient()
		if err != nil {
			cobra.CompDebugln("skylight: no ID completion: "+err.Error(), false) // only with BASH_COMP_DEBUG_FILE
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		candidates, err := fn(ctx, cmd, client)
		if err != nil {
			cobra.CompDebugln("skylight: no ID completion: "+err.Error(), false)
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return filterCandidates(candidates, toComplete), cobra.ShellCompDirectiveNoFileComp
	}
}

// filterCandidates keeps the candidates matching toComplete. For a
// comma-separated list it completes the last element after the others.
func filterCandidates(candidates []string, toComplete string) []cobra.Completion {
	prefix, last := "", toComplete
	if i := strings.LastIndex(toComplete, ","); i >= 0 {
		prefix, last = toComplete[:i+1], toComplete[i+1:]
	}
	out := make([]cobra.Completion, 0, len(candidates))
	for _, c := range candidates {
		if strings.HasPrefix(c, last) {
			out = append(out, prefix+c)
		}
	}
	return out
}

var errNoCompletionSession = errors.New("no saved session for completion")

// completionClient builds a client from the saved configuration without ever
// logging in: __complete skips the root pre-run, and a TAB must not rotate
// the refresh token (each rotation revokes the access token other runs hold).
// With a refresh token it uses only the access token the last command cached;
// email/password logins are not used.
func completionClient() (*lib.Client, error) {
	loadConfig()
	if frameID == "" {
		return nil, errNoCompletionSession
	}
	opts := []lib.ClientOption{lib.WithRateLimit(cliRequestsPerSecond, cliRequestBurst)} // no retries: they would blow the deadline
	if refreshToken != "" {
		cached := cachedAccessToken(refreshToken)
		if cached == "" {
			return nil, errNoCompletionSession
		}
		opts = append(opts, lib.WithAccessToken(cached), lib.WithTokenExchange(func(string, string) (*lib.OAuthTokenResponse, error) {
			return nil, errNoCompletionSession
		}))
		return lib.NewClientWithRefreshToken(refreshToken, deviceFingerprint, opts...)
	}
	if userID != "" && token != "" {
		return lib.NewClientWithToken(userID, token, opts...)
	}
	return nil, errNoCompletionSession
}

// profileNames maps profile IDs to names for descriptions, best effort.
func profileNames(ctx context.Context, client *lib.Client) map[string]string {
	cats, err := client.ListCategories(ctx, frameID)
	if err != nil {
		return nil
	}
	return buildCatNames(cats)
}

func describe(id string, parts ...string) string {
	var kept []string
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	if len(kept) == 0 {
		return id
	}
	return id + "\t" + kept[0] + parenthesize(kept[1:])
}

func parenthesize(parts []string) string {
	if len(parts) == 0 {
		return ""
	}
	return " (" + strings.Join(parts, ", ") + ")"
}

// pendingChoreCommands are the commands that only make sense on pending chores.
var pendingChoreCommands = map[string]bool{"complete": true, "skip": true, "claim": true}

// completeChores lists chore occurrences from two days ago to a week ahead,
// pending only for complete, skip and claim.
func completeChores(ctx context.Context, cmd *cobra.Command, client *lib.Client) ([]string, error) {
	now := time.Now()
	opts := lib.ChoreListOptions{
		After:  now.AddDate(0, 0, -2).Format(lib.DateFormat),
		Before: now.AddDate(0, 0, 7).Format(lib.DateFormat),
	}
	if pendingChoreCommands[cmd.Name()] {
		opts.Status = lib.ChoreStatusPending
	}
	chores, err := client.ListChores(ctx, frameID, opts)
	if err != nil {
		return nil, err
	}
	names := profileNames(ctx, client)
	today := now.Format(lib.DateFormat)
	out := make([]string, 0, len(chores))
	for _, c := range chores {
		when := c.DueDate
		switch {
		case when == today:
			when = "today"
		case when != "" && when < today && c.Status == lib.ChoreStatusPending:
			when = "late"
		}
		if c.StartTime != "" && when != "" {
			when += " " + c.StartTime
		}
		out = append(out, describe(c.ID, c.Title, names[c.AssigneeID], when))
	}
	return out, nil
}

func completeRewards(ctx context.Context, _ *cobra.Command, client *lib.Client) ([]string, error) {
	rewards, err := client.ListRewards(ctx, frameID)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rewards))
	for _, r := range rewards {
		out = append(out, describe(r.ID, r.Title, fmt.Sprintf("%d pts", r.Points)))
	}
	return out, nil
}

func completeLists(ctx context.Context, _ *cobra.Command, client *lib.Client) ([]string, error) {
	lists, err := client.ListLists(ctx, frameID)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(lists))
	for _, l := range lists {
		count := ""
		if len(l.Items) > 0 {
			count = fmt.Sprintf("%d items", len(l.Items))
		}
		out = append(out, describe(l.ID, l.Title, count))
	}
	return out, nil
}

// completeListItems lists the items of the list named by --list-id, so it
// needs that flag first.
func completeListItems(ctx context.Context, cmd *cobra.Command, client *lib.Client) ([]string, error) {
	listID, _ := cmd.Flags().GetString("list-id")
	if listID == "" {
		return nil, errors.New("--list-id first")
	}
	list, err := client.GetList(ctx, frameID, listID)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(list.Items))
	for _, it := range list.Items {
		done := ""
		if it.Completed {
			done = "done"
		}
		out = append(out, describe(it.ID, it.Title, done))
	}
	return out, nil
}

// completeEvents lists events from a week ago to a month ahead.
func completeEvents(ctx context.Context, _ *cobra.Command, client *lib.Client) ([]string, error) {
	frame, err := client.GetFrame(ctx, frameID)
	if err != nil {
		return nil, err
	}
	now := frameNow(frame.TimeZone)
	events, err := client.ListCalendarEvents(ctx, frameID,
		now.AddDate(0, 0, -7).Format(lib.DateFormat), now.AddDate(0, 1, 0).Format(lib.DateFormat), frame.TimeZone)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(events))
	for _, e := range events {
		out = append(out, describe(e.ID, e.Title, eventWhen(e)))
	}
	return out, nil
}

func eventWhen(e lib.CalendarEvent) string {
	t, err := time.Parse(time.RFC3339, e.StartAt)
	switch {
	case err != nil:
		return e.StartAt
	case e.AllDay:
		return t.Format("Mon Jan 2")
	}
	return t.Format("Mon Jan 2 15:04")
}

func completeRecipes(ctx context.Context, _ *cobra.Command, client *lib.Client) ([]string, error) {
	recipes, err := client.ListRecipes(ctx, frameID)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(recipes))
	for _, r := range recipes {
		out = append(out, describe(r.ID, r.Title))
	}
	return out, nil
}

func completeRoutines(ctx context.Context, _ *cobra.Command, client *lib.Client) ([]string, error) {
	routines, err := client.ListRoutines(ctx, frameID)
	if err != nil {
		return nil, err
	}
	names := profileNames(ctx, client)
	out := make([]string, 0, len(routines))
	for _, r := range routines {
		out = append(out, describe(r.ID, r.Title, names[r.AssigneeID], r.TimeOfDay))
	}
	return out, nil
}

func completeProfiles(ctx context.Context, _ *cobra.Command, client *lib.Client) ([]string, error) {
	cats, err := client.ListCategories(ctx, frameID)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(cats))
	for _, c := range cats {
		out = append(out, describe(c.ID, strings.TrimSpace(c.Name)))
	}
	return out, nil
}
