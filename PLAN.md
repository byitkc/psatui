# PSATUI

PSATUI is a TUI for ConnectWise PSA. It is mainly used to display, update, and create tickets using an API key that is provided by the user.

## Audience

The Technology Group Solutions IT Operations team. Distribution is internal: a single binary, one cloud PSA instance, and each technician uses their own member API keys.

## Stack

- Go
- Bubble Tea v2 (`charm.land/bubbletea/v2`, v2.3.0 at time of writing) - https://github.com/charmbracelet/bubbletea
- Lip Gloss v2 (`charm.land/lipgloss/v2`, v2.1.1) - https://github.com/charmbracelet/lipgloss
- Bubbles v2 (`charm.land/bubbles/v2`, v2.2.2: table, list, textinput, textarea, viewport, spinner, help) - https://github.com/charmbracelet/bubbles
- Huh v2 (`charm.land/huh/v2`, v2.0.3: multi-step forms) - https://github.com/charmbracelet/huh
- teatest v2 (`github.com/charmbracelet/x/exp/teatest/v2`, untagged pseudo-versions) - TUI golden tests
- go-keyring (private key storage) - https://github.com/zalando/go-keyring
- adrg/xdg (config, state, and cache locations on Linux, macOS, and Windows) - https://github.com/adrg/xdg

## References

- PSA OpenAPI spec (PSA 2026.11): kept out of git and published as a gist, https://gist.github.com/byitkc/95c4ba808f57df13dd1808d79201c46a. Download it to `ref/api_spec/psa_api_spec.json` (gitignored):

  ```sh
  mkdir -p ref/api_spec && curl -fsSL https://gist.githubusercontent.com/byitkc/95c4ba808f57df13dd1808d79201c46a/raw/psa_api_spec.json -o ref/api_spec/psa_api_spec.json
  ```

  When ConnectWise ships a new spec, update the gist (`gh gist edit 95c4ba808f57df13dd1808d79201c46a`) rather than committing it.
- Developer FAQ: plain-text copy in `ref/developer_guide/faq.md`.

Check these whenever making changes to the tool.

## Architecture

```
cmd/psatui/            main, flags, version via ldflags
internal/config/       config file, private key in OS keyring (see Storage layout)
internal/paths/        the only place that resolves config/state/cache paths (adrg/xdg)
internal/psa/          HTTP client: auth, codebase lookup, conditions builder, pagination,
                       typed errors, 429 backoff, redacted request logging
internal/psa/model/    hand-written structs for only the fields in use
internal/store/        cached lookups (boards, statuses, priorities, members, work roles, work types, locations, departments) with expiry, persisted to the cache dir
internal/tui/          root model and screen stack
  screens/             ticketlist, ticketdetail, ticketform, noteform, timeentry, settings
  components/          shared widgets
  theme/               all lipgloss styles
  keys/                key bindings and help
testdata/              cleaned-up API responses for tests
```

The API client is hand-written for the ~25 endpoints in use rather than generated from the 1,874-path spec.

## Storage layout

The team uses Linux, macOS, and Windows, so paths are resolved with `github.com/adrg/xdg`, never hard-coded. XDG environment variables (`XDG_CONFIG_HOME`, `XDG_STATE_HOME`, `XDG_CACHE_HOME`) override the defaults on every OS.

| Kind | Path (relative to the base dir) | Contents | Safe to delete? |
|---|---|---|---|
| Config | `psatui/config.yaml`, later `psatui/templates/*.yaml` | Site, company ID, public key, `clientId` (if from config) | No: user setup |
| Secrets | OS keyring (service `psatui`) | Private key only; never written to disk | No |
| State | `psatui/state/` | `psatui.log`, saved filters, last view/board, recent and watched tickets, running timer | Not ideal, but the app recovers |
| Cache | `psatui/cache/` | Codebase (`companyinfo`) result, lookup lists (boards; statuses, types, subtypes, items per board; priorities; members; work roles; work types; locations; departments), each with fetch time and expiry (default 24h) | Yes: re-fetched |

Base dirs that `adrg/xdg` resolves:

| OS | Config | State | Cache |
|---|---|---|---|
| Linux | `~/.config` | `~/.local/state` | `~/.cache` |
| macOS | `~/Library/Application Support` | `~/Library/Application Support` | `~/Library/Caches` |
| Windows | `%LOCALAPPDATA%` | `%LOCALAPPDATA%` | `%LOCALAPPDATA%\cache` |

On macOS and Windows, config and state share a base dir, which is why state and cache live in their own `state/` and `cache/` subfolders: nothing collides with `config.yaml`.

Rules:

- Ticket details, notes, time entries, companies, and contacts are customer data: keep them in memory only, never on disk.
- Directories `0700`, files `0600`. `adrg/xdg` creates parent directories with `0700`.
- Write state and cache files atomically: write a temp file in the same directory, then rename.
- A corrupt or unreadable cache file is treated as a cache miss, not an error.
- `psatui cache clear` (and a TUI key) deletes the cache folder.
- Multiple profiles later: add a profile subfolder under state and cache (e.g. `psatui/cache/<profile>/`).

## Phases

### Phase 1: read-only

- First-run setup: site, company ID, public and private keys; test the connection with `/system/info`.
- "My tickets": open tickets where I am owner or resource.
- Board view and saved filters.
- Ticket detail: header fields, description, scrollable notes and time entries (`/allNotes`).
- Search by ticket number, summary, or company; `r` refresh; `?` help.
- Open ticket in browser; copy ticket link.

### Phase 2: changes

- Add note: discussion, internal, or resolution; explicit notify toggle (`processNotifications`, default off).
- Change status (board-scoped), owner, priority, resources.
- Log time, including a running timer tied to a ticket.
- Create ticket with board-dependent type/subtype/item/status dropdowns.
  - Build the create flow as a form with Huh (https://github.com/charmbracelet/huh), which already runs inside Bubble Tea v2.
  - Ticket templates (optional): see below. Do not start them until ticket creation work begins.
- Confirm any change that would email a customer.
- Conflict check on `_info.lastUpdated` before saving.

#### Ticket templates (optional, deferred)

Templates are an optional way to create tickets. Plain ticket creation must work without them. Design and implementation wait until ticket creation is being built.

- Each template is defined in YAML and describes its own Huh form: which questions to ask, their field types, options, defaults, and validation.
- A template can also preset ticket fields (board, type/subtype/item, priority, etc.) and map answers into the summary and description.
- When creating a ticket, the user picks a template by its `title`; titles must be unique.
- Illustrative shape only; the schema is decided when this is built:

```yaml
title: New User Onboarding
board: Help Desk
type: Request
priority: Priority 3 - Normal Response
summary: "New user: {{ .first_name }} {{ .last_name }}"
questions:
  - key: first_name
    prompt: First name
    kind: input
    required: true
  - key: last_name
    prompt: Last name
    kind: input
    required: true
  - key: start_date
    prompt: Start date
    kind: input
  - key: licenses
    prompt: Licenses needed
    kind: multiselect
    options: [M365 Business Premium, Teams Phone, Adobe Acrobat]
description: |
  Start date: {{ .start_date }}
  Licenses: {{ join .licenses ", " }}
```

### Phase 3: extras

- Work-log marker quick insert in the note editor (`-`, `--`, `->`, `<-`, `<>`, `!!!`, `???`, `@`, `---`, `***`, `...`).
- Note templates.
- "My day" view from schedule entries.
- Change badges on watched tickets.
- Linked configurations and parent/child tickets.
- Scriptable subcommands, e.g. `psatui ticket get 12345 --json`.

## Open decisions

- `clientId`: build it into the binary via ldflags, or read it from config.

## Decisions

- Bubble Tea v2 and the matching v2 Charm modules. See `AGENTS.md` for the v2 rules agents must follow.
