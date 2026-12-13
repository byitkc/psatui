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
