# Calendar

## List upcoming events

```bash
skylight calendar list --start-date $(date +%Y-%m-%d)
```

## Add an event

```bash
skylight calendar create \
  --title "Soccer practice" \
  --start-at "2026-06-28T15:00:00" \
  --end-at "2026-06-28T16:30:00" \
  --category-id sam
```

## Assign an event to several profiles

Repeat `--category-id`, or pass a comma-separated list. Each value is a profile name (matched ignoring case) or a profile ID from `skylight profile list`.

```bash
skylight calendar create \
  --title "Family dinner" \
  --start-at "2026-06-28T18:00:00" \
  --end-at "2026-06-28T19:30:00" \
  --category-id sam,alex
```

On `update`, `--category-id` replaces the event's profiles, and `--category-id=` removes them all:

```bash
skylight calendar update --event-id EVENT_ID --category-id sam --category-id parents
skylight calendar update --event-id EVENT_ID --category-id=
```

## Add an all-day event

```bash
skylight calendar create \
  --title "School holiday" \
  --start-at "2026-07-04" \
  --end-at "2026-07-04" \
  --all-day
```

## Update an event

```bash
skylight calendar update --event-id EVENT_ID --title "Soccer practice (rescheduled)" --start-at "2026-06-29T15:00:00"
```

## Delete an event

```bash
skylight calendar delete --event-id EVENT_ID
```
