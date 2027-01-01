package cmd

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sebrandon1/go-skylight/lib"
	"github.com/spf13/cobra"
)

const (
	watchResourceRewards  = "rewards"
	watchResourceChores   = "chores"
	watchResourceCalendar = "calendar"
	watchResourceLists    = "lists"
	watchResourceRoutines = "routines"
	watchResourceMeals    = "meals"
	watchResourcePhotos   = "photos"
	watchResourcePoints   = "points"
)

var (
	watchInterval  int
	watchResources string
	watchPersist   bool
	watchFormat    string
	watchExec      string
	watchExecWait  time.Duration

	allWatchResources = []string{watchResourceRewards, watchResourceChores, watchResourceCalendar, watchResourceLists, watchResourceRoutines, watchResourceMeals, watchResourcePhotos, watchResourcePoints}
)

var watchCmd = &cobra.Command{
	Use:   "watch",
	Short: "Poll for changes and print events as they happen",
	Long: `Poll Skylight resources at a regular interval and print new events.

Tracks previously-seen IDs in memory and emits only newly-observed changes.
Each event has "type" and "ts" (RFC 3339), then these fields:

  rewards   reward_redeemed  id, title, points, category_id, name
  chores    chore_completed  id, title, points, assignee_id, assignee_name
  calendar  event_soon       id, title, start_at, minutes_until (starts within the hour)
  lists     list_created     id, title
  routines  routine_created  id, title
  meals     meal_scheduled   id, summary, date (today through end of week)
  photos    photo_added      id, asset_type
  points    points_changed   category_id, name, from, to, delta

The first poll only records what exists, so nothing is reported for it.

Output (--format): ndjson writes one JSON object per line, the default when
stdout is not a terminal. pretty indents each event, the default in a
terminal. text prints a line per event, the default with -o table. Status
messages always go to stderr, so stdout carries only events.

--exec CMD runs CMD with /bin/sh -c (cmd /C on Windows) once per event, in
order, with the event JSON on stdin and SKYLIGHT_EVENT_TYPE, SKYLIGHT_EVENT_ID
and SKYLIGHT_EVENT_TS set. Event data is never put on the command line. The
hook's own output goes to stderr. A hook that fails or runs past
--exec-timeout logs a warning, and the watch continues.

  skylight watch --resources points --exec 'jq -r "select(.to >= 20 and .from < 20) | .name" | notify'

Use --persist to persist reward deduplication state to disk
(~/.skylight/poller-state.json) so restarts do not re-emit already-seen
reward redemptions. Has no effect unless rewards is in --resources.

Press Ctrl+C to stop.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if watchInterval < 1 {
			return usageErrorf("--interval must be at least 1")
		}

		if err := requireFrameID(); err != nil {
			return err
		}

		client, err := getClient()
		if err != nil {
			return err
		}

		resources, err := parseWatchResources(watchResources)
		if err != nil {
			return err
		}
		emitter, err := newWatchEmitter(cmd)
		if err != nil {
			return err
		}
		activeWatchEmitter = emitter
		defer func() { activeWatchEmitter = nil }()

		ctx := cmd.Context()

		ticker := time.NewTicker(time.Duration(watchInterval) * time.Second)
		defer ticker.Stop()

		frame, err := getFrameOrFail(ctx, client, frameID)
		if err != nil {
			return err
		}

		state := &watchState{
			seenRewardIDs:      make(map[string]struct{}),
			seenChoreIDs:       make(map[string]struct{}),
			seenEventIDs:       make(map[string]struct{}),
			seenListIDs:        make(map[string]struct{}),
			seenRoutineIDs:     make(map[string]struct{}),
			seenMealSittingIDs: make(map[string]struct{}),
			seenPhotoIDs:       make(map[string]struct{}),
			balances:           make(map[string]int),
			timezone:           frame.TimeZone,
		}
		state.loadNames(ctx, client)

		pollResources := resources

		var poller *lib.RewardsPoller
		if watchPersist {
			if slices.Contains(resources, watchResourceRewards) {
				poller = lib.NewRewardsPoller(client, frameID, time.Duration(watchInterval)*time.Second, "")
				poller.Start(ctx)
				defer poller.Stop()
				pollResources = slices.DeleteFunc(slices.Clone(resources), func(r string) bool { return r == watchResourceRewards })
			} else {
				fmt.Fprintln(os.Stderr, "Warning: --persist has no effect without rewards in --resources")
			}
		}

		// Seed in-memory state silently so existing items aren't reported as new.
		state.seeding = true
		poll(ctx, client, state, pollResources)
		state.seeding = false
		if err := client.RefreshFailure(); err != nil {
			return fmt.Errorf("watch stopped: %w", err)
		}

		// nil channel is never selected in a select statement — used when poller is inactive.
		var pollerEvents <-chan lib.RedemptionEvent
		persistLabel := ""
		if poller != nil {
			pollerEvents = poller.Events()
			persistLabel = ", rewards persisted"
		}

		hookLabel := ""
		if watchExec != "" {
			hookLabel = fmt.Sprintf(". Running %s per event", watchExec)
		}
		fmt.Fprintf(os.Stderr, "Watching %s (interval: %ds%s)%s. Press Ctrl+C to stop.\n",
			strings.Join(resources, ", "), watchInterval, persistLabel, hookLabel)

		for {
			select {
			case <-ctx.Done():
				fmt.Fprintln(os.Stderr, "Stopped.")
				return nil
			case <-ticker.C:
				poll(ctx, client, state, pollResources)
				if err := client.RefreshFailure(); err != nil {
					return fmt.Errorf("watch stopped: %w", err)
				}
			case e := <-pollerEvents:
				printRedemptionEvent(e)
			}
		}
	},
}

type watchState struct {
	seenRewardIDs      map[string]struct{}
	seenChoreIDs       map[string]struct{}
	seenEventIDs       map[string]struct{}
	seenListIDs        map[string]struct{}
	seenRoutineIDs     map[string]struct{}
	seenMealSittingIDs map[string]struct{}
	seenPhotoIDs       map[string]struct{}
	balances           map[string]int // points: last balance per category ID
	seeding            bool
	timezone           string

	namesMu sync.Mutex
	names   map[string]string // category ID -> profile name
}

// loadNames fetches profile names for event fields, best effort.
func (s *watchState) loadNames(ctx context.Context, client *lib.Client) {
	cats, err := client.ListCategories(ctx, frameID)
	if err != nil {
		return
	}
	s.namesMu.Lock()
	s.names = buildCatNames(cats)
	s.namesMu.Unlock()
}

func (s *watchState) name(categoryID string) string {
	s.namesMu.Lock()
	defer s.namesMu.Unlock()
	return s.names[categoryID]
}

// newWatchEmitter applies --format and --exec.
func newWatchEmitter(cmd *cobra.Command) (*watchEmitter, error) {
	format := watchFormat
	if !cmd.Flags().Changed("format") {
		format = defaultWatchFormat(stdoutIsTerminal())
	}
	if err := validateEnum(format, []string{watchFormatNDJSON, watchFormatPretty, watchFormatText}); err != nil {
		return nil, usageErrorf("--format: %w", err)
	}
	if watchExecWait <= 0 {
		return nil, usageErrorf("--exec-timeout must be positive")
	}
	return &watchEmitter{out: os.Stdout, format: format, hook: watchExec, hookTimeout: watchExecWait, ctx: cmd.Context()}, nil
}

func printRedemptionEvent(e lib.RedemptionEvent) {
	name := e.ChildName
	if name == "" {
		name = e.CategoryID
	}
	emitWatchEvent(watchEvent{
		Type: "reward_redeemed", TS: e.ObservedAt.Format(time.RFC3339), ID: e.RewardID, Title: e.RewardName,
		Points: intPtr(e.Points), CategoryID: e.CategoryID, Name: e.ChildName, ChildName: e.ChildName,
	}, fmt.Sprintf("REWARD REDEEMED  %s (%d pts) — %s", e.RewardName, e.Points, name))
}

func parseWatchResources(s string) ([]string, error) {
	return parseResourceFilter(s, allWatchResources)
}

func poll(ctx context.Context, client *lib.Client, state *watchState, resources []string) {
	now := time.Now()
	ts := now.Format(time.RFC3339)

	var wg sync.WaitGroup
	for _, r := range resources {
		switch r {
		case watchResourceRewards:
			wg.Add(1)
			go func() {
				defer wg.Done()
				pollRewards(ctx, client, state, ts)
			}()
		case watchResourceChores:
			wg.Add(1)
			go func() {
				defer wg.Done()
				pollChores(ctx, client, state, now, ts)
			}()
		case watchResourceCalendar:
			wg.Add(1)
			go func() {
				defer wg.Done()
				pollCalendar(ctx, client, state, now, ts)
			}()
		case watchResourceLists:
			wg.Add(1)
			go func() {
				defer wg.Done()
				pollLists(ctx, client, state, ts)
			}()
		case watchResourceRoutines:
			wg.Add(1)
			go func() {
				defer wg.Done()
				pollRoutines(ctx, client, state, ts)
			}()
		case watchResourceMeals:
			wg.Add(1)
			go func() {
				defer wg.Done()
				pollMealSittings(ctx, client, state, now, ts)
			}()
		case watchResourcePhotos:
			wg.Add(1)
			go func() {
				defer wg.Done()
				pollPhotos(ctx, client, state, ts)
			}()
		case watchResourcePoints:
			wg.Add(1)
			go func() {
				defer wg.Done()
				pollPoints(ctx, client, state, ts)
			}()
		}
	}
	wg.Wait()
}

func pollRewards(ctx context.Context, client *lib.Client, state *watchState, ts string) {
	// seen set is replaced each tick so memory stays bounded.
	state.seenRewardIDs = pollAndDiff(ts,
		func() ([]lib.Reward, error) { return client.ListRewards(ctx, frameID) },
		func(r lib.Reward) string { return r.ID },
		func(r lib.Reward) bool { return r.Redeemed },
		func(r lib.Reward) {
			name := state.name(r.CategoryID)
			who := name
			if who == "" {
				who = "category " + r.CategoryID
			}
			emitWatchEvent(watchEvent{
				Type: "reward_redeemed", TS: ts, ID: r.ID, Title: r.Title,
				Points: intPtr(r.Points), CategoryID: r.CategoryID, Name: name,
			}, fmt.Sprintf("REWARD REDEEMED  %s (%d pts) — %s", r.Title, r.Points, who))
		},
		state.seenRewardIDs, state.seeding, watchResourceRewards,
	)
}

func pollLists(ctx context.Context, client *lib.Client, state *watchState, ts string) {
	state.seenListIDs = pollAndDiff(ts,
		func() ([]lib.List, error) { return client.ListLists(ctx, frameID) },
		func(l lib.List) string { return l.ID },
		nil,
		func(l lib.List) {
			emitWatchEvent(watchEvent{Type: "list_created", TS: ts, ID: l.ID, Title: l.Title},
				"LIST CREATED     "+l.Title)
		},
		state.seenListIDs, state.seeding, watchResourceLists,
	)
}

func pollRoutines(ctx context.Context, client *lib.Client, state *watchState, ts string) {
	state.seenRoutineIDs = pollAndDiff(ts,
		func() ([]lib.Routine, error) { return client.ListRoutines(ctx, frameID) },
		func(r lib.Routine) string { return r.ID },
		nil,
		func(r lib.Routine) {
			emitWatchEvent(watchEvent{Type: "routine_created", TS: ts, ID: r.ID, Title: r.Title},
				"ROUTINE CREATED  "+r.Title)
		},
		state.seenRoutineIDs, state.seeding, watchResourceRoutines,
	)
}

func pollMealSittings(ctx context.Context, client *lib.Client, state *watchState, now time.Time, ts string) {
	today := now.Format(lib.DateFormat)
	monday, _ := weekStart("")
	nextMonday := monday.AddDate(0, 0, 7).Format(lib.DateFormat) // date_max is exclusive
	state.seenMealSittingIDs = pollAndDiff(ts,
		func() ([]lib.MealSitting, error) {
			return client.ListMealSittings(ctx, frameID, lib.MealSittingListOptions{DateMin: today, DateMax: nextMonday})
		},
		func(s lib.MealSitting) string { return s.ID },
		nil,
		func(s lib.MealSitting) {
			emitWatchEvent(watchEvent{Type: "meal_scheduled", TS: ts, ID: s.ID, Summary: s.Summary, Date: s.Date},
				fmt.Sprintf("MEAL SCHEDULED   %s on %s", s.Summary, s.Date))
		},
		state.seenMealSittingIDs, state.seeding, watchResourceMeals,
	)
}

func pollPhotos(ctx context.Context, client *lib.Client, state *watchState, ts string) {
	state.seenPhotoIDs = pollAndDiff(ts,
		func() ([]lib.Photo, error) {
			var all []lib.Photo
			pageToken := ""
			for {
				page, next, err := client.ListPhotos(ctx, frameID, lib.PhotoListOptions{PageToken: pageToken})
				if err != nil {
					return nil, err
				}
				allSeen := true
				for _, p := range page {
					if _, ok := state.seenPhotoIDs[p.ID]; !ok {
						allSeen = false
						break
					}
				}
				all = append(all, page...)
				if next == "" || (allSeen && !state.seeding) {
					return all, nil
				}
				pageToken = next
			}
		},
		func(p lib.Photo) string { return p.ID },
		nil,
		func(p lib.Photo) {
			emitWatchEvent(watchEvent{Type: "photo_added", TS: ts, ID: p.ID, AssetType: p.AssetType},
				fmt.Sprintf("PHOTO ADDED      %s (%s)", p.ID, p.AssetType))
		},
		state.seenPhotoIDs, state.seeding, watchResourcePhotos,
	)
}

func pollChores(ctx context.Context, client *lib.Client, state *watchState, now time.Time, ts string) {
	today := now.Format(lib.DateFormat)
	state.seenChoreIDs = pollAndDiff(ts,
		func() ([]lib.Chore, error) {
			return client.ListChores(ctx, frameID, lib.ChoreListOptions{After: today, Before: today, Status: lib.ChoreStatusComplete})
		},
		func(c lib.Chore) string { return c.ID },
		nil,
		func(c lib.Chore) {
			name := state.name(c.AssigneeID)
			who := name
			if who == "" {
				who = "assignee " + c.AssigneeID
			}
			emitWatchEvent(watchEvent{
				Type: "chore_completed", TS: ts, ID: c.ID, Title: c.Title,
				Points: intPtr(c.Points), AssigneeID: c.AssigneeID, AssigneeName: name,
			}, fmt.Sprintf("CHORE COMPLETED  %s — %s", c.Title, who))
		},
		state.seenChoreIDs, state.seeding, watchResourceChores,
	)
}

func pollCalendar(ctx context.Context, client *lib.Client, state *watchState, now time.Time, ts string) {
	today := now.Format(lib.DateFormat)
	events, err := client.ListCalendarEvents(ctx, frameID, today, addDays(today, 1), state.timezone) // date_max is exclusive
	if err != nil {
		fmt.Fprintf(os.Stderr, "[%s] Error listing calendar events: %v\n", ts, err)
		return
	}
	// Only track events currently in the "soon" window so the set stays small.
	current := make(map[string]struct{})
	for _, e := range events {
		if e.AllDay || e.StartAt == "" {
			continue
		}
		start, err := time.Parse(time.RFC3339, e.StartAt)
		if err != nil {
			continue
		}
		diff := time.Until(start)
		if diff <= 0 || diff > time.Hour {
			continue
		}
		current[e.ID] = struct{}{}
		if _, seen := state.seenEventIDs[e.ID]; seen {
			continue
		}
		if state.seeding {
			continue
		}
		minutes := int(diff.Minutes())
		emitWatchEvent(watchEvent{
			Type: "event_soon", TS: ts, ID: e.ID, Title: e.Title,
			StartAt: e.StartAt, MinutesUntil: intPtr(minutes),
		}, fmt.Sprintf("EVENT SOON       %s starts in %d min", e.Title, minutes))
	}
	state.seenEventIDs = current
}

// pollPoints reports point balances that changed since the last poll. A
// profile seen for the first time is recorded silently, like seeding.
func pollPoints(ctx context.Context, client *lib.Client, state *watchState, ts string) {
	points, err := client.GetRewardPoints(ctx, frameID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[%s] Error listing points: %v\n", watchClock(ts), err)
		return
	}
	for _, p := range points {
		id := strconv.Itoa(p.CategoryID)
		prev, known := state.balances[id]
		state.balances[id] = p.CurrentPointBalance
		if state.seeding || !known || prev == p.CurrentPointBalance {
			continue
		}
		if state.name(id) == "" {
			state.loadNames(ctx, client) // a profile added since the watch started
		}
		name := state.name(id)
		who := name
		if who == "" {
			who = "category " + id
		}
		delta := p.CurrentPointBalance - prev
		emitWatchEvent(watchEvent{
			Type: "points_changed", TS: ts, CategoryID: id, Name: name,
			From: intPtr(prev), To: intPtr(p.CurrentPointBalance), Delta: intPtr(delta),
		}, fmt.Sprintf("POINTS CHANGED   %s %d → %d (%+d)", who, prev, p.CurrentPointBalance, delta))
	}
}

func init() {
	rootCmd.AddCommand(watchCmd)
	watchCmd.Flags().IntVar(&watchInterval, "interval", 60, "Poll interval in seconds")
	watchCmd.Flags().StringVar(&watchResources, "resources", resourceAll, "Comma-separated resources to watch: rewards,chores,calendar,lists,routines,meals,photos,points")
	watchCmd.Flags().StringVar(&watchFormat, "format", "", "Event format: ndjson (default when stdout is not a terminal), pretty (default in a terminal) or text (default with -o table)")
	watchCmd.Flags().StringVar(&watchExec, "exec", "", "Shell command to run per event, with the event JSON on stdin and SKYLIGHT_EVENT_TYPE/ID/TS set")
	watchCmd.Flags().DurationVar(&watchExecWait, "exec-timeout", 30*time.Second, "How long one --exec run may take")
	registerEnumFlagCompletion(watchCmd, "format", watchFormatNDJSON, watchFormatPretty, watchFormatText)
	watchCmd.Flags().BoolVar(&watchPersist, "persist", false, "Persist reward deduplication state to disk across restarts (~/.skylight/poller-state.json)")
	registerEnumFlagCompletion(watchCmd, "resources",
		"rewards", "chores", "calendar", "lists", "routines", "meals", "photos", "points", "all")
}
