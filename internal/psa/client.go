// Package psa is PSATUI's ConnectWise PSA REST client. It is the only package
// that talks HTTP to PSA.
package psa

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// APIVersion is the PSA API version requested in the Accept header. It
	// matches the spec in ref/api_spec.
	APIVersion = "2026.11"
	// defaultCodebase routes to the latest PSA version when the company's
	// codebase is unknown.
	defaultCodebase = "v4_6_release/"

	acceptHeader = "application/vnd.connectwise.com+json; version=" + APIVersion

	defaultMaxRetries = 4
	baseBackoff       = time.Second
	maxBackoff        = 30 * time.Second
)

// Options configures a Client.
type Options struct {
	// Host is the API host, e.g. "na.myconnectwise.net" (see CompanyInfo.APIHost).
	Host       string
	CompanyID  string
	PublicKey  string
	PrivateKey string
	ClientID   string
	// Codebase is the company's codebase from CompanyInfo, e.g. "v2026_1/".
	// Empty uses v4_6_release, which routes to the latest version.
	Codebase string
	// HTTPClient defaults to a client with a 30s timeout.
	HTTPClient *http.Client
	// Logger receives one debug record per request. It never receives headers,
	// query strings, or bodies. Defaults to discarding.
	Logger *slog.Logger
}

// Client calls the PSA REST API. It is safe for concurrent use.
type Client struct {
	http       *http.Client
	base       *url.URL
	auth       string
	clientID   string
	log        *slog.Logger
	maxRetries int
	sleep      func(context.Context, time.Duration) error
}

// New returns a Client for the given options.
func New(o Options) (*Client, error) {
	var missing []string
	for _, f := range []struct{ name, value string }{
		{"host", o.Host},
		{"company ID", o.CompanyID},
		{"public key", o.PublicKey},
		{"private key", o.PrivateKey},
		{"client ID", o.ClientID},
	} {
		if f.value == "" {
			missing = append(missing, f.name)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("psa: missing %s", strings.Join(missing, ", "))
	}

	codebase := strings.Trim(o.Codebase, "/")
	if codebase == "" {
		codebase = strings.Trim(defaultCodebase, "/")
	}
	base := &url.URL{Scheme: "https", Host: o.Host, Path: "/" + codebase + "/apis/3.0/"}
	return newClient(base, o), nil
}

func newClient(base *url.URL, o Options) *Client {
	hc := o.HTTPClient
	if hc == nil {
		hc = &http.Client{Timeout: 30 * time.Second}
	}
	log := o.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	creds := o.CompanyID + "+" + o.PublicKey + ":" + o.PrivateKey
	return &Client{
		http:       hc,
		base:       base,
		auth:       "Basic " + base64.StdEncoding.EncodeToString([]byte(creds)),
		clientID:   o.ClientID,
		log:        log,
		maxRetries: defaultMaxRetries,
		sleep:      sleepCtx,
	}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// do sends one API request, retrying on 429. body (if non-nil) is sent as
// JSON; a 2xx response body is decoded into out (if non-nil).
func (c *Client) do(ctx context.Context, method, path string, query url.Values, body, out any) error {
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return fmt.Errorf("psa: encode %s %s: %w", method, path, err)
		}
	}
	u := c.base.JoinPath(path)
	u.RawQuery = query.Encode()

	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, u.String(), bytes.NewReader(payload))
		if err != nil {
			return fmt.Errorf("psa: build %s %s: %w", method, path, err)
		}
		req.Header.Set("Authorization", c.auth)
		req.Header.Set("clientId", c.clientID)
		req.Header.Set("Accept", acceptHeader)
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}

		start := time.Now()
		resp, err := c.http.Do(req)
		if err != nil {
			return fmt.Errorf("psa: %s %s: %w", method, path, err)
		}
		c.log.LogAttrs(ctx, slog.LevelDebug, "psa request",
			slog.String("method", method),
			slog.String("path", path),
			slog.Int("status", resp.StatusCode),
			slog.Int("attempt", attempt+1),
			slog.Duration("duration", time.Since(start)),
		)

		// A 429 means the request was rejected before it ran, so retrying is
		// safe for writes too.
		if resp.StatusCode == http.StatusTooManyRequests && attempt < c.maxRetries {
			wait := retryDelay(resp.Header.Get("Retry-After"), attempt, time.Now())
			drain(resp)
			if err := c.sleep(ctx, wait); err != nil {
				return fmt.Errorf("psa: %s %s: %w", method, path, err)
			}
			continue
		}
		return c.finish(method, path, resp, out)
	}
}

func (c *Client) finish(method, path string, resp *http.Response, out any) error {
	defer drain(resp)
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return newAPIError(method, path, resp)
	}
	if out == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(out); err != nil {
		return fmt.Errorf("psa: decode %s %s: %w", method, path, err)
	}
	return nil
}

func drain(resp *http.Response) {
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxErrorBody))
	_ = resp.Body.Close()
}

// retryDelay honors Retry-After (seconds or HTTP date) and otherwise backs off
// exponentially from 1s, capped at 30s.
func retryDelay(retryAfter string, attempt int, now time.Time) time.Duration {
	if retryAfter != "" {
		if secs, err := strconv.Atoi(retryAfter); err == nil && secs >= 0 {
			return min(time.Duration(secs)*time.Second, maxBackoff)
		}
		if t, err := http.ParseTime(retryAfter); err == nil {
			return min(max(t.Sub(now), 0), maxBackoff)
		}
	}
	return min(baseBackoff<<attempt, maxBackoff)
}
