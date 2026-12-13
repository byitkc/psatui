package tui

import (
	"context"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/table"
	tea "charm.land/bubbletea/v2"

	"github.com/byitkc/psatui/internal/psa/model"
	"github.com/byitkc/psatui/internal/state"
	"github.com/byitkc/psatui/internal/tui/theme"
)

type pickerKind int

const (
	pickBoard pickerKind = iota
	pickFilter
)

// pickerModel is a one-column list of boards or saved filters.
type pickerModel struct {
	kind    pickerKind
	title   string
	views   []state.View
	names   []string
	table   table.Model
	loading bool
	err     error
}

type boardsMsg struct {
	boards []model.Named
	err    error
}

func (p *pickerModel) resize(width, height int) {
	p.table.SetColumns([]table.Column{{Title: p.title, Width: max(width-4, 10)}})
	p.table.SetWidth(width)
	p.table.SetHeight(height)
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
	names := make([]string, len(msg.boards))
	views := make([]state.View, len(msg.boards))
	for i, b := range msg.boards {
		names[i] = b.Name
		views[i] = state.View{Kind: state.ViewBoard, BoardID: b.ID, BoardName: b.Name}
	}
	p.setItems(names, views)
}

func (p *pickerModel) view(st theme.Styles) string {
	switch {
	case p.loading:
		return st.Muted.Render("Loading boards…")
	case p.err != nil:
		return st.Error.Render("Could not load boards: " + p.err.Error())
	case len(p.names) == 0 && p.kind == pickFilter:
		return st.Muted.Render("No saved filters. Press s on a ticket list to save one.")
	case len(p.names) == 0:
		return st.Muted.Render("No boards.")
	}
	return p.table.View()
}

func (m *Model) newPicker(kind pickerKind, title string) {
	t := table.New(table.WithFocused(true), table.WithKeyMap(tableKeys()))
	t.SetStyles(m.styles.Table)
	m.picker = pickerModel{kind: kind, title: title, table: t}
	m.previous = m.screen
	m.screen = scrPicker
	m.layout()
}

func (m *Model) openBoardPicker() tea.Cmd {
	m.newPicker(pickBoard, "Boards")
	m.picker.loading = true
	svc := m.svc
	return m.request(func(ctx context.Context) tea.Msg {
		bs, err := svc.Boards(ctx)
		return boardsMsg{boards: bs, err: err}
	})
}

func (m *Model) openFilterPicker() {
	m.newPicker(pickFilter, "Saved filters")
	m.refreshFilterItems()
}

func (m *Model) refreshFilterItems() {
	names := make([]string, len(m.filters))
	views := make([]state.View, len(m.filters))
	for i, f := range m.filters {
		names[i] = f.Name + "  (" + f.View.Title() + ")"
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
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case key.Matches(k, m.keys.Back):
			m.screen = m.previous
			return m, nil
		case key.Matches(k, m.keys.Select):
			i := m.picker.table.Cursor()
			if i < 0 || i >= len(m.picker.views) {
				return m, nil
			}
			return m, m.showView(m.picker.views[i])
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
