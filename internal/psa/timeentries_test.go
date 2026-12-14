package psa

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// captured is one request a capture server received.
type captured struct {
	method, path string
	query        map[string][]string
	body         map[string]any
}

// captureServer records the last request and answers with status and resp.
func captureServer(t *testing.T, status int, resp string) (*Client, *captured) {
	t.Helper()
	got := &captured{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.method, got.path, got.query = r.Method, r.URL.Path, r.URL.Query()
		raw, _ := io.ReadAll(r.Body)
		got.body = nil
		_ = json.Unmarshal(raw, &got.body)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, resp)
	}))
	t.Cleanup(srv.Close)
	c, _ := testClient(t, srv, nil)
	return c, got
}

func assertBody(t *testing.T, body, want map[string]any) {
	t.Helper()
	for k, v := range want {
		got, _ := json.Marshal(body[k])
		exp, _ := json.Marshal(v)
		if string(got) != string(exp) {
			t.Errorf("%s = %s, want %s", k, got, exp)
		}
	}
	if len(body) != len(want) {
		t.Errorf("unexpected fields sent: %v", body)
	}
}

func TestAddTimeEntry(t *testing.T) {
	est := time.FixedZone("EST", -5*60*60)
	base := TimeEntry{
		TicketID: 642539,
		MemberID: 7,
		Start:    time.Date(2026, 12, 13, 9, 15, 30, 999, est),
		End:      time.Date(2026, 12, 13, 10, 0, 0, 0, est),
		Notes:    "Removed the stale Send As permission.",
	}
	common := map[string]any{
		"chargeToId":   float64(642539),
		"chargeToType": "ServiceTicket",
		"member":       map[string]any{"id": float64(7)},
		"timeStart":    "2026-12-13T14:15:30Z",
		"timeEnd":      "2026-12-13T15:00:00Z",
		"notes":        "Removed the stale Send As permission.",
	}
	with := func(extra map[string]any) map[string]any {
		out := map[string]any{}
		for k, v := range common {
			out[k] = v
		}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}

	tests := []struct {
		name  string
		entry func(TimeEntry) TimeEntry
		want  map[string]any
	}{
		{
			name:  "resolution entry, no email",
			entry: func(e TimeEntry) TimeEntry { e.AddToResolution = true; return e },
			want: with(map[string]any{
				"addToResolutionFlag":        true,
				"addToDetailDescriptionFlag": false,
				"addToInternalAnalysisFlag":  false,
				"emailResourceFlag":          false,
				"emailContactFlag":           false,
				"emailCcFlag":                false,
			}),
		},
		{
			name: "every field",
			entry: func(e TimeEntry) TimeEntry {
				e.WorkRoleID, e.WorkTypeID, e.AgreementID, e.LocationID, e.DepartmentID = 3, 5, 8, 1, 2
				e.Billable = "DoNotBill"
				e.DeductHours = 0.25
				e.InternalNotes = "Internal only."
				e.AddToDiscussion, e.AddToInternal = true, true
				e.EmailContact, e.EmailCc, e.Cc = true, true, "a@example.com"
				return e
			},
			want: with(map[string]any{
				"workRole":                   map[string]any{"id": float64(3)},
				"workType":                   map[string]any{"id": float64(5)},
				"agreement":                  map[string]any{"id": float64(8)},
				"location":                   map[string]any{"id": float64(1)},
				"department":                 map[string]any{"id": float64(2)},
				"billableOption":             "DoNotBill",
				"hoursDeduct":                0.25,
				"internalNotes":              "Internal only.",
				"addToDetailDescriptionFlag": true,
				"addToInternalAnalysisFlag":  true,
				"addToResolutionFlag":        false,
				"emailResourceFlag":          false,
				"emailContactFlag":           true,
				"emailCcFlag":                true,
				"emailCc":                    "a@example.com",
			}),
		},
		{
			name: "cc is not sent without emailCc",
			entry: func(e TimeEntry) TimeEntry {
				e.Cc = "a@example.com"
				e.WorkRoleID = 3
				return e
			},
			want: with(map[string]any{
				"workRole":                   map[string]any{"id": float64(3)},
				"addToDetailDescriptionFlag": false,
				"addToInternalAnalysisFlag":  false,
				"addToResolutionFlag":        false,
				"emailResourceFlag":          false,
				"emailContactFlag":           false,
				"emailCcFlag":                false,
			}),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, got := captureServer(t, http.StatusCreated, `{"id":555}`)
			id, err := c.AddTimeEntry(context.Background(), tt.entry(base))
			if err != nil {
				t.Fatal(err)
			}
			if id != 555 {
				t.Errorf("id = %d", id)
			}
			if got.method != http.MethodPost || got.path != "/v4_6_release/apis/3.0/time/entries" {
				t.Errorf("%s %s", got.method, got.path)
			}
			assertBody(t, got.body, tt.want)
		})
	}
}

func TestTimeEntryDefaults(t *testing.T) {
	c, got := captureServer(t, http.StatusOK,
		`{"workRole":{"id":3,"name":"Engineer"},"location":{"id":1,"name":"Main"},"billableOption":"DoNotBill","addToInternalAnalysisFlag":true}`)
	d, err := c.TimeEntryDefaults(context.Background(), 1001, 7, time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if got.method != http.MethodPost || got.path != "/v4_6_release/apis/3.0/time/entries/defaults" {
		t.Errorf("%s %s", got.method, got.path)
	}
	assertBody(t, got.body, map[string]any{
		"chargeToId":   float64(1001),
		"chargeToType": "ServiceTicket",
		"member":       map[string]any{"id": float64(7)},
		"timeStart":    "2026-12-14T09:00:00Z",
	})
	if d.WorkRole == nil || d.WorkRole.ID != 3 || d.Location == nil || d.Location.Name != "Main" ||
		d.WorkType != nil || d.BillableOption != "DoNotBill" || !d.AddToInternalAnalysisFlag {
		t.Errorf("defaults = %+v", d)
	}
}

func TestCompanyAgreements(t *testing.T) {
	c, got := captureServer(t, http.StatusOK, `[{"id":8,"name":"Managed Services"}]`)
	as, err := c.CompanyAgreements(context.Background(), 42)
	if err != nil {
		t.Fatal(err)
	}
	if len(as) != 1 || as[0].ID != 8 {
		t.Errorf("agreements = %+v", as)
	}
	if got.path != "/v4_6_release/apis/3.0/finance/agreements" {
		t.Errorf("path = %s", got.path)
	}
	if cond := got.query["conditions"]; len(cond) != 1 || cond[0] != `company/id = 42 and agreementStatus = "Active"` {
		t.Errorf("conditions = %q", cond)
	}
}
