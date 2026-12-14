package tui

import (
	"regexp"
	"strings"

	"charm.land/glamour/v2"
	"charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	xansi "github.com/charmbracelet/x/ansi"

	"github.com/byitkc/psatui/internal/psa/model"
)

// markdownHint matches text that is clearly Markdown: backslash-escaped
// punctuation (PSA escapes Markdown notes this way), headings, code fences,
// bold, and inline links. A bare "- item" line is not enough, so plain notes
// using work-log markers render verbatim.
var markdownHint = regexp.MustCompile(
	"(?m)" +
		`\\[\\*_#()\[\]>~!.+{}|-]` + // escaped punctuation
		"|^#{1,6} \\S" + // heading
		"|^```" + // code fence
		`|\*\*[^*\n]+\*\*` + // bold
		`|\[[^\]\n]+\]\(https?://`, // link
)

// isMarkdown reports whether a note should be rendered as Markdown: PSA flags
// it, or its text has unmistakable Markdown.
func isMarkdown(n model.Note) bool {
	return n.IsMarkdownFlag || markdownHint.MatchString(n.Text)
}

// markdownRenderer renders Markdown with glamour, rebuilding its renderer only
// when the width or background changes.
type markdownRenderer struct {
	width  int
	isDark bool
	r      *glamour.TermRenderer
}

func markdownStyle(isDark bool) ansi.StyleConfig {
	cfg := styles.LightStyleConfig
	if isDark {
		cfg = styles.DarkStyleConfig
	}
	// The note box and timeline provide their own spacing.
	zero := uint(0)
	cfg.Document.Margin = &zero
	cfg.Document.BlockPrefix = ""
	cfg.Document.BlockSuffix = ""
	return cfg
}

// render returns text rendered as Markdown at width, or text unchanged if
// rendering fails.
func (m *markdownRenderer) render(text string, width int, isDark bool) string {
	width = max(width, 10)
	if m.r == nil || m.width != width || m.isDark != isDark {
		r, err := glamour.NewTermRenderer(
			glamour.WithStyles(markdownStyle(isDark)),
			glamour.WithWordWrap(width),
			// PSA shows every newline in a note as a line break, so a
			// paragraph's lines must not be joined (Markdown soft breaks).
			glamour.WithPreservedNewLines(),
		)
		if err != nil {
			return text
		}
		m.r, m.width, m.isDark = r, width, isDark
	}
	out, err := m.r.Render(text)
	if err != nil {
		return text
	}
	return trimRendered(out)
}

// trimRendered drops glamour's blank leading/trailing lines and the styled
// space padding at the end of each line, keeping colors intact.
func trimRendered(out string) string {
	lines := strings.Split(out, "\n")
	for i, l := range lines {
		visible := strings.TrimRight(xansi.Strip(l), " ")
		if visible == "" {
			lines[i] = ""
			continue
		}
		lines[i] = xansi.Truncate(l, xansi.StringWidth(visible), "") + "\x1b[m"
	}
	for len(lines) > 0 && lines[0] == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}
