// Package app wires config, the PSA client, and the lookup cache into the
// Session the TUI talks to.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"

	"github.com/byitkc/psatui/internal/config"
	"github.com/byitkc/psatui/internal/psa"
	"github.com/byitkc/psatui/internal/psa/model"
	"github.com/byitkc/psatui/internal/store"
)

// ticketLimit caps list views; PSA lists are newest first.
const ticketLimit = 500

// Session is a connected, authenticated PSA session.
type Session struct {
	cfg     config.Config
	client  *psa.Client
	store   *store.Store
	lookups *store.Lookups
	me      model.Member
}

// Connect resolves the company's codebase (cached), builds the client, and
// runs the connection test: GET /system/info, then the current member.
func Connect(ctx context.Context, cfg config.Config, privateKey string, log *slog.Logger) (*Session, error) {
	st := store.New(cfg.CompanyID, cfg.Site, store.DefaultTTL, log)
	ci, err := store.Get(ctx, st, "companyinfo", func(ctx context.Context) (psa.CompanyInfo, error) {
		return psa.DiscoverCompany(ctx, nil, cfg.Site, cfg.CompanyID)
	})
	if err != nil {
		return nil, fmt.Errorf("look up company %q on %s: %w", cfg.CompanyID, cfg.Site, err)
	}
	client, err := psa.New(psa.Options{
		Host:       ci.APIHost(cfg.Site),
		CompanyID:  cfg.CompanyID,
		PublicKey:  cfg.PublicKey,
		PrivateKey: privateKey,
		ClientID:   cfg.ClientID,
		Codebase:   ci.Codebase,
		Logger:     log,
	})
	if err != nil {
		return nil, err
	}
	if _, err := client.SystemInfo(ctx); err != nil {
		return nil, fmt.Errorf("connection test: %w", err)
	}
	me, err := client.CurrentMember(ctx)
	if err != nil {
		return nil, fmt.Errorf("look up your member: %w", err)
	}
	return &Session{
		cfg:     cfg,
		client:  client,
		store:   st,
		lookups: store.NewLookups(st, client),
		me:      me,
	}, nil
}

// Me returns the member the API keys belong to.
func (s *Session) Me() model.Member { return s.me }

// MyTickets returns open tickets owned by or assigned to the current member.
func (s *Session) MyTickets(ctx context.Context) ([]model.Ticket, error) {
	return s.client.Tickets(ctx, psa.MyTicketsCondition(s.me.Identifier), ticketLimit)
}

// BoardTickets returns a board's open tickets (limited to statusIDs when any
// are given) or, when closed is set, its closed tickets.
func (s *Session) BoardTickets(ctx context.Context, boardID int, statusIDs []int, closed bool) ([]model.Ticket, error) {
	return s.client.Tickets(ctx, psa.BoardTicketsCondition(boardID, statusIDs, closed), ticketLimit)
}

// OpenBoardStatuses returns a board's active, non-closed statuses in board
// order (cached).
func (s *Session) OpenBoardStatuses(ctx context.Context, boardID int) ([]model.BoardStatus, error) {
	all, err := s.lookups.BoardStatuses(ctx, boardID)
	if err != nil {
		return nil, err
	}
	return OpenStatuses(all), nil
}

// ClosedBoardStatuses returns a board's active closed statuses in board order
// (cached).
func (s *Session) ClosedBoardStatuses(ctx context.Context, boardID int) ([]model.BoardStatus, error) {
	all, err := s.lookups.BoardStatuses(ctx, boardID)
	if err != nil {
		return nil, err
	}
	closed := make([]model.BoardStatus, 0, len(all))
	for _, st := range all {
		if st.ClosedStatus {
			closed = append(closed, st)
		}
	}
	return closed, nil
}

// CloseTicket adds a resolution time entry for the current member and then
// sets the closed status. It first re-reads the ticket and returns
// psa.ErrTicketChanged if it was updated since r.LastUpdated. If the status
// change fails after the time entry was added, it returns
// *psa.PartialCloseError.
func (s *Session) CloseTicket(ctx context.Context, r psa.CloseTicketRequest) error {
	current, err := s.client.Ticket(ctx, r.TicketID)
	if err != nil {
		return fmt.Errorf("re-read ticket: %w", err)
	}
	if current.Info.LastUpdated != r.LastUpdated {
		return psa.ErrTicketChanged
	}
	entryID, err := s.client.AddResolutionTimeEntry(ctx, psa.ResolutionTimeEntry{
		TicketID: r.TicketID,
		MemberID: s.me.ID,
		Start:    r.Start,
		End:      r.End,
		Notes:    r.Notes,
	})
	if err != nil {
		return fmt.Errorf("add time entry: %w", err)
	}
	if err := s.client.SetTicketStatus(ctx, r.TicketID, r.StatusID); err != nil {
		return &psa.PartialCloseError{TimeEntryID: entryID, Err: err}
	}
	return nil
}

// OpenStatuses drops closed statuses.
func OpenStatuses(all []model.BoardStatus) []model.BoardStatus {
	open := make([]model.BoardStatus, 0, len(all))
	for _, st := range all {
		if !st.ClosedStatus {
			open = append(open, st)
		}
	}
	return open
}

// CustomTickets returns tickets matching a custom filter.
func (s *Session) CustomTickets(ctx context.Context, f psa.TicketFilter) ([]model.Ticket, error) {
	return s.client.Tickets(ctx, f.Condition(), ticketLimit)
}

// Priorities returns ticket priorities (cached).
func (s *Session) Priorities(ctx context.Context) ([]model.Priority, error) {
	return s.lookups.Priorities(ctx)
}

// Members returns active members (cached).
func (s *Session) Members(ctx context.Context) ([]model.Member, error) {
	return s.lookups.Members(ctx)
}

// SearchTickets finds tickets by number, summary, or company name.
func (s *Session) SearchTickets(ctx context.Context, query string) ([]model.Ticket, error) {
	return s.client.Tickets(ctx, psa.SearchCondition(query), ticketLimit)
}

// Ticket returns one ticket.
func (s *Session) Ticket(ctx context.Context, id int) (model.Ticket, error) {
	return s.client.Ticket(ctx, id)
}

// TicketNotes returns a ticket's notes and time entries.
func (s *Session) TicketNotes(ctx context.Context, id int) ([]model.Note, error) {
	return s.client.TicketNotes(ctx, id)
}

// Boards returns active service boards (cached).
func (s *Session) Boards(ctx context.Context) ([]model.Named, error) {
	return s.lookups.Boards(ctx)
}

// ClearCache drops this company's cached lookups.
func (s *Session) ClearCache() error {
	return s.store.Clear()
}

// TicketURL is the PSA web link for a ticket.
func (s *Session) TicketURL(id int) string {
	return TicketURL(s.cfg.Site, s.cfg.CompanyID, id)
}

// TicketURL builds the PSA web link for a ticket on the web site (not the API
// host). v4_6_release routes to the company's current PSA version.
func TicketURL(site, companyID string, id int) string {
	return "https://" + site + "/v4_6_release/services/system_io/Service/fv_sr100_request.rails?service_recid=" +
		strconv.Itoa(id) + "&companyName=" + url.QueryEscape(companyID)
}
