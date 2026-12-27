# CLI Reference

Resource commands are top-level (e.g. `skylight chore list`).

## Global flags

All commands accept these persistent flags:

| Flag | Notes |
|------|--------|
| `--refresh-token` | OAuth2 refresh token (recommended) |
| `--user-id` / `--token` | Bearer access token pair (alternative to refresh token) |
| `--frame-id` | Target frame for resource commands |
| `--config` | Config file path (default `~/.skylight/config`) |
| `--device-fingerprint` | Stable device UUID used with OAuth |
| `--output` / `-o` | `json` (default) or `table` |
| `--quiet` / `-q` | Suppress non-essential success messages |
| `--version` | Print the version and exit |
| `--email` / `--password` | **Deprecated** — use `--refresh-token` instead |

### Confirmations and exit codes

Destructive commands (delete, redeem, block, remove-stars, ...) ask `[y/N]` on stderr before acting. `--yes` skips the prompt and `--dry-run` prints what would happen without calling the API.

- Answering `y`/`yes` proceeds. Answering `n`, or pressing Enter, prints `Aborted.` and exits 0.
- Piped answers work: `echo y | skylight chore delete --chore-id ID` deletes.
- If stdin is closed or empty before any answer (cron, CI, `< /dev/null`), the command makes no API call and exits 1 with an error asking for `--yes`.

A mistyped subcommand (`skylight calendar wek`) exits 2 (usage error, see [Exit codes](#exit-codes)) with a "Did you mean" suggestion. A command group with no subcommand (`skylight calendar`) prints its help and exits 0.

### Dates

Every date flag (`--after`, `--before`, `--date`, `--start-date`, `--end-date`, `--date-min`, `--date-max`, `--due-date`, `--defer-until`, `--week`, ...) takes `YYYY-MM-DD` or one of these relative forms:

| Input | Meaning |
|---|---|
| `today`, `tomorrow`, `yesterday` | |
| `+3d`, `-7d`, `+2w`, `-1m` | days, weeks or months from today (`-1m` from 03-31 is 02-28) |
| `mon` ... `sun`, `monday` ... `sunday` | the next occurrence, counting today (`mon` on a Monday is today) |
| `last-mon` ... `last-sun` | the most recent occurrence before today |
| `week-start`, `month-start` | Monday of this week, the 1st of this month |

"Today" is the local date of the machine running `skylight`, not the frame's timezone, so on a server in UTC it can differ from the frame's date around midnight. Relative values are resolved before any API call, and an unknown form fails with the list above.

Upper bounds keep their meaning: `calendar list --end-date` and `meal sittings --date-max` are exclusive, so `--end-date today` stops before today; use `--end-date tomorrow` to include it.

### Profiles by name

Every flag that takes a profile (category) ID, `--assignee-id`, `--assignee-ids`, `--category-id`, `--category-ids` and `--profile-id`, also takes the profile's name: `skylight chore create --title Dishes --assignee-id sam`. Names match exactly, ignoring case and surrounding spaces; there is no prefix matching. An all-digit value is always an ID, so a profile whose name is only digits must be given by ID. Names are resolved with one `profile list` call before the command runs, and an unknown or ambiguous name fails before anything is written, listing the profiles with their IDs. With `--dry-run`, each resolved name is shown on stderr. Meal category flags (`--meal-category-id`) take IDs only.

## Exit codes

| Code | Meaning | Typical action |
|---|---|---|
| 0 | success | |
| 1 | other or unexpected error | |
| 2 | usage error: bad or unknown flag, missing required flag, invalid value, unknown command | fix the command |
| 3 | authentication failed, expired or missing (`invalid_grant`, 401) | `skylight login --save` |
| 4 | not found (404) | |
| 5 | rejected by the API: invalid input (422, other 4xx) | fix the input |
| 6 | retryable: rate limited (429), network error, or 5xx after retries | retry later |
| 7 | partial failure: some items of a bulk operation failed (`import`, `photo download`, `bounty delete --all`, `grocery add`, `grocery clear`, `list clear-completed`) | inspect the output |

With `--output json` (the default) a failure also prints one JSON line on stderr, after the human message. stdout never carries errors, so `skylight ... | jq` only ever sees data:

```console
$ skylight chore delete --chore-id 999 --yes
Error: deleting chore: failed to delete chore: chore not found: 999
{"error":{"kind":"not_found","exit_code":4,"message":"deleting chore: failed to delete chore: chore not found: 999","http_status":404,"resource":"chore","id":"999"}}
$ echo $?
4
```

The object always has `kind`, `exit_code` and `message`, and when known `http_status`, `api_code` (the API's error `code`), `resource`/`id` (not found), `retry_after_seconds` (rate limited), `succeeded`/`failed` (partial) and `hint` (a command that fixes it). With `-o table` only the human message is printed.

```bash
skylight chore delete --chore-id "$id" --yes
case $? in 0|4) ;; 3) notify "Skylight login expired" ;; 6) retry_later ;; *) fail ;; esac
```

## Config

```bash
skylight config show
skylight config get <key> [--reveal]   # sensitive values are masked unless --reveal
skylight config set <key> <value>
skylight config unset <key>
skylight config edit
```

## Config file keys

| Key | Description |
|-----|-------------|
| `SKYLIGHT_EMAIL` | User email address (deprecated; use refresh token) |
| `SKYLIGHT_PASSWORD` | User password (deprecated; use refresh token) |
| `SKYLIGHT_TOKEN` | Bearer access token |
| `SKYLIGHT_USER_ID` | User ID (used with `SKYLIGHT_TOKEN`) |
| `SKYLIGHT_FRAME_ID` | Default frame ID |
| `SKYLIGHT_REFRESH_TOKEN` | OAuth2 refresh token (recommended) |
| `SKYLIGHT_DEVICE_FINGERPRINT` | Stable device UUID used with OAuth |
| `SKYLIGHT_OUTPUT` | Output format (`json` or `table`) |
| `SKYLIGHT_QUIET` | Suppress non-essential success messages (`true`/`false`) |

Each key can also be set as an environment variable of the same name.

> **Note:** Settings resolve in this order: CLI flag, environment variable, config file. `SKYLIGHT_REFRESH_TOKEN` is the exception. A token already saved in the config file beats the environment value, because refresh tokens are single-use and each run saves its replacement to the file.
>
> A container with only `SKYLIGHT_REFRESH_TOKEN` and no persistent config can run once, because that token is spent on the first run. Mount `~/.skylight` so the replacement token is kept.

## Login

```bash
skylight login                                   # in a terminal: prompts, picks the frame, saves
skylight login --email EMAIL --password-stdin [--save] [--frame-id ID]
```

In a terminal, `login` asks for a missing email and password (the password isn't echoed) and saves by default (`--save=false` to only print the tokens). `--password-stdin` reads the password from stdin, dropping one trailing newline, and can't be combined with `--password`. Without a terminal and without a password source, `login` fails at once instead of waiting for input.

After logging in, `login` lists the account's frames. With one frame, its ID is saved too. With several, a terminal prompt asks which one; without a terminal, the frames are printed and none is saved. `--frame-id`, or a frame already in the config, always wins.

With `--save`, tokens go to the config file and are not printed. If the save fails, the tokens are printed so the session isn't lost, and the command exits non-zero. Without `--save`, the tokens are printed.

## Calendar

```bash
skylight calendar list [--start-date DATE] [--end-date DATE]  # default: this month; end date is exclusive
skylight calendar get --event-id ID            # finds events from 2 years ago to 3 years ahead
skylight calendar create --title TITLE --start-at DATETIME [--end-at DATETIME] [--all-day] [--category-id ID ...] [--color COLOR] [--emoji-icon EMOJI]
skylight calendar update --event-id ID [--title TITLE] [--start-at DATETIME] [--end-at DATETIME] [--all-day] [--category-id ID ...] [--color COLOR] [--emoji-icon EMOJI] [--countdown=BOOL]
skylight calendar delete --event-id ID [--dry-run] [--yes]
skylight calendar day [--date DATE]           # default: today
skylight calendar sources
skylight calendar source-enable --source-id ID
skylight calendar source-disable --source-id ID
skylight calendar create-countdown --title TITLE --date DATE [--category-id ID ...] [--emoji-icon EMOJI]
skylight calendar week [--date DATE]
skylight calendar month [--weeks N | --month YYYY-MM]   # default: 5 weeks from the current week
skylight calendar schedule [--date DATE] [--days N]   # agenda view; default: today (UTC), 3 days
```

Events carry an `emoji_icon`, which Skylight shows on event buttons and cards (for example on Buddy). It is returned in JSON output, and `--output table` prefixes it to the title. On `calendar update`, `--emoji-icon` is sent only when given, and an empty value is ignored, so an emoji can be changed but not removed. Events report every assigned profile in `category_ids`, and the first one as `category_id`.

`--category-id` takes profile IDs from `skylight profile list`. Repeat it or pass a comma-separated list to assign an event to several profiles. On `calendar update` it replaces all of the event's profiles, and `--category-id=` (empty) removes them all. Without the flag, the profiles are left as they are. The JSON printed after `create` and `update` shows only one profile, because that is all the API returns there. Use `calendar get` to see them all.

`calendar month` shows events as Mon-Sun weeks. By default it starts with the current week, in the frame's timezone, and runs for `--weeks` weeks (default 5, at most 12), like Skylight's own month view. `--month YYYY-MM` shows that calendar month instead, from the week holding the 1st through the week holding the last day, so days from the neighboring months fill out the first and last weeks. The two flags can't be combined. JSON output is a list of weeks, each with a `week_start` date and the seven `days` that `calendar week` prints. `--output table` prints one week table per week. Weather is not shown, because the Skylight API does not return any weather data.

A countdown is an ordinary all-day event with `countdown_enabled: true`, which every event reports. `create-countdown` creates one, and `calendar update --countdown=true|false` turns the countdown on or off for any existing event.

## Chores

```bash
skylight chore list [--date DATE] [--assignee-id ID] [--status S] [--after DATE] [--before DATE] [--include-late] [--up-for-grabs] [--week [DATE]]
skylight chore get --chore-id ID
skylight chore search --query TERM [--assignee-id ID] [--status S] [--after DATE] [--before DATE]
skylight chore create --title TITLE [--description D] [--points N] [--assignee-id ID | --assignee-ids ID1,ID2] [--date DATE] [--due-time HH:MM] [--recurring] [--up-for-grabs] \
    [--frequency daily|weekly|monthly] [--interval N] [--recurrence-days mon,wed] [--end-date DATE]
skylight chore update --chore-id ID [--title T] [--description D] [--status S] [--points N] [--assignee-id ID] [--assignee-ids ID1,ID2] [--apply-to-profiles all|one] [--date DATE] [--due-time HH:MM] [--up-for-grabs] \
    [--frequency daily|weekly|monthly] [--interval N] [--recurrence-days mon,wed] [--end-date DATE]
skylight chore notifications show
skylight chore notifications set [--task-due on|off] [--due-category-id ID,...] [--due-up-for-grabs on|off] \
    [--task-completed on|off] [--completed-category-id ID,...] [--completed-up-for-grabs on|off] [--dry-run]
skylight chore delete --chore-id ID [--recurring | --apply-to-profiles all|one] [--dry-run] [--yes]   # --recurring deletes every instance
skylight chore complete --chore-id ID
skylight chore skip --chore-id ID [--defer-until DATE]
skylight chore claim --chore-id ID --assignee-id ID
skylight chore streak [--days N] [--assignee-id ID]
skylight chore all [--limit N] [--include-up-for-grabs=true|false]   # All Tasks view: one entry per series, bucketed late/today/today_timed/any_day/future; aliases: skylight task all, skylight chore all-tasks; --limit must be >= 0
```

> **Note:** The Skylight API requires a date window for every chore query.
> When `--after`/`--before` are omitted, go-skylight supplies one automatically:
> `--date DATE` becomes a same-day window, `--up-for-grabs` uses the next 7 days,
> and bare `chore list` / `chore search` use the current calendar month. When
> passed explicitly, `--after` and `--before` must be used together.
>
> **Due times and task notifications.** `--due-time` sets the chore's time of day
> (`HH:MM`, 24-hour, `00:00`-`23:59`; anything else is rejected before the request
> because the API silently accepts junk). There is no per-task reminder: task
> notifications are a frame-wide setting, and a "task due" notification fires for
> tasks that have a due time. `chore notifications show` prints the current
> settings; `chore notifications set` changes only the flags you pass, and a rule
> you do not mention is not sent. `--due-category-id` and
> `--completed-category-id` take family member IDs from `skylight profile list`
> (repeatable or comma-separated; pass an empty value to clear the filter).
> With `--output table` the due time shows in a DUE TIME column, and
> `chore notifications show -o table` shows `-` when a rule has no category
> filter.
>
> Notification rule behavior (confirmed against the live API):
>
> - A disabled rule is sent without filters, because the API rejects filters on a
>   disabled rule (422) and clears them. Disabling a rule therefore does not
>   preserve its category filter or up-for-grabs setting.
> - Enabling a rule needs at least one category ID or up-for-grabs. Otherwise the
>   command fails locally, because the API would silently store the rule as
>   disabled.
> - Changing filters (`--*-category-id`, `--*-up-for-grabs`) on a rule that stays
>   disabled fails locally; pass `--task-due on` or `--task-completed on` in the
>   same command.
>
> On `chore update`, `--frequency`/`--recurrence-days` replace the whole schedule,
> so pass `--interval` and `--end-date` again if the chore uses them.
>
> **Linked tasks.** `chore create --assignee-ids A,B` (two or more profile IDs) creates one
> task linked across those profiles and prints every copy; the `LINKED` table column and the
> `linked_task_group_id` JSON field show the shared group. Linking needs API version
> `2026-08-05` or later (the default is newer); on older versions the API silently creates
> unlinked copies. `chore update --apply-to-profiles all --date DATE` edits every linked copy
> (`--date` is the instance date); add `--assignee-ids` with the full profile list to link
> another profile or drop one (dropping deletes that profile's copy). `--apply-to-profiles one`
> edits only that chore and detaches it from the group. `chore delete --apply-to-profiles
> all|one` removes the task for everyone or just that profile's copy; a plain delete removes it
> for everyone. Detaching one copy from a two-copy group dissolves the group, so the other
> copy ends up unlinked too. `--assignee-id` and `--assignee-ids` are mutually exclusive.
>
> Constraints: on create, `--assignee-ids` cannot be combined with `--assignee-id` or `--up-for-grabs`; on delete, `--apply-to-profiles` cannot be combined with `--recurring`; on update, `--assignee-ids` requires `--apply-to-profiles all`.

## Rewards

```bash
skylight reward list [--assignee-id ID] [--points-min N] [--points-max N] [--status redeemed|available]
skylight reward get --reward-id ID
skylight reward create --title TITLE --points N [--emoji-icon EMOJI] [--no-respawn] [--category-ids 1,2]
skylight reward update --reward-id ID [--title T] [--points N] [--emoji-icon EMOJI] [--no-respawn] [--category-ids 1,2]
skylight reward delete --reward-id ID [--dry-run] [--yes]
skylight reward redeem   --reward-id ID [--dry-run] [--yes]
skylight reward unredeem --reward-id ID [--dry-run] [--yes]
skylight reward points
skylight reward remove-stars --assignee-id ID --points N [--dry-run] [--yes]
```

## Lists

```bash
skylight list all
skylight list info       --list-id ID
skylight list create     --title TITLE [--color COLOR] [--hide-from-frame]
skylight list update     --list-id ID [--title T] [--color C] [--hide-from-frame]
skylight list delete     --list-id ID [--dry-run] [--yes]
skylight list add-item   --list-id ID --title TITLE [--position N]
skylight list update-item --list-id ID --item-id ITEM_ID [--title T] [--completed] [--position N]
skylight list delete-item --list-id ID --item-id ITEM_ID [--dry-run] [--yes]
skylight list delete-section --list-id ID --section-id SECTION_ID [--dry-run] [--yes]
skylight list reorder-item  --list-id ID --item-id ITEM_ID --position N
skylight list clear-completed --list-id ID [--dry-run] [--yes]
skylight list task-box-item --title TITLE
```

## Meals

```bash
skylight meal categories
skylight meal create-category --name NAME [--color COLOR]
skylight meal update-category --category-id ID [--name NAME] [--color COLOR]
skylight meal delete-category --category-id ID [--dry-run] [--yes]
skylight meal recipes [--title FILTER]
skylight meal recipe-info --recipe-id ID
skylight meal create-recipe --title TITLE [--description D] [--ingredients a,b] [--url URL] [--meal-category-id ID]
skylight meal update-recipe --recipe-id ID [--title T] [--description D] [--ingredients a,b] [--url URL]
skylight meal delete-recipe --recipe-id ID [--dry-run] [--yes]
skylight meal sittings [--date-min DATE] [--date-max DATE] [--profile-id ID ...]  # default: this month; end date is exclusive
skylight meal get-sitting --sitting-id ID --date DATE
skylight meal create-sitting --recipe-id ID --date DATE --meal-category-id ID [--summary S] [--profile-id ID ...]
skylight meal update-sitting --sitting-id ID --date DATE [--summary S] [--meal-category-id ID] [--recipe-id ID] [--profile-id ID ...]
skylight meal delete-sitting --sitting-id ID --date DATE [--dry-run] [--yes]
skylight meal sitting-recipe --sitting-id ID --date DATE
skylight meal add-to-grocery --recipe-id ID
skylight meal plan --recipes ID,ID --start-date DATE [--categories ID,ID]
```

**Profiles on meals.** Meals and Profiles (Calendar Plus only) assigns household Profiles to a meal *sitting*, not to a recipe. Profile IDs are the category IDs from `category list`/`profile list`. `--profile-id` is repeatable or comma-separated. On `create-sitting` it assigns the sitting; on `update-sitting` it replaces the assigned set and is only sent when the flag is given (`--profile-id=` clears all Profiles). On `meal sittings` it filters client-side to sittings assigned to any given Profile. `--output table` adds a PROFILES column with names.

**Dated occurrences.** `get-sitting`, `sitting-recipe` and `update-sitting` now act on one dated occurrence of a sitting, so `--date` is required. (They use `/meals/sittings/{id}/instances`; the old `/meals/sittings/{id}` endpoint returns 404.) `update-sitting` no longer moves a sitting to a new date: `--date` selects the occurrence to edit.

## Photos

```bash
skylight photo list [--page-token TOKEN] [--limit N]
skylight photo upload --file PATH [--caption TEXT]
skylight photo delete --photo-id ID [--photo-id ID ...] [--dry-run] [--yes]
skylight photo download [--photo-id ID ...] [--all] [--output-dir DIR]
```

## Categories (Profiles & Labels)

```bash
skylight category list
skylight category create --name NAME [--color COLOR]
skylight category update --category-id ID [--name NAME] [--color COLOR]
skylight category delete --category-id ID [--dry-run] [--yes]
```

## Profiles

```bash
skylight profile list
skylight profile create --name NAME [--color COLOR]
skylight profile update --profile-id ID [--name NAME] [--color COLOR]
skylight profile delete --profile-id ID [--dry-run] [--yes]
```

## Labels

```bash
skylight label list
skylight label create --name NAME [--color COLOR]
skylight label update --label-id ID [--name NAME] [--color COLOR]
skylight label delete --label-id ID [--dry-run] [--yes]
```

## Messages

Household text messages (Calendar Plus). `--to` takes family member category IDs from `skylight profile list`.

```bash
skylight message list [--start-date YYYY-MM-DD] [--end-date YYYY-MM-DD]   # default: today + 30 days
skylight message send --text TEXT --to ID[,ID...] [--send-at YYYY-MM-DDTHH:MM] [--repeat RRULE]
skylight message update --message-id ID [--text TEXT] [--to ID[,ID...]] [--send-at TIME] [--repeat RRULE]
skylight message delete --message-id ID [--dry-run] [--yes]
```

- With no `--send-at`, the message is delivered now. `--send-at` takes local time (`2026-11-07T08:00`) or RFC 3339.
- `--text` is capped at 220 characters, the same as the app.
- `message send` shows the message on every device on the frame. `message update` keeps the devices the message already targets.
- `--repeat` takes an RFC 5545 rule without the `RRULE:` prefix (e.g. `FREQ=WEEKLY;BYDAY=SA`) and needs `--send-at`.
- `list` prints one row per delivery, so a recurring message shows once for each occurrence, all with the same ID.
- Recurring deliveries keep a fixed UTC time, so the local delivery time moves an hour across a daylight saving change. This is server behavior.

## Buddy Stories

Audio stories that a Skylight Buddy plays. The story catalog is account-wide, so `story list` needs no `--frame-id`.

```bash
skylight story list                     # table: ID, title, author, narrator, duration (m:ss)
skylight story play --story-id ID [--device-id ID] [--position 90|1m30s] [--dry-run]
```

- `play` targets a Buddy device (role `buddy` in `skylight frame devices`). Without `--device-id`, it uses the frame's only Buddy. If the frame has none or several, it fails and lists the devices.
- `--position` starts partway through, in seconds (`90`) or as a duration (`1m30s`). By default the story plays from the start.
- The API rejects a device that is not a Buddy, and the command prints its error message.
- JSON output includes each story's `audio_url`. That URL is presigned, so don't share it. Table output leaves it out.
- Only the `play` command is supported. Pause and stop aren't implemented yet because the API endpoints for them haven't been confirmed.

## Household Members

Who has access to the frame, and what they can do. `--member-id` is the member's user ID: the `ID` column of `member list` (JSON `id`). JSON output also carries `membership_id`, the frame_user record linking the user to the frame; the member routes do not accept it.

```bash
skylight member list [--output table]                                     # user id, email, role, status, owner
skylight member invite --email EMAIL [--dry-run]
skylight member set-role --member-id ID --role member|sender_only [--dry-run]
skylight member block --member-id ID [--dry-run] [--yes]
skylight member unblock --member-id ID [--dry-run]                        # alias: approve
```

- Roles are `member` and `sender_only` (the Skylight app's "Sender-only" access level). The frame owner shows as `owner`; ownership is transferred in the Skylight app, so `set-role` rejects `--role owner`.
- `block` removes a member's access. `unblock` restores it, and also approves a pending access request.
- `status` is passed through from the API (`approved` for members with access).

## Magic Import

Magic Import uses AI to turn text, photos, emails and menu URLs into events, recipes, meals and list items. When drafts are on, the parsed items wait for you to review them. The API calls these runs "auto creation intents".

```bash
skylight magic-import list                    # ID, created, engine, status, source, item count
skylight magic-import show --import-id ID     # the import, its drafts and the items it created
skylight magic-import create --text TEXT [--url URL] [--category-id ID[,ID...]] [--engine ENGINE]
                             [--list-id ID] [--draft=true|false] [--dry-run]
skylight magic-import approve --import-id ID --type events|recipes|meals|list-items [--ids ID[,ID...]] [--dry-run]
skylight magic-import undo --import-id ID [--dry-run] [--yes]
```

- `create` makes drafts unless you pass `--draft=false`. `--engine` defaults to `event_importer`, which turns text into calendar events. Other engines exist for recipes, meals, lists and menus. `--url` imports a menu or web page. `--category-id` assigns imported events to profiles.
- A new import is `processing`, then `ready_for_draft_review` while its drafts wait. Other statuses include `approved`, `partially_approved`, `undone`, `partially_undone`, `no_results`, `failed` and `rejected`.
- `show` lists the drafts of every type (events, recipes, meals, lists, list items), then the import's created items. Created items stay empty until drafts are approved. Each one names its model (`CalendarEvent`, ...) and has a label. Draft events are shown in the frame's time zone.
- `approve` without `--ids` looks up the drafts of `--type` and approves the ones still waiting. For events, that means status `pending_draft_approval`. For recipes, meals and list items, it means no status or a pending/draft status. With `--dry-run` and no `--ids`, the drafts are still looked up, but nothing is approved.
- `undo` reverses an import and discards its drafts.
- `result` holds the engine's raw output, so its shape depends on the engine: an array, an object, or a text summary while drafts await review. `list` shows `-` as the item count for a text result. The presigned `attachment_put_url` is never printed.

## Frame

```bash
skylight frame list
skylight frame info
skylight frame devices
skylight frame tabs [--device-id ID]     # which navigation tabs each device shows
skylight frame avatars
skylight frame colors
skylight frame list-albums
skylight frame set-album --album-id ID   # -1 for all photos; use list-albums to find IDs
skylight frame update [--screensaver-show-weather=true|false] [--screensaver-show-events=true|false]
                      [--hide-tabs TABS] [--show-tabs TABS] [--device-id ID]
skylight frame schedule list|get|create|update|delete   # see below
```

Show and hide tabs:

- Tabs: `home`, `calendar`, `lists`, `tasks`, `rewards`, `meals`, `recipes`, `photos`, `sleep`. Pass several as a comma-separated list, e.g. `--hide-tabs meals,recipes`.
- Tab visibility is set per device, not per frame. `--device-id` is needed only when the frame has more than one device; `frame devices` lists their IDs.
- Hiding a tab does not delete any of its data. Tabs you don't name are left unchanged.

### Sleep, OK-to-Wake and screensaver schedules

```bash
skylight frame schedule list   [--device-id ID]
skylight frame schedule get    --block-id ID [--device-id ID]
skylight frame schedule create --kind sleep|wake|screensaver --start HH:MM [--end HH:MM]
                               [--days DAYS] [--label L] [--enabled=true|false]
                               [--light-color COLOR] [--light-brightness 0-100]
                               [--device-id ID] [--dry-run]
skylight frame schedule update --block-id ID [--kind K] [--start HH:MM] [--end HH:MM] [--days DAYS]
                               [--label L] [--enabled=true|false] [--light-color COLOR]
                               [--light-brightness 0-100] [--device-id ID] [--dry-run]
skylight frame schedule delete --block-id ID [--device-id ID] [--dry-run] [--yes]
```

- A schedule block is a recurring time window on one device. `--kind sleep` turns on sleep mode, with an optional nightlight. `--kind wake` is the OK-to-Wake light: it glows `--light-color` until `--end`, then ends sleep mode. `--kind screensaver` sets when the screensaver may run. Sleep and wake blocks are for a Buddy: the API rejects them on a Calendar with "Device must be a buddy device" (422). Screensaver blocks work on a Calendar, and overlapping screensaver blocks were accepted.
- `--days` takes `sun`..`sat` or the groups `daily`, `weekdays` and `weekends`, comma-separated. It defaults to every day on `create`. Several bedtimes for different days are separate blocks.
- `--light-color` is one of `off`, `red`, `orange`, `amber`, `yellow`, `green`, `blue`, `pink`.
- `--end` may be earlier than `--start` for an overnight block. On `update`, an empty `--end ""`, `--label ""` or `--light-color ""` clears that field.
- `--device-id` is needed only when the frame has more than one device. `frame devices` lists their IDs and roles (`calendar` or `buddy`).
- The API may reject a block that overlaps another one. The command prints the API's error message.

## Add-ons

```bash
skylight addon list                                  # add-ons included in the frame's plan
skylight addon settings                              # household add-on switches
skylight addon set [--disney-profile-pictures=true|false] [--disney-screensaver=true|false]
```

- `addon list` shows the frame's `feature_bundle`. That reflects the plan the frame is on; the API has no way to turn those add-ons on or off.
- `addon settings` and `addon set` read and change `/frames/{id}/household_config`, which holds the Disney Mode switches: Disney avatars for profile photos, and the Disney screensaver album. `set` sends only the flags you pass. `set` requires at least one flag.

## Buddy

Each profile (category) has a Buddy character: a kind, a color and the accessories it wears. Accessories are unlocked in a shop with the profile's stars.

```bash
skylight buddy character get --category-id ID
skylight buddy character set --category-id ID [--kind KIND] [--color COLOR] [--hat KEY] [--shirt KEY] [--pants KEY] [--shoes KEY] [--dry-run]
skylight buddy accessories --category-id ID          # accessory shop and the profile's star balance
skylight buddy accessories unlock --category-id ID --accessory-id ID [--dry-run] [--yes]
```

- `--kind`: `kirk`, `robot`, `tiger`, `unicorn`.
- `--color`: `sprout`, `sunshine`, `clementime`, `blush`, `reddy_ready`, `lavender`, `freshstep`, `marshmellow`, `skylight_blue`. These are the API's spellings.
- `--hat`, `--shirt` (top), `--pants` (bottoms) and `--shoes` take an accessory key from `buddy accessories`, or `none` to clear the slot. The API rejects a locked accessory with 422 "Hat has not been unlocked".
- `character set` sends only the flags you pass, and requires at least one. Kind and color are checked before any request.
- `buddy accessories` lists each accessory's ID, slot, key, and whether it is unlocked, seasonal or redeemable, followed by the profile's star balance. Table output leaves out image URLs; JSON output includes them.
- `accessories unlock` **spends the profile's stars**. It asks for confirmation unless `--yes` is given, and prints the star balance afterwards.
- The character can be read and set even when the frame has no Buddy device.

## Bounties & Rotations

```bash
skylight bounty create --title TITLE --points N --reward-title R [--assignee-id ID] [--due-date DATE] [--emoji-icon EMOJI] [--recurring]
skylight bounty list [--after DATE] [--before DATE]
skylight bounty update --chore-id ID --reward-id ID [--title T] [--reward-title R] [--points N] [--due-date DATE] [--emoji-icon EMOJI]
skylight bounty delete (--chore-id ID --reward-id ID | --all) [--after DATE] [--before DATE] [--dry-run] [--yes]

skylight rotation create --chores "Dishes,Vacuum" --assignee-ids "id1,id2" \
    --start-date DATE --weeks N --points N
```

## Routines

A routine is a recurring chore with a fixed time-of-day slot (morning, afternoon, or evening) rather than a separate resource. `routine list` shows routines active or starting in the next 30 days.

```bash
skylight routine list [--assignee-id ID]
skylight routine habits [--assignee-id ID]
skylight routine get --routine-id ID
skylight routine create --title TITLE --time-of-day morning|afternoon|evening --category-id ID --start-date DATE [--emoji-icon E] [--points N] [--track-habit]
skylight routine update --routine-id ID [--title T] [--time-of-day morning|afternoon|evening] [--emoji-icon E] [--points N] [--track-habit=true|false]
skylight routine delete --routine-id ID [--dry-run] [--yes]
```

`--points` sets the stars awarded each time the routine is done and must be greater than 0. `--track-habit=false` removes the routine's habit tracker; turning it back on starts a new one.

`routine habits` lists only routines with habit tracking on, adding the current streak, longest streak, and progress for the current time range (e.g. `2/2 this week`). In JSON output each routine carries a `habit` object (`current_streak`, `longest_streak`, `time_range_progress`); `routine list` includes it too. There is no habits endpoint: the data comes from the `habit_tracker` record the chores list returns for a tracked routine. With `--output table`, `routine habits` adds STREAK, LONGEST and PROGRESS columns, and so does `routine list` whenever any routine tracks a habit.

## Grocery

```bash
skylight grocery list
skylight grocery show     --list-id ID
skylight grocery create   --title TITLE
skylight grocery delete   --list-id ID [--dry-run] [--yes]
skylight grocery add      --list-id ID --items "Milk,Eggs"
skylight grocery add-recipe --recipe-id ID
skylight grocery update-item --list-id ID --item-id ITEM_ID [--title T] [--completed]
skylight grocery delete-item --list-id ID --item-id ITEM_ID [--dry-run] [--yes]
skylight grocery organize --list-id ID
skylight grocery order    --list-id ID [--retailer costco] [--dry-run]                       # Instacart (default)
skylight grocery order    --list-id ID --provider walmart [--dry-run]                       # Walmart (beta), needs a saved store
skylight grocery stores   --retailer walmart --postal-code ZIP
skylight grocery store-preference [--retailer walmart]
skylight grocery store-preference set --retailer walmart --postal-code ZIP --store-id ID [--dry-run]
skylight grocery clear    --list-id ID
```

`grocery order` sends a list to Instacart by default and prints the Instacart order URL; `--retailer` picks an Instacart retailer.

`--provider walmart` (beta, as in the Skylight app) orders from Walmart instead. The list's items are matched to Walmart products (`POST grocery/item_matches`), the matched products go to a Walmart cart (`POST grocery/handoffs`, one line per product with the quantities of every list item that picked it added up, as in the app), and the cart URL is printed. Items with no match are listed so you can add them on walmart.com by hand. Walmart ordering requires the household's saved Walmart store: item matching takes no store and uses the saved one (the API answers `store_preference_missing` without it), so there is no per-order store option. Find store IDs with `grocery stores` (`--output table` shows ID, name, address and distance) and save one with `grocery store-preference set`. Without a saved store, `grocery order --provider walmart` stops and prints those two commands; an empty list stops with a message too. `--retailer` is Instacart-only.

In JSON output the Walmart order carries `url`, the matched `store` (`store_id`, `name`, `address`), the cart `items` sent (`product_id`, `quantity`), and the `matched` and `unmatched` list items (`list_item_id`, `label`, `product`, `alternatives`; a product has `id`, `name`, `brand`, `image_url`, `price_cents`, `currency`, `size`, `size_unit_name`, `quantity`, `unit_of_order`, `common`). `--output table` prints the cart URL, a table of matched items (item, product, brand, price, quantity) and the labels of unmatched ones.

## Status, Home, Analytics & Watch

```bash
skylight status                     # quick overview of the connected frame
skylight home [--no-tasks] [--no-lists] [--no-meals] [--no-routines]   # weekly combined view of events, tasks, lists, meals, routines
skylight analytics [--days N] [--start-date DATE] [--end-date DATE]    # date range is mutually exclusive with --days
skylight watch [--interval SECONDS] [--resources rewards,chores,calendar,lists,routines,meals,photos,points] [--persist] [--format ndjson|pretty|text] [--exec CMD] [--exec-timeout 30s]
```

`watch` writes only events to stdout. The banner, warnings and `Stopped.` go to stderr. When stdout isn't a terminal, the default `--format` is `ndjson`, one compact JSON object per line. In a terminal the default is `pretty` (indented JSON), and with `-o table` it is `text`. Each event starts with `type` and `ts` (RFC 3339). `points` emits `points_changed` with `category_id`, `name`, `from`, `to` and `delta` when a balance changes. The first poll only records state and emits nothing. `--exec CMD` runs `CMD` once per event, in order, with the event JSON on stdin and `SKYLIGHT_EVENT_TYPE`/`SKYLIGHT_EVENT_ID`/`SKYLIGHT_EVENT_TS` set. A hook that fails or exceeds `--exec-timeout` logs a warning and the watch continues. See `skylight watch --help` for every event's fields.

## Templates

Templates are stored locally in `~/.skylight/templates/` as JSON files. Use `template save` to capture the current frame's chores and rewards, then `template apply` to recreate them on any frame.

```bash
skylight template save  --name NAME [--resources chores,rewards]
skylight template apply --name NAME [--start-date DATE] [--resources chores,rewards] [--dry-run]
skylight template list
skylight template delete --name NAME [--yes]
```

## Export & Import

```bash
skylight export [--output-file PATH] [--resources chores,rewards,lists,recipes,sittings,calendar,routines,bounties,categories,photos] [--days N]
skylight import --file PATH [--dry-run] [--resources all] [--skip-existing]
```

`--dry-run` changes nothing. Combined with `--skip-existing`, it reads the frame and reports how many items would be created and how many are already there.

`--skip-existing` skips resources already on the frame, so re-running an import does not create duplicates. Resources match by title, and meal sittings and calendar events match by title and date. If any lookup fails, the import stops before creating anything. Photos are the exception: they are always uploaded again.

**Importing into a different frame.** When the export's `frame_id` differs from the target frame, people are remapped by label: assignee and category IDs on chores, rewards, routines, calendar events and bounties, and the profiles assigned to meal sittings, become the ID of the target category with the same label (exact match; target categories are never renamed or deleted). Recipes are imported first and meal sittings are linked to the recipes created in that run. Categories that exist only in the export are created when `--resources` includes `categories`; otherwise the import fails before writing anything and lists the unmatched labels or unknown category IDs. The export must include categories. Meal categories are not remapped. `--dry-run` reads the target frame and prints the mapping and any unmatched labels. Imports into the same frame are unchanged.

## Shell Completion

Cobra auto-generates shell completion scripts for bash, zsh, fish, and PowerShell. Enable completion once by adding the appropriate line to your shell profile:

```bash
# bash (~/.bashrc or ~/.bash_profile)
source <(skylight completion bash)

# zsh (~/.zshrc) — also enable compinit if not already done
source <(skylight completion zsh)

# fish (~/.config/fish/config.fish)
skylight completion fish | source

# PowerShell ($PROFILE)
skylight completion powershell | Out-String | Invoke-Expression
```

After sourcing, tab-complete commands, subcommands, and enum flags like `--output` and `--status`.
