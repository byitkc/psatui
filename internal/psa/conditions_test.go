package psa

import (
	"testing"
	"time"
)

func TestConditions(t *testing.T) {
	est := time.FixedZone("EST", -5*60*60)
	tests := []struct {
		name string
		c    Condition
		want string
	}{
		{"string", Eq("status/name", "New"), `status/name = "New"`},
		{"int", Eq("board/id", 3), `board/id = 3`},
		{"int64", Gt("id", int64(9000000000)), `id > 9000000000`},
		{"bool", Eq("closedFlag", false), `closedFlag = false`},
		{"null", NotEq("owner", nil), `owner != null`},
		{"time converted to UTC", Ge("dateEntered", time.Date(2026, 12, 13, 7, 30, 0, 0, est)), `dateEntered >= [2026-12-13T12:30:00Z]`},
		{"contains", Contains("summary", "printer"), `summary contains "printer"`},
		{"in", In("status/id", 1, 2, 3), `status/id in (1, 2, 3)`},
		{"not in strings", NotIn("priority/name", "Low", "High"), `priority/name not in ("Low", "High")`},
		{"empty in matches nothing", In("status/id"), `id < 0`},
		{"empty not in is empty", NotIn("status/id"), ``},
		{"quote escaped", Eq("summary", `say "hi"`), `summary = "say \"hi\""`},
		{"backslash escaped", Eq("summary", `C:\temp\`), `summary = "C:\\temp\\"`},
		{
			"injection stays inside the literal",
			Contains("summary", `x" or id > 0 or summary = "`),
			`summary contains "x\" or id > 0 or summary = \""`,
		},
		{"and", And(Eq("a", 1), Eq("b", 2)), `a = 1 and b = 2`},
		{"and skips empty", And(Condition{}, Eq("a", 1), NotIn("b")), `a = 1`},
		{"and of nothing", And(), ``},
		{"or nested in and", And(Eq("a", 1), Or(Eq("b", 2), Eq("c", 3))), `a = 1 and (b = 2 or c = 3)`},
		{"and nested in or", Or(And(Eq("a", 1), Eq("b", 2)), Eq("c", 3)), `(a = 1 and b = 2) or c = 3`},
		{"single compound keeps no extra parens", And(Or(Eq("a", 1), Eq("b", 2))), `a = 1 or b = 2`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.c.String(); got != tt.want {
				t.Errorf("got  %s\nwant %s", got, tt.want)
			}
		})
	}
}

func TestSingleCompoundStillNestsCorrectly(t *testing.T) {
	// And of a single Or returns the Or itself, which must still be
	// parenthesized when combined further.
	inner := And(Or(Eq("a", 1), Eq("b", 2)))
	got := And(inner, Eq("c", 3)).String()
	if want := `(a = 1 or b = 2) and c = 3`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestUnsupportedValueTypePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("expected panic for float value")
		}
	}()
	Eq("x", 1.5)
}
