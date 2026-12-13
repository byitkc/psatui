package psa

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTicketConditions(t *testing.T) {
	tests := []struct {
		name string
		c    Condition
		want string
	}{
		{"mine", MyTicketsCondition("jdoe"), `closedFlag = false and (owner/identifier = "jdoe" or resources contains "jdoe")`},
		{"board", BoardTicketsCondition(12, nil, false), `closedFlag = false and board/id = 12`},
		{"board statuses", BoardTicketsCondition(12, []int{5, 9}, false), `closedFlag = false and board/id = 12 and status/id in (5, 9)`},
		{"board closed ignores open statuses", BoardTicketsCondition(12, []int{5, 9}, true), `closedFlag = true and board/id = 12`},
		{"custom empty", TicketFilter{}.Condition(), `closedFlag = false`},
		{
			"custom all", TicketFilter{BoardID: 3, StatusIDs: []int{5}, PriorityIDs: []int{1, 2}, OwnerIdentifier: "jdoe", Company: " Acme \"Co\" "}.Condition(),
			`closedFlag = false and board/id = 3 and status/id in (5) and priority/id in (1, 2) and owner/identifier = "jdoe" and company/name contains "Acme \"Co\""`,
		},
		{"custom statuses need a board", TicketFilter{StatusIDs: []int{5}}.Condition(), `closedFlag = false`},
		{"custom closed ignores statuses", TicketFilter{BoardID: 3, StatusIDs: []int{5}, Closed: true}.Condition(), `closedFlag = true and board/id = 3`},
		{"search number", SearchCondition(" 4521 "), `id = 4521`},
		{"search #number", SearchCondition("#4521"), `id = 4521`},
		{"search text", SearchCondition("printer"), `summary contains "printer" or company/name contains "printer"`},
		{"search quote escaped", SearchCondition(`O"Brien`), `summary contains "O\"Brien" or company/name contains "O\"Brien"`},
		{"search zero is text", SearchCondition("0"), `summary contains "0" or company/name contains "0"`},
		{"search empty", SearchCondition("  "), ``},
	}
	for _, tt := range tests {
		if got := tt.c.String(); got != tt.want {
			t.Errorf("%s:\n got  %s\n want %s", tt.name, got, tt.want)
		}
	}
}

func TestTicketsRequest(t *testing.T) {
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r
		_, _ = w.Write([]byte(`[{"id":5,"summary":"Printer","company":{"id":2,"identifier":"acme","name":"Acme"},"owner":{"id":1,"identifier":"jdoe"},"_info":{"lastUpdated":"2026-12-01T00:00:00Z"}}]`))
	}))
	defer srv.Close()
	c, _ := testClient(t, srv, nil)

	ts, err := c.Tickets(context.Background(), BoardTicketsCondition(3, nil, false), 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(ts) != 1 || ts[0].Company.Name != "Acme" || ts[0].Owner.Identifier != "jdoe" || ts[0].Info.LastUpdated == "" {
		t.Errorf("tickets = %+v", ts)
	}
	q := got.URL.Query()
	if got.URL.Path != "/v4_6_release/apis/3.0/service/tickets" {
		t.Errorf("path = %q", got.URL.Path)
	}
	if q.Get("orderBy") != "id desc" || q.Get("pageSize") != "50" {
		t.Errorf("orderBy = %q, pageSize = %q", q.Get("orderBy"), q.Get("pageSize"))
	}
	if !strings.Contains(q.Get("fields"), "summary") || !strings.Contains(q.Get("fields"), "_info") {
		t.Errorf("fields = %q", q.Get("fields"))
	}
}

func TestTicketNotesSortedOldestFirst(t *testing.T) {
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		_, _ = w.Write([]byte(`[
			{"id":3,"text":"time","timeStart":"2026-12-02T10:00:00Z"},
			{"id":1,"text":"first","detailDescriptionFlag":true,"_info":{"dateEntered":"2026-12-01T09:00:00Z"}},
			{"id":2,"text":"second","internalAnalysisFlag":true,"_info":{"dateEntered":"2026-12-01T12:00:00Z"}}
		]`))
	}))
	defer srv.Close()
	c, _ := testClient(t, srv, nil)

	notes, err := c.TicketNotes(context.Background(), 42)
	if err != nil {
		t.Fatal(err)
	}
	if path != "/v4_6_release/apis/3.0/service/tickets/42/allNotes" {
		t.Errorf("path = %q", path)
	}
	var order []int
	for _, n := range notes {
		order = append(order, n.ID)
	}
	if len(order) != 3 || order[0] != 1 || order[1] != 2 || order[2] != 3 {
		t.Errorf("order = %v, want [1 2 3]", order)
	}
	if notes[0].Kind() != "Discussion" || notes[1].Kind() != "Internal" || notes[2].Kind() != "Time" {
		t.Errorf("kinds = %s %s %s", notes[0].Kind(), notes[1].Kind(), notes[2].Kind())
	}
}
