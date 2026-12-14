// Package model holds hand-written PSA API structs containing only the fields
// PSATUI uses. Requests must ask for these fields with `fields=`.
package model

import "strings"

// Named is a record identified by id and name: boards and board types,
// subtypes, and items.
type Named struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// BoardStatus is a status on a service board.
type BoardStatus struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	SortOrder    int    `json:"sortOrder"`
	ClosedStatus bool   `json:"closedStatus"`
	DefaultFlag  bool   `json:"defaultFlag"`
}

// Priority is a service ticket priority.
type Priority struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	SortOrder   int    `json:"sortOrder"`
	DefaultFlag bool   `json:"defaultFlag"`
	Color       string `json:"color"`
}

// Member is a PSA member (user).
type Member struct {
	ID         int    `json:"id"`
	Identifier string `json:"identifier"`
	FirstName  string `json:"firstName"`
	LastName   string `json:"lastName"`
}

// Name returns "First Last", falling back to the identifier.
func (m Member) Name() string {
	if name := strings.TrimSpace(m.FirstName + " " + m.LastName); name != "" {
		return name
	}
	return m.Identifier
}

// SystemInfo is the response of GET /system/info.
type SystemInfo struct {
	Version        string `json:"version"`
	IsCloud        bool   `json:"isCloud"`
	CloudRegion    string `json:"cloudRegion"`
	ServerTimeZone string `json:"serverTimeZone"`
}

// Ref is a reference to another record as PSA embeds it (board, status,
// company, member, ...). Members carry Identifier; most others carry Name.
type Ref struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	Identifier string `json:"identifier,omitempty"`
}

// Label returns Name, falling back to Identifier.
func (r Ref) Label() string {
	if r.Name != "" {
		return r.Name
	}
	return r.Identifier
}

// Info is PSA's _info audit block.
type Info struct {
	DateEntered string `json:"dateEntered"`
	EnteredBy   string `json:"enteredBy"`
	LastUpdated string `json:"lastUpdated"`
	UpdatedBy   string `json:"updatedBy"`
}

// Ticket is a service ticket.
type Ticket struct {
	ID          int    `json:"id"`
	Summary     string `json:"summary"`
	Board       Ref    `json:"board"`
	Status      Ref    `json:"status"`
	Company     Ref    `json:"company"`
	ContactName string `json:"contactName"`
	Priority    Ref    `json:"priority"`
	Owner       *Ref   `json:"owner"`
	Type        *Ref   `json:"type"`
	SubType     *Ref   `json:"subType"`
	Item        *Ref   `json:"item"`
	// Resources is PSA's comma-separated list of assigned member identifiers.
	Resources  string `json:"resources"`
	ClosedFlag bool   `json:"closedFlag"`
	Info       Info   `json:"_info"`

	// Detail-only fields (single ticket GET).
	Agreement           *Ref   `json:"agreement"`
	WorkRole            *Ref   `json:"workRole"`
	WorkType            *Ref   `json:"workType"`
	Location            *Ref   `json:"location"`
	Department          *Ref   `json:"department"`
	Contact             *Ref   `json:"contact"`
	ContactEmailAddress string `json:"contactEmailAddress"`
}

// TimeEntryDefaults is PSA's suggested values for a new time entry.
type TimeEntryDefaults struct {
	WorkRole                   *Ref   `json:"workRole"`
	WorkType                   *Ref   `json:"workType"`
	Agreement                  *Ref   `json:"agreement"`
	Location                   *Ref   `json:"location"`
	Department                 *Ref   `json:"department"`
	BillableOption             string `json:"billableOption"`
	AddToDetailDescriptionFlag bool   `json:"addToDetailDescriptionFlag"`
	AddToInternalAnalysisFlag  bool   `json:"addToInternalAnalysisFlag"`
	AddToResolutionFlag        bool   `json:"addToResolutionFlag"`
	EmailCc                    string `json:"emailCc"`
}

// Note is an entry from a ticket's allNotes: a note or a time entry.
type Note struct {
	ID                    int    `json:"id"`
	NoteType              string `json:"noteType"`
	Text                  string `json:"text"`
	DetailDescriptionFlag bool   `json:"detailDescriptionFlag"`
	InternalAnalysisFlag  bool   `json:"internalAnalysisFlag"`
	ResolutionFlag        bool   `json:"resolutionFlag"`
	IsMarkdownFlag        bool   `json:"isMarkdownFlag"`
	TimeStart             string `json:"timeStart"`
	TimeEnd               string `json:"timeEnd"`
	OriginalAuthor        string `json:"originalAuthor"`
	Member                *Ref   `json:"member"`
	Contact               *Ref   `json:"contact"`
	Info                  Info   `json:"_info"`
}

// Author returns who wrote the note.
func (n Note) Author() string {
	switch {
	case n.Member != nil && n.Member.Label() != "":
		return n.Member.Label()
	case n.Contact != nil && n.Contact.Label() != "":
		return n.Contact.Label()
	}
	return n.OriginalAuthor
}

// IsTimeEntry reports whether the note came from a time entry.
func (n Note) IsTimeEntry() bool {
	return n.TimeStart != ""
}

// Kind returns a short label for the note type.
func (n Note) Kind() string {
	switch {
	case n.IsTimeEntry():
		return "Time"
	case n.ResolutionFlag:
		return "Resolution"
	case n.InternalAnalysisFlag:
		return "Internal"
	default:
		return "Discussion"
	}
}

// When returns the note's timestamp: time entry start, else date entered.
func (n Note) When() string {
	if n.TimeStart != "" {
		return n.TimeStart
	}
	return n.Info.DateEntered
}
