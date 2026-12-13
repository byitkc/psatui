// Package state persists user state (not cache, not customer data) in the
// state directory.
package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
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
	// ViewCustom is a filter built in the filter editor.
	ViewCustom ViewKind = "custom"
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

	// Custom filter fields (ViewCustom). BoardID 0 means any board.
	PriorityIDs     []int    `json:"priority_ids,omitempty"`
	PriorityNames   []string `json:"priority_names,omitempty"`
	OwnerIdentifier string   `json:"owner_identifier,omitempty"`
	OwnerName       string   `json:"owner_name,omitempty"`
	Company         string   `json:"company,omitempty"`
}

// summarizeNames joins names, or counts them when the list is too long.
func summarizeNames(names []string, noun string) string {
	s := strings.Join(names, ", ")
	if len(s) > maxStatusTitle {
		return strconv.Itoa(len(names)) + " " + noun
	}
	return s
}

func (v View) customTitle() string {
	parts := []string{"All boards"}
	if v.BoardID > 0 {
		parts[0] = v.BoardName
	}
	if !v.Closed && len(v.StatusNames) > 0 {
		parts = append(parts, summarizeNames(v.StatusNames, "statuses"))
	}
	if len(v.PriorityNames) > 0 {
		parts = append(parts, summarizeNames(v.PriorityNames, "priorities"))
	}
	if v.OwnerIdentifier != "" {
		owner := v.OwnerName
		if owner == "" {
			owner = v.OwnerIdentifier
		}
		parts = append(parts, "Owner: "+owner)
	}
	if v.Company != "" {
		parts = append(parts, `Company: "`+v.Company+`"`)
	}
	if v.Closed {
		parts = append(parts, "Closed")
	} else {
		parts = append(parts, "Open")
	}
	return "Filter: " + strings.Join(parts, " · ")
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
		if len(v.StatusNames) > 0 {
			title += " · " + summarizeNames(v.StatusNames, "statuses")
		}
		return title
	case ViewCustom:
		return v.customTitle()
	case ViewSearch:
		return "Search: " + v.Query
	default:
		return "My tickets"
	}
}

// Filter is a named, saved View. Starred filters are listed first.
type Filter struct {
	Name    string `json:"name"`
	Starred bool   `json:"starred,omitempty"`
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
	return starredFirst(fs), nil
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
// A replaced filter keeps its star and position.
func Upsert(fs []Filter, f Filter) []Filter {
	return Replace(fs, f.Name, f)
}

// ToggleStar stars or unstars the filter named name. Starred filters move to
// the top; the rest keep their order.
func ToggleStar(fs []Filter, name string) []Filter {
	out := slices.Clone(fs)
	for i := range out {
		if out[i].Name == name {
			out[i].Starred = !out[i].Starred
		}
	}
	return starredFirst(out)
}

// starredFirst stably moves starred filters ahead of the others.
func starredFirst(fs []Filter) []Filter {
	slices.SortStableFunc(fs, func(a, b Filter) int {
		switch {
		case a.Starred == b.Starred:
			return 0
		case a.Starred:
			return -1
		}
		return 1
	})
	return fs
}

// Replace returns fs with the filter named old replaced by f in the same
// position and keeping its star, so renaming a filter keeps its place in the
// list. Any other filter already named f.Name is dropped. f is appended if old
// is missing.
func Replace(fs []Filter, old string, f Filter) []Filter {
	out := make([]Filter, 0, len(fs)+1)
	placed := false
	for _, existing := range fs {
		switch {
		case existing.Name == old && !placed:
			f.Starred = existing.Starred
			out = append(out, f)
			placed = true
		case existing.Name == f.Name || existing.Name == old:
		default:
			out = append(out, existing)
		}
	}
	if !placed {
		out = append(out, f)
	}
	return out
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
