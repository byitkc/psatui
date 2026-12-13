package psa

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestDiscoverCompany(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		body     string
		want     CompanyInfo
		wantErr  string
		sentinel error
	}{
		{
			name:   "found",
			status: 200,
			body:   `{"CompanyName":"Example Corp","CompanyID":"examplecorp","Codebase":"v2026_1/","VersionCode":"v2026.1","SiteUrl":"api-na.myconnectwise.net","IsCloud":true}`,
			want:   CompanyInfo{CompanyName: "Example Corp", CompanyID: "examplecorp", Codebase: "v2026_1/", VersionCode: "v2026.1", SiteURL: "api-na.myconnectwise.net", IsCloud: true},
		},
		{name: "null body", status: 200, body: "null", wantErr: `company "examplecorp" not found`},
		{name: "empty codebase", status: 200, body: `{"CompanyName":""}`, wantErr: `company "examplecorp" not found`},
		{name: "server error", status: 503, body: "down", wantErr: "503", sentinel: nil},
		{name: "not found", status: 404, wantErr: "404", sentinel: ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var path string
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				path = r.URL.Path
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			defer srv.Close()
			base, _ := url.Parse(srv.URL)

			got, err := discoverCompany(context.Background(), srv.Client(), base, "examplecorp")
			if path != "/login/companyinfo/examplecorp" {
				t.Errorf("path = %q", path)
			}
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want containing %q", err, tt.wantErr)
				}
				if tt.sentinel != nil && !errors.Is(err, tt.sentinel) {
					t.Errorf("errors.Is(%v) = false", tt.sentinel)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestAPIHost(t *testing.T) {
	if h := (CompanyInfo{SiteURL: "api-na.myconnectwise.net"}).APIHost("na.myconnectwise.net"); h != "api-na.myconnectwise.net" {
		t.Errorf("with SiteUrl: %q", h)
	}
	if h := (CompanyInfo{}).APIHost("na.myconnectwise.net"); h != "na.myconnectwise.net" {
		t.Errorf("without SiteUrl: %q", h)
	}
}
