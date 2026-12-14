package psa

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// PatchOp is one JSON Patch operation.
type PatchOp struct {
	Op    string `json:"op"`
	Path  string `json:"path"`
	Value any    `json:"value"`
}

// SetTicketStatus sets a ticket's status with a JSON Patch (never PUT).
func (c *Client) SetTicketStatus(ctx context.Context, ticketID, statusID int) error {
	ops := []PatchOp{{Op: "replace", Path: "status", Value: map[string]int{"id": statusID}}}
	return c.do(ctx, http.MethodPatch, "/service/tickets/"+strconv.Itoa(ticketID), nil, ops, nil)
}

// ErrTicketChanged means a ticket was updated after it was loaded, so a change
// was not made to avoid overwriting someone else's update.
var ErrTicketChanged = errors.New("ticket was changed since you opened it")

// CloseTicketRequest closes a ticket with a resolution time entry.
type CloseTicketRequest struct {
	TicketID int
	StatusID int
	// LastUpdated is the ticket's _info.lastUpdated when it was loaded.
	LastUpdated string
	Start       time.Time
	End         time.Time
	Notes       string
}

// TimeEntryRequest adds a time entry and, when StatusID is non-zero, then
// sets the ticket's status (after a conflict check on LastUpdated).
type TimeEntryRequest struct {
	Entry    TimeEntry
	StatusID int
	// LastUpdated is the ticket's _info.lastUpdated when it was loaded.
	LastUpdated string
}

// StatusNotChangedError means the time entry was added but the status could
// not be changed.
type StatusNotChangedError struct {
	TimeEntryID int
	Err         error
}

func (e *StatusNotChangedError) Error() string {
	return fmt.Sprintf("time entry %d was added, but the status was not changed: %v", e.TimeEntryID, e.Err)
}

func (e *StatusNotChangedError) Unwrap() error { return e.Err }
