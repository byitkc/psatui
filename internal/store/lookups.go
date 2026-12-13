package store

import (
	"context"
	"strconv"

	"github.com/byitkc/psatui/internal/psa/model"
)

// LookupClient is the subset of *psa.Client that Lookups needs.
type LookupClient interface {
	Boards(ctx context.Context) ([]model.Named, error)
	BoardStatuses(ctx context.Context, boardID int) ([]model.BoardStatus, error)
	BoardTypes(ctx context.Context, boardID int) ([]model.Named, error)
	BoardSubTypes(ctx context.Context, boardID int) ([]model.Named, error)
	BoardItems(ctx context.Context, boardID int) ([]model.Named, error)
	Priorities(ctx context.Context) ([]model.Priority, error)
	Members(ctx context.Context) ([]model.Member, error)
}

// Lookups serves cached PSA setup data to screens.
type Lookups struct {
	store  *Store
	client LookupClient
}

// NewLookups returns Lookups backed by s and c.
func NewLookups(s *Store, c LookupClient) *Lookups {
	return &Lookups{store: s, client: c}
}

func boardKey(boardID int, sub string) string {
	return "board-" + strconv.Itoa(boardID) + "-" + sub
}

// Boards returns active service boards.
func (l *Lookups) Boards(ctx context.Context) ([]model.Named, error) {
	return Get(ctx, l.store, "boards", l.client.Boards)
}

// BoardStatuses returns a board's active statuses.
func (l *Lookups) BoardStatuses(ctx context.Context, boardID int) ([]model.BoardStatus, error) {
	return Get(ctx, l.store, boardKey(boardID, "statuses"), func(ctx context.Context) ([]model.BoardStatus, error) {
		return l.client.BoardStatuses(ctx, boardID)
	})
}

// BoardTypes returns a board's active types.
func (l *Lookups) BoardTypes(ctx context.Context, boardID int) ([]model.Named, error) {
	return Get(ctx, l.store, boardKey(boardID, "types"), func(ctx context.Context) ([]model.Named, error) {
		return l.client.BoardTypes(ctx, boardID)
	})
}

// BoardSubTypes returns a board's active subtypes.
func (l *Lookups) BoardSubTypes(ctx context.Context, boardID int) ([]model.Named, error) {
	return Get(ctx, l.store, boardKey(boardID, "subtypes"), func(ctx context.Context) ([]model.Named, error) {
		return l.client.BoardSubTypes(ctx, boardID)
	})
}

// BoardItems returns a board's active items.
func (l *Lookups) BoardItems(ctx context.Context, boardID int) ([]model.Named, error) {
	return Get(ctx, l.store, boardKey(boardID, "items"), func(ctx context.Context) ([]model.Named, error) {
		return l.client.BoardItems(ctx, boardID)
	})
}

// Priorities returns ticket priorities.
func (l *Lookups) Priorities(ctx context.Context) ([]model.Priority, error) {
	return Get(ctx, l.store, "priorities", l.client.Priorities)
}

// Members returns active members.
func (l *Lookups) Members(ctx context.Context) ([]model.Member, error) {
	return Get(ctx, l.store, "members", l.client.Members)
}
