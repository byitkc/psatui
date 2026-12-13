package tui

import (
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"

	"github.com/byitkc/psatui/internal/state"
	"github.com/byitkc/psatui/internal/tui/theme"
)

type promptKind int

const (
	promptSearch promptKind = iota
	promptSaveFilter
	promptOpenTicket
)

// parseTicketNumber accepts "1234" or "#1234".
func parseTicketNumber(s string) (int, bool) {
	n, err := strconv.Atoi(strings.TrimPrefix(strings.TrimSpace(s), "#"))
	return n, err == nil && n > 0
}

// promptModel is a one-line text prompt (search, filter name).
type promptModel struct {
	kind  promptKind
	title string
	input textinput.Model
}

func (p *promptModel) view(st theme.Styles) string {
	return st.Heading.Render(p.title) + "\n\n" + p.input.View()
}

func (m *Model) openPrompt(kind promptKind, value string) tea.Cmd {
	in := textinput.New()
	in.SetStyles(textinput.DefaultStyles(m.styles.IsDark))
	in.SetValue(value)
	in.CursorEnd()
	p := promptModel{kind: kind, input: in}
	switch kind {
	case promptSearch:
		p.title = "Search tickets"
		p.input.Placeholder = "ticket number, summary, or company"
	case promptSaveFilter:
		p.title = "Save filter: " + m.list.view.Title()
		p.input.Placeholder = "filter name"
	case promptOpenTicket:
		p.title = "Open ticket"
		p.input.Placeholder = "ticket number"
	}
	m.prompt = p
	m.previous = m.screen
	m.screen = scrPrompt
	m.layout()
	return m.prompt.input.Focus()
}

func (m *Model) updatePrompt(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch k.String() {
		case "esc":
			m.screen = m.previous
			return m, nil
		case "enter":
			value := strings.TrimSpace(m.prompt.input.Value())
			if value == "" {
				return m, nil
			}
			switch m.prompt.kind {
			case promptSearch:
				return m, m.showView(state.View{Kind: state.ViewSearch, Query: value})
			case promptSaveFilter:
				m.filters = state.Upsert(m.filters, state.Filter{Name: value, View: m.list.view})
				m.screen = m.previous
				m.setFlash("Saved filter "+value, false)
				return m, m.saveFilters()
			case promptOpenTicket:
				id, ok := parseTicketNumber(value)
				if !ok {
					m.setFlash("Enter a ticket number, e.g. 642539", true)
					return m, nil
				}
				m.flash = ""
				return m, m.openDetail(id)
			}
		}
	}
	var cmd tea.Cmd
	m.prompt.input, cmd = m.prompt.input.Update(msg)
	return m, cmd
}
