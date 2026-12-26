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

### Join chores with star balances by profile ID

`chore list` gives each chore's `assignee_id`, and `reward points` gives each profile's `category_id` (both strings). Join on the ID, not the display name, since names can be edited and aren't unique:

```bash
skylight chore list --after 2026-12-14 --before 2026-12-21 > chores.json
skylight reward points > points.json
jq -n --slurpfile chores chores.json --slurpfile points points.json '
  $points[0] | map(. as $p | {
    name,
    balance,
    done: ($chores[0] | map(select(.assignee_id == $p.category_id and .status == "complete")) | length)
  })'
```

`analytics` does the same per profile, with `category_id`, `completed_chores`, `points_earned` in the window and `point_balance`:

```bash
skylight analytics --start-date 2026-12-14 --end-date 2026-12-20 | jq '.assignees[] | {category_id, name, points_earned, point_balance}'
```

JSON field names are a stable contract. New fields can appear, but a field is only removed or renamed in a release whose CHANGELOG lists it under **Breaking**.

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
