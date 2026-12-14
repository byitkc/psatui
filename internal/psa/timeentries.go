package psa

import (
	"context"
	"net/http"
	"time"

	"github.com/byitkc/psatui/internal/psa/model"
)

// psaTime formats t as PSA expects: UTC, second precision.
func psaTime(t time.Time) string {
	return t.UTC().Truncate(time.Second).Format("2006-01-02T15:04:05Z")
}

// TimeEntry is a new time entry on a service ticket. Zero IDs and empty
// strings are left out so PSA applies its own defaults.
type TimeEntry struct {
	TicketID    int
	MemberID    int
	Start       time.Time
	End         time.Time
	DeductHours float64

	WorkRoleID   int
	WorkTypeID   int
	AgreementID  int
	LocationID   int
	DepartmentID int
	// Billable is "Billable", "DoNotBill", "NoCharge", or "NoDefault"; "" is
	// left out.
	Billable string

	Notes         string
	InternalNotes string

	AddToDiscussion bool
	AddToInternal   bool
	AddToResolution bool

	EmailContact   bool
	EmailResources bool
	EmailCc        bool
	// Cc is sent only when EmailCc is set.
	Cc string
}

func idRef(id int) map[string]int { return map[string]int{"id": id} }

// AddTimeEntry creates e and returns the new time entry's ID.
func (c *Client) AddTimeEntry(ctx context.Context, e TimeEntry) (int, error) {
	body := map[string]any{
		"chargeToId":                 e.TicketID,
		"chargeToType":               "ServiceTicket",
		"member":                     idRef(e.MemberID),
		"timeStart":                  psaTime(e.Start),
		"timeEnd":                    psaTime(e.End),
		"notes":                      e.Notes,
		"addToDetailDescriptionFlag": e.AddToDiscussion,
		"addToInternalAnalysisFlag":  e.AddToInternal,
		"addToResolutionFlag":        e.AddToResolution,
		"emailResourceFlag":          e.EmailResources,
		"emailContactFlag":           e.EmailContact,
		"emailCcFlag":                e.EmailCc,
	}
	for name, id := range map[string]int{
		"workRole":   e.WorkRoleID,
		"workType":   e.WorkTypeID,
		"agreement":  e.AgreementID,
		"location":   e.LocationID,
		"department": e.DepartmentID,
	} {
		if id != 0 {
			body[name] = idRef(id)
		}
	}
	if e.Billable != "" {
		body["billableOption"] = e.Billable
	}
	if e.DeductHours > 0 {
		body["hoursDeduct"] = e.DeductHours
	}
	if e.InternalNotes != "" {
		body["internalNotes"] = e.InternalNotes
	}
	if e.EmailCc {
		body["emailCc"] = e.Cc
	}
	var out struct {
		ID int `json:"id"`
	}
	if err := c.do(ctx, http.MethodPost, "/time/entries", nil, body, &out); err != nil {
		return 0, err
	}
	return out.ID, nil
}

// TimeEntryDefaults asks PSA for the values it would prefill on a new time
// entry for memberID on ticketID starting at at. It creates nothing.
func (c *Client) TimeEntryDefaults(ctx context.Context, ticketID, memberID int, at time.Time) (model.TimeEntryDefaults, error) {
	body := map[string]any{
		"chargeToId":   ticketID,
		"chargeToType": "ServiceTicket",
		"member":       idRef(memberID),
		"timeStart":    psaTime(at),
	}
	var out model.TimeEntryDefaults
	err := c.do(ctx, http.MethodPost, "/time/entries/defaults", nil, body, &out)
	return out, err
}

// TimeEntrySetup is everything the time entry form needs.
type TimeEntrySetup struct {
	WorkRoles   []model.Named
	WorkTypes   []model.Named
	Locations   []model.Named
	Departments []model.Named
	Agreements  []model.Named
	Members     []model.Member
	// Statuses are the ticket board's active statuses in board order.
	Statuses []model.BoardStatus
	Defaults model.TimeEntryDefaults
}
