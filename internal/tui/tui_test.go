package tui

import (
	"context"
	"errors"
	"image/color"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/byitkc/psatui/internal/config"
	"github.com/byitkc/psatui/internal/psa"
	"github.com/byitkc/psatui/internal/psa/model"
	"github.com/byitkc/psatui/internal/state"
	"github.com/byitkc/psatui/internal/tui/theme"
)

// fakeService records calls and returns canned data.
type fakeService struct {
	mu          sync.Mutex
	calls       []string
	tickets     []model.Ticket
	ticketsErr  error
	notes       []model.Note
	boards      []model.Named
	statuses    []model.BoardStatus
	cacheClears int
	closeReqs   []psa.CloseTicketRequest
	closeErr    error
	timeReqs    []psa.TimeEntryRequest
	timeErr     error
}

func (f *fakeService) record(call string) {
	f.mu.Lock()
	f.calls = append(f.calls, call)
	f.mu.Unlock()
}

func (f *fakeService) Me() model.Member {
	return model.Member{ID: 1, Identifier: "jdoe", FirstName: "Jane", LastName: "Doe"}
}

func (f *fakeService) MyTickets(context.Context) ([]model.Ticket, error) {
	f.record("mine")
	return f.tickets, f.ticketsErr
}

func (f *fakeService) BoardTickets(_ context.Context, id int, statusIDs []int, closed bool) ([]model.Ticket, error) {
	call := "board:" + itoa(id)
	if closed {
		call += ":closed"
	}
	// Like psa.BoardTicketsCondition: open statuses never filter closed tickets.
	if !closed && len(statusIDs) > 0 {
		ids := make([]string, len(statusIDs))
		for i, s := range statusIDs {
			ids[i] = itoa(s)
		}
		call += ":status=" + strings.Join(ids, ",")
	}
	f.record(call)
	return f.tickets, f.ticketsErr
}

func (f *fakeService) OpenBoardStatuses(_ context.Context, id int) ([]model.BoardStatus, error) {
	f.record("statuses:" + itoa(id))
	return f.statuses, nil
}

func (f *fakeService) CustomTickets(_ context.Context, filter psa.TicketFilter) ([]model.Ticket, error) {
	f.record("custom:" + filter.Condition().String())
	return f.tickets, f.ticketsErr
}

func (f *fakeService) Priorities(context.Context) ([]model.Priority, error) {
	return []model.Priority{{ID: 1, Name: "P1"}, {ID: 2, Name: "P2"}, {ID: 3, Name: "P3"}}, nil
}

func (f *fakeService) Members(context.Context) ([]model.Member, error) {
	return []model.Member{
		{ID: 1, Identifier: "jdoe", FirstName: "Jane", LastName: "Doe"},
		{ID: 2, Identifier: "bsmith", FirstName: "Bob", LastName: "Smith"},
	}, nil
}

func (f *fakeService) ClosedBoardStatuses(_ context.Context, id int) ([]model.BoardStatus, error) {
	f.record("closed-statuses:" + itoa(id))
	return []model.BoardStatus{{ID: 91, Name: "Completed", ClosedStatus: true}, {ID: 92, Name: "Cancelled", ClosedStatus: true}}, nil
}

func (f *fakeService) CloseTicket(_ context.Context, r psa.CloseTicketRequest) error {
	f.mu.Lock()
	f.closeReqs = append(f.closeReqs, r)
	f.mu.Unlock()
	return f.closeErr
}

func (f *fakeService) TimeEntrySetup(ctx context.Context, t model.Ticket) (psa.TimeEntrySetup, error) {
	f.record("time-setup:" + itoa(t.ID))
	members, _ := f.Members(ctx)
	return psa.TimeEntrySetup{
		WorkRoles:   []model.Named{{ID: 3, Name: "Support Engineer - Tier 3"}},
		WorkTypes:   []model.Named{{ID: 5, Name: "MS-Remote"}},
		Locations:   []model.Named{{ID: 1, Name: "TGS Central"}},
		Departments: []model.Named{{ID: 2, Name: "Internal IT Support"}},
		Members:     members,
		Statuses:    []model.BoardStatus{{ID: 10, Name: "Assigned"}, {ID: 91, Name: "Completed", ClosedStatus: true}},
		Defaults: model.TimeEntryDefaults{
			WorkRole:       &model.Ref{ID: 3, Name: "Support Engineer - Tier 3"},
			WorkType:       &model.Ref{ID: 5, Name: "MS-Remote"},
			Location:       &model.Ref{ID: 1, Name: "TGS Central"},
			Department:     &model.Ref{ID: 2, Name: "Internal IT Support"},
			BillableOption: "DoNotBill",
		},
	}, nil
}

func (f *fakeService) AddTimeEntry(_ context.Context, r psa.TimeEntryRequest) error {
	f.mu.Lock()
	f.timeReqs = append(f.timeReqs, r)
	f.mu.Unlock()
	return f.timeErr
}

func (f *fakeService) SearchTickets(_ context.Context, q string) ([]model.Ticket, error) {
	f.record("search:" + q)
	return f.tickets, f.ticketsErr
}

func (f *fakeService) Ticket(_ context.Context, id int) (model.Ticket, error) {
	f.record("ticket:" + itoa(id))
	for _, t := range f.tickets {
		if t.ID == id {
			return t, nil
		}
	}
	return model.Ticket{}, errors.New("not found")
}

func (f *fakeService) TicketNotes(_ context.Context, id int) ([]model.Note, error) {
	f.record("notes:" + itoa(id))
	return f.notes, nil
}

func (f *fakeService) Boards(context.Context) ([]model.Named, error) {
	f.record("boards")
	return f.boards, nil
}

func (f *fakeService) ClearCache() error {
	f.cacheClears++
	return nil
}
func (f *fakeService) TicketURL(id int) string { return "https://psa.example/ticket/" + itoa(id) }

func (f *fakeService) lastCall() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) == 0 {
		return ""
	}
	return f.calls[len(f.calls)-1]
}

type fakePrefs struct{ saved []state.Prefs }

func (f *fakePrefs) Save(p state.Prefs) error {
	f.saved = append(f.saved, p)
	return nil
}

type fakeFilters struct {
	saved [][]state.Filter
	load  []state.Filter
}

func (f *fakeFilters) Load() ([]state.Filter, error) { return f.load, nil }
func (f *fakeFilters) Save(fs []state.Filter) error {
	f.saved = append(f.saved, append([]state.Filter(nil), fs...))
	return nil
}

var testCfg = config.Config{Site: "na.myconnectwise.net", CompanyID: "examplecorp", PublicKey: "pub", ClientID: "cid"}

var sampleTickets = []model.Ticket{
	{
		ID: 1001, Summary: "Printer offline on 2nd floor", Company: model.Ref{Name: "Acme Corp"},
		Status: model.Ref{Name: "New"}, Priority: model.Ref{Name: "P3"}, Board: model.Ref{Name: "Help Desk"},
		Owner: &model.Ref{Identifier: "jdoe"}, Info: model.Info{DateEntered: "2026-12-01T14:00:00Z"},
	},
	{
		ID: 1002, Summary: "New laptop for Bob", Company: model.Ref{Name: "Globex"},
		Status: model.Ref{Name: "In Progress"}, Priority: model.Ref{Name: "P2"},
	},
}

type harness struct {
	t       *testing.T
	m       *Model
	svc     *fakeService
	filters *fakeFilters
	prefs   *fakePrefs
	opened  []string
	saved   []config.Config
	connErr error
	quit    bool
}

func newHarness(t *testing.T, needsSetup bool) *harness {
	t.Helper()
	return newHarnessWithPrefs(t, needsSetup, state.Prefs{})
}

func newHarnessWithPrefs(t *testing.T, needsSetup bool, prefs state.Prefs) *harness {
	t.Helper()
	h := &harness{t: t, svc: &fakeService{tickets: sampleTickets}, filters: &fakeFilters{}, prefs: &fakePrefs{}}
	d := Deps{
		Prefs:      prefs,
		PrefsStore: h.prefs,
		Ctx:        context.Background(),
		Config:     testCfg,
		PrivateKey: "priv",
		NeedsSetup: needsSetup,
		Connect: func(_ context.Context, cfg config.Config, key string) (Service, error) {
			if h.connErr != nil {
				return nil, h.connErr
			}
			if cfg.CompanyID == "" || key == "" {
				return nil, errors.New("missing credentials")
			}
			return h.svc, nil
		},
		SaveCredentials: func(cfg config.Config, key string) error {
			h.saved = append(h.saved, cfg)
			return nil
		},
		Filters: h.filters,
		OpenURL: func(u string) error {
			h.opened = append(h.opened, u)
			return nil
		},
		Now: func() time.Time { return time.Date(2026, 12, 14, 9, 0, 0, 0, time.Local) },
	}
	h.m = New(d)
	h.send(tea.WindowSizeMsg{Width: 120, Height: 30})
	h.exec(h.m.Init())
	return h
}

// exec runs cmd and feeds its message back into the model, like the Bubble Tea
// runtime does. Commands that block (cursor blink timers) are abandoned after a
// short wait, and feedback depth is capped so periodic messages cannot loop.
func (h *harness) exec(cmd tea.Cmd) {
	h.execDepth(cmd, 0)
}

func (h *harness) execDepth(cmd tea.Cmd, depth int) {
	if cmd == nil || depth > 20 {
		return
	}
	ch := make(chan tea.Msg, 1)
	go func() { ch <- cmd() }()
	var msg tea.Msg
	select {
	case msg = <-ch:
	case <-time.After(100 * time.Millisecond):
		return
	}
	switch msg := msg.(type) {
	case tea.BatchMsg:
		for _, c := range msg {
			h.execDepth(c, depth+1)
		}
	case tea.QuitMsg:
		h.quit = true
	case nil:
	default:
		_, next := h.m.Update(msg)
		h.execDepth(next, depth+1)
	}
}

func (h *harness) send(msg tea.Msg) {
	_, cmd := h.m.Update(msg)
	h.exec(cmd)
}

func (h *harness) key(s string) {
	var k tea.KeyPressMsg
	switch s {
	case "enter":
		k = tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		k = tea.KeyPressMsg{Code: tea.KeyEscape}
	case "backspace":
		k = tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "tab":
		k = tea.KeyPressMsg{Code: tea.KeyTab}
	case "f1":
		k = tea.KeyPressMsg{Code: tea.KeyF1}
	case "space":
		k = tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "left":
		k = tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		k = tea.KeyPressMsg{Code: tea.KeyRight}
	default:
		r := []rune(s)[0]
		k = tea.KeyPressMsg{Code: r, Text: s}
	}
	h.send(k)
}

func (h *harness) typeText(s string) {
	for _, r := range s {
		h.send(tea.KeyPressMsg{Code: r, Text: string(r)})
	}
}

func (h *harness) view() string {
	return ansi.Strip(h.m.View().Content)
}

func (h *harness) requireView(substrs ...string) {
	h.t.Helper()
	v := h.view()
	for _, s := range substrs {
		if !strings.Contains(v, s) {
			h.t.Fatalf("view missing %q:\n%s", s, v)
		}
	}
}

func TestStartsOnSetupWithoutConfig(t *testing.T) {
	h := newHarness(t, true)
	if h.m.screen != scrSetup {
		t.Fatalf("screen = %v, want setup", h.m.screen)
	}
	h.requireView("Connect to ConnectWise PSA", "Private key", "OS keyring")
}

func TestConnectsAndShowsMyTickets(t *testing.T) {
	h := newHarness(t, false)
	if h.m.screen != scrList {
		t.Fatalf("screen = %v, want list", h.m.screen)
	}
	if h.svc.lastCall() != "mine" {
		t.Errorf("last call = %q, want mine", h.svc.lastCall())
	}
	h.requireView("My tickets", "Jane Doe (jdoe)", "1001", "Printer offline", "Acme Corp", "Globex")
	if !h.m.View().AltScreen {
		t.Error("view does not use the alt screen")
	}
}

func TestConnectFailureReturnsToSetupWithError(t *testing.T) {
	h := newHarnessWithConnErr(t, errors.New("401 Unauthorized"))
	if h.m.screen != scrSetup {
		t.Fatalf("screen = %v, want setup", h.m.screen)
	}
	h.requireView("Could not connect: 401 Unauthorized")
}

func newHarnessWithConnErr(t *testing.T, err error) *harness {
	t.Helper()
	h := &harness{t: t, svc: &fakeService{tickets: sampleTickets}, filters: &fakeFilters{}, connErr: err}
	h.m = New(Deps{
		Ctx:        context.Background(),
		Config:     testCfg,
		PrivateKey: "priv",
		Connect: func(context.Context, config.Config, string) (Service, error) {
			return nil, h.connErr
		},
		SaveCredentials: func(config.Config, string) error { return nil },
		Filters:         h.filters,
		OpenURL:         func(string) error { return nil },
	})
	h.send(tea.WindowSizeMsg{Width: 120, Height: 30})
	h.exec(h.m.Init())
	return h
}

func TestSetupSubmitConnectsAndSavesCredentials(t *testing.T) {
	h := newHarness(t, true)
	// Fields are prefilled from Deps; accept each one.
	for range 5 {
		h.key("enter")
		if h.m.screen != scrSetup {
			break
		}
	}
	if h.m.screen != scrList {
		t.Fatalf("screen = %v after submitting setup, want list\n%s", h.m.screen, h.view())
	}
	if len(h.saved) != 1 || h.saved[0].CompanyID != "examplecorp" {
		t.Errorf("saved credentials = %+v", h.saved)
	}
	h.requireView("Connected and saved credentials")
}

func TestOpenDetailAndBack(t *testing.T) {
	h := newHarness(t, false)
	h.svc.notes = []model.Note{
		{
			Text: "User reports the printer shows offline.", DetailDescriptionFlag: true,
			Contact: &model.Ref{Name: "Pat User"}, Info: model.Info{DateEntered: "2026-12-01T14:00:00Z"},
		},
		{
			Text: "Power cycled the printer.", TimeStart: "2026-12-01T15:00:00Z", TimeEnd: "2026-12-01T15:30:00Z",
			Member: &model.Ref{Name: "Jane Doe"},
		},
	}
	h.key("enter")
	if h.m.screen != scrDetail {
		t.Fatalf("screen = %v, want detail", h.m.screen)
	}
	if h.svc.lastCall() != "notes:1001" {
		t.Errorf("last call = %q", h.svc.lastCall())
	}
	h.requireView("Ticket #1001", "#1001 Printer offline on 2nd floor", "Help Desk", "Description · Pat User",
		"User reports the printer", "Time · Jane Doe", "Power cycled")

	h.key("esc")
	if h.m.screen != scrList {
		t.Errorf("esc: screen = %v, want list", h.m.screen)
	}
}

func TestDescriptionBoxedAtTop(t *testing.T) {
	h := newHarness(t, false)
	// Matches the real ordering problem: a time entry starts before the
	// description was entered.
	h.svc.notes = []model.Note{
		{
			Text: "Searched audit logs.", TimeStart: "2026-12-02T16:34:00Z", TimeEnd: "2026-12-02T17:02:00Z",
			Member: &model.Ref{Name: "Brandon Young"},
		},
		{
			Text: "There is an unresolved SID with Send As permission on multiple mailboxes.", DetailDescriptionFlag: true,
			Member: &model.Ref{Name: "Brandon Young"}, Info: model.Info{DateEntered: "2026-12-02T17:01:00Z"},
		},
		{Text: "Tried to run the script.", TimeStart: "2026-12-02T17:02:00Z", Member: &model.Ref{Name: "Brandon Young"}},
	}
	h.key("enter")
	v := h.view()

	box := strings.Index(v, "╭")
	desc := strings.Index(v, "Description · Brandon Young")
	descText := strings.Index(v, "unresolved SID")
	firstTime := strings.Index(v, "Searched audit logs")
	if box < 0 || desc < 0 || descText < 0 || firstTime < 0 {
		t.Fatalf("missing box, description, or time entry:\n%s", v)
	}
	if !(box < desc && desc < descText && descText < firstTime) {
		t.Errorf("description box is not above the timeline:\n%s", v)
	}
	if strings.Count(v, "unresolved SID") != 1 {
		t.Errorf("description repeated in the timeline:\n%s", v)
	}
	if strings.Contains(v, "── Discussion") {
		t.Errorf("description still listed as a timeline discussion:\n%s", v)
	}
	for i, line := range strings.Split(v, "\n") {
		if w := ansi.StringWidth(line); w > 120 {
			t.Errorf("line %d is %d wide (window 120): %q", i, w, line)
		}
	}
}

func TestToggleNoteOrder(t *testing.T) {
	h := newHarness(t, false)
	h.svc.notes = []model.Note{
		{Text: "Opening description.", DetailDescriptionFlag: true, Info: model.Info{DateEntered: "2026-12-02T09:00:00Z"}},
		{Text: "First entry.", TimeStart: "2026-12-02T10:00:00Z"},
		{Text: "Second entry.", Info: model.Info{DateEntered: "2026-12-02T11:00:00Z"}},
		{Text: "Third entry.", TimeStart: "2026-12-02T12:00:00Z"},
	}
	h.key("enter")

	order := func() []int {
		v := h.view()
		return []int{
			strings.Index(v, "Opening description."),
			strings.Index(v, "First entry."),
			strings.Index(v, "Second entry."),
			strings.Index(v, "Third entry."),
		}
	}
	o := order()
	if !(o[0] < o[1] && o[1] < o[2] && o[2] < o[3]) {
		t.Fatalf("default not oldest first: %v\n%s", o, h.view())
	}
	h.requireView("oldest first")

	h.key("t")
	o = order()
	if !(o[0] < o[3] && o[3] < o[2] && o[2] < o[1]) {
		t.Fatalf("after toggle not newest first (description stays on top): %v\n%s", o, h.view())
	}
	h.requireView("newest first")

	// The choice carries over to the next ticket.
	h.key("esc")
	h.key("j")
	h.key("enter")
	h.requireView("Ticket #1002", "newest first")

	h.key("t")
	h.requireView("oldest first")

	// Each toggle is saved.
	if got := h.prefs.saved; len(got) != 2 || !got[0].NotesNewestFirst || got[1].NotesNewestFirst {
		t.Errorf("saved prefs = %+v, want [newest, oldest]", got)
	}
}

func TestSavedNoteOrderAppliesAtStartup(t *testing.T) {
	h := newHarnessWithPrefs(t, false, state.Prefs{NotesNewestFirst: true})
	h.svc.notes = []model.Note{
		{Text: "Older.", TimeStart: "2026-12-02T10:00:00Z"},
		{Text: "Newer.", TimeStart: "2026-12-02T12:00:00Z"},
	}
	h.key("enter")
	v := h.view()
	if !(strings.Index(v, "Newer.") < strings.Index(v, "Older.")) {
		t.Errorf("saved newest-first preference not applied:\n%s", v)
	}
	h.requireView("newest first")
}

func TestTicketFieldsAligned(t *testing.T) {
	st := theme.New(true)
	rows := [][2]ticketField{
		{{"Board", "Internal Support"}, {"Status", "In Progress"}},
		{{"Priority", "Priority 4 - Low"}, {"Type", "Application / Exchange"}},
		{{"Owner", "Brandon Young"}, {"Resources", ""}},
	}

	grid := strings.Split(strings.TrimRight(ansi.Strip(renderFields(rows, st, 120)), "\n"), "\n")
	if len(grid) != 3 {
		t.Fatalf("grid rows = %d:\n%s", len(grid), strings.Join(grid, "\n"))
	}
	// Values in each column start at the same offset on every row.
	for _, col := range []struct{ a, b, c string }{
		{"Internal Support", "Priority 4 - Low", "Brandon Young"},
		{"In Progress", "Application / Exchange", "—"},
	} {
		x := strings.Index(grid[0], col.a)
		if strings.Index(grid[1], col.b) != x || strings.Index(grid[2], col.c) != x {
			t.Errorf("column not aligned at %d:\n%s", x, strings.Join(grid, "\n"))
		}
	}
	if strings.Contains(grid[0], "Board:") {
		t.Errorf("labels still use the inline colon format: %q", grid[0])
	}
	if strings.Index(grid[0], "Internal Support")-len("Board") < 2 {
		t.Errorf("no spacing between label and value: %q", grid[0])
	}

	narrow := strings.Split(strings.TrimRight(ansi.Strip(renderFields(rows, st, 40)), "\n"), "\n")
	if len(narrow) != 6 {
		t.Fatalf("narrow layout should be one field per line, got %d:\n%s", len(narrow), strings.Join(narrow, "\n"))
	}
	x := strings.Index(narrow[0], "Internal Support")
	for _, line := range narrow {
		if w := ansi.StringWidth(line); w > 40 {
			t.Errorf("narrow line %d wide: %q", w, line)
		}
		if line[x-1] != ' ' {
			t.Errorf("narrow values not aligned at %d: %q", x, line)
		}
	}
}

func TestDescriptionIndex(t *testing.T) {
	tests := []struct {
		name  string
		notes []model.Note
		want  int
	}{
		{"none", nil, -1},
		{"only time", []model.Note{{TimeStart: "x"}}, -1},
		{"flagged wins over earlier discussion", []model.Note{{Text: "a"}, {Text: "b", DetailDescriptionFlag: true}}, 1},
		{"first discussion fallback", []model.Note{{TimeStart: "x"}, {InternalAnalysisFlag: true}, {Text: "c"}, {Text: "d"}}, 2},
		{"resolution never", []model.Note{{ResolutionFlag: true, DetailDescriptionFlag: true}}, -1},
	}
	for _, tt := range tests {
		if got := descriptionIndex(tt.notes); got != tt.want {
			t.Errorf("%s: got %d, want %d", tt.name, got, tt.want)
		}
	}
}

func TestSearch(t *testing.T) {
	h := newHarness(t, false)
	h.key("/")
	if h.m.screen != scrPrompt {
		t.Fatalf("screen = %v, want prompt", h.m.screen)
	}
	h.typeText("printer")
	h.key("enter")
	if got := h.svc.lastCall(); got != "search:printer" {
		t.Errorf("last call = %q", got)
	}
	h.requireView("Search: printer", "1001")
}

func TestOpenTicketByNumber(t *testing.T) {
	h := newHarness(t, false)
	h.requireView("# open ticket #")

	// Opens a ticket that is not in the current list.
	h.svc.tickets = append(h.svc.tickets, model.Ticket{ID: 642539, Summary: "Random SID allowed to Send As"})
	h.key("#")
	if h.m.screen != scrPrompt {
		t.Fatalf("#: screen = %v, want prompt", h.m.screen)
	}
	h.requireView("Open ticket")
	h.typeText("#642539")
	h.key("enter")
	if h.m.screen != scrDetail || h.svc.lastCall() != "notes:642539" {
		t.Fatalf("screen = %v, last call = %q; want detail for 642539", h.m.screen, h.svc.lastCall())
	}
	h.requireView("Ticket #642539", "Random SID allowed to Send As")
	h.key("esc")
	if h.m.screen != scrList {
		t.Errorf("esc from detail: screen = %v, want list", h.m.screen)
	}

	// Not a number: stays in the prompt with a message.
	h.key("#")
	h.typeText("abc")
	h.key("enter")
	if h.m.screen != scrPrompt {
		t.Errorf("invalid number left the prompt: screen = %v", h.m.screen)
	}
	h.requireView("Enter a ticket number")
	h.key("esc")

	// A number PSA does not have shows the detail error state.
	h.key("#")
	h.typeText("999")
	h.key("enter")
	h.requireView("Could not load ticket #999")
}

func TestStartupTicketFlagOpensTicket(t *testing.T) {
	h := &harness{t: t, svc: &fakeService{tickets: sampleTickets}, filters: &fakeFilters{}, prefs: &fakePrefs{}}
	h.m = New(Deps{
		Ctx:        context.Background(),
		Config:     testCfg,
		PrivateKey: "priv",
		OpenTicket: 1002,
		Connect: func(context.Context, config.Config, string) (Service, error) {
			return h.svc, nil
		},
		SaveCredentials: func(config.Config, string) error { return nil },
		Filters:         h.filters,
		PrefsStore:      h.prefs,
		OpenURL:         func(string) error { return nil },
	})
	h.send(tea.WindowSizeMsg{Width: 120, Height: 30})
	h.exec(h.m.Init())

	if h.m.screen != scrDetail {
		t.Fatalf("screen = %v, want detail", h.m.screen)
	}
	h.requireView("Ticket #1002", "New laptop for Bob")
	h.key("esc")
	if h.m.screen != scrList {
		t.Fatalf("esc: screen = %v, want list", h.m.screen)
	}
	h.requireView("My tickets", "Printer offline")

	// It only happens once, not on later reconnects.
	if h.m.d.OpenTicket != 0 {
		t.Errorf("OpenTicket not cleared: %d", h.m.d.OpenTicket)
	}
}

var flagBoards = []model.Named{
	{ID: 1, Name: "Help Desk"},
	{ID: 2, Name: "Internal Support"},
	{ID: 3, Name: "Projects"},
	{ID: 4, Name: "Project Intake"},
}

func newBoardFlagHarness(t *testing.T, board string) *harness {
	t.Helper()
	h := &harness{t: t, svc: &fakeService{
		tickets: sampleTickets, boards: flagBoards,
		statuses: []model.BoardStatus{{ID: 11, Name: "New"}},
	}, filters: &fakeFilters{}, prefs: &fakePrefs{}}
	h.m = New(Deps{
		Ctx:        context.Background(),
		Config:     testCfg,
		PrivateKey: "priv",
		OpenBoard:  board,
		Prefs:      state.Prefs{BoardStatuses: map[int][]int{1: {}, 2: {}, 3: {}, 4: {}}},
		Connect: func(context.Context, config.Config, string) (Service, error) {
			return h.svc, nil
		},
		SaveCredentials: func(config.Config, string) error { return nil },
		Filters:         h.filters,
		PrefsStore:      h.prefs,
		OpenURL:         func(string) error { return nil },
	})
	h.send(tea.WindowSizeMsg{Width: 120, Height: 30})
	h.exec(h.m.Init())
	return h
}

func TestStartupBoardFlag(t *testing.T) {
	t.Run("exact name, any case", func(t *testing.T) {
		h := newBoardFlagHarness(t, "help desk")
		if got := h.svc.lastCall(); got != "board:1" || h.m.screen != scrList {
			t.Fatalf("last call = %q, screen = %v", got, h.m.screen)
		}
		h.requireView("Board: Help Desk")
	})
	t.Run("single fuzzy match opens", func(t *testing.T) {
		h := newBoardFlagHarness(t, "internal")
		if got := h.svc.lastCall(); got != "board:2" {
			t.Fatalf("last call = %q, want board:2", got)
		}
		h.requireView("Board: Internal Support")
	})
	t.Run("subsequence match opens", func(t *testing.T) {
		h := newBoardFlagHarness(t, "hdsk")
		if got := h.svc.lastCall(); got != "board:1" {
			t.Fatalf("last call = %q, want board:1", got)
		}
	})
	t.Run("several matches are listed", func(t *testing.T) {
		h := newBoardFlagHarness(t, "proj")
		if h.m.screen != scrPicker {
			t.Fatalf("screen = %v, want picker", h.m.screen)
		}
		h.requireView(`Boards matching "proj"`, "Project Intake", "Projects")
		if strings.Contains(h.view(), "Help Desk") {
			t.Errorf("non-matching board listed:\n%s", h.view())
		}
		h.key("j")
		h.key("enter")
		if got := h.svc.lastCall(); got != "board:3" {
			t.Errorf("picked second match: last call = %q, want board:3 (Projects)", got)
		}
	})
	t.Run("no match lists every board", func(t *testing.T) {
		h := newBoardFlagHarness(t, "zzz")
		if h.m.screen != scrPicker {
			t.Fatalf("screen = %v, want picker", h.m.screen)
		}
		h.requireView(`No board matches "zzz"`, "Help Desk", "Internal Support", "Projects", "Project Intake")
		h.key("esc")
		if h.m.screen != scrList {
			t.Errorf("esc: screen = %v, want list", h.m.screen)
		}
		h.requireView("My tickets")
	})
}

func TestMatchBoards(t *testing.T) {
	names := func(bs []model.Named) []string {
		out := make([]string, len(bs))
		for i, b := range bs {
			out[i] = b.Name
		}
		return out
	}
	tests := []struct {
		query string
		want  []string
	}{
		{"Help Desk", []string{"Help Desk"}},
		{"  HELP   desk ", []string{"Help Desk"}},
		{"project", []string{"Project Intake", "Projects"}}, // prefixes, by name
		{"support", []string{"Internal Support"}},
		{"intake", []string{"Project Intake"}},
		{"pjts", []string{"Projects"}},
		{"s", []string{"Help Desk", "Internal Support", "Projects"}}, // "Project Intake" has no s
		{"ta", []string{"Project Intake", "Internal Support"}},       // contains before subsequence
		{"", nil},
		{"xyz", nil},
	}
	for _, tt := range tests {
		got := names(matchBoards(tt.query, flagBoards))
		if !slices.Equal(got, tt.want) {
			t.Errorf("matchBoards(%q) = %v, want %v", tt.query, got, tt.want)
		}
	}
}

func TestFilterEditorNewFilter(t *testing.T) {
	h := newHarness(t, false)
	h.svc.boards = []model.Named{{ID: 1, Name: "Help Desk"}, {ID: 2, Name: "Projects"}}
	h.svc.statuses = []model.BoardStatus{{ID: 11, Name: "New"}, {ID: 12, Name: "In Progress"}}

	h.key("F")
	if h.m.screen != scrEditor {
		t.Fatalf("F: screen = %v, want editor", h.m.screen)
	}
	h.requireView("New filter", "Board", "Priority", "Owner", "Company contains", "Tickets")

	h.key("j") // Any board -> Help Desk
	h.key("enter")
	h.send(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}) // P1
	h.key("enter")
	h.key("enter") // owner prefilled from My tickets: me
	h.typeText("acme")
	h.key("enter")
	h.key("enter") // Open

	h.requireView("Open statuses on Help Desk")
	h.send(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}) // untick New
	h.key("enter")

	want := `custom:closedFlag = false and board/id = 1 and status/id in (12) and priority/id in (1) and owner/identifier = "jdoe" and company/name contains "acme"`
	if got := h.svc.lastCall(); got != want {
		t.Fatalf("last call:\n got  %s\n want %s\n%s", got, want, h.view())
	}
	h.requireView(`Filter: Help Desk · In Progress · P1 · Owner: Jane Doe · Company: "acme" · Open`, "Press s to save")

	// Saving uses the normal s prompt.
	h.key("s")
	for range len(h.m.list.view.Title()) {
		h.send(tea.KeyPressMsg{Code: tea.KeyBackspace})
	}
	h.typeText("Acme P1")
	h.key("enter")
	saved := h.filters.saved[len(h.filters.saved)-1]
	if len(saved) != 1 || saved[0].Name != "Acme P1" || saved[0].Kind != state.ViewCustom || saved[0].Company != "acme" {
		t.Errorf("saved = %+v", saved)
	}
}

func TestFilterEditorEditSavedFilter(t *testing.T) {
	h := newHarness(t, false)
	h.svc.boards = []model.Named{{ID: 1, Name: "Help Desk"}}
	h.svc.statuses = []model.BoardStatus{{ID: 11, Name: "New"}, {ID: 12, Name: "In Progress"}}
	h.m.filters = []state.Filter{{Name: "HD", View: state.View{
		Kind: state.ViewCustom, BoardID: 1, BoardName: "Help Desk",
		StatusIDs: []int{12}, StatusNames: []string{"In Progress"}, PriorityIDs: []int{2}, PriorityNames: []string{"P2"},
	}}}

	h.key("f")
	h.key("e")
	h.requireView("Edit filter: HD", "Name")
	h.key("enter") // name: HD (unchanged)
	h.key("enter") // board: Help Desk (prefilled)
	h.key("enter") // priority: P2 (prefilled)
	h.key("enter") // owner: anyone
	h.key("enter") // company: empty
	h.key("j")     // Open -> Closed
	h.key("enter")

	if got := h.svc.lastCall(); got != `custom:closedFlag = true and board/id = 1 and priority/id in (2)` {
		t.Fatalf("last call = %q (closed: no status step, statuses ignored)", got)
	}
	saved := h.filters.saved[len(h.filters.saved)-1]
	if len(saved) != 1 || saved[0].Name != "HD" || !saved[0].Closed || len(saved[0].StatusIDs) != 0 {
		t.Errorf("edited filter = %+v", saved)
	}
	h.requireView("Saved filter HD", "Filter: Help Desk · P2 · Closed")
}

func TestFilterEditorRename(t *testing.T) {
	setup := func(t *testing.T) *harness {
		h := newHarness(t, false)
		h.svc.boards = []model.Named{{ID: 1, Name: "Help Desk"}}
		h.m.filters = []state.Filter{
			{Name: "HD", View: state.View{Kind: state.ViewCustom, BoardID: 1, BoardName: "Help Desk", Closed: true}},
			{Name: "Mine", View: state.View{Kind: state.ViewMine}},
		}
		h.key("f")
		h.key("e")
		h.requireView("Edit filter: HD")
		h.key("backspace")
		h.key("backspace")
		return h
	}
	finish := func(h *harness) {
		for range 5 { // board, priority, owner, company, tickets
			h.key("enter")
		}
	}

	t.Run("renames in place", func(t *testing.T) {
		h := setup(t)
		h.typeText("Help Desk closed")
		h.key("enter")
		finish(h)
		saved := h.filters.saved[len(h.filters.saved)-1]
		if len(saved) != 2 || saved[0].Name != "Help Desk closed" || !saved[0].Closed || saved[1].Name != "Mine" {
			t.Errorf("saved = %+v", saved)
		}
		h.requireView("Saved filter Help Desk closed (renamed from HD)")
	})
	t.Run("refuses an empty or duplicate name", func(t *testing.T) {
		h := setup(t)
		h.key("enter")
		h.requireView("enter a name")
		h.typeText("Mine")
		h.key("enter")
		h.requireView("another filter is already named Mine")
		if len(h.filters.saved) != 0 || h.m.screen != scrEditor {
			t.Errorf("saved %d times, screen = %v", len(h.filters.saved), h.m.screen)
		}
	})
}

func TestStarFilter(t *testing.T) {
	h := newHarness(t, false)
	h.m.filters = []state.Filter{
		{Name: "Alpha", View: state.View{Kind: state.ViewMine}},
		{Name: "Bravo", View: state.View{Kind: state.ViewSearch, Query: "printer"}},
	}
	h.key("f")
	h.requireView("* star filter")
	h.key("j")
	h.key("*")
	saved := h.filters.saved[len(h.filters.saved)-1]
	if len(saved) != 2 || saved[0].Name != "Bravo" || !saved[0].Starred || saved[1].Starred {
		t.Fatalf("saved = %+v", saved)
	}
	v := h.view()
	if a, b := strings.Index(v, "★ Bravo"), strings.Index(v, "Alpha"); a < 0 || b < a {
		t.Fatalf("Bravo should be starred and above Alpha:\n%s", v)
	}
	h.requireView("Starred Bravo")
	if h.m.picker.table.Cursor() != 0 {
		t.Errorf("cursor = %d, want 0 (follows Bravo)", h.m.picker.table.Cursor())
	}

	h.key("*")
	saved = h.filters.saved[len(h.filters.saved)-1]
	if saved[0].Starred || saved[1].Starred || strings.Contains(h.view(), "★") {
		t.Errorf("unstar: saved = %+v\n%s", saved, h.view())
	}
	h.requireView("Unstarred Bravo")
}

func TestFilterEditorCancel(t *testing.T) {
	h := newHarness(t, false)
	h.key("F")
	h.key("esc")
	if h.m.screen != scrList {
		t.Errorf("esc: screen = %v, want list", h.m.screen)
	}
	if got := h.svc.lastCall(); strings.HasPrefix(got, "custom:") {
		t.Errorf("cancel applied a filter: %q", got)
	}
}

// openCloseForm opens ticket 1001 and its close form.
func openCloseForm(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, false)
	h.svc.tickets[0].Board = model.Ref{ID: 3, Name: "Help Desk"}
	h.svc.tickets[0].Info.LastUpdated = "2026-12-13T10:00:00Z"
	h.key("enter")
	h.key("x")
	if h.m.screen != scrClose {
		t.Fatalf("x: screen = %v, want close form", h.m.screen)
	}
	if got := h.svc.lastCall(); got != "closed-statuses:3" {
		t.Fatalf("last call = %q, want closed-statuses:3", got)
	}
	h.requireView("Close ticket #1001", "Closed status", "Completed", "Time spent", "Resolution notes", "No emails are sent")
	return h
}

func (h *harness) fillClose(status int, worked, notes string) {
	for range status {
		h.key("j")
	}
	h.key("enter")
	h.typeText(worked)
	h.key("enter")
	h.typeText(notes)
	h.key("enter")
}

func TestCloseTicket(t *testing.T) {
	h := openCloseForm(t)
	before := time.Now()
	h.fillClose(1, "1h15m", "Removed the stale permission.")
	h.requireView("Close ticket #1001?", "Status: Cancelled", "Time entry: 1h15m ending now, added to the resolution")
	h.key("y")

	if len(h.svc.closeReqs) != 1 {
		t.Fatalf("close requests = %d\n%s", len(h.svc.closeReqs), h.view())
	}
	r := h.svc.closeReqs[0]
	if r.TicketID != 1001 || r.StatusID != 92 || r.Notes != "Removed the stale permission." || r.LastUpdated != "2026-12-13T10:00:00Z" {
		t.Errorf("request = %+v", r)
	}
	if r.End.Sub(r.Start) != 75*time.Minute || r.End.Before(before) {
		t.Errorf("time = %v..%v", r.Start, r.End)
	}
	if h.m.screen != scrDetail || h.svc.lastCall() != "notes:1001" {
		t.Errorf("after close: screen = %v, last call = %q (detail should reload)", h.m.screen, h.svc.lastCall())
	}
	h.requireView("Closed #1001 as Cancelled with 1h15m resolution time")
}

func TestCloseTicketCancelKeepsDraft(t *testing.T) {
	h := openCloseForm(t)
	h.fillClose(0, "30m", "Draft notes")
	h.key("n")
	if len(h.svc.closeReqs) != 0 || h.m.screen != scrDetail {
		t.Fatalf("cancel sent %d requests, screen = %v", len(h.svc.closeReqs), h.m.screen)
	}
	h.requireView("Not closed; your notes are kept")

	h.key("x")
	h.requireView("Draft notes", "30m")
}

func TestCloseTicketValidation(t *testing.T) {
	h := openCloseForm(t)
	h.key("enter")
	h.typeText("soon")
	h.key("enter")
	h.requireView("enter time like 30m, 1h15m, or 0.5")
	if len(h.svc.closeReqs) != 0 {
		t.Error("submitted with an invalid time")
	}
}

func TestCloseTicketFailures(t *testing.T) {
	t.Run("changed ticket keeps the draft", func(t *testing.T) {
		h := openCloseForm(t)
		h.svc.closeErr = psa.ErrTicketChanged
		h.fillClose(0, "0.5", "Keep me")
		h.key("y")
		h.requireView("ticket was changed since you opened it", "your notes are kept")
		h.key("x")
		h.requireView("Keep me")
	})
	t.Run("partial close drops the draft", func(t *testing.T) {
		h := openCloseForm(t)
		h.svc.closeErr = &psa.StatusNotChangedError{TimeEntryID: 555, Err: errors.New("status not allowed")}
		h.fillClose(0, "15m", "Partial")
		h.key("y")
		h.requireView("time entry 555 was added, but the status was not changed")
		h.key("x")
		if strings.Contains(h.view(), "Partial") {
			t.Errorf("draft kept after the time entry was created:\n%s", h.view())
		}
	})
}

func TestCloseAlreadyClosedTicket(t *testing.T) {
	h := newHarness(t, false)
	h.svc.tickets[0].ClosedFlag = true
	h.key("enter")
	h.key("x")
	if h.m.screen != scrDetail {
		t.Errorf("x on a closed ticket opened screen %v", h.m.screen)
	}
	h.requireView("Ticket #1001 is already closed")
}

func TestParseWorked(t *testing.T) {
	ok := map[string]time.Duration{
		"30m": 30 * time.Minute, "1h15m": 75 * time.Minute, "0.5": 30 * time.Minute,
		"1.25": 75 * time.Minute, " 2H ": 2 * time.Hour, "24h": 24 * time.Hour, "90s": 2 * time.Minute,
	}
	for in, want := range ok {
		if got, err := parseWorked(in); err != nil || got != want {
			t.Errorf("parseWorked(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "soon", "0", "-1h", "20s", "25h", "1.5x"} {
		if _, err := parseWorked(in); err == nil {
			t.Errorf("parseWorked(%q) accepted", in)
		}
	}
	if got := formatWorked(75 * time.Minute); got != "1h15m" {
		t.Errorf("formatWorked = %q", got)
	}
}

func TestParseTicketNumber(t *testing.T) {
	for in, want := range map[string]int{"1234": 1234, "#1234": 1234, " 42 ": 42} {
		if got, ok := parseTicketNumber(in); !ok || got != want {
			t.Errorf("parseTicketNumber(%q) = %d, %v", in, got, ok)
		}
	}
	for _, in := range []string{"", "#", "abc", "0", "-5", "12a"} {
		if _, ok := parseTicketNumber(in); ok {
			t.Errorf("parseTicketNumber(%q) accepted", in)
		}
	}
}

func TestSearchPromptEscapeCancels(t *testing.T) {
	h := newHarness(t, false)
	h.key("/")
	h.typeText("q")
	h.key("esc")
	if h.m.screen != scrList || h.quit {
		t.Errorf("screen = %v, quit = %v; typing q in the prompt must not quit", h.m.screen, h.quit)
	}
}

func TestBoardPickerAndSavedFilters(t *testing.T) {
	h := newHarness(t, false)
	h.svc.boards = []model.Named{{ID: 3, Name: "Help Desk"}, {ID: 7, Name: "Projects"}}

	h.svc.statuses = []model.BoardStatus{{ID: 51, Name: "New"}, {ID: 52, Name: "Waiting"}}

	h.key("b")
	h.requireView("Help Desk", "Projects")
	h.key("j")
	h.key("enter")
	h.requireView("Open statuses on Projects", "[x] New", "[x] Waiting")
	h.key("enter")
	if got := h.svc.lastCall(); got != "board:7" {
		t.Fatalf("last call = %q, want board:7 (all statuses = no status filter)", got)
	}
	h.requireView("Board: Projects")

	// Save the board view under a custom name.
	h.key("s")
	for range len(h.m.list.view.Title()) {
		h.send(tea.KeyPressMsg{Code: tea.KeyBackspace})
	}
	h.typeText("Proj")
	h.key("enter")
	if len(h.filters.saved) != 1 {
		t.Fatalf("saves = %d, want 1", len(h.filters.saved))
	}
	f := h.filters.saved[0][0]
	if f.Name != "Proj" || f.Kind != state.ViewBoard || f.BoardID != 7 {
		t.Errorf("saved filter = %+v", f)
	}

	// Back to my tickets, then apply the saved filter.
	h.key("m")
	h.key("f")
	h.requireView("Proj  (Board: Projects)")
	h.key("enter")
	if got := h.svc.lastCall(); got != "board:7" {
		t.Errorf("applying filter: last call = %q", got)
	}

	// Delete it.
	h.key("f")
	h.key("d")
	if got := h.filters.saved[len(h.filters.saved)-1]; len(got) != 0 {
		t.Errorf("after delete saved = %+v", got)
	}
	h.requireView("No saved filters")
}

func TestBoardPickerSearch(t *testing.T) {
	h := newHarness(t, false)
	h.svc.boards = []model.Named{
		{ID: 1, Name: "Approvals - Operations"},
		{ID: 2, Name: "Help Desk"},
		{ID: 3, Name: "Operations"},
		{ID: 4, Name: "Projects"},
	}
	h.svc.statuses = []model.BoardStatus{{ID: 51, Name: "New"}}
	h.key("b")
	h.requireView("/ search")
	h.key("/")
	h.typeText("opera")
	v := h.view()
	if strings.Contains(v, "Help Desk") || strings.Contains(v, "Projects") {
		t.Fatalf("search should hide non-matching boards:\n%s", v)
	}
	// Prefix match ranks above contains, and the exact name doesn't hide the rest.
	if got := h.m.picker.names; !slices.Equal(got, []string{"Operations", "Approvals - Operations"}) {
		t.Fatalf("rows = %q, want Operations then Approvals - Operations", got)
	}
	h.requireView("/ opera", "esc clear search")

	// j is typed into the search, not used to move.
	h.typeText("j")
	h.requireView(`No boards match "operaj"`)
	h.key("backspace")

	h.send(tea.KeyPressMsg{Code: tea.KeyDown})
	h.key("enter")
	h.requireView("Open statuses on Approvals - Operations")
	h.key("esc")

	h.key("b")
	h.key("/")
	h.typeText("hdsk")
	h.requireView("Help Desk")
	h.key("esc")
	h.requireView("Help Desk", "Projects", "Operations")
	if h.m.picker.searching || h.m.screen != scrPicker {
		t.Errorf("esc should clear the search and stay on the board list")
	}
}

func TestHideBoards(t *testing.T) {
	h := newHarness(t, false)
	h.svc.boards = []model.Named{{ID: 1, Name: "Help Desk"}, {ID: 2, Name: "zzzOld Board"}, {ID: 3, Name: "Projects"}}
	h.key("b")
	h.requireView("h hide/unhide board", "H show hidden boards")
	h.key("j")
	h.key("h")
	if got := h.m.picker.names; !slices.Equal(got, []string{"Help Desk", "Projects"}) {
		t.Fatalf("after hiding: rows = %q", got)
	}
	if h.m.picker.table.Cursor() != 1 {
		t.Errorf("cursor = %d, want 1 (same row)", h.m.picker.table.Cursor())
	}
	h.requireView("Hid zzzOld Board (H shows hidden boards)")
	if last := h.prefs.saved[len(h.prefs.saved)-1]; !slices.Equal(last.HiddenBoards, []int{2}) {
		t.Fatalf("saved hidden boards = %v", last.HiddenBoards)
	}

	// Hidden boards stay out of search, and out of the list next time.
	h.key("/")
	h.typeText("old")
	h.requireView(`No boards match "old"`)
	h.key("esc")
	h.key("esc")
	h.key("b")
	if got := h.m.picker.names; !slices.Equal(got, []string{"Help Desk", "Projects"}) {
		t.Fatalf("reopened: rows = %q", got)
	}

	// H shows them marked; h unhides.
	h.key("H")
	if got := h.m.picker.names; !slices.Equal(got, []string{"Help Desk", "zzzOld Board  (hidden)", "Projects"}) {
		t.Fatalf("show hidden: rows = %q", got)
	}
	h.key("j")
	h.key("h")
	h.requireView("Unhid zzzOld Board")
	if last := h.prefs.saved[len(h.prefs.saved)-1]; len(last.HiddenBoards) != 0 {
		t.Errorf("after unhide: saved hidden boards = %v", last.HiddenBoards)
	}
	if got := h.m.picker.names; !slices.Equal(got, []string{"Help Desk", "zzzOld Board", "Projects"}) {
		t.Errorf("after unhide: rows = %q", got)
	}
}

func TestHiddenBoardsElsewhere(t *testing.T) {
	boards := []model.Named{{ID: 1, Name: "Help Desk"}, {ID: 2, Name: "Help Desk Old"}, {ID: 3, Name: "zzzArchive"}}
	start := func(t *testing.T) *harness {
		h := newHarnessWithPrefs(t, false, state.Prefs{HiddenBoards: []int{2, 3}})
		h.svc.boards = boards
		h.svc.statuses = []model.BoardStatus{{ID: 51, Name: "New"}}
		return h
	}

	t.Run("filter editor leaves hidden boards out", func(t *testing.T) {
		h := start(t)
		h.key("F")
		h.requireView("Help Desk")
		if v := h.view(); strings.Contains(v, "Help Desk Old") || strings.Contains(v, "zzzArchive") {
			t.Errorf("hidden boards offered:\n%s", v)
		}
	})
	t.Run("--board prefers visible boards", func(t *testing.T) {
		h := start(t)
		h.exec(h.m.loadBoardPicker("Boards", "help"))
		if got := h.m.picker.board.BoardName; got != "Help Desk" {
			t.Errorf("--board help opened %q, want Help Desk (Help Desk Old is hidden)", got)
		}
	})
	t.Run("--board still finds a hidden board", func(t *testing.T) {
		h := start(t)
		h.exec(h.m.loadBoardPicker("Boards", "archive"))
		if got := h.m.picker.board.BoardName; got != "zzzArchive" {
			t.Errorf("--board archive opened %q, want zzzArchive", got)
		}
	})
}

func TestBoardStatusSelection(t *testing.T) {
	h := newHarness(t, false)
	h.svc.boards = []model.Named{{ID: 3, Name: "Help Desk"}}
	h.svc.statuses = []model.BoardStatus{{ID: 11, Name: "New"}, {ID: 12, Name: "In Progress"}, {ID: 13, Name: "Waiting"}}

	h.key("b")
	h.key("enter")
	if got := h.svc.lastCall(); got != "statuses:3" {
		t.Fatalf("last call = %q, want statuses:3", got)
	}
	h.requireView("[x] New", "[x] In Progress", "[x] Waiting", "space toggle")

	// Uncheck "In Progress".
	h.key("j")
	h.send(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	h.requireView("[x] New", "[ ] In Progress", "[x] Waiting")
	h.key("enter")
	if got := h.svc.lastCall(); got != "board:3:status=11,13" {
		t.Fatalf("last call = %q, want board:3:status=11,13", got)
	}
	h.requireView("Board: Help Desk · New, Waiting")

	// Reopening the board applies the remembered selection without asking.
	h.key("m")
	h.key("b")
	h.key("enter")
	if got := h.svc.lastCall(); got != "board:3:status=11,13" || h.m.screen != scrList {
		t.Fatalf("reopen: last call = %q, screen = %v; want remembered statuses applied", got, h.m.screen)
	}
	h.requireView("Board: Help Desk · New, Waiting")

	// e opens the picker on the current selection.
	h.key("e")
	if h.m.screen != scrPicker {
		t.Fatalf("e: screen = %v, want picker", h.m.screen)
	}
	h.requireView("[x] New", "[ ] In Progress", "[x] Waiting")

	// None selected is refused; esc returns to the list.
	h.key("a") // not all selected -> select all
	h.requireView("[x] In Progress")
	h.key("a") // all selected -> clear
	h.requireView("[ ] New", "[ ] In Progress", "[ ] Waiting")
	before := h.svc.lastCall()
	h.key("enter")
	if h.svc.lastCall() != before || h.m.screen != scrPicker {
		t.Errorf("applied an empty status selection")
	}
	h.requireView("Select at least one status")
	h.key("esc")
	if h.m.screen != scrList {
		t.Errorf("esc from status picker: screen = %v, want list", h.m.screen)
	}
}

func TestBoardStatusesRememberedAcrossRuns(t *testing.T) {
	statuses := []model.BoardStatus{{ID: 11, Name: "New"}, {ID: 12, Name: "In Progress"}, {ID: 13, Name: "Waiting"}}
	boards := []model.Named{{ID: 3, Name: "Help Desk"}, {ID: 4, Name: "Projects"}}

	// First run: pick New + Waiting on Help Desk.
	h := newHarness(t, false)
	h.svc.boards, h.svc.statuses = boards, statuses
	h.key("b")
	h.key("enter")
	h.key("j")
	h.send(tea.KeyPressMsg{Code: tea.KeySpace, Text: " "})
	h.key("enter")
	last := h.prefs.saved[len(h.prefs.saved)-1]
	if got := last.BoardStatuses[3]; !slices.Equal(got, []int{11, 13}) {
		t.Fatalf("saved board 3 statuses = %v, want [11 13] (prefs %+v)", got, last)
	}

	// Second run with the saved prefs: opening Help Desk goes straight to its
	// tickets with the remembered statuses.
	h2 := newHarnessWithPrefs(t, false, last)
	h2.svc.boards, h2.svc.statuses = boards, statuses
	h2.key("b")
	h2.key("enter")
	if got := h2.svc.lastCall(); got != "board:3:status=11,13" || h2.m.screen != scrList {
		t.Fatalf("second run: last call = %q, screen = %v", got, h2.m.screen)
	}

	// Another board without a saved selection asks, starting with everything.
	h2.key("b")
	h2.key("j")
	h2.key("enter")
	h2.requireView("Open statuses on Projects", "[x] New", "[x] In Progress", "[x] Waiting")
	h2.key("esc")

	// Choosing all statuses on Help Desk is remembered as "all" (empty list),
	// and the next open applies it without asking.
	h2.key("b")
	h2.key("enter")
	h2.key("e")
	h2.key("a")
	h2.key("enter")
	last = h2.prefs.saved[len(h2.prefs.saved)-1]
	if got, ok := last.BoardStatuses[3]; !ok || len(got) != 0 {
		t.Fatalf("all statuses: remembered = %v, %v; want empty list", got, ok)
	}
	h2.key("m")
	h2.key("b")
	h2.key("enter")
	if got := h2.svc.lastCall(); got != "board:3" || h2.m.screen != scrList {
		t.Errorf("all statuses reopen: last call = %q, screen = %v", got, h2.m.screen)
	}
}

func TestToggleOpenClosedOnBoard(t *testing.T) {
	h := newHarnessWithPrefs(t, false, state.Prefs{BoardStatuses: map[int][]int{3: {11}}})
	h.svc.boards = []model.Named{{ID: 3, Name: "Help Desk"}}
	h.svc.statuses = []model.BoardStatus{{ID: 11, Name: "New"}, {ID: 13, Name: "Waiting"}}

	h.key("b")
	h.key("enter")
	if got := h.svc.lastCall(); got != "board:3:status=11" {
		t.Fatalf("open board: last call = %q", got)
	}

	h.key("c")
	if got := h.svc.lastCall(); got != "board:3:closed" {
		t.Fatalf("c: last call = %q, want board:3:closed (open statuses not applied)", got)
	}
	h.requireView("Board: Help Desk · Closed", "c open/closed")

	// e is refused in the closed view.
	h.key("e")
	if h.m.screen != scrList {
		t.Errorf("e in closed view opened screen %v", h.m.screen)
	}
	h.requireView("Status selection applies to open tickets")

	// c again returns to open tickets with the remembered statuses.
	h.key("c")
	if got := h.svc.lastCall(); got != "board:3:status=11" {
		t.Errorf("c back: last call = %q, want board:3:status=11", got)
	}
	h.requireView("Board: Help Desk · New")

	// c outside a board view does nothing but explain.
	h.key("m")
	before := h.svc.lastCall()
	h.key("c")
	if h.svc.lastCall() != before {
		t.Errorf("c on My tickets loaded %q", h.svc.lastCall())
	}
	h.requireView("Open/closed applies to a board view")
}

func TestEditStatusesOutsideBoardView(t *testing.T) {
	h := newHarness(t, false)
	h.key("e")
	if h.m.screen != scrList {
		t.Errorf("e on My tickets opened screen %v", h.m.screen)
	}
	h.requireView("Statuses can be changed on a board view")
}

func TestRememberedStatusesThatNoLongerExist(t *testing.T) {
	h := newHarnessWithPrefs(t, false, state.Prefs{NotesNewestFirst: true, BoardStatuses: map[int][]int{3: {99}}})
	h.svc.boards = []model.Named{{ID: 3, Name: "Help Desk"}}
	h.svc.statuses = []model.BoardStatus{{ID: 11, Name: "New"}, {ID: 13, Name: "Waiting"}}
	h.key("b")
	h.key("enter")
	h.requireView("[x] New", "[x] Waiting")

	h.key("enter")
	last := h.prefs.saved[len(h.prefs.saved)-1]
	if !last.NotesNewestFirst {
		t.Errorf("saving board statuses reset the note order: %+v", last)
	}
}

func TestLoadErrorAndRetry(t *testing.T) {
	h := newHarness(t, false)
	h.svc.ticketsErr = errors.New("psa down")
	h.key("r")
	h.requireView("Could not load tickets: psa down", "Press r to retry")

	h.svc.ticketsErr = nil
	h.key("r")
	h.requireView("Printer offline")
}

func TestEmptyList(t *testing.T) {
	h := newHarness(t, false)
	h.svc.tickets = nil
	h.key("r")
	h.requireView("No tickets in My tickets.")
}

func TestStaleResponseIgnored(t *testing.T) {
	h := newHarness(t, false)
	h.m.list.seq = 5
	h.send(ticketsMsg{seq: 4, tickets: []model.Ticket{{ID: 9, Summary: "stale"}}})
	if strings.Contains(h.view(), "stale") {
		t.Error("stale response replaced the list")
	}
}

func TestOpenCopyAndClearCache(t *testing.T) {
	h := newHarness(t, false)

	h.key("o")
	if len(h.opened) != 1 || h.opened[0] != "https://psa.example/ticket/1001" {
		t.Errorf("opened = %v", h.opened)
	}
	h.requireView("Opened #1001 in browser")

	_, cmd := h.m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	if cmd == nil {
		t.Error("copy returned no clipboard command")
	}
	h.requireView("Copied link to #1001")

	h.send(tea.KeyPressMsg{Code: 'C', Text: "C"})
	if h.svc.cacheClears != 1 {
		t.Errorf("cache clears = %d", h.svc.cacheClears)
	}
	h.requireView("Cache cleared")
}

func TestHelpToggleAndQuit(t *testing.T) {
	h := newHarness(t, false)
	h.key("?")
	h.requireView("save filter", "clear cache", "open in browser")
	h.key("enter")
	h.key("q")
	if h.quit || h.m.screen != scrList {
		t.Errorf("q in detail: quit = %v, screen = %v; want back to the list", h.quit, h.m.screen)
	}
	h.key("q")
	if h.quit {
		t.Error("lowercase q quit")
	}
	h.key("Q")
	if !h.quit {
		t.Error("Q did not quit")
	}
}

func TestThemeFollowsBackground(t *testing.T) {
	h := newHarness(t, false)
	h.send(tea.BackgroundColorMsg{Color: color.White})
	if h.m.styles.IsDark {
		t.Error("white background: styles are dark")
	}
	h.send(tea.BackgroundColorMsg{Color: color.Black})
	if !h.m.styles.IsDark {
		t.Error("black background: styles are light")
	}
}

func TestSmallWindowStillRenders(t *testing.T) {
	h := newHarness(t, false)
	h.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	lines := strings.Split(h.view(), "\n")
	if len(lines) > 24 {
		t.Errorf("view is %d lines at 80x24", len(lines))
	}
}
