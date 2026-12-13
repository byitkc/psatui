package tui

import (
	"context"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/byitkc/psatui/internal/psa/model"
	"github.com/byitkc/psatui/internal/tui/theme"
)

// detailModel shows one ticket with its notes and time entries.
type detailModel struct {
	id      int
	ticket  *model.Ticket
	notes   []model.Note
	loading bool
	err     error
	seq     int
	vp      viewport.Model
}

type detailMsg struct {
	seq    int
	ticket model.Ticket
	notes  []model.Note
	err    error
}

func newDetailModel() detailModel {
	return detailModel{vp: viewport.New()}
}

func (d *detailModel) resize(width, height int) {
	d.vp.SetWidth(width)
	d.vp.SetHeight(height)
}

func (d *detailModel) receive(msg detailMsg) {
	if msg.seq != d.seq {
		return
	}
	d.loading = false
	d.err = msg.err
	if msg.err != nil {
		return
	}
	t := msg.ticket
	d.ticket = &t
	d.notes = msg.notes
}

// render rebuilds the viewport content for width.
func (d *detailModel) render(st theme.Styles, width int) {
	if d.ticket == nil {
		return
	}
	offset := d.vp.YOffset()
	d.vp.SetContent(renderTicket(*d.ticket, d.notes, st, max(width, 20)))
	d.vp.SetYOffset(offset)
}

func (d *detailModel) view(st theme.Styles) string {
	switch {
	case d.loading && d.ticket == nil:
		return st.Muted.Render("Loading ticket #" + itoa(d.id) + "…")
	case d.err != nil:
		return st.Error.Render("Could not load ticket #"+itoa(d.id)+": "+d.err.Error()) + "\n" +
			st.Muted.Render("Press r to retry or esc to go back.")
	case d.ticket == nil:
		return ""
	}
	return d.vp.View()
}

// formatTime renders a PSA UTC timestamp in local time.
func formatTime(s string) string {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return s
	}
	return t.Local().Format("2006-01-02 15:04")
}

func refLabel(r *model.Ref) string {
	if r == nil {
		return ""
	}
	return r.Label()
}

func renderTicket(t model.Ticket, notes []model.Note, st theme.Styles, width int) string {
	var b strings.Builder
	wrap := lipgloss.NewStyle().Width(width)

	b.WriteString(wrap.Render(st.Heading.Render("#"+itoa(t.ID)+" "+t.Summary)) + "\n")
	if t.ClosedFlag {
		b.WriteString(st.Muted.Render("Closed") + "\n")
	}
	b.WriteString("\n")

	field := func(label, value string) string {
		if value == "" {
			value = "—"
		}
		return st.Label.Render(label+": ") + value
	}
	classification := strings.Join(nonEmpty(refLabel(t.Type), refLabel(t.SubType), refLabel(t.Item)), " / ")
	entered := formatTime(t.Info.DateEntered)
	if t.Info.EnteredBy != "" {
		entered += " by " + t.Info.EnteredBy
	}
	updated := formatTime(t.Info.LastUpdated)
	if t.Info.UpdatedBy != "" {
		updated += " by " + t.Info.UpdatedBy
	}
	for _, line := range []string{
		field("Board", t.Board.Label()) + "   " + field("Status", t.Status.Label()) + "   " + field("Priority", t.Priority.Label()),
		field("Company", t.Company.Label()) + "   " + field("Contact", t.ContactName),
		field("Owner", refLabel(t.Owner)) + "   " + field("Resources", t.Resources),
		field("Type", classification),
		field("Entered", entered) + "   " + field("Updated", updated),
	} {
		b.WriteString(wrap.Render(line) + "\n")
	}

	if len(notes) == 0 {
		b.WriteString("\n" + st.Muted.Render("No notes or time entries.") + "\n")
		return b.String()
	}
	noteWrap := st.Note.Width(width)
	for _, n := range notes {
		head := n.Kind() + " · " + n.Author() + " · " + formatTime(n.When())
		if n.IsTimeEntry() && n.TimeEnd != "" {
			head += " – " + formatTime(n.TimeEnd)
		}
		b.WriteString("\n" + st.Heading.Render("── "+head+" ──") + "\n")
		text := strings.TrimSpace(strings.ReplaceAll(n.Text, "\r\n", "\n"))
		if text == "" {
			text = st.Muted.Render("(no text)")
		}
		b.WriteString(noteWrap.Render(text) + "\n")
	}
	return b.String()
}

func nonEmpty(ss ...string) []string {
	out := ss[:0]
	for _, s := range ss {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func (m *Model) openDetail(id int) tea.Cmd {
	if m.detail.id != id {
		m.detail = newDetailModel()
		m.detail.id = id
		m.layout()
	}
	m.screen = scrDetail
	return m.loadDetail()
}

func (m *Model) loadDetail() tea.Cmd {
	m.detail.seq++
	m.detail.loading = true
	m.detail.err = nil
	seq, id, svc := m.detail.seq, m.detail.id, m.svc
	return m.request(func(ctx context.Context) tea.Msg {
		t, err := svc.Ticket(ctx, id)
		if err != nil {
			return detailMsg{seq: seq, err: err}
		}
		notes, err := svc.TicketNotes(ctx, id)
		return detailMsg{seq: seq, ticket: t, notes: notes, err: err}
	})
}

func (m *Model) updateDetail(msg tea.Msg) (tea.Model, tea.Cmd) {
	if k, ok := msg.(tea.KeyPressMsg); ok {
		switch {
		case key.Matches(k, m.keys.Quit):
			return m, tea.Quit
		case key.Matches(k, m.keys.Back):
			m.screen = scrList
			return m, nil
		case key.Matches(k, m.keys.Refresh):
			return m, m.loadDetail()
		case key.Matches(k, m.keys.Open):
			return m, m.openInBrowser(m.detail.id)
		case key.Matches(k, m.keys.Copy):
			return m, m.copyLink(m.detail.id)
		}
	}
	var cmd tea.Cmd
	m.detail.vp, cmd = m.detail.vp.Update(msg)
	return m, cmd
}
