package psa

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// psaTime formats t as PSA expects: UTC, second precision.
func psaTime(t time.Time) string {
	return t.UTC().Truncate(time.Second).Format("2006-01-02T15:04:05Z")
}

// ResolutionTimeEntry is a time entry on a service ticket that is added to the
// ticket's resolution. It never emails anyone.
type ResolutionTimeEntry struct {
	TicketID int
	MemberID int
	Start    time.Time
	End      time.Time
	Notes    string
}

// AddResolutionTimeEntry creates e and returns the new time entry's ID.
func (c *Client) AddResolutionTimeEntry(ctx context.Context, e ResolutionTimeEntry) (int, error) {
	body := map[string]any{
		"chargeToId":                 e.TicketID,
		"chargeToType":               "ServiceTicket",
		"member":                     map[string]int{"id": e.MemberID},
		"timeStart":                  psaTime(e.Start),
		"timeEnd":                    psaTime(e.End),
		"notes":                      e.Notes,
		"addToResolutionFlag":        true,
		"addToDetailDescriptionFlag": false,
		"addToInternalAnalysisFlag":  false,
		"emailResourceFlag":          false,
		"emailContactFlag":           false,
		"emailCcFlag":                false,
	}
	var out struct {
		ID int `json:"id"`
	}
	if err := c.do(ctx, http.MethodPost, "/time/entries", nil, body, &out); err != nil {
		return 0, err
	}
	return out.ID, nil
}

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

// PartialCloseError means the resolution time entry was added but the status
// could not be changed.
type PartialCloseError struct {
	TimeEntryID int
	Err         error
}

func (e *PartialCloseError) Error() string {
	return fmt.Sprintf("time entry %d was added, but the status was not changed: %v", e.TimeEntryID, e.Err)
}

func (e *PartialCloseError) Unwrap() error { return e.Err }
