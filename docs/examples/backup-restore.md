# Backup and restore

## Export your frame data

```bash
skylight export --output-file skylight-backup.json
```

Exports chores, rewards, lists, recipes, meal sittings, calendar events, routines, bounties, categories, and photos. Chores, meal sittings, and calendar events cover 90 days either side of today (change it with `--days`). Useful before making bulk changes.

Export specific resource types only:

```bash
skylight export --resources chores,rewards --output-file chores-rewards.json
```

## Restore from a backup

```bash
skylight import --file skylight-backup.json
```

Preview what would be imported without making changes:

```bash
skylight import --file skylight-backup.json --dry-run
```

## What a restore recreates

- Recurring chores come back as one chore per series with their original schedule, starting from the first exported occurrence on or after the day you import that isn't done yet. If the backup has none (for example, it's older than `--days`), the series starts on its latest exported occurrence, so past dates may show as late. Series that have already ended are skipped.
- Recurring calendar events come back as one series with their original rule, starting from the earliest exported occurrence. A rule with a `COUNT` restarts its count from there. A single occurrence that was changed (moved or renamed) is skipped when its series is in the backup, so that date shows the series' usual occurrence instead. Location and time zone are restored.
- One-off chores come back only if they were still pending. Completion history and streaks are not restored.
- Lists come back with their items in order, including completed items and sections.
- Rewards come back with their assignee, description and repeat-after-redeem setting. Backups from older versions don't record repeat-after-redeem, so their rewards come back as one-time.
- Routines come back with their time of day, icon, points and habit tracking. Past habit check-ins are not restored.
- Chores that repeat a set time after they're completed come back once, waiting to be done, with the same repeat. Backups made before `export` recorded the repeat bring them back as one-off chores.
- Restoring into the frame the backup came from keeps assignee IDs as they are. Restoring into a different frame matches people by label: include `categories` in `--resources` to create any that are missing there, otherwise the import stops before writing anything and lists the labels it could not match. The export must include categories (the default does). Meal sittings are linked to the recipes created in the same run. Use `--dry-run` to see the mapping first. Meal categories are not remapped.
- By default, import doesn't check what's already on the frame, so importing the same file twice creates everything twice. Pass `--skip-existing` to skip resources whose title already exists (photos are always uploaded again).
