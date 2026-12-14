package psa

import (
	"context"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/byitkc/psatui/internal/psa/model"
)

// ticketFields are the ticket fields the TUI shows.
var ticketFields = []string{
	"id", "summary", "board", "status", "company", "contactName", "priority",
	"owner", "type", "subType", "item", "resources", "closedFlag", "_info",
}

// ticketDetailFields add what the detail view and time entry form need.
var ticketDetailFields = append(slices.Clone(ticketFields),
	"agreement", "workRole", "workType", "location", "department", "contact", "contactEmailAddress")

var noteFields = []string{
	"id", "noteType", "text", "detailDescriptionFlag", "internalAnalysisFlag",
	"resolutionFlag", "timeStart", "timeEnd", "originalAuthor", "member",
	"contact", "isMarkdownFlag", "_info",
}

// Tickets lists service tickets matching cond, newest first, up to limit.
func (c *Client) Tickets(ctx context.Context, cond Condition, limit int) ([]model.Ticket, error) {
	return List[model.Ticket](ctx, c, "/service/tickets", Query{
		Conditions: cond,
		OrderBy:    "id desc",
		Fields:     ticketFields,
		Limit:      limit,
	})
}

// Ticket returns one service ticket.
func (c *Client) Ticket(ctx context.Context, id int) (model.Ticket, error) {
	return Get[model.Ticket](ctx, c, "/service/tickets/"+strconv.Itoa(id), ticketDetailFields...)
}

// TicketNotes returns a ticket's notes and time entries, oldest first.
func (c *Client) TicketNotes(ctx context.Context, id int) ([]model.Note, error) {
	notes, err := List[model.Note](ctx, c, "/service/tickets/"+strconv.Itoa(id)+"/allNotes", Query{
		Fields: noteFields,
	})
	if err != nil {
		return nil, err
	}
	// PSA timestamps are ISO 8601 UTC, so string order is time order.
	sort.SliceStable(notes, func(i, j int) bool { return notes[i].When() < notes[j].When() })
	return notes, nil
}

// MyTicketsCondition matches open tickets owned by or assigned to member.
//
// PSA stores resources as a comma-separated identifier list, so `contains`
// can over-match identifiers that contain another (e.g. "bob" in "bobby").
func MyTicketsCondition(memberIdentifier string) Condition {
	return And(
		Eq("closedFlag", false),
		Or(Eq("owner/identifier", memberIdentifier), Contains("resources", memberIdentifier)),
	)
}

// BoardTicketsCondition matches a board's open tickets, limited to statusIDs
// when any are given, or its closed tickets when closed is set (statusIDs are
// open statuses, so they do not apply then).
func BoardTicketsCondition(boardID int, statusIDs []int, closed bool) Condition {
	var status Condition
	if !closed && len(statusIDs) > 0 {
		status = In("status/id", intsToAny(statusIDs)...)
	}
	return And(Eq("closedFlag", closed), Eq("board/id", boardID), status)
}

// TicketFilter is a custom ticket filter. Zero fields do not filter.
type TicketFilter struct {
	BoardID int
	// StatusIDs are open statuses of BoardID; ignored for closed tickets.
	StatusIDs       []int
	PriorityIDs     []int
	OwnerIdentifier string
	// Company matches company names containing this text.
	Company string
	Closed  bool
}

// Condition is the PSA condition for f.
func (f TicketFilter) Condition() Condition {
	cs := []Condition{Eq("closedFlag", f.Closed)}
	if f.BoardID > 0 {
		cs = append(cs, Eq("board/id", f.BoardID))
		if !f.Closed && len(f.StatusIDs) > 0 {
			cs = append(cs, In("status/id", intsToAny(f.StatusIDs)...))
		}
	}
	if len(f.PriorityIDs) > 0 {
		cs = append(cs, In("priority/id", intsToAny(f.PriorityIDs)...))
	}
	if f.OwnerIdentifier != "" {
		cs = append(cs, Eq("owner/identifier", f.OwnerIdentifier))
	}
	if c := strings.TrimSpace(f.Company); c != "" {
		cs = append(cs, Contains("company/name", c))
	}
	return And(cs...)
}

func intsToAny(ids []int) []any {
	out := make([]any, len(ids))
	for i, id := range ids {
		out[i] = id
	}
	return out
}

// SearchCondition matches a ticket number (all digits, optional leading "#")
// or text in the summary or company name. Closed tickets are included.
// An empty query is the empty condition.
func SearchCondition(query string) Condition {
	q := strings.TrimSpace(query)
	if n, err := strconv.Atoi(strings.TrimPrefix(q, "#")); err == nil && n > 0 {
		return Eq("id", n)
	}
	if q == "" {
		return Condition{}
	}
	return Or(Contains("summary", q), Contains("company/name", q))
}
