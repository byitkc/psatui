package psa

import (
	"context"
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
	return Get[model.Ticket](ctx, c, "/service/tickets/"+strconv.Itoa(id), ticketFields...)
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
		ids := make([]any, len(statusIDs))
		for i, id := range statusIDs {
			ids[i] = id
		}
		status = In("status/id", ids...)
	}
	return And(Eq("closedFlag", closed), Eq("board/id", boardID), status)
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
