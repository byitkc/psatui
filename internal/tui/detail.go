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
	"github.com/byitkc/psatui/internal/state"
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
	// newestFirst orders the timeline newest first; it carries over when
	// opening another ticket.
	newestFirst bool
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
	d.vp.SetContent(renderTicket(*d.ticket, d.notes, d.newestFirst, st, max(width, 20)))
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

func renderTicket(t model.Ticket, notes []model.Note, newestFirst bool, st theme.Styles, width int) string {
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

	desc := descriptionIndex(notes)
	if desc >= 0 {
		n := notes[desc]
		head := st.Heading.Render("Description · " + n.Author() + " · " + formatTime(n.When()))
		b.WriteString("\n" + st.Box.Width(width).Render(head+"\n"+noteText(n, st)) + "\n")
	}

	if len(notes) == 0 || (desc >= 0 && len(notes) == 1) {
		b.WriteString("\n" + st.Muted.Render("No other notes or time entries.") + "\n")
		return b.String()
	}
	order := "oldest first"
	if newestFirst {
		order = "newest first"
	}
	b.WriteString("\n" + st.Muted.Render("Notes and time entries · "+order+" (t to toggle)") + "\n")
	noteWrap := st.Note.Width(width)
	for k := range notes {
		i := k
		if newestFirst {
			i = len(notes) - 1 - k
		}
		if i == desc {
			continue
		}
		n := notes[i]
		head := n.Kind() + " · " + n.Author() + " · " + formatTime(n.When())
		if n.IsTimeEntry() && n.TimeEnd != "" {
			head += " – " + formatTime(n.TimeEnd)
		}
		b.WriteString("\n" + st.Heading.Render("── "+head+" ──") + "\n")
		b.WriteString(noteWrap.Render(noteText(n, st)) + "\n")
	}
	return b.String()
}

// descriptionIndex returns the index of the ticket's description: the
// earliest note flagged as part of the detail description, else the earliest
// discussion note. Time entries never count. -1 when there is none.
func descriptionIndex(notes []model.Note) int {
	first := -1
	for i, n := range notes {
		if n.IsTimeEntry() || n.InternalAnalysisFlag || n.ResolutionFlag {
			continue
		}
		if n.DetailDescriptionFlag {
			return i
		}
		if first < 0 {
			first = i
		}
	}
	return first
}

func noteText(n model.Note, st theme.Styles) string {
	text := strings.TrimSpace(strings.ReplaceAll(n.Text, "\r\n", "\n"))
	if text == "" {
		return st.Muted.Render("(no text)")
	}
	return text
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
		newestFirst := m.detail.newestFirst
		m.detail = newDetailModel()
		m.detail.id = id
		m.detail.newestFirst = newestFirst
		m.layout()
	}
	m.screen = scrDetail
	return m.loadDetail()
}

func (m *Model) savePrefs() tea.Cmd {
	store, p := m.d.PrefsStore, state.Prefs{NotesNewestFirst: m.detail.newestFirst}
	return func() tea.Msg {
		if err := store.Save(p); err != nil {
			return flashMsg{text: "Save preferences: " + err.Error(), err: true}
		}
		return nil
	}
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
		case key.Matches(k, m.keys.SortNotes):
			m.detail.newestFirst = !m.detail.newestFirst
			m.detail.render(m.styles, m.width)
			m.detail.vp.GotoTop()
			return m, m.savePrefs()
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
