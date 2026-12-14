// Package keys holds every key binding PSATUI uses and the per-screen help
// groupings.
package keys

import "charm.land/bubbles/v2/key"

// KeyMap is every binding in the app.
type KeyMap struct {
	Quit         key.Binding
	ForceQuit    key.Binding
	Help         key.Binding
	Back         key.Binding
	Select       key.Binding
	Refresh      key.Binding
	Mine         key.Binding
	Boards       key.Binding
	Search       key.Binding
	Filters      key.Binding
	SaveFilter   key.Binding
	DeleteFilter key.Binding
	StarFilter   key.Binding
	HideBoard    key.Binding
	ShowHidden   key.Binding
	Open         key.Binding
	Copy         key.Binding
	ClearCache   key.Binding
	SortNotes    key.Binding
	Toggle       key.Binding
	ToggleAll    key.Binding
	EditStatuses key.Binding
	ToggleClosed key.Binding
	OpenTicket   key.Binding
	NewFilter    key.Binding
	EditFilter   key.Binding
	CloseTicket  key.Binding
	TimeEntry    key.Binding
	Up           key.Binding
	Down         key.Binding
}

// Default returns the app's key bindings.
func Default() KeyMap {
	return KeyMap{
		Quit:         key.NewBinding(key.WithKeys("Q"), key.WithHelp("Q", "quit")),
		ForceQuit:    key.NewBinding(key.WithKeys("ctrl+c"), key.WithHelp("ctrl+c", "quit")),
		Help:         key.NewBinding(key.WithKeys("?"), key.WithHelp("?", "help")),
		Back:         key.NewBinding(key.WithKeys("esc", "backspace", "q"), key.WithHelp("esc/q", "back")),
		Select:       key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "open")),
		Refresh:      key.NewBinding(key.WithKeys("r"), key.WithHelp("r", "refresh")),
		Mine:         key.NewBinding(key.WithKeys("m"), key.WithHelp("m", "my tickets")),
		Boards:       key.NewBinding(key.WithKeys("b"), key.WithHelp("b", "boards")),
		Search:       key.NewBinding(key.WithKeys("/"), key.WithHelp("/", "search")),
		Filters:      key.NewBinding(key.WithKeys("f"), key.WithHelp("f", "saved filters")),
		SaveFilter:   key.NewBinding(key.WithKeys("s"), key.WithHelp("s", "save filter")),
		DeleteFilter: key.NewBinding(key.WithKeys("d"), key.WithHelp("d", "delete filter")),
		StarFilter:   key.NewBinding(key.WithKeys("*"), key.WithHelp("*", "star filter")),
		HideBoard:    key.NewBinding(key.WithKeys("h"), key.WithHelp("h", "hide/unhide board")),
		ShowHidden:   key.NewBinding(key.WithKeys("H"), key.WithHelp("H", "show hidden boards")),
		Open:         key.NewBinding(key.WithKeys("o"), key.WithHelp("o", "open in browser")),
		Copy:         key.NewBinding(key.WithKeys("y"), key.WithHelp("y", "copy link")),
		ClearCache:   key.NewBinding(key.WithKeys("C"), key.WithHelp("C", "clear cache")),
		SortNotes:    key.NewBinding(key.WithKeys("t"), key.WithHelp("t", "toggle note order")),
		Toggle:       key.NewBinding(key.WithKeys("space", "x"), key.WithHelp("space", "toggle")),
		ToggleAll:    key.NewBinding(key.WithKeys("a"), key.WithHelp("a", "all/none")),
		EditStatuses: key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "board statuses")),
		ToggleClosed: key.NewBinding(key.WithKeys("c"), key.WithHelp("c", "open/closed")),
		OpenTicket:   key.NewBinding(key.WithKeys("#"), key.WithHelp("#", "open ticket #")),
		NewFilter:    key.NewBinding(key.WithKeys("F"), key.WithHelp("F", "filter editor")),
		EditFilter:   key.NewBinding(key.WithKeys("e"), key.WithHelp("e", "edit filter")),
		CloseTicket:  key.NewBinding(key.WithKeys("x"), key.WithHelp("x", "close ticket")),
		TimeEntry:    key.NewBinding(key.WithKeys("T"), key.WithHelp("T", "time entry")),
		Up:           key.NewBinding(key.WithKeys("up", "k"), key.WithHelp("↑/k", "up")),
		Down:         key.NewBinding(key.WithKeys("down", "j"), key.WithHelp("↓/j", "down")),
	}
}

// Help is a help.KeyMap for one screen.
type Help struct {
	Short []key.Binding
	Full  [][]key.Binding
}

// ShortHelp implements help.KeyMap.
func (h Help) ShortHelp() []key.Binding { return h.Short }

// FullHelp implements help.KeyMap.
func (h Help) FullHelp() [][]key.Binding { return h.Full }

// ListHelp is the ticket list's help. A board view also lists its status and
// open/closed keys in the short help.
func (k KeyMap) ListHelp(boardView bool) Help {
	short := []key.Binding{k.Select}
	if boardView {
		short = append(short, k.EditStatuses, k.ToggleClosed)
	}
	short = append(short, k.OpenTicket, k.Search, k.Boards, k.Mine, k.Refresh, k.Help, k.Quit)
	return Help{
		Short: short,
		Full: [][]key.Binding{
			{k.Up, k.Down, k.Select, k.OpenTicket, k.Refresh},
			{k.Mine, k.Boards, k.EditStatuses, k.ToggleClosed, k.Search},
			{k.NewFilter, k.Filters, k.SaveFilter},
			{k.Open, k.Copy, k.ClearCache},
			{k.Help, k.Quit},
		},
	}
}

// DetailHelp is the ticket detail's help.
func (k KeyMap) DetailHelp() Help {
	return Help{
		Short: []key.Binding{k.Back, k.CloseTicket, k.TimeEntry, k.SortNotes, k.Refresh, k.Open, k.Copy, k.Help, k.Quit},
		Full: [][]key.Binding{
			{k.Up, k.Down, k.Back},
			{k.CloseTicket, k.TimeEntry, k.SortNotes, k.Refresh, k.Open, k.Copy},
			{k.Help, k.Quit},
		},
	}
}

// PickerHelp is the saved filter picker's help.
func (k KeyMap) PickerHelp() Help {
	short := []key.Binding{k.Select, k.Back, k.StarFilter, k.EditFilter, k.DeleteFilter}
	return Help{Short: short, Full: [][]key.Binding{short}}
}

// BoardPickerHelp is the board picker's help; searching shows the keys that
// work while typing a search.
func (k KeyMap) BoardPickerHelp(searching bool) Help {
	short := []key.Binding{k.Select, k.Search, k.HideBoard, k.ShowHidden, k.Back}
	if searching {
		short = []key.Binding{
			key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "open board")),
			key.NewBinding(key.WithKeys("up", "down"), key.WithHelp("↑/↓", "move")),
			key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "clear search")),
		}
	}
	return Help{Short: short, Full: [][]key.Binding{short}}
}

// StatusPickerHelp is the board status selection's help.
func (k KeyMap) StatusPickerHelp() Help {
	apply := key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "show tickets"))
	short := []key.Binding{k.Toggle, k.ToggleAll, apply, k.Back}
	return Help{Short: short, Full: [][]key.Binding{short}}
}

// PromptHelp is the text prompt's help.
func (k KeyMap) PromptHelp() Help {
	enter := key.NewBinding(key.WithKeys("enter"), key.WithHelp("enter", "confirm"))
	esc := key.NewBinding(key.WithKeys("esc"), key.WithHelp("esc", "cancel"))
	return Help{Short: []key.Binding{enter, esc}, Full: [][]key.Binding{{enter, esc}}}
}
