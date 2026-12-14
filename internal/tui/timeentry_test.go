package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/byitkc/psatui/internal/psa"
	"github.com/byitkc/psatui/internal/psa/model"
)

// openTimeForm opens ticket 1001 (status Assigned) and its time entry form.
func openTimeForm(t *testing.T) *harness {
	t.Helper()
	h := newHarness(t, false)
	h.svc.tickets[0].Board = model.Ref{ID: 3, Name: "Help Desk"}
	h.svc.tickets[0].Status = model.Ref{ID: 10, Name: "Assigned"}
	h.svc.tickets[0].Info.LastUpdated = "2026-12-13T10:00:00Z"
	h.key("enter")
	h.key("T")
	if h.m.screen != scrTime {
		t.Fatalf("T: screen = %v, want time entry", h.m.screen)
	}
	if got := h.svc.lastCall(); got != "time-setup:1001" {
		t.Fatalf("last call = %q, want time-setup:1001", got)
	}
	return h
}

// keys presses each key in order.
func (h *harness) keys(ks ...string) {
	for _, k := range ks {
		h.key(k)
	}
}

func (h *harness) tabs(n int) {
	for range n {
		h.key("tab")
	}
}

// fillTime goes through the four pages: status moves the Ticket Status select
// right that many times, emailCc selects Cc and types it.
func (h *harness) fillTime(status int, end, notes, cc string) {
	h.tabs(7) // Date, Overnight, Work Role, Agreement, Member, Location, Department
	for range status {
		h.key("right")
	}
	h.tabs(2)    // Ticket Status, Add notes to
	h.key("tab") // Start Time
	h.typeText(end)
	h.tabs(4) // End Time, Deduct, Work Type, Billable
	h.typeText(notes)
	h.key("tab") // Notes (Internal Time Note is hidden)
	if cc != "" {
		h.key("x")
	}
	h.key("tab") // Email notes to
	h.typeText(cc)
	h.key("tab") // Cc
}

func TestTimeEntry(t *testing.T) {
	h := openTimeForm(t)
	h.requireView("Time entry #1001", "Overview", "Charge To: Acme Corp / 1001 - Printer offline on 2nd floor",
		"Date:", "Mon 12/14/2026", "Work Role:", "Support Engineer - Tier 3", "Ticket Status:", "Assigned")

	h.tabs(9)
	h.requireView("Time Details", "Start Time:", "9:00 AM")
	h.key("tab")
	h.typeText("10:15 AM")
	h.key("tab")
	h.requireView("Actual Hrs:", "1.25")
	h.tabs(3)
	h.requireView("Notes:", "F1 adds an internal time note.")
	if strings.Contains(h.view(), "Internal Time Note:") {
		t.Errorf("internal time note shown without F1:\n%s", h.view())
	}
	h.typeText("Replaced the toner.")
	h.key("tab")
	h.requireView("Send Notes as Email", "Email notes to:", "Cc")
	h.tabs(2)
	h.requireView("Save time entry on #1001?", "Member: Jane Doe", "1.25 hrs", "Do Not Bill",
		"Notes added to: Internal", "No emails are sent.")
	h.key("y")

	if len(h.svc.timeReqs) != 1 {
		t.Fatalf("time entry requests = %d\n%s", len(h.svc.timeReqs), h.view())
	}
	r := h.svc.timeReqs[0]
	e := r.Entry
	if e.TicketID != 1001 || e.MemberID != 1 || e.WorkRoleID != 3 || e.WorkTypeID != 5 || e.LocationID != 1 ||
		e.DepartmentID != 2 || e.AgreementID != 0 || e.Billable != "DoNotBill" || e.Notes != "Replaced the toner." {
		t.Errorf("entry = %+v", e)
	}
	if want := time.Date(2026, 12, 14, 9, 0, 0, 0, time.Local); !e.Start.Equal(want) || e.End.Sub(e.Start) != 75*time.Minute {
		t.Errorf("time = %v..%v", e.Start, e.End)
	}
	if !e.AddToInternal || e.AddToDiscussion || e.AddToResolution {
		t.Errorf("note targets = %+v", e)
	}
	if e.EmailContact || e.EmailResources || e.EmailCc || e.Cc != "" || r.StatusID != 0 {
		t.Errorf("emailed or changed status: %+v", r)
	}
	if h.m.screen != scrDetail || h.svc.lastCall() != "notes:1001" {
		t.Errorf("after save: screen = %v, last call = %q (detail should reload)", h.m.screen, h.svc.lastCall())
	}
	h.requireView("Added 1.25 hrs to #1001")
}

func TestTimeEntryEnterSelectsTabMoves(t *testing.T) {
	h := openTimeForm(t)
	v := h.m.timeEntry.values
	h.key("enter") // on Date: does nothing
	h.key("enter")
	h.key("tab")   // to Overnight
	h.key("enter") // toggles it
	if !v.overnight {
		t.Fatal("enter did not toggle Overnight")
	}
	h.key("space")
	if v.overnight {
		t.Fatal("space did not toggle Overnight back")
	}
	h.key("y") // y/n would jump to the next field; they are off here
	if v.overnight {
		t.Error("y set Overnight")
	}
	h.tabs(7)      // Work Role, Agreement, Member, Location, Department, Ticket Status, Add notes to
	h.key("enter") // Add notes to: toggles Discussion
	h.key("down")
	h.key("space")            // and Internal off
	h.requireView("Overview") // enter never left page 1
	h.tabs(4)                 // to Start, End; a blank End keeps it there
	if want := []string{noteDiscussion}; !slices.Equal(v.noteTargets, want) {
		t.Errorf("note targets = %v, want %v", v.noteTargets, want)
	}
	h.requireView("End Time:")
	if h.m.timeEntry.step != 1 || len(h.svc.timeReqs) != 0 {
		t.Errorf("enter submitted: step = %d, requests = %d", h.m.timeEntry.step, len(h.svc.timeReqs))
	}
}

func TestTimeEntryEnterInNotesIsNewLine(t *testing.T) {
	h := openTimeForm(t)
	h.tabs(10)
	h.typeText("10:15 AM")
	h.tabs(4)
	h.typeText("first")
	h.key("enter")
	h.typeText("second")
	if got := h.m.timeEntry.values.notes; got != "first\nsecond" {
		t.Errorf("notes = %q, want a new line from enter", got)
	}
}

func TestTimeEntryInternalNoteOnF1(t *testing.T) {
	h := openTimeForm(t)
	h.tabs(10)
	h.typeText("10:15 AM")
	h.tabs(4) // to Notes
	// Notes is full width: in a 120-column window a line holds more than the
	// ~11 words that would fit in half of it.
	h.typeText(strings.Repeat("word ", 30))
	wide := false
	for _, line := range strings.Split(h.view(), "\n") {
		wide = wide || strings.Count(line, "word") > 15
	}
	if !wide {
		t.Errorf("notes do not use the full width:\n%s", h.view())
	}
	h.m.timeEntry.values.notes = "" // start over through the field
	for range 30 * 5 {
		h.key("backspace")
	}
	h.typeText("Customer notes")
	h.key("f1")
	h.requireView("Internal Time Note:", "Not shown to the customer")
	h.typeText("Internal only")
	h.key("f1") // hides it again and returns to Notes
	h.requireView("Notes:", "Customer notes")
	h.key("f1")
	h.key("tab") // Internal Time Note to the email page
	h.requireView("Send Notes as Email")
	h.tabs(2)
	h.key("y")
	if len(h.svc.timeReqs) != 1 {
		t.Fatalf("time entry requests = %d\n%s", len(h.svc.timeReqs), h.view())
	}
	if e := h.svc.timeReqs[0].Entry; e.Notes != "Customer notes" || e.InternalNotes != "Internal only" {
		t.Errorf("notes = %q, internal = %q", e.Notes, e.InternalNotes)
	}
}

func TestTimeEntryValidation(t *testing.T) {
	h := openTimeForm(t)
	h.tabs(10)
	h.typeText("8:00 AM")
	h.key("tab")
	h.requireView("end time must be after start time")
	h.tabs(20)
	if len(h.svc.timeReqs) != 0 {
		t.Error("submitted with an end before the start")
	}
}

func TestTimeEntryStatusAndEmail(t *testing.T) {
	h := openTimeForm(t)
	h.fillTime(1, "10:15 AM", "Done.", "a@example.com")
	h.requireView("Save time entry on #1001 and email the notes?", "Status: Assigned → Completed",
		"Emails the notes to: cc a@example.com", "Save and email")
	h.key("y")

	if len(h.svc.timeReqs) != 1 {
		t.Fatalf("time entry requests = %d\n%s", len(h.svc.timeReqs), h.view())
	}
	r := h.svc.timeReqs[0]
	if r.StatusID != 91 || r.LastUpdated != "2026-12-13T10:00:00Z" {
		t.Errorf("status/last updated = %d/%q", r.StatusID, r.LastUpdated)
	}
	if !r.Entry.EmailCc || r.Entry.Cc != "a@example.com" || r.Entry.EmailContact || r.Entry.EmailResources {
		t.Errorf("email = %+v", r.Entry)
	}
	h.requireView("Added 1.25 hrs to #1001, status set to Completed, notes emailed")
}

func TestTimeEntryCcRequiresAddress(t *testing.T) {
	h := openTimeForm(t)
	h.fillTime(0, "10:15 AM", "Done.", "nobody")
	h.requireView("enter Cc addresses like")
	if h.m.timeEntry.step != 1 {
		t.Errorf("moved on with a bad Cc")
	}
}

func TestTimeEntryFailures(t *testing.T) {
	t.Run("changed ticket keeps the draft", func(t *testing.T) {
		h := openTimeForm(t)
		h.svc.timeErr = psa.ErrTicketChanged
		h.fillTime(1, "10:15 AM", "Keep me", "")
		h.key("y")
		h.requireView("ticket was changed since you opened it", "your entry is kept")
		h.key("T")
		if v := h.m.timeEntry.values; v == nil || v.notes != "Keep me" || v.end != "10:15 AM" || v.statusID != 91 {
			t.Errorf("draft not restored: %+v", v)
		}
	})
	t.Run("status not changed drops the draft", func(t *testing.T) {
		h := openTimeForm(t)
		h.svc.timeErr = &psa.StatusNotChangedError{TimeEntryID: 555, Err: errors.New("status not allowed")}
		h.fillTime(1, "10:15 AM", "Partial", "")
		h.key("y")
		h.requireView("time entry 555 was added, but the status was not changed")
		h.key("T")
		if v := h.m.timeEntry.values; v == nil || v.notes != "" {
			t.Errorf("draft kept after the time entry was created: %+v", v)
		}
	})
	t.Run("cancel keeps the draft", func(t *testing.T) {
		h := openTimeForm(t)
		h.fillTime(0, "10:15 AM", "Later", "")
		h.key("n")
		if len(h.svc.timeReqs) != 0 || h.m.screen != scrDetail {
			t.Fatalf("cancel sent %d requests, screen = %v", len(h.svc.timeReqs), h.m.screen)
		}
		h.requireView("Not saved; your entry is kept")
		h.key("T")
		if v := h.m.timeEntry.values; v == nil || v.notes != "Later" {
			t.Errorf("draft not restored: %+v", v)
		}
	})
}

func TestTimeEntrySmallWindow(t *testing.T) {
	h := openTimeForm(t)
	h.send(tea.WindowSizeMsg{Width: 80, Height: 24})
	h.key("esc")
	h.key("T")
	// The right column is taller than the left; none of it may be cut off.
	h.requireView("Add notes to:", "Discussion", "Internal", "Resolution")
	lines := strings.Split(h.view(), "\n")
	if len(lines) > 24 {
		t.Errorf("view is %d lines at 80x24", len(lines))
	}
	for i, line := range lines {
		if w := lipgloss.Width(line); w > 80 {
			t.Errorf("line %d is %d wide at 80 columns: %q", i, w, line)
		}
	}
}

func TestParseEntryDate(t *testing.T) {
	want := time.Date(2026, 12, 14, 0, 0, 0, 0, time.Local)
	for _, s := range []string{"Mon 12/14/2026", "12/14/2026", " 2026-12-14 "} {
		got, err := parseEntryDate(s)
		if err != nil || !got.Equal(want) {
			t.Errorf("parseEntryDate(%q) = %v, %v", s, got, err)
		}
	}
	for _, s := range []string{"", "tomorrow", "14/12/2026", "Mon"} {
		if _, err := parseEntryDate(s); err == nil {
			t.Errorf("parseEntryDate(%q) accepted", s)
		}
	}
}

func TestParseClock(t *testing.T) {
	tests := []struct {
		in       string
		h, m     int
		hasError bool
	}{
		{"6:51 AM", 6, 51, false},
		{"6:51am", 6, 51, false},
		{"18:51", 18, 51, false},
		{"12:00 PM", 12, 0, false},
		{"12:30 AM", 0, 30, false},
		{"9 pm", 21, 0, false},
		{"930", 9, 30, false},
		{"930am", 9, 30, false},
		{"930 PM", 21, 30, false},
		{"0930", 9, 30, false},
		{"1430", 14, 30, false},
		{"1200pm", 12, 0, false},
		{"1230am", 0, 30, false},
		{"14", 14, 0, false},
		{"9", 9, 0, false},
		{"960", 0, 0, true},
		{"2500", 0, 0, true},
		{"12345", 0, 0, true},
		{"1430pm", 0, 0, true},
		{"25:00", 0, 0, true},
		{"", 0, 0, true},
	}
	for _, tt := range tests {
		h, m, err := parseClock(tt.in)
		if (err != nil) != tt.hasError || h != tt.h || m != tt.m {
			t.Errorf("parseClock(%q) = %d, %d, %v", tt.in, h, m, err)
		}
	}
}

func TestEntrySpan(t *testing.T) {
	from, to, err := entrySpan("12/14/2026", "11:00 PM", "1:00 AM", true)
	if err != nil || to.Sub(from) != 2*time.Hour || to.Day() != 15 {
		t.Errorf("overnight = %v..%v, %v", from, to, err)
	}
	if _, _, err := entrySpan("12/14/2026", "11:00 PM", "1:00 AM", false); err == nil {
		t.Error("end before start accepted without overnight")
	}
	if _, _, err := entrySpan("12/14/2026", "9:00 AM", "10:00 AM", true); err == nil {
		t.Error("25-hour overnight entry accepted")
	}
	v := &timeValues{date: "12/14/2026", start: "9:00 AM", end: "9:15 AM", deduct: "0.25"}
	if _, err := actualHours(v); err == nil {
		t.Error("deducting the whole entry accepted")
	}
	v.deduct = "0.1"
	if h, err := actualHours(v); err != nil || formatHours(h) != "0.15" {
		t.Errorf("actualHours = %v, %v", h, err)
	}
}
