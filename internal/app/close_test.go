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
	var partial *psa.StatusNotChangedError
	if !errors.As(err, &partial) || partial.TimeEntryID != 555 {
		t.Fatalf("err = %v, want StatusNotChangedError for entry 555", err)
	}
	if !strings.Contains(err.Error(), "status not allowed") {
		t.Errorf("PSA message missing: %v", err)
	}
}

func TestAddTimeEntryWithoutStatusChange(t *testing.T) {
	// A stale LastUpdated does not matter: without a status change nothing on
	// the ticket is overwritten, so there is no re-read.
	f := &fakePSA{lastUpdated: "2026-12-13T11:00:00Z", patchStatus: http.StatusOK}
	req := psa.TimeEntryRequest{
		Entry: psa.TimeEntry{
			TicketID: 100, MemberID: 7, Notes: "Checked the backups.", AddToInternal: true,
			Start: closeReq.Start, End: closeReq.End,
		},
		LastUpdated: closeReq.LastUpdated,
	}
	if err := newTestSession(t, f).AddTimeEntry(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if want := "POST /time/entries"; strings.Join(f.calls, ", ") != want {
		t.Errorf("calls = %v, want [%s]", f.calls, want)
	}
}

func TestMergeTicketDefaults(t *testing.T) {
	ticket := model.Ticket{
		WorkRole: &model.Ref{ID: 3, Name: "Ticket role"},
		WorkType: &model.Ref{ID: 5, Name: "Ticket type"},
		Location: &model.Ref{ID: 1, Name: "Ticket location"},
	}
	d := model.TimeEntryDefaults{
		WorkRole:       &model.Ref{ID: 4, Name: "Default role"},
		WorkType:       &model.Ref{ID: 0}, // PSA sent an empty ref
		BillableOption: "Billable",
	}
	got := mergeTicketDefaults(d, ticket)
	switch {
	case got.WorkRole == nil || got.WorkRole.ID != 4:
		t.Errorf("work role = %+v, want the default (4)", got.WorkRole)
	case got.WorkType == nil || got.WorkType.ID != 5:
		t.Errorf("work type = %+v, want the ticket's (5)", got.WorkType)
	case got.Location == nil || got.Location.ID != 1:
		t.Errorf("location = %+v, want the ticket's (1)", got.Location)
	case got.Agreement != nil || got.Department != nil:
		t.Errorf("agreement/department = %+v/%+v, want nil", got.Agreement, got.Department)
	case got.BillableOption != "Billable":
		t.Errorf("billable = %q", got.BillableOption)
	}
}
