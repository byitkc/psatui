package tui

import (
	"context"
	"errors"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"

	"github.com/byitkc/psatui/internal/psa"
	"github.com/byitkc/psatui/internal/psa/model"
	"github.com/byitkc/psatui/internal/state"
	"github.com/byitkc/psatui/internal/tui/theme"
)

// editorValues backs the filter editor's fields; huh writes through pointers.
type editorValues struct {
	boardID     int
	priorityIDs []int
	owner       string // member identifier; "" is anyone
	company     string
	closed      bool
	statusIDs   []int
	name        string // saved filter's name; only edited for saved filters
}

// editorModel is the two-step filter editor: board, priorities, owner,
// company, and open/closed, then the chosen board's open statuses.
type editorModel struct {
	values  *editorValues
	form    *huh.Form
	step    int // 1: main fields, 2: statuses
	loading bool
	err     error
	// saveAs is the saved filter being edited; the result is saved under it.
	saveAs string

	boards     []model.Named
	priorities []model.Priority
	members    []model.Member
	statuses   []model.BoardStatus
}

type editorDataMsg struct {
	boards     []model.Named
	priorities []model.Priority
	members    []model.Member
	err        error
}

type editorStatusesMsg struct {
	boardID  int
	statuses []model.BoardStatus
	err      error
}

// filterFromView converts a view to the editor's fields. My tickets becomes
// "owner: me"; board views keep their board, statuses, and open/closed.
func filterFromView(v state.View, me model.Member) editorValues {
	switch v.Kind {
	case state.ViewMine:
		return editorValues{owner: me.Identifier}
	case state.ViewBoard:
		return editorValues{boardID: v.BoardID, statusIDs: slices.Clone(v.StatusIDs), closed: v.Closed}
	case state.ViewCustom:
		return editorValues{
			boardID:     v.BoardID,
			statusIDs:   slices.Clone(v.StatusIDs),
			priorityIDs: slices.Clone(v.PriorityIDs),
			owner:       v.OwnerIdentifier,
			company:     v.Company,
			closed:      v.Closed,
		}
	}
	return editorValues{}
}

// ticketFilter is the PSA filter for a custom view.
func ticketFilter(v state.View) psa.TicketFilter {
	return psa.TicketFilter{
		BoardID:         v.BoardID,
		StatusIDs:       v.StatusIDs,
		PriorityIDs:     v.PriorityIDs,
		OwnerIdentifier: v.OwnerIdentifier,
		Company:         v.Company,
		Closed:          v.Closed,
	}
}

// openEditor shows the filter editor prefilled from prefill. saveAs names the
// saved filter being edited ("" for a new, unsaved filter).
func (m *Model) openEditor(prefill state.View, saveAs string) tea.Cmd {
	values := filterFromView(prefill, m.me)
	values.name = saveAs
	m.editor = editorModel{values: &values, loading: true, saveAs: saveAs}
	if m.screen != scrEditor && m.screen != scrPicker {
		m.previous = m.screen
	}
	m.screen = scrEditor
	svc := m.svc
	return m.request(func(ctx context.Context) tea.Msg {
		bs, err := svc.Boards(ctx)
		if err != nil {
			return editorDataMsg{err: err}
		}
		ps, err := svc.Priorities(ctx)
		if err != nil {
			return editorDataMsg{err: err}
		}
		ms, err := svc.Members(ctx)
		return editorDataMsg{boards: bs, priorities: ps, members: ms, err: err}
	})
}

func (m *Model) editorTheme() huh.Theme {
	isDark := m.styles.IsDark
	return huh.ThemeFunc(func(bool) *huh.Styles { return huh.ThemeCharm(isDark) })
}

func (m *Model) finishEditorForm(form *huh.Form) tea.Cmd {
	m.editor.form = form.WithTheme(m.editorTheme()).WithWidth(min(m.width, 80)).WithShowHelp(true)
	m.editor.loading = false
	return m.editor.form.Init()
}

// mainForm builds step 1.
func (m *Model) mainForm() tea.Cmd {
	e, v := &m.editor, m.editor.values
	if v.boardID != 0 && !slices.ContainsFunc(e.boards, func(b model.Named) bool { return b.ID == v.boardID }) {
		v.boardID = 0 // board no longer active
	}

	boardOpts := []huh.Option[int]{huh.NewOption("Any board", 0)}
	for _, b := range e.boards {
		// Hidden boards are left out unless the filter already uses one.
		if b.ID == v.boardID || !slices.Contains(m.prefs.HiddenBoards, b.ID) {
			boardOpts = append(boardOpts, huh.NewOption(b.Name, b.ID))
		}
	}
	prioOpts := make([]huh.Option[int], len(e.priorities))
	for i, p := range e.priorities {
		prioOpts[i] = huh.NewOption(p.Name, p.ID).Selected(slices.Contains(v.priorityIDs, p.ID))
	}
	ownerOpts := []huh.Option[string]{huh.NewOption("Anyone", "")}
	if m.me.Identifier != "" {
		ownerOpts = append(ownerOpts, huh.NewOption("Me ("+m.me.Name()+")", m.me.Identifier))
	}
	for _, mem := range e.members {
		if mem.Identifier != m.me.Identifier {
			ownerOpts = append(ownerOpts, huh.NewOption(mem.Name()+" ("+mem.Identifier+")", mem.Identifier))
		}
	}

	var fields []huh.Field
	if e.saveAs != "" {
		fields = append(fields, huh.NewInput().Title("Name").Value(&v.name).Validate(m.validFilterName))
	}
	fields = append(fields, huh.NewSelect[int]().Title("Board").Description("/ to search").
		Options(boardOpts...).Height(8).Value(&v.boardID))
	if len(prioOpts) > 0 {
		fields = append(fields, huh.NewMultiSelect[int]().Title("Priority").
			Description("space to toggle; none selected means any").
			Options(prioOpts...).Height(8).Value(&v.priorityIDs))
	}
	fields = append(fields,
		huh.NewSelect[string]().Title("Owner").Description("/ to search").
			Options(ownerOpts...).Height(8).Value(&v.owner),
		huh.NewInput().Title("Company contains").Placeholder("any company").Value(&v.company),
		huh.NewSelect[bool]().Title("Tickets").
			Options(huh.NewOption("Open", false), huh.NewOption("Closed", true)).Value(&v.closed),
	)
	title := "New filter"
	if e.saveAs != "" {
		title = "Edit filter: " + e.saveAs
	}
	e.step = 1
	return m.finishEditorForm(huh.NewForm(huh.NewGroup(fields...).Title(title)))
}

// statusForm builds step 2 for the chosen board's open statuses.
func (m *Model) statusForm() tea.Cmd {
	e, v := &m.editor, m.editor.values
	known := slices.ContainsFunc(e.statuses, func(s model.BoardStatus) bool { return slices.Contains(v.statusIDs, s.ID) })
	opts := make([]huh.Option[int], len(e.statuses))
	for i, s := range e.statuses {
		opts[i] = huh.NewOption(s.Name, s.ID).Selected(!known || slices.Contains(v.statusIDs, s.ID))
	}
	e.step = 2
	return m.finishEditorForm(huh.NewForm(huh.NewGroup(
		huh.NewMultiSelect[int]().Title("Open statuses on " + m.boardName(v.boardID)).
			Description("space to toggle; none selected means all open statuses").
			Options(opts...).Height(statusSelectHeight(m.bodyHeight())).Value(&v.statusIDs),
	)))
}

// validFilterName rejects an empty name or one used by another saved filter.
func (m *Model) validFilterName(s string) error {
	s = strings.TrimSpace(s)
	if s == "" {
		return errors.New("enter a name")
	}
	if s != m.editor.saveAs && slices.ContainsFunc(m.filters, func(f state.Filter) bool { return f.Name == s }) {
		return errors.New("another filter is already named " + s)
	}
	return nil
}

// statusSelectHeight is 24 rows, shrunk to fit the window (title, description
// and help take 4 rows) but never below 6.
func statusSelectHeight(bodyH int) int {
	return max(min(24, bodyH-4), 6)
}

func (m *Model) boardName(id int) string {
	for _, b := range m.editor.boards {
		if b.ID == id {
			return b.Name
		}
	}
	return ""
}

// editorView builds the custom view from the editor's values.
func (m *Model) editorView() state.View {
	e, val := &m.editor, m.editor.values
	v := state.View{
		Kind:            state.ViewCustom,
		BoardID:         val.boardID,
		BoardName:       m.boardName(val.boardID),
		OwnerIdentifier: val.owner,
		Company:         strings.TrimSpace(val.company),
		Closed:          val.closed,
	}
	if val.boardID > 0 && !val.closed && len(val.statusIDs) < len(e.statuses) {
		for _, s := range e.statuses {
			if slices.Contains(val.statusIDs, s.ID) {
				v.StatusIDs = append(v.StatusIDs, s.ID)
				v.StatusNames = append(v.StatusNames, s.Name)
			}
		}
	}
	for _, p := range e.priorities {
		if slices.Contains(val.priorityIDs, p.ID) {
			v.PriorityIDs = append(v.PriorityIDs, p.ID)
			v.PriorityNames = append(v.PriorityNames, p.Name)
		}
	}
	if val.owner == m.me.Identifier {
		v.OwnerName = m.me.Name()
	} else {
		for _, mem := range e.members {
			if mem.Identifier == val.owner {
				v.OwnerName = mem.Name()
			}
		}
	}
	return v
}

// applyEditor shows the filter's tickets, saving it first when editing a
// saved filter.
func (m *Model) applyEditor() tea.Cmd {
	v := m.editorView()
	old, name := m.editor.saveAs, strings.TrimSpace(m.editor.values.name)
	m.editor = editorModel{}
	cmds := []tea.Cmd{m.showView(v)}
	if old != "" {
		m.filters = state.Replace(m.filters, old, state.Filter{Name: name, View: v})
		if name != old {
			m.setFlash("Saved filter "+name+" (renamed from "+old+")", false)
		} else {
			m.setFlash("Saved filter "+name, false)
		}
		cmds = append(cmds, m.saveFilters())
	} else {
		m.setFlash("Press s to save this filter", false)
	}
	return tea.Batch(cmds...)
}

func (m *Model) receiveEditorData(msg editorDataMsg) tea.Cmd {
	if m.screen != scrEditor || m.editor.values == nil {
		return nil
	}
	m.editor.loading = false
	m.editor.err = msg.err
	if msg.err != nil {
		return nil
	}
	m.editor.boards, m.editor.priorities, m.editor.members = msg.boards, msg.priorities, msg.members
	return m.mainForm()
}

func (m *Model) receiveEditorStatuses(msg editorStatusesMsg) tea.Cmd {
	if m.screen != scrEditor || m.editor.values == nil || msg.boardID != m.editor.values.boardID {
		return nil
	}
	m.editor.loading = false
	m.editor.err = msg.err
	if msg.err != nil {
		return nil
	}
	m.editor.statuses = msg.statuses
	if len(msg.statuses) == 0 {
		return m.applyEditor()
	}
	return m.statusForm()
}

func (m *Model) updateEditor(msg tea.Msg) (tea.Model, tea.Cmd) {
	e := &m.editor
	// esc cancels the editor at any point without applying anything.
	if k, ok := msg.(tea.KeyPressMsg); ok && k.String() == "esc" {
		m.editor = editorModel{}
		m.screen = m.previous
		return m, nil
	}
	if e.form == nil {
		return m, nil // loading or failed
	}
	f, cmd := e.form.Update(msg)
	if form, ok := f.(*huh.Form); ok {
		e.form = form
	}
	switch e.form.State {
	case huh.StateAborted:
		m.editor = editorModel{}
		m.screen = m.previous
		return m, nil
	case huh.StateCompleted:
		if e.step == 1 && e.values.boardID > 0 && !e.values.closed {
			e.form, e.loading = nil, true
			boardID, svc := e.values.boardID, m.svc
			return m, m.request(func(ctx context.Context) tea.Msg {
				sts, err := svc.OpenBoardStatuses(ctx, boardID)
				return editorStatusesMsg{boardID: boardID, statuses: sts, err: err}
			})
		}
		return m, m.applyEditor()
	}
	return m, cmd
}

func (e *editorModel) view(st theme.Styles) string {
	switch {
	case e.err != nil:
		return st.Error.Render("Could not load filter options: "+e.err.Error()) + "\n" + st.Muted.Render("Press esc to go back.")
	case e.loading || e.form == nil:
		return st.Muted.Render("Loading filter options…")
	}
	return e.form.View()
}
