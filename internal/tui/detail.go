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
	// newestFirst orders the timeline newest first; it carries over when
	// opening another ticket.
	newestFirst bool
	md          markdownRenderer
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

// detailScrollStep is how many lines up, down, j, k, and the mouse wheel
// scroll the ticket detail.
const detailScrollStep = 3

// render rebuilds the viewport content for width.
func (d *detailModel) render(st theme.Styles, width int) {
	if d.ticket == nil {
		return
	}
	offset := d.vp.YOffset()
	d.vp.SetContent(renderTicket(*d.ticket, d.notes, d.newestFirst, st, max(width, 20), &d.md))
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

func renderTicket(t model.Ticket, notes []model.Note, newestFirst bool, st theme.Styles, width int, md *markdownRenderer) string {
	var b strings.Builder
	wrap := lipgloss.NewStyle().Width(width)

	b.WriteString(wrap.Render(st.Heading.Render("#"+itoa(t.ID)+" "+t.Summary)) + "\n")
	if t.ClosedFlag {
		b.WriteString(st.Muted.Render("Closed") + "\n")
	}
	b.WriteString("\n")

	classification := strings.Join(nonEmpty(refLabel(t.Type), refLabel(t.SubType), refLabel(t.Item)), " / ")
	entered := formatTime(t.Info.DateEntered)
	if t.Info.EnteredBy != "" {
		entered += " by " + t.Info.EnteredBy
	}
	updated := formatTime(t.Info.LastUpdated)
	if t.Info.UpdatedBy != "" {
		updated += " by " + t.Info.UpdatedBy
	}
	b.WriteString(renderFields([][2]ticketField{
		{{"Board", t.Board.Label()}, {"Status", t.Status.Label()}},
		{{"Priority", t.Priority.Label()}, {"Type", classification}},
		{{"Company", t.Company.Label()}, {"Contact", t.ContactName}},
		{{"Owner", refLabel(t.Owner)}, {"Resources", t.Resources}},
		{{"Entered", entered}, {"Updated", updated}},
	}, st, width))

	desc := descriptionIndex(notes)
	if desc >= 0 {
		n := notes[desc]
		head := st.Heading.Render("Description · " + n.Author() + " · " + formatTime(n.When()))
		inner := width - st.Box.GetHorizontalFrameSize()
		b.WriteString("\n" + st.Box.Width(width).Render(head+"\n"+noteText(n, st, md, inner)) + "\n")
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
		b.WriteString(noteWrap.Render(noteText(n, st, md, width-st.Note.GetHorizontalFrameSize())) + "\n")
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

// noteText is a note's body for display at width: Markdown notes are styled
// with glamour, others are shown as written.
func noteText(n model.Note, st theme.Styles, md *markdownRenderer, width int) string {
	text := strings.TrimSpace(strings.ReplaceAll(n.Text, "\r\n", "\n"))
	if text == "" {
		return st.Muted.Render("(no text)")
	}
	if isMarkdown(n) {
		return md.render(text, width, st.IsDark)
	}
	return text
}

type ticketField struct{ label, value string }

const (
	fieldLabelGap  = 2 // between a label and its value
	fieldColumnGap = 4 // between the two field columns
)

// renderFields lays out label/value pairs as an aligned two-column grid. When
// the grid does not fit width, it falls back to one field per line.
func renderFields(rows [][2]ticketField, st theme.Styles, width int) string {
	var labelW, valueW [2]int
	for _, row := range rows {
		for c, f := range row {
			labelW[c] = max(labelW[c], lipgloss.Width(f.label))
			valueW[c] = max(valueW[c], lipgloss.Width(orDash(f.value)))
		}
	}
	gridW := labelW[0] + fieldLabelGap + valueW[0] + fieldColumnGap + labelW[1] + fieldLabelGap + valueW[1]

	cell := func(f ticketField, lw, vw int) string {
		label := st.Label.Render(padRight(f.label, lw+fieldLabelGap))
		return label + padRight(orDash(f.value), vw)
	}

	var b strings.Builder
	if gridW <= width {
		for _, row := range rows {
			line := cell(row[0], labelW[0], valueW[0]) + strings.Repeat(" ", fieldColumnGap) + cell(row[1], labelW[1], 0)
			b.WriteString(strings.TrimRight(line, " ") + "\n")
		}
		return b.String()
	}

	lw := max(labelW[0], labelW[1])
	valueWidth := max(width-lw-fieldLabelGap, 10)
	indent := strings.Repeat(" ", lw+fieldLabelGap)
	for _, row := range rows {
		for _, f := range row {
			wrapped := lipgloss.NewStyle().Width(valueWidth).Render(orDash(f.value))
			lines := strings.Split(wrapped, "\n")
			b.WriteString(st.Label.Render(padRight(f.label, lw+fieldLabelGap)) + strings.TrimRight(lines[0], " ") + "\n")
			for _, l := range lines[1:] {
				b.WriteString(indent + strings.TrimRight(l, " ") + "\n")
			}
		}
	}
	return b.String()
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func padRight(s string, w int) string {
	return s + strings.Repeat(" ", max(w-lipgloss.Width(s), 0))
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
		case key.Matches(k, m.keys.CloseTicket):
			return m, m.openClose()
		case key.Matches(k, m.keys.TimeEntry):
			return m, m.openTimeEntry()
		case key.Matches(k, m.keys.SortNotes):
			m.detail.newestFirst = !m.detail.newestFirst
			m.detail.render(m.styles, m.width)
			m.detail.vp.GotoTop()
			return m, m.savePrefs()
		case key.Matches(k, m.keys.Open):
			return m, m.openInBrowser(m.detail.id)
		case key.Matches(k, m.keys.Copy):
			return m, m.copyLink(m.detail.id)
		// The mouse isn't captured, so terminals turn the wheel into up and
		// down keys; one line per key scrolls slowly.
		case key.Matches(k, m.detail.vp.KeyMap.Down):
			m.detail.vp.ScrollDown(detailScrollStep)
			return m, nil
		case key.Matches(k, m.detail.vp.KeyMap.Up):
			m.detail.vp.ScrollUp(detailScrollStep)
			return m, nil
		}
	}
	var cmd tea.Cmd
	m.detail.vp, cmd = m.detail.vp.Update(msg)
	return m, cmd
}
