package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/byitkc/psatui/internal/psa"
	"github.com/byitkc/psatui/internal/psa/model"
)

// fakePSA serves the three calls CloseTicket makes and records their order.
type fakePSA struct {
	mu          sync.Mutex
	calls       []string
	lastUpdated string
	patchStatus int
}

func (f *fakePSA) handler(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, _ = io.ReadAll(r.Body)
	path := strings.TrimPrefix(r.URL.Path, "/v4_6_release/apis/3.0")
	f.calls = append(f.calls, r.Method+" "+path)
	switch {
	case r.Method == http.MethodGet && path == "/service/tickets/100":
		_, _ = io.WriteString(w, `{"id":100,"_info":{"lastUpdated":"`+f.lastUpdated+`"}}`)
	case r.Method == http.MethodPost && path == "/time/entries":
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"id":555}`)
	case r.Method == http.MethodPatch && path == "/service/tickets/100":
		w.WriteHeader(f.patchStatus)
		_, _ = io.WriteString(w, `{"code":"InvalidObject","message":"status not allowed"}`)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func newTestSession(t *testing.T, f *fakePSA) *Session {
	t.Helper()
	srv := httptest.NewTLSServer(http.HandlerFunc(f.handler))
	t.Cleanup(srv.Close)
	client, err := psa.New(psa.Options{
		Host:       strings.TrimPrefix(srv.URL, "https://"),
		CompanyID:  "examplecorp",
		PublicKey:  "pub",
		PrivateKey: "priv",
		ClientID:   "cid",
		HTTPClient: srv.Client(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return &Session{client: client, me: model.Member{ID: 7, Identifier: "jdoe"}}
}

var closeReq = psa.CloseTicketRequest{
	TicketID:    100,
	StatusID:    9,
	LastUpdated: "2026-12-13T10:00:00Z",
	Start:       time.Date(2026, 12, 13, 14, 0, 0, 0, time.UTC),
	End:         time.Date(2026, 12, 13, 14, 30, 0, 0, time.UTC),
	Notes:       "Fixed.",
}

func TestCloseTicketSuccessOrder(t *testing.T) {
	f := &fakePSA{lastUpdated: closeReq.LastUpdated, patchStatus: http.StatusOK}
	if err := newTestSession(t, f).CloseTicket(context.Background(), closeReq); err != nil {
		t.Fatal(err)
	}
	want := []string{"GET /service/tickets/100", "POST /time/entries", "PATCH /service/tickets/100"}
	if strings.Join(f.calls, ", ") != strings.Join(want, ", ") {
		t.Errorf("calls = %v, want %v", f.calls, want)
	}
}

func TestCloseTicketRefusesChangedTicket(t *testing.T) {
	f := &fakePSA{lastUpdated: "2026-12-13T11:00:00Z", patchStatus: http.StatusOK}
	err := newTestSession(t, f).CloseTicket(context.Background(), closeReq)
	if !errors.Is(err, psa.ErrTicketChanged) {
		t.Fatalf("err = %v, want ErrTicketChanged", err)
	}
	if len(f.calls) != 1 {
		t.Errorf("wrote after detecting a change: %v", f.calls)
	}
}

func TestCloseTicketPartialFailure(t *testing.T) {
	f := &fakePSA{lastUpdated: closeReq.LastUpdated, patchStatus: http.StatusBadRequest}
	err := newTestSession(t, f).CloseTicket(context.Background(), closeReq)
	var partial *psa.PartialCloseError
	if !errors.As(err, &partial) || partial.TimeEntryID != 555 {
		t.Fatalf("err = %v, want PartialCloseError for entry 555", err)
	}
	if !strings.Contains(err.Error(), "status not allowed") {
		t.Errorf("PSA message missing: %v", err)
	}
}
