package psa

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Sentinel errors matched with errors.Is against an *APIError.
var (
	ErrUnauthorized = errors.New("psa: unauthorized")
	ErrForbidden    = errors.New("psa: forbidden")
	ErrNotFound     = errors.New("psa: not found")
	ErrRateLimited  = errors.New("psa: rate limited")
)

// ValidationError is one entry of an error response's "errors" array.
type ValidationError struct {
	Code     string `json:"code"`
	Message  string `json:"message"`
	Resource string `json:"resource"`
	Field    string `json:"field"`
}

// APIError is a non-2xx PSA response.
type APIError struct {
	StatusCode int
	Method     string
	// Path is the request path without the query string, which can hold
	// customer data.
	Path    string
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Errors  []ValidationError `json:"errors"`
}

func (e *APIError) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "psa: %s %s: %d %s", e.Method, e.Path, e.StatusCode, http.StatusText(e.StatusCode))
	if e.Message != "" {
		b.WriteString(": ")
		b.WriteString(e.Message)
	}
	for _, v := range e.Errors {
		b.WriteString("; ")
		if v.Field != "" {
			b.WriteString(v.Field)
			b.WriteString(": ")
		}
		b.WriteString(v.Message)
	}
	return b.String()
}

// Is lets errors.Is match the status-code sentinels.
func (e *APIError) Is(target error) bool {
	switch target {
	case ErrUnauthorized:
		return e.StatusCode == http.StatusUnauthorized
	case ErrForbidden:
		return e.StatusCode == http.StatusForbidden
	case ErrNotFound:
		return e.StatusCode == http.StatusNotFound
	case ErrRateLimited:
		return e.StatusCode == http.StatusTooManyRequests
	}
	return false
}

// maxErrorBody caps how much of an error response is read.
const maxErrorBody = 64 << 10

// newAPIError builds an APIError from resp, using the JSON error body when
// present and a trimmed text body otherwise.
func newAPIError(method, path string, resp *http.Response) *APIError {
	e := &APIError{StatusCode: resp.StatusCode, Method: method, Path: path}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, maxErrorBody))
	if json.Unmarshal(body, e) == nil && (e.Code != "" || e.Message != "" || len(e.Errors) > 0) {
		return e
	}
	e.Code, e.Message, e.Errors = "", "", nil
	text := strings.TrimSpace(string(body))
	if len(text) > 200 {
		text = text[:200] + "…"
	}
	if !strings.HasPrefix(text, "<") { // skip HTML error pages
		e.Message = text
	}
	return e
}
