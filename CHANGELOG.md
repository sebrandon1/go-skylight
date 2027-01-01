# Changelog

All notable changes to this project will be documented in this file.

## [Unreleased]

### Breaking
- Noted retroactively: since #233 (v0.1.8, July 2026), `reward points` prints `[{name, balance}]` instead of the API's `[{category_id, current_point_balance}]`. Scripts still reading `.current_point_balance` get nothing (and `// 0` yields 0); read `.balance` instead. `.category_id` is back as of #626, now as a string (#626)
- Failures no longer always exit 1: see the exit codes above. Scripts that test `$? -ne 0` are unaffected; scripts that test `$? -eq 1` need updating. `bounty delete --all` now exits 7 when some deletions fail, instead of 0 (#629)

### Added
- `reward points` JSON includes each balance's profile `category_id` (a string, like `assignee_id` on chores), so balances can be joined with chores by ID. `analytics` assignee entries add `category_id` and `points_earned`, the points of chores completed in the window; the text report gains an `EARNED` column (#626)
- Golden tests for the JSON output of `reward points`, `analytics`, `chore list`, `status`, `home` and `export` in `cmd/testdata/json/`. Removing or renaming a JSON field is now a breaking change that needs a CHANGELOG entry (#626)
- Every date flag accepts relative dates as well as `YYYY-MM-DD`: `today`, `tomorrow`, `yesterday`, `+3d`, `-7d`, `+2w`, `-1m` (month ends clamp), `mon`...`sun` (the next occurrence, counting today), `last-mon`...`last-sun`, `week-start` and `month-start`. They resolve to the local date before any API call, and an invalid value lists the accepted forms (#627)
- `lib.WithAccessToken` seeds a `NewClientWithRefreshToken` client with a saved access token, skipping the initial exchange; the first 401 renews as usual (#628)
- Documented exit codes: 2 usage error, 3 authentication, 4 not found, 5 rejected by the API, 6 retryable (rate limit, network, 5xx), 7 partial failure of a bulk command; 1 stays for anything else. They are listed in `skylight --help` and `docs/cli-reference.md` (#629)
- With `--output json` (the default) a failure also prints one JSON line on stderr after the message, with `kind`, `exit_code` and `message`, plus `http_status`, `api_code`, `resource`/`id`, `retry_after_seconds`, `succeeded`/`failed` and `hint` when known (#629)
- Guided login: in a terminal, `skylight login` asks for a missing email and password (the password is not echoed) and saves the credentials by default. `--password-stdin` reads the password from stdin for scripts, so it stays out of shell history and `ps`. After logging in, the account's frame is saved when there is only one; with several, a terminal prompt asks which one (#630)
- Profiles by name: every flag that takes a profile ID (`--assignee-id`, `--assignee-ids`, `--category-id`, `--category-ids`, `--profile-id`, on chores, calendar, rewards, routines, bounties, rotations, buddy, categories, profiles and Magic Import) also accepts the profile's name, matched exactly ignoring case: `--assignee-id sam`. Names are resolved with at most one category lookup per run, before any write; an unknown or ambiguous name fails and lists the profiles with their IDs. All-digit values are IDs and cost no lookup (#631)
- `watch --resources points` emits `points_changed` events (`category_id`, `name`, `from`, `to`, `delta`) when a star balance changes (#634)
- `watch --exec CMD` runs a command per event, in order, with the event JSON on stdin and `SKYLIGHT_EVENT_TYPE`/`ID`/`TS` in the environment. It has an `--exec-timeout` (default 30s), and failures warn without stopping the watch (#634)
- `watch --format ndjson|pretty|text` (#634)
- `chore_completed` events gain `points` and `assignee_name`. `reward_redeemed` events gain `name` (#634)

### Changed
- **Exit code change:** a confirmation prompt that reaches EOF on stdin without an answer (cron, CI, `< /dev/null`) now fails with exit 1 and asks for `--yes`, instead of exiting 0 having done nothing. Scripts that ran destructive commands without `--yes` and without a terminal were silently doing nothing and now fail. An explicit `n` or a blank Enter prints `Aborted.` and still exits 0, and piped answers (`echo y | ...`) still work (#625)
- **Exit code change:** an unknown subcommand under a command group (`skylight calendar wek`, `skylight frame schedule lsit`) now exits 1 with a "Did you mean" suggestion, instead of printing the group's help and exiting 0. A group with no subcommand still prints help and exits 0, without logging in (#625)
- The CLI authenticates only when a command calls the API, so `completion`, `template`, `config`, `help` and `--version` work offline and never rotate the refresh token. `source <(skylight completion zsh)` no longer logs in on every new shell (#628)
- The CLI reuses its access token across runs: it caches it in `~/.skylight/session.json` (0600, written under the config lock, bound to the config's refresh token by hash) until 60 s before it expires. Consecutive commands and overlapping scripts no longer rotate the refresh token, and revoke each other's access tokens, on every run. A run whose token another run already renewed picks up that token instead of rotating again. Tokens passed with `--refresh-token` or only through `SKYLIGHT_REFRESH_TOKEN` are not cached (#628)
- A command run with no credentials configured says `not logged in. Run 'skylight login' (or set SKYLIGHT_REFRESH_TOKEN)` instead of `creating client: user ID and token are required`. The missing-frame error now points at `skylight frame list` instead of `skylight frame devices`, which itself needs a frame (#630)
- New dependency: `golang.org/x/term`, for the hidden password prompt (#630)
- `reward create|update --category-ids` and `reward remove-stars --assignee-id` take strings instead of integers, so they also accept names (#631)
- `watch` writes one JSON object per line (NDJSON) when stdout isn't a terminal, so `skylight watch | while read -r line` and `| jq` work. In a terminal the output is unchanged, and `--format pretty` restores the indented output anywhere. The `Watching …` banner and `Stopped.` now go to stderr. Event `ts` is RFC 3339 instead of `HH:MM:SS`. Text output still shows the time of day (#634)

### Fixed
- `calendar week`, `calendar day` and `calendar schedule`, and the events in `home`, `status`, `watch` and `analytics`, include the last day they cover. The API excludes `date_max`, so `calendar week` had no Sunday events and `calendar day` and `status` had none at all. Meals in `home`, `status` and `watch` are fixed the same way (#621)
- `analytics` lists chores with the same count in title order, so `top_chores` no longer changes order between runs (#626)

## [v0.2.14] - 2026-12-18

### Added
- `buddy` command group for a profile's Buddy character: `buddy character get|set` reads and changes its kind, color (#346) and worn accessories (hat, shirt, pants, shoes); `buddy accessories` lists the accessory shop with the profile's star balance; `buddy accessories unlock` unlocks an accessory, spending stars. Library: `GetBuddyCharacter`, `UpdateBuddyCharacter`, `ListBuddyAccessories`, `UnlockBuddyAccessory` (#463, #346)
- Calendar events assigned to several Profiles: `CalendarEvent.CategoryIDs` lists all of them, and `import` restores all of them. Calendar events also expose `Location`, `Timezone`, `Status`, `Kind`, `Source`, `CalendarID`, `OwnerEmail`, `UID`, `InvitedEmails`, `Recurring`, `RRule`, `MasterEventID` and `Editable` (#607)
- `--category-id` on `calendar create`, `create-countdown` and `update` is repeatable and comma-separated, assigning an event to several Profiles. On `update` it replaces the event's Profiles, and `--category-id=` clears them. `CalendarEventData.ClearCategories` sends `category_ids: []` (#612)
- `CalendarEventData` sends `Location`, `Timezone` and `RRule` (#609)
- `calendar month`: calendar events as Mon-Sun weeks. By default it shows 5 weeks (`--weeks N`) starting with the current week in the frame's timezone, like Skylight's month view; `--month YYYY-MM` shows that whole month. Weather is not included, since the API returns none (#310)
- `story list` and `story play` for Skylight Buddy audio stories. `play` starts a story on a Buddy device, optionally from `--position`. Without `--device-id`, it uses the frame's only Buddy. The library adds `ListStories`, `PlayStory` and the `Story` type (#615)
- `frame schedule list|get|create|update|delete` manages a device's sleep, OK-to-Wake and screensaver schedule blocks: several bedtimes per week, the sleep nightlight, the OK-to-Wake glow color, and screensaver time blocks for weekdays and weekends. The library adds `SleepScheduleBlock`, `ListSleepScheduleBlocks`, `GetSleepScheduleBlock`, `CreateSleepScheduleBlock`, `UpdateSleepScheduleBlock`, `DeleteSleepScheduleBlock`, and `WeeklyRRule` (#529, #535)
- `member list|invite|set-role|block|unblock` manage household member access: list members with their email, role and status, invite by email, switch a member between `member` and `sender_only`, and block or unblock (approve) a member. Library: `ListMembers`, `InviteMember`, `SetMemberRole`, `BlockMember`, `ApproveMember` and the `Member` type (#600)
- Walmart as a grocery order provider (beta): `grocery order --provider walmart` matches a list's items to products at the household's saved Walmart store, sends the matched products to a Walmart cart and prints the cart URL and the unmatched items. A saved store is required: `grocery stores --retailer walmart --postal-code ZIP` finds stores, and `grocery store-preference [set]` shows or saves the household's store. `grocery order` also gains `--dry-run`; Instacart stays the default provider. Library: `ListGroceryStores`, `GetGroceryStorePreference`, `SetGroceryStorePreference`, `MatchGroceryItems`, `CreateGroceryHandoff`, `GroceryItemMatches.HandoffItems` (one cart line per product, quantities summed like the app), the `GroceryErr*` error codes with `IsStorePreferenceMissing`, and `APIErrorCode` to read the `code` of an API error body (#568)
- `magic-import list|show|create|approve|undo`: review Magic Import drafts (AI-parsed events, recipes, meals, list items and menus), approve them by type, or undo an import. `ListMagicImports`, `GetMagicImport`, `CreateMagicImport`, `ListMagicImportItems`, `ListMagicImportDraftEvents`, `ListMagicImportDraftRecipes`, `ListMagicImportDraftMeals`, `ListMagicImportDraftLists`, `ListMagicImportDraftListItems`, `MagicImportPendingDraftIDs`, `ApproveMagicImportItems` and `UndoMagicImport`. `Recipe` and `MealSitting` gain `Status` (#471)

### Changed
- `calendar create` and `update` send `category_ids` instead of the single `category_id`. Through the API, a single `category_id` on update also replaced every Profile the event had (#612)

### Fixed
- `import` restores a calendar event's location and timezone, and recreates a recurring event as one series with its rule instead of one event per exported occurrence. A changed occurrence of a series that is also in the backup is skipped (#609)
- `ListCalendarEvents` (and so `GetCalendarEvent`) now requests `include=categories,calendar_account,event_notification_setting` like the web app. With it the API returns every Profile assigned to an event, not just one (#607)

## [v0.2.13] - 2026-12-11

### Added
- A regression test that guards post-quantum TLS key exchange (X25519MLKEM768) on the API client (#605)

### Changed
- Go toolchain bumped to 1.27.5 (#611)
- `govulncheck` bumped to v1.10.0 (#599); `spf13/pflag` bumped to 1.1.0 (#603); `go-toolbox` bumped to 0.1.4 (#608)

### Fixed
- `calendar get` no longer always returns "not found". The API has no single-event endpoint, so `GetCalendarEvent` searches events from two years ago to three years ahead (#602)
- Required flags given an empty or whitespace value (for example `--chore-id ""`) are now rejected before login, naming each flag, instead of producing a malformed request (#602)

## [v0.2.12] - 2026-11-24

### Fixed
- `calendar create-countdown` no longer fails with HTTP 500. It sends a standard all-day event with `countdown_enabled: true`, like the web app. `calendar update --countdown=true|false` toggles it, and every event reports `countdown_enabled`. `CalendarEventTypeCountdown` is deprecated (#598)
- `chore complete` and `chore skip` on a routine occurrence ID without a time suffix no longer fail with 422 "instance_time can't be blank". The time slot is looked up from the occurrence (#597)

## [v0.2.11] - 2026-11-17

### Added
- `chore all` (alias `task all`): the All Tasks view, one entry per series bucketed late/today/today_timed/any_day/future; `ListAllTasks` (#586)
- `routine habits`: habit-tracked routines with current/longest streak and weekly progress; `Chore.Habit`/`Routine.Habit` and `ListHabits` (#587)
- `chore create/update --due-time HH:MM` and `chore notifications show|set` for frame-wide task due/completed notifications; `GetTaskNotificationSettings`, `UpdateTaskNotificationSettings`, `ValidateStartTime` (#588)
- Linked tasks: `chore create --assignee-ids`, `chore update/delete --apply-to-profiles all|one`; `CreateLinkedChore`, `DeleteLinkedChore` and `Chore.LinkedTaskGroupID` (#589)
- `--emoji-icon` on `calendar create`, `create-countdown` and `update`; `CalendarEvent.EmojiIcon` (#590)
- `import` into a different frame remaps people by label (including meal-sitting profiles) and links sittings to the recipes created in that run (#591)
- `--profile-id` on `meal create-sitting`, `update-sitting` and `sittings`: assign meals to household profiles; `MealSitting.ProfileIDs` (#592)
- `addon settings` / `addon set`: the household add-on switches (Disney Mode); `GetHouseholdConfig`, `UpdateHouseholdConfig` (#593)

### Changed
- Default API version bumped from `2026-08-05` to `2026-10-15`, the version Skylight's own web app sends. `SendMessage` now sends `all_devices: true`, which that version requires (#575)
- Go toolchain bumped to 1.27.4 to fix GO-2026-6859 (net/http MaxBytesReader race) (#583)

### Fixed
- `list update-item` and `grocery update-item`: `--completed=false` alongside other flags is no longer silently dropped. `ListItemData.Completed` is now `*bool` — nil leaves the status unchanged, `&true` completes, `&false` un-completes. **Breaking**: library callers that set `Completed: true` must change to `Completed: &trueVar` (#577)
- `list update-item` and `grocery update-item` with no flags now return an error instead of sending a no-op request that un-completes the item as a side effect (#577)
- `ListPhotos` no longer returns a `next_page_token` after the last page (the API sends one on empty pages). Callers can now stop on `next == ""` without also checking `len(page) == 0` (#578)
- `RewardsPoller`: fixed a lifecycle hang on stop and a panic (#576)
- Calendar events now report their profile as `category_id` (the API sends a to-one `category` relationship) (#590)
- `meal get-sitting`, `update-sitting` and `sitting-recipe` no longer 404: they act on one dated occurrence and require `--date`. **Breaking**: `GetMealSitting`, `UpdateMealSitting` and `GetSittingRecipe` take a date argument (#592)

## [v0.2.10] - 2026-11-10

### Added
- `frame tabs` and `frame update --hide-tabs/--show-tabs/--device-id`: show and hide navigation tabs on a device (#537)
- `GetDeviceConfig`, `UpdateDeviceTabs`, `HideableTabs` and the `DeviceConfig` type (#537)
- `message list|send|update|delete`: household text messages, sent now or scheduled with optional recurrence (#542)
- `ListMessages`, `SendMessage`, `UpdateMessage`, `DeleteMessage` and the `Message`/`MessageData` types (#542)
- `import --dry-run` honors `--skip-existing` and matches overdue chores; `--skip-existing` no longer creates duplicates (#552, #564, #573)
- `calendar list` and `meal sittings` default to a date range (#572)

### Changed
- HTTP helpers, typed errors and retry now come from `github.com/sebrandon1/go-toolbox`; the exported error types are now type aliases of `httpx` types, so existing code still compiles (#540, #541)
- Go toolchain bumped to 1.27.3 to fix GO-2026-6809 (#536)
- Long-running clients refresh expired access tokens (#554, #567)
- POSTs are no longer retried on 5xx, and CLI bulk writes are rate-limited (#556, #566)
- Config saves are atomic and refresh-token rotation is serialized (#548, #558)

### Fixed
- Documented `SKYLIGHT_*` environment variables are now honored by the CLI (#547, #559)
- `login --save` no longer prints tokens after a successful login (#570)
- `watch` no longer hangs on the photo page after the last (#571)
- `photo download` streams to disk and exits non-zero when downloads fail (#511, #560)
- `export` exits non-zero when photos are missing from the backup (#557, #561)
- `import` keeps calendar event and meal fields, and no longer recreates bounties already restored by chores and rewards (#550, #551, #562, #563)
- `template save`/`apply` keep recurrence and create rewards with a category (#553, #565)

## [v0.2.9] - 2026-10-13

### Added
- `routine create`/`routine update`: `--emoji-icon`, `--points` and `--track-habit` (#532)
- `RoutineUpdateData`: `EmojiIcon`, `Points` and `TrackHabit`, sent by `UpdateRoutine`; `TrackHabit` is a `*bool` so `false` turns habit tracking off (#532)

### Fixed
- `routine get` now correctly fetches a routine by scanning the chore list (matching `GetChore`'s approach) rather than calling a non-existent single-item endpoint that the API rejects with "chore not found" (#533)

## [v0.2.8] - 2026-10-09

### Added
- `Routine`/`RoutineData`: `EmojiIcon`, `Points` and `TrackHabit` (habit tracking), read from the API and sent on create
- `Chore`/`ChoreData`: `TrackHabit` (routines only), read from the API and sent on create
- `Chore`/`ChoreData`: `RenewalUnit` and `RenewalInterval` (repeat a set time after completion), read from the API and sent on create/update

### Security
- Bound HTTP response body reads in the client: success bodies are capped at 32 MiB and error bodies at 64 KiB (#513, #523)
- Go toolchain bumped to 1.27.2 to fix eight standard-library vulnerabilities flagged by govulncheck (#530)

### Fixed
- `export`/`import`: routines lost their icon, points and habit tracking; now kept (#525, #526)
- `import`: chores that repeat a set time after they're completed were recreated as one-off chores that never came back (#527, #528)
- `export`: a chore's repeat-after-completion unit and interval were not captured; now included (#527, #528)

## [v0.2.7] - 2026-10-06

### Added
- `bounty delete --all` for bulk delete, and `--after`/`--before` flags on `bounty list` (#515, #517)
- `import --skip-existing` for idempotent re-import (#510)
- Documented `calendar schedule`, `import --skip-existing` and the profile/label commands (#512, #514)
- `chore list` up-for-grabs discoverability improvements (#516)

### Fixed
- `photo download` sanitizes filenames against path traversal (#272, #509)
- `printJSON` exits gracefully instead of panicking (#502, #506)

## [v0.2.6] - 2026-10-05

### Changed
- `status` counts list items from `ListLists` instead of one `GetList` per list; its JSON output no longer has `list_errors` (#494)

### Added
- `ListItem`/`ListItemData`: `Section`, read from the API and sent by `AddListItem` and `UpdateListItem`
- `Reward`: `Description` and `RespawnOnRedemption`, read from the API; `RewardData`: `Description`, sent on create/update

### Fixed
- `export`: lists were saved without their items; `ListLists` now returns each list's items, so the `list all`, `grocery list` and `home` ITEMS column is no longer always 0 and their JSON output includes `list_items` (#493, #494)
- `import`: list items are recreated in their original order with their completed status and section (#493, #494)
- `list create`/`list update --hide-from-frame` had no effect (the API field is `hide_on_device`); `export` now records it and `import` restores it (#495, #496)
- `import`: every reward failed to create because the API requires a category; rewards are now created for their exported assignee with their description and repeat-after-redeem setting (#497, #498)
- `export`: reward description and repeat-after-redeem setting were not captured; now included (#497, #498)
- `import`: rewards with no category in the export now emit a clear "no category in export; skipping" message instead of a cryptic strconv error (#499)

## [v0.2.5] - 2026-09-30

### Changed
- Default API version bumped from `2026-06-01` to `2026-08-05` to support upcoming linked tasks feature (multi-assignee chores) (#491)

## [v0.2.4] - 2026-09-30

### Added
- `Chore`/`ChoreData`: `StartTime` (due time, `HH:MM`) and `EmojiIcon`, read from the API and sent on create/update

### Fixed
- Integration tests: add refresh token authentication to bypass Cloudflare blocks; remove CI integration workflow as tests require personal credentials (#487)
- `import`: recurring chores were recreated as one one-off chore per exported occurrence; now each series is recreated once from its rule with its due time, icon, description and up-for-grabs flag. Ended series and completed one-offs are skipped, and the `--dry-run` count matches what is created (#488, #489)
- `export`: up-for-grabs chores were missing, and chore due time and icon were not captured; now included (#488, #489)

## [v0.2.3] - 2026-09-29

### Added
- `calendar schedule` — agenda-style view of upcoming events with date grouping and time formatting (#473, #486)
- `frame list-albums` — list all photo albums available on the frame (#485)

### Fixed
- `chore create`/`chore update`: recurrence flags (`--frequency`, `--recurrence-days`, `--interval`, `--end-date`) were silently ignored; now properly sent as an RRULE via the `create_multiple` endpoint (#481)
- `GetChore` rewritten to use the list endpoint with date-window filter instead of searching the full month; composite instance IDs now extract the embedded date for the query window (#482, #484)
- `DeleteChore` integration tests now properly sweep recurring chores with `DeleteRecurringChore` instead of leaving orphaned instances (#483)
- `--recur-from` documented as having no effect (the API does not store it) (#481)

## [v0.2.2] - 2026-09-21

### Fixed
- `DeleteChore` split into `DeleteChore` (one-time) and `DeleteRecurringChore` (recurring) — the Skylight API now rejects `apply_to=all` on non-recurring chores (#475)
- Bump default `skylight-api-version` header from `2026-03-01` to `2026-06-01` to support deletion of Up for Grabs chores (#476)
- Integration test cleanup failures now surface as `t.Errorf` instead of silent `t.Logf`; `IsNotFound` typed checks replace fragile string-contains error matching (#475)

### Added
- Integration test pre-run sweep (`TestMain`) removes `integration-test-*` artifacts left by interrupted runs (#475)

### Changed
- Go version updated to 1.27.1 (`go.mod`, CI, Dockerfile) (#472)
- Dependency: `golang.org/x/time` bumped to v0.16.0 (#474)

## [v0.0.12] - 2026-03-18

### Changed
- Bump `github.com/cpuguy83/go-md2man/v2` from v2.0.6 to v2.0.7
- Bump `github.com/spf13/pflag` from v1.0.9 to v1.0.10

## [1.0.0] - 2026-03-16

### Added
- **Functional options** for `NewClient` / `NewClientWithToken`: `WithBaseURL`, `WithHTTPClient`, `WithLogger`, `WithRateLimit`, `WithRetry`
- **Retry logic** with exponential backoff and full jitter using `crypto/rand`; respects `Retry-After` headers on 429 responses
- **Token-bucket rate limiter** (`golang.org/x/time/rate`) wrapping all outgoing HTTP calls
- **Typed errors**: `AuthError`, `NotFoundError`, `RateLimitError`, `NetworkError` — use `errors.As` to inspect
- **slog-based debug logging** middleware; authorization headers are always redacted
- **`RewardsPoller`** — goroutine-based poller that streams `RedemptionEvent` values for newly redeemed rewards
- **Local JSON deduplication state** for `RewardsPoller` so restarts do not re-fire events
- **Table-driven tests** for all exported library functions
- **`Example_` functions** in `lib/example_test.go` for pkg.go.dev rendering
- **Go version matrix** in CI (`1.25.x` + `1.26.x` × ubuntu + macos)
- `CONTRIBUTING.md` with breaking-change policy and conventional commit format

### Changed
- All resource methods now resolve URLs via `c.effectiveURL()` so `WithBaseURL` is honoured without swapping the package-level `SkylightURL`
- README rewritten with architecture overview, quick-start, and full API reference table

## [v0.0.8] - 2026-03-12

### Added
- `--version` flag with build-time version injection via ldflags
- Govulncheck step in CI pipeline
- SHA256 checksums.txt uploaded as release asset

### Changed
- Consolidated Ubuntu and macOS CI workflows into a single matrix-based workflow
- Release binaries now include version string via ldflags

## [v0.0.7] - 2026-03-10

### Added
- Dashboard command aggregating today's events, chores, points, meals, and lists
- Bounty commands (create chore + paired reward together, list matched pairs)
- Chore rotation command for rotating assignments across family members
- CLAUDE.md project instructions

## [v0.0.6] - 2026-03-10

### Fixed
- Recurring field omitted from JSON when set to false (changed from `omitempty` to pointer)

## [v0.0.5] - 2026-03-09

### Fixed
- Request body format: send flat JSON instead of wrapped objects to match API expectations

## [v0.0.4] - 2026-03-09

### Fixed
- JSON-API response parsing for sessions, chores, and rewards (envelope unwrapping)

## [v0.0.3] - 2026-03-09

### Added
- Chore list filters (date, status, assignee, after, before, include-late)
- Reward create options (emoji-icon, no-respawn, category-ids)
- Auto-login when email/password flags are set
- Client reuse across commands via `getClient()` helper

### Fixed
- Goconst lint: reference `loginCmd.Name()` instead of string literal

## [v0.0.2] - 2026-03-09

### Added
- macOS CI workflow and nightly schedule

## [v0.0.1] - 2026-03-06

### Added
- Initial release with CLI and Go library for Skylight Calendar API
- Session login (email/password authentication)
- Calendar events (list, create, update, delete)
- Source calendars (list)
- Chores (list, create, update, delete)
- Lists and list items (CRUD operations)
- Rewards (list, create, update, delete, redeem, unredeem, points)
- Recipes and meals (CRUD, sittings, grocery list)
- Categories, frame info, devices, avatars, colors
- Comprehensive test coverage for lib and cmd packages
