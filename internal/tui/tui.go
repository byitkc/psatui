// Package tui is PSATUI's Bubble Tea interface.
package tui

import (
	"context"
	"maps"
	"slices"
	"strings"
	"time"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/byitkc/psatui/internal/config"
	"github.com/byitkc/psatui/internal/psa"
	"github.com/byitkc/psatui/internal/psa/model"
	"github.com/byitkc/psatui/internal/state"
	"github.com/byitkc/psatui/internal/tui/keys"
	"github.com/byitkc/psatui/internal/tui/theme"
)

// requestTimeout bounds every PSA call made from the UI.
const requestTimeout = 60 * time.Second

// Service is what the TUI needs from a connected PSA session (*app.Session).
type Service interface {
	Me() model.Member
	MyTickets(ctx context.Context) ([]model.Ticket, error)
	BoardTickets(ctx context.Context, boardID int, statusIDs []int, closed bool) ([]model.Ticket, error)
	OpenBoardStatuses(ctx context.Context, boardID int) ([]model.BoardStatus, error)
	SearchTickets(ctx context.Context, query string) ([]model.Ticket, error)
	CustomTickets(ctx context.Context, f psa.TicketFilter) ([]model.Ticket, error)
	Priorities(ctx context.Context) ([]model.Priority, error)
	Members(ctx context.Context) ([]model.Member, error)
	ClosedBoardStatuses(ctx context.Context, boardID int) ([]model.BoardStatus, error)
	CloseTicket(ctx context.Context, r psa.CloseTicketRequest) error
	TimeEntrySetup(ctx context.Context, t model.Ticket) (psa.TimeEntrySetup, error)
	AddTimeEntry(ctx context.Context, r psa.TimeEntryRequest) error
	Ticket(ctx context.Context, id int) (model.Ticket, error)
	TicketNotes(ctx context.Context, id int) ([]model.Note, error)
	Boards(ctx context.Context) ([]model.Named, error)
	ClearCache() error
	TicketURL(id int) string
}

// FilterStore loads and saves saved filters (state.Filters).
type FilterStore interface {
	Load() ([]state.Filter, error)
	Save([]state.Filter) error
}

// PrefsStore saves UI preferences (state.PrefsFile).
type PrefsStore interface {
	Save(state.Prefs) error
}

// Deps are the TUI's dependencies.
type Deps struct {
	// Ctx is cancelled when the program exits.
	Ctx context.Context
	// Config prefills setup; when NeedsSetup is false it is used to connect.
	Config     config.Config
	PrivateKey string
	NeedsSetup bool
	// SetupError is shown on the setup screen (e.g. an unreadable config).
	SetupError string

	Connect         func(ctx context.Context, cfg config.Config, privateKey string) (Service, error)
	SaveCredentials func(cfg config.Config, privateKey string) error
	Filters         FilterStore
	OpenURL         func(url string) error
	// Prefs are the saved preferences at startup; PrefsStore saves changes.
	Prefs      state.Prefs
	PrefsStore PrefsStore
	// OpenTicket, when non-zero, is opened once connected (psatui -t N).
	OpenTicket int
	// OpenBoard, when set, is the board name to open once connected
	// (psatui -b NAME); it is matched fuzzily.
	OpenBoard string
	// Now defaults to time.Now; tests fix it.
	Now func() time.Time
}

type screen int

const (
	scrConnecting screen = iota
	scrSetup
	scrList
	scrDetail
	scrPicker
	scrPrompt
	scrEditor
	scrClose
	scrTime
)

// Model is the root Bubble Tea model.
type Model struct {
	d        Deps
	width    int
	height   int
	styles   theme.Styles
	keys     keys.KeyMap
	help     help.Model
	showHelp bool

	screen   screen
	previous screen // screen to return to from picker/prompt
	svc      Service
	me       model.Member

	setup  *setupForm
	list   listModel
	detail detailModel
	picker pickerModel
	prompt promptModel
	editor editorModel
	closer closeModel
	// closeDrafts keeps unsent close-form values per ticket ID.
	closeDrafts map[int]*closeValues
	timeEntry   timeEntryModel
	// timeDrafts keeps unsent time entry values per ticket ID.
	timeDrafts map[int]*timeValues
	filters    []state.Filter
	// prefs mirrors the saved preferences; savePrefs writes it.
	prefs state.Prefs

	flash    string
	flashErr bool
}

// New returns the root model. It starts on setup when d.NeedsSetup, otherwise
// it connects with d.Config and d.PrivateKey.
func New(d Deps) *Model {
	if d.Now == nil {
		d.Now = time.Now
	}
	m := &Model{
		d:           d,
		width:       80,
		height:      24,
		keys:        keys.Default(),
		help:        help.New(),
		list:        newListModel(state.View{Kind: state.ViewMine}),
		detail:      newDetailModel(),
		closeDrafts: map[int]*closeValues{},
		timeDrafts:  map[int]*timeValues{},
	}
	m.prefs = d.Prefs
	m.prefs.BoardStatuses = maps.Clone(d.Prefs.BoardStatuses)
	m.detail.newestFirst = d.Prefs.NotesNewestFirst
	m.applyTheme(true)
	if d.NeedsSetup {
		m.screen = scrSetup
		m.setup = newSetupForm(d.Config, d.PrivateKey, d.SetupError, m.styles)
	} else {
		m.screen = scrConnecting
	}
	return m
}

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd {
	cmds := []tea.Cmd{tea.RequestBackgroundColor}
	if m.screen == scrSetup {
		cmds = append(cmds, m.setup.form.Init())
	} else {
		cmds = append(cmds, m.connect(m.d.Config, m.d.PrivateKey, false))
	}
	return tea.Batch(cmds...)
}

// --- messages ---

type connectedMsg struct {
	svc Service
	// fromSetup means credentials came from the setup form and still need
	// saving.
	fromSetup bool
}

type connectFailedMsg struct {
	err        error
	cfg        config.Config
	privateKey string
}

type flashMsg struct {
	text string
	err  bool
}

type filtersLoadedMsg struct {
	filters []state.Filter
	err     error
}

// request wraps fn in a command with a per-request timeout.
func (m *Model) request(fn func(ctx context.Context) tea.Msg) tea.Cmd {
	parent := m.d.Ctx
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(parent, requestTimeout)
		defer cancel()
		return fn(ctx)
	}
}

func (m *Model) connect(cfg config.Config, privateKey string, fromSetup bool) tea.Cmd {
	connect, save := m.d.Connect, m.d.SaveCredentials
	return m.request(func(ctx context.Context) tea.Msg {
		svc, err := connect(ctx, cfg, privateKey)
		if err != nil {
			return connectFailedMsg{err: err, cfg: cfg, privateKey: privateKey}
		}
		if fromSetup {
			if err := save(cfg, privateKey); err != nil {
				return connectFailedMsg{err: err, cfg: cfg, privateKey: privateKey}
			}
		}
		return connectedMsg{svc: svc, fromSetup: fromSetup}
	})
}

func (m *Model) loadFilters() tea.Cmd {
	fs := m.d.Filters
	return func() tea.Msg {
		filters, err := fs.Load()
		return filtersLoadedMsg{filters: filters, err: err}
	}
}

// savePrefs writes the current preferences in the background.
func (m *Model) savePrefs() tea.Cmd {
	m.prefs.NotesNewestFirst = m.detail.newestFirst
	p := m.prefs
	p.BoardStatuses = maps.Clone(m.prefs.BoardStatuses) // the command runs concurrently
	p.HiddenBoards = slices.Clone(m.prefs.HiddenBoards)
	store := m.d.PrefsStore
	return func() tea.Msg {
		if err := store.Save(p); err != nil {
			return flashMsg{text: "Save preferences: " + err.Error(), err: true}
		}
		return nil
	}
}

// toggleHiddenBoard hides a board, or shows it again, and reports whether it
// is now hidden.
func (m *Model) toggleHiddenBoard(boardID int) bool {
	if i := slices.Index(m.prefs.HiddenBoards, boardID); i >= 0 {
		m.prefs.HiddenBoards = slices.Delete(slices.Clone(m.prefs.HiddenBoards), i, i+1)
		return false
	}
	m.prefs.HiddenBoards = append(slices.Clone(m.prefs.HiddenBoards), boardID)
	return true
}

// rememberBoardStatuses records the status selection for a board. An empty
// selection (all open statuses) is stored as an empty list so the board stays
// remembered.
func (m *Model) rememberBoardStatuses(boardID int, statusIDs []int) {
	if m.prefs.BoardStatuses == nil {
		m.prefs.BoardStatuses = map[int][]int{}
	}
	m.prefs.BoardStatuses[boardID] = append([]int{}, statusIDs...)
}

func (m *Model) applyTheme(isDark bool) {
	m.styles = theme.New(isDark)
	m.help.Styles = m.styles.Help
	m.list.table.SetStyles(m.styles.Table)
	m.picker.table.SetStyles(m.styles.Table)
}

func (m *Model) setFlash(text string, isErr bool) {
	m.flash, m.flashErr = text, isErr
}

// Update implements tea.Model.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		m.layout()
		if m.setup != nil {
			return m, m.setup.update(msg)
		}
		if m.screen == scrTime {
			return m, m.fitTimeForm()
		}
		return m, nil

	case tea.BackgroundColorMsg:
		m.applyTheme(msg.IsDark())
		if m.setup != nil {
			m.setup.setTheme(m.styles)
		}
		return m, nil

	case connectedMsg:
		m.svc = msg.svc
		m.me = msg.svc.Me()
		m.setup = nil
		m.screen = scrList
		if msg.fromSetup {
			m.setFlash("Connected and saved credentials", false)
		}
		m.layout()
		cmds := []tea.Cmd{m.loadFilters(), m.loadList()}
		// Startup targets open once; the list loads behind them, so esc
		// returns to My tickets.
		if id := m.d.OpenTicket; id > 0 {
			m.d.OpenTicket = 0
			cmds = append(cmds, m.openDetail(id))
		} else if name := m.d.OpenBoard; name != "" {
			m.d.OpenBoard = ""
			cmds = append(cmds, m.loadBoardPicker(`Boards matching "`+name+`"`, name))
		}
		return m, tea.Batch(cmds...)

	case connectFailedMsg:
		m.screen = scrSetup
		m.setup = newSetupForm(msg.cfg, msg.privateKey, msg.err.Error(), m.styles)
		m.layout()
		return m, m.setup.form.Init()

	case filtersLoadedMsg:
		m.filters = msg.filters
		if msg.err != nil {
			m.setFlash("Saved filters unavailable: "+msg.err.Error(), true)
		}
		return m, nil

	case flashMsg:
		m.setFlash(msg.text, msg.err)
		return m, nil

	case ticketsMsg:
		m.list.receive(msg)
		return m, nil

	case detailMsg:
		m.detail.receive(msg)
		m.detail.render(m.styles, m.width)
		return m, nil

	case boardsMsg:
		if msg.query != "" && m.screen == scrPicker && m.picker.kind == pickBoard {
			return m, m.resolveBoard(msg)
		}
		m.picker.receiveBoards(msg)
		return m, nil

	case closeStatusesMsg:
		return m, m.receiveCloseStatuses(msg)

	case closeDoneMsg:
		return m, m.receiveCloseDone(msg)

	case timeSetupMsg:
		return m, m.receiveTimeSetup(msg)

	case timeDoneMsg:
		return m, m.receiveTimeDone(msg)

	case editorDataMsg:
		return m, m.receiveEditorData(msg)

	case editorStatusesMsg:
		return m, m.receiveEditorStatuses(msg)

	case statusesMsg:
		saved, remembered := m.prefs.BoardStatuses[msg.boardID]
		if m.picker.receiveStatuses(msg, saved, remembered, m.list.view) {
			if v, ok := m.picker.statusView(); ok {
				return m, m.showView(v)
			}
		}
		return m, nil

	case tea.KeyPressMsg:
		if key.Matches(msg, m.keys.ForceQuit) {
			return m, tea.Quit
		}
		if m.screen != scrSetup && m.screen != scrPrompt && m.screen != scrEditor && m.screen != scrClose && m.screen != scrTime {
			m.flash = ""
			if key.Matches(msg, m.keys.Help) {
				m.showHelp = !m.showHelp
				m.layout()
				return m, nil
			}
		}
	}

	switch m.screen {
	case scrSetup:
		return m.updateSetup(msg)
	case scrList:
		return m.updateList(msg)
	case scrDetail:
		return m.updateDetail(msg)
	case scrPicker:
		return m.updatePicker(msg)
	case scrPrompt:
		return m.updatePrompt(msg)
	case scrEditor:
		return m.updateEditor(msg)
	case scrClose:
		return m.updateClose(msg)
	case scrTime:
		return m.updateTimeEntry(msg)
	}
	return m, nil
}

// layout sizes components to the window.
func (m *Model) layout() {
	bodyH := max(m.bodyHeight(), 3)
	m.list.resize(m.width, bodyH)
	m.picker.resize(m.width, bodyH)
	m.prompt.input.SetWidth(max(m.width-4, 10))
	m.detail.resize(m.width, bodyH)
	m.detail.render(m.styles, m.width)
	if m.setup != nil {
		m.setup.resize(m.width)
	}
}

// bodyHeight is the window minus header (2 lines) and footer (rule, flash,
// help).
func (m *Model) bodyHeight() int {
	return m.height - 2 - lipgloss.Height(m.footer())
}

func (m *Model) currentHelp() keys.Help {
	switch m.screen {
	case scrDetail:
		return m.keys.DetailHelp()
	case scrPicker:
		switch m.picker.kind {
		case pickStatus:
			return m.keys.StatusPickerHelp()
		case pickBoard:
			return m.keys.BoardPickerHelp(m.picker.searching)
		}
		return m.keys.PickerHelp()
	case scrPrompt:
		return m.keys.PromptHelp()
	default:
		return m.keys.ListHelp(m.list.view.Kind == state.ViewBoard)
	}
}

func (m *Model) footer() string {
	var b strings.Builder
	b.WriteString(m.styles.Muted.Render(strings.Repeat("─", max(m.width, 0))))
	b.WriteString("\n")
	if m.flash != "" {
		style := m.styles.Success
		if m.flashErr {
			style = m.styles.Error
		}
		b.WriteString(style.Render(truncate(m.flash, m.width)))
		b.WriteString("\n")
	}
	m.help.ShowAll = m.showHelp
	m.help.SetWidth(m.width)
	b.WriteString(m.help.View(m.currentHelp()))
	return b.String()
}

func (m *Model) header() string {
	title := m.styles.Title.Render("PSATUI")
	var sub string
	switch m.screen {
	case scrSetup, scrConnecting:
		sub = "setup"
	case scrEditor:
		sub = "filter editor"
	case scrClose:
		sub = "Close ticket #" + itoa(m.closer.ticket.ID)
	case scrTime:
		sub = "Time entry #" + itoa(m.timeEntry.ticket.ID)
	case scrDetail:
		sub = "Ticket #" + itoa(m.detail.id)
	default:
		sub = m.list.view.Title()
	}
	right := ""
	if m.me.Identifier != "" {
		right = m.styles.Muted.Render(m.me.Name() + " (" + m.me.Identifier + ")")
	}
	left := title + m.styles.Subtitle.Render(" · "+sub)
	gap := max(m.width-lipgloss.Width(left)-lipgloss.Width(right), 1)
	return left + strings.Repeat(" ", gap) + right
}

// View implements tea.Model.
func (m *Model) View() tea.View {
	var body string
	switch m.screen {
	case scrConnecting:
		body = m.styles.Muted.Render("Connecting to " + m.d.Config.Site + " as " + m.d.Config.CompanyID + "…")
	case scrSetup:
		body = m.setup.view()
	case scrList:
		body = m.list.render(m.styles)
	case scrDetail:
		body = m.detail.view(m.styles)
	case scrPicker:
		body = m.picker.view(m.styles)
	case scrPrompt:
		body = m.prompt.view(m.styles)
	case scrEditor:
		body = m.editor.view(m.styles)
	case scrClose:
		body = m.closer.view(m.styles)
	case scrTime:
		body = m.timeEntry.view(m.styles)
	}

	var content string
	if m.screen == scrSetup || m.screen == scrEditor || m.screen == scrClose || m.screen == scrTime {
		// huh renders its own help.
		content = m.header() + "\n\n" + body
	} else {
		bodyH := max(m.bodyHeight(), 0)
		body = lipgloss.NewStyle().Height(bodyH).MaxHeight(bodyH).Render(body)
		content = m.header() + "\n\n" + body + "\n" + m.footer()
	}

	v := tea.NewView(content)
	v.AltScreen = true
	v.WindowTitle = "PSATUI"
	return v
}

func truncate(s string, width int) string {
	if width <= 1 || lipgloss.Width(s) <= width {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && lipgloss.Width(string(r))+1 > width {
		r = r[:len(r)-1]
	}
	return string(r) + "…"
}
