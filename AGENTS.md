# PSATUI

Terminal UI for ConnectWise PSA (Manage): list, view, update, and create service tickets using the user's own member API keys. Built for the TGS IT Operations team. Go + Bubble Tea v2 + Lip Gloss v2 + Bubbles v2 + Huh v2. See `PLAN.md` for scope and phases.

## Commands

- Build: `go build ./...`
- Check (run before reporting done): `gofmt -l . && go vet ./... && go test ./...`
- Before push: `govulncheck ./...`
- Run: `go run ./cmd/psatui`
- Release check (local): `go run github.com/goreleaser/goreleaser/v2@latest release --snapshot --clean` (output in `dist/`, gitignored)
- Makefile shortcuts: `make check`, `make vuln`, `make snapshot`, `make install` (to `~/.local/bin`, override with `BINDIR=`), `make uninstall`, `make clean`

## CI/CD

- `.github/workflows/govulncheck.yml`: govulncheck on pushes to `main`, every PR, weekly, and on demand. Uses the Go version from `go.mod`.
- `.github/workflows/release.yml`: on a `v*` tag, runs govulncheck, then GoReleaser (`.goreleaser.yaml`) to publish Linux/macOS/Windows amd64+arm64 archives and checksums to a GitHub release.
- The version comes from the tag via `-X main.version`; `psatui version` prints it.
- Pushing a release tag is a push: only with the user's confirmation.

## Layout

- `internal/psa`: the only package that does HTTP. Screens never build URLs or conditions.
- `internal/store`: cached lookups. Screens get boards, statuses, and members from here.
- `internal/paths`: the only code that resolves file locations, via `github.com/adrg/xdg`.
- `internal/tui`: Bubble Tea models. `theme/` holds all styles; `keys/` holds all bindings.

## Storage

Full layout in `PLAN.md` (Storage layout). Rules:

- NEVER hard-code `~/.config`, `~/.cache`, `os.UserConfigDir`, or similar; go through `internal/paths` (adrg/xdg). The team runs Linux, macOS, and Windows.
- Config: `psatui/config.yaml`. State: `psatui/state/`. Cache: `psatui/cache/`. Keep the `state/` and `cache/` subfolders; on macOS and Windows config and state share a base dir.
- Private key: OS keyring only.
- NEVER persist ticket details, notes, time entries, companies, or contacts. Cache only PSA setup data (codebase, boards, statuses, types, priorities, members, work roles, work types, locations, departments) with an expiry.
- Directories `0700`, files `0600`, atomic writes (temp file + rename). Treat a corrupt cache file as a miss.

## API reference

- Spec: `ref/api_spec/psa_api_spec.json` (7.5 MB, gitignored). It lives in a gist: https://gist.github.com/byitkc/95c4ba808f57df13dd1808d79201c46a. If the file is missing, download it:
  `mkdir -p ref/api_spec && curl -fsSL https://gist.githubusercontent.com/byitkc/95c4ba808f57df13dd1808d79201c46a/raw/psa_api_spec.json -o ref/api_spec/psa_api_spec.json`
- NEVER read the spec whole; query with jq:
  - Find paths: `jq -r '.paths|keys[]' ref/api_spec/psa_api_spec.json | grep tickets`
  - Operation: `jq '.paths["/service/tickets/{id}"].patch' ref/api_spec/psa_api_spec.json`
  - Schema: `jq '.components.schemas.Ticket.properties|keys' ref/api_spec/psa_api_spec.json`
- Developer FAQ: `ref/developer_guide/faq.md`.
- Check every endpoint, field name, and required field against the spec. Do not rely on memory.

## PSA API rules

- Auth: Basic `companyId+publicKey:privateKey` plus a `clientId` header on every request.
- Edit with PATCH (JSON Patch array). NEVER use PUT on existing records.
- Always send `fields=` with only the fields the view needs.
- Build `conditions` with the escaping helper in `internal/psa`. NEVER join user input into query strings.
- Dates are UTC; in conditions they go in square brackets: `[2026-01-01T00:00:00Z]`.
- Notes: `processNotifications` defaults to false. Any change that can email a customer needs explicit user confirmation in the UI.
- Before saving, compare `_info.lastUpdated` with the loaded value and show a conflict instead of overwriting.
- Handle 429 with backoff. Treat a 404 on the first call as a likely auth failure.

## Charm v2 (Bubble Tea v2)

This project uses the v2 Charm stack. Most Bubble Tea examples online, and most model training data, are v1. Do not copy v1 code.

| Module | Import path |
|---|---|
| Bubble Tea | `tea "charm.land/bubbletea/v2"` |
| Lip Gloss | `charm.land/lipgloss/v2` |
| Bubbles | `charm.land/bubbles/v2/<component>` (e.g. `/key`, `/list`, `/table`, `/viewport`) |
| Huh | `charm.land/huh/v2` |

NEVER import `github.com/charmbracelet/bubbletea`, `.../lipgloss`, `.../bubbles`, or `.../huh`; those are v1.

v1 habits that are wrong in v2:

- `View()` returns `tea.View`, not `string`: `return tea.NewView(s)`.
- Terminal features are View fields, not program options or commands. Set `v.AltScreen = true`, `v.MouseMode = tea.MouseModeCellMotion`, `v.WindowTitle`, `v.Cursor` in the root `View()`. `tea.WithAltScreen()`, `tea.EnterAltScreen`, `tea.SetWindowTitle` and similar no longer exist.
- Match key presses with `case tea.KeyPressMsg:`. `tea.KeyMsg` is now an interface covering press and release.
- Key fields: `msg.Code` (was `Type`), `msg.Text` string (was `Runes`), `msg.Mod.Contains(tea.ModAlt)` (was `Alt`). Space is `"space"`, not `" "`.
- Paste arrives as `tea.PasteMsg` (`msg.Content`), not a key message.
- Mouse: `tea.MouseClickMsg`, `tea.MouseWheelMsg`, etc.; coordinates via `msg.Mouse()`; buttons are `tea.MouseLeft` etc.
- `tea.Sequence` (not `Sequentially`); `tea.RequestWindowSize` (not `WindowSize()`).
- Bubbles: `Width`/`Height` fields are now `SetWidth()`/`Width()` methods (help, progress, table, textinput, viewport). `DefaultKeyMap` is a function: `textinput.DefaultKeyMap()`. Use `New`, not `NewModel`.
- Lip Gloss: `lipgloss.Color(...)` is a function returning `color.Color`; `AdaptiveColor` is gone.

Light/dark theming: return `tea.RequestBackgroundColor` from the root `Init`. On `tea.BackgroundColorMsg`, build styles with `theme.New(msg.IsDark())` using `lipgloss.LightDark(isDark)`, and pass `isDark` to Bubbles style constructors (e.g. `help.DefaultStyles(isDark)`). Do not use `lipgloss/v2/compat`; it does blocking I/O outside the event loop.

Upstream references (read these before using an unfamiliar API):

- https://github.com/charmbracelet/bubbletea/blob/main/UPGRADE_GUIDE_V2.md
- https://github.com/charmbracelet/bubbles/blob/main/UPGRADE_GUIDE_V2.md
- https://github.com/charmbracelet/lipgloss/blob/main/UPGRADE_GUIDE_V2.md
- API docs: https://pkg.go.dev/charm.land/bubbletea/v2
- Examples: https://github.com/charmbracelet/bubbletea/tree/main/examples

## Bubble Tea rules

- Never block in `Update`. All I/O runs in a `tea.Cmd` that returns a typed `Msg`, cancelled through `context`.
- No package-level mutable state. Pass dependencies into constructors.
- Every screen handles `tea.WindowSizeMsg` and works at 80x24.
- Stdout belongs to the TUI. Log with `slog` to `psatui/state/psatui.log` under the state dir (`xdg.StateFile`).
- Every screen has an error state, a loading state, and an empty state.

## Secrets and safety

- Never log, print, or commit keys, the Authorization header, or the clientId. Redact them in debug logs.
- Tests NEVER call a real PSA instance. Use `httptest` with fixtures in `testdata/`.
- Fixtures must be cleaned of real company, contact, and member names, emails, and IDs.
- Write calls against a live instance happen only when the user runs them by hand.

## Testing

- `internal/psa`: table-driven tests for condition escaping, pagination, error mapping, and patch building.
- TUI: `internal/tui/tui_test.go` drives the root model through `Update` with a fake `Service` and asserts on the ANSI-stripped `View()` for each screen's main states (loading, error, empty, populated). Extend the harness there; do not start a real `tea.Program` in tests.
- If full-screen golden snapshots are added later, use `github.com/charmbracelet/x/exp/teatest/v2` with `tea.WithWindowSize(80, 24)` and a fixed `tea.WithColorProfile(...)`. It has no tagged release, so pin the pseudo-version and upgrade deliberately.
