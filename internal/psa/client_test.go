package psa

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

var testOptions = Options{
	Host:       "unused.example",
	CompanyID:  "examplecorp",
	PublicKey:  "pub123",
	PrivateKey: "priv-secret-456",
	ClientID:   "client-789",
}

// testClient points a Client at srv and records sleeps instead of sleeping.
func testClient(t *testing.T, srv *httptest.Server, log *slog.Logger) (*Client, *[]time.Duration) {
	t.Helper()
	base, err := url.Parse(srv.URL + "/v4_6_release/apis/3.0/")
	if err != nil {
		t.Fatal(err)
	}
	o := testOptions
	o.HTTPClient = srv.Client()
	o.Logger = log
	c := newClient(base, o)
	var mu sync.Mutex
	var sleeps []time.Duration
	c.sleep = func(ctx context.Context, d time.Duration) error {
		mu.Lock()
		sleeps = append(sleeps, d)
		mu.Unlock()
		return ctx.Err()
	}
	return c, &sleeps
}

func TestNewBuildsBaseURL(t *testing.T) {
	tests := []struct{ codebase, want string }{
		{"", "https://na.myconnectwise.net/v4_6_release/apis/3.0/"},
		{"v2026_1/", "https://na.myconnectwise.net/v2026_1/apis/3.0/"},
		{"/v2026_1", "https://na.myconnectwise.net/v2026_1/apis/3.0/"},
	}
	for _, tt := range tests {
		o := testOptions
		o.Host = "na.myconnectwise.net"
		o.Codebase = tt.codebase
		c, err := New(o)
		if err != nil {
			t.Fatal(err)
		}
		if got := c.base.String(); got != tt.want {
			t.Errorf("codebase %q: base = %q, want %q", tt.codebase, got, tt.want)
		}
	}
}

func TestNewRequiresCredentials(t *testing.T) {
	_, err := New(Options{Host: "na.myconnectwise.net", CompanyID: "x"})
	if err == nil || !strings.Contains(err.Error(), "public key, private key, client ID") {
		t.Fatalf("err = %v", err)
	}
}

func TestRequestHeadersAndPath(t *testing.T) {
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Clone(context.Background())
		_, _ = io.WriteString(w, `{"version":"v2026.1","isCloud":true}`)
	}))
	defer srv.Close()
	c, _ := testClient(t, srv, nil)

	info, err := c.SystemInfo(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if info.Version != "v2026.1" || !info.IsCloud {
		t.Errorf("info = %+v", info)
	}

	if got.URL.Path != "/v4_6_release/apis/3.0/system/info" {
		t.Errorf("path = %q", got.URL.Path)
	}
	user, pass, ok := got.BasicAuth()
	if !ok || user != "examplecorp+pub123" || pass != "priv-secret-456" {
		t.Errorf("basic auth = %q, %q, %v", user, pass, ok)
	}
	if h := got.Header.Get("clientId"); h != "client-789" {
		t.Errorf("clientId = %q", h)
	}
	if h := got.Header.Get("Accept"); h != "application/vnd.connectwise.com+json; version="+APIVersion {
		t.Errorf("Accept = %q", h)
	}
	if f := got.URL.Query().Get("fields"); f != "version,isCloud,cloudRegion,serverTimeZone" {
		t.Errorf("fields = %q", f)
	}
}

func TestRetriesOn429AndResendsBody(t *testing.T) {
	var mu sync.Mutex
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(b))
		n := len(bodies)
		mu.Unlock()
		if n <= 2 {
			w.Header().Set("Retry-After", "3")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = io.WriteString(w, `{"id":7}`)
	}))
	defer srv.Close()
	c, sleeps := testClient(t, srv, nil)

	var out struct{ ID int }
	if err := c.do(context.Background(), http.MethodPost, "/service/tickets", nil, map[string]string{"summary": "x"}, &out); err != nil {
		t.Fatal(err)
	}
	if out.ID != 7 {
		t.Errorf("id = %d", out.ID)
	}
	if len(bodies) != 3 {
		t.Fatalf("requests = %d, want 3", len(bodies))
	}
	for i, b := range bodies {
		if b != `{"summary":"x"}` {
			t.Errorf("request %d body = %q", i+1, b)
		}
	}
	if want := []time.Duration{3 * time.Second, 3 * time.Second}; !equalDurations(*sleeps, want) {
		t.Errorf("sleeps = %v, want %v", *sleeps, want)
	}
}

func TestGivesUpAfterMaxRetries(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	c, sleeps := testClient(t, srv, nil)

	_, err := c.SystemInfo(context.Background())
	if !errors.Is(err, ErrRateLimited) {
		t.Fatalf("err = %v, want ErrRateLimited", err)
	}
	if calls != defaultMaxRetries+1 {
		t.Errorf("calls = %d, want %d", calls, defaultMaxRetries+1)
	}
	want := []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second}
	if !equalDurations(*sleeps, want) {
		t.Errorf("sleeps = %v, want %v", *sleeps, want)
	}
}

func TestRetryStopsWhenContextCancelled(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	c, _ := testClient(t, srv, nil)
	ctx, cancel := context.WithCancel(context.Background())
	c.sleep = func(context.Context, time.Duration) error {
		cancel()
		return ctx.Err()
	}

	_, err := c.SystemInfo(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

func TestRetryDelay(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		name       string
		retryAfter string
		attempt    int
		want       time.Duration
	}{
		{"seconds", "5", 0, 5 * time.Second},
		{"seconds capped", "600", 0, maxBackoff},
		{"http date", now.Add(7 * time.Second).Format(http.TimeFormat), 0, 7 * time.Second},
		{"http date in past", now.Add(-time.Minute).Format(http.TimeFormat), 0, 0},
		{"garbage falls back", "soon", 2, 4 * time.Second},
		{"exponential", "", 3, 8 * time.Second},
		{"exponential capped", "", 10, maxBackoff},
	}
	for _, tt := range tests {
		if got := retryDelay(tt.retryAfter, tt.attempt, now); got != tt.want {
			t.Errorf("%s: retryDelay = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestAPIErrors(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		body     string
		sentinel error
		wantText string
		notText  string
	}{
		{
			name:     "json validation error",
			status:   http.StatusBadRequest,
			body:     `{"code":"InvalidObject","message":"ticket object is invalid","errors":[{"code":"NullValue","message":"summary may not be empty","field":"summary"}]}`,
			wantText: "400 Bad Request: ticket object is invalid; summary: summary may not be empty",
		},
		{name: "unauthorized", status: 401, body: `{"code":"Unauthorized","message":"bad creds"}`, sentinel: ErrUnauthorized, wantText: "bad creds"},
		{name: "forbidden", status: 403, sentinel: ErrForbidden},
		{name: "not found", status: 404, body: "Not Found", sentinel: ErrNotFound, wantText: "404 Not Found: Not Found"},
		{name: "html page dropped", status: 500, body: "<html><body>boom</body></html>", notText: "boom"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			defer srv.Close()
			c, _ := testClient(t, srv, nil)

			_, err := c.SystemInfo(context.Background())
			var apiErr *APIError
			if !errors.As(err, &apiErr) || apiErr.StatusCode != tt.status {
				t.Fatalf("err = %v, want APIError %d", err, tt.status)
			}
			if tt.sentinel != nil && !errors.Is(err, tt.sentinel) {
				t.Errorf("errors.Is(%v) = false", tt.sentinel)
			}
			for _, s := range []error{ErrUnauthorized, ErrForbidden, ErrNotFound, ErrRateLimited} {
				if s != tt.sentinel && errors.Is(err, s) {
					t.Errorf("unexpectedly matches %v", s)
				}
			}
			if !strings.Contains(err.Error(), tt.wantText) {
				t.Errorf("error %q missing %q", err, tt.wantText)
			}
			if tt.notText != "" && strings.Contains(err.Error(), tt.notText) {
				t.Errorf("error %q contains %q", err, tt.notText)
			}
		})
	}
}

func TestLogsNeverContainSecretsOrQueries(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `[]`)
	}))
	defer srv.Close()
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	c, _ := testClient(t, srv, log)

	_, err := List[struct{}](context.Background(), c, "/company/companies", Query{
		Conditions: Contains("name", "Acme Customer Inc"),
	})
	if err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "path=/company/companies") || !strings.Contains(out, "status=200") {
		t.Errorf("log missing request details: %s", out)
	}
	basic := base64.StdEncoding.EncodeToString([]byte("examplecorp+pub123:priv-secret-456"))
	for _, secret := range []string{"priv-secret-456", basic, "Basic", "client-789", "Acme", "conditions"} {
		if strings.Contains(out, secret) {
			t.Errorf("log contains %q: %s", secret, out)
		}
	}
}

func equalDurations(a, b []time.Duration) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
