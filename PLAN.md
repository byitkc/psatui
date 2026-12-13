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

## References

`ref/` holds the PSA OpenAPI spec (`ref/api_spec/psa_api_spec.json`, PSA 2026.11) and a plain-text copy of the developer FAQ (`ref/developer_guide/faq.md`). Check them whenever making changes to the tool.

## Architecture

```
cmd/psatui/            main, flags, version via ldflags
internal/config/       XDG config (~/.config/psatui), private key in OS keyring
internal/psa/          HTTP client: auth, codebase lookup, conditions builder, pagination,
                       typed errors, 429 backoff, redacted request logging
internal/psa/model/    hand-written structs for only the fields in use
internal/store/        cached lookups (boards, statuses, priorities, members) with expiry
internal/tui/          root model and screen stack
  screens/             ticketlist, ticketdetail, ticketform, noteform, timeentry, settings
  components/          shared widgets
  theme/               all lipgloss styles
  keys/                key bindings and help
testdata/              cleaned-up API responses for tests
```

The API client is hand-written for the ~25 endpoints in use rather than generated from the 1,874-path spec.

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
- Confirm any change that would email a customer.
- Conflict check on `_info.lastUpdated` before saving.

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
