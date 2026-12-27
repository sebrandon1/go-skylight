# Calendar

## List upcoming events

```bash
skylight calendar list --start-date $(date +%Y-%m-%d)
```

## Add an event

`--start` and `--end` take a local date and time in the frame's timezone:

```bash
skylight calendar create \
  --title "Dentist" \
  --start "2026-06-28 15:00" \
  --end 16:30 \
  --category-id 6750876
```

`--end 16:30` is on the start's day. Use `--duration 1h30m` instead of `--end` to give a length. `--start` also takes a time alone (`17:30`, `5:30pm`, today) and any relative date followed by a time (`tue 17:30`, `tomorrow 9am`). Add `--timezone America/New_York` to use another zone than the frame's, and `--dry-run` to print the request without sending it.

`--start-at`/`--end-at` still take RFC 3339 and send it as is. Without an offset, the API reads it as UTC.

## Add a recurring activity

```bash
skylight calendar create --title "Soccer practice" \
  --start "tue 17:30" --duration 1h \
  --repeat weekly --on tue,thu --until 2027-05-31 \
  --location "Field 3, Riverside Park" --description "Bring shin guards" \
  --category-id 6750876
```

This sends `rrule: ["RRULE:FREQ=WEEKLY;BYDAY=TU,TH;UNTIL=20270601T045959Z"]`: until the end of May 31 in the frame's timezone, written in UTC. `--on` alone implies `--repeat weekly`. `--every 2` repeats every other week (or day, month, year), and `--count 10` stops after ten occurrences instead of a date. For any other rule, pass `--rrule 'RRULE:FREQ=MONTHLY;BYDAY=1SA'` verbatim.

`calendar list` returns each occurrence separately, with the ID `<seriesID>-<start epoch>`. Update and delete the series by its bare ID:

```bash
skylight calendar update --event-id 98765 --location "Field 5"
skylight calendar update --event-id 98765 --repeat none   # stop repeating
skylight calendar delete --event-id 98765                 # removes every occurrence
```

`calendar update` refuses an occurrence ID, because editing a single occurrence isn't supported.

## Assign an event to several profiles

Repeat `--category-id`, or pass a comma-separated list. Profile IDs come from `skylight profile list`.

```bash
skylight calendar create \
  --title "Family dinner" \
  --start-at "2026-06-28T18:00:00" \
  --end-at "2026-06-28T19:30:00" \
  --category-id 6750876,6750877
```

On `update`, `--category-id` replaces the event's profiles, and `--category-id=` removes them all:

```bash
skylight calendar update --event-id EVENT_ID --category-id 6750876 --category-id 6750878
skylight calendar update --event-id EVENT_ID --category-id=
```

## Add an all-day event

```bash
skylight calendar create --title "School holiday" --start 2026-07-04 --all-day
skylight calendar create --title "Grandma visits" --start fri --end sun --all-day
```

## Update an event

```bash
skylight calendar update --event-id EVENT_ID --title "Soccer practice (rescheduled)" --start-at "2026-06-29T15:00:00"
```

## Delete an event

```bash
skylight calendar delete --event-id EVENT_ID
```
