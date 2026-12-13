package tui

import (
	"context"
	"slices"
	"strings"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/byitkc/psatui/internal/psa/model"
	"github.com/byitkc/psatui/internal/state"
	"github.com/byitkc/psatui/internal/tui/theme"
)

type pickerKind int

const (
	pickBoard pickerKind = iota
	pickFilter
	pickStatus
)

// pickerModel is a one-column list of boards, saved filters, or (multi-select)
// a board's open statuses.
type pickerModel struct {
	kind    pickerKind
	title   string
	views   []state.View
	names   []string
	table   table.Model
	loading bool
	err     error

	// pickBoard only: every board offered, the live search over them, and
	// the hidden boards, left out unless showHidden.
	boards     []model.Named
	search     textinput.Model
	searching  bool
	hidden     []int
	showHidden bool

	// pickStatus only: the board being opened and the selection. auto applies
	// a remembered selection without showing the picker.
	board    state.View
	statuses []model.BoardStatus
	selected []bool
	auto     bool
}

type boardsMsg struct {
	boards []model.Named
	err    error
	// query is set when the boards were loaded to resolve psatui --board.
	query string
}

type statusesMsg struct {
	boardID  int
	statuses []model.BoardStatus
	err      error
}

func (p *pickerModel) resize(width, height int) {
	if p.searching {
		height = max(height-2, 1) // search line and a blank line
	}
	p.table.SetColumns([]table.Column{{Title: p.title, Width: max(width-4, 10)}})
	p.table.SetWidth(width)
	p.table.SetHeight(height)
	p.search.SetWidth(max(width-4, 10))
}

// showBoards lists boards as picker rows, marking hidden ones.
func (p *pickerModel) showBoards(boards []model.Named) {
	names := make([]string, len(boards))
	views := make([]state.View, len(boards))
	for i, b := range boards {
		names[i] = b.Name
		if slices.Contains(p.hidden, b.ID) {
			names[i] += "  (hidden)"
		}
		views[i] = state.View{Kind: state.ViewBoard, BoardID: b.ID, BoardName: b.Name}
	}
	p.setItems(names, views)
}

// listedBoards are the boards offered: all of them with showHidden, else the
// ones not hidden.
func (p *pickerModel) listedBoards() []model.Named {
	if p.showHidden {
		return p.boards
	}
	return visibleBoards(p.boards, p.hidden)
}

// visibleBoards returns boards without the hidden ones.
func visibleBoards(boards []model.Named, hidden []int) []model.Named {
	if len(hidden) == 0 {
		return boards
	}
	out := make([]model.Named, 0, len(boards))
	for _, b := range boards {
		if !slices.Contains(hidden, b.ID) {
			out = append(out, b)
		}
	}
	return out
}

// filterBoards shows the listed boards matching the search, or all listed
// boards when the search is empty.
func (p *pickerModel) filterBoards() {
	if strings.TrimSpace(p.search.Value()) == "" {
		p.showBoards(p.listedBoards())
		return
	}
	p.showBoards(searchBoards(p.search.Value(), p.listedBoards()))
}

func (p *pickerModel) setItems(names []string, views []state.View) {
	p.names, p.views = names, views
	rows := make([]table.Row, len(names))
	for i, n := range names {
		rows[i] = table.Row{n}
	}
	p.table.SetRows(rows)
	p.table.SetCursor(0)
}

func (p *pickerModel) receiveBoards(msg boardsMsg) {
	if p.kind != pickBoard {
		return
	}
	p.loading = false
	p.err = msg.err
	if msg.err != nil {
		return
	}
	p.boards = msg.boards
	p.filterBoards()
}

// receiveStatuses fills the status picker and reports whether the selection
// should be applied without showing it.
//
// The selection comes from, in order: the board's remembered statuses (saved;
// empty means all), the current view when it shows the same board, else every
// open status. Remembered statuses that no longer exist are ignored; if none
// remain, every open status is selected and the picker is shown.
func (p *pickerModel) receiveStatuses(msg statusesMsg, saved []int, remembered bool, current state.View) bool {
	if p.kind != pickStatus || msg.boardID != p.board.BoardID {
		return false
	}
	p.loading = false
	p.err = msg.err
	if msg.err != nil {
		return false
	}
	p.statuses = msg.statuses
	p.selected = make([]bool, len(msg.statuses))
	want := saved
	if !remembered && current.Kind == state.ViewBoard && current.BoardID == p.board.BoardID {
		want = current.StatusIDs
	}
	all := len(want) == 0
	anySelected := false
	for i, st := range msg.statuses {
		p.selected[i] = all || slices.Contains(want, st.ID)
		anySelected = anySelected || p.selected[i]
	}
	stale := !anySelected
	if stale {
		for i := range p.selected {
			p.selected[i] = true
		}
	}
	p.refreshStatusRows()
	p.table.SetCursor(0)
	return p.auto && remembered && !stale
}

func (p *pickerModel) refreshStatusRows() {
	rows := make([]table.Row, len(p.statuses))
	for i, st := range p.statuses {
		box := "[ ] "
		if p.selected[i] {
			box = "[x] "
		}
		rows[i] = table.Row{box + st.Name}
	}
	p.table.SetRows(rows)
}

// statusView is the board view for the current selection. Selecting every
// open status stores no status filter, so new statuses are included later.
func (p *pickerModel) statusView() (state.View, bool) {
	v := p.board
	v.StatusIDs, v.StatusNames = nil, nil
	n := 0
	for i, st := range p.statuses {
		if p.selected[i] {
			n++
			v.StatusIDs = append(v.StatusIDs, st.ID)
			v.StatusNames = append(v.StatusNames, st.Name)
		}
	}
	if n == 0 {
		return v, false
	}
	if n == len(p.statuses) {
		v.StatusIDs, v.StatusNames = nil, nil
	}
	return v, true
}

func (p *pickerModel) view(st theme.Styles) string {
	what := "boards"
	if p.kind == pickStatus {
		what = "statuses for " + p.board.BoardName
	}
	switch {
	case p.loading:
		return st.Muted.Render("Loading " + what + "…")
	case p.err != nil:
		return st.Error.Render("Could not load " + what + ": " + p.err.Error())
	case len(p.names) == 0 && p.kind == pickFilter:
		return st.Muted.Render("No saved filters. Press s on a ticket list to save one.")
	case p.kind == pickStatus && len(p.statuses) == 0:
		return st.Muted.Render("No open statuses on " + p.board.BoardName + ".")
	}
	var search string
	if p.searching {
		search = p.search.View() + "\n\n"
	}
	if len(p.names) == 0 && p.kind == pickBoard {
		if p.searching && strings.TrimSpace(p.search.Value()) != "" {
			return search + st.Muted.Render(`No boards match "`+strings.TrimSpace(p.search.Value())+`".`)
		}
		if len(p.boards) > 0 {
			return search + st.Muted.Render("Every board is hidden. Press H to show hidden boards.")
		}
		return search + st.Muted.Render("No boards.")
	}
	return search + p.table.View()
}

func (m *Model) newPicker(kind pickerKind, title string) {
	t := table.New(table.WithFocused(true), table.WithKeyMap(tableKeys()))
	t.SetStyles(m.styles.Table)
	m.picker = pickerModel{kind: kind, title: title, table: t}
	if m.screen != scrPicker { // board -> status picker returns to the list
		m.previous = m.screen
	}
	m.screen = scrPicker
	m.layout()
}

// openBoard shows a board's tickets with its remembered statuses, or asks for
// statuses the first time.
func (m *Model) openBoard(board state.View) tea.Cmd {
	return m.openStatusPicker(board, true)
}

// openStatusPicker loads the board's open statuses. With auto, a remembered
// selection is applied directly instead of showing the picker.
func (m *Model) openStatusPicker(board state.View, auto bool) tea.Cmd {
	board.StatusIDs, board.StatusNames, board.Closed = nil, nil, false
	m.newPicker(pickStatus, "Open statuses on "+board.BoardName)
	m.picker.board = board
	m.picker.auto = auto
	m.picker.loading = true
	svc := m.svc
	return m.request(func(ctx context.Context) tea.Msg {
		sts, err := svc.OpenBoardStatuses(ctx, board.BoardID)
		return statusesMsg{boardID: board.BoardID, statuses: sts, err: err}
	})
}

func (m *Model) openBoardPicker() tea.Cmd {
	return m.loadBoardPicker("Boards", "")
}

// loadBoardPicker shows the board picker and loads boards. A non-empty query
// resolves a board name (psatui --board) when they arrive.
func (m *Model) loadBoardPicker(title, query string) tea.Cmd {
	m.newPicker(pickBoard, title)
	m.picker.hidden = slices.Clone(m.prefs.HiddenBoards)
	m.picker.loading = true
	svc := m.svc
	return m.request(func(ctx context.Context) tea.Msg {
		bs, err := svc.Boards(ctx)
		return boardsMsg{boards: bs, err: err, query: query}
	})
}

// resolveBoard opens the board named msg.query: an exact or single fuzzy match
// opens directly, several matches are offered in the picker, and no match
// shows every board.
func (m *Model) resolveBoard(msg boardsMsg) tea.Cmd {
	if msg.err != nil {
		m.picker.receiveBoards(msg)
		return nil
	}
	// Visible boards first; a hidden board is only offered when nothing
	// visible matches.
	matches := matchBoards(msg.query, visibleBoards(msg.boards, m.picker.hidden))
	if len(matches) == 0 {
		matches = matchBoards(msg.query, msg.boards)
		m.picker.showHidden = len(matches) > 0
	}
	switch len(matches) {
	case 1:
		b := matches[0]
		return m.openBoard(state.View{Kind: state.ViewBoard, BoardID: b.ID, BoardName: b.Name})
	case 0:
		m.setFlash(`No board matches "`+msg.query+`"`, true)
		m.picker.title = "Boards"
		m.picker.receiveBoards(boardsMsg{boards: msg.boards})
	default:
		m.picker.receiveBoards(boardsMsg{boards: matches})
	}
	m.layout()
	return nil
}

func (m *Model) openFilterPicker() {
	m.newPicker(pickFilter, "Saved filters")
	m.refreshFilterItems()
}

func (m *Model) refreshFilterItems() {
	names := make([]string, len(m.filters))
	views := make([]state.View, len(m.filters))
	for i, f := range m.filters {
		star := "  "
		if f.Starred {
			star = "★ "
		}
		names[i] = star + f.Name + "  (" + f.View.Title() + ")"
		views[i] = f.View
	}
	m.picker.setItems(names, views)
}

func (m *Model) saveFilters() tea.Cmd {
	fs, store := m.filters, m.d.Filters
	return func() tea.Msg {
		if err := store.Save(fs); err != nil {
			return flashMsg{text: "Save filters: " + err.Error(), err: true}
		}
		return nil
	}
}

func (m *Model) updatePicker(msg tea.Msg) (tea.Model, tea.Cmd) {
	if m.picker.searching {
		return m.updateBoardSearch(msg)
	}
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case m.picker.kind == pickBoard && !m.picker.loading && m.picker.err == nil && key.Matches(k, m.keys.Search):
			return m, m.startBoardSearch()
		case m.picker.kind == pickBoard && !m.picker.loading && m.picker.err == nil && key.Matches(k, m.keys.HideBoard):
			return m, m.hideBoardAtCursor()
		case m.picker.kind == pickBoard && !m.picker.loading && m.picker.err == nil && key.Matches(k, m.keys.ShowHidden):
			p := &m.picker
			p.showHidden = !p.showHidden
			p.filterBoards()
			if p.showHidden {
				m.setFlash("Showing hidden boards (h unhides one)", false)
			} else {
				m.setFlash("Hidden boards are not shown", false)
			}
			return m, nil
		case key.Matches(k, m.keys.Back):
			m.screen = m.previous
			return m, nil
		case m.picker.kind == pickStatus:
			return m.updateStatusPicker(k)
		case key.Matches(k, m.keys.Select):
			i := m.picker.table.Cursor()
			if i < 0 || i >= len(m.picker.views) {
				return m, nil
			}
			if m.picker.kind == pickBoard {
				return m, m.openBoard(m.picker.views[i])
			}
			return m, m.showView(m.picker.views[i])
		case m.picker.kind == pickFilter && key.Matches(k, m.keys.EditFilter):
			i := m.picker.table.Cursor()
			if i < 0 || i >= len(m.filters) {
				return m, nil
			}
			f := m.filters[i]
			if f.Kind == state.ViewSearch {
				m.setFlash("Search filters can't be edited; search again and save with s", true)
				return m, nil
			}
			return m, m.openEditor(f.View, f.Name)
		case m.picker.kind == pickFilter && key.Matches(k, m.keys.StarFilter):
			i := m.picker.table.Cursor()
			if i < 0 || i >= len(m.filters) {
				return m, nil
			}
			name, starred := m.filters[i].Name, !m.filters[i].Starred
			m.filters = state.ToggleStar(m.filters, name)
			m.refreshFilterItems()
			// Keep the cursor on the filter that moved.
			m.picker.table.SetCursor(slices.IndexFunc(m.filters, func(f state.Filter) bool { return f.Name == name }))
			if starred {
				m.setFlash("Starred "+name, false)
			} else {
				m.setFlash("Unstarred "+name, false)
			}
			return m, m.saveFilters()
		case m.picker.kind == pickFilter && key.Matches(k, m.keys.DeleteFilter):
			i := m.picker.table.Cursor()
			if i < 0 || i >= len(m.filters) {
				return m, nil
			}
			name := m.filters[i].Name
			m.filters = state.Remove(m.filters, name)
			m.refreshFilterItems()
			m.setFlash("Deleted filter "+name, false)
			return m, m.saveFilters()
		}
	}
	var cmd tea.Cmd
	m.picker.table, cmd = m.picker.table.Update(msg)
	return m, cmd
}

// hideBoardAtCursor hides the highlighted board, or unhides it, and saves the
// change. The cursor stays at the same row.
func (m *Model) hideBoardAtCursor() tea.Cmd {
	p := &m.picker
	i := p.table.Cursor()
	if i < 0 || i >= len(p.views) {
		return nil
	}
	b := p.views[i]
	hidden := m.toggleHiddenBoard(b.BoardID)
	p.hidden = slices.Clone(m.prefs.HiddenBoards)
	p.filterBoards()
	p.table.SetCursor(min(i, len(p.views)-1))
	if hidden {
		m.setFlash("Hid "+b.BoardName+" (H shows hidden boards)", false)
	} else {
		m.setFlash("Unhid "+b.BoardName, false)
	}
	return m.savePrefs()
}

func (m *Model) startBoardSearch() tea.Cmd {
	in := textinput.New()
	in.SetStyles(textinput.DefaultStyles(m.styles.IsDark))
	in.Prompt = "/ "
	in.Placeholder = "board name"
	m.picker.search = in
	m.picker.searching = true
	m.layout()
	return m.picker.search.Focus()
}

// updateBoardSearch handles keys while searching boards: typing narrows the
// list, ↑/↓ move, enter opens the highlighted board, esc clears the search.
func (m *Model) updateBoardSearch(msg tea.Msg) (tea.Model, tea.Cmd) {
	p := &m.picker
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch k.String() {
		case "esc":
			p.searching = false
			p.search.SetValue("")
			p.filterBoards()
			m.layout()
			return m, nil
		case "enter":
			i := p.table.Cursor()
			if i < 0 || i >= len(p.views) {
				return m, nil
			}
			return m, m.openBoard(p.views[i])
		case "up", "down", "pgup", "pgdown":
			var cmd tea.Cmd
			p.table, cmd = p.table.Update(msg)
			return m, cmd
		}
	}
	before := p.search.Value()
	var cmd tea.Cmd
	p.search, cmd = p.search.Update(msg)
	if p.search.Value() != before {
		p.filterBoards()
	}
	return m, cmd
}

func (m *Model) updateStatusPicker(k tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	p := &m.picker
	if p.loading || p.err != nil || len(p.statuses) == 0 {
		return m, nil
	}
	switch {
	case key.Matches(k, m.keys.Toggle):
		i := p.table.Cursor()
		p.selected[i] = !p.selected[i]
		p.refreshStatusRows()
		return m, nil
	case key.Matches(k, m.keys.ToggleAll):
		all := !slices.Contains(p.selected, false)
		for i := range p.selected {
			p.selected[i] = !all
		}
		p.refreshStatusRows()
		return m, nil
	case key.Matches(k, m.keys.Select):
		v, ok := p.statusView()
		if !ok {
			m.setFlash("Select at least one status", true)
			return m, nil
		}
		m.rememberBoardStatuses(v.BoardID, v.StatusIDs)
		return m, tea.Batch(m.showView(v), m.savePrefs())
	}
	var cmd tea.Cmd
	p.table, cmd = p.table.Update(k)
	return m, cmd
}
