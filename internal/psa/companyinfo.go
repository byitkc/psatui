package psa

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

// CompanyInfo is the response of PSA's login/companyinfo endpoint, which maps a
// company ID to the codebase (PSA version path) and API host it runs on.
type CompanyInfo struct {
	CompanyName string `json:"CompanyName"`
	CompanyID   string `json:"CompanyID"`
	Codebase    string `json:"Codebase"`
	VersionCode string `json:"VersionCode"`
	SiteURL     string `json:"SiteUrl"`
	IsCloud     bool   `json:"IsCloud"`
}

// APIHost returns the host API requests should go to: SiteUrl when PSA
// provides it, otherwise site.
func (ci CompanyInfo) APIHost(site string) string {
	if h := strings.TrimSpace(ci.SiteURL); h != "" {
		return h
	}
	return site
}

// DiscoverCompany looks up companyID on site via
// GET https://{site}/login/companyinfo/{companyID}. It needs no credentials.
func DiscoverCompany(ctx context.Context, hc *http.Client, site, companyID string) (CompanyInfo, error) {
	return discoverCompany(ctx, hc, &url.URL{Scheme: "https", Host: site}, companyID)
}

func discoverCompany(ctx context.Context, hc *http.Client, base *url.URL, companyID string) (CompanyInfo, error) {
	var ci CompanyInfo
	if hc == nil {
		hc = http.DefaultClient
	}
	u := base.JoinPath("login", "companyinfo", companyID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return ci, fmt.Errorf("psa: build company info request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	resp, err := hc.Do(req)
	if err != nil {
		return ci, fmt.Errorf("psa: company info: %w", err)
	}
	defer drain(resp)
	if resp.StatusCode != http.StatusOK {
		return ci, newAPIError(http.MethodGet, "/login/companyinfo", resp)
	}
	// An unknown company returns 200 with an empty or null body.
	if err := json.NewDecoder(resp.Body).Decode(&ci); err != nil || ci.Codebase == "" {
		return CompanyInfo{}, fmt.Errorf("psa: company %q not found on %s", companyID, base.Host)
	}
	return ci, nil
}
