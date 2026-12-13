package psa

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAddResolutionTimeEntry(t *testing.T) {
	var method, path string
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":555}`))
	}))
	defer srv.Close()
	c, _ := testClient(t, srv, nil)

	est := time.FixedZone("EST", -5*60*60)
	id, err := c.AddResolutionTimeEntry(context.Background(), ResolutionTimeEntry{
		TicketID: 642539,
		MemberID: 7,
		Start:    time.Date(2026, 12, 13, 9, 15, 30, 999, est),
		End:      time.Date(2026, 12, 13, 10, 0, 0, 0, est),
		Notes:    "Removed the stale Send As permission.",
	})
	if err != nil {
		t.Fatal(err)
	}
	if id != 555 {
		t.Errorf("id = %d", id)
	}
	if method != http.MethodPost || path != "/v4_6_release/apis/3.0/time/entries" {
		t.Errorf("%s %s", method, path)
	}
	want := map[string]any{
		"chargeToId":                 float64(642539),
		"chargeToType":               "ServiceTicket",
		"member":                     map[string]any{"id": float64(7)},
		"timeStart":                  "2026-12-13T14:15:30Z",
		"timeEnd":                    "2026-12-13T15:00:00Z",
		"notes":                      "Removed the stale Send As permission.",
		"addToResolutionFlag":        true,
		"addToDetailDescriptionFlag": false,
		"addToInternalAnalysisFlag":  false,
		"emailResourceFlag":          false,
		"emailContactFlag":           false,
		"emailCcFlag":                false,
	}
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

func TestSetTicketStatusUsesJSONPatch(t *testing.T) {
	var method, path, raw string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.Path
		b, _ := io.ReadAll(r.Body)
		raw = string(b)
		_, _ = w.Write([]byte(`{"id":42}`))
	}))
	defer srv.Close()
	c, _ := testClient(t, srv, nil)

	if err := c.SetTicketStatus(context.Background(), 42, 9); err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPatch || path != "/v4_6_release/apis/3.0/service/tickets/42" {
		t.Errorf("%s %s", method, path)
	}
	if want := `[{"op":"replace","path":"status","value":{"id":9}}]`; raw != want {
		t.Errorf("body = %s, want %s", raw, want)
	}
}

func TestPartialCloseErrorUnwraps(t *testing.T) {
	err := error(&PartialCloseError{TimeEntryID: 5, Err: &APIError{StatusCode: 400}})
	var p *PartialCloseError
	if !errors.As(err, &p) || p.TimeEntryID != 5 {
		t.Errorf("errors.As failed: %v", err)
	}
	var api *APIError
	if !errors.As(err, &api) {
		t.Errorf("does not unwrap to the API error: %v", err)
	}
}
