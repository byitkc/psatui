package psa

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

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

func TestStatusNotChangedErrorUnwraps(t *testing.T) {
	err := error(&StatusNotChangedError{TimeEntryID: 5, Err: &APIError{StatusCode: 400}})
	var p *StatusNotChangedError
	if !errors.As(err, &p) || p.TimeEntryID != 5 {
		t.Errorf("errors.As failed: %v", err)
	}
	var api *APIError
	if !errors.As(err, &api) {
		t.Errorf("does not unwrap to the API error: %v", err)
	}
}
