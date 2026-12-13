# PSATUI

Terminal UI for ConnectWise PSA (Manage): list, view, update, and create service tickets using the user's own member API keys. Built for the TGS IT Operations team. Go + Bubble Tea + Lip Gloss + Bubbles + Huh. See `PLAN.md` for scope and phases.

## Commands

- Build: `go build ./...`
- Check (run before reporting done): `gofmt -l . && go vet ./... && go test ./...`
- Before push: `govulncheck ./...`
- Run: `go run ./cmd/psatui`

## Layout

- `internal/psa`: the only package that does HTTP. Screens never build URLs or conditions.
- `internal/store`: cached lookups. Screens get boards, statuses, and members from here.
- `internal/tui`: Bubble Tea models. `theme/` holds all styles; `keys/` holds all bindings.

## API reference

- Spec: `ref/api_spec/psa_api_spec.json` (7.5 MB). NEVER read it whole; query with jq:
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

## Bubble Tea rules

- Never block in `Update`. All I/O runs in a `tea.Cmd` that returns a typed `Msg`, cancelled through `context`.
- No package-level mutable state. Pass dependencies into constructors.
- Every screen handles `tea.WindowSizeMsg` and works at 80x24.
- Stdout belongs to the TUI. Log with `slog` to `$XDG_STATE_HOME/psatui/psatui.log`.
- Every screen has an error state, a loading state, and an empty state.

## Secrets and safety

- Never log, print, or commit keys, the Authorization header, or the clientId. Redact them in debug logs.
- Tests NEVER call a real PSA instance. Use `httptest` with fixtures in `testdata/`.
- Fixtures must be cleaned of real company, contact, and member names, emails, and IDs.
- Write calls against a live instance happen only when the user runs them by hand.

## Testing

- `internal/psa`: table-driven tests for condition escaping, pagination, error mapping, and patch building.
- TUI: `teatest` golden tests for each screen's main states. Update goldens only when the change is intended.
