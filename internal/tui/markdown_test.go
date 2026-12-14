package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/byitkc/psatui/internal/psa/model"
)

// screenshotNote is a Markdown-escaped work-log note as PSA returns it.
const screenshotNote = `- Searched the Exchange Online audit logs in Sumo Logic for the SID.
\*\*\* Office 365 logs in Sumo only go back to 2025-12-01.
- Found a calendar permission removal on the "Chiefs Schedule" calendar \(2026-08-18\).
@ Confirmed the SID belongs to the deleted CWAdmin account.
!!! Several Sumo searches timed out.
... Run the script with -WhatIf, review the results, then run it.`

func TestIsMarkdown(t *testing.T) {
	tests := []struct {
		name string
		note model.Note
		want bool
	}{
		{"psa flag", model.Note{Text: "plain words", IsMarkdownFlag: true}, true},
		{"escaped punctuation", model.Note{Text: screenshotNote}, true},
		{"heading", model.Note{Text: "# Summary\ntext"}, true},
		{"code fence", model.Note{Text: "```\nGet-Mailbox\n```"}, true},
		{"bold", model.Note{Text: "this is **important**"}, true},
		{"link", model.Note{Text: "see [the KB](https://learn.microsoft.com/x)"}, true},
		{"work-log markers only", model.Note{Text: "- Rebooted the server.\n!!! Still offline.\n@ Verified.\n... Check tomorrow."}, false},
		{"windows path", model.Note{Text: `Saved to C:\temp\report.csv`}, false},
		{"email and dashes", model.Note{Text: "Emailed bob@example.com - no reply yet"}, false},
		{"empty", model.Note{}, false},
	}
	for _, tt := range tests {
		if got := isMarkdown(tt.note); got != tt.want {
			t.Errorf("%s: isMarkdown = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestMarkdownRender(t *testing.T) {
	var md markdownRenderer
	for _, dark := range []bool{true, false} {
		out := ansi.Strip(md.render(screenshotNote, 60, dark))
		if strings.Contains(out, `\`) {
			t.Errorf("dark=%v: escapes left in output:\n%s", dark, out)
		}
		for _, want := range []string{"***", "(2026-08-18)", "Chiefs", "-WhatIf"} {
			if !strings.Contains(out, want) {
				t.Errorf("dark=%v: output missing %q:\n%s", dark, want, out)
			}
		}
		lines := strings.Split(out, "\n")
		if strings.TrimSpace(lines[0]) == "" || strings.TrimSpace(lines[len(lines)-1]) == "" {
			t.Errorf("dark=%v: output has leading/trailing blank lines: %q", dark, out)
		}
		for _, line := range lines {
			if w := ansi.StringWidth(line); w > 60 {
				t.Errorf("dark=%v: line %d wide: %q", dark, w, line)
			}
			if strings.HasSuffix(line, " ") {
				t.Errorf("dark=%v: trailing padding left: %q", dark, line)
			}
		}
	}

	bold := ansi.Strip(md.render("this is **important**", 60, true))
	if strings.Contains(bold, "**") || !strings.Contains(bold, "important") {
		t.Errorf("bold not rendered: %q", bold)
	}
}

func TestMarkdownKeepsLineBreaks(t *testing.T) {
	// A Markdown note (it has a heading) whose paragraph lines are separate
	// work-log entries, as PSA shows them.
	note := "### Entra OIDC\n- Provisioned the app registration\n\n" +
		"!!! There are two different MCP deployments in Railway.\n" +
		"-> Reached out to Dustin to clarify the one he wanted to use.\n" +
		"<- He clarified that it's the \"ConnectWise MCP\""
	var md markdownRenderer
	out := ansi.Strip(md.render(note, 100, true))
	for _, want := range []string{
		"!!! There are two different MCP deployments in Railway.",
		"-> Reached out to Dustin to clarify the one he wanted to use.",
		`<- He clarified that it's the "ConnectWise MCP"`,
	} {
		found := false
		for _, line := range strings.Split(out, "\n") {
			if strings.TrimSpace(line) == want {
				found = true
			}
		}
		if !found {
			t.Errorf("%q is not on its own line:\n%s", want, out)
		}
	}
}

func TestDetailRendersMarkdownNotes(t *testing.T) {
	h := newHarness(t, false)
	h.svc.notes = []model.Note{
		{
			Text: "Users report **Send As** errors \\(see below\\).", DetailDescriptionFlag: true, IsMarkdownFlag: true,
			Info: model.Info{DateEntered: "2026-12-02T09:00:00Z"},
		},
		{Text: screenshotNote, TimeStart: "2026-12-02T10:00:00Z"},
		{Text: "- Rebooted the server.\n... Check tomorrow.", TimeStart: "2026-12-02T11:00:00Z"},
	}
	h.key("enter")
	v := h.view()

	if strings.Contains(v, `\(`) || strings.Contains(v, `\*`) || strings.Contains(v, "**Send As**") {
		t.Errorf("markdown escapes or markers left in the view:\n%s", v)
	}
	h.requireView("Send As", "(see below)", "*** Office 365 logs")
	// The plain note keeps its markers exactly as typed.
	h.requireView("- Rebooted the server.", "... Check tomorrow.")
	for i, line := range strings.Split(v, "\n") {
		if w := ansi.StringWidth(line); w > 120 {
			t.Errorf("line %d is %d wide (window 120): %q", i, w, line)
		}
	}
}

func TestDetailScrollsThreeLines(t *testing.T) {
	h := newHarness(t, false)
	h.svc.notes = []model.Note{{Text: strings.Repeat("line\n", 200), TimeStart: "2026-12-02T10:00:00Z"}}
	h.key("enter")
	for _, step := range []struct {
		key  string
		want int
	}{{"down", 3}, {"j", 6}, {"up", 3}, {"k", 0}, {"k", 0}} {
		h.key(step.key)
		if got := h.m.detail.vp.YOffset(); got != step.want {
			t.Errorf("after %s: offset = %d, want %d", step.key, got, step.want)
		}
	}
}
