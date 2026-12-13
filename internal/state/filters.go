// Package state persists user state (not cache, not customer data) in the
// state directory.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"

	"github.com/byitkc/psatui/internal/paths"
)

// ViewKind is the source of a ticket list.
type ViewKind string

const (
	ViewMine   ViewKind = "mine"
	ViewBoard  ViewKind = "board"
	ViewSearch ViewKind = "search"
)

// View describes which tickets a list shows.
type View struct {
	Kind      ViewKind `json:"kind"`
	BoardID   int      `json:"board_id,omitempty"`
	BoardName string   `json:"board_name,omitempty"`
	// StatusIDs limits a board view to these statuses; empty means all open
	// statuses. StatusNames is kept for the title.
	StatusIDs   []int    `json:"status_ids,omitempty"`
	StatusNames []string `json:"status_names,omitempty"`
	// Closed shows a board's closed tickets instead of its open ones.
	Closed bool   `json:"closed,omitempty"`
	Query  string `json:"query,omitempty"`
}

// maxStatusTitle is the longest status list shown in a title before it is
// summarized as a count.
const maxStatusTitle = 40

// Title is a short human description of the view.
func (v View) Title() string {
	switch v.Kind {
	case ViewBoard:
		title := "Board: " + v.BoardName
		if v.Closed {
			return title + " · Closed"
		}
		if names := strings.Join(v.StatusNames, ", "); names != "" {
			if len(names) > maxStatusTitle {
				names = strconv.Itoa(len(v.StatusNames)) + " statuses"
			}
			title += " · " + names
		}
		return title
	case ViewSearch:
		return "Search: " + v.Query
	default:
		return "My tickets"
	}
}

// Filter is a named, saved View.
type Filter struct {
	Name string `json:"name"`
	View
}

const filtersFile = "filters.json"

// Filters loads and saves saved filters in the state directory.
type Filters struct{}

// Load returns saved filters; a missing file is an empty list.
func (Filters) Load() ([]Filter, error) {
	path, err := paths.StateFile(filtersFile)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read saved filters: %w", err)
	}
	var fs []Filter
	if err := json.Unmarshal(data, &fs); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return fs, nil
}

// Save replaces the saved filters.
func (Filters) Save(fs []Filter) error {
	path, err := paths.StateFile(filtersFile)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(fs, "", "  ")
	if err != nil {
		return fmt.Errorf("encode saved filters: %w", err)
	}
	return paths.WriteFile(path, data)
}

// Upsert returns fs with f added, replacing any filter with the same name.
func Upsert(fs []Filter, f Filter) []Filter {
	out := make([]Filter, 0, len(fs)+1)
	for _, existing := range fs {
		if existing.Name != f.Name {
			out = append(out, existing)
		}
	}
	return append(out, f)
}

// Remove returns fs without the filter named name.
func Remove(fs []Filter, name string) []Filter {
	out := make([]Filter, 0, len(fs))
	for _, f := range fs {
		if f.Name != name {
			out = append(out, f)
		}
	}
	return out
}
