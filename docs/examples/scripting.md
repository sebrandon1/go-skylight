# Scripting

## Filter output with jq

All commands output JSON by default. Pipe to `jq` to extract what you need:

```bash
# Pending chores for a specific profile
skylight chore list | jq '[.[] | select(.assignee_id == "6750876" and .status == "pending")]'

# Total stars across all profiles
skylight reward points | jq '[.[].balance] | add'

# Names of all profiles
skylight category list | jq '[.[].label]'
```

## Relative dates

Date flags accept `today`, `tomorrow`, `yesterday`, offsets like `-7d`, `+2w` and `-1m`, weekdays (`mon`, `last-fri`) and `week-start`/`month-start`, so scripts don't need GNU `date -d` or BSD `date -v`:

```bash
# Chores completed in the last 7 days
skylight chore list --after -7d --before today --status complete

# Meals for the next 7 days (--date-max is exclusive)
skylight meal sittings --date-min today --date-max +7d

# Family stats since Monday
skylight analytics --start-date week-start --end-date today
```

"Today" is the local date where the command runs. See the [CLI reference](../cli-reference.md#dates) for the full list.

## Use environment variables (CI, cron, Docker)

Pass credentials without a config file:

```bash
export SKYLIGHT_REFRESH_TOKEN=your_token
export SKYLIGHT_FRAME_ID=3136444

skylight chore list
```

Or inline for a one-off:

```bash
SKYLIGHT_REFRESH_TOKEN=your_token SKYLIGHT_FRAME_ID=3136444 skylight chore list
```

## Watch for live changes

Prints a diff to stdout whenever rewards, chores, calendar events, lists, routines, meals, or photos change. Narrow it with `--resources`:

```bash
skylight watch
skylight watch --resources chores,rewards
```

## Table output

Switch any command to table format for human-readable output:

```bash
skylight chore list --output table
skylight reward list --output table
```
