# go-skylight

[![Build Status](https://github.com/sebrandon1/go-skylight/actions/workflows/pre-main.yaml/badge.svg)](https://github.com/sebrandon1/go-skylight/actions/workflows/pre-main.yaml)
[![codecov](https://codecov.io/gh/sebrandon1/go-skylight/branch/main/graph/badge.svg)](https://codecov.io/gh/sebrandon1/go-skylight)
[![Go Reference](https://pkg.go.dev/badge/github.com/sebrandon1/go-skylight/lib.svg)](https://pkg.go.dev/github.com/sebrandon1/go-skylight/lib)
[![Go Version](https://img.shields.io/github/go-mod/go-version/sebrandon1/go-skylight)](https://go.dev/)
[![License](https://img.shields.io/github/license/sebrandon1/go-skylight)](LICENSE)

Go CLI and client library for the [Skylight Calendar](https://www.ourskylight.com) API. Manage frames, calendars, chores, rewards, lists, meals, household messages, and family member profiles and labels from the terminal or from Go code.

> **Disclaimer:** This is an unofficial, community-built tool and is not affiliated with or endorsed by Skylight. It interacts with Skylight's undocumented API — behavior may change without notice. Use at your own risk.

## Key Features

- Full CRUD for calendar events, chores, rewards, lists, recipes, categories, profiles, labels, photos, and grocery lists, plus create/get/list/update/delete for routines
- Household messages: send now or schedule, with recurring delivery (Calendar Plus)
- OAuth2 login with automatic token rotation and config file persistence
- Table and JSON output formats (`--output json|table`), quiet mode (`--quiet`)
- Family activity analytics and chore completion streaks
- Export/import for backup and migration between frames
- Live change watcher with configurable resource polling
- Weekly combined home view (events, tasks, lists, meals, routines) and quick frame status
- Grocery list management with Instacart or Walmart (beta) ordering and recipe ingredient import
- Go client library with retry, rate limiting, and typed errors
- Docker images for `linux/amd64` and `linux/arm64`

## Quick Start

```bash
# Install
go install github.com/sebrandon1/go-skylight@latest

# One-time login — obtains and saves the OAuth2 refresh token
# to ~/.skylight/config so subsequent commands authenticate automatically
skylight login --email user@example.com --password yourpassword --save

# Or bring your own refresh token:
export SKYLIGHT_REFRESH_TOKEN=YOUR_REFRESH_TOKEN

# Use any command
skylight chore list --frame-id FRAME_ID
skylight calendar list --start-date 2024-01-15
skylight reward points
skylight status
skylight home
skylight analytics --days 30
```

Or run via Docker:

```bash
docker run --rm \
  -e SKYLIGHT_USER_ID=YOUR_UID \
  -e SKYLIGHT_TOKEN=YOUR_TOKEN \
  -e SKYLIGHT_FRAME_ID=FRAME_ID \
  sebrandon1/go-skylight:latest chore list
```

## Authentication

| Mode | Flags / Env Vars |
|------|------------------|
| OAuth2 refresh token (recommended) | `--refresh-token` / `SKYLIGHT_REFRESH_TOKEN` |
| Pre-existing bearer token | `--user-id` + `--token` / `SKYLIGHT_USER_ID` + `SKYLIGHT_TOKEN` |
| Email + password (deprecated) | `--email` + `--password` / `SKYLIGHT_EMAIL` + `SKYLIGHT_PASSWORD` |

Config file: `~/.skylight/config` (override with `--config`). CLI flags take precedence.

Refresh tokens are single-use, and each exchange revokes the previous access token. So the CLI logs in only when a command calls the API (`completion`, `template`, `config` and `help` work offline), and it keeps the access token in `~/.skylight/session.json` (mode 0600, next to the config) until shortly before it expires. Back-to-back commands and overlapping cron jobs then share one token instead of rotating the refresh token on every run. The cache is tied to the refresh token in the config file, so a new `login --save` ignores it. A token passed with `--refresh-token` or only through `SKYLIGHT_REFRESH_TOKEN` is never cached. To clear it: `rm ~/.skylight/session.json`.

## Guides

| Document | Description |
|----------|-------------|
| [Examples](docs/examples/) | Step-by-step guides: getting started, profiles and labels, chores, rewards, calendar, backup and restore, scripting |
| [CLI Reference](docs/cli-reference.md) | Full command listing for all resources |
| [Library Usage](docs/library-usage.md) | Go client API, examples, typed errors, and coverage matrix |

## Commands

| Command | Description |
|---------|-------------|
| `login` | Authenticate and save credentials |
| `status` | Quick overview of the connected frame |
| `home` | Weekly combined view of events, tasks, lists, meals, routines |
| `analytics` | Family activity statistics over a time period |
| `watch` | Poll for changes and print events in real time |
| `export` / `import` | Backup and restore frame data as JSON |
| `calendar` | Calendar event CRUD, weekly view, source calendars, countdowns |
| `chore` | Chore CRUD, weekly view, All Tasks view (`chore all` / `task all`), completion streaks, complete/skip/claim, due times, task notification settings (`chore notifications show|set`) |
| `reward` | Reward CRUD, redeem/unredeem, points, remove-stars |
| `list` | List and list item CRUD |
| `meal` | Recipe CRUD, meal sittings, meal categories |
| `photo` | Photo/video list, upload, download, delete |
| `routine` | Routine create/get/list/habits/update/delete (a routine is a recurring chore with a morning/afternoon/evening slot; `habits` shows streaks) |
| `grocery` | Grocery list management, Instacart or Walmart (beta) ordering, Walmart store selection, recipe import |
| `category` | Family member category management (list/create/update/delete) |
| `profile` | Household member profile management (list/create/update/delete) |
| `label` | Event/task label management (list/create/update/delete) |
| `message` | Household text messages: list, send now or scheduled/recurring, update, delete |
| `story` | Buddy audio stories: list the catalog, play a story on a Buddy device |
| `magic-import` | Magic Import drafts: list imports, show created items, create from text or a menu URL, approve drafts, undo |
| `frame` | Frame info, devices, avatars, colors, albums, screensaver settings, show/hide tabs |
| `addon` | Frame add-ons (`list`) and household add-on switches (`settings`, `set`: Disney Mode) |
| `buddy` | A profile's Buddy character (`character get`, `character set`: kind, color, accessories) and accessory shop (`accessories`, `accessories unlock`: spends stars) |
| `bounty` | Chore + reward pair management |
| `rotation` | Rotating chore assignments |
| `template` | Save/apply named chore+reward templates (stored in `~/.skylight/templates/`) |
| `config` | View and modify configuration (show/get/set/unset/edit) |
| `completion` | Generate shell completion scripts (see [Shell Completion](#shell-completion)) |

See [CLI Reference](docs/cli-reference.md) for full details.

## Shell Completion

```bash
# bash
source <(skylight completion bash)

# zsh
source <(skylight completion zsh)

# fish
skylight completion fish | source

# PowerShell
skylight completion powershell | Out-String | Invoke-Expression
```

Add the appropriate line to your shell profile (`~/.bashrc`, `~/.zshrc`, `~/.config/fish/config.fish`, or PowerShell's `$PROFILE`) for persistent completion. Tab-completes commands, subcommands, and enum flags like `--output` and `--status`.

ID flags complete to live values from your frame, with the title, and the assignee where it applies, shown next to each ID in zsh, fish and PowerShell (bash shows the ID only):

```console
$ skylight chore complete --chore-id <TAB>
70190025-2026-12-24  -- Unload dishwasher (Sam, today)
18759070-2026-12-24  -- Feed the cat (Alex, late)
```

The flags are `--chore-id` (occurrences from two days ago to a week ahead, pending only for `complete`, `skip` and `claim`), `--reward-id`, `--list-id`, `--item-id` (after `--list-id`), `--event-id`, `--recipe-id`, `--routine-id`, and the profile flags `--assignee-id(s)`, `--category-id(s)` and `--profile-id`. Completion needs a frame (`--frame-id` or `SKYLIGHT_FRAME_ID`) and never logs in. With a refresh token, it uses the access token your last command saved in `~/.skylight/session.json`, so a TAB never rotates the token, and it completes nothing until a command has run. With `SKYLIGHT_TOKEN`/`SKYLIGHT_USER_ID` it uses those. Each TAB waits at most 1.5 s. On any failure it completes nothing and prints no error. Set `BASH_COMP_DEBUG_FILE=/tmp/skylight-comp.log` to see why.

## Architecture

```
CLI (cmd/)  -->  lib.Client (lib/)  -->  Skylight REST API
```

## Cryptography

The client only makes outbound TLS connections and relies on Go's TLS defaults. Against `app.ourskylight.com` it negotiates TLS 1.3 with the hybrid post-quantum key exchange `X25519MLKEM768`, which protects API traffic and tokens from harvest-now-decrypt-later attacks.

- Keep Go's TLS defaults: do not set `CurvePreferences`, `GODEBUG=tlsmlkem=0`, or a custom `TLSClientConfig` that leaves out `tls.X25519MLKEM768`. `lib/pqc_test.go` fails if this regresses.
- The only primitives the code uses directly are SHA-256 (PKCE S256) and `crypto/rand`, both quantum-resistant. There is no RSA, ECDSA or JWT signing in the repo.
- Library callers who pass `lib.WithHTTPClient` own their transport's TLS settings.

## Development

```bash
make build          # build skylight CLI
make test           # go test ./... -v
make lint           # golangci-lint run ./...
make vet            # go vet ./...
make clean          # remove built binaries
make integration    # integration tests (requires credentials - see below)
make integration-read  # read-only integration tests
```

CI runs `lint`, `test` (with `-race`), and `build` on ubuntu + macos with Go 1.27.5.

### Running Integration Tests

Integration tests require authentication credentials and run against the live Skylight API. These tests are **local-only** and do not run in CI.

**Prerequisites:**
- Valid Skylight account credentials
- OAuth2 refresh token (recommended) or email/password

**Setup:**

1. Create `~/.skylight/config`:
   ```
   SKYLIGHT_REFRESH_TOKEN=your-refresh-token
   SKYLIGHT_DEVICE_FINGERPRINT=your-device-uuid
   SKYLIGHT_FRAME_ID=your-frame-id
   ```

2. Or set environment variables:
   ```bash
   export SKYLIGHT_REFRESH_TOKEN="your-refresh-token"
   export SKYLIGHT_DEVICE_FINGERPRINT="your-device-uuid"
   export SKYLIGHT_FRAME_ID="your-frame-id"
   ```

**Obtaining tokens:**
1. Log in to https://ourskylight.com in your browser
2. Open DevTools → Console
3. Run: `JSON.parse(localStorage.getItem('mmkv.default\\auth-storage')).state`
4. Copy `refreshToken` and `uniqueId` values

**Run tests:**
```bash
make integration
```

**Note:** Refresh tokens rotate on each use. A run authenticates once per package and saves the rotated token back to `~/.skylight/config`, so your CLI login keeps working. A token passed through the environment is not saved, so obtain a fresh one for the next run. If tests fail with "invalid_grant", obtain fresh tokens following the steps above.

The suite creates and deletes `integration-test-*` items on your frame, and removes any left by an interrupted run. It never orders groceries, changes frame or device settings, or touches photos other than reading them.
