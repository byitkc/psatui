# TODO

## Setup

- [ ] Add Charm v2 dependencies (`charm.land/bubbletea/v2`, `charm.land/lipgloss/v2`, `charm.land/bubbles/v2`, `charm.land/huh/v2`)
- [ ] Decide how `clientId` is supplied (ldflags or config)
- [ ] Register a `clientId` at developer.connectwise.com
- [ ] Scaffold `cmd/psatui` and `internal/` package layout
- [x] Add govulncheck GitHub Action (PRs + scheduled)
- [x] Add GoReleaser config and tag-triggered release workflow

## Phase 1: Read-only

- [ ] Paths: `internal/paths` with adrg/xdg for config, state, and cache
- [ ] Config: config file and private key in OS keyring
- [ ] PSA client: auth headers, codebase lookup, typed errors, 429 backoff, redacted logging
- [ ] PSA client: conditions builder with escaping
- [ ] PSA client: pagination
- [ ] Lookup cache for boards, statuses, priorities, members (on disk, with expiry)
- [ ] `psatui cache clear` command and TUI key
- [ ] First-run setup screen with connection test (`/system/info`)
- [ ] "My tickets" view (open, owner or resource is me)
- [ ] Board view
- [ ] Saved filters
- [ ] Ticket detail: header fields, description, notes and time entries (`/allNotes`)
- [ ] Search by ticket number, summary, or company
- [ ] Refresh (`r`) and help (`?`) keybindings
- [ ] Light/dark theme from `tea.BackgroundColorMsg`
- [ ] Open ticket in browser
- [ ] Copy ticket link

## Phase 2: Changes

- [ ] Add note: discussion, internal, or resolution
- [ ] Notify toggle on notes (`processNotifications`, default off)
- [ ] Confirm any change that would email a customer
- [ ] Conflict check on `_info.lastUpdated` before saving
- [ ] Change status (board-scoped)
- [ ] Change owner
- [ ] Change priority
- [ ] Change resources
- [ ] Log time entry
- [ ] Running timer tied to a ticket
- [ ] Create ticket with board-dependent type/subtype/item/status dropdowns (Huh form)
- [ ] (Optional, after ticket creation works) YAML-defined ticket templates: custom Huh questions per template, selected by title

## Phase 3: Extras

- [ ] Work-log marker quick insert in the note editor
- [ ] Note templates
- [ ] "My day" view from schedule entries
- [ ] Change badges on watched tickets
- [ ] Linked configurations on ticket detail
- [ ] Parent/child tickets on ticket detail
- [ ] Scriptable subcommands (e.g. `psatui ticket get 12345 --json`)
