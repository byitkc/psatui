package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/byitkc/psatui/internal/paths"
)

// Prefs are UI preferences that persist between runs.
type Prefs struct {
	// NotesNewestFirst orders a ticket's notes and time entries newest first.
	NotesNewestFirst bool `json:"notes_newest_first"`
	// BoardStatuses maps a board ID to the status IDs last selected for it.
	// An empty list means all open statuses. A board that is absent has no
	// remembered selection, so opening it asks for one.
	BoardStatuses map[int][]int `json:"board_statuses,omitempty"`
	// HiddenBoards are board IDs left out of the board list and the filter
	// editor. Saved filters and psatui --board can still open them.
	HiddenBoards []int `json:"hidden_boards,omitempty"`
}

const prefsFile = "prefs.json"

// PrefsFile loads and saves Prefs in the state directory.
type PrefsFile struct{}

// Load returns saved preferences; a missing file is the zero Prefs.
func (PrefsFile) Load() (Prefs, error) {
	var p Prefs
	path, err := paths.StateFile(prefsFile)
	if err != nil {
		return p, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, fmt.Errorf("read preferences: %w", err)
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return Prefs{}, fmt.Errorf("parse %s: %w", path, err)
	}
	return p, nil
}

// Save writes p.
func (PrefsFile) Save(p Prefs) error {
	path, err := paths.StateFile(prefsFile)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return fmt.Errorf("encode preferences: %w", err)
	}
	return paths.WriteFile(path, data)
}
