package tui

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"

	"github.com/byitkc/psatui/internal/psa"
	"github.com/byitkc/psatui/internal/psa/model"
	"github.com/byitkc/psatui/internal/tui/theme"
)

const (
	entryDateLayout = "Mon 01/02/2006"
	clockLayout     = "3:04 PM"
	maxEntrySpan    = 24 * time.Hour
)

// parseEntryDate reads a date like "Mon 12/14/2026", "12/14/2026", or
// "2026-12-14" in local time. A leading weekday is ignored.
func parseEntryDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if len(s) > 4 && s[3] == ' ' && strings.IndexFunc(s[:3], func(r rune) bool { return !unicode.IsLetter(r) }) < 0 {
		s = strings.TrimSpace(s[4:])
	}
	for _, layout := range []string{"01/02/2006", "1/2/2006", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, nil
		}
	}
	return time.Time{}, errors.New("enter a date like 12/14/2026")
}

// parseClock reads a time of day like "9:30 AM", "9am", or "14:30". The colon
// is optional: "930am", "930", and "1430" work, and a bare "14" is 2:00 PM.
func parseClock(s string) (hour, minute int, err error) {
	s = strings.ToUpper(strings.ReplaceAll(s, " ", ""))
	digits := strings.TrimRight(s, "APM")
	if n := len(digits); !strings.Contains(s, ":") && (n == 3 || n == 4) {
		s = digits[:n-2] + ":" + s[n-2:] // the last two digits are minutes
	}
	for _, layout := range []string{"3:04PM", "3PM", "15:04", "15"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Hour(), t.Minute(), nil
		}
	}
	return 0, 0, errors.New("enter a time like 9:30 AM, 930am, or 1430")
}

// entrySpan is the start and end of an entry on date; with overnight the end
// is on the next day.
func entrySpan(date, start, end string, overnight bool) (time.Time, time.Time, error) {
	d, err := parseEntryDate(date)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	sh, sm, err := parseClock(start)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	eh, em, err := parseClock(end)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}
	from := time.Date(d.Year(), d.Month(), d.Day(), sh, sm, 0, 0, time.Local)
	endDay := d
	if overnight {
		endDay = d.AddDate(0, 0, 1)
	}
	to := time.Date(endDay.Year(), endDay.Month(), endDay.Day(), eh, em, 0, 0, time.Local)
	switch {
	case !to.After(from):
		return time.Time{}, time.Time{}, errors.New("end time must be after start time (or check Overnight)")
	case to.Sub(from) > maxEntrySpan:
		return time.Time{}, time.Time{}, errors.New("a time entry can be at most 24 hours")
	}
	return from, to, nil
}

// parseDeduct reads hours to deduct; empty is none.
func parseDeduct(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	h, err := strconv.ParseFloat(s, 64)
	if err != nil || h < 0 {
		return 0, errors.New("deduct must be hours, like 0.25")
	}
	return h, nil
}

// checkDeduct reports whether deduct leaves some of span's hours.
func checkDeduct(deduct, spanHours float64) error {
	if deduct >= spanHours {
		return errors.New("deduct must be less than the time worked")
	}
	return nil
}

// actualHours is the entry's span minus the deducted hours.
func actualHours(v *timeValues) (float64, error) {
	from, to, err := entrySpan(v.date, v.start, v.end, v.overnight)
	if err != nil {
		return 0, err
	}
	d, err := parseDeduct(v.deduct)
	if err != nil {
		return 0, err
	}
	span := to.Sub(from).Hours()
	if err := checkDeduct(d, span); err != nil {
		return 0, err
	}
	return span - d, nil
}

func formatHours(h float64) string { return strconv.FormatFloat(h, 'f', 2, 64) }

var billableOptions = []huh.Option[string]{
	huh.NewOption("Billable", "Billable"),
	huh.NewOption("Do Not Bill", "DoNotBill"),
	huh.NewOption("No Charge", "NoCharge"),
	huh.NewOption("No Default", "NoDefault"),
}

func billableLabel(value string) string {
	for _, o := range billableOptions {
		if o.Value == value {
			return o.Key
		}
	}
	return value
}

// Note targets and email recipients (multi-select values).
const (
	noteDiscussion = "discussion"
	noteInternal   = "internal"
	noteResolution = "resolution"
	emailContact   = "contact"
	emailResources = "resources"
	emailCc        = "cc"
)

// timeValues back the time entry form; huh writes through pointers.
type timeValues struct {
	date, start, end, deduct string
	overnight                bool

	workRoleID, agreementID, memberID, locationID, departmentID, statusID, workTypeID int

	billable      string
	noteTargets   []string
	notes         string
	internalNotes string
	emailTo       []string
	cc            string
	confirm       bool
}

// timeEntryModel is the time entry flow: the web Time Entry screen's fields
// on pages (two columns, except the full-width notes), a confirmation, then
// submit.
type timeEntryModel struct {
	ticket     model.Ticket
	values     *timeValues
	setup      psa.TimeEntrySetup
	form       *huh.Form
	step       int // 1: details, 2: confirm
	loading    bool
	submitting bool
	err        error
	// warn is a problem found after the details pages were completed.
	warn string
	// showInternal shows the Internal Time Note page (F1).
	showInternal bool
}

// pagedLayout shows one page of groups at a time, side by side. Unlike
// huh.LayoutColumns, each page has its own number of columns.
type pagedLayout struct {
	pages [][]*huh.Group
	// pageOf and groupOf locate a group's page and a field's group.
	pageOf  map[*huh.Group]int
	groupOf map[huh.Field]*huh.Group
}

// newPagedLayout lays groups out in pages of the given sizes, in order.
func newPagedLayout(groups []*huh.Group, fields map[*huh.Group][]huh.Field, sizes ...int) *pagedLayout {
	l := &pagedLayout{pageOf: map[*huh.Group]int{}, groupOf: map[huh.Field]*huh.Group{}}
	for _, n := range sizes {
		page := groups[:n]
		groups = groups[n:]
		for _, g := range page {
			l.pageOf[g] = len(l.pages)
			for _, f := range fields[g] {
				l.groupOf[f] = g
			}
		}
		l.pages = append(l.pages, page)
	}
	return l
}

// View implements huh.Layout.
func (l *pagedLayout) View(f *huh.Form) string {
	g := l.groupOf[f.GetFocusedField()]
	if g == nil {
		g = l.pages[0][0]
	}
	page := l.pages[l.pageOf[g]]
	cols := make([]string, len(page))
	for i, pg := range page {
		cols[i] = pg.Content()
	}
	return g.Header() + "\n" + lipgloss.JoinHorizontal(lipgloss.Top, cols...) + "\n" + g.Footer()
}

// GroupWidth implements huh.Layout: a page's groups share the width.
func (l *pagedLayout) GroupWidth(_ *huh.Form, g *huh.Group, w int) int {
	return w / max(len(l.pages[l.pageOf[g]]), 1)
}

type timeSetupMsg struct {
	ticketID int
	setup    psa.TimeEntrySetup
	err      error
}

type timeDoneMsg struct {
	ticketID   int
	hours      float64
	statusName string // set when the status changed
	emailed    bool
	err        error
}

func refID(r *model.Ref) int {
	if r == nil {
		return 0
	}
	return r.ID
}

func newTimeValues(setup psa.TimeEntrySetup, t model.Ticket, me model.Member, now time.Time) *timeValues {
	d := setup.Defaults
	v := &timeValues{
		date:         now.Format(entryDateLayout),
		start:        now.Format(clockLayout),
		deduct:       "0.00",
		memberID:     me.ID,
		statusID:     t.Status.ID,
		workRoleID:   refID(d.WorkRole),
		workTypeID:   refID(d.WorkType),
		agreementID:  refID(d.Agreement),
		locationID:   refID(d.Location),
		departmentID: refID(d.Department),
		billable:     d.BillableOption,
		cc:           d.EmailCc,
	}
	if v.billable == "" {
		v.billable = "NoDefault"
	}
	if d.AddToDetailDescriptionFlag {
		v.noteTargets = append(v.noteTargets, noteDiscussion)
	}
	if d.AddToInternalAnalysisFlag {
		v.noteTargets = append(v.noteTargets, noteInternal)
	}
	if d.AddToResolutionFlag {
		v.noteTargets = append(v.noteTargets, noteResolution)
	}
	if len(v.noteTargets) == 0 {
		v.noteTargets = []string{noteInternal}
	}
	return v
}

// openTimeEntry starts a time entry on the ticket shown in the detail view.
// Closed tickets are allowed, as on the web.
func (m *Model) openTimeEntry() tea.Cmd {
	t := m.detail.ticket
	if t == nil {
		return nil
	}
	m.timeEntry = timeEntryModel{ticket: *t, values: m.timeDrafts[t.ID], loading: true}
	m.screen = scrTime
	ticket, svc := *t, m.svc
	return m.request(func(ctx context.Context) tea.Msg {
		setup, err := svc.TimeEntrySetup(ctx, ticket)
		return timeSetupMsg{ticketID: ticket.ID, setup: setup, err: err}
	})
}

func (m *Model) receiveTimeSetup(msg timeSetupMsg) tea.Cmd {
	if m.screen != scrTime || msg.ticketID != m.timeEntry.ticket.ID {
		return nil
	}
	te := &m.timeEntry
	te.loading = false
	te.err = msg.err
	if msg.err != nil {
		return nil
	}
	te.setup = msg.setup
	if te.values == nil {
		te.values = newTimeValues(msg.setup, te.ticket, m.me, m.d.Now())
	}
	return m.timeDetailsForm()
}

func (m *Model) setTimeForm(form *huh.Form) tea.Cmd {
	m.timeEntry.form = form.WithTheme(m.editorTheme()).WithWidth(m.width).WithShowHelp(true)
	m.timeEntry.loading = false
	return tea.Batch(m.timeEntry.form.Init(), m.fitTimeForm())
}

// fitTimeForm sizes every page to the tallest one, capped to the window. huh
// does this on a WindowSizeMsg, which the root model does not pass to forms.
func (m *Model) fitTimeForm() tea.Cmd {
	te := &m.timeEntry
	if te.form == nil {
		return nil
	}
	h := m.height - 4 // header, blank, Charge To, blank
	if te.warn != "" {
		h--
	}
	te.form = te.form.WithWidth(m.width)
	f, cmd := te.form.Update(tea.WindowSizeMsg{Width: m.width, Height: max(h, 5)})
	if form, ok := f.(*huh.Form); ok {
		te.form = form
	}
	return cmd
}

// timeFormKeyMap moves between fields only with tab and shift+tab. Enter and
// space act on the focused field: they toggle Overnight and the multi-select
// options, and enter starts a new line in the notes. Elsewhere enter does
// nothing, so it never skips a field.
func timeFormKeyMap() *huh.KeyMap {
	km := huh.NewDefaultKeyMap()
	next := key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "next"))
	submit := key.NewBinding(key.WithKeys("tab"), key.WithHelp("tab", "next page"))
	km.Input.Next, km.Input.Submit = next, submit
	km.Select.Next, km.Select.Submit = next, submit
	km.MultiSelect.Next, km.MultiSelect.Submit = next, submit
	km.MultiSelect.Toggle = key.NewBinding(key.WithKeys("space", "enter", "x"), key.WithHelp("space/enter", "toggle"))
	km.Note.Next, km.Note.Submit = next, submit
	km.Text.Next, km.Text.Submit = next, submit
	km.Text.NewLine = key.NewBinding(key.WithKeys("enter", "alt+enter", "ctrl+j"), key.WithHelp("enter", "new line"))
	km.Confirm.Next, km.Confirm.Submit = next, submit
	km.Confirm.Toggle = key.NewBinding(key.WithKeys("space", "enter", "left", "right", "h", "l"), key.WithHelp("space/enter", "toggle"))
	// y/n would set Overnight and jump to the next field.
	km.Confirm.Accept.SetEnabled(false)
	km.Confirm.Reject.SetEnabled(false)
	return km
}

// namedOptions lists items, with a leading (placeholder, 0) option when
// *current is not one of them (it is reset to 0 then).
func namedOptions(items []model.Named, current *int, placeholder string) []huh.Option[int] {
	opts := make([]huh.Option[int], 0, len(items)+1)
	if !slices.ContainsFunc(items, func(n model.Named) bool { return n.ID == *current }) {
		*current = 0
		opts = append(opts, huh.NewOption(placeholder, 0))
	}
	for _, n := range items {
		opts = append(opts, huh.NewOption(n.Name, n.ID))
	}
	return opts
}

func requiredID(label string) func(int) error {
	return func(id int) error {
		if id == 0 {
			return errors.New("choose a " + label)
		}
		return nil
	}
}

func namedLabel(items []model.Named, id int) string {
	for _, n := range items {
		if n.ID == id {
			return n.Name
		}
	}
	return ""
}

// agreements is the company's agreements plus the default agreement when it
// is not among them.
func (te *timeEntryModel) agreements() []model.Named {
	items := te.setup.Agreements
	if a := te.setup.Defaults.Agreement; a != nil && a.ID > 0 && namedLabel(items, a.ID) == "" {
		items = append([]model.Named{{ID: a.ID, Name: a.Label()}}, items...)
	}
	return items
}

// statuses is the board's statuses plus the ticket's current status when it
// is not among them.
func (te *timeEntryModel) statuses() []model.BoardStatus {
	sts := te.setup.Statuses
	cur := te.ticket.Status
	if !slices.ContainsFunc(sts, func(s model.BoardStatus) bool { return s.ID == cur.ID }) {
		sts = append([]model.BoardStatus{{ID: cur.ID, Name: cur.Label(), ClosedStatus: te.ticket.ClosedFlag}}, sts...)
	}
	return sts
}

func (te *timeEntryModel) statusName(id int) string {
	for _, s := range te.statuses() {
		if s.ID == id {
			return s.Name
		}
	}
	return ""
}

func (te *timeEntryModel) memberName(id int, me model.Member) string {
	if id == me.ID {
		return me.Name()
	}
	for _, mem := range te.setup.Members {
		if mem.ID == id {
			return mem.Name()
		}
	}
	return ""
}

// contactLabel is the ticket contact for the email option, or "" when the
// ticket has no contact with an email address.
func (te *timeEntryModel) contactLabel() string {
	t := te.ticket
	if t.Contact == nil || t.ContactEmailAddress == "" {
		return ""
	}
	name := t.ContactName
	if name == "" {
		name = t.Contact.Label()
	}
	return strings.TrimSpace(name + " <" + t.ContactEmailAddress + ">")
}

func validCc(s string) error {
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' })
	if len(parts) == 0 {
		return errors.New("enter Cc addresses like name@example.com")
	}
	for _, p := range parts {
		if !strings.Contains(p, "@") {
			return errors.New("enter Cc addresses like name@example.com")
		}
	}
	return nil
}

// timeDetailsForm builds the four two-column pages.
func (m *Model) timeDetailsForm() tea.Cmd {
	te, v := &m.timeEntry, m.timeEntry.values
	te.step = 1

	agreementOpts := []huh.Option[int]{huh.NewOption("(none)", 0)}
	agreements := te.agreements()
	if namedLabel(agreements, v.agreementID) == "" {
		v.agreementID = 0
	}
	for _, a := range agreements {
		agreementOpts = append(agreementOpts, huh.NewOption(a.Name, a.ID))
	}

	memberOpts := []huh.Option[int]{huh.NewOption("Me ("+m.me.Name()+")", m.me.ID)}
	known := v.memberID == m.me.ID
	for _, mem := range te.setup.Members {
		if mem.ID != m.me.ID {
			memberOpts = append(memberOpts, huh.NewOption(mem.Name()+" ("+mem.Identifier+")", mem.ID))
			known = known || mem.ID == v.memberID
		}
	}
	if !known {
		v.memberID = m.me.ID
	}

	statuses := te.statuses()
	statusOpts := make([]huh.Option[int], len(statuses))
	for i, s := range statuses {
		label := s.Name
		if s.ClosedStatus {
			label += " (closed)"
		}
		statusOpts[i] = huh.NewOption(label, s.ID)
	}
	if te.statusName(v.statusID) == "" {
		v.statusID = te.ticket.Status.ID
	}

	emailOpts := []huh.Option[string]{}
	if c := te.contactLabel(); c != "" {
		emailOpts = append(emailOpts, huh.NewOption("Contact: "+c, emailContact))
	}
	if te.ticket.Resources != "" {
		emailOpts = append(emailOpts, huh.NewOption("Resources: "+te.ticket.Resources, emailResources))
	}
	emailOpts = append(emailOpts, huh.NewOption("Cc", emailCc))
	v.emailTo = slices.DeleteFunc(v.emailTo, func(s string) bool {
		return !slices.ContainsFunc(emailOpts, func(o huh.Option[string]) bool { return o.Value == s })
	})

	fields := map[*huh.Group][]huh.Field{}
	page := func(title, desc string, fs ...huh.Field) *huh.Group {
		g := huh.NewGroup(fs...).Title(title).Description(desc)
		fields[g] = fs
		return g
	}
	const overview, details, notes, email = "Overview", "Time Details", "Notes", "Send Notes as Email"
	const emailDesc = "Nothing is emailed unless you select it here."
	te.showInternal = te.showInternal || v.internalNotes != ""
	internal := page("Internal Time Note", "Not shown to the customer. F1 hides it.",
		huh.NewText().Key("internalNotes").Title("Internal Time Note:").Lines(16).Value(&v.internalNotes)).
		WithHideFunc(func() bool { return !te.showInternal })

	groups := []*huh.Group{
		// Page 1: Overview.
		page(overview, "",
			huh.NewInput().Title("Date:").Inline(true).Value(&v.date).
				Validate(func(s string) error { _, err := parseEntryDate(s); return err }),
			huh.NewConfirm().Title("Overnight:").Inline(true).Affirmative("Yes").Negative("No").Value(&v.overnight),
			huh.NewSelect[int]().Title("Work Role:").Inline(true).
				Options(namedOptions(te.setup.WorkRoles, &v.workRoleID, "(choose)")...).
				Validate(requiredID("work role")).Value(&v.workRoleID),
			huh.NewSelect[int]().Title("Agreement:").Inline(true).Options(agreementOpts...).Value(&v.agreementID),
		),
		page(overview, "",
			huh.NewSelect[int]().Title("Member:").Inline(true).Options(memberOpts...).Value(&v.memberID),
			huh.NewSelect[int]().Title("Location:").Inline(true).
				Options(namedOptions(te.setup.Locations, &v.locationID, "(choose)")...).
				Validate(requiredID("location")).Value(&v.locationID),
			huh.NewSelect[int]().Title("Department:").Inline(true).
				Options(namedOptions(te.setup.Departments, &v.departmentID, "(choose)")...).
				Validate(requiredID("department")).Value(&v.departmentID),
			huh.NewSelect[int]().Title("Ticket Status:").Inline(true).Options(statusOpts...).Value(&v.statusID),
			huh.NewMultiSelect[string]().Title("Add notes to:").Options(
				huh.NewOption("Discussion", noteDiscussion),
				huh.NewOption("Internal", noteInternal),
				huh.NewOption("Resolution", noteResolution),
			).Height(4).Value(&v.noteTargets), // title + 3 options; huh's own sizing drops one
		),
		// Page 2: Time Details.
		page(details, "",
			huh.NewInput().Title("Start Time:").Inline(true).Value(&v.start).
				Validate(func(s string) error { _, _, err := parseClock(s); return err }),
			huh.NewInput().Title("End Time:").Inline(true).Placeholder("e.g. 10:15 AM").Value(&v.end).
				Validate(func(s string) error { _, _, err := entrySpan(v.date, v.start, s, v.overnight); return err }),
			huh.NewInput().Title("Deduct:").Inline(true).Value(&v.deduct).
				Validate(func(s string) error {
					d, err := parseDeduct(s)
					if err != nil {
						return err
					}
					if from, to, err := entrySpan(v.date, v.start, v.end, v.overnight); err == nil {
						return checkDeduct(d, to.Sub(from).Hours())
					}
					return nil
				}),
			huh.NewNote().Title("Actual Hrs:").DescriptionFunc(func() string {
				h, err := actualHours(v)
				if err != nil {
					return "—"
				}
				return formatHours(h)
			}, []any{&v.date, &v.start, &v.end, &v.deduct, &v.overnight}),
		),
		page(details, "",
			huh.NewSelect[int]().Title("Work Type:").Inline(true).
				Options(namedOptions(te.setup.WorkTypes, &v.workTypeID, "(choose)")...).
				Validate(requiredID("work type")).Value(&v.workTypeID),
			huh.NewSelect[string]().Title("Billable:").Inline(true).Options(billableOptions...).Value(&v.billable),
		),
		// Page 3: Notes, full width; F1 adds the Internal Time Note page.
		page(notes, "F1 adds an internal time note.", huh.NewText().Key("notes").Title("Notes:").Lines(16).Value(&v.notes)),
		internal,
		// Page 5: Send Notes as Email.
		page(email, emailDesc, huh.NewMultiSelect[string]().Title("Email notes to:").Options(emailOpts...).
			Height(len(emailOpts)+1).Value(&v.emailTo)),
		page(email, emailDesc, huh.NewInput().Title("Cc:").Inline(true).Value(&v.cc).
			Validate(func(s string) error {
				if !slices.Contains(v.emailTo, emailCc) {
					return nil
				}
				return validCc(s)
			})),
	}
	layout := newPagedLayout(groups, fields, 2, 2, 1, 1, 2)
	return m.setTimeForm(huh.NewForm(groups...).WithLayout(layout).WithKeyMap(timeFormKeyMap()))
}

// toggleInternalNote shows or hides the Internal Time Note page and moves
// there from Notes (or back, when hiding it).
func (m *Model) toggleInternalNote() tea.Cmd {
	te := &m.timeEntry
	te.showInternal = !te.showInternal
	focused := te.form.GetFocusedField()
	switch {
	case te.showInternal && focused != nil && focused.GetKey() == "notes":
		return te.form.NextGroup()
	case !te.showInternal && focused != nil && focused.GetKey() == "internalNotes":
		return te.form.PrevGroup()
	}
	return nil
}

// noteTargetsLabel lists where the notes go, in form order.
func noteTargetsLabel(targets []string) string {
	var out []string
	for _, t := range []struct{ value, label string }{
		{noteDiscussion, "Discussion"}, {noteInternal, "Internal"}, {noteResolution, "Resolution"},
	} {
		if slices.Contains(targets, t.value) {
			out = append(out, t.label)
		}
	}
	if len(out) == 0 {
		return "none"
	}
	return strings.Join(out, ", ")
}

// emailRecipients describes who the notes are emailed to.
func (te *timeEntryModel) emailRecipients() string {
	v := te.values
	var to []string
	if slices.Contains(v.emailTo, emailContact) {
		to = append(to, te.contactLabel())
	}
	if slices.Contains(v.emailTo, emailResources) {
		to = append(to, "resources "+te.ticket.Resources)
	}
	if slices.Contains(v.emailTo, emailCc) {
		to = append(to, "cc "+strings.TrimSpace(v.cc))
	}
	return strings.Join(to, ", ")
}

func (m *Model) timeConfirmForm() tea.Cmd {
	te, v := &m.timeEntry, m.timeEntry.values
	hours, _ := actualHours(v)
	deduct, _ := parseDeduct(v.deduct)
	from, to, _ := entrySpan(v.date, v.start, v.end, v.overnight)
	v.confirm = false
	te.step, te.warn = 2, ""

	agreement := namedLabel(te.agreements(), v.agreementID)
	if agreement == "" {
		agreement = "none"
	}
	lines := []string{
		"Member: " + te.memberName(v.memberID, m.me),
		from.Format(entryDateLayout) + " " + from.Format(clockLayout) + " – " + to.Format(clockLayout) +
			" · " + formatHours(hours) + " hrs (" + formatHours(deduct) + " deducted)",
		"Work: " + namedLabel(te.setup.WorkRoles, v.workRoleID) + " · " + namedLabel(te.setup.WorkTypes, v.workTypeID) +
			" · " + billableLabel(v.billable),
		"Agreement: " + agreement,
		"Location: " + namedLabel(te.setup.Locations, v.locationID) + " · Department: " + namedLabel(te.setup.Departments, v.departmentID),
		"Notes added to: " + noteTargetsLabel(v.noteTargets),
	}
	if v.statusID != te.ticket.Status.ID {
		lines = append(lines, "Status: "+te.ticket.Status.Label()+" → "+te.statusName(v.statusID))
	}
	title, yes := "Save time entry on #"+itoa(te.ticket.ID)+"?", "Save time entry"
	if len(v.emailTo) > 0 {
		lines = append(lines, "Emails the notes to: "+te.emailRecipients())
		title, yes = "Save time entry on #"+itoa(te.ticket.ID)+" and email the notes?", "Save and email"
	} else {
		lines = append(lines, "No emails are sent.")
	}
	return m.setTimeForm(huh.NewForm(huh.NewGroup(
		huh.NewConfirm().Title(title).Description(strings.Join(lines, "\n")).
			Affirmative(yes).Negative("Cancel").Value(&v.confirm),
	)))
}

func (m *Model) submitTimeEntry() tea.Cmd {
	te, v := &m.timeEntry, m.timeEntry.values
	from, to, _ := entrySpan(v.date, v.start, v.end, v.overnight)
	deduct, _ := parseDeduct(v.deduct)
	hours, _ := actualHours(v)
	e := psa.TimeEntry{
		TicketID:        te.ticket.ID,
		MemberID:        v.memberID,
		Start:           from,
		End:             to,
		DeductHours:     deduct,
		WorkRoleID:      v.workRoleID,
		WorkTypeID:      v.workTypeID,
		AgreementID:     v.agreementID,
		LocationID:      v.locationID,
		DepartmentID:    v.departmentID,
		Billable:        v.billable,
		Notes:           strings.TrimSpace(v.notes),
		InternalNotes:   strings.TrimSpace(v.internalNotes),
		AddToDiscussion: slices.Contains(v.noteTargets, noteDiscussion),
		AddToInternal:   slices.Contains(v.noteTargets, noteInternal),
		AddToResolution: slices.Contains(v.noteTargets, noteResolution),
		EmailContact:    slices.Contains(v.emailTo, emailContact),
		EmailResources:  slices.Contains(v.emailTo, emailResources),
		EmailCc:         slices.Contains(v.emailTo, emailCc),
	}
	if e.EmailCc {
		e.Cc = strings.TrimSpace(v.cc)
	}
	req := psa.TimeEntryRequest{Entry: e, LastUpdated: te.ticket.Info.LastUpdated}
	var statusName string
	if v.statusID != te.ticket.Status.ID {
		req.StatusID, statusName = v.statusID, te.statusName(v.statusID)
	}
	te.form, te.submitting = nil, true
	emailed, svc := len(v.emailTo) > 0, m.svc
	return m.request(func(ctx context.Context) tea.Msg {
		return timeDoneMsg{ticketID: e.TicketID, hours: hours, statusName: statusName, emailed: emailed, err: svc.AddTimeEntry(ctx, req)}
	})
}

func (m *Model) receiveTimeDone(msg timeDoneMsg) tea.Cmd {
	if msg.ticketID != m.timeEntry.ticket.ID {
		return nil
	}
	values := m.timeEntry.values
	m.timeEntry = timeEntryModel{}
	m.screen = scrDetail
	var partial *psa.StatusNotChangedError
	switch {
	case msg.err == nil:
		delete(m.timeDrafts, msg.ticketID)
		text := "Added " + formatHours(msg.hours) + " hrs to #" + itoa(msg.ticketID)
		if msg.statusName != "" {
			text += ", status set to " + msg.statusName
		}
		if msg.emailed {
			text += ", notes emailed"
		}
		m.setFlash(text, false)
	case errors.As(msg.err, &partial):
		delete(m.timeDrafts, msg.ticketID) // the time entry exists; do not add it twice
		m.setFlash("Time entry #"+itoa(msg.ticketID)+": "+msg.err.Error(), true)
	default:
		m.timeDrafts[msg.ticketID] = values // keep the entry for another try
		m.setFlash("Not saved: "+msg.err.Error()+". Review it, then press T (your entry is kept)", true)
	}
	return m.loadDetail()
}

func (m *Model) updateTimeEntry(msg tea.Msg) (tea.Model, tea.Cmd) {
	te := &m.timeEntry
	if k, ok := msg.(tea.KeyPressMsg); ok && k.String() == "esc" && !te.submitting {
		if v := te.values; v != nil && (v.notes != "" || v.internalNotes != "" || v.end != "") {
			m.timeDrafts[te.ticket.ID] = v
		}
		m.timeEntry = timeEntryModel{}
		m.screen = scrDetail
		return m, nil
	}
	if te.form == nil {
		return m, nil // loading, submitting, or failed
	}
	if k, ok := msg.(tea.KeyPressMsg); ok && k.String() == "f1" && te.step == 1 {
		return m, m.toggleInternalNote()
	}
	f, cmd := te.form.Update(msg)
	if form, ok := f.(*huh.Form); ok {
		te.form = form
	}
	switch te.form.State {
	case huh.StateAborted:
		m.timeEntry = timeEntryModel{}
		m.screen = scrDetail
		return m, nil
	case huh.StateCompleted:
		if te.step == 1 {
			// Earlier pages can change after End Time was checked (Date,
			// Overnight), so check the span again.
			if _, err := actualHours(te.values); err != nil {
				te.warn = err.Error()
				return m, m.timeDetailsForm()
			}
			return m, m.timeConfirmForm()
		}
		if !te.values.confirm {
			m.timeDrafts[te.ticket.ID] = te.values
			m.timeEntry = timeEntryModel{}
			m.screen = scrDetail
			m.setFlash("Not saved; your entry is kept", false)
			return m, nil
		}
		return m, m.submitTimeEntry()
	}
	return m, cmd
}

func (te *timeEntryModel) view(st theme.Styles) string {
	switch {
	case te.err != nil:
		return st.Error.Render("Cannot add time: "+te.err.Error()) + "\n" + st.Muted.Render("Press esc to go back.")
	case te.submitting:
		return st.Muted.Render("Saving time entry on #" + itoa(te.ticket.ID) + "…")
	case te.loading || te.form == nil:
		return st.Muted.Render("Loading time entry options…")
	}
	t := te.ticket
	head := st.Muted.Render("Charge To: " + t.Company.Label() + " / " + itoa(t.ID) + " - " + t.Summary)
	if te.warn != "" {
		head += "\n" + st.Error.Render(te.warn)
	}
	return head + "\n\n" + te.form.View()
}
