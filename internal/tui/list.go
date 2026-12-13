package tui

import (
	"context"
	"strconv"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"

	"github.com/byitkc/psatui/internal/psa/model"
	"github.com/byitkc/psatui/internal/state"
	"github.com/byitkc/psatui/internal/tui/theme"
)

// listModel is the ticket list for one View.
type listModel struct {
	view    state.View
	table   table.Model
	tickets []model.Ticket
	loading bool
	err     error
	seq     int // matches responses to the latest request
}

type ticketsMsg struct {
	seq     int
	tickets []model.Ticket
	err     error
}

// tableKeys drops the default table bindings that collide with app keys
// (b, f, d, u, space).
func tableKeys() table.KeyMap {
	km := table.DefaultKeyMap()
	km.PageUp = key.NewBinding(key.WithKeys("pgup"))
	km.PageDown = key.NewBinding(key.WithKeys("pgdown"))
	km.HalfPageUp = key.NewBinding(key.WithKeys("ctrl+u"))
	km.HalfPageDown = key.NewBinding(key.WithKeys("ctrl+d"))
	return km
}

func newListModel(v state.View) listModel {
	t := table.New(table.WithFocused(true), table.WithKeyMap(tableKeys()))
	return listModel{view: v, table: t}
}

func itoa(n int) string { return strconv.Itoa(n) }

// columns sizes the table to width; Summary takes the remaining space.
func ticketColumns(width int) []table.Column {
	cols := []table.Column{
		{Title: "#", Width: 7},
		{Title: "Company", Width: 22},
		{Title: "Summary", Width: 0},
		{Title: "Status", Width: 16},
		{Title: "Priority", Width: 14},
		{Title: "Owner", Width: 10},
	}
	fixed := 0
	for _, c := range cols {
		fixed += c.Width + 2 // cell padding
	}
	cols[2].Width = max(width-fixed-2, 20)
	return cols
}

func ticketRow(t model.Ticket) table.Row {
	owner := ""
	if t.Owner != nil {
		owner = t.Owner.Label()
	}
	return table.Row{itoa(t.ID), t.Company.Label(), t.Summary, t.Status.Label(), t.Priority.Label(), owner}
}

func (l *listModel) resize(width, height int) {
	l.table.SetColumns(ticketColumns(width))
	l.table.SetWidth(width)
	l.table.SetHeight(height)
}

func (l *listModel) receive(msg ticketsMsg) {
	if msg.seq != l.seq {
		return // superseded by a newer request
	}
	l.loading = false
	l.err = msg.err
	if msg.err != nil {
		return
	}
	l.tickets = msg.tickets
	rows := make([]table.Row, len(msg.tickets))
	for i, t := range msg.tickets {
		rows[i] = ticketRow(t)
	}
	l.table.SetRows(rows)
	l.table.SetCursor(0)
}

func (l *listModel) selected() (model.Ticket, bool) {
	i := l.table.Cursor()
	if i < 0 || i >= len(l.tickets) {
		return model.Ticket{}, false
	}
	return l.tickets[i], true
}

func (l *listModel) render(st theme.Styles) string {
	switch {
	case l.loading && len(l.tickets) == 0:
		return st.Muted.Render("Loading " + l.view.Title() + "…")
	case l.err != nil:
		return st.Error.Render("Could not load tickets: "+l.err.Error()) + "\n" + st.Muted.Render("Press r to retry.")
	case len(l.tickets) == 0:
		return st.Muted.Render("No tickets in " + l.view.Title() + ".")
	}
	out := l.table.View()
	if l.loading {
		out = st.Muted.Render("Refreshing…") + "\n" + out
	}
	return out
}

// showView switches the list to v and loads it.
func (m *Model) showView(v state.View) tea.Cmd {
	m.list.view = v
	m.list.tickets = nil
	m.list.table.SetRows(nil)
	m.screen = scrList
	return m.loadList()
}

func (m *Model) loadList() tea.Cmd {
	m.list.seq++
	m.list.loading = true
	m.list.err = nil
	seq, v, svc := m.list.seq, m.list.view, m.svc
	return m.request(func(ctx context.Context) tea.Msg {
		var (
			ts  []model.Ticket
			err error
		)
		switch v.Kind {
		case state.ViewBoard:
			ts, err = svc.BoardTickets(ctx, v.BoardID, v.StatusIDs, v.Closed)
		case state.ViewSearch:
			ts, err = svc.SearchTickets(ctx, v.Query)
		case state.ViewCustom:
			ts, err = svc.CustomTickets(ctx, ticketFilter(v))
		default:
			ts, err = svc.MyTickets(ctx)
		}
		return ticketsMsg{seq: seq, tickets: ts, err: err}
	})
}

func (m *Model) updateList(msg tea.Msg) (tea.Model, tea.Cmd) {
	k, ok := msg.(tea.KeyPressMsg)
	if !ok {
		return m, nil
	}
	switch {
	case key.Matches(k, m.keys.Quit):
		return m, tea.Quit
	case key.Matches(k, m.keys.Refresh):
		return m, m.loadList()
	case key.Matches(k, m.keys.Mine):
		return m, m.showView(state.View{Kind: state.ViewMine})
	case key.Matches(k, m.keys.Boards):
		return m, m.openBoardPicker()
	case key.Matches(k, m.keys.Filters):
		m.openFilterPicker()
		return m, nil
	case key.Matches(k, m.keys.Search):
		return m, m.openPrompt(promptSearch, "")
	case key.Matches(k, m.keys.OpenTicket):
		return m, m.openPrompt(promptOpenTicket, "")
	case key.Matches(k, m.keys.NewFilter):
		return m, m.openEditor(m.list.view, "")
	case key.Matches(k, m.keys.EditStatuses):
		switch {
		case m.list.view.Kind != state.ViewBoard:
			m.setFlash("Statuses can be changed on a board view (press b)", true)
			return m, nil
		case m.list.view.Closed:
			m.setFlash("Status selection applies to open tickets (press c)", true)
			return m, nil
		}
		return m, m.openStatusPicker(m.list.view, false)
	case key.Matches(k, m.keys.ToggleClosed):
		if m.list.view.Kind != state.ViewBoard {
			m.setFlash("Open/closed applies to a board view (press b)", true)
			return m, nil
		}
		v := m.list.view
		v.Closed = !v.Closed
		return m, m.showView(v)
	case key.Matches(k, m.keys.SaveFilter):
		return m, m.openPrompt(promptSaveFilter, m.list.view.Title())
	case key.Matches(k, m.keys.ClearCache):
		return m, m.clearCache()
	case key.Matches(k, m.keys.Select):
		if t, ok := m.list.selected(); ok {
			return m, m.openDetail(t.ID)
		}
		return m, nil
	case key.Matches(k, m.keys.Open):
		if t, ok := m.list.selected(); ok {
			return m, m.openInBrowser(t.ID)
		}
		return m, nil
	case key.Matches(k, m.keys.Copy):
		if t, ok := m.list.selected(); ok {
			return m, m.copyLink(t.ID)
		}
		return m, nil
	}
	var cmd tea.Cmd
	m.list.table, cmd = m.list.table.Update(msg)
	return m, cmd
}

// --- actions shared by list and detail ---

func (m *Model) openInBrowser(id int) tea.Cmd {
	url, open := m.svc.TicketURL(id), m.d.OpenURL
	return func() tea.Msg {
		if err := open(url); err != nil {
			return flashMsg{text: err.Error(), err: true}
		}
		return flashMsg{text: "Opened #" + itoa(id) + " in browser"}
	}
}

func (m *Model) copyLink(id int) tea.Cmd {
	m.setFlash("Copied link to #"+itoa(id)+" (terminal clipboard, OSC 52)", false)
	return tea.SetClipboard(m.svc.TicketURL(id))
}

func (m *Model) clearCache() tea.Cmd {
	svc := m.svc
	return func() tea.Msg {
		if err := svc.ClearCache(); err != nil {
			return flashMsg{text: "Clear cache: " + err.Error(), err: true}
		}
		return flashMsg{text: "Cache cleared"}
	}
}
