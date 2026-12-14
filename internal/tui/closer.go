package tui

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"

	"github.com/byitkc/psatui/internal/psa"
	"github.com/byitkc/psatui/internal/psa/model"
	"github.com/byitkc/psatui/internal/tui/theme"
)

// maxWorked caps one resolution time entry.
const maxWorked = 24 * time.Hour

// parseWorked reads time spent as a Go duration ("30m", "1h15m") or decimal
// hours ("0.5"), rounded to the minute.
func parseWorked(s string) (time.Duration, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	d, err := time.ParseDuration(s)
	if err != nil {
		h, ferr := strconv.ParseFloat(s, 64)
		if ferr != nil {
			return 0, errors.New("enter time like 30m, 1h15m, or 0.5 (hours)")
		}
		d = time.Duration(h * float64(time.Hour))
	}
	d = d.Round(time.Minute)
	switch {
	case d <= 0:
		return 0, errors.New("time spent must be at least 1 minute")
	case d > maxWorked:
		return 0, errors.New("time spent must be 24h or less")
	}
	return d, nil
}

// formatWorked renders a duration as "1h15m" / "45m".
func formatWorked(d time.Duration) string {
	h, m := int(d.Hours()), int(d.Minutes())%60
	switch {
	case h == 0:
		return strconv.Itoa(m) + "m"
	case m == 0:
		return strconv.Itoa(h) + "h"
	}
	return strconv.Itoa(h) + "h" + strconv.Itoa(m) + "m"
}

// closeValues back the close form; huh writes through pointers.
type closeValues struct {
	statusID int
	worked   string
	notes    string
	confirm  bool
}

// closeModel is the close-ticket flow: pick a closed status and enter a
// resolution time entry, confirm, then submit.
type closeModel struct {
	ticket     model.Ticket
	values     *closeValues
	form       *huh.Form
	step       int // 1: details, 2: confirm
	loading    bool
	submitting bool
	err        error
	statuses   []model.BoardStatus
}

type closeStatusesMsg struct {
	ticketID int
	statuses []model.BoardStatus
	err      error
}

type closeDoneMsg struct {
	ticketID   int
	statusName string
	worked     time.Duration
	err        error
}

// openClose starts closing the ticket shown in the detail view.
func (m *Model) openClose() tea.Cmd {
	t := m.detail.ticket
	switch {
	case t == nil:
		return nil
	case t.ClosedFlag:
		m.setFlash("Ticket #"+itoa(t.ID)+" is already closed", true)
		return nil
	}
	values := m.closeDrafts[t.ID]
	if values == nil {
		values = &closeValues{}
	}
	m.closer = closeModel{ticket: *t, values: values, loading: true}
	m.screen = scrClose
	boardID, ticketID, svc := t.Board.ID, t.ID, m.svc
	return m.request(func(ctx context.Context) tea.Msg {
		sts, err := svc.ClosedBoardStatuses(ctx, boardID)
		return closeStatusesMsg{ticketID: ticketID, statuses: sts, err: err}
	})
}

func (m *Model) setCloseForm(form *huh.Form) tea.Cmd {
	isDark := m.styles.IsDark
	m.closer.form = form.
		WithTheme(huh.ThemeFunc(func(bool) *huh.Styles { return huh.ThemeCharm(isDark) })).
		WithWidth(min(m.width, 80)).
		WithShowHelp(true)
	m.closer.loading = false
	return m.closer.form.Init()
}

func (m *Model) closeDetailsForm() tea.Cmd {
	c, v := &m.closer, m.closer.values
	opts := make([]huh.Option[int], len(c.statuses))
	valid := false
	for i, s := range c.statuses {
		opts[i] = huh.NewOption(s.Name, s.ID)
		valid = valid || s.ID == v.statusID
	}
	if !valid {
		v.statusID = c.statuses[0].ID
	}
	c.step = 1
	return m.setCloseForm(huh.NewForm(huh.NewGroup(
		huh.NewSelect[int]().Title("Closed status").Options(opts...).Value(&v.statusID),
		huh.NewInput().Title("Time spent").Placeholder("30m, 1h15m, or 0.5").
			Validate(func(s string) error { _, err := parseWorked(s); return err }).
			Value(&v.worked),
		huh.NewText().Title("Resolution notes").Lines(6).
			Validate(required("resolution notes")).
			Value(&v.notes),
	).Title("Close ticket #" + itoa(c.ticket.ID) + " " + c.ticket.Summary).
		Description("The time entry is added to the ticket's resolution. No emails are sent.")))
}

func (m *Model) statusName(id int) string {
	for _, s := range m.closer.statuses {
		if s.ID == id {
			return s.Name
		}
	}
	return ""
}

func (m *Model) closeConfirmForm() tea.Cmd {
	c, v := &m.closer, m.closer.values
	d, _ := parseWorked(v.worked)
	v.confirm = false
	c.step = 2
	desc := "Status: " + m.statusName(v.statusID) + "\n" +
		"Time entry: " + formatWorked(d) + " ending now, added to the resolution\n" +
		"No emails are sent."
	return m.setCloseForm(huh.NewForm(huh.NewGroup(
		huh.NewConfirm().Title("Close ticket #" + itoa(c.ticket.ID) + "?").Description(desc).
			Affirmative("Close ticket").Negative("Cancel").Value(&v.confirm),
	)))
}

func (m *Model) submitClose() tea.Cmd {
	c, v := &m.closer, m.closer.values
	d, _ := parseWorked(v.worked)
	end := time.Now()
	req := psa.CloseTicketRequest{
		TicketID:    c.ticket.ID,
		StatusID:    v.statusID,
		LastUpdated: c.ticket.Info.LastUpdated,
		Start:       end.Add(-d),
		End:         end,
		Notes:       strings.TrimSpace(v.notes),
	}
	c.form, c.submitting = nil, true
	name, svc := m.statusName(v.statusID), m.svc
	return m.request(func(ctx context.Context) tea.Msg {
		return closeDoneMsg{ticketID: req.TicketID, statusName: name, worked: d, err: svc.CloseTicket(ctx, req)}
	})
}

func (m *Model) receiveCloseStatuses(msg closeStatusesMsg) tea.Cmd {
	if m.screen != scrClose || msg.ticketID != m.closer.ticket.ID {
		return nil
	}
	c := &m.closer
	c.loading = false
	c.err = msg.err
	if msg.err != nil {
		return nil
	}
	if len(msg.statuses) == 0 {
		c.err = errors.New("board " + c.ticket.Board.Label() + " has no closed statuses")
		return nil
	}
	c.statuses = msg.statuses
	return m.closeDetailsForm()
}

func (m *Model) receiveCloseDone(msg closeDoneMsg) tea.Cmd {
	if msg.ticketID != m.closer.ticket.ID {
		return nil
	}
	values := m.closer.values
	m.closer = closeModel{}
	m.screen = scrDetail
	var partial *psa.StatusNotChangedError
	switch {
	case msg.err == nil:
		delete(m.closeDrafts, msg.ticketID)
		m.setFlash("Closed #"+itoa(msg.ticketID)+" as "+msg.statusName+" with "+formatWorked(msg.worked)+" resolution time", false)
	case errors.As(msg.err, &partial):
		delete(m.closeDrafts, msg.ticketID) // the time entry exists; do not add it twice
		m.setFlash("Close #"+itoa(msg.ticketID)+": "+msg.err.Error(), true)
	default:
		m.closeDrafts[msg.ticketID] = values // keep the notes for another try
		m.setFlash("Not closed: "+msg.err.Error()+". Review it, then press x (your notes are kept)", true)
	}
	return m.loadDetail()
}

func (m *Model) updateClose(msg tea.Msg) (tea.Model, tea.Cmd) {
	c := &m.closer
	if k, ok := msg.(tea.KeyPressMsg); ok && k.String() == "esc" && !c.submitting {
		if c.values != nil && (c.values.notes != "" || c.values.worked != "") {
			m.closeDrafts[c.ticket.ID] = c.values
		}
		m.closer = closeModel{}
		m.screen = scrDetail
		return m, nil
	}
	if c.form == nil {
		return m, nil // loading, submitting, or failed
	}
	f, cmd := c.form.Update(msg)
	if form, ok := f.(*huh.Form); ok {
		c.form = form
	}
	switch c.form.State {
	case huh.StateAborted:
		m.closer = closeModel{}
		m.screen = scrDetail
		return m, nil
	case huh.StateCompleted:
		if c.step == 1 {
			return m, m.closeConfirmForm()
		}
		if !c.values.confirm {
			m.closeDrafts[c.ticket.ID] = c.values
			m.closer = closeModel{}
			m.screen = scrDetail
			m.setFlash("Not closed; your notes are kept", false)
			return m, nil
		}
		return m, m.submitClose()
	}
	return m, cmd
}

func (c *closeModel) view(st theme.Styles) string {
	switch {
	case c.err != nil:
		return st.Error.Render("Cannot close: "+c.err.Error()) + "\n" + st.Muted.Render("Press esc to go back.")
	case c.submitting:
		return st.Muted.Render("Closing ticket #" + itoa(c.ticket.ID) + "…")
	case c.loading || c.form == nil:
		return st.Muted.Render("Loading closed statuses…")
	}
	return c.form.View()
}
