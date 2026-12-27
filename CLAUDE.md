# go-skylight

Go CLI and client library for the [Skylight Calendar](https://www.ourskylight.com/) API. Provides command-line access to manage frames, calendars, chores, rewards, lists, meals, messages, Buddy stories, household members, photos, routines, groceries (Instacart or Walmart ordering), and family member categories on Skylight devices.

## Go Version

Go 1.27.0 minimum, toolchain 1.27.5 (see `go.mod`)

## Dependencies

- `github.com/spf13/cobra` -- CLI framework
- `golang.org/x/time` -- Rate limiter for API client
- `golang.org/x/term` -- Hidden password prompt for `login`

## Build / Test / Lint

```bash
make build              # go build with version injection via ldflags → ./skylight
make test               # go test ./... -v
make lint               # golangci-lint run ./...
make vet                # go vet ./...
make clean              # rm -f skylight
make integration        # go test with -tags integration (full API, requires credentials)
make integration-read   # integration tests limited to read-only operations
```

Run `make lint` before committing and fix any issues.

The build target injects version via ldflags: `-X main.Version=$(git describe --tags --always)`. Use `./skylight --version` to verify.

## Project Structure

```
main.go                       # Entrypoint, sets Version, calls cmd.Execute()
cmd/                           # Cobra command definitions
  root.go                      # Root command, persistent flags (--email, --password, --token, --user-id, --frame-id, --config, --refresh-token, --device-fingerprint, --output, --quiet), version
  constants.go                 # Shared config-key names and subcommand strings
  completion.go                # Shell completion command (bash/zsh/fish/powershell)
  session.go                   # login command (with --save flag for config file, --password-stdin)
  login_prompt.go              # login prompts: email, hidden password, frame selection
  config.go                    # Config file loading/saving (~/.skylight/config)
  configcmd.go                 # config show|get|set|unset|edit subcommands
  frame.go                     # frame list, info, devices, tabs, avatars, colors, list-albums, set-album, update
  frame_schedule.go            # frame schedule list|get|create|update|delete — per-device sleep/OK-to-Wake/screensaver blocks
  calendar.go                  # calendar list, get, create, create-countdown, day, week, schedule, update, delete, sources, source-enable/disable
  calendar_schedule.go         # `schedule` subcommand — agenda view builder
  calendar_week.go             # Weekly calendar view builder (Mon-Sun slots)
  calendar_month.go            # `month` subcommand — Mon-Sun weeks from the current week, or a full --month YYYY-MM grid
  chore.go                     # chore list (with --week), get, search, create, update, delete, complete, skip, claim, all (also registers the `task all` alias)
  chore_notifications.go       # chore notifications show|set — frame-wide task notification settings
  chore_streak.go              # chore streak — per-assignee completion streak stats
  chore_week.go                # Weekly chore view builder (Mon-Sun slots)
  reward.go                    # reward list, get, create, update, delete, redeem, unredeem, points, remove-stars
  reward_remove_stars.go       # reward remove-stars — deduct points from a user balance
  list.go                      # list all, info, create, update, delete, add-item, update-item, delete-item, delete-section, reorder-item, clear-completed, task-box-item
  meal.go                      # meal categories (CRUD), recipes (create, update, delete), sittings (CRUD), plan, sitting-recipe, grocery list
  category.go                  # category list, create, update, delete
  profile.go                   # profile list, create, update, delete (household member profiles)
  label.go                     # label list, create, update, delete (event/task labels)
  message.go                   # message list, send, update, delete (household text messages)
  story.go                     # story list, play (Buddy audio stories; play auto-selects the frame's Buddy)
  member.go                    # member list, invite, set-role, block, unblock (household member access)
  magic_import.go              # magic-import list|show|create|approve|undo — review and approve AI import drafts
  template.go                  # template save|apply|list|delete (stored in ~/.skylight/templates/)
  photo.go                     # photo list, upload, delete, download
  routine.go                   # routine list, habits, get, create, update, delete
  grocery.go                   # grocery list, create, show, delete, add, add-recipe, update-item, delete-item, organize, order, clear
  grocery_store.go             # grocery stores, store-preference [set], and the Walmart (beta) path of grocery order
  bounty.go                    # bounty (chore + reward pair) create/list/update/delete
  rotation.go                  # chore rotation — generate rotating assignments across members
  addon.go                     # addon list|settings|set — frame add-ons, household add-on switches
  buddy.go                     # buddy character get|set, buddy accessories [unlock] — per-profile Buddy character and accessory shop
  analytics.go                 # analytics — family activity stats over a time period
  export.go                    # export — dump frame data to JSON file
  import.go                    # import — restore frame data from export JSON file
  import_remap.go              # Cross-frame import: remap categories by label, link sittings to new recipes
  watch.go                     # watch — poll for changes and print events as they happen (rewards, chores, calendar, lists, routines, meals, photos, points)
  watch_emit.go                # watch event struct, ndjson/pretty/text emitter, --exec hook runner
  home.go                      # home — weekly combined view of events, tasks, lists, meals, routines
  status.go                    # status — quick overview of the connected frame
  week.go                      # Generic weekly slot builder (used by chore_week and calendar_week)
  fanout.go                    # runConcurrent — bounded parallel API calls (used by status)
  table_output.go              # Table renderers for all resource types (--output table)
  table_all_tasks.go           # Table renderer for the All Tasks view (chore all / task all)
  helpers.go                   # printJSON, printOutput, printSuccess, printDryRun, table writer, utilities
  *_test.go                    # Unit tests
lib/                           # API client library
  client.go                    # HTTP client, auth, request helpers (get/post/put/patch/delete)
  session.go                   # Login (POST /api/sessions), OAuth2 refresh token flow
  structs.go                   # All API types and request/response structs
  options.go                   # ClientOption functional options (WithBaseURL, WithHTTPClient, WithAPIVersion, WithRetry, WithRateLimit, WithLogger)
  errors.go                    # Typed errors: AuthError, NotFoundError, RateLimitError, NetworkError, ValidationError; IsAuthError/IsRateLimited/IsValidation helpers; APIErrorCode reads an error body's "code"
  retry.go                     # Retry with exponential backoff, jitter, and rate limiting
  poller.go                    # RewardsPoller — background poll loop with persistent dedup state
  doc.go                       # Package-level godoc
  calendar.go                  # Calendar event CRUD, source calendars
  category.go                  # Category CRUD (list, create, update, delete), plus profile and label CRUD
  message.go                   # Household messages (API "nudges"): list, send, update, delete
  story.go                     # Buddy audio stories: ListStories (GET /stories), PlayStory (POST .../devices/{id}/story_playback/play)
  member.go                    # Household member access (frame_users): ListMembers, InviteMember, SetMemberRole, BlockMember, ApproveMember
  chore.go                     # Chore CRUD (JSON-API format)
  chore_all.go                 # All Tasks view (GET /frames/{id}/chores/all): ListAllTasks, buckets late/today/today_timed/any_day/future
  magic_import.go              # Magic Import (auto creation intents): list, get, create, created items, drafts (created_events/recipes/meals/lists/list_items), pending draft IDs, bulk approve, undo
  task_notifications.go        # Frame-wide task notification settings (GET/PATCH task_notification_settings)
  household.go                 # Household add-on settings (household_config: Disney Mode switches)
  buddy.go                     # Per-profile Buddy character (GET/PUT buddy_character), accessories list, accessory unlocks (spend stars)
  frame.go                     # Frame info, devices, device tab visibility (device_config), avatars, colors
  sleep_schedule.go            # Per-device sleep schedule blocks (kind sleep|wake|screensaver) CRUD; WeeklyRRule day helper
  list.go                      # List CRUD, list item CRUD, task box items
  meal.go                      # Recipes, meal sittings, meal categories, grocery list
  grocery_store.go             # Walmart (beta) grocery flow: store search, store preference, item matches, cart handoff (HandoffItems aggregates by product), GroceryErr* error codes
  reward.go                    # Reward CRUD, redeem/unredeem, points, remove-stars (JSON-API format)
  bounty.go                    # Bounty (chore + reward pair) create, list, update, delete
  rotation.go                  # Chore rotation generator (rotating assignments across members)
  photo.go                     # Photo list, upload, delete, download
  routine.go                   # Routine create/list/get/update/delete (a routine is a chore with routine:true and a BYHOUR-encoded time slot); ListHabits (routines with habit_tracker streaks)
  *_test.go                    # Unit tests using httptest mock servers
  integration_test.go          # Integration tests (build tag: integration)
  integration_crud_test.go     # CRUD integration tests (build tag: integration)
  example_test.go              # Testable examples for godoc
  config_loader_test.go        # Config loader tests
docs/                          # User and library documentation
  cli-reference.md             # CLI command reference
  library-usage.md             # Library usage guide
  examples/                    # Step-by-step guides (getting-started, chores, rewards, calendar, profiles-and-labels, backup-restore, scripting)
Dockerfile                     # Container image for the CLI
.github/workflows/             # pre-main, release-binaries, docker-publish, update-major-tag
```

## Authentication

Three modes (in order of preference):
1. **OAuth2 refresh token (recommended):** `--refresh-token` / `SKYLIGHT_REFRESH_TOKEN` — auto-rotates tokens, persists to config
2. **Pre-existing bearer token:** `--user-id` + `--token` / `SKYLIGHT_USER_ID` + `SKYLIGHT_TOKEN` (skip login)
3. **Email/password (deprecated):** `--email` + `--password` / `SKYLIGHT_EMAIL` + `SKYLIGHT_PASSWORD` (auto-login via `POST /api/sessions`)

Most commands require `--frame-id` to identify the target Skylight frame.

### Config File

Location: `~/.skylight/config` (override with `--config` flag)

Format (KEY=VALUE, one per line):
```
SKYLIGHT_EMAIL=user@example.com
SKYLIGHT_PASSWORD=secret
SKYLIGHT_TOKEN=abc123
SKYLIGHT_USER_ID=uid456
SKYLIGHT_FRAME_ID=fid789
SKYLIGHT_REFRESH_TOKEN=rt_abc123
SKYLIGHT_DEVICE_FINGERPRINT=00000000-0000-4000-8000-000000000001
SKYLIGHT_OUTPUT=json
SKYLIGHT_QUIET=false
```

- CLI flags take precedence over config file values
- `login --save` writes credentials to config file after successful login
- Rotated refresh tokens are automatically persisted back to the config file
- Authentication is lazy (`getClient`), and the access token is cached in `session.json` next to the config until shortly before it expires, bound to the config's refresh token by SHA-256; `--refresh-token`/env tokens bypass the cache
- Comments (`#`) and blank lines are supported

## CLI Commands

### Global Flags

- `--output, -o` -- Output format: `json` (default) or `table`
- `--quiet, -q` -- Suppress non-essential success messages
- `--config` -- Config file path (default `~/.skylight/config`)
- `--frame-id` -- Target Skylight frame ID (required by most commands)

### Top-level Commands

- `login` -- Authenticate and print credentials (with `--save` to write config)
- `status` -- Quick overview of the connected frame (chores, events, meals, lists, points)
- `home` -- Weekly combined view of events, tasks, lists, meals, and routines (with `--no-tasks`, `--no-lists`, `--no-meals`, `--no-routines`)
- `analytics` -- Family activity statistics over a time period (with `--days` or `--start-date`/`--end-date`)
- `watch` -- Poll for changes and print events as they happen (with `--interval`, `--resources`, `--persist`, `--format ndjson|pretty|text`, `--exec CMD`, `--exec-timeout`; NDJSON when piped, status on stderr)
- `export` -- Dump frame data to JSON file (with `--output-file`, `--resources`, `--days`)
- `import` -- Restore frame data from export JSON file (with `--file`, `--dry-run`, `--resources`, `--skip-existing`)
- `bounty create|list|update|delete` -- Chore + reward pairs
- `rotation create` -- Rotating chore assignments
- `template save|apply|list|delete` -- Named chore+reward templates (stored in `~/.skylight/templates/`)
- `completion bash|zsh|fish|powershell` -- Generate shell completion scripts
- `config show|get|set|unset|edit` -- View and modify the local configuration file
- `task all` -- alias for `chore all`

### Resource Commands

- `calendar list|get|create|create-countdown|day|week|month|schedule|update|delete|sources|source-enable|source-disable` -- Calendar events and source calendars (`month` shows 5 Mon-Sun weeks from the current week by default, or a full month with `--month YYYY-MM`; no weather, the API has none)
- `chore list|get|search|create|update|delete|complete|skip|claim|streak|all|notifications show|set` -- Chore management (list supports `--week` for weekly view; `all` is the All Tasks view, also available as the top-level alias `task all`; create/update accept `--due-time HH:MM`; create supports `--assignee-ids` (linked tasks); delete supports `--apply-to-profiles all|one`)
- `reward list|get|create|update|delete|redeem|unredeem|points|remove-stars` -- Rewards and point management
- `list all|info|create|update|delete|add-item|update-item|delete-item|delete-section|reorder-item|clear-completed|task-box-item` -- List management
- `meal categories|create-category|update-category|delete-category|recipes|recipe-info|create-recipe|update-recipe|delete-recipe|sittings|get-sitting|create-sitting|update-sitting|delete-sitting|sitting-recipe|plan|add-to-grocery` -- Meal planning
- `category list|create|update|delete` -- Family member category management
- `profile list|create|update|delete` -- Household member profile management
- `label list|create|update|delete` -- Event/task label management
- `message list|send|update|delete` -- Household text messages, sent now or scheduled and recurring (Calendar Plus)
- `story list|play` -- Buddy audio stories (`play --story-id ID [--device-id ID] [--position 1m30s] [--dry-run]`; without `--device-id`, uses the frame's only Buddy device)
- `member list|invite|set-role|block|unblock` -- Household member access levels (`--member-id` is the user ID shown by `member list`, not the frame_user `membership_id`; roles `member`/`sender_only`; `unblock` also approves pending requests)
- `magic-import list|show|create|approve|undo` -- Magic Import (API "auto creation intents"): AI-parsed events, recipes, meals and list items. `create` makes drafts by default (`--engine` defaults to `event_importer`); `show` lists drafts of every type from the created_events/recipes/meals/lists/list_items endpoints; `approve --type events|recipes|meals|list-items` approves all pending drafts of that type (events: status `pending_draft_approval`) unless `--ids` is given
- `frame list|info|devices|tabs|avatars|colors|list-albums|set-album|update` -- Frame info and settings (`update --hide-tabs/--show-tabs` sets per-device tab visibility)
- `frame schedule list|get|create|update|delete` -- Per-device sleep mode, OK-to-Wake light and screensaver schedule blocks (`--kind sleep|wake|screensaver`, `--start/--end HH:MM`, `--days mon,tue|weekdays|weekends|daily`, `--light-color`, `--light-brightness`; `--device-id` auto-selects a frame's only device)
- `photo list|upload|delete|download` -- Photo and video management
- `routine list|habits|get|create|update|delete` -- Routine management (a routine is a recurring chore with a morning/afternoon/evening time slot; `habits` lists habit-tracked routines with streaks)
- `grocery list|create|show|delete|add|add-recipe|update-item|delete-item|organize|order|stores|store-preference [set]|clear` -- Grocery list management (`order --provider instacart` (default, `--retailer` slug) or `--provider walmart` (beta: item matches + cart handoff; requires a saved store preference); `stores --retailer walmart --postal-code ZIP`; `store-preference set --store-id ID --postal-code ZIP`)
- `addon list|settings|set` -- Frame add-ons, plus the household add-on switches (Disney Mode)
- `buddy character get|set`, `buddy accessories [unlock]` -- A profile's Buddy character (kind, color, worn accessories) and its accessory shop (`unlock` spends the profile's stars; supports `--dry-run`)

### Legacy `get` Command

The `get` prefix (`get calendar list`, etc.) is still supported but hidden. Prefer the top-level resource commands (`calendar list`, etc.).

### Update Commands

All update commands use `cmd.Flags().Changed()` to only send fields that were explicitly set:

- `chore update --chore-id ID [--title] [--status] [--points] [--assignee-id] [--assignee-ids] [--apply-to-profiles all|one] [--date] [--due-time]` (`--apply-to-profiles` requires `--date`; `--assignee-ids` requires `--apply-to-profiles all`)
- `calendar update --event-id ID [--title] [--start-at] [--end-at] [--all-day] [--color] [--category-id ID,...] [--emoji-icon] [--countdown]` (`--category-id` is repeatable and replaces the event's profiles; `--category-id=` clears them)
- `list update --list-id ID [--title] [--color]`
- `list update-item --list-id ID --item-id ID [--title] [--completed]`
- `reward update --reward-id ID [--title] [--points] [--emoji-icon]`
- `routine update --routine-id ID [--title] [--time-of-day] [--emoji-icon] [--points] [--track-habit]`
- `meal update-recipe --recipe-id ID [--title] [--description] [--ingredients] [--url]`
- `addon set [--disney-profile-pictures=BOOL] [--disney-screensaver=BOOL]`
- `frame schedule update --block-id ID [--kind] [--start] [--end] [--days] [--label] [--enabled] [--light-color] [--light-brightness]` (empty `--end`/`--label`/`--light-color` clears the field)
- `buddy character set --category-id ID [--kind] [--color] [--hat] [--shirt] [--pants] [--shoes] [--dry-run]`

### Delete/Mutate Commands

Several destructive commands support `--dry-run` to preview the action without making API calls:

- `import --dry-run` -- Preview what would be imported
- Delete and redeem commands with `--dry-run` flag

## API Base URL

`https://app.ourskylight.com/api` (set in `lib/client.go` as `SkylightURL`; overridden in tests and via `WithBaseURL` option)

## CI/CD

- Pre-main workflow at `.github/workflows/pre-main.yaml` -- runs lint, test, build on matrix (ubuntu + macos), plus govulncheck
- Release workflow at `.github/workflows/release-binaries.yaml` -- cross-platform binaries (linux/darwin, amd64/arm64) with SHA256 checksums
- Docker images for `linux/amd64` and `linux/arm64`, built from `Dockerfile` by `.github/workflows/docker-publish.yaml`
- `.github/workflows/update-major-tag.yaml` -- moves the major version tag (e.g. `v0`) when a release is published
- Version injected via ldflags at build time
- Linters: goconst, gocritic, gocyclo, misspell, unparam, errcheck, gosec, ineffassign, revive, staticcheck

## Notes

- The Skylight API uses JSON-API format for chores and rewards; the library flattens these into simpler structs.
- Tests use `httptest.NewServer` with a swapped `SkylightURL` for isolation.
- The client library supports functional options (WithRetry, WithRateLimit, WithLogger, WithBaseURL) and typed errors (AuthError, NotFoundError, RateLimitError, ValidationError).
- Do not add `Co-Authored-By` lines to commit messages.
