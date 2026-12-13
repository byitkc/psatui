// Package theme holds every lipgloss style PSATUI uses. Styles are built for a
// light or dark terminal background; the root model rebuilds them when
// Bubble Tea reports the background color.
package theme

import (
	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/table"
	"charm.land/lipgloss/v2"
)

// Styles is the full set of styles for one background.
type Styles struct {
	IsDark bool

	Title    lipgloss.Style
	Subtitle lipgloss.Style
	Muted    lipgloss.Style
	Error    lipgloss.Style
	Success  lipgloss.Style
	Label    lipgloss.Style
	Heading  lipgloss.Style
	Note     lipgloss.Style
	Box      lipgloss.Style

	Table table.Styles
	Help  help.Styles
}

// New builds styles for a dark (isDark) or light background.
func New(isDark bool) Styles {
	ld := lipgloss.LightDark(isDark)
	accent := ld(lipgloss.Color("#5A3FC0"), lipgloss.Color("#9F87FF"))
	muted := ld(lipgloss.Color("#6B6B6B"), lipgloss.Color("#9A9A9A"))
	errC := ld(lipgloss.Color("#B00020"), lipgloss.Color("#FF6B6B"))
	okC := ld(lipgloss.Color("#1B7F3B"), lipgloss.Color("#5FD38D"))
	selFg := ld(lipgloss.Color("#FFFFFF"), lipgloss.Color("#1A1A1A"))

	tbl := table.DefaultStyles()
	tbl.Header = tbl.Header.
		BorderStyle(lipgloss.NormalBorder()).
		BorderForeground(muted).
		BorderBottom(true).
		Bold(true)
	tbl.Selected = tbl.Selected.Foreground(selFg).Background(accent).Bold(false)

	return Styles{
		IsDark:   isDark,
		Title:    lipgloss.NewStyle().Bold(true).Foreground(accent),
		Subtitle: lipgloss.NewStyle().Foreground(muted),
		Muted:    lipgloss.NewStyle().Foreground(muted),
		Error:    lipgloss.NewStyle().Foreground(errC),
		Success:  lipgloss.NewStyle().Foreground(okC),
		Label:    lipgloss.NewStyle().Foreground(muted),
		Heading:  lipgloss.NewStyle().Bold(true).Foreground(accent),
		Note:     lipgloss.NewStyle().PaddingLeft(2),
		Box:      lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(accent).Padding(0, 1),
		Table:    tbl,
		Help:     help.DefaultStyles(isDark),
	}
}
