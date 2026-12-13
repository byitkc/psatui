// Package app wires config, the PSA client, and the lookup cache into the
// Session the TUI talks to.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"

	"github.com/byitkc/psatui/internal/config"
	"github.com/byitkc/psatui/internal/psa"
	"github.com/byitkc/psatui/internal/psa/model"
	"github.com/byitkc/psatui/internal/store"
)

// ticketLimit caps list views; PSA lists are newest first.
const ticketLimit = 500

// Session is a connected, authenticated PSA session.
type Session struct {
	cfg      config.Config
	codebase string
	client   *psa.Client
	store    *store.Store
	lookups  *store.Lookups
	me       model.Member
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
		cfg:      cfg,
		codebase: ci.Codebase,
		client:   client,
		store:    st,
		lookups:  store.NewLookups(st, client),
		me:       me,
	}, nil
}

// Me returns the member the API keys belong to.
func (s *Session) Me() model.Member { return s.me }

// MyTickets returns open tickets owned by or assigned to the current member.
func (s *Session) MyTickets(ctx context.Context) ([]model.Ticket, error) {
	return s.client.Tickets(ctx, psa.MyTicketsCondition(s.me.Identifier), ticketLimit)
}

// BoardTickets returns open tickets on a board.
func (s *Session) BoardTickets(ctx context.Context, boardID int) ([]model.Ticket, error) {
	return s.client.Tickets(ctx, psa.BoardTicketsCondition(boardID), ticketLimit)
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
	return TicketURL(s.cfg.Site, s.codebase, s.cfg.CompanyID, id)
}

// TicketURL builds the PSA web link for a ticket. It uses the web site (not
// the API host) and the company's codebase, falling back to v4_6_release.
func TicketURL(site, codebase, companyID string, id int) string {
	cb := strings.Trim(codebase, "/")
	if cb == "" {
		cb = "v4_6_release"
	}
	q := url.Values{}
	q.Set("service_recid", strconv.Itoa(id))
	q.Set("companyName", companyID)
	return "https://" + site + "/" + cb + "/services/system_io/Service/fv_sr100_request.rpt?" + q.Encode()
}
